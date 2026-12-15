// Package landlord implements Landlord, a property-trading board game
// for two to six players in the tradition of The Landlord's Game.
//
// Players start with $1,500 and take turns rolling two dice to move
// round the board, collecting $200 each time they pass Start. Landing on
// an unowned street, station or utility, they may buy it at its price or
// put it up for auction. Landing on another player's property costs
// rent: more for a whole colour group, more again for each house, and
// the most for a hotel. Stations charge by how many their owner has, and
// utilities by the roll. Luck and Post squares draw a card, taxes are
// paid to the bank, and Go to Jail sends a player to jail, where they
// stay until they roll a double, pay $50 or use a card; after three
// failed rolls they pay and move. Rolling a double gives another roll,
// and three doubles in a row go to jail.
//
// Before rolling, a player may build on a whole colour group (evenly, up
// to a hotel), sell houses back at half price, mortgage property for half
// its price, pay off mortgages with 10% interest, and, if trading is on,
// offer another player a trade. A player who can't pay what they owe
// must raise the money by selling and mortgaging, or go bankrupt, handing
// everything to the player they owe. The last player left wins, or, with
// a lap limit, the richest when it runs out.
//
// Moves are "roll", "buy", "auction", "bid:120", "pass" (leave an
// auction), "pay" (a debt, or the jail fine), "card" (leave jail with a
// card), "bankrupt", "build:19", "sell:19", "mortgage:19", "unmortgage:19"
// (by square, Start being 0), "accept" and "reject". A trade offer is
// written "offer:2:100:5,6:0:12": to seat 2, giving $100 and squares 5
// and 6, for $0 and square 12. Offers are too many to list, so they are
// never among the legal moves; View's CanOffer says when one may be made.
package landlord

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
	startCash = 1500
	maxOffers = 3 // trade offers a player may make a turn
	// hardLimit ends a game with no lap limit that has gone on for ever.
	hardLimit = 150
	logSize   = 12
)

// Phases of a turn.
const (
	PhaseRoll    = "roll"    // manage property, then roll
	PhaseBuy     = "buy"     // buy the square landed on, or auction it
	PhaseAuction = "auction" // everyone bids in turn
	PhaseDebt    = "debt"    // raise money to pay, or go bankrupt
	PhaseTrade   = "trade"   // the other player answers a trade offer
)

// Engine is the Landlord rules engine.
type Engine struct{}

func (Engine) Info() game.Info {
	return game.Info{
		ID:         "landlord",
		Name:       "Landlord",
		Kind:       "Board, trading",
		MinPlayers: 2,
		MaxPlayers: 6,
		Options: []game.Option{
			{
				Key:   "limit",
				Label: "Ends",
				Choices: []game.Choice{
					{Value: "none", Label: "Last player solvent"},
					{Value: "20", Label: "Richest after 20 laps"},
					{Value: "40", Label: "Richest after 40 laps"},
				},
				Default: "none",
			},
			{
				Key:     "trading",
				Label:   "Trading",
				Choices: []game.Choice{{Value: "on", Label: "On"}, {Value: "off", Label: "Off"}},
				Default: "on",
			},
		},
		Bots: true,
	}
}

func (Engine) New(players int, opts game.Options, rng *rand.Rand) (game.Game, error) {
	if players < 2 || players > 6 {
		return nil, errors.New("landlord: needs two to six players")
	}
	limit := 0
	if l := opts["limit"]; l != "none" {
		n, err := strconv.Atoi(l)
		if err != nil || n < 1 {
			return nil, errors.New("landlord: bad lap limit")
		}
		limit = n
	}
	g := &Game{Limit: limit, Trading: opts["trading"] != "off", Players: make([]Player, players), Lap: 1, Phase: PhaseRoll, Winner: -1}
	for i := range g.Players {
		g.Players[i] = Player{Cash: startCash, JailCards: []string{}}
	}
	for i := range g.Owner {
		g.Owner[i] = -1
	}
	g.Luck = rng.Perm(len(luckCards))
	g.Post = rng.Perm(len(postCards))
	g.Log = []string{}
	return g, nil
}

