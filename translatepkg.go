package main

import (
	"cmp"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
)

// translateDo is the body of translatePackage, split out so a test can swap
// it for one that blocks and prove the timeout (see translate_limit_test.go).
var translateDo = translatePackageDo

// translatePackage reads a package's .gno files and emits Viper IVL. It is
// the whole front-end minus the backend, which is what a test can run: a
// translation takes milliseconds, and Silicon takes minutes. Because a
// translation is milliseconds, the front-end is bounded by translateLimit: a
// package that does not finish has hit a bug, and the gate must fail fast on
// it (boards2's 22-file package spun hours) instead of hanging the run.
//
// The returned translator carries what the caller needs to report -- the
// refusals, the premises, what was assumed -- so nothing has to be parsed
// back out of the text.
func translatePackage(paths []string, safety bool) (vpr string, t *translator, err error) {
	type result struct {
		vpr string
		t   *translator
		err error
	}
	done := make(chan result, 1)
	go func() {
		v, tr, e := translateDo(paths, safety)
		done <- result{v, tr, e}
	}()
	select {
	case r := <-done:
		return r.vpr, r.t, r.err
	case <-time.After(translateLimit()):
		// The goroutine keeps running until the process exits; the caller
		// turns this error into a fatal and exits, killing it.
		return "", nil, fmt.Errorf("translation did not finish in %s (%d files): a front-end bug, not a package to split",
			translateLimit(), len(paths))
	}
}

// translatePackageDo is the translatePackage body, without the timeout.
func translatePackageDo(paths []string, safety bool) (string, *translator, error) {
	drop, dropped := map[string]bool{}, []string(nil)
	for {
		vpr, t, err := translateWithout(paths, safety, drop)
		if err != nil {
			return vpr, t, err
		}
		before := len(drop)
		for _, k := range slices.Sorted(maps.Keys(t.refusedInvs)) {
			if !drop[k] {
				drop[k] = true
				dropped = append(dropped, t.refusedInvs[k])
			}
		}
		if len(drop) == before {
			t.errs = append(dropped, t.errs...)
			return vpr, t, nil
		}
	}
}

