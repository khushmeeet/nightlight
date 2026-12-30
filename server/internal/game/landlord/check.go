package landlord

import (
	"fmt"
	"math/rand/v2"
	"slices"

	"github.com/khushmeeet/nightlight/server/internal/game"
)

// Check says what is wrong with a state the rules can't lead to: property
// nobody may hold, houses built unevenly, cards missing from a deck, or a
// phase without what it is about. See game.Checker.
func (g *Game) Check() error {
	if err := g.checkPlayers(); err != nil {
		return err
	}
	if err := g.checkProperty(); err != nil {
		return err
	}
	solvent := 0
	for i := range g.Players {
		if g.solvent(i) {
			solvent++
		}
	}
	if g.Over {
		if g.Phase != "" || g.Winner < 0 || !g.solvent(g.Winner) {
			return fmt.Errorf("over in phase %q, won by seat %d", g.Phase, g.Winner)
		}
		return nil
	}
	a, d, o := g.Auction, g.Debt, g.Offer
	switch {
	case solvent < 2:
		return fmt.Errorf("the game goes on with %d players", solvent)
	case !g.in(g.Turn) && a == nil: // an auction goes on if whoever began it leaves
		return fmt.Errorf("seat %d is to move", g.Turn)
	case (a != nil) != (g.Phase == PhaseAuction), (d != nil) != (g.Phase == PhaseDebt), (o != nil) != (g.Phase == PhaseTrade):
		return fmt.Errorf("phase %s with auction %+v, debt %+v and offer %+v", g.Phase, a, d, o)
	case a != nil:
		if !g.in(a.Turn) || !a.In[a.Turn] || a.Turn == a.Bidder || g.Owner[a.Square] >= 0 || !ownable(a.Square) {
			return fmt.Errorf("auction %+v of a square owned by %d", a, g.Owner[a.Square])
		}
		if (a.Bidder < 0) != (a.High == 0) || a.Bidder >= 0 && (!g.in(a.Bidder) || !a.In[a.Bidder] || a.High > g.Players[a.Bidder].Cash) {
			return fmt.Errorf("auction %+v led by a bidder who can't pay", a)
		}
	case d != nil:
		if d.Amount <= 0 || d.To == g.Turn || d.To >= 0 && !g.in(d.To) {
			return fmt.Errorf("debt %+v on seat %d's turn", d, g.Turn)
		}
	case o != nil:
		if o.From != g.Turn || o.To == o.From || !g.in(o.To) || o.GiveCash > g.Players[o.From].Cash || o.GetCash > g.Players[o.To].Cash {
			return fmt.Errorf("offer %+v on seat %d's turn", o, g.Turn)
		}
	case g.Phase == PhaseBuy:
		if sq := g.Players[g.Turn].Pos; !ownable(sq) || g.Owner[sq] >= 0 {
			return fmt.Errorf("square %d is for sale, but seat %d owns it", sq, g.Owner[sq])
		}
	case g.Phase != PhaseRoll:
		return fmt.Errorf("phase %q", g.Phase)
	}
	return nil
}

// in reports whether seat is a player still in the game.
func (g *Game) in(seat int) bool { return seat >= 0 && seat < len(g.Players) && g.solvent(seat) }

func (g *Game) checkPlayers() error {
	held := map[string]int{}
	for i, p := range g.Players {
		for _, d := range p.JailCards {
			held[d]++
		}
		switch {
		case p.Cash < 0 || p.Pos < 0 || p.Pos >= len(Board):
			return fmt.Errorf("seat %d has $%d on square %d", i, p.Cash, p.Pos)
		case p.InJail && p.Pos != jailSquare:
			return fmt.Errorf("seat %d is in jail on square %d", i, p.Pos)
		case p.JailTries < 0 || p.JailTries > 2:
			return fmt.Errorf("seat %d has tried to leave jail %d times", i, p.JailTries)
		case p.Bankrupt && (p.Cash > 0 || len(p.JailCards) > 0):
			return fmt.Errorf("seat %d is bankrupt with $%d and the cards %v", i, p.Cash, p.JailCards)
		}
	}
	// Each deck is whole but for its jail card while a player holds that.
	for _, deck := range []struct {
		name  string
		order []int
		cards []Card
	}{{KindLuck, g.Luck, luckCards}, {KindPost, g.Post, postCards}} {
		for i, c := range deck.cards {
			n := 0
			for _, k := range deck.order {
				if k == i {
					n++
				}
			}
			if c.Do == doJailCard {
				n += held[deck.name]
			}
			if n != 1 {
				return fmt.Errorf("%d copies of the %s card %q", n, deck.name, c.Text)
			}
		}
	}
	return nil
}

func (g *Game) checkProperty() error {
	for sq, o := range g.Owner {
		switch {
		case o < -1 || o >= 0 && (!g.in(o) || !ownable(sq)):
			return fmt.Errorf("seat %d owns %s", o, Board[sq].Name)
		case o < 0 && (g.Mortgaged[sq] || g.Houses[sq] != 0):
			return fmt.Errorf("nobody owns %s, but it has %d houses and mortgaged is %v", Board[sq].Name, g.Houses[sq], g.Mortgaged[sq])
		}
	}
	for _, grp := range groups {
		var houses []int
		owned, mortgaged := g.Owner[grp[0]] >= 0, false
		for _, sq := range grp {
			houses = append(houses, g.Houses[sq])
			owned = owned && g.Owner[sq] == g.Owner[grp[0]]
			mortgaged = mortgaged || g.Mortgaged[sq]
		}
		low, high := slices.Min(houses), slices.Max(houses)
		if low < 0 || high > hotel || high-low > 1 || high > 0 && (!owned || mortgaged) {
			return fmt.Errorf("houses %v on %s and its group, all owned by one player %v, mortgaged %v", houses, Board[grp[0]].Name, owned, mortgaged)
		}
	}
	return nil
}

// Reshuffle shuffles the order of the two decks. See game.Secrets.
func (g *Game) Reshuffle(_ int, rng *rand.Rand) {
	game.Mix(rng, g.Luck)
	game.Mix(rng, g.Post)
}
