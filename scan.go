package main

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// ScanFinding represents one advisory zero-spec AST heuristic finding
// detected by `gnoprove -scan` (also surfaced live by `gnoprove -lsp`).
// Pure AST pattern matches are capped below HIGH (MEDIUM or LOW only) so
// heuristic noise is never confused with a formal proof failure.
type ScanFinding struct {
	RuleID   string `json:"rule_id"`
	Severity string `json:"severity"` // MEDIUM, LOW (pure AST heuristics never emit HIGH)
	File     string `json:"file"`
	Line     int    `json:"line"`
	Column   int    `json:"column,omitempty"`
	Func     string `json:"func"`
	Message  string `json:"message"`
	Hint     string `json:"hint,omitempty"`
}

// ScanReport summarizes an advisory `gnoprove -scan` run.
type ScanReport struct {
	Version    string        `json:"version"`
	Advisory   bool          `json:"advisory"`
	Disclaimer string        `json:"disclaimer"`
	Target     string        `json:"target"`
	Files      int           `json:"files"`
	High       int           `json:"high"`
	Medium     int           `json:"medium"`
	Low        int           `json:"low"`
	Findings   []ScanFinding `json:"findings"`
}

// scanTarget runs zero-spec Gno smart-contract security & DoS checks over a
// single .gno file or package directory (pure AST, sub-50ms, no Docker needed).
func scanTarget(target string) (_ *ScanReport, err error) {
	defer func() {
		switch r := recover().(type) {
		case nil:
		case unlistedKind:
			err = r
		default:
			panic(r)
		}
	}()
	info, err := os.Stat(target)
	if err != nil {
		return nil, fmt.Errorf("scan stat %s: %w", target, err)
	}
	var paths []string
	if info.IsDir() {
		paths, err = filesOf(target, codeFile)
		if err != nil {
			return nil, fmt.Errorf("scan readdir %s: %w", target, err)
		}
	} else {
		paths = []string{target}
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("scan: no non-test .gno files in %s", target)
	}

	fset := token.NewFileSet()
	type parsed struct {
		path string
		file *ast.File
	}
	var files []parsed
	pkgVars := map[string]bool{}
	pkgMapOrSliceVars := map[string]bool{}
	pkgTreeVars := map[string]bool{}
	pkgFuncs := map[string][]*ast.FuncDecl{} // "f" for funcs, ".m" for methods

	for _, p := range paths {
		af, err := parser.ParseFile(fset, p, nil, parser.ParseComments)
		if err != nil {
			return nil, fmt.Errorf("scan parse %s: %w", p, err)
		}
		files = append(files, parsed{path: p, file: af})
		for _, d := range af.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok && fd.Name != nil && fd.Body != nil {
				key := fd.Name.Name
				if fd.Recv != nil {
					key = "." + key
				}
				pkgFuncs[key] = append(pkgFuncs[key], fd)
			}
			gd, ok := d.(*ast.GenDecl)
			if !ok || gd.Tok != token.VAR {
				continue
			}
			for _, sp := range gd.Specs {
				vs, ok := sp.(*ast.ValueSpec)
				if !ok {
					continue
				}
				for i, nm := range vs.Names {
					pkgVars[nm.Name] = true
					if isMapOrSliceExprOrType(vs.Type, exprAt(vs.Values, i)) {
						pkgMapOrSliceVars[nm.Name] = true
					}
					if isTreeExprOrType(vs.Type, exprAt(vs.Values, i)) {
						pkgTreeVars[nm.Name] = true
					}
				}
			}
		}
	}

	rep := &ScanReport{
		Version:    proverVersion(),
		Advisory:   true,
		Disclaimer: "advisory AST pattern heuristics — not formal proofs",
		Target:     filepath.ToSlash(target),
		Files:      len(files),
		Findings:   []ScanFinding{},
	}

	add := func(f ScanFinding) {
		// Pure AST pattern matches never emit HIGH.
		if f.Severity == "HIGH" {
			f.Severity = "MEDIUM"
		}
		rep.Findings = append(rep.Findings, f)
		switch f.Severity {
		case "MEDIUM":
			rep.Medium++
		default:
			rep.Low++
		}
	}

	for _, pf := range files {
		relFile := filepath.ToSlash(pf.path)
		for _, d := range pf.file.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Body == nil || fd.Name == nil {
				continue
			}
			fnName := fd.Name.Name
			if fd.Recv != nil && len(fd.Recv.List) > 0 {
				if rn := recvTypeName(fd.Recv.List[0].Type); rn != "" {
					fnName = rn + "." + fnName
				}
			}
			isExported := ast.IsExported(fd.Name.Name)
			curParam, isCrossing := realmCurParam(fd)
			hasAuthCall := bodyHasAuthCheck(fd.Body, curParam, pkgFuncs, map[*ast.FuncDecl]bool{fd: true})
			hasZeroGuard := bodyHasZeroGuard(fd.Body)

			// Track comma-ok type assertions (`v, ok := x.(T)`) so they are NOT flagged.
			safeAsserts := map[*ast.TypeAssertExpr]bool{}
			// Track uninitialized local maps (`var m map[K]V`).
			nilMaps := map[string]bool{}
			writesPkgVar := false
			firstPkgWritePos := token.NoPos
			wrote := func(e ast.Expr) { // e, or an element or a field of it
				if id := rootIdent(e); id != "" && pkgVars[id] && !writesPkgVar {
					writesPkgVar = true
					firstPkgWritePos = e.Pos()
				}
			}

			ast.Inspect(fd.Body, func(n ast.Node) bool {
				switch x := n.(type) {
				case *ast.AssignStmt:
					if len(x.Lhs) == 2 && len(x.Rhs) == 1 {
						if ta, ok := x.Rhs[0].(*ast.TypeAssertExpr); ok {
							safeAsserts[ta] = true
						}
					}
					for _, lhs := range x.Lhs {
						wrote(lhs)
						if id, ok := lhs.(*ast.Ident); ok {
							if nilMaps[id.Name] {
								delete(nilMaps, id.Name)
							}
						}
						if idx, ok := lhs.(*ast.IndexExpr); ok {
							if id, ok := idx.X.(*ast.Ident); ok && nilMaps[id.Name] {
								pos := fset.Position(idx.Pos())
								add(ScanFinding{
									RuleID:   "nil_map_write_risk",
									Severity: "MEDIUM",
									File:     relFile,
									Line:     pos.Line,
									Column:   pos.Column,
									Func:     fnName,
									Message:  fmt.Sprintf("possible write to nil local map %q declared without make()", id.Name),
									Hint:     "Initialize the map with make(map[...]) before writing keys.",
								})
							}
						}
					}
					// Rule 4: blanking error return on critical calls (`_, _ := ...` or `x, _ := ...`).
					if len(x.Lhs) >= 2 && len(x.Rhs) == 1 {
						if lastID, ok := x.Lhs[len(x.Lhs)-1].(*ast.Ident); ok && lastID.Name == "_" {
							if call, ok := x.Rhs[0].(*ast.CallExpr); ok {
								if cname := scanCallName(call); isErrorCriticalCall(cname) {
									pos := fset.Position(call.Pos())
									add(ScanFinding{
										RuleID:   "unchecked_error_return",
										Severity: "MEDIUM",
										File:     relFile,
										Line:     pos.Line,
										Column:   pos.Column,
										Func:     fnName,
										Message:  fmt.Sprintf("ignored error return from %s()", cname),
										Hint:     "Check and handle the returned error instead of assigning it to `_`.",
									})
								}
							}
						}
					}

				case *ast.ValueSpec:
					if _, isMap := x.Type.(*ast.MapType); isMap && len(x.Values) == 0 {
						for _, nm := range x.Names {
							nilMaps[nm.Name] = true
						}
					}

				case *ast.TypeSwitchStmt:
					// `switch v := x.(type)` is safe.
					if as, ok := x.Assign.(*ast.AssignStmt); ok && len(as.Rhs) == 1 {
						if ta, ok := as.Rhs[0].(*ast.TypeAssertExpr); ok {
							safeAsserts[ta] = true
						}
					}
					if es, ok := x.Assign.(*ast.ExprStmt); ok {
						if ta, ok := es.X.(*ast.TypeAssertExpr); ok {
							safeAsserts[ta] = true
						}
					}

				case *ast.TypeAssertExpr:
					// Rule 1: unchecked single-value type assertion `v.(T)` (panics on mismatch).
					// Advisory LOW: idiomatic on internal avl.Tree stores whose type invariant is maintained by the package.
					if x.Type != nil && !safeAsserts[x] {
						pos := fset.Position(x.Pos())
						add(ScanFinding{
							RuleID:   "unchecked_type_assert",
							Severity: "LOW",
							File:     relFile,
							Line:     pos.Line,
							Column:   pos.Column,
							Func:     fnName,
							Message:  fmt.Sprintf("unchecked type assertion `%s` will panic if dynamic type differs", scanExprStr(fset, x)),
							Hint:     "Use the comma-ok form `v, ok := x.(T)` or prove the dynamic type invariant with gnoprove.",
						})
					}

				case *ast.IncDecStmt:
					wrote(x.X)

				case *ast.CallExpr:
					if id, ok := x.Fun.(*ast.Ident); ok && (id.Name == "delete" || id.Name == "copy") && len(x.Args) > 0 {
						wrote(x.Args[0])
					}
					// Track tree/mutator calls on package-level storage variables.
					if sel, ok := x.Fun.(*ast.SelectorExpr); ok {
						if recvID, ok := sel.X.(*ast.Ident); ok && pkgVars[recvID.Name] {
							if isMutatingMethod(sel.Sel.Name) && !writesPkgVar {
								writesPkgVar = true
								firstPkgWritePos = x.Pos()
							}
						}
						// Rule 2a: unbounded avl/bptree Iterate("", "", cb) inside exported entry/Render.
						if isExported && (sel.Sel.Name == "Iterate" || sel.Sel.Name == "ReverseIterate") && len(x.Args) == 3 {
							if isEmptyStrLit(x.Args[0]) && isEmptyStrLit(x.Args[1]) && isUnboundedIterCb(x.Args[2]) {
								pos := fset.Position(x.Pos())
								add(ScanFinding{
									RuleID:   "unbounded_iteration_dos",
									Severity: "MEDIUM",
									File:     relFile,
									Line:     pos.Line,
									Column:   pos.Column,
									Func:     fnName,
									Message:  fmt.Sprintf("unbounded full-tree %s(\"\", \"\", ...) in exported %s risks gas-limit DoS as state grows", sel.Sel.Name, fnName),
									Hint:     "Use IterateByOffset / ReverseIterateByOffset with a capped page size or stop early on a bounded counter.",
								})
							}
						}
					}

				case *ast.RangeStmt:
					for _, e := range storeSites(x) {
						wrote(e)
					}
					// Rule 2b: unbounded `for range` over a package-level slice/map in an exported entry.
					if isExported {
						if id, ok := x.X.(*ast.Ident); ok && pkgMapOrSliceVars[id.Name] && !blockHasEarlyExit(x.Body) {
							pos := fset.Position(x.Pos())
							add(ScanFinding{
								RuleID:   "unbounded_iteration_dos",
								Severity: "LOW",
								File:     relFile,
								Line:     pos.Line,
								Column:   pos.Column,
								Func:     fnName,
								Message:  fmt.Sprintf("unbounded loop over package-level collection %q in exported %s without break/pagination", id.Name, fnName),
								Hint:     "Bound iteration with a page offset/limit or prove collection size is statically bounded.",
							})
						}
					}

				case *ast.BinaryExpr:
					// Rule 5: integer division/modulo by non-constant without zero guard.
					if (x.Op == token.QUO || x.Op == token.REM) && !isNonZeroConst(x.Y) && !hasZeroGuard {
						pos := fset.Position(x.Pos())
						add(ScanFinding{
							RuleID:   "unguarded_div_zero",
							Severity: "LOW",
							File:     relFile,
							Line:     pos.Line,
							Column:   pos.Column,
							Func:     fnName,
							Message:  fmt.Sprintf("division/modulo by non-constant `%s` with no zero check in %s", scanExprStr(fset, x.Y), fnName),
							Hint:     "Guard divisor != 0 before dividing or verify with `gnoprove -verify -vacuity` + `// @ nopanic`.",
						})
					}

				case *ast.ForStmt: // its condition may be the page limit: no rule looks at it
				default:
					unlisted(n, kWrites|kLoops) // only what a rule above asks about; the parts are visited
				}
				return true
			})

			// Rule 6: exported crossing function mutates package state with no visible caller/auth check.
			if isExported && isCrossing && writesPkgVar && !hasAuthCall {
				pos := fset.Position(firstPkgWritePos)
				add(ScanFinding{
					RuleID:   "unauthenticated_state_write",
					Severity: "MEDIUM",
					File:     relFile,
					Line:     pos.Line,
					Column:   pos.Column,
					Func:     fnName,
					Message:  fmt.Sprintf("exported crossing function %s mutates package state with no visible caller/authorization check", fnName),
					Hint:     "Verify caller identity (e.g. `cur.Previous().Address()`, `ownable.AssertOwnedBy`, `accesscontrol.HasRole`) or add a `// @ rule` authorization contract.",
				})
			}
		}
	}

	sort.Slice(rep.Findings, func(i, j int) bool {
		if rep.Findings[i].File != rep.Findings[j].File {
			return rep.Findings[i].File < rep.Findings[j].File
		}
		if rep.Findings[i].Line != rep.Findings[j].Line {
			return rep.Findings[i].Line < rep.Findings[j].Line
		}
		return rep.Findings[i].RuleID < rep.Findings[j].RuleID
	})
	return rep, nil
}

