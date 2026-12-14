package api

import (
	"errors"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"github.com/khushmeeet/nightlight/server/internal/auth"
	"github.com/khushmeeet/nightlight/server/internal/store"
)

// viewer is the signed-in member making a request.
type viewer struct {
	user    store.User
	session store.Session
}

// memberFunc is a handler that needs a signed-in member.
type memberFunc func(w http.ResponseWriter, r *http.Request, me *viewer) error

// public adapts a handler that anyone may call.
func (s *Server) public(h handlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := h(w, r); err != nil {
			s.writeError(w, r, err)
		}
	})
}

// member adapts a handler that needs a member session; anyone else gets 401.
func (s *Server) member(h memberFunc) http.Handler {
	return s.public(func(w http.ResponseWriter, r *http.Request) error {
		me, err := s.viewer(w, r)
		if err != nil {
			return err
		}
		if me == nil {
			return errUnauthorized
		}
		return h(w, r, me)
	})
}

const sessionCookie = "nightlight_session"

// sessionTouchInterval is how stale a session's last use may get before a
// request refreshes it. Refreshing on every request would write to the
// database on every request.
const sessionTouchInterval = time.Hour

// viewer returns the member whose session the request carries, or nil if
// it carries none or one that has expired.
func (s *Server) viewer(w http.ResponseWriter, r *http.Request) (*viewer, error) {
	token := sessionToken(r)
	if token == "" {
		return nil, nil
	}
	sess, user, err := s.store.SessionByToken(r.Context(), auth.HashToken(token))
	if errors.Is(err, store.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if s.now().Sub(sess.LastUsedAt) > sessionTouchInterval {
		if err := s.store.TouchSession(r.Context(), sess, s.cfg.SessionTTL); err != nil {
			s.log.WarnContext(r.Context(), "touch session", "err", err)
		} else if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
			// The web app's cookie must last as long as its session now does.
			s.setSessionCookie(w, token)
		}
	}
	return &viewer{user: user, session: sess}, nil
}

// sessionToken reads the session token from the Authorization header, as
// native apps send it, or else from the cookie the web app gets.
func sessionToken(r *http.Request) string {
	if token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok {
		return strings.TrimSpace(token)
	}
	if c, err := r.Cookie(sessionCookie); err == nil {
		return c.Value
	}
	return ""
}

func (s *Server) setSessionCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    token,
		Path:     "/",
		MaxAge:   int(s.cfg.SessionTTL.Seconds()),
		HttpOnly: true,
		Secure:   s.cfg.SecureCookies(),
		SameSite: http.SameSiteLaxMode,
	})
}

func (s *Server) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   s.cfg.SecureCookies(),
		SameSite: http.SameSiteLaxMode,
	})
}

func (s *Server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w}
		next.ServeHTTP(rec, r)
		s.log.InfoContext(r.Context(), "request",
			"method", r.Method, "path", r.URL.Path, "status", rec.status, "duration", time.Since(start).Round(time.Microsecond))
	})
}

func (s *Server) recoverPanics(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				if v == http.ErrAbortHandler {
					panic(v)
				}
				s.log.ErrorContext(r.Context(), "panic", "value", v, "stack", string(debug.Stack()))
				s.writeError(w, r, errors.New("panic"))
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// statusRecorder notes the status a handler writes. Unwrap lets
// http.ResponseController, and so the WebSocket upgrade, reach the
// underlying writer.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	if r.status == 0 {
		r.status = code
	}
	r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Write(b []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	return r.ResponseWriter.Write(b)
}

func (r *statusRecorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }
