package stashbox

// Stasharr: one request limit per database, shared by everything that talks
// to it (identify, auto-import, metadata sync, movie search, scrapes), and
// a pause when the database says too many requests were made.

import (
	"context"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"

	"github.com/stashapp/stash/pkg/logger"
)

// ThePornDB allows 120 requests a minute per account, and (at Cloudflare)
// 20 every 10 seconds. Requests are spaced evenly with no bursts, so 90 a
// minute is at most 15 in any 10 seconds, leaving room for other apps that
// use the same account (namer, Jellyfin plugins).
const (
	// TPDBDefaultRequestsPerMinute is used unless another number (other than
	// the stash-box default) is set for ThePornDB in the settings.
	TPDBDefaultRequestsPerMinute = 90
	// TPDBMaxRequestsPerMinute is never exceeded, whatever is set.
	TPDBMaxRequestsPerMinute = 110
)

const (
	maxRetries = 3
	firstPause = time.Minute
	longPause  = 15 * time.Minute
)

// Limiter spaces out requests to one database and pauses them all when it
// answers 429 Too Many Requests.
type Limiter struct {
	name    string
	limiter *rate.Limiter

	mu          sync.Mutex
	perMinute   int
	pausedUntil time.Time
	strikes     int
}

var (
	limitersMu sync.Mutex
	limiters   = map[string]*Limiter{}
)

// IsTPDB tells whether an endpoint or host is ThePornDB.
func IsTPDB(endpoint string) bool {
	e := strings.ToLower(endpoint)
	return strings.Contains(e, "theporndb") || strings.Contains(e, "metadataapi")
}

func limiterKey(endpoint string) string {
	if IsTPDB(endpoint) {
		// the REST API and the stash-box endpoint share one allowance
		return "theporndb"
	}
	e := strings.ToLower(strings.TrimSpace(endpoint))
	e = strings.TrimPrefix(strings.TrimPrefix(e, "https://"), "http://")
	if i := strings.Index(e, "/"); i != -1 {
		e = e[:i]
	}
	return e
}

// effectiveRate is the requests per minute to use for a database.
func effectiveRate(endpoint string, perMinute int) int {
	if IsTPDB(endpoint) {
		if perMinute <= 0 || perMinute == DefaultMaxRequestsPerMinute {
			return TPDBDefaultRequestsPerMinute
		}
		if perMinute > TPDBMaxRequestsPerMinute {
			return TPDBMaxRequestsPerMinute
		}
	}
	if perMinute <= 0 {
		return DefaultMaxRequestsPerMinute
	}
	return perMinute
}

// SharedLimiter is the limiter for a database. perMinute is its setting (0
// for the default); a changed setting applies from the next request.
func SharedLimiter(endpoint string, perMinute int) *Limiter {
	n := effectiveRate(endpoint, perMinute)
	key := limiterKey(endpoint)
	limitersMu.Lock()
	defer limitersMu.Unlock()
	l, ok := limiters[key]
	if !ok {
		l = &Limiter{name: key, perMinute: n, limiter: rate.NewLimiter(rate.Limit(float64(n)/60), 1)}
		limiters[key] = l
		return l
	}
	l.mu.Lock()
	if l.perMinute != n {
		l.perMinute = n
		l.limiter.SetLimit(rate.Limit(float64(n) / 60))
	}
	l.mu.Unlock()
	return l
}

// Wait blocks until a request may be made.
func (l *Limiter) Wait(ctx context.Context) error {
	for {
		l.mu.Lock()
		wait := time.Until(l.pausedUntil)
		l.mu.Unlock()
		if wait <= 0 {
			break
		}
		t := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			t.Stop()
			return ctx.Err()
		case <-t.C:
		}
	}
	return l.limiter.Wait(ctx)
}

// pause stops all requests for a while: as long as the database asked, or
// a minute, doubling while it keeps refusing, at most 15 minutes.
func (l *Limiter) pause(asked time.Duration) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	d := asked
	if d <= 0 {
		d = firstPause << l.strikes
	}
	if d > longPause {
		d = longPause
	}
	if l.strikes < 4 {
		l.strikes++
	}
	until := time.Now().Add(d)
	if until.After(l.pausedUntil) {
		l.pausedUntil = until
		logger.Warnf("[%s] too many requests: waiting %s before the next one", l.name, d.Round(time.Second))
	}
	return d
}

func (l *Limiter) ok() {
	l.mu.Lock()
	l.strikes = 0
	l.mu.Unlock()
}

// retryAfter reads how long a response asks to wait, if it says.
func retryAfter(h http.Header) time.Duration {
	if v := strings.TrimSpace(h.Get("Retry-After")); v != "" {
		if s, err := strconv.Atoi(v); err == nil && s >= 0 {
			return time.Duration(s) * time.Second
		}
		if t, err := http.ParseTime(v); err == nil {
			return time.Until(t)
		}
	}
	if v := strings.TrimSpace(h.Get("X-RateLimit-Reset")); v != "" {
		if s, err := strconv.ParseInt(v, 10, 64); err == nil {
			if s > 1e9 {
				// a time, in seconds since 1970
				return time.Until(time.Unix(s, 0))
			}
			return time.Duration(s) * time.Second
		}
	}
	return 0
}

// Transport makes every request through it wait its turn, and on 429 waits
// and tries again (a few times) instead of failing.
type Transport struct {
	Limiter *Limiter
	Base    http.RoundTripper
}

func (t *Transport) RoundTrip(req *http.Request) (*http.Response, error) {
	base := t.Base
	if base == nil {
		base = http.DefaultTransport
	}
	for attempt := 0; ; attempt++ {
		if err := t.Limiter.Wait(req.Context()); err != nil {
			return nil, err
		}
		r := req
		if attempt > 0 {
			if req.Body != nil && req.GetBody == nil {
				// cannot send the body again
				return nil, errTooMany
			}
			r = req.Clone(req.Context())
			if req.GetBody != nil {
				b, err := req.GetBody()
				if err != nil {
					return nil, err
				}
				r.Body = b
			}
		}
		res, err := base.RoundTrip(r)
		if err != nil {
			return nil, err
		}
		if res.StatusCode != http.StatusTooManyRequests {
			t.Limiter.ok()
			// used up the allowance: wait for it to come back before the next
			if res.Header.Get("X-RateLimit-Remaining") == "0" {
				if d := retryAfter(res.Header); d > 0 {
					t.Limiter.pause(d)
				}
			}
			return res, nil
		}
		d := t.Limiter.pause(retryAfter(res.Header))
		_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 64<<10))
		res.Body.Close()
		if attempt >= maxRetries || d >= longPause {
			return nil, errTooMany
		}
	}
}

type tooManyError struct{}

func (tooManyError) Error() string {
	return "the database answered too many requests; try again later"
}

var errTooMany error = tooManyError{}

// LimitedClient is an HTTP client for a database that keeps to its limit.
// timeout is for each answer to start, not counting the wait for a turn.
func LimitedClient(endpoint string, perMinute int, timeout time.Duration) *http.Client {
	base := http.DefaultTransport.(*http.Transport).Clone()
	base.ResponseHeaderTimeout = timeout
	return &http.Client{
		Transport: &Transport{Limiter: SharedLimiter(endpoint, perMinute), Base: base},
	}
}
