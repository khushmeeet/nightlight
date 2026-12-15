// Package backgammon implements Backgammon for two players, played as a
// match to a set number of points with the doubling cube.
//
// Each player moves fifteen checkers round the board toward their home
// board and then bears them off; the first to bear off all fifteen wins
// the game. A win is worth the cube's value, twice that for a gammon (the
// loser bore off nothing) and three times for a backgammon (the loser
// also still has a checker on the bar or in the winner's home board).
// Before rolling, a player who holds the cube, or anyone while it is in
// the middle, may double; the other player takes, and owns the cube, or
// drops and loses the game at the old value. The game after a player
// first comes within a point of the match is played without the cube
// (the Crawford rule).
//
// Points are numbered from each player's own side: they move from their
// 24-point toward their 1-point. Moves are:
//
//	roll        roll the dice
//	double      offer to double the cube, before rolling
//	take, drop  answer a double
//	13/8        move a checker from the 13-point to the 8-point
//	bar/22      enter a checker from the bar
//	3/off:5     bear off from the 3-point with the 5
//	undo        take back this turn's checker moves so far
//
// A checker move uses one die; a turn plays as many of the dice as the
// position allows, and the larger one if only one can be played. The
// turn passes when the dice are used up or none can be played.
package backgammon

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"

	"github.com/khushmeeet/nightlight/server/internal/game"
)

const (
	points   = 24
	checkers = 15
	bar      = 24 // the bar, as a point to move from
	maxCube  = 64
)

// Phases of a turn.
const (
	PhaseRoll   = "roll"   // the player may double, then rolls
	PhaseDecide = "decide" // the other player answers a double
	PhaseMove   = "move"   // the player moves checkers
)

// Engine is the Backgammon rules engine.
type Engine struct{}

func (Engine) Info() game.Info {
	return game.Info{
		ID:         "backgammon",
		Name:       "Backgammon",
		Kind:       "Board, dice",
		MinPlayers: 2,
		MaxPlayers: 2,
		Options: []game.Option{
			{
				Key:   "match",
				Label: "Match",
				Choices: []game.Choice{
					{Value: "1", Label: "One game"},
					{Value: "3", Label: "3 points"},
					{Value: "5", Label: "5 points"},
					{Value: "7", Label: "7 points"},
				},
				Default: "5",
			},
			{
				Key:     "cube",
				Label:   "Doubling cube",
				Choices: []game.Choice{{Value: "on", Label: "On"}, {Value: "off", Label: "Off"}},
				Default: "on",
			},
		},
		Bots: true,
	}
}

func (Engine) New(players int, opts game.Options, rng *rand.Rand) (game.Game, error) {
	if players != 2 {
		return nil, errors.New("backgammon: needs two players")
	}
	match, err := strconv.Atoi(opts["match"])
	if err != nil || match < 1 {
		return nil, errors.New("backgammon: bad match length")
	}
	g := &Game{Match: match, Cube: opts["cube"] != "off"}
	g.startGame(rng)
	return g, nil
}

func (Engine) Load(data []byte) (game.Game, error) {
	g := new(Game)
	if err := json.Unmarshal(data, g); err != nil {
		return nil, err
	}
	if g.Match < 1 || g.CubeValue < 1 {
		return nil, errors.New("backgammon: bad game")
	}
	return g, nil
}

// Position is where the checkers are. Board counts the checkers on each
// point by seat 0's numbering (index 0 is seat 0's 1-point): positive for
// seat 0's, negative for seat 1's.
type Position struct {
	Board [points]int `json:"board"`
	Bar   [2]int      `json:"bar"`
	Off   [2]int      `json:"off"`
}

func startPosition() Position {
	var p Position
	for _, c := range []struct{ pt, n int }{{24, 2}, {13, 5}, {8, 3}, {6, 5}} {
		p.Board[c.pt-1] = c.n
		p.Board[points-c.pt] = -c.n
	}
	return p
}

// abs is the board index of seat's point r, counted from 0 for its
// 1-point.
func abs(seat, r int) int {
	if seat == 0 {
		return r
	}
	return points - 1 - r
}

func sign(seat int) int { return 1 - 2*seat }

// count is how many of seat's checkers are on its point r.
func (p *Position) count(seat, r int) int { return max(0, sign(seat)*p.Board[abs(seat, r)]) }

// blocked reports whether the other player holds seat's point r.
func (p *Position) blocked(seat, r int) bool { return p.count(1-seat, points-1-r) >= 2 }

