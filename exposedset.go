package main

// The exposed set, heap half (gnoprove-realms.md §3): the objects of this realm
// that reached a holder, by flow and cumulatively, named by access path from a
// package variable ("tree", "instances[*].token"). Ew are those of /p/ or unnamed
// type: at every re-entry point they are forgotten, and an invariant naming
// one is refused.

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"iter"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
)

func (t *translator) globalObj(name string) types.Object {
	if t.ti == nil || t.ti.pkg == nil {
		return nil
	}
	o := t.ti.pkg.Scope().Lookup(name)
	if _, ok := o.(*types.Var); !ok {
		return nil
	}
	return o
}

func (t *translator) eachNode(body gnolang.Body, f func(ns []gnolang.Node, n gnolang.Node)) {
	gnolang.Transcribe(&gnolang.BlockStmt{Body: body}, func(ns []gnolang.Node, _ gnolang.TransField, _ int,
		n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
		if stage == gnolang.TRANS_ENTER {
			f(ns, n)
		}
		return n, gnolang.TRANS_CONTINUE
	})
}

// refType: a value of typ can point at an object (not a bare number or string).
func refType(typ types.Type) bool {
	if typ == nil {
		return false
	}
	switch u := typ.Underlying().(type) {
	case *types.Basic:
		return false
	case *types.Struct:
		for i := 0; i < u.NumFields(); i++ {
			if refType(u.Field(i).Type()) {
				return true
			}
		}
		return false
	case *types.Array:
		return refType(u.Elem())
	}
	return true
}

// handsOver names the callee when the call gives its arguments to code that
// keeps them: a realm's function, or a function or interface value.
func (t *translator) handsOver(call *gnolang.CallExpr) string {
	if t.ti.denotesType(call.Func.GetSpan()) {
		return ""
	}
	switch f := call.Func.(type) {
	case *gnolang.NameExpr:
		if t.ownStaticCallee(call) {
			return ""
		}
		if _, builtin := types.Universe.Lookup(t.ti.builtin(f)).(*types.Builtin); builtin {
			return ""
		}
		if typ := t.ti.at(f.GetSpan()); typ != nil {
			if _, fv := typ.Underlying().(*types.Signature); fv && (t.ti.isGlobal(f.GetSpan()) || t.ti.isLocalVar(f.GetSpan()) || !t.declared[ident(string(f.Name))]) {
				return string(f.Name) + ", a function value"
			}
		}
	case *gnolang.SelectorExpr:
		var fn *types.Func
		if t.ti.isPackage(f.X.GetSpan()) {
			fn = t.ti.externFuncAt(f.GetSpan(), string(f.Sel))
		} else {
			fn = t.ti.methodOf(f.GetSpan(), string(f.Sel))
			if fn != nil {
				if sig, _ := fn.Type().(*types.Signature); sig != nil && sig.Recv() != nil && types.IsInterface(sig.Recv().Type()) {
					return callText(f) + ", an interface call"
				}
			}
		}
		if fn != nil && fn.Pkg() != nil && fn.Pkg() != t.ti.pkg && isRealmPath(fn.Pkg().Path()) {
			return callText(f) + ", another realm"
		}
		if fn == nil {
			if typ := t.ti.at(f.GetSpan()); typ != nil {
				if _, fv := typ.Underlying().(*types.Signature); fv {
					return callText(f) + ", a function value"
				}
			}
		}
	case *gnolang.IndexExpr, *gnolang.CallExpr, *gnolang.StarExpr, *gnolang.TypeAssertExpr:
		return callText(f) + ", a function value"
	case *gnolang.FuncLitExpr: // its body is this package's
	default:
		unlisted(f, kLeads) // only what gives a function
	}
	return ""
}

// clauseReads is one reading of a clause for the objects it depends on.
type clauseReads struct {
	t      *translator
	binder map[string]string // a type rule's binder or a predicate's parameter, and its object
	types  *specTrans
	in     map[string]bool // predicates already opened, with what they were handed
}

// predText is a predicate an author wrote: what a rule that names it says.
type predText struct {
	formals []string
	types   []types.Type
	src     string
}

// clauseObjects are the objects whose contents a clause reads, by path, each
// with its spelling in the clause: x of x.f, x[i], *x and x.m(), and what a call
// is handed. len and cap read a slice's header, == the pointer, owns a place.
func (t *translator) clauseObjects(clause string, binder map[string]string) []clauseRead {
	typs := map[string]types.Type{}
	for n, path := range binder {
		if t.pt != nil {
			typs[n] = t.pt.objs[strings.TrimPrefix(path, "@")].typ
		}
	}
	var out []clauseRead
	seen := map[[2]string]bool{}
	t.eachRead(clause, binder, typs, map[string]bool{}, func(path, spelled string, typ types.Type) {
		if k := [2]string{path, spelled}; !seen[k] {
			seen[k] = true
			out = append(out, clauseRead{path, spelled, typ})
		}
	})
	return out
}

// clauseRead is an object a clause reads: its path, its spelling, and the type
// of the expression (nil when unknown).
type clauseRead struct {
	path, spelled string
	typ           types.Type
}

