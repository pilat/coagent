-- +goose Up

-- What only a command leaves behind; log is the end of both streams, log_bytes counts all of them.
ALTER TABLE run_blocks ADD COLUMN errors TEXT NOT NULL DEFAULT '';
ALTER TABLE run_blocks ADD COLUMN exit_status INTEGER;
ALTER TABLE run_blocks ADD COLUMN log BLOB;
ALTER TABLE run_blocks ADD COLUMN log_bytes INTEGER NOT NULL DEFAULT 0;