// Pips is how far seat's checkers have to go in all.
func (p *Position) Pips(seat int) int {
	total := p.Bar[seat] * 25
	for r := range points {
		total += p.count(seat, r) * (r + 1)
	}
	return total
}

// home reports whether all seat's checkers are in its home board or off.
func (p *Position) home(seat int) bool {
	if p.Bar[seat] > 0 {
		return false
	}
	for r := 6; r < points; r++ {
		if p.count(seat, r) > 0 {
			return false
		}
	}
	return true
}

// Step is one checker moved with one die. From is the point counted from
// 0 for the mover's 1-point, or bar.
type Step struct {
	From int `json:"from"`
	Die  int `json:"die"`
}

func (s Step) to() int {
	if s.From == bar {
		return points - s.Die
	}
	return s.From - s.Die
}

// String writes the step as the mover numbers the points.
func (s Step) String() string {
	from := "bar"
	if s.From != bar {
		from = strconv.Itoa(s.From + 1)
	}
	if t := s.to(); t >= 0 {
		return fmt.Sprintf("%s/%d", from, t+1)
	}
	return fmt.Sprintf("%s/off:%d", from, s.Die)
}

func parseStep(m string) (Step, bool) {
	from, to, ok := strings.Cut(m, "/")
	if !ok {
		return Step{}, false
	}
	var s Step
	if from == "bar" {
		s.From = bar
	} else {
		n, err := strconv.Atoi(from)
		if err != nil || n < 1 || n > points {
			return Step{}, false
		}
		s.From = n - 1
	}
	if die, ok := strings.CutPrefix(to, "off:"); ok {
		d, err := strconv.Atoi(die)
		if err != nil {
			return Step{}, false
		}
		s.Die = d
		return s, s.to() < 0
	}
	n, err := strconv.Atoi(to)
	if err != nil {
		return Step{}, false
	}
	start := s.From
	if s.From == bar {
		start = points
	}
	s.Die = start - (n - 1)
	return s, s.Die >= 1 && s.Die <= 6
}

// can reports whether seat may make step.
func (p *Position) can(seat int, s Step) bool {
	if p.Bar[seat] > 0 {
		if s.From != bar {
			return false
		}
	} else if s.From == bar || p.count(seat, s.From) == 0 {
		return false
	}
	t := s.to()
	if t >= 0 {
		return !p.blocked(seat, t)
	}
	if !p.home(seat) {
		return false
	}
	if t == -1 {
		return true
	}
	// A larger die bears off from the highest point only.
	for r := s.From + 1; r < 6; r++ {
		if p.count(seat, r) > 0 {
			return false
		}
	}
	return true
}

// step makes a move already known to be possible, hitting a lone
// checker in the way.
func (p *Position) step(seat int, s Step) {
	sg := sign(seat)
	if s.From == bar {
		p.Bar[seat]--
	} else {
		p.Board[abs(seat, s.From)] -= sg
	}
	t := s.to()
	if t < 0 {
		p.Off[seat]++
		return
	}
	i := abs(seat, t)
	if p.Board[i] == -sg {
		p.Board[i] = 0
		p.Bar[1-seat]++
	}
	p.Board[i] += sg
}

// steps lists the single moves seat could make with any of dice, ignoring
// how many dice the rest of the turn could use.
func (p *Position) steps(seat int, dice []int) []Step {
	var out []Step
	for _, d := range distinct(dice) {
		for from := bar; from >= 0; from-- {
			if s := (Step{from, d}); p.can(seat, s) {
				out = append(out, s)
			}
		}
	}
	return out
}

func distinct(dice []int) []int {
	out := slices.Clone(dice)
	slices.Sort(out)
	slices.Reverse(out)
	return slices.Compact(out)
}

func without(dice []int, d int) []int {
	i := slices.Index(dice, d)
	return slices.Delete(slices.Clone(dice), i, i+1)
}

// searchKey identifies a position with dice left to play.
type searchKey struct {
	pos  Position
	dice [4]int
}

func keyOf(p Position, dice []int) searchKey {
	k := searchKey{pos: p}
	sorted := slices.Clone(dice)
	slices.Sort(sorted)
	copy(k.dice[:], sorted)
	return k
}

// search finds how many of the dice can still be played, remembering
// each position it has seen.
type search struct {
	seat  int
	depth map[searchKey]int
}

