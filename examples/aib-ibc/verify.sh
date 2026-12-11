#!/bin/sh
# Reproduces all Phase 1 Silicon + vacuity + -strict-ai verification proofs
# over unmodified All in Bits IBC v2 & governance realms
# (allinbits/gno-realms @ 60d6e5f6fef1755e22e3b671749a0c76b0f8f68e).
#
# Usage:
#   GNOROOT=/path/to/gno AIB_REALMS=/path/to/gno-realms sh examples/aib-ibc/verify.sh
set -eu

GNOROOT="${GNOROOT:-/Users/maxwell/workbench/gno/gno}"
AIB_REALMS="${AIB_REALMS:-/Users/maxwell/workbench/gno-realms}"
export GNOROOT

BIN="/tmp/gnoprove-aib-verify"
go build -o "$BIN" .
trap 'rm -f "$BIN" /tmp/aib_verify_*.vpr' EXIT

SPECDIR="examples/aib-ibc"
SPECLIB="$SPECDIR/speclib"
COMMON="-speclib $SPECLIB -verify -vacuity -strict-ai -z3 none -no-cache"

echo "=== 1/7 gno.land/p/aib/authority/v0 (7/7 source funcs + lit1 = 8 Viper methods) ==="
"$BIN" $COMMON -spec "$SPECDIR/p_authority_v0.spec.gno" \
  -o /tmp/aib_verify_authority.vpr \
  "$AIB_REALMS/gno.land/p/aib/authority/v0"

echo "=== 2/7 gno.land/p/aib/decisions/v0 (24/25 core funcs + lit1, lit3 = 26 Viper methods; excludes Ledger.Page renderer) ==="
"$BIN" -speclib "$SPECLIB" -spec "$SPECDIR/p_decisions_v0.spec.gno" \
  -func "DAOGoverns,GovernorLine,GovernorJSON,Decision.Copy,Decision.Pending,Decision.Queued,Decision.State,key,Ledger.Record,Ledger.Get,Ledger.Find,Ledger.Last,Ledger.Size,Ledger.Apply,Ledger.Spend,Ledger.Cancel,Ledger.Due,Ledger.Each,Ledger.JSON,Expired,itoa,Clocks,ClocksJSON,line" \
  -verify -strict-ai -z3 none -no-cache \
  -o /tmp/aib_verify_decisions.vpr \
  "$AIB_REALMS/gno.land/p/aib/decisions/v0"

echo "=== 3/7 gno.land/p/aib/ibc/host/v0/packet_key.gno (6/6 funcs = 6 Viper methods) ==="
"$BIN" $COMMON -spec "$SPECDIR/p_ibc_host_packet_key.spec.gno" \
  -o /tmp/aib_verify_host_pk.vpr \
  "$AIB_REALMS/gno.land/p/aib/ibc/host/v0/packet_key.gno"

echo "=== 4/7 gno.land/r/aib/ibc/core/admin.gno (23/23 funcs + lit1 = 24 Viper methods) ==="
"$BIN" $COMMON -spec "$SPECDIR/r_core_admin.spec.gno" \
  -o /tmp/aib_verify_core_admin.vpr \
  "$AIB_REALMS/gno.land/r/aib/ibc/core/admin.gno"

echo "=== 5/7 gno.land/r/aib/ibc/core/app.gno (8/12 core funcs = 8 Viper methods) ==="
"$BIN" -speclib "$SPECLIB" -spec "$SPECDIR/r_core_app.spec.gno" \
  -func "RegisterApp,AppPkgPath,IsAppPending,pendingKey,PauseApp,pauseApp,IsAppPaused,setAppPaused" \
  -verify -strict-ai -z3 none -no-cache \
  -o /tmp/aib_verify_core_app.vpr \
  "$AIB_REALMS/gno.land/r/aib/ibc/core/app.gno"

echo "=== 6/7 gno.land/r/aib/ibc/core/emit.gno (12/12 funcs, 11 exported anti-forgery gates = 12 Viper methods) ==="
"$BIN" $COMMON -spec "$SPECDIR/r_core_emit.spec.gno" \
  -o /tmp/aib_verify_core_emit.vpr \
  "$AIB_REALMS/gno.land/r/aib/ibc/core/emit.gno"

echo "=== 7/7 gno.land/r/aib/ibc/ibcgov/ibcgov.gno (9/9 funcs, 8 annotated = 9 Viper methods) ==="
"$BIN" $COMMON -spec "$SPECDIR/r_ibcgov_core.spec.gno" \
  -o /tmp/aib_verify_ibcgov_core.vpr \
  "$AIB_REALMS/gno.land/r/aib/ibc/ibcgov/ibcgov.gno"

echo "ALL PHASE 1 AIB IBC VERIFICATION CHECKS PASSED."
