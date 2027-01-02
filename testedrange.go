package main

// The tested range: the part of Gno on which the checker as a whole is tested
// and attacked. A proof outside it is run all the same and is called
// conditional. The range is a list of what is inside, read from the source and
// not from the translator; whatever is not on the list is outside.

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// What puts a package outside, in the words that are printed.
const (
	outFuncValue = "function values"
	outIface     = "interface values"
	outRealm     = "calls to another realm"
	outObject    = "objects of another package"
	outOtherVar  = "a variable of another package"
	outOtherFunc = "a function of another package that is not on the list"
	outNested    = "a struct or array inside another value"
	outHolders   = "an object with two holders"
	outFloat     = "floats"
	outMapRange  = "range over a map"
	outJump      = "defer, goto, labels or fallthrough"
	outRealmKept = "a realm value that is kept"
	outUnknown   = "code of a form that is not tested"
	outUntyped   = "code whose types are not all known"
	outNopanic   = "nopanic"
	outRaw       = "raw text in a rule"
	outSteps     = "steps written for the prover"
	outHelper    = "helpers of the rules"
	outCallback  = "promises about callbacks"
	outModel     = "library models in a rule"
	outRuleForm  = "a rule of a form that is not tested"
	outSibling   = "a rule about package variables in a file this run does not read"
	outNotLoaded = "a package the VM does not load"
	outOtherType = "a name to which the VM gives another type"
	outNoPath    = "a package variable that changes, in a package with no realm path"
	outConvert   = "a conversion of what another realm may own"
)

// ranger collects what lies outside, each with the first place it is seen.
type ranger struct {
	c     *packageCheck
	seen  map[string]bool
	notes []string              // "what (file:line)"
	h     *holders              // of the function being read; nil outside one
	backs map[types.Object]bool // does this function of ours give back what it was given
	read  map[ast.Expr]bool     // the expressions something was asked about
}

func (r *ranger) out(what string, at token.Pos) {
	if what != "" && !r.seen[what] {
		p := r.c.gofset.Position(at)
		r.outAt(what, filepath.Base(p.Filename), p.Line)
	}
}

func (r *ranger) outAt(what, file string, line int) {
	if r.seen[what] {
		return
	}
	r.seen[what] = true
	r.notes = append(r.notes, fmt.Sprintf("%s (%s:%d)", what, file, line))
}

// outsideRange says what puts the package t translated outside the tested
// range, each with the first place it is seen: "floats (a.gno:3)".
func (t *translator) outsideRange(vpr string) []string {
	notes := t.outsideSource()
	if at := t.changesUnderNoPath(); at != "" {
		notes = append(notes, at)
	}
	if len(notes) > 0 {
		return notes
	}
	if len(t.cuts) > 0 {
		return []string{outConvert}
	}
	// What the translator met and the source did not show.
	if floats, _ := detectCoreDomains(vpr); floats || len(t.dynamicHavocs(vpr))+len(t.launderWrites)+len(t.bindings)+len(t.userRawViper) > 0 {
		return []string{outUnknown}
	}
	return []string{}
}

// rangeNames are the notes of outsideRange without their places.
func rangeNames(notes []string) []string {
	names := make([]string, len(notes))
	for i, n := range notes {
		names[i], _, _ = strings.Cut(n, " (")
	}
	return names
}

func (t *translator) outsideSource() []string {
	r := &ranger{seen: map[string]bool{}, read: map[ast.Expr]bool{}}
	var read []*packageCheck
	if len(t.written) == 0 {
		return []string{outUntyped}
	}
	for _, c := range t.written {
		loose := !c.isPackage() // a folder of programs, where a file may stand alone
		if loose {              // the VM's parser drops the first of two functions of one name unsaid
			c = withoutClashes(c)
		}
		if c.errs > c.inits && loose {
			c = checkWith(c.dir, c.given, slices.Clone(c.given), c.directive)
		}
		r.c = c
		if c.info == nil || c.errs > c.inits {
			r.outAt(outUntyped, c.path, 1)
			continue
		}
		ours := slices.DeleteFunc(slices.Clone(c.gofs), func(f *ast.File) bool {
			return filepath.Base(c.gofset.Position(f.Package).Filename) == ".gnobuiltins.gno"
		})
		for _, f := range ours {
			r.file(f)
		}
		for _, f := range ours {
			if len(r.notes) == 0 {
				r.unread(f)
			}
		}
		r.growing(c.gofs)
		read = append(read, c)
		for _, f := range c.files {
			if f.Name != ".gnobuiltins.gno" && packageName([]byte(f.Body)) == c.pkg.Name() {
				r.rules(f.Name, f.Body)
				if at := invariantLine(f.Body); at > 0 && !slices.Contains(c.given, f) {
					r.outAt(outSibling, f.Name, at)
				}
			}
		}
	}
	for _, path := range strings.Split(sidecarSpecFlag, ",") {
		if b, err := os.ReadFile(strings.TrimSpace(path)); err == nil {
			r.rules(filepath.Base(path), string(normalizeSpecCommentPrefix(b)))
		}
	}
	if len(r.notes) > 0 {
		return r.notes
	}
	for _, c := range read {
		why, typed := c.refusedByVM()
		if why != "" {
			return []string{outNotLoaded + " (" + why + ")"}
		}
		if typed != "" {
			return []string{outOtherType + " (" + typed + ")"}
		}
	}
	return nil
}

// withoutClashes is c without the sibling files of another package name or that
// declare one of its names again: those are not part of its package.
func withoutClashes(c *packageCheck) *packageCheck {
	top := func(body string) (names []string) {
		f, err := parser.ParseFile(token.NewFileSet(), "", body, parser.SkipObjectResolution)
		if err != nil {
			return nil
		}
		for _, d := range f.Decls {
			switch d := d.(type) {
			case *ast.FuncDecl:
				if d.Recv == nil && d.Name.Name != "init" {
					names = append(names, d.Name.Name)
				}
			case *ast.GenDecl:
				for _, s := range d.Specs {
					switch s := s.(type) {
					case *ast.TypeSpec:
						names = append(names, s.Name.Name)
					case *ast.ValueSpec:
						for _, n := range s.Names {
							names = append(names, n.Name)
						}
					default:
						unlisted(s, kAny) // an import
					}
				}
			default:
				unlisted(d, kAny) // no other declaration there is
			}
		}
		return slices.DeleteFunc(names, func(n string) bool { return n == "_" })
	}
	ours := []string{}
	for _, f := range c.given {
		ours = append(ours, top(f.Body)...)
	}
	files := slices.Clone(c.given)
	theirs := []string{}
	in := func(l []string) func(string) bool { return func(n string) bool { return slices.Contains(l, n) } }
	for _, f := range c.files[len(c.given):] {
		names := top(f.Body)
		if packageName([]byte(f.Body)) != packageName([]byte(c.given[0].Body)) || slices.ContainsFunc(names, in(ours)) {
			continue
		}
		if slices.ContainsFunc(names, in(theirs)) { // they are programs of their own
			files = slices.Clone(c.given)
			break
		}
		files, theirs = append(files, f), append(theirs, names...)
	}
	if len(files) == len(c.files) {
		return c
	}
	return checkWith(c.dir, c.given, files, c.directive)
}

