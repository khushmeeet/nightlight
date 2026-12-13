-- Friend requests keep their answer. A request is pending until the
-- receiver accepts or declines it; the sender may cancel a pending one,
-- which deletes it. Sending again reopens an answered request.
ALTER TABLE friend_requests
    ADD COLUMN status text NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'accepted', 'declined')),
    ADD COLUMN answered_at timestamptz,
    ADD CHECK ((status = 'pending') = (answered_at IS NULL));
