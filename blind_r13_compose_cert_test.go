package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBlindR13_Part5_ComposeAndCertHardening(t *testing.T) {
	t.Run("CRITICAL5_compose_exports_pairwise_separation_and_drops_pkgstate_aliasing", func(t *testing.T) {
		dir := t.TempDir()
		src := `// PKGPATH: gno.land/p/demo/r13sep
package r13sep

type Box struct {
	n int
}

type Plain struct {
	v int
}

var G = &Plain{v: 0}

// @ invariant Box(b): b.n >= 0

// @ ensures result == 1
func Diff(a, b *Box) int {
	if a == b {
		return 0
	}
	return 1
}

// @ ensures result == 1
func (a *Box) Merge(b *Box) int {
	if a == b {
		return 0
	}
	return 1
}

// No type invariant, only inferred ownership via mutation.
// @ ensures result == 1
func DiffPlain(a, b *Plain) int {
	a.v = 1
	b.v = 2
	if a == b {
		return 0
	}
	return 1
}

// Pointer parameter combined with package global mutation relies on p != G.
// @ ensures result == 1
func AliasesGlobal(a *Plain) int {
	a.v = 1
	G.v = 2
	if a.v == 1 {
		return 1
	}
	return 0
}
`
		if err := os.WriteFile(filepath.Join(dir, "sep.gno"), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		spec, err := emitVerifiedSpec(dir, nil)
		if err != nil {
			t.Fatalf("emitVerifiedSpec: %v", err)
		}
		// Diff(a, b *Box): must export a != nil, b != nil, and a != b.
		if !strings.Contains(spec, "assume func r13sep.Diff(a *r13sep.Box, b *r13sep.Box) int\n  requires a != nil\n  requires b != nil\n  requires a != b\n  ensures  result == 1") {
			t.Fatalf("Diff missing type-invariant non-nil or separation requires:\n%s", spec)
		}
		// (*Box).Merge(b *Box): must export a != nil, b != nil, and a != b.
		if !strings.Contains(spec, "assume func (a *r13sep.Box) Merge(b *r13sep.Box) int\n  requires a != nil\n  requires b != nil\n  requires a != b\n  ensures  result == 1") {
			t.Fatalf("Merge missing receiver/param separation requires:\n%s", spec)
		}
		// DiffPlain(a, b *Plain): must export a != nil, b != nil, and a != b.
		if !strings.Contains(spec, "assume func r13sep.DiffPlain(a *r13sep.Plain, b *r13sep.Plain) int\n  requires a != nil\n  requires b != nil\n  requires a != b\n  ensures  result == 1") {
			t.Fatalf("DiffPlain missing inferred-ownership non-nil or separation requires:\n%s", spec)
		}
		// AliasesGlobal(a *Plain): must drop `ensures result == 1` because a != G cannot be exported.
		idx := strings.Index(spec, "assume func r13sep.AliasesGlobal(")
		if idx < 0 {
			t.Fatalf("missing AliasesGlobal in spec:\n%s", spec)
		}
		tail := spec[idx:]
		if strings.Contains(tail, "result == 1") {
			t.Fatalf("AliasesGlobal must drop ensures relying on package-state disjointness:\n%s", tail)
		}

		// Also verify explicit separation premises are exported even without body AST mutation.
		dir2 := t.TempDir()
		src2 := `package up2
type K struct { v int }
// @ ensures result == 1
func Pair(x, y *K) int { return 1 }
`
		if err := os.WriteFile(filepath.Join(dir2, "up2.gno"), []byte(src2), 0o644); err != nil {
			t.Fatal(err)
		}
		spec2, err := emitVerifiedSpecWithPremises(dir2, nil, []string{
			"separation: x != y assumed by Pair (grants on v sum above whole)",
		})
		if err != nil {
			t.Fatalf("emitVerifiedSpecWithPremises: %v", err)
		}
		if !strings.Contains(spec2, "requires x != y") {
			t.Fatalf("expected separation premise `requires x != y` in exported spec:\n%s", spec2)
		}
	})

	t.Run("MEDIUM2_recheck_bypasses_poisoned_cache_and_rejects_spoofed_image_ref", func(t *testing.T) {
		dir := t.TempDir()
		cacheDir := filepath.Join(dir, "cache")
		t.Setenv("GNOPROVE_CACHE", cacheDir)

		src := `package p
// @ ensures result == 999
func AlwaysZero() int { return 0 }
`
		gnoPath := filepath.Join(dir, "bad.gno")
		if err := os.WriteFile(gnoPath, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}

		origRunner := runProver
		origNoCache := noCache
		t.Cleanup(func() {
			runProver = origRunner
			noCache = origNoCache
		})

		// First: poison the cache by running emitCert under a forged prover that says PROVED.
		noCache = false
		runProver = func(args []string) siliconResult {
			return siliconResult{text: "Silicon finished verification in 0.1s with 0 errors.\n", code: 0}
		}
		vpr, tr, err := translatePackage([]string{gnoPath}, false)
		if err != nil {
			t.Fatal(err)
		}
		vprPath := filepath.Join(dir, "bad.vpr")
		if err := os.WriteFile(vprPath, []byte(vpr), 0o644); err != nil {
			t.Fatal(err)
		}
		forgedCert := emitCert("silicon", gnoPath, vprPath, "", "", false, false, []string{gnoPath}, tr, vpr, nil)
		// Forge a PROVED certificate matching the poisoned cache's main run.
		forgedCert.Result.Verdict = "PROVED"
		forgedCert.Result.Summary = "1 of 1 functions proved, nothing assumed; vacuity PASS/PASS"
		forgedCert.Result.Proved = []string{"AlwaysZero"}
		forgedCert.Result.Vacuity = certVacuity{Contracts: "PASS", Bodies: "PASS"}
		certPath := filepath.Join(dir, "forged.cert.json")
		raw, _ := json.MarshalIndent(forgedCert, "", "  ")
		if err := os.WriteFile(certPath, raw, 0o644); err != nil {
			t.Fatal(err)
		}

		// Now switch runProver to report real failure, while keeping noCache = false.
		// recheckCert MUST ignore the poisoned cache and invoke runProver, rejecting the cert!
		proverCalls := 0
		runProver = func(args []string) siliconResult {
			proverCalls++
			return siliconResult{text: "Silicon found 1 error:\n  [0] Postcondition of AlwaysZero might not hold.\n", code: 1}
		}
		noCache = false
		if rc := recheckCert(certPath, gnoPath, "", false, false); rc == 0 {
			t.Fatalf("recheckCert accepted forged cert from poisoned cache (proverCalls=%d)", proverCalls)
		}
		if proverCalls == 0 {
			t.Fatalf("recheckCert did not invoke prover; it replayed from cache")
		}

		// Spoofed registry/tag with matching digest must be rejected by recheckImage.
		spoof := "spoofed.registry/malicious:v1@" + digestOf(pinnedImage)
		if err := recheckImage(spoof, pinnedImage, false); err == nil || !strings.Contains(err.Error(), "IMAGE DIFFERS") {
			t.Fatalf("recheckImage accepted spoofed registry/tag %q: %v", spoof, err)
		}
	})

	t.Run("LOW1_compareResults_detects_forged_or_deleted_counterexamples_on_FAILED", func(t *testing.T) {
		want := certResult{
			Verdict: "FAILED",
			Summary: "the backend did not verify this file; vacuity PASS/PASS",
			Vacuity: certVacuity{Contracts: "PASS", Bodies: "PASS"},
			Counterexamples: []certCounterexample{
				{Assertion: "forged.gno:1", Where: "x = 42"},
			},
		}
		got := certResult{
			Verdict: "FAILED",
			Summary: "the backend did not verify this file; vacuity PASS/PASS",
			Vacuity: certVacuity{Contracts: "PASS", Bodies: "PASS"},
		}
		diffs := compareResults(want, got, nil)
		if len(diffs) == 0 || !strings.Contains(strings.Join(diffs, "\n"), "counterexamples:") {
			t.Fatalf("expected counterexamples diff when want has forged CE and got is empty, got %v", diffs)
		}
		diffsRev := compareResults(got, want, nil)
		if len(diffsRev) == 0 || !strings.Contains(strings.Join(diffsRev, "\n"), "counterexamples:") {
			t.Fatalf("expected counterexamples diff when want deleted CE and got has CE, got %v", diffsRev)
		}
	})
}
