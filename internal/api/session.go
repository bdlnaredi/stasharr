package api

import (
	"bytes"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"net"
	"net/http"
	"strings"

	"github.com/stashapp/stash/internal/manager"
	"github.com/stashapp/stash/internal/manager/config"
	"github.com/stashapp/stash/pkg/logger"
	"github.com/stashapp/stash/pkg/session"
	"github.com/stashapp/stash/pkg/utils"
	"github.com/stashapp/stash/ui"
)

const (
	returnURLParam = "returnURL"

	defaultLocale = "en-GB"
)

func getLoginPage() []byte {
	data, err := fs.ReadFile(ui.LoginUIBox, "login.html")
	if err != nil {
		panic(err)
	}
	return data
}

type loginTemplateData struct {
	URL   string
	Error string
}

func serveLoginPage(w http.ResponseWriter, r *http.Request, returnURL string, loginError string) {
	loginPage := string(getLoginPage())
	prefix := getProxyPrefix(r)
	loginPage = strings.ReplaceAll(loginPage, "/%BASE_URL%", prefix)

	templ, err := template.New("Login").Parse(loginPage)
	if err != nil {
		http.Error(w, fmt.Sprintf("error: %s", err), http.StatusInternalServerError)
		return
	}

	buffer := bytes.Buffer{}
	err = templ.Execute(&buffer, loginTemplateData{URL: returnURL, Error: loginError})
	if err != nil {
		http.Error(w, fmt.Sprintf("error: %s", err), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/html")

	// we shouldn't need to set plugin exceptions here
	setPageSecurityHeaders(w, r, nil)

	utils.ServeStaticContent(w, r, buffer.Bytes())
}

func handleLoginLocale(cfg *config.Config) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// get the locale from the config
		lang := cfg.GetLanguage()
		if lang == "" {
			lang = defaultLocale
		}

		data, err := getLoginLocale(lang)
		if err != nil {
			logger.Debugf("Failed to load login locale file for language %s: %v", lang, err)
			// try again with the default language
			if lang != defaultLocale {
				data, err = getLoginLocale(defaultLocale)
				if err != nil {
					logger.Errorf("Failed to load login locale file for default language %s: %v", defaultLocale, err)
				}
			}

			// if there's still an error, response with an internal server error
			if err != nil {
				http.Error(w, "Failed to load login locale file", http.StatusInternalServerError)
				return
			}
		}

		// write a script to set the locale string map as a global variable
		localeScript := fmt.Sprintf("var localeStrings = %s;", data)
		w.Header().Set("Content-Type", "application/javascript")
		_, _ = w.Write([]byte(localeScript))
	}
}

func getLoginLocale(lang string) ([]byte, error) {
	data, err := fs.ReadFile(ui.LoginUIBox, "locales/"+lang+".json")
	if err != nil {
		return nil, err
	}
	return data, nil
}

func handleLogin() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		returnURL := r.URL.Query().Get(returnURLParam)

		if !config.GetInstance().HasCredentials() {
			if returnURL != "" {
				http.Redirect(w, r, returnURL, http.StatusFound)
			} else {
				prefix := getProxyPrefix(r)
				http.Redirect(w, r, prefix+"/", http.StatusFound)
			}
			return
		}

		serveLoginPage(w, r, returnURL, "")
	}
}

func handleLoginPost() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Stasharr: too many wrong passwords or codes from this address
		addr := clientAddress(r)
		username := r.FormValue("username")
		if wait := manager.Guard.Blocked(addr, username); wait > 0 {
			mins := int(wait.Minutes()) + 1
			w.Header().Set("Retry-After", fmt.Sprint(int(wait.Seconds())+1))
			http.Error(w, fmt.Sprintf("Too many wrong attempts. Try again in %d minute(s).", mins), http.StatusTooManyRequests)
			return
		}

		err := manager.GetInstance().SessionStore.Login(w, r)
		if err != nil && !errors.Is(err, session.ErrTwoStepNeeded) {
			// always log the error
			logger.Errorf("Error logging in: %v from IP: %s", err, r.RemoteAddr)
		}

		var invalidCredentialsError *session.InvalidCredentialsError

		if errors.As(err, &invalidCredentialsError) {
			manager.Guard.Failed(addr, username)
			http.Error(w, "Username or password is invalid", http.StatusUnauthorized)
			return
		}
		if errors.Is(err, session.ErrTwoStepNeeded) {
			w.Header().Set("X-Stasharr-Two-Step", "needed")
			http.Error(w, "Enter the code from your authenticator app", http.StatusUnauthorized)
			return
		}
		if errors.Is(err, session.ErrTwoStepWrong) {
			manager.Guard.Failed(addr, username)
			w.Header().Set("X-Stasharr-Two-Step", "wrong")
			http.Error(w, "That code is not right", http.StatusUnauthorized)
			return
		}
		if err == nil {
			manager.Guard.Succeeded(addr, username)
		}

		if err != nil {
			// don't expose the error to the user
			http.Error(w, "An unexpected error occurred. See logs", http.StatusInternalServerError)
			return
		}

		w.WriteHeader(http.StatusOK)
	}
}

// clientAddress is the address a request came from, without the port, for
// the sign-in limits. Behind a reverse proxy (on the local network, or one
// set in trusted proxies) it is the address the proxy saw, read from the
// right of X-Forwarded-For: entries further left come from the client and
// could be made up to get round the limits.
func clientAddress(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if i := strings.Index(host, "%"); i != -1 {
		host = host[:i]
	}
	ip := net.ParseIP(host)
	xff := r.Header.Values("X-Forwarded-For")
	if ip == nil || len(xff) == 0 {
		return host
	}
	nets, addrs := trustedProxyList()
	proxy := func(ip net.IP) bool { return isLocalIP(ip) || isTrustedProxy(ip, nets, addrs) }
	if !proxy(ip) {
		return host
	}
	var hops []string
	for _, v := range xff {
		for _, h := range strings.Split(v, ",") {
			if h = strings.TrimSpace(h); h != "" {
				hops = append(hops, h)
			}
		}
	}
	for i := len(hops) - 1; i >= 0; i-- {
		hop := net.ParseIP(hops[i])
		if hop == nil {
			// not an address: nothing left of it can be trusted
			return host
		}
		host = hop.String()
		if !proxy(hop) {
			break
		}
	}
	return host
}

// trustedProxyList reads the trusted proxies setting.
func trustedProxyList() ([]net.IPNet, []net.IP) {
	var nets []net.IPNet
	var addrs []net.IP
	for _, p := range config.GetInstance().GetTrustedProxies() {
		if strings.Contains(p, "/") {
			if _, n, err := net.ParseCIDR(p); err == nil {
				nets = append(nets, *n)
			}
		} else if ip := net.ParseIP(p); ip != nil {
			addrs = append(addrs, ip)
		}
	}
	return nets, addrs
}

func handleLogout() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := manager.GetInstance().SessionStore.Logout(w, r); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		// redirect to the login page if credentials are required
		prefix := getProxyPrefix(r)
		if config.GetInstance().HasCredentials() {
			http.Redirect(w, r, prefix+loginEndpoint, http.StatusFound)
		} else {
			http.Redirect(w, r, prefix+"/", http.StatusFound)
		}
	}
}
