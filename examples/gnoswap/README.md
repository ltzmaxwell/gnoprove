# Formal Verification of GnoSwap Mainnet Contracts (Zero Source Edits)

Machine-checked **Hybrid formal verification** (Viper Silicon & Carbon + Lean 4.36) of **unmodified** mainnet GnoSwap packages and realms from [`gnoswap-labs/gnoswap`](https://github.com/gnoswap-labs/gnoswap) at commit `bd08145`.

- **Viper + Z3 (Silicon & Carbon)** proves stateful realms, mutable package globals, RBAC, conservation invariants, cross-realm re-entrancy, overflow-freedom (`-check-overflow`), and high-level AMM math via out-of-band `-spec` sidecars — **zero bytes of GnoSwap's production `.gno` files were modified**.
- **Lean 4.36 (`lean/GnoLean/`, 0 `sorry`, 0 extra axioms)** closes the bit-level & 256-bit arithmetic gap:
  1. Discharges **all 36 mathematical `uint256`, `int256`, and `consts` premises** consumed by Viper+Z3 via [`lean_premises.json`](./lean_premises.json) (cryptographically bound by canonical clause SHA-256 via `-lean-manifest`).
  2. Proves the remaining **2 bit-level files** of `p/gnoswap/gnsmath/v1` (`bit_math.gno` and `tick_math.gno`), validated against the real GnoVM with **100% bit-for-bit differential parity across 124 test vectors** ([`scripts/check-lean-diff.sh`](../../scripts/check-lean-diff.sh)).

---

## Summary of Verified Modules

| Module (`gnoswap-labs/gnoswap@bd08145`) | Scope | Engine + Soundness Gates | Mutation Kill Rate (`-mutate`) | Key Properties Proved |
|---|---|---|---|---|
| `gno.land/p/gnoswap/rbac/v1` | **30 / 30** funcs (full pkg + `init`) | **VERIFIED** (Silicon + `-vacuity` + `-strict-ai`) | **97.4%** (38 / 39 killed) | Complete 2-step `Ownable2Step` state machine; role registration/update isolation; **reserved system roles (`admin`, `governance`, `pool`, …) can never be removed**; `_systemRoleNames` proved from package map literal |
| `gno.land/r/gnoswap/access/v1` | **25 / 25** funcs (full realm + `init`) | **VERIFIED** (Silicon + `-vacuity` + `-strict-ai`) | **80.6%** (25 / 31 killed; **100%** of security bypasses) | Realm invariants (`roleAddresses != nil`, `!has(roleAddresses, "")`, every stored address non-empty & valid); **`SetRoleAddress` / `RemoveRole` exclusively callable by `gno.land/r/gnoswap/rbac/v1`**; all 16 `AssertIs*` / `AssertHasAnyRole` / `AssertIsRlmCurrent` / `AssertIsValidAddress` guards sound |
| `gno.land/r/gnoswap/gov/xgns` | **8 / 8** funcs (full realm + `init`) | **VERIFIED** (Silicon + `-vacuity` + `-strict-ai`) | **83.3%** (10 / 12 killed; **8 / 8** on non-`Render` logic) | Composed with `r/gnoswap/access/v1` + `grc20/ledger`; **`Mint` / `Burn` require `ROLE_GOV_STAKER` and non-halted state**; **`SupplyInfo()` exact supply conservation** (`totalIssued == issuedByDelegate + issuedByDepositGns`) proved under full cross-realm re-entrancy modeling |
| `gno.land/r/gnoswap/referral/v1` | **20 / 21** funcs (`Render` excluded\*) | **VERIFIED** (Silicon + `-vacuity` + `-strict-ai`) | — | **Anti-self-referral** (`addr == refAddr` always rejected); address validation; removal sentinel (`selfAddress`) removes referral while preserving `lastOps` and bypassing cooldown; **`TryRegister` non-empty writes always enforce `assertValidCaller`**, proved across interface re-entrancy on `gReferralKeeper.register` |
| `gno.land/r/gnoswap/emission` | **50 / 50** funcs (full 8-file realm + combined `init_genesis`) | **VERIFIED** (Silicon + `-vacuity` + `-strict-ai`) | — | **Exact realm-wide BPS conservation** (`distributionBpsPct[1]+..+[4] == 10000`, all 4 targets in `[0, 10000]`) proved from genesis across multi-`init` startup and every mutator; **schedule overflow-freedom** (`0 <= distributionStartTimestamp <= MaxInt64 - 12_years`); non-negative `leftGNSAmount` / `lastExecutedTimestamp`; RBAC & halt guards on all privileged entrypoints; halt safety on `MintAndDistributeGns`; exact `calculateAmount` / `GetDistributableAmount` window bounds under cross-realm re-entrancy |
| `gno.land/p/gnoswap/gnsmath/v1` (`safe_math.gno`) | **11 / 11** funcs | **VERIFIED** (Carbon + `-check-overflow` + `-vacuity` + `-strict-ai` + **Lean manifest**) | — | **Machine-checked `int64`/`uint64` overflow-freedom** under `-check-overflow` for `SafeAddInt64`, `SafeSubInt64`, `SafeMulInt64`, `SafeMulDivInt64`, `SafeAbsInt64`, `SafeAddUint64`, `SafeSubUint64`, `SafeUint64ToInt64`, `SafeConvertToInt64`, `SafeConvertToInt128`, and `MaxInt128` |
| `gno.land/p/gnoswap/gnsmath/v1` (`sqrt_price_math.gno`) | **14 / 14** funcs | **VERIFIED** (Silicon + `-vacuity` + `-strict-ai` + **Lean manifest**) | **90.5%** (38 / 42 killed) | Exact `MIN_SQRT_RATIO` / `MAX_SQRT_RATIO`; zero-divisor safety across all `MulDiv` / `DivRoundingUp` calls; token1 price monotonicity + `Max160` / positivity bounds; exact Q96 `getAmount1DeltaHelper` rounding formula; nil-rejection, sign-preservation, and `int256` overflow guards on `GetAmount0Delta` / `GetAmount1Delta` |
| `gno.land/p/gnoswap/gnsmath/v1` (`swap_math.gno`) | **3 / 3** funcs | **VERIFIED** (Silicon + `-vacuity` + `-strict-ai` + **Lean manifest**) | **88.2%** (30 / 34 killed; **93.8%** of reachable) | Exact-in & exact-out swap step invariants (`SwapMathComputeSwapStep`, `handleExactIn`, `handleExactOut`): nil & fee-range rejection (`feePips < 1_000_000`), price boundedness & monotonicity toward `sqrtRatioTargetX96`, fee-complement accounting, and exact target-reached vs. partial-step fee computation |
| `gno.land/p/gnoswap/gnsmath/v1` (`liquidity_math.gno`) | **9 / 9** funcs | **VERIFIED** (Silicon + `-vacuity` + `-strict-ai` + **Lean manifest**) | **79.3%** (23 / 29 evaluated; **88.5%** non-equivalent) | `LiquidityMathAddDelta` exact signed delta + no wrap-around underflow/overflow + `uint128` upper bound; exact Uniswap-V3 Q64.96 token0/token1/liquidity formulas (`computeLiquidityForAmount0/1`, `computeAmount0/1ForLiquidity`, `GetAmountsForLiquidity`, `GetLiquidityForAmounts`), single-sided out-of-range invariants, identical-tick div-by-zero rejection, `toAscendingOrder`, and `SafeConvertToUint128` |
| `gno.land/p/gnoswap/gnsmath/v1` (`bit_math.gno` + `tick_math.gno`) + `uint256`/`int256` premises | **2 / 2** `bit_math` + **2 / 2** `tick_math` core funcs + **36** `u256`/`i256`/`consts` premises | **VERIFIED** (Lean 4.36 kernel: **54 theorems, 0 `sorry`, 0 extra axioms** + **124/124 GnoVM diff parity**) | — | **Universal MSB/LSB correctness** across all `2^256 − 1` non-zero 256-bit integers (`2^k ≤ x < 2^(k+1)` and `2^k ∣ x ∧ ¬(2^(k+1) ∣ x)`); **universal 19-step `MulOverflow`-freedom & non-zero divisor safety** in `TickMathGetSqrtRatioAtTick` for all `tick ∈ [-887272, 887272]` + exact `MIN_SQRT_RATIO`/`Q96`/`MAX_SQRT_RATIO` boundaries; **universal 14-step squaring `MulOverflow`-freedom** in `TickMathGetTickAtSqrtRatio` across all `~1.46 × 10^48` valid Q64.96 prices; exact 4×64-bit `BitVec 256` proofs discharging all 36 algebraic premises in `u256_math.spec` & `consts_math.spec` |

- **Total verified:** **170 Viper+Z3 functions + 54 Lean 4 theorems (4 bit-level `bit_math`/`tick_math` functions + 36 discharged `u256`/`i256`/`consts` premises)** across **6 unmodified mainnet GnoSwap packages/realms** — achieving **6 / 6 file coverage** on `gno.land/p/gnoswap/gnsmath/v1`, with **0 vacuous contracts**, **0 unreachable bodies**, **0 `sorry`**, **0 extra Lean axioms**, and **0 `-strict-ai` violations**.
- **Compositional proof chains:**
  - **RBAC / Realm chain (Viper + Z3):** `p/gnoswap/rbac/v1` → `-emit-spec` → `r/gnoswap/access/v1` → `r/gnoswap/gov/xgns`, `r/gnoswap/referral/v1`, and `r/gnoswap/emission`.
  - **Hybrid AMM Math chain (Lean 4 → Viper + Z3):** `lean/GnoLean/{BitVec256,BitMath,TickMath}.lean` → `-emit-lean-manifest` (`lean_premises.json`) → `p/gnoswap/gnsmath/v1` (`safe_math` + `sqrt_price_math` → `swap_math` + `liquidity_math`) → `r/gnoswap/emission`.

*\*Why `referral/v1.Render` is excluded:* `Render` calls three interface-backed getters (`HasReferral`, `GetLastOpTimestamp`, `GetReferral`) while 5 local `[]string` / `[][]string` markdown-table slices are live, causing exponential branching in Viper's nested-slice opaque-forget model. All security-relevant logic (20/21 functions) verifies in ~15 seconds.

---

## Findings Surfaced During Formal Specification & Hybrid Premise Checking

1. **GnoSwap `Ownable2Step.IsOwner(address(""))` defense-in-depth gap (`p/gnoswap/rbac/v1/ownable.gno:151-153`):**
   While specifying the documented irreversibility of `DropOwnershipBy` (`ownable.gno:99-100`), formal verification revealed that `IsOwner(caller)` checks `return o.owner == caller` without guarding `o.owner != zeroAddress`. After `DropOwnershipBy(owner)` sets `o.owner = ""`, calling `IsOwner(address(""))` returns `true`, allowing `TransferOwnershipBy(attacker, address(""))` + `AcceptOwnershipBy(attacker)` to resurrect ownership (confirmed on GnoVM).
   - **Mainnet impact (Low / Defense-in-depth — NOT exploitable on `r/gnoswap/rbac/v1`):** `r/gnoswap/rbac/v1` always passes `cur.Previous().Address()`, which is non-empty for on-chain callers; however, `p/gnoswap/rbac/v1` is a public library whose API contract promises irreversibility.
   - **Suggested 1-line fix:** `return o.owner != zeroAddress && o.owner == caller`.

2. **Two's-complement edge cases caught in hand-written SMT contracts by Lean 4 (`u256_math.spec`):**
   Discharging `u256_math.spec` against exact `BitVec 256` semantics in Lean 4 immediately rejected two overly strong unguarded `int256` contracts (`int256.Neg(MinInt256)` wraps to `MinInt256` and `int256.Div(MinInt256, -1)` wraps). Both clauses were tightened with exact `MinInt256` guards and re-verified across all downstream Viper proofs — illustrating why kernel-checked premise discharge catches specification bugs that SMT assumptions alone cannot.

---

## Mutation Testing Details (`-mutate`)

Six verified modules were tested by automatically injecting single-site source mutations (`drop_guard`, `rel_boundary`, `cond_polarity`, `drop_assign`, `arith_op`, `bool_literal`) into an isolated copy of the unmodified GnoSwap code and checking that Silicon rejects every mutant:

- **`p/gnoswap/rbac/v1` — 38 / 39 killed (97.4%):** Every ownership guard drop, address validity flip, system-role removal bypass, and state-update deletion was killed. The sole survivor (`M035`, `addresses[roleName] = role.Address()` inside `GetAllRoleAddresses`) is due to Viper's nondeterministic map-iteration encoding without a ghost `seen` set.
- **`r/gnoswap/access/v1` — 25 / 31 killed (80.6%):** **100% of real security-bypass mutants** (`SetRoleAddress`, `setRoleAddress`, `assertIsRBAC`, `AssertIsAuthorized`, `AssertIsRlmCurrent`, `AssertIsValidAddress`, `IsAuthorized`, `GetAddress`, `MustGetAddress`) were killed.
- **`r/gnoswap/gov/xgns` — 10 / 12 killed (83.3%):** **8 / 8 (100%)** of non-`Render` mutants were killed, including `SupplyInfo`'s `totalIssued - issuedByDepositGns` → `+` arithmetic flip.
- **`p/gnoswap/gnsmath/v1/sqrt_price_math.gno` — 38 / 42 killed (90.5%):** Every nil-pointer guard drop/flip, `MaxInt256` / `Max160` overflow guard, zero-price/zero-liquidity guard, and Q96 rounding branch on `getAmount1DeltaHelper` was killed (0 refused, 0 timed out).
- **`p/gnoswap/gnsmath/v1/swap_math.gno` — 30 / 34 killed (88.2%; 30 / 32 = 93.8% of reachable mutants):** Every fee-cap check, direction guard, exact-in/exact-out routing, and fee update was killed (0 refused, 0 timed out).
- **`p/gnoswap/gnsmath/v1/liquidity_math.gno` — 23 / 29 evaluated killed (79.3%; 23 / 26 = 88.5% excluding equivalent fast-path mutants; 5 timed out at 20s):** Every `LiquidityMathAddDelta` underflow/overflow/uint128/nil check (8/8), `SafeConvertToUint128`, `toAscendingOrder`, and `GetAmountsForLiquidity` formula branch was killed.

---

## Honest Scope & Limits

- **Partial correctness (Viper+Z3):** Viper proofs hold for all non-panicking executions; termination is not proved on Viper loops (no `decreases` clauses). Lean 4 proofs in `lean/GnoLean/` are total and terminating by kernel construction.
- **External realm contracts:** `r/gnoswap/gov/xgns`, `r/gnoswap/referral/v1`, and `r/gnoswap/emission` abstract external realms (`r/gnoswap/halt/v1`, `r/gnoswap/access/v1`, `r/gnoswap/gns`) via client contracts in [`speclib/gnoswap/`](./speclib/gnoswap/). Cross-realm calls to `/r/` realms still trigger sound re-entrancy havoc unless explicitly marked pure (backed by our machine-verified proofs/inspection of those realms).
- **Lean 4 model fidelity:** The Lean 4 models in `lean/GnoLean/{BitVec256,BitMath,TickMath}.lean` are faithful manual translations of GnoSwap's `[4]uint64` arithmetic and bit-mask loops (not auto-translated from Gno AST). Translation parity is continuously checked against the real GnoVM by [`scripts/check-lean-diff.sh`](../../scripts/check-lean-diff.sh) (124/124 bit-exact matches), and clause integrity between Lean theorems and `speclib/gnoswap/*.spec` is cryptographically enforced by SHA-256 in [`lean_premises.json`](./lean_premises.json).

---

## Reproduce Locally

```sh
# 1. Clone GnoSwap (unmodified) and build gnoprove
git clone --depth 1 https://github.com/gnoswap-labs/gnoswap.git /path/to/gnoswap
go build -o ./gnoprove .

# 2. Fast zero-Docker pre-flight check (-needs)
GNOROOT=/path/to/gno ./gnoprove -needs \
  -speclib examples/gnoswap/speclib \
  -lean-manifest examples/gnoswap/lean_premises.json \
  /path/to/gnoswap/contract/p/gnoswap/gnsmath/v1

# 3. Rebuild Lean 4 proofs, check 0 sorry / 0 extra axioms, and re-emit manifest
(cd lean && lake build && lake exe check-axioms)
./gnoprove -speclib examples/gnoswap/speclib -lean-dir lean \
  -emit-lean-manifest examples/gnoswap/lean_premises.json

# 4. Run GnoVM <-> Lean 4 differential parity check (124 vectors)
GNOROOT=/path/to/gno GNOSWAP=/path/to/gnoswap sh scripts/check-lean-diff.sh

# 5. Run the entire Hybrid verification suite (Lean 4 + Silicon + Carbon)
GNOROOT=/path/to/gno GNOSWAP=/path/to/gnoswap sh examples/gnoswap/verify.sh
```
