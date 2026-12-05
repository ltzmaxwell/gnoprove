/-
  gnoprove × Lean 4: Pure Nonlinear Gno DeFi & Realm Math Theorems
  ----------------------------------------------------------------
  Machine-checked proofs of nonlinear integer properties common in Gno realms
  and DeFi protocols (where SMT solvers like Z3 often stall):

    1. Linear Grant Vesting        (vesting_le_total, vesting_monotone, vesting_no_i64_overflow)
    2. Constant-Product AMM Swaps  (amm_swap_never_drains, amm_k_non_decreasing,
                                    amm_fee_swap_never_drains, amm_fee_k_non_decreasing,
                                    amm_fee_reduces_output)
    3. Vault / LP Share Accounting (lp_burn_le_reserve, lp_round_trip_no_free_money)
    4. Basis-Points Fee Splits     (bps_fee_le_amount, bps_fee_split_conserves)
    5. Overflow-Safe Binary Search (safe_midpoint_bounds, safe_midpoint_eq_avg)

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
    (_hx : 0 < x) :
    let dy := (y * dx) / (x + dx)
    x * y ≤ (x + dx) * (y - dy) := by
  intro dy
  have hmul_le : (x + dx) * dy ≤ y * dx := by
    simpa [Nat.mul_comm] using Nat.div_mul_le_self (y * dx) (x + dx)
  have hdistrib : (x + dx) * (y - dy) = (x + dx) * y - (x + dx) * dy :=
    Nat.mul_sub_left_distrib (x + dx) y dy
  rw [hdistrib]
  have hexpand : (x + dx) * y = x * y + dx * y := Nat.add_mul x dx y
  have hdy_le : (x + dx) * dy ≤ dx * y := by
    simpa [Nat.mul_comm] using hmul_le
  omega

/-- Fee-adjusted AMM swap (`feeBps <= 10000`) can never drain reserve `y`. -/
theorem amm_fee_swap_never_drains
    (x y dx feeBps : Nat)
    (hx : 0 < x)
    (hy : 0 < y) :
    let dxEff := (dx * (10000 - feeBps)) / 10000
    (y * dxEff) / (x + dxEff) < y := by
  intro dxEff
  exact amm_swap_never_drains x y dxEff hx hy

/-- Fee-adjusted AMM swap preserves `x * y ≤ (x + dx) * (y - dy)` (pool only grows). -/
theorem amm_fee_k_non_decreasing
    (x y dx feeBps : Nat)
    (hx : 0 < x) :
    let dxEff := (dx * (10000 - feeBps)) / 10000
    let dy := (y * dxEff) / (x + dxEff)
    x * y ≤ (x + dx) * (y - dy) := by
  intro dxEff dy
  have hdxEff_le : dxEff ≤ dx := by
    have hsub : 10000 - feeBps ≤ 10000 := Nat.sub_le 10000 feeBps
    have hmul : dx * (10000 - feeBps) ≤ 10000 * dx := by
      calc
        dx * (10000 - feeBps) ≤ dx * 10000 := Nat.mul_le_mul_left dx hsub
        _ = 10000 * dx := Nat.mul_comm dx 10000
    exact Nat.div_le_of_le_mul hmul
  have hk_eff : x * y ≤ (x + dxEff) * (y - dy) := amm_k_non_decreasing x y dxEff hx
  have hgrow : (x + dxEff) * (y - dy) ≤ (x + dx) * (y - dy) :=
    Nat.mul_le_mul_right (y - dy) (Nat.add_le_add_left hdxEff_le x)
  exact Nat.le_trans hk_eff hgrow

