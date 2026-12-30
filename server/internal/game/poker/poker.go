// Package poker implements Texas Hold'em for two to eight players with
// play chips. Everyone starts with the same stack and the blinds double
// at a set number of hands, until one player holds every chip.
//
// Each hand, two hole cards go to each player and up to five shared
// cards are turned over in three rounds (the flop, the turn and the
// river), with a round of betting before each and after the last. The
// best five cards from a player's own two and the board win the pot;
// players who are all in can only win as much from each other player as
// they put in themselves, so the chips beyond that form side pots.
//
// Moves are "fold", "check", "call" and "raise:300", which raises the
// player's bet this round to 300 in all (a bet, when nobody has bet
// yet). The raises on offer are the smallest allowed, half the pot, the
// pot, and all in.
package poker

import (
	"cmp"
	"encoding/json"
	"errors"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"

	"github.com/khushmeeet/nightlight/server/internal/game"
	"github.com/khushmeeet/nightlight/server/internal/game/cards"
)

// Betting rounds.
const (
	Preflop = "preflop"
	Flop    = "flop"
	Turn    = "turn"
	River   = "river"
)

// Engine is the Texas Hold'em rules engine.
type Engine struct{}

func (Engine) Info() game.Info {
	return game.Info{
		ID:         "poker",
		Name:       "Poker",
		Kind:       "Cards",
		MinPlayers: 2,
		MaxPlayers: 8,
		Options: []game.Option{
			{
				Key:     "chips",
				Label:   "Starting chips",
				Choices: []game.Choice{{Value: "500", Label: "500"}, {Value: "1000", Label: "1,000"}, {Value: "2000", Label: "2,000"}},
				Default: "1000",
			},
			{
				Key:     "blinds",
				Label:   "Blinds double",
				Choices: []game.Choice{{Value: "5", Label: "Every 5 hands"}, {Value: "10", Label: "Every 10 hands"}, {Value: "20", Label: "Every 20 hands"}},
				Default: "10",
			},
		},
		Bots: true,
	}
}

func (Engine) New(players int, opts game.Options, rng *rand.Rand) (game.Game, error) {
	if players < 2 || players > 8 {
		return nil, errors.New("poker: needs two to eight players")
	}
	chips, err1 := strconv.Atoi(opts["chips"])
	every, err2 := strconv.Atoi(opts["blinds"])
	if err1 != nil || err2 != nil || chips < 100 || every < 1 {
		return nil, errors.New("poker: bad options")
	}
	g := &Game{
		Chips: chips, Every: every, Dealer: players - 1,
		Stacks: make([]int, players), Out: make([]bool, players),
	}
	for i := range g.Stacks {
		g.Stacks[i] = chips
	}
	g.startHand(rng)
	return g, nil
}

func (Engine) Load(data []byte) (game.Game, error) {
	g := new(Game)
	if err := json.Unmarshal(data, g); err != nil {
		return nil, err
	}
	n := len(g.Stacks)
	if n < 2 || len(g.Out) != n || len(g.Hole) != n || len(g.Bets) != n || g.Every < 1 {
		return nil, errors.New("poker: bad game")
	}
	return g, nil
}

// Pot is one pot as it was won.
type Pot struct {
	Amount  int   `json:"amount"`
	Winners []int `json:"winners"`
}

// HandResult is how a hand ended, with the cards shown at a showdown.
type HandResult struct {
	Board []cards.Card `json:"board"`
	// Shown holds the hole cards of the players in the showdown, nil for
	// the others.
	Shown [][]cards.Card `json:"shown"`
	// Hands names each shown player's best hand, such as "Two pair".
	Hands []string `json:"hands"`
	Pots  []Pot    `json:"pots"`
}