func (Engine) Load(data []byte) (game.Game, error) {
	g := new(Game)
	if err := json.Unmarshal(data, g); err != nil {
		return nil, err
	}
	if len(g.Players) < 2 || g.Lap < 1 {
		return nil, errors.New("landlord: bad game")
	}
	return g, nil
}

// Player is one player's place, money and jail state.
type Player struct {
	Pos       int  `json:"pos"`
	Cash      int  `json:"cash"`
	InJail    bool `json:"inJail"`
	JailTries int  `json:"jailTries"`
	// JailCards are the get-out-of-jail cards held, by deck: "luck" or
	// "post".
	JailCards []string `json:"jailCards"`
	Bankrupt  bool     `json:"bankrupt"`
}

// Auction is a square up for auction. Players bid in turn; one who
// passes is out, and the last bid standing wins.
type Auction struct {
	Square int    `json:"square"`
	High   int    `json:"high"`
	Bidder int    `json:"bidder"` // -1 before the first bid
	Turn   int    `json:"turn"`
	In     []bool `json:"in"`
}

// Debt is money the player to move owes and can't yet pay.
type Debt struct {
	Amount int `json:"amount"`
	To     int `json:"to"` // the seat owed, or -1 for the bank
	// ThenMove is set for the fine after a third failed roll in jail:
	// once paid, the player moves by that roll.
	ThenMove bool `json:"thenMove"`
}

// Offer is a trade offered by From to To.
type Offer struct {
	From     int   `json:"from"`
	To       int   `json:"to"`
	GiveCash int   `json:"giveCash"`
	Give     []int `json:"give"`
	GetCash  int   `json:"getCash"`
	Get      []int `json:"get"`
}

// Game is a game in progress. Only the order of the card decks is
// hidden.
type Game struct {
	Limit     int      `json:"limit"` // laps before the richest wins, or 0
	Trading   bool     `json:"trading"`
	Players   []Player `json:"players"`
	Owner     [40]int  `json:"owner"` // each square's owner, or -1
	Houses    [40]int  `json:"houses"`
	Mortgaged [40]bool `json:"mortgaged"`
	Turn      int      `json:"turn"`
	Phase     string   `json:"phase"`
	Dice      [2]int   `json:"dice"`
	Doubles   int      `json:"doubles"` // doubles rolled in a row this turn
	Again     bool     `json:"again"`   // the player rolls again after this
	Lap       int      `json:"lap"`
	Auction   *Auction `json:"auction,omitempty"`
	Debt      *Debt    `json:"debt,omitempty"`
	Offer     *Offer   `json:"offer,omitempty"`
	Drawn     string   `json:"drawn,omitempty"` // the last card drawn
	Luck      []int    `json:"luck"`            // card order, top first
	Post      []int    `json:"post"`
	Offers    int      `json:"offers"` // trade offers made this turn
	Log       []string `json:"log"`
	Over      bool     `json:"over"`
	Winner    int      `json:"winner"`
}

// logf adds an event to the log. Seats are written "@2", for the client
// to put names to.
func (g *Game) logf(format string, args ...any) {
	g.Log = append(g.Log, fmt.Sprintf(format, args...))
	if len(g.Log) > logSize {
		g.Log = slices.Delete(g.Log, 0, len(g.Log)-logSize)
	}
}

func (g *Game) solvent(seat int) bool { return !g.Players[seat].Bankrupt }

// nextSolvent is the first solvent seat after from, going round.
func (g *Game) nextSolvent(from int, keep func(int) bool) int {
	n := len(g.Players)
	for i := 1; i <= n; i++ {
		if s := (from + i) % n; g.solvent(s) && (keep == nil || keep(s)) {
			return s
		}
	}
	return -1
}

func (g *Game) ToMove() []int {
	switch {
	case g.Over:
		return nil
	case g.Phase == PhaseAuction:
		return []int{g.Auction.Turn}
	case g.Phase == PhaseTrade:
		return []int{g.Offer.To}
	}
	return []int{g.Turn}
}

