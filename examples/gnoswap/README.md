# Formal Verification of GnoSwap Mainnet Contracts (Zero Source Edits)

Machine-checked formal verification of **unmodified** mainnet GnoSwap packages and realms from [`gnoswap-labs/gnoswap`](https://github.com/gnoswap-labs/gnoswap) at commit `bd08145` using `gnoprove` (Viper Silicon & Carbon backends, `-vacuity`, `-strict-ai`, `-check-overflow`, and `-mutate`).

Every specification is attached out-of-band via `-spec` (`.spec.gno` sidecars in this directory) — **zero bytes of GnoSwap's production `.gno` files were modified**.

---

## Summary of Verified Modules

| Module (`gnoswap-labs/gnoswap@bd08145`) | Scope | Prover + `-vacuity` + `-strict-ai` | Mutation Kill Rate (`-mutate`) | Key Properties Proved |
|---|---|---|---|---|
| `gno.land/p/gnoswap/rbac/v1` | **30 / 30** funcs (full pkg + `init`) | **VERIFIED** (Silicon; 0 vacuous, 0 unreachable) | **97.4%** (38 / 39 killed) | Complete 2-step `Ownable2Step` state machine; role registration/update isolation; **reserved system roles (`admin`, `governance`, `pool`, …) can never be removed**; `_systemRoleNames` proved from package map literal |
| `gno.land/r/gnoswap/access/v1` | **25 / 25** funcs (full realm + `init`) | **VERIFIED** (Silicon; 0 vacuous, 0 unreachable) | **80.6%** (25 / 31 killed; **100%** of security bypasses) | Realm invariants (`roleAddresses != nil`, `!has(roleAddresses, "")`, every stored address non-empty & valid); **`SetRoleAddress` / `RemoveRole` exclusively callable by `gno.land/r/gnoswap/rbac/v1`**; all 16 `AssertIs*` / `AssertHasAnyRole` / `AssertIsRlmCurrent` / `AssertIsValidAddress` guards sound |
| `gno.land/r/gnoswap/gov/xgns` | **8 / 8** funcs (full realm + `init`) | **VERIFIED** (Silicon; 0 vacuous, 0 unreachable, 0 genesis assumptions) | **83.3%** (10 / 12 killed; **8 / 8** on non-`Render` logic) | Composed with `r/gnoswap/access/v1` + `grc20/ledger`; **`Mint` / `Burn` require `ROLE_GOV_STAKER` and non-halted state**; **`SupplyInfo()` exact supply conservation** (`totalIssued == issuedByDelegate + issuedByDepositGns`) proved under full cross-realm re-entrancy modeling |
| `gno.land/r/gnoswap/referral/v1` | **20 / 21** funcs (`Render` excluded\*) | **VERIFIED** (Silicon; 0 vacuous, 0 unreachable) | — | **Anti-self-referral** (`addr == refAddr` always rejected); address validation; removal sentinel (`selfAddress`) removes referral while preserving `lastOps` and bypassing cooldown; **`TryRegister` non-empty writes always enforce `assertValidCaller`**, proved across interface re-entrancy on `gReferralKeeper.register` |
| `gno.land/r/gnoswap/emission` | **50 / 50** funcs (full 8-file realm + combined `init_genesis`) | **VERIFIED** (Silicon; 0 vacuous across 96 contracts & 52 bodies) | — | **Exact realm-wide BPS conservation** (`distributionBpsPct[1]+..+[4] == 10000`, all 4 targets in `[0, 10000]`) proved from genesis across multi-`init` startup and every mutator; **schedule overflow-freedom** (`0 <= distributionStartTimestamp <= MaxInt64 - 12_years`); non-negative `leftGNSAmount` / `lastExecutedTimestamp`; RBAC & halt guards on `ChangeDistributionPct`, `SetDistributionStartTime`, `ClearDistributedTo*`, `Set*Callback/Checker`; halt safety on `MintAndDistributeGns`; exact `calculateAmount` / `GetDistributableAmount` window bounds under cross-realm re-entrancy |
| `gno.land/p/gnoswap/gnsmath/v1` (`safe_math.gno`) | **11 / 11** funcs | **VERIFIED** (Carbon + `-check-overflow`; 0 vacuous, 0 unreachable) | — | **Machine-checked `int64`/`uint64` overflow-freedom** under `-check-overflow` for `SafeAddInt64`, `SafeSubInt64`, `SafeMulInt64`, `SafeMulDivInt64`, `SafeAbsInt64`, `SafeAddUint64`, `SafeSubUint64`, `SafeUint64ToInt64`, `SafeConvertToInt64`, `SafeConvertToInt128`, and `MaxInt128` |
| `gno.land/p/gnoswap/gnsmath/v1` (`sqrt_price_math.gno`) | **14 / 14** funcs | **VERIFIED** (Silicon; 0 vacuous, 0 unreachable) | **90.5%** (38 / 42 killed) | Exact `MIN_SQRT_RATIO` / `MAX_SQRT_RATIO`; zero-divisor safety across all `MulDiv` / `DivRoundingUp` calls; token1 price monotonicity + `Max160` / positivity bounds; exact Q96 `getAmount1DeltaHelper` rounding formula; nil-rejection, sign-preservation, and `int256` overflow guards on `GetAmount0Delta` / `GetAmount1Delta` |
| `gno.land/p/gnoswap/gnsmath/v1` (`swap_math.gno`) | **3 / 3** funcs | **VERIFIED** (Silicon; 0 vacuous, 0 unreachable) | **88.2%** (30 / 34 killed; **93.8%** of reachable) | Exact-in & exact-out swap step invariants (`SwapMathComputeSwapStep`, `handleExactIn`, `handleExactOut`): nil & fee-range rejection (`feePips < 1_000_000`), price boundedness & monotonicity toward `sqrtRatioTargetX96`, fee-complement accounting, and exact target-reached vs. partial-step fee computation |
| `gno.land/p/gnoswap/gnsmath/v1` (`liquidity_math.gno`) | **9 / 9** funcs | **VERIFIED** (Silicon; 0 vacuous, 0 unreachable) | **79.3%** (23 / 29 evaluated; **88.5%** non-equivalent) | `LiquidityMathAddDelta` exact signed delta + no wrap-around underflow/overflow + `uint128` upper bound; exact Uniswap-V3 Q64.96 token0/token1/liquidity formulas (`computeLiquidityForAmount0/1`, `computeAmount0/1ForLiquidity`, `GetAmountsForLiquidity`, `GetLiquidityForAmounts`), single-sided out-of-range invariants, identical-tick div-by-zero rejection, `toAscendingOrder`, and `SafeConvertToUint128` |

- **Total verified:** **170 functions** across **6 unmodified mainnet GnoSwap packages/realms** (4 complete packages/realms, 20/21 of `referral/v1`, and all 4 translatable AMM math files of `p/gnoswap/gnsmath/v1`), with **0 vacuous contracts**, **0 unreachable bodies**, and **0 `-strict-ai` violations** (no body `assume`, no `// @raw`, no `-partial`, no `ensures true`).
- **Compositional proof chains:**
  - **RBAC / Realm chain:** `p/gnoswap/rbac/v1` → `-emit-spec` → `r/gnoswap/access/v1` → `r/gnoswap/gov/xgns`, `r/gnoswap/referral/v1`, and `r/gnoswap/emission`.
  - **AMM Math chain:** `p/gnoswap/gnsmath/v1` (`safe_math.gno` + `sqrt_price_math.gno` → `swap_math.gno` + `liquidity_math.gno`) → `r/gnoswap/emission`.

*\*Why `referral/v1.Render` is excluded:* `Render` calls three interface-backed getters (`HasReferral`, `GetLastOpTimestamp`, `GetReferral`) while 5 local `[]string` / `[][]string` markdown-table slices are live, causing exponential branching in Viper's nested-slice opaque-forget model. All security-relevant logic (20/21 functions) verifies in ~15 seconds.

---

## Defense-in-Depth Finding Discovered During Formal Specification

While specifying `Ownable2Step` in `gno.land/p/gnoswap/rbac/v1`, writing the irreversibility postcondition documented on `DropOwnershipBy` (`ownable.gno:99-100`):

> *"DropOwnershipBy removes the owner, disabling all owner-only actions. This is irreversible - when ownership is dropped, no future owner-only operations can be performed."*

revealed a **library-level specification gap** (confirmed on the real GnoVM):

- **Where:** `contract/p/gnoswap/rbac/v1/ownable.gno:151-153` (`Ownable2Step.IsOwner`)
- **Cause:** `IsOwner(caller)` checks `return o.owner == caller` without guarding `o.owner != zeroAddress`. After `DropOwnershipBy(owner)` sets `o.owner = ""`, calling `IsOwner(address(""))` returns `true`. Consequently, `TransferOwnershipBy(attacker, address(""))` followed by `AcceptOwnershipBy(attacker)` succeeds and **resurrects ownership** to `attacker`.
- **Mainnet impact (Low / Defense-in-depth — NOT exploitable on `r/gnoswap/rbac/v1`):** `r/gnoswap/rbac/v1` always supplies `cur.Previous().Address()`, which is non-empty for on-chain callers. However, `p/gnoswap/rbac/v1` is a public reusable package whose API contract promises irreversibility; any downstream consumer passing an unvalidated or zero `caller` violates that guarantee.
- **Suggested 1-line fix:**
  ```go
  func (o *Ownable2Step) IsOwner(caller address) bool {
      return o.owner != zeroAddress && o.owner == caller
  }
  ```

---

## Mutation Testing Details (`-mutate`)

Six verified modules were tested by automatically injecting single-site source mutations (`drop_guard`, `rel_boundary`, `cond_polarity`, `drop_assign`, `arith_op`, `bool_literal`) into an isolated copy of the unmodified GnoSwap code and checking that Silicon rejects every mutant:

- **`p/gnoswap/rbac/v1` — 38 / 39 killed (97.4%):** Every ownership guard drop, address validity flip, system-role removal bypass, and state-update deletion was killed. The sole survivor (`M035`, `addresses[roleName] = role.Address()` inside `GetAllRoleAddresses`) is due to Viper's nondeterministic map-iteration encoding without a ghost `seen` set.
- **`r/gnoswap/access/v1` — 25 / 31 killed (80.6%):** **100% of real security-bypass mutants** (`SetRoleAddress`, `setRoleAddress`, `assertIsRBAC`, `AssertIsAuthorized`, `AssertIsRlmCurrent`, `AssertIsValidAddress`, `IsAuthorized`, `GetAddress`, `MustGetAddress`) were killed. The 6 survivors are: 1 equivalent mutant (`RemoveRole` redundant empty-name check already implied by `!has(roleAddresses, "")`), 1 map-iteration body (`GetRoleAddresses`), and 4 mutants that turn a guard into a stricter/always-panicking path (trivially satisfying partial correctness; caught by `-vacuity`).
- **`r/gnoswap/gov/xgns` — 10 / 12 killed (83.3%):** **8 / 8 (100%)** of non-`Render` mutants were killed, including `SupplyInfo`'s `totalIssued - issuedByDepositGns` → `+` arithmetic flip, missing-launchpad guard drop, and `checkErr` guard drop. The 2 survivors are `Render` empty-path routing (`path == ""`), whose string output is intentionally unspecified beyond `len(result) >= 0`.
- **`p/gnoswap/gnsmath/v1/sqrt_price_math.gno` — 38 / 42 killed (90.5%):** Every nil-pointer guard drop/flip, `MaxInt256` overflow guard, `Max160` overflow guard, `sqrtPX96 == 0` / `liquidity == 0` guard, and Q96 rounding branch on `getAmount1DeltaHelper` was killed (0 refused, 0 timed out). The 4 survivors are internal `token0` branch selections where `Lsh` is only algebraically specified for `uint128` inputs.
- **`p/gnoswap/gnsmath/v1/swap_math.gno` — 30 / 34 killed (88.2%; 30 / 32 = 93.8% of reachable mutants):** Every fee-cap check, zero-for-one direction guard, exact-in/exact-out routing, and fee calculation update was killed (0 refused, 0 timed out). Two of the 4 survivors (`M012`, `M013`) leave `sqrtRatioNextX96 == 0 < MIN_SQRT_RATIO` (trivially always panicking; caught by `-vacuity`).
- **`p/gnoswap/gnsmath/v1/liquidity_math.gno` — 23 / 29 evaluated killed (79.3%; 23 / 26 = 88.5% excluding equivalent fast-path mutants; 5 timed out at 20s):** Every `LiquidityMathAddDelta` underflow/overflow/uint128/nil check (8/8), `SafeConvertToUint128`, `toAscendingOrder`, and `GetAmountsForLiquidity` formula branch was killed. Three of the 6 survivors (`M017`, `M018`, `M019`) are semantically equivalent zero-liquidity fast-path returns.

---

## Honest Scope & Limits

- **Partial correctness:** Proofs hold for all non-panicking executions; termination is not proved (no `decreases` clauses on loops).
- **External realm contracts:** `r/gnoswap/gov/xgns`, `r/gnoswap/referral/v1`, and `r/gnoswap/emission` abstract external realms (`r/gnoswap/halt/v1`, `r/gnoswap/access/v1`, `r/gnoswap/gns`) via client contracts in [`speclib/gnoswap/`](./speclib/gnoswap/). Cross-realm calls to `/r/` realms still trigger sound re-entrancy havoc unless explicitly marked pure (such as `access.IsAuthorized`, `access.MustGetAddress`, and read-only single-line getters in `r/gnoswap/gns`, backed by our machine-verified proofs/inspection of those realms).
- **256-bit algebraic abstraction & refused bit-level files:** In `p/gnoswap/gnsmath/v1`, `uint256.Uint` and `int256.Int` are abstracted via algebraic value contracts (`speclib/gnoswap/u256_math.spec`) rather than bit-blasting 4×64-bit limb arrays; `safe_math.gno` is proved at exact machine `int64`/`uint64` widths under `-check-overflow` (Carbon backend). The two bit-manipulation files in `p/gnoswap/gnsmath/v1` (`bit_math.gno` and `tick_math.gno`, which rely on lookup-table bitmasks and fixed-point bit-shifting) are honestly refused by `gnoprove` rather than guessed.

---

## Reproduce Locally

```sh
# 1. Clone GnoSwap (unmodified) and build gnoprove
git clone --depth 1 https://github.com/gnoswap-labs/gnoswap.git /path/to/gnoswap
go build -o ./gnoprove .

# 2. Run all 9 verification targets (requires Docker + GNOROOT pointing to a gnolang/gno checkout)
GNOROOT=/path/to/gno GNOSWAP=/path/to/gnoswap sh examples/gnoswap/verify.sh

# 3. Optional: reproduce mutation kill rates
GNOROOT=/path/to/gno ./gnoprove -warm -mutate \
  -speclib examples/gnoswap/speclib \
  -spec examples/gnoswap/p_gnsmath_sqrt_price_math.spec.gno \
  /path/to/gnoswap/contract/p/gnoswap/gnsmath/v1/sqrt_price_math.gno
```
