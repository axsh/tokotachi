-- Backlog knowledge DB (SQLite cache). Applied by backlog.Open.
-- The table primary key (phase, branch, local_id) is a position inside THIS database only.
-- It is never written to corpus files; the import assigns local_id again.
-- uuid is the identity of a record (its corpus file is items/<aa>/<bb>/<uuid>.json).
-- file_name is the human-readable name of the record, unique ignoring case.
CREATE TABLE IF NOT EXISTS items (
  phase TEXT NOT NULL,
  branch TEXT NOT NULL,
  local_id TEXT NOT NULL,
  slug TEXT NOT NULL DEFAULT '',
  title TEXT NOT NULL DEFAULT '',
  state TEXT NOT NULL DEFAULT '未確認',
  state_date TEXT,
  kind TEXT NOT NULL DEFAULT '',
  ask_to TEXT NOT NULL DEFAULT '',
  due TEXT NOT NULL DEFAULT '',
  origin TEXT NOT NULL DEFAULT '',
  decision TEXT NOT NULL DEFAULT '',
  problem TEXT NOT NULL DEFAULT '',
  current_handling TEXT NOT NULL DEFAULT '',
  options TEXT NOT NULL DEFAULT '',
  questions TEXT NOT NULL DEFAULT '',
  after_decision TEXT NOT NULL DEFAULT '',
  history TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL DEFAULT '',
  updated_at TEXT NOT NULL DEFAULT '',
  uuid TEXT NOT NULL,
  file_name TEXT NOT NULL DEFAULT '',
  PRIMARY KEY (phase, branch, local_id)
);
CREATE UNIQUE INDEX IF NOT EXISTS items_uuid ON items(uuid);
CREATE UNIQUE INDEX IF NOT EXISTS items_file_name ON items(file_name COLLATE NOCASE);

-- Base of this work store: uuid (lower-cased) and the content hash (RecordHash) of the
-- record as it was imported or last written back. A write-back writes only the records
-- whose hash differs from this table, and removes only the uuids that are listed here.
CREATE TABLE IF NOT EXISTS base (
  uuid TEXT PRIMARY KEY,
  hash TEXT NOT NULL
);
-- Facts of this work store: branch (the original branch name), corpus_hash (the
-- corpus content hash at import) and imported ("1" once an import completed).
CREATE TABLE IF NOT EXISTS meta (
  key TEXT PRIMARY KEY,
  value TEXT NOT NULL
);
