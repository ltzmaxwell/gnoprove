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

	t.Run("cert_recheck_catches_tampered_grade", func(t *testing.T) {
		want := certResult{Verdict: verdictPartial, Grade: "proved"}
		got := certResult{Verdict: verdictPartial, Grade: "conditional"}
		diffs := compareResults(want, got, nil)
		if !strings.Contains(strings.Join(diffs, "\n"), "grade: proved -> conditional") {
			t.Errorf("tampered cert grade not caught: %v", diffs)
		}
		// Pre-grade certificate (want.Grade == "") still rechecks cleanly.
		legacy := certResult{Verdict: verdictProved}
		fresh := certResult{Verdict: verdictProved, Grade: "proved"}
		if diffs := compareResults(legacy, fresh, nil); len(diffs) != 0 {
			t.Errorf("pre-grade cert failed recheck: %v", diffs)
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