func (s *search) most(p Position, dice []int) int {
	if len(dice) == 0 {
		return 0
	}
	k := keyOf(p, dice)
	if d, ok := s.depth[k]; ok {
		return d
	}
	best := 0
	for _, st := range p.steps(s.seat, dice) {
		next := p
		next.step(s.seat, st)
		best = max(best, 1+s.most(next, without(dice, st.Die)))
		if best == len(dice) {
			break
		}
	}
	s.depth[k] = best
	return best
}

// legalSteps lists the moves seat may make now: those that start a way
// of playing as many dice as possible, using the larger die when only one
// of two different dice can be played.
func legalSteps(p Position, seat int, dice []int) []Step {
	s := &search{seat: seat, depth: map[searchKey]int{}}
	most := s.most(p, dice)
	if most == 0 {
		return nil
	}
	var out []Step
	for _, st := range p.steps(seat, dice) {
		next := p
		next.step(seat, st)
		if 1+s.most(next, without(dice, st.Die)) == most {
			out = append(out, st)
		}
	}
	if most == 1 && len(dice) == 2 && dice[0] != dice[1] {
		big := max(dice[0], dice[1])
		if slices.ContainsFunc(out, func(st Step) bool { return st.Die == big }) {
			out = slices.DeleteFunc(out, func(st Step) bool { return st.Die != big })
		}
	}
	return out
}

// GameRecord is how one game of the match ended.
type GameRecord struct {
	Winner int `json:"winner"`
	Points int `json:"points"`
	// Kind is "single", "gammon", "backgammon" or "dropped".
	Kind string `json:"kind"`
}

// Turn is one player's turn as the other may see it afterwards.
type Turn struct {
	Seat  int      `json:"seat"`
	Roll  [2]int   `json:"roll"`
	Moves []string `json:"moves"`
}

// Game is a match in progress.
type Game struct {
	Match int    `json:"match"`
	Cube  bool   `json:"cube"` // the doubling cube is in play
	Score [2]int `json:"score"`
	// Crawford is true for the game after a player first reaches one
	// point short of the match; CrawfordDone once it has been played.
	Crawford     bool `json:"crawford"`
	CrawfordDone bool `json:"crawfordDone"`
	CubeValue    int  `json:"cubeValue"`
	CubeOwner    int  `json:"cubeOwner"` // -1 while in the middle
	Position
	Turn  int    `json:"turn"`
	Phase string `json:"phase"`
	// Opening is the first roll of the game: one die each.
	Opening [2]int `json:"opening"`
	Roll    [2]int `json:"roll"`
	Dice    []int  `json:"dice"` // dice still to play
	// TurnStart is the position before this turn's moves, for undo.
	TurnStart Position     `json:"turnStart"`
	Moves     []string     `json:"moves"` // this turn's moves so far
	Last      *Turn        `json:"last,omitempty"`
	Games     []GameRecord `json:"games"`
	Over      bool         `json:"over"`
}

// startGame sets up the board and makes the opening roll: one die each,
// rolled again on a tie, and the higher plays both.
func (g *Game) startGame(rng *rand.Rand) {
	g.Position = startPosition()
	g.CubeValue, g.CubeOwner = 1, -1
	g.Last = nil
	for {
		g.Opening = [2]int{1 + rng.IntN(6), 1 + rng.IntN(6)}
		if g.Opening[0] != g.Opening[1] {
			break
		}
	}
	g.Turn = 0
	if g.Opening[1] > g.Opening[0] {
		g.Turn = 1
	}
	g.startMoving(g.Opening)
}

func (g *Game) startMoving(roll [2]int) {
	g.Phase = PhaseMove
	g.Roll = roll
	g.Dice = []int{roll[0], roll[1]}
	if roll[0] == roll[1] {
		g.Dice = append(g.Dice, roll[0], roll[0])
	}
	g.TurnStart = g.Position
	g.Moves = nil
	if len(legalSteps(g.Position, g.Turn, g.Dice)) == 0 {
		g.endTurn()
	}
}

func (g *Game) endTurn() {
	g.Last = &Turn{Seat: g.Turn, Roll: g.Roll, Moves: slices.Clone(g.Moves)}
	if g.Last.Moves == nil {
		g.Last.Moves = []string{}
	}
	g.Turn = 1 - g.Turn
	g.Phase = PhaseRoll
	g.Dice, g.Moves = nil, nil
}

// canDouble reports whether the player to roll may offer a double.
func (g *Game) canDouble() bool {
	return g.Cube && !g.Crawford && g.CubeValue < maxCube &&
		(g.CubeOwner == -1 || g.CubeOwner == g.Turn)
}

