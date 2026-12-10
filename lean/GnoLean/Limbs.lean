import GnoLean.BitVec256

/-!
# GnoLean.Limbs — Exact `[4]uint64` Limb Implementation & Refinement for GnoSwap

Faithful port of GnoSwap's actual `[4]uint64` little-endian limb algorithms from
`gno.land/p/gnoswap/{uint256,int256,consts}/v1` (`arithmetic.gno`, `bitwise.gno`,
`cmp.gno`, `fullmath.gno`, `int256.gno`, `conversion.gno`, `consts.gno`), plus
machine-checked refinement theorems proving every limb operation equals its
`BitVec 256` / exact integer specification in `GnoLean.BitVec256` with 0 `sorry`
and 0 extra axioms.

Honest scope note:
- All carry/borrow chains (`Add`, `AddOverflow`, `Sub`, `SubOverflow`), 4x4->8-limb
  512-bit multiplication (`umul`, `Mul`, `MulOverflow`), `MulDiv` hi-word overflow
  check (`denominator.Lte(&hi)`), comparisons (`IsZero`, `Eq`, `Lt`, `Lte`, `Gt`,
  `Gte`, `Cmp`), `Lsh(96)`, `Uint64WithOverflow`, all 6 `consts.gno` `[4]uint64`
  limb literals, and signed two's-complement limb ops (`Int.Zero`, `Int.NewInt`,
  `Int.FromUint256`, `Int.IsNeg`, `Int.Neg`, `Int.Abs`, `Int.IsInt64`, `Int.Int64`,
  `Int.Cmp`, `Int.Gt`, `Int.Lt`, `Int.MulOverflow`) are modeled at the `[4]uint64`
  limb level and proved equivalent to `BitVec 256`.
- Multi-word Knuth Algorithm D division (`udivrem` used by `Div`, `DivRoundingUp`,
  `MulDiv`, `MulDivRoundingUp`, `Int.Div`) is proved at the `BitVec 256` / `Nat`
  quotient level in `BitVec256.lean` and differentially tested against the real
  GnoVM in `scripts/check-lean-diff.sh`.
-/

set_option exponentiation.threshold 512

namespace GnoLean

/-- Four little-endian 64-bit limbs (`l0` = LSB, `l3` = MSB), matching `[4]uint64`
    in `p/gnoswap/uint256/v1.Uint` and `p/gnoswap/int256/v1.Int`. -/
structure Limbs4 where
  l0 : UInt64
  l1 : UInt64
  l2 : UInt64
  l3 : UInt64
  deriving DecidableEq, Repr

/-- Eight little-endian 64-bit limbs (`w0` = LSB, `w7` = MSB), matching `[8]uint64`
    returned by `umul(x, y)` in `uint256/v1/arithmetic.gno` and `int256/v1/int256.gno`. -/
structure Limbs8 where
  w0 : UInt64
  w1 : UInt64
  w2 : UInt64
  w3 : UInt64
  w4 : UInt64
  w5 : UInt64
  w6 : UInt64
  w7 : UInt64
  deriving DecidableEq, Repr

/-- Pack `[4]uint64` into `U256` (`BitVec 256`). -/
def Limbs4.toU256 (a : Limbs4) : U256 :=
  U256.ofLimbs a.l0 a.l1 a.l2 a.l3

/-- Exact natural value of `[4]uint64`. -/
def Limbs4.toNat (a : Limbs4) : Nat :=
  a.l0.toNat + a.l1.toNat * 2^64 + a.l2.toNat * 2^128 + a.l3.toNat * 2^192

/-- Unpack `U256` into `[4]uint64`. -/
def Limbs4.ofU256 (x : U256) : Limbs4 :=
  ⟨x.limb0, x.limb1, x.limb2, x.limb3⟩

/-- Exact natural value of `[8]uint64` (512-bit product). -/
def Limbs8.toNat (p : Limbs8) : Nat :=
  p.w0.toNat +
  p.w1.toNat * 2^64 +
  p.w2.toNat * 2^128 +
  p.w3.toNat * 2^192 +
  p.w4.toNat * 2^256 +
  p.w5.toNat * 2^320 +
  p.w6.toNat * 2^384 +
  p.w7.toNat * 2^448

def Limbs8.lo (p : Limbs8) : Limbs4 := ⟨p.w0, p.w1, p.w2, p.w3⟩
def Limbs8.hi (p : Limbs8) : Limbs4 := ⟨p.w4, p.w5, p.w6, p.w7⟩

theorem Limbs4.toNat_lt (a : Limbs4) : a.toNat < 2^256 := by
  have h0 := a.l0.toBitVec.isLt
  have h1 := a.l1.toBitVec.isLt
  have h2 := a.l2.toBitVec.isLt
  have h3 := a.l3.toBitVec.isLt
  simp only [Limbs4.toNat, UInt64.toNat]
  omega

theorem Limbs4.toU256_toNat (a : Limbs4) : a.toU256.toNat = a.toNat := by
  have hlt := a.toNat_lt
  simp only [Limbs4.toU256, U256.ofLimbs, Limbs4.toNat, BitVec.toNat_ofNat]
  exact Nat.mod_eq_of_lt hlt

theorem Limbs4.toU256_ofU256 (x : U256) : (Limbs4.ofU256 x).toU256 = x :=
  U256.ofLimbs_limbs x

private theorem u64_ofNat_toNat (n : Nat) : (UInt64.ofNat n).toNat = n % 2^64 := by
  simp [UInt64.toNat, UInt64.ofNat, BitVec.toNat_ofNat]

private theorem u64_eq_of_toNat (a b : UInt64) (h : a.toNat = b.toNat) : a = b :=
  UInt64.eq_of_toBitVec_eq (BitVec.eq_of_toNat_eq h)

private theorem u64_eq_zero_of_toNat (a : UInt64) (h : a.toNat = 0) : a = 0 :=
  u64_eq_of_toNat a 0 h

theorem Limbs4.ofU256_toU256 (a : Limbs4) : Limbs4.ofU256 a.toU256 = a := by
  cases a with
  | mk l0 l1 l2 l3 =>
    have h0 : l0.toNat < 2^64 := l0.toBitVec.isLt
    have h1 : l1.toNat < 2^64 := l1.toBitVec.isLt
    have h2 : l2.toNat < 2^64 := l2.toBitVec.isLt
    have h3 : l3.toNat < 2^64 := l3.toBitVec.isLt
    have hnat : (Limbs4.mk l0 l1 l2 l3).toU256.toNat =
        l0.toNat + l1.toNat * 2^64 + l2.toNat * 2^128 + l3.toNat * 2^192 :=
      Limbs4.toU256_toNat ⟨l0, l1, l2, l3⟩
    have eq_of_toNat : ∀ u v : UInt64, u.toNat = v.toNat → u = v := fun u v h =>
      UInt64.eq_of_toBitVec_eq (BitVec.eq_of_toNat_eq h)
    simp only [Limbs4.ofU256, U256.limb0, U256.limb1, U256.limb2, U256.limb3, hnat]
    congr 1 <;> (apply eq_of_toNat; rw [u64_ofNat_toNat]; omega)

theorem Limbs8.toNat_eq_lo_hi (p : Limbs8) :
    p.toNat = p.lo.toNat + p.hi.toNat * 2^256 := by
  simp only [Limbs8.toNat, Limbs8.lo, Limbs8.hi, Limbs4.toNat]
  omega

-- ============================================================================
-- Exact `math/bits` 64-bit word primitives (`bits.Add64`, `Sub64`, `Mul64`)
-- ============================================================================

/-- Go `math/bits.Add64(x, y, carry)` returning `(sum, carryOut)`. -/
def bitsAdd64 (x y carry : UInt64) : UInt64 × UInt64 :=
  let s := x.toNat + y.toNat + carry.toNat
  (UInt64.ofNat s, if s ≥ 2^64 then 1 else 0)

/-- Go `math/bits.Sub64(x, y, borrow)` returning `(diff, borrowOut)`. -/
def bitsSub64 (x y borrow : UInt64) : UInt64 × UInt64 :=
  let b : UInt64 := if x.toNat < y.toNat + borrow.toNat then 1 else 0
  let d := (2^64 + x.toNat - y.toNat - borrow.toNat) % 2^64
  (UInt64.ofNat d, b)

/-- Go `math/bits.Mul64(x, y)` returning `(hi, lo)`. -/
def bitsMul64 (x y : UInt64) : UInt64 × UInt64 :=
  let p := x.toNat * y.toNat
  (UInt64.ofNat (p / 2^64), UInt64.ofNat (p % 2^64))

/-- Exact translation of `umulHop(z, x, y)` (`uint256/v1/arithmetic.gno:414`). -/
def umulHop (z x y : UInt64) : UInt64 × UInt64 :=
  let (hi, lo) := bitsMul64 x y
  let (lo, carry) := bitsAdd64 lo z 0
  (hi + carry, lo)

/-- Exact translation of `umulStep(z, x, y, carry)` (`uint256/v1/arithmetic.gno:404`). -/
def umulStep (z x y carry : UInt64) : UInt64 × UInt64 :=
  let (hi, lo) := bitsMul64 x y
  let (lo, c1) := bitsAdd64 lo carry 0
  let hi := hi + c1
  let (lo, c2) := bitsAdd64 lo z 0
  let hi := hi + c2
  (hi, lo)

private theorem u64_add_toNat (a b : UInt64) : (a + b).toNat = (a.toNat + b.toNat) % 2^64 := by
  exact UInt64.toNat_add a b

theorem bitsAdd64_spec (x y carry : UInt64) (hc : carry.toNat ≤ 1) :
    let (sum, cout) := bitsAdd64 x y carry
    cout.toNat ≤ 1 ∧ sum.toNat + cout.toNat * 2^64 = x.toNat + y.toNat + carry.toNat := by
  have hx : x.toNat < 2^64 := x.toBitVec.isLt
  have hy : y.toNat < 2^64 := y.toBitVec.isLt
  simp only [bitsAdd64, u64_ofNat_toNat]
  split <;> simp <;> omega

theorem bitsSub64_spec (x y borrow : UInt64) (hb : borrow.toNat ≤ 1) :
    let (diff, bout) := bitsSub64 x y borrow
    bout.toNat ≤ 1 ∧ diff.toNat + y.toNat + borrow.toNat = x.toNat + bout.toNat * 2^64 := by
  have hx : x.toNat < 2^64 := x.toBitVec.isLt
  have hy : y.toNat < 2^64 := y.toBitVec.isLt
  simp only [bitsSub64, u64_ofNat_toNat]
  split <;> simp <;> omega

theorem bitsMul64_spec (x y : UInt64) :
    let (hi, lo) := bitsMul64 x y
    hi.toNat * 2^64 + lo.toNat = x.toNat * y.toNat := by
  have hx : x.toNat < 2^64 := x.toBitVec.isLt
  have hy : y.toNat < 2^64 := y.toBitVec.isLt
  have hlt : x.toNat * y.toNat < 2^128 := by
    have h1 : x.toNat * y.toNat ≤ (2^64 - 1) * (2^64 - 1) := Nat.mul_le_mul (by omega) (by omega)
    omega
  have hhi : (x.toNat * y.toNat) / 2^64 < 2^64 := by omega
  simp only [bitsMul64, u64_ofNat_toNat, Nat.mod_eq_of_lt hhi]
  have hmod : (x.toNat * y.toNat) % 2^64 < 2^64 := Nat.mod_lt _ (by omega)
  rw [Nat.mod_eq_of_lt hmod]
  have := Nat.div_add_mod (x.toNat * y.toNat) (2^64)
  rw [Nat.mul_comm] at this
  exact this

theorem umulHop_spec (z x y : UInt64) :
    let (hi, lo) := umulHop z x y
    hi.toNat * 2^64 + lo.toNat = z.toNat + x.toNat * y.toNat := by
  have hx : x.toNat < 2^64 := x.toBitVec.isLt
  have hy : y.toNat < 2^64 := y.toBitVec.isLt
  have hz : z.toNat < 2^64 := z.toBitVec.isLt
  have hprod : x.toNat * y.toNat ≤ (2^64 - 1) * (2^64 - 1) := Nat.mul_le_mul (by omega) (by omega)
  have hmul := bitsMul64_spec x y
  rcases hbm : bitsMul64 x y with ⟨h0, l0⟩
  rw [hbm] at hmul
  have hprod' : h0.toNat * 2^64 + l0.toNat ≤ (2^64 - 1) * (2^64 - 1) := by rw [hmul]; exact hprod
  have hadd := bitsAdd64_spec l0 z 0 (by decide)
  rcases hba : bitsAdd64 l0 z 0 with ⟨l1, c1⟩
  rw [hba] at hadd
  have h0n : (0 : UInt64).toNat = 0 := rfl
  rw [h0n] at hadd
  have hadd_eq : l1.toNat + c1.toNat * 2^64 = l0.toNat + z.toNat := by
    have := hadd.2; omega
  have htot : (h0.toNat + c1.toNat) * 2^64 + l1.toNat = h0.toNat * 2^64 + l0.toNat + z.toNat := by
    rw [Nat.add_mul, Nat.add_assoc, Nat.add_comm (c1.toNat * 2^64) l1.toNat, hadd_eq, Nat.add_assoc]
  have hnoovf : h0.toNat + c1.toNat < 2^64 := by
    have hlt : (h0.toNat + c1.toNat) * 2^64 + l1.toNat < 2^64 * 2^64 := by
      rw [htot]
      have h1 : (2^64 - 1) * (2^64 - 1) + (2^64 - 1) < 2^64 * 2^64 := by omega
      omega
    have h2 : (h0.toNat + c1.toNat) * 2^64 < 2^64 * 2^64 := Nat.lt_of_le_of_lt (Nat.le_add_right _ _) hlt
    exact Nat.lt_of_mul_lt_mul_right h2
  simp only [umulHop, hbm, hba, u64_add_toNat, Nat.mod_eq_of_lt hnoovf]
  rw [htot, hmul, Nat.add_comm]

