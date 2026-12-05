#!/bin/sh
# T113: the dynamic exposure oracle. Runs every oracle/realms/* filetest on the
# VM and checks each dynamically exposed object (the VM's object graph, owner
# chains to V) maps to a static EXPOSED entry of gnoprove -realms. Writes
# oracle/EXPOSURE_DYN; no prover needed.
set -eu
cd "$(dirname "$0")/.."
GNO=$(cd "${GNO:-${GNOROOT:-../gno}}" && pwd)
TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT
go build -o "$TMP/gnoprove" .
go build -o "$TMP/dyn" ./filetests/dyn
"$TMP/dyn" -gno "$GNO" -gnoprove "$TMP/gnoprove" -root oracle/realms -out oracle/EXPOSURE_DYN
