// Package checkers implements Checkers (English draughts) on an 8×8
// board. Men move one square diagonally forward and capture by jumping;
// a man that reaches the far row becomes a king, which moves both ways.
// Capturing is compulsory, a capture must be followed to its end, and a
// player with no move left loses.
//
// The 32 dark squares are numbered 1 to 32 in the usual way, and moves are
// written with them: "11-15" for a step, "15x24" for a capture and
// "15x24x31" for a capture of two pieces.
package checkers

import (
	"encoding/json"
	"errors"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"

	"github.com/khushmeeet/nightlight/server/internal/game"
)

// Pieces on the board. Seat 0 plays the dark pieces, which start on
// squares 1 to 12 and move first; seat 1 plays the light ones on 21 to 32.
const (
	Empty     = '.'
	DarkMan   = 'b'
	DarkKing  = 'B'
	LightMan  = 'w'
	LightKing = 'W'
)

const (
	squares = 32
	// quietLimit draws a game after 40 moves each with no capture and no
	// man moved.
	quietLimit = 80
)

// Engine is the Checkers rules engine.
type Engine struct{}

func (Engine) Info() game.Info {
	return game.Info{
		ID:         "checkers",
		Name:       "Checkers",
		Kind:       "Board",
		MinPlayers: 2,
		MaxPlayers: 2,
		Options:    []game.Option{},
		Bots:       true,
		Draws:      true,
	}
}

func (Engine) New(players int, _ game.Options, _ *rand.Rand) (game.Game, error) {
	if players != 2 {
		return nil, errors.New("checkers: needs exactly two players")
	}
	return &Game{Board: strings.Repeat("b", 12) + strings.Repeat(".", 8) + strings.Repeat("w", 12), Winner: -1}, nil
}

func (Engine) Load(data []byte) (game.Game, error) {
	g := new(Game)
	if err := json.Unmarshal(data, g); err != nil {
		return nil, err
	}
	if len(g.Board) != squares {
		return nil, errors.New("checkers: bad board")
	}
	return g, nil
}

// Game is a game in progress. Nothing is hidden, so it is also every
// player's view.
type Game struct {
	// Board holds one piece letter per square: square n is Board[n-1].
	Board string `json:"board"`
	Turn  int    `json:"turn"`
	// Quiet counts moves since the last capture or man moved.
	Quiet  int  `json:"quiet"`
	Over   bool `json:"over"`
	Winner int  `json:"winner"` // -1 for none or a draw
}

func (g *Game) ToMove() []int {
	if g.Over {
		return nil
	}
	return []int{g.Turn}
}

func (g *Game) Legal(seat int) []string {
	if g.Over || seat != g.Turn {
		return nil
	}
	b := g.board()
	moves := b.moves(seat)
	out := make([]string, len(moves))
	for i, m := range moves {
		out[i] = m.String()
	}
	return out
}

func (g *Game) Apply(seat int, move string, _ *rand.Rand) error {
	if !slices.Contains(g.Legal(seat), move) {
		return game.ErrIllegal
	}
	b := g.board()
	m := parse(move)
	manMoved := !isKing(b[m.path[0]])
	b.play(m)
	g.Board = string(b[:])

	if m.capture || manMoved {
		g.Quiet = 0
	} else {
		g.Quiet++
	}
	g.Turn = 1 - seat
	switch {
	case len(b.moves(g.Turn)) == 0:
		g.Over, g.Winner = true, seat
	case g.Quiet >= quietLimit:
		g.Over = true
	}
	return nil
}

func (g *Game) View(int) any { return g }

func (g *Game) Result() *game.Result {
	if !g.Over {
		return nil
	}
	winners := []int{}
	if g.Winner >= 0 {
		winners = append(winners, g.Winner)
	}
	return &game.Result{Winners: winners, Reason: "finished"}
}

// The board -----------------------------------------------------------------

// board is the position as an array, indexed by square number - 1.
type board [squares]byte

func (g *Game) board() board {
	var b board
	copy(b[:], g.Board)
	return b
}

// coords gives the row and column of square index i. Row 0 is the dark
// side's back row; on even rows the dark squares are the odd columns.
func coords(i int) (row, col int) {
	row = i / 4
	col = 2 * (i % 4)
	if row%2 == 0 {
		col++
	}
	return row, col
}

// index is the square index at row, col, or -1 off the board. It is only
// asked about dark squares: a diagonal step from one lands on another.
func index(row, col int) int {
	if row < 0 || row > 7 || col < 0 || col > 7 {
		return -1
	}
	return row*4 + col/2
}

func owner(p byte) int {
	switch p {
	case DarkMan, DarkKing:
		return 0
	case LightMan, LightKing:
		return 1
	}
	return -1
}

func isKing(p byte) bool { return p == DarkKing || p == LightKing }

// directions lists the row and column steps the piece on i may take.
func (b *board) directions(i int) [][2]int {
	switch b[i] {
	case DarkMan:
		return [][2]int{{1, -1}, {1, 1}}
	case LightMan:
		return [][2]int{{-1, -1}, {-1, 1}}
	default:
		return [][2]int{{1, -1}, {1, 1}, {-1, -1}, {-1, 1}}
	}
}

