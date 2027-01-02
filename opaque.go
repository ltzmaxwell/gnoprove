package main

// Pieces of the opaque-call forget (P53 design v3.1, D14): which locals are
// private, which own functions reach an opaque call, and a reach walk that
// never answers "nothing" silently. Nothing that emits Viper calls them yet.

import (
	"fmt"
	"go/token"
	"go/types"
	"maps"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
)

// fnScope is fd's go/types function scope and the token.Pos of fd's first
// byte, so a span inside fd maps to a position; nil when it cannot be matched.
type fnScope struct {
	scope *types.Scope
	t     *translator
	line0 int // fd's first line, 1-based
	col0  int
	start []int // offset of each line from line0's start
}

// pos maps a (line, column) inside the function to its token.Pos, from the
// source lines between fd's start and it (the body is never desugared).
func (f *fnScope) pos(line, col int) (int, bool) {
	if line < f.line0 || line > len(f.t.lines) {
		return 0, false
	}
	for len(f.start) <= line-f.line0 {
		if len(f.start) == 0 {
			f.start = append(f.start, 0)
			continue
		}
		l := f.line0 + len(f.start) - 1
		f.start = append(f.start, f.start[len(f.start)-1]+len(f.t.lines[l-1])+1)
	}
	off := f.start[line-f.line0] + col - 1
	if line == f.line0 {
		off -= f.col0 - 1
	}
	return int(f.scope.Pos()) + off, off >= 0
}

// funcObject is fd's *types.Func in the checked package, or nil.
func (t *translator) funcObject(fd *gnolang.FuncDecl) *types.Func {
	if t.ti == nil || t.ti.pkg == nil {
		return nil
	}
	sc := t.ti.pkg.Scope()
	if !fd.IsMethod {
		f, _ := sc.Lookup(string(fd.Name)).(*types.Func)
		return f
	}
	rt := fd.Recv.Type
	if st, ok := rt.(*gnolang.StarExpr); ok {
		rt = st.X
	}
	nm, ok := rt.(*gnolang.NameExpr)
	if !ok {
		return nil
	}
	tn, ok := sc.Lookup(string(nm.Name)).(*types.TypeName)
	if !ok {
		return nil
	}
	named, ok := tn.Type().(*types.Named)
	if !ok {
		return nil
	}
	for i := 0; i < named.NumMethods(); i++ {
		if m := named.Method(i); m.Name() == string(fd.Name) {
			return m
		}
	}
	return nil
}

// scopeOf finds fd's function scope and checks that its extent matches fd's
// span in the source lines; any mismatch gives nil (nothing is private).
func (t *translator) scopeOf(fd *gnolang.FuncDecl) *fnScope {
	obj := t.funcObject(fd)
	if obj == nil || !obj.Pos().IsValid() {
		return nil
	}
	var found *types.Scope
	for file := range t.ti.pkg.Scope().Children() {
		for s := range file.Children() {
			if s.Pos() <= obj.Pos() && obj.Pos() < s.End() {
				found = s
			}
		}
	}
	if found == nil {
		return nil
	}
	sp := fd.GetSpan()
	f := &fnScope{scope: found, t: t, line0: sp.Pos.Line, col0: sp.Pos.Column}
	end, ok := f.pos(sp.End.Line, sp.End.Column)
	if !ok || end != int(found.End()) {
		return nil
	}
	return f
}

// occ is one identifier occurrence in a body: the node, its ancestors, the
// field it sits in, and the innermost function literal around it.
type occ struct {
	n     *gnolang.NameExpr
	ns    []gnolang.Node
	field gnolang.TransField
	lit   *gnolang.FuncLitExpr
}

// privateLocals is the set of fd's locals that are private (design A1–A3):
// allocated here, and every other occurrence a scalar field access, a nil
// compare, or (basic type) a plain read or write. Unknown shapes disqualify.
func (t *translator) privateLocals(fd *gnolang.FuncDecl) map[types.Object]bool {
	out := map[types.Object]bool{}
	if fd == nil || fd.Body == nil || t.ti == nil || !t.ti.ok {
		return out
	}
	if t.hasLineDirective() {
		return out // Gno spans follow //line comments; the scopes do not
	}
	fs := t.scopeOf(fd)
	if fs == nil {
		return out
	}
	fieldOf := map[gnolang.Node]gnolang.TransField{}
	var occs []occ
	gnolang.Transcribe(&gnolang.BlockStmt{Body: gnolang.Body(fd.Body)}, func(ns []gnolang.Node, ftype gnolang.TransField, idx int,
		n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
		if stage != gnolang.TRANS_ENTER {
			return n, gnolang.TRANS_CONTINUE
		}
		fieldOf[n] = ftype
		if nm, ok := n.(*gnolang.NameExpr); ok && nm.Name != "_" {
			o := occ{n: nm, ns: append([]gnolang.Node(nil), ns...), field: ftype}
			for i := len(ns) - 1; i >= 0; i-- {
				if l, ok := ns[i].(*gnolang.FuncLitExpr); ok {
					o.lit = l
					break
				}
			}
			occs = append(occs, o)
		}
		return n, gnolang.TRANS_CONTINUE
	})

	type cand struct {
		basic bool
		lit   *gnolang.FuncLitExpr
	}
	cands := map[types.Object]*cand{}
	bad := map[types.Object]bool{}
	unresolved := map[string]bool{}
	resolved := make([]types.Object, len(occs))
	isDef := make([]bool, len(occs))
	for i, o := range occs {
		sp := o.n.GetSpan()
		if vd, ok := o.ns[len(o.ns)-1].(*gnolang.ValueDecl); ok && o.field == gnolang.TRANS_VAR_NAME && sp.Pos.Line == 0 {
			// a var's names carry no span: the one declared inside the decl's span
			if d := fs.declIn(vd, string(o.n.Name)); d != nil {
				resolved[i], isDef[i] = d, true
			} else {
				unresolved[string(o.n.Name)] = true
			}
			continue
		}
		if !t.textAt(sp.Pos.Line, sp.Pos.Column, string(o.n.Name)) {
			return map[types.Object]bool{} // a span that is not where the name is written
		}
		p, ok := fs.pos(sp.Pos.Line, sp.Pos.Column)
		inner := fs.scope.Innermost(tokenPos(p))
		if !ok || inner == nil {
			unresolved[string(o.n.Name)] = true
			continue
		}
		for s := inner; s != nil && s != fs.scope.Parent(); s = s.Parent() {
			if d := s.Lookup(string(o.n.Name)); d != nil && int(d.Pos()) == p {
				resolved[i], isDef[i] = d, true
				break
			}
		}
		if resolved[i] == nil {
			_, resolved[i] = inner.LookupParent(string(o.n.Name), tokenPos(p))
		}
		if resolved[i] == nil && !t.structKey(o) {
			unresolved[string(o.n.Name)] = true
		}
	}
	for i, o := range occs {
		v, ok := resolved[i].(*types.Var)
		if !ok || !isDef[i] {
			continue
		}
		if basic, ok := t.candidateDef(o, v, fs); ok {
			cands[v] = &cand{basic: basic, lit: o.lit}
		}
	}
	for i, o := range occs {
		obj := resolved[i]
		c := cands[obj]
		if c == nil || isDef[i] {
			continue
		}
		if o.lit != c.lit || !t.allowedUse(o, obj, c.basic, fieldOf, fs) {
			bad[obj] = true
		}
	}
	for obj := range cands {
		if !bad[obj] && !unresolved[obj.Name()] {
			out[obj] = true
		}
	}
	return out
}

// hasLineDirective: a //line or /*line comment in any package file, which
// moves the spans Go2Gno and the type index record away from the raw offsets.
func (t *translator) hasLineDirective() bool { return t.lineDirectiveFile() != "" }

// lineDirectiveFile is the package file carrying a line directive, or "".
func (t *translator) lineDirectiveFile() string {
	if t.ti == nil {
		return ""
	}
	return t.ti.lineDirective
}

// textAt: the raw source has name at (line, col).
func (t *translator) textAt(line, col int, name string) bool {
	if line < 1 || line > len(t.lines) || col < 1 {
		return false
	}
	l := t.lines[line-1]
	return col-1+len(name) <= len(l) && l[col-1:col-1+len(name)] == name
}

// declIn is the object called name declared inside vd's span, or nil.
func (f *fnScope) declIn(vd *gnolang.ValueDecl, name string) types.Object {
	sp := vd.GetSpan()
	lo, ok1 := f.pos(sp.Pos.Line, sp.Pos.Column)
	hi, ok2 := f.pos(sp.End.Line, sp.End.Column)
	if !ok1 || !ok2 || sp.Pos.Line == 0 {
		return nil
	}
	for s := f.scope.Innermost(tokenPos(lo)); s != nil && s != f.scope.Parent(); s = s.Parent() {
		if d := s.Lookup(name); d != nil && int(d.Pos()) >= lo && int(d.Pos()) < hi {
			return d
		}
	}
	return nil
}

// structKey: o is the field name in a struct composite literal's key.
func (t *translator) structKey(o occ) bool {
	if o.field != gnolang.TRANS_COMPOSITE_KEY || len(o.ns) == 0 {
		return false
	}
	cl, ok := o.ns[len(o.ns)-1].(*gnolang.CompositeLitExpr)
	if !ok {
		return false
	}
	typ := litType(t.ti.at(cl.GetSpan()))
	if typ == nil {
		return false
	}
	_, ok = typ.Underlying().(*types.Struct)
	return ok
}

// candidateDef: the definition o of v is one of the allowed forms; basic
// reports a local of basic type (any definition form), else an allocation.
func (t *translator) candidateDef(o occ, v *types.Var, fs *fnScope) (basic, ok bool) {
	if len(o.ns) == 0 {
		return false, false
	}
	var rhs gnolang.Expr
	declOnly := false
	switch p := o.ns[len(o.ns)-1].(type) {
	case *gnolang.AssignStmt:
		if p.Op != gnolang.DEFINE || o.field != gnolang.TRANS_ASSIGN_LHS {
			return false, false
		}
		if i := exprIndex(p.Lhs, o.n); i >= 0 && len(p.Lhs) == len(p.Rhs) {
			rhs = p.Rhs[i]
		}
	case *gnolang.ValueDecl:
		if p.Const || o.field != gnolang.TRANS_VAR_NAME {
			return false, false
		}
		for i := range p.NameExprs {
			if &p.NameExprs[i] == o.n && len(p.Values) == len(p.NameExprs) {
				rhs = p.Values[i]
			}
		}
		declOnly = len(p.Values) == 0 && p.Type != nil
	case *gnolang.RangeStmt:
		if p.Op != gnolang.DEFINE {
			return false, false
		}
	default:
		return false, false
	}
	if b, isB := v.Type().Underlying().(*types.Basic); isB {
		return true, b.Kind() != types.UnsafePointer && b.Kind() != types.UntypedNil && b.Kind() != types.Invalid
	}
	if declOnly {
		return false, true
	}
	switch r := rhs.(type) {
	case *gnolang.CompositeLitExpr:
		return false, true
	case *gnolang.RefExpr:
		_, ok := r.X.(*gnolang.CompositeLitExpr)
		return false, ok
	case *gnolang.CallExpr:
		nm, ok := r.Func.(*gnolang.NameExpr)
		if !ok || nm.Name != "new" || len(r.Args) != 1 {
			return false, false
		}
		sp := nm.GetSpan()
		p, ok := fs.pos(sp.Pos.Line, sp.Pos.Column)
		if !ok {
			return false, false
		}
		_, b := fs.scope.Innermost(tokenPos(p)).LookupParent("new", tokenPos(p))
		return false, b == types.Universe.Lookup("new")
	default:
		unlisted(r, 0) // false: no candidate, so a call may change it
	}
	return false, false
}

