package cards

import (
	"encoding/json"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestNames(t *testing.T) {
	deck := Deck()
	if len(deck) != 52 || !slices.IsSortedFunc(deck, Compare) {
		t.Fatalf("deck %v", deck)
	}
	seen := map[string]bool{}
	for _, c := range deck {
		s := c.String()
		if seen[s] {
			t.Fatalf("%s twice", s)
		}
		seen[s] = true
		if back, ok := Parse(s); !ok || back != c {
			t.Fatalf("%s reads back as %v", s, back)
		}
	}
	for s, want := range map[string]Card{"2C": {2, Clubs}, "TD": {Ten, Diamonds}, "QS": {Queen, Spades}, "AH": {Ace, Hearts}, "JC": {Jack, Clubs}, "KD": {King, Diamonds}} {
		if c, ok := Parse(s); !ok || c != want {
			t.Errorf("%s: %v", s, c)
		}
	}
	for _, bad := range []string{"", "Q", "QSS", "1S", "10S", "QX", "qs", "XS"} {
		if c, ok := Parse(bad); ok {
			t.Errorf("%q read as %v", bad, c)
		}
	}
	for _, bad := range []string{"", "X", "CC", "c"} {
		if _, ok := ParseSuit(bad); ok {
			t.Errorf("suit %q", bad)
		}
	}
}

func TestJSON(t *testing.T) {
	hand := []Card{{Queen, Spades}, {Ten, Diamonds}}
	data, err := json.Marshal(struct {
		Hand []Card `json:"hand"`
		Suit Suit   `json:"suit"`
	}{hand, Hearts})
	if err != nil || string(data) != `{"hand":["QS","TD"],"suit":"H"}` {
		t.Fatalf("%s %v", data, err)
	}
	var back struct {
		Hand []Card
		Suit Suit
	}
	if err := json.Unmarshal(data, &back); err != nil || !slices.Equal(back.Hand, hand) || back.Suit != Hearts {
		t.Fatalf("%+v %v", back, err)
	}
	for _, bad := range []string{`{"hand":["QX"]}`, `{"suit":"X"}`} {
		if err := json.Unmarshal([]byte(bad), &back); err == nil {
			t.Errorf("%s should not decode", bad)
		}
	}
}

func TestShuffled(t *testing.T) {
	a := Shuffled(rand.New(rand.NewPCG(1, 2)))
	b := Shuffled(rand.New(rand.NewPCG(1, 2)))
	c := Shuffled(rand.New(rand.NewPCG(3, 4)))
	if !slices.Equal(a, b) || slices.Equal(a, c) || slices.Equal(a, Deck()) {
		t.Fatal("a shuffle depends only on the generator")
	}
	Sort(a)
	if !slices.Equal(a, Deck()) {
		t.Fatal("a shuffled deck is still the whole deck")
	}
}

func TestHands(t *testing.T) {
	hand := []Card{{Ace, Hearts}, {2, Spades}, {King, Clubs}, {2, Diamonds}, {3, Clubs}}
	Sort(hand)
	if got := Strings(hand); !slices.Equal(got, []string{"3C", "KC", "2D", "2S", "AH"}) {
		t.Fatalf("clubs, diamonds, spades, hearts: %v", got)
	}
	hand, ok := Remove(hand, Card{2, Diamonds})
	if !ok || !slices.Equal(Strings(hand), []string{"3C", "KC", "2S", "AH"}) {
		t.Fatalf("remove: %v %v", hand, ok)
	}
	if _, ok := Remove(hand, Card{2, Diamonds}); ok {
		t.Fatal("it's gone")
	}
	hand, ok = Remove(hand, Card{3, Clubs})
	if !ok || !slices.Equal(Strings(hand), []string{"KC", "2S", "AH"}) {
		t.Fatalf("remove the first: %v %v", hand, ok)
	}
}
