package main

// Who else can change this package's state. The entries under proof are
// checked one by one; what is listed here runs too and is not among them.

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"maps"
	"path/filepath"
	"slices"
	"strings"
)

// outsideWriters is what code outside this run's entries writes: the
// literals its variables start with. Each map goes from what is written to who
// writes it. A file of the package not given is not read for its writes: there
// are too many ways to write what another file holds.
type outsideWriters struct {
	globals map[string]string // a package variable, or what it holds
	fields  map[string]string // "T.f", a field of the package's own type T
	calls   map[string]string // a function of this run that is no entry itself
}

// findOutsideWriters fills t.outside, and t.siblings with the files of the
// package that run beside this one and are not checked in this run.
func (t *translator) findOutsideWriters(tis []*typeIndex) {
	t.outside = outsideWriters{map[string]string{}, map[string]string{}, map[string]string{}}
	t.retyped = map[string]string{}
	here := map[string]bool{".gnobuiltins.gno": true}
	for _, ti := range tis {
		if ti != nil {
			here[ti.self] = true
		}
	}
	t.checkedHere = here
	i := slices.IndexFunc(tis, func(ti *typeIndex) bool { return ti != nil && ti.pkg != nil && ti.goInfo != nil })
	if i < 0 {
		return
	}
	saved := t.ti
	defer func() { t.ti = saved }()
	ti := tis[i]
	t.ti = ti
	base := func(f *ast.File) string { return filepath.Base(ti.goFset.Position(f.Pos()).Filename) }
	pkgName := ""
	for _, f := range ti.goFiles {
		if base(f) == ti.self {
			pkgName = f.Name.Name
		}
	}
	mine := map[string]bool{}
	for _, f := range ti.goFiles {
		if here[base(f)] {
			for _, n := range topNames(f) {
				mine[n] = true
			}
		}
	}
	al := newAliasing(ti.goFiles, ti.goInfo, ti.pkg)
	for _, f := range ti.goFiles {
		if f.Name.Name != pkgName || base(f) == ".gnobuiltins.gno" {
			continue
		}
		file := base(f)
		// A second copy of what is under proof shares the folder, not the package.
		if !here[file] && slices.ContainsFunc(topNames(f), func(n string) bool { return mine[n] }) {
			continue
		}
		if !here[file] {
			if hasCode(f) {
				t.siblings = append(t.siblings, file)
				t.noteRetyped(f, file)
			}
			continue
		}
		t.noteRetyped(f, file)
		for _, d := range f.Decls {
			if x, ok := d.(*ast.GenDecl); ok {
				t.outsideLits(x, file, al)
			}
		}
	}
}

// noteRetyped records the fields of each struct that a pointer conversion in f
// gives a second type: who writes them through it owes the first type nothing.
func (t *translator) noteRetyped(f *ast.File, file string) {
	eachRetype(f, t.ti.goInfo, func(call *ast.CallExpr, to, from types.Type) {
		who := fmt.Sprintf("the conversion to %s at %s:%d", types.ExprString(call.Fun), file, t.ti.goFset.Position(call.Pos()).Line)
		if !t.checkedHere[file] && t.siblingRetypes == "" {
			t.siblingRetypes = who
		}
		for _, typ := range []types.Type{to, from} {
			st, _ := pointee(typ).Underlying().(*types.Struct)
			for i := 0; st != nil && i < st.NumFields(); i++ {
				if t.retyped[st.Field(i).Name()] == "" {
					t.retyped[st.Field(i).Name()] = who
				}
			}
		}
	})
}

// eachRetype calls do for each pointer conversion in f that retypes.
func eachRetype(f *ast.File, info *types.Info, do func(call *ast.CallExpr, to, from types.Type)) {
	ast.Inspect(f, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok && len(call.Args) == 1 && info.Types[call.Fun].IsType() {
			if to, from := info.TypeOf(call), info.TypeOf(call.Args[0]); retypes(to, from) {
				do(call, to, from)
			}
		}
		return true
	})
}

