// Package auth authenticates requests: HTTP Basic (app or account password) for clients,
// session cookies for the browser.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"

	"ncclone/internal/kv"
	"ncclone/internal/users"
)

const (
	cookieName  = "ncc_session"
	sessionTTL  = 14 * 24 * time.Hour
	failWindow  = 15 * time.Minute
	maxFailures = 30
)

var (
	ErrNoAuth    = errors.New("not authenticated")
	ErrThrottled = errors.New("too many failed logins")
)

type Auth struct {
	Users          *users.Service
	KV             *kv.Store
	BaseURL        string
	Secure         bool           // set the cookie Secure flag
	TrustedProxies []netip.Prefix // X-Forwarded-For is only read from these
}

type ctxKey struct{}

// Identity is the authenticated principal of a request.
type Identity struct {
	User        *users.User
	AppPassword string // set when authenticated by app password (allows revoking it)
	Cookie      bool
}

func From(ctx context.Context) *Identity {
	id, _ := ctx.Value(ctxKey{}).(*Identity)
	return id
}

func With(ctx context.Context, id *Identity) context.Context {
	return context.WithValue(ctx, ctxKey{}, id)
}

// ClientIP returns the remote address, honoring X-Forwarded-For only from trusted proxies.
func (a *Auth) ClientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return host
	}
	for _, p := range a.TrustedProxies {
		if p.Contains(ip) {
			parts := strings.Split(r.Header.Get("X-Forwarded-For"), ",")
			if c := strings.TrimSpace(parts[len(parts)-1]); c != "" {
				return c
			}
		}
	}
	return ip.String()
}

// FailLink / LinkThrottled count bad public-link tokens and passwords in their own bucket, so
// hammering /s/... from an IP cannot lock that IP out of normal logins.
func (a *Auth) FailLink(r *http.Request) { a.KV.Incr(r.Context(), "lfail:"+a.ClientIP(r), failWindow) }
func (a *Auth) LinkThrottled(r *http.Request) bool {
	v, err := a.KV.Get(r.Context(), "lfail:"+a.ClientIP(r))
	n, _ := strconv.Atoi(v)
	return err == nil && n >= maxFailures
}

// maxFlowStarts is how many Login Flow v2 flows one IP may start per failWindow. Each flow stores a few hundred
// bytes for 20 minutes, and starting one needs no login.
const maxFlowStarts = 20

// FlowStartAllowed counts a Login Flow start from the client IP and reports whether it is within the limit.
func (a *Auth) FlowStartAllowed(r *http.Request) bool {
	n, err := a.KV.Incr(r.Context(), "lfs:"+a.ClientIP(r), failWindow)
	return err != nil || n <= maxFlowStarts
}

// Failures are counted per (IP, username) so users behind one NAT or proxy do not lock each other out,
// plus a much higher per-IP ceiling against one address guessing many usernames.
// shortcut: no account-wide counter (it would let anyone lock a victim out); add 2FA/captcha for distributed guessing.
const maxFailuresPerIP = 10 * maxFailures

func (a *Auth) count(r *http.Request, key string) int {
	v, err := a.KV.Get(r.Context(), key)
	n, _ := strconv.Atoi(v)
	if err != nil {
		return 0
	}
	return n
}

func userKey(r *http.Request, ip, name string) string {
	return "fail:" + ip + ":" + strings.ToLower(name)
}

// Throttled reports whether password checks for name from the client IP are blocked.
func (a *Auth) Throttled(r *http.Request, name string) bool {
	ip := a.ClientIP(r)
	return a.count(r, userKey(r, ip, name)) >= maxFailures || a.count(r, "fail:"+ip) >= maxFailuresPerIP
}

// Fail records a failed login attempt for name from the client IP.
func (a *Auth) Fail(r *http.Request, name string) {
	ip := a.ClientIP(r)
	a.KV.Incr(r.Context(), userKey(r, ip, name), failWindow)
	a.KV.Incr(r.Context(), "fail:"+ip, failWindow)
}

