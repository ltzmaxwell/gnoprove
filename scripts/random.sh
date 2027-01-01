#!/bin/sh
# Random programs for one machine's share of time: prog-gen on fresh seeds,
# plain and realm programs in turn, until MINUTES are over. Red on a wrong
# proof, on a run that broke, and when either kind got no answer at all.
#
# The programs stay inside the tested range (prog-gen -range); RANGE= writes the
# older, wider kind, whose proofs are "conditional" anyway.
#
#   RUN=12 PART=3/10 MINUTES=120 WORKERS=3 sh scripts/random.sh OUT   # OUT/summary.txt, logs, findings
#   sh scripts/random.sh -sum DIR...                        # adds the machines up
#
# A seed belongs to one RUN and PART. Repeat one with the command its log names.
# No warm prover: it never says "verified", so a finding would not be confirmed.
set -eu
cd "$(dirname "$0")/.."

# sum: totals per kind; red when a machine was red or left no summary.
sum() {
	awk -v want="${MACHINES:-0}" '
		$1 == "seed" { k = $2; n[k]++; w[k] += $4; a[k] += $5; p[k] += $6; o[k] += $7; f[k] += $8; u[k] += $9; b[k] += $10 }
		$1 == "end" { ends++; if ($2 != "ok") red = 1 }
		END {
			print "| programs | seeds | written | answered | rejected at the promise | no answer | unreadable Viper | seeds that broke | WRONG PROOFS |"
			print "|---|---|---|---|---|---|---|---|---|"
			split("plain realm", kinds, " ")
			for (i = 1; i <= 2; i++) { k = kinds[i]
				printf "| %s | %d | %d | %d | %d | %d | %d | %d | %d |\n", k, n[k], w[k], a[k], p[k], o[k], u[k], b[k], f[k]
				if (!a[k] || f[k] || b[k]) red = 1 }
			if (want && ends != want) { printf "\n%d of %d machines finished\n", ends, want; red = 1 }
			exit red
		}' "$@"
}
if [ "${1:-}" = -sum ]; then
	shift
	files=$(find "$@" -name summary.txt | sort)
	[ -n "$files" ] || { echo "random.sh: no summary.txt under $*"; exit 1; }
	# shellcheck disable=SC2086 # our own artifact names, no spaces
	sum $files
	exit
fi

[ $# = 1 ] || { echo "usage: sh scripts/random.sh OUT | -sum DIR..." >&2; exit 2; }
. scripts/part.sh
[ "$parts" -lt 100 ] || { echo "random.sh: at most 99 machines" >&2; exit 2; }
mkdir -p "$1/findings"
out=$(cd "$1" && pwd)
: > "$out/summary.txt"
TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT
trap 'exit 130' INT TERM
GEN=${GEN:-} BIN=${BIN:-} GNOBIN=${GNOBIN:-}
[ -n "$GEN" ] || { GEN=$TMP/prog-gen; go build -o "$GEN" ./prog-gen; }
[ -n "$BIN" ] || { BIN=$TMP/gnoprove; go build -o "$BIN" .; }
[ -n "$GNOBIN" ] || { GNOBIN=$TMP/gno; go build -C "${GNOROOT:-../gno}" -o "$GNOBIN" ./gnovm/cmd/gno; }
export GNOPROVE_TIMEOUT="${GNOPROVE_TIMEOUT:-3m}" GNOPROVE_CACHE=off GNOPROVE_WARM=0

range=${RANGE--range}
num() { sed -nE "s/$1/\\1/p" "$2" | head -1 | grep . || echo 0; }
stop=$(($(date +%s) + ${MINUTES:-120} * 60))
# work FIRST: every WORKERS-th seed from FIRST on, in a folder of its own.
# WORKERS is odd, so each worker does both kinds.
work() {
	k=$1 W=$TMP/w$1
	mkdir -p "$W"
	export GNOPROVE_SLOT_DIR="$TMP/slot$1"
	mkdir -p "$GNOPROVE_SLOT_DIR"
	while [ "$k" -lt "$least" ] || { [ "$(date +%s)" -lt "$stop" ] && [ "$k" -lt 1000 ]; }; do
		seed=$((${RUN:-0} * 100000 + part * 1000 + k))
		if [ $((k % 2)) = 0 ]; then kind=plain args="$range -n ${PLAIN:-100}"; else kind=realm args="$range -realm -n ${REALM:-30}"; fi
		log=$out/$kind-$seed.log
		echo "repeat: go run ./prog-gen $args -seed $seed -out DIR" > "$log"
		rc=0
		# shellcheck disable=SC2086 # args is a list
		"$GEN" $args -seed "$seed" -out "$W/w" -gnoprove "$BIN" -gno "$GNOBIN" -z3 "${Z3:-$HOME/.gnoprove/z3/bin}" > "$W/log" 2>&1 < /dev/null || rc=$?
		# A program that crashes the VM may be a chain bug: count it, print nothing of it.
		sed -E 's/VM: CRASH.*/VM: CRASH (repeat it to see)/' "$W/log" >> "$log"
		found=$(num '.* ([0-9]+) FINDINGS$' "$log")
		unread=$(sed -nE 's/^ *([0-9]+) malformed: .*/\1/p' "$log" | awk '{ s += $1 } END { print s + 0 }')
		broke=0
		# 1 is a finding, or a seed with no answer; anything else is the tool.
		if [ "$rc" -gt 1 ] || { [ "$rc" = 1 ] && [ "$found" = 0 ] && ! grep -q '^FAIL: ' "$log"; }; then broke=1; fi
		echo "seed $kind $seed $(num '^seed [0-9]+: ([0-9]+) written.*' "$log") $(num '^([0-9]+) false promises answered.*' "$log")" \
			"$(num '.*\(([0-9]+) rejected at the promise.*' "$log") $(num '.* ([0-9]+) without an answer.*' "$log") $found $unread $broke" >> "$out/summary.txt"
		tail -1 "$out/summary.txt"
		grep -E '^(FINDING|accepted )' "$log" || true
		if [ "$broke" = 1 ]; then tail -5 "$log"; fi
		if [ -d "$W/w/findings" ]; then cp -R "$W/w/findings/." "$out/findings/"; fi
		rm -rf "$W/w"
		k=$((k + workers))
	done
}
workers=${WORKERS:-1}
case "$workers" in 1|3|5) ;; *) echo "random.sh: WORKERS=$workers: want 1, 3 or 5" >&2; exit 2 ;; esac
least=2
[ "$workers" -lt 2 ] || least=$workers
pids='' w=0
while [ "$w" -lt "$workers" ]; do
	(trap - EXIT; work "$w") & pids="$pids $!"
	w=$((w + 1))
done
died=0
for p in $pids; do wait "$p" || died=1; done
rc=0
sum "$out/summary.txt" || rc=1
[ "$died" = 0 ] || { echo "random.sh: a worker stopped early"; rc=1; }
if [ "$rc" = 0 ]; then echo "end ok"; else echo "end red"; fi >> "$out/summary.txt"
exit "$rc"
