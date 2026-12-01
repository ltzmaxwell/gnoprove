package main

// A `// @ use "gno.land/p/..."` imports another Gno package's generated
// spec: the package's exported API, declared as uninterpreted pure reads, so
// a clause may call it. There is no .spec file to read -- the declarations
// are the package's own Go declarations, made where a clause calls one.

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"go/types"
	"strconv"
	"strings"
)

// isGnoPkgPath reports whether a `use` name is a Gno import path rather than
// a shipped .spec module. An import path's first element holds a dot.
func isGnoPkgPath(name string) bool {
	if name == "" || strings.ContainsAny(name, " \t") {
		return false
	}
	first, _, _ := strings.Cut(name, "/")
	return strings.Contains(first, ".")
}

// gnoSpecPackage is the imported package a `use` names, or nil when this file
// does not import it: a spec cannot name a package the file cannot name.
func (t *translator) gnoSpecPackage(path string) *types.Package {
	if t.ti == nil || t.ti.pkg == nil {
		return nil
	}
	for _, imp := range t.ti.pkg.Imports() {
		if imp.Path() == path {
			return imp
		}
	}
	return nil
}

// heapFree reports whether a type's Viper encoding carries no reference, so
// a function of it is a function of the values alone. A pointer, slice, map,
// interface or func reads heap, and so does an aggregate holding one.
func heapFree(typ types.Type) bool {
	switch u := types.Unalias(typ).Underlying().(type) {
	case *types.Basic:
		return u.Kind() != types.UnsafePointer
	case *types.Array:
		return heapFree(u.Elem())
	case *types.Struct:
		for i := 0; i < u.NumFields(); i++ {
			if !heapFree(u.Field(i).Type()) {
				return false
			}
		}
		return true
	}
	return false
}

// gnoSpecHeapReason says why sig cannot be a pure term, or "" when it can.
// A term of a reference is frozen across writes to the heap that reference
// names, so only a function of values alone is sound.
func gnoSpecHeapReason(sig *types.Signature) string {
	if sig == nil {
		return "it has no signature"
	}
	if sig.Recv() != nil && !heapFree(sig.Recv().Type()) {
		return "it reads heap through its receiver"
	}
	for i := 0; i < sig.Params().Len(); i++ {
		if !heapFree(sig.Params().At(i).Type()) {
			return "it may read heap through an argument"
		}
	}
	if sig.Results().Len() != 1 {
		return "it does not return exactly one value"
	}
	if !heapFree(sig.Results().At(0).Type()) {
		return "it returns a reference"
	}
	return ""
}

// gnoSpecDeclaredPure reports whether obj's own package explicitly declares
// it pure: `// @ pure` above the declaration, or an `assume pure func`
// naming it in that package's ghost block. A signature cannot show purity.
func (t *translator) gnoSpecDeclaredPure(obj *types.Func) bool {
	if t.ti == nil || obj == nil || obj.Pkg() == nil {
		return false
	}
	files := t.ti.impAST[obj.Pkg().Path()]
	if len(files) == 0 {
		return false
	}
	funcs, methods := astFuncs(files)
	fd := findFunc(obj, funcs, methods)
	if fd == nil {
		return false
	}
	if pureMarker(fd.Doc) {
		return true
	}
	return assumedPure(files, obj, fd)
}

// pureMarker reports whether a declaration's doc group carries `// @ pure`.
func pureMarker(cg *ast.CommentGroup) bool {
	if cg == nil {
		return false
	}
	for _, c := range cg.List {
		rest, ok := strings.CutPrefix(strings.TrimSpace(c.Text), "//")
		if !ok {
			continue
		}
		if f := strings.Fields(rest); len(f) == 2 && f[0] == "@" && f[1] == "pure" {
			return true
		}
	}
	return false
}

// assumedPure scans a package's own ghost blocks for an `assume pure func`
// that declares obj pure: same package, same name, same signature.
func assumedPure(files []*ast.File, obj *types.Func, fd *ast.FuncDecl) bool {
	for _, f := range files {
		for _, cg := range f.Comments {
			for _, c := range cg.List {
				if !strings.HasPrefix(strings.TrimSpace(c.Text), "/*@") {
					continue
				}
				for _, line := range strings.Split(c.Text, "\n") {
					line = strings.TrimSpace(line)
					rest, ok := strings.CutPrefix(line, "assume pure func ")
					if ok && pureDeclMatches(f, rest, obj, fd) {
						return true
					}
				}
			}
		}
	}
	return false
}

