-- +goose Up
-- +goose StatementBegin
-- A WidgetType's description is part of its definition, so unlike a Library's
-- description it is content of the Draft: it travels through a saved state, a
-- WidgetTypeCopy, a ProjectFile and a Deployment (task 94). A type stored
-- before it has the empty one — it simply has no description.
ALTER TABLE engineering.widget_types ADD COLUMN description TEXT NOT NULL DEFAULT '';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE engineering.widget_types DROP COLUMN description;
-- +goose StatementEnd
