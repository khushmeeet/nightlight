package mail

import (
	"bufio"
	"context"
	"net"
	"net/mail"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestCompose(t *testing.T) {
	from, _ := mail.ParseAddress("Nightlight <hello@nightlight.games>")
	msg := string(SMTP{}.compose(from, Message{
		To:      "ada@example.com",
		Subject: "Réinitialiser ton mot de passe",
		Text:    "Line one\nLine two\n",
	}))
	head, body, ok := strings.Cut(msg, "\r\n\r\n")
	if !ok {
		t.Fatalf("no blank line between headers and body:\n%q", msg)
	}
	headers := map[string]string{}
	for line := range strings.SplitSeq(head, "\r\n") {
		k, v, _ := strings.Cut(line, ": ")
		headers[k] = v
	}
	for k, want := range map[string]string{
		"From":                      `"Nightlight" <hello@nightlight.games>`,
		"To":                        "ada@example.com",
		"Subject":                   "=?utf-8?q?R=C3=A9initialiser_ton_mot_de_passe?=",
		"Content-Type":              "text/plain; charset=utf-8",
		"Content-Transfer-Encoding": "8bit",
		"MIME-Version":              "1.0",
	} {
		if headers[k] != want {
			t.Errorf("%s: %q, want %q", k, headers[k], want)
		}
	}
	if id := headers["Message-ID"]; !strings.HasPrefix(id, "<") || !strings.HasSuffix(id, "@nightlight.games>") {
		t.Errorf("Message-ID %q", id)
	}
	if _, err := time.Parse(time.RFC1123Z, headers["Date"]); err != nil {
		t.Errorf("Date: %v", err)
	}
	if body != "Line one\r\nLine two\r\n" {
		t.Errorf("body %q", body)
	}
}

// plainServer is an SMTP server without TLS. It answers one connection
// and records the commands it was sent.
func plainServer(t *testing.T) (port int, commands func() []string) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	done := make(chan []string, 1)
	go func() {
		var seen []string
		defer func() { done <- seen }()
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		conn.SetDeadline(time.Now().Add(5 * time.Second))
		r := bufio.NewReader(conn)
		reply := func(s string) { conn.Write([]byte(s + "\r\n")) }
		reply("220 plain ESMTP")
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			cmd, _, _ := strings.Cut(strings.TrimSpace(line), " ")
			seen = append(seen, strings.ToUpper(cmd))
			switch strings.ToUpper(cmd) {
			case "EHLO":
				reply("250-plain\r\n250 AUTH PLAIN")
			case "STARTTLS":
				reply("502 5.5.1 Not supported")
			case "AUTH":
				reply("235 2.7.0 Accepted")
			case "QUIT":
				reply("221 Bye")
				return
			default:
				reply("250 OK")
			}
		}
	}()
	_, p, _ := net.SplitHostPort(ln.Addr().String())
	port, _ = strconv.Atoi(p)
	return port, func() []string { return <-done }
}

func TestRefusesServersWithoutTLS(t *testing.T) {
	port, commands := plainServer(t)
	s := SMTP{Host: "127.0.0.1", Port: port, Username: "apikey", Password: "secret", From: "hello@nightlight.games"}
	err := s.Send(t.Context(), Message{To: "ada@example.com", Subject: "Hi", Text: "Hi"})
	if err == nil || !strings.Contains(err.Error(), "starttls") {
		t.Fatalf("want a STARTTLS error, got %v", err)
	}
	if seen := commands(); slices.Contains(seen, "AUTH") || slices.Contains(seen, "MAIL") {
		t.Fatalf("credentials or mail went out unencrypted: %v", seen)
	}
}

func TestBadFromAddress(t *testing.T) {
	err := SMTP{Host: "127.0.0.1", Port: 1, From: "not an address"}.Send(context.Background(), Message{To: "ada@example.com"})
	if err == nil || !strings.Contains(err.Error(), "from address") {
		t.Fatalf("got %v", err)
	}
}