// Rent is what landing on sq costs with the given dice total.
func (g *Game) Rent(sq, dice int) int {
	o := g.Owner[sq]
	if o < 0 || g.Mortgaged[sq] {
		return 0
	}
	switch Board[sq].Kind {
	case KindStation:
		return 25 << (g.count(o, KindStation) - 1)
	case KindUtility:
		if g.count(o, KindUtility) == 2 {
			return 10 * dice
		}
		return 4 * dice
	}
	if h := g.Houses[sq]; h > 0 {
		return Board[sq].Rent[h]
	}
	if g.ownsGroup(o, Board[sq].Group) {
		return 2 * Board[sq].Rent[0]
	}
	return Board[sq].Rent[0]
}

// count is how many squares of a kind seat owns.
func (g *Game) count(seat int, kind string) int {
	n := 0
	for i, s := range Board {
		if s.Kind == kind && g.Owner[i] == seat {
			n++
		}
	}
	return n
}

func (g *Game) ownsGroup(seat, group int) bool {
	for _, sq := range groups[group] {
		if g.Owner[sq] != seat {
			return false
		}
	}
	return true
}

// built reports whether any street in sq's colour group has houses.
func (g *Game) built(sq int) bool {
	if Board[sq].Kind != KindStreet {
		return false
	}
	for _, s := range groups[Board[sq].Group] {
		if g.Houses[s] > 0 {
			return true
		}
	}
	return false
}

// Worth is what a player holds in all: cash, property at its price (half
// if mortgaged) and houses at cost.
func (g *Game) Worth(seat int) int {
	if g.Players[seat].Bankrupt {
		return 0
	}
	w := g.Players[seat].Cash
	for sq, o := range g.Owner {
		if o != seat {
			continue
		}
		if g.Mortgaged[sq] {
			w += Board[sq].Price / 2
		} else {
			w += Board[sq].Price
		}
		w += g.Houses[sq] * Board[sq].House
	}
	return w
}

// Management ------------------------------------------------------------------

func (g *Game) canBuild(seat, sq int) bool {
	s := Board[sq]
	if s.Kind != KindStreet || g.Owner[sq] != seat || !g.ownsGroup(seat, s.Group) || g.Houses[sq] >= hotel || g.Players[seat].Cash < s.House {
		return false
	}
	for _, o := range groups[s.Group] {
		// Build evenly, and not while any street of the group is mortgaged.
		if g.Mortgaged[o] || g.Houses[o] < g.Houses[sq] {
			return false
		}
	}
	return true
}

func (g *Game) canSell(seat, sq int) bool {
	if g.Owner[sq] != seat || g.Houses[sq] == 0 {
		return false
	}
	for _, o := range groups[Board[sq].Group] {
		if g.Houses[o] > g.Houses[sq] {
			return false // sell evenly too
		}
	}
	return true
}

func (g *Game) canMortgage(seat, sq int) bool {
	return g.Owner[sq] == seat && !g.Mortgaged[sq] && !g.built(sq)
}

// unmortgageCost is the mortgage paid off with 10% interest.
func unmortgageCost(sq int) int { return Board[sq].Price/2 + Board[sq].Price/20 }

func (g *Game) canUnmortgage(seat, sq int) bool {
	return g.Owner[sq] == seat && g.Mortgaged[sq] && g.Players[seat].Cash >= unmortgageCost(sq)
}

// management lists the property moves seat may make in this phase.
func (g *Game) management(seat int) []string {
	var out []string
	add := func(verb string, ok func(int, int) bool) {
		for sq := range Board {
			if ok(seat, sq) {
				out = append(out, verb+":"+strconv.Itoa(sq))
			}
		}
	}
	if g.Phase == PhaseRoll {
		add("build", g.canBuild)
		add("unmortgage", g.canUnmortgage)
	}
	add("sell", g.canSell)
	add("mortgage", g.canMortgage)
	return out
}

