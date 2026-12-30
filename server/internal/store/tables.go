package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// TableRow is a running member table as stored. State is the runtime's
// full snapshot; the other columns copy parts of it so tables can be
// found and listed without decoding it.
type TableRow struct {
	Slug    string
	Game    string
	HostID  *int64
	Config  json.RawMessage
	Phase   string
	Version int64
	State   json.RawMessage
	Seats   []SeatRow
	// ExpiresAt is when the table may be deleted, or nil for never, while
	// a slow game is being played.
	ExpiresAt *time.Time
}

// SeatRow is one taken seat: a member, or a guest or bot by name.
type SeatRow struct {
	Seat      int
	UserID    *int64
	GuestName *string
	IsBot     bool
	Ready     bool
	JoinedAt  time.Time
}

// SaveTable writes a table and its seats, creating the row if needed.
func (s *Store) SaveTable(ctx context.Context, t TableRow) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO tables (slug, game, host_id, config, phase, version, state, expires_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			ON CONFLICT (slug) DO UPDATE SET
				host_id = EXCLUDED.host_id, config = EXCLUDED.config, phase = EXCLUDED.phase,
				version = EXCLUDED.version, state = EXCLUDED.state, expires_at = EXCLUDED.expires_at,
				updated_at = now()`,
			t.Slug, t.Game, t.HostID, t.Config, t.Phase, t.Version, t.State, t.ExpiresAt)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM seats WHERE table_slug = $1`, t.Slug); err != nil {
			return err
		}
		rows := make([][]any, len(t.Seats))
		for i, st := range t.Seats {
			rows[i] = []any{t.Slug, st.Seat, st.UserID, st.GuestName, st.IsBot, st.Ready, st.JoinedAt}
		}
		_, err = tx.CopyFrom(ctx, pgx.Identifier{"seats"},
			[]string{"table_slug", "seat", "user_id", "guest_name", "is_bot", "ready", "joined_at"},
			pgx.CopyFromRows(rows))
		return err
	})
}

// SaveTableState rewrites a table's snapshot after a move. Seats are left
// alone: they do not change during play.
func (s *Store) SaveTableState(ctx context.Context, slug, phase string, version int64, state json.RawMessage, expiresAt *time.Time) error {
	return execOne(ctx, s.pool, `
		UPDATE tables SET phase = $2, version = $3, state = $4, expires_at = $5, updated_at = now()
		WHERE slug = $1`, slug, phase, version, state, expiresAt)
}

// TableState returns a table's snapshot.
func (s *Store) TableState(ctx context.Context, slug string) (json.RawMessage, error) {
	var state json.RawMessage
	err := s.pool.QueryRow(ctx, `SELECT state FROM tables WHERE slug = $1`, slug).Scan(&state)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return state, err
}

// TableExists reports whether a table with the slug is stored.
func (s *Store) TableExists(ctx context.Context, slug string) (bool, error) {
	var exists bool
	err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM tables WHERE slug = $1)`, slug).Scan(&exists)
	return exists, err
}

// DeleteTable removes a table, its seats and its invites.
func (s *Store) DeleteTable(ctx context.Context, slug string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM tables WHERE slug = $1`, slug)
	return err
}

// UserTables lists the slugs of the stored tables where a member is seated.
func (s *Store) UserTables(ctx context.Context, userID int64) ([]string, error) {
	rows, _ := s.pool.Query(ctx, `SELECT table_slug FROM seats WHERE user_id = $1 ORDER BY table_slug`, userID)
	return pgx.CollectRows(rows, pgx.RowTo[string])
}
