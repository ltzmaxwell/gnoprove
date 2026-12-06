package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInitSpecGrantVesting(t *testing.T) {
	input := filepath.Join("examples", "ai-workflow", "grant_vesting", "vesting.gno")
	var buf bytes.Buffer
	if err := generateSidecarSpec(input, "specs/vesting.spec.gno", &buf); err != nil {
		t.Fatalf("generateSidecarSpec: %v", err)
	}
	out := buf.String()

	for _, want := range []string{
		"package grant_vesting",
		"// // @ invariant totalGrant >= 0",
		"// // @ invariant claimed >= 0",
		"func InitGrant(_ realm, amount, start, end, rate int64)",
		"func VestedAt(height int64) int64",
		"func Claim(_ realm, height int64) int64",
		"func Revoke(_ realm, height int64) int64",
		"func Remaining() int64",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("generated spec missing %q\n--- output ---\n%s", want, out)
		}
	}

	// Verify the generated file parses cleanly with parseSidecarFile right out of the box.
	tmp := t.TempDir()
	specPath := filepath.Join(tmp, "vesting.spec.gno")
	if err := os.WriteFile(specPath, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	ps, err := parseSidecarFile(specPath)
	if err != nil {
		t.Fatalf("parseSidecarFile failed on generated spec: %v", err)
	}
	if len(ps.invariants) != 0 || len(ps.funcs) != 0 {
		t.Errorf("fresh skeleton should have 0 active rules before uncommenting, got inv=%d funcs=%d", len(ps.invariants), len(ps.funcs))
	}

	// Verify uncommenting a rule attaches cleanly to the real vesting.gno via -spec.
	activated := strings.Replace(out, "// // @ ensures  result >= 0\nfunc Remaining() int64", "// @ ensures result >= 0\nfunc Remaining() int64", 1)
	if activated == out {
		t.Fatal("failed to uncomment Remaining ensures in generated spec")
	}
	if err := os.WriteFile(specPath, []byte(activated), 0o644); err != nil {
		t.Fatal(err)
	}
	ps2, err := parseSidecarFile(specPath)
	if err != nil {
		t.Fatalf("parseSidecarFile on activated spec: %v", err)
	}
	if len(ps2.funcs["Remaining"]) != 1 {
		t.Fatalf("expected 1 attached clause on Remaining, got %v", ps2.funcs["Remaining"])
	}
}

func TestInitSpecMethodsAndWriteOut(t *testing.T) {
	tmp := t.TempDir()
	srcPath := filepath.Join(tmp, "vault.gno")
	src := `package vault

var total int64

type Vault struct {
	bal int64
}

func init() {}

func (v *Vault) Deposit(amt int64) int64 {
	v.bal += amt
	total += amt
	return v.bal
}
`
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	outPath := filepath.Join(tmp, "specs", "vault.spec.gno")
	var stdout bytes.Buffer
	if err := runInitSpec(srcPath, outPath, &stdout); err != nil {
		t.Fatalf("runInitSpec: %v", err)
	}
	if !strings.Contains(stdout.String(), outPath) {
		t.Errorf("expected stdout to report written path, got %q", stdout.String())
	}

	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	s := string(raw)
	if strings.Contains(s, "func init()") {
		t.Errorf("init() should be skipped in generated spec:\n%s", s)
	}
	if !strings.Contains(s, "func (v *Vault) Deposit(amt int64) int64") {
		t.Errorf("missing method stub:\n%s", s)
	}

	// Activate method contract and confirm parseSidecarFile keys it as Vault_Deposit.
	act := strings.Replace(s, "// // @ requires amt >= 0", "// @ requires amt >= 0", 1)
	if err := os.WriteFile(outPath, []byte(act), 0o644); err != nil {
		t.Fatal(err)
	}
	ps, err := parseSidecarFile(outPath)
	if err != nil {
		t.Fatalf("parseSidecarFile: %v", err)
	}
	if len(ps.funcs["Vault_Deposit"]) != 1 {
		t.Fatalf("expected Vault_Deposit contract, got %v", ps.funcs)
	}
}
