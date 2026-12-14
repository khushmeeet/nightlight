package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

var (
	ErrAlreadyFriends = errors.New("store: already friends")
	ErrRequestPending = errors.New("store: request already sent")
)

// Friend is a member in another member's friend list.
type Friend struct {
	ID           int64     `db:"id"`
	Handle       string    `db:"handle"`
	DisplayName  string    `db:"display_name"`
	AvatarColour string    `db:"avatar_colour"`
	LastSeenAt   time.Time `db:"last_seen_at"`
	Since        time.Time `db:"since"`
}

// FriendRequest is a pending request, seen from one side: User is the
// other person.
type FriendRequest struct {
	ID        int64     `db:"id"`
	CreatedAt time.Time `db:"created_at"`
	User      Profile   `db:"-"`
}

// pair orders two user ids the way friendships stores them.
func pair(a, b int64) (int64, int64) {
	if a < b {
		return a, b
	}
	return b, a
}

// AreFriends reports whether two members are friends.
func (s *Store) AreFriends(ctx context.Context, a, b int64) (bool, error) {
	a, b = pair(a, b)
	var ok bool
	err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM friendships WHERE user_a = $1 AND user_b = $2)`, a, b).Scan(&ok)
	return ok, err
}

// Friends lists a member's friends by name.
func (s *Store) Friends(ctx context.Context, userID int64) ([]Friend, error) {
	return getAll[Friend](ctx, s.pool, `
		SELECT u.id, u.handle, u.display_name, u.avatar_colour, u.last_seen_at, f.created_at AS since
		FROM friendships f
		JOIN users u ON u.id = CASE WHEN f.user_a = $1 THEN f.user_b ELSE f.user_a END
		WHERE f.user_a = $1 OR f.user_b = $1
		ORDER BY lower(u.display_name), u.id`, userID)
}

// FriendIDs lists the ids of a member's friends.
func (s *Store) FriendIDs(ctx context.Context, userID int64) ([]int64, error) {
	rows, _ := s.pool.Query(ctx, `
		SELECT user_b FROM friendships WHERE user_a = $1
		UNION ALL
		SELECT user_a FROM friendships WHERE user_b = $1`, userID)
	return pgx.CollectRows(rows, pgx.RowTo[int64])
}

// RemoveFriend ends a friendship, and takes each out of the other's
// groups.
func (s *Store) RemoveFriend(ctx context.Context, userID, friendID int64) error {
	a, b := pair(userID, friendID)
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := execOne(ctx, tx, `DELETE FROM friendships WHERE user_a = $1 AND user_b = $2`, a, b); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			DELETE FROM group_members gm USING friend_groups g
			WHERE gm.group_id = g.id
			  AND ((g.owner_id = $1 AND gm.user_id = $2) OR (g.owner_id = $2 AND gm.user_id = $1))`,
			userID, friendID)
		return err
	})
}

// Friend request statuses. Cancelled requests are deleted, as they were
// never answered.
const (
	RequestPending  = "pending"
	RequestAccepted = "accepted"
	RequestDeclined = "declined"
)