func (t *translator) eachRead(clause string, binder map[string]string, typs map[string]types.Type, in map[string]bool, found func(path, spelled string, typ types.Type)) {
	sc := &specScope{names: map[string]types.Type{}}
	if t.ti != nil {
		sc.pkg = t.ti.pkg
	}
	for n, typ := range typs {
		if typ != nil {
			sc.names[n] = typ
		}
	}
	r := &clauseReads{t: t, binder: binder, types: &specTrans{t: t, sc: sc}, in: in}
	read := func(paths []string, e ast.Expr) {
		for _, p := range paths {
			found(p, types.ExprString(e), r.types.typeOfSpec(e))
		}
	}
	src := clause
	if !readPromise(src).read { // `for each` where no contract stands
		if out, bad := (&sugarEnv{t: t, sc: sc}).desugar(src); bad == "" {
			src = out
		}
	}
	for n, typ := range t.quantTypes(src) {
		if _, taken := sc.names[n]; !taken {
			sc.names[n] = typ
		}
	}
	err := visitPromise(src, func(n ast.Node, bound map[string]bool) bool {
		at := func(e ast.Expr) []string { return r.paths(e, bound) }
		whole := func(e ast.Expr) { // a struct or array used as a value is read whole
			switch typeUnder(r.types.typeOfSpec(e)).(type) {
			case nil:
				if _, call := ast.Unparen(e).(*ast.CallExpr); !call { // what a call reads is asked below
					read(at(e), e)
				}
			case *types.Struct, *types.Array:
				read(at(e), e)
			}
		}
		switch x := n.(type) {
		case *ast.SelectorExpr:
			paths := at(x.X)
			read(paths, x.X)
			for _, f := range r.embedded(x) { // a promoted field lies in another object
				paths = then(paths, "."+f)
				read(paths, x.X)
			}
		case *ast.IndexExpr:
			read(at(x.X), x.X)
		case *ast.SliceExpr:
			read(at(x.X), x.X)
		case *ast.StarExpr:
			read(at(x.X), x.X)
		case *ast.CallExpr:
			name := ""
			if id, ok := x.Fun.(*ast.Ident); ok {
				name = id.Name
			}
			switch name {
			case "same", "unchanged":
				for _, a := range x.Args {
					whole(a)
				}
				return true
			case "owns", "reads", "acc", "cap", "old", "oldAt", "implies", "ite", "unfolding":
				return true
			}
			for _, a := range x.Args {
				if _, flat := nonNil(r.types.typeOfSpec(a)).(*types.Basic); flat && r.types.typeOfSpec(a) != nil {
					continue // a number or string holds no object
				}
				for _, p := range at(a) {
					if name != "len" || r.mayBeMap(p, a) {
						read([]string{p}, a)
					}
				}
			}
			r.open(name, x, at, found)
		case *ast.BinaryExpr:
			if x.Op == token.EQL || x.Op == token.NEQ {
				whole(x.X)
				whole(x.Y)
			}
		case *ast.CompositeLit:
			for _, e := range x.Elts {
				if _, pair := e.(*ast.KeyValueExpr); !pair { // a pair is visited by itself
					whole(e)
				}
			}
		case *ast.KeyValueExpr:
			whole(x.Value)
		case *ast.Ident, *ast.ParenExpr, *ast.UnaryExpr, *ast.TypeAssertExpr: // what reads behind them is asked above
		default:
			unlisted(n, kValue) // only what reads an object
		}
		return true
	})
	if err != nil { // not Go: every variable it may name, and all they lead to
		for _, g := range slices.Sorted(maps.Keys(readPromise(clause).names)) {
			if t.pkgVarNames[gnolang.Name(g)] {
				for _, p := range r.reach(g) {
					found(p, g, nil)
				}
			}
		}
	}
}

// open reads the predicate a clause names: its body is part of the rule, with
// each parameter standing for what the call hands it (FP-193).
func (r *clauseReads) open(name string, call *ast.CallExpr, at func(ast.Expr) []string, found func(path, spelled string, typ types.Type)) {
	body, ok := r.t.predBodies[name]
	if !ok || r.t.pt == nil {
		return
	}
	typs := map[string]types.Type{}
	for i, f := range body.formals {
		typs[f] = body.types[i]
	}
	as := func(path, _ string, typ types.Type) { found(path, types.ExprString(call), typ) }
	enter := func(formal, path string) {
		key := name + " " + formal + " " + strings.Join(r.t.pt.objectsAt(path), " ")
		if !r.in[key] {
			r.in[key] = true
			binder := map[string]string{}
			for _, f := range body.formals {
				binder[f] = "" // not a package variable of that name
			}
			if formal != "" {
				binder[formal] = path
			}
			r.t.eachRead(body.src, binder, typs, r.in, as)
		}
	}
	enter("", "") // what it reads of the package itself
	for i, a := range call.Args {
		if i < len(body.formals) {
			for _, p := range at(a) {
				enter(body.formals[i], p)
			}
		}
	}
}

// reach is path and everything it leads to, as objects.
func (r *clauseReads) reach(path string) []string {
	out := []string{path}
	if r.t.pt == nil {
		return out
	}
	todo, seen := r.t.pt.objectsAt(path), map[string]bool{}
	for len(todo) > 0 {
		o := todo[0]
		if todo = todo[1:]; seen[o] {
			continue
		}
		seen[o] = true
		out = append(out, "@"+o)
		for _, c := range sortedKeys(r.t.pt.pts) {
			if strings.HasPrefix(c, o+".") {
				todo = append(todo, sortedKeys(r.t.pt.pts[c])...)
			}
		}
	}
	return out
}

func then(paths []string, step string) []string {
	out := make([]string, len(paths))
	for i, p := range paths {
		out[i] = p + step
	}
	return out
}

func (r *clauseReads) binds(name string) bool { _, ok := r.binder[name]; return ok }

// embedded are the embedded fields on the way from x to x.f.
func (r *clauseReads) embedded(x *ast.SelectorExpr) []string {
	typ := r.types.typeOfSpec(x.X)
	if typ == nil {
		return nil
	}
	_, index, _ := types.LookupFieldOrMethod(typ, true, r.types.sc.pkg, x.Sel.Name)
	var out []string
	for i := 0; i+1 < len(index); i++ {
		if p, ok := typ.Underlying().(*types.Pointer); ok {
			typ = p.Elem()
		}
		f := typ.Underlying().(*types.Struct).Field(index[i])
		out, typ = append(out, f.Name()), f.Type()
	}
	return out
}

