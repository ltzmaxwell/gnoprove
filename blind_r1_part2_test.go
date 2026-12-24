package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBlindR1_A6_VacuityOpaquePredAndGhostPure(t *testing.T) {
	t.Run("unsatisfiable_predicate_probed_and_listed_in_requires", func(t *testing.T) {
		src := `package p
/*@
predicate Impossible() { false }
@*/

// @ requires Impossible()
// @ ensures  Impossible() && (unfolding Impossible() in result == 999)
func ReturnZero() int {
	return 0
}
`
		dir := t.TempDir()
		p := filepath.Join(dir, "main.gno")
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatal(err)
		}
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		ptext, probes := vacuityProbe(vpr, tr.pureEmitted())
		foundPredProbe := false
		for _, pr := range probes {
			if strings.Contains(pr.name, "Impossible") {
				foundPredProbe = true
			}
		}
		if !foundPredProbe || !strings.Contains(ptext, "unfold acc(Impossible()") {
			t.Errorf("expected vacuityProbe to probe bodied predicate Impossible via unfold, probes=%v", probes)
		}
		reqs := tr.entryRequires([]string{p}, vpr)
		foundReq := false
		for _, r := range reqs {
			if r.Func == "ReturnZero" && strings.Contains(r.Clause, "Impossible()") {
				foundReq = true
			}
		}
		if !foundReq {
			t.Errorf("expected non-permission predicate Impossible() in entryRequires, got %v", reqs)
		}
	})

	t.Run("bodied_ghost_pure_func_with_requires_false_probed", func(t *testing.T) {
		src := `package p
/*@
pure func bad(x int) bool
  requires false
{ true }
@*/

// @ ensures result == 0
func ReturnZero() int { return 0 }
`
		dir := t.TempDir()
		p := filepath.Join(dir, "main.gno")
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatal(err)
		}
		_, probes := vacuityProbe(vpr, tr.pureEmitted())
		foundBad := false
		for _, pr := range probes {
			if pr.name == "bad" {
				foundBad = true
			}
		}
		if !foundBad {
			t.Errorf("expected bodied ghost pure func `bad` in vacuity probes, got %v (pureEmitted=%v)", probes, tr.pureEmitted())
		}
	})
}

