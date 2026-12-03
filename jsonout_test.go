package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestJSONDiagnosticsAndHints(t *testing.T) {
	d := parseTranslatorError("vault.gno", "14: passing cb to lib.Run is unsupported: it is a function value with no static target")
	if d.File != "vault.gno" || d.Line != 14 || d.Kind != "refusal" {
		t.Errorf("unexpected parsed translator error: %+v", d)
	}
	if !strings.Contains(d.Hint, "slot") {
		t.Errorf("expected slot hint, got %q", d.Hint)
	}

	vpr := "method Withdraw(amount: Int)\n  ensures globals().glob_total >= 0\n{\n  assert globals().glob_total >= 0\n}\n"
	errLine := "  [0] Postcondition of Withdraw might not hold. Assertion globals().glob_total >= 0 might not hold. (vault.vpr@2.11--2.36)"
	bd := parseBackendError("vault.gno", vpr, errLine, "  where: amount = 5, total = -1", map[string]int{"Withdraw": 22})
	if bd.Func != "Withdraw" || bd.Line != 22 || bd.Where != "amount = 5, total = -1" {
		t.Errorf("unexpected backend diagnostic: %+v", bd)
	}
	if !strings.Contains(bd.Hint, "counterexample") {
		t.Errorf("expected counterexample hint, got %q", bd.Hint)
	}

	// Permission failure hint should mention owns/reads and -auto-fold.
	h := hintForDiagnostic("verification_failure", "Assignment might fail. There might be insufficient permission to access v.Vault_total.", "")
	if !strings.Contains(h, "owns") || !strings.Contains(h, "-auto-fold") {
		t.Errorf("expected permission + auto-fold hint, got %q", h)
	}

	// JSON serialization round-trip.
	var buf bytes.Buffer
	rep := jsonReport{
		Version:     "test",
		Input:       "vault.gno",
		Verdict:     "failed",
		Covered:     1,
		StrictAI:    true,
		AutoFold:    true,
		ReproFile:   "vault_repro_test.gno",
		Diagnostics: []jsonDiagnostic{bd},
	}
	if err := writeJSONReport(&buf, rep); err != nil {
		t.Fatal(err)
	}
	var decoded jsonReport
	if err := json.Unmarshal(buf.Bytes(), &decoded); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, buf.String())
	}
	if decoded.Verdict != "failed" || len(decoded.Diagnostics) != 1 || decoded.ReproFile != "vault_repro_test.gno" {
		t.Errorf("round-trip mismatch: %+v", decoded)
	}
}

func TestHintForTopCorpusRefusals(t *testing.T) {
	cases := []struct {
		msg  string
		want string
	}{
		{"an opaque call inside a loop with a quantified invariant: this is unsupported", "T254"},
		{"a contract-less call may write through its []string argument, whose reach the model cannot bound", "speclib"},
		{"an opaque call may write through val: a pointer *float64 whose cell the model cannot name", "concrete types"},
		{"recover() is unsupported in F", "recover()"},
	}
	for _, tc := range cases {
		h := hintForDiagnostic("refusal", tc.msg, "")
		if !strings.Contains(h, tc.want) {
			t.Errorf("hint for %q = %q, want substring %q", tc.msg, h, tc.want)
		}
	}
}
