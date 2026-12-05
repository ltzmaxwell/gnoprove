#!/bin/sh
# The checked block in docs/coverage.md is derived, never typed by hand: this
# re-derives every line from the files the document names and diffs them in,
# so a number cannot drift from the oracles it is measured against.
set -e
cd "$(dirname "$0")/.."

TMP=.scratch/check-coverage.$$
mkdir -p "$TMP"
trap 'rm -rf "$TMP"' EXIT

fail=0
bad() { echo "FAIL: $*"; fail=1; }

want() { printf '%s\n' "$@" >> "$TMP/want"; }

# oracle/FILETESTS, written by check-filetests.sh.
F=oracle/FILETESTS
agree=$(sed -n 's/^agree: \([0-9]*\) of \([0-9]*\) scored$/\1 of \2 scored/p' "$F" | head -1)
want "FILETESTS        agree $agree"
dis=$(sed -n 's/^disagree: \([0-9]*\) (rows.*/\1/p' "$F" | head -1)
want "FILETESTS        disagree $dis rows"
other=$(sed -n 's/^other: \([0-9]*\)$/\1/p' "$F" | head -1)
want "FILETESTS        other $other"
rows=$(sed -n 's/^rows: \([0-9]*\) (.*/\1/p' "$F" | head -1)
want "FILETESTS        rows $rows"
verdicts=$(sed -n 's/^verdicts: //p' "$F" | head -1)
want "FILETESTS        verdicts $verdicts"

# oracle/EXPOSURE_GEN, written by gen-exposure.sh.
G=oracle/EXPOSURE_GEN
want "EXPOSURE_GEN     generated $(sed -n 's/^generated: \([0-9]*\)$/\1/p' "$G" | head -1)"
want "EXPOSURE_GEN     refused $(sed -n 's/^refused: \([0-9]*\)$/\1/p' "$G" | head -1)"
want "EXPOSURE_GEN     vm-run $(sed -n 's/^vm-run: \([0-9]*\)$/\1/p' "$G" | head -1)"
want "EXPOSURE_GEN     vm-confirmed $(sed -n 's/^vm-confirmed: \([0-9]*\)$/\1/p' "$G" | head -1)"
want "EXPOSURE_GEN     misses $(sed -n 's/^misses: \([0-9]*\)$/\1/p' "$G" | head -1)"

# oracle/EXPOSURE_DYN, written by check-exposure-dyn.sh.
D=oracle/EXPOSURE_DYN
want "EXPOSURE_DYN     scenarios $(sed -n 's/^scenarios: \([0-9]*\)$/\1/p' "$D" | head -1)"
want "EXPOSURE_DYN     dynamic-units $(sed -n 's/^dynamic-units: \([0-9]*\)$/\1/p' "$D" | head -1)"
want "EXPOSURE_DYN     static-entries $(sed -n 's/^static-entries: \([0-9]*\)$/\1/p' "$D" | head -1)"
want "EXPOSURE_DYN     over-approximation $(sed -n 's/^over-approximation: \([0-9]*\)$/\1/p' "$D" | head -1)"
want "EXPOSURE_DYN     misses $(sed -n 's/^misses: \([0-9]*\)$/\1/p' "$D" | head -1)"

loopholes=$(grep -c -v -e '^\s*#' -e '^\s*$' filetests/loopholes.txt || true)
want "loopholes        $loopholes files"

certs=$(ls testdata/certs/*.json | wc -l | tr -d ' ')
ccerts=$(find corpus -name '*.cert.json' | wc -l | tr -d ' ')
want "certificates     $((certs + ccerts))"

# docs/language.md's refusal catalogue and module list, from gen-specref.sh.
gen=$(sh scripts/gen-specref.sh)
refusals=$(printf '%s\n' "$gen" | sed -n '/BEGIN REF refusals/,/END REF refusals/p' | grep -c '^|' || true)
want "refusals         $((refusals - 2)) templates"
modules=$(printf '%s\n' "$gen" | sed -n '/BEGIN REF modules/,/END REF modules/p' | grep -c '^[a-z].*/' || true)
want "modules          $modules"

allowlist=$(grep -c -v -e '^\s*#' -e '^\s*$' oracle/ALLOW || true)
want "allowlist        $allowlist premises"

realms=$(grep -c -v -e '^\s*#' -e '^\s*$' replay/qualify.txt || true)
proved=$(awk '!/^\s*#/ && NF { s += $2 } END { print s + 0 }' replay/qualify.txt)
want "replay           $realms realms qualified"
want "replay-proved    $proved functions"

# The block the document carries, exactly between its markers.
awk '/BEGIN REF coverage/{on=1;next} on&&/END REF coverage/{exit} on' docs/coverage.md > "$TMP/have"
grep -v '^```' "$TMP/have" | grep -v '^$' > "$TMP/have.txt" || true

if ! diff -u "$TMP/have.txt" "$TMP/want" > "$TMP/diff"; then
	bad "the checked block in docs/coverage.md differs from the files (- document, + derived):"
	cat "$TMP/diff"
fi

[ "$fail" = 0 ] && echo "coverage matches." || exit 1
