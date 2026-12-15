// Package solitaire implements Klondike for one player. Twenty-eight
// cards are dealt to seven columns, the top of each face up; the rest
// form the stock, turned one or three at a time onto the waste. Columns
// build down in alternating colours, an empty column takes only a king,
// and the four foundations build up by suit from the ace. The game is won
// when all 52 cards reach the foundations; the player may give up at any
// time. The stock may be gone through as often as the player likes.
//
// Moves are:
//
//	draw        turn cards from the stock, or turn the waste back over
//	w-f         the top of the waste to its foundation
//	w-t3        the top of the waste to column 3 (columns count from 0)
//	t2-f        the top of column 2 to its foundation
//	t2.1-t5     the face-up cards of column 2 from the second one down
//	            onto column 5
//	fH-t4       the top of the hearts foundation back to column 4
//	undo        take back the last move
//	end         give up
package solitaire

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"

	"github.com/khushmeeet/nightlight/server/internal/game"
	"github.com/khushmeeet/nightlight/server/internal/game/cards"
)

const columns = 7

// Points, as most Klondike programs count them.
const (
	toFoundation   = 10
	wasteToColumn  = 5
	turnOver       = 5
	fromFoundation = -15
)

// recyclePenalty is what turning the waste back over costs: little when
// turning three, a lot when turning one.
func recyclePenalty(draw int) int {
	if draw == 1 {
		return -100
	}
	return -20
}

// Engine is the Klondike rules engine.
type Engine struct{}

func (Engine) Info() game.Info {
	return game.Info{
		ID:         "solitaire",
		Name:       "Solitaire",
		Kind:       "Cards",
		MinPlayers: 1,
		MaxPlayers: 1,
		Options: []game.Option{{
			Key:     "draw",
			Label:   "Draw",
			Choices: []game.Choice{{Value: "1", Label: "One card"}, {Value: "3", Label: "Three cards"}},
			Default: "3",
		}},
		Bots: true,
	}
}

func (Engine) New(players int, opts game.Options, rng *rand.Rand) (game.Game, error) {
	if players != 1 {
		return nil, errors.New("solitaire: one player only")
	}
	draw, err := strconv.Atoi(opts["draw"])
	if err != nil || (draw != 1 && draw != 3) {
		return nil, errors.New("solitaire: draw one or three")
	}
	g := &Game{Draw: draw}
	g.Start = deal(cards.Shuffled(rng))
	g.State = g.Start.clone()
	return g, nil
}

func (Engine) Load(data []byte) (game.Game, error) {
	g := new(Game)
	if err := json.Unmarshal(data, g); err != nil {
		return nil, err
	}
	if g.Draw != 1 && g.Draw != 3 {
		return nil, errors.New("solitaire: bad game")
	}
	return g, nil
}

// Column is one of the seven columns: face-down cards with face-up cards
// on top of them, both bottom first.
type Column struct {
	Hidden []cards.Card `json:"hidden"`
	Shown  []cards.Card `json:"shown"`
}

// State is where the cards are. Piles list their cards bottom first, so
// the last card is the one on top.
type State struct {
	Stock       []cards.Card    `json:"stock"`
	Waste       []cards.Card    `json:"waste"`
	Foundations [4][]cards.Card `json:"foundations"` // by suit, in cards.Suits order
	Columns     [columns]Column `json:"columns"`
	Moves       int             `json:"moves"`
	Score       int             `json:"score"`
	// Passes counts the times the waste has been turned back over.
	Passes int `json:"passes"`
	// Progress says whether any card has moved off the waste or a column
	// since the waste was last turned over; the bot gives up when a pass
	// through the stock changed nothing.
	Progress bool `json:"progress"`
}

func (s State) clone() State {
	c := s
	c.Stock, c.Waste = slices.Clone(s.Stock), slices.Clone(s.Waste)
	for i := range c.Foundations {
		c.Foundations[i] = slices.Clone(s.Foundations[i])
	}
	for i := range c.Columns {
		c.Columns[i] = Column{Hidden: slices.Clone(s.Columns[i].Hidden), Shown: slices.Clone(s.Columns[i].Shown)}
	}
	return c
}

// deal lays out a shuffled deck: column i gets i+1 cards, the last face
// up, and the rest is the stock.
func deal(deck []cards.Card) State {
	var s State
	k := 0
	for i := range columns {
		s.Columns[i].Hidden = slices.Clone(deck[k : k+i])
		s.Columns[i].Shown = []cards.Card{deck[k+i]}
		k += i + 1
	}
	s.Stock = slices.Clone(deck[k:])
	return s
}

// Game is a game in progress. The deal and the moves since are kept, so
// a move can be taken back by playing the others again.
type Game struct {
	Draw  int      `json:"draw"`
	Start State    `json:"start"`
	Log   []string `json:"log"`
	State State    `json:"state"`
	Ended bool     `json:"ended"` // the player gave up
}

