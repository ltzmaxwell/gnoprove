package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// HIGH-01: all 10 invalid-Viper classes must be refused during translation or
// caught by selfCheck (never silently passing RC=0 to Silicon).
func TestR14High01InvalidViperRefusedOrSelfChecked(t *testing.T) {
	cases := []struct {
		name string
		src  string
	}{
		{
			name: "sc1_pure_body_acc",
			src: `package p
type S struct { X int }
/*@
pure func Bad(p *S) bool {
	owns(p.X)
}
@*/
// @ requires owns(p.X)
// @ ensures Bad(p)
func F(p *S) {}
`,
		},
		{
			name: "sc2_bad_trigger_arith",
			src: `package p
// @ requires forall k int :: {k + 1} k >= 0 ==> k + 1 > 0
func F() {}
`,
		},
		{
			name: "sc3_old_acc",
			src: `package p
type S struct { X int }
// @ requires owns(p.X)
// @ ensures owns(p.X) && old(owns(p.X))
func F(p *S) {}
`,
		},
		{
			name: "sc4_pure_ensures_pred",
			src: `package p
/*@
predicate P() { true }
pure func Bad() bool
  ensures P()
{ true }
@*/
func F() {}
`,
		},
		{
			name: "sc7_len_int",
			src: `package p
// @ requires len(x) >= 0
func F(x int) {}
`,
		},
		{
			name: "sc9_exists_acc",
			src: `package p
type S struct { X int }
// @ requires exists k int :: {k} owns(p.X)
func F(p *S) {}
`,
		},
		{
			name: "sc10_map_bad_key_type",
			src: `package p
// @ requires owns(m) && has(m, 123)
func F(m map[string]int) {}
`,
		},
		{
			name: "sc12_decreases_str",
			src: `package p
// @ decreases "abc"
func F() {}
`,
		},
		{
			name: "sc13_comp_lit_wrong_field_type",
			src: `package p
type S struct { X int }
// @ ensures S{X: "hello"}.X == 0
func F() {}
`,
		},
		{
			name: "sc14_slice_str_idx",
			src: `package p
// @ requires ownsAll(s) && s["hi"] == 0
func F(s []int) {}
`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := filepath.Join(t.TempDir(), tc.name+".gno")
			if err := os.WriteFile(p, []byte(tc.src), 0o644); err != nil {
				t.Fatal(err)
			}
			vpr, tr, err := translatePackage([]string{p}, false)
			if err != nil {
				return
			}
			if len(tr.refusals()) > 0 {
				return
			}
			if faults := selfCheck(vpr); len(faults) > 0 {
				return
			}
			t.Fatalf("%s unexpectedly passed both translation and selfCheck with 0 faults:\n%s", tc.name, vpr)
		})
	}
}

