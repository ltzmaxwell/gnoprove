#!/bin/sh
# T55 replay spike: back up mainnet blocks 1..TO with tx-archive, annotate each
# tx with its mainnet height and DeliverTx result, replay the whole prefix as
# genesis txs (signatures skipped) into a local in-process gnoland, and compare.
set -eu
HERE=$(cd "$(dirname "$0")" && pwd)
GNO=${GNO:-$(cd "$HERE/../../gno" && pwd)}
REMOTE=${REMOTE:-https://rpc.gno.land}
REALM=$(cat "$HERE/REALM")
FROM=${FROM:-85000}  # the slice: blocks FROM..TO; 1..FROM-1 is its prefix
TO=${TO:-87999}
PROBE=${PROBE:-'wugnot.TotalSupply(); wugnot.BalanceOf(address("$CALLER"))'}
CHUNKS="1:50000 50001:$((FROM - 1)) $FROM:$TO"
CACHE=$HERE/cache
mkdir -p "$CACHE/bin"

echo "realm: $REALM slice: $FROM..$TO prefix: 1..$((FROM - 1)) remote: $REMOTE"
[ -x "$CACHE/bin/tx-archive" ] || (cd "$GNO/contribs/tx-archive" && GOWORK=off go build -o "$CACHE/bin/tx-archive" ./cmd) > "$CACHE/build.log" 2>&1 || { cat "$CACHE/build.log"; exit 1; }
(cd "$HERE" && GOWORK=off go build -o "$CACHE/bin/replay" .) > "$CACHE/build.log" 2>&1 || { cat "$CACHE/build.log"; exit 1; }

if [ ! -s "$CACHE/genesis.json" ]; then
	curl -sS -m 1200 -o "$CACHE/genesis.json.tmp" "$REMOTE/genesis"
	mv "$CACHE/genesis.json.tmp" "$CACHE/genesis.json"
fi

: > "$CACHE/history.jsonl.tmp"
for c in $CHUNKS; do
	a=${c%:*} b=${c#*:}
	bk=$CACHE/backup-$a-$b.jsonl an=$CACHE/annotated-$a-$b.jsonl
	if [ ! -s "$bk" ]; then
		rm -f "$bk.tmp"
		"$CACHE/bin/tx-archive" backup -remote "$REMOTE" -from-block "$a" -to-block "$b" \
			-batch 1000 -output-path "$bk.tmp" > "$CACHE/backup-$a-$b.log" 2>&1
		mv "$bk.tmp" "$bk"
	fi
	if [ ! -s "$an" ]; then
		"$CACHE/bin/replay" annotate -remote "$REMOTE" -archive "$bk" -from "$a" -to "$b" -out "$an.tmp" 2> "$CACHE/annotate-$a-$b.log" || { cat "$CACHE/annotate-$a-$b.log"; exit 1; }
		mv "$an.tmp" "$an"
	fi
	echo "backup $a..$b: $(wc -l < "$bk" | tr -d ' ') txs (tx-archive), annotated with height and mainnet result"
	cat "$an" >> "$CACHE/history.jsonl.tmp"
done
mv "$CACHE/history.jsonl.tmp" "$CACHE/history.jsonl"

"$CACHE/bin/replay" code -remote "$REMOTE" -gnoroot "$GNO" -realm "$REALM" -out "$CACHE/onchain/$REALM" 2> "$CACHE/code.log" || { cat "$CACHE/code.log"; exit 1; }

# The node runs in-process in the helper; the trap stops it with the script.
"$CACHE/bin/replay" run -gnoroot "$GNO" -genesis "$CACHE/genesis.json" -archive "$CACHE/history.jsonl" \
	-realm "$REALM" -probe "$PROBE" -node-dir "$CACHE/node" -from "$FROM" -to "$TO" 2> "$CACHE/node.log" &
pid=$!
trap 'kill $pid 2>/dev/null || true' EXIT INT TERM
wait $pid
