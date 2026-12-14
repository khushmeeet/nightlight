-- People ---------------------------------------------------------------

CREATE TABLE users (
    id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    handle        text NOT NULL UNIQUE,      -- stored lowercase
    display_name  text NOT NULL,
    avatar_colour text NOT NULL,
    email         text NOT NULL UNIQUE,      -- stored lowercase
    password_hash text NOT NULL,
    created_at    timestamptz NOT NULL DEFAULT now(),
    last_seen_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE sessions (
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id      bigint NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    token_hash   bytea NOT NULL UNIQUE,
    device       text NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    last_used_at timestamptz NOT NULL DEFAULT now(),
    expires_at   timestamptz NOT NULL
);
CREATE INDEX sessions_user_id_idx ON sessions (user_id);

CREATE TABLE password_resets (
    token_hash bytea PRIMARY KEY,
    user_id    bigint NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    expires_at timestamptz NOT NULL,
    used_at    timestamptz
);
CREATE INDEX password_resets_user_id_idx ON password_resets (user_id);

-- Friends --------------------------------------------------------------

-- A row is a pending request; it is deleted once answered or cancelled.
CREATE TABLE friend_requests (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    from_user  bigint NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    to_user    bigint NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (from_user, to_user),
    CHECK (from_user <> to_user)
);
CREATE INDEX friend_requests_to_user_idx ON friend_requests (to_user);

CREATE TABLE friendships (
    user_a     bigint NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    user_b     bigint NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_a, user_b),
    CHECK (user_a < user_b)
);
CREATE INDEX friendships_user_b_idx ON friendships (user_b);

CREATE TABLE friend_groups (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    owner_id   bigint NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name       text NOT NULL,
    colour     text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX friend_groups_owner_id_idx ON friend_groups (owner_id);

CREATE TABLE group_members (
    group_id bigint NOT NULL REFERENCES friend_groups (id) ON DELETE CASCADE,
    user_id  bigint NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    PRIMARY KEY (group_id, user_id)
);
CREATE INDEX group_members_user_id_idx ON group_members (user_id);

-- Running games --------------------------------------------------------

-- Only tables with at least one member seated are stored here; the row
-- and everything hanging off it is deleted when the game ends.
CREATE TABLE tables (
    slug       text PRIMARY KEY,
    game       text NOT NULL,
    host_id    bigint REFERENCES users (id) ON DELETE SET NULL,
    config     jsonb NOT NULL,
    phase      text NOT NULL CHECK (phase IN ('lobby', 'playing', 'finished')),
    version    bigint NOT NULL DEFAULT 0,
    state      jsonb,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE seats (
    table_slug text NOT NULL REFERENCES tables (slug) ON DELETE CASCADE,
    seat       smallint NOT NULL,
    user_id    bigint REFERENCES users (id) ON DELETE CASCADE,
    guest_name text,
    is_bot     boolean NOT NULL DEFAULT false,
    ready      boolean NOT NULL DEFAULT false,
    joined_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (table_slug, seat),
    CHECK (num_nonnulls(user_id, guest_name) = 1),
    CHECK (NOT (is_bot AND user_id IS NOT NULL))
);
CREATE INDEX seats_user_id_idx ON seats (user_id);

CREATE TABLE invites (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    table_slug text NOT NULL REFERENCES tables (slug) ON DELETE CASCADE,
    from_user  bigint NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    to_user    bigint NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    status     text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'accepted', 'declined')),
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (table_slug, to_user)
);
CREATE INDEX invites_to_user_idx ON invites (to_user) WHERE status = 'pending';

-- Stats ----------------------------------------------------------------

CREATE TABLE play_counts (
    user_id bigint NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    game    text NOT NULL,
    plays   integer NOT NULL DEFAULT 0,
    PRIMARY KEY (user_id, game)
);
