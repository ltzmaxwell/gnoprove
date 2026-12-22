#!/bin/sh
# Reproduces all Phase 1 Silicon + vacuity verification proofs
# over unmodified All in Bits IBC v2 & governance realms
# (allinbits/gno-realms @ 60d6e5f6fef1755e22e3b671749a0c76b0f8f68e).
#
# Usage:
#   sh examples/aib-ibc/verify.sh <aib-realms-dir> [gnoroot]
#   AIB_REALMS=/path/to/gno-realms GNOROOT=/path/to/gno sh examples/aib-ibc/verify.sh
set -eu

REPO_ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
AIB_COMMIT="60d6e5f6fef1755e22e3b671749a0c76b0f8f68e"

AIB_REALMS="${1:-${AIB_REALMS:-}}"
GNOROOT="${2:-${GNOROOT:-}}"

if [ -z "$AIB_REALMS" ] || [ -z "$GNOROOT" ]; then
	echo "usage: sh examples/aib-ibc/verify.sh <aib-realms-dir> <gnoroot>" >&2
	echo "   or: AIB_REALMS=/path/to/gno-realms GNOROOT=/path/to/gno sh examples/aib-ibc/verify.sh" >&2
	exit 2
fi

AIB_REALMS="$(cd "$AIB_REALMS" && pwd)"
GNOROOT="$(cd "$GNOROOT" && pwd)"
export GNOROOT

GOT_COMMIT="$(git -C "$AIB_REALMS" rev-parse HEAD 2>/dev/null || true)"
if [ "$GOT_COMMIT" != "$AIB_COMMIT" ]; then
	echo "aib-ibc/verify.sh: commit mismatch in $AIB_REALMS" >&2
	echo "  want: $AIB_COMMIT" >&2
	echo "  got:  ${GOT_COMMIT:-not a git checkout}" >&2
	exit 1
fi

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

BIN="${GNOPROVE_BIN:-$TMP/gnoprove-aib}"
if [ ! -x "$BIN" ]; then
	(cd "$REPO_ROOT" && go build -o "$BIN" .)
fi

SPECDIR="$REPO_ROOT/examples/aib-ibc"
SPECLIB="$SPECDIR/speclib"
NOCACHE=""
if [ "${AIB_NO_CACHE:-0}" = "1" ]; then
	NOCACHE="-no-cache"
fi
# Note: these proofs rely on user -speclib modules in examples/aib-ibc/speclib
# (whose assumed contracts are printed on PREMISES and probed for vacuity by
# -vacuity), so they do not run under -strict-ai (which forbids user-supplied
# assume func axioms).
COMMON="-speclib $SPECLIB -verify -vacuity -z3 none $NOCACHE"

# Run every target, then fail if any did: one failure must not hide the rest.
total=0 failed=0
prove() {
	total=$((total + 1))
	"$BIN" "$@" || { failed=$((failed + 1)); echo "NOT PROVED"; }
}
finish() {
	echo "$((total - failed)) of $total targets pass."
	[ "$failed" -eq 0 ]
}

echo "=== 1/7 gno.land/p/aib/authority/v0 (7/7 source funcs + lit1 = 8 Viper methods) ==="
# shellcheck disable=SC2086
prove $COMMON -spec "$SPECDIR/p_authority_v0.spec.gno" \
	-o "$TMP/aib_authority.vpr" \
	"$AIB_REALMS/gno.land/p/aib/authority/v0"

echo "=== 2/7 gno.land/p/aib/decisions/v0 (24/25 core funcs + lit1, lit3 = 26 Viper methods; excludes Ledger.Page renderer) ==="
# shellcheck disable=SC2086
prove $COMMON -spec "$SPECDIR/p_decisions_v0.spec.gno" \
	-func "DAOGoverns,GovernorLine,GovernorJSON,Decision.Copy,Decision.Pending,Decision.Queued,Decision.State,key,Ledger.Record,Ledger.Get,Ledger.Find,Ledger.Last,Ledger.Size,Ledger.Apply,Ledger.Spend,Ledger.Cancel,Ledger.Due,Ledger.Each,Ledger.JSON,Expired,itoa,Clocks,ClocksJSON,line" \
	-o "$TMP/aib_decisions.vpr" \
	"$AIB_REALMS/gno.land/p/aib/decisions/v0"

echo "=== 3/7 gno.land/p/aib/ibc/host/v0/packet_key.gno (6/6 funcs = 6 Viper methods) ==="
# shellcheck disable=SC2086
prove $COMMON -spec "$SPECDIR/p_ibc_host_packet_key.spec.gno" \
	-o "$TMP/aib_host_pk.vpr" \
	"$AIB_REALMS/gno.land/p/aib/ibc/host/v0/packet_key.gno"

echo "=== 4/7 gno.land/r/aib/ibc/core/admin.gno (23/23 funcs + lit1 = 24 Viper methods) ==="
# shellcheck disable=SC2086
prove $COMMON -spec "$SPECDIR/r_core_admin.spec.gno" \
	-o "$TMP/aib_core_admin.vpr" \
	"$AIB_REALMS/gno.land/r/aib/ibc/core/admin.gno"

echo "=== 5/7 gno.land/r/aib/ibc/core/app.gno (8/12 core funcs = 8 Viper methods) ==="
# ApproveApp and UnpauseApp call assumed sibling assertGovernance while store.routes
# holds foreign interface app.IBCApp, so they are refused under sound sibling havoc
# and excluded by -func; -partial allows emitting the 8 selected functions.
# shellcheck disable=SC2086
prove $COMMON -partial -spec "$SPECDIR/r_core_app.spec.gno" \
	-func "RegisterApp,AppPkgPath,IsAppPending,pendingKey,PauseApp,pauseApp,IsAppPaused,setAppPaused" \
	-o "$TMP/aib_core_app.vpr" \
	"$AIB_REALMS/gno.land/r/aib/ibc/core/app.gno"

echo "=== 6/7 gno.land/r/aib/ibc/core/emit.gno (12/12 funcs, 11 exported anti-forgery gates = 12 Viper methods) ==="
# shellcheck disable=SC2086
prove $COMMON -spec "$SPECDIR/r_core_emit.spec.gno" \
	-o "$TMP/aib_core_emit.vpr" \
	"$AIB_REALMS/gno.land/r/aib/ibc/core/emit.gno"

echo "=== 7/7 gno.land/r/aib/ibc/ibcgov/ibcgov.gno (9/9 funcs, 8 annotated = 9 Viper methods) ==="
# shellcheck disable=SC2086
prove $COMMON -spec "$SPECDIR/r_ibcgov_core.spec.gno" \
	-o "$TMP/aib_ibcgov_core.vpr" \
	"$AIB_REALMS/gno.land/r/aib/ibc/ibcgov/ibcgov.gno"

finish
