package stockfish

import (
	"cmp"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// program finds Stockfish: NIGHTLIGHT_STOCKFISH if set, which must then
// work, or else stockfish on PATH, without which the test is skipped.
func program(t *testing.T) string {
	t.Helper()
	if p := os.Getenv("NIGHTLIGHT_STOCKFISH"); p != "" {
		path, err := exec.LookPath(p)
		if err != nil {
			t.Fatalf("NIGHTLIGHT_STOCKFISH: %v", err)
		}
		return path
	}
	path, err := exec.LookPath("stockfish")
	if err != nil {
		t.Skip("no stockfish on PATH; set NIGHTLIGHT_STOCKFISH to run this test")
	}
	return path
}

// scholarsMate leaves White a mate in one, h5f7.
var scholarsMate = []string{"e2e4", "e7e5", "f1c4", "b8c6", "d1h5", "g8f6"}

func TestBestMove(t *testing.T) {
	p := New(program(t), 1, nil)
	defer p.Close()
	if m, err := p.BestMove(scholarsMate, 20, 5); err != nil || m != "h5f7" {
		t.Fatalf("mate in one: %q, %v", m, err)
	}
	if m, err := p.BestMove(nil, 0, 5); err != nil || len(m) != 4 {
		t.Fatalf("an opening move: %q, %v", m, err)
	}
}

func TestRestartsAfterACrash(t *testing.T) {
	p := New(program(t), 1, nil)
	defer p.Close()
	if _, err := p.BestMove(nil, 0, 1); err != nil {
		t.Fatal(err)
	}
	proc := <-p.idle
	proc.cmd.Process.Kill()
	proc.cmd.Wait()
	p.idle <- proc

	// The dead process fails the next search, at most, and is replaced.
	p.BestMove(nil, 0, 1)
	if m, err := p.BestMove(scholarsMate, 20, 5); err != nil || m != "h5f7" {
		t.Fatalf("after a restart: %q, %v", m, err)
	}
}

func TestMissingProgram(t *testing.T) {
	p := New("/nonexistent/stockfish", 1, nil)
	defer p.Close()
	if _, err := p.BestMove(nil, 0, 1); err == nil || errors.Is(err, errDown) {
		t.Fatalf("starting a missing program: %v", err)
	}
	if _, err := p.BestMove(nil, 0, 1); !errors.Is(err, errDown) {
		t.Fatalf("it shouldn't try again straight away: %v", err)
	}
}

func TestManyAtOnce(t *testing.T) {
	p := New(program(t), 2, nil)
	defer p.Close()
	var wg sync.WaitGroup
	errs := make(chan error, 12)
	for range 6 {
		wg.Go(func() {
			for range 2 {
				if m, err := p.BestMove(scholarsMate, 20, 5); err != nil || m != "h5f7" {
					errs <- errors.Join(err, errors.New("got "+m))
				}
			}
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
}

func TestClose(t *testing.T) {
	p := New(program(t), 2, nil)
	if _, err := p.BestMove(nil, 0, 1); err != nil {
		t.Fatal(err)
	}
	a, b := <-p.idle, <-p.idle // one slot has a process, the other none yet
	p.idle <- a
	p.idle <- b
	proc := cmp.Or(a, b)
	p.Close()
	if proc.cmd.ProcessState == nil {
		t.Fatal("Close should stop the process")
	}
}

// fakeEngine writes a script that speaks just enough UCI, answering every
// search with the given line.
func fakeEngine(t *testing.T, answer string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "engine")
	script := `#!/bin/sh
while read -r line; do
	case "$line" in
	uci) echo "id name Fake"; echo uciok ;;
	isready) echo readyok ;;
	go*) echo "` + answer + `" ;;
	esac
done
`
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestSlowStart has an engine take its time to start, as on a machine with
// little to spare. Whoever asks for a move first doesn't wait for it, but
// it isn't given up either: once it has started, it plays.
func TestSlowStart(t *testing.T) {
	defer func(d time.Duration) { answerTimeout = d }(answerTimeout)
	answerTimeout = 200 * time.Millisecond
	path := fakeEngine(t, "bestmove e2e4")
	script, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	slow := strings.Replace(string(script), "#!/bin/sh\n", "#!/bin/sh\nsleep 1 >/dev/null\n", 1)
	if err := os.WriteFile(path, []byte(slow), 0o755); err != nil {
		t.Fatal(err)
	}

	p := New(path, 1, nil)
	start := time.Now()
	if m, err := p.BestMove(nil, 0, 1); !errors.Is(err, errSlow) {
		t.Fatalf("while it starts: %q, %v", m, err)
	}
	if took := time.Since(start); took > 800*time.Millisecond {
		t.Errorf("waited %v for it to start", took)
	}
	proc := <-p.idle
	p.idle <- proc
	if m, err := p.BestMove(nil, 0, 1); err != nil || m != "e2e4" {
		t.Fatalf("once it has started: %q, %v", m, err)
	}
	p.Close()

	// The server doesn't wait for it to start in order to stop.
	p = New(path, 1, nil)
	p.BestMove(nil, 0, 1)
	start = time.Now()
	p.Close()
	if took := time.Since(start); took > 500*time.Millisecond {
		t.Errorf("closing took %v", took)
	}
}

func TestBadAnswers(t *testing.T) {
	for _, answer := range []string{"bestmove (none)", "bestmove"} {
		p := New(fakeEngine(t, answer), 1, nil)
		if m, err := p.BestMove(nil, 0, 1); err == nil || !strings.Contains(err.Error(), "no move") {
			t.Errorf("%q: %q, %v", answer, m, err)
		}
		if proc := <-p.idle; proc != nil {
			t.Errorf("%q: the engine should be stopped after a bad answer", answer)
		}
		p.idle <- nil
		p.Close()
	}

	p := New(fakeEngine(t, "bestmove e2e4 ponder e7e5"), 1, nil)
	defer p.Close()
	if m, err := p.BestMove([]string{"g1f3"}, 0, 1); err != nil || m != "e2e4" {
		t.Fatalf("a good answer: %q, %v", m, err)
	}
}
