import GnoLean.BitVec256

/-!
# GnoLean.BitMath — Kernel-checked bit-level proof of `p/gnoswap/gnsmath/v1/bit_math.gno`

Faithfully mirrors GnoSwap's 4×64-bit little-endian limb implementation of:
  - `uint256.Uint.BitLen` (`contract/p/gnoswap/uint256/v1/uint256.gno:271-282`)
  - `BitMathMostSignificantBit` (`contract/p/gnoswap/gnsmath/v1/bit_math.gno:19-25`)
  - `BitMathLeastSignificantBit` (`contract/p/gnoswap/gnsmath/v1/bit_math.gno:37-52`)

Proves universal correctness across all 2^256 − 1 non-zero 256-bit integers with
zero `sorry` and zero extra axioms.
-/

namespace GnoLean

/-- Exact Go `math/bits.Len64`: minimum number of bits needed to represent `x` (0 for 0). -/
def bitsLen64Aux : Nat → Nat → Nat
  | 0, _ => 0
  | fuel + 1, n => if n == 0 then 0 else 1 + bitsLen64Aux fuel (n / 2)

def bitsLen64 (x : UInt64) : Nat := bitsLen64Aux 64 x.toNat

/-- Exact Go `math/bits.TrailingZeros64`: number of trailing zero bits in `x` (64 for 0). -/
def bitsTrailingZeros64Aux : Nat → Nat → Nat
  | 0, _ => 0
  | fuel + 1, n => if n % 2 == 1 then 0 else 1 + bitsTrailingZeros64Aux fuel (n / 2)

def bitsTrailingZeros64 (x : UInt64) : Nat :=
  if x == 0 then 64 else bitsTrailingZeros64Aux 64 x.toNat

/-- Mirrors `(*uint256.Uint).BitLen()` (`uint256.gno:271-282`) limb-by-limb. -/
def U256.bitLen (z : U256) : Nat :=
  if z.limb3 != 0 then 192 + bitsLen64 z.limb3
  else if z.limb2 != 0 then 128 + bitsLen64 z.limb2
  else if z.limb1 != 0 then 64 + bitsLen64 z.limb1
  else bitsLen64 z.limb0

/-- Mirrors `BitMathMostSignificantBit(x *u256.Uint) uint8` (`bit_math.gno:19-25`).
    Returns `none` iff the Gno function panics (`x.IsZero()`). -/
def bitMathMostSignificantBit (x : U256) : Option Nat :=
  if x.isZero then none
  else some (x.bitLen - 1)

/-- Mirrors `BitMathLeastSignificantBit(x *u256.Uint) uint8` (`bit_math.gno:37-52`).
    Returns `none` iff the Gno function panics (`x.IsZero()`). -/
def bitMathLeastSignificantBit (x : U256) : Option Nat :=
  if x.isZero then none
  else if x.limb0 != 0 then some (bitsTrailingZeros64 x.limb0)
  else if x.limb1 != 0 then some (64 + bitsTrailingZeros64 x.limb1)
  else if x.limb2 != 0 then some (128 + bitsTrailingZeros64 x.limb2)
  else some (192 + bitsTrailingZeros64 x.limb3)

-- ---- Helper lemmas for `bitsLen64Aux` and `bitsTrailingZeros64Aux` ----

private theorem bitsLen64Aux_bounds :
    ∀ (fuel n : Nat), n > 0 → n < 2^fuel →
      1 ≤ bitsLen64Aux fuel n ∧ bitsLen64Aux fuel n ≤ fuel ∧
      2^(bitsLen64Aux fuel n - 1) ≤ n ∧ n < 2^(bitsLen64Aux fuel n)
  | 0, n, hpos, hlt => by simp at hlt; omega
  | fuel + 1, n, hpos, hlt => by
    have hne : (n == 0) = false := by simp; omega
    simp only [bitsLen64Aux, hne, Bool.false_eq_true, ↓reduceIte]
    by_cases hd : n / 2 = 0
    · have hn1 : n = 1 := by omega
      subst hn1
      cases fuel with
      | zero => simp [bitsLen64Aux]
      | succ f => simp [bitsLen64Aux]
    · have hdpos : n / 2 > 0 := by omega
      have hdlt : n / 2 < 2^fuel := by
        have : 2^(fuel + 1) = 2^fuel * 2 := Nat.pow_succ 2 fuel
        omega
      have ih := bitsLen64Aux_bounds fuel (n / 2) hdpos hdlt
      generalize bitsLen64Aux fuel (n / 2) = k at ih ⊢
      have h1 : 1 ≤ 1 + k := by omega
      have h2 : 1 + k ≤ fuel + 1 := by omega
      have hpow_lo : 2^k = 2^(k - 1) * 2 := by
        have hk : k = (k - 1) + 1 := by omega
        calc 2^k = 2^((k - 1) + 1) := congrArg (2 ^ ·) hk
          _ = 2^(k - 1) * 2 := Nat.pow_succ 2 (k - 1)
      have hpow_hi : 2^(1 + k) = 2^k * 2 := by
        rw [Nat.add_comm, Nat.pow_succ]
      have h3 : 2^((1 + k) - 1) ≤ n := by
        have : (1 + k) - 1 = k := by omega
        rw [this, hpow_lo]
        omega
      have h4 : n < 2^(1 + k) := by
        rw [hpow_hi]
        omega
      exact ⟨h1, h2, h3, h4⟩

