// Package mahjong implements Riichi Mahjong for four players: draw and
// discard to make four sets and a pair, call other players' discards to
// complete sets, and win on a discard (ron) or on your own draw (tsumo).
// A winning hand needs at least one yaku, a scoring pattern; riichi, a
// declaration that a closed hand is ready, is the simplest.
//
// Everyone starts with 25,000 points. A game is the East round, four
// hands with each player dealing in turn (or the East and South rounds),
// and the dealer deals again after winning or being ready at a draw. The
// game ends early if anyone drops below zero.
//
// Rules: no red fives, open tanyao allowed, kuikae (swapping a called tile
// straight back) not allowed, head bump for two rons, no abortive draws
// and no nagashi mangan.
//
// On their turn a player discards ("d:p5"), discards to declare riichi
// ("riichi:p5"), wins on their draw ("tsumo") or makes a kan ("ankan:wE",
// "kakan:s3"). After a discard, the players who can use it answer at once:
// "ron", "pon", "kan", "chi:m3,m4" (the two tiles from their hand) or
// "skip". After each hand everyone moves "next".
package mahjong

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"

	"github.com/khushmeeet/nightlight/server/internal/game"
)

const (
	players     = 4
	startPoints = 25000
	riichiCost  = 1000
)

// Phases of a hand.
const (
	PhaseDiscard = "discard" // the player to move draws and discards
	PhaseCall    = "call"    // players answer a discard
	PhaseShown   = "shown"   // a hand is over and everyone sees how
	PhaseOver    = "over"
)

// Engine is the Mahjong rules engine.
type Engine struct{}

func (Engine) Info() game.Info {
	return game.Info{
		ID:         "mahjong",
		Name:       "Mahjong",
		Kind:       "Tiles",
		MinPlayers: players,
		MaxPlayers: players,
		Options: []game.Option{{
			Key:   "length",
			Label: "Length",
			Choices: []game.Choice{
				{Value: "east", Label: "East round"},
				{Value: "south", Label: "East and South rounds"},
			},
			Default: "east",
		}},
		Bots: true,
	}
}

func (Engine) New(n int, opts game.Options, rng *rand.Rand) (game.Game, error) {
	if n != players {
		return nil, errors.New("mahjong: needs four players")
	}
	length := opts["length"]
	if length != "south" {
		length = "east"
	}
	g := &Game{Length: length, Start: rng.IntN(players), Players: make([]Player, players)}
	for i := range g.Players {
		g.Players[i].Points = startPoints
	}
	g.deal(rng)
	return g, nil
}

func (Engine) Load(data []byte) (game.Game, error) {
	g := new(Game)
	if err := json.Unmarshal(data, g); err != nil {
		return nil, err
	}
	if len(g.Players) != players || len(g.Dead) != 14 {
		return nil, errors.New("mahjong: bad game")
	}
	switch g.Phase {
	case PhaseDiscard, PhaseShown, PhaseOver:
	case PhaseCall:
		if g.Call == nil {
			return nil, errors.New("mahjong: bad game")
		}
	default:
		return nil, errors.New("mahjong: bad game")
	}
	return g, nil
}

// Discard is a tile in a player's pond.
type Discard struct {
	Tile Tile `json:"tile"`
	// Riichi marks the discard that declared riichi, laid sideways.
	Riichi bool `json:"riichi,omitempty"`
	// Called marks a discard another player took for a set.
	Called bool `json:"called,omitempty"`
}

