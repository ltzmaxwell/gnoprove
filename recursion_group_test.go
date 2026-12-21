package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Two lemmas promising false, each `decreases n`, calling each other: Silicon
// rejects the pair whole, but each verifies when the other is only a header.
const lemmaPairVpr = `method lemA(n: Int)
  ensures false
  decreases n
{
  lemB(n)
}

method lemB(n: Int)
  ensures false
  decreases n
{
  lemA(n)
}

method user(x: Int) returns (r: Int)
  ensures r == x + 1
{
  lemA(3)
  r := 0
}`

func TestStripKeepsRecursionGroupTogether(t *testing.T) {
	spans := parseMethodBodies(lemmaPairVpr)
	g := recursionGroups(spans)
	if strings.Join(g["lemA"], ",") != "lemA,lemB" || len(g["user"]) != 0 {
		t.Fatalf("groups = %v", g)
	}
	out := stripMethodBodies(lemmaPairVpr, spans, map[string]bool{"lemB": true, "user": true})
	if !strings.Contains(out, "  lemA(n)") || strings.Contains(out, "  r := 0") {
		t.Fatalf("lemA kept without lemB's body, or user not stripped:\n%s", out)
	}
	_, kept, _ := filterViperMethods(lemmaPairVpr, map[string]bool{"lemA": true}, false)
	if strings.Join(kept, ",") != "lemA,lemB" {
		t.Fatalf("-func lemA kept %v, want lemA,lemB", kept)
	}
}

func TestRecursionGroupKeyCoversEveryMember(t *testing.T) {
	spans := parseMethodBodies(lemmaPairVpr)
	before := groupBodyText(spans[0], spans, recursionGroups(spans))
	edited := strings.Replace(lemmaPairVpr, "  lemA(n)\n}", "  lemA(n - 1)\n}", 1)
	sp2 := parseMethodBodies(edited)
	if groupBodyText(sp2[0], sp2, recursionGroups(sp2)) == before {
		t.Fatal("lemA's key ignores an edit to lemB's body")
	}
}

// A stand-in prover with Silicon's rule: the pair fails only when a run
// holds both bodies. Isolating each method used to report the file verified.
func TestIsolateDoesNotPassMutualLemmas(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("GNOPROVE_CACHE", tmp)
	origProver, origOut, origNo, origBackend, origImage, origWarm := runProver, cacheOut, noCache, backend, image, warmMode
	t.Cleanup(func() {
		runProver, cacheOut, noCache, backend, image, warmMode = origProver, origOut, origNo, origBackend, origImage, origWarm
	})
	noCache, warmMode, backend, image, cacheOut = false, false, "silicon", pinnedImage, io.Discard
	vprPath := filepath.Join(tmp, "pair.vpr")
	if err := os.WriteFile(vprPath, []byte(lemmaPairVpr), 0o644); err != nil {
		t.Fatal(err)
	}
	runProver = func(args []string) siliconResult {
		b, err := os.ReadFile(filepath.Join(tmp, filepath.Base(args[len(args)-1])))
		if err != nil {
			return siliconResult{code: -1}
		}
		s := string(b)
		if strings.Contains(s, "  lemB(n)") && strings.Contains(s, "  lemA(n)") {
			return siliconResult{text: "Silicon found 1 error in 0.1s:\n  [0] Method might not terminate. (pair.vpr@3.3--3.10)\n", code: 1}
		}
		return siliconResult{text: "Silicon finished verification successfully.\n", code: 0}
	}
	if res := runBackendIsolated(vprPath, lemmaPairVpr, ""); backendVerified(res) {
		t.Fatalf("isolate verified a pair of lemmas promising false:\n%s", res.text)
	}
	if res := runBackendIncremental(vprPath, lemmaPairVpr, ""); backendVerified(res) {
		t.Fatalf("incremental verified it from the isolate cache:\n%s", res.text)
	}
}
