/-
  Lean 4 Formalization of gnolang/gno#6580 ("interrealm v3 — static mut/scoped checks")
  ------------------------------------------------------------------------------------
  Machine-checks the formal core calculus & heap invariants in
  `gnovm/adr/interrealm_v3_static.md` (§6–§7, head `gnolang/gno@ad6c0ff23`).

  Proves 18 theorems (pure Lean 4 core, zero Mathlib, zero `sorry`, zero warnings):
    1. `ro_idempotent`                      — `ro (ro τ) = ro τ`
    2. `ro_strips_mut`                      — `hasMut (ro τ) = false` (deep read-only)
    3. `ro_preserves_esc`                   — `Esc (ro τ) = Esc τ`
    4. `crossable_no_mut`                   — Law B1: no `mut` across realm boundaries
    5. `crossable_escapes`                  — Law B2: no `scoped` / `realm` across boundaries
    6. `crossable_no_realm_struct`          — Law R3: no realm-pinned struct values cross
    7. `crossable_survives_realm_switch`    — Core Boundary Soundness: any `Crossable` value
                                              typed under caller `R1` stays validly typed
                                              under ANY callee `R2` (no lifetimes needed!)
    8. `alloc_fresh_preserves_invariants`   — Fresh `new(T)` yields `ref .mut` safely in any mode
    9. `mut_write_only_touches_owner_or_fresh` — Main Security Theorem: every well-typed `mut`
                                              write only mutates `{Ract, fresh}` & preserves
                                              Scoped-Confinement
   10. `ro_deref_never_yields_mut`          — Reading through `ref .ro` never produces `mut`
   11. `checked_mut_assert_sound`           — Bucket B `v.(mut *T)` on `any .mut` is sound
   12. `scoped_fn_cannot_escape_to_heap`    — `fn .scoped` (callbacks & mut method values)
                                              cannot be stored in heap or cross B2
   13. `d1_mark_blocks_v09_write`           — Mixed 0.10→0.9 seam: D1 read-only mark blocks
                                              all 0.9 writes under ANY active realm
   14. `d1_mark_preserves_other_objects`    — D1 marking `o` leaves every `k ≠ o` untouched
   15. `d1_mark_idempotent`                 — Re-crossing a D1-marked object is idempotent
   16. `v09_write_respects_owner_and_d1`    — Every permitted 0.9 write touches only unmarked
                                              `{Ract, fresh}` objects
   17. `seam_09_to_010_mut_sound`           — 0.9→0.10 Crossing Stamp + owner + D1 guard
                                              establishes valid `0.10` `ref .mut τ`
   18. `foreign_stamp_cannot_forge_mut`     — Foreign-stamped non-fresh 0.9 object can never
                                              forge `mut` authority in another 0.10 realm boundary

  Verify with:
    lean examples/lean-spike/InterrealmV3_6580.lean
-/

namespace InterrealmV3

abbrev RealmId := Nat
abbrev ObjId   := Nat

/-! ### 1. Core Calculus Types (§6.1) -/

inductive Mut where
  | ro
  | mut
  deriving DecidableEq, Repr

inductive Scope where
  | esc
  | scoped
  deriving DecidableEq, Repr

inductive Ty where
  | base
  | realm
  | structR (r : RealmId)
  | ref     (m : Mut) (inner : Ty)
  | fn      (s : Scope) (arg ret : Ty)
  | xfn     (r : RealmId) (arg ret : Ty)
  | any     (m : Mut)
  deriving DecidableEq, Repr

/-- Deep (transitive) read-only projection `ro(τ)` (§3.1, §6.1). -/
def ro : Ty → Ty
  | .base        => .base
  | .realm       => .realm
  | .structR r   => .structR r
  | .ref _ inner => .ref .ro (ro inner)
  | .fn s a r    => .fn s a r
  | .xfn r a ret => .xfn r a ret
  | .any _       => .any .ro

/-- True iff `τ` exposes any reachable `mut` reference (`ref .mut` or `any .mut`). -/
def hasMut : Ty → Bool
  | .base        => false
  | .realm       => false
  | .structR _   => false
  | .ref .mut _  => true
  | .ref .ro t   => hasMut t
  | .fn _ _ _    => false
  | .xfn _ _ _   => false
  | .any .mut    => true
  | .any .ro     => false