// writtenIn is the source of the files tis index, each package once.
func writtenIn(tis []*typeIndex) (out []*packageCheck) {
	for _, ti := range tis {
		if c := ti.written; c != nil && !slices.Contains(out, c) {
			out = append(out, c)
		}
	}
	return out
}

// Types.

func plainBasic(t types.Type) bool {
	b, ok := t.Underlying().(*types.Basic)
	return ok && b.Info()&(types.IsInteger|types.IsString|types.IsBoolean) != 0 && b.Kind() != types.Uintptr
}

func ofBuiltins(o types.Object) bool {
	return o.Pkg() == nil || o.Pkg().Path() == gnoBuiltinsPkg
}

func isBuiltinType(t types.Type, name string) bool {
	n, ok := types.Unalias(t).(*types.Named)
	return ok && ofBuiltins(n.Obj()) && n.Obj().Name() == name
}

// typesInside are those of other packages a program may hold.
var typesInside = []string{"strings.Builder", "chain/runtime.Realm"}

// typ says what puts t outside, "" if nothing does.
func (r *ranger) typ(t types.Type) string { return r.typIn(t, map[types.Type]bool{}) }

func (r *ranger) typIn(t types.Type, seen map[types.Type]bool) string {
	t = types.Unalias(t)
	if seen[t] {
		return ""
	}
	seen[t] = true
	if n, ok := t.(*types.Named); ok {
		switch o := n.Obj(); {
		case ofBuiltins(o):
			if isBuiltinType(t, "error") || isBuiltinType(t, "realm") || isBuiltinType(t, "address") {
				return ""
			}
			return outIface // any, comparable
		case o.Pkg() != r.c.pkg:
			if slices.Contains(typesInside, o.Pkg().Path()+"."+o.Name()) || plainBasic(t) {
				return ""
			}
			return outObject
		}
		return r.typIn(n.Underlying(), seen)
	}
	value := func(t types.Type, no string) string { // a value kept in place
		if isRealmValue(t) {
			return outRealmKept
		}
		switch t.Underlying().(type) {
		case *types.Struct, *types.Array:
			if !isStdStruct(t) {
				return no
			}
		}
		return r.typIn(t, seen)
	}
	switch u := t.(type) {
	case *types.Basic:
		switch {
		case plainBasic(u), u.Kind() == types.UntypedNil:
			return ""
		case u.Info()&(types.IsFloat|types.IsComplex) != 0:
			return outFloat
		}
		return outUntyped
	case *types.Pointer:
		if _, two := u.Elem().Underlying().(*types.Pointer); two {
			return outUnknown
		}
		if isRealmValue(u.Elem()) {
			return outRealmKept
		}
		return r.typIn(u.Elem(), seen)
	case *types.Slice:
		if _, ok := u.Elem().Underlying().(*types.Array); ok {
			return outNested
		}
		if isRealmValue(u.Elem()) {
			return outRealmKept
		}
		return r.typIn(u.Elem(), seen)
	case *types.Array:
		if !plainBasic(u.Elem()) {
			return outNested
		}
		return ""
	case *types.Map:
		if !plainBasic(u.Key()) {
			return outUnknown
		}
		return value(u.Elem(), outNested)
	case *types.Struct:
		for i := range u.NumFields() {
			f := u.Field(i)
			if f.Embedded() {
				return outNested
			}
			if s := value(f.Type(), outNested); s != "" {
				return s
			}
		}
		return ""
	case *types.Tuple:
		for i := range u.Len() {
			if s := r.typIn(u.At(i).Type(), seen); s != "" {
				return s
			}
		}
		return ""
	case *types.Signature:
		return outFuncValue
	case *types.Interface:
		return outIface
	}
	return outUnknown
}

// isRealmValue reports cur or what stands for a realm in the library.
func isRealmValue(t types.Type) bool {
	return isBuiltinType(t, "realm") || types.TypeString(types.Unalias(t), nil) == "chain/runtime.Realm"
}

func isStdStruct(t types.Type) bool {
	n, ok := types.Unalias(t).(*types.Named)
	return ok && n.Obj().Pkg() != nil && slices.Contains(typesInside, n.Obj().Pkg().Path()+"."+n.Obj().Name())
}

// Code.

func (r *ranger) file(f *ast.File) {
	for _, d := range f.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			r.function(d)
		case *ast.GenDecl:
			r.general(d, nil)
		default:
			r.out(outUnknown, d.Pos())
		}
	}
}

func (r *ranger) function(d *ast.FuncDecl) {
	o, ok := r.c.info.Defs[d.Name].(*types.Func)
	if !ok || d.Body == nil {
		r.out(outUnknown, d.Pos())
		return
	}
	sig := o.Signature()
	if d.Recv != nil {
		r.out(r.typ(sig.Recv().Type()), d.Pos())
		if d.Name.Name == "Error" { // its type can be put in an error
			r.out(outIface, d.Pos())
		}
	}
	r.out(r.typ(sig.Params()), d.Pos())
	r.out(r.typ(sig.Results()), d.Pos())
	h := newHolders(r, sig)
	h.pointed = pointedIn(d.Body, r.c.info)
	r.h = h
	r.stmts(d.Body.List, h)
	r.h = nil
	h.finish()
}

// general reads a var, const or type declaration; h is nil outside a function.
func (r *ranger) general(d *ast.GenDecl, h *holders) {
	for _, s := range d.Specs {
		switch s := s.(type) {
		case *ast.ImportSpec:
			if s.Name != nil && s.Name.Name == "." {
				r.out(outUnknown, s.Pos())
			}
		case *ast.TypeSpec:
			if o := r.c.info.Defs[s.Name]; o == nil {
				r.out(outUntyped, s.Pos())
			} else {
				r.out(r.typ(o.Type()), s.Pos())
			}
		case *ast.ValueSpec:
			for _, n := range s.Names {
				r.variable(n, h == nil && d.Tok == token.VAR)
			}
			for _, v := range s.Values {
				if h != nil || d.Tok != token.VAR {
					r.expr(v)
					continue
				}
				r.h = newHolders(r, nil)
				r.expr(v)
				r.h.keep(v, nil)
				r.h.finish()
				r.h = nil
			}
		default:
			unlisted(s, kAny) // no other there is
		}
	}
}

// variable checks the type of a declared name; top is a package variable.
func (r *ranger) variable(n *ast.Ident, top bool) {
	r.read[n] = true
	o := r.c.info.Defs[n]
	if o == nil {
		return // `_ = ...`, or `a, b := ...` that assigns an old a
	}
	r.out(r.typ(o.Type()), n.Pos())
	if isBuiltinType(o.Type(), "realm") || top && isRealmValue(o.Type()) {
		r.out(outRealmKept, n.Pos())
	}
	if top && n.IsExported() && isShared(o.Type()) {
		r.out(outHolders, n.Pos())
	}
}

func (r *ranger) stmts(l []ast.Stmt, h *holders) {
	for _, s := range l {
		r.stmt(s, h)
	}
}