// paths are the paths, from a package variable or a binder, that e may stand
// for; none when e is a number or a new value.
func (r *clauseReads) paths(e ast.Expr, bound map[string]bool) []string {
	switch x := e.(type) {
	case *ast.Ident:
		switch {
		case bound[x.Name]:
			return r.anyOf(e)
		case r.binds(x.Name):
			if p := r.binder[x.Name]; p != "" {
				return []string{p}
			}
			return r.anyOf(e)
		case r.t.pkgVarNames[gnolang.Name(x.Name)]:
			return []string{x.Name}
		}
	case *ast.ParenExpr:
		return r.paths(x.X, bound)
	case *ast.StarExpr:
		return r.paths(x.X, bound)
	case *ast.TypeAssertExpr:
		return r.paths(x.X, bound)
	case *ast.SliceExpr:
		return r.paths(x.X, bound)
	case *ast.SelectorExpr:
		out := r.paths(x.X, bound)
		for _, f := range r.embedded(x) {
			out = then(out, "."+f)
		}
		if len(out) == 0 {
			return r.anyOf(e)
		}
		return then(out, "."+x.Sel.Name)
	case *ast.IndexExpr:
		if out := r.paths(x.X, bound); len(out) > 0 {
			return then(out, "[*]")
		}
		return r.anyOf(e)
	case *ast.CallExpr:
		id, ok := x.Fun.(*ast.Ident)
		switch {
		case !ok || len(x.Args) == 0:
		case id.Name == "any" && len(x.Args) == 1:
			if _, flat := typeUnder(r.types.typeOfSpec(x.Args[0])).(*types.Basic); flat {
				return nil // a number or string in an interface is no object
			}
		case id.Name == "object" || id.Name == "obj" || id.Name == "stored" || id.Name == "bstored":
			return then(r.paths(x.Args[0], bound), "[*]")
		case id.Name == "old" || id.Name == "view": // view(s)[k] is s[k]
			return r.paths(x.Args[0], bound)
		case (id.Name == "ite" || id.Name == "oldAt" || id.Name == "unfolding") && len(x.Args) > 1:
			var out []string
			for _, a := range x.Args[1:] {
				out = append(out, r.paths(a, bound)...)
			}
			return out
		}
		return r.anyOf(e)
	case *ast.CompositeLit, *ast.UnaryExpr: // a new value; & is no word of a rule
	default:
		unlisted(x, kValue) // only what leads to an object
	}
	return nil
}

// anyOf is every object that left the realm and that e, which no path spells
// (a quantifier's variable, a method's result), may point at by its type.
func (r *clauseReads) anyOf(e ast.Expr) []string {
	if r.t.pt == nil {
		return nil
	}
	typ := r.types.typeOfSpec(e)
	var to types.Type // nil: any
	if typ != nil {
		switch u := nonNil(typ).(type) {
		case *types.Pointer:
			to = u.Elem()
		case *types.Slice, *types.Map:
			to = typ
		case *types.Interface:
		default:
			return nil // a value holds its own copy
		}
	}
	held := map[string]bool{}
	for _, v := range r.t.pt.vars {
		for _, p := range r.reach(v) {
			held[p] = true
		}
	}
	var out []string
	for _, o := range sortedKeys(r.t.pt.exposed) {
		is := r.t.pt.objs[o].typ
		if is != nil {
			if p, ok := is.Underlying().(*types.Pointer); ok {
				is = p.Elem()
			}
		}
		if held["@"+o] && (to == nil || is == nil || types.Identical(is, to)) {
			out = append(out, "@"+o)
		}
	}
	return out
}

// quantTypes are the variables src's quantifiers bind, with their types; a
// name bound at two types has none.
func (t *translator) quantTypes(src string) map[string]types.Type {
	out := map[string]types.Type{}
	toks := specTokens(src)
	for i := range toks {
		if !bareAt(toks, i) || toks[i].lit != "forall" && toks[i].lit != "exists" || i+2 >= len(toks) || toks[i+1].tok != token.IDENT {
			continue
		}
		end := i + 2
		for end < len(toks) && toks[end].tok != token.COLON {
			end++
		}
		if end == len(toks) {
			continue
		}
		typ := t.resolveTypeName(strings.TrimSpace(src[toks[i+1].end:toks[end].pos]))
		if was, seen := out[toks[i+1].lit]; seen && (was == nil || typ == nil || !types.Identical(was, typ)) {
			typ = nil
		}
		out[toks[i+1].lit] = typ
	}
	return out
}

// mayBeMap: e, at path, may be a map, whose length is part of its contents.
func (r *clauseReads) mayBeMap(path string, e ast.Expr) bool {
	isMap := func(typ types.Type) bool {
		if typ == nil {
			return false
		}
		_, ok := nonNil(typ).(*types.Map)
		return ok
	}
	if r.t.pt != nil {
		for _, o := range r.t.pt.objectsAt(path) {
			if isMap(r.t.pt.objs[o].typ) {
				return true
			}
		}
	}
	return isMap(r.types.typeOfSpec(e))
}

var reGlobLoc = regexp.MustCompile(`^(?:globals\(\)\.glob_(\w+)|glob_(\w+)\(\))$`)
var reAlocBase = regexp.MustCompile(`aloc\(([^,]+)\.slice_arr`)

// fieldOf is the Gno field a Viper field of a struct stands for, or "". Only
// the struct table can split Owner_field: both parts may hold underscores,
// and a type may be called ptr, slice or glob.
func (t *translator) fieldOf(viper string) string {
	for i := range viper {
		if viper[i] == '_' && slices.ContainsFunc(t.fields[viper[:i]], func(f structField) bool { return f.name == viper[i+1:] }) {
			return viper[i+1:]
		}
	}
	return ""
}

// vprPath is the access path a Viper reference expression spells, or "".
func (t *translator) vprPath(e string) string {
	e = strings.TrimSpace(e)
	if m := reGlobLoc.FindStringSubmatch(e); m != nil {
		return m[1] + m[2]
	}
	i := strings.LastIndex(e, ".")
	if i < 0 || strings.HasSuffix(e, ")") {
		return ""
	}
	base, field := t.vprPath(e[:i]), e[i+1:]
	if f := t.fieldOf(field); base != "" && f != "" {
		return base + "." + f
	}
	if base == "" || strings.HasPrefix(field, "slice_") || strings.HasPrefix(field, "map_") {
		return ""
	}
	if strings.HasPrefix(field, "ptr_") {
		return base
	}
	if j := strings.LastIndex(field, "_"); j >= 0 {
		field = field[j+1:]
	}
	return base + "." + field
}

