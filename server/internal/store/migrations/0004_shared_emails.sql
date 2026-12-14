-- A handle is a member's identity; an email is only how to reach them, and
-- several accounts may share one.
ALTER TABLE users DROP CONSTRAINT users_email_key;
CREATE INDEX users_email ON users (email);