func (r *ranger) stmt(s ast.Stmt, h *holders) {
	switch s := s.(type) {
	case nil:
	case *ast.EmptyStmt:
	case *ast.BlockStmt:
		if s != nil {
			r.stmts(s.List, h)
		}
	case *ast.ExprStmt:
		r.expr(s.X)
	case *ast.IncDecStmt:
		r.expr(s.X)
	case *ast.AssignStmt:
		for _, l := range s.Lhs {
			if id, ok := l.(*ast.Ident); ok && (id.Name == "_" || s.Tok == token.DEFINE) {
				r.variable(id, false)
				continue
			}
			r.expr(l)
		}
		for _, x := range s.Rhs {
			r.expr(x)
		}
		h.assign(s)
	case *ast.DeclStmt:
		if d, ok := s.Decl.(*ast.GenDecl); ok {
			r.general(d, h)
			h.declare(d)
		}
	case *ast.ReturnStmt:
		for _, x := range s.Results {
			r.expr(x)
		}
		h.gives = append(h.gives, s.Results)
	case *ast.IfStmt:
		r.stmt(s.Init, h)
		r.expr(s.Cond)
		r.stmt(s.Body, h)
		r.stmt(s.Else, h)
	case *ast.ForStmt:
		r.stmt(s.Init, h)
		h.loop(s, s.Body, func() {
			r.expr(s.Cond)
			r.stmt(s.Post, h)
			r.stmt(s.Body, h)
		})
	case *ast.RangeStmt:
		r.expr(s.X)
		switch u := r.c.info.TypeOf(s.X).Underlying().(type) {
		case *types.Slice, *types.Array:
		case *types.Basic:
			if u.Info()&types.IsString == 0 {
				r.out(outUnknown, s.Pos())
			}
		case *types.Map:
			r.out(outMapRange, s.Pos())
		default:
			r.out(outUnknown, s.Pos())
		}
		for _, x := range []ast.Expr{s.Key, s.Value} {
			if id, ok := x.(*ast.Ident); ok && s.Tok == token.DEFINE {
				r.variable(id, false)
			} else if x != nil {
				r.expr(x)
			}
		}
		h.ranged(s)
		h.loop(s, s.Body, func() { r.stmt(s.Body, h) })
	case *ast.SwitchStmt:
		r.stmt(s.Init, h)
		r.expr(s.Tag)
		for _, c := range s.Body.List {
			c := c.(*ast.CaseClause)
			for _, x := range c.List {
				r.expr(x)
			}
			r.stmts(c.Body, h)
		}
	case *ast.BranchStmt:
		if s.Label != nil || s.Tok != token.BREAK && s.Tok != token.CONTINUE {
			r.out(outJump, s.Pos())
		}
	case *ast.DeferStmt, *ast.LabeledStmt:
		r.out(outJump, s.Pos())
	case *ast.TypeSwitchStmt:
		r.out(outIface, s.Pos())
	default:
		r.out(outUnknown, s.Pos())
	}
}

func (r *ranger) expr(e ast.Expr) {
	if e == nil {
		return
	}
	e = ast.Unparen(e)
	r.read[e] = true
	tv, known := r.c.info.Types[e]
	if id, ok := e.(*ast.Ident); ok && !known {
		if o := r.c.info.Uses[id]; o != nil && o.Type() != nil {
			tv.Type, known = o.Type(), true
		}
	}
	if !known || tv.Type == nil {
		r.out(outUntyped, e.Pos())
		return
	}
	r.out(r.typ(tv.Type), e.Pos())
	if tv.IsType() {
		return
	}
	switch x := e.(type) {
	case *ast.Ident:
		r.name(x)
	case *ast.BasicLit:
		if x.Kind == token.FLOAT || x.Kind == token.IMAG {
			r.out(outFloat, x.Pos())
		}
	case *ast.CompositeLit:
		_, fields := tv.Type.Underlying().(*types.Struct)
		if p, ok := tv.Type.Underlying().(*types.Pointer); ok {
			_, fields = p.Elem().Underlying().(*types.Struct)
		}
		for _, el := range x.Elts {
			if kv, ok := el.(*ast.KeyValueExpr); ok {
				if !fields {
					r.expr(kv.Key)
				}
				el = kv.Value
			}
			r.expr(el)
			r.h.element(el)
		}
	case *ast.SelectorExpr:
		r.selected(x)
	case *ast.IndexExpr:
		r.expr(x.X)
		r.expr(x.Index)
	case *ast.SliceExpr:
		for _, y := range []ast.Expr{x.X, x.Low, x.High, x.Max} {
			r.expr(y)
		}
	case *ast.StarExpr:
		r.expr(x.X)
	case *ast.UnaryExpr:
		if x.Op == token.ARROW {
			r.out(outUnknown, x.Pos())
		}
		r.expr(x.X)
	case *ast.BinaryExpr:
		r.expr(x.X)
		r.expr(x.Y)
	case *ast.CallExpr:
		r.call(x)
	case *ast.FuncLit:
		r.out(outFuncValue, x.Pos())
	case *ast.TypeAssertExpr:
		r.out(outIface, x.Pos())
	default:
		r.out(outUnknown, e.Pos())
	}
}

// unread puts outside what file did not ask about: an expression in a place it
// does not know. The length of an array it reads here.
func (r *ranger) unread(f *ast.File) {
	part := map[ast.Expr]bool{} // read with what it is in
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.ArrayType:
			if _, open := n.Len.(*ast.Ellipsis); n.Len != nil && !open {
				r.h = newHolders(r, nil)
				r.expr(n.Len)
				r.h = nil
			}
		case *ast.SelectorExpr:
			part[n.Sel] = true
			if r.c.info.Selections[n] == nil {
				part[n.X] = true // a package
			}
		case *ast.CallExpr:
			part[ast.Unparen(n.Fun)] = true
		case *ast.KeyValueExpr:
			part[n] = true
			if id, ok := n.Key.(*ast.Ident); ok {
				if v, ok := r.c.info.Uses[id].(*types.Var); ok && v.IsField() {
					part[id] = true
				}
			}
		case *ast.ImportSpec:
			return false
		default:
			unlisted(n, 0) // asked below
		}
		e, ok := n.(ast.Expr)
		if !ok || r.read[e] || part[e] || r.c.info.Types[e].IsType() {
			return true
		}
		switch e := e.(type) {
		case *ast.ParenExpr, *ast.Ellipsis, *ast.FuncType:
			return true
		case *ast.Ident:
			if _, defined := r.c.info.Defs[e]; defined {
				return true
			}
			if _, typ := r.c.info.Uses[e].(*types.TypeName); typ {
				return true
			}
		default:
			unlisted(e, 0) // not read and not a part: outside
		}
		r.out(outUnknown, e.Pos())
		return true
	})
}

// name checks a name that is not called.
func (r *ranger) name(x *ast.Ident) {
	o := r.c.info.Uses[x]
	if o == nil {
		o = r.c.info.Defs[x]
	}
	switch o := o.(type) {
	case *types.Var:
		if o.Pkg() != r.c.pkg {
			r.out(outOtherVar, x.Pos())
		}
	case *types.Const, *types.Nil:
	case *types.Func:
		r.out(outFuncValue, x.Pos())
	default:
		r.out(outUnknown, x.Pos())
	}
}

