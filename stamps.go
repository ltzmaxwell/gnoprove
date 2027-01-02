package main

// Ownership (gnoprove-realms.md §1): a heap-independent stamp rlm(o), fixed at
// allocation to ctx (1 in /r/V code, pctx() in /p/ code); a write asserts
// rlm(o) == ctx in /r/ code and cuts the path in /p/. No package path: no model.

import (
	"fmt"
	"go/ast"
	"go/types"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
)

// noStamps drops the post-allocation stamps (hidden -no-stamps): the mutant
// a fixture must fail under, so the stamp is shown to carry the proof.
var noStamps bool

// writeCheckMsg is the VM's panic at a write the check refuses; mapBack
// names it beside the backend's line.
const writeCheckMsg = "cannot directly modify readonly tainted object"

// crossCheckMsg is the VM's panic at a stale cross(r) (T120); mapBack names
// it beside the backend's line.
const crossCheckMsg = "r must be the topmost crossing frame's cur"

// realmPathOf is the package path of the file at path, "" when unknown. What
// packagePath cannot say is refused before anything is translated.
func realmPathOf(path string, src []byte) string {
	home, _ := packagePath([]string{path}, []string{string(src)})
	return home
}

// ownPath is the package path of the file being translated, or "".
func (t *translator) ownPath() string {
	if t.ti == nil {
		return ""
	}
	return t.ti.realm
}

// stampMode is "r" in realm code, "p" in other code whose path is known,
// "" when the path is unknown (the model is off).
func (t *translator) stampMode() string {
	switch p := t.ownPath(); {
	case p == "":
		return ""
	case isRealmPath(p):
		return "r"
	default:
		return "p"
	}
}

// rlmTag numbers a realm for the stamp: the own package is 1, others as met.
func (t *translator) rlmTag(path string) int {
	if path == t.ownPath() {
		return 1
	}
	if t.rlmTags == nil {
		t.rlmTags = map[string]int{}
	}
	if n, ok := t.rlmTags[path]; ok {
		return n
	}
	n := len(t.rlmTags) + 2
	t.rlmTags[path] = n
	return n
}

// ctxExpr is the storage context of the code being translated.
func (t *translator) ctxExpr() string {
	t.declareRlm()
	if t.stampMode() == "r" {
		return "1"
	}
	return "pctx()"
}

// declareRlm emits the stamp's declarations once, where first used.
func (t *translator) declareRlm() {
	if t.helpers["rlm"] != "" {
		return
	}
	text := "\n// rlm(o): the realm o was allocated under (gnoprove-realms.md §1); 1 is " + t.ownPath() + ".\n" +
		"function rlm(o: Ref): Int\n"
	if t.stampMode() == "p" {
		text += "// pctx(): the abstract storage context /p/ code runs under.\nfunction pctx(): Int\n"
	}
	t.helpers["rlm"] = text
	t.helperOrder = append(t.helperOrder, "rlm")
}

// realmFrameMethod names the realm methods the frame model reads itself, so
// they are pure expressions with no effect to keep at a println argument.
var realmFrameMethod = map[string]bool{
	"IsCurrent": true, "Sub": true, "Previous": true, "PkgPath": true,
	"Address": true, "IsUser": true, "IsUserCall": true, "IsUserRun": true,
	"IsCode": true,
}

// runtimeUnsafePkg reports whether the package name pkg is the VM's
// chain/runtime/unsafe, whose frame stubs the frame model reads itself.
func (t *translator) runtimeUnsafePkg(pkg string) bool {
	if t.ti == nil || t.ti.pkg == nil {
		return false
	}
	imp := t.ti.fileImports[pkg]
	return imp != nil && imp.Path() == unsafePath
}

// unsafeFrameCall reports whether call is one of the frame model's own stack
// reads -- unsafe.CurrentRealm(), unsafe.PreviousRealm() or
// unsafe.OriginCaller() -- and which one. They are pure even when the type
// index cannot resolve the stdlib (a corpus under /tmp has no GNOROOT).
func (t *translator) unsafeFrameCall(call *gnolang.CallExpr) (string, bool) {
	fn, ok := call.Func.(*gnolang.SelectorExpr)
	if !ok {
		return "", false
	}
	pkg, ok := fn.X.(*gnolang.NameExpr)
	if !ok || !t.runtimeUnsafePkg(string(pkg.Name)) {
		return "", false
	}
	switch string(fn.Sel) {
	case "CurrentRealm", "PreviousRealm", "OriginCaller":
		return string(fn.Sel), true
	}
	return "", false
}

// unsafeRealmCall reports whether x is unsafe.CurrentRealm() or
// unsafe.PreviousRealm(): a stack-walk whose result is a realm value. The
// frame model reads it as a Ref, so the methods called on the result are
// frame relations, not declarations to name (T122 round 2).
func (t *translator) unsafeRealmCall(x gnolang.Expr) bool {
	call, ok := x.(*gnolang.CallExpr)
	if !ok {
		return false
	}
	name, ok := t.unsafeFrameCall(call)
	return ok && name != "OriginCaller"
}

// declareFrameOf emits the frame identity function once, where first used.
func (t *translator) declareFrameOf() {
	t.declareFrameDomain()
}

// declareFrameHelp emits the uninterpreted frame relations once each, where
// first used. They are the frame model's reading of the realm methods shipped
// as `assume pure func` (gnoprove-realms.md §2).
func (t *translator) declareFrameHelp(name string) {
	if t.helpers[name] != "" {
		return
	}
	// The relations the classification axioms quantify over live in one
	// Viper domain: an axiom may only name functions of its own domain.
	if name == "framePrev" || name == "frameRealmPath" || name == "frameIsUser" || name == "frameIsUserCall" ||
		name == "frameIsUserRun" || name == "frameIsCode" {
		t.declareFrameDomain()
		return
	}
	text := map[string]string{
		"frameCurrent":   "\n// frameCurrent(f): the realm minted for the crossing frame f.\nfunction frameCurrent(f: Int): Ref\n",
		"frameOrigin":    "\n// frameOrigin(f): the user realm at the root of the frame f's call chain.\nfunction frameOrigin(f: Int): Ref\n",
		"frameRealmAddr": "\n// frameRealmAddr(r): the address the realm value r presents to the caller.\nfunction frameRealmAddr(r: Ref): Seq[Int]\n",
		"anotherRef":     "\n// anotherRef(r): nothing is known of it, not even that it differs from r.\nfunction anotherRef(r: Ref): Ref\n",
		"frameIsSub":     "\n// frameIsSub(r): true when r is a synthesized sub-realm produced by cur.Sub(...).\nfunction frameIsSub(r: Ref): Bool\n",
	}[name]
	t.helpers[name] = text
	t.helperOrder = append(t.helperOrder, name)
}

// declareFrameDomain emits the frame model's relations and the shipped
// std/realm classification once, as one Viper domain: an axiom at top level
// does not parse, and a domain axiom may only name domain functions (T122).
func (t *translator) declareFrameDomain() {
	if t.helpers["frameDomain"] != "" {
		return
	}
	t.helpers["frameDomain"] = `
// The frame model's relations and the shipped std/realm classification
// (gnoprove-realms.md §2). framePrev, frameRealmPath and frameOf live here because the
// axioms below quantify over them, and a Viper axiom may only name functions
// of its own domain.
domain RealmClass {
  function frameOf(r: Ref): Int
  function framePrev(f: Int): Ref
  function frameRealmPath(r: Ref): Seq[Int]

  function frameIsUserCall(r: Ref): Bool
  function frameIsUserRun(r: Ref): Bool
  function frameIsCode(r: Ref): Bool
  function frameIsUser(r: Ref): Bool

  axiom frameIsUserCallPath { forall r: Ref :: frameIsUserCall(r) == (frameRealmPath(r) == Seq[Int]()) }
  axiom frameIsCodePath { forall r: Ref :: frameIsCode(r) == (frameRealmPath(r) != Seq[Int]()) }
  axiom frameIsUserDef { forall r: Ref :: frameIsUser(r) == (frameIsUserCall(r) || frameIsUserRun(r)) }
}
`
	t.helperOrder = append(t.helperOrder, "frameDomain")
}

// topParamName picks a fresh Viper name for the current function's frame id,
// avoiding every parameter and local already in scope.
func (t *translator) topParamName() string {
	name := "top"
	for i := 0; ; i++ {
		if !t.locals[name] {
			if _, ok := t.types[name]; !ok {
				return name
			}
		}
		name = fmt.Sprintf("top%d", i+1)
	}
}

// rlmTagNote lists the tags given to other realms, for the reader.
func (t *translator) rlmTagNote() string {
	if len(t.rlmTags) == 0 {
		return ""
	}
	var ps []string
	for p, n := range t.rlmTags {
		ps = append(ps, fmt.Sprintf("%d = %s", n, p))
	}
	sort.Strings(ps)
	return "// realm tags: " + strings.Join(ps, ", ") + "\n"
}

// subValueRealm reports whether the sub-value relation is worth emitting: only
// where the file declares rlm. A realm-less file has every value in the
// caller's realm, so the relation is vacuous.
func (t *translator) subValueRealm() bool {
	return t.stampMode() == "r" || t.helpers["rlm"] != ""
}

// stamp is the post-allocation fact for a fresh object, or nothing when the
// model is off.
func (t *translator) stamp(obj, indent string) []string {
	if t.stampMode() == "" || noStamps {
		return nil
	}
	return []string{fmt.Sprintf("%sinhale rlm(%s) == %s", indent, obj, t.ctxExpr())}
}

// isRealmValueType reports whether typ is Gno's realm type: such a value is
// tied to the call frame it came from, so the VM will not persist it.
func isRealmValueType(typ types.Type) bool {
	n, ok := types.Unalias(nonNilRaw(typ)).(*types.Named)
	if !ok {
		return false
	}
	obj := n.Obj()
	return obj != nil && obj.Name() == "realm" && obj.Pkg() != nil && obj.Pkg().Path() == gnoBuiltinsPkg
}

// isParamName reports whether name is a parameter or receiver of the function
// currently being translated.
func (t *translator) isParamName(name string) bool {
	if t.curFD == nil || name == "" || name == "_" {
		return false
	}
	if t.curFD.IsMethod && string(t.curFD.Recv.Name) == name {
		return true
	}
	for _, p := range t.curFD.Type.Params {
		if string(p.Name) == name {
			return true
		}
	}
	return false
}

// noteGlobalAlias records when a local receives a reference/pointer/slice/map
// aliasing package-level state or caller/external storage.
func (t *translator) noteGlobalAlias(lhs, rhs gnolang.Expr) {
	if lhs == nil || rhs == nil {
		return
	}
	n, ok := lhs.(*gnolang.NameExpr)
	if !ok || n.Name == "_" {
		return
	}
	if _, isRef := rhs.(*gnolang.RefExpr); !isRef && t.ti != nil {
		ty := t.ti.at(lhs.GetSpan())
		if ty == nil {
			ty = t.ti.at(rhs.GetSpan())
		}
		if ty != nil && !reachesHeap(ty, map[types.Type]bool{}) {
			return
		}
	}
	if t.exprAliasesGlobal(rhs) {
		if t.globalAlias == nil {
			t.globalAlias = map[string]bool{}
		}
		t.globalAlias[string(n.Name)] = true
	}
	if t.persistsRef(rhs) {
		if t.persistRefAlias == nil {
			t.persistRefAlias = map[string]bool{}
		}
		t.persistRefAlias[string(n.Name)] = true
	}
}

// exprAliasesGlobal reports whether expression e directly denotes or aliases
// package-level storage (directly, via local alias, or via points-to).
func (t *translator) exprAliasesGlobal(e gnolang.Expr) bool {
	if e == nil {
		return false
	}
	switch x := e.(type) {
	case *gnolang.NameExpr:
		if x.Name == "_" {
			return false
		}
		name := string(x.Name)
		if !t.locals[name] && t.ti != nil && t.ti.isGlobal(x.GetSpan()) {
			return true
		}
		if t.refAlias[name] != "" || len(t.refAliasGlobal[name]) > 0 || t.globalAlias[name] {
			return true
		}
		if t.pt != nil && t.inMethod != "" {
			for _, cell := range []string{"fn:" + t.inMethod + ":" + name, "fx:" + t.inMethod + ":" + name} {
				for o := range t.pt.pts[cell] {
					if strings.HasPrefix(o, "gv:") || strings.HasPrefix(o, "ref:var:") {
						return true
					}
				}
			}
		}
		return false
	case *gnolang.RefExpr:
		return t.exprAliasesGlobal(x.X)
	case *gnolang.SelectorExpr:
		if t.ti != nil && t.ti.isPackage(x.X.GetSpan()) {
			return true
		}
		return t.exprAliasesGlobal(x.X)
	case *gnolang.IndexExpr:
		return t.exprAliasesGlobal(x.X)
	case *gnolang.SliceExpr:
		return t.exprAliasesGlobal(x.X)
	case *gnolang.StarExpr:
		return t.exprAliasesGlobal(x.X)
	case *gnolang.TypeAssertExpr:
		return t.exprAliasesGlobal(x.X)
	case *gnolang.CallExpr:
		if t.ti != nil && t.ti.denotesType(x.Func.GetSpan()) && len(x.Args) == 1 {
			return t.exprAliasesGlobal(x.Args[0])
		}
		if t.ti.builtin(x.Func) == "append" && len(x.Args) > 0 {
			return t.exprAliasesGlobal(x.Args[0])
		}
		if len(t.fnRetGlobals) > 0 {
			var callee string
			switch fn := x.Func.(type) {
			case *gnolang.NameExpr:
				callee = ident(string(fn.Name))
			case *gnolang.SelectorExpr:
				callee = t.methodCallee(fn)
			default:
				return true // what a function value gives back may be a package variable's
			}
			if len(t.fnRetGlobals[callee]) > 0 {
				return true
			}
		}
	case *gnolang.CompositeLitExpr:
		return t.holdsIn(x, t.exprAliasesGlobal)
	case *gnolang.FuncLitExpr:
		// no storage of its own: what it reaches is written in its own body
	default:
		unlisted(x, kValue) // the rest makes a number, a string or a bool
	}
	return false
}

// holdsIn: has says yes of a part of the literal x that may hold a reference.
func (t *translator) holdsIn(x *gnolang.CompositeLitExpr, has func(gnolang.Expr) bool) bool {
	isStruct := isStructValue(t.ti.at(x.GetSpan()))
	part := func(e gnolang.Expr) bool {
		if e == nil {
			return false
		}
		typ := t.ti.at(e.GetSpan())
		return (typ == nil || reachesHeap(typ, map[types.Type]bool{})) && has(e)
	}
	for i := range x.Elts {
		if !isStruct && part(x.Elts[i].Key) || part(x.Elts[i].Value) {
			return true
		}
	}
	return false
}