theorem umulStep_spec (z x y carry : UInt64) :
    let (hi, lo) := umulStep z x y carry
    hi.toNat * 2^64 + lo.toNat = z.toNat + x.toNat * y.toNat + carry.toNat := by
  have hx : x.toNat < 2^64 := x.toBitVec.isLt
  have hy : y.toNat < 2^64 := y.toBitVec.isLt
  have hz : z.toNat < 2^64 := z.toBitVec.isLt
  have hcar : carry.toNat < 2^64 := carry.toBitVec.isLt
  have hprod : x.toNat * y.toNat ≤ (2^64 - 1) * (2^64 - 1) := Nat.mul_le_mul (by omega) (by omega)
  have hmul := bitsMul64_spec x y
  rcases hbm : bitsMul64 x y with ⟨h0, l0⟩
  rw [hbm] at hmul
  have hprod' : h0.toNat * 2^64 + l0.toNat ≤ (2^64 - 1) * (2^64 - 1) := by rw [hmul]; exact hprod
  have hadd1 := bitsAdd64_spec l0 carry 0 (by decide)
  rcases hba1 : bitsAdd64 l0 carry 0 with ⟨l1, c1⟩
  rw [hba1] at hadd1
  have hadd2 := bitsAdd64_spec l1 z 0 (by decide)
  rcases hba2 : bitsAdd64 l1 z 0 with ⟨l2, c2⟩
  rw [hba2] at hadd2
  have h0n : (0 : UInt64).toNat = 0 := rfl
  rw [h0n] at hadd1 hadd2
  have ha1 : l1.toNat + c1.toNat * 2^64 = l0.toNat + carry.toNat := by have := hadd1.2; omega
  have ha2 : l2.toNat + c2.toNat * 2^64 = l1.toNat + z.toNat := by have := hadd2.2; omega
  have htot : (h0.toNat + c1.toNat + c2.toNat) * 2^64 + l2.toNat =
      h0.toNat * 2^64 + l0.toNat + carry.toNat + z.toNat := by
    rw [Nat.add_mul, Nat.add_mul]
    calc h0.toNat * 2^64 + c1.toNat * 2^64 + c2.toNat * 2^64 + l2.toNat
        = h0.toNat * 2^64 + c1.toNat * 2^64 + (l2.toNat + c2.toNat * 2^64) := by
          rw [Nat.add_assoc, Nat.add_comm (c2.toNat * 2^64) l2.toNat]
      _ = h0.toNat * 2^64 + c1.toNat * 2^64 + (l1.toNat + z.toNat) := by rw [ha2]
      _ = h0.toNat * 2^64 + (l1.toNat + c1.toNat * 2^64) + z.toNat := by
          rw [Nat.add_assoc, ← Nat.add_assoc (c1.toNat * 2^64) l1.toNat z.toNat,
            Nat.add_comm (c1.toNat * 2^64) l1.toNat, ← Nat.add_assoc]
      _ = h0.toNat * 2^64 + (l0.toNat + carry.toNat) + z.toNat := by rw [ha1]
      _ = h0.toNat * 2^64 + l0.toNat + carry.toNat + z.toNat := by
          rw [← Nat.add_assoc (h0.toNat * 2^64) l0.toNat carry.toNat]
  have hlt_tot : (h0.toNat + c1.toNat + c2.toNat) * 2^64 + l2.toNat < 2^64 * 2^64 := by
    rw [htot]
    have hbound : (2^64 - 1) * (2^64 - 1) + (2^64 - 1) + (2^64 - 1) < 2^64 * 2^64 := by omega
    omega
  have hnoovf2 : h0.toNat + c1.toNat + c2.toNat < 2^64 :=
    Nat.lt_of_mul_lt_mul_right (Nat.lt_of_le_of_lt (Nat.le_add_right _ _) hlt_tot)
  have hnoovf1 : h0.toNat + c1.toNat < 2^64 := by omega
  simp only [umulStep, hbm, hba1, hba2, u64_add_toNat, Nat.mod_eq_of_lt hnoovf1,
    Nat.mod_eq_of_lt hnoovf2]
  rw [htot, hmul]
  omega

-- ============================================================================
-- Exact `[4]uint64` literals from `p/gnoswap/consts/v1/consts.gno`
-- ============================================================================

def LIMBS_MIN_SQRT_RATIO : Limbs4 := ⟨4295128739, 0, 0, 0⟩
def LIMBS_MAX_SQRT_RATIO : Limbs4 := ⟨6743328256752651558, 17280870778742802505, 4294805859, 0⟩
def LIMBS_Q96            : Limbs4 := ⟨0, 4294967296, 0, 0⟩
def LIMBS_MAX_160        : Limbs4 := ⟨18446744073709551615, 18446744073709551615, 4294967295, 0⟩
def LIMBS_MAX_INT256     : Limbs4 := ⟨18446744073709551615, 18446744073709551615, 18446744073709551615, 9223372036854775807⟩
def LIMBS_MAX_UINT128    : Limbs4 := ⟨18446744073709551615, 18446744073709551615, 0, 0⟩
def LIMBS_MAX_UINT256    : Limbs4 := ⟨18446744073709551615, 18446744073709551615, 18446744073709551615, 18446744073709551615⟩

theorem limbs_consts_MinSqrtRatio :
    uval LIMBS_MIN_SQRT_RATIO.toU256 = 4295128739 := by decide
theorem limbs_consts_MaxSqrtRatio :
    uval LIMBS_MAX_SQRT_RATIO.toU256 = 1461446703485210103287273052203988822378723970342 := by decide
theorem limbs_consts_Q96 :
    uval LIMBS_Q96.toU256 = 79228162514264337593543950336 := by decide
theorem limbs_consts_Max160 :
    uval LIMBS_MAX_160.toU256 = 1461501637330902918203684832716283019655932542975 := by decide
theorem limbs_consts_MaxInt256 :
    uval LIMBS_MAX_INT256.toU256 =
      57896044618658097711785492504343953926634992332820282019728792003956564819967 := by decide
theorem limbs_consts_MaxUint128 :
    uval LIMBS_MAX_UINT128.toU256 = 340282366920938463463374607431768211455 := by decide
theorem limbs_consts_MaxUint256 :
    LIMBS_MAX_UINT256.toU256 = CONST_MAX_UINT256 := by decide

-- ============================================================================
-- Exact `[4]uint64` unsigned operations (`p/gnoswap/uint256/v1`)
-- ============================================================================

def Limbs4.zero : Limbs4 := ⟨0, 0, 0, 0⟩
def Limbs4.one  : Limbs4 := ⟨1, 0, 0, 0⟩
def Limbs4.newUint (v : UInt64) : Limbs4 := ⟨v, 0, 0, 0⟩

/-- `uint256/v1/cmp.gno:35` -/
def Limbs4.isZero (z : Limbs4) : Bool := (z.l0 ||| z.l1 ||| z.l2 ||| z.l3) == 0

/-- `uint256/v1/cmp.gno:111` -/
def Limbs4.eq (z x : Limbs4) : Bool :=
  z.l0 == x.l0 && z.l1 == x.l1 && z.l2 == x.l2 && z.l3 == x.l3

/-- `uint256/v1/arithmetic.gno:37` -/
def Limbs4.addOverflow (x y : Limbs4) : Limbs4 × Bool :=
  let (z0, c) := bitsAdd64 x.l0 y.l0 0
  let (z1, c) := bitsAdd64 x.l1 y.l1 c
  let (z2, c) := bitsAdd64 x.l2 y.l2 c
  let (z3, c) := bitsAdd64 x.l3 y.l3 c
  (⟨z0, z1, z2, z3⟩, c != 0)

/-- `uint256/v1/arithmetic.gno:19` -/
def Limbs4.add (x y : Limbs4) : Limbs4 := (Limbs4.addOverflow x y).1

/-- `uint256/v1/arithmetic.gno:72` -/
def Limbs4.subOverflow (x y : Limbs4) : Limbs4 × Bool :=
  let (z0, c) := bitsSub64 x.l0 y.l0 0
  let (z1, c) := bitsSub64 x.l1 y.l1 c
  let (z2, c) := bitsSub64 x.l2 y.l2 c
  let (z3, c) := bitsSub64 x.l3 y.l3 c
  (⟨z0, z1, z2, z3⟩, c != 0)

/-- `uint256/v1/arithmetic.gno:54` -/
def Limbs4.sub (x y : Limbs4) : Limbs4 := (Limbs4.subOverflow x y).1

/-- `uint256/v1/cmp.gno:61` -/
def Limbs4.lt (z x : Limbs4) : Bool := (Limbs4.subOverflow z x).2
def Limbs4.gt (z x : Limbs4) : Bool := Limbs4.lt x z
def Limbs4.lte (z x : Limbs4) : Bool := !(Limbs4.lt x z)
def Limbs4.gte (z x : Limbs4) : Bool := !(Limbs4.lt z x)

/-- Exact 4x4->8-limb 512-bit schoolbook multiply (`int256/v1/int256.gno:440`,
    equivalent to `uint256/v1/arithmetic.gno:357`). -/
def Limbs4.umul (x y : Limbs4) : Limbs8 :=
  let (c, r0)      := bitsMul64 x.l0 y.l0
  let (c, res1)    := umulHop c x.l1 y.l0
  let (c, res2)    := umulHop c x.l2 y.l0
  let (carry4, res3) := umulHop c x.l3 y.l0

  let (c, r1)      := umulHop res1 x.l0 y.l1
  let (c, res2)    := umulStep res2 x.l1 y.l1 c
  let (c, res3)    := umulStep res3 x.l2 y.l1 c
  let (carry5, res4) := umulStep carry4 x.l3 y.l1 c

  let (c, r2)      := umulHop res2 x.l0 y.l2
  let (c, res3)    := umulStep res3 x.l1 y.l2 c
  let (c, res4)    := umulStep res4 x.l2 y.l2 c
  let (carry6, res5) := umulStep carry5 x.l3 y.l2 c

  let (c, r3)      := umulHop res3 x.l0 y.l3
  let (c, r4)      := umulStep res4 x.l1 y.l3 c
  let (c, r5)      := umulStep res5 x.l2 y.l3 c
  let (r7, r6)     := umulStep carry6 x.l3 y.l3 c
  ⟨r0, r1, r2, r3, r4, r5, r6, r7⟩

/-- `uint256/v1/arithmetic.gno:100` (low 256 bits of `x * y`). -/
def Limbs4.mul (x y : Limbs4) : Limbs4 :=
  let (c, r0)   := bitsMul64 x.l0 y.l0
  let (c, res1) := umulHop c x.l1 y.l0
  let (c, res2) := umulHop c x.l2 y.l0
  let res3      := x.l3 * y.l0 + c

  let (c, r1)   := umulHop res1 x.l0 y.l1
  let (c, res2) := umulStep res2 x.l1 y.l1 c
  let res3      := res3 + x.l2 * y.l1 + c

  let (c, r2)   := umulHop res2 x.l0 y.l2
  let res3      := res3 + x.l1 * y.l2 + c

  let r3        := res3 + x.l0 * y.l3
  ⟨r0, r1, r2, r3⟩

/-- `uint256/v1/arithmetic.gno:133` -/
def Limbs4.mulOverflow (x y : Limbs4) : Limbs4 × Bool :=
  let p := Limbs4.umul x y
  (p.lo, (p.w4 ||| p.w5 ||| p.w6 ||| p.w7) != 0)

/-- `uint256/v1/fullmath.gno:49-55` early hi-word overflow predicate `denominator <= hi`. -/
def Limbs4.mulDivHiOverflow (a b denominator : Limbs4) : Bool :=
  let p := Limbs4.umul a b
  Limbs4.lte denominator p.hi

/-- `uint256/v1/bitwise.gno:104-155` for `n = 96` (`lsh64` followed by 32-bit cross-limb shift). -/
def Limbs4.lsh96 (x : Limbs4) : Limbs4 :=
  -- lsh64(x) = ⟨0, x.l0, x.l1, x.l2⟩, then shift left by 32 bits across limbs
  let b := x.l0 >>> 32
  let z1 := x.l0 <<< 32
  let a := x.l1 >>> 32
  let z2 := (x.l1 <<< 32) ||| b
  let z3 := (x.l2 <<< 32) ||| a
  ⟨0, z1, z2, z3⟩

/-- `uint256/v1/conversion.gno` `Uint64WithOverflow` -/
def Limbs4.uint64WithOverflow (x : Limbs4) : UInt64 × Bool :=
  (x.l0, (x.l1 ||| x.l2 ||| x.l3) != 0)

-- ---- Unsigned `[4]uint64` refinement theorems ----

private theorem u64_or_zero_iff (a b : UInt64) : (a ||| b) = 0 ↔ a = 0 ∧ b = 0 := by
  constructor
  · intro h
    have hv : a.toBitVec ||| b.toBitVec = 0#64 := congrArg UInt64.toBitVec h
    have ha : a.toBitVec = 0#64 := by
      apply BitVec.eq_of_getLsbD_eq; intro i
      have hi := congrFun (congrArg BitVec.getLsbD hv) i
      simp at hi ⊢; intro _; exact hi.1
    have hb : b.toBitVec = 0#64 := by
      apply BitVec.eq_of_getLsbD_eq; intro i
      have hi := congrFun (congrArg BitVec.getLsbD hv) i
      simp at hi ⊢; intro _; exact hi.2
    exact ⟨UInt64.eq_of_toBitVec_eq ha, UInt64.eq_of_toBitVec_eq hb⟩
  · rintro ⟨rfl, rfl⟩; decide

theorem limbs_zero_refines : Limbs4.zero.toU256 = U256.zero := by decide

theorem limbs_newUint_refines (v : UInt64) :
    (Limbs4.newUint v).toU256 = U256.newUint v := by
  apply BitVec.eq_of_toNat_eq
  have hv : v.toNat < 2^64 := v.toBitVec.isLt
  simp only [Limbs4.newUint, Limbs4.toU256_toNat, Limbs4.toNat, U256.newUint,
    BitVec.toNat_ofNat]
  have h0 : (0 : UInt64).toNat = 0 := rfl
  simp only [h0]; omega