/-- Charging a fee never yields more output than a zero-fee swap. -/
theorem amm_fee_reduces_output
    (x y dx feeBps : Nat)
    (hx : 0 < x) :
    let dxEff := (dx * (10000 - feeBps)) / 10000
    (y * dxEff) / (x + dxEff) ≤ (y * dx) / (x + dx) := by
  intro dxEff
  have hdxEff_le : dxEff ≤ dx := by
    have hmul : dx * (10000 - feeBps) ≤ 10000 * dx := by
      calc
        dx * (10000 - feeBps) ≤ dx * 10000 := Nat.mul_le_mul_left dx (Nat.sub_le 10000 feeBps)
        _ = 10000 * dx := Nat.mul_comm dx 10000
    exact Nat.div_le_of_le_mul hmul
  have hpos : 0 < x + dx := by omega
  have hposEff : 0 < x + dxEff := by omega
  -- Suffices to show: (y * dxEff) * (x + dx) <= (y * dx) * (x + dxEff)
  -- because a/b <= c/d holds whenever a*d <= c*b (via div_le_of_le_mul on floor).
  have hcross : (y * dxEff) * (x + dx) ≤ (y * dx) * (x + dxEff) := by
    have h1 : (y * dxEff) * (x + dx) = y * (dxEff * x + dxEff * dx) := by
      rw [Nat.mul_assoc, Nat.mul_add]
    have h2 : (y * dx) * (x + dxEff) = y * (dx * x + dx * dxEff) := by
      rw [Nat.mul_assoc, Nat.mul_add]
    rw [h1, h2]
    apply Nat.mul_le_mul_left y
    have hcomm : dxEff * dx = dx * dxEff := Nat.mul_comm dxEff dx
    have hterm : dxEff * x ≤ dx * x := Nat.mul_le_mul_right x hdxEff_le
    omega
  -- Now lift hcross to floor division: ((y * dxEff) / (x + dxEff)) * (x + dx) <= y * dx
  have hstep : ((y * dxEff) / (x + dxEff)) * (x + dxEff) ≤ y * dxEff :=
    Nat.div_mul_le_self (y * dxEff) (x + dxEff)
  have hmul_both : ((y * dxEff) / (x + dxEff)) * (x + dxEff) * (x + dx) ≤ (y * dx) * (x + dxEff) :=
    Nat.le_trans (Nat.mul_le_mul_right (x + dx) hstep) hcross
  have hreassoc : ((y * dxEff) / (x + dxEff)) * (x + dx) * (x + dxEff) ≤ (y * dx) * (x + dxEff) := by
    have : ((y * dxEff) / (x + dxEff)) * (x + dx) * (x + dxEff)
         = ((y * dxEff) / (x + dxEff)) * (x + dxEff) * (x + dx) := by
      rw [Nat.mul_assoc, Nat.mul_assoc, Nat.mul_comm (x + dx) (x + dxEff)]
    rw [this]
    exact hmul_both
  have hcancel : ((y * dxEff) / (x + dxEff)) * (x + dx) ≤ y * dx :=
    Nat.le_of_mul_le_mul_right hreassoc hposEff
  have hfinal : ((y * dxEff) / (x + dxEff)) * (x + dx) ≤ y * dx := hcancel
  exact (Nat.le_div_iff_mul_le hpos).2 hfinal

/-! ### 3. Vault / LP Share Accounting -/

/-- Redeeming `shares ≤ totalShares` never withdraws more than the vault `reserve`. -/
theorem lp_burn_le_reserve
    (reserve shares totalShares : Nat)
    (_ht : 0 < totalShares)
    (hs : shares ≤ totalShares) :
    (reserve * shares) / totalShares ≤ reserve := by
  exact vesting_le_total reserve shares totalShares _ht hs

/-- No free money: depositing `d` to mint `s = (d * totalShares) / reserve` shares
    and immediately burning `s` shares returns at most `d`. -/
theorem lp_round_trip_no_free_money
    (reserve totalShares d : Nat)
    (_hr : 0 < reserve) :
    let s := (d * totalShares) / reserve
    ((reserve + d) * s) / (totalShares + s) ≤ d := by
  intro s
  have hsr : s * reserve ≤ d * totalShares := Nat.div_mul_le_self (d * totalShares) reserve
  have hnum : (reserve + d) * s ≤ (totalShares + s) * d := by
    have h1 : (reserve + d) * s = reserve * s + d * s := Nat.add_mul reserve d s
    have h2 : (totalShares + s) * d = totalShares * d + s * d := Nat.add_mul totalShares s d
    have h3 : reserve * s = s * reserve := Nat.mul_comm reserve s
    have h4 : totalShares * d = d * totalShares := Nat.mul_comm totalShares d
    have h5 : d * s = s * d := Nat.mul_comm d s
    omega
  exact Nat.div_le_of_le_mul hnum

/-! ### 4. Basis-Points Fee Split Conservation -/

/-- A basis-points fee (`feeBps ≤ 10000`) never exceeds the principal `amount`. -/
theorem bps_fee_le_amount
    (amount feeBps : Nat)
    (hb : feeBps ≤ 10000) :
    (amount * feeBps) / 10000 ≤ amount := by
  exact vesting_le_total amount feeBps 10000 (by omega) hb

/-- Fee + net payout always equals the exact input `amount` (zero dust lost or created). -/
theorem bps_fee_split_conserves
    (amount feeBps : Nat)
    (hb : feeBps ≤ 10000) :
    let fee := (amount * feeBps) / 10000
    fee + (amount - fee) = amount := by
  intro fee
  have hle : fee ≤ amount := bps_fee_le_amount amount feeBps hb
  omega

/-! ### 5. Overflow-Safe Binary Search Midpoint (fixes `p/nt/checkpoint/v0` bug) -/

/-- `lo + (hi - lo) / 2` always stays within `[lo, hi]`. -/
theorem safe_midpoint_bounds
    (lo hi : Nat)
    (h : lo ≤ hi) :
    lo ≤ lo + (hi - lo) / 2 ∧ lo + (hi - lo) / 2 ≤ hi := by
  omega

/-- `lo + (hi - lo) / 2` equals the exact mathematical average `(lo + hi) / 2` without adding `lo + hi`. -/
theorem safe_midpoint_eq_avg
    (lo hi : Nat)
    (h : lo ≤ hi) :
    lo + (hi - lo) / 2 = (lo + hi) / 2 := by
  omega

end GnoMath
