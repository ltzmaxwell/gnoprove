import Lean
import Lean.Util.CollectAxioms
import GnoLean.BitVec256
import GnoLean.Limbs
import GnoLean.BitMath
import GnoLean.TickMath

/-!
# GnoLean.CheckAxioms — Zero-`sorry` / Zero-extra-axiom checker & differential evaluator

Executable (`lake exe check-axioms`) for the gnoprove Hybrid Viper+Z3 / Lean 4
architecture:
  1. Default mode: loads the compiled `GnoLean` environment, inspects every
     exported theorem via `Lean.collectAxioms`, and fails (exit 1) if any theorem
     is missing or depends on `sorryAx` or any axiom outside Lean's three
     standard axioms (`propext`, `Classical.choice`, `Quot.sound`).
     Prints machine-readable:
       `THEOREM <premise> <leanName> <proofLevel> <leanFile>`
       `STMT <premise> <printedType>`
     for cryptographic manifest binding in `gnoprove -emit-lean-manifest`.
  2. `--diff-eval` mode: evaluates `uint256`, `int256`, `consts`, `bit_math`,
     and `tick_math` vectors on stdin (using the `[4]uint64` `Limbs4` ops for
     limb-modeled operations and `U256`/`I256` for `udivrem`-based divisions)
     for bit-for-bit parity testing against the real GnoVM.
-/

open Lean

