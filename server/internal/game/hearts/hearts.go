// Package hearts implements Hearts for four players. Each hand starts with
// everyone passing three cards (left, right, across, then none), then
// thirteen tricks are played. Every heart taken costs a point and the
// queen of spades thirteen, unless one player takes all 26, which costs
// everyone else 26 instead. When someone reaches the target score, the
// lowest score wins.
//
// Moves are a card such as "QS", or the three cards to pass in hand
// order, such as "2C,KD,AH".
package hearts

import (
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
	players    = 4
	passCount  = 3
	moonPoints = 26
)

var (
	twoOfClubs    = cards.Card{Rank: 2, Suit: cards.Clubs}
	queenOfSpades = cards.Card{Rank: cards.Queen, Suit: cards.Spades}
)

// Phases of a hand.
const (
	PhasePass = "pass"
	PhasePlay = "play"
)

// Engine is the Hearts rules engine.
type Engine struct{}

func (Engine) Info() game.Info {
	return game.Info{
		ID:         "hearts",
		Name:       "Hearts",
		Kind:       "Cards",
		MinPlayers: players,
		MaxPlayers: players,
		Options: []game.Option{{
			Key:     "points",
			Label:   "Play to",
			Choices: []game.Choice{{Value: "50", Label: "50 points"}, {Value: "100", Label: "100 points"}},
			Default: "100",
		}},
		Bots: true,
	}
}

func (Engine) New(n int, opts game.Options, rng *rand.Rand) (game.Game, error) {
	if n != players {
		return nil, errors.New("hearts: needs four players")
	}
	target, err := strconv.Atoi(opts["points"])
	if err != nil || target <= 0 {
		return nil, errors.New("hearts: bad target score")
	}
	g := &Game{Target: target}
	g.deal(rng)
	return g, nil
}

func (Engine) Load(data []byte) (game.Game, error) {
	g := new(Game)
	if err := json.Unmarshal(data, g); err != nil {
		return nil, err
	}
	if g.Target <= 0 || (g.Phase != PhasePass && g.Phase != PhasePlay) {
		return nil, errors.New("hearts: bad game")
	}
	return g, nil
}

// Play is a card played to a trick.
type Play struct {
	Seat int        `json:"seat"`
	Card cards.Card `json:"card"`
}

// Game is a game in progress, hands and all; players see only a View.
type Game struct {
	Target int `json:"target"`
	// Deal counts the hands dealt before this one; it sets which way
	// cards are passed.
	Deal  int                   `json:"deal"`
	Phase string                `json:"phase"`
	Hands [players][]cards.Card `json:"hands"`
	// Passing holds the cards each player has chosen to pass, until all
	// have chosen and they change hands.
	Passing [players][]cards.Card `json:"passing"`
	// Received holds the cards passed to each player this hand.
	Received  [players][]cards.Card `json:"received"`
	Trick     []Play                `json:"trick"`
	LastTrick []Play                `json:"lastTrick"`
	Turn      int                   `json:"turn"`
	Tricks    int                   `json:"tricks"` // tricks played this hand
	Broken    bool                  `json:"broken"` // a heart has been played this hand
	Taken     [players]int          `json:"taken"`  // points taken this hand
	Scores    [players]int          `json:"scores"`
	// History holds the points each finished hand cost.
	History [][players]int `json:"history"`
	Over    bool           `json:"over"`
}

// passOffset is how many seats along each player passes to this hand:
// left, right, across, or 0 to keep their cards.
func (g *Game) passOffset() int { return [...]int{1, 3, 2, 0}[g.Deal%4] }

// deal shuffles and deals a new hand.
func (g *Game) deal(rng *rand.Rand) {
	deck := cards.Shuffled(rng)
	for i := range players {
		g.Hands[i] = deck[i*13 : (i+1)*13 : (i+1)*13]
		cards.Sort(g.Hands[i])
	}
	g.Passing, g.Received = [players][]cards.Card{}, [players][]cards.Card{}
	g.Trick, g.Tricks, g.Broken, g.Taken = nil, 0, false, [players]int{}
	g.Phase = PhasePass
	if g.passOffset() == 0 {
		g.startPlay()
	}
}

// startPlay begins the tricks: whoever holds the two of clubs leads it.
func (g *Game) startPlay() {
	g.Phase = PhasePlay
	for i, h := range g.Hands {
		if slices.Contains(h, twoOfClubs) {
			g.Turn = i
		}
	}
}

func (g *Game) ToMove() []int {
	switch {
	case g.Over:
		return nil
	case g.Phase == PhasePass:
		var out []int
		for i := range players {
			if g.Passing[i] == nil {
				out = append(out, i)
			}
		}
		return out
	default:
		return []int{g.Turn}
	}
}

func (g *Game) Legal(seat int) []string {
	switch {
	case g.Over:
		return nil
	case g.Phase == PhasePass:
		if g.Passing[seat] != nil {
			return nil
		}
		return passes(g.Hands[seat])
	case seat != g.Turn:
		return nil
	default:
		return cards.Strings(g.playable(seat))
	}
}

