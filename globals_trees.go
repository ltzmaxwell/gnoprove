package main

import (
	"fmt"
	"github.com/gnolang/gno/gnovm/pkg/gnolang"
	"go/types"
	"regexp"
	"slices"
	"strings"
)

// ---------- avl/objects: trees of *T objects ----------

// objModel is one `use "avl/objects" T`: the struct type a package's
// trees hold. A type another package declares is opaque: its fields are
// that package's, so Mem carries nothing and identity is all the model says.
type objModel struct {
	arg    string         // as written, without the leading *, e.g. "grc20.Token"
	base   string         // its declared name, e.g. "Token"
	suffix string         // Viper name suffix, e.g. "grc20_Token"
	typ    types.Type     // the named struct type
	pkg    *types.Package // the package that declares it
	opaque bool           // declared outside this package
	trees  map[string]bool
}

func (m *objModel) structType() *types.Struct {
	if m == nil {
		return nil
	}
	st, _ := types.Unalias(m.typ).Underlying().(*types.Struct)
	return st
}

// local reports whether this package declares the object type.
func (m *objModel) local() bool { return m != nil && !m.opaque }

// findObjectTrees reads `use "avl/objects" T` and finds the package trees
// the specifications name through obj, has, keyOf, size or TreeOf_T: those
// are the trees of T objects, and every call on one goes to that model.
// A package holds one type of object per model: a tree of another type is a
// second model, which the shared ghost names (obj, has, keyOf) cannot carry.
func (t *translator) findObjectTrees(files []*gnolang.FileNode, srcs [][]string, tis []*typeIndex) {
	t.tinv.objTrees = map[string]*objModel{}
	t.tinv.objModels, t.tinv.objT = nil, ""
	t.tinv.mapStruct, t.tinv.mapPtrField = "", ""
	t.tinv.pkgMap = false
	var spec []string
	for i := range srcs {
		for n, line := range srcs[i] {
			rest, ok := strings.CutPrefix(strings.TrimSpace(line), "// @")
			if !ok {
				continue
			}
			spec = append(spec, rest)
			name, ok := parseUse(strings.TrimSpace(rest))
			if ok && name == "avl/pkgmap" {
				t.ti = tis[i]
				t.addPkgMap(lineSpan(n + 1))
				continue
			}
			if m, arg := splitUse(name); ok && m == "avl/map" && arg != "" {
				t.ti = tis[i]
				t.addMapStruct(arg, lineSpan(n+1), files, srcs, tis)
				continue
			}
			if m, arg := splitUse(name); !ok || m != "avl/objects" || arg == "" {
				continue
			} else {
				t.ti = tis[i]
				t.addObjectModel(arg, lineSpan(n+1))
			}
		}
	}
	if len(tis) > 0 {
		for _, name := range t.sidecarUses {
			if name == "avl/pkgmap" {
				t.ti = tis[0]
				t.addPkgMap(lineSpan(0))
				continue
			}
			if m, arg := splitUse(name); m == "avl/map" && arg != "" {
				t.ti = tis[0]
				t.addMapStruct(arg, lineSpan(0), files, srcs, tis)
				continue
			}
			if m, arg := splitUse(name); m == "avl/objects" && arg != "" {
				t.ti = tis[0]
				t.addObjectModel(arg, lineSpan(0))
			}
		}
	}
	for _, clauses := range t.sidecarAt {
		spec = append(spec, clauses...)
	}
	spec = append(spec, t.invariants...)
	if len(t.tinv.objModels) == 0 || len(tis) == 0 || tis[0].pkg == nil {
		return
	}
	t.ti = tis[0]
	m := t.tinv.objModels[0]
	joined := strings.Join(spec, "\n")
	for _, name := range t.ti.pkg.Scope().Names() {
		v, ok := t.ti.pkg.Scope().Lookup(name).(*types.Var)
		if !ok || !isAvlTree(v.Type()) || !t.namesObjectTree(joined, name) {
			continue
		}
		m.trees[name] = true
		t.tinv.objTrees[name] = m
		t.noteGlobal(name, t.viperOf(v.Type()))
	}
}

// addPkgMap records `use "avl/pkgmap"`: the package's package-level
// avl.Tree variables are value maps, not avl/ledger balance sheets. It
// needs one such variable to be about.
func (t *translator) addPkgMap(span gnolang.Span) {
	if t.tinv.pkgMap {
		return
	}
	if t.ti == nil || t.ti.pkg == nil {
		return
	}
	for _, name := range t.ti.pkg.Scope().Names() {
		if v, ok := t.ti.pkg.Scope().Lookup(name).(*types.Var); ok && isAvlTree(v.Type()) {
			t.tinv.pkgMap = true
			return
		}
	}
	t.errorf(span, "unsupported: `use \"avl/pkgmap\"` needs a package-level *avl.Tree variable, and this package declares none")
}

// addMapStruct records `use "avl/map" S`: every avl.Tree field of the
// package's struct S is a map, its calls routed to avl/map's contracts.
func (t *translator) addMapStruct(arg string, span gnolang.Span, files []*gnolang.FileNode, srcs [][]string, tis []*typeIndex) {
	if t.tinv.mapStruct == arg {
		return
	}
	if t.tinv.mapStruct != "" {
		t.errorf(span, "unsupported: a second `use \"avl/map\" %s`, because a package holds one map model (it already uses %s)", arg, t.tinv.mapStruct)
		return
	}
	if t.ti == nil || t.ti.pkg == nil {
		return
	}
	tn, ok := t.ti.pkg.Scope().Lookup(arg).(*types.TypeName)
	if !ok {
		t.errorf(span, "unsupported: `use \"avl/map\" %s`, because %s is not a type this package declares", arg, arg)
		return
	}
	if _, ok := tn.Type().Underlying().(*types.Struct); !ok {
		t.errorf(span, "unsupported: `use \"avl/map\" %s`, because %s is not a struct: name the struct whose avl.Tree fields are maps", arg, arg)
		return
	}
	st := tn.Type().Underlying().(*types.Struct)
	for i := 0; i < st.NumFields(); i++ {
		if f := st.Field(i); isAvlTree(f.Type()) {
			if _, ptr := f.Type().(*types.Pointer); ptr {
				if why := t.ptrTreeGuard(arg, f.Name(), files, srcs, tis); why != "" {
					t.errorf(span, "unsupported: %s", why)
					return
				}
				t.tinv.mapPtrField = f.Name()
			}
		}
	}
	t.tinv.mapStruct = arg
}

// ptrTreeGuard accepts a *avl.Tree map field only when no other *avl.Tree
// location can alias it and every write gives it nil or a fresh NewTree.
func (t *translator) ptrTreeGuard(structName, field string, files []*gnolang.FileNode, srcs [][]string, tis []*typeIndex) string {
	pkg := t.ti.pkg
	if bad := ptrTreeOtherLocation(pkg, structName, field); bad != "" {
		return fmt.Sprintf("avl/map models %s.%s as a *avl.Tree map only if it is the package's only *avl.Tree, and the package also has %s", structName, field, bad)
	}
	st := structIn(pkg, structName)
	for i, fn := range files {
		if bad := t.ptrTreeWrites(fn, tis[i], structName, field, st, avlNames(tis[i])); bad != "" {
			return fmt.Sprintf("avl/map models %s.%s as a *avl.Tree map only if every write gives it nil or a fresh avl.NewTree(), and %s", structName, field, bad)
		}
	}
	return ""
}

