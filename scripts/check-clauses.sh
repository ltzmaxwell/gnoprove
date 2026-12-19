#!/bin/sh
# Translate every file run.sh pins and look for what it pins: each clause of a
# provemsg line and each method of run.want must be in the generated Viper, or
# the prover can never report it. No prover, no Docker.
set -e
cd "$(dirname "$0")/.."
[ -x gnoprove ] || go build -o gnoprove .
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
Z3FLAG= n=0 missing=0
gone() { echo "check-clauses: $*"; missing=$((missing+1)); }
# vprof <flags> <file>: translate into $tmp/x.vpr.
vprof() {
	rm -f "$tmp/x.vpr"
	./gnoprove -o "$tmp/x.vpr" "$@" > "$tmp/log" 2>&1 || true
	[ -s "$tmp/x.vpr" ]
}
provemsg() {
	flags=
	while [ $# -gt 2 ]; do
		case "$1" in -verify|-vacuity|-counterexample) ;; *) flags="$flags $1" ;; esac
		shift
	done
	n=$((n+1))
	vprof $flags "$1" || { gone "$1: no translation"; return 0; }
	grep -F -- "$2" "$tmp/x.vpr" > /dev/null || gone "$1: no line holds [$2]"
	for m in $(awk -v f="$1" '$1 == f { $1 = ""; gsub(/\?/, ""); print }' run.want); do
		grep -E "^(method|function|predicate) $m\\b" "$tmp/x.vpr" > /dev/null || gone "$1: no method $m"
	done
}
grep -E '^provemsg ' scripts/run.sh > "$tmp/cases"
. "$tmp/cases"
echo "check-clauses: $n pinned clauses, $missing cannot match"
[ "$missing" = 0 ]
