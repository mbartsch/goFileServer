CREATE TABLE storages (
  id INTEGER PRIMARY KEY,
  kind TEXT NOT NULL,
  config TEXT NOT NULL
);

CREATE TABLE users (
  id INTEGER PRIMARY KEY,
  username TEXT NOT NULL UNIQUE,
  display_name TEXT NOT NULL DEFAULT '',
  email TEXT NOT NULL DEFAULT '',
  password_hash TEXT NOT NULL DEFAULT '',
  is_admin BOOLEAN NOT NULL DEFAULT FALSE,
  disabled BOOLEAN NOT NULL DEFAULT FALSE,
  home_storage_id INTEGER REFERENCES storages(id),
  created_at INTEGER NOT NULL
);

CREATE TABLE app_passwords (
  id INTEGER PRIMARY KEY,
  user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  name TEXT NOT NULL,
  token_hash TEXT NOT NULL UNIQUE,
  created_at INTEGER NOT NULL,
  last_used INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE filecache (
  id INTEGER PRIMARY KEY,
  storage_id INTEGER NOT NULL REFERENCES storages(id) ON DELETE CASCADE,
  path TEXT NOT NULL,
  parent_id INTEGER,
  name TEXT NOT NULL,
  is_dir BOOLEAN NOT NULL,
  size INTEGER NOT NULL,
  mtime INTEGER NOT NULL,
  storage_mtime INTEGER NOT NULL,
  etag TEXT NOT NULL,
  checksum TEXT NOT NULL DEFAULT '',
  UNIQUE (storage_id, path)
);
CREATE INDEX filecache_parent ON filecache (parent_id);

CREATE TABLE kv (
  k TEXT PRIMARY KEY,
  v TEXT NOT NULL,
  expires_at INTEGER NOT NULL
);