// passes lists every choice of three cards from a sorted hand, each
// written in hand order.
func passes(hand []cards.Card) []string {
	var out []string
	for i := range hand {
		for j := i + 1; j < len(hand); j++ {
			for k := j + 1; k < len(hand); k++ {
				out = append(out, hand[i].String()+","+hand[j].String()+","+hand[k].String())
			}
		}
	}
	return out
}

// playable lists the cards seat may play to the trick. The two of clubs
// leads the first trick, and nobody may throw points on it unless they
// hold nothing else; players follow suit if they can; and hearts can't be
// led until one has been played, unless the leader holds only hearts.
func (g *Game) playable(seat int) []cards.Card {
	hand := g.Hands[seat]
	only := func(keep func(cards.Card) bool) []cards.Card {
		if some := slices.DeleteFunc(slices.Clone(hand), func(c cards.Card) bool { return !keep(c) }); len(some) > 0 {
			return some
		}
		return hand
	}
	if len(g.Trick) == 0 {
		if g.Tricks == 0 {
			return []cards.Card{twoOfClubs}
		}
		if !g.Broken {
			return only(func(c cards.Card) bool { return c.Suit != cards.Hearts })
		}
		return hand
	}
	led := g.Trick[0].Card.Suit
	follow := only(func(c cards.Card) bool { return c.Suit == led })
	if follow[0].Suit == led || g.Tricks > 0 {
		return follow
	}
	return only(func(c cards.Card) bool { return points(c) == 0 })
}

func points(c cards.Card) int {
	switch {
	case c.Suit == cards.Hearts:
		return 1
	case c == queenOfSpades:
		return 13
	}
	return 0
}

func (g *Game) Apply(seat int, move string, rng *rand.Rand) error {
	if !slices.Contains(g.Legal(seat), move) {
		return game.ErrIllegal
	}
	if g.Phase == PhasePass {
		g.pass(seat, move)
		return nil
	}

	c, _ := cards.Parse(move)
	g.Hands[seat], _ = cards.Remove(g.Hands[seat], c)
	g.Trick = append(g.Trick, Play{Seat: seat, Card: c})
	g.Broken = g.Broken || c.Suit == cards.Hearts
	if len(g.Trick) < players {
		g.Turn = (seat + 1) % players
		return nil
	}

	// The highest card of the suit led takes the trick and leads next.
	win := g.Trick[0]
	taken := 0
	for _, p := range g.Trick {
		if p.Card.Suit == win.Card.Suit && p.Card.Rank > win.Card.Rank {
			win = p
		}
		taken += points(p.Card)
	}
	g.Taken[win.Seat] += taken
	g.LastTrick, g.Trick = g.Trick, nil
	g.Turn = win.Seat
	if g.Tricks++; g.Tricks == 13 {
		g.endHand(rng)
	}
	return nil
}

// pass sets aside seat's chosen cards. Once everyone has chosen, the
// cards change hands and play begins.
func (g *Game) pass(seat int, move string) {
	for _, s := range strings.Split(move, ",") {
		c, _ := cards.Parse(s)
		g.Hands[seat], _ = cards.Remove(g.Hands[seat], c)
		g.Passing[seat] = append(g.Passing[seat], c)
	}
	if slices.ContainsFunc(g.Passing[:], func(p []cards.Card) bool { return p == nil }) {
		return
	}
	for i, p := range g.Passing {
		to := (i + g.passOffset()) % players
		g.Hands[to] = append(g.Hands[to], p...)
		g.Received[to] = p
	}
	for i := range players {
		cards.Sort(g.Hands[i])
	}
	g.Passing = [players][]cards.Card{}
	g.startPlay()
}

// endHand scores a finished hand, then ends the game or deals again.
func (g *Game) endHand(rng *rand.Rand) {
	cost := g.Taken
	if moon := slices.Index(cost[:], moonPoints); moon >= 0 {
		for i := range cost {
			cost[i] = moonPoints
		}
		cost[moon] = 0
	}
	for i := range players {
		g.Scores[i] += cost[i]
	}
	g.History = append(g.History, cost)
	if slices.Max(g.Scores[:]) >= g.Target {
		g.Over = true
		return
	}
	g.Deal++
	g.deal(rng)
}

// PublicMove hides which cards a player passed.
func (g *Game) PublicMove(_ int, move string) string {
	if strings.Contains(move, ",") {
		return "pass"
	}
	return move
}

// View is what one player sees: their own hand and passed cards, and
// what is on the table.
type View struct {
	Hand   []cards.Card `json:"hand"`
	Counts [players]int `json:"counts"`
	Phase  string       `json:"phase"`
	// PassTo is the seat this player passes to this hand, or -1 when
	// nobody passes.
	PassTo int `json:"passTo"`
	// Passed says who has chosen their cards to pass.
	Passed    [players]bool  `json:"passed"`
	Passing   []cards.Card   `json:"passing,omitempty"`
	Received  []cards.Card   `json:"received,omitempty"`
	Trick     []Play         `json:"trick"`
	LastTrick []Play         `json:"lastTrick,omitempty"`
	Turn      int            `json:"turn"`
	Broken    bool           `json:"broken"`
	Taken     [players]int   `json:"taken"`
	Scores    [players]int   `json:"scores"`
	History   [][players]int `json:"history"`
	Target    int            `json:"target"`
}