// translateWithout translates the package as if the invariants in drop, which
// an earlier translation refused, were not written.
func translateWithout(paths []string, safety bool, drop map[string]bool) (_ string, _ *translator, err error) {
	var files []*gnolang.FileNode
	defer func() {
		switch r := recover().(type) {
		case nil:
		case unlistedKind:
			err = fmt.Errorf("%s%w", r.at(files, paths), r)
		default:
			panic(r)
		}
	}()
	var names []string
	var srcs [][]string
	var raws [][]byte
	var unread [][]string
	var first []byte

	for _, path := range paths {
		src, err := os.ReadFile(path)
		if err != nil {
			return "", nil, err
		}
		raws = append(raws, normalizeSpecCommentPrefix(src))
		unread = append(unread, unreadRules(src))
	}
	if err := onePackage(paths, raws); err != nil {
		return "", nil, err
	}
	raws, tis := inPlainGno(paths, raws)
	for _, ti := range tis {
		if err := cmp.Or(plainReceivers(ti), loopsInLibraries(ti)); err != nil {
			return "", nil, err
		}
	}
	for i, ti := range tis {
		if ti != nil {
			ti.misplaced = append(ti.misplaced, unread[i]...)
		}
	}
	for i, path := range paths {
		src := raws[i]
		fs := token.NewFileSet()
		astFile, err := parser.ParseFile(fs, path, src, parser.ParseComments)
		if err != nil {
			return "", nil, err
		}
		if gerr := checkGenericsAST(fs, path, astFile); gerr != nil {
			return "", nil, gerr
		}
		fn, err := go2gnoSafe(fs, path, astFile)
		if err != nil {
			return "", nil, err
		}
		files = append(files, fn)
		names = append(names, filepath.Base(path))
		srcs = append(srcs, strings.Split(string(src), "\n"))
		if first == nil {
			first = src
		}
	}
	if len(files) == 0 {
		return "", nil, fmt.Errorf("no .gno files")
	}
	desugarSources(files, srcs, tis)
	blankInvariants(srcs, drop)
	first = []byte(strings.Join(srcs[0], "\n"))

	// A module an import implies covers the whole package, as in -report.
	var implied []string
	for _, path := range paths {
		for _, m := range dirImplied(filepath.Dir(path)) {
			if !slices.Contains(implied, m) {
				implied = append(implied, m)
			}
		}
	}
	// Ghost names are package-wide: a sibling file's declaration counts even
	// when its text is not translated here (T179). Read before any pass.
	pkgGhosts := map[string]bool{}
	for i, path := range paths {
		for _, n := range packageGhostNames(path, raws[i]) {
			pkgGhosts[n] = true
		}
	}
	home := declaredPkgPath(paths)
	if home == "" {
		_, home = excerptOf(paths)
	}
	library := isLibPath(home)
	mk := func() *translator {
		n := newTranslator(string(first), tis[0])
		n.pkg, n.safety, n.pkgImplied = packageName(first), safety, implied
		n.pkgGhostNames = pkgGhosts
		n.library, n.dropInvs = library, drop
		return n
	}
	havoc, need, writes, guardErrs, escapes, invReq, reContract, invKeep, contractNeed, invFree, reach, elemPaths, calleePaths, litTagCon, litShape, litEmitted, opaque, ownBodies, pkgRefused := analysePasses(mk, files, names, srcs, tis)

	t := mk()
	t.fieldSel = fieldSelectedTypes(tis)
	t.pkgRefused = pkgRefused
	t.written = writtenIn(tis)
	t.opaqueSet = opaque
	t.ownBodies = ownBodies
	t.reentrantHavoc, t.globalNeed, t.globalWrit, t.escapes, t.invReq, t.reContract = havoc, need, writes, escapes, invReq, reContract
	t.globalPathTerms = elemPaths
	t.calleePathTerms = calleePaths
	t.contractNeed = contractNeed
	t.invKeep = invKeep
	t.invFree, t.reentReach = invFree, reach
	t.litTagCon, t.litShape = litTagCon, litShape
	t.litEmitted = litEmitted
	vpr := t.Package(files, names, srcs, tis)
	if autoFold {
		vpr = applyAutoFold(vpr)
	}
	t.refuseSealedNamed(tis)
	t.refuseOwedUnnamed(t.entryRequires(paths, vpr))
	t.refuseOwedStarts(paths)
	t.refuseRuledStarts(paths)
	if t.stringKeyRule != nil && t.wideKeyMap != nil {
		t.errorf(*t.stringKeyRule, "unsupported: a forall over strings is taken as given and triggered by the key of a map, and a %s here has lists of numbers for keys, which the model writes as strings are", t.wideKeyMap)
	}
	t.refuseLostContracts()
	t.refuseMacros(vpr)
	t.nopanicCheckRaw(vpr)
	t.nopanicCheckGhost(vpr)
	t.nopanicCheckSpec()
	t.vprMeasures = measuresOf(vpr)
	t.errs = append(t.errs, guardErrs...)
	for _, p := range havoc[latchPremiseKey] {
		if !slices.Contains(t.premises, p) {
			t.premises = append(t.premises, p)
		}
	}
	return vpr, t, nil
}

// blankInvariants empties the line of each file-level invariant in drop, so no
// pass reads it and every other line keeps its number.
func blankInvariants(srcs [][]string, drop map[string]bool) {
	for _, lines := range srcs {
		for i, line := range lines {
			rest, ok := strings.CutPrefix(line, "// @")
			if !ok {
				continue
			}
			clause, ok := strings.CutPrefix(strings.TrimSpace(rest), "invariant ")
			if !ok {
				continue
			}
			key := strings.TrimSpace(clause)
			if m := typeInvRe.FindStringSubmatch(key); m != nil {
				key = typeInv{typ: m[1], binder: m[2], clause: m[3]}.key()
			}
			if drop[key] {
				lines[i] = ""
			}
		}
	}
}

// refusals is what the translator would print: one line per construct it
// would not guess at, without the file name.
func (t *translator) refusals() []string {
	out := make([]string, 0, len(t.errs))
	for _, e := range t.errs {
		out = append(out, e)
	}
	return out
}

