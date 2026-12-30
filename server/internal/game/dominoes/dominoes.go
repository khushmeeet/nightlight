// Package dominoes implements Dominoes with a double-six set for two to
// four players, in the draw and block variants. Players take turns
// adding a tile to either end of the line, matching the number there. In
// the draw game a player who can't play draws from the boneyard until
// they can; in the block game, or once the boneyard is empty, they pass.
// A hand ends when someone plays their last tile, and they score the
// pips left in everyone else's hands, or when nobody can play, and the
// player with the fewest pips scores the others'. The first to the
// target score wins.
//
// The first hand is led by whoever holds the highest double, which they
// must play; later hands are led by the last hand's winner. Tiles are
// written low number first, such as "3-5". Moves are a tile to lead,
// "3-5:L" or "3-5:R" to play at the left or right end, "draw", or "pass".
package dominoes

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"

	"github.com/khushmeeet/nightlight/server/internal/game"
)

// Variants.
const (
	Draw  = "draw"
	Block = "block"
)

// Tile is a domino. A tile in a hand has A ≤ B; in the line, A faces left
// and B right.
type Tile struct{ A, B int }

func (t Tile) String() string { return fmt.Sprintf("%d-%d", t.A, t.B) }

func (t Tile) MarshalText() ([]byte, error) { return []byte(t.String()), nil }

func (t *Tile) UnmarshalText(b []byte) error {
	v, ok := parseTile(string(b))
	if !ok {
		return fmt.Errorf("dominoes: bad tile %q", b)
	}
	*t = v
	return nil
}

func parseTile(s string) (Tile, bool) {
	a, b, ok := strings.Cut(s, "-")
	x, err1 := strconv.Atoi(a)
	y, err2 := strconv.Atoi(b)
	if !ok || err1 != nil || err2 != nil || x < 0 || y < 0 || x > 6 || y > 6 {
		return Tile{}, false
	}
	return Tile{x, y}, true
}

func (t Tile) pips() int      { return t.A + t.B }
func (t Tile) double() bool   { return t.A == t.B }
func (t Tile) flip() Tile     { return Tile{t.B, t.A} }
func (t Tile) has(n int) bool { return t.A == n || t.B == n }

func compareTiles(a, b Tile) int { return cmp.Or(cmp.Compare(a.A, b.A), cmp.Compare(a.B, b.B)) }

// set returns the 28 tiles of a double-six set.
func set() []Tile {
	var out []Tile
	for a := 0; a <= 6; a++ {
		for b := a; b <= 6; b++ {
			out = append(out, Tile{a, b})
		}
	}
	return out
}

// Engine is the Dominoes rules engine.
type Engine struct{}

func (Engine) Info() game.Info {
	return game.Info{
		ID:         "dominoes",
		Name:       "Dominoes",
		Kind:       "Tiles",
		MinPlayers: 2,
		MaxPlayers: 4,
		Options: []game.Option{
			{
				Key:     "variant",
				Label:   "Game",
				Choices: []game.Choice{{Value: Draw, Label: "Draw"}, {Value: Block, Label: "Block"}},
				Default: Draw,
			},
			{
				Key:     "points",
				Label:   "Play to",
				Choices: []game.Choice{{Value: "50", Label: "50 points"}, {Value: "100", Label: "100 points"}, {Value: "150", Label: "150 points"}},
				Default: "100",
			},
		},
		Bots: true,
	}
}

func (Engine) New(players int, opts game.Options, rng *rand.Rand) (game.Game, error) {
	if players < 2 || players > 4 {
		return nil, errors.New("dominoes: needs two to four players")
	}
	target, err := strconv.Atoi(opts["points"])
	if err != nil || target <= 0 {
		return nil, errors.New("dominoes: bad target score")
	}
	v := opts["variant"]
	if v != Draw && v != Block {
		return nil, errors.New("dominoes: draw or block")
	}
	g := &Game{Variant: v, Target: target, Hands: make([][]Tile, players), Scores: make([]int, players), Leader: -1}
	g.deal(rng)
	return g, nil
}

func (Engine) Load(data []byte) (game.Game, error) {
	g := new(Game)
	if err := json.Unmarshal(data, g); err != nil {
		return nil, err
	}
	if len(g.Hands) < 2 || len(g.Scores) != len(g.Hands) || g.Target <= 0 {
		return nil, errors.New("dominoes: bad game")
	}
	return g, nil
}

// HandResult is how a hand ended, with everyone's tiles shown.
type HandResult struct {
	Winner  int      `json:"winner"` // -1 when a blocked hand ties
	Points  int      `json:"points"`
	Blocked bool     `json:"blocked"`
	Hands   [][]Tile `json:"hands"`
}

