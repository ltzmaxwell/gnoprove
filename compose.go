package main

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// emitVerifiedSpec synthesizes a reusable speclib `.spec` module from the
// exported functions and methods of a verified Gno package (plus any attached
// sidecar -spec files). Downstream packages/realms can `// @ use` the emitted
// module to verify against machine-checked upstream contracts instead of
// hand-written assumptions.
//
// Soundness rules:
//  1. Must ONLY be called after the upstream package passed verification with
//     0 errors and 0 dropped functions.
//  2. Clauses referencing package-level variables or unexported fields are
//     omitted (with a comment) so callers never receive out-of-scope or
//     unframed terms; parameter/receiver/result clauses are preserved verbatim.
func emitVerifiedSpec(targetPath string, sidecarPaths []string) (string, error) {
	return emitVerifiedSpecWithPremises(targetPath, sidecarPaths, nil)
}

func reportUntestedPremises(rep jsonReport) []string {
	if rep.Premises == nil {
		return nil
	}
	return rep.Premises.Untested
}

func emitVerifiedSpecWithPremises(targetPath string, sidecarPaths []string, premises []string) (string, error) {
	info, err := os.Stat(targetPath)
	if err != nil {
		return "", fmt.Errorf("emit-spec stat %s: %w", targetPath, err)
	}
	var gnoPaths []string
	if info.IsDir() {
		gnoPaths, err = filesOf(targetPath, codeFile)
		if err != nil {
			return "", fmt.Errorf("emit-spec readdir %s: %w", targetPath, err)
		}
	} else {
		gnoPaths = []string{targetPath}
	}
	if len(gnoPaths) == 0 {
		return "", fmt.Errorf("emit-spec: no non-test .gno files in %s", targetPath)
	}

	// Load any sidecar specs attached to this package.
	sidecarFuncs := map[string][]string{}
	for _, sp := range sidecarPaths {
		if strings.TrimSpace(sp) == "" {
			continue
		}
		ps, err := parseSidecarFile(sp)
		if err != nil {
			return "", err
		}
		for k, cls := range ps.funcs {
			sidecarFuncs[k] = append(sidecarFuncs[k], cls...)
		}
	}

	fset := token.NewFileSet()
	pkgName := ""
	pkgVars := map[string]bool{}
	localTypes := map[string]bool{}
	typeAliases := map[string]ast.Expr{}
	localGhosts := map[string]bool{}
	usedShipped := map[string]bool{}
	typeInvTypes := map[string]bool{}
	type parsedFile struct {
		path  string
		lines []string
		file  *ast.File
	}
	var parsed []parsedFile
	for _, p := range gnoPaths {
		raw, err := os.ReadFile(p)
		if err != nil {
			return "", fmt.Errorf("emit-spec read %s: %w", p, err)
		}
		raw = normalizeSpecCommentPrefix(raw)
		collectComposeFileMeta(string(raw), localGhosts, usedShipped, typeInvTypes)
		af, err := parser.ParseFile(fset, p, raw, parser.ParseComments)
		if err != nil {
			return "", fmt.Errorf("emit-spec parse %s: %w", p, err)
		}
		if pkgName == "" && af.Name != nil {
			pkgName = af.Name.Name
		}
		for _, imp := range af.Imports {
			if imp.Path == nil {
				continue
			}
			ip := strings.Trim(imp.Path.Value, `"`)
			if ip == "" || strings.Contains(ip, ".") {
				continue
			}
			base := ip
			if idx := strings.LastIndex(ip, "/"); idx >= 0 {
				base = ip[idx+1:]
			}
			usedShipped["std/"+base] = true
		}
		for _, d := range af.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok && fd.Name != nil && fd.Recv == nil {
				line := fset.Position(fd.Pos()).Line
				rawLines := strings.Split(string(raw), "\n")
				cls, _ := collectRawSpecAbove(rawLines, line, true)
				for _, c := range cls {
					if strings.TrimSpace(c) == "pure" {
						localGhosts[fd.Name.Name] = true
					}
				}
			}
			gd, ok := d.(*ast.GenDecl)
			if !ok {
				continue
			}
			for _, sp := range gd.Specs {
				switch s := sp.(type) {
				case *ast.ValueSpec:
					if gd.Tok == token.VAR || gd.Tok == token.CONST {
						for _, nm := range s.Names {
							pkgVars[nm.Name] = true
						}
					}
				case *ast.TypeSpec:
					if s.Name != nil {
						localTypes[s.Name.Name] = true
						if s.Assign.IsValid() && s.Type != nil {
							typeAliases[s.Name.Name] = s.Type
						}
					}
				default:
					unlisted(s, kAny) // an import
				}
			}
		}
		parsed = append(parsed, parsedFile{
			path:  p,
			lines: strings.Split(string(raw), "\n"),
			file:  af,
		})
	}
	for _, sp := range sidecarPaths {
		if strings.TrimSpace(sp) == "" {
			continue
		}
		if raw, rerr := os.ReadFile(sp); rerr == nil {
			collectComposeFileMeta(string(normalizeSpecCommentPrefix(raw)), localGhosts, usedShipped, typeInvTypes)
		}
	}
	if pkgName == "" {
		return "", fmt.Errorf("emit-spec: could not determine package name for %s", targetPath)
	}

	// Determine the upstream package's canonical import path so downstream
	// packages importing a different package with the same short name cannot
	// bind to this composed spec (C-04). When no canonical Gno import path is
	// declared, emit a non-empty local synthetic binding so C-04 cannot be
	// silently bypassed by unrelated packages sharing the short name.
	pkgPath := declaredPkgPath(gnoPaths)
	if pkgPath == "" {
		if abs, aerr := filepath.Abs(targetPath); aerr == nil {
			sl := filepath.ToSlash(abs)
			if !info.IsDir() {
				sl = filepath.ToSlash(filepath.Dir(abs))
			}
			if idx := strings.Index(sl, "/gno.land/"); idx >= 0 {
				pkgPath = sl[idx+1:]
			} else {
				pkgPath = "(local:" + sl + ")"
			}
		} else {
			pkgPath = "(local:" + pkgName + ")"
		}
	}

	pkgFuncs := map[string]bool{}
	for _, pf := range parsed {
		for _, decl := range pf.file.Decls {
			if fd, ok := decl.(*ast.FuncDecl); ok && fd.Recv == nil && fd.Name != nil {
				pkgFuncs[fd.Name.Name] = true
			}
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "// Composed specification exported from verified package %s (%s).\n", pkgName, filepath.Base(targetPath))
	fmt.Fprintf(&b, "// COMPOSE-IMPORT: %s\n", pkgPath)
	fmt.Fprintf(&b, "// COMPOSE-PKGNAME: %s\n", pkgName)
	b.WriteString("// Every contract below was machine-verified before export.\n\n")

	emitted := 0
	for _, pf := range parsed {
		for _, d := range pf.file.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Name == nil || !ast.IsExported(fd.Name.Name) {
				continue
			}
			// Skip methods on unexported receiver types (external callers cannot name them).
			if fd.Recv != nil && len(fd.Recv.List) > 0 {
				rname := recvTypeName(fd.Recv.List[0].Type)
				if rname == "" || !ast.IsExported(rname) {
					continue
				}
			}
			// Collect inline + sidecar clauses (inline scan matches translator.annotationsAbove).
			line := fset.Position(fd.Pos()).Line
			clauses, _ := collectRawSpecAbove(pf.lines, line, true)
			key := astFuncDeclKey(fd)
			if sc, ok := sidecarFuncs[key]; ok {
				clauses = append(clauses, sc...)
			}
			// Collect param/recv names and rename any parameter that collides with
			// `assume func`'s reserved result identifiers (`result`, `res0`, `result0`...)
			// so downstream `ghostAssume` never rebinds a parameter to the return value (C-01).
			paramNames := map[string]bool{}
			if fd.Recv != nil {
				for _, fl := range fd.Recv.List {
					for _, nm := range fl.Names {
						paramNames[nm.Name] = true
					}
				}
			}
			if fd.Type.Params != nil {
				for _, fl := range fd.Type.Params.List {
					for _, nm := range fl.Names {
						paramNames[nm.Name] = true
					}
				}
			}
			paramRename := map[string]string{}
			for pn := range paramNames {
				if isReservedResultName(pn) {
					cand := "__p_" + pn
					for paramNames[cand] {
						cand += "_"
					}
					paramRename[pn] = cand
				}
			}

			// Build named-return -> canonical result name mapping so exported
			// `assume func` clauses never leave named returns dangling (which
			// could silently capture a downstream package's globals).
			retRename := map[string]string{}
			nRes := 0
			if fd.Type.Results != nil {
				for _, fl := range fd.Type.Results.List {
					if len(fl.Names) == 0 {
						nRes++
					} else {
						nRes += len(fl.Names)
					}
				}
				idx := 0
				for _, fl := range fd.Type.Results.List {
					if len(fl.Names) == 0 {
						idx++
						continue
					}
					for _, nm := range fl.Names {
						if nm.Name != "" && nm.Name != "_" {
							if nRes == 1 {
								retRename[nm.Name] = "result"
							} else {
								retRename[nm.Name] = fmt.Sprintf("result%d", idx)
							}
						}
						idx++
					}
				}
			}
			if nRes == 1 {
				retRename["res0"] = "result"
			} else if nRes > 1 {
				for i := 0; i < nRes; i++ {
					retRename[fmt.Sprintf("res%d", i)] = fmt.Sprintf("result%d", i)
				}
			}

			var reqs, enss []string
			addReqUnique := func(req string) {
				for _, existing := range reqs {
					if existing == req {
						return
					}
				}
				reqs = append(reqs, req)
			}
			prependReqUnique := func(req string) {
				for _, existing := range reqs {
					if existing == req {
						return
					}
				}
				reqs = append([]string{req}, reqs...)
			}
			addEnsUnique := func(ens string) {
				for _, existing := range enss {
					if existing == ens {
						return
					}
				}
				enss = append(enss, ens)
			}
			// Track pointer, slice, map, and general ref-carrying receiver/parameters
			// so we export non-nil (`p != nil`), pairwise separation (`a != b` /
			// `ownsAll(s)` / `owns(m)`), and mutation framing (`mutates`) obligations
			// assumed by upstream verification.
			type composeParam struct {
				name       string // exported name (after paramRename)
				rawName    string // original AST parameter name
				kind       string // "ptr", "slice", "map", "ref"
				elemType   string // canonicalized pointee/elem/kv type key
				hasTypeInv bool
			}
			var ptrParams []composeParam
			var sliceParams []composeParam
			var mapParams []composeParam
			var mutRefParams []composeParam
			recordParam := func(rawName string, expr ast.Expr) {
				resolved := resolveComposeTypeAlias(expr, typeAliases)
				pname := rawName
				if repl := paramRename[pname]; repl != "" {
					pname = repl
				}
				switch x := resolved.(type) {
				case *ast.StarExpr:
					et := astExprTypeKeyAlias(x.X, typeAliases)
					if et == "" {
						return
					}
					hasInv := false
					if id, ok := resolveComposeTypeAlias(x.X, typeAliases).(*ast.Ident); ok && typeInvTypes[id.Name] {
						hasInv = true
					}
					cp := composeParam{name: pname, rawName: rawName, kind: "ptr", elemType: et, hasTypeInv: hasInv}
					ptrParams = append(ptrParams, cp)
					mutRefParams = append(mutRefParams, cp)
					if hasInv {
						addReqUnique(pname + " != nil")
					}
				case *ast.ArrayType:
					if x.Len == nil {
						et := astExprTypeKeyAlias(x.Elt, typeAliases)
						cp := composeParam{name: pname, rawName: rawName, kind: "slice", elemType: et}
						sliceParams = append(sliceParams, cp)
						mutRefParams = append(mutRefParams, cp)
					} else if !isComposePrimitiveExpr(x.Elt, typeAliases) {
						cp := composeParam{name: pname, rawName: rawName, kind: "ref", elemType: astExprTypeKeyAlias(x, typeAliases)}
						mutRefParams = append(mutRefParams, cp)
					}
				case *ast.MapType:
					kt := astExprTypeKeyAlias(x.Key, typeAliases)
					vt := astExprTypeKeyAlias(x.Value, typeAliases)
					cp := composeParam{name: pname, rawName: rawName, kind: "map", elemType: kt + "->" + vt}
					mapParams = append(mapParams, cp)
					mutRefParams = append(mutRefParams, cp)
				default:
					if !isComposePrimitiveExpr(resolved, typeAliases) {
						cp := composeParam{name: pname, rawName: rawName, kind: "ref", elemType: astExprTypeKeyAlias(resolved, typeAliases)}
						mutRefParams = append(mutRefParams, cp)
					}
				}
			}
			if fd.Recv != nil && len(fd.Recv.List) > 0 {
				fl := fd.Recv.List[0]
				rname := "r"
				if len(fl.Names) > 0 && fl.Names[0].Name != "" && fl.Names[0].Name != "_" {
					rname = fl.Names[0].Name
				}
				recordParam(rname, fl.Type)
			}
			if fd.Type.Params != nil {
				argIdx := 0
				for _, fl := range fd.Type.Params.List {
					if len(fl.Names) == 0 {
						recordParam(fmt.Sprintf("a%d", argIdx), fl.Type)
						argIdx++
						continue
					}
					for _, nm := range fl.Names {
						pname := nm.Name
						if pname == "" || pname == "_" {
							pname = fmt.Sprintf("a%d", argIdx)
						}
						recordParam(pname, fl.Type)
						argIdx++
					}
				}
			}

			// Analyze body reads/writes/nil-checks/nested accesses over all mutable params.
			accInfo := composeBodyAccess(fd.Body, mutRefParams, pkgVars, pkgFuncs)
			for i := 0; i < len(ptrParams); i++ {
				pi := ptrParams[i]
				if !pi.hasTypeInv && (accInfo.reads[pi.rawName] || accInfo.writes[pi.rawName]) && !accInfo.nilChecked[pi.rawName] {
					addReqUnique(pi.name + " != nil")
				}
			}
			for i := 0; i < len(ptrParams); i++ {
				pi := ptrParams[i]
				for j := i + 1; j < len(ptrParams); j++ {
					pj := ptrParams[j]
					if pi.elemType != pj.elemType {
						continue
					}
					bothTypeInv := pi.hasTypeInv && pj.hasTypeInv
					conflictAccess := (accInfo.writes[pi.rawName] && (accInfo.reads[pj.rawName] || accInfo.writes[pj.rawName])) ||
						(accInfo.writes[pj.rawName] && (accInfo.reads[pi.rawName] || accInfo.writes[pi.rawName]))
					if bothTypeInv || conflictAccess {
						addReqUnique(pi.name + " != " + pj.name)
					}
				}
			}

			droppedReq := false
			autoFramedParams := map[string]bool{}
			inferredOwnFn := false
			// Apply verified upstream separation, auto-frame & inferred-ownership premises
			// directly when available so no implicit linearity assumption is lost.
			fnDisp := composeFuncDisplayName(fd)
			touchesPkgVar := composeBodyMentionsAny(fd.Body, pkgVars, paramNames)
			for _, prem := range premises {
				if m := reComposeSepPair.FindStringSubmatch(prem); m != nil && m[3] == fnDisp {
					a, b := m[1], m[2]
					if r := paramRename[a]; r != "" {
						a = r
					}
					if r := paramRename[b]; r != "" {
						b = r
					}
					addReqUnique(a + " != " + b)
					continue
				}
				if m := reComposeAutoFrame.FindStringSubmatch(prem); m != nil && m[2] == fnDisp {
					autoFramedParams[m[1]] = true
					inferredOwnFn = true
					continue
				}
				if m := reComposeInferredOwn.FindStringSubmatch(prem); m != nil && m[2] == fnDisp {
					inferredOwnFn = true
					cl := m[1]
					if !strings.Contains(cl, "==>") {
						for _, pp := range ptrParams {
							if strings.Contains(cl, "acc("+pp.rawName+".") || strings.Contains(cl, "acc("+pp.rawName+")") {
								addReqUnique(pp.name + " != nil")
							}
						}
					}
					continue
				}
				if strings.HasPrefix(prem, "separation: ") && strings.Contains(prem, " assumed disjoint from package state") && strings.HasSuffix(prem, " of "+fnDisp) {
					if touchesPkgVar {
						droppedReq = true
					}
				}
			}
			// Even without runtime premises, a function with ref-carrying parameters
			// that dereferences/writes them AND touches package state relies on
			// pointer/slice/map/global disjointness that downstream callers cannot verify.
			if touchesPkgVar {
				for _, mp := range mutRefParams {
					if mp.hasTypeInv || accInfo.reads[mp.rawName] || accInfo.writes[mp.rawName] {
						droppedReq = true
						break
					}
				}
			}
			for _, cl := range clauses {
				cl = strings.TrimSpace(cl)
				if cl == "" || cl == "pure" || cl == "nopanic" {
					continue
				}
				if body, ok := cutSpecKW(cl, "requires"); ok {
					rewritten, ok := rewriteExportedClause(body, false, nRes, retRename, paramRename, paramNames, pkgVars, localGhosts, usedShipped)
					if !ok {
						droppedReq = true
						continue
					}
					reqs = append(reqs, rewritten)
					continue
				}
				if body, ok := cutSpecKW(cl, "ensures"); ok {
					rewritten, ok := rewriteExportedClause(body, true, nRes, retRename, paramRename, paramNames, pkgVars, localGhosts, usedShipped)
					if !ok {
						continue
					}
					enss = append(enss, rewritten)
					continue
				}
				if body, ok := cutSpecKW(cl, "preserves"); ok {
					reqR, okReq := rewriteExportedClause(body, false, nRes, retRename, paramRename, paramNames, pkgVars, localGhosts, usedShipped)
					ensR, okEns := rewriteExportedClause(body, true, nRes, retRename, paramRename, paramNames, pkgVars, localGhosts, usedShipped)
					if !okReq || !okEns {
						droppedReq = true
						continue
					}
					reqs = append(reqs, reqR)
					enss = append(enss, ensR)
					continue
				}
				if _, ok := cutSpecKW(cl, "decreases"); ok || cl == "decreases" {
					continue
				}
				if body, ok := cutSpecKW(cl, "nopanic"); ok {
					if _, isIf := cutSpecKW(body, "if"); isIf {
						continue
					}
					droppedReq = true
					continue
				}
				if body, ok := cutSpecKW(cl, "raw"); ok {
					// Dropping a `raw ensures` only weakens the exported contract;
					// any `raw requires`, `raw preserves`, or other raw clause may
					// constrain entry and cannot be exported safely (CRIT-07).
					if _, isEns := cutSpecKW(body, "ensures"); isEns {
						continue
					}
					droppedReq = true
					continue
				}
				// Any unrecognized clause fails closed so an unexportable precondition
				// can never be silently dropped while keeping `ensures`.
				droppedReq = true
			}

			// Enforce slice and map separation for conflicting same-type containers
			// when upstream did not already require explicit ownsAll / owns (CRIT-06).
			reqTextAll := strings.Join(reqs, "\n")
			conflictSlices := map[string]bool{}
			for i := 0; i < len(sliceParams); i++ {
				si := sliceParams[i]
				for j := i + 1; j < len(sliceParams); j++ {
					sj := sliceParams[j]
					if si.elemType != sj.elemType {
						continue
					}
					bothAuto := autoFramedParams[si.rawName] && autoFramedParams[sj.rawName]
					conflict := (accInfo.writes[si.rawName] && (accInfo.reads[sj.rawName] || accInfo.writes[sj.rawName])) ||
						(accInfo.writes[sj.rawName] && (accInfo.reads[si.rawName] || accInfo.writes[si.rawName]))
					if bothAuto || conflict {
						conflictSlices[si.name] = true
						conflictSlices[sj.name] = true
					}
				}
			}
			for _, sp := range sliceParams {
				if !conflictSlices[sp.name] {
					continue
				}
				if !composeReqCoversSlice(reqTextAll, sp.name) {
					prependReqUnique("ownsAll(" + sp.name + ")")
					if !droppedReq {
						addEnsUnique("ownsAll(" + sp.name + ")")
					}
				}
			}
			conflictMaps := map[string]bool{}
			for i := 0; i < len(mapParams); i++ {
				mi := mapParams[i]
				for j := i + 1; j < len(mapParams); j++ {
					mj := mapParams[j]
					if mi.elemType != mj.elemType {
						continue
					}
					bothAuto := autoFramedParams[mi.rawName] && autoFramedParams[mj.rawName]
					conflict := (accInfo.writes[mi.rawName] && (accInfo.reads[mj.rawName] || accInfo.writes[mj.rawName])) ||
						(accInfo.writes[mj.rawName] && (accInfo.reads[mi.rawName] || accInfo.writes[mi.rawName]))
					if bothAuto || conflict {
						addReqUnique(mi.name + " != " + mj.name)
						conflictMaps[mi.name] = true
						conflictMaps[mj.name] = true
					}
				}
			}
			for _, mp := range mapParams {
				if !conflictMaps[mp.name] {
					continue
				}
				if !composeReqCoversMap(reqTextAll, mp.name) {
					prependReqUnique(mp.name + " != nil ==> owns(" + mp.name + ")")
					if !droppedReq {
						addEnsUnique(mp.name + " != nil ==> owns(" + mp.name + ")")
					}
				}
			}
			// Multi-hop deref/index accesses (e.g. `h1.Buf[0]`, `o1.In.X`, `w1.B.X`)
			// alongside another ref-carrying parameter rely on deep separation that
			// `h1 != h2` alone cannot enforce unless author `requires` explicitly
			// frames the nested ownership.
			if len(mutRefParams) >= 2 {
				for _, mp := range mutRefParams {
					if accInfo.nested[mp.rawName] && !composeReqMentionsPermFor(reqTextAll, mp.name) {
						droppedReq = true
						break
					}
				}
			}

			// Never keep postconditions after dropping an unexportable
			// precondition: weakening `requires` without weakening `ensures`
			// produces an unsound assumed contract for callers.
			if droppedReq {
				enss = nil
			}
			if len(reqs) == 0 && len(enss) == 0 {
				enss = []string{"true"}
			}

			// Determine whether downstream callers must havoc mutable argument
			// reachability after calling this assumed function (CRIT-05).
			reqTextFinal := strings.Join(reqs, "\n")
			needsMutates := false
			for _, mp := range mutRefParams {
				if !accInfo.writes[mp.rawName] && !(inferredOwnFn && accInfo.opaqueWrite[mp.rawName]) {
					continue
				}
				switch mp.kind {
				case "slice":
					if !composeReqCoversSlice(reqTextFinal, mp.name) {
						needsMutates = true
					}
				case "map":
					if !composeReqCoversMap(reqTextFinal, mp.name) {
						needsMutates = true
					}
				case "ptr":
					if accInfo.opaqueWrite[mp.rawName] || accInfo.nested[mp.rawName] || len(accInfo.writtenFields[mp.rawName]) == 0 {
						needsMutates = true
					} else {
						for fld := range accInfo.writtenFields[mp.rawName] {
							if !composeReqCoversField(reqTextFinal, mp.name, fld) {
								needsMutates = true
								break
							}
						}
					}
				default:
					needsMutates = true
				}
				if needsMutates {
					break
				}
			}

			sig := formatExportedAssumeSig(fset, pkgName, localTypes, paramRename, fd)
			fmt.Fprintf(&b, "assume func %s\n", sig)
			for _, r := range reqs {
				fmt.Fprintf(&b, "  requires %s\n", r)
			}
			for _, e := range enss {
				fmt.Fprintf(&b, "  ensures  %s\n", e)
			}
			if needsMutates {
				b.WriteString("  mutates\n")
			}
			b.WriteByte('\n')
			emitted++
		}
	}
	if emitted == 0 {
		return "", fmt.Errorf("emit-spec: no exported functions/methods in %s", targetPath)
	}
	return b.String(), nil
}