// Authenticate checks Basic credentials, then the session cookie.
func (a *Auth) Authenticate(r *http.Request) (*Identity, error) {
	ctx := r.Context()
	if name, pass, ok := r.BasicAuth(); ok {
		if a.Throttled(r, name) {
			return nil, ErrThrottled
		}
		if u, ok := a.Users.CheckAppPassword(ctx, name, pass); ok {
			return &Identity{User: u, AppPassword: pass}, nil
		}
		if u, ok := a.Users.CheckPassword(ctx, name, pass); ok {
			return &Identity{User: u}, nil
		}
		a.Fail(r, name)
		return nil, ErrNoAuth
	}
	if c, err := r.Cookie(cookieName); err == nil {
		v, err := a.KV.Get(ctx, "sess:"+hash(c.Value))
		if err != nil {
			return nil, ErrNoAuth
		}
		uid, _ := strconv.ParseInt(v, 10, 64)
		var owner int64 // a session whose row was deleted (admin password reset, revoke) is over
		if err := a.Users.DB.QueryRow(ctx, `SELECT user_id FROM sessions WHERE token_hash = ?`, hash(c.Value)).Scan(&owner); err != nil || owner != uid {
			return nil, ErrNoAuth
		}
		u, err := a.Users.ByID(ctx, uid)
		if err != nil || u.Disabled {
			return nil, ErrNoAuth
		}
		return &Identity{User: u, Cookie: true}, nil
	}
	return nil, ErrNoAuth
}

// SameOrigin rejects cookie-authenticated state changes coming from other sites (CSRF).
func (a *Auth) SameOrigin(r *http.Request) bool {
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions, "PROPFIND":
		return true
	}
	o := r.Header.Get("Origin")
	if o == "" {
		o = r.Header.Get("Referer")
	}
	u, err := url.Parse(o)
	base, _ := url.Parse(a.BaseURL)
	return err == nil && u.Scheme == base.Scheme && u.Host == base.Host
}

// Require wraps h so it only runs for authenticated users. Basic-auth clients get a 401 challenge.
func (a *Auth) Require(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, err := a.Authenticate(r)
		if err == ErrThrottled {
			http.Error(w, "too many failed logins, try again later", http.StatusTooManyRequests)
			return
		}
		if err != nil {
			w.Header().Set("WWW-Authenticate", `Basic realm="ncclone", charset="UTF-8"`)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		// A request that carries an Origin header comes from a browser page. Browsers also send cached Basic
		// credentials, so the same-origin rule must cover Basic auth too. Desktop clients send no Origin.
		if (id.Cookie || r.Header.Get("Origin") != "") && !a.SameOrigin(r) {
			http.Error(w, "cross-site request refused", http.StatusForbidden)
			return
		}
		h.ServeHTTP(w, r.WithContext(With(r.Context(), id)))
	})
}

func hash(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

// RandomToken returns 256 bits of randomness as hex.
func RandomToken() string {
	b := make([]byte, 32)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// StartSession logs the browser in as u.
func (a *Auth) StartSession(w http.ResponseWriter, r *http.Request, u *users.User) error {
	tok := RandomToken()
	if err := a.KV.Set(r.Context(), "sess:"+hash(tok), strconv.FormatInt(u.ID, 10), sessionTTL); err != nil {
		return err
	}
	if err := a.recordSession(r, tok, u); err != nil {
		a.KV.Delete(r.Context(), "sess:"+hash(tok))
		return err
	}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: tok, Path: "/", MaxAge: int(sessionTTL.Seconds()),
		HttpOnly: true, Secure: a.Secure, SameSite: http.SameSiteLaxMode})
	return nil
}

func (a *Auth) EndSession(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(cookieName); err == nil {
		a.KV.Delete(r.Context(), "sess:"+hash(c.Value))
		a.Users.DB.Exec(r.Context(), `DELETE FROM sessions WHERE token_hash = ?`, hash(c.Value))
	}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: a.Secure})
}