// Player is one player's hand and standing.
type Player struct {
	// Hand is the concealed tiles, sorted, apart from the one just drawn.
	Hand     []Tile    `json:"hand"`
	Drawn    *Tile     `json:"drawn,omitempty"`
	Melds    []Meld    `json:"melds"`
	Discards []Discard `json:"discards"`
	Points   int       `json:"points"`
	Riichi   bool      `json:"riichi,omitempty"`
	// Ippatsu is set from riichi until the player's next discard or
	// anyone's call: a win in that time scores an extra han.
	Ippatsu bool `json:"ippatsu,omitempty"`
	// Missed is set when the player let a winning discard pass: they may
	// not win on a discard before their next turn. Barred is the same for
	// the rest of the hand, once in riichi.
	Missed bool `json:"missed,omitempty"`
	Barred bool `json:"barred,omitempty"`
	// Kuikae lists tiles the player may not discard straight after a
	// call, which would only swap the called tile back.
	Kuikae []Tile `json:"kuikae,omitempty"`
}

// counts is the player's concealed tiles, drawn tile included.
func (p *Player) counts() counts {
	c := countsOf(p.Hand)
	if p.Drawn != nil {
		c[*p.Drawn]++
	}
	return c
}

func (p *Player) closed() bool {
	for _, m := range p.Melds {
		if m.open() {
			return false
		}
	}
	return true
}

// take removes a tile from the concealed tiles, the drawn tile first.
func (p *Player) take(t Tile) {
	if p.Drawn != nil && *p.Drawn == t {
		p.Drawn = nil
		return
	}
	i := slices.Index(p.Hand, t)
	p.Hand = slices.Delete(p.Hand, i, i+1)
}

// settle puts the drawn tile into the hand.
func (p *Player) settle() {
	if p.Drawn != nil {
		p.Hand = append(p.Hand, *p.Drawn)
		p.Drawn = nil
	}
	sortTiles(p.Hand)
}

// Call is a discard (or a tile added to a kan) that players may claim.
type Call struct {
	From int  `json:"from"`
	Tile Tile `json:"tile"`
	// Chankan marks a tile added to a pon: it may only be robbed by ron.
	Chankan bool `json:"chankan,omitempty"`
	// Riichi marks a discard that declared riichi: its stick is paid
	// once the discard passes without a ron.
	Riichi bool `json:"riichi,omitempty"`
	// Options and Answers are by seat.
	Options [][]string `json:"options"`
	Answers []string   `json:"answers"`
}

// Outcome is how a hand ended.
type Outcome struct {
	// Kind is ron, tsumo or draw.
	Kind   string `json:"kind"`
	Round  string `json:"round"`
	Winner int    `json:"winner"`
	// From is the seat that dealt in on a ron, or -1.
	From  int    `json:"from"`
	Hand  []Tile `json:"hand,omitempty"` // the winner's concealed tiles, the winning tile last
	Melds []Meld `json:"melds,omitempty"`
	Tile  *Tile  `json:"tile,omitempty"`
	Score *Score `json:"score,omitempty"`
	// Ura are the ura dora indicators, shown for a riichi win.
	Ura []Tile `json:"ura,omitempty"`
	// Changes is each seat's gain or loss.
	Changes []int `json:"changes"`
	// Tenpai and Hands show who was ready at a draw, and their hands.
	Tenpai []bool   `json:"tenpai,omitempty"`
	Hands  [][]Tile `json:"hands,omitempty"`
}

// Game is a game in progress; players see only a View.
type Game struct {
	Length  string   `json:"length"`
	Players []Player `json:"players"`
	// Start is the first dealer. Round counts dealer turns: 0–3 are
	// East 1–4, 4–7 South 1–4.
	Start int `json:"start"`
	Round int `json:"round"`
	// Honba counts repeat hands, each worth 300 more to a winner, and
	// Sticks the riichi deposits waiting on the table.
	Honba  int `json:"honba"`
	Sticks int `json:"sticks"`
	// Wall is the live wall, drawn from the end. Dead is the dead wall:
	// four replacement tiles for kans, then five dora indicators and
	// five ura dora indicators. Kans counts kans made this hand.
	Wall    []Tile   `json:"wall"`
	Dead    []Tile   `json:"dead"`
	Kans    int      `json:"kans"`
	Turn    int      `json:"turn"`
	Phase   string   `json:"phase"`
	Rinshan bool     `json:"rinshan,omitempty"` // the player to move drew after a kan
	Call    *Call    `json:"call,omitempty"`
	Ready   []bool   `json:"ready,omitempty"`
	Last    *Outcome `json:"last,omitempty"`
}