private theorem bitsLen64_bounds (w : UInt64) (hw : w ≠ 0) :
    1 ≤ bitsLen64 w ∧ bitsLen64 w ≤ 64 ∧
    2^(bitsLen64 w - 1) ≤ w.toNat ∧ w.toNat < 2^(bitsLen64 w) := by
  have hlt : w.toNat < 2^64 := w.toBitVec.isLt
  have hpos : w.toNat > 0 := by
    by_cases h : w.toNat = 0
    · exfalso
      apply hw
      exact UInt64.eq_of_toBitVec_eq (BitVec.eq_of_toNat_eq h)
    · omega
  exact bitsLen64Aux_bounds 64 w.toNat hpos hlt

private theorem bitsTrailingZeros64Aux_spec :
    ∀ (fuel n : Nat), n > 0 → n < 2^fuel →
      let k := bitsTrailingZeros64Aux fuel n
      k < fuel ∧ 2^k ∣ n ∧ ¬(2^(k + 1) ∣ n)
  | 0, n, hpos, hlt => by simp at hlt; omega
  | fuel + 1, n, hpos, hlt => by
    by_cases hodd : n % 2 = 1
    · have hb : (n % 2 == 1) = true := by simp [hodd]
      simp only [bitsTrailingZeros64Aux, hb, ↓reduceIte]
      refine ⟨by omega, Nat.one_dvd n, ?_⟩
      intro hdiv
      have : n % 2 = 0 := Nat.mod_eq_zero_of_dvd hdiv
      omega
    · have heven : n % 2 = 0 := by omega
      have hb : (n % 2 == 1) = false := by simp; omega
      simp only [bitsTrailingZeros64Aux, hb, Bool.false_eq_true, ↓reduceIte]
      have hdpos : n / 2 > 0 := by omega
      have hdlt : n / 2 < 2^fuel := by
        have : 2^(fuel + 1) = 2^fuel * 2 := Nat.pow_succ 2 fuel
        omega
      have ih := bitsTrailingZeros64Aux_spec fuel (n / 2) hdpos hdlt
      dsimp only at ih
      generalize bitsTrailingZeros64Aux fuel (n / 2) = k at ih ⊢
      have hn_eq : n = (n / 2) * 2 := by omega
      refine ⟨by omega, ?_, ?_⟩
      · rcases ih.2.1 with ⟨q, hq⟩
        refine ⟨q, ?_⟩
        rw [Nat.add_comm 1 k, Nat.pow_succ, hn_eq, hq]
        rw [Nat.mul_right_comm]
      · intro hdiv
        apply ih.2.2
        rcases hdiv with ⟨q, hq⟩
        refine ⟨q, ?_⟩
        have hp : 2^(1 + k + 1) = 2^(k + 1) * 2 := by
          have : 1 + k + 1 = (k + 1) + 1 := by omega
          rw [this, Nat.pow_succ]
        rw [hp, hn_eq] at hq
        have hq' : (n / 2) * 2 = (2^(k + 1) * q) * 2 := by
          rw [hq, Nat.mul_right_comm]
        exact Nat.eq_of_mul_eq_mul_right (by omega : 0 < 2) hq'

