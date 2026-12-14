package api

import (
	"cmp"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/khushmeeet/nightlight/server/internal/presence"
	"github.com/khushmeeet/nightlight/server/internal/store"
)

// Friends -----------------------------------------------------------------

// friend is a friend-list entry: who they are and what they are doing.
type friend struct {
	profile
	Online     bool      `json:"online"`
	Playing    *playing  `json:"playing,omitempty"`
	LastSeenAt time.Time `json:"lastSeenAt"`
	Since      time.Time `json:"since"`
}

// playing names the game a friend is at a table for. Table is set when
// the viewer is at that table too ("playing Chess with you").
type playing struct {
	Game     string `json:"game"`
	GameName string `json:"gameName"`
	Table    string `json:"table,omitempty"`
}

func (s *Server) listFriends(w http.ResponseWriter, r *http.Request, me *viewer) error {
	friends, err := s.store.Friends(r.Context(), me.user.ID)
	if err != nil {
		return err
	}
	out := make([]friend, 0, len(friends))
	for _, f := range friends {
		st := s.presence.Status(f.ID, me.user.ID)
		e := friend{
			profile: profile{
				ID: f.ID, Handle: f.Handle, Name: f.DisplayName,
				AvatarColour: f.AvatarColour, Relation: store.RelationFriend,
			},
			Online:     st.Online,
			LastSeenAt: f.LastSeenAt,
			Since:      f.Since,
		}
		if st.Game != "" {
			e.Playing = &playing{Game: st.Game, GameName: st.Game, Table: st.Slug}
			if engine, ok := s.games.Lookup(st.Game); ok {
				e.Playing.GameName = engine.Info().Name
			}
		}
		out = append(out, e)
	}
	// Online friends first; the store sorted them by name.
	slices.SortStableFunc(out, func(a, b friend) int {
		return -cmpBool(a.Online, b.Online)
	})
	return writeJSON(w, http.StatusOK, out)
}

func cmpBool(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return 1
	}
	return -1
}

func (s *Server) removeFriend(w http.ResponseWriter, r *http.Request, me *viewer) error {
	id, err := pathID(r, "userId")
	if err != nil {
		return err
	}
	if err := s.store.RemoveFriend(r.Context(), me.user.ID, id); err != nil {
		return notFoundAs(err, errNotFound)
	}
	s.presence.Notify(id, presence.FriendsChanged)
	return noContent(w)
}

// Friend requests -------------------------------------------------------------

type friendRequest struct {
	ID        int64     `json:"id"`
	CreatedAt time.Time `json:"createdAt"`
	User      profile   `json:"user"`
}

func newFriendRequests(reqs []store.FriendRequest) []friendRequest {
	out := make([]friendRequest, len(reqs))
	for i, req := range reqs {
		out[i] = friendRequest{ID: req.ID, CreatedAt: req.CreatedAt, User: newProfile(req.User)}
	}
	return out
}

func (s *Server) listFriendRequests(w http.ResponseWriter, r *http.Request, me *viewer) error {
	received, sent, err := s.store.FriendRequests(r.Context(), me.user.ID)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, struct {
		Received []friendRequest `json:"received"`
		Sent     []friendRequest `json:"sent"`
	}{newFriendRequests(received), newFriendRequests(sent)})
}

var (
	errUserNotFound   = newError(http.StatusNotFound, "user_not_found", "There is nobody with that handle or email.")
	errAlreadyFriends = newError(http.StatusConflict, "already_friends", "You're already friends.")
	errRequestPending = newError(http.StatusConflict, "request_pending", "You've already sent them a request.")
)

