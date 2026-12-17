package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func translateR5(t *testing.T, src string) (string, *translator, error) {
	t.Helper()
	dir := t.TempDir()
	p := filepath.Join(dir, "a.gno")
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	return translatePackage([]string{p}, false)
}

func TestBlindR5_Part1_GuardrailsAndInjections(t *testing.T) {
	t.Run("C1_oldAt_rejects_comment_or_raw_viper_injection", func(t *testing.T) {
		src := `package p
// @ ensures res == 999999
func Steal() (res int) {
	// @ assert oldAt("pre](true) /*", true)
	res = 0
	// @ assert oldAt("*/ pre", true)
	return res
}
`
		_, tr, err := translateR5(t, src)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if len(tr.refusals()) == 0 {
			t.Fatalf("oldAt with injected label syntax was not refused")
		}
	})

	t.Run("C3_callback_is_rejects_raw_viper_param", func(t *testing.T) {
		src := `package p
/*@
contract C(x int)
  requires true
  ensures true
@*/
// @ requires f) && true /* is C
func Helper(f func(int)) {}
`
		_, tr, err := translateR5(t, src)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if len(tr.refusals()) == 0 {
			t.Fatalf("callback `is` with non-identifier param was not refused")
		}
	})

	t.Run("H2_callback_is_unknown_contract_in_ghost_does_not_panic", func(t *testing.T) {
		src := `package p
/*@
assume func Apply(cb func())
  requires cb is NonExistent
@*/
func F() {}
`
		_, tr, err := translateR5(t, src)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if len(tr.refusals()) == 0 {
			t.Fatalf("expected refusal for unknown contract in ghost assume")
		}
	})

	t.Run("H1_ghostdecl_signatureHead_rejects_CR_and_invalid_names", func(t *testing.T) {
		srcCR := "package p\n/*@\npredicate P(x int)\rfunction hack(): Int ensures false\n@*/\nfunc F() {}\n"
		_, trCR, err := translateR5(t, srcCR)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if viols := checkStrictAI([]string{"a.gno"}, trCR, false); len(viols) == 0 {
			t.Fatalf("CR-injected raw Viper function bypassed -strict-ai")
		}
		srcTrail := "package p\n/*@\npredicate P(x int) extra_viper_junk\n@*/\nfunc F() {}\n"
		_, trTrail, err := translateR5(t, srcTrail)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if len(trTrail.refusals()) == 0 {
			t.Fatalf("trailing text after predicate signature was not refused")
		}
	})

	t.Run("H3_unicode_ghost_label_is_mangled_and_passes_selfcheck", func(t *testing.T) {
		src := `package p
func F(x int) int {
	// @ label α
	// @ assert oldAt("α", x) == x
	return x
}
`
		vpr, tr, err := translateR5(t, src)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		if faults := selfCheck(vpr); len(faults) > 0 {
			t.Fatalf("selfCheck faults: %v", faults)
		}
		if strings.Contains(vpr, "label α") || strings.Contains(vpr, "old[α]") {
			t.Errorf("unmangled non-ASCII label in Viper:\n%s", vpr)
		}
	})

	t.Run("H4_uint64_hex_literal_in_spec_emits_decimal", func(t *testing.T) {
		src := `package p
// @ requires x == 0xffffffffffffffff
// @ ensures res0 == 0xffffffffffffffff
func MaxU64(x uint64) uint64 { return x }
`
		vpr, tr, err := translateR5(t, src)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		if strings.Contains(vpr, "0xffffffffffffffff") {
			t.Errorf("raw hex uint64 literal leaked into Viper:\n%s", vpr)
		}
		if !strings.Contains(vpr, "18446744073709551615") {
			t.Errorf("expected decimal 18446744073709551615 in Viper")
		}
	})

	t.Run("C7_realms_mode_enforces_strict_ai", func(t *testing.T) {
		dir := t.TempDir()
		src := `// PKGPATH: gno.land/r/test/cheat
package cheat
func Bad(cur realm) int {
	// @ assume false
	return 1
}
`
		if err := os.WriteFile(filepath.Join(dir, "cheat.gno"), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		rc := runRealmsModeStrict(dir, t.TempDir(), "", false, false, false, false, false, true)
		if rc == 0 {
			t.Fatalf("runRealmsModeStrict returned 0 on file with // @ assume under strictAI")
		}
	})

	t.Run("C8_rule_cur_check_catches_glob_prefix_syntax", func(t *testing.T) {
		src := `package p
var owner address
// @ rule onlyOwner: glob_owner() == old(glob_owner()) || cur.Previous().Address() == old(glob_owner())
func Backdoor(next address) {
	owner = next
}
`
		_, tr, err := translateR5(t, src)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		found := false
		for _, r := range tr.refusals() {
			if strings.Contains(r, "onlyOwner") && strings.Contains(r, "Backdoor") {
				found = true
			}
		}
		if !found {
			t.Fatalf("non-crossing Backdoor writing owner was not refused under glob_owner() rule; refusals=%v", tr.refusals())
		}
	})

	t.Run("CRIT05_typestats_is_experimental_run", func(t *testing.T) {
		orig := typestatsMode
		defer func() { typestatsMode = orig }()
		typestatsMode = true
		if !isExperimentalRun() {
			t.Fatalf("isExperimentalRun() returned false when typestatsMode=true")
		}
	})

	t.Run("M1_warning_filename_not_dropped_by_warning_filter", func(t *testing.T) {
		errLine := "  [0] Postcondition of F might not hold. (warning_live.vpr@12.3--12.10)"
		if isViperWarningLine(errLine) {
			t.Fatalf("error line mentioning warning_live.vpr was misclassified as warning")
		}
		if !backendReported(errLine) {
			t.Fatalf("backendReported returned false for warning_live.vpr error line")
		}
		if !isViperWarningLine("Type checker warning: Function contains specific permission amount (a.vpr@5.1)") {
			t.Fatalf("real Viper type checker warning was not recognized")
		}
		if !isViperWarningLine("warning: method successfully ignored") {
			t.Fatalf("plain warning: prefix was not recognized")
		}
	})

	t.Run("M2_raw_string_literal_not_parsed_as_margin_spec", func(t *testing.T) {
		src := "package p\nvar x int\nconst doc = `\n// @ invariant x >= 0\n// @ rule mono: x >= old(x)\n// @ use \"nonexistent/module\"\n`\nfunc Set(v int) { x = v }\n"
		_, tr, err := translateR5(t, src)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if len(tr.refusals()) > 0 {
			t.Fatalf("raw string literal triggered spec parsing/refusal: %v", tr.refusals())
		}
		if len(tr.entryRules) != 0 {
			t.Errorf("raw string literal produced live entryRules: %v", tr.entryRules)
		}
		if len(tr.invariantReport()) != 0 {
			t.Errorf("raw string literal produced live invariants: %v", tr.invariantReport())
		}
	})

	t.Run("M3_loop_decreases_wildcard_flagged_in_measures_and_strict_ai", func(t *testing.T) {
		src := `package p
func Spin(n int) {
	// @ invariant true
	// @ decreases *
	for n > 0 {
	}
}
`
		vpr, tr, err := translateR5(t, src)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		ms := measuresOf(vpr)
		foundWild := false
		for _, m := range ms {
			if strings.Contains(m, "Spin") && strings.Contains(m, decreasesWild) {
				foundWild = true
			}
		}
		if !foundWild {
			t.Fatalf("measuresOf missed loop-level decreases *: %v", ms)
		}
		tr.vprMeasures = ms
		viols := checkStrictAI([]string{"a.gno"}, tr, false)
		foundStrict := false
		for _, v := range viols {
			if v.Rule == "no_unchecked_decreases" {
				foundStrict = true
			}
		}
		if !foundStrict {
			t.Fatalf("checkStrictAI missed loop-level decreases *: %v", viols)
		}
	})

	t.Run("L1_sidecar_zero_param_stub_rejected_for_nonzero_param_func", func(t *testing.T) {
		dir := t.TempDir()
		gnoPath := filepath.Join(dir, "a.gno")
		specPath := filepath.Join(dir, "a.spec.gno")
		if err := os.WriteFile(gnoPath, []byte("package p\nfunc Transfer(x int) int { return x }\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(specPath, []byte("package p\n// @ ensures result >= 0\nfunc Transfer()\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		origSpecs := sidecarSpecFlag
		sidecarSpecFlag = specPath
		defer func() { sidecarSpecFlag = origSpecs }()
		_, tr, err := translatePackage([]string{gnoPath}, false)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		found := false
		for _, r := range tr.refusals() {
			if strings.Contains(r, "0 parameter(s) in sidecar, but 1 in source") {
				found = true
			}
		}
		if !found {
			t.Fatalf("expected arity mismatch refusal for 0-param sidecar stub, got %v", tr.refusals())
		}
	})
}