/-- Standard Lean 4 axioms permitted in machine-checked theorems. -/
def allowedAxioms : List Name :=
  [`propext, `Classical.choice, `Quot.sound]

structure TheoremCheck where
  premise    : String
  thmName    : Name
  proofLevel : String -- "limb-refinement" | "bitvec-model"
  leanFile   : String

/-- Mapping from `gnoprove` Viper premise identifier (or standalone Lean target)
    to its kernel-checked theorem in `GnoLean`, with honest proof-level tagging. -/
def checkedTheorems : List TheoremCheck := [
  -- consts_math.spec (6/6 proved at [4]uint64 limb-literal level)
  { premise := "consts_MinSqrtRatio",          thmName := `GnoLean.limbs_consts_MinSqrtRatio,       proofLevel := "limb-refinement", leanFile := "lean/GnoLean/Limbs.lean" },
  { premise := "consts_MaxSqrtRatio",          thmName := `GnoLean.limbs_consts_MaxSqrtRatio,       proofLevel := "limb-refinement", leanFile := "lean/GnoLean/Limbs.lean" },
  { premise := "consts_Q96",                   thmName := `GnoLean.limbs_consts_Q96,                proofLevel := "limb-refinement", leanFile := "lean/GnoLean/Limbs.lean" },
  { premise := "consts_Max160",                thmName := `GnoLean.limbs_consts_Max160,             proofLevel := "limb-refinement", leanFile := "lean/GnoLean/Limbs.lean" },
  { premise := "consts_MaxInt256",             thmName := `GnoLean.limbs_consts_MaxInt256,          proofLevel := "limb-refinement", leanFile := "lean/GnoLean/Limbs.lean" },
  { premise := "consts_MaxUint128",            thmName := `GnoLean.limbs_consts_MaxUint128,         proofLevel := "limb-refinement", leanFile := "lean/GnoLean/Limbs.lean" },
  -- u256_math.spec: uint256 [4]uint64 limb-refinement proved (14)
  { premise := "uint256_Zero",                 thmName := `GnoLean.limbs_zero_refines,              proofLevel := "limb-refinement", leanFile := "lean/GnoLean/Limbs.lean" },
  { premise := "uint256_NewUint",              thmName := `GnoLean.limbs_newUint_refines,           proofLevel := "limb-refinement", leanFile := "lean/GnoLean/Limbs.lean" },
  { premise := "uint256_Uint_Add",             thmName := `GnoLean.limbs_add_refines,               proofLevel := "limb-refinement", leanFile := "lean/GnoLean/Limbs.lean" },
  { premise := "uint256_Uint_AddOverflow",     thmName := `GnoLean.limbs_addOverflow_refines,       proofLevel := "limb-refinement", leanFile := "lean/GnoLean/Limbs.lean" },
  { premise := "uint256_Uint_Mul",             thmName := `GnoLean.limbs_mul_refines,               proofLevel := "limb-refinement", leanFile := "lean/GnoLean/Limbs.lean" },
  { premise := "uint256_Uint_Lsh",             thmName := `GnoLean.limbs_lsh96_refines,             proofLevel := "limb-refinement", leanFile := "lean/GnoLean/Limbs.lean" },
  { premise := "uint256_Uint_Sub",             thmName := `GnoLean.limbs_sub_refines,               proofLevel := "limb-refinement", leanFile := "lean/GnoLean/Limbs.lean" },
  { premise := "uint256_Uint_IsZero",          thmName := `GnoLean.limbs_isZero_refines,            proofLevel := "limb-refinement", leanFile := "lean/GnoLean/Limbs.lean" },
  { premise := "uint256_Uint_Eq",              thmName := `GnoLean.limbs_eq_refines,                proofLevel := "limb-refinement", leanFile := "lean/GnoLean/Limbs.lean" },
  { premise := "uint256_Uint_Lt",              thmName := `GnoLean.limbs_lt_refines,                proofLevel := "limb-refinement", leanFile := "lean/GnoLean/Limbs.lean" },
  { premise := "uint256_Uint_Lte",             thmName := `GnoLean.limbs_lte_refines,               proofLevel := "limb-refinement", leanFile := "lean/GnoLean/Limbs.lean" },
  { premise := "uint256_Uint_Gt",              thmName := `GnoLean.limbs_gt_refines,                proofLevel := "limb-refinement", leanFile := "lean/GnoLean/Limbs.lean" },
  { premise := "uint256_Uint_Gte",             thmName := `GnoLean.limbs_gte_refines,               proofLevel := "limb-refinement", leanFile := "lean/GnoLean/Limbs.lean" },
  { premise := "uint256_Uint_Uint64WithOverflow", thmName := `GnoLean.limbs_uint64WithOverflow_refines, proofLevel := "limb-refinement", leanFile := "lean/GnoLean/Limbs.lean" },
  -- u256_math.spec: uint256 BitVec-quotient model for udivrem divisions (4; diff-tested on GnoVM)
  { premise := "uint256_MulDiv",               thmName := `GnoLean.spec_uint256_MulDiv,             proofLevel := "bitvec-model",    leanFile := "lean/GnoLean/BitVec256.lean" },
  { premise := "uint256_MulDivRoundingUp",     thmName := `GnoLean.spec_uint256_MulDivRoundingUp,   proofLevel := "bitvec-model",    leanFile := "lean/GnoLean/BitVec256.lean" },
  { premise := "uint256_DivRoundingUp",        thmName := `GnoLean.spec_uint256_DivRoundingUp,      proofLevel := "bitvec-model",    leanFile := "lean/GnoLean/BitVec256.lean" },
  { premise := "uint256_Uint_Div",             thmName := `GnoLean.spec_uint256_Uint_Div,           proofLevel := "bitvec-model",    leanFile := "lean/GnoLean/BitVec256.lean" },
  -- u256_math.spec: int256 [4]uint64 limb-refinement proved (11)
  { premise := "int256_Zero",                  thmName := `GnoLean.limbs_iZero_refines,             proofLevel := "limb-refinement", leanFile := "lean/GnoLean/Limbs.lean" },
  { premise := "int256_NewInt",                thmName := `GnoLean.limbs_iNewInt_refines,           proofLevel := "limb-refinement", leanFile := "lean/GnoLean/Limbs.lean" },
  { premise := "int256_FromUint256",           thmName := `GnoLean.limbs_iFromUint256_refines,      proofLevel := "limb-refinement", leanFile := "lean/GnoLean/Limbs.lean" },
  { premise := "int256_Int_IsNeg",             thmName := `GnoLean.limbs_iIsNeg_refines,            proofLevel := "limb-refinement", leanFile := "lean/GnoLean/Limbs.lean" },
  { premise := "int256_Int_Abs",               thmName := `GnoLean.limbs_iAbs_refines,              proofLevel := "limb-refinement", leanFile := "lean/GnoLean/Limbs.lean" },
  { premise := "int256_Int_MulOverflow",       thmName := `GnoLean.limbs_iMulOverflow_refines,      proofLevel := "limb-refinement", leanFile := "lean/GnoLean/Limbs.lean" },
  { premise := "int256_Int_IsInt64",           thmName := `GnoLean.limbs_iIsInt64_refines,          proofLevel := "limb-refinement", leanFile := "lean/GnoLean/Limbs.lean" },
  { premise := "int256_Int_Int64",             thmName := `GnoLean.limbs_iInt64_refines,            proofLevel := "limb-refinement", leanFile := "lean/GnoLean/Limbs.lean" },
  { premise := "int256_Int_Gt",                thmName := `GnoLean.limbs_iGt_refines,               proofLevel := "limb-refinement", leanFile := "lean/GnoLean/Limbs.lean" },
  { premise := "int256_Int_Lt",                thmName := `GnoLean.limbs_iLt_refines,               proofLevel := "limb-refinement", leanFile := "lean/GnoLean/Limbs.lean" },
  { premise := "int256_Int_Neg",               thmName := `GnoLean.limbs_iNeg_refines,              proofLevel := "limb-refinement", leanFile := "lean/GnoLean/Limbs.lean" },
  -- u256_math.spec: int256 BitVec-quotient model for udivrem division (1; diff-tested on GnoVM)
  { premise := "int256_Int_Div",               thmName := `GnoLean.spec_int256_Int_Div,             proofLevel := "bitvec-model",    leanFile := "lean/GnoLean/BitVec256.lean" },
  -- Extra [4]uint64 512-bit product & MulDiv hi-word overflow theorems (2)
  { premise := "uint256_umul_512",             thmName := `GnoLean.limbs_umul_exact,                proofLevel := "limb-refinement", leanFile := "lean/GnoLean/Limbs.lean" },
  { premise := "uint256_MulDiv_hiOverflow",    thmName := `GnoLean.limbs_mulDiv_hiOverflow_iff,     proofLevel := "limb-refinement", leanFile := "lean/GnoLean/Limbs.lean" },
  -- Standalone BitVec256 algebraic spec theorems (checked alongside limb refinement)
  { premise := "spec_uint256_Uint_Add",        thmName := `GnoLean.spec_uint256_Uint_Add,           proofLevel := "bitvec-model",    leanFile := "lean/GnoLean/BitVec256.lean" },
  { premise := "spec_uint256_Uint_AddOverflow",thmName := `GnoLean.spec_uint256_Uint_AddOverflow,   proofLevel := "bitvec-model",    leanFile := "lean/GnoLean/BitVec256.lean" },
  { premise := "spec_uint256_Uint_Sub",        thmName := `GnoLean.spec_uint256_Uint_Sub,           proofLevel := "bitvec-model",    leanFile := "lean/GnoLean/BitVec256.lean" },
  { premise := "spec_uint256_Uint_Lsh",        thmName := `GnoLean.spec_uint256_Uint_Lsh,           proofLevel := "bitvec-model",    leanFile := "lean/GnoLean/BitVec256.lean" },
  { premise := "spec_int256_Int_MulOverflow",  thmName := `GnoLean.spec_int256_Int_MulOverflow,     proofLevel := "bitvec-model",    leanFile := "lean/GnoLean/BitVec256.lean" },
  { premise := "spec_int256_Int_Abs",          thmName := `GnoLean.spec_int256_Int_Abs,             proofLevel := "bitvec-model",    leanFile := "lean/GnoLean/BitVec256.lean" },
  { premise := "spec_int256_Int_Neg",          thmName := `GnoLean.spec_int256_Int_Neg,             proofLevel := "bitvec-model",    leanFile := "lean/GnoLean/BitVec256.lean" },
  -- Standalone Lean proofs of bit_math.gno & tick_math.gno (17)
  { premise := "BitMathMostSignificantBit_none",  thmName := `GnoLean.bitMathMostSignificantBit_none_iff,   proofLevel := "bitvec-model", leanFile := "lean/GnoLean/BitMath.lean" },
  { premise := "BitMathMostSignificantBit",       thmName := `GnoLean.bitMathMostSignificantBit_spec,       proofLevel := "bitvec-model", leanFile := "lean/GnoLean/BitMath.lean" },
  { premise := "BitMathLeastSignificantBit_none", thmName := `GnoLean.bitMathLeastSignificantBit_none_iff,  proofLevel := "bitvec-model", leanFile := "lean/GnoLean/BitMath.lean" },
  { premise := "BitMathLeastSignificantBit",      thmName := `GnoLean.bitMathLeastSignificantBit_spec,      proofLevel := "bitvec-model", leanFile := "lean/GnoLean/BitMath.lean" },
  { premise := "TickMathGetSqrtRatioAtTick",      thmName := `GnoLean.tickMathGetSqrtRatioAtTick_noOverflow,proofLevel := "bitvec-model", leanFile := "lean/GnoLean/TickMath.lean" },
  { premise := "TickMathGetSqrtRatioAtTick_min",  thmName := `GnoLean.tickMathGetSqrtRatioAtTick_min,       proofLevel := "bitvec-model", leanFile := "lean/GnoLean/TickMath.lean" },
  { premise := "TickMathGetSqrtRatioAtTick_zero", thmName := `GnoLean.tickMathGetSqrtRatioAtTick_zero,      proofLevel := "bitvec-model", leanFile := "lean/GnoLean/TickMath.lean" },
  { premise := "TickMathGetSqrtRatioAtTick_max",  thmName := `GnoLean.tickMathGetSqrtRatioAtTick_max,       proofLevel := "bitvec-model", leanFile := "lean/GnoLean/TickMath.lean" },
  { premise := "TickMathGetSqrtRatioAtTick_lo",   thmName := `GnoLean.tickMathGetSqrtRatioAtTick_outOfRange_lo, proofLevel := "bitvec-model", leanFile := "lean/GnoLean/TickMath.lean" },
  { premise := "TickMathGetSqrtRatioAtTick_hi",   thmName := `GnoLean.tickMathGetSqrtRatioAtTick_outOfRange_hi, proofLevel := "bitvec-model", leanFile := "lean/GnoLean/TickMath.lean" },
  { premise := "TickMathGetTickAtSqrtRatio_loop", thmName := `GnoLean.tickMathLog2Loop_noOverflow,          proofLevel := "bitvec-model", leanFile := "lean/GnoLean/TickMath.lean" },
  { premise := "TickMath_roundtrip_min",          thmName := `GnoLean.tickMath_roundtrip_min,               proofLevel := "bitvec-model", leanFile := "lean/GnoLean/TickMath.lean" },
  { premise := "TickMath_roundtrip_neg100000",    thmName := `GnoLean.tickMath_roundtrip_neg100000,         proofLevel := "bitvec-model", leanFile := "lean/GnoLean/TickMath.lean" },
  { premise := "TickMath_roundtrip_neg1",         thmName := `GnoLean.tickMath_roundtrip_neg1,              proofLevel := "bitvec-model", leanFile := "lean/GnoLean/TickMath.lean" },
  { premise := "TickMath_roundtrip_zero",         thmName := `GnoLean.tickMath_roundtrip_zero,              proofLevel := "bitvec-model", leanFile := "lean/GnoLean/TickMath.lean" },
  { premise := "TickMath_roundtrip_one",          thmName := `GnoLean.tickMath_roundtrip_one,               proofLevel := "bitvec-model", leanFile := "lean/GnoLean/TickMath.lean" },
  { premise := "TickMath_roundtrip_pos100000",    thmName := `GnoLean.tickMath_roundtrip_pos100000,         proofLevel := "bitvec-model", leanFile := "lean/GnoLean/TickMath.lean" },
  { premise := "TickMath_roundtrip_maxMinus1",    thmName := `GnoLean.tickMath_roundtrip_maxMinus1,         proofLevel := "bitvec-model", leanFile := "lean/GnoLean/TickMath.lean" }
]

