#!/bin/sh
# gno's interrealm tests as a corpus for the realm model (T104b): every
# gnovm/tests/files/zrealm*.gno and *cross*.gno of the pinned tree and the 7
# interrealm_*.txtar, each a -realms directory (filetests/ extracts them);
# the verdict is scored against the file's expected ending. A txtar is one
# row per realm file inside it, and a FAILED-WRITE where the filetest's
# // Error: names a line must be blamed at that same line.
#
# Full mode: -verify on every directory in one prover holding; writes
# oracle/FILETESTS. -ci: translation only, fails when a row's translation
# (refused with its message, or translated) drifts from oracle/FILETESTS.
set -eu
cd "$(dirname "$0")/.."
GNO=$(cd "${GNO:-${GNOROOT:-../gno}}" && pwd)
GNOROOT="$GNO" sh scripts/check-gnoroot.sh > /dev/null
MODE=full
case "${1:-}" in -ci) MODE=ci ;; -preview) MODE=preview ;; "") ;; *) echo "usage: sh scripts/check-filetests.sh [-ci|-preview]" >&2; exit 2 ;; esac
TMP=$(mktemp -d)
held=0
release() {
	if [ -x "${TMP:-}/gnoprove" ]; then "$TMP/gnoprove" -warm-stop >/dev/null 2>&1 || true; fi
	if [ "$held" = 1 ]; then touch /tmp/prover-free; held=0; fi
}
trap 'release; rm -rf "$TMP"' EXIT
trap 'release; exit 130' INT TERM
go build -o "$TMP/gnoprove" .
go build -o "$TMP/filetests" ./filetests
# imports resolve as the VM's filetest runner resolves them (test stdlibs, extern)
"$TMP/filetests" root -gno "$GNO" -out "$TMP/root"
export GNOROOT="$TMP/root"
"$TMP/filetests" prep -gno "$GNO" -work "$TMP/w"
Z="${GNOPROVE_Z3:-$HOME/.gnoprove/z3}/bin"
VERIFY=
if [ "$MODE" = full ]; then
	VERIFY="-warm -verify -gate -z3 $Z"
	export GNOPROVE_TIMEOUT="${GNOPROVE_TIMEOUT:-10m}"
	until [ -e /tmp/prover-free ] &&
		[ "$(docker ps --filter name=gnoprove- --format '{{.Names}}' | grep -v '^gnoprove-warm-' | grep -c . || true)" = 0 ]; do
		sleep 10
	done
	rm -f /tmp/prover-free
	held=1
	echo "check-filetests: prover held from $(date +%Y-%m-%dT%H:%M:%S)"
fi
start=$(date +%s)
# every distinct directory once: the imported realms, the filetests, the txtars
{ cut -f2 "$TMP/w/deps.tsv"; cut -f2 "$TMP/w/manifest.tsv"; } | awk '!seen[$0]++' > "$TMP/dirs"
total=$(wc -l < "$TMP/dirs" | tr -d ' ')
i=0
while read -r d; do
	i=$((i + 1))
	# shellcheck disable=SC2086
	d="$TMP/w/$d"
	"$TMP/gnoprove" -realms "$d" -o "$d.vpr" $VERIFY > "$d.out" 2> "$d.err" || true
	if [ -n "${FILETESTS_PROGRESS:-}" ] && [ $((i % 20)) = 0 ]; then
		echo "$(date +%Y-%m-%dT%H:%M) holding: $i of $total run" >> "$FILETESTS_PROGRESS"
	fi
done < "$TMP/dirs"
wall=$(($(date +%s) - start))
release
case "$MODE" in
ci) "$TMP/filetests" ci -work "$TMP/w" -recorded oracle/FILETESTS ;;
preview) "$TMP/filetests" score -translate -work "$TMP/w" -out "${PREVIEW_OUT:-$TMP/preview}" ;;
full)
	echo "check-filetests: prover released at $(date +%Y-%m-%dT%H:%M:%S), wall ${wall}s for $total directories"
	"$TMP/filetests" score -work "$TMP/w" -out oracle/FILETESTS -diagnoses filetests/diagnoses.txt \
		-stamp "gnoprove $(git rev-parse --short HEAD), gno $(cat GNO_COMMIT | cut -c1-9), z3 from get-z3.sh, GNOPROVE_TIMEOUT=$GNOPROVE_TIMEOUT, $total directories, wall ${wall}s"
	sed -n '/^agree:/,/^verdicts:/p' oracle/FILETESTS
	;;
esac
# the extracted corpus, to inspect or rescore without rerunning: FILETESTS_KEEP=<dir>
[ -z "${FILETESTS_KEEP:-}" ] || cp -R "$TMP/w" "$FILETESTS_KEEP"
[ "$MODE" = ci ] && echo "check-filetests -ci: translation of $total directories in ${wall}s"
exit 0
