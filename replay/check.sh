#!/bin/sh
# Check the certificate's proved clauses of one annotated realm against the
# T55 replay: check.sh <realm-path> [-mutate]. Reads corpus/<realm>/<name>.gno
# and .cert.json; -mutate flips one comparison and must then disagree.
set -eu
HERE=$(cd "$(dirname "$0")" && pwd)
ROOT=$(cd "$HERE/.." && pwd)
GNO=${GNO:-$(cd "$HERE/../../gno" && pwd)}
REMOTE=${REMOTE:-https://rpc.gno.land}
[ $# -ge 1 ] || { echo "usage: check.sh <realm-path> [-mutate]" >&2; exit 2; }
REALM=$1
NAME=${REALM##*/}
DIR=corpus/$REALM
[ "$(cat "$ROOT/$DIR/REALM" 2>/dev/null)" = "$REALM" ] || { echo "$DIR/REALM does not name $REALM" >&2; exit 1; }
# Optional corpus/<realm>/RANGE: "FROM TO", the blocks whose calls are checked.
RANGE="85000 87999"
[ -f "$ROOT/$DIR/RANGE" ] && RANGE=$(cat "$ROOT/$DIR/RANGE")
FROM=${FROM:-${RANGE% *}}
TO=${TO:-${RANGE#* }}
GASMODE=${GASMODE:-}
CACHE=$HERE/cache
RUN=$HERE/run  # this checkout's binaries, plans and logs: the cache is shared
SRC=$DIR/$NAME.gno
CERT=$DIR/$NAME.cert.json
MUTATE=
[ "${2:-}" = -mutate ] && MUTATE=-mutate
ONCHAIN=$CACHE/onchain/$REALM
mkdir -p "$RUN"
(cd "$HERE/.." && go build -o "$RUN/gnoprove" .) > "$RUN/build.log" 2>&1 || { cat "$RUN/build.log"; exit 1; }
(cd "$HERE" && GOWORK=off go build -o "$RUN/replay" .) > "$RUN/build.log" 2>&1 || { cat "$RUN/build.log"; exit 1; }
# Optional corpus/<realm>/ONCHAIN: the on-chain file <name>.gno is, when the
# realm has no file of that name; the other .gno files beside it are its
# on-chain siblings, verbatim but for '// @' lines (a package-scope
# certificate proves them too).
FILE=$NAME.gno
[ -f "$ROOT/$DIR/ONCHAIN" ] && FILE=$(cat "$ROOT/$DIR/ONCHAIN")
if [ ! -s "$ONCHAIN/$FILE" ]; then
	"$RUN/replay" code -remote "$REMOTE" -gnoroot "$GNO" -realm "$REALM" -out "$ONCHAIN" 2> "$RUN/code.log" || { cat "$RUN/code.log"; exit 1; }
fi
for f in "$CACHE/history.jsonl" "$CACHE/genesis.json" "$ONCHAIN/$FILE"; do
	[ -s "$f" ] || { echo "missing $f: run replay/spike.sh first" >&2; exit 1; }
done

cd "$HERE/.."
if grep -v '^[[:space:]]*// @' "$SRC" | cmp -s - "$ONCHAIN/$FILE"; then
	echo "source: $SRC is the on-chain $REALM/$FILE plus $(grep -c '^[[:space:]]*// @' "$SRC") '// @' lines"
else
	echo "source: $SRC is NOT the on-chain $FILE plus '// @' lines" >&2
	exit 1
fi
for f in "$DIR"/*.gno; do
	[ "$f" = "$SRC" ] && continue
	grep -v '^[[:space:]]*// @' "$f" | cmp -s - "$ONCHAIN/${f##*/}" || { echo "sibling: $f is NOT the on-chain ${f##*/} plus '// @' lines" >&2; exit 1; }
	echo "sibling: $f is the on-chain ${f##*/} plus $(grep -c '^[[:space:]]*// @' "$f") '// @' lines"
done
PLAN=$RUN/plan-$NAME.json
"$RUN/gnoprove" -replay "$CERT" -o "$PLAN" "$SRC"

"$RUN/replay" check -plan "$PLAN" $MUTATE -gnoroot "$GNO" -genesis "$CACHE/genesis.json" -gas-mode "$GASMODE" \
	-archive "$CACHE/history.jsonl" -realm "$REALM" -node-dir "$RUN/node-check-$NAME$MUTATE" -from "$FROM" -to "$TO" \
	2> "$RUN/check-node-$NAME$MUTATE.log" &
pid=$!
trap 'kill $pid 2>/dev/null || true' EXIT INT TERM
wait $pid
