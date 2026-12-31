package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/khushmeeet/nightlight/server/internal/auth"
	"github.com/khushmeeet/nightlight/server/internal/config"
	"github.com/khushmeeet/nightlight/server/internal/game/catalogue"
	"github.com/khushmeeet/nightlight/server/internal/mail"
	"github.com/khushmeeet/nightlight/server/internal/presence"
	"github.com/khushmeeet/nightlight/server/internal/store"
	"github.com/khushmeeet/nightlight/server/internal/store/storetest"
	"github.com/khushmeeet/nightlight/server/internal/table"
)

// harness runs the API against a fresh database.
type harness struct {
	t     *testing.T
	api   *Server
	srv   *httptest.Server
	mail  *fakeMail
	store *store.Store
	db    *storetest.DB
	// tables and hub are the running server's, replaced by restart.
	tables *table.Registry
	hub    *presence.Hub
	// hijacked are the server's live WebSocket connections, for exit.
	mu       sync.Mutex
	hijacked []net.Conn
	// ahead moves the API's clock forward, for tests of things that
	// happen after a while.
	ahead atomic.Int64
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	st, db := storetest.NewWithControl(t)
	h := &harness{t: t, mail: &fakeMail{}, store: st, db: db}
	h.start()
	t.Cleanup(func() { h.stop() })
	return h
}

// start runs the server on the harness's database, as the server does
// when it starts: tables saved before are loaded when players come back.
func (h *harness) start() {
	base, _ := url.Parse("http://nightlight.test")
	cfg := config.Config{
		BaseURL:    base,
		SessionTTL: 24 * time.Hour,
		Secret:     []byte("test-secret-test-secret-test-secret"),
		Dev:        true,
	}
	log := slog.New(slog.DiscardHandler)
	games := catalogue.Games(nil)
	signer := auth.NewSigner(cfg.Secret)
	h.hub = presence.NewHub(h.store, log)
	h.tables = table.NewRegistry(games, signer, table.Options{Store: h.store, Presence: h.hub, Log: log})
	h.api = New(cfg, Deps{Store: h.store, Mail: h.mail, Games: games, Tables: h.tables, Presence: h.hub, Signer: signer, Log: log})
	h.api.now = func() time.Time { return time.Now().Add(time.Duration(h.ahead.Load())) }
	h.srv = httptest.NewUnstartedServer(h.api.Handler())
	h.srv.Config.ConnState = func(c net.Conn, s http.ConnState) {
		if s == http.StateHijacked {
			h.mu.Lock()
			h.hijacked = append(h.hijacked, c)
			h.mu.Unlock()
		}
	}
	h.srv.Start()
}

// exit drops every live connection at once, as the process exiting does:
// whatever the server hasn't sent by then is lost.
func (h *harness) exit() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, c := range h.hijacked {
		c.Close()
	}
	h.hijacked = nil
}

// stop stops the server in the order main does.
func (h *harness) stop() {
	h.tables.Shutdown(context.Background())
	h.hub.Close()
	h.srv.Close()
	h.api.Wait()
}

// restart stops the server and starts a new one on the same database, as
// a deploy does. The new one listens at a new address.
func (h *harness) restart() {
	h.t.Helper()
	h.stop()
	h.start()
}

// client is a user agent; with a token it acts as a signed-in member.
type client struct {
	h     *harness
	token string
}

func (h *harness) anon() *client { return &client{h: h} }

// signup creates a member whose email and password derive from handle.
func (h *harness) signup(handle string) (*client, account) {
	h.t.Helper()
	var res sessionResponse
	h.anon().must(http.StatusCreated, "POST", "/api/auth/signup", map[string]string{
		"email": handle + "@example.com", "password": "password-" + handle, "name": handle, "handle": handle,
	}, &res)
	return &client{h: h, token: res.Token}, res.User
}

type response struct {
	status int
	header http.Header
	body   []byte
}

func (c *client) do(method, path string, body any) response {
	c.h.t.Helper()
	return c.doWith(method, path, body, nil)
}

// doWith makes a request with extra headers.
func (c *client) doWith(method, path string, body any, headers map[string]string) response {
	c.h.t.Helper()
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			c.h.t.Fatal(err)
		}
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, c.h.srv.URL+path, r)
	if err != nil {
		c.h.t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		c.h.t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return response{status: resp.StatusCode, header: resp.Header, body: b}
}

// must makes a request, fails the test unless it gets want, and decodes
// the body into out when out is not nil.
func (c *client) must(want int, method, path string, body, out any) response {
	c.h.t.Helper()
	res := c.do(method, path, body)
	if res.status != want {
		c.h.t.Fatalf("%s %s: status %d, want %d; body %s", method, path, res.status, want, res.body)
	}
	if out != nil {
		if err := json.Unmarshal(res.body, out); err != nil {
			c.h.t.Fatalf("%s %s: decode %s: %v", method, path, res.body, err)
		}
	}
	return res
}

