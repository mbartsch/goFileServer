ALTER TABLE users ADD COLUMN quota INTEGER NOT NULL DEFAULT -1 CHECK (quota >= -1);
ALTER TABLE storages ADD COLUMN name TEXT NOT NULL DEFAULT '';

CREATE TABLE groups (
  id INTEGER PRIMARY KEY,
  name TEXT NOT NULL UNIQUE
);

CREATE TABLE group_members (
  group_id INTEGER NOT NULL REFERENCES groups(id) ON DELETE CASCADE,
  user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  source TEXT NOT NULL DEFAULT 'local',
  PRIMARY KEY (group_id, user_id, source)
);
CREATE INDEX group_members_user ON group_members (user_id);

CREATE TABLE identities (
  provider TEXT NOT NULL,
  subject TEXT NOT NULL,
  user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  provider_admin BOOLEAN NOT NULL DEFAULT FALSE,
  PRIMARY KEY (provider, subject)
);
CREATE INDEX identities_user ON identities (user_id);

CREATE TABLE mounts (
  id INTEGER PRIMARY KEY,
  storage_id INTEGER NOT NULL REFERENCES storages(id),
  mount_point TEXT NOT NULL,
  user_id INTEGER REFERENCES users(id) ON DELETE CASCADE,
  group_id INTEGER REFERENCES groups(id) ON DELETE CASCADE,
  read_only BOOLEAN NOT NULL DEFAULT FALSE,
  CHECK (user_id IS NULL OR group_id IS NULL)
);
CREATE UNIQUE INDEX mounts_scope ON mounts (mount_point, COALESCE(user_id, 0), COALESCE(group_id, 0));

CREATE TABLE shares (
  id INTEGER PRIMARY KEY,
  owner_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  file_id INTEGER NOT NULL REFERENCES filecache(id) ON DELETE CASCADE,
  type TEXT NOT NULL CHECK (type IN ('user', 'group', 'link')),
  recipient_user_id INTEGER REFERENCES users(id) ON DELETE CASCADE,
  recipient_group_id INTEGER REFERENCES groups(id) ON DELETE CASCADE,
  token TEXT UNIQUE,
  permissions INTEGER NOT NULL CHECK (permissions BETWEEN 1 AND 31),
  password_hash TEXT NOT NULL DEFAULT '',
  expires_at INTEGER NOT NULL DEFAULT 0,
  target_name TEXT NOT NULL,
  CHECK ((type = 'user' AND recipient_user_id IS NOT NULL AND recipient_group_id IS NULL AND token IS NULL)
      OR (type = 'group' AND recipient_group_id IS NOT NULL AND recipient_user_id IS NULL AND token IS NULL)
      OR (type = 'link' AND recipient_user_id IS NULL AND recipient_group_id IS NULL AND token IS NOT NULL))
);
CREATE INDEX shares_file ON shares (file_id);
CREATE INDEX shares_owner ON shares (owner_id);

CREATE TABLE versions (
  id INTEGER PRIMARY KEY,
  file_id INTEGER NOT NULL REFERENCES filecache(id) ON DELETE CASCADE,
  storage_id INTEGER NOT NULL REFERENCES storages(id),
  blob_path TEXT NOT NULL,
  size INTEGER NOT NULL,
  mtime INTEGER NOT NULL,
  checksum TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL
);
CREATE INDEX versions_file ON versions (file_id, created_at);

CREATE TABLE trash (
  id INTEGER PRIMARY KEY,
  owner_id INTEGER NOT NULL REFERENCES users(id),
  root_file_id INTEGER NOT NULL REFERENCES filecache(id),
  storage_id INTEGER NOT NULL REFERENCES storages(id),
  blob_path TEXT NOT NULL UNIQUE,
  original_path TEXT NOT NULL,
  view_path TEXT NOT NULL DEFAULT '',
  is_dir BOOLEAN NOT NULL,
  size INTEGER NOT NULL,
  deleted_at INTEGER NOT NULL
);
CREATE INDEX trash_owner ON trash (owner_id, deleted_at);

CREATE TABLE file_operations (
  id TEXT PRIMARY KEY,
  kind TEXT NOT NULL,
  file_id INTEGER NOT NULL,
  src_storage_id INTEGER NOT NULL,
  src_path TEXT NOT NULL,
  dst_storage_id INTEGER NOT NULL,
  dst_path TEXT NOT NULL,
  actor_id INTEGER NOT NULL DEFAULT 0,
  details TEXT NOT NULL DEFAULT '{}',
  created_at INTEGER NOT NULL
);