// exprIndex is the index of n in xs, or -1.
func exprIndex(xs gnolang.Exprs, n gnolang.Expr) int {
	for i, x := range xs {
		if x == n {
			return i
		}
	}
	return -1
}

// allowedUse: occurrence o of a candidate keeps it private. A basic local
// allows any use but &x and a selector; an allocation allows only a scalar
// field's whole path p.f (read or written) and a nil compare.
func (t *translator) allowedUse(o occ, obj types.Object, basic bool, fieldOf map[gnolang.Node]gnolang.TransField, fs *fnScope) bool {
	if len(o.ns) == 0 {
		return false
	}
	parent := o.ns[len(o.ns)-1]
	if basic {
		switch parent.(type) {
		case *gnolang.RefExpr, *gnolang.SelectorExpr, *gnolang.FuncLitExpr:
			return false
		case *gnolang.CallExpr, *gnolang.IndexExpr, *gnolang.SliceExpr, *gnolang.StarExpr, *gnolang.TypeAssertExpr:
			// take a copy of the value
		default:
			unlisted(parent, kLeads) // only what keeps the variable itself
		}
		return true
	}
	switch p := parent.(type) {
	case *gnolang.BinaryExpr:
		if p.Op != gnolang.EQL && p.Op != gnolang.NEQ {
			return false
		}
		other := p.Right
		if o.field == gnolang.TRANS_BINARY_RIGHT {
			other = p.Left
		}
		return fs.isNil(other)
	case *gnolang.SelectorExpr:
		if o.field != gnolang.TRANS_SELECTOR_X || !scalarField(obj.Type(), string(p.Sel)) {
			return false
		}
		if len(o.ns) < 2 {
			return false
		}
		return wholePathUse(o.ns[len(o.ns)-2], fieldOf[p])
	default:
		unlisted(p, 0) // false: it may have a second holder, so a call may change it
	}
	return false
}

// isNil: x is the predeclared nil.
func (f *fnScope) isNil(x gnolang.Expr) bool {
	nm, ok := x.(*gnolang.NameExpr)
	if !ok || nm.Name != "nil" {
		return false
	}
	sp := nm.GetSpan()
	p, ok := f.pos(sp.Pos.Line, sp.Pos.Column)
	if !ok {
		return false
	}
	_, o := f.scope.Innermost(tokenPos(p)).LookupParent("nil", tokenPos(p))
	return o == types.Universe.Lookup("nil")
}

// scalarField: typ (or what it points to) is a struct with a direct field
// sel whose type holds no reference at any depth. Promoted fields: false.
func scalarField(typ types.Type, sel string) bool {
	if p, ok := typ.Underlying().(*types.Pointer); ok {
		typ = p.Elem()
	}
	st, ok := typ.Underlying().(*types.Struct)
	if !ok {
		return false
	}
	for i := 0; i < st.NumFields(); i++ {
		if f := st.Field(i); f.Name() == sel {
			return refFree(f.Type(), map[types.Type]bool{})
		}
	}
	return false
}

// refFree: typ contains no pointer, slice, map, interface, function or
// channel, looking into arrays and struct values.
func refFree(typ types.Type, seen map[types.Type]bool) bool {
	if seen[typ] {
		return false
	}
	seen[typ] = true
	switch u := typ.Underlying().(type) {
	case *types.Basic:
		return u.Kind() != types.UnsafePointer && u.Kind() != types.UntypedNil && u.Kind() != types.Invalid
	case *types.Array:
		return refFree(u.Elem(), seen)
	case *types.Struct:
		for i := 0; i < u.NumFields(); i++ {
			if !refFree(u.Field(i).Type(), seen) {
				return false
			}
		}
		return true
	}
	return false
}

// wholePathUse: the selector sel sits in gp (at field f) as a whole value
// read or as the target of a plain write; any deeper path is refused.
func wholePathUse(gp gnolang.Node, f gnolang.TransField) bool {
	switch g := gp.(type) {
	case *gnolang.BinaryExpr, *gnolang.UnaryExpr, *gnolang.IncDecStmt, *gnolang.ReturnStmt:
		return true
	case *gnolang.CallExpr:
		return f == gnolang.TRANS_CALL_ARG
	case *gnolang.AssignStmt:
		if f == gnolang.TRANS_ASSIGN_LHS {
			return g.Op != gnolang.DEFINE
		}
		return f == gnolang.TRANS_ASSIGN_RHS
	case *gnolang.ValueDecl:
		return f == gnolang.TRANS_VAR_VALUE
	case *gnolang.SendStmt:
		return f == gnolang.TRANS_SEND_VALUE
	case *gnolang.IfStmt:
		return f == gnolang.TRANS_IF_COND
	case *gnolang.ForStmt:
		return f == gnolang.TRANS_FOR_COND
	case *gnolang.SwitchStmt:
		return f == gnolang.TRANS_SWITCH_X
	case *gnolang.SwitchClauseStmt:
		return f == gnolang.TRANS_SWITCHCASE_CASE
	case *gnolang.CompositeLitExpr:
		return f == gnolang.TRANS_COMPOSITE_VALUE || f == gnolang.TRANS_COMPOSITE_KEY
	case *gnolang.IndexExpr:
		return f == gnolang.TRANS_INDEX_INDEX
	case *gnolang.SliceExpr:
		return f == gnolang.TRANS_SLICE_LOW || f == gnolang.TRANS_SLICE_HIGH || f == gnolang.TRANS_SLICE_MAX
	default:
		unlisted(g, 0) // false: the object is not held private
	}
	return false
}

// tokenPos converts a computed offset position.
func tokenPos(p int) token.Pos { return token.Pos(p) }

// sortedObjects lists a set of objects by position, then by text, for stable
// output: two packages may be read with file sets of their own.
func sortedObjects(m map[types.Object]bool) []types.Object {
	out := make([]types.Object, 0, len(m))
	for o := range m {
		out = append(out, o)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		return a.Pos() < b.Pos() || a.Pos() == b.Pos() && a.String() < b.String()
	})
	return out
}

// envMarker prefixes the location of a reached function value: no cell of its
// own, its closure environment is lent by the caller (C45).
const envMarker = "environment:"

// strictReach is reachOf for the opaque-call forget (A5, A6): the starting
// cell expr itself, then its reach. ok=false where reachOf would answer
// nothing silently, or would refuse; locs is then the one-line reason.
func (t *translator) strictReach(expr string, typ types.Type) (locs []string, ok bool) {
	locs, why := t.strictReachWhy(expr, typ)
	if why != "" {
		return []string{why}, false
	}
	return locs, true
}

// strictReachWhy is strictReach with the reason apart ("" when ok). reachOf
// signals its own refusals only through t.errorf: they are captured here and
// the error list restored, so the caller decides whether to refuse.
func (t *translator) strictReachWhy(expr string, typ types.Type) ([]string, string) {
	// The builtin realm (cur) is a token: frameOf and its address are functions
	// of it, not heap cells, so it reaches nothing. Foreign object models still refuse.
	if typ != nil && isRealmType(typ) {
		return []string{expr}, ""
	}
	fn := false
	if t.ti != nil {
		t.ti.ifaceSteps = 0
	}
	if why := t.strictBlocked(typ, map[types.Type]bool{}, &fn); why != "" {
		return nil, why
	}
	n := len(t.errs)
	reach := t.reachOf(nil, expr, typ, nil, nil, false)
	if len(t.errs) > n {
		why := t.errs[n]
		t.errs = t.errs[:n]
		return nil, why
	}
	out := append([]string{expr}, reach...)
	if fn {
		out = append(out, envMarker+expr)
	}
	return out, ""
}

// strictBlocked walks typ as reachOf does and names the first place reachOf
// answers nothing without an error; fn is set when a function type is reached.
func (t *translator) strictBlocked(typ types.Type, seen map[types.Type]bool, fn *bool) string {
	if typ == nil {
		return "an unresolved type"
	}
	if t.sealedType(typ) {
		return "" // sealed stops the walk, self-reference included (T235 S4)
	}
	if seen[typ] {
		return "" // a self-referring type: reachOf refuses it with an error
	}
	seen[typ] = true
	if t.reachBlocked(typ) {
		if isRealmType(deref(typ)) || isRuntimeRealmType(deref(typ)) {
			return "a realm value " + typ.String() + ": its reach is not modelled"
		}
		return "a foreign object model " + typ.String() + ": its fields belong to its package"
	}
	switch u := typ.Underlying().(type) {
	case *types.Pointer:
		if t.structKeyOf(u.Elem()) != "" {
			return t.strictStruct(u.Elem(), seen, fn)
		}
		return t.strictBlocked(u.Elem(), seen, fn)
	case *types.Slice:
		return t.strictBlocked(u.Elem(), seen, fn)
	case *types.Array:
		return t.strictBlocked(u.Elem(), seen, fn)
	case *types.Map:
		if t.mapField(typ) == "" {
			return "a map " + typ.String() + " whose element field is unknown"
		}
		if why := t.strictBlocked(u.Key(), seen, fn); why != "" {
			return why
		}
		return t.strictBlocked(u.Elem(), seen, fn)
	case *types.Struct:
		return t.strictStruct(typ, seen, fn)
	case *types.Interface:
		// reachOf's union answers for an interface (T223): it refuses exactly
		// where some candidate's reach is not bounded.
	case *types.Signature:
		*fn = true
	}
	return ""
}

// strictStruct: a struct whose fields the encoding does not model reaches
// nothing in reachOf; otherwise every field is walked.
func (t *translator) strictStruct(typ types.Type, seen map[types.Type]bool, fn *bool) string {
	if isEmptyStruct(typ) {
		return ""
	}
	key := t.structKeyOf(typ)
	if key == "" {
		return "a struct " + typ.String() + " with no encoding"
	}
	if t.fields[key] == nil {
		t.adtFor(typ)
	}
	if t.fields[key] == nil {
		return "a struct " + typ.String() + " whose fields are not modelled"
	}
	st := typ.Underlying().(*types.Struct)
	for i := 0; i < st.NumFields(); i++ {
		if why := t.strictBlocked(st.Field(i).Type(), seen, fn); why != "" {
			return why
		}
	}
	return ""
}