var (
	reComposeTypeInv     = regexp.MustCompile(`^\s*invariant\s+([A-Za-z_]\w*)(?:\s*\([^)]*\))?\s*:`)
	reComposeUse         = regexp.MustCompile(`^\s*use\s+"([^"]+)"`)
	reComposeGhostDecl   = regexp.MustCompile(`(?m)^\s*(?:assume\s+)?(?:pure\s+func|predicate|contract|function)\s+(?:\([^)]*\)\s*)?([A-Za-z_$][\w$]*)`)
	reComposeSepPair     = regexp.MustCompile(`^separation:\s+([A-Za-z_]\w*)\s+!=\s+([A-Za-z_]\w*)\s+assumed by\s+([^\s(]+)`)
	reComposeInferredOwn = regexp.MustCompile(`^inferred ownership:\s+(.+)\s+for\s+([^\s(]+)$`)
	reComposeAutoFrame   = regexp.MustCompile(`^auto-frame:\s+([A-Za-z_]\w*)\s+for\s+([^\s(]+)$`)
)

func resolveComposeTypeAlias(e ast.Expr, aliases map[string]ast.Expr) ast.Expr {
	for depth := 0; depth < 8 && e != nil; depth++ {
		if pe, ok := e.(*ast.ParenExpr); ok {
			e = pe.X
			continue
		}
		if id, ok := e.(*ast.Ident); ok {
			if target, found := aliases[id.Name]; found {
				e = target
				continue
			}
		}
		break
	}
	return e
}