// normalizeSpecCommentPrefix rewrites leading `//@`, `//  @` and `//<tab>@`
// spec comments to `// @` (preserving indentation and line numbers) so a
// missing or extra space never silently drops a specification clause.
func normalizeSpecCommentPrefix(src []byte) []byte {
	lines := strings.Split(string(src), "\n")
	changed := spaceAfterSlashes(lines)
	if joinFileClauses(lines) {
		changed = true
	}
	if !changed {
		return src
	}
	return []byte(strings.Join(lines, "\n"))
}

func spaceAfterSlashes(lines []string) (changed bool) {
	st := &lexState{}
	for i, l := range lines {
		quoted := st.inRaw || st.inBlock // a string's own text is not a comment
		advanceLex(st, l, 0)
		if quoted {
			continue
		}
		trim := strings.TrimLeft(l, " \t")
		text, ok := strings.CutPrefix(trim, "//")
		if !ok || strings.HasPrefix(text, " @") {
			continue
		}
		if text = strings.TrimLeft(text, " \t"); strings.HasPrefix(text, "@") {
			lines[i] = l[:len(l)-len(trim)] + "// " + text
			changed = true
		}
	}
	return changed
}

// joinFileClauses puts a wrapped margin-level invariant or rule on its first
// line: its readers take one line each, and dropped the rest. Plain comments
// and blank lines between do not end it. The lines it came from become plain
// comments, so every line keeps its number.
func joinFileClauses(lines []string) bool {
	rests := fileRuleRests(lines)
	for _, i := range slices.Sorted(maps.Keys(rests)) {
		head := rests[i]
		lines[head] = "// @ " + stripComments(specClauseText(lines[head])) + " " + specClauseText(lines[i])
		lines[i] = "//"
	}
	return len(rests) > 0
}

// fileRuleRests maps each line that goes on a margin-level invariant or rule to
// the line it begins on. What joins them and what looks for lost lines share it.
func fileRuleRests(lines []string) map[int]int {
	rests, head := map[int]int{}, -1
	st := &lexState{}
	for i, l := range lines {
		quoted := st.inRaw || st.inBlock
		advanceLex(st, l, 0)
		if quoted || !strings.HasPrefix(l, "// @") {
			if text := strings.TrimSpace(l); quoted || text != "" && !strings.HasPrefix(text, "//") || strings.HasPrefix(text, "// @") {
				head = -1
			}
			continue
		}
		clause := specClauseText(l)
		if _, use := parseUse(clause); use || opensClause(clause) || fileClause(clause) {
			head = -1
			if fileClause(clause) {
				head = i
			}
			continue
		}
		if head >= 0 {
			rests[i] = head
		}
	}
	return rests
}

// checkGenericsAST rejects Go generic functions and types before Go2Gno strips
// their type parameters and maps type parameter names to Ref.
func checkGenericsAST(fset *token.FileSet, path string, f *ast.File) error {
	for _, d := range f.Decls {
		switch x := d.(type) {
		case *ast.FuncDecl:
			if x.Type != nil && x.Type.TypeParams != nil && len(x.Type.TypeParams.List) > 0 {
				return fmt.Errorf("%s:%d: generic function %s is unsupported (Gno does not support type parameters)",
					path, fset.Position(x.Pos()).Line, x.Name.Name)
			}
		case *ast.GenDecl:
			for _, spec := range x.Specs {
				if ts, ok := spec.(*ast.TypeSpec); ok && ts.TypeParams != nil && len(ts.TypeParams.List) > 0 {
					return fmt.Errorf("%s:%d: generic type %s is unsupported (Gno does not support type parameters)",
						path, fset.Position(ts.Pos()).Line, ts.Name.Name)
				}
			}
		default:
			unlisted(x, kAny) // no other declaration there is
		}
	}
	return nil
}

// go2gnoSafe wraps gnolang.Go2Gno in a recover so Go syntax that Gno rejects
// via panic (chan, select, go, ~) surfaces as a normal error across CLI, -needs,
// and -lsp instead of crashing the process.
func go2gnoSafe(fset *token.FileSet, path string, f *ast.File) (fn *gnolang.FileNode, err error) {
	defer func() {
		if r := recover(); r != nil {
			fn = nil
			err = fmt.Errorf("%s: unsupported Gno syntax: %v", path, r)
		}
	}()
	node, ok := gnolang.Go2Gno(fset, f, f.Comments).(*gnolang.FileNode)
	if !ok {
		return nil, fmt.Errorf("not a Gno file: %s", path)
	}
	return node, nil
}
