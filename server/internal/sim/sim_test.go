package sim

import (
	"flag"
	"fmt"
	"maps"
	"runtime"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/khushmeeet/nightlight/server/internal/game"
)

var (
	runs   = flag.Int("sim.runs", 2, "how many evenings to play of each game")
	from   = flag.Uint64("sim.from", 1, "the seed of the first evening")
	hunt   = flag.Duration("sim.for", 0, "play evenings for about this long, shared between the games, instead of counting them")
	seed   = flag.Uint64("sim.seed", 0, "play only the evening with this seed")
	only   = flag.String("sim.game", "", "play only this game")
	storms = flag.String("sim.storms", "both", "yes, no or both: whether the server and database have trouble")
)

// TestEvenings plays every game with simulated people, half the time with
// the server and database in trouble. See the package comment for how to
// play one again.
func TestEvenings(t *testing.T) {
	games := gamesUnderTest()
	infos := slices.DeleteFunc(games.Infos(), func(info game.Info) bool { return *only != "" && info.ID != *only })
	if len(infos) == 0 {
		t.Fatalf("there is no game called %q", *only)
	}
	// Only so many games are played at once, and the rest wait their turn:
	// each gets a share of the time that lets them all have one.
	atOnce := min(len(infos), runtime.GOMAXPROCS(0))
	share := *hunt * time.Duration(atOnce) / time.Duration(len(infos))
	for _, info := range infos {
		t.Run(info.ID, func(t *testing.T) {
			t.Parallel()
			start := time.Now()
			stats := map[string]int{}
			audited := 0
			evenings := 0
			for i := 0; *hunt == 0 && i < *runs || time.Since(start) < share; i++ {
				s := *from + uint64(i)
				if *seed != 0 {
					s = *seed
				}
				stormy := s%2 == 0 // so that a seed says it all
				if *storms == "yes" && !stormy || *storms == "no" && stormy {
					continue
				}
				var out outcome
				synctest.Test(t, func(t *testing.T) { out = run(t, games, info.ID, s, stormy) })
				if out.problem != "" {
					last := 60
					if *seed != 0 {
						last = len(out.log)
					}
					t.Fatalf("seed %d: %s\n\nWhat happened:\n%s\n\nPlay it again with: go test ./internal/sim -sim.game %s -sim.seed %d",
						s, out.problem, strings.Join(out.log[max(0, len(out.log)-last):], "\n"), info.ID, s)
				}
				evenings++
				audited += out.audited
				for k, n := range out.stats {
					stats[k] += n
				}
				if *seed != 0 {
					t.Logf("seed %d:\n%s", s, strings.Join(out.log, "\n"))
					break
				}
			}
			if evenings == 0 {
				t.Fatal("nobody played")
			}
			var line []string
			for _, k := range slices.Sorted(maps.Keys(stats)) {
				line = append(line, fmt.Sprintf("%s %d", k, stats[k]))
			}
			t.Logf("%d evenings, %d positions judged; %s", evenings, audited, strings.Join(line, ", "))
		})
	}
}