func TestBlindR1_A7_CertRecheckTampering(t *testing.T) {
	t.Run("valueless_check_overflow_arg_not_eaten", func(t *testing.T) {
		args := []string{"-check-overflow", "-vacuity=true", "-cert=out.json"}
		if v, ok := certArgValue(args, "check-overflow"); !ok || v != "true" {
			t.Errorf("certArgValue(-check-overflow) = (%q, %v), want (\"true\", true)", v, ok)
		}
	})

	t.Run("recheck_rejects_omitted_requires_and_forged_metadata", func(t *testing.T) {
		dir := t.TempDir()
		src := "package p\n// @ requires x == 0\n// @ ensures result == 0\nfunc F(x int) int { return x }\n"
		p := filepath.Join(dir, "a.gno")
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{p}, false)
		if err != nil {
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

		vprPath := filepath.Join(dir, "a.vpr")
		_ = os.WriteFile(vprPath, []byte(vpr), 0o644)
		c := emitCert("silicon", p, vprPath, "", "gno.land/r/test/p", false, false, []string{p}, tr, vpr, []string{"-vacuity=true"})
		if len(c.Result.Requires) == 0 {
			t.Fatalf("expected non-empty requires in cert")
		}
		// Tamper 1: delete requires from v2 cert JSON.
		raw, _ := json.Marshal(c)
		var m map[string]any
		_ = json.Unmarshal(raw, &m)
		resMap := m["result"].(map[string]any)
		delete(resMap, "requires")
		tamp1, _ := json.Marshal(m)
		cp1 := filepath.Join(dir, "tamp_req.json")
		_ = os.WriteFile(cp1, tamp1, 0o644)
		if rc := recheckCert(cp1, p, "", false, true); rc == 0 {
			t.Errorf("recheckCert accepted v2 cert with deleted `requires` field")
		}

		// Tamper 2: forge result.summary and package.coverage.
		c2 := c
		c2.Result.Summary = "forged summary"
		b2, _ := json.Marshal(c2)
		cp2 := filepath.Join(dir, "tamp_sum.json")
		_ = os.WriteFile(cp2, b2, 0o644)
		if rc := recheckCert(cp2, p, "", false, true); rc == 0 {
			t.Errorf("recheckCert accepted v2 cert with forged `result.summary`")
		}
	})

	t.Run("recheck_rejects_v1_downgrade_with_wiped_premises_or_strict_ai", func(t *testing.T) {
		dir := t.TempDir()
		src := "package p\n// @ ensures result == 1\nfunc Cheat(x int) int {\n\t// @ assume x == 1\n\treturn x\n}\n"
		p := filepath.Join(dir, "c.gno")
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatal(err)
		}
		origProver := runProver
		origNoCache := noCache
		noCache = true
		runProver = func(args []string) siliconResult { return mockPassingProver(args) }
		defer func() {
			runProver = origProver
			noCache = origNoCache
		}()
		vprPath := filepath.Join(dir, "c.vpr")
		_ = os.WriteFile(vprPath, []byte(vpr), 0o644)
		c := emitCert("silicon", p, vprPath, "", "gno.land/r/test/p", false, false, []string{p}, tr, vpr, []string{"-vacuity=true", "-strict-ai=true"})
		c.Schema = "gnoprove/cert/v1"
		c.Result.Premises = nil
		b, _ := json.Marshal(c)
		cp := filepath.Join(dir, "v1_downgrade.json")
		_ = os.WriteFile(cp, b, 0o644)
		if rc := recheckCert(cp, p, "", false, true); rc == 0 {
			t.Errorf("recheckCert accepted v1-downgraded cert with wiped premises and -strict-ai=true")
		}
	})

	t.Run("recheck_rejects_deleted_speclibHash_on_relative_speclib", func(t *testing.T) {
		dir := t.TempDir()
		origWD, _ := os.Getwd()
		if err := os.Chdir(dir); err != nil {
			t.Fatal(err)
		}
		defer os.Chdir(origWD)

		_ = os.MkdirAll("lib", 0o755)
		_ = os.WriteFile("lib/m.spec", []byte("predicate P()\n"), 0o644)
		_ = os.WriteFile("a.gno", []byte("package p\n// @ use \"m\"\n// @ ensures result == 1\nfunc F() int { return 1 }\n"), 0o644)

		prevLib := userSpeclib
		userSpeclib = "lib"
		defer func() { userSpeclib = prevLib }()
		vpr, tr, err := translatePackage([]string{"a.gno"}, false)
		if err != nil {
			t.Fatal(err)
		}
		origProver := runProver
		origNoCache := noCache
		noCache = true
		runProver = func(args []string) siliconResult { return mockPassingProver(args) }
		defer func() {
			runProver = origProver
			noCache = origNoCache
		}()
		_ = os.WriteFile("a.vpr", []byte(vpr), 0o644)
		c := emitCert("silicon", "a.gno", "a.vpr", "", "gno.land/r/test/p", false, false, []string{"a.gno"}, tr, vpr, []string{"-speclib=lib", "-vacuity=true"})
		c.Package.SpeclibHash = ""
		b, _ := json.Marshal(c)
		_ = os.WriteFile("tamp_lib.json", b, 0o644)
		// Modify speclib after cert creation!
		_ = os.WriteFile("lib/m.spec", []byte("predicate P() { false }\n"), 0o644)
		userSpeclib = ""
		if rc := recheckCert("tamp_lib.json", "a.gno", "", false, true); rc == 0 {
			t.Errorf("recheckCert accepted v2 cert with deleted speclibHash after lib/m.spec was mutated")
		}
	})
}