// importedRetype is an imported name the package uses whose code may reach a
// pointer conversion to another type, and that conversion. A method called
// through an interface may be any imported method of that name.
func (t *translator) importedRetype() (name, who string) {
	ti := t.ti
	if ti == nil || ti.goInfo == nil || len(ti.retypes) == 0 {
		return "", ""
	}
	bad, badMethod := map[types.Object]string{}, map[string]string{}
	reaches := func(n ast.Node, objOf func(*ast.Ident) types.Object) (name, who string) {
		ast.Inspect(n, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.CallExpr:
				if w := ti.retypes[x]; w != "" {
					name, who = types.ExprString(x.Fun), w
				}
			case *ast.Ident:
				o := objOf(x)
				if w := bad[o]; o != nil && w != "" {
					name, who = x.Name, w
				} else if fn, ok := o.(*types.Func); ok && isInterfaceMethod(fn) && badMethod[x.Name] != "" {
					name, who = x.Name, badMethod[x.Name]
				}
			default:
				unlisted(x, kRuns) // a conversion is a call, and other code is reached by name
			}
			return who == ""
		})
		return name, who
	}
	imported := func(id *ast.Ident) types.Object { return ti.impObjects[id] }
	paths := slices.Sorted(maps.Keys(ti.impAST))
	for again := true; again; {
		again = false
		mark := func(id *ast.Ident, n ast.Node, method bool) {
			o := imported(id)
			if o == nil || bad[o] != "" {
				return
			}
			if _, w := reaches(n, imported); w != "" {
				bad[o], again = w, true
				if method {
					badMethod[id.Name] = w
				}
			}
		}
		for _, path := range paths {
			for _, f := range ti.impAST[path] {
				for _, d := range f.Decls {
					switch x := d.(type) {
					case *ast.FuncDecl:
						if x.Recv == nil && x.Name.Name == "init" {
							if _, w := reaches(x, imported); w != "" {
								return "the start of " + path, w
							}
							continue
						}
						mark(x.Name, x, x.Recv != nil)
					case *ast.GenDecl:
						for _, s := range x.Specs {
							if vs, ok := s.(*ast.ValueSpec); ok {
								for _, id := range vs.Names {
									mark(id, vs, false)
								}
							}
						}
					default:
						unlisted(x, kAny) // no other declaration there is
					}
				}
			}
		}
	}
	for _, f := range ti.goFiles {
		if name, who := reaches(f, func(id *ast.Ident) types.Object { return ti.goInfo.Uses[id] }); who != "" {
			return name, who
		}
	}
	return "", ""
}

func isInterfaceMethod(fn *types.Func) bool {
	sig, ok := fn.Type().(*types.Signature)
	return ok && sig.Recv() != nil && types.IsInterface(sig.Recv().Type())
}

// retypes: a pointer of type from becomes one to another type, though both lead
// to the same place. The VM gives that place the type of what is written there.
func retypes(to, from types.Type) bool {
	return to != nil && from != nil && isPointerType(to) && isPointerType(from) && !types.Identical(pointee(to), pointee(from))
}

// retypedField names a field a clause reads that a conversion gave a second
// type, and that conversion.
func (t *translator) retypedField(clause string) (field, who string) {
	p := t.readRule(clause)
	for _, f := range slices.Sorted(maps.Keys(t.retyped)) {
		if p.fields[f] {
			return f, t.retyped[f]
		}
	}
	return "", ""
}

// hasCode: f declares a function with a body or a variable.
func hasCode(f *ast.File) bool {
	return slices.ContainsFunc(f.Decls, func(d ast.Decl) bool {
		fd, isFunc := d.(*ast.FuncDecl)
		gd, isGen := d.(*ast.GenDecl)
		return isFunc && fd.Body != nil || isGen && gd.Tok == token.VAR
	})
}

