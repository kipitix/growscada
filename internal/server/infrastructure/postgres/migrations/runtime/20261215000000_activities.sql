-- +goose Up
-- +goose StatementBegin
-- Activity is the Runtime node's immutable log of people's actions on a
-- Project's running Deployment (task 47, ADR 0030): one row per accepted
-- action, numbered by its own sequence, with the Journal position it happened
-- at. It is a record beside the Journal, never an entry of it, and goes with
-- its Project as the Journal does.
CREATE TABLE runtime.activities (
    seq         BIGSERIAL   PRIMARY KEY,
    project_id  UUID        NOT NULL,
    at_position BIGINT      NOT NULL,
    "timestamp" TIMESTAMPTZ NOT NULL,
    actor       TEXT        NOT NULL,
    action      TEXT        NOT NULL,
    scene_id    UUID        NOT NULL,
    widget_id   UUID        NULL,
    CONSTRAINT fk_runtime_activities_project_id FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE,
    CONSTRAINT ck_runtime_activities_action CHECK (action IN ('hover_enter', 'hover_leave', 'select', 'deselect', 'open_scene'))
);
CREATE INDEX idx_runtime_activities_project_at_seq ON runtime.activities(project_id, at_position, seq);
CREATE INDEX idx_runtime_activities_project_ts_seq ON runtime.activities(project_id, "timestamp", seq);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE runtime.activities;
-- +goose StatementEnd
