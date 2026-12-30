package judge

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/khushmeeet/nightlight/server/internal/game"
)

// Request is a message a player sends. See package table for the protocol.
type Request struct {
	Type   string `json:"type"`
	Ref    string `json:"ref,omitempty"`
	V      int64  `json:"v,omitempty"`
	Token  string `json:"token,omitempty"`
	Move   string `json:"move,omitempty"`
	MoveID string `json:"moveId,omitempty"`
	Accept bool   `json:"accept,omitempty"`
}

// Message is a message a player receives: every type's fields together.
type Message struct {
	Type      string          `json:"type"`
	Ref       string          `json:"ref"`
	V         int64           `json:"v"`
	Slug      string          `json:"slug"`
	Game      string          `json:"game"`
	Seat      int             `json:"seat"`
	Phase     string          `json:"phase"`
	Setup     json.RawMessage `json:"setup"`
	Seats     []Seat          `json:"seats"`
	OpenSeats int             `json:"openSeats"`
	CanStart  bool            `json:"canStart"`
	View      json.RawMessage `json:"view"`
	ToMove    []int           `json:"toMove"`
	MoveBy    *time.Time      `json:"moveBy"`
	// TurnsHidden is set while ToMove names nobody but the viewer.
	TurnsHidden bool         `json:"turnsHidden"`
	Legal       []string     `json:"legal"`
	LastMove    *Move        `json:"lastMove"`
	Clock       *Clock       `json:"clock"`
	Result      *game.Result `json:"result"`
	Reason      string       `json:"reason"`
	Message     string       `json:"message"`
	Kind        string       `json:"kind"`
	Status      string       `json:"status"`
	From        int          `json:"from"`
	Token       string       `json:"token"`
}

// Seat is one seat as players see it.
type Seat struct {
	Seat       int    `json:"seat"`
	Kind       string `json:"kind"`
	Name       string `json:"name"`
	UserID     int64  `json:"userId"`
	Host       bool   `json:"host"`
	Ready      bool   `json:"ready"`
	Connected  bool   `json:"connected"`
	BotPlaying bool   `json:"botPlaying"`
	Resigned   bool   `json:"resigned"`
	Out        bool   `json:"out"`
}

// Move is the last move made, and the version it made. Seat is -1 for one
// that someone else made while turns were hidden.
type Move struct {
	Seat int    `json:"seat"`
	Move string `json:"move"`
	V    int64  `json:"v"`
}

// Clock is each seat's time left, in milliseconds.
type Clock struct {
	Left       []int64   `json:"left"`
	Running    []int     `json:"running"`
	ServerTime time.Time `json:"serverTime"`
}

// farewells are the reasons a table may give for closing. One that crashed
// says so too, but a game's rules should never crash.
var farewells = []string{"cancelled", "left", "removed", "expired", "abandoned", "ended", "restarting", "not_found"}

// Table judges one table by what its players send and receive. Tell it
// about each message on every connection, in the order they were sent and
// received; it reports what it finds wrong through the function it was
// made with. Connections are named by whoever runs them, never reused.
//
// What it checks:
//
//   - every request gets one answer, and nothing is answered unasked
//   - a move is played only if it was offered, and is then the last move
//     in the state sent with the ack
//   - the version never goes back, on a connection or at the table, and
//     two states with one version are the same state
//   - while a game is played somebody can move, and each player is offered
//     moves exactly when it is their turn
//   - while turns are hidden, nobody is told who else is to move, or who
//     moved
//   - a finished game has one result that never changes, won by players
//     who are still in it
//   - a move that was acked is never lost, even by a crash
//
// It is not safe for concurrent use.
type Table struct {
	report func(problem string)
	conns  map[string]*conn
	// at holds what was seen at recent versions, which every later sight
	// of them must match.
	at map[int64]*seen
	// newest is the highest version anyone has seen.
	newest int64
	// acked is the last move the server said it played, by its version.
	acked  *Move
	played map[string]bool // move ids answered with an ack
	result *game.Result    // how the game ended
	ended  int64           // the version at which it was first seen over
	next   string          // the rematch's slug
}

type conn struct {
	seat    int
	v       int64
	state   *Message // the newest state, if any
	welcome bool
	closed  bool // the server said goodbye
	asked   []asked
}

// asked is a request waiting for its answer.
type asked struct {
	Request
	offered bool // the move was among those offered before it was played
}

type seen struct {
	phase  string
	toMove []int // nil while turns are hidden
	hidden bool
	seats  []Seat
	result *game.Result
	// moves are the last move as the player who made it saw it, and as the
	// others did, who may not be shown all of it.
	moves [2]*Move
	views map[int][]byte
	legal map[int][]string
}