// locObject is the path of the object a held location belongs to, or "": a
// package variable's own slot or a slice header is the realm's, not an object.
func (t *translator) locObject(loc string) string {
	if q, ok := strings.CutPrefix(loc, quantPrefix); ok {
		if m := reAlocBase.FindStringSubmatch(q); m != nil {
			return t.vprPath(m[1])
		}
		return ""
	}
	if m := rePredInst.FindStringSubmatch(loc); m != nil && strings.HasSuffix(loc, ")") && !strings.HasPrefix(loc, "globals()") {
		arg := loc[len(m[0]):]
		depth, cut := 0, len(arg)-1
		for i, r := range arg {
			if r == '(' {
				depth++
			} else if r == ')' {
				depth--
			} else if r == ',' && depth == 0 {
				cut = i
				break
			}
		}
		return t.vprPath(arg[:cut])
	}
	i := strings.LastIndex(loc, ".")
	if i < 0 {
		return ""
	}
	field := loc[i+1:]
	if t.fieldOf(field) != "" {
		return t.vprPath(loc[:i])
	}
	if strings.HasPrefix(field, "slice_") || strings.HasPrefix(field, "glob_") {
		return ""
	}
	if strings.HasPrefix(field, "map_") {
		return t.vprPath(loc[:i])
	}
	if strings.HasPrefix(field, "ptr_") {
		return ""
	}
	return t.vprPath(loc[:i])
}

// exposedObjects builds and solves the package's points-to system, and notes
// one EXPOSED entry per exposed object a package variable reaches.
func (t *translator) exposedObjects(files []*gnolang.FileNode, srcs [][]string, tis []*typeIndex) {
	p := newPointsTo()
	p.code = t.ti.codeIndexOf()
	p.named, p.pkg = p.code.named, t.ti.pkg
	p.own = func(pk *types.Package) bool { return t.isLocalPkg(pk) || t.ti != nil && pk == t.ti.pkg }
	p.forged = t.forgeable
	p.foreign = t.foreignTypesOf(p)
	names := map[*types.Named][]string{}
	p.methods = func(n *types.Named) []string {
		if _, ok := names[n]; !ok {
			names[n] = t.methodNames(n)
		}
		return names[n]
	}
	t.pt, t.ptFuncs, t.ptTi = p, map[string]*gnolang.FuncDecl{}, map[string]*typeIndex{}
	t.ownSitePrefixes = map[string]bool{}
	for _, ti := range tis {
		if ti != nil && ti.self != "" {
			t.ownSitePrefixes[strings.ReplaceAll(ti.self, ".", "_")+":"] = true
		}
	}
	p.litResults, p.funcs, p.stays = map[string]int{}, t.ptFuncs, map[string]bool{}
	if ptDebug {
		p.visited, p.called = map[gnolang.Node]int{}, map[*gnolang.CallExpr]bool{}
		p.wired, p.argWired = map[gnolang.Node]bool{}, map[string]bool{}
		p.ifaceLib, p.mvWired = map[*gnolang.CallExpr]bool{}, map[string]bool{}
		t.ptFiles = files
	}
	type fn struct {
		fd    *gnolang.FuncDecl
		lines []string
		ti    *typeIndex
	}
	var fns []fn
	var decls []fn // package-level ValueDecls, by file
	var vds []*gnolang.ValueDecl
	for i, f := range files {
		t.lines, t.ti = srcs[i], tis[i]
		if t.ti == nil || t.ti.pkg == nil || t.stampMode() == "p" {
			continue
		}
		for _, d := range f.Decls {
			switch x := d.(type) {
			case *gnolang.FuncDecl:
				if x.Body != nil {
					fns = append(fns, fn{x, srcs[i], tis[i]})
					t.ptFuncs[t.declName(x)] = x
					t.ptTi[t.declName(x)] = tis[i]
				}
			case *gnolang.ValueDecl:
				if !x.Const {
					decls = append(decls, fn{nil, srcs[i], tis[i]})
					vds = append(vds, x)
				}
			default:
				unlisted(x, kAny&^kSpells) // a type, an import: no code
			}
		}
	}
	if len(fns)+len(vds) == 0 {
		return
	}
	saveLocals := t.locals
	t.locals = map[string]bool{}
	defer func() { t.locals = saveLocals }()
	for k, vd := range vds {
		t.lines, t.ti = decls[k].lines, decls[k].ti
		w := &ptWalk{t: t, p: p, fn: "pkg", gno: "a package initializer", lost: true}
		if k == 0 {
			p.mix(t.ti, nil, w.fn)
		}
		for i := range vd.NameExprs {
			name := string(vd.NameExprs[i].Name)
			o := t.globalObj(name)
			if o == nil {
				if i < len(vd.Values) && len(vd.Values) == len(vd.NameExprs) {
					w.eval(vd.Values[i]) // `var _ T = v`: wired all the same
				}
				continue
			}
			p.vars = append(p.vars, name)
			p.alloc("var:"+name, "gv:"+name, o.Type()) // the variable's own storage
			if exported(name) {
				p.exits = append(p.exits, ptExit{"var:" + name, "an exported package variable", false})
			}
			if i < len(vd.Values) && len(vd.Values) == len(vd.NameExprs) {
				p.copyTo("var:"+name, w.eval(vd.Values[i]))
			}
		}
		if len(vd.Values) == 1 && len(vd.NameExprs) > 1 {
			if call, ok := vd.Values[0].(*gnolang.CallExpr); ok {
				for i := range vd.NameExprs {
					p.copyTo("var:"+string(vd.NameExprs[i].Name), w.call(call, i))
				}
			} else { // v, ok = m[k] / x.(T)
				src := w.eval(vd.Values[0])
				for i := range vd.NameExprs {
					p.copyTo("var:"+string(vd.NameExprs[i].Name), src)
				}
			}
		}
	}
	src := map[string]fn{}
	for _, f := range fns {
		t.lines, t.ti = f.lines, f.ti
		t.ptFunc(p, f.fd)
		src[t.declName(f.fd)] = f
	}
	t.typeOut = t.typeOutOf(p)
	for again := true; again; {
		p.solve()
		t.applyTypeOut(p, t.typeOut) // what the types let out has a holder too
		again = t.ptHeld(p, func(name string) (*gnolang.FuncDecl, []string, *typeIndex) {
			f := src[name]
			return f.fd, f.lines, f.ti
		})
	}
	seen := map[string]bool{}
	for _, o := range sortedKeys(p.exposed) {
		e := p.exposed[o]
		if isExt(o) || e[1] == "" || seen[e[1]] || p.sealed(o) {
			continue
		}
		seen[e[1]] = true
		t.noteExposed(fmt.Sprintf("%s (%s)", e[1], e[0]))
	}
}