// move is a path of square indexes, taken by steps or by captures.
type move struct {
	path    []int
	capture bool
}

func (m move) String() string {
	sep := "-"
	if m.capture {
		sep = "x"
	}
	parts := make([]string, len(m.path))
	for k, i := range m.path {
		parts[k] = strconv.Itoa(i + 1)
	}
	return strings.Join(parts, sep)
}

// parse reads a move already known to be legal.
func parse(s string) move {
	m := move{capture: strings.Contains(s, "x")}
	for _, f := range strings.FieldsFunc(s, func(r rune) bool { return r == 'x' || r == '-' }) {
		n, _ := strconv.Atoi(f)
		m.path = append(m.path, n-1)
	}
	return m
}

// moves lists seat's legal moves: its captures if it has any, otherwise
// its steps.
func (b *board) moves(seat int) []move {
	var captures, steps []move
	for i := range squares {
		if owner(b[i]) != seat {
			continue
		}
		captures = append(captures, b.jumps(i, []int{i})...)
		if len(captures) > 0 {
			continue
		}
		r, c := coords(i)
		for _, d := range b.directions(i) {
			if to := index(r+d[0], c+d[1]); to >= 0 && b[to] == Empty {
				steps = append(steps, move{path: []int{i, to}})
			}
		}
	}
	if len(captures) > 0 {
		return captures
	}
	return steps
}

// jumps lists every complete capture by the piece on from, which has come
// along path so far.
func (b *board) jumps(from int, path []int) []move {
	var out []move
	r, c := coords(from)
	for _, d := range b.directions(from) {
		over, to := index(r+d[0], c+d[1]), index(r+2*d[0], c+2*d[1])
		if over < 0 || to < 0 || b[to] != Empty || owner(b[over]) != 1-owner(b[from]) {
			continue
		}
		next := *b
		crowned := next.jump(from, over, to)
		step := append(slices.Clone(path), to)
		if more := next.jumps(to, step); !crowned && len(more) > 0 {
			out = append(out, more...)
		} else {
			out = append(out, move{path: step, capture: true})
		}
	}
	return out
}

// jump moves the piece on from over the piece on over, which is taken, to
// to. It reports whether a man was crowned, which ends the move.
func (b *board) jump(from, over, to int) bool {
	b[over] = Empty
	return b.step(from, to)
}

// step moves the piece on from to to, crowning a man that reaches the far
// row, and reports whether it did.
func (b *board) step(from, to int) bool {
	p := b[from]
	b[from], b[to] = Empty, p
	row, _ := coords(to)
	switch {
	case p == DarkMan && row == 7:
		b[to] = DarkKing
	case p == LightMan && row == 0:
		b[to] = LightKing
	default:
		return false
	}
	return true
}

// play makes a move already known to be legal.
func (b *board) play(m move) {
	for k := 1; k < len(m.path); k++ {
		from, to := m.path[k-1], m.path[k]
		if m.capture {
			r1, c1 := coords(from)
			r2, c2 := coords(to)
			b.jump(from, index((r1+r2)/2, (c1+c2)/2), to)
		} else {
			b.step(from, to)
		}
	}
}

// The bot ---------------------------------------------------------------------

const (
	// botDepth is how many moves ahead the bot looks.
	botDepth = 5
	// inf bounds every score the search gives.
	inf = 1 << 30
)

// BotMove searches a few moves ahead for the move that leaves it best off
// in material, choosing at random among equally good moves.
func (Engine) BotMove(gg game.Game, seat int, rng *rand.Rand) string {
	b := gg.(*Game).board()
	return b.best(seat, botDepth, rng).String()
}

// best is seat's best move by a search depth moves deep.
func (b *board) best(seat, depth int, rng *rand.Rand) move {
	moves := b.moves(seat)
	rng.Shuffle(len(moves), func(i, j int) { moves[i], moves[j] = moves[j], moves[i] })
	best, alpha := moves[0], -inf
	for _, m := range moves {
		next := *b
		next.play(m)
		if score := -next.search(1-seat, depth-1, -inf, -alpha); score > alpha {
			best, alpha = m, score
		}
	}
	return best
}

// search scores the position for seat, the side to move, by negamax with
// alpha-beta pruning.
func (b *board) search(seat, depth, alpha, beta int) int {
	moves := b.moves(seat)
	if len(moves) == 0 {
		return -10_000 - depth // losing sooner is worse
	}
	if depth == 0 {
		return b.material(seat)
	}
	for _, m := range moves {
		next := *b
		next.play(m)
		if score := -next.search(1-seat, depth-1, -beta, -alpha); score > alpha {
			alpha = score
			if alpha >= beta {
				break
			}
		}
	}
	return alpha
}

// material counts seat's pieces against the other side's: a king is worth
// more than a man, and a man more the nearer it is to being crowned.
func (b *board) material(seat int) int {
	score := 0
	for i, p := range b {
		if p == Empty {
			continue
		}
		v := 150
		if !isKing(p) {
			row, _ := coords(i)
			if owner(p) == 1 {
				row = 7 - row
			}
			v = 100 + 2*row
		}
		if owner(p) == seat {
			score += v
		} else {
			score -= v
		}
	}
	return score
}