// hitsPkgGlobal reports whether assigning to lvalue l mutates package-level
// storage (either directly on a global or through a reference aliasing one).
func (t *translator) hitsPkgGlobal(l gnolang.Expr) bool {
	switch x := l.(type) {
	case *gnolang.NameExpr:
		return x.Name != "_" && !t.locals[string(x.Name)] && t.ti != nil && t.ti.isGlobal(x.GetSpan())
	case *gnolang.SelectorExpr:
		if t.ti != nil && t.ti.isPackage(x.X.GetSpan()) {
			return true
		}
		if t.ti != nil && isStructValue(t.ti.at(x.X.GetSpan())) {
			return t.hitsPkgGlobal(x.X)
		}
		return t.exprAliasesGlobal(x.X)
	case *gnolang.IndexExpr:
		if t.ti != nil && isArrayType(t.ti.at(x.X.GetSpan())) {
			return t.hitsPkgGlobal(x.X)
		}
		return t.exprAliasesGlobal(x.X)
	case *gnolang.StarExpr:
		return t.exprAliasesGlobal(x.X)
	case *gnolang.SliceExpr:
		return t.exprAliasesGlobal(x.X)
	case *gnolang.CallExpr, *gnolang.CompositeLitExpr, *gnolang.TypeAssertExpr:
		// no place by themselves: what they refer to is persistsRef's answer
	default:
		unlisted(x, kValue) // only what has or refers to a place matters
	}
	return false
}

// persistsRef reports whether reference expression e may denote storage that
// outlives the current frame (package state, caller/parameter storage, or a
// non-allocating call result).
func (t *translator) persistsRef(e gnolang.Expr) bool {
	if e == nil {
		return false
	}
	if t.exprAliasesGlobal(e) {
		return true
	}
	if _, fn := typeUnder(t.ti.at(e.GetSpan())).(*types.Signature); fn {
		return true // code a callee may run, and it writes what it likes
	}
	switch x := e.(type) {
	case *gnolang.NameExpr:
		if x.Name == "_" {
			return false
		}
		name := string(x.Name)
		if t.persistRefAlias[name] || t.isParamName(name) {
			return true
		}
		if t.pt != nil && t.inMethod != "" {
			for _, cell := range []string{"fn:" + t.inMethod + ":" + name, "fx:" + t.inMethod + ":" + name} {
				for o := range t.pt.pts[cell] {
					if strings.HasPrefix(o, "gv:") || strings.HasPrefix(o, "ref:var:") || o == extObj {
						return true
					}
				}
			}
		}
		return false
	case *gnolang.SelectorExpr:
		if t.ti != nil && t.ti.isPackage(x.X.GetSpan()) {
			return true
		}
		return t.persistsRef(x.X)
	case *gnolang.IndexExpr:
		return t.persistsRef(x.X)
	case *gnolang.SliceExpr:
		return t.persistsRef(x.X)
	case *gnolang.StarExpr:
		return t.persistsRef(x.X)
	case *gnolang.RefExpr:
		return t.persistsRef(x.X)
	case *gnolang.TypeAssertExpr:
		return t.persistsRef(x.X)
	case *gnolang.CallExpr:
		if t.ti != nil && t.ti.denotesType(x.Func.GetSpan()) && len(x.Args) == 1 {
			return t.persistsRef(x.Args[0])
		}
		if nm, ok := x.Func.(*gnolang.NameExpr); ok && t.ti != nil && t.ti.isBuiltin(nm.GetSpan()) {
			switch nm.Name {
			case "new", "make":
				return false
			case "append":
				return slices.ContainsFunc(x.Args, func(a gnolang.Expr) bool {
					typ := t.ti.at(a.GetSpan())
					return (typ == nil || reachesHeap(typ, map[types.Type]bool{})) && t.persistsRef(a)
				})
			}
		}
		return true
	case *gnolang.CompositeLitExpr:
		return t.holdsIn(x, t.persistsRef)
	case *gnolang.FuncLitExpr:
		return true // as above, where its type is not known
	default:
		unlisted(x, kValue) // the rest refers to nothing
	}
	return false
}

// persists reports whether a write to l lands in state that outlives the
// frame: a package-level variable, a field/element/pointee of one, or a write
// through an alias/parameter/call-returned reference that may reach package state.
func (t *translator) persists(l gnolang.Expr) bool {
	if t.hitsPkgGlobal(l) {
		return true
	}
	switch x := l.(type) {
	case *gnolang.SelectorExpr:
		if t.ti != nil && isStructValue(t.ti.at(x.X.GetSpan())) {
			return t.persists(x.X)
		}
		return t.persistsRef(x.X)
	case *gnolang.IndexExpr:
		if t.ti != nil && isArrayType(t.ti.at(x.X.GetSpan())) {
			return t.persists(x.X)
		}
		return t.persistsRef(x.X)
	case *gnolang.StarExpr:
		return t.persistsRef(x.X)
	case *gnolang.NameExpr, *gnolang.SliceExpr, *gnolang.CallExpr, *gnolang.CompositeLitExpr, *gnolang.TypeAssertExpr:
		// a variable is answered above; of the rest the callers ask persistsRef
	default:
		unlisted(x, kValue) // nothing else is written to
	}
	return false
}

// ownCell reports whether e denotes storage rooted at one of the realm's own
// package variables: &x, &x.f or &x[i] of one (not another package's slot).
func (t *translator) ownCell(e gnolang.Expr) bool {
	switch x := e.(type) {
	case *gnolang.NameExpr:
		return x.Name != "_" && !t.locals[string(x.Name)] && t.ti.isGlobal(e.GetSpan())
	case *gnolang.SelectorExpr:
		if t.ti.isPackage(x.X.GetSpan()) {
			return false // pkg.Var: another package's slot
		}
		return t.ownCell(x.X)
	case *gnolang.IndexExpr: // the elements of a slice may be another realm's
		return isArrayType(t.ti.at(x.X.GetSpan())) && t.ownCell(x.X)
	default:
		unlisted(x, 0) // false: the caller assumes nothing
	}
	return false
}

// ownGlobalObj: o is a package variable's own storage, the cell an &x of one
// points at (gv:x, ref:var:x), or an allocation in this package's own code:
// an address taken here or a local value/literal is the realm's (T102).
func (t *translator) ownGlobalObj(o string) bool {
	return strings.HasPrefix(o, "gv:") || strings.HasPrefix(o, "ref:var:") ||
		strings.HasPrefix(o, "ref:fn:") || strings.HasPrefix(o, "ref:fx:") ||
		strings.HasPrefix(o, "ref:lit:") || strings.HasPrefix(o, "lv:fn:") ||
		strings.HasPrefix(o, "lv:fx:") || strings.HasPrefix(o, "lv:lit:")
}

// ownSiteObj: o is an allocation site in one of this package's own files (a
// composite literal, new/make, append array). Such sites are the realm's, but
// the broad rule is only applied to a pointer loaded from a package variable's
// element or field: a bare package variable already carries its own stamp.
func (t *translator) ownSiteObj(o string) bool {
	for p := range t.ownSitePrefixes {
		if strings.HasPrefix(o, p) {
			return true
		}
	}
	return false
}

// allGlobal: the cells hold at least one object, and every one is own
// package storage, so a pointer loaded from them is the realm's.
func (t *translator) allGlobal(cells ...string) bool {
	n := 0
	for _, c := range cells {
		for o := range t.pt.pts[c] {
			if !t.ownGlobalObj(o) {
				return false
			}
			n++
		}
	}
	return n > 0
}

// globalLoadPath is the points-to path a pointer-valued e loads from: a
// package variable, one of its elements or fields; "" for anything else.
func (t *translator) globalLoadPath(e gnolang.Expr) string {
	switch x := e.(type) {
	case *gnolang.NameExpr:
		if !t.locals[string(x.Name)] && t.ti.isGlobal(x.GetSpan()) {
			return string(x.Name)
		}
	case *gnolang.IndexExpr:
		if n, ok := x.X.(*gnolang.NameExpr); ok && !t.locals[string(n.Name)] && t.ti.isGlobal(n.GetSpan()) {
			return string(n.Name) + "[*]"
		}
	case *gnolang.SelectorExpr:
		if n, ok := x.X.(*gnolang.NameExpr); ok && !t.locals[string(n.Name)] && t.ti.isGlobal(n.GetSpan()) {
			return string(n.Name) + "." + string(x.Sel)
		}
	default:
		unlisted(x, 0) // "": the caller does not call it own
	}
	return ""
}

// ownGlobalPointer: e is a pointer loaded from own package storage only, so a
// store through it is an own-context write (the rule T110 gives own objects).
func (t *translator) ownGlobalPointer(e gnolang.Expr) bool {
	if t.pt == nil || t.stampMode() != "r" || e == nil || t.ti == nil {
		return false
	}
	if _, ok := nonNil(t.ti.at(e.GetSpan())).Underlying().(*types.Pointer); !ok {
		return false
	}
	if n, ok := e.(*gnolang.NameExpr); ok && t.locals[string(n.Name)] {
		if t.inMethod == "" {
			return false
		}
		return t.allGlobal("fn:"+t.inMethod+":"+string(n.Name), "fx:"+t.inMethod+":"+string(n.Name))
	}
	path := t.globalLoadPath(e)
	if path == "" {
		return false
	}
	// A pointer loaded from a package variable's element or field may hold a
	// composite-literal site beside the local's cell (zrealm16's b[*]): the
	// site is this package's own allocation, so the loaded pointer is own.
	deep := strings.ContainsAny(path, ".[")
	n := 0
	for _, o := range t.pt.objectsAt(path) {
		if !t.ownGlobalObj(o) && !(deep && t.ownSiteObj(o)) {
			return false
		}
		n++
	}
	return n > 0
}

// ownPointerVar: e is a bare own pointer package variable whose cell holds
// only own package storage or this package's own allocation sites (T119's
// extension of the T107d ownSiteObj rule to the bare variable).
func (t *translator) ownPointerVar(e *gnolang.NameExpr) bool {
	if t.pt == nil || t.stampMode() != "r" || t.ti == nil {
		return false
	}
	typ := nonNilRaw(t.ti.at(e.GetSpan()))
	if _, ok := typ.Underlying().(*types.Pointer); !ok {
		return false
	}
	n := 0
	for _, o := range t.pt.objectsAt(string(e.Name)) {
		if !t.ownGlobalObj(o) && !t.ownSiteObj(o) {
			return false
		}
		n++
	}
	return n > 0
}

// capturedOwnPtr reports whether a captured pointer's stamp is this realm's
// at the literal's creation, so the lifted literal may inhale it (T121): an
// own pointer local whose cell holds only own package storage, or a bare own
// pointer package variable whose cell holds only own sites (T107a/T119). A
// pointer whose cell may hold ext carries nothing, so a write through it
// still owes the assert.
func (t *translator) capturedOwnPtr(name string, typ types.Type) bool {
	if t.pt == nil || t.stampMode() != "r" || t.ti == nil {
		return false
	}
	if _, ok := types.Unalias(nonNil(typ)).Underlying().(*types.Pointer); !ok {
		return false
	}
	if t.locals[name] {
		if t.inMethod == "" {
			return false
		}
		return t.allGlobal("fn:"+t.inMethod+":"+name, "fx:"+t.inMethod+":"+name)
	}
	if o := t.ti.pkg.Scope().Lookup(name); o == nil {
		return false
	} else if _, isVar := o.(*types.Var); !isVar {
		return false
	}
	n := 0
	for _, o := range t.pt.objectsAt(name) {
		if !t.ownGlobalObj(o) && !t.ownSiteObj(o) {
			return false
		}
		n++
	}
	return n > 0
}

// ownVarStamp emits, before an own call, the stamp its inferred owned(o)
// needs for an auto-addressed struct-valued own package variable or an own
// pointer package variable whose cell holds only own sites (T119).
func (t *translator) ownVarStamp(call *gnolang.CallExpr, pre *[]string, indent string) {
	if t.stampMode() != "r" || noStamps || t.ti == nil || t.pt == nil || !t.ownStaticCallee(call) {
		return
	}
	seen := map[string]bool{}
	emit := func(e gnolang.Expr, asPtr bool) {
		n, ok := t.ownVarName(e, asPtr)
		if !ok || seen[n] {
			return
		}
		seen[n] = true
		t.declareRlm()
		*pre = append(*pre, fmt.Sprintf("%sinhale rlm(%s) == %s // an own package var", indent, globalLoc(n), t.ctxExpr()))
	}
	var sig *types.Signature
	switch fn := call.Func.(type) {
	case *gnolang.SelectorExpr:
		if t.ti.isPackage(fn.X.GetSpan()) {
			sig = t.ti.signatureAt(fn.GetSpan(), calleeName(call.Func))
		} else if m := t.ti.methodOf(fn.GetSpan(), string(fn.Sel)); m != nil {
			if s, ok := m.Type().(*types.Signature); ok {
				sig = s
				asPtr := false
				if s.Recv() != nil {
					_, asPtr = types.Unalias(nonNilRaw(s.Recv().Type())).Underlying().(*types.Pointer)
				}
				emit(fn.X, asPtr)
			}
		}
	case *gnolang.NameExpr:
		sig = t.ti.signatureAt(fn.GetSpan(), calleeName(call.Func))
	default:
		unlisted(fn, 0) // no stamp is given, so what the callee asks stays to be proved
	}
	if sig == nil {
		return
	}
	for i, a := range call.Args {
		asPtr := false
		if i < sig.Params().Len() {
			_, asPtr = types.Unalias(nonNilRaw(sig.Params().At(i).Type())).Underlying().(*types.Pointer)
		}
		emit(a, asPtr)
	}
}

// ownVarName names an own package variable whose stamp a call needs: a
// struct-valued variable the call auto-addresses (&g), or a pointer variable
// whose cell holds only this package's own sites.
func (t *translator) ownVarName(e gnolang.Expr, asPtr bool) (string, bool) {
	switch x := e.(type) {
	case *gnolang.RefExpr:
		n, ok := x.X.(*gnolang.NameExpr)
		if !ok || !t.ownPackageVar(n) || !t.ownValueVar(n) {
			return "", false
		}
		return string(n.Name), true
	case *gnolang.NameExpr:
		if !t.ownPackageVar(x) {
			return "", false
		}
		typ := nonNilRaw(t.ti.at(x.GetSpan()))
		if _, isPtr := typ.Underlying().(*types.Pointer); isPtr {
			if !t.ownPointerVar(x) {
				return "", false
			}
			return string(x.Name), true
		}
		if !asPtr || !t.ownValueVar(x) {
			return "", false
		}
		return string(x.Name), true
	default:
		unlisted(x, 0) // false: no stamp is given
	}
	return "", false
}

// ownPackageVar: n is a package-level variable of this package (not a local
// or a package-qualified slot, which is a SelectorExpr).
func (t *translator) ownPackageVar(n *gnolang.NameExpr) bool {
	return n != nil && n.Name != "_" && !t.locals[string(n.Name)] && t.ti != nil && t.ti.isGlobal(n.GetSpan())
}

