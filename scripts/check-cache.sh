#!/bin/sh
# Prove the verdict cache is sound and used: a second identical run replays,
# an edited entry is detected and replaced, a timeout is never stored, and
# GNOPROVE_CACHE=off runs again. One Silicon at a time on this machine.
set -eu
cd "$(dirname "$0")/.."
Z="${GNOPROVE_Z3:-$HOME/.gnoprove/z3}/bin"
TMP=$(mktemp -d)
DBG="$TMP/check-cache.log"
log() { echo "$*" >> "$DBG"; }
: > "$DBG"
held=0
release() { if [ "$held" = 1 ]; then touch /tmp/prover-free; held=0; fi; }
trap 'release; rm -rf "$TMP"' EXIT
trap 'release; exit 130' INT TERM
fail() { log "FAIL: $*"; echo "check-cache: FAIL: $*" >&2; exit 1; }

go build -o "$TMP/gnoprove" .

until [ -e /tmp/prover-free ] &&
	[ "$(docker ps --filter name=gnoprove- --format '{{.Names}}' | grep -v '^gnoprove-warm-' | grep -c . || true)" = 0 ]; do
	sleep 5
done
rm -f /tmp/prover-free
held=1

FIX=testdata/vacuous.gno
VPR="$TMP/fix.vpr"
CACHE="$TMP/verdicts"
run() { GNOPROVE_CACHE="$CACHE" "$TMP/gnoprove" "$@"; }

# 1. The same file twice: the second run replays the stored verdict.
run -verify -gate -z3 "$Z" -o "$VPR" "$FIX" > "$TMP/out1" 2> "$TMP/err1"
log "run1: out=[$(cat "$TMP/out1")] err=[$(cat "$TMP/err1")]"
run -verify -gate -z3 "$Z" -o "$VPR" "$FIX" > "$TMP/out2" 2> "$TMP/err2"
log "run2: out=[$(cat "$TMP/out2")] err=[$(cat "$TMP/err2")]"
log "cache dir: $(ls "$CACHE" 2>&1)"
cmp -s "$TMP/out1" "$TMP/out2" || fail "two runs printed different output"
grep -F 'cache: verdict replayed' "$TMP/err2" > /dev/null ||
	fail "the second run did not replay"
echo "replay: identical output, cache: verdict replayed"

# 2. Edit one character of the stored text: the digest catches it, the run
# replaces the entry, and the next run replays the repaired one.
ENTRY=$(find "$CACHE" -type f | head -1)
[ -n "$ENTRY" ] || fail "no cache entry was written"
perl -pi -e 's/("text":")./${1}X/' "$ENTRY"
log "corrupted entry $(basename "$ENTRY")"
run -verify -gate -z3 "$Z" -o "$VPR" "$FIX" > "$TMP/out3" 2> "$TMP/err3"
log "run3: out=[$(cat "$TMP/out3")] err=[$(cat "$TMP/err3")]"
cmp -s "$TMP/out1" "$TMP/out3" || fail "the re-run after corruption differed"
grep -F 'mismatch' "$TMP/err3" > /dev/null ||
	fail "the edited text was not detected"
run -verify -gate -z3 "$Z" -o "$VPR" "$FIX" > "$TMP/out4" 2> "$TMP/err4"
grep -F 'cache: verdict replayed' "$TMP/err4" > /dev/null ||
	fail "the replaced entry did not replay"
echo "corrupt: mismatch detected, re-run, entry replaced"

# 3. A timeout is not an answer: nothing is stored, and the second run runs.
SLOW=testdata/avl.gno
TCACHE="$TMP/timeout-verdicts"
GNOPROVE_CACHE="$TCACHE" GNOPROVE_TIMEOUT=1s "$TMP/gnoprove" -verify -gate -z3 "$Z" \
	-o "$TMP/slow.vpr" "$SLOW" > "$TMP/out5" 2> "$TMP/err5" || true
GNOPROVE_CACHE="$TCACHE" GNOPROVE_TIMEOUT=1s "$TMP/gnoprove" -verify -gate -z3 "$Z" \
	-o "$TMP/slow.vpr" "$SLOW" > "$TMP/out6" 2> "$TMP/err6" || true
log "timeout dir: $(ls "$TCACHE" 2>&1); err6=[$(cat "$TMP/err6")]"
if [ -d "$TCACHE" ] && [ -n "$(find "$TCACHE" -type f | head -1)" ]; then
	fail "a timed-out run wrote a cache entry"
fi
grep -F 'cache: verdict replayed' "$TMP/err6" > /dev/null &&
	fail "a timed-out verdict was replayed"
echo "timeout: verdict not cached; the second run ran again"

# 4. GNOPROVE_CACHE=off disables the cache entirely.
GNOPROVE_CACHE=off "$TMP/gnoprove" -verify -gate -z3 "$Z" -o "$VPR" "$FIX" \
	> "$TMP/out7" 2> "$TMP/err7"
cmp -s "$TMP/out1" "$TMP/out7" || fail "cache off printed different output"
grep -F 'cache: verdict replayed' "$TMP/err7" > /dev/null &&
	fail "cache off still replayed"
echo "cache off: ran again"

release
echo "check-cache: ok"
