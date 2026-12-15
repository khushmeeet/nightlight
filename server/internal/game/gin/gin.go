// Package gin implements Gin Rummy for two players. Each is dealt ten
// cards and, turn by turn, draws from the stock or takes the top discard,
// then discards. Cards are grouped into melds: three or four of a rank,
// or three or more in a row of one suit, with the ace low. The rest is
// deadwood, counted at face value with court cards ten and the ace one.
//
// With ten or less in deadwood a player may knock, laying down their
// melds; the other player then lays off what they can onto them. The
// knocker scores the difference in deadwood, unless the other player has
// as little or less, an undercut worth that difference and 25 more.
// Going gin, with no deadwood, scores 25 and the other player's deadwood,
// and allows no laying off. If the stock runs down to two cards the hand
// is dead and dealt again.
//
// The first to the target score ends the game and adds 100; each player
// also adds 25 for every hand they won. On the first turn of a hand the
// player who didn't deal may take the upcard or pass, and then the
// dealer; if both pass the first player draws from the stock.
//
// Moves are "draw:stock", "draw:discard", "pass" (first turn only), and
// "discard:QS" or "knock:QS" to discard the queen of spades and knock.
package gin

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

const (
	handSize      = 10
	knockLimit    = 10
	ginBonus      = 25
	undercutBonus = 25
	gameBonus     = 100
	boxBonus      = 25
	deadStock     = 2 // the hand is dead when the stock is down to this
)

// Phases of a turn.
const (
	PhaseUpcard  = "upcard"  // the first turn: take the upcard or pass
	PhaseDraw    = "draw"    // draw from the stock or the discards
	PhaseDiscard = "discard" // discard, perhaps knocking
)

// Engine is the Gin Rummy rules engine.
type Engine struct{}

func (Engine) Info() game.Info {
	return game.Info{
		ID:         "gin-rummy",
		Name:       "Gin Rummy",
		Kind:       "Cards",
		MinPlayers: 2,
		MaxPlayers: 2,
		Options: []game.Option{{
			Key:     "points",
			Label:   "Play to",
			Choices: []game.Choice{{Value: "100", Label: "100 points"}, {Value: "150", Label: "150 points"}, {Value: "250", Label: "250 points"}},
			Default: "100",
		}},
		Bots: true,
	}
}

func (Engine) New(players int, opts game.Options, rng *rand.Rand) (game.Game, error) {
	if players != 2 {
		return nil, errors.New("gin: needs two players")
	}
	target, err := strconv.Atoi(opts["points"])
	if err != nil || target <= 0 {
		return nil, errors.New("gin: bad target score")
	}
	g := &Game{Target: target, Dealer: 1}
	g.deal(rng)
	return g, nil
}

func (Engine) Load(data []byte) (game.Game, error) {
	g := new(Game)
	if err := json.Unmarshal(data, g); err != nil {
		return nil, err
	}
	if g.Target <= 0 {
		return nil, errors.New("gin: bad game")
	}
	return g, nil
}

// Value is what a card counts as deadwood.
func Value(c cards.Card) int {
	switch {
	case c.Rank == cards.Ace:
		return 1
	case c.Rank >= cards.Ten:
		return 10
	}
	return int(c.Rank)
}

// order is a card's place in a run, with the ace low.
func order(c cards.Card) int {
	if c.Rank == cards.Ace {
		return 1
	}
	return int(c.Rank)
}

func deadwood(cs []cards.Card) int {
	n := 0
	for _, c := range cs {
		n += Value(c)
	}
	return n
}

// candidates lists every meld that can be made from hand: each set of
// three or four of a rank and each run of three or more.
func candidates(hand []cards.Card) [][]cards.Card {
	var out [][]cards.Card
	byRank := map[cards.Rank][]cards.Card{}
	bySuit := map[cards.Suit][]cards.Card{}
	for _, c := range hand {
		byRank[c.Rank] = append(byRank[c.Rank], c)
		bySuit[c.Suit] = append(bySuit[c.Suit], c)
	}
	for r := cards.Rank(2); r <= cards.Ace; r++ {
		same := byRank[r]
		if len(same) < 3 {
			continue
		}
		if len(same) == 4 {
			out = append(out, slices.Clone(same))
			for skip := range 4 {
				out = append(out, slices.Delete(slices.Clone(same), skip, skip+1))
			}
		} else {
			out = append(out, slices.Clone(same))
		}
	}
	for _, s := range cards.Suits {
		suit := slices.Clone(bySuit[s])
		slices.SortFunc(suit, func(a, b cards.Card) int { return cmp.Compare(order(a), order(b)) })
		for i := range suit {
			for j := i + 2; j < len(suit); j++ {
				if order(suit[j])-order(suit[i]) != j-i {
					break
				}
				out = append(out, slices.Clone(suit[i:j+1]))
			}
		}
	}
	return out
}

