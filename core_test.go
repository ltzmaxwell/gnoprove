package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestDetectCoreDomains(t *testing.T) {
	t.Run("core_integer_code_is_clean", func(t *testing.T) {
		vpr, tr := translateSrcWithTranslator(t, `package coreok

// @ requires x >= 0 && x < 100
// @ ensures res0 == x + 1
func Inc(x int) int { return x + 1 }
`)
		if len(tr.errs) != 0 {
			t.Fatalf("unexpected refusals: %v", tr.errs)
		}
		flt, bits := detectCoreDomains(vpr)
		if flt || bits {
			t.Errorf("core integer code flagged non-core domains: flt=%v bits=%v", flt, bits)
		}
	})

	t.Run("float_code_flagged_non_core", func(t *testing.T) {
		vpr, tr := translateSrcWithTranslator(t, `package fltpkg

func Scale(x float64) float64 { return x * 2.0 }
`)
		if len(tr.errs) != 0 {
			t.Fatalf("unexpected refusals: %v", tr.errs)
		}
		flt, bits := detectCoreDomains(vpr)
		if !flt || bits {
			t.Errorf("float code domain detection wrong: flt=%v bits=%v", flt, bits)
		}
	})

	t.Run("bitwise_code_flagged_non_core", func(t *testing.T) {
		vpr, tr := translateSrcWithTranslator(t, `package bitpkg

func Mask(x uint64) uint64 { return x & 0xff }
`)
		if len(tr.errs) != 0 {
			t.Fatalf("unexpected refusals: %v", tr.errs)
		}
		flt, bits := detectCoreDomains(vpr)
		if flt || !bits {
			t.Errorf("bitwise code domain detection wrong: flt=%v bits=%v", flt, bits)
		}
	})

	t.Run("helper_domain_referencing_bits_or_flt_is_caught", func(t *testing.T) {
		vpr := `domain Flt {
  function fAdd(a: Flt, b: Flt): Flt
}
domain Bits {
  function bAnd(a: Int, b: Int): Int
}
domain UserHelper {
  axiom a1 { forall x: Int :: bAnd(x, 1) >= 0 }
}
domain FloatHelper {
  function box(x: Flt): Int
}
`
		flt, bits := detectCoreDomains(vpr)
		if !flt || !bits {
			t.Errorf("helper domain references missed: flt=%v bits=%v", flt, bits)
		}
	})

	t.Run("trailing_code_after_skipped_domain_brace_is_caught", func(t *testing.T) {
		vpr := `domain Bits { function bAnd(a: Int, b: Int): Int } method M() { var x: Int := bAnd(1, 2) }
domain Flt { function fAdd(a: Flt, b: Flt): Flt } field f: Flt
`
		flt, bits := detectCoreDomains(vpr)
		if !flt || !bits {
			t.Errorf("trailing code after domain closing brace missed: flt=%v bits=%v", flt, bits)
		}
	})

	t.Run("block_comment_and_post_prelude_domain_caught", func(t *testing.T) {
		vpr := `method User() {}
domain Bits {
  /* } */
  axiom a { forall x: Int :: bAnd(x, 1) >= 0 }
}
`
		_, bits := detectCoreDomains(vpr)
		if !bits {
			t.Errorf("post-prelude domain Bits with block comment was skipped")
		}
	})
}