// outsideCallWrites adds what the functions outside code calls write for it:
// a helper of this run is proved, but owes nothing an entry does.
func (t *translator) outsideCallWrites() {
	for _, c := range slices.Sorted(maps.Keys(t.outside.calls)) {
		if t.isEntry(c) {
			delete(t.outside.calls, c)
			continue
		}
		for g := range t.globalWrit[c] {
			if t.outside.globals[g] == "" {
				t.outside.globals[g] = t.outside.calls[c] + " through " + t.displayOf(c)
			}
		}
	}
}

// outsideLits notes every literal under n but one called on the spot.
func (t *translator) outsideLits(n ast.Node, file string, al *aliasing) {
	inPlace := map[ast.Expr]bool{}
	ast.Inspect(n, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.CallExpr:
			inPlace[ast.Unparen(x.Fun)] = true
		case *ast.FuncLit:
			if inPlace[x] {
				return true
			}
			t.noteOutside(x.Body, fmt.Sprintf("the function literal at %s:%d", file, t.ti.goFset.Position(x.Pos()).Line), al, &t.outside)
			return false
		default:
			unlisted(x, kRuns) // no other kind is code without a name
		}
		return true
	})
}

// noteOutside records in out what body writes and which of our functions it calls.
func (t *translator) noteOutside(body ast.Node, who string, al *aliasing, out *outsideWriters) {
	info, pkg := t.ti.goInfo, t.ti.pkg
	global := func(e ast.Expr) string {
		for {
			switch x := e.(type) {
			case *ast.ParenExpr:
				e = x.X
			case *ast.IndexExpr:
				e = x.X
			case *ast.SliceExpr:
				e = x.X
			case *ast.StarExpr:
				e = x.X
			case *ast.SelectorExpr:
				e = x.X
			case *ast.Ident:
				if v, ok := info.Uses[x].(*types.Var); ok && pkg.Scope().Lookup(v.Name()) == v {
					return v.Name()
				}
				return ""
			default:
				return ""
			}
		}
	}
	own := func(typ types.Type) (*types.Named, *types.Struct) {
		if typ == nil {
			return nil, nil
		}
		if p, ok := typ.Underlying().(*types.Pointer); ok {
			typ = p.Elem()
		}
		named, ok := types.Unalias(typ).(*types.Named)
		if !ok || named.Obj().Pkg() != pkg {
			return nil, nil
		}
		st, _ := named.Underlying().(*types.Struct)
		return named, st
	}
	note := func(m map[string]string, k string) {
		if k != "" && m[k] == "" {
			m[k] = who
		}
	}
	// Whatever else may name the object that h refers to.
	through := func(h ast.Expr) {
		if h != nil {
			al.reach(h, func(g string) { note(out.globals, g) }, func(f string) { note(out.fields, f) })
		}
	}
	// Every field of our own structs that is part of a value of typ.
	var whole func(typ types.Type)
	whole = func(typ types.Type) {
		if typ == nil {
			return
		}
		switch u := typ.Underlying().(type) {
		case *types.Array:
			whole(u.Elem())
		case *types.Struct:
			named, _ := own(typ)
			for i := 0; i < u.NumFields(); i++ {
				if named != nil {
					note(out.fields, named.Obj().Name()+"."+u.Field(i).Name())
				}
				whole(u.Field(i).Type())
			}
		}
	}
	// The fields e passes through: a write to a part writes what holds it.
	var parts func(e ast.Expr)
	parts = func(e ast.Expr) {
		switch x := ast.Unparen(e).(type) {
		case *ast.IndexExpr:
			if typ := info.TypeOf(x.X); typ != nil {
				if _, isArr := typ.Underlying().(*types.Array); isArr {
					parts(x.X)
				}
			}
		case *ast.SelectorExpr:
			s := info.Selections[x]
			if s == nil || s.Kind() != types.FieldVal {
				return
			}
			typ := s.Recv()
			for _, i := range s.Index() {
				named, _ := own(typ)
				if p, ok := typ.Underlying().(*types.Pointer); ok {
					typ = p.Elem()
				}
				st, ok := typ.Underlying().(*types.Struct)
				if !ok {
					return
				}
				if named != nil {
					note(out.fields, named.Obj().Name()+"."+st.Field(i).Name())
				}
				typ = st.Field(i).Type()
			}
			if !isPointerType(info.TypeOf(x.X)) {
				parts(x.X)
			}
		case *ast.Ident, *ast.StarExpr, *ast.SliceExpr, *ast.CallExpr, *ast.TypeAssertExpr, *ast.UnaryExpr, *ast.CompositeLit:
			// no field is on the way: al.through has what a reference leads to
		default:
			unlisted(x, kValue) // nothing else is a place with a field on the way
		}
	}
	write := func(e ast.Expr) {
		note(out.globals, global(e))
		through(al.through(e))
		parts(e)
		whole(info.TypeOf(e))
	}
	ast.Inspect(body, func(n ast.Node) bool {
		for _, w := range writeSites(n, info) {
			write(w)
		}
		if lit, ok := n.(*ast.CompositeLit); ok { // a value of its own making
			whole(info.TypeOf(lit))
			if typ := info.TypeOf(lit); typ != nil && isPointerType(typ) { // {...} for &T{...}
				whole(typ.Underlying().(*types.Pointer).Elem())
			}
		}
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		if tv := info.Types[call.Fun]; tv.IsType() && len(call.Args) == 1 { // another name for the same memory
			if from := info.TypeOf(call.Args[0]); from != nil && !types.Identical(from, tv.Type) {
				whole(pointee(from))
			}
		}
		switch al.builtin(call) {
		case "new", "make":
			whole(info.TypeOf(call.Args[0]))
			whole(pointee(info.TypeOf(call.Args[0])))
		case "delete", "copy", "append":
			through(call.Args[0])
			whole(pointee(info.TypeOf(call.Args[0])))
		}
		// What a callee not known to only read is handed, it may write.
		readOnly := false
		switch fn := ast.Unparen(call.Fun).(type) {
		case *ast.Ident:
			switch o := info.Uses[fn].(type) {
			case *types.Func:
				note(out.calls, ident(fn.Name))
			case *types.Builtin:
				readOnly = o.Name() != "delete" && o.Name() != "copy"
			case *types.TypeName:
				readOnly = true
			}
		case *ast.SelectorExpr:
			s := info.Selections[fn]
			if s == nil || s.Kind() == types.FieldVal {
				break // T.M(x) runs the method too
			}
			name := methodName(t.typeNameOf(s.Recv()), fn.Sel.Name)
			if s.Obj().Pkg() == pkg {
				note(out.calls, name)
			} else if readOnly = t.readShare[name]; !readOnly && sharesState(info.TypeOf(fn.X)) {
				note(out.globals, global(fn.X))
				through(fn.X)
			}
		default:
			unlisted(fn, 0) // no name: it may write what it is handed
		}
		if !readOnly {
			for _, a := range call.Args {
				if sharesState(info.TypeOf(a)) {
					note(out.globals, global(a))
					through(a)
				}
			}
		}
		return true
	})
}