// wideFields is W1-W2 for an own self-referring type: every heap field the
// model uses for a type the repeated type reaches. ok=false names why the
// closure cannot be enumerated: A2 refuses, never skips (R5).
func (t *translator) wideFields(typ types.Type) (fields []string, ok bool, reason string) {
	if typ == nil {
		return nil, false, "an unresolved type"
	}
	seen := map[types.Type]bool{}
	fset := map[string]bool{}
	add := func(f string) {
		if f != "" {
			fset[f] = true
		}
	}
	var walk func(types.Type) string
	walk = func(ty types.Type) string {
		if ty == nil {
			return "an unresolved type"
		}
		ty = types.Unalias(ty)
		if seen[ty] {
			return ""
		}
		seen[ty] = true
		if t.sealedType(ty) {
			return "" // a sealed foreign object adds no field (T235 A4)
		}
		if t.invalidTypeAt(ty) {
			return "an invalid type " + ty.String()
		}
		if isRealmType(ty) {
			return "a realm value " + ty.String() + ": its reach is not modelled"
		}
		if t.reachBlocked(ty) {
			return "a foreign object model " + ty.String() + ": its fields belong to its package"
		}
		switch u := ty.Underlying().(type) {
		case *types.Basic, *types.Signature:
			return "" // a scalar reaches nothing; a function value is the escape model's
		case *types.Chan:
			return "a channel " + ty.String()
		case *types.Pointer:
			e := u.Elem()
			if isStructValue(e) {
				return walk(e) // a struct behind a pointer keeps its own fields
			}
			cell := ptrField(t.viperOf(e))
			if cell == "" {
				return "a pointer " + ty.String() + " whose cell the model cannot name"
			}
			add(cell)
			return walk(e)
		case *types.Slice:
			f := t.sliceElem(ty)
			if f == "" {
				return "a slice " + ty.String() + " whose element field is unknown"
			}
			add(f)
			add("slice_arr")
			add("slice_off")
			add("slice_len")
			add("slice_cap")
			return walk(u.Elem())
		case *types.Array:
			if f := t.sliceElem(types.NewSlice(u.Elem())); f != "" {
				add(f)
			} else if !isStructValue(u.Elem()) {
				return "an array " + ty.String() + " whose element field is unknown"
			}
			return walk(u.Elem())
		case *types.Map:
			m := t.mapField(ty)
			if m == "" {
				return "a map " + ty.String() + " whose element field is unknown"
			}
			add(m)
			if why := walk(u.Key()); why != "" {
				return why
			}
			return walk(u.Elem())
		case *types.Struct:
			if isEmptyStruct(ty) {
				return ""
			}
			key := t.structKeyOf(ty)
			if key == "" {
				return "a struct " + ty.String() + " with no encoding"
			}
			if t.fields[key] == nil {
				t.adtFor(ty)
			}
			if t.fields[key] == nil {
				return "a struct " + ty.String() + " whose fields are not modelled"
			}
			// A field the output names must be declared, as ptrReach does.
			owner := t.heapOwner(key)
			t.heapFieldsFor(owner, ty, noSpan)
			if t.refusedStructs[owner] {
				return "a struct " + ty.String() + " whose field collides with its value type"
			}
			for _, f := range t.fields[key] {
				add(owner + "_" + f.name)
				if f.cell != "" {
					add(f.cell) // a boxed field's own cell
				}
				if why := walk(f.goTyp); why != "" {
					return why
				}
			}
			return ""
		case *types.Interface:
			// No candidate implementer in this package: reachOf names no cell
			// for it either, so the closure contributes nothing (W1).
			for _, cand := range t.ifaceCandidates(u) {
				if why := walk(cand); why != "" {
					return why
				}
			}
			return ""
		default:
			return "a type " + ty.String() + " the model cannot enumerate"
		}
	}
	if why := walk(typ); why != "" {
		return nil, false, why
	}
	return slices.Sorted(maps.Keys(fset)), true, ""
}

// noteWide records a repeated own type for the current forget (W1): the next
// opaque forget takes its closure's heap fields type-wide. A closure A2 cannot
// enumerate refuses the function instead.
func (t *translator) noteWide(typ types.Type) {
	// A foreign type that is not sealed is forgotten type-wide like an own one;
	// the refusal of what cannot be enumerated names its argument.
	if t.selfRefForeign(typ) {
		t.noteNestedWide(typ)
		return
	}
	fields, ok, why := t.wideFields(typ)
	if !ok {
		t.errorf(t.reachSpan, "an opaque call may write through a self-referring type %s: %s", typ.String(), why)
		return
	}
	t.recordWide(fields)
}

// recordWide adds a closure's heap fields to the current forget's set.
func (t *translator) recordWide(fields []string) {
	if t.widePending == nil {
		t.widePending = map[string]bool{}
	}
	for _, f := range fields {
		t.widePending[f] = true
	}
}

// noteNestedWide forgets a nested reference type-wide, own or foreign (T247):
// a type wideFields cannot enumerate is refused with its reason, never framed.
func (t *translator) noteNestedWide(typ types.Type) {
	fields, ok, why := t.wideFields(typ)
	if !ok {
		name := t.typeNameOf(typ)
		if name == "" && typ != nil {
			name = typ.String()
		}
		t.errorf(t.reachSpan, "unsupported: a contract-less call may write through its %s argument, whose reach the model cannot bound: %s", name, why)
		return
	}
	t.recordWide(fields)
}

// selfRefForeign reports whether the repeated type names a foreign type.
func (t *translator) selfRefForeign(typ types.Type) bool {
	named, ok := types.Unalias(deref(typ)).(*types.Named)
	return ok && !t.isLocalPkg(named.Obj().Pkg())
}

// wideBinder is W3's quantified name. It is a havoc spelling, which ident
// mangles every Gno identifier out of, so no local can clash with it (T326).
const wideBinder = "hr0"

// emitWideForget emits W3: for each field the type closure reaches, forget it
// on every object and give back exactly the permission held at the label.
func (t *translator) emitWideForget(pre *[]string, indent, why string) {
	if len(t.widePending) == 0 {
		return
	}
	fields := slices.Sorted(maps.Keys(t.widePending))
	t.widePending = nil
	for _, f := range fields {
		label := fmt.Sprintf("opq_f%d", t.tmp)
		t.tmp++
		*pre = append(*pre,
			indent+"label "+label,
			indent+"exhale forall "+wideBinder+": Ref :: { "+wideBinder+"."+f+" } acc("+wideBinder+"."+f+", perm("+wideBinder+"."+f+")) // "+why,
			indent+"inhale forall "+wideBinder+": Ref :: { "+wideBinder+"."+f+" } acc("+wideBinder+"."+f+", old["+label+"](perm("+wideBinder+"."+f+")))")
	}
}

// opaqueReach is the set of own functions, methods and literals whose body
// makes an opaque call of kind (a)-(e), closed over the full own-call graph
// (static calls, method calls, literals created); each with one reason.
func (t *translator) opaqueReach(files []*gnolang.FileNode, tis []*typeIndex) map[string]string {
	saved := t.ti
	defer func() { t.ti = saved }()
	own := map[string]string{}
	refused := map[string]bool{}
	for _, d := range t.dropped {
		if d.fd != nil {
			refused[t.declName(d.fd)] = true
		}
	}
	for i, fn := range files {
		if i >= len(tis) || tis[i] == nil || tis[i].pkg == nil {
			continue
		}
		t.ti = tis[i]
		for _, d := range fn.Decls {
			if fd, ok := d.(*gnolang.FuncDecl); ok {
				if obj := t.funcObject(fd); obj != nil {
					own[foreignObjKey(obj)] = t.declName(fd)
				}
			}
		}
	}
	direct := map[string]string{}
	edges := map[string]map[string]bool{}
	edge := func(from, to string) {
		if edges[from] == nil {
			edges[from] = map[string]bool{}
		}
		edges[from][to] = true
	}
	for i, fn := range files {
		if i >= len(tis) || tis[i] == nil || tis[i].pkg == nil {
			continue
		}
		t.ti = tis[i]
		for _, d := range fn.Decls {
			fd, ok := d.(*gnolang.FuncDecl)
			if !ok || fd.Body == nil {
				continue
			}
			top := t.declName(fd)
			gnolang.Transcribe(&gnolang.BlockStmt{Body: gnolang.Body(fd.Body)}, func(ns []gnolang.Node, ftype gnolang.TransField, idx int,
				n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
				if stage != gnolang.TRANS_ENTER {
					return n, gnolang.TRANS_CONTINUE
				}
				owner := top
				for j := len(ns) - 1; j >= 0; j-- {
					if l, ok := ns[j].(*gnolang.FuncLitExpr); ok {
						owner = t.litKey(l)
						break
					}
				}
				switch x := n.(type) {
				case *gnolang.FuncLitExpr:
					edge(owner, t.litKey(x)) // created here: it may run while this frame does
				case *gnolang.CallExpr:
					if n, ok := x.Func.(*gnolang.NameExpr); ok && n.Name == "panic" && t.ti.isBuiltin(n.GetSpan()) && !slices.ContainsFunc(x.Args, t.callsOwn) {
						return x, gnolang.TRANS_SKIP // calls.go emits `assume false // panic` without evaluating args
					}
					callee, why := t.classifyCall(x, own, refused)
					if why != "" && direct[owner] == "" {
						direct[owner] = why
					}
					if callee != "" {
						edge(owner, callee)
					}
				default:
					unlisted(n, kRuns) // only what runs code; the parts are visited
				}
				return n, gnolang.TRANS_CONTINUE
			})
		}
	}
	out := maps.Clone(direct)
	for changed := true; changed; {
		changed = false
		for _, m := range slices.Sorted(maps.Keys(edges)) {
			if out[m] != "" {
				continue
			}
			for _, c := range slices.Sorted(maps.Keys(edges[m])) {
				if out[c] != "" {
					out[m], changed = "calls "+c+", which "+out[c], true
					break
				}
			}
		}
	}
	bodies := map[string]bool{}
	for _, n := range own {
		bodies[n] = true
	}
	t.ownBodies = bodies
	return out
}

// litKey names a function literal by its position.
func (t *translator) litKey(l *gnolang.FuncLitExpr) string {
	sp := l.GetSpan()
	return fmt.Sprintf("lit@%s:%d:%d", t.ti.self, sp.Pos.Line, sp.Pos.Column)
}

