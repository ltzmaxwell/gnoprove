#!/bin/sh
# gnoprove: a red tree cannot be committed. Written after committing one
# twice on the day the rule went into AGENTS.md -- a rule nobody enforces
# is a rule you will break while reading it.
#
# Only runs when the commit touches gnoprove/, and only the two-second
# checks; the backend suite is far too slow for a hook.
if git diff --cached --name-only | grep -q '^gnoprove/.*\.go$'; then
	cd "$(git rev-parse --show-toplevel)/gnoprove" || exit 1
	go vet ./... || { echo "pre-commit: go vet failed"; exit 1; }
	go test ./... || { echo "pre-commit: go test failed (go test -update if a golden is meant to change)"; exit 1; }
fi
