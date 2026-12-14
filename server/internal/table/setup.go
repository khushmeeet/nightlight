package table

import (
	"fmt"
	"net/http"

	"github.com/khushmeeet/nightlight/server/internal/game"
)

// Phase is where a table is in its life: lobby → playing → finished, or
// closed when the host cancels or the table expires.
type Phase string

const (
	PhaseLobby    Phase = "lobby"
	PhasePlaying  Phase = "playing"
	PhaseFinished Phase = "finished"
	PhaseClosed   Phase = "closed"
)

// Pace is how quickly a game is played.
type Pace string

const (
	// PaceLive games are played in one sitting, optionally on a clock.
	PaceLive Pace = "live"
	// PaceSlow games wait between moves for hours or days. Members only.
	PaceSlow Pace = "slow"
)

// After a live player's connection drops and the grace period runs out,
// the table either lets a bot play their seat or lets the others claim
// the win.
const (
	OnDisconnectBot   = "bot"
	OnDisconnectClaim = "claim"
)

// Setup is a table's configuration, chosen by the host before the start.
type Setup struct {
	Players      int          `json:"players"`
	FillWithBots bool         `json:"fillWithBots"`
	Pace         Pace         `json:"pace"`
	Clock        *Clock       `json:"clock,omitempty"`
	OnDisconnect string       `json:"onDisconnect"`
	Options      game.Options `json:"options"`
}

// Clock is a chess-style time control: each player has Initial seconds in
// all and gains Increment seconds after each of their moves.
type Clock struct {
	Initial   int `json:"initial"`
	Increment int `json:"increment"`
}

// normalize checks a setup against the game and fills in defaults.
func (s Setup) normalize(info game.Info, host Player) (Setup, error) {
	if s.Players == 0 {
		s.Players = info.MinPlayers
	}
	if s.Players < info.MinPlayers || s.Players > info.MaxPlayers {
		if info.MinPlayers == info.MaxPlayers {
			return s, invalidf("%s is for %d players.", info.Name, info.MinPlayers)
		}
		return s, invalidf("%s is for %d to %d players.", info.Name, info.MinPlayers, info.MaxPlayers)
	}
	if s.FillWithBots && !info.Bots {
		return s, invalidf("%s has no bots yet.", info.Name)
	}

	switch s.Pace {
	case "":
		s.Pace = PaceLive
	case PaceLive:
	case PaceSlow:
		if !host.IsMember() {
			return s, ErrMembersOnly
		}
		if s.Clock != nil {
			return s, invalidf("Slow games have no clock.")
		}
	default:
		return s, invalidf("Pick a live or slow game.")
	}

	if c := s.Clock; c != nil {
		if c.Initial < 30 || c.Initial > 3*60*60 {
			return s, invalidf("Give each player between 30 seconds and 3 hours.")
		}
		if c.Increment < 0 || c.Increment > 60 {
			return s, invalidf("Add between 0 and 60 seconds a move.")
		}
	}

	switch s.OnDisconnect {
	case "":
		s.OnDisconnect = OnDisconnectClaim
		if info.Bots {
			s.OnDisconnect = OnDisconnectBot
		}
	case OnDisconnectClaim:
	case OnDisconnectBot:
		if !info.Bots {
			return s, invalidf("%s has no bots yet.", info.Name)
		}
	default:
		return s, invalidf("Pick what happens when someone drops out: bot or claim.")
	}

	opts, err := info.CheckOptions(s.Options)
	if err != nil {
		return s, invalidf("%v.", err)
	}
	s.Options = opts
	return s, nil
}

// Player is a person at a table: a member, or a guest known only by name.
// The JSON form is for snapshots only; clients see SeatInfo.
type Player struct {
	UserID  int64  `json:"userId,omitempty"`
	GuestID string `json:"guestId,omitempty"`
	Handle  string `json:"handle,omitempty"`
	Name    string `json:"name"`
	Colour  string `json:"colour,omitempty"`
}

// IsMember reports whether the player has an account.
func (p Player) IsMember() bool { return p.UserID != 0 }

// Is reports whether p and q are the same person.
func (p Player) Is(q Player) bool {
	if p.UserID != 0 || q.UserID != 0 {
		return p.UserID == q.UserID
	}
	return p.GuestID != "" && p.GuestID == q.GuestID
}

// Error is a request the table refused, with a code the client can act on.
type Error struct {
	Code    string
	Message string
}

func (e *Error) Error() string { return e.Message }

// HTTPStatus is the status an HTTP endpoint reports for the error.
func (e *Error) HTTPStatus() int {
	switch e.Code {
	case "not_found":
		return http.StatusNotFound
	case "not_host", "not_seated", "members_only":
		return http.StatusForbidden
	case "invalid":
		return http.StatusBadRequest
	case "closing":
		return http.StatusServiceUnavailable
	default:
		return http.StatusConflict
	}
}

func invalidf(format string, args ...any) *Error {
	return &Error{Code: "invalid", Message: fmt.Sprintf(format, args...)}
}

var (
	ErrNotFound    = &Error{"not_found", "That table doesn't exist, or its game has ended."}
	ErrFull        = &Error{"full", "Every seat at this table is taken."}
	ErrSeatTaken   = &Error{"seat_taken", "Someone already sits there."}
	ErrStarted     = &Error{"started", "This game has already started."}
	ErrNotHost     = &Error{"not_host", "Only the host can do that."}
	ErrNotSeated   = &Error{"not_seated", "Take a seat at this table first."}
	ErrMembersOnly = &Error{"members_only", "Slow games are for members. Sign up to play one."}
	ErrHostLeaving = &Error{"host_leaving", "The host can't leave; cancel the table instead."}
	ErrNotReady    = &Error{"not_ready", "Wait until every seat is filled and everyone is ready."}
	ErrWrongPhase  = &Error{"wrong_phase", "That can't be done at this point in the game."}
	ErrNotYourTurn = &Error{"not_your_turn", "It isn't your turn."}
	ErrIllegal     = &Error{"illegal", "That move isn't allowed."}
	ErrStale       = &Error{"stale", "The game moved on; here is the latest state."}
	ErrNotAllowed  = &Error{"not_allowed", "That isn't allowed at this table."}
	ErrClosing     = &Error{"closing", "The server is restarting. Try again in a minute."}
)