func exprAt(xs []ast.Expr, i int) ast.Expr {
	if i < len(xs) {
		return xs[i]
	}
	return nil
}

func isMapOrSliceExprOrType(typ ast.Expr, val ast.Expr) bool {
	switch typ.(type) {
	case *ast.MapType, *ast.ArrayType:
		return true
	default:
		unlisted(typ, 0) // the value may say it; -scan only gives hints
	}
	if cl, ok := val.(*ast.CompositeLit); ok {
		switch cl.Type.(type) {
		case *ast.MapType, *ast.ArrayType:
			return true
		default:
			unlisted(cl.Type, 0) // as above
		}
	}
	if call, ok := val.(*ast.CallExpr); ok {
		if id, ok := call.Fun.(*ast.Ident); ok && id.Name == "make" && len(call.Args) > 0 {
			switch call.Args[0].(type) {
			case *ast.MapType, *ast.ArrayType:
				return true
			default:
				unlisted(call.Args[0], 0) // as above
			}
		}
	}
	return false
}

func isTreeExprOrType(typ ast.Expr, val ast.Expr) bool {
	if call, ok := val.(*ast.CallExpr); ok {
		if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
			if sel.Sel.Name == "NewTree" || strings.HasPrefix(sel.Sel.Name, "NewBPTree") {
				return true
			}
		}
	}
	if se, ok := typ.(*ast.StarExpr); ok {
		typ = se.X
	}
	if sel, ok := typ.(*ast.SelectorExpr); ok && (sel.Sel.Name == "Tree" || sel.Sel.Name == "BPTree") {
		return true
	}
	return false
}

