-- Lobbies and finished games carry the time they may be deleted. The table
-- runtime sets it from its own clock, so loading a table or putting it back
-- to sleep doesn't extend its life. A game being played doesn't expire.
ALTER TABLE tables ADD COLUMN expires_at timestamptz;
UPDATE tables SET expires_at = CASE phase
    WHEN 'lobby' THEN updated_at + interval '24 hours'
    WHEN 'finished' THEN updated_at + interval '7 days'
END;
CREATE INDEX tables_expires_at ON tables (expires_at) WHERE expires_at IS NOT NULL;
