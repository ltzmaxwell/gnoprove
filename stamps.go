package main

// Ownership (gnoprove-realms.md §1): a heap-independent stamp rlm(o), fixed at
// allocation to ctx (1 in /r/V code, pctx() in /p/ code); a write asserts
// rlm(o) == ctx in /r/ code and cuts the path in /p/. No package path: no model.

import (
	"bufio"
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"slices"
	"sort"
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

// realmPathOf is the package path a file belongs to: its `// PKGPATH:` line,
// else the module of a gnomod.toml beside it, else "" (unknown).
func realmPathOf(path string, src []byte) string {
	for _, line := range strings.Split(string(src), "\n") {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), "// PKGPATH:"); ok {
			return strings.TrimSpace(rest)
		}
		if strings.HasPrefix(strings.TrimSpace(line), "package ") {
			break
		}
	}
	f, err := os.Open(filepath.Join(filepath.Dir(path), "gnomod.toml"))
	if err != nil {
		return ""
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		k, v, ok := strings.Cut(sc.Text(), "=")
		if ok && strings.TrimSpace(k) == "module" {
			return strings.Trim(strings.TrimSpace(v), `"`)
		}
	}
	return ""
}

func isRealmPath(p string) bool { return strings.Contains(p, "/r/") }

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
	for _, imp := range t.ti.pkg.Imports() {
		if imp.Name() == pkg && strings.Contains(imp.Path(), "runtime/unsafe") {
			return true
		}
	}
	return false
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

