// Package yacht implements Yacht, the five-dice game: on each turn a
// player rolls up to three times, keeping any dice between rolls, then
// scores the dice in one of thirteen boxes. After thirteen rounds the
// highest total wins.
//
// Moves are "roll" to roll every die, "roll:024" to keep the dice in
// positions 0, 2 and 4 and roll the rest, and "score:full-house" to score
// the dice in a box.
package yacht

import (
	"encoding/json"
	"errors"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"

	"github.com/khushmeeet/nightlight/server/internal/game"
)

// Box is one of the thirteen scoring boxes on a score card.
type Box int

const (
	Ones Box = iota
	Twos
	Threes
	Fours
	Fives
	Sixes
	ThreeKind
	FourKind
	FullHouse
	SmallStraight
	LargeStraight
	Yacht
	Chance
	numBoxes
)

var boxNames = [numBoxes]string{
	"ones", "twos", "threes", "fours", "fives", "sixes",
	"three-kind", "four-kind", "full-house", "small-straight", "large-straight", "yacht", "chance",
}

func (b Box) String() string { return boxNames[b] }

// upper reports whether b is one of the six number boxes.
func (b Box) upper() bool { return b <= Sixes }

const (
	numDice    = 5
	maxRolls   = 3
	bonusAt    = 63 // the upper boxes earn the bonus at this total
	upperBonus = 35
	yachtBonus = 100
)

// Engine is the Yacht rules engine.
type Engine struct{}

func (Engine) Info() game.Info {
	return game.Info{
		ID:         "yacht",
		Name:       "Yacht",
		Kind:       "Dice",
		MinPlayers: 1,
		MaxPlayers: 6,
		Options:    []game.Option{},
		Bots:       true,
	}
}

func (Engine) New(players int, _ game.Options, _ *rand.Rand) (game.Game, error) {
	if players < 1 || players > 6 {
		return nil, errors.New("yacht: needs one to six players")
	}
	g := &Game{Cards: make([]Card, players)}
	for i := range g.Cards {
		g.Cards[i] = newCard()
	}
	return g, nil
}

func (Engine) Load(data []byte) (game.Game, error) {
	g := new(Game)
	if err := json.Unmarshal(data, g); err != nil {
		return nil, err
	}
	if len(g.Cards) == 0 {
		return nil, errors.New("yacht: no players")
	}
	return g, nil
}

// Card is one player's score card.
type Card struct {
	// Boxes holds each box's score, or -1 while it is open.
	Boxes [numBoxes]int `json:"boxes"`
	// Yachts counts the bonus yachts rolled after a scored Yacht box.
	Yachts int `json:"yachts"`
}

func newCard() Card {
	var c Card
	for i := range c.Boxes {
		c.Boxes[i] = -1
	}
	return c
}

func (c *Card) open(b Box) bool { return c.Boxes[b] < 0 }

func (c *Card) full() bool { return !slices.Contains(c.Boxes[:], -1) }

func (c *Card) upperTotal() int {
	total := 0
	for b := Ones; b <= Sixes; b++ {
		total += max(c.Boxes[b], 0)
	}
	return total
}

func (c *Card) bonus() int {
	if c.upperTotal() >= bonusAt {
		return upperBonus
	}
	return 0
}

func (c *Card) total() int {
	total := c.bonus() + c.Yachts*yachtBonus
	for _, s := range c.Boxes {
		total += max(s, 0)
	}
	return total
}

// Game is a game in progress. Nothing is hidden.
type Game struct {
	Cards []Card `json:"cards"`
	Turn  int    `json:"turn"`
	// Dice are the dice in play, 1 to 6, or all 0 before a turn's first
	// roll.
	Dice  [numDice]int `json:"dice"`
	Rolls int          `json:"rolls"` // rolls taken this turn
	Over  bool         `json:"over"`
	// Gone marks players who left; their turns are skipped and their
	// cards don't count.
	Gone []bool `json:"gone,omitempty"`
}

func (g *Game) gone(seat int) bool { return seat < len(g.Gone) && g.Gone[seat] }

// done reports whether every player still in has filled their card.
func (g *Game) done() bool {
	for i := range g.Cards {
		if !g.gone(i) && !g.Cards[i].full() {
			return false
		}
	}
	return true
}

// pass gives the dice to the next player still in.
func (g *Game) pass() {
	g.Dice, g.Rolls = [numDice]int{}, 0
	for {
		g.Turn = (g.Turn + 1) % len(g.Cards)
		if !g.gone(g.Turn) {
			return
		}
	}
}

// Drop takes seat out: its turns are skipped and its card no longer
// counts. The last player left wins.
func (g *Game) Drop(seat int, _ *rand.Rand) *game.Result {
	if g.Over || g.gone(seat) {
		return g.Result()
	}
	if g.Gone == nil {
		g.Gone = make([]bool, len(g.Cards))
	}
	g.Gone[seat] = true
	left := 0
	for i := range g.Cards {
		if !g.gone(i) {
			left++
		}
	}
	if left == 1 || g.done() {
		g.Over = true
		return g.Result()
	}
	if g.Turn == seat {
		g.pass()
	}
	return nil
}