def limbsOfNat (n : Nat) : GnoLean.Limbs4 := GnoLean.Limbs4.ofU256 (BitVec.ofNat 256 n)
def limbsOfInt (i : Int) : GnoLean.Limbs4 := GnoLean.Limbs4.ofU256 (BitVec.ofInt 256 i)
def boolStr (b : Bool) : String := if b then "true" else "false"

partial def runDiffEval : IO UInt32 := do
  let stdin ← IO.getStdin
  let mut done := false
  while !done do
    let line ← stdin.getLine
    if line.isEmpty then
      done := true
    else
      let parts := line.trimAscii.toString.splitOn " "
      match parts with
      -- bit_math & tick_math
      | ["msb", dec] =>
        match dec.toNat? with
        | some n =>
          match GnoLean.bitMathMostSignificantBit (BitVec.ofNat 256 n) with
          | some k => IO.println s!"{k}"
          | none   => IO.println "PANIC"
        | none => IO.println "ERR_PARSE"
      | ["lsb", dec] =>
        match dec.toNat? with
        | some n =>
          match GnoLean.bitMathLeastSignificantBit (BitVec.ofNat 256 n) with
          | some k => IO.println s!"{k}"
          | none   => IO.println "PANIC"
        | none => IO.println "ERR_PARSE"
      | ["sqrt", dec] =>
        match dec.toInt? with
        | some t =>
          match GnoLean.tickMathGetSqrtRatioAtTick t with
          | some r => IO.println s!"{r.toNat}"
          | none   => IO.println "PANIC"
        | none => IO.println "ERR_PARSE"
      | ["tick", dec] =>
        match dec.toNat? with
        | some n =>
          match GnoLean.tickMathGetTickAtSqrtRatio (BitVec.ofNat 256 n) with
          | some t => IO.println s!"{t}"
          | none   => IO.println "PANIC"
        | none => IO.println "ERR_PARSE"
      -- consts (6) — evaluated via exact [4]uint64 Limbs4 literals
      | ["const", name] =>
        match name with
        | "MinSqrtRatio" => IO.println s!"{GnoLean.LIMBS_MIN_SQRT_RATIO.toNat}"
        | "MaxSqrtRatio" => IO.println s!"{GnoLean.LIMBS_MAX_SQRT_RATIO.toNat}"
        | "Q96"          => IO.println s!"{GnoLean.LIMBS_Q96.toNat}"
        | "Max160"       => IO.println s!"{GnoLean.LIMBS_MAX_160.toNat}"
        | "MaxInt256"    => IO.println s!"{GnoLean.LIMBS_MAX_INT256.toNat}"
        | "MaxUint128"   => IO.println s!"{GnoLean.LIMBS_MAX_UINT128.toNat}"
        | _              => IO.println "ERR_CONST"
      -- uint256 [4]uint64 limb ops
      | ["u_zero"] => IO.println s!"{GnoLean.Limbs4.zero.toNat}"
      | ["u_new", a] =>
        match a.toNat? with
        | some n => IO.println s!"{(GnoLean.Limbs4.newUint (UInt64.ofNat n)).toNat}"
        | none   => IO.println "ERR_PARSE"
      | ["u_add", a, b] =>
        match a.toNat?, b.toNat? with
        | some x, some y => IO.println s!"{(GnoLean.Limbs4.add (limbsOfNat x) (limbsOfNat y)).toNat}"
        | _, _ => IO.println "ERR_PARSE"
      | ["u_addovf", a, b] =>
        match a.toNat?, b.toNat? with
        | some x, some y =>
          let (r, ovf) := GnoLean.Limbs4.addOverflow (limbsOfNat x) (limbsOfNat y)
          IO.println s!"{r.toNat},{boolStr ovf}"
        | _, _ => IO.println "ERR_PARSE"
      | ["u_sub", a, b] =>
        match a.toNat?, b.toNat? with
        | some x, some y => IO.println s!"{(GnoLean.Limbs4.sub (limbsOfNat x) (limbsOfNat y)).toNat}"
        | _, _ => IO.println "ERR_PARSE"
      | ["u_mul", a, b] =>
        match a.toNat?, b.toNat? with
        | some x, some y => IO.println s!"{(GnoLean.Limbs4.mul (limbsOfNat x) (limbsOfNat y)).toNat}"
        | _, _ => IO.println "ERR_PARSE"
      | ["u_lsh96", a] =>
        match a.toNat? with
        | some x => IO.println s!"{(limbsOfNat x).lsh96.toNat}"
        | none => IO.println "ERR_PARSE"
      | ["u_iszero", a] =>
        match a.toNat? with
        | some x => IO.println (boolStr (limbsOfNat x).isZero)
        | none => IO.println "ERR_PARSE"
      | ["u_eq", a, b] =>
        match a.toNat?, b.toNat? with
        | some x, some y => IO.println (boolStr ((limbsOfNat x).eq (limbsOfNat y)))
        | _, _ => IO.println "ERR_PARSE"
      | ["u_lt", a, b] =>
        match a.toNat?, b.toNat? with
        | some x, some y => IO.println (boolStr ((limbsOfNat x).lt (limbsOfNat y)))
        | _, _ => IO.println "ERR_PARSE"
      | ["u_lte", a, b] =>
        match a.toNat?, b.toNat? with
        | some x, some y => IO.println (boolStr ((limbsOfNat x).lte (limbsOfNat y)))
        | _, _ => IO.println "ERR_PARSE"
      | ["u_gt", a, b] =>
        match a.toNat?, b.toNat? with
        | some x, some y => IO.println (boolStr ((limbsOfNat x).gt (limbsOfNat y)))
        | _, _ => IO.println "ERR_PARSE"
      | ["u_gte", a, b] =>
        match a.toNat?, b.toNat? with
        | some x, some y => IO.println (boolStr ((limbsOfNat x).gte (limbsOfNat y)))
        | _, _ => IO.println "ERR_PARSE"
      | ["u_u64ovf", a] =>
        match a.toNat? with
        | some x =>
          let (v, ovf) := (limbsOfNat x).uint64WithOverflow
          IO.println s!"{v.toNat},{boolStr ovf}"
        | none => IO.println "ERR_PARSE"
      -- uint256 udivrem-based ops (BitVec 256 / Nat quotient model)
      | ["u_div", a, b] =>
        match a.toNat?, b.toNat? with
        | some x, some y =>
          if y == 0 then IO.println "PANIC"
          else IO.println s!"{(GnoLean.U256.div (BitVec.ofNat 256 x) (BitVec.ofNat 256 y)).toNat}"
        | _, _ => IO.println "ERR_PARSE"
      | ["u_divup", a, b] =>
        match a.toNat?, b.toNat? with
        | some x, some y =>
          match GnoLean.U256.divRoundingUp (BitVec.ofNat 256 x) (BitVec.ofNat 256 y) with
          | some r => IO.println s!"{r.toNat}"
          | none   => IO.println "PANIC"
        | _, _ => IO.println "ERR_PARSE"
      | ["u_muldiv", a, b, d] =>
        match a.toNat?, b.toNat?, d.toNat? with
        | some x, some y, some z =>
          match GnoLean.U256.mulDiv (BitVec.ofNat 256 x) (BitVec.ofNat 256 y) (BitVec.ofNat 256 z) with
          | some r => IO.println s!"{r.toNat}"
          | none   => IO.println "PANIC"
        | _, _, _ => IO.println "ERR_PARSE"
      | ["u_muldivup", a, b, d] =>
        match a.toNat?, b.toNat?, d.toNat? with
        | some x, some y, some z =>
          match GnoLean.U256.mulDivRoundingUp (BitVec.ofNat 256 x) (BitVec.ofNat 256 y) (BitVec.ofNat 256 z) with
          | some r => IO.println s!"{r.toNat}"
          | none   => IO.println "PANIC"
        | _, _, _ => IO.println "ERR_PARSE"
      -- int256 [4]uint64 limb ops
      | ["i_zero"] => IO.println s!"{GnoLean.Limbs4.iZero.toU256.toInt}"
      | ["i_new", a] =>
        match a.toInt? with
        | some n => IO.println s!"{(GnoLean.Limbs4.iNewInt (Int64.ofInt n)).toU256.toInt}"
        | none => IO.println "ERR_PARSE"
      | ["i_fromu256", a] =>
        match a.toNat? with
        | some x =>
          match GnoLean.Limbs4.iFromUint256 (limbsOfNat x) with
          | some r => IO.println s!"{r.toU256.toInt}"
          | none   => IO.println "PANIC"
        | none => IO.println "ERR_PARSE"
      | ["i_isneg", a] =>
        match a.toInt? with
        | some x => IO.println (boolStr (limbsOfInt x).iIsNeg)
        | none => IO.println "ERR_PARSE"
      | ["i_abs", a] =>
        match a.toInt? with
        | some x =>
          match (limbsOfInt x).iAbs with
          | some r => IO.println s!"{r.toNat}"
          | none   => IO.println "PANIC"
        | none => IO.println "ERR_PARSE"
      | ["i_mulovf", a, b] =>
        match a.toInt?, b.toInt? with
        | some x, some y =>
          let (r, ovf) := GnoLean.Limbs4.iMulOverflow (limbsOfInt x) (limbsOfInt y)
          IO.println s!"{r.toU256.toInt},{boolStr ovf}"
        | _, _ => IO.println "ERR_PARSE"
      | ["i_isint64", a] =>
        match a.toInt? with
        | some x => IO.println (boolStr (limbsOfInt x).iIsInt64)
        | none => IO.println "ERR_PARSE"
      | ["i_int64", a] =>
        match a.toInt? with
        | some x =>
          match (limbsOfInt x).iInt64 with
          | some r => IO.println s!"{r.toInt}"
          | none   => IO.println "PANIC"
        | none => IO.println "ERR_PARSE"
      | ["i_gt", a, b] =>
        match a.toInt?, b.toInt? with
        | some x, some y => IO.println (boolStr ((limbsOfInt x).iGt (limbsOfInt y)))
        | _, _ => IO.println "ERR_PARSE"
      | ["i_lt", a, b] =>
        match a.toInt?, b.toInt? with
        | some x, some y => IO.println (boolStr ((limbsOfInt x).iLt (limbsOfInt y)))
        | _, _ => IO.println "ERR_PARSE"
      | ["i_neg", a] =>
        match a.toInt? with
        | some x => IO.println s!"{(limbsOfInt x).iNeg.toU256.toInt}"
        | none => IO.println "ERR_PARSE"
      -- int256 udivrem-based op
      | ["i_div", a, b] =>
        match a.toInt?, b.toInt? with
        | some x, some y =>
          match GnoLean.I256.div (BitVec.ofInt 256 x) (BitVec.ofInt 256 y) with
          | some r => IO.println s!"{r.toInt}"
          | none   => IO.println "PANIC"
        | _, _ => IO.println "ERR_PARSE"
      | [""] => pure ()
      | _ => IO.println s!"ERR_CMD {line.trimAscii}"
  return 0

