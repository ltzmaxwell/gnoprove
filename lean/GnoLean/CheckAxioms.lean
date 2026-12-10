import Lean
import Lean.Util.CollectAxioms
import GnoLean.BitVec256
import GnoLean.BitMath
import GnoLean.TickMath

/-!
# GnoLean.CheckAxioms — Zero-`sorry` / Zero-extra-axiom checker & differential evaluator

Executable (`lake exe check-axioms`) for the gnoprove Hybrid Viper+Z3 / Lean 4
architecture:
  1. Default mode: loads the compiled `GnoLean` environment, inspects every
     exported soundness theorem via `Lean.collectAxioms`, and fails (exit 1)
     if any theorem depends on `sorryAx` or any axiom outside Lean's three
     standard axioms (`propext`, `Classical.choice`, `Quot.sound`).
     Prints machine-readable `THEOREM <premise> <leanName>` lines for manifest
     binding.
  2. `--diff-eval` mode: reads `msb <dec>`, `lsb <dec>`, `sqrt <tick>`,
     `tick <dec>` commands on stdin and prints exact results (or `PANIC`) for
     differential parity testing against the real GnoVM.
-/

open Lean

/-- Standard Lean 4 axioms permitted in machine-checked theorems. -/
def allowedAxioms : List Name :=
  [`propext, `Classical.choice, `Quot.sound]

/-- Mapping from `gnoprove` Viper premise identifier (or standalone Lean target)
    to its kernel-checked theorem in `GnoLean`. -/
def checkedTheorems : List (String × Name) := [
  -- consts_math.spec (6)
  ("consts_MinSqrtRatio",          `GnoLean.spec_consts_MinSqrtRatio),
  ("consts_MaxSqrtRatio",          `GnoLean.spec_consts_MaxSqrtRatio),
  ("consts_Q96",                   `GnoLean.spec_consts_Q96),
  ("consts_Max160",                `GnoLean.spec_consts_Max160),
  ("consts_MaxInt256",             `GnoLean.spec_consts_MaxInt256),
  ("consts_MaxUint128",            `GnoLean.spec_consts_MaxUint128),
  -- u256_math.spec: uint256 (18)
  ("uint256_Zero",                 `GnoLean.spec_uint256_Zero),
  ("uint256_NewUint",              `GnoLean.spec_uint256_NewUint),
  ("uint256_MulDiv",               `GnoLean.spec_uint256_MulDiv),
  ("uint256_MulDivRoundingUp",     `GnoLean.spec_uint256_MulDivRoundingUp),
  ("uint256_DivRoundingUp",        `GnoLean.spec_uint256_DivRoundingUp),
  ("uint256_Uint_Add",             `GnoLean.spec_uint256_Uint_Add),
  ("uint256_Uint_AddOverflow",     `GnoLean.spec_uint256_Uint_AddOverflow),
  ("uint256_Uint_Mul",             `GnoLean.spec_uint256_Uint_Mul),
  ("uint256_Uint_Div",             `GnoLean.spec_uint256_Uint_Div),
  ("uint256_Uint_Lsh",             `GnoLean.spec_uint256_Uint_Lsh),
  ("uint256_Uint_Sub",             `GnoLean.spec_uint256_Uint_Sub),
  ("uint256_Uint_IsZero",          `GnoLean.spec_uint256_Uint_IsZero),
  ("uint256_Uint_Eq",              `GnoLean.spec_uint256_Uint_Eq),
  ("uint256_Uint_Lt",              `GnoLean.spec_uint256_Uint_Lt),
  ("uint256_Uint_Lte",             `GnoLean.spec_uint256_Uint_Lte),
  ("uint256_Uint_Gt",              `GnoLean.spec_uint256_Uint_Gt),
  ("uint256_Uint_Gte",             `GnoLean.spec_uint256_Uint_Gte),
  ("uint256_Uint_Uint64WithOverflow", `GnoLean.spec_uint256_Uint_Uint64WithOverflow),
  -- u256_math.spec: int256 (11)
  ("int256_Zero",                  `GnoLean.spec_int256_Zero),
  ("int256_NewInt",                `GnoLean.spec_int256_NewInt),
  ("int256_FromUint256",           `GnoLean.spec_int256_FromUint256),
  ("int256_Int_IsNeg",             `GnoLean.spec_int256_Int_IsNeg),
  ("int256_Int_Abs",               `GnoLean.spec_int256_Int_Abs),
  ("int256_Int_MulOverflow",       `GnoLean.spec_int256_Int_MulOverflow),
  ("int256_Int_Div",               `GnoLean.spec_int256_Int_Div),
  ("int256_Int_IsInt64",           `GnoLean.spec_int256_Int_IsInt64),
  ("int256_Int_Int64",             `GnoLean.spec_int256_Int_Int64),
  ("int256_Int_Gt",                `GnoLean.spec_int256_Int_Gt),
  ("int256_Int_Lt",                `GnoLean.spec_int256_Int_Lt),
  ("int256_Int_Neg",               `GnoLean.spec_int256_Int_Neg),
  -- Standalone Lean proofs of bit_math.gno & tick_math.gno (17)
  ("BitMathMostSignificantBit_none",  `GnoLean.bitMathMostSignificantBit_none_iff),
  ("BitMathMostSignificantBit",       `GnoLean.bitMathMostSignificantBit_spec),
  ("BitMathLeastSignificantBit_none", `GnoLean.bitMathLeastSignificantBit_none_iff),
  ("BitMathLeastSignificantBit",      `GnoLean.bitMathLeastSignificantBit_spec),
  ("TickMathGetSqrtRatioAtTick",      `GnoLean.tickMathGetSqrtRatioAtTick_noOverflow),
  ("TickMathGetSqrtRatioAtTick_min",  `GnoLean.tickMathGetSqrtRatioAtTick_min),
  ("TickMathGetSqrtRatioAtTick_zero", `GnoLean.tickMathGetSqrtRatioAtTick_zero),
  ("TickMathGetSqrtRatioAtTick_max",  `GnoLean.tickMathGetSqrtRatioAtTick_max),
  ("TickMathGetSqrtRatioAtTick_lo",   `GnoLean.tickMathGetSqrtRatioAtTick_outOfRange_lo),
  ("TickMathGetSqrtRatioAtTick_hi",   `GnoLean.tickMathGetSqrtRatioAtTick_outOfRange_hi),
  ("TickMathGetTickAtSqrtRatio_loop", `GnoLean.tickMathLog2Loop_noOverflow),
  ("TickMath_roundtrip_min",          `GnoLean.tickMath_roundtrip_min),
  ("TickMath_roundtrip_neg100000",    `GnoLean.tickMath_roundtrip_neg100000),
  ("TickMath_roundtrip_neg1",         `GnoLean.tickMath_roundtrip_neg1),
  ("TickMath_roundtrip_zero",         `GnoLean.tickMath_roundtrip_zero),
  ("TickMath_roundtrip_one",          `GnoLean.tickMath_roundtrip_one),
  ("TickMath_roundtrip_pos100000",    `GnoLean.tickMath_roundtrip_pos100000),
  ("TickMath_roundtrip_maxMinus1",    `GnoLean.tickMath_roundtrip_maxMinus1)
]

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
      | [""] => pure ()
      | _ => IO.println s!"ERR_CMD {line.trimAscii}"
  return 0

def runCheckAxioms : IO UInt32 := do
  initSearchPath (← findSysroot)
  let env ← importModules #[{ module := `GnoLean }] {}
  let mut bad := 0
  for (premise, thmName) in checkedTheorems do
    if env.find? thmName |>.isNone then
      IO.eprintln s!"FAIL: missing theorem {thmName} (for {premise})"
      bad := bad + 1
    else
      let (axs, _) ← Core.CoreM.toIO (Lean.collectAxioms thmName) { fileName := "", fileMap := default } { env }
      let extra := axs.toList.filter fun ax => !allowedAxioms.contains ax
      if !extra.isEmpty then
        IO.eprintln s!"FAIL: {thmName} uses disallowed axioms: {extra}"
        bad := bad + 1
      else
        IO.println s!"THEOREM {premise} {thmName}"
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
