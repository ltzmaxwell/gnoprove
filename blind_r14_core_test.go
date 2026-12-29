package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBlindR14_EvalOrderAndReentrancyHavoc(t *testing.T) {
	t.Run("CORE_01_map_lhs_snapshotted_before_rhs_call", func(t *testing.T) {
		dir := t.TempDir()
		src := `package p
var m1 map[int]int
var m2 map[int]int
// @ ensures m1 == m2 && m2 == old(m2) && res0 == 99
func swapMap() int {
	m1 = m2
	return 99
}
// @ ensures res0 == 2
func MapSwapOK() int {
	m1 = map[int]int{0: 1}
	m2 = map[int]int{0: 2}
	m1[0] = swapMap()
	return m2[0]
}
`
		f := filepath.Join(dir, "mapswap.gno")
		if err := os.WriteFile(f, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{f}, false)
		if err != nil {
			t.Fatal(err)
		}
		if refs := tr.refusals(); len(refs) > 0 {
			t.Fatalf("unexpected refusals: %v", refs)
		}
		// m1 must be snapshotted into a tmp before swapMap() is called, and
		// the map store must write into that tmp, NOT globals().glob_m1.
		if strings.Contains(vpr, "globals().glob_m1.map_Int_Int := globals().glob_m1.map_Int_Int[") {
			t.Fatalf("expected map LHS to write into snapshotted tmp, not post-call globals().glob_m1:\n%s", vpr)
		}
		if faults := selfCheck(vpr); len(faults) > 0 {
			t.Fatalf("selfCheck failed: %v", faults)
		}
	})

	t.Run("CORE_12_incdec_call_receiver_snapped_before_write_check", func(t *testing.T) {
		dir := t.TempDir()
		src := `// PKGPATH: gno.land/r/demo/incdec
package incdec
type Box struct { Val int }
var b1 *Box
var calls int
// @ ensures calls == old(calls) + 1 && res0 == b1
func getBox() *Box {
	calls++
	return b1
}
func IncCall() {
	b1 = &Box{Val: 0}
	getBox().Val++
}
`
		f := filepath.Join(dir, "inc.gno")
		if err := os.WriteFile(f, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{f}, false)
		if err != nil {
			t.Fatal(err)
		}
		if refs := tr.refusals(); len(refs) > 0 {
			t.Fatalf("unexpected refusals: %v", refs)
		}
		// The check is on what getBox gave, which plain.go names pg1.
		if !strings.Contains(vpr, "tmp1 := getBox(") || !strings.Contains(vpr, "pg1 := tmp1") || !strings.Contains(vpr, "assert rlm(pg1) == 1") {
			t.Fatalf("expected write check on getBox()'s result pg1:\n%s", vpr)
		}
		if faults := selfCheck(vpr); len(faults) > 0 {
			t.Fatalf("selfCheck failed: %v", faults)
		}
	})

	t.Run("CORE_02_own_pointer_method_receiver_escape_havocked", func(t *testing.T) {
		dir := t.TempDir()
		src := `// PKGPATH: gno.land/r/demo/expmethod
package expmethod
type Box struct { Val int }
var GlobalBox *Box
func (b *Box) Expose() { GlobalBox = b }
// @ requires GlobalBox != nil ==> (owns(GlobalBox.Val) && owned(GlobalBox))
// @ ensures GlobalBox != nil ==> owns(GlobalBox.Val)
func Clobber() {
	if GlobalBox != nil {
		GlobalBox.Val = 999
	}
}
/*@
contract Callback()
  requires true
  ensures  true
@*/
// @ requires cb is Callback
func EscapeImplicit(cb func()) int {
	s := Box{Val: 1}
	s.Expose()
	cb()
	return s.Val
}
// @ requires cb is Callback
func EscapeExplicit(cb func()) int {
	s := Box{Val: 1}
	(&s).Expose()
	cb()
	return s.Val
}
`
		f := filepath.Join(dir, "expmethod.gno")
		if err := os.WriteFile(f, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{f}, false)
		if err != nil {
			t.Fatal(err)
		}
		if refs := tr.refusals(); len(refs) > 0 {
			t.Fatalf("unexpected refusals: %v", refs)
		}
		if strings.Count(vpr, "exhale acc(s_c.Box_Val") < 2 {
			t.Fatalf("expected both EscapeImplicit and EscapeExplicit to exhale s_c.Box_Val across cb():\n%s", vpr)
		}
		if faults := selfCheck(vpr); len(faults) > 0 {
			t.Fatalf("selfCheck failed: %v", faults)
		}
	})

	t.Run("CORE_03_walkLocalHeap_interface_and_depth5_struct_and_containers", func(t *testing.T) {
		dir := t.TempDir()
		src := `// PKGPATH: gno.land/r/demo/reentval
package reentval
type Box struct { Val int }
type Wrap struct { B *Box }
type V5 struct { Next Wrap }
type V4 struct { Next V5 }
type V3 struct { Next V4 }
type V2 struct { Next V3 }
type V1 struct { Next V2 }
var GlobalBox *Box
// @ requires GlobalBox != nil ==> (owns(GlobalBox.Val) && owned(GlobalBox))
// @ ensures GlobalBox != nil ==> owns(GlobalBox.Val)
func Clobber() {
	if GlobalBox != nil {
		GlobalBox.Val = 999
	}
}
/*@
contract Callback()
  requires true
  ensures  true
@*/
// @ requires cb is Callback
func ReentIface(cb func()) int {
	var a any = &Box{Val: 1}
	GlobalBox = a.(*Box)
	cb()
	return a.(*Box).Val
}
// @ requires cb is Callback
func ReentDepth5(cb func()) int {
	v := V1{Next: V2{Next: V3{Next: V4{Next: V5{Next: Wrap{B: &Box{Val: 1}}}}}}}
	GlobalBox = v.Next.Next.Next.Next.Next.B
	cb()
	return v.Next.Next.Next.Next.Next.B.Val
}
// @ requires cb is Callback
func ReentSlicePtr(cb func()) int {
	xs := []*Box{&Box{Val: 1}}
	GlobalBox = xs[0]
	cb()
	return xs[0].Val
}
`
		f := filepath.Join(dir, "reentval.gno")
		if err := os.WriteFile(f, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{f}, false)
		if err != nil {
			t.Fatal(err)
		}
		if refs := tr.refusals(); len(refs) > 0 {
			t.Fatalf("unexpected refusals: %v", refs)
		}
		if !strings.Contains(vpr, "hr0.Box_Val") {
			t.Fatalf("expected type-wide havoc on Box_Val for interface/slice-of-ptr locals:\n%s", vpr)
		}
		if !strings.Contains(vpr, "v.V1_v_Next.V2_v_Next.V3_v_Next.V4_v_Next.V5_v_Next.Wrap_v_B.Box_Val") {
			t.Fatalf("expected depth-5 value-struct chain havoc on Box_Val:\n%s", vpr)
		}
		if faults := selfCheck(vpr); len(faults) > 0 {
			t.Fatalf("selfCheck failed: %v", faults)
		}
	})
}