func TestGradedVerdicts(t *testing.T) {
	base := func() verdictRecord {
		return verdictRecord{
			FunctionsSeen:    2,
			FunctionsChecked: 2,
			Filter:           "full",
			ProbesRun:        true,
			ContractsProbe:   probePass,
			BodiesProbe:      probePass,
			Backend:          backendStatusVerified,
			ViperScanned:     true,
		}
	}

	t.Run("inside_core_says_proved", func(t *testing.T) {
		vr := base()
		g, assumptions := vr.grade()
		if g != gradeProved || len(assumptions) != 0 {
			t.Fatalf("got grade=%q assumptions=%v, want proved/empty", g, assumptions)
		}
		if line := vr.gradeLine(); !strings.HasPrefix(line, "GRADE: proved") {
			t.Errorf("unexpected gradeLine: %q", line)
		}
		if cv, _ := vr.certVerdict(); cv != verdictProved {
			t.Errorf("certVerdict = %q, want %q", cv, verdictProved)
		}
		var rep jsonReport
		vr.applyToJSONReport(&rep)
		if rep.Grade != "proved" || len(rep.UncheckedAssumptions) != 0 {
			t.Errorf("json projection wrong: grade=%q assumptions=%v", rep.Grade, rep.UncheckedAssumptions)
		}
	})

	cases := []struct {
		name      string
		mutate    func(*verdictRecord)
		wantFirst string
		wantCert  string
	}{
		{
			name:      "unscanned_viper_fails_closed",
			mutate:    func(v *verdictRecord) { v.ViperScanned = false },
			wantFirst: "emitted Viper not scanned for non-core domains/re-entry",
			wantCert:  verdictProved, // cert records come from scanned runs; grade() fails closed
		},
		{
			name:      "floats_outside_core",
			mutate:    func(v *verdictRecord) { v.UsesFloats = true },
			wantFirst: "uninterpreted floating-point domain (Flt)",
			wantCert:  verdictPartial,
		},
		{
			name:      "bits_outside_core",
			mutate:    func(v *verdictRecord) { v.UsesBits = true },
			wantFirst: "uninterpreted bitwise operations domain (Bits)",
			wantCert:  verdictPartial,
		},
		{
			name: "unchecked_premises_listed_before_tested_and_scope",
			mutate: func(v *verdictRecord) {
				v.Premises = []string{"F: raw assume"}
				v.PremisesTested = []string{"strconv_Itoa"}
				v.Excerpt = true
			},
			wantFirst: "1 unchecked premise (F: raw assume)",
			wantCert:  verdictPartial,
		},
		{
			name:      "nopanic_stub_premise_is_conditional",
			mutate:    func(v *verdictRecord) { v.NopanicPremisesCount = 1 },
			wantFirst: "1 nopanic stub premise",
			wantCert:  verdictPartial,
		},
		{
			name:      "inferred_ownership_is_conditional",
			mutate:    func(v *verdictRecord) { v.InferredCount = 1 },
			wantFirst: "1 inferred ownership clause",
			wantCert:  verdictPartial,
		},
		{
			name:      "oracle_tested_premise_is_conditional",
			mutate:    func(v *verdictRecord) { v.PremisesTested = []string{"overflow_Add64p"} },
			wantFirst: "1 oracle-tested premise (VM-sampled, not formally proved)",
			wantCert:  verdictPartial,
		},
		{
			name:      "lean_premise_is_conditional",
			mutate:    func(v *verdictRecord) { v.PremisesLean = []string{"lemma1"} },
			wantFirst: "1 Lean-claimed premise not re-checked by gnoprove",
			wantCert:  verdictPartial,
		},
		{
			name:      "assumed_contract_is_conditional",
			mutate:    func(v *verdictRecord) { v.AssumedCount = 1 },
			wantFirst: "1 assumed contract (body not translated)",
			wantCert:  verdictPartial,
		},
		{
			name:      "writes_through_is_conditional",
			mutate:    func(v *verdictRecord) { v.WritesThroughCount = 1 },
			wantFirst: "1 inter-realm writes-through assertion",
			wantCert:  verdictPartial,
		},
		{
			name:      "unproved_recursive_termination_is_conditional",
			mutate:    func(v *verdictRecord) { v.Measures = []string{"Rec: " + fnRecursive} },
			wantFirst: "1 unproved recursive/wildcard termination claim",
			wantCert:  verdictPartial,
		},
		{
			name:      "filtered_func_is_conditional",
			mutate:    func(v *verdictRecord) { v.FuncFilter = "Good"; v.Filter = "filtered: -func Good" },
			wantFirst: "filtered scope (-func Good)",
			wantCert:  verdictProved, // cert rejects -func separately
		},
		{
			name:      "experimental_is_conditional",
			mutate:    func(v *verdictRecord) { v.Experimental = true },
			wantFirst: "experimental mode",
			wantCert:  verdictPartial,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			vr := base()
			tc.mutate(&vr)
			g, assumptions := vr.grade()
			if g != gradeConditional {
				t.Fatalf("grade = %q, want conditional", g)
			}
			if len(assumptions) == 0 || assumptions[0] != tc.wantFirst {
				t.Errorf("assumptions = %q, want first %q", assumptions, tc.wantFirst)
			}
			line := vr.gradeLine()
			if !strings.HasPrefix(line, "GRADE: conditional — unchecked assumptions: "+tc.wantFirst) {
				t.Errorf("gradeLine does not list unchecked assumption first: %q", line)
			}
			if cv, _ := vr.certVerdict(); cv != tc.wantCert {
				t.Errorf("certVerdict = %q, want %q", cv, tc.wantCert)
			}
			var rep jsonReport
			vr.applyToJSONReport(&rep)
			raw, err := json.Marshal(rep)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(raw), `"grade":"conditional"`) ||
				!strings.Contains(string(raw), `"unchecked_assumptions"`) {
				t.Errorf("json report missing conditional grade/assumptions: %s", raw)
			}
		})
	}

	t.Run("non_passing_has_no_grade", func(t *testing.T) {
		for _, bad := range []verdictRecord{
			{FunctionsSeen: 1, FunctionsChecked: 1, Backend: backendStatusFailed},
			{FunctionsSeen: 1, FunctionsChecked: 1, Backend: backendStatusVerified, ProbesRun: true, ContractsProbe: probeVacuous, BodiesProbe: probePass},
			{FunctionsSeen: 1, FunctionsChecked: 0, Backend: backendStatusNothing},
		} {
			if g, _ := bad.grade(); g != gradeNone {
				t.Errorf("non-passing record got grade %q", g)
			}
			if line := bad.gradeLine(); line != "" {
				t.Errorf("non-passing record emitted gradeLine %q", line)
			}
		}
	})

	t.Run("withEmittedViper_nil_translator_fails_closed_and_refreshes_measures", func(t *testing.T) {
		vr := base()
		vr.ViperScanned = false
		vr.Measures = []string{"stale"}
		vr.withEmittedViper(nil, "function Rec(n: Int): Int { n <= 0 ? 0 : Rec(n - 1) }\n")
		if vr.ViperScanned {
			t.Errorf("withEmittedViper(nil, vpr) should not mark ViperScanned=true")
		}
		if len(vr.Measures) != 1 || !strings.Contains(vr.Measures[0], fnRecursive) {
			t.Errorf("withEmittedViper(nil, vpr) did not refresh Measures: %v", vr.Measures)
		}
		g, assumptions := vr.grade()
		if g != gradeConditional || len(assumptions) == 0 || !strings.Contains(assumptions[0], "not scanned") {
			t.Errorf("nil-translator record did not fail closed: grade=%q assumptions=%v", g, assumptions)
		}
	})

	t.Run("cert_recheck_catches_tampered_grade_and_assumptions", func(t *testing.T) {
		want := certResult{Verdict: verdictPartial, Grade: "proved"}
		got := certResult{Verdict: verdictPartial, Grade: "conditional"}
		diffs := compareResults(want, got, nil)
		if !strings.Contains(strings.Join(diffs, "\n"), "grade: proved -> conditional") {
			t.Errorf("tampered cert grade not caught: %v", diffs)
		}
		// Tampered uncheckedAssumptions under the same conditional grade must fail recheck.
		wantA := certResult{
			Verdict:              verdictPartial,
			Grade:                "conditional",
			UncheckedAssumptions: []string{"1 unchecked premise (A)"},
		}
		gotA := certResult{
			Verdict:              verdictPartial,
			Grade:                "conditional",
			UncheckedAssumptions: []string{"1 unchecked premise (B)"},
		}
		diffsA := compareResults(wantA, gotA, nil)
		if !strings.Contains(strings.Join(diffsA, "\n"), "uncheckedAssumptions") {
			t.Errorf("tampered uncheckedAssumptions not caught: %v", diffsA)
		}
		// Stripped usesFloats/usesBits must fail recheck even when Grade == "".
		wantF := certResult{Verdict: verdictPartial, UsesFloats: false, UsesBits: false}
		gotF := certResult{Verdict: verdictPartial, UsesFloats: true, UsesBits: true}
		diffsF := compareResults(wantF, gotF, nil)
		joinedF := strings.Join(diffsF, "\n")
		if !strings.Contains(joinedF, "usesFloats: false -> true") || !strings.Contains(joinedF, "usesBits: false -> true") {
			t.Errorf("tampered usesFloats/usesBits not caught: %v", diffsF)
		}
		// Omitting grade, uncheckedAssumptions, or viperScanned from a cert must ALWAYS fail recheck.
		omitted := certResult{Verdict: verdictPartial}
		fresh := certResult{
			Verdict:              verdictPartial,
			Grade:                "conditional",
			UncheckedAssumptions: []string{"1 nopanic stub premise"},
			ViperScanned:         true,
		}
		diffsO := compareResults(omitted, fresh, nil)
		joinedO := strings.Join(diffsO, "\n")
		if !strings.Contains(joinedO, "grade:  -> conditional") ||
			!strings.Contains(joinedO, "uncheckedAssumptions") ||
			!strings.Contains(joinedO, "viperScanned: false -> true") {
			t.Errorf("omitted cert grade/assumptions/viperScanned not caught: %v", diffsO)
		}
		// verdictRecordFromCert must NOT hard-code ViperScanned=true when cert lacks it.
		unscannedCert := &cert{
			Result: certResult{
				Verdict: verdictProved,
				Proved:  []string{"Inc"},
				Vacuity: certVacuity{Contracts: "PASS", Bodies: "PASS"},
			},
		}
		g, assumptions := verdictRecordFromCert(unscannedCert, true).grade()
		if g != gradeConditional || len(assumptions) == 0 || !strings.Contains(assumptions[0], "not scanned") {
			t.Errorf("verdictRecordFromCert without ViperScanned did not fail closed: grade=%q assumptions=%v", g, assumptions)
		}
	})

	t.Run("vm_core_doc_exists", func(t *testing.T) {
		b, err := os.ReadFile("docs/vm-core.md")
		if err != nil {
			t.Fatalf("missing docs/vm-core.md: %v", err)
		}
		for _, want := range []string{"GnoVM", "core-v1", "proved", "conditional", "unchecked assumptions"} {
			if !strings.Contains(string(b), want) {
				t.Errorf("docs/vm-core.md missing %q", want)
			}
		}
	})
}