// ownValueVar: n is a struct- or array-valued own package variable of this
// realm's own type, so taking its address stays in the realm's storage.
func (t *translator) ownValueVar(n *gnolang.NameExpr) bool {
	if n == nil || t.ti == nil {
		return false
	}
	typ := nonNilRaw(t.ti.at(n.GetSpan()))
	if _, isPtr := typ.Underlying().(*types.Pointer); isPtr {
		return false
	}
	return t.typeRealm(typ) == t.ownPath()
}

// typeCanHoldRealm reports whether a value of typ could contain an ephemeral
// Gno realm value (directly, boxed in an interface, inside a composite/pointer,
// or captured by a closure).
func typeCanHoldRealm(typ types.Type, seen map[types.Type]bool) bool {
	if typ == nil {
		return false
	}
	if isRealmValueType(typ) {
		return true
	}
	if seen[typ] {
		return false
	}
	seen[typ] = true
	switch u := typ.Underlying().(type) {
	case *types.Basic:
		return false
	case *types.Interface:
		return true
	case *types.Signature:
		return true
	case *types.Pointer:
		return typeCanHoldRealm(u.Elem(), seen)
	case *types.Slice:
		return typeCanHoldRealm(u.Elem(), seen)
	case *types.Array:
		return typeCanHoldRealm(u.Elem(), seen)
	case *types.Map:
		return typeCanHoldRealm(u.Key(), seen) || typeCanHoldRealm(u.Elem(), seen)
	case *types.Struct:
		for i := 0; i < u.NumFields(); i++ {
			if typeCanHoldRealm(u.Field(i).Type(), seen) {
				return true
			}
		}
		return false
	case *types.Tuple:
		for i := 0; i < u.Len(); i++ {
			if typeCanHoldRealm(u.At(i).Type(), seen) {
				return true
			}
		}
		return false
	}
	return false
}

// hasDirectRealmType reports whether typ explicitly names a realm value type
// (directly or inside a pointer/slice/array/map/struct/tuple without crossing
// into arbitrary interfaces or closures).
func hasDirectRealmType(typ types.Type, seen map[types.Type]bool) bool {
	if typ == nil {
		return false
	}
	if isRealmValueType(typ) {
		return true
	}
	if seen[typ] {
		return false
	}
	seen[typ] = true
	switch u := typ.Underlying().(type) {
	case *types.Pointer:
		return hasDirectRealmType(u.Elem(), seen)
	case *types.Slice:
		return hasDirectRealmType(u.Elem(), seen)
	case *types.Array:
		return hasDirectRealmType(u.Elem(), seen)
	case *types.Map:
		return hasDirectRealmType(u.Key(), seen) || hasDirectRealmType(u.Elem(), seen)
	case *types.Struct:
		for i := 0; i < u.NumFields(); i++ {
			if hasDirectRealmType(u.Field(i).Type(), seen) {
				return true
			}
		}
	case *types.Tuple:
		for i := 0; i < u.Len(); i++ {
			if hasDirectRealmType(u.At(i).Type(), seen) {
				return true
			}
		}
	}
	return false
}

// interfaceAllowsRealm reports whether Gno's ephemeral `realm` type implements
// interface u (empty interface `any`, or any non-empty interface whose methods
// are all provided by `realm`, such as `interface{ PkgPath() string }` or
// `interface{ String() string }`).
func interfaceAllowsRealm(u *types.Interface) bool {
	if u == nil {
		return false
	}
	if u.NumMethods() == 0 {
		return true
	}
	for i := 0; i < u.NumMethods(); i++ {
		if !realmHasMethod(u.Method(i)) {
			return false
		}
	}
	return true
}

func realmHasMethod(m *types.Func) bool {
	if m == nil {
		return false
	}
	sig, ok := m.Type().(*types.Signature)
	if !ok {
		return false
	}
	isBasic := func(t types.Type, kind types.BasicKind) bool {
		b, ok := types.Unalias(t).Underlying().(*types.Basic)
		return ok && b.Kind() == kind
	}
	np, nr := sig.Params().Len(), sig.Results().Len()
	switch m.Name() {
	case "PkgPath", "Subpath", "String":
		return np == 0 && nr == 1 && isBasic(sig.Results().At(0).Type(), types.String)
	case "IsCode", "IsUser", "IsUserCall", "IsUserRun", "IsEphemeral", "IsCurrent":
		return np == 0 && nr == 1 && isBasic(sig.Results().At(0).Type(), types.Bool)
	case "Previous":
		return np == 0 && nr == 1 && isRealmValueType(sig.Results().At(0).Type())
	case "Sub":
		return np == 1 && nr == 1 && isBasic(sig.Params().At(0).Type(), types.String) && isRealmValueType(sig.Results().At(0).Type())
	case "Address":
		if np != 0 || nr != 1 {
			return false
		}
		rt := sig.Results().At(0).Type()
		return isBasic(rt, types.String)
	case "Coins":
		return np == 0 && nr == 1
	case "Send":
		return np == 2 && nr == 1
	}
	return false
}

// typeCanDirectlyHoldRealm reports whether an external call returning typ
// (having received a realm only in a realm-typed parameter) could directly
// return that realm value: realm itself, an interface `realm` implements
// (`any`, `interface{ PkgPath() string }`, etc.), closure, or a container/
// struct whose own package fields hold one — without descending into
// foreign-package struct container internals (like grc20.PrivateLedger ->
// avl.Tree -> avl.Node.value) or non-empty interfaces (`error`, `Fooer`) that
// `realm` does not implement.
func typeCanDirectlyHoldRealm(typ types.Type, ownerPkg *types.Package, seen map[types.Type]bool) bool {
	if typ == nil {
		return false
	}
	if isRealmValueType(typ) {
		return true
	}
	if iface, ok := typ.Underlying().(*types.Interface); ok {
		return interfaceAllowsRealm(iface)
	}
	if seen[typ] {
		return false
	}
	seen[typ] = true
	if n, ok := types.Unalias(typ).(*types.Named); ok && n.Obj() != nil {
		pkg := n.Obj().Pkg()
		if ownerPkg != nil && pkg != ownerPkg {
			return hasDirectRealmType(typ, map[types.Type]bool{})
		}
		if ownerPkg == nil {
			ownerPkg = pkg
		}
	}
	switch u := typ.Underlying().(type) {
	case *types.Basic:
		return false
	case *types.Interface:
		return interfaceAllowsRealm(u)
	case *types.Signature:
		return true
	case *types.Pointer:
		return typeCanDirectlyHoldRealm(u.Elem(), ownerPkg, seen)
	case *types.Slice:
		return typeCanDirectlyHoldRealm(u.Elem(), ownerPkg, seen)
	case *types.Array:
		return typeCanDirectlyHoldRealm(u.Elem(), ownerPkg, seen)
	case *types.Map:
		return typeCanDirectlyHoldRealm(u.Key(), ownerPkg, seen) || typeCanDirectlyHoldRealm(u.Elem(), ownerPkg, seen)
	case *types.Struct:
		for i := 0; i < u.NumFields(); i++ {
			if typeCanDirectlyHoldRealm(u.Field(i).Type(), ownerPkg, seen) {
				return true
			}
		}
		return false
	case *types.Tuple:
		for i := 0; i < u.Len(); i++ {
			if typeCanDirectlyHoldRealm(u.At(i).Type(), ownerPkg, seen) {
				return true
			}
		}
		return false
	}
	return false
}

// isStatelessLibCall reports whether call is a package-qualified function call
// into Go/Gno stdlib or a frozen `/p/` package (no `/r/` in package path).
// Unlike libFresh, this does not depend on stampMode() or return type.
func (t *translator) isStatelessLibCall(ti *typeIndex, call *gnolang.CallExpr) bool {
	if ti == nil || call == nil {
		return false
	}
	var f *types.Func
	switch fn := call.Func.(type) {
	case *gnolang.SelectorExpr:
		if !ti.isPackage(fn.X.GetSpan()) {
			return false
		}
		f = ti.externFuncAt(fn.GetSpan(), string(fn.Sel))
	case *gnolang.NameExpr:
		f = ti.externFuncAt(fn.GetSpan(), string(fn.Name))
	default:
		unlisted(fn, 0) // false: the callers take it for a call that may store
	}
	return f != nil && f.Pkg() != nil && !t.isLocalPkg(f.Pkg()) && !isRealmPath(f.Pkg().Path())
}

// isRealmReceiverCall reports whether call is a method call on a `realm` or
// `runtime.Realm` receiver (e.g. `rlm.PkgPath()`, `cur.Previous()`), which
// reads frame metadata and never persists values into package state.
func isRealmReceiverCall(ti *typeIndex, call *gnolang.CallExpr) bool {
	if ti == nil || call == nil {
		return false
	}
	sel, ok := call.Func.(*gnolang.SelectorExpr)
	if !ok || ti.isPackage(sel.X.GetSpan()) {
		return false
	}
	rt := ti.at(sel.X.GetSpan())
	return isRealmValueType(rt) || isRuntimeRealmType(rt)
}

// callParamType returns the formal parameter type for argument i of call,
// unwrapping variadic slices when call.Varg is false.
func callParamType(sig *types.Signature, call *gnolang.CallExpr, i int) types.Type {
	if sig == nil || sig.Params().Len() == 0 {
		return nil
	}
	pi := i
	if sig.Variadic() && pi >= sig.Params().Len()-1 {
		pi = sig.Params().Len() - 1
	}
	if pi >= sig.Params().Len() {
		return nil
	}
	pt := sig.Params().At(pi).Type()
	if sig.Variadic() && pi == sig.Params().Len()-1 && !call.Varg {
		if sl, ok := pt.Underlying().(*types.Slice); ok {
			pt = sl.Elem()
		}
	}
	return pt
}

// callResultMayHoldRealm reports the realm-tainted expression flowing into
// result index idx (or the sole result when idx < 0) of call, or nil.
func (t *translator) callResultMayHoldRealm(call *gnolang.CallExpr, idx int) gnolang.Expr {
	if t.ti == nil {
		return nil
	}
	resTyp := t.ti.at(call.GetSpan())
	if tup, ok := resTyp.(*types.Tuple); ok {
		if idx < 0 || idx >= tup.Len() {
			return nil
		}
		resTyp = tup.At(idx).Type()
	} else if idx > 0 {
		return nil
	}
	if hasDirectRealmType(resTyp, map[types.Type]bool{}) {
		return call
	}
	// Type conversion T(x): propagate realm taint when target type can hold one.
	if len(call.Args) == 1 && t.ti.denotesType(call.Func.GetSpan()) {
		if typeCanHoldRealm(resTyp, map[types.Type]bool{}) {
			return t.realmValueIn(call.Args[0])
		}
		return nil
	}
	if !typeCanHoldRealm(resTyp, map[types.Type]bool{}) {
		return nil
	}
	if sel, ok := call.Func.(*gnolang.SelectorExpr); !ok || t.ti.methodOf(sel.GetSpan(), string(sel.Sel)) == nil {
		if v := t.realmClosedOver(call.Func); v != nil {
			return v
		}
	}
	holds := func(e gnolang.Expr) gnolang.Expr {
		if v := t.realmValueIn(e); v != nil {
			return v
		}
		return t.realmClosedOver(e)
	}
	// Local package function: inspect its body directly so helpers returning
	// `cur` in any/error/struct are caught while ordinary realm wrappers (e.g.
	// `getMembers(cross(rlm))`) are not falsely tainted.
	if fd := t.localCalleeDecl(call); fd != nil {
		taintedParams := map[int]bool{}
		var witness gnolang.Expr
		for i, a := range call.Args {
			if v := holds(a); v != nil {
				taintedParams[i] = true
				if witness == nil {
					witness = v
				}
			}
		}
		if t.fnResultMayHoldRealm(fd, idx, taintedParams, map[*gnolang.FuncDecl]bool{}) {
			if witness != nil {
				return witness
			}
			return call
		}
		return nil
	}
	// External / interface / dynamic call:
	// - A realm-tainted receiver or non-`realm`-typed argument means the caller
	//   explicitly passed a boxed/contained realm into the callee.
	// - A realm passed only to a `realm`-typed parameter (crossing calls like
	//   `cross(cur)` or realm-aware constructors like `grc20.NewToken(..., cur)`)
	//   only taints results that can directly carry a realm (`realm`, `any`,
	//   closures, or structs whose own fields hold one).
	sig, _ := nonNilRaw(t.ti.at(call.Func.GetSpan())).Underlying().(*types.Signature)
	var nonRealmArg, realmParamArg gnolang.Expr
	if sel, ok := call.Func.(*gnolang.SelectorExpr); ok && !t.ti.isPackage(sel.X.GetSpan()) {
		if v := t.realmValueIn(sel.X); v != nil {
			if isRealmValueType(t.ti.at(sel.X.GetSpan())) {
				realmParamArg = v
			} else {
				nonRealmArg = v
			}
		}
	}
	for i, a := range call.Args {
		v := holds(a)
		if v == nil {
			continue
		}
		pt := callParamType(sig, call, i)
		if isRealmValueType(pt) {
			if realmParamArg == nil {
				realmParamArg = v
			}
		} else if nonRealmArg == nil {
			nonRealmArg = v
		}
	}
	if nonRealmArg != nil {
		return nonRealmArg
	}
	if realmParamArg != nil && typeCanDirectlyHoldRealm(resTyp, nil, map[types.Type]bool{}) {
		return realmParamArg
	}
	return nil
}

