package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
)

// leanManifestSchema pins the JSON schema emitted by -emit-lean-manifest and
// consumed by -lean-manifest. A manifest binds each gnoprove Viper premise
// identifier to a Lean 4 theorem checked with 0 sorry and 0 extra axioms, AND
// to the SHA-256 of the normalized `assume func` clause in speclib so any
// edit to the spec invalidates the Lean-proved status immediately.
const leanManifestSchema = "gnoprove/lean-manifest/v1"

// leanManifestFlag is the path to a verified Lean 4 premise manifest JSON file.
var leanManifestFlag string

type leanManifest struct {
	Schema    string             `json:"schema"`
	Toolchain string             `json:"toolchain"`
	Axioms    []string           `json:"axioms"`
	Theorems  []leanTheoremEntry `json:"theorems"`
}

type leanTheoremEntry struct {
	Premise    string `json:"premise"`
	Theorem    string `json:"theorem"`
	SpecFile   string `json:"specFile,omitempty"`
	ClauseHash string `json:"clauseHash"`
}

var allowedLeanAxioms = map[string]bool{
	"propext":          true,
	"Classical.choice": true,
	"Quot.sound":       true,
}

// leanClauseHash hashes an `assume func` / `assume pure func` declaration
// after normClause canonicalization (comments and surrounding whitespace
// ignored; any change to signature, requires, or ensures changes the hash).
func leanClauseHash(src string) string {
	sum := sha256.Sum256([]byte(normClause(src)))
	return "sha256:" + hex.EncodeToString(sum[:])
}

var (
	leanManifestMu    sync.Mutex
	leanManifestCache = map[string]map[string]leanTheoremEntry{}
)

// loadLeanManifest parses and validates a Lean premise manifest. Returns nil
// (never silently trusts) if the file cannot be read, has the wrong schema, or
// declares any axiom outside Lean's three standard axioms.
func loadLeanManifest(path string) (map[string]leanTheoremEntry, error) {
	if strings.TrimSpace(path) == "" {
		return nil, nil
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}
	raw, err := os.ReadFile(abs)
	if err != nil {
		return nil, fmt.Errorf("read lean manifest %s: %w", path, err)
	}
	var m leanManifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("parse lean manifest %s: %w", path, err)
	}
	if m.Schema != leanManifestSchema {
		return nil, fmt.Errorf("lean manifest %s: schema %q, want %q", path, m.Schema, leanManifestSchema)
	}
	for _, ax := range m.Axioms {
		if !allowedLeanAxioms[ax] {
			return nil, fmt.Errorf("lean manifest %s: disallowed axiom %q", path, ax)
		}
	}
	byPremise := make(map[string]leanTheoremEntry, len(m.Theorems))
	for _, entry := range m.Theorems {
		if entry.Premise == "" || entry.Theorem == "" || !strings.HasPrefix(entry.ClauseHash, "sha256:") {
			continue
		}
		byPremise[entry.Premise] = entry
	}
	return byPremise, nil
}

// leanProves reports whether the active -lean-manifest certifies the exact
// normalized `assume func` / `assume pure func` declaration for Viper premise
// `name`. Any hash mismatch or invalid manifest returns false.
func leanProves(name, src string) bool {
	if strings.TrimSpace(leanManifestFlag) == "" {
		return false
	}
	leanManifestMu.Lock()
	byPremise, ok := leanManifestCache[leanManifestFlag]
	if !ok {
		loaded, err := loadLeanManifest(leanManifestFlag)
		if err != nil {
			leanManifestMu.Unlock()
			return false
		}
		leanManifestCache[leanManifestFlag] = loaded
		byPremise = loaded
	}
	leanManifestMu.Unlock()
	entry, found := byPremise[name]
	if !found {
		return false
	}
	return entry.ClauseHash == leanClauseHash(src)
}

// resetLeanManifestCache clears the in-process manifest cache (used in tests
// and after editing manifest files).
func resetLeanManifestCache() {
	leanManifestMu.Lock()
	leanManifestCache = map[string]map[string]leanTheoremEntry{}
	leanManifestMu.Unlock()
}

// assumeDeclPremiseName extracts the Viper identifier (`pkg_Func` or
// `pkg_Type_Method`) for an `assume [pure] func ...` ghost declaration without
// needing a full go/types package context.
func assumeDeclPremiseName(src string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(src), "\n")
	rest := strings.TrimSpace(line)
	switch {
	case strings.HasPrefix(rest, "assume pure func "):
		rest = strings.TrimSpace(strings.TrimPrefix(rest, "assume pure func "))
	case strings.HasPrefix(rest, "assume func "):
		rest = strings.TrimSpace(strings.TrimPrefix(rest, "assume func "))
	default:
		return ""
	}
	// Optional receiver: `(z *uint256.Uint) Add(...)`
	var recvType string
	if strings.HasPrefix(rest, "(") {
		end := matchParen(rest)
		if end < 0 {
			return ""
		}
		rSpec := strings.TrimSpace(rest[1:end])
		fields := strings.Fields(rSpec)
		if len(fields) == 0 {
			return ""
		}
		rt := strings.TrimPrefix(fields[len(fields)-1], "*")
		recvType = strings.ReplaceAll(rt, ".", "_")
		rest = strings.TrimSpace(rest[end+1:])
	}
	open := strings.IndexByte(rest, '(')
	if open <= 0 {
		return ""
	}
	bare := strings.TrimSpace(rest[:open])
	if recvType != "" {
		return ident(recvType + "_" + bare)
	}
	if pkg, fn, ok := strings.Cut(bare, "."); ok {
		return ident(pkg + "_" + fn)
	}
	return ident(bare)
}

