# Formal Verification of GnoSwap Mainnet Contracts (Zero Source Edits)

Machine-checked formal verification of **unmodified** mainnet GnoSwap packages and realms from [`gnoswap-labs/gnoswap`](https://github.com/gnoswap-labs/gnoswap) at commit `bd08145` using `gnoprove` (Viper / Silicon backend, `-vacuity`, `-strict-ai`, and `-mutate`).

Every specification is attached out-of-band via `-spec` (`.spec.gno` sidecars in this directory) — **zero bytes of GnoSwap's production `.gno` files were modified**.

---

## Summary of Verified Modules

| Module (`gnoswap-labs/gnoswap@bd08145`) | Scope | Silicon + `-vacuity` + `-strict-ai` | Mutation Kill Rate (`-mutate`) | Key Properties Proved |
|---|---|---|---|---|
| `gno.land/p/gnoswap/rbac/v1` | **30 / 30** funcs (full pkg + `init`) | **VERIFIED** (0 vacuous, 0 unreachable) | **97.4%** (38 / 39 killed) | Complete 2-step `Ownable2Step` state machine; role registration/update isolation; **reserved system roles (`admin`, `governance`, `pool`, …) can never be removed**; `_systemRoleNames` proved from package map literal |
| `gno.land/r/gnoswap/access/v1` | **25 / 25** funcs (full realm + `init`) | **VERIFIED** (0 vacuous, 0 unreachable) | **80.6%** (25 / 31 killed; **100%** of security bypasses killed) | Realm invariants (`roleAddresses != nil`, `!has(roleAddresses, "")`, every stored address non-empty & valid); **`SetRoleAddress` / `RemoveRole` exclusively callable by `gno.land/r/gnoswap/rbac/v1`**; all 16 `AssertIs*` / `AssertHasAnyRole` / `AssertIsRlmCurrent` / `AssertIsValidAddress` guards sound |
| `gno.land/r/gnoswap/gov/xgns` | **8 / 8** funcs (full realm + `init`) | **VERIFIED** (0 vacuous, 0 unreachable, 0 genesis assumptions) | **83.3%** (10 / 12 killed; **8 / 8** on non-`Render` logic) | Composed with `r/gnoswap/access/v1` + `grc20/ledger`; **`Mint` / `Burn` require `ROLE_GOV_STAKER` and non-halted state**; **`SupplyInfo()` exact supply conservation** (`totalIssued == issuedByDelegate + issuedByDepositGns`) proved under full cross-realm re-entrancy modeling |
| `gno.land/r/gnoswap/referral/v1` | **20 / 21** funcs (`Render` excluded*) | **VERIFIED** (0 vacuous, 0 unreachable) | — | **Anti-self-referral** (`addr == refAddr` always rejected); address validation; removal sentinel (`selfAddress`) removes referral while preserving `lastOps` and bypassing cooldown; **`TryRegister` non-empty writes always enforce `assertValidCaller`**, proved even across interface re-entrancy on `gReferralKeeper.register` |

- **Total verified:** **83 functions** across **4 unmodified mainnet GnoSwap packages/realms** (3 complete packages + 20/21 of `referral/v1`), with **0 vacuous contracts**, **0 unreachable bodies**, and **0 `-strict-ai` violations** (no body `assume`, no `// @raw`, no `-partial`).
- **Compositional chain:** `p/gnoswap/rbac/v1` → `-emit-spec` → `r/gnoswap/access/v1` → `r/gnoswap/gov/xgns` & `r/gnoswap/referral/v1`.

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

Each verified package was tested by automatically injecting single-site source mutations (`drop_guard`, `rel_boundary`, `cond_polarity`, `drop_assign`, `arith_op`, `bool_literal`) into an isolated copy of the unmodified GnoSwap code and checking that Silicon rejects every mutant:

- **`p/gnoswap/rbac/v1` — 38 / 39 killed (97.4%):** Every ownership guard drop, address validity flip, system-role removal bypass, and state-update deletion was killed. The sole survivor (`M035`, `addresses[roleName] = role.Address()` inside `GetAllRoleAddresses`) is due to Viper's nondeterministic map-iteration encoding without a ghost `seen` set.
- **`r/gnoswap/access/v1` — 25 / 31 killed (80.6%):** **100% of real security-bypass mutants** (`SetRoleAddress`, `setRoleAddress`, `assertIsRBAC`, `AssertIsAuthorized`, `AssertIsRlmCurrent`, `AssertIsValidAddress`, `IsAuthorized`, `GetAddress`, `MustGetAddress`) were killed. The 6 survivors are: 1 equivalent mutant (`RemoveRole` redundant empty-name check already implied by `!has(roleAddresses, "")`), 1 map-iteration body (`GetRoleAddresses`), and 4 mutants that turn a guard into a stricter/always-panicking path (trivially satisfying partial correctness; caught by `-vacuity`).
- **`r/gnoswap/gov/xgns` — 10 / 12 killed (83.3%):** **8 / 8 (100%)** of non-`Render` mutants were killed, including `SupplyInfo`'s `totalIssued - issuedByDepositGns` → `+` arithmetic flip, missing-launchpad guard drop, and `checkErr` guard drop. The 2 survivors are `Render` empty-path routing (`path == ""`), whose string output is intentionally unspecified beyond `len(result) >= 0`.

---

## Honest Scope & Limits

- **Partial correctness:** Proofs hold for all non-panicking executions; termination is not proved (no `decreases` clauses on loops).
- **External realm contracts:** `r/gnoswap/gov/xgns` and `r/gnoswap/referral/v1` abstract `r/gnoswap/halt/v1` and `r/gnoswap/access/v1` via client contracts in [`speclib/gnoswap/`](./speclib/gnoswap/). Cross-realm calls to `/r/` realms still trigger sound re-entrancy havoc unless explicitly marked pure (as `access.IsAuthorized` is, backed by our machine-verified proof of `r/gnoswap/access/v1`).
- **256-bit / Q96 AMM math:** `gnoprove` models bitwise operations as uninterpreted and abstracts `uint256`/`int256`; it is suited for access control, conservation, boundary/overflow/div-by-zero guards, and state-machine proofs rather than bit-exact Q96 concentrated-liquidity rounding formulas.

---

## Reproduce Locally

```sh
# 1. Clone GnoSwap (unmodified) and build gnoprove
git clone --depth 1 https://github.com/gnoswap-labs/gnoswap.git /path/to/gnoswap
go build -o ./gnoprove .

# 2. Run all 4 proofs (requires Docker + GNOROOT pointing to a gnolang/gno checkout)
GNOROOT=/path/to/gno GNOSWAP=/path/to/gnoswap sh examples/gnoswap/verify.sh

# 3. Optional: reproduce mutation kill rates
GNOROOT=/path/to/gno ./gnoprove -warm -mutate \
  -spec examples/gnoswap/p_rbac_v1.spec.gno \
  /path/to/gnoswap/contract/p/gnoswap/rbac/v1
```