func (g *Game) won() bool {
	for _, f := range g.State.Foundations {
		if len(f) != 13 {
			return false
		}
	}
	return true
}

func (g *Game) over() bool { return g.Ended || g.won() }

func (g *Game) ToMove() []int {
	if g.over() {
		return nil
	}
	return []int{0}
}

// fits reports whether c may go on its foundation.
func (s *State) fits(c cards.Card) bool {
	f := s.Foundations[c.Suit]
	if len(f) == 0 {
		return c.Rank == cards.Ace
	}
	return value(c) == value(f[len(f)-1])+1
}

func red(c cards.Card) bool { return c.Suit == cards.Diamonds || c.Suit == cards.Hearts }

// value is a card's rank with the ace low, as Klondike counts it.
func value(c cards.Card) int {
	if c.Rank == cards.Ace {
		return 1
	}
	return int(c.Rank)
}

// takes reports whether column i may take c as the bottom of a run.
func (s *State) takes(i int, c cards.Card) bool {
	col := s.Columns[i]
	if len(col.Shown) == 0 {
		return len(col.Hidden) == 0 && c.Rank == cards.King
	}
	top := col.Shown[len(col.Shown)-1]
	return red(top) != red(c) && value(top) == value(c)+1
}

// runFrom reports whether the face-up cards of column i from k down form
// a run that may move together. Face-up cards always do, since they were
// built that way, but a run is checked anyway.
func (s *State) runFrom(i, k int) bool {
	shown := s.Columns[i].Shown
	for j := k + 1; j < len(shown); j++ {
		if red(shown[j]) == red(shown[j-1]) || value(shown[j])+1 != value(shown[j-1]) {
			return false
		}
	}
	return true
}

func (g *Game) Legal(seat int) []string {
	if seat != 0 || g.over() {
		return nil
	}
	return append(g.State.moves(), g.extra()...)
}

// extra lists the moves that aren't card moves: undo and giving up.
func (g *Game) extra() []string {
	if len(g.Log) > 0 {
		return []string{"undo", "end"}
	}
	return []string{"end"}
}

// moves lists the card moves the layout allows.
func (s *State) moves() []string {
	var out []string
	if len(s.Stock) > 0 || len(s.Waste) > 0 {
		out = append(out, "draw")
	}
	if n := len(s.Waste); n > 0 {
		c := s.Waste[n-1]
		if s.fits(c) {
			out = append(out, "w-f")
		}
		for i := range columns {
			if s.takes(i, c) {
				out = append(out, fmt.Sprintf("w-t%d", i))
			}
		}
	}
	for i, col := range s.Columns {
		if n := len(col.Shown); n > 0 && s.fits(col.Shown[n-1]) {
			out = append(out, fmt.Sprintf("t%d-f", i))
		}
		for k, c := range col.Shown {
			if !s.runFrom(i, k) {
				continue
			}
			for j := range columns {
				// A king that is already the bottom of an emptied column
				// has nowhere better to go.
				if j != i && s.takes(j, c) && !(k == 0 && len(col.Hidden) == 0 && c.Rank == cards.King) {
					out = append(out, fmt.Sprintf("t%d.%d-t%d", i, k, j))
				}
			}
		}
	}
	for _, suit := range cards.Suits {
		f := s.Foundations[suit]
		if len(f) == 0 {
			continue
		}
		for j := range columns {
			if s.takes(j, f[len(f)-1]) {
				out = append(out, fmt.Sprintf("f%s-t%d", suit, j))
			}
		}
	}
	return out
}

func (g *Game) Apply(seat int, move string, _ *rand.Rand) error {
	if !slices.Contains(g.Legal(seat), move) {
		return game.ErrIllegal
	}
	switch move {
	case "end":
		g.Ended = true
	case "undo":
		g.Log = g.Log[:len(g.Log)-1]
		g.State = g.Start.clone()
		for _, m := range g.Log {
			g.State.apply(m, g.Draw)
		}
	default:
		g.State.apply(move, g.Draw)
		g.Log = append(g.Log, move)
	}
	return nil
}

