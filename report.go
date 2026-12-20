package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
)

// translatePackageSafely runs translatePackageDo on a single file while
// containing any translator panic so a corpus sweep records the bug instead
// of aborting. Using translatePackageDo keeps -report identical to the CLI,
// incremental, and LSP paths (no "two ways in" drift).
func translatePackageSafely(path string, safety bool) (vpr string, t *translator, ok bool) {
	defer func() {
		if recover() != nil {
			vpr, t, ok = "", nil, false
		}
	}()
	v, tr, err := translatePackageDo([]string{path}, safety)
	if err != nil {
		return "", nil, false
	}
	return v, tr, true
}

// methodRange is where a method's text sits in the emitted program, so an
// error the backend reports by line can be blamed on one function.
type methodRange struct {
	name  string
	start int
	end   int
}

func methodRanges(vpr string) []methodRange {
	var out []methodRange
	for i, line := range strings.Split(vpr, "\n") {
		rest, ok := strings.CutPrefix(line, "method ")
		if !ok {
			continue
		}
		name := rest
		if j := strings.IndexAny(rest, "("); j >= 0 {
			name = rest[:j]
		}
		if n := len(out); n > 0 {
			out[n-1].end = i
		}
		out = append(out, methodRange{name: name, start: i + 1, end: 1 << 30})
	}
	return out
}

// blamed names the methods a backend run found fault with. Only errors that
// stop the program being well-formed count: a verification failure means
// Viper accepted it and could not prove it, which is a different question.
var errorAt = regexp.MustCompile(`check\.vpr@(\d+)\.`)

func blamed(text string, ranges []methodRange) (map[string]bool, bool) {
	bad := map[string]bool{}
	loose := false
	for _, line := range strings.Split(text, "\n") {
		if !illFormed(line) {
			continue
		}
		m := errorAt.FindStringSubmatch(line)
		if m == nil {
			loose = true
			continue
		}
		at, err := strconv.Atoi(m[1])
		if err != nil {
			loose = true
			continue
		}
		hit := false
		for _, r := range ranges {
			if at >= r.start && at <= r.end {
				bad[r.name] = true
				hit = true
				break
			}
		}
		// An error in the declarations belongs to no function, and taints
		// every function that relies on them.
		if !hit {
			loose = true
		}
	}
	return bad, loose
}

func illFormed(line string) bool {
	msg := backendMessage(line)
	for _, kind := range []string{"consistency error", "parse error", "type error", "typechecker", "duplicate identifier"} {
		if strings.HasPrefix(msg, kind) {
			return true
		}
	}
	// A verification failure may name a function such as undeclaredCount.
	if strings.Contains(msg, "might") {
		return false
	}
	return illFormedRe.MatchString(msg)
}

var (
	illFormedRe = regexp.MustCompile(`\b(undeclared|found incompatible type|wrong number of|duplicate identifier|expected an assignable|consistency error|typechecker)\b`)
	errIndexRe  = regexp.MustCompile(`^.*?\[\d+\]\s*`)
	errPosRe    = regexp.MustCompile(`\s*\([^()]*\.vpr@[^()]*\)\s*$`)
	quotedRe    = regexp.MustCompile("`[^`]*`")
)

// backendMessage is a backend error line's message in lower case, without
// its "[n]" index, its position or any `quoted` identifier.
func backendMessage(line string) string {
	msg := errPosRe.ReplaceAllString(errIndexRe.ReplaceAllString(line, ""), "")
	return strings.ToLower(strings.TrimSpace(quotedRe.ReplaceAllString(msg, "``")))
}

// report translates every .gno file under root and tallies what the front-end
// cannot yet handle. The point is to rank the remaining work by what the real
// corpus actually uses, rather than by guesswork.
// checkEmitted runs Silicon over a translated file and says whether the Viper
// we emitted is well-formed. A verification failure is fine -- it means the
// code needs specifications. A parse or type error is a translator bug.
func runBackendResult(vpr, z3dir string) siliconResult {
	dir, err := os.MkdirTemp("", "gnoprove")
	if err != nil {
		return siliconResult{code: 1}
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "check.vpr")
	if err := os.WriteFile(path, []byte(vpr), 0o644); err != nil {
		return siliconResult{code: 1}
	}
	// Same docker invocation as every other run, so a report replays a
	// verdict the verify path stored and shares its cache line.
	return backendRun(path, z3dir)
}

