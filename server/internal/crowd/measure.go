package crowd

import (
	"cmp"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"
)

// figures are what a run counts and times.
type figures struct {
	mu    sync.Mutex
	times map[string][]time.Duration
	count map[string]int
}

func newFigures() *figures {
	return &figures{times: map[string][]time.Duration{}, count: map[string]int{}}
}

func (f *figures) took(what string, d time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.times[what] = append(f.times[what], d)
}

func (f *figures) did(what string) { f.add(what, 1) }

func (f *figures) add(what string, n int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.count[what] += n
}

func (f *figures) counted(what string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.count[what]
}

// Timing is how long something took, over a run.
type Timing struct {
	What                    string
	Times                   int
	Median, P95, P99, Worst time.Duration
}

// timings sums up everything timed, slowest first.
func (f *figures) timings() []Timing {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []Timing
	for what, all := range f.times {
		all = slices.Sorted(slices.Values(all))
		at := func(share float64) time.Duration { return all[int(share*float64(len(all)-1))] }
		out = append(out, Timing{what, len(all), at(0.5), at(0.95), at(0.99), all[len(all)-1]})
	}
	slices.SortFunc(out, func(a, b Timing) int {
		return cmp.Or(-cmp.Compare(a.P95, b.P95), strings.Compare(a.What, b.What))
	})
	return out
}

func (f *figures) counts() map[string]int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return maps.Clone(f.count)
}

// Report is how a run went.
type Report struct {
	People, Members int
	Tables          int // the most open at once
	Took            time.Duration
	Counts          map[string]int
	Timings         []Timing
	Connections     int           // the most open at once
	Memory          int64         // the most the server used, in bytes
	CPU             time.Duration // what the server used in all
	Problems        []Problem
}

// Problem is something the crowd found wrong.
type Problem struct {
	At    time.Duration // into the run
	What  string
	Story []string // what happened at the table before it, if it was at one
	Again int      // how many more there were like it
}

// Timing returns the timing of what, or one of nothing.
func (r *Report) Timing(what string) Timing {
	for _, t := range r.Timings {
		if t.What == what {
			return t
		}
	}
	return Timing{What: what}
}

// Print writes the report for people to read.
func (r *Report) Print(w io.Writer) {
	seconds := r.Took.Seconds()
	fmt.Fprintf(w, "\n%d people (%d members) at up to %d tables played for %v\n", r.People, r.Members, r.Tables, r.Took.Round(time.Second))
	fmt.Fprintf(w, "  %d moves (%.0f a second), %d by bots, %d games finished\n",
		r.Counts["move"]+r.Counts["bot move"], float64(r.Counts["move"]+r.Counts["bot move"])/seconds, r.Counts["bot move"], r.Counts["game over"])
	fmt.Fprintf(w, "  the server used up to %d MB and %.0f%% of a processor, with up to %d connections\n\n",
		r.Memory>>20, 100*r.CPU.Seconds()/seconds, r.Connections)

	fmt.Fprintf(w, "  %-34s %8s %9s %9s %9s %9s\n", "how long it took", "times", "median", "95%", "99%", "worst")
	for _, t := range r.Timings {
		fmt.Fprintf(w, "  %-34s %8d %9s %9s %9s %9s\n", t.What, t.Times, short(t.Median), short(t.P95), short(t.P99), short(t.Worst))
	}

	fmt.Fprintf(w, "\n  what happened\n")
	for _, what := range slices.Sorted(maps.Keys(r.Counts)) {
		fmt.Fprintf(w, "  %-34s %8d\n", what, r.Counts[what])
	}

	if len(r.Problems) == 0 {
		fmt.Fprintf(w, "\nNothing went wrong.\n")
		return
	}
	fmt.Fprintf(w, "\n%d kinds of problem:\n", len(r.Problems))
	for _, p := range r.Problems {
		fmt.Fprintf(w, "\n%v: %s\n", p.At.Round(time.Millisecond), p.What)
		if p.Again > 0 {
			fmt.Fprintf(w, "    ...and %d more like it\n", p.Again)
		}
		for _, line := range p.Story {
			fmt.Fprintf(w, "    %s\n", line)
		}
	}
}

// short writes a duration in milliseconds or seconds.
func short(d time.Duration) string {
	if d < time.Second {
		return fmt.Sprintf("%.1fms", float64(d)/float64(time.Millisecond))
	}
	return fmt.Sprintf("%.2fs", d.Seconds())
}
