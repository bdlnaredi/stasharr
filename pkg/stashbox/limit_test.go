package stashbox

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestEffectiveRate(t *testing.T) {
	cases := []struct {
		endpoint string
		set      int
		want     int
	}{
		{"https://theporndb.net/graphql", 0, TPDBDefaultRequestsPerMinute},
		{"https://theporndb.net/graphql", DefaultMaxRequestsPerMinute, TPDBDefaultRequestsPerMinute},
		{"https://theporndb.net/graphql", 50, 50},
		{"https://theporndb.net/graphql", 500, TPDBMaxRequestsPerMinute},
		{"https://api.theporndb.net", 0, TPDBDefaultRequestsPerMinute},
		{"https://stashdb.org/graphql", 0, DefaultMaxRequestsPerMinute},
		{"https://stashdb.org/graphql", 30, 30},
	}
	for _, c := range cases {
		if got := effectiveRate(c.endpoint, c.set); got != c.want {
			t.Errorf("effectiveRate(%q, %d) = %d, want %d", c.endpoint, c.set, got, c.want)
		}
	}
	if limiterKey("https://api.theporndb.net/scenes") != limiterKey("https://theporndb.net/graphql") {
		t.Error("ThePornDB's API and stash-box endpoint should share a limit")
	}
}

func TestTransportRetriesAfter429(t *testing.T) {
	var n int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if atomic.AddInt32(&n, 1) == 1 {
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	l := SharedLimiter(srv.URL, 6000)
	c := &http.Client{Transport: &Transport{Limiter: l}}
	start := time.Now()
	res, err := c.Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status %d", res.StatusCode)
	}
	if atomic.LoadInt32(&n) != 2 {
		t.Fatalf("%d requests, want 2", n)
	}
	if time.Since(start) < 900*time.Millisecond {
		t.Fatal("did not wait as asked")
	}
}

func TestRetryAfter(t *testing.T) {
	h := http.Header{}
	h.Set("Retry-After", "7")
	if retryAfter(h) != 7*time.Second {
		t.Error("seconds")
	}
	h = http.Header{}
	h.Set("X-RateLimit-Reset", "5")
	if retryAfter(h) != 5*time.Second {
		t.Error("reset seconds")
	}
	if retryAfter(http.Header{}) != 0 {
		t.Error("empty")
	}
}
