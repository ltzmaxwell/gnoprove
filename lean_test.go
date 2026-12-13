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
			{
				Premise:       "strings_Contains",
				Theorem:       "Foo.bar",
				ProofLevel:    leanProofLevelLimb,
				LeanFile:      "Foo.lean",
				LeanFileHash:  "sha256:deadbeef",
				StatementHash: "sha256:deadbeef",
				ClauseHash:    "sha256:deadbeef",
			},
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

func TestLeanManifestRejectsFabricatedTheoremAndModifiedLeanFile(t *testing.T) {
	dir := t.TempDir()
	leanSrc := "namespace GnoLean\ntheorem real_thm : True := trivial\nend GnoLean\n"
	leanFile := filepath.Join(dir, "Sample.lean")
	if err := os.WriteFile(leanFile, []byte(leanSrc), 0644); err != nil {
		t.Fatal(err)
	}
	goodHash := sha256Hex([]byte(leanSrc))
	writeLeanTable(t, dir, "strings_HasPrefix", "GnoLean.real_thm", leanProofLevelLimb, leanFile)

	writeM := func(name, thm, fileHash string) string {
		p := filepath.Join(dir, name)
		m := leanManifest{
			Schema:    leanManifestSchema,
			Toolchain: "leanprover/lean4:v4.36.0",
			Axioms:    []string{"propext", "Classical.choice", "Quot.sound"},
			Theorems: []leanTheoremEntry{
				{
					Premise:       "strings_HasPrefix",
					Theorem:       thm,
					ProofLevel:    leanProofLevelLimb,
					LeanFile:      leanFile,
					LeanFileHash:  fileHash,
					StatementHash: sha256Hex([]byte("True")),
					ClauseHash:    "sha256:0000",
				},
			},
		}
		b, _ := json.Marshal(m)
		if err := os.WriteFile(p, b, 0644); err != nil {
			t.Fatal(err)
		}
		return p
	}

	// 1. Valid theorem + hash loads cleanly.
	if _, err := loadLeanManifest(writeM("ok.json", "GnoLean.real_thm", goodHash)); err != nil {
		t.Fatalf("valid manifest failed to load: %v", err)
	}

	// 2. Fabricated theorem name MUST be rejected even if hashes match.
	badThm := writeM("bad_thm.json", "GnoLean.no_such_theorem_exists", goodHash)
	if _, err := loadLeanManifest(badThm); err == nil || !strings.Contains(err.Error(), "not declared") {
		t.Fatalf("expected missing theorem error, got %v", err)
	}

	// 3. Modified Lean file hash mismatch MUST be rejected.
	badHash := writeM("bad_hash.json", "GnoLean.real_thm", "sha256:ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff")
	if _, err := loadLeanManifest(badHash); err == nil || !strings.Contains(err.Error(), "hash mismatch") {
		t.Fatalf("expected lean file hash mismatch error, got %v", err)
	}
}