// pointee is what a pointer points to or a slice holds, else nil.
func pointee(typ types.Type) types.Type {
	switch u := nonNil(typ).(type) {
	case *types.Pointer:
		return u.Elem()
	case *types.Slice:
		return u.Elem()
	}
	return nil
}

// sharesState: a copy of a value of typ still reaches what the original does.
func sharesState(typ types.Type) bool {
	if typ == nil {
		return false
	}
	switch typ.Underlying().(type) {
	case *types.Pointer, *types.Map, *types.Slice:
		return true
	}
	return false
}

func isPointerType(typ types.Type) bool {
	if typ == nil {
		return false
	}
	_, ok := typ.Underlying().(*types.Pointer)
	return ok
}

// takenTypes lists the types outside code hands values to the package in: what
// its functions take, and what a call returns unless the callee is its own or a
// library's, which keeps no state and so returns only what it was given.
func takenTypes(ti *typeIndex, pkgName string) []types.Type {
	seen := map[types.Type]bool{}
	fields := func(l *ast.FieldList) {
		if l != nil {
			for _, f := range l.List {
				if e, ok := f.Type.(*ast.Ellipsis); ok {
					seen[ti.goInfo.TypeOf(e.Elt)] = true
					continue
				}
				seen[ti.goInfo.TypeOf(f.Type)] = true
			}
		}
	}
	for _, f := range ti.goFiles {
		if f.Name.Name != pkgName || filepath.Base(ti.goFset.Position(f.Pos()).Filename) == ".gnobuiltins.gno" {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.FuncDecl:
				fields(x.Recv)
				fields(x.Type.Params)
			case *ast.FuncLit:
				fields(x.Type.Params)
			case *ast.CallExpr:
				if !keepsNothing(x, ti) {
					seen[ti.goInfo.TypeOf(x)] = true
				}
			default:
				unlisted(x, kRuns) // a package that can name a realm's variable is a realm, and not asked here
			}
			return true
		})
	}
	return slices.Collect(maps.Keys(seen))
}