func (g *Game) ToMove() []int {
	switch {
	case g.Over:
		return nil
	case g.Phase == PhaseDecide:
		return []int{1 - g.Turn}
	default:
		return []int{g.Turn}
	}
}

func (g *Game) Legal(seat int) []string {
	if g.Over || !slices.Contains(g.ToMove(), seat) {
		return nil
	}
	switch g.Phase {
	case PhaseRoll:
		if g.canDouble() {
			return []string{"roll", "double"}
		}
		return []string{"roll"}
	case PhaseDecide:
		return []string{"take", "drop"}
	}
	var out []string
	for _, s := range legalSteps(g.Position, seat, g.Dice) {
		out = append(out, s.String())
	}
	if len(g.Moves) > 0 {
		out = append(out, "undo")
	}
	return out
}

func (g *Game) Apply(seat int, move string, rng *rand.Rand) error {
	if !slices.Contains(g.Legal(seat), move) {
		return game.ErrIllegal
	}
	switch move {
	case "roll":
		g.startMoving([2]int{1 + rng.IntN(6), 1 + rng.IntN(6)})
	case "double":
		g.Phase = PhaseDecide
	case "take":
		g.CubeValue *= 2
		g.CubeOwner = seat
		g.Phase = PhaseRoll
	case "drop":
		g.endGame(g.Turn, g.CubeValue, "dropped", rng)
	case "undo":
		g.Position = g.TurnStart
		g.Dice = []int{g.Roll[0], g.Roll[1]}
		if g.Roll[0] == g.Roll[1] {
			g.Dice = append(g.Dice, g.Roll[0], g.Roll[0])
		}
		g.Moves = nil
	default:
		s, _ := parseStep(move)
		g.step(seat, s)
		g.Dice = without(g.Dice, s.Die)
		g.Moves = append(g.Moves, move)
		if g.Off[seat] == checkers {
			g.win(seat, rng)
			return nil
		}
		if len(legalSteps(g.Position, seat, g.Dice)) == 0 {
			g.endTurn()
		}
	}
	return nil
}

// win scores a game played out by seat.
func (g *Game) win(seat int, rng *rand.Rand) {
	loser := 1 - seat
	kind, mult := "single", 1
	if g.Off[loser] == 0 {
		kind, mult = "gammon", 2
		inHome := false
		for r := range 6 {
			// The winner's home board is the loser's 19- to 24-points.
			inHome = inHome || g.count(loser, points-1-r) > 0
		}
		if g.Bar[loser] > 0 || inHome {
			kind, mult = "backgammon", 3
		}
	}
	g.endGame(seat, g.CubeValue*mult, kind, rng)
}

// endGame adds a finished game to the match and starts the next, or
// ends the match.
func (g *Game) endGame(winner, pts int, kind string, rng *rand.Rand) {
	g.Last = nil
	g.Games = append(g.Games, GameRecord{Winner: winner, Points: pts, Kind: kind})
	before := g.Score[winner]
	g.Score[winner] += pts
	if g.Score[winner] >= g.Match {
		g.Over = true
		g.Phase = ""
		g.Dice, g.Moves = nil, nil
		return
	}
	if g.Crawford {
		g.Crawford, g.CrawfordDone = false, true
	}
	if !g.CrawfordDone && g.Cube && before < g.Match-1 && g.Score[winner] == g.Match-1 {
		g.Crawford = true
	}
	g.startGame(rng)
}

// View is the board from the viewer's side: Points[r] is their (r+1)-
// point, positive for their checkers and negative for the other's.
type View struct {
	Points    [points]int  `json:"points"`
	Bar       [2]int       `json:"bar"`
	Off       [2]int       `json:"off"`
	Pips      [2]int       `json:"pips"`
	Turn      int          `json:"turn"`
	Phase     string       `json:"phase"`
	Roll      [2]int       `json:"roll"`
	Dice      []int        `json:"dice"`
	Moves     []string     `json:"moves"`
	Opening   [2]int       `json:"opening"`
	Last      *Turn        `json:"last,omitempty"`
	Cube      bool         `json:"cube"`
	CubeValue int          `json:"cubeValue"`
	CubeOwner int          `json:"cubeOwner"`
	Crawford  bool         `json:"crawford"`
	Match     int          `json:"match"`
	Score     [2]int       `json:"score"`
	Games     []GameRecord `json:"games"`
}

