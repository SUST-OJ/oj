# Build Stage
FROM golang:1.26-alpine AS builder

WORKDIR /app

# Install build dependencies and goose for migrations
RUN apk add --no-cache git build-base
RUN go install github.com/pressly/goose/v3/cmd/goose@v3.27.1

# Download Go modules
COPY go.mod go.sum ./
RUN go mod download

# Copy the rest of the application source code
COPY . .

# Generate swagger documentation on the fly
RUN go run github.com/swaggo/swag/cmd/swag@latest init -g main.go

# Build the application binary
RUN CGO_ENABLED=0 GOOS=linux go build -o /app/sustoj-backend .

# Final Stage
FROM alpine:latest

WORKDIR /app

# Add ca-certificates for external API calls/HTTPS
RUN apk add --no-cache ca-certificates

# Copy the goose binary, compiled app, and migrations folder from the builder stage
COPY --from=builder /go/bin/goose /usr/local/bin/goose
COPY --from=builder /app/sustoj-backend .
COPY --from=builder /app/migrations ./migrations

# Create an entrypoint script to run database migrations automatically, then start the server
RUN echo '#!/bin/sh' > /app/entrypoint.sh && \
    echo 'echo "Running migrations..."' >> /app/entrypoint.sh && \
    echo 'goose -dir migrations postgres "$DB_DSN" up' >> /app/entrypoint.sh && \
    echo 'echo "Starting backend..."' >> /app/entrypoint.sh && \
    echo 'exec ./sustoj-backend' >> /app/entrypoint.sh && \
    chmod +x /app/entrypoint.sh

EXPOSE 3437

CMD ["/app/entrypoint.sh"]
