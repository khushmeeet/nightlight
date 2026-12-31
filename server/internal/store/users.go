package store

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

var (
	ErrHandleTaken = errors.New("store: handle taken")
)

// User is a member account.
type User struct {
	ID           int64     `db:"id"`
	Handle       string    `db:"handle"`
	DisplayName  string    `db:"display_name"`
	AvatarColour string    `db:"avatar_colour"`
	Email        string    `db:"email"`
	PasswordHash string    `db:"password_hash"`
	CreatedAt    time.Time `db:"created_at"`
	LastSeenAt   time.Time `db:"last_seen_at"`
}

const userColumns = `id, handle, display_name, avatar_colour, email, password_hash, created_at, last_seen_at`

// Relation describes how another member relates to the viewer.
type Relation string

const (
	RelationNone     Relation = "none"
	RelationSelf     Relation = "self"
	RelationFriend   Relation = "friend"
	RelationSent     Relation = "sent"     // the viewer sent a friend request
	RelationReceived Relation = "received" // the viewer received a friend request
)

// Profile is the public view of a member, as seen by a viewer.
type Profile struct {
	ID           int64    `db:"id"`
	Handle       string   `db:"handle"`
	DisplayName  string   `db:"display_name"`
	AvatarColour string   `db:"avatar_colour"`
	Relation     Relation `db:"relation"`
}

// profileColumns selects a Profile of users u as seen by the user $1.
const profileColumns = `u.id, u.handle, u.display_name, u.avatar_colour,
	CASE
		WHEN u.id = $1 THEN 'self'
		WHEN EXISTS (SELECT 1 FROM friendships f
		             WHERE f.user_a = LEAST($1, u.id) AND f.user_b = GREATEST($1, u.id)) THEN 'friend'
		WHEN EXISTS (SELECT 1 FROM friend_requests r WHERE r.from_user = $1 AND r.to_user = u.id AND r.status = 'pending') THEN 'sent'
		WHEN EXISTS (SELECT 1 FROM friend_requests r WHERE r.from_user = u.id AND r.to_user = $1 AND r.status = 'pending') THEN 'received'
		ELSE 'none'
	END AS relation`

// NewUser holds what sign-up needs to create an account. Email and handle
// must already be normalised to lowercase.
type NewUser struct {
	Handle       string
	DisplayName  string
	AvatarColour string
	Email        string
	PasswordHash string
}

// CreateUser adds an account. It fails with ErrHandleTaken when the handle
// is in use. Emails needn't be unique.
func (s *Store) CreateUser(ctx context.Context, u NewUser) (User, error) {
	user, err := getOne[User](ctx, s.pool, `
		INSERT INTO users (handle, display_name, avatar_colour, email, password_hash)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING `+userColumns,
		u.Handle, u.DisplayName, u.AvatarColour, u.Email, u.PasswordHash)
	return user, userConflict(err)
}

// UserByID returns the member with the given id.
func (s *Store) UserByID(ctx context.Context, id int64) (User, error) {
	return getOne[User](ctx, s.pool, `SELECT `+userColumns+` FROM users WHERE id = $1`, id)
}

// UserByHandle returns the member with the given lowercase handle.
func (s *Store) UserByHandle(ctx context.Context, handle string) (User, error) {
	return getOne[User](ctx, s.pool, `SELECT `+userColumns+` FROM users WHERE handle = $1`, handle)
}

// UsersByEmail returns the members with the given lowercase email, oldest
// account first. Several accounts may share an email.
func (s *Store) UsersByEmail(ctx context.Context, email string) ([]User, error) {
	return getAll[User](ctx, s.pool, `SELECT `+userColumns+` FROM users WHERE email = $1 ORDER BY id`, email)
}

// ProfileByHandle returns the member with the given handle as seen by
// viewer. A viewer of 0 sees every member as unrelated.
func (s *Store) ProfileByHandle(ctx context.Context, viewer int64, handle string) (Profile, error) {
	return getOne[Profile](ctx, s.pool, `SELECT `+profileColumns+` FROM users u WHERE u.handle = $2`, viewer, handle)
}