// realmCurParam reports whether fd's first parameter has type `realm`
// (crossing function) and returns its identifier name if named and not `_`.
func realmCurParam(fd *ast.FuncDecl) (string, bool) {
	if fd.Type == nil || fd.Type.Params == nil || len(fd.Type.Params.List) == 0 {
		return "", false
	}
	first := fd.Type.Params.List[0]
	id, ok := first.Type.(*ast.Ident)
	if !ok || id.Name != "realm" {
		return "", false
	}
	if len(first.Names) > 0 && first.Names[0] != nil && first.Names[0].Name != "_" {
		return first.Names[0].Name, true
	}
	return "", true
}

func exprPassesIdent(e ast.Expr, name string) bool {
	switch x := e.(type) {
	case *ast.Ident:
		return x.Name == name
	case *ast.CallExpr:
		// Recognize `cross(cur)` wrapper.
		if fn, ok := x.Fun.(*ast.Ident); ok && fn.Name == "cross" && len(x.Args) == 1 {
			if arg, ok := x.Args[0].(*ast.Ident); ok && arg.Name == name {
				return true
			}
		}
	default:
		unlisted(x, 0) // false: no check is seen, so the warning stays
	}
	return false
}

// bodyHasAuthCheck reports whether body checks its caller. Passing cur on
// counts only when the callee is outside this package or itself checks it;
// a height guard counts only in the genesis-only shape (genesisGuard).
func bodyHasAuthCheck(body *ast.BlockStmt, curParam string, pkgFuncs map[string][]*ast.FuncDecl, seen map[*ast.FuncDecl]bool) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		if found {
			return false
		}
		switch x := n.(type) {
		case *ast.CallExpr:
			if curParam != "" {
				for i, arg := range x.Args {
					if exprPassesIdent(arg, curParam) && delegationChecks(x, i, pkgFuncs, seen) {
						found = true
						return false
					}
				}
			}
		case *ast.SelectorExpr:
			nm := strings.ToLower(x.Sel.Name)
			if nm == "previous" || nm == "origincaller" || nm == "assertorigincall" ||
				nm == "ownedby" || nm == "assertownedby" || nm == "assertcallerisowner" ||
				nm == "hasrole" || nm == "hasaccount" || nm == "isadmin" || nm == "assertadmin" ||
				strings.Contains(nm, "owner") || strings.Contains(nm, "auth") || strings.Contains(nm, "admin") {
				found = true
				return false
			}
		case *ast.Ident:
			nm := strings.ToLower(x.Name)
			if strings.HasPrefix(nm, "assertis") || strings.HasPrefix(nm, "assertowner") ||
				strings.HasPrefix(nm, "onlyowner") || strings.HasPrefix(nm, "requireowner") ||
				strings.HasPrefix(nm, "checkauth") || strings.HasPrefix(nm, "isadmin") {
				found = true
				return false
			}
		default:
			unlisted(n, 0) // no check is seen, so the warning stays; the parts are visited
		}
		return true
	})
	return found || genesisGuard(body)
}