func TestLeanManifestDischargeAndStaleHashRejection(t *testing.T) {
	dir := t.TempDir()
	targetPath := filepath.Join(dir, "p.gno")
	specPath := filepath.Join(dir, "p.spec.gno")
	manifestPath := filepath.Join(dir, "manifest.json")
	leanPath := filepath.Join(dir, "Limbs.lean")

	leanSrc := "namespace GnoLean\ntheorem spec_strings_HasPrefix : True := trivial\nend GnoLean\n"
	if err := os.WriteFile(leanPath, []byte(leanSrc), 0644); err != nil {
		t.Fatal(err)
	}
	leanHash := sha256Hex([]byte(leanSrc))
	writeLeanTable(t, dir, "strings_HasPrefix", "GnoLean.spec_strings_HasPrefix", leanProofLevelLimb, leanPath)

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

	writeManifest := func(hash, level string) {
		writeLeanTable(t, dir, "strings_HasPrefix", "GnoLean.spec_strings_HasPrefix", level, leanPath)
		m := leanManifest{
			Schema:    leanManifestSchema,
			Toolchain: "leanprover/lean4:v4.36.0",
			Axioms:    []string{"propext", "Classical.choice", "Quot.sound"},
			Theorems: []leanTheoremEntry{
				{
					Premise:       "strings_HasPrefix",
					Theorem:       "GnoLean.spec_strings_HasPrefix",
					ProofLevel:    level,
					LeanFile:      leanPath,
					LeanFileHash:  leanHash,
					StatementHash: sha256Hex([]byte("True")),
					SpecFile:      specPath,
					ClauseHash:    hash,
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

	// 1. Matching clause hash + limb-refinement labels strings_HasPrefix as claimed in Lean (and keeps it in premises).
	writeManifest(leanClauseHash(clause), leanProofLevelLimb)
	_, tr, err := translatePackage([]string{targetPath}, false)
	if err != nil {
		t.Fatalf("translatePackage failed: %v", err)
	}
	if !slices.Contains(tr.leanChecked, "strings_HasPrefix") || !slices.Contains(tr.premises, "strings_HasPrefix") {
		t.Fatalf("expected strings_HasPrefix in both tr.leanChecked and tr.premises, got lean=%v premises=%v oracle=%v",
			tr.leanChecked, tr.premises, tr.oracleChecked)
	}
	line := runPremisesLine(tr)
	if !strings.Contains(line, "claimed in Lean, not checked ([4]uint64 limb manifest): strings_HasPrefix") {
		t.Errorf("unexpected PREMISES line: %s", line)
	}

	// 2. BitVec-model tier prints the honest BitVec manifest label and keeps it in premises.
	writeManifest(leanClauseHash(clause), leanProofLevelBitVec)
	_, trBV, err := translatePackage([]string{targetPath}, false)
	if err != nil {
		t.Fatalf("translatePackage failed: %v", err)
	}
	lineBV := runPremisesLine(trBV)
	if !strings.Contains(lineBV, "claimed in Lean, not checked (BitVec manifest): strings_HasPrefix") {
		t.Errorf("unexpected BitVec PREMISES line: %s", lineBV)
	}

	// 3. Stale/mismatched clause hash MUST NOT trust Lean badge.
	writeManifest("sha256:0000000000000000000000000000000000000000000000000000000000000000", leanProofLevelLimb)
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

// writeLeanTable writes a one-row CheckAxioms.lean beside the Lean source.
func writeLeanTable(t *testing.T, dir, premise, thm, level, leanFile string) {
	t.Helper()
	src := "def checkedTheorems : List TheoremCheck := [\n" +
		"  { premise := \"" + premise + "\", thmName := `" + thm + ", proofLevel := \"" + level + "\", leanFile := \"" + leanFile + "\" }\n]\n"
	if err := os.WriteFile(filepath.Join(dir, "CheckAxioms.lean"), []byte(src), 0644); err != nil {
		t.Fatal(err)
	}
}

// TestLeanManifestRejectsUnprovedOrUnlistedTheorem: a theorem that exists only
// in a comment, a file holding sorry/admit/axiom, and a manifest pairing a
// premise with a theorem the reviewed table does not are all refused.
func TestLeanManifestRejectsUnprovedOrUnlistedTheorem(t *testing.T) {
	cases := []struct {
		name, src, tableThm, want string
	}{
		{"ok", "theorem thm : True := trivial\n-- sorry in a comment\ndef s := \"sorry\"\n", "GnoLean.thm", ""},
		{"block comment", "/-\ntheorem thm : False := by sorry\n-/\ntheorem other : True := trivial\n", "GnoLean.thm", "not declared"},
		{"nested comment", "/- /- x -/\ntheorem thm : True := trivial -/\n", "GnoLean.thm", "not declared"},
		{"line comment", "-- theorem thm : True := trivial\n", "GnoLean.thm", "not declared"},
		{"sorry", "theorem thm : False := by sorry\n", "GnoLean.thm", "sorry"},
		{"admit", "theorem thm : False := by admit\n", "GnoLean.thm", "admit"},
		{"axiom", "axiom bad : False\ntheorem thm : False := bad\n", "GnoLean.thm", "axiom"},
		{"swapped", "theorem thm : True := trivial\ntheorem other : True := trivial\n", "GnoLean.other", "CheckAxioms.lean"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			lf := filepath.Join(dir, "L.lean")
			if err := os.WriteFile(lf, []byte(c.src), 0644); err != nil {
				t.Fatal(err)
			}
			writeLeanTable(t, dir, "strings_Index", c.tableThm, leanProofLevelLimb, lf)
			m := leanManifest{Schema: leanManifestSchema, Axioms: []string{"propext"},
				Theorems: []leanTheoremEntry{{Premise: "strings_Index", Theorem: "GnoLean.thm",
					ProofLevel: leanProofLevelLimb, LeanFile: lf, LeanFileHash: sha256Hex([]byte(c.src)),
					StatementHash: "sha256:00", ClauseHash: "sha256:00"}}}
			b, _ := json.Marshal(m)
			mp := filepath.Join(dir, "m.json")
			if err := os.WriteFile(mp, b, 0644); err != nil {
				t.Fatal(err)
			}
			_, err := loadLeanManifest(mp)
			switch {
			case c.want == "" && err != nil:
				t.Fatalf("want load, got %v", err)
			case c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)):
				t.Fatalf("want error containing %q, got %v", c.want, err)
			}
		})
	}
}

// TestShippedLeanManifestLoads: the GnoSwap manifest agrees with its table.
func TestShippedLeanManifestLoads(t *testing.T) {
	m, err := loadLeanManifest("examples/gnoswap/lean_premises.json")
	if err != nil {
		t.Fatal(err)
	}
	if len(m) != 36 {
		t.Errorf("got %d premises, want 36", len(m))
	}
}