func (g *Game) View(seat int) any {
	v := View{
		Hand:      g.Hands[seat],
		Phase:     g.Phase,
		PassTo:    -1,
		Passing:   g.Passing[seat],
		Received:  g.Received[seat],
		Trick:     g.Trick,
		LastTrick: g.LastTrick,
		Turn:      g.Turn,
		Broken:    g.Broken,
		Taken:     g.Taken,
		Scores:    g.Scores,
		History:   g.History,
		Target:    g.Target,
	}
	if off := g.passOffset(); off != 0 {
		v.PassTo = (seat + off) % players
	}
	for i := range players {
		v.Counts[i] = len(g.Hands[i])
		v.Passed[i] = g.Passing[i] != nil
	}
	if v.Trick == nil {
		v.Trick = []Play{}
	}
	if v.History == nil {
		v.History = [][players]int{}
	}
	return v
}

// Standing is the seat's points so far, this hand's included, as a
// negative: in Hearts the fewest points are best.
func (g *Game) Standing(seat int) int { return -(g.Scores[seat] + g.Taken[seat]) }

func (g *Game) Result() *game.Result {
	if !g.Over {
		return nil
	}
	low := slices.Min(g.Scores[:])
	res := &game.Result{Winners: []int{}, Scores: slices.Clone(g.Scores[:]), Reason: "finished"}
	for i, s := range g.Scores {
		if s == low {
			res.Winners = append(res.Winners, i)
		}
	}
	return res
}

// The bot ---------------------------------------------------------------------

// BotMove plays from its own hand and what is on the table, without
// counting cards. It passes its most dangerous cards, ducks tricks where
// it can, and gets rid of the queen of spades and high hearts when it
// can't follow suit.
func (Engine) BotMove(gg game.Game, seat int, _ *rand.Rand) string {
	g := gg.(*Game)
	if g.Phase == PhasePass {
		pass := g.botPass(seat)
		cards.Sort(pass)
		return strings.Join(cards.Strings(pass), ",")
	}
	return g.botPlay(seat).String()
}

// botPass picks the three cards it least wants: the queen of spades and
// the spades above her, high hearts, and high cards in short suits.
func (g *Game) botPass(seat int) []cards.Card {
	hand := g.Hands[seat]
	var length [4]int
	for _, c := range hand {
		length[c.Suit]++
	}
	danger := func(c cards.Card) int {
		d := int(c.Rank)
		switch {
		case c == queenOfSpades:
			d += 100
		case c.Suit == cards.Spades && c.Rank > cards.Queen:
			d += 80
		case c.Suit == cards.Hearts:
			d += 10
		case length[c.Suit] <= 2:
			d += 5 // help empty the suit
		}
		return d
	}
	byDanger := slices.Clone(hand)
	slices.SortStableFunc(byDanger, func(a, b cards.Card) int { return danger(b) - danger(a) })
	return byDanger[:passCount]
}

func (g *Game) botPlay(seat int) cards.Card {
	legal := g.playable(seat)
	if len(legal) == 1 {
		return legal[0]
	}
	lowest := func(cs []cards.Card) cards.Card {
		return slices.MinFunc(cs, func(a, b cards.Card) int { return int(a.Rank) - int(b.Rank) })
	}
	highest := func(cs []cards.Card) cards.Card {
		return slices.MaxFunc(cs, func(a, b cards.Card) int { return int(a.Rank) - int(b.Rank) })
	}
	notQueen := func(cs []cards.Card) []cards.Card {
		if rest := slices.DeleteFunc(slices.Clone(cs), func(c cards.Card) bool { return c == queenOfSpades }); len(rest) > 0 {
			return rest
		}
		return cs
	}

	if len(g.Trick) == 0 {
		return lowest(notQueen(legal))
	}
	led := g.Trick[0].Card.Suit
	if legal[0].Suit != led {
		// Void in the suit led: throw away the worst card.
		for _, worst := range []cards.Card{queenOfSpades, {Rank: cards.Ace, Suit: cards.Spades}, {Rank: cards.King, Suit: cards.Spades}} {
			if slices.Contains(legal, worst) {
				return worst
			}
		}
		if hearts := slices.DeleteFunc(slices.Clone(legal), func(c cards.Card) bool { return c.Suit != cards.Hearts }); len(hearts) > 0 {
			return highest(hearts)
		}
		return highest(legal)
	}

	winning := g.Trick[0].Card
	for _, p := range g.Trick {
		if p.Card.Suit == led && p.Card.Rank > winning.Rank {
			winning = p.Card
		}
	}
	if under := slices.DeleteFunc(slices.Clone(legal), func(c cards.Card) bool { return c.Rank > winning.Rank }); len(under) > 0 {
		return highest(under) // duck as high as it safely can
	}
	if len(g.Trick) == players-1 {
		return highest(notQueen(legal)) // it takes the trick anyway
	}
	return lowest(notQueen(legal))
}
