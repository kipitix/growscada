-- +goose Up
-- +goose StatementBegin
-- A Tag's description is part of its definition, so unlike a Device's comment
-- it is content of the Draft: it travels through a saved state, a ProjectFile
-- and a Deployment (task 102). A Tag stored before it has the empty one — it
-- simply has no description.
ALTER TABLE engineering.tags ADD COLUMN description TEXT NOT NULL DEFAULT '';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE engineering.tags DROP COLUMN description;
-- +goose StatementEnd