// setOutside: code outside the package may write its exported variable v. Of a
// realm, always: anyone can take &v, and a library value that holds it writes as
// the realm that runs it, in ways too many to list. A library's are frozen. A
// file whose path is not known is read as a library; what it takes itself counts.
func (ti *typeIndex) setOutside(v *types.Var, pkgName string) bool {
	if !v.Exported() || isLibPath(ti.realm) {
		return false
	}
	if ti.realm != "" || ti.looksRealm() {
		return true
	}
	if ti.takes == nil {
		ti.takes = takenTypes(ti, pkgName)
	}
	return !isStructValue(v.Type()) && setByMethod(v.Type()) || addressTaken(v, ti.takes, ti.pointed)
}

// looksRealm: a package with no known path can only be a realm, since it lies
// in a realm's directory, imports a realm, or declares a crossing function.
func (ti *typeIndex) looksRealm() bool {
	if dir, err := filepath.Abs(ti.dir); err == nil {
		if _, under, ok := strings.Cut(filepath.ToSlash(dir)+"/", "/gno.land/"); ok && isRealmPath("gno.land/"+under) {
			return true
		}
	}
	for _, p := range ti.pkg.Imports() {
		if isRealmPath(p.Path()) {
			return true
		}
	}
	for _, f := range ti.goFiles {
		if filepath.Base(ti.goFset.Position(f.Pos()).Filename) == ".gnobuiltins.gno" {
			continue
		}
		for _, d := range f.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok {
				if fn, ok := ti.goInfo.Defs[fd.Name].(*types.Func); ok && isCrossingSig(fn.Type().(*types.Signature)) {
					return true
				}
			}
		}
	}
	return false
}

// keepsNothing: call is a conversion, a builtin, or calls a function known by
// name that is not a realm's. The package's own are read where they stand.
func keepsNothing(call *ast.CallExpr, ti *typeIndex) bool {
	fn := ast.Unparen(call.Fun)
	if tv := ti.goInfo.Types[fn]; tv.IsType() || tv.IsBuiltin() {
		return true
	}
	var o types.Object
	switch x := fn.(type) {
	case *ast.Ident:
		o = ti.goInfo.Uses[x]
	case *ast.SelectorExpr:
		if s := ti.goInfo.Selections[x]; s != nil && types.IsInterface(s.Recv()) {
			return false
		}
		o = ti.goInfo.Uses[x.Sel]
	default:
		unlisted(x, 0) // false: no name says whose it is
	}
	f, ok := o.(*types.Func)
	return ok && (f.Pkg() == nil || f.Pkg() == ti.pkg || !isRealmPath(f.Pkg().Path()))
}