// ptrTreeOtherLocation names any other *avl.Tree location in the package.
func ptrTreeOtherLocation(pkg *types.Package, structName, field string) string {
	for _, name := range pkg.Scope().Names() {
		switch o := pkg.Scope().Lookup(name).(type) {
		case *types.Var:
			if isPtrTree(o.Type()) {
				return "package variable " + name
			}
		case *types.Func:
			if sig, ok := o.Type().(*types.Signature); ok && ptrTreeInSignature(sig) {
				return "a parameter or result of " + name
			}
		case *types.TypeName:
			named, ok := types.Unalias(o.Type()).(*types.Named)
			if !ok {
				continue
			}
			if st, ok := named.Underlying().(*types.Struct); ok {
				for i := 0; i < st.NumFields(); i++ {
					f := st.Field(i)
					if isPtrTree(f.Type()) && !(name == structName && f.Name() == field) {
						return "field " + name + "." + f.Name()
					}
				}
			}
			for i := 0; i < named.NumMethods(); i++ {
				m := named.Method(i)
				if sig, ok := m.Type().(*types.Signature); ok && ptrTreeInSignature(sig) {
					return "a parameter or result of method " + name + "." + m.Name()
				}
			}
		}
	}
	return ""
}

func ptrTreeInSignature(sig *types.Signature) bool {
	for i := 0; i < sig.Params().Len(); i++ {
		if isPtrTree(sig.Params().At(i).Type()) {
			return true
		}
	}
	for i := 0; i < sig.Results().Len(); i++ {
		if isPtrTree(sig.Results().At(i).Type()) {
			return true
		}
	}
	return false
}

func isPtrTree(typ types.Type) bool {
	if p, ok := typ.(*types.Pointer); ok {
		return isAvlTree(p.Elem())
	}
	return false
}

// ptrTreeWrites refuses the first write to the guarded field that is not a
// fresh tree, and a *avl.Tree parameter or result it can enter through.
func (t *translator) ptrTreeWrites(fn *gnolang.FileNode, ti *typeIndex, structName, field string, st *types.Struct, avlNames map[string]bool) string {
	var bad string
	copied := func(e gnolang.Expr) { // a second S, and its tree has two holders
		if e == nil || bad != "" {
			return
		}
		typ := ti.at(e.GetSpan())
		if s, ok := typeUnder(typ).(*types.Slice); ok { // append, copy: the elements
			typ = s.Elem()
		}
		_, ptr := typeUnder(typ).(*types.Pointer)
		if _, lit := e.(*gnolang.CompositeLitExpr); !lit && !ptr && isStructTypeNamed(typ, structName, pkgOf(ti)) {
			bad = fmt.Sprintf("line %d copies a whole %s, and with it %s", e.GetSpan().Pos.Line, structName, field)
		}
	}
	gnolang.Transcribe(fn, func(_ []gnolang.Node, _ gnolang.TransField, _ int, n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
		if stage != gnolang.TRANS_ENTER || bad != "" {
			return n, gnolang.TRANS_CONTINUE
		}
		switch x := n.(type) {
		case *gnolang.FuncLitExpr:
			for _, ft := range append(append(gnolang.FieldTypeExprs{}, x.Type.Params...), x.Type.Results...) {
				if isPtrTree(ti.at(ft.Type.GetSpan())) {
					bad = "a function literal takes or returns a *avl.Tree"
					return n, gnolang.TRANS_CONTINUE
				}
			}
		case *gnolang.AssignStmt:
			for j, l := range x.Lhs {
				var r gnolang.Expr
				if len(x.Rhs) == len(x.Lhs) {
					r = x.Rhs[j]
				}
				if t.ptrTreeField(l, ti, structName, field) {
					if !freshTreeRhs(r, avlNames, ti) {
						bad = fmt.Sprintf("the write on line %d gives it a value that may alias", l.GetSpan().Pos.Line)
					}
				} else if t.isStructValue(l, ti, structName) {
					if _, ok := r.(*gnolang.CompositeLitExpr); !ok {
						bad = fmt.Sprintf("the write on line %d assigns a whole %s, whose %s it does not show", l.GetSpan().Pos.Line, structName, field)
					}
				}
			}
		case *gnolang.RangeStmt:
			for _, l := range []gnolang.Expr{x.Key, x.Value} {
				if copied(l); l != nil && t.ptrTreeField(l, ti, structName, field) {
					bad = fmt.Sprintf("the loop on line %d gives it a value that may alias", l.GetSpan().Pos.Line)
				}
			}
		case *gnolang.ValueDecl:
			for _, v := range x.Values {
				copied(v)
			}
		case *gnolang.CallExpr:
			if b := ti.builtin(x.Func); b != "len" && b != "cap" {
				for _, a := range x.Args {
					copied(a)
				}
			}
		case *gnolang.RefExpr:
			if t.ptrTreeField(x.X, ti, structName, field) {
				bad = fmt.Sprintf("line %d takes its address", x.GetSpan().Pos.Line)
			}
		case *gnolang.SwitchStmt:
			for _, c := range x.Clauses {
				for _, typ := range c.Cases {
					if x.VarName != "" {
						copied(typ)
					}
				}
			}
		case *gnolang.CompositeLitExpr:
			if !isStructTypeNamed(ti.at(x.GetSpan()), structName, pkgOf(ti)) {
				for _, e := range x.Elts {
					copied(e.Value)
				}
				break
			}
			if x.IsKeyed() {
				for _, e := range x.Elts {
					if k, ok := e.Key.(*gnolang.NameExpr); ok && string(k.Name) == field && !freshTreeRhs(e.Value, avlNames, ti) {
						bad = fmt.Sprintf("the literal on line %d fills %s with a value that may alias", x.GetSpan().Pos.Line, field)
					}
				}
			} else if idx := fieldIndex(st, field); idx >= 0 && idx < len(x.Elts) && !freshTreeRhs(x.Elts[idx].Value, avlNames, ti) {
				bad = fmt.Sprintf("the literal on line %d fills %s with a value that may alias", x.GetSpan().Pos.Line, field)
			}
		case *gnolang.FuncDecl, *gnolang.KeyValueExpr: // signatures were asked before, and a pair is part of its literal
		case *gnolang.ReturnStmt: // a copy that is returned is seen where the call is used
		case *gnolang.IncDecStmt: // numbers only
		default:
			unlisted(n, kWrites|kBinds|kBuilds|kHands) // only what copies the pointer or a struct with it
		}
		return n, gnolang.TRANS_CONTINUE
	})
	return bad
}

func pkgOf(ti *typeIndex) *types.Package {
	if ti == nil {
		return nil
	}
	return ti.pkg
}

func structIn(pkg *types.Package, name string) *types.Struct {
	if pkg == nil {
		return nil
	}
	tn, ok := pkg.Scope().Lookup(name).(*types.TypeName)
	if !ok {
		return nil
	}
	st, _ := types.Unalias(tn.Type()).Underlying().(*types.Struct)
	return st
}

func isStructTypeNamed(typ types.Type, name string, pkg *types.Package) bool {
	if typ == nil {
		return false
	}
	if p, ok := typ.Underlying().(*types.Pointer); ok {
		typ = p.Elem()
	}
	n, ok := types.Unalias(typ).(*types.Named)
	return ok && n.Obj().Name() == name && (pkg == nil || n.Obj().Pkg() == pkg)
}

