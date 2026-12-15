package poker

import (
	"github.com/khushmeeet/nightlight/server/internal/game/cards"
)

// Categories of poker hand, weakest first.
const (
	HighCard = iota
	OnePair
	TwoPair
	Trips
	Straight
	Flush
	FullHouse
	Quads
	StraightFlush
)

var categoryNames = [...]string{
	"High card", "Pair", "Two pair", "Three of a kind", "Straight", "Flush", "Full house", "Four of a kind", "Straight flush",
}

// Score ranks a five-card hand: a higher score is a better hand, and
// equal scores tie. The category sits above five ranks, four bits each.
type Score uint32

// Category is the kind of hand a score is.
func (s Score) Category() int { return int(s >> 20) }

// Name is the hand's kind in words, such as "Full house".
func (s Score) Name() string {
	if s == score(StraightFlush, cards.Ace) {
		return "Royal flush"
	}
	return categoryNames[s.Category()]
}

func score(category int, ranks ...cards.Rank) Score {
	s := Score(category)
	for i := range 5 {
		s <<= 4
		if i < len(ranks) {
			s |= Score(ranks[i])
		}
	}
	return s
}

// eval5 scores five cards.
func eval5(hand *[5]cards.Card) Score {
	var counts [15]uint8
	flush := true
	for i, c := range hand {
		counts[c.Rank]++
		if i > 0 && c.Suit != hand[0].Suit {
			flush = false
		}
	}
	// Ranks ordered by how many there are, then how high.
	var ranks [5]cards.Rank
	var sizes [5]uint8
	n := 0
	for size := uint8(4); size >= 1; size-- {
		for r := cards.Ace; r >= 2; r-- {
			if counts[r] == size {
				ranks[n], sizes[n] = r, size
				n++
			}
		}
	}

	straight := false
	var top cards.Rank
	if n == 5 {
		switch {
		case ranks[0]-ranks[4] == 4:
			straight, top = true, ranks[0]
		case ranks[0] == cards.Ace && ranks[1] == 5:
			straight, top = true, 5 // the wheel: A-2-3-4-5
		}
	}
	switch {
	case straight && flush:
		return score(StraightFlush, top)
	case sizes[0] == 4:
		return score(Quads, ranks[:n]...)
	case sizes[0] == 3 && sizes[1] == 2:
		return score(FullHouse, ranks[:n]...)
	case flush:
		return score(Flush, ranks[:n]...)
	case straight:
		return score(Straight, top)
	case sizes[0] == 3:
		return score(Trips, ranks[:n]...)
	case sizes[0] == 2 && sizes[1] == 2:
		return score(TwoPair, ranks[:n]...)
	case sizes[0] == 2:
		return score(OnePair, ranks[:n]...)
	}
	return score(HighCard, ranks[:n]...)
}

// Best scores the best five cards of five to seven.
func Best(cs []cards.Card) Score {
	var best Score
	var hand [5]cards.Card
	// Try leaving out each pair of cards i and j (the same card twice
	// leaves out one); with five cards there is nothing to leave out.
	n := len(cs)
	if n == 5 {
		copy(hand[:], cs)
		return eval5(&hand)
	}
	for i := range n {
		for j := i; j < n; j++ {
			if (n == 6) != (i == j) {
				continue
			}
			k := 0
			for x, c := range cs {
				if x != i && x != j {
					hand[k] = c
					k++
				}
			}
			best = max(best, eval5(&hand))
		}
	}
	return best
}
