package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestBlindR8_SelfcheckAndPanics pins fixes for Round-2 Challenger #4 HIGH-02
// (all 8 selfcheck.go escapes) and HIGH-03 (all 4 Go runtime panics + 1 hang).
func TestBlindR8_SelfcheckAndPanics(t *testing.T) {
	t.Run("HIGH02_1_blank_param_avoids_local_a0", func(t *testing.T) {
		src := `package p
// @ ensures res0 == 1
func F(_ int) int {
	a0 := 1
	return a0
}
`
		vpr, tr := translateR2(t, src)
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		if faults := selfCheck(vpr); len(faults) > 0 {
			t.Fatalf("selfCheck failed: %v", faults)
		}
		if !strings.Contains(vpr, "method F(a0_p") {
			t.Errorf("expected blank param renamed away from local a0, got:\n%s", vpr[strings.Index(vpr, "method F("):])
		}
	})

	t.Run("HIGH02_2_unnamed_receiver_avoids_local_recv", func(t *testing.T) {
		src := `package p
type T struct { x int }
// @ ensures res0 == 1
func (T) M() int {
	recv := 1
	return recv
}
`
		vpr, tr := translateR2(t, src)
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		if faults := selfCheck(vpr); len(faults) > 0 {
			t.Fatalf("selfCheck failed: %v", faults)
		}
		if !strings.Contains(vpr, "method T_M(recv_") {
			t.Errorf("expected unnamed receiver renamed away from local recv, got:\n%s", vpr[strings.Index(vpr, "method T_M("):])
		}
	})

	t.Run("HIGH02_3_unicode_param_and_mangled_ascii_local", func(t *testing.T) {
		src := `package p
// @ ensures res0 >= 2 || res0 < 2
func F(α int) int {
	u_3b1_ := 2
	return α + u_3b1_
}
`
		vpr, tr := translateR2(t, src)
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		if faults := selfCheck(vpr); len(faults) > 0 {
			t.Fatalf("selfCheck failed: %v", faults)
		}
	})

	t.Run("HIGH02_4_adt_ctor_name_collision_refused", func(t *testing.T) {
		src := `package p
type T struct { x int }
func T_v_mk(x int) int { return x }
func F(t T) int { return t.x + T_v_mk(1) }
`
		_, tr := translateR2(t, src)
		joined := strings.Join(tr.refusals(), "\n")
		if !strings.Contains(joined, "name collision") {
			t.Errorf("expected name collision refusal for func T_v_mk colliding with ADT ctor, got: %v", tr.refusals())
		}
	})

	t.Run("HIGH02_5_6_viper_keywords_escaped", func(t *testing.T) {
		src := `package p
// @ ensures res0 == asserting + assuming + derives + without + inhaling + exhaling + folding + packaging + interpretation + interpretations
func F(asserting, assuming, derives, without, inhaling, exhaling, folding, packaging, interpretation, interpretations int) int {
	return asserting + assuming + derives + without + inhaling + exhaling + folding + packaging + interpretation + interpretations
}
`
		vpr, tr := translateR2(t, src)
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		if faults := selfCheck(vpr); len(faults) > 0 {
			t.Fatalf("selfCheck failed: %v", faults)
		}
		for _, kw := range []string{"asserting_g", "assuming_g", "derives_g", "without_g", "inhaling_g", "exhaling_g", "folding_g", "packaging_g", "interpretation_g", "interpretations_g"} {
			if !strings.Contains(vpr, kw) {
				t.Errorf("expected Viper keyword escaped to %s", kw)
			}
		}
	})

	t.Run("HIGH02_7_prelude_axiom_names_escaped", func(t *testing.T) {
		src := `package p
func alocInj() int { return 1 }
func runesFit() int { return 2 }
// @ ensures res0 == 3
func F() int { return alocInj() + runesFit() }
`
		vpr, tr := translateR2(t, src)
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		if faults := selfCheck(vpr); len(faults) > 0 {
			t.Fatalf("selfCheck failed: %v", faults)
		}
		if !strings.Contains(vpr, "method alocInj_g(") || !strings.Contains(vpr, "method runesFit_g(") {
			t.Errorf("expected prelude axiom names escaped as alocInj_g / runesFit_g")
		}
	})

	t.Run("HIGH02_8_spec_binary_sort_mismatch_refused", func(t *testing.T) {
		src := `package p
// @ ensures res0 == "hello"
func F() int { return 1 }
`
		_, tr := translateR2(t, src)
		joined := strings.Join(tr.refusals(), "\n")
		if !strings.Contains(joined, "type mismatch in specification") {
			t.Errorf("expected spec type mismatch refusal for `res0 == \"hello\"` on int, got: %v", tr.refusals())
		}
	})

	t.Run("HIGH02_selfcheck_catches_param_local_axiom_and_adt_ctor_dups", func(t *testing.T) {
		cases := []struct {
			name string
			vpr  string
			want string
		}{
			{
				name: "param_vs_local",
				vpr:  "method F(a0: Int) returns (res0: Int)\n{\n  var a0: Int\n  res0 := a0\n}\n",
				want: "a local and a parameter",
			},
			{
				name: "dup_param",
				vpr:  "method F(a: Int, a: Int)\n{\n}\n",
				want: "duplicate parameter/result",
			},
			{
				name: "dup_local",
				vpr:  "method F()\n{\n  var x: Int\n  var x: Int\n}\n",
				want: "duplicate local",
			},
			{
				name: "axiom_vs_method",
				vpr:  "domain D {\n  axiom myAx { true }\n}\nmethod myAx()\n{\n}\n",
				want: "declared 2 times",
			},
			{
				name: "adt_ctor_vs_method",
				vpr:  "adt T_v {\n  T_v_mk(T_v_x: Int)\n}\nmethod T_v_mk(x: Int)\n{\n}\n",
				want: "declared 2 times",
			},
		}
		for _, tc := range cases {
			dups := duplicateIdentifiers(tc.vpr)
			joined := strings.Join(dups, "; ")
			if !strings.Contains(joined, tc.want) {
				t.Errorf("%s: expected duplicateIdentifiers to report %q, got: %v", tc.name, tc.want, dups)
			}
		}
	})

	t.Run("HIGH03_1_oracle_bodiless_old_no_panic", func(t *testing.T) {
		dir := t.TempDir()
		in := filepath.Join(dir, "p.gno")
		out := filepath.Join(dir, "p_oracle_test.gno")
		src := `package p
// @ ensures res0 == old(x)
func Extern(x int) int
`
		if err := os.WriteFile(in, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		rc := runOracleGen(in, out, ogenOpts{})
		if rc != 0 {
			t.Fatalf("runOracleGen on bodiless old(x) returned %d, want 0 without panic", rc)
		}
	})

	t.Run("HIGH03_2_huge_array_lit_refused_without_panic", func(t *testing.T) {
		src := `package p
func F() [1<<62]int { return [1<<62]int{} }
`
		_, tr := translateR2(t, src)
		joined := strings.Join(tr.refusals(), "\n")
		if !strings.Contains(joined, "unsupported") {
			t.Errorf("expected refusal for huge array literal, got: %v", tr.refusals())
		}
	})

	t.Run("HIGH03_3_huge_slice_lit_refused_without_panic", func(t *testing.T) {
		src := `package p
func F() []int { return []int{4611686018427387904: 1} }
`
		_, tr := translateR2(t, src)
		joined := strings.Join(tr.refusals(), "\n")
		if !strings.Contains(joined, "unsupported") {
			t.Errorf("expected refusal for huge keyed slice literal, got: %v", tr.refusals())
		}
	})

	t.Run("HIGH03_4_huge_struct_array_zero_refused_without_panic", func(t *testing.T) {
		src := `package p
type S struct { a [1<<62]int }
func F() S { var s S; return s }
`
		_, tr := translateR2(t, src)
		joined := strings.Join(tr.refusals(), "\n")
		if !strings.Contains(joined, "unsupported") {
			t.Errorf("expected refusal for huge struct array zero, got: %v", tr.refusals())
		}
	})

	t.Run("HIGH03_5_oracle_huge_len_hint_bounded", func(t *testing.T) {
		dir := t.TempDir()
		in := filepath.Join(dir, "p.gno")
		out := filepath.Join(dir, "p_oracle_test.gno")
		src := `package p
// @ requires len(s) == 4611686018427387904
// @ ensures res0 >= 0
func F(s []int) int { return len(s) }
`
		if err := os.WriteFile(in, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		rc := runOracleGen(in, out, ogenOpts{Fuzz: 2})
		if rc != 0 {
			t.Fatalf("runOracleGen on huge len hint returned %d, want 0", rc)
		}
		info, err := os.Stat(out)
		if err != nil {
			t.Fatal(err)
		}
		if info.Size() > 100*1024 {
			t.Errorf("oracle output unexpectedly huge (%d bytes)", info.Size())
		}
	})

	t.Run("MED01_importedVar_in_spec", func(t *testing.T) {
		src := `package p
import "io"
// @ requires io.EOF != nil
// @ ensures  res0 == nil ==> x > 0
func Check(x int) error {
	if x <= 0 {
		return io.EOF
	}
	return nil
}
`
		vpr, tr := translateR2(t, src)
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		if faults := selfCheck(vpr); len(faults) > 0 {
			t.Fatalf("selfCheck failed: %v", faults)
		}
		if !strings.Contains(vpr, "requires io_EOF() != null") {
			t.Errorf("expected spec to emit io_EOF() != null, got:\n%s", vpr[strings.Index(vpr, "method Check("):])
		}
	})
}
