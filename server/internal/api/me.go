package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/khushmeeet/nightlight/server/internal/auth"
	"github.com/khushmeeet/nightlight/server/internal/presence"
	"github.com/khushmeeet/nightlight/server/internal/store"
)

type badges struct {
	FriendRequests int `json:"friendRequests"`
	Invites        int `json:"invites"`
}

type meResponse struct {
	account
	PlayCounts map[string]int `json:"playCounts"`
	Badges     badges         `json:"badges"`
}

func (s *Server) getMe(w http.ResponseWriter, r *http.Request, me *viewer) error {
	counts, err := s.store.PlayCounts(r.Context(), me.user.ID)
	if err != nil {
		return err
	}
	b, err := s.store.BadgeCounts(r.Context(), me.user.ID)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, meResponse{
		account:    newAccount(me.user),
		PlayCounts: counts,
		Badges:     badges{FriendRequests: b.FriendRequests, Invites: b.Invites},
	})
}

func (s *Server) updateMe(w http.ResponseWriter, r *http.Request, me *viewer) error {
	var req struct {
		Name         *string `json:"name"`
		Handle       *string `json:"handle"`
		AvatarColour *string `json:"avatarColour"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	var upd store.UserUpdate
	if req.Name != nil {
		name := normalizeName(*req.Name)
		if err := validateName(name); err != nil {
			return err
		}
		upd.DisplayName = &name
	}
	if req.Handle != nil {
		handle := normalizeHandle(*req.Handle)
		if err := validateHandle(handle); err != nil {
			return err
		}
		upd.Handle = &handle
	}
	if req.AvatarColour != nil {
		colour := strings.ToLower(strings.TrimSpace(*req.AvatarColour))
		if err := validateColour("avatarColour", colour); err != nil {
			return err
		}
		upd.AvatarColour = &colour
	}

	user, err := s.store.UpdateUser(r.Context(), me.user.ID, upd)
	if errors.Is(err, store.ErrHandleTaken) {
		return invalid("handle", "That handle is taken.")
	}
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, newAccount(user))
}

// deleteMe deletes the account and everything kept for it. It asks for the
// password again, as the one action that cannot be undone.
func (s *Server) deleteMe(w http.ResponseWriter, r *http.Request, me *viewer) error {
	var req struct {
		Password string `json:"password"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	if !s.limits.login.allow(s.clientIP(r), me.user.Email, s.now()) {
		return errTooMany
	}
	if ok, err := auth.CheckPassword(me.user.PasswordHash, req.Password); err != nil {
		return err
	} else if !ok {
		return invalid("password", "That isn't your password.")
	}
	// Leave every table first, so no running game points at the account.
	if err := s.tables.RemoveMember(r.Context(), me.user.ID); err != nil {
		return err
	}
	friends, err := s.store.FriendIDs(r.Context(), me.user.ID)
	if err != nil {
		return err
	}
	if err := s.store.DeleteUser(r.Context(), me.user.ID); err != nil {
		return err
	}
	for _, id := range friends {
		s.presence.Notify(id, presence.FriendsChanged)
	}
	s.clearSessionCookie(w)
	return noContent(w)
}
