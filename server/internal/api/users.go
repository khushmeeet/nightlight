package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/khushmeeet/nightlight/server/internal/store"
)

// profile is the public view of a member.
type profile struct {
	ID           int64          `json:"id"`
	Handle       string         `json:"handle"`
	Name         string         `json:"name"`
	AvatarColour string         `json:"avatarColour"`
	Relation     store.Relation `json:"relation,omitempty"`
}

func newProfile(p store.Profile) profile {
	return profile{ID: p.ID, Handle: p.Handle, Name: p.DisplayName, AvatarColour: p.AvatarColour, Relation: p.Relation}
}

const searchLimit = 10

// searchUsers finds members by handle prefix or exact email, for the Add
// friend popover.
func (s *Server) searchUsers(w http.ResponseWriter, r *http.Request, me *viewer) error {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if looksLikeEmail(q) {
		if !s.limits.emailLookups.allow(strconv.FormatInt(me.user.ID, 10), s.now()) {
			return errTooMany
		}
		q = normalizeEmail(q)
	} else {
		q = normalizeHandle(q)
	}
	out := []profile{}
	if q == "" {
		return writeJSON(w, http.StatusOK, out)
	}
	found, err := s.store.SearchUsers(r.Context(), me.user.ID, q, searchLimit)
	if err != nil {
		return err
	}
	for _, p := range found {
		out = append(out, newProfile(p))
	}
	return writeJSON(w, http.StatusOK, out)
}

func (s *Server) getUser(w http.ResponseWriter, r *http.Request, me *viewer) error {
	p, err := s.store.ProfileByHandle(r.Context(), me.user.ID, normalizeHandle(r.PathValue("handle")))
	if errors.Is(err, store.ErrNotFound) {
		return errNotFound
	}
	if err != nil {
		return err
	}
	counts, err := s.store.PlayCounts(r.Context(), p.ID)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, struct {
		profile
		PlayCounts map[string]int `json:"playCounts"`
	}{newProfile(p), counts})
}

// friendLink backs the page a friend link (/add/{handle}) opens. Anyone may
// see who the link is for; a signed-in viewer also sees how they relate.
func (s *Server) friendLink(w http.ResponseWriter, r *http.Request) error {
	me, err := s.viewer(w, r)
	if err != nil {
		return err
	}
	var viewerID int64
	if me != nil {
		viewerID = me.user.ID
	}
	p, err := s.store.ProfileByHandle(r.Context(), viewerID, normalizeHandle(r.PathValue("handle")))
	if errors.Is(err, store.ErrNotFound) {
		return errNotFound
	}
	if err != nil {
		return err
	}
	out := newProfile(p)
	if me == nil {
		out.Relation = ""
	}
	return writeJSON(w, http.StatusOK, out)
}