// pureDeclMatches: an `assume pure func` line declares obj pure only when it
// is unqualified (this package's function) and its receiver and parameter and
// result types match obj's signature. A qualified name is another package's.
func pureDeclMatches(f *ast.File, decl string, obj *types.Func, fd *ast.FuncDecl) bool {
	sig, _ := obj.Type().(*types.Signature)
	if sig == nil || fd == nil {
		return false
	}
	decl = strings.TrimSpace(decl)
	if strings.HasPrefix(decl, "(") {
		closeAt := matchParen(decl)
		if closeAt < 0 || fd.Recv == nil || sig.Recv() == nil {
			return false
		}
		fields := strings.Fields(decl[1:closeAt])
		if len(fields) < 2 || !typeStringMatches(f, obj, strings.Join(fields[1:], " "), sig.Recv().Type()) {
			return false
		}
		decl = strings.TrimSpace(decl[closeAt+1:])
	} else if fd.Recv != nil || sig.Recv() != nil {
		return false
	}
	open := strings.Index(decl, "(")
	if open < 0 {
		return false
	}
	// A qualified head names obj only when it is this package's own name.
	if !declNameMatches(f, obj, strings.TrimSpace(decl[:open])) {
		return false
	}
	node, err := parser.ParseFile(token.NewFileSet(), "", "package p\nfunc F"+decl[open:]+" {}", parser.SkipObjectResolution)
	if err != nil || len(node.Decls) != 1 {
		return false
	}
	gd, ok := node.Decls[0].(*ast.FuncDecl)
	if !ok {
		return false
	}
	params, results := flatFieldTypes(gd.Type.Params), flatFieldTypes(gd.Type.Results)
	if len(params) != sig.Params().Len() || len(results) != sig.Results().Len() {
		return false
	}
	for i, p := range params {
		if !typeTextMatches(f, obj, p, sig.Params().At(i).Type()) {
			return false
		}
	}
	for i, r := range results {
		if !typeTextMatches(f, obj, r, sig.Results().At(i).Type()) {
			return false
		}
	}
	return true
}

// declNameMatches: a declared function name names obj, unqualified or
// qualified by obj's own declaring package. Another package's name does not.
func declNameMatches(f *ast.File, obj *types.Func, decl string) bool {
	name, qual := decl, ""
	if i := strings.LastIndex(decl, "."); i >= 0 {
		name, qual = decl[i+1:], decl[:i]
		if strings.Contains(qual, ".") {
			return false
		}
	}
	if name != obj.Name() {
		return false
	}
	return qual == "" || ownQualifier(f, obj, qual)
}

// ownQualifier: qual names obj's declaring package, not an import of it.
func ownQualifier(f *ast.File, obj *types.Func, qual string) bool {
	if obj.Pkg() == nil {
		return false
	}
	if dep := importedAs(f, obj, qual); dep != "" {
		return dep == obj.Pkg().Path()
	}
	return qual == obj.Pkg().Name()
}

// importedAs gives the import path qual names in f, or "" when it names none.
func importedAs(f *ast.File, obj *types.Func, qual string) string {
	if obj.Pkg() == nil {
		return ""
	}
	for _, imp := range f.Imports {
		path, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			continue
		}
		var dep *types.Package
		for _, p := range obj.Pkg().Imports() {
			if p.Path() == path {
				dep = p
				break
			}
		}
		if dep == nil {
			continue
		}
		name := dep.Name()
		if imp.Name != nil {
			name = imp.Name.Name
		}
		if name == qual {
			return path
		}
	}
	return ""
}

// localizeType strips obj's own package qualifier from a declared type, so a
// self-qualified `pkg.ID` compares with the local go/types `ID`.
func localizeType(f *ast.File, obj *types.Func, want string) string {
	if obj.Pkg() == nil || importedAs(f, obj, obj.Pkg().Name()) != "" {
		return want
	}
	return strings.ReplaceAll(want, obj.Pkg().Name()+".", "")
}

// flatFieldTypes gives one type per parameter, repeating a grouped name list.
func flatFieldTypes(fl *ast.FieldList) []ast.Expr {
	if fl == nil {
		return nil
	}
	var out []ast.Expr
	for _, f := range fl.List {
		n := len(f.Names)
		if n == 0 {
			n = 1
		}
		for i := 0; i < n; i++ {
			out = append(out, f.Type)
		}
	}
	return out
}

