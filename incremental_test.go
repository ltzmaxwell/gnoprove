package main

import (
	"bytes"
	"os"
	"path/filepath"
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

func TestRunBackendIsolatedAttributesTimeoutAndCachesPassingSiblings(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("GNOPROVE_CACHE", tmp)

	origProver := runProver
	origCacheOut := cacheOut
	origNoCache := noCache
	origBackend := backend
	origImage := image
	origWarm := warmMode
	t.Cleanup(func() {
		runProver = origProver
		cacheOut = origCacheOut
		noCache = origNoCache
		backend = origBackend
		image = origImage
		warmMode = origWarm
	})
	noCache = false
	warmMode = false
	backend = "silicon"
	image = pinnedImage

	vpr := strings.Join([]string{
		"field f: Int",
		"",
		"method Fast(x: Int) returns (r: Int)",
		"  ensures r == x",
		"{",
		"  r := x",
		"}",
		"",
		"method Slow(y: Int) returns (r: Int)",
		"  ensures r == y",
		"{",
		"  r := y",
		"}",
	}, "\n")
	vprPath := filepath.Join(tmp, "demo.vpr")
	if err := os.WriteFile(vprPath, []byte(vpr), 0o644); err != nil {
		t.Fatal(err)
	}

	var calls []string
	runProver = func(args []string) siliconResult {
		last := ""
		if len(args) > 0 {
			last = args[len(args)-1]
		}
		calls = append(calls, last)
		if strings.Contains(last, "Slow") {
			return siliconResult{timedOut: true, code: -1}
		}
		return siliconResult{text: "Silicon finished verification successfully.\n", code: 0}
	}

	var log1 bytes.Buffer
	cacheOut = &log1
	res1 := runBackendIsolated(vprPath, vpr, "")
	if res1.code == 0 {
		t.Fatalf("expected failure due to Slow timeout, got code=0 text=%q", res1.text)
	}
	if !strings.Contains(res1.text, "Verification of Slow timed out") || !strings.Contains(res1.text, "demo.vpr@9.1") {
		t.Errorf("expected line-attributed timeout on Slow (line 9), got:\n%s", res1.text)
	}
	if !strings.Contains(log1.String(), "1 passed, 0 cached, 0 failed, 1 timed out") {
		t.Errorf("unexpected summary log:\n%s", log1.String())
	}

	// Second isolated run: Fast must be replayed from method cache (never re-invoked!),
	// while Slow (which timed out) must be retried.
	calls = nil
	var log2 bytes.Buffer
	cacheOut = &log2
	_ = runBackendIsolated(vprPath, vpr, "")
	if len(calls) != 1 || !strings.Contains(calls[0], "Slow") {
		t.Errorf("expected second run to skip cached Fast and only run Slow, got calls=%v", calls)
	}
	if !strings.Contains(log2.String(), "0 passed, 1 cached, 0 failed, 1 timed out") {
		t.Errorf("unexpected second summary log:\n%s", log2.String())
	}
}