// selected checks x.f that is not called.
func (r *ranger) selected(x *ast.SelectorExpr) {
	s := r.c.info.Selections[x]
	if s == nil {
		switch r.c.info.Uses[x.Sel].(type) {
		case *types.Const:
		case *types.Var:
			r.out(outOtherVar, x.Pos())
		default:
			r.out(outFuncValue, x.Pos())
		}
		return
	}
	if s.Kind() != types.FieldVal {
		r.out(outFuncValue, x.Pos())
		return
	}
	if len(s.Index()) > 1 {
		r.out(outNested, x.Pos())
	}
	if f := s.Obj(); f.Pkg() != r.c.pkg {
		r.out(outObject, x.Pos())
	}
	r.expr(x.X)
}

var builtinsInside = []string{"len", "cap", "append", "copy", "make", "new", "delete", "panic", "print", "println"}

func (r *ranger) call(x *ast.CallExpr) {
	fun := ast.Unparen(x.Fun)
	tv := r.c.info.Types[fun]
	args := func() {
		for _, a := range x.Args {
			r.expr(a)
		}
	}
	if tv.IsType() {
		r.out(r.typ(tv.Type), x.Pos())
		args()
		return
	}
	if tv.IsBuiltin() {
		id, _ := fun.(*ast.Ident)
		name := builtinObject(r.c.info.Uses[id])
		if !slices.Contains(builtinsInside, name) {
			r.out(outJump, x.Pos()) // recover
			return
		}
		args()
		r.h.elements(name, x)
		if name == "panic" || name == "print" || name == "println" {
			for _, a := range x.Args {
				if t := r.c.info.TypeOf(a); t == nil || !isBuiltinType(t, "error") && !isBuiltinType(t, "address") && (!plainBasic(t) || types.NewMethodSet(t).Len() > 0) {
					r.out(outIface, a.Pos())
				}
			}
		}
		return
	}
	args()
	var fn *types.Func
	switch f := fun.(type) {
	case *ast.Ident:
		fn, _ = r.c.info.Uses[f].(*types.Func)
	case *ast.SelectorExpr:
		s := r.c.info.Selections[f]
		if s == nil {
			fn, _ = r.c.info.Uses[f.Sel].(*types.Func)
			break
		}
		if s.Kind() != types.MethodVal {
			break
		}
		fn, _ = s.Obj().(*types.Func)
		r.expr(f.X)
		if len(s.Index()) > 1 {
			r.out(outNested, x.Pos())
		}
	default:
		unlisted(f, 0) // fn is nil: reported as a function value
	}
	if fn == nil {
		r.out(outFuncValue, x.Pos())
		return
	}
	r.out(r.callee(fn), x.Pos())
	r.h.passed(x, fn.Signature())
}

// calleesInside are functions of other packages that are inside by name.
var calleesInside = []string{
	"(error).Error", "(" + gnoBuiltinsPkg + ".address).String", "(" + gnoBuiltinsPkg + ".address).IsValid",
	"(" + gnoBuiltinsPkg + ".realm).Previous", "(" + gnoBuiltinsPkg + ".realm).Address", "(" + gnoBuiltinsPkg + ".realm).PkgPath",
	"(*strings.Builder).WriteString", "(*strings.Builder).WriteByte", "(*strings.Builder).WriteRune",
	"(*strings.Builder).String", "(*strings.Builder).Len",
	"chain/runtime.ChainDomain", "chain/runtime/unsafe.CurrentRealm", "chain/runtime/unsafe.PreviousRealm",
	"(chain/runtime.Realm).Address", "(chain/runtime.Realm).PkgPath",
}

// stdInside are the packages of the standard library whose functions over
// plain values, and lists of them, are inside.
var stdInside = []string{"strings", "strconv", "html", "errors", "math", "math/bits", "unicode", "unicode/utf8", "chain/markdown"}

// libsInside are the others with such functions.
var libsInside = []string{"gno.land/p/nt/markdown/sanitize/v0"}

func (r *ranger) callee(fn *types.Func) string {
	if fn.Pkg() == r.c.pkg {
		switch builtinObject(fn) {
		case "":
			return ""
		case "cross":
			return outRealm
		}
		return outUnknown
	}
	if slices.Contains(calleesInside, fn.FullName()) {
		return ""
	}
	if ofBuiltins(fn) {
		return outOtherFunc
	}
	path := fn.Pkg().Path()
	if isRealmPath(path) {
		return outRealm
	}
	sig := fn.Signature()
	if sig.Recv() != nil {
		if types.IsInterface(sig.Recv().Type()) {
			return outIface
		}
		return outObject
	}
	std := slices.Contains(stdInside, path)
	if !std && !slices.Contains(libsInside, path) {
		return outOtherFunc
	}
	for _, l := range []*types.Tuple{sig.Params(), sig.Results()} {
		for i := range l.Len() {
			t := l.At(i).Type()
			if s, ok := t.Underlying().(*types.Slice); ok && std {
				t = s.Elem()
			}
			if plainBasic(t) || isBuiltinType(t, "error") {
				continue
			}
			if s := r.typ(t); s != "" {
				return s
			}
			return outObject
		}
	}
	return ""
}

// Holders. An object has one holder: a function may give back a new object or
// one it was lent, and may keep only a new one, once. A package variable, a
// field, an element and a result hold; the name of a local does not, but a
// second plain name for an object counts.

// isShared reports a value that can share an object with its copy.
func isShared(t types.Type) bool {
	if t == nil || isStdStruct(t) {
		return false
	}
	switch u := t.Underlying().(type) {
	case *types.Pointer, *types.Slice, *types.Map:
		return true
	case *types.Struct:
		for i := range u.NumFields() {
			if isShared(u.Field(i).Type()) {
				return true
			}
		}
	}
	return false
}

// placeAgain reports that x reads the place into: a call in it may name another
// one each time.
func placeAgain(x, into ast.Expr) bool {
	if into == nil {
		return false
	}
	same := types.ExprString(ast.Unparen(x)) == types.ExprString(ast.Unparen(into))
	ast.Inspect(x, func(n ast.Node) bool {
		if _, ok := n.(*ast.CallExpr); ok {
			same = false
		}
		return true
	})
	return same
}

// origin is where the object in an expression comes from.
type origin int

const (
	originNew  origin = iota // made here
	originLent               // a parameter's own object
	originHeld               // something holds it already
)

type holders struct {
	r       *ranger
	lent    map[types.Object]bool
	from    map[types.Object][]ast.Expr // what a local is given; nil is an unknown value
	results []types.Object
	keeps   []keeping
	gives   [][]ast.Expr          // what each return gives
	pointed map[types.Object]bool // what a call may change, though it is a local
	loops   []round
}

// round is a loop: what its head declares and its body.
type round struct {
	head token.Pos
	body *ast.BlockStmt
}

