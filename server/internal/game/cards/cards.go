// Package cards is the standard 52-card deck the card games share.
//
// A card is written as its rank and suit, such as "QS" for the queen of
// spades or "TD" for the ten of diamonds, and encodes to JSON that way.
package cards

import (
	"cmp"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
)

// Suit is a card's suit. Suits sort clubs, diamonds, spades, hearts, so
// a sorted hand alternates colours.
type Suit uint8

const (
	Clubs Suit = iota
	Diamonds
	Spades
	Hearts
)

// Suits lists the four suits in sort order.
var Suits = []Suit{Clubs, Diamonds, Spades, Hearts}

const suitLetters = "CDSH"

func (s Suit) String() string { return suitLetters[s : s+1] }

func (s Suit) MarshalText() ([]byte, error) { return []byte(s.String()), nil }

func (s *Suit) UnmarshalText(b []byte) error {
	v, ok := ParseSuit(string(b))
	if !ok {
		return fmt.Errorf("cards: bad suit %q", b)
	}
	*s = v
	return nil
}

// ParseSuit reads a suit letter: C, D, S or H.
func ParseSuit(s string) (Suit, bool) {
	if len(s) != 1 {
		return 0, false
	}
	i := strings.IndexByte(suitLetters, s[0])
	return Suit(i), i >= 0
}

// Rank is a card's rank, from 2 up to the ace at 14.
type Rank uint8

const (
	Ten   Rank = 10
	Jack  Rank = 11
	Queen Rank = 12
	King  Rank = 13
	Ace   Rank = 14
)

const rankLetters = "23456789TJQKA"

func (r Rank) String() string { return rankLetters[r-2 : r-1] }

// Card is one playing card.
type Card struct {
	Rank Rank
	Suit Suit
}

func (c Card) String() string { return c.Rank.String() + c.Suit.String() }

func (c Card) MarshalText() ([]byte, error) { return []byte(c.String()), nil }

func (c *Card) UnmarshalText(b []byte) error {
	v, ok := Parse(string(b))
	if !ok {
		return fmt.Errorf("cards: bad card %q", b)
	}
	*c = v
	return nil
}

// Parse reads a card such as "QS".
func Parse(s string) (Card, bool) {
	if len(s) != 2 {
		return Card{}, false
	}
	r := strings.IndexByte(rankLetters, s[0])
	suit, ok := ParseSuit(s[1:])
	if r < 0 || !ok {
		return Card{}, false
	}
	return Card{Rank: Rank(r + 2), Suit: suit}, true
}

// Compare orders cards by suit, then rank.
func Compare(a, b Card) int {
	return cmp.Or(cmp.Compare(a.Suit, b.Suit), cmp.Compare(a.Rank, b.Rank))
}

// Deck returns the 52 cards in sort order.
func Deck() []Card {
	deck := make([]Card, 0, 52)
	for _, s := range Suits {
		for r := Rank(2); r <= Ace; r++ {
			deck = append(deck, Card{r, s})
		}
	}
	return deck
}

// Shuffled returns a freshly shuffled deck.
func Shuffled(rng *rand.Rand) []Card {
	deck := Deck()
	rng.Shuffle(len(deck), func(i, j int) { deck[i], deck[j] = deck[j], deck[i] })
	return deck
}

// Sort puts a hand in suit, then rank order.
func Sort(hand []Card) { slices.SortFunc(hand, Compare) }

// Remove returns hand without c, and whether c was in it. It reuses
// hand's storage.
func Remove(hand []Card, c Card) ([]Card, bool) {
	i := slices.Index(hand, c)
	if i < 0 {
		return hand, false
	}
	return slices.Delete(hand, i, i+1), true
}

// Strings writes cards out, such as for a list of moves.
func Strings(cs []Card) []string {
	out := make([]string, len(cs))
	for i, c := range cs {
		out[i] = c.String()
	}
	return out
}

// CheckDeck says what is wrong if piles don't hold each of the 52 cards
// once.
func CheckDeck(piles ...[]Card) error {
	n := 0
	for _, p := range piles {
		n += len(p)
	}
	if n != 52 {
		return fmt.Errorf("%d cards in play, not 52", n)
	}
	return CheckUnique(piles...)
}

// CheckUnique says which card is in piles twice, or isn't one of the 52.
func CheckUnique(piles ...[]Card) error {
	seen := make(map[Card]bool, 52)
	for _, p := range piles {
		for _, c := range p {
			if c.Rank < 2 || c.Rank > Ace || c.Suit > Hearts {
				return fmt.Errorf("rank %d of suit %d is no card", c.Rank, c.Suit)
			}
			if seen[c] {
				return fmt.Errorf("%s is in play twice", c)
			}
			seen[c] = true
		}
	}
	return nil
}
