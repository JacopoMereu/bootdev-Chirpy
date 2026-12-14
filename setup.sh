#!/usr/bin/env bash

set -euo pipefail

# Move to the project root
cd "$(dirname "$0")"

# Configure environment variables
if [ ! -f .env ]; then
    cp .env.example .env
    echo "Please configure your .env file and run this script again."
    exit 1
fi

set -a
source .env
set +a

# Install Go dependencies
echo "Downloading Go dependencies..."
go mod download

# Add Go binaries to PATH
export PATH="${PATH}:$(go env GOBIN || true):$(go env GOPATH)/bin"

# Install required tools if missing
if ! command -v goose &> /dev/null; then
    echo "Installing Goose..."
    go install github.com/pressly/goose/v3/cmd/goose@latest
fi

if ! command -v sqlc &> /dev/null; then
    echo "Installing sqlc..."
    go install github.com/sqlc-dev/sqlc/cmd/sqlc@latest
fi

# Create the database if it does not exist
echo "Setting up PostgreSQL database..."
psql "${DB_URL/\/chirpy/\/postgres}" -v ON_ERROR_STOP=1 <<'SQL'
SELECT 'CREATE DATABASE chirpy'
WHERE NOT EXISTS (
    SELECT FROM pg_database WHERE datname = 'chirpy'
)
\gexec
SQL

# Apply database migrations
echo "Applying migrations..."
goose -dir sql/schema postgres "$DB_URL" up

# Generate database code
echo "Generating database code..."
sqlc generate

echo "Setup completed successfully!"
echo "Run 'go run .' to start the server."