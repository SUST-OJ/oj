-- +goose Up
-- +goose StatementBegin
ALTER TYPE "sustoj"."verdict_type" ADD VALUE IF NOT EXISTS 'SK';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
-- +goose StatementEnd