func (g *Game) Legal(seat int) []string {
	if g.Over || !slices.Contains(g.ToMove(), seat) {
		return nil
	}
	p := &g.Players[seat]
	var out []string
	switch g.Phase {
	case PhaseRoll:
		out = append(out, "roll")
		if p.InJail {
			if p.Cash >= jailFine {
				out = append(out, "pay")
			}
			if len(p.JailCards) > 0 {
				out = append(out, "card")
			}
		}
	case PhaseBuy:
		if p.Cash >= Board[p.Pos].Price {
			out = append(out, "buy")
		}
		out = append(out, "auction")
	case PhaseDebt:
		if p.Cash >= g.Debt.Amount {
			out = append(out, "pay")
		}
		out = append(out, "bankrupt")
	case PhaseAuction:
		a := g.Auction
		for _, step := range []int{10, 50, 100} {
			if bid := a.High + step; bid <= p.Cash {
				out = append(out, "bid:"+strconv.Itoa(bid))
			}
		}
		return append(out, "pass")
	case PhaseTrade:
		return []string{"accept", "reject"}
	}
	return append(out, g.management(seat)...)
}

// Play ------------------------------------------------------------------------

func (g *Game) Apply(seat int, move string, rng *rand.Rand) error {
	if strings.HasPrefix(move, "offer:") {
		return g.offer(seat, move)
	}
	if !slices.Contains(g.Legal(seat), move) {
		return game.ErrIllegal
	}
	p := &g.Players[seat]
	verb, arg, _ := strings.Cut(move, ":")
	sq, _ := strconv.Atoi(arg)
	switch verb {
	case "roll":
		g.roll(rng)
	case "pay":
		if g.Phase == PhaseDebt {
			d := g.Debt
			g.Debt = nil
			g.transfer(seat, d.To, d.Amount)
			if d.ThenMove {
				g.move(g.Dice[0]+g.Dice[1], rng)
			} else {
				g.afterLanding()
			}
			break
		}
		p.Cash -= jailFine
		p.InJail, p.JailTries = false, 0
		g.logf("@%d paid $%d to leave jail.", seat, jailFine)
	case "card":
		deck := p.JailCards[0]
		p.JailCards = p.JailCards[1:]
		g.returnJailCard(deck)
		p.InJail, p.JailTries = false, 0
		g.logf("@%d used a card to leave jail.", seat)
	case "bankrupt":
		g.bankrupt(seat, g.Debt.To)
	case "buy":
		g.buy(seat, p.Pos, Board[p.Pos].Price)
		g.afterLanding()
	case "auction":
		g.startAuction(p.Pos)
	case "bid":
		a := g.Auction
		a.High, a.Bidder = sq, seat
		g.nextBidder()
	case "pass":
		g.Auction.In[seat] = false
		g.nextBidder()
	case "accept":
		g.trade()
		g.Offer = nil
		g.Phase = PhaseRoll
	case "reject":
		g.logf("@%d turned down @%d's offer.", seat, g.Offer.From)
		g.Offer = nil
		g.Phase = PhaseRoll
	case "build":
		p.Cash -= Board[sq].House
		g.Houses[sq]++
		g.logf("@%d built on %s.", seat, Board[sq].Name)
	case "sell":
		p.Cash += Board[sq].House / 2
		g.Houses[sq]--
		g.logf("@%d sold a house on %s.", seat, Board[sq].Name)
	case "mortgage":
		p.Cash += Board[sq].Price / 2
		g.Mortgaged[sq] = true
		g.logf("@%d mortgaged %s.", seat, Board[sq].Name)
	case "unmortgage":
		p.Cash -= unmortgageCost(sq)
		g.Mortgaged[sq] = false
		g.logf("@%d paid off the mortgage on %s.", seat, Board[sq].Name)
	}
	return nil
}

