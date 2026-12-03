package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestSARIFOutputVerifiedAndFailed(t *testing.T) {
	rep := jsonReport{
		Version:  "0.0.0-dev",
		Input:    "vault.gno",
		Verdict:  "failed",
		Covered:  3,
		Dropped:  0,
		StrictAI: true,
		AutoFold: true,
		Diagnostics: []jsonDiagnostic{
			{
				File:    "vault.gno",
				Line:    24,
				Kind:    "verification_failure",
				Func:    "Deposit",
				Message: "postcondition might not hold",
				Where:   "amount = 1, result = 0",
				Hint:    "check arithmetic overflow or update logic",
			},
			{
				File:    "vault.gno",
				Line:    10,
				Kind:    "strict_ai",
				Rule:    "body_assume",
				Message: "body assume is forbidden under -strict-ai",
			},
		},
	}
	var buf bytes.Buffer
	if err := writeSARIFReport(&buf, rep); err != nil {
		t.Fatalf("writeSARIFReport: %v", err)
	}
	var parsed sarifLog
	if err := json.Unmarshal(buf.Bytes(), &parsed); err != nil {
		t.Fatalf("unmarshal sarif: %v", err)
	}
	if parsed.Version != "2.1.0" || len(parsed.Runs) != 1 {
		t.Fatalf("unexpected SARIF header: %+v", parsed)
	}
	run := parsed.Runs[0]
	if run.Tool.Driver.Name != "gnoprove" || len(run.Results) != 2 || len(run.Tool.Driver.Rules) != 2 {
		t.Fatalf("unexpected run: %+v", run)
	}
	if run.Results[0].RuleID != "gnoprove/verification-failure" ||
		run.Results[0].Locations[0].PhysicalLocation.Region.StartLine != 24 ||
		!strings.Contains(run.Results[0].Message.Text, "counterexample: amount = 1, result = 0") {
		t.Errorf("unexpected result[0]: %+v", run.Results[0])
	}
	if run.Results[1].RuleID != "gnoprove/strict-ai/body_assume" {
		t.Errorf("unexpected result[1]: %+v", run.Results[1])
	}
}