func (g *Game) ToMove() []int {
	if g.Over {
		return nil
	}
	return []int{g.Turn}
}

// Legal lists "roll" and the ways to keep some dice while rolls are left,
// and the boxes the dice may be scored in once they have been rolled.
func (g *Game) Legal(seat int) []string {
	if g.Over || seat != g.Turn {
		return nil
	}
	var moves []string
	if g.Rolls < maxRolls {
		moves = append(moves, "roll")
	}
	if g.Rolls == 0 {
		return moves
	}
	if g.Rolls < maxRolls {
		// Every set of dice to keep but none and all.
		for keep := 1; keep < 1<<numDice-1; keep++ {
			moves = append(moves, "roll:"+keepString(keep))
		}
	}
	for _, b := range g.scorable() {
		moves = append(moves, "score:"+b.String())
	}
	return moves
}

func (g *Game) Apply(seat int, move string, rng *rand.Rand) error {
	if !slices.Contains(g.Legal(seat), move) {
		return game.ErrIllegal
	}
	verb, arg, _ := strings.Cut(move, ":")
	if verb == "roll" {
		keep := parseKeep(arg)
		for i := range g.Dice {
			if keep&(1<<i) == 0 {
				g.Dice[i] = 1 + rng.IntN(6)
			}
		}
		g.Rolls++
		return nil
	}

	box := Box(slices.Index(boxNames[:], arg))
	card := &g.Cards[seat]
	if isYacht(g.Dice) && card.Boxes[Yacht] == 50 {
		card.Yachts++
	}
	card.Boxes[box] = g.score(box)
	g.pass()
	g.Over = g.done()
	return nil
}

// scorable lists the boxes the dice may go in. A yacht rolled once the
// Yacht box is used is a joker: it must go in its number's box if that is
// open, and otherwise in any open lower box, where it scores as a full
// house or a straight too.
func (g *Game) scorable() []Box {
	card := &g.Cards[g.Turn]
	var open []Box
	for b := range numBoxes {
		if card.open(b) {
			open = append(open, b)
		}
	}
	if !g.joker() {
		return open
	}
	if number := Box(g.Dice[0] - 1); card.open(number) {
		return []Box{number}
	}
	if lower := slices.DeleteFunc(slices.Clone(open), Box.upper); len(lower) > 0 {
		return lower
	}
	return open
}

func (g *Game) joker() bool {
	return isYacht(g.Dice) && !g.Cards[g.Turn].open(Yacht)
}

// score is what the dice score in box b for the player to move.
func (g *Game) score(b Box) int {
	return boxScore(b, g.Dice, g.joker())
}

// boxScore is what dice score in box b. With joker set, a yacht scores in
// full in the full house and straight boxes.
func boxScore(b Box, dice [numDice]int, joker bool) int {
	var counts [7]int
	sum := 0
	for _, d := range dice {
		counts[d]++
		sum += d
	}
	most := slices.Max(counts[1:])
	switch b {
	case ThreeKind:
		if most >= 3 {
			return sum
		}
	case FourKind:
		if most >= 4 {
			return sum
		}
	case FullHouse:
		if joker || slices.Contains(counts[:], 3) && slices.Contains(counts[:], 2) {
			return 25
		}
	case SmallStraight:
		if joker || run(counts) >= 4 {
			return 30
		}
	case LargeStraight:
		if joker || run(counts) == 5 {
			return 40
		}
	case Yacht:
		if most == numDice {
			return 50
		}
	case Chance:
		return sum
	default: // the number boxes
		face := int(b) + 1
		return face * counts[face]
	}
	return 0
}

// run is the length of the longest run of consecutive faces.
func run(counts [7]int) int {
	best, n := 0, 0
	for face := 1; face <= 6; face++ {
		if counts[face] > 0 {
			n++
			best = max(best, n)
		} else {
			n = 0
		}
	}
	return best
}

func isYacht(dice [numDice]int) bool {
	return dice[0] != 0 && slices.Max(dice[:]) == slices.Min(dice[:])
}

// keepString writes a set of dice positions, such as "024".
func keepString(keep int) string {
	var sb strings.Builder
	for i := range numDice {
		if keep&(1<<i) != 0 {
			sb.WriteString(strconv.Itoa(i))
		}
	}
	return sb.String()
}

// parseKeep reads the positions in a legal move's keep string.
func parseKeep(s string) int {
	keep := 0
	for _, r := range s {
		keep |= 1 << (r - '0')
	}
	return keep
}

// View is what every player sees.
type View struct {
	Turn  int          `json:"turn"`
	Dice  [numDice]int `json:"dice"`
	Rolls int          `json:"rolls"`
	Cards []CardView   `json:"cards"`
	// Scores says what the dice would score in each box they may go in,
	// once they have been rolled.
	Scores map[string]int `json:"scores,omitempty"`
}

