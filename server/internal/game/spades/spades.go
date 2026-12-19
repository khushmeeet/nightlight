// Package spades implements Spades for four players in two teams:
// seats 0 and 2 against seats 1 and 3. Each hand, everyone bids the
// tricks they expect to take, or nil to take none; then thirteen tricks
// are played with spades as trumps. Spades can't be led until one has
// been played, unless the leader holds nothing else.
//
// A team that takes at least its partners' bids scores ten a trick bid
// and a point for each extra trick (a bag); short of it, it loses ten a
// trick bid. Every tenth bag costs a hundred. A nil bid scores a hundred
// if the bidder takes no trick and loses a hundred if they take any;
// their tricks don't count toward their partner's bid but do count as
// bags. The game ends when a team reaches the target, with the higher
// score winning, or falls to -200 and loses.
//
// Moves are "bid:4" (and "bid:0" for nil) and a card such as "QS".
package spades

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
	players   = 4
	nilPoints = 100
	bagLimit  = 10
	bagCost   = 100
	floor     = -200 // a team at or below this loses
)

// Phases of a hand.
const (
	PhaseBid  = "bid"
	PhasePlay = "play"
)

// Engine is the Spades rules engine.
type Engine struct{}

func (Engine) Info() game.Info {
	return game.Info{
		ID:         "spades",
		Name:       "Spades",
		Kind:       "Cards",
		MinPlayers: players,
		MaxPlayers: players,
		Options: []game.Option{{
			Key:     "points",
			Label:   "Play to",
			Choices: []game.Choice{{Value: "250", Label: "250 points"}, {Value: "500", Label: "500 points"}},
			Default: "500",
		}},
		Bots:  true,
		Teams: true,
	}
}

func (Engine) New(n int, opts game.Options, rng *rand.Rand) (game.Game, error) {
	if n != players {
		return nil, errors.New("spades: needs four players")
	}
	target, err := strconv.Atoi(opts["points"])
	if err != nil || target <= 0 {
		return nil, errors.New("spades: bad target score")
	}
	g := &Game{Target: target, Dealer: players - 1}
	g.deal(rng)
	return g, nil
}

func (Engine) Load(data []byte) (game.Game, error) {
	g := new(Game)
	if err := json.Unmarshal(data, g); err != nil {
		return nil, err
	}
	if g.Target <= 0 || (g.Phase != PhaseBid && g.Phase != PhasePlay) {
		return nil, errors.New("spades: bad game")
	}
	return g, nil
}

// Play is a card played to a trick.
type Play struct {
	Seat int        `json:"seat"`
	Card cards.Card `json:"card"`
}

// HandScore is what one hand did to each team's score.
type HandScore struct {
	Bids   [players]int `json:"bids"`
	Tricks [players]int `json:"tricks"`
	Points [2]int       `json:"points"`
	Bags   [2]int       `json:"bags"` // bags taken this hand
}

// Game is a game in progress, hands and all; players see only a View.
type Game struct {
	Target int                   `json:"target"`
	Dealer int                   `json:"dealer"`
	Phase  string                `json:"phase"`
	Hands  [players][]cards.Card `json:"hands"`
	// Bids holds each seat's bid this hand, or -1 before they bid.
	Bids      [players]int `json:"bids"`
	Tricks    [players]int `json:"tricks"`
	Trick     []Play       `json:"trick"`
	LastTrick []Play       `json:"lastTrick"`
	Turn      int          `json:"turn"`
	Played    int          `json:"played"` // tricks played this hand
	Broken    bool         `json:"broken"`
	Scores    [2]int       `json:"scores"`
	Bags      [2]int       `json:"bags"`
	History   []HandScore  `json:"history"`
	Over      bool         `json:"over"`
}

func team(seat int) int { return seat % 2 }

// Team says which partnership seat plays in: seats 0 and 2 against 1 and 3.
func (g *Game) Team(seat int) int { return team(seat) }

// Standing is the seat's team's score so far.
func (g *Game) Standing(seat int) int { return g.Scores[team(seat)] }

// deal moves the deal on and deals a new hand.
func (g *Game) deal(rng *rand.Rand) {
	g.Dealer = (g.Dealer + 1) % players
	deck := cards.Shuffled(rng)
	for i := range players {
		g.Hands[i] = slices.Clone(deck[i*13 : (i+1)*13])
		cards.Sort(g.Hands[i])
	}
	g.Bids = [players]int{-1, -1, -1, -1}
	g.Tricks = [players]int{}
	g.Trick, g.Played, g.Broken = nil, 0, false
	g.Phase = PhaseBid
	g.Turn = (g.Dealer + 1) % players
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
	if g.Phase == PhaseBid {
		out := make([]string, 14)
		for i := range out {
			out[i] = "bid:" + strconv.Itoa(i)
		}
		return out
	}
	return cards.Strings(g.playable(seat))
}