// sealed: o stands for what a library made, all of it structs of its own with
// no exported field: nothing said here can be about them (errors.New).
func (p *pointsTo) sealed(o string) bool {
	k := p.hidden[o]
	if !strings.HasPrefix(o, "own:") || k == nil || k.any || k.none() {
		return false
	}
	for _, typ := range k.list {
		n, ok := types.Unalias(typ).(*types.Named)
		if !ok || n.Obj().Pkg() == nil || p.own(n.Obj().Pkg()) {
			return false
		}
		st, ok := n.Underlying().(*types.Struct)
		if !ok {
			return false
		}
		for i := range st.NumFields() {
			if f := st.Field(i); f.Exported() || refType(f.Type()) {
				return false
			}
		}
	}
	return true
}

// ptFunc wires one function: its body, its exits as an entry, and what leaves
// its frame (escaping literals' captures, &x, method-value receivers).
func (t *translator) ptFunc(p *pointsTo, fd *gnolang.FuncDecl) {
	name := t.declName(fd)
	gno := gnoDisplayName(fd)
	w := &ptWalk{t: t, p: p, fn: "fn:" + name, gno: gno, lost: !t.caught(fd)}
	t.ptTyped(p, fd, w.fn)
	w.stmts(fd.Body, "fn:"+name+":result", &fd.Type)
	if exported(gno) || t.escapes[name] {
		t.ptOutside(p, fd, "returned by "+gno)
	}
	t.ptFrameExits(p, fd, w)
}

// ptTyped gives the cells of fd's parameters and results, named after at, their types.
func (t *translator) ptTyped(p *pointsTo, fd *gnolang.FuncDecl, at string) {
	sig := t.signatureOf(fd)
	if sig == nil {
		return
	}
	p.mix(t.ti, fd, at)
	var params []string
	for _, q := range fd.Type.Params {
		params = append(params, at+":"+string(q.Name))
	}
	p.typed(params, sig.Params())
	p.typed(resultCells(at+":result", sig), sig.Results())
	if fd.IsMethod && sig.Recv() != nil {
		p.typed([]string{at + ":" + string(fd.Recv.Name)}, types.NewTuple(sig.Recv()))
	}
}

// ptOutside wires fd's copy as called from outside, once: what it allocates
// for an outside caller is not what the realm's own calls allocate.
func (t *translator) ptOutside(p *pointsTo, fd *gnolang.FuncDecl, how string) {
	name := t.declName(fd)
	if p.outside[name] {
		return
	}
	p.outside[name] = true
	x := &ptWalk{t: t, p: p, fn: "fx:" + name, gno: gnoDisplayName(fd), ctx: "@x", lost: !t.caught(fd)}
	t.ptTyped(p, fd, x.fn)
	x.stmts(fd.Body, "fx:"+name+":result", &fd.Type)
	for j := 0; j < max(len(fd.Type.Results), 1); j++ {
		p.exits = append(p.exits, ptExit{fmt.Sprintf("fx:%s:result:%d", name, j), how, false})
	}
	for _, q := range fd.Type.Params {
		p.handed("fx:" + name + ":" + string(q.Name))
	}
	if fd.IsMethod {
		p.handed("fx:" + name + ":" + string(fd.Recv.Name))
	}
	t.ptFrameExits(p, fd, x)
}