// classifyCall gives an own callee (an edge) or why the call is opaque:
// (a) contract-less foreign, (b) sibling stub, (c) function value, (d)
// interface method, (e) refused own function. Unknown shapes are (c).
func (t *translator) classifyCall(call *gnolang.CallExpr, own map[string]string, refused map[string]bool) (string, string) {
	if t.ti.denotesType(call.Func.GetSpan()) {
		return "", "" // a conversion
	}
	// Built-in frame queries lowered directly to pure frame functions by
	// calls.go (unsafe.CurrentRealm/PreviousRealm/OriginCaller and methods on
	// chain/runtime.Realm) are VM intrinsics, not opaque or re-entering calls.
	if t.frameMode() {
		if fn, ok := call.Func.(*gnolang.SelectorExpr); ok {
			if t.ti.isPackage(fn.X.GetSpan()) {
				if pkg, ok := fn.X.(*gnolang.NameExpr); ok && t.runtimeUnsafePkg(string(pkg.Name)) {
					switch string(fn.Sel) {
					case "CurrentRealm", "PreviousRealm", "OriginCaller":
						return "", ""
					}
				}
			} else if isRealmType(t.ti.at(fn.X.GetSpan())) || isRuntimeRealmType(t.ti.at(fn.X.GetSpan())) || t.unsafeRealmCall(fn.X) {
				switch string(fn.Sel) {
				case "IsCurrent", "Previous", "PkgPath", "Address", "IsUser", "IsUserCall", "IsCode", "IsUserRun", "IsEphemeral", "Subpath":
					return "", ""
				}
			}
		}
	}
	var obj *types.Func
	switch f := call.Func.(type) {
	case *gnolang.FuncLitExpr:
		return t.litKey(f), ""
	case *gnolang.NameExpr:
		if t.ti.isLocalVar(f.GetSpan()) || t.ti.isGlobal(f.GetSpan()) {
			return "", "calls " + string(f.Name) + " (a function value)"
		}
		switch o := t.ti.pkg.Scope().Lookup(string(f.Name)).(type) {
		case *types.Func:
			obj = o
		case nil:
			if _, ok := types.Universe.Lookup(string(f.Name)).(*types.Builtin); ok {
				if (f.Name == "print" || f.Name == "println") && t.printMayDispatch(call) {
					return "", "calls " + string(f.Name) + " (may invoke String()/Error())"
				}
				return "", ""
			}
			obj = t.ti.externFuncAt(f.GetSpan(), string(f.Name))
		}
	case *gnolang.SelectorExpr:
		if t.ti.isPackage(f.X.GetSpan()) {
			obj = t.ti.externFuncAt(f.GetSpan(), string(f.Sel))
		} else {
			obj = t.ti.methodOf(f.GetSpan(), string(f.Sel))
		}
	default:
		unlisted(f, 0) // no object: taken for a function value, which may do anything
	}
	text := callText(call.Func)
	if obj == nil {
		return "", "calls " + text + " (a function value)"
	}
	sig, _ := obj.Type().(*types.Signature)
	if sig != nil && sig.Recv() != nil && types.IsInterface(sig.Recv().Type()) {
		return "", "calls " + text + " (an interface method)"
	}
	// A shipped clause-less assume for exactly this Go object (or an explicitly
	// `use`d inert variadic assume from a non-realm package): the call changes
	// nothing, so it is a library call, not an opaque one (T250).
	if t.assumedNoop[foreignObjKey(obj)] || t.isInertVariadicAssume(obj, sig) || t.isInertUfmtCall(call, obj) {
		return "", ""
	}
	if obj.Pkg() == t.ti.pkg {
		name, ok := own[foreignObjKey(obj)]
		if !ok {
			key := obj.Name()
			if sig != nil && sig.Recv() != nil {
				key = methodName(t.typeNameOf(deref(sig.Recv().Type())), key)
			}
			if t.assumedLib[key] && !t.noContract[key] && !t.sibling[key] && !t.assumedSib[key] {
				return "", ""
			}
			return "", "calls " + text + " (a sibling stub)"
		}
		if refused[name] {
			return name, "calls " + text + " (refused)"
		}
		return name, ""
	}
	key := obj.Name()
	if sig != nil && sig.Recv() != nil {
		key = methodName(t.typeNameOf(deref(sig.Recv().Type())), key)
	} else if obj.Pkg() != nil {
		key = obj.Pkg().Name() + "_" + key
	}
	if _, bad := t.collide[key]; bad {
		return "", "calls " + text + " (two foreign functions share a Viper name)"
	}
	if t.declared[key] && !t.noContract[key] {
		if owners := t.assumeObj[key]; len(owners) > 0 &&
			!slices.ContainsFunc(owners, func(o *types.Func) bool { return foreignObjKey(o) == foreignObjKey(obj) }) {
			return "", "calls " + text + " (contract-less)"
		}
		// an object may keep memory it was handed before, and write there now
		if t.mutatesArgs[key] {
			return "", "calls " + text + " (it writes to memory it was handed)"
		}
		return "", "" // a library function with a contract
	}
	return "", "calls " + text + " (contract-less)"
}

// callObject is the Go object a call names, or nil when it names a value (a
// local, a field, a builtin). Foreign functions and methods only (T235r2 B).
func (t *translator) callObject(call *gnolang.CallExpr) *types.Func {
	if t.ti == nil || t.ti.pkg == nil {
		return nil
	}
	switch f := call.Func.(type) {
	case *gnolang.NameExpr:
		if t.ti.isLocalVar(f.GetSpan()) || t.ti.isGlobal(f.GetSpan()) {
			return nil
		}
		if o, ok := t.ti.pkg.Scope().Lookup(string(f.Name)).(*types.Func); ok {
			return o
		}
		if _, ok := types.Universe.Lookup(string(f.Name)).(*types.Builtin); ok {
			return nil
		}
		return t.ti.externFuncAt(f.GetSpan(), string(f.Name))
	case *gnolang.SelectorExpr:
		if t.ti.isPackage(f.X.GetSpan()) {
			return t.ti.externFuncAt(f.GetSpan(), string(f.Sel))
		}
		return t.ti.methodOf(f.GetSpan(), string(f.Sel))
	case *gnolang.FuncLitExpr, *gnolang.CallExpr, *gnolang.IndexExpr, *gnolang.StarExpr, *gnolang.TypeAssertExpr:
		// a function value, or a type: no declared name that two could share
	default:
		unlisted(f, kValue) // only what names a declared function
	}
	return nil
}

// viperForeignName is the Viper name a foreign function or method maps to.
func (t *translator) viperForeignName(obj *types.Func) string {
	if obj == nil {
		return ""
	}
	if sig, ok := obj.Type().(*types.Signature); ok && sig.Recv() != nil {
		return methodName(t.typeNameOf(deref(sig.Recv().Type())), obj.Name())
	}
	if obj.Pkg() != nil {
		return ident(obj.Pkg().Name() + "_" + obj.Name())
	}
	return ident(obj.Name())
}

// foreignDisplay spells the Go object a contract or call was written for.
func (t *translator) foreignDisplay(obj *types.Func) string {
	if sig, ok := obj.Type().(*types.Signature); ok && sig.Recv() != nil {
		return t.typeNameOf(deref(sig.Recv().Type())) + "." + obj.Name()
	}
	if obj.Pkg() != nil {
		return obj.Pkg().Name() + "." + obj.Name()
	}
	return obj.Name()
}

// foreignObjKey identifies a Go function across separately imported packages.
func foreignObjKey(obj *types.Func) string {
	recv := ""
	if sig, ok := obj.Type().(*types.Signature); ok && sig.Recv() != nil {
		recv = identityTypeString(deref(sig.Recv().Type()))
	}
	p := ""
	if obj.Pkg() != nil {
		p = obj.Pkg().Path()
	}
	return p + "|" + recv + "|" + obj.Name()
}

// detectViperCollisions refuses a Viper name two different foreign functions
// map to: a contract written for one must not constrain the other (T235r2 B).
func (t *translator) detectViperCollisions(files []*gnolang.FileNode, tis []*typeIndex) {
	saved := t.ti
	defer func() { t.ti = saved }()
	owners := map[string]map[string]string{}
	add := func(name string, obj *types.Func) {
		if name == "" || obj == nil || obj.Pkg() == nil {
			return
		}
		if t.ti != nil && obj.Pkg() == t.ti.pkg {
			return
		}
		if owners[name] == nil {
			owners[name] = map[string]string{}
		}
		owners[name][foreignObjKey(obj)] = t.foreignDisplay(obj)
	}
	for name, objs := range t.assumeObj {
		for _, o := range objs {
			add(name, o)
		}
	}
	for i, fn := range files {
		if i >= len(tis) || tis[i] == nil || tis[i].pkg == nil {
			continue
		}
		t.ti = tis[i]
		for _, d := range fn.Decls {
			fd, ok := d.(*gnolang.FuncDecl)
			if !ok || fd.Body == nil {
				continue
			}
			gnolang.Transcribe(&gnolang.BlockStmt{Body: gnolang.Body(fd.Body)}, func(ns []gnolang.Node, ftype gnolang.TransField, idx int,
				n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
				if stage != gnolang.TRANS_ENTER {
					return n, gnolang.TRANS_CONTINUE
				}
				if call, ok := n.(*gnolang.CallExpr); ok {
					if obj := t.callObject(call); obj != nil {
						add(t.viperForeignName(obj), obj)
					}
				}
				return n, gnolang.TRANS_CONTINUE
			})
		}
	}
	// A local declaration spelled like a foreign call's name owns it too:
	// Viper ignores order, so the call would read the local body.
	for _, fn := range files {
		for _, d := range fn.Decls {
			if fd, ok := d.(*gnolang.FuncDecl); ok && owners[t.declName(fd)] != nil {
				owners[t.declName(fd)]["local|"+gnoDisplayName(fd)] = gnoDisplayName(fd)
			}
		}
	}
	collide := map[string]string{}
	for name, os := range owners {
		if len(os) < 2 {
			continue
		}
		keys := slices.Sorted(maps.Keys(os))
		collide[name] = os[keys[0]] + " and " + os[keys[1]]
	}
	if len(collide) == 0 {
		return
	}
	t.collide = collide
	for name := range collide {
		if len(t.assumeObj[name]) == 0 {
			continue
		}
		t.errs = append(t.errs, fmt.Sprintf("0: the ghost contract for %s is refused: "+
			"two functions share the Viper name %s: %s", t.foreignDisplay(t.assumeObj[name][0]), name, collide[name]))
	}
}

// recordLocalTypes notes the Go type and variable of every local fd declares,
// literals included (A9): the scope tree under fd's function scope, plus the
// unnamed results. A name declared twice keeps both.
func (t *translator) recordLocalTypes(fd *gnolang.FuncDecl) {
	t.localGo, t.localObj = map[string][]types.Type{}, map[string][]types.Object{}
	t.refTemps = map[string]types.Type{}
	t.refTempAt = map[string][2]int{}
	t.refTempAlias = map[string]string{}
	t.bodyNames = t.ti.localNames(fd)
	fs := t.scopeOf(fd)
	if fs == nil && fd.Name == "init" && t.ti != nil && t.ti.pkg != nil {
		fs = t.initScope(fd) // init has no object to find its scope by
	}
	if fs == nil {
		return
	}
	// a renamed shadowing local is found by its declaration's position
	shadowAt := map[int][]string{}
	shadows, _ := fd.GetAttribute(shadowAttr).(map[string][2]int)
	for n, lc := range shadows {
		if p, ok := fs.pos(lc[0], lc[1]); ok {
			shadowAt[p] = append(shadowAt[p], n)
		}
	}
	if t.ti != nil {
		for lc, r := range t.ti.localRename {
			if p, ok := fs.pos(lc[0], lc[1]); ok {
				shadowAt[p] = append(shadowAt[p], r)
			}
		}
	}
	var walk func(s *types.Scope)
	walk = func(s *types.Scope) {
		for _, n := range s.Names() {
			if v, ok := s.Lookup(n).(*types.Var); ok && n != "_" {
				t.noteLocal(n, v.Type(), v)
				for _, r := range shadowAt[int(v.Pos())] {
					t.noteLocal(r, v.Type(), v)
				}
			}
		}
		for c := range s.Children() {
			walk(c)
		}
	}
	walk(fs.scope)
	t.noteRenamedLocals(fd)
	if fo := t.funcObject(fd); fo == nil {
		return
	} else if sig, ok := fo.Type().(*types.Signature); ok {
		for i := 0; i < sig.Results().Len(); i++ {
			if r := sig.Results().At(i); r.Name() == "" || r.Name() == "_" {
				t.noteLocal(t.resultName(fd, i), r.Type(), nil)
			}
		}
	}
}