func (g *Game) dealer() int         { return (g.Start + g.Round) % players }
func (g *Game) roundWind() Tile     { return East + Tile(g.Round/4) }
func (g *Game) seatWind(s int) Tile { return East + Tile((s-g.dealer()+players)%players) }
func (g *Game) hands() int {
	if g.Length == "south" {
		return 8
	}
	return 4
}

// roundName is the hand's name, such as "East 2".
func (g *Game) roundName() string {
	return fmt.Sprintf("%s %d", windName(g.roundWind()), g.Round%4+1)
}

// indicators are the dora indicators showing: one, and one more per kan.
func (g *Game) indicators() []Tile    { return slices.Clone(g.Dead[4 : 5+g.Kans]) }
func (g *Game) uraIndicators() []Tile { return slices.Clone(g.Dead[9 : 10+g.Kans]) }

func doras(indicators []Tile) []Tile {
	out := make([]Tile, len(indicators))
	for i, t := range indicators {
		out[i] = DoraAfter(t)
	}
	return out
}

// deal starts a hand: thirteen tiles each, and the dealer draws.
func (g *Game) deal(rng *rand.Rand) {
	tiles := shuffled(rng)
	g.Dead, g.Wall = tiles[:14], tiles[14:]
	g.Kans, g.Call, g.Ready, g.Rinshan = 0, nil, nil, false
	for i := range g.Players {
		p := &g.Players[i]
		*p = Player{Points: p.Points, Melds: []Meld{}, Discards: []Discard{}}
		p.Hand = slices.Clone(g.Wall[len(g.Wall)-13:])
		g.Wall = g.Wall[:len(g.Wall)-13]
		sortTiles(p.Hand)
	}
	g.draw(g.dealer())
}

// draw gives seat the next tile from the wall and the turn.
func (g *Game) draw(seat int) {
	t := g.Wall[len(g.Wall)-1]
	g.Wall = g.Wall[:len(g.Wall)-1]
	g.Players[seat].Drawn = &t
	g.Turn, g.Phase, g.Rinshan, g.Call = seat, PhaseDiscard, false, nil
}

// replace gives seat a replacement tile after a kan, which turns over
// another dora indicator. The live wall gives up a tile to keep the dead
// wall at fourteen.
func (g *Game) replace(seat int) {
	g.Kans++
	for i := range g.Players {
		g.Players[i].Ippatsu = false
	}
	t := g.Dead[g.Kans-1]
	g.Wall = g.Wall[1:]
	g.Players[seat].Drawn = &t
	g.Turn, g.Phase, g.Rinshan, g.Call = seat, PhaseDiscard, true, nil
}