// delegationChecks reports whether handing cur to call's argument i delegates
// the caller check: a callee outside the package (no same-named decl here) is
// trusted, a same-package one (any method of that name) must check the
// parameter it receives.
func delegationChecks(call *ast.CallExpr, i int, pkgFuncs map[string][]*ast.FuncDecl, seen map[*ast.FuncDecl]bool) bool {
	var name string
	switch fn := call.Fun.(type) {
	case *ast.Ident:
		name = fn.Name
		if len(pkgFuncs[name]) == 0 {
			return false // a local func value or builtin: nothing to trust
		}
	case *ast.SelectorExpr:
		name = "." + fn.Sel.Name
		if len(pkgFuncs[name]) == 0 {
			return true // another package's function or method
		}
	default:
		return false
	}
	for _, fd := range pkgFuncs[name] {
		if seen[fd] {
			return false
		}
		pname := paramNameAt(fd, i)
		if pname == "" {
			return false
		}
		seen[fd] = true
		ok := bodyHasAuthCheck(fd.Body, pname, pkgFuncs, seen)
		delete(seen, fd)
		if !ok {
			return false
		}
	}
	return true
}

// paramNameAt is the name of fd's i-th parameter, "" if unnamed or `_`.
func paramNameAt(fd *ast.FuncDecl, i int) string {
	if fd.Type == nil || fd.Type.Params == nil {
		return ""
	}
	k := 0
	for _, f := range fd.Type.Params.List {
		n := len(f.Names)
		if n == 0 {
			n = 1
		}
		if i < k+n {
			if len(f.Names) == 0 || f.Names[i-k].Name == "_" {
				return ""
			}
			return f.Names[i-k].Name
		}
		k += n
	}
	return ""
}