theorem limbs_isZero_refines (a : Limbs4) :
    a.isZero = a.toU256.isZero := by
  simp only [Limbs4.isZero, U256.isZero]
  by_cases hz : a.l0 = 0 ∧ a.l1 = 0 ∧ a.l2 = 0 ∧ a.l3 = 0
  · rcases hz with ⟨h0, h1, h2, h3⟩
    have ha : a.toU256 = 0#256 := by
      apply BitVec.eq_of_toNat_eq
      rw [Limbs4.toU256_toNat]
      simp [Limbs4.toNat, h0, h1, h2, h3]
    simp [h0, h1, h2, h3, ha]
  · have hne_or : (a.l0 ||| a.l1 ||| a.l2 ||| a.l3 == 0) = false := by
      rw [beq_eq_false_iff_ne]
      intro h
      rw [u64_or_zero_iff, u64_or_zero_iff, u64_or_zero_iff] at h
      exact hz ⟨h.1.1.1, h.1.1.2, h.1.2, h.2⟩
    have hne_bv : (a.toU256 == 0#256) = false := by
      rw [beq_eq_false_iff_ne]
      intro h
      have hnat : a.toNat = 0 := by
        have := congrArg BitVec.toNat h
        rw [Limbs4.toU256_toNat] at this
        simpa using this
      simp only [Limbs4.toNat] at hnat
      have h0 : a.l0 = 0 := u64_eq_zero_of_toNat _ (by omega)
      have h1 : a.l1 = 0 := u64_eq_zero_of_toNat _ (by omega)
      have h2 : a.l2 = 0 := u64_eq_zero_of_toNat _ (by omega)
      have h3 : a.l3 = 0 := u64_eq_zero_of_toNat _ (by omega)
      exact hz ⟨h0, h1, h2, h3⟩
    rw [hne_or, hne_bv]

theorem limbs_eq_refines (a b : Limbs4) :
    a.eq b = a.toU256.eq b.toU256 := by
  by_cases h : a = b
  · subst h; simp [Limbs4.eq, U256.eq]
  · have hne_bv : a.toU256 ≠ b.toU256 := by
      intro heq
      have := congrArg Limbs4.ofU256 heq
      rw [Limbs4.ofU256_toU256, Limbs4.ofU256_toU256] at this
      exact h this
    have hne_limbs : a.eq b = false := by
      cases a with | mk a0 a1 a2 a3 =>
      cases b with | mk b0 b1 b2 b3 =>
      simp only [Limbs4.eq]
      by_cases h0 : a0 = b0
      · by_cases h1 : a1 = b1
        · by_cases h2 : a2 = b2
          · by_cases h3 : a3 = b3
            · exact absurd (by subst h0; subst h1; subst h2; subst h3; rfl) h
            · simp [h0, h1, h2, h3]
          · simp [h0, h1, h2]
        · simp [h0, h1]
      · simp [h0]
    simp [hne_limbs, U256.eq, hne_bv]

theorem limbs_addOverflow_refines (x y : Limbs4) :
    let (z, ovf) := Limbs4.addOverflow x y
    (z.toU256, ovf) = U256.addOverflow x.toU256 y.toU256 := by
  have h0 := bitsAdd64_spec x.l0 y.l0 0 (by decide)
  rcases ha0 : bitsAdd64 x.l0 y.l0 0 with ⟨z0, c0⟩
  rw [ha0] at h0
  have h1 := bitsAdd64_spec x.l1 y.l1 c0 h0.1
  rcases ha1 : bitsAdd64 x.l1 y.l1 c0 with ⟨z1, c1⟩
  rw [ha1] at h1
  have h2 := bitsAdd64_spec x.l2 y.l2 c1 h1.1
  rcases ha2 : bitsAdd64 x.l2 y.l2 c1 with ⟨z2, c2⟩
  rw [ha2] at h2
  have h3 := bitsAdd64_spec x.l3 y.l3 c2 h2.1
  rcases ha3 : bitsAdd64 x.l3 y.l3 c2 with ⟨z3, c3⟩
  rw [ha3] at h3
  have hz_lt := (Limbs4.mk z0 z1 z2 z3).toNat_lt
  have hsum : (Limbs4.mk z0 z1 z2 z3).toNat + c3.toNat * 2^256 = x.toNat + y.toNat := by
    simp only [Limbs4.toNat]
    have hz0 : (0 : UInt64).toNat = 0 := rfl
    omega
  simp only [Limbs4.addOverflow, ha0, ha1, ha2, ha3, U256.addOverflow]
  refine Prod.ext ?_ ?_
  · apply BitVec.eq_of_toNat_eq
    rw [Limbs4.toU256_toNat, BitVec.toNat_add, Limbs4.toU256_toNat, Limbs4.toU256_toNat]
    have : c3.toNat = 0 ∨ c3.toNat = 1 := by omega
    rcases this with hc | hc <;> omega
  · have hc01 : c3.toNat = 0 ∨ c3.toNat = 1 := by omega
    rw [Limbs4.toU256_toNat, Limbs4.toU256_toNat]
    rcases hc01 with hc | hc
    · have hcz : c3 = 0 := UInt64.eq_of_toBitVec_eq (BitVec.eq_of_toNat_eq (by simpa using hc))
      have hlt : ¬(x.toNat + y.toNat ≥ 2^256) := by omega
      simp [hcz, hlt]
    · have hco : c3 = 1 := UInt64.eq_of_toBitVec_eq (BitVec.eq_of_toNat_eq (by simpa using hc))
      have hge : x.toNat + y.toNat ≥ 2^256 := by omega
      simp [hco, hge]

theorem limbs_add_refines (x y : Limbs4) :
    (Limbs4.add x y).toU256 = U256.add x.toU256 y.toU256 := by
  have h := congrArg Prod.fst (limbs_addOverflow_refines x y)
  exact h

theorem limbs_subOverflow_refines (x y : Limbs4) :
    let (z, und) := Limbs4.subOverflow x y
    (z.toU256, und) = (U256.sub x.toU256 y.toU256, decide (x.toU256.toNat < y.toU256.toNat)) := by
  have h0 := bitsSub64_spec x.l0 y.l0 0 (by decide)
  rcases hs0 : bitsSub64 x.l0 y.l0 0 with ⟨z0, b0⟩
  rw [hs0] at h0
  have h1 := bitsSub64_spec x.l1 y.l1 b0 h0.1
  rcases hs1 : bitsSub64 x.l1 y.l1 b0 with ⟨z1, b1⟩
  rw [hs1] at h1
  have h2 := bitsSub64_spec x.l2 y.l2 b1 h1.1
  rcases hs2 : bitsSub64 x.l2 y.l2 b1 with ⟨z2, b2⟩
  rw [hs2] at h2
  have h3 := bitsSub64_spec x.l3 y.l3 b2 h2.1
  rcases hs3 : bitsSub64 x.l3 y.l3 b2 with ⟨z3, b3⟩
  rw [hs3] at h3
  have hz_lt := (Limbs4.mk z0 z1 z2 z3).toNat_lt
  have hx_lt := x.toNat_lt
  have hy_lt := y.toNat_lt
  have hdiff : (Limbs4.mk z0 z1 z2 z3).toNat + y.toNat = x.toNat + b3.toNat * 2^256 := by
    simp only [Limbs4.toNat]
    have hz0 : (0 : UInt64).toNat = 0 := rfl
    omega
  simp only [Limbs4.subOverflow, hs0, hs1, hs2, hs3, U256.sub]
  refine Prod.ext ?_ ?_
  · apply BitVec.eq_of_toNat_eq
    rw [Limbs4.toU256_toNat, BitVec.toNat_sub, Limbs4.toU256_toNat, Limbs4.toU256_toNat]
    have : b3.toNat = 0 ∨ b3.toNat = 1 := by omega
    rcases this with hb | hb <;> omega
  · have hb01 : b3.toNat = 0 ∨ b3.toNat = 1 := by omega
    rw [Limbs4.toU256_toNat, Limbs4.toU256_toNat]
    rcases hb01 with hb | hb
    · have hbz : b3 = 0 := UInt64.eq_of_toBitVec_eq (BitVec.eq_of_toNat_eq (by simpa using hb))
      have hge : ¬(x.toNat < y.toNat) := by omega
      simp [hbz, hge]
    · have hbo : b3 = 1 := UInt64.eq_of_toBitVec_eq (BitVec.eq_of_toNat_eq (by simpa using hb))
      have hlt : x.toNat < y.toNat := by omega
      simp [hbo, hlt]

theorem limbs_sub_refines (x y : Limbs4) :
    (Limbs4.sub x y).toU256 = U256.sub x.toU256 y.toU256 := by
  have h := congrArg Prod.fst (limbs_subOverflow_refines x y)
  exact h

theorem limbs_lt_refines (z x : Limbs4) :
    z.lt x = z.toU256.lt x.toU256 := by
  have h := congrArg Prod.snd (limbs_subOverflow_refines z x)
  exact h

theorem limbs_gt_refines (z x : Limbs4) : z.gt x = z.toU256.gt x.toU256 :=
  limbs_lt_refines x z

theorem limbs_lte_refines (z x : Limbs4) : z.lte x = z.toU256.lte x.toU256 := by
  simp only [Limbs4.lte, limbs_lt_refines, U256.lte, U256.lt, BitVec.lt_def, BitVec.le_def]
  by_cases h : z.toU256.toNat ≤ x.toU256.toNat
  · have h2 : ¬(x.toU256.toNat < z.toU256.toNat) := by omega
    simp [h, h2]
  · have h2 : x.toU256.toNat < z.toU256.toNat := by omega
    simp [h, h2]

theorem limbs_gte_refines (z x : Limbs4) : z.gte x = z.toU256.gte x.toU256 :=
  limbs_lte_refines x z

/-- **Full 512-bit exactness of GnoSwap's 4×4→8-limb `umul` multiply.** -/
theorem limbs_umul_exact (x y : Limbs4) :
    (Limbs4.umul x y).toNat = x.toNat * y.toNat := by
  have e00 := bitsMul64_spec x.l0 y.l0
  rcases h00 : bitsMul64 x.l0 y.l0 with ⟨c00, r0⟩; rw [h00] at e00
  have e10 := umulHop_spec c00 x.l1 y.l0
  rcases h10 : umulHop c00 x.l1 y.l0 with ⟨c10, res1_0⟩; rw [h10] at e10
  have e20 := umulHop_spec c10 x.l2 y.l0
  rcases h20 : umulHop c10 x.l2 y.l0 with ⟨c20, res2_0⟩; rw [h20] at e20
  have e30 := umulHop_spec c20 x.l3 y.l0
  rcases h30 : umulHop c20 x.l3 y.l0 with ⟨carry4, res3_0⟩; rw [h30] at e30

  have e01 := umulHop_spec res1_0 x.l0 y.l1
  rcases h01 : umulHop res1_0 x.l0 y.l1 with ⟨c01, r1⟩; rw [h01] at e01
  have e11 := umulStep_spec res2_0 x.l1 y.l1 c01
  rcases h11 : umulStep res2_0 x.l1 y.l1 c01 with ⟨c11, res2_1⟩; rw [h11] at e11
  have e21 := umulStep_spec res3_0 x.l2 y.l1 c11
  rcases h21 : umulStep res3_0 x.l2 y.l1 c11 with ⟨c21, res3_1⟩; rw [h21] at e21
  have e31 := umulStep_spec carry4 x.l3 y.l1 c21
  rcases h31 : umulStep carry4 x.l3 y.l1 c21 with ⟨carry5, res4_1⟩; rw [h31] at e31

  have e02 := umulHop_spec res2_1 x.l0 y.l2
  rcases h02 : umulHop res2_1 x.l0 y.l2 with ⟨c02, r2⟩; rw [h02] at e02
  have e12 := umulStep_spec res3_1 x.l1 y.l2 c02
  rcases h12 : umulStep res3_1 x.l1 y.l2 c02 with ⟨c12, res3_2⟩; rw [h12] at e12
  have e22 := umulStep_spec res4_1 x.l2 y.l2 c12
  rcases h22 : umulStep res4_1 x.l2 y.l2 c12 with ⟨c22, res4_2⟩; rw [h22] at e22
  have e32 := umulStep_spec carry5 x.l3 y.l2 c22
  rcases h32 : umulStep carry5 x.l3 y.l2 c22 with ⟨carry6, res5_2⟩; rw [h32] at e32

  have e03 := umulHop_spec res3_2 x.l0 y.l3
  rcases h03 : umulHop res3_2 x.l0 y.l3 with ⟨c03, r3⟩; rw [h03] at e03
  have e13 := umulStep_spec res4_2 x.l1 y.l3 c03
  rcases h13 : umulStep res4_2 x.l1 y.l3 c03 with ⟨c13, r4⟩; rw [h13] at e13
  have e23 := umulStep_spec res5_2 x.l2 y.l3 c13
  rcases h23 : umulStep res5_2 x.l2 y.l3 c13 with ⟨c23, r5⟩; rw [h23] at e23
  have e33 := umulStep_spec carry6 x.l3 y.l3 c23
  rcases h33 : umulStep carry6 x.l3 y.l3 c23 with ⟨r7, r6⟩; rw [h33] at e33

  -- Combine row by row (each step is linear in 4 variables -> instant).
  have hrow0 : r0.toNat + res1_0.toNat * 2^64 + res2_0.toNat * 2^128 +
      res3_0.toNat * 2^192 + carry4.toNat * 2^256 =
      x.toNat * y.l0.toNat := by
    simp only [Limbs4.toNat]
    rw [Nat.add_mul, Nat.add_mul, Nat.add_mul]
    have hm1 : x.l1.toNat * 2^64 * y.l0.toNat = (x.l1.toNat * y.l0.toNat) * 2^64 := by
      rw [Nat.mul_right_comm]
    have hm2 : x.l2.toNat * 2^128 * y.l0.toNat = (x.l2.toNat * y.l0.toNat) * 2^128 := by
      rw [Nat.mul_right_comm]
    have hm3 : x.l3.toNat * 2^192 * y.l0.toNat = (x.l3.toNat * y.l0.toNat) * 2^192 := by
      rw [Nat.mul_right_comm]
    rw [hm1, hm2, hm3]
    omega
  have hrow1 : r1.toNat + res2_1.toNat * 2^64 + res3_1.toNat * 2^128 +
      res4_1.toNat * 2^192 + carry5.toNat * 2^256 =
      (res1_0.toNat + res2_0.toNat * 2^64 + res3_0.toNat * 2^128 + carry4.toNat * 2^192) +
      x.toNat * y.l1.toNat := by
    simp only [Limbs4.toNat]
    rw [Nat.add_mul, Nat.add_mul, Nat.add_mul]
    rw [Nat.mul_right_comm x.l1.toNat (2^64), Nat.mul_right_comm x.l2.toNat (2^128),
      Nat.mul_right_comm x.l3.toNat (2^192)]
    omega
  have hrow2 : r2.toNat + res3_2.toNat * 2^64 + res4_2.toNat * 2^128 +
      res5_2.toNat * 2^192 + carry6.toNat * 2^256 =
      (res2_1.toNat + res3_1.toNat * 2^64 + res4_1.toNat * 2^128 + carry5.toNat * 2^192) +
      x.toNat * y.l2.toNat := by
    simp only [Limbs4.toNat]
    rw [Nat.add_mul, Nat.add_mul, Nat.add_mul]
    rw [Nat.mul_right_comm x.l1.toNat (2^64), Nat.mul_right_comm x.l2.toNat (2^128),
      Nat.mul_right_comm x.l3.toNat (2^192)]
    omega
  have hrow3 : r3.toNat + r4.toNat * 2^64 + r5.toNat * 2^128 +
      r6.toNat * 2^192 + r7.toNat * 2^256 =
      (res3_2.toNat + res4_2.toNat * 2^64 + res5_2.toNat * 2^128 + carry6.toNat * 2^192) +
      x.toNat * y.l3.toNat := by
    simp only [Limbs4.toNat]
    rw [Nat.add_mul, Nat.add_mul, Nat.add_mul]
    rw [Nat.mul_right_comm x.l1.toNat (2^64), Nat.mul_right_comm x.l2.toNat (2^128),
      Nat.mul_right_comm x.l3.toNat (2^192)]
    omega
  have hxy : x.toNat * y.toNat =
      x.toNat * y.l0.toNat +
      (x.toNat * y.l1.toNat) * 2^64 +
      (x.toNat * y.l2.toNat) * 2^128 +
      (x.toNat * y.l3.toNat) * 2^192 := by
    rw [show y.toNat = y.l0.toNat + y.l1.toNat * 2^64 + y.l2.toNat * 2^128 + y.l3.toNat * 2^192 from rfl]
    rw [Nat.mul_add, Nat.mul_add, Nat.mul_add, Nat.mul_assoc, Nat.mul_assoc, Nat.mul_assoc]
  simp only [Limbs4.umul, h00, h10, h20, h30, h01, h11, h21, h31, h02, h12, h22, h32,
    h03, h13, h23, h33, Limbs8.toNat]
  clear e00 e10 e20 e30 e01 e11 e21 e31 e02 e12 e22 e32 e03 e13 e23 e33
    h00 h10 h20 h30 h01 h11 h21 h31 h02 h12 h22 h32 h03 h13 h23 h33
  rw [hxy]
  have hp192 : ∀ a b c d e : Nat,
      (a + b * 2^64 + c * 2^128 + d * 2^192 + e * 2^256) * 2^192 =
      a * 2^192 + b * 2^256 + c * 2^320 + d * 2^384 + e * 2^448 := by
    intro a b c d e
    simp only [Nat.add_mul, Nat.mul_assoc, ← Nat.pow_add]
  have hp128 : ∀ a b c d e : Nat,
      (a + b * 2^64 + c * 2^128 + d * 2^192 + e * 2^256) * 2^128 =
      a * 2^128 + b * 2^192 + c * 2^256 + d * 2^320 + e * 2^384 := by
    intro a b c d e
    simp only [Nat.add_mul, Nat.mul_assoc, ← Nat.pow_add]
  have hp64 : ∀ a b c d e : Nat,
      (a + b * 2^64 + c * 2^128 + d * 2^192 + e * 2^256) * 2^64 =
      a * 2^64 + b * 2^128 + c * 2^192 + d * 2^256 + e * 2^320 := by
    intro a b c d e
    simp only [Nat.add_mul, Nat.mul_assoc, ← Nat.pow_add]
  have hm3 : (res3_2.toNat + res4_2.toNat * 2^64 + res5_2.toNat * 2^128 + carry6.toNat * 2^192) * 2^192 =
      res3_2.toNat * 2^192 + res4_2.toNat * 2^256 + res5_2.toNat * 2^320 + carry6.toNat * 2^384 := by
    simp only [Nat.add_mul, Nat.mul_assoc, ← Nat.pow_add]
  have hm2 : (res2_1.toNat + res3_1.toNat * 2^64 + res4_1.toNat * 2^128 + carry5.toNat * 2^192) * 2^128 =
      res2_1.toNat * 2^128 + res3_1.toNat * 2^192 + res4_1.toNat * 2^256 + carry5.toNat * 2^320 := by
    simp only [Nat.add_mul, Nat.mul_assoc, ← Nat.pow_add]
  have hm1 : (res1_0.toNat + res2_0.toNat * 2^64 + res3_0.toNat * 2^128 + carry4.toNat * 2^192) * 2^64 =
      res1_0.toNat * 2^64 + res2_0.toNat * 2^128 + res3_0.toNat * 2^192 + carry4.toNat * 2^256 := by
    simp only [Nat.add_mul, Nat.mul_assoc, ← Nat.pow_add]
  calc
    r0.toNat + r1.toNat * 2^64 + r2.toNat * 2^128 + r3.toNat * 2^192 +
        r4.toNat * 2^256 + r5.toNat * 2^320 + r6.toNat * 2^384 + r7.toNat * 2^448
      = r0.toNat + r1.toNat * 2^64 + r2.toNat * 2^128 +
        (r3.toNat + r4.toNat * 2^64 + r5.toNat * 2^128 + r6.toNat * 2^192 + r7.toNat * 2^256) * 2^192 := by
        rw [hp192]; simp only [Nat.add_assoc]
    _ = r0.toNat + r1.toNat * 2^64 + r2.toNat * 2^128 +
        (res3_2.toNat + res4_2.toNat * 2^64 + res5_2.toNat * 2^128 + carry6.toNat * 2^192) * 2^192 +
        (x.toNat * y.l3.toNat) * 2^192 := by
        rw [hrow3, Nat.add_mul]; simp only [Nat.add_assoc]
    _ = r0.toNat + r1.toNat * 2^64 +
        (r2.toNat + res3_2.toNat * 2^64 + res4_2.toNat * 2^128 + res5_2.toNat * 2^192 + carry6.toNat * 2^256) * 2^128 +
        (x.toNat * y.l3.toNat) * 2^192 := by
        rw [hm3, hp128]; simp only [Nat.add_assoc]
    _ = r0.toNat + r1.toNat * 2^64 +
        (res2_1.toNat + res3_1.toNat * 2^64 + res4_1.toNat * 2^128 + carry5.toNat * 2^192) * 2^128 +
        (x.toNat * y.l2.toNat) * 2^128 + (x.toNat * y.l3.toNat) * 2^192 := by
        rw [hrow2, Nat.add_mul]; simp only [Nat.add_assoc]
    _ = r0.toNat +
        (r1.toNat + res2_1.toNat * 2^64 + res3_1.toNat * 2^128 + res4_1.toNat * 2^192 + carry5.toNat * 2^256) * 2^64 +
        (x.toNat * y.l2.toNat) * 2^128 + (x.toNat * y.l3.toNat) * 2^192 := by
        rw [hm2, hp64]; simp only [Nat.add_assoc]
    _ = r0.toNat +
        (res1_0.toNat + res2_0.toNat * 2^64 + res3_0.toNat * 2^128 + carry4.toNat * 2^192) * 2^64 +
        (x.toNat * y.l1.toNat) * 2^64 + (x.toNat * y.l2.toNat) * 2^128 + (x.toNat * y.l3.toNat) * 2^192 := by
        rw [hrow1, Nat.add_mul]; simp only [Nat.add_assoc]
    _ = (r0.toNat + res1_0.toNat * 2^64 + res2_0.toNat * 2^128 + res3_0.toNat * 2^192 + carry4.toNat * 2^256) +
        (x.toNat * y.l1.toNat) * 2^64 + (x.toNat * y.l2.toNat) * 2^128 + (x.toNat * y.l3.toNat) * 2^192 := by
        rw [hm1]; simp only [Nat.add_assoc]
    _ = x.toNat * y.l0.toNat + (x.toNat * y.l1.toNat) * 2^64 +
        (x.toNat * y.l2.toNat) * 2^128 + (x.toNat * y.l3.toNat) * 2^192 := by rw [hrow0]

theorem limbs_mulOverflow_refines (x y : Limbs4) :
    let (z, ovf) := Limbs4.mulOverflow x y
    (z.toU256, ovf) = U256.mulOverflow x.toU256 y.toU256 := by
  let p := Limbs4.umul x y
  have hum : p.toNat = x.toNat * y.toNat := limbs_umul_exact x y
  have hsplit := p.toNat_eq_lo_hi
  have hlo_lt := p.lo.toNat_lt
  have hmul_eq : x.toNat * y.toNat = p.lo.toNat + p.hi.toNat * 2^256 := by rw [← hum, hsplit]
  simp only [Limbs4.mulOverflow, U256.mulOverflow]
  refine Prod.ext ?_ ?_
  · apply BitVec.eq_of_toNat_eq
    rw [Limbs4.toU256_toNat, BitVec.toNat_mul, Limbs4.toU256_toNat, Limbs4.toU256_toNat]
    change p.lo.toNat = (x.toNat * y.toNat) % 2^256
    rw [hmul_eq, Nat.add_mul_mod_self_right, Nat.mod_eq_of_lt hlo_lt]
  · rw [Limbs4.toU256_toNat, Limbs4.toU256_toNat]
    change ((p.w4 ||| p.w5 ||| p.w6 ||| p.w7) != 0) = decide (x.toNat * y.toNat ≥ 2^256)
    by_cases hhi0 : p.hi.toNat = 0
    · have hhi_parts : p.w4.toNat + p.w5.toNat * 2^64 + p.w6.toNat * 2^128 + p.w7.toNat * 2^192 = 0 := hhi0
      have hz0 : (0 : UInt64).toBitVec.toNat = 0 := rfl
      have h4 : p.w4 = 0 := UInt64.eq_of_toBitVec_eq (BitVec.eq_of_toNat_eq (by rw [hz0]; change p.w4.toNat = 0; omega))
      have h5 : p.w5 = 0 := UInt64.eq_of_toBitVec_eq (BitVec.eq_of_toNat_eq (by rw [hz0]; change p.w5.toNat = 0; omega))
      have h6 : p.w6 = 0 := UInt64.eq_of_toBitVec_eq (BitVec.eq_of_toNat_eq (by rw [hz0]; change p.w6.toNat = 0; omega))
      have h7 : p.w7 = 0 := UInt64.eq_of_toBitVec_eq (BitVec.eq_of_toNat_eq (by rw [hz0]; change p.w7.toNat = 0; omega))
      have hlt : ¬(x.toNat * y.toNat ≥ 2^256) := by omega
      simp [h4, h5, h6, h7, hlt]
    · have hne : (p.w4 ||| p.w5 ||| p.w6 ||| p.w7 != 0) = true := by
        simp only [bne_iff_ne, ne_eq]
        intro h
        rw [u64_or_zero_iff, u64_or_zero_iff, u64_or_zero_iff] at h
        rcases h with ⟨⟨⟨h4, h5⟩, h6⟩, h7⟩
        apply hhi0
        simp [Limbs8.hi, Limbs4.toNat, h4, h5, h6, h7]
      have hge : x.toNat * y.toNat ≥ 2^256 := by omega
      simp [hne, hge]

/-- **Exact soundness of `fullmath.gno:52`'s hi-limb overflow guard**:
    `denominator.Lte(&hi)` holds iff `floor((a * b) / denominator) >= 2^256`. -/
theorem limbs_mulDiv_hiOverflow_iff (a b d : Limbs4) (hd : d.toNat > 0) :
    Limbs4.mulDivHiOverflow a b d = true ↔ (a.toNat * b.toNat) / d.toNat ≥ 2^256 := by
  let p := Limbs4.umul a b
  have hum : p.toNat = a.toNat * b.toNat := limbs_umul_exact a b
  have hsplit := p.toNat_eq_lo_hi
  have hlo_lt := p.lo.toNat_lt
  have hmul_eq : a.toNat * b.toNat = p.lo.toNat + p.hi.toNat * 2^256 := by rw [← hum, hsplit]
  change (d.lte p.hi) = true ↔ (a.toNat * b.toNat) / d.toNat ≥ 2^256
  simp only [limbs_lte_refines, U256.lte, BitVec.le_def, Limbs4.toU256_toNat, decide_eq_true_eq]
  constructor
  · intro hle
    have hmul : d.toNat * 2^256 ≤ p.hi.toNat * 2^256 := Nat.mul_le_mul_right (2^256) hle
    have hge : d.toNat * 2^256 ≤ a.toNat * b.toNat := by omega
    exact (Nat.le_div_iff_mul_le hd).mpr (by rw [Nat.mul_comm]; exact hge)
  · intro hge
    have hmul : 2^256 * d.toNat ≤ a.toNat * b.toNat := (Nat.le_div_iff_mul_le hd).mp hge
    exact Decidable.byContradiction fun hlt => by
      have h1 : p.hi.toNat + 1 ≤ d.toNat := by omega
      have h2 : (p.hi.toNat + 1) * 2^256 ≤ d.toNat * 2^256 := Nat.mul_le_mul_right (2^256) h1
      omega

/-- Exact low-256-bit refinement of `uint256/v1/arithmetic.gno:100`'s `Mul`. -/
theorem limbs_mul_refines (x y : Limbs4) :
    (Limbs4.mul x y).toU256 = U256.mul x.toU256 y.toU256 := by
  have e00 := bitsMul64_spec x.l0 y.l0
  rcases h00 : bitsMul64 x.l0 y.l0 with ⟨c00, r0⟩; rw [h00] at e00
  have e10 := umulHop_spec c00 x.l1 y.l0
  rcases h10 : umulHop c00 x.l1 y.l0 with ⟨c10, res1_0⟩; rw [h10] at e10
  have e20 := umulHop_spec c10 x.l2 y.l0
  rcases h20 : umulHop c10 x.l2 y.l0 with ⟨c20, res2_0⟩; rw [h20] at e20

  have e01 := umulHop_spec res1_0 x.l0 y.l1
  rcases h01 : umulHop res1_0 x.l0 y.l1 with ⟨c01, r1⟩; rw [h01] at e01
  have e11 := umulStep_spec res2_0 x.l1 y.l1 c01
  rcases h11 : umulStep res2_0 x.l1 y.l1 c01 with ⟨c11, res2_1⟩; rw [h11] at e11

  have e02 := umulHop_spec res2_1 x.l0 y.l2
  rcases h02 : umulHop res2_1 x.l0 y.l2 with ⟨c02, r2⟩; rw [h02] at e02

  apply BitVec.eq_of_toNat_eq
  rw [Limbs4.toU256_toNat, U256.mul, BitVec.toNat_mul, Limbs4.toU256_toNat, Limbs4.toU256_toNat]
  simp only [Limbs4.mul, h00, h10, h20, h01, h11, h02, Limbs4.toNat]
  have hr3 : (x.l3 * y.l0 + c20 + x.l2 * y.l1 + c11 + x.l1 * y.l2 + c02 + x.l0 * y.l3).toNat =
      (x.l3.toNat * y.l0.toNat + c20.toNat + x.l2.toNat * y.l1.toNat + c11.toNat +
       x.l1.toNat * y.l2.toNat + c02.toNat + x.l0.toNat * y.l3.toNat) % 2^64 := by
    simp only [UInt64.toNat, UInt64.toBitVec_add, UInt64.toBitVec_mul,
      BitVec.toNat_add, BitVec.toNat_mul, Nat.add_mod_mod, Nat.mod_add_mod]
  rw [hr3]
  have hlow_sum :
      r0.toNat + r1.toNat * 2^64 + r2.toNat * 2^128 +
        (x.l3.toNat * y.l0.toNat + c20.toNat + x.l2.toNat * y.l1.toNat + c11.toNat +
         x.l1.toNat * y.l2.toNat + c02.toNat + x.l0.toNat * y.l3.toNat) * 2^192 =
      x.l0.toNat * y.l0.toNat +
      (x.l1.toNat * y.l0.toNat + x.l0.toNat * y.l1.toNat) * 2^64 +
      (x.l2.toNat * y.l0.toNat + x.l1.toNat * y.l1.toNat + x.l0.toNat * y.l2.toNat) * 2^128 +
      (x.l3.toNat * y.l0.toNat + x.l2.toNat * y.l1.toNat + x.l1.toNat * y.l2.toNat + x.l0.toNat * y.l3.toNat) * 2^192 := by
    omega
  clear e00 e10 e20 e01 e11 e02 h00 h10 h20 h01 h11 h02
  let x0 := x.l0.toNat; let x1 := x.l1.toNat; let x2 := x.l2.toNat; let x3 := x.l3.toNat
  let y0 := y.l0.toNat; let y1 := y.l1.toNat; let y2 := y.l2.toNat; let y3 := y.l3.toNat
  let s3 := x3 * y0 + c20.toNat + x2 * y1 + c11.toNat + x1 * y2 + c02.toNat + x0 * y3
  have hmod_top :
      ((x0 + x1 * 2^64 + x2 * 2^128 + x3 * 2^192) *
       (y0 + y1 * 2^64 + y2 * 2^128 + y3 * 2^192)) % 2^256 =
      (r0.toNat + r1.toNat * 2^64 + r2.toNat * 2^128 + (s3 % 2^64) * 2^192) % 2^256 := by
    have hhi : (x0 + x1 * 2^64 + x2 * 2^128 + x3 * 2^192) *
               (y0 + y1 * 2^64 + y2 * 2^128 + y3 * 2^192) =
               (r0.toNat + r1.toNat * 2^64 + r2.toNat * 2^128 + (s3 % 2^64) * 2^192) +
               ((s3 / 2^64) + x3 * y1 + x2 * y2 + x1 * y3 +
                (x3 * y2 + x2 * y3) * 2^64 + x3 * y3 * 2^128) * 2^256 := by
      have hs3 : s3 = (s3 / 2^64) * 2^64 + s3 % 2^64 := by
        have := Nat.div_add_mod s3 (2^64); rw [Nat.mul_comm] at this; exact this.symm
      have hshift : ∀ (a b c d t k : Nat),
          (a + b * 2^64 + c * 2^128 + d * 2^192) * (t * 2^k) =
          a * t * 2^k + b * t * 2^(64 + k) + c * t * 2^(128 + k) + d * t * 2^(192 + k) := by
        intro a b c d t k
        simp only [Nat.add_mul, ← Nat.mul_assoc]
        rw [Nat.mul_right_comm b (2^64) t, Nat.mul_right_comm c (2^128) t, Nat.mul_right_comm d (2^192) t]
        rw [Nat.mul_assoc (b * t), Nat.mul_assoc (c * t), Nat.mul_assoc (d * t)]
        rw [← Nat.pow_add, ← Nat.pow_add, ← Nat.pow_add]
      have hp0 : (x0 + x1 * 2^64 + x2 * 2^128 + x3 * 2^192) * y0 =
          x0 * y0 + x1 * y0 * 2^64 + x2 * y0 * 2^128 + x3 * y0 * 2^192 := by
        rw [Nat.add_mul, Nat.add_mul, Nat.add_mul,
          Nat.mul_right_comm x1 (2^64), Nat.mul_right_comm x2 (2^128), Nat.mul_right_comm x3 (2^192)]
      have hp1 := hshift x0 x1 x2 x3 y1 64
      have hp2 := hshift x0 x1 x2 x3 y2 128
      have hp3 := hshift x0 x1 x2 x3 y3 192
      have hmul_exp :
          (x0 + x1 * 2^64 + x2 * 2^128 + x3 * 2^192) *
          (y0 + y1 * 2^64 + y2 * 2^128 + y3 * 2^192) =
          (x0 * y0 +
           (x1 * y0 + x0 * y1) * 2^64 +
           (x2 * y0 + x1 * y1 + x0 * y2) * 2^128 +
           (x3 * y0 + x2 * y1 + x1 * y2 + x0 * y3) * 2^192) +
          (x3 * y1 + x2 * y2 + x1 * y3 +
           (x3 * y2 + x2 * y3) * 2^64 +
           x3 * y3 * 2^128) * 2^256 := by
        rw [Nat.mul_add, Nat.mul_add, Nat.mul_add, hp0, hp1, hp2, hp3]
        simp only [Nat.add_mul, Nat.mul_assoc, ← Nat.pow_add]
        ac_rfl
      rw [hmul_exp, ← hlow_sum]
      calc
        (r0.toNat + r1.toNat * 2^64 + r2.toNat * 2^128 + s3 * 2^192) +
            (x3 * y1 + x2 * y2 + x1 * y3 + (x3 * y2 + x2 * y3) * 2^64 + x3 * y3 * 2^128) * 2^256
          = (r0.toNat + r1.toNat * 2^64 + r2.toNat * 2^128 + ((s3 / 2^64) * 2^64 + s3 % 2^64) * 2^192) +
            (x3 * y1 + x2 * y2 + x1 * y3 + (x3 * y2 + x2 * y3) * 2^64 + x3 * y3 * 2^128) * 2^256 := by rw [← hs3]
        _ = (r0.toNat + r1.toNat * 2^64 + r2.toNat * 2^128 + (s3 % 2^64) * 2^192) +
            ((s3 / 2^64) + x3 * y1 + x2 * y2 + x1 * y3 +
             (x3 * y2 + x2 * y3) * 2^64 + x3 * y3 * 2^128) * 2^256 := by
            simp only [Nat.add_mul, Nat.mul_assoc, ← Nat.pow_add]; ac_rfl
    rw [hhi, Nat.add_mul_mod_self_right]
  have hr_lt : r0.toNat + r1.toNat * 2^64 + r2.toNat * 2^128 + (s3 % 2^64) * 2^192 < 2^256 := by
    have hr0 := r0.toBitVec.isLt
    have hr1 := r1.toBitVec.isLt
    have hr2 := r2.toBitVec.isLt
    have hm := Nat.mod_lt s3 (by omega : 0 < 2^64)
    simp only [UInt64.toNat] at hr0 hr1 hr2 ⊢
    omega
  rw [hmod_top, Nat.mod_eq_of_lt hr_lt]

private theorem nat_lor_two_pow_mul_add (a b k : Nat) (hb : b < 2^k) :
    (2^k * a) ||| b = 2^k * a + b := by
  apply Nat.eq_of_testBit_eq; intro j
  rw [Nat.testBit_or, Nat.testBit_two_pow_mul_add a hb j]
  have h0 : (2^k * a + 0).testBit j = if j < k then (0 : Nat).testBit j else a.testBit (j - k) :=
    Nat.testBit_two_pow_mul_add a (Nat.two_pow_pos k) j
  rw [Nat.add_zero] at h0; rw [h0]
  by_cases hj : j < k
  · simp [hj]
  · have hb0 : b.testBit j = false :=
      Nat.testBit_lt_two_pow (Nat.lt_of_lt_of_le hb (Nat.pow_le_pow_right (by omega) (by omega)))
    simp [hj, hb0]

private theorem u64_lsh32_or_rsh32 (hi lo : UInt64) :
    ((hi <<< 32) ||| (lo >>> 32)).toNat = (hi.toNat % 2^32) * 2^32 + lo.toNat / 2^32 := by
  have hl : (hi <<< 32).toNat = (hi.toNat % 2^32) * 2^32 := by
    have : (hi <<< 32).toNat = (hi.toNat * 2^32) % 2^64 := by
      simp [UInt64.toNat_shiftLeft, Nat.shiftLeft_eq]
    rw [this]
    have hq : hi.toNat = (hi.toNat / 2^32) * 2^32 + hi.toNat % 2^32 := by
      have := Nat.div_add_mod hi.toNat (2^32); rw [Nat.mul_comm] at this; exact this.symm
    have hm : hi.toNat % 2^32 < 2^32 := Nat.mod_lt _ (by omega)
    omega
  have hr : (lo >>> 32).toNat = lo.toNat / 2^32 := by
    simp [UInt64.toNat_shiftRight, Nat.shiftRight_eq_div_pow]
  have hlo_lt : lo.toNat < 2^64 := lo.toBitVec.isLt
  have hbr : lo.toNat / 2^32 < 2^32 := by omega
  have hor : ((hi <<< 32) ||| (lo >>> 32)).toNat = (hi <<< 32).toNat ||| (lo >>> 32).toNat := by
    exact BitVec.toNat_or (hi <<< 32).toBitVec (lo >>> 32).toBitVec
  rw [hor, hl, hr, Nat.mul_comm (hi.toNat % 2^32) (2^32),
    nat_lor_two_pow_mul_add (hi.toNat % 2^32) (lo.toNat / 2^32) 32 hbr,
    Nat.mul_comm (2^32)]

theorem limbs_lsh96_refines (x : Limbs4) :
    x.lsh96.toU256 = U256.lsh x.toU256 96 := by
  apply BitVec.eq_of_toNat_eq
  rw [Limbs4.toU256_toNat, U256.lsh, BitVec.toNat_shiftLeft, Limbs4.toU256_toNat,
    Nat.shiftLeft_eq]
  simp only [Limbs4.lsh96, Limbs4.toNat]
  have hz0 : (0 : UInt64).toNat = 0 := rfl
  have hl0 : (x.l0 <<< 32).toNat = (x.l0.toNat % 2^32) * 2^32 := by
    have : (x.l0 <<< 32).toNat = (x.l0.toNat * 2^32) % 2^64 := by
      simp [UInt64.toNat_shiftLeft, Nat.shiftLeft_eq]
    rw [this]
    have hq : x.l0.toNat = (x.l0.toNat / 2^32) * 2^32 + x.l0.toNat % 2^32 := by
      have := Nat.div_add_mod x.l0.toNat (2^32); rw [Nat.mul_comm] at this; exact this.symm
    have hm : x.l0.toNat % 2^32 < 2^32 := Nat.mod_lt _ (by omega)
    omega
  rw [hz0, hl0, u64_lsh32_or_rsh32 x.l1 x.l0, u64_lsh32_or_rsh32 x.l2 x.l1]
  have h0lt : x.l0.toNat < 2^64 := x.l0.toBitVec.isLt
  have h1lt : x.l1.toNat < 2^64 := x.l1.toBitVec.isLt
  have h2lt : x.l2.toNat < 2^64 := x.l2.toBitVec.isLt
  have h3lt : x.l3.toNat < 2^64 := x.l3.toBitVec.isLt
  have hd0 := Nat.div_add_mod x.l0.toNat (2^32)
  have hd1 := Nat.div_add_mod x.l1.toNat (2^32)
  have hd2 := Nat.div_add_mod x.l2.toNat (2^32)
  omega

theorem limbs_uint64WithOverflow_refines (x : Limbs4) :
    x.uint64WithOverflow = x.toU256.uint64WithOverflow := by
  have h0 : x.l0.toNat < 2^64 := x.l0.toBitVec.isLt
  simp only [Limbs4.uint64WithOverflow, U256.uint64WithOverflow, Limbs4.toU256_toNat]
  refine Prod.ext ?_ ?_
  · apply UInt64.eq_of_toBitVec_eq; apply BitVec.eq_of_toNat_eq
    change x.l0.toNat = (UInt64.ofNat (x.toNat % 2^64)).toNat
    rw [u64_ofNat_toNat]
    simp only [Limbs4.toNat]
    omega
  · by_cases hhi : x.l1 = 0 ∧ x.l2 = 0 ∧ x.l3 = 0
    · rcases hhi with ⟨h1, h2, h3⟩
      have hlt : ¬(x.toNat ≥ 2^64) := by simp [Limbs4.toNat, h1, h2, h3]; omega
      simp [h1, h2, h3, hlt]
    · have hne : (x.l1 ||| x.l2 ||| x.l3 != 0) = true := by
        simp only [bne_iff_ne, ne_eq]
        intro h
        rw [u64_or_zero_iff, u64_or_zero_iff] at h
        exact hhi ⟨h.1.1, h.1.2, h.2⟩
      have hge : x.toNat ≥ 2^64 := Decidable.byContradiction fun hlt => by
        simp only [Limbs4.toNat] at hlt
        have hz0 : (0 : UInt64).toBitVec.toNat = 0 := rfl
        have h1 : x.l1 = 0 := UInt64.eq_of_toBitVec_eq (BitVec.eq_of_toNat_eq (by rw [hz0]; change x.l1.toNat = 0; omega))
        have h2 : x.l2 = 0 := UInt64.eq_of_toBitVec_eq (BitVec.eq_of_toNat_eq (by rw [hz0]; change x.l2.toNat = 0; omega))
        have h3 : x.l3 = 0 := UInt64.eq_of_toBitVec_eq (BitVec.eq_of_toNat_eq (by rw [hz0]; change x.l3.toNat = 0; omega))
        exact hhi ⟨h1, h2, h3⟩
      simp [hne, hge]

-- ============================================================================
-- Exact `[4]uint64` signed two's-complement operations (`p/gnoswap/int256/v1`)
-- ============================================================================

/-- `int256/v1/int256.gno:17` -/
def Limbs4.iZero : Limbs4 := ⟨0, 0, 0, 0⟩

/-- `int256/v1/int256.gno:77` (`SetInt64` sign-extension). -/
def Limbs4.iNewInt (x : Int64) : Limbs4 :=
  if x.toInt ≥ 0 then
    ⟨x.toUInt64, 0, 0, 0⟩
  else
    ⟨x.toUInt64, 0xffffffffffffffff, 0xffffffffffffffff, 0xffffffffffffffff⟩

/-- `int256/v1/conversion.gno:247` (`FromUint256`). -/
def Limbs4.iFromUint256 (x : Limbs4) : Option Limbs4 :=
  if x.l3 > 0x7fffffffffffffff then none else some x

/-- `int256/v1/int256.gno:199` (`IsNeg`). -/
def Limbs4.iIsNeg (z : Limbs4) : Bool := (z.l3 &&& 0x8000000000000000) != 0

/-- `int256/v1/int256.gno:215` (`IsMinI256`). -/
def Limbs4.iIsMinI256 (z : Limbs4) : Bool :=
  z.l3 == 0x8000000000000000 && (z.l2 ||| z.l1 ||| z.l0) == 0

/-- `int256/v1/int256.gno:244` (`Neg`: bitwise complement + 1 carry chain). -/
def Limbs4.iNeg (x : Limbs4) : Limbs4 :=
  let (z0, c) := bitsAdd64 (~~~x.l0) 1 0
  let (z1, c) := bitsAdd64 (~~~x.l1) 0 c
  let (z2, c) := bitsAdd64 (~~~x.l2) 0 c
  let z3 := (~~~x.l3) + c
  ⟨z0, z1, z2, z3⟩

/-- `int256/v1/int256.gno:157` (`Abs`: negates negative values via `NegOverflow`). -/
def Limbs4.iAbs (z : Limbs4) : Option Limbs4 :=
  if z.iIsNeg then
    if z.iIsMinI256 then none else some z.iNeg
  else
    some z

/-- `int256/v1/int256.gno:91` (`IsInt64`). -/
def Limbs4.iIsInt64 (z : Limbs4) : Bool :=
  ((z.l1 ||| z.l2 ||| z.l3) == 0 && z.l0 ≤ 0x7fffffffffffffff) ||
  ((z.l1 &&& z.l2 &&& z.l3) == 0xffffffffffffffff && z.l0 ≥ 0x8000000000000000)

/-- `int256/v1/int256.gno:102` (`Int64`). -/
def Limbs4.iInt64 (z : Limbs4) : Option Int64 :=
  if !z.iIsInt64 then none else some z.l0.toInt64

/-- `int256/v1/int256.gno:652` (`Cmp`). -/
def Limbs4.iCmp (z x : Limbs4) : Int :=
  let zneg := z.iIsNeg
  let xneg := x.iIsNeg
  if zneg != xneg then
    if xneg then 1 else -1
  else
    let (d, und) := Limbs4.subOverflow z x
    if und then -1
    else if d.isZero then 0
    else 1

def Limbs4.iLt (z x : Limbs4) : Bool := decide (z.iCmp x < 0)
def Limbs4.iGt (z x : Limbs4) : Bool := decide (z.iCmp x > 0)

/-- `int256/v1/int256.gno:403-438` (`MulOverflow`). -/
def Limbs4.iMulOverflow (x y : Limbs4) : Limbs4 × Bool :=
  if x.isZero || y.isZero then
    (Limbs4.iZero, false)
  else
    let xNeg := x.iIsNeg
    let yNeg := y.iIsNeg
    let flipSign := xNeg != yNeg
    let xAbs := if xNeg then x.iNeg else x
    let yAbs := if yNeg then y.iNeg else y
    let p := Limbs4.umul xAbs yAbs
    let z := p.lo
    let hiNonZero := (p.w4 ||| p.w5 ||| p.w6 ||| p.w7) != 0
    let ovf :=
      if hiNonZero then true
      else if z.iIsNeg then !flipSign || !z.iIsMinI256
      else false
    let res := if flipSign then z.iNeg else z
    (res, ovf)

-- ---- Signed `[4]uint64` refinement theorems ----

private theorem u64_msb_val : (0x8000000000000000 : UInt64).toBitVec.toNat = 2^63 := by
  have : (0x8000000000000000 : UInt64).toBitVec.toNat = 9223372036854775808 := rfl; omega

private theorem u64_7f_val : (0x7fffffffffffffff : UInt64).toBitVec.toNat = 2^63 - 1 := by
  have : (0x7fffffffffffffff : UInt64).toBitVec.toNat = 9223372036854775807 := rfl; omega

private theorem u64_ff_val : (0xffffffffffffffff : UInt64).toBitVec.toNat = 2^64 - 1 := by
  have : (0xffffffffffffffff : UInt64).toBitVec.toNat = 18446744073709551615 := rfl; omega

private theorem u64_msb_iff (w : UInt64) :
    ((w &&& 0x8000000000000000) != 0) = decide (w.toNat ≥ 2^63) := by
  have hbit : ((w &&& 0x8000000000000000) != 0) = w.toBitVec.getLsbD 63 := by
    by_cases h63 : w.toBitVec.getLsbD 63 = true
    · simp only [h63, bne_iff_ne, ne_eq]
      intro hz
      have hbv := congrArg (fun u : UInt64 => u.toBitVec.getLsbD 63) hz
      rw [UInt64.toBitVec_and, BitVec.getLsbD_and, h63] at hbv
      have hm63 : (0x8000000000000000 : UInt64).toBitVec.getLsbD 63 = true := by decide
      have hz63 : (0 : UInt64).toBitVec.getLsbD 63 = false := by decide
      rw [hm63, hz63] at hbv
      exact Bool.noConfusion hbv
    · have hf : w.toBitVec.getLsbD 63 = false := by cases h : w.toBitVec.getLsbD 63 <;> simp_all
      simp only [hf, bne_eq_false_iff_eq]
      apply UInt64.eq_of_toBitVec_eq
      apply BitVec.eq_of_getLsbD_eq; intro i hi
      rw [UInt64.toBitVec_and, BitVec.getLsbD_and]
      have hz0 : (0 : UInt64).toBitVec.getLsbD i = false := BitVec.getLsbD_zero
      rw [hz0]
      by_cases hi63 : i = 63
      · subst hi63; rw [hf]; rfl
      · have hmask : (0x8000000000000000 : UInt64).toBitVec.getLsbD i = false := by
          have : (0x8000000000000000 : UInt64).toBitVec = BitVec.ofNat 64 (2^63) := by
            apply BitVec.eq_of_toNat_eq; rw [u64_msb_val, BitVec.toNat_ofNat]
          rw [this, BitVec.getLsbD_ofNat]
          have htb : (2^63 : Nat).testBit i = false := by
            rw [Nat.testBit_two_pow]
            exact beq_false_of_ne (Ne.symm hi63)
          rw [htb, Bool.and_false]
        rw [hmask, Bool.and_false]
  rw [hbit]
  have hmsb : w.toBitVec.getLsbD 63 = w.toBitVec.msb := by
    simp [BitVec.msb_eq_getLsbD_last]
  rw [hmsb, BitVec.msb_eq_decide]
  rfl

private theorem u64_complement_toNat (w : UInt64) : (~~~w).toNat = 2^64 - 1 - w.toNat := by
  have h := @BitVec.toNat_not 64 w.toBitVec
  exact h

theorem limbs_iIsNeg_refines (z : Limbs4) :
    z.iIsNeg = I256.isNeg z.toU256 := by
  have h0 : z.l0.toNat < 2^64 := z.l0.toBitVec.isLt
  have h1 : z.l1.toNat < 2^64 := z.l1.toBitVec.isLt
  have h2 : z.l2.toNat < 2^64 := z.l2.toBitVec.isLt
  have h3 : z.l3.toNat < 2^64 := z.l3.toBitVec.isLt
  have hmsb : z.iIsNeg = decide (z.l3.toNat ≥ 2^63) := u64_msb_iff z.l3
  have hti : z.toU256.toInt = if 2 * z.toNat < 2^256 then (z.toNat : Int) else (z.toNat : Int) - (2^256 : Int) := by
    rw [BitVec.toInt_eq_toNat_cond, Limbs4.toU256_toNat]; rfl
  rw [hmsb, I256.isNeg, hti]
  have hdef : z.toNat = z.l0.toNat + z.l1.toNat * 2^64 + z.l2.toNat * 2^128 + z.l3.toNat * 2^192 := rfl
  by_cases h : z.l3.toNat ≥ 2^63
  · have h2lt : ¬(2 * z.toNat < 2^256) := by omega
    rw [decide_eq_true h]; simp only [h2lt, ↓reduceIte]; symm; rw [decide_eq_true_eq]; omega
  · have h2lt : 2 * z.toNat < 2^256 := by omega
    rw [decide_eq_false h]; simp only [h2lt, ↓reduceIte]; symm; rw [decide_eq_false_iff_not]; omega

theorem limbs_iIsMinI256_refines (z : Limbs4) :
    z.iIsMinI256 = decide (z.toU256.toInt = -(2^255 : Int)) := by
  have h0 : z.l0.toNat < 2^64 := z.l0.toBitVec.isLt
  have h1 : z.l1.toNat < 2^64 := z.l1.toBitVec.isLt
  have h2 : z.l2.toNat < 2^64 := z.l2.toBitVec.isLt
  have h3 : z.l3.toNat < 2^64 := z.l3.toBitVec.isLt
  have hti : z.toU256.toInt = if 2 * z.toNat < 2^256 then (z.toNat : Int) else (z.toNat : Int) - (2^256 : Int) := by
    rw [BitVec.toInt_eq_toNat_cond, Limbs4.toU256_toNat]; rfl
  have hdef : z.toNat = z.l0.toNat + z.l1.toNat * 2^64 + z.l2.toNat * 2^128 + z.l3.toNat * 2^192 := rfl
  rw [Limbs4.iIsMinI256, hti]
  by_cases h : z.l3 = 0x8000000000000000 ∧ z.l2 = 0 ∧ z.l1 = 0 ∧ z.l0 = 0
  · rcases h with ⟨h3e, h2e, h1e, h0e⟩
    have h80 : (0x8000000000000000 : UInt64).toNat = 2^63 := u64_msb_val
    have hz0 : (0 : UInt64).toNat = 0 := rfl
    have hzn : z.toNat = 2^255 := by
      have hpow : 0 + 0 * 2^64 + 0 * 2^128 + 2^63 * 2^192 = 2^255 := by omega
      rw [hdef, h3e, h2e, h1e, h0e, h80, hz0, hpow]
    have hlhs : (z.l3 == 0x8000000000000000 && ((z.l2 ||| z.l1 ||| z.l0) == 0)) = true := by
      rw [h3e, h2e, h1e, h0e]; rfl
    rw [hlhs, hzn]
    have hge : ¬(2 * (2^255 : Nat) < 2^256) := by omega
    simp only [hge, ↓reduceIte]
    symm; rw [decide_eq_true_eq]; omega
  · have hlhs : (z.l3 == 0x8000000000000000 && (z.l2 ||| z.l1 ||| z.l0 == 0)) = false := by
      cases h3b : (z.l3 == 0x8000000000000000)
      · rfl
      · cases horb : ((z.l2 ||| z.l1 ||| z.l0) == 0)
        · rfl
        · exfalso
          have h3e : z.l3 = 0x8000000000000000 := beq_iff_eq.mp h3b
          have hor : (z.l2 ||| z.l1 ||| z.l0) = 0 := beq_iff_eq.mp horb
          rw [u64_or_zero_iff, u64_or_zero_iff] at hor
          exact h ⟨h3e, hor.1.1, hor.1.2, hor.2⟩
    rw [hlhs]
    symm
    simp only [decide_eq_false_iff_not]
    intro heq
    split at heq
    · omega
    · have hz0 : (0 : UInt64).toBitVec.toNat = 0 := rfl
      have h80 : (0x8000000000000000 : UInt64).toBitVec.toNat = 2^63 := u64_msb_val
      have hn0 : z.l0 = 0 := UInt64.eq_of_toBitVec_eq (BitVec.eq_of_toNat_eq (by rw [hz0]; change z.l0.toNat = 0; omega))
      have hn1 : z.l1 = 0 := UInt64.eq_of_toBitVec_eq (BitVec.eq_of_toNat_eq (by rw [hz0]; change z.l1.toNat = 0; omega))
      have hn2 : z.l2 = 0 := UInt64.eq_of_toBitVec_eq (BitVec.eq_of_toNat_eq (by rw [hz0]; change z.l2.toNat = 0; omega))
      have hn3 : z.l3 = 0x8000000000000000 := UInt64.eq_of_toBitVec_eq (BitVec.eq_of_toNat_eq (by rw [h80]; change z.l3.toNat = 2^63; omega))
      exact h ⟨hn3, hn2, hn1, hn0⟩

theorem limbs_iNewInt_refines (x : Int64) :
    (Limbs4.iNewInt x).toU256 = I256.newInt x := by
  have hx1 : -(2^63 : Int) ≤ x.toInt := x.le_toInt
  have hx2 : x.toInt < 2^63 := x.toInt_lt
  apply BitVec.eq_of_toNat_eq
  simp only [Limbs4.iNewInt, I256.newInt, BitVec.toNat_ofInt]
  split
  · rename_i hge
    rw [Limbs4.toU256_toNat]
    have hlow : x.toUInt64.toNat = x.toInt.toNat := by
      have : x.toUInt64.toBitVec = x.toBitVec := rfl
      have ht := BitVec.toInt_eq_toNat_cond x.toBitVec
      have hlt := x.toBitVec.isLt
      have h2lt : 2 * x.toBitVec.toNat < 2^64 := Decidable.byContradiction fun hc => by
        simp [hc] at ht; omega
      simp [h2lt] at ht
      change x.toBitVec.toNat = x.toInt.toNat; omega
    simp only [Limbs4.toNat, hlow]
    have hz : (0 : UInt64).toNat = 0 := rfl
    simp only [hz]
    omega
  · rename_i hneg
    rw [Limbs4.toU256_toNat]
    have hlow : x.toUInt64.toNat = (x.toInt + 2^64).toNat := by
      have : x.toUInt64.toBitVec = x.toBitVec := rfl
      have ht := BitVec.toInt_eq_toNat_cond x.toBitVec
      have hlt := x.toBitVec.isLt
      have hge2 : ¬(2 * x.toBitVec.toNat < 2^64) := by
        intro hc; simp [hc] at ht; omega
      simp [hge2] at ht
      change x.toBitVec.toNat = (x.toInt + 2^64).toNat; omega
    simp only [Limbs4.toNat, hlow]
    have hff : (0xffffffffffffffff : UInt64).toNat = 2^64 - 1 := u64_ff_val
    simp only [hff]
    omega

theorem limbs_iFromUint256_refines (x : Limbs4) :
    (Limbs4.iFromUint256 x).map Limbs4.toU256 = I256.fromUint256 x.toU256 := by
  have h0 := x.l0.toBitVec.isLt
  have h1 := x.l1.toBitVec.isLt
  have h2 := x.l2.toBitVec.isLt
  have h3 := x.l3.toBitVec.isLt
  simp only [Limbs4.iFromUint256, I256.fromUint256, Limbs4.toU256_toNat, Limbs4.toNat]
  by_cases hgt : x.l3 > 0x7fffffffffffffff
  · have hge : ¬(x.l0.toNat + x.l1.toNat * 2^64 + x.l2.toNat * 2^128 + x.l3.toNat * 2^192 < 2^255) := by
      have h7f : (0x7fffffffffffffff : UInt64).toBitVec.toNat = 2^63 - 1 := u64_7f_val
      have hgt' : (0x7fffffffffffffff : UInt64).toBitVec.toNat < x.l3.toBitVec.toNat :=
        BitVec.lt_def.mp (UInt64.lt_iff_toBitVec_lt.mp hgt)
      rw [h7f] at hgt'
      change ¬(x.l0.toBitVec.toNat + x.l1.toBitVec.toNat * 2^64 + x.l2.toBitVec.toNat * 2^128 + x.l3.toBitVec.toNat * 2^192 < 2^255)
      omega
    simp [hgt, hge]
  · have hlt : x.l0.toNat + x.l1.toNat * 2^64 + x.l2.toNat * 2^128 + x.l3.toNat * 2^192 < 2^255 := by
      have h7f : (0x7fffffffffffffff : UInt64).toBitVec.toNat = 2^63 - 1 := u64_7f_val
      have hle' : ¬((0x7fffffffffffffff : UInt64).toBitVec.toNat < x.l3.toBitVec.toNat) := fun hc =>
        hgt (UInt64.lt_iff_toBitVec_lt.mpr (BitVec.lt_def.mpr hc))
      rw [h7f] at hle'
      change x.l0.toBitVec.toNat + x.l1.toBitVec.toNat * 2^64 + x.l2.toBitVec.toNat * 2^128 + x.l3.toBitVec.toNat * 2^192 < 2^255
      omega
    simp [hgt, hlt]

theorem limbs_iNeg_refines (x : Limbs4) :
    x.iNeg.toU256 = I256.neg x.toU256 := by
  have h0 := bitsAdd64_spec (~~~x.l0) 1 0 (by decide)
  rcases ha0 : bitsAdd64 (~~~x.l0) 1 0 with ⟨z0, c0⟩; rw [ha0] at h0
  have h1 := bitsAdd64_spec (~~~x.l1) 0 c0 h0.1
  rcases ha1 : bitsAdd64 (~~~x.l1) 0 c0 with ⟨z1, c1⟩; rw [ha1] at h1
  have h2 := bitsAdd64_spec (~~~x.l2) 0 c1 h1.1
  rcases ha2 : bitsAdd64 (~~~x.l2) 0 c1 with ⟨z2, c2⟩; rw [ha2] at h2
  apply BitVec.eq_of_toNat_eq
  rw [Limbs4.toU256_toNat, I256.neg, BitVec.toNat_neg, Limbs4.toU256_toNat]
  simp only [Limbs4.iNeg, ha0, ha1, ha2, Limbs4.toNat, u64_add_toNat]
  rw [u64_complement_toNat] at h0 h1 h2 ⊢
  have hx0 : x.l0.toNat < 2^64 := x.l0.toBitVec.isLt
  have hx1 : x.l1.toNat < 2^64 := x.l1.toBitVec.isLt
  have hx2 : x.l2.toNat < 2^64 := x.l2.toBitVec.isLt
  have hx3 : x.l3.toNat < 2^64 := x.l3.toBitVec.isLt
  have hz0 : z0.toNat < 2^64 := z0.toBitVec.isLt
  have hz1 : z1.toNat < 2^64 := z1.toBitVec.isLt
  have hz2 : z2.toNat < 2^64 := z2.toBitVec.isLt
  have h1n : (1 : UInt64).toNat = 1 := rfl
  have h0n : (0 : UInt64).toNat = 0 := rfl
  rw [h1n, h0n] at h0; rw [h0n] at h1 h2
  have hlow : (z0.toNat + z1.toNat * 2^64 + z2.toNat * 2^128) +
      (x.l0.toNat + x.l1.toNat * 2^64 + x.l2.toNat * 2^128) + c2.toNat * 2^192 = 2^192 := by
    omega
  have hc2 : c2.toNat = 0 ∨ c2.toNat = 1 := by omega
  rcases hc2 with hc | hc
  · have hz3 : (2^64 - 1 - x.l3.toNat + c2.toNat) % 2^64 = 2^64 - 1 - x.l3.toNat := by
      rw [hc, Nat.add_zero]; exact Nat.mod_eq_of_lt (by omega)
    rw [hz3]
    have hpos : x.l0.toNat + x.l1.toNat * 2^64 + x.l2.toNat * 2^128 > 0 := by omega
    have hlt256 : 2^256 - (x.l0.toNat + x.l1.toNat * 2^64 + x.l2.toNat * 2^128 + x.l3.toNat * 2^192) < 2^256 := by omega
    rw [Nat.mod_eq_of_lt hlt256]; omega
  · have hxz : x.l0.toNat = 0 ∧ x.l1.toNat = 0 ∧ x.l2.toNat = 0 ∧
        z0.toNat = 0 ∧ z1.toNat = 0 ∧ z2.toNat = 0 := by omega
    rcases hxz with ⟨hx0z, hx1z, hx2z, hz0z, hz1z, hz2z⟩
    rw [hx0z, hx1z, hx2z, hz0z, hz1z, hz2z, hc]
    by_cases hx3z : x.l3.toNat = 0
    · have hl : (2^64 - 1 - 0 + 1) % 2^64 = 0 := by omega
      rw [hx3z, hl]
    · have hsub : 2^64 - 1 - x.l3.toNat + 1 = 2^64 - x.l3.toNat := by omega
      have hz3 : (2^64 - 1 - x.l3.toNat + 1) % 2^64 = 2^64 - x.l3.toNat := by
        rw [hsub]; exact Nat.mod_eq_of_lt (by omega)
      rw [hz3]
      have hlt256 : 2^256 - (0 + 0 * 2^64 + 0 * 2^128 + x.l3.toNat * 2^192) < 2^256 := by omega
      rw [Nat.mod_eq_of_lt hlt256]; omega

theorem limbs_iAbs_refines (z : Limbs4) (hnotmin : z.toU256.toInt ≠ -(2^255 : Int)) :
    (z.iAbs).map Limbs4.toU256 = some (I256.abs z.toU256) := by
  have hmin : z.iIsMinI256 = false := by
    rw [limbs_iIsMinI256_refines]; exact decide_eq_false hnotmin
  unfold Limbs4.iAbs I256.abs
  rw [limbs_iIsNeg_refines, I256.isNeg, hmin]
  by_cases hneg : z.toU256.toInt < 0
  · rw [decide_eq_true hneg]; simp only [hneg, Bool.false_eq_true, ↓reduceIte, Option.map_some, limbs_iNeg_refines, I256.neg]
  · rw [decide_eq_false hneg]; simp only [hneg, Bool.false_eq_true, ↓reduceIte, Option.map_some]

private theorem u64_and_self (a : UInt64) : a &&& a = a := by
  apply UInt64.eq_of_toBitVec_eq; exact BitVec.and_self

private theorem u64_and_allones_iff (a b : UInt64) :
    (a &&& b) = 0xffffffffffffffff ↔ a = 0xffffffffffffffff ∧ b = 0xffffffffffffffff := by
  have hall : (0xffffffffffffffff : UInt64).toBitVec = BitVec.allOnes 64 := by
    apply BitVec.eq_of_toNat_eq; rw [u64_ff_val, BitVec.toNat_allOnes]
  constructor
  · intro h
    have hv : a.toBitVec &&& b.toBitVec = BitVec.allOnes 64 := by
      rw [← UInt64.toBitVec_and, h, hall]
    have ha : a.toBitVec = BitVec.allOnes 64 := by
      apply BitVec.eq_of_getLsbD_eq; intro i hlt
      have hi := congrFun (congrArg BitVec.getLsbD hv) i
      rw [BitVec.getLsbD_and, BitVec.getLsbD_allOnes, decide_eq_true hlt] at hi
      rw [BitVec.getLsbD_allOnes, decide_eq_true hlt]
      exact (Bool.and_eq_true _ _).mp hi |>.1
    have hb : b.toBitVec = BitVec.allOnes 64 := by
      apply BitVec.eq_of_getLsbD_eq; intro i hlt
      have hi := congrFun (congrArg BitVec.getLsbD hv) i
      rw [BitVec.getLsbD_and, BitVec.getLsbD_allOnes, decide_eq_true hlt] at hi
      rw [BitVec.getLsbD_allOnes, decide_eq_true hlt]
      exact (Bool.and_eq_true _ _).mp hi |>.2
    exact ⟨UInt64.eq_of_toBitVec_eq (ha.trans hall.symm), UInt64.eq_of_toBitVec_eq (hb.trans hall.symm)⟩
  · rintro ⟨rfl, rfl⟩; exact u64_and_self _

theorem limbs_iIsInt64_refines (z : Limbs4) :
    z.iIsInt64 = I256.isInt64 z.toU256 := by
  have h0 : z.l0.toNat < 2^64 := z.l0.toBitVec.isLt
  have h1 : z.l1.toNat < 2^64 := z.l1.toBitVec.isLt
  have h2 : z.l2.toNat < 2^64 := z.l2.toBitVec.isLt
  have h3 : z.l3.toNat < 2^64 := z.l3.toBitVec.isLt
  have hti : z.toU256.toInt = if 2 * z.toNat < 2^256 then (z.toNat : Int) else (z.toNat : Int) - (2^256 : Int) := by
    rw [BitVec.toInt_eq_toNat_cond, Limbs4.toU256_toNat]; rfl
  have hdef : z.toNat = z.l0.toNat + z.l1.toNat * 2^64 + z.l2.toNat * 2^128 + z.l3.toNat * 2^192 := rfl
  rw [Limbs4.iIsInt64, I256.isInt64, hti]
  by_cases hpos : z.l1 = 0 ∧ z.l2 = 0 ∧ z.l3 = 0 ∧ z.l0.toNat < 2^63
  · rcases hpos with ⟨h1e, h2e, h3e, h0lt⟩
    have hz0 : (0 : UInt64).toNat = 0 := rfl
    have hzn : z.toNat = z.l0.toNat := by rw [hdef, h1e, h2e, h3e, hz0]; omega
    have hle : decide (z.l0 ≤ 0x7fffffffffffffff) = true := by
      rw [decide_eq_true_eq, UInt64.le_iff_toBitVec_le, BitVec.le_def]
      have h7f : (0x7fffffffffffffff : UInt64).toBitVec.toNat = 2^63 - 1 := u64_7f_val
      rw [h7f]; change z.l0.toNat ≤ 2^63 - 1; omega
    have hor : ((z.l1 ||| z.l2 ||| z.l3) == 0) = true := by rw [h1e, h2e, h3e]; rfl
    rw [hor, hle, Bool.and_true, Bool.true_or, hzn]
    have h2lt : 2 * z.l0.toNat < 2^256 := by omega
    simp only [h2lt, ↓reduceIte]; symm; rw [decide_eq_true_eq]; omega
  · by_cases hneg : z.l1 = 0xffffffffffffffff ∧ z.l2 = 0xffffffffffffffff ∧
        z.l3 = 0xffffffffffffffff ∧ z.l0.toNat ≥ 2^63
    · rcases hneg with ⟨h1e, h2e, h3e, h0ge⟩
      have hff : (0xffffffffffffffff : UInt64).toNat = 2^64 - 1 := u64_ff_val
      have hzn : z.toNat = z.l0.toNat + (2^64 - 1) * 2^64 + (2^64 - 1) * 2^128 + (2^64 - 1) * 2^192 := by
        rw [hdef, h1e, h2e, h3e, hff]
      have hge : decide (z.l0 ≥ 0x8000000000000000) = true := by
        rw [decide_eq_true_eq, GE.ge, UInt64.le_iff_toBitVec_le, BitVec.le_def]
        have h80 : (0x8000000000000000 : UInt64).toBitVec.toNat = 2^63 := u64_msb_val
        rw [h80]; change 2^63 ≤ z.l0.toNat; omega
      have hand : ((z.l1 &&& z.l2 &&& z.l3) == 0xffffffffffffffff) = true := by
        rw [h1e, h2e, h3e, u64_and_self, u64_and_self]; exact beq_self_eq_true _
      rw [hand, hge, Bool.and_true, Bool.or_true, hzn]
      have h2ge : ¬(2 * (z.l0.toNat + (2^64 - 1) * 2^64 + (2^64 - 1) * 2^128 + (2^64 - 1) * 2^192) < 2^256) := by omega
      simp only [h2ge, ↓reduceIte]; symm; rw [decide_eq_true_eq]; omega
    · have hlhs : (((z.l1 ||| z.l2 ||| z.l3 == 0) && decide (z.l0 ≤ 0x7fffffffffffffff)) ||
          ((z.l1 &&& z.l2 &&& z.l3 == 0xffffffffffffffff) && decide (z.l0 ≥ 0x8000000000000000))) = false := by
        rw [Bool.or_eq_false_iff]
        constructor
        · cases h1 : ((z.l1 ||| z.l2 ||| z.l3) == 0)
          · rfl
          · cases h2 : decide (z.l0 ≤ 0x7fffffffffffffff)
            · rfl
            · exfalso
              have hor : (z.l1 ||| z.l2 ||| z.l3) = 0 := beq_iff_eq.mp h1
              rw [u64_or_zero_iff, u64_or_zero_iff] at hor
              have hle : z.l0 ≤ 0x7fffffffffffffff := of_decide_eq_true h2
              have : z.l0.toNat < 2^63 := by
                have hle' := BitVec.le_def.mp (UInt64.le_iff_toBitVec_le.mp hle)
                have h7f : (0x7fffffffffffffff : UInt64).toBitVec.toNat = 2^63 - 1 := u64_7f_val
                rw [h7f] at hle'; change z.l0.toBitVec.toNat < 2^63; omega
              exact hpos ⟨hor.1.1, hor.1.2, hor.2, this⟩
        · cases h1 : ((z.l1 &&& z.l2 &&& z.l3) == 0xffffffffffffffff)
          · rfl
          · cases h2 : decide (z.l0 ≥ 0x8000000000000000)
            · rfl
            · exfalso
              have hand : (z.l1 &&& z.l2 &&& z.l3) = 0xffffffffffffffff := beq_iff_eq.mp h1
              rw [u64_and_allones_iff, u64_and_allones_iff] at hand
              have hge : z.l0 ≥ 0x8000000000000000 := of_decide_eq_true h2
              have : z.l0.toNat ≥ 2^63 := by
                have hge' := BitVec.le_def.mp (UInt64.le_iff_toBitVec_le.mp hge)
                have h80 : (0x8000000000000000 : UInt64).toBitVec.toNat = 2^63 := u64_msb_val
                rw [h80] at hge'; change z.l0.toBitVec.toNat ≥ 2^63; omega
              exact hneg ⟨hand.1.1, hand.1.2, hand.2, this⟩
      rw [hlhs]; symm
      simp only [decide_eq_false_iff_not]
      intro hin
      split at hin
      · have hz0 : (0 : UInt64).toBitVec.toNat = 0 := rfl
        have h1z : z.l1 = 0 := UInt64.eq_of_toBitVec_eq (BitVec.eq_of_toNat_eq (by rw [hz0]; change z.l1.toNat = 0; omega))
        have h2z : z.l2 = 0 := UInt64.eq_of_toBitVec_eq (BitVec.eq_of_toNat_eq (by rw [hz0]; change z.l2.toNat = 0; omega))
        have h3z : z.l3 = 0 := UInt64.eq_of_toBitVec_eq (BitVec.eq_of_toNat_eq (by rw [hz0]; change z.l3.toNat = 0; omega))
        exact hpos ⟨h1z, h2z, h3z, by omega⟩
      · have hff : (0xffffffffffffffff : UInt64).toBitVec.toNat = 2^64 - 1 := u64_ff_val
        have h1f : z.l1 = 0xffffffffffffffff := UInt64.eq_of_toBitVec_eq (BitVec.eq_of_toNat_eq (by rw [hff]; change z.l1.toNat = 2^64 - 1; omega))
        have h2f : z.l2 = 0xffffffffffffffff := UInt64.eq_of_toBitVec_eq (BitVec.eq_of_toNat_eq (by rw [hff]; change z.l2.toNat = 2^64 - 1; omega))
        have h3f : z.l3 = 0xffffffffffffffff := UInt64.eq_of_toBitVec_eq (BitVec.eq_of_toNat_eq (by rw [hff]; change z.l3.toNat = 2^64 - 1; omega))
        exact hneg ⟨h1f, h2f, h3f, by omega⟩

theorem limbs_iInt64_refines (z : Limbs4) (h : z.iIsInt64 = true) :
    z.iInt64 = some (I256.toInt64 z.toU256) := by
  simp only [Limbs4.iInt64, h, Bool.not_true, Bool.false_eq_true, ↓reduceIte, Option.some.injEq]
  have hfit : -9223372036854775808 ≤ z.toU256.toInt ∧ z.toU256.toInt ≤ 9223372036854775807 := by
    rw [limbs_iIsInt64_refines, I256.isInt64] at h
    simpa using h
  apply Int64.toInt_inj.mp
  have hspec : (I256.toInt64 z.toU256).toInt = z.toU256.toInt := spec_int256_Int_Int64 z.toU256 hfit
  rw [hspec]
  have h0 : z.l0.toNat < 2^64 := z.l0.toBitVec.isLt
  have h1 : z.l1.toNat < 2^64 := z.l1.toBitVec.isLt
  have h2 : z.l2.toNat < 2^64 := z.l2.toBitVec.isLt
  have h3 : z.l3.toNat < 2^64 := z.l3.toBitVec.isLt
  have hlow : z.l0.toInt64.toInt = z.l0.toBitVec.toInt := rfl
  rw [hlow, BitVec.toInt_eq_toNat_cond, BitVec.toInt_eq_toNat_cond, Limbs4.toU256_toNat, Limbs4.toNat]
  rw [BitVec.toInt_eq_toNat_cond, Limbs4.toU256_toNat, Limbs4.toNat] at hfit
  split at hfit <;> split <;> simp only [UInt64.toNat] at * <;> omega

theorem limbs_iCmp_refines (z x : Limbs4) :
    (z.iCmp x < 0 ↔ z.toU256.toInt < x.toU256.toInt) ∧
    (z.iCmp x = 0 ↔ z.toU256.toInt = x.toU256.toInt) ∧
    (z.iCmp x > 0 ↔ z.toU256.toInt > x.toU256.toInt) := by
  have hsub := limbs_subOverflow_refines z x
  rcases hso : Limbs4.subOverflow z x with ⟨d, und⟩
  rw [hso] at hsub
  have hd_u256 : d.toU256 = U256.sub z.toU256 x.toU256 := congrArg Prod.fst hsub
  have hund : und = decide (z.toU256.toNat < x.toU256.toNat) := congrArg Prod.snd hsub
  have hdz : d.isZero = decide (z.toU256.toNat = x.toU256.toNat) := by
    rw [limbs_isZero_refines, hd_u256, U256.isZero, U256.sub]
    have hz := z.toU256.isLt; have hx := x.toU256.isLt
    by_cases heq : z.toU256.toNat = x.toU256.toNat
    · have hzx : z.toU256 = x.toU256 := BitVec.eq_of_toNat_eq heq
      rw [decide_eq_true heq, hzx, BitVec.sub_self]; exact beq_self_eq_true _
    · have hne : z.toU256 - x.toU256 ≠ 0#256 := by
        intro h
        have hnat := congrArg BitVec.toNat h
        rw [BitVec.toNat_sub] at hnat
        have h0 : (0#256).toNat = 0 := rfl
        rw [h0] at hnat
        omega
      rw [decide_eq_false heq, beq_eq_false_iff_ne.mpr hne]
  have hzlt := z.toU256.isLt; have hxlt := x.toU256.isLt
  have hzi := BitVec.toInt_eq_toNat_cond z.toU256
  have hxi := BitVec.toInt_eq_toNat_cond x.toU256
  have hcmp : z.iCmp x =
      if (decide (z.toU256.toInt < 0) != decide (x.toU256.toInt < 0)) then
        if decide (x.toU256.toInt < 0) then 1 else -1
      else if decide (z.toU256.toNat < x.toU256.toNat) then -1
      else if decide (z.toU256.toNat = x.toU256.toNat) then 0
      else 1 := by
    unfold Limbs4.iCmp
    rw [limbs_iIsNeg_refines, limbs_iIsNeg_refines, I256.isNeg, I256.isNeg, hso]
    dsimp only
    rw [hund, hdz]
  rw [hcmp]
  by_cases hzneg : z.toU256.toInt < 0 <;> by_cases hxneg : x.toU256.toInt < 0
  · rw [decide_eq_true hzneg, decide_eq_true hxneg]
    simp only [bne_self_eq_false, Bool.false_eq_true, ↓reduceIte]
    have hz2 : ¬(2 * z.toU256.toNat < 2^256) := by intro c; simp only [c, ↓reduceIte] at hzi; omega
    have hx2 : ¬(2 * x.toU256.toNat < 2^256) := by intro c; simp only [c, ↓reduceIte] at hxi; omega
    simp only [hz2, ↓reduceIte] at hzi; simp only [hx2, ↓reduceIte] at hxi
    by_cases hlt : z.toU256.toNat < x.toU256.toNat
    · rw [decide_eq_true hlt]; simp only [↓reduceIte]; omega
    · by_cases heq : z.toU256.toNat = x.toU256.toNat
      · rw [decide_eq_false hlt, decide_eq_true heq]; simp only [Bool.false_eq_true, ↓reduceIte]
        have hzeq : z.toU256.toInt = x.toU256.toInt := by rw [hzi, hxi, heq]
        rw [hzeq]; refine ⟨by omega, ⟨fun _ => rfl, fun _ => trivial⟩, by omega⟩
      · rw [decide_eq_false hlt, decide_eq_false heq]; simp only [Bool.false_eq_true, ↓reduceIte]; omega
  · rw [decide_eq_true hzneg, decide_eq_false hxneg]
    have htf : (true != false) = true := rfl
    rw [htf]; simp only [Bool.false_eq_true, ↓reduceIte]; omega
  · rw [decide_eq_false hzneg, decide_eq_true hxneg]
    have hft : (false != true) = true := rfl
    rw [hft]; simp only [↓reduceIte]; omega
  · rw [decide_eq_false hzneg, decide_eq_false hxneg]
    simp only [bne_self_eq_false, Bool.false_eq_true, ↓reduceIte]
    have hz2 : 2 * z.toU256.toNat < 2^256 := Decidable.byContradiction fun c => by simp only [c, ↓reduceIte] at hzi; omega
    have hx2 : 2 * x.toU256.toNat < 2^256 := Decidable.byContradiction fun c => by simp only [c, ↓reduceIte] at hxi; omega
    simp only [hz2, ↓reduceIte] at hzi; simp only [hx2, ↓reduceIte] at hxi
    by_cases hlt : z.toU256.toNat < x.toU256.toNat
    · rw [decide_eq_true hlt]; simp only [↓reduceIte]; omega
    · by_cases heq : z.toU256.toNat = x.toU256.toNat
      · rw [decide_eq_false hlt, decide_eq_true heq]; simp only [Bool.false_eq_true, ↓reduceIte]
        have hzeq : z.toU256.toInt = x.toU256.toInt := by rw [hzi, hxi, heq]
        rw [hzeq]; refine ⟨by omega, ⟨fun _ => rfl, fun _ => trivial⟩, by omega⟩
      · rw [decide_eq_false hlt, decide_eq_false heq]; simp only [Bool.false_eq_true, ↓reduceIte]; omega

theorem limbs_iLt_refines (z x : Limbs4) : z.iLt x = I256.lt z.toU256 x.toU256 := by
  have hlt := (limbs_iCmp_refines z x).1
  rw [Limbs4.iLt, I256.lt]
  exact decide_eq_decide.mpr hlt

theorem limbs_iGt_refines (z x : Limbs4) : z.iGt x = I256.gt z.toU256 x.toU256 := by
  have hgt := (limbs_iCmp_refines z x).2.2
  rw [Limbs4.iGt, I256.gt]
  exact decide_eq_decide.mpr hgt

private theorem u256_toNat_eq_of_min (b : BitVec 256) (h : b.toInt = -(2^255 : Int)) :
    b.toNat = 2^255 := by
  have hlt := b.isLt
  have hti := BitVec.toInt_eq_toNat_cond b
  rw [h] at hti
  by_cases h2 : 2 * b.toNat < 2^256
  · simp only [h2, ↓reduceIte] at hti; omega
  · simp only [h2, ↓reduceIte] at hti; omega

private theorem u256_toNat_lt_of_nonneg (b : BitVec 256) (h : ¬(b.toInt < 0)) :
    b.toNat < 2^255 := by
  have hlt := b.isLt
  have hti := BitVec.toInt_eq_toNat_cond b
  by_cases h2 : 2 * b.toNat < 2^256
  · omega
  · simp only [h2, ↓reduceIte] at hti; omega

private theorem u256_toInt_eq_toNat_of_lt (b : BitVec 256) (h : b.toNat < 2^255) :
    b.toInt = (b.toNat : Int) := by
  have hti := BitVec.toInt_eq_toNat_cond b
  have h2 : 2 * b.toNat < 2^256 := by omega
  simp only [h2, ↓reduceIte] at hti; exact hti

private theorem u256_neg_toInt_of_min (b : BitVec 256) (h : b.toNat = 2^255) :
    (-b).toInt = -(2^255 : Int) := by
  rw [BitVec.toInt_eq_toNat_cond, BitVec.toNat_neg, h]
  have hm : (2^256 - 2^255) % 2^256 = 2^255 := by omega
  rw [hm]
  have hge : ¬(2 * (2^255 : Nat) < 2^256) := by omega
  simp only [hge, ↓reduceIte]; omega

private theorem u256_neg_toInt_of_lt (b : BitVec 256) (h : b.toNat < 2^255) :
    (-b).toInt = -(b.toNat : Int) := by
  rw [BitVec.toInt_eq_toNat_cond, BitVec.toNat_neg]
  by_cases hzz : b.toNat = 0
  · have hm : (2^256 - 0) % 2^256 = 0 := by omega
    have hlt0 : 2 * 0 < 2^256 := by omega
    rw [hzz, hm]; simp only [hlt0, ↓reduceIte]; omega
  · have hm : (2^256 - b.toNat) % 2^256 = 2^256 - b.toNat := Nat.mod_eq_of_lt (by omega)
    rw [hm]
    have hge : ¬(2 * (2^256 - b.toNat) < 2^256) := by omega
    simp only [hge, ↓reduceIte]; omega

private theorem iMulOverflow_nonzero_aux
    (x y xAbs yAbs : Limbs4) (p : Limbs8) (xNeg yNeg : Bool)
    (hxNeg : xNeg = x.iIsNeg) (hyNeg : yNeg = y.iIsNeg)
    (hxAbs : xAbs = if xNeg then x.iNeg else x)
    (hyAbs : yAbs = if yNeg then y.iNeg else y)
    (hp : p = Limbs4.umul xAbs yAbs)
    (hovf : (if ((p.w4 ||| p.w5 ||| p.w6 ||| p.w7) != 0) then true
             else if p.lo.iIsNeg then !(xNeg != yNeg) || !p.lo.iIsMinI256
             else false) = false) :
    ival (if (xNeg != yNeg) then p.lo.iNeg else p.lo).toU256 = ival x.toU256 * ival y.toU256 := by
  have hum : p.toNat = xAbs.toNat * yAbs.toNat := by rw [hp]; exact limbs_umul_exact xAbs yAbs
  have hsplit := p.toNat_eq_lo_hi
  have hlo_lt := p.lo.toNat_lt
  have hx_abs : (xAbs.toNat : Int) = if x.toU256.toInt < 0 then -x.toU256.toInt else x.toU256.toInt := by
    have hneg := limbs_iIsNeg_refines x
    have hxlt := x.toU256.isLt
    have hxi := BitVec.toInt_eq_toNat_cond x.toU256
    rw [hxAbs, hxNeg, hneg, I256.isNeg]
    by_cases hxn : x.toU256.toInt < 0
    · rw [decide_eq_true hxn]; simp only [hxn, ↓reduceIte]
      rw [← Limbs4.toU256_toNat, limbs_iNeg_refines, I256.neg, BitVec.toNat_neg]
      have : ¬(2 * x.toU256.toNat < 2^256) := by intro c; simp only [c, ↓reduceIte] at hxi; omega
      simp only [this, ↓reduceIte] at hxi
      omega
    · rw [decide_eq_false hxn]; simp only [hxn, Bool.false_eq_true, ↓reduceIte]
      rw [← Limbs4.toU256_toNat]
      have : 2 * x.toU256.toNat < 2^256 := Decidable.byContradiction fun c => by simp only [c, ↓reduceIte] at hxi; omega
      simp only [this, ↓reduceIte] at hxi
      omega
  have hy_abs : (yAbs.toNat : Int) = if y.toU256.toInt < 0 then -y.toU256.toInt else y.toU256.toInt := by
    have hneg := limbs_iIsNeg_refines y
    have hylt := y.toU256.isLt
    have hyi := BitVec.toInt_eq_toNat_cond y.toU256
    rw [hyAbs, hyNeg, hneg, I256.isNeg]
    by_cases hyn : y.toU256.toInt < 0
    · rw [decide_eq_true hyn]; simp only [hyn, ↓reduceIte]
      rw [← Limbs4.toU256_toNat, limbs_iNeg_refines, I256.neg, BitVec.toNat_neg]
      have : ¬(2 * y.toU256.toNat < 2^256) := by intro c; simp only [c, ↓reduceIte] at hyi; omega
      simp only [this, ↓reduceIte] at hyi
      omega
    · rw [decide_eq_false hyn]; simp only [hyn, Bool.false_eq_true, ↓reduceIte]
      rw [← Limbs4.toU256_toNat]
      have : 2 * y.toU256.toNat < 2^256 := Decidable.byContradiction fun c => by simp only [c, ↓reduceIte] at hyi; omega
      simp only [this, ↓reduceIte] at hyi
      omega
  have hhi_false : ((p.w4 ||| p.w5 ||| p.w6 ||| p.w7) != 0) = false := by
    cases h : ((p.w4 ||| p.w5 ||| p.w6 ||| p.w7) != 0)
    · rfl
    · rw [h] at hovf; simp only [↓reduceIte] at hovf; exact Bool.noConfusion hovf
  have hhi0 : p.hi.toNat = 0 := by
    have heq0 : (p.w4 ||| p.w5 ||| p.w6 ||| p.w7) = 0 := bne_eq_false_iff_eq.mp hhi_false
    rw [u64_or_zero_iff, u64_or_zero_iff, u64_or_zero_iff] at heq0
    rcases heq0 with ⟨⟨⟨h4, h5⟩, h6⟩, h7⟩
    have hz0 : (0 : UInt64).toNat = 0 := rfl
    have h0sum : 0 + 0 * 2^64 + 0 * 2^128 + 0 * 2^192 = 0 := by omega
    simp only [Limbs8.hi, Limbs4.toNat, h4, h5, h6, h7, hz0, h0sum]
  have hz_eq : p.lo.toNat = xAbs.toNat * yAbs.toNat := by
    rw [← hum, hsplit, hhi0]; omega
  have hflip_eq : (xNeg != yNeg) = decide ((x.toU256.toInt < 0) ≠ (y.toU256.toInt < 0)) := by
    rw [hxNeg, hyNeg, limbs_iIsNeg_refines, limbs_iIsNeg_refines, I256.isNeg, I256.isNeg]
    by_cases hx0 : x.toU256.toInt < 0 <;> by_cases hy0 : y.toU256.toInt < 0
    · rw [decide_eq_true hx0, decide_eq_true hy0]
      have hne : ¬((x.toU256.toInt < 0) ≠ (y.toU256.toInt < 0)) := fun h => h (propext ⟨fun _ => hy0, fun _ => hx0⟩)
      rw [decide_eq_false hne]; rfl
    · rw [decide_eq_true hx0, decide_eq_false hy0]
      have hne : (x.toU256.toInt < 0) ≠ (y.toU256.toInt < 0) := fun h => hy0 (h ▸ hx0)
      rw [decide_eq_true hne]; rfl
    · rw [decide_eq_false hx0, decide_eq_true hy0]
      have hne : (x.toU256.toInt < 0) ≠ (y.toU256.toInt < 0) := fun h => hx0 (h.symm ▸ hy0)
      rw [decide_eq_true hne]; rfl
    · rw [decide_eq_false hx0, decide_eq_false hy0]
      have hne : ¬((x.toU256.toInt < 0) ≠ (y.toU256.toInt < 0)) := fun h => h (propext ⟨fun c => absurd c hx0, fun c => absurd c hy0⟩)
      rw [decide_eq_false hne]; rfl
  have hprod_sign :
      x.toU256.toInt * y.toU256.toInt =
      if (xNeg != yNeg) then -(p.lo.toNat : Int) else (p.lo.toNat : Int) := by
    have hm : (p.lo.toNat : Int) = (xAbs.toNat : Int) * (yAbs.toNat : Int) := by
      rw [hz_eq, Int.natCast_mul]
    rw [hm, hx_abs, hy_abs, hflip_eq]
    by_cases hx0 : x.toU256.toInt < 0 <;> by_cases hy0 : y.toU256.toInt < 0
    · have hne : ¬((x.toU256.toInt < 0) ≠ (y.toU256.toInt < 0)) := fun h => h (propext ⟨fun _ => hy0, fun _ => hx0⟩)
      rw [decide_eq_false hne]; simp only [hx0, hy0, Bool.false_eq_true, ↓reduceIte, Int.neg_mul_neg]
    · have hne : (x.toU256.toInt < 0) ≠ (y.toU256.toInt < 0) := fun h => hy0 (h ▸ hx0)
      rw [decide_eq_true hne]; simp only [hx0, hy0, ↓reduceIte, Int.neg_mul, Int.neg_neg]
    · have hne : (x.toU256.toInt < 0) ≠ (y.toU256.toInt < 0) := fun h => hx0 (h.symm ▸ hy0)
      rw [decide_eq_true hne]; simp only [hx0, hy0, ↓reduceIte, Int.mul_neg, Int.neg_neg]
    · have hne : ¬((x.toU256.toInt < 0) ≠ (y.toU256.toInt < 0)) := fun h => h (propext ⟨fun c => absurd c hx0, fun c => absurd c hy0⟩)
      rw [decide_eq_false hne]; simp only [hx0, hy0, Bool.false_eq_true, ↓reduceIte]
  rw [hhi_false] at hovf
  simp only [Bool.false_eq_true, ↓reduceIte] at hovf
  by_cases hzneg : p.lo.iIsNeg = true
  · rw [hzneg] at hovf
    simp only [↓reduceIte, Bool.or_eq_false_iff, Bool.not_eq_false'] at hovf
    rcases hovf with ⟨hflipt, hmin⟩
    have hzmin : p.lo.toU256.toInt = -(2^255 : Int) := by
      rw [limbs_iIsMinI256_refines, decide_eq_true_eq] at hmin; exact hmin
    have hznat : p.lo.toNat = 2^255 := by
      rw [← Limbs4.toU256_toNat]; exact u256_toNat_eq_of_min p.lo.toU256 hzmin
    rw [hflipt] at hprod_sign ⊢
    simp only [↓reduceIte, ival] at hprod_sign ⊢
    have hneg_min : (-p.lo.toU256).toInt = -(2^255 : Int) :=
      u256_neg_toInt_of_min p.lo.toU256 (by rw [Limbs4.toU256_toNat]; exact hznat)
    rw [limbs_iNeg_refines, I256.neg, hneg_min, hprod_sign, hznat, Int.natCast_pow]
    rfl
  · have hznegf : p.lo.iIsNeg = false := Bool.eq_false_iff.mpr hzneg
    have hnonneg : ¬(p.lo.toU256.toInt < 0) := by
      rw [limbs_iIsNeg_refines, I256.isNeg, decide_eq_false_iff_not] at hznegf; exact hznegf
    have hzlt255 : p.lo.toU256.toNat < 2^255 := u256_toNat_lt_of_nonneg p.lo.toU256 hnonneg
    have hztoInt : p.lo.toU256.toInt = (p.lo.toNat : Int) := by
      rw [← Limbs4.toU256_toNat]; exact u256_toInt_eq_toNat_of_lt p.lo.toU256 hzlt255
    by_cases hfl : (xNeg != yNeg) = true
    · rw [hfl] at hprod_sign ⊢
      simp only [↓reduceIte, ival] at hprod_sign ⊢
      have hneg_pos : (-p.lo.toU256).toInt = -(p.lo.toNat : Int) := by
        rw [← Limbs4.toU256_toNat]; exact u256_neg_toInt_of_lt p.lo.toU256 hzlt255
      rw [limbs_iNeg_refines, I256.neg, hneg_pos, hprod_sign]
    · have hflf : (xNeg != yNeg) = false := Bool.eq_false_iff.mpr hfl
      rw [hflf] at hprod_sign ⊢
      simp only [Bool.false_eq_true, ↓reduceIte, ival] at hprod_sign ⊢
      rw [hztoInt, hprod_sign]

theorem limbs_iZero_refines : Limbs4.iZero.toU256 = I256.zero := limbs_zero_refines

theorem limbs_iMulOverflow_refines (x y : Limbs4) :
    let (r, ovf) := Limbs4.iMulOverflow x y
    ovf = false → ival r.toU256 = ival x.toU256 * ival y.toU256 := by
  unfold Limbs4.iMulOverflow
  by_cases hz : x.isZero || y.isZero
  · simp only [hz, ↓reduceIte]
    intro _
    rw [limbs_isZero_refines, limbs_isZero_refines] at hz
    have hxy : ival x.toU256 = 0 ∨ ival y.toU256 = 0 := by
      simp only [Bool.or_eq_true, U256.isZero, beq_iff_eq] at hz
      rcases hz with h | h
      · left; rw [ival, h]; exact BitVec.toInt_zero
      · right; rw [ival, h]; exact BitVec.toInt_zero
    have hz0 : Limbs4.iZero.toU256.toInt = 0 := by
      have : Limbs4.iZero.toU256 = 0#256 := limbs_zero_refines
      rw [this]; exact BitVec.toInt_zero
    rcases hxy with h | h
    · rw [h]; simp only [ival, hz0, Int.zero_mul]
    · rw [h]; simp only [ival, hz0, Int.mul_zero]
  · simp only [hz, Bool.false_eq_true, ↓reduceIte]
    intro hovf
    exact iMulOverflow_nonzero_aux x y
      (if x.iIsNeg then x.iNeg else x)
      (if y.iIsNeg then y.iNeg else y)
      (Limbs4.umul (if x.iIsNeg then x.iNeg else x) (if y.iIsNeg then y.iNeg else y))
      x.iIsNeg y.iIsNeg rfl rfl rfl rfl rfl hovf

end GnoLean