// persists reports whether a write to l lands in state that outlives the
// frame: a package-level variable, or a field, element or pointee of one.
func (t *translator) persists(l gnolang.Expr) bool {
	switch x := l.(type) {
	case *gnolang.NameExpr:
		return x.Name != "_" && !t.locals[string(x.Name)] && t.ti.isGlobal(x.GetSpan())
	case *gnolang.SelectorExpr:
		if t.ti.isPackage(x.X.GetSpan()) {
			return true
		}
		return t.persists(x.X)
	case *gnolang.IndexExpr:
		return t.persists(x.X)
	case *gnolang.StarExpr:
		return t.persists(x.X)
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
	case *gnolang.IndexExpr:
		return t.ownCell(x.X)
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

// realmValueIn names the realm-typed expression rhs would store, looking
// through the composite literal or address a struct value is built from.
func (t *translator) realmValueIn(e gnolang.Expr) gnolang.Expr {
	switch x := e.(type) {
	case *gnolang.CompositeLitExpr:
		for i := range x.Elts {
			if v := t.realmValueIn(&x.Elts[i]); v != nil {
				return v
			}
		}
	case *gnolang.KeyValueExpr:
		return t.realmValueIn(x.Value)
	case *gnolang.RefExpr:
		return t.realmValueIn(x.X)
	case *gnolang.CallExpr:
		// append writes its values into the slice, which outlives the
		// frame when the slice is package state.
		if nm, ok := x.Func.(*gnolang.NameExpr); ok && nm.Name == "append" &&
			t.ti.pkg.Scope().Lookup(string(nm.Name)) == nil && !t.ti.isLocalVar(nm.GetSpan()) {
			for i := 1; i < len(x.Args); i++ {
				if v := t.realmValueIn(x.Args[i]); v != nil {
					return v
				}
			}
		}
		// Interface/any conversion: any(cur) wraps a realm value!
		if len(x.Args) == 1 && t.ti != nil {
			if typ := t.ti.at(x.GetSpan()); typ != nil && types.IsInterface(nonNil(typ)) {
				if v := t.realmValueIn(x.Args[0]); v != nil {
					return v
				}
			}
		}
	case *gnolang.NameExpr:
		if t.realmTainted[string(x.Name)] {
			return x
		}
	}
	if isRealmValueType(t.ti.at(e.GetSpan())) {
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
		if t.realmTainted == nil {
			t.realmTainted = map[string]bool{}
		}
		t.realmTainted[lhsName] = true
	}
}

// refusePersistStore refuses a store of a realm value into package state:
// the VM panics "cannot persist realm value", so the model must not go on
// and prove facts about a transaction the VM never completes.
func (t *translator) refusePersistStore(x *gnolang.AssignStmt) bool {
	if len(x.Lhs) != len(x.Rhs) {
		return false
	}
	bad := false
	for i, l := range x.Lhs {
		if ne, ok := l.(*gnolang.NameExpr); ok && !t.persists(l) {
			t.noteRealmTaint(string(ne.Name), x.Rhs[i])
		}
		if !t.persists(l) {
			continue
		}
		if v := t.realmValueIn(x.Rhs[i]); v != nil {
			t.errorf(x.Rhs[i].GetSpan(), "unsupported: storing the realm value %s in %s: realm values are ephemeral (\"cannot persist realm value\")", exprSrc(v), exprSrc(l))
			bad = true
		}
	}
	return bad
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
// the package being translated and every /p/ and stdlib type stay allowed,
// as do named types whose underlying type is not an object (basic, interface,
// function): a conversion to those allocates nothing (§6 row 6).
func (t *translator) foreignRealm(typ types.Type) string {
	own := t.ownPath()
	if own == "" || typ == nil {
		return ""
	}
	n := namedType(typ)
	if n == nil || n.Obj().Pkg() == nil {
		return ""
	}
	// Only objects are allocated by their realm. A named basic, interface
	// or function type is a value the VM lets any realm convert (§6 row 6).
	switch n.Underlying().(type) {
	case *types.Struct, *types.Array, *types.Slice, *types.Map:
	default:
		return ""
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

// checkConstruct refuses a composite literal, new, or conversion that would
// produce a value of a type another /r/ realm declares (§3.2 item 2, §6 row 6).
func (t *translator) checkConstruct(span gnolang.Span, typ types.Type) bool {
	r := t.foreignRealm(typ)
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
	realm  string       // fixed by the type axiom ("" = by stamp)
	global bool         // obj is an own package var: V-stamped
}

// targetOf walks an assignment's left side to the object it writes.
func (t *translator) targetOf(l gnolang.Expr) (writeTarget, bool) {
	switch x := l.(type) {
	case *gnolang.SelectorExpr:
		if t.ti.isPackage(x.X.GetSpan()) {
			return writeTarget{}, false // pkg.Var = v: another package's slot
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
	if t.stampMode() == "p" && t.nopanicOn() {
		// A write to a /p package's own package-level variable meets no
		// realm stamp the model can name, and the VM panics on it (W9).
		for _, l := range lhs {
			if n, ok := l.(*gnolang.NameExpr); ok && !t.locals[string(n.Name)] && t.ti != nil && t.ti.isGlobal(l.GetSpan()) {
				t.nopanicRefuse(l.GetSpan(), "write to package-level variable "+string(n.Name))
				return ""
			}
		}
	}
	if t.stampMode() == "" {
		// There is no check to turn into an assert, so a nopanic body may
		// not write through a pointer to a foreign object at all (row 11).
		if t.nopanicOn() {
			for _, l := range lhs {
				if w, ok := t.targetOf(l); ok && w.obj != nil && !w.global && t.nopanicForeignTarget(w.obj) {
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

// checkTarget is the write check on w, under cond when not empty.
func (t *translator) checkTarget(w writeTarget, cond, indent string) []string {
	own := t.ownPath()
	if w.realm == own {
		return nil // the type axiom: V's own struct or array
	}
	var out []string
	obj := ""
	if w.obj != nil && !hasCall(w.obj) {
		var pre []string
		obj = t.expr(w.obj, &pre, indent)
		if len(pre) > 0 {
			obj = ""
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
	if t.stampMode() == "p" {
		verb = "assume"
	}
	// The check names the slice, never a field of it: reading .slice_arr
	// would need a permission the check itself must not require.
	return append(out, fmt.Sprintf("%s%s (%s) ==> rlm(%s) == %s // write check: %s",
		indent, verb, cond, dst, t.ctxExpr(), writeCheckMsg))
}

// libFresh: call is a receiver-less stdlib or /p/ function, run under the
// caller's ctx (§2 rows 6-7); libStamps skips a result a parameter may alias.
func (t *translator) libFresh(call *gnolang.CallExpr) (*types.Signature, bool) {
	if t.stampMode() == "" || t.ti == nil {
		return nil, false
	}
	// A method runs under its receiver's realm (borrow rule #2) and may
	// return what the receiver holds: never stamped.
	var f *types.Func
	switch fn := call.Func.(type) {
	case *gnolang.SelectorExpr:
		if !t.ti.isPackage(fn.X.GetSpan()) {
			return nil, false
		}
		f = t.ti.externFuncAt(fn.GetSpan(), string(fn.Sel))
	case *gnolang.NameExpr:
		f = t.ti.externFuncAt(fn.GetSpan(), string(fn.Name))
	}
	if f == nil || f.Pkg() == nil || t.isLocalPkg(f.Pkg()) || isRealmPath(f.Pkg().Path()) {
		return nil, false
	}
	sig, ok := f.Type().(*types.Signature)
	if !ok {
		return nil, false
	}
	return sig, true
}

// libStamps stamps each fresh pointer, slice or map result of a library call.
func (t *translator) libStamps(call *gnolang.CallExpr, targets []string, indent string) []string {
	sig, ok := t.libFresh(call)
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
		if t.types[targets[i]] != "Ref" || sharesType(rt, params) {
			continue
		}
		out = append(out, fmt.Sprintf("%sinhale rlm(%s) == %s // a library allocation", indent, targets[i], t.ctxExpr()))
	}
	return out
}

// sharesType: some parameter has type rt, or a pointer, slice or map of it,
// or rt is a pointer to a parameter's type: the result may alias it.
func sharesType(rt types.Type, params []types.Type) bool {
	for _, p := range params {
		if types.Identical(p, rt) {
			return true
		}
		switch u := p.Underlying().(type) {
		case *types.Pointer:
			if types.Identical(u.Elem(), rt) {
				return true
			}
		case *types.Slice:
			if types.Identical(u.Elem(), rt) {
				return true
			}
		case *types.Map:
			if types.Identical(u.Elem(), rt) {
				return true
			}
		}
		if pr, ok := rt.Underlying().(*types.Pointer); ok && types.Identical(pr.Elem(), p) {
			return true
		}
	}
	return false
}

// appendStamp: append's result array is the checked one or fresh under
// ctx, so either way its slice is ctx-stamped.
func (t *translator) appendStamp(r, indent string) []string {
	if t.stampMode() == "" {
		return nil
	}
	return []string{fmt.Sprintf("%sinhale rlm(%s) == %s", indent, r, t.ctxExpr())}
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
		} else {
			fn = t.ti.methodOf(f.GetSpan(), string(f.Sel))
		}
	case *gnolang.NameExpr:
		fn = t.ti.externFuncAt(f.GetSpan(), string(f.Name))
	}
	if fn == nil || fn.Pkg() == nil {
		return
	}
	r := fn.Pkg().Path()
	if !isRealmPath(r) || r == t.ownPath() {
		return
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok || sig.Variadic() {
		return
	}
	var exprs []gnolang.Expr
	var params []types.Type
	if recv := sig.Recv(); recv != nil {
		sel, ok := call.Func.(*gnolang.SelectorExpr)
		if !ok {
			return
		}
		exprs, params = append(exprs, sel.X), append(params, recv.Type())
	}
	exprs = append(exprs, call.Args...)
	for i := 0; i < sig.Params().Len(); i++ {
		params = append(params, sig.Params().At(i).Type())
	}
	if len(exprs) != len(args) || len(params) != len(args) {
		return
	}
	for i, p := range params {
		pr, ok := types.Unalias(nonNilRaw(p)).Underlying().(*types.Pointer)
		if !ok {
			continue
		}
		elem := namedType(pr.Elem())
		if elem == nil || elem.Obj().Pkg() == nil || elem.Obj().Pkg().Path() != r {
			continue
		}
		if !t.inlineInV(exprs[i], r) || !t.foreignWritesThrough(fn, i) {
			continue
		}
		t.declareRlm()
		*pre = append(*pre, fmt.Sprintf("%sassert rlm(%s) == %d // inferred: owned(%s) of %s, which this call may run",
			indent, args[i], t.rlmTag(r), elem.Obj().Name(), fn.Name()))
	}
}

// inlineInV: the argument is a value of R's own type held in V's storage (a
// package variable, a local, or a field the address is taken of), never an
// object R allocated and returned as a pointer.
func (t *translator) inlineInV(e gnolang.Expr, r string) bool {
	if x, ok := e.(*gnolang.RefExpr); ok { // &x
		return t.valueOfRealm(x.X, r)
	}
	return t.valueOfRealm(e, r)
}

func (t *translator) valueOfRealm(e gnolang.Expr, r string) bool {
	typ := nonNilRaw(t.ti.at(e.GetSpan()))
	if _, isPtr := types.Unalias(typ).Underlying().(*types.Pointer); isPtr {
		return false
	}
	n := namedType(typ)
	return n != nil && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == r
}

// foreignWritesThrough: the callee's body assigns a field, element or
// pointee of its parameter (or receiver) i, read from the import's parsed AST.
func (t *translator) foreignWritesThrough(fn *types.Func, i int) bool {
	funcs, methods := astFuncs(t.ti.impAST[fn.Pkg().Path()])
	root := findFunc(fn, funcs, methods)
	if root == nil || root.Body == nil {
		return false
	}
	names := map[string]bool{}
	add := func(fl *ast.FieldList) {
		if fl == nil {
			return
		}
		for _, f := range fl.List {
			for _, n := range f.Names {
				if n.Name != "_" {
					names[n.Name] = true
				}
			}
		}
	}
	if root.Recv != nil && len(root.Recv.List) > 0 {
		if i == 0 {
			add(root.Recv)
		} else {
			i--
		}
	}
	if len(names) == 0 {
		// the names of the i-th parameter, as go/types numbers them
		if root.Type.Params == nil || i < 0 {
			return false
		}
		var flat []*ast.Ident
		for _, f := range root.Type.Params.List {
			if len(f.Names) == 0 {
				flat = append(flat, nil)
				continue
			}
			flat = append(flat, f.Names...)
		}
		if i >= len(flat) || flat[i] == nil {
			return false
		}
		names[flat[i].Name] = true
	}
	found := false
	ast.Inspect(root.Body, func(n ast.Node) bool {
		if found {
			return false
		}
		switch x := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.AssignStmt:
			if x.Tok == token.DEFINE {
				return true
			}
			for _, l := range x.Lhs {
				if names[rootIdent(l)] {
					found = true
					return false
				}
			}
		case *ast.IncDecStmt:
			if names[rootIdent(x.X)] {
				found = true
				return false
			}
		}
		return true
	})
	return found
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