// fnResultMayHoldRealm reports whether local function fd can return an ephemeral
// realm value in result slot idx (or any slot when idx < 0) given taintedParams.
func (t *translator) fnResultMayHoldRealm(fd *gnolang.FuncDecl, idx int, taintedParams map[int]bool, seen map[*gnolang.FuncDecl]bool) bool {
	if fd == nil || fd.Body == nil {
		return true
	}
	if seen[fd] {
		return false
	}
	seen[fd] = true
	ti := t.ti
	if t.ptTi != nil {
		if ft := t.ptTi[t.declName(fd)]; ft != nil {
			ti = ft
		}
	}
	tainted := map[string]bool{}
	for i, p := range fd.Type.Params {
		name := string(p.Name)
		if name == "" || name == "_" {
			continue
		}
		if taintedParams[i] || (ti != nil && isRealmValueType(ti.at(p.GetSpan()))) {
			tainted[name] = true
		}
	}
	var exprHasRealm func(gnolang.Expr) bool
	callSlotHasRealm := func(call *gnolang.CallExpr, slot int) bool {
		if ti == nil || call == nil {
			return false
		}
		resTyp := ti.at(call.GetSpan())
		if tup, ok := resTyp.(*types.Tuple); ok {
			if slot >= 0 {
				if slot >= tup.Len() {
					return false
				}
				resTyp = tup.At(slot).Type()
			}
		} else if slot > 0 {
			return false
		}
		if hasDirectRealmType(resTyp, map[types.Type]bool{}) {
			return true
		}
		if len(call.Args) == 1 && ti.denotesType(call.Func.GetSpan()) {
			return typeCanHoldRealm(resTyp, map[types.Type]bool{}) && exprHasRealm(call.Args[0])
		}
		if ti.builtin(call.Func) == "append" {
			for _, a := range call.Args {
				if exprHasRealm(a) {
					return true
				}
			}
			return false
		}
		if !typeCanHoldRealm(resTyp, map[types.Type]bool{}) {
			return false
		}
		if nm, ok := call.Func.(*gnolang.NameExpr); ok && t.ptFuncs != nil && !ti.isLocalVar(nm.GetSpan()) && !ti.isGlobal(nm.GetSpan()) {
			if sub := t.ptFuncs[ident(string(nm.Name))]; sub != nil {
				subTainted := map[int]bool{}
				for i, a := range call.Args {
					if exprHasRealm(a) {
						subTainted[i] = true
					}
				}
				return t.fnResultMayHoldRealm(sub, slot, subTainted, seen)
			}
		}
		if _, sel := call.Func.(*gnolang.SelectorExpr); !sel && exprHasRealm(call.Func) {
			return true // a function value that closed over one
		}
		sig, _ := nonNilRaw(ti.at(call.Func.GetSpan())).Underlying().(*types.Signature)
		hasNonRealm, hasRealmParam := false, false
		if sel, ok := call.Func.(*gnolang.SelectorExpr); ok && !ti.isPackage(sel.X.GetSpan()) && exprHasRealm(sel.X) {
			if isRealmValueType(ti.at(sel.X.GetSpan())) {
				hasRealmParam = true
			} else {
				hasNonRealm = true
			}
		}
		for i, a := range call.Args {
			if !exprHasRealm(a) {
				continue
			}
			if isRealmValueType(callParamType(sig, call, i)) {
				hasRealmParam = true
			} else {
				hasNonRealm = true
			}
		}
		if hasNonRealm {
			return true
		}
		return hasRealmParam && typeCanDirectlyHoldRealm(resTyp, nil, map[types.Type]bool{})
	}
	exprHasRealm = func(e gnolang.Expr) bool {
		if e == nil {
			return false
		}
		if ti != nil && isRealmValueType(ti.at(e.GetSpan())) {
			return true
		}
		switch x := e.(type) {
		case *gnolang.NameExpr:
			return tainted[string(x.Name)] ||
				tainted[anyLocal] && (ti == nil || typeCanHoldRealm(ti.at(x.GetSpan()), map[types.Type]bool{}))
		case *gnolang.CompositeLitExpr:
			isStruct := ti != nil && isStructValue(ti.at(x.GetSpan()))
			for i := range x.Elts {
				if exprHasRealm(&x.Elts[i]) || !isStruct && exprHasRealm(x.Elts[i].Key) {
					return true
				}
			}
		case *gnolang.KeyValueExpr:
			return exprHasRealm(x.Value)
		case *gnolang.RefExpr:
			return exprHasRealm(x.X)
		case *gnolang.StarExpr:
			return (ti == nil || typeCanHoldRealm(ti.at(x.GetSpan()), map[types.Type]bool{})) && exprHasRealm(x.X)
		case *gnolang.SelectorExpr:
			return ti != nil && !ti.isPackage(x.X.GetSpan()) && typeCanHoldRealm(ti.at(x.GetSpan()), map[types.Type]bool{}) && exprHasRealm(x.X)
		case *gnolang.IndexExpr:
			return (ti == nil || typeCanHoldRealm(ti.at(x.GetSpan()), map[types.Type]bool{})) && exprHasRealm(x.X)
		case *gnolang.SliceExpr:
			return (ti == nil || typeCanHoldRealm(ti.at(x.GetSpan()), map[types.Type]bool{})) && exprHasRealm(x.X)
		case *gnolang.TypeAssertExpr:
			return (ti == nil || typeCanHoldRealm(ti.at(x.GetSpan()), map[types.Type]bool{})) && exprHasRealm(x.X)
		case *gnolang.CallExpr:
			return callSlotHasRealm(x, -1)
		case *gnolang.FuncLitExpr:
			litHas := false
			t.eachNode(gnolang.Body(x.Body), func(_ []gnolang.Node, n gnolang.Node) {
				if litHas {
					return
				}
				if nm, ok := n.(*gnolang.NameExpr); ok && tainted[string(nm.Name)] {
					litHas = true
				}
			})
			return litHas
		default:
			unlisted(x, kValue) // the rest makes a number, a string or a bool
		}
		return false
	}
	// lhsName is the local a write to e reaches, anyLocal when it may reach several.
	lhsName := func(e gnolang.Expr) string {
		if name := rootName(ti, e); name == "" || !throughReference(ti, e) {
			return name
		}
		return anyLocal
	}
	// slotHasRealm: value i of the several r gives may hold one.
	slotHasRealm := func(r gnolang.Expr, i int) bool {
		switch r := r.(type) {
		case *gnolang.CallExpr:
			return callSlotHasRealm(r, i)
		case *gnolang.TypeAssertExpr:
			return i == 0 && exprHasRealm(r.X)
		case *gnolang.IndexExpr:
			return i == 0 && exprHasRealm(r.X)
		default:
			unlisted(r, kAny) // Go lets nothing else give two values
		}
		return false
	}
	for changed := true; changed; {
		changed = false
		t.eachNode(gnolang.Body(fd.Body), func(_ []gnolang.Node, n gnolang.Node) {
			switch x := n.(type) {
			case *gnolang.AssignStmt:
				if len(x.Lhs) == len(x.Rhs) {
					for i, l := range x.Lhs {
						if name := lhsName(l); name != "" && !tainted[name] && exprHasRealm(x.Rhs[i]) {
							tainted[name] = true
							changed = true
						}
					}
				} else if len(x.Rhs) == 1 {
					for i, l := range x.Lhs {
						name := lhsName(l)
						if name == "" || tainted[name] {
							continue
						}
						if slotHasRealm(x.Rhs[0], i) {
							tainted[name] = true
							changed = true
						}
					}
				}
			case *gnolang.ValueDecl:
				if len(x.NameExprs) == len(x.Values) {
					for i, nm := range x.NameExprs {
						name := string(nm.Name)
						if name != "" && name != "_" && !tainted[name] && exprHasRealm(x.Values[i]) {
							tainted[name] = true
							changed = true
						}
					}
				} else if len(x.Values) == 1 {
					for i, nm := range x.NameExprs {
						name := string(nm.Name)
						if name != "" && name != "_" && !tainted[name] && slotHasRealm(x.Values[0], i) {
							tainted[name] = true
							changed = true
						}
					}
				}
			case *gnolang.RangeStmt:
				if exprHasRealm(x.X) {
					for _, tgt := range []gnolang.Expr{x.Key, x.Value} {
						if tgt == nil {
							continue
						}
						if ti != nil && !typeCanHoldRealm(ti.at(tgt.GetSpan()), map[types.Type]bool{}) {
							continue
						}
						if name := lhsName(tgt); name != "" && !tainted[name] {
							tainted[name] = true
							changed = true
						}
					}
				}
			case *gnolang.SwitchStmt:
				if name := string(x.VarName); name != "" && !tainted[name] && exprHasRealm(x.X) {
					tainted[name] = true
					changed = true
				}
			case *gnolang.CallExpr:
				if !tainted[anyLocal] && t.realmSpreads(ti, x, exprHasRealm) {
					tainted[anyLocal] = true
					changed = true
				}
			case *gnolang.IncDecStmt, *gnolang.FuncLitExpr:
				// a number; and a literal's parameters get what its calls spread
			default:
				unlisted(n, kWrites|kBinds) // only a name or a place can take one; parts are visited
			}
		})
	}
	found := false
	t.eachNode(gnolang.Body(fd.Body), func(_ []gnolang.Node, n gnolang.Node) {
		if found {
			return
		}
		ret, ok := n.(*gnolang.ReturnStmt)
		if !ok {
			return
		}
		if len(ret.Results) == 0 {
			for i, r := range fd.Type.Results {
				if idx >= 0 && i != idx {
					continue
				}
				if name := string(r.Name); name != "" && tainted[name] {
					found = true
					return
				}
			}
			return
		}
		if len(ret.Results) == 1 && len(fd.Type.Results) > 1 {
			if call, ok := ret.Results[0].(*gnolang.CallExpr); ok {
				if callSlotHasRealm(call, idx) {
					found = true
				}
				return
			}
		}
		for i, r := range ret.Results {
			if idx >= 0 && i != idx {
				continue
			}
			if exprHasRealm(r) {
				found = true
				return
			}
		}
	})
	return found
}

// localRootName returns the local variable name at the root of an lvalue
// (x, x.f, x[i]), or "" if l is not rooted at a local variable.
func (t *translator) localRootName(l gnolang.Expr) string {
	switch x := l.(type) {
	case *gnolang.NameExpr:
		if x.Name != "_" && !t.persists(l) {
			return string(x.Name)
		}
	case *gnolang.SelectorExpr:
		if !t.ti.isPackage(x.X.GetSpan()) {
			return t.localRootName(x.X)
		}
	case *gnolang.IndexExpr:
		return t.localRootName(x.X)
	case *gnolang.StarExpr:
		return t.localRootName(x.X)
	case *gnolang.SliceExpr:
		return t.localRootName(x.X)
	case *gnolang.RefExpr:
		return t.localRootName(x.X)
	case *gnolang.TypeAssertExpr:
		return t.localRootName(x.X)
	case *gnolang.CallExpr, *gnolang.CompositeLitExpr:
		// a call's result counts as kept (persistsRef), and a literal has no name
	default:
		unlisted(x, kValue) // nothing else holds a place
	}
	return ""
}

// anyLocal stands for every local: a write through a reference changes what
// other names may hold too. No Gno name is spelled so.
const anyLocal = "*"

// rootName is the local at the root of the place e, anyLocal behind a call and
// "" for a package variable.
func rootName(ti *typeIndex, e gnolang.Expr) string {
	for {
		switch x := e.(type) {
		case *gnolang.NameExpr:
			if x.Name == "_" || ti != nil && ti.isGlobal(x.GetSpan()) {
				return ""
			}
			return string(x.Name)
		case *gnolang.SelectorExpr:
			if ti != nil && ti.isPackage(x.X.GetSpan()) {
				return ""
			}
			e = x.X
		case *gnolang.IndexExpr:
			e = x.X
		case *gnolang.StarExpr:
			e = x.X
		case *gnolang.SliceExpr:
			e = x.X
		case *gnolang.RefExpr:
			e = x.X
		case *gnolang.TypeAssertExpr:
			e = x.X
		default:
			return anyLocal
		}
	}
}

// throughReference: the place l is not inside the variable at its root, but
// behind a pointer, a slice, a map or a boxed value.
func throughReference(ti *typeIndex, l gnolang.Expr) bool {
	for {
		var in gnolang.Expr
		switch x := l.(type) {
		case *gnolang.NameExpr:
			return false
		case *gnolang.SelectorExpr:
			in = x.X
		case *gnolang.IndexExpr:
			in = x.X
		default:
			return true
		}
		if typ := ti.at(in.GetSpan()); !isStructValue(typ) && !isArrayType(typ) {
			return true
		}
		l = in
	}
}

// realmSpreads: the call may put a realm value, which has finds in one of its
// operands, into what another operand points at.
func (t *translator) realmSpreads(ti *typeIndex, call *gnolang.CallExpr, has func(gnolang.Expr) bool) bool {
	if ti == nil || ti.denotesType(call.Func.GetSpan()) {
		return false
	}
	switch ti.builtin(call.Func) {
	case "":
	case "copy", "append":
		return slices.ContainsFunc(call.Args[1:], has)
	default:
		return false
	}
	sig, _ := typeUnder(ti.at(call.Func.GetSpan())).(*types.Signature)
	given, held := -1, -1 // an operand with a realm value, and another that can take it
	take := func(i int, e gnolang.Expr, param types.Type) {
		typ := ti.at(e.GetSpan())
		switch {
		case given < 0 && !isRealmValueType(param) && has(e):
			given = i
		case typ != nil && !isRealmValueType(typ) && reachesHeap(typ, map[types.Type]bool{}) && typeCanHoldRealm(typ, map[types.Type]bool{}):
			held = i
		}
	}
	if sel, ok := call.Func.(*gnolang.SelectorExpr); ok && !ti.isPackage(sel.X.GetSpan()) {
		take(0, sel.X, ti.at(sel.X.GetSpan()))
	}
	for i, a := range call.Args {
		take(i+1, a, callParamType(sig, call, i))
	}
	return given >= 0 && held >= 0
}

// keptLocal in realmTainted: what a local names may have been put in package
// state, so a later write through any reference may land there.
const keptLocal = "kept"

// keeps: a write to l may land in state that outlives the frame, by what this
// function did before as well.
func (t *translator) keeps(l gnolang.Expr) bool {
	if t.persists(l) {
		return true
	}
	if !t.realmTainted[keptLocal] {
		return false
	}
	root := t.localRootName(l)
	_, arr := t.boxedArr[root]
	return arr || t.boxed[root] != "" || t.boxedStruct[root] != "" || throughReference(t.ti, l)
}

// noteKept notes that e's value goes where it may outlive the frame.
func (t *translator) noteKept(e gnolang.Expr) {
	if typ := t.ti.at(e.GetSpan()); typ == nil || reachesHeap(typ, map[types.Type]bool{}) && typeCanHoldRealm(typ, map[types.Type]bool{}) {
		t.markRealmTainted(keptLocal)
	}
}

// noteFromKept: a local of type typ gets what e names, which may be package state:
// a write through a local may land there from now on, and in a loop before.
func (t *translator) noteFromKept(e gnolang.Expr, typ types.Type) {
	if typ != nil && !(reachesHeap(typ, map[types.Type]bool{}) && typeCanHoldRealm(typ, map[types.Type]bool{})) || isRealmValueType(typ) || !t.persistsRef(e) {
		return
	}
	if t.realmTainted[anyLocal] {
		t.errorf(e.GetSpan(), "unsupported: %s may name package state, and this function writes a realm value through a reference: realm values are ephemeral (\"cannot persist realm value\")", exprSrc(e))
		return
	}
	t.markRealmTainted(keptLocal)
}

// taintRoot marks the local l is a place of, and every local when l is behind
// a reference.
func (t *translator) taintRoot(l gnolang.Expr) {
	root := t.localRootName(l)
	t.markRealmTainted(root)
	if root != "" && throughReference(t.ti, l) {
		t.markRealmTainted(anyLocal)
	}
}

// markRealmTainted marks a local variable name as holding a realm value.
func (t *translator) markRealmTainted(name string) {
	if name == "" || name == "_" {
		return
	}
	if t.realmTainted == nil {
		t.realmTainted = map[string]bool{}
	}
	t.realmTainted[name] = true
}

