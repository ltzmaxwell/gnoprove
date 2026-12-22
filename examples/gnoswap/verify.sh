#!/usr/bin/env sh
# Reproduce all GnoSwap mainnet formal proofs (Hybrid Viper+Z3 + Lean 4)
# against an unmodified checkout of https://github.com/gnoswap-labs/gnoswap
# (pinned at commit bd08145540bb59f0904dcecb54ee0282410b58f9).
#
# Usage:
#   sh examples/gnoswap/verify.sh <gnoswap-dir> <gnoroot>
#   GNOSWAP=/path/to/gnoswap GNOROOT=/path/to/gno sh examples/gnoswap/verify.sh
set -eu

GNOSWAP_COMMIT="bd08145540bb59f0904dcecb54ee0282410b58f9"

GNOSWAP="${1:-${GNOSWAP:-}}"
GNOROOT="${2:-${GNOROOT:-}}"

if [ -z "$GNOSWAP" ] || [ -z "$GNOROOT" ]; then
	echo "usage: sh examples/gnoswap/verify.sh <gnoswap-dir> <gnoroot>" >&2
	echo "   or: GNOSWAP=/path/to/gnoswap GNOROOT=/path/to/gno sh examples/gnoswap/verify.sh" >&2
	exit 2
fi

GNOSWAP="$(cd "$GNOSWAP" && pwd)"
GNOROOT="$(cd "$GNOROOT" && pwd)"
export GNOSWAP GNOROOT

GOT_COMMIT="$(git -C "$GNOSWAP" rev-parse HEAD 2>/dev/null || true)"
if [ "$GOT_COMMIT" != "$GNOSWAP_COMMIT" ]; then
	echo "gnoswap/verify.sh: commit mismatch in $GNOSWAP" >&2
	echo "  want: $GNOSWAP_COMMIT" >&2
	echo "  got:  ${GOT_COMMIT:-not a git checkout}" >&2
	exit 1
fi

DIR="$(cd "$(dirname "$0")" && pwd)"
ROOT="$(cd "$DIR/../.." && pwd)"
SPECLIB="$DIR/speclib"
MANIFEST="$DIR/lean_premises.json"

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

BIN="${GNOPROVE_BIN:-$TMP/gnoprove-gnoswap}"
if [ ! -x "$BIN" ]; then
	(cd "$ROOT" && go build -o "$BIN" .)
fi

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

echo "=== 0/10  Lean 4 companion proofs (BitVec256, Limbs, BitMath, TickMath; 0 sorry) ==="
if command -v lake >/dev/null 2>&1; then
	(cd "$ROOT/lean" && lake build && lake exe check-axioms)
	if [ -x "${GNOBIN:-$ROOT/bin/gno}" ] || command -v gno >/dev/null 2>&1; then
		echo "=== 0b    GnoVM <-> Lean 4 differential parity ==="
		sh "$ROOT/scripts/check-lean-diff.sh"
	fi
else
	echo "note: lake not on PATH; using pre-generated manifest $MANIFEST"
fi

echo "=== 1/10  gno.land/p/gnoswap/rbac/v1 (30/30 functions) ==="
prove -warm -verify -vacuity -strict-ai \
	-spec "$DIR/p_rbac_v1.spec.gno" \
	-emit-spec "$SPECLIB/gnoswap_rbac_v1.spec" \
	-o "$TMP/gnoswap_p_rbac_v1.vpr" \
	"$GNOSWAP/contract/p/gnoswap/rbac/v1"

# Targets 2..9 consume user -speclib modules in examples/gnoswap/speclib/
# (whose assumed contracts are printed on PREMISES and probed by -vacuity), so
# they do not pass -strict-ai (which forbids user-supplied assume func axioms).
echo "=== 2/10  gno.land/r/gnoswap/access/v1 (25/25 functions) ==="
prove -warm -verify -vacuity \
	-speclib "$SPECLIB" \
	-spec "$DIR/r_access_v1.spec.gno" \
	-emit-spec "$SPECLIB/gnoswap_access_v1.spec" \
	-o "$TMP/gnoswap_r_access_v1.vpr" \
	"$GNOSWAP/contract/r/gnoswap/access/v1"