func fieldIndex(st *types.Struct, name string) int {
	if st == nil {
		return -1
	}
	for i := 0; i < st.NumFields(); i++ {
		if st.Field(i).Name() == name {
			return i
		}
	}
	return -1
}

func (t *translator) ptrTreeField(l gnolang.Expr, ti *typeIndex, structName, field string) bool {
	sel, ok := l.(*gnolang.SelectorExpr)
	return ok && string(sel.Sel) == field && isStructTypeNamed(ti.at(sel.X.GetSpan()), structName, pkgOf(ti))
}

func (t *translator) isStructValue(l gnolang.Expr, ti *typeIndex, structName string) bool {
	return isStructTypeNamed(ti.at(l.GetSpan()), structName, pkgOf(ti))
}

func freshTreeRhs(r gnolang.Expr, avlNames map[string]bool, ti *typeIndex) bool {
	if r == nil {
		return false
	}
	if n, ok := r.(*gnolang.NameExpr); ok {
		return ti.isUniverse(n, "nil")
	}
	return isNewTreeRhs(r, avlNames)
}

// avlNames is what the file of ti calls the avl package.
func avlNames(ti *typeIndex) map[string]bool {
	names := map[string]bool{}
	if ti != nil {
		for name, imp := range ti.fileImports {
			names[name] = avlPathRe.MatchString(imp.Path())
		}
	}
	return names
}

// isNewTreeRhs is a bare avl.NewTree() with no args, not nil.
func isNewTreeRhs(r gnolang.Expr, avlNames map[string]bool) bool {
	call, ok := r.(*gnolang.CallExpr)
	if !ok || len(call.Args) != 0 {
		return false
	}
	sel, ok := call.Func.(*gnolang.SelectorExpr)
	if !ok || string(sel.Sel) != "NewTree" {
		return false
	}
	x, ok := sel.X.(*gnolang.NameExpr)
	return ok && avlNames[string(x.Name)]
}

// avlMapField says whether the tree x.f is a field of the avl/map struct.
func (t *translator) avlMapField(base types.Type, field string) bool {
	ms := t.tinv.mapStruct
	if ms == "" {
		// read before findObjectTrees runs: the file's own use clause
		for _, line := range t.lines {
			if rest, ok := strings.CutPrefix(strings.TrimSpace(line), "// @"); ok {
				if n, ok := parseUse(strings.TrimSpace(rest)); ok {
					if m, arg := splitUse(n); m == "avl/map" {
						ms = arg
					}
				}
			}
		}
		if ms == "" {
			for _, n := range t.sidecarUses {
				if m, arg := splitUse(n); m == "avl/map" {
					ms = arg
				}
			}
		}
	}
	if ms == "" || base == nil {
		return false
	}
	if p, ok := base.Underlying().(*types.Pointer); ok {
		base = p.Elem()
	}
	n, ok := types.Unalias(base).(*types.Named)
	if !ok || n.Obj().Name() != ms || (t.ti != nil && t.ti.pkg != nil && n.Obj().Pkg() != t.ti.pkg) {
		return false
	}
	st, _ := n.Underlying().(*types.Struct)
	f := fieldNamed(st, field)
	if f == nil {
		return false
	}
	_, ptr := f.Type().(*types.Pointer)
	return isAvlTree(f.Type()) && (!ptr || (t.tinv.mapPtrField == field && t.tinv.mapStruct == ms))
}

// treePredOf is the predicate a tree field's state is: MapTree for a map.
func (t *translator) treePredOf(base types.Type, field string) string {
	if t.avlMapField(base, field) {
		return "MapTree"
	}
	return "Tree"
}

// addObjectModel records one `use "avl/objects" T`. A package holds one
// type of object per model: the ghost functions obj, has and keyOf are named
// once, so a second type would share them and prove something about the
// wrong objects.
func (t *translator) addObjectModel(arg string, span gnolang.Span) {
	arg = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(arg), "*"))
	if len(t.tinv.objModels) > 0 {
		if t.tinv.objModels[0].arg == arg {
			return
		}
		t.errorf(span, "unsupported: a second `use \"avl/objects\" %s`, because a package holds one type of object per model (it already uses %s)", arg, t.tinv.objModels[0].arg)
		return
	}
	m, why := t.resolveObjectModel(arg)
	if why != "" {
		t.errorf(span, "unsupported: `use \"avl/objects\" %s`, because %s", arg, why)
		return
	}
	if why := t.objectTypeBad(m); why != "" {
		t.errorf(span, "unsupported: `use \"avl/objects\" %s`, because %s", arg, why)
		return
	}
	t.tinv.objModels = append(t.tinv.objModels, m)
	t.tinv.objT = m.suffix
}

// resolveObjectModel turns the type named by `use "avl/objects" T` into its
// model, or says why it cannot be one.
func (t *translator) resolveObjectModel(arg string) (*objModel, string) {
	if t.ti == nil || t.ti.pkg == nil {
		return nil, "the file does not type-check"
	}
	arg = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(arg), "*"))
	base, pkg := arg, t.ti.pkg
	if i := strings.LastIndex(arg, "."); i >= 0 {
		name, bare := arg[:i], arg[i+1:]
		found, other := t.ti.importNamed(name)
		if found == nil || other != nil {
			return nil, arg + " is not a type this package imports"
		}
		base, pkg = bare, found
	}
	obj, ok := pkg.Scope().Lookup(base).(*types.TypeName)
	if !ok {
		return nil, arg + " is not a struct type this package declares"
	}
	typ := types.Unalias(obj.Type())
	if _, ok := typ.Underlying().(*types.Struct); !ok {
		return nil, arg + " is not a struct type"
	}
	suffix := strings.ReplaceAll(arg, ".", "_")
	for _, m := range t.tinv.objModels {
		if m.suffix == suffix {
			suffix = strings.ReplaceAll(arg, ".", "_") + "2"
		}
	}
	return &objModel{arg: arg, base: base, suffix: suffix, typ: typ, pkg: pkg,
		opaque: pkg.Path() != t.ti.pkg.Path(), trees: map[string]bool{}}, ""
}

// namesObjectTree reports whether the specs name tree through the object
// functions, with or without its model's own suffix.
func (t *translator) namesObjectTree(joined, name string) bool {
	pat := `\b(obj|has|keyOf|size|TreeOf_[A-Za-z0-9_]+)\(\s*` + regexp.QuoteMeta(name) + `\s*[,)]`
	return regexp.MustCompile(pat).MatchString(joined)
}

// objModelAt reports the model a type names, through a pointer.
func (t *translator) objModelAt(typ types.Type) *objModel {
	if typ == nil {
		return nil
	}
	if p, ok := typ.Underlying().(*types.Pointer); ok {
		typ = p.Elem()
	}
	n, ok := types.Unalias(typ).(*types.Named)
	if !ok {
		return nil
	}
	for _, m := range t.tinv.objModels {
		if n.Obj().Name() == m.base && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == m.pkg.Path() {
			return m
		}
	}
	return nil
}

// treeModel is the model of the tree named, or nil when it is not one.
func (t *translator) treeModel(name string) *objModel { return t.tinv.objTrees[name] }

