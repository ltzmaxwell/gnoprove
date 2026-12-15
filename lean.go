package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
)

// leanManifestSchema pins the JSON schema emitted by -emit-lean-manifest and
// consumed by -lean-manifest. A v2 manifest binds each gnoprove Viper premise
// identifier to:
//   - a Lean 4 theorem checked with 0 sorry and 0 extra axioms,
//   - its honest proof level ("limb-refinement" vs "bitvec-model"),
//   - the Lean source file path and its SHA-256 hash (verified on load, with
//     the theorem declared outside comments, no sorry/admit/axiom in the file,
//     and the pairing equal to CheckAxioms.lean's reviewed table),
//   - the SHA-256 of the kernel-extracted statement (recorded, not re-checked
//     on load: that needs Lean), AND
//   - the SHA-256 of the normalized `assume func` clause in speclib so any edit
//     to the spec or Lean source invalidates the manifest entry immediately.
const leanManifestSchema = "gnoprove/lean-manifest/v2"

const (
	leanProofLevelLimb   = "limb-refinement"
	leanProofLevelBitVec = "bitvec-model"
)

// leanManifestFlag is the path to a verified Lean 4 premise manifest JSON file.
var leanManifestFlag string

type leanManifest struct {
	Schema    string             `json:"schema"`
	Toolchain string             `json:"toolchain"`
	Axioms    []string           `json:"axioms"`
	Theorems  []leanTheoremEntry `json:"theorems"`
}

type leanTheoremEntry struct {
	Premise       string `json:"premise"`
	Theorem       string `json:"theorem"`
	ProofLevel    string `json:"proofLevel"`
	LeanFile      string `json:"leanFile"`
	LeanFileHash  string `json:"leanFileHash"`
	StatementHash string `json:"statementHash"`
	SpecFile      string `json:"specFile,omitempty"`
	ClauseHash    string `json:"clauseHash"`
}

var allowedLeanAxioms = map[string]bool{
	"propext":          true,
	"Classical.choice": true,
	"Quot.sound":       true,
}

