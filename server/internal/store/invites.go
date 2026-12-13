package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// Invite statuses.
const (
	InvitePending  = "pending"
	InviteAccepted = "accepted"
	InviteDeclined = "declined"
)

// Invite asks a friend to a table. Invites live as long as their table.
type Invite struct {
	ID        int64
	TableSlug string
	Game      string
	Status    string
	CreatedAt time.Time
	From      Profile
	To        Profile
}

const inviteSelect = `
	SELECT i.id, i.table_slug, t.game, i.status, i.created_at,
	       f.id, f.handle, f.display_name, f.avatar_colour,
	       r.id, r.handle, r.display_name, r.avatar_colour
	FROM invites i
	JOIN tables t ON t.slug = i.table_slug
	JOIN users f ON f.id = i.from_user
	JOIN users r ON r.id = i.to_user`

func collectInvites(rows pgx.Rows) ([]Invite, error) {
	out := []Invite{}
	var inv Invite
	_, err := pgx.ForEachRow(rows, []any{&inv.ID, &inv.TableSlug, &inv.Game, &inv.Status, &inv.CreatedAt,
		&inv.From.ID, &inv.From.Handle, &inv.From.DisplayName, &inv.From.AvatarColour,
		&inv.To.ID, &inv.To.Handle, &inv.To.DisplayName, &inv.To.AvatarColour}, func() error {
		out = append(out, inv)
		return nil
	})
	return out, err
}

// CreateInvites invites members to a table. Anyone already invited keeps
// their invite, except that a declined one is renewed. It returns the ids
// of the members who got a new or renewed invite.
func (s *Store) CreateInvites(ctx context.Context, slug string, from int64, to []int64) ([]int64, error) {
	rows, _ := s.pool.Query(ctx, `
		INSERT INTO invites (table_slug, from_user, to_user)
		SELECT $1, $2, id FROM unnest($3::bigint[]) AS id
		ON CONFLICT (table_slug, to_user) DO UPDATE
			SET status = 'pending', from_user = EXCLUDED.from_user, created_at = now()
			WHERE invites.status = 'declined'
		RETURNING to_user`, slug, from, to)
	return pgx.CollectRows(rows, pgx.RowTo[int64])
}

// TableInvites lists a table's invites, for the host's invite dialog.
func (s *Store) TableInvites(ctx context.Context, slug string) ([]Invite, error) {
	rows, _ := s.pool.Query(ctx, inviteSelect+` WHERE i.table_slug = $1 ORDER BY i.created_at, i.id`, slug)
	return collectInvites(rows)
}

// PendingInvites lists the invites waiting for a member, newest first.
// Only tables still in their lobby count.
func (s *Store) PendingInvites(ctx context.Context, userID int64) ([]Invite, error) {
	rows, _ := s.pool.Query(ctx, inviteSelect+`
		WHERE i.to_user = $1 AND i.status = 'pending' AND t.phase = 'lobby'
		ORDER BY i.created_at DESC, i.id DESC`, userID)
	return collectInvites(rows)
}

// Invite returns one invite sent to or by a member.
func (s *Store) Invite(ctx context.Context, userID, id int64) (Invite, error) {
	rows, _ := s.pool.Query(ctx, inviteSelect+` WHERE i.id = $1 AND (i.to_user = $2 OR i.from_user = $2)`, id, userID)
	invites, err := collectInvites(rows)
	if err != nil {
		return Invite{}, err
	}
	if len(invites) == 0 {
		return Invite{}, ErrNotFound
	}
	return invites[0], nil
}

// AnswerInvite records a member's answer to a pending invite they got.
func (s *Store) AnswerInvite(ctx context.Context, userID, id int64, status string) error {
	return execOne(ctx, s.pool, `
		UPDATE invites SET status = $3 WHERE id = $1 AND to_user = $2 AND status = 'pending'`,
		id, userID, status)
}

// AcceptTableInvite marks a member's invite to a table accepted, if they
// had one; joining by link answers it too.
func (s *Store) AcceptTableInvite(ctx context.Context, slug string, userID int64) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE invites SET status = 'accepted' WHERE table_slug = $1 AND to_user = $2 AND status = 'pending'`,
		slug, userID)
	return err
}

// WithdrawInvite deletes an invite its sender no longer wants to stand.
func (s *Store) WithdrawInvite(ctx context.Context, fromUser, id int64) error {
	return execOne(ctx, s.pool, `DELETE FROM invites WHERE id = $1 AND from_user = $2`, id, fromUser)
}
