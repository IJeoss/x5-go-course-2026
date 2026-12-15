-- +goose Up
-- TODO: users(id BIGSERIAL PRIMARY KEY, email TEXT NOT NULL UNIQUE,
-- name TEXT NOT NULL, created_at TIMESTAMPTZ NOT NULL DEFAULT now()).
-- Add an index on created_at.

-- +goose Down
-- TODO: remove the table (only for this disposable exercise).
