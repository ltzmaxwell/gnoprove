#!/bin/sh
# CI entry point: sh scripts/ci.sh <stage>..., stages unit, front, cache,
# oracle, untested, golden, prover, waves, examples, shapes, measure (manual).
# Stages run in sequence: check-readme and check-untested write fixed-name
# files, so no two checks run at once. Every scripts/check-*.sh and every
# examples/*/verify.sh is wired here (pinned by TestP33EveryScriptInCI).
set -eu
cd "$(dirname "$0")/.."
GNOROOT=$(cd "${GNOROOT:-../gno}" && pwd) || { echo "ci.sh: FAIL: no gno tree (set GNOROOT)"; exit 1; }
export GNOROOT
Z3BIN=${GNOPROVE_Z3:-$HOME/.gnoprove/z3}/bin

usage() { echo "usage: sh scripts/ci.sh unit|front|cache|oracle|untested|golden|prover|waves|examples|shapes|measure ..." >&2; exit 2; }
step() { echo "=== ci.sh $stage: $*"; }

# The prover is a shared resource on a dev machine (one Silicon at a time);
# on a CI runner or clean clone where no prover container is active, create the
# marker automatically so `sh scripts/ci.sh` runs cleanly out of the box.
held=0
release() { if [ "$held" = 1 ]; then touch /tmp/prover-free; held=0; fi; }
trap release EXIT
trap 'release; exit 130' INT TERM
active_provers() {
	docker ps --filter name=gnoprove- --format '{{.Names}}' | grep -v '^gnoprove-warm-' | grep -c . || true
}
needdocker() {
	command -v docker > /dev/null 2>&1 || { echo "ci.sh $stage: FAIL: docker not on PATH (the prover runs in it)"; exit 1; }
	docker info > /dev/null 2>&1 || { echo "ci.sh $stage: FAIL: docker daemon not reachable"; exit 1; }
	if [ -n "${GITHUB_ACTIONS:-}" ] || { [ ! -e /tmp/prover-free ] && [ "$(active_provers)" = 0 ]; }; then
		touch /tmp/prover-free
	fi
}
acquire() {
	until [ -e /tmp/prover-free ] && [ "$(active_provers)" = 0 ]; do
		sleep 5
	done
	rm -f /tmp/prover-free
	held=1
}
getz3() { step get-z3; sh get-z3.sh; test -x "$Z3BIN/z3"; }

unit() {
	step go build; go build -o gnoprove .
	step go vet; go vet ./...
	step go test; go test ./...
	step check-coverage; sh scripts/check-coverage.sh # re-derives docs/coverage.md's checked block
	step check-agree; sh scripts/check-agree.sh # spec vs code translation parity on testdata/agree.gno
	step check-clauses; sh scripts/check-clauses.sh # every clause run.sh pins is in the generated Viper
	step check-avlgen; sh scripts/check-avlgen.sh # testdata/avl*.gno/.vpr match avl_read.gno
	step check-backends -ci; sh scripts/check-backends.sh -ci # docs/backends.md present and current
	step gen-exposure; sh scripts/gen-exposure.sh -ci # translation only: a new accepted shape fails
	step check-filetests; sh scripts/check-filetests.sh -ci # translation only: a row drifting from oracle/FILETESTS fails
	step check-corpustests; sh scripts/check-corpustests.sh # corpus/tests + corpus/txtar mirror the scored set verbatim
	step check-verdicts; sh scripts/check-verdicts.sh # corpus/VERDICTS indexes the landed files' oracle verdicts
	step check-exposure-dyn; sh scripts/check-exposure-dyn.sh # VM object graph vs static EXPOSED, no prover
	step check-verified; sh scripts/check-verified.sh -ci # examples/verified translation gate
	step replay
	if [ -d ../gno ]; then
		(cd replay && GOWORK=off go vet ./... && GOWORK=off go test ./...)
	else
		RTMP=$(mktemp -d)
		sed "s|=> \.\./\.\./gno|=> $GNOROOT|" replay/go.mod > "$RTMP/go.mod"
		cp replay/go.sum "$RTMP/go.sum"
		(cd replay && GOWORK=off go vet -modfile="$RTMP/go.mod" ./... && GOWORK=off go test -modfile="$RTMP/go.mod" ./...)
		rm -rf "$RTMP"
	fi
}

front() {
	needdocker # check-quickstart pulls the image and proves one file
	getz3
	step check-gnoroot; sh scripts/check-gnoroot.sh
	step check-readme; sh scripts/check-readme.sh
	step check-verbatim; sh scripts/check-verbatim.sh
	step check-sugar; sh scripts/check-sugar.sh
	step check-faults; sh scripts/check-faults.sh
	step check-quickstart; acquire; sh scripts/check-quickstart.sh; release
	step check-links; sh scripts/check-links.sh
	step check-specref; sh scripts/check-specref.sh
	step check-doc-examples; sh scripts/check-doc-examples.sh
}

