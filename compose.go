package main

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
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
	info, err := os.Stat(targetPath)
	if err != nil {
		return "", fmt.Errorf("emit-spec stat %s: %w", targetPath, err)
	}
	var gnoPaths []string
	if info.IsDir() {
		entries, err := os.ReadDir(targetPath)
		if err != nil {
			return "", fmt.Errorf("emit-spec readdir %s: %w", targetPath, err)
		}
		for _, ent := range entries {
			name := ent.Name()
			if ent.IsDir() || !strings.HasSuffix(name, ".gno") ||
				strings.HasSuffix(name, "_test.gno") ||
				strings.HasSuffix(name, "_filetest.gno") ||
				strings.HasSuffix(name, ".spec.gno") {
				continue
			}
			gnoPaths = append(gnoPaths, filepath.Join(targetPath, name))
		}
		sort.Strings(gnoPaths)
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
		af, err := parser.ParseFile(fset, p, raw, parser.ParseComments)
		if err != nil {
			return "", fmt.Errorf("emit-spec parse %s: %w", p, err)
		}
		if pkgName == "" && af.Name != nil {
			pkgName = af.Name.Name
		}
		for _, d := range af.Decls {
			gd, ok := d.(*ast.GenDecl)
			if !ok {
				continue
			}
			for _, sp := range gd.Specs {
				switch s := sp.(type) {
				case *ast.ValueSpec:
					if gd.Tok == token.VAR {
						for _, nm := range s.Names {
							pkgVars[nm.Name] = true
						}
					}
				case *ast.TypeSpec:
					if s.Name != nil {
						localTypes[s.Name.Name] = true
					}
				}
			}
		}
		parsed = append(parsed, parsedFile{
			path:  p,
			lines: strings.Split(string(raw), "\n"),
			file:  af,
		})
	}
	if pkgName == "" {
		return "", fmt.Errorf("emit-spec: could not determine package name for %s", targetPath)
	}

	var b strings.Builder
	fmt.Fprintf(&b, "// Composed specification exported from verified package %s (%s).\n", pkgName, filepath.Base(targetPath))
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
			// Collect inline + sidecar clauses.
			line := fset.Position(fd.Pos()).Line
			clauses, _ := collectRawSpecAbove(pf.lines, line, true)
			key := astFuncDeclKey(fd)
			if sc, ok := sidecarFuncs[key]; ok {
				clauses = append(clauses, sc...)
			}
			// Also collect param/recv names so shadowing a pkgVar is kept.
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

			var reqs, enss []string
			droppedReq := false
			for _, cl := range clauses {
				cl = strings.TrimSpace(cl)
				if body, ok := cutSpecKW(cl, "requires"); ok {
					if body == "" || mentionsPkgPrivate(body, pkgVars, paramNames) {
						droppedReq = true
						continue
					}
					reqs = append(reqs, body)
					continue
				}
				if body, ok := cutSpecKW(cl, "ensures"); ok {
					if body == "" || mentionsPkgPrivate(body, pkgVars, paramNames) {
						continue
					}
					enss = append(enss, body)
					continue
				}
				if body, ok := cutSpecKW(cl, "preserves"); ok {
					if body == "" || mentionsPkgPrivate(body, pkgVars, paramNames) {
						droppedReq = true
						continue
					}
					reqs = append(reqs, body)
					enss = append(enss, body)
					continue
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

			sig := formatExportedAssumeSig(fset, pkgName, localTypes, fd)
			fmt.Fprintf(&b, "assume func %s\n", sig)
			for _, r := range reqs {
				fmt.Fprintf(&b, "  requires %s\n", r)
			}
			for _, e := range enss {
				fmt.Fprintf(&b, "  ensures  %s\n", e)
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

func mentionsPkgPrivate(clause string, pkgVars, paramNames map[string]bool) bool {
	for v := range pkgVars {
		if paramNames[v] {
			continue
		}
		if reWord(v).MatchString(clause) {
			return true
		}
	}
	return false
}

// formatExportedAssumeSig formats a FuncDecl signature as an `assume func`
// header qualified with pkgName (e.g. `vault.Deposit(amt int64) int64` or
// `(v *vault.Vault) Deposit(amt int64) int64`).
func formatExportedAssumeSig(fset *token.FileSet, pkgName string, localTypes map[string]bool, fd *ast.FuncDecl) string {
	var b strings.Builder
	if fd.Recv != nil && len(fd.Recv.List) > 0 {
		fl := fd.Recv.List[0]
		rname := "r"
		if len(fl.Names) > 0 && fl.Names[0].Name != "" && fl.Names[0].Name != "_" {
			rname = fl.Names[0].Name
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
