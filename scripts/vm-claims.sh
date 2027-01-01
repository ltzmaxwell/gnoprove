#!/bin/sh
# The VM's own tests asked backwards: each value that a test of gno prints is
# claimed to be another one, and a proof of that is a wrong proof (vmclaims).
#
#   PART=3/10 WORKERS=3 sh scripts/vm-claims.sh OUT   # OUT/log, claims, findings
#   sh scripts/vm-claims.sh -sum DIR...               # adds the machines up
set -eu
cd "$(dirname "$0")/.."
if [ "${1:-}" = -sum ]; then
	shift
	files=$(find "$@" -name log | sort)
	[ -n "$files" ] || { echo "vm-claims.sh: no log under $*"; exit 1; }
	# shellcheck disable=SC2086 # our own artifact names, no spaces
	awk -v want="${MACHINES:-0}" '
		$1 == "sum" { ends++; t += $3; q += $5; c += $7; a += $9; k += $11; w += $14 }
		/ WRONG / && $1 != "sum" && $(NF-1) != 0 && $NF != "WRONG" { found = found "\n" $0 }
		END {
			print "| tests of the VM | asked about | values claimed | answered | known exactly | WRONG PROOFS |"
			print "|---|---|---|---|---|---|"
			printf "| %d | %d | %d | %d | %d | %d |\n", t, q, c, a, k, w
			if (found) print found
			if (want && ends != want) { printf "\n%d of %d machines finished\n", ends, want; w++ }
			exit (w > 0 || a == 0)
		}' $files
	exit
fi
[ $# = 1 ] || { echo "usage: sh scripts/vm-claims.sh OUT | -sum DIR..." >&2; exit 2; }
. scripts/part.sh
GNO=$(cd "${GNO:-${GNOROOT:-../gno}}" && pwd)
mkdir -p "$1"
out=$(cd "$1" && pwd)
TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT
trap 'exit 130' INT TERM
BIN=${BIN:-} GNOBIN=${GNOBIN:-}
go build -o "$TMP/vmclaims" ./vmclaims
go build -o "$TMP/filetests" ./filetests
[ -n "$BIN" ] || { BIN=$TMP/gnoprove; go build -o "$BIN" .; }
[ -n "$GNOBIN" ] || { GNOBIN=$TMP/gno; go build -C "$GNO" -o "$GNOBIN" ./gnovm/cmd/gno; }
# imports resolve as the VM's own test runner resolves them
"$TMP/filetests" root -gno "$GNO" -out "$TMP/root"
export GNOPROVE_TIMEOUT="${GNOPROVE_TIMEOUT:-5m}" GNOPROVE_CACHE=off GNOPROVE_WARM=0
rc=0
# shellcheck disable=SC2086 # ARGS is a list: -only REGEX, -vm-only
"$TMP/vmclaims" -gno "$GNO" -root "$TMP/root" -gnobin "$GNOBIN" -gnoprove "$BIN" -z3 "${Z3:-$HOME/.gnoprove/z3/bin}" \
	-out "$TMP/w" -part "$part/$parts" -workers "${WORKERS:-1}" ${ARGS:-} > "$out/log" 2>&1 || rc=$?
tail -40 "$out/log"
for d in claims findings; do
	if [ -d "$TMP/w/$d" ]; then cp -R "$TMP/w/$d" "$out/"; fi
done
exit "$rc"
