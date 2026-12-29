#!/bin/sh
# Finds which commit people get from one of the places the copper command is published, and writes it to
# build/<place>.commit. It only reads; it publishes nothing.
#   main       the main branch on GitHub (go install github.com/gocopper/cli/cmd/copper@main)
#   published  the newest release on Go's module proxy (go install github.com/gocopper/cli/cmd/copper@latest)
set -eu
cd "$(dirname "$0")/.."

case "${1:-}" in
main)
	commit=$(GIT_TERMINAL_PROMPT=0 git ls-remote https://github.com/gocopper/cli refs/heads/main | cut -f1)
	;;
published)
	commit=$(curl -fsS -m 20 https://proxy.golang.org/github.com/gocopper/cli/@latest | jq -r '.Origin.Hash // empty')
	;;
*)
	echo "usage: $0 main|published" >&2
	exit 1
	;;
esac

if [ -z "$commit" ]; then
	echo "seen-build: could not read the commit for $1" >&2
	exit 1
fi

mkdir -p build
echo "$commit" >"build/$1.commit.new"
mv "build/$1.commit.new" "build/$1.commit"
echo "$1 is at $commit"
