-- +goose Up
-- +goose StatementBegin
-- The copy of a Tag definition carries the description too (task 102): it is
-- part of the definition, and tag_updated publishes the copy with its state.
-- A copy written before it has the empty one.
ALTER TABLE runtime.tags ADD COLUMN description TEXT NOT NULL DEFAULT '';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE runtime.tags DROP COLUMN description;
-- +goose StatementEnd
