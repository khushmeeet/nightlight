// Package goban implements Go for two players on a 9, 13 or 19 line
// board, with Japanese-style counting: territory plus prisoners, and 6.5
// points of komi for White.
//
// Black plays first. A stone with no liberties is captured; a move that
// leaves the player's own stones with none is not allowed, nor is one that
// repeats an earlier whole-board position (positional superko, which also
// covers the simple ko). Two passes in a row end play: the board then goes
// to counting, where either player may mark groups dead or alive. Once
// both accept the same marking, the game is scored. Either may instead
// resume play, to settle a disagreement on the board.
//
// Moves are a point such as "D4" (columns A to T without I, rows counted
// from the bottom), "pass", and while counting "mark:D4" (toggle the
// group on D4 between dead and alive), "accept" and "resume".
package goban

import (
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"

	"github.com/khushmeeet/nightlight/server/internal/game"
)

// Points on the board.
const (
	Empty byte = '.'
	Black byte = 'x'
	White byte = 'o'
)

// Phases of a game.
const (
	PhasePlay  = "play"
	PhaseCount = "count"
)

// Komi is White's compensation for moving second, in half points.
const komiHalves = 13

const columns = "ABCDEFGHJKLMNOPQRST"

// Engine is the Go rules engine.
type Engine struct{}

func (Engine) Info() game.Info {
	return game.Info{
		ID:         "go",
		Name:       "Go",
		Kind:       "Board",
		MinPlayers: 2,
		MaxPlayers: 2,
		Options: []game.Option{
			{
				Key:   "size",
				Label: "Board",
				Choices: []game.Choice{
					{Value: "9", Label: "9 × 9"},
					{Value: "13", Label: "13 × 13"},
					{Value: "19", Label: "19 × 19"},
				},
				Default: "13",
			},
			{
				// The first seat is the host's unless they chose another.
				Key:   "side",
				Label: "Side",
				Choices: []game.Choice{
					{Value: "black", Label: "Black"},
					{Value: "white", Label: "White"},
					{Value: "random", Label: "Random"},
				},
				Default: "random",
			},
		},
		Bots: true,
	}
}

// New starts a game. The side option is the first seat's colour.
func (Engine) New(players int, opts game.Options, rng *rand.Rand) (game.Game, error) {
	if players != 2 {
		return nil, errors.New("go: needs exactly two players")
	}
	size, err := strconv.Atoi(opts["size"])
	if err != nil || (size != 9 && size != 13 && size != 19) {
		return nil, fmt.Errorf("go: no board size %q", opts["size"])
	}
	black := 0
	switch opts["side"] {
	case "black":
	case "white":
		black = 1
	case "", "random":
		black = rng.IntN(2)
	default:
		return nil, fmt.Errorf("go: no side %q", opts["side"])
	}
	g := &Game{
		Size: size, BlackSeat: black, Board: strings.Repeat(string(Empty), size*size),
		Turn: Black, Phase: PhasePlay, Dead: []int{},
	}
	g.History = []uint64{hash(g.Board)}
	return g, nil
}

func (Engine) Load(data []byte) (game.Game, error) {
	g := new(Game)
	if err := json.Unmarshal(data, g); err != nil {
		return nil, err
	}
	if g.Size != 9 && g.Size != 13 && g.Size != 19 || len(g.Board) != g.Size*g.Size || g.BlackSeat&^1 != 0 {
		return nil, errors.New("go: bad game")
	}
	if g.Dead == nil {
		g.Dead = []int{}
	}
	return g, nil
}

// Game is a game in progress. Nothing is hidden.
type Game struct {
	Size int `json:"size"`
	// Board holds Size×Size points, row by row from the top: Empty, Black
	// or White.
	Board     string `json:"board"`
	BlackSeat int    `json:"blackSeat"`
	Turn      byte   `json:"turn"` // the colour to play
	// Prisoners counts the stones each colour has captured: [0] for
	// Black's, [1] for White's.
	Prisoners [2]int `json:"prisoners"`
	Passes    int    `json:"passes"` // passes in a row
	Moves     int    `json:"moves"`
	// Last is the last move, such as "D4" or "pass", and LastBy its
	// colour.
	Last   string `json:"last,omitempty"`
	LastBy byte   `json:"lastBy,omitempty"`
	// History holds a hash of every position so far, for superko.
	History []uint64 `json:"history"`
	Phase   string   `json:"phase"`
	// Dead lists the points of stones marked dead while counting.
	Dead []int `json:"dead"`
	// Accepted marks, by seat, who has accepted the marking.
	Accepted [2]bool `json:"accepted"`
	// Marks lists the point named in each mark while counting, so a bot
	// can tell when a player insists on a group.
	Marks []int  `json:"marks,omitempty"`
	Final *Count `json:"final,omitempty"`
}

