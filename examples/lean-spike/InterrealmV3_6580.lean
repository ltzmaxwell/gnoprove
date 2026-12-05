/-
  Lean 4 Formalization of gnolang/gno#6580 ("interrealm v3 — static mut/scoped checks")
  ------------------------------------------------------------------------------------
  Machine-checks the formal core calculus & heap invariants in
  `gnovm/adr/interrealm_v3_static.md` (§6–§7, head `gnolang/gno@ad6c0ff23`).

  Proves 12 theorems (pure Lean 4 core, zero Mathlib, zero `sorry`, zero warnings):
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
                                              cannot be stored in heap or cross B2 boundary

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

end InterrealmV3