// SendFriendRequest asks to to be friends. If to had already asked from,
// that request is accepted instead and accepted is true. Asking again
// after an answer, such as a decline, reopens the request.
func (s *Store) SendFriendRequest(ctx context.Context, from, to int64) (req FriendRequest, accepted bool, err error) {
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		a, b := pair(from, to)
		// Two people asking each other at once take turns here, so the
		// second finds the first's request and accepts it.
		if _, err := tx.Exec(ctx, `SELECT 1 FROM users WHERE id IN ($1, $2) ORDER BY id FOR NO KEY UPDATE`, a, b); err != nil {
			return err
		}
		var friends bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM friendships WHERE user_a = $1 AND user_b = $2)`, a, b).Scan(&friends); err != nil {
			return err
		}
		if friends {
			return ErrAlreadyFriends
		}

		tag, err := tx.Exec(ctx, `
			UPDATE friend_requests SET status = 'accepted', answered_at = now()
			WHERE from_user = $1 AND to_user = $2 AND status = 'pending'`, to, from)
		if err != nil {
			return err
		}
		if tag.RowsAffected() > 0 {
			accepted = true
			_, err := tx.Exec(ctx, `INSERT INTO friendships (user_a, user_b) VALUES ($1, $2)`, a, b)
			return err
		}

		err = tx.QueryRow(ctx, `
			INSERT INTO friend_requests (from_user, to_user) VALUES ($1, $2)
			ON CONFLICT (from_user, to_user) DO UPDATE
				SET status = 'pending', answered_at = NULL, created_at = now()
				WHERE friend_requests.status <> 'pending'
			RETURNING id, created_at`, from, to).Scan(&req.ID, &req.CreatedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrRequestPending // the conflicting request is still pending
		}
		return err
	})
	return req, accepted, err
}

// FriendRequests lists the pending requests a member has received and
// sent, oldest first. A declined request drops out of the sender's list
// as quietly as out of the receiver's.
func (s *Store) FriendRequests(ctx context.Context, userID int64) (received, sent []FriendRequest, err error) {
	rows, _ := s.pool.Query(ctx, `
		SELECT r.id, r.created_at, r.to_user = $1 AS incoming,
		       u.id, u.handle, u.display_name, u.avatar_colour
		FROM friend_requests r
		JOIN users u ON u.id = CASE WHEN r.to_user = $1 THEN r.from_user ELSE r.to_user END
		WHERE (r.to_user = $1 OR r.from_user = $1) AND r.status = 'pending'
		ORDER BY r.created_at, r.id`, userID)
	received, sent = []FriendRequest{}, []FriendRequest{}
	var (
		req      FriendRequest
		incoming bool
	)
	_, err = pgx.ForEachRow(rows, []any{&req.ID, &req.CreatedAt, &incoming,
		&req.User.ID, &req.User.Handle, &req.User.DisplayName, &req.User.AvatarColour}, func() error {
		if incoming {
			req.User.Relation = RelationReceived
			received = append(received, req)
		} else {
			req.User.Relation = RelationSent
			sent = append(sent, req)
		}
		return nil
	})
	return received, sent, err
}

// AcceptFriendRequest accepts a pending request the member received and
// returns the new friend's id.
func (s *Store) AcceptFriendRequest(ctx context.Context, userID, requestID int64) (int64, error) {
	var from int64
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var err error
		if from, err = answerRequest(ctx, tx, userID, requestID, RequestAccepted); err != nil {
			return err
		}
		a, b := pair(from, userID)
		_, err = tx.Exec(ctx, `INSERT INTO friendships (user_a, user_b) VALUES ($1, $2) ON CONFLICT DO NOTHING`, a, b)
		return err
	})
	return from, err
}

// DeclineFriendRequest declines a pending request the member received
// and returns the sender's id.
func (s *Store) DeclineFriendRequest(ctx context.Context, userID, requestID int64) (int64, error) {
	return answerRequest(ctx, s.pool, userID, requestID, RequestDeclined)
}

func answerRequest(ctx context.Context, q querier, userID, requestID int64, status string) (int64, error) {
	var from int64
	err := q.QueryRow(ctx, `
		UPDATE friend_requests SET status = $3, answered_at = now()
		WHERE id = $1 AND to_user = $2 AND status = 'pending'
		RETURNING from_user`, requestID, userID, status).Scan(&from)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrNotFound
	}
	return from, err
}

// CancelFriendRequest takes back a pending request the member sent and
// returns the id of the member it was sent to.
func (s *Store) CancelFriendRequest(ctx context.Context, userID, requestID int64) (int64, error) {
	var to int64
	err := s.pool.QueryRow(ctx, `
		DELETE FROM friend_requests WHERE id = $1 AND from_user = $2 AND status = 'pending'
		RETURNING to_user`, requestID, userID).Scan(&to)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrNotFound
	}
	return to, err
}
