package landlord

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"

	"github.com/khushmeeet/nightlight/server/internal/game"
)

// reserve is the cash the bot likes to keep back for rent.
const reserve = 150

// BotMove plays a sensible, unadventurous game. It buys what it can
// afford while keeping some cash back, bids up to a square's price (more
// for one that completes a colour group, its own or someone else's),
// builds and pays off mortgages when it has cash to spare, raises money
// by mortgaging before selling houses, and accepts trades that leave it
// better off. Once a turn it offers a trade that completes one of its
// colour groups: a swap that completes the other player's too, or cash.
func (Engine) BotMove(gg game.Game, seat int, _ *rand.Rand) string {
	g := gg.(*Game)
	legal := g.Legal(seat)
	p := &g.Players[seat]
	switch g.Phase {
	case PhaseTrade:
		if g.tradeGain(seat) > 0 {
			return "accept"
		}
		return "reject"
	case PhaseAuction:
		a := g.Auction
		bid := a.High + 10
		if bid <= g.worthTo(seat, a.Square) && p.Cash-bid >= reserve/3 && slices.Contains(legal, "bid:"+strconv.Itoa(bid)) {
			return "bid:" + strconv.Itoa(bid)
		}
		return "pass"
	case PhaseBuy:
		price := Board[p.Pos].Price
		if slices.Contains(legal, "buy") && (p.Cash-price >= reserve || g.completes(seat, p.Pos)) {
			return "buy"
		}
		return "auction"
	case PhaseDebt:
		if slices.Contains(legal, "pay") {
			return "pay"
		}
		if m := g.raiseMoney(seat, legal); m != "" {
			return m
		}
		return "bankrupt"
	}

	if p.InJail {
		if slices.Contains(legal, "card") {
			return "card"
		}
		// Early on, get out and buy; later, jail is a safe place to sit.
		if slices.Contains(legal, "pay") && g.unowned() > 12 {
			return "pay"
		}
		return "roll"
	}
	if g.Trading && g.Offers == 0 {
		if m := g.botOffer(seat); m != "" {
			return m
		}
	}
	for _, m := range legal {
		if sq, ok := strings.CutPrefix(m, "unmortgage:"); ok {
			n, _ := strconv.Atoi(sq)
			if p.Cash-unmortgageCost(n) >= 2*reserve {
				return m
			}
		}
	}
	for _, m := range legal {
		if sq, ok := strings.CutPrefix(m, "build:"); ok {
			n, _ := strconv.Atoi(sq)
			if p.Cash-Board[n].House >= 2*reserve {
				return m
			}
		}
	}
	return "roll"
}

func (g *Game) unowned() int {
	n := 0
	for sq, o := range g.Owner {
		if ownable(sq) && o < 0 {
			n++
		}
	}
	return n
}

// completes reports whether owning sq would give seat its whole colour
// group.
func (g *Game) completes(seat, sq int) bool {
	if Board[sq].Kind != KindStreet {
		return false
	}
	for _, o := range groups[Board[sq].Group] {
		if o != sq && g.Owner[o] != seat {
			return false
		}
	}
	return true
}

// worthTo is the most the bot would pay for sq: its price, half as much
// again to stop another player completing a group, twice it to complete
// its own.
func (g *Game) worthTo(seat, sq int) int {
	v := Board[sq].Price
	if g.completes(seat, sq) {
		return 2 * v
	}
	for i := range g.Players {
		if i != seat && g.solvent(i) && g.completes(i, sq) {
			return v * 3 / 2
		}
	}
	return v
}

// raiseMoney picks a way to raise cash: mortgaging a lone street or a
// station first, then selling houses, then mortgaging anything left.
func (g *Game) raiseMoney(seat int, legal []string) string {
	var mortgages, sells []int
	for _, m := range legal {
		verb, arg, _ := strings.Cut(m, ":")
		n, _ := strconv.Atoi(arg)
		switch verb {
		case "mortgage":
			mortgages = append(mortgages, n)
		case "sell":
			sells = append(sells, n)
		}
	}
	for _, sq := range mortgages {
		if Board[sq].Kind != KindStreet || !g.ownsGroup(seat, Board[sq].Group) {
			return "mortgage:" + strconv.Itoa(sq)
		}
	}
	if len(sells) > 0 {
		return "sell:" + strconv.Itoa(sells[len(sells)-1])
	}
	if len(mortgages) > 0 {
		return "mortgage:" + strconv.Itoa(mortgages[0])
	}
	return ""
}

// tradeGain is how much better off the offer on the table leaves seat,
// counting property at its price, with a bonus for completing a group
// and a cost for completing the other player's.
func (g *Game) tradeGain(seat int) int {
	o := g.Offer
	value := func(sqs []int) int {
		v := 0
		for _, sq := range sqs {
			if g.Mortgaged[sq] {
				v += Board[sq].Price / 2
			} else {
				v += Board[sq].Price
			}
		}
		return v
	}
	gain := o.GiveCash - o.GetCash + value(o.Give) - value(o.Get)
	after := *g
	for _, sq := range o.Give {
		after.Owner[sq] = o.To
	}
	for _, sq := range o.Get {
		after.Owner[sq] = o.From
	}
	for grp := range groups {
		if after.ownsGroup(seat, grp) && !g.ownsGroup(seat, grp) {
			gain += 400
		}
		if after.ownsGroup(o.From, grp) && !g.ownsGroup(o.From, grp) {
			gain -= 300
		}
	}
	return gain
}

// botOffer looks for a street another player owns that would complete
// one of seat's groups. It offers a swap for a street that completes one
// of theirs if it has one, or else twice the price if it can spare it.
func (g *Game) botOffer(seat int) string {
	missing := func(who, owner int) []int {
		var out []int
		for sq := range Board {
			if g.Owner[sq] == owner && !g.built(sq) && !g.Mortgaged[sq] && g.completes(who, sq) {
				out = append(out, sq)
			}
		}
		return out
	}
	cash := g.Players[seat].Cash
	for other := range g.Players {
		if other == seat || !g.solvent(other) {
			continue
		}
		need := missing(seat, other)
		if len(need) == 0 {
			continue
		}
		// A street of another group: swapping within one group helps nobody.
		give := slices.DeleteFunc(missing(other, seat), func(sq int) bool { return Board[sq].Group == Board[need[0]].Group })
		if len(give) > 0 {
			return fmt.Sprintf("offer:%d:0:%d:0:%d", other, give[0], need[0])
		}
		if price := 2 * Board[need[0]].Price; cash-price >= 2*reserve {
			return fmt.Sprintf("offer:%d:%d::0:%d", other, price, need[0])
		}
	}
	return ""
}