// errorOf returns the error code and field of an error response.
func (r response) errorOf(t *testing.T) (code, field string) {
	t.Helper()
	var body struct{ Error Error }
	if err := json.Unmarshal(r.body, &body); err != nil {
		t.Fatalf("not an error response: %s", r.body)
	}
	return body.Error.Code, body.Error.Field
}

type fakeMail struct {
	mu   sync.Mutex
	sent []mail.Message
}

func (f *fakeMail) Send(_ context.Context, m mail.Message) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, m)
	return nil
}

func (f *fakeMail) messages() []mail.Message {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]mail.Message(nil), f.sent...)
}

func TestSignupAndLogin(t *testing.T) {
	h := newHarness(t)
	theo, acct := h.signup("theo")
	if acct.Handle != "theo" || acct.Email != "theo@example.com" || acct.AvatarColour == "" {
		t.Fatalf("unexpected account %+v", acct)
	}

	var me meResponse
	theo.must(http.StatusOK, "GET", "/api/me", nil, &me)
	if me.ID != acct.ID || me.Badges != (badges{}) || len(me.PlayCounts) != 0 {
		t.Fatalf("unexpected /me %+v", me)
	}

	// Handles are unique, ignoring case. Emails needn't be, so signing up
	// never tells whether an email has an account.
	res := h.anon().must(http.StatusBadRequest, "POST", "/api/auth/signup", map[string]string{
		"email": "other@example.com", "password": "password-x", "name": "Other", "handle": "@THEO",
	}, nil)
	if code, field := res.errorOf(t); code != "invalid" || field != "handle" {
		t.Errorf("taken handle: code %q field %q", code, field)
	}
	h.anon().must(http.StatusCreated, "POST", "/api/auth/signup", map[string]string{
		"email": "THEO@example.com", "password": "password-x", "name": "Other", "handle": "other",
	}, nil)

	res = h.anon().must(http.StatusUnauthorized, "POST", "/api/auth/login", map[string]string{"login": "theo@example.com", "password": "nope-nope"}, nil)
	if code, _ := res.errorOf(t); code != "bad_login" {
		t.Errorf("bad password: code %q", code)
	}
	h.anon().must(http.StatusUnauthorized, "POST", "/api/auth/login", map[string]string{"login": "nobody@example.com", "password": "nope-nope"}, nil)

	h.anon().must(http.StatusUnauthorized, "POST", "/api/auth/login", map[string]string{"login": "nobody", "password": "nope-nope"}, nil)

	// Theo signs in by email or by handle, with or without the @.
	for _, name := range []string{"@Theo", " theo "} {
		var login sessionResponse
		h.anon().must(http.StatusOK, "POST", "/api/auth/login", map[string]string{"login": name, "password": "password-theo"}, &login)
		if login.User.ID != acct.ID {
			t.Fatalf("login as %q: %+v", name, login.User)
		}
	}
	var login sessionResponse
	res = h.anon().must(http.StatusOK, "POST", "/api/auth/login", map[string]string{"login": " Theo@Example.com ", "password": "password-theo"}, &login)
	if login.User.ID != acct.ID || login.Token == "" {
		t.Fatalf("unexpected login %+v", login)
	}
	if c := res.header.Get("Set-Cookie"); !strings.Contains(c, "HttpOnly") {
		t.Errorf("session cookie should be HttpOnly: %q", c)
	}

	// The session cookie works as well as the bearer token.
	req, _ := http.NewRequest("GET", h.srv.URL+"/api/me", nil)
	req.AddCookie(&http.Cookie{Name: sessionCookie, Value: login.Token})
	if resp, err := http.DefaultClient.Do(req); err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("cookie auth: %v %v", resp.Status, err)
	}

	h.anon().must(http.StatusUnauthorized, "GET", "/api/me", nil, nil)
	(&client{h: h, token: "forged"}).must(http.StatusUnauthorized, "GET", "/api/me", nil, nil)
}

