package main

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// TestP21OneVerdictRecord pins that text, JSON, SARIF, certificate verdicts,
// and exit codes all project consistently from one verdictRecord (P2-1).
func TestP21OneVerdictRecord(t *testing.T) {
	cases := []struct {
		name      string
		vr        verdictRecord
		wantExit  int
		wantJSON  string
		wantSARIF string
		wantText  string
		wantCert  string
	}{
		{
			name: "full_verified_clean",
			vr: verdictRecord{
				FunctionsSeen: 3, FunctionsChecked: 3, Filter: "full",
				ProbesRun: true, ContractsProbe: probePass, BodiesProbe: probePass,
				Backend: backendStatusVerified,
			},
			wantExit: 0, wantJSON: "verified", wantSARIF: "passed",
			wantText: "verified 3 functions", wantCert: verdictProved,
		},
		{
			name: "partial_dropped",
			vr: verdictRecord{
				FunctionsSeen: 5, FunctionsChecked: 3, FunctionsDropped: 2, Filter: "full",
				ProbesRun: true, ContractsProbe: probePass, BodiesProbe: probePass,
				Backend: backendStatusVerified,
			},
			wantExit: 0, wantJSON: "verified", wantSARIF: "passed",
			wantText: "verified 3 of 5 functions (2 not translated, so not covered)",
			wantCert: verdictPartial,
		},
		{
			name: "filtered_func",
			vr: verdictRecord{
				FunctionsSeen: 4, FunctionsChecked: 1, Filter: "filtered: -func Good",
				FuncFilter: "Good", ProbesRun: true, ContractsProbe: probePass, BodiesProbe: probePass,
				Backend: backendStatusVerified,
			},
			wantExit: 0, wantJSON: "verified", wantSARIF: "passed",
			wantText: "verified 1 of 4 functions (filtered) [-func Good]",
			wantCert: verdictProved,
		},
		{
			name: "safety_only",
			vr: verdictRecord{
				FunctionsSeen: 2, FunctionsChecked: 2, Filter: "filtered: -safety",
				SafetyOnly: true, ProbesRun: true, ContractsProbe: probePass, BodiesProbe: probePass,
				Backend: backendStatusVerified,
			},
			wantExit: 0, wantJSON: "verified", wantSARIF: "passed",
			wantText: "verified 2 of 2 functions (filtered) [-safety]",
			wantCert: verdictPartial,
		},
		{
			name: "gate_mode",
			vr: verdictRecord{
				FunctionsSeen: 2, FunctionsChecked: 2, Filter: "filtered: -gate",
				GateMode: true, Backend: backendStatusVerified,
			},
			wantExit: 0, wantJSON: "gate_passed", wantSARIF: "gate_passed",
			wantText: "gate passed: 2 of 2 functions (filtered: -gate)",
			wantCert: verdictInconclusive, // probes not run -> not PASS
		},
		{
			name: "verified_with_premises_is_cert_partial",
			vr: verdictRecord{
				FunctionsSeen: 2, FunctionsChecked: 2, Filter: "full",
				ProbesRun: true, ContractsProbe: probePass, BodiesProbe: probePass,
				Backend: backendStatusVerified, Premises: []string{"F: x == 1 (raw assume)"},
			},
			wantExit: 0, wantJSON: "verified", wantSARIF: "passed",
			wantText: "verified 2 functions", wantCert: verdictPartial,
		},
		{
			name: "vacuous_contracts_fails_all",
			vr: verdictRecord{
				FunctionsSeen: 2, FunctionsChecked: 2, Filter: "full",
				ProbesRun: true, ContractsProbe: probeVacuous, BodiesProbe: probePass,
				VacuousNames: []string{"F"}, Backend: backendStatusVerified,
			},
			wantExit: 1, wantJSON: "vacuous", wantSARIF: "vacuous",
			wantText: "", wantCert: verdictVacuous,
		},
		{
			name: "inconclusive_bodies_fails_all",
			vr: verdictRecord{
				FunctionsSeen: 2, FunctionsChecked: 2, Filter: "full",
				ProbesRun: true, ContractsProbe: probePass, BodiesProbe: probeInconclusive,
				Backend: backendStatusVerified,
			},
			wantExit: 1, wantJSON: "vacuous", wantSARIF: "vacuous",
			wantText: "", wantCert: verdictInconclusive,
		},
		{
			name: "backend_failed",
			vr: verdictRecord{
				FunctionsSeen: 2, FunctionsChecked: 2, Filter: "full",
				ProbesRun: true, ContractsProbe: probePass, BodiesProbe: probePass,
				Backend: backendStatusFailed,
			},
			wantExit: 1, wantJSON: "failed", wantSARIF: "failed",
			wantText: "", wantCert: verdictFailed,
		},
		{
			name: "nothing_translated",
			vr: verdictRecord{
				FunctionsSeen: 2, FunctionsChecked: 0, FunctionsDropped: 2, Filter: "full",
				ProbesRun: true, ContractsProbe: probePass, BodiesProbe: probePass,
				Backend: backendStatusNothing,
			},
			wantExit: 1, wantJSON: "failed", wantSARIF: "failed",
			wantText: "", wantCert: verdictNothing,
		},
		{
			name: "refused",
			vr: verdictRecord{
				FunctionsSeen: 1, FunctionsChecked: 0, FunctionsDropped: 1, Filter: "full",
				Backend: backendStatusRefused,
			},
			wantExit: 1, wantJSON: "refused", wantSARIF: "refused",
			wantText: "", wantCert: verdictFailed,
		},
		{
			name: "experimental_never_says_verified_or_proved",
			vr: verdictRecord{
				FunctionsSeen: 2, FunctionsChecked: 2, Filter: "full",
				Experimental: true, ProbesRun: true, ContractsProbe: probePass, BodiesProbe: probePass,
				Backend: backendStatusVerified,
			},
			wantExit: 0, wantJSON: "experimental_pass", wantSARIF: "experimental_pass",
			wantText: "experimental check passed: 2 of 2 functions (full)",
			wantCert: verdictPartial,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.vr.exitCode(); got != tc.wantExit {
				t.Errorf("exitCode = %d, want %d", got, tc.wantExit)
			}
			if got := tc.vr.jsonVerdict(); got != tc.wantJSON {
				t.Errorf("jsonVerdict = %q, want %q", got, tc.wantJSON)
			}
			if got := tc.vr.sarifVerdict(); got != tc.wantSARIF {
				t.Errorf("sarifVerdict = %q, want %q", got, tc.wantSARIF)
			}
			if got := tc.vr.textLine(); got != tc.wantText {
				t.Errorf("textLine = %q, want %q", got, tc.wantText)
			}
			gotCert, _ := tc.vr.certVerdict()
			if gotCert != tc.wantCert {
				t.Errorf("certVerdict = %q, want %q", gotCert, tc.wantCert)
			}

			// Verify JSON -> SARIF round-trip projects straight from verdictRecord.
			rep := jsonReport{Version: "test", Input: "a.gno"}
			tc.vr.applyToJSONReport(&rep)
			if rep.Verdict != tc.wantJSON || rep.Covered != tc.vr.FunctionsChecked || rep.Dropped != tc.vr.FunctionsDropped {
				t.Errorf("applyToJSONReport mismatch: %+v", rep)
			}
			var buf bytes.Buffer
			if err := writeSARIFReport(&buf, rep); err != nil {
				t.Fatalf("writeSARIFReport: %v", err)
			}
			var sl sarifLog
			if err := json.Unmarshal(buf.Bytes(), &sl); err != nil {
				t.Fatalf("unmarshal sarif: %v", err)
			}
			if got := sl.Runs[0].Properties["verdict"]; got != tc.wantSARIF {
				t.Errorf("SARIF Properties.verdict = %v, want %q", got, tc.wantSARIF)
			}
		})
	}
}

// TestP21SinglePlaceVerdictComputed pins that no non-test source file outside
// verdict.go assigns "verified" to a report Verdict or prints "verified %d".
func TestP21SinglePlaceVerdictComputed(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") || name == "verdict.go" {
			continue
		}
		b, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(b), "\n") {
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "//") {
				continue
			}
			if strings.Contains(line, `.Verdict = "verified"`) || strings.Contains(line, `fmt.Printf("verified `) {
				t.Errorf("%s:%d computes or prints a verified verdict outside verdict.go: %s", name, i+1, trimmed)
			}
		}
	}
}