func (g *Game) View(seat int) any {
	v := View{
		Bar: g.Bar, Off: g.Off, Turn: g.Turn, Phase: g.Phase, Roll: g.Roll,
		Dice: slices.Clone(g.Dice), Moves: slices.Clone(g.Moves), Opening: g.Opening, Last: g.Last,
		Cube: g.Cube, CubeValue: g.CubeValue, CubeOwner: g.CubeOwner, Crawford: g.Crawford,
		Match: g.Match, Score: g.Score, Games: g.Games,
	}
	for r := range points {
		v.Points[r] = g.count(seat, r) - g.count(1-seat, points-1-r)
	}
	v.Pips = [2]int{g.Pips(0), g.Pips(1)}
	if v.Dice == nil {
		v.Dice = []int{}
	}
	if v.Moves == nil {
		v.Moves = []string{}
	}
	if v.Games == nil {
		v.Games = []GameRecord{}
	}
	return v
}

func (g *Game) Result() *game.Result {
	if !g.Over {
		return nil
	}
	w := 0
	if g.Score[1] > g.Score[0] {
		w = 1
	}
	return &game.Result{Winners: []int{w}, Scores: g.Score[:], Reason: "finished"}
}

// The bot ---------------------------------------------------------------------

// BotMove looks at every way to play the roll and picks the one whose
// final position scores best: ahead in the race, few blots in reach of
// the other side's checkers, points made in its home board, and the
// other side's checkers on the bar. It doubles when well ahead in the
// race and drops a double when far behind.
func (Engine) BotMove(gg game.Game, seat int, _ *rand.Rand) string {
	g := gg.(*Game)
	switch g.Phase {
	case PhaseRoll:
		mine, theirs := g.Pips(seat), g.Pips(1-seat)
		if g.canDouble() && g.Bar[seat] == 0 && float64(mine) < 0.85*float64(theirs) {
			return "double"
		}
		return "roll"
	case PhaseDecide:
		// The doubler is the other seat.
		if float64(g.Pips(1-seat)) < 0.75*float64(g.Pips(seat)) {
			return "drop"
		}
		return "take"
	}

	legal := legalSteps(g.Position, seat, g.Dice)
	s := &search{seat: seat, depth: map[searchKey]int{}}
	memo := map[searchKey]float64{}
	var best func(p Position, dice []int) float64
	best = func(p Position, dice []int) float64 {
		k := keyOf(p, dice)
		if v, ok := memo[k]; ok {
			return v
		}
		most := s.most(p, dice)
		if most == 0 {
			v := evaluate(&p, seat)
			memo[k] = v
			return v
		}
		top := -1e18
		for _, st := range p.steps(seat, dice) {
			next := p
			next.step(seat, st)
			rest := without(dice, st.Die)
			if 1+s.most(next, rest) == most {
				top = max(top, best(next, rest))
			}
		}
		memo[k] = top
		return top
	}
	pick, score := legal[0], -1e18
	for _, st := range legal {
		next := g.Position
		next.step(seat, st)
		if v := best(next, without(g.Dice, st.Die)); v > score {
			pick, score = st, v
		}
	}
	return pick.String()
}

// evaluate scores a position for seat: higher is better.
func evaluate(p *Position, seat int) float64 {
	other := 1 - seat
	v := float64(p.Pips(other) - p.Pips(seat))
	v += 6 * float64(p.Bar[other])
	v += 2 * float64(p.Off[seat])
	// Where the other side's checkers stand in seat's numbering. They
	// move up it, toward seat's 24-point, and enter from below its
	// 1-point.
	theirs := []int{}
	if p.Bar[other] > 0 {
		theirs = append(theirs, -1)
	}
	for q := range points {
		if p.count(other, q) > 0 {
			theirs = append(theirs, points-1-q)
		}
	}
	run := 0
	for r := range points {
		n := p.count(seat, r)
		if n >= 2 {
			v += 1.5
			if r < 6 {
				v += 2
			}
			run++
			if run >= 3 {
				v += float64(run) // primes
			}
			continue
		}
		run = 0
		if n != 1 {
			continue
		}
		// A blot: count the other side's checkers that could hit it.
		shots := 0.0
		for _, at := range theirs {
			switch d := r - at; {
			case d >= 1 && d <= 6:
				shots += 3
			case d >= 7 && d <= 12:
				shots++
			}
		}
		// Being hit far from home costs more.
		v -= shots * (1 + float64(points-r)/12)
	}
	return v
}