// apply plays a card move already known to be legal.
func (s *State) apply(move string, draw int) {
	s.Moves++
	if move == "draw" {
		if len(s.Stock) == 0 {
			// Turn the waste back over to make the stock.
			s.Stock = s.Waste
			slices.Reverse(s.Stock)
			s.Waste = nil
			s.Passes++
			s.Progress = false
			s.Score = max(0, s.Score+recyclePenalty(draw))
			return
		}
		for range min(draw, len(s.Stock)) {
			n := len(s.Stock)
			s.Waste = append(s.Waste, s.Stock[n-1])
			s.Stock = s.Stock[:n-1]
		}
		return
	}

	from, to, _ := strings.Cut(move, "-")
	var moving []cards.Card
	switch {
	case from == "w":
		n := len(s.Waste)
		moving, s.Waste = []cards.Card{s.Waste[n-1]}, s.Waste[:n-1]
		s.Progress = true
		if to != "f" {
			s.Score += wasteToColumn
		}
	case from[0] == 'f':
		suit, _ := cards.ParseSuit(from[1:])
		f := s.Foundations[suit]
		moving, s.Foundations[suit] = []cards.Card{f[len(f)-1]}, f[:len(f)-1]
		s.Score = max(0, s.Score+fromFoundation)
	default:
		col, start := parseColumn(from)
		c := &s.Columns[col]
		if start < 0 {
			start = len(c.Shown) - 1
		}
		moving = slices.Clone(c.Shown[start:])
		c.Shown = c.Shown[:start]
		s.Progress = true
		if len(c.Shown) == 0 && len(c.Hidden) > 0 {
			n := len(c.Hidden)
			c.Shown, c.Hidden = []cards.Card{c.Hidden[n-1]}, c.Hidden[:n-1]
			s.Score += turnOver
		}
	}
	if to == "f" {
		c := moving[0]
		s.Foundations[c.Suit] = append(s.Foundations[c.Suit], c)
		s.Score += toFoundation
		return
	}
	col, _ := parseColumn(to)
	s.Columns[col].Shown = append(s.Columns[col].Shown, moving...)
}

// parseColumn reads "t2" or "t2.1": the column, and the index of the
// first face-up card to move, or -1 for just the top one.
func parseColumn(s string) (col, start int) {
	num, from, ok := strings.Cut(s[1:], ".")
	col, _ = strconv.Atoi(num)
	start = -1
	if ok {
		start, _ = strconv.Atoi(from)
	}
	return col, start
}

// View is the layout as the player sees it: face-down cards are counted,
// not shown.
type View struct {
	Draw        int             `json:"draw"`
	Stock       int             `json:"stock"`
	Waste       []cards.Card    `json:"waste"` // the top three at most, top last
	WasteCount  int             `json:"wasteCount"`
	Foundations [4][]cards.Card `json:"foundations"`
	Columns     []ColumnView    `json:"columns"`
	Moves       int             `json:"moves"`
	Score       int             `json:"score"`
	Passes      int             `json:"passes"`
	Won         bool            `json:"won"`
}

// ColumnView is a column with its face-down cards counted.
type ColumnView struct {
	Hidden int          `json:"hidden"`
	Shown  []cards.Card `json:"shown"`
}

func (g *Game) View(int) any {
	s := &g.State
	v := View{
		Draw:       g.Draw,
		Stock:      len(s.Stock),
		Waste:      slices.Clone(s.Waste[max(0, len(s.Waste)-3):]),
		WasteCount: len(s.Waste),
		Moves:      s.Moves,
		Score:      s.Score,
		Passes:     s.Passes,
		Won:        g.won(),
		Columns:    make([]ColumnView, columns),
	}
	for i, f := range s.Foundations {
		v.Foundations[i] = f
		if f == nil {
			v.Foundations[i] = []cards.Card{}
		}
	}
	for i, c := range s.Columns {
		v.Columns[i] = ColumnView{Hidden: len(c.Hidden), Shown: c.Shown}
		if c.Shown == nil {
			v.Columns[i].Shown = []cards.Card{}
		}
	}
	if v.Waste == nil {
		v.Waste = []cards.Card{}
	}
	return v
}

// Result is a win when every card is home. Giving up scores what the
// layout earned, with nobody winning.
func (g *Game) Result() *game.Result {
	if !g.over() {
		return nil
	}
	res := &game.Result{Winners: []int{}, Scores: []int{g.State.Score}, Reason: "finished"}
	if g.won() {
		res.Winners = []int{0}
	}
	return res
}

// The bot ---------------------------------------------------------------------

// BotMove plays a careful, simple game: cards home first, then moves
// that turn a face-down card over, then the waste onto the columns, then
// the stock. It gives up after a pass through the stock that changed
// nothing, so it never goes round for ever.
func (Engine) BotMove(gg game.Game, _ int, _ *rand.Rand) string {
	g := gg.(*Game)
	s := &g.State
	moves := s.moves()
	pick := func(keep func(string) bool) string {
		for _, m := range moves {
			if keep(m) {
				return m
			}
		}
		return ""
	}
	if m := pick(func(m string) bool { return strings.HasSuffix(m, "-f") }); m != "" {
		return m
	}
	// A whole face-up pile moving off face-down cards turns one over.
	if m := pick(func(m string) bool {
		if m[0] != 't' || !strings.Contains(m, ".0-") {
			return false
		}
		col, _ := parseColumn(m[:strings.IndexByte(m, '-')])
		return len(s.Columns[col].Hidden) > 0
	}); m != "" {
		return m
	}
	if m := pick(func(m string) bool { return strings.HasPrefix(m, "w-t") }); m != "" {
		return m
	}
	if slices.Contains(moves, "draw") {
		recycle := len(s.Stock) == 0
		if !recycle || (s.Progress && s.Passes < 100) {
			return "draw"
		}
	}
	return "end"
}
