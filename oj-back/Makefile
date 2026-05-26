# Database DSN
DB_URL=postgres://sustoj:secret@localhost:5432/sustoj?sslmode=disable
# Directory for migration files
MIGRATIONS_DIR=migrations

# Install goose locally if you haven't (or use 'go run')
# We use 'go run' to avoid local binary dependency issues
goose-up:
	@go run github.com/pressly/goose/v3/cmd/goose@latest -dir $(MIGRATIONS_DIR) postgres "$(DB_URL)" up

goose-down:
	@go run github.com/pressly/goose/v3/cmd/goose@latest -dir $(MIGRATIONS_DIR) postgres "$(DB_URL)" down

goose-create:
	@go run github.com/pressly/goose/v3/cmd/goose@latest -dir $(MIGRATIONS_DIR) create $(name) sql

gen-swag:
	@swag fmt
	@swag init -g main.go --output docs/swaggergo install github.com/swaggo/swag/cmd/swag@latest