private theorem bitsTrailingZeros64_spec (w : UInt64) (hw : w ≠ 0) :
    let k := bitsTrailingZeros64 w
    k < 64 ∧ 2^k ∣ w.toNat ∧ ¬(2^(k + 1) ∣ w.toNat) := by
  have hb : (w == 0) = false := by
    rw [beq_eq_false_iff_ne]; exact hw
  have hlt : w.toNat < 2^64 := w.toBitVec.isLt
  have hpos : w.toNat > 0 := by
    by_cases h : w.toNat = 0
    · exfalso; exact hw (UInt64.eq_of_toBitVec_eq (BitVec.eq_of_toNat_eq h))
    · omega
  simpa [bitsTrailingZeros64, hb] using bitsTrailingZeros64Aux_spec 64 w.toNat hpos hlt

private theorem uint64_toNat_ofNat_eq (n : Nat) : (UInt64.ofNat n).toNat = n % 2^64 := by
  simp [UInt64.toNat, UInt64.ofNat, BitVec.toNat_ofNat]

private theorem limb_decomp (x : U256) :
    x.toNat = x.limb0.toNat + x.limb1.toNat * 2^64 + x.limb2.toNat * 2^128 + x.limb3.toNat * 2^192 := by
  have hx := x.isLt
  simp only [U256.limb0, U256.limb1, U256.limb2, U256.limb3, uint64_toNat_ofNat_eq]
  omega

private theorem limb_zero_iff (w : UInt64) : (w != 0) = false ↔ w.toNat = 0 := by
  constructor
  · intro h
    have heq : w = 0 := by simpa [bne] using h
    subst heq; rfl
  · intro h
    have heq : w = 0 := UInt64.eq_of_toBitVec_eq (BitVec.eq_of_toNat_eq h)
    subst heq; rfl

private theorem limb_ne_iff (w : UInt64) : (w != 0) = true ↔ w ≠ 0 := by
  simp [bne]

-- ============================================================================
-- Main Universal Theorems for `bit_math.gno`
-- ============================================================================

theorem bitMathMostSignificantBit_none_iff (x : U256) :
    bitMathMostSignificantBit x = none ↔ x = 0#256 := by
  unfold bitMathMostSignificantBit U256.isZero
  by_cases h : x = 0#256
  · subst h; simp
  · simp [h]

/-- **Universal MSB correctness (`bit_math.gno:19-25`):**
    For every non-zero 256-bit integer `x`, `BitMathMostSignificantBit(x)` returns
    `k ∈ [0, 255]` such that `2^k ≤ x < 2^(k + 1)`. -/
