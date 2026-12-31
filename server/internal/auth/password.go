// Package auth holds the credentials logic: password hashing, session
// tokens and signed guest tokens.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/argon2"
)

// Argon2id parameters, following the OWASP recommendation for a small
// server: 19 MiB of memory, two passes, one thread.
const (
	argonMemory  = 19 * 1024
	argonTime    = 2
	argonThreads = 1
	argonKeyLen  = 32
	saltLen      = 16
)

var errBadHash = errors.New("auth: malformed password hash")

var b64 = base64.RawStdEncoding

// Hashing is slow and takes a lot of memory, on purpose. A hundred people
// signing in at once would need more of it than a small server has, and
// would leave nothing for the games being played. So they take turns: there
// are as many as there are processors, as more would finish no sooner.
var turns = make(chan struct{}, runtime.GOMAXPROCS(0))

// MaxWait is how long to wait for a turn. A variable so that tests needn't
// wait as long.
var MaxWait = 10 * time.Second

// ErrNoTurn is what every error of TakeTurn wraps: no password was hashed,
// whether for want of a turn or because whoever waited for it has left.
var ErrNoTurn = errors.New("auth: no turn at hashing passwords")

// ErrBusy is returned when so many passwords are waiting to be hashed that
// it isn't worth waiting for.
var ErrBusy = fmt.Errorf("%w: too many are waiting", ErrNoTurn)

// Turn is a turn at hashing passwords. It is the only way to do so.
type Turn struct{}

// TakeTurn waits for a turn, which must be ended.
func TakeTurn(ctx context.Context) (Turn, error) {
	wait := time.NewTimer(MaxWait)
	defer wait.Stop()
	select {
	case turns <- struct{}{}:
		return Turn{}, nil
	case <-wait.C:
		return Turn{}, ErrBusy
	case <-ctx.Done():
		return Turn{}, fmt.Errorf("%w: %w", ErrNoTurn, ctx.Err())
	}
}

// End lets the next one have a turn.
func (Turn) End() { <-turns }

// HashPassword is Hash in a turn of its own.
func HashPassword(ctx context.Context, password string) (string, error) {
	t, err := TakeTurn(ctx)
	if err != nil {
		return "", err
	}
	defer t.End()
	return t.Hash(password), nil
}

// CheckPassword is Check in a turn of its own.
func CheckPassword(ctx context.Context, hash, password string) (bool, error) {
	t, err := TakeTurn(ctx)
	if err != nil {
		return false, err
	}
	defer t.End()
	return t.Check(hash, password)
}

// Hash returns an argon2id hash of password in the PHC string
// format, e.g. $argon2id$v=19$m=19456,t=2,p=1$salt$key.
func (Turn) Hash(password string) string {
	salt := make([]byte, saltLen)
	rand.Read(salt)
	key := argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, argonMemory, argonTime, argonThreads, b64.EncodeToString(salt), b64.EncodeToString(key))
}

// Check reports whether password matches hash. The parameters are
// read from the hash, so hashes made with older settings keep working.
func (Turn) Check(hash, password string) (bool, error) {
	parts := strings.Split(hash, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false, errBadHash
	}
	var (
		version int
		memory  uint32
		time    uint32
		threads uint8
	)
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return false, errBadHash
	}
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &time, &threads); err != nil {
		return false, errBadHash
	}
	salt, err := b64.DecodeString(parts[4])
	if err != nil {
		return false, errBadHash
	}
	want, err := b64.DecodeString(parts[5])
	if err != nil {
		return false, errBadHash
	}
	got := argon2.IDKey([]byte(password), salt, time, memory, threads, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}

// dummyHash is checked against when an email is unknown, so a failed
// sign-in takes as long whether or not the account exists.
var dummyHash = sync.OnceValue(func() string { return Turn{}.Hash("nightlight") })

// CheckDummy spends the same time as Check and always fails.
func (t Turn) CheckDummy(password string) {
	t.Check(dummyHash(), password)
}
