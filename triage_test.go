package main

import (
	"strings"
	"testing"
)

func TestClassifyDiagnosticAndTrace(t *testing.T) {
	d := jsonDiagnostic{
		File:    "draft_v1/vesting.gno",
		Line:    57,
		Kind:    "verification_failure",
		Func:    "Revoke",
		Message: "Postcondition of Revoke might not hold. Assertion claimed <= totalGrant might not hold.",
		Where:   "height = 0, totalGrant = 0, old(totalGrant) = 6754, claimed = 6754, result = 6754, revoked = true, old(revoked) = false",
		Hint:    "Guard vested < claimed before updating totalGrant.",
	}

	if got := classifyDiagnostic(d, "confirmed_bug"); got != "confirmed_bug" {
		t.Errorf("got category %q, want confirmed_bug", got)
	}
	if got := classifyDiagnostic(d, ""); got != "contract_violation" {
		t.Errorf("got category %q, want contract_violation", got)
	}
	permD := jsonDiagnostic{Kind: "verification_failure", Message: "There might be insufficient permission to access v.bal"}
	if got := classifyDiagnostic(permD, ""); got != "missing_permission" {
		t.Errorf("got category %q, want missing_permission", got)
	}
	ovfD := jsonDiagnostic{Kind: "verification_failure", Generated: "assert x + y <= 9223372036854775807"}
	if got := classifyDiagnostic(ovfD, ""); got != "overflow_risk" {
		t.Errorf("got category %q, want overflow_risk", got)
	}
	toD := jsonDiagnostic{Kind: "verification_failure", Message: "Verification of Slow timed out after 10000ms."}
	if got := classifyDiagnostic(toD, ""); got != "timeout" {
		t.Errorf("got category %q, want timeout", got)
	}

	trace := buildCounterexampleTrace(d.Func, d.Message, d.Where)
	joined := strings.Join(trace, "\n")
	for _, want := range []string{
		"1. Before call: totalGrant = 6754, revoked = false",
		"2. Call & state in Revoke:",
		"Returned: result = 6754",
		"Failed check: Postcondition of Revoke",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("trace missing %q:\n%s", want, joined)
		}
	}

	rep := jsonReport{
		Input:       "draft_v1/vesting.gno",
		Verdict:     "failed",
		Covered:     5,
		ReproStatus: "confirmed_bug",
		Diagnostics: []jsonDiagnostic{d},
	}
	md := renderMarkdownReport([]jsonReport{rep}, "Test Audit")
	for _, want := range []string{
		"## Test Audit — ❌ FAILED",
		"`confirmed_bug`",
		"<details><summary>Step-by-step counterexample trace</summary>",
		"1. Before call: totalGrant = 6754",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown report missing %q:\n%s", want, md)
		}
	}
}