// noteRenamedLocals records fd's locals under the names an earlier pass gave
// them (renameShadowing's box_l). Spans outlive a rename, so the type checker
// still says which variable each is; a missed one keeps its value at re-entry.
func (t *translator) noteRenamedLocals(fd *gnolang.FuncDecl) {
	note := func(name gnolang.Name, obj types.Object) {
		v, ok := obj.(*types.Var)
		if !ok || name == "" || name == "_" || v.IsField() || string(name) == v.Name() || v.Parent() == t.ti.pkg.Scope() {
			return
		}
		if !slices.Contains(t.localObj[string(name)], obj) {
			t.noteLocal(string(name), v.Type(), v)
		}
	}
	if fo := t.funcObject(fd); fo != nil {
		if sig, ok := fo.Type().(*types.Signature); ok {
			if r := sig.Recv(); r != nil && fd.IsMethod {
				note(fd.Recv.Name, r)
			}
			for i := range min(sig.Params().Len(), len(fd.Type.Params)) {
				note(fd.Type.Params[i].Name, sig.Params().At(i))
			}
			for i := range min(sig.Results().Len(), len(fd.Type.Results)) {
				note(fd.Type.Results[i].Name, sig.Results().At(i))
			}
		}
	}
	gnolang.Transcribe(&gnolang.BlockStmt{Body: gnolang.Body(fd.Body)}, func(ns []gnolang.Node, ftype gnolang.TransField, index int,
		n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
		if x, ok := n.(*gnolang.NameExpr); ok && stage == gnolang.TRANS_ENTER && !t.ti.fieldKey(x, ftype) {
			note(x.Name, t.ti.objectAt(x.GetSpan()))
		}
		return n, gnolang.TRANS_CONTINUE
	})
}

// declaredResultGo gives the declared Go type of unnamed result n, or nil.
func (t *translator) declaredResultGo(n string) types.Type {
	if t.curFD == nil {
		return nil
	}
	for i := range t.curFD.Type.Results {
		if t.resultName(t.curFD, i) != n {
			continue
		}
		if nm := t.curFD.Type.Results[i].Name; nm != "" && nm != "_" {
			return nil
		}
		return t.ti.at(t.curFD.Type.Results[i].Type.GetSpan())
	}
	return nil
}

// initScope is the function scope whose extent matches init fd's span.
func (t *translator) initScope(fd *gnolang.FuncDecl) *fnScope {
	sp := fd.GetSpan()
	for file := range t.ti.pkg.Scope().Children() {
		for s := range file.Children() {
			f := &fnScope{scope: s, t: t, line0: sp.Pos.Line, col0: sp.Pos.Column}
			if end, ok := f.pos(sp.End.Line, sp.End.Column); ok && end == int(s.End()) {
				return f
			}
		}
	}
	return nil
}

// noteLocal records a local's Go type, and its variable when it has one.
func (t *translator) noteLocal(name string, typ types.Type, obj types.Object) {
	if t.localGo == nil {
		t.localGo, t.localObj = map[string][]types.Type{}, map[string][]types.Object{}
	}
	if !slices.ContainsFunc(t.localGo[name], func(u types.Type) bool { return types.Identical(u, typ) }) {
		t.localGo[name] = append(t.localGo[name], typ)
	}
	if obj != nil {
		t.localObj[name] = append(t.localObj[name], obj)
	}
}

// recordLitTypes notes a literal's own names and Go types, so its exit
// forget can bound them without the enclosing function's types (T249).
func (t *translator) recordLitTypes(x *gnolang.FuncLitExpr, fd *gnolang.FuncDecl, reads []string, caps []envCap) {
	for i, r := range reads {
		if i < len(caps) && caps[i].goTyp != nil {
			t.noteLocal(r, caps[i].goTyp, nil)
		}
	}
	for _, p := range x.Type.Params {
		if n := string(p.Name); n != "" && n != "_" {
			if typ := t.ti.at(p.Type.GetSpan()); typ != nil {
				t.noteLocal(n, typ, nil)
			}
		}
	}
	for i := range x.Type.Results {
		if typ := t.ti.at(x.Type.Results[i].Type.GetSpan()); typ != nil {
			t.noteLocal(t.resultName(fd, i), typ, nil)
		}
	}
	for n := range declaredIn(x) {
		if typ := nameTypeIn(t, x, n); typ != nil {
			t.noteLocal(n, typ, nil)
		}
	}
}

// noteRefTemp records a temporary whose Go type carries a reference.
func (t *translator) noteRefTemp(name string, typ types.Type) {
	if t.refTemps != nil && typ != nil && isRefCarrying(typ) {
		t.refTemps[name] = typ
		id := 0
		if n := len(t.blockIDs); n > 0 {
			id = t.blockIDs[n-1]
		}
		t.refTempAt[name] = [2]int{t.stmtSeq, id}
	}
}

// noteTempCopies: a refTemp copied into a local is the same object under a
// second spelling, so the forget names the local and the R3 two-path check
// sees one path (T249 r3).
func (t *translator) noteTempCopies(body string) {
	for _, line := range strings.Split(body, "\n") {
		lhs, rhs, ok := strings.Cut(strings.TrimSpace(line), " := ")
		if !ok || !strings.HasPrefix(rhs, "tmp") || strings.ContainsAny(lhs, " .[") ||
			strings.ContainsAny(rhs, " .[(") || strings.HasSuffix(lhs, "_c") {
			continue
		}
		if _, ok := t.refTemps[rhs]; ok {
			t.refTempAlias[rhs] = lhs
		}
	}
}

// refTempLive: the temp's declaration sits in this statement's pre, or in an
// enclosing block already translated, so the forget may name it.
func (t *translator) refTempLive(n string, pre []string, indent string) bool {
	if slices.ContainsFunc(pre, func(l string) bool { return strings.HasPrefix(l, indent+"var "+n+": ") }) {
		return true
	}
	at, ok := t.refTempAt[n]
	if !ok || at[0] >= t.stmtSeq {
		return false
	}
	return at[1] == 0 || slices.Contains(t.blockIDs, at[1])
}

// opaqueCall: callee is of kind (a) contract-less foreign, (b) sibling-file
// stub, (c) a function value, (d) a method through a local interface, or
// (f) an own function reaching one (D14).
// isPrimitiveUfmtCall reports whether call is a gno.land/p/nt/ufmt formatting
// function (Sprintf, Errorf, Sprint, Sprintln) whose arguments are all basic
// primitive values (strings, ints, bools, floats, or builtin address). Such
// calls cannot invoke user String()/Error() methods, cannot mutate caller
// state, and cannot re-enter.
func (t *translator) isPrimitiveUfmtCall(callee string, call *gnolang.CallExpr) bool {
	if call == nil || t.ti == nil {
		return false
	}
	if !strings.HasPrefix(callee, "ufmt_Sprintf") &&
		!strings.HasPrefix(callee, "ufmt_Errorf") &&
		!strings.HasPrefix(callee, "ufmt_Sprint") {
		return false
	}
	sel, ok := call.Func.(*gnolang.SelectorExpr)
	if !ok {
		return false
	}
	fn := t.ti.externFuncAt(call.Func.GetSpan(), string(sel.Sel))
	if fn == nil || fn.Pkg() == nil || versionless.ReplaceAllString(fn.Pkg().Path(), "") != "gno.land/p/nt/ufmt" {
		return false
	}
	for _, a := range call.Args {
		typ := t.ti.at(a.GetSpan())
		if typ == nil {
			return false
		}
		if named, isNamed := types.Unalias(typ).(*types.Named); isNamed {
			pkgPath := ""
			if named.Obj().Pkg() != nil {
				pkgPath = named.Obj().Pkg().Path()
			}
			name := named.Obj().Name()
			if (pkgPath == "" && name == "address") ||
				(pkgPath == "time" && name == "Time") ||
				(pkgPath == "chain" && name == "Coin") {
				continue
			}
			return false
		}
		if _, isBasic := typ.Underlying().(*types.Basic); !isBasic {
			return false
		}
	}
	return true
}

func (t *translator) opaqueCall(callee string) bool {
	if t.noContract[callee] || t.sibling[callee] || t.assumedSib[callee] || strings.HasPrefix(callee, "fnvalue_") ||
		t.mutatesArgs[callee] || t.localIface[callee] || t.dynamic[callee] {
		return true
	}
	_, own := t.opaqueSet[callee]
	return own || len(t.reentrantHavoc[opaqueKey(callee)]) > 0
}

// opaqueKey keys, in reentrantHavoc, an own function in opaqueReach.
func opaqueKey(name string) string { return "\x00opaque " + name }

// dropInvCovered drops from an opaque forget the terms the re-entry havoc
// gives up and invAfter restores: forgetting them again would hold the
// invariant twice (T229).
func (t *translator) dropInvCovered(groups [][]string, callee string) {
	cov := t.invCovered(callee)
	if len(cov) == 0 {
		return
	}
	covered := func(l string) bool {
		if cov[accLocation(l)] {
			return true
		}
		// a held term guarded by its cell's non-nullness, whose unguarded
		// inner term the invariant restores
		inner, ok := strings.CutPrefix(l, quantPrefix+"(")
		if !ok {
			return false
		}
		i := strings.Index(inner, " != null ==> (")
		if i < 0 || !strings.HasSuffix(inner, "))") {
			return false
		}
		return cov[quantPrefix+"("+inner[i+len(" != null ==> ("):len(inner)-2]+")"]
	}
	for i, g := range groups {
		groups[i] = slices.DeleteFunc(g, covered)
	}
}

// opaqueForget lists what an opaque call may have changed (F1, A4, A6, A9):
// the reach of every local that is not private, each from its own cell when
// it has one, every package variable the function uses, and every term its
// contract holds. A variable whose reach cannot be bounded refuses the function.
func (t *translator) opaqueForget(span gnolang.Span, callee string, pre []string, indent string) [][]string {
	return t.opaqueForgetExtra(span, callee, pre, indent, nil)
}