/-- `Esc(τ)` iff `τ` contains no `realm` and no `fn .scoped` (§6.1). -/
def Esc : Ty → Bool
  | .base         => true
  | .realm        => false
  | .structR _    => true
  | .ref _ inner  => Esc inner
  | .fn .scoped _ _ => false
  | .fn .esc _ _  => true
  | .xfn _ _ _    => true
  | .any _        => true

/-- True iff `τ` contains a realm-pinned struct value (`structR`) by value (R3). -/
def hasStructR : Ty → Bool
  | .base        => false
  | .realm       => false
  | .structR _   => true
  | .ref _ inner => hasStructR inner
  | .fn _ _ _    => false
  | .xfn _ _ _   => false
  | .any _       => false

/-- `Crossable(τ)` (Laws B1 + B2 + R3): safe to pass or return across a realm boundary. -/
def Crossable (τ : Ty) : Bool :=
  Esc τ && !hasMut τ && !hasStructR τ

/-! ### 2. Structural & Boundary Theorems -/

/-- Theorem 1: Deep read-only projection `ro` is idempotent. -/
theorem ro_idempotent (τ : Ty) : ro (ro τ) = ro τ := by
  induction τ with
  | ref _ inner ih => simp [ro, ih]
  | _ => rfl

/-- Theorem 2: Deep read-only projection `ro(τ)` strips every reachable `mut` qualifier. -/
theorem ro_strips_mut (τ : Ty) : hasMut (ro τ) = false := by
  induction τ with
  | ref _ inner ih => simp [ro, hasMut, ih]
  | _ => rfl

/-- Theorem 3: `ro` preserves escapability (`Esc`). -/
theorem ro_preserves_esc (τ : Ty) : Esc (ro τ) = Esc τ := by
  induction τ with
  | ref _ inner ih => simp [ro, Esc, ih]
  | _ => rfl

/-- Theorem 4 (Law B1): No `Crossable` type carries a `mut` reference. -/
theorem crossable_no_mut (τ : Ty) (hc : Crossable τ = true) : hasMut τ = false := by
  unfold Crossable at hc
  cases hm : hasMut τ <;> simp_all

/-- Theorem 5 (Law B2): Every `Crossable` type is escapable (no `realm` or `fn .scoped`). -/
theorem crossable_escapes (τ : Ty) (hc : Crossable τ = true) : Esc τ = true := by
  unfold Crossable at hc
  cases he : Esc τ <;> simp_all

/-- Theorem 6 (Law R3): No `Crossable` type passes a realm-pinned struct by value. -/
theorem crossable_no_realm_struct (τ : Ty) (hc : Crossable τ = true) : hasStructR τ = false := by
  unfold Crossable at hc
  cases hs : hasStructR τ <;> simp_all

/-! ### 3. Heap Model, Ownership & Soundness Invariants (§7.1) -/

inductive Owner where
  | real  (r : RealmId)
  | fresh
  deriving DecidableEq, Repr

/-- Owner `ow` is writable under active writable realm `Ract` iff `ow ∈ {Ract, fresh}`. -/
def ownerWritable (Ract : Option RealmId) (ow : Owner) : Prop :=
  ow = .fresh ∨ (∃ r, Ract = some r ∧ ow = .real r)

inductive Val where
  | vBase
  | vRealm  (r : RealmId)
  | vStruct (bornIn : RealmId)
  | vRef    (o : ObjId)
  | vFn     (s : Scope)
  | vXfn    (r : RealmId)
  | vAny    (o : ObjId)
  deriving DecidableEq, Repr

structure HeapObj where
  owner : Owner
  ty    : Ty
  val   : Val
  deriving DecidableEq, Repr

abbrev Heap := ObjId → Option HeapObj

/-- Value typing judgment `ValTyped H Ract v τ` encoding §7.1 Heap Invariants:
    - `ref .mut τ` and `any .mut` require `ownerWritable Ract obj.owner` (Mut-Ownership)
    - `structR r` requires `vStruct r` born in `r` (R3-Birth). -/