func runBackend(vpr, z3dir string) string {
	return runBackendResult(vpr, z3dir).text
}

// verdictRows renders one row per translated file, and says so when the
// rows do not sum to the files. A fixed list of rows dropped internal
// faults silently: the table read 107 of 109 and looked complete.
func verdictRows(emitted map[string]int, clean int) []string {
	order := []string{
		"well-formed (and verifies)",
		"well-formed (verification failures, as expected without specs)",
		"ill-typed",
		"parse error",
		"backend failed",
		"skipped",
		internalFault,
	}
	known, shown := map[string]bool{}, 0
	var rest []string
	for _, k := range order {
		known[k] = true
	}
	for k := range emitted {
		if !known[k] {
			rest = append(rest, k)
		}
	}
	sort.Strings(rest)
	var out []string
	for _, k := range append(order, rest...) {
		if emitted[k] > 0 {
			out = append(out, fmt.Sprintf("  %6d  %s", emitted[k], k))
			shown += emitted[k]
		}
	}
	if shown != clean {
		out = append(out, fmt.Sprintf("  %6d  unaccounted for (rows sum to %d, %d files translated)",
			clean-shown, shown, clean))
	}
	return out
}

// internalFault names a file the translator contradicted itself in. It is
// not a verdict about the program.
const internalFault = "internal fault (the generated file contradicts itself)"

func classify(text string) (string, []string) {
	switch {
	// Output cut short by the limit is no verdict, whatever it printed first.
	case timedOutRe.MatchString(text):
		return "backend failed", []string{timedOutRe.FindStringSubmatch(text)[1]}
	case strings.Contains(text, "Parse error"), strings.Contains(text, "Expected"):
		return "parse error", backendReasons(text)
	// "Contract might not be well-formed" is a verification result, not a
	// type error: Viper accepted the program and then failed to prove it.
	case strings.Contains(text, "consistency error"), strings.Contains(text, "Typechecker"),
		strings.Contains(text, "undeclared"), strings.Contains(text, "found incompatible type"),
		strings.Contains(text, "wrong number of"), strings.Contains(text, "duplicate identifier"),
		strings.Contains(text, "expected an assignable"):
		return "ill-typed", backendReasons(text)
	case backendSummaryVerified(text):
		return "well-formed (and verifies)", nil
	case strings.Contains(text, "found"):
		return "well-formed (verification failures, as expected without specs)", backendReasons(text)
	default:
		return "backend failed", backendReasons(text)
	}
}

// timedOutRe is the line runDocker adds when the limit fires.
var timedOutRe = regexp.MustCompile(`Interaction with prover (timed out after \S+)`)

var backendNoise = regexp.MustCompile("`[^`]*`|\\(check\\.vpr@[^)]*\\)|\\b[A-Za-z_][A-Za-z0-9_]*_(v|mk)\\b")

// backendReasons turns the backend's messages into a handful of comparable
// kinds, so the corpus run can rank what to fix next instead of listing
// every identifier it did not know.
func backendReasons(text string) []string {
	seen := map[string]bool{}
	var out []string
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if !strings.Contains(line, "] ") || strings.Contains(line, "warning") {
			continue
		}
		if i := strings.Index(line, "] "); i >= 0 {
			line = line[i+2:]
		}
		kind := strings.TrimSpace(backendNoise.ReplaceAllString(line, "_"))
		if !seen[kind] {
			seen[kind] = true
			out = append(out, kind)
		}
	}
	return out
}

