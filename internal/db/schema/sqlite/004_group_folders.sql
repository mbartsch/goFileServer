-- A group folder is a storage the app creates itself, shared with groups through ordinary group mounts (mounts.folder_id).
CREATE TABLE group_folders (
  id INTEGER PRIMARY KEY,
  name TEXT NOT NULL UNIQUE,
  storage_id INTEGER NOT NULL REFERENCES storages(id),
  quota INTEGER NOT NULL DEFAULT -1
);
ALTER TABLE mounts ADD COLUMN folder_id INTEGER REFERENCES group_folders(id) ON DELETE CASCADE;
