# Chirpy

A simple social media REST API built with Go and PostgreSQL.

## Prerequisites

- Go
- PostgreSQL

## Getting started

### 1. Start PostgreSQL

On Linux (Ubuntu/Debian):

```bash
sudo service postgresql start
```

### 2. Configure the environment

```bash
cp .env.example .env
```

Update `.env` with your PostgreSQL credentials and desired platform (`dev`, `prod`, or `test`).

### 3. Run the setup

```bash
chmod +x setup.sh
./setup.sh
```

The script downloads dependencies, installs the required tools, creates the database if needed, applies pending migrations, and generates the database code.

The script can be executed multiple times without resetting the database.

### 4. Start the server

```bash
go run .
```

The server is available at http://localhost:8080.

## Development

Depending on your changes, run the following commands:

| Changes | Command |
|---|---|
| Go code | `go run .` |
| SQL queries | `sqlc generate` |
| Database schema | `./setup.sh` |
| Go dependencies | `go mod tidy` |
| Environment variables | `go run .` |

To update everything and start the server:

```bash
./setup.sh && go run .
```

Always create a new migration file when modifying an existing database schema. Do not modify previously applied migrations.