func isComposePrimitiveExpr(e ast.Expr, aliases map[string]ast.Expr) bool {
	e = resolveComposeTypeAlias(e, aliases)
	id, ok := e.(*ast.Ident)
	if !ok {
		return false
	}
	switch id.Name {
	case "bool", "string", "address", "realm",
		"int", "int8", "int16", "int32", "int64",
		"uint", "uint8", "uint16", "uint32", "uint64", "uintptr",
		"byte", "rune", "float32", "float64":
		return true
	}
	return false
}

func astExprTypeKey(e ast.Expr) string {
	return astExprTypeKeyAlias(e, nil)
}

func astExprTypeKeyAlias(e ast.Expr, aliases map[string]ast.Expr) string {
	e = resolveComposeTypeAlias(e, aliases)
	switch x := e.(type) {
	case *ast.Ident:
		switch x.Name {
		case "byte":
			return "uint8"
		case "rune":
			return "int32"
		}
		return x.Name
	case *ast.SelectorExpr:
		if id, ok := x.X.(*ast.Ident); ok {
			return id.Name + "." + x.Sel.Name
		}
	case *ast.StarExpr:
		if inner := astExprTypeKeyAlias(x.X, aliases); inner != "" {
			return "*" + inner
		}
	case *ast.ArrayType:
		if x.Len == nil {
			return "[]" + astExprTypeKeyAlias(x.Elt, aliases)
		}
		return "[N]" + astExprTypeKeyAlias(x.Elt, aliases)
	case *ast.MapType:
		return "map[" + astExprTypeKeyAlias(x.Key, aliases) + "]" + astExprTypeKeyAlias(x.Value, aliases)
	case *ast.ParenExpr:
		return astExprTypeKeyAlias(x.X, aliases)
	default:
		unlisted(x, 0) // "" is equal to "": two such types are taken for the same
	}
	return ""
}

