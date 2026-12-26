#!/bin/sh
set -eu
cd "$(git rev-parse --show-toplevel)"
UPDATE_GOLDEN=1 go test -count=1 -run '^TestGoldenFiles$' ./fn/emit/...
examples/functions/regenerate.sh
test -z "$(gofmt -l .)"
go vet ./...
go mod tidy -diff
go test -count=1 ./...
if command -v graphify >/dev/null; then graphify update .; fi
git status --short