func (g *Game) roll(rng *rand.Rand) {
	p := &g.Players[g.Turn]
	g.Dice = [2]int{1 + rng.IntN(6), 1 + rng.IntN(6)}
	g.Drawn = ""
	total := g.Dice[0] + g.Dice[1]
	double := g.Dice[0] == g.Dice[1]
	if p.InJail {
		g.Again = false
		switch {
		case double:
			p.InJail, p.JailTries = false, 0
			g.logf("@%d rolled a double and left jail.", g.Turn)
			g.move(total, rng)
		case p.JailTries == 2:
			// The third failed roll: pay the fine and move.
			p.InJail, p.JailTries = false, 0
			g.logf("@%d paid $%d after three rolls in jail.", g.Turn, jailFine)
			if p.Cash < jailFine {
				g.Debt = &Debt{Amount: jailFine, To: -1, ThenMove: true}
				g.Phase = PhaseDebt
				return
			}
			p.Cash -= jailFine
			g.move(total, rng)
		default:
			p.JailTries++
			g.nextTurn()
		}
		return
	}
	g.Again = double
	if double {
		if g.Doubles++; g.Doubles == 3 {
			g.logf("@%d rolled three doubles and went to jail.", g.Turn)
			g.jail()
			g.nextTurn()
			return
		}
	}
	g.move(total, rng)
}

// move takes the player to move forward by steps.
func (g *Game) move(steps int, rng *rand.Rand) {
	p := &g.Players[g.Turn]
	to := (p.Pos + steps) % len(Board)
	g.goTo(to, true, rng, "")
}

// goTo moves the player to move to sq, collecting on passing Start if
// pass is set, and deals with the square. special is "station" or
// "utility" for the cards that change what rent is paid.
func (g *Game) goTo(sq int, pass bool, rng *rand.Rand, special string) {
	p := &g.Players[g.Turn]
	if pass && sq < p.Pos {
		p.Cash += startPay
		g.logf("@%d passed Start and collected $%d.", g.Turn, startPay)
	}
	p.Pos = sq
	g.land(rng, special)
}

func (g *Game) jail() {
	p := &g.Players[g.Turn]
	p.Pos, p.InJail, p.JailTries = jailSquare, true, 0
	g.Again = false
}

// land deals with the square the player to move has reached.
func (g *Game) land(rng *rand.Rand, special string) {
	seat := g.Turn
	p := &g.Players[seat]
	s := Board[p.Pos]
	switch s.Kind {
	case KindStreet, KindStation, KindUtility:
		o := g.Owner[p.Pos]
		if o < 0 {
			g.Phase = PhaseBuy
			return
		}
		if o == seat || g.Mortgaged[p.Pos] {
			break
		}
		rent := g.Rent(p.Pos, g.Dice[0]+g.Dice[1])
		switch special {
		case doStation:
			rent *= 2
		case doUtility:
			rent = 10 * (g.Dice[0] + g.Dice[1])
		}
		g.logf("@%d owes @%d $%d rent for %s.", seat, o, rent, s.Name)
		if g.charge(o, rent) {
			return
		}
	case KindTax:
		g.logf("@%d owes $%d in %s.", seat, s.Tax, s.Name)
		if g.charge(-1, s.Tax) {
			return
		}
	case KindLuck, KindPost:
		g.drawCard(s.Kind, rng)
		return
	case KindGoToJail:
		g.logf("@%d went to jail.", seat)
		g.jail()
		g.nextTurn()
		return
	}
	g.afterLanding()
}

// charge makes the player to move pay amount to a seat or the bank (-1).
// If they can't, it starts a debt and reports true.
func (g *Game) charge(to, amount int) bool {
	if g.Players[g.Turn].Cash >= amount {
		g.transfer(g.Turn, to, amount)
		return false
	}
	g.Debt = &Debt{Amount: amount, To: to}
	g.Phase = PhaseDebt
	return true
}

func (g *Game) transfer(from, to, amount int) {
	g.Players[from].Cash -= amount
	if to >= 0 {
		g.Players[to].Cash += amount
	}
}

// afterLanding ends the player's move: another roll after a double,
// otherwise the next player's turn.
func (g *Game) afterLanding() {
	if g.Again && g.solvent(g.Turn) {
		g.Phase = PhaseRoll
		return
	}
	g.nextTurn()
}

