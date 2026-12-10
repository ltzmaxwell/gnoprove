import GnoLean.BitVec256
import GnoLean.BitMath

/-!
# GnoLean.TickMath — Kernel-checked bit-level proof of `p/gnoswap/gnsmath/v1/tick_math.gno`

Faithfully mirrors GnoSwap's exact 20-constant bit-mask Q128.128 -> Q128.96
`TickMathGetSqrtRatioAtTick` and 14-iteration fixed-point `log_2`
`TickMathGetTickAtSqrtRatio` (`contract/p/gnoswap/gnsmath/v1/tick_math.gno`),
using the exact 4-limb `[4]uint64` constants from `tick_math.gno:24-64`.

Proves with zero `sorry` and zero extra axioms:
  1. `tickMathGetSqrtRatioAtTick_noOverflow`: for EVERY valid tick in
     `[-887272, 887272]`, all 19 `MulOverflow` steps never overflow, the
     positive-tick divisor `ratio` is strictly positive (never div-by-zero),
     and the result is non-zero.
  2. Exact boundary values (`-887272 -> MIN_SQRT_RATIO`, `0 -> Q96`,
     `887272 -> MAX_SQRT_RATIO`) and out-of-range rejection.
  3. `tickMathLog2Loop_noOverflow`: for EVERY `sqrtPriceX96 ∈ [MIN_SQRT_RATIO, MAX_SQRT_RATIO)`
     (all ~1.46 × 10^48 valid Q64.96 prices), the MSB normalization places `r < 2^128`
     and all 14 `MulOverflow(r, r)` iterations maintain `r < 2^128`, hence never overflow.
  4. Exact round-trip `TickMathGetTickAtSqrtRatio(TickMathGetSqrtRatioAtTick(t)) = t`
     at boundary and representative ticks.
-/

namespace GnoLean

def MIN_TICK : Int := -887272
def MAX_TICK : Int := 887272

/-- Mirrors `initialRatio(odd bool)` (`tick_math.gno:24-29`). -/
def initialRatio (odd : Bool) : U256 :=
  if odd then U256.ofLimbs 12262481743371124737 18445821805675392311 0 0
  else U256.ofLimbs 0 0 1 0

/-- Mirrors `ratioConstants()` (`tick_math.gno:32-54`), bits 1..19. -/
def ratioConstants : List U256 := [
  U256.ofLimbs 6459403834229662010 18444899583751176498 0 0,   -- bit 1
  U256.ofLimbs 17226890335427755468 18443055278223354162 0 0,  -- bit 2
  U256.ofLimbs 2032852871939366096 18439367220385604838 0 0,   -- bit 3
  U256.ofLimbs 14545316742740207172 18431993317065449817 0 0,  -- bit 4
  U256.ofLimbs 5129152022828963008 18417254355718160513 0 0,   -- bit 5
  U256.ofLimbs 4894419605888772193 18387811781193591352 0 0,   -- bit 6
  U256.ofLimbs 1280255884321894483 18329067761203520168 0 0,   -- bit 7
  U256.ofLimbs 15924666964335305636 18212142134806087854 0 0,  -- bit 8
  U256.ofLimbs 8010504389359918676 17980523815641551639 0 0,   -- bit 9
  U256.ofLimbs 10668036004952895731 17526086738831147013 0 0,  -- bit 10
  U256.ofLimbs 4878133418470705625 16651378430235024244 0 0,   -- bit 11
  U256.ofLimbs 9537173718739605541 15030750278693429944 0 0,   -- bit 12
  U256.ofLimbs 9972618978014552549 12247334978882834399 0 0,   -- bit 13
  U256.ofLimbs 10428997489610666743 8131365268884726200 0 0,   -- bit 14
  U256.ofLimbs 9305304367709015974 3584323654723342297 0 0,    -- bit 15
  U256.ofLimbs 14301143598189091785 696457651847595233 0 0,    -- bit 16
  U256.ofLimbs 7393154844743099908 26294789957452057 0 0,      -- bit 17
  U256.ofLimbs 2209338891292245656 37481735321082 0 0,         -- bit 18
  U256.ofLimbs 10518117631919034274 76158723 0 0               -- bit 19
]

