package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseProjectConfig(t *testing.T) {
	tomlSrc := `
# Sample multi-realm config
[defaults]
verify = true
vacuity = true
strict_ai = true
check_overflow = true
auto_fold = true

[[target]]
name = "grant-vesting"
path = "examples/ai-workflow/grant_vesting/vesting.gno"
spec = "examples/ai-workflow/grant_vesting/specs/vesting.spec.gno" # inline comment

[[target]]
name = "multi-spec"
path = "r/demo/counter/counter.gno"
spec = ["specs/base.spec.gno", "specs/extra.spec.gno"]
strict_ai = false
auto_frame = true
allow_fail = true
`
	cfg, err := parseProjectConfig(tomlSrc, "gnoprove.toml")
	if err != nil {
		t.Fatalf("parseProjectConfig: %v", err)
	}
	if len(cfg.Targets) != 2 {
		t.Fatalf("want 2 targets, got %d", len(cfg.Targets))
	}

	bFalse := false
	resolved := resolveConfigTargets(cfg, filepath.Join("repo", "gnoprove.toml"), targetOptions{Warm: &bFalse})
	t0 := resolved[0]
	if t0.Name != "grant-vesting" || !t0.StrictAI || !t0.CheckOverflow || t0.AutoFrame || t0.AllowFail {
		t.Fatalf("unexpected target 0: %+v", t0)
	}
	if want := filepath.Join("repo", "examples/ai-workflow/grant_vesting/vesting.gno"); t0.Path != want {
		t.Errorf("target 0 path = %q, want %q", t0.Path, want)
	}
	if len(t0.Specs) != 1 || t0.Specs[0] != filepath.Join("repo", "examples/ai-workflow/grant_vesting/specs/vesting.spec.gno") {
		t.Errorf("target 0 specs = %v", t0.Specs)
	}

	t1 := resolved[1]
	if t1.StrictAI {
		t.Errorf("target 1 should override strict_ai=false")
	}
	if !t1.AutoFrame || !t1.AllowFail {
		t.Errorf("target 1 should set auto_frame=true and allow_fail=true: %+v", t1)
	}
	if len(t1.Specs) != 2 {
		t.Errorf("target 1 should have 2 specs, got %v", t1.Specs)
	}
}

func TestParseProjectConfigErrors(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want string
	}{
		{"unknown key", "[defaults]\ncheck_overflw = true\n[[target]]\npath = \"a.gno\"\n", "unknown option"},
		{"missing path", "[[target]]\nname = \"x\"\n", "missing required `path`"},
		{"no targets", "[defaults]\nverify = true\n", "no [[target]]"},
		{"bad section", "[other]\nverify = true\n", "unsupported section"},
		{"bad bool", "[defaults]\nverify = yes\n[[target]]\npath = \"a.gno\"\n", "expected true or false"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := parseProjectConfig(tc.src, "gnoprove.toml")
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected error containing %q, got %v", tc.want, err)
			}
		})
	}
}

func TestRunConfigMultiTargetAndMergedSARIF(t *testing.T) {
	tmp := t.TempDir()

	// Target 1: valid clean realm + sidecar spec (translation only, verify=false).
	okPath := filepath.Join(tmp, "ok.gno")
	okSpec := filepath.Join(tmp, "ok.spec.gno")
	if err := os.WriteFile(okPath, []byte("package ok\n\nfunc Add(a, b int64) int64 {\n\treturn a + b\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(okSpec, []byte("package ok\n\n// @ requires a >= 0 && b >= 0 && a <= 100 && b <= 100\n// @ ensures result == a + b\nfunc Add(a, b int64) int64\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Target 2: triggers -strict-ai violation (body assume), marked allow_fail = true first.
	badPath := filepath.Join(tmp, "bad.gno")
	if err := os.WriteFile(badPath, []byte("package bad\n\nfunc Cheat(x int64) int64 {\n\t// @ assume x > 0\n\treturn x\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfgPath := filepath.Join(tmp, "gnoprove.toml")
	cfgText := `
[defaults]
verify = false
vacuity = false
strict_ai = true
check_overflow = true

[[target]]
name = "ok-pkg"
path = "ok.gno"
spec = "ok.spec.gno"

[[target]]
name = "advisory-bad"
path = "bad.gno"
allow_fail = true
`
	if err := os.WriteFile(cfgPath, []byte(cfgText), 0o644); err != nil {
		t.Fatal(err)
	}

	// 1. Merged SARIF mode: exit 0 because target 2 has allow_fail = true,
	//    but SARIF still contains the strict_ai finding from bad.gno.
	var sarifOut, sarifErr bytes.Buffer
	rc := runConfig(cfgPath, targetOptions{}, "", "", false, true, "", &sarifOut, &sarifErr)
	if rc != 0 {
		t.Fatalf("expected exit 0 with allow_fail=true, got %d (stderr=%s)", rc, sarifErr.String())
	}
	var slog sarifLog
	if err := json.Unmarshal(sarifOut.Bytes(), &slog); err != nil {
		t.Fatalf("invalid SARIF JSON: %v\n%s", err, sarifOut.String())
	}
	if slog.Version != "2.1.0" || len(slog.Runs) != 1 {
		t.Fatalf("unexpected SARIF envelope: version=%q runs=%d", slog.Version, len(slog.Runs))
	}
	if len(slog.Runs[0].Results) == 0 {
		t.Fatalf("expected strict-ai diagnostic in merged SARIF, got 0 results")
	}

	// 2. JSON suite mode with strict failure (allow_fail = false): exit 1.
	cfgStrict := strings.Replace(cfgText, "allow_fail = true", "allow_fail = false", 1)
	if err := os.WriteFile(cfgPath, []byte(cfgStrict), 0o644); err != nil {
		t.Fatal(err)
	}
	var jsonOut, jsonErr bytes.Buffer
	rc2 := runConfig(cfgPath, targetOptions{}, "", "", true, false, "", &jsonOut, &jsonErr)
	if rc2 == 0 {
		t.Fatalf("expected non-zero exit when required target fails strict_ai")
	}
	var suite configJSONReport
	if err := json.Unmarshal(jsonOut.Bytes(), &suite); err != nil {
		t.Fatalf("invalid suite JSON: %v\n%s", err, jsonOut.String())
	}
	if suite.Passed != 1 || suite.Failed != 1 || suite.Verdict != "failed" {
		t.Fatalf("unexpected suite counts: passed=%d failed=%d verdict=%q", suite.Passed, suite.Failed, suite.Verdict)
	}
}