// objectTypeBad says why T cannot be held by avl/objects, or "".
func (t *translator) objectTypeBad(m *objModel) string {
	if m.opaque {
		return ""
	}
	st := m.structType()
	if st == nil {
		return m.arg + " is not a struct type this package declares"
	}
	for i := 0; i < st.NumFields(); i++ {
		f := st.Field(i)
		switch {
		case isAvlTree(f.Type()):
			return "its field " + f.Name() + " is a nested tree, which the model of the outer tree does not own"
		case isArrayType(f.Type()):
			return "its field " + f.Name() + " is an array, and a sliced array has no single owned location"
		}
	}
	for _, line := range t.lines {
		if strings.Contains(line, "predicate Mem_"+m.base+"(") {
			return "the file declares its own Mem_" + m.base + ", and avl/objects generates it from the fields"
		}
	}
	return ""
}

// memTerm is Mem_T(o) at share p: T's owned fields, written out where it
// is used (selfcheck reads no Viper macros). Field-level, not a predicate,
// because a predicate has no permission bound and a fresh object could not
// be told apart from the held ones. An opaque imported object owns nothing
// here: its fields belong to its own package.
func (t *translator) memTerm(o, p string) string {
	m := t.tinv.objModels[0]
	if m == nil || m.opaque {
		return "true"
	}
	st := m.structType()
	if st == nil {
		return "true"
	}
	owner := t.heapOwner(t.structKeyOf(m.typ))
	var terms []string
	for i := 0; i < st.NumFields(); i++ {
		// A pointer into another package is our field; only its target is theirs.
		terms = append(terms, fmt.Sprintf("acc(%s.%s_%s%s)", o, owner, st.Field(i).Name(), p))
	}
	if len(terms) == 0 {
		return "true"
	}
	return strings.Join(terms, " && ")
}

// objectsTerm is what a function reaching the objects tree at loc carries:
// the tree, the keyOf inverse over has, and every held object's fields.
func (t *translator) objectsTerm(loc string, half bool, k string) string {
	m := t.tinv.objModels[0]
	share := ""
	if half {
		share = ", 1/2"
	}
	if k == "" {
		k = "k"
	}
	// An opaque model owns no field, so its Mem term is true and the
	// quantifier is the identity and keyOf clauses alone.
	return fmt.Sprintf("acc(TreeOf_%[1]s(%[3]s)%[2]s) && "+
		"(forall %[4]s: Seq[Int] :: {obj(%[3]s, %[4]s)} has(%[3]s, %[4]s) ==> obj(%[3]s, %[4]s) != null && keyOf(%[3]s, obj(%[3]s, %[4]s)) == %[4]s) && "+
		"(forall %[4]s: Seq[Int] :: {obj(%[3]s, %[4]s)} has(%[3]s, %[4]s) ==> %[5]s)",
		m.suffix, share, loc, k, t.memTerm("obj("+loc+", "+k+")", share))
}

// objectsWritten reports whether method needs the objects tree whole.
func (t *translator) objectsWritten(method, name string) bool {
	return t.globalWrit[method][treeKey(name)]
}

// treeGlobalWritten reports whether anything assigns the tree global itself.
func (t *translator) treeGlobalWritten(name string) bool {
	for _, w := range t.globalWrit {
		if w[name] {
			return true
		}
	}
	return false
}

// markObjectWrites notes a write to a field of a T object: the objects
// tree is then needed whole, since that object may be one it holds.
func (t *translator) markObjectWrites(fd *gnolang.FuncDecl, method string) {
	if len(t.tinv.objModels) == 0 || len(t.tinv.objTrees) == 0 || fd.Body == nil {
		return
	}
	hit := map[*objModel]bool{}
	check := func(l gnolang.Expr) {
		if sel, ok := l.(*gnolang.SelectorExpr); ok {
			if m := t.objModelAt(t.ti.at(sel.X.GetSpan())); m != nil && m.local() {
				hit[m] = true
			}
		}
	}
	gnolang.Transcribe(fd, func(ns []gnolang.Node, ftyp gnolang.TransField, index int,
		n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
		if stage != gnolang.TRANS_ENTER {
			return n, gnolang.TRANS_CONTINUE
		}
		switch a := n.(type) {
		case *gnolang.AssignStmt:
			for _, l := range a.Lhs {
				check(l)
			}
		case *gnolang.IncDecStmt:
			check(a.X)
		default:
			unlisted(n, 0) // a write not seen: the method asks for less of the tree, and the write does not prove
		}
		return n, gnolang.TRANS_CONTINUE
	})
	if len(hit) == 0 {
		return
	}
	for name, m := range t.tinv.objTrees {
		if !hit[m] {
			continue
		}
		if t.globalWrite[method] == nil {
			t.globalWrite[method] = map[string]bool{}
		}
		if t.globalUse[method] == nil {
			t.globalUse[method] = map[string]bool{}
		}
		t.globalWrite[method][treeKey(name)], t.globalUse[method][name] = true, true
	}
}

// objectsLoc reports whether a havoc location is an objects tree's own.
func (t *translator) objectsLoc(loc string) bool {
	for n := range t.tinv.objTrees {
		if loc == globalLoc(n) && !t.treeGlobalWritten(n) {
			return true
		}
	}
	// A held object's field is under the quantifier: its k is bound there.
	if strings.HasPrefix(loc, "obj(") {
		return true
	}
	for _, m := range t.tinv.objModels {
		if strings.HasPrefix(loc, "TreeOf_"+m.suffix+"(") {
			return true
		}
	}
	return false
}

// heldParam is a *T an exported entry receives (receiver or parameter):
// proved both as an object the tree holds and as the caller's own, under a
// ghost Bool the call site supplies.
type heldParam struct {
	gno, viper, ghost, tree string
	model                   *objModel
	index                   int // in the Viper argument list
}

// heldParams lists fd's *T slots that need the case split, or none.
func (t *translator) heldParams(fd *gnolang.FuncDecl) []heldParam {
	if len(t.tinv.objModels) == 0 || fd == nil || !t.isEntryDecl(fd) {
		return nil
	}
	var out []heldParam
	off := 0
	if fd.IsMethod {
		off = 1
	}
	for _, m := range t.tinv.objModels {
		var trees []string
		for _, n := range t.globalNeed[t.declName(fd)] {
			if t.tinv.objTrees[n] == m {
				trees = append(trees, n)
			}
		}
		if len(trees) != 1 {
			continue
		}
		add := func(gno, viper string, index int) {
			out = append(out, heldParam{gno: gno, viper: viper, tree: trees[0], model: m, index: index})
		}
		if fd.IsMethod && t.recvModel(fd) == m {
			add(string(fd.Recv.Name), recvName(fd), 0)
		}
		for i, p := range fd.Type.Params {
			if t.paramModel(p) == m {
				name := string(p.Name)
				if name == "" || name == "_" {
					name = fmt.Sprintf("a%d", i)
				}
				add(string(p.Name), ident(name), off+i)
			}
		}
	}
	for i := range out {
		out[i].ghost = "held_" + out[i].viper
	}
	return out
}

// recvModel is the object model of a method's receiver, through a pointer.
func (t *translator) recvModel(fd *gnolang.FuncDecl) *objModel {
	if fd == nil || !fd.IsMethod {
		return nil
	}
	typ := t.ti.at(fd.Recv.Type.GetSpan())
	if _, ok := typ.(*types.Pointer); !ok {
		return nil // a value receiver is not a held slot
	}
	return t.objModelAt(typ)
}