func composeFuncDisplayName(fd *ast.FuncDecl) string {
	if fd == nil || fd.Name == nil {
		return ""
	}
	if fd.Recv != nil && len(fd.Recv.List) > 0 {
		rt := astExprTypeKey(fd.Recv.List[0].Type)
		if rt != "" {
			return "(" + rt + ")." + fd.Name.Name
		}
	}
	return fd.Name.Name
}

type composeAccessInfo struct {
	reads         map[string]bool
	writes        map[string]bool
	nilChecked    map[string]bool
	nested        map[string]bool
	opaqueWrite   map[string]bool
	writtenFields map[string]map[string]bool
}

func composeBodyAccess[T interface {
	~struct {
		name, rawName, kind, elemType string
		hasTypeInv                    bool
	}
}](body *ast.BlockStmt, params []T, pkgVars, pkgFuncs map[string]bool) composeAccessInfo {
	info := composeAccessInfo{
		reads:         map[string]bool{},
		writes:        map[string]bool{},
		nilChecked:    map[string]bool{},
		nested:        map[string]bool{},
		opaqueWrite:   map[string]bool{},
		writtenFields: map[string]map[string]bool{},
	}
	if body == nil || len(params) == 0 {
		return info
	}
	shadowed := map[string]bool{}
	for k := range pkgVars {
		shadowed[k] = true
	}
	for k := range pkgFuncs {
		shadowed[k] = true
	}
	tracked := map[string]bool{}
	aliases := map[string]map[string]bool{}
	for _, p := range params {
		rn := struct {
			name, rawName, kind, elemType string
			hasTypeInv                    bool
		}(p).rawName
		tracked[rn] = true
		shadowed[rn] = true
		aliases[rn] = map[string]bool{rn: true}
	}
	ast.Inspect(body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.FuncLit:
			if x.Type != nil {
				for _, fl := range []*ast.FieldList{x.Type.Params, x.Type.Results} {
					if fl == nil {
						continue
					}
					for _, f := range fl.List {
						for _, id := range f.Names {
							if id != nil && id.Name != "_" {
								shadowed[id.Name] = true
							}
						}
					}
				}
			}
		case *ast.AssignStmt:
			if x.Tok == token.DEFINE {
				for _, l := range x.Lhs {
					if id, ok := l.(*ast.Ident); ok && id.Name != "_" {
						shadowed[id.Name] = true
					}
				}
			}
		case *ast.ValueSpec:
			for _, id := range x.Names {
				if id != nil && id.Name != "_" {
					shadowed[id.Name] = true
				}
			}
		case *ast.RangeStmt:
			if x.Tok == token.DEFINE {
				for _, l := range []ast.Expr{x.Key, x.Value} {
					if id, ok := l.(*ast.Ident); ok && id.Name != "_" {
						shadowed[id.Name] = true
					}
				}
			}
		case *ast.TypeSwitchStmt: // its := is an AssignStmt
		default:
			unlisted(x, kBinds) // names nothing
		}
		return true
	})
	addAliases := func(target string, ps []string) bool {
		if target == "" || target == "_" || len(ps) == 0 {
			return false
		}
		if aliases[target] == nil {
			aliases[target] = map[string]bool{}
		}
		added := false
		for _, p := range ps {
			if !aliases[target][p] {
				aliases[target][p] = true
				added = true
			}
		}
		return added
	}
	var exprParams func(e ast.Expr) []string
	exprParams = func(e ast.Expr) []string {
		if e == nil {
			return nil
		}
		found := map[string]bool{}
		var walk func(cur ast.Expr)
		walk = func(cur ast.Expr) {
			if cur == nil {
				return
			}
			switch x := cur.(type) {
			case *ast.Ident:
				for p := range aliases[x.Name] {
					found[p] = true
				}
			case *ast.ParenExpr:
				walk(x.X)
			case *ast.StarExpr:
				walk(x.X)
			case *ast.UnaryExpr:
				walk(x.X)
			case *ast.SelectorExpr:
				walk(x.X)
			case *ast.IndexExpr:
				walk(x.X)
			case *ast.IndexListExpr:
				walk(x.X)
			case *ast.SliceExpr:
				walk(x.X)
			case *ast.TypeAssertExpr:
				walk(x.X)
			case *ast.KeyValueExpr:
				walk(x.Value)
			case *ast.CompositeLit:
				for _, elt := range x.Elts {
					walk(elt)
				}
			case *ast.CallExpr:
				walk(x.Fun)
				for _, a := range x.Args {
					walk(a)
				}
			case *ast.FuncLit: // it may give back, or write, what its body names
				ast.Inspect(x.Body, func(n ast.Node) bool {
					if id, ok := n.(*ast.Ident); ok {
						walk(id)
					}
					return true
				})
			default:
				unlisted(x, kValue) // gives a new basic value
			}
		}
		walk(e)
		if len(found) == 0 {
			return nil
		}
		out := make([]string, 0, len(found))
		for p := range found {
			out = append(out, p)
		}
		return out
	}
	// Phase 1: fixed-point local alias propagation (`p := a`, `var p = a`,
	// `p = a.Sub`, `for _, p := range s`, loop-carried re-aliasing, etc.).
	for changed := true; changed; {
		changed = false
		ast.Inspect(body, func(n ast.Node) bool {
			if n == nil {
				return false
			}
			switch x := n.(type) {
			case *ast.AssignStmt:
				for i, l := range x.Lhs {
					target := rootIdent(l)
					if target == "" || target == "_" || len(x.Rhs) == 0 {
						continue
					}
					if len(x.Rhs) == len(x.Lhs) {
						if addAliases(target, exprParams(x.Rhs[i])) {
							changed = true
						}
					} else {
						for _, rhs := range x.Rhs {
							if addAliases(target, exprParams(rhs)) {
								changed = true
							}
						}
					}
				}
			case *ast.ValueSpec:
				for i, name := range x.Names {
					if name == nil || name.Name == "_" || len(x.Values) == 0 {
						continue
					}
					if len(x.Values) == len(x.Names) {
						if addAliases(name.Name, exprParams(x.Values[i])) {
							changed = true
						}
					} else {
						for _, v := range x.Values {
							if addAliases(name.Name, exprParams(v)) {
								changed = true
							}
						}
					}
				}
			case *ast.RangeStmt:
				ps := exprParams(x.X)
				for _, l := range []ast.Expr{x.Key, x.Value} {
					if l != nil {
						if addAliases(rootIdent(l), ps) {
							changed = true
						}
					}
				}
			case *ast.CallExpr: // any other call marks all its arguments as written
				if id, ok := x.Fun.(*ast.Ident); ok && id.Name == "copy" && len(x.Args) == 2 {
					if addAliases(rootIdent(x.Args[0]), exprParams(x.Args[1])) {
						changed = true
					}
				}
			case *ast.FuncLit, *ast.IncDecStmt, *ast.TypeSwitchStmt: // a call of it marks its arguments; a number; its := is an AssignStmt
			default:
				unlisted(x, kWrites|kBinds) // gives no name a value
			}
			return true
		})
	}
	// reached names the variable l is a part of and the parameters it may lead to;
	// a part of what a call gives back (g().n) has no variable.
	reached := func(l ast.Expr) (string, []string) {
		r := rootIdent(l)
		if r == "" {
			return r, exprParams(l)
		}
		return r, slices.Collect(maps.Keys(aliases[r]))
	}
	recordWriteLHS := func(l ast.Expr) {
		if _, bare := l.(*ast.Ident); bare {
			return
		}
		r, ps := reached(l)
		for _, param := range ps {
			info.writes[param] = true
			info.reads[param] = true
			if r == param {
				if sel, ok := l.(*ast.SelectorExpr); ok {
					if id, ok := sel.X.(*ast.Ident); ok && id.Name == param {
						if info.writtenFields[param] == nil {
							info.writtenFields[param] = map[string]bool{}
						}
						info.writtenFields[param][sel.Sel.Name] = true
						continue
					}
					info.nested[param] = true
				}
				info.opaqueWrite[param] = true
			} else {
				info.nested[param] = true
				info.opaqueWrite[param] = true
			}
		}
	}
	markRead := func(e ast.Expr, nested bool) {
		r, ps := reached(e)
		for _, param := range ps {
			info.reads[param] = true
			if nested || r != param {
				info.nested[param] = true
			}
		}
	}
	markOpaqueWrite := func(e ast.Expr) {
		for _, param := range exprParams(e) {
			info.reads[param] = true
			info.writes[param] = true
			info.opaqueWrite[param] = true
		}
	}
	ast.Inspect(body, func(n ast.Node) bool {
		if n == nil {
			return false
		}
		for _, l := range storeSites(n) {
			recordWriteLHS(l)
		}
		switch x := n.(type) {
		case *ast.BinaryExpr:
			if x.Op == token.EQL || x.Op == token.NEQ {
				if id, ok := x.X.(*ast.Ident); ok && tracked[id.Name] {
					if r, ok := x.Y.(*ast.Ident); ok && r.Name == "nil" {
						info.nilChecked[id.Name] = true
					}
				}
				if id, ok := x.Y.(*ast.Ident); ok && tracked[id.Name] {
					if l, ok := x.X.(*ast.Ident); ok && l.Name == "nil" {
						info.nilChecked[id.Name] = true
					}
				}
			}
		case *ast.UnaryExpr:
			if x.Op == token.AND {
				if _, bare := x.X.(*ast.Ident); !bare {
					_, ps := reached(x.X)
					for _, param := range ps {
						info.writes[param] = true
						info.opaqueWrite[param] = true
					}
				}
			}
		case *ast.SelectorExpr:
			_, bare := x.X.(*ast.Ident)
			markRead(x.X, !bare)
		case *ast.IndexExpr:
			_, bare := x.X.(*ast.Ident)
			markRead(x.X, !bare)
		case *ast.SliceExpr:
			_, bare := x.X.(*ast.Ident)
			markRead(x.X, !bare)
		case *ast.StarExpr:
			_, bare := x.X.(*ast.Ident)
			markRead(x.X, !bare)
		case *ast.CallExpr:
			if id, ok := x.Fun.(*ast.Ident); ok && !shadowed[id.Name] {
				switch id.Name {
				case "len", "cap":
					for _, a := range x.Args {
						for _, param := range exprParams(a) {
							info.reads[param] = true
						}
					}
					return true
				case "copy":
					if len(x.Args) > 0 {
						markOpaqueWrite(x.Args[0])
					}
					if len(x.Args) > 1 {
						for _, param := range exprParams(x.Args[1]) {
							info.reads[param] = true
						}
					}
					return true
				case "delete", "clear":
					if len(x.Args) > 0 {
						markOpaqueWrite(x.Args[0])
					}
					return true
				}
			}
			if sel, ok := x.Fun.(*ast.SelectorExpr); ok {
				markOpaqueWrite(sel.X)
			}
			for _, a := range x.Args {
				markOpaqueWrite(a)
			}
		case *ast.RangeStmt:
			_, bare := x.X.(*ast.Ident)
			markRead(x.X, !bare)
		case *ast.Ident, *ast.ParenExpr, *ast.TypeAssertExpr: // no read of what the value holds
		case *ast.AssignStmt, *ast.IncDecStmt: // storeSites gave its places
		case *ast.ReturnStmt: // its value is a node of its own
		default:
			unlisted(x, kLeads|kWrites|kHands) // reads and writes nothing itself
		}
		return true
	})
	return info
}