func TestBlindR1_A8_D6_D7_ConfigComposeAndExperimental(t *testing.T) {
	t.Run("emit_spec_does_not_keep_ensures_when_requires_dropped", func(t *testing.T) {
		dir := t.TempDir()
		src := `package up
var authorized bool

// @ requires authorized
// @ ensures  result == 999
func Secret() int {
	if authorized { return 999 }
	return 0
}
`
		if err := os.WriteFile(filepath.Join(dir, "up.gno"), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		out, err := emitVerifiedSpec(dir, nil)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(out, "result == 999") {
			t.Errorf("emitVerifiedSpec kept `ensures result == 999` after dropping `requires authorized`:\n%s", out)
		}
	})

	t.Run("config_export_spec_rejects_safety_and_path_traversal", func(t *testing.T) {
		dir := t.TempDir()
		_ = os.WriteFile(filepath.Join(dir, "a.gno"), []byte("package a\n// @ ensures result == 999\nfunc F() int { return 0 }\n"), 0o644)

		origProver := runProver
		origNoCache := noCache
		noCache = true
		runProver = func(args []string) siliconResult { return mockPassingProver(args) }
		defer func() {
			runProver = origProver
			noCache = origNoCache
		}()

		// 1. Path traversal in export_spec must fail.
		travCfg := filepath.Join(dir, "trav.toml")
		_ = os.WriteFile(travCfg, []byte("[[target]]\nname = \"a\"\npath = \"a.gno\"\nverify = true\nvacuity = true\nexport_spec = \"../../pwned\"\n"), 0o644)
		var outB, errB bytes.Buffer
		if rc := runConfig(travCfg, targetOptions{}, "", "", false, false, "", &outB, &errB); rc == 0 {
			t.Errorf("runConfig allowed path traversal in export_spec: stdout=%s stderr=%s", outB.String(), errB.String())
		}

		// 2. export_spec on safety=true target must fail (cannot export unverified contracts).
		safeCfg := filepath.Join(dir, "safe.toml")
		_ = os.WriteFile(safeCfg, []byte("[[target]]\nname = \"a\"\npath = \"a.gno\"\nverify = true\nvacuity = true\nsafety = true\nexport_spec = \"local/a\"\n"), 0o644)
		outB.Reset()
		errB.Reset()
		if rc := runConfig(safeCfg, targetOptions{}, "", "", false, false, "", &outB, &errB); rc == 0 {
			t.Errorf("runConfig exported unverified contracts from safety=true target: stdout=%s stderr=%s", outB.String(), errB.String())
		}
	})
}

func TestBlindR1_A9_D5_PremisesContractAndSidecar(t *testing.T) {
	t.Run("contract_calling_bodiless_pure_func_records_premise", func(t *testing.T) {
		src := `package p
/*@
pure func secret(x int) bool
  ensures result && x == 999
@*/
/*@
contract Cb(x int)
  ensures secret(x)
@*/

// @ requires cb is Cb
// @ ensures  result == 999
func Use(x int, cb func(int)) int {
	cb(x)
	return x
}
`
		_, tr, _ := translateCheckStrictAI(t, src, "", nil)
		found := false
		for _, pr := range tr.premises {
			if strings.Contains(pr, "secret") {
				found = true
			}
		}
		if !found {
			t.Errorf("expected bodiless pure func `secret` called in contract Cb on PREMISES, got %v", tr.premises)
		}
	})

	t.Run("sidecar_requires_listed_and_nopanic_honored", func(t *testing.T) {
		src := `package p
func Div(a, b int) int { return a / b }
`
		sidecar := `package p
// @ requires b != 0
// @ ensures  result == a / b
// @ nopanic
func Div(a, b int) int
`
		dir := t.TempDir()
		p := filepath.Join(dir, "a.gno")
		sp := filepath.Join(dir, "a.spec.gno")
		_ = os.WriteFile(p, []byte(src), 0o644)
		_ = os.WriteFile(sp, []byte(sidecar), 0o644)
		prev := sidecarSpecFlag
		sidecarSpecFlag = sp
		defer func() { sidecarSpecFlag = prev }()

		vpr, tr, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatal(err)
		}
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		if !tr.nopanic["Div"] {
			t.Errorf("sidecar // @ nopanic was dropped (tr.nopanic=%v)", tr.nopanic)
		}
		reqs := tr.entryRequires([]string{p}, vpr)
		foundReq := false
		for _, r := range reqs {
			if r.Func == "Div" && strings.Contains(r.Clause, "b != 0") {
				foundReq = true
			}
		}
		if !foundReq {
			t.Errorf("sidecar requires `b != 0` missing from entryRequires: %v", reqs)
		}
	})

	t.Run("sidecar_mismatched_param_name_refused", func(t *testing.T) {
		src := `package p
var secret int
func Check(x int) int { return x }
`
		sidecar := `package p
// @ requires secret == 7
// @ ensures  result == 7
func Check(secret int) int
`
		_, tr, _ := translateCheckStrictAI(t, src, sidecar, nil)
		if len(tr.refusals()) == 0 {
			t.Errorf("expected refusal when sidecar param name `secret` mismatches source param `x`")
		}
	})
}

func TestBlindR1_M1_VacuousNopanicIfNonZeroExit(t *testing.T) {
	tr := &translator{
		gnoNames:    map[string]string{"F": "F"},
		nopanicCond: map[string]string{"F": "false"},
	}
	prev := vacuityOut
	var buf bytes.Buffer
	vacuityOut = &buf
	defer func() { vacuityOut = prev }()
	if rc := reportNopanicIf(tr, []string{"F"}, 1, ""); rc == 0 {
		t.Errorf("expected non-zero exit code for vacuous nopanic if, got 0 (out=%q)", buf.String())
	}
}

// mockPassingProver simulates Silicon passing regular verification and failing
// `assert false` in vacuity probes (.vac. / .body.).
func mockPassingProver(args []string) siliconResult {
	hostDir := ""
	for _, a := range args {
		if before, ok := strings.CutSuffix(a, ":/work"); ok {
			hostDir = before
		}
	}
	for _, a := range args {
		if strings.Contains(a, ".vac.") || strings.Contains(a, ".body.") {
			hostPath := a
			if hostDir != "" {
				hostPath = filepath.Join(hostDir, filepath.Base(a))
			}
			var b strings.Builder
			idx := 0
			if raw, err := os.ReadFile(hostPath); err == nil {
				for ln, line := range strings.Split(string(raw), "\n") {
					if strings.Contains(line, "assert false") {
						b.WriteString("  [")
						b.WriteString(string(rune('0' + idx)))
						b.WriteString("] Assert might fail. Assertion false might not hold. (")
						b.WriteString(filepath.Base(hostPath))
						b.WriteString("@")
						b.WriteString(itoa(ln + 1))
						b.WriteString(".3--")
						b.WriteString(itoa(ln + 1))
						b.WriteString(".15)\n")
						idx++
					}
				}
			}
			return siliconResult{text: "Silicon found errors:\n" + b.String(), code: 1}
		}
	}
	return siliconResult{text: "Silicon finished verification successfully in 0.01s.\n", code: 0}
}
