# Lean 4 Spike: Nonlinear Gno DeFi & Realm Math

This standalone spike tests where **Lean 4** complements **gnoprove** (Viper/Silicon + Z3):

- **gnoprove (Viper/Silicon + Z3)** excels at Gno's mutable heap, pointers, slices, cross-realm ownership, `-check-overflow`, and automatic Z3 counterexamples — but SMT solvers can stall on nonlinear symbolic division (`(totalGrant * elapsed) / duration`) or algebraic DeFi invariants (`(x + dx) * (y - dy) >= x * y`).
- **Lean 4** proves those pure nonlinear theorems in under a second with zero `sorry` and zero external dependencies (pure Lean 4 core, no Mathlib).

## What `GnoMath.lean` Proves

| Theorem | Formula | Meaning |
| --- | --- | --- |
| `vesting_le_total` | `(totalGrant * elapsed) / duration ≤ totalGrant` | Linear vesting never pays out more than `totalGrant` (the exact nonlinear formula Z3 stalled on). |
| `vesting_monotone` | `e1 ≤ e2 → vested(e1) ≤ vested(e2)` | Vested amount never decreases as block height advances. |
| `vesting_no_i64_overflow` | `totalGrant ≤ 10^9 ∧ duration ≤ 10^9 → totalGrant * elapsed < 2^63` | Multiplication stays strictly within signed `int64`. |
| `amm_swap_never_drains` | `(y * dx) / (x + dx) < y` | A constant-product AMM swap can never drain reserve `y`. |
| `amm_k_non_decreasing` | `x * y ≤ (x + dx) * (y - dy)` | Pool invariant `k = x * y` never decreases after a swap, even with integer floor division. |

## Run Locally

```sh
lean examples/lean-spike/GnoMath.lean
```

Exit code `0` with no output means every theorem is machine-checked by Lean's kernel with zero `sorry`.