func composeReqCoversSlice(reqText, pname string) bool {
	return strings.Contains(reqText, "ownsAll("+pname+")") ||
		strings.Contains(reqText, "accAll("+pname+")") ||
		strings.Contains(reqText, "accAll("+pname+", write)")
}

func composeReqCoversMap(reqText, pname string) bool {
	return strings.Contains(reqText, "owns("+pname+")") ||
		strings.Contains(reqText, "acc("+pname+")") ||
		strings.Contains(reqText, "acc("+pname+", write)")
}

func composeReqCoversField(reqText, pname, field string) bool {
	target := pname + "." + field
	return strings.Contains(reqText, "owns("+target+")") ||
		strings.Contains(reqText, "acc("+target+")") ||
		strings.Contains(reqText, "acc("+target+", write)")
}

func composeReqMentionsPermFor(reqText, pname string) bool {
	for _, pref := range []string{"owns(", "ownsAll(", "acc(", "accAll(", "reads(", "readsAll("} {
		if strings.Contains(reqText, pref+pname) {
			return true
		}
	}
	return false
}

func composeBodyMentionsAny(body *ast.BlockStmt, pkgVars, shadowed map[string]bool) bool {
	if body == nil || len(pkgVars) == 0 {
		return false
	}
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		if found || n == nil {
			return false
		}
		if sel, ok := n.(*ast.SelectorExpr); ok {
			ast.Inspect(sel.X, func(inner ast.Node) bool {
				if found || inner == nil {
					return false
				}
				if id, ok := inner.(*ast.Ident); ok && pkgVars[id.Name] && !shadowed[id.Name] {
					found = true
					return false
				}
				return true
			})
			return false
		}
		if id, ok := n.(*ast.Ident); ok && pkgVars[id.Name] && !shadowed[id.Name] {
			found = true
			return false
		}
		return true
	})
	return found
}