// playable lists the cards seat may play: following suit if it can, and
// not leading spades until they are broken unless it holds only spades.
func (g *Game) playable(seat int) []cards.Card {
	hand := g.Hands[seat]
	only := func(keep func(cards.Card) bool) []cards.Card {
		if some := slices.DeleteFunc(slices.Clone(hand), func(c cards.Card) bool { return !keep(c) }); len(some) > 0 {
			return some
		}
		return hand
	}
	if len(g.Trick) == 0 {
		if g.Broken {
			return hand
		}
		return only(func(c cards.Card) bool { return c.Suit != cards.Spades })
	}
	led := g.Trick[0].Card.Suit
	return only(func(c cards.Card) bool { return c.Suit == led })
}

// winning is the play taking the trick so far: the highest spade, or
// the highest card of the suit led.
func winning(trick []Play) Play {
	win := trick[0]
	for _, p := range trick[1:] {
		switch {
		case p.Card.Suit == win.Card.Suit && p.Card.Rank > win.Card.Rank:
			win = p
		case p.Card.Suit == cards.Spades && win.Card.Suit != cards.Spades:
			win = p
		}
	}
	return win
}

func (g *Game) Apply(seat int, move string, rng *rand.Rand) error {
	if !slices.Contains(g.Legal(seat), move) {
		return game.ErrIllegal
	}
	if bid, ok := strings.CutPrefix(move, "bid:"); ok {
		g.Bids[seat], _ = strconv.Atoi(bid)
		g.Turn = (seat + 1) % players
		if !slices.Contains(g.Bids[:], -1) {
			g.Phase = PhasePlay
		}
		return nil
	}

	c, _ := cards.Parse(move)
	g.Hands[seat], _ = cards.Remove(g.Hands[seat], c)
	g.Trick = append(g.Trick, Play{Seat: seat, Card: c})
	g.Broken = g.Broken || c.Suit == cards.Spades
	if len(g.Trick) < players {
		g.Turn = (seat + 1) % players
		return nil
	}
	win := winning(g.Trick)
	g.Tricks[win.Seat]++
	g.LastTrick, g.Trick = g.Trick, nil
	g.Turn = win.Seat
	if g.Played++; g.Played == 13 {
		g.endHand(rng)
	}
	return nil
}

// scoreHand works out what a hand is worth to each team.
func scoreHand(bids, tricks [players]int) HandScore {
	hs := HandScore{Bids: bids, Tricks: tricks}
	for t := range 2 {
		contract, made := 0, 0
		for _, s := range []int{t, t + 2} {
			if bids[s] == 0 {
				if tricks[s] == 0 {
					hs.Points[t] += nilPoints
				} else {
					hs.Points[t] -= nilPoints
					hs.Bags[t] += tricks[s]
				}
				continue
			}
			contract += bids[s]
			made += tricks[s]
		}
		if made >= contract {
			hs.Points[t] += 10*contract + made - contract
			hs.Bags[t] += made - contract
		} else {
			hs.Points[t] -= 10 * contract
		}
	}
	return hs
}

// endHand scores a finished hand, then ends the game or deals again.
func (g *Game) endHand(rng *rand.Rand) {
	hs := scoreHand(g.Bids, g.Tricks)
	for t := range 2 {
		// Nil tricks score no points, but count as bags.
		g.Scores[t] += hs.Points[t]
		g.Bags[t] += hs.Bags[t]
		for g.Bags[t] >= bagLimit {
			g.Bags[t] -= bagLimit
			g.Scores[t] -= bagCost
		}
	}
	g.History = append(g.History, hs)
	a, b := g.Scores[0], g.Scores[1]
	if (a != b && max(a, b) >= g.Target) || min(a, b) <= floor {
		g.Over = true
		return
	}
	g.deal(rng)
}

// View is what one player sees: their own hand and what is on the table.
type View struct {
	Hand      []cards.Card `json:"hand"`
	Counts    [players]int `json:"counts"`
	Phase     string       `json:"phase"`
	Dealer    int          `json:"dealer"`
	Bids      [players]int `json:"bids"`
	Tricks    [players]int `json:"tricks"`
	Trick     []Play       `json:"trick"`
	LastTrick []Play       `json:"lastTrick,omitempty"`
	Turn      int          `json:"turn"`
	Broken    bool         `json:"broken"`
	Scores    [2]int       `json:"scores"`
	Bags      [2]int       `json:"bags"`
	History   []HandScore  `json:"history"`
	Target    int          `json:"target"`
}

func (g *Game) View(seat int) any {
	v := View{
		Hand: g.Hands[seat], Phase: g.Phase, Dealer: g.Dealer, Bids: g.Bids, Tricks: g.Tricks,
		Trick: g.Trick, LastTrick: g.LastTrick, Turn: g.Turn, Broken: g.Broken,
		Scores: g.Scores, Bags: g.Bags, History: g.History, Target: g.Target,
	}
	for i := range players {
		v.Counts[i] = len(g.Hands[i])
	}
	if v.Trick == nil {
		v.Trick = []Play{}
	}
	if v.History == nil {
		v.History = []HandScore{}
	}
	return v
}

