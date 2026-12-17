package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBlindR10_Part1_CoreSoundness(t *testing.T) {
	t.Run("F1_multivalue_return_forwarding_copies_struct_cell", func(t *testing.T) {
		p := writeTempGno(t, `package poc1
type S struct { X int }
func makePair() (S, bool) { return S{X: 42}, true }
// @ ensures s.X == 42 && ok
func GoodForward() (s S, ok bool) {
	p := &s
	_ = p
	defer func() {}()
	return makePair()
}
`)
		vpr, tr, err := translatePackage([]string{p}, false)
		if err != nil || len(tr.errs) > 0 {
			t.Fatalf("translate error: err=%v errs=%v", err, tr.errs)
		}
		idx := strings.Index(vpr, "method GoodForward(")
		if idx < 0 {
			t.Fatal("missing GoodForward")
		}
		body := vpr[idx:]
		if !strings.Contains(body, "s_c.S_X := s.S_v_X") {
			t.Fatalf("multi-value return forwarding must write resultStructCell s_c.S_X:\n%s", body)
		}
	})

	t.Run("F2_retagged_interface_havoc_uses_gnoUnretag", func(t *testing.T) {
		p := writeTempGno(t, `package poc8f
type tagger interface { tag() }
type A struct { X int }
type B struct { X int }
// @ requires a != nil && owns(a.X)
// @ ensures owns(a.X) && a.X == 99
func (a *A) tag() { a.X = 99 }
// @ requires b != nil && owns(b.X)
// @ ensures owns(b.X) && b.X == 88
func (b *B) tag() { b.X = 88 }
func Check() int {
	a := &A{X: 1}
	b := (*B)(a)
	var x tagger = b
	a = nil
	b = nil
	x.tag()
	return x.(*B).X
}
`)
		vpr, tr, err := translatePackage([]string{p}, false)
		if err != nil || len(tr.errs) > 0 {
			t.Fatalf("translate error: err=%v errs=%v", err, tr.errs)
		}
		if !strings.Contains(vpr, "gnoUnretag(x).A_X") {
			t.Fatalf("retagged interface havoc must target gnoUnretag(x).A_X:\n%s", vpr)
		}
	})

	t.Run("F3_external_callback_contract_reenters_and_havocs", func(t *testing.T) {
		p := writeTempGno(t, `package poc16c
/*@
contract CB()
  requires true
  ensures  true
@*/
// @ invariant balance >= 0
var balance = 100
func Drain() { balance = 0 }
// @ requires cb is CB
func Run(cb func()) int {
	balance = -999
	cb()
	balance = 100
	cb()
	return balance
}
`)
		vpr, tr, err := translatePackage([]string{p}, false)
		if err != nil || len(tr.errs) > 0 {
			t.Fatalf("translate error: err=%v errs=%v", err, tr.errs)
		}
		idx := strings.Index(vpr, "method Run(")
		if idx < 0 {
			t.Fatal("missing Run")
		}
		body := vpr[idx:]
		if !strings.Contains(body, "assert globals().glob_balance >= 0") {
			t.Fatalf("external callback must assert package invariant before cb():\n%s", body)
		}
		if !strings.Contains(body, "slot_reentry()") {
			t.Fatalf("external callback must emit slot_reentry() havoc after cb():\n%s", body)
		}
	})

	t.Run("F4_spec_interface_vs_ptr_equality_boxes_typed_nil", func(t *testing.T) {
		p := writeTempGno(t, `package poc19
type T struct { X int }
// @ requires p == nil
// @ ensures result == p
func BadSpecNilEq(p *T) any { return nil }
// @ nopanic if x != p
func BadNopanicIfNil(x any, p *T) {
	if x == nil && p == nil {
		panic("boom")
	}
}
`)
		vpr, tr, err := translatePackage([]string{p}, false)
		if err != nil || len(tr.errs) > 0 {
			t.Fatalf("translate error: err=%v errs=%v", err, tr.errs)
		}
		if !strings.Contains(vpr, "nilBox__pgno_X2Eland_X2Fp_X2Ftranslated_X2Fpoc19_X2ET()") {
			t.Fatalf("spec interface-vs-ptr equality must box typed nil via nilBox_T():\n%s", vpr)
		}
	})

	t.Run("F7_immutableStructField_respects_same_shape_conversion_writes", func(t *testing.T) {
		p := writeTempGno(t, `// PKGPATH: gno.land/r/test/poc16d
package poc16d
// @ use "sort/sort"
import "sort"
type A struct { x int }
type B struct { x int }
var held *A
// @ requires held != nil ==> owns(held.x) && owned(held)
// @ ensures held != nil ==> owns(held.x)
func Mutate() {
	if held != nil {
		b := (*B)(held)
		b.x = 99
	}
}
// @ requires d != nil
func RunSort(d sort.Interface) int {
	a := &A{x: 1}
	held = a
	sort.Sort(d)
	return a.x
}
`)
		vpr, tr, err := translatePackage([]string{p}, false)
		if err != nil || len(tr.errs) > 0 {
			t.Fatalf("translate error: err=%v errs=%v", err, tr.errs)
		}
		idx := strings.Index(vpr, "method RunSort(")
		if idx < 0 {
			t.Fatal("missing RunSort")
		}
		body := vpr[idx:]
		if !strings.Contains(body, "exhale acc(a.A_x,") {
			t.Fatalf("RunSort must havoc a.A_x across sort.Sort when (*B)(held).x is written:\n%s", body)
		}
	})

	t.Run("F8_chain_coins_mutation_refused_in_parallel_incdec_copy_append", func(t *testing.T) {
		cases := []struct {
			name string
			src  string
		}{
			{
				name: "parallel_assign",
				src: `package p
import "chain"
// @ use "chain/origsend"
func Bad() int64 {
	c := chain.Coins{{Denom: "ugnot", Amount: 100}}
	c[0], _ = chain.Coin{Denom: "ugnot", Amount: 0}, 0
	return c.AmountOf("ugnot")
}
`,
			},
			{
				name: "incdec_field",
				src: `package p
import "chain"
// @ use "chain/origsend"
func Bad() int64 {
	c := chain.Coins{{Denom: "ugnot", Amount: 100}}
	c[0].Amount++
	return c.AmountOf("ugnot")
}
`,
			},
			{
				name: "append_resliced",
				src: `package p
import "chain"
// @ use "chain/origsend"
func Bad() int64 {
	c := chain.Coins{{Denom: "ugnot", Amount: 100}}
	_ = append(c[:0], chain.Coin{Denom: "ugnot", Amount: 0})
	return c.AmountOf("ugnot")
}
`,
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				p := writeTempGno(t, tc.src)
				_, tr, _ := translatePackage([]string{p}, false)
				if len(tr.errs) == 0 {
					t.Fatalf("expected chain.Coins mutation refusal for %s, got none", tc.name)
				}
			})
		}
	})

	t.Run("F10_safety_emits_slice_index_and_reslice_bounds", func(t *testing.T) {
		p := writeTempGno(t, `package poc34
func ReadOOB() int {
	s := make([]int, 1, 5)
	return s[3]
}
func WriteOOB() {
	s := make([]int, 1, 5)
	s[3] = 42
}
func ResliceOOB() []int {
	s := make([]int, 1, 5)
	return s[2:10]
}
`)
		vpr, tr, err := translatePackage([]string{p}, true)
		if err != nil || len(tr.errs) > 0 {
			t.Fatalf("translate error: err=%v errs=%v", err, tr.errs)
		}
		if strings.Count(vpr, "assert 0 <= 3 && 3 < s.slice_len // safety: index") < 2 {
			t.Fatalf("-safety must emit slice bounds assert on both read and write:\n%s", vpr)
		}
		if !strings.Contains(vpr, "assert 0 <= 2 && 2 <= 10 && 10 <= s.slice_cap // safety: index") {
			t.Fatalf("-safety must emit reslice bounds assert:\n%s", vpr)
		}
	})

	t.Run("F11_sort_intslice_no_ternary_in_trigger_and_selfcheck_catches_it", func(t *testing.T) {
		p := writeTempGno(t, `package poc8b
// @ use "sort/sort"
import "sort"
func SortInts(s []int) {
	sort.Sort(sort.IntSlice(s))
}
`)
		vpr, tr, err := translatePackage([]string{p}, false)
		if err != nil || len(tr.errs) > 0 {
			t.Fatalf("translate error: err=%v errs=%v", err, tr.errs)
		}
		if faults := selfCheck(vpr); len(faults) > 0 {
			t.Fatalf("selfCheck failed on sort.Sort(sort.IntSlice(s)): %v", faults)
		}
		badVpr := `
field slice_arr: Ref
field elem_Int: Int
function aloc(a: Ref, i: Int): Ref
method Bad(s: Ref) {
  exhale forall hq: Int :: { aloc((s == null ? null : s).slice_arr, hq) } 0 <= hq ==> acc(aloc(s.slice_arr, hq).elem_Int)
}
`
		if got := badTriggerTernary(badVpr); len(got) == 0 {
			t.Fatalf("badTriggerTernary must catch ternary inside quantifier trigger")
		}
	})

	_ = os.Remove
	_ = filepath.Join
}