echo "=== 3/10  gno.land/r/gnoswap/gov/xgns (8/8 functions) ==="
prove -warm -verify -vacuity \
	-speclib "$SPECLIB" \
	-spec "$DIR/r_gov_xgns.spec.gno" \
	-o "$TMP/gnoswap_r_gov_xgns.vpr" \
	"$GNOSWAP/contract/r/gnoswap/gov/xgns"

echo "=== 4/10  gno.land/r/gnoswap/referral/v1 (20/21 functions; Render excluded) ==="
prove -warm -verify -vacuity -auto-fold \
	-speclib "$SPECLIB" \
	-spec "$DIR/r_referral_v1.spec.gno" \
	-func assertValidCaller,makeErrorWithDetails,GetReferral,HasReferral,IsEmpty,GetLastOpTimestamp,ContractAddress,TryRegister,NewKeeper,keeper.register,keeper.validateAddresses,keeper.has,keeper.get,keeper.isEmpty,keeper.getLastOpTimestamp,keeper.checkRateLimit,contractAddress,isRemovalRequest,init,init_2 \
	-o "$TMP/gnoswap_r_referral_v1.vpr" \
	"$GNOSWAP/contract/r/gnoswap/referral/v1"

echo "=== 5/10  gno.land/p/gnoswap/gnsmath/v1/sqrt_price_math.gno (14/14 functions, +Lean manifest) ==="
prove -warm -verify -vacuity \
	-speclib "$SPECLIB" \
	-lean-manifest "$MANIFEST" \
	-spec "$DIR/p_gnsmath_sqrt_price_math.spec.gno" \
	-o "$TMP/gnoswap_p_gnsmath_sqrt_price_math.vpr" \
	"$GNOSWAP/contract/p/gnoswap/gnsmath/v1/sqrt_price_math.gno"

echo "=== 6/10  gno.land/p/gnoswap/gnsmath/v1/swap_math.gno (3/3 functions, +Lean manifest) ==="
prove -warm -verify -vacuity \
	-speclib "$SPECLIB" \
	-lean-manifest "$MANIFEST" \
	-spec "$DIR/p_gnsmath_swap_math.spec.gno" \
	-o "$TMP/gnoswap_p_gnsmath_swap_math.vpr" \
	"$GNOSWAP/contract/p/gnoswap/gnsmath/v1/swap_math.gno"

echo "=== 7/10  gno.land/p/gnoswap/gnsmath/v1/liquidity_math.gno (9/9 functions, +Lean manifest) ==="
prove -warm -verify -vacuity \
	-speclib "$SPECLIB" \
	-lean-manifest "$MANIFEST" \
	-spec "$DIR/p_gnsmath_liquidity_math.spec.gno" \
	-o "$TMP/gnoswap_p_gnsmath_liquidity_math.vpr" \
	"$GNOSWAP/contract/p/gnoswap/gnsmath/v1/liquidity_math.gno"

echo "=== 8/10  gno.land/r/gnoswap/emission (50/50 functions + init_genesis) ==="
prove -warm -verify -vacuity \
	-speclib "$SPECLIB" \
	-spec "$DIR/r_emission.spec.gno" \
	-o "$TMP/gnoswap_r_emission.vpr" \
	"$GNOSWAP/contract/r/gnoswap/emission"

# Stop warm Silicon before running Carbon so only one prover runs at a time.
"$BIN" -warm-stop || true

echo "=== 9/10  gno.land/p/gnoswap/gnsmath/v1/safe_math.gno (11/11 functions, Carbon -check-overflow +Lean manifest) ==="
prove -backend carbon -check-overflow -verify -vacuity \
	-speclib "$SPECLIB" \
	-lean-manifest "$MANIFEST" \
	-spec "$DIR/p_gnsmath_safe_math.spec.gno" \
	-o "$TMP/gnoswap_p_gnsmath_safe_math.vpr" \
	"$GNOSWAP/contract/p/gnoswap/gnsmath/v1/safe_math.gno"

finish
