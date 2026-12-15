#!/bin/sh
# The scored test set (T133): filetests/main.go's two globs over
# gnovm/tests/files plus the interrealm_*.txtar, landed in corpus/tests and
# corpus/txtar with no missing and no extra file either way. Each file must
# match its source byte-for-byte except for `// @` and `/*@ … @*/` spec lines,
# which the P50 annotations add and which this script strips before comparing.
set -eu
cd "$(dirname "$0")/.."
# Point GNO at a gno checkout; GNOROOT is used when it is already set.
GNO=${GNO:-${GNOROOT:-../gno}}
FILES=$GNO/gnovm/tests/files
TXT=$GNO/gno.land/pkg/integration/testdata
TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT
bad=0
n=0

# want <listfile> <glob>...: the scored basenames, deduped and sorted.
want() {
	w=$1
	shift
	for f in "$@"; do
		if [ -f "$f" ]; then basename "$f"; fi
	done | sort -u > "$w"
}

# strip <in> <out>: drop gnoprove spec lines (`// @` and `/*@ … @*/` blocks)
# so an annotated corpus copy compares byte-identical to its unannotated
# source; regular `//` and `/*` comments are kept and must match.
strip() {
	sed -e '/^[[:space:]]*\/\/ @/d' \
	    -e '/^[[:space:]]*\/\*@/,/^[[:space:]]*@\*\//d' \
	    "$1" > "$2"
}

# check <corpus dir> <listfile> <source dir>: verbatim, no missing, no extra.
check() {
	cdir=$1
	list=$2
	sdir=$3
	n=0
	: > "$TMP/have"
	for f in "$cdir"/*; do
		case "$f" in *.verdict|*.vpr) continue ;; esac
		if [ -f "$f" ]; then basename "$f" >> "$TMP/have"; fi
	done
	sort -u -o "$TMP/have" "$TMP/have"
	while IFS= read -r b; do
		n=$((n + 1))
		if [ ! -f "$cdir/$b" ]; then
			echo "check-corpustests: FAIL: missing $cdir/$b"
			bad=1
		elif ! strip "$cdir/$b" "$TMP/stripped" || ! cmp -s "$sdir/$b" "$TMP/stripped"; then
			echo "check-corpustests: FAIL: $cdir/$b is not verbatim"
			bad=1
		fi
	done < "$list"
	comm -13 "$list" "$TMP/have" > "$TMP/extra"
	while IFS= read -r b; do
		echo "check-corpustests: FAIL: unexpected $cdir/$b"
		bad=1
	done < "$TMP/extra"
}

want "$TMP/tests" "$FILES"/zrealm*.gno "$FILES"/*cross*.gno
check corpus/tests "$TMP/tests" "$FILES"
nt=$n
want "$TMP/txtar" "$TXT"/interrealm_*.txtar
check corpus/txtar "$TMP/txtar" "$TXT"
nx=$n

if [ "$bad" != 0 ]; then
	echo "check-corpustests: FAIL: corpus/tests and corpus/txtar must mirror the scored set of $GNO"
	exit 1
fi
echo "check-corpustests: $nt filetests and $nx txtars verbatim vs $GNO"