// notePointed adds each pointer and slice type info has an expression of.
func notePointed(info *types.Info, into map[string]bool) {
	for _, tv := range info.Types {
		if tv.Type != nil {
			switch tv.Type.Underlying().(type) {
			case *types.Pointer, *types.Slice:
				into[typeKey(tv.Type.Underlying())] = true
			}
		}
	}
}

// addressTaken reports whether a value of one of these types can bring the
// address of the exported variable v, or of a part of it, to code that writes
// through it. Outside code cannot write through &pkg.X itself, the VM stops
// it: only a function of this package given that address can, or a library it
// passes it to. Behind an interface it must first be read back as a pointer,
// by that code or by a function handed in.
func addressTaken(v *types.Var, takes []types.Type, pointed map[string]bool) bool {
	var ptrs []types.Type
	var part func(p types.Type)
	part = func(p types.Type) {
		ptrs = append(ptrs, types.NewPointer(p))
		switch u := p.Underlying().(type) {
		case *types.Struct:
			for i := 0; i < u.NumFields(); i++ {
				part(u.Field(i).Type())
			}
		case *types.Array:
			ptrs = append(ptrs, types.NewSlice(u.Elem()))
			part(u.Elem())
		}
	}
	part(v.Type())
	readBack := slices.ContainsFunc(ptrs, func(p types.Type) bool { return pointed[typeKey(p)] })
	fitsAny := func(fits func(h, p types.Type) bool) func(types.Type) bool {
		return func(h types.Type) bool {
			return slices.ContainsFunc(ptrs, func(p types.Type) bool { return fits(h, p) })
		}
	}
	boxes := fitsAny(func(h, p types.Type) bool {
		i, ok := h.Underlying().(*types.Interface)
		return ok && types.Implements(p, i)
	})
	holds := fitsAny(func(h, p types.Type) bool { return types.Identical(h.Underlying(), p) }) // the VM refuses a converted address
	return slices.ContainsFunc(takes, func(h types.Type) bool {
		return typeReaches(h, v.Pkg(), func(h types.Type) bool {
			return holds(h) || boxes(h) && readBack || calledWith(h, func(a types.Type) bool { return typeReaches(a, v.Pkg(), boxes) })
		})
	})
}

// calledWith: h is a function or interface value from outside, and a parameter
// of it is of a type take accepts.
func calledWith(h types.Type, take func(types.Type) bool) bool {
	params := func(sig *types.Signature) bool {
		for i := 0; i < sig.Params().Len(); i++ {
			if take(sig.Params().At(i).Type()) {
				return true
			}
		}
		return false
	}
	switch u := h.Underlying().(type) {
	case *types.Signature:
		return params(u)
	case *types.Interface:
		for i := 0; i < u.NumMethods(); i++ {
			if params(u.Method(i).Type().(*types.Signature)) {
				return true
			}
		}
	}
	return false
}

// typeReaches: typ, or a type a value of typ holds, is one want accepts. Only pkg
// fills its own unexported fields, so nothing from outside is in them; an
// embedded one shows what it holds.
func typeReaches(typ types.Type, pkg *types.Package, want func(types.Type) bool) bool {
	seen := map[types.Type]bool{}
	var in func(h types.Type) bool
	in = func(h types.Type) bool {
		if h == nil || seen[h] {
			return false
		}
		seen[h] = true
		if want(h) {
			return true
		}
		switch u := h.Underlying().(type) {
		case *types.Pointer:
			return in(u.Elem())
		case *types.Slice:
			return in(u.Elem())
		case *types.Array:
			return in(u.Elem())
		case *types.Map:
			return in(u.Key()) || in(u.Elem())
		case *types.Tuple:
			for i := 0; i < u.Len(); i++ {
				if in(u.At(i).Type()) {
					return true
				}
			}
		case *types.Struct:
			for i := 0; i < u.NumFields(); i++ {
				if f := u.Field(i); (f.Exported() || f.Embedded() || f.Pkg() != pkg) && in(f.Type()) {
					return true
				}
			}
		}
		return false
	}
	return in(typ)
}

