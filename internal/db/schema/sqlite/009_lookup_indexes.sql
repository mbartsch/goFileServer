-- Lookups that run on every request: which shares and mounts a user can see.
CREATE INDEX shares_recipient_user ON shares (recipient_user_id);
CREATE INDEX shares_recipient_group ON shares (recipient_group_id);
CREATE INDEX shares_parent ON shares (parent_share_id);
CREATE INDEX mounts_user ON mounts (user_id);
CREATE INDEX mounts_group ON mounts (group_id);
