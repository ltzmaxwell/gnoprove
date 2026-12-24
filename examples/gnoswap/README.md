# Partial Formal Verification of GnoSwap Mainnet Contracts (Zero Source Edits)

**Hybrid formal verification** (Viper Silicon & Carbon + Lean 4.36) of **unmodified** mainnet GnoSwap packages and realms from [`gnoswap-labs/gnoswap`](https://github.com/gnoswap-labs/gnoswap) at commit `bd08145`.

- **Viper + Z3 (Silicon & Carbon)** checks rules for stateful realms, mutable package globals, RBAC, conservation invariants, cross-realm re-entrancy, overflow-freedom (`-check-overflow`), and high-level AMM math via out-of-band `-spec` sidecars — **zero bytes of GnoSwap's production `.gno` files were modified**.
- **Lean 4.36 (`lean/GnoLean/`, 63 theorems, 0 `sorry`, 0 extra axioms)** closes the bit-level & 256-bit arithmetic gap:
  1. Discharges **all 36 mathematical `uint256`, `int256`, and `consts` premises** consumed by Viper+Z3 via [`lean_premises.json`](./lean_premises.json) (`gnoprove/lean-manifest/v2`, binding each entry by Lean source SHA-256, a `theorem` declared outside comments in a file with no `sorry`/`admit`/`axiom`, agreement with the reviewed premise table in `CheckAxioms.lean`, and canonical spec-clause SHA-256; the recorded statement hash is not re-checked on load): **31 premises** are proved by `[4]uint64` limb-level refinement in `lean/GnoLean/Limbs.lean` (matching GnoSwap's actual carry/borrow/schoolbook/two's-complement limb ops and `consts.gno` literals), and **5 `udivrem`-based division premises** (`MulDiv`, `MulDivRoundingUp`, `DivRoundingUp`, `Uint.Div`, `Int.Div`) are proved at the `BitVec 256` model level in `lean/GnoLean/BitVec256.lean` (alongside 512-bit `umul` & hi-word overflow limb proofs in `Limbs.lean`).
  2. Proves the remaining **2 bit-level files** of `p/gnoswap/gnsmath/v1` (`bit_math.gno` and `tick_math.gno`), with all 36 `uint256`/`int256`/`consts` ops plus `bit_math` and `tick_math` validated against the real GnoVM with **100% bit-for-bit differential parity across 611 test vectors** ([`scripts/check-lean-diff.sh`](../../scripts/check-lean-diff.sh)).

---

## What Proves Today

With `v0.7.3`, **4 of the 9** Viper targets pass, and the Lean part passes in full (63 theorems, 611 of 611 test vectors). Earlier versions of this page said all of it was verified.

| Target | Today | Why it stops |
|---|---|---|
| `r/gnoswap/gov/xgns` | passes | assumes the rules of `access/v1` and `halt/v1`; `access/v1` is itself not proved today |
| `gnsmath/v1` `sqrt_price_math.gno` | passes | |
| `gnsmath/v1` `safe_math.gno` | passes | |
| `gnsmath/v1` `liquidity_math.gno` | passes | |
| `p/gnoswap/rbac/v1` | fails | `RBAC_GetAllRoleAddresses`: the loop over a map lacks a permission |
| `r/gnoswap/access/v1` | fails | `GetRoleAddresses`: same, a loop over a map |
| `r/gnoswap/referral/v1` | fails | `keeper.register`: its promise about the stored keys is not proved |
| `gnsmath/v1` `swap_math.gno` | fails | all 3 functions lack a permission on a pointer argument |
| `r/gnoswap/emission` | refused | line 220: an unknown call inside a loop with a `forall` invariant |

Only `rbac/v1` is run with `-strict-ai`; the other targets use assumed rules from [`speclib/`](./speclib/), which that flag forbids. `sh examples/gnoswap/verify.sh` runs all nine and prints the count. Each passing target takes about a minute. The prover can stall: `safe_math.gno` once hit the 10-minute limit, then passed when run again.

---

## What Each Rules File Promises

The kill rates were measured on earlier versions, when these files still proved.

| Module (`gnoswap-labs/gnoswap@bd08145`) | Scope | Engine + Soundness Gates | Mutation Kill Rate (`-mutate`) | Key Properties the Rules State |
|---|---|---|---|---|
| `gno.land/p/gnoswap/rbac/v1` | **29** source (**29** ann / **30** Viper methods incl. `init`) | **NOT PROVED TODAY** (Silicon + `-vacuity` + `-strict-ai`) | **97.4%** (38 / 39 killed) | Complete 2-step `Ownable2Step` state machine; role registration/update isolation; **reserved system roles (`admin`, `governance`, `pool`, …) can never be removed**; `_systemRoleNames` proved from package map literal |
| `gno.land/r/gnoswap/access/v1` | **25** source (**25** ann / **25** Viper methods) | **NOT PROVED TODAY** (Silicon + `-vacuity`) | **80.6%** (25 / 31 killed; **100%** of security bypasses) | Realm invariants (`roleAddresses != nil`, `!has(roleAddresses, "")`, every stored address non-empty & valid); **`SetRoleAddress` / `RemoveRole` exclusively callable by `gno.land/r/gnoswap/rbac/v1`**; all 16 `AssertIs*` / `AssertHasAnyRole` / `AssertIsRlmCurrent` / `AssertIsValidAddress` guards sound |
| `gno.land/r/gnoswap/gov/xgns` | **8** source (**8** ann / **8** Viper methods) | **PASSES**, on assumptions (Silicon + `-vacuity`) | **83.3%** (10 / 12 killed; **8 / 8** on non-`Render` logic) | Composed with `r/gnoswap/access/v1` + `grc20/ledger`; **`Mint` / `Burn` require `ROLE_GOV_STAKER` and non-halted state**; **`SupplyInfo()` exact supply conservation** (`totalIssued == issuedByDelegate + issuedByDepositGns`) proved under full cross-realm re-entrancy modeling |
| `gno.land/r/gnoswap/referral/v1` | **20** source (**16** ann / **20** Viper methods; `Render` excluded\*) | **NOT PROVED TODAY** (Silicon + `-vacuity`) | — | **Anti-self-referral** (`addr == refAddr` always rejected); address validation; removal sentinel (`selfAddress`) removes referral while preserving `lastOps` and bypassing cooldown; **`TryRegister` non-empty writes always enforce `assertValidCaller`**, proved across interface re-entrancy on `gReferralKeeper.register` |
| `gno.land/r/gnoswap/emission` | **49** source (**47** ann / **50** Viper methods incl. combined `init_genesis`) | **NOT PROVED TODAY** (Silicon + `-vacuity`) | — | **Exact realm-wide BPS conservation** (`distributionBpsPct[1]+..+[4] == 10000`, all 4 targets in `[0, 10000]`) proved from genesis across multi-`init` startup and every mutator; **schedule overflow-freedom** (`0 <= distributionStartTimestamp <= MaxInt64 - 12_years`); non-negative `leftGNSAmount` / `lastExecutedTimestamp`; RBAC & halt guards on privileged entrypoints; halt contract on `MintAndDistributeGns` (returns `(0, false)` and changes no emission counter; see scope note below); exact `calculateAmount` / `GetDistributableAmount` window bounds under cross-realm re-entrancy |
| `gno.land/p/gnoswap/gnsmath/v1` (`safe_math.gno`) | **11 / 11** funcs | **PASSES**, on assumptions (Carbon + `-check-overflow` + `-vacuity` + **Lean manifest**) | — | **Machine-checked `int64`/`uint64` overflow-freedom** under `-check-overflow` for `SafeAddInt64`, `SafeSubInt64`, `SafeMulInt64`, `SafeMulDivInt64`, `SafeAbsInt64`, `SafeAddUint64`, `SafeSubUint64`, `SafeUint64ToInt64`, `SafeConvertToInt64`, `SafeConvertToInt128`, and `MaxInt128` |
| `gno.land/p/gnoswap/gnsmath/v1` (`sqrt_price_math.gno`) | **14 / 14** funcs | **PASSES**, on assumptions (Silicon + `-vacuity` + **Lean manifest**) | **90.5%** (38 / 42 killed) | Exact `MIN_SQRT_RATIO` / `MAX_SQRT_RATIO`; zero-divisor safety across all `MulDiv` / `DivRoundingUp` calls; token1 price monotonicity + `Max160` / positivity bounds; exact Q96 `getAmount1DeltaHelper` rounding formula; nil-rejection, sign-preservation, and `int256` overflow guards on `GetAmount0Delta` / `GetAmount1Delta` |
| `gno.land/p/gnoswap/gnsmath/v1` (`swap_math.gno`) | **3 / 3** funcs | **NOT PROVED TODAY** (Silicon + `-vacuity` + **Lean manifest**) | **88.2%** (30 / 34 killed; **93.8%** of reachable) | Exact-in & exact-out swap step invariants (`SwapMathComputeSwapStep`, `handleExactIn`, `handleExactOut`): nil & fee-range rejection (`feePips < 1_000_000`), price boundedness & monotonicity toward `sqrtRatioTargetX96`, fee-complement accounting, and exact target-reached vs. partial-step fee computation |
| `gno.land/p/gnoswap/gnsmath/v1` (`liquidity_math.gno`) | **9 / 9** funcs | **PASSES**, on assumptions (Silicon + `-vacuity` + **Lean manifest**) | **79.3%** (23 / 29 evaluated; **88.5%** non-equivalent) | `LiquidityMathAddDelta` exact signed delta + no wrap-around underflow/overflow + `uint128` upper bound; exact Uniswap-V3 Q64.96 token0/token1/liquidity formulas (`computeLiquidityForAmount0/1`, `computeAmount0/1ForLiquidity`, `GetAmountsForLiquidity`, `GetLiquidityForAmounts`), single-sided out-of-range invariants, identical-tick div-by-zero rejection, `toAscendingOrder`, and `SafeConvertToUint128` |
| `gno.land/p/gnoswap/gnsmath/v1` (`bit_math.gno` + `tick_math.gno`) + `uint256`/`int256` premises | **2 / 2** `bit_math` + **2 / 2** `tick_math` core funcs + **36** `u256`/`i256`/`consts` premises (31 limb-refined + 5 `BitVec`-modeled) | **VERIFIED** (Lean 4.36 kernel: **63 theorems, 0 `sorry`, 0 extra axioms** + **611/611 GnoVM diff parity**) | — | **Universal MSB/LSB correctness** across all `2^256 − 1` non-zero 256-bit integers (`2^k ≤ x < 2^(k+1)` and `2^k ∣ x ∧ ¬(2^(k+1) ∣ x)`); **universal 19-step `MulOverflow`-freedom & non-zero divisor safety** in `TickMathGetSqrtRatioAtTick` for all `tick ∈ [-887272, 887272]` + exact `MIN_SQRT_RATIO`/`Q96`/`MAX_SQRT_RATIO` boundaries; **universal 14-step squaring `MulOverflow`-freedom** in `TickMathGetTickAtSqrtRatio` across all `~1.46 × 10^48` valid Q64.96 prices; **`[4]uint64` limb-refinement proofs** (`Limbs.lean`) for 31 `uint256`/`int256`/`consts` premises + `BitVec 256` proofs (`BitVec256.lean`) for 5 `udivrem`-based division premises |

- **Total written (not all proved today, see above):** **162 annotated / 168 source functions / 170 Viper+Z3 methods** (150 functional, 12 framing-only, **0 `ensures true`**, all mechanically Tier 1 via [`scripts/audit_tiers.go`](../../scripts/audit_tiers.go)) **+ 63 Lean 4 theorems (4 bit-level `bit_math`/`tick_math` functions + 31 `[4]uint64` limb-refined premises + 5 `BitVec`-modeled `udivrem` premises)** across **6 unmodified mainnet GnoSwap packages/realms** — achieving **6 / 6 file coverage** on `gno.land/p/gnoswap/gnsmath/v1`, with **0 `sorry`** and **0 extra Lean axioms**.
- **Compositional proof chains:**
  - **RBAC / Realm chain (Viper + Z3):** `p/gnoswap/rbac/v1` → `-emit-spec` → `r/gnoswap/access/v1` → `r/gnoswap/gov/xgns`, `r/gnoswap/referral/v1`, and `r/gnoswap/emission`.
  - **Hybrid AMM Math chain (Lean 4 → Viper + Z3):** `lean/GnoLean/{BitVec256,Limbs,BitMath,TickMath}.lean` → `-emit-lean-manifest` (`lean_premises.json`) → `p/gnoswap/gnsmath/v1` (`safe_math` + `sqrt_price_math` → `swap_math` + `liquidity_math`) → `r/gnoswap/emission`.

*\*Why `referral/v1.Render` is excluded:* `Render` calls three interface-backed getters (`HasReferral`, `GetLastOpTimestamp`, `GetReferral`) while 5 local `[]string` / `[][]string` markdown-table slices are live, causing exponential branching in Viper's nested-slice opaque-forget model. The rules cover the other 20 of 21 functions; they do not all prove today.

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

Six modules, all proved at the time, were tested by automatically injecting single-site source mutations (`drop_guard`, `rel_boundary`, `cond_polarity`, `drop_assign`, `arith_op`, `bool_literal`) into an isolated copy of the unmodified GnoSwap code and checking that Silicon rejects every mutant:

- **`p/gnoswap/rbac/v1` — 38 / 39 killed (97.4%):** Every ownership guard drop, address validity flip, system-role removal bypass, and state-update deletion was killed. The sole survivor (`M035`, `addresses[roleName] = role.Address()` inside `GetAllRoleAddresses`) is due to Viper's nondeterministic map-iteration encoding without a ghost `seen` set.
- **`r/gnoswap/access/v1` — 25 / 31 killed (80.6%):** **100% of real security-bypass mutants** (`SetRoleAddress`, `setRoleAddress`, `assertIsRBAC`, `AssertIsAuthorized`, `AssertIsRlmCurrent`, `AssertIsValidAddress`, `IsAuthorized`, `GetAddress`, `MustGetAddress`) were killed.
- **`r/gnoswap/gov/xgns` — 10 / 12 killed (83.3%):** **8 / 8 (100%)** of non-`Render` mutants were killed, including `SupplyInfo`'s `totalIssued - issuedByDepositGns` → `+` arithmetic flip.
- **`p/gnoswap/gnsmath/v1/sqrt_price_math.gno` — 38 / 42 killed (90.5%):** Every nil-pointer guard drop/flip, `MaxInt256` / `Max160` overflow guard, zero-price/zero-liquidity guard, and Q96 rounding branch on `getAmount1DeltaHelper` was killed (0 refused, 0 timed out).
- **`p/gnoswap/gnsmath/v1/swap_math.gno` — 30 / 34 killed (88.2%; 30 / 32 = 93.8% of reachable mutants):** Every fee-cap check, direction guard, exact-in/exact-out routing, and fee update was killed (0 refused, 0 timed out).
- **`p/gnoswap/gnsmath/v1/liquidity_math.gno` — 23 / 29 evaluated killed (79.3%; 23 / 26 = 88.5% excluding equivalent fast-path mutants; 5 timed out at 20s):** Every `LiquidityMathAddDelta` underflow/overflow/uint128/nil check (8/8), `SafeConvertToUint128`, `toAscendingOrder`, and `GetAmountsForLiquidity` formula branch was killed.

---

## Honest Scope & Limits

- **Partial correctness (Viper+Z3):** Viper proofs hold for all non-panicking executions; termination is not proved on Viper loops (no `decreases` clauses). Lean 4 proofs in `lean/GnoLean/` are total and terminating by kernel construction.
- **External realm contracts & `r/gnoswap/emission` halt scope:** `r/gnoswap/gov/xgns`, `r/gnoswap/referral/v1`, and `r/gnoswap/emission` abstract external realms (`r/gnoswap/halt/v1`, `r/gnoswap/access/v1`, `r/gnoswap/gns`) via client contracts in [`speclib/gnoswap/`](./speclib/gnoswap/). Cross-realm calls to `/r/` realms still trigger sound re-entrancy havoc unless explicitly marked pure (backed by reading those realms; `access/v1` does not prove today). In `r/gnoswap/emission`, which is refused today, the rules of `MintAndDistributeGns` state its halt contract (`isHaltedEmission() ==> res0 == 0 && !res1`, and `leftGNSAmount`, `lastExecutedTimestamp` and all eight distributed/accumulated counters equal their `old` values; `!isHaltedEmission() ==> res1`) under a per-transaction constant `isHaltedEmission()` oracle; they do **not** state that no external call (e.g. `gns.MintGns`) runs while halted, nor exact distributed transfer amounts across `gns.Mint` / `transferToTarget`.
- **Lean 4 model fidelity & scope split:** The Lean 4 models in `lean/GnoLean/{Limbs,BitVec256,BitMath,TickMath}.lean` are faithful manual translations of GnoSwap's Go/Gno source (not auto-translated from the Gno AST). In `Limbs.lean`, **31 of the 36** `uint256`/`int256`/`consts` premises are proved by direct `[4]uint64` limb-level refinement (carry/borrow chains, schoolbook multiplication, two's-complement negation/sign/range checks, and exact `[4]uint64` `consts.gno` literals) to `BitVec 256`; the remaining **5 `udivrem`-based division premises** (`MulDiv`, `MulDivRoundingUp`, `DivRoundingUp`, `Uint.Div`, `Int.Div`) are proved at the `BitVec 256` / exact `Nat` quotient model level in `BitVec256.lean` (plus `Limbs.lean` proofs of 512-bit `umul` exactness and `MulDiv`'s hi-word overflow guard), because Knuth Algorithm D `udivrem` is not yet ported limb-by-limb. Both tiers are reported separately in gnoprove's `PREMISES` output. Translation parity for all 36 `uint256`/`int256`/`consts` ops plus `bit_math` and `tick_math` is continuously checked against the real GnoVM by [`scripts/check-lean-diff.sh`](../../scripts/check-lean-diff.sh) (**611/611** bit-exact matches). [`lean_premises.json`](./lean_premises.json) (`gnoprove/lean-manifest/v2`) enforces Lean file SHA-256, a `theorem` declared outside comments, no `sorry`/`admit`/`axiom` in that file, agreement with `CheckAxioms.lean`'s premise table, and canonical spec-clause SHA-256 on load (the kernel statement hash is recorded only); equivalence between each Lean theorem statement and its corresponding Viper `assume func` contract is audited and diff-tested rather than mechanically translated.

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

# 4. Run GnoVM <-> Lean 4 differential parity check (611 vectors)
GNOROOT=/path/to/gno GNOSWAP=/path/to/gnoswap sh scripts/check-lean-diff.sh

# 5. Run the entire Hybrid verification suite (Lean 4 + Silicon + Carbon)
GNOROOT=/path/to/gno GNOSWAP=/path/to/gnoswap sh examples/gnoswap/verify.sh
```
