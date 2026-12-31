// Package api serves Nightlight's JSON API and live table connections
// under /api.
package api

import (
	"log/slog"
	"net/http"
	"net/url"
	"sync"
	"sync/atomic"
	"time"

	"github.com/khushmeeet/nightlight/server/internal/auth"
	"github.com/khushmeeet/nightlight/server/internal/config"
	"github.com/khushmeeet/nightlight/server/internal/game"
	"github.com/khushmeeet/nightlight/server/internal/mail"
	"github.com/khushmeeet/nightlight/server/internal/presence"
	"github.com/khushmeeet/nightlight/server/internal/store"
	"github.com/khushmeeet/nightlight/server/internal/table"
)

// Deps are the services the API is built on.
type Deps struct {
	Store    *store.Store
	Mail     mail.Sender
	Games    *game.Catalogue
	Tables   *table.Registry
	Presence *presence.Hub
	Signer   *auth.Signer
	Log      *slog.Logger
}

// Server holds the API's dependencies.
type Server struct {
	cfg       config.Config
	store     *store.Store
	mail      mail.Sender
	games     *game.Catalogue
	tables    *table.Registry
	presence  *presence.Hub
	signer    *auth.Signer
	log       *slog.Logger
	limits    limits
	wsOrigins []string
	now       func() time.Time
	// signInChecks counts the password checks sign-ins make, real or
	// dummy; each costs the same.
	signInChecks atomic.Int64

	// background tracks work that outlives a request, such as sending an
	// email, so shutdown can wait for it.
	background sync.WaitGroup
}

// New returns an API server.
func New(cfg config.Config, d Deps) *Server {
	s := &Server{
		cfg:      cfg,
		store:    d.Store,
		mail:     d.Mail,
		games:    d.Games,
		tables:   d.Tables,
		presence: d.Presence,
		signer:   d.Signer,
		log:      d.Log,
		limits:   newLimits(),
		now:      time.Now,
	}
	// WebSocket upgrades check the Origin header themselves: the page's
	// own host is always allowed, trusted origins (the dev server) too.
	for _, o := range cfg.TrustedOrigins {
		if u, err := url.Parse(o); err == nil && u.Host != "" {
			s.wsOrigins = append(s.wsOrigins, u.Host)
		}
	}
	return s
}

// Wait blocks until background work started by requests has finished.
func (s *Server) Wait() { s.background.Wait() }

// Handler returns the API with its middleware.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.Handle("GET /api/health", s.public(s.health))

	// Accounts
	mux.Handle("POST /api/auth/signup", s.public(s.signup))
	mux.Handle("POST /api/auth/login", s.public(s.login))
	mux.Handle("POST /api/auth/logout", s.member(s.logout))
	mux.Handle("POST /api/auth/forgot-password", s.public(s.forgotPassword))
	mux.Handle("POST /api/auth/reset-password", s.public(s.resetPassword))
	mux.Handle("POST /api/auth/change-password", s.member(s.changePassword))
	mux.Handle("GET /api/auth/sessions", s.member(s.listSessions))
	mux.Handle("DELETE /api/auth/sessions/{id}", s.member(s.deleteSession))

	mux.Handle("GET /api/me", s.member(s.getMe))
	mux.Handle("PATCH /api/me", s.member(s.updateMe))
	mux.Handle("DELETE /api/me", s.member(s.deleteMe))

	// People
	mux.Handle("GET /api/users/search", s.member(s.searchUsers))
	mux.Handle("GET /api/users/{handle}", s.member(s.getUser))
	mux.Handle("GET /api/add/{handle}", s.public(s.friendLink))

	// Friends, requests and groups
	mux.Handle("GET /api/friends", s.member(s.listFriends))
	mux.Handle("DELETE /api/friends/{userId}", s.member(s.removeFriend))
	mux.Handle("GET /api/friend-requests", s.member(s.listFriendRequests))
	mux.Handle("POST /api/friend-requests", s.member(s.sendFriendRequest))
	mux.Handle("POST /api/friend-requests/{id}/accept", s.member(s.acceptFriendRequest))
	mux.Handle("POST /api/friend-requests/{id}/decline", s.member(s.declineFriendRequest))
	mux.Handle("DELETE /api/friend-requests/{id}", s.member(s.cancelFriendRequest))
	mux.Handle("GET /api/groups", s.member(s.listGroups))
	mux.Handle("POST /api/groups", s.member(s.createGroup))
	mux.Handle("PATCH /api/groups/{id}", s.member(s.updateGroup))
	mux.Handle("DELETE /api/groups/{id}", s.member(s.deleteGroup))
	mux.Handle("POST /api/groups/{id}/members", s.member(s.addGroupMembers))
	mux.Handle("DELETE /api/groups/{id}/members/{userId}", s.member(s.removeGroupMember))

	// Invites, and the event stream that brings them while the app is open
	mux.Handle("GET /api/invites", s.member(s.myInvites))
	mux.Handle("POST /api/invites/{id}/accept", s.member(s.acceptInvite))
	mux.Handle("POST /api/invites/{id}/decline", s.member(s.declineInvite))
	mux.Handle("DELETE /api/invites/{id}", s.member(s.withdrawInvite))
	mux.Handle("GET /api/events", s.member(s.events))

	// Games and tables. Guests reach a table's endpoints with the guest
	// token they got on creating or joining it.
	mux.Handle("GET /api/games", s.public(s.listGames))
	mux.Handle("POST /api/tables", s.public(s.createTable))
	mux.Handle("GET /api/tables/mine", s.member(s.myTables))
	mux.Handle("GET /api/tables/{slug}", s.public(s.getTable))
	mux.Handle("PATCH /api/tables/{slug}", s.public(s.configureTable))
	mux.Handle("DELETE /api/tables/{slug}", s.public(s.cancelTable))
	mux.Handle("POST /api/tables/{slug}/join", s.public(s.joinTable))
	mux.Handle("POST /api/tables/{slug}/leave", s.public(s.leaveTable))
	mux.Handle("POST /api/tables/{slug}/remove", s.public(s.removeFromTable))
	mux.Handle("POST /api/tables/{slug}/start", s.public(s.startTable))
	mux.Handle("GET /api/tables/{slug}/invites", s.member(s.tableInvites))
	mux.Handle("POST /api/tables/{slug}/invites", s.member(s.inviteToTable))
	mux.HandleFunc("GET /api/tables/{slug}/live", s.live)

	mux.Handle("/api/", s.public(func(http.ResponseWriter, *http.Request) error { return errNotFound }))

	csrf := http.NewCrossOriginProtection()
	for _, origin := range s.cfg.TrustedOrigins {
		if err := csrf.AddTrustedOrigin(origin); err != nil {
			s.log.Warn("ignoring trusted origin", "origin", origin, "err", err)
		}
	}
	csrf.SetDenyHandler(s.public(func(http.ResponseWriter, *http.Request) error {
		return newError(http.StatusForbidden, "cross_origin", "Cross-origin requests are not allowed.")
	}))

	return s.recoverPanics(s.logRequests(noStore(csrf.Handler(mux))))
}

// noStore keeps API responses, which differ per visitor, out of any
// shared cache in front of the server, such as Cloudflare's. A handler
// may still set its own Cache-Control.
func noStore(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) error {
	if err := s.store.Ping(r.Context()); err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
