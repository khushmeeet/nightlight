package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// ErrNotFriends is returned when adding someone who is not a friend to a
// group.
var ErrNotFriends = errors.New("store: not friends")

// Group is a private list of friends a member keeps for inviting several
// at once. Only its owner sees it.
type Group struct {
	ID        int64     `db:"id"`
	OwnerID   int64     `db:"owner_id"`
	Name      string    `db:"name"`
	Colour    string    `db:"colour"`
	CreatedAt time.Time `db:"created_at"`
	MemberIDs []int64   `db:"member_ids"`
}

const groupColumns = `g.id, g.owner_id, g.name, g.colour, g.created_at,
	ARRAY(SELECT gm.user_id FROM group_members gm WHERE gm.group_id = g.id ORDER BY gm.user_id) AS member_ids`

// Groups lists a member's groups, oldest first.
func (s *Store) Groups(ctx context.Context, ownerID int64) ([]Group, error) {
	return getAll[Group](ctx, s.pool, `
		SELECT `+groupColumns+` FROM friend_groups g
		WHERE g.owner_id = $1 ORDER BY g.created_at, g.id`, ownerID)
}

// Group returns one of a member's groups.
func (s *Store) Group(ctx context.Context, ownerID, groupID int64) (Group, error) {
	return getOne[Group](ctx, s.pool, `
		SELECT `+groupColumns+` FROM friend_groups g
		WHERE g.id = $1 AND g.owner_id = $2`, groupID, ownerID)
}

// CreateGroup adds a group with the given friends in it.
func (s *Store) CreateGroup(ctx context.Context, ownerID int64, name, colour string, memberIDs []int64) (Group, error) {
	var g Group
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var id int64
		if err := tx.QueryRow(ctx, `
			INSERT INTO friend_groups (owner_id, name, colour) VALUES ($1, $2, $3) RETURNING id`,
			ownerID, name, colour).Scan(&id); err != nil {
			return err
		}
		if err := addGroupMembers(ctx, tx, ownerID, id, memberIDs); err != nil {
			return err
		}
		var err error
		g, err = getOne[Group](ctx, tx, `SELECT `+groupColumns+` FROM friend_groups g WHERE g.id = $1`, id)
		return err
	})
	return g, err
}

// UpdateGroup renames or recolours a group; nil fields are kept.
func (s *Store) UpdateGroup(ctx context.Context, ownerID, groupID int64, name, colour *string) (Group, error) {
	return getOne[Group](ctx, s.pool, `
		UPDATE friend_groups g SET name = COALESCE($3, g.name), colour = COALESCE($4, g.colour)
		WHERE g.id = $1 AND g.owner_id = $2
		RETURNING `+groupColumns, groupID, ownerID, name, colour)
}

// DeleteGroup deletes a group. The friendships stay.
func (s *Store) DeleteGroup(ctx context.Context, ownerID, groupID int64) error {
	return execOne(ctx, s.pool, `DELETE FROM friend_groups WHERE id = $1 AND owner_id = $2`, groupID, ownerID)
}

// AddGroupMembers adds friends to one of the member's groups.
func (s *Store) AddGroupMembers(ctx context.Context, ownerID, groupID int64, userIDs []int64) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM friend_groups WHERE id = $1 AND owner_id = $2)`,
			groupID, ownerID).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return ErrNotFound
		}
		return addGroupMembers(ctx, tx, ownerID, groupID, userIDs)
	})
}

// addGroupMembers adds userIDs to a group, all of whom must be the owner's
// friends.
func addGroupMembers(ctx context.Context, tx pgx.Tx, ownerID, groupID int64, userIDs []int64) error {
	if len(userIDs) == 0 {
		return nil
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO group_members (group_id, user_id)
		SELECT $1, f.id FROM unnest($3::bigint[]) AS f(id)
		WHERE EXISTS (SELECT 1 FROM friendships
		              WHERE user_a = LEAST($2::bigint, f.id) AND user_b = GREATEST($2::bigint, f.id))
		ON CONFLICT DO NOTHING`, groupID, ownerID, userIDs); err != nil {
		return err
	}
	// Each id is now in the group unless it was not a friend.
	var count int
	if err := tx.QueryRow(ctx, `
		SELECT count(*) FROM group_members WHERE group_id = $1 AND user_id = ANY($2)`,
		groupID, userIDs).Scan(&count); err != nil {
		return err
	}
	if count < len(distinct(userIDs)) {
		return ErrNotFriends
	}
	return nil
}

// RemoveGroupMember takes a friend out of one of the member's groups.
func (s *Store) RemoveGroupMember(ctx context.Context, ownerID, groupID, userID int64) error {
	return execOne(ctx, s.pool, `
		DELETE FROM group_members gm USING friend_groups g
		WHERE gm.group_id = g.id AND g.id = $1 AND g.owner_id = $2 AND gm.user_id = $3`,
		groupID, ownerID, userID)
}

func distinct(ids []int64) map[int64]bool {
	set := make(map[int64]bool, len(ids))
	for _, id := range ids {
		set[id] = true
	}
	return set
}
