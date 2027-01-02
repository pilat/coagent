-- +goose Up

-- items: on the execution of a group, its list as it was when the group started; NULL for every other block.
-- group_id and item: on an execution inside a group, the group's execution and the item it is for, from 1.
ALTER TABLE run_blocks ADD COLUMN items TEXT CHECK (json_valid(items));
ALTER TABLE run_blocks ADD COLUMN group_id INTEGER REFERENCES run_blocks(id);
ALTER TABLE run_blocks ADD COLUMN item INTEGER NOT NULL DEFAULT 0;

DROP INDEX run_blocks_now;
CREATE UNIQUE INDEX run_blocks_now ON run_blocks(run_id, block, COALESCE(group_id, 0), item) WHERE counted = 'now';
CREATE INDEX run_blocks_group ON run_blocks(group_id) WHERE group_id IS NOT NULL;