// Result names the team with the higher score; each seat's score is its
// team's.
func (g *Game) Result() *game.Result {
	if !g.Over {
		return nil
	}
	w := 0
	if g.Scores[1] > g.Scores[0] {
		w = 1
	}
	return &game.Result{
		Winners: []int{w, w + 2},
		Scores:  []int{g.Scores[0], g.Scores[1], g.Scores[0], g.Scores[1]},
		Reason:  "finished",
	}
}

// The bot ---------------------------------------------------------------------

// BotMove bids the tricks its high cards and spades should take, or nil
// with a hand of low cards. In play it tries to make its team's bid
// cheaply, leaves tricks its partner is winning, sheds high cards when
// it bid nil, and otherwise plays low.
func (Engine) BotMove(gg game.Game, seat int, _ *rand.Rand) string {
	g := gg.(*Game)
	if g.Phase == PhaseBid {
		return "bid:" + strconv.Itoa(estimate(g.Hands[seat]))
	}
	return g.botPlay(seat).String()
}

// estimate guesses the tricks a hand will take, 0 meaning nil.
func estimate(hand []cards.Card) int {
	var length [4]int
	for _, c := range hand {
		length[c.Suit]++
	}
	tricks := 0.0
	highSpade := false
	for _, c := range hand {
		n := length[c.Suit]
		if c.Suit == cards.Spades {
			if c.Rank >= cards.Queen {
				highSpade = true
			}
			switch {
			case c.Rank == cards.Ace:
				tricks++
			case c.Rank == cards.King && n >= 2:
				tricks += 0.9
			case c.Rank == cards.Queen && n >= 3:
				tricks += 0.7
			}
			continue
		}
		switch {
		case c.Rank == cards.Ace:
			tricks += 0.9
		case c.Rank == cards.King && n >= 2 && n <= 5:
			tricks += 0.7
		case c.Rank == cards.Queen && n >= 3 && n <= 4:
			tricks += 0.3
		}
	}
	// Long spades and short side suits take ruffs.
	tricks += float64(max(0, length[cards.Spades]-3))
	if length[cards.Spades] >= 2 {
		for _, s := range []cards.Suit{cards.Clubs, cards.Diamonds, cards.Hearts} {
			if length[s] <= 1 {
				tricks += 0.5
			}
		}
	}
	if tricks < 0.6 && !highSpade && length[cards.Spades] <= 3 {
		return 0
	}
	return max(1, int(tricks+0.5))
}

func (g *Game) botPlay(seat int) cards.Card {
	legal := g.playable(seat)
	if len(legal) == 1 {
		return legal[0]
	}
	byRank := func(a, b cards.Card) int { return cmp.Compare(a.Rank, b.Rank) }
	lowest := func(cs []cards.Card) cards.Card {
		// Low cards of a side suit before low spades.
		side := slices.DeleteFunc(slices.Clone(cs), func(c cards.Card) bool { return c.Suit == cards.Spades })
		if len(side) > 0 {
			cs = side
		}
		return slices.MinFunc(cs, byRank)
	}
	highest := func(cs []cards.Card) cards.Card { return slices.MaxFunc(cs, byRank) }
	beats := func(c cards.Card) bool {
		return len(g.Trick) == 0 || winning(append(slices.Clone(g.Trick), Play{seat, c})).Seat == seat
	}
	winners := slices.DeleteFunc(slices.Clone(legal), func(c cards.Card) bool { return !beats(c) })
	losers := slices.DeleteFunc(slices.Clone(legal), beats)

	if g.Bids[seat] == 0 && g.Tricks[seat] == 0 {
		// Nil: duck with the highest card that loses.
		if len(g.Trick) > 0 && len(losers) > 0 {
			return highest(losers)
		}
		return slices.MinFunc(legal, byRank)
	}

	partner := (seat + 2) % players
	need := max(0, g.Bids[seat]+max(g.Bids[partner], 0)-g.Tricks[seat]-g.Tricks[partner])
	if len(g.Trick) == 0 {
		// Lead a side-suit ace or king, else a low card.
		for _, c := range legal {
			if c.Suit != cards.Spades && c.Rank >= cards.King && need > 0 {
				return c
			}
		}
		return lowest(legal)
	}
	partnerWinning := winning(g.Trick).Seat == partner
	partnerNil := g.Bids[partner] == 0 && g.Tricks[partner] == 0
	if len(winners) > 0 && (partnerNil || (need > 0 && !partnerWinning)) {
		return slices.MinFunc(winners, byRank)
	}
	if len(losers) > 0 {
		return lowest(losers)
	}
	return lowest(legal)
}
