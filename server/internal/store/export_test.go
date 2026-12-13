package store

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

// RequestStatus returns the status of the friend request from one member
// to another, or "" if there is none. It exists for tests.
func (s *Store) RequestStatus(ctx context.Context, from, to int64) (string, error) {
	var status string
	err := s.pool.QueryRow(ctx, `SELECT status FROM friend_requests WHERE from_user = $1 AND to_user = $2`, from, to).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return status, err
}
