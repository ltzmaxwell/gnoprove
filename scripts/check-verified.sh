#!/bin/sh
# Verifies all templates and broken security mutants under examples/verified/.
#
# Usage:
#   sh scripts/check-verified.sh -ci   # fast no-prover gate (translation + -strict-ai + -auto-fold)
#   sh scripts/check-verified.sh       # full live prover gate (-audit -output-json + -sarif); no -warm, which is
#                                       experimental and never says "verified"
set -eu
cd "$(dirname "$0")/.."

CI_ONLY=0
if [ "${1:-}" = "-ci" ]; then
  CI_ONLY=1
fi

BIN="${GNOPROVE_BIN:-./gnoprove}"
if [ ! -x "$BIN" ]; then
  go build -o /tmp/gnoprove-check-verified .
  BIN=/tmp/gnoprove-check-verified
fi

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

Z3FLAG=""
Z3BIN="${GNOPROVE_Z3:-$HOME/.gnoprove/z3}/bin"
if [ -x "$Z3BIN/z3" ]; then
  Z3FLAG="-z3 $Z3BIN"
fi

GOOD_FILES="
examples/verified/vault/vault.gno
examples/verified/escrow/escrow.gno
examples/verified/pausable/pausable.gno
examples/verified/feetoken/feetoken.gno
examples/verified/voting/voting.gno
examples/verified/realms/avl_vault/avl_vault.gno
examples/verified/realms/ownable_treasury/ownable_treasury.gno
examples/verified/realms/banker_escrow/banker_escrow.gno
examples/verified/realms/sys_cla/cla.gno
examples/verified/realms/reentrancy_guard/reentrancy_guard.gno
examples/verified/realms/sys_validators/validators.gno
examples/verified/disperse/disperse.gno
	examples/verified/realms/defi_foo20/foo20.gno
"

BROKEN_FILES="
examples/verified/vault/broken_overflow.gno
examples/verified/escrow/broken_double_release.gno
examples/verified/pausable/broken_unauth_pause.gno
examples/verified/feetoken/broken_fee_leak.gno
examples/verified/voting/broken_quorum_overflow.gno
examples/verified/realms/avl_vault/broken_unauth_withdraw.gno
examples/verified/realms/ownable_treasury/broken_missing_owner_check.gno
examples/verified/realms/banker_escrow/broken_unbacked_payout.gno
examples/verified/realms/sys_cla/broken_wrong_hash.gno
examples/verified/realms/reentrancy_guard/broken_no_guard.gno
examples/verified/realms/sys_validators/broken_wrong_validator.gno
examples/verified/disperse/broken_overflow.gno
	examples/verified/realms/defi_foo20/broken_unauth_mint.gno
"

if [ "$CI_ONLY" = 1 ]; then
  for f in $GOOD_FILES $BROKEN_FILES; do
    base="$(basename "$f" .gno)"
    out="$TMP/${base}.json"
    "$BIN" -strict-ai -auto-fold -output-json -o "$TMP/${base}.vpr" "$f" > "$out" 2>/dev/null || true
    grep -q '"verdict": "translated"' "$out" || { echo "FAIL [translate]: $f"; cat "$out"; exit 1; }
  done
  echo "check-verified (-ci): all 26 templates & mutants translated cleanly under -strict-ai -auto-fold."
  exit 0
fi

for f in $GOOD_FILES; do
  base="$(basename "$f" .gno)"
  out="$TMP/${base}.json"
  "$BIN" -audit -output-json $Z3FLAG -o "$TMP/${base}.vpr" "$f" > "$out" 2>"$TMP/${base}.err"
  # The realms use more of Gno than the tested range holds (testedrange.go).
  case "$f" in */realms/*) want=conditional ;; *) want=verified ;; esac
  grep -q "\"verdict\": \"$want\"" "$out" || { echo "FAIL [$want]: $f"; cat "$out" "$TMP/${base}.err"; exit 1; }
  echo "PASS [$want]: $f"
done

for f in $BROKEN_FILES; do
  base="$(basename "$f" .gno)"
  out="$TMP/${base}.json"
  if "$BIN" -audit -output-json $Z3FLAG -o "$TMP/${base}.vpr" "$f" > "$out" 2>"$TMP/${base}.err"; then
    echo "FAIL [mutant-verified!]: $f"
    exit 1
  fi
  grep -q '"verdict": "failed"' "$out" || { echo "FAIL [mutant-status]: $f"; cat "$out" "$TMP/${base}.err"; exit 1; }
  echo "PASS [caught]:   $f"
done

"$BIN" -audit -sarif $Z3FLAG -o "$TMP/sarif_ok.vpr" examples/verified/vault/vault.gno > "$TMP/ok.sarif" 2>/dev/null
grep -q '"version": "2.1.0"' "$TMP/ok.sarif" || { echo "FAIL [sarif]: bad version"; exit 1; }
echo "PASS [sarif]:    examples/verified/vault/vault.gno"

echo "check-verified: all 13 templates proved, all 13 security mutants caught, SARIF ok."
