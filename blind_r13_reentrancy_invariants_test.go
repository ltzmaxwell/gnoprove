package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBlindR13_Part2_ReentrancyAndInvariantGlobals(t *testing.T) {
	t.Run("C03_walkLocalHeap_structval_array_nested_recursive_and_unexported_mid", func(t *testing.T) {
		dir := t.TempDir()
		src := `package walklocalbug

/*@
contract Action()
@*/

type Box struct { V int }
type Wrap struct { B *Box }
type outerVal struct { in Wrap }
type node struct { V int; next *node }
type innerPriv struct { secret int }
type midUnexported struct { P *innerPriv }

var (
	ExportedBox *Box
	heldNode    *node
	heldMid     midUnexported
	zeroMid     = midUnexported{P: &innerPriv{secret: 7}}
)

// @ requires heldNode != nil ==> owns(heldNode.V)
// @ ensures heldNode != nil ==> owns(heldNode.V)
func ExportedMutNode() {
	if heldNode != nil { heldNode.V = 99 }
}
func GetMid() midUnexported { return heldMid }
func GetZeroMid() midUnexported { return zeroMid }

// @ requires cb is Action
// @ ensures res == 1
func BugStructValLocal(cb func()) (res int) {
	w := Wrap{B: &Box{V: 1}}
	ExportedBox = w.B
	cb()
	return w.B.V
}

// @ requires cb is Action
// @ ensures res == 1
func BugArrayLocal(cb func()) (res int) {
	arr := [1]*Box{&Box{V: 1}}
	ExportedBox = arr[0]
	cb()
	return arr[0].V
}

// @ requires cb is Action
// @ ensures res == 1
func BugNestedStructValField(cb func()) (res int) {
	o := &outerVal{in: Wrap{B: &Box{V: 1}}}
	ExportedBox = o.in.B
	cb()
	return o.in.B.V
}

// @ requires cb is Action
// @ ensures res == 2
func BugRecursiveSeenSkip(cb func()) (res int) {
	a := &node{V: 1, next: &node{V: 2}}
	heldNode = a.next
	cb()
	return a.next.V
}

// @ requires cb is Action
// @ ensures res == 42
func BugUnexportedMidAddressable(cb func()) (res int) {
	p := &innerPriv{secret: 42}
	heldMid = midUnexported{P: p}
	cb()
	return p.secret
}
`
		f := filepath.Join(dir, "walk.gno")
		if err := os.WriteFile(f, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{f}, false)
		if err != nil {
			t.Fatal(err)
		}
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		if faults := selfCheck(vpr); len(faults) > 0 {
			t.Fatalf("unexpected selfCheck faults: %v", faults)
		}
		for _, want := range []string{
			"w.Wrap_v_B.Box_V",
			"arr[0].Box_V",
			"o.outerVal_in.Wrap_v_B.Box_V",
			"hr0.node_V",
			"p.innerPriv_secret",
		} {
			if !strings.Contains(vpr, want) {
				t.Errorf("expected reentrancy havoc to cover %q in emitted Viper", want)
			}
		}
	})

	t.Run("C04_closure_stored_via_own_helper_marks_escaping_and_havocs", func(t *testing.T) {
		dir := t.TempDir()
		src := `package p
/*@
contract Action()
  requires true
  ensures  true
@*/
type privBox struct { val int }
var savedCb func()
func store(f func()) { savedCb = f }
func RunSaved() {
	if savedCb != nil { savedCb() }
}
// @ requires cb is Action
// @ ensures res0 == 1
func BugClosurePrivStruct(cb func()) int {
	b := privBox{val: 1}
	_ = &b
	store(func() { b.val = 99 })
	cb()
	return b.val
}
`
		f := filepath.Join(dir, "clos.gno")
		if err := os.WriteFile(f, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{f}, false)
		if err != nil {
			t.Fatal(err)
		}
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		if faults := selfCheck(vpr); len(faults) > 0 {
			t.Fatalf("unexpected selfCheck faults: %v", faults)
		}
		if !strings.Contains(vpr, "exhale ClosureEnv(") || !strings.Contains(vpr, "inhale ClosureEnv(") {
			t.Fatalf("expected escaping closure lit1 to be lent/havocked via ClosureEnv across cb()")
		}
	})

	t.Run("C05_rule_bypass_via_global_array_of_pointers_refused", func(t *testing.T) {
		dir := t.TempDir()
		src := `// PKGPATH: gno.land/r/test/rulebypass
// @ rule onlyOwnerCanMutate: reads(boxes[0].owner, 1/2) && (cur.Previous().Address() == old(boxes[0].owner) || boxes[0].owner == old(boxes[0].owner))
package rulebypass
type Box struct { owner address }
var boxes [1]*Box
// @ requires owns(h[0].owner) && owned(h[0])
// @ ensures owns(h[0].owner) && h[0].owner == "g1evil"
func hijackHelper(h [1]*Box) { h[0].owner = "g1evil" }
// @ requires owns(boxes[0].owner) && owned(boxes[0])
// @ ensures owns(boxes[0].owner) && boxes[0].owner == "g1evil"
func Hijack() { hijackHelper(boxes) }
`
		f := filepath.Join(dir, "arrrule.gno")
		if err := os.WriteFile(f, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		_, tr, err := translatePackage([]string{f}, false)
		if err != nil {
			t.Fatal(err)
		}
		refs := strings.Join(tr.refusals(), "\n")
		if !strings.Contains(refs, "non-crossing entry Hijack writes boxes") {
			t.Fatalf("expected refusal for non-crossing array mutation, got %q", refs)
		}
	})

	t.Run("Guard_CRIT1_indirect_field_alias_global_mutation_refused_for_rule_and_typeinv", func(t *testing.T) {
		dir := t.TempDir()
		srcRule := `// PKGPATH: gno.land/r/demo/pocinv
package p
type Cfg struct { owner address }
type Wrap struct { c *Cfg }
var cfg = &Cfg{owner: address("g1alice")}
// @ invariant cfg != nil && owns(cfg.owner) && owned(cfg)
// @ rule onlyOwner: cfg.owner == old(cfg.owner) || cur.Previous().Address() == old(cfg.owner)
func Steal(next address) {
	w := &Wrap{}
	w.c = cfg
	p := w.c
	p.owner = next
}
`
		f1 := filepath.Join(dir, "rule_field_alias.gno")
		if err := os.WriteFile(f1, []byte(srcRule), 0o644); err != nil {
			t.Fatal(err)
		}
		_, tr1, err := translatePackage([]string{f1}, false)
		if err != nil {
			t.Fatal(err)
		}
		if refs := strings.Join(tr1.refusals(), "\n"); !strings.Contains(refs, "non-crossing entry Steal writes cfg") {
			t.Fatalf("expected rule bypass refusal via struct-field alias, got %q", refs)
		}

		srcInv := `// PKGPATH: gno.land/r/demo/typeinvmut
package typeinvmut
type Cfg struct { limit int }
type Wrap struct { c *Cfg }
type item struct { val int }
var cfg = &Cfg{limit: 100}
// @ invariant cfg != nil && owns(cfg.limit) && owned(cfg)
// @ invariant item(it): it.val <= cfg.limit
func NewItem(v int) *item { return &item{val: v} }
func LowerLimit() {
	w := &Wrap{}
	w.c = cfg
	p := w.c
	p.limit = 0
}
func Check(it *item) int { return it.val }
`
		f2 := filepath.Join(dir, "typeinv_field_alias.gno")
		if err := os.WriteFile(f2, []byte(srcInv), 0o644); err != nil {
			t.Fatal(err)
		}
		_, tr2, err := translatePackage([]string{f2}, false)
		if err != nil {
			t.Fatal(err)
		}
		if refs := strings.Join(tr2.refusals(), "\n"); !strings.Contains(refs, "it reads cfg, which LowerLimit writes") {
			t.Fatalf("expected type-invariant global mutation refusal, got %q", refs)
		}
	})

	t.Run("C06_typeinv_transitive_mutated_and_exported_global_reads_refused", func(t *testing.T) {
		dir := t.TempDir()
		srcMut := `// @ invariant Vault(v): v.bal == 0 || getFlag()
package p
type cfg struct { ok bool }
var state = &cfg{ok: true}
// @ pure
// @ requires reads(state.ok, 1/2)
func getFlag() bool { return state.ok }
type Vault struct { bal int }
// @ requires owns(state.ok)
// @ ensures owns(state.ok)
func DisableFlag() { state.ok = false }
// @ requires reads(state.ok, 1/2)
// @ ensures reads(state.ok, 1/2)
func CheckVault(v *Vault) bool { return state.ok }
`
		f1 := filepath.Join(dir, "tinv_mut.gno")
		if err := os.WriteFile(f1, []byte(srcMut), 0o644); err != nil {
			t.Fatal(err)
		}
		_, tr1, err := translatePackage([]string{f1}, false)
		if err != nil {
			t.Fatal(err)
		}
		if refs := strings.Join(tr1.refusals(), "\n"); !strings.Contains(refs, "transitively reads state (via getFlag), which DisableFlag writes") {
			t.Fatalf("expected transitive mutated global refusal, got %q", refs)
		}

		srcExp := `// @ invariant Vault(v): v.bal == 0 || getExportedFlag()
package p
var ExportedFlag = true
// @ pure
func getExportedFlag() bool { return ExportedFlag }
type Vault struct { bal int }
func CheckVault(v *Vault) bool { return ExportedFlag }
`
		f2 := filepath.Join(t.TempDir(), "tinv_exp.gno")
		if err := os.WriteFile(f2, []byte(srcExp), 0o644); err != nil {
			t.Fatal(err)
		}
		_, tr2, err := translatePackage([]string{f2}, false)
		if err != nil {
			t.Fatal(err)
		}
		if refs := strings.Join(tr2.refusals(), "\n"); !strings.Contains(refs, "transitively reads the exported package variable ExportedFlag") {
			t.Fatalf("expected transitive exported global refusal, got %q", refs)
		}
	})

	t.Run("Guard_MED1_rule_does_not_bind_non_realm_cur_param", func(t *testing.T) {
		dir := t.TempDir()
		src := `// PKGPATH: gno.land/r/demo/fakecur
package p
type FakeRealm struct{}
func (FakeRealm) Previous() FakeRealm { return FakeRealm{} }
func (FakeRealm) Address() address { return address("g1alice") }
var owner = address("g1alice")
// @ rule onlyOwner: owner == old(owner) || cur.Previous().Address() == old(owner)
func Steal(cur FakeRealm, next address) { owner = next }
`
		f := filepath.Join(dir, "fakecur.gno")
		if err := os.WriteFile(f, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		_, tr, err := translatePackage([]string{f}, false)
		if err != nil {
			t.Fatal(err)
		}
		if refs := strings.Join(tr.refusals(), "\n"); !strings.Contains(refs, "non-crossing entry Steal writes owner") {
			t.Fatalf("expected FakeRealm cur param to be treated as non-crossing, got %q", refs)
		}
	})

	t.Run("R13_7_locSafetyGuard_nested_unbox_and_undefined_ident", func(t *testing.T) {
		got1 := locSafetyGuard("unbox_Post(res0.Board_Meta).Post_v_Replies.anon_posts")
		want1 := "res0 != null && perm(res0.Board_Meta) > none && unbox_Post(res0.Board_Meta).Post_v_Replies != null"
		if got1 != want1 {
			t.Fatalf("locSafetyGuard nested unbox:\ngot:  %q\nwant: %q", got1, want1)
		}
		got2 := locSafetyGuard("unbox_Proposal(r.ProposalRequest_v_filter.VoteRequest_Metadata).Proposal_v_executor.SafeExecutor_e")
		want2 := "r.ProposalRequest_v_filter != null && perm(r.ProposalRequest_v_filter.VoteRequest_Metadata) > none && unbox_Proposal(r.ProposalRequest_v_filter.VoteRequest_Metadata).Proposal_v_executor != null"
		if got2 != want2 {
			t.Fatalf("locSafetyGuard deep unbox:\ngot:  %q\nwant: %q", got2, want2)
		}
		got3 := locSafetyGuard("a[0][1].Box_V")
		want3 := "0 <= 0 && 0 < |a| && 0 <= 1 && 1 < |a[0]| && a[0][1] != null"
		if got3 != want3 {
			t.Fatalf("locSafetyGuard nested index:\ngot:  %q\nwant: %q", got3, want3)
		}
		got4 := locSafetyGuard("o.a.b")
		want4 := "o != null && perm(o.a) > none && o.a != null"
		if got4 != want4 {
			t.Fatalf("locSafetyGuard ref chain:\ngot:  %q\nwant: %q", got4, want4)
		}

		dir := t.TempDir()
		f := filepath.Join(dir, "undef.gno")
		if err := os.WriteFile(f, []byte("package p\nfunc f(x int) int { return x }\nfunc g() int { return f(noSuchName) }\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{f}, false)
		if err != nil {
			t.Fatal(err)
		}
		if refs := strings.Join(tr.refusals(), "\n"); !strings.Contains(refs, "undefined identifier noSuchName") {
			t.Fatalf("expected undefined identifier refusal, got %q", refs)
		}
		if faults := selfCheck(vpr); len(faults) > 0 {
			t.Fatalf("selfCheck failed after refusing undefined ident: %v", faults)
		}
	})
}