type keeping struct {
	e     ast.Expr
	into  ast.Expr // `x.f = append(x.f, ...)` keeps what x.f had
	loops []round  // around it
	name  bool     // the holder is a local, a second name
}

func newHolders(r *ranger, sig *types.Signature) *holders {
	h := &holders{r: r, lent: map[types.Object]bool{}, from: map[types.Object][]ast.Expr{}}
	if sig == nil {
		return h
	}
	if v := sig.Recv(); v != nil {
		h.lent[v] = true
	}
	for i := range sig.Params().Len() {
		h.lent[sig.Params().At(i)] = true
	}
	for i := range sig.Results().Len() {
		if v := sig.Results().At(i); v.Name() != "" && v.Name() != "_" {
			h.results = append(h.results, v)
		}
	}
	return h
}

func (h *holders) obj(id *ast.Ident) types.Object {
	if o := h.r.c.info.Uses[id]; o != nil {
		return o
	}
	return h.r.c.info.Defs[id]
}

func (h *holders) shared(e ast.Expr) bool {
	e = ast.Unparen(e)
	if id, ok := e.(*ast.Ident); ok {
		o := h.obj(id)
		return o != nil && isShared(o.Type())
	}
	t := h.r.c.info.TypeOf(e)
	if tu, ok := t.(*types.Tuple); ok {
		for i := range tu.Len() {
			if isShared(tu.At(i).Type()) {
				return true
			}
		}
		return false
	}
	return isShared(t)
}

// local is the variable of this function that e names.
func (h *holders) local(e ast.Expr) types.Object {
	id, ok := ast.Unparen(e).(*ast.Ident)
	if !ok {
		return nil
	}
	if v, ok := h.obj(id).(*types.Var); ok && v.Parent() != h.r.c.pkg.Scope() {
		return v
	}
	return nil
}

// names are the locals whose object x is, or that x points to, also
// behind a conversion, a cut or a function of ours that gives back an argument.
// What a place holds is no name, and neither is what append gives.
func (h *holders) names(x ast.Expr) []types.Object {
	for {
		switch e := ast.Unparen(x).(type) {
		case *ast.Ident:
			if o := h.local(e); o != nil {
				return []types.Object{o}
			}
			return nil
		case *ast.CallExpr:
			if len(e.Args) == 1 && h.r.c.info.Types[ast.Unparen(e.Fun)].IsType() {
				x = e.Args[0]
				continue
			}
			if h.r.givesBack(staticCallee(h.r.c.info, e)) {
				return h.roots(e)
			}
			return nil
		case *ast.SliceExpr:
			x = e.X
		case *ast.UnaryExpr: // a pointer to a part points to a place
			if o := h.local(e.X); o != nil {
				return []types.Object{o}
			}
			return nil
		case *ast.StarExpr:
			return h.pointees(e.X)
		case *ast.SelectorExpr, *ast.IndexExpr, *ast.CompositeLit, *ast.FuncLit, *ast.BasicLit, *ast.BinaryExpr:
			return nil
		default:
			h.r.out(outUnknown, x.Pos())
			return nil
		}
	}
}

// pointees are the locals that p may point to, itself and not through a field.
func (h *holders) pointees(p ast.Expr) []types.Object {
	var out []types.Object
	for _, o := range h.objects(h.roots(p)) {
		for _, x := range h.from[o] {
			if x == nil {
				continue
			}
			ast.Inspect(x, func(n ast.Node) bool {
				if a, ok := n.(*ast.UnaryExpr); ok && a.Op == token.AND {
					out = append(out, h.storage(a.X)...)
				}
				return true
			})
		}
	}
	return out
}

// givesBack: fn, a function of ours, may return what it was given. It reads
// fn's body like function does, and keeps none of its notes.
func (r *ranger) givesBack(fn *types.Func) bool {
	if fn == nil {
		return false
	}
	back, known := r.backs[fn]
	if known {
		return back
	}
	if r.backs == nil {
		r.backs = map[types.Object]bool{}
	}
	r.backs[fn] = false // while its own calls are read
	for _, f := range r.c.gofs {
		for _, d := range f.Decls {
			d, ok := d.(*ast.FuncDecl)
			if !ok || r.c.info.Defs[d.Name] != fn || d.Body == nil {
				continue
			}
			quiet := &ranger{c: r.c, seen: map[string]bool{}, backs: r.backs, read: map[ast.Expr]bool{}}
			quiet.h = newHolders(quiet, fn.Signature())
			quiet.h.pointed = pointedIn(d.Body, r.c.info)
			quiet.stmts(d.Body.List, quiet.h)
			for _, o := range quiet.h.results {
				back = back || isShared(o.Type()) && quiet.h.ofLocal(o, map[types.Object]bool{}) != originNew
			}
			for _, l := range quiet.h.gives {
				back = back || slices.ContainsFunc(l, func(x ast.Expr) bool { return quiet.h.shared(x) && quiet.h.origin(x, nil) != originNew })
			}
		}
	}
	r.backs[fn] = back
	return back
}

func (h *holders) assign(s *ast.AssignStmt) {
	calls := h.callsOwn(s)
	for i, l := range s.Lhs {
		var x ast.Expr = s.Rhs[0]
		if len(s.Rhs) == len(s.Lhs) {
			x = s.Rhs[i]
		}
		h.put(l, x, calls && !h.steady(l) || h.rewritten(l, s))
	}
}

func (h *holders) declare(d *ast.GenDecl) {
	for _, s := range d.Specs {
		if v, ok := s.(*ast.ValueSpec); ok && d.Tok == token.VAR && len(v.Values) > 0 {
			for i, n := range v.Names {
				h.put(n, v.Values[min(i, len(v.Values)-1)], false)
			}
		}
	}
}

// callsOwn: s runs code of this package, which may change what its places read.
func (h *holders) callsOwn(s ast.Stmt) (calls bool) {
	ast.Inspect(s, func(n ast.Node) bool {
		if x, ok := n.(*ast.CallExpr); ok {
			fun := ast.Unparen(x.Fun)
			tv := h.r.c.info.Types[fun]
			if sel, ok := fun.(*ast.SelectorExpr); ok {
				fun = sel.Sel
			}
			id, _ := fun.(*ast.Ident)
			fn, _ := h.r.c.info.Uses[id].(*types.Func)
			calls = calls || !tv.IsType() && !tv.IsBuiltin() && (fn == nil || fn.Pkg() == h.r.c.pkg)
		}
		return !calls
	})
	return calls
}

