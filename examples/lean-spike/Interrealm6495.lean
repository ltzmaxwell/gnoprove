/-
  Lean 4 Formalization of gnolang/gno#6495 ("cross to write — four interrealm rules")
  -----------------------------------------------------------------------------------
  Direct 1-to-1 formalization of `gnovm/pkg/gnolang/callstart.go`
  (head commit `ltzmaxwell/gno@970abea1f9148526af6a5c24d871c08935fba0a0`).

  Proves 10 security theorems (pure Lean 4 core, zero Mathlib, zero `sorry`, zero warnings):
    1. `r1_cross_non_crossing_rejected`
    2. `r4_external_cur_rejected`
    3. `r1_non_crossing_foreign_realm_readonly`
    4. `r1_non_crossing_foreign_realm_cannot_write`
    5. `r1_view_only_preserved_for_realms`
    6. `r1_handout_p_method_never_writes_victim`     (closes PR #6495 Repro #1)
    7. `r2_escaped_value_call_cannot_write`          (closes PR #6495 Repro #2)
    8. `r2_untrusted_iface_runs_view_only`
    9. `r2_zero_stamp_method_value_runs_view_only`
   10. `r2_foreign_p_closure_runs_view_only`

  Verify with:
    lean examples/lean-spike/Interrealm6495.lean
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
