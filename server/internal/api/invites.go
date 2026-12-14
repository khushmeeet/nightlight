package api

import (
	"errors"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/khushmeeet/nightlight/server/internal/presence"
	"github.com/khushmeeet/nightlight/server/internal/store"
	"github.com/khushmeeet/nightlight/server/internal/table"
)

// invite is an invite as its sender sees it, in the invite dialog, and as
// its receiver sees it, on the home screen.
type invite struct {
	ID        int64     `json:"id"`
	Table     string    `json:"table"`
	Game      string    `json:"game"`
	GameName  string    `json:"gameName"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"createdAt"`
	From      profile   `json:"from"`
	To        profile   `json:"to"`
}

func (s *Server) newInvites(invites []store.Invite) []invite {
	out := make([]invite, len(invites))
	for i, inv := range invites {
		out[i] = invite{
			ID: inv.ID, Table: inv.TableSlug, Game: inv.Game, GameName: inv.Game,
			Status: inv.Status, CreatedAt: inv.CreatedAt,
			From: newProfile(inv.From), To: newProfile(inv.To),
		}
		if engine, ok := s.games.Lookup(inv.Game); ok {
			out[i].GameName = engine.Info().Name
		}
	}
	return out
}

var (
	errInviteFriends = invalid("userIds", "You can only invite your friends.")
	errNoSuchGroup   = invalid("groupIds", "One of those groups doesn't exist.")
	errTableGone     = newError(http.StatusNotFound, "table_gone", "That table has closed.")
)

// seatedMember returns the table at the path, for a member seated at it.
func (s *Server) seatedMember(r *http.Request, me *viewer) (*table.Table, table.Summary, error) {
	t, err := s.lookupTable(r.Context(), r.PathValue("slug"), memberKey(me.user.ID))
	if err != nil {
		return nil, table.Summary{}, err
	}
	sum, err := t.Summary(r.Context(), memberPlayer(me.user))
	if err != nil {
		return nil, sum, err
	}
	if sum.YourSeat == nil {
		return nil, sum, table.ErrNotSeated
	}
	return t, sum, nil
}

func (s *Server) tableInvites(w http.ResponseWriter, r *http.Request, me *viewer) error {
	t, _, err := s.seatedMember(r, me)
	if err != nil {
		return err
	}
	invites, err := s.store.TableInvites(r.Context(), t.Slug())
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, s.newInvites(invites))
}

// inviteToTable invites friends, and every friend in the given groups, to
// a table in its lobby. Friends already seated or invited are skipped. If
// more accept than there are seats, the first to accept get them.
func (s *Server) inviteToTable(w http.ResponseWriter, r *http.Request, me *viewer) error {
	var req struct {
		UserIDs  []int64 `json:"userIds"`
		GroupIDs []int64 `json:"groupIds"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	t, sum, err := s.seatedMember(r, me)
	if err != nil {
		return err
	}
	if sum.Phase != table.PhaseLobby {
		return table.ErrStarted
	}
	if !s.limits.invites.allow(strconv.FormatInt(me.user.ID, 10), s.now()) {
		return errTooMany
	}

	want := slices.Clone(req.UserIDs)
	for _, id := range req.GroupIDs {
		g, err := s.store.Group(r.Context(), me.user.ID, id)
		if err != nil {
			return notFoundAs(err, errNoSuchGroup)
		}
		want = append(want, g.MemberIDs...)
	}
	friends, err := s.store.FriendIDs(r.Context(), me.user.ID)
	if err != nil {
		return err
	}
	for _, id := range want {
		if !slices.Contains(friends, id) {
			return errInviteFriends
		}
	}
	want = slices.DeleteFunc(want, func(id int64) bool {
		return slices.ContainsFunc(sum.Seats, func(seat table.SeatInfo) bool { return seat.UserID == id })
	})
	slices.Sort(want)
	want = slices.Compact(want)

	if len(want) > 0 {
		invited, err := s.store.CreateInvites(r.Context(), t.Slug(), me.user.ID, want)
		if err != nil {
			return err
		}
		for _, id := range invited {
			s.presence.Notify(id, presence.InvitesChanged)
		}
	}
	invites, err := s.store.TableInvites(r.Context(), t.Slug())
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, s.newInvites(invites))
}

func (s *Server) myInvites(w http.ResponseWriter, r *http.Request, me *viewer) error {
	invites, err := s.store.PendingInvites(r.Context(), me.user.ID)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, s.newInvites(invites))
}

// inviteTo returns an invite at the path that was sent to the member, or
// by them when sent is true.
func (s *Server) inviteAt(r *http.Request, me *viewer, sent bool) (store.Invite, error) {
	id, err := pathID(r, "id")
	if err != nil {
		return store.Invite{}, err
	}
	inv, err := s.store.Invite(r.Context(), me.user.ID, id)
	if err != nil {
		return inv, notFoundAs(err, errNotFound)
	}
	if mine := inv.From.ID == me.user.ID; mine != sent {
		return inv, errNotFound
	}
	return inv, nil
}

// acceptInvite takes a seat at the table and answers the invite.
func (s *Server) acceptInvite(w http.ResponseWriter, r *http.Request, me *viewer) error {
	inv, err := s.inviteAt(r, me, false)
	if err != nil {
		return err
	}
	t, err := s.tables.Get(r.Context(), inv.TableSlug)
	if errors.Is(err, table.ErrNotFound) {
		return errTableGone
	}
	if err != nil {
		return err
	}
	p := memberPlayer(me.user)
	if _, err := t.Join(r.Context(), p, -1); err != nil {
		return err
	}
	if err := s.store.AnswerInvite(r.Context(), me.user.ID, inv.ID, store.InviteAccepted); err != nil && !errors.Is(err, store.ErrNotFound) {
		return err
	}
	s.presence.Notify(inv.From.ID, presence.InvitesChanged)
	return s.writeTable(w, r, http.StatusOK, t, p)
}

func (s *Server) declineInvite(w http.ResponseWriter, r *http.Request, me *viewer) error {
	inv, err := s.inviteAt(r, me, false)
	if err != nil {
		return err
	}
	if err := s.store.AnswerInvite(r.Context(), me.user.ID, inv.ID, store.InviteDeclined); err != nil {
		return notFoundAs(err, newError(http.StatusConflict, "answered", "You've already answered that invite."))
	}
	s.presence.Notify(inv.From.ID, presence.InvitesChanged)
	return noContent(w)
}

func (s *Server) withdrawInvite(w http.ResponseWriter, r *http.Request, me *viewer) error {
	inv, err := s.inviteAt(r, me, true)
	if err != nil {
		return err
	}
	if err := s.store.WithdrawInvite(r.Context(), me.user.ID, inv.ID); err != nil {
		return notFoundAs(err, errNotFound)
	}
	s.presence.Notify(inv.To.ID, presence.InvitesChanged)
	return noContent(w)
}
