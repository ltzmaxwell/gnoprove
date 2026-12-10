/-!
# GnoLean.BitVec256 — Exact 4x64-bit little-endian model of GnoSwap uint256 & int256

Models `gno.land/p/gnoswap/uint256/v1.Uint` (`[4]uint64`, little-endian) and
`gno.land/p/gnoswap/int256/v1.Int` (`[4]uint64`, two's complement little-endian)
directly on Lean 4's `BitVec 256` (zero external dependencies) and proves every
mathematical contract in `examples/gnoswap/speclib/gnoswap/u256_math.spec` and
`consts_math.spec` with zero `sorry` and zero extra axioms.
-/

namespace GnoLean

/-- Exact 256-bit unsigned integer (`[4]uint64` little-endian in GnoSwap). -/
abbrev U256 := BitVec 256

/-- Exact 256-bit two's-complement signed integer (`[4]uint64` in GnoSwap). -/
abbrev I256 := BitVec 256

/-- Pack 4 little-endian `uint64` limbs (`arr[0]` = LSB, `arr[3]` = MSB) into `U256`. -/
def U256.ofLimbs (l0 l1 l2 l3 : UInt64) : U256 :=
  BitVec.ofNat 256
    (l0.toNat + l1.toNat * 2^64 + l2.toNat * 2^128 + l3.toNat * 2^192)

/-- Extract limb `i ∈ {0, 1, 2, 3}` from `U256`. -/
def U256.limb0 (x : U256) : UInt64 := UInt64.ofNat (x.toNat % 2^64)
def U256.limb1 (x : U256) : UInt64 := UInt64.ofNat ((x.toNat / 2^64) % 2^64)
def U256.limb2 (x : U256) : UInt64 := UInt64.ofNat ((x.toNat / 2^128) % 2^64)
def U256.limb3 (x : U256) : UInt64 := UInt64.ofNat ((x.toNat / 2^192) % 2^64)

private theorem uint64_toNat_ofNat (n : Nat) : (UInt64.ofNat n).toNat = n % 2^64 := by
  simp [UInt64.toNat, UInt64.ofNat, BitVec.toNat_ofNat]

theorem U256.ofLimbs_limbs (x : U256) :
    U256.ofLimbs (x.limb0) (x.limb1) (x.limb2) (x.limb3) = x := by
  apply BitVec.eq_of_toNat_eq
  have hx : x.toNat < 2^256 := x.isLt
  simp only [U256.ofLimbs, U256.limb0, U256.limb1, U256.limb2, U256.limb3,
    BitVec.toNat_ofNat, uint64_toNat_ofNat]
  omega

/-- Mathematical non-negative integer value of `U256` (`uval` in `u256_math.spec`). -/
def uval (x : U256) : Int := (x.toNat : Int)

/-- Mathematical signed integer value of `I256` (`ival` in `u256_math.spec`). -/
def ival (x : I256) : Int := x.toInt

-- ---- Key constants (matching `p/gnoswap/consts/v1/consts.gno`) ----

def CONST_MIN_SQRT_RATIO : U256 := BitVec.ofNat 256 4295128739
def CONST_MAX_SQRT_RATIO : U256 :=
  BitVec.ofNat 256 1461446703485210103287273052203988822378723970342
def CONST_Q96 : U256 := BitVec.ofNat 256 79228162514264337593543950336
def CONST_MAX_160 : U256 :=
  BitVec.ofNat 256 1461501637330902918203684832716283019655932542975
def CONST_MAX_INT256 : U256 :=
  BitVec.ofNat 256 57896044618658097711785492504343953926634992332820282019728792003956564819967
def CONST_MAX_UINT128 : U256 := BitVec.ofNat 256 340282366920938463463374607431768211455
def CONST_MAX_UINT256 : U256 := BitVec.allOnes 256

-- ---- Operations on `U256` (matching `p/gnoswap/uint256/v1`) ----

def U256.zero : U256 := 0#256
def U256.one : U256 := 1#256
def U256.newUint (v : UInt64) : U256 := BitVec.ofNat 256 v.toNat
def U256.isZero (x : U256) : Bool := x == 0#256
def U256.eq (x y : U256) : Bool := x == y
def U256.lt (x y : U256) : Bool := x < y
def U256.lte (x y : U256) : Bool := x ≤ y
def U256.gt (x y : U256) : Bool := y < x
def U256.gte (x y : U256) : Bool := y ≤ x

def U256.add (x y : U256) : U256 := x + y
def U256.addOverflow (x y : U256) : U256 × Bool :=
  (x + y, decide (x.toNat + y.toNat ≥ 2^256))

def U256.sub (x y : U256) : U256 := x - y
def U256.mul (x y : U256) : U256 := x * y
def U256.mulOverflow (x y : U256) : U256 × Bool :=
  (x * y, decide (x.toNat * y.toNat ≥ 2^256))

def U256.div (x y : U256) : U256 :=
  if y == 0#256 then 0#256 else x / y

def U256.mod (x y : U256) : U256 :=
  if y == 0#256 then 0#256 else x % y

def U256.lsh (x : U256) (n : Nat) : U256 := x <<< n
def U256.rsh (x : U256) (n : Nat) : U256 := x >>> n

/-- Exact 512-bit intermediate `MulDiv`, returning `none` iff panic (div-by-zero or overflow ≥ 2^256). -/
def U256.mulDiv (a b d : U256) : Option U256 :=
  if d.toNat == 0 then none
  else
    let q := (a.toNat * b.toNat) / d.toNat
    if q < 2^256 then some (BitVec.ofNat 256 q) else none

/-- Exact 512-bit intermediate `MulDivRoundingUp`, returning `none` iff panic. -/
def U256.mulDivRoundingUp (a b d : U256) : Option U256 :=
  match U256.mulDiv a b d with
  | none => none
  | some q =>
    if (a.toNat * b.toNat) % d.toNat == 0 then some q
    else if q.toNat + 1 < 2^256 then some (q + 1#256)
    else none

/-- Exact `DivRoundingUp`, returning `none` iff `y == 0`. -/
def U256.divRoundingUp (x y : U256) : Option U256 :=
  if y.toNat == 0 then none
  else
    let q := x.toNat / y.toNat
    let r := x.toNat % y.toNat
    let res := if r == 0 then q else q + 1
    some (BitVec.ofNat 256 res)

def U256.uint64WithOverflow (x : U256) : UInt64 × Bool :=
  (UInt64.ofNat (x.toNat % 2^64), decide (x.toNat ≥ 2^64))

-- ---- Operations on `I256` (matching `p/gnoswap/int256/v1`) ----

def I256.zero : I256 := 0#256
def I256.newInt (v : Int64) : I256 := BitVec.ofInt 256 v.toInt

def I256.fromUint256 (u : U256) : Option I256 :=
  if u.toNat < 2^255 then some u else none

def I256.isNeg (x : I256) : Bool := decide (x.toInt < 0)

def I256.abs (x : I256) : U256 :=
  if x.toInt < 0 then -x else x

def I256.mulOverflow (x y : I256) : I256 × Bool :=
  let prod := x.toInt * y.toInt
  let ovf := decide (prod < -(2^255 : Int) ∨ prod ≥ (2^255 : Int))
  (BitVec.ofInt 256 prod, ovf)

def I256.div (x y : I256) : Option I256 :=
  if y.toInt == 0 then none
  else some (BitVec.ofInt 256 (Int.tdiv x.toInt y.toInt))

def I256.isInt64 (x : I256) : Bool :=
  decide (-(2^63 : Int) ≤ x.toInt ∧ x.toInt ≤ (2^63 : Int) - 1)

def I256.toInt64 (x : I256) : Int64 := Int64.ofInt x.toInt
def I256.gt (x y : I256) : Bool := decide (x.toInt > y.toInt)
def I256.lt (x y : I256) : Bool := decide (x.toInt < y.toInt)
def I256.neg (x : I256) : I256 := -x
def I256.add (x y : I256) : I256 := x + y
def I256.sub (x y : I256) : I256 := x - y
def I256.or (x y : I256) : I256 := x ||| y
def I256.lsh (x : I256) (n : Nat) : I256 := x <<< n
def I256.rsh (x : I256) (n : Nat) : I256 := BitVec.sshiftRight x n

-- ============================================================================
-- Kernel-checked soundness theorems discharging `u256_math.spec` & `consts_math.spec`
-- ============================================================================

theorem spec_consts_MinSqrtRatio : uval CONST_MIN_SQRT_RATIO = 4295128739 := by decide
theorem spec_consts_MaxSqrtRatio :
    uval CONST_MAX_SQRT_RATIO = 1461446703485210103287273052203988822378723970342 := by decide
theorem spec_consts_Q96 : uval CONST_Q96 = 79228162514264337593543950336 := by decide
theorem spec_consts_Max160 :
    uval CONST_MAX_160 = 1461501637330902918203684832716283019655932542975 := by decide
theorem spec_consts_MaxInt256 :
    uval CONST_MAX_INT256 =
      57896044618658097711785492504343953926634992332820282019728792003956564819967 := by decide
theorem spec_consts_MaxUint128 :
    uval CONST_MAX_UINT128 = 340282366920938463463374607431768211455 := by decide

theorem spec_uint256_Zero : uval U256.zero = 0 := by decide

theorem spec_uint256_NewUint (v : UInt64) : uval (U256.newUint v) = (v.toNat : Int) := by
  have hv : v.toNat < 2^64 := v.toBitVec.isLt
  simp [uval, U256.newUint]
  omega

theorem spec_uint256_Uint_IsZero (z : U256) : z.isZero = decide (uval z = 0) := by
  unfold U256.isZero uval
  by_cases h : z = 0#256
  · subst h; simp
  · have hne : z.toNat ≠ 0 := by
      intro hz
      exact h (BitVec.eq_of_toNat_eq hz)
    simp [h, hne]

theorem spec_uint256_Uint_Eq (z x : U256) : z.eq x = decide (uval z = uval x) := by
  unfold U256.eq uval
  by_cases h : z = x
  · subst h; simp
  · have hne : z.toNat ≠ x.toNat := by
      intro heq
      exact h (BitVec.eq_of_toNat_eq heq)
    have hne' : (z.toNat : Int) ≠ (x.toNat : Int) := by omega
    simp [h, hne']

theorem spec_uint256_Uint_Lt (z x : U256) : z.lt x = decide (uval z < uval x) := by
  simp [U256.lt, uval, BitVec.lt_def]

theorem spec_uint256_Uint_Lte (z x : U256) : z.lte x = decide (uval z ≤ uval x) := by
  simp [U256.lte, uval, BitVec.le_def]

theorem spec_uint256_Uint_Gt (z x : U256) : z.gt x = decide (uval z > uval x) := by
  simp [U256.gt, uval, BitVec.lt_def]

theorem spec_uint256_Uint_Gte (z x : U256) : z.gte x = decide (uval z ≥ uval x) := by
  simp [U256.gte, uval, BitVec.le_def]

theorem spec_uint256_Uint_Add (x y : U256) :
    uval (U256.add x y) ≥ 0 ∧
    (uval (U256.add x y) ≥ uval x → uval (U256.add x y) = uval x + uval y) := by
  have hx := x.isLt
  have hy := y.isLt
  simp only [uval, U256.add, BitVec.toNat_add]
  constructor
  · omega
  · intro h
    by_cases hsum : x.toNat + y.toNat < 2^256
    · have : (x.toNat + y.toNat) % 2^256 = x.toNat + y.toNat := Nat.mod_eq_of_lt hsum
      omega
    · have : (x.toNat + y.toNat) % 2^256 = x.toNat + y.toNat - 2^256 := by omega
      omega

theorem spec_uint256_Uint_AddOverflow (x y : U256) :
    let (r, ovf) := U256.addOverflow x y
    uval r ≥ 0 ∧ (ovf = false → uval r = uval x + uval y) := by
  have hx := x.isLt
  have hy := y.isLt
  simp only [U256.addOverflow, uval, BitVec.toNat_add]
  constructor
  · omega
  · intro h
    have hlt : x.toNat + y.toNat < 2^256 := by simpa using h
    have : (x.toNat + y.toNat) % 2^256 = x.toNat + y.toNat := Nat.mod_eq_of_lt hlt
    omega

theorem spec_uint256_Uint_Mul (x y : U256) : uval (U256.mul x y) ≥ 0 := by
  simp [uval]

theorem spec_uint256_Uint_Div (x y : U256) :
    uval (U256.div x y) ≥ 0 ∧
    (uval y > 0 → uval (U256.div x y) = uval x / uval y) := by
  simp only [uval, U256.div]
  constructor
  · split <;> omega
  · intro hy
    have hne : (y == 0#256) = false := by
      rw [beq_eq_false_iff_ne]
      intro h
      subst h
      simp at hy
    rw [hne]
    simp [BitVec.toNat_udiv]

theorem spec_uint256_Uint_Lsh (x : U256) (n : Nat) :
    uval (U256.lsh x n) ≥ 0 ∧
    (n = 96 ∧ 0 ≤ uval x ∧ uval x ≤ 340282366920938463463374607431768211455 →
      uval (U256.lsh x n) = uval x * 79228162514264337593543950336) := by
  simp only [uval, U256.lsh, BitVec.toNat_shiftLeft]
  constructor
  · omega
  · rintro ⟨rfl, _, hle⟩
    have hlt : x.toNat * 2^96 < 2^256 := by omega
    have hmod : (x.toNat * 2^96) % 2^256 = x.toNat * 2^96 := Nat.mod_eq_of_lt hlt
    have hshift : x.toNat <<< 96 = x.toNat * 2^96 := Nat.shiftLeft_eq x.toNat 96
    rw [hshift, hmod]
    omega

theorem spec_uint256_Uint_Sub (x y : U256) :
    uval (U256.sub x y) ≥ 0 ∧
    (uval x ≥ uval y → uval (U256.sub x y) = uval x - uval y) ∧
    (uval x < uval y → uval (U256.sub x y) ≥ uval x) := by
  have hx := x.isLt
  have hy := y.isLt
  simp only [uval, U256.sub, BitVec.toNat_sub]
  refine ⟨by omega, ?_, ?_⟩
  · intro hge
    have : (2^256 - y.toNat + x.toNat) % 2^256 = x.toNat - y.toNat := by omega
    omega
  · intro hlt
    have : (2^256 - y.toNat + x.toNat) % 2^256 = 2^256 - y.toNat + x.toNat := by omega
    omega

theorem spec_uint256_MulDiv (x y d r : U256)
    (hd : uval d > 0) (hr : U256.mulDiv x y d = some r) :
    uval r ≥ 0 ∧ uval r = (uval x * uval y) / uval d := by
  simp only [U256.mulDiv] at hr
  have hd0 : (d.toNat == 0) = false := by
    simp [uval] at hd ⊢; omega
  rw [hd0] at hr
  simp only [Bool.false_eq_true, ↓reduceIte] at hr
  split at hr
  · rename_i hlt
    injection hr with hr
    subst hr
    simp only [uval, BitVec.toNat_ofNat]
    have hmod : ((x.toNat * y.toNat) / d.toNat) % 2^256 = (x.toNat * y.toNat) / d.toNat :=
      Nat.mod_eq_of_lt hlt
    rw [hmod]
    constructor
    · omega
    · rw [← Int.natCast_mul, ← Int.natCast_ediv]
  · contradiction

private theorem ceil_bounds_int (num den : Nat) (hden : den > 0) :
    let q := num / den
    let r := num % den
    let c := if r = 0 then q else q + 1
    ((c : Int) * (den : Int) ≥ (num : Int)) ∧
    (((c : Int) - 1) * (den : Int) < (num : Int)) := by
  have hdiv : num / den * den + num % den = num := by
    have := Nat.div_add_mod num den
    rw [Nat.mul_comm] at this
    exact this
  have hmod : num % den < den := Nat.mod_lt num hden
  dsimp only
  split
  · rename_i hrem
    have hnat : num / den * den = num := by omega
    have heq : ((num / den : Nat) : Int) * (den : Int) = (num : Int) := by
      rw [← Int.natCast_mul, hnat]
    rw [Int.sub_mul, Int.one_mul, heq]
    omega
  · rename_i hrem
    have hdm : ((num / den : Nat) : Int) * (den : Int) + ((num % den : Nat) : Int) = (num : Int) := by
      rw [← Int.natCast_mul, ← Int.natCast_add, hdiv]
    have hpos : ((num % den : Nat) : Int) > 0 := by omega
    have hlt : ((num % den : Nat) : Int) < (den : Int) := by omega
    have h1 : (((num / den + 1 : Nat) : Int)) * (den : Int) =
        ((num / den : Nat) : Int) * (den : Int) + (den : Int) := by
      rw [Int.natCast_add, Int.add_mul, Int.natCast_one, Int.one_mul]
    have h2 : ((((num / den + 1 : Nat) : Int) - 1) * (den : Int)) =
        ((num / den : Nat) : Int) * (den : Int) := by
      rw [Int.natCast_add, Int.natCast_one, Int.add_sub_cancel]
    have hgoal1 : ((num / den : Nat) : Int) * (den : Int) + (den : Int) ≥ (num : Int) := by omega
    have hgoal2 : ((num / den : Nat) : Int) * (den : Int) < (num : Int) := by omega
    exact ⟨by rw [h1]; exact hgoal1, by rw [h2]; exact hgoal2⟩

theorem spec_uint256_MulDivRoundingUp (x y d r : U256)
    (hd : uval d > 0) (hr : U256.mulDivRoundingUp x y d = some r) :
    uval r ≥ 0 ∧
    uval r * uval d ≥ uval x * uval y ∧
    (uval r - 1) * uval d < uval x * uval y := by
  simp only [U256.mulDivRoundingUp] at hr
  cases hmd : U256.mulDiv x y d with
  | none => rw [hmd] at hr; contradiction
  | some q =>
    rw [hmd] at hr
    have ⟨_, hqeq⟩ := spec_uint256_MulDiv x y d q hd hmd
    have hdn : d.toNat > 0 := by simp [uval] at hd; omega
    have hqn : q.toNat = (x.toNat * y.toNat) / d.toNat := by
      have : ((q.toNat : Int)) = (((x.toNat * y.toNat) / d.toNat : Nat) : Int) := by
        rw [Int.natCast_ediv, Int.natCast_mul]
        simpa [uval] using hqeq
      exact Int.ofNat.inj this
    have hcb := ceil_bounds_int (x.toNat * y.toNat) d.toNat hdn
    dsimp only at hcb
    by_cases hrem : (x.toNat * y.toNat) % d.toNat = 0
    · simp only [hrem, ↓reduceIte] at hcb
      have hb : ((x.toNat * y.toNat) % d.toNat == 0) = true := by simp [hrem]
      rw [hb] at hr
      simp only [↓reduceIte, Option.some.injEq] at hr
      subst hr
      simp only [uval, hqn]
      rw [← Int.natCast_mul]
      exact ⟨by omega, hcb.1, hcb.2⟩
    · simp only [hrem, ↓reduceIte] at hcb
      have hb : ((x.toNat * y.toNat) % d.toNat == 0) = false := by simp [hrem]
      rw [hb] at hr
      simp only [Bool.false_eq_true, ↓reduceIte] at hr
      split at hr
      · rename_i hlt
        simp only [Option.some.injEq] at hr
        subst hr
        have hadd : (q + 1#256).toNat = (x.toNat * y.toNat) / d.toNat + 1 := by
          simp only [BitVec.toNat_add, BitVec.toNat_ofNat]
          omega
        simp only [uval, hadd]
        rw [← Int.natCast_mul]
        exact ⟨by omega, hcb.1, hcb.2⟩
      · contradiction

theorem spec_uint256_DivRoundingUp (x y r : U256)
    (hy : uval y > 0) (hr : U256.divRoundingUp x y = some r) :
    uval r ≥ 0 ∧
    uval r * uval y ≥ uval x ∧
    (uval r - 1) * uval y < uval x := by
  have hyn : y.toNat > 0 := by simp [uval] at hy; omega
  have hlt : x.toNat < 2^256 := x.isLt
  simp only [U256.divRoundingUp] at hr
  have hy0 : (y.toNat == 0) = false := by simp; omega
  rw [hy0] at hr
  simp only [Bool.false_eq_true, ↓reduceIte, Option.some.injEq] at hr
  subst hr
  have hcb := ceil_bounds_int x.toNat y.toNat hyn
  dsimp only at hcb
  by_cases hrem : x.toNat % y.toNat = 0
  · simp only [hrem, ↓reduceIte] at hcb
    have hb : (x.toNat % y.toNat == 0) = true := by simp [hrem]
    have hqlt : x.toNat / y.toNat < 2^256 := Nat.lt_of_le_of_lt (Nat.div_le_self _ _) hlt
    have hmod : (x.toNat / y.toNat) % 2^256 = x.toNat / y.toNat := Nat.mod_eq_of_lt hqlt
    simp only [uval, hb, ↓reduceIte, BitVec.toNat_ofNat, hmod]
    exact ⟨by omega, hcb.1, hcb.2⟩
  · simp only [hrem, ↓reduceIte] at hcb
    have hb : (x.toNat % y.toNat == 0) = false := by simp [hrem]
    have hnot1 : y.toNat ≠ 1 := by
      intro h1; rw [h1, Nat.mod_one] at hrem; exact hrem rfl
    have hyge2 : y.toNat ≥ 2 := by omega
    have hqlt : x.toNat / y.toNat + 1 < 2^256 := by
      have : x.toNat / y.toNat ≤ x.toNat / 2 := Nat.div_le_div_left hyge2 (by omega)
      omega
    have hmod : (x.toNat / y.toNat + 1) % 2^256 = x.toNat / y.toNat + 1 := Nat.mod_eq_of_lt hqlt
    simp only [uval, hb, Bool.false_eq_true, ↓reduceIte, BitVec.toNat_ofNat, hmod]
    exact ⟨by omega, hcb.1, hcb.2⟩

theorem spec_uint256_Uint_Uint64WithOverflow (z : U256) :
    let (v, ovf) := z.uint64WithOverflow
    ovf = false → (v.toNat : Int) = uval z ∧ 0 ≤ (v.toNat : Int) ∧ (v.toNat : Int) ≤ 18446744073709551615 := by
  simp only [U256.uint64WithOverflow, uval, uint64_toNat_ofNat]
  intro h
  have hlt : z.toNat < 2^64 := by simpa using h
  have hmod : z.toNat % 2^64 = z.toNat := Nat.mod_eq_of_lt hlt
  omega

-- ---- `int256` theorems ----

theorem spec_int256_Zero : ival I256.zero = 0 := by decide

theorem spec_int256_NewInt (x : Int64) : ival (I256.newInt x) = x.toInt := by
  have hx1 : -(2^63 : Int) ≤ x.toInt := x.le_toInt
  have hx2 : x.toInt < (2^63 : Int) := x.toInt_lt
  simp only [ival, I256.newInt, BitVec.toInt_ofInt]
  rw [Int.bmod_eq_of_le] <;> omega

theorem spec_int256_FromUint256 (u : U256) (r : I256) (hr : I256.fromUint256 u = some r) :
    ival r = uval u := by
  simp only [I256.fromUint256] at hr
  split at hr
  · rename_i hlt
    simp only [Option.some.injEq] at hr
    subst hr
    simp only [ival, uval, BitVec.toInt_eq_toNat_cond]
    have : 2 * u.toNat < 2^256 := by omega
    simp [this]
  · contradiction

theorem spec_int256_Int_IsNeg (z : I256) : z.isNeg = decide (ival z < 0) := rfl

theorem spec_int256_Int_Abs (z : I256) :
    uval z.abs ≥ 0 ∧
    (ival z ≥ 0 → uval z.abs = ival z) ∧
    (ival z < 0 → uval z.abs = -ival z) := by
  have hzlt := z.isLt
  simp only [I256.abs, uval, ival]
  by_cases hneg : z.toInt < 0
  · simp only [hneg, ↓reduceIte]
    have hmsb : 2 * z.toNat ≥ 2^256 := by
      rw [BitVec.toInt_eq_toNat_cond] at hneg
      split at hneg <;> omega
    have htoInt : z.toInt = (z.toNat : Int) - 2^256 := by
      rw [BitVec.toInt_eq_toNat_cond]
      have : ¬(2 * z.toNat < 2^256) := by omega
      simp [this]
    have hneg_nat : (-z).toNat = 2^256 - z.toNat := by
      rw [BitVec.toNat_neg]
      omega
    refine ⟨by omega, by omega, by intro _; omega⟩
  · simp only [hneg, ↓reduceIte]
    have hlt2 : 2 * z.toNat < 2^256 := by
      by_cases h : 2 * z.toNat < 2^256
      · exact h
      · exfalso
        have hto : z.toInt = (z.toNat : Int) - 2^256 := by
          rw [BitVec.toInt_eq_toNat_cond]; simp [h]
        omega
    have htoInt : z.toInt = (z.toNat : Int) := by
      rw [BitVec.toInt_eq_toNat_cond]; simp [hlt2]
    exact ⟨by omega, fun _ => htoInt.symm, fun hlt => hlt.elim⟩

theorem spec_int256_Int_MulOverflow (x y : I256) :
    let (r, ovf) := I256.mulOverflow x y
    ovf = false → ival r = ival x * ival y := by
  simp only [I256.mulOverflow, ival, BitVec.toInt_ofInt]
  intro h
  have hnb : ¬(x.toInt * y.toInt < -(2^255 : Int) ∨ x.toInt * y.toInt ≥ (2^255 : Int)) := by
    simpa using h
  rw [Int.bmod_eq_of_le] <;> omega

theorem spec_int256_Int_Div (x y r : I256)
    (hnoovf : ¬(ival x = -(2^255 : Int) ∧ ival y = -1))
    (hr : I256.div x y = some r) :
    ival y ≠ 0 ∧ ival r = Int.tdiv (ival x) (ival y) := by
  have hx1 := x.le_toInt
  have hx2 := x.toInt_lt
  simp only [I256.div] at hr
  by_cases hy0 : y.toInt = 0
  · simp [hy0] at hr
  · have hb : (y.toInt == 0) = false := by simp [hy0]
    rw [hb] at hr
    simp only [Bool.false_eq_true, ↓reduceIte, Option.some.injEq] at hr
    subst hr
    simp only [ival, BitVec.toInt_ofInt] at hnoovf ⊢
    refine ⟨hy0, ?_⟩
    have hbound : -(2^255 : Int) ≤ Int.tdiv x.toInt y.toInt ∧
        Int.tdiv x.toInt y.toInt < (2^255 : Int) := by
      have h1 : x.toInt.natAbs ≤ 2^255 := by omega
      by_cases hy1 : y.toInt = 1
      · rw [hy1, Int.tdiv_one]; omega
      · by_cases hym1 : y.toInt = -1
        · rw [hym1, Int.tdiv_neg, Int.tdiv_one]; omega
        · have hy2 : 2 ≤ y.toInt.natAbs := by omega
          have htd : (Int.tdiv x.toInt y.toInt).natAbs = x.toInt.natAbs / y.toInt.natAbs :=
            Int.natAbs_tdiv x.toInt y.toInt
          have hle : x.toInt.natAbs / y.toInt.natAbs ≤ x.toInt.natAbs / 2 :=
            Nat.div_le_div_left hy2 (by omega : 0 < 2)
          omega
    rw [Int.bmod_eq_of_le] <;> omega

theorem spec_int256_Int_IsInt64 (z : I256) :
    z.isInt64 = decide (-9223372036854775808 ≤ ival z ∧ ival z ≤ 9223372036854775807) := by
  rfl

theorem spec_int256_Int_Int64 (z : I256)
    (h : -9223372036854775808 ≤ ival z ∧ ival z ≤ 9223372036854775807) :
    z.toInt64.toInt = ival z := by
  simp only [I256.toInt64, ival] at h ⊢
  simp only [Int64.toInt_ofInt, Int64.size]
  rw [Int.bmod_eq_of_le] <;> omega

theorem spec_int256_Int_Gt (z x : I256) : z.gt x = decide (ival z > ival x) := rfl
theorem spec_int256_Int_Lt (z x : I256) : z.lt x = decide (ival z < ival x) := rfl

theorem spec_int256_Int_Neg (x : I256)
    (h : ival x > -57896044618658097711785492504343953926634992332820282019728792003956564819968) :
    ival (I256.neg x) = -ival x := by
  have hx1 := x.le_toInt
  have hx2 := x.toInt_lt
  simp only [ival, I256.neg, BitVec.toInt_neg] at h ⊢
  rw [Int.bmod_eq_of_le] <;> omega

end GnoLean