func TestSessions(t *testing.T) {
	h := newHarness(t)
	laptop, _ := h.signup("ada")
	var login sessionResponse
	h.anon().must(http.StatusOK, "POST", "/api/auth/login", map[string]string{"login": "ada@example.com", "password": "password-ada"}, &login)
	phone := &client{h: h, token: login.Token}

	var list []sessionInfo
	laptop.must(http.StatusOK, "GET", "/api/auth/sessions", nil, &list)
	if len(list) != 2 {
		t.Fatalf("want 2 sessions, got %+v", list)
	}
	var other sessionInfo
	for _, s := range list {
		if !s.Current {
			other = s
		}
	}
	laptop.must(http.StatusNoContent, "DELETE", "/api/auth/sessions/"+itoa(other.ID), nil, nil)
	phone.must(http.StatusUnauthorized, "GET", "/api/me", nil, nil)
	laptop.must(http.StatusNotFound, "DELETE", "/api/auth/sessions/"+itoa(other.ID), nil, nil)

	laptop.must(http.StatusNoContent, "POST", "/api/auth/logout", nil, nil)
	laptop.must(http.StatusUnauthorized, "GET", "/api/me", nil, nil)
}

func TestPasswordReset(t *testing.T) {
	h := newHarness(t)
	old, _ := h.signup("mira")

	// Same reply for a known and an unknown email.
	for _, email := range []string{"mira@example.com", "ghost@example.com"} {
		res := h.anon().must(http.StatusAccepted, "POST", "/api/auth/forgot-password", map[string]string{"email": email}, nil)
		if string(res.body) != "{\"ok\":true}\n" {
			t.Errorf("forgot-password %s: body %s", email, res.body)
		}
	}
	h.api.Wait()
	sent := h.mail.messages()
	if len(sent) != 1 || sent[0].To != "mira@example.com" {
		t.Fatalf("want one email to mira, got %+v", sent)
	}
	code := extractCode(t, sent[0].Text)

	h.anon().must(http.StatusBadRequest, "POST", "/api/auth/reset-password", map[string]string{"code": code, "password": "short"}, nil)
	var res sessionResponse
	h.anon().must(http.StatusOK, "POST", "/api/auth/reset-password", map[string]string{"code": code, "password": "a-new-password"}, &res)

	// A reset signs out every other device, and its link works once.
	old.must(http.StatusUnauthorized, "GET", "/api/me", nil, nil)
	(&client{h: h, token: res.Token}).must(http.StatusOK, "GET", "/api/me", nil, nil)
	r := h.anon().must(http.StatusBadRequest, "POST", "/api/auth/reset-password", map[string]string{"code": code, "password": "another-password"}, nil)
	if c, _ := r.errorOf(t); c != "invalid_code" {
		t.Errorf("reused code: %q", c)
	}
	h.anon().must(http.StatusOK, "POST", "/api/auth/login", map[string]string{"login": "mira@example.com", "password": "a-new-password"}, nil)
}

func TestForgotPasswordIsRateLimited(t *testing.T) {
	h := newHarness(t)
	for range 3 {
		h.anon().must(http.StatusAccepted, "POST", "/api/auth/forgot-password", map[string]string{"email": "mira@example.com"}, nil)
	}
	res := h.anon().must(http.StatusTooManyRequests, "POST", "/api/auth/forgot-password", map[string]string{"email": "mira@example.com"}, nil)
	if res.header.Get("Retry-After") == "" {
		t.Error("429 should carry Retry-After")
	}
	h.api.Wait()
}

func TestChangePassword(t *testing.T) {
	h := newHarness(t)
	laptop, _ := h.signup("ada")
	var login sessionResponse
	h.anon().must(http.StatusOK, "POST", "/api/auth/login", map[string]string{"login": "ada@example.com", "password": "password-ada"}, &login)
	phone := &client{h: h, token: login.Token}

	res := laptop.must(http.StatusBadRequest, "POST", "/api/auth/change-password", map[string]string{"currentPassword": "wrong-one", "newPassword": "brand-new-pw"}, nil)
	if _, field := res.errorOf(t); field != "currentPassword" {
		t.Errorf("field %q", field)
	}
	laptop.must(http.StatusNoContent, "POST", "/api/auth/change-password", map[string]string{"currentPassword": "password-ada", "newPassword": "brand-new-pw"}, nil)
	laptop.must(http.StatusOK, "GET", "/api/me", nil, nil)
	phone.must(http.StatusUnauthorized, "GET", "/api/me", nil, nil)
	h.anon().must(http.StatusOK, "POST", "/api/auth/login", map[string]string{"login": "ada@example.com", "password": "brand-new-pw"}, nil)
}