// realmValueIn names the realm-typed expression rhs would store, looking
// through composites, addresses, projections, conversions, and helper calls.
func (t *translator) realmValueIn(e gnolang.Expr) gnolang.Expr {
	if e == nil {
		return nil
	}
	switch x := e.(type) {
	case *gnolang.CompositeLitExpr:
		isStruct := t.ti != nil && isStructValue(t.ti.at(x.GetSpan()))
		for i := range x.Elts {
			if !isStruct && x.Elts[i].Key != nil {
				if v := t.realmValueIn(x.Elts[i].Key); v != nil {
					return v
				}
			}
			if v := t.realmValueIn(x.Elts[i].Value); v != nil {
				return v
			}
		}
	case *gnolang.KeyValueExpr:
		if v := t.realmValueIn(x.Key); v != nil {
			return v
		}
		return t.realmValueIn(x.Value)
	case *gnolang.RefExpr:
		return t.realmValueIn(x.X)
	case *gnolang.StarExpr:
		if t.ti == nil || typeCanHoldRealm(t.ti.at(x.GetSpan()), map[types.Type]bool{}) {
			if v := t.realmValueIn(x.X); v != nil {
				return v
			}
		}
	case *gnolang.SelectorExpr:
		if t.ti != nil && !t.ti.isPackage(x.X.GetSpan()) && typeCanHoldRealm(t.ti.at(x.GetSpan()), map[types.Type]bool{}) {
			if v := t.realmValueIn(x.X); v != nil {
				return v
			}
		}
	case *gnolang.IndexExpr:
		if t.ti == nil || typeCanHoldRealm(t.ti.at(x.GetSpan()), map[types.Type]bool{}) {
			if v := t.realmValueIn(x.X); v != nil {
				return v
			}
		}
	case *gnolang.SliceExpr:
		if t.ti == nil || typeCanHoldRealm(t.ti.at(x.GetSpan()), map[types.Type]bool{}) {
			if v := t.realmValueIn(x.X); v != nil {
				return v
			}
		}
	case *gnolang.TypeAssertExpr:
		if t.ti == nil || typeCanHoldRealm(t.ti.at(x.GetSpan()), map[types.Type]bool{}) {
			if v := t.realmValueIn(x.X); v != nil {
				return v
			}
		}
	case *gnolang.CallExpr:
		// append writes its values into the slice, which outlives the
		// frame when the slice is package state.
		if t.ti.builtin(x.Func) == "append" {
			for i := 0; i < len(x.Args); i++ {
				if v := t.realmValueIn(x.Args[i]); v != nil {
					return v
				}
			}
		}
		// Conversions and helper calls whose return type can hold a realm value
		// propagate realm taint from any realm-tainted argument or receiver.
		if v := t.callResultMayHoldRealm(x, -1); v != nil {
			return v
		}
	case *gnolang.NameExpr:
		if t.realmTainted[string(x.Name)] || t.realmTainted[anyLocal] && t.ti != nil && !t.ti.notLocal(x.GetSpan()) &&
			typeCanHoldRealm(t.ti.at(x.GetSpan()), map[types.Type]bool{}) {
			return x
		}
	case *gnolang.FuncLitExpr:
		// one it keeps is refused where it is lifted, one it gives back at its calls
	default:
		unlisted(x, kValue) // the rest makes a number, a string or a bool
	}
	if t.ti != nil && isRealmValueType(t.ti.at(e.GetSpan())) {
		return e
	}
	return nil
}

// noteRealmTaint records when a local variable receives a realm value (even
// boxed into `any`/interface or inside a composite), so a subsequent store of
// that local into package state is still refused ("cannot persist realm value").
func (t *translator) noteRealmTaint(lhsName string, rhs gnolang.Expr) {
	if lhsName == "" || lhsName == "_" || rhs == nil {
		return
	}
	if t.realmValueIn(rhs) != nil {
		t.markRealmTainted(lhsName)
	} else {
		t.noteFromKept(rhs, t.ti.at(rhs.GetSpan()))
	}
	if t.realmClosedOver(rhs) != nil {
		t.markRealmTainted(givesRealm + lhsName)
	}
}

// givesRealm before a local's name: a function it holds may give back a realm value.
const givesRealm = "func "

// realmClosedOver is a realm value that a function literal in e, or one a name
// in e holds, closed over and may give back; nil when there is none.
func (t *translator) realmClosedOver(e gnolang.Expr) (v gnolang.Expr) {
	t.eachNode(gnolang.Body{&gnolang.ExprStmt{X: e}}, func(ns []gnolang.Node, n gnolang.Node) {
		nm, ok := n.(*gnolang.NameExpr)
		if !ok || v != nil {
			return
		}
		var lit *gnolang.FuncLitExpr
		out := true // its code hands a value to whoever runs it
		for _, up := range ns {
			if l, ok := up.(*gnolang.FuncLitExpr); ok && lit == nil {
				lit = l
				sig, _ := typeUnder(t.ti.at(l.GetSpan())).(*types.Signature)
				out = sig == nil || typeCanHoldRealm(sig.Results(), map[types.Type]bool{})
			} else if call, ok := up.(*gnolang.CallExpr); ok && lit != nil && t.ti.builtin(call.Func) == "panic" {
				out = true
			}
		}
		if lit != nil {
			o, _ := t.ti.objectAt(nm.GetSpan()).(*types.Var)
			out = out && (o == nil || !t.ti.declaredIn(o, lit.GetSpan()))
		}
		_, fn := typeUnder(t.ti.at(nm.GetSpan())).(*types.Signature) // a method value holds its receiver
		if out && (t.realmTainted[givesRealm+string(nm.Name)] || (lit != nil || fn) && t.realmValueIn(nm) != nil) {
			v = nm
		}
	})
	return v
}

// refusePersistStore refuses a store of a realm value into package state:
// the VM panics "cannot persist realm value", so the model must not go on
// and prove facts about a transaction the VM never completes.
func (t *translator) refusePersistStore(x *gnolang.AssignStmt) bool {
	bad := false
	// Storing a realm-tainted value as a map key (e.g. `savedMap[b] = 1` where
	// b holds a realm, or into a local map later stored into package state)
	// persists the realm value in the map's key table too.
	for _, l := range x.Lhs {
		if ix, ok := l.(*gnolang.IndexExpr); ok && t.ti != nil && isMapType(t.ti.at(ix.X.GetSpan())) {
			if v := t.realmValueIn(ix.Index); v != nil {
				t.taintRoot(l)
				if t.keeps(l) {
					t.errorf(ix.Index.GetSpan(), "unsupported: storing the realm value %s as a map key in %s: realm values are ephemeral (\"cannot persist realm value\")", exprSrc(v), exprSrc(l))
					bad = true
				}
			}
		}
	}
	if len(x.Lhs) != len(x.Rhs) {
		if len(x.Rhs) != 1 || len(x.Lhs) < 2 {
			return false
		}
		rhs := x.Rhs[0]
		for i, l := range x.Lhs {
			var v gnolang.Expr
			switch r := rhs.(type) {
			case *gnolang.CallExpr:
				v = t.callResultMayHoldRealm(r, i)
			case *gnolang.TypeAssertExpr:
				if i == 0 && (t.ti == nil || typeCanHoldRealm(t.ti.at(l.GetSpan()), map[types.Type]bool{})) {
					v = t.realmValueIn(r.X)
				}
			case *gnolang.IndexExpr:
				if i == 0 && (t.ti == nil || typeCanHoldRealm(t.ti.at(l.GetSpan()), map[types.Type]bool{})) {
					v = t.realmValueIn(r.X)
				}
			default:
				unlisted(r, kAny) // Go lets nothing else give two values
			}
			if v == nil {
				if t.persists(l) {
					t.noteKept(l)
				} else {
					t.noteFromKept(rhs, t.ti.at(l.GetSpan()))
				}
				continue
			}
			t.taintRoot(l)
			if t.keeps(l) {
				t.errorf(rhs.GetSpan(), "unsupported: storing the realm value %s in %s: realm values are ephemeral (\"cannot persist realm value\")", exprSrc(v), exprSrc(l))
				bad = true
			}
		}
		return bad
	}
	for i, l := range x.Lhs {
		v := t.realmValueIn(x.Rhs[i])
		if v != nil {
			t.taintRoot(l)
		}
		t.noteRealmTaint(t.localRootName(l), x.Rhs[i])
		if v == nil && t.persists(l) {
			t.noteKept(x.Rhs[i])
		} else if v == nil {
			t.noteFromKept(x.Rhs[i], t.ti.at(x.Rhs[i].GetSpan()))
		}
		if v != nil && t.keeps(l) {
			t.errorf(x.Rhs[i].GetSpan(), "unsupported: storing the realm value %s in %s: realm values are ephemeral (\"cannot persist realm value\")", exprSrc(v), exprSrc(l))
			bad = true
		}
	}
	return bad
}

// refusePersistRange refuses storing an ephemeral realm value from a range
// expression into persisting package state (e.g. `for _, savedAny = range tmp`),
// and propagates realm taint to local loop targets.
func (t *translator) refusePersistRange(x *gnolang.RangeStmt) bool {
	if x == nil || x.X == nil {
		return false
	}
	v := t.realmValueIn(x.X)
	if v == nil {
		t.noteFromKept(x.X, t.ti.at(x.X.GetSpan()))
		return false
	}
	bad := false
	isMap := t.ti != nil && isMapType(t.ti.at(x.X.GetSpan()))
	checkTarget := func(tgt gnolang.Expr, isKey bool) {
		if tgt == nil {
			return
		}
		if nm, ok := tgt.(*gnolang.NameExpr); ok && nm.Name == "_" {
			return
		}
		if t.ti != nil {
			tt := t.ti.at(tgt.GetSpan())
			if isKey && !isMap {
				return
			}
			if tt != nil && !typeCanHoldRealm(tt, map[types.Type]bool{}) {
				return
			}
		}
		t.taintRoot(tgt)
		if t.keeps(tgt) {
			t.errorf(x.GetSpan(), "unsupported: storing the realm value %s in %s: realm values are ephemeral (\"cannot persist realm value\")", exprSrc(v), exprSrc(tgt))
			bad = true
		}
	}
	checkTarget(x.Key, true)
	checkTarget(x.Value, false)
	return bad
}

// refusePersistCallArgs refuses passing a realm-tainted value into a non-realm
// parameter of a call that may persist it into package state (e.g. save(cur)
// where func save(r any) { saved = r } or otherRealm.Store(cross(cur), cur)).
func (t *translator) refusePersistCallArgs(call *gnolang.CallExpr) bool {
	if t.ti == nil {
		return false
	}
	switch t.ti.builtin(call.Func) {
	case "cross", "append", "copy", "len", "cap", "delete", "print", "println", "panic", "istypednil", "revive", "new", "make":
		return false
	}
	sig, ok := nonNilRaw(t.ti.at(call.Func.GetSpan())).Underlying().(*types.Signature)
	var recvExpr gnolang.Expr
	if sel, isSel := call.Func.(*gnolang.SelectorExpr); isSel && !t.ti.isPackage(sel.X.GetSpan()) && !t.ti.denotesType(sel.X.GetSpan()) {
		recvExpr = sel.X
	}
	if len(call.Args) == 0 && recvExpr == nil {
		return false
	}
	defer func() { // what the call is handed it may keep
		if recvExpr != nil {
			t.noteKept(recvExpr)
		}
		for _, a := range call.Args {
			t.noteKept(a)
		}
	}()
	// Find any realm-tainted receiver or argument bound to a non-realm slot.
	var badArg gnolang.Expr
	if recvExpr != nil {
		if v := t.realmValueIn(recvExpr); v != nil {
			var recvTyp types.Type
			if ok && sig.Recv() != nil {
				recvTyp = sig.Recv().Type()
			} else {
				recvTyp = t.ti.at(recvExpr.GetSpan())
			}
			if !isRealmValueType(recvTyp) {
				badArg = v
			}
		}
	}
	if badArg == nil && ok && sig.Params().Len() > 0 {
		for i, arg := range call.Args {
			v := t.realmValueIn(arg)
			if v == nil {
				continue
			}
			pi := i
			if sig.Variadic() && pi >= sig.Params().Len()-1 {
				pi = sig.Params().Len() - 1
			}
			if pi >= sig.Params().Len() {
				continue
			}
			pt := sig.Params().At(pi).Type()
			if sig.Variadic() && pi == sig.Params().Len()-1 && !call.Varg {
				if sl, ok := pt.Underlying().(*types.Slice); ok {
					pt = sl.Elem()
				}
			}
			if isRealmValueType(pt) {
				continue
			}
			badArg = v
			break
		}
	}
	if badArg == nil {
		return false
	}
	// Helper: does the receiver or any argument carry a mutable reference to persisting storage?
	hasPersistRefArg := false
	checkRefArg := func(a gnolang.Expr) {
		if hasPersistRefArg || a == nil || a == badArg {
			return
		}
		at := t.ti.at(a.GetSpan())
		if isRealmValueType(at) {
			return
		}
		_, isRef := a.(*gnolang.RefExpr)
		if (isRef || (at != nil && reachesHeap(at, map[types.Type]bool{}))) && (t.realmTainted[keptLocal] || t.persistsRef(a)) {
			hasPersistRefArg = true
		}
	}
	checkRefArg(recvExpr)
	for _, a := range call.Args {
		checkRefArg(a)
	}
	if t.realmSpreads(t.ti, call, func(e gnolang.Expr) bool { return t.realmValueIn(e) != nil }) {
		t.markRealmTainted(anyLocal)
	}
	// /p/ and stdlib receiver-less functions have no mutable package state;
	// their return values are tracked by callResultMayHoldRealm instead.
	if t.isStatelessLibCall(t.ti, call) {
		if hasPersistRefArg {
			t.errorf(call.GetSpan(), "unsupported: passing the realm value %s to %s alongside package storage: realm values are ephemeral (\"cannot persist realm value\")", exprSrc(badArg), exprSrc(call.Func))
			return true
		}
		return false
	}
	// A local package function or method that writes no persisting location and
	// makes no non-lib call (e.g. a pure identity/wrapper) cannot persist the
	// realm value; its return value is tracked by callResultMayHoldRealm.
	if fd := t.localCalleeDecl(call); fd != nil && !t.fnMayPersist(fd, hasPersistRefArg, map[fnPersistKey]bool{}) {
		return false
	}
	t.errorf(call.GetSpan(), "unsupported: passing the realm value %s to %s, which may store it in package state: realm values are ephemeral (\"cannot persist realm value\")", exprSrc(badArg), exprSrc(call.Func))
	return true
}

type fnPersistKey struct {
	fd       *gnolang.FuncDecl
	writeRef bool
}

// localCalleeDecl resolves a static call to a FuncDecl (function or method) in this package, or nil.
func (t *translator) localCalleeDecl(call *gnolang.CallExpr) *gnolang.FuncDecl {
	if t.ptFuncs == nil {
		return nil
	}
	switch fn := call.Func.(type) {
	case *gnolang.NameExpr:
		if !t.ti.isLocalVar(fn.GetSpan()) && !t.ti.isGlobal(fn.GetSpan()) {
			return t.ptFuncs[ident(string(fn.Name))]
		}
	case *gnolang.SelectorExpr:
		if !t.ti.isPackage(fn.X.GetSpan()) {
			if m := t.ti.methodOf(fn.GetSpan(), string(fn.Sel)); m != nil && t.ti != nil && m.Pkg() == t.ti.pkg {
				return t.ptFuncs[t.methodCallee(fn)]
			}
		}
	default:
		unlisted(fn, 0) // nil: the callers then look at what goes in, or refuse
	}
	return nil
}