// ptHeld is one round of the fixpoint between the flow and the exposure: a
// held own object is the receiver of its type's exported methods (rule #1:
// they run under V for the holder); a held function value may be called; a
// held literal's captures and results leave. True when it wired anything new.
func (t *translator) ptHeld(p *pointsTo, decl func(string) (*gnolang.FuncDecl, []string, *typeIndex)) bool {
	saveLines, saveTi := t.lines, t.ti
	defer func() { t.lines, t.ti = saveLines, saveTi }()
	changed := false
	outside := func(name, how string) *gnolang.FuncDecl {
		fd, lines, ti := decl(name)
		if fd == nil {
			return nil
		}
		if !p.outside[name] {
			t.lines, t.ti = lines, ti
			t.ptOutside(p, fd, how)
			changed = true
		}
		return fd
	}
	recvTo := func(fd *gnolang.FuncDecl, key, from string, obj bool) {
		if fd == nil || !fd.IsMethod || fd.Recv.Name == "" || fd.Recv.Name == "_" || p.live[key] {
			return
		}
		p.live[key], changed = true, true
		cell := "fx:" + t.declName(fd) + ":" + string(fd.Recv.Name)
		if obj {
			p.add(cell, from)
		} else {
			p.copyTo(cell, from)
		}
	}
	lentTo := func(fd *gnolang.FuncDecl) { // another realm runs fd now, on what it stored
		if fd == nil {
			return
		}
		name := t.declName(fd)
		if !p.ran[name] {
			p.ran[name], changed = true, true
			if fn := t.funcObject(fd); fn != nil {
				p.others = append(p.others, tupleTypes(fn.Type().(*types.Signature).Results())...)
			}
		}
		for _, q := range fd.Type.Params {
			changed = p.add("fx:"+name+":"+string(q.Name), extObj) || changed
		}
	}
	for _, cb := range p.callbacks { // a library calls a callback with what it likes
		for _, o := range sortedKeys(p.pts[cb.fn]) {
			for _, q := range p.heldParams(o) {
				if typ := p.cellTyp[q]; cb.known && typ != nil && !types.IsInterface(typ) && leadsOn(typ, 0) {
					continue
				}
				changed = p.add(q, p.givenObj(extLib, q)) || changed
			}
		}
	}
	for i, l := range p.libs { // what a library lends to another realm's code
		if key := fmt.Sprintf("lib|%d", i); !p.live[key] && p.runsForeign(l) {
			p.live[key], changed = true, true
			p.others = append(p.others, l.given...)
			for _, c := range l.all {
				p.exits = append(p.exits, ptExit{c, "handed to " + l.how + ", which may run another realm's code", false})
			}
		}
	}
	for _, o := range sortedKeys(p.exposed) {
		if isExt(o) {
			continue
		}
		how := p.exposed[o][0]
		switch {
		case strings.HasPrefix(o, "fnval:"):
			fd := outside(fnvalName(o), "returned by "+fnvalName(o)+", a function value held outside")
			if p.lent[o] {
				lentTo(fd)
			}
			if recv, ok := p.mvRecv[o]; ok {
				recvTo(fd, "mv|"+o, recv, false)
			}
		case p.lits[o]:
			for _, q := range p.litParams[o] { // its holder calls it with anything
				changed = p.handed(q) || changed
				if p.lent[o] { // another realm runs it now, on what it stored
					changed = p.add(q, extObj) || changed
				}
			}
			if ex := p.litExits[o]; len(ex) > 0 && !p.live["lit|"+o] {
				p.live["lit|"+o], changed = true, true
				for _, e := range ex {
					p.exits = append(p.exits, ptExit{e.cell, e.how + ", and it left the realm by " + how, false})
				}
			}
			if n := p.litResults[o]; n > 0 && !p.live["results|"+o] { // also of one in a package variable
				p.live["results|"+o], changed = true, true
				for j := range n {
					p.exits = append(p.exits, ptExit{fmt.Sprintf("lit:%s:%d", o, j), "returned by a function literal that left the realm by " + how, false})
				}
			}
		default:
			if p.held[o] && p.ewHeld(o) { // a holder may write any of its fields (borrow rule #2): the Ew havoc
				for _, f := range p.allFields(o) {
					if ft := p.fieldType(o, f); ft == nil || refType(ft) { // a number leads to nothing
						changed = p.add(p.fieldCell(o, f), extObj) || changed
					}
				}
			}
			for _, r := range p.methodReceivers(o) {
				n := p.namedOf(r)
				for i := 0; n != nil && i < n.NumMethods(); i++ {
					m := n.Method(i)
					sig, _ := m.Type().(*types.Signature)
					if !m.Exported() || sig == nil || sig.Recv() == nil {
						continue
					}
					name := methodName(t.typeNameOf(sig.Recv().Type()), m.Name())
					recvTo(outside(name, "returned by "+name), "recv|"+r+"|"+name, r, true)
				}
			}
		}
	}
	for _, o := range sortedKeys(p.lent) {
		if typ := p.objs[o].typ; typ != nil {
			p.others = append(p.others, typ)
		}
	}
	for i := 0; i < len(p.others); i++ { // grows: what they run gives back more
		typ := p.others[i]
		if p.live["given|"+typeKey(typ)] {
			continue
		}
		p.live["given|"+typeKey(typ)] = true
		p.others = append(p.others, givenBack(typ)...)
		for _, name := range t.ownMethodsIn(typ) {
			if fd := p.funcs[name]; exported(string(fd.Name)) {
				lentTo(outside(name, "returned by "+name))
			}
		}
	}
	return changed
}

// ewHeld: o is an exposed object of a /p/ or unnamed type a holder can write.
func (p *pointsTo) ewHeld(o string) bool {
	if o == extObj || strings.HasPrefix(o, "fnval:") || p.lits[o] || p.ownTyped(o) {
		return false
	}
	typ := p.objs[o].typ
	if typ == nil {
		return p.hidden[o].keeps() // what a library made: a number leads to nothing
	}
	if ptr, ok := typ.Underlying().(*types.Pointer); ok {
		typ = ptr.Elem()
	}
	switch typ.Underlying().(type) {
	case *types.Struct, *types.Array, *types.Slice, *types.Map:
		return true
	}
	return false
}

// allFields are o's field names, or its contents ("[*]", a map's keys "[k]").
func (p *pointsTo) allFields(o string) []string {
	typ := p.objs[o].typ
	if typ == nil {
		return []string{"[*]", "[k]"}
	}
	if ptr, ok := typ.Underlying().(*types.Pointer); ok {
		typ = ptr.Elem()
	}
	switch u := typ.Underlying().(type) {
	case *types.Struct:
		var out []string
		for i := 0; i < u.NumFields(); i++ {
			out = append(out, u.Field(i).Name())
		}
		return out
	case *types.Map:
		return []string{"[*]", "[k]"}
	}
	return []string{"[*]"}
}

// bySpan yields the nodes of one function in source order, so that the reason
// printed for what several of them let out is always the same.
func bySpan[K interface {
	comparable
	GetSpan() gnolang.Span
}](m map[K]string) iter.Seq2[K, string] {
	keys := slices.SortedFunc(maps.Keys(m), func(a, b K) int { return a.GetSpan().Compare(b.GetSpan()) })
	return func(yield func(K, string) bool) {
		for _, k := range keys {
			if !yield(k, m[k]) {
				return
			}
		}
	}
}

