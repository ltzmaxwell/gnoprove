package main

import (
	"strings"
	"testing"
)

// A call the file never declares is one of the faults selfCheck reports.
func TestReportFaultsRejectsFault(t *testing.T) {
	const vpr = "function f()\n{\n  foo()\n}\n"
	var b strings.Builder
	if !reportFaults(vpr, &b) {
		t.Fatal("reportFaults returned false for a Viper text with an undeclared call")
	}
	out := b.String()
	if !strings.Contains(out, "INTERNAL:") {
		t.Fatalf("no INTERNAL: line in output: %q", out)
	}
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "verified") {
			t.Fatalf("output reports a verified verdict: %q", line)
		}
	}
}

func TestReportFaultsClean(t *testing.T) {
	const vpr = "function f()\n{\n}\n"
	var b strings.Builder
	if reportFaults(vpr, &b) {
		t.Fatalf("reportFaults returned true for clean text: %q", b.String())
	}
	if b.String() != "" {
		t.Fatalf("reportFaults wrote output for clean text: %q", b.String())
	}
}
