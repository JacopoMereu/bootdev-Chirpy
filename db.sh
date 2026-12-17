#!/usr/bin/env bash

set -euo pipefail

cd "$(dirname "$0")"
source .env

psql "$DB_URL"