// ptFrameExits: what leaves fd's frame in w's copy (escaping literals'
// captures and results, &x, method-value receivers).
func (t *translator) ptFrameExits(p *pointsTo, fd *gnolang.FuncDecl, w *ptWalk) {
	t.escapeScan(fd)
	exitOut := func(cell, how string) {
		if cell != "" {
			p.exits = append(p.exits, ptExit{cell, how, false})
		}
	}
	out := exitOut
	for x, why := range bySpan(t.litEsc) {
		// kept by an own callee, or lent to a library: out when the flow exposes it
		held, lent := why == "", t.inCall[why]
		if t.litStays[x] {
			p.stays[w.site(x)] = true
		}
		if held {
			why = "handed to an own function"
		}
		if held || lent {
			out = func(cell, how string) {
				if cell == "" {
					return
				}
				p.litExits[w.site(x)] = append(p.litExits[w.site(x)], ptExit{cell, how, false})
				if lent {
					p.exits = append(p.exits, ptExit{cell, how, true})
				}
			}
		}
		at := fmt.Sprintf("captured by the literal at %s:%d, %s", t.ti.self, x.GetSpan().Pos.Line, why)
		inner := declaredIn(x)
		t.eachNode(x.Body, func(_ []gnolang.Node, n gnolang.Node) {
			if nm, ok := n.(*gnolang.NameExpr); ok && !inner[string(nm.Name)] {
				if c := w.localCell(nm); strings.HasPrefix(c, w.fn+":") {
					out(c, at) // a capture; a package variable is the realm's own
				}
			}
		})
		for j := 0; j < 4; j++ {
			out(fmt.Sprintf("lit:%s:%d", w.site(x), j), "returned by the literal at "+fmt.Sprintf("%s:%d, %s", t.ti.self, x.GetSpan().Pos.Line, why))
		}
		out = exitOut
	}
	for x, why := range bySpan(t.refEsc) {
		if why != "" {
			p.exits = append(p.exits, ptExit{w.eval(x.X), "its address " + why, t.inCall[why]})
		}
	}
	for x, why := range bySpan(t.mvEsc) {
		if why != "" {
			p.exits = append(p.exits, ptExit{w.eval(x.X), "the receiver of the method value ." + string(x.Sel) + ", " + why, t.inCall[why]})
		}
	}
}

// ewObj: the object is exposed and of a /p/ or unnamed type (borrow rule #2
// lets a holder write it); its type for the message.
func (t *translator) ewObj(o string) (string, bool) {
	if t.pt == nil || o == extObj {
		return "", false
	}
	if _, out := t.pt.exposed[o]; !out {
		return "", false
	}
	typ := t.pt.objs[o].typ
	if typ == nil {
		return "", false
	}
	return t.ewType(typ)
}

// ewType: a holder may write an object of type typ, or what a typ points to.
func (t *translator) ewType(typ types.Type) (string, bool) {
	if ptr, ok := typ.Underlying().(*types.Pointer); ok {
		typ = ptr.Elem()
	}
	qual := func(q *types.Package) string { return q.Name() }
	if n, ok := types.Unalias(typ).(*types.Named); ok && n.Obj().Pkg() != nil {
		pk := n.Obj().Pkg()
		if t.isLocalPkg(pk) || pk == t.ti.pkg || isRealmPath(pk.Path()) {
			return "", false
		}
		return types.TypeString(n, qual), true
	}
	switch typ.Underlying().(type) {
	case *types.Basic, *types.Signature, *types.Interface:
		return "", false
	}
	return types.TypeString(typ, qual), true
}

// outWrites: a holder may write o itself, or have a library write it: an
// element of a slice, or what a pointer to a number or a string points to, by
// its address. Its type for the message.
func (t *translator) outWrites(o string) (string, bool) {
	if typ, ew := t.ewObj(o); ew {
		return typ, true
	}
	if t.pt == nil || o == extObj || t.pt.objs[o].typ == nil {
		return "", false
	}
	if _, out := t.pt.exposed[o]; !out {
		return "", false
	}
	typ := t.pt.objs[o].typ
	if ptr, ok := typ.Underlying().(*types.Pointer); ok {
		if _, basic := ptr.Elem().Underlying().(*types.Basic); basic {
			return t.shortType(typ), t.nameable(ptr.Elem())
		}
		typ = ptr.Elem()
	}
	sl, ok := typ.Underlying().(*types.Slice)
	return t.shortType(typ), ok && t.nameable(sl.Elem())
}

// callerWrites: a caller that holds what a typ points to can change it.
func (t *translator) callerWrites(typ types.Type) bool {
	if types.IsInterface(typ) {
		return true
	}
	if ptr, ok := typeUnder(typ).(*types.Pointer); ok {
		if _, basic := ptr.Elem().Underlying().(*types.Basic); basic {
			return true
		}
	}
	if valueAgg(typ) {
		return false // a value is its own copy; what it holds is read on its own
	}
	_, ew := t.ewType(typ)
	return ew || t.forgeable(typ)
}

// forgeable: outside code can make an object of our type typ, and keep it: it
// converts a pointer to a struct of its own with the same fields, or hands a
// plain []T where a list type of ours is asked for.
func (t *translator) forgeable(typ types.Type) bool {
	if ptr, ok := typeUnder(typ).(*types.Pointer); ok {
		typ = ptr.Elem()
	}
	return t.spelledOutside(typeUnder(typ), map[types.Type]bool{})
}

// spelledOutside: code outside this package can write the type typ down.
func (t *translator) spelledOutside(typ types.Type, seen map[types.Type]bool) bool {
	if typ == nil || seen[typ] {
		return true
	}
	seen[typ] = true
	switch u := types.Unalias(typ).(type) {
	case *types.Named:
		pk := u.Obj().Pkg()
		return pk == nil || pk != t.ti.pkg && !t.isLocalPkg(pk) || u.Obj().Exported()
	case *types.Pointer:
		return t.spelledOutside(u.Elem(), seen)
	case *types.Slice:
		return t.spelledOutside(u.Elem(), seen)
	case *types.Array:
		return t.spelledOutside(u.Elem(), seen)
	case *types.Map:
		return t.spelledOutside(u.Key(), seen) && t.spelledOutside(u.Elem(), seen)
	case *types.Struct:
		for i := range u.NumFields() {
			if f := u.Field(i); !f.Exported() || !t.spelledOutside(f.Type(), seen) {
				return false
			}
		}
	case *types.Interface:
		for i := range u.NumMethods() {
			if !u.Method(i).Exported() {
				return false
			}
		}
	}
	return true
}