// genesisGuard: a top-level `if runtime.ChainHeight() > 0 { panic(...) }`
// (or != 0, >= 1, mirrored), so the body only runs at chain start.
func genesisGuard(body *ast.BlockStmt) bool {
	var heightVars map[string]bool
	isHeight := func(e ast.Expr) bool {
		if id, ok := e.(*ast.Ident); ok {
			return heightVars[id.Name]
		}
		c, ok := e.(*ast.CallExpr)
		if !ok || len(c.Args) != 0 {
			return false
		}
		sel, ok := c.Fun.(*ast.SelectorExpr)
		return ok && sel.Sel.Name == "ChainHeight"
	}
	lit := func(e ast.Expr, v string) bool {
		b, ok := e.(*ast.BasicLit)
		return ok && b.Kind == token.INT && b.Value == v
	}
	heightVars = map[string]bool{} // `h := runtime.ChainHeight()` before the if
	for _, st := range body.List {
		if as, ok := st.(*ast.AssignStmt); ok && len(as.Lhs) == 1 && len(as.Rhs) == 1 {
			if id, ok := as.Lhs[0].(*ast.Ident); ok {
				heightVars[id.Name] = isHeight(as.Rhs[0])
			}
		}
		ifs, ok := st.(*ast.IfStmt)
		if !ok || ifs.Init != nil || ifs.Else != nil {
			continue
		}
		be, ok := ifs.Cond.(*ast.BinaryExpr)
		if !ok {
			continue
		}
		nonzero := false
		switch {
		case isHeight(be.X):
			nonzero = (be.Op == token.GTR || be.Op == token.NEQ) && lit(be.Y, "0") || be.Op == token.GEQ && lit(be.Y, "1")
		case isHeight(be.Y):
			nonzero = (be.Op == token.LSS || be.Op == token.NEQ) && lit(be.X, "0") || be.Op == token.LEQ && lit(be.X, "1")
		}
		if !nonzero || len(ifs.Body.List) == 0 {
			continue
		}
		if es, ok := ifs.Body.List[len(ifs.Body.List)-1].(*ast.ExprStmt); ok {
			if c, ok := es.X.(*ast.CallExpr); ok {
				if id, ok := c.Fun.(*ast.Ident); ok && id.Name == "panic" {
					return true
				}
			}
		}
	}
	return false
}

