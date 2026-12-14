// Package chess implements Chess under the FIDE rules, including
// castling, en passant and promotion. A game is drawn by stalemate, by
// threefold repetition, by the fifty-move rule and when neither side has
// the pieces left to checkmate; repetition and fifty moves end the game
// at once, without a claim. A player who runs out of time draws instead
// of losing if the other side could not checkmate at all.
//
// Moves are written in UCI notation: "e2e4", "e1g1" for White's short
// castling, "e7e8q" for a promotion to a queen.
package chess

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"

	"github.com/khushmeeet/nightlight/server/internal/game"
)

// How a game ended, as the view reports it.
const (
	EndCheckmate   = "checkmate"
	EndStalemate   = "stalemate"
	EndRepetition  = "repetition"
	EndFiftyMoves  = "fifty-moves"
	EndNoMaterial  = "insufficient-material"
	fiftyMoveLimit = 100 // half-moves
)

// Advisor picks moves for the bot. In production it is a pool of
// Stockfish processes; the rules never depend on it.
type Advisor interface {
	// BestMove returns a move in UCI notation for the side to move after
	// moves have been played from the starting position. skill is
	// Stockfish's Skill Level, 0 to 20, and depth limits the search.
	BestMove(moves []string, skill, depth int) (string, error)
}

// level is a bot strength: Stockfish's Skill Level and search depth.
type level struct{ skill, depth int }

var levels = map[string]level{
	"easy":   {skill: 0, depth: 5},
	"medium": {skill: 5, depth: 8},
	"hard":   {skill: 10, depth: 12},
}

// Engine is the Chess rules engine.
type Engine struct {
	// Advisor picks the bot's moves. Without one, or when it fails, the
	// bot plays a short search of its own, whatever its level.
	Advisor Advisor
}

func (Engine) Info() game.Info {
	return game.Info{
		ID:         "chess",
		Name:       "Chess",
		Kind:       "Board",
		MinPlayers: 2,
		MaxPlayers: 2,
		Options: []game.Option{
			{
				// The first seat is the host's unless they chose another.
				Key:   "side",
				Label: "Side",
				Choices: []game.Choice{
					{Value: "white", Label: "White"},
					{Value: "black", Label: "Black"},
					{Value: "random", Label: "Random"},
				},
				Default: "random",
			},
			{
				Key:   "level",
				Label: "Bot level",
				Choices: []game.Choice{
					{Value: "easy", Label: "Easy"},
					{Value: "medium", Label: "Medium"},
					{Value: "hard", Label: "Hard"},
				},
				Default: "easy",
			},
		},
		Bots:  true,
		Draws: true,
	}
}

// New starts a game. The side option is the first seat's colour.
func (Engine) New(players int, opts game.Options, rng *rand.Rand) (game.Game, error) {
	if players != 2 {
		return nil, errors.New("chess: needs exactly two players")
	}
	white := 0
	switch opts["side"] {
	case "white":
	case "black":
		white = 1
	case "", "random":
		white = rng.IntN(2)
	default:
		return nil, fmt.Errorf("chess: no side %q", opts["side"])
	}
	lvl := opts["level"]
	if lvl == "" {
		lvl = "easy"
	}
	if _, ok := levels[lvl]; !ok {
		return nil, fmt.Errorf("chess: no bot level %q", lvl)
	}
	g := &Game{White: white, Level: lvl}
	if err := g.setUp(startFEN); err != nil {
		return nil, err
	}
	return g, nil
}

// Load restores a game by playing its moves again from the start.
func (Engine) Load(data []byte) (game.Game, error) {
	var saved Game
	if err := json.Unmarshal(data, &saved); err != nil {
		return nil, err
	}
	if saved.White != 0 && saved.White != 1 {
		return nil, errors.New("chess: bad white seat")
	}
	if _, ok := levels[saved.Level]; !ok {
		return nil, fmt.Errorf("chess: no bot level %q", saved.Level)
	}
	g := &Game{White: saved.White, Level: saved.Level}
	if err := g.setUp(startFEN); err != nil {
		return nil, err
	}
	for i, m := range saved.Moves {
		if err := g.Apply(g.seatToMove(), m, nil); err != nil {
			return nil, fmt.Errorf("chess: replaying move %d, %q: %w", i+1, m, err)
		}
	}
	return g, nil
}