func TestUpdateAndDeleteMe(t *testing.T) {
	h := newHarness(t)
	ada, _ := h.signup("ada")
	h.signup("bob")

	var acct account
	ada.must(http.StatusOK, "PATCH", "/api/me", map[string]string{"name": "  Ada  L. ", "handle": "Ada_L", "avatarColour": "#ABCDEF"}, &acct)
	if acct.Name != "Ada L." || acct.Handle != "ada_l" || acct.AvatarColour != "#abcdef" {
		t.Fatalf("unexpected update %+v", acct)
	}
	ada.must(http.StatusBadRequest, "PATCH", "/api/me", map[string]string{"handle": "bob"}, nil)
	ada.must(http.StatusBadRequest, "PATCH", "/api/me", map[string]string{"avatarColour": "red"}, nil)

	ada.must(http.StatusBadRequest, "DELETE", "/api/me", map[string]string{"password": "wrong-one"}, nil)
	ada.must(http.StatusNoContent, "DELETE", "/api/me", map[string]string{"password": "password-ada"}, nil)
	ada.must(http.StatusUnauthorized, "GET", "/api/me", nil, nil)
	h.anon().must(http.StatusUnauthorized, "POST", "/api/auth/login", map[string]string{"login": "ada@example.com", "password": "password-ada"}, nil)
}

func TestUserSearchAndProfiles(t *testing.T) {
	h := newHarness(t)
	ada, _ := h.signup("ada")
	h.signup("adrian")
	h.signup("a_d_x")
	h.signup("bob")

	var found []profile
	ada.must(http.StatusOK, "GET", "/api/users/search?q=@ad", nil, &found)
	if len(found) != 1 || found[0].Handle != "adrian" || found[0].Relation != store.RelationNone {
		t.Fatalf("prefix search: %+v", found)
	}
	// An underscore in the query is literal, not a LIKE wildcard.
	ada.must(http.StatusOK, "GET", "/api/users/search?q=a_", nil, &found)
	if len(found) != 1 || found[0].Handle != "a_d_x" {
		t.Fatalf("underscore search: %+v", found)
	}
	// Members are found by handle only, never by email.
	for _, q := range []string{"bob@example.com", "BOB@example.com", "%25", "b%25"} {
		ada.must(http.StatusOK, "GET", "/api/users/search?q="+q, nil, &found)
		if len(found) != 0 {
			t.Fatalf("search %q: %+v", q, found)
		}
	}
	res := ada.must(http.StatusBadRequest, "POST", "/api/friend-requests", map[string]string{"email": "bob@example.com"}, nil)
	if _, field := res.errorOf(t); field != "handle" {
		t.Fatalf("friend request by email: %s", res.body)
	}

	var p struct {
		profile
		PlayCounts map[string]int `json:"playCounts"`
	}
	ada.must(http.StatusOK, "GET", "/api/users/bob", nil, &p)
	if p.Handle != "bob" || p.PlayCounts == nil {
		t.Fatalf("profile: %+v", p)
	}
	ada.must(http.StatusNotFound, "GET", "/api/users/nobody", nil, nil)

	var link profile
	h.anon().must(http.StatusOK, "GET", "/api/add/bob", nil, &link)
	if link.Handle != "bob" || link.Relation != "" {
		t.Fatalf("anonymous friend link: %+v", link)
	}
	ada.must(http.StatusOK, "GET", "/api/add/ada", nil, &link)
	if link.Relation != store.RelationSelf {
		t.Fatalf("own friend link: %+v", link)
	}
}

func TestCrossOriginRequestsAreRejected(t *testing.T) {
	h := newHarness(t)
	req, _ := http.NewRequest("POST", h.srv.URL+"/api/auth/login", bytes.NewReader([]byte(`{}`)))
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	req.Header.Set("Origin", "https://evil.example")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("status %d, want 403", resp.StatusCode)
	}
}

func TestUnknownRoute(t *testing.T) {
	h := newHarness(t)
	res := h.anon().must(http.StatusNotFound, "GET", "/api/nope", nil, nil)
	if code, _ := res.errorOf(t); code != "not_found" {
		t.Fatalf("code %q", code)
	}
}