// CardView is a score card with its totals.
type CardView struct {
	// Boxes holds each used box's score, by name.
	Boxes      map[string]int `json:"boxes"`
	Upper      int            `json:"upper"`
	Bonus      int            `json:"bonus"`
	YachtBonus int            `json:"yachtBonus"`
	Total      int            `json:"total"`
}

func (g *Game) View(int) any {
	v := View{Turn: g.Turn, Dice: g.Dice, Rolls: g.Rolls, Cards: make([]CardView, len(g.Cards))}
	for i := range g.Cards {
		c := &g.Cards[i]
		cv := CardView{Boxes: map[string]int{}, Upper: c.upperTotal(), Bonus: c.bonus(), YachtBonus: c.Yachts * yachtBonus, Total: c.total()}
		for b, s := range c.Boxes {
			if s >= 0 {
				cv.Boxes[Box(b).String()] = s
			}
		}
		v.Cards[i] = cv
	}
	if !g.Over && g.Rolls > 0 {
		v.Scores = map[string]int{}
		for _, b := range g.scorable() {
			v.Scores[b.String()] = g.score(b)
		}
	}
	return v
}

func (g *Game) Result() *game.Result {
	if !g.Over {
		return nil
	}
	res := &game.Result{Winners: []int{}, Scores: make([]int, len(g.Cards)), Reason: "finished"}
	for i := range g.Cards {
		res.Scores[i] = g.Cards[i].total()
	}
	best := -1
	for i, s := range res.Scores {
		if !g.gone(i) {
			best = max(best, s)
		}
	}
	for i, s := range res.Scores {
		if !g.gone(i) && s == best {
			res.Winners = append(res.Winners, i)
		}
	}
	return res
}

// The bot ---------------------------------------------------------------------

// par is roughly what a box is worth when used well; the bot scores a box
// by how far the dice beat its par, so it saves good boxes and spends the
// cheap ones on bad rolls.
var par = [numBoxes]float64{
	Ones: 1, Twos: 3, Threes: 6, Fours: 8, Fives: 10, Sixes: 12,
	ThreeKind: 20, FourKind: 12, FullHouse: 20, SmallStraight: 26, LargeStraight: 26, Yacht: 12, Chance: 22,
}

// BotMove rolls, then keeps whichever dice give the best expected box
// after one more roll, and scores the best box once rolling no longer
// promises more.
func (Engine) BotMove(gg game.Game, seat int, _ *rand.Rand) string {
	g := gg.(*Game)
	if g.Rolls == 0 {
		return "roll"
	}
	box, now := g.bestBox(g.Dice)
	if g.Rolls == maxRolls {
		return "score:" + box.String()
	}

	// The best box depends only on which faces show, and five dice show
	// one of 252 sets of faces, so each set is worked out once.
	values := make(map[[numDice]int]float64, 252)
	value := func(dice [numDice]int) float64 {
		slices.Sort(dice[:])
		v, ok := values[dice]
		if !ok {
			_, v = g.bestBox(dice)
			values[dice] = v
		}
		return v
	}
	bestKeep, bestValue := -1, now
	for keep := range 1<<numDice - 1 {
		if v := g.expected(keep, value); v > bestValue+0.01 {
			bestKeep, bestValue = keep, v
		}
	}
	switch bestKeep {
	case -1:
		return "score:" + box.String()
	case 0:
		return "roll"
	default:
		return "roll:" + keepString(bestKeep)
	}
}

// bestBox is the open box the bot would score dice in, and how good that
// is compared with the box's par.
func (g *Game) bestBox(dice [numDice]int) (Box, float64) {
	h := *g
	h.Dice = dice
	card := &g.Cards[g.Turn]
	best, bestValue := Box(-1), 0.0
	for _, b := range h.scorable() {
		s := float64(h.score(b))
		v := s - par[b]
		if b.upper() {
			// Count progress towards the upper bonus, which needs three of
			// each number.
			v += s - 3*float64(b+1)
		}
		if isYacht(dice) && card.Boxes[Yacht] == 50 {
			v += yachtBonus
		}
		if best < 0 || v > bestValue {
			best, bestValue = b, v
		}
	}
	return best, bestValue
}

// expected is the average value of the best box after keeping the dice in
// keep and rolling the rest once more.
func (g *Game) expected(keep int, value func([numDice]int) float64) float64 {
	var free []int
	for i := range numDice {
		if keep&(1<<i) == 0 {
			free = append(free, i)
		}
	}
	outcomes := 1
	for range free {
		outcomes *= 6
	}
	total := 0.0
	dice := g.Dice
	for n := range outcomes {
		for _, i := range free {
			dice[i] = 1 + n%6
			n /= 6
		}
		total += value(dice)
	}
	return total / float64(outcomes)
}
