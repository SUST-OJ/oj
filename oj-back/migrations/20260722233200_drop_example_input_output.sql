-- +goose Up
-- +goose StatementBegin
ALTER TABLE "sustoj"."Problems" DROP COLUMN IF EXISTS "example_input";
ALTER TABLE "sustoj"."Problems" DROP COLUMN IF EXISTS "example_output";
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE "sustoj"."Problems" ADD COLUMN IF NOT EXISTS "example_input" text;
ALTER TABLE "sustoj"."Problems" ADD COLUMN IF NOT EXISTS "example_output" text;
-- +goose StatementEnd