// paramModel is the object model of a pointer parameter, or nil.
func (t *translator) paramModel(p gnolang.FieldTypeExpr) *objModel {
	typ := t.ti.at(p.Type.GetSpan())
	if _, ok := typ.(*types.Pointer); !ok {
		return nil
	}
	return t.objModelAt(typ)
}

// heldGhosts is the Viper parameters heldParams adds.
func (t *translator) heldGhosts(fd *gnolang.FuncDecl) []string {
	var out []string
	for _, h := range t.heldParams(fd) {
		out = append(out, h.ghost+": Bool")
	}
	return out
}

// heldNow is "the tree holds o", in Viper.
func heldNow(tree, o string) string {
	l := globalLoc(tree)
	return fmt.Sprintf("has(%s, keyOf(%s, %s)) && obj(%s, keyOf(%s, %s)) == %s", l, l, o, l, l, o, o)
}

// heldArgs is what a call site passes for the callee's ghost Bools: whether
// the tree holds each *T argument right now.
func (t *translator) heldArgs(name string, args []string) []string {
	fd := t.tinv.fdOf[name]
	var out []string
	for _, h := range t.heldParams(fd) {
		if h.index < len(args) {
			out = append(out, "("+heldNow(h.tree, args[h.index])+")")
		}
	}
	return out
}

// heldReceiver is the case split on each *T an exported entry receives.
// Held, it is the object under keyOf(tree, r). Not held, it is the
// caller's own (a fresh object, or one a Remove left behind) with its own
// fields, given back unless the entry stored it -- or nil, which owns
// nothing: a field access through it panics (ownNilGuard). An author
// granting acc(r.f) beside the tree's permission is refused.
func (t *translator) heldReceiver(fd *gnolang.FuncDecl, scope *specScope) []string {
	if len(t.tinv.objModels) == 0 || !t.isEntryDecl(fd) {
		return nil
	}
	method, who := t.declName(fd), gnoDisplayName(fd)
	author := strings.Join(t.annotationsAbove(fd.GetSpan().Pos.Line), "\n")
	var out []string
	for _, m := range t.tinv.objModels {
		var trees []string
		for _, n := range t.globalNeed[method] {
			if t.tinv.objTrees[n] == m {
				trees = append(trees, n)
			}
		}
		if len(trees) == 0 {
			continue
		}
		var ptrs []string
		if fd.IsMethod && t.recvModel(fd) == m {
			ptrs = append(ptrs, string(fd.Recv.Name))
		}
		for _, p := range fd.Type.Params {
			if t.paramModel(p) == m {
				ptrs = append(ptrs, string(p.Name))
			}
		}
		for _, p := range ptrs {
			if p != "" && regexp.MustCompile(`acc\(\s*`+regexp.QuoteMeta(p)+`\.`).MatchString(author) {
				t.errorf(fd.GetSpan(), "unsupported in %s: a permission to %s's fields beside the tree's, because it would let the prover assume %s is held under no key; a held *%s's permission comes from the tree", who, p, p, m.arg)
				return nil
			}
		}
		if len(ptrs) > 0 && len(trees) != 1 {
			t.errorf(fd.GetSpan(), "unsupported: the exported %s receiving a *%s, because it reaches more than one tree of *%s", who, m.arg, m.arg)
			return nil
		}
	}
	for _, h := range t.heldParams(fd) {
		mem := "(" + t.memTerm(h.viper, "") + ")"
		out = append(out,
			fmt.Sprintf("requires %s ==> %s", h.ghost, heldNow(h.tree, h.viper)),
			fmt.Sprintf("requires !%s && %s != null ==> %s", h.ghost, h.viper, mem),
			fmt.Sprintf("ensures  !%s && %s != null && !(%s) ==> %s", h.ghost, h.viper, heldNow(h.tree, h.viper), mem))
	}
	return out
}

// objectsHavoc follows a dynamic call in a function holding an objects
// tree: a stub that takes the carried term and the invariants naming only
// the tree, and gives them back about whatever state the callee left.
func (t *translator) objectsHavoc(call *gnolang.CallExpr, pre *[]string, indent string) {
	own := t.heldParams(t.tinv.fdOf[t.inMethod])
	for _, n := range t.globalNeed[t.inMethod] {
		m := t.tinv.objTrees[n]
		if m == nil {
			continue
		}
		// Half a share is the caller keeping the other half, and with it the
		// values a re-entry may have changed: refused, not forgotten halfway.
		half := !t.objectsWritten(t.inMethod, n)
		if half {
			span := gnolang.Span{}
			if call != nil {
				span = call.GetSpan()
			}
			t.errorf(span, "a call that may re-enter is unsupported in %s, which holds the tree %s of objects at half share: its caller would keep what the re-entry changed", t.inMethod, n)
			continue
		}
		// The entry's own *T objects may be stored, or not, by the re-entry:
		// whichever is not held after it is still the caller's.
		stub := "havoc_" + ident(n)
		var refs, args, ownReq, ownEns []string
		for i, h := range own {
			if h.model != m {
				continue
			}
			r := fmt.Sprintf("o%d", i)
			refs, args = append(refs, r+": Ref"), append(args, h.viper)
			mem := "(" + t.memTerm(r, "") + ")"
			ownReq = append(ownReq, fmt.Sprintf("  requires %s != null && !(%s) ==> %s", r, heldNow(n, r), mem))
			ownEns = append(ownEns, fmt.Sprintf("  ensures  %s != null && !(%s) ==> %s", r, heldNow(n, r), mem))
		}
		if len(own) > 0 {
			stub += fmt.Sprintf("_own%d", len(own))
		}
		if !t.declared[stub] {
			loc := globalLoc(n)
			term := "acc(" + loc + ", wildcard) && " + t.objectsTerm(loc, false, "")
			sc := &specScope{names: map[string]types.Type{}, pkg: t.ti.pkg}
			var req, ens []string
			for _, inv := range t.invariants {
				if !t.namesOnlyGlobal(inv, n) {
					continue
				}
				if out := t.packageClause("requires "+inv, sc, nil); strings.TrimSpace(out) != "" {
					req = append(req, "  "+out)
					ens = append(ens, "  ensures "+strings.TrimPrefix(out, "requires "))
				}
			}
			t.extern[stub] = "// a call through an interface may re-enter: the tree " + n + " and its objects may now\n" +
				"// be anything an exported function leaves, so its invariants alone survive\nmethod " + stub + "(" + strings.Join(refs, ", ") + ")\n" +
				"  requires " + term + "\n" + strings.Join(append(req, ""), "\n") + strings.Join(append(ownReq, ""), "\n") +
				"  ensures  " + term + "\n" + strings.Join(append(ens, ""), "\n") + strings.Join(append(ownEns, ""), "\n")
			t.externOrder = append(t.externOrder, stub)
			t.declared[stub], t.results[stub] = true, 0
		}
		*pre = append(*pre, indent+stub+"("+strings.Join(args, ", ")+")")
	}
}

// namesOnlyGlobal reports whether the only package variable a clause
// names is name.
func (t *translator) namesOnlyGlobal(clause, name string) bool {
	p := readPromise(clause)
	if t.ti == nil || t.ti.pkg == nil || !p.names[name] {
		return false
	}
	for g := range p.names {
		if _, ok := t.ti.pkg.Scope().Lookup(g).(*types.Var); ok && g != name {
			return false
		}
	}
	return true
}