// sendFriendRequest asks a member, found by handle or exact email, to be
// friends. If they had already asked, the two become friends at once. The
// reply is their profile, with the relation now "sent" or "friend".
func (s *Server) sendFriendRequest(w http.ResponseWriter, r *http.Request, me *viewer) error {
	var req struct {
		Handle string `json:"handle"`
		Email  string `json:"email"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	if !s.limits.friendRequests.allow(strconv.FormatInt(me.user.ID, 10), s.now()) {
		return errTooMany
	}

	var (
		to  store.Profile
		err error
	)
	switch {
	case req.Handle != "":
		to, err = s.store.ProfileByHandle(r.Context(), me.user.ID, normalizeHandle(req.Handle))
	case req.Email != "":
		if !s.limits.emailLookups.allow(strconv.FormatInt(me.user.ID, 10), s.now()) {
			return errTooMany
		}
		users, err := s.store.UsersByEmail(r.Context(), normalizeEmail(req.Email))
		if err != nil {
			return err
		}
		others := slices.DeleteFunc(slices.Clone(users), func(u store.User) bool { return u.ID == me.user.ID })
		switch {
		case len(others) > 1:
			return invalid("email", "More than one member uses that email. Add them by their handle.")
		case len(others) == 1:
			u := others[0]
			to = store.Profile{ID: u.ID, Handle: u.Handle, DisplayName: u.DisplayName, AvatarColour: u.AvatarColour}
		case len(users) > 0:
			return invalid("handle", "That's you.")
		default:
			return errUserNotFound
		}
	default:
		return invalid("handle", "Enter a handle or an email address.")
	}
	if err != nil {
		return notFoundAs(err, errUserNotFound)
	}
	if to.ID == me.user.ID {
		return invalid("handle", "That's you.")
	}

	_, accepted, err := s.store.SendFriendRequest(r.Context(), me.user.ID, to.ID)
	switch {
	case errors.Is(err, store.ErrAlreadyFriends):
		return errAlreadyFriends
	case errors.Is(err, store.ErrRequestPending):
		return errRequestPending
	case err != nil:
		return err
	}
	if accepted {
		to.Relation = store.RelationFriend
		s.presence.Notify(to.ID, presence.FriendsChanged)
		s.presence.Notify(to.ID, presence.RequestsChanged)
		return writeJSON(w, http.StatusOK, newProfile(to))
	}
	to.Relation = store.RelationSent
	s.presence.Notify(to.ID, presence.RequestsChanged)
	return writeJSON(w, http.StatusCreated, newProfile(to))
}

func (s *Server) acceptFriendRequest(w http.ResponseWriter, r *http.Request, me *viewer) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	from, err := s.store.AcceptFriendRequest(r.Context(), me.user.ID, id)
	if err != nil {
		return notFoundAs(err, errNotFound)
	}
	s.presence.Notify(from, presence.FriendsChanged)
	s.presence.Notify(from, presence.RequestsChanged)
	u, err := s.store.UserByID(r.Context(), from)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, profile{
		ID: u.ID, Handle: u.Handle, Name: u.DisplayName,
		AvatarColour: u.AvatarColour, Relation: store.RelationFriend,
	})
}

// declineFriendRequest declines a received request. It is quiet: the
// sender is not told, and the request drops out of their list the next
// time they look. They may ask again.
func (s *Server) declineFriendRequest(w http.ResponseWriter, r *http.Request, me *viewer) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	if _, err := s.store.DeclineFriendRequest(r.Context(), me.user.ID, id); err != nil {
		return notFoundAs(err, errNotFound)
	}
	return noContent(w)
}

// cancelFriendRequest takes back a request the member sent that has not
// been answered yet.
func (s *Server) cancelFriendRequest(w http.ResponseWriter, r *http.Request, me *viewer) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	to, err := s.store.CancelFriendRequest(r.Context(), me.user.ID, id)
	if err != nil {
		return notFoundAs(err, errNotFound)
	}
	s.presence.Notify(to, presence.RequestsChanged)
	return noContent(w)
}

// Groups ------------------------------------------------------------------

type group struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Colour    string    `json:"colour"`
	MemberIDs []int64   `json:"memberIds"`
	CreatedAt time.Time `json:"createdAt"`
}

func newGroup(g store.Group) group {
	ids := g.MemberIDs
	if ids == nil {
		ids = []int64{}
	}
	return group{ID: g.ID, Name: g.Name, Colour: g.Colour, MemberIDs: ids, CreatedAt: g.CreatedAt}
}

const maxGroups = 50

var errNotFriends = invalid("userIds", "Only your friends can be in your groups.")

func validateGroupName(name string) error {
	switch n := utf8.RuneCountInString(name); {
	case n == 0:
		return invalid("name", "Give the group a name.")
	case n > 40:
		return invalid("name", "Use at most 40 characters for the name.")
	}
	if strings.ContainsFunc(name, unicode.IsControl) {
		return invalid("name", "The name contains characters we can't show.")
	}
	return nil
}

func (s *Server) listGroups(w http.ResponseWriter, r *http.Request, me *viewer) error {
	groups, err := s.store.Groups(r.Context(), me.user.ID)
	if err != nil {
		return err
	}
	out := make([]group, len(groups))
	for i, g := range groups {
		out[i] = newGroup(g)
	}
	return writeJSON(w, http.StatusOK, out)
}

func (s *Server) createGroup(w http.ResponseWriter, r *http.Request, me *viewer) error {
	var req struct {
		Name      string  `json:"name"`
		Colour    string  `json:"colour"`
		MemberIDs []int64 `json:"memberIds"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	name := normalizeName(req.Name)
	if err := validateGroupName(name); err != nil {
		return err
	}
	colour := strings.ToLower(cmp.Or(req.Colour, randomAvatarColour()))
	if err := validateColour("colour", colour); err != nil {
		return err
	}
	existing, err := s.store.Groups(r.Context(), me.user.ID)
	if err != nil {
		return err
	}
	if len(existing) >= maxGroups {
		return invalid("name", "You have as many groups as you can keep. Delete one first.")
	}
	g, err := s.store.CreateGroup(r.Context(), me.user.ID, name, colour, req.MemberIDs)
	if errors.Is(err, store.ErrNotFriends) {
		return errNotFriends
	}
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusCreated, newGroup(g))
}