func collectComposeFileMeta(src string, localGhosts, usedShipped, typeInvTypes map[string]bool) {
	lines := strings.Split(src, "\n")
	for _, line := range lines {
		tr := strings.TrimSpace(line)
		var body string
		if strings.HasPrefix(tr, "// @") {
			body = strings.TrimSpace(strings.TrimPrefix(tr, "// @"))
		} else if strings.HasPrefix(tr, "//@") {
			body = strings.TrimSpace(strings.TrimPrefix(tr, "//@"))
		} else {
			continue
		}
		if m := reComposeTypeInv.FindStringSubmatch(body); m != nil {
			typeInvTypes[m[1]] = true
		}
		if m := reComposeUse.FindStringSubmatch(body); m != nil {
			mod, _ := splitUse(m[1])
			if mod != "" {
				usedShipped[mod] = true
			}
		}
	}
	// Scan /*@ ... @*/ ghost blocks for locally declared pure funcs / predicates / contracts.
	rest := src
	for {
		idx := strings.Index(rest, "/*@")
		if idx < 0 {
			break
		}
		rest = rest[idx+3:]
		end := strings.Index(rest, "@*/")
		var blk string
		if end < 0 {
			blk = rest
			rest = ""
		} else {
			blk = rest[:end]
			rest = rest[end+3:]
		}
		for _, m := range reComposeGhostDecl.FindAllStringSubmatch(blk, -1) {
			localGhosts[m[1]] = true
		}
		for _, bl := range strings.Split(blk, "\n") {
			if m := reComposeUse.FindStringSubmatch(strings.TrimSpace(bl)); m != nil {
				mod, _ := splitUse(m[1])
				if mod != "" {
					usedShipped[mod] = true
				}
			}
		}
	}
}