func (g *Game) ToMove() []int {
	switch g.Phase {
	case PhaseDiscard:
		return []int{g.Turn}
	case PhaseCall:
		var out []int
		for s, o := range g.Call.Options {
			if len(o) > 0 && g.Call.Answers[s] == "" {
				out = append(out, s)
			}
		}
		return out
	case PhaseShown:
		var out []int
		for s, r := range g.Ready {
			if !r {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

// HidesTurns keeps secret who is asked about a discard: only players who
// could claim it are.
func (g *Game) HidesTurns() bool { return g.Phase == PhaseCall }

func (g *Game) Legal(seat int) []string {
	if seat < 0 || seat >= players {
		return nil
	}
	switch g.Phase {
	case PhaseDiscard:
		if seat == g.Turn {
			return g.turnMoves(seat)
		}
	case PhaseCall:
		if o := g.Call.Options[seat]; len(o) > 0 && g.Call.Answers[seat] == "" {
			return append(slices.Clone(o), "skip")
		}
	case PhaseShown:
		if !g.Ready[seat] {
			return []string{"next"}
		}
	}
	return nil
}

func (g *Game) turnMoves(seat int) []string {
	p := &g.Players[seat]
	c := p.counts()
	var out []string
	if p.Drawn != nil {
		if g.canWin(seat, *p.Drawn, true, false) {
			out = append(out, "tsumo")
		}
		if g.Kans < 4 && len(g.Wall) > 0 {
			for t := range Tile(numKinds) {
				if c[t] == 4 && (!p.Riichi || t == *p.Drawn && g.kanKeepsWaits(p, t)) {
					out = append(out, "ankan:"+t.String())
				}
			}
			if !p.Riichi {
				for _, m := range p.Melds {
					if m.Kind == "pon" && c[m.Tiles[0]] > 0 {
						out = append(out, "kakan:"+m.Tiles[0].String())
					}
				}
			}
		}
	}
	if p.Riichi {
		return append(out, "d:"+p.Drawn.String())
	}
	if p.Drawn != nil && p.closed() && p.Points >= riichiCost && len(g.Wall) >= 4 {
		for t := range Tile(numKinds) {
			if c[t] == 0 {
				continue
			}
			c[t]--
			if len(waits(c, len(p.Melds))) > 0 {
				out = append(out, "riichi:"+t.String())
			}
			c[t]++
		}
	}
	for t := range Tile(numKinds) {
		if c[t] > 0 && !slices.Contains(p.Kuikae, t) {
			out = append(out, "d:"+t.String())
		}
	}
	return out
}

// kanKeepsWaits reports whether a player in riichi may make a concealed
// kan of t, the tile they drew: only if it leaves their waits as they
// were.
func (g *Game) kanKeepsWaits(p *Player, t Tile) bool {
	before := waits(countsOf(p.Hand), len(p.Melds))
	c := p.counts()
	c[t] -= 4
	return slices.Equal(before, waits(c, len(p.Melds)+1))
}

// winFor describes seat winning with concealed tiles c on tile t.
func (g *Game) winFor(seat int, c counts, t Tile, tsumo, chankan bool) win {
	p := &g.Players[seat]
	return win{
		hand: c, melds: p.Melds, tile: t, tsumo: tsumo,
		riichi: p.Riichi, ippatsu: p.Ippatsu,
		last:    len(g.Wall) == 0 && !g.Rinshan && !chankan,
		rinshan: tsumo && g.Rinshan, chankan: chankan,
		seat: g.seatWind(seat), round: g.roundWind(),
		dora: doras(g.indicators()), ura: doras(g.uraIndicators()),
	}
}

// canWin reports whether seat may win on t: by tsumo with its drawn
// tile, or by ron on someone else's.
func (g *Game) canWin(seat int, t Tile, tsumo, chankan bool) bool {
	p := &g.Players[seat]
	c := p.counts()
	if !tsumo {
		if g.furiten(seat) {
			return false
		}
		c[t]++
	}
	if !complete(c, len(p.Melds)) {
		return false
	}
	w := g.winFor(seat, c, t, tsumo, chankan)
	_, ok := w.score()
	return ok
}

// furiten reports whether seat may not win on a discard: it let one pass,
// or it discarded a tile it now waits on.
func (g *Game) furiten(seat int) bool {
	p := &g.Players[seat]
	if p.Missed || p.Barred {
		return true
	}
	for _, t := range waits(countsOf(p.Hand), len(p.Melds)) {
		if slices.ContainsFunc(p.Discards, func(d Discard) bool { return d.Tile == t }) {
			return true
		}
	}
	return false
}

func (g *Game) Apply(seat int, move string, rng *rand.Rand) error {
	if !slices.Contains(g.Legal(seat), move) {
		return game.ErrIllegal
	}
	switch g.Phase {
	case PhaseShown:
		g.Ready[seat] = true
		if !slices.Contains(g.Ready, false) {
			g.deal(rng)
		}
	case PhaseCall:
		c := g.Call
		c.Answers[seat] = move
		if move != "ron" && slices.Contains(c.Options[seat], "ron") {
			p := &g.Players[seat]
			p.Missed = true
			p.Barred = p.Barred || p.Riichi
		}
		if len(g.ToMove()) == 0 {
			g.resolve()
		}
	case PhaseDiscard:
		g.turn(seat, move)
	}
	return nil
}

func (g *Game) turn(seat int, move string) {
	p := &g.Players[seat]
	kind, arg, _ := strings.Cut(move, ":")
	t, _ := ParseTile(arg)
	switch kind {
	case "tsumo":
		g.win(seat, -1, *p.Drawn, false)
	case "ankan":
		for range 4 {
			p.take(t)
		}
		p.settle()
		p.Melds = append(p.Melds, Meld{Kind: "ankan", Tiles: []Tile{t, t, t, t}, From: -1})
		g.replace(seat)
	case "kakan":
		p.take(t)
		p.settle()
		opts := make([][]string, players)
		robbable := false
		for s := range players {
			if s != seat && g.canWin(s, t, false, true) {
				opts[s], robbable = []string{"ron"}, true
			}
		}
		if robbable {
			g.Call = &Call{From: seat, Tile: t, Chankan: true, Options: opts, Answers: make([]string, players)}
			g.Phase = PhaseCall
			return
		}
		g.addKan(seat, t)
	case "riichi", "d":
		g.discard(seat, t, kind == "riichi")
	}
}

// addKan turns seat's pon of t into a kan.
func (g *Game) addKan(seat int, t Tile) {
	p := &g.Players[seat]
	for i, m := range p.Melds {
		if m.Kind == "pon" && m.Tiles[0] == t {
			p.Melds[i] = Meld{Kind: "kakan", Tiles: append(slices.Clone(m.Tiles), t), From: m.From}
		}
	}
	g.replace(seat)
}

func (g *Game) discard(seat int, t Tile, riichi bool) {
	p := &g.Players[seat]
	p.take(t)
	p.settle()
	p.Discards = append(p.Discards, Discard{Tile: t, Riichi: riichi})
	p.Kuikae, p.Missed = nil, false
	if riichi {
		p.Riichi, p.Ippatsu = true, true
	} else {
		p.Ippatsu = false
	}
	g.Rinshan = false
	opts := g.callOptions(seat, t)
	if slices.ContainsFunc(opts, func(o []string) bool { return len(o) > 0 }) {
		g.Call = &Call{From: seat, Tile: t, Riichi: riichi, Options: opts, Answers: make([]string, players)}
		g.Phase = PhaseCall
		return
	}
	if riichi {
		g.payRiichi(seat)
	}
	g.next(seat)
}

func (g *Game) payRiichi(seat int) {
	g.Players[seat].Points -= riichiCost
	g.Sticks++
}

// next moves play on after from's discard: the next player draws, or the
// hand is drawn if the wall is empty.
func (g *Game) next(from int) {
	if len(g.Wall) == 0 {
		g.exhausted()
		return
	}
	g.draw((from + 1) % players)
}

// inSuit is the tile d steps from t in its suit, if there is one.
func inSuit(t Tile, d int) (Tile, bool) {
	if t.honour() {
		return 0, false
	}
	n := t.num() + d
	return t + Tile(d), n >= 1 && n <= 9
}

// leavesDiscard reports whether a hand c has a tile left to discard that
// isn't barred.
func leavesDiscard(c counts, barred []Tile) bool {
	for t, n := range c {
		if n > 0 && !slices.Contains(barred, Tile(t)) {
			return true
		}
	}
	return false
}

// callOptions lists what each player may do with from's discard t.
func (g *Game) callOptions(from int, t Tile) [][]string {
	opts := make([][]string, players)
	for s := range players {
		if s == from {
			continue
		}
		p := &g.Players[s]
		var o []string
		if g.canWin(s, t, false, false) {
			o = append(o, "ron")
		}
		if len(g.Wall) > 0 && !p.Riichi {
			c := countsOf(p.Hand)
			if c[t] >= 2 {
				c[t] -= 2
				if leavesDiscard(c, []Tile{t}) {
					o = append(o, "pon")
				}
				c[t] += 2
			}
			if c[t] >= 3 && g.Kans < 4 {
				o = append(o, "kan")
			}
			if s == (from+1)%players {
				for _, pair := range [][2]int{{-2, -1}, {-1, 1}, {1, 2}} {
					a, okA := inSuit(t, pair[0])
					b, okB := inSuit(t, pair[1])
					if !okA || !okB || c[a] == 0 || c[b] == 0 {
						continue
					}
					barred := []Tile{t}
					if pair[0] == -2 {
						if x, ok := inSuit(t, -3); ok {
							barred = append(barred, x)
						}
					}
					if pair[1] == 2 {
						if x, ok := inSuit(t, 3); ok {
							barred = append(barred, x)
						}
					}
					c[a]--
					c[b]--
					if leavesDiscard(c, barred) {
						o = append(o, "chi:"+a.String()+","+b.String())
					}
					c[a]++
					c[b]++
				}
			}
		}
		opts[s] = o
	}
	return opts
}

// resolve settles a discard once everyone has answered: a ron beats a
// pon or kan, which beats a chi. Of two rons, the first player after the
// discarder wins.
func (g *Game) resolve() {
	c := g.Call
	for i := 1; i < players; i++ {
		if s := (c.From + i) % players; c.Answers[s] == "ron" {
			g.win(s, c.From, c.Tile, c.Chankan)
			return
		}
	}
	if c.Chankan {
		g.Call = nil
		g.addKan(c.From, c.Tile)
		return
	}
	if c.Riichi {
		g.payRiichi(c.From)
	}
	caller := -1
	for i := 1; i < players; i++ {
		if s := (c.From + i) % players; c.Answers[s] == "pon" || c.Answers[s] == "kan" {
			caller = s
		}
	}
	if caller < 0 {
		for s, a := range c.Answers {
			if strings.HasPrefix(a, "chi:") {
				caller = s
			}
		}
	}
	if caller < 0 {
		g.Call = nil
		g.next(c.From)
		return
	}
	g.claim(caller, c.From, c.Tile, c.Answers[caller])
}

// claim gives seat the discard t from from, for the set it answered.
func (g *Game) claim(seat, from int, t Tile, answer string) {
	discards := g.Players[from].Discards
	discards[len(discards)-1].Called = true
	for i := range g.Players {
		g.Players[i].Ippatsu = false
	}
	p := &g.Players[seat]
	g.Call = nil
	switch {
	case answer == "pon":
		p.take(t)
		p.take(t)
		p.Melds = append(p.Melds, Meld{Kind: "pon", Tiles: []Tile{t, t, t}, From: from})
		p.Kuikae = []Tile{t}
	case answer == "kan":
		for range 3 {
			p.take(t)
		}
		p.Melds = append(p.Melds, Meld{Kind: "kan", Tiles: []Tile{t, t, t, t}, From: from})
		g.replace(seat)
		return
	default: // chi:a,b
		as, bs, _ := strings.Cut(strings.TrimPrefix(answer, "chi:"), ",")
		a, _ := ParseTile(as)
		b, _ := ParseTile(bs)
		p.take(a)
		p.take(b)
		run := []Tile{t, a, b}
		p.Melds = append(p.Melds, Meld{Kind: "chi", Tiles: run, From: from})
		p.Kuikae = []Tile{t}
		lo, hi := min(a, b), max(a, b)
		if t < lo {
			if x, ok := inSuit(hi, 1); ok {
				p.Kuikae = append(p.Kuikae, x)
			}
		} else if t > hi {
			if x, ok := inSuit(lo, -1); ok {
				p.Kuikae = append(p.Kuikae, x)
			}
		}
	}
	g.Turn, g.Phase, g.Rinshan = seat, PhaseDiscard, false
}

// win scores seat's winning hand, on tile t from from, or by tsumo when
// from is -1, and pays it.
func (g *Game) win(seat, from int, t Tile, chankan bool) {
	p := &g.Players[seat]
	tsumo := from < 0
	c := p.counts()
	if !tsumo {
		c[t]++
	}
	w := g.winFor(seat, c, t, tsumo, chankan)
	s, _ := w.score()
	dealer := g.dealer()
	changes := make([]int, players)
	pay := func(payer, n int) {
		changes[payer] -= n
		changes[seat] += n
	}
	if tsumo {
		for o := range players {
			switch {
			case o == seat:
			case seat == dealer || o == dealer:
				pay(o, roundUp(2*s.Base)+100*g.Honba)
			default:
				pay(o, roundUp(s.Base)+100*g.Honba)
			}
		}
	} else {
		mult := 4
		if seat == dealer {
			mult = 6
		}
		pay(from, roundUp(mult*s.Base)+300*g.Honba)
	}
	changes[seat] += riichiCost * g.Sticks
	g.Sticks = 0
	for i, ch := range changes {
		g.Players[i].Points += ch
	}
	kind := "ron"
	if tsumo {
		kind = "tsumo"
	}
	out := &Outcome{
		Kind: kind, Round: g.roundName(), Winner: seat, From: from,
		Hand: append(slices.Clone(p.Hand), t), Melds: slices.Clone(p.Melds), Tile: &t,
		Score: &s, Changes: changes,
	}
	if p.Riichi {
		out.Ura = g.uraIndicators()
	}
	g.Last = out
	g.endHand(seat == dealer, false)
}

// exhausted ends a hand when the wall runs out: players who aren't ready
// pay 3,000 points between them to those who are.
func (g *Game) exhausted() {
	tenpai := make([]bool, players)
	hands := make([][]Tile, players)
	ready := 0
	for s := range g.Players {
		p := &g.Players[s]
		if len(waits(countsOf(p.Hand), len(p.Melds))) > 0 {
			tenpai[s], hands[s] = true, slices.Clone(p.Hand)
			ready++
		}
	}
	changes := make([]int, players)
	if ready > 0 && ready < players {
		for s := range changes {
			if tenpai[s] {
				changes[s] = 3000 / ready
			} else {
				changes[s] = -3000 / (players - ready)
			}
			g.Players[s].Points += changes[s]
		}
	}
	g.Last = &Outcome{Kind: "draw", Round: g.roundName(), Winner: -1, From: -1, Changes: changes, Tenpai: tenpai, Hands: hands}
	g.endHand(tenpai[g.dealer()], true)
}

// endHand moves on to the next hand, or ends the game. The dealer deals
// again after winning or being ready at a draw; the game ends after the
// last hand, as soon as anyone is below zero, or when the dealer of the
// last hand would deal again from the lead.
func (g *Game) endHand(dealerStays, draw bool) {
	g.Call = nil
	if dealerStays || draw {
		g.Honba++
	} else {
		g.Honba = 0
	}
	dealer := g.dealer()
	over := false
	for _, p := range g.Players {
		if p.Points < 0 {
			over = true
		}
	}
	if dealerStays {
		if g.Round == g.hands()-1 && g.leader() == dealer {
			over = true
		}
	} else {
		g.Round++
		if g.Round >= g.hands() {
			g.Round = g.hands() - 1
			over = true
		}
	}
	if over {
		g.Players[g.leader()].Points += riichiCost * g.Sticks
		g.Sticks = 0
		g.Phase = PhaseOver
		return
	}
	g.Phase, g.Ready = PhaseShown, make([]bool, players)
}

// leader is the player with the most points; a tie goes to the player
// nearer the first dealer.
func (g *Game) leader() int {
	best := g.Start
	for i := 1; i < players; i++ {
		if s := (g.Start + i) % players; g.Players[s].Points > g.Players[best].Points {
			best = s
		}
	}
	return best
}

// Standing is the seat's points so far.
func (g *Game) Standing(seat int) int { return g.Players[seat].Points }

func (g *Game) Result() *game.Result {
	if g.Phase != PhaseOver {
		return nil
	}
	scores := make([]int, players)
	for i, p := range g.Players {
		scores[i] = p.Points
	}
	return &game.Result{Winners: []int{g.leader()}, Scores: scores, Reason: "finished"}
}

// View is what one player sees.
type View struct {
	Phase  string `json:"phase"`
	Length string `json:"length"`
	// Round names the hand, such as "East 2"; Dealer is its dealer.
	Round      string `json:"round"`
	RoundWind  Tile   `json:"roundWind"`
	Dealer     int    `json:"dealer"`
	Honba      int    `json:"honba"`
	Sticks     int    `json:"sticks"`
	Wall       int    `json:"wall"`
	Indicators []Tile `json:"indicators"`
	Turn       int    `json:"turn"`
	Players    []Seat `json:"players"`
	// Hand is the player's own concealed tiles and Drawn the tile they
	// just drew. Waits lists the tiles that would complete the hand,
	// when it is ready; Furiten says they can't win on a discard.
	Hand    []Tile    `json:"hand"`
	Drawn   *Tile     `json:"drawn,omitempty"`
	Waits   []Tile    `json:"waits"`
	Furiten bool      `json:"furiten,omitempty"`
	Call    *CallView `json:"call,omitempty"`
	Last    *Outcome  `json:"last,omitempty"`
	Ready   []bool    `json:"ready,omitempty"`
}

// Seat is what everyone can see of a player.
type Seat struct {
	Wind     Tile      `json:"wind"`
	Points   int       `json:"points"`
	Tiles    int       `json:"tiles"` // concealed tiles held
	Drawn    bool      `json:"drawn,omitempty"`
	Melds    []Meld    `json:"melds"`
	Discards []Discard `json:"discards"`
	Riichi   bool      `json:"riichi,omitempty"`
}

// CallView is the tile up for calling.
type CallView struct {
	From    int  `json:"from"`
	Tile    Tile `json:"tile"`
	Chankan bool `json:"chankan,omitempty"`
}

func (g *Game) View(seat int) any {
	v := View{
		Phase: g.Phase, Length: g.Length, Round: g.roundName(), RoundWind: g.roundWind(),
		Dealer: g.dealer(), Honba: g.Honba, Sticks: g.Sticks, Wall: len(g.Wall),
		Indicators: g.indicators(), Turn: g.Turn, Last: g.Last, Ready: g.Ready,
		Hand: []Tile{}, Waits: []Tile{},
	}
	for s := range g.Players {
		p := &g.Players[s]
		v.Players = append(v.Players, Seat{
			Wind: g.seatWind(s), Points: p.Points, Tiles: len(p.Hand), Drawn: p.Drawn != nil,
			Melds: p.Melds, Discards: p.Discards, Riichi: p.Riichi,
		})
	}
	if g.Call != nil {
		v.Call = &CallView{From: g.Call.From, Tile: g.Call.Tile, Chankan: g.Call.Chankan}
	}
	if seat >= 0 && seat < players {
		p := &g.Players[seat]
		v.Hand, v.Drawn = slices.Clone(p.Hand), p.Drawn
		if p.Drawn == nil && len(p.Hand)%3 == 1 {
			if w := waits(countsOf(p.Hand), len(p.Melds)); len(w) > 0 {
				v.Waits = w
				v.Furiten = g.furiten(seat)
			}
		}
	}
	return v
}
