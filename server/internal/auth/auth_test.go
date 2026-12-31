package auth

import (
	"context"
	"errors"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestPasswordRoundTrip(t *testing.T) {
	hash, err := HashPassword(t.Context(), "correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(hash, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Fatalf("unexpected hash format: %s", hash)
	}
	if ok, err := CheckPassword(t.Context(), hash, "correct horse battery staple"); err != nil || !ok {
		t.Fatalf("right password: ok=%v err=%v", ok, err)
	}
	if ok, err := CheckPassword(t.Context(), hash, "Correct horse battery staple"); err != nil || ok {
		t.Fatalf("wrong password: ok=%v err=%v", ok, err)
	}
	if (Turn{}).Hash("same") == (Turn{}).Hash("same") {
		t.Fatal("two hashes of one password should differ by salt")
	}
}

func TestCheckPasswordRejectsMalformedHashes(t *testing.T) {
	for _, hash := range []string{
		"",
		"plain",
		"$argon2i$v=19$m=19456,t=2,p=1$c2FsdA$a2V5",
		"$argon2id$v=18$m=19456,t=2,p=1$c2FsdA$a2V5",
		"$argon2id$v=19$m=x,t=2,p=1$c2FsdA$a2V5",
		"$argon2id$v=19$m=19456,t=2,p=1$!!$a2V5",
	} {
		if _, err := CheckPassword(t.Context(), hash, "pw"); err == nil {
			t.Errorf("CheckPassword(%q) should fail", hash)
		}
	}
}

// TestPasswordsTakeTurns holds every turn there is. Whoever comes then has to
// wait, but not for ever, nor longer than they care to.
func TestPasswordsTakeTurns(t *testing.T) {
	defer func(d time.Duration) { MaxWait = d }(MaxWait)
	MaxWait = 50 * time.Millisecond

	// Each takes 19 MB while it lasts, and a processor.
	if cap(turns) > runtime.GOMAXPROCS(0) {
		t.Errorf("%d passwords are hashed at once, on %d processors", cap(turns), runtime.GOMAXPROCS(0))
	}
	var held []Turn
	for range cap(turns) {
		turn, err := TakeTurn(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		held = append(held, turn)
	}
	if _, err := HashPassword(t.Context(), "pw"); err != ErrBusy {
		t.Errorf("hashing with no turns left: %v", err)
	}
	if _, err := CheckPassword(t.Context(), "hash", "pw"); err != ErrBusy {
		t.Errorf("checking with no turns left: %v", err)
	}
	gone, leave := context.WithCancel(t.Context())
	leave()
	if _, err := HashPassword(gone, "pw"); !errors.Is(err, context.Canceled) || !errors.Is(err, ErrNoTurn) {
		t.Errorf("hashing for someone who has left: %v", err)
	}

	MaxWait = time.Minute
	hashed := make(chan error)
	go func() {
		_, err := HashPassword(t.Context(), "pw")
		hashed <- err
	}()
	held[0].End()
	if err := <-hashed; err != nil {
		t.Errorf("hashing once a turn is free: %v", err)
	}
	for _, turn := range held[1:] {
		turn.End()
	}
	if len(turns) != 0 {
		t.Errorf("%d turns never ended", len(turns))
	}
}

func TestHashToken(t *testing.T) {
	a, b := NewToken(), NewToken()
	if a == b || len(a) < 26 {
		t.Fatalf("tokens should be long and unique: %q %q", a, b)
	}
	if string(HashToken(a)) != string(HashToken(a)) || len(HashToken(a)) != 32 {
		t.Fatal("HashToken should be a stable SHA-256")
	}
}

func TestGuestToken(t *testing.T) {
	now := time.Date(2026, 12, 12, 20, 0, 0, 0, time.UTC)
	s := NewSigner([]byte("0123456789abcdef0123456789abcdef"))
	g := Guest{ID: "g1", Name: "Theo", Table: "rosy-wren-51", Expires: now.Add(time.Hour)}
	tok := s.GuestToken(g)

	got, err := s.ParseGuest(tok, now)
	if err != nil {
		t.Fatalf("ParseGuest: %v", err)
	}
	if got.ID != g.ID || got.Name != g.Name || got.Table != g.Table || !got.Expires.Equal(g.Expires) {
		t.Fatalf("got %+v, want %+v", got, g)
	}

	if _, err := s.ParseGuest(tok, now.Add(2*time.Hour)); err != ErrInvalidToken {
		t.Errorf("expired token: err = %v", err)
	}
	other := NewSigner([]byte("another key, just as long as the first"))
	if _, err := other.ParseGuest(tok, now); err != ErrInvalidToken {
		t.Errorf("token from another key: err = %v", err)
	}
	forged := NewSigner([]byte("0123456789abcdef0123456789abcdef")).GuestToken(Guest{ID: "g1", Name: "Mallory", Table: "rosy-wren-51", Expires: now.Add(time.Hour)})
	body, _, _ := strings.Cut(forged, ".")
	_, sig, _ := strings.Cut(tok, ".")
	if _, err := s.ParseGuest(body+"."+sig, now); err != ErrInvalidToken {
		t.Errorf("swapped body: err = %v", err)
	}
	for _, bad := range []string{"", "nodot", "a.b", tok + "x"} {
		if _, err := s.ParseGuest(bad, now); err != ErrInvalidToken {
			t.Errorf("ParseGuest(%q): err = %v", bad, err)
		}
	}
}