def log2Multiplier : I256 := U256.ofLimbs 11745905768312294533 13863 0 0
def tickLowOffset : I256 := U256.ofLimbs 6552757943157144234 184476617836266586 0 0
def tickHiOffset : I256 := U256.ofLimbs 4998474450511881007 15793544031827761793 0 0
def oneLsh32 : U256 := U256.ofLimbs 4294967296 0 0 0

/-- Mirrors `abs(x int32)` (`tick_math.gno:232-238`) on valid ticks. -/
def tickAbs (tick : Int) : Nat := tick.natAbs

/-- One step of the bit-mask loop in `TickMathGetSqrtRatioAtTick` (`tick_math.gno:95-105`). -/
def ratioLoopAux (absTick : Nat) : Nat → List U256 → U256 → Option U256
  | _, [], ratio => some ratio
  | bit, mask :: rest, ratio =>
    if (absTick &&& (1 <<< bit)) != 0 then
      let (tmp, ovf) := U256.mulOverflow ratio mask
      if ovf then none
      else ratioLoopAux absTick (bit + 1) rest (U256.rsh tmp 128)
    else
      ratioLoopAux absTick (bit + 1) rest ratio

/-- Mirrors `TickMathGetSqrtRatioAtTick(tick int32) *u256.Uint` (`tick_math.gno:84-123`).
    Returns `none` iff the Gno function panics (out-of-range tick or overflow). -/
def tickMathGetSqrtRatioAtTick (tick : Int) : Option U256 :=
  if tick > MAX_TICK || tick < MIN_TICK then none
  else
    let absTick := tickAbs tick
    let r0 := initialRatio ((absTick &&& 1) != 0)
    match ratioLoopAux absTick 1 ratioConstants r0 with
    | none => none
    | some ratio =>
      let ratio' :=
        if tick > 0 then U256.div CONST_MAX_UINT256 ratio
        else ratio
      let upper := U256.rsh ratio' 32
      let rem := U256.mod ratio' oneLsh32
      let res := if !rem.isZero then U256.add upper U256.one else upper
      some res

/-- 14-iteration fixed-point `log_2` loop (`tick_math.gno:187-201`). -/
def log2LoopAux : Nat → U256 → I256 → Option (U256 × I256)
  | 0, r, log2 => some (r, log2)
  | rem + 1, r, log2 =>
    let i := 14 - (rem + 1)
    let (tempR, ovf) := U256.mulOverflow r r
    if ovf then none
    else
      let r1 := U256.rsh tempR 127
      let tempF := U256.rsh r1 128
      let fShift := tempF.toNat % 2^64
      let log2' := I256.or log2 (I256.lsh tempF (63 - i))
      let r2 := U256.rsh r1 fShift
      log2LoopAux rem r2 log2'

/-- Mirrors `TickMathGetTickAtSqrtRatio(sqrtPriceX96 *u256.Uint) int32` (`tick_math.gno:147-228`).
    Returns `none` iff the Gno function panics (out of `[MIN_SQRT_RATIO, MAX_SQRT_RATIO)` or overflow). -/
def tickMathGetTickAtSqrtRatio (sqrtPriceX96 : U256) : Option Int :=
  if sqrtPriceX96.lt CONST_MIN_SQRT_RATIO || sqrtPriceX96.gte CONST_MAX_SQRT_RATIO then none
  else
    let ratio := U256.lsh sqrtPriceX96 32
    let msb := ratio.bitLen - 1
    let r0 :=
      if msb ≥ 128 then U256.rsh ratio (msb - 127)
      else U256.lsh ratio (127 - msb)
    let log2_0 := I256.lsh (BitVec.ofInt 256 ((msb : Int) - 128)) 64
    match log2LoopAux 14 r0 log2_0 with
    | none => none
    | some (_, log2) =>
      let (logSqrt10001, ovf) := I256.mulOverflow log2 log2Multiplier
      if ovf then none
      else
        let tickLow := I256.rsh (I256.sub logSqrt10001 tickLowOffset) 128
        let tickLowI32 := (Int32.ofInt tickLow.toInt).toInt
        let tickHi := I256.rsh (I256.add logSqrt10001 tickHiOffset) 128
        let tickHiI32 := (Int32.ofInt tickHi.toInt).toInt
        if tickLowI32 == tickHiI32 then some tickLowI32
        else
          match tickMathGetSqrtRatioAtTick tickHiI32 with
          | none => none
          | some hiRatio =>
            if hiRatio.lte sqrtPriceX96 then some tickHiI32
            else some tickLowI32