// Count is a score: territory and prisoners for each colour, and the
// total, in half points so komi can be counted exactly.
type Count struct {
	Territory [2]int `json:"territory"`
	Prisoners [2]int `json:"prisoners"`
	// Halves are the totals in half points, komi included.
	Halves [2]int `json:"halves"`
}

func hash(board string) uint64 {
	h := fnv.New64a()
	h.Write([]byte(board))
	return h.Sum64()
}

func other(c byte) byte {
	if c == Black {
		return White
	}
	return Black
}

// colourIndex is 0 for Black and 1 for White.
func colourIndex(c byte) int {
	if c == Black {
		return 0
	}
	return 1
}

// seatOf is the seat playing colour c.
func (g *Game) seatOf(c byte) int {
	if c == Black {
		return g.BlackSeat
	}
	return 1 - g.BlackSeat
}

// colourOf is the colour seat plays.
func (g *Game) colourOf(seat int) byte {
	if seat == g.BlackSeat {
		return Black
	}
	return White
}

// Name is a point's name, such as "D4".
func (g *Game) Name(p int) string {
	return string(columns[p%g.Size]) + strconv.Itoa(g.Size-p/g.Size)
}

// Point reads a point's name, or returns -1. Only the name Name gives
// is read: "D04" or "D+4" is not D4, so a move is always spelled as the
// legal moves spell it.
func (g *Game) Point(name string) int {
	if len(name) < 2 {
		return -1
	}
	c := strings.IndexByte(columns[:g.Size], name[0])
	r, err := strconv.Atoi(name[1:])
	if c < 0 || err != nil || r < 1 || r > g.Size {
		return -1
	}
	p := (g.Size-r)*g.Size + c
	if g.Name(p) != name {
		return -1
	}
	return p
}

// neighbours appends the points next to p.
func neighbours(size, p int, out []int) []int {
	r, c := p/size, p%size
	if r > 0 {
		out = append(out, p-size)
	}
	if r < size-1 {
		out = append(out, p+size)
	}
	if c > 0 {
		out = append(out, p-1)
	}
	if c < size-1 {
		out = append(out, p+1)
	}
	return out
}

// group returns the stones connected to p and how many liberties they
// have.
func group(b []byte, size, p int) (stones []int, libs int) {
	colour := b[p]
	seen := map[int]bool{p: true}
	libSeen := map[int]bool{}
	stack := []int{p}
	var nb []int
	for len(stack) > 0 {
		q := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		stones = append(stones, q)
		for _, n := range neighbours(size, q, nb[:0]) {
			switch {
			case b[n] == Empty:
				libSeen[n] = true
			case b[n] == colour && !seen[n]:
				seen[n] = true
				stack = append(stack, n)
			}
		}
	}
	return stones, len(libSeen)
}

// play puts a stone of colour c on p and takes any stones left without
// liberties. It returns the new board and the number taken, or ok false
// if the move would be suicide.
func play(board string, size, p int, c byte) (string, int, bool) {
	b := []byte(board)
	b[p] = c
	taken := 0
	for _, n := range neighbours(size, p, nil) {
		if b[n] == other(c) {
			if stones, libs := group(b, size, n); libs == 0 {
				for _, s := range stones {
					b[s] = Empty
				}
				taken += len(stones)
			}
		}
	}
	if _, libs := group(b, size, p); libs == 0 {
		return "", 0, false
	}
	return string(b), taken, true
}

// try plays a stone for the colour to move, returning the new board and
// stones taken if the move is legal.
func (g *Game) try(p int) (string, int, bool) {
	if g.Board[p] != Empty {
		return "", 0, false
	}
	board, taken, ok := play(g.Board, g.Size, p, g.Turn)
	if !ok || slices.Contains(g.History, hash(board)) {
		return "", 0, false
	}
	return board, taken, true
}

func (g *Game) over() bool { return g.Final != nil }