func (g *Game) nextTurn() {
	g.Doubles, g.Again, g.Offers = 0, false, 0
	g.Phase = PhaseRoll
	next := g.nextSolvent(g.Turn, nil)
	if next <= g.Turn {
		g.Lap++
		limit := g.Limit
		if limit == 0 {
			limit = hardLimit
		}
		if g.Lap > limit {
			g.Lap = limit
			g.finish()
			return
		}
	}
	g.Turn = next
}

// finish ends the game: the richest player wins.
func (g *Game) finish() {
	g.Over = true
	g.Phase = ""
	best := -1
	for i := range g.Players {
		if g.solvent(i) && (best < 0 || g.Worth(i) > g.Worth(best)) {
			best = i
		}
	}
	g.Winner = best
}

func (g *Game) buy(seat, sq, price int) {
	g.Players[seat].Cash -= price
	g.Owner[sq] = seat
	g.logf("@%d bought %s for $%d.", seat, Board[sq].Name, price)
}

// Cards -----------------------------------------------------------------------

func (g *Game) drawCard(deck string, rng *rand.Rand) {
	order, all := &g.Luck, luckCards
	name := "Luck"
	if deck == KindPost {
		order, all, name = &g.Post, postCards, "Post"
	}
	i := (*order)[0]
	*order = (*order)[1:]
	c := all[i]
	if c.Do != doJailCard {
		*order = append(*order, i) // back under the deck
	}
	g.Drawn = c.Text
	g.logf("@%d drew %s: %s", g.Turn, name, c.Text)

	p := &g.Players[g.Turn]
	switch c.Do {
	case doMove:
		g.goTo(c.N, true, rng, "")
		return
	case doBack:
		g.goTo((p.Pos+len(Board)-c.N)%len(Board), false, rng, "")
		return
	case doJail:
		g.jail()
		g.nextTurn()
		return
	case doStation, doUtility:
		kind := KindStation
		if c.Do == doUtility {
			kind = KindUtility
		}
		sq := p.Pos
		for Board[sq].Kind != kind {
			sq = (sq + 1) % len(Board)
		}
		g.goTo(sq, true, rng, c.Do)
		return
	case doCollect:
		p.Cash += c.N
	case doBirthday:
		for i := range g.Players {
			if i != g.Turn && g.solvent(i) {
				gift := min(c.N, g.Players[i].Cash)
				g.transfer(i, g.Turn, gift)
			}
		}
	case doJailCard:
		p.JailCards = append(p.JailCards, deck)
	case doPay:
		if g.charge(-1, c.N) {
			return
		}
	case doRepairs:
		cost := 0
		for sq, o := range g.Owner {
			if o == g.Turn {
				if g.Houses[sq] == hotel {
					cost += c.M
				} else {
					cost += g.Houses[sq] * c.N
				}
			}
		}
		if g.charge(-1, cost) {
			return
		}
	}
	g.afterLanding()
}

// returnJailCard puts a used get-out-of-jail card back under its deck.
func (g *Game) returnJailCard(deck string) {
	order, all := &g.Luck, luckCards
	if deck == KindPost {
		order, all = &g.Post, postCards
	}
	for i, c := range all {
		if c.Do == doJailCard {
			*order = append(*order, i)
		}
	}
}

// Auctions --------------------------------------------------------------------

func (g *Game) startAuction(sq int) {
	a := &Auction{Square: sq, Bidder: -1, In: make([]bool, len(g.Players))}
	for i := range g.Players {
		a.In[i] = g.solvent(i)
	}
	a.Turn = g.nextSolvent(g.Turn, nil)
	g.Auction = a
	g.Phase = PhaseAuction
	g.logf("%s is up for auction.", Board[sq].Name)
}