// noteBound picks the carried term's quantifier variable for a function
// that names k itself: Viper refuses a bound k beside a parameter k.
func (t *translator) noteBound(fd *gnolang.FuncDecl, method string) {
	if len(t.tinv.objModels) == 0 {
		return
	}
	if t.tinv.boundOf == nil {
		t.tinv.boundOf = map[string]string{}
	}
	gnolang.Transcribe(fd, func(ns []gnolang.Node, ftyp gnolang.TransField, index int,
		n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
		if x, ok := n.(*gnolang.NameExpr); ok && x.Name == "k" {
			t.tinv.boundOf[method] = "k_obj"
		}
		return n, gnolang.TRANS_CONTINUE
	})
	if fd.IsMethod && fd.Recv.Name == "k" {
		t.tinv.boundOf[method] = "k_obj"
	}
	for _, p := range append(append(gnolang.FieldTypeExprs{}, fd.Type.Params...), fd.Type.Results...) {
		if p.Name == "k" {
			t.tinv.boundOf[method] = "k_obj"
		}
	}
}

// ownObjectLoc reports whether loc is a field of one of method's own *T
// slots: the objects stub (havoc_<tree>_own) forgets those, store or not.
func (t *translator) ownObjectLoc(method, loc string) bool {
	for _, h := range t.heldParams(t.tinv.fdOf[method]) {
		if strings.HasPrefix(loc, h.viper+".") {
			return true
		}
	}
	return false
}

// renameBoundK renames an invariant's bound k where the entry has a
// parameter, receiver or result k: Viper refuses the two side by side.
func (t *translator) renameBoundK(clause string, fd *gnolang.FuncDecl) string {
	if !readPromise(clause).bound["k"] {
		return clause
	}
	taken := fd.IsMethod && fd.Recv.Name == "k"
	for _, p := range append(append(gnolang.FieldTypeExprs{}, fd.Type.Params...), fd.Type.Results...) {
		taken = taken || p.Name == "k"
	}
	if !taken {
		return clause
	}
	fresh := "k_obj"
	for p := readPromise(clause); p.names[fresh] || p.bound[fresh] || t.ti.pkg.Scope().Lookup(fresh) != nil; {
		fresh += "b"
	}
	return renameBare(clause, "k", fresh)
}

// ---------- the base case ----------

// predAccs is a bodied predicate's formals and the acc terms of its body.
type predAccs struct {
	formals, accs []string
	quantified    bool
	body          string
}

var rePredSig = regexp.MustCompile(`(?m)^predicate (\w+)\(([^)]*)\)`)

// notePreds records the predicates a ghost declaration's output declares.
func (t *translator) notePreds(vpr string) {
	bodies, texts := predicateBodies(vpr), predicateBodyText(vpr)
	for _, m := range rePredSig.FindAllStringSubmatch(vpr, -1) {
		t.preds[m[1]] = true
		accs, ok := bodies[m[1]]
		if !ok {
			continue
		}
		var formals []string
		for _, p := range splitTopLevel(m[2]) {
			if n, _, ok := strings.Cut(strings.TrimSpace(p), ":"); ok {
				formals = append(formals, strings.TrimSpace(n))
			}
		}
		t.predAcc[m[1]] = predAccs{formals: formals, accs: accs, quantified: strings.Contains(vpr, "forall"), body: texts[m[1]]}
	}
}

// genesisGuards asserts that init holds none of what inhaling the
// predicate term v grants, transitively: an overlap would push a
// permission past one, and init's other obligations would hold vacuously.
func (t *translator) genesisGuards(v string, seen map[string]bool) ([]string, bool) {
	loc, q := accLocation(v), "write"
	if strings.HasPrefix(v, "acc(") {
		if inner := strings.TrimSuffix(strings.TrimPrefix(v, "acc("), ")"); inner != loc {
			q = strings.TrimSpace(inner[len(loc)+1:])
		}
	} else {
		loc = v
	}
	out := []string{fmt.Sprintf("perm(%s) + %s <= write", loc, q)}
	if q == "wildcard" {
		out = []string{fmt.Sprintf("perm(%s) < write", loc)}
	}
	m := reGenesisPred.FindStringSubmatch(loc)
	if m == nil || !strings.HasSuffix(loc, ")") {
		return out, true
	}
	pa, bodied := t.predAcc[m[1]]
	if !bodied || seen[loc] {
		return out, true
	}
	seen[loc] = true
	args := splitTopLevel(loc[len(m[1])+1 : len(loc)-1])
	if pa.quantified || len(args) != len(pa.formals) {
		return nil, false
	}
	sub := map[string]string{}
	var alts []string
	for i, f := range pa.formals {
		sub[f] = strings.TrimSpace(args[i])
		alts = append(alts, regexp.QuoteMeta(f))
	}
	re := regexp.MustCompile(`\b(` + strings.Join(alts, "|") + `)\b`)
	for _, a := range pa.accs {
		inner, ok := t.genesisGuards(re.ReplaceAllStringFunc(a, func(w string) string { return sub[w] }), seen)
		if !ok {
			return nil, false
		}
		out = append(out, inner...)
	}
	return out, true
}

