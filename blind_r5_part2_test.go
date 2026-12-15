package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBlindR5_Part2_VacuityComposeCertIncremental(t *testing.T) {
	t.Run("C2_depth2_predicate_unfolded_in_vacuity_probe_and_pure_called_and_requires_visible", func(t *testing.T) {
		src := `package p
/*@
predicate Q(x int) {
	x == 0
}
predicate P() {
	Q(1)
}
pure func Impossible() int
	requires P()
	ensures  false
{
	unfolding P() in (unfolding Q(1) in 0)
}
@*/
// @ requires owns(P())
// @ ensures  result == 999999
func Lie() int {
	_ = Impossible()
	return 0
}
`
		dir := t.TempDir()
		p := filepath.Join(dir, "vac.gno")
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		probeVpr, _ := vacuityProbe(vpr, tr.pureEmitted())
		// 1. P__vprobe_pred must unfold BOTH P() and Q(1).
		pBody := extractMethodBody(t, probeVpr, "method P__vprobe_pred(")
		if !strings.Contains(pBody, "unfold acc(P())") || !strings.Contains(pBody, "unfold acc(Q(1))") {
			t.Errorf("P__vprobe_pred did not recursively unfold Q(1):\n%s", pBody)
		}
		// 2. Impossible__vprobe_pure_ens must call Impossible() before assert false.
		impBody := extractMethodBody(t, probeVpr, "method Impossible__vprobe_pure_ens(")
		if !strings.Contains(impBody, "Impossible()") {
			t.Errorf("Impossible__vprobe_pure_ens did not invoke Impossible():\n%s", impBody)
		}
		// 3. `requires owns(P())` must NOT be hidden from entryRequires/REQUIRES!
		reqs := tr.entryRequires([]string{p}, vpr)
		foundReq := false
		for _, r := range reqs {
			if r.Func == "Lie" && strings.Contains(r.Clause, "owns(P())") {
				foundReq = true
			}
		}
		if !foundReq {
			t.Errorf("requires owns(P()) was silently hidden from REQUIRES: %+v", reqs)
		}
	})

	t.Run("C4_compose_preserves_tab_requires_and_preserves_clauses", func(t *testing.T) {
		dir := t.TempDir()
		p := filepath.Join(dir, "lib.gno")
		src := "package lib\n// @ requires\tx == 999\n// @ ensures result == 999\nfunc Get(x int) int { return x }\n// @ preserves x == 888\n// @ ensures result == 888\nfunc GetPreserves(x int) int { return x }\n"
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		spec, err := emitVerifiedSpec(p, nil)
		if err != nil {
			t.Fatalf("emitVerifiedSpec failed: %v", err)
		}
		if !strings.Contains(spec, "requires x == 999") {
			t.Errorf("emitVerifiedSpec dropped TAB-separated requires:\n%s", spec)
		}
		if !strings.Contains(spec, "requires x == 888") || !strings.Contains(spec, "ensures  x == 888") {
			t.Errorf("emitVerifiedSpec dropped preserves clause:\n%s", spec)
		}
	})

	t.Run("C5_composed_spec_requires_depends_on_and_non_strict_is_not_shipped", func(t *testing.T) {
		dir := t.TempDir()
		specPath := filepath.Join(dir, "poc6", "cheat.spec")
		if err := os.MkdirAll(filepath.Dir(specPath), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(specPath, []byte("assume func cheat.F() int\n  ensures result == 999\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		origC, origA, origS := composedSpeclib, composedAllowed, composedStrict
		defer func() {
			composedSpeclib, composedAllowed, composedStrict = origC, origA, origS
		}()
		composedSpeclib = dir
		composedAllowed = map[string]bool{} // not in depends_on!
		composedStrict = map[string]bool{"poc6/cheat": false}
		if _, _, err := specModuleResolved("poc6/cheat"); err == nil {
			t.Errorf("specModuleResolved loaded composed spec not listed in depends_on")
		}
		composedAllowed["poc6/cheat"] = true
		_, userPath, err := specModuleResolved("poc6/cheat")
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if userPath == "" {
			t.Errorf("non-strict composed spec returned empty userPath (masquerading as shipped module!)")
		}
	})

	t.Run("C6_cert_recheck_blocks_scope_model_v1_downgrade_and_conflicting_flags", func(t *testing.T) {
		if !certBoolFlag([]string{"-strict-ai=false", "-strict-ai=true"}, "strict-ai") {
			t.Errorf("certBoolFlag did not use last-occurrence precedence")
		}
		if !certConflictingBoolFlag([]string{"-strict-ai=false", "-strict-ai=true"}, "strict-ai") {
			t.Errorf("certConflictingBoolFlag missed contradictory duplicate flags")
		}
		dir := t.TempDir()
		gnoPath := filepath.Join(dir, "a.gno")
		if err := os.WriteFile(gnoPath, []byte("package p\n// @ ensures res0 == 1\nfunc F() int { return 1 }\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{gnoPath}, false)
		if err != nil {
			t.Fatal(err)
		}
		vprPath := filepath.Join(dir, "a.vpr")
		if err := os.WriteFile(vprPath, []byte(vpr), 0o644); err != nil {
			t.Fatal(err)
		}
		origProver := runProver
		origNoCache := noCache
		noCache = true
		runProver = func(args []string) siliconResult {
			return mockPassingProver(args)
		}
		defer func() {
			runProver = origProver
			noCache = origNoCache
		}()

		c := emitCert("silicon", gnoPath, vprPath, "", "gno.land/p/test/p", true, false, []string{gnoPath}, tr, vpr, []string{"-excerpt=true", "-vacuity=true"})
		// Tamper 7B: upgrade excerpt -> package, wipe files & model
		tamp := *c
		tamp.Package.Scope = "package"
		tamp.Package.Files = nil
		tamp.Result.Verdict = "PROVED"
		tamp.Result.Model = nil
		cp := filepath.Join(dir, "tamp7b.json")
		raw, _ := json.MarshalIndent(tamp, "", "  ")
		_ = os.WriteFile(cp, raw, 0o644)
		if rc := recheckCert(cp, gnoPath, "", false, true); rc == 0 {
			t.Errorf("recheckCert accepted forged excerpt->package upgrade with wiped files/model")
		}

		// Tamper 7A: downgrade v2 cert to schema v1 while keeping v2 fields
		tampV1 := *c
		tampV1.Schema = "gnoprove/cert/v1"
		cpV1 := filepath.Join(dir, "tamp7a.json")
		rawV1, _ := json.MarshalIndent(tampV1, "", "  ")
		_ = os.WriteFile(cpV1, rawV1, 0o644)
		if rc := recheckCert(cpV1, gnoPath, "", false, true); rc == 0 {
			t.Errorf("recheckCert accepted v2->v1 schema downgrade carrying v2 fields")
		}

		// Tamper 7C: conflicting duplicate strict-ai flags
		tampDup := *c
		tampDup.Prover.Args = []string{"-excerpt=true", "-strict-ai=false", "-strict-ai=true"}
		cpDup := filepath.Join(dir, "tamp7c.json")
		rawDup, _ := json.MarshalIndent(tampDup, "", "  ")
		_ = os.WriteFile(cpDup, rawDup, 0o644)
		if rc := recheckCert(cpDup, gnoPath, "", false, true); rc == 0 {
			t.Errorf("recheckCert accepted conflicting duplicate -strict-ai flags")
		}
	})

	t.Run("H5_incremental_does_not_cache_siblings_when_pure_function_fails", func(t *testing.T) {
		vpr := `function BadPure(): Int
  ensures false
{ 0 }

method Good()
  ensures true
{
  var x: Int
  x := 1
}
`
		dir := t.TempDir()
		vp := filepath.Join(dir, "p.vpr")
		if err := os.WriteFile(vp, []byte(vpr), 0o644); err != nil {
			t.Fatal(err)
		}
		cacheDir := t.TempDir()
		t.Setenv("GNOPROVE_CACHE_DIR", cacheDir)
		origProver := runProver
		origNoCache := noCache
		noCache = false
		runProver = func(args []string) siliconResult {
			// Simulate Silicon failing on line 2 (BadPure's `ensures false`), NOT inside method Good!
			return siliconResult{
				code: 1,
				text: "Postcondition of BadPure might not hold. (p.vpr@2.3--2.16)\n",
			}
		}
		defer func() {
			runProver = origProver
			noCache = origNoCache
		}()
		_ = runBackendIncremental(vp, vpr, "")
		entries, _ := os.ReadDir(filepath.Join(cacheDir, "methods"))
		if len(entries) > 0 {
			t.Errorf("runBackendIncremental persisted %d method cache hit(s) despite non-method pure function failure", len(entries))
		}
	})
}
