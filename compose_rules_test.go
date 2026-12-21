package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestParametricRuleAttachedToAllEntries(t *testing.T) {
	src := `package vault

// @ invariant totalSupply >= 0
// @ rule supply_monotonic: totalSupply >= old(totalSupply)

var totalSupply int64

// @ requires amt >= 0 && amt <= 1000 && totalSupply <= 1000000
func Mint(amt int64) {
	totalSupply += amt
}

func Total() int64 {
	return totalSupply
}

func helperNoRule() {}
`
	vpr, errs := translateSrc(t, src)
	if len(errs) > 0 {
		t.Fatalf("unexpected translator errors: %v", errs)
	}
	// Both exported entries (Mint and Total) must receive the parametric rule ensures.
	if strings.Count(vpr, "globals().glob_totalSupply >= old(globals().glob_totalSupply)") < 2 {
		t.Fatalf("expected parametric rule postcondition on both Mint and Total:\n%s", vpr)
	}
	// Unexported helper must NOT receive the exported-entry rule.
	idx := strings.Index(vpr, "method helperNoRule(")
	if idx < 0 {
		t.Fatalf("missing helperNoRule in vpr:\n%s", vpr)
	}
	end := strings.Index(vpr[idx:], "{")
	if end > 0 && strings.Contains(vpr[idx:idx+end], "old(globals().glob_totalSupply)") {
		t.Fatalf("unexported helperNoRule should not get parametric entry rule:\n%s", vpr[idx:idx+end])
	}
}

