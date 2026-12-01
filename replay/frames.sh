#!/bin/sh
# T57: trace every realm frame the VM mints while replaying the T55 slice
# (an overlay build of the read-only gno checkout, no copy), and check the
# std/realm model's Previous/IsCode/IsUser claims at each hop. -mutate
# claims the tx signer is Previous below the root, and must disagree.
set -eu
HERE=$(cd "$(dirname "$0")" && pwd)
GNO=${GNO:-$(cd "$HERE/../../gno" && pwd)}
REALM=$(cat "$HERE/REALM")
FROM=${FROM:-85000}
TO=${TO:-87999}
CACHE=$HERE/cache
OV=$CACHE/framesvm
MUTATE=
[ "${1:-}" = -mutate ] && MUTATE=-mutate
for f in "$CACHE/history.jsonl" "$CACHE/genesis.json"; do
	[ -s "$f" ] || { echo "missing $f: run replay/spike.sh first" >&2; exit 1; }
done
VMDIR=$GNO/gnovm/pkg/gnolang
mkdir -p "$OV" "$CACHE/bin"
# One call added to installCrossingCur, after the frame's Cur is set.
awk '/^func \(m \*Machine\) installCrossingCur/ {f=1}
	f && /argtv := m.PeekValue\(cx.NumArgs\)/ {print; print "\tviaCross := !argtv.IsUndefined()"; next}
	f && /m.LastFrame\(\).Cur = crlm/ {print; print "\ttraceCrossing(m, pkgPath, crlm, viaCross)"; f=0; n++; next}
	{print} END {if (n != 1) exit 1}' "$VMDIR/op_call.go" > "$OV/op_call.go" || { echo "frames: op_call.go patch did not apply" >&2; exit 1; }
cp "$HERE/framesvm/trace.go.in" "$OV/frames_trace.go"
printf '{"Replace":{"%s":"%s","%s":"%s"}}\n' "$VMDIR/op_call.go" "$OV/op_call.go" "$VMDIR/frames_trace.go" "$OV/frames_trace.go" > "$OV/overlay.json"
(cd "$HERE" && GOWORK=off go build -tags frames -overlay "$OV/overlay.json" -o "$CACHE/bin/replay-frames" .) > "$CACHE/build.log" 2>&1 || { cat "$CACHE/build.log"; exit 1; }

"$CACHE/bin/replay-frames" frames $MUTATE -gnoroot "$GNO" -genesis "$CACHE/genesis.json" -archive "$CACHE/history.jsonl" \
	-realm "$REALM" -node-dir "$CACHE/node-frames$MUTATE" -from "$FROM" -to "$TO" 2> "$CACHE/frames-node$MUTATE.log" &
pid=$!
trap 'kill $pid 2>/dev/null || true' EXIT INT TERM
wait $pid