// opaqueForgetExtra also forgets extra, each named with its Go type: the
// deferred forget at an exit must cover the results and their temporaries (T249).
func (t *translator) opaqueForgetExtra(span gnolang.Span, callee string, pre []string, indent string, extra map[string]types.Type) [][]string {
	var groups [][]string
	var out []string
	seen := map[string]bool{}
	add := func(ls ...string) {
		for _, l := range ls {
			if l == "" || t.globalCellRef(l) {
				continue
			}
			// A reach built twice carries different bound-variable names; it is
			// still one path if nothing but those names differs. Two spellings
			// of a different object must both stay, so the base is not erased.
			key := l
			if strings.HasPrefix(l, quantPrefix) || strings.HasPrefix(l, keepPrefix) {
				key = eraseHavocBinders(l)
			}
			if !seen[key] {
				seen[key] = true
				out = append(out, l)
			}
		}
	}
	// one group per variable: each forget reads its shares when it runs, so
	// two variables reaching one object do not take the same share twice
	flush := func() {
		if len(out) > 0 {
			groups = append(groups, out)
		}
		out = nil
	}
	refuse := func(v, why string) {
		t.errorf(span, "an opaque call may write through %s: %s", v, why)
	}
	reach := func(v, expr string, typ types.Type, own bool) {
		// The reach names heap fields, which a colliding sibling struct
		// does not declare: refuse at the call rather than lose the file.
		if t.refuseSiblingUse(typ, span, isPointer(typ)) {
			return
		}
		t.reachPkgVar = strings.HasPrefix(expr, "globals().")
		locs, ok := t.strictReach(expr, typ)
		t.reachPkgVar = false
		if !ok {
			refuse(v, locs[0])
			return
		}
		if !own && (len(locs) == 1 || !strings.HasPrefix(expr, "globals().")) {
			// expr is a Viper variable, or a cell nothing writes. A cell with a
			// path through it goes too: only then is the path read under a check.
			locs = locs[1:]
		}
		for _, l := range locs {
			if !strings.HasPrefix(l, envMarker) { // the environment is lent (C45)
				add(l)
			}
		}
	}
	for _, n := range t.opaqueNames() {
		objs := t.localObj[n]
		if len(objs) > 0 && !slices.ContainsFunc(objs, func(o types.Object) bool { return !t.private[o] }) {
			continue
		}
		typs := t.localGo[n]
		if n == "_" {
			continue // a blank is never read again
		}
		if len(typs) == 0 {
			if _, ok := t.refTemps[n]; ok && t.refTempLive(n, pre, indent) {
				continue // the refTemps loop walks it with its recorded Go type
			}
			if vt := t.types[ident(n)]; vt == "Int" || vt == "Bool" || vt == "Perm" || vt == "Seq[Int]" || vt == "Flt" {
				continue // a Viper value with no reference in it
			}
			if rt := t.declaredResultGo(n); rt != nil {
				typs = []types.Type{rt}
			} else {
				refuse(n, "its Go type is unknown")
				continue
			}
		}
		if loc, ok := t.refAlias[n]; ok {
			// p := &s of a struct global: p's value is s's location
			flush()
			for _, typ := range typs {
				reach(n, loc, typ, false)
			}
			continue
		}
		if _, ok := t.boxedArr[n]; ok {
			refuse(n, "an array held in a cell is not modelled by the forget")
			continue
		}
		flush()
		cells := t.cellLocs(n)
		add(cells...)
		for _, typ := range t.typesThatFit(typs, t.heldType(n, cells)) {
			switch {
			case len(cells) == 0:
				v := ident(n)
				if r, ok := t.rename[n]; ok {
					v = r
				}
				if !isRefCarrying(typ) {
					continue
				}
				reach(n, v, typ, false)
			case t.boxedStruct[n] != "":
				base := t.cellName(n)
				if loc, ok := t.boxCell[n]; ok {
					base = loc
				}
				reach(n, base, types.NewPointer(typ), false)
			case len(cells) == 1:
				reach(n, cells[0], typ, true)
			default:
				refuse(n, "its cell form is not modelled by the forget")
			}
		}
	}
	// a reference temporary declared earlier in this block is read after the call
	for _, n := range slices.Sorted(maps.Keys(t.refTemps)) {
		if t.refTempLive(n, pre, indent) {
			flush()
			v := n
			if a := t.refTempAlias[n]; a != "" {
				v = a // the local the temp was copied into: same object, one spelling
			}
			reach(n, v, t.refTemps[n], false)
		}
	}
	// The values a return assigned to the results, plus the temporaries their
	// expressions were hoisted into: at the exit they are what the function
	// hands back, so a deferred opaque call must forget them too (T249).
	for _, n := range slices.Sorted(maps.Keys(extra)) {
		typ := extra[n]
		if typ == nil {
			refuse(n, "its Go type is unknown")
			continue
		}
		if loc, ok := t.refAlias[n]; ok {
			flush()
			reach(n, loc, typ, false)
			continue
		}
		if _, ok := t.boxedArr[n]; ok {
			refuse(n, "an array held in a cell is not modelled by the forget")
			continue
		}
		flush()
		cells := t.cellLocs(n)
		add(cells...)
		switch {
		case len(cells) == 0:
			v := ident(n)
			if r, ok := t.rename[n]; ok {
				v = r
			}
			if isRefCarrying(typ) {
				reach(n, v, typ, false)
			}
		case t.boxedStruct[n] != "":
			base := t.cellName(n)
			if loc, ok := t.boxCell[n]; ok {
				base = loc
			}
			reach(n, base, types.NewPointer(typ), false)
		case len(cells) == 1:
			reach(n, cells[0], typ, true)
		default:
			refuse(n, "its cell form is not modelled by the forget")
		}
	}
	forgetGlobal := func(g string, obj types.Object) {
		flush()
		if obj == nil {
			refuse(g, "the package variable's type is unknown")
			return
		}
		typ, loc := obj.Type(), globalLoc(g)
		_, written := t.globals[g]
		if !written {
			if !isRefCarrying(typ) {
				return
			}
			loc = t.constGlobal(g, typ)
		}
		if t.globals[g] == "Ref" && isStructValue(typ) {
			typ = types.NewPointer(typ) // stored behind a reference, like a boxed local
		}
		reach(g, loc, typ, written)
	}
	for _, g := range t.globalNeed[t.inMethod] {
		forgetGlobal(g, t.ti.pkg.Scope().Lookup(g))
	}
	if t.pkgRefused {
		// (F4) a refused body may write any package variable through an
		// alias, a field or a pointer it kept: forget every one of them,
		// not only the ones this body names directly.
		for _, g := range t.ti.pkg.Scope().Names() {
			if v, ok := t.ti.pkg.Scope().Lookup(g).(*types.Var); ok && g != "_" {
				forgetGlobal(g, v)
			}
		}
	}
	flush()
	if t.noContract[callee] || t.sibling[callee] || t.assumedSib[callee] {
		// An indexed read after its array cell was forgotten would need that
		// cell's static length, which the exhale drops: refuse (R2, R3).
		for _, g := range groups {
			set := map[string]bool{}
			for _, l := range g {
				set[l] = true
			}
			for _, l := range g {
				i := strings.IndexByte(l, '[')
				if i <= 0 || !strings.Contains(l[i:], ".") || !set[l[:i]] {
					continue
				}
				base := l[:i]
				if strings.HasPrefix(base, "globals()") {
					continue // the global's length is a frame fact, not dropped here
				}
				t.errorf(span, "an opaque call may write through its array elements: "+
					"an index is read after its cell, whose reach the model cannot bound")
				break
			}
		}
	}
	held := t.reentrantHavoc[heldAllKey(t.inMethod)]
	if t.litDepth > 0 {
		// the enclosing function's parameters are not names in a literal's
		// body; its captures are forgotten through the environment above
		held = slices.DeleteFunc(slices.Clone(held), func(l string) bool {
			return !strings.Contains(l, "globals()") && !strings.Contains(l, "glob_") && !strings.Contains(l, "fval")
		})
	}
	add(held...)
	flush()
	// a flat group first: a nested one re-aims a cell, and Silicon cannot
	// split a share it then holds over two possibly-equal objects
	slices.SortStableFunc(groups, func(a, b []string) int {
		return boolInt(nestedLocs(a)) - boolInt(nestedLocs(b))
	})
	return groups
}

// heldType is the Viper type of the place local n lives in: its variable, or
// its one cell. "" when that is not a single place, or is not known.
func (t *translator) heldType(n string, cells []string) string {
	if t.boxedStruct[n] != "" || len(cells) > 1 {
		return ""
	}
	if len(cells) == 1 {
		return t.captureType(cells[0])
	}
	if r, ok := t.rename[n]; ok {
		return t.types[r]
	}
	return t.types[ident(n)]
}

