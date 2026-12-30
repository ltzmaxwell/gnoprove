#!/bin/sh
# The slow half of check-foreign-grid.sh: the prover itself must report every
# case that translates as failing. No answer counts as a failure too.
# usage: prove-foreign-grid.sh DEPTH [PART/PARTS]   env: GNOPROVE_BIN, GRID_OUT, GRID_BATCH
set -eu
cd "$(dirname "$0")/.."
OUT=${GRID_OUT:-$(mktemp -d "${TMPDIR:-/tmp}/foreign-grid.XXXXXX")}
[ -n "${GRID_OUT:-}" ] || trap 'rm -rf "$OUT"' EXIT
mkdir -p "$OUT"
BIN=${GNOPROVE_BIN:-$OUT/gnoprove}
[ -n "${GNOPROVE_BIN:-}" ] || go build -o "$BIN" .
Z3=${GNOPROVE_Z3:-$HOME/.gnoprove/z3}/bin
part=${2:-1/1}
GRID_OUT=$OUT GNOPROVE_BIN=$BIN sh scripts/check-foreign-grid.sh "$1"
rm -rf "$OUT/small"
"$OUT/gen" -depth "$1" -batch "${GRID_BATCH:-15}" -skip "$OUT/skip" -out "$OUT/small" >/dev/null
i=0 cases=0 bad=0
for d in "$OUT"/small/b*; do
	i=$((i + 1))
	[ $((i % ${part#*/})) = $((${part%/*} % ${part#*/})) ] || continue
	"$BIN" -verify -vacuity -z3 "$Z3" -realms "$d/realms" -o "$d/out" >"$d/log" 2>&1 </dev/null || true
	sed -n 's/^func \(F_[A-Za-z0-9_]*\).*/\1/p' "$d/realms/witness.gno" | sort -u >"$d/all"
	{
		grep -oE 'in F_[A-Za-z0-9_]*' "$d/log" | cut -c4- || true
		# a closure or method of a case, by the line that fails
		sed -n 's,^[^ ]*witness\.gno:\([0-9][0-9]*\): in .*,\1,p' "$d/log" | sort -nu >"$d/lines"
		awk 'NR == FNR { bad[$1] = 1; next } /^func F_/ { n = $2; sub(/\(.*/, "", n) } /^func \(T_F_/ { n = $2; gsub(/^\(T_|\)$/, "", n) } /^}/ { n = "" } bad[FNR] && n != "" { print n }' "$d/lines" "$d/realms/witness.gno"
	} | sort -u >"$d/failed"
	cases=$((cases + $(wc -l <"$d/all")))
	comm -23 "$d/all" "$d/failed" >"$d/missing"
	[ -s "$d/missing" ] || continue
	bad=$((bad + $(wc -l <"$d/missing")))
	echo "$(basename "$d"): $(grep -E 'timed out|INCONCLUSIVE|verified [0-9]+ functions' "$d/log" | head -1)"
	sed 's/^/  not reported as failing: /' "$d/missing"
done
echo "foreign grid, proved: part $part, $cases cases, not reported $bad"
[ "$cases" -gt 0 ] && [ "$bad" = 0 ]
