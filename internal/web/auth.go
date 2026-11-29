package web

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/teru358/irl-live-keeper/internal/i18n"
)

const sessionLife = 7 * 24 * time.Hour

// Auth はプロセスの寿命で共有する認証の記憶。時計はテストで差し替えられる。
type Auth struct {
	mu           sync.Mutex
	now          func() time.Time
	sessions     map[string]time.Time
	sessionAuth  map[string]string
	once         map[string]time.Time
	attempts     map[string]passwordAttempt
	attemptOrder uint64
}

func NewAuth(now func() time.Time) *Auth {
	if now == nil {
		now = time.Now
	}
	return &Auth{now: now, sessions: map[string]time.Time{}, sessionAuth: map[string]string{}, once: map[string]time.Time{}, attempts: map[string]passwordAttempt{}}
}
func randomToken() (string, error) {
	var b [16]byte
	_, err := rand.Read(b[:])
	return hex.EncodeToString(b[:]), err
}

// NewOnce は128ビットの合言葉を作り、60秒だけ記憶する。
func (a *Auth) NewOnce() (string, error) {
	t, err := randomToken()
	if err != nil {
		return "", err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.now()
	for k, v := range a.once {
		if !now.Before(v) {
			delete(a.once, k)
		}
	}
	a.once[t] = now.Add(time.Minute)
	return t, nil
}

// ClearSessions はパスワード変更時にすべてのセッションを失効させる。
func (a *Auth) ClearSessions() {
	a.mu.Lock()
	defer a.mu.Unlock()
	clear(a.sessions)
	clear(a.sessionAuth)
}
func (a *Auth) consume(t string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	until, ok := a.once[t]
	delete(a.once, t)
	return ok && a.now().Before(until)
}
func (a *Auth) session(t string) (time.Time, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.now()
	until, ok := a.sessions[t]
	if !ok || !now.Before(until) {
		delete(a.sessions, t)
		delete(a.sessionAuth, t)
		return time.Time{}, false
	}
	until = now.Add(sessionLife)
	a.sessions[t] = until
	return until, true
}
func cookie(name, value string, until time.Time) *http.Cookie {
	return &http.Cookie{Name: name, Value: value, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, Expires: until}
}
func (a *Auth) issue(w http.ResponseWriter, name, method string) error {
	t, err := randomToken()
	if err != nil {
		return err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.now()
	for k, v := range a.sessions {
		if !now.Before(v) {
			delete(a.sessions, k)
			delete(a.sessionAuth, k)
		}
	}
	until := now.Add(sessionLife)
	a.sessions[t] = until
	a.sessionAuth[t] = method
	http.SetCookie(w, cookie(name, t, until))
	return nil
}

func sourceKind(r *http.Request) string {
	ip := net.ParseIP(remoteIP(r))
	if ip != nil && ip.IsLoopback() {
		return "local"
	}
	if v4 := ip.To4(); v4 != nil && v4[0] == 100 && v4[1] >= 64 && v4[1] <= 127 {
		return "tailscale"
	}
	return "lan"
}

const maxPasswordIPs = 4096
const passwordWait = 30 * time.Second

type passwordAttempt struct {
	failures int
	until    time.Time
	order    uint64
}

func remoteIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return host
	}
	return r.RemoteAddr
}

// passwordWaiting は照合前に待ちを確かめる。呼び出し側が mu を持つ。
func (a *Auth) passwordWaiting(r *http.Request) time.Duration {
	now := a.now()
	for ip, entry := range a.attempts {
		if !entry.until.IsZero() && !now.Before(entry.until) {
			delete(a.attempts, ip)
		}
	}
	return a.attempts[remoteIP(r)].until.Sub(now)
}

// checkPassword は待ちの判定から照合結果の記録までを直列にする。
func (a *Auth) checkPassword(r *http.Request, check func() bool) (bool, time.Duration) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if wait := a.passwordWaiting(r); wait > 0 {
		return false, wait
	}
	if check == nil {
		return false, 0
	}
	ip := remoteIP(r)
	if check() {
		delete(a.attempts, ip)
		return true, 0
	}
	entry, exists := a.attempts[ip]
	if !exists && len(a.attempts) >= maxPasswordIPs {
		var oldest string
		var order uint64 = ^uint64(0)
		for key, value := range a.attempts {
			if value.order < order {
				oldest, order = key, value.order
			}
		}
		delete(a.attempts, oldest)
	}
	a.attemptOrder++
	entry.order = a.attemptOrder
	entry.failures++
	if entry.failures == 5 {
		entry.until = a.now().Add(passwordWait)
	}
	a.attempts[ip] = entry
	return false, 0
}

func New(b Backend, password string, langs ...i18n.Lang) http.Handler {
	return NewWithAuth(b, password, 8787, NewAuth(nil), langs...)
}

// NewWithAuth は世代ごとのルーターに、App が持つ認証の記憶を渡す。
func NewWithAuth(b Backend, password string, port int, a *Auth, langs ...i18n.Lang) http.Handler {
	return NewWithEvents(b, password, port, a, nil, langs...)
}

