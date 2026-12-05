# Lean 4 Companion: Nonlinear Gno DeFi Math & PR #6495 Interrealm Spec

This standalone Lean 4 suite (zero Mathlib, zero `sorry`, zero warnings) covers two areas where **Lean 4** complements **gnoprove** (Viper/Silicon + Z3):

1. **`GnoMath.lean`** — 14 pure nonlinear DeFi & realm math theorems (where SMT solvers like Z3 often stall on symbolic division or algebraic invariants).
2. **`Interrealm6495.lean`** — 1-to-1 formalization of `gnovm/pkg/gnolang/callstart.go` from [gnolang/gno#6495](https://github.com/gnolang/gno/pull/6495) (`cross to write — four interrealm rules`, commit `ltzmaxwell/gno@970abea1f`), proving 10 VM-level write-isolation theorems (including formally closing both live-VM repros).

## 1. `GnoMath.lean` (14 Nonlinear DeFi & Realm Math Theorems)

| Family | Theorem | Property Proved |
| --- | --- | --- |
| **Linear Grant Vesting** | `vesting_le_total` | `(totalGrant * elapsed) / duration ≤ totalGrant` |
| | `vesting_monotone` | `e1 ≤ e2 → vested(e1) ≤ vested(e2)` |
| | `vesting_no_i64_overflow` | `totalGrant ≤ 10^9 ∧ duration ≤ 10^9 → totalGrant * elapsed < 2^63` |
| **Constant-Product AMM** | `amm_swap_never_drains` | `(y * dx) / (x + dx) < y` (reserve can never be drained) |
| | `amm_k_non_decreasing` | `x * y ≤ (x + dx) * (y - dy)` (invariant `k` never drops under floor division) |
| | `amm_fee_swap_never_drains` | Fee-adjusted swap (`feeBps`) can never drain reserve `y` |
| | `amm_fee_k_non_decreasing` | Fee-adjusted swap preserves `x * y ≤ (x + dx) * (y - dy)` |
| | `amm_fee_reduces_output` | Charging a fee never yields more output than a zero-fee swap |
| **Vault / LP Shares** | `lp_burn_le_reserve` | Burning `shares ≤ totalShares` never withdraws more than `reserve` |
| | `lp_round_trip_no_free_money` | Deposit `d` → mint `s` → burn `s` returns `≤ d` (no rounding arbitrage) |
| **Basis-Points Fees** | `bps_fee_le_amount` | `(amount * feeBps) / 10000 ≤ amount` when `feeBps ≤ 10000` |
| | `bps_fee_split_conserves` | `fee + (amount - fee) = amount` (zero dust lost or created) |
| **Overflow-Safe Midpoint** | `safe_midpoint_bounds` | `lo ≤ lo + (hi - lo) / 2 ≤ hi` (fixes `p/nt/checkpoint/v0` `lo + hi` overflow) |
| | `safe_midpoint_eq_avg` | `lo + (hi - lo) / 2 = (lo + hi) / 2` mathematically |

## 2. `Interrealm6495.lean` (10 PR #6495 Interrealm Security Theorems)

| Rule | Theorem | Property Proved |
| --- | --- | --- |
| **R1** | `r1_cross_non_crossing_rejected` | Cross-calling a non-crossing function always returns `startNotCrossing` |
| **R4** | `r4_external_cur_rejected` | Calling another realm's crossing function without `cross` always returns `startExternalCur` |
| **R1** | `r1_non_crossing_foreign_realm_readonly` | Non-crossing entry into `/r/` realm `V` from `A ≠ V` always starts `startReadOnly V` |
| **R1** | `r1_non_crossing_foreign_realm_cannot_write` | Non-crossing entry into `V` from `A ≠ V` can never write `V` |
| **R1** | `r1_view_only_preserved_for_realms` | Once `viewOnly = true`, no non-crossing `/r/` call can regain write authority |
| **R1 (Repro #1)** | `r1_handout_p_method_never_writes_victim` | Calling a `/p/` method on a handed-out `V`-owned object from `A ≠ V` never grants write authority for `V` |
| **R2 (Repro #2)** | `r2_escaped_value_call_cannot_write` | Non-crossing value call whose loan ended (`lendLive = false`) can never write any realm |
| **R2** | `r2_untrusted_iface_runs_view_only` | Untrusted foreign interface dispatch (`viaIface`, `foreign`, `!pOwned`) always runs `startView` |
| **R2** | `r2_zero_stamp_method_value_runs_view_only` | Zero-stamped method value (`viaValue`, `bindIsZero`, non-uverse) always runs `startView` |
| **R2** | `r2_foreign_p_closure_runs_view_only` | `/p/` closure created under another realm (unnamed, loan not live) always runs `startView` |

## Run Locally

```sh
lean examples/lean-spike/GnoMath.lean
lean examples/lean-spike/Interrealm6495.lean
```

Exit code `0` with no output means every theorem is machine-checked by Lean 4's kernel with zero `sorry` and zero warnings.