// typesThatFit drops the Go types a place of Viper type held cannot have: they
// belong to another local of the same Go name, which lives under its own Viper
// name. With no fit all stay, so a misfit is a loud error, not a lost forget.
func (t *translator) typesThatFit(typs []types.Type, held string) []types.Type {
	if held == "" || len(typs) < 2 {
		return typs
	}
	var fit []types.Type
	for _, typ := range typs {
		if vt := t.viperOf(typ); vt == "" || vt == held {
			fit = append(fit, typ)
		}
	}
	if len(fit) == 0 {
		return typs
	}
	return fit
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// opaqueNames: every local of the function (A9), sorted; a cell stands for
// its variable; inside a literal, every capture too.
func (t *translator) opaqueNames() []string {
	set := map[string]bool{}
	for n := range t.locals {
		if src, ok := trimDerived(n, "_c"); ok {
			if _, b := t.boxed[src]; b {
				n = src
			} else if _, b := t.boxedStruct[src]; b {
				n = src
			}
		}
		// a keyword-mangled or assigned-parameter Viper name stands for its variable
		if b, ok := trimDerived(n, "_g"); ok && ident(b) == n {
			n = b
		} else if b, ok := trimDerived(n, "_l"); ok && t.rename[b] == n {
			n = b
		}
		set[n] = true
	}
	for n, r := range t.rename {
		if strings.Contains(r, ".") {
			set[n] = true
		}
	}
	for n := range t.boxCell {
		set[n] = true
	}
	for n := range t.arrCell {
		set[n] = true
	}
	return slices.Sorted(maps.Keys(set))
}

// isRefCarrying: a value of typ can hold a reference (pointer, slice, map,
// interface, function, channel) at some depth; struct and array values are looked into.
func isRefCarrying(typ types.Type) bool {
	return !refFree(typ, map[types.Type]bool{})
}

// plainLoc: l has only field hops and concrete array indices, so it can be
// captured into a tmp before the forget instead of read again after it.
// sliceBasesFirst puts a slice header cell after its base reference, adding
// the missing ancestors: a forget names at most one field hop (T235).
func sliceBasesFirst(plain []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, l := range plain {
		base, ok := sliceHeaderBase(l)
		if ok && !slices.Contains(plain, base) {
			segs := strings.Split(base, ".")
			for i := 2; i <= len(segs); i++ {
				if strings.Contains(segs[i-1], "_v_") {
					continue // ADT destructor is a pure value expression, not a heap cell
				}
				p := strings.Join(segs[:i], ".")
				if !seen[p] {
					out, seen[p] = append(out, p), true
				}
			}
		}
		if !seen[l] {
			out, seen[l] = append(out, l), true
		}
	}
	return out
}

// sliceHeaderBase names the slice expression X of a header cell X.slice_off.
func sliceHeaderBase(l string) (string, bool) {
	for _, s := range []string{".slice_arr", ".slice_off", ".slice_len", ".slice_cap"} {
		if b, ok := strings.CutSuffix(l, s); ok {
			return b, true
		}
	}
	return "", false
}

func plainLoc(l string) bool {
	if strings.Contains(l, ":") || strings.Contains(l, "(") && !strings.HasPrefix(l, "globals()") {
		return false
	}
	for i := 0; i < len(l); i++ {
		if l[i] != '[' {
			continue
		}
		j := strings.IndexByte(l[i:], ']')
		if j < 2 {
			return false
		}
		for _, c := range l[i+1 : i+j] {
			if c < '0' || c > '9' {
				return false
			}
		}
		i += j
	}
	return true
}

// deepNoParent: l has two or more field hops and no ancestor in all; a
// representation segment (ADT destructor, slice header, box) is not a hop.
func deepNoParent(l string, all map[string]bool) bool {
	if strings.HasPrefix(l, "aloc(") || strings.HasPrefix(l, "globals().") || strings.Contains(l, "unbox_") {
		return false
	}
	for i := strings.LastIndex(l, "."); i > 0; i = strings.LastIndex(l[:i], ".") {
		if all[l[:i]] {
			return false
		}
	}
	segs := strings.Split(l, ".")
	hops := 0
	for i := 1; i < len(segs); i++ {
		if reprSeg(segs[i]) {
			continue
		}
		if i == len(segs)-1 && strings.HasPrefix(segs[i], "ptr_") {
			continue
		}
		hops++
	}
	return hops >= 2
}

// reprSeg: a segment the translator made for a value's representation -- a
// slice header, a map or array element, a closure environment, an ADT
// destructor (<owner>_v_<field>) -- not a user field: q_v is a field.
func reprSeg(s string) bool {
	switch s {
	case "slice_arr", "slice_off", "slice_len", "slice_cap":
		return true
	}
	if strings.ContainsAny(s, "[]") || strings.HasPrefix(s, "map_") || strings.HasPrefix(s, "elem_") {
		return true
	}
	return reLitEnvSeg.MatchString(s) || strings.Contains(s, "_v_")
}

// reLitEnvSeg: a closure environment field, prelude.go's litN_env_<name>.
var reLitEnvSeg = regexp.MustCompile(`^lit[0-9]+_env_`)

// captureOpaque prepares the groups' forget. A location read through another
// one in its group is renamed onto a capture of that cell's value, emitted now:
// havocAfter calls it before any forget of the call (marked terms and
// predicates keep havocLocList's handling).
func (t *translator) captureOpaque(groups [][]string, pre *[]string, indent string) (others, flat [][]string, caps map[string]string) {
	caps = map[string]string{}
	t.keptCells, t.capturedVar = map[string]bool{}, map[string]bool{}
	for _, group := range groups {
		var plain, other []string
		for _, l := range group {
			if plainLoc(l) {
				plain = append(plain, l)
			} else {
				other = append(other, l)
			}
		}
		plain = sliceBasesFirst(plain)
		capOf := map[string]string{}
		rename := func(l string) string {
			best := ""
			for p := range capOf {
				if strings.HasPrefix(l, p+".") && len(p) > len(best) {
					best = p
				}
			}
			if best == "" {
				return l
			}
			return capOf[best] + strings.TrimPrefix(l, best)
		}
		locs := make([]string, len(plain))
		for i, l := range plain {
			locs[i] = rename(l)
			// A package-level map global (globals().glob_X + globals().glob_X.map_*)
			// must stay nested rather than captured onto a pre-havoc Ref: capturing
			// would re-inhale the map permission on the stale Ref after glob_X is
			// exhaled and re-inhaled, losing permission to globals().glob_X.map_*.
			if isGlobalMapRoot(l, other, t.globalMap) {
				continue
			}
			if !slices.ContainsFunc(plain, func(c string) bool { return strings.HasPrefix(c, l+".") }) &&
				!slices.ContainsFunc(other, func(o string) bool { return !strings.HasPrefix(o, grantPrefix) && pathIn(o, l) }) {
				continue
			}
			typ := t.captureType(l)
			c := t.fresh(typ)
			orNull := t.captureNullBranch(c, typ, indent)
			*pre = append(*pre, indent+"var "+c+": "+typ,
				fmt.Sprintf("%sif (perm(%s) > none) {\n%s  %s := %s\n%s}%s", indent, locs[i], indent, c, locs[i], indent, orNull))
			capOf[l] = c
			t.capturedVar[c] = true
			if fs := t.structCellFields(l); len(fs) > 0 &&
				!slices.ContainsFunc(fs, func(f string) bool { return !slices.Contains(plain, f) }) {
				t.keptCells[l] = true
				locs[i] = ""
			}
		}
		locs = slices.DeleteFunc(locs, func(l string) bool { return l == "" })
		// a quantified or marked term reads through the captured value too
		ps := slices.SortedFunc(maps.Keys(capOf), func(a, b string) int { return len(b) - len(a) })
		for i, o := range other {
			if strings.HasPrefix(o, grantPrefix) {
				continue // a grant names the cell its guard reads now
			}
			for _, p := range ps {
				o = replacePath(o, p, capOf[p])
			}
			other[i] = o
		}
		others, flat = append(others, other), append(flat, locs)
		for k, v := range capOf {
			caps[k] = v
		}
	}
	return others, flat, caps
}

// structCellFields: the fields of the package struct variable whose cell l is,
// nil for any other place. Assigning the variable writes its fields and never
// moves it (`p := &G` stays G), so a forget of every field may keep the cell.
func (t *translator) structCellFields(l string) []string {
	name, ok := strings.CutPrefix(l, "globals().")
	if !ok || strings.ContainsAny(name, ".[") || t.ti == nil || t.ti.pkg == nil {
		return nil
	}
	for g, vt := range t.globals {
		if vt != "Ref" || globalField(g) != name {
			continue
		}
		v, ok := t.ti.pkg.Scope().Lookup(g).(*types.Var)
		if !ok || !isStructValue(v.Type()) {
			return nil
		}
		key := t.structKeyOf(v.Type())
		var out []string
		for _, f := range t.fields[key] {
			out = append(out, l+"."+t.heapOwner(key)+"_"+f.name)
		}
		return out
	}
	return nil
}

// captureType is the Viper type of the value a captured cell path holds: a
// field from the field table, a cell's pointee for ptr_/elem_, the innermost
// element of an indexed sequence, and Ref for a map's contents.
func (t *translator) captureType(l string) string {
	head, seg := "", l
	if i := strings.LastIndexByte(seg, '.'); i >= 0 {
		head, seg = l[:i+1], seg[i+1:]
	}
	n := 0
	for strings.HasSuffix(seg, "]") {
		i := strings.LastIndexByte(seg, '[')
		if i < 0 {
			return "Ref"
		}
		seg, n = seg[:i], n+1
	}
	typ := t.cellViperType(head+seg, seg)
	for ; n > 0; n-- {
		elem, ok := strings.CutPrefix(typ, "Seq[")
		if !ok {
			return "Ref"
		}
		typ = strings.TrimSuffix(elem, "]")
	}
	return typ
}

// cellViperType is the Viper type an unindexed cell path holds.
func (t *translator) cellViperType(l, seg string) string {
	if typ := t.envFieldType(l); typ != "" {
		return typ
	}
	for _, key := range slices.Sorted(maps.Keys(t.fields)) {
		for _, f := range t.fields[key] {
			// The heap field is key_field, the ADT's is key_v_field.
			if key+"_"+f.name == seg && f.cell != "" {
				return "Ref" // its address is taken: the field holds its cell
			}
			if key+"_"+f.name == seg || destructor(key, f.name) == seg {
				return f.viper
			}
		}
	}
	for _, p := range []string{"ptr_", "elem_"} {
		if x, ok := strings.CutPrefix(seg, p); ok {
			return t.elemViper(x)
		}
	}
	if strings.HasPrefix(seg, "map_") {
		return "Ref"
	}
	return "Ref"
}

// captureNullBranch is the else branch of a capture: a Ref may be null, an
// ADT value and a sequence may not.
func (t *translator) captureNullBranch(c, typ, indent string) string {
	if typ != "Ref" {
		return ""
	}
	return fmt.Sprintf(" else {\n%s  %s := null\n%s}", indent, c, indent)
}

// pathIn: s reads through location p's value (`p.f`).
func pathIn(s, p string) bool { return strings.Contains(replacePath(s, p, "\x00"), "\x00.") }

// replacePath replaces by c every whole-path occurrence of p in s that reads
// p's value: `p.f`, `p != null`, `p == null`; p as a cell is kept.
func replacePath(s, p, c string) string {
	var b strings.Builder
	for {
		i := strings.Index(s, p)
		if i < 0 {
			b.WriteString(s)
			return b.String()
		}
		before := i > 0 && (isWordByte(s[i-1]) || s[i-1] == '.')
		rest := s[i+len(p):]
		value := strings.HasPrefix(rest, ".") || strings.HasPrefix(rest, " != null") || strings.HasPrefix(rest, " == null")
		b.WriteString(s[:i])
		if before || !value {
			b.WriteString(p)
		} else {
			b.WriteString(c)
		}
		s = s[i+len(p):]
	}
}

// emitOpaqueForget forgets what captureOpaque prepared, one group at a time,
// then leaves a mark the final pass fills with the predicate forgets (T237):
// the predicate list is complete only once the whole file is translated.
func (t *translator) emitOpaqueForget(others, flat [][]string, pre *[]string, indent, why string, span gnolang.Span) {
	if t.opqRefErr != "" {
		// A wand or an undeclared predicate holds what the forget cannot name.
		t.errorf(span, "an opaque call may change what predicate %s holds, which the file never declares: this is unsupported", t.opqRefErr)
		return
	}
	// W3: the self-referring type's fields go type-wide before the one-hop
	// groups, and before the predicate forgets (A3 ii).
	wide := len(t.widePending) > 0
	t.emitWideForget(pre, indent, why)
	// R2: a flat location with no parent in the forget is read through a
	// cell the call may re-aim: refuse rather than emit it.
	allPlain := map[string]bool{}
	for _, g := range flat {
		for _, l := range g {
			allPlain[l] = true
		}
	}
	// A group's element forget havocks the element values, so a later group's
	// one-hop term would read an unknown element: every group's deep reach goes
	// first, while the elements are still the caller's aliases (C3).
	var keeps []string
	for i := range others {
		others[i] = slices.DeleteFunc(others[i], func(l string) bool {
			if strings.HasPrefix(l, keepPrefix) {
				keeps = append(keeps, strings.TrimPrefix(l, keepPrefix))
				return true
			}
			return false
		})
	}
	for _, k := range keeps {
		*pre = append(*pre, indent+"exhale "+k+" // "+why)
		*pre = append(*pre, indent+"inhale "+k+" // "+why)
	}
	// If an `others[j]` entry (such as `Ledger(globals().glob_privateLedger)`)
	// reads a location havocked by an earlier `flat[i]` (i < j), move it to
	// `others[i]` so it is exhaled while that pointer field still holds its
	// pre-havoc value.
	for j := 1; j < len(flat); j++ {
		if len(others[j]) == 0 {
			continue
		}
		others[j] = slices.DeleteFunc(others[j], func(o string) bool {
			for i := 0; i < j; i++ {
				for _, f := range flat[i] {
					if locMentionsField(o, f) {
						others[i] = append(others[i], o)
						return true
					}
				}
			}
			return false
		})
	}
	for i := range flat {
		if len(others[i]) > 0 {
			t.havocLocList(others[i], map[string]bool{}, pre, indent, why)
		}
		if nestedLocs(flat[i]) {
			t.havocNested(flat[i], nil, map[string]bool{}, pre, indent, why)
			*pre = append(*pre, t.globalLenFacts(flat[i], nil, indent)...)
			continue
		}
		for _, l := range flat[i] {
			if !wide && plainLoc(l) && deepNoParent(l, allPlain) {
				t.errorf(span, "an opaque call may write through %s: "+
					"a nested location is read without its parent, whose reach the model cannot bound", l)
				return
			}
			h := t.escapeDerived(fmt.Sprintf("held%d", t.tmp))
			t.tmp++
			*pre = append(*pre, indent+"var "+h+": Perm", indent+h+" := perm("+l+")",
				indent+"exhale acc("+l+", "+h+") // "+why, indent+"inhale acc("+l+", "+h+")")
		}
		*pre = append(*pre, t.globalLenFacts(flat[i], nil, indent)...)
	}
	t.emitPredForget(pre, indent, span)
}

// emitPredForget: what a held predicate says is forgotten too. A location in it
// has no ticket outside, so no other forget reaches it.
func (t *translator) emitPredForget(pre *[]string, indent string, span gnolang.Span) {
	if t.opqPredErr != "" {
		why := "its parameters cannot be quantified"
		if t.opqPredBad {
			why = "a predicate declaration could not be read"
		}
		t.errorf(span, "an opaque call may change what predicate %s holds: "+why, t.opqPredErr)
		return
	}
	*pre = append(*pre, indent+opqPredMark)
}

// isGlobalMapRoot reports whether l is a package-level map global (`globals().glob_<name>`)
// whose map contents should stay nested for havocNested rather than captured onto a pre-havoc Ref.
func isGlobalMapRoot(l string, other []string, globalMap map[string]bool) bool {
	name, ok := strings.CutPrefix(l, "globals().glob_")
	if !ok || strings.ContainsAny(name, ".[") || !globalMap[name] {
		return false
	}
	return !slices.ContainsFunc(other, func(o string) bool { return !strings.HasPrefix(o, grantPrefix) && pathIn(o, l) })
}

// locMentionsField reports whether the Viper location or predicate expression s
// reads the flat field path f (respecting identifier boundaries).
func locMentionsField(s, f string) bool {
	if f == "" || len(s) < len(f) {
		return false
	}
	for off := 0; off < len(s); {
		i := strings.Index(s[off:], f)
		if i < 0 {
			return false
		}
		start := off + i
		end := start + len(f)
		leftOK := start == 0 || (!isWordByte(s[start-1]) && s[start-1] != '.')
		rightOK := end == len(s) || !isWordByte(s[end])
		if leftOK && rightOK {
			return true
		}
		off = start + 1
	}
	return false
}

// opqPredMark is the place an opaque call's predicate forgets go, filled in
// once every predicate in the output is known.
const opqPredMark = "\x00opq-pred-forget"

// predForget is one predicate the opaque forget quantifies over: its Viper
// name and the Viper type of each parameter.
type predForget struct {
	name   string
	params []predParam
	claims bool // it says what a field holds, which the callee may change
}

type predParam struct{ typ string }

// predDeclLine finds every predicate declaration, wherever it sits on its
// line: two on one line must both be listed, or one goes unforgotten (C1).
var predDeclLine = regexp.MustCompile(`\bpredicate\s+(\w+)\s*\(([^)]*)\)`)

// predToken and predIdent are the independent C1 count: a token `predicate`
// followed by an identifier. accWord starts a C2 predicate use.
var (
	predToken  = regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_]*|[^A-Za-z0-9_\s]+`)
	predIdent  = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	predRefAny = regexp.MustCompile(`\bpredicate\s+\w+\s*\(`)
	accWord    = regexp.MustCompile(`\bacc\b`)
)

// noSlashComments drops `//` comments so a word there is not read as code.
func noSlashComments(s string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		if j := strings.Index(l, "//"); j >= 0 {
			lines[i] = l[:j]
		}
	}
	return strings.Join(lines, "\n")
}

// noteOpaquePreds records every predicate the file declares, plus the
// closure model's own, which is emitted after the bodies. Called before any
// body, so a predicate that cannot be quantified refuses the functions that
// make an opaque call rather than half-emitting them.
func (t *translator) noteOpaquePreds(declarations string) {
	seen := map[string]bool{}
	add := func(name, params string) {
		if seen[name] {
			return
		}
		seen[name] = true
		p := predForget{name: name}
		params = strings.TrimSpace(params)
		var parts []string
		if params != "" {
			parts = splitTopLevel(params)
		}
		for _, one := range parts {
			n, typ, ok := strings.Cut(strings.TrimSpace(one), ":")
			if !ok || strings.TrimSpace(n) == "" || strings.TrimSpace(typ) == "" {
				if t.opqPredErr == "" {
					t.opqPredErr = name
				}
				return
			}
			p.params = append(p.params, predParam{typ: strings.TrimSpace(typ)})
		}
		t.opqPreds = append(t.opqPreds, p)
	}
	text := plainSpacing(noSlashComments(declarations))
	matches := predDeclLine.FindAllStringSubmatch(text, -1)
	for _, m := range matches {
		add(m[1], m[2])
	}
	t.fixed = fixedNames(text, t.onceNames())
	t.predClaims = predClaims(text, t.fixed)
	if len(t.predSays) > 0 && t.uncheckedWrites() {
		for pred := range t.predSays {
			t.predClaims[pred] = true
		}
	}
	t.heapFuncs = heapFuncs(text, t.predClaims)
	for i, p := range t.opqPreds {
		t.opqPreds[i].claims = t.predClaims[p.name]
	}
	// An independent scan counts a token `predicate` followed by an
	// identifier; unequal counts mean a declaration could go unforgotten (C1).
	loose := 0
	toks := predToken.FindAllString(text, -1)
	for i := 0; i+1 < len(toks); i++ {
		if toks[i] == "predicate" && predIdent.MatchString(toks[i+1]) {
			loose++
		}
	}
	if loose != len(matches) {
		t.opqPredBad = true
		if t.opqPredErr == "" {
			t.opqPredErr = "a predicate declaration"
		}
	}
	add("ClosureEnv", envParam+": Ref")
}

// predUses names the predicates an acc( ... ) really applies: the whole
// argument is one application. acc(f(x).f) is a location, not a predicate.
func predUses(text string) []string {
	var out []string
	for _, loc := range accWord.FindAllStringIndex(text, -1) {
		i := loc[1]
		for i < len(text) && (text[i] == ' ' || text[i] == '\t') {
			i++
		}
		if i >= len(text) || text[i] != '(' {
			continue
		}
		i++
		for i < len(text) && (text[i] == ' ' || text[i] == '\t') {
			i++
		}
		start := i
		for i < len(text) && (text[i] == '_' || text[i] >= 'a' && text[i] <= 'z' || text[i] >= 'A' && text[i] <= 'Z' || text[i] >= '0' && text[i] <= '9') {
			i++
		}
		if i == start {
			continue
		}
		name := text[start:i]
		for i < len(text) && (text[i] == ' ' || text[i] == '\t') {
			i++
		}
		if i >= len(text) || text[i] != '(' {
			continue // a location, not a predicate application
		}
		depth, end := 0, -1
		for k := i; k < len(text); k++ {
			if text[k] == '(' {
				depth++
			} else if text[k] == ')' {
				depth--
				if depth == 0 {
					end = k + 1
					break
				}
			}
		}
		if end < 0 {
			continue
		}
		for end < len(text) && (text[end] == ' ' || text[end] == '\t') {
			end++
		}
		if end < len(text) && (text[end] == ')' || text[end] == ',') {
			out = append(out, name)
		}
	}
	return out
}

// noteOpaqueRefs refuses an opaque-calling function when a ghost statement
// uses a predicate no declaration names: the forget could not be written (C2).
func (t *translator) noteOpaqueRefs(srcs [][]string) {
	known := map[string]bool{}
	for _, p := range t.opqPreds {
		known[p.name] = true
	}
	for _, lines := range srcs {
		in := false
		for _, line := range lines {
			text := strings.TrimSpace(line)
			var body string
			switch {
			case in:
				body = text
			case strings.HasPrefix(text, "/*@raw"):
				body, in = strings.TrimSpace(strings.TrimPrefix(text, "/*@raw")), true
			case strings.HasPrefix(text, "/*@"):
				body, in = strings.TrimSpace(strings.TrimPrefix(text, "/*@")), true
			case strings.HasPrefix(text, "// @"):
				body = strings.TrimSpace(strings.TrimPrefix(text, "// @"))
			default:
				continue
			}
			if strings.Contains(body, "@*/") {
				in = false
			}
			for _, name := range predUses(noSlashComments(body)) {
				if !known[name] && t.opqRefErr == "" {
					t.opqRefErr = name
				}
			}
		}
	}
}

// splitPredicateDecls puts each `predicate` on its own line: the structural
// check reads declarations line-anchored, so a second one on a line reads as
// a call nothing declares (T239 C1).
func splitPredicateDecls(s string) string {
	lines := strings.Split(s, "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		// Only a declaration line is reflowed, so a comment or a string in a
		// pure function body is never cut (T239 C1).
		if !strings.HasPrefix(strings.TrimSpace(line), "predicate ") {
			out = append(out, line)
			continue
		}
		locs := predRefAny.FindAllStringIndex(line, -1)
		if len(locs) < 2 {
			out = append(out, line)
			continue
		}
		start := 0
		for _, loc := range locs[1:] {
			out = append(out, strings.TrimRight(line[start:loc[0]], " \t"))
			start = loc[0]
		}
		out = append(out, line[start:])
	}
	return strings.Join(out, "\n")
}

// predQuantVars names the bound variables, each taking its parameter's type.
// The prefix occurs nowhere in the output, so a bound name cannot shadow or
// collide with any identifier there (T235r2 C2).
func predQuantVars(prefix string, n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("%s%d", prefix, i)
	}
	return out
}

