// Package presence tracks which members are online and what they are
// playing, and pushes small events to the apps they have open.
//
// A member is online while they have the app open (an event stream) or
// are connected to a table. It is all in memory: presence is about now,
// and a restart forgets it.
package presence

import (
	"context"
	"log/slog"
	"maps"
	"slices"
	"sync"
	"time"
)

// Event tells an open app that something changed. Events carry no data
// the app must keep; it refetches what it shows.
type Event struct {
	Type string `json:"type"`
}

// The events members are sent.
var (
	FriendsChanged  = Event{"friends"}         // the friend list, or a friend came or went
	RequestsChanged = Event{"friend-requests"} // a friend request arrived or was answered
	InvitesChanged  = Event{"invites"}         // an invite arrived, was answered or withdrawn
)

// Directory is what the hub needs from the database. *store.Store
// implements it.
type Directory interface {
	FriendIDs(ctx context.Context, userID int64) ([]int64, error)
	TouchLastSeen(ctx context.Context, userID int64) error
}

const (
	// streamBuffer is how many events may wait for a slow stream; more are
	// dropped, which is harmless as events only prompt a refetch.
	streamBuffer = 16
	dirTimeout   = 5 * time.Second
)

// Hub is the presence tracker. It is safe for concurrent use.
type Hub struct {
	dir Directory // nil tells nobody
	log *slog.Logger

	mu      sync.Mutex
	streams map[int64]map[*Stream]bool
	tables  map[int64]map[string]string // member → table slug → game
	closed  bool
	pending sync.WaitGroup
}

// NewHub returns an empty hub.
func NewHub(dir Directory, log *slog.Logger) *Hub {
	return &Hub{
		dir:     dir,
		log:     log,
		streams: make(map[int64]map[*Stream]bool),
		tables:  make(map[int64]map[string]string),
	}
}

// Stream is one open app's feed of events. C is closed when the hub
// shuts down.
type Stream struct {
	C <-chan Event

	c    chan Event
	hub  *Hub
	user int64
}

// Subscribe opens an event stream for a member, who is online until it
// is closed.
func (h *Hub) Subscribe(userID int64) *Stream {
	c := make(chan Event, streamBuffer)
	s := &Stream{C: c, c: c, hub: h, user: userID}
	h.change(userID, func() {
		if h.closed {
			close(c)
			return
		}
		if h.streams[userID] == nil {
			h.streams[userID] = make(map[*Stream]bool)
		}
		h.streams[userID][s] = true
	})
	return s
}

// Close ends the stream.
func (s *Stream) Close() {
	h := s.hub
	h.change(s.user, func() {
		delete(h.streams[s.user], s)
		if len(h.streams[s.user]) == 0 {
			delete(h.streams, s.user)
		}
	})
}

// Notify sends an event to every app a member has open.
func (h *Hub) Notify(userID int64, ev Event) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for s := range h.streams[userID] {
		select {
		case s.c <- ev:
		default:
		}
	}
}

// Connected notes that a member is connected to a table.
func (h *Hub) Connected(userID int64, slug, game string) {
	h.change(userID, func() {
		if h.tables[userID] == nil {
			h.tables[userID] = make(map[string]string)
		}
		h.tables[userID][slug] = game
	})
}

// Disconnected notes that a member's table connection went.
func (h *Hub) Disconnected(userID int64, slug string) {
	h.change(userID, func() {
		delete(h.tables[userID], slug)
		if len(h.tables[userID]) == 0 {
			delete(h.tables, userID)
		}
	})
}

// change applies f to a member's presence. If that makes them come
// online, go offline, or start or stop playing, their friends are told.
func (h *Hub) change(userID int64, f func()) {
	h.mu.Lock()
	defer h.mu.Unlock()
	online, playing := h.state(userID)
	f()
	nowOnline, nowPlaying := h.state(userID)
	if h.dir == nil || h.closed || (online == nowOnline && playing == nowPlaying) {
		return
	}
	h.pending.Go(func() { h.tellFriends(userID, nowOnline) })
}

func (h *Hub) state(userID int64) (online, playing bool) {
	playing = h.tables[userID] != nil
	return playing || h.streams[userID] != nil, playing
}

func (h *Hub) tellFriends(userID int64, online bool) {
	ctx, cancel := context.WithTimeout(context.Background(), dirTimeout)
	defer cancel()
	if !online {
		if err := h.dir.TouchLastSeen(ctx, userID); err != nil {
			h.log.Error("note last seen", "user", userID, "err", err)
		}
	}
	friends, err := h.dir.FriendIDs(ctx, userID)
	if err != nil {
		h.log.Error("list friends", "user", userID, "err", err)
		return
	}
	for _, id := range friends {
		h.Notify(id, FriendsChanged)
	}
}

// Status is what a member is doing, as one of their friends sees it.
type Status struct {
	Online bool
	// Game is what they are at a table for, if anything.
	Game string
	// Slug is that table, given only when the viewer is at it too.
	Slug string
}

// Status reports whether a member is online and what they are playing,
// preferring a table they share with viewer.
func (h *Hub) Status(userID, viewer int64) Status {
	h.mu.Lock()
	defer h.mu.Unlock()
	online, playing := h.state(userID)
	st := Status{Online: online}
	if !playing {
		return st
	}
	tables := h.tables[userID]
	slugs := slices.Sorted(maps.Keys(tables))
	st.Game = tables[slugs[0]]
	for _, slug := range slugs {
		if _, ok := h.tables[viewer][slug]; ok {
			st.Game, st.Slug = tables[slug], slug
			break
		}
	}
	return st
}

// Close shuts the hub: every stream's channel is closed, so the handlers
// serving them return, and pending notices are waited for.
func (h *Hub) Close() {
	h.mu.Lock()
	h.closed = true
	for _, streams := range h.streams {
		for s := range streams {
			close(s.c)
		}
	}
	clear(h.streams)
	h.mu.Unlock()
	h.pending.Wait()
}