func bodyHasZeroGuard(body *ast.BlockStmt) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		if found {
			return false
		}
		be, ok := n.(*ast.BinaryExpr)
		if !ok {
			return true
		}
		if be.Op == token.EQL || be.Op == token.NEQ || be.Op == token.GTR || be.Op == token.LEQ || be.Op == token.LSS || be.Op == token.GEQ {
			if isZeroLit(be.X) || isZeroLit(be.Y) {
				found = true
				return false
			}
		}
		return true
	})
	return found
}

func isZeroLit(e ast.Expr) bool {
	b, ok := e.(*ast.BasicLit)
	return ok && b.Kind == token.INT && b.Value == "0"
}

func isNonZeroConst(e ast.Expr) bool {
	b, ok := e.(*ast.BasicLit)
	return ok && b.Kind == token.INT && b.Value != "0"
}

func isEmptyStrLit(e ast.Expr) bool {
	b, ok := e.(*ast.BasicLit)
	return ok && b.Kind == token.STRING && (b.Value == `""` || b.Value == "``")
}

// isUnboundedIterCb reports whether an avl/bptree Iterate callback literal
// never returns `true` (meaning it unconditionally traverses the entire tree).
func isUnboundedIterCb(e ast.Expr) bool {
	fl, ok := e.(*ast.FuncLit)
	if !ok || fl.Body == nil {
		return false
	}
	returnsNonFalse := false
	ast.Inspect(fl.Body, func(n ast.Node) bool {
		ret, ok := n.(*ast.ReturnStmt)
		if !ok {
			return true
		}
		if len(ret.Results) == 1 {
			if id, ok := ret.Results[0].(*ast.Ident); ok && id.Name == "false" {
				return true
			}
			returnsNonFalse = true
			return false
		}
		return true
	})
	return !returnsNonFalse
}

