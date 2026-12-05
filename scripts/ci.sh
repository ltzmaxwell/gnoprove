#!/bin/sh
# CI entry point: sh scripts/ci.sh <stage>..., stages unit, front, oracle, untested,
# prover, measure (manual). Stages run in sequence: check-readme and
# check-untested write fixed-name files, so no two checks run at once.
set -eu
cd "$(dirname "$0")/.."
GNOROOT=$(cd "${GNOROOT:-../gno}" && pwd) || { echo "ci.sh: FAIL: no gno tree (set GNOROOT)"; exit 1; }
export GNOROOT
Z3BIN=${GNOPROVE_Z3:-$HOME/.gnoprove/z3}/bin

usage() { echo "usage: sh scripts/ci.sh unit|front|cache|oracle|untested|prover|measure ..." >&2; exit 2; }
step() { echo "=== ci.sh $stage: $*"; }

# The prover is a shared resource on a dev machine (one Silicon at a time);
# on a CI runner nothing else holds it, so the marker is created there.
held=0
release() { if [ "$held" = 1 ]; then touch /tmp/prover-free; held=0; fi; }
trap release EXIT
trap 'release; exit 130' INT TERM
needdocker() {
	command -v docker > /dev/null 2>&1 || { echo "ci.sh $stage: FAIL: docker not on PATH (the prover runs in it)"; exit 1; }
	docker info > /dev/null 2>&1 || { echo "ci.sh $stage: FAIL: docker daemon not reachable"; exit 1; }
	[ -z "${GITHUB_ACTIONS:-}" ] || touch /tmp/prover-free
}
acquire() {
	until [ -e /tmp/prover-free ] &&
		[ "$(docker ps --filter name=gnoprove- --format '{{.Names}}' | grep -c . || true)" = 0 ]; do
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
	step gen-exposure; sh scripts/gen-exposure.sh -ci # translation only: a new accepted shape fails
	step check-filetests; sh scripts/check-filetests.sh -ci # translation only: a row drifting from oracle/FILETESTS fails
	step check-corpustests; sh scripts/check-corpustests.sh # corpus/tests + corpus/txtar mirror the scored set verbatim
	step check-verdicts; sh scripts/check-verdicts.sh # corpus/VERDICTS indexes the landed files' oracle verdicts
	step check-exposure-dyn; sh scripts/check-exposure-dyn.sh # VM object graph vs static EXPOSED, no prover
	step check-verified; sh scripts/check-verified.sh -ci # examples/verified translation gate
	step replay; (cd replay && GOWORK=off go vet ./... && GOWORK=off go test ./...) # own go.mod and replace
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
	if [ -f scripts/check-links.sh ]; then step check-links; sh scripts/check-links.sh; fi
	step check-specref; sh scripts/check-specref.sh
	step check-doc-examples; sh scripts/check-doc-examples.sh
}

# The cache's own soundness and watermark (check-cache.sh holds the marker).
cache() {
	needdocker
	getz3
	step check-cache; sh scripts/check-cache.sh
}

oracle() {
	GNOBIN=${GNOBIN:-${TMPDIR:-/tmp}/gnoprove-ci-gno}
	export GNOBIN
	step "gno binary from $GNOROOT"; go build -C "$GNOROOT" -o "$GNOBIN" ./gnovm/cmd/gno
	step check-premises; sh scripts/check-premises.sh
}

# Certifies each excerpt with the prover (check-untested takes the marker).
untested() {
	needdocker
	getz3
	step check-untested; sh scripts/check-untested.sh
	step "check-untested -core"; sh scripts/check-untested.sh -core
}

# run.sh's positive set, held to run.want (run.sh takes the marker per run).
prover() {
	needdocker
	getz3
	step "check-untested -core -recheck"; sh scripts/check-untested.sh -core -recheck
	step "run.sh -positive"; Z3="$Z3BIN" sh scripts/run.sh -positive
	step check-verified; sh scripts/check-verified.sh
}

measure() {
	needdocker
	getz3
	step measure.sh; acquire; sh scripts/measure.sh; release
}

[ $# -gt 0 ] || usage
for stage in "$@"; do
	case "$stage" in unit|front|cache|oracle|untested|prover|measure) ;; *) usage ;; esac
done
for stage in "$@"; do
	"$stage"
	echo "=== ci.sh $stage: ok"
done