// Game is a game in progress; players see only a View.
type Game struct {
	Variant  string   `json:"variant"`
	Target   int      `json:"target"`
	Hands    [][]Tile `json:"hands"`
	Boneyard []Tile   `json:"boneyard"`
	Line     []Tile   `json:"line"`
	Turn     int      `json:"turn"`
	// Leader is the seat that led this hand, or -1 before the first.
	Leader int `json:"leader"`
	// Lead is the tile the leader must play, for the first hand.
	Lead   *Tile `json:"lead,omitempty"`
	Passes int   `json:"passes"` // passes in a row
	Scores []int `json:"scores"`
	Round  int   `json:"round"`
	// Last is the hand before this one.
	Last *HandResult `json:"last,omitempty"`
	Over bool        `json:"over"`
	// Gone marks players who left. They are dealt no tiles and skipped.
	Gone []bool `json:"gone,omitempty"`
}

func (g *Game) players() int { return len(g.Hands) }

func (g *Game) gone(seat int) bool { return seat < len(g.Gone) && g.Gone[seat] }

// playing counts the players who haven't left.
func (g *Game) playing() int {
	n := 0
	for i := range g.Hands {
		if !g.gone(i) {
			n++
		}
	}
	return n
}

// after is the first player after seat, going round, who hasn't left.
func (g *Game) after(seat int) int {
	for {
		seat = (seat + 1) % g.players()
		if !g.gone(seat) {
			return seat
		}
	}
}

// Drop takes seat out: its tiles go to the boneyard in the draw game,
// or out of play in the block game, and its turns are skipped. The last
// player left wins.
func (g *Game) Drop(seat int, _ *rand.Rand) *game.Result {
	if g.Over || g.gone(seat) {
		return g.Result()
	}
	if g.Gone == nil {
		g.Gone = make([]bool, g.players())
	}
	g.Gone[seat] = true
	if g.Variant == Draw {
		g.Boneyard = append(g.Hands[seat], g.Boneyard...)
	}
	g.Hands[seat] = []Tile{}
	g.Passes = 0
	if g.playing() == 1 {
		g.Over = true
		return g.Result()
	}
	if g.Leader == seat {
		g.Leader = g.after(seat)
		if len(g.Line) == 0 {
			// The lead tile went with them: the next player leads anything.
			g.Lead = nil
		}
	}
	if g.Turn == seat {
		g.Turn = g.after(seat)
	}
	return nil
}

// deal shuffles and deals a new hand and picks who leads.
func (g *Game) deal(rng *rand.Rand) {
	tiles := set()
	rng.Shuffle(len(tiles), func(i, j int) { tiles[i], tiles[j] = tiles[j], tiles[i] })
	each := 7
	if g.Variant == Draw && g.playing() > 2 {
		each = 5
	}
	dealt := 0
	for i := range g.Hands {
		if g.gone(i) {
			g.Hands[i] = []Tile{}
			continue
		}
		g.Hands[i] = slices.Clone(tiles[dealt : dealt+each])
		slices.SortFunc(g.Hands[i], compareTiles)
		dealt += each
	}
	g.Boneyard = slices.Clone(tiles[dealt:])
	if g.Variant == Block {
		g.Boneyard = nil // the tiles left over sit out the hand
	}
	g.Line, g.Passes, g.Lead = nil, 0, nil
	g.Round++

	if g.Leader < 0 {
		// The highest double leads, or the heaviest tile if nobody holds a
		// double.
		best, seat := Tile{}, -1
		better := func(t, than Tile) bool {
			if t.double() != than.double() {
				return t.double()
			}
			return t.pips() > than.pips() || (t.pips() == than.pips() && t.B > than.B)
		}
		for i, h := range g.Hands {
			for _, t := range h {
				if seat < 0 || better(t, best) {
					best, seat = t, i
				}
			}
		}
		g.Leader, g.Lead = seat, &best
	}
	g.Turn = g.Leader
}

func (g *Game) ends() (left, right int) { return g.Line[0].A, g.Line[len(g.Line)-1].B }

// plays lists the moves seat's tiles allow, without draw or pass.
func (g *Game) plays(seat int) []string {
	var out []string
	if len(g.Line) == 0 {
		for _, t := range g.Hands[seat] {
			if g.Lead == nil || *g.Lead == t {
				out = append(out, t.String())
			}
		}
		return out
	}
	left, right := g.ends()
	for _, t := range g.Hands[seat] {
		if t.has(left) {
			out = append(out, t.String()+":L")
		}
		if t.has(right) {
			out = append(out, t.String()+":R")
		}
	}
	return out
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
	if p := g.plays(seat); len(p) > 0 {
		return p
	}
	if len(g.Boneyard) > 0 {
		return []string{"draw"}
	}
	return []string{"pass"}
}