// dirImplied is the modules any non-test file of dir implies: each file is
// reported alone, but a module an import implies covers the whole package.
// A dir whose files disagree on the package clause is no package: nothing.
func dirImplied(dir string) []string {
	var out []string
	pkg := ""
	paths, _ := filepath.Glob(filepath.Join(dir, "*.gno"))
	for _, p := range paths {
		if strings.HasSuffix(p, "_test.gno") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), p, nil, parser.ImportsOnly)
		if err != nil {
			continue
		}
		if pkg == "" {
			pkg = f.Name.Name
		} else if f.Name.Name != pkg {
			return nil
		}
		fn := &gnolang.FileNode{}
		for _, imp := range f.Imports {
			fn.Decls = append(fn.Decls, &gnolang.ImportDecl{PkgPath: strings.Trim(imp.Path.Value, `"`)})
		}
		for _, m := range impliedModules(fn) {
			if !slices.Contains(out, m) {
				out = append(out, m)
			}
		}
	}
	return out
}

func report(root string, check bool, z3dir, errorLog string, sweep, safety bool) int {
	if _, err := os.Stat(root); err != nil {
		fmt.Fprintf(os.Stderr, "gnoprove -report: %v\n", err)
		return 1
	}
	var files, parsed, clean int
	emitted := map[string]int{}
	var funcsTotal, funcsEmitted, funcsWellFormed, taintedFiles, taintedFuncs int
	backend := map[string]int{}
	var rejected []string
	reasons := map[string]int{}
	cleanFiles := []string{}
	fileReasons := map[string]int{}
	pkgs := map[string]*pkgTally{}
	var errLines []string
	vac := &sweepTally{}

	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".gno") {
			return nil
		}
		if strings.HasSuffix(path, "_test.gno") || strings.Contains(path, "/filetests/") {
			return nil
		}
		files++

		src, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		fset := token.NewFileSet()
		astFile, perr := parser.ParseFile(fset, path, src, parser.ParseComments)
		if perr != nil {
			reasons["go/parser: "+firstLine(perr.Error())]++
			return nil
		}
		if _, ok := safeGo2Gno(fset, astFile); !ok {
			reasons["gnolang.Go2Gno panicked (Gno rejects the file)"]++
			return nil
		}
		parsed++

		vpr, t, ok := translatePackageSafely(path, safety)
		if !ok || t == nil {
			reasons["gnoprove panicked (a translator bug)"]++
			return nil
		}
		funcsTotal += len(t.emitted) + len(t.dropped)
		funcsEmitted += len(t.emitted)
		// Per package as well as per file: a function-level ranking over
		// code with no annotations cannot tell a missing feature from a
		// missing specification, and a package is the unit someone works in.
		dir := filepath.Dir(path)
		if pkgs[dir] == nil {
			pkgs[dir] = &pkgTally{}
		}
		if len(t.errs) == 0 {
			clean++
			cleanFiles = append(cleanFiles, path)
		} else {
			fileReasons[path] = len(t.errs)
			for _, e := range t.errs {
				reasons[normalize(e)]++
				if strings.Contains(e, "calling a function value is unsupported") {
					pkgs[dir].callbacks++
				} else {
					pkgs[dir].other++
				}
			}
		}
		if !check {
			return nil
		}

		// A file that contradicts itself is our fault, not the program's,
		// and the backend would report it as a type error among others.
		// Named and counted separately, and not sent to the backend: there
		// is nothing to learn from asking.
		if faults := selfCheckWithTranslator(vpr, t); len(faults) > 0 {
			for _, f := range faults {
				backend[f]++
			}
			if len(t.errs) == 0 {
				emitted[internalFault]++
				rejected = append(rejected, fmt.Sprintf("%s  %s", internalFault, path))
			}
			return nil
		}

		// Every file goes to the backend now, not only the ones that
		// translate whole: a file with one bad function still has the rest.
		res := runBackendResult(vpr, z3dir)
		text := res.text
		verdict, why := classify(text)
		if verdict == "well-formed (and verifies)" && !backendVerified(res) {
			verdict, why = "backend failed", backendReasons(text)
		}
		for _, w := range why {
			backend[w]++
		}
		if len(t.errs) == 0 {
			emitted[verdict]++
			if verdict == "backend failed" && len(why) == 1 && strings.HasPrefix(why[0], "timed out") {
				rejected = append(rejected, fmt.Sprintf("%s: %s  %s", verdict, why[0], path))
			} else if !strings.HasPrefix(verdict, "well-formed") {
				rejected = append(rejected, fmt.Sprintf("%s  %s", verdict, path))
			}
		}
		if verdict == "parse error" || verdict == "backend failed" {
			return nil // nothing in the file can be trusted well-formed
		}
		if errorLog != "" {
			for _, line := range strings.Split(text, "\n") {
				// Verification failures too: a program that is well-formed
				// and will not verify is where a real defect would show.
				if illFormed(line) || strings.Contains(line, "might fail") ||
					strings.Contains(line, "might not hold") {
					errLines = append(errLines, path+": "+strings.TrimSpace(line))
				}
			}
		}
		// A file the backend passes without a single specification says
		// only "no fault found". Ask the second question of it: can each
		// body be run to the end, or did we emit a contradiction that
		// makes the proof about no execution at all?
		if sweep && verdict == "well-formed (and verifies)" {
			hasSpec := strings.Contains(string(src), "// @") || strings.Contains(string(src), "//@")
			vac.probeFile(path, vpr, t.pureEmitted(), t.vacTypeFacts(), hasSpec, z3dir)
		}

		bad, loose := blamed(text, methodRanges(vpr))
		if loose {
			// An error we cannot place belongs to the declarations, which
			// every function in the file leans on.
			taintedFiles++
			taintedFuncs += len(t.emitted)
			return nil
		}
		for _, name := range t.emitted {
			if !bad[name] {
				funcsWellFormed++
			}
		}
		return nil
	})

	if errorLog != "" && len(errLines) > 0 {
		_ = os.WriteFile(errorLog, []byte(strings.Join(errLines, "\n")+"\n"), 0o644)
		fmt.Printf("wrote %d backend error lines to %s\n\n", len(errLines), errorLog)
	}
	if sweep {
		vac.print()
	}
	printProvenance(root)
	printPackages(pkgs)
	fmt.Printf("files:       %d\n", files)
	fmt.Printf("parsed:      %d\n", parsed)
	fmt.Printf("translated:  %d  (%.1f%% of parsed)\n", clean, percent(clean, parsed))
	fmt.Println()
	fmt.Printf("functions:   %d\n", funcsTotal)
	fmt.Printf("  translated %d  (%.1f%%)\n", funcsEmitted, percent(funcsEmitted, funcsTotal))
	if check {
		fmt.Printf("  well-formed %d  (%.1f%% of all functions, %.1f%% of translated)\n",
			funcsWellFormed, percent(funcsWellFormed, funcsTotal),
			percent(funcsWellFormed, funcsEmitted))
		fmt.Printf("  not counted %d, in %d files whose declarations are ill-typed\n",
			taintedFuncs, taintedFiles)
	}
	fmt.Println()

	ranked := rankReasons(reasons)

	if check {
		fmt.Println("of those, what the Viper backend says:")
		for _, line := range verdictRows(emitted, clean) {
			fmt.Println(line)
		}
		if len(backend) > 0 {
			fmt.Println()
			fmt.Println("why the backend rejects them, by number of files:")
			type bkv struct {
				reason string
				n      int
			}
			var br []bkv
			for r, n := range backend {
				br = append(br, bkv{r, n})
			}
			sort.Slice(br, func(i, j int) bool { return br[i].n > br[j].n })
			for i, b := range br {
				if i == 15 {
					break
				}
				fmt.Printf("  %6d  %s\n", b.n, b.reason)
			}
			fmt.Println()
		}
		for _, r := range rejected {
			fmt.Printf("  %s\n", r)
		}
		fmt.Println()
	}

	fmt.Println("what stops it, by frequency:")
	for i, r := range ranked {
		if i == 25 {
			fmt.Printf("  ... and %d more kinds\n", len(ranked)-25)
			break
		}
		fmt.Printf("  %6d  %s\n", r.n, r.reason)
	}

	if len(cleanFiles) > 0 {
		// The whole list, not the first fifteen. A measure you cannot
		// diff is a measure you have to trust: when the package count
		// moved from 47 to 43 the truncated list could not say which
		// four, and the corpus had gained a package in the meantime.
		fmt.Printf("\nfully translatable today (%d):\n", len(cleanFiles))
		for _, f := range cleanFiles {
			fmt.Printf("  %s\n", f)
		}
	}
	return 0
}