// extractCode pulls the reset code out of a reset email's link.
func extractCode(t *testing.T, text string) string {
	t.Helper()
	_, code, ok := strings.Cut(text, "code=")
	if !ok {
		t.Fatalf("no reset link in %q", text)
	}
	code, _, _ = strings.Cut(code, "\n")
	return code
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

func TestLoginIsRateLimited(t *testing.T) {
	h := newHarness(t)
	h.signup("theo")
	wrong := map[string]string{"login": "theo@example.com", "password": "nope-nope"}
	for range 10 {
		h.anon().must(http.StatusUnauthorized, "POST", "/api/auth/login", wrong, nil)
	}
	res := h.anon().must(http.StatusTooManyRequests, "POST", "/api/auth/login", wrong, nil)
	if got := res.header.Get("Retry-After"); got != "300" {
		t.Errorf("Retry-After %q", got)
	}
	// Other accounts are not locked out by attempts on Theo's.
	h.anon().must(http.StatusUnauthorized, "POST", "/api/auth/login", map[string]string{"login": "mia@example.com", "password": "nope-nope"}, nil)
}

func TestDeletingThisSessionSignsOut(t *testing.T) {
	h := newHarness(t)
	laptop, _ := h.signup("ada")
	var login sessionResponse
	h.anon().must(http.StatusOK, "POST", "/api/auth/login", map[string]string{"login": "ada@example.com", "password": "password-ada"}, &login)
	phone := &client{h: h, token: login.Token}

	var list []sessionInfo
	laptop.must(http.StatusOK, "GET", "/api/auth/sessions", nil, &list)
	for _, s := range list {
		if !s.Current {
			// Signing out another device leaves this one's cookie alone.
			res := laptop.must(http.StatusNoContent, "DELETE", "/api/auth/sessions/"+itoa(s.ID), nil, nil)
			if c := res.header.Get("Set-Cookie"); c != "" {
				t.Errorf("deleting another session set a cookie: %q", c)
			}
		}
	}
	phone.must(http.StatusUnauthorized, "GET", "/api/me", nil, nil)

	for _, s := range list {
		if s.Current {
			res := laptop.must(http.StatusNoContent, "DELETE", "/api/auth/sessions/"+itoa(s.ID), nil, nil)
			if c := res.header.Get("Set-Cookie"); !strings.Contains(c, sessionCookie+"=;") || !strings.Contains(c, "Max-Age=0") {
				t.Errorf("deleting this session should clear its cookie: %q", c)
			}
		}
	}
	laptop.must(http.StatusUnauthorized, "GET", "/api/me", nil, nil)
}

func TestSessionsAreTouchedHourly(t *testing.T) {
	h := newHarness(t)
	ada, _ := h.signup("ada")
	lastUsed := func() time.Time {
		t.Helper()
		var list []sessionInfo
		ada.must(http.StatusOK, "GET", "/api/auth/sessions", nil, &list)
		return list[0].LastUsedAt
	}

	first := lastUsed()
	ada.must(http.StatusOK, "GET", "/api/me", nil, nil)
	if got := lastUsed(); !got.Equal(first) {
		t.Fatalf("a session used again within the hour is not written to: %v then %v", first, got)
	}
	h.ahead.Store(int64(2 * time.Hour))
	ada.must(http.StatusOK, "GET", "/api/me", nil, nil)
	if got := lastUsed(); !got.After(first) {
		t.Fatalf("a session used after an hour is touched: %v then %v", first, got)
	}
}

func TestSessionCookieIsRenewed(t *testing.T) {
	h := newHarness(t)
	ada, _ := h.signup("ada")
	web := map[string]string{"Cookie": sessionCookie + "=" + ada.token}
	if r := h.anon().doWith("GET", "/api/me", nil, web); r.status != http.StatusOK || r.header.Get("Set-Cookie") != "" {
		t.Fatalf("a session used within the hour keeps its cookie: %d %q", r.status, r.header.Get("Set-Cookie"))
	}

	// Once the session is extended, so is the cookie.
	h.ahead.Store(int64(2 * time.Hour))
	r := h.anon().doWith("GET", "/api/me", nil, web)
	c, err := http.ParseSetCookie(r.header.Get("Set-Cookie"))
	if err != nil || c.Name != sessionCookie || c.Value != ada.token || c.MaxAge != int((24*time.Hour).Seconds()) || !c.HttpOnly {
		t.Fatalf("renewed cookie %+v, %v", c, err)
	}
	// An app that sends its token in a header gets no cookie.
	h.ahead.Store(int64(4 * time.Hour))
	if r := ada.do("GET", "/api/me", nil); r.status != http.StatusOK || r.header.Get("Set-Cookie") != "" {
		t.Fatalf("a bearer token got a cookie: %q", r.header.Get("Set-Cookie"))
	}
}

func TestSharedEmails(t *testing.T) {
	h := newHarness(t)
	signup := func(handle, password string) account {
		t.Helper()
		var res sessionResponse
		h.anon().must(http.StatusCreated, "POST", "/api/auth/signup", map[string]string{
			"email": "family@example.com", "password": password, "name": handle, "handle": handle,
		}, &res)
		return res.User
	}
	mum, kid := signup("mum", "password-mum"), signup("kid", "password-kid")
	login := func(name, password string) response {
		t.Helper()
		return h.anon().do("POST", "/api/auth/login", map[string]string{"login": name, "password": password})
	}

	// The email and password together pick the account.
	for _, c := range []struct {
		password string
		want     int64
	}{{"password-mum", mum.ID}, {"password-kid", kid.ID}} {
		var res sessionResponse
		if r := login("family@example.com", c.password); r.status != http.StatusOK || json.Unmarshal(r.body, &res) != nil || res.User.ID != c.want {
			t.Fatalf("login with %s: %d %s", c.password, r.status, r.body)
		}
	}
	if code, _ := login("family@example.com", "password-dad").errorOf(t); code != "bad_login" {
		t.Fatalf("wrong password: %s", code)
	}

	// With the same password too, only the handle can tell them apart.
	signup("twin", "password-kid")
	if r := login("family@example.com", "password-kid"); r.status != http.StatusConflict {
		t.Fatalf("ambiguous login: %d %s", r.status, r.body)
	}
	if r := login("twin", "password-kid"); r.status != http.StatusOK {
		t.Fatalf("login by handle: %d %s", r.status, r.body)
	}

	// One reset email carries a link for each account.
	h.anon().must(http.StatusAccepted, "POST", "/api/auth/forgot-password", map[string]string{"email": "family@example.com"}, nil)
	h.api.Wait()
	sent := h.mail.messages()
	if len(sent) != 1 || sent[0].To != "family@example.com" {
		t.Fatalf("want one email to the family, got %+v", sent)
	}
	text := sent[0].Text
	for _, handle := range []string{"@mum", "@kid", "@twin"} {
		if !strings.Contains(text, handle+" (") {
			t.Fatalf("reset email lacks %s:\n%s", handle, text)
		}
	}
	// The link under the twin's handle resets only the twin's password.
	_, rest, _ := strings.Cut(text, "@twin (")
	h.anon().must(http.StatusOK, "POST", "/api/auth/reset-password", map[string]string{
		"code": extractCode(t, rest), "password": "twin-new-password",
	}, nil)
	if r := login("family@example.com", "password-kid"); r.status != http.StatusOK {
		t.Fatalf("after the twin's reset, the kid's password names one account: %d %s", r.status, r.body)
	}
	if r := login("twin", "twin-new-password"); r.status != http.StatusOK {
		t.Fatalf("twin's new password: %d", r.status)
	}

	// Only the first three accounts on an email sign in with it, so a
	// sign-in by email costs the same however many share it.
	signup("gran", "password-gran")
	if r := login("family@example.com", "password-gran"); r.status != http.StatusUnauthorized {
		t.Fatalf("the fourth account by email: %d %s", r.status, r.body)
	}
	if r := login("gran", "password-gran"); r.status != http.StatusOK {
		t.Fatalf("the fourth account by handle: %d %s", r.status, r.body)
	}

}

func TestPasswordGuessesCountPerAccount(t *testing.T) {
	h := newHarness(t)
	signup := func(handle string) *client {
		t.Helper()
		var res sessionResponse
		h.anon().must(http.StatusCreated, "POST", "/api/auth/signup", map[string]string{
			"email": "home@example.com", "password": "password-" + handle, "name": handle, "handle": handle,
		}, &res)
		return &client{h: h, token: res.Token}
	}
	theo, mia := signup("theo"), signup("mia")
	wrong := func(name string) int {
		t.Helper()
		return h.anon().do("POST", "/api/auth/login", map[string]string{"login": name, "password": "nope-nope"}).status
	}

	// Guesses at Theo count together, by handle and by email.
	for range 5 {
		if s := wrong("theo"); s != http.StatusUnauthorized {
			t.Fatalf("by handle: %d", s)
		}
		if s := wrong("home@example.com"); s != http.StatusUnauthorized {
			t.Fatalf("by email: %d", s)
		}
	}
	if s := wrong("@Theo"); s != http.StatusTooManyRequests {
		t.Fatalf("an eleventh guess at Theo: %d", s)
	}
	theo.must(http.StatusTooManyRequests, "POST", "/api/auth/change-password", map[string]string{
		"currentPassword": "nope-nope", "newPassword": "another-password",
	}, nil)

	// Mia shares the email but not Theo's limit.
	h.anon().must(http.StatusOK, "POST", "/api/auth/login", map[string]string{"login": "mia", "password": "password-mia"}, nil)
	mia.must(http.StatusBadRequest, "POST", "/api/auth/change-password", map[string]string{
		"currentPassword": "nope-nope", "newPassword": "another-password",
	}, nil)
	mia.must(http.StatusBadRequest, "DELETE", "/api/me", map[string]string{"password": "nope-nope"}, nil)
}

func TestSignInWorkIsTheSameForEveryEmail(t *testing.T) {
	h := newHarness(t)
	for _, handle := range []string{"ann", "ben", "cal", "dot"} {
		h.anon().must(http.StatusCreated, "POST", "/api/auth/signup", map[string]string{
			"email": "many@example.com", "password": "password-" + handle, "name": handle, "handle": handle,
		}, nil)
	}
	h.signup("eve")
	// However many accounts an email has, a sign-in with it makes the
	// same number of password checks, so it costs the same and takes as
	// long; a handle names one account and takes one.
	for _, c := range []struct {
		login string
		want  int64
	}{
		{"nobody@example.com", emailLogins},
		{"eve@example.com", emailLogins},
		{"many@example.com", emailLogins},
		{"eve", 1},
		{"nobody", 1},
	} {
		before := h.api.signInChecks.Load()
		h.anon().must(http.StatusUnauthorized, "POST", "/api/auth/login", map[string]string{"login": c.login, "password": "nope-nope"}, nil)
		if got := h.api.signInChecks.Load() - before; got != c.want {
			t.Errorf("signing in as %s made %d checks, want %d", c.login, got, c.want)
		}
	}
}

// TestPasswordsWait takes up every turn at checking passwords. Whatever needs
// one says that it is busy, and has changed nothing; all else goes on.
func TestPasswordsWait(t *testing.T) {
	h := newHarness(t)
	ann, _ := h.signup("ann")
	defer func(d time.Duration) { auth.MaxWait = d }(auth.MaxWait)
	auth.MaxWait = 20 * time.Millisecond
	var held []auth.Turn
	for {
		turn, err := auth.TakeTurn(t.Context())
		if err != nil {
			break
		}
		held = append(held, turn)
	}
	for _, c := range []struct {
		method, path string
		body         map[string]string
	}{
		{"POST", "/api/auth/login", map[string]string{"login": "ann", "password": "password-ann"}},
		{"POST", "/api/auth/signup", map[string]string{"email": "ben@example.com", "password": "password-ben", "name": "Ben", "handle": "ben"}},
		{"POST", "/api/auth/reset-password", map[string]string{"code": "abc", "password": "password-new"}},
		{"POST", "/api/auth/change-password", map[string]string{"currentPassword": "password-ann", "newPassword": "password-new"}},
		{"DELETE", "/api/me", map[string]string{"password": "password-ann"}},
	} {
		res := ann.must(http.StatusServiceUnavailable, c.method, c.path, c.body, nil)
		if code, _ := res.errorOf(t); code != "busy" || res.header.Get("Retry-After") == "" {
			t.Errorf("%s %s: code %q, headers %v", c.method, c.path, code, res.header)
		}
	}
	ann.must(http.StatusOK, "GET", "/api/me", nil, nil)
	for _, turn := range held {
		turn.End()
	}
	h.anon().must(http.StatusOK, "POST", "/api/auth/login", map[string]string{"login": "ann", "password": "password-ann"}, nil)
	h.anon().must(http.StatusUnauthorized, "POST", "/api/auth/login", map[string]string{"login": "ben", "password": "password-ben"}, nil)
}

// whileWaiting takes every turn at hashing passwords, makes a request that
// needs one, and calls meanwhile once the request waits for its turn.
func (c *client) whileWaiting(method, path string, body any, meanwhile func()) response {
	c.h.t.Helper()
	var held []auth.Turn
	for range runtime.GOMAXPROCS(0) {
		turn, err := auth.TakeTurn(c.h.t.Context())
		if err != nil {
			c.h.t.Fatal(err)
		}
		held = append(held, turn)
	}
	answered := make(chan response)
	go func() {
		defer close(answered)
		answered <- c.do(method, path, body)
	}()
	time.Sleep(300 * time.Millisecond) // until it waits
	meanwhile()
	for _, turn := range held {
		turn.End()
	}
	return <-answered
}

// TestResetWhileWaiting has a member reset their password while someone who
// knows the old one, and has a session of theirs, waits for it to be checked.
// The old password must be of no use any more.
func TestResetWhileWaiting(t *testing.T) {
	h := newHarness(t)
	for _, c := range []struct {
		name, method, path string
		body               func(handle string) map[string]string
	}{
		{"login", "POST", "/api/auth/login", func(handle string) map[string]string {
			return map[string]string{"login": handle, "password": "password-" + handle}
		}},
		{"change", "POST", "/api/auth/change-password", func(handle string) map[string]string {
			return map[string]string{"currentPassword": "password-" + handle, "newPassword": "password-stolen"}
		}},
		{"delete", "DELETE", "/api/me", func(handle string) map[string]string {
			return map[string]string{"password": "password-" + handle}
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			intruder, owner := h.signup(c.name)
			var tb struct{ Slug string }
			intruder.must(http.StatusCreated, "POST", "/api/tables", map[string]any{"game": "four-in-a-row"}, &tb)
			hash := auth.Turn{}.Hash("password-reset")
			code := auth.NewToken()
			if err := h.store.CreatePasswordReset(t.Context(), owner.ID, auth.HashToken(code), time.Hour); err != nil {
				t.Fatal(err)
			}
			res := intruder.whileWaiting(c.method, c.path, c.body(c.name), func() {
				if _, err := h.store.ResetPassword(t.Context(), auth.HashToken(code), hash); err != nil {
					t.Fatal(err)
				}
			})
			if res.status != http.StatusUnauthorized {
				t.Errorf("the old password still works: %d %s", res.status, res.body)
			}
			var back sessionResponse
			h.anon().must(http.StatusOK, "POST", "/api/auth/login", map[string]string{"login": c.name, "password": "password-reset"}, &back)
			var mine []struct{ Slug string }
			(&client{h: h, token: back.Token}).must(http.StatusOK, "GET", "/api/tables/mine", nil, &mine)
			if len(mine) != 1 || mine[0].Slug != tb.Slug {
				t.Errorf("the owner's tables are now %v", mine)
			}
		})
	}
}

// TestChangePasswordTwice has a member press the button twice. The second
// request finds the password changed, but that's no reason to sign in again.
func TestChangePasswordTwice(t *testing.T) {
	h := newHarness(t)
	ann, _ := h.signup("ann")
	sess, user, err := h.store.SessionByToken(t.Context(), auth.HashToken(ann.token))
	if err != nil {
		t.Fatal(err)
	}
	hash := auth.Turn{}.Hash("password-new")
	body := map[string]string{"currentPassword": "password-ann", "newPassword": "password-new"}
	res := ann.whileWaiting("POST", "/api/auth/change-password", body, func() {
		if err := h.store.SetPassword(t.Context(), user, hash, sess.ID); err != nil {
			t.Fatal(err)
		}
	})
	if code, _ := res.errorOf(t); res.status != http.StatusConflict || code != "password_changed" {
		t.Errorf("the second request got %d %s", res.status, res.body)
	}
	ann.must(http.StatusOK, "GET", "/api/me", nil, nil)
}

// TestBusyIsNoAttempt has people try again as often as they are told that
// the server is busy, or before it says so. None of it is held against them.
func TestBusyIsNoAttempt(t *testing.T) {
	h := newHarness(t)
	ann, _ := h.signup("ann")
	defer func(d time.Duration) { auth.MaxWait = d }(auth.MaxWait)
	auth.MaxWait = time.Millisecond
	var held []auth.Turn
	for range runtime.GOMAXPROCS(0) {
		turn, err := auth.TakeTurn(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		held = append(held, turn)
	}
	requests := []struct {
		method, path string
		body         map[string]string
	}{
		{"POST", "/api/auth/login", map[string]string{"login": "ann", "password": "password-ann"}},
		{"POST", "/api/auth/signup", map[string]string{"email": "ben@example.com", "password": "password-ben", "name": "Ben", "handle": "ben"}},
		{"POST", "/api/auth/reset-password", map[string]string{"code": "abc", "password": "password-new"}},
		{"POST", "/api/auth/change-password", map[string]string{"currentPassword": "password-ann", "newPassword": "password-new"}},
		{"DELETE", "/api/me", map[string]string{"password": "password-ann"}},
	}
	for range 60 { // more than any limit
		for _, r := range requests {
			ann.must(http.StatusServiceUnavailable, r.method, r.path, r.body, nil)
		}
	}
	auth.MaxWait = time.Minute
	for range 21 { // more than any limit per account, or for one of these alone
		for _, r := range requests {
			body, _ := json.Marshal(r.body)
			ctx, leave := context.WithCancel(t.Context())
			req := httptest.NewRequestWithContext(ctx, r.method, r.path, bytes.NewReader(body))
			req.RemoteAddr = "127.0.0.1:1" // as for everyone else here
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", "Bearer "+ann.token)
			time.AfterFunc(10*time.Millisecond, leave)
			h.api.Handler().ServeHTTP(httptest.NewRecorder(), req)
		}
	}
	for _, turn := range held {
		turn.End()
	}
	h.signup("ben")
	h.anon().must(http.StatusBadRequest, "POST", "/api/auth/reset-password", map[string]string{"code": "abc", "password": "password-new"}, nil)
	// What isn't busy counts, as ever.
	for i := range 10 {
		h.anon().must(http.StatusUnauthorized, "POST", "/api/auth/login", map[string]string{"login": "ann", "password": fmt.Sprint("wrong", i)}, nil)
	}
	h.anon().must(http.StatusTooManyRequests, "POST", "/api/auth/login", map[string]string{"login": "ann", "password": "password-ann"}, nil)
}