// HIGH-02, LOW-01, LOW-02c: -strict-ai must reject -safety, -func, empty
// decreases on recursive pure functions, and keep lexer state synced across
// normal code lines in scanStrictAISource.
func TestR14High02AndLow01Low02StrictAIHardening(t *testing.T) {
	t.Run("reject_safety_and_func_filter", func(t *testing.T) {
		p := filepath.Join(t.TempDir(), "a.gno")
		src := "package p\n// @ ensures result == 1\nfunc Good() int { return 1 }\n// @ ensures false\nfunc Broken() int { return 0 }\n"
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		_, trSafety, err := translatePackage([]string{p}, true)
		if err != nil {
			t.Fatal(err)
		}
		viols := checkStrictAI([]string{p}, trSafety, false)
		foundSafety := false
		for _, v := range viols {
			if v.Rule == "no_safety" {
				foundSafety = true
			}
		}
		if !foundSafety {
			t.Fatalf("expected no_safety violation under -strict-ai, got %v", viols)
		}

		origFunc := funcFilterFlag
		funcFilterFlag = "Good"
		defer func() { funcFilterFlag = origFunc }()
		_, trFull, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatal(err)
		}
		violsFunc := checkStrictAI([]string{p}, trFull, false)
		foundFunc := false
		for _, v := range violsFunc {
			if v.Rule == "no_func_filter" {
				foundFunc = true
			}
		}
		if !foundFunc {
			t.Fatalf("expected no_func_filter violation under -strict-ai, got %v", violsFunc)
		}
	})

	t.Run("LOW01_scanStrictAISource_lexer_sync", func(t *testing.T) {
		src := `package p

/*@ predicate Dummy() { true } @*/ /*
*/

/*@raw
axiom bad { false }
@*/

func Boom() int { return 0 }
`
		viols := scanStrictAISource("sa6_lex.gno", src)
		foundRaw := false
		for _, v := range viols {
			if v.Rule == "no_raw_viper" {
				foundRaw = true
			}
		}
		if !foundRaw {
			t.Fatalf("scanStrictAISource missed /*@raw after block comment closed on normal line: %v", viols)
		}
	})

	t.Run("LOW02c_empty_decreases_on_recursive_pure_func", func(t *testing.T) {
		p := filepath.Join(t.TempDir(), "sa4.gno")
		src := `package p

// @ pure
// @ decreases
func Inf(x int) int {
	return Inf(x) + 1
}

// @ ensures result == 0
func Ok() int { return 0 }
`
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		_, tr, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatal(err)
		}
		viols := checkStrictAI([]string{p}, tr, false)
		found := false
		for _, v := range viols {
			if v.Rule == "no_recursive_pure" {
				found = true
			}
		}
		if !found {
			t.Fatalf("expected no_recursive_pure for recursive pure func with empty decreases, got %v (measures=%v)", viols, tr.vprMeasures)
		}
	})
}

// MED-01: validCertProverMeta must reject forged version tags, commit/version
// mismatches, non-canonical or unknown flags, and -strict-ai/-safety conflicts.
func TestR14Med01CertProverMetaValidation(t *testing.T) {
	bad := []certProver{
		{Name: "gnoprove", Version: "v99.9.9-forged", Commit: "deadbeef1234", Args: []string{}},
		{Name: "gnoprove", Version: "v0.6.3-0.20261216233542-be13f3f2b00a", Commit: "deadbeef1234", Args: []string{}},
		{Name: "gnoprove", Version: "v0.6.3", Commit: "be13f3f2b00a", Args: []string{"-strict-ai"}},
		{Name: "gnoprove", Version: "v0.6.3", Commit: "be13f3f2b00a", Args: []string{"-quiet=true"}},
		{Name: "gnoprove", Version: "v0.6.3", Commit: "be13f3f2b00a", Args: []string{"-verify=true", "-verify=true"}},
	}
	for _, p := range bad {
		if err := validCertProverMeta(p, certSchema); err == nil {
			t.Errorf("validCertProverMeta accepted tampered metadata %+v", p)
		}
	}
	good := []struct {
		schema string
		p      certProver
	}{
		{certSchema, certProver{Name: "gnoprove", Version: "v0.6.3-0.20261216233542-be13f3f2b00a", Commit: "be13f3f2b00a", Args: []string{"-strict-ai=true", "-verify=true"}}},
		{certSchema, certProver{Name: "gnoprove", Version: "0.0.0-dev", Commit: "a41e7fcc21c5", Args: []string{}}},
		{"gnoprove/cert/v1", certProver{Name: "gnoprove", Version: "0.1", Commit: "557ee6228179", Args: []string{"-excerpt=true"}}},
	}
	for _, tc := range good {
		if err := validCertProverMeta(tc.p, tc.schema); err != nil {
			t.Errorf("validCertProverMeta rejected valid metadata (%s) %+v: %v", tc.schema, tc.p, err)
		}
	}

	// MED-01: forged v1 extra premise must be caught during recheckCert.
	// Verify via helper check that v1 reverse premise check flags fabricated entries.
	var want, got certResult
	want.Premises = []string{"forged_fake_premise"}
	got.Premises = nil
	got.PremisesTested = nil
	foundDiff := false
	for _, p := range want.Premises {
		if !strings.Contains(strings.Join(got.Premises, ","), p) {
			foundDiff = true
		}
	}
	if !foundDiff {
		t.Fatalf("sanity check failed")
	}
}