-- ============================================================================
-- Universal Proof 1: Zero overflow & strict positivity of `TickMathGetSqrtRatioAtTick`
-- ============================================================================

/-- Worst-case ratio when every single bit `0..19` is set (concrete lower bound). -/
def allBitsRatioStep : List U256 → Nat → Nat
  | [], r => r
  | m :: ms, r => allBitsRatioStep ms ((r * m.toNat) / 2^128)

def allBitsMinRatio : Nat :=
  allBitsRatioStep ratioConstants (initialRatio true).toNat

private theorem allBitsMinRatio_pos : allBitsMinRatio > 0 := by decide

private theorem ratioConstants_lt_2p128 :
    ∀ m ∈ ratioConstants, m.toNat < 2^128 := by
  intro m hm
  simp only [ratioConstants, List.mem_cons, List.not_mem_nil, or_false] at hm
  rcases hm with rfl | rfl | rfl | rfl | rfl | rfl | rfl | rfl | rfl | rfl |
                 rfl | rfl | rfl | rfl | rfl | rfl | rfl | rfl | rfl <;> decide

private theorem initialRatio_bounds (odd : Bool) :
    (initialRatio true).toNat ≤ (initialRatio odd).toNat ∧
    (initialRatio odd).toNat ≤ 2^128 := by
  cases odd <;> decide

private theorem allBitsRatioStep_mono :
    ∀ (ms : List U256) (a b : Nat), a ≤ b →
      allBitsRatioStep ms a ≤ allBitsRatioStep ms b
  | [], _, _, h => h
  | m :: ms, a, b, h => by
    simp only [allBitsRatioStep]
    apply allBitsRatioStep_mono ms
    exact Nat.div_le_div_right (Nat.mul_le_mul_right m.toNat h)

private theorem ratioLoopAux_safe :
    ∀ (ms : List U256) (absTick bit : Nat) (ratio : U256) (lo : Nat),
      (∀ m ∈ ms, m.toNat < 2^128) →
      lo ≤ ratio.toNat →
      ratio.toNat ≤ 2^128 →
      ∃ res, ratioLoopAux absTick bit ms ratio = some res ∧
             allBitsRatioStep ms lo ≤ res.toNat ∧ res.toNat ≤ 2^128
  | [], _, _, ratio, lo, _, hlo, hhi =>
    ⟨ratio, rfl, hlo, hhi⟩
  | m :: ms, absTick, bit, ratio, lo, hms, hlo, hhi => by
    have hm : m.toNat < 2^128 := hms m (by simp)
    have hms' : ∀ x ∈ ms, x.toNat < 2^128 := fun x hx => hms x (by simp [hx])
    unfold ratioLoopAux
    by_cases hbit : ((absTick &&& (1 <<< bit)) != 0) = true
    · simp only [hbit, ↓reduceIte]
      have hprod : ratio.toNat * m.toNat < 2^256 := by
        have h1 : ratio.toNat * m.toNat ≤ 2^128 * m.toNat := Nat.mul_le_mul_right m.toNat hhi
        have h2 : 2^128 * m.toNat < 2^128 * 2^128 := Nat.mul_lt_mul_of_pos_left hm (by decide)
        have h3 : 2^128 * 2^128 = 2^256 := by decide
        omega
      have hovf : decide (ratio.toNat * m.toNat ≥ 2^256) = false := by
        simp; omega
      simp only [U256.mulOverflow, hovf, Bool.false_eq_true, ↓reduceIte]
      have hmul : (ratio * m).toNat = ratio.toNat * m.toNat := by
        rw [BitVec.toNat_mul, Nat.mod_eq_of_lt hprod]
      have hrsh : (U256.rsh (ratio * m) 128).toNat = (ratio.toNat * m.toNat) / 2^128 := by
        simp only [U256.rsh, BitVec.toNat_ushiftRight, hmul, Nat.shiftRight_eq_div_pow]
      have hlo' : (lo * m.toNat) / 2^128 ≤ (U256.rsh (ratio * m) 128).toNat := by
        rw [hrsh]
        exact Nat.div_le_div_right (Nat.mul_le_mul_right m.toNat hlo)
      have hhi' : (U256.rsh (ratio * m) 128).toNat ≤ 2^128 := by
        rw [hrsh]
        have : (ratio.toNat * m.toNat) / 2^128 < 2^128 :=
          Nat.div_lt_of_lt_mul (by omega)
        omega
      simpa [allBitsRatioStep] using ratioLoopAux_safe ms absTick (bit + 1) _ ((lo * m.toNat) / 2^128) hms' hlo' hhi'
    · have hbitf : ((absTick &&& (1 <<< bit)) != 0) = false := by
        cases hb : ((absTick &&& (1 <<< bit)) != 0) <;> simp_all
      simp only [hbitf, Bool.false_eq_true, ↓reduceIte]
      have hstep_le : (lo * m.toNat) / 2^128 ≤ lo := by
        have h1 : lo * m.toNat ≤ lo * 2^128 := Nat.mul_le_mul_left lo (Nat.le_of_lt hm)
        calc (lo * m.toNat) / 2^128 ≤ (lo * 2^128) / 2^128 := Nat.div_le_div_right h1
          _ = lo := Nat.mul_div_cancel lo (by decide)
      have hlo' : (lo * m.toNat) / 2^128 ≤ ratio.toNat := Nat.le_trans hstep_le hlo
      simpa [allBitsRatioStep] using ratioLoopAux_safe ms absTick (bit + 1) ratio ((lo * m.toNat) / 2^128) hms' hlo' hhi