func isReservedResultName(name string) bool {
	if name == "result" {
		return true
	}
	if strings.HasPrefix(name, "result") && len(name) > len("result") {
		if _, err := strconv.Atoi(name[len("result"):]); err == nil {
			return true
		}
	}
	if strings.HasPrefix(name, "res") && len(name) > len("res") {
		if _, err := strconv.Atoi(name[len("res"):]); err == nil {
			return true
		}
	}
	return false
}

// parseExportQuantBinders parses binder variable names from a Gno spec
// quantifier header starting right after `forall`/`exists` up to `::`
// (e.g. `g string ::`, `i, j int ::`, `k: Int ::`), returning the bound
// names and the index right after `::` (or -1 if malformed).
func parseExportQuantBinders(clause string, pos int) (map[string]bool, int) {
	colon := strings.Index(clause[pos:], "::")
	if colon < 0 {
		return nil, -1
	}
	hdr := clause[pos : pos+colon]
	names := map[string]bool{}
	// Split header on commas, handling both `x, y int` and `x int, y string`
	// and Viper-style `x: Int, y: Seq[Int]`.
	isIdent := func(s string) bool {
		if s == "" {
			return false
		}
		for i := 0; i < len(s); i++ {
			b := s[i]
			ok := b == '_' || (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (i > 0 && b >= '0' && b <= '9')
			if !ok {
				return false
			}
		}
		return true
	}
	for _, part := range strings.Split(hdr, ",") {
		p := strings.TrimSpace(part)
		if p == "" {
			continue
		}
		if lhs, _, hasColon := strings.Cut(p, ":"); hasColon {
			w := strings.TrimSpace(lhs)
			if isIdent(w) {
				names[w] = true
			}
			continue
		}
		fields := strings.Fields(p)
		if len(fields) > 0 && isIdent(fields[0]) {
			names[fields[0]] = true
		}
	}
	return names, pos + colon + 2
}

// rewriteExportedClause rewrites named returns (and res0/resN) in an exported
// contract clause to canonical `assume func` result names (`result` / `resultN`),
// renames any parameters colliding with result names, and rejects any clause
// referencing package-private vars/consts, local ghosts, unused shipped names,
// or unbound identifiers. Quantifier-bound variables are scoped strictly to
// their enclosing quantifier expression.
func rewriteExportedClause(clause string, isEns bool, nRes int, retRename, paramRename map[string]string, paramNames, pkgVars, localGhosts, usedShipped map[string]bool) (string, bool) {
	clause = strings.TrimSpace(clause)
	if clause == "" {
		return "", false
	}
	shipped := shippedModuleNames()

	type quantScope struct {
		depth int
		names map[string]bool
	}
	var qStack []quantScope
	isQBound := func(w string) bool {
		for k := len(qStack) - 1; k >= 0; k-- {
			if qStack[k].names[w] {
				return true
			}
		}
		return false
	}
	parenDepth := 0

	var out strings.Builder
	isIdentStart := func(b byte) bool {
		return b == '_' || (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
	}
	isIdentCont := func(b byte) bool {
		return isIdentStart(b) || (b >= '0' && b <= '9')
	}
	for i := 0; i < len(clause); {
		c := clause[i]
		// Copy string/rune/raw literals verbatim.
		if c == '"' || c == '\'' || c == '`' {
			quote := c
			out.WriteByte(c)
			i++
			for i < len(clause) {
				ch := clause[i]
				out.WriteByte(ch)
				i++
				if quote != '`' && ch == '\\' && i < len(clause) {
					out.WriteByte(clause[i])
					i++
					continue
				}
				if ch == quote {
					break
				}
			}
			continue
		}
		if c == '(' {
			parenDepth++
			out.WriteByte(c)
			i++
			continue
		}
		if c == ')' {
			if parenDepth > 0 {
				parenDepth--
			}
			for len(qStack) > 0 && qStack[len(qStack)-1].depth > parenDepth {
				qStack = qStack[:len(qStack)-1]
			}
			out.WriteByte(c)
			i++
			continue
		}
		if !isIdentStart(c) {
			out.WriteByte(c)
			i++
			continue
		}
		j := i + 1
		for j < len(clause) && isIdentCont(clause[j]) {
			j++
		}
		w := clause[i:j]
		// Check whether preceded by '.' (selector field/method name: keep verbatim).
		prevDot := false
		for p := i - 1; p >= 0; p-- {
			if clause[p] == ' ' || clause[p] == '\t' {
				continue
			}
			prevDot = clause[p] == '.'
			break
		}
		// Check whether followed by '(' (call head).
		nextParen := false
		for p := j; p < len(clause); p++ {
			if clause[p] == ' ' || clause[p] == '\t' {
				continue
			}
			nextParen = clause[p] == '('
			break
		}
		if prevDot {
			out.WriteString(w)
			i = j
			continue
		}
		if (w == "forall" || w == "exists") && !nextParen {
			if names, afterColon := parseExportQuantBinders(clause, j); afterColon > j {
				qStack = append(qStack, quantScope{depth: parenDepth, names: names})
				out.WriteString(clause[i:afterColon])
				i = afterColon
				continue
			}
		}
		if nextParen {
			if exportAllowedCall[w] {
				out.WriteString(w)
				i = j
				continue
			}
			if !localGhosts[w] {
				if mod := shipped[w]; mod != "" && usedShipped[mod] {
					out.WriteString(w)
					i = j
					continue
				}
			}
			// A private package function, local ghost (even if shadowing a
			// shipped name), or unused shipped symbol is not safe to export.
			return "", false
		}
		// Quantifier binders shadow parameters and globals within their scope.
		if isQBound(w) {
			out.WriteString(w)
			i = j
			continue
		}
		// Free identifier: check parameters (applying paramRename for C-01),
		// return names, and built-in spec words.
		if paramNames[w] {
			if repl := paramRename[w]; repl != "" {
				out.WriteString(repl)
			} else {
				out.WriteString(w)
			}
			i = j
			continue
		}
		if exportAllowedIdent[w] {
			out.WriteString(w)
			i = j
			continue
		}
		if isEns {
			if repl, ok := retRename[w]; ok {
				out.WriteString(repl)
				i = j
				continue
			}
			if w == "result" && nRes == 1 {
				out.WriteString(w)
				i = j
				continue
			}
			if strings.HasPrefix(w, "result") && len(w) > len("result") {
				if idx, err := strconv.Atoi(w[len("result"):]); err == nil && idx >= 0 && idx < nRes {
					out.WriteString(w)
					i = j
					continue
				}
			}
		}
		// Any package var/const or unknown identifier cannot be resolved in
		// downstream callers without risking silent global capture.
		_ = pkgVars
		return "", false
	}
	return out.String(), true
}

var reExportQuant = regexp.MustCompile(`\b(?:forall|exists)\s+([A-Za-z_]\w*)\b`)

var exportAllowedIdent = map[string]bool{
	"true": true, "false": true, "nil": true,
	"wildcard": true, "none": true, "write": true,
	"forall": true, "exists": true, "unfolding": true, "in": true, "is": true,
	"int": true, "int8": true, "int16": true, "int32": true, "int64": true,
	"uint": true, "uint8": true, "uint16": true, "uint32": true, "uint64": true,
	"byte": true, "rune": true, "string": true, "bool": true, "address": true, "any": true, "error": true,
}

var exportAllowedCall = map[string]bool{
	"old": true, "len": true, "cap": true, "acc": true,
	"owns": true, "ownsAll": true, "ownsMap": true, "owned": true, "same": true,
	"int": true, "int8": true, "int16": true, "int32": true, "int64": true,
	"uint": true, "uint8": true, "uint16": true, "uint32": true, "uint64": true,
	"byte": true, "rune": true, "string": true, "bool": true, "address": true,
}

// formatExportedAssumeSig formats a FuncDecl signature as an `assume func`
// header qualified with pkgName (e.g. `vault.Deposit(amt int64) int64` or
// `(v *vault.Vault) Deposit(amt int64) int64`).
func formatExportedAssumeSig(fset *token.FileSet, pkgName string, localTypes map[string]bool, paramRename map[string]string, fd *ast.FuncDecl) string {
	var b strings.Builder
	if fd.Recv != nil && len(fd.Recv.List) > 0 {
		fl := fd.Recv.List[0]
		rname := "r"
		if len(fl.Names) > 0 && fl.Names[0].Name != "" && fl.Names[0].Name != "_" {
			rname = fl.Names[0].Name
		}
		if repl := paramRename[rname]; repl != "" {
			rname = repl
		}
		fmt.Fprintf(&b, "(%s %s) %s", rname, qualifyTypeExpr(fset, pkgName, localTypes, fl.Type), fd.Name.Name)
	} else {
		fmt.Fprintf(&b, "%s.%s", pkgName, fd.Name.Name)
	}
	b.WriteByte('(')
	argIdx := 0
	if fd.Type.Params != nil {
		first := true
		for _, fl := range fd.Type.Params.List {
			ty := qualifyTypeExpr(fset, pkgName, localTypes, fl.Type)
			if len(fl.Names) == 0 {
				if !first {
					b.WriteString(", ")
				}
				fmt.Fprintf(&b, "a%d %s", argIdx, ty)
				argIdx++
				first = false
				continue
			}
			for _, nm := range fl.Names {
				if !first {
					b.WriteString(", ")
				}
				name := nm.Name
				if name == "" || name == "_" {
					name = fmt.Sprintf("a%d", argIdx)
				} else if repl := paramRename[name]; repl != "" {
					name = repl
				}
				fmt.Fprintf(&b, "%s %s", name, ty)
				argIdx++
				first = false
			}
		}
	}
	b.WriteByte(')')
	if fd.Type.Results != nil && len(fd.Type.Results.List) > 0 {
		var rtypes []string
		for _, fl := range fd.Type.Results.List {
			ty := qualifyTypeExpr(fset, pkgName, localTypes, fl.Type)
			n := len(fl.Names)
			if n == 0 {
				n = 1
			}
			for i := 0; i < n; i++ {
				rtypes = append(rtypes, ty)
			}
		}
		if len(rtypes) == 1 {
			b.WriteByte(' ')
			b.WriteString(rtypes[0])
		} else {
			fmt.Fprintf(&b, " (%s)", strings.Join(rtypes, ", "))
		}
	}
	return b.String()
}

func qualifyTypeExpr(fset *token.FileSet, pkgName string, localTypes map[string]bool, expr ast.Expr) string {
	switch t := expr.(type) {
	case *ast.Ident:
		if localTypes[t.Name] {
			return pkgName + "." + t.Name
		}
		return t.Name
	case *ast.StarExpr:
		return "*" + qualifyTypeExpr(fset, pkgName, localTypes, t.X)
	case *ast.ArrayType:
		if t.Len == nil {
			return "[]" + qualifyTypeExpr(fset, pkgName, localTypes, t.Elt)
		}
		var lb bytes.Buffer
		_ = format.Node(&lb, fset, t.Len)
		return "[" + lb.String() + "]" + qualifyTypeExpr(fset, pkgName, localTypes, t.Elt)
	case *ast.MapType:
		return "map[" + qualifyTypeExpr(fset, pkgName, localTypes, t.Key) + "]" + qualifyTypeExpr(fset, pkgName, localTypes, t.Value)
	case *ast.Ellipsis:
		return "..." + qualifyTypeExpr(fset, pkgName, localTypes, t.Elt)
	default:
		var buf bytes.Buffer
		_ = format.Node(&buf, fset, expr)
		return buf.String()
	}
}

// toposortTargets orders gnoprove.toml targets so every target listed in
// depends_on runs before its dependents, rejecting missing names and cycles.
func toposortTargets(targets []resolvedTarget) ([]resolvedTarget, error) {
	byName := make(map[string]int, len(targets))
	for i, tgt := range targets {
		byName[tgt.Name] = i
	}
	state := make([]int, len(targets)) // 0=unvisited, 1=visiting, 2=done
	var order []resolvedTarget
	var visit func(idx int) error
	visit = func(idx int) error {
		if state[idx] == 2 {
			return nil
		}
		if state[idx] == 1 {
			return fmt.Errorf("gnoprove.toml: circular depends_on involving target %q", targets[idx].Name)
		}
		state[idx] = 1
		for _, dep := range targets[idx].DependsOn {
			di, ok := byName[dep]
			if !ok {
				return fmt.Errorf("gnoprove.toml: target %q depends_on unknown target %q", targets[idx].Name, dep)
			}
			if err := visit(di); err != nil {
				return err
			}
		}
		state[idx] = 2
		order = append(order, targets[idx])
		return nil
	}
	for i := range targets {
		if err := visit(i); err != nil {
			return nil, err
		}
	}
	return order, nil
}