// Arrangement is a way of grouping a hand: its melds and the deadwood
// left over.
type Arrangement struct {
	Melds    [][]cards.Card `json:"melds"`
	Deadwood []cards.Card   `json:"deadwood"`
}

// Points is the deadwood's value.
func (a Arrangement) Points() int { return deadwood(a.Deadwood) }

// arrangements calls f with every way of choosing non-overlapping melds
// from hand.
func arrangements(hand []cards.Card, f func(Arrangement)) {
	cands := candidates(hand)
	var walk func(start int, used map[cards.Card]bool, melds [][]cards.Card)
	walk = func(start int, used map[cards.Card]bool, melds [][]cards.Card) {
		rest := slices.DeleteFunc(slices.Clone(hand), func(c cards.Card) bool { return used[c] })
		f(Arrangement{Melds: slices.Clone(melds), Deadwood: rest})
		for i := start; i < len(cands); i++ {
			m := cands[i]
			if slices.ContainsFunc(m, func(c cards.Card) bool { return used[c] }) {
				continue
			}
			for _, c := range m {
				used[c] = true
			}
			walk(i+1, used, append(melds, m))
			for _, c := range m {
				delete(used, c)
			}
		}
	}
	walk(0, map[cards.Card]bool{}, nil)
}

// Best groups a hand to leave the least deadwood.
func Best(hand []cards.Card) Arrangement {
	best := Arrangement{Deadwood: hand}
	low := deadwood(hand)
	arrangements(hand, func(a Arrangement) {
		if p := a.Points(); p < low {
			best, low = a, p
		}
	})
	if best.Melds == nil {
		best.Melds = [][]cards.Card{}
	}
	if best.Deadwood == nil {
		best.Deadwood = []cards.Card{}
	}
	return best
}

// fits reports whether c can be laid off on meld, and returns the meld
// with it added.
func fits(meld []cards.Card, c cards.Card) ([]cards.Card, bool) {
	if meld[0].Rank == meld[1].Rank {
		if len(meld) < 4 && c.Rank == meld[0].Rank {
			return append(slices.Clone(meld), c), true
		}
		return nil, false
	}
	if c.Suit != meld[0].Suit {
		return nil, false
	}
	low, high := order(meld[0]), order(meld[0])
	for _, m := range meld {
		low, high = min(low, order(m)), max(high, order(m))
	}
	switch order(c) {
	case low - 1:
		return append([]cards.Card{c}, meld...), true
	case high + 1:
		return append(slices.Clone(meld), c), true
	}
	return nil, false
}

// layOff finds the defender's best: their own melds, then as much of
// their deadwood as fits on the knocker's melds. It returns their
// arrangement and the cards laid off.
func layOff(hand []cards.Card, knocker [][]cards.Card) (Arrangement, []cards.Card) {
	var best Arrangement
	var bestOff []cards.Card
	low := -1
	arrangements(hand, func(a Arrangement) {
		melds := make([][]cards.Card, len(knocker))
		copy(melds, knocker)
		left := slices.Clone(a.Deadwood)
		var off []cards.Card
		for changed := true; changed; {
			changed = false
			for i := 0; i < len(left); i++ {
				for m := range melds {
					if grown, ok := fits(melds[m], left[i]); ok {
						melds[m] = grown
						off = append(off, left[i])
						left = slices.Delete(left, i, i+1)
						i--
						changed = true
						break
					}
				}
			}
		}
		if p := deadwood(left); low < 0 || p < low {
			best, bestOff, low = Arrangement{Melds: a.Melds, Deadwood: left}, off, p
		}
	})
	if best.Melds == nil {
		best.Melds = [][]cards.Card{}
	}
	if best.Deadwood == nil {
		best.Deadwood = []cards.Card{}
	}
	if bestOff == nil {
		bestOff = []cards.Card{}
	}
	return best, bestOff
}

// HandResult is how a hand ended.
type HandResult struct {
	// Kind is "knock", "gin", "undercut" or "dead".
	Kind    string         `json:"kind"`
	Knocker int            `json:"knocker"`
	Winner  int            `json:"winner"` // -1 for a dead hand
	Points  int            `json:"points"`
	Hands   [2]Arrangement `json:"hands"`
	LaidOff []cards.Card   `json:"laidOff"`
}