// fnMayPersist reports whether fd's body writes to package state (directly or
// through a local pointer/slice/map/struct alias to package state — or, when
// writeThroughRef is true, writes through any pointer/slice/map) or calls any
// function that may do so.
func (t *translator) fnMayPersist(fd *gnolang.FuncDecl, writeThroughRef bool, seen map[fnPersistKey]bool) bool {
	if fd == nil || fd.Body == nil {
		return true
	}
	key := fnPersistKey{fd: fd, writeRef: writeThroughRef}
	if seen[key] {
		return false
	}
	seen[key] = true
	ti := t.ti
	if t.ptTi != nil {
		if ft := t.ptTi[t.declName(fd)]; ft != nil {
			ti = ft
		}
	}
	// Collect local variables that may alias package state (e.g. `p := &savedBox`,
	// `s := savedSlice`, `w := wrap{p: &savedBox}`, `for _, b := range savedBoxes`).
	globalAliases := map[string]bool{}
	var exprReachesGlobal func(e gnolang.Expr) bool
	exprReachesGlobal = func(e gnolang.Expr) bool {
		if e == nil {
			return false
		}
		switch x := e.(type) {
		case *gnolang.NameExpr:
			if x.Name == "_" {
				return false
			}
			typ := ti.at(x.GetSpan())
			return globalAliases[string(x.Name)] || (ti != nil && ti.isGlobal(x.GetSpan())) ||
				globalAliases[anyLocal] && (typ == nil || reachesHeap(typ, map[types.Type]bool{}))
		case *gnolang.SelectorExpr:
			if ti != nil && ti.isPackage(x.X.GetSpan()) {
				return true
			}
			return exprReachesGlobal(x.X)
		case *gnolang.IndexExpr:
			return exprReachesGlobal(x.X)
		case *gnolang.SliceExpr:
			return exprReachesGlobal(x.X)
		case *gnolang.StarExpr:
			return exprReachesGlobal(x.X)
		case *gnolang.RefExpr:
			return exprReachesGlobal(x.X)
		case *gnolang.TypeAssertExpr:
			return exprReachesGlobal(x.X)
		case *gnolang.CompositeLitExpr:
			for i := range x.Elts {
				if exprReachesGlobal(&x.Elts[i]) {
					return true
				}
			}
		case *gnolang.KeyValueExpr:
			return exprReachesGlobal(x.Key) || exprReachesGlobal(x.Value)
		case *gnolang.CallExpr:
			if b := ti.builtin(x.Func); b == "len" || b == "cap" {
				return false
			}
			if exprReachesGlobal(x.Func) {
				return true
			}
			if nm, ok := x.Func.(*gnolang.NameExpr); ok && len(t.fnRetGlobals[ident(string(nm.Name))]) > 0 {
				return true
			}
			for _, a := range x.Args {
				if exprReachesGlobal(a) {
					return true
				}
			}
		case *gnolang.FuncLitExpr:
			// a call of it counts as one that may store
		default:
			unlisted(x, kValue) // the rest refers to nothing
		}
		return false
	}
	// lhsRoot is the local a write to e reaches, anyLocal when it may reach several.
	lhsRoot := func(e gnolang.Expr) string {
		if name := rootName(ti, e); name == "" || !throughReference(ti, e) {
			return name
		}
		return anyLocal
	}
	for changed := true; changed; {
		changed = false
		t.eachNode(gnolang.Body(fd.Body), func(_ []gnolang.Node, n gnolang.Node) {
			switch x := n.(type) {
			case *gnolang.AssignStmt:
				if len(x.Lhs) == len(x.Rhs) {
					for i, l := range x.Lhs {
						if name := lhsRoot(l); name != "" && !globalAliases[name] && exprReachesGlobal(x.Rhs[i]) {
							globalAliases[name] = true
							changed = true
						}
					}
				} else if len(x.Rhs) == 1 && exprReachesGlobal(x.Rhs[0]) {
					for _, l := range x.Lhs {
						if name := lhsRoot(l); name != "" && !globalAliases[name] {
							globalAliases[name] = true
							changed = true
						}
					}
				}
			case *gnolang.ValueDecl:
				if len(x.NameExprs) == len(x.Values) {
					for i := range x.NameExprs {
						name := string(x.NameExprs[i].Name)
						if name != "" && name != "_" && !globalAliases[name] && exprReachesGlobal(x.Values[i]) {
							globalAliases[name] = true
							changed = true
						}
					}
				} else if len(x.Values) == 1 && exprReachesGlobal(x.Values[0]) {
					for i := range x.NameExprs {
						name := string(x.NameExprs[i].Name)
						if name != "" && name != "_" && !globalAliases[name] {
							globalAliases[name] = true
							changed = true
						}
					}
				}
			case *gnolang.RangeStmt:
				if exprReachesGlobal(x.X) {
					for _, tgt := range []gnolang.Expr{x.Key, x.Value} {
						if tgt == nil {
							continue
						}
						if name := lhsRoot(tgt); name != "" && !globalAliases[name] {
							globalAliases[name] = true
							changed = true
						}
					}
				}
			case *gnolang.SwitchStmt:
				if name := string(x.VarName); name != "" && !globalAliases[name] && exprReachesGlobal(x.X) {
					globalAliases[name] = true
					changed = true
				}
			case *gnolang.CallExpr:
				if b := ti.builtin(x.Func); (b == "copy" || b == "append") && !globalAliases[anyLocal] && slices.ContainsFunc(x.Args[1:], exprReachesGlobal) {
					globalAliases[anyLocal] = true
					changed = true
				}
			case *gnolang.IncDecStmt, *gnolang.FuncLitExpr:
				// a number; and a call of a function value counts as one that may store
			default:
				unlisted(n, kWrites|kBinds) // only a name or a place can take one; parts are visited
			}
		})
	}
	hitsGlobal := func(l gnolang.Expr) bool {
		return exprHitsGlobal(ti, l) || exprWritesThroughRef(l) && exprReachesGlobal(l)
	}

	may := false
	t.eachNode(gnolang.Body(fd.Body), func(_ []gnolang.Node, n gnolang.Node) {
		if may {
			return
		}
		switch x := n.(type) {
		case *gnolang.AssignStmt:
			for _, l := range x.Lhs {
				if hitsGlobal(l) {
					may = true
					return
				}
				if writeThroughRef && exprWritesThroughRef(l) {
					may = true
					return
				}
			}
		case *gnolang.RangeStmt:
			if x.Op == gnolang.ASSIGN {
				for _, l := range []gnolang.Expr{x.Key, x.Value} {
					if l == nil {
						continue
					}
					if hitsGlobal(l) || (writeThroughRef && exprWritesThroughRef(l)) {
						may = true
						return
					}
				}
			}
		case *gnolang.IncDecStmt:
			if hitsGlobal(x.X) || (writeThroughRef && exprWritesThroughRef(x.X)) {
				may = true
				return
			}
		case *gnolang.CallExpr:
			if nm, ok := x.Func.(*gnolang.NameExpr); ok {
				switch ti.builtin(nm) {
				case "len", "cap", "new", "make", "print", "println", "panic":
					return
				case "append", "copy", "delete", "clear":
					if writeThroughRef || (len(x.Args) > 0 && (hitsGlobal(x.Args[0]) || exprReachesGlobal(x.Args[0]))) {
						may = true
					}
					return
				}
				if sub := t.ptFuncs[ident(string(nm.Name))]; sub != nil && (ti == nil || !ti.isLocalVar(nm.GetSpan()) && !ti.isGlobal(nm.GetSpan())) {
					subWriteRef := writeThroughRef
					if !subWriteRef {
						for _, a := range x.Args {
							if exprReachesGlobal(a) {
								subWriteRef = true
								break
							}
						}
					}
					if t.fnMayPersist(sub, subWriteRef, seen) {
						may = true
					}
					return
				}
			}
			if t.isStatelessLibCall(ti, x) {
				for _, a := range x.Args {
					if !exprReachesGlobal(a) {
						continue
					}
					_, isRef := a.(*gnolang.RefExpr)
					at := types.Type(nil)
					if ti != nil {
						at = ti.at(a.GetSpan())
					}
					if isRef || (at != nil && reachesHeap(at, map[types.Type]bool{})) {
						may = true
						return
					}
				}
				return
			}
			if !isRealmReceiverCall(ti, x) {
				may = true
			}
		default:
			unlisted(n, kWrites|kRuns) // only a write or a call stores; parts are visited
		}
	})
	return may
}

// exprWritesThroughRef reports whether lvalue l writes through a field,
// element, or pointer dereference.
func exprWritesThroughRef(l gnolang.Expr) bool {
	switch l.(type) {
	case *gnolang.SelectorExpr, *gnolang.IndexExpr, *gnolang.StarExpr:
		return true
	case *gnolang.NameExpr: // the variable itself
	default:
		unlisted(l, kAny) // nothing else is written to
	}
	return false
}

// exprHitsGlobal reports whether lvalue e is rooted at a package-level global
// (or imported package variable) independent of the caller's t.locals map.
func exprHitsGlobal(ti *typeIndex, l gnolang.Expr) bool {
	if ti == nil {
		return false
	}
	switch x := l.(type) {
	case *gnolang.NameExpr:
		return x.Name != "_" && ti.isGlobal(x.GetSpan())
	case *gnolang.SelectorExpr:
		if ti.isPackage(x.X.GetSpan()) {
			return true
		}
		return exprHitsGlobal(ti, x.X)
	case *gnolang.IndexExpr:
		return exprHitsGlobal(ti, x.X)
	case *gnolang.StarExpr:
		return exprHitsGlobal(ti, x.X)
	case *gnolang.SliceExpr:
		return exprHitsGlobal(ti, x.X)
	case *gnolang.RefExpr:
		return exprHitsGlobal(ti, x.X)
	case *gnolang.TypeAssertExpr:
		return exprHitsGlobal(ti, x.X)
	case *gnolang.CallExpr, *gnolang.CompositeLitExpr:
		// what these hold of a package variable is exprReachesGlobal's answer
	default:
		unlisted(x, kValue) // nothing else holds a place
	}
	return false
}

// declaredRealm is the realm a struct or array type is declared in, by the
// type axiom (§3.2 items 2-3): "" when the type is not a named /r/ type.
func declaredRealm(typ types.Type) string {
	if typ == nil {
		return ""
	}
	n, ok := types.Unalias(typ).(*types.Named)
	if !ok || n.Obj().Pkg() == nil {
		return ""
	}
	switch n.Underlying().(type) {
	case *types.Struct, *types.Array:
	default:
		return ""
	}
	return n.Obj().Pkg().Path()
}

// typeRealm is declaredRealm with the package being translated named by its
// own path (go/types knows it under a placeholder).
func (t *translator) typeRealm(typ types.Type) string {
	r := declaredRealm(typ)
	if r == "" {
		return ""
	}
	if n, ok := types.Unalias(typ).(*types.Named); ok && t.isLocalPkg(n.Obj().Pkg()) {
		r = t.ownPath()
	}
	if !isRealmPath(r) {
		return ""
	}
	return r
}

// foreignRealm is the path of the other /r/ realm that declares typ, or "":
// the package being translated and every /p/ and stdlib type stay allowed. Any
// realm may convert to a named basic or function type, whose values the VM
// counts as fixed, but new and make none of another realm's (§6 row 6).
func (t *translator) foreignRealm(typ types.Type, made bool) string {
	own := t.ownPath()
	if own == "" || typ == nil {
		return ""
	}
	n := namedType(typ)
	if n == nil || n.Obj().Pkg() == nil {
		return ""
	}
	switch n.Underlying().(type) {
	case *types.Struct, *types.Array, *types.Slice, *types.Map, *types.Pointer, *types.Interface:
	default:
		if !made {
			return ""
		}
	}
	p := n.Obj().Pkg().Path()
	if t.isLocalPkg(n.Obj().Pkg()) {
		p = own
	}
	if p == own || !isRealmPath(p) {
		return ""
	}
	return p
}

// goTypeName spells a type as Gno's source does, package paths qualified.
func goTypeName(typ types.Type) string {
	return types.TypeString(typ, func(p *types.Package) string { return p.Path() })
}

// checkConstruct refuses a composite literal, new or make (made), or a
// conversion that would produce a value of a type another /r/ realm declares
// (§3.2 item 2, §6 row 6).
func (t *translator) checkConstruct(span gnolang.Span, typ types.Type, made bool) bool {
	r := t.foreignRealm(typ, made)
	if r == "" {
		return false
	}
	t.errorf(span, "unsupported: constructing a value of %s, a type of another realm (%s): the VM rejects foreign realm construction (§6 row 6)",
		goTypeName(typ), r)
	return true
}

// writeTarget is what a write to l modifies: a Ref object whose stamp is
// checked, a value whose realm the type fixes, or nothing to check.
type writeTarget struct {
	obj    gnolang.Expr // the Gno expression of the object, when a Ref
	realm  string       // fixed by the type axiom ("" = by stamp, or unknown with no obj)
	global bool         // obj is an own package var: V-stamped
}

// targetOf walks an assignment's left side to the object it writes.
func (t *translator) targetOf(l gnolang.Expr) (writeTarget, bool) {
	switch x := l.(type) {
	case *gnolang.SelectorExpr:
		if t.ti.isPackage(x.X.GetSpan()) {
			path := "another package"
			if n, ok := x.X.(*gnolang.NameExpr); ok && t.ti.fileImports[string(n.Name)] != nil {
				path = t.ti.fileImports[string(n.Name)].Path()
			}
			return writeTarget{realm: path}, true // pkg.Var = v: its own package's slot
		}
		tx := t.ti.at(x.X.GetSpan())
		if tx == nil {
			tx = types.Typ[types.Invalid]
		}
		if p, ok := tx.Underlying().(*types.Pointer); ok {
			return t.refTarget(x.X, p.Elem()), true
		}
		if r := t.typeRealm(tx); r != "" && r != t.ownPath() {
			return writeTarget{realm: r}, true
		}
		if t.ti.madeElsewhere(tx) {
			return writeTarget{}, true
		}
		return t.targetOf(x.X) // a value field: the object holding it
	case *gnolang.StarExpr:
		tx := t.ti.at(x.X.GetSpan())
		if p, ok := types.Unalias(nonNilRaw(tx)).Underlying().(*types.Pointer); ok {
			return t.refTarget(x.X, p.Elem()), true
		}
	case *gnolang.IndexExpr:
		tx := t.ti.at(x.X.GetSpan())
		if tx == nil {
			tx = types.Typ[types.Invalid]
		}
		switch u := tx.Underlying().(type) {
		case *types.Map:
			return t.refTarget(x.X, nil), true
		case *types.Slice:
			return t.refTarget(x.X, nil), true
		case *types.Pointer:
			return t.refTarget(x.X, u.Elem()), true
		case *types.Array:
			if r := t.typeRealm(tx); r != "" && r != t.ownPath() {
				return writeTarget{realm: r}, true
			}
			return t.targetOf(x.X)
		}
	case *gnolang.NameExpr:
		// a variable itself: this function's, or this package's own
	case *gnolang.CallExpr:
		// a value a call gives: Go lets nobody write into it
	default:
		unlisted(x, kValue) // nothing else has a place in it
	}
	return writeTarget{}, false
}