// Game is a game in progress, hole cards and all; players see only a
// View.
type Game struct {
	Chips  int   `json:"chips"` // each player's starting stack
	Every  int   `json:"every"` // hands between the blinds doubling
	HandNo int   `json:"handNo"`
	Stacks []int `json:"stacks"`
	// Out marks players who have lost all their chips.
	Out    []bool         `json:"out"`
	Dealer int            `json:"dealer"`
	Small  int            `json:"small"` // the small blind's seat
	Big    int            `json:"big"`   // the big blind's seat
	Blind  int            `json:"blind"` // the big blind's size this hand
	Deck   []cards.Card   `json:"deck"`
	Hole   [][]cards.Card `json:"hole"`
	Board  []cards.Card   `json:"board"`
	Round  string         `json:"round"`
	// Bets holds what each player has put in this betting round, and
	// Contrib what they have put in this hand.
	Bets    []int  `json:"bets"`
	Contrib []int  `json:"contrib"`
	Folded  []bool `json:"folded"`
	AllIn   []bool `json:"allIn"`
	// Acted marks the players who have acted since the last raise.
	Acted []bool `json:"acted"`
	// Current is the bet to match this round, and MinRaise the smallest
	// raise on top of it.
	Current  int         `json:"current"`
	MinRaise int         `json:"minRaise"`
	Turn     int         `json:"turn"`
	Last     *HandResult `json:"last,omitempty"`
	Over     bool        `json:"over"`
	// Taken counts the chips that left the table with players who left.
	Taken int `json:"taken,omitempty"`
}

func (g *Game) players() int { return len(g.Stacks) }

// Drop takes seat out: it folds, and its stack leaves the table. The
// last player with chips wins.
func (g *Game) Drop(seat int, rng *rand.Rand) *game.Result {
	if g.Over || g.Out[seat] {
		return g.Result()
	}
	turn := g.Turn == seat
	g.Folded[seat], g.Acted[seat] = true, true
	g.Taken += g.Stacks[seat]
	g.Stacks[seat] = 0
	g.Out[seat] = true
	// Play moves on if it was their turn, or if their leaving decides
	// the hand.
	if turn || g.count(g.inHand) == 1 {
		g.advance(rng)
	}
	return g.Result()
}

// inHand reports whether seat is still in this hand.
func (g *Game) inHand(seat int) bool { return !g.Out[seat] && !g.Folded[seat] }

// canAct reports whether seat still has decisions to make this hand.
func (g *Game) canAct(seat int) bool { return g.inHand(seat) && !g.AllIn[seat] }

// next is the first seat after from, going round, that keep accepts.
func (g *Game) next(from int, keep func(int) bool) int {
	for i := 1; i <= g.players(); i++ {
		if s := (from + i) % g.players(); keep(s) {
			return s
		}
	}
	return -1
}

func (g *Game) count(keep func(int) bool) int {
	n := 0
	for i := range g.players() {
		if keep(i) {
			n++
		}
	}
	return n
}

// startHand moves the button, posts the blinds and deals.
func (g *Game) startHand(rng *rand.Rand) {
	n := g.players()
	g.HandNo++
	g.Blind = 2 * max(1, g.Chips/100) << ((g.HandNo - 1) / g.Every)
	active := func(s int) bool { return !g.Out[s] }
	g.Dealer = g.next(g.Dealer, active)
	g.Deck = cards.Shuffled(rng)
	g.Hole = make([][]cards.Card, n)
	g.Board = nil
	g.Bets, g.Contrib = make([]int, n), make([]int, n)
	g.Folded, g.AllIn, g.Acted = make([]bool, n), make([]bool, n), make([]bool, n)
	for i := range n {
		if active(i) {
			g.Hole[i] = g.draw(2)
			cards.Sort(g.Hole[i])
		}
	}
	if g.count(active) == 2 {
		// Heads up, the button posts the small blind and acts first.
		g.Small = g.Dealer
	} else {
		g.Small = g.next(g.Dealer, active)
	}
	g.Big = g.next(g.Small, active)
	g.pay(g.Small, g.Blind/2)
	g.pay(g.Big, g.Blind)
	g.Round = Preflop
	g.Current, g.MinRaise = g.Blind, g.Blind
	g.Turn = g.Big
	g.advance(rng)
}