// runEmitLeanManifest runs `lake exe check-axioms` in leanDir, binds every
// matching `assume func` / `assume pure func` clause in speclibDir to its
// Lean 4 theorem and SHA-256 hash, and writes the manifest JSON to outPath.
func runEmitLeanManifest(leanDir, speclibDir, outPath string) error {
	if leanDir == "" {
		leanDir = "lean"
	}
	// 1. Run `lake build && lake exe check-axioms` so only live, 0-sorry,
	//    0-extra-axiom theorems are emitted.
	cmd := exec.Command("lake", "exe", "check-axioms")
	cmd.Dir = leanDir
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("lake exe check-axioms in %s failed: %w\n%s", leanDir, err, string(out))
	}
	theorems := map[string]string{}
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) == 3 && fields[0] == "THEOREM" {
			theorems[fields[1]] = fields[2]
		}
	}
	if len(theorems) == 0 {
		return fmt.Errorf("lake exe check-axioms produced no THEOREM lines:\n%s", string(out))
	}

	// 2. Scan speclibDir for matching `assume [pure] func` declarations.
	type specDecl struct {
		file string
		hash string
	}
	clauses := map[string]specDecl{}
	if speclibDir != "" {
		err := filepath.WalkDir(speclibDir, func(p string, d os.DirEntry, walkErr error) error {
			if walkErr != nil || d.IsDir() || !strings.HasSuffix(p, ".spec") {
				return walkErr
			}
			raw, rerr := os.ReadFile(p)
			if rerr != nil {
				return rerr
			}
			_, _, body := splitModule(string(raw))
			for _, decl := range splitGhostDecls(strings.TrimSpace(body)) {
				name := assumeDeclPremiseName(decl)
				if name == "" {
					continue
				}
				clauses[name] = specDecl{
					file: filepath.ToSlash(p),
					hash: leanClauseHash(decl),
				}
			}
			return nil
		})
		if err != nil {
			return fmt.Errorf("scan speclib %s: %w", speclibDir, err)
		}
	}

	// 3. Read pinned Lean toolchain.
	toolchain := "lean4"
	if tc, err := os.ReadFile(filepath.Join(leanDir, "lean-toolchain")); err == nil {
		if s := strings.TrimSpace(string(tc)); s != "" {
			toolchain = s
		}
	}

	// 4. Assemble deterministic manifest entries for matched speclib premises.
	var entries []leanTheoremEntry
	for premise, thm := range theorems {
		sd, ok := clauses[premise]
		if !ok {
			continue
		}
		entries = append(entries, leanTheoremEntry{
			Premise:    premise,
			Theorem:    thm,
			SpecFile:   sd.file,
			ClauseHash: sd.hash,
		})
	}
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].Premise < entries[j].Premise
	})
	if len(entries) == 0 {
		return fmt.Errorf("no theorems from %s matched any assume func in %s", leanDir, speclibDir)
	}

	m := leanManifest{
		Schema:    leanManifestSchema,
		Toolchain: toolchain,
		Axioms:    []string{"propext", "Classical.choice", "Quot.sound"},
		Theorems:  entries,
	}
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	if err := os.WriteFile(outPath, b, 0644); err != nil {
		return err
	}
	fmt.Printf("wrote %s (%d Lean-proved premises, toolchain %s, 0 sorry, 0 extra axioms)\n",
		outPath, len(entries), toolchain)
	return nil
}

// premisesLineAll separates PREMISES into three honest evidence tiers:
// proved in Lean 4 (0 sorry), tested on the VM by an oracle, and unchecked.
func premisesLineAll(leanProved, checked, unchecked []string) string {
	var parts []string
	if len(leanProved) > 0 {
		parts = append(parts, "proved in Lean 4 (0 sorry, 0 extra axioms): "+
			strings.Join(leanProved, ", "))
	}
	if len(checked) > 0 {
		parts = append(parts, "tested on the VM by an oracle (check-premises.sh): "+
			strings.Join(checked, ", "))
	}
	if len(unchecked) > 0 {
		parts = append(parts, "nothing checks them: "+strings.Join(unchecked, ", "))
	}
	if len(parts) == 0 {
		return ""
	}
	return "PREMISES (contracts the proof assumes): " + strings.Join(parts, "; ")
}

// filterOutLean removes any premise already certified by Lean 4 from the
// untested list (defensive deduplication).
func filterOutLean(untested, leanProved []string) []string {
	if len(leanProved) == 0 {
		return untested
	}
	out := make([]string, 0, len(untested))
	for _, p := range untested {
		if !slices.Contains(leanProved, p) {
			out = append(out, p)
		}
	}
	return out
}