// Game is a game in progress, hands and all; players see only a View.
type Game struct {
	Target  int             `json:"target"`
	Dealer  int             `json:"dealer"`
	Hands   [2][]cards.Card `json:"hands"`
	Stock   []cards.Card    `json:"stock"`
	Discard []cards.Card    `json:"discard"`
	Turn    int             `json:"turn"`
	Phase   string          `json:"phase"`
	// Passed counts the players who passed on the upcard.
	Passed int `json:"passed"`
	// Taken is the card just taken from the discards, which may not be
	// discarded straight back.
	Taken  *cards.Card `json:"taken,omitempty"`
	Scores [2]int      `json:"scores"`
	Won    [2]int      `json:"won"` // hands won
	Last   *HandResult `json:"last,omitempty"`
	Over   bool        `json:"over"`
}

func (g *Game) deal(rng *rand.Rand) {
	g.Dealer = 1 - g.Dealer
	deck := cards.Shuffled(rng)
	for i := range 2 {
		g.Hands[i] = slices.Clone(deck[i*handSize : (i+1)*handSize])
		cards.Sort(g.Hands[i])
	}
	g.Discard = []cards.Card{deck[2*handSize]}
	g.Stock = slices.Clone(deck[2*handSize+1:])
	g.Turn = 1 - g.Dealer
	g.Phase = PhaseUpcard
	g.Passed = 0
	g.Taken = nil
}

func (g *Game) top() cards.Card { return g.Discard[len(g.Discard)-1] }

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
	switch g.Phase {
	case PhaseUpcard:
		return []string{"draw:discard", "pass"}
	case PhaseDraw:
		if g.Passed == 2 {
			// Both passed the upcard: the first player draws from the stock.
			return []string{"draw:stock"}
		}
		return []string{"draw:stock", "draw:discard"}
	}
	var out, knocks []string
	hand := g.Hands[seat]
	for i, c := range hand {
		if g.Taken != nil && *g.Taken == c {
			continue
		}
		out = append(out, "discard:"+c.String())
		rest := slices.Delete(slices.Clone(hand), i, i+1)
		if Best(rest).Points() <= knockLimit {
			knocks = append(knocks, "knock:"+c.String())
		}
	}
	return append(out, knocks...)
}

func (g *Game) Apply(seat int, move string, rng *rand.Rand) error {
	if !slices.Contains(g.Legal(seat), move) {
		return game.ErrIllegal
	}
	verb, arg, _ := strings.Cut(move, ":")
	switch verb {
	case "pass":
		g.Passed++
		g.Turn = 1 - seat
		if g.Passed == 2 {
			g.Phase = PhaseDraw
		}
	case "draw":
		var c cards.Card
		if arg == "stock" {
			c = g.Stock[len(g.Stock)-1]
			g.Stock = g.Stock[:len(g.Stock)-1]
			g.Taken = nil
		} else {
			c = g.top()
			g.Discard = g.Discard[:len(g.Discard)-1]
			g.Taken = &c
		}
		g.Hands[seat] = append(g.Hands[seat], c)
		cards.Sort(g.Hands[seat])
		g.Phase = PhaseDiscard
	default:
		c, _ := cards.Parse(arg)
		g.Hands[seat], _ = cards.Remove(g.Hands[seat], c)
		g.Discard = append(g.Discard, c)
		g.Taken = nil
		if verb == "knock" {
			g.knock(seat, rng)
			return nil
		}
		if len(g.Stock) <= deadStock {
			g.endHand(&HandResult{Kind: "dead", Knocker: -1, Winner: -1, LaidOff: []cards.Card{},
				Hands: [2]Arrangement{Best(g.Hands[0]), Best(g.Hands[1])}}, rng)
			return nil
		}
		g.Turn = 1 - seat
		g.Phase = PhaseDraw
		g.Passed = 0
	}
	return nil
}

// knock scores a hand that seat knocked on.
func (g *Game) knock(seat int, rng *rand.Rand) {
	other := 1 - seat
	mine := Best(g.Hands[seat])
	res := &HandResult{Knocker: seat, LaidOff: []cards.Card{}}
	var theirs Arrangement
	if mine.Points() == 0 {
		theirs = Best(g.Hands[other])
		res.Kind, res.Winner, res.Points = "gin", seat, ginBonus+theirs.Points()
	} else {
		theirs, res.LaidOff = layOff(g.Hands[other], mine.Melds)
		if diff := theirs.Points() - mine.Points(); diff > 0 {
			res.Kind, res.Winner, res.Points = "knock", seat, diff
		} else {
			res.Kind, res.Winner, res.Points = "undercut", other, undercutBonus-diff
		}
	}
	res.Hands[seat], res.Hands[other] = mine, theirs
	g.endHand(res, rng)
}

