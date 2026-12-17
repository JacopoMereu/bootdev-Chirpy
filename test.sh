#!/usr/bin/env bash

set -euo pipefail

cd "$(dirname "$0")"

set -a
source .env
set +a

go test -v -count=1 ./... "$@"