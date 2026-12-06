package main

import (
	"strings"
	"testing"
)

func TestIncrementalParseAndStripPreservesLineNumbers(t *testing.T) {
	vpr := strings.Join([]string{
		"field f: Int",
		"",
		"method Stub(x: Int)",
		"  ensures x == x",
		"",
		"method Alpha(x: Int) returns (r: Int)",
		"  requires x >= 0",
		"  ensures  r == x + 1",
		"{",
		"  r := x + 1",
		"}",
		"",
		"method Beta(y: Int) returns (r: Int)",
		"  requires y >= 0",
		"  ensures  r == y + 2",
		"{",
		"  if (y > 0) {",
		"    r := y + 2",
		"  } else {",
		"    r := 2",
		"  }",
		"}",
	}, "\n")

	spans := parseMethodBodies(vpr)
	if len(spans) != 2 {
		t.Fatalf("expected 2 bodied methods (Alpha, Beta), got %d: %+v", len(spans), spans)
	}
	if spans[0].Name != "Alpha" || spans[1].Name != "Beta" {
		t.Fatalf("unexpected method names: %+v", spans)
	}

	stripped := stripMethodBodies(vpr, spans, map[string]bool{"Alpha": true})
	origLines := strings.Split(vpr, "\n")
	newLines := strings.Split(stripped, "\n")
	if len(origLines) != len(newLines) {
		t.Fatalf("line count changed: orig=%d stripped=%d", len(origLines), len(newLines))
	}
	if strings.Contains(stripped, "r := x + 1") {
		t.Errorf("Alpha body should have been stripped:\n%s", stripped)
	}
	if !strings.Contains(stripped, "ensures  r == x + 1") {
		t.Errorf("Alpha contract must be preserved:\n%s", stripped)
	}
	// Beta must remain at the EXACT same line number!
	if newLines[spans[1].HeadLine] != origLines[spans[1].HeadLine] {
		t.Errorf("Beta header line shifted: got %q, want %q", newLines[spans[1].HeadLine], origLines[spans[1].HeadLine])
	}
	if !strings.Contains(stripped, "r := y + 2") {
		t.Errorf("Beta body must remain intact:\n%s", stripped)
	}

	// Interface skeleton must stay identical even when a method body grows by extra lines,
	// and MUST invalidate if any method's contract changes.
	vprBodyEdit := strings.Replace(vpr, "r := x + 1", "var t: Int\n  t := x\n  r := t + 1", 1)
	skel1 := interfaceSkeleton(vpr, parseMethodBodies(vpr))
	skel2 := interfaceSkeleton(vprBodyEdit, parseMethodBodies(vprBodyEdit))
	if skel1 != skel2 {
		t.Errorf("editing only a method body (including line count) should not change interfaceSkeleton")
	}

	vprContractEdit := strings.Replace(vpr, "ensures  r == x + 1", "ensures  r > x", 1)
	skel3 := interfaceSkeleton(vprContractEdit, parseMethodBodies(vprContractEdit))
	if skel1 == skel3 {
		t.Errorf("editing a method contract MUST invalidate interfaceSkeleton")
	}
}
