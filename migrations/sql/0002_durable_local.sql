ALTER TABLE idempotency RENAME TO idempotency_legacy;
CREATE TABLE idempotency (
  key TEXT PRIMARY KEY,
  receipt_id TEXT NOT NULL REFERENCES receipts(id) DEFERRABLE INITIALLY DEFERRED
);
INSERT INTO idempotency(key,receipt_id) SELECT key,receipt_id FROM idempotency_legacy;
DROP TABLE idempotency_legacy;
CREATE TABLE storage_events (
  id INTEGER PRIMARY KEY,
  kind TEXT NOT NULL,
  entity_id TEXT NOT NULL,
  status TEXT NOT NULL,
  created_at TEXT NOT NULL
);
CREATE TABLE store_metadata (
  key TEXT PRIMARY KEY,
  value TEXT NOT NULL
);
