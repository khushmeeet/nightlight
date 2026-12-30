package table

import (
	"time"

	"github.com/khushmeeet/nightlight/server/internal/game"
)

// The live protocol: one WebSocket per table, small JSON messages. Every
// message has a type; requests may carry ref, a client id the reply
// echoes, and v, the table version the client last saw. A move is stale
// if its v is older than the start of the mover's turn or their own last
// move; moves other players make meanwhile don't count against it.
//
// A connection that ends without a closed message should be reopened. A
// server restart ends connections that way, and while it is stopping it
// refuses new ones with close code 1012 (service restart).

// inMsg is any message a client sends. Fields beyond type, ref and v are
// used by some types only.
type inMsg struct {
	Type   string `json:"type"`
	Ref    string `json:"ref,omitempty"`
	V      int64  `json:"v,omitempty"`
	Token  string `json:"token,omitempty"`  // hello
	Move   string `json:"move,omitempty"`   // move
	MoveID string `json:"moveId,omitempty"` // move
	Accept bool   `json:"accept,omitempty"` // answer-draw
}

// Client message types.
const (
	msgHello      = "hello"
	msgReady      = "ready"
	msgUnready    = "unready"
	msgStart      = "start"
	msgMove       = "move"
	msgResign     = "resign"
	msgOfferDraw  = "offer-draw"
	msgAnswerDraw = "answer-draw"
	msgRematch    = "rematch"
	msgSync       = "sync"
	msgPing       = "ping"
)

// SeatInfo describes one seat for lobby and state messages.
type SeatInfo struct {
	Seat      int    `json:"seat"`
	Kind      string `json:"kind"` // open, member, guest or bot
	Name      string `json:"name,omitempty"`
	Handle    string `json:"handle,omitempty"`
	UserID    int64  `json:"userId,omitempty"`
	Colour    string `json:"colour,omitempty"`
	Host      bool   `json:"host,omitempty"`
	Ready     bool   `json:"ready"`
	Connected bool   `json:"connected"`
	// BotPlaying is set when a bot plays for a player who resigned, or
	// who left a bigger game and hasn't come back.
	BotPlaying bool `json:"botPlaying,omitempty"`
	// Resigned is set when the player resigned rather than left.
	Resigned bool `json:"resigned,omitempty"`
	// Out is set when the player left a live game and it played on
	// without them.
	Out bool `json:"out,omitempty"`
}

type welcomeMsg struct {
	Type       string    `json:"type"`
	Ref        string    `json:"ref,omitempty"`
	V          int64     `json:"v"`
	Slug       string    `json:"slug"`
	Game       string    `json:"game"`
	Seat       int       `json:"seat"`
	Host       bool      `json:"host"`
	Phase      Phase     `json:"phase"`
	ServerTime time.Time `json:"serverTime"`
}

type lobbyMsg struct {
	Type      string     `json:"type"`
	V         int64      `json:"v"`
	Setup     Setup      `json:"setup"`
	Seats     []SeatInfo `json:"seats"`
	OpenSeats int        `json:"openSeats"`
	CanStart  bool       `json:"canStart"`
}

// stateMsg is one player's view of a running or finished game. It is sent
// whole after every change: it is a few kilobytes at most, and a full
// state keeps clients from drifting out of step.
type stateMsg struct {
	Type   string     `json:"type"`
	V      int64      `json:"v"`
	Phase  Phase      `json:"phase"`
	Seat   int        `json:"seat"`
	Seats  []SeatInfo `json:"seats"`
	View   any        `json:"view"`
	ToMove []int      `json:"toMove"`
	// TurnsHidden is set while the game keeps secret who is to move (see
	// game.TurnHider). ToMove then names the viewer or nobody.
	TurnsHidden bool `json:"turnsHidden,omitempty"`
	// MoveBy is when a slow game's time for the move runs out: the
	// viewer's own if they are to move, or else the first of the others',
	// unless turns are hidden.
	MoveBy   *time.Time   `json:"moveBy,omitempty"`
	Legal    []string     `json:"legal"`
	LastMove *LastMove    `json:"lastMove,omitempty"`
	Clock    *clockMsg    `json:"clock,omitempty"`
	Result   *game.Result `json:"result,omitempty"`
}

// LastMove is the most recent move, for highlighting. V is the version
// the move made, and changes only with a new move: a client can tell a
// move from a change that sends the last one again, such as a
// resignation, even when two moves in a row are the same ("roll"). Of a
// move made while turns were hidden, only the player who made it is shown
// more than V: for the others Seat is -1 and Move empty.
type LastMove struct {
	Seat int    `json:"seat"`
	Move string `json:"move"`
	V    int64  `json:"v"`
	// Hidden marks a move made while turns were hidden. It is stored, but
	// never sent.
	Hidden bool `json:"hidden,omitempty"`
}

// clockMsg gives each seat's time left as of ServerTime; clients count the
// running clocks down locally.
type clockMsg struct {
	Type       string    `json:"type"`
	Left       []int64   `json:"left"` // milliseconds
	Running    []int     `json:"running"`
	ServerTime time.Time `json:"serverTime"`
}

type ackMsg struct {
	Type string `json:"type"`
	Ref  string `json:"ref,omitempty"`
	V    int64  `json:"v"`
}

type rejectMsg struct {
	Type    string `json:"type"`
	Ref     string `json:"ref,omitempty"`
	V       int64  `json:"v"`
	Reason  string `json:"reason"`
	Message string `json:"message"`
}

type presenceMsg struct {
	Type      string     `json:"type"`
	Seat      int        `json:"seat"`
	Connected bool       `json:"connected"`
	HeldUntil *time.Time `json:"heldUntil,omitempty"`
}

// offerMsg announces a draw offer and its answer, or a rematch table.
type offerMsg struct {
	Type   string `json:"type"`
	Kind   string `json:"kind"`   // draw or rematch
	Status string `json:"status"` // open, declined or accepted
	From   int    `json:"from"`
	// For a rematch: the new table, and for guests a token for it.
	Slug  string `json:"slug,omitempty"`
	Token string `json:"token,omitempty"`
}

type gameOverMsg struct {
	Type    string       `json:"type"`
	V       int64        `json:"v"`
	Result  *game.Result `json:"result"`
	Rematch bool         `json:"rematch"`
}

type closedMsg struct {
	Type   string `json:"type"`
	Reason string `json:"reason"`
}

type errorMsg struct {
	Type    string `json:"type"`
	Ref     string `json:"ref,omitempty"`
	Message string `json:"message"`
}

type pongMsg struct {
	Type string `json:"type"`
}

func newError(ref, message string) errorMsg {
	return errorMsg{Type: "error", Ref: ref, Message: message}
}