// Game is a game in progress. Only White's seat, the bot level and the
// moves are saved; everything else follows from playing the moves.
type Game struct {
	// White is the seat that plays White.
	White int    `json:"white"`
	Level string `json:"level"`
	// Moves lists every move from the start, in UCI notation.
	Moves []string `json:"moves"`

	pos     position
	legal   []move         // the side to move's legal moves
	history []string       // the moves in SAN, with check signs
	seen    map[string]int // how often each position has occurred
	end     string         // how the game ended, or "" while it runs
}

// setUp starts the game from a position given in FEN.
func (g *Game) setUp(fen string) error {
	pos, err := parseFEN(fen)
	if err != nil {
		return err
	}
	g.pos = pos
	g.Moves = []string{}
	g.history = []string{}
	g.seen = map[string]int{}
	g.end = ""
	g.settle()
	return nil
}

// settle works out what follows from the position just reached: the
// legal moves, and whether the game is over.
func (g *Game) settle() {
	g.legal = g.pos.legalMoves()
	key := g.pos.key(g.legal)
	g.seen[key]++
	switch {
	case len(g.legal) == 0 && g.pos.inCheck():
		g.end = EndCheckmate
	case len(g.legal) == 0:
		g.end = EndStalemate
	case g.pos.deadDraw():
		g.end = EndNoMaterial
	case g.seen[key] >= 3:
		g.end = EndRepetition
	case g.pos.halfmove >= fiftyMoveLimit:
		g.end = EndFiftyMoves
	}
}

// seatToMove is the seat whose side is to move.
func (g *Game) seatToMove() int {
	if g.pos.turn == white {
		return g.White
	}
	return 1 - g.White
}

// sideOf is the side seat plays.
func (g *Game) sideOf(seat int) int {
	if seat == g.White {
		return white
	}
	return black
}

func (g *Game) ToMove() []int {
	if g.end != "" {
		return nil
	}
	return []int{g.seatToMove()}
}

func (g *Game) Legal(seat int) []string {
	if g.end != "" || seat != g.seatToMove() {
		return nil
	}
	out := make([]string, len(g.legal))
	for i, m := range g.legal {
		out[i] = m.String()
	}
	return out
}

func (g *Game) Apply(seat int, s string, _ *rand.Rand) error {
	if g.end != "" || seat != g.seatToMove() {
		return game.ErrIllegal
	}
	i := slices.IndexFunc(g.legal, func(m move) bool { return m.String() == s })
	if i < 0 {
		return game.ErrIllegal
	}
	m := g.legal[i]
	san := g.pos.san(m, g.legal)
	g.pos = g.pos.play(m)
	g.settle()
	switch {
	case g.end == EndCheckmate:
		san += "#"
	case g.pos.inCheck():
		san += "+"
	}
	g.Moves = append(g.Moves, s)
	g.history = append(g.history, san)
	return nil
}

// View is what every seat sees; nothing in chess is hidden.
type View struct {
	// FEN is the position in Forsyth–Edwards Notation.
	FEN string `json:"fen"`
	// White is the seat that plays White.
	White int `json:"white"`
	// Check is the square of the king in check, such as "e1", if any.
	Check string `json:"check,omitempty"`
	// History lists the moves so far in Standard Algebraic Notation.
	History []string `json:"history"`
	// End says how the game ended once it is over by the rules:
	// checkmate, stalemate, repetition, fifty-moves or
	// insufficient-material.
	End string `json:"end,omitempty"`
}

func (g *Game) View(int) any {
	v := View{FEN: g.pos.fen(), White: g.White, History: g.history, End: g.end}
	if g.pos.inCheck() {
		v.Check = squareName(g.pos.king(g.pos.turn))
	}
	return v
}

func (g *Game) Result() *game.Result {
	switch g.end {
	case "":
		return nil
	case EndCheckmate:
		return &game.Result{Winners: []int{1 - g.seatToMove()}, Reason: "finished"}
	default:
		return &game.Result{Winners: []int{}, Reason: "finished"}
	}
}

// DrawsOnTimeout reports whether seat running out of time draws: it does
// when the other side could never checkmate.
func (g *Game) DrawsOnTimeout(seat int) bool {
	return !g.pos.canMate(1 - g.sideOf(seat))
}
