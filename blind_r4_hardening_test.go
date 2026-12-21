package main

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func translateR4(t *testing.T, src string) (string, *translator, error) {
	t.Helper()
	dir := t.TempDir()
	p := filepath.Join(dir, "poc.gno")
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	return translatePackage([]string{p}, false)
}

func TestBlindR4_Hardening(t *testing.T) {
	t.Run("D1_lsp_oversized_content_length_returns_error", func(t *testing.T) {
		r := bufio.NewReader(strings.NewReader("Content-Length: 9000000000000000000\r\n\r\n"))
		_, err := readLSPMessage(r)
		if err == nil {
			t.Fatalf("expected error on oversized Content-Length")
		}
	})

	t.Run("D1_go2gno_unsupported_syntax_returns_error_not_panic", func(t *testing.T) {
		cases := []struct {
			name string
			src  string
		}{
			{"chan", "package p\nfunc F() { c := make(chan int); _ = c }\n"},
			{"go_stmt", "package p\nfunc g() {}\nfunc F() { go g() }\n"},
			{"tilde", "package p\ntype I interface { int | ~string }\n"},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				_, _, err := translateR4(t, tc.src)
				if err == nil {
					t.Errorf("expected clean error for %s, got nil", tc.name)
				}
			})
		}
	})

	t.Run("D2_unicode_ident_mangled_to_ascii", func(t *testing.T) {
		src := "package p\nfunc café(α int) int { return α + 1 }\n"
		vpr, tr, err := translateR4(t, src)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		if strings.Contains(vpr, "café") || strings.Contains(vpr, "α") {
			t.Errorf("non-ASCII identifiers leaked into Viper:\n%s", vpr)
		}
	})

	t.Run("D2_viper_keywords_epsilon_and_lhs_mangled", func(t *testing.T) {
		src := "package p\nfunc epsilon(lhs int) int { return lhs }\n"
		vpr, tr, err := translateR4(t, src)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		if !strings.Contains(vpr, "method epsilon_g(lhs_g: Int)") {
			t.Errorf("expected epsilon and lhs mangled with _g:\n%s", vpr)
		}
	})

	t.Run("D2_prelude_domain_fn_local_mangled_and_selfcheck_sees_indented", func(t *testing.T) {
		src := "package p\nfunc F(s []int) int {\n\taloc := 1\n\treturn s[0] + aloc\n}\n"
		vpr, tr, err := translateR4(t, src)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		if strings.Contains(vpr, "var aloc: Int") {
			t.Errorf("local named aloc collided with domain function aloc:\n%s", vpr)
		}
		// Selfcheck must also detect an indented domain function colliding with a local.
		dups := duplicateIdentifiers("domain Arr {\n  function aloc(a: Ref, i: Int): Ref\n}\nmethod F()\n{\n  var aloc: Int\n}\n")
		if len(dups) == 0 {
			t.Errorf("selfcheck duplicateIdentifiers missed indented domain function collision")
		}
	})

	t.Run("D2_unnamed_recv_does_not_collide_with_param_recv", func(t *testing.T) {
		src := "package p\ntype S struct{ n int }\nfunc (*S) Get(recv int) int { return recv }\n"
		vpr, tr, err := translateR4(t, src)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		if strings.Contains(vpr, "method S_Get(recv: Ref, recv: Int)") {
			t.Errorf("unnamed receiver collided with parameter named recv:\n%s", vpr)
		}
		dups := duplicateIdentifiers("method S_Get(recv: Ref, recv: Int)\n{\n}\n")
		if len(dups) == 0 {
			t.Errorf("selfcheck duplicateIdentifiers missed duplicate parameter name")
		}
	})

	t.Run("D2_goto_labels_do_not_collide_with_ret_end_params_or_methods", func(t *testing.T) {
		src := `package p
func F(x int) int {
	if x == 0 {
		goto ret_end
	}
	if x == 1 {
		goto x
	}
	if x == 2 {
		goto F
	}
	return 9
ret_end:
	return 1
x:
	return 2
F:
	return 3
}
`
		vpr, tr, err := translateR4(t, src)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		body := extractMethodBody(t, vpr, "method F(")
		if strings.Count(body, "label ret_end") > 1 {
			t.Errorf("duplicate label ret_end in F:\n%s", body)
		}
		if strings.Contains(body, "label x\n") || strings.Contains(body, "label F\n") {
			t.Errorf("user goto label collided with param x or method F:\n%s", body)
		}
		// Selfcheck must also catch label duplicate / param collision.
		if dups := duplicateIdentifiers("method M(x: Int)\n{\n  label x\n}\n"); len(dups) == 0 {
			t.Errorf("selfcheck missed label colliding with param")
		}
		if dups := duplicateIdentifiers("method M()\n{\n  label ret_end\n  label ret_end\n}\n"); len(dups) == 0 {
			t.Errorf("selfcheck missed duplicate label in same method")
		}
	})

	t.Run("D2_pkg_var_collision_with_func_glob_x_refused", func(t *testing.T) {
		src := "package p\nvar x int\nfunc glob_x() int { return x }\n"
		_, tr, err := translateR4(t, src)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		joined := strings.Join(tr.refusals(), "\n")
		if !strings.Contains(joined, "collision") && !strings.Contains(joined, "glob_x") {
			t.Errorf("expected refusal for var x colliding with func glob_x, got refusals=%q", joined)
		}
	})

	t.Run("D2_generics_refused", func(t *testing.T) {
		src := "package p\nfunc Add[T int | int64](a, b T) T { return a + b }\n"
		_, tr, err := translateR4(t, src)
		if err == nil {
			joined := strings.Join(tr.refusals(), "\n")
			if !strings.Contains(strings.ToLower(joined), "generic") {
				t.Errorf("expected generic refusal or error, got refusals=%q", joined)
			}
		}
	})

	t.Run("D2_multiple_blank_struct_fields_unique", func(t *testing.T) {
		src := "package p\ntype TwoBlank struct { _ int; _ int }\nfunc F() TwoBlank { return TwoBlank{1, 2} }\n"
		vpr, tr, err := translateR4(t, src)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		if dups := duplicateIdentifiers(vpr); len(dups) > 0 {
			t.Errorf("TwoBlank emitted duplicate identifiers: %v\n%s", dups, vpr)
		}
	})

	t.Run("D2_selfcheck_does_not_skip_arbitrary_box_calls", func(t *testing.T) {
		if got := undeclaredCalls("method M()\n{\n  var x: Int\n  x := boxcar(1)\n}\n"); len(got) == 0 {
			t.Errorf("selfcheck undeclaredCalls skipped undeclared call boxcar(1)")
		}
	})

	t.Run("poc08_closure_mutated_capture_boxed_and_framed", func(t *testing.T) {
		src := `package p
type S struct{ n int }
var g S
/*@
contract ReturnsOne() int
  ensures result == 1
@*/
type box struct {
	// @ slot ReturnsOne
	fn func() int
}
func CaptureMutatedAfter() int {
	p := &g
	b := &box{}
	b.fn = func() int {
		if p == &g { return 1 }
		return 2
	}
	p = &S{n: 99}
	_ = p
	return b.fn()
}
`
		vpr, tr, err := translateR4(t, src)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		body := extractMethodBody(t, vpr, "method CaptureMutatedAfter(")
		if !strings.Contains(body, "p_c") {
			t.Errorf("captured variable p mutated after closure creation was not boxed into p_c:\n%s", body)
		}
		lit := extractMethodBody(t, vpr, "method lit1(")
		if strings.Contains(lit, "requires fval.lit1_env_p == ") {
			t.Errorf("lit1 emitted unframed/stale refAlias equality on mutated capture p:\n%s", lit)
		}
	})

	t.Run("poc14_method_expr_ptr_to_val_recv_derefs_and_checks_nil", func(t *testing.T) {
		src := `package p
type T struct{ n int }
// @ nopanic
func (t T) Val() int { return 1 }
// @ nopanic
func CallNil() int {
	var p *T
	return (*T).Val(p)
}
`
		vpr, tr, err := translateR4(t, src)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		body := extractMethodBody(t, vpr, "method CallNil(")
		if !strings.Contains(body, "assert p != null") {
			t.Errorf("(*T).Val(p) under nopanic did not assert p != null:\n%s", body)
		}
		if !strings.Contains(body, "T_v_mk(") {
			t.Errorf("(*T).Val(p) did not dereference p to T_v:\n%s", body)
		}
	})

	t.Run("poc27_range_over_heap_array_field_uses_view", func(t *testing.T) {
		src := `package p
type Holder struct{ a [2]int }
func sliceField(h *Holder) []int { return h.a[:] }
func RangeField() int {
	h := &Holder{a: [2]int{10, 20}}
	out := 0
	for i, v := range h.a {
		if i == 1 { out = v }
	}
	return out
}
`
		vpr, tr, err := translateR4(t, src)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		body := extractMethodBody(t, vpr, "method RangeField(")
		if !strings.Contains(body, "viewInt(h.Holder_a)") {
			t.Errorf("range over heapArray field h.a did not snapshot via viewInt(h.Holder_a):\n%s", body)
		}
	})

	t.Run("LOW_report_nonexistent_path_returns_nonzero", func(t *testing.T) {
		rc := report("/nonexistent/does/not/exist/gnoprove-r4", false, "", "", false, false)
		if rc == 0 {
			t.Errorf("report on nonexistent path returned 0, want non-zero")
		}
	})

	t.Run("multi_return_boxed_staging_tmp_records_go_type", func(t *testing.T) {
		src := `package p
import "errors"
type Box struct{ n int }
func (b *Box) Error() string { return "" }
func mk() (*Box, error) { return &Box{n: 1}, errors.New("x") }
func Wrap() (error, error) {
	return mk()
}
`
		_, tr, err := translateR4(t, src)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		for _, r := range tr.refusals() {
			if strings.Contains(r, "its Go type is unknown") {
				t.Errorf("staging temp in boxed multi-return lost Go type: %v", tr.refusals())
			}
		}
	})

	t.Run("shadow_local_and_type_conflict_both_preserve_go_type", func(t *testing.T) {
		src := `package p
import "errors"
type S struct{ x int }
func (s *S) Touch() error { return errors.New("t") }
func Use(a []int) error {
	for i := range a {
		a[i] = 0
	}
	i := &S{x: 1}
	return i.Touch()
}
`
		_, tr, err := translateR4(t, src)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		for _, r := range tr.refusals() {
			if strings.Contains(r, "its Go type is unknown") {
				t.Errorf("renamed sibling local lost Go type in recordLocalTypes: %v", tr.refusals())
			}
		}
	})
}