func (s *Server) updateGroup(w http.ResponseWriter, r *http.Request, me *viewer) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	var req struct {
		Name   *string `json:"name"`
		Colour *string `json:"colour"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	if req.Name != nil {
		*req.Name = normalizeName(*req.Name)
		if err := validateGroupName(*req.Name); err != nil {
			return err
		}
	}
	if req.Colour != nil {
		*req.Colour = strings.ToLower(*req.Colour)
		if err := validateColour("colour", *req.Colour); err != nil {
			return err
		}
	}
	g, err := s.store.UpdateGroup(r.Context(), me.user.ID, id, req.Name, req.Colour)
	if err != nil {
		return notFoundAs(err, errNotFound)
	}
	return writeJSON(w, http.StatusOK, newGroup(g))
}

func (s *Server) deleteGroup(w http.ResponseWriter, r *http.Request, me *viewer) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	if err := s.store.DeleteGroup(r.Context(), me.user.ID, id); err != nil {
		return notFoundAs(err, errNotFound)
	}
	return noContent(w)
}

func (s *Server) addGroupMembers(w http.ResponseWriter, r *http.Request, me *viewer) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	var req struct {
		UserIDs []int64 `json:"userIds"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	err = s.store.AddGroupMembers(r.Context(), me.user.ID, id, req.UserIDs)
	switch {
	case errors.Is(err, store.ErrNotFriends):
		return errNotFriends
	case err != nil:
		return notFoundAs(err, errNotFound)
	}
	g, err := s.store.Group(r.Context(), me.user.ID, id)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, newGroup(g))
}

func (s *Server) removeGroupMember(w http.ResponseWriter, r *http.Request, me *viewer) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	userID, err := pathID(r, "userId")
	if err != nil {
		return err
	}
	if err := s.store.RemoveGroupMember(r.Context(), me.user.ID, id, userID); err != nil {
		return notFoundAs(err, errNotFound)
	}
	return noContent(w)
}

// pathID reads a numeric id from the path. A malformed id is as missing
// as an unknown one.
func pathID(r *http.Request, name string) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	if err != nil || id <= 0 {
		return 0, errNotFound
	}
	return id, nil
}

// notFoundAs maps the store's ErrNotFound to the given API error.
func notFoundAs(err error, notFound *Error) error {
	if errors.Is(err, store.ErrNotFound) {
		return notFound
	}
	return err
}
