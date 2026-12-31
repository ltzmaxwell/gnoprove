package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBlindR11_Part1_CoreTranslation(t *testing.T) {
	t.Run("C01_typed_nil_func_boxed_into_any_refused", func(t *testing.T) {
		dir := t.TempDir()
		p := filepath.Join(dir, "fn_nil.gno")
		src := `package fnnil

type MyFunc func()
type Holder struct { a any }

// @ ensures res0 == true
func NamedFuncNilIsNil() bool {
	var fn MyFunc = nil
	var a any = fn
	return a == nil
}

// @ ensures res0 == true
func StructUnkeyedFuncNilIsNil() bool {
	var fn func() = nil
	h := Holder{fn}
	return h.a == nil
}
`
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		_, tr, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatal(err)
		}
		refs := strings.Join(tr.refusals(), "\n")
		if len(tr.refusals()) < 2 {
			t.Fatalf("expected both NamedFuncNilIsNil and StructUnkeyedFuncNilIsNil to be refused, got:\n%s", refs)
		}
	})

	t.Run("C02_callback_param_overwrite_via_comma_ok_refused", func(t *testing.T) {
		dir := t.TempDir()
		p := filepath.Join(dir, "cb_ok.gno")
		src := `package cbok

/*@
contract AlwaysZero() int
  ensures result == 0
@*/

// @ requires cb is AlwaysZero
// @ ensures res0 == 0
func OverwriteViaMapLookup(cb func() int) int {
	bad := func() int { return 999 }
	m := map[int]func() int{0: bad}
	var ok bool
	cb, ok = m[0]
	_ = ok
	return cb()
}

// @ requires cb is AlwaysZero
func OverwriteViaTypeAssert(cb func() int, x any) int {
	var ok bool
	cb, ok = x.(func() int)
	_ = ok
	return cb()
}
`
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		_, tr, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatal(err)
		}
		refs := strings.Join(tr.refusals(), "\n")
		if !strings.Contains(refs, "callback parameter cb") || len(tr.refusals()) < 2 {
			t.Fatalf("expected callback parameter reassignment refusals, got:\n%s", refs)
		}
	})

	t.Run("C03_spec_iface_eq_expands_blank_fields_and_floats", func(t *testing.T) {
		dir := t.TempDir()
		p := filepath.Join(dir, "spec_eq.gno")
		src := `package speceq

type S struct {
	_ int
	x int
}

// @ ensures a != b
func BlankFieldSpecNeq() (a any, b any) {
	return S{1, 10}, S{2, 10}
}

// @ ensures res0 == res0
func NaNSpecEq(x float64) any {
	return x
}
`
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatal(err)
		}
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		if faults := selfCheck(vpr); len(faults) > 0 {
			t.Fatalf("selfCheck failed: %v", faults)
		}
		if !strings.Contains(vpr, "ifaceRefEq(a, b)") || !strings.Contains(vpr, "fEq(unboxFlt(res0), unboxFlt(res0))") {
			t.Fatalf("expected spec interface ==/!= to expand via ifaceEq (ifaceRefEq + fEq):\n%s", vpr)
		}
	})

	t.Run("C05_slot_global_overwrite_via_range_refused", func(t *testing.T) {
		dir := t.TempDir()
		p := filepath.Join(dir, "slot_range.gno")
		src := `package slotrange

/*@
contract AlwaysZero() int
  ensures result == 0
contract NotZero() int
  ensures result == 999
@*/

// @ slot AlwaysZero
var hook func() int

// @ slot NotZero
var badSlot func() int

func bad() int { return 999 }

func OverwriteSlotDirectRange() int {
	badSlot = bad
	b := badSlot
	fs := [1]func() int{b}
	for _, hook = range fs {
	}
	return hook()
}
`
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		_, tr, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatal(err)
		}
		refs := strings.Join(tr.refusals(), "\n")
		if !strings.Contains(refs, "a callback supplied where AlwaysZero is required") {
			t.Fatalf("expected slot range assignment refusal, got:\n%s", refs)
		}
	})

	t.Run("C06_comma_ok_global_write_breaks_init_only_global", func(t *testing.T) {
		dir := t.TempDir()
		p := filepath.Join(dir, "init_only.gno")
		src := `package initonly

/*@
contract Hook()
  ensures true
@*/

var secret int

func init() { secret = 10 }

func Mutate() {
	m := map[int]int{0: 999}
	var ok bool
	secret, ok = m[0]
	_ = ok
}

// @ requires cb is Hook
// @ ensures res0 == secret
func ReadAcrossCallback(cb func()) int {
	before := secret
	cb()
	return before
}
`
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatal(err)
		}
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		if faults := selfCheck(vpr); len(faults) > 0 {
			t.Fatalf("selfCheck failed: %v", faults)
		}
		body := extractMethodBody(t, vpr, "method ReadAcrossCallback(")
		if !strings.Contains(body, "exhale acc(globals().glob_secret") {
			t.Fatalf("expected reentrancy havoc on globals().glob_secret in ReadAcrossCallback:\n%s", body)
		}
	})

	t.Run("C07_switch_nil_slice_uses_isNilSlice", func(t *testing.T) {
		dir := t.TempDir()
		p := filepath.Join(dir, "sw_nil.gno")
		src := `package swnil

// @ ensures res0 == true
func SwitchNilSlice() bool {
	var s []int
	switch s {
	case nil:
		return true
	}
	return false
}
`
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatal(err)
		}
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		if faults := selfCheck(vpr); len(faults) > 0 {
			t.Fatalf("selfCheck failed: %v", faults)
		}
		body := extractMethodBody(t, vpr, "method SwitchNilSlice(")
		if !strings.Contains(body, "isNilSlice(") {
			t.Fatalf("expected SwitchNilSlice to compare nil slice with isNilSlice(...):\n%s", body)
		}
	})

	t.Run("C08_defer_banker_emits_bankerCallAssert", func(t *testing.T) {
		dir := t.TempDir()
		p := filepath.Join(dir, "defer_bank.gno")
		src := `// @ use "chain/banker"
package deferbank

import "chain/banker"

func DeferBadIssue(cur realm, to address) {
	b := banker.NewBanker(banker.BankerTypeRealmIssue, cur)
	defer b.IssueCoin(to, "UPPERCASE_BAD", 10)
}
`
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatal(err)
		}
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		if faults := selfCheck(vpr); len(faults) > 0 {
			t.Fatalf("selfCheck failed: %v", faults)
		}
		body := extractMethodBody(t, vpr, "method DeferBadIssue(")
		if !strings.Contains(body, "assert validIssueDenom(") {
			t.Fatalf("expected DeferBadIssue to emit bankerCallAssert validIssueDenom:\n%s", body)
		}
	})

	t.Run("H01_comma_ok_struct_field_and_array_elem_refused_and_selfcheck_guards", func(t *testing.T) {
		dir := t.TempDir()
		p := filepath.Join(dir, "slot_bad.gno")
		src := `package slotbad

type S struct { x int }

func StructFieldSlot(m map[int]int) {
	var s S
	var ok bool
	s.x, ok = m[0]
	_ = ok
}

func ArrayElemSlot(m map[int]int) {
	var a [2]int
	var ok bool
	a[0], ok = m[0]
	_ = ok
}
`
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		_, tr, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatal(err)
		}
		if len(tr.refusals()) < 2 {
			t.Fatalf("expected both StructFieldSlot and ArrayElemSlot to be refused, got: %v", tr.refusals())
		}
		// Defense in depth: selfCheck catches raw a[0] := and s.S_v_x :=
		if got := badAssignTargets("adt S_v { S_v_mk(S_v_x: Int) }\nmethod M()\n{\n  a[0] := 1\n  s.S_v_x := 2\n}\n"); len(got) != 2 {
			t.Fatalf("badAssignTargets expected 2 faults, got %v", got)
		}
	})

	t.Run("H02_hex_float_int_and_escaped_single_quote_rune", func(t *testing.T) {
		dir := t.TempDir()
		p := filepath.Join(dir, "lits.gno")
		src := `package lits

// @ ensures res0 == 4
func HexFloatInt() int {
	var x int = 0x1p2
	return x
}

// @ ensures res0 == '\''
func SingleQuoteSpec() rune {
	return '\''
}
`
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatal(err)
		}
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		if faults := selfCheck(vpr); len(faults) > 0 {
			t.Fatalf("selfCheck failed: %v", faults)
		}
		if strings.Contains(vpr, "0x1p2") || strings.Contains(vpr, `'\''`) {
			t.Fatalf("raw unparsed Gno literals leaked into Viper:\n%s", vpr)
		}
		if !strings.Contains(vpr, "ensures res0 == 39") || !strings.Contains(vpr, "x := 4") {
			t.Fatalf("expected parsed decimal literals (4 and 39):\n%s", vpr)
		}
	})

	t.Run("G13_zero_arg_cap_and_has_no_panic", func(t *testing.T) {
		for _, tc := range []struct {
			name, src string
		}{
			{"cap", "package pcap\n// @ requires cap() == 0\nfunc F() {}\n"},
			{"has", "package phas\n// @ requires has()\nfunc F() {}\n"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				dir := t.TempDir()
				p := filepath.Join(dir, tc.name+".gno")
				if err := os.WriteFile(p, []byte(tc.src), 0o644); err != nil {
					t.Fatal(err)
				}
				_, tr, err := translatePackage([]string{p}, false)
				if err != nil {
					t.Fatal(err)
				}
				if len(tr.refusals()) == 0 {
					t.Fatalf("expected refusal for 0-arg %s(), got none", tc.name)
				}
			})
		}
	})

	t.Run("G17a_multi_init_same_local_name_no_duplicate_local", func(t *testing.T) {
		dir := t.TempDir()
		p := filepath.Join(dir, "multi_init.gno")
		src := `// @ invariant g >= 0
package minit

var g int

func init() {
	x := 1
	g = x
}

func init() {
	x := 2
	g = g + x
}

func Get() int { return g }
`
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatal(err)
		}
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		if faults := selfCheck(vpr); len(faults) > 0 {
			t.Fatalf("selfCheck failed on multi-init with same local name: %v\n%s", faults, vpr)
		}
	})

	t.Run("R11_10_multival_struct_ptr_deref_writes_fields", func(t *testing.T) {
		dir := t.TempDir()
		p := filepath.Join(dir, "mv_star.gno")
		src := `package mvstar

type S struct { x int; y int }

// @ ensures result.x == 7 && result.y == 9 && result2 == true
func makeS() (S, bool) {
	return S{x: 7, y: 9}, true
}

// @ requires s != nil && owns(s.x) && owns(s.y)
// @ ensures  owns(s.x) && owns(s.y) && s.x == 7 && s.y == 9 && result == true
func Fill(s *S) bool {
	var ok bool
	*s, ok = makeS()
	return ok
}
`
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatal(err)
		}
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		if faults := selfCheck(vpr); len(faults) > 0 {
			t.Fatalf("selfCheck failed: %v\n%s", faults, vpr)
		}
		fillBody := extractVprMethod(t, vpr, "Fill")
		if !strings.Contains(fillBody, ".S_x :=") || !strings.Contains(fillBody, ".S_y :=") {
			t.Fatalf("Fill must write struct fields through *s, got:\n%s", fillBody)
		}
	})
}
