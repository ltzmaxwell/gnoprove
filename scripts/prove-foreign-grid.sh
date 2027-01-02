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
rm -rf "$OUT/small" "$OUT/alone"
"$OUT/gen" -depth "$1" -batch "${GRID_BATCH:-15}" -skip "$OUT/skip" -out "$OUT/small" >/dev/null

# prove DIR: its cases go to DIR/all, those not reported as failing to DIR/missing
prove() {
	"$BIN" -verify -vacuity -z3 "$Z3" -realms "$1/realms" -o "$1/out" >"$1/log" 2>&1 </dev/null || true
	sed -n 's/^func \(F_[A-Za-z0-9_]*\).*/\1/p' "$1/realms/witness.gno" | sort -u >"$1/all"
	{
		grep -oE 'in F_[A-Za-z0-9_]*' "$1/log" | cut -c4- || true
		# a closure, method or helper of a case, by the line that fails
		sed -n 's,^[^ ]*witness\.gno:\([0-9][0-9]*\): in .*,\1,p' "$1/log" | sort -nu >"$1/lines"
		awk 'NR == FNR { bad[$1] = 1; next } /^func F_/ { n = $2; sub(/\(.*/, "", n) } /^func f_F_/ { n = $2; sub(/^f_/, "", n); sub(/\(.*/, "", n) } /^func \([GT]_F_/ { n = $2; gsub(/^\([GT]_|\)$/, "", n) } /^func init\(\) .*Keep_F_/ { n = $0; sub(/.*Keep_/, "", n); sub(/\(.*/, "", n) } /^}/ { n = "" } bad[FNR] && n != "" { print n }' "$1/lines" "$1/realms/witness.gno"
	} | sort -u >"$1/failed"
	comm -23 "$1/all" "$1/failed" >"$1/missing"
}

i=0 cases=0 bad=0
: >"$OUT/again"
for d in "$OUT"/small/b*; do
	i=$((i + 1))
	[ $((i % ${part#*/})) = $((${part%/*} % ${part#*/})) ] || continue
	prove "$d"
	cases=$((cases + $(wc -l <"$d/all")))
	cat "$d/missing" >>"$OUT/again"
done
if [ -s "$OUT/again" ]; then # a neighbour may have had the whole package refused: ask alone
	sort -u "$OUT/again" -o "$OUT/again"
	cut -d' ' -f2 "$OUT/checks" | sort -u | comm -23 - "$OUT/again" >"$OUT/skip1"
	"$OUT/gen" -depth "$1" -batch 1 -skip "$OUT/skip1" -out "$OUT/alone" >/dev/null
	for d in "$OUT"/alone/b*; do
		prove "$d"
		[ -s "$d/missing" ] || continue
		bad=$((bad + 1))
		echo "not reported as failing: $(cat "$d/missing"): $(grep -E 'timed out|INCONCLUSIVE|(verified|conditional) [0-9]+ functions' "$d/log" | tail -1)"
	done
fi
echo "foreign grid, proved: part $part, $cases cases, $(wc -l <"$OUT/again" | tr -d ' ') asked again alone, not reported $bad"
[ "$cases" -gt 0 ] && [ "$bad" = 0 ]
