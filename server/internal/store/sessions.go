package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// Session is one signed-in device. The token itself is never stored, only
// its hash.
type Session struct {
	ID         int64     `db:"id"`
	UserID     int64     `db:"user_id"`
	Device     string    `db:"device"`
	CreatedAt  time.Time `db:"created_at"`
	LastUsedAt time.Time `db:"last_used_at"`
	ExpiresAt  time.Time `db:"expires_at"`
}

const sessionColumns = `id, user_id, device, created_at, last_used_at, expires_at`

// CreateSession signs a member in on a device. It takes the member as loaded
// when their password was checked, and returns ErrNotFound if the password
// was changed meanwhile. The lock makes it wait for a change under way, which
// in turn waits for it before it signs out every session.
func (s *Store) CreateSession(ctx context.Context, u User, tokenHash []byte, device string, ttl time.Duration) (Session, error) {
	return getOne[Session](ctx, s.pool, `
		INSERT INTO sessions (user_id, token_hash, device, expires_at)
		SELECT id, $3, $4, now() + make_interval(secs => $5)
		FROM users WHERE id = $1 AND password_hash = $2 FOR SHARE
		RETURNING `+sessionColumns,
		u.ID, u.PasswordHash, tokenHash, device, ttl.Seconds())
}

// SessionByToken returns the unexpired session with the given token hash
// and its member.
func (s *Store) SessionByToken(ctx context.Context, tokenHash []byte) (Session, User, error) {
	var (
		sess Session
		u    User
	)
	err := s.pool.QueryRow(ctx, `
		SELECT s.id, s.user_id, s.device, s.created_at, s.last_used_at, s.expires_at,
		       u.id, u.handle, u.display_name, u.avatar_colour, u.email, u.password_hash, u.created_at, u.last_seen_at
		FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = $1 AND s.expires_at > now()`, tokenHash).Scan(
		&sess.ID, &sess.UserID, &sess.Device, &sess.CreatedAt, &sess.LastUsedAt, &sess.ExpiresAt,
		&u.ID, &u.Handle, &u.DisplayName, &u.AvatarColour, &u.Email, &u.PasswordHash, &u.CreatedAt, &u.LastSeenAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return sess, u, ErrNotFound
	}
	return sess, u, err
}

// TouchSession marks a session as used now and extends its expiry, and
// records the member as seen.
func (s *Store) TouchSession(ctx context.Context, sess Session, ttl time.Duration) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE sessions SET last_used_at = now(), expires_at = now() + make_interval(secs => $2) WHERE id = $1`,
		sess.ID, ttl.Seconds())
	if err != nil {
		return err
	}
	return s.TouchLastSeen(ctx, sess.UserID)
}

// Sessions lists a member's signed-in devices, most recently used first.
func (s *Store) Sessions(ctx context.Context, userID int64) ([]Session, error) {
	return getAll[Session](ctx, s.pool, `
		SELECT `+sessionColumns+` FROM sessions
		WHERE user_id = $1 AND expires_at > now()
		ORDER BY last_used_at DESC`, userID)
}

// DeleteSession signs out one of a member's devices.
func (s *Store) DeleteSession(ctx context.Context, userID, id int64) error {
	return execOne(ctx, s.pool, `DELETE FROM sessions WHERE id = $1 AND user_id = $2`, id, userID)
}

// CreatePasswordReset stores a reset link's token hash.
func (s *Store) CreatePasswordReset(ctx context.Context, userID int64, tokenHash []byte, ttl time.Duration) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO password_resets (token_hash, user_id, expires_at)
		VALUES ($1, $2, now() + make_interval(secs => $3))`, tokenHash, userID, ttl.Seconds())
	return err
}

// ResetPassword uses a reset link once: it sets the new password hash,
// cancels the member's other reset links and signs out every session. It
// returns the member, or ErrNotFound if the link is unknown, used or
// expired.
func (s *Store) ResetPassword(ctx context.Context, tokenHash []byte, passwordHash string) (User, error) {
	var user User
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var userID int64
		err := tx.QueryRow(ctx, `
			UPDATE password_resets SET used_at = now()
			WHERE token_hash = $1 AND used_at IS NULL AND expires_at > now()
			RETURNING user_id`, tokenHash).Scan(&userID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		// Statements with arguments go one per Exec: the extended protocol
		// does not allow several in one call.
		if _, err := tx.Exec(ctx, `DELETE FROM password_resets WHERE user_id = $1 AND token_hash <> $2`, userID, tokenHash); err != nil {
			return err
		}
		// The password first: after that, CreateSession starts no session
		// with the old one that the delete could miss.
		user, err = getOne[User](ctx, tx, `
			UPDATE users SET password_hash = $2 WHERE id = $1
			RETURNING `+userColumns, userID, passwordHash)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `DELETE FROM sessions WHERE user_id = $1`, userID)
		return err
	})
	return user, err
}