// nextBidder moves the auction on, and ends it once the highest bidder
// is the only one left or everyone has dropped out.
func (g *Game) nextBidder() {
	a := g.Auction
	next := g.nextSolvent(a.Turn, func(s int) bool { return a.In[s] })
	switch {
	case next < 0:
		g.logf("Nobody bought %s.", Board[a.Square].Name)
	case next == a.Bidder:
		g.buy(a.Bidder, a.Square, a.High)
	default:
		a.Turn = next
		return
	}
	g.Auction = nil
	g.afterLanding()
}

// Trading ---------------------------------------------------------------------

func parseSquares(s string) ([]int, bool) {
	if s == "" {
		return []int{}, true
	}
	var out []int
	for _, f := range strings.Split(s, ",") {
		n, err := strconv.Atoi(f)
		if err != nil || n < 0 || n >= len(Board) || slices.Contains(out, n) {
			return nil, false
		}
		out = append(out, n)
	}
	return out, true
}

// offer makes a trade offer, if the rules allow it now.
func (g *Game) offer(seat int, move string) error {
	if g.Over || !g.Trading || g.Phase != PhaseRoll || seat != g.Turn || g.Offers >= maxOffers {
		return game.ErrIllegal
	}
	f := strings.Split(strings.TrimPrefix(move, "offer:"), ":")
	if len(f) != 5 {
		return game.ErrIllegal
	}
	to, err1 := strconv.Atoi(f[0])
	giveCash, err2 := strconv.Atoi(f[1])
	getCash, err3 := strconv.Atoi(f[3])
	give, ok1 := parseSquares(f[2])
	get, ok2 := parseSquares(f[4])
	if err1 != nil || err2 != nil || err3 != nil || !ok1 || !ok2 ||
		to < 0 || to >= len(g.Players) || to == seat || !g.solvent(to) ||
		giveCash < 0 || getCash < 0 || giveCash > g.Players[seat].Cash || getCash > g.Players[to].Cash ||
		len(give)+len(get) == 0 && giveCash+getCash == 0 {
		return game.ErrIllegal
	}
	tradable := func(owner int, sqs []int) bool {
		for _, sq := range sqs {
			if g.Owner[sq] != owner || g.built(sq) {
				return false
			}
		}
		return true
	}
	if !tradable(seat, give) || !tradable(to, get) {
		return game.ErrIllegal
	}
	g.Offer = &Offer{From: seat, To: to, GiveCash: giveCash, Give: give, GetCash: getCash, Get: get}
	g.Offers++
	g.Phase = PhaseTrade
	g.logf("@%d offered @%d a trade.", seat, to)
	return nil
}

// trade carries out the offer on the table.
func (g *Game) trade() {
	o := g.Offer
	g.transfer(o.From, o.To, o.GiveCash)
	g.transfer(o.To, o.From, o.GetCash)
	for _, sq := range o.Give {
		g.Owner[sq] = o.To
	}
	for _, sq := range o.Get {
		g.Owner[sq] = o.From
	}
	g.logf("@%d accepted @%d's offer.", o.To, o.From)
}

// Bankruptcy ------------------------------------------------------------------

// bankrupt takes seat out of the game. Its houses are sold to the bank;
// then the player it owes takes its cash, property and jail cards, or
// the bank takes them back.
func (g *Game) bankrupt(seat, creditor int) {
	if creditor >= 0 {
		g.logf("@%d went bankrupt; @%d takes everything.", seat, creditor)
	} else {
		g.logf("@%d went bankrupt.", seat)
	}
	if !g.retire(seat, creditor) {
		g.nextTurn()
	}
}

