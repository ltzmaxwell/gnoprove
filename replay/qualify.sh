#!/bin/sh
# Print each examples realm with (a) a verified source and (b) direct calls in
# the archive: "<path> <verified functions> <history calls>". Calls are txs
# with a MsgCall into the realm, what check.sh evaluates. (a) is read from
# qualify.txt; -verify re-measures it (the prover, under /tmp/prover-free).
set -eu
HERE=$(cd "$(dirname "$0")" && pwd)
ROOT=$(cd "$HERE/.." && pwd)
GNO=${GNO:-$(cd "$HERE/../../gno" && pwd)}
HIST=$HERE/cache/history.jsonl
RES=$HERE/qualify.txt
[ -s "$HIST" ] || { echo "missing $HIST: run replay/spike.sh first" >&2; exit 1; }

calls() { grep -c "\"pkg_path\":\"$1\"" "$HIST" || true; }

if [ "${1:-}" = -verify ]; then
	RUN=$HERE/run/qualify
	held=0
	trap '[ $held = 0 ] || touch /tmp/prover-free' EXIT INT TERM
	mkdir -p "$RUN"
	(cd "$HERE/.." && go build -o "$HERE/run/gnoprove" .)
	echo "# <realm> <functions -verify proved> <source>; written by qualify.sh -verify" > "$RES.tmp"
	for d in $(cd "$GNO/examples" && find gno.land/r -name '*.gno' ! -name '*_test.gno' ! -name '*_filetest.gno' | xargs -n1 dirname | sort -u); do
		[ "$(calls "$d")" -gt 0 ] || continue
		src=$ROOT/corpus/$d/${d##*/}.gno  # the annotated replay source, when there is one
		[ -f "$src" ] || src=$GNO/examples/$d
		log=$RUN/$(echo "$d" | tr / _).log
		until [ -e /tmp/prover-free ] && [ "$(docker ps --filter name=gnoprove- --format '{{.Names}}' | grep -c . || true)" = 0 ]; do sleep 15; done
		rm -f /tmp/prover-free; held=1
		spec=; [ -d "$(dirname "$src")/spec" ] && spec=-speclib=spec
		(cd "$(dirname "$src")" && "$HERE/run/gnoprove" -z3 "${GNOPROVE_Z3:-$HOME/.gnoprove/z3}/bin" $spec -partial -verify -o "$RUN/x.vpr" "$src") > "$log" 2>&1 || true
		touch /tmp/prover-free; held=0
		n=$(sed -nE 's/^(verified|conditional) ([0-9]+) .*/\2/p' "$log" | head -1)
		src=${src#$HERE/}; echo "$d ${n:-0} ${src#$GNO/}" >> "$RES.tmp"
	done
	mv "$RES.tmp" "$RES"
fi

while read -r path n src; do
	case $path in "#"*|"") continue ;; esac
	c=$(calls "$path")
	[ "$n" -gt 0 ] && [ "$c" -gt 0 ] && echo "$path $n $c"
done < "$RES"
exit 0
