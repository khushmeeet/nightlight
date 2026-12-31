package crowd

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// server is the real server, run as a process of its own, as it is when
// deployed. It can be stopped and started again, or killed.
type server struct {
	binary string
	addr   string // the same for every run, as a deployed server's is
	env    []string
	log    io.Writer // gets everything the server logs, if set

	mu     sync.Mutex
	cmd    *exec.Cmd
	exited chan struct{} // closed once the process has gone
	err    error         // what it exited with
	errors []logged
	peak   int64         // the most memory any run has used, in bytes
	cpu    time.Duration // what past runs have used
}

// logged is an error the server logged.
type logged struct {
	at   time.Time
	line string
}

// newServer returns a server that isn't running yet, for the program at
// binary and the database at dbURL.
func newServer(binary, dbURL string, log io.Writer, env []string) (*server, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	addr := l.Addr().String()
	l.Close()
	s := &server{binary: binary, addr: addr, log: log}
	// Set as in production, but for the secret and the addresses. Each
	// player says where they connect from, as Fly's proxy does for them.
	s.env = append(os.Environ(),
		"DATABASE_URL="+dbURL,
		"NIGHTLIGHT_ADDR="+addr,
		"NIGHTLIGHT_BASE_URL=http://"+addr,
		"NIGHTLIGHT_SECRET=a-secret-only-the-crowd-ever-uses",
		"NIGHTLIGHT_TRUST_PROXY=true",
		"NIGHTLIGHT_TRUSTED_ORIGINS=",
		"NIGHTLIGHT_SMTP_HOST=",
		"NIGHTLIGHT_WEB_DIR=",
		"NIGHTLIGHT_DEV=",
	)
	s.env = append(s.env, env...)
	return s, nil
}

// start runs the server and waits until it is healthy.
func (s *server) start() error {
	cmd := exec.Command(s.binary)
	cmd.Env = s.env
	// A process group of its own, so that Ctrl-C stops the crowd first.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	out, err := cmd.StderrPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	exited := make(chan struct{})
	s.mu.Lock()
	s.cmd, s.exited, s.err = cmd, exited, nil
	s.mu.Unlock()
	go func() {
		s.read(out)
		err := cmd.Wait()
		s.mu.Lock()
		s.err = err
		s.cpu += cmd.ProcessState.UserTime() + cmd.ProcessState.SystemTime()
		s.mu.Unlock()
		close(exited)
	}()
	for deadline := time.Now().Add(60 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		select {
		case <-exited:
			return fmt.Errorf("the server didn't start: %v\n%s", s.err, strings.Join(s.lastErrors(5), "\n"))
		default:
		}
		if res, err := http.Get("http://" + s.addr + "/api/health"); err == nil {
			res.Body.Close()
			if res.StatusCode == http.StatusOK {
				return nil
			}
		}
	}
	return errors.New("the server started, but isn't healthy after a minute")
}

// read keeps the errors in what the server logs.
func (s *server) read(out io.Reader) {
	lines := bufio.NewReaderSize(out, 64<<10)
	for {
		line, err := lines.ReadString('\n')
		if line != "" {
			if s.log != nil {
				io.WriteString(s.log, line)
			}
			if isError(line) {
				s.mu.Lock()
				s.errors = append(s.errors, logged{time.Now(), strings.TrimSpace(line)})
				s.mu.Unlock()
			}
		}
		if err != nil {
			return
		}
	}
}

// isError reports whether a line the server logged is an error. Its own
// lines are JSON; anything else is the Go runtime's last words.
func isError(line string) bool {
	var l struct{ Level string }
	if json.Unmarshal([]byte(line), &l) != nil {
		return strings.TrimSpace(line) != ""
	}
	return l.Level == "ERROR"
}

// takeErrors returns the errors logged since it was last asked.
func (s *server) takeErrors() []logged {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.errors
	s.errors = nil
	return out
}

func (s *server) lastErrors(n int) []string {
	var out []string
	for _, e := range s.takeErrors() {
		out = append(out, e.line)
	}
	return out[max(0, len(out)-n):]
}

// hasExited reports whether the process has gone, and with what.
func (s *server) hasExited() (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	select {
	case <-s.exited:
		return true, s.err
	default:
		return false, nil
	}
}

// stop asks the server to stop, as a deploy does, and reports how long it
// took. Fly kills a machine that takes longer than 30 seconds.
func (s *server) stop() (time.Duration, error) {
	start := time.Now()
	s.measure()
	s.cmd.Process.Signal(syscall.SIGTERM)
	select {
	case <-s.exited:
		if s.err != nil {
			return 0, fmt.Errorf("the server stopped with %v", s.err)
		}
		return time.Since(start), nil
	case <-time.After(30 * time.Second):
		s.kill()
		return 0, errors.New("the server hadn't stopped after 30 seconds")
	}
}

// kill ends the server where it stands, as a crash does.
func (s *server) kill() {
	s.measure()
	s.cmd.Process.Kill()
	<-s.exited
}

// usage is what a server process uses.
type usage struct {
	memory int64 // bytes
	cpu    time.Duration
	conns  int // open files, most of them connections; -1 if unknown
}

// measure reads what the running server uses now, with the processor time
// of all its runs so far.
func (s *server) measure() usage {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cmd == nil || s.cmd.Process == nil {
		return usage{conns: -1}
	}
	pid := s.cmd.Process.Pid
	u := usage{cpu: s.cpu, conns: -1}
	// ps is the same on Linux and macOS.
	if out, err := exec.Command("ps", "-o", "rss=,time=", "-p", strconv.Itoa(pid)).Output(); err == nil {
		if f := strings.Fields(string(out)); len(f) == 2 {
			kb, _ := strconv.ParseInt(f[0], 10, 64)
			u.memory = kb << 10
			u.cpu += parseCPU(f[1])
		}
	}
	if files, err := os.ReadDir(fmt.Sprintf("/proc/%d/fd", pid)); err == nil {
		u.conns = len(files)
	}
	s.peak = max(s.peak, u.memory)
	return u
}

func (s *server) peakMemory() int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.peak
}

// parseCPU reads a time as ps writes it: [[days-]hours:]minutes:seconds.
func parseCPU(s string) time.Duration {
	var total float64
	if days, rest, ok := strings.Cut(s, "-"); ok {
		d, _ := strconv.ParseFloat(days, 64)
		total, s = d*24, rest
	}
	parts := strings.Split(s, ":")
	if len(parts) == 2 {
		parts = append([]string{"0"}, parts...)
	}
	for i, p := range parts {
		n, _ := strconv.ParseFloat(p, 64)
		if i == 0 {
			total += n
		} else {
			total = total*60 + n
		}
	}
	return time.Duration(total * float64(time.Second))
}
