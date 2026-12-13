package game

import (
	"maps"
	"testing"
)

func TestCheckOptions(t *testing.T) {
	info := Info{Name: "Chess", Options: []Option{
		{Key: "time", Label: "Time control", Default: "10", Choices: []Choice{{Value: "5"}, {Value: "10"}}},
		{Key: "side", Label: "Side", Default: "random", Choices: []Choice{{Value: "random"}, {Value: "white"}}},
	}}
	for _, c := range []struct {
		in   Options
		want Options // nil if in is refused
	}{
		{nil, Options{"time": "10", "side": "random"}},
		{Options{"time": "5"}, Options{"time": "5", "side": "random"}},
		{Options{"side": "white"}, Options{"time": "10", "side": "white"}}, // the first left out
		{Options{"time": "7"}, nil},
		{Options{"time": "5", "side": "black"}, nil},
		{Options{"colour": "white"}, nil},
	} {
		got, err := info.CheckOptions(c.in)
		if (err != nil) != (c.want == nil) || !maps.Equal(got, c.want) {
			t.Errorf("CheckOptions(%v) = %v, %v; want %v", c.in, got, err, c.want)
		}
	}
}
