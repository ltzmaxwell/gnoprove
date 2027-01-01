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
		if strings.HasPrefix(line, "verified") || saysPassed(line) {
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

// A bracket that opens the next statement is no call of the word before it.
func TestBracketOnTheNextLineIsNoCall(t *testing.T) {
	vpr, _ := translateSrc(t, "package a\n\ntype B struct{ V int }\n\nfunc F(y int) int {\n\tm := map[int]*B{1: &B{}}\n\tx := y\n\tm[1].V = 5\n\treturn x\n}\n")
	if !strings.Contains(vpr, "x := y\n  (") {
		t.Fatalf("the shape under test is gone:\n%s", vpr)
	}
	if faults := selfCheck(vpr); len(faults) > 0 {
		t.Fatal(faults)
	}
}