func blockHasEarlyExit(body *ast.BlockStmt) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		if found {
			return false
		}
		switch x := n.(type) {
		case *ast.BranchStmt:
			if x.Tok == token.BREAK {
				found = true
				return false
			}
		case *ast.ReturnStmt:
			found = true
			return false
		default:
			unlisted(n, 0) // no way out is seen, so the warning stays; the parts are visited
		}
		return true
	})
	return found
}

func isMutatingMethod(name string) bool {
	switch name {
	case "Set", "Remove", "Delete", "Add", "Append", "Push", "Pop", "Clear", "Reset", "Transfer", "Mint", "Burn":
		return true
	}
	return false
}

func scanCallName(call *ast.CallExpr) string {
	switch f := ast.Unparen(call.Fun).(type) {
	case *ast.Ident:
		return f.Name
	case *ast.SelectorExpr:
		return f.Sel.Name
	case *ast.FuncLit, *ast.CallExpr, *ast.IndexExpr, *ast.StarExpr, *ast.TypeAssertExpr: // a function value has no name
	default:
		unlisted(f, kValue) // only what has a name
	}
	return ""
}

func isErrorCriticalCall(name string) bool {
	switch name {
	case "SendCoins", "IssueCoin", "RemoveCoin", "Transfer", "TransferFrom", "Approve", "Mint", "Burn",
		"SpendAllowance", "GrantRole", "RevokeRole", "TransferOwnership", "Set", "Remove":
		return true
	}
	return strings.HasPrefix(name, "Parse") || strings.HasPrefix(name, "Convert") || strings.HasPrefix(name, "Decode")
}

func scanExprStr(fset *token.FileSet, e ast.Expr) string {
	var b strings.Builder
	// Short one-line rendering using types2str fallback or ast formatting.
	if ta, ok := e.(*ast.TypeAssertExpr); ok {
		fmt.Fprintf(&b, "%s.(%s)", scanExprStr(fset, ta.X), types2str(ta.Type))
		return b.String()
	}
	switch x := e.(type) {
	case *ast.Ident:
		return x.Name
	case *ast.SelectorExpr:
		return scanExprStr(fset, x.X) + "." + x.Sel.Name
	default:
		return types2str(e)
	}
}

// runScan executes `gnoprove -scan` and renders advisory CLI, JSON, or SARIF 2.1.0 output.
// Pure AST pattern matches are advisory heuristics (never formal proofs and never HIGH),
// so runScan returns 0 on valid input and 2 only on I/O or parse errors.
func runScan(target string, asJSON, asSARIF bool, out io.Writer) int {
	rep, err := scanTarget(target)
	if err != nil {
		fmt.Fprintf(os.Stderr, "gnoprove -scan: %v\n", err)
		return 2
	}
	if asJSON {
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		_ = enc.Encode(rep)
		return 0
	}
	if asSARIF {
		var diags []jsonDiagnostic
		for _, f := range rep.Findings {
			diags = append(diags, jsonDiagnostic{
				File:     f.File,
				Line:     f.Line,
				Func:     f.Func,
				Rule:     f.RuleID,
				Kind:     f.RuleID,
				Category: f.RuleID,
				Message:  fmt.Sprintf("[advisory/%s] %s", f.Severity, f.Message),
				Hint:     f.Hint,
			})
		}
		jr := jsonReport{
			Version:     rep.Version,
			Input:       rep.Target,
			Verdict:     "scanned-advisory",
			Diagnostics: diags,
		}
		_ = writeStructuredReport(out, jr, true)
		return 0
	}

	fmt.Fprintf(out, "gnoprove -scan %s (%d file(s), advisory AST heuristics — not formal proofs): %d advisory finding(s) [%d MEDIUM, %d LOW]\n",
		rep.Target, rep.Files, len(rep.Findings), rep.Medium, rep.Low)
	for _, f := range rep.Findings {
		fmt.Fprintf(out, "  %-6s  %s:%d  %-20s  [%s]  %s\n",
			f.Severity, filepath.Base(f.File), f.Line, f.Func, f.RuleID, f.Message)
		if f.Hint != "" {
			fmt.Fprintf(out, "          hint: %s\n", f.Hint)
		}
	}
	return 0
}