var allowedLeanProofLevels = map[string]bool{
	leanProofLevelLimb:   true,
	leanProofLevelBitVec: true,
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// leanClauseHash hashes an `assume func` / `assume pure func` declaration
// after normClause canonicalization (comments and surrounding whitespace
// ignored; any change to signature, requires, or ensures changes the hash).
func leanClauseHash(src string) string {
	return sha256Hex([]byte(normClause(src)))
}

var (
	leanManifestMu    sync.Mutex
	leanManifestCache = map[string]map[string]leanTheoremEntry{}
)

// resolveLeanSourcePath locates a manifest entry's leanFile relative to the
// current working directory or walking up from the manifest directory.
func resolveLeanSourcePath(manifestAbs, leanFile string) (string, error) {
	if filepath.IsAbs(leanFile) {
		if _, err := os.Stat(leanFile); err == nil {
			return leanFile, nil
		}
		return "", fmt.Errorf("lean source file not found: %s", leanFile)
	}
	if _, err := os.Stat(leanFile); err == nil {
		return leanFile, nil
	}
	dir := filepath.Dir(manifestAbs)
	for {
		cand := filepath.Join(dir, leanFile)
		if _, err := os.Stat(cand); err == nil {
			return cand, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return "", fmt.Errorf("lean source file not found: %s (searched from cwd and ancestors of %s)", leanFile, manifestAbs)
}

// verifyLeanTheoremInSource checks that the Lean source file at leanFile has
// SHA-256 equal to wantHash and declares a `theorem` or `lemma` with the short
// name of `fullTheorem` (e.g. `limbs_add_refines` for `GnoLean.limbs_add_refines`).
func verifyLeanTheoremInSource(manifestAbs, leanFile, wantHash, fullTheorem string, fileCache map[string][]byte) error {
	raw, ok := fileCache[leanFile]
	if !ok {
		resolved, err := resolveLeanSourcePath(manifestAbs, leanFile)
		if err != nil {
			return err
		}
		raw, err = os.ReadFile(resolved)
		if err != nil {
			return fmt.Errorf("read lean source %s: %w", leanFile, err)
		}
		fileCache[leanFile] = raw
	}
	if gotHash := sha256Hex(raw); gotHash != wantHash {
		return fmt.Errorf("lean source %s hash mismatch: file has %s, manifest claims %s (re-run lake build && gnoprove -emit-lean-manifest)",
			leanFile, gotHash, wantHash)
	}
	shortName := fullTheorem
	if idx := strings.LastIndexByte(fullTheorem, '.'); idx >= 0 {
		shortName = fullTheorem[idx+1:]
	}
	if shortName == "" {
		return fmt.Errorf("empty theorem name %q", fullTheorem)
	}
	// Comments and strings are blanked first, so a commented-out theorem
	// does not count and a "sorry" inside a string does not refuse.
	code := leanCode(string(raw))
	if m := leanEscape.FindString(code); m != "" {
		return fmt.Errorf("lean source %s contains %q: a theorem there may not be proved", leanFile, strings.TrimSpace(m))
	}
	pat := regexp.MustCompile(`(?m)^\s*(?:private\s+|protected\s+)?(?:theorem|lemma)\s+` + regexp.QuoteMeta(shortName) + `\b`)
	if !pat.MatchString(code) {
		return fmt.Errorf("theorem %q (short name %q) is not declared in %s", fullTheorem, shortName, leanFile)
	}
	return nil
}

// leanEscape: what lets a Lean file declare a theorem it has not proved.
var leanEscape = regexp.MustCompile(`\b(?:sorry|admit)\b|(?m)^\s*(?:private\s+|protected\s+)?axiom\s`)

// leanCode blanks Lean comments (`--`, nested `/- -/`) and string literals.
func leanCode(src string) string {
	b := []byte(src)
	for i, depth := 0, 0; i < len(b); i++ {
		switch {
		case depth > 0 && strings.HasPrefix(src[i:], "-/"):
			depth--
			b[i], b[i+1] = ' ', ' '
			i++
		case strings.HasPrefix(src[i:], "/-"):
			depth++
			b[i], b[i+1] = ' ', ' '
			i++
		case depth > 0:
			if b[i] != '\n' {
				b[i] = ' '
			}
		case strings.HasPrefix(src[i:], "--"):
			for ; i < len(b) && b[i] != '\n'; i++ {
				b[i] = ' '
			}
		case b[i] == '"':
			for b[i] = ' '; i+1 < len(b) && src[i+1] != '"'; i++ {
				if src[i+1] == '\\' && i+2 < len(b) {
					b[i+1] = ' '
					i++
				}
				if b[i+1] != '\n' {
					b[i+1] = ' '
				}
			}
			if i+1 < len(b) {
				i++
				b[i] = ' '
			}
		}
	}
	return string(b)
}

// leanTableRow matches one entry of CheckAxioms.lean's checkedTheorems.
var leanTableRow = regexp.MustCompile("premise\\s*:=\\s*\"([^\"]+)\",\\s*thmName\\s*:=\\s*`([\\w.]+),\\s*proofLevel\\s*:=\\s*\"([^\"]+)\",\\s*leanFile\\s*:=\\s*\"([^\"]+)\"")

// leanTable reads the reviewed premise -> theorem table that check-axioms
// runs over. The JSON manifest is generated from it, so a hand edit to the
// JSON that pairs a premise with another theorem disagrees with it.
func leanTable(manifestAbs, leanFile string) (map[string][3]string, error) {
	src, err := resolveLeanSourcePath(manifestAbs, leanFile)
	if err != nil {
		return nil, err
	}
	table := filepath.Join(filepath.Dir(src), "CheckAxioms.lean")
	raw, err := os.ReadFile(table)
	if err != nil {
		return nil, fmt.Errorf("read premise table: %w", err)
	}
	// Blank comments only: the table's values are string literals.
	code := leanCode(strings.ReplaceAll(string(raw), `"`, "\x00"))
	code = strings.ReplaceAll(code, "\x00", `"`)
	rows := map[string][3]string{}
	for _, m := range leanTableRow.FindAllStringSubmatch(code, -1) {
		rows[m[1]] = [3]string{m[2], m[3], m[4]}
	}
	return rows, nil
}

// loadLeanManifest parses and strictly validates a Lean premise manifest.
// It rejects unknown schemas, disallowed axioms, missing hashes/proof levels,
// modified Lean source files, and fabricated/missing theorem declarations.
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
	fileCache := map[string][]byte{}
	byPremise := make(map[string]leanTheoremEntry, len(m.Theorems))
	for _, entry := range m.Theorems {
		if entry.Premise == "" || entry.Theorem == "" {
			return nil, fmt.Errorf("lean manifest %s: entry missing premise or theorem name", path)
		}
		if !allowedLeanProofLevels[entry.ProofLevel] {
			return nil, fmt.Errorf("lean manifest %s: premise %s has invalid proofLevel %q", path, entry.Premise, entry.ProofLevel)
		}
		if !strings.HasPrefix(entry.ClauseHash, "sha256:") ||
			!strings.HasPrefix(entry.LeanFileHash, "sha256:") ||
			!strings.HasPrefix(entry.StatementHash, "sha256:") {
			return nil, fmt.Errorf("lean manifest %s: premise %s missing required sha256 hash(es)", path, entry.Premise)
		}
		if entry.LeanFile == "" {
			return nil, fmt.Errorf("lean manifest %s: premise %s missing leanFile", path, entry.Premise)
		}
		if err := verifyLeanTheoremInSource(abs, entry.LeanFile, entry.LeanFileHash, entry.Theorem, fileCache); err != nil {
			return nil, fmt.Errorf("lean manifest %s: premise %s: %w", path, entry.Premise, err)
		}
		table, err := leanTable(abs, entry.LeanFile)
		if err != nil {
			return nil, fmt.Errorf("lean manifest %s: premise %s: %w", path, entry.Premise, err)
		}
		row, ok := table[entry.Premise]
		if ok && row[2] != entry.LeanFile {
			a, errA := resolveLeanSourcePath(abs, row[2])
			b, errB := resolveLeanSourcePath(abs, entry.LeanFile)
			if errA == nil && errB == nil && sameFile(a, b) {
				row[2] = entry.LeanFile
			}
		}
		if !ok || row != [3]string{entry.Theorem, entry.ProofLevel, entry.LeanFile} {
			return nil, fmt.Errorf("lean manifest %s: premise %s -> %s (%s, %s) is not the CheckAxioms.lean entry %v",
				path, entry.Premise, entry.Theorem, entry.ProofLevel, entry.LeanFile, row)
		}
		byPremise[entry.Premise] = entry
	}
	return byPremise, nil
}

// leanProves reports whether the active -lean-manifest certifies the exact
// normalized `assume func` / `assume pure func` declaration for Viper premise
// `name`, returning its proof level ("limb-refinement" or "bitvec-model") and ok.
// Any hash mismatch or invalid manifest returns ("", false).
func leanProves(name, src string) (string, bool) {
	if strings.TrimSpace(leanManifestFlag) == "" {
		return "", false
	}
	leanManifestMu.Lock()
	byPremise, ok := leanManifestCache[leanManifestFlag]
	if !ok {
		loaded, err := loadLeanManifest(leanManifestFlag)
		if err != nil {
			leanManifestMu.Unlock()
			return "", false
		}
		leanManifestCache[leanManifestFlag] = loaded
		byPremise = loaded
	}
	leanManifestMu.Unlock()
	entry, found := byPremise[name]
	if !found {
		return "", false
	}
	if entry.ClauseHash != leanClauseHash(src) {
		return "", false
	}
	return entry.ProofLevel, true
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
// Lean 4 theorem, proof level, Lean file SHA-256, kernel statement SHA-256,
// and normalized clause SHA-256, and writes the v2 manifest JSON to outPath.
func runEmitLeanManifest(leanDir, speclibDir, outPath string) error {
	if leanDir == "" {
		leanDir = "lean"
	}
	// 1. Run `lake exe check-axioms` so only live, 0-sorry, 0-extra-axiom
	//    theorems from the compiled Lean environment are emitted.
	cmd := exec.Command("lake", "exe", "check-axioms")
	cmd.Dir = leanDir
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("lake exe check-axioms in %s failed: %w\n%s", leanDir, err, string(out))
	}
	type thmInfo struct {
		theorem    string
		proofLevel string
		leanFile   string
		stmtHash   string
	}
	theorems := map[string]*thmInfo{}
	for _, rawLine := range strings.Split(string(out), "\n") {
		line := strings.TrimSpace(rawLine)
		if strings.HasPrefix(line, "THEOREM ") {
			fields := strings.Fields(line)
			if len(fields) == 5 {
				theorems[fields[1]] = &thmInfo{
					theorem:    fields[2],
					proofLevel: fields[3],
					leanFile:   fields[4],
				}
			}
		} else if strings.HasPrefix(line, "STMT ") {
			rest := strings.TrimPrefix(line, "STMT ")
			prem, tyStr, ok := strings.Cut(rest, " ")
			if ok && theorems[prem] != nil {
				theorems[prem].stmtHash = sha256Hex([]byte(strings.TrimSpace(tyStr)))
			}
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

	// 4. Assemble deterministic v2 manifest entries for matched speclib premises,
	//    hashing each Lean source file and verifying the theorem declaration.
	outAbs, _ := filepath.Abs(outPath)
	fileCache := map[string][]byte{}
	var entries []leanTheoremEntry
	limbCount, bitvecCount := 0, 0
	for premise, info := range theorems {
		sd, ok := clauses[premise]
		if !ok {
			continue
		}
		if info.stmtHash == "" {
			return fmt.Errorf("missing STMT output for premise %s", premise)
		}
		raw, ok := fileCache[info.leanFile]
		if !ok {
			resolved, rerr := resolveLeanSourcePath(outAbs, info.leanFile)
			if rerr != nil {
				return fmt.Errorf("resolve %s: %w", info.leanFile, rerr)
			}
			raw, rerr = os.ReadFile(resolved)
			if rerr != nil {
				return fmt.Errorf("read %s: %w", resolved, rerr)
			}
			fileCache[info.leanFile] = raw
		}
		fileHash := sha256Hex(raw)
		if err := verifyLeanTheoremInSource(outAbs, info.leanFile, fileHash, info.theorem, fileCache); err != nil {
			return fmt.Errorf("self-verify %s: %w", premise, err)
		}
		if info.proofLevel == leanProofLevelLimb {
			limbCount++
		} else {
			bitvecCount++
		}
		entries = append(entries, leanTheoremEntry{
			Premise:       premise,
			Theorem:       info.theorem,
			ProofLevel:    info.proofLevel,
			LeanFile:      info.leanFile,
			LeanFileHash:  fileHash,
			StatementHash: info.stmtHash,
			SpecFile:      sd.file,
			ClauseHash:    sd.hash,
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
	fmt.Printf("wrote %s (%d Lean manifest premises: %d [4]uint64 limb-refinement, %d BitVec-model; toolchain %s, 0 sorry, 0 extra axioms; gnoprove treats manifests as claimed-in-Lean premises until re-checked)\n",
		outPath, len(entries), limbCount, bitvecCount, toolchain)
	return nil
}

// premisesLineAll separates PREMISES into honest evidence tiers:
// claimed in a Lean manifest (not checked by gnoprove), tested on the VM by an
// oracle, and unchecked.
func premisesLineAll(leanClaimed []string, leanLevels map[string]string, checked, unchecked []string) string {
	var limbClaimed, bitvecClaimed []string
	for _, name := range leanClaimed {
		if leanLevels != nil && leanLevels[name] == leanProofLevelLimb {
			limbClaimed = append(limbClaimed, name)
		} else {
			bitvecClaimed = append(bitvecClaimed, name)
		}
	}
	var parts []string
	if len(limbClaimed) > 0 {
		parts = append(parts, "claimed in Lean, not checked ([4]uint64 limb manifest): "+
			strings.Join(limbClaimed, ", "))
	}
	if len(bitvecClaimed) > 0 {
		parts = append(parts, "claimed in Lean, not checked (BitVec manifest): "+
			strings.Join(bitvecClaimed, ", "))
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

// filterOutLean removes Lean-manifest-claimed premises from an unchecked premise
// list so each premise appears once under its tier.
func filterOutLean(unchecked, leanClaimed []string) []string {
	if len(leanClaimed) == 0 {
		return unchecked
	}
	var out []string
	for _, p := range unchecked {
		if !slices.Contains(leanClaimed, p) {
			out = append(out, p)
		}
	}
	return out
}

func sameFile(a, b string) bool {
	sa, errA := os.Stat(a)
	sb, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(sa, sb)
}
