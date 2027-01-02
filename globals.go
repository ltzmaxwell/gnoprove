package main

import (
	"fmt"
	"github.com/gnolang/gno/gnovm/pkg/gnolang"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// globalField is the Viper field a package-level variable lives in.
func globalField(name string) string { return "glob_" + ident(name) }

// globalLoc is how the body and the contract both name it.
func globalLoc(name string) string { return "globals()." + globalField(name) }

// ghostCollision names the package global whose Viper field a spec callable
// would be declared under. Any collision is a refusal, never a field read: a
// ghost with a body converted to one proves a different program (T179 fix5).
// The field set is package-wide, so a sibling file's global counts in the
// one-file translation too (T179 fix5 F2).
func (t *translator) ghostCollision(name string) (string, bool) {
	if t.pkgFieldGlobal == nil {
		t.pkgFieldGlobal = map[string]string{}
		if t.ti != nil && t.ti.pkg != nil {
			for _, n := range t.ti.pkg.Scope().Names() {
				if _, ok := t.ti.pkg.Scope().Lookup(n).(*types.Var); ok {
					t.pkgFieldGlobal[globalField(n)] = n
				}
			}
		}
		for g := range t.globals { // defensive: a field the type pass missed
			t.pkgFieldGlobal[globalField(g)] = g
		}
	}
	g, ok := t.pkgFieldGlobal[ident(name)]
	return g, ok
}

// refuseGhostCollision reports a collision once, so the declaration-time
// check and the call-site check do not both fire (T179 fix7).
func (t *translator) refuseGhostCollision(name string, span gnolang.Span) bool {
	g, ok := t.ghostCollision(name)
	if !ok {
		return false
	}
	if t.ghostRefused == nil {
		t.ghostRefused = map[string]bool{}
	}
	if t.ghostRefused[name] {
		return true
	}
	t.ghostRefused[name] = true
	t.errorf(span, "spec ghost %s collides with the field for global %s; rename the ghost", name, g)
	return true
}

// checkGhostCollisions refuses every package ghost whose Viper name is a
// package global's field, before any clause or body is read. Package-wide
// and declaration-time: a translated global read must not suppress it, and
// no call site is needed for it to fire (T179 fix7).
func (t *translator) checkGhostCollisions() {
	names := make([]string, 0, len(t.pkgGhostNames)+len(t.ghostNames))
	seen := map[string]bool{}
	for _, set := range []map[string]bool{t.pkgGhostNames, t.ghostNames} {
		for n := range set {
			if !seen[n] {
				seen[n] = true
				names = append(names, n)
			}
		}
	}
	sort.Strings(names)
	for _, n := range names {
		t.refuseGhostCollision(n, lineSpan(1))
	}
}

// constGlobal names a package-level variable nothing assigns: a bodiless
// function, which body and contract both call.
func (t *translator) constGlobal(name string, goTyp types.Type) string {
	// Reserved, like a written global's field. The bare name is the
	// package author's, and r/gnoland/blog has a global `b` -- which is
	// also the prelude's `gnoRem(a, b)` parameter. Viper has one namespace
	// per file, so that duplicate cost the whole file.
	flat := globalField(name)
	if t.extern[flat] == "" && !t.declared[flat] {
		typ := t.viperOf(goTyp)
		if typ == "" {
			typ = "Ref"
		}
		// A struct is a Ref everywhere else it is stored, and every
		// method on one takes a Ref. Declared in a SIBLING file, so
		// the pass over this file's declarations never saw it -- and
		// `avl_Tree_Get(gBoards(), k)` passed the ADT where a
		// reference was wanted, which the backend rejects and which
		// cost twelve files of examples/gno.land/r. Give it a field
		// here instead, through the same late-declaration path.
		if strings.HasSuffix(typ, "_v") {
			t.lateGlobalField(name)
			return globalLoc(name)
		}
		t.declared[flat] = true
		decl := fmt.Sprintf(
			"// %s, a package-level variable: any value of its type\nfunction %s(): %s\n",
			name, flat, typ)
		if t.notNil[name] {
			decl = fmt.Sprintf(
				"// %s, a package-level error: errors.New never returns nil\nfunction %s(): %s\n  ensures result != null\n",
				name, flat, typ)
			t.premises = append(t.premises, name+" is not nil (errors.New never returns it)")
			t.notNilFlat = append(t.notNilFlat, [2]string{name, flat})
		} else if goTyp != nil {
			if arr, ok := nonNil(goTyp).Underlying().(*types.Array); ok && strings.HasPrefix(typ, "Seq[") {
				decl += fmt.Sprintf("  ensures |result| == %d\n", arr.Len())
			}
		}
		t.extern[flat] = decl
		t.externOrder = append(t.externOrder, flat)
	}
	return flat + "()"
}

// globalSlot is where a global's value is read and written: its field, or
// the cell that field holds when a pointer method needs its location.
func (t *translator) globalSlot(name string) string {
	if cell := t.globalCell[name]; cell != "" {
		return globalLoc(name) + "." + cell
	}
	return globalLoc(name)
}

// noteGlobal records a package-level variable and its type.
func (t *translator) noteGlobal(name, typ string) {
	if _, seen := t.globals[name]; seen {
		return
	}
	if typ == "" {
		typ = "Ref"
	}
	// A struct is a Ref everywhere else it is stored -- a field of
	// `avl.Tree` type is one, and every method on a tree takes one.
	// Keeping the ADT here made `avl_Tree_Get(gBoards(), k)` pass a
	// value where a reference was wanted, which the backend rejects
	// and which cost twelve files of examples/gno.land/r.
	if strings.HasSuffix(typ, "_v") {
		typ = "Ref"
	}
	t.globals[name] = typ
	t.globalOrder = append(t.globalOrder, name)
}

// methodForGlobals is the method whose contract the current global use
// belongs to: a lifted literal is its own entry method, so while its body
// is translated its name wins over the enclosing function's.
func (t *translator) methodForGlobals() string {
	if t.litPathMethod != "" {
		return t.litPathMethod
	}
	return t.inMethod
}

// globalMethods lists the contracts a global use belongs to while a lifted
// literal's body is translated: the literal's own entry method first, then
// the enclosing method, which is what makes the literal's caller hold the
// global at the call site without needing the trampoline's clauses to be
// read back from the emitted Viper (T123).
func (t *translator) globalMethods() []string {
	m := t.methodForGlobals()
	if m == "" {
		return nil
	}
	if t.litPathMethod != "" && t.inMethod != "" && t.inMethod != m {
		return []string{m, t.inMethod}
	}
	return []string{m}
}

// touchGlobal records that the method being translated reads a global,
// and whether it writes it.
func (t *translator) touchGlobal(name string, write bool) {
	for _, method := range t.globalMethods() {
		if t.globalUse[method] == nil {
			t.globalUse[method] = map[string]bool{}
		}
		t.globalUse[method][name] = true
		if write {
			if t.globalWrite[method] == nil {
				t.globalWrite[method] = map[string]bool{}
			}
			t.globalWrite[method][name] = true
		}
	}
	// A literal fitted to a contract runs at the contract's call site, so
	// what its own lifted body touches belongs there too -- it is not a
	// named function the fit seed can reach.
	if n := len(t.litCon); n > 0 {
		if c := t.litCon[n-1]; c != "" {
			if t.litUse[c] == nil {
				t.litUse[c] = map[string]bool{}
			}
			t.litUse[c][name] = true
			if write {
				if t.litWrit[c] == nil {
					t.litWrit[c] = map[string]bool{}
				}
				t.litWrit[c][name] = true
			}
		}
	}
}

// noteOwnCall records a call to something this package declares, which
// is how a global's permission travels up to a caller that never names
// the variable itself.
func (t *translator) noteOwnCall(callee string) {
	for _, method := range t.globalMethods() {
		if method == "" || callee == method {
			continue
		}
		if t.globalCalls[method] == nil {
			t.globalCalls[method] = map[string]bool{}
		}
		t.globalCalls[method][callee] = true
	}
}

// globalClosure answers, for every method, which globals it must hold
// permission to once the calls it makes are followed. Iterated to a
// fixed point, so a cycle settles rather than recursing forever.
func (t *translator) globalClosure() (need map[string][]string, writes map[string]map[string]bool) {
	use := map[string]map[string]bool{}
	wrt := map[string]map[string]bool{}
	for m, g := range t.globalUse {
		use[m] = map[string]bool{}
		for k := range g {
			use[m][k] = true
		}
	}
	for m, g := range t.globalWrite {
		wrt[m] = map[string]bool{}
		for k := range g {
			wrt[m][k] = true
		}
	}
	// An entry has to hold permission to everything the invariant names,
	// even when it touches none of it: it cannot state on the way out a
	// property it cannot read. So does a dynamic call site, which asserts
	// it, and init once a function escapes; each caller inherits the need.
	if len(t.invariants) > 0 {
		for m := range t.invariantHolders() {
			for _, g := range t.invariantGlobals() {
				if use[m] == nil {
					use[m] = map[string]bool{}
				}
				use[m][g] = true
			}
		}
	}
	if len(t.entryRules) > 0 {
		rgs := t.ruleGlobals()
		for m := range t.declared {
			if !t.isEntry(m) {
				continue
			}
			for _, g := range rgs {
				if use[m] == nil {
					use[m] = map[string]bool{}
				}
				use[m][g] = true
			}
		}
	}
	// A same-package assumed function is not translated: it may write any
	// global, so each of its callers holds them all and forgets them after.
	for name := range t.assumedSib {
		use[name], wrt[name] = map[string]bool{}, map[string]bool{}
		for g := range t.globals {
			use[name][g], wrt[name][g] = true, true
		}
	}
	for changed := true; changed; {
		changed = false
		// A body fitted to a contract runs wherever it is called through,
		// so the contract's call site holds what that body holds: the need
		// travels up to every caller of the contract, and back down to the
		// bodies fitted to it, transitivity included.
		seedSet := func(c string, gs map[string]bool) {
			for g := range gs {
				if use[c+"_call"] == nil {
					use[c+"_call"] = map[string]bool{}
				}
				if !use[c+"_call"][g] {
					use[c+"_call"][g] = true
					changed = true
				}
			}
		}
		seed := func(c, m string) { seedSet(c, use[m]) }
		// A body that writes a carried global is carried whole: the call
		// site holds full permission for it, so a write that preserves the
		// global fits rather than needing a read share it cannot use.
		seedWrt := func(c string, gs map[string]bool) {
			for g := range gs {
				if wrt[c+"_call"] == nil {
					wrt[c+"_call"] = map[string]bool{}
				}
				if !wrt[c+"_call"][g] {
					wrt[c+"_call"][g] = true
					changed = true
				}
			}
		}
		for _, f := range t.fits {
			seed(f.contract, f.fn)
			seedWrt(f.contract, wrt[f.fn])
		}
		for c, callees := range t.litCallees {
			for callee := range callees {
				seed(c, callee)
				seedWrt(c, wrt[callee]) // a helper's write is the literal's
			}
		}
		for c, gs := range t.litUse {
			seedSet(c, gs) // a literal's own lifted body, not a callee
		}
		for c, gs := range t.litWrit {
			seedWrt(c, gs)
		}
		// A bare fnvalue trampoline forwards every plain literal of its shape
		// (T123): the stub's contract carries the same terms per tag, so the
		// caller has to hold them and the closure below hands them up.
		for tag, shape := range t.litShape {
			if shape == "" || t.litTagCon[tag] != "" || !t.litEmitted[tag] {
				continue
			}
			lit := fmt.Sprintf("lit%d", tag)
			for g := range use[lit] {
				if use[shape] == nil {
					use[shape] = map[string]bool{}
				}
				if !use[shape][g] {
					use[shape][g] = true
					changed = true
				}
			}
			for g := range wrt[lit] {
				if wrt[shape] == nil {
					wrt[shape] = map[string]bool{}
				}
				if !wrt[shape][g] {
					wrt[shape][g] = true
					changed = true
				}
			}
		}
		for caller, callees := range t.globalCalls {

			for callee := range callees {
				for g := range use[callee] {
					if use[caller] == nil {
						use[caller] = map[string]bool{}
					}
					if !use[caller][g] {
						use[caller][g] = true
						changed = true
					}
				}
				for g := range wrt[callee] {
					if wrt[caller] == nil {
						wrt[caller] = map[string]bool{}
					}
					if !wrt[caller][g] {
						wrt[caller][g] = true
						changed = true
					}
				}
			}
		}
	}
	need = map[string][]string{}
	for m, g := range use {
		var names []string
		for k := range g {
			names = append(names, k)
		}
		sort.Strings(names)
		need[m] = names
	}
	t.contractNeed = map[string][]string{}
	for c := range t.contracts {
		t.contractNeed[c] = need[c+"_call"]
	}
	return need, wrt
}

// invariantHolders are the methods that state the package invariant:
// entries, dynamic call sites, and the init that ends package initialization.
func (t *translator) invariantHolders() map[string]bool {
	out := map[string]bool{}
	free := t.invFree
	if free == nil {
		free = t.invFreeEntries()
	}
	for m := range t.gnoNames {
		if t.isEntry(m) && !free[m] || (len(t.initNames) == 1 && m == t.initNames[lastInitDecl(t.initNames)]) {
			out[m] = true
		}
	}
	for m := range t.dynCallers {
		out[m] = true
	}
	for m := range t.invReq {
		out[m] = true
	}
	return out
}

// invFreeEntries are the entries that cannot touch the invariant: no global
// it names is used by their body or any package function they reach, and
// they reach no dynamic call. They need none of it and cannot break it.
func (t *translator) invFreeEntries() map[string]bool {
	out := map[string]bool{}
	// Only where a value made an interface makes every library call a door:
	// elsewhere an entry keeps the invariant it always carried.
	if _, every := t.escInto[everyPkg]; len(t.invariants) == 0 || !every {
		return out
	}
	inv := t.invariantGlobals()
	touches := func(m string) bool {
		seen := map[string]bool{}
		var walk func(string) bool
		walk = func(f string) bool {
			if seen[f] {
				return false
			}
			seen[f] = true
			if t.dynCallers[f] || t.escapes[f] || t.invReq[f] {
				return true
			}
			for _, g := range inv {
				if t.globalUse[f][g] {
					return true
				}
			}
			for c := range t.globalCalls[f] {
				if walk(c) {
					return true
				}
			}
			return false
		}
		return walk(m)
	}
	for m := range t.gnoNames {
		if t.isEntry(m) && !touches(m) {
			out[m] = true
		}
	}
	return out
}

// lastInitDecl is the init function that runs last, or nil.
func lastInitDecl(names map[*gnolang.FuncDecl]string) *gnolang.FuncDecl {
	for fd, n := range names {
		if n == "init" && len(names) == 1 || n == fmt.Sprintf("init_%d", len(names)) {
			return fd
		}
	}
	return nil
}

// globalDecls is the object and its fields, emitted once.
func (t *translator) globalDecls() string {
	if len(t.globalOrder) == 0 {
		return ""
	}
	t.globalsDeclared = true
	var b strings.Builder
	b.WriteString("\n// The package's own state. Gno has package-level variables and" +
		"\n// Viper has none, so they are fields of one object -- which gives" +
		"\n// them a location, and so lets them be assigned to.\nfunction globals(): Ref\n")
	for _, name := range t.globalOrder {
		fmt.Fprintf(&b, "\nfield %s: %s\n", globalField(name), t.globals[name])
	}
	return b.String()
}

// globalClauses is what a method's contract gains: permission to each
// global it may reach, written in full where it may be assigned and as
// a share where it is only read.
func (t *translator) globalClauses(method string) []string {
	all := t.globalTerms(method)
	if all == "" {
		return nil
	}
	return []string{"requires " + all, "ensures " + all}
}

// globalLoopInvariant repeats the enclosing method's globals clause on a
// loop, at the same share, so the body keeps it and so does the method.
func (t *translator) globalLoopInvariant(fd *gnolang.FuncDecl) string {
	if fd == nil || fd.Name == "" {
		return ""
	}
	if all := t.globalTerms(t.declName(fd)); all != "" {
		return "invariant " + all + t.loopInv(t.declName(fd))
	}
	return ""
}

// loopInv carries the package invariant across a loop in a method that
// assumes it and writes none of its globals: only a re-entering call could
// change them, and that gives it back.
func (t *translator) loopInv(m string) string {
	if t.lifting > 0 || len(t.invariants) == 0 || t.invFd == nil || !(t.isEntryDecl(t.invFd) || t.invReq[m]) {
		return ""
	}
	for _, g := range t.invariantGlobals() {
		if t.globalWrit[m][g] {
			return ""
		}
	}
	inv := t.invAtCall()
	inv = inv[:min(len(inv), len(t.invariants))]
	if len(inv) == 0 {
		return ""
	}
	return "\n    invariant " + strings.Join(inv, " && ")
}

// globalTerms is the conjunction both the contract and loops carry.
func (t *translator) globalTerms(method string) string {
	return t.globalTermsFor(t.globalNeed[method], method)
}

// globalTermsFor is globalTerms over an explicit set of globals.
func (t *translator) globalTermsFor(names []string, method string) string {
	if len(names) == 0 {
		return ""
	}
	var terms []string
	for _, n := range names {
		if cell := t.globalCell[n]; cell != "" {
			share := ""
			if !t.globalWrit[method][n] {
				share = ", 1/2"
			}
			// The cell is never replaced, so the field itself is only read.
			terms = append(terms, "acc("+globalLoc(n)+", 1/2)", "acc("+globalLoc(n)+"."+cell+share+")")
			continue
		}
		share := ", 1/2"
		if t.globalWrit[method][n] {
			share = ""
		}
		// A tree of objects nothing reassigns keeps its location: a wildcard
		// lets a helper read it without the caller forgetting the tree.
		if t.tinv.objTrees[n] != nil {
			if !t.treeGlobalWritten(n) {
				share = ", wildcard"
			}
			terms = append(terms, "acc("+globalLoc(n)+share+")",
				t.objectsTerm(globalLoc(n), !t.objectsWritten(method, n), t.tinv.boundOf[method]))
			continue
		}
		terms = append(terms, "acc("+globalLoc(n)+share+")")
		// A slot holds its value's environment whole, whatever share of it.
		if t.slotGlobals[n] != "" {
			terms = append(terms, fmt.Sprintf("(%s != null ==> ClosureEnv(%s))", globalLoc(n), globalLoc(n)))
		}
		terms = append(terms, t.globalStructFields(n, share)...)
		if isLitMethod(method) && share == "" {
			terms = append(terms, t.globalSliceFields(n, "")...)
		}
		terms = append(terms, t.globalElemTerms(n, share)...)
		terms = append(terms, t.globalPathTermsFor(method, n)...)
		terms = append(terms, t.calleePathTermsFor(method, n)...)
		if tree := t.treeTerm(method, n); tree != "" {
			terms = append(terms, tree)
		}
	}
	if t.nopanicOn() {
		// A guarded grant is a Bool, so every term has to be one: a bare
		// acc(...) beside it would be a permission in a Bool conjunction.
		for i := range terms {
			terms[i] = "(true ==> (" + terms[i] + "))"
		}
	}
	return strings.Join(terms, " && ")
}

// globalElemTerms is what an array or map global's elements need: an
// array's fixed length, and an unaliased map's contents.
func (t *translator) globalElemTerms(name, share string) []string {
	if t.ti == nil || t.ti.pkg == nil {
		return nil
	}
	v, ok := t.ti.pkg.Scope().Lookup(name).(*types.Var)
	if !ok {
		return nil
	}
	if a, ok := v.Type().Underlying().(*types.Array); ok && strings.HasPrefix(t.globals[name], "Seq[") {
		return []string{fmt.Sprintf("|%s| == %d", globalLoc(name), a.Len())}
	}
	if t.globalMap[name] {
		if f := t.mapField(v.Type()); f != "" {
			return []string{t.globalGrant(name, globalLoc(name)+"."+f, share)}
		}
	}
	return nil
}

// pathGrant is globalGrant for a path of fields: no ticket below a nil.
func (t *translator) pathGrant(name, loc, share string) string {
	if t.nopanicOn() {
		return t.nopanicGrant(name, loc, share)
	}
	base, ok := nopanicGrantBase(loc)
	if !ok || base == globalLoc(name) && (t.globalNonNil[name] || !t.nilable(name)) {
		return "acc(" + loc + share + ")"
	}
	return "(" + base + " != null ==> acc(" + loc + share + "))"
}

// nilable says package variable name can hold null; a nil slice is an object.
func (t *translator) nilable(name string) bool {
	v, ok := t.ti.pkg.Scope().Lookup(name).(*types.Var)
	return !ok || !isStructValue(v.Type()) && !isSliceType(v.Type())
}

// globalPathTermsFor is the inferred element-field permissions for one
// global, after the global's own access and element facts (T107d). A slice
// element path also needs its index below the slice length, or the access
// is not well-formed.
func (t *translator) globalPathTermsFor(method, name string) []string {
	var out []string
	for _, p := range t.globalPathTerms[method][name] {
		share := ", 1/2"
		if p.write {
			share = ""
		}
		if term := t.pathGrant(name, p.loc, share); term != "" {
			out = append(out, term)
		}
	}
	sort.Strings(out)
	return out
}

// calleePathTermsFor is the field permissions a declared callee's contract
// asks of a package-variable actual (T119), by caller method and global.
func (t *translator) calleePathTermsFor(method, name string) []string {
	terms := t.calleePathTerms[method][name]
	if len(terms) == 0 {
		return nil
	}
	cov := t.invCovered(method)
	var out []string
	for _, p := range terms {
		if cov[p.loc] {
			continue
		}
		share := ", 1/2"
		if p.write {
			share = ""
		}
		if term := t.pathGrant(name, p.loc, share); term != "" {
			out = append(out, term)
		}
	}
	sort.Strings(out)
	return out
}

// litGlobalClauses are the global terms a function-value trampoline forwards
// for one contract: per lifted literal tag fitted to it, the same conjunction
// the literal's own entry contract carries, guarded by that tag so one
// trampoline can serve every literal of the same shape (T123). A non-empty
// shape keeps a bare fnvalue trampoline to the literals that have it.
func (t *translator) litGlobalClauses(contract, shape string) []string {
	var tags []int
	for tag, c := range t.litTagCon {
		if c != contract {
			continue
		}
		if !t.litEmitted[tag] {
			continue
		}
		if shape != "" && t.litShape[tag] != shape {
			continue
		}
		tags = append(tags, tag)
	}
	sort.Ints(tags)
	// Viper's grammar takes every requires before the first ensures, so the
	// per-tag guarded clauses are grouped by kind, not by tag.
	var reqs, enss []string
	for _, tag := range tags {
		all := t.globalTerms(fmt.Sprintf("lit%d", tag))
		if all == "" {
			continue
		}
		guard := fmt.Sprintf("closureTag(%s) == %d ==> %s", envParam, tag, all)
		reqs = append(reqs, "requires "+guard)
		enss = append(enss, "ensures  "+guard)
	}
	return append(reqs, enss...)
}

// calleePathLitClauses restates a lifted literal's callee field permissions
// as requires/ensures pairs, since a literal is its own entry method. The
// variable's own access term comes first, as an entry's globals clause
// does, so the field term below is well-formed (T119 round 4).
func (t *translator) calleePathLitClauses(name string) []string {
	var out []string
	for _, g := range sortedKeys(t.calleePathTerms[name]) {
		loc := globalLoc(g)
		out = append(out, "requires acc("+loc+", 1/2)", "ensures  acc("+loc+", 1/2)")
		for _, p := range t.calleePathTerms[name][g] {
			share := ", 1/2"
			if p.write {
				share = ""
			}
			if term := t.pathGrant(g, p.loc, share); term != "" {
				out = append(out, "requires "+term, "ensures  "+term)
			}
		}
	}
	return out
}

// noteGlobalPathField records a heap field of a literal-indexed package
// array or slice element path, so the method's contract grants it.
func (t *translator) noteGlobalPathField(x *gnolang.SelectorExpr, slot string) {
	name, idx, ok := t.literalElemGlobal(x.X)
	if !ok {
		return
	}
	t.noteGlobalPathTerm(name, slot, t.writePathContains(x), idx)
}

// noteGlobalPathTerm stores one inferred field permission, deduplicating
// and letting a write win over a read of the same location.
func (t *translator) noteGlobalPathTerm(name, loc string, write bool, idx string) {
	for _, method := range t.globalMethods() {
		m := t.globalPathTerms[method]
		if m == nil {
			m = map[string][]pathTerm{}
			t.globalPathTerms[method] = m
		}
		for i, p := range m[name] {
			if p.loc == loc {
				m[name][i].write = p.write || write
				return
			}
		}
		m[name] = append(m[name], pathTerm{loc: loc, idx: idx, write: write})
	}
}

// noteCalleeGlobalTerm stores one field permission a declared callee's
// contract asks of a package-variable actual, on the current caller (or the
// lifted literal being translated), deduplicating and letting a write win.
// A term the method already holds through another contract clause is dropped:
// two permissions to one location would sum to more than the location has
// (T119 round 5).
func (t *translator) noteCalleeGlobalTerm(name, loc, gno string, write bool) {
	for _, method := range t.globalMethods() {
		if t.calleeTermHeld(method, name, loc, gno) {
			continue
		}
		m := t.calleePathTerms[method]
		if m == nil {
			m = map[string][]pathTerm{}
			t.calleePathTerms[method] = m
		}
		found := false
		for i, p := range m[name] {
			if p.loc == loc {
				m[name][i].write = p.write || write
				found = true
				break
			}
		}
		if !found {
			m[name] = append(m[name], pathTerm{loc: loc, write: write})
		}
	}
}

// calleeTermHeld reports whether the method's contract already grants
// permission to loc through another clause it carries: a T107d element-path
// term, the global's own entry permissions, or a package-invariant holder
// clause. gno is the location as written in Gno (global.field).
func (t *translator) calleeTermHeld(method, name, loc, gno string) bool {
	for _, p := range t.globalPathTerms[method][name] {
		if p.loc == loc {
			return true
		}
	}
	if t.ti != nil && t.ti.pkg != nil {
		share := ", 1/2"
		if t.globalWrit[method][name] {
			share = ""
		}
		for _, term := range t.globalStructFields(name, share) {
			if l, ok := accTermLoc(term); ok && l == loc {
				return true
			}
		}
		for _, term := range t.globalElemTerms(name, share) {
			if l, ok := accTermLoc(term); ok && l == loc {
				return true
			}
		}
	}
	if gno != "" && t.methodCarriesInvariant(method) {
		for _, inv := range t.invariants {
			if invariantHoldsPath(inv, gno) {
				return true
			}
		}
	}
	return false
}

// addPathTerm appends one inferred field permission to a list, deduplicating
// by location and letting a write win over a read of the same location.
func addPathTerm(list []pathTerm, p pathTerm) []pathTerm {
	for i, q := range list {
		if q.loc == p.loc {
			list[i].write = q.write || p.write
			return list
		}
	}
	return append(list, p)
}

// addCalleePath records one field permission a method must hold.
func addCalleePath(paths map[string]map[string][]pathTerm, method, name string, p pathTerm) map[string]map[string][]pathTerm {
	if paths == nil {
		paths = map[string]map[string][]pathTerm{}
	}
	if paths[method] == nil {
		paths[method] = map[string][]pathTerm{}
	}
	paths[method][name] = addPathTerm(paths[method][name], p)
	return paths
}

// trampolineCalleeTerms records, on every caller of a fnvalue trampoline, the
// field permissions the trampoline's generated requires ask of package
// globals beyond what the caller's own entry permissions already carry: a
// slice global's header fields and a lifted literal's own path terms (T123
// round 2). The trampoline forwards the literal's global terms per tag, so a
// caller must hold the same fields at the call. globalClosure has already
// followed the callee edge for the variable names; the per-field terms are
// gathered here, once the closure answers are known.
func (t *translator) trampolineCalleeTerms(calleePaths map[string]map[string][]pathTerm) map[string]map[string][]pathTerm {
	for tag, shape := range t.litShape {
		if shape == "" || t.litTagCon[tag] != "" || !t.litEmitted[tag] {
			continue
		}
		lit := fmt.Sprintf("lit%d", tag)
		extra := map[string][]pathTerm{}
		for _, n := range t.globalNeed[lit] {
			if t.globalWrit[lit][n] {
				for _, term := range t.globalSliceFields(n, "") {
					if loc, ok := accTermLoc(term); ok {
						extra[n] = addPathTerm(extra[n], pathTerm{loc: loc, write: true})
					}
				}
			}
			for _, p := range t.globalPathTerms[lit][n] {
				extra[n] = addPathTerm(extra[n], p)
			}
			for _, p := range t.calleePathTerms[lit][n] {
				extra[n] = addPathTerm(extra[n], p)
			}
		}
		for caller, callees := range t.globalCalls {
			if !callees[shape] {
				continue
			}
			for n, ps := range extra {
				for _, p := range ps {
					calleePaths = addCalleePath(calleePaths, caller, n, p)
				}
			}
		}
	}
	return calleePaths
}

// accTermLoc extracts the location of one generated `acc(loc, share)` term,
// skipping the parentheses inside a `globals()` location.
func accTermLoc(term string) (string, bool) {
	rest, ok := strings.CutPrefix(unguarded(term), "acc(")
	if !ok {
		return "", false
	}
	depth := 0
	for i := 0; i < len(rest); i++ {
		switch rest[i] {
		case '(':
			depth++
		case ')':
			if depth == 0 {
				return strings.TrimSpace(rest[:i]), true
			}
			depth--
		case ',':
			if depth == 0 {
				return strings.TrimSpace(rest[:i]), true
			}
		}
	}
	return "", false
}

// methodCarriesInvariant reports whether a method's generated contract has a
// package-invariant holder clause (an entry that owes it, or a function that
// reaches a re-entering call).
func (t *translator) methodCarriesInvariant(method string) bool {
	fd := t.ptFuncs[method]
	if fd == nil {
		return false
	}
	if t.isEntryDecl(fd) && t.entryNeedsInv(fd) {
		return true
	}
	return t.invReq[method]
}

// invariantHoldsPath reports whether a raw package-invariant clause grants
// permission to the Gno location gno (owns/reads/acc, any share).
func invariantHoldsPath(inv, gno string) bool {
	loc := regexp.QuoteMeta(gno)
	return regexp.MustCompile(`\b(?:owns|reads|acc)\s*\(\s*` + loc + `\s*(?:,|\))`).MatchString(inv)
}

// the path currently being assigned, so an intermediate field of a written
// path is granted in full too.
func (t *translator) writePathContains(x gnolang.Expr) bool {
	for e := t.writeAt; e != nil; {
		if e == x {
			return true
		}
		switch v := e.(type) {
		case *gnolang.SelectorExpr:
			e = v.X
		case *gnolang.IndexExpr:
			e = v.X
		case *gnolang.StarExpr:
			e = v.X
		default:
			return false
		}
	}
	return false
}

// literalElemGlobal reports whether e is a path g[k].f... with a literal
// index on a package-level array or slice of pointer-to-struct elements,
// and names that global.
func (t *translator) literalElemGlobal(e gnolang.Expr) (name, idx string, ok bool) {
	if t.ti == nil || t.ti.pkg == nil {
		return "", "", false
	}
	var index gnolang.Expr
	for {
		switch x := e.(type) {
		case *gnolang.SelectorExpr:
			e = x.X
		case *gnolang.IndexExpr:
			if index != nil {
				return "", "", false // only the root index is allowed
			}
			index = x.Index
			e = x.X
		case *gnolang.NameExpr:
			if index == nil || t.locals[string(x.Name)] || !t.ti.isGlobal(x.GetSpan()) {
				return "", "", false
			}
			lit, ok := t.literalIndex(index)
			if !ok {
				return "", "", false
			}
			v, ok := t.ti.pkg.Scope().Lookup(string(x.Name)).(*types.Var)
			if !ok {
				return "", "", false
			}
			arr, ok := v.Type().Underlying().(*types.Array)
			if !ok {
				return "", "", false
			}
			ptr, ok := arr.Elem().(*types.Pointer)
			if !ok || !isStructValue(ptr.Elem()) {
				return "", "", false
			}
			return string(x.Name), lit, true
		default:
			return "", "", false
		}
	}
}

// literalIndex renders a literal integer index, or reports it is not one.
func (t *translator) literalIndex(e gnolang.Expr) (string, bool) {
	c := t.constantAt(e.GetSpan())
	if c == nil || c.Kind() != constant.Int {
		return "", false
	}
	return c.ExactString(), true
}

// isLitMethod reports whether a method is a lifted literal (lit1, lit2, ...).
func isLitMethod(m string) bool {
	if len(m) <= 3 || !strings.HasPrefix(m, "lit") {
		return false
	}
	for _, r := range m[3:] {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// globalSliceFields is permission to the header fields of a slice global a
// lifted literal writes through append or copy (T123). Only a write needs the
// full header; a read share is left to whatever else holds it, so a literal
// that merely iterates a slice does not restate it.
func (t *translator) globalSliceFields(name, share string) []string {
	if t.ti == nil || t.ti.pkg == nil {
		return nil
	}
	v, ok := t.ti.pkg.Scope().Lookup(name).(*types.Var)
	if !ok || !isSliceType(v.Type()) {
		return nil
	}
	loc := globalLoc(name)
	out := []string{
		"acc(" + loc + ".slice_arr" + share + ")",
		"acc(" + loc + ".slice_off" + share + ")",
		"acc(" + loc + ".slice_len" + share + ")",
		"acc(" + loc + ".slice_cap" + share + ")",
	}
	if share == "" {
		if ef := t.sliceElem(v.Type()); ef != "" {
			q := t.bound()
			out = append(out,
				loc+".slice_off >= 0 && 0 <= "+loc+".slice_len && "+loc+".slice_len <= "+loc+".slice_cap",
				fmt.Sprintf("(forall %s: Int :: { aloc(%s.slice_arr, %s) } %s.slice_off <= %s && %s < %s.slice_off + %s.slice_cap ==> acc(aloc(%s.slice_arr, %s).%s))",
					q, loc, q, loc, q, q, loc, loc, loc, q, ef))
		}
	}
	return out
}

// globalStructFields is permission to the fields of the object a struct
// global is stored as: reading it by value or by field touches them.
func (t *translator) globalStructFields(name, share string) []string {
	if t.ti == nil || t.ti.pkg == nil {
		return nil
	}
	v, ok := t.ti.pkg.Scope().Lookup(name).(*types.Var)
	// A type with pointer methods owns its fields through their contracts
	// (an avl.Tree's predicate); a share here beside it would be vacuous.
	if !ok || !isStructValue(v.Type()) || hasPointerMethods(v.Type()) {
		return nil
	}
	key := strings.TrimSuffix(t.adtFor(v.Type()), "_v")
	if key == "" {
		return nil
	}
	owner := t.heapOwner(key)
	t.heapFieldsFor(owner, v.Type(), noSpan)
	var out []string
	for _, f := range t.fields[key] {
		loc := fmt.Sprintf("%s.%s_%s", globalLoc(name), owner, f.name)
		out = append(out, "acc("+loc+share+")")
		if f.cell != "" {
			// The cell is the pointer's target, so a write through it needs
			// the field whole even when the field itself is only read.
			out = append(out, "acc("+loc+"."+f.cell+")")
		}
	}
	return out
}

// findWrittenGlobals marks the package-level variables something in the
// package assigns to. Only those need a location: one that is only read
// -- every `var ErrX = errors.New(...)` is one -- stays the nullary
// function it has always been, which keeps its non-nil premise and
// leaves every contract that does not touch it exactly as written.
func (t *translator) findWrittenGlobals(files []*gnolang.FileNode, srcs [][]string, tis []*typeIndex) {
	t.pkgFiles = files
	t.pkgTIs = tis
	addressed := map[string]bool{}
	defer func() {
		t.globalAddressed = addressed
		t.opaqueGlobals(files, srcs, tis, addressed)
	}()
	t.untranslatedWrites(tis)
	t.findNonNil(files, tis)
	for i, fn := range files {
		t.lines, t.ti = srcs[i], tis[i]
		for _, ln := range t.ti.badLenLines() {
			if declAtLine(fn, ln) == nil {
				t.errs = append(t.errs, fmt.Sprintf("%d: array length: %s", ln, inexactConstMsg))
			}
		}
		mark := func(e gnolang.Expr) {
			// a[i] = v and a[i].f = v on an array value rewrite the whole
			// sequence, so the array global needs a location too.
			for at := e; ; {
				if ix, ok := at.(*gnolang.IndexExpr); ok && t.isArrayExpr(ix.X) {
					at = ix.X
					e = at
					continue
				}
				sel, ok := at.(*gnolang.SelectorExpr)
				if !ok || isPointer(t.ti.at(sel.X.GetSpan())) {
					break
				}
				at = sel.X
			}
			// m[k] = v writes the map's object: the global holds it.
			if ix, ok := e.(*gnolang.IndexExpr); ok && isMapType(t.ti.at(ix.X.GetSpan())) {
				if n, ok := ix.X.(*gnolang.NameExpr); ok && t.ti.isGlobal(n.GetSpan()) {
					if _, seen := t.globalMap[string(n.Name)]; !seen {
						t.globalMap[string(n.Name)] = true
					}
					e = n
				}
			}
			name, ok := e.(*gnolang.NameExpr)
			if !ok {
				return
			}
			if !t.ti.isGlobal(name.GetSpan()) {
				return
			}
			t.noteGlobal(string(name.Name), t.viperOf(t.ti.at(name.GetSpan())))
		}
		// A map global stored from anything but a fresh map may share its
		// object with another name, so its contents get no permission here.
		shared := func(l, r gnolang.Expr) {
			if n, ok := l.(*gnolang.NameExpr); ok && t.ti.isGlobal(n.GetSpan()) &&
				isMapType(t.ti.at(n.GetSpan())) && !t.freshMap(r) {
				t.globalMap[string(n.Name)] = false
			}
			if n, ok := l.(*gnolang.NameExpr); ok && t.ti.isGlobal(n.GetSpan()) && !t.freshPtr(r) && !t.freshMap(r) {
				t.globalShare[string(n.Name)] = true
			}
		}
		for _, d := range fn.Decls {
			vd, ok := d.(*gnolang.ValueDecl)
			if !ok || len(vd.Values) == 0 || t.ti == nil || t.ti.pkg == nil {
				continue
			}
			for i, n := range vd.NameExprs {
				r := gnolang.Expr(nil)
				if len(vd.Values) == len(vd.NameExprs) {
					r = vd.Values[i]
				}
				v, ok := t.ti.pkg.Scope().Lookup(string(n.Name)).(*types.Var)
				if ok && isMapType(v.Type()) && !t.freshMap(r) {
					t.globalMap[string(n.Name)] = false
				}
				if ok && !t.freshPtr(r) && !t.freshMap(r) {
					t.globalShare[string(n.Name)] = true
				}
			}
		}
		gnolang.Transcribe(fn, func(ns []gnolang.Node, ftype gnolang.TransField, index int,
			n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
			if stage != gnolang.TRANS_ENTER {
				return n, gnolang.TRANS_CONTINUE
			}
			if len(ns) > 1 {
				if _, start := ns[1].(*gnolang.ValueDecl); start {
					switch x := n.(type) {
					case *gnolang.RefExpr:
						t.refuseSharedStart(x.X)
					case *gnolang.SliceExpr:
						if t.isArrayExpr(x.X) {
							t.refuseSharedStart(x.X)
						}
					case *gnolang.SelectorExpr:
						if typ := t.ti.at(x.X.GetSpan()); t.pointerReceiver(x) && !isPointer(typ) {
							t.refuseSharedStart(x.X)
						}
					case *gnolang.NameExpr, *gnolang.IndexExpr, *gnolang.StarExpr, *gnolang.TypeAssertExpr, *gnolang.CallExpr:
						// a value read, whose own place nothing keeps
					default:
						unlisted(x, kLeads) // only a second name for a variable's place
					}
				}
			}
			switch x := n.(type) {
			case *gnolang.AssignStmt:
				for i, l := range x.Lhs {
					mark(l)
					if len(x.Rhs) == len(x.Lhs) {
						shared(l, x.Rhs[i])
					} else {
						shared(l, nil)
					}
				}

			case *gnolang.IncDecStmt:
				mark(x.X)
			case *gnolang.CallExpr:
				if fn, ok := x.Func.(*gnolang.NameExpr); ok && fn.Name == "delete" && t.ti.isBuiltin(fn.GetSpan()) && len(x.Args) == 2 {
					if n, ok := x.Args[0].(*gnolang.NameExpr); ok && t.ti.isGlobal(n.GetSpan()) && isMapType(t.ti.at(n.GetSpan())) {
						if _, seen := t.globalMap[string(n.Name)]; !seen {
							t.globalMap[string(n.Name)] = true
						}
						t.noteGlobal(string(n.Name), t.viperOf(t.ti.at(n.GetSpan())))
					}
				}
			case *gnolang.RangeStmt:
				if x.Op == gnolang.ASSIGN {
					for _, e := range []gnolang.Expr{x.Key, x.Value} {
						if e != nil {
							mark(e)
							shared(e, nil)
						}
					}
				}
			case *gnolang.SelectorExpr:
				// x.M with a pointer receiver takes &x only when x is not already a pointer.
				if t.pointerReceiver(x) {
					t.noteGlobalCell(x.X)
					if typ := t.ti.at(x.X.GetSpan()); typ == nil {
						addressedName(x.X, addressed)
					} else if _, isPtr := typ.Underlying().(*types.Pointer); !isPtr {
						addressedName(x.X, addressed)
					}
				}
			case *gnolang.RefExpr:
				t.noteGlobalCell(x.X)
				addressedName(x.X, addressed)
				if n, ok := x.X.(*gnolang.NameExpr); ok && t.ti.isGlobal(n.GetSpan()) {
					t.globalShare[string(n.Name)] = true
				}
			case *gnolang.SliceExpr: // a second name for an array
				if t.isArrayExpr(x.X) {
					mark(x.X)
					addressedName(x.X, addressed)
				}
			case *gnolang.NameExpr, *gnolang.IndexExpr, *gnolang.StarExpr, *gnolang.TypeAssertExpr:
				// a value read, whose own place nothing keeps
			default:
				unlisted(n, kWrites|kLeads) // only what writes a variable or keeps its place
			}
			return n, gnolang.TRANS_CONTINUE
		})
	}
}

// untranslatedWrites marks as written every global a package file NOT under
// translation assigns or takes the address of: a call into that file may
// change it, so it cannot be a constant here (T256 F2). It also records
// whether a dynamic call may reach such a file's code (sibFuncs).
var identWord = regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_]*`)

func (t *translator) untranslatedWrites(tis []*typeIndex) {
	here := map[string]bool{".gnobuiltins.gno": true}
	for _, ti := range tis {
		if ti != nil {
			here[ti.self] = true
		}
	}
	// every index holds the whole package's files: the first usable one does
	i := slices.IndexFunc(tis, func(ti *typeIndex) bool { return ti != nil && ti.pkg != nil && ti.goInfo != nil })
	if i >= 0 {
		ti := tis[i]
		t.ti = ti
		// only a global these files name can matter to a proof here; marking
		// any other would let its bare name shadow a local of theirs
		named := map[types.Object]bool{}
		pkgName := ""
		for _, f := range ti.goFiles {
			if base := filepath.Base(ti.goFset.Position(f.Pos()).Filename); base == ti.self {
				pkgName = f.Name.Name
			} else if !here[base] {
				continue
			}
			ast.Inspect(f, func(n ast.Node) bool {
				if id, ok := n.(*ast.Ident); ok {
					if o := ti.goInfo.Uses[id]; o != nil {
						named[o] = true
					} else if o := ti.goInfo.Defs[id]; o != nil {
						named[o] = true
					}
				}
				return true
			})
		}
		// A contract names a global by its bare name, unless the function it is
		// about has a parameter or a variable of that name there (FP-197).
		inSpec := func(text string, own func(string) bool) {
			// line by line: an open quote hides nothing below it
			for line := range strings.SplitSeq(text, "\n") {
				line = strings.TrimSpace(line)
				line = strings.TrimPrefix(strings.TrimPrefix(line, "//"), "/*")
				toks := specTokens(line)
				for i, tok := range toks {
					g, raw := strings.CutPrefix(tok.lit, "glob_")
					if tok.tok != token.IDENT || !raw && i > 0 && toks[i-1].tok == token.PERIOD {
						continue
					}
					if o := ti.pkg.Scope().Lookup(g); o != nil && (raw || !own(g)) {
						named[o] = true
					}
				}
			}
		}
		for _, text := range sidecarTexts() {
			inSpec(text, func(string) bool { return false })
		}
		for _, f := range ti.goFiles {
			if !here[filepath.Base(ti.goFset.Position(f.Pos()).Filename)] {
				continue
			}
			for _, cg := range f.Comments {
				var all strings.Builder
				for _, c := range cg.List {
					if strings.Contains(c.Text, "@") {
						all.WriteString(c.Text + "\n")
					}
				}
				inSpec(all.String(), ti.ownNames(f, cg))
			}
		}
		root := func(e ast.Expr) {
			field := false
		strip:
			for {
				switch x := e.(type) {
				case *ast.ParenExpr:
					e = x.X
				case *ast.IndexExpr:
					e = x.X
				case *ast.SelectorExpr:
					if s := ti.goInfo.Selections[x]; s == nil || s.Indirect() || isPointer(s.Recv()) {
						return // a field of an object, not the variable
					}
					e, field = x.X, true
				case *ast.StarExpr:
					return // a pointee, not the variable
				default:
					break strip
				}
			}
			id, ok := e.(*ast.Ident)
			if !ok {
				return
			}
			v, ok := ti.goInfo.Uses[id].(*types.Var)
			if !ok || !named[v] || v.Pkg() != ti.pkg || ti.pkg.Scope().Lookup(v.Name()) != v {
				return
			}
			// An array variable is one value, its elements' fields included; a
			// struct variable is an object, whose fields are held one by one.
			if _, arr := v.Type().Underlying().(*types.Array); field && !arr {
				return
			}
			t.noteGlobal(v.Name(), t.viperOf(v.Type()))
			t.globalShare[v.Name()] = true
			t.globalNonNil[v.Name()] = false
			if isMapType(v.Type()) {
				t.globalMap[v.Name()] = false // its object may be replaced there
			}
		}
		if !t.library {
			for _, name := range ti.pkg.Scope().Names() { // sorted: globals are numbered as met
				v, ok := ti.pkg.Scope().Lookup(name).(*types.Var)
				if ok && named[v] && ti.setOutside(v, pkgName) {
					t.noteGlobal(v.Name(), t.viperOf(v.Type()))
				} else if ok && named[v] && v.Exported() && ti.realm == "" {
					t.asLibrary = append(t.asLibrary, v.Name())
				}
			}
		}
		sibDecl, noted := map[types.Object]bool{}, map[types.Object]bool{}
		for _, f := range ti.goFiles {
			// a file of another package name shares only the directory
			if here[filepath.Base(ti.goFset.Position(f.Pos()).Filename)] || f.Name.Name != pkgName {
				continue
			}
			ast.Inspect(f, func(n ast.Node) bool {
				switch x := n.(type) {
				case *ast.FuncLit:
					t.sibFuncs = true
				case *ast.FuncDecl:
					if x.Recv != nil || ast.IsExported(x.Name.Name) {
						// an interface value may dispatch to it; any dynamic
						// call may re-enter an exported function from outside
						t.sibFuncs = true
					} else if o := ti.goInfo.Defs[x.Name]; o != nil {
						sibDecl[o] = true
					}
				default:
					unlisted(n, 0) // the writes are writeSites', below
				}
				for _, w := range writeSites(n, ti.goInfo) {
					root(w)
					if !takesAddress(n) {
						continue
					}
					if id, ok := ast.Unparen(w).(*ast.Ident); ok && named[ti.goInfo.Uses[id]] && ti.pkg.Scope().Lookup(id.Name) == ti.goInfo.Uses[id] {
						t.cellForGlobal(id.Name, ti.goInfo.Uses[id].Type())
					}
					if g := goNoAddress(ti, w); g != nil && named[g] && !noted[g] {
						noted[g] = true
						t.errs = append(t.errs, fmt.Sprintf("0: unsupported: %s shares %s, by its address or a slice of it, because %s is a value here that has no address; check the two files together", filepath.Base(ti.goFset.Position(n.Pos()).Filename), g.Name(), g.Name()))
					}
				}
				return true
			})
		}
		// a sibling function named anywhere but as a callee is a value
		called := map[*ast.Ident]bool{}
		for _, f := range ti.goFiles {
			if f.Name.Name != pkgName {
				continue
			}
			ast.Inspect(f, func(n ast.Node) bool {
				if c, ok := n.(*ast.CallExpr); ok {
					if id, ok := ast.Unparen(c.Fun).(*ast.Ident); ok {
						called[id] = true
					}
				}
				if id, ok := n.(*ast.Ident); ok && !called[id] && sibDecl[ti.goInfo.Uses[id]] {
					t.sibFuncs = true
				}
				return true
			})
		}
	}
}

// ownNames tells the names a contract comment reads as the parameters or the
// variables of the function it stands in or above; a package rule has none.
func (ti *typeIndex) ownNames(f *ast.File, cg *ast.CommentGroup) func(string) bool {
	none := func(string) bool { return false }
	for _, d := range f.Decls {
		if d.End() < cg.Pos() {
			continue
		}
		fd, ok := d.(*ast.FuncDecl)
		if !ok {
			return none
		}
		scope := ti.goInfo.Scopes[fd.Type] // nil: declared twice, not checked
		own := map[string]bool{}
		for _, l := range []*ast.FieldList{fd.Recv, fd.Type.Params, fd.Type.Results} {
			for i := 0; l != nil && i < len(l.List); i++ {
				for _, id := range l.List[i].Names {
					own[id.Name] = true
				}
			}
		}
		if cg.Pos() > fd.Pos() && scope != nil {
			return func(w string) bool {
				in := scope.Innermost(cg.Pos())
				if in == nil {
					in = scope
				}
				at, _ := in.LookupParent(w, cg.Pos())
				return at != nil && at != ti.pkg.Scope() && at != types.Universe
			}
		}
		for _, c := range cg.List {
			if cg.Pos() < fd.Pos() && fileKeyword(specClauseText(c.Text)) {
				return none
			}
		}
		return func(w string) bool { return own[w] }
	}
	return none
}

// takesAddress: n keeps a way to write its operand, and is no write itself.
func takesAddress(n ast.Node) bool {
	switch n.(type) {
	case *ast.UnaryExpr, *ast.SliceExpr, *ast.SelectorExpr:
		return true
	default:
		unlisted(n, kLeads) // only what keeps a place; a store does not
	}
	return false
}

// goNoAddress is noAddress over a file not under translation.
func goNoAddress(ti *typeIndex, e ast.Expr) types.Object {
	inArray := isArrayType(ti.goInfo.TypeOf(e))
	for {
		switch x := e.(type) {
		case *ast.ParenExpr:
			e = x.X
			continue
		case *ast.IndexExpr:
			if !isArrayType(ti.goInfo.TypeOf(x.X)) {
				return nil
			}
			e, inArray = x.X, true
			continue
		case *ast.SelectorExpr:
			if !isStructValue(ti.goInfo.TypeOf(x.X)) {
				return nil
			}
			e = x.X
			continue
		case *ast.Ident:
			v, ok := ti.goInfo.Uses[x].(*types.Var)
			if !ok || v.Parent() != ti.pkg.Scope() {
				return nil
			}
			switch v.Type().Underlying().(type) {
			case *types.Basic, *types.Struct:
				if !inArray {
					return nil
				}
			}
			return v
		case *ast.StarExpr, *ast.CallExpr, *ast.TypeAssertExpr, *ast.SliceExpr:
			// an object that a pointer or a slice leads to, not a variable's value
		case *ast.CompositeLit: // a new value
		default:
			unlisted(x, kValue) // only what leads on to a variable
		}
		return nil
	}
}

// storeSites lists the places the statement n stores in: assignment targets,
// ++/--, and a range with =. Any other node stores in none.
func storeSites(n ast.Node) []ast.Expr {
	switch x := n.(type) {
	case *ast.AssignStmt:
		return x.Lhs
	case *ast.IncDecStmt:
		return []ast.Expr{x.X}
	case *ast.RangeStmt:
		if x.Tok == token.ASSIGN {
			return slices.DeleteFunc([]ast.Expr{x.Key, x.Value}, func(e ast.Expr) bool { return e == nil })
		}
	case *ast.CallExpr: // append, copy and delete write behind a value: callsBuiltin is asked for those
	default:
		unlisted(n, kWrites) // only what stores in a place
	}
	return nil
}

// writeSites lists what n writes or lets be written later: storeSites, &x,
// x[:] of an array value, and the receiver of a pointer method called or taken
// as a value on a value.
func writeSites(n ast.Node, info *types.Info) []ast.Expr {
	switch x := n.(type) {
	case *ast.AssignStmt, *ast.IncDecStmt, *ast.RangeStmt:
		return storeSites(n)
	case *ast.UnaryExpr:
		if x.Op == token.AND {
			return []ast.Expr{x.X}
		}
	case *ast.SliceExpr:
		if tv, ok := info.Types[x.X]; ok && tv.Type != nil {
			if _, isArr := tv.Type.Underlying().(*types.Array); isArr {
				return []ast.Expr{x.X}
			}
		}
	case *ast.SelectorExpr:
		// x.M, called or taken as a value: a call is a CallExpr around this
		if s := info.Selections[x]; s != nil && s.Kind() == types.MethodVal {
			_, ptrRecv := s.Obj().Type().(*types.Signature).Recv().Type().(*types.Pointer)
			_, ptrX := s.Recv().Underlying().(*types.Pointer)
			if ptrRecv && !ptrX {
				return []ast.Expr{x.X}
			}
		}
	case *ast.CallExpr: // append, copy and delete write behind a value: callsBuiltin is asked for those
	case *ast.Ident, *ast.ParenExpr, *ast.IndexExpr, *ast.StarExpr, *ast.TypeAssertExpr:
		// a value read, whose own place nothing keeps
	default:
		unlisted(n, kWrites|kLeads) // only what writes a place or keeps it
	}
	return nil
}

func addressedName(e gnolang.Expr, into map[string]bool) {
	for {
		switch x := e.(type) {
		case *gnolang.NameExpr:
			into[string(x.Name)] = true
			return
		case *gnolang.SelectorExpr:
			e = x.X
		case *gnolang.IndexExpr:
			e = x.X
		default:
			return
		}
	}
}

// opaqueGlobals holds a written struct global by its ADT value when its
// type is imported with pointer methods, nothing here takes its address,
// and no spec module in scope names the type: nothing can own its fields.
func (t *translator) opaqueGlobals(files []*gnolang.FileNode, srcs [][]string, tis []*typeIndex, addressed map[string]bool) {
	adt, named := map[string]string{}, map[string]bool{}
	for i := range files {
		t.lines, t.ti = srcs[i], tis[i]
		if t.ti == nil || t.ti.pkg == nil {
			continue
		}
		for _, name := range t.globalOrder {
			v, ok := t.ti.pkg.Scope().Lookup(name).(*types.Var)
			if !ok || t.globals[name] != "Ref" || addressed[name] || t.globalCell[name] != "" ||
				!isStructValue(v.Type()) || !hasPointerMethods(v.Type()) {
				continue
			}
			nt, ok := v.Type().(*types.Named)
			if !ok || nt.Obj().Pkg() == nil || nt.Obj().Pkg() == t.ti.pkg {
				continue
			}
			named[name] = named[name] || t.specNamesType(files[i], nt)
			adt[name] = t.adtFor(v.Type())
		}
	}
	for name, a := range adt {
		if !named[name] && strings.HasSuffix(a, "_v") {
			t.globals[name] = a
		}
	}
}

// specNamesType reports whether a spec module this file uses names typ.
func (t *translator) specNamesType(file *gnolang.FileNode, typ *types.Named) bool {
	var mods []string
	for _, line := range t.lines {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), "// @"); ok {
			if name, ok := parseUse(strings.TrimSpace(rest)); ok {
				mods = append(mods, name)
			}
		}
	}
	mods = append(mods, dropImpliedForSpec(mods, append(impliedModules(file), t.pkgImplied...))...)
	decls, _ := expandSpec(t, mods, map[string]bool{}, t.pkgHasValueMap)
	re := regexp.MustCompile(`\*` + regexp.QuoteMeta(typ.Obj().Pkg().Name()+"."+typ.Obj().Name()) + `\b`)
	return re.MatchString(strings.Join(decls, "\n"))
}

// findNonNil fills globalNonNil: a new object at the declaration and at every
// store. Any other map or pointer variable is nil until something sets it, and
// so it may be at an entry.
func (t *translator) findNonNil(files []*gnolang.FileNode, tis []*typeIndex) {
	set := func(n *gnolang.NameExpr, r gnolang.Expr) {
		was, seen := t.globalNonNil[string(n.Name)]
		t.globalNonNil[string(n.Name)] = (was || !seen) && r != nil && t.neverNil(r)
	}
	for i, fn := range files {
		t.ti = tis[i]
		for _, d := range fn.Decls {
			if vd, ok := d.(*gnolang.ValueDecl); ok && !vd.Const {
				for i := range vd.NameExprs {
					var r gnolang.Expr
					if len(vd.Values) == len(vd.NameExprs) {
						r = vd.Values[i]
					}
					set(&vd.NameExprs[i], r)
				}
			}
		}
	}
	for i, fn := range files {
		t.ti = tis[i]
		store := func(l, r gnolang.Expr) {
			if n, ok := l.(*gnolang.NameExpr); ok && t.ti.isGlobal(n.GetSpan()) {
				set(n, r)
			}
		}
		gnolang.Transcribe(fn, func(_ []gnolang.Node, _ gnolang.TransField, _ int, n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
			if stage != gnolang.TRANS_ENTER {
				return n, gnolang.TRANS_CONTINUE
			}
			switch x := n.(type) {
			case *gnolang.AssignStmt:
				for i, l := range x.Lhs {
					var r gnolang.Expr
					if len(x.Rhs) == len(x.Lhs) {
						r = x.Rhs[i]
					}
					store(l, r)
				}
			case *gnolang.RangeStmt:
				if x.Op == gnolang.ASSIGN {
					store(x.Key, nil)
					store(x.Value, nil)
				}
			case *gnolang.RefExpr:
				store(x.X, nil)
			case *gnolang.SelectorExpr: // x.M may set x through its pointer receiver
				if t.pointerReceiver(x) && !isPointer(t.ti.at(x.X.GetSpan())) {
					store(x.X, nil)
				}
			case *gnolang.NameExpr, *gnolang.IndexExpr, *gnolang.SliceExpr, *gnolang.StarExpr, *gnolang.TypeAssertExpr:
				// a value read; a slice of an array sets no map and no pointer variable
			case *gnolang.CallExpr, *gnolang.IncDecStmt: // append, copy, delete and ++ set no variable to nil
			default:
				unlisted(n, kWrites|kLeads) // only what sets a variable or keeps its place
			}
			return n, gnolang.TRANS_CONTINUE
		})
	}
}

// neverNil says r is a new map or object, and so not nil.
func (t *translator) neverNil(r gnolang.Expr) bool {
	if n, ok := r.(*gnolang.NameExpr); ok && t.ti.isUniverse(n, "nil") {
		return false
	}
	return t.freshMap(r) || t.freshPtr(r)
}

// globalGrant is the inferred ticket for a field of the object that map or
// pointer global name holds: none while it is nil.
func (t *translator) globalGrant(name, loc, share string) string {
	term := "acc(" + loc + share + ")"
	if t.globalNonNil[name] {
		return term
	}
	return "(" + globalLoc(name) + " != null ==> " + term + ")"
}

// freshPtr says r stores a pointer no other name holds: &T{...}, new(T), nil,
// or an oracle-checked fresh tree constructor (avl.NewTree, bptree.NewBPTree32).
func (t *translator) freshPtr(r gnolang.Expr) bool {
	switch r := r.(type) {
	case *gnolang.RefExpr:
		_, ok := r.X.(*gnolang.CompositeLitExpr)
		return ok
	case *gnolang.CallExpr:
		if n, ok := r.Func.(*gnolang.NameExpr); ok && t.ti.isUniverse(n, "new") {
			return true
		}
		if sel, ok := r.Func.(*gnolang.SelectorExpr); ok && len(r.Args) == 0 && t.ti != nil {
			if fn := t.ti.externFuncAt(sel.GetSpan(), string(sel.Sel)); fn != nil && fn.Pkg() != nil {
				switch fn.Pkg().Path() + "." + fn.Name() {
				case "gno.land/p/nt/avl/v0.NewTree", "gno.land/p/nt/bptree/v0.NewBPTree32":
					return true
				}
			}
		}
		return false
	case *gnolang.NameExpr:
		return t.ti.isUniverse(r, "nil")
	default:
		unlisted(r, 0) // false: another name may hold it
	}
	return false
}

// freshMap says r makes a map no other name holds: a literal, builtin make, or
// universe nil. Shadowed user functions named make/nil are never treated as fresh.
func (t *translator) freshMap(r gnolang.Expr) bool {
	switch r := r.(type) {
	case *gnolang.CompositeLitExpr:
		return true
	case *gnolang.CallExpr:
		n, ok := r.Func.(*gnolang.NameExpr)
		return ok && t.ti.isUniverse(n, "make")
	case *gnolang.NameExpr:
		return t.ti.isUniverse(r, "nil")
	default:
		unlisted(r, 0) // false: another name may hold it
	}
	return false
}

// refuseSharedStart refuses a start value that takes the address of e, or a
// slice of it, where e has none here (FP-204).
func (t *translator) refuseSharedStart(e gnolang.Expr) {
	if g := t.noAddress(e); g != "" {
		t.errorf(e.GetSpan(), "unsupported: a package variable's start value shares %s, by its address or a slice of it, because %s is a value here that has no address", g, g)
	}
}

// noAddress names the package variable e lies in where that is one value here
// with no address: a write through a pointer to it would not change it.
func (t *translator) noAddress(e gnolang.Expr) string {
	inArray := t.isArrayExpr(e)
	for at := e; ; {
		switch x := at.(type) {
		case *gnolang.IndexExpr:
			if !t.isArrayExpr(x.X) {
				return ""
			}
			at, inArray = x.X, true
			continue
		case *gnolang.SelectorExpr:
			if !isStructValue(t.ti.at(x.X.GetSpan())) {
				return ""
			}
			at = x.X
			continue
		case *gnolang.NameExpr:
			typ := t.ti.at(x.GetSpan())
			if typ == nil || !t.ti.isGlobal(x.GetSpan()) {
				return ""
			}
			if cell := ptrField(t.viperOf(typ)); inArray || !isStructValue(typ) && (cell == "" || cell == "ptr_Ref") {
				return string(x.Name)
			}
		case *gnolang.StarExpr, *gnolang.CallExpr, *gnolang.TypeAssertExpr, *gnolang.SliceExpr, *gnolang.RefExpr:
			// an object that a pointer or a slice leads to, not a variable's value
		case *gnolang.CompositeLitExpr: // a new value
		default:
			unlisted(x, kValue) // only what leads on to a variable
		}
		return ""
	}
}

// noteGlobalCell gives a scalar global a cell when its address is taken or
// a pointer method is called on it: the value needs a location of its own.
func (t *translator) noteGlobalCell(e gnolang.Expr) {
	name, ok := e.(*gnolang.NameExpr)
	if !ok || !t.ti.isGlobal(name.GetSpan()) {
		return
	}
	t.cellForGlobal(string(name.Name), t.ti.at(name.GetSpan()))
}

func (t *translator) cellForGlobal(name string, typ types.Type) {
	if typ == nil || isStructValue(typ) {
		return
	}
	if _, isArray := typ.Underlying().(*types.Array); isArray {
		return
	}
	cell := ptrField(t.viperOf(typ))
	if cell == "" || cell == "ptr_Ref" {
		return
	}
	t.noteGlobal(name, "Ref")
	t.globals[name] = "Ref"
	t.globalCell[name] = cell
}

// noteGlobalWriteTo records that an assignment writes a global, for
// the paths that do not reach assignTarget: `g++`, `g += 1`, an
// element of a global array, a field of a global struct. Missing one
// gives the function a read share where it needs a write, and the
// backend answers "insufficient permission" for a function that looks
// perfectly ordinary -- which is how `counter++` in r/demo/counter
// was found.
func (t *translator) noteGlobalWriteTo(l gnolang.Expr) {
	for {
		switch e := l.(type) {
		case *gnolang.NameExpr:
			if _, written := t.globals[string(e.Name)]; written && !t.locals[string(e.Name)] {
				t.touchGlobal(string(e.Name), true)
			} else if gs, aliased := t.refAliasGlobal[string(e.Name)]; aliased {
				for g := range gs {
					t.touchGlobal(g, true)
				}
			}
			return
		case *gnolang.SelectorExpr:
			l = e.X
		case *gnolang.IndexExpr:
			l = e.X
		case *gnolang.StarExpr:
			l = e.X
		default:
			return
		}
	}
}