// topNames is every name f declares at the top level, init and _ aside.
func topNames(f *ast.File) []string {
	var out []string
	for _, d := range f.Decls {
		switch x := d.(type) {
		case *ast.FuncDecl:
			if n := goFuncName(x); n != "init" && n != "_" {
				out = append(out, n)
			}
		case *ast.GenDecl:
			for _, s := range x.Specs {
				switch s := s.(type) {
				case *ast.TypeSpec:
					out = append(out, s.Name.Name)
				case *ast.ValueSpec:
					for _, n := range s.Names {
						if n.Name != "_" {
							out = append(out, n.Name)
						}
					}
				default:
					unlisted(s, kAny) // an import
				}
			}
		default:
			unlisted(x, kAny) // no other declaration there is
		}
	}
	return out
}

// goFuncName is fd's name as gnoDisplayName spells it.
func goFuncName(fd *ast.FuncDecl) string {
	if fd.Recv == nil || len(fd.Recv.List) == 0 {
		return fd.Name.Name
	}
	return "(" + types.ExprString(fd.Recv.List[0].Type) + ")." + fd.Name.Name
}

// outsideWriterOf names who, outside this run, writes the location loc.
func (t *translator) outsideWriterOf(loc string) string {
	for _, g := range slices.Sorted(maps.Keys(t.outside.globals)) {
		if reWord(globalField(g)).MatchString(loc) {
			return t.outside.globals[g]
		}
	}
	for _, f := range slices.Sorted(maps.Keys(t.outside.fields)) {
		if strings.HasSuffix(loc, "."+strings.Replace(f, ".", "_", 1)) {
			return t.outside.fields[f]
		}
	}
	return ""
}

// siblingFiles names the files of the package this run does not check.
func (t *translator) siblingFiles() string {
	if len(t.siblings) > 3 {
		return fmt.Sprintf("%s and %d more files", strings.Join(t.siblings[:3], ", "), len(t.siblings)-3)
	}
	return strings.Join(t.siblings, ", ")
}

// outsideBreaker names a writer, outside this run, of what an invariant's
// clause reads: that code owes the invariant nothing here. typ and binder are
// a type invariant's, "" for the package's own.
func (t *translator) outsideBreaker(clause, typ, binder string) (read, who string) {
	p := t.readRule(clause)
	for _, n := range slices.Sorted(maps.Keys(p.names)) {
		if n != binder && t.outside.globals[n] != "" {
			return n, t.outside.globals[n]
		}
	}
	for _, f := range slices.Sorted(maps.Keys(t.outside.fields)) {
		of, field, _ := strings.Cut(f, ".")
		if (typ == "" || of == typ) && p.fields[field] {
			return f, t.outside.fields[f]
		}
	}
	return "", ""
}

// refuseOutsideInvariants refuses a package invariant over state that code
// outside this run writes: every entry would assume what nothing here checks.
func (t *translator) refuseOutsideInvariants() {
	for _, inv := range t.invariants {
		if len(t.siblings) > 0 {
			t.refuseInv(inv, fmt.Sprintf("0: unsupported: the invariant `%s`, because %s may break it and is not checked in this run: give the package's directory instead of one file", inv, t.siblingFiles()))
			continue
		}
		if f, who := t.retypedField(inv); f != "" {
			t.refuseInv(inv, fmt.Sprintf("0: unsupported: the invariant `%s`, because it reads the field %s, and %s lets it be written as another type, which owes no promise", inv, f, who))
			continue
		}
		if read, who := t.outsideBreaker(inv, "", ""); read != "" {
			t.refuseInv(inv, fmt.Sprintf("0: unsupported: the invariant `%s`, because %s writes %s and owes no promise", inv, who, read))
		}
	}
}

