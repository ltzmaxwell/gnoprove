# Lean 4 Companion: Nonlinear Gno DeFi & Realm Math

This standalone suite demonstrates where **Lean 4** complements **gnoprove** (Viper/Silicon + Z3):

- **gnoprove (Viper/Silicon + Z3)** excels at Gno's mutable heap, pointers, slices, cross-realm ownership, `-check-overflow`, and automatic Z3 counterexamples — but SMT solvers often stall on nonlinear symbolic division (`(totalGrant * elapsed) / duration`) or algebraic DeFi invariants (`(x + dx) * (y - dy) >= x * y`).
- **Lean 4** proves those pure nonlinear theorems in ~0.2s CPU with zero `sorry` and zero external dependencies (pure Lean 4 core, no Mathlib).

## 14 Machine-Checked Theorems in `GnoMath.lean`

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

## Run Locally

```sh
lean examples/lean-spike/GnoMath.lean
```

Exit code `0` with no output means every theorem is verified by Lean 4's kernel with zero `sorry` and zero warnings.