// genesisClauses is what the init ending package initialization owes: each
// invariant on exit. A conjunct that is a predicate instance is inhaled at
// the end of the body instead (returned), and named on PREMISES.
func (t *translator) genesisClauses(fd *gnolang.FuncDecl, scope *specScope, contract []string) ([]string, []string, []string) {
	var genesis, head []string
	trees, _ := fd.GetAttribute(genesisTreesAttr).([]string)
	for _, n := range trees {
		if t.tinv.objTrees[n] == nil {
			continue
		}
		loc := globalLoc(n)
		head = append(head, fmt.Sprintf("(forall k: Seq[Int] :: {has(%s, k)} !has(%s, k)) && size(%s) == 0", loc, loc, loc))
		// oracle/avl_objects runs it; without that test it would be untested.
		p := fmt.Sprintf("%s: %s starts empty (a zero or new avl.Tree holds no key)", t.pkg, n)
		if strings.Contains(oracleSrc, "func TestZeroAndNewTreeEmpty(") {
			t.oracleChecked = append(t.oracleChecked, p)
		} else {
			t.premises = append(t.premises, p)
		}
	}
	for _, inv := range t.invariants {
		inv := t.renameBoundK(inv, fd)
		out := t.packageClause("ensures "+inv, scope, fd)
		if strings.TrimSpace(out) == "" {
			t.errorf(fd.GetSpan(), "unsupported in init: the invariant `%s`, owed when package initialization ends, because it does not translate there", inv)
			continue
		}
		contract = append(contract, out)
		for _, c := range invConjuncts(inv) {
			v := strings.TrimSpace(t.packageClause("requires "+c, scope, fd))
			v = strings.TrimSpace(strings.TrimPrefix(v, "requires"))
			if !t.predInstance(v) || t.initFolds(fd, c) {
				continue
			}
			// On a global init assigns from a call whose contract grants it
			// (bptree.NewBPTree32): init owes it, as the state part.
			if assigned, _ := fd.GetAttribute(genesisAssignedAttr).([]string); slices.ContainsFunc(assigned, func(a string) bool {
				return strings.Contains(v, "("+globalLoc(a)+")")
			}) {
				continue
			}
			// On a zero foreign value: a premise about how it starts, so it is
			// granted before init's body, which may already use it.
			names := func(z, text string) bool { return reWord(globalLoc(z)).MatchString(text) }
			if zeros, _ := fd.GetAttribute(genesisZerosAttr).([]string); slices.ContainsFunc(zeros, func(z string) bool {
				return names(z, v) || strings.Contains(v, "("+globalLoc(z)+")")
			}) {
				if slices.ContainsFunc(zeros, func(z string) bool {
					return names(z, v) && slices.ContainsFunc(head, func(h string) bool { return !strings.HasPrefix(h, "(forall ") && names(z, h) })
				}) {
					t.errorf(fd.GetSpan(), "unsupported in init: a second ticket for the same starting value, in the invariant conjunct `%s`: the two together may be more than there is", c)
					continue
				}
				head = append(head, v)
				p := fmt.Sprintf("%s: invariant conjunct %s assumed at genesis, on the zero value init starts from", t.pkg, resugar(c))
				// Tested when the shipped module's oracle runs its zero value (`// zero value: P`).
				if pm := reGenesisPred.FindStringSubmatch(v); pm != nil && t.shippedPreds[pm[1]] && strings.Contains(oracleSrc, "// zero value: "+pm[1]+"\n") {
					t.oracleChecked = append(t.oracleChecked, p)
				} else {
					if !slices.Contains(t.premises, p) {
						t.premises = append(t.premises, p)
					}
					if pm := reGenesisPred.FindStringSubmatch(v); pm != nil && t.shippedPreds[pm[1]] {
						if t.shippedPremises == nil {
							t.shippedPremises = map[string]bool{}
						}
						t.shippedPremises[p] = true
					}
				}
				continue
			}
			guards, ok := t.genesisGuards(v, map[string]bool{})
			if !ok {
				t.errorf(fd.GetSpan(), "unsupported in init: assuming the invariant conjunct `%s` at genesis, because its predicate's body quantifies, so what it grants cannot be checked against what init holds", c)
				continue
			}
			genesis = append(genesis, "// a genesis premise grants nothing init already holds")
			for _, g := range guards {
				genesis = append(genesis, "assert "+g)
			}
			genesis = append(genesis, "inhale "+v)
			p := fmt.Sprintf("%s: invariant conjunct %s assumed at genesis (nothing establishes it)", t.pkg, resugar(c))
			if !slices.Contains(t.premises, p) {
				t.premises = append(t.premises, p)
			}
			if pm := reGenesisPred.FindStringSubmatch(v); pm != nil && t.shippedPreds[pm[1]] {
				if t.shippedPremises == nil {
					t.shippedPremises = map[string]bool{}
				}
				t.shippedPremises[p] = true
			}
		}
	}
	return contract, head, genesis
}

// initFolds: fd's body folds conjunct c in a ghost statement, so init owes
// it like the state part rather than assuming it.
func (t *translator) initFolds(fd *gnolang.FuncDecl, c string) bool {
	sp := fd.GetSpan()
	want := noBlank(c)
	for i := sp.Pos.Line; i < sp.End.Line && i < len(t.lines); i++ {
		rest, ok := strings.CutPrefix(strings.TrimSpace(t.lines[i]), "// @")
		if !ok {
			continue
		}
		f, ok := strings.CutPrefix(strings.TrimSpace(rest), "fold ")
		if ok && noBlank(f) == want {
			return true
		}
	}
	return false
}

// initRecord captures one emitted init method when a package declares multiple
// init() functions so emitMultiInitGenesis can compose them sequentially to
// verify package-level invariants from genesis.
type initRecord struct {
	fd    *gnolang.FuncDecl
	name  string
	lines []string
	ti    *typeIndex
	vpr   string
}

// emitMultiInitGenesis emits a combined `init_genesis` method that starts from
// Go/Gno zero values for package globals, executes every package init() body
// in file/declaration order, and checks every package-level invariant on exit.
func (t *translator) emitMultiInitGenesis(files []*gnolang.FileNode) {
	if len(t.multiInits) < 2 || len(t.invariants) == 0 {
		return
	}
	neededSet := map[string]bool{}
	for _, g := range t.invariantGlobals() {
		neededSet[g] = true
	}
	for _, rec := range t.multiInits {
		for _, g := range t.globalNeed[rec.name] {
			neededSet[g] = true
		}
	}
	var needed []string
	for _, g := range t.globalOrder {
		if neededSet[g] {
			needed = append(needed, g)
		}
	}
	// Track globals with explicit non-zero var initializers: those start
	// unknown (neither guessed nor overwritten with zero), while globals with
	// no initializer start at their exact Go/Gno zero value.
	hasExplicitInit := map[string]bool{}
	for _, fn := range files {
		for _, d := range fn.Decls {
			vd, ok := d.(*gnolang.ValueDecl)
			if !ok || vd.Const || len(vd.Values) == 0 {
				continue
			}
			for _, ne := range vd.NameExprs {
				hasExplicitInit[string(ne.Name)] = true
			}
		}
	}

	last := t.multiInits[len(t.multiInits)-1]
	t.lines, t.ti = last.lines, last.ti
	var pkg *types.Package
	if last.ti != nil {
		pkg = last.ti.pkg
	}
	scope := &specScope{names: map[string]types.Type{}, pkg: pkg}

	var contract []string
	var reqTerms []string
	for _, g := range needed {
		loc := globalLoc(g)
		reqTerms = append(reqTerms, "acc("+loc+")")
		if t.slotGlobals[g] != "" {
			reqTerms = append(reqTerms, fmt.Sprintf("(%s != null ==> ClosureEnv(%s))", loc, loc))
		}
		if t.globalMap[g] && t.ti != nil && t.ti.pkg != nil {
			if v, ok := t.ti.pkg.Scope().Lookup(g).(*types.Var); ok {
				if f := t.mapField(v.Type()); f != "" {
					reqTerms = append(reqTerms, fmt.Sprintf("(%s != null ==> acc(%s.%s))", loc, loc, f))
				}
			}
		}
	}
	if len(reqTerms) > 0 {
		all := strings.Join(reqTerms, " && ")
		contract = append(contract, "requires "+all, "ensures "+all)
	}
	var genesisHead, genesis []string
	contract, genesisHead, genesis = t.genesisClauses(last.fd, scope, contract)

	fmt.Fprintf(t.out, "\n// Combined package genesis: zero-initialized globals followed by %d init() functions in order.\n", len(t.multiInits))
	t.out.WriteString("method init_genesis()\n")
	for _, spec := range orderContract(t.addTreeFieldReads(contract)) {
		fmt.Fprintf(t.out, "  %s\n", spec)
	}
	t.out.WriteString("{\n")
	quiet := len(files) > 0 && files[0].HasAttribute(genesisQuietAttr)
	for _, g := range needed {
		if quiet && !hasExplicitInit[g] {
			z := ""
			if t.ti != nil && t.ti.pkg != nil {
				if obj, ok := t.ti.pkg.Scope().Lookup(g).(*types.Var); ok {
					z = t.zeroOfType(obj.Type())
				}
			}
			if z == "" {
				z = zeroValue(t.globals[g])
			}
			fmt.Fprintf(t.out, "  %s := %s\n", globalLoc(g), z)
		}
	}
	for _, gh := range genesisHead {
		fmt.Fprintf(t.out, "  inhale %s\n", gh)
	}
	for idx, rec := range t.multiInits {
		params, bodyLines, ok := extractInitMethodBody(rec.vpr)
		if !ok {
			t.errorf(rec.fd.GetSpan(), "unsupported in init: could not compose multi-init body for %s", rec.name)
			return
		}
		suffix := fmt.Sprintf("_init_%d", idx+1)
		rParams, rBody := alphaRenameInitBlock(params, bodyLines, suffix)
		fmt.Fprintf(t.out, "  // %s\n  {\n", rec.name)
		for _, p := range rParams {
			fmt.Fprintf(t.out, "    var %s\n", p)
		}
		for _, bl := range rBody {
			fmt.Fprintf(t.out, "  %s\n", bl)
		}
		t.out.WriteString("  }\n")
	}
	for _, g := range genesis {
		fmt.Fprintf(t.out, "  %s\n", g)
	}
	t.out.WriteString("}\n")
	t.emitted = append(t.emitted, "init_genesis")
	t.gnoNames["init_genesis"] = "init (genesis)"
}

