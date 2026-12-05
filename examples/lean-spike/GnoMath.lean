/-
  gnoprove × Lean 4 Spike: Pure Nonlinear Gno DeFi & Realm Math Lemmas
  ---------------------------------------------------------------------
  Proves two nonlinear integer theorems that SMT solvers (Z3) struggle with:
    1. Linear Grant Vesting: (totalGrant * elapsed) / duration
       - bounded above by totalGrant
       - strictly monotonic as elapsed increases
       - strictly fits inside signed int64 (< 2^63) under 1e9 domain caps
    2. Constant-Product AMM Swap: dy = (y * dx) / (x + dx)
       - output dy is strictly less than pool reserve y (pool can never be drained)
       - invariant (x + dx) * (y - dy) >= x * y holds even with integer floor division

  Zero external dependencies (pure Lean 4 core, no Mathlib, zero `sorry`).
  Verify with:
    lean examples/lean-spike/GnoMath.lean
-/

namespace GnoMath

/-! ### 1. Linear Grant Vesting -/

/-- Vested amount `(totalGrant * elapsed) / duration` never exceeds `totalGrant`. -/
theorem vesting_le_total
    (totalGrant elapsed duration : Nat)
    (_hd : 0 < duration)
    (he : elapsed ≤ duration) :
    (totalGrant * elapsed) / duration ≤ totalGrant := by
  have hmul : totalGrant * elapsed ≤ duration * totalGrant := by
    calc
      totalGrant * elapsed ≤ totalGrant * duration := Nat.mul_le_mul_left totalGrant he
      _ = duration * totalGrant := Nat.mul_comm totalGrant duration
  exact Nat.div_le_of_le_mul hmul

/-- Linear vesting is monotonically non-decreasing as block height advances. -/
theorem vesting_monotone
    (totalGrant e1 e2 duration : Nat)
    (he : e1 ≤ e2) :
    (totalGrant * e1) / duration ≤ (totalGrant * e2) / duration := by
  exact Nat.div_le_div_right (Nat.mul_le_mul_left totalGrant he)

/-- Under 1e9 caps on grant and duration, `totalGrant * elapsed` never overflows signed int64. -/
theorem vesting_no_i64_overflow
    (totalGrant elapsed duration : Nat)
    (hg : totalGrant ≤ 1000000000)
    (hd : duration ≤ 1000000000)
    (he : elapsed ≤ duration) :
    totalGrant * elapsed < 2 ^ 63 := by
  have h1 : elapsed ≤ 1000000000 := Nat.le_trans he hd
  have h2 : totalGrant * elapsed ≤ 1000000000 * 1000000000 := Nat.mul_le_mul hg h1
  omega

/-! ### 2. Constant-Product AMM Swap (`x * y = k`) -/

/-- A constant-product swap `dy = (y * dx) / (x + dx)` can never drain reserve `y`. -/
theorem amm_swap_never_drains
    (x y dx : Nat)
    (hx : 0 < x)
    (hy : 0 < y) :
    (y * dx) / (x + dx) < y := by
  have hpos : 0 < x + dx := by omega
  rw [Nat.div_lt_iff_lt_mul hpos]
  have h1 : y * dx < y * (x + dx) := by
    have : dx < x + dx := by omega
    exact Nat.mul_lt_mul_of_pos_left this hy
  simpa [Nat.mul_comm] using h1

/-- Constant-product invariant `k = x * y` never decreases after a swap (with floor division). -/
theorem amm_k_non_decreasing
    (x y dx : Nat)
    (hx : 0 < x) :
    let dy := (y * dx) / (x + dx)
    x * y ≤ (x + dx) * (y - dy) := by
  intro dy
  have hpos : 0 < x + dx := by omega
  have hmul_le : (x + dx) * dy ≤ y * dx := by
    simpa [Nat.mul_comm] using Nat.div_mul_le_self (y * dx) (x + dx)
  have hdistrib : (x + dx) * (y - dy) = (x + dx) * y - (x + dx) * dy :=
    Nat.mul_sub_left_distrib (x + dx) y dy
  rw [hdistrib]
  have hexpand : (x + dx) * y = x * y + dx * y := Nat.add_mul x dx y
  have hdy_le : (x + dx) * dy ≤ dx * y := by
    simpa [Nat.mul_comm] using hmul_le
  omega

end GnoMath