theorem bitMathMostSignificantBit_spec (x : U256) (hx : x ≠ 0#256) :
    ∃ k, bitMathMostSignificantBit x = some k ∧
         k < 256 ∧ 2^k ≤ x.toNat ∧ x.toNat < 2^(k + 1) := by
  have hnz : x.isZero = false := by
    unfold U256.isZero; rw [beq_eq_false_iff_ne]; exact hx
  refine ⟨x.bitLen - 1, by simp [bitMathMostSignificantBit, hnz], ?_⟩
  have hdec := limb_decomp x
  have h0lt : x.limb0.toNat < 2^64 := x.limb0.toBitVec.isLt
  have h1lt : x.limb1.toNat < 2^64 := x.limb1.toBitVec.isLt
  have h2lt : x.limb2.toNat < 2^64 := x.limb2.toBitVec.isLt
  have hxpos : x.toNat > 0 := by
    by_cases h : x.toNat = 0
    · exfalso; exact hx (BitVec.eq_of_toNat_eq h)
    · omega
  unfold U256.bitLen
  by_cases h3 : (x.limb3 != 0) = true
  · simp only [h3, ↓reduceIte]
    have ⟨hge, hle, hlo, hhi⟩ := bitsLen64_bounds x.limb3 ((limb_ne_iff _).mp h3)
    generalize bitsLen64 x.limb3 = k at hge hle hlo hhi ⊢
    have hk1 : 192 + k - 1 = 192 + (k - 1) := by omega
    have hk2 : 192 + k - 1 + 1 = 192 + k := by omega
    refine ⟨by omega, ?_, ?_⟩
    · rw [hk1, Nat.pow_add]
      have : 2^192 * 2^(k - 1) ≤ x.limb3.toNat * 2^192 := by
        rw [Nat.mul_comm (2^192)]
        exact Nat.mul_le_mul_right (2^192) hlo
      omega
    · rw [hk2, Nat.pow_add]
      have hstrict : (x.limb3.toNat + 1) * 2^192 ≤ 2^192 * 2^k := by
        rw [Nat.mul_comm (2^192)]
        exact Nat.mul_le_mul_right (2^192) (by omega)
      omega
  · have h3f : (x.limb3 != 0) = false := by cases hb : (x.limb3 != 0) <;> simp_all
    have h3z : x.limb3.toNat = 0 := (limb_zero_iff _).mp h3f
    simp only [h3f, Bool.false_eq_true, ↓reduceIte]
    by_cases h2 : (x.limb2 != 0) = true
    · simp only [h2, ↓reduceIte]
      have ⟨hge, hle, hlo, hhi⟩ := bitsLen64_bounds x.limb2 ((limb_ne_iff _).mp h2)
      generalize bitsLen64 x.limb2 = k at hge hle hlo hhi ⊢
      have hk1 : 128 + k - 1 = 128 + (k - 1) := by omega
      have hk2 : 128 + k - 1 + 1 = 128 + k := by omega
      refine ⟨by omega, ?_, ?_⟩
      · rw [hk1, Nat.pow_add]
        have : 2^128 * 2^(k - 1) ≤ x.limb2.toNat * 2^128 := by
          rw [Nat.mul_comm (2^128)]
          exact Nat.mul_le_mul_right (2^128) hlo
        omega
      · rw [hk2, Nat.pow_add]
        have hstrict : (x.limb2.toNat + 1) * 2^128 ≤ 2^128 * 2^k := by
          rw [Nat.mul_comm (2^128)]
          exact Nat.mul_le_mul_right (2^128) (by omega)
        omega
    · have h2f : (x.limb2 != 0) = false := by cases hb : (x.limb2 != 0) <;> simp_all
      have h2z : x.limb2.toNat = 0 := (limb_zero_iff _).mp h2f
      simp only [h2f, Bool.false_eq_true, ↓reduceIte]
      by_cases h1 : (x.limb1 != 0) = true
      · simp only [h1, ↓reduceIte]
        have ⟨hge, hle, hlo, hhi⟩ := bitsLen64_bounds x.limb1 ((limb_ne_iff _).mp h1)
        generalize bitsLen64 x.limb1 = k at hge hle hlo hhi ⊢
        have hk1 : 64 + k - 1 = 64 + (k - 1) := by omega
        have hk2 : 64 + k - 1 + 1 = 64 + k := by omega
        refine ⟨by omega, ?_, ?_⟩
        · rw [hk1, Nat.pow_add]
          have : 2^64 * 2^(k - 1) ≤ x.limb1.toNat * 2^64 := by
            rw [Nat.mul_comm (2^64)]
            exact Nat.mul_le_mul_right (2^64) hlo
          omega
        · rw [hk2, Nat.pow_add]
          have hstrict : (x.limb1.toNat + 1) * 2^64 ≤ 2^64 * 2^k := by
            rw [Nat.mul_comm (2^64)]
            exact Nat.mul_le_mul_right (2^64) (by omega)
          omega
      · have h1f : (x.limb1 != 0) = false := by cases hb : (x.limb1 != 0) <;> simp_all
        have h1z : x.limb1.toNat = 0 := (limb_zero_iff _).mp h1f
        simp only [h1f, Bool.false_eq_true, ↓reduceIte]
        have h0ne : x.limb0 ≠ 0 := by
          intro h0
          have h0z : x.limb0.toNat = 0 := by rw [h0]; rfl
          omega
        have ⟨hge, hle, hlo, hhi⟩ := bitsLen64_bounds x.limb0 h0ne
        generalize bitsLen64 x.limb0 = k at hge hle hlo hhi ⊢
        have hk2 : k - 1 + 1 = k := by omega
        refine ⟨by omega, ?_, ?_⟩
        · omega
        · rw [hk2]; omega

theorem bitMathLeastSignificantBit_none_iff (x : U256) :
    bitMathLeastSignificantBit x = none ↔ x = 0#256 := by
  unfold bitMathLeastSignificantBit U256.isZero
  by_cases h : x = 0#256
  · subst h; simp
  · have hne : (x == 0#256) = false := by rw [beq_eq_false_iff_ne]; exact h
    simp only [hne, Bool.false_eq_true, ↓reduceIte, h, iff_false]
    by_cases h0 : (x.limb0 != 0) = true
    · simp [h0]
    · simp only [h0]
      by_cases h1 : (x.limb1 != 0) = true
      · simp [h1]
      · simp only [h1]
        by_cases h2 : (x.limb2 != 0) = true <;> simp [h2]

private theorem dvd_add_mul_pow {a b k m : Nat} (hk : k ≤ m) (h : 2^k ∣ a) :
    2^k ∣ a + b * 2^m := by
  have hm : 2^m = 2^k * 2^(m - k) := by
    rw [← Nat.pow_add, Nat.add_sub_cancel' hk]
  rcases h with ⟨q, hq⟩
  refine ⟨q + b * 2^(m - k), ?_⟩
  rw [hq, hm, Nat.mul_add]
  have : 2^k * (b * 2^(m - k)) = b * (2^k * 2^(m - k)) := by
    rw [Nat.mul_left_comm]
  rw [this]

private theorem not_dvd_add_mul_pow {a b k m : Nat} (hk : k ≤ m) (h : ¬(2^k ∣ a)) :
    ¬(2^k ∣ a + b * 2^m) := by
  intro hdvd
  apply h
  have hterm : 2^k ∣ b * 2^m := by
    have hm : 2^m = 2^k * 2^(m - k) := by
      rw [← Nat.pow_add, Nat.add_sub_cancel' hk]
    refine ⟨b * 2^(m - k), ?_⟩
    rw [hm, Nat.mul_left_comm]
  exact (Nat.dvd_add_left hterm).mp hdvd

/-- **Universal LSB correctness (`bit_math.gno:37-52`):**
    For every non-zero 256-bit integer `x`, `BitMathLeastSignificantBit(x)` returns
    `k ∈ [0, 255]` such that `2^k ∣ x` and `¬(2^(k + 1) ∣ x)`. -/
theorem bitMathLeastSignificantBit_spec (x : U256) (hx : x ≠ 0#256) :
    ∃ k, bitMathLeastSignificantBit x = some k ∧
         k < 256 ∧ 2^k ∣ x.toNat ∧ ¬(2^(k + 1) ∣ x.toNat) := by
  have hnz : x.isZero = false := by
    unfold U256.isZero; rw [beq_eq_false_iff_ne]; exact hx
  have hdec := limb_decomp x
  have hxpos : x.toNat > 0 := by
    by_cases h : x.toNat = 0
    · exfalso; exact hx (BitVec.eq_of_toNat_eq h)
    · omega
  unfold bitMathLeastSignificantBit
  simp only [hnz, Bool.false_eq_true, ↓reduceIte]
  by_cases h0 : (x.limb0 != 0) = true
  · simp only [h0, ↓reduceIte]
    have ⟨hkl, hdvd, hndvd⟩ := bitsTrailingZeros64_spec x.limb0 ((limb_ne_iff _).mp h0)
    generalize bitsTrailingZeros64 x.limb0 = k at hkl hdvd hndvd ⊢
    have hrest : x.toNat = x.limb0.toNat +
        (x.limb1.toNat + x.limb2.toNat * 2^64 + x.limb3.toNat * 2^128) * 2^64 := by omega
    refine ⟨k, rfl, by omega, ?_, ?_⟩
    · rw [hrest]; exact dvd_add_mul_pow (by omega) hdvd
    · rw [hrest]; exact not_dvd_add_mul_pow (by omega) hndvd
  · have h0f : (x.limb0 != 0) = false := by cases hb : (x.limb0 != 0) <;> simp_all
    have h0z : x.limb0.toNat = 0 := (limb_zero_iff _).mp h0f
    simp only [h0f, Bool.false_eq_true, ↓reduceIte]
    by_cases h1 : (x.limb1 != 0) = true
    · simp only [h1, ↓reduceIte]
      have ⟨hkl, hdvd, hndvd⟩ := bitsTrailingZeros64_spec x.limb1 ((limb_ne_iff _).mp h1)
      generalize bitsTrailingZeros64 x.limb1 = k at hkl hdvd hndvd ⊢
      have hrest : x.toNat = (x.limb1.toNat + (x.limb2.toNat + x.limb3.toNat * 2^64) * 2^64) * 2^64 := by
        omega
      refine ⟨64 + k, rfl, by omega, ?_, ?_⟩
      · rw [hrest, Nat.pow_add, Nat.mul_comm (2^64)]
        have hinner := dvd_add_mul_pow (b := x.limb2.toNat + x.limb3.toNat * 2^64) (m := 64) (by omega) hdvd
        rcases hinner with ⟨q, hq⟩
        exact ⟨q, by rw [hq, Nat.mul_right_comm]⟩
      · intro hbad
        rw [hrest, Nat.add_assoc, Nat.pow_add, Nat.mul_comm (2^64)] at hbad
        rcases hbad with ⟨q, hq⟩
        have hcancel : x.limb1.toNat + (x.limb2.toNat + x.limb3.toNat * 2^64) * 2^64 = 2^(k + 1) * q := by
          have hq' : (x.limb1.toNat + (x.limb2.toNat + x.limb3.toNat * 2^64) * 2^64) * 2^64 =
              (2^(k + 1) * q) * 2^64 := by rw [hq, Nat.mul_right_comm]
          exact Nat.eq_of_mul_eq_mul_right (by omega : 0 < 2^64) hq'
        exact not_dvd_add_mul_pow (b := x.limb2.toNat + x.limb3.toNat * 2^64) (m := 64) (by omega) hndvd ⟨q, hcancel⟩
    · have h1f : (x.limb1 != 0) = false := by cases hb : (x.limb1 != 0) <;> simp_all
      have h1z : x.limb1.toNat = 0 := (limb_zero_iff _).mp h1f
      simp only [h1f, Bool.false_eq_true, ↓reduceIte]
      by_cases h2 : (x.limb2 != 0) = true
      · simp only [h2, ↓reduceIte]
        have ⟨hkl, hdvd, hndvd⟩ := bitsTrailingZeros64_spec x.limb2 ((limb_ne_iff _).mp h2)
        generalize bitsTrailingZeros64 x.limb2 = k at hkl hdvd hndvd ⊢
        have hrest : x.toNat = (x.limb2.toNat + x.limb3.toNat * 2^64) * 2^128 := by omega
        refine ⟨128 + k, rfl, by omega, ?_, ?_⟩
        · rw [hrest, Nat.pow_add, Nat.mul_comm (2^128)]
          have hinner := dvd_add_mul_pow (b := x.limb3.toNat) (m := 64) (by omega) hdvd
          rcases hinner with ⟨q, hq⟩
          exact ⟨q, by rw [hq, Nat.mul_right_comm]⟩
        · intro hbad
          rw [hrest, Nat.add_assoc, Nat.pow_add, Nat.mul_comm (2^128)] at hbad
          rcases hbad with ⟨q, hq⟩
          have hcancel : x.limb2.toNat + x.limb3.toNat * 2^64 = 2^(k + 1) * q := by
            have hq' : (x.limb2.toNat + x.limb3.toNat * 2^64) * 2^128 = (2^(k + 1) * q) * 2^128 := by
              rw [hq, Nat.mul_right_comm]
            exact Nat.eq_of_mul_eq_mul_right (by omega : 0 < 2^128) hq'
          exact not_dvd_add_mul_pow (b := x.limb3.toNat) (m := 64) (by omega) hndvd ⟨q, hcancel⟩
      · have h2f : (x.limb2 != 0) = false := by cases hb : (x.limb2 != 0) <;> simp_all
        have h2z : x.limb2.toNat = 0 := (limb_zero_iff _).mp h2f
        simp only [h2f, Bool.false_eq_true, ↓reduceIte]
        have h3ne : x.limb3 ≠ 0 := by
          intro h3
          have h3z : x.limb3.toNat = 0 := by rw [h3]; rfl
          omega
        have ⟨hkl, hdvd, hndvd⟩ := bitsTrailingZeros64_spec x.limb3 h3ne
        generalize bitsTrailingZeros64 x.limb3 = k at hkl hdvd hndvd ⊢
        have hrest : x.toNat = x.limb3.toNat * 2^192 := by omega
        refine ⟨192 + k, rfl, by omega, ?_, ?_⟩
        · rw [hrest, Nat.pow_add, Nat.mul_comm (2^192)]
          rcases hdvd with ⟨q, hq⟩
          exact ⟨q, by rw [hq, Nat.mul_right_comm]⟩
        · intro hbad
          rw [hrest, Nat.add_assoc, Nat.pow_add, Nat.mul_comm (2^192)] at hbad
          rcases hbad with ⟨q, hq⟩
          apply hndvd
          refine ⟨q, ?_⟩
          have hq' : x.limb3.toNat * 2^192 = (2^(k + 1) * q) * 2^192 := by
            rw [hq, Nat.mul_right_comm]
          exact Nat.eq_of_mul_eq_mul_right (by omega : 0 < 2^192) hq'

end GnoLean