// refTarget is the object e refers to; elem is its pointee, for the axiom.
func (t *translator) refTarget(e gnolang.Expr, elem types.Type) writeTarget {
	w := writeTarget{obj: e}
	// The axiom fixes only a foreign /r/ type: a *T of V's own may point
	// into another realm's object (a T embedded by value), so it is checked.
	if elem != nil {
		if r := t.typeRealm(elem); r != "" && r != t.ownPath() {
			w.realm = r
			return w
		}
		if t.ti.madeElsewhere(elem) {
			return writeTarget{}
		}
	}
	if n, ok := e.(*gnolang.NameExpr); ok && !t.locals[string(n.Name)] && t.ti.isGlobal(e.GetSpan()) {
		// Only a value global (struct/array) or a reference global that is
		// never assigned a non-fresh expression (!t.globalShare[name]) is
		// guaranteed to carry this realm's stamp; a pointer/map/slice/interface
		// global that may hold a foreign parameter or return can be readonly tainted.
		name := string(n.Name)
		typ := t.ti.at(e.GetSpan())
		isRef := false
		if typ != nil {
			switch typ.Underlying().(type) {
			case *types.Pointer, *types.Map, *types.Slice, *types.Interface:
				isRef = true
			}
		}
		if !isRef || !t.globalShare[name] {
			w.global = true
		}
	}
	return w
}

// writeChecks emits the check for each object an assignment writes.
func (t *translator) writeChecks(lhs []gnolang.Expr, indent string) string {
	if t.stampMode() == "p" && t.nopanicOn() && (t.curFD == nil || t.curFD.Name != "init") {
		// A /p/ package is immutable post-init: any write to a package-level
		// variable, its fields/elements, or an alias to one panics in the VM.
		for _, l := range lhs {
			if t.hitsPkgGlobal(l) {
				t.nopanicRefuse(l.GetSpan(), "write to package-level variable "+exprSrc(l))
				return ""
			}
		}
	}
	if t.stampMode() == "" {
		// There is no check to turn into an assert, so a nopanic body may
		// not write through a pointer to a foreign object at all (row 11).
		if t.nopanicOn() {
			for _, l := range lhs {
				if w, ok := t.targetOf(l); ok && (w == (writeTarget{}) || w.obj != nil && !w.global && t.nopanicForeignTarget(w.obj)) {
					t.nopanicRefuse(l.GetSpan(), "write through a pointer with no realm check")
					return ""
				}
			}
		}
		return ""
	}
	var b strings.Builder
	for _, l := range lhs {
		w, ok := t.targetOf(l)
		if !ok {
			continue
		}
		for _, line := range t.checkTarget(w, "", indent) {
			b.WriteString(line + "\n")
		}
	}
	return b.String()
}

// heldChecks: `*p = v` is a write to the variable p points to, and the VM also
// rejects it while that variable holds another realm's object.
func (t *translator) heldChecks(as *gnolang.AssignStmt, indent string) string {
	var out []string
	for _, l := range as.Lhs {
		x, ok := l.(*gnolang.StarExpr)
		if !ok || t.stampMode() != "r" || t.pt == nil || !holdsObject(t.ti.at(l.GetSpan())) {
			continue
		}
		if objs := t.launderObjects(x.X); len(objs) > 0 && !mayBeForeign(objs) {
			continue
		}
		if len(as.Lhs) > 1 || hasCall(l) || slices.ContainsFunc(as.Rhs, t.hasUserCall) {
			t.errorf(l.GetSpan(), "unsupported: `%s` may hold another realm's object, and the VM looks when it is written: give the new value a name on a line before, and assign it alone", exprSrc(l))
			return ""
		}
		held := t.expr(l, &out, indent)
		out = append(out, fmt.Sprintf("%sassert %s != null ==> rlm(%s) == %s // write check: it may hold another realm's object: %s", indent, held, held, t.ctxExpr(), writeCheckMsg))
	}
	if len(out) == 0 {
		return ""
	}
	return strings.Join(out, "\n") + "\n"
}

// holdsObject: a variable of type typ holds a reference, not the thing itself.
func holdsObject(typ types.Type) bool {
	switch typeUnder(typ).(type) {
	case *types.Pointer, *types.Slice, *types.Map, *types.Signature, *types.Interface:
		return true
	}
	return false
}

// checkTarget is the write check on w, under cond when not empty.
func (t *translator) checkTarget(w writeTarget, cond, indent string) []string {
	own := t.ownPath()
	if w.realm == own {
		return nil // the type axiom: V's own struct or array
	}
	var out []string
	obj := ""
	if w.obj != nil {
		if v, ok := t.snapped[w.obj]; ok && v != "" {
			obj = v
		} else if !hasCall(w.obj) {
			var pre []string
			obj = t.expr(w.obj, &pre, indent)
			if len(pre) > 0 {
				obj = ""
			}
		}
	}
	named := obj != "" && w.realm == ""
	if obj == "" || w.realm != "" {
		// A value or an object the check cannot name again: an unknown
		// object, stamped by its declared realm when the type fixes one.
		v := t.fresh("Ref")
		out = append(out, fmt.Sprintf("%svar %s: Ref", indent, v))
		obj = v
	}
	// The load carries the fact: a pointer whose targets are all own package
	// variables' cells is the realm's, whether taken here or read back.
	if named && t.ownGlobalPointer(w.obj) {
		out = append(out, fmt.Sprintf("%sinhale rlm(%s) == %s // into own package storage", indent, obj, t.ctxExpr()))
	}
	switch {
	case w.realm != "":
		out = append(out, fmt.Sprintf("%sinhale rlm(%s) == %d", indent, obj, t.rlmTag(w.realm)))
	case w.global && t.stampMode() == "r":
		out = append(out, fmt.Sprintf("%sinhale rlm(%s) == %s // an own package var", indent, obj, t.ctxExpr()))
	}
	check := fmt.Sprintf("rlm(%s) == %s", obj, t.ctxExpr())
	if cond != "" {
		check = fmt.Sprintf("(%s) ==> %s", cond, check)
	}
	verb := "assert"
	if t.stampMode() == "p" && !t.nopanicOn() {
		verb = "assume" // /p/: the VM panics, and the path ends there
	}
	if t.nopanicOn() {
		// The assert is the row; tag it so a failing proof names the clause.
		return append(out, fmt.Sprintf("%s%s %s // nopanic: realm write; %s", indent, verb, check, writeCheckMsg))
	}
	return append(out, fmt.Sprintf("%s%s %s // write check: %s", indent, verb, check, writeCheckMsg))
}

// nopanicForeignTarget reports whether a write through e could be another
// realm's object: a pointer to a foreign named type.
func (t *translator) nopanicForeignTarget(e gnolang.Expr) bool {
	return t.foreignObject(t.ti.at(e.GetSpan()))
}

// sliceWriteCheck guards append and copy: they write into dst's array only
// when cond holds (spare room, a non-empty copy).
func (t *translator) sliceWriteCheck(dstExpr gnolang.Expr, dst, cond, indent string) []string {
	if t.stampMode() == "" {
		return nil
	}
	w := t.refTarget(dstExpr, nil)
	var out []string
	if w.global && t.stampMode() == "r" {
		out = append(out, fmt.Sprintf("%sinhale rlm(%s) == %s // an own package var", indent, dst, t.ctxExpr()))
	}
	verb := "assert"
	if t.stampMode() == "p" && !t.nopanicOn() {
		verb = "assume"
	}
	// The check names the slice, never a field of it: reading .slice_arr
	// would need a permission the check itself must not require.
	if t.nopanicOn() {
		return append(out, fmt.Sprintf("%s%s (%s) ==> rlm(%s) == %s // nopanic: realm write; %s",
			indent, verb, cond, dst, t.ctxExpr(), writeCheckMsg))
	}
	return append(out, fmt.Sprintf("%s%s (%s) ==> rlm(%s) == %s // write check: %s",
		indent, verb, cond, dst, t.ctxExpr(), writeCheckMsg))
}

// libFresh: call is a receiver-less stdlib or /p/ function, run under the
// caller's ctx (§2 rows 6-7); libStamps skips any result that could alias a
// parameter or a frozen /p/ package global.
func (t *translator) libFresh(call *gnolang.CallExpr) (*types.Func, *types.Signature, bool) {
	if t.stampMode() == "" || t.ti == nil {
		return nil, nil, false
	}
	// A method runs under its receiver's realm (borrow rule #2) and may
	// return what the receiver holds: never stamped.
	var f *types.Func
	switch fn := call.Func.(type) {
	case *gnolang.SelectorExpr:
		if !t.ti.isPackage(fn.X.GetSpan()) {
			return nil, nil, false
		}
		f = t.ti.externFuncAt(fn.GetSpan(), string(fn.Sel))
	case *gnolang.NameExpr:
		f = t.ti.externFuncAt(fn.GetSpan(), string(fn.Name))
	default:
		unlisted(fn, 0) // false: no result is stamped
	}
	if f == nil || f.Pkg() == nil || t.isLocalPkg(f.Pkg()) || isRealmPath(f.Pkg().Path()) {
		return nil, nil, false
	}
	sig, ok := f.Type().(*types.Signature)
	if !ok {
		return nil, nil, false
	}
	return f, sig, true
}

// libStamps stamps each provably fresh pointer or map result of a library call.
// A /p/ or stdlib function can return a non-fresh pointer/map either by
// deriving it from a parameter (directly, via struct/slice/map/array/pointer/
// interface/func, or via pointer conversion) or by returning a frozen package
// global from the callee package or any of its transitive imports.
func (t *translator) libStamps(call *gnolang.CallExpr, targets []string, indent string) []string {
	f, sig, ok := t.libFresh(call)
	if !ok || noStamps {
		return nil
	}
	var params []types.Type
	if r := sig.Recv(); r != nil {
		params = append(params, r.Type())
	}
	for i := 0; i < sig.Params().Len(); i++ {
		params = append(params, sig.Params().At(i).Type())
	}
	var out []string
	for i := 0; i < sig.Results().Len() && i < len(targets); i++ {
		rt := sig.Results().At(i).Type()
		// A slice result is not stamped: naming its array needs a permission
		// the contract may not give (blog/admin.gno failed the inhale).
		switch rt.Underlying().(type) {
		case *types.Pointer, *types.Map:
		default:
			continue
		}
		if t.types[targets[i]] != "Ref" || sharesType(rt, params) || pkgGlobalsCanReach(t.ti, f.Pkg(), rt) || t.ti.libraryGives(f, i) {
			continue
		}
		out = append(out, fmt.Sprintf("%sinhale %s != null ==> rlm(%s) == %s // a library allocation", indent, targets[i], targets[i], t.ctxExpr()))
	}
	return out
}

// sharesType reports whether any parameter could hold or yield a value of type
// rt (a pointer or map): directly, through nested structs/arrays/slices/maps/
// pointers, through an interface or function parameter, by taking the address
// of an element inside a pointer/slice parameter, or via type conversion.
func sharesType(rt types.Type, params []types.Type) bool {
	for _, p := range params {
		if canReachType(p, rt, false, map[typeReachKey]bool{}) {
			return true
		}
	}
	return false
}

type typeReachKey struct {
	typ  types.Type
	addr bool
}

func canReachType(src, target types.Type, addressable bool, seen map[typeReachKey]bool) bool {
	if src == nil || target == nil {
		return false
	}
	if types.Identical(src, target) || types.Identical(src.Underlying(), target.Underlying()) || types.ConvertibleTo(src, target) {
		return true
	}
	if addressable {
		if pr, ok := target.Underlying().(*types.Pointer); ok {
			elem := pr.Elem()
			if types.Identical(src, elem) || types.Identical(src.Underlying(), elem.Underlying()) || types.ConvertibleTo(types.NewPointer(src), target) {
				return true
			}
		}
	}
	key := typeReachKey{typ: src, addr: addressable}
	if seen[key] {
		return false
	}
	seen[key] = true
	switch u := src.Underlying().(type) {
	case *types.Interface, *types.Signature:
		// An interface value can hold any concrete pointer/struct/map (and be
		// unwrapped by type assertion); a function value can close over one.
		return true
	case *types.Pointer:
		return canReachType(u.Elem(), target, true, seen)
	case *types.Slice:
		return canReachType(u.Elem(), target, true, seen)
	case *types.Array:
		return canReachType(u.Elem(), target, addressable, seen)
	case *types.Struct:
		for i := 0; i < u.NumFields(); i++ {
			if canReachType(u.Field(i).Type(), target, addressable, seen) {
				return true
			}
		}
	case *types.Map:
		return canReachType(u.Key(), target, false, seen) || canReachType(u.Elem(), target, false, seen)
	}
	return false
}

// pkgGlobalsCanReach reports whether pkg or any package transitively imported
// by pkg has a package-level variable (or opaque/native code) from which a
// frozen value of type rt could be returned. Fails closed if source was not
// loaded for any package in the import graph.
func pkgGlobalsCanReach(ti *typeIndex, pkg *types.Package, rt types.Type) bool {
	if ti == nil || pkg == nil {
		return true
	}
	visited := map[*types.Package]bool{}
	var walk func(p *types.Package) bool
	walk = func(p *types.Package) bool {
		if p == nil || p.Path() == gnoBuiltinsPkg {
			return false
		}
		if visited[p] {
			return false
		}
		visited[p] = true
		files := ti.impAST[p.Path()]
		if len(files) == 0 {
			// Package was stubbed or missing; fail closed because its
			// unexported globals are unknown.
			return true
		}
		// Any bodyless native function in the import graph may read hidden
		// VM state and return a non-fresh pointer/map.
		for _, f := range files {
			for _, d := range f.Decls {
				if fd, ok := d.(*ast.FuncDecl); ok && fd.Body == nil {
					return true
				}
			}
		}
		scope := p.Scope()
		for _, name := range scope.Names() {
			if name == "_" {
				continue
			}
			if v, ok := scope.Lookup(name).(*types.Var); ok {
				if canReachType(v.Type(), rt, true, map[typeReachKey]bool{}) {
					return true
				}
			}
		}
		for _, imp := range p.Imports() {
			if walk(imp) {
				return true
			}
		}
		return false
	}
	return walk(pkg)
}

// appendStamp: append's result array is the checked one or fresh under
// ctx, so either way its slice is ctx-stamped.
func (t *translator) appendStamp(r, indent string) []string {
	if t.stampMode() == "" {
		return nil
	}
	return []string{fmt.Sprintf("%sinhale rlm(%s) == %s", indent, r, t.ctxExpr())}
}