func (g *Game) ToMove() []int {
	switch {
	case g.over():
		return nil
	case g.Phase == PhaseCount:
		var out []int
		for s := range 2 {
			if !g.Accepted[s] {
				out = append(out, s)
			}
		}
		return out
	}
	return []int{g.seatOf(g.Turn)}
}

func (g *Game) Legal(seat int) []string {
	if g.over() || seat < 0 || seat > 1 {
		return nil
	}
	if g.Phase == PhaseCount {
		if g.Accepted[seat] {
			return nil
		}
		out := []string{"accept", "resume"}
		for p := range g.Board {
			if g.Board[p] != Empty {
				out = append(out, "mark:"+g.Name(p))
			}
		}
		return out
	}
	if seat != g.seatOf(g.Turn) {
		return nil
	}
	out := []string{"pass"}
	for p := range g.Board {
		if _, _, ok := g.try(p); ok {
			out = append(out, g.Name(p))
		}
	}
	return out
}

func (g *Game) Apply(seat int, move string, _ *rand.Rand) error {
	if g.over() || seat < 0 || seat > 1 {
		return game.ErrIllegal
	}
	if g.Phase == PhaseCount {
		return g.applyCount(seat, move)
	}
	if seat != g.seatOf(g.Turn) {
		return game.ErrIllegal
	}
	if move == "pass" {
		g.Passes++
		g.Moves++
		g.Last, g.LastBy = "pass", g.Turn
		g.Turn = other(g.Turn)
		if g.Passes >= 2 {
			g.Phase = PhaseCount
			g.Dead = g.estimateDead()
			g.Accepted = [2]bool{}
			g.Marks = nil
		}
		return nil
	}
	p := g.Point(move)
	if p < 0 {
		return game.ErrIllegal
	}
	board, taken, ok := g.try(p)
	if !ok {
		return game.ErrIllegal
	}
	g.Board = board
	g.Prisoners[colourIndex(g.Turn)] += taken
	g.History = append(g.History, hash(board))
	g.Passes = 0
	g.Moves++
	g.Last, g.LastBy = move, g.Turn
	g.Turn = other(g.Turn)
	return nil
}

func (g *Game) applyCount(seat int, move string) error {
	if g.Accepted[seat] {
		return game.ErrIllegal
	}
	switch {
	case move == "accept":
		g.Accepted[seat] = true
		if g.Accepted[0] && g.Accepted[1] {
			c := g.count(g.Dead)
			g.Final = &c
		}
	case move == "resume":
		// Play goes on from where it stopped: the colour to move is the
		// one who passed first.
		g.Phase, g.Passes, g.Dead, g.Accepted, g.Marks = PhasePlay, 0, []int{}, [2]bool{}, nil
	case strings.HasPrefix(move, "mark:"):
		p := g.Point(move[len("mark:"):])
		if p < 0 || g.Board[p] == Empty {
			return game.ErrIllegal
		}
		stones, _ := group([]byte(g.Board), g.Size, p)
		if slices.Contains(g.Dead, p) {
			g.Dead = slices.DeleteFunc(g.Dead, func(q int) bool { return slices.Contains(stones, q) })
		} else {
			g.Dead = append(g.Dead, stones...)
			slices.Sort(g.Dead)
		}
		g.Marks = append(g.Marks, p)
		g.Accepted = [2]bool{}
	default:
		return game.ErrIllegal
	}
	return nil
}

// count scores the board with the given stones dead: each colour's
// territory is the empty points (and dead stones) surrounded by its
// stones alone, plus the stones it captured and the dead stones it
// surrounds.
func (g *Game) count(dead []int) Count {
	b := []byte(g.Board)
	var c Count
	c.Prisoners = g.Prisoners
	for _, p := range dead {
		c.Prisoners[1-colourIndex(b[p])]++
		b[p] = Empty
	}
	for _, r := range regions(b, g.Size) {
		if r.owner != 0 {
			c.Territory[colourIndex(r.owner)] += len(r.points)
		}
	}
	for i := range 2 {
		c.Halves[i] = 2 * (c.Territory[i] + c.Prisoners[i])
	}
	c.Halves[1] += komiHalves
	return c
}

type region struct {
	points []int
	// owner is the colour of every stone around the region, or 0 if both
	// colours (or none) border it.
	owner byte
}