// NewWithEvents は認証済みの接続を世代の配信係へ渡す。
func NewWithEvents(b Backend, password string, port int, a *Auth, events *Events, langs ...i18n.Lang) http.Handler {
	return NewWithLogger(b, password, port, a, events, slog.Default(), langs...)
}

// NewWithLogger は本体の世代のログへ管理操作を記録する。
func NewWithLogger(b Backend, password string, port int, a *Auth, events *Events, log *slog.Logger, langs ...i18n.Lang) http.Handler {
	api := apiHandler(b, events, langs...)
	name := "irl_session_" + strconv.Itoa(port)
	var setupMu sync.Mutex
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/source/files/") {
			serveSourceFile(w, r, b)
			return
		}
		setupMu.Lock()
		currentPassword := password
		if provider, ok := b.(interface{ AdminPassword() string }); ok {
			currentPassword = provider.AdminPassword()
		}
		setupMu.Unlock()
		r = r.WithContext(context.WithValue(r.Context(), loggerKey{}, log))
		// 合言葉を残さないよう、要求のログにはパスだけを書く。
		log.Debug("Admin request", "method", r.Method, "path", r.URL.Path)
		lang := i18n.Select(r.URL.Query().Get("lang"), r.Header.Get("Accept-Language"), langs...)
		if strings.HasPrefix(r.URL.Path, "/source/") {
			serveSource(w, r, b, events, lang)
			return
		}
		fail := func(status int, code string) {
			if code == "api.setup_local" {
				writeJSON(w, status, map[string]string{"code": code, "error": i18n.UI(lang)[code]})
				return
			}
			if status == 401 && len(r.Header.Values("Authorization")) > 0 {
				w.Header().Set("WWW-Authenticate", challenge)
			}
			writeError(w, status, lang, i18n.New(code))
		}
		method := func(want string) bool {
			if r.Method != want {
				w.Header().Set("Allow", want)
				fail(405, "api.method")
				return false
			}
			return true
		}
		waiting := func(wait time.Duration) bool {
			if wait > 0 {
				w.Header().Set("Retry-After", strconv.Itoa(int((wait+time.Second-1)/time.Second)))
				fail(429, "api.too_many_attempts")
				return true
			}
			return false
		}
		issue := func(method string) bool {
			if a.issue(w, name, method) != nil {
				fail(500, "api.internal")
				return false
			}
			return true
		}

		if currentPassword == "" {
			allowedHost := func(host string) bool {
				return host == "127.0.0.1:"+strconv.Itoa(port) || host == "localhost:"+strconv.Itoa(port) || host == "[::1]:"+strconv.Itoa(port)
			}
			originOK := true
			if origin := r.Header.Get("Origin"); origin != "" {
				u, err := url.Parse(origin)
				originOK = err == nil && (u.Scheme == "http" || u.Scheme == "https") && allowedHost(u.Host) && u.User == nil && u.Path == "" && u.RawQuery == "" && u.Fragment == ""
			}
			if sourceKind(r) != "local" || !allowedHost(r.Host) || !originOK || len(r.Header.Values("Authorization")) > 0 {
				fail(403, "api.setup_local")
				return
			}
			if r.URL.Path == "/" && r.Method == "GET" {
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				w.Header().Set("Cache-Control", "no-store")
				servePage(w, b, true, true)
				return
			}
			if r.URL.Path != "/api/setup" && r.URL.Path != "/auth/once" && !(r.Method == "GET" && (strings.HasPrefix(r.URL.Path, "/assets/app/") || strings.HasPrefix(r.URL.Path, "/assets/vendor/") || r.URL.Path == "/assets/style.css" || r.URL.Path == "/assets/favicon-32.png" || r.URL.Path == "/assets/apple-touch-icon.png" || r.URL.Path == "/favicon.ico")) {
				fail(403, "api.setup_local")
				return
			}
		}
		if r.URL.Path == "/api/setup" {
			if !method("POST") {
				return
			}
			setupMu.Lock()
			defer setupMu.Unlock()
			if password != "" {
				fail(409, "api.forbidden")
				return
			}
			if r.Header.Get(headerName) != "1" {
				fail(403, "api.forbidden")
				return
			}
			var body struct {
				Password string `json:"password"`
			}
			d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
			if d.Decode(&body) != nil || utf8.RuneCountInString(body.Password) < 8 {
				fail(400, "api.invalid")
				return
			}
			var extra any
			if d.Decode(&extra) != io.EOF {
				fail(400, "api.invalid")
				return
			}
			setter, ok := b.(interface{ SetInitialPassword(string) error })
			if !ok || setter.SetInitialPassword(body.Password) != nil {
				requestLogger(r).Warn("admin password setup failed", "source", sourceKind(r))
				fail(500, "api.internal")
				return
			}
			requestLogger(r).Info("admin password set", "source", sourceKind(r))
			password = body.Password
			a.ClearSessions()
			if issue("password") {
				writeJSON(w, 200, map[string]bool{"ok": true})
			}
			return
		}
		if serveAsset(w, r) {
			return
		}
		switch r.URL.Path {
		case "/auth/once":
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Referrer-Policy", "no-referrer")
			if !method("GET") {
				return
			}
			if a.consume(r.URL.Query().Get("t")) {
				if !issue("passphrase") {
					return
				}
				log.Info("admin login", "source", sourceKind(r), "auth", "passphrase")
				// 外のアプリから始まった移動の 303 は「外から始まった移動」のまま移り先まで続き、SameSite=Strict の Cookie が付かない。
				// 同じオリジンの HTML から移れば、移り先の要求は同じサイトから始まる。スクリプトは使わず（JS が切れていても動く）、meta refresh とリンクにする。
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				fmt.Fprintf(w, `<!doctype html><html lang="%s"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><meta http-equiv="refresh" content="0;url=/"><title>IRL Live Keeper</title></head><body><p><a href="/">%s</a></p></body></html>`, lang, html.EscapeString(i18n.UI(lang)["once_open"]))
			} else {
				http.Redirect(w, r, "/?login", 303)
			}
			return
		case "/api/login":
			if !method("POST") {
				return
			}
			if r.Header.Get(headerName) != "1" {
				fail(403, "api.forbidden")
				return
			}
			_, wait := a.checkPassword(r, nil)
			if waiting(wait) {
				return
			}
			var body struct {
				Password string `json:"password"`
			}
			d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
			if d.Decode(&body) != nil {
				fail(400, "api.invalid")
				return
			}
			var extra any
			if d.Decode(&extra) != io.EOF {
				fail(400, "api.invalid")
				return
			}
			ok, wait := a.checkPassword(r, func() bool { return currentPassword != "" && equalHashed(body.Password, currentPassword) == 1 })
			if waiting(wait) {
				return
			}
			if !ok {
				fail(401, "api.wrong_password")
				return
			}
			if issue("password") {
				log.Info("admin login", "source", sourceKind(r), "auth", "password")
				writeJSON(w, 200, map[string]bool{"ok": true})
			}
			return
		}
		_, _, known := route(r.URL.Path)
		if !known && r.URL.Path != "/" && r.URL.Path != "/api/logout" {
			fail(404, "api.not_found")
			return
		}
		valid := false
		c, err := r.Cookie(name)
		if err == nil {
			if until, ok := a.session(c.Value); ok {
				valid = true
				http.SetCookie(w, cookie(name, c.Value, until))
			}
		}
		if r.URL.Path == "/" {
			if !method("GET") {
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			if !valid || r.URL.Query().Has("login") {
				servePage(w, b, true)
			} else {
				servePage(w, b, false, false, sourceKind(r) == "local")
			}
			return
		}
		if !valid {
			ok := false
			if len(r.Header.Values("Authorization")) > 0 {
				var wait time.Duration
				ok, wait = a.checkPassword(r, func() bool { return authorized(r, currentPassword) })
				if waiting(wait) {
					return
				}
			}
			if !ok {
				fail(401, "api.unauthorized")
				return
			}
		}
		if r.URL.Path == "/api/phone-link" {
			servePhoneLink(w, r, b, a, port, lang)
			return
		}
		if valid {
			r = r.WithContext(context.WithValue(r.Context(), settingsSessionKey{}, c.Value))
		}
		if r.URL.Path == "/api/logout" {
			if !method("POST") {
				return
			}
			if r.Header.Get(headerName) != "1" {
				fail(403, "api.forbidden")
				return
			}
			a.mu.Lock()
			authMethod := "password"
			if c != nil {
				delete(a.sessions, c.Value)
				if method := a.sessionAuth[c.Value]; method != "" {
					authMethod = method
				}
				delete(a.sessionAuth, c.Value)
			}
			a.mu.Unlock()
			log.Info("admin logout", "source", sourceKind(r), "auth", authMethod)
			expired := cookie(name, "", time.Unix(1, 0))
			expired.MaxAge = -1
			http.SetCookie(w, expired)
			writeJSON(w, 200, map[string]bool{"ok": true})
			return
		}
		if r.URL.Path == "/api/events" {
			if events == nil {
				fail(503, "api.stopped")
				return
			}
			if !method("GET") {
				return
			}
			events.ServeHTTP(w, r)
			return
		}
		api.ServeHTTP(w, r)
	})
}

// SettingsSession は認証済み Cookie のセッションだけを引き継ぐ。
type settingsSessionKey struct{}

func SettingsSession(r *http.Request) string {
	v, _ := r.Context().Value(settingsSessionKey{}).(string)
	return v
}
func (a *Auth) KeepSession(token string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for k := range a.sessions {
		if k != token {
			delete(a.sessions, k)
			delete(a.sessionAuth, k)
		}
	}
}