// retire hands over seat's things as bankrupt describes and reports
// whether that ended the game.
func (g *Game) retire(seat, creditor int) bool {
	p := &g.Players[seat]
	for sq, o := range g.Owner {
		if o != seat {
			continue
		}
		p.Cash += g.Houses[sq] * Board[sq].House / 2
		g.Houses[sq] = 0
		if creditor >= 0 {
			g.Owner[sq] = creditor
		} else {
			g.Owner[sq], g.Mortgaged[sq] = -1, false
		}
	}
	if creditor >= 0 {
		c := &g.Players[creditor]
		c.Cash += max(0, p.Cash)
		c.JailCards = append(c.JailCards, p.JailCards...)
	} else {
		for _, d := range p.JailCards {
			g.returnJailCard(d)
		}
	}
	p.Cash, p.JailCards, p.Bankrupt, p.InJail = 0, []string{}, true, false
	if g.Debt != nil && seat == g.Turn {
		g.Debt = nil
	}
	left := 0
	for i := range g.Players {
		if g.solvent(i) {
			left++
		}
	}
	if left == 1 {
		g.Over = true
		g.Phase = ""
		g.Auction, g.Offer, g.Debt = nil, nil, nil
		g.Winner = g.nextSolvent(seat, nil)
		return true
	}
	return false
}

// Drop takes seat out as if bankrupt to the bank: its property goes back
// up for sale and its turns are skipped. A trade offer to or from it
// lapses, its bid in an auction lapses, and money owed to it is owed to
// the bank instead. The last player left wins.
func (g *Game) Drop(seat int, _ *rand.Rand) *game.Result {
	if g.Over || !g.solvent(seat) {
		return g.Result()
	}
	if o := g.Offer; o != nil && (o.From == seat || o.To == seat) {
		g.Offer = nil
		g.Phase = PhaseRoll
	}
	if d := g.Debt; d != nil && d.To == seat {
		d.To = -1
	}
	g.logf("@%d left the game; the bank takes back their property.", seat)
	if g.retire(seat, -1) {
		return g.Result()
	}
	if a := g.Auction; a != nil {
		a.In[seat] = false
		if a.Bidder == seat {
			a.Bidder, a.High = -1, 0
		}
		if a.Turn == seat {
			g.nextBidder()
		}
		return nil
	}
	if seat == g.Turn {
		g.nextTurn()
	}
	return nil
}

// View ------------------------------------------------------------------------

// View is the whole game but the order of the decks.
type View struct {
	Limit     int      `json:"limit"`
	Trading   bool     `json:"trading"`
	Players   []Player `json:"players"`
	Worth     []int    `json:"worth"`
	Owner     [40]int  `json:"owner"`
	Houses    [40]int  `json:"houses"`
	Mortgaged [40]bool `json:"mortgaged"`
	Turn      int      `json:"turn"`
	Phase     string   `json:"phase"`
	Dice      [2]int   `json:"dice"`
	Again     bool     `json:"again"`
	Lap       int      `json:"lap"`
	Auction   *Auction `json:"auction,omitempty"`
	Debt      *Debt    `json:"debt,omitempty"`
	Offer     *Offer   `json:"offer,omitempty"`
	Drawn     string   `json:"drawn,omitempty"`
	Log       []string `json:"log"`
	// CanOffer says whether the viewer may make a trade offer now.
	CanOffer bool `json:"canOffer"`
}

func (g *Game) View(seat int) any {
	v := View{
		Limit: g.Limit, Trading: g.Trading, Players: g.Players, Owner: g.Owner, Houses: g.Houses, Mortgaged: g.Mortgaged,
		Turn: g.Turn, Phase: g.Phase, Dice: g.Dice, Again: g.Again, Lap: g.Lap, Auction: g.Auction, Debt: g.Debt,
		Offer: g.Offer, Drawn: g.Drawn, Log: g.Log,
		CanOffer: !g.Over && g.Trading && g.Phase == PhaseRoll && seat == g.Turn && g.Offers < maxOffers,
	}
	v.Worth = make([]int, len(g.Players))
	for i := range g.Players {
		v.Worth[i] = g.Worth(i)
	}
	return v
}

// Result names the last player solvent, or the richest when the laps ran
// out; Scores are what each player is worth.
func (g *Game) Result() *game.Result {
	if !g.Over {
		return nil
	}
	res := &game.Result{Winners: []int{}, Scores: make([]int, len(g.Players)), Reason: "finished"}
	if g.Winner >= 0 {
		res.Winners = []int{g.Winner}
	}
	for i := range g.Players {
		res.Scores[i] = g.Worth(i)
	}
	return res
}