// appendAllStamp models append(dst, src...): when src is non-empty, either dst
// passed sliceWriteCheck or append allocated under ctx, so rlm(r) == ctx; when
// src is empty, GnoVM returns dst's original backing array untouched, so
// rlm(r) == rlm(dst) and a foreign slice cannot be laundered to ctx.
func (t *translator) appendAllStamp(r, dst, src, indent string) []string {
	if t.stampMode() == "" {
		return nil
	}
	return []string{fmt.Sprintf("%sinhale (%s.slice_len > 0 ==> rlm(%s) == %s) && (%s.slice_len == 0 ==> rlm(%s) == rlm(%s))",
		indent, src, r, t.ctxExpr(), src, r, dst)}
}

// stampIdents: the file being translated has a known path, so the names
// the stamp declares (rlm, pctx) are taken and a Gno name equal to one is
// mangled. Set by newTranslator; translations run one at a time.
var stampIdents bool

func nonNilRaw(t types.Type) types.Type {
	if t == nil {
		return types.Typ[types.Invalid]
	}
	return t
}

// ownedInferred: a function writing through a pointer parameter (or
// receiver) of the realm's own type owes owned(p), as if the author wrote it.
func (t *translator) ownedInferred(fd *gnolang.FuncDecl) []string {
	if t.stampMode() != "r" || fd.Body == nil {
		return nil
	}
	if t.owned != nil && t.owned.decls[t.declName(fd)] == fd {
		return t.ownedRequires(fd, t.owned.params[t.declName(fd)]) // T110: the plan, T102 included
	}
	own := map[string]bool{}
	note := func(name gnolang.Name, typ gnolang.Expr) {
		if name == "" || name == "_" || typ == nil {
			return
		}
		if p, ok := nonNilRaw(t.ti.at(typ.GetSpan())).Underlying().(*types.Pointer); ok && t.typeRealm(p.Elem()) == t.ownPath() {
			own[string(name)] = true
		}
	}
	if fd.IsMethod {
		note(fd.Recv.Name, fd.Recv.Type)
	}
	for _, p := range fd.Type.Params {
		note(p.Name, p.Type)
	}
	if len(own) == 0 {
		return nil
	}
	var names []string
	add := func(l gnolang.Expr) {
		w, ok := t.targetOf(l)
		if n, isName := w.obj.(*gnolang.NameExpr); ok && isName && own[string(n.Name)] && !slices.Contains(names, string(n.Name)) {
			names = append(names, string(n.Name))
		}
	}
	gnolang.Transcribe(fd, func(ns []gnolang.Node, ftype gnolang.TransField, index int,
		n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
		if stage != gnolang.TRANS_ENTER {
			return n, gnolang.TRANS_CONTINUE
		}
		switch x := n.(type) {
		case *gnolang.FuncLitExpr:
			return n, gnolang.TRANS_SKIP
		case *gnolang.AssignStmt:
			if x.Op != gnolang.DEFINE {
				for _, l := range x.Lhs {
					add(l)
				}
			}
		case *gnolang.IncDecStmt:
			add(x.X)
		default:
			unlisted(n, 0) // a write left out asks for nothing, and its check fails
		}
		return n, gnolang.TRANS_CONTINUE
	})
	sort.Strings(names)
	return t.ownedRequires(fd, names)
}

// ownedRequires is the requires owned(p) of each name, noted for the listings.
func (t *translator) ownedRequires(fd *gnolang.FuncDecl, names []string) []string {
	var out []string
	for _, n := range names {
		out = append(out, fmt.Sprintf("requires rlm(%s) == %s // inferred: owned(%s)", ident(n), t.ctxExpr(), n))
		if t.ownedReq == nil {
			t.ownedReq = map[string][]string{}
		}
		t.ownedReq[gnoDisplayName(fd)] = append(t.ownedReq[gnoDisplayName(fd)], "owned("+n+")")
	}
	return out
}

// foreignWriteCall asserts the stamp the callee's inferred owned(o) asks for,
// at a call into another realm R that writes through a pointer of its own
// type: the object lives inline in V's storage, so R's write is the VM's
// readonly panic (T108 (c)), and the check must carry rlm(.
func (t *translator) foreignWriteCall(call *gnolang.CallExpr, args []string, pre *[]string, indent string) {
	if t.stampMode() != "r" || noStamps || t.ti == nil || len(args) == 0 {
		return
	}
	var fn *types.Func
	switch f := call.Func.(type) {
	case *gnolang.SelectorExpr:
		if t.ti.isPackage(f.X.GetSpan()) {
			fn = t.ti.externFuncAt(f.GetSpan(), string(f.Sel))
			break
		}
		fn = t.ti.methodOf(f.GetSpan(), string(f.Sel))
		if fn == nil || !types.IsInterface(fn.Signature().Recv().Type()) || isRealmValueType(fn.Signature().Recv().Type()) {
			break
		}
		for _, m := range t.ti.codeIndexOf().methodsFor(fn) {
			if m.fn == nil || !t.mayHoldType(f.X, m) {
				continue
			}
			if r := foreignCode(t, m.fn.Pkg()); r != "" && !isValueOfRealmType(m.typ, r) && t.foreignWritesThrough(m.fn, 0) {
				t.errorf(call.GetSpan(), "unsupported: %s may run a method of %s on a part of a %s, which is not that realm's: the VM rejects its write", callText(call.Func), r, types.TypeString(m.typ, nil))
				continue
			}
			t.foreignBodyWrite(call, m.fn, args, pre, indent)
		}
		return
	case *gnolang.NameExpr:
		fn = t.ti.externFuncAt(f.GetSpan(), string(f.Name))
	default:
		unlisted(f, 0) // no name to ask: launderValueCall checks a function value
	}
	if fn != nil {
		t.foreignBodyWrite(call, fn, args, pre, indent)
	}
}

// foreignCode is the realm that code declared in pkg runs as, "" when it is
// this one or the caller's.
func foreignCode(t *translator, pkg *types.Package) string {
	if pkg == nil || !isRealmPath(pkg.Path()) || pkg.Path() == t.ownPath() {
		return ""
	}
	return pkg.Path()
}

// mayHoldType: the interface value e may hold what the method m is run on.
func (t *translator) mayHoldType(e gnolang.Expr, m method) bool {
	if t.pt == nil || m.inner || m.typ == nil {
		return true
	}
	return slices.ContainsFunc(t.launderObjects(e), func(o string) bool {
		typ := t.pt.objs[o].typ
		return typ == nil || types.Identical(derefType(typ), derefType(m.typ))
	})
}

// foreignBodyWrite is foreignWriteCall for one body the call may run.
func (t *translator) foreignBodyWrite(call *gnolang.CallExpr, fn *types.Func, args []string, pre *[]string, indent string) {
	r := foreignCode(t, fn.Pkg())
	if r == "" {
		return
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok {
		return
	}
	var exprs []gnolang.Expr
	var params []types.Type
	if recv := sig.Recv(); recv != nil {
		sel, ok := call.Func.(*gnolang.SelectorExpr)
		if !ok {
			return
		}
		params = append(params, recv.Type())
		// Method value (`g.Set(cross(cur))`) passes sel.X as the receiver;
		// method expression (`(*fwr.Box).Set(&g, cross(cur))`) passes it in
		// call.Args[0] while sel.X denotes the type.
		if !t.ti.denotesType(sel.X.GetSpan()) {
			exprs = append(exprs, sel.X)
		}
	}
	exprs = append(exprs, call.Args...)
	for i := 0; i < sig.Params().Len(); i++ {
		params = append(params, sig.Params().At(i).Type())
	}
	unboxed := t.argExprs[call]
	hasDotRecv := sig.Recv() != nil && len(exprs) == len(call.Args)+1
	checkArg := func(i int, p types.Type, argExpr gnolang.Expr, argViper string) {
		if p == nil || argExpr == nil || argViper == "" {
			return
		}
		if isRealmValueType(p) || (t.frameMode() && isRuntimeRealmType(p)) {
			return
		}
		effTyp := p
		if _, isIface := types.Unalias(nonNilRaw(p)).Underlying().(*types.Interface); isIface {
			argIdx := i
			if hasDotRecv {
				argIdx = i - 1
			}
			if argIdx >= 0 && argIdx < len(unboxed) && unboxed[argIdx] != "" {
				if at := t.ti.at(argExpr.GetSpan()); at != nil {
					effTyp = at
					argViper = unboxed[argIdx]
				}
			}
		}
		if !writableArgType(effTyp) && !structHasWritable(effTyp, 0) {
			return
		}
		if !t.foreignWritesThrough(fn, i) {
			return
		}
		// Pointer to callee realm's own type (*R.T): keep inlineInV check so
		// pointers returned by R itself (not allocated inline in V) stay accepted.
		if pr, ok := types.Unalias(nonNilRaw(effTyp)).Underlying().(*types.Pointer); ok {
			if elem := namedType(pr.Elem()); elem != nil && elem.Obj().Pkg() != nil && elem.Obj().Pkg().Path() == r {
				if !t.inlineInV(argExpr, r) {
					return
				}
				t.declareRlm()
				*pre = append(*pre, fmt.Sprintf("%sassert rlm(%s) == %d // inferred: owned(%s) of %s, which this call may run",
					indent, argViper, t.rlmTag(r), elem.Obj().Name(), fn.Name()))
				return
			}
		}
		// Any other writable argument (/p/ pointer, caller realm pointer, slice,
		// map, or container holding one) that the foreign realm callee writes
		// through must belong to the callee realm `r`, or GnoVM panics on write.
		targetRealm := strconv.Itoa(t.rlmTag(r))
		t.launderCheckValue(argViper, effTyp, nil, argExpr, fn.Name(), exprSrc(argExpr), targetRealm, true, false, true, t.foreignKinds(fn, i), pre, indent, 0)
	}
	if sig.Variadic() {
		prefixLen := len(params) - 1
		if prefixLen < 0 || prefixLen > len(args) {
			return
		}
		for i := 0; i < prefixLen && i < len(exprs); i++ {
			checkArg(i, params[i], exprs[i], args[i])
		}
		if sl, ok := types.Unalias(nonNilRaw(params[prefixLen])).Underlying().(*types.Slice); ok && t.foreignWritesThrough(fn, prefixLen) {
			if call.Varg {
				if prefixLen < len(args) {
					targetRealm := strconv.Itoa(t.rlmTag(r))
					t.launderCheckValue(args[prefixLen], params[prefixLen], nil, exprs[prefixLen], fn.Name(), exprSrc(exprs[prefixLen]), targetRealm, true, false, true, t.foreignKinds(fn, prefixLen), pre, indent, 0)
				}
			} else {
				for j := prefixLen; j < len(exprs) && j < len(args); j++ {
					checkArg(prefixLen, sl.Elem(), exprs[j], args[j])
				}
			}
		}
		return
	}
	if len(exprs) != len(args) || len(params) != len(args) {
		return
	}
	for i, p := range params {
		checkArg(i, p, exprs[i], args[i])
	}
}

// inlineInV: the argument is (or may alias) a value of R's own type held in
// V's storage (a package variable, a local, a field/element the address is
// taken of, or a local pointer/slice/helper alias to one), never purely an
// object R allocated and returned as a pointer.
func (t *translator) inlineInV(e gnolang.Expr, r string) bool {
	if e == nil {
		return false
	}
	if x, ok := e.(*gnolang.RefExpr); ok { // &x
		return t.valueOfRealm(x.X, r)
	}
	if t.valueOfRealm(e, r) {
		return true
	}
	if nm, ok := e.(*gnolang.NameExpr); ok && t.ti != nil && t.ti.pkg != nil {
		for gname := range t.refAliasGlobal[string(nm.Name)] {
			if v, ok := t.ti.pkg.Scope().Lookup(gname).(*types.Var); ok && isValueOfRealmType(v.Type(), r) {
				return true
			}
		}
	}
	if t.pt != nil {
		for _, o := range t.launderObjects(e) {
			if o == extObj || isFreshObj(o) {
				continue
			}
			if strings.HasPrefix(o, "ref:var:") {
				gname := strings.TrimPrefix(o, "ref:var:")
				if t.ti != nil && t.ti.pkg != nil {
					if v, ok := t.ti.pkg.Scope().Lookup(gname).(*types.Var); ok && isValueOfRealmType(v.Type(), r) {
						return true
					}
				}
				continue
			}
			if strings.HasPrefix(o, "ref:") || strings.HasPrefix(o, "fref:") {
				return true
			}
			if ot := t.pt.objs[o].typ; ot != nil {
				if isValueOfRealmType(ot, r) {
					return true
				}
				if pr, ok := types.Unalias(ot).Underlying().(*types.Pointer); ok && isValueOfRealmType(pr.Elem(), r) {
					return true
				}
			}
		}
	}
	return false
}

func isValueOfRealmType(typ types.Type, r string) bool {
	if typ == nil {
		return false
	}
	typ = nonNilRaw(typ)
	if _, isPtr := types.Unalias(typ).Underlying().(*types.Pointer); isPtr {
		return false
	}
	n := namedType(typ)
	return n != nil && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == r
}

func (t *translator) valueOfRealm(e gnolang.Expr, r string) bool {
	if e == nil || t.ti == nil {
		return false
	}
	return isValueOfRealmType(t.ti.at(e.GetSpan()), r)
}

// foreignWritesThrough: the callee may write through its i-th parameter,
// counting a method's receiver first (whowrites.go).
func (t *translator) foreignWritesThrough(fn *types.Func, i int) bool {
	if fn == nil || t.ti == nil {
		return false
	}
	if sig, ok := fn.Type().(*types.Signature); ok && sig.Recv() != nil {
		i--
	}
	return t.mayWrite(fn, []int{i}, false, true)
}

// foreignKinds is what the callee may write through its i-th parameter,
// counted the same way.
func (t *translator) foreignKinds(fn *types.Func, i int) *writeKinds {
	if sig, ok := fn.Type().(*types.Signature); ok && sig.Recv() != nil {
		i--
	}
	return t.writeKindsOf(fn, i, true)
}

// rootIdent is the variable an assignment's left side writes through.
func rootIdent(e ast.Expr) string {
	for {
		switch x := e.(type) {
		case *ast.Ident:
			return x.Name
		case *ast.ParenExpr:
			e = x.X
		case *ast.StarExpr:
			e = x.X
		case *ast.SelectorExpr:
			e = x.X
		case *ast.IndexExpr:
			e = x.X
		case *ast.IndexListExpr:
			e = x.X
		case *ast.SliceExpr:
			e = x.X
		case *ast.TypeAssertExpr:
			e = x.X
		case *ast.UnaryExpr:
			e = x.X
		default:
			return ""
		}
	}
}

// refuseStarField: (*p).F = v has no encoding; p.F = v is the same write.
func (t *translator) refuseStarField(lhs []gnolang.Expr) bool {
	for _, l := range lhs {
		if sel, ok := l.(*gnolang.SelectorExpr); ok {
			if _, star := sel.X.(*gnolang.StarExpr); star {
				t.errorf(l.GetSpan(), "assigning a field through an explicit dereference (*p).%s is unsupported: write p.%s", sel.Sel, sel.Sel)
				return true
			}
		}
	}
	return false
}
