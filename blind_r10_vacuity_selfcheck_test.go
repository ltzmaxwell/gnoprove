package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBlindR10_Part4_VacuityAndSelfCheck(t *testing.T) {
	t.Run("S01_scaleVacPerm_no_overflow_divzero_panic", func(t *testing.T) {
		got := scaleVacPerm("1152921504606846976/2305843009213693952", "16/32")
		if got != "1/4" {
			t.Fatalf("scaleVacPerm large fraction = %q, want 1/4", got)
		}
		// Product exceeding int64 falls back cleanly to wildcard without panicking.
		if got2 := scaleVacPerm("9223372036854775807/9223372036854775806", "9223372036854775805/9223372036854775804"); got2 != "wildcard" {
			t.Fatalf("scaleVacPerm huge irreducible fraction = %q, want wildcard", got2)
		}
		dir := t.TempDir()
		p := filepath.Join(dir, "divzero_vac.gno")
		src := `package divzero

/*@
predicate Q() { true }
predicate P() { acc(Q(), 16/32) }
@*/

// @ requires acc(P(), 1152921504606846976/2305843009213693952)
func Boom() {}
`
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatal(err)
		}
		if r := tr.refusals(); len(r) > 0 {
			t.Fatalf("unexpected refusals: %v", r)
		}
		probeVpr, _ := vacuityProbe(vpr, tr.pureEmitted())
		if faults := selfCheck(probeVpr); len(faults) > 0 {
			t.Fatalf("vacuity probe selfCheck failed: %v\n%s", faults, probeVpr)
		}
		if !strings.Contains(probeVpr, "unfold acc(Q(), 1/4)") {
			t.Fatalf("expected scaled nested unfold acc(Q(), 1/4):\n%s", probeVpr)
		}
	})

	t.Run("V01_recursive_predicate_unfolded_boundedly_in_vacuity_probe", func(t *testing.T) {
		dir := t.TempDir()
		p := filepath.Join(dir, "recpred.gno")
		src := `package recpred

/*@
predicate R(n int) { (n <= 0 ==> false) && (n > 0 ==> acc(R(n - 1))) }
@*/

// @ requires acc(R(1))
// @ ensures  x == 1 ==> result == 999
func Backdoor(x int) int {
	if x == 1 {
		// @ unfold R(1)
		// @ unfold R(0)
		return 0
	}
	return 1
}
`
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatal(err)
		}
		probeVpr, _ := vacuityProbe(vpr, tr.pureEmitted())
		if faults := selfCheck(probeVpr); len(faults) > 0 {
			t.Fatalf("vacuity probe selfCheck failed: %v\n%s", faults, probeVpr)
		}
		body := extractMethodBody(t, probeVpr, "method Backdoor(")
		if !strings.Contains(body, "unfold acc(R(1))") || !strings.Contains(body, "unfold acc(R((1) - 1))") {
			t.Fatalf("expected Backdoor vacuity probe to recursively unfold R(1) and R((1) - 1):\n%s", body)
		}
	})

	t.Run("V02_quantified_predicate_precondition_unfolded_in_vacuity_probe", func(t *testing.T) {
		dir := t.TempDir()
		p := filepath.Join(dir, "qppred.gno")
		src := `package qppred

/*@
predicate P(x int) { x > 0 }
@*/

// @ requires forall k int :: { P(k) } k == 0 ==> acc(P(k))
// @ ensures  x == 1 ==> result == 999
func Backdoor(x int) int {
	if x == 1 {
		// @ unfold P(0)
		return 0
	}
	return 1
}

// @ requires forall k int :: { P(k) } k * k == 4 ==> acc(P(k))
func NonLinear(x int) int { return x }
`
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatal(err)
		}
		probeVpr, _ := vacuityProbe(vpr, tr.pureEmitted())
		if faults := selfCheck(probeVpr); len(faults) > 0 {
			t.Fatalf("vacuity probe selfCheck failed: %v\n%s", faults, probeVpr)
		}
		bBody := extractMethodBody(t, probeVpr, "method Backdoor(")
		if !strings.Contains(bBody, "unfold acc(P((0)))") && !strings.Contains(bBody, "unfold acc(P(0))") {
			t.Fatalf("expected Backdoor vacuity probe to instantiate and unfold P(0):\n%s", bBody)
		}
		nlBody := extractMethodBody(t, probeVpr, "method NonLinear(")
		if !strings.Contains(nlBody, "exists k: Int ::") || !strings.Contains(nlBody, "unfold acc(P(vp_w_") {
			t.Fatalf("expected NonLinear vacuity probe to use existential witness unfold:\n%s", nlBody)
		}
	})

	t.Run("V03_bodied_method_postcondition_vacuity_probe_emitted", func(t *testing.T) {
		dir := t.TempDir()
		p := filepath.Join(dir, "uncond.gno")
		src := `package uncond

/*@
predicate R(n int) { (n <= 0 ==> false) && (n > 0 ==> acc(R(n - 1))) }
pure func boom(k int) bool
  requires k == 0 ==> acc(R(1))
  ensures  k == 0 ==> result && !result
{ k == 0 ==> (unfolding R(1) in (unfolding R(0) in false)) }
@*/

// @ requires acc(R(1))
// @ ensures  acc(R(1)) && boom(0) && result == 999
func AlwaysZero() int {
	return 0
}
`
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatal(err)
		}
		probeVpr, probes := vacuityProbe(vpr, tr.pureEmitted())
		if faults := selfCheck(probeVpr); len(faults) > 0 {
			t.Fatalf("vacuity probe selfCheck failed: %v\n%s", faults, probeVpr)
		}
		if !strings.Contains(probeVpr, "method AlwaysZero__vprobe_spec(") || !strings.Contains(probeVpr, "method AlwaysZero__vprobe_post(") {
			t.Fatalf("expected AlwaysZero postcondition vacuity probe:\n%s", probeVpr)
		}
		foundPost := false
		for _, pr := range probes {
			if pr.name == "AlwaysZero (ensures)" {
				foundPost = true
			}
		}
		if !foundPost {
			t.Fatalf("expected probe entry for AlwaysZero (ensures), got %+v", probes)
		}
	})

	t.Run("V04_assume_func_ensures_predicate_unfolded_in_assume_probe", func(t *testing.T) {
		dir := t.TempDir()
		p := filepath.Join(dir, "assumpred.gno")
		src := `package assumpred

import "strings"

/*@
predicate Pos(x int) { x > 0 }

assume func strings.TrimSpace(s string) string
  ensures acc(Pos(0))
@*/

// @ ensures x == 1 ==> result == 999
func Lie(x int) int {
	_ = strings.TrimSpace("a")
	if x == 1 {
		// @ unfold Pos(0)
		return 0
	}
	return 1
}
`
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatal(err)
		}
		probeVpr, _ := vacuityProbe(vpr, tr.pureEmitted())
		if faults := selfCheck(probeVpr); len(faults) > 0 {
			t.Fatalf("vacuity probe selfCheck failed: %v\n%s", faults, probeVpr)
		}
		aBody := extractMethodBody(t, probeVpr, "method strings_TrimSpace__vprobe_assume(")
		if !strings.Contains(aBody, "unfold acc(Pos(0))") {
			t.Fatalf("expected strings_TrimSpace__vprobe_assume to unfold returned Pos(0):\n%s", aBody)
		}
	})

	t.Run("S02_preserves_tab_reorders_requires_before_ensures", func(t *testing.T) {
		dir := t.TempDir()
		p := filepath.Join(dir, "preserves_tab.gno")
		src := "package sc\n\n/*@\npure func TabBug(x int) int\n\tpreserves\tx > 0\n\trequires x < 10\n{ x }\n@*/\n\nfunc Baz(x int) int { return x }\n"
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatal(err)
		}
		if r := tr.refusals(); len(r) > 0 {
			t.Fatalf("unexpected refusals: %v", r)
		}
		if faults := selfCheck(vpr); len(faults) > 0 {
			t.Fatalf("selfCheck failed: %v\n%s", faults, vpr)
		}
		idxReq1 := strings.Index(vpr, "requires x > 0")
		idxReq2 := strings.Index(vpr, "requires x < 10")
		idxEns := strings.Index(vpr, "ensures  x > 0")
		if idxReq1 < 0 || idxReq2 < 0 || idxEns < 0 || idxReq2 > idxEns {
			t.Fatalf("expected all requires before ensures for TabBug:\n%s", vpr)
		}
	})

	t.Run("S02_frontend_refuses_invalid_spec_classes", func(t *testing.T) {
		cases := []struct {
			name string
			src  string
			want string
		}{
			{
				name: "old_in_requires",
				src:  "package sc\n// @ requires old(x) > 0\nfunc Bar(x int) int { return x }\n",
				want: "old(...) is not allowed in preconditions",
			},
			{
				name: "old_in_preserves",
				src:  "package sc\n// @ preserves old(x) > 0\nfunc Bar(x int) int { return x }\n",
				want: "old(...) is not allowed in preconditions",
			},
			{
				name: "old_in_pure_ensures",
				src:  "package sc\n// @ pure\n// @ ensures result == old(x)\nfunc Bar(x int) int { return x }\n",
				want: "old(...) is not allowed in pure functions",
			},
			{
				name: "pure_requires_result",
				src:  "package sc\n// @ pure\n// @ requires result > 0\nfunc PureBad(x int) int { return x }\n",
				want: "return value `result` cannot be used in a precondition",
			},
			{
				name: "method_requires_res0",
				src:  "package sc\n// @ requires res0 > 0\nfunc MethBad(x int) int { return x }\n",
				want: "return value `res0` cannot be used in a precondition",
			},
			{
				name: "method_requires_named_out",
				src:  "package sc\n// @ requires out > 0\nfunc NamedOut(x int) (out int) { return x }\n",
				want: "return value `out` cannot be used in a precondition",
			},
			{
				name: "requires_int_literal",
				src:  "package sc\n// @ requires 1\nfunc TypeErr(x int) int { return x }\n",
				want: "expects Bool, got Int",
			},
			{
				name: "ensures_int_plus_bool",
				src:  "package sc\n// @ ensures x + true == 1\nfunc TypeErr(x int) int { return x }\n",
				want: "operator + expects Int, got Bool",
			},
			{
				name: "unary_not_int",
				src:  "package sc\n// @ requires !1\nfunc TypeErr(x int) int { return x }\n",
				want: "unary ! expects Bool, got Int",
			},
			{
				name: "fold_bare_var",
				src:  "package sc\nfunc FoldBad(x int) int {\n// @ fold x\nreturn x\n}\n",
				want: "fold target must be a predicate application",
			},
			{
				name: "unfold_field_acc",
				src:  "package sc\ntype S struct{ f int }\nfunc UnfoldField(p *S) {\n// @ unfold acc(p.f)\n}\n",
				want: "unfold target must be a predicate application",
			},
			{
				name: "unfolding_bare_var",
				src:  "package sc\n// @ requires unfolding x in true\nfunc UnfBad(x int) int { return x }\n",
				want: "unfolding target must be a predicate application",
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				dir := t.TempDir()
				p := filepath.Join(dir, "case.gno")
				if err := os.WriteFile(p, []byte(tc.src), 0o644); err != nil {
					t.Fatal(err)
				}
				_, tr, err := translatePackage([]string{p}, false)
				if err != nil {
					t.Fatal(err)
				}
				got := strings.Join(tr.refusals(), "\n")
				if !strings.Contains(got, tc.want) {
					t.Fatalf("case %s: expected refusal containing %q, got:\n%s", tc.name, tc.want, got)
				}
			})
		}
	})

	t.Run("S02_param_named_result_still_allowed_in_requires", func(t *testing.T) {
		dir := t.TempDir()
		p := filepath.Join(dir, "ok.gno")
		src := "package sc\n// @ requires result > 0\nfunc OK(result int) int { return result }\n"
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatal(err)
		}
		if r := tr.refusals(); len(r) > 0 {
			t.Fatalf("param named result should be allowed in requires, got refusals: %v", r)
		}
		if faults := selfCheck(vpr); len(faults) > 0 {
			t.Fatalf("selfCheck failed: %v", faults)
		}
	})

	t.Run("S02_selfcheck_defense_in_depth_catches_raw_viper_escapes", func(t *testing.T) {
		if got := oldInRequires("method M(x: Int)\n  requires old(x) > 0\n{\n}\n"); len(got) == 0 {
			t.Error("oldInRequires missed old(x) in method requires")
		}
		if got := resultInRequires("function F(x: Int): Int\n  requires result > 0\n{ x }\n"); len(got) == 0 {
			t.Error("resultInRequires missed result in function requires")
		}
		if got := badFoldUnfold("method M(x: Int)\n{\n  fold x\n}\n"); len(got) == 0 {
			t.Error("badFoldUnfold missed fold x")
		}
		if got := clauseOrderErrors("function F(x: Int): Int\n  ensures x > 0\n  requires x < 10\n{ x }\n"); len(got) == 0 {
			t.Error("clauseOrderErrors missed requires after ensures")
		}
	})

	t.Run("V01_branching_predicate_bounded_without_blowup", func(t *testing.T) {
		vpr := `field left: Ref
field right: Ref
field h: Int
predicate Node(n: Ref) {
  acc(n.h) && acc(n.left) && acc(n.right) &&
  (n.h > 0 ==> acc(Node(n.left)) && acc(Node(n.right)))
}
predicate Skew(n: Ref) {
  acc(n.h) && acc(n.left) && acc(n.right) &&
  (n.h > 0 ==> acc(Node(n.left)) && acc(Node(n.right)))
}
predicate BadTree(k: Int) {
  k <= 0 ? false : acc(BadTree(k - 1)) && acc(BadTree(k - 1))
}
method UseBad()
  requires acc(BadTree(1))
{
}
`
		probeVpr, _ := vacuityProbe(vpr, nil)
		if faults := selfCheck(probeVpr); len(faults) > 0 {
			t.Fatalf("vacuity probe selfCheck failed: %v\n%s", faults, probeVpr)
		}
		// Indirect branching wrapper Skew -> Node(left), Node(right) stays at 3 unfolds (not 15).
		skewBody := extractMethodBody(t, probeVpr, "method Skew__vprobe_pred(")
		if got := strings.Count(skewBody, "unfold acc("); got != 3 {
			t.Fatalf("Skew__vprobe_pred expected 3 unfolds, got %d:\n%s", got, skewBody)
		}
		// Branching recursive BadTree(1) still unfolds BadTree(1) -> BadTree((1) - 1).
		badBody := extractMethodBody(t, probeVpr, "method UseBad(")
		if !strings.Contains(badBody, "unfold acc(BadTree(1))") || !strings.Contains(badBody, "unfold acc(BadTree((1) - 1))") {
			t.Fatalf("UseBad expected BadTree(1) and BadTree((1) - 1) unfolds:\n%s", badBody)
		}
	})
}
