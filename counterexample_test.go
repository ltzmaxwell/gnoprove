package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const cxSrc = `package p

var count int

type Owner struct{ field int }

func (o *Owner) Bump(x int, xs []int) int {
	x = x + 1
	for range xs {
	}
	return x + o.field + count
}

func named(a int64) (out int64) { return a }
`

// A hand-made resolved model: every rename the translator makes is
// undone, and what has no Gno name (a temporary, a reference) is left out.
const cxModelText = `		counterexample:
      Resolved Counterexample: 
   Store: 
Variable Name: tmp3, Value: 7, Type: Int
Variable Name: i_range, Value: 2, Type: Int
Variable Name: x_l, Value: 10, Type: Int
Variable Name: res0, Value: -9223372036854775808, Type: Int
Variable Name: xs, Value: $Ref!val!2, Type: Ref
Variable Name: x, Value: 9, Type: Int
Variable Name: o, Value: $Ref!val!1, Type: Ref
   current Heap: 
Field Entry: $Ref!val!1.Owner_field --> (Value: 5, Type: Int, Perm: 1/1)
Field Entry: $Ref!val!1.Other_field --> (Value: 6, Type: Int, Perm: 1/1)
Field Entry: $Ref!val!2.slice_len --> (Value: 3, Type: Int, Perm: 1/1)
Field Entry: $Ref!val!9.glob_count --> (Value: $Ref!val!8, Type: Ref, Perm: 1/1)
Field Entry: $Ref!val!8.ptr_Int --> (Value: 4, Type: Int, Perm: 1/1)
   old Heap: 
Field Entry: $Ref!val!1.Owner_field --> (Value: 1, Type: Int, Perm: 1/1)
Field Entry: $Ref!val!9.glob_count --> (Value: $Ref!val!8, Type: Ref, Perm: 1/1)
Field Entry: $Ref!val!8.ptr_Int --> (Value: 3, Type: Int, Perm: 1/1)
   Domains: 
domain Owner_v{
}
`

func TestCounterexampleNames(t *testing.T) {
	path := filepath.Join(t.TempDir(), "p.gno")
	if err := os.WriteFile(path, []byte(cxSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	sc := cxScopeOf([]string{path})
	vpr := "method Owner_Bump(o: Ref, x: Int, xs: Ref) returns (res0: Int)\n  ensures res0 > x\n{\n}\n" +
		"method named(a: Int) returns (out: Int)\n  ensures out > a\n{\n}\n"
	errLine := "  [0] Postcondition of Owner_Bump might not hold. Assertion res0 > x might not hold. (p.vpr@2.11--2.19)"
	text := errLine + "\n" + cxModelText
	lines := strings.Split(text, "\n")
	got := sc.whereFor(errLine, lines[1:], methodRanges(vpr))
	want := "  where: o.field = 5, old(o.field) = 1, x = 10, old(x) = 9, len(xs) = 3, i_range = 2, result = -9223372036854775808, count = 4, old(count) = 3"
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}

	// A named result keeps its name; a shadow copy answers to its source name.
	m := "   Store: \nVariable Name: out, Value: 1, Type: Int\nVariable Name: a_s, Value: (- 2), Type: Int\n"
	named := "  [1] Postcondition of named might not hold. Assertion out > a might not hold. (p.vpr@6.11--6.19)"
	if got, want := sc.whereFor(named, strings.Split(m, "\n"), methodRanges(vpr)), "  where: a = -2, out (result) = 1"; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}

	// The certificate carries the same line, keyed by the message.
	cs := counterexamples(text, vpr, sc)
	if len(cs) != 1 || cs[0].Assertion != "p.gno:7: Postcondition of Owner_Bump might not hold. Assertion res0 > x might not hold." ||
		cs[0].Where != strings.TrimPrefix(want, "  where: ") {
		t.Errorf("counterexamples = %+v", cs)
	}
	// The key never depends on -o: a .gno position, no .vpr@ text.
	for _, c := range cs {
		if !strings.Contains(c.Assertion, ".gno:") || strings.Contains(c.Assertion, "@") {
			t.Errorf("assertion key %q names the generated file", c.Assertion)
		}
	}
}
