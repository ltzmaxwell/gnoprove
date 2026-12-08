package main

// Package-level variables.
//
// Gno has them and Viper does not, so each one becomes a field of a
// single object: `globals()` names that object, `glob_count` names the
// variable, and `globals().glob_count` is a location that can be read
// AND written. Modelling one as a nullary function -- which is what
// this did before -- gives it a value but no location, so every
// assignment to it had to be refused.
//
// The cost is a frame condition. A method that touches a global needs
// permission to its field, and so does every method that calls that
// method, all the way up. Nobody writes those by hand: the first
// translation pass records who touches what and who calls whom, the
// closure below answers the transitive question, and the second pass
// writes the clauses into the contracts. A function that touches no
// global gets nothing added, which is the property worth protecting --
// most functions are that one.

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/parser"
	"go/token"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"go/types"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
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
	coll := t.pkgCollisionNames
	if coll == nil {
		coll = t.pkgGhostNames
	}
	names := make([]string, 0, len(coll)+len(t.ghostNames))
	seen := map[string]bool{}
	for _, set := range []map[string]bool{coll, t.ghostNames} {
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
		if t.isEntry(m) && !free[m] || m == t.initNames[lastInitDecl(t.initNames)] {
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
			return []string{"acc(" + globalLoc(name) + "." + f + share + ")"}
		}
	}
	return nil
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
		if term := t.nopanicGrant(name, p.loc, share); term != "" {
			out = append(out, term)
		}
	}
	sort.Strings(out)
	return out
}