// rewritten: a built-in or library call in s writes values of a kind that l
// reads on its way, so l may be another place by then: gg[a[0]] and copy(a, b).
func (h *holders) rewritten(l ast.Expr, s ast.Stmt) (found bool) {
	info := h.r.c.info
	var read []types.Type
	ast.Inspect(l, func(n ast.Node) bool {
		if n == ast.Node(ast.Unparen(l)) {
			return true
		}
		switch x := n.(type) {
		case *ast.SelectorExpr: // a field changes with the whole struct, or through a pointer to it
			if f := info.Selections[x]; f != nil && f.Kind() == types.FieldVal {
				t := f.Recv()
				if p, ok := t.Underlying().(*types.Pointer); ok {
					t = p.Elem()
				}
				read = append(read, t)
			}
		case *ast.IndexExpr, *ast.StarExpr:
			switch t := info.TypeOf(x.(ast.Expr)); t.Underlying().(type) {
			case *types.Struct, *types.Array: // stands there, and is not followed
			default:
				read = append(read, t)
			}
		default:
			unlisted(x, 0) // reads no place; its parts are visited, and writes below answers for built-ins
		}
		return true
	})
	writes := func(e ast.Expr) {
		var t types.Type
		switch u := info.TypeOf(e).Underlying().(type) {
		case *types.Slice:
			t = u.Elem()
		case *types.Map:
			t = u.Elem()
		case *types.Pointer:
			t = u.Elem()
		default:
			return
		}
		found = found || slices.ContainsFunc(read, func(r types.Type) bool {
			return types.Identical(t.Underlying(), r.Underlying()) || hasPart(t, r)
		})
	}
	ast.Inspect(s, func(n ast.Node) bool {
		x, ok := n.(*ast.CallExpr)
		if !ok || info.Types[ast.Unparen(x.Fun)].IsType() {
			return true
		}
		for _, a := range x.Args {
			writes(a)
		}
		return true
	})
	return found
}

// steady: no call makes l another place: it is a variable, or one step from
// locals that nothing points to.
func (h *holders) steady(l ast.Expr) bool {
	fixed := func(e ast.Expr) bool {
		o := h.local(e)
		return o != nil && !h.pointed[o] || h.r.c.info.Types[e].Value != nil
	}
	switch x := ast.Unparen(l).(type) {
	case *ast.Ident:
		return true
	case *ast.SelectorExpr:
		return fixed(x.X)
	case *ast.StarExpr:
		return fixed(x.X)
	case *ast.IndexExpr:
		return fixed(x.X) && fixed(x.Index)
	default:
		unlisted(x, 0) // false: it may be another place the next time
	}
	return false
}

// pointedIn are the locals of body whose address is taken, as x.m() does too.
func pointedIn(body *ast.BlockStmt, info *types.Info) map[types.Object]bool {
	out := map[types.Object]bool{}
	note := func(e ast.Expr) {
		for {
			switch x := ast.Unparen(e).(type) {
			case *ast.SelectorExpr:
				e = x.X
			case *ast.IndexExpr:
				e = x.X
			case *ast.Ident:
				out[info.Uses[x]] = true
				return
			default:
				return
			}
		}
	}
	ast.Inspect(body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.UnaryExpr:
			if x.Op == token.AND {
				note(x.X)
			}
		case *ast.SelectorExpr:
			if s := info.Selections[x]; s != nil && s.Kind() != types.FieldVal && isPointer(s.Obj().(*types.Func).Signature().Recv().Type()) && !isPointer(info.TypeOf(x.X)) {
				note(x.X)
			}
		default:
			unlisted(x, 0) // only & and a method take an address
		}
		return true
	})
	return out
}

// put notes that l gets the value x; moves says l may be another place by then.
func (h *holders) put(l, x ast.Expr, moves bool) {
	if id, ok := ast.Unparen(l).(*ast.Ident); ok && id.Name == "_" || !h.shared(l) {
		return
	}
	h.copied(x)
	if o := h.local(l); o != nil {
		h.from[o] = append(h.from[o], x)
		if slices.ContainsFunc(h.names(x), func(from types.Object) bool { return from != o }) {
			h.keep(x, nil) // two names, one object
			k := &h.keeps[len(h.keeps)-1]
			k.name = true
			k.loops = slices.DeleteFunc(k.loops, func(r round) bool { return r.body.Pos() < o.Pos() && o.Pos() < r.body.End() }) // a name made in a loop ends with its round
		}
		return
	}
	if moves {
		l = nil
	}
	h.keep(x, l)
}

// copies reports a struct value that shares its objects with where x reads it.
func (h *holders) copies(x ast.Expr) bool { return isSharedStruct(h.r.c.info.TypeOf(x)) }

func isSharedStruct(t types.Type) bool {
	_, ok := t.Underlying().(*types.Struct)
	return ok && isShared(t)
}

// copied notes that a struct is copied from where x reads it, with its objects.
func (h *holders) copied(x ast.Expr) {
	switch e := ast.Unparen(x).(type) {
	case *ast.CompositeLit:
		return
	case *ast.CallExpr:
		if h.r.c.info.Types[e.Fun].IsType() {
			h.copied(e.Args[0])
		}
		return
	default:
		unlisted(e, 0) // the copy is reported below
	}
	if h.copies(x) {
		h.r.out(outHolders, x.Pos())
	}
}

// passed notes what a call of a function of this package is given.
func (h *holders) passed(x *ast.CallExpr, sig *types.Signature) {
	if h == nil {
		return
	}
	if s, ok := ast.Unparen(x.Fun).(*ast.SelectorExpr); ok && sig.Recv() != nil && !isPointer(sig.Recv().Type()) {
		if t := h.r.c.info.TypeOf(s.X); isPointer(t) && isSharedStruct(t.Underlying().(*types.Pointer).Elem()) {
			h.r.out(outHolders, s.Pos()) // p.m() copies *p
		}
		h.copied(s.X)
	}
	for i, a := range x.Args {
		if h.copied(a); sig.Variadic() && !x.Ellipsis.IsValid() && i >= sig.Params().Len()-1 {
			h.element(a) // the call makes a list of these
		}
	}
}

// ranged notes that a range's variable names what the list holds.
func (h *holders) ranged(s *ast.RangeStmt) {
	if s.Value != nil && h.shared(s.Value) {
		if o := h.local(s.Value); o != nil && !h.copies(s.Value) {
			h.from[o] = append(h.from[o], nil)
		} else {
			h.r.out(outHolders, s.Pos())
		}
	}
}

// element notes that x is put in a new struct, list or map.
func (h *holders) element(x ast.Expr) {
	if h != nil && h.shared(x) {
		h.copied(x)
		h.keep(x, nil)
	}
}

// elements notes what a call of the built-in name puts in a list.
func (h *holders) elements(name string, x *ast.CallExpr) {
	if h == nil || name != "append" && name != "copy" {
		return
	}
	if name == "append" && !x.Ellipsis.IsValid() {
		for _, a := range x.Args[1:] {
			h.element(a)
		}
	} else if s, ok := h.r.c.info.TypeOf(x.Args[1]).Underlying().(*types.Slice); ok && isShared(s.Elem()) {
		h.r.out(outHolders, x.Pos())
	}
}

func (h *holders) loop(s ast.Stmt, b *ast.BlockStmt, in func()) {
	h.loops = append(h.loops, round{s.Pos(), b})
	in()
	h.loops = h.loops[:len(h.loops)-1]
}

// keep notes that x gets a holder that outlives this statement.
func (h *holders) keep(x, into ast.Expr) {
	h.keeps = append(h.keeps, keeping{x, into, slices.Clone(h.loops), false})
}

