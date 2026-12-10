package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestAssumeDeclPremiseName(t *testing.T) {
	cases := []struct {
		src  string
		want string
	}{
		{"assume func uint256.MulDiv(x *uint256.Uint, y *uint256.Uint, d *uint256.Uint) *uint256.Uint\n  ensures result != nil", "uint256_MulDiv"},
		{"assume func (z *uint256.Uint) Sub(x *uint256.Uint, y *uint256.Uint) *uint256.Uint\n  ensures result != nil", "uint256_Uint_Sub"},
		{"assume pure func (z *int256.Int) IsNeg() bool\n  ensures result == (ival(z) < 0)", "int256_Int_IsNeg"},
		{"assume func consts.Q96() *uint256.Uint\n  ensures uval(result) == 79228162514264337593543950336", "consts_Q96"},
	}
	for _, tc := range cases {
		if got := assumeDeclPremiseName(tc.src); got != tc.want {
			t.Errorf("assumeDeclPremiseName(%q) = %q, want %q", tc.src, got, tc.want)
		}
	}
}

func TestLeanManifestRejectsDisallowedAxiom(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "bad.json")
	m := leanManifest{
		Schema:    leanManifestSchema,
		Toolchain: "leanprover/lean4:v4.36.0",
		Axioms:    []string{"propext", "sorryAx"},
		Theorems: []leanTheoremEntry{
			{Premise: "strings_Contains", Theorem: "Foo.bar", ClauseHash: "sha256:deadbeef"},
		},
	}
	b, _ := json.Marshal(m)
	if err := os.WriteFile(path, b, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := loadLeanManifest(path); err == nil || !strings.Contains(err.Error(), "sorryAx") {
		t.Fatalf("expected disallowed axiom error for sorryAx, got %v", err)
	}
}

func TestLeanManifestDischargeAndStaleHashRejection(t *testing.T) {
	dir := t.TempDir()
	targetPath := filepath.Join(dir, "p.gno")
	specPath := filepath.Join(dir, "p.spec.gno")
	manifestPath := filepath.Join(dir, "manifest.json")

	targetSrc := `package p

import "strings"

func HasPrefixA(s string) bool {
	return strings.HasPrefix(s, "a")
}
`
	clause := `assume func strings.HasPrefix(s string, prefix string) bool
  ensures result == true || result == false`
	specSrc := "package p\n\n/*@\n" + clause + "\n@*/\n\n// @ ensures result == true || result == false\nfunc HasPrefixA(s string) bool\n"

	if err := os.WriteFile(targetPath, []byte(targetSrc), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(specPath, []byte(specSrc), 0644); err != nil {
		t.Fatal(err)
	}

	writeManifest := func(hash string) {
		m := leanManifest{
			Schema:    leanManifestSchema,
			Toolchain: "leanprover/lean4:v4.36.0",
			Axioms:    []string{"propext", "Classical.choice", "Quot.sound"},
			Theorems: []leanTheoremEntry{
				{
					Premise:    "strings_HasPrefix",
					Theorem:    "GnoLean.spec_strings_HasPrefix",
					SpecFile:   specPath,
					ClauseHash: hash,
				},
			},
		}
		b, _ := json.MarshalIndent(m, "", "  ")
		if err := os.WriteFile(manifestPath, b, 0644); err != nil {
			t.Fatal(err)
		}
		resetLeanManifestCache()
	}

	origSpec := sidecarSpecFlag
	origLean := leanManifestFlag
	sidecarSpecFlag = specPath
	leanManifestFlag = manifestPath
	defer func() {
		sidecarSpecFlag = origSpec
		leanManifestFlag = origLean
		resetLeanManifestCache()
	}()

	// 1. Matching clause hash promotes strings_HasPrefix to Lean-proved tier.
	writeManifest(leanClauseHash(clause))
	_, tr, err := translatePackage([]string{targetPath}, false)
	if err != nil {
		t.Fatalf("translatePackage failed: %v", err)
	}
	if !slices.Contains(tr.leanChecked, "strings_HasPrefix") {
		t.Fatalf("expected strings_HasPrefix in tr.leanChecked, got lean=%v premises=%v oracle=%v",
			tr.leanChecked, tr.premises, tr.oracleChecked)
	}
	line := runPremisesLine(tr)
	if !strings.Contains(line, "proved in Lean 4 (0 sorry, 0 extra axioms): strings_HasPrefix") {
		t.Errorf("unexpected PREMISES line: %s", line)
	}

	// 2. Stale/mismatched clause hash MUST NOT trust Lean badge.
	writeManifest("sha256:0000000000000000000000000000000000000000000000000000000000000000")
	_, tr2, err := translatePackage([]string{targetPath}, false)
	if err != nil {
		t.Fatalf("translatePackage failed: %v", err)
	}
	if slices.Contains(tr2.leanChecked, "strings_HasPrefix") {
		t.Fatalf("stale clause hash must not promote strings_HasPrefix to leanChecked")
	}
}

func TestNeedsReportFlagsLeanCandidateAndStubs(t *testing.T) {
	dir := t.TempDir()
	src := `package mathdemo

import "strings"

type Limb [4]uint64

func Good(x int) int {
	return x + 1
}

func BitIdx(u *Limb) uint64 {
	return u[0]
}

func UsesExternal(s string) string {
	return strings.Repeat(s, 2)
}
`
	p := filepath.Join(dir, "mathdemo.gno")
	if err := os.WriteFile(p, []byte(src), 0644); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	rc := runNeeds(p, false, &buf)
	if rc != 0 {
		t.Fatalf("runNeeds exited %d: %s", rc, buf.String())
	}
	out := buf.String()
	if !strings.Contains(out, "Viper+Z3 ready:") {
		t.Errorf("missing Viper+Z3 ready summary:\n%s", out)
	}
	if !strings.Contains(out, "[Lean 4 candidate]") {
		t.Errorf("expected fixed-size limb indexing refusal to be tagged [Lean 4 candidate]:\n%s", out)
	}
	if !strings.Contains(out, "strings_Repeat") {
		t.Errorf("expected unmodeled stub strings_Repeat in needs output:\n%s", out)
	}
}
