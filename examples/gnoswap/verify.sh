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

echo "=== 1/9  gno.land/p/gnoswap/rbac/v1 (30/30 functions) ==="
"$BIN" -warm -verify -vacuity -strict-ai \
  -spec "$DIR/p_rbac_v1.spec.gno" \
  -emit-spec "$SPECLIB/gnoswap_rbac_v1.spec" \
  -o /tmp/gnoswap_p_rbac_v1.vpr \
  "$GNOSWAP/contract/p/gnoswap/rbac/v1"

echo "=== 2/9  gno.land/r/gnoswap/access/v1 (25/25 functions) ==="
"$BIN" -warm -verify -vacuity -strict-ai \
  -speclib "$SPECLIB" \
  -spec "$DIR/r_access_v1.spec.gno" \
  -emit-spec "$SPECLIB/gnoswap_access_v1.spec" \
  -o /tmp/gnoswap_r_access_v1.vpr \
  "$GNOSWAP/contract/r/gnoswap/access/v1"

echo "=== 3/9  gno.land/r/gnoswap/gov/xgns (8/8 functions) ==="
"$BIN" -warm -verify -vacuity -strict-ai \
  -speclib "$SPECLIB" \
  -spec "$DIR/r_gov_xgns.spec.gno" \
  -o /tmp/gnoswap_r_gov_xgns.vpr \
  "$GNOSWAP/contract/r/gnoswap/gov/xgns"

echo "=== 4/9  gno.land/r/gnoswap/referral/v1 (20/21 functions; Render excluded) ==="
"$BIN" -warm -verify -vacuity -strict-ai -auto-fold \
  -speclib "$SPECLIB" \
  -spec "$DIR/r_referral_v1.spec.gno" \
  -func assertValidCaller,makeErrorWithDetails,GetReferral,HasReferral,IsEmpty,GetLastOpTimestamp,ContractAddress,TryRegister,NewKeeper,keeper.register,keeper.validateAddresses,keeper.has,keeper.get,keeper.isEmpty,keeper.getLastOpTimestamp,keeper.checkRateLimit,contractAddress,isRemovalRequest,init,init_2 \
  -o /tmp/gnoswap_r_referral_v1.vpr \
  "$GNOSWAP/contract/r/gnoswap/referral/v1"

echo "=== 5/9  gno.land/p/gnoswap/gnsmath/v1/sqrt_price_math.gno (14/14 functions) ==="
"$BIN" -warm -verify -vacuity -strict-ai \
  -speclib "$SPECLIB" \
  -spec "$DIR/p_gnsmath_sqrt_price_math.spec.gno" \
  -o /tmp/gnoswap_p_gnsmath_sqrt_price_math.vpr \
  "$GNOSWAP/contract/p/gnoswap/gnsmath/v1/sqrt_price_math.gno"

echo "=== 6/9  gno.land/p/gnoswap/gnsmath/v1/swap_math.gno (3/3 functions) ==="
"$BIN" -warm -verify -vacuity -strict-ai \
  -speclib "$SPECLIB" \
  -spec "$DIR/p_gnsmath_swap_math.spec.gno" \
  -o /tmp/gnoswap_p_gnsmath_swap_math.vpr \
  "$GNOSWAP/contract/p/gnoswap/gnsmath/v1/swap_math.gno"

echo "=== 7/9  gno.land/p/gnoswap/gnsmath/v1/liquidity_math.gno (9/9 functions) ==="
"$BIN" -warm -verify -vacuity -strict-ai \
  -speclib "$SPECLIB" \
  -spec "$DIR/p_gnsmath_liquidity_math.spec.gno" \
  -o /tmp/gnoswap_p_gnsmath_liquidity_math.vpr \
  "$GNOSWAP/contract/p/gnoswap/gnsmath/v1/liquidity_math.gno"

echo "=== 8/9  gno.land/r/gnoswap/emission (50/50 functions + init_genesis) ==="
"$BIN" -warm -verify -vacuity -strict-ai \
  -speclib "$SPECLIB" \
  -spec "$DIR/r_emission.spec.gno" \
  -o /tmp/gnoswap_r_emission.vpr \
  "$GNOSWAP/contract/r/gnoswap/emission"

# Stop warm Silicon before running Carbon so only one prover runs at a time.
"$BIN" -warm-stop || true

echo "=== 9/9  gno.land/p/gnoswap/gnsmath/v1/safe_math.gno (11/11 functions, Carbon -check-overflow) ==="
"$BIN" -backend carbon -check-overflow -verify -vacuity -strict-ai \
  -speclib "$SPECLIB" \
  -spec "$DIR/p_gnsmath_safe_math.spec.gno" \
  -o /tmp/gnoswap_p_gnsmath_safe_math.vpr \
  "$GNOSWAP/contract/p/gnoswap/gnsmath/v1/safe_math.gno"

echo "All 9 GnoSwap verification targets passed (170 functions across 6 packages/realms)."
