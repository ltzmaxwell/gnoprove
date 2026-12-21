package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBlindR13_Part1_TranslatorAndSelfcheck(t *testing.T) {
	t.Run("C01_map_range_assign_non_ident_refused", func(t *testing.T) {
		dir := t.TempDir()
		src := `package p
type Node struct { M map[*Node]int }
type Cursor struct { N *Node; V int }

func F() int {
	a := &Node{}
	b := &Node{}
	a.M = map[*Node]int{b: 10}
	b.M = map[*Node]int{b: 999}
	c := &Cursor{N: a}
	for c.N, c.V = range c.N.M {
		return c.V
	}
	return -1
}
`
		f := filepath.Join(dir, "map_range.gno")
		if err := os.WriteFile(f, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		_, tr, err := translatePackage([]string{f}, false)
		if err != nil {
			t.Fatal(err)
		}
		refs := strings.Join(tr.refusals(), "\n")
		if !strings.Contains(refs, "ranging over a map with = is unsupported") {
			t.Fatalf("expected map range = refusal for selector LHS, got refusals=%q", refs)
		}
	})

	t.Run("C01_map_range_subject_snapshotted", func(t *testing.T) {
		dir := t.TempDir()
		src := `package p
type Node struct { M map[string]int }
type Cursor struct { N *Node }

func F(c *Cursor) int {
	sum := 0
	for _, v := range c.N.M {
		sum += v
	}
	return sum
}
`
		f := filepath.Join(dir, "map_snap.gno")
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
		if !strings.Contains(vpr, ":= c.Cursor_N.Node_M") {
			t.Fatalf("expected rangeMap to snapshot non-ident map expression c.N.M into a temp:\n%s", vpr)
		}
		if faults := selfCheck(vpr); len(faults) > 0 {
			t.Fatalf("unexpected selfCheck faults: %v", faults)
		}
	})

	t.Run("C02_and_H01_typeswitch_defer_preserves_rename_and_avoids_i_range_collision", func(t *testing.T) {
		dir := t.TempDir()
		src := `package p
// @ ensures res == 1
func F() (res int) {
	arr := [3]int{10, 20, 30}
	for range arr {
	}
	var x any = 1
	switch i_range := x.(type) {
	case int:
		defer func() {
			res = i_range
		}()
	}
	return
}
`
		f := filepath.Join(dir, "ts_defer.gno")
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
		if strings.Contains(vpr, "res_c.ptr_Int := i_range") {
			t.Fatalf("deferred closure read raw i_range instead of snapshotted type-switch temp:\n%s", vpr)
		}
		if !strings.Contains(vpr, "var i_range2: Int") {
			t.Fatalf("expected keyless range loop to avoid colliding with user type-switch binding i_range:\n%s", vpr)
		}
	})

	t.Run("HIGH1_predicate_or_permission_in_pure_ops_refused", func(t *testing.T) {
		cases := []struct {
			name string
			req  string
		}{
			{"or_pred", "// @ requires (x > 0 && x < 0) || P(1)"},
			{"not_pred", "// @ requires !P(1)"},
			{"eq_pred", "// @ requires P(1) == true"},
			{"imp_lhs_pred", "// @ requires P(1) ==> x == 0"},
			{"ite_cond_pred", "// @ requires ite(P(1), x == 0, x == 1)"},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				dir := t.TempDir()
				src := "package p\n/*@\npredicate P(k int) { k == 0 }\n@*/\n" + tc.req + "\nfunc F(x int) int { return 0 }\n"
				f := filepath.Join(dir, tc.name+".gno")
				if err := os.WriteFile(f, []byte(src), 0o644); err != nil {
					t.Fatal(err)
				}
				_, tr, err := translatePackage([]string{f}, false)
				if err != nil {
					t.Fatal(err)
				}
				refs := strings.Join(tr.refusals(), "\n")
				if !strings.Contains(refs, "permission or predicate assertion is not allowed") {
					t.Fatalf("expected refusal for %s, got refusals=%q", tc.name, refs)
				}
			})
		}
		// Raw Viper defense-in-depth in selfCheck.
		rawVpr := "predicate P(k: Int) { k == 0 }\nmethod F(x: Int)\n  requires x == 0 || P(1)\n{\n}\n"
		if faults := selfCheck(rawVpr); len(faults) == 0 || !strings.Contains(strings.Join(faults, "\n"), "inside ||") {
			t.Fatalf("expected selfCheck to catch predicate in ||, got %v", faults)
		}
	})

	t.Run("HIGH2_result_in_predicate_refused_and_selfchecked", func(t *testing.T) {
		dir := t.TempDir()
		src := `package p
/*@
predicate Bad(x int) {
	result == x
}
@*/
func F() int { return 1 }
`
		f := filepath.Join(dir, "pred_res.gno")
		if err := os.WriteFile(f, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		_, tr, err := translatePackage([]string{f}, false)
		if err != nil {
			t.Fatal(err)
		}
		refs := strings.Join(tr.refusals(), "\n")
		if !strings.Contains(refs, "has no return value") {
			t.Fatalf("expected refusal for result in predicate, got %q", refs)
		}
		// Selfcheck defense-in-depth on raw predicate referencing result_g or result.
		rawVpr := "predicate Bad(x: Int) {\n  result_g == x\n}\n"
		if faults := selfCheck(rawVpr); len(faults) == 0 || !strings.Contains(strings.Join(faults, "\n"), "Bad uses result_g") {
			t.Fatalf("expected selfCheck undeclaredLocals on predicate result_g, got %v", faults)
		}
		rawVpr2 := "predicate Bad(x: Int) {\n  result == x\n}\n"
		if faults := selfCheck(rawVpr2); len(faults) == 0 || !strings.Contains(strings.Join(faults, "\n"), "Bad uses result") {
			t.Fatalf("expected selfCheck undeclaredLocals on predicate result, got %v", faults)
		}
	})

	t.Run("HIGH3_bad_trigger_ternary_in_second_group", func(t *testing.T) {
		rawVpr := `function f(x: Int): Int { x }
method F()
  ensures forall i: Int :: { f(i) } { i > 0 ? f(i) : f(0) } f(i) == i
{
}
`
		faults := selfCheck(rawVpr)
		if len(faults) == 0 || !strings.Contains(strings.Join(faults, "\n"), "quantifier trigger contains a conditional") {
			t.Fatalf("expected selfCheck to catch ternary in second trigger group, got %v", faults)
		}
	})

	t.Run("HIGH4_and_H01_undeclared_bare_rhs_and_assert_caught_by_selfcheck", func(t *testing.T) {
		rawAssert := "method F()\n{\n  assert bogus_undeclared_xyz == 0\n}\n"
		if faults := selfCheck(rawAssert); len(faults) == 0 || !strings.Contains(strings.Join(faults, "\n"), "F uses bogus_undeclared_xyz") {
			t.Fatalf("expected selfCheck to catch undeclared ident in assert, got %v", faults)
		}
		rawRHS := "field ptr_Int: Int\nmethod F(res_c: Ref)\n  requires acc(res_c.ptr_Int)\n{\n  res_c.ptr_Int := bogus_v\n}\n"
		if faults := selfCheck(rawRHS); len(faults) == 0 || !strings.Contains(strings.Join(faults, "\n"), "F uses bogus_v") {
			t.Fatalf("expected selfCheck to catch undeclared RHS ident, got %v", faults)
		}
	})
}
