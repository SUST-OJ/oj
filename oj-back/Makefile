# Database DSN
DB_URL ?= $(DB_DSN)
ifeq ($(DB_URL),)
DB_URL=postgres://sustoj:secret@localhost:5432/sustoj?sslmode=disable
endif
# Directory for migration files
MIGRATIONS_DIR=migrations

.PHONY: build run test docker-dev-up docker-dev-down docker-dev-logs lint goose-up goose-down goose-create gen-swag seed

build:
	@echo "Building SUST-OJ backend..."
	@go build -o tmp/main .

run:
	@echo "Running SUST-OJ backend locally..."
	@go run .

test:
	@echo "Running all unit and integration tests..."
	@$(MAKE) goose-up
	@go test -p 1 -v ./...; status=$$?; $(MAKE) seed; exit $$status
docker-dev-up:
	@echo "Booting Docker dev environment (DB, S3, OTel, Mailpit)..."
	@docker compose -f dev.compose.yml up --build -d

docker-dev-down:
	@echo "Cleaning up Docker dev environment and deleting volumes..."
	@docker compose -f dev.compose.yml down -v

docker-dev-logs:
	@docker compose -f dev.compose.yml logs -f

lint:
	@echo "Formatting Go source files..."
	@go fmt ./...
	@echo "Running static analysis (go vet)..."
	@go vet ./...

goose-up:
	@go run github.com/pressly/goose/v3/cmd/goose@latest -dir $(MIGRATIONS_DIR) postgres "$(DB_URL)" up

goose-down:
	@go run github.com/pressly/goose/v3/cmd/goose@latest -dir $(MIGRATIONS_DIR) postgres "$(DB_URL)" down

goose-create:
	@go run github.com/pressly/goose/v3/cmd/goose@latest -dir $(MIGRATIONS_DIR) create $(name) sql

gen-swag:
	@go run github.com/swaggo/swag/cmd/swag@latest fmt
	@go run github.com/swaggo/swag/cmd/swag@latest init -g main.go

seed:
	@echo "Seeding database..."
	@if command -v go >/dev/null 2>&1; then \
		go run cmd/seed/main.go; \
	else \
		echo "Go not found on host. Seeding database inside docker container..."; \
		docker exec sustoj-backend-dev go run cmd/seed/main.go; \
	fi