// keptByCaller: the path may hold an object an outsider passed in and can
// still write (borrow rule #2), or, by its type, one that left where the flow
// knows no object at all.
func (t *translator) keptByCaller(c clauseRead) string {
	if c.typ != nil && (!isRefKind(c.typ) || !t.callerWrites(c.typ)) {
		return ""
	}
	objs := t.pt.objectsAt(c.path)
	for _, o := range objs {
		if typ := t.pt.objs[o].typ; isExt(o) && o != extObj {
			if typ != nil && !t.callerWrites(typ) {
				continue
			}
			return "which may hold an object a caller passed in; the caller keeps its reference and may change it between transactions (borrow rule #2): store a copy, or drop it"
		}
	}
	if t.typeOut != nil && len(objs) == 0 && isRefKind(c.typ) { // nil in a /p/ package: its variables are frozen
		root, _ := t.pt.pathRoot(c.path)
		if how := t.typeOut.object(c.typ); how != "" && !t.typeOut.confined(root) {
			return "whose objects are not known, and its type leads out of the realm (" + how + "); keep the type inside the package, or drop it"
		}
	}
	return ""
}

// refuseEwInvariants refuses each realm invariant, type invariant, or rule
// (whether written inline, indented, in `/*@ ... @*/`, or in a sidecar `-spec`
// file) whose terms reach an exposed object of a /p/ or unnamed type.
func (t *translator) refuseEwInvariants(fn *gnolang.FileNode) {
	if t.pt == nil {
		return
	}
	seenClause := map[string]bool{}
	checkClause := func(lineNo int, clause string) {
		clause = strings.TrimSpace(clause)
		if clause == "" || seenClause[clause] {
			return
		}
		seenClause[clause] = true
		bounds := []map[string]string{nil}
		body := clause
		if m := typeInvRe.FindStringSubmatch(clause); m != nil {
			bounds, body = nil, m[3]
			binder := m[2]
			if binder == "" {
				if found := selectors(body, t.structNamed(m[1])); len(found) == 1 {
					binder = found[0]
				}
			}
			for _, o := range sortedKeys(t.pt.exposed) {
				if typ := t.pt.objs[o].typ; typ != nil && strings.TrimPrefix(t.typeNameOf(typ), "*") == m[1] {
					bounds = append(bounds, map[string]string{binder: "@" + o})
				}
			}
		}
		for _, b := range bounds {
			lentOnly := false // an object handed back: what a call lends it gives back
			for _, o := range b {
				lentOnly = isExt(strings.TrimPrefix(o, "@"))
			}
			for _, c := range t.clauseObjects(body, b) {
				if why := t.keptByCaller(c); why != "" {
					t.errorf(gnolang.Span{Pos: gnolang.Pos{Line: lineNo}}, "unsupported: invariant %s names %s, %s", clause, c.spelled, why)
					return
				}
				for _, o := range t.pt.objectsAt(c.path) {
					if o == extObj {
						t.errorf(gnolang.Span{Pos: gnolang.Pos{Line: lineNo}},
							"unsupported: invariant %s names %s, which may hold an object from another realm (a library result, a realm call's result or a holder's write) that changes between transactions; drop it or restate it over what this realm allocates",
							clause, c.spelled)
						return
					}
					if isExt(o) {
						continue
					}
					typ, ew := t.outWrites(o)
					if !ew || lentOnly && !t.pt.held[o] && !t.pt.typeHeld[o] {
						continue
					}
					e := t.pt.exposed[o]
					how := e[0]
					if e[1] != "" && e[1] != c.spelled && !strings.HasPrefix(e[0], "stored into") {
						how += " (as " + e[1] + ")"
					}
					t.errorf(gnolang.Span{Pos: gnolang.Pos{Line: lineNo}}, "unsupported: invariant %s names %s, which left the realm by %s and may change between transactions (borrow rule #2); state it as a type invariant of %s (T105+) or drop it",
						clause, c.spelled, how, typ)
					return
				}
			}
		}
	}
	inBody := map[int]bool{} // a loop's rule holds within one call, not between them
	for _, d := range fn.Decls {
		if fd, ok := d.(*gnolang.FuncDecl); ok {
			for l := fd.GetSpan().Pos.Line + 1; l < fd.GetSpan().End.Line; l++ {
				inBody[l] = true
			}
		}
	}
	for i, line := range t.lines {
		rest, ok := strings.CutPrefix(strings.TrimSpace(line), "// @")
		if !ok || inBody[i+1] {
			continue
		}
		trimmed := strings.TrimSpace(rest)
		if clause, ok := strings.CutPrefix(trimmed, "invariant "); ok {
			checkClause(i+1, clause)
		} else if r, ok := parseEntryRule(trimmed, 0); ok {
			checkClause(i+1, r.expr)
		}
	}
	// Also inspect all parsed invariants, type invariants, and rules so
	// `/*@ ... @*/` blocks and sidecar `-spec` files can never bypass this check.
	for _, inv := range t.invariants {
		checkClause(0, inv)
	}
	for _, rule := range t.entryRules {
		checkClause(0, rule.expr)
	}
	for _, ti := range t.tinv.invs {
		checkClause(ti.line, fmt.Sprintf("%s(%s): %s", ti.typ, ti.binder, ti.clause))
	}
}

// ewHeld are the held locations that lie in an exposed object of Ew.
func (t *translator) ewHeld(held []string) []string {
	var out []string
	if t.pt == nil {
		return nil
	}
	for _, h := range held {
		loc := accLocation(h)
		if path := t.locObject(loc); path != "" {
			for _, o := range t.pt.objectsAt(path) {
				if _, ew := t.outWrites(o); ew {
					out = append(out, loc)
					break
				}
			}
		}
	}
	return out
}
