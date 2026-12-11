-- A re-share points at the share that gave its owner access, so revoking the parent revokes the re-share too.
ALTER TABLE shares ADD COLUMN parent_share_id INTEGER REFERENCES shares(id) ON DELETE CASCADE;