func TestParametricRuleSidecarAndCurSoundness(t *testing.T) {
	dir := t.TempDir()
	gnoPath := filepath.Join(dir, "own.gno")
	specPath := filepath.Join(dir, "own.spec.gno")

	// Backdoor writes `owner` without a `cur realm` parameter while the rule names `cur`:
	// MUST be refused so a non-crossing entry cannot silently bypass an auth rule.
	badSrc := `package own

var owner string

func GetOwner() string { return owner }

func Backdoor(next string) { owner = next }
`
	specSrc := `package own

// @ rule only_owner_changes: owner != old(owner) ==> cur.Previous().Address().String() == old(owner)
`
	if err := os.WriteFile(gnoPath, []byte(badSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(specPath, []byte(specSrc), 0o644); err != nil {
		t.Fatal(err)
	}

	origSpec := sidecarSpecFlag
	sidecarSpecFlag = specPath
	defer func() { sidecarSpecFlag = origSpec }()

	_, tr, err := translatePackage([]string{gnoPath}, false)
	if err != nil {
		t.Fatalf("translatePackage: %v", err)
	}
	joined := strings.Join(tr.refusals(), "\n")
	if !strings.Contains(joined, "rule only_owner_changes names cur, but non-crossing entry Backdoor writes owner") {
		t.Fatalf("expected cur-bypass refusal on Backdoor, got refusals:\n%s", joined)
	}
	// A non-writing view (GetOwner) must NOT be refused.
	if strings.Contains(joined, "GetOwner") {
		t.Fatalf("read-only GetOwner should not be refused by cur-referencing rule:\n%s", joined)
	}
}

func TestEmitVerifiedSpecAndToposort(t *testing.T) {
	dir := t.TempDir()
	src := `package mathlib

type Box struct {
	V int64
}

var secret int64

// @ requires x >= 0
// @ requires secret >= 0
// @ ensures  result == x + 1
func Inc(x int64) int64 {
	return x + 1
}

// @ requires b != nil && reads(b.V)
// @ ensures  reads(b.V) && result == b.V
func (b *Box) Val() int64 {
	return b.V
}

func internal() int64 { return 0 }
`
	p := filepath.Join(dir, "mathlib.gno")
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := emitVerifiedSpec(dir, nil)
	if err != nil {
		t.Fatalf("emitVerifiedSpec: %v", err)
	}
	if !strings.Contains(out, "assume func mathlib.Inc(x int64) int64") {
		t.Fatalf("missing exported function signature:\n%s", out)
	}
	if !strings.Contains(out, "assume func (b *mathlib.Box) Val() int64") {
		t.Fatalf("missing exported method signature with qualified type:\n%s", out)
	}
	if strings.Contains(out, "secret") {
		t.Fatalf("package-private variable clause must be omitted from exported spec:\n%s", out)
	}
	if strings.Contains(out, "internal") {
		t.Fatalf("unexported function must not be exported:\n%s", out)
	}

	// Test toposort ordering, missing dep error, and cycle error.
	ordered, err := toposortTargets([]resolvedTarget{
		{Name: "app", DependsOn: []string{"vault"}},
		{Name: "vault", ExportSpec: "vault/api"},
	})
	if err != nil {
		t.Fatalf("toposortTargets: %v", err)
	}
	if ordered[0].Name != "vault" || ordered[1].Name != "app" {
		t.Fatalf("got order [%s, %s], want [vault, app]", ordered[0].Name, ordered[1].Name)
	}
	if _, err := toposortTargets([]resolvedTarget{
		{Name: "a", DependsOn: []string{"b"}},
		{Name: "b", DependsOn: []string{"a"}},
	}); err == nil || !strings.Contains(err.Error(), "circular") {
		t.Fatalf("expected circular dependency error, got %v", err)
	}
	if _, err := toposortTargets([]resolvedTarget{
		{Name: "a", DependsOn: []string{"missing"}},
	}); err == nil || !strings.Contains(err.Error(), "unknown target") {
		t.Fatalf("expected unknown target error, got %v", err)
	}
}

func TestConfigCompositionalDependsOn(t *testing.T) {
	dir := t.TempDir()
	libPath := filepath.Join(dir, "lib.gno")
	appPath := filepath.Join(dir, "app.gno")
	cfgPath := filepath.Join(dir, "gnoprove.toml")

	libSrc := `package lib

// @ requires x >= 0
// @ ensures  result >= 0
func Id(x int) int { return x }
`
	appSrc := `package app

// @ requires y >= 0
// @ ensures  result >= 0
func Use(y int) int { return y }
`
	tomlSrc := `[defaults]
verify = true
vacuity = true

[[target]]
name = "app"
path = "app.gno"
depends_on = ["lib"]

[[target]]
name = "lib"
path = "lib.gno"
export_spec = "local/lib"
`
	for path, body := range map[string]string{libPath: libSrc, appPath: appSrc, cfgPath: tomlSrc} {
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// Case 1: lib fails -> app MUST be blocked (never run against unverified contracts).
	oldRunner := runProver
	oldNoCache := noCache
	noCache = true
	var calls atomic.Int32
	runProver = func([]string) siliconResult {
		calls.Add(1)
		return siliconResult{text: "Silicon found 1 error:\n  [0] Postcondition might not hold.\n", code: 1}
	}
	defer func() {
		runProver = oldRunner
		noCache = oldNoCache
	}()

	var out1, err1 bytes.Buffer
	rc := runConfig(cfgPath, targetOptions{}, "", "", true, false, "", &out1, &err1)
	if rc == 0 {
		t.Fatalf("expected non-zero exit when dependency fails")
	}
	if calls.Load() == 0 {
		t.Fatalf("expected prover invoked for lib, got 0")
	}
	var rep1 configJSONReport
	if err := json.Unmarshal(out1.Bytes(), &rep1); err != nil {
		t.Fatalf("json decode: %v\n%s", err, out1.String())
	}
	if len(rep1.Targets) != 2 || rep1.Targets[0].Name != "lib" || rep1.Targets[1].Report.Verdict != "blocked" {
		t.Fatalf("expected lib first and app blocked, got %+v", rep1.Targets)
	}

	// Case 2: lib passes -> export_spec written and app runs cleanly.
	calls.Store(0)
	runProver = func(args []string) siliconResult {
		calls.Add(1)
		hostDir := ""
		for _, a := range args {
			if before, ok := strings.CutSuffix(a, ":/work"); ok {
				hostDir = before
			}
		}
		for _, a := range args {
			if strings.Contains(a, ".vac.") || strings.Contains(a, ".body.") {
				base := filepath.Base(a)
				hostPath := a
				if hostDir != "" {
					hostPath = filepath.Join(hostDir, base)
				}
				var b strings.Builder
				idx := 0
				if raw, err := os.ReadFile(hostPath); err == nil {
					for ln, line := range strings.Split(string(raw), "\n") {
						if strings.Contains(line, "assert false") {
							fmt.Fprintf(&b, "  [%d] Assert might fail. Assertion false might not hold. (%s@%d.3--%d.15)\n",
								idx, base, ln+1, ln+1)
							idx++
						}
					}
				}
				return siliconResult{text: fmt.Sprintf("Silicon found %d errors.\n%s", idx, b.String()), code: 1}
			}
		}
		return siliconResult{text: "Silicon finished verification successfully.\n", code: 0}
	}
	var out2, err2 bytes.Buffer
	rc2 := runConfig(cfgPath, targetOptions{}, "", "", true, false, "", &out2, &err2)
	if rc2 != 0 {
		t.Fatalf("expected exit 0 when lib and app pass, got %d (stdout=%s stderr=%s)", rc2, out2.String(), err2.String())
	}
	if calls.Load() < 2 {
		t.Fatalf("expected prover invoked for both lib and app, got %d", calls.Load())
	}
}

func TestParametricRuleLiveSilicon(t *testing.T) {
	requireProver(t)

	// Good vault: every exported entry preserves supply_monotonic.
	good := `package vault

// @ invariant totalSupply >= 0
// @ rule supply_monotonic: totalSupply >= old(totalSupply)

var totalSupply int64

// @ requires amt >= 0 && amt <= 1000 && totalSupply <= 1000000
func Mint(amt int64) {
	totalSupply += amt
}

func Total() int64 {
	return totalSupply
}
`
	// Bad vault: Burn breaks supply_monotonic (even though Burn has NO contract of its own!).
	bad := `package vault

// @ invariant totalSupply >= 0
// @ rule supply_monotonic: totalSupply >= old(totalSupply)

var totalSupply int64

// @ requires amt >= 0 && amt <= 1000 && totalSupply <= 1000000
func Mint(amt int64) {
	totalSupply += amt
}

// @ requires amt > 0 && amt <= totalSupply
func Burn(amt int64) {
	totalSupply -= amt
}
`
	runOne := func(src string) siliconResult {
		dir := t.TempDir()
		p := filepath.Join(dir, "vault.gno")
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{p}, false)
		if err != nil || len(tr.refusals()) > 0 {
			t.Fatalf("translate failed: err=%v refusals=%v", err, tr.refusals())
		}
		vp := filepath.Join(dir, "vault.vpr")
		if err := os.WriteFile(vp, []byte(vpr), 0o644); err != nil {
			t.Fatal(err)
		}
		return backendRun(vp, "")
	}

	if res := runOne(good); res.code != 0 || !strings.Contains(res.text, "successfully") {
		t.Fatalf("good vault should verify under parametric rule:\n%s", res.text)
	}
	if res := runOne(bad); res.code == 0 || strings.Contains(res.text, "successfully") {
		t.Fatalf("bad vault with Burn violating supply_monotonic MUST be rejected:\n%s", res.text)
	}
}