// regions splits the empty points into connected regions.
func regions(b []byte, size int) []region {
	seen := make([]bool, len(b))
	var out []region
	var nb []int
	for start := range b {
		if b[start] != Empty || seen[start] {
			continue
		}
		r := region{}
		var border [2]bool
		seen[start] = true
		stack := []int{start}
		for len(stack) > 0 {
			q := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			r.points = append(r.points, q)
			for _, n := range neighbours(size, q, nb[:0]) {
				switch {
				case b[n] == Empty && !seen[n]:
					seen[n] = true
					stack = append(stack, n)
				case b[n] != Empty:
					border[colourIndex(b[n])] = true
				}
			}
		}
		switch {
		case border[0] && !border[1]:
			r.owner = Black
		case border[1] && !border[0]:
			r.owner = White
		}
		out = append(out, r)
	}
	return out
}

// estimateDead guesses which stones are dead: groups with fewer than two
// eyes, shut in by the other colour in a space too small to live in or by
// a wall of stones much bigger than they are. An eye of seven points or
// more counts as two.
func (g *Game) estimateDead() []int {
	b := []byte(g.Board)
	dead := []int{}
	done := make([]bool, len(b))
	var nb []int
	for p := range b {
		if b[p] == Empty || done[p] {
			continue
		}
		c := b[p]
		// The area the group can reach without crossing the other colour.
		area := map[int]bool{p: true}
		wall := map[int]bool{}
		stack := []int{p}
		empties, stones, eyes := 0, 0, 0
		for len(stack) > 0 {
			q := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if b[q] == Empty {
				empties++
			} else {
				stones++
				done[q] = true
			}
			for _, n := range neighbours(g.Size, q, nb[:0]) {
				switch {
				case b[n] == other(c):
					wall[n] = true
				case !area[n]:
					area[n] = true
					stack = append(stack, n)
				}
			}
		}
		for _, r := range regions(b, g.Size) {
			if r.owner == c && area[r.points[0]] {
				eyes++
				if len(r.points) >= 7 {
					eyes++
				}
			}
		}
		if eyes < 2 && (empties <= 6 || len(wall) >= 2*stones) {
			for q := range area {
				if b[q] == c {
					dead = append(dead, q)
				}
			}
		}
	}
	slices.Sort(dead)
	return dead
}

// View is the whole game, since nothing is hidden.
type View struct {
	Size      int    `json:"size"`
	Board     string `json:"board"`
	BlackSeat int    `json:"blackSeat"`
	// Turn is the colour to play: "black" or "white".
	Turn      string  `json:"turn"`
	Prisoners [2]int  `json:"prisoners"`
	Komi      float64 `json:"komi"`
	Moves     int     `json:"moves"`
	Last      string  `json:"last,omitempty"`
	LastBy    string  `json:"lastBy,omitempty"`
	Phase     string  `json:"phase"`
	// Dead names the stones marked dead while counting.
	Dead     []string `json:"dead"`
	Accepted [2]bool  `json:"accepted"`
	// Count is the score as marked, while counting and at the end.
	Count *Count `json:"count,omitempty"`
}

func colourName(c byte) string {
	switch c {
	case Black:
		return "black"
	case White:
		return "white"
	}
	return ""
}

func (g *Game) View(int) any {
	v := View{
		Size: g.Size, Board: g.Board, BlackSeat: g.BlackSeat, Turn: colourName(g.Turn), Prisoners: g.Prisoners,
		Komi: float64(komiHalves) / 2, Moves: g.Moves, Last: g.Last, LastBy: colourName(g.LastBy),
		Phase: g.Phase, Dead: []string{}, Accepted: g.Accepted,
	}
	for _, p := range g.Dead {
		v.Dead = append(v.Dead, g.Name(p))
	}
	switch {
	case g.Final != nil:
		v.Count = g.Final
	case g.Phase == PhaseCount:
		c := g.count(g.Dead)
		v.Count = &c
	}
	return v
}

// Result names the colour with more points. Komi has a half point, so
// there is no tie.
func (g *Game) Result() *game.Result {
	if g.Final == nil {
		return nil
	}
	winner := Black
	if g.Final.Halves[1] > g.Final.Halves[0] {
		winner = White
	}
	return &game.Result{Winners: []int{g.seatOf(winner)}, Reason: "finished"}
}