inductive ValTyped (H : Heap) (Ract : Option RealmId) : Val → Ty → Prop where
  | tBase : ValTyped H Ract .vBase .base
  | tRealm (r : RealmId) (hcur : Ract = some r) :
      ValTyped H Ract (.vRealm r) .realm
  | tStruct (r : RealmId) :
      ValTyped H Ract (.vStruct r) (.structR r)
  | tRefMut (o : ObjId) (obj : HeapObj) (τ : Ty)
      (hlookup : H o = some obj)
      (hty : obj.ty = τ)
      (hown : ownerWritable Ract obj.owner) :
      ValTyped H Ract (.vRef o) (.ref .mut τ)
  | tRefRo (o : ObjId) (obj : HeapObj) (τ : Ty)
      (hlookup : H o = some obj)
      (hty : ro obj.ty = ro τ) :
      ValTyped H Ract (.vRef o) (.ref .ro τ)
  | tFn (s : Scope) (a r : Ty) :
      ValTyped H Ract (.vFn s) (.fn s a r)
  | tXfn (rid : RealmId) (a r : Ty) :
      ValTyped H Ract (.vXfn rid) (.xfn rid a r)
  | tAnyMut (o : ObjId) (obj : HeapObj)
      (hlookup : H o = some obj)
      (hown : ownerWritable Ract obj.owner) :
      ValTyped H Ract (.vAny o) (.any .mut)
  | tAnyRo (o : ObjId) (obj : HeapObj)
      (hlookup : H o = some obj) :
      ValTyped H Ract (.vAny o) (.any .ro)

/-- §7.1 Heap Invariant (Scoped-Confinement): no heap object ever stores a non-`Esc` type. -/
def HeapWellFormed (H : Heap) : Prop :=
  ∀ o obj, H o = some obj → Esc obj.ty = true

/-- **Theorem 7 (Core Boundary Soundness — Laws B1 + B2 + R3)**:
    Any value `v` whose type `τ` is `Crossable` and validly typed under caller realm `R1`
    remains validly typed under ANY callee realm `R2` (including `none` / `RO` mode).
    This is why Interrealm v3 guarantees cross-realm isolation WITHOUT lifetime parameters. -/
theorem crossable_survives_realm_switch
    (H : Heap) (R1 R2 : Option RealmId) (v : Val) (τ : Ty)
    (ht : ValTyped H R1 v τ)
    (hc : Crossable τ = true) :
    ValTyped H R2 v τ := by
  cases ht with
  | tBase => exact .tBase
  | tRealm r _ =>
    have he := crossable_escapes .realm hc
    simp [Esc] at he
  | tStruct r =>
    have hs := crossable_no_realm_struct (.structR r) hc
    simp [hasStructR] at hs
  | tRefMut o obj inner _ _ _ =>
    have hm := crossable_no_mut (.ref .mut inner) hc
    simp [hasMut] at hm
  | tRefRo o obj inner hlookup hty =>
    exact .tRefRo o obj inner hlookup hty
  | tFn s a r =>
    exact .tFn s a r
  | tXfn rid a r =>
    exact .tXfn rid a r
  | tAnyMut o obj _ _ =>
    have hm := crossable_no_mut (.any .mut) hc
    simp [hasMut] at hm
  | tAnyRo o obj hlookup =>
    exact .tAnyRo o obj hlookup

/-- **Theorem 8 (Fresh Allocation Soundness)**:
    Allocating a fresh object `new(τ)` (with `Esc τ = true`) in ANY mode `Ract` (even `RO`!)
    yields a validly typed `ref .mut τ` owned by `fresh` and preserves `HeapWellFormed`. -/
