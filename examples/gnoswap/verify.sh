#!/usr/bin/env sh
# Reproduce all GnoSwap mainnet formal proofs against an unmodified checkout of
# https://github.com/gnoswap-labs/gnoswap (tested at commit bd08145).
#
# Usage:
#   GNOROOT=/path/to/gno GNOSWAP=/path/to/gnoswap sh examples/gnoswap/verify.sh
set -eu

GNOROOT="${GNOROOT:?set GNOROOT=/path/to/gnolang/gno}"
GNOSWAP="${GNOSWAP:?set GNOSWAP=/path/to/gnoswap-labs/gnoswap}"
BIN="${GNOPROVE_BIN:-./gnoprove}"
DIR="$(cd "$(dirname "$0")" && pwd)"
SPECLIB="$DIR/speclib"

export GNOROOT

echo "=== 1/4  gno.land/p/gnoswap/rbac/v1 (30/30 functions) ==="
"$BIN" -warm -verify -vacuity -strict-ai \
  -spec "$DIR/p_rbac_v1.spec.gno" \
  -emit-spec "$SPECLIB/gnoswap_rbac_v1.spec" \
  -o /tmp/gnoswap_p_rbac_v1.vpr \
  "$GNOSWAP/contract/p/gnoswap/rbac/v1"

echo "=== 2/4  gno.land/r/gnoswap/access/v1 (25/25 functions) ==="
"$BIN" -warm -verify -vacuity -strict-ai \
  -speclib "$SPECLIB" \
  -spec "$DIR/r_access_v1.spec.gno" \
  -emit-spec "$SPECLIB/gnoswap_access_v1.spec" \
  -o /tmp/gnoswap_r_access_v1.vpr \
  "$GNOSWAP/contract/r/gnoswap/access/v1"

echo "=== 3/4  gno.land/r/gnoswap/gov/xgns (8/8 functions) ==="
"$BIN" -warm -verify -vacuity -strict-ai \
  -speclib "$SPECLIB" \
  -spec "$DIR/r_gov_xgns.spec.gno" \
  -o /tmp/gnoswap_r_gov_xgns.vpr \
  "$GNOSWAP/contract/r/gnoswap/gov/xgns"

echo "=== 4/4  gno.land/r/gnoswap/referral/v1 (20/21 functions; Render excluded) ==="
"$BIN" -warm -verify -vacuity -strict-ai -auto-fold \
  -speclib "$SPECLIB" \
  -spec "$DIR/r_referral_v1.spec.gno" \
  -func assertValidCaller,makeErrorWithDetails,GetReferral,HasReferral,IsEmpty,GetLastOpTimestamp,ContractAddress,TryRegister,NewKeeper,keeper.register,keeper.validateAddresses,keeper.has,keeper.get,keeper.isEmpty,keeper.getLastOpTimestamp,keeper.checkRateLimit,contractAddress,isRemovalRequest,init,init_2 \
  -o /tmp/gnoswap_r_referral_v1.vpr \
  "$GNOSWAP/contract/r/gnoswap/referral/v1"

echo "All GnoSwap verification targets passed."
