#!/bin/sh
# The build's checks: compile and vet. Run it from the repo root or a workspace's root.
# It can't see a mistake inside a template: for that, create and build a scratch app.
set -eu
cd "$(dirname "$0")/.."

go build ./...
go vet ./...