# The cache's own soundness and watermark (check-cache.sh holds the marker).
cache() {
	needdocker
	getz3
	step check-cache; sh scripts/check-cache.sh
}

# With CI set, the unit tests fail rather than skip when they have no gno.
gnobin() {
	GNOBIN=${GNOBIN:-${TMPDIR:-/tmp}/gnoprove-ci-gno}
	export GNOBIN
	step "gno binary from $GNOROOT"; go build -C "$GNOROOT" -o "$GNOBIN" ./gnovm/cmd/gno
}

oracle() {
	gnobin
	step check-premises; sh scripts/check-premises.sh
	step check-frame; sh scripts/check-frame.sh
	step "fp-count -vm"; sh scripts/fp-count.sh -vm
	step check-foreign-grid; sh scripts/check-foreign-grid.sh 1 # ways to write another realm's object: VM and translation
}

# Every assumption is tested, explained or in the backlog (no prover).
untested() {
	step check-untested; sh scripts/check-untested.sh
	step "check-untested -core"; sh scripts/check-untested.sh -core
	step core-selftest; sh oracle/core-selftest.sh
}

# What every pull request proves: the golden cases and the wrong-proof list.
golden() {
	needdocker
	getz3
	step "run.sh -golden"; Z3="$Z3BIN" sh scripts/run.sh -golden
	step "fp-count -check"; acquire; sh scripts/fp-count.sh -check; release
}

# run.sh's positive set, held to run.want (run.sh takes the marker per run).
# Many hours on one machine: PART=i/n does every n-th proof and vacuity file,
# and the short sweeps go with part 1. A red step does not hide the later ones.
prover() {
	needdocker
	getz3
	case "${PART:-1/1}" in 1/*) short=1 ;; *) short= ;; esac
	red=
	if [ -n "$short" ]; then
		step "check-untested -core -recheck"; sh scripts/check-untested.sh -core -recheck || red="$red check-untested"
		gnobin
	fi
	step "run.sh -positive"; Z3="$Z3BIN" sh scripts/run.sh -positive || red="$red run.sh"
	step check-vacuity; acquire; Z3="$Z3BIN" sh scripts/check-vacuity.sh || red="$red check-vacuity"; release
	if [ -n "$short" ]; then
		step check-verified; acquire; sh scripts/check-verified.sh || red="$red check-verified"; release
		step "fp-count -check"; acquire; sh scripts/fp-count.sh -check || red="$red fp-count"; release
	fi
	[ -z "$red" ] || { echo "ci.sh prover: FAIL:$red"; exit 1; }
}

# Re-proves the 70 packages the README counts, against examples/wave*/REPORT.md.
# WAVES="1 2" runs only those waves.
waves() {
	needdocker
	getz3
	step check-waves; acquire; sh scripts/check-waves.sh ${WAVES:-}; release
}

# External-repo example verification suites (each script pins & checks its
# source repo commit hash) plus Lean <-> GnoVM differential parity.
examples() {
	needdocker
	getz3
	AIB_DIR="${AIB_REALMS:-../gno-realms}"
	GNOSWAP_DIR="${GNOSWAP:-../gnoswap}"
	if [ -d "$AIB_DIR" ]; then
		step examples/aib-ibc/verify.sh; acquire; sh examples/aib-ibc/verify.sh "$AIB_DIR" "$GNOROOT"; release
	else
		echo "ci.sh examples: skip examples/aib-ibc/verify.sh (set AIB_REALMS=/path/to/gno-realms)"
	fi
	if [ -d "$GNOSWAP_DIR" ]; then
		step examples/gnoswap/verify.sh; acquire; sh examples/gnoswap/verify.sh "$GNOSWAP_DIR" "$GNOROOT"; release
		if command -v lake > /dev/null 2>&1; then
			GNOBIN=${GNOBIN:-${TMPDIR:-/tmp}/gnoprove-ci-gno}
			export GNOBIN
			[ -x "$GNOBIN" ] || go build -C "$GNOROOT" -o "$GNOBIN" ./gnovm/cmd/gno
			step check-lean-diff; GNOSWAP="$GNOSWAP_DIR" sh scripts/check-lean-diff.sh
		fi
	else
		echo "ci.sh examples: skip examples/gnoswap/verify.sh and scripts/check-lean-diff.sh (set GNOSWAP=/path/to/gnoswap)"
	fi
}

# Exhaustive depth-3 type-shape sweeps (internal + foreign setters, ~480 shapes each).
shapes() {
	needdocker
	getz3
	step check-shapes; sh scripts/check-shapes.sh
	step check-shapes-foreign; sh scripts/check-shapes-foreign.sh
}

measure() {
	needdocker
	getz3
	step measure.sh; acquire; sh scripts/measure.sh; release
}

[ $# -gt 0 ] || usage
for stage in "$@"; do
	case "$stage" in unit|front|cache|oracle|untested|golden|prover|waves|examples|shapes|measure) ;; *) usage ;; esac
done
for stage in "$@"; do
	"$stage"
	echo "=== ci.sh $stage: ok"
done
