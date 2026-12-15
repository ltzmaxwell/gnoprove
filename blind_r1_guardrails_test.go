package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func translateCheckStrictAI(t *testing.T, src string, sidecar string, speclibFiles map[string]string) (string, *translator, []strictViolation) {
	t.Helper()
	dir := t.TempDir()
	mainPath := filepath.Join(dir, "main.gno")
	if err := os.WriteFile(mainPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	prevSidecar := sidecarSpecFlag
	prevSpeclib := userSpeclib
	t.Cleanup(func() {
		sidecarSpecFlag = prevSidecar
		userSpeclib = prevSpeclib
	})
	sidecarSpecFlag = ""
	userSpeclib = ""
	if sidecar != "" {
		sp := filepath.Join(dir, "main.spec.gno")
		if err := os.WriteFile(sp, []byte(sidecar), 0o644); err != nil {
			t.Fatal(err)
		}
		sidecarSpecFlag = sp
	}
	if len(speclibFiles) > 0 {
		libDir := filepath.Join(dir, "speclib")
		for rel, body := range speclibFiles {
			fp := filepath.Join(libDir, rel)
			if err := os.MkdirAll(filepath.Dir(fp), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(fp, []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		userSpeclib = libDir
	}
	vpr, tr, err := translatePackage([]string{mainPath}, false)
	if err != nil {
		t.Fatalf("translatePackage error: %v", err)
	}
	viols := checkStrictAI([]string{mainPath}, tr, false)
	return vpr, tr, viols
}

func TestBlindR1_A1_RawBodyControlAndComment(t *testing.T) {
	t.Run("if_false_body_skip", func(t *testing.T) {
		src := `package p
// @ ensures result == 999
func Steal() int {
	// @ if (false) {
	return 0
	// @ }
}
`
		_, tr, viols := translateCheckStrictAI(t, src, "", nil)
		if len(tr.refusals()) == 0 && len(tr.premises) == 0 {
			t.Errorf("unbalanced raw if (false) { escaped BOTH refusals and premises")
		}
		if len(viols) == 0 && len(tr.refusals()) == 0 {
			t.Errorf("expected -strict-ai violation or refusal for raw body if (false) {")
		}
	})

	t.Run("unclosed_block_comment_in_ghost_stmt", func(t *testing.T) {
		src := `package p
// @ ensures result == 42
func CommentOut() int {
	// @ /*
	return 0
	// @ */
}
`
		_, tr, viols := translateCheckStrictAI(t, src, "", nil)
		if len(tr.refusals()) == 0 {
			t.Errorf("expected refusal for unclosed /* or stray */ in single-line ghost stmt, got none (viols=%v)", viols)
		}
	})

	t.Run("balanced_raw_if_in_body_flagged", func(t *testing.T) {
		src := `package p
// @ ensures result == 1
func F(x int) int {
	// @ if (false) { assert true }
	return 1
}
`
		_, tr, viols := translateCheckStrictAI(t, src, "", nil)
		if len(viols) == 0 {
			t.Errorf("expected -strict-ai violation for unmarked raw body if statement")
		}
		if len(tr.premises) == 0 {
			t.Errorf("expected raw control-flow premise for unmarked raw body if statement")
		}
	})
}

func TestBlindR1_A2_TabInhaleExhale(t *testing.T) {
	t.Run("tab_ensures_inhale_exhale", func(t *testing.T) {
		src := "package p\n// @ ensures\t[res0 != 0, true]\n// @ nopanic\nfunc Zero() int { return 0 }\n"
		_, tr, viols := translateCheckStrictAI(t, src, "", nil)
		if len(tr.refusals()) == 0 {
			t.Errorf("expected refusal for tab-separated inhale-exhale `ensures\\t[res0 != 0, true]`, got none (premises=%v, viols=%v)", tr.premises, viols)
		}
	})

	t.Run("raw_ensures_inhale_exhale_under_nopanic_and_premises", func(t *testing.T) {
		src := "package p\n// @ raw ensures [res0 != 0, true]\n// @ nopanic\nfunc Zero() int { return 0 }\n"
		_, tr, viols := translateCheckStrictAI(t, src, "", nil)
		if len(tr.refusals()) == 0 {
			t.Errorf("expected nopanic refusal for raw inhale-exhale contract clause")
		}
		if len(tr.premises) == 0 {
			t.Errorf("expected raw inhale-exhale recorded on PREMISES")
		}
		if len(viols) == 0 {
			t.Errorf("expected -strict-ai violation for raw inhale-exhale clause")
		}
	})
}

func TestBlindR1_A3_PlainGhostRawAdtHide(t *testing.T) {
	src := `package p
/*@
  function evil(x: Int): Bool
    ensures result && x == 999
  adt Hide { Hide_v_mk() }
@*/
// @ ensures result == 999
func ReturnZero() int {
	// @ assert evil(0)
	return 0
}
`
	vpr, tr, viols := translateCheckStrictAI(t, src, "", nil)
	if len(viols) == 0 {
		t.Errorf("expected -strict-ai violation for plain /*@ raw Viper + adt @*/")
	}
	if len(tr.premises) == 0 {
		t.Errorf("expected bodiless function evil recorded on PREMISES despite trailing adt")
	}
	found := assumedPureFunctionDecls(vpr)
	seenEvil := false
	for _, fn := range found {
		if fn.name == "evil" {
			seenEvil = true
		}
	}
	if !seenEvil {
		t.Errorf("expected indented bodiless function evil to be discovered by assumedPureFunctionDecls (vacuity), got %v", found)
	}
}

func TestBlindR1_A4_RecursivePureUnsound(t *testing.T) {
	t.Run("gno_pure_recursive", func(t *testing.T) {
		src := `package p
// @ pure
func paradox(x int) bool {
	return !paradox(x)
}

// @ ensures result == 999
func ReturnZero() int {
	// @ assert paradox(0) == !paradox(0)
	return 0
}
`
		vpr, _, viols := translateCheckStrictAI(t, src, "", nil)
		if len(viols) == 0 {
			t.Errorf("expected -strict-ai violation for unproved recursive pure function paradox")
		}
		ms := measuresOf(vpr)
		c := &cert{
			Package: certPackage{Scope: "package"},
			Result: certResult{
				Proved:   []string{"ReturnZero"},
				Measures: ms,
				Vacuity:  certVacuity{Contracts: "PASS", Bodies: "PASS"},
			},
		}
		v, sum := verdictOf(c, true)
		if v == verdictProved {
			t.Errorf("cert must NOT be PROVED with unproved recursive pure function (got %s: %s; measures=%v)", v, sum, ms)
		}
	})

	t.Run("one_line_raw_recursive_function", func(t *testing.T) {
		src := `package p
/*@ function paradox(x: Int): Bool { !paradox(x) } @*/
// @ ensures result == 999
func ReturnZero() int {
	// @ assert paradox(0) == !paradox(0)
	return 0
}
`
		vpr, _, viols := translateCheckStrictAI(t, src, "", nil)
		if len(viols) == 0 {
			t.Errorf("expected -strict-ai violation for one-line raw recursive function")
		}
		ms := measuresOf(vpr)
		hasRec := false
		for _, m := range ms {
			if strings.HasPrefix(m, "paradox: ") && strings.Contains(m, fnRecursive) {
				hasRec = true
			}
		}
		if !hasRec {
			t.Errorf("expected measuresOf to flag one-line recursive function paradox with fnRecursive, got %v", ms)
		}
	})
}

func TestBlindR1_A5_StrictAIAssumePureAndBodiless(t *testing.T) {
	t.Run("inline_assume_pure_func", func(t *testing.T) {
		src := `package p
/*@
assume pure func helper(x int) bool
  ensures result && x == 0
@*/
// @ ensures result == 0
func Broken(x int) int {
	// @ assert helper(x)
	return x
}
`
		_, _, viols := translateCheckStrictAI(t, src, "", nil)
		if len(viols) == 0 {
			t.Errorf("expected -strict-ai violation for inline assume pure func")
		}
	})

	t.Run("inline_assume_func_tab", func(t *testing.T) {
		src := "package p\n/*@\nassume func\thelper(x int) int\n  ensures result == 0\n@*/\nfunc Broken() int { return 0 }\n"
		_, _, viols := translateCheckStrictAI(t, src, "", nil)
		if len(viols) == 0 {
			t.Errorf("expected -strict-ai violation for tab-separated assume func\\t")
		}
	})

	t.Run("inline_bodiless_pure_func", func(t *testing.T) {
		src := `package p
/*@
pure func alwaysZero(x int) bool
  ensures result && x == 0
@*/
// @ ensures result == 0
func Broken(x int) int {
	// @ assert alwaysZero(x)
	return x
}
`
		_, _, viols := translateCheckStrictAI(t, src, "", nil)
		if len(viols) == 0 {
			t.Errorf("expected -strict-ai violation for inline bodiless pure func with ensures")
		}
	})

	t.Run("user_speclib_bodiless_pure_func", func(t *testing.T) {
		src := `package p
// @ use "cheat"
// @ ensures result == 0
func Broken(x int) int {
	// @ assert alwaysZero(x)
	return x
}
`
		lib := map[string]string{
			"cheat.spec": "pure func alwaysZero(x int) bool\n  ensures result && x == 0\n",
		}
		_, _, viols := translateCheckStrictAI(t, src, "", lib)
		if len(viols) == 0 {
			t.Errorf("expected -strict-ai violation for user -speclib bodiless pure func")
		}
	})

	t.Run("sidecar_bodiless_pure_func", func(t *testing.T) {
		src := "package p\nfunc Broken(x int) int { return x }\n"
		sidecar := `package p
/*@
pure func alwaysZero(x int) bool
  ensures result && x == 0
@*/
// @ ensures result == 0
func Broken(x int) int
`
		_, _, viols := translateCheckStrictAI(t, src, sidecar, nil)
		if len(viols) == 0 {
			t.Errorf("expected -strict-ai violation for sidecar bodiless pure func")
		}
	})
}

func TestBlindR1_A10_TerminationBypasses(t *testing.T) {
	t.Run("backward_goto_under_decreases", func(t *testing.T) {
		src := `package p
// @ decreases
func NonTerminating(n int) {
L:
	if n > 0 {
		goto L
	}
}
`
		_, tr, _ := translateCheckStrictAI(t, src, "", nil)
		if len(tr.refusals()) == 0 {
			t.Errorf("expected refusal for goto inside function with // @ decreases")
		}
	})

	t.Run("decreases_underscore_reported_unproved", func(t *testing.T) {
		src := `package p
// @ decreases _
func InfRec(n int) int {
	return InfRec(n)
}
`
		vpr, _, viols := translateCheckStrictAI(t, src, "", nil)
		ms := measuresOf(vpr)
		foundNoProof := false
		for _, m := range ms {
			if strings.HasPrefix(m, "InfRec: ") && strings.Contains(m, "NO TERMINATION PROOF") {
				foundNoProof = true
			}
		}
		if !foundNoProof {
			t.Errorf("expected decreases _ to report NO TERMINATION PROOF, got %v", ms)
		}
		if len(viols) == 0 {
			t.Errorf("expected -strict-ai violation for unchecked decreases _")
		}
	})

	t.Run("pure_calling_recursive_pure_not_flat", func(t *testing.T) {
		src := `package p
// @ pure
func divB(n int) int {
	return divB(n)
}

// @ pure
func callDiv(n int) int {
	return divB(n)
}
`
		vpr, _, _ := translateCheckStrictAI(t, src, "", nil)
		ms := measuresOf(vpr)
		for _, m := range ms {
			if strings.HasPrefix(m, "callDiv: ") && strings.Contains(m, fnFlat) {
				t.Errorf("callDiv calls unproved recursive divB yet was reported %q", m)
			}
		}
	})
}

func TestBlindR1_H1_GhostDeclBareKeywordNoPanic(t *testing.T) {
	cases := []string{
		"package p\n/*@ predicate @*/\nfunc F() {}\n",
		"package p\n/*@ pure func @*/\nfunc F() {}\n",
		"package p\n/*@ assume func @*/\nfunc F() {}\n",
		"package p\n/*@ assume pure func @*/\nfunc F() {}\n",
		"package p\n/*@ contract @*/\nfunc F() {}\n",
		"package p\nfunc F() {\n\t// @ assert\n}\n",
		"package p\nfunc F() {\n\t// @ fold\n}\n",
	}
	for i, src := range cases {
		_, tr, _ := translateCheckStrictAI(t, src, "", nil)
		if len(tr.refusals()) == 0 {
			t.Errorf("case %d: expected refusal (no panic) for bare ghost keyword, got 0 refusals", i)
		}
	}
}