// fillPredForgers replaces each opaque call's mark with, for every declared
// predicate, giving up and taking back exactly the permission held: the
// amount survives, every fact the instances contained does not.
func (t *translator) fillPredForgers(all string) string {
	if !strings.Contains(all, opqPredMark) {
		return all
	}
	lines := strings.Split(all, "\n")
	out := make([]string, 0, len(lines))
	// A label shares the method's namespace with its locals, so the prefix is
	// picked to occur nowhere in the output: no local can shadow it.
	prefix := "opq_w"
	for strings.Contains(all, prefix) {
		prefix += "_"
	}
	qprefix := "opq_q"
	for strings.Contains(all, qprefix) {
		qprefix += "_"
	}
	envClaims := t.envClaims()
	n := 0
	for _, line := range lines {
		if strings.TrimSpace(line) != opqPredMark {
			out = append(out, line)
			continue
		}
		indent := line[:len(line)-len(strings.TrimLeft(line, " \t"))]
		for _, p := range t.opqPreds {
			n++
			label := fmt.Sprintf("%s%d", prefix, n)
			if !p.claims {
				out = append(out, indent+"label "+label)
			}
			vars := predQuantVars(qprefix, len(p.params))
			var bind, args []string
			for i, v := range vars {
				bind = append(bind, v+": "+p.params[i].typ)
				args = append(args, v)
			}
			inst := p.name + "(" + strings.Join(args, ", ") + ")"
			const lost = " // opaque call: may break what the predicate says, so it is not given back"
			if p.claims {
				q, end := "", ")"
				if len(vars) > 0 {
					q = "(forall " + strings.Join(bind, ", ") + " :: { " + inst + " } "
					end = "))"
				}
				out = append(out, indent+"exhale "+q+"acc("+inst+", perm("+inst+")"+end+lost)
				continue
			}
			if len(vars) == 0 {
				out = append(out,
					indent+"exhale acc("+inst+", perm("+inst+")) // opaque call: only private locals keep their facts",
					indent+"inhale acc("+inst+", old["+label+"](perm("+inst+")))")
				continue
			}
			q := "forall " + strings.Join(bind, ", ") + " :: "
			keeps := ""
			if p.name == "ClosureEnv" {
				for _, tag := range envClaims {
					keeps += fmt.Sprintf("closureTag(%s) != %d && ", args[0], tag)
				}
				if keeps != "" {
					keeps = strings.TrimSuffix(keeps, " && ") + " ==> "
				}
			}
			out = append(out,
				indent+"exhale "+q+"{ "+inst+" } acc("+inst+", perm("+inst+")) // opaque call: only private locals keep their facts",
				indent+"inhale "+q+"{ "+inst+" } "+keeps+"acc("+inst+", old["+label+"](perm("+inst+")))")
			if keeps != "" {
				own := "ClosureOwn(" + args[0] + ")"
				out = append(out,
					indent+"exhale "+q+"{ "+own+" } acc("+own+", perm("+own+"))",
					indent+"inhale "+q+"{ "+own+" } acc("+own+", old["+label+"](perm("+own+") + ("+strings.TrimSuffix(keeps, " ==> ")+" ? none : perm("+inst+")))) // the fields come back, what they held does not")
			}
		}
	}
	return strings.Join(out, "\n")
}