func TestFalseProofsLedgerLinksExist(t *testing.T) {
	b, err := os.ReadFile("docs/false-proofs.md")
	if err != nil {
		t.Fatalf("missing docs/false-proofs.md: %v", err)
	}
	content := string(b)
	// Every [`TestFoo`](../file_test.go) reference must exist in its target file.
	for _, line := range strings.Split(content, "\n") {
		if !strings.HasPrefix(line, "| **FP-") {
			continue
		}
		rest := line
		found := 0
		for {
			idx := strings.Index(rest, "[`Test")
			if idx < 0 {
				break
			}
			rest = rest[idx+2:]
			endName := strings.Index(rest, "`](")
			if endName < 0 {
				t.Fatalf("malformed test link in %q", line)
			}
			testName := rest[:endName]
			rest = rest[endName+3:]
			endPath := strings.Index(rest, ")")
			if endPath < 0 {
				t.Fatalf("malformed link path in %q", line)
			}
			relPath := strings.TrimPrefix(rest[:endPath], "../")
			rest = rest[endPath+1:]
			found++
			src, err := os.ReadFile(relPath)
			if err != nil {
				t.Errorf("docs/false-proofs.md references missing file %s for %s: %v", relPath, testName, err)
				continue
			}
			if !strings.Contains(string(src), "func "+testName+"(") {
				t.Errorf("docs/false-proofs.md references %s in %s, but func %s( not found", testName, relPath, testName)
			}
		}
		if found == 0 {
			t.Errorf("ledger row has no pinning Test* links: %s", line)
		}
	}
}