// NewTable returns a judge for one table that calls report with each
// problem it finds.
func NewTable(report func(problem string)) *Table {
	return &Table{report: report, conns: map[string]*conn{}, at: map[int64]*seen{}, played: map[string]bool{}}
}

func (t *Table) bad(name, format string, args ...any) {
	t.report(name + ": " + fmt.Sprintf(format, args...))
}

func (t *Table) conn(name string) *conn {
	c := t.conns[name]
	if c == nil {
		c = &conn{seat: -1}
		t.conns[name] = c
	}
	return c
}

// Sent notes a request that wants an answer.
func (t *Table) Sent(name string, r Request) {
	c := t.conn(name)
	if r.Ref == "" {
		return
	}
	c.asked = append(c.asked, asked{Request: r, offered: c.state != nil && slices.Contains(c.state.Legal, r.Move)})
}

// Ended notes that a connection is gone, and with it any answers on their
// way.
func (t *Table) Ended(name string) { delete(t.conns, name) }

// Restarted notes that the server died, with the table's version v the
// last it had stored. Everything players were told must be in there,
// unless unsaved says the server had said it couldn't save. Then even
// version v may not be the one they saw: it can be a move that was refused
// because the database's answer was lost, where players went on to
// something else.
func (t *Table) Restarted(v int64, unsaved bool) {
	clear(t.conns)
	if t.acked != nil && t.acked.V > v {
		t.bad("restart", "the move %q was acked at version %d, but only version %d was kept", t.acked.Move, t.acked.V, v)
	}
	if v < t.newest && !unsaved {
		t.bad("restart", "players saw version %d, but only version %d was kept", t.newest, v)
	}
	t.newest = min(t.newest, v)
	kept := v // the last version that must still be as players saw it
	if unsaved {
		kept = v - 1
	}
	for at := range t.at {
		if at > kept {
			delete(t.at, at)
		}
	}
	if t.ended > kept {
		t.result, t.ended = nil, 0
	}
}

// Settled checks that nothing is left hanging. Call it once everything
// sent has had time to be answered, with no more on its way, but for the
// connections named in except.
func (t *Table) Settled(except ...string) {
	for _, name := range slices.Sorted(maps.Keys(t.conns)) {
		c := t.conns[name]
		if c.closed || !c.welcome || slices.Contains(except, name) {
			continue
		}
		for _, a := range c.asked {
			t.bad(name, "%s %q was never answered", a.Type, a.Move)
		}
		c.asked = nil
		if c.v != t.newest {
			t.bad(name, "is at version %d, while the table is at %d", c.v, t.newest)
		}
	}
}

// Received judges a message as a player got it.
func (t *Table) Received(name string, data []byte) Message {
	var m Message
	if err := json.Unmarshal(data, &m); err != nil {
		t.bad(name, "unreadable message %.200q: %v", data, err)
		return m
	}
	c := t.conn(name)
	if c.closed {
		t.bad(name, "%s after the goodbye", m.Type)
	}
	if !c.welcome && !slices.Contains([]string{"welcome", "error", "closed"}, m.Type) {
		t.bad(name, "%s before the welcome", m.Type)
	}
	switch m.Type {
	case "welcome", "lobby", "state", "ack", "reject", "game-over":
		if m.V < c.v {
			t.bad(name, "%s at version %d after version %d", m.Type, m.V, c.v)
		}
		c.v = max(c.v, m.V)
		t.newest = max(t.newest, m.V)
	}
	switch m.Type {
	case "welcome":
		c.welcome, c.seat = true, m.Seat
		t.answer(name, c, m)
	case "lobby":
		t.lobby(name, m)
	case "state":
		t.state(name, c, m)
		c.state = &m
		// Moves on their way may be answers to this very state: the server
		// had moved on when they were sent. A state that shows the player's
		// own move comes after that move, so what it offers is too late.
		if m.LastMove == nil || m.LastMove.Seat != c.seat {
			for i := range c.asked {
				c.asked[i].offered = c.asked[i].offered || slices.Contains(m.Legal, c.asked[i].Move)
			}
		}
	case "ack", "reject":
		t.answer(name, c, m)
	case "game-over":
		if c.state == nil || c.state.V != m.V || !reflect.DeepEqual(c.state.Result, m.Result) {
			t.bad(name, "the game is over with %+v, but the state doesn't say so", m.Result)
		}
	case "offer":
		if m.Kind == "rematch" {
			if t.next != "" && t.next != m.Slug {
				t.bad(name, "a rematch at %s, when one was already offered at %s", m.Slug, t.next)
			}
			t.next = m.Slug
		}
	case "closed":
		c.closed = true
		if !slices.Contains(farewells, m.Reason) {
			t.bad(name, "the table closed: %q", m.Reason)
		}
	case "presence", "pong", "error":
	default:
		t.bad(name, "unknown message %.200s", data)
	}
	return m
}