// appends: x is a call of append, which is judged where it stands.
func (h *holders) appends(x *ast.CallExpr) bool {
	id, ok := ast.Unparen(x.Fun).(*ast.Ident)
	return ok && builtinObject(h.r.c.info.Uses[id]) == "append"
}

// finish judges what the function kept and gave, all its assignments known.
func (h *holders) finish() {
	kept, given := map[types.Object]int{}, map[types.Object]int{}
	for _, k := range h.keeps {
		if !h.shared(k.e) {
			continue
		}
		var at types.Object // the variable a second name points to
		if a, ok := ast.Unparen(k.e).(*ast.UnaryExpr); ok && k.name {
			at = h.local(a.X)
		}
		if at == nil && h.origin(k.e, k.into) != originNew {
			h.r.out(outHolders, k.e.Pos())
		}
		if h.stays(k.e, k.into) {
			continue
		}
		for _, o := range h.objects(h.roots(k.e)) {
			kept[o]++
			if slices.ContainsFunc(k.loops, func(r round) bool {
				from := r.body.Pos()
				if o == at {
					from = r.head // a loop's own variable is a new one each round
				}
				return o.Pos() < from || o.Pos() > r.body.End()
			}) {
				kept[o]++ // once a round
			}
		}
	}
	give := func(n map[types.Object]int) {
		for o := range n {
			given[o] = max(given[o], n[o])
		}
	}
	for _, l := range h.gives {
		n := map[types.Object]int{}
		for _, x := range l {
			if !h.shared(x) {
				continue
			}
			if h.origin(x, nil) == originHeld {
				h.r.out(outHolders, x.Pos())
			}
			for _, o := range h.objects(h.roots(x)) {
				n[o]++
			}
		}
		give(n)
	}
	n := map[types.Object]int{}
	for _, o := range h.results {
		if isShared(o.Type()) {
			if h.ofLocal(o, map[types.Object]bool{}) == originHeld {
				h.r.out(outHolders, o.Pos())
			}
			for _, a := range h.objects([]types.Object{o}) {
				n[a]++
			}
		}
	}
	give(n)
	first := token.NoPos
	for _, m := range []map[types.Object]int{kept, given} {
		for o := range m {
			if kept[o]+given[o] > 1 && (first == token.NoPos || o.Pos() < first) {
				first = o.Pos()
			}
		}
	}
	if first != token.NoPos {
		h.r.out(outHolders, first)
	}
}

// stays: x gives the place into what it held, cut or added to.
func (h *holders) stays(x, into ast.Expr) bool {
	switch e := ast.Unparen(x).(type) {
	case *ast.SliceExpr:
		return placeAgain(e.X, into)
	case *ast.CallExpr:
		return h.appends(e) && placeAgain(e.Args[0], into)
	default:
		unlisted(e, 0) // false: then it is counted
	}
	return false
}

// roots are the locals whose object, or a part of it, the value of x may be.
// What a literal or an append puts in is counted where it stands.
func (h *holders) roots(x ast.Expr) []types.Object {
	x = ast.Unparen(x)
	if tv := h.r.c.info.Types[x]; tv.IsType() {
		return nil
	}
	switch x := x.(type) {
	case *ast.Ident:
		if o := h.local(x); o != nil && h.shared(x) {
			return []types.Object{o}
		}
	case *ast.UnaryExpr:
		if x.Op == token.AND {
			return h.storage(x.X)
		}
	case *ast.StarExpr:
		return h.pointees(x.X)
	case *ast.SliceExpr:
		if h.shared(x.X) {
			return h.roots(x.X)
		}
		return h.storage(x.X) // an array
	case *ast.CallExpr:
		var l []types.Object
		if h.appends(x) {
			return h.roots(x.Args[0])
		}
		if s, ok := ast.Unparen(x.Fun).(*ast.SelectorExpr); ok && h.r.c.info.Selections[s] != nil {
			l = append(h.roots(s.X), h.storage(s.X)...)
		}
		for _, a := range x.Args {
			l = append(l, h.roots(a)...)
		}
		return l
	case *ast.SelectorExpr, *ast.IndexExpr, *ast.TypeAssertExpr: // what a place holds: originIn says held
	case *ast.CompositeLit, *ast.FuncLit: // counted where it stands; a function value is outside
	default:
		unlisted(x, kValue) // leads to no object
	}
	return nil
}

// storage is the local that x is, or is a part of.
func (h *holders) storage(x ast.Expr) []types.Object {
	for {
		switch e := ast.Unparen(x).(type) {
		case *ast.Ident:
			if o := h.local(e); o != nil {
				return []types.Object{o}
			}
			return nil
		case *ast.SelectorExpr:
			x = e.X
		case *ast.IndexExpr:
			x = e.X
		default:
			return nil
		}
	}
}

// objects are the locals whose object those of l may name, each once.
func (h *holders) objects(l []types.Object) []types.Object {
	var out []types.Object
	for len(l) > 0 {
		o := l[0]
		l = l[1:]
		if slices.Contains(out, o) {
			continue
		}
		out = append(out, o)
		for _, x := range h.from[o] {
			if x != nil {
				l = append(l, h.roots(x)...)
			}
		}
	}
	return out
}

func (h *holders) ofLocal(o types.Object, seen map[types.Object]bool) origin {
	if h.lent[o] {
		if len(h.from[o]) > 0 {
			return originHeld // a parameter that is given another object
		}
		return originLent
	}
	if seen[o] {
		return originNew
	}
	seen[o] = true
	worst := originNew
	for _, x := range h.from[o] {
		if x == nil {
			return originHeld
		}
		worst = max(worst, h.originIn(x, nil, seen))
	}
	return worst
}

// origin of x, which goes into the place into (nil: nowhere in particular).
func (h *holders) origin(x, into ast.Expr) origin {
	return h.originIn(x, into, map[types.Object]bool{})
}