func (g *Game) Apply(seat int, move string, rng *rand.Rand) error {
	if !slices.Contains(g.Legal(seat), move) {
		return game.ErrIllegal
	}
	switch move {
	case "draw":
		n := len(g.Boneyard)
		g.Hands[seat] = append(g.Hands[seat], g.Boneyard[n-1])
		g.Boneyard = g.Boneyard[:n-1]
		slices.SortFunc(g.Hands[seat], compareTiles)
		return nil
	case "pass":
		g.Passes++
		if g.Passes == g.playing() {
			g.endHand(-1, rng)
			return nil
		}
		g.Turn = g.after(seat)
		return nil
	}

	name, end, _ := strings.Cut(move, ":")
	t, _ := parseTile(name)
	i := slices.Index(g.Hands[seat], t)
	g.Hands[seat] = slices.Delete(g.Hands[seat], i, i+1)
	g.Passes, g.Lead = 0, nil
	switch {
	case len(g.Line) == 0:
		g.Line = []Tile{t}
	case end == "L":
		if left, _ := g.ends(); t.B != left {
			t = t.flip()
		}
		g.Line = slices.Insert(g.Line, 0, t)
	default:
		if _, right := g.ends(); t.A != right {
			t = t.flip()
		}
		g.Line = append(g.Line, t)
	}
	if len(g.Hands[seat]) == 0 {
		g.endHand(seat, rng)
		return nil
	}
	g.Turn = g.after(seat)
	return nil
}

// high is the best score of the players still in.
func (g *Game) high() int {
	high := -1
	for i, s := range g.Scores {
		if !g.gone(i) {
			high = max(high, s)
		}
	}
	return high
}

func pipsIn(h []Tile) int {
	n := 0
	for _, t := range h {
		n += t.pips()
	}
	return n
}

// endHand scores a hand that winner went out of, or that is blocked
// when winner is -1, then ends the game or deals again.
func (g *Game) endHand(winner int, rng *rand.Rand) {
	blocked := winner < 0
	if blocked {
		low := -1
		for i, h := range g.Hands {
			if !g.gone(i) && (low < 0 || pipsIn(h) < low) {
				low = pipsIn(h)
			}
		}
		for i, h := range g.Hands {
			if !g.gone(i) && pipsIn(h) == low {
				if winner >= 0 {
					winner = -1 // a tie: nobody scores
					break
				}
				winner = i
			}
		}
	}
	res := &HandResult{Winner: winner, Blocked: blocked, Hands: make([][]Tile, g.players())}
	for i, h := range g.Hands {
		res.Hands[i] = slices.Clone(h)
		if winner >= 0 && i != winner {
			res.Points += pipsIn(h)
		}
	}
	g.Last = res
	if winner >= 0 {
		g.Scores[winner] += res.Points
		g.Leader = winner
	} else {
		g.Leader = g.after(g.Leader)
	}
	if g.high() >= g.Target {
		g.Over = true
		return
	}
	g.deal(rng)
}

// View is what one player sees: their own tiles, and how many the
// others hold.
type View struct {
	Variant  string      `json:"variant"`
	Hand     []Tile      `json:"hand"`
	Counts   []int       `json:"counts"`
	Line     []Tile      `json:"line"`
	Boneyard int         `json:"boneyard"`
	Turn     int         `json:"turn"`
	Leader   int         `json:"leader"`
	Lead     *Tile       `json:"lead,omitempty"`
	Scores   []int       `json:"scores"`
	Target   int         `json:"target"`
	Round    int         `json:"round"`
	Last     *HandResult `json:"last,omitempty"`
}

func (g *Game) View(seat int) any {
	v := View{
		Variant: g.Variant, Hand: g.Hands[seat], Line: g.Line, Boneyard: len(g.Boneyard),
		Turn: g.Turn, Leader: g.Leader, Scores: g.Scores, Target: g.Target, Round: g.Round, Last: g.Last,
		Counts: make([]int, g.players()),
	}
	if g.Lead != nil && seat == g.Leader {
		v.Lead = g.Lead
	}
	for i, h := range g.Hands {
		v.Counts[i] = len(h)
	}
	if v.Line == nil {
		v.Line = []Tile{}
	}
	if v.Hand == nil {
		v.Hand = []Tile{}
	}
	return v
}

func (g *Game) Result() *game.Result {
	if !g.Over {
		return nil
	}
	high := g.high()
	res := &game.Result{Winners: []int{}, Scores: slices.Clone(g.Scores), Reason: "finished"}
	for i, s := range g.Scores {
		if !g.gone(i) && s == high {
			res.Winners = append(res.Winners, i)
		}
	}
	return res
}

// The bot ---------------------------------------------------------------------

// BotMove plays its heaviest tile, doubles first since they are hardest
// to place, choosing the end that leaves a number it still holds.
func (Engine) BotMove(gg game.Game, seat int, _ *rand.Rand) string {
	g := gg.(*Game)
	legal := g.Legal(seat)
	if len(legal) == 1 {
		return legal[0]
	}
	hand := g.Hands[seat]
	holds := func(n int, except Tile) int {
		c := 0
		for _, t := range hand {
			if t != except && t.has(n) {
				c++
			}
		}
		return c
	}
	value := func(m string) int {
		name, end, _ := strings.Cut(m, ":")
		t, _ := parseTile(name)
		v := 10 * t.pips()
		if t.double() {
			v += 50
		}
		if len(g.Line) > 0 {
			left, right := g.ends()
			open := t.A // the number left showing
			if end == "L" && t.A == left || end == "R" && t.A == right {
				open = t.B
			}
			v += 3 * holds(open, t)
		}
		return v
	}
	return slices.MaxFunc(legal, func(a, b string) int { return cmp.Compare(value(a), value(b)) })
}
