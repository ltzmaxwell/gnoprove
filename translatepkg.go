package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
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
	var files []*gnolang.FileNode
	var names []string
	var srcs [][]string
	var tis []*typeIndex
	var raws [][]byte
	var first []byte

	for _, path := range paths {
		src, err := os.ReadFile(path)
		if err != nil {
			return "", nil, err
		}
		src = normalizeSpecCommentPrefix(src)
		raws = append(raws, src)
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
		// One index per file: go/types checks the whole package either way,
		// but line and column repeat across its files.
		tis = append(tis, checkTypes(path, src))
		if first == nil {
			first = src
		}
	}
	if len(files) == 0 {
		return "", nil, fmt.Errorf("no .gno files")
	}
	desugarSources(files, srcs, tis)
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
	pkgCollisions := map[string]bool{}
	for i, path := range paths {
		for _, n := range packageGhostNames(path, raws[i]) {
			pkgGhosts[n] = true
		}
		for _, n := range packageCollisionNames(path, raws[i]) {
			pkgCollisions[n] = true
		}
	}
	mk := func() *translator {
		n := newTranslator(string(first), tis[0])
		n.pkg, n.safety, n.pkgImplied = packageName(first), safety, implied
		n.pkgGhostNames, n.pkgCollisionNames = pkgGhosts, pkgCollisions
		return n
	}
	havoc, need, writes, guardErrs, escapes, invReq, reContract, invKeep, contractNeed, invFree, reach, elemPaths, calleePaths, litTagCon, litShape, litEmitted, opaque, ownBodies, pkgRefused := analysePasses(mk, files, names, srcs, tis)

	t := mk()
	t.fieldSel = fieldSelectedTypes(tis)
	t.pkgRefused = pkgRefused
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
	t.nopanicCheckRaw(vpr)
	t.nopanicCheckGhost(vpr)
	t.nopanicCheckSpec()
	t.vprMeasures = measuresOf(vpr)
	t.errs = append(t.errs, guardErrs...)
	return vpr, t, nil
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

// normalizeSpecCommentPrefix rewrites leading `//@` spec comments to `// @`
// (preserving indentation and line numbers) so a missing space never silently
// drops a specification clause.
func normalizeSpecCommentPrefix(src []byte) []byte {
	if !strings.Contains(string(src), "//@") {
		return src
	}
	lines := strings.Split(string(src), "\n")
	changed := false
	for i, l := range lines {
		trim := strings.TrimLeft(l, " \t")
		if strings.HasPrefix(trim, "//@") {
			indent := l[:len(l)-len(trim)]
			lines[i] = indent + "// @" + trim[len("//@"):]
			changed = true
		}
	}
	if !changed {
		return src
	}
	return []byte(strings.Join(lines, "\n"))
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
