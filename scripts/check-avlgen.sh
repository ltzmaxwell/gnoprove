#!/bin/sh
# Fails when a committed testdata/avl*.gno or .vpr differs from what
# gen-avl-fixtures.sh rebuilds from corpus avl_read.gno and testdata/avlgen.
set -eu
cd "$(dirname "$0")/.."
sh scripts/gen-avl-fixtures.sh --check