func (g *Game) draw(k int) []cards.Card {
	n := len(g.Deck)
	out := slices.Clone(g.Deck[n-k:])
	g.Deck = g.Deck[:n-k]
	return out
}

// pay moves up to amount from seat's stack into the pot.
func (g *Game) pay(seat, amount int) {
	amount = min(amount, g.Stacks[seat])
	g.Stacks[seat] -= amount
	g.Bets[seat] += amount
	g.Contrib[seat] += amount
	if g.Stacks[seat] == 0 {
		g.AllIn[seat] = true
	}
}

func (g *Game) pot() int {
	n := 0
	for _, c := range g.Contrib {
		n += c
	}
	return n
}

func (g *Game) ToMove() []int {
	if g.Over {
		return nil
	}
	return []int{g.Turn}
}

// raises lists the bets seat may raise to: the smallest raise, half the
// pot, the pot and all in, as far as its stack goes.
func (g *Game) raises(seat int) []int {
	toCall := g.Current - g.Bets[seat]
	most := g.Bets[seat] + g.Stacks[seat]
	if g.Stacks[seat] <= toCall {
		return nil
	}
	// Nobody could call a raise when everyone else is all in.
	if g.count(func(s int) bool { return s != seat && g.canAct(s) }) == 0 {
		return nil
	}
	least := g.Current + g.MinRaise
	potAfterCall := g.pot() + toCall
	var out []int
	for _, to := range []int{least, g.Current + potAfterCall/2, g.Current + potAfterCall, most} {
		to = min(to, most)
		if to >= least || to == most {
			out = append(out, to)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func (g *Game) Legal(seat int) []string {
	if g.Over || seat != g.Turn {
		return nil
	}
	var out []string
	if g.Current > g.Bets[seat] {
		out = append(out, "fold", "call")
	} else {
		out = append(out, "check")
	}
	for _, to := range g.raises(seat) {
		out = append(out, "raise:"+strconv.Itoa(to))
	}
	return out
}

func (g *Game) Apply(seat int, move string, rng *rand.Rand) error {
	if !slices.Contains(g.Legal(seat), move) {
		return game.ErrIllegal
	}
	switch move {
	case "fold":
		g.Folded[seat] = true
	case "check":
	case "call":
		g.pay(seat, g.Current-g.Bets[seat])
	default:
		to, _ := strconv.Atoi(strings.TrimPrefix(move, "raise:"))
		g.pay(seat, to-g.Bets[seat])
		if raise := to - g.Current; raise >= g.MinRaise {
			g.MinRaise = raise
		}
		g.Current = to
		for i := range g.Acted {
			g.Acted[i] = false
		}
	}
	g.Acted[seat] = true
	g.advance(rng)
	return nil
}

// advance moves play on: to the next player to act, the next round, a
// showdown, or an uncontested pot.
func (g *Game) advance(rng *rand.Rand) {
	if g.count(g.inHand) == 1 {
		g.award(rng)
		return
	}
	pending := func(s int) bool { return g.canAct(s) && (!g.Acted[s] || g.Bets[s] < g.Current) }
	// A lone player able to act who has matched the bet has nobody left
	// to bet against.
	if g.count(g.canAct) == 1 {
		lone := g.next(-1, g.canAct)
		if g.Bets[lone] >= g.Current {
			g.Acted[lone] = true
		}
	}
	if g.count(pending) > 0 {
		g.Turn = g.next(g.Turn, pending)
		return
	}
	for {
		switch g.Round {
		case Preflop:
			g.Round, g.Board = Flop, g.draw(3)
		case Flop:
			g.Round, g.Board = Turn, append(g.Board, g.draw(1)...)
		case Turn:
			g.Round, g.Board = River, append(g.Board, g.draw(1)...)
		default:
			g.award(rng)
			return
		}
		for i := range g.Bets {
			g.Bets[i], g.Acted[i] = 0, false
		}
		g.Current, g.MinRaise = 0, g.Blind
		if g.count(g.canAct) >= 2 {
			g.Turn = g.next(g.Dealer, g.canAct)
			return
		}
		// Everyone else is all in: turn the rest of the board over.
	}
}

// award shares out the pots, then starts the next hand or ends the game.
func (g *Game) award(rng *rand.Rand) {
	n := g.players()
	res := &HandResult{Board: slices.Clone(g.Board), Shown: make([][]cards.Card, n), Hands: make([]string, n)}
	if res.Board == nil {
		res.Board = []cards.Card{}
	}
	if g.count(g.inHand) == 1 {
		w := g.next(-1, g.inHand)
		res.Pots = []Pot{{Amount: g.pot(), Winners: []int{w}}}
		g.Stacks[w] += g.pot()
	} else {
		scores := make([]Score, n)
		for i := range n {
			if g.inHand(i) {
				scores[i] = Best(append(slices.Clone(g.Hole[i]), g.Board...))
				res.Shown[i] = g.Hole[i]
				res.Hands[i] = scores[i].Name()
			}
		}
		res.Pots = g.sidePots(scores)
	}
	g.Last = res
	for i := range n {
		if g.Stacks[i] == 0 {
			g.Out[i] = true
		}
	}
	if g.count(func(s int) bool { return !g.Out[s] }) == 1 {
		g.Over = true
		g.Round = ""
		// The chips are all paid out.
		for i := range n {
			g.Bets[i], g.Contrib[i] = 0, 0
		}
		return
	}
	g.startHand(rng)
}

// sidePots splits the chips into a main pot and side pots by how much
// each player put in, and pays each to the best hand that may win it.
func (g *Game) sidePots(scores []Score) []Pot {
	levels := slices.Clone(g.Contrib)
	slices.Sort(levels)
	levels = slices.Compact(levels)
	var pots []Pot
	var lastEligible []int
	prev := 0
	for _, level := range levels {
		if level == 0 {
			continue
		}
		amount := 0
		var eligible []int
		for i, c := range g.Contrib {
			amount += min(c, level) - min(c, prev)
			if g.inHand(i) && c >= level {
				eligible = append(eligible, i)
			}
		}
		prev = level
		if len(eligible) == 0 {
			// Chips put in only by players who folded go to the last pot.
			pots[len(pots)-1].Amount += amount
			continue
		}
		if slices.Equal(eligible, lastEligible) {
			// The same players can win it: one pot, not two.
			pots[len(pots)-1].Amount += amount
			continue
		}
		lastEligible = slices.Clone(eligible)
		best := slices.MaxFunc(eligible, func(a, b int) int { return cmp.Compare(scores[a], scores[b]) })
		winners := slices.DeleteFunc(eligible, func(i int) bool { return scores[i] != scores[best] })
		pots = append(pots, Pot{Amount: amount, Winners: winners})
	}
	for _, p := range pots {
		share := p.Amount / len(p.Winners)
		for _, w := range p.Winners {
			g.Stacks[w] += share
		}
		// Odd chips go to the winners nearest the button's left.
		for k, odd := 0, p.Amount%len(p.Winners); k < odd; k++ {
			w := g.next(g.Dealer, func(s int) bool { return slices.Contains(p.Winners, s) })
			g.Stacks[w]++
			p.Winners = slices.DeleteFunc(slices.Clone(p.Winners), func(s int) bool { return s == w })
		}
	}
	return pots
}

// View is what one player sees: their own hole cards, the board and
// everyone's chips.
type View struct {
	Hole     []cards.Card `json:"hole"`
	Board    []cards.Card `json:"board"`
	Round    string       `json:"round"`
	Stacks   []int        `json:"stacks"`
	Bets     []int        `json:"bets"`
	Pot      int          `json:"pot"`
	Folded   []bool       `json:"folded"`
	AllIn    []bool       `json:"allIn"`
	Out      []bool       `json:"out"`
	Dealer   int          `json:"dealer"`
	Small    int          `json:"small"`
	Big      int          `json:"big"`
	Blind    int          `json:"blind"`
	Current  int          `json:"current"`
	Turn     int          `json:"turn"`
	HandNo   int          `json:"handNo"`
	Every    int          `json:"every"`
	Last     *HandResult  `json:"last,omitempty"`
	Strength string       `json:"strength,omitempty"` // the viewer's best hand so far
}

func (g *Game) View(seat int) any {
	v := View{
		Hole: g.Hole[seat], Board: g.Board, Round: g.Round, Stacks: g.Stacks, Bets: g.Bets, Pot: g.pot(),
		Folded: g.Folded, AllIn: g.AllIn, Out: g.Out, Dealer: g.Dealer, Small: g.Small, Big: g.Big,
		Blind: g.Blind, Current: g.Current, Turn: g.Turn, HandNo: g.HandNo, Every: g.Every, Last: g.Last,
	}
	if v.Hole == nil {
		v.Hole = []cards.Card{}
	}
	if v.Board == nil {
		v.Board = []cards.Card{}
	}
	if len(g.Board) >= 3 && len(g.Hole[seat]) == 2 {
		v.Strength = Best(append(slices.Clone(g.Hole[seat]), g.Board...)).Name()
	}
	return v
}

func (g *Game) Result() *game.Result {
	if !g.Over {
		return nil
	}
	w := g.next(-1, func(s int) bool { return !g.Out[s] })
	return &game.Result{Winners: []int{w}, Scores: slices.Clone(g.Stacks), Reason: "finished"}
}

// The bot ---------------------------------------------------------------------

// BotMove estimates its chance of winning by dealing out the unseen
// cards a few hundred times, then raises strong hands, calls when the
// pot pays for the risk, and otherwise checks or folds.
func (Engine) BotMove(gg game.Game, seat int, rng *rand.Rand) string {
	g := gg.(*Game)
	legal := g.Legal(seat)
	opponents := g.count(func(s int) bool { return s != seat && g.inHand(s) })
	equity := g.equity(seat, opponents, 300, rng)
	toCall := g.Current - g.Bets[seat]
	odds := float64(toCall) / float64(g.pot()+toCall)
	raises := g.raises(seat)

	switch {
	case len(raises) > 0 && equity > 0.8:
		return "raise:" + strconv.Itoa(raises[len(raises)-1]) // all in
	case len(raises) > 0 && equity > 0.6 && g.Bets[seat] < g.Current+g.Blind*4:
		return "raise:" + strconv.Itoa(raises[min(len(raises)-1, 2)])
	case toCall == 0:
		return "check"
	case equity >= odds+0.05:
		return "call"
	}
	if slices.Contains(legal, "fold") {
		return "fold"
	}
	return legal[0]
}

// equity is the share of deals in which seat's hand wins against the
// given number of random hands, ties counting in part.
func (g *Game) equity(seat, opponents, trials int, rng *rand.Rand) float64 {
	known := append(slices.Clone(g.Hole[seat]), g.Board...)
	var unseen []cards.Card
	for _, c := range cards.Deck() {
		if !slices.Contains(known, c) {
			unseen = append(unseen, c)
		}
	}
	won := 0.0
	for range trials {
		rng.Shuffle(len(unseen), func(i, j int) { unseen[i], unseen[j] = unseen[j], unseen[i] })
		k := 0
		board := slices.Clone(g.Board)
		for len(board) < 5 {
			board = append(board, unseen[k])
			k++
		}
		mine := Best(append(slices.Clone(g.Hole[seat]), board...))
		best, ties := true, 1
		for range opponents {
			theirs := Best(append([]cards.Card{unseen[k], unseen[k+1]}, board...))
			k += 2
			if theirs > mine {
				best = false
				break
			}
			if theirs == mine {
				ties++
			}
		}
		if best {
			won += 1 / float64(ties)
		}
	}
	return won / float64(trials)
}