// alphaRenameInitBlock suffixes every local variable, parameter, and label
// declared inside one composed init() body so multiple init() functions using
// the same local names (e.g. `x := 1` in two init()s) never collide inside
// Viper's method-wide namespace in init_genesis.
func alphaRenameInitBlock(params, bodyLines []string, suffix string) ([]string, []string) {
	renames := map[string]string{"ret_end": "ret_end" + suffix}
	for _, p := range params {
		if name, _, ok := strings.Cut(p, ":"); ok {
			n := strings.TrimSpace(name)
			if n != "" {
				renames[n] = n + suffix
			}
		}
	}
	reVar := regexp.MustCompile(`^\s*var\s+([A-Za-z_$][\w$]*)\s*:`)
	reLbl := regexp.MustCompile(`^\s*label\s+([A-Za-z_$][\w$]*)\b`)
	for _, bl := range bodyLines {
		if m := reVar.FindStringSubmatch(bl); m != nil {
			renames[m[1]] = m[1] + suffix
		} else if m := reLbl.FindStringSubmatch(bl); m != nil {
			renames[m[1]] = m[1] + suffix
		}
	}
	renameLine := func(line string) string {
		code := line
		comment := ""
		if ci := strings.Index(line, "//"); ci >= 0 {
			code, comment = line[:ci], line[ci:]
		}
		var b strings.Builder
		isWord := func(c byte) bool {
			return c == '_' || c == '$' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
		}
		for i := 0; i < len(code); {
			if isWord(code[i]) && (code[i] < '0' || code[i] > '9') {
				j := i + 1
				for j < len(code) && isWord(code[j]) {
					j++
				}
				w := code[i:j]
				prevDot := i > 0 && code[i-1] == '.'
				nextParen := j < len(code) && code[j] == '('
				if !prevDot && !nextParen {
					if repl, ok := renames[w]; ok {
						b.WriteString(repl)
						i = j
						continue
					}
				}
				b.WriteString(w)
				i = j
				continue
			}
			b.WriteByte(code[i])
			i++
		}
		b.WriteString(comment)
		return b.String()
	}
	outParams := make([]string, len(params))
	for i, p := range params {
		if name, rest, ok := strings.Cut(p, ":"); ok {
			n := strings.TrimSpace(name)
			if repl, hit := renames[n]; hit {
				outParams[i] = repl + ":" + rest
				continue
			}
		}
		outParams[i] = p
	}
	outBody := make([]string, len(bodyLines))
	for i, bl := range bodyLines {
		outBody[i] = renameLine(bl)
	}
	return outParams, outBody
}

// extractInitMethodBody extracts the parameter declarations ("name: Type") and
// body lines of a translated init Viper method.
func extractInitMethodBody(vpr string) (params []string, body []string, ok bool) {
	lines := strings.Split(vpr, "\n")
	methodIdx := -1
	for i, l := range lines {
		if strings.HasPrefix(l, "method ") {
			methodIdx = i
			break
		}
	}
	if methodIdx < 0 {
		return nil, nil, false
	}
	head := lines[methodIdx]
	openP := strings.IndexByte(head, '(')
	closeP := strings.IndexByte(head, ')')
	if openP < 0 || closeP < openP {
		return nil, nil, false
	}
	if raw := strings.TrimSpace(head[openP+1 : closeP]); raw != "" {
		for _, part := range strings.Split(raw, ",") {
			if p := strings.TrimSpace(part); p != "" {
				params = append(params, p)
			}
		}
	}
	openB, closeB := -1, -1
	for i := methodIdx + 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "{" {
			openB = i
			break
		}
	}
	for i := len(lines) - 1; i > openB; i-- {
		if strings.TrimSpace(lines[i]) == "}" {
			closeB = i
			break
		}
	}
	if openB < 0 || closeB <= openB {
		return nil, nil, false
	}
	return params, lines[openB+1 : closeB], true
}

var reGenesisPred = regexp.MustCompile(`^(?:acc\()?([A-Za-z_]\w*)\(`)

// predInstance: v (Viper) is one predicate instance, alone or under acc.
func (t *translator) predInstance(v string) bool {
	m := reGenesisPred.FindStringSubmatch(v)
	if m == nil || !t.preds[m[1]] {
		return false
	}
	return len(invConjuncts(v)) == 1 && balancedTail(v)
}

// balancedTail: the instance's closing paren ends v, so `P(x) == y` is not one.
func balancedTail(v string) bool {
	depth := 0
	for i := 0; i < len(v); i++ {
		switch v[i] {
		case '(':
			depth++
		case ')':
			if depth--; depth == 0 {
				return i == len(v)-1
			}
		}
	}
	return false
}

// invConjuncts splits inv at its top-level &&, or keeps it whole when an
// operator binding looser than && (||, ==>, ?:, a binder) is at top level.
func invConjuncts(inv string) []string {
	var out []string
	depth, last := 0, 0
	for i := 0; i < len(inv); i++ {
		switch c := inv[i]; {
		case c == '(' || c == '[' || c == '{':
			depth++
		case c == ')' || c == ']' || c == '}':
			depth--
		case c == '"' || c == '`':
			if j := strings.IndexByte(inv[i+1:], c); j >= 0 {
				i += j + 1
			}
		case depth > 0:
		case strings.HasPrefix(inv[i:], "&&"):
			out = append(out, strings.TrimSpace(inv[last:i]))
			last, i = i+2, i+1
		case strings.HasPrefix(inv[i:], "||"), strings.HasPrefix(inv[i:], "==>"),
			strings.HasPrefix(inv[i:], "::"), c == '?', strings.HasPrefix(inv[i:], "for each "),
			strings.HasPrefix(inv[i:], "let "):
			return []string{strings.TrimSpace(inv)}
		}
	}
	return append(out, strings.TrimSpace(inv[last:]))
}

// resugar writes a desugared acc conjunct as its author does: owns or reads.
func resugar(c string) string {
	if !strings.HasPrefix(c, "acc(") || closeParen(c, 4) != len(c) {
		return c
	}
	inner := c[4 : len(c)-1]
	if loc := accLocation(c); loc != inner {
		if strings.TrimSpace(inner[len(loc)+1:]) == "1/2" {
			return "reads(" + loc + ")"
		}
		return c
	}
	return "owns(" + inner + ")"
}

// isBasicValue says whether typ's underlying type is a basic one (address,
// string, an integer): a value with no location of its own.
func isBasicValue(typ types.Type) bool {
	_, ok := typ.Underlying().(*types.Basic)
	return ok
}
