package api

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/khushmeeet/nightlight/server/internal/auth"
	"github.com/khushmeeet/nightlight/server/internal/mail"
	"github.com/khushmeeet/nightlight/server/internal/store"
)

// resetTTL is how long a password reset link works.
const resetTTL = time.Hour

var (
	errBadLogin    = newError(http.StatusUnauthorized, "bad_login", "That handle or email and password don't match an account.")
	errSharedLogin = newError(http.StatusConflict, "shared_login", "More than one account uses this email and password. Sign in with your handle.")
	errNewPassword = newError(http.StatusConflict, "password_changed", "Your password was already changed a moment ago.")
)

// account is a member's own view of their account.
type account struct {
	ID           int64  `json:"id"`
	Handle       string `json:"handle"`
	Name         string `json:"name"`
	AvatarColour string `json:"avatarColour"`
	Email        string `json:"email"`
}

func newAccount(u store.User) account {
	return account{ID: u.ID, Handle: u.Handle, Name: u.DisplayName, AvatarColour: u.AvatarColour, Email: u.Email}
}

type sessionResponse struct {
	Token string  `json:"token"`
	User  account `json:"user"`
}

// startSession signs user in on the requesting device, unless their password
// was changed since they were loaded. The token goes in an HttpOnly cookie for
// the web app and in the body for native apps.
func (s *Server) startSession(w http.ResponseWriter, r *http.Request, status int, user store.User) error {
	token := auth.NewToken()
	_, err := s.store.CreateSession(r.Context(), user, auth.HashToken(token), deviceName(r.UserAgent()), s.cfg.SessionTTL)
	if errors.Is(err, store.ErrNotFound) {
		return errBadLogin
	}
	if err != nil {
		return err
	}
	s.setSessionCookie(w, token)
	return writeJSON(w, status, sessionResponse{Token: token, User: newAccount(user)})
}

func (s *Server) signup(w http.ResponseWriter, r *http.Request) error {
	ip, now := s.clientIP(r), s.now()
	if !s.limits.signup.allow(ip, now) {
		return errTooMany
	}
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
		Name     string `json:"name"`
		Handle   string `json:"handle"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	email, handle, name := normalizeEmail(req.Email), normalizeHandle(req.Handle), normalizeName(req.Name)
	if err := cmp.Or(
		validateName(name),
		validateHandle(handle),
		validateEmail(email),
		validatePassword("password", req.Password),
	); err != nil {
		return err
	}

	hash, err := auth.HashPassword(r.Context(), req.Password)
	if errors.Is(err, auth.ErrNoTurn) {
		s.limits.signup.undo(ip, now)
	}
	if err != nil {
		return err
	}
	user, err := s.store.CreateUser(r.Context(), store.NewUser{
		Handle:       handle,
		DisplayName:  name,
		AvatarColour: randomAvatarColour(),
		Email:        email,
		PasswordHash: hash,
	})
	switch {
	case errors.Is(err, store.ErrHandleTaken):
		return invalid("handle", "That handle is taken.")
	case err != nil:
		return err
	}
	return s.startSession(w, r, http.StatusCreated, user)
}

// emailLogins is how many of the accounts on one email can sign in with
// it, oldest first; any more use their handle. Each account costs a slow
// password check, and every sign-in by email makes this many, real or
// dummy, so neither the work nor the time taken grows with the accounts
// on an email or tells how many there are.
const emailLogins = 3

// login signs a member in by handle or email. Several accounts may share
// an email; the password picks between them.
func (s *Server) login(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Login    string `json:"login"` // a handle or an email
		Password string `json:"password"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	login := normalizeHandle(req.Login)
	if looksLikeEmail(req.Login) {
		login = normalizeEmail(req.Login)
	}
	ip, now := s.clientIP(r), s.now()
	if !s.limits.login.allow(ip, login, now) {
		return errTooMany
	}
	matched, err := s.opens(r.Context(), login, req.Password)
	if errors.Is(err, auth.ErrNoTurn) {
		s.limits.login.undo(ip, login, now)
	}
	if err != nil {
		return err
	}
	switch len(matched) {
	case 0:
		return errBadLogin
	case 1:
		return s.startSession(w, r, http.StatusOK, matched[0])
	default:
		return errSharedLogin
	}
}