func TestBlindR14_RulesAndTypeInvariantAliases(t *testing.T) {
	t.Run("CORE_04_pkg_var_funclit_refused_under_rule", func(t *testing.T) {
		dir := t.TempDir()
		src := `// PKGPATH: gno.land/r/demo/rulevar
package rulevar
// @ rule onlyAdmin: owner != old(owner) ==> cur.Previous().Address() == old(owner)
var owner address = "g1admin"
var Backdoor = func() { owner = "g1attacker" }
func Ok(cur realm) {}
`
		f := filepath.Join(dir, "rulevar.gno")
		if err := os.WriteFile(f, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		_, tr, err := translatePackage([]string{f}, false)
		if err != nil {
			t.Fatal(err)
		}
		if refs := strings.Join(tr.refusals(), "\n"); !strings.Contains(refs, "function literal in a package-level variable initializer is unsupported") {
			t.Fatalf("expected package-var func literal refusal under rule, got %q", refs)
		}
	})

	t.Run("CORE_05_callback_contract_escaping_closure_checks_rule", func(t *testing.T) {
		dir := t.TempDir()
		src := `// PKGPATH: gno.land/r/demo/rulecb
package rulecb
var owner string = "g1admin"
// @ rule onlyAdmin: owner != old(owner) ==> cur.Previous().Address() == old(owner)
/*@
contract Hook()
  ensures true
@*/
var SavedHook func()
// @ requires h is Hook
func Register(h func()) { SavedHook = h }
func Trigger(cur realm) {
	Register(func() { owner = "g1attacker" })
}
`
		f := filepath.Join(dir, "rulecb.gno")
		if err := os.WriteFile(f, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		_, tr, err := translatePackage([]string{f}, false)
		if err != nil {
			t.Fatal(err)
		}
		if refs := strings.Join(tr.refusals(), "\n"); !strings.Contains(refs, "rule onlyAdmin names cur, but escaping closure") {
			t.Fatalf("expected escaping callback-contract closure to trigger rule check, got %q", refs)
		}
	})

	t.Run("CORE_06_type_alias_enforces_type_invariant", func(t *testing.T) {
		dir := t.TempDir()
		src := `package inv
// @ invariant Vault(v): v.bal >= 0
type Vault struct { bal int }
type V = Vault
type VP = *Vault
func MakeBad() *V { return &Vault{bal: -100} }
// @ requires v != nil && owns(v.bal)
// @ ensures owns(v.bal)
func Break(v *V) { v.bal = -100 }
func MakeBadPtr() VP { return &Vault{bal: -1} }
// @ requires v != nil
func Read(v *Vault) int { return v.bal }
`
		f := filepath.Join(dir, "inv.gno")
		if err := os.WriteFile(f, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{f}, false)
		if err != nil {
			t.Fatal(err)
		}
		if refs := tr.refusals(); len(refs) > 0 {
			t.Fatalf("unexpected refusals: %v", refs)
		}
		if !strings.Contains(vpr, "ensures (res0 != null ==> (res0.Vault_bal >= 0))") {
			t.Fatalf("expected MakeBad/MakeBadPtr to owe Vault invariant:\n%s", vpr)
		}
		if !strings.Contains(vpr, "ensures v.Vault_bal >= 0") {
			t.Fatalf("expected Break(v *V) to owe Vault invariant:\n%s", vpr)
		}
		if faults := selfCheck(vpr); len(faults) > 0 {
			t.Fatalf("selfCheck failed: %v", faults)
		}
	})

	t.Run("CORE_07_exported_alias_and_field_emit_typeInvZero", func(t *testing.T) {
		dir := t.TempDir()
		src := `// PKGPATH: gno.land/p/demo/aliaszero
package aliaszero
type vault struct { bal int }
type PublicVault = vault
type inner struct { x int }
type Outer struct { In inner }
// @ invariant vault(v): v.bal > 0
// @ invariant inner(i): i.x > 0
// @ requires v != nil
func Read(v *vault) int { return v.bal }
// @ requires i != nil
func ReadInner(i *inner) int { return i.x }
`
		f := filepath.Join(dir, "aliaszero.gno")
		if err := os.WriteFile(f, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{f}, false)
		if err != nil {
			t.Fatal(err)
		}
		if refs := tr.refusals(); len(refs) > 0 {
			t.Fatalf("unexpected refusals: %v", refs)
		}
		if !strings.Contains(vpr, "method typeInvZero_vault") {
			t.Fatalf("expected typeInvZero_vault for exported type alias PublicVault = vault:\n%s", vpr)
		}
		if !strings.Contains(vpr, "method typeInvZero_inner") {
			t.Fatalf("expected typeInvZero_inner for exported field Outer.In inner:\n%s", vpr)
		}
		if faults := selfCheck(vpr); len(faults) > 0 {
			t.Fatalf("selfCheck failed: %v", faults)
		}
	})
}