func (g *Game) endHand(res *HandResult, rng *rand.Rand) {
	g.Last = res
	if res.Winner >= 0 {
		g.Scores[res.Winner] += res.Points
		g.Won[res.Winner]++
		if g.Scores[res.Winner] >= g.Target {
			g.Over = true
			g.Phase = ""
			return
		}
	} else {
		g.Dealer = 1 - g.Dealer // a dead hand is dealt again by the same dealer
	}
	g.deal(rng)
}

// Totals are the final scores: points, the game bonus and a bonus for
// each hand won.
func (g *Game) Totals() [2]int {
	t := g.Scores
	for i := range 2 {
		t[i] += g.Won[i] * boxBonus
		if g.Over && g.Scores[i] >= g.Target {
			t[i] += gameBonus
		}
	}
	return t
}

// View is what one player sees: their own hand, grouped as well as it
// can be, and the top of the discards.
type View struct {
	Hand     []cards.Card `json:"hand"`
	Best     Arrangement  `json:"best"`
	Counts   [2]int       `json:"counts"`
	Top      *cards.Card  `json:"top,omitempty"`
	Discards int          `json:"discards"`
	Stock    int          `json:"stock"`
	Turn     int          `json:"turn"`
	Dealer   int          `json:"dealer"`
	Phase    string       `json:"phase"`
	Taken    *cards.Card  `json:"taken,omitempty"`
	Scores   [2]int       `json:"scores"`
	Won      [2]int       `json:"won"`
	Target   int          `json:"target"`
	Last     *HandResult  `json:"last,omitempty"`
}

func (g *Game) View(seat int) any {
	v := View{
		Hand: g.Hands[seat], Best: Best(g.Hands[seat]), Discards: len(g.Discard), Stock: len(g.Stock),
		Turn: g.Turn, Dealer: g.Dealer, Phase: g.Phase, Scores: g.Scores, Won: g.Won, Target: g.Target, Last: g.Last,
		Counts: [2]int{len(g.Hands[0]), len(g.Hands[1])},
	}
	if seat == g.Turn {
		v.Taken = g.Taken
	}
	if len(g.Discard) > 0 {
		top := g.top()
		v.Top = &top
	}
	return v
}

func (g *Game) Result() *game.Result {
	if !g.Over {
		return nil
	}
	t := g.Totals()
	w := 0
	if g.Scores[1] >= g.Target {
		w = 1
	}
	return &game.Result{Winners: []int{w}, Scores: t[:], Reason: "finished"}
}

// The bot ---------------------------------------------------------------------

// BotMove takes the discard only when it lowers its deadwood, discards
// to leave the least deadwood (the highest card on a tie), and knocks as
// soon as it can.
func (Engine) BotMove(gg game.Game, seat int, _ *rand.Rand) string {
	g := gg.(*Game)
	hand := g.Hands[seat]
	switch g.Phase {
	case PhaseUpcard, PhaseDraw:
		if slices.Contains(g.Legal(seat), "draw:discard") {
			up := g.top()
			with := append(slices.Clone(hand), up)
			if bestDiscard(with, &up).Points() < Best(hand).Points() {
				return "draw:discard"
			}
		}
		if g.Phase == PhaseUpcard {
			return "pass"
		}
		return "draw:stock"
	}
	keep := bestDiscard(hand, g.Taken)
	verb := "discard:"
	if keep.Points() <= knockLimit {
		verb = "knock:"
	}
	for _, c := range hand {
		if !inArrangement(keep, c) {
			return verb + c.String()
		}
	}
	return verb + hand[0].String() // unreachable: one card is always left out
}

// bestDiscard finds the ten cards of an eleven-card hand that leave the
// least deadwood, never discarding not, and the highest discard on a tie.
func bestDiscard(hand []cards.Card, not *cards.Card) Arrangement {
	var best Arrangement
	low, high := -1, -1
	for i, c := range hand {
		if not != nil && *not == c {
			continue
		}
		a := Best(slices.Delete(slices.Clone(hand), i, i+1))
		if p := a.Points(); low < 0 || p < low || (p == low && Value(c) > high) {
			best, low, high = a, p, Value(c)
		}
	}
	return best
}

func inArrangement(a Arrangement, c cards.Card) bool {
	if slices.Contains(a.Deadwood, c) {
		return true
	}
	for _, m := range a.Melds {
		if slices.Contains(m, c) {
			return true
		}
	}
	return false
}