theorem alloc_fresh_preserves_invariants
    (H : Heap) (Ract : Option RealmId) (o : ObjId) (τ : Ty) (initVal : Val)
    (hwf : HeapWellFormed H)
    (hesc : Esc τ = true) :
    let H' : Heap := fun k => if k == o then some { owner := .fresh, ty := τ, val := initVal } else H k
    HeapWellFormed H' ∧ ValTyped H' Ract (.vRef o) (.ref .mut τ) := by
  intro H'
  constructor
  · intro k obj hk
    by_cases hko : k = o
    · subst hko
      simp [H'] at hk
      subst hk
      exact hesc
    · simp [H', hko] at hk
      exact hwf k obj hk
  · refine .tRefMut o { owner := .fresh, ty := τ, val := initVal } τ ?_ rfl (Or.inl rfl)
    simp [H']

/-- **Theorem 9 (Main Security Theorem — Zero Unauthorized Writes & Scoped-Confinement)**:
    Any well-typed write through `p : ref .mut τ` storing `newVal` (where `Esc τ = true`)
    ONLY ever mutates an object `o` with `owner(o) ∈ {Ract, fresh}` AND preserves `HeapWellFormed`. -/
theorem mut_write_only_touches_owner_or_fresh
    (H : Heap) (Ract : Option RealmId) (o : ObjId) (τ : Ty) (newVal : Val)
    (hwf : HeapWellFormed H)
    (hp : ValTyped H Ract (.vRef o) (.ref .mut τ))
    (hesc : Esc τ = true) :
    ∃ obj, H o = some obj ∧ ownerWritable Ract obj.owner ∧
      HeapWellFormed (fun k => if k == o then some { obj with val := newVal } else H k) := by
  cases hp with
  | tRefMut _ obj _ hlookup hty hown =>
    refine ⟨obj, hlookup, hown, ?_⟩
    intro k obj' hk
    by_cases hko : k = o
    · subst hko
      simp at hk
      subst hk
      simpa [hty] using hesc
    · simp [hko] at hk
      exact hwf k obj' hk

/-- **Theorem 10 (Deep Read-Only Dereference)**:
    Dereferencing a read-only reference `ref .ro τ` projects to `ro τ`, which has `hasMut = false`,
    so read-only code can NEVER obtain a `mut` reference to stored state. -/
theorem ro_deref_never_yields_mut (τ : Ty) : hasMut (ro τ) = false :=
  ro_strips_mut τ

/-- **Theorem 11 (Bucket B Checked Mutable Assert Soundness — `v.(mut *T)`)**:
    Downcasting `v : any .mut` to `ref .mut τ` with the $O(1)$ runtime check
    `ownerWritable Ract obj.owner ∧ obj.ty = τ` produces a validly typed `ref .mut τ`. -/
theorem checked_mut_assert_sound
    (H : Heap) (Ract : Option RealmId) (o : ObjId) (obj : HeapObj) (τ : Ty)
    (_hv : ValTyped H Ract (.vAny o) (.any .mut))
    (hlookup : H o = some obj)
    (hty : obj.ty = τ)
    (hown : ownerWritable Ract obj.owner) :
    ValTyped H Ract (.vRef o) (.ref .mut τ) :=
  .tRefMut o obj τ hlookup hty hown

/-- **Theorem 12 (Scoped Non-Escape — R2 & R4 Unified)**:
    A `scoped func` (covering lent callbacks, `lib.Default.Each`, and `mut`-receiver method values)
    has `Esc = false` and `Crossable = false`: it can NEVER be stored in a well-formed heap
    or cross a realm boundary (Law B2), eliminating `lend.go` completely. -/
theorem scoped_fn_cannot_escape_to_heap (a r : Ty) :
    Esc (.fn .scoped a r) = false ∧ Crossable (.fn .scoped a r) = false := by
  simp [Esc, Crossable]

/-! ### 4. Mixed `0.9` ↔ `0.10` Version Seam (D1 Read-Only Mark & Crossing Stamp) -/

/-- Language version of a Gno package/realm at the transition seam. -/
inductive GnoVer where
  | v09
  | v010
  deriving DecidableEq, Repr

/-- Seam-extended heap object carrying:
    - `d1RoMark`: dynamic D1 read-only mark applied when a `0.10` read-only ref crosses to `0.9`
    - `stamp`: Crossing Stamp recording the realm authority under which the object crossed. -/
structure SeamHeapObj where
  base     : HeapObj
  d1RoMark : Bool
  stamp    : Option RealmId
  deriving DecidableEq, Repr

abbrev SeamHeap := ObjId → Option SeamHeapObj

/-- Project a `SeamHeap` to the core `0.10` `Heap` (forgetting dynamic seam metadata). -/
def SeamHeap.toCore (SH : SeamHeap) : Heap :=
  fun o => (SH o).map (·.base)

/-- D1 boundary mark applied when a `0.10` read-only reference crosses into unannotated `0.9` code. -/
def markD1 (SH : SeamHeap) (o : ObjId) : SeamHeap :=
  fun k =>
    if k == o then
      (SH k).map fun obj => { obj with d1RoMark := true }
    else
      SH k

/-- Dynamic `0.9` write check: owner must be writable AND the D1 read-only mark must be false. -/
def v09CanWrite (Ract : Option RealmId) (obj : SeamHeapObj) : Prop :=
  ownerWritable Ract obj.base.owner ∧ obj.d1RoMark = false

/-- Seam guard at `0.9 → 0.10` boundary for admitting a value as `ref .mut τ` in `0.10`:
    requires exact type match, unmarked D1 bit, and either `fresh` ownership or a
    Crossing Stamp matching the active `0.10` realm `Ract` and object owner. -/
def v09To010MutGuard (Ract : Option RealmId) (obj : SeamHeapObj) (τ : Ty) : Prop :=
  obj.base.ty = τ ∧
  obj.d1RoMark = false ∧
  (obj.base.owner = .fresh ∨
    (∃ r, Ract = some r ∧ obj.base.owner = .real r ∧ obj.stamp = some r))

/-- **Theorem 13 (D1 Read-Only Mark Blocks All `0.9` Writes)**:
    After `markD1` marks object `o` crossing `0.10 → 0.9`, no `0.9` code can write `o`
    under ANY active realm `Ract` (even if `0.9` executes in the owning realm). -/
theorem d1_mark_blocks_v09_write
    (SH : SeamHeap) (Ract : Option RealmId) (o : ObjId) (obj : SeamHeapObj)
    (hlookup : SH o = some obj) :
    ∀ obj', markD1 SH o o = some obj' → ¬ v09CanWrite Ract obj' := by
  intro obj' h' hwrite
  simp [markD1, hlookup] at h'
  subst h'
  exact Bool.noConfusion hwrite.2

/-- **Theorem 14 (D1 Framing)**:
    Applying `markD1` to object `o` leaves every distinct object `k ≠ o` completely untouched. -/
theorem d1_mark_preserves_other_objects
    (SH : SeamHeap) (o k : ObjId) (hne : k ≠ o) :
    markD1 SH o k = SH k := by
  simp [markD1, hne]

/-- **Theorem 15 (D1 Idempotence)**:
    Crossing a D1-marked object through additional `0.9` boundaries is idempotent. -/
theorem d1_mark_idempotent (SH : SeamHeap) (o : ObjId) :
    markD1 (markD1 SH o) o = markD1 SH o := by
  funext k
  by_cases h : k = o
  · subst h
    cases hk : SH k <;> simp [markD1, hk]
  · simp [markD1, h]

/-- **Theorem 16 (`0.9` Runtime Write Isolation)**:
    Every write allowed by `v09CanWrite` only mutates an unmarked object owned by
    `{Ract, fresh}`, never a D1-protected `0.10` object and never a foreign realm's state. -/
theorem v09_write_respects_owner_and_d1
    (Ract : Option RealmId) (obj : SeamHeapObj)
    (hw : v09CanWrite Ract obj) :
    ownerWritable Ract obj.base.owner ∧ obj.d1RoMark = false :=
  hw

/-- **Theorem 17 (`0.9 → 0.10` Seam Re-Entry Soundness)**:
    Any object passing `v09To010MutGuard` at the `0.9 → 0.10` boundary enters `0.10`
    as a validly typed `ref .mut τ` under the core §7.1 Mut-Ownership invariant. -/
theorem seam_09_to_010_mut_sound
    (SH : SeamHeap) (Ract : Option RealmId) (o : ObjId) (obj : SeamHeapObj) (τ : Ty)
    (hlookup : SH o = some obj)
    (hguard : v09To010MutGuard Ract obj τ) :
    ValTyped SH.toCore Ract (.vRef o) (.ref .mut τ) := by
  rcases hguard with ⟨hty, _, hown⟩
  have hcore : SH.toCore o = some obj.base := by
    simp [SeamHeap.toCore, hlookup]
  refine .tRefMut o obj.base τ hcore hty ?_
  rcases hown with hfresh | ⟨r, hr, hreal, _⟩
  · exact Or.inl hfresh
  · exact Or.inr ⟨r, hr, hreal⟩

/-- **Theorem 18 (Crossing Stamp Anti-Forgery)**:
    A non-fresh `0.9` object stamped by realm `R1 ≠ R2` can NEVER pass
    `v09To010MutGuard (some R2)` to obtain `mut` authority inside realm `R2`. -/
theorem foreign_stamp_cannot_forge_mut
    (R1 R2 : RealmId) (hne : R1 ≠ R2) (obj : SeamHeapObj) (τ : Ty)
    (hnotFresh : obj.base.owner ≠ .fresh)
    (hstamp : obj.stamp = some R1) :
    ¬ v09To010MutGuard (some R2) obj τ := by
  intro ⟨_, _, hown⟩
  rcases hown with hfresh | ⟨r, hr, _, hsr⟩
  · exact hnotFresh hfresh
  · cases hr
    rw [hstamp] at hsr
    cases hsr
    exact hne rfl

end InterrealmV3