func (h *holders) originIn(x, into ast.Expr, seen map[types.Object]bool) origin {
	x = ast.Unparen(x)
	if !h.shared(x) || h.r.c.info.Types[x].IsType() { // the type in make(T)
		return originNew
	}
	inside := func(l ...ast.Expr) origin { // put in a new object: only a new one may be
		for _, e := range l {
			if kv, ok := e.(*ast.KeyValueExpr); ok {
				e = kv.Value
			}
			if h.shared(e) && (h.originIn(e, nil, seen) != originNew || len(h.names(e)) > 0) {
				return originHeld
			}
		}
		return originNew
	}
	switch x := x.(type) {
	case *ast.Ident:
		if _, ok := h.obj(x).(*types.Nil); ok {
			return originNew
		}
		if o := h.local(x); o != nil {
			return h.ofLocal(o, seen)
		}
	case *ast.CompositeLit:
		return inside(x.Elts...)
	case *ast.UnaryExpr:
		if lit, ok := ast.Unparen(x.X).(*ast.CompositeLit); ok {
			return inside(lit.Elts...)
		}
		if o := h.local(x.X); o != nil && !h.shared(x.X) {
			return originNew
		}
	case *ast.SliceExpr:
		if placeAgain(x.X, into) {
			return originNew
		}
		if _, ok := h.r.c.info.TypeOf(x.X).Underlying().(*types.Array); ok && len(h.storage(x.X)) == 0 {
			return originHeld // the array of a variable that is not ours
		}
		return h.originIn(x.X, into, seen)
	case *ast.CallExpr:
		tv := h.r.c.info.Types[ast.Unparen(x.Fun)]
		if tv.IsType() {
			return h.originIn(x.Args[0], into, seen)
		}
		if h.appends(x) {
			base := originNew
			if !placeAgain(x.Args[0], into) {
				base = h.originIn(x.Args[0], nil, seen)
			}
			if x.Ellipsis.IsValid() {
				if s, ok := h.r.c.info.TypeOf(x.Args[1]).Underlying().(*types.Slice); ok && isShared(s.Elem()) {
					return originHeld
				}
				return base
			}
			return max(base, inside(x.Args[1:]...))
		}
		worst := originNew // an own function gives back a new object or one it was lent
		if s, ok := ast.Unparen(x.Fun).(*ast.SelectorExpr); ok && h.r.c.info.Selections[s] != nil {
			worst = max(worst, h.originIn(s.X, nil, seen))
			if f, ok := h.obj(s.Sel).(*types.Func); ok && !h.shared(s.X) && isShared(f.Type().(*types.Signature).Recv().Type()) && h.local(s.X) == nil {
				worst = originHeld // the address of a variable that is not ours
			}
		}
		for _, a := range x.Args {
			worst = max(worst, h.originIn(a, nil, seen))
		}
		return worst
	default:
		unlisted(x, 0) // held: something else may hold it too
	}
	return originHeld
}

// Rules.

// ruleWords are what a rule may call; its own conversions and type rules too.
var ruleWords = []string{
	"old", "len", "cap", "has", "ite", "view", "unchanged", "implies",
	"acc", "accAll", "owns", "owned", "reads", "ownsAll", "readsAll",
	"string", "int", "int8", "int16", "int32", "int64", "uint", "uint8", "uint16", "uint32", "uint64", "byte", "rune", "address",
}

// modelsInside say what functions over plain values do.
var modelsInside = []string{
	"std/address", "std/bits", "std/errors", "std/html", "std/markdown", "std/slicesplit", "std/strconv", "std/strings",
	"strings/scan", "sanitize/md",
}

// boundInside are the types a quantifier of a rule may run over.
var boundInside = []string{"int", "int8", "int16", "int32", "int64", "uint", "uint8", "uint16", "uint32", "uint64", "byte", "rune", "string", "bool", "address"}

// rules reads the contract lines of one source or rules file.
func (r *ranger) rules(file, text string) {
	lines := strings.Split(text, "\n")
	st := &lexState{}
	head, at := "", 0
	flush := func() {
		if head != "" {
			r.outRule(head, file, at)
		}
		head = ""
	}
	for i, l := range lines {
		quoted := st.inRaw || st.inBlock
		advanceLex(st, l, 0)
		if !quoted && strings.Contains(l, "/*") && strings.Contains(strings.ReplaceAll(l, " ", ""), "/*@") {
			r.outAt(outHelper, file, i+1)
		}
		code, c, ok := strings.Cut(l, "// @")
		if quoted || !ok {
			flush()
			continue
		}
		c = strings.TrimSpace(c)
		_, use := parseUse(c)
		switch {
		case use || opensClause(c) || fileKeyword(c) || reGhostSet.MatchString(c) || slices.Contains(firstWords, reFirstWord.FindString(c)):
			flush()
			head, at = c, i+1
		case head != "":
			head = joinClause(head, c)
		case c != "" && !strings.Contains(code, "//"): // not prose that names the mark
			r.outAt(outRuleForm, file, i+1)
		}
	}
	flush()
}

// invariantLine is the line of the first `// @ invariant` of text that is no
// loop's, or 0.
func invariantLine(text string) int {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "", text, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return 0 // its types are not known then
	}
	for _, g := range f.Comments {
		if slices.ContainsFunc(f.Decls, func(d ast.Decl) bool {
			fd, ok := d.(*ast.FuncDecl)
			return ok && fd.Body != nil && fd.Body.Pos() < g.Pos() && g.Pos() < fd.Body.End()
		}) {
			continue
		}
		for _, c := range g.List {
			l, ok := strings.CutPrefix(strings.TrimSpace(strings.TrimPrefix(c.Text, "//")), "@")
			if ok && reFirstWord.FindString(strings.TrimSpace(l)) == "invariant" {
				return fset.Position(c.Pos()).Line
			}
		}
	}
	return 0
}

// outRule notes what puts one contract line outside.
func (r *ranger) outRule(clause, file string, line int) {
	out := func(what string) { r.outAt(what, file, line) }
	clause = strings.TrimSpace(stripComments(clause))
	kw := reFirstWord.FindString(clause)
	rest := strings.TrimSpace(clause[len(kw):])
	switch kw {
	case "requires", "ensures", "preserves", "decreases", "invariant":
	case "nopanic":
		out(outNopanic)
		return
	case "raw":
		out(outRaw)
		return
	case "slot":
		out(outCallback)
		return
	case "use":
		if name := strings.Trim(rest, `"`); !slices.Contains(modelsInside, name) || !shippedModule(name) {
			out(outModel)
		}
		return
	case "fold", "unfold", "assert", "assume", "inhale", "exhale", "after", "label", "pure":
		out(outSteps)
		return
	default:
		out(outRuleForm)
		return
	}
	if strings.Contains(rest, " is ") {
		out(outCallback)
		return
	}
	if m := typeInvRe.FindStringSubmatch(rest); kw == "invariant" && m != nil {
		rest = m[3]
	}
	r.promise(strings.TrimSpace(rest), out)
}

func (r *ranger) promise(src string, out func(string)) {
	for i, text := 0, blankStrings(src); i < len(text); i++ {
		if strings.HasPrefix(text[i:], "forall ") || strings.HasPrefix(text[i:], "exists ") {
			if q, ok := splitQuantifier(text[i:]); !ok || !slices.Contains(boundInside, q.typ) {
				out(outRuleForm)
			}
		}
	}
	err := visitPromise(src, func(n ast.Node, _ map[string]bool) bool {
		switch x := n.(type) {
		case *ast.Ident, *ast.SelectorExpr, *ast.IndexExpr, *ast.SliceExpr, *ast.ParenExpr, *ast.UnaryExpr, *ast.BinaryExpr, *ast.StarExpr:
		case *ast.BasicLit:
			if x.Kind == token.FLOAT || x.Kind == token.IMAG {
				out(outFloat)
			}
		case *ast.CallExpr:
			if s, ok := x.Fun.(*ast.SelectorExpr); ok {
				if p, ok := s.X.(*ast.Ident); !ok || p.Name != "strings" && p.Name != "strconv" {
					out(outModel)
				}
				break
			}
			id, ok := x.Fun.(*ast.Ident)
			if !ok {
				out(outRuleForm)
			} else if !slices.Contains(ruleWords, id.Name) && id.Name != "__quant__" {
				out(outHelper)
			}
		default:
			out(outRuleForm)
		}
		return true
	})
	if err != nil {
		out(outRuleForm)
	}
}