// calleePathTermsFor is the field permissions a declared callee's contract
// asks of a package-variable actual (T119), by caller method and global.
func (t *translator) calleePathTermsFor(method, name string) []string {
	var out []string
	for _, p := range t.calleePathTerms[method][name] {
		share := ", 1/2"
		if p.write {
			share = ""
		}
		if term := t.nopanicGrant(name, p.loc, share); term != "" {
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
			out = append(out, "requires acc("+p.loc+share+")", "ensures  acc("+p.loc+share+")")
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
	rest, ok := strings.CutPrefix(term, "acc(")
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
	return []string{
		"acc(" + loc + ".slice_arr" + share + ")",
		"acc(" + loc + ".slice_off" + share + ")",
		"acc(" + loc + ".slice_len" + share + ")",
		"acc(" + loc + ".slice_cap" + share + ")",
	}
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
	addressed := map[string]bool{}
	defer func() { t.opaqueGlobals(files, srcs, tis, addressed) }()
	t.untranslatedWrites(tis)
	for i, fn := range files {
		t.lines, t.ti = srcs[i], tis[i]
		for _, ln := range t.ti.badLenLines() {
			t.errs = append(t.errs, fmt.Sprintf("%d: array length: %s", ln, inexactConstMsg))
		}
		mark := func(e gnolang.Expr) {
			// a[i] = v on an array value rewrites the whole sequence, so
			// the array global needs a location too.
			for {
				ix, ok := e.(*gnolang.IndexExpr)
				if !ok || !t.isArrayExpr(ix.X) {
					break
				}
				e = ix.X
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
				isMapType(t.ti.at(n.GetSpan())) && !freshMap(r) {
				t.globalMap[string(n.Name)] = false
			}
			if n, ok := l.(*gnolang.NameExpr); ok && t.ti.isGlobal(n.GetSpan()) && !t.freshPtr(r) && !freshMap(r) {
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
				if ok && isMapType(v.Type()) && !freshMap(r) {
					t.globalMap[string(n.Name)] = false
				}
				if ok && !t.freshPtr(r) && !freshMap(r) {
					t.globalShare[string(n.Name)] = true
				}
			}
		}
		gnolang.Transcribe(fn, func(ns []gnolang.Node, ftype gnolang.TransField, index int,
			n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
			if stage != gnolang.TRANS_ENTER {
				return n, gnolang.TRANS_CONTINUE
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
				// x.M with a pointer receiver takes &x, called or not
				if t.pointerReceiver(x) {
					t.noteGlobalCell(x.X)
					addressedName(x.X, addressed)
				}
			case *gnolang.RefExpr:
				t.noteGlobalCell(x.X)
				addressedName(x.X, addressed)
				if n, ok := x.X.(*gnolang.NameExpr); ok && t.ti.isGlobal(n.GetSpan()) {
					t.globalShare[string(n.Name)] = true
				}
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
		named, local := map[types.Object]bool{}, map[string]bool{}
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
						if v, ok := o.(*types.Var); ok && !v.IsField() && o.Parent() != ti.pkg.Scope() {
							local[o.Name()] = true
						}
					}
				}
				return true
			})
		}
		// a spec comment names a global by its bare name, unless a local
		// or parameter of these files has that name
		for _, f := range ti.goFiles {
			if !here[filepath.Base(ti.goFset.Position(f.Pos()).Filename)] {
				continue
			}
			for _, cg := range f.Comments {
				for _, c := range cg.List {
					if !strings.Contains(c.Text, "@") {
						continue
					}
					for _, at := range identWord.FindAllStringIndex(c.Text, -1) {
						w := c.Text[at[0]:at[1]]
						if at[0] > 0 && c.Text[at[0]-1] == '.' {
							continue // a field or method, not a global
						}
						if o := ti.pkg.Scope().Lookup(w); o != nil && !local[w] {
							named[o] = true
						}
					}
				}
			}
		}
		root := func(e ast.Expr) {
		strip:
			for {
				switch x := e.(type) {
				case *ast.ParenExpr:
					e = x.X
				case *ast.IndexExpr:
					e = x.X
				case *ast.SelectorExpr, *ast.StarExpr:
					return // a heap field or pointee, not the variable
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
			t.noteGlobal(v.Name(), t.viperOf(v.Type()))
			t.globalShare[v.Name()] = true
			if isMapType(v.Type()) {
				t.globalMap[v.Name()] = false // its object may be replaced there
			}
		}
		sibDecl := map[types.Object]bool{}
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
				}
				for _, w := range writeSites(n, ti.goInfo) {
					root(w)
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

// writeSites lists what n writes or lets be written later: assignment
// targets, ++/--, a range with =, &x, x[:] of an array value, and the
// receiver of a pointer method called or taken as a value on a value.
func writeSites(n ast.Node, info *types.Info) []ast.Expr {
	switch x := n.(type) {
	case *ast.AssignStmt:
		return x.Lhs
	case *ast.IncDecStmt:
		return []ast.Expr{x.X}
	case *ast.RangeStmt:
		if x.Tok == token.ASSIGN {
			return slices.DeleteFunc([]ast.Expr{x.Key, x.Value}, func(e ast.Expr) bool { return e == nil })
		}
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
	}
	return nil
}

func addressedName(e gnolang.Expr, into map[string]bool) {
	if n, ok := e.(*gnolang.NameExpr); ok {
		into[string(n.Name)] = true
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

// freshPtr says r stores a pointer no other name holds: &T{...}, new(T), nil,
// or an oracle-checked fresh tree constructor (avl.NewTree, bptree.NewBPTree32).
func (t *translator) freshPtr(r gnolang.Expr) bool {
	switch r := r.(type) {
	case *gnolang.RefExpr:
		_, ok := r.X.(*gnolang.CompositeLitExpr)
		return ok
	case *gnolang.CallExpr:
		if n, ok := r.Func.(*gnolang.NameExpr); ok && n.Name == "new" {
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
		return r.Name == "nil"
	}
	return false
}

// freshMap says r makes a map no other name holds: a literal, make, nil.
func freshMap(r gnolang.Expr) bool {
	switch r := r.(type) {
	case *gnolang.CompositeLitExpr:
		return true
	case *gnolang.CallExpr:
		n, ok := r.Func.(*gnolang.NameExpr)
		return ok && n.Name == "make"
	case *gnolang.NameExpr:
		return r.Name == "nil"
	}
	return false
}

// noteGlobalCell gives a scalar global a cell when its address is taken or
// a pointer method is called on it: the value needs a location of its own.
func (t *translator) noteGlobalCell(e gnolang.Expr) {
	name, ok := e.(*gnolang.NameExpr)
	if !ok || !t.ti.isGlobal(name.GetSpan()) {
		return
	}
	typ := t.ti.at(name.GetSpan())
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
	t.noteGlobal(string(name.Name), "Ref")
	t.globals[string(name.Name)] = "Ref"
	t.globalCell[string(name.Name)] = cell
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
			} else if g, aliased := t.refAliasGlobal[string(e.Name)]; aliased {
				t.touchGlobal(g, true)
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

// ---------- the realm invariant ----------

// A realm's state outlives the call that changed it, and a transaction
// boundary is nothing more than an exported function returning. So the
// property a chain reader wants -- *this holds between transactions* --
// is an ordinary obligation on every exported entry point: it may
// assume the invariant on the way in and has to re-establish it on the
// way out. A function that breaks it fails, which is the point.
//
//	// @ invariant count >= 0
//	package counter
//
// Scoped to the file, like `use`. An unexported function is left
// alone: it is reachable only from one that carries the invariant,
// and making it carry one too would force every helper to restore a
// property mid-change.

// realmInvariants returns the file-level `// @ invariant` clauses, in
// source order, consuming them so no contract picks one up as its own.
func (t *translator) realmInvariants() []string {
	var out []string
	for i, line := range t.lines {
		text := strings.TrimSpace(line)
		rest, ok := strings.CutPrefix(text, "// @")
		if !ok {
			continue
		}
		clause, ok := strings.CutPrefix(strings.TrimSpace(rest), "invariant ")
		if !ok {
			continue
		}
		// A loop invariant sits inside a body, indented, and belongs to
		// the statement below it. A realm invariant is at the margin.
		if strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
			continue
		}
		t.used[i] = true
		if m := typeInvRe.FindStringSubmatch(strings.TrimSpace(clause)); m != nil {
			t.noteTypeInv(m[1], m[2], m[3], i+1)
			continue
		}
		out = append(out, strings.TrimSpace(clause))
	}
	return out
}

// invariantGlobals names the package-level variables an invariant
// mentions. An exported function has to hold permission to them even
// when it never touches them itself, or it cannot state the invariant
// it is obliged to restore.
func (t *translator) invariantGlobals() []string {
	var out []string
	for _, name := range t.globalOrder {
		for _, inv := range t.invariants {
			if reWord(name).MatchString(inv) {
				out = append(out, name)
				break
			}
		}
	}
	return out
}

func reWord(name string) *regexp.Regexp {
	return regexp.MustCompile(`\b` + regexp.QuoteMeta(name) + `\b`)
}

// ---------- what bounds the work ----------

// A `decreases` measure is already a bound on the work: a quantity
// over the inputs that falls by at least one each time round, so the
// loop or the recursion runs at most that many times. Nothing new is
// proved by reporting it -- the backend checked it to accept the
// contract at all -- but it is the honest answer to the question
// people ask about gas, in the function's own terms and with no
// prices in it.
//
// `decreases` with no measure is Viper for "this obviously
// terminates", which bounds nothing, so it is reported as that. Every
// other method head is reported too: one with a body and no clause is
// not proved to terminate, and a bodiless stub has nothing to check.
func measuresOf(vpr string) []string {
	src := reComment.ReplaceAllString(vpr, "")
	heads := reDeclHead.FindAllStringSubmatchIndex(src, -1)
	var out []string
	bodies := map[string]string{}
	var bare []string // bodied functions with no clause; verdict waits on the call graph
	bodiless := 0
	for i, m := range heads {
		end := len(src)
		if i+1 < len(heads) {
			end = heads[i+1][0]
		}
		isFunc := src[m[2]:m[3]] == "function"
		name := src[m[4]:m[5]]
		rest := src[m[1]:end]
		head, ok := methodHead(rest)
		if !ok {
			if isFunc {
				bodiless++
			} else {
				out = append(out, name+": "+noBody)
			}
			continue
		}
		if isFunc {
			bodies[name] = bodyOf(strings.Split(rest, "\n")[len(head):])
		}
		verdict := ""
		for _, line := range head {
			r, ok := strings.CutPrefix(strings.TrimSpace(line), "decreases")
			if !ok {
				continue
			}
			verdict = strings.TrimSpace(r)
			if verdict == "" {
				verdict = oneStep
			}
			break
		}
		switch {
		case verdict != "":
			out = append(out, name+": "+verdict)
		case isFunc:
			bare = append(bare, name)
		default:
			out = append(out, name+": "+noProof)
		}
	}
	calls := map[string][]string{}
	for f, b := range bodies {
		for _, c := range reCallee.FindAllStringSubmatch(b, -1) {
			if _, ok := bodies[c[1]]; ok {
				calls[f] = append(calls[f], c[1])
			}
		}
	}
	for _, f := range bare {
		if reaches(calls, f) {
			out = append(out, f+": "+fnRecursive)
		} else {
			out = append(out, f+": "+fnFlat)
		}
	}
	sort.Strings(out)
	if bodiless > 0 {
		out = append(out, fmt.Sprintf("%d bodiless %s (uninterpreted, nothing runs)", bodiless, plural(bodiless, "function")))
	}
	return out
}

// bodyOf is a declaration's body lines, cut at the next top-level
// declaration so a predicate or domain in between adds no calls.
func bodyOf(lines []string) string {
	for i, line := range lines {
		if reTopDecl.MatchString(line) {
			return strings.Join(lines[:i], "\n")
		}
	}
	return strings.Join(lines, "\n")
}

// reaches reports whether f calls itself back, directly or through others.
func reaches(calls map[string][]string, f string) bool {
	seen := map[string]bool{}
	stack := append([]string{}, calls[f]...)
	for len(stack) > 0 {
		g := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if g == f {
			return true
		}
		if !seen[g] {
			seen[g] = true
			stack = append(stack, calls[g]...)
		}
	}
	return false
}

var (
	reDeclHead = regexp.MustCompile(`(?m)^(method|function) (\w+)\(`)
	reCallee   = regexp.MustCompile(`\b(\w+)\(`)
)

// methodHead is the clause lines of a method, up to the `{` that opens
// its body. Reaching the next declaration first means it has none:
// searching on would find another declaration's body.
func methodHead(rest string) ([]string, bool) {
	lines := strings.Split(rest, "\n")
	for i, line := range lines {
		if strings.HasPrefix(line, "{") {
			return lines[:i], true
		}
		if reTopDecl.MatchString(line) {
			return nil, false
		}
	}
	return nil, false
}

var reTopDecl = regexp.MustCompile(`^(method|function|predicate|field|domain|define|adt)\b`)

const (
	oneStep = "(no measure: terminates in one step)"
	noProof = "NO TERMINATION PROOF (no decreases clause; proved only if it returns)"
	noBody  = "no body, so nothing checks it terminates (an assumed or external stub)"

	fnFlat      = "terminates (not recursive, no measure needed)"
	fnRecursive = "NO TERMINATION PROOF (recursive, no decreases clause; an unsound axiom if it does not terminate)"
)

// terminatesLine says, of every Viper method and function, what bounds
// it or that nothing does; bodiless functions are counted, not named.
func terminatesLine(m []string) string {
	if len(m) == 0 {
		return ""
	}
	return "TERMINATES (every Viper method and function), and what bounds the work: " +
		strings.Join(m, "; ")
}

// premisesLine separates a premise an oracle runs on the VM from
// one nothing checks. The prover assumes both; only the second is bare.
func premisesLine(checked, unchecked []string) string {
	var parts []string
	if len(checked) > 0 {
		parts = append(parts, "tested on the VM by an oracle (check-premises.sh): "+
			strings.Join(checked, ", "))
	}
	if len(unchecked) > 0 {
		parts = append(parts, "nothing checks them: "+strings.Join(unchecked, ", "))
	}
	if len(parts) == 0 {
		return ""
	}
	return "PREMISES (contracts the proof assumes): " + strings.Join(parts, "; ")
}

// readsLine splits READS the way premisesLine splits PREMISES: a read is
// tested only when an oracle quotes its shipped declaration.
func readsLine(reads, checked []string) string {
	var tested, unchecked []string
	for _, r := range reads {
		if slices.Contains(checked, r) {
			tested = append(tested, r)
		} else {
			unchecked = append(unchecked, r)
		}
	}
	var parts []string
	if len(tested) > 0 {
		parts = append(parts, "tested on the VM by an oracle (check-premises.sh): "+
			strings.Join(tested, ", "))
	}
	if len(unchecked) > 0 {
		parts = append(parts, "nothing checks them: "+strings.Join(unchecked, ", "))
	}
	if len(parts) == 0 {
		return ""
	}
	return "READS (assumed to be functions of their argument and nothing more): " +
		strings.Join(parts, "; ")
}

// noteStructGlobals gives a package-level variable of struct type a
// location even when nothing assigns it. A struct is a Ref wherever
// else it is stored, and the methods on it take one; leaving this as
// a nullary function returning the ADT passed a value where a
// reference was wanted.
func (t *translator) noteStructGlobals(vd *gnolang.ValueDecl) {
	if vd.Type == nil {
		return // `var x = f()`: no written type to read it off
	}
	// The DECLARATION's type, not the index: the index records where an
	// expression is used, and a declaration is not a use.
	if v := t.viperType(vd.Type); !strings.HasSuffix(v, "_v") {
		return
	}
	for _, name := range vd.NameExprs {
		// The state object is already written out by now, so one nothing
		// assigns gets its field through the late path, as a sibling's does.
		if _, seen := t.globals[string(name.Name)]; !seen {
			t.lateGlobalField(string(name.Name))
		}
	}
}

// lateGlobalField declares the package's state object and one field,
// after the body that needed them has already been translated. The
// ordinary path declares them up front from the file's own
// declarations; a package-level variable a SIBLING file declares is
// only discovered when a body reads it.
func (t *translator) lateGlobalField(name string) {
	const obj = "\x00globals"
	if !t.globalsDeclared && t.extern[obj] == "" {
		t.extern[obj] = "// The package's own state; see globals.go.\nfunction globals(): Ref\n"
		t.externOrder = append(t.externOrder, obj)
	}
	key := "\x00" + globalField(name)
	if t.extern[key] != "" {
		return
	}
	t.extern[key] = fmt.Sprintf("// %s, declared in another file of this package.\nfield %s: Ref\n",
		name, globalField(name))
	t.externOrder = append(t.externOrder, key)
	t.touchGlobal(name, false)
	t.globals[name] = "Ref"
}

// invariantReport is what a certificate records about a realm
// invariant: the clause, and the package state it covers. What it
// cannot reach matters as much -- an object held in a tree, an object
// two realms share, an object orphaned out of scope -- and no list
// here can name those, so the certificate carries the limit in words
// beside the clause.
func (t *translator) invariantReport() []string {
	covers := t.invariantGlobals()
	if len(covers) == 0 {
		covers = []string{"(nothing this model can name)"}
	}
	tail := "; not over anything held in a tree, shared with another realm, or orphaned"
	if t.tinv.treePred && len(t.invariantTrees()) > 0 {
		tail = "; a tree's balances through avl/ledger, not an object held in one, shared with another realm, or orphaned"
	}
	if len(t.tinv.objTrees) > 0 {
		var objs []string
		for _, m := range t.tinv.objModels {
			objs = append(objs, "*"+m.arg)
		}
		tail = "; over the " + strings.Join(objs, " and ") + " objects a tree holds, through avl/objects; not over one shared with another realm, or orphaned"
	}
	var out []string
	for _, inv := range t.invariants {
		if t.tinv.pkgPlaced[inv] {
			out = append(out, inv+" -- over "+strings.Join(covers, ", ")+tail)
		}
	}
	// A tree's balances and total are covered through avl/ledger's model;
	// an object held in one is still not.
	for _, inv := range t.tinv.invs {
		if inv.placed {
			out = append(out, fmt.Sprintf("%s(%s): %s -- over each %s an exported entry receives or returns; "+
				"not over an object held in a tree, shared with another realm, or orphaned", inv.typ, inv.binder, inv.clause, inv.typ))
		}
	}
	return out
}

// ---------- the reentrancy guard ----------

// A dynamic call makes the model forget whatever an exported function
// could reach, because that callee can call one. A realm that guards
// against re-entry has already ruled it out, and should get its
// invariant back:
//
//	// @ noreentry executing
//
// says `executing` is the latch. The claim is checked, not believed:
// the functions that set the latch protect what they touch, and every
// exported function that may WRITE a protected location has to require
// the latch clear, or the claim is refused. Writers of other state may
// stay unlatched (commondao's Vote does, on purpose); the model still
// forgets what they can change. That is
// the discipline r/nt/commondao enforces with a panic in
// enterExecute; stating it in the contract is what makes it provable
// rather than merely true.
//
// With the claim upheld, a function that sets the latch keeps the
// protected locations across its dynamic calls -- every door that
// writes one asks for the latch to be clear.

// reentryGuards returns the `// @ noreentry` latches a file declares.
func (t *translator) reentryGuards() []string {
	var out []string
	for i, line := range t.lines {
		if strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
			continue
		}
		rest, ok := strings.CutPrefix(strings.TrimSpace(line), "// @")
		if !ok {
			continue
		}
		if g, ok := strings.CutPrefix(strings.TrimSpace(rest), "noreentry "); ok {
			out = append(out, strings.TrimSpace(g))
			t.used[i] = true
		}
	}
	return out
}

// latchCheck is what a declared latch protects and whether it holds.
// The latched functions are those that may set it; the locations they
// hold or write are protected, and every exported writer of one must
// require the latch clear. A writer of other state need not: re-entry
// through it is allowed, and the model still forgets what it can change.
type latchCheck struct {
	guard     string
	protects  []string // locations a latched function holds or writes
	open      []string // outside-reachable locations nothing protects
	unlatched []string // exported functions that do not require the latch clear
	offenders []string // "<fn> writes <location>"
	latched   map[string]bool
}

func (l latchCheck) upheld() bool { return len(l.latched) > 0 && len(l.offenders) == 0 }

// guardHolds checks one latch against what the first pass read out of
// the emitted Viper. A full share in a precondition is a write. Locations
// match by alias key (locKeys), as the havoc does, not by spelling.
func (t *translator) guardHolds(guard string, methods map[string]reentrantFn, outside map[string]bool, preds map[string][]string) latchCheck {
	// `!x` is emitted as `!(x)` once the clause has been through the
	// ghost translator, so match the field rather than the spelling.
	want := regexp.MustCompile(`!\s*\(?\s*globals\(\)\.` + regexp.QuoteMeta(globalField(guard)))
	reach := reachableKeys(outside, preds)
	keysOf := func(loc string) []string { return locKeys(loc, preds, map[string]bool{}) }
	reachable := func(loc string) bool {
		for _, k := range keysOf(loc) {
			if reach[k] {
				return true
			}
		}
		return false
	}
	// What a function holds (full shares only, for writes), and the
	// globals it may write: an assumed contract carries no acc term.
	held := func(name string, f reentrantFn, full bool) []string {
		var out []string
		for _, h := range f.held {
			if reachable(accLocation(h)) && (!full || !strings.Contains(h, ", ")) {
				out = append(out, accLocation(h))
			}
		}
		for g := range t.globalWrit[name] {
			if strings.HasPrefix(g, "\x00") {
				continue // a tree's predicate, not a location
			}
			out = append(out, globalLoc(g))
		}
		return uniq(out)
	}
	l := latchCheck{guard: guard, latched: map[string]bool{}}
	protected, keys := map[string]bool{}, map[string]bool{}
	for name, f := range methods {
		if t.globalWrit[name][guard] || t.globalWrite[name][guard] {
			l.latched[name] = true
			for _, loc := range held(name, f, false) {
				protected[loc] = true
				for _, k := range keysOf(loc) {
					keys[k] = true
				}
			}
		}
	}
	guarded := func(loc string) bool {
		for _, k := range keysOf(loc) {
			if keys[k] {
				return true
			}
		}
		return false
	}
	for name, f := range methods {
		gno := t.gnoNames[name]
		if !t.isEntry(name) {
			continue
		}
		if want.MatchString(strings.Join(f.pre, " ")) {
			continue
		}
		l.unlatched = append(l.unlatched, gno)
		for _, loc := range held(name, f, true) {
			if guarded(loc) {
				l.offenders = append(l.offenders, gno+" writes "+loc)
			}
		}
	}
	for loc := range protected {
		l.protects = append(l.protects, loc)
	}
	// Open: an outside location some key of which no latched function holds.
	for loc := range outside {
		for _, k := range keysOf(loc) {
			if reach[k] && !keys[k] {
				l.open = append(l.open, loc)
				break
			}
		}
	}
	for _, xs := range [][]string{l.protects, l.open, l.unlatched, l.offenders} {
		sort.Strings(xs)
	}
	return l
}

// line is the LATCH report: what the latch protects, and what it does
// not -- objects held in a tree are not modelled, so no latch covers them.
func (l latchCheck) line() string {
	if !l.upheld() {
		return fmt.Sprintf("LATCH %s: not upheld: %s", l.guard, l.why())
	}
	none := func(xs []string, empty string) string {
		if len(xs) == 0 {
			return empty
		}
		return strings.Join(xs, ", ")
	}
	open := "anything held in a tree or outside the model"
	if len(l.open) > 0 {
		open = strings.Join(l.open, ", ") + ", and " + open
	}
	return fmt.Sprintf("LATCH %s: upheld; protects: %s; not protected: %s; unlatched entry points: %s",
		l.guard, none(l.protects, "nothing this model names"), open, none(l.unlatched, "none"))
}

// why is the reason a latch is not upheld.
func (l latchCheck) why() string {
	if len(l.latched) == 0 {
		return "nothing sets " + l.guard
	}
	return strings.Join(l.offenders, "; ") + " without requiring !" + l.guard
}

// touchGlobalsNamedIn records the globals a function's own annotations
// mention. A contract reads what it names, so it needs the permission
// even when the body never touches it.
// A parameter, receiver or result of that name hides the global there.
func (t *translator) touchGlobalsNamedIn(clauses []string, fd *gnolang.FuncDecl) {
	if t.inMethod == "" || len(t.globalOrder) == 0 {
		return
	}
	hidden := map[string]bool{}
	if fd.IsMethod {
		hidden[string(fd.Recv.Name)] = true
	}
	for _, f := range append(append(gnolang.FieldTypeExprs{}, fd.Type.Params...), fd.Type.Results...) {
		hidden[string(f.Name)] = true
	}
	joined := strings.Join(clauses, "\n")
	for _, name := range t.globalOrder {
		if !hidden[name] && reWord(name).MatchString(joined) {
			t.touchGlobal(name, false)
		}
	}
}

// noteGlobalPathsNamedIn records the literal-indexed element-field paths a
// function's own annotations read, with the read share a contract needs.
// The body walk sees them, but the clauses themselves are not walked for
// paths, only for the globals they name.
func (t *translator) noteGlobalPathsNamedIn(clauses []string, fd *gnolang.FuncDecl, sc *specScope) {
	if t.inMethod == "" || len(t.globalOrder) == 0 || t.ti == nil || t.ti.pkg == nil {
		return
	}
	hidden := map[string]bool{}
	if fd.IsMethod {
		hidden[string(fd.Recv.Name)] = true
	}
	for _, f := range append(append(gnolang.FieldTypeExprs{}, fd.Type.Params...), fd.Type.Results...) {
		hidden[string(f.Name)] = true
	}
	for _, clause := range clauses {
		rest := strings.TrimSpace(clause)
		if _, raw := strings.CutPrefix(rest, "raw "); raw {
			continue
		}
		expr := ""
		for _, kw := range []string{"requires ", "ensures ", "preserves ", "decreases "} {
			if e, ok := strings.CutPrefix(rest, kw); ok {
				expr = e
				break
			}
		}
		if expr == "" {
			continue
		}
		t.noteGlobalPathsInSpec(expr, sc, hidden)
	}
}

// noteGlobalPathsInSpec walks one contract expression for global element
// paths g[k].f with a literal k, and records each field path as a read.
func (t *translator) noteGlobalPathsInSpec(src string, sc *specScope, hidden map[string]bool) {
	src = strings.TrimSpace(src)
	for {
		if q, ok := splitQuantifier(src); ok {
			hidden = maps.Clone(hidden)
			hidden[q.name] = true
			t.noteGlobalPathsInSpec(q.body, sc, hidden)
			return
		}
		if rest, ok := strings.CutPrefix(src, "unfolding "); ok {
			if at := indexTopLevel(rest, " in "); at >= 0 {
				t.noteGlobalPathsInSpec(strings.TrimSpace(rest[:at]), sc, hidden)
				t.noteGlobalPathsInSpec(strings.TrimSpace(rest[at+4:]), sc, hidden)
				return
			}
		}
		break
	}
	e, err := parser.ParseExpr(implications(src))
	if err != nil {
		return
	}
	ast.Inspect(e, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		name, idx, ok := t.literalElemGlobalSpec(sel.X, sc, hidden)
		if !ok {
			return true
		}
		s := &specTrans{t: t, sc: sc}
		// A value-struct field is an ADT destructor, not a heap field: the
		// path term ends at the heap field that holds the value itself. The
		// inner selector visit records that field.
		if base := s.typeOfSpec(sel.X); base != nil && isStructValue(base) {
			return true
		}
		loc := s.expr(sel)
		if s.err != "" || loc == "false" {
			return true
		}
		t.noteGlobalPathTerm(name, loc, false, idx)
		return true
	})
}

// literalElemGlobalSpec is literalElemGlobal for a clause AST: g[k].f with a
// literal k on a package array of pointer-to-struct elements.
func (t *translator) literalElemGlobalSpec(e ast.Expr, sc *specScope, hidden map[string]bool) (name, idx string, ok bool) {
	if t.ti == nil || t.ti.pkg == nil {
		return "", "", false
	}
	var index ast.Expr
	for {
		switch x := e.(type) {
		case *ast.SelectorExpr:
			e = x.X
		case *ast.IndexExpr:
			if index != nil {
				return "", "", false // only the root index is allowed
			}
			index = x.Index
			e = x.X
		case *ast.Ident:
			if index == nil || hidden[x.Name] {
				return "", "", false
			}
			if _, local := sc.names[x.Name]; local {
				return "", "", false
			}
			if _, written := t.globals[x.Name]; !written {
				return "", "", false
			}
			lit, ok := literalIndexAST(index)
			if !ok {
				return "", "", false
			}
			v, ok := t.ti.pkg.Scope().Lookup(x.Name).(*types.Var)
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
			return x.Name, lit, true
		default:
			return "", "", false
		}
	}
}

// literalIndexAST renders a literal integer index in a clause, or reports it
// is not one.
func literalIndexAST(e ast.Expr) (string, bool) {
	bl, ok := e.(*ast.BasicLit)
	if !ok {
		return "", false
	}
	v := constant.MakeFromLiteral(bl.Value, bl.Kind, 0)
	if v.Kind() != constant.Int {
		return "", false
	}
	return v.ExactString(), true
}

// refuseSliceGlobalElem refuses a write to an element of a package-level
// slice: no clause grants its backing array, so it could only ever fail
// for permission, and a refusal names why.
func (t *translator) refuseSliceGlobalElem(l gnolang.Expr) bool {
	ix, ok := l.(*gnolang.IndexExpr)
	if !ok || t.ti == nil || t.ti.pkg == nil {
		return false
	}
	name, ok := ix.X.(*gnolang.NameExpr)
	if !ok || t.locals[string(name.Name)] {
		return false
	}
	v, ok := t.ti.pkg.Scope().Lookup(string(name.Name)).(*types.Var)
	if !ok {
		return false
	}
	if _, isSlice := v.Type().Underlying().(*types.Slice); !isSlice {
		return false
	}
	t.errorf(l.GetSpan(), "writing an element of the package-level slice %s is unsupported: no clause grants its backing array", name.Name)
	return true
}

// ---------- type invariants, and trees an invariant names ----------

// A type invariant is written once, on the type, naming its binder:
//
//	// @ invariant PrivateLedger(led): led.totalSupply == sum(led.balances)
//
// (`PrivateLedger:` binds the one name that selects its fields, and is
// refused when that is ambiguous or a package-level name). It is owed by
// every exported entry that receives or returns a T: assumed on a T it
// receives and owed on it at exit, owed on a T it returns. Each is granted
// the fields the clause reads, and an avl.Tree field's predicate, at its
// share: whole where it may write it (or a method it calls on the T may),
// a half where it only reads.

type typeInv struct {
	typ, binder, clause string
	line                int
	placed, tried       bool
}

type treeInvState struct {
	invs        []typeInv
	pkgPlaced   map[string]bool              // package invariant -> an exported function owes it
	writes      map[string]map[string]bool   // slotKey(method, name) -> fields, treeKey(f), "*" it may write
	recvOf      map[string]string            // method on an invariant type -> its receiver name
	author      map[string]string            // method -> its own annotations, raw
	treePred    bool                         // a module in use declares predicate Tree
	objT        string                       // the value type avl/objects is instantiated over
	objModels   []*objModel                  // every `use "avl/objects" T` model
	objTrees    map[string]*objModel         // package trees the spec names through obj/has/keyOf
	mapStruct   string                       // `use "avl/map" S`: S's avl.Tree fields are maps
	mapPtrField string                       // the one *avl.Tree field the alias guard accepted
	pkgMap      bool                         // `use "avl/pkgmap"`: package-level trees are value maps
	boundOf     map[string]string            // method -> the objects quantifier's variable, when k is taken
	fdOf        map[string]*gnolang.FuncDecl // method -> its declaration, for a call site's ghost arguments
}

var (
	typeInvRe = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_]*)(?:\(\s*([A-Za-z_][A-Za-z0-9_]*)\s*\))?\s*:\s+(\S.*)$`)
	selRe     = regexp.MustCompile(`\b([A-Za-z_][A-Za-z0-9_]*)\.([A-Za-z_][A-Za-z0-9_]*)\b`)
	avlPathRe = regexp.MustCompile(`/avl(/v[0-9]+)?$`)
)

// treeKey marks a tree's predicate, not its field, in a write set.
func treeKey(name string) string { return "\x00tree " + name }

func slotKey(method, name string) string { return method + "\x00" + name }

func lineSpan(line int) gnolang.Span {
	return gnolang.Span{Pos: gnolang.Pos{Line: line}}
}

// isAvlTree reports whether typ is avl.Tree or *avl.Tree.
func isAvlTree(typ types.Type) bool {
	if p, ok := typ.(*types.Pointer); ok {
		typ = p.Elem()
	}
	n, ok := typ.(*types.Named)
	return ok && n.Obj().Name() == "Tree" && n.Obj().Pkg() != nil && avlPathRe.MatchString(n.Obj().Pkg().Path())
}

// isBPTree reports whether typ is bptree.BPTree or *bptree.BPTree.
func isBPTree(typ types.Type) bool {
	if p, ok := typ.(*types.Pointer); ok {
		typ = p.Elem()
	}
	n, ok := typ.(*types.Named)
	return ok && n.Obj().Name() == "BPTree" && n.Obj().Pkg() != nil && bptreePathRe.MatchString(n.Obj().Pkg().Path())
}

var bptreePathRe = regexp.MustCompile(`/bptree(/v[0-9]+)?$`)

// structNamed is the struct type this package declares under name.
func (t *translator) structNamed(name string) *types.Struct {
	if t.ti == nil || t.ti.pkg == nil {
		return nil
	}
	tn, ok := t.ti.pkg.Scope().Lookup(name).(*types.TypeName)
	if !ok {
		return nil
	}
	st, _ := tn.Type().Underlying().(*types.Struct)
	return st
}

func fieldNamed(st *types.Struct, name string) *types.Var {
	for i := 0; i < st.NumFields(); i++ {
		if st.Field(i).Name() == name {
			return st.Field(i)
		}
	}
	return nil
}

// packageLevel reports whether name is declared at package or universe scope.
func (t *translator) packageLevel(name string) bool {
	return (t.ti != nil && t.ti.pkg != nil && t.ti.pkg.Scope().Lookup(name) != nil) || types.Universe.Lookup(name) != nil
}

// noteTypeInv records `T(r): clause` or `T: clause`, or refuses it by name.
func (t *translator) noteTypeInv(typ, binder, clause string, line int) {
	head := typ + ":"
	if binder != "" {
		head = typ + "(" + binder + "):"
	}
	refuse := func(why string, args ...any) {
		t.errorf(lineSpan(line), "unsupported: the invariant `%s %s`, because %s", head, clause, fmt.Sprintf(why, args...))
	}
	st := t.structNamed(typ)
	if st == nil {
		refuse("%s is not a struct type this package declares", typ)
		return
	}
	selecting := map[string]bool{}
	for _, m := range selRe.FindAllStringSubmatch(clause, -1) {
		if fieldNamed(st, m[2]) != nil {
			selecting[m[1]] = true
		}
	}
	if binder == "" {
		if len(selecting) != 1 {
			refuse("%d names select a field of %s, so the binder is not clear: write %s(r):", len(selecting), typ, typ)
			return
		}
		for n := range selecting {
			binder = n
		}
	}
	if t.packageLevel(binder) {
		refuse("its binder %s names a package-level declaration: write %s(r): with a fresh name", binder, typ)
		return
	}
	if !selecting[binder] {
		refuse("it reads no field of %s through %s", typ, binder)
		return
	}
	for _, m := range selRe.FindAllStringSubmatch(clause, -1) {
		if m[1] == binder && fieldNamed(st, m[2]) != nil && fieldNamed(st, m[2]).Exported() {
			refuse("it reads the exported field %s, which code outside the package may write at any time", m[2])
			return
		}
	}
	nested := regexp.MustCompile(`(^|[^.\w])` + regexp.QuoteMeta(binder) + `\.([A-Za-z_]\w*)\.([A-Za-z_]\w*)(\()?`)
	for _, m := range nested.FindAllStringSubmatch(clause, -1) {
		// A method of a basic-typed field (r.owner.IsValid()) is a function
		// of the field's value and reads no further location.
		if f := fieldNamed(st, m[2]); m[4] != "" && f != nil && isBasicValue(f.Type()) {
			continue
		}
		refuse("it reads %s.%s.%s, a field of a field, and only the T's own fields are granted", binder, m[2], m[3])
		return
	}
	t.tinv.invs = append(t.tinv.invs, typeInv{typ: typ, binder: binder, clause: clause, line: line})
}

// invariantTrees are the package-level trees a package invariant names.
func (t *translator) invariantTrees() map[string]bool {
	out := map[string]bool{}
	if t.ti == nil || t.ti.pkg == nil {
		return out
	}
	for _, name := range t.ti.pkg.Scope().Names() {
		v, ok := t.ti.pkg.Scope().Lookup(name).(*types.Var)
		if !ok || !isAvlTree(v.Type()) {
			continue
		}
		for _, inv := range t.invariants {
			if reWord(name).MatchString(inv) {
				out[name] = true
			}
		}
	}
	return out
}

// noteInvariantTrees gives each package variable an invariant names a
// location, so the clause names the field the body writes and a tree's
// globals clause can carry its predicate.
func (t *translator) noteInvariantTrees() {
	if t.ti == nil || t.ti.pkg == nil {
		return
	}
	var clauses []string
	clauses = append(clauses, t.invariants...)
	for _, inv := range t.tinv.invs {
		clauses = append(clauses, inv.clause)
	}
	joined := strings.Join(clauses, "\n")
	for _, name := range t.ti.pkg.Scope().Names() {
		v, ok := t.ti.pkg.Scope().Lookup(name).(*types.Var)
		if _, seen := t.globals[name]; !ok || seen || !reWord(name).MatchString(joined) {
			continue
		}
		t.noteGlobal(name, t.viperOf(v.Type()))
	}
}

// treeTerm is the predicate of an invariant's package tree, at the share
// the method needs; "" where none is due or the author wrote one.
func (t *translator) treeTerm(method, name string) string {
	if t.tinv.objTrees[name] != nil {
		return ""
	}
	if !t.tinv.treePred || !t.invariantTrees()[name] ||
		regexp.MustCompile(`Tree\(\s*`+regexp.QuoteMeta(name)+`\s*\)`).MatchString(t.tinv.author[method]) {
		return ""
	}
	share := ", 1/2"
	if t.globalWrit[method][treeKey(name)] {
		share = ""
	}
	return "acc(Tree(" + globalLoc(name) + ")" + share + ")"
}

// markTreeGlobalWrites notes a call that needs a package tree whole.
func (t *translator) markTreeGlobalWrites(fd *gnolang.FuncDecl, method string, trees map[string]bool) {
	if len(trees) == 0 || fd.Body == nil {
		return
	}
	gnolang.Transcribe(fd, func(ns []gnolang.Node, ftyp gnolang.TransField, index int,
		n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
		x, ok := n.(*gnolang.NameExpr)
		if stage != gnolang.TRANS_ENTER || !ok || !trees[string(x.Name)] || !t.ti.isGlobal(x.GetSpan()) || len(ns) < 2 {
			return n, gnolang.TRANS_CONTINUE
		}
		if sel, ok := ns[len(ns)-1].(*gnolang.SelectorExpr); ok && sel.X == x && t.tinv.objTrees[string(x.Name)] != nil {
			if call, ok := ns[len(ns)-2].(*gnolang.CallExpr); !ok || call.Func != sel || (sel.Sel != "Set" && sel.Sel != "Remove") {
				return n, gnolang.TRANS_CONTINUE
			}
		} else if sel, ok := ns[len(ns)-1].(*gnolang.SelectorExpr); ok && sel.X == x {
			if call, ok := ns[len(ns)-2].(*gnolang.CallExpr); !ok || call.Func != sel || t.readShare[t.methodCallee(sel)] {
				return n, gnolang.TRANS_CONTINUE
			}
		}
		if t.globalWrite[method] == nil {
			t.globalWrite[method] = map[string]bool{}
		}
		t.globalWrite[method][treeKey(string(x.Name))] = true
		return n, gnolang.TRANS_CONTINUE
	})
}

// invSlot is one T an entry receives (its receiver or a parameter) or
// returns, as its contract names it; bad says why no clause can go there.
type invSlot struct {
	name, typ, bad string
	ptr, out       bool
}

// invSlots lists fd's slots of the given invariant types.
func (t *translator) invSlots(fd *gnolang.FuncDecl, invTypes map[string]bool) []invSlot {
	var out []invSlot
	add := func(name, ts string, result bool, i int) {
		variadic := strings.HasPrefix(ts, "...")
		ts = strings.TrimPrefix(ts, "...")
		base, ptr := strings.TrimPrefix(ts, "*"), strings.HasPrefix(ts, "*")
		if !invTypes[base] {
			return
		}
		s := invSlot{name: name, typ: base, ptr: ptr, out: result}
		switch {
		case variadic:
			s.bad = "it takes a variadic " + ts
		case result && name == "":
			s.name = fmt.Sprintf("res%d", i)
		case name == "" || name == "_":
			s.bad = "a " + ts + " it handles has no name to state it on"
		}
		out = append(out, s)
	}
	if fd.IsMethod {
		add(string(fd.Recv.Name), gnoTypeString(fd.Recv.Type), false, 0)
	}
	sig := t.signatureOf(fd)
	for i, p := range fd.Type.Params {
		ts := gnoTypeString(p.Type)
		if sig != nil && sig.Variadic() && i == len(fd.Type.Params)-1 && !strings.HasPrefix(ts, "...") {
			ts = "..." + strings.TrimPrefix(ts, "[]")
		}
		add(string(p.Name), ts, false, 0)
	}
	for i, r := range fd.Type.Results {
		add(string(r.Name), gnoTypeString(r.Type), true, i)
	}
	return out
}

func (t *translator) invTypes() map[string]bool {
	out := map[string]bool{}
	for _, inv := range t.tinv.invs {
		out[inv.typ] = true
	}
	return out
}

// findTreeWrites records, before the bodies are translated, what each
// entry may write of a T it receives, and of a package tree an invariant names.
func (t *translator) findTreeWrites(files []*gnolang.FileNode, srcs [][]string, tis []*typeIndex) {
	t.tinv.author = map[string]string{}
	t.tinv.writes = map[string]map[string]bool{}
	t.tinv.recvOf = map[string]string{}
	t.tinv.fdOf = map[string]*gnolang.FuncDecl{}
	t.refuseUnownedInvariants(files, tis)
	invTypes := t.invTypes()
	trees := t.invariantTrees()
	for n := range t.tinv.objTrees {
		trees[n] = true
	}
	if len(invTypes) == 0 && len(trees) == 0 {
		return
	}
	calls := map[string][]string{}
	for i, fn := range files {
		t.lines, t.ti = srcs[i], tis[i]
		for _, d := range fn.Decls {
			fd, ok := d.(*gnolang.FuncDecl)
			if !ok {
				continue
			}
			name := t.declName(fd)
			t.tinv.author[name] = strings.Join(t.annotationsAbove(fd.GetSpan().Pos.Line), "\n")
			t.markTreeGlobalWrites(fd, name, trees)
			t.markObjectWrites(fd, name)
			t.noteBound(fd, name)
			t.tinv.fdOf[name] = fd
			if fd.IsMethod && invTypes[strings.TrimPrefix(gnoTypeString(fd.Recv.Type), "*")] {
				t.tinv.recvOf[name] = string(fd.Recv.Name)
			}
			for _, s := range t.invSlots(fd, invTypes) {
				if !s.out && s.bad == "" {
					k := slotKey(name, s.name)
					t.tinv.writes[k], calls[k] = t.slotWrites(fd, s.name, t.structNamed(s.typ))
				}
			}
		}
	}
	for changed := true; changed; {
		changed = false
		for k, cs := range calls {
			for _, c := range cs {
				for w := range t.tinv.writes[slotKey(c, t.tinv.recvOf[c])] {
					if !t.tinv.writes[k][w] {
						t.tinv.writes[k][w], changed = true, true
					}
				}
			}
		}
	}
}

// slotWrites is what fd writes directly of the T named name, and the
// methods it calls on it. A T used other than through a field or a method
// call may be written anywhere: "*".
func (t *translator) slotWrites(fd *gnolang.FuncDecl, name string, st *types.Struct) (map[string]bool, []string) {
	w := map[string]bool{}
	var calls []string
	if fd.Body == nil || st == nil {
		return w, nil
	}
	gnolang.Transcribe(fd, func(ns []gnolang.Node, ftyp gnolang.TransField, index int,
		n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
		x, ok := n.(*gnolang.NameExpr)
		if stage != gnolang.TRANS_ENTER || !ok || string(x.Name) != name || len(ns) < 2 {
			return n, gnolang.TRANS_CONTINUE
		}
		sel, ok := ns[len(ns)-1].(*gnolang.SelectorExpr)
		if !ok || sel.X != x {
			w["*"] = true
			return n, gnolang.TRANS_CONTINUE
		}
		f := string(sel.Sel)
		if fieldNamed(st, f) == nil {
			if call, ok := ns[len(ns)-2].(*gnolang.CallExpr); ok && call.Func == sel {
				calls = append(calls, t.methodCallee(sel))
			} else {
				w["*"] = true // a method value: who knows what it is run with
			}
			return n, gnolang.TRANS_CONTINUE
		}
		// Climb the place sel heads (x.f.g, x.f[k], *x.f) to what uses it.
		var top gnolang.Node = sel
		k := len(ns) - 2
		for ; k >= 0; k-- {
			switch a := ns[k].(type) {
			case *gnolang.SelectorExpr:
				if a.X == top {
					top = a
					continue
				}
			case *gnolang.IndexExpr:
				if a.X == top {
					top = a
					continue
				}
			case *gnolang.StarExpr:
				if a.X == top {
					top = a
					continue
				}
			}
			break
		}
		if k < 0 {
			return n, gnolang.TRANS_CONTINUE
		}
		switch a := ns[k].(type) {
		case *gnolang.AssignStmt:
			for _, l := range a.Lhs {
				if l == top {
					w[f] = true
				}
			}
		case *gnolang.IncDecStmt:
			w[f] = true
		case *gnolang.RefExpr:
			w[f], w[treeKey(f)] = true, true
		case *gnolang.CallExpr:
			m, isSel := top.(*gnolang.SelectorExpr)
			switch {
			case a.Func == top && isSel && m.X == sel:
				if !t.readShare[t.methodCallee(m)] {
					w[treeKey(f)] = true
				}
			case a.Func == top:
				w[f] = true
			default:
				w[f], w[treeKey(f)] = true, true // handed on
			}
		}
		return n, gnolang.TRANS_CONTINUE
	})
	return w, calls
}

// authorSides splits a method's own clauses into requires and ensures.
func (t *translator) authorSides(method string) (req, ens string) {
	var r, e []string
	for _, l := range strings.Split(t.tinv.author[method], "\n") {
		switch {
		case strings.HasPrefix(l, "requires"):
			r = append(r, l)
		case strings.HasPrefix(l, "ensures"):
			e = append(e, l)
		}
	}
	return strings.Join(r, "\n"), strings.Join(e, "\n")
}

// typeInvGrants is the permission one slot needs to state its clauses, as
// Gno spec terms, and that each field it only reads keeps its value (none
// where a dynamic call may re-enter and change it). A permission the author
// grants is left to the author; one granted on one side only is refused.
func (t *translator) typeInvGrants(method string, fd *gnolang.FuncDecl, s invSlot, clauses []string) (grants, frames []string, asym string) {
	st := t.structNamed(s.typ)
	if st == nil {
		return nil, nil, ""
	}
	req, ens := t.authorSides(method)
	joined := strings.Join(clauses, "\n")
	contractText := req + "\n" + ens
	written := t.tinv.writes[slotKey(method, s.name)]
	bodyFields := map[string]bool{}
	if fd != nil && !s.out {
		gnolang.Transcribe(fd, func(ns []gnolang.Node, ftype gnolang.TransField, index int, n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
			if stage == gnolang.TRANS_ENTER {
				if sel, ok := n.(*gnolang.SelectorExpr); ok {
					if nm, ok := sel.X.(*gnolang.NameExpr); ok && string(nm.Name) == s.name {
						bodyFields[string(sel.Sel)] = true
					}
				}
			}
			return n, gnolang.TRANS_CONTINUE
		})
	}
	share := func(key string) string {
		if s.out || written["*"] || written[key] {
			return ""
		}
		return ", 1/2"
	}
	reentered := len(t.reentrantHavoc[method]) > 0
	// authored reports whether the author grants it; asym is set when one side only.
	authored := func(re *regexp.Regexp, what string) bool {
		r, e := re.MatchString(req), re.MatchString(ens)
		if !s.out && r != e {
			asym = "the author grants " + what + " on one side of the contract only"
		}
		return e || (!s.out && r)
	}
	for i := 0; i < st.NumFields(); i++ {
		f := st.Field(i).Name()
		loc := regexp.QuoteMeta(s.name + "." + f)
		mentionedInInv := regexp.MustCompile(`\b` + loc + `\b`).MatchString(joined)
		mentionedInContract := regexp.MustCompile(`\b` + loc + `\b`).MatchString(contractText) ||
			(s.out && s.name == "res0" && regexp.MustCompile(`\bresult\.`+regexp.QuoteMeta(f)+`\b`).MatchString(contractText))
		touchedInBody := bodyFields[f] || written[f]
		if !mentionedInInv && !mentionedInContract && !touchedInBody {
			continue
		}
		fieldAuthored := authored(regexp.MustCompile(`acc\(\s*`+loc+`\b`), "acc("+s.name+"."+f+")")
		if s.ptr && !fieldAuthored {
			grants = append(grants, "acc("+s.name+"."+f+share(f)+")")
			if share(f) != "" && !reentered {
				frames = append(frames, s.name+"."+f+" == old("+s.name+"."+f+")")
			}
		}
		pred := "Tree"
		if s.typ == t.tinv.mapStruct && isAvlTree(st.Field(i).Type()) {
			pred = "MapTree"
		}
		if (t.tinv.treePred || pred == "MapTree") && isAvlTree(st.Field(i).Type()) &&
			(mentionedInInv || touchedInBody || !fieldAuthored) &&
			!authored(regexp.MustCompile(`\b`+pred+`\(\s*`+loc+`\s*\)`), pred+"("+s.name+"."+f+")") {
			grants = append(grants, "acc("+pred+"("+s.name+"."+f+")"+share(treeKey(f))+")")
		}
	}
	return grants, frames, asym
}

// typeInvClauses places the type invariants on every T an exported entry
// receives or returns: the grants, which go before the author's clauses,
// and the clauses, after them. One it cannot place is refused by name.
func (t *translator) typeInvClauses(fd *gnolang.FuncDecl, scope *specScope) (pre, post []string) {
	if len(t.tinv.invs) == 0 {
		return nil, nil
	}
	method, who := t.declName(fd), gnoDisplayName(fd)
	for _, s := range t.invSlots(fd, t.invTypes()) {
		var clauses []string
		var idx []int
		for i := range t.tinv.invs {
			inv := &t.tinv.invs[i]
			if inv.typ != s.typ {
				continue
			}
			inv.tried = true
			refuse := func(why string, args ...any) {
				t.errorf(fd.GetSpan(), "unsupported in %s: the invariant `%s(%s): %s`, because %s", who, inv.typ, inv.binder, inv.clause, fmt.Sprintf(why, args...))
			}
			if s.bad != "" {
				refuse("%s", s.bad)
				continue
			}
			names, _ := bareNames(inv.clause)
			captured := ""
			for _, n := range slices.Sorted(maps.Keys(names)) {
				if _, hidden := scope.names[n]; hidden && n != inv.binder {
					captured = n
					break
				}
			}
			if captured != "" {
				refuse("it reads %s, which %s declares as its own", captured, who)
				continue
			}
			re := regexp.MustCompile(`(^|[^.\w])` + regexp.QuoteMeta(inv.binder) + `\b`)
			clauses, idx = append(clauses, re.ReplaceAllString(inv.clause, "${1}"+s.name)), append(idx, i)
		}
		if len(clauses) == 0 {
			continue
		}
		grants, frames, asym := t.typeInvGrants(method, fd, s, clauses)
		if t.nopanicOn() && s.ptr && !s.out {
			// A grant to a *T's fields is a hidden ticket for row 6 (F1).
			for i := range grants {
				grants[i] = "(" + s.name + " != nil ==> " + grants[i] + ")"
			}
		}
		if asym != "" {
			t.errorf(fd.GetSpan(), "unsupported in %s: the invariant on %s, because %s", who, s.name, asym)
			continue
		}
		t.touchGlobalsNamedIn(clauses, fd)
		guard := ""
		if s.out && s.ptr {
			guard = s.name + " != nil ==> "
		}
		if all := strings.Join(grants, " && "); all != "" && s.out {
			pre = append(pre, t.specClause("ensures "+guard+"("+all+")", scope, fd))
		} else if all != "" {
			pre = append(pre, t.specClause("requires "+all, scope, fd), t.specClause("ensures "+all, scope, fd))
		}
		// A nopanic *T may be called on nil: its clauses hold only on an object,
		// guarded after translation (a quantifier does not parse under ==>).
		inGuard := func(c string) string {
			if !t.nopanicOn() || !s.ptr || s.out {
				return c
			}
			lines := strings.Split(c, "\n")
			for i, l := range lines {
				kw, r, ok := strings.Cut(strings.TrimSpace(l), " ")
				if ok && (kw == "requires" || kw == "ensures") && strings.TrimSpace(r) != "" {
					lines[i] = l[:len(l)-len(strings.TrimLeft(l, " "))] + kw + " (" + s.name + " != null ==> (" + strings.TrimSpace(r) + "))"
				}
			}
			return strings.Join(lines, "\n")
		}
		if len(frames) > 0 {
			pre = append(pre, inGuard(t.specClause("ensures "+strings.Join(frames, " && "), scope, fd)))
		}
		for k, c := range clauses {
			var out []string
			if s.out {
				out = []string{t.specClause("ensures "+guard+"("+c+")", scope, fd)}
			} else {
				out = []string{inGuard(t.specClause("requires "+c, scope, fd)), inGuard(t.specClause("ensures "+c, scope, fd))}
			}
			if strings.TrimSpace(out[0]) == "" {
				t.errorf(fd.GetSpan(), "unsupported in %s: the invariant `%s: %s`, because it does not translate there", who, s.typ, c)
				continue
			}
			post = append(post, out...)
			t.tinv.invs[idx[k]].placed = true
		}
	}
	return pre, post
}

// typeInvAtCall is the type invariants on a non-entry's *T receiver and
// parameters, as a re-entrant call inside it owes and then assumes them.
func (t *translator) typeInvAtCall(fd *gnolang.FuncDecl, scope *specScope) []string {
	if len(t.tinv.invs) == 0 {
		return nil
	}
	var out []string
	for _, s := range t.invSlots(fd, t.invTypes()) {
		if s.out || !s.ptr || s.bad != "" {
			continue
		}
		for _, inv := range t.tinv.invs {
			if inv.typ != s.typ {
				continue
			}
			re := regexp.MustCompile(`(^|[^.\w])` + regexp.QuoteMeta(inv.binder) + `\b`)
			c := t.specClause("requires "+re.ReplaceAllString(inv.clause, "${1}"+s.name), scope, fd)
			if r, ok := strings.CutPrefix(strings.TrimSpace(c), "requires "); ok {
				r = strings.TrimSpace(r)
				if t.nopanicOn() {
					r = "(" + s.name + " != null ==> (" + r + "))"
				}
				out = append(out, r)
			}
		}
	}
	return out
}

// refuseUnplacedInvariants refuses an invariant nothing owes: one no
// exported entry carries is a claim nobody checks.
func (t *translator) refuseUnplacedInvariants() {
	for _, inv := range t.tinv.invs {
		if !inv.tried {
			t.errorf(lineSpan(inv.line), "unsupported: the invariant `%s(%s): %s`, because no exported entry receives or returns a %s, so nothing owes it",
				inv.typ, inv.binder, inv.clause, inv.typ)
		}
	}
	for _, inv := range t.invariants {
		if _, tried := t.tinv.pkgPlaced[inv]; !tried {
			t.errs = append(t.errs, fmt.Sprintf("0: unsupported: the invariant `%s`, because no exported function owes it", inv))
		}
	}
}

// holderOf names where a T sits in typ other than as the direct slot: a
// field, an element, a map entry. Only this package's types can hold one.
func (t *translator) holderOf(typ string, root types.Type, where string, direct bool, seen map[*types.Named]bool) string {
	switch x := root.(type) {
	case *types.Pointer:
		return t.holderOf(typ, x.Elem(), where, direct, seen)
	case *types.Named:
		if x.Obj().Pkg() != t.ti.pkg {
			return ""
		}
		if x.Obj().Name() == typ && !direct {
			return where
		}
		if seen[x] {
			return ""
		}
		seen[x] = true
		st, ok := x.Underlying().(*types.Struct)
		if !ok {
			return t.holderOf(typ, x.Underlying(), where, false, seen)
		}
		for i := 0; i < st.NumFields(); i++ {
			if h := t.holderOf(typ, st.Field(i).Type(), x.Obj().Name()+"."+st.Field(i).Name(), false, seen); h != "" {
				return h
			}
		}
	case *types.Struct:
		for i := 0; i < x.NumFields(); i++ {
			if h := t.holderOf(typ, x.Field(i).Type(), where+"."+x.Field(i).Name(), false, seen); h != "" {
				return h
			}
		}
	case *types.Slice:
		return t.holderOf(typ, x.Elem(), where, false, seen)
	case *types.Array:
		return t.holderOf(typ, x.Elem(), where, false, seen)
	case *types.Map:
		if h := t.holderOf(typ, x.Key(), where, false, seen); h != "" {
			return h
		}
		return t.holderOf(typ, x.Elem(), where, false, seen)
	case *types.Chan:
		return t.holderOf(typ, x.Elem(), where, false, seen)
	}
	return ""
}

// refuseUnownedInvariants refuses a type invariant some exported entry can
// break while owing nothing: a T held other than as a direct receiver,
// parameter or result (a field, an element, a package variable), or a
// package variable the clause reads that an exported entry writes.
func (t *translator) refuseUnownedInvariants(files []*gnolang.FileNode, tis []*typeIndex) {
	if len(t.tinv.invs) == 0 || t.ti == nil || t.ti.pkg == nil {
		return
	}
	type root struct {
		typ    types.Type
		where  string
		direct bool
	}
	var roots []root
	exportedDecl := map[string]string{}
	for _, name := range t.ti.pkg.Scope().Names() {
		if v, ok := t.ti.pkg.Scope().Lookup(name).(*types.Var); ok {
			roots = append(roots, root{v.Type(), "the package variable " + name, false})
		}
	}
	for i, fn := range files {
		t.ti = tis[i]
		for _, d := range fn.Decls {
			fd, ok := d.(*gnolang.FuncDecl)
			if !ok || !t.isEntryDecl(fd) {
				continue
			}
			who := gnoDisplayName(fd)
			exportedDecl[t.declName(fd)] = who
			sig := t.signatureOf(fd)
			if sig == nil {
				continue
			}
			if r := sig.Recv(); r != nil {
				roots = append(roots, root{r.Type(), "the receiver of " + who, true})
			}
			for k := 0; k < sig.Params().Len(); k++ {
				if sig.Variadic() && k == sig.Params().Len()-1 {
					continue // invSlots refuses a variadic T by name
				}
				p := sig.Params().At(k)
				roots = append(roots, root{p.Type(), "the parameter " + p.Name() + " of " + who, true})
			}
			for k := 0; k < sig.Results().Len(); k++ {
				roots = append(roots, root{sig.Results().At(k).Type(), "a result of " + who, true})
			}
		}
	}
	kept := t.tinv.invs[:0]
	for _, inv := range t.tinv.invs {
		refuse := func(why string, args ...any) {
			t.errorf(lineSpan(inv.line), "unsupported: the invariant `%s(%s): %s`, because %s", inv.typ, inv.binder, inv.clause, fmt.Sprintf(why, args...))
		}
		seen, holder := map[*types.Named]bool{}, ""
		for _, r := range roots {
			if holder = t.holderOf(inv.typ, r.typ, r.where, r.direct, seen); holder != "" {
				break
			}
		}
		if holder != "" {
			refuse("%s holds a %s; a type invariant needs every %s to be a direct receiver, parameter or result", holder, inv.typ, inv.typ)
			continue
		}
		names, _ := bareNames(inv.clause)
		writer, read := "", ""
		for _, n := range slices.Sorted(maps.Keys(names)) {
			if _, isVar := t.ti.pkg.Scope().Lookup(n).(*types.Var); !isVar || n == inv.binder {
				continue
			}
			for _, m := range slices.Sorted(maps.Keys(exportedDecl)) {
				if t.globalWrit[m][n] || t.globalWrit[m][treeKey(n)] {
					writer, read = exportedDecl[m], n
					break
				}
			}
			if writer != "" {
				break
			}
		}
		if writer != "" {
			refuse("it reads %s, which %s writes while owing nothing on a %s", read, writer, inv.typ)
			continue
		}
		kept = append(kept, inv)
	}
	t.tinv.invs = kept
}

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
	avlNames := map[string]bool{}
	for _, imp := range pkg.Imports() {
		if avlPathRe.MatchString(imp.Path()) {
			avlNames[imp.Name()] = true
		}
	}
	for i, fn := range files {
		if bad := t.ptrTreeWrites(fn, tis[i], structName, field, st, avlNames); bad != "" {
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
					if !freshTreeRhs(r, avlNames) {
						bad = fmt.Sprintf("the write on line %d gives it a value that may alias", l.GetSpan().Pos.Line)
					}
				} else if t.isStructValue(l, ti, structName) {
					if _, ok := r.(*gnolang.CompositeLitExpr); !ok {
						bad = fmt.Sprintf("the write on line %d assigns a whole %s, whose %s it does not show", l.GetSpan().Pos.Line, structName, field)
					}
				}
			}
		case *gnolang.CompositeLitExpr:
			if !isStructTypeNamed(ti.at(x.GetSpan()), structName, pkgOf(ti)) {
				break
			}
			if x.IsKeyed() {
				for _, e := range x.Elts {
					if k, ok := e.Key.(*gnolang.NameExpr); ok && string(k.Name) == field && !freshTreeRhs(e.Value, avlNames) {
						bad = fmt.Sprintf("the literal on line %d fills %s with a value that may alias", x.GetSpan().Pos.Line, field)
					}
				}
			} else if idx := fieldIndex(st, field); idx >= 0 && idx < len(x.Elts) && !freshTreeRhs(x.Elts[idx].Value, avlNames) {
				bad = fmt.Sprintf("the literal on line %d fills %s with a value that may alias", x.GetSpan().Pos.Line, field)
			}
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

func freshTreeRhs(r gnolang.Expr, avlNames map[string]bool) bool {
	if r == nil {
		return false
	}
	if n, ok := r.(*gnolang.NameExpr); ok {
		return string(n.Name) == "nil"
	}
	return isNewTreeRhs(r, avlNames)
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
		var found *types.Package
		for _, imp := range t.ti.pkg.Imports() {
			if imp.Name() == name {
				found = imp
				break
			}
		}
		if found == nil {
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
				if out := t.specClause("requires "+inv, sc, nil); strings.TrimSpace(out) != "" {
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
	if t.ti == nil || t.ti.pkg == nil || !reWord(name).MatchString(clause) {
		return false
	}
	for _, g := range t.ti.pkg.Scope().Names() {
		if _, ok := t.ti.pkg.Scope().Lookup(g).(*types.Var); ok && g != name && reWord(g).MatchString(clause) {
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

var bindsKRe = regexp.MustCompile(`\b(forall|exists)\s+k\b`)

// renameBoundK renames an invariant's bound k where the entry has a
// parameter, receiver or result k: Viper refuses the two side by side.
func renameBoundK(clause string, fd *gnolang.FuncDecl) string {
	if !bindsKRe.MatchString(clause) {
		return clause
	}
	taken := fd.IsMethod && fd.Recv.Name == "k"
	for _, p := range append(append(gnolang.FieldTypeExprs{}, fd.Type.Params...), fd.Type.Results...) {
		taken = taken || p.Name == "k"
	}
	if !taken {
		return clause
	}
	return regexp.MustCompile(`\bk\b`).ReplaceAllString(clause, "k_obj")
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
		inv := renameBoundK(inv, fd)
		out := t.specClause("ensures "+inv, scope, fd)
		if strings.TrimSpace(out) == "" {
			t.errorf(fd.GetSpan(), "unsupported in init: the invariant `%s`, owed when package initialization ends, because it does not translate there", inv)
			continue
		}
		contract = append(contract, out)
		for _, c := range invConjuncts(inv) {
			v := strings.TrimSpace(t.specClause("requires "+c, scope, fd))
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
			if zeros, _ := fd.GetAttribute(genesisZerosAttr).([]string); slices.ContainsFunc(zeros, func(z string) bool {
				return reWord(globalLoc(z)).MatchString(v) || strings.Contains(v, "("+globalLoc(z)+")")
			}) {
				head = append(head, v)
				p := fmt.Sprintf("%s: invariant conjunct %s assumed at genesis, on the zero value init starts from", t.pkg, resugar(c))
				// Tested when the module's oracle runs its zero value (`// zero value: P`).
				if pm := reGenesisPred.FindStringSubmatch(v); pm != nil && strings.Contains(oracleSrc, "// zero value: "+pm[1]+"\n") {
					t.oracleChecked = append(t.oracleChecked, p)
				} else if !slices.Contains(t.premises, p) {
					t.premises = append(t.premises, p)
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
		}
	}
	return contract, head, genesis
}

// initFolds: fd's body folds conjunct c in a ghost statement, so init owes
// it like the state part rather than assuming it.
func (t *translator) initFolds(fd *gnolang.FuncDecl, c string) bool {
	sp := fd.GetSpan()
	want := strings.Join(strings.Fields(c), "")
	for i := sp.Pos.Line; i < sp.End.Line && i < len(t.lines); i++ {
		rest, ok := strings.CutPrefix(strings.TrimSpace(t.lines[i]), "// @")
		if !ok {
			continue
		}
		f, ok := strings.CutPrefix(strings.TrimSpace(rest), "fold ")
		if ok && strings.Join(strings.Fields(f), "") == want {
			return true
		}
	}
	return false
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