// opens returns those of the accounts that login names that password opens.
func (s *Server) opens(ctx context.Context, login, password string) (matched []store.User, err error) {
	turn, err := auth.TakeTurn(ctx)
	if err != nil {
		return nil, err
	}
	defer turn.End()
	// Only now, as a password may have been reset while this one waited.
	accounts, err := s.accounts(ctx, login)
	if err != nil {
		return nil, err
	}
	checks := 1
	if looksLikeEmail(login) {
		checks = emailLogins
		accounts = accounts[:min(len(accounts), emailLogins)]
	}
	// A guess counts against every account it could open, however the
	// account was named.
	for _, u := range accounts {
		if !s.limits.passwords.allow(accountKey(u.ID), s.now()) {
			return nil, errTooMany
		}
	}
	for _, u := range accounts {
		s.signInChecks.Add(1)
		ok, err := turn.Check(u.PasswordHash, password)
		if err != nil {
			return nil, err
		}
		if ok {
			matched = append(matched, u)
		}
	}
	for range checks - len(accounts) {
		s.signInChecks.Add(1)
		turn.CheckDummy(password)
	}
	return matched, nil
}

// accounts returns the members a normalised handle or email names.
func (s *Server) accounts(ctx context.Context, login string) ([]store.User, error) {
	if looksLikeEmail(login) {
		return s.store.UsersByEmail(ctx, login)
	}
	u, err := s.store.UserByHandle(ctx, login)
	if errors.Is(err, store.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return []store.User{u}, nil
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request, me *viewer) error {
	if err := s.store.DeleteSession(r.Context(), me.user.ID, me.session.ID); err != nil && !errors.Is(err, store.ErrNotFound) {
		return err
	}
	s.clearSessionCookie(w)
	return noContent(w)
}

// forgotPassword emails a reset link. The reply is the same whether or not
// the email belongs to an account, and the lookup happens after replying,
// so neither the answer nor its timing tells the two apart.
func (s *Server) forgotPassword(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Email string `json:"email"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	email := normalizeEmail(req.Email)
	if err := validateEmail(email); err != nil {
		return err
	}
	if !s.limits.forgot.allow(s.clientIP(r), email, s.now()) {
		return errTooMany
	}
	s.inBackground(func(ctx context.Context) error { return s.sendPasswordReset(ctx, email) })
	return writeJSON(w, http.StatusAccepted, map[string]bool{"ok": true})
}

// sendPasswordReset emails a reset link for every account that uses
// email, all in one message.
func (s *Server) sendPasswordReset(ctx context.Context, email string) error {
	accounts, err := s.store.UsersByEmail(ctx, email)
	if err != nil || len(accounts) == 0 {
		return err
	}
	links := make([]string, len(accounts))
	for i, u := range accounts {
		code := auth.NewToken()
		if err := s.store.CreatePasswordReset(ctx, u.ID, auth.HashToken(code), resetTTL); err != nil {
			return err
		}
		link := s.cfg.BaseURL.JoinPath("reset-password")
		link.RawQuery = "code=" + code
		links[i] = link.String()
	}

	var text string
	if u := accounts[0]; len(accounts) == 1 {
		text = fmt.Sprintf(`Hi %s,

Someone asked to reset the password for your Nightlight account (@%s).
To choose a new password, open this link within the next hour:

%s

If it wasn't you, ignore this email and your password stays the same.

Nightlight
`, u.DisplayName, u.Handle, links[0])
	} else {
		var list strings.Builder
		for i, u := range accounts {
			fmt.Fprintf(&list, "@%s (%s)\n%s\n\n", u.Handle, u.DisplayName, links[i])
		}
		text = fmt.Sprintf(`Hi,

Someone asked to reset the password for your Nightlight accounts. To
choose a new password, open the link for the account within the next
hour:

%s
If it wasn't you, ignore this email and your passwords stay the same.

Nightlight
`, list.String())
	}
	return s.mail.Send(ctx, mail.Message{To: email, Subject: "Reset your Nightlight password", Text: text})
}

func (s *Server) resetPassword(w http.ResponseWriter, r *http.Request) error {
	ip, now := s.clientIP(r), s.now()
	if !s.limits.reset.allow(ip, now) {
		return errTooMany
	}
	var req struct {
		Code     string `json:"code"`
		Password string `json:"password"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	if err := validatePassword("password", req.Password); err != nil {
		return err
	}
	hash, err := auth.HashPassword(r.Context(), req.Password)
	if errors.Is(err, auth.ErrNoTurn) {
		s.limits.reset.undo(ip, now)
	}
	if err != nil {
		return err
	}
	user, err := s.store.ResetPassword(r.Context(), auth.HashToken(strings.TrimSpace(req.Code)), hash)
	if errors.Is(err, store.ErrNotFound) {
		return newError(http.StatusBadRequest, "invalid_code", "This reset link has expired or was already used. Ask for a new one.")
	}
	if err != nil {
		return err
	}
	return s.startSession(w, r, http.StatusOK, user)
}

func (s *Server) changePassword(w http.ResponseWriter, r *http.Request, me *viewer) error {
	var req struct {
		CurrentPassword string `json:"currentPassword"`
		NewPassword     string `json:"newPassword"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	// A stolen session must not be able to guess its way to the password.
	undo, ok := s.passwordAttempt(r, me.user.ID)
	if !ok {
		return errTooMany
	}
	ok, err := auth.CheckPassword(r.Context(), me.user.PasswordHash, req.CurrentPassword)
	if errors.Is(err, auth.ErrNoTurn) {
		undo()
	}
	if err != nil {
		return err
	}
	if !ok {
		return invalid("currentPassword", "That isn't your current password.")
	}
	if err := validatePassword("newPassword", req.NewPassword); err != nil {
		return err
	}
	hash, err := auth.HashPassword(r.Context(), req.NewPassword)
	if errors.Is(err, auth.ErrNoTurn) {
		undo() // the password was right, so it was no guess
	}
	if err != nil {
		return err
	}
	err = s.store.SetPassword(r.Context(), me.user, hash, me.session.ID)
	if errors.Is(err, store.ErrNotFound) {
		// The password was reset meanwhile, or they were signed out. Or they
		// asked twice, and are still signed in.
		if still, err := s.viewer(w, r); err != nil {
			return err
		} else if still != nil {
			return errNewPassword
		}
		return errUnauthorized
	}
	if err != nil {
		return err
	}
	return noContent(w)
}

type sessionInfo struct {
	ID         int64     `json:"id"`
	Device     string    `json:"device"`
	CreatedAt  time.Time `json:"createdAt"`
	LastUsedAt time.Time `json:"lastUsedAt"`
	Current    bool      `json:"current"`
}

func (s *Server) listSessions(w http.ResponseWriter, r *http.Request, me *viewer) error {
	sessions, err := s.store.Sessions(r.Context(), me.user.ID)
	if err != nil {
		return err
	}
	out := make([]sessionInfo, len(sessions))
	for i, sess := range sessions {
		out[i] = sessionInfo{
			ID:         sess.ID,
			Device:     sess.Device,
			CreatedAt:  sess.CreatedAt,
			LastUsedAt: sess.LastUsedAt,
			Current:    sess.ID == me.session.ID,
		}
	}
	return writeJSON(w, http.StatusOK, out)
}

func (s *Server) deleteSession(w http.ResponseWriter, r *http.Request, me *viewer) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	if err := s.store.DeleteSession(r.Context(), me.user.ID, id); err != nil {
		return notFoundAs(err, errNotFound)
	}
	if id == me.session.ID {
		s.clearSessionCookie(w)
	}
	return noContent(w)
}

// inBackground runs fn after the request has been answered, logging any
// error. Shutdown waits for it through Server.Wait.
func (s *Server) inBackground(fn func(ctx context.Context) error) {
	s.background.Go(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := fn(ctx); err != nil {
			s.log.Error("background task failed", "err", err)
		}
	})
}

// deviceName turns a User-Agent into a short label such as "Firefox on
// macOS" for the list of signed-in devices.
func deviceName(ua string) string {
	has := func(s ...string) bool {
		for _, x := range s {
			if strings.Contains(ua, x) {
				return true
			}
		}
		return false
	}
	var browser, system string
	switch {
	case has("Edg/"):
		browser = "Edge"
	case has("OPR/"):
		browser = "Opera"
	case has("Firefox/", "FxiOS/"):
		browser = "Firefox"
	case has("Chrome/", "CriOS/"):
		browser = "Chrome"
	case has("Safari/"):
		browser = "Safari"
	}
	switch {
	case has("iPhone"):
		system = "iPhone"
	case has("iPad"):
		system = "iPad"
	case has("Android"):
		system = "Android"
	case has("Macintosh", "Mac OS X"):
		system = "macOS"
	case has("Windows"):
		system = "Windows"
	case has("CrOS"):
		system = "ChromeOS"
	case has("Linux"):
		system = "Linux"
	}
	switch {
	case browser != "" && system != "":
		return browser + " on " + system
	case browser != "" || system != "":
		return browser + system
	}
	if name, _, _ := strings.Cut(ua, "/"); name != "" && len(name) <= 40 {
		return name
	}
	return "Unknown device"
}