// SearchUsers finds members whose handle starts with prefix, leaving out
// the viewer.
func (s *Store) SearchUsers(ctx context.Context, viewer int64, prefix string, limit int) ([]Profile, error) {
	return getAll[Profile](ctx, s.pool, `
		SELECT `+profileColumns+` FROM users u
		WHERE u.handle LIKE $2::text || '%' ESCAPE '\' AND u.id <> $1
		ORDER BY u.handle
		LIMIT $3`, viewer, escapeLike(prefix), limit)
}

// UserUpdate lists the profile fields to change; nil fields are kept.
type UserUpdate struct {
	Handle       *string
	DisplayName  *string
	AvatarColour *string
}

// UpdateUser changes a member's profile and returns the result.
func (s *Store) UpdateUser(ctx context.Context, id int64, u UserUpdate) (User, error) {
	user, err := getOne[User](ctx, s.pool, `
		UPDATE users SET
			handle        = COALESCE($2, handle),
			display_name  = COALESCE($3, display_name),
			avatar_colour = COALESCE($4, avatar_colour)
		WHERE id = $1
		RETURNING `+userColumns,
		id, u.Handle, u.DisplayName, u.AvatarColour)
	return user, userConflict(err)
}

// stillSignedIn holds if user $1 still has the password hash $2 and session
// $3. Checking a password takes a while, and both may be gone by then.
const stillSignedIn = `id = $1 AND password_hash = $2 AND EXISTS (SELECT 1 FROM sessions WHERE id = $3 AND user_id = $1)`

// SetPassword replaces the password hash of u, a member as loaded when
// their password was checked, and signs out every session except the given
// one, which asks for it. It returns ErrNotFound if that session has ended
// or the password was changed meanwhile.
func (s *Store) SetPassword(ctx context.Context, u User, hash string, session int64) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := execOne(ctx, tx, `UPDATE users SET password_hash = $4 WHERE `+stillSignedIn, u.ID, u.PasswordHash, session, hash); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `DELETE FROM sessions WHERE user_id = $1 AND id <> $2`, u.ID, session)
		return err
	})
}

// TouchLastSeen records that a member was just active.
func (s *Store) TouchLastSeen(ctx context.Context, id int64) error {
	_, err := s.pool.Exec(ctx, `UPDATE users SET last_seen_at = now() WHERE id = $1`, id)
	return err
}

// DeleteUser removes an account and, through cascades, everything that
// belongs to it. Like SetPassword, it takes the member as loaded when their
// password was checked and the session that asks for it, and returns
// ErrNotFound if either is out of date.
func (s *Store) DeleteUser(ctx context.Context, u User, session int64) error {
	return execOne(ctx, s.pool, `DELETE FROM users WHERE `+stillSignedIn, u.ID, u.PasswordHash, session)
}

// PlayCounts returns how many finished games a member has played, by game.
func (s *Store) PlayCounts(ctx context.Context, userID int64) (map[string]int, error) {
	rows, _ := s.pool.Query(ctx, `SELECT game, plays FROM play_counts WHERE user_id = $1 AND plays > 0`, userID)
	counts := make(map[string]int)
	var (
		game  string
		plays int
	)
	_, err := pgx.ForEachRow(rows, []any{&game, &plays}, func() error {
		counts[game] = plays
		return nil
	})
	return counts, err
}

// Badges counts what is waiting for a member: friend requests received
// and game invites not yet answered.
type Badges struct {
	FriendRequests int `db:"friend_requests"`
	Invites        int `db:"invites"`
}

// BadgeCounts returns the member's pending counts.
func (s *Store) BadgeCounts(ctx context.Context, userID int64) (Badges, error) {
	return getOne[Badges](ctx, s.pool, `
		SELECT
			(SELECT count(*) FROM friend_requests WHERE to_user = $1 AND status = 'pending') AS friend_requests,
			(SELECT count(*) FROM invites i JOIN tables t ON t.slug = i.table_slug
			 WHERE i.to_user = $1 AND i.status = 'pending' AND t.phase = 'lobby') AS invites`,
		userID)
}

func userConflict(err error) error {
	switch c, ok := uniqueViolation(err); {
	case !ok:
		return err
	case c == "users_handle_key":
		return ErrHandleTaken
	default:
		return err
	}
}

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

func escapeLike(s string) string { return likeEscaper.Replace(s) }
