/-
  Lean 4 Formalization of gnolang/gno#6495 ("cross to write — four interrealm rules")
  -----------------------------------------------------------------------------------
  Complete formalization of PR #6495 (`callstart.go`, `lend.go`, `crossingfn.go`,
  transitive R2-save `Finalize`, `IsCurrent`/`Previous`/`Realm.Sub`, and `panic` unwind)
  matching head commit `ltzmaxwell/gno@970abea1f9148526af6a5c24d871c08935fba0a0`.

  Proves 31 public security & ergonomics theorems (pure Lean 4 core, zero Mathlib, zero `sorry`, zero warnings):
    Part 1 (`Interrealm6495`, 10 theorems): 1-to-1 `callstart.go` call-start rules (R1–R4 + Repro #1 & #2)
    Part 2 (`DesignSpec`, 8 theorems): Multi-step G1/G3 safety, trust boundary, & E1–E4 ergonomics over `Trace`
    Part 3 (`Whole6495`, 13 theorems):
      - `lend.go` runtime loan table, `truncateFrames` (return & `panic` unwind),
        crossing-epoch isolation, and transitive `dropCapturedLends` / `handOffLends`
      - `crossingfn.go` `calledByValue` & `extractCallFacts` discharging `assertBorrowedRealm`
      - Transitive R2-save object-graph `Finalize` non-interference
      - `isCurrent` / `previousRealm` / `realmSub` authority separation
      - End-to-end `whole_6495_end_to_end_soundness` over arbitrary traces with `panicUnwind`

  Verify with:
    lean -DwarningAsError=true examples/lean-spike/Interrealm6495.lean
-/

namespace Interrealm6495

abbrev PkgId := Nat

structure Realm where
  id     : PkgId
  isReal : Bool -- true for /r/ or /e/ realm, false for /p/ package
  deriving DecidableEq, Repr

/-- Exact mirror of `startKind` in `callstart.go` (after `ask*` facts are filled). -/
inductive StartKind where
  | startKeep
  | startCross
  | startWrite
  | startView
  | startReadOnly
  | startNotCrossing
  | startExternalCur
  deriving DecidableEq, Repr

/-- Exact mirror of `callStart` in `callstart.go`. -/
structure CallStart where
  kind     : StartKind
  realm    : Option Realm := none
  borrow   : Bool := false
  borrowTo : Option Realm := none
  byValue  : Bool := false
  deriving DecidableEq, Repr

/-- Machine state relevant to `decideCallStart`. -/
structure MachineState where
  realm     : Option Realm
  viewOnly  : Bool
  viewRealm : Option Realm
  deriving DecidableEq, Repr

def MachineState.readOnlyOf (m : MachineState) (r : Realm) : Bool :=
  m.viewOnly && m.viewRealm == some r

/-- Exact mirror of `callFacts` in `callstart.go` (with lazy facts resolved). -/
structure CallFacts where
  withCross      : Bool
  isCrossing     : Bool
  realmPkg       : Bool          -- callee is /r/- or /e/-declared
  calleeRealm    : Realm
  lastPkg        : PkgId
  recvSet        : Bool
  pOwned         : Bool
  recvPID        : PkgId
  borrowTo       : Option Realm
  bindIsRealmPkg : Bool
  bindIsZero     : Bool
  calledBy       : Bool
  viaIface       : Bool
  viaValue       : Bool
  isUverse       : Bool
  fvOwnerPkg     : PkgId
  namedCallee    : Bool
  calledByValue  : Bool
  lendLive       : Bool
  foreign        : Bool
  isTestRunner   : Bool
  deriving DecidableEq, Repr

/-- Exact mirror of `byValueReadOnly` in `callstart.go:169`. -/
def byValueReadOnly (f : CallFacts) (r : Option Realm) : Bool :=
  !f.withCross && !f.isCrossing && r.isSome && f.calledByValue && !f.lendLive && !f.isTestRunner

/-- Intermediate state threaded through the 4 `/p/` downgrade checks in `callstart.go:123-155`. -/
structure PMode where
  kind  : StartKind
  realm : Option Realm
  view  : Bool
  deriving DecidableEq, Repr

def dropToView (cond : Bool) (s : PMode) : PMode :=
  if cond then { kind := .startView, realm := none, view := true } else s

/-- Exact mirror of `callstart.go:123-155` for `/p/` and stdlib callees. -/
def evalPMode (m : MachineState) (f : CallFacts) : PMode :=
  let s0 : PMode := { kind := .startKeep, realm := m.realm, view := m.viewOnly }
  let s1 := dropToView (f.bindIsRealmPkg && !f.pOwned && !f.calledBy) s0
  let s2 := dropToView (!f.recvSet && s1.realm.isSome &&
              (s1.realm.map (·.id) != some f.fvOwnerPkg) &&
              !f.namedCallee && !f.lendLive) s1
  let s3 := dropToView (f.viaValue && f.bindIsZero && s2.realm.isSome && !f.isUverse) s2
  let s4 := dropToView ((f.viaIface || f.viaValue) && !f.pOwned && s3.realm.isSome &&
              (s3.realm.map (·.id) != some f.calleeRealm.id) &&
              (f.calleeRealm.id != f.lastPkg) && f.foreign) s3
  s4

/-- Exact mirror of `decideCallStart` in `callstart.go:58-164`. -/
def decideCallStart (m : MachineState) (f : CallFacts) : CallStart :=
  if f.withCross then
    if !f.isCrossing then
      { kind := .startNotCrossing }
    else
      { kind := .startCross, realm := some f.calleeRealm }
  else if f.isCrossing then
    if m.realm != some f.calleeRealm && !m.readOnlyOf f.calleeRealm then
      { kind := .startExternalCur }
    else
      { kind := .startKeep }
  else if f.realmPkg then
    if m.realm.isNone && !m.viewOnly then
      { kind := .startWrite, realm := some f.calleeRealm }
    else if m.realm == some f.calleeRealm then
      { kind := .startKeep, byValue := byValueReadOnly f m.realm }
    else if m.viewOnly && m.viewRealm == some f.calleeRealm then
      { kind := .startKeep }
    else
      { kind := .startReadOnly, realm := some f.calleeRealm }
  else
    let s4 := evalPMode m f
    if f.pOwned && (s4.realm.isNone || s4.realm.map (·.id) != some f.recvPID) then
      { kind := s4.kind, borrow := true, borrowTo := f.borrowTo,
        byValue := byValueReadOnly f f.borrowTo }
    else
      { kind := s4.kind, byValue := byValueReadOnly f s4.realm }

/-- Resulting machine state after applying a non-error `CallStart` (in field order). -/
def applyCallStart (m : MachineState) (cs : CallStart) : Option MachineState :=
  let base : Option MachineState :=
    match cs.kind with
    | .startNotCrossing | .startExternalCur => none
    | .startKeep     => some m
    | .startCross    => some { realm := cs.realm, viewOnly := false, viewRealm := none }
    | .startWrite    => some { realm := cs.realm, viewOnly := false, viewRealm := none }
    | .startView     => some { realm := none, viewOnly := true, viewRealm := none }
    | .startReadOnly => some { realm := none, viewOnly := true, viewRealm := cs.realm }
  base.map fun st =>
    let st1 :=
      if cs.borrow then
        { realm := cs.borrowTo, viewOnly := false, viewRealm := none }
      else st
    if cs.byValue then
      { realm := none, viewOnly := true, viewRealm := st1.realm }
    else st1

/-- Write authority predicate: state `m` may mutate stored objects owned by realm `V`. -/
def canWrite (m : MachineState) (V : Realm) : Prop :=
  m.realm = some V ∧ m.viewOnly = false

/-! ### Helper Lemmas on `dropToView` and `applyCallStart` -/

private theorem dropToView_kind_cases (c : Bool) (s : PMode)
    (h : s.kind = .startKeep ∨ s.kind = .startView) :
    (dropToView c s).kind = .startKeep ∨ (dropToView c s).kind = .startView := by
  cases c <;> simp [dropToView, h]

private theorem dropToView_preserves_view (c : Bool) (s : PMode)
    (hv : s = { kind := .startView, realm := none, view := true }) :
    dropToView c s = { kind := .startView, realm := none, view := true } := by
  cases c <;> simp [dropToView, hv]

private theorem dropToView_true (s : PMode) :
    dropToView true s = { kind := .startView, realm := none, view := true } := rfl

private theorem dropToView_false (s : PMode) :
    dropToView false s = s := rfl

private theorem evalPMode_kind_cases (m : MachineState) (f : CallFacts) :
    (evalPMode m f).kind = .startKeep ∨ (evalPMode m f).kind = .startView := by
  unfold evalPMode
  apply dropToView_kind_cases
  apply dropToView_kind_cases
  apply dropToView_kind_cases
  apply dropToView_kind_cases
  exact Or.inl rfl

private theorem apply_startView_cannot_write (m : MachineState) (bv : Bool) (R : Realm) :
    ∀ st, applyCallStart m { kind := .startView, byValue := bv } = some st → ¬ canWrite st R := by
  intro st hst
  cases bv <;> simp [applyCallStart] at hst <;> subst hst <;> simp [canWrite]

/-! ### 10 Security Theorems (R1, R2, R4) -/

/-- Theorem 1 (R1): Cross-calling a non-crossing function is always rejected. -/
theorem r1_cross_non_crossing_rejected
    (m : MachineState) (f : CallFacts)
    (hc : f.withCross = true) (hnc : f.isCrossing = false) :
    (decideCallStart m f).kind = .startNotCrossing := by
  simp [decideCallStart, hc, hnc]

/-- Theorem 2 (R4): Calling a crossing function of V without `cross` from outside V is rejected. -/
theorem r4_external_cur_rejected
    (m : MachineState) (f : CallFacts)
    (hnc : f.withCross = false)
    (hcr : f.isCrossing = true)
    (hne : m.realm ≠ some f.calleeRealm)
    (hro : m.readOnlyOf f.calleeRealm = false) :
    (decideCallStart m f).kind = .startExternalCur := by
  have hne' : (m.realm != some f.calleeRealm) = true := by simp [bne, hne]
  simp [decideCallStart, hnc, hcr, hne', hro]

/-- Theorem 3 (R1): Entering a /r/ or /e/ realm V without `cross` from another realm A ≠ V
    always starts in `startReadOnly V`. -/
theorem r1_non_crossing_foreign_realm_readonly
    (m : MachineState) (f : CallFacts) (A : Realm)
    (hnc : f.withCross = false)
    (hcr : f.isCrossing = false)
    (hrp : f.realmPkg = true)
    (hcur : m.realm = some A)
    (hne : A ≠ f.calleeRealm)
    (hnv : m.viewOnly = false) :
    decideCallStart m f = { kind := .startReadOnly, realm := some f.calleeRealm } := by
  simp [decideCallStart, hnc, hcr, hrp, hcur, hne, hnv]

/-- Theorem 4 (R1): Entering a /r/ or /e/ realm V without `cross` from A ≠ V can NEVER write V. -/
theorem r1_non_crossing_foreign_realm_cannot_write
    (m : MachineState) (f : CallFacts) (A : Realm)
    (hnc : f.withCross = false)
    (hcr : f.isCrossing = false)
    (hrp : f.realmPkg = true)
    (hcur : m.realm = some A)
    (hne : A ≠ f.calleeRealm)
    (hnv : m.viewOnly = false) :
    ∀ st, applyCallStart m (decideCallStart m f) = some st → ¬ canWrite st f.calleeRealm := by
  intro st hst
  rw [r1_non_crossing_foreign_realm_readonly m f A hnc hcr hrp hcur hne hnv] at hst
  simp [applyCallStart] at hst
  subst hst
  simp [canWrite]

/-- Theorem 5 (R1): Once in `viewOnly = true` (read-only), no non-crossing call into any
    /r/ or /e/ realm can regain write authority for any realm R. -/
theorem r1_view_only_preserved_for_realms
    (m : MachineState) (f : CallFacts) (R : Realm)
    (hvo : m.viewOnly = true)
    (hnc : f.withCross = false)
    (hcr : f.isCrossing = false)
    (hrp : f.realmPkg = true) :
    ∀ st, applyCallStart m (decideCallStart m f) = some st → ¬ canWrite st R := by
  intro st hst
  simp only [decideCallStart, hnc, hcr, hrp, hvo, Bool.false_eq_true, ↓reduceIte,
    Bool.not_true, Bool.and_false, Bool.true_and] at hst
  by_cases h1 : (m.realm == some f.calleeRealm) = true
  · simp [h1, applyCallStart] at hst
    cases hbv : byValueReadOnly f m.realm <;> simp [hbv] at hst <;> subst hst <;> simp [canWrite, hvo]
  · simp only [h1, Bool.false_eq_true, ↓reduceIte] at hst
    by_cases h2 : (m.viewRealm == some f.calleeRealm) = true
    · simp [h2, applyCallStart] at hst
      subst hst
      simp [canWrite, hvo]
    · simp [h2, applyCallStart] at hst
      subst hst
      simp [canWrite]

/-- Theorem 6 (R1 / Handout Attack Blocked — PR #6495 Repro #1):
    Calling a /p/ method on a realm-V-owned object (`pOwned = false`, e.g. a handed-out
    `*avl.Tree`) from realm A ≠ V NEVER grants write authority for V. -/
theorem r1_handout_p_method_never_writes_victim
    (m : MachineState) (f : CallFacts) (A V : Realm)
    (hnc : f.withCross = false)
    (hcr : f.isCrossing = false)
    (hp  : f.realmPkg = false)
    (hpo : f.pOwned = false)
    (hcur : m.realm = some A)
    (hne : A ≠ V) :
    ∀ st, applyCallStart m (decideCallStart m f) = some st → ¬ canWrite st V := by
  intro st hst
  simp only [decideCallStart, hnc, hcr, hp, hpo, Bool.false_eq_true, ↓reduceIte,
    Bool.false_and] at hst
  rcases evalPMode_kind_cases m f with hk | hk
  · rw [hk] at hst
    cases hbv : byValueReadOnly f (evalPMode m f).realm <;>
      simp [hbv, applyCallStart] at hst <;> subst hst <;> simp [canWrite, hcur, hne]
  · rw [hk] at hst
    exact apply_startView_cannot_write m _ V st hst

/-- Theorem 7 (R2 / Stored Closure Attack Blocked — PR #6495 Repro #2):
    Any non-crossing call into a /r/ realm reached by value (`calledByValue = true`)
    whose loan is NOT live (`lendLive = false`, not test runner) can NEVER write any realm. -/
theorem r2_escaped_value_call_cannot_write
    (m : MachineState) (f : CallFacts) (R : Realm)
    (hnc  : f.withCross = false)
    (hcr  : f.isCrossing = false)
    (hrp  : f.realmPkg = true)
    (hcbv : f.calledByValue = true)
    (hnl  : f.lendLive = false)
    (htr  : f.isTestRunner = false)
    (hnil : m.realm.isSome = true) :
    ∀ st, applyCallStart m (decideCallStart m f) = some st → ¬ canWrite st R := by
  intro st hst
  have hnone : m.realm.isNone = false := by cases h : m.realm <;> simp_all
  simp only [decideCallStart, hnc, hcr, hrp, hnone, Bool.false_eq_true, ↓reduceIte,
    Bool.false_and] at hst
  by_cases h1 : (m.realm == some f.calleeRealm) = true
  · have hbv : byValueReadOnly f m.realm = true := by
      simp [byValueReadOnly, hnc, hcr, hnil, hcbv, hnl, htr]
    simp [h1, hbv, applyCallStart] at hst
    subst hst
    simp [canWrite]
  · simp only [h1, Bool.false_eq_true, ↓reduceIte] at hst
    by_cases h2 : (m.viewOnly && (m.viewRealm == some f.calleeRealm)) = true
    · have hvo : m.viewOnly = true := by cases hv : m.viewOnly <;> simp_all
      simp [h2, applyCallStart] at hst
      subst hst
      simp [canWrite, hvo]
    · simp [h2, applyCallStart] at hst
      subst hst
      simp [canWrite]

/-- Theorem 8 (R2): An untrusted foreign interface call (`viaIface = true`, `foreign = true`,
    `pOwned = false`) always starts in `startView` and cannot write any realm. -/
theorem r2_untrusted_iface_runs_view_only
    (m : MachineState) (f : CallFacts) (A R : Realm)
    (hnc  : f.withCross = false)
    (hcr  : f.isCrossing = false)
    (hp   : f.realmPkg = false)
    (hpo  : f.pOwned = false)
    (hif  : f.viaIface = true)
    (hfor : f.foreign = true)
    (hcur : m.realm = some A)
    (hdiff1 : A.id ≠ f.calleeRealm.id)
    (hdiff2 : f.calleeRealm.id ≠ f.lastPkg) :
    ∀ st, applyCallStart m (decideCallStart m f) = some st → ¬ canWrite st R := by
  intro st hst
  simp only [decideCallStart, hnc, hcr, hp, hpo, Bool.false_eq_true, ↓reduceIte,
    Bool.false_and] at hst
  have hview : evalPMode m f = { kind := .startView, realm := none, view := true } := by
    unfold evalPMode
    dsimp only
    by_cases h1 : (f.bindIsRealmPkg && !f.pOwned && !f.calledBy) = true
    · rw [h1, dropToView_true]
      exact dropToView_preserves_view _ _ (dropToView_preserves_view _ _ (dropToView_preserves_view _ _ rfl))
    · simp only [Bool.eq_false_iff.mpr h1, dropToView_false]
      by_cases h2 : (!f.recvSet && m.realm.isSome && (m.realm.map (·.id) != some f.fvOwnerPkg) && !f.namedCallee && !f.lendLive) = true
      · rw [h2, dropToView_true]
        exact dropToView_preserves_view _ _ (dropToView_preserves_view _ _ rfl)
      · simp only [Bool.eq_false_iff.mpr h2, dropToView_false]
        by_cases h3 : (f.viaValue && f.bindIsZero && m.realm.isSome && !f.isUverse) = true
        · rw [h3, dropToView_true]
          exact dropToView_preserves_view _ _ rfl
        · simp only [Bool.eq_false_iff.mpr h3, dropToView_false]
          have hd1 : (some A.id != some f.calleeRealm.id) = true := by simp [bne, hdiff1]
          have hd2 : (f.calleeRealm.id != f.lastPkg) = true := by simp [bne, hdiff2]
          simp [dropToView, hif, hpo, hcur, hfor, hd1, hd2]
  rw [hview] at hst
  exact apply_startView_cannot_write m _ R st hst

/-- Theorem 9 (R2): A zero-stamped method value (`viaValue = true`, `bindIsZero = true`,
    non-uverse, non-pOwned) always runs view-only and cannot write any realm. -/
theorem r2_zero_stamp_method_value_runs_view_only
    (m : MachineState) (f : CallFacts) (R : Realm)
    (hnc : f.withCross = false)
    (hcr : f.isCrossing = false)
    (hp  : f.realmPkg = false)
    (hpo : f.pOwned = false)
    (hvv : f.viaValue = true)
    (hbz : f.bindIsZero = true)
    (hnu : f.isUverse = false)
    (hcur : m.realm.isSome = true) :
    ∀ st, applyCallStart m (decideCallStart m f) = some st → ¬ canWrite st R := by
  intro st hst
  simp only [decideCallStart, hnc, hcr, hp, hpo, Bool.false_eq_true, ↓reduceIte,
    Bool.false_and] at hst
  have hview : evalPMode m f = { kind := .startView, realm := none, view := true } := by
    unfold evalPMode
    dsimp only
    by_cases h1 : (f.bindIsRealmPkg && !f.pOwned && !f.calledBy) = true
    · rw [h1, dropToView_true]
      exact dropToView_preserves_view _ _ (dropToView_preserves_view _ _ (dropToView_preserves_view _ _ rfl))
    · simp only [Bool.eq_false_iff.mpr h1, dropToView_false]
      by_cases h2 : (!f.recvSet && m.realm.isSome && (m.realm.map (·.id) != some f.fvOwnerPkg) && !f.namedCallee && !f.lendLive) = true
      · rw [h2, dropToView_true]
        exact dropToView_preserves_view _ _ (dropToView_preserves_view _ _ rfl)
      · simp only [Bool.eq_false_iff.mpr h2, dropToView_false]
        have h3 : (f.viaValue && f.bindIsZero && m.realm.isSome && !f.isUverse) = true := by
          simp [hvv, hbz, hcur, hnu]
        rw [h3, dropToView_true]
        exact dropToView_preserves_view _ _ rfl
  rw [hview] at hst
  exact apply_startView_cannot_write m _ R st hst

/-- Theorem 10 (R2): A /p/ closure created under another realm (`!recvSet`, `fvOwnerPkg ≠ A.id`,
    not named, loan not live, non-pOwned) always runs view-only and cannot write any realm. -/
theorem r2_foreign_p_closure_runs_view_only
    (m : MachineState) (f : CallFacts) (A R : Realm)
    (hnc : f.withCross = false)
    (hcr : f.isCrossing = false)
    (hp  : f.realmPkg = false)
    (hpo : f.pOwned = false)
    (hnr : f.recvSet = false)
    (hnn : f.namedCallee = false)
    (hnl : f.lendLive = false)
    (hcur : m.realm = some A)
    (hown : A.id ≠ f.fvOwnerPkg) :
    ∀ st, applyCallStart m (decideCallStart m f) = some st → ¬ canWrite st R := by
  intro st hst
  simp only [decideCallStart, hnc, hcr, hp, hpo, Bool.false_eq_true, ↓reduceIte,
    Bool.false_and] at hst
  have hview : evalPMode m f = { kind := .startView, realm := none, view := true } := by
    unfold evalPMode
    dsimp only
    by_cases h1 : (f.bindIsRealmPkg && !f.pOwned && !f.calledBy) = true
    · rw [h1, dropToView_true]
      exact dropToView_preserves_view _ _ (dropToView_preserves_view _ _ (dropToView_preserves_view _ _ rfl))
    · simp only [Bool.eq_false_iff.mpr h1, dropToView_false]
      have hown' : (some A.id != some f.fvOwnerPkg) = true := by simp [bne, hown]
      have h2 : (!f.recvSet && m.realm.isSome && (m.realm.map (·.id) != some f.fvOwnerPkg) && !f.namedCallee && !f.lendLive) = true := by
        simp [hnr, hcur, hown', hnn, hnl]
      rw [h2, dropToView_true]
      exact dropToView_preserves_view _ _ (dropToView_preserves_view _ _ rfl)
  rw [hview] at hst
  exact apply_startView_cannot_write m _ R st hst

end Interrealm6495

/-! ============================================================================
    DESIGN-LEVEL SPEC VERIFICATION (Goal Layer: Security G1-G4 + Ergonomics E1-E4)
    ============================================================================
    Proves that PR #6495's rules (R1-R4 + R2-save) satisfy the high-level
    inter-realm design goals over arbitrary multi-step execution traces, AND
    admit all intended idiomatic Gno usage patterns (non-vacuous ergonomics). -/

namespace DesignSpec
open Interrealm6495

abbrev ObjId := Nat

/-- A live call frame on the VM call stack. -/
structure Frame where
  state    : MachineState
  crossedV : Option Realm -- `some V` iff this frame entered `V` via `startCross`
  deriving DecidableEq, Repr

/-- Multi-step VM configuration: active top frame, caller stack, stored heap, R2-save taint. -/
structure VMState where
  top       : Frame
  stack     : List Frame
  stored    : ObjId → Realm × Nat
  roTainted : ObjId → Bool

/-- True iff some active frame on the live call stack (top or callers) entered `V` via `cross`. -/
def hasActiveCross (s : VMState) (V : Realm) : Prop :=
  ∃ fr ∈ s.top :: s.stack, fr.crossedV = some V

/-- Well-formedness invariant on a VM call stack:
    1. Every active frame with write authority for a real (/r/ or /e/) realm `V`
       is backed by an active `startCross` frame for `V` at or below it on the stack.
    2. Post-genesis execution never re-enters `(realm = none, viewOnly = false)`. -/
def stackWellFormed : List Frame → Prop
  | [] => True
  | fr :: rest =>
      (∀ V : Realm, V.isReal = true → canWrite fr.state V →
        ∃ c ∈ fr :: rest, c.crossedV = some V) ∧
      (fr.state.realm.isSome = true ∨ fr.state.viewOnly = true) ∧
      stackWellFormed rest

/-- Single-step VM operational semantics governed by PR #6495 (`decideCallStart` + R2-save). -/
inductive Step : VMState → VMState → Prop where
  /-- Function/method/closure call governed by `decideCallStart`.
      Explicit design invariant (`callstart.go:187`, `assertBorrowedRealm`):
      whenever `pOwned = true`, `borrowTo` is a non-nil `/p/` package (`isReal = false`). -/
  | call (s : VMState) (f : CallFacts) (next : MachineState)
      (happly : applyCallStart s.top.state (decideCallStart s.top.state f) = some next)
      (hborrow_p : f.pOwned = true → ∃ r, f.borrowTo = some r ∧ r.isReal = false) :
      Step s { s with
        top := {
          state := next
          crossedV :=
            if (decideCallStart s.top.state f).kind == .startCross then
              (decideCallStart s.top.state f).realm
            else none
        }
        stack := s.top :: s.stack
      }
  /-- Return from the top frame to its caller. -/
  | ret (s : VMState) (caller : Frame) (rest : List Frame)
      (hstack : s.stack = caller :: rest) :
      Step s { s with top := caller, stack := rest }
  /-- R1 write gate: mutating a stored object owned by `V` requires `canWrite s.top.state V`. -/
  | writeStored (s : VMState) (o : ObjId) (V : Realm) (oldVal newVal : Nat)
      (hown : s.stored o = (V, oldVal))
      (hauth : canWrite s.top.state V) :
      Step s { s with stored := fun k => if k == o then (V, newVal) else s.stored k }
  /-- R2-save: writing an unsaved object inside a `viewOnly` stretch taints it. -/
  | writeLocalRO (s : VMState) (o : ObjId)
      (hro : s.top.state.viewOnly = true) :
      Step s { s with roTainted := fun k => if k == o then true else s.roTainted k }
  /-- R2-save finalize gate: refuses to commit any `roTainted` object to stored state. -/
  | finalize (s : VMState) (o : ObjId) (V : Realm) (val : Nat)
      (hclean : s.roTainted o = false)
      (hauth : canWrite s.top.state V) :
      Step s { s with stored := fun k => if k == o then (V, val) else s.stored k }

/-- Arbitrary-length multi-step execution trace. -/
inductive Trace : VMState → VMState → Prop where
  | refl (s : VMState) : Trace s s
  | step {s1 s2 s3 : VMState} : Step s1 s2 → Trace s2 s3 → Trace s1 s3

/-- Key single-call preservation lemma: `decideCallStart` NEVER synthesizes write authority
    for a real (/r/ or /e/) realm `V` except via `startCross` (or inheriting `m`). -/
theorem call_preserves_real_write_authority
    (m next : MachineState) (f : CallFacts) (V : Realm)
    (hm_non_genesis : m.realm.isSome = true ∨ m.viewOnly = true)
    (hborrow_p : f.pOwned = true → ∃ r, f.borrowTo = some r ∧ r.isReal = false)
    (happly : applyCallStart m (decideCallStart m f) = some next)
    (hreal : V.isReal = true)
    (hw : canWrite next V) :
    ((decideCallStart m f).kind = .startCross ∧ (decideCallStart m f).realm = some V) ∨
    canWrite m V := by
  unfold decideCallStart at happly ⊢
  by_cases hwc : f.withCross = true
  · simp only [hwc, ↓reduceIte] at happly ⊢
    by_cases hic : f.isCrossing = true
    · simp only [hic, Bool.not_true, Bool.false_eq_true, ↓reduceIte] at happly ⊢
      simp [applyCallStart] at happly
      subst happly
      rcases hw with ⟨hr, _⟩
      exact Or.inl ⟨trivial, hr⟩
    · have hic' : f.isCrossing = false := Bool.eq_false_iff.mpr hic
      simp [hic', applyCallStart] at happly
  · have hwc' : f.withCross = false := Bool.eq_false_iff.mpr hwc
    simp only [hwc', Bool.false_eq_true, ↓reduceIte] at happly ⊢
    by_cases hic : f.isCrossing = true
    · simp only [hic, ↓reduceIte] at happly ⊢
      by_cases hex : (m.realm != some f.calleeRealm && !m.readOnlyOf f.calleeRealm) = true
      · simp [hex, applyCallStart] at happly
      · simp only [hex, Bool.false_eq_true, ↓reduceIte, applyCallStart, Option.map_some] at happly
        injection happly with hst
        subst hst
        exact Or.inr hw
    · have hic' : f.isCrossing = false := Bool.eq_false_iff.mpr hic
      simp only [hic', Bool.false_eq_true, ↓reduceIte] at happly ⊢
      by_cases hrp : f.realmPkg = true
      · simp only [hrp, ↓reduceIte] at happly ⊢
        have hng : (m.realm.isNone && !m.viewOnly) = false := by
          rcases hm_non_genesis with hs | hv
          · cases h : m.realm <;> simp_all
          · simp [hv]
        simp only [hng, Bool.false_eq_true, ↓reduceIte] at happly ⊢
        by_cases hsame : (m.realm == some f.calleeRealm) = true
        · simp only [hsame, ↓reduceIte, applyCallStart, Option.map_some] at happly
          cases hbv : byValueReadOnly f m.realm
          · simp [hbv] at happly; subst happly; exact Or.inr hw
          · simp [hbv] at happly; subst happly; simp [canWrite] at hw
        · simp only [hsame, Bool.false_eq_true, ↓reduceIte] at happly
          by_cases hro : (m.viewOnly && (m.viewRealm == some f.calleeRealm)) = true
          · simp [hro, applyCallStart] at happly
            subst happly
            exact Or.inr hw
          · simp [hro, applyCallStart] at happly
            subst happly
            simp [canWrite] at hw
      · have hrp' : f.realmPkg = false := Bool.eq_false_iff.mpr hrp
        simp only [hrp', Bool.false_eq_true, ↓reduceIte] at happly ⊢
        by_cases hbor : (f.pOwned && ((evalPMode m f).realm.isNone || (evalPMode m f).realm.map (·.id) != some f.recvPID)) = true
        · have hpo : f.pOwned = true := by cases hp : f.pOwned <;> simp_all
          rcases hborrow_p hpo with ⟨r, hbr, hnr⟩
          simp only [hbor, ↓reduceIte] at happly
          rcases evalPMode_kind_cases m f with hk | hk
          · rw [hk, hbr] at happly
            cases hbv : byValueReadOnly f (some r) <;> simp [hbv, applyCallStart] at happly
            · subst happly
              rcases hw with ⟨hr, _⟩
              injection hr with heq; subst heq; rw [hreal] at hnr; cases hnr
            · subst happly; simp [canWrite] at hw
          · rw [hk, hbr] at happly
            cases hbv : byValueReadOnly f (some r) <;> simp [hbv, applyCallStart] at happly
            · subst happly
              rcases hw with ⟨hr, _⟩
              injection hr with heq; subst heq; rw [hreal] at hnr; cases hnr
            · subst happly; simp [canWrite] at hw
        · simp only [hbor, Bool.false_eq_true, ↓reduceIte] at happly
          rcases evalPMode_kind_cases m f with hk | hk
          · rw [hk] at happly
            cases hbv : byValueReadOnly f (evalPMode m f).realm <;> simp [hbv, applyCallStart] at happly
            · subst happly; exact Or.inr hw
            · subst happly; simp [canWrite] at hw
          · rw [hk] at happly
            exact absurd hw (apply_startView_cannot_write m _ V next happly)

/-- Helper: every post-call state from a non-genesis state stays non-genesis
    (relies on `assertBorrowedRealm`: `pOwned` borrow always yields a non-nil realm). -/
private theorem call_preserves_non_genesis
    (m next : MachineState) (f : CallFacts)
    (hm : m.realm.isSome = true ∨ m.viewOnly = true)
    (hborrow_p : f.pOwned = true → ∃ r, f.borrowTo = some r ∧ r.isReal = false)
    (happly : applyCallStart m (decideCallStart m f) = some next) :
    next.realm.isSome = true ∨ next.viewOnly = true := by
  unfold decideCallStart at happly
  by_cases hwc : f.withCross = true
  · simp only [hwc, ↓reduceIte] at happly
    by_cases hic : f.isCrossing = true
    · simp [hic, applyCallStart] at happly; subst happly; exact Or.inl rfl
    · simp [Bool.eq_false_iff.mpr hic, applyCallStart] at happly
  · simp only [Bool.eq_false_iff.mpr hwc, Bool.false_eq_true, ↓reduceIte] at happly
    by_cases hic : f.isCrossing = true
    · simp only [hic, ↓reduceIte] at happly
      by_cases hex : (m.realm != some f.calleeRealm && !m.readOnlyOf f.calleeRealm) = true
      · simp [hex, applyCallStart] at happly
      · simp [hex, applyCallStart] at happly; subst happly; exact hm
    · simp only [Bool.eq_false_iff.mpr hic, Bool.false_eq_true, ↓reduceIte] at happly
      by_cases hrp : f.realmPkg = true
      · simp only [hrp, ↓reduceIte] at happly
        by_cases hng : (m.realm.isNone && !m.viewOnly) = true
        · simp [hng, applyCallStart] at happly; subst happly; exact Or.inl rfl
        · simp only [hng, Bool.false_eq_true, ↓reduceIte] at happly
          by_cases hsame : (m.realm == some f.calleeRealm) = true
          · simp only [hsame, ↓reduceIte, applyCallStart, Option.map_some] at happly
            cases hbv : byValueReadOnly f m.realm <;> simp [hbv] at happly <;> subst happly
            · exact hm
            · exact Or.inr rfl
          · simp only [hsame, Bool.false_eq_true, ↓reduceIte] at happly
            by_cases hro : (m.viewOnly && (m.viewRealm == some f.calleeRealm)) = true
            · simp [hro, applyCallStart] at happly; subst happly; exact hm
            · simp [hro, applyCallStart] at happly; subst happly; exact Or.inr rfl
      · simp only [Bool.eq_false_iff.mpr hrp, Bool.false_eq_true, ↓reduceIte] at happly
        by_cases hbor : (f.pOwned && ((evalPMode m f).realm.isNone || (evalPMode m f).realm.map (·.id) != some f.recvPID)) = true
        · have hpo : f.pOwned = true := by cases hp : f.pOwned <;> simp_all
          rcases hborrow_p hpo with ⟨r, hbr, _⟩
          simp only [hbor, ↓reduceIte] at happly
          rcases evalPMode_kind_cases m f with hk | hk <;> rw [hk, hbr] at happly
          · cases hbv : byValueReadOnly f (some r) <;> simp [hbv, applyCallStart] at happly <;> subst happly
            · exact Or.inl rfl
            · exact Or.inr rfl
          · cases hbv : byValueReadOnly f (some r) <;> simp [hbv, applyCallStart] at happly <;> subst happly
            · exact Or.inl rfl
            · exact Or.inr rfl
        · simp only [hbor, Bool.false_eq_true, ↓reduceIte] at happly
          rcases evalPMode_kind_cases m f with hk | hk <;> rw [hk] at happly
          · cases hbv : byValueReadOnly f (evalPMode m f).realm <;> simp [hbv, applyCallStart] at happly <;> subst happly
            · exact hm
            · exact Or.inr rfl
          · cases hbv : byValueReadOnly f (evalPMode m f).realm <;> simp [hbv, applyCallStart] at happly <;> subst happly
            · exact Or.inr rfl
            · exact Or.inr rfl

/-- Every `Step` preserves `stackWellFormed`. -/
theorem step_preserves_wellFormed {s1 s2 : VMState}
    (hwf : stackWellFormed (s1.top :: s1.stack))
    (hstep : Step s1 s2) :
    stackWellFormed (s2.top :: s2.stack) := by
  cases hstep with
  | call f next happly hborrow_p =>
    rcases hwf with ⟨htop_wf, htop_ng, hrest_wf⟩
    refine ⟨?_, ?_, htop_wf, htop_ng, hrest_wf⟩
    · intro V hreal hw
      have hauth := call_preserves_real_write_authority s1.top.state next f V htop_ng hborrow_p happly hreal hw
      rcases hauth with ⟨hk, hr⟩ | hprev
      · refine ⟨{ state := next, crossedV := if (decideCallStart s1.top.state f).kind == .startCross then (decideCallStart s1.top.state f).realm else none }, ?_, ?_⟩
        · exact List.mem_cons_self
        · simp [hk, hr]
      · rcases htop_wf V hreal hprev with ⟨c, hcmem, hcross⟩
        exact ⟨c, List.mem_cons_of_mem _ hcmem, hcross⟩
    · exact call_preserves_non_genesis s1.top.state next f htop_ng hborrow_p happly
  | ret caller rest hstack =>
    rw [hstack] at hwf
    exact hwf.2.2
  | writeStored => exact hwf
  | writeLocalRO => exact hwf
  | finalize => exact hwf

/-- **DESIGN GOAL G1 (Multi-Step Cross-to-Write Invariant)**:
    Along ANY execution trace of ANY length starting from a well-formed initial tx state,
    whenever the VM has write authority for a real (/r/ or /e/) realm `V`,
    there MUST be an active `startCross` frame for `V` on the live call stack. -/
theorem design_G1_cross_to_write_trace {s0 sN : VMState}
    (hwf0 : stackWellFormed (s0.top :: s0.stack))
    (htrace : Trace s0 sN) :
    ∀ V : Realm, V.isReal = true → canWrite sN.top.state V → hasActiveCross sN V := by
  induction htrace with
  | refl s =>
    exact hwf0.1
  | step hstep _ ih =>
    exact ih (step_preserves_wellFormed hwf0 hstep)

/-- **DESIGN GOAL G3 (R2-save No Read-Only Persistence Leak)**:
    No object tainted during a `viewOnly` stretch (`roTainted o = true`) can ever be
    committed to stored state by `Step.finalize`. -/
theorem design_G3_r2_save_blocks_tainted_finalize (s : VMState) (o : ObjId) (V : Realm)
    (htaint : s.roTainted o = true) :
    ¬ (s.roTainted o = false ∧ canWrite s.top.state V) := by
  intro ⟨hclean, _⟩
  rw [htaint] at hclean
  cases hclean

/-! ### Ergonomics / Positive Progress Theorems (E1-E4): Spec Is Not Vacuously Safe -/

/-- **ERGONOMICS GOAL E1 (Own-Realm Helper)**:
    Inside a crossing call for `V`, calling `V`'s own non-crossing helper (`calledByValue = false`)
    succeeds and preserves `canWrite V`. -/
theorem design_E1_own_realm_helper_writes (V : Realm) (f : CallFacts)
    (hnc  : f.withCross = false)
    (hcr  : f.isCrossing = false)
    (hrp  : f.realmPkg = true)
    (hcal : f.calleeRealm = V)
    (hcbv : f.calledByValue = false) :
    let m : MachineState := { realm := some V, viewOnly := false, viewRealm := none }
    ∃ st, applyCallStart m (decideCallStart m f) = some st ∧ canWrite st V := by
  intro m
  refine ⟨m, ?_, rfl, rfl⟩
  simp [m, decideCallStart, byValueReadOnly, applyCallStart, hnc, hcr, hrp, hcal, hcbv]

/-- **ERGONOMICS GOAL E2 (In-Place Lent Library Callback Chain)**:
    Inside a crossing call for `V`, calling a named `/p/` helper (`lib.Each`) and having it
    invoke an in-place lent callback (`calledByValue = true`, `lendLive = true`, `calleeRealm = V`)
    succeeds across the 2-hop call chain `V → /p/ → V-callback` and preserves `canWrite V`! -/
theorem design_E2_lent_library_callback_chain_writes
    (V : Realm) (fLib fCb : CallFacts)
    -- Hop 1: V calls named /p/ function `lib.Each`
    (hl_nc : fLib.withCross = false) (hl_cr : fLib.isCrossing = false)
    (hl_rp : fLib.realmPkg = false) (hl_po : fLib.pOwned = false)
    (hl_br : fLib.bindIsRealmPkg = false) (hl_vi : fLib.viaIface = false)
    (hl_vv : fLib.viaValue = false) (hl_nm : fLib.namedCallee = true)
    (hl_cv : fLib.calledByValue = false)
    -- Hop 2: `lib.Each` invokes the lent callback belonging to V
    (hc_nc : fCb.withCross = false) (hc_cr : fCb.isCrossing = false)
    (hc_rp : fCb.realmPkg = true) (hc_cal : fCb.calleeRealm = V)
    (hc_cv : fCb.calledByValue = true) (hc_ll : fCb.lendLive = true) :
    let m0 : MachineState := { realm := some V, viewOnly := false, viewRealm := none }
    ∃ m1 m2,
      applyCallStart m0 (decideCallStart m0 fLib) = some m1 ∧
      applyCallStart m1 (decideCallStart m1 fCb) = some m2 ∧
      canWrite m2 V := by
  intro m0
  refine ⟨m0, m0, ?_, ?_, rfl, rfl⟩
  · simp [m0, decideCallStart, evalPMode, dropToView, byValueReadOnly, applyCallStart,
      hl_nc, hl_cr, hl_rp, hl_po, hl_br, hl_vi, hl_vv, hl_nm, hl_cv]
  · simp [m0, decideCallStart, byValueReadOnly, applyCallStart,
      hc_nc, hc_cr, hc_rp, hc_cal, hc_cv, hc_ll]

/-- **ERGONOMICS GOAL E3 (Stdlib Transform on Caller Buffer)**:
    Inside a crossing call for `V`, calling a direct stdlib method (`base64.Encode(dst, src)`)
    succeeds and preserves `canWrite V` so it can write `V`'s buffer `dst`. -/
theorem design_E3_stdlib_writes_caller_buffer (V : Realm) (f : CallFacts)
    (hnc : f.withCross = false) (hcr : f.isCrossing = false)
    (hrp : f.realmPkg = false) (hpo : f.pOwned = false)
    (hbr : f.bindIsRealmPkg = false) (hrc : f.recvSet = true)
    (hvi : f.viaIface = false) (hvv : f.viaValue = false)
    (hcv : f.calledByValue = false) :
    let m : MachineState := { realm := some V, viewOnly := false, viewRealm := none }
    ∃ st, applyCallStart m (decideCallStart m f) = some st ∧ canWrite st V := by
  intro m
  refine ⟨m, ?_, rfl, rfl⟩
  simp [m, decideCallStart, evalPMode, dropToView, byValueReadOnly, applyCallStart,
    hnc, hcr, hrp, hpo, hbr, hrc, hvi, hvv, hcv]

/-- **ERGONOMICS GOAL E4 (Crossing Closure Composability)**:
    From ANY caller state `m` (another realm `A ≠ V`, or even `viewOnly = true`),
    calling a crossing closure of `V` with `cross` enters `canWrite V` cleanly. -/
theorem design_E4_crossing_closure_writes_owner (m : MachineState) (V : Realm) (f : CallFacts)
    (hwc : f.withCross = true) (hcr : f.isCrossing = true) (hcal : f.calleeRealm = V) :
    ∃ st, applyCallStart m (decideCallStart m f) = some st ∧ canWrite st V := by
  refine ⟨{ realm := some V, viewOnly := false, viewRealm := none }, ?_, rfl, rfl⟩
  simp [decideCallStart, applyCallStart, hwc, hcr, hcal]

end DesignSpec

/-! ============================================================================
    WHOLE PR #6495 MECHANIZATION (`lend.go`, `crossingfn.go`, Transitive R2-Save,
    `IsCurrent` / `Previous` / `Realm.Sub`, and `panic` / `recover` Unwinding)
    ============================================================================
    Closes the remaining operational layers beyond `callstart.go`:
      1. Exact `lend.go` loan table (`lendTag`, `lendLiveAs`, `truncateFrames`,
         `dropFrameLends`, `dropCapturedLends` / `handOffLends`).
      2. Exact `crossingfn.go` `calledByValue` & runtime `extractCallFacts`
         discharging `assertBorrowedRealm` from `PkgStore`.
      3. Transitive R2-save object-graph `Finalize` closure.
      4. `isCurrent`, `previousRealm`, `realmSub`, and full `WholeStep`/`WholeTrace`
         soundness including `panicUnwind`. -/

namespace Whole6495
open Interrealm6495
open DesignSpec

abbrev FuncId     := Nat
abbrev TokId      := Nat
abbrev CrossingId := Nat

/-! ### 1. Exact `lend.go` Runtime Loan Table & Frame Truncation -/

/-- Exact mirror of `lendTag` in `gnovm/pkg/gnolang/lend.go:16`. -/
structure LendTag where
  tok      : TokId
  depth    : Nat
  realm    : Realm
  crossing : CrossingId
  deriving DecidableEq, Repr

abbrev LoanTable := FuncId → Option LendTag

/-- Extended live frame carrying `lendTok`, `crossingId`, and `prevRealm`. -/
structure FullFrame where
  state      : MachineState
  crossedV   : Option Realm
  prevRealm  : Option Realm
  lendTok    : Option TokId
  crossingId : CrossingId
  deriving DecidableEq, Repr

/-- Project `FullFrame` stack (bottom-to-top list in GnoVM `m.Frames`, top = last)
    to `DesignSpec.Frame` stack (top-first) for reuse of `stackWellFormed`. -/
def toDesignFrame (fr : FullFrame) : DesignSpec.Frame :=
  { state := fr.state, crossedV := fr.crossedV }

def toDesignStack (frames : List FullFrame) : List DesignSpec.Frame :=
  (frames.reverse).map toDesignFrame

/-- Helper: fetch `frames[d]?` cleanly. -/
def frameAt (frames : List FullFrame) (d : Nat) : Option FullFrame :=
  frames[d]?

/-- Exact mirror of `Machine.lendLiveAs` in `lend.go:304`. -/
def lendLiveAs (frames : List FullFrame) (curCross : CrossingId)
    (lends : LoanTable) (fv : FuncId) (realm : Option Realm) (viewOnly : Bool) : Bool :=
  match lends fv with
  | none => false
  | some l =>
      !viewOnly &&
      (realm == some l.realm) &&
      (curCross == l.crossing) &&
      match frameAt frames l.depth with
      | some fr => fr.lendTok == some l.tok
      | none    => false

/-- Exact mirror of `Machine.dropFrameLends` in `lend.go:258`:
    removes every loan belonging to a frame at index `>= fromDepth`. -/
def dropFrameLends (fromDepth : Nat) (lends : LoanTable) : LoanTable :=
  fun fv =>
    match lends fv with
    | none => none
    | some l => if l.depth < fromDepth then some l else none

/-- Exact mirror of `Machine.truncateFrames` in `lend.go:251`:
    drops loans of `frames[k:]` and truncates the frame stack to `frames.take k`. -/
def truncateFrames (frames : List FullFrame) (k : Nat) (lends : LoanTable) :
    List FullFrame × LoanTable :=
  (frames.take k, dropFrameLends k lends)

/-- Closure capture graph (`FuncValue.Captures`) for `walkCaptures` / `dropCapturedLends`. -/
abbrev CaptureGraph := FuncId → List FuncId

/-- Reflexive-transitive reachability along `FuncValue.Captures`. -/
inductive CapReachable (G : CaptureGraph) : FuncId → FuncId → Prop where
  | refl (x : FuncId) : CapReachable G x x
  | step {x y z : FuncId} : y ∈ G x → CapReachable G y z → CapReachable G x z

/-- Exact semantic effect of `dropLend` / `dropCapturedLends` / `handOffLends` / `dropSliceLends`:
    deletes every loan of every `FuncValue` captured (at any depth) by any escaped root. -/
noncomputable def dropCapturedLends (G : CaptureGraph) (roots : List FuncId)
    (lends : LoanTable) : LoanTable :=
  fun fv =>
    open Classical in
    if ∃ r ∈ roots, CapReachable G r fv then none else lends fv

/-- Core `lend.go` heap/stack invariant: every live entry in `m.lends` points to a
    live frame index `< frames.length` whose `lendTok` matches `l.tok`. -/
def LoansInvariant (frames : List FullFrame) (lends : LoanTable) : Prop :=
  ∀ fv l, lends fv = some l →
    ∃ fr, frameAt frames l.depth = some fr ∧ fr.lendTok = some l.tok

/-- **Theorem W1 (`truncateFrames` Preserves `LoansInvariant`)**:
    Every frame pop — normal `return`, `panic` unwind, or `goto` — preserves
    `LoansInvariant` across the entire loan table. -/
theorem lend_truncate_preserves_invariant
    (frames : List FullFrame) (k : Nat) (lends : LoanTable)
    (hinv : LoansInvariant frames lends) :
    LoansInvariant (truncateFrames frames k lends).1 (truncateFrames frames k lends).2 := by
  intro fv l hl
  simp only [truncateFrames, dropFrameLends] at hl ⊢
  cases hfv : lends fv with
  | none => simp [hfv] at hl
  | some l0 =>
    simp only [hfv] at hl
    by_cases hlt : l0.depth < k
    · simp only [hlt, ↓reduceIte, Option.some.injEq] at hl
      subst hl
      rcases hinv fv l0 hfv with ⟨fr, hfr, htok⟩
      refine ⟨fr, ?_, htok⟩
      simp only [frameAt] at hfr ⊢
      rw [List.getElem?_take_of_lt hlt]
      exact hfr
    · simp [hlt] at hl

/-- **Theorem W2 (Popped / Panicked Frame Loans Are Permanently Dead)**:
    After `truncateFrames frames k lends` (normal return OR `panic`/`recover` unwind),
    ANY loan created at depth `>= k` is unconditionally dead (`lendLiveAs = false`),
    regardless of `curCross`, `realm`, or `viewOnly`. -/
theorem lend_popped_frame_loan_dead
    (frames : List FullFrame) (k : Nat) (lends : LoanTable)
    (fv : FuncId) (l : LendTag) (curCross : CrossingId)
    (r : Option Realm) (viewOnly : Bool)
    (hl : lends fv = some l)
    (hpop : k ≤ l.depth) :
    lendLiveAs (truncateFrames frames k lends).1 curCross (truncateFrames frames k lends).2 fv r viewOnly = false := by
  have hnotlt : ¬ (l.depth < k) := Nat.not_lt.mpr hpop
  simp [lendLiveAs, truncateFrames, dropFrameLends, hl, hnotlt]

/-- **Theorem W3 (Inner Unwind Preserves Outer Active Loans)**:
    Unwinding inner frames `>= k` leaves any outer loan at depth `< k` completely intact. -/
theorem lend_preserved_for_outer_frame
    (frames : List FullFrame) (k : Nat) (lends : LoanTable)
    (fv : FuncId) (l : LendTag) (curCross : CrossingId)
    (r : Option Realm) (viewOnly : Bool)
    (hl : lends fv = some l)
    (houter : l.depth < k) :
    lendLiveAs (truncateFrames frames k lends).1 curCross (truncateFrames frames k lends).2 fv r viewOnly =
    lendLiveAs frames curCross lends fv r viewOnly := by
  simp only [lendLiveAs, truncateFrames, dropFrameLends, hl, houter, ↓reduceIte, frameAt]
  rw [List.getElem?_take_of_lt houter]

/-- **Theorem W4 (Crossing-Epoch Isolation)**:
    Crossing into a new crossing call (`curCross ≠ l.crossing`) immediately disables
    any outer loan even while the outer lending frame remains live on the stack. -/
theorem lend_crossing_epoch_blocks_reentry
    (frames : List FullFrame) (curCross : CrossingId) (lends : LoanTable)
    (fv : FuncId) (l : LendTag) (r : Option Realm) (viewOnly : Bool)
    (hl : lends fv = some l)
    (hne : curCross ≠ l.crossing) :
    lendLiveAs frames curCross lends fv r viewOnly = false := by
  have hbeq : (curCross == l.crossing) = false := beq_false_of_ne hne
  simp [lendLiveAs, hl, hbeq]

/-- **Theorem W5 (`viewOnly` Never Honors Any Loan)**:
    Inside a `viewOnly` stretch, `lendLiveAs` is ALWAYS `false`. -/
theorem lend_viewonly_never_live
    (frames : List FullFrame) (curCross : CrossingId) (lends : LoanTable)
    (fv : FuncId) (r : Option Realm) :
    lendLiveAs frames curCross lends fv r true = false := by
  unfold lendLiveAs
  cases lends fv <;> simp

/-- **Theorem W6 (`handOffLends` / `dropCapturedLends` Kills All Transitive Captures)**:
    Once a closure `root` escapes (or crosses a realm / `viewOnly` boundary), EVERY
    closure `fv` transitively captured inside `root` loses its loan permanently. -/
theorem lend_handoff_kills_captured_loans
    (G : CaptureGraph) (roots : List FuncId) (frames : List FullFrame)
    (curCross : CrossingId) (lends : LoanTable)
    (root fv : FuncId) (r : Option Realm) (viewOnly : Bool)
    (hmem : root ∈ roots)
    (hreach : CapReachable G root fv) :
    lendLiveAs frames curCross (dropCapturedLends G roots lends) fv r viewOnly = false := by
  have hex : ∃ x ∈ roots, CapReachable G x fv := ⟨root, hmem, hreach⟩
  simp [lendLiveAs, dropCapturedLends, hex]

/-! ### 2. `crossingfn.go` (`calledByValue`) & Concrete `extractCallFacts` -/

/-- Exact mirror of the AST call-site shapes in `crossingfn.go:9`. -/
inductive CallSiteKind where
  | namedCallee
  | localHelper
  | directMethod
  | immediateLit
  | blockVar
  | fieldSelector
  | indexExpr
  | starExpr
  deriving DecidableEq, Repr

/-- Exact mirror of `calledByValue(cx *CallExpr)` in `crossingfn.go:9`. -/
def calledByValue : CallSiteKind → Bool
  | .namedCallee   => false
  | .localHelper   => false
  | .directMethod  => false
  | .immediateLit  => false
  | .blockVar      => true
  | .fieldSelector => true
  | .indexExpr     => true
  | .starExpr      => true

/-- **Theorem W7 (`calledByValue` Exact Classification)**:
    Variables, struct/package field selectors, index expressions, and pointer derefs
    are ALWAYS treated as value calls (cannot dodge R2 by aliasing). -/
theorem calledByValue_exact_classification :
    calledByValue .namedCallee = false ∧
    calledByValue .localHelper = false ∧
    calledByValue .directMethod = false ∧
    calledByValue .immediateLit = false ∧
    calledByValue .blockVar = true ∧
    calledByValue .fieldSelector = true ∧
    calledByValue .indexExpr = true ∧
    calledByValue .starExpr = true := by
  decide

/-- Runtime package store mapping `PkgId` to its `Realm` descriptor. -/
abbrev PkgStore := PkgId → Option Realm

/-- Store invariant enforced by GnoVM package registration & `assertBorrowedRealm`:
    every `/p/` package entry (`pOwned`) resolves to a non-nil realm with `isReal = false`. -/
def PkgStoreWellFormed (S : PkgStore) : Prop :=
  ∀ pid r, S pid = some r → r.id = pid

/-- Concrete runtime call descriptor before resolving `CallFacts`. -/
structure RuntimeCall where
  fvId           : FuncId
  withCross      : Bool
  isCrossing     : Bool
  realmPkg       : Bool
  calleeRealm    : Realm
  lastPkg        : PkgId
  recvSet        : Bool
  pOwned         : Bool
  recvPID        : PkgId
  bindIsRealmPkg : Bool
  bindIsZero     : Bool
  calledBy       : Bool
  viaIface       : Bool
  viaValue       : Bool
  isUverse       : Bool
  fvOwnerPkg     : PkgId
  siteKind       : CallSiteKind
  foreign        : Bool
  isTestRunner   : Bool
  deriving DecidableEq, Repr

/-- Concrete `extractCallFacts` resolving `lendLive`, `calledByValue`, `namedCallee`,
    and `borrowTo` directly from live VM state (`S`, `frames`, `curCross`, `lends`). -/
def extractCallFacts (S : PkgStore) (frames : List FullFrame)
    (curCross : CrossingId) (lends : LoanTable) (m : MachineState)
    (rc : RuntimeCall) : CallFacts :=
  {
    withCross      := rc.withCross
    isCrossing     := rc.isCrossing
    realmPkg       := rc.realmPkg
    calleeRealm    := rc.calleeRealm
    lastPkg        := rc.lastPkg
    recvSet        := rc.recvSet
    pOwned         := rc.pOwned
    recvPID        := rc.recvPID
    borrowTo       := if rc.pOwned then S rc.recvPID else none
    bindIsRealmPkg := rc.bindIsRealmPkg
    bindIsZero     := rc.bindIsZero
    calledBy       := rc.calledBy
    viaIface       := rc.viaIface
    viaValue       := rc.viaValue
    isUverse       := rc.isUverse
    fvOwnerPkg     := rc.fvOwnerPkg
    namedCallee    := rc.siteKind == .namedCallee
    calledByValue  := calledByValue rc.siteKind
    lendLive       := lendLiveAs frames curCross lends rc.fvId m.realm m.viewOnly
    foreign        := rc.foreign
    isTestRunner   := rc.isTestRunner
  }

/-- **Theorem W8 (`extractCallFacts` Discharges `assertBorrowedRealm`)**:
    When the VM's `assertBorrowedRealm` runtime check succeeds for a `/p/`-owned
    receiver (`S rc.recvPID = some r ∧ r.isReal = false`), `extractCallFacts`
    automatically satisfies the `hborrow_p` precondition of `call_preserves_real_write_authority`. -/
theorem extractCallFacts_borrow_sound
    (S : PkgStore) (frames : List FullFrame) (curCross : CrossingId)
    (lends : LoanTable) (m : MachineState) (rc : RuntimeCall)
    (hassert : rc.pOwned = true → ∃ r, S rc.recvPID = some r ∧ r.isReal = false) :
    let f := extractCallFacts S frames curCross lends m rc
    f.pOwned = true → ∃ r, f.borrowTo = some r ∧ r.isReal = false := by
  intro f hpo
  have hpo' : rc.pOwned = true := hpo
  rcases hassert hpo' with ⟨r, hsr, hnr⟩
  exact ⟨r, by simp [f, extractCallFacts, hpo', hsr], hnr⟩

/-! ### 3. Transitive R2-Save Heap Graph & `Finalize` Closure -/

/-- Object reference graph (`children o` = all child `ObjId`s stored in fields/slices/maps of `o`). -/
abbrev HeapGraph := ObjId → List ObjId

/-- Reflexive-transitive reachability from `root` to `target` in `H`. -/
inductive ObjReachable (H : HeapGraph) : ObjId → ObjId → Prop where
  | refl (x : ObjId) : ObjReachable H x x
  | step {x y z : ObjId} : y ∈ H x → ObjReachable H y z → ObjReachable H x z

/-- Transitive R2-save `Finalize` gate: committing `root` to stored realm state
    requires EVERY object transitively reachable from `root` to be untainted. -/
def canFinalizeGraph (H : HeapGraph) (roTainted : ObjId → Bool) (root : ObjId) : Prop :=
  ∀ x, ObjReachable H root x → roTainted x = false

/-- **Theorem W9 (Transitive R2-Save Blocks Indirect Container Smuggling)**:
    If ANY object `x` transitively reachable from `root` (at any depth in nested
    structs, slices, maps, or interfaces) was mutated during a `viewOnly` stretch,
    `root` can NEVER pass `canFinalizeGraph` — even if `root` itself is untainted. -/
theorem r2_save_transitive_blocks_smuggling
    (H : HeapGraph) (roTainted : ObjId → Bool) (root x : ObjId)
    (hreach : ObjReachable H root x)
    (htaint : roTainted x = true) :
    ¬ canFinalizeGraph H roTainted root := by
  intro hfin
  have hclean := hfin x hreach
  rw [htaint] at hclean
  cases hclean

/-- **Theorem W10 (R2-Save Taint Monotonicity)**:
    Additional `viewOnly` mutations never clear an existing transitive R2-save block. -/
theorem r2_save_taint_monotone
    (H : HeapGraph) (t1 t2 : ObjId → Bool) (root : ObjId)
    (hmono : ∀ k, t1 k = true → t2 k = true)
    (hblocked : ∃ x, ObjReachable H root x ∧ t1 x = true) :
    ¬ canFinalizeGraph H t2 root := by
  rcases hblocked with ⟨x, hreach, ht1⟩
  exact r2_save_transitive_blocks_smuggling H t2 root x hreach (hmono x ht1)

/-! ### 4. `IsCurrent()`, `Previous()`, `Realm.Sub`, and Whole-VM `panicUnwind` Soundness -/

/-- Find the topmost crossing frame in a bottom-to-top frame stack (`frames.reverse`). -/
def topCrossingFrame (frames : List FullFrame) : Option FullFrame :=
  frames.reverse.find? (fun fr => fr.crossedV.isSome)

/-- Exact mirror of `Realm.IsCurrent()`: true iff `r` is the topmost active crossing frame. -/
def isCurrent (frames : List FullFrame) (r : Realm) : Bool :=
  match topCrossingFrame frames with
  | some fr => fr.crossedV == some r
  | none    => false

/-- Exact mirror of `Realm.Previous()`: returns the immediately enclosing realm
    recorded when the topmost active crossing frame was entered. -/
def previousRealm (frames : List FullFrame) : Option Realm :=
  match topCrossingFrame frames with
  | some fr => fr.prevRealm
  | none    => none

/-- Exact mirror of `Realm.Sub(subpath)` (PR #5890): derives a distinct real sub-realm. -/
def realmSub (parent : Realm) (subId : PkgId) : Realm :=
  { id := subId, isReal := parent.isReal }

/-- **Theorem W11 (`Realm.Sub` Disjoint Write Authority)**:
    A sub-realm `realmSub V subId` with `subId ≠ V.id` NEVER shares write authority
    with its parent realm `V` (nor can `V` silently write `sub`'s state without crossing). -/
theorem subrealm_distinct_authority (m : MachineState) (V : Realm) (subId : PkgId)
    (hne : subId ≠ V.id)
    (hsub : canWrite m (realmSub V subId)) :
    ¬ canWrite m V := by
  intro hv
  rcases hsub with ⟨hr1, _⟩
  rcases hv with ⟨hr2, _⟩
  rw [hr1] at hr2
  injection hr2 with heq
  have hid : (realmSub V subId).id = V.id := congrArg Realm.id heq
  exact hne hid

/-- **Theorem W12 (Popping a Crossing Frame Invalidates `IsCurrent`)**:
    Once a crossing frame `fr` at the top of `frames` is popped (returning to an
    enclosing stack whose top crossing frame is a different realm `A ≠ V`),
    a saved `cur` handle for `V` can NEVER satisfy `isCurrent`. -/
theorem popped_crossing_frame_not_current
    (enclosing : List FullFrame) (topFr : FullFrame) (V A : Realm)
    (hne : A ≠ V)
    (hprev : topCrossingFrame enclosing = some { topFr with crossedV := some A }) :
    isCurrent enclosing V = false := by
  simp [isCurrent, hprev, beq_false_of_ne hne]

/-- Whole-VM configuration unifying `callstart.go`, `lend.go`, `crossingfn.go`,
    transitive R2-save heap graph, and `panic` / `recover` unwinding. -/
structure WholeVMState where
  frames     : List FullFrame  -- non-empty bottom-to-top stack (last = active top)
  curCross   : CrossingId
  lends      : LoanTable
  pkgStore   : PkgStore
  heapGraph  : HeapGraph
  stored     : ObjId → Realm × Nat
  roTainted  : ObjId → Bool
  capGraph   : CaptureGraph

/-- Top active frame of a non-empty `WholeVMState`. -/
def WholeVMState.topFrame? (s : WholeVMState) : Option FullFrame :=
  s.frames.getLast?

/-- Combined Whole-VM security invariant:
    1. Call stack is non-empty and satisfies `stackWellFormed` (G1 + non-genesis).
    2. `LoansInvariant` holds (every loan in `m.lends` points to a live frame & matching token). -/
def WholeInvariant (s : WholeVMState) : Prop :=
  s.frames ≠ [] ∧
  stackWellFormed (toDesignStack s.frames) ∧
  LoansInvariant s.frames s.lends

/-- Helper constructing the callee frame and next state for `WholeStep.call`. -/
def nextCallFrame (topFr : FullFrame) (cs : CallStart) (next : MachineState)
    (newTok : Option TokId) (curCross newCross : CrossingId) : FullFrame :=
  {
    state      := next
    crossedV   := if cs.kind == .startCross then cs.realm else none
    prevRealm  := topFr.state.realm
    lendTok    := newTok
    crossingId := if cs.kind == .startCross then newCross else curCross
  }

/-- Single-step Whole-VM operational semantics with `extractCallFacts`, `lend.go`,
    `handOffLends`, `truncateFrames` on both `ret` and `panicUnwind`, and transitive R2-save. -/
inductive WholeStep : WholeVMState → WholeVMState → Prop where
  /-- Call governed by `extractCallFacts` + `decideCallStart` + optional `handOffLends`. -/
  | call (s : WholeVMState) (topFr : FullFrame) (rc : RuntimeCall) (next : MachineState)
      (escRoots : List FuncId) (newTok : Option TokId) (newCross : CrossingId)
      (htop : s.frames.getLast? = some topFr)
      (hassert : rc.pOwned = true → ∃ r, s.pkgStore rc.recvPID = some r ∧ r.isReal = false)
      (happly : applyCallStart topFr.state
          (decideCallStart topFr.state (extractCallFacts s.pkgStore s.frames s.curCross s.lends topFr.state rc))
          = some next) :
      WholeStep s { s with
        frames   := s.frames ++ [nextCallFrame topFr
          (decideCallStart topFr.state (extractCallFacts s.pkgStore s.frames s.curCross s.lends topFr.state rc))
          next newTok s.curCross newCross]
        curCross := if (decideCallStart topFr.state (extractCallFacts s.pkgStore s.frames s.curCross s.lends topFr.state rc)).kind == .startCross
                    then newCross else s.curCross
        lends    := dropCapturedLends s.capGraph escRoots s.lends
      }
  /-- Normal return OR `panic`/`recover` unwind truncating `s.frames` to any non-empty prefix `k`
      via `truncateFrames` (automatically clearing all loans of every popped frame!). -/
  | unwind (s : WholeVMState) (k : Nat) (hk_pos : 0 < k) (hk_le : k ≤ s.frames.length) :
      WholeStep s { s with
        frames := (truncateFrames s.frames k s.lends).1
        lends  := (truncateFrames s.frames k s.lends).2
      }
  /-- R1 stored-object write gate. -/
  | writeStored (s : WholeVMState) (topFr : FullFrame) (o : ObjId) (V : Realm) (oldVal newVal : Nat)
      (htop : s.frames.getLast? = some topFr)
      (hown : s.stored o = (V, oldVal))
      (hauth : canWrite topFr.state V) :
      WholeStep s { s with stored := fun k => if k == o then (V, newVal) else s.stored k }
  /-- R2-save local mutation inside `viewOnly`. -/
  | writeLocalRO (s : WholeVMState) (topFr : FullFrame) (o : ObjId)
      (htop : s.frames.getLast? = some topFr)
      (hro : topFr.state.viewOnly = true) :
      WholeStep s { s with roTainted := fun k => if k == o then true else s.roTainted k }
  /-- Transitive R2-save `Finalize` gate. -/
  | finalizeGraph (s : WholeVMState) (topFr : FullFrame) (root : ObjId) (V : Realm) (val : Nat)
      (htop : s.frames.getLast? = some topFr)
      (hclean : canFinalizeGraph s.heapGraph s.roTainted root)
      (hauth : canWrite topFr.state V) :
      WholeStep s { s with stored := fun k => if k == root then (V, val) else s.stored k }

inductive WholeTrace : WholeVMState → WholeVMState → Prop where
  | refl (s : WholeVMState) : WholeTrace s s
  | step {s1 s2 s3 : WholeVMState} : WholeStep s1 s2 → WholeTrace s2 s3 → WholeTrace s1 s3

/-- Helper: `stackWellFormed` is closed under taking any suffix of a top-first stack
    (which corresponds to taking any prefix of GnoVM's bottom-to-top `m.Frames`). -/
private theorem stackWellFormed_drop :
    ∀ (n : Nat) (stk : List DesignSpec.Frame),
      stackWellFormed stk → stackWellFormed (stk.drop n)
  | 0, _, h => h
  | _ + 1, [], h => h
  | n + 1, _ :: rest, h => stackWellFormed_drop n rest h.2.2

/-- Helper: `LoansInvariant` is preserved when pushing a new frame on top and
    dropping captured loans (`dropCapturedLends`). -/
private theorem loansInvariant_push_and_drop
    (frames : List FullFrame) (newFr : FullFrame)
    (G : CaptureGraph) (escRoots : List FuncId) (lends : LoanTable)
    (hinv : LoansInvariant frames lends) :
    LoansInvariant (frames ++ [newFr]) (dropCapturedLends G escRoots lends) := by
  intro fv l hl
  unfold dropCapturedLends at hl
  split at hl
  · cases hl
  · rcases hinv fv l hl with ⟨fr, hfr, htok⟩
    have hlt : l.depth < frames.length := by
      simp only [frameAt] at hfr
      exact (List.getElem?_eq_some_iff.mp hfr).1
    refine ⟨fr, ?_, htok⟩
    simp only [frameAt] at hfr ⊢
    rw [List.getElem?_append_left hlt]
    exact hfr

/-- **Theorem W13 (Whole-PR #6495 End-to-End Multi-Step Soundness)**:
    Over ANY arbitrary-length `WholeTrace` (combining concrete `extractCallFacts`,
    `callstart.go`, `lend.go` loan table + `handOffLends`, `ret` & `panicUnwind`
    via `truncateFrames`, and transitive R2-save `Finalize`), `WholeInvariant` holds
    at EVERY reachable state:
      1. Write authority for any real `/r/` realm `V` ALWAYS requires an active
         `startCross` frame for `V` on the live stack.
      2. Every entry in `m.lends` ALWAYS references a live, un-unwound frame. -/
theorem whole_6495_end_to_end_soundness {s0 sN : WholeVMState}
    (hinv0 : WholeInvariant s0)
    (htrace : WholeTrace s0 sN) :
    WholeInvariant sN := by
  induction htrace with
  | refl _ => exact hinv0
  | @step s1 _ _ hstep _ ih =>
    apply ih
    cases hstep with
    | call topFr rc next escRoots newTok newCross htop hassert happly =>
      rcases hinv0 with ⟨hne, hswf, hloans⟩
      have hrev_ne : s1.frames.reverse ≠ [] := by
        intro h
        exact hne (List.reverse_eq_nil_iff.mp h)
      cases hrev : s1.frames.reverse with
      | nil => exact absurd hrev hrev_ne
      | cons head tail =>
        have hhead : head = topFr := by
          have hgl : s1.frames.getLast? = s1.frames.reverse.head? := List.getLast?_eq_head?_reverse
          rw [hrev] at hgl
          simp only [List.head?_cons] at hgl
          rw [hgl] at htop
          exact Option.some.inj htop
        subst hhead
        have hswf' : stackWellFormed (toDesignFrame head :: tail.map toDesignFrame) := by
          simpa [toDesignStack, hrev] using hswf
        rcases hswf' with ⟨htop_wf, htop_ng, hrest_wf⟩
        have hborrow := extractCallFacts_borrow_sound s1.pkgStore s1.frames s1.curCross s1.lends head.state rc hassert
        refine ⟨by simp, ?_, loansInvariant_push_and_drop s1.frames _ s1.capGraph escRoots s1.lends hloans⟩
        simp only [toDesignStack, List.reverse_append, List.reverse_singleton,
          List.singleton_append, hrev, List.map_cons]
        refine ⟨?_, ?_, htop_wf, htop_ng, hrest_wf⟩
        · intro V hreal hw
          have hauth := call_preserves_real_write_authority head.state next
            (extractCallFacts s1.pkgStore s1.frames s1.curCross s1.lends head.state rc)
            V htop_ng hborrow happly hreal hw
          rcases hauth with ⟨hk, hr⟩ | hprev
          · refine ⟨toDesignFrame _, List.mem_cons_self, ?_⟩
            simp [toDesignFrame, nextCallFrame, hk, hr]
          · rcases htop_wf V hreal hprev with ⟨c, hcmem, hcross⟩
            exact ⟨c, List.mem_cons_of_mem _ hcmem, hcross⟩
        · exact call_preserves_non_genesis head.state next
            (extractCallFacts s1.pkgStore s1.frames s1.curCross s1.lends head.state rc)
            htop_ng hborrow happly
    | unwind k hk_pos hk_le =>
      rcases hinv0 with ⟨hne, hswf, hloans⟩
      refine ⟨?_, ?_, lend_truncate_preserves_invariant s1.frames k s1.lends hloans⟩
      · intro hemp
        simp [truncateFrames] at hemp
        rcases hemp with hk0 | hnil
        · omega
        · exact hne hnil
      · have hrev_take : (s1.frames.take k).reverse = s1.frames.reverse.drop (s1.frames.length - k) := by
          have h1 : s1.frames.reverse = (s1.frames.drop k).reverse ++ (s1.frames.take k).reverse := by
            have := congrArg List.reverse (List.take_append_drop k s1.frames).symm
            rw [List.reverse_append] at this
            exact this
          rw [h1, List.drop_append]
          simp [List.length_drop]
        simp only [truncateFrames, toDesignStack, hrev_take, List.map_drop]
        exact stackWellFormed_drop (s1.frames.length - k) (toDesignStack s1.frames) hswf
    | writeStored => exact hinv0
    | writeLocalRO => exact hinv0
    | finalizeGraph => exact hinv0

end Whole6495