// typeTextMatches compares a type as the package's own files spell it with the
// go/types type of the same position.
func typeTextMatches(f *ast.File, obj *types.Func, expr ast.Expr, typ types.Type) bool {
	var b strings.Builder
	if err := printer.Fprint(&b, token.NewFileSet(), expr); err != nil {
		return false
	}
	return typeStringMatches(f, obj, b.String(), typ)
}

// typeStringMatches resolves package qualifiers by the file's imports.
func typeStringMatches(f *ast.File, obj *types.Func, want string, typ types.Type) bool {
	qual := func(p *types.Package) string {
		if p == nil || p == obj.Pkg() {
			return ""
		}
		for _, imp := range f.Imports {
			path, err := strconv.Unquote(imp.Path.Value)
			if err != nil || path != p.Path() {
				continue
			}
			if imp.Name != nil {
				return imp.Name.Name
			}
			return p.Name()
		}
		return p.Name()
	}
	return types.TypeString(types.Unalias(typ), qual) == localizeType(f, obj, want)
}

// gnoSpecReason says why obj cannot be a pure term, or "" when it can.
// A pure term needs an explicit author contract; a signature alone cannot
// show that a function reads no heap and no package state.
func (t *translator) gnoSpecReason(obj *types.Func) string {
	if obj == nil {
		return "it has no signature"
	}
	sig, ok := obj.Type().(*types.Signature)
	if !ok {
		return "it has no signature"
	}
	if why := gnoSpecHeapReason(sig); why != "" {
		return why
	}
	if !t.gnoSpecDeclaredPure(obj) {
		return "has no explicit pure contract in its package (a `// @ pure` or `assume pure func`), and a pure read requires an explicit pure contract"
	}
	return ""
}

// declareGnoSpecCall declares the Viper name a clause calls, from the Go
// function it names. Only a function its package explicitly declares pure
// becomes a pure term; a heap-reading or undeclared one is refused, since
// its term would be frozen across writes. A body call stays opaque.
func (t *translator) declareGnoSpecCall(obj *types.Func, name string) bool {
	if obj == nil || name == "" {
		return false
	}
	if t.declared[name] {
		return t.pure[name]
	}
	sig, ok := obj.Type().(*types.Signature)
	if !ok || sig.Variadic() || sig.TypeParams() != nil || sig.Results().Len() != 1 {
		return false
	}
	if sig.Recv() != nil && types.IsInterface(sig.Recv().Type()) {
		return false
	}
	if t.gnoSpecReason(obj) != "" {
		return false
	}
	param := func(typ types.Type) string {
		if v := t.viperOf(typ); v != "" {
			return v
		}
		return "Ref"
	}
	var params []string
	if sig.Recv() != nil {
		params = append(params, "a0: "+param(sig.Recv().Type()))
	}
	for i := 0; i < sig.Params().Len(); i++ {
		params = append(params, fmt.Sprintf("a%d: %s", len(params), param(sig.Params().At(i).Type())))
	}
	res := param(sig.Results().At(0).Type())
	t.extern[name] = fmt.Sprintf("// %s: a call into another Gno package, declared by its generated spec.\n"+
		"// It is a function of values alone: a premise.\nfunction %s(%s): %s\n",
		t.foreignDisplay(obj), name, strings.Join(params, ", "), res)
	t.externOrder = append(t.externOrder, name)
	t.declared[name], t.pure[name] = true, true
	if t.noContract == nil {
		t.noContract = map[string]bool{}
	}
	t.noContract[name] = true // a body call still promises nothing
	t.sigs[name], t.results[name] = res, 1
	if t.assumeObj == nil {
		t.assumeObj = map[string][]*types.Func{}
	}
	t.assumeObj[name] = append(t.assumeObj[name], obj)
	t.premises = append(t.premises, name+": declared pure by the author's `// @ pure` / `assume pure func` contract on "+t.foreignDisplay(obj))
	return true
}

// useGnoSpec says whether this file imported the package obj belongs to.
func (t *translator) useGnoSpec(obj *types.Func) bool {
	if obj == nil || obj.Pkg() == nil || len(t.gnoSpecPkgs) == 0 {
		return false
	}
	return t.gnoSpecPkgs[obj.Pkg().Path()]
}