// refuseOutsideRules is the same for a rule and for a slot: an entry or a store
// in a file that is not in the run owes it, and nothing here checks that one.
func (t *translator) refuseOutsideRules() {
	if name, who := t.importedRetype(); who != "" {
		t.errs = append(t.errs, "0: unsupported: "+name+" may run "+who+", and a write through that changes the type of the value there, which this model keeps")
	}
	kept := t.entryRules[:0]
	for _, r := range t.entryRules {
		why := ""
		if len(t.siblings) > 0 {
			why = t.siblingFiles() + " may break it and is not checked in this run: give the package's directory instead of one file"
		} else if read, who := t.outsideBreaker(r.expr, "", ""); read != "" {
			why = who + " writes " + read + " and owes no promise"
		}
		if why == "" {
			kept = append(kept, r)
			continue
		}
		t.errs = append(t.errs, fmt.Sprintf("0: unsupported: the rule `%s: %s`, because %s", r.name, r.expr, why))
	}
	t.entryRules = kept
	if len(t.siblings) == 0 {
		return
	}
	if t.siblingRetypes != "" {
		t.errs = append(t.errs, "0: unsupported: "+t.siblingRetypes+" may change the type of a value this file reads, and is not checked in this run")
	}
	for _, slots := range []map[string]string{t.slotGlobals, t.slotFields} {
		for _, s := range slices.Sorted(maps.Keys(slots)) {
			if slots[s] == "" {
				continue
			}
			t.errs = append(t.errs, fmt.Sprintf("0: unsupported: `slot %s` on %s, because %s may store into it and is not checked in this run: give the package's directory instead of one file", slots[s], strings.Replace(s, "_", ".", 1), t.siblingFiles()))
			delete(slots, s)
		}
	}
}

// outsidersHold: code outside the package may own an object of its type name.
// The VM lets an object's owner replace it whole (`*b = *New(9)`), unexported
// fields included, so only a type no outsider can reach keeps its fields.
func (t *translator) outsidersHold(name string) bool {
	if t.ti == nil || t.ti.pkg == nil {
		return true
	}
	if t.heldOutside == nil {
		t.heldOutside = reachableTypes(t.ti.pkg)
	}
	return t.heldOutside[name]
}

// reachableTypes is every type of pkg an importer can get a value of: through
// an exported name's type, exported fields and methods, and by-value parts.
func reachableTypes(pkg *types.Package) map[string]bool {
	out := map[string]bool{}
	seen := map[types.Type]bool{}
	var walk func(types.Type)
	walk = func(typ types.Type) {
		if typ == nil || seen[typ] {
			return
		}
		seen[typ] = true
		switch x := typ.(type) {
		case *types.Alias:
			walk(types.Unalias(x))
		case *types.Named:
			if x.Obj().Pkg() != pkg {
				return
			}
			out[x.Obj().Name()] = true
			for i := 0; i < x.NumMethods(); i++ {
				if x.Method(i).Exported() {
					walk(x.Method(i).Type())
				}
			}
			walk(x.Underlying())
		case *types.Pointer:
			walk(x.Elem())
		case *types.Slice:
			walk(x.Elem())
		case *types.Array:
			walk(x.Elem())
		case *types.Map:
			walk(x.Key())
			walk(x.Elem())
		case *types.Signature:
			walk(x.Params())
			walk(x.Results())
		case *types.Tuple:
			for i := 0; i < x.Len(); i++ {
				walk(x.At(i).Type())
			}
		case *types.Interface:
			for i := 0; i < x.NumMethods(); i++ {
				walk(x.Method(i).Type())
			}
		case *types.Struct:
			for i := 0; i < x.NumFields(); i++ {
				f := x.Field(i)
				switch f.Type().Underlying().(type) {
				case *types.Struct, *types.Array:
					walk(f.Type()) // copied with the whole
				default:
					if f.Exported() || f.Embedded() {
						walk(f.Type())
					}
				}
			}
		}
	}
	for _, n := range pkg.Scope().Names() {
		if o := pkg.Scope().Lookup(n); o.Exported() {
			walk(o.Type())
		}
	}
	return out
}