// answer matches an ack, reject or welcome to its request.
func (t *Table) answer(name string, c *conn, m Message) {
	i := slices.IndexFunc(c.asked, func(a asked) bool { return a.Ref == m.Ref })
	if i < 0 {
		if m.Ref != "" || m.Type == "ack" {
			t.bad(name, "%s for %q, which wasn't waiting for an answer", m.Type, m.Ref)
		}
		return
	}
	a := c.asked[i]
	c.asked = slices.Delete(c.asked, i, i+1)
	if full := a.Type == "hello" || a.Type == "sync"; full != (m.Type == "welcome") {
		t.bad(name, "%s was answered with %s", a.Type, m.Type)
		return
	}
	if m.Type == "reject" && m.Reason == "internal" {
		t.bad(name, "%s %q failed: %s", a.Type, a.Move, m.Message)
	}
	if m.Type != "ack" || a.Type != "move" {
		return
	}
	if a.MoveID != "" {
		if t.played[a.MoveID] {
			return // sent again; it was played the first time
		}
		t.played[a.MoveID] = true
	}
	// Landlord's trade offers are typed out, not picked from the list.
	if !a.offered && !strings.HasPrefix(a.Move, "offer:") {
		t.bad(name, "the move %q was played, but never offered", a.Move)
	}
	if c.state == nil || c.state.V != m.V || c.state.LastMove == nil {
		t.bad(name, "the move %q was acked at version %d without a state that shows it", a.Move, m.V)
		return
	}
	if lm := c.state.LastMove; lm.Seat != c.seat || lm.Move != a.Move {
		t.bad(name, "the move %q was acked, but the last move is %+v", a.Move, *lm)
	} else {
		t.acked = lm
	}
}

func (t *Table) lobby(name string, m Message) {
	var setup struct {
		Players      int  `json:"players"`
		FillWithBots bool `json:"fillWithBots"`
	}
	if err := json.Unmarshal(m.Setup, &setup); err != nil || setup.Players != len(m.Seats) {
		t.bad(name, "a lobby of %d seats set up for %d (%v)", len(m.Seats), setup.Players, err)
	}
	open, start := 0, true
	for _, s := range m.Seats {
		switch {
		case s.Kind == "open":
			open++
			start = start && setup.FillWithBots
		case !s.Ready && !s.Host:
			start = false
		}
	}
	if open != m.OpenSeats || start != m.CanStart {
		t.bad(name, "a lobby with %d open seats that can start %v says %d and %v", open, start, m.OpenSeats, m.CanStart)
	}
}