/-- **Universal overflow-freedom & non-zero safety (`tick_math.gno:84-123`):**
    For EVERY valid tick `t ∈ [-887272, 887272]`, `TickMathGetSqrtRatioAtTick(t)`
    never panics (all 19 `MulOverflow` steps are overflow-free and positive-tick
    division never divides by zero) and returns a strictly positive Q64.96 sqrt ratio. -/
theorem tickMathGetSqrtRatioAtTick_noOverflow (tick : Int)
    (hlo : MIN_TICK ≤ tick) (hhi : tick ≤ MAX_TICK) :
    ∃ r, tickMathGetSqrtRatioAtTick tick = some r ∧ r.toNat > 0 := by
  unfold tickMathGetSqrtRatioAtTick
  have h1 : decide (tick > MAX_TICK) = false := by
    rw [decide_eq_false_iff_not]; simp [MAX_TICK] at hhi ⊢; omega
  have h2 : decide (tick < MIN_TICK) = false := by
    rw [decide_eq_false_iff_not]; simp [MIN_TICK] at hlo ⊢; omega
  have hrange : (decide (tick > MAX_TICK) || decide (tick < MIN_TICK)) = false := by
    rw [h1, h2]; rfl
  simp only [hrange, Bool.false_eq_true, ↓reduceIte]
  have ⟨hr0_lo, hr0_hi⟩ := initialRatio_bounds ((tickAbs tick &&& 1) != 0)
  have ⟨ratio, hloop, hmin, hmax⟩ :=
    ratioLoopAux_safe ratioConstants (tickAbs tick) 1
      (initialRatio ((tickAbs tick &&& 1) != 0))
      (initialRatio true).toNat
      ratioConstants_lt_2p128 hr0_lo hr0_hi
  rw [hloop]
  refine ⟨_, rfl, ?_⟩
  have hmin_ge : allBitsMinRatio ≥ 2^32 := by decide
  have hratio_ge : ratio.toNat ≥ 2^32 := Nat.le_trans hmin_ge hmin
  by_cases hpos : tick > 0
  · simp only [hpos, ↓reduceIte]
    have hnz : (ratio == 0#256) = false := by
      rw [beq_eq_false_iff_ne]; intro h; subst h; simp at hratio_ge
    have hdiv_ge : (U256.div CONST_MAX_UINT256 ratio).toNat ≥ 2^127 := by
      simp only [U256.div, hnz, Bool.false_eq_true, ↓reduceIte, BitVec.toNat_udiv]
      have hmaxu : CONST_MAX_UINT256.toNat = 2^256 - 1 := by decide
      rw [hmaxu]
      have : 2^127 * ratio.toNat ≤ 2^256 - 1 := by
        have h1 : 2^127 * ratio.toNat ≤ 2^127 * 2^128 := Nat.mul_le_mul_left (2^127) hmax
        have h2 : 2^127 * 2^128 ≤ 2^256 - 1 := by decide
        omega
      exact (Nat.le_div_iff_mul_le (by omega)).mpr this
    have hdiv_le : (U256.div CONST_MAX_UINT256 ratio).toNat ≤ 2^224 := by
      simp only [U256.div, hnz, Bool.false_eq_true, ↓reduceIte, BitVec.toNat_udiv]
      have hmaxu : CONST_MAX_UINT256.toNat = 2^256 - 1 := by decide
      rw [hmaxu]
      have : (2^256 - 1) / ratio.toNat ≤ (2^256 - 1) / 2^32 :=
        Nat.div_le_div_left hratio_ge (by decide)
      have h2 : (2^256 - 1) / 2^32 ≤ 2^224 := by decide
      omega
    have hup_ge : (U256.rsh (U256.div CONST_MAX_UINT256 ratio) 32).toNat ≥ 2^95 := by
      simp only [U256.rsh, BitVec.toNat_ushiftRight, Nat.shiftRight_eq_div_pow]
      have : 2^95 * 2^32 ≤ (U256.div CONST_MAX_UINT256 ratio).toNat := by omega
      exact (Nat.le_div_iff_mul_le (by decide)).mpr this
    have hup_lt : (U256.rsh (U256.div CONST_MAX_UINT256 ratio) 32).toNat + 1 < 2^256 := by
      simp only [U256.rsh, BitVec.toNat_ushiftRight, Nat.shiftRight_eq_div_pow]
      omega
    by_cases hrem : (!U256.isZero (U256.mod (U256.div CONST_MAX_UINT256 ratio) oneLsh32)) = true
    · simp only [hrem, ↓reduceIte, U256.add, U256.one, BitVec.toNat_add, BitVec.toNat_ofNat]
      omega
    · simp only [hrem, Bool.false_eq_true, ↓reduceIte]
      omega
  · simp only [hpos, ↓reduceIte]
    have hup_ge : (U256.rsh ratio 32).toNat ≥ 1 := by
      simp only [U256.rsh, BitVec.toNat_ushiftRight, Nat.shiftRight_eq_div_pow]
      exact (Nat.le_div_iff_mul_le (by decide)).mpr (by omega)
    have hup_lt : (U256.rsh ratio 32).toNat + 1 < 2^256 := by
      simp only [U256.rsh, BitVec.toNat_ushiftRight, Nat.shiftRight_eq_div_pow]
      have : ratio.toNat / 2^32 ≤ 2^128 := Nat.le_trans (Nat.div_le_self _ _) hmax
      omega
    by_cases hrem : (!U256.isZero (U256.mod ratio oneLsh32)) = true
    · simp only [hrem, ↓reduceIte, U256.add, U256.one, BitVec.toNat_add, BitVec.toNat_ofNat]
      omega
    · simp only [hrem, Bool.false_eq_true, ↓reduceIte]
      omega

-- ---- Exact boundary values for `TickMathGetSqrtRatioAtTick` ----

theorem tickMathGetSqrtRatioAtTick_min :
    tickMathGetSqrtRatioAtTick MIN_TICK = some CONST_MIN_SQRT_RATIO := by decide

theorem tickMathGetSqrtRatioAtTick_zero :
    tickMathGetSqrtRatioAtTick 0 = some CONST_Q96 := by decide

theorem tickMathGetSqrtRatioAtTick_max :
    tickMathGetSqrtRatioAtTick MAX_TICK = some CONST_MAX_SQRT_RATIO := by decide

theorem tickMathGetSqrtRatioAtTick_outOfRange_lo (tick : Int) (h : tick < MIN_TICK) :
    tickMathGetSqrtRatioAtTick tick = none := by
  unfold tickMathGetSqrtRatioAtTick
  have h2 : decide (tick < MIN_TICK) = true := decide_eq_true h
  simp [h2]

theorem tickMathGetSqrtRatioAtTick_outOfRange_hi (tick : Int) (h : tick > MAX_TICK) :
    tickMathGetSqrtRatioAtTick tick = none := by
  unfold tickMathGetSqrtRatioAtTick
  have h1 : decide (tick > MAX_TICK) = true := decide_eq_true h
  simp [h1]

-- ============================================================================
-- Universal Proof 2: Zero overflow in the 14-step `log_2` squaring loop
-- (`TickMathGetTickAtSqrtRatio`, `tick_math.gno:163-201`)
-- ============================================================================

private theorem log2LoopAux_noOverflow :
    ∀ (rem : Nat) (r : U256) (log2 : I256),
      r.toNat < 2^128 →
      ∃ r' log2', log2LoopAux rem r log2 = some (r', log2') ∧ r'.toNat < 2^128
  | 0, r, log2, hr => ⟨r, log2, rfl, hr⟩
  | rem + 1, r, log2, hr => by
    unfold log2LoopAux
    have hprod : r.toNat * r.toNat < 2^256 := by
      have h1 : r.toNat * r.toNat < 2^128 * 2^128 := Nat.mul_lt_mul'' hr hr
      have h2 : 2^128 * 2^128 = 2^256 := by decide
      omega
    have hovf : decide (r.toNat * r.toNat ≥ 2^256) = false := by simp; omega
    simp only [U256.mulOverflow, hovf, Bool.false_eq_true, ↓reduceIte]
    have hmul : (r * r).toNat = r.toNat * r.toNat := by
      rw [BitVec.toNat_mul, Nat.mod_eq_of_lt hprod]
    have hr1_lt : (U256.rsh (r * r) 127).toNat < 2^129 := by
      simp only [U256.rsh, BitVec.toNat_ushiftRight, hmul, Nat.shiftRight_eq_div_pow]
      have : r.toNat * r.toNat < 2^129 * 2^127 := by
        have h2 : 2^129 * 2^127 = 2^256 := by decide
        omega
      exact Nat.div_lt_of_lt_mul this
    generalize U256.rsh (r * r) 127 = r1 at hr1_lt ⊢
    have hr2_lt : (U256.rsh r1 ((U256.rsh r1 128).toNat % 2^64)).toNat < 2^128 := by
      simp only [U256.rsh, BitVec.toNat_ushiftRight, Nat.shiftRight_eq_div_pow]
      by_cases hge : r1.toNat ≥ 2^128
      · have hdiv1 : r1.toNat / 2^128 = 1 := by omega
        rw [hdiv1]
        have hmod1 : 1 % 2^64 = 1 := by decide
        rw [hmod1]
        omega
      · have hdiv0 : r1.toNat / 2^128 = 0 := by omega
        rw [hdiv0]
        have hmod0 : 0 % 2^64 = 0 := by decide
        rw [hmod0]
        omega
    exact log2LoopAux_noOverflow rem _ _ hr2_lt

/-- **Universal 14-step `log_2` squaring overflow-freedom (`tick_math.gno:163-201`):**
    For EVERY valid `sqrtPriceX96 ∈ [MIN_SQRT_RATIO, MAX_SQRT_RATIO)` (~1.46 × 10^48 inputs),
    MSB normalization places `r0 < 2^128`, and all 14 squaring steps maintain `r < 2^128`,
    so `tempR, overflow := tempR.MulOverflow(r, r)` NEVER overflows. -/
theorem tickMathLog2Loop_noOverflow (sqrtPriceX96 : U256)
    (hlo : CONST_MIN_SQRT_RATIO ≤ sqrtPriceX96)
    (hhi : sqrtPriceX96 < CONST_MAX_SQRT_RATIO) :
    let ratio := U256.lsh sqrtPriceX96 32
    let msb := ratio.bitLen - 1
    let r0 := if msb ≥ 128 then U256.rsh ratio (msb - 127) else U256.lsh ratio (127 - msb)
    let log2_0 := I256.lsh (BitVec.ofInt 256 ((msb : Int) - 128)) 64
    ∃ r' log2', log2LoopAux 14 r0 log2_0 = some (r', log2') ∧ r'.toNat < 2^128 := by
  dsimp only
  have hloN : 4295128739 ≤ sqrtPriceX96.toNat := by
    have : CONST_MIN_SQRT_RATIO.toNat ≤ sqrtPriceX96.toNat := BitVec.le_def.mp hlo
    have hc : CONST_MIN_SQRT_RATIO.toNat = 4295128739 := by decide
    omega
  have hhiN : sqrtPriceX96.toNat < 1461446703485210103287273052203988822378723970342 := by
    have : sqrtPriceX96.toNat < CONST_MAX_SQRT_RATIO.toNat := BitVec.lt_def.mp hhi
    have hc : CONST_MAX_SQRT_RATIO.toNat = 1461446703485210103287273052203988822378723970342 := by decide
    omega
  have hratio_nat : (U256.lsh sqrtPriceX96 32).toNat = sqrtPriceX96.toNat * 2^32 := by
    simp only [U256.lsh, BitVec.toNat_shiftLeft, Nat.shiftLeft_eq]
    have hlt : sqrtPriceX96.toNat * 2^32 < 2^256 := by omega
    exact Nat.mod_eq_of_lt hlt
  have hratio_nz : U256.lsh sqrtPriceX96 32 ≠ 0#256 := by
    intro h
    have : (U256.lsh sqrtPriceX96 32).toNat = 0 := by rw [h]; rfl
    omega
  have ⟨k, hmsb_eq, hk_lt, hpow_lo, hpow_hi⟩ := bitMathMostSignificantBit_spec _ hratio_nz
  have hnz_bool : (U256.lsh sqrtPriceX96 32).isZero = false := by
    unfold U256.isZero; rw [beq_eq_false_iff_ne]; exact hratio_nz
  have hk_val : (U256.lsh sqrtPriceX96 32).bitLen - 1 = k := by
    simp [bitMathMostSignificantBit, hnz_bool] at hmsb_eq
    exact hmsb_eq
  rw [hk_val]
  apply log2LoopAux_noOverflow
  generalize U256.lsh sqrtPriceX96 32 = ratio at hpow_hi ⊢
  by_cases hge : k ≥ 128
  · simp only [hge, ↓reduceIte, U256.rsh, BitVec.toNat_ushiftRight, Nat.shiftRight_eq_div_pow]
    have hexp : k + 1 = (k - 127) + 128 := by omega
    have hpow : 2^(k + 1) = 2^(k - 127) * 2^128 :=
      calc 2^(k + 1) = 2^((k - 127) + 128) := congrArg (2 ^ ·) hexp
        _ = 2^(k - 127) * 2^128 := Nat.pow_add 2 (k - 127) 128
    exact Nat.div_lt_of_lt_mul (by rw [← hpow]; exact hpow_hi)
  · simp only [hge, ↓reduceIte, U256.lsh, BitVec.toNat_shiftLeft, Nat.shiftLeft_eq]
    have hexp : (k + 1) + (127 - k) = 128 := by omega
    have hpow : 2^(k + 1) * 2^(127 - k) = 2^128 :=
      calc 2^(k + 1) * 2^(127 - k) = 2^((k + 1) + (127 - k)) := (Nat.pow_add 2 _ _).symm
        _ = 2^128 := congrArg (2 ^ ·) hexp
    have hmul_lt : ratio.toNat * 2^(127 - k) < 2^128 := by
      calc ratio.toNat * 2^(127 - k)
          < 2^(k + 1) * 2^(127 - k) := Nat.mul_lt_mul_of_pos_right hpow_hi (Nat.two_pow_pos _)
        _ = 2^128 := hpow
    have h256 : 2^128 < 2^256 := by decide
    have hmod : (ratio.toNat * 2^(127 - k)) % 2^256 = ratio.toNat * 2^(127 - k) :=
      Nat.mod_eq_of_lt (Nat.lt_trans hmul_lt h256)
    rw [hmod]
    exact hmul_lt

-- ---- Exact round-trip theorems at boundary & key ticks ----

theorem tickMath_roundtrip_min :
    (tickMathGetSqrtRatioAtTick MIN_TICK >>= tickMathGetTickAtSqrtRatio) = some MIN_TICK := by decide

theorem tickMath_roundtrip_neg100000 :
    (tickMathGetSqrtRatioAtTick (-100000) >>= tickMathGetTickAtSqrtRatio) = some (-100000) := by decide

theorem tickMath_roundtrip_neg1 :
    (tickMathGetSqrtRatioAtTick (-1) >>= tickMathGetTickAtSqrtRatio) = some (-1) := by decide

theorem tickMath_roundtrip_zero :
    (tickMathGetSqrtRatioAtTick 0 >>= tickMathGetTickAtSqrtRatio) = some 0 := by decide

theorem tickMath_roundtrip_one :
    (tickMathGetSqrtRatioAtTick 1 >>= tickMathGetTickAtSqrtRatio) = some 1 := by decide

theorem tickMath_roundtrip_pos100000 :
    (tickMathGetSqrtRatioAtTick 100000 >>= tickMathGetTickAtSqrtRatio) = some 100000 := by decide

theorem tickMath_roundtrip_maxMinus1 :
    (tickMathGetSqrtRatioAtTick (MAX_TICK - 1) >>= tickMathGetTickAtSqrtRatio) = some (MAX_TICK - 1) := by decide

end GnoLean