// safeGo2Gno contains the panics Go2Gno raises on constructs Gno rejects
// outright (goroutines, select, ...).
func safeGo2Gno(fset *token.FileSet, f *ast.File) (fn *gnolang.FileNode, ok bool) {
	defer func() {
		if recover() != nil {
			fn, ok = nil, false
		}
	}()
	node, ok2 := gnolang.Go2Gno(fset, f, f.Comments).(*gnolang.FileNode)
	return node, ok2
}

var numRe = regexp.MustCompile(`\d+`)

func normalize(e string) string {
	if i := strings.Index(e, ": "); i >= 0 {
		e = e[i+2:]
	}
	return numRe.ReplaceAllString(e, "N")
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

func percent(a, b int) float64 {
	if b == 0 {
		return 0
	}
	return 100 * float64(a) / float64(b)
}

// sweepTally is the vacuity sweep over corpus files the backend passes.
// Those files carry no specifications, so "verifies" there means only that
// nothing was found -- unless the bodies are reachable, in which case it
// also means the translation did not quietly assume its way out.
type sweepTally struct {
	files, bodies, inconclusive int
	dead, unread                []string
}

func (v *sweepTally) probeFile(path, vpr string, pure []string, facts *vacTypeFactSet, checkContracts bool, z3dir string) {
	v.files++
	if checkContracts {
		probeText, probes := vacuityProbeWithFacts(vpr, pure, facts)
		if len(probes) > 0 {
			cVac, cUnread, cWhy := vacuityVerdict(runBackend(probeText, z3dir), probes, nil)
			if cWhy != "" {
				v.inconclusive++
			}
			for _, name := range cVac {
				v.dead = append(v.dead, filepath.Base(path)+": "+name+" (contract)")
			}
			for _, name := range cUnread {
				v.unread = append(v.unread, filepath.Base(path)+": "+name+" (contract)")
			}
		}
	}
	// A panic makes the end unreachable by design, so the sweep ignores the
	// always-panicking set; only a contradiction that survives the panic
	// lines is a finding here (there is no NOPANIC clause to gate it).
	br := bodyVacuity(vpr, func(text string) string { return runBackend(text, z3dir) })
	if br.probes == 0 {
		return
	}
	v.bodies += br.probes
	if br.why != "" {
		v.inconclusive++
		return
	}
	for _, name := range br.vacuous {
		v.dead = append(v.dead, filepath.Base(path)+": "+name)
	}
	for _, name := range br.unread {
		v.unread = append(v.unread, filepath.Base(path)+": "+name)
	}
}

func (v *sweepTally) print() {
	fmt.Printf("vacuity sweep over the files the backend passes:\n")
	fmt.Printf("  %d files, %d bodies probed, %d files the probe could not be read from\n",
		v.files, v.bodies, v.inconclusive)
	if len(v.dead) == 0 && len(v.unread) == 0 && v.inconclusive == 0 {
		fmt.Printf("  every body can be run to its end, so none of those proofs is empty\n\n")
		return
	}
	if v.inconclusive > 0 {
		fmt.Printf("  %d probe(s) inconclusive -- vacuity could not be confirmed\n", v.inconclusive)
	}
	if len(v.dead) > 0 {
		fmt.Printf("  %d bodies nothing reaches the end of -- their proofs are about no execution:\n", len(v.dead))
		for _, d := range v.dead {
			fmt.Printf("      %s\n", d)
		}
	}
	if len(v.unread) > 0 {
		fmt.Printf("  %d the backend rejected before the body:\n", len(v.unread))
		for _, u := range v.unread {
			fmt.Printf("      %s\n", u)
		}
	}
	fmt.Println()
}

// pkgTally splits a package's refusals into the two kinds that mean
// different things: a callback with no contract is the author's half of
// the work, anything else is the translator's.
type pkgTally struct{ callbacks, other int }

func printPackages(pkgs map[string]*pkgTally) {
	var clean, annotatable int
	for _, p := range pkgs {
		if p.callbacks == 0 && p.other == 0 {
			clean++
		}
		if p.other == 0 {
			annotatable++
		}
	}
	fmt.Printf("packages:    %d\n", len(pkgs))
	fmt.Printf("  %d translate with no refusals at all\n", clean)
	fmt.Printf("  %d translate with no refusals once callback contracts are annotated\n", annotatable)
	fmt.Println()
}

// printProvenance records what produced a measure, so a figure in a
// document can be traced to the trees behind it. Without this the only
// way to date a number was to remember when it was run.
func printProvenance(root string) {
	fmt.Printf("gnoprove:    %s\n", ownRev())
	fmt.Printf("corpus:      %s  (%s)\n", describeRev(root), root)
	fmt.Println()
}

// ownRev is read once, at startup. A corpus measure runs for hours and
// prints a header per root, so asking git at print time labelled the r/
// numbers with a commit made after that run's binary was built.
var ownRev = sync.OnceValue(func() string { return describeRev(".") })

// describeRev names the commit a directory is at, or says it cannot tell.
func describeRev(dir string) string {
	out, err := exec.Command("git", "-C", dir, "rev-parse", "--short", "HEAD").Output()
	if err != nil {
		return "not a git checkout"
	}
	rev := strings.TrimSpace(string(out))
	// Scoped to dir: without a pathspec git reports the whole repository,
	// so every measure said "(modified)" because a sibling note was edited.
	// A warning that always fires is one you learn to read past.
	dirty, _ := exec.Command("git", "-C", dir, "status", "--porcelain", "--", ".").Output()
	if len(strings.TrimSpace(string(dirty))) > 0 {
		rev += " (modified)"
	}
	return rev
}

// cxModel is the part of a resolved Silicon counterexample gnoprove reads:
// the store, and the current and old heaps. Domains and labelled heaps are
// left unread.
type cxModel struct {
	store     []cxVar
	heap, old []cxField
}

type cxVar struct{ name, value, typ string }

type cxField struct{ ref, field, value, typ string }

var (
	cxVarRe   = regexp.MustCompile(`^Variable Name: (\S+), Value: (.*), Type: (.*)$`)
	cxFieldRe = regexp.MustCompile(`^Field Entry: (\S+)\.(\w+) --> \(Value: (.*), Type: (.*), Perm: [^,]*\)$`)
)

// parseModel reads the model Silicon prints under one error: lines from
// the one after the error up to the next error line or the end.
func parseModel(lines []string) cxModel {
	var m cxModel
	section := ""
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if strings.Contains(line, ".vpr@") || strings.HasPrefix(line, "Silicon found") {
			break
		}
		switch {
		case line == "Store:":
			section = "store"
			continue
		case line == "current Heap:":
			section = "heap"
			continue
		case line == "old Heap:":
			section = "old"
			continue
		case strings.HasSuffix(line, "Heap:"), line == "Domains:", line == "Functions:":
			section = ""
			continue
		}
		switch section {
		case "store":
			if v := cxVarRe.FindStringSubmatch(line); v != nil {
				m.store = append(m.store, cxVar{v[1], v[2], v[3]})
			}
		case "heap", "old":
			f := cxFieldRe.FindStringSubmatch(line)
			if f == nil {
				continue
			}
			e := cxField{f[1], f[2], f[3], f[4]}
			if section == "heap" {
				m.heap = append(m.heap, e)
			} else {
				m.old = append(m.old, e)
			}
		}
	}
	return m
}

type reasonCount struct {
	reason string
	n      int
}

// rankReasons orders refusal reasons by count, then by text, so two runs
// print the same table.
func rankReasons(reasons map[string]int) []reasonCount {
	ranked := make([]reasonCount, 0, len(reasons))
	for r, n := range reasons {
		ranked = append(ranked, reasonCount{r, n})
	}
	sort.Slice(ranked, func(i, j int) bool {
		if ranked[i].n != ranked[j].n {
			return ranked[i].n > ranked[j].n
		}
		return ranked[i].reason < ranked[j].reason
	})
	return ranked
}