func (t *Table) state(name string, c *conn, m Message) {
	n := len(m.Seats)
	if m.Seat != c.seat || c.seat < 0 || c.seat >= n {
		t.bad(name, "sits at %d, but got the view of seat %d of %d", c.seat, m.Seat, n)
		return
	}
	t.sameAs(name, m)

	mine := slices.Contains(m.ToMove, m.Seat) && !m.Seats[m.Seat].BotPlaying
	switch {
	case m.TurnsHidden && (m.Phase != "playing" || slices.ContainsFunc(m.ToMove, func(s int) bool { return s != m.Seat }) || len(m.ToMove) == 0 && m.MoveBy != nil):
		t.bad(name, "turns are hidden at version %d in phase %s, but seat %d is told that seats %v are to move by %v", m.V, m.Phase, m.Seat, m.ToMove, m.MoveBy)
	case m.Phase == "playing" && len(m.ToMove) == 0 && !m.TurnsHidden:
		t.bad(name, "nobody can move at version %d, and the game isn't over", m.V)
	case mine != (len(m.Legal) > 0):
		t.bad(name, "seats %v are to move at version %d, but seat %d has %d moves", m.ToMove, m.V, m.Seat, len(m.Legal))
	case (m.Phase == "finished") != (m.Result != nil), m.Phase == "finished" && len(m.ToMove) > 0:
		t.bad(name, "phase %s with result %+v and seats %v to move", m.Phase, m.Result, m.ToMove)
	case m.Phase != "playing" && m.Phase != "finished":
		t.bad(name, "a state in phase %q", m.Phase)
	}
	for i, s := range m.ToMove {
		if s < 0 || s >= n || slices.Contains(m.ToMove[:i], s) || m.Seats[s].Out {
			t.bad(name, "seats %v are to move at version %d, with %+v", m.ToMove, m.V, m.Seats)
		}
	}

	if lm := m.LastMove; lm != nil {
		nobody := lm.Seat == -1 && lm.Move == ""
		if lm.V > m.V || !nobody && (lm.Seat < 0 || lm.Seat >= n) {
			t.bad(name, "the last move at version %d is %+v", m.V, *lm)
		}
		if before := t.at[lm.V-1]; before != nil && lm.Seat != m.Seat && nobody != before.hidden {
			t.bad(name, "the last move at version %d is shown as %+v, though turns were hidden %v when it was made", m.V, *lm, before.hidden)
		}
	}
	if a := t.acked; a != nil && m.V >= a.V && (m.LastMove == nil || m.LastMove.V < a.V) {
		t.bad(name, "the move %+v was acked, but is gone at version %d", *a, m.V)
	}

	if cl := m.Clock; cl != nil {
		if len(cl.Left) != n || slices.Min(cl.Left) < 0 {
			t.bad(name, "clocks %v for %d seats", cl.Left, n)
		}
		for _, s := range cl.Running {
			if !slices.Contains(m.ToMove, s) {
				t.bad(name, "seat %d's clock runs while seats %v are to move", s, m.ToMove)
			}
		}
	}

	if m.Result == nil {
		if t.result != nil && m.V >= t.ended {
			t.bad(name, "the game is being played again at version %d, after ending with %+v", m.V, *t.result)
		}
		return
	}
	if t.result == nil {
		t.result, t.ended = m.Result, m.V
		if m.Result.Reason == "" {
			t.bad(name, "the game ended for no reason: %+v", *m.Result)
		}
		if err := winners(m.Result.Winners, n); err != nil {
			t.bad(name, "%v", err)
			return
		}
		for _, w := range m.Result.Winners {
			if m.Seats[w].Out {
				t.bad(name, "seat %d left, but won: %+v", w, *m.Result)
			}
		}
	} else if !reflect.DeepEqual(t.result, m.Result) {
		t.bad(name, "the result was %+v, and is now %+v", *t.result, *m.Result)
	}
}

// remembered is how many versions back a state is kept to compare with.
const remembered = 64

// sameAs checks that everything seen at one version is the same, whoever
// sees it and whenever. Who is connected isn't part of the version.
func (t *Table) sameAs(name string, m Message) {
	seats := slices.Clone(m.Seats)
	for i := range seats {
		seats[i].Connected = false
	}
	toMove := m.ToMove
	if m.TurnsHidden {
		toMove = nil // it differs from player to player
	}
	s := t.at[m.V]
	if s == nil {
		delete(t.at, m.V-remembered)
		s = &seen{phase: m.Phase, toMove: toMove, hidden: m.TurnsHidden, seats: seats, result: m.Result, views: map[int][]byte{}, legal: map[int][]string{}}
		t.at[m.V] = s
	}
	if s.phase != m.Phase || !slices.Equal(s.toMove, toMove) || s.hidden != m.TurnsHidden || !slices.Equal(s.seats, seats) || !reflect.DeepEqual(s.result, m.Result) {
		t.bad(name, "version %d was %s with %v to move, seats %+v and result %+v, and is now %s with %v, %+v and %+v",
			m.V, s.phase, s.toMove, s.seats, s.result, m.Phase, m.ToMove, seats, m.Result)
	}
	who := 0
	if m.LastMove != nil && m.LastMove.Seat != m.Seat {
		who = 1
	}
	if s.moves[who] == nil {
		s.moves[who] = m.LastMove
	}
	if !reflect.DeepEqual(s.moves[who], m.LastMove) {
		t.bad(name, "the last move at version %d was %+v, and is now %+v", m.V, s.moves[who], m.LastMove)
	}
	if v, ok := s.views[m.Seat]; !ok {
		s.views[m.Seat], s.legal[m.Seat] = m.View, m.Legal
	} else if !bytes.Equal(v, m.View) || !slices.Equal(s.legal[m.Seat], m.Legal) {
		t.bad(name, "seat %d's view of version %d was %s with moves %q, and is now %s with %q", m.Seat, m.V, v, s.legal[m.Seat], m.View, m.Legal)
	}
}

// Newest is the highest version anyone has seen.
func (t *Table) Newest() int64 { return t.newest }
