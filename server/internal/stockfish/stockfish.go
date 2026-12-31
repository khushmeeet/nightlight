// Package stockfish runs Stockfish chess engines as child processes and
// asks them for moves over the UCI protocol. It plays the chess bot's
// moves.
package stockfish

import (
	"bufio"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os/exec"
	"strings"
	"sync/atomic"
	"time"
)

// Timings. A table waits for its bot's move, so those it waits for are
// short.
const (
	// moveTime caps how long one search may think.
	moveTime = 300 * time.Millisecond
	// startTimeout is how long a process may take to start. That takes a
	// moment, or many seconds on a machine with little to spare; nobody
	// waits for all of it.
	startTimeout = 30 * time.Second
	// slotTimeout is how long a caller waits for a free process.
	slotTimeout = 2 * time.Second
	// restartPause is how long the pool waits to start a process again
	// after one failed to start.
	restartPause = time.Minute
)

// answerTimeout is how long a process may take to answer at all; one that
// takes longer is stopped and replaced. It is a variable so that tests
// needn't wait as long.
var answerTimeout = 3 * time.Second

var (
	errBusy = errors.New("stockfish: every engine is busy")
	errSlow = errors.New("stockfish: it is still starting")
	errDown = errors.New("stockfish: not starting it again yet")
)

// Pool hands out Stockfish processes, one search at a time each. It
// starts them when first needed and restarts any that fail. Its methods
// are safe to call from any goroutine.
type Pool struct {
	path string
	log  *slog.Logger
	// idle holds one entry per slot that isn't in use: a running process,
	// or nil for a slot whose process isn't started yet.
	idle chan *process
	// downUntil is when, as Unix nanoseconds, the pool may next try to
	// start a process after one failed to start.
	downUntil atomic.Int64
	// open ends when the pool is closed, so that no process goes on
	// starting.
	open  context.Context
	close context.CancelFunc
}

// New returns a pool of up to size Stockfish processes run from path.
func New(path string, size int, log *slog.Logger) *Pool {
	p := &Pool{path: path, log: cmp.Or(log, slog.New(slog.DiscardHandler)), idle: make(chan *process, size)}
	p.open, p.close = context.WithCancel(context.Background())
	for range size {
		p.idle <- nil
	}
	return p
}

// BestMove returns Stockfish's move, in UCI notation, for the side to
// move after moves are played from the starting position. skill is the
// Skill Level, 0 to 20, and depth caps the search in half-moves.
func (p *Pool) BestMove(moves []string, skill, depth int) (string, error) {
	var proc *process
	wait := time.NewTimer(slotTimeout)
	defer wait.Stop()
	select {
	case proc = <-p.idle:
	case <-wait.C:
		return "", errBusy
	}
	if proc == nil {
		var err error
		if proc, err = p.start(); err != nil {
			return "", err
		}
	}
	defer func() { p.idle <- proc }()
	m, err := proc.bestMove(moves, skill, depth)
	if err != nil {
		p.log.Warn("stockfish failed; restarting it", "err", err)
		proc.kill()
		proc = nil
	}
	return m, err
}

// start starts a process for the slot the caller has taken. If that takes
// long, it returns without it, and the process is there for whoever comes
// after it is ready. The slot is the caller's only if there is no error.
func (p *Pool) start() (*process, error) {
	if time.Now().UnixNano() < p.downUntil.Load() {
		p.idle <- nil
		return nil, errDown
	}
	type outcome struct {
		proc *process
		err  error
	}
	started, left := make(chan outcome), make(chan struct{})
	go func() {
		proc, err := start(p.open, p.path)
		if err != nil {
			if p.open.Err() == nil {
				p.downUntil.Store(time.Now().Add(restartPause).UnixNano())
				p.log.Error("start stockfish", "path", p.path, "err", err)
			}
			p.idle <- nil
		}
		select {
		case started <- outcome{proc, err}:
		case <-left:
			if err == nil {
				p.idle <- proc
			}
		}
	}()
	wait := time.NewTimer(answerTimeout)
	defer wait.Stop()
	select {
	case o := <-started:
		return o.proc, o.err
	case <-wait.C:
		close(left)
		return nil, errSlow
	}
}

// Close stops every process, waiting for searches under way to finish.
// The pool can't be used afterwards.
func (p *Pool) Close() {
	p.close()
	for range cap(p.idle) {
		if proc := <-p.idle; proc != nil {
			proc.kill()
		}
	}
}

// process is one running Stockfish.
type process struct {
	cmd   *exec.Cmd
	stdin io.WriteCloser
	lines chan string   // its output, closed when it ends
	stop  chan struct{} // closed to make the reader give up
	read  chan struct{} // closed when the reader has finished
}

// start starts a process and waits until it is ready.
func start(ctx context.Context, path string) (*process, error) {
	ctx, cancel := context.WithTimeout(ctx, startTimeout)
	defer cancel()
	cmd := exec.Command(path)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	p := &process{
		cmd:   cmd,
		stdin: stdin,
		lines: make(chan string, 64),
		stop:  make(chan struct{}),
		read:  make(chan struct{}),
	}
	go p.readLines(stdout)

	err = p.send("uci")
	if err == nil {
		_, err = p.await(ctx, "uciok")
	}
	if err == nil {
		err = p.send("isready")
	}
	if err == nil {
		_, err = p.await(ctx, "readyok")
	}
	if err != nil {
		p.kill()
		return nil, err
	}
	return p, nil
}

func (p *process) readLines(r io.Reader) {
	defer close(p.read)
	defer close(p.lines)
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		select {
		case p.lines <- sc.Text():
		case <-p.stop:
			return
		}
	}
}

func (p *process) bestMove(moves []string, skill, depth int) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), answerTimeout)
	defer cancel()
	position := "position startpos"
	if len(moves) > 0 {
		position += " moves " + strings.Join(moves, " ")
	}
	err := p.send(fmt.Sprintf("setoption name Skill Level value %d", skill), position, "isready")
	if err == nil {
		_, err = p.await(ctx, "readyok")
	}
	if err == nil {
		err = p.send(fmt.Sprintf("go depth %d movetime %d", depth, moveTime.Milliseconds()))
	}
	var line string
	if err == nil {
		line, err = p.await(ctx, "bestmove")
	}
	if err != nil {
		return "", err
	}
	f := strings.Fields(line)
	if len(f) < 2 || f[1] == "(none)" {
		return "", fmt.Errorf("stockfish: no move in %q", line)
	}
	return f[1], nil
}

// send writes commands, one to a line.
func (p *process) send(cmds ...string) error {
	_, err := io.WriteString(p.stdin, strings.Join(cmds, "\n")+"\n")
	return err
}

// await reads output until a line that starts with word, and returns it.
func (p *process) await(ctx context.Context, word string) (string, error) {
	begun := time.Now()
	for {
		select {
		case line, ok := <-p.lines:
			if !ok {
				return "", errors.New("stockfish: the process ended")
			}
			if line == word || strings.HasPrefix(line, word+" ") {
				return line, nil
			}
		case <-ctx.Done():
			return "", fmt.Errorf("stockfish: no %s in %s", word, time.Since(begun).Round(time.Millisecond))
		}
	}
}

// kill stops the process and waits for it to go.
func (p *process) kill() {
	close(p.stop)
	p.cmd.Process.Kill()
	<-p.read
	p.cmd.Wait()
}