def runCheckAxioms : IO UInt32 := do
  initSearchPath (← findSysroot)
  let env ← importModules #[{ module := `GnoLean }] {}
  let mut bad := 0
  for item in checkedTheorems do
    match env.find? item.thmName with
    | none =>
      IO.eprintln s!"FAIL: missing theorem {item.thmName} (for {item.premise})"
      bad := bad + 1
    | some ci =>
      let (axs, _) ← Core.CoreM.toIO (Lean.collectAxioms item.thmName) { fileName := "", fileMap := default } { env }
      let extra := axs.toList.filter fun ax => !allowedAxioms.contains ax
      if !extra.isEmpty then
        IO.eprintln s!"FAIL: {item.thmName} uses disallowed axioms: {extra}"
        bad := bad + 1
      else
        let tyStr := (toString ci.type).replace "\n" " "
        IO.println s!"THEOREM {item.premise} {item.thmName} {item.proofLevel} {item.leanFile}"
        IO.println s!"STMT {item.premise} {tyStr}"
  if bad > 0 then
    IO.eprintln s!"FAILED: {bad} theorem(s) missing or used disallowed axioms"
    return 1
  IO.println s!"OK: checked {checkedTheorems.length} theorems, 0 with sorry or extra axioms"
  return 0

def main (args : List String) : IO UInt32 := do
  if args.contains "--diff-eval" then
    runDiffEval
  else
    runCheckAxioms
