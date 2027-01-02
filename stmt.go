package main

// Statements: the shapes a function body is made of, and the ghost
// statements written between them. Viper has no return, so a return
// assigns the results and jumps to the one exit; break and continue
// become goto; a switch becomes an if/else chain.

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
)

// loopCtx is one loop being translated. An opaque call anywhere inside it
// (condition, post, body, however nested) makes every enclosing loop forget
// again right after it leaves (T235r2 D).
type loopCtx struct {
	span    gnolang.Span
	tainted bool
	callee  string
	noInv   bool // a call in it may have broken the invariant and does not owe it
	// ret: a return inside this loop was seen; retSpan is where it was (T239 A).
	ret     bool
	retSpan gnolang.Span
	// The names in scope before the loop: what a post-loop forget may name.
	locals           map[string]bool
	boxCell, arrCell map[string]string
	rename           map[string]string
}

// loopSnapshot records the in-scope names before a loop declares its own.
// Only names a Go local stands for are kept: a synthetic Viper temporary has
// no reach to forget, and refusing on one would cost an honest loop.
func (t *translator) loopSnapshot(span gnolang.Span) *loopCtx {
	locals := map[string]bool{}
	for n := range t.locals {
		if t.knownLoopName(n) {
			locals[n] = true
		}
	}
	return &loopCtx{
		span:    span,
		locals:  locals,
		boxCell: maps.Clone(t.boxCell),
		arrCell: maps.Clone(t.arrCell),
		rename:  maps.Clone(t.rename),
	}
}

// knownLoopName reports whether n stands for a declared Go local.
func (t *translator) knownLoopName(n string) bool {
	if len(t.localGo[n]) > 0 || len(t.localObj[n]) > 0 {
		return true
	}
	if base, ok := trimDerived(n, "_c"); ok && len(t.localGo[base]) > 0 {
		return true
	}
	if vt := t.types[ident(n)]; vt == "Int" || vt == "Bool" || vt == "Perm" {
		return true
	}
	return false
}

// another gives a temporary that stands for any value another value each time
// its line runs, where a loop or a goto may run it again.
func (t *translator) another(name, typ, indent string) []string {
	if len(t.loops) == 0 && len(t.labelsUsed) == 0 {
		return nil
	}
	if typ == "Int" {
		return []string{fmt.Sprintf("%s%s := %[2]s + 1", indent, name)}
	}
	t.declareFrameHelp("anotherRef")
	return []string{fmt.Sprintf("%s%s := anotherRef(%[2]s)", indent, name)}
}

func (t *translator) pushLoop(c *loopCtx) { t.loops = append(t.loops, c) }

// markLoopOpaque taints every enclosing loop: the call is inside each of them.
func (t *translator) markLoopOpaque(callee string) {
	for _, c := range t.loops {
		c.tainted = true
		if c.callee == "" {
			c.callee = callee
		}
	}
}

// popLoop emits the opaque forget after a loop that contained an opaque call,
// as if a call stood there: only private locals keep their facts.
func (t *translator) popLoop(b *strings.Builder, indent string) {
	if len(t.loops) == 0 {
		return
	}
	c := t.loops[len(t.loops)-1]
	t.loops = t.loops[:len(t.loops)-1]
	if !c.tainted {
		return
	}
	savedLocals, savedBox, savedArr, savedRename := t.locals, t.boxCell, t.arrCell, t.rename
	t.locals, t.boxCell, t.arrCell, t.rename = c.locals, c.boxCell, c.arrCell, c.rename
	var pre []string
	// If this method maintains the package invariant, assert it holds before
	// the deferred post-loop opaque forget and restore it after (every opaque
	// re-entering call inside the loop re-establishes the package invariant).
	restoreInv := !c.noInv && (t.isEntry(t.inMethod) || t.invKeep[t.inMethod]) && !t.noInvBack("") && len(t.invAtCall()) > 0
	if restoreInv {
		for _, inv := range t.invAtCall() {
			pre = append(pre, fmt.Sprintf("%sassert %s // opaque call in a loop owes the invariant", indent, inv))
		}
	}
	// No callee: the argument-specific duplicate checks belong to the call
	// that happened, and this forget has no arguments of its own.
	groups := t.opaqueForget(c.span, "", nil, indent)
	others, flat, _ := t.captureOpaque(groups, &pre, indent)
	t.emitOpaqueForget(others, flat, &pre, indent,
		"opaque call in a loop: only private locals keep their facts", c.span)
	if restoreInv {
		t.invAfter(&pre, indent)
	}
	t.locals, t.boxCell, t.arrCell, t.rename = savedLocals, savedBox, savedArr, savedRename
	writeAll(b, pre)
	if c.ret {
		// The forget at the function exit can only be placed for a named
		// body, so a literal or a deferred body is refused rather than lose it.
		if t.lifting > 0 || t.deferEnd != "" {
			t.errorf(c.retSpan, "a return inside a loop that contains an opaque call is unsupported here: break out of the loop first")
		} else {
			t.opqLoopRet = true
		}
	}
	if t.opqFlagUsed && t.lifting == 0 && t.deferEnd == "" {
		fmt.Fprintf(b, "%s%s := false\n", indent, t.opqFlag)
	}
}

// opqRetEndForget forgets at the function's one exit, behind the flag a
// return inside a loop set: that path skipped the post-loop forget (T239 A).
func (t *translator) opqRetEndForget(fd *gnolang.FuncDecl, indent string) string {
	if len(t.errs) > t.errBase {
		// The function is already refused; a second refusal is only noise.
		return ""
	}
	var pre []string
	restoreInv := !t.opqNoInv && (t.isEntry(t.inMethod) || t.invKeep[t.inMethod]) && !t.noInvBack("") && len(t.invAtCall()) > 0
	if restoreInv {
		for _, inv := range t.invAtCall() {
			pre = append(pre, fmt.Sprintf("%s  assert %s // opaque call in a loop owes the invariant", indent, inv))
		}
	}
	groups := t.opaqueForget(fd.GetSpan(), "", nil, indent+"  ")
	others, flat, _ := t.captureOpaque(groups, &pre, indent+"  ")
	t.emitOpaqueForget(others, flat, &pre, indent+"  ",
		"opaque call in a loop: only private locals keep their facts", fd.GetSpan())
	if restoreInv {
		t.invAfter(&pre, indent+"  ")
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%sif (%s) {\n", indent, t.opqFlag)
	writeAll(&b, pre)
	fmt.Fprintf(&b, "%s}\n", indent)
	return b.String()
}

// noteLoopReturn records that a return leaves every enclosing loop; a loop
// that turns out opaque then owes the function exit a forget (T239 A).
func (t *translator) noteLoopReturn(span gnolang.Span) {
	for _, c := range t.loops {
		c.ret = true
		if c.retSpan.Pos.Line == 0 {
			c.retSpan = span
		}
	}
}

// opqFlagName picks a flag name the source never uses, so no local shadows it.
func (t *translator) opqFlagName() string {
	name := "opq_via"
	src := strings.Join(t.lines, "\n")
	for strings.Contains(src, name) {
		name += "_"
	}
	return name
}

// deferFlagName picks a defer-flag prefix the source never uses, as above.
func (t *translator) deferFlagName() string {
	name := "opq_d"
	src := strings.Join(t.lines, "\n")
	for strings.Contains(src, name) {
		name += "_"
	}
	return name
}

// newDeferFlag names one defer's ghost Bool; the counter is per file so two
// bodies never share a name.
func (t *translator) newDeferFlag() string {
	t.deferFlagCount++
	return fmt.Sprintf("%s%d", t.deferFlagPrefix, t.deferFlagCount)
}

// block translates statements, emitting any `// @` ghost statements that sit
// above each one -- and the trailing block above the closing brace, which is
// where fold statements usually live.
func (t *translator) block(stmts []gnolang.Stmt, indent string, fd *gnolang.FuncDecl, endLine int) string {
	var b strings.Builder
	t.blockSeq++
	t.blockIDs = append(t.blockIDs, t.blockSeq)
	defer func() { t.blockIDs = t.blockIDs[:len(t.blockIDs)-1] }()
	var ofLine map[gnolang.Stmt][]string
	for i, s := range stmts {
		t.stmtSeq++
		// A Go label becomes a Viper one. Only a label outside every loop
		// is allowed (see gotoIsFlat), so this never opens a jump into a
		// loop, which Viper rejects anyway.
		if l := s.GetLabel(); l != "" && t.labelsUsed[string(l)] {
			// A goto can jump here after reassigning locals, so drop any
			// flow-sensitive must-alias assumptions at label entry.
			t.refAlias = map[string]string{}
			fmt.Fprintf(&b, "%slabel glbl_%s\n", indent, ident(string(l)))
		}
		// A loop that redeclares a parameter: its ghosts name the loop's own.
		saved := t.loopNames
		if m, ok := s.GetAttribute(scopeBeforeAttr).(map[string]string); ok {
			t.loopNames = mergeNames(t.loopNames, m)
		}
		outer := t.loopNames
		if m, ok := s.GetAttribute(loopShadowAttr).(map[string]string); ok {
			t.loopNames = mergeNames(t.loopNames, m)
		}
		var ghosts []string
		// A one-line body puts its first statement on the declaration line,
		// where the lines above are the function's own contract, not
		// annotations on that statement.
		// Those above `for ... { s` are the loop's.
		if line := s.GetSpan().Pos.Line; line != t.aroundLine && (fd == nil || line > fd.GetSpan().Pos.Line) {
			if i == 0 || stmts[i-1].GetSpan().Pos.Line != line {
				ofLine = shareLine(t.annotationsAbove(line), stmts[i:])
			}
			ghosts = ofLine[s]
		}
		// A loop header's own variables are in scope for its invariant, which
		// is translated before forStmt runs Init (T199 fix 6).
		savedVars, inner := t.loopVars, t.loopNames
		wholes := rawWholes(ghosts)
		var place *rulePlace
		if len(ghosts) > 0 {
			place = t.above(s)
		}
		for i := range ghosts {
			t.loopVars, t.loopNames = savedVars, inner
			if isLoop(s) && (strings.HasPrefix(ghosts[i], "invariant ") || strings.HasPrefix(ghosts[i], "decreases")) {
				t.loopVars = mergeNameSet(t.loopVars, loopHeaderVars(s))
			} else {
				t.loopNames = outer // any other rule runs before the loop
			}
			t.aboveLoop, t.rawWhole, t.ruleLine = isLoop(s), wholes[i], s.GetSpan().Pos.Line
			t.rulePlace = place
			if isLoop(s) && !strings.HasPrefix(ghosts[i], "invariant ") && !strings.HasPrefix(ghosts[i], "decreases") {
				t.rulePlace = t.placeAt(s.GetSpan().Pos.Line, s.GetSpan().Pos.Column)
			}
			ghosts[i] = t.ghostStmt(ghosts[i], fd)
			t.aboveLoop, t.rawWhole, t.rulePlace = false, nil, nil
		}
		t.loopVars, t.loopNames = savedVars, inner
		if isLoop(s) {
			// `invariant` lines go inside the while header
			var before []string
			t.loopSpec = nil
			inSpec := false
			for _, g := range ghosts {
				switch {
				case strings.HasPrefix(g, "invariant"), strings.HasPrefix(g, "decreases"):
					inSpec = true
				case strings.HasPrefix(g, "fold"), strings.HasPrefix(g, "unfold"),
					strings.HasPrefix(g, "assert"), strings.HasPrefix(g, "ghost"),
					strings.HasPrefix(g, "inhale"), strings.HasPrefix(g, "exhale"):
					inSpec = false
				}
				// anything else continues the previous line
				if inSpec {
					t.loopSpec = append(t.loopSpec, g)
				} else {
					before = append(before, g)
				}
			}
			ghosts = before
		}
		// A ghost statement above `return f(x)` belongs AFTER the call,
		// not before it. Folding a predicate back before the call would
		// take away the footprint the call needs; folding it after is the
		// only placement that can be meant, and the hoisted temporary is
		// the only place to put it. `Has` could not be specified without
		// this: it ends in `return node.getLeftNode().Has(key)`, so the
		// predicate has to be folded back after the recursive call and
		// before the result is assigned.
		// `// @ after <stmt>` is emitted after the statement's operands
		// have been read, rather than before it. Position alone cannot
		// decide: `return left.Has(key)` needs the fold afterwards, and
		// `return node.rotateRight()` needs it before, and the two look
		// identical. So the author says which.
		var held []string
		ghosts, held = splitAfter(ghosts)
		if _, isReturn := s.(*gnolang.ReturnStmt); !isReturn && len(held) > 0 {
			t.errorf(s.GetSpan(), "`// @ after` above a statement that is not a return is unsupported: write it below the statement, without `after`")
			held = nil
		}
		t.retGhosts = held
		b.WriteString(t.openPendingFor(s, ghosts, indent))
		for _, ghost := range ghosts {
			fmt.Fprintf(&b, "%s%s\n", indent, ghost)
		}
		around := t.aroundLine
		t.aroundLine = s.GetSpan().Pos.Line
		b.WriteString(t.stmt(s, indent, fd))
		t.aroundLine = around
		if len(t.retGhosts) > 0 {
			t.errorf(s.GetSpan(), "`// @ after` is unsupported above this return")
			t.retGhosts = nil
		}
		if isLoop(s) {
			t.closeAfter = nil // what the body left pending, it may not have run
		}
		t.loopNames = saved
	}
	// Same reason as above: with a one-line body the closing brace sits on
	// the declaration line, and what is above it is the contract.
	if fd == nil || endLine > fd.GetSpan().Pos.Line {
		saved := t.loopNames
		if len(stmts) > 0 {
			if m, ok := stmts[len(stmts)-1].GetAttribute(scopeAfterAttr).(map[string]string); ok {
				t.loopNames = mergeNames(t.loopNames, m)
			}
		}
		last := t.annotationsAbove(endLine)
		wholes := rawWholes(last)
		for i, ghost := range last {
			if _, isAfter := cutSpecKW(strings.TrimSpace(ghost), "after"); isAfter {
				t.errorf(lineSpan(endLine), "in `%s`: `after` must sit directly above a statement, not at the end of a block", ghost)
				continue
			}
			t.rawWhole = wholes[i]
			t.ruleLine = endLine
			t.rulePlace = t.placeEnd(stmts, endLine)
			ghost = t.ghostStmt(ghost, fd)
			t.rawWhole, t.rulePlace = nil, nil
			fmt.Fprintf(&b, "%s%s\n", indent, ghost)
		}
		t.loopNames = saved
	}
	return b.String()
}

// targetOperands lists the sub-expressions a write target evaluates, in the
// order the VM does, before the right-hand side. A rebuilt target keeps its
// base, so its address operands move, not the value they name.
func (t *translator) targetOperands(l gnolang.Expr) []gnolang.Expr {
	switch x := l.(type) {
	case *gnolang.IndexExpr:
		if t.inPlaceTarget(l) && t.isArrayExpr(x.X) {
			return append(t.addressOperands(x.X), x.Index)
		}
		return []gnolang.Expr{x.X, x.Index}
	case *gnolang.SelectorExpr:
		if t.inPlaceTarget(l) {
			return t.addressOperands(x.X)
		}
		return []gnolang.Expr{x.X}
	case *gnolang.StarExpr:
		return []gnolang.Expr{x.X}
	case *gnolang.NameExpr: // a variable is found without reading anything
	default:
		unlisted(l, kAny) // nothing else is a place to write to
	}
	return nil
}

// addressOperands lists what evaluating e for a location reads, in order: a
// name nothing, an index its container's and key, a rebuilt value's base. A
// reference or value with a location of its own is frozen whole.
func (t *translator) addressOperands(e gnolang.Expr) []gnolang.Expr {
	switch x := e.(type) {
	case *gnolang.NameExpr:
		// A pointer, slice, or map variable (`p` in `p.Arr[0] = ...` or
		// `p.Sub.X = ...`) holds a heap address whose binding may be overwritten
		// by a parallel LHS (`p, p.Arr[0] = b, 99`) or a side-effecting RHS
		// (`p.Arr[0] = flip()`); snapshot `p` itself. Value structs/arrays
		// (`s.X += 1`, `a[0] += 1`) have no separate address to snapshot.
		if typ := t.ti.at(e.GetSpan()); typ != nil {
			switch nonNil(typ).(type) {
			case *types.Pointer, *types.Slice, *types.Map:
				return []gnolang.Expr{e}
			}
		}
		return nil
	case *gnolang.IndexExpr:
		if !t.isArrayExpr(x.X) {
			return []gnolang.Expr{x.X, x.Index}
		}
		return append(t.addressOperands(x.X), x.Index)
	case *gnolang.SelectorExpr:
		if t.inPlaceTarget(e) {
			return t.addressOperands(x.X)
		}
		// A heap-held struct value or fixed-size array field (e.g. `p.Sub` in
		// `p.Sub.X += 1` or `p.Arr` in `p.Arr[0] += 1`) is NOT a heap pointer:
		// snapshotting `p.Sub` or `p.Arr` into a temp would cause storeInPlace /
		// setArrayElement to overwrite the dead temp instead of the heap field.
		// Snapshot the owner's address (`x.X`) instead, unless the field itself
		// is a heap-backed refStruct (which IS a Ref).
		if t.refStructOf(x) == "" {
			if typ := t.ti.at(e.GetSpan()); typ != nil {
				if _, isArr := nonNil(typ).(*types.Array); isArr || isStructValue(typ) {
					return t.addressOperands(x.X)
				}
			}
		}
		return []gnolang.Expr{e}
	case *gnolang.StarExpr:
		return []gnolang.Expr{x.X}
	default:
		unlisted(e, 0) // read whole and kept, before the right side runs
	}
	return []gnolang.Expr{e}
}

// mapIncDec emits `m[k]++` / `m[k]--`: the map reference and key are fixed
// once before the entry is read, then the entry is updated through them.
func (t *translator) mapIncDec(x *gnolang.IncDecStmt, ix *gnolang.IndexExpr, indent string) string {
	if t.floatMapKey(t.ti.at(ix.X.GetSpan()), x.GetSpan()) {
		return ""
	}
	if t.nopanicOn() {
		if what := t.nopanicMapKey(t.ti.at(ix.X.GetSpan())); what != "" {
			t.nopanicRefuse(x.GetSpan(), what)
			return ""
		}
		// `m[k]++` writes an entry; the same nil-map row the assignment
		// path refuses (C8-2, row 7).
		t.nopanicRefuse(x.GetSpan(), "nil map write")
		return ""
	}
	var b strings.Builder
	var pre []string
	field := t.mapField(t.ti.at(ix.X.GetSpan()))
	if field == "" {
		t.errorf(x.GetSpan(), "a map with this key or value type is unsupported")
		return ""
	}
	op := gnolang.ADD_ASSIGN
	if x.Op == gnolang.DEC {
		op = gnolang.SUB_ASSIGN
	}
	one := "1"
	if t.viperTypeAt(ix) == "Flt" {
		one = t.floatConst("1")
	}
	rhs, ok := t.compoundValue(ix, op, t.expr(ix, &pre, indent), one, &pre, indent)
	if !ok {
		return ""
	}
	target := t.expr(ix.X, &pre, indent)
	idx, ok := t.mapKey(t.ti.at(ix.X.GetSpan()), t.valueExpr(ix.Index, &pre, indent), ix.GetSpan())
	if !ok {
		return ""
	}
	writeAll(&b, pre)
	fmt.Fprintf(&b, "%s%s.%s := %s.%s[%s := %s]\n", indent, target, field, target, field, idx, rhs)
	return b.String()
}

// refuseMapTargets refuses a simultaneous write to a map entry: the entry has
// no location, so the sequential write path would emit a read as its target.
func (t *translator) refuseMapTargets(lhs []gnolang.Expr) bool {
	for _, l := range lhs {
		if ix, ok := l.(*gnolang.IndexExpr); ok && isMapType(t.ti.at(ix.X.GetSpan())) {
			t.errorf(ix.GetSpan(), "a simultaneous assignment to a map entry is unsupported")
			return true
		}
	}
	return false
}

func (t *translator) stmt(s gnolang.Stmt, indent string, fd *gnolang.FuncDecl) string {
	errs := len(t.errs)
	out := t.stmtText(s, indent, fd)
	switch s.(type) {
	case *gnolang.AssignStmt, *gnolang.IncDecStmt, *gnolang.ExprStmt, *gnolang.DeclStmt, *gnolang.ReturnStmt, *gnolang.DeferStmt:
		if len(t.errs) == errs { // the others hold statements: expr checks their heads
			t.refuseRunTwice(s, out)
		}
	case *gnolang.RangeStmt: // its head is an expression, which expr checks
	default:
		unlisted(s, kWrites|kHands|kRuns) // what runs no call by itself; statements inside come here too
	}
	return out
}

func (t *translator) stmtText(s gnolang.Stmt, indent string, fd *gnolang.FuncDecl) string {
	var b strings.Builder
	var pre []string

	switch x := s.(type) {
	case *gnolang.AssignStmt:
		if t.refuseStarField(x.Lhs) || t.refuseHeldRedefine(x) || t.refuseStaleTarget(x) || t.refuseOverlap(x) {
			return ""
		}
		// A simultaneous write finds every place before it stores to one
		// (T241 R4/R5); plain.go has moved the calls that come before.
		var lpre []string
		release := func() {}
		if len(x.Lhs) > 1 {
			if t.refuseMapTargets(x.Lhs) {
				return ""
			}
			var ops []gnolang.Expr
			for _, l := range x.Lhs {
				ops = append(ops, t.targetOperands(l)...)
			}
			release = t.forceSnapOperands(ops, &lpre, indent)
		}
		body := t.writeChecks(x.Lhs, indent) + t.heldChecks(x, indent) + t.assign(x, indent)
		t.noteTempCopies(body)
		release()
		if len(lpre) > 0 {
			return strings.Join(lpre, "\n") + "\n" + body
		}
		return body

	case *gnolang.DeclStmt:
		for _, d := range x.Body {
			vd, ok := d.(*gnolang.ValueDecl)
			if !ok {
				t.errorf(x.GetSpan(), "unsupported declaration %T", d)
				continue
			}
			// `var a, b = f()`: one call, several results -- the multi-value
			// define, which types and assigns every name, not just the first.
			if len(vd.Values) == 1 && len(vd.NameExprs) > 1 && !vd.Const {
				if vd.Type != nil {
					t.errorf(vd.GetSpan(), "unsupported: a typed var declaration of a call's several results")
					continue
				}
				lhs := make([]gnolang.Expr, len(vd.NameExprs))
				for i := range vd.NameExprs {
					lhs[i] = &vd.NameExprs[i]
				}
				as := &gnolang.AssignStmt{Lhs: lhs, Op: gnolang.DEFINE, Rhs: vd.Values}
				as.SetSpan(vd.GetSpan())
				t.resultTyped = true
				b.WriteString(t.assign(as, indent))
				t.resultTyped = false
				continue
			}
			for i, name := range vd.NameExprs {
				typ := "Int"
				if vd.Type != nil {
					typ = t.viperType(vd.Type)
					t.gnoType[string(name.Name)] = gnoTypeString(vd.Type)
				} else if i < len(vd.Values) {
					// `var x = e` with no written type: the type is e's.
					// Defaulting to Int declared a string as an integer and
					// then assigned a sequence to it.
					if vt := t.viperTypeAt(vd.Values[i]); vt != "" {
						typ = vt
					}
				}
				// Not t.types yet: declare compares what the name already
				// holds against this, and overwriting first would hide a
				// second block declaring the same name as another type.
				if !t.locals[string(name.Name)] {
					t.types[string(name.Name)] = typ
				}
				if i < len(vd.Values) {
					t.noteBoxAlias(&name, vd.Values[i])
					t.noteRefAlias(&name, vd.Values[i])
				} else {
					// Zero-initialized `var p *T` is a fresh binding: clear any
					// stale alias from an earlier sibling block sharing the name.
					delete(t.refAlias, string(name.Name))
					delete(t.refAliasGlobal, string(name.Name))
					delete(t.boxAlias, string(name.Name))
				}
				if i < len(vd.Values) {
					t.noteRealmTaint(string(name.Name), vd.Values[i])
				}
				if key, boxed := t.boxedStruct[string(name.Name)]; boxed {
					var init gnolang.Expr
					if i < len(vd.Values) {
						init = vd.Values[i]
					}
					t.defineBoxedStruct(&b, indent, string(name.Name), key, init, &pre, true)
					continue
				}
				if ba, ok := t.boxedArr[string(name.Name)]; ok && vd.Type != nil && isArrayType(t.ti.at(vd.Type.GetSpan())) ||
					ok && i < len(vd.Values) && isArrayType(t.ti.at(vd.Values[i].GetSpan())) {
					src := ""
					if i < len(vd.Values) {
						src = t.boxedArrValue(&b, vd.Values[i], &pre, indent)
					}
					t.defineBoxedArr(&b, indent, string(name.Name), ba, src, true)
					continue
				}
				if !t.allocCell(&b, indent, string(name.Name), name.GetSpan()) {
					t.declare(&b, indent, ident(string(name.Name)), typ)
				}
				// Where the zero value is written: a variable whose address
				// is taken lives in a cell, and writing the bare name would
				// assign something that was never declared. Mark t.writeAt so
				// a refAlias (`p := &g`) never redirects this declaration write
				// onto the aliased global location.
				var slot []string
				prevWrite := t.writeAt
				t.writeAt = &name
				target := t.expr(&name, &slot, indent)
				t.writeAt = prevWrite
				writeAll(&b, slot)
				var vdGo types.Type
				if vd.Type != nil {
					vdGo = t.ti.at(vd.Type.GetSpan())
				}
				if n := t.arrayLenOfExpr(vd.Type); n >= 0 && i >= len(vd.Values) {
					if arr, ok := nonNil(vdGo).(*types.Array); ok {
						if zero := t.arrayZero(arr, typ); zero != "" {
							fmt.Fprintf(&b, "%s%s := %s\n", indent, target, zero)
						} else {
							fmt.Fprintf(&b, "%sinhale |%s| == %d\n", indent, target, n)
						}
					} else {
						fmt.Fprintf(&b, "%sinhale |%s| == %d\n", indent, target, n)
					}
				}
				// A nil slice has length and capacity zero, and appending to
				// one is ordinary Gno, so it gets a header rather than an
				// arbitrary reference.
				if i >= len(vd.Values) && vd.Type != nil && isSliceType(vdGo) {
					fmt.Fprintf(&b, "%s%s := new(slice_arr, slice_off, slice_len, slice_cap)\n",
						indent, target)
					fmt.Fprintf(&b, "%s%s.slice_off := 0\n", indent, target)
					fmt.Fprintf(&b, "%s%s.slice_len := 0\n", indent, target)
					fmt.Fprintf(&b, "%s%s.slice_cap := 0\n", indent, target)
					if t.needsNilSlice {
						t.nilSliceHelper()
						fmt.Fprintf(&b, "%sinhale isNilSlice(%s)\n", indent, target)
					}
				}
				// A zero map is nil in Go; Viper leaves an uninitialized Ref
				// arbitrary unless we set it to null.
				if i >= len(vd.Values) && vd.Type != nil && isMapType(vdGo) {
					fmt.Fprintf(&b, "%s%s := null\n", indent, target)
				}
				// Go zeroes every declared variable; Viper leaves an
				// uninitialized local arbitrary (or carrying its prior value
				// across a goto back-edge).
				if !vd.Const && i >= len(vd.Values) && vd.Type != nil &&
					!isSliceType(vdGo) && !isMapType(vdGo) && t.arrayLenOfExpr(vd.Type) < 0 {
					if zero := t.zeroOfType(vdGo); zero != "" {
						fmt.Fprintf(&b, "%s%s := %s\n", indent, target, zero)
					} else if zero := zeroValue(typ); zero != "" {
						fmt.Fprintf(&b, "%s%s := %s\n", indent, target, zero)
					}
				}
				// A local constant is the value go/types gave its name: an
				// iota group repeats one expression, which is a different value per name.
				if lit, ok := t.localConst(vd, i, typ); ok {
					if lit == "" {
						t.errorf(vd.GetSpan(), "the local constant %s has no value this can name", name.Name)
						continue
					}
					fmt.Fprintf(&b, "%s%s := %s\n", indent, target, lit)
				} else if i < len(vd.Values) {
					value := t.expr(vd.Values[i], &pre, indent)
					if vd.Type != nil {
						value = t.boxTo(t.ti.at(vd.Type.GetSpan()), vd.Values[i], value)
					}
					writeAll(&b, pre)
					pre = nil
					fmt.Fprintf(&b, "%s%s := %s\n", indent, target, value)
				}
			}
		}

	case *gnolang.IncDecStmt:
		t.noteGlobalWriteTo(x.X)
		if t.refuseStarField([]gnolang.Expr{x.X}) {
			return ""
		}
		b.WriteString(t.writeChecks([]gnolang.Expr{x.X}, indent))
		// A map entry is updated in place: its key is fixed before the entry
		// is read, so a call in the key runs once, where the VM runs it.
		if ix, ok := x.X.(*gnolang.IndexExpr); ok && isMapType(t.ti.at(ix.X.GetSpan())) {
			b.WriteString(t.mapIncDec(x, ix, indent))
			break
		}
		if out, ok := t.incDecInPlace(x, indent); ok {
			b.WriteString(out)
			break
		}
		target := t.expr(x.X, &pre, indent)
		writeAll(&b, pre)
		op := "+"
		if x.Op == gnolang.DEC {
			op = "-"
		}
		if t.viperTypeAt(x.X) == "Flt" {
			// `y++` on a float: the domain's operator, not Viper's (a Perm).
			fn := floatOp(gnolang.ADD)
			if x.Op == gnolang.DEC {
				fn = floatOp(gnolang.SUB)
			}
			v := fmt.Sprintf("%s(%s, %s)", fn, target, t.floatConst("1"))
			if isFloat32Type(t.ti.at(x.X.GetSpan())) {
				v = "fRound32(" + v + ")"
			}
			fmt.Fprintf(&b, "%s%s := %s\n", indent, target, v)
		} else {
			word := gnolang.ADD
			if x.Op == gnolang.DEC {
				word = gnolang.SUB
			}
			var incPre []string
			val := t.intResult(x.X, word, target, "1", fmt.Sprintf("%s %s 1", target, op), &incPre, indent)
			writeAll(&b, incPre)
			fmt.Fprintf(&b, "%s%s := %s\n", indent, target, val)
		}

	case *gnolang.IfStmt:
		// `if x := f(); cond` -- the init runs before the test. Viper has no
		// block scope, so x is a local of the whole method; a second `if`
		// reusing the name assigns to it rather than shadowing it.
		if x.Init != nil {
			b.WriteString(t.stmt(x.Init, indent, fd))
		}
		cond := t.condition(x.Cond, &pre, indent)
		writeAll(&b, pre)
		pending := append([]string(nil), t.closeAfter...)
		beforeA, beforeG, beforeBox := cloneStrMap(t.refAlias), cloneSetMap(t.refAliasGlobal), cloneStrMap(t.boxAlias)
		beforeLocals := maps.Clone(t.locals)
		fmt.Fprintf(&b, "%sif (%s) {\n", indent, cond)
		b.WriteString(t.block(x.Then.Body, indent+"  ", fd, x.Then.GetSpan().End.Line))
		thenA, thenG, thenBox := t.refAlias, t.refAliasGlobal, t.boxAlias
		t.refAlias, t.refAliasGlobal, t.boxAlias = cloneStrMap(beforeA), cloneSetMap(beforeG), cloneStrMap(beforeBox)
		// An empty else can still carry a ghost statement above its brace;
		// dropping the arm would drop the author's assert (T269).
		if elseLine := x.Else.GetSpan().End.Line; len(x.Else.Body) > 0 || len(t.annotationsAbove(elseLine)) > 0 {
			fmt.Fprintf(&b, "%s} else {\n", indent)
			b.WriteString(t.block(x.Else.Body, indent+"  ", fd, elseLine))
		}
		fmt.Fprintf(&b, "%s}\n", indent)
		t.refAlias = intersectStrMap(thenA, t.refAlias)
		// A variable declared inside then/else is out of scope after the if:
		// never leak its refAlias into subsequent sibling blocks.
		for k := range t.refAlias {
			v := ident(k)
			if r, ok := t.rename[k]; ok {
				v = r
			}
			if !beforeLocals[v] && !beforeLocals[t.cellName(k)] && beforeA[k] == "" {
				delete(t.refAlias, k)
			}
		}
		t.refAliasGlobal = unionSetMap(thenG, t.refAliasGlobal)
		t.boxAlias = unionStrMap(thenBox, t.boxAlias)
		b.WriteString(t.reopenOnEveryPath(pending, indent))

	case *gnolang.ReturnStmt:
		// Inside a deferred body `return` ends that body, not the function:
		// the defers queued outside it still have to run.
		if t.deferEnd != "" {
			if len(x.Results) > 0 {
				t.errorf(x.GetSpan(), "a deferred closure that returns a value is unsupported: Go discards it")
				break
			}
			if len(t.loops) > 0 {
				t.noteLoopReturn(x.GetSpan())
			}
			fmt.Fprintf(&b, "%sgoto %s\n", indent, t.deferEnd)
			break
		}
		// A return inside a loop leaves it without running the post-loop
		// forget, so the function exit has to forget for it (T239 A).
		if len(t.loops) > 0 {
			t.noteLoopReturn(x.GetSpan())
			if t.lifting == 0 {
				fmt.Fprintf(&b, "%s%s := true\n", indent, t.opqFlag)
				t.opqFlagUsed = true
			}
		}
		// Viper has no return statement: assign the results and jump to the end.
		//
		// `return f()` forwarding several results is one expression standing
		// for all of them, so it becomes one multi-target call.
		if len(x.Results) == 1 && len(fd.Type.Results) > 1 {
			if call, ok := x.Results[0].(*gnolang.CallExpr); ok {
				name, args, ok := t.callTarget(call, &pre, indent)
				if ok {
					t.bankerCallAssert(name, args, call, &pre, indent)
					var sig *types.Signature
					if t.ti != nil {
						sig = t.ti.signatureAt(call.Func.GetSpan(), calleeName(call.Func))
					}
					targets := make([]string, len(fd.Type.Results))
					var boxUpdates []string
					var stagingTmps []string
					for i := range fd.Type.Results {
						dest := t.resultName(fd, i)
						needBox := false
						var retGo types.Type
						if t.ti != nil {
							if sig != nil && i < sig.Results().Len() {
								retGo = sig.Results().At(i).Type()
							} else if tup, ok := t.ti.at(call.GetSpan()).(*types.Tuple); ok && i < tup.Len() {
								retGo = tup.At(i).Type()
							}
							if retGo != nil {
								dstGo := t.ti.at(fd.Type.Results[i].Type.GetSpan())
								if t.viperType(fd.Type.Results[i].Type) == "Ref" {
									if t.viperOf(retGo) != "Ref" || (t.isNilRef(retGo) && dstGo != nil && types.IsInterface(dstGo)) {
										needBox = true
									}
								}
							}
						}
						if needBox {
							tmp := t.fresh(t.viperOf(retGo))
							t.declare(&b, indent, tmp, t.viperOf(retGo))
							t.noteLocal(tmp, retGo, nil)
							stagingTmps = append(stagingTmps, tmp)
							targets[i] = tmp
							boxed := tmp
							if t.viperOf(retGo) != "Ref" {
								boxed = t.box(tmp, retGo)
							} else {
								boxed = t.boxPtr(tmp, retGo)
							}
							boxUpdates = append(boxUpdates, fmt.Sprintf("%s%s := %s\n", indent, dest, boxed))
						} else {
							targets[i] = dest
						}
					}
					t.beforeCall(call, name, args, &pre, indent)
					writeAll(&b, pre)
					fmt.Fprintf(&b, "%s%s := %s(%s)\n", indent,
						strings.Join(targets, ", "), name, strings.Join(args, ", "))
					var post []string
					t.afterCall(call, name, targets, &post, indent)
					writeAll(&b, post)
					for _, u := range boxUpdates {
						b.WriteString(u)
					}
					for _, st := range stagingTmps {
						delete(t.locals, st)
						delete(t.localGo, st)
					}
					for i := range fd.Type.Results {
						if rname := string(fd.Type.Results[i].Name); rname != "" && rname != "_" {
							delete(t.refAlias, rname)
						}
						if cell := t.resultCell(fd, i); cell != "" {
							fmt.Fprintf(&b, "%s%s := %s\n", indent, cell, t.resultName(fd, i))
						} else if key, cell := t.resultStructCell(fd, i); key != "" {
							writes, ok := t.storeFields(x, "returning into addressed named struct result "+key, cell, key, t.resultName(fd, i), indent)
							if !ok {
								return ""
							}
							writeAll(&b, writes)
						}
					}
					t.flushReturnGhosts(&b, indent)
					if !t.isLastStmt(fd, x) {
						fmt.Fprintf(&b, "%sgoto ret_end\n", indent)
					}
					return b.String()
				}
			}
		}
		if t.refuseSharedReturn(x) {
			break
		}
		// Stage multi-value returns when a later return expression can read an
		// earlier named result (`return b, a`, pointer-aliased `*p` / `p.F`
		// on a boxed named result, or a call reading one), matching Go's
		// simultaneous return assignment.
		stageNamed := false
		if len(x.Results) > 1 && hasNamedResult(fd) {
			for i := 0; i < len(x.Results)-1 && !stageNamed; i++ {
				if i >= len(fd.Type.Results) {
					break
				}
				rname := string(fd.Type.Results[i].Name)
				if rname == "" || rname == "_" {
					continue
				}
				_, isBoxedArr := t.boxedArr[rname]
				boxed := t.boxed[rname] != "" || t.boxedStruct[rname] != "" || isBoxedArr
				if boxed {
					stageNamed = true
					break
				}
				for j := i + 1; j < len(x.Results); j++ {
					if t.exprUsesName(x.Results[j], rname) {
						stageNamed = true
						break
					}
				}
			}
		}
		stagedVals := make([]string, len(x.Results))
		for i, r := range x.Results {
			value := t.expr(r, &pre, indent)
			// A basic value returned where the result is an interface goes
			// through the same injective bridge a call argument does. A
			// named int that implements error -- cford32's
			// CorruptInputError -- is returned as one all over the corpus.
			if i < len(fd.Type.Results) {
				if lt := t.ti.at(fd.Type.Results[i].Type.GetSpan()); lt != nil {
					value = t.adaptType(r.GetSpan(), lt, t.ti.at(r.GetSpan()), value)
				}
			}
			if i < len(fd.Type.Results) && t.viperType(fd.Type.Results[i].Type) == "Ref" {
				if rt := t.ti.at(r.GetSpan()); rt != nil && t.viperOf(rt) != "Ref" {
					value = t.box(value, rt)
				} else if lt := t.ti.at(fd.Type.Results[i].Type.GetSpan()); t.isNilRef(rt) && lt != nil && types.IsInterface(lt) {
					value = t.boxPtr(value, rt)
				}
			}
			writeAll(&b, pre)
			pre = nil
			if stageNamed {
				vtyp := t.viperType(fd.Type.Results[i].Type)
				if vtyp == "" {
					vtyp = t.viperTypeAt(r)
				}
				if vtyp != "" && !isConstArg(value) {
					tmp := t.fresh(vtyp)
					fmt.Fprintf(&b, "%svar %s: %s\n%s%s := %s\n", indent, tmp, vtyp, indent, tmp, value)
					if typ, ok := t.refTemps[value]; ok && t.resultTemps != nil {
						t.resultTemps[value] = typ
						t.resultTemps[tmp] = typ
					}
					value = tmp
				}
				stagedVals[i] = value
				continue
			}
			if !t.writeResult(&b, indent, fd, i, value, x) {
				return ""
			}
			// The result is this temporary: the exit forget must cover it (T249).
			if typ, ok := t.refTemps[value]; ok && t.resultTemps != nil {
				t.resultTemps[value] = typ
			}
		}
		if stageNamed {
			for i, value := range stagedVals {
				if !t.writeResult(&b, indent, fd, i, value, x) {
					return ""
				}
				if typ, ok := t.refTemps[value]; ok && t.resultTemps != nil {
					t.resultTemps[value] = typ
				}
			}
		}
		// After the results are assigned, before the jump: a fold written
		// above the return has to follow every read the operands make, and
		// the assignments only write locals, so nothing is lost by waiting.
		t.flushReturnGhosts(&b, indent)
		if !t.isLastStmt(fd, x) {
			fmt.Fprintf(&b, "%sgoto ret_end\n", indent)
		}

	case *gnolang.ForStmt:
		return settleKept(t.forStmt(x, indent, fd))

	case *gnolang.RangeStmt:
		return settleKept(t.rangeStmt(x, indent, fd))

	case *gnolang.SwitchStmt:
		return t.switchStmt(x, indent, fd)

	case *gnolang.BranchStmt:
		if x.Label != "" {
			// `goto L` is Viper's own, as long as neither end sits inside
			// a loop -- Viper rejects a jump into one, and a jump out of
			// one would leave the loop's invariant unaccounted for.
			if x.Op == gnolang.GOTO && (t.nopanicOn() || t.methodDecreases) {
				// A backward goto is a loop with no decreases, and a jump
				// of any direction breaks the termination claim (T1).
				if t.nopanicOn() {
					t.nopanicRefuse(x.GetSpan(), "goto "+string(x.Label))
				} else {
					t.errorf(x.GetSpan(), "goto %s inside a function with decreases is unsupported: Viper does not check backward goto cycles for termination", string(x.Label))
				}
				break
			}
			if x.Op == gnolang.GOTO && t.labelsUsed[string(x.Label)] {
				fmt.Fprintf(&b, "%sgoto glbl_%s\n", indent, ident(string(x.Label)))
				break
			}
			t.errorf(x.GetSpan(), "a labelled %s is unsupported%s", branchWord(x.Op), t.whyNotLabelled(x))
			break
		}
		switch x.Op {
		case gnolang.BREAK:
			if f := t.frameFor(false); f != nil {
				f.brkUsed = true
				f.atBrk = append(f.atBrk, t.aliases())
				fmt.Fprintf(&b, "%sgoto %s\n", indent, f.brk)
			} else {
				t.errorf(x.GetSpan(), "break outside a loop or switch")
			}
		case gnolang.CONTINUE:
			if f := t.frameFor(true); f != nil {
				f.contUsed = true
				f.atCont = append(f.atCont, t.aliases())
				fmt.Fprintf(&b, "%sgoto %s\n", indent, f.cont)
			} else {
				t.errorf(x.GetSpan(), "continue outside a loop")
			}
		default:
			t.errorf(x.GetSpan(), "%s is unsupported inside a verified loop", branchWord(x.Op))
		}

	case *gnolang.DeferStmt:
		t.deferStmt(x, &b, indent)

	case *gnolang.ExprStmt:
		value := t.expr(x.X, &pre, indent)
		writeAll(&b, pre)
		if value != "" && !strings.HasPrefix(value, "tmp") {
			fmt.Fprintf(&b, "%s// %s\n", indent, value)
		}

	default:
		t.errorf(s.GetSpan(), "unsupported statement %T", s)
	}
	return b.String()
}

func isLoop(s gnolang.Stmt) bool {
	switch s.(type) {
	case *gnolang.ForStmt, *gnolang.RangeStmt:
		return true
	default:
		unlisted(s, kLoops) // no other statement has a body it repeats
	}
	return false
}

func branchWord(op gnolang.Word) string {
	switch op {
	case gnolang.BREAK:
		return "break"
	case gnolang.CONTINUE:
		return "continue"
	case gnolang.GOTO:
		return "goto"
	}
	return "fallthrough"
}

// forStmt translates Go's three for shapes onto Viper's single while: the
// init statement runs before the loop, the post statement at the end of the
// body, and `// @ invariant` lines become the loop's invariants.
func (t *translator) forStmt(x *gnolang.ForStmt, indent string, fd *gnolang.FuncDecl) string {
	var b strings.Builder
	spec := t.loopSpec
	t.loopSpec = nil
	hasAuthorSpec := len(spec) > 0
	t.pushLoop(t.loopSnapshot(x.GetSpan()))

	if x.Init != nil {
		b.WriteString(t.stmt(x.Init, indent, fd))
	}
	// Any local reassigned in the loop body or post cannot stay a must-alias
	// across loop iterations; keep may-aliases conservative.
	t.clearRefAliasesWrittenIn(x.Body, x.Post)
	beforeA, beforeG, beforeBox := cloneStrMap(t.refAlias), cloneSetMap(t.refAliasGlobal), cloneStrMap(t.boxAlias)
	// The condition and the post run inside the loop too, so an opaque call
	// there must see the quantified invariant before it can snapshot. The
	// invariants the translator adds itself count, not only the author's.
	envInv := append(t.envLoopInvariants(&b, indent), t.boxLoopInvariants(&b, indent)...)
	if !specHasPerm(spec) {
		if slExpr := t.ti.forCondLenSlice(x.Cond); slExpr != nil {
			typ := t.ti.at(slExpr.GetSpan())
			if isSliceType(typ) {
				if elem := t.sliceElem(typ); elem != "" {
					var slPre []string
					subj := t.expr(slExpr, &slPre, indent)
					if len(slPre) == 0 && !t.adtDestructor(subj) {
						envInv = append(envInv, t.sliceLoopInvariants(&b, indent, subj, elem, true)...)
					}
				}
			}
		}
	}
	spec = t.withGlobals(append(append(envInv, spec...), t.ownedLoopInvariants(x.Body, fd)...), fd)
	if autoInv := t.forAutoInvariants(&b, indent, x, !hasAuthorSpec, envInv); len(autoInv) > 0 {
		spec = append(spec, autoInv...)
	}
	// A snapshot forget inside ANY loop is unsupported, whatever permission
	// the function or the loop carries: the crash is not a spelling (T254).
	t.loopQuant++

	var pre []string
	cond := "true"
	if x.Cond != nil {
		cond = t.condition(x.Cond, &pre, indent+"  ")
	}
	// The condition's ranges hold where it was just tested: the body's top.
	ranges := t.takeRanges(&pre)

	// A call in the condition has to run on every turn, so the loop runs on
	// true and carries its test at the top of the body, leaving through the
	// same goto a break uses.
	inBody := len(pre) > 0
	head := cond
	if inBody {
		head = "true"
	}
	fmt.Fprintf(&b, "%swhile (%s)\n", indent, head)
	for _, inv := range spec {
		fmt.Fprintf(&b, "%s  %s\n", indent, inv)
	}
	fmt.Fprintf(&b, "%s{\n", indent)
	f := t.pushFrame(true)
	if inBody {
		writeAll(&b, pre)
		fmt.Fprintf(&b, "%s  if (!(%s)) { goto %s }\n", indent, cond, f.brk)
		f.brkUsed = true
	}
	writeAll(&b, ranges)
	b.WriteString(t.block(x.Body, indent+"  ", fd, x.GetSpan().End.Line))
	// continue still runs the post statement, so its label sits before one.
	if f.contUsed {
		fmt.Fprintf(&b, "%s  label %s\n", indent, f.cont)
		t.mergeJumps(f.atCont)
	}
	t.forLoopFreshCells(&b, x, indent+"  ")
	if x.Post != nil {
		b.WriteString(t.stmt(x.Post, indent+"  ", fd))
	}
	t.loopQuant--
	t.refAlias = intersectStrMap(beforeA, t.refAlias)
	t.refAliasGlobal = unionSetMap(beforeG, t.refAliasGlobal)
	t.boxAlias = unionStrMap(beforeBox, t.boxAlias)
	fmt.Fprintf(&b, "%s}\n", indent)
	if f.brkUsed {
		fmt.Fprintf(&b, "%slabel %s\n", indent, f.brk)
		t.mergeJumps(f.atBrk)
	}
	t.popLoop(&b, indent)
	t.popFrame()
	return b.String()
}

// forAutoInvariants infers sound, Viper-verified loop invariants for unannotated
// `for` loops:
//   - simple monotonic index counter (`for i := c; ...; i++` / `i += k` -> `0 <= i`
//     plus `i % k == 0` when c == 0 and step is constant k > 1;
//     `for i := c; ...; i--` / `i -= k` -> `i <= c`;
//     `for ; ...; i++` -> `0 <= i`) when the loop body never moves the counter in
//     the opposite direction and indexes with `i`;
//   - fixed-size value-array lengths (`|a| == N`) for local array variables
//     assigned inside the loop body, since a Go array's length never changes;
//   - local slice header & element ownership for fresh local slices mutated via
//     `s = append(s, ...)` inside the loop;
//   - string length bound `|s| <= MaxInt64` for loops that reslice a string `s = s[:len(s)-1]`.
func (t *translator) forAutoInvariants(b *strings.Builder, indent string, x *gnolang.ForStmt, noAuthorSpec bool, existing []string) []string {
	var inv []string
	var arrNames []string
	arrLen := map[string]int64{}
	var appendSlices []string
	appendSliceElem := map[string]string{}
	var shrinkStrs []string
	shrinkStrSeen := map[string]bool{}
	existingText := strings.Join(existing, "\n")

	for _, s := range x.Body {
		gnolang.Transcribe(s, func(_ []gnolang.Node, _ gnolang.TransField, _ int, cur gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
			if stage != gnolang.TRANS_ENTER {
				return cur, gnolang.TRANS_CONTINUE
			}
			if _, isLit := cur.(*gnolang.FuncLitExpr); isLit {
				return cur, gnolang.TRANS_SKIP
			}
			if as, ok := cur.(*gnolang.AssignStmt); ok {
				for idx, lhs := range as.Lhs {
					var name string
					switch l := lhs.(type) {
					case *gnolang.NameExpr:
						name = string(l.Name)
					case *gnolang.IndexExpr:
						if ne, ok := l.X.(*gnolang.NameExpr); ok {
							name = string(ne.Name)
						}
					default:
						unlisted(lhs, 0) // no invariant is offered for it, and each one offered is proved
					}
					if name == "" || name == "_" {
						continue
					}
					if _, boxed := t.boxed[name]; boxed {
						continue
					}
					if _, barr := t.boxedArr[name]; barr {
						continue
					}
					if _, isGlob := t.globals[name]; isGlob {
						continue
					}
					vn := ident(name)
					if r, ok := t.rename[name]; ok {
						vn = r
					}
					// Local slice appended via `s = append(s, ...)`
					if noAuthorSpec && as.Op == gnolang.ASSIGN && idx < len(as.Rhs) {
						if _, isName := lhs.(*gnolang.NameExpr); isName && t.types[vn] == "Ref" {
							if call, ok := as.Rhs[idx].(*gnolang.CallExpr); ok {
								if t.ti.builtin(call.Func) == "append" && len(call.Args) >= 1 {
									if a0, ok := call.Args[0].(*gnolang.NameExpr); ok && string(a0.Name) == name {
										if !strings.Contains(existingText, vn+".slice_arr") {
											for _, gt := range t.localGo[name] {
												if isSliceType(gt) {
													if elem := t.sliceElem(gt); elem != "" {
														if _, seen := appendSliceElem[vn]; !seen {
															appendSliceElem[vn] = elem
															appendSlices = append(appendSlices, vn)
														}
														break
													}
												}
											}
										}
									}
								}
							}
						}
						// String resliced in place: `f = f[:...]`
						if _, isName := lhs.(*gnolang.NameExpr); isName && t.types[vn] == "Seq[Int]" {
							if sl, ok := as.Rhs[idx].(*gnolang.SliceExpr); ok {
								if sx, ok := sl.X.(*gnolang.NameExpr); ok && string(sx.Name) == name {
									if !shrinkStrSeen[vn] {
										shrinkStrSeen[vn] = true
										shrinkStrs = append(shrinkStrs, vn)
									}
								}
							}
						}
					}
					if !strings.HasPrefix(t.types[vn], "Seq[") {
						continue
					}
					for _, gt := range t.localGo[name] {
						if arr, ok := nonNil(gt).Underlying().(*types.Array); ok {
							if _, seen := arrLen[vn]; !seen {
								arrLen[vn] = arr.Len()
								arrNames = append(arrNames, vn)
							}
							break
						}
					}
				}
			}
			return cur, gnolang.TRANS_CONTINUE
		})
	}
	sort.Strings(arrNames)
	for _, vn := range arrNames {
		inv = append(inv, fmt.Sprintf("invariant |%s| == %d", vn, arrLen[vn]))
	}
	sort.Strings(appendSlices)
	for _, vn := range appendSlices {
		inv = append(inv, t.sliceLoopInvariants(b, indent, vn, appendSliceElem[vn], true)...)
	}
	sort.Strings(shrinkStrs)
	for _, vn := range shrinkStrs {
		inv = append(inv, fmt.Sprintf("invariant |%s| <= 9223372036854775807", vn))
	}

	if !noAuthorSpec {
		return inv
	}

	// Determine candidate loop counter from x.Init (`i := c`) or x.Post (`i++`/`i += k`).
	var name string
	var initVal int64 = -1
	hasInit := false
	if as, ok := x.Init.(*gnolang.AssignStmt); ok && len(as.Lhs) == 1 && len(as.Rhs) == 1 {
		if ne, ok := as.Lhs[0].(*gnolang.NameExpr); ok && ne.Name != "" && ne.Name != "_" {
			if v, ok := nonNegIntLit(as.Rhs[0]); ok {
				name = string(ne.Name)
				initVal = v
				hasInit = true
			}
		}
	} else if x.Init == nil && x.Post != nil {
		if inc, ok := x.Post.(*gnolang.IncDecStmt); ok && inc.Op == gnolang.INC {
			if ne, ok := inc.X.(*gnolang.NameExpr); ok && ne.Name != "" && ne.Name != "_" {
				name = string(ne.Name)
			}
		}
	}
	if name == "" {
		return inv
	}
	if _, boxed := t.boxed[name]; boxed {
		return inv
	}
	if _, isGlob := t.globals[name]; isGlob {
		return inv
	}
	vn := ident(name)
	if r, ok := t.rename[name]; ok {
		vn = r
	}
	if t.types[vn] != "Int" {
		return inv
	}
	dir := 0      // 0=unset, +1=up, -1=down, 2=mixed/unknown
	step := int64(0) // constant positive step when every update is += k (0=unset, -1=varied)
	checkMut := func(n gnolang.Node) {
		if n == nil || dir == 2 {
			return
		}
		gnolang.Transcribe(n, func(_ []gnolang.Node, _ gnolang.TransField, _ int, cur gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
			if stage != gnolang.TRANS_ENTER || dir == 2 {
				return cur, gnolang.TRANS_CONTINUE
			}
			if _, isLit := cur.(*gnolang.FuncLitExpr); isLit {
				return cur, gnolang.TRANS_SKIP
			}
			switch s := cur.(type) {
			case *gnolang.IncDecStmt:
				if id, ok := s.X.(*gnolang.NameExpr); ok && string(id.Name) == name {
					d := 1
					if s.Op == gnolang.DEC {
						d = -1
					}
					if dir == 0 || dir == d {
						dir = d
					} else {
						dir = 2
					}
					if d == 1 {
						if step == 0 || step == 1 {
							step = 1
						} else {
							step = -1
						}
					}
				}
			case *gnolang.AssignStmt:
				for i, lhs := range s.Lhs {
					id, ok := lhs.(*gnolang.NameExpr)
					if !ok || string(id.Name) != name {
						continue
					}
					if s.Op == gnolang.ADD_ASSIGN && i < len(s.Rhs) {
						if k, ok := nonNegIntLit(s.Rhs[i]); ok && k >= 0 {
							if dir == 0 || dir == 1 {
								dir = 1
								if k > 0 {
									if step == 0 || step == k {
										step = k
									} else {
										step = -1
									}
								}
								continue
							}
						}
					}
					if s.Op == gnolang.SUB_ASSIGN && i < len(s.Rhs) {
						if k, ok := nonNegIntLit(s.Rhs[i]); ok && k >= 0 {
							if dir == 0 || dir == -1 {
								dir = -1
								continue
							}
						}
					}
					dir = 2
				}
			default:
				unlisted(cur, 0) // a counter moved unseen gets an invariant that fails its proof
			}
			return cur, gnolang.TRANS_CONTINUE
		})
	}
	checkMut(x.Post)
	for _, s := range x.Body {
		checkMut(s)
	}
	if dir == 1 && loopIndexesVar(x, name) {
		if hasInit && initVal == 0 && step > 1 {
			inv = append(inv, fmt.Sprintf("invariant 0 <= %s && %s %% %d == 0", vn, vn, step))
		} else {
			inv = append(inv, fmt.Sprintf("invariant 0 <= %s", vn))
		}
	} else if dir == -1 && hasInit && loopIndexesVar(x, name) {
		inv = append(inv, fmt.Sprintf("invariant %s <= %d", vn, initVal))
	}
	return inv
}

func nonNegIntLit(e gnolang.Expr) (int64, bool) {
	lit, ok := e.(*gnolang.BasicLitExpr)
	if !ok || lit.Kind != gnolang.INT {
		return 0, false
	}
	v, err := strconv.ParseInt(lit.Value, 0, 64)
	if err != nil || v < 0 {
		return 0, false
	}
	return v, true
}

func loopIndexesVar(x *gnolang.ForStmt, name string) bool {
	found := false
	check := func(n gnolang.Node) {
		if n == nil || found {
			return
		}
		gnolang.Transcribe(n, func(_ []gnolang.Node, _ gnolang.TransField, _ int, cur gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
			if stage != gnolang.TRANS_ENTER || found {
				return cur, gnolang.TRANS_CONTINUE
			}
			if _, isLit := cur.(*gnolang.FuncLitExpr); isLit {
				return cur, gnolang.TRANS_SKIP
			}
			if ix, ok := cur.(*gnolang.IndexExpr); ok {
				if usesVar(ix.Index, name) {
					found = true
				}
			}
			return cur, gnolang.TRANS_CONTINUE
		})
	}
	check(x.Cond)
	for _, s := range x.Body {
		check(s)
	}
	return found
}

func usesVar(e gnolang.Expr, name string) bool {
	if e == nil {
		return false
	}
	found := false
	gnolang.Transcribe(e, func(_ []gnolang.Node, _ gnolang.TransField, _ int, cur gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
		if stage == gnolang.TRANS_ENTER {
			if id, ok := cur.(*gnolang.NameExpr); ok && string(id.Name) == name {
				found = true
			}
		}
		return cur, gnolang.TRANS_CONTINUE
	})
	return found
}

// settleKept decides a loop's kept-value invariants: a body that lends the
// envs gets them back unknown, so the clauses go; otherwise they stay.
func settleKept(loop string) string {
	if !strings.Contains(loop, keptMark) {
		return loop
	}
	lends := strings.Contains(loop[strings.LastIndex(loop, keptMark):], "@@lend ")
	var out []string
	for _, l := range strings.Split(loop, "\n") {
		if i := strings.Index(l, keptMark); i >= 0 {
			if lends {
				continue
			}
			l = l[:i] + l[i+len(keptMark):]
		}
		out = append(out, l)
	}
	return strings.Join(out, "\n")
}

const keptMark = "@@kept "

// withGlobals leads a loop's invariants with the method's globals
// clause: the author's may read a global, so it must be framed first.
func (t *translator) withGlobals(spec []string, fd *gnolang.FuncDecl) []string {
	if g := t.globalLoopInvariant(fd); g != "" {
		return append([]string{g}, spec...)
	}
	return spec
}

// rangeStmt desugars `for i, v := range s` over a slice or an array into an
// index loop. Ranging over a map, a string or an integer is rejected: the
// order of a map range is not something a proof can rely on.
func (t *translator) rangeStmt(x *gnolang.RangeStmt, indent string, fd *gnolang.FuncDecl) string {
	var b strings.Builder
	spec := t.loopSpec
	t.loopSpec = nil

	if x.IsArrayPtr {
		t.errorf(x.GetSpan(), "ranging over an array pointer is unsupported")
		return ""
	}
	if t.refusePersistRange(x) {
		return ""
	}
	// The range value is a copy of the element, which must not share it.
	if v, ok := x.Value.(*gnolang.NameExpr); ok && v.Name != "_" {
		var elem types.Type
		switch c := nonNil(t.ti.at(x.X.GetSpan())).(type) {
		case *types.Slice:
			elem = c.Elem()
		case *types.Array:
			elem = c.Elem()
		case *types.Map:
			elem = c.Elem()
		}
		if elem != nil && t.refuseShared(x.Value.GetSpan(), elem) {
			return ""
		}
	}
	if isMapType(t.ti.at(x.X.GetSpan())) {
		if t.floatMapKey(t.ti.at(x.X.GetSpan()), x.GetSpan()) {
			return ""
		}
		if t.nopanicOn() {
			if what := t.nopanicMapKey(t.ti.at(x.X.GetSpan())); what != "" {
				t.nopanicRefuse(x.GetSpan(), what)
				return ""
			}
		}
		if x.Op == gnolang.ASSIGN && (hasRangeTarget(x.Key) || hasRangeTarget(x.Value)) {
			t.errorf(x.GetSpan(), "ranging over a map with = is unsupported: the key and value would be loop-local copies")
			return ""
		}
		return t.rangeMap(x, indent, fd, spec)
	}

	snap := t.loopSnapshot(x.GetSpan())
	var pre []string
	subject := t.expr(x.X, &pre, indent)
	t.clearRefAliasesWrittenIn(x.Body, x.Key, x.Value)
	beforeA, beforeG, beforeBox := cloneStrMap(t.refAlias), cloneSetMap(t.refAliasGlobal), cloneStrMap(t.boxAlias)
	subjectPath := subject
	typ := t.ti.at(x.X.GetSpan())
	// Go ranges over a copy of an array: a boxed local array or a sliced
	// heapArray struct field is snapshotted once as a Seq[T] via view.
	boxedArr := false
	if _, _, boxed := t.arrBox(x.X); boxed {
		boxedArr = true
		snap := t.fresh(t.viperOf(typ))
		pre = append(pre, fmt.Sprintf("%svar %s: %s", indent, snap, t.viperOf(typ)), fmt.Sprintf("%s%s := %s", indent, snap, subject))
		subject = snap
	} else if _, heap := t.heapArrayOf(x.X); heap {
		if ba, ok := t.boxArrShape(typ); ok {
			boxedArr = true
			snap := t.fresh(t.viperOf(typ))
			pre = append(pre, fmt.Sprintf("%svar %s: %s", indent, snap, t.viperOf(typ)), fmt.Sprintf("%s%s := %s", indent, snap, t.arrView(subject, ba)))
			subject = snap
		}
	}
	isArray := isArrayType(typ)
	// Go hands the body a code point and an index into the BYTES, and a
	// string is its bytes here, so the values can be walked and the index
	// cannot. A loop that ignores the index is the common one and is the
	// one supported.
	isStr := isStringy(typ)
	if isStr && usesRangeKey(x) {
		t.errorf(x.GetSpan(), "ranging over a string with its index is unsupported: the index counts bytes and the value is a code point")
		return ""
	}
	elem := t.sliceElem(typ)
	if !isArray && !isStr && elem == "" {
		t.errorf(x.GetSpan(), "ranging over %s", describeRange(typ))
		return ""
	}
	// Go evaluates the range subject once, so a body that rebinds it cannot
	// change the walk. Bind it to a temp and use that in the test, the element
	// read and the invariants (C7-6). A slice header is immutable, so a copy of
	// its reference snapshots the length too.
	carried := map[string]string{}
	if len(spec) == 0 {
		carried = t.loopCarriedSlices(x.Body)
	}
	// The body appends to the subject itself: Go snapshots the slice header
	// (backing array + len) at loop entry. Reading elements from live `s`
	// remains equivalent to reading the entry snapshot ONLY when the loop body
	// performs pure append-only updates to `s` (no element/pointer/field writes,
	// no non-append calls, and no non-append rebinding of `s`). Otherwise refuse.
	carriedSubj := false
	if _, ok := carried[subjectPath]; ok && !boxedArr {
		if x.Value != nil && t.carriedRangeUnsafe(x.Body, subjectPath) {
			t.errorf(x.GetSpan(), "ranging over slice %s whose elements are read while the loop body appends to it and mutates memory is unsupported: Go snapshots the slice header at loop entry", subjectPath)
			return ""
		}
		carriedSubj = true
	}
	frozenLen := ""
	if !boxedArr {
		if carriedSubj {
			frozenLen = t.fresh("Int")
			pre = append(pre,
				fmt.Sprintf("%svar %s: Int", indent, frozenLen),
				fmt.Sprintf("%s%s := %s.slice_len", indent, frozenLen, subjectPath))
		} else if vt := t.viperTypeAt(x.X); vt != "" {
			subj := t.fresh(vt)
			pre = append(pre,
				fmt.Sprintf("%svar %s: %s", indent, subj, vt),
				fmt.Sprintf("%s%s := %s", indent, subj, subject))
			subject = subj
			// The temp holds no permission of its own, so read its length once
			// while the author's frame still covers the reference.
			if !isArray && !isStr {
				frozenLen = t.fresh("Int")
				pre = append(pre,
					fmt.Sprintf("%svar %s: Int", indent, frozenLen),
					fmt.Sprintf("%s%s := %s.slice_len", indent, frozenLen, subject))
			}
		}
	}
	writeAll(&b, pre)

	// Two range loops in one method would collide on a fixed name, and a
	// named key may already be declared, so neither is assumed free.
	index := ""
	// `for k, v = range xs` writes variables that outlive the loop: the
	// counter is fresh, and k and v are assigned through their rename or cell.
	assignForm := x.Op == gnolang.ASSIGN
	var assignKey, assignVal gnolang.Expr
	var mutatedKey string
	if assignForm {
		for _, e := range []gnolang.Expr{x.Key, x.Value} {
			if e == nil {
				continue
			}
			if n, ok := e.(*gnolang.NameExpr); !ok {
				t.errorf(e.GetSpan(), "ranging with = into a target that is not a variable is unsupported")
				return ""
			} else if _, boxed := t.boxedStruct[string(n.Name)]; boxed {
				t.errorf(e.GetSpan(), "ranging with = into the addressed struct %s is unsupported", n.Name)
				return ""
			}
		}
		if n, ok := x.Key.(*gnolang.NameExpr); ok && n.Name != "_" {
			assignKey = x.Key
		}
		if n, ok := x.Value.(*gnolang.NameExpr); ok && n.Name != "_" {
			assignVal = x.Value
		}
	} else if x.Key != nil {
		if name, ok := x.Key.(*gnolang.NameExpr); ok && name.Name != "_" {
			kname := string(name.Name)
			// If the loop body mutates or takes the address of the range index
			// variable, keep a separate hidden counter so `i = 100` cannot
			// corrupt iteration count (Go binds a fresh `i` each turn).
			// One the layer below made is no name to state a promise with.
			if !t.keyCounts(x) {
				mutatedKey = kname
			} else {
				index = ident(kname)
			}
		}
	}
	declareIndex := true
	if index == "" {
		// An unnamed key is still nameable in a specification, so the first
		// one in a function keeps the documented name and later ones are
		// numbered rather than colliding with it or any user-declared name.
		index = "i_range"
		for n := 2; t.locals[index] || funcDeclaresName(fd, index); n++ {
			index = fmt.Sprintf("i_range%d", n)
		}
	} else if t.locals[index] {
		declareIndex = false
	}
	t.locals[index] = true
	t.types[index] = "Int"
	frame := subject
	if carriedSubj {
		frame = subjectPath
	}
	length := fmt.Sprintf("%s.slice_len", subject)
	if frozenLen != "" {
		length = frozenLen
	}
	element := fmt.Sprintf("aloc(%s.slice_arr, %s.slice_off + %s).%s", frame, frame, index, elem)
	if isArray {
		length = fmt.Sprintf("|%s|", subject)
		element = fmt.Sprintf("%s[%s]", subject, index)
	}
	if isStr {
		length = fmt.Sprintf("|runesOf(%s)|", subject)
		element = fmt.Sprintf("runesOf(%s)[%s]", subject, index)
		// A string fits in memory; its runes are no more than its bytes.
		fmt.Fprintf(&b, "%sinhale |%s| <= 9223372036854775807\n", indent, subject)
	}

	// The VM bounds a slice's length; the body's top needs it too, where a
	// counter that tracks the index is proved not to wrap.
	var lenTop []string
	if !isArray && !isStr {
		var lenPre []string
		t.lenRange(length, true, &lenPre, indent)
		writeAll(&b, lenPre)
		t.lenRange(length, true, &lenTop, indent+"  ")
	}

	if declareIndex {
		fmt.Fprintf(&b, "%svar %s: Int\n", indent, index)
	}
	if mutatedKey != "" && t.boxed[mutatedKey] == "" {
		t.declare(&b, indent, ident(mutatedKey), "Int")
	}
	fmt.Fprintf(&b, "%s%s := 0\n", indent, index)
	envInv := append(t.envLoopInvariants(&b, indent), t.boxLoopInvariants(&b, indent)...)
	// The loop permission quantifies over aloc(<subject>.slice_arr, q), so it
	// is emitted only when that subject is a simple path (see triggerSafe).
	if !isArray && !isStr && !t.adtDestructor(frame) && !specHasPerm(spec) {
		// Auto-carry the ranged slice's header, bounds, and elements when the
		// loop has no user invariants or only value invariants (no acc/perm
		// clauses). An author-written permission invariant already names the
		// header and element shares it wants (a for each clause grants 1/4,
		// ownsAll a whole), and guessing a second share alongside it over-claims.
		carryElem := false
		if v, ok := x.Value.(*gnolang.NameExpr); ok && v.Name != "_" {
			carryElem = true
		} else if nx, ok := x.X.(*gnolang.NameExpr); ok && bodyIndexesName(x.Body, string(nx.Name)) {
			carryElem = true
		}
		envInv = append(envInv, t.sliceLoopInvariants(&b, indent, frame, elem, carryElem)...)
		if frozenLen != "" && !carriedSubj {
			// The temp's header is immutable: tie the frozen length to it so
			// the guard bounds the element read.
			envInv = append(envInv, fmt.Sprintf("invariant %s == %s.slice_len", frozenLen, frame))
		}
	}
	if carriedSubj {
		// The guard counts the frozen length, so the live slice must still
		// reach the index the element read uses.
		envInv = append(envInv, fmt.Sprintf("invariant %s < %s ==> %s < %s.slice_len", index, frozenLen, index, frame))
	}
	// A body-local slice reassigned through append shares its backing array
	// across turns; carry it like the subject so append's precondition (header
	// + elements) holds on every turn. Only unannotated loops, and only locals
	// declared before the loop (a body-declared one is fresh each turn).
	if len(spec) == 0 {
		owners := t.fullOwnedSlices(fd)
		subj, subjOK := x.X.(*gnolang.NameExpr)
		for _, loc := range sortedKeys(carried) {
			if loc == frame || loc == index {
				continue
			}
			// A caller cannot grant full permission to one slice twice, so two
			// parameters the contract fully owns cannot name the same header:
			// their element ranges are disjoint, and the carried invariant needs
			// that to hold on entry. Say so out loud, as a premise.
			if subjOK && owners[string(subj.Name)] != "" {
				for _, gno := range sortedKeys(owners) {
					if gno == string(subj.Name) || t.viperName(gno) != loc {
						continue
					}
					// The parameter values, not the loop's locals: reassigning a
					// local before the loop could make the locals equal.
					fmt.Fprintf(&b, "%sinhale %s != %s\n", indent, ident(string(subj.Name)), ident(gno))
					a, w := string(subj.Name), gnoDisplayName(fd)
					t.dropPremise("separation: "+a+" != "+gno+" assumed by "+w+" (grants on", "separation: "+gno+" != "+a+" assumed by "+w+" (grants on")
					t.noteApart(w, fmt.Sprintf(
						"%s != %s assumed by %s (%s && %s, and a caller cannot grant full permission to one slice twice)",
						a, gno, w, owners[a], owners[gno]))
					break
				}
			}
			envInv = append(envInv, t.sliceLoopInvariants(&b, indent, loc, carried[loc], true)...)
			if t.stampMode() != "" && !noStamps {
				t.declareRlm()
				envInv = append(envInv, fmt.Sprintf("invariant (%s.slice_len < %s.slice_cap) ==> rlm(%s) == %s", loc, loc, loc, t.ctxExpr()))
			}
		}
	}
	t.pushLoop(snap)
	fmt.Fprintf(&b, "%swhile (%s < %s)\n", indent, index, length)
	spec = t.withGlobals(append(append(envInv, spec...), t.ownedLoopInvariants(x.Body, fd)...), fd)
	// The auto slice invariant may carry a quantified permission, but the
	// rule counts every loop: see forStmt (T254).
	t.loopQuant++
	for _, inv := range spec {
		fmt.Fprintf(&b, "%s  %s\n", indent, inv)
	}
	// A range loop carries its own measure: the length minus the index (F10).
	if t.nopanicOn() {
		fmt.Fprintf(&b, "%s  decreases %s - %s\n", indent, length, index)
	}
	// The index belongs to the desugaring, not to the author, so its bound
	// is stated here: indexing a sequence needs it and nobody else will say
	// it. After the author's, which may be what frames the subject.
	fmt.Fprintf(&b, "%s  invariant 0 <= %s\n", indent, index)
	// When the author supplied a permission invariant naming the range subject
	// (e.g. readsAll(rs.Roles, 1/4)), tie the compiler-generated snapshot temp
	// and frozen length back to that subject if the body does not reassign it.
	// Without this, Viper cannot connect tmpN.slice_arr to rs.Roles.slice_arr
	// inside the loop body because the author cannot name tmpN.
	if !isArray && !isStr && !carriedSubj && specHasPerm(spec) && subjectPath != "" && subject != subjectPath && !t.adtDestructor(subjectPath) && !bodyReassignsPath(x.Body, x.X) {
		hasSubj, hasLen := false, false
		for _, inv := range spec {
			if strings.Contains(inv, subjectPath) {
				hasSubj = true
			}
			if strings.Contains(inv, subjectPath+".slice_len") {
				hasLen = true
			}
		}
		if hasSubj {
			fmt.Fprintf(&b, "%s  invariant %s == %s\n", indent, subject, subjectPath)
			if frozenLen != "" && hasLen {
				fmt.Fprintf(&b, "%s  invariant %s == %s.slice_len\n", indent, frozenLen, subject)
			}
		}
	}
	fmt.Fprintf(&b, "%s{\n", indent)

	if mutatedKey != "" {
		if t.boxed[mutatedKey] != "" {
			t.boxCopy(&b, indent+"  ", mutatedKey, index)
		} else {
			fmt.Fprintf(&b, "%s  %s := %s\n", indent, ident(mutatedKey), index)
		}
	}
	valType := types.Type(types.Typ[types.Rune])
	switch u := nonNil(typ).(type) {
	case *types.Array:
		valType = u.Elem()
	case *types.Slice:
		valType = u.Elem()
	}
	for _, w := range []struct {
		target gnolang.Expr
		typ    types.Type
		value  string
	}{{assignKey, types.Typ[types.Int], index}, {assignVal, valType, element}} {
		if w.target == nil {
			continue
		}
		targetExpr := w.target
		if t.refuseNonLocationTarget(targetExpr, "a range assignment") {
			t.loopQuant--
			return ""
		}
		t.noteGlobalWriteTo(targetExpr)
		var wpre []string
		lhs, ok := t.assignTarget(targetExpr, &wpre, indent+"  ")
		if !ok {
			t.loopQuant--
			return ""
		}
		writeAll(&b, wpre)
		fmt.Fprintf(&b, "%s  %s := %s\n", indent, lhs, t.boxAs(targetExpr, w.typ, w.value))
	}
	// the loop variable is a copy, as it is in Go
	if x.Value != nil && !assignForm {
		if name, ok := x.Value.(*gnolang.NameExpr); ok && name.Name != "_" {
			if t.refuseCallbackAssign(name) {
				t.loopQuant--
				return ""
			}
			vtype := "Int"
			var elemGo types.Type
			if arr, ok := typ.Underlying().(*types.Array); ok {
				elemGo = arr.Elem()
				vtype = t.viperOf(elemGo)
			} else if sl, ok := typ.Underlying().(*types.Slice); ok {
				elemGo = sl.Elem()
				vtype = t.viperOf(elemGo)
			} else if isStr {
				elemGo = types.Typ[types.Rune]
			}
			// Through ident, like every other name: a loop variable
			// called `elem` or `set` is a Viper keyword, and declaring it
			// raw while the body reads the renamed one leaves the body
			// referring to something that was never declared.
			v := ident(string(name.Name))
			t.locals[v], t.types[v] = true, vtype
			if elemGo != nil {
				t.noteLocal(string(name.Name), elemGo, nil)
			}
			fmt.Fprintf(&b, "%s  var %s: %s\n", indent, v, vtype)
			fmt.Fprintf(&b, "%s  %s := %s\n", indent, v, element)
			// A slice's array element is a sequence the type sizes.
			if sl, ok := typ.Underlying().(*types.Slice); ok {
				if arr, ok := sl.Elem().Underlying().(*types.Array); ok {
					fmt.Fprintf(&b, "%s  inhale |%s| == %d\n", indent, v, arr.Len())
				}
			}
			t.boxCopy(&b, indent+"  ", string(name.Name), v)
		}
	}
	writeAll(&b, lenTop)
	f := t.pushFrame(true)
	b.WriteString(t.block(x.Body, indent+"  ", fd, x.GetSpan().End.Line))
	if f.contUsed {
		fmt.Fprintf(&b, "%s  label %s\n", indent, f.cont)
		t.mergeJumps(f.atCont)
	}
	fmt.Fprintf(&b, "%s  %s := %s + 1\n", indent, index, index)
	fmt.Fprintf(&b, "%s}\n", indent)
	t.loopQuant--
	t.refAlias = intersectStrMap(beforeA, t.refAlias)
	t.refAliasGlobal = unionSetMap(beforeG, t.refAliasGlobal)
	t.boxAlias = unionStrMap(beforeBox, t.boxAlias)
	if f.brkUsed {
		fmt.Fprintf(&b, "%slabel %s\n", indent, f.brk)
		t.mergeJumps(f.atBrk)
	}
	t.popLoop(&b, indent)
	t.popFrame()
	return b.String()
}

// usesName reports whether e is a named, non-blank variable.
func usesName(e gnolang.Expr) bool {
	n, ok := e.(*gnolang.NameExpr)
	return ok && n != nil && n.Name != "_"
}

// hasRangeTarget reports whether a range LHS expression assigns to any
// non-blank target (variable, field selector, index, or dereference).
func hasRangeTarget(e gnolang.Expr) bool {
	if e == nil {
		return false
	}
	if n, ok := e.(*gnolang.NameExpr); ok && n.Name == "_" {
		return false
	}
	return true
}

// funcDeclaresName reports whether fd declares any parameter, result, local,
// or type-switch variable with Gno name target, so synthetic loop counters
// (`i_range`) never collide with user bindings.
func funcDeclaresName(fd *gnolang.FuncDecl, target string) bool {
	if fd == nil {
		return false
	}
	for _, f := range fd.Type.Params {
		if string(f.Name) == target {
			return true
		}
	}
	for _, f := range fd.Type.Results {
		if string(f.Name) == target {
			return true
		}
	}
	if fd.Recv.Name != "" && string(fd.Recv.Name) == target {
		return true
	}
	found := false
	gnolang.Transcribe(&gnolang.BlockStmt{Body: fd.Body}, func(_ []gnolang.Node, _ gnolang.TransField, _ int, n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
		if found || stage != gnolang.TRANS_ENTER {
			return n, gnolang.TRANS_CONTINUE
		}
		switch x := n.(type) {
		case *gnolang.SwitchStmt:
			if x.IsTypeSwitch && string(x.VarName) == target {
				found = true
			}
		case *gnolang.ValueDecl:
			for _, nm := range x.NameExprs {
				if string(nm.Name) == target {
					found = true
				}
			}
		case *gnolang.AssignStmt:
			if x.Op == gnolang.DEFINE {
				for _, l := range x.Lhs {
					if nm, ok := l.(*gnolang.NameExpr); ok && string(nm.Name) == target {
						found = true
					}
				}
			}
		case *gnolang.RangeStmt:
			if x.Op == gnolang.DEFINE {
				for _, e := range []gnolang.Expr{x.Key, x.Value} {
					if nm, ok := e.(*gnolang.NameExpr); ok && string(nm.Name) == target {
						found = true
					}
				}
			}
		case *gnolang.FuncLitExpr:
			for _, f := range slices.Concat(x.Type.Params, x.Type.Results) {
				found = found || string(f.Name) == target
			}
		default:
			unlisted(n, kBinds) // only a new name can clash
		}
		return n, gnolang.TRANS_CONTINUE
	})
	return found
}

// forCondLenSlice returns the slice expression `s` when cond has the shape
// `i < len(s)` (or `i <= len(s)-1`), so indexed slice loops can auto-carry
// slice framing on value-only invariants just like range loops.
func (ti *typeIndex) forCondLenSlice(cond gnolang.Expr) gnolang.Expr {
	bin, ok := cond.(*gnolang.BinaryExpr)
	if !ok || bin.Op != gnolang.LSS {
		return nil
	}
	call, ok := bin.Right.(*gnolang.CallExpr)
	if !ok || len(call.Args) != 1 {
		return nil
	}
	if ti.builtin(call.Func) != "len" {
		return nil
	}
	return call.Args[0]
}

// specHasPerm reports whether any translated loop invariant mentions a Viper
// permission expression (`acc(` or `perm(`), meaning the author is managing
// loop permissions explicitly.
func specHasPerm(spec []string) bool {
	for _, s := range spec {
		if strings.Contains(s, "acc(") || strings.Contains(s, "perm(") {
			return true
		}
	}
	return false
}

// triggerSafe reports whether an emitted subject may name the base of the loop
// permission's trigger aloc(<subject>.slice_arr, q). A local/field chain and a
// nullary accessor (glob_g()) are; a map read, nested aloc or call is not.
func (t *translator) triggerSafe(subject string) bool {
	if subject == "" || t.adtDestructor(subject) {
		return false
	}
	if i := strings.Index(subject, "()"); i >= 0 {
		if !isIdent(subject[:i]) || strings.Count(subject, "()") != 1 {
			return false
		}
		subject = subject[:i] + subject[i+2:]
	}
	return isPath(subject)
}

// isIdent reports whether s is one Viper identifier.
func isIdent(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_') {
			return false
		}
	}
	return true
}

// isPath reports whether s is a dot-separated chain of identifiers.
func isPath(s string) bool {
	if s == "" || s[0] == '.' || s[len(s)-1] == '.' {
		return false
	}
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '_':
		case c == '.':
			if s[i-1] == '.' {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// rangeMap walks a map. Go leaves the order unspecified, so the keys come
// from the uninterpreted enum: whatever the proof establishes has to hold
// for any order, which is the promise Go makes. The enumeration is taken
// once at entry, so a body that changes the map is refused rather than
// walked against a list that no longer describes it.
func (t *translator) rangeMap(x *gnolang.RangeStmt, indent string, fd *gnolang.FuncDecl, spec []string) string {
	var b strings.Builder
	snap := t.loopSnapshot(x.GetSpan())
	var pre []string
	typ := t.ti.at(x.X.GetSpan())
	field := t.mapField(typ)
	if field == "" {
		t.errorf(x.GetSpan(), "a map with this key or value type is unsupported")
		return ""
	}
	if t.writesTo(x.Body, x.X) {
		t.errorf(x.GetSpan(), "changing a map while ranging over it is unsupported: the keys are listed once, at entry")
		return ""
	}
	if by := t.mayDropKey(x, typ); by != "" {
		t.errorf(x.GetSpan(), "unsupported: changing a map while ranging over it: %s may delete a key and put it back, and the VM then visits it again; delete after the loop", by)
		return ""
	}
	if bodyReassignsPath(x.Body, x.X) {
		t.errorf(x.GetSpan(), "unsupported: %s gets a new value inside the loop that ranges over it, and the VM keeps walking the old map: range over a copy of the variable (old := %[1]s)", namePath(x.X))
		return ""
	}
	m := t.expr(x.X, &pre, indent)
	// Go evaluates the range subject once at loop entry; snapshot non-local
	// map expressions (e.g. `c.N.M`) so an indirect rebind in the body cannot
	// redirect the map reference mid-loop.
	if !isIdent(m) {
		mSnap := t.fresh("Ref")
		pre = append(pre, fmt.Sprintf("%svar %s: Ref", indent, mSnap), fmt.Sprintf("%s%s := %s", indent, mSnap, m))
		m = mSnap
	}
	t.clearRefAliasesWrittenIn(x.Body, x.Key, x.Value)
	beforeA, beforeG, beforeBox := cloneStrMap(t.refAlias), cloneSetMap(t.refAliasGlobal), cloneStrMap(t.boxAlias)
	mt := typ.Underlying().(*types.Map)
	ktype, vtype := t.viperOf(mt.Key()), t.viperOf(mt.Elem())
	writeAll(&b, pre)

	keys, i := t.fresh("Seq["+ktype+"]"), t.fresh("Int")
	walk := keys + "_walk" // never set: any order
	fmt.Fprintf(&b, "%svar %s: Int\n%svar %s: Seq[%s]\n", indent, walk, indent, keys, ktype)
	writeAll(&b, t.another(walk, "Int", indent)) // a key put back comes last the next time
	fmt.Fprintf(&b, "%s%s := enum(%s.%s, %s)\n", indent, keys, m, field, walk)
	fmt.Fprintf(&b, "%svar %s: Int\n%s%s := 0\n", indent, i, indent, i)
	envInv := t.envLoopInvariants(&b, indent)
	t.pushLoop(snap)
	fmt.Fprintf(&b, "%swhile (%s < |%s|)\n", indent, i, keys)
	spec = t.withGlobals(append(envInv, spec...), fd)
	// A map loop is a loop like any other: the rule counts it (T254).
	t.loopQuant++
	// The author's clauses lead, because what the desugaring states about
	// the map can only be read once the author has granted permission to
	// it -- an invariant has to be framed by the ones before it.
	for _, inv := range spec {
		fmt.Fprintf(&b, "%s  %s\n", indent, inv)
	}
	fmt.Fprintf(&b, "%s  invariant 0 <= %s\n", indent, i)
	fmt.Fprintf(&b, "%s  invariant %s == enum(%s.%s, %s)\n", indent, keys, m, field, walk)
	fmt.Fprintf(&b, "%s{\n", indent)

	// The key and the value are copies, as they are in Go.
	assignForm := x.Op == gnolang.ASSIGN
	if assignForm {
		for _, e := range []gnolang.Expr{x.Key, x.Value} {
			if e == nil {
				continue
			}
			if n, ok := e.(*gnolang.NameExpr); ok && n.Name == "_" {
				continue
			}
			if t.refuseNonLocationTarget(e, "a map range assignment") {
				t.loopQuant--
				return ""
			}
		}
	}
	key := ""
	if x.Key != nil {
		if name, ok := x.Key.(*gnolang.NameExpr); ok && name.Name == "_" {
			// blank key
		} else if assignForm {
			t.noteGlobalWriteTo(x.Key)
			var wpre []string
			lhs, ok := t.assignTarget(x.Key, &wpre, indent+"  ")
			if !ok {
				t.loopQuant--
				return ""
			}
			writeAll(&b, wpre)
			fmt.Fprintf(&b, "%s  %s := %s[%s]\n", indent, lhs, keys, i)
			key = fmt.Sprintf("%s[%s]", keys, i)
		} else if name, ok := x.Key.(*gnolang.NameExpr); ok {
			if t.refuseCallbackAssign(name) {
				t.loopQuant--
				return ""
			}
			key = ident(string(name.Name))
			t.locals[key], t.types[key] = true, ktype
			fmt.Fprintf(&b, "%s  var %s: %s\n%s  %s := %s[%s]\n", indent, key, ktype, indent, key, keys, i)
			t.boxCopy(&b, indent+"  ", string(name.Name), key)
		}
	}
	if x.Value != nil {
		if name, ok := x.Value.(*gnolang.NameExpr); ok && name.Name == "_" {
			// blank value
		} else if assignForm {
			at := key
			if at == "" {
				at = fmt.Sprintf("%s[%s]", keys, i)
			}
			t.noteGlobalWriteTo(x.Value)
			var wpre []string
			lhs, ok := t.assignTarget(x.Value, &wpre, indent+"  ")
			if !ok {
				t.loopQuant--
				return ""
			}
			writeAll(&b, wpre)
			fmt.Fprintf(&b, "%s  %s := %s.%s[%s]\n", indent, lhs, m, field, at)
		} else if name, ok := x.Value.(*gnolang.NameExpr); ok {
			if t.refuseCallbackAssign(name) {
				t.loopQuant--
				return ""
			}
			at := key
			if at == "" {
				at = fmt.Sprintf("%s[%s]", keys, i)
			}
			v := ident(string(name.Name))
			t.locals[v], t.types[v] = true, vtype
			fmt.Fprintf(&b, "%s  var %s: %s\n%s  %s := %s.%s[%s]\n", indent, v, vtype, indent, v, m, field, at)
			t.boxCopy(&b, indent+"  ", string(name.Name), v)
		}
	}
	f := t.pushFrame(true)
	b.WriteString(t.block(x.Body, indent+"  ", fd, x.GetSpan().End.Line))
	if f.contUsed {
		fmt.Fprintf(&b, "%s  label %s\n", indent, f.cont)
		t.mergeJumps(f.atCont)
	}
	fmt.Fprintf(&b, "%s  %s := %s + 1\n", indent, i, i)
	fmt.Fprintf(&b, "%s}\n", indent)
	t.loopQuant--
	t.refAlias = intersectStrMap(beforeA, t.refAlias)
	t.refAliasGlobal = unionSetMap(beforeG, t.refAliasGlobal)
	t.boxAlias = unionStrMap(beforeBox, t.boxAlias)
	if f.brkUsed {
		fmt.Fprintf(&b, "%slabel %s\n", indent, f.brk)
		t.mergeJumps(f.atBrk)
	}
	t.popLoop(&b, indent)
	t.popFrame()
	return b.String()
}

// sameObject: a and b may be one object under two names.
func (t *translator) sameObject(a, b gnolang.Expr) bool {
	in := t.launderObjects(b)
	return slices.ContainsFunc(t.launderObjects(a), func(o string) bool { return slices.Contains(in, o) })
}

// mayDropKey is a call in the body of x, a range over a map of type typ, that
// may delete from such a map, "" when there is none.
func (t *translator) mayDropKey(x *gnolang.RangeStmt, typ types.Type) string {
	if t.ti == nil || t.ti.goFset == nil {
		return ""
	}
	var body *ast.BlockStmt
	for _, f := range t.ti.goFiles {
		ast.Inspect(f, func(n ast.Node) bool {
			if r, ok := n.(*ast.RangeStmt); ok {
				if p := t.ti.goFset.Position(r.Pos()); p.Line == x.GetSpan().Pos.Line && p.Column == x.GetSpan().Pos.Column {
					body = r.Body
				}
			}
			return body == nil
		})
	}
	if body == nil {
		return ""
	}
	ix := t.ti.codeIndexOf()
	s := newWriteScan(t.ti, ix, false, true)
	seen := map[ast.Node]bool{}
	var drops func(n ast.Node, top bool) string
	drops = func(n ast.Node, top bool) (by string) {
		ast.Inspect(n, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || by != "" || t.ti.isTypeAST(call.Fun) {
				return by == ""
			}
			if b := t.ti.builtinAST(call.Fun); b != "" {
				if !top && (b == "delete" || b == "clear") && len(call.Args) > 0 {
					if m := t.ti.typeOfAST(call.Args[0]); m == nil || types.Identical(typeUnder(m), typeUnder(typ)) {
						by = b
					}
				}
				return by == ""
			}
			if t.givenPlainValues(call) {
				return true
			}
			cs, all := s.callees(call)
			units := make([]*codeUnit, 0, len(cs))
			for _, c := range cs {
				units = append(units, c.unit)
			}
			if !all { // code not known here may call back
				for _, u := range ix.own {
					if fd, ok := u.node.(*ast.FuncDecl); ok && fd.Name.IsExported() {
						units = append(units, u)
					}
				}
			}
			for _, u := range units {
				if u != nil && !seen[u.node] {
					if seen[u.node] = true; drops(u.body, false) != "" {
						by = types.ExprString(call.Fun)
						return false
					}
				}
			}
			return true
		})
		return by
	}
	return drops(body, true)
}

// givenPlainValues: call runs a library function that gets only numbers, bools
// and text, of types with no methods: it reaches no map and no code of ours.
func (t *translator) givenPlainValues(call *ast.CallExpr) bool {
	sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr)
	if !ok {
		return false
	}
	fn, ok := t.ti.goInfo.Uses[sel.Sel].(*types.Func)
	if !ok || fn.Pkg() == nil || fn.Pkg() == t.ti.pkg || isRealmPath(fn.Pkg().Path()) || fn.Type().(*types.Signature).Recv() != nil {
		return false
	}
	return !slices.ContainsFunc(call.Args, func(a ast.Expr) bool {
		typ := t.ti.typeOfAST(a)
		if typ == nil {
			return true
		}
		_, basic := typ.Underlying().(*types.Basic)
		return !basic || runnable(typ)
	})
}

// writesTo reports whether a block assigns into the thing an expression
// names -- m[k] = v for the map being walked.
func (t *translator) writesTo(body gnolang.Body, target gnolang.Expr) bool {
	want := namePath(target)
	if want == "" {
		return true // a path we cannot render: assume the worst
	}
	found := false
	for _, st := range body {
		gnolang.Transcribe(st, func(ns []gnolang.Node, ftype gnolang.TransField, index int,
			n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
			if stage != gnolang.TRANS_ENTER {
				return n, gnolang.TRANS_CONTINUE
			}
			if call, ok := n.(*gnolang.CallExpr); ok {
				if fn, ok := call.Func.(*gnolang.NameExpr); ok && fn.Name == "delete" && t.ti.isBuiltin(fn.GetSpan()) && len(call.Args) == 2 {
					got := namePath(call.Args[0])
					if got == "" || got == want || t.sameObject(call.Args[0], target) {
						found = true
					}
				}
				return n, gnolang.TRANS_CONTINUE
			}
			for _, l := range assignedIn(n) {
				ix, isIndex := l.(*gnolang.IndexExpr)
				if !isIndex {
					continue
				}
				// A path, not an identity: `m := r.callbacks` would alias
				// the same map under another name and go unseen. The same
				// hole the name-only check always had, named rather than
				// widened, because widening it refuses every loop that
				// writes to a different map -- which is most of them.
				got := namePath(ix.X)
				if got == "" || got == want {
					found = true
				}
			}
			return n, gnolang.TRANS_CONTINUE
		})
	}
	return found
}

// switchStmt turns Go's switch into Viper's if/else chain. A type switch
// compares the dynamic-type tag; a value switch compares the tag expression.
// `fallthrough` is rejected elsewhere, which is what makes this sound.
// bindSwitchVar declares the variable a type switch binds in one clause.
// With exactly one case the value has that case's type, so it is unboxed;
// otherwise it keeps the subject's own interface type.
func (t *translator) bindSwitchVar(b *strings.Builder, x *gnolang.SwitchStmt,
	cases gnolang.Exprs, indent, subject string,
) string {
	if !x.IsTypeSwitch || x.VarName == "" {
		return ""
	}
	// One Gno name, one Viper type per clause: `switch v := x.(type)`
	// gives v a different type in each. Viper has one namespace for the
	// whole method, so each clause gets a local of its own and the body
	// is translated with the name pointing at it.
	gno := string(x.VarName)
	var pre []string
	value, typ := "", "Ref"
	var goTyp types.Type
	if len(cases) == 1 {
		if n, isName := cases[0].(*gnolang.NameExpr); isName && t.ti.isUniverse(n, "nil") {
			value = subject
			goTyp = t.ti.at(x.X.GetSpan())
		} else {
			value, _ = t.typeAssertOn(subject, cases[0], x.GetSpan())
			typ = t.viperType(cases[0])
			goTyp = t.ti.at(cases[0].GetSpan())
		}
	} else {
		value = subject
		goTyp = t.ti.at(x.X.GetSpan())
	}
	name := t.fresh(typ)
	t.rename[gno] = name
	// What an earlier variable of this name led to says nothing about this one.
	bound := gnolang.Nx(gno)
	t.noteBoxAlias(bound, x.X)
	t.noteRefAlias(bound, x.X)
	t.noteRealmTaint(gno, x.X)
	t.locals[name] = true
	if goTyp != nil {
		t.noteLocal(name, goTyp, nil)
	}
	writeAll(b, pre)
	fmt.Fprintf(b, "%svar %s: %s\n", indent, name, typ)
	fmt.Fprintf(b, "%s%s := %s\n", indent, name, value)
	return name
}

// isSyntheticTrue: go2gno gives a tagless switch the tag NameExpr true, with
// no source span.
func isSyntheticTrue(e gnolang.Expr) bool {
	n, ok := e.(*gnolang.NameExpr)
	return ok && n.Name == "true" && n.GetSpan().Pos.Line == 0
}

func (t *translator) switchStmt(x *gnolang.SwitchStmt, indent string, fd *gnolang.FuncDecl) string {
	// An interface tag compares dynamic types, which panics when they are
	// not comparable; a type switch is fine (row 19, F4). A float tag
	// compares through fEq (C7-1).
	if t.nopanicOn() {
		if !x.IsTypeSwitch && x.X != nil {
			tag := t.ti.at(x.X.GetSpan())
			switch {
			case hasIface(tag):
				t.nopanicRefuse(x.GetSpan(), "interface switch tag")
				return ""
			}
		}
	}
	var b strings.Builder
	var pre []string

	if x.Init != nil {
		b.WriteString(t.stmt(x.Init, indent, fd))
	}

	// The binding is per clause and goes out of scope with the switch, so
	// whatever the name meant outside is put back afterwards.
	if x.IsTypeSwitch && x.VarName != "" {
		gno := string(x.VarName)
		outer, had := t.rename[gno]
		defer func() {
			if had {
				t.rename[gno] = outer
			} else {
				delete(t.rename, gno)
			}
		}()
	}

	// Go2Gno has already unwrapped `v := e.(type)`: X is the subject itself,
	// and VarName is the binding.
	subject := ""
	if x.X != nil {
		if !x.IsTypeSwitch {
			for _, c := range x.Clauses {
				if t.refuseLateRead(x.X, c.Cases) {
					return ""
				}
			}
		}
		subject = t.valueExpr(x.X, &pre, indent)
		// The tag is read once, before any case expression's call (T241 R3).
		// A tagless switch carries the synthetic tag `true`: no read to fix.
		if !x.IsTypeSwitch && !isSyntheticTrue(x.X) && t.constantAt(x.X.GetSpan()) == nil {
			if typ := t.viperTypeAt(x.X); typ == "" {
				t.errorf(x.X.GetSpan(), "an operand read before a later call cannot be copied: this expression is unsupported here")
			} else {
				tmp := t.fresh(typ)
				pre = append(pre,
					fmt.Sprintf("%svar %s: %s", indent, tmp, typ),
					fmt.Sprintf("%s%s := %s", indent, tmp, subject))
				subject = tmp
			}
		}
	}
	writeAll(&b, pre)
	pending := append([]string(nil), t.closeAfter...)

	// `fallthrough` runs the next clause's body as well. In an if/else
	// chain there is no next clause to fall into, so each body that ends
	// with it carries a copy of the one after -- which is sound because
	// the copy is translated and checked like any other statement.
	eff, labelFall := effectiveBodies(x.Clauses)
	if labelFall {
		t.errorf(x.GetSpan(), "switch fallthrough into a labeled clause is unsupported")
		return ""
	}
	if name := t.headerNameRedeclared(x); name != "" {
		t.errorf(x.GetSpan(), "fallthrough is unsupported here: its clause declares %s, a variable of the switch header, and the VM lets the next clause read the new one (rename one)", name)
		return ""
	}

	beforeA, beforeG, beforeBox := cloneStrMap(t.refAlias), cloneSetMap(t.refAliasGlobal), cloneStrMap(t.boxAlias)
	beforeLocals := maps.Clone(t.locals)
	var mergedA map[string]string
	hasMerged := false
	unionG := cloneSetMap(beforeG)
	unionBox := cloneStrMap(beforeBox)

	var defaultClause *gnolang.SwitchClauseStmt
	defaultBody := gnolang.Body(nil)
	depth := 0
	for i := range x.Clauses {
		clause := &x.Clauses[i]
		if len(clause.Cases) == 0 {
			defaultClause, defaultBody = clause, eff[i]
			continue
		}

		var tests []string
		var guards []string
		lazy := false
		if !x.IsTypeSwitch && len(clause.Cases) > 1 {
			for _, c := range clause.Cases {
				if t.hasUserCall(c) {
					lazy = true
				}
			}
		}
		for k, c := range clause.Cases {
			var pre2 []string
			if x.IsTypeSwitch {
				// `case nil:` is not a type: it is the absence of one,
				// which the prelude already says as typeOf(null) == 0.
				if n, isName := c.(*gnolang.NameExpr); isName && t.ti.isUniverse(n, "nil") {
					tests = append(tests, fmt.Sprintf("%s == null", subject))
					continue
				}
				test := t.assertTest(subject, c)
				if test == "" {
					t.errorf(c.GetSpan(), "type switch case on an unknown type: %T", c)
					continue
				}
				// The VM lets nil into the case of an interface without
				// methods, as Go does not; x.(any) of nil fails in both.
				if iface, ok := typeUnder(t.ti.at(c.GetSpan())).(*types.Interface); ok && iface.NumMethods() == 0 {
					test = fmt.Sprintf("(%s == null || %s)", subject, test)
				}
				tests = append(tests, test)
				continue
			}
			if !lazy && k == 0 {
				var test string
				if subject == "" {
					test = t.expr(c, &pre2, indent)
				} else {
					test = t.switchEq(t.ti.at(x.X.GetSpan()), t.ti.at(c.GetSpan()), subject, t.valueExpr(c, &pre2, indent), c.GetSpan())
				}
				writeAll(&b, pre2)
				tests = append(tests, test)
				guards = append(guards, fmt.Sprintf("!(%s)", test))
				continue
			}
			// Case expressions are tested in order and short-circuit on the
			// first match: for k > 0, ALL prelude statements (calls, make,
			// allocations, nil-guards, inhales/assumes) must execute only when
			// 0..k-1 did not match.
			guard := ""
			savedG, savedC, savedD := t.guarded, t.guardConds, t.guardDepth
			evalIndent := indent
			if k > 0 {
				guard = strings.Join(guards, " && ")
				t.guarded++
				t.guardConds = append(append([]string{}, t.guardConds...), guards...)
				t.guardDepth = len(t.guardConds)
				evalIndent = indent + "  "
			}
			v := t.valueExpr(c, &pre2, evalIndent)
			t.guarded, t.guardConds, t.guardDepth = savedG, savedC, savedD
			if !lazy && k > 0 && len(pre2) == 0 {
				test := v
				if subject != "" {
					test = t.switchEq(t.ti.at(x.X.GetSpan()), t.ti.at(c.GetSpan()), subject, v, c.GetSpan())
				}
				tests = append(tests, test)
				guards = append(guards, fmt.Sprintf("!(%s)", test))
				continue
			}
			if k > 0 {
				testExpr := v
				if subject != "" {
					testExpr = t.switchEq(t.ti.at(x.X.GetSpan()), t.ti.at(c.GetSpan()), subject, v, c.GetSpan())
				}
				tmp := t.fresh("Bool")
				fmt.Fprintf(&b, "%svar %s: Bool\n", indent, tmp)
				fmt.Fprintf(&b, "%s%s := false\n", indent, tmp)
				fmt.Fprintf(&b, "%sif (%s) {\n", indent, guard)
				writeAll(&b, pre2)
				fmt.Fprintf(&b, "%s  %s := %s\n", indent, tmp, testExpr)
				fmt.Fprintf(&b, "%s}\n", indent)
				tests = append(tests, tmp)
				guards = append(guards, fmt.Sprintf("!(%s)", tmp))
				continue
			}
			typ := "Bool"
			if subject != "" {
				typ = t.viperTypeAt(c)
			}
			if typ == "" {
				writeAll(&b, pre2)
				t.errorf(c.GetSpan(), "an operand read before a later call cannot be copied: this expression is unsupported here")
				continue
			}
			tmp := t.fresh(typ)
			pre2 = append(pre2, fmt.Sprintf("%svar %s: %s", indent, tmp, typ))
			pre2 = append(pre2, fmt.Sprintf("%s%s := %s", indent, tmp, v))
			writeAll(&b, pre2)
			test := tmp
			if subject != "" {
				test = t.switchEq(t.ti.at(x.X.GetSpan()), t.ti.at(c.GetSpan()), subject, tmp, c.GetSpan())
			}
			tests = append(tests, test)
			guards = append(guards, fmt.Sprintf("!(%s)", test))
		}
		if len(tests) == 0 {
			continue
		}

		fmt.Fprintf(&b, "%sif (%s) {\n", indent, strings.Join(tests, " || "))
		t.refAlias, t.refAliasGlobal, t.boxAlias = cloneStrMap(beforeA), cloneSetMap(beforeG), cloneStrMap(beforeBox)
		swVar := t.bindSwitchVar(&b, x, clause.Cases, indent+"  ", subject)
		f := t.pushFrame(false)
		b.WriteString(t.block(eff[i], indent+"  ", fd, x.GetSpan().End.Line))
		if f.brkUsed {
			fmt.Fprintf(&b, "%s  label %s\n", indent, f.brk)
			t.mergeJumps(f.atBrk)
		}
		t.popFrame()
		if swVar != "" {
			delete(t.locals, swVar)
			delete(t.localGo, swVar)
		}
		if !hasMerged {
			mergedA = cloneStrMap(t.refAlias)
			hasMerged = true
		} else {
			mergedA = intersectStrMap(mergedA, t.refAlias)
		}
		unionG = unionSetMap(unionG, t.refAliasGlobal)
		unionBox = unionStrMap(unionBox, t.boxAlias)
		fmt.Fprintf(&b, "%s} else {\n", indent)
		depth++
	}

	if defaultClause != nil {
		inner := indent + strings.Repeat("  ", depth+1)
		t.refAlias, t.refAliasGlobal, t.boxAlias = cloneStrMap(beforeA), cloneSetMap(beforeG), cloneStrMap(beforeBox)
		swVar := t.bindSwitchVar(&b, x, nil, inner, subject)
		f := t.pushFrame(false)
		b.WriteString(t.block(defaultBody, inner, fd, x.GetSpan().End.Line))
		if f.brkUsed {
			fmt.Fprintf(&b, "%slabel %s\n", inner, f.brk)
			t.mergeJumps(f.atBrk)
		}
		t.popFrame()
		if swVar != "" {
			delete(t.locals, swVar)
			delete(t.localGo, swVar)
		}
		if !hasMerged {
			mergedA = cloneStrMap(t.refAlias)
			hasMerged = true
		} else {
			mergedA = intersectStrMap(mergedA, t.refAlias)
		}
		unionG = unionSetMap(unionG, t.refAliasGlobal)
		unionBox = unionStrMap(unionBox, t.boxAlias)
	} else {
		if hasMerged {
			mergedA = intersectStrMap(mergedA, beforeA)
		} else {
			mergedA = beforeA
		}
	}
	if mergedA == nil {
		mergedA = map[string]string{}
	}
	for k := range mergedA {
		v := ident(k)
		if r, ok := t.rename[k]; ok {
			v = r
		}
		if !beforeLocals[v] && !beforeLocals[t.cellName(k)] && beforeA[k] == "" {
			delete(mergedA, k)
		}
	}
	t.refAlias, t.refAliasGlobal, t.boxAlias = mergedA, unionG, unionBox
	for i := depth; i > 0; i-- {
		fmt.Fprintf(&b, "%s}\n", indent)
	}
	b.WriteString(t.reopenOnEveryPath(pending, indent))
	return b.String()
}

// usesRangeKey reports whether the loop names the index it is given, as
// opposed to discarding it.
func usesRangeKey(x *gnolang.RangeStmt) bool {
	if x.Key == nil {
		return false
	}
	name, ok := x.Key.(*gnolang.NameExpr)
	return !ok || name.Name != "_"
}

// describeRange says why a range is refused. The three reasons are not the
// same piece of work, and one message for all of them hid that: a string
// needs a decision about runes, a map needs a representation, and no type
// at all needs the type checker.
func describeRange(typ types.Type) string {
	switch nonNil(typ).(type) {
	case *types.Map:
		return "a map is unsupported"
	case *types.Basic:
		// Go hands the body a rune and skips the indices between, so a byte
		// loop would agree only on ASCII. Modelling a string as its bytes is
		// what buys indexing and concatenation; it costs this.
		return "a string yields runes, and a string is modelled here as its bytes"
	case *types.Interface:
		return "a value of interface type is unsupported"
	}
	if typ == nil {
		return "this value is unsupported: its type did not resolve"
	}
	return "this value is unsupported"
}

// gotoRepeatsDefer: a goto at or after the defer, jumping to a label at or
// before it, runs that defer once per pass, which the one-shot flag cannot
// count. Walks the enclosing body, so a literal is judged on its own gotos.
func (t *translator) gotoRepeatsDefer(x *gnolang.DeferStmt) bool {
	if t.curFD == nil || t.curFD.Body == nil {
		return false
	}
	line := x.GetSpan().Pos.Line
	labels := map[string]int{}
	var each func([]gnolang.Stmt, func(gnolang.Stmt))
	each = func(stmts []gnolang.Stmt, f func(gnolang.Stmt)) {
		for _, s := range stmts {
			f(s)
			switch y := s.(type) {
			case *gnolang.IfStmt:
				each(y.Then.Body, f)
				each(y.Else.Body, f)
			case *gnolang.ForStmt:
				each(y.Body, f)
			case *gnolang.RangeStmt:
				each(y.Body, f)
			case *gnolang.SwitchStmt:
				for i := range y.Clauses {
					each(y.Clauses[i].Body, f)
				}
			case *gnolang.BlockStmt:
				each(y.Body, f)
			default:
				unlisted(s, kLoops|kBranches) // the others hold no statements; a literal's gotos are its own
			}
		}
	}
	each(t.curFD.Body, func(s gnolang.Stmt) {
		if l := string(s.GetLabel()); l != "" {
			labels[l] = s.GetSpan().Pos.Line
		}
	})
	hit := false
	each(t.curFD.Body, func(s gnolang.Stmt) {
		if br, ok := s.(*gnolang.BranchStmt); ok && br.Op == gnolang.GOTO && br.Label != "" {
			if p, ok := labels[string(br.Label)]; ok && p <= line && br.GetSpan().Pos.Line >= line {
				hit = true
			}
		}
	})
	return hit
}

// deferStmt records deferred work rather than emitting it. Every return in
// this translation is a `goto ret_end`, so the function has one exit, and
// that is where the deferred bodies belong -- in reverse order, as Go runs
// them. A panic is `assume false` here, so a path that panics proves
// nothing and the defers on it need not run.
func (t *translator) deferStmt(x *gnolang.DeferStmt, b *strings.Builder, indent string) {
	// A deferred body runs on the return path, where T287c does not model
	// a panic yet (row 15).
	if t.nopanicOn() {
		t.errorf(x.GetSpan(), "defer in a nopanic function is unsupported")
		return
	}
	if t.inDeferredBody > 0 {
		t.errorf(x.GetSpan(), "a defer inside a deferred function literal is unsupported: lift it into a named function")
		return
	}
	if len(t.loops) > 0 || t.gotoRepeatsDefer(x) {
		t.errorf(x.GetSpan(), "a defer inside a loop is unsupported: it may run a number of times the model does not count")
		return
	}
	flag := t.newDeferFlag()
	t.bodyDeferFlags = append(t.bodyDeferFlags, flag)
	if lit, ok := x.Call.Func.(*gnolang.FuncLitExpr); ok && len(x.Call.Args) == 0 {
		if len(lit.Type.Results) > 0 {
			t.errorf(x.GetSpan(), "defer of a function literal with result parameters is unsupported: lift it into a named function")
			return
		}
		t.defers = append(t.defers, deferral{body: lit.Body, rename: cloneStrMap(t.rename), span: x.GetSpan()})
		t.deferFlags = append(t.deferFlags, flag)
		fmt.Fprintf(b, "%s%s := true\n", indent, flag)
		return
	}
	// `defer f(a)` evaluates a now and calls f later, so the arguments are
	// hoisted here and only the call waits.
	var pre []string
	name, args, ok := t.callTarget(&x.Call, &pre, indent)
	if !ok {
		return
	}
	writeAll(b, pre)
	// Go evaluates the receiver and arguments at the defer, so each is
	// snapshotted here; read at the exit, a later write would leak in.
	// The ghost Bools avl/objects adds say whether the tree holds each
	// argument when the call runs, so they are read at the exit.
	ghosts := len(t.heldParams(t.tinv.fdOf[name]))
	for i, a := range args {
		if isConstArg(a) || i >= len(args)-ghosts {
			continue
		}
		typ := t.argType(a, t.deferOperand(&x.Call, len(args), i))
		if typ == "" {
			t.errorf(x.GetSpan(), "a deferred call's argument %s is unsupported: its type is not known here, so it cannot be evaluated at the defer", a)
			return
		}
		tmp := t.fresh(typ)
		fmt.Fprintf(b, "%svar %s: %s\n%s%s := %s\n", indent, tmp, typ, indent, tmp, a)
		args[i] = tmp
	}
	// The arguments are evaluated: this statement reached its defer, so the
	// guarded body will run at the exit.
	fmt.Fprintf(b, "%s%s := true\n", indent, flag)
	// Go discards a deferred call's results; Viper still binds each one.
	n := t.results[name]
	if sig := t.ti.signatureAt(x.Call.Func.GetSpan(), calleeName(x.Call.Func)); n == 0 && sig != nil {
		n = sig.Results().Len()
	}
	var targets []string
	for i := 0; i < n; i++ {
		typ := t.blankResultType(&x.Call, t.resultTypes[name], i, "Ref")
		tmp := t.fresh(typ)
		fmt.Fprintf(b, "%svar %s: %s\n", indent, tmp, typ)
		targets = append(targets, tmp)
	}
	call := fmt.Sprintf("%s(%s)", name, strings.Join(args, ", "))
	if len(targets) > 0 {
		call = strings.Join(targets, ", ") + " := " + call
	}
	// A function value run at the exit may still reach what a closure holds.
	var lend, back []string
	if (name == "coinsort_SortByBalance" || name == "coinsort_SortBy") && (t.declared["validCoins"] || t.pure["validCoins"]) {
		t.errorf(x.Call.GetSpan(), "in-place sorting of chain.Coins via coinsort is unsupported while chain/banker models validCoins as pure over the slice")
		return
	}
	t.bankerCallAssert(name, args, &x.Call, &lend, "")
	t.entryOwes(&x.Call, name, args, &lend, "")
	t.lendEnv(&x.Call, name, args, &lend, "")
	t.invBefore(name, &x.Call, args, &lend, "")
	t.foreignWriteCall(&x.Call, args, &lend, "")
	t.ownVarStamp(&x.Call, &lend, "")
	t.takeEnvBack(&x.Call, &back, "")
	// A deferred dynamic call is a dynamic call at the exit: its re-entry
	// havoc (and an objects tree's refusal at half share) runs there.
	d := deferral{span: x.GetSpan()}
	t.deferState = &d
	t.havocAfter(name, &x.Call, &back, "")
	t.ranCallbacks(name, &x.Call, &back, "")
	t.deferState = nil
	call = strings.Join(append(append(lend, call), back...), "\n")
	d.line = call
	t.defers = append(t.defers, d)
	t.deferFlags = append(t.deferFlags, flag)
}

// deferOperand is the Gno expression behind the i-th of n rendered
// arguments of call, or nil where none lines up one to one.
func (t *translator) deferOperand(call *gnolang.CallExpr, n, i int) gnolang.Expr {
	if call.Varg || len(call.Args) > n {
		return nil
	}
	if off := n - len(call.Args); i >= off {
		return call.Args[i-off]
	}
	if sel, ok := call.Func.(*gnolang.SelectorExpr); ok && i == 0 && n == len(call.Args)+1 {
		return sel.X
	}
	return nil
}

// argType is the Viper type of the rendered argument a: a local's or a
// field's recorded type, else the Gno operand's when a is a plain read of it.
func (t *translator) argType(a string, e gnolang.Expr) string {
	if typ := t.types[a]; typ != "" {
		return typ
	}
	if dot := strings.LastIndex(a, "."); dot > 0 && !strings.ContainsAny(a[dot:], "()[] ") {
		f := a[dot+1:]
		if typ := t.types[f]; typ != "" {
			return typ
		}
		if g, ok := strings.CutPrefix(f, "glob_"); ok && t.globals[g] != "" {
			return t.globals[g]
		}
		for _, v := range []string{"Int", "Bool", "Ref", "Flt"} {
			if f == "ptr_"+v || f == "elem_"+v {
				return v
			}
		}
		if f == "ptr_Str" || f == "elem_Str" {
			return "Seq[Int]"
		}
		switch f {
		case "ptr_SeqBool":
			return "Seq[Bool]"
		case "ptr_SeqStr":
			return "Seq[Seq[Int]]"
		case "ptr_SeqRef":
			return "Seq[Ref]"
		case "ptr_SeqFlt":
			return "Seq[Flt]"
		}
	}
	if base, ok := strings.CutSuffix(a, "_g"); ok && ident(base) == a && t.types[base] != "" {
		return t.types[base] // a local whose Gno name is a Viper keyword
	}
	switch e.(type) {
	case nil:
		return ""
	case *gnolang.NameExpr, *gnolang.SelectorExpr, *gnolang.StarExpr, *gnolang.RefExpr:
		// A read may have been boxed, addressed or copied out on the way.
		if _, ptr := nonNil(t.ti.at(e.GetSpan())).(*types.Pointer); ptr && !strings.Contains(a, "(") {
			return "Ref"
		}
		return ""
	default:
		unlisted(e, 0) // the type below only declares a copy of a: a wrong one is ill-typed Viper
	}
	if types.IsInterface(nonNil(t.ti.at(e.GetSpan()))) {
		return ""
	}
	return t.viperTypeAt(e)
}

// isConstArg says a rendered argument reads no variable or heap location.
func isConstArg(a string) bool {
	if a == "true" || a == "false" || a == "null" || a == "Seq()" {
		return true
	}
	if inner, ok := strings.CutPrefix(a, "Seq("); ok {
		a = strings.TrimSuffix(inner, ")")
	}
	return strings.Trim(a, "-0123456789, ") == "" && a != ""
}

// runDefers emits the deferred work at the function's exit, innermost first.
func (t *translator) runDefers(fd *gnolang.FuncDecl, indent string) string {
	// Defers run at ret_end, reachable from any early return in fd.Body, so
	// no must-alias active at the textual end of fd.Body can be assumed here.
	t.refAlias = map[string]string{}
	var b strings.Builder
	resultExtra := t.exitForgetExtra(fd)
	for i := len(t.defers) - 1; i >= 0; i-- {
		d := t.defers[i]
		flag := ""
		if i < len(t.deferFlags) {
			flag = t.deferFlags[i]
		}
		fmt.Fprintf(&b, "%s// deferred from line %d\n", indent, d.span.Pos.Line)
		content := indent + "  "
		if flag != "" {
			fmt.Fprintf(&b, "%sif (%s) {\n", indent, flag)
		} else {
			content = indent
		}
		if d.body != nil {
			label := fmt.Sprintf("defer_end_%d", i)
			t.deferEnd = label
			savedLoops := t.loops
			savedRename := t.rename
			t.loops = nil
			if d.rename != nil {
				t.rename = cloneStrMap(d.rename)
			}
			t.inDeferredBody++
			text := t.block(d.body, content, fd, d.span.End.Line)
			t.inDeferredBody--
			t.rename = savedRename
			t.loops = savedLoops
			t.deferEnd = ""
			b.WriteString(text)
			if strings.Contains(text, "goto "+label) {
				fmt.Fprintf(&b, "%slabel %s\n", content, label)
			}
			if flag != "" {
				fmt.Fprintf(&b, "%s}\n", indent)
			}
			continue
		}
		for _, l := range strings.Split(d.line, "\n") {
			fmt.Fprintf(&b, "%s%s\n", content, l)
		}
		// The forget at the defer statement knew only the locals declared
		// before it: build it again here, where all of them exist (T229).
		if d.opaqueCall != nil {
			var extra []string
			groups := t.opaqueForgetExtra(d.opaqueCall.GetSpan(), d.opaqueCallee, d.opaquePre, "", resultExtra)
			if t.noContract[d.opaqueCallee] || t.sibling[d.opaqueCallee] || t.assumedSib[d.opaqueCallee] || t.mutatesArgs[d.opaqueCallee] {
				// the argument forget already took these, pointees first (K1)
				done := map[string]bool{}
				for _, l := range t.argLocs[d.opaqueCall] {
					done[l] = true
				}
				for i, g := range groups {
					kept := g[:0]
					for _, l := range g {
						if !(done[l] && strings.Contains(l, "forall")) {
							kept = append(kept, l)
						}
					}
					groups[i] = kept
				}
			}
			// only the new kind: a pre-existing opaque forget is never removed
			if t.localIface[d.opaqueCallee] {
				t.dropInvCovered(groups, d.opaqueCallee)
			}
			others, flat, _ := t.captureOpaque(groups, &extra, "")
			t.emitOpaqueForget(others, flat, &extra, "", "opaque call: only private locals keep their facts", d.opaqueCall.GetSpan())
			for _, l := range extra {
				fmt.Fprintf(&b, "%s%s\n", content, l)
			}
		}
		if flag != "" {
			fmt.Fprintf(&b, "%s}\n", indent)
		}
	}
	t.defers = nil
	t.deferFlags = nil
	// A named result in a cell (scalar or addressed struct) is returned as the
	// cell holds it once the deferred bodies have run: a return only wrote the cell.
	opened := false
	unfoldEnvs := func() {
		for _, e := range t.envObjs {
			if !opened {
				fmt.Fprintf(&b, "%sif (perm(ClosureEnv(%s)) > none) {\n%s  unfold ClosureEnv(%s)\n%s}\n", indent, e.obj, indent, e.obj, indent)
			}
		}
		opened = true
	}
	for i := range fd.Type.Results {
		if cell := t.resultCell(fd, i); cell != "" {
			unfoldEnvs()
			fmt.Fprintf(&b, "%s%s := %s\n", indent, t.resultName(fd, i), cell)
			continue
		}
		if key, cell := t.resultStructCell(fd, i); key != "" {
			unfoldEnvs()
			var rt types.Type
			if fd.Type.Results[i].Type != nil {
				rt = t.ti.at(fd.Type.Results[i].Type.GetSpan())
			}
			val, ok := t.derefToValue(fd.GetSpan(), cell, rt)
			if !ok {
				parts := t.fieldsOfValue(cell, key, true)
				val = fmt.Sprintf("%s(%s)", ctorName(key), strings.Join(parts, ", "))
			}
			fmt.Fprintf(&b, "%s%s := %s\n", indent, t.resultName(fd, i), val)
		}
	}
	return b.String()
}

// writeResult assigns value into the i-th result of fd (writing through the
// heap cell if it is a boxed scalar or addressed boxed struct named result).
func (t *translator) writeResult(b *strings.Builder, indent string, fd *gnolang.FuncDecl, i int, value string, node gnolang.Node) bool {
	if i < len(fd.Type.Results) {
		if rname := string(fd.Type.Results[i].Name); rname != "" && rname != "_" {
			delete(t.refAlias, rname)
		}
	}
	if cell := t.resultCell(fd, i); cell != "" {
		if cell != value {
			fmt.Fprintf(b, "%s%s := %s\n", indent, cell, value)
		}
		return true
	}
	if key, cell := t.resultStructCell(fd, i); key != "" {
		snap := t.fresh(adtName(key))
		fmt.Fprintf(b, "%svar %s: %s\n%s%s := %s\n", indent, snap, adtName(key), indent, snap, value)
		writes, ok := t.storeFields(node, "returning into addressed named struct result "+key, cell, key, snap, indent)
		if !ok {
			return false
		}
		writeAll(b, writes)
		return true
	}
	if name := t.resultName(fd, i); name != value {
		fmt.Fprintf(b, "%s%s := %s\n", indent, name, value)
	}
	return true
}

// resultStructCell returns (structKey, cellVar) when the i-th result of fd is
// an addressed named struct result (`t.boxedStruct[r]`).
func (t *translator) resultStructCell(fd *gnolang.FuncDecl, i int) (string, string) {
	if fd == nil || i >= len(fd.Type.Results) || fd.Name == "" {
		return "", ""
	}
	r := string(fd.Type.Results[i].Name)
	if key, boxed := t.boxedStruct[r]; boxed && r != "" && r != "_" {
		cell := t.cellName(r)
		if loc, captured := t.boxCell[r]; captured {
			cell = loc
		}
		return key, cell
	}
	return "", ""
}

// exitForgetExtra is what a deferred opaque call at the exit must forget
// besides the locals: every result and its hoisted temporary (T249).
func (t *translator) exitForgetExtra(fd *gnolang.FuncDecl) map[string]types.Type {
	if fd == nil || t.ti == nil {
		return nil
	}
	add := map[string]types.Type{}
	for i := range fd.Type.Results {
		if typ := t.ti.at(fd.Type.Results[i].Type.GetSpan()); typ != nil {
			add[t.resultName(fd, i)] = typ
		}
	}
	for n, typ := range t.resultTemps {
		add[n] = typ
	}
	return add
}

// resultCell is where the i-th result lives when it is a named result in a
// cell, or "".
func (t *translator) resultCell(fd *gnolang.FuncDecl, i int) string {
	if fd == nil || i >= len(fd.Type.Results) || fd.Name == "" {
		return ""
	}
	r := string(fd.Type.Results[i].Name)
	if field, boxed := t.boxed[r]; boxed && r != "" && r != "_" {
		return t.cellName(r) + "." + field
	}
	return ""
}

// namePath renders a chain of names -- `m`, `r.callbacks` -- so two
// expressions can be compared without node identity. Anything else, such
// as an index or a call, has no path and gives "".
func namePath(e gnolang.Expr) string {
	switch x := e.(type) {
	case *gnolang.NameExpr:
		return string(x.Name)
	case *gnolang.SelectorExpr:
		if base := namePath(x.X); base != "" {
			return base + "." + string(x.Sel)
		}
	default:
		unlisted(e, 0) // "" is no path: as the map walked or changed it counts as any map
	}
	return ""
}

// headerNameRedeclared names a variable of x's header that a clause ending in
// fallthrough declares again: in the VM both share one place. It reads the Go
// tree, for the names of this one may have been changed already.
func (t *translator) headerNameRedeclared(x *gnolang.SwitchStmt) string {
	falls := slices.ContainsFunc(x.Clauses, func(c gnolang.SwitchClauseStmt) bool {
		return len(c.Body) > 0 && isFallthrough(c.Body[len(c.Body)-1])
	})
	if x.Init == nil || !falls {
		return ""
	}
	name, found := "", false
	at := x.GetSpan().Pos
	for _, f := range t.ti.goFiles {
		if filepath.Base(t.ti.goFset.Position(f.Pos()).Filename) != t.ti.self {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			sw, ok := n.(*ast.SwitchStmt)
			if !ok {
				return !found
			}
			if p := t.ti.goFset.Position(sw.Pos()); p.Line == at.Line && p.Column == at.Column {
				found, name = true, redeclaredHeaderName(sw)
			}
			return !found
		})
	}
	if !found {
		return "possibly"
	}
	return name
}

func redeclaredHeaderName(sw *ast.SwitchStmt) string {
	header := map[string]bool{}
	for _, n := range declaredBy(sw.Init) {
		header[n] = true
	}
	for _, c := range sw.Body.List {
		body := c.(*ast.CaseClause).Body
		if n := len(body); n == 0 || !fallsOn(body[n-1]) {
			continue
		}
		for _, s := range body {
			for _, n := range declaredBy(s) {
				if header[n] {
					return n
				}
			}
		}
	}
	return ""
}

func fallsOn(s ast.Stmt) bool {
	if l, ok := s.(*ast.LabeledStmt); ok {
		return fallsOn(l.Stmt)
	}
	br, ok := s.(*ast.BranchStmt)
	return ok && br.Tok == token.FALLTHROUGH
}

// declaredBy lists the variables and constants the statement itself declares.
func declaredBy(s ast.Stmt) (names []string) {
	switch x := s.(type) {
	case *ast.LabeledStmt:
		return declaredBy(x.Stmt)
	case *ast.AssignStmt:
		if x.Tok == token.DEFINE {
			for _, l := range x.Lhs {
				if n, ok := l.(*ast.Ident); ok && n.Name != "_" {
					names = append(names, n.Name)
				}
			}
		}
	case *ast.DeclStmt:
		for _, d := range x.Decl.(*ast.GenDecl).Specs {
			switch v := d.(type) {
			case *ast.ValueSpec:
				for _, n := range v.Names {
					names = append(names, n.Name)
				}
			case *ast.TypeSpec:
				names = append(names, v.Name.Name)
			default:
				unlisted(v, kAny) // an import, which cannot stand here
			}
		}
	case *ast.RangeStmt, *ast.TypeSwitchStmt: // their names live inside them
	default:
		unlisted(s, kBinds) // only what names something declares
	}
	return names
}

// effectiveBodies folds `fallthrough` away. A clause that ends with it runs
// the next clause's body too, so it carries a copy -- computed from the last
// clause backwards, because the clause fallen into may fall through itself.
// Go forbids it in the last clause and in a type switch, so there is always
// a next clause and never a binding to redo.
func effectiveBodies(clauses []gnolang.SwitchClauseStmt) ([]gnolang.Body, bool) {
	eff := make([]gnolang.Body, len(clauses))
	hasLabel := func(body gnolang.Body) bool {
		found := false
		for _, s := range body {
			gnolang.Transcribe(s, func(_ []gnolang.Node, _ gnolang.TransField, _ int, n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
				if stage == gnolang.TRANS_ENTER && !found {
					if st, ok := n.(gnolang.Stmt); ok && st.GetLabel() != "" {
						found = true
					}
					if _, ok := n.(*gnolang.FuncLitExpr); ok {
						return n, gnolang.TRANS_SKIP
					}
				}
				return n, gnolang.TRANS_CONTINUE
			})
		}
		return found
	}
	labelFall := false
	for i := len(clauses) - 1; i >= 0; i-- {
		body := clauses[i].Body
		if n := len(body); n > 0 && isFallthrough(body[n-1]) && i+1 < len(clauses) {
			if hasLabel(eff[i+1]) {
				labelFall = true
			}
			joined := make(gnolang.Body, 0, n-1+len(eff[i+1]))
			joined = append(joined, body[:n-1]...)
			joined = append(joined, eff[i+1]...)
			body = joined
		}
		eff[i] = body
	}
	return eff, labelFall
}

func isFallthrough(s gnolang.Stmt) bool {
	br, ok := s.(*gnolang.BranchStmt)
	return ok && br.Op == gnolang.FALLTHROUGH
}

// rootExpr walks a selector or index chain down to what it starts from.
func rootExpr(e gnolang.Expr) gnolang.Expr {
	for {
		switch x := e.(type) {
		case *gnolang.SelectorExpr:
			e = x.X
		case *gnolang.IndexExpr:
			e = x.X
		default:
			return e
		}
	}
}

// splitAfter separates the ghost statements the author marked `after`.
// They are emitted once the statement's operands have been read, which is
// the only way to fold a predicate back around a call that needed it open.
func splitAfter(ghosts []string) (before, after []string) {
	for _, g := range ghosts {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(g), "after "); ok {
			after = append(after, rest)
			continue
		}
		before = append(before, g)
	}
	return before, after
}

// flushReturnGhosts emits the ghost statements held back from above a
// return, once the call they have to follow has been emitted.
func (t *translator) flushReturnGhosts(b *strings.Builder, indent string) {
	for _, ghost := range t.retGhosts {
		fmt.Fprintf(b, "%s%s\n", indent, ghost)
	}
	t.retGhosts = nil
}

// loopHeaderVars names the variables a loop's header declares (T199 fix 6).
func loopHeaderVars(s gnolang.Stmt) map[string]bool {
	out := map[string]bool{}
	switch x := s.(type) {
	case *gnolang.ForStmt:
		if as, ok := x.Init.(*gnolang.AssignStmt); ok && as.Op == gnolang.DEFINE {
			for _, l := range as.Lhs {
				if n, ok := l.(*gnolang.NameExpr); ok && n.Name != "_" {
					out[string(n.Name)] = true
				}
			}
		}
	case *gnolang.RangeStmt:
		if x.Op == gnolang.DEFINE {
			for _, e := range []gnolang.Expr{x.Key, x.Value} {
				if n, ok := e.(*gnolang.NameExpr); ok && n.Name != "_" {
					out[string(n.Name)] = true
				}
			}
		}
	default:
		unlisted(s, kLoops) // only a loop has a loop's header
	}
	return out
}

func mergeNameSet(a, b map[string]bool) map[string]bool {
	if len(b) == 0 {
		return a
	}
	m := make(map[string]bool, len(a)+len(b))
	for k := range a {
		m[k] = true
	}
	for k := range b {
		m[k] = true
	}
	return m
}

func mergeNames(a, b map[string]string) map[string]string {
	m := map[string]string{}
	for k, v := range a {
		m[k] = v
	}
	for k, v := range b {
		m[k] = v
	}
	return m
}

// boxLoopInvariants carries each sliced local array's header and buffer
// through a loop, as a closure's env is carried: whole when the body held
// them whole on entry (a snapshot says so), and not at all otherwise.
func (t *translator) boxLoopInvariants(b *strings.Builder, indent string) []string {
	var names []string
	for name := range t.boxedArr {
		if _, captured := t.arrCell[name]; !captured && t.locals[t.cellName(name)] {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	var inv []string
	for _, name := range names {
		ba, h := t.boxedArr[name], t.cellName(name)
		q := t.bound()
		elem := fmt.Sprintf("aloc(%s.slice_arr, %s).%s", h, q, ba.field)
		hdrs := []string{h + ".slice_arr", h + ".slice_off", h + ".slice_len", h + ".slice_cap"}
		var test, held []string
		for _, f := range hdrs {
			test = append(test, "perm("+f+") == write")
			held = append(held, "acc("+f+", 1/2)") // the other half frames the header
		}
		test = append(test, fmt.Sprintf("(forall %s: Int :: { aloc(%s.slice_arr, %s) } 0 <= %s && %s < %d ==> perm(%s) == write)", q, h, q, q, q, ba.n, elem))
		held = append(held, fmt.Sprintf("%[1]s.slice_off == 0 && %[1]s.slice_len == %[2]d && %[1]s.slice_cap == %[2]d", h, ba.n),
			fmt.Sprintf("(forall %s: Int :: { aloc(%s.slice_arr, %s) } 0 <= %s && %s < %d ==> acc(%s))", q, h, q, q, q, ba.n, elem))
		v := t.fresh("Bool")
		t.locals[v] = true
		fmt.Fprintf(b, "%svar %s: Bool\n%s%s := %s\n", indent, v, indent, v, strings.Join(test, " && "))
		inv = append(inv, fmt.Sprintf("invariant %s ==> %s", v, strings.Join(held, " && ")))
	}
	return inv
}

// assignedIn is what the statement n gives a value; `:=` makes new variables.
func assignedIn(n gnolang.Node) []gnolang.Expr {
	switch x := n.(type) {
	case *gnolang.IncDecStmt:
		return []gnolang.Expr{x.X}
	case *gnolang.CallExpr: // writesTo looks at delete; no other call assigns what it names
	case *gnolang.AssignStmt:
		if x.Op != gnolang.DEFINE {
			return x.Lhs
		}
	case *gnolang.RangeStmt:
		if x.Op == gnolang.ASSIGN {
			return slices.DeleteFunc([]gnolang.Expr{x.Key, x.Value}, func(e gnolang.Expr) bool { return e == nil })
		}
	default:
		unlisted(n, kWrites) // only what writes; the parts are visited
	}
	return nil
}

// bodyReassignsPath reports whether body directly assigns to the path named by
// target (e.g. `rs.Roles = ...` or `s = ...`), used to guard tying a range
// snapshot temp back to its source expression under an explicit loop invariant.
func bodyReassignsPath(body gnolang.Body, target gnolang.Expr) bool {
	want := namePath(target)
	if want == "" {
		return true
	}
	found := false
	for _, st := range body {
		gnolang.Transcribe(st, func(_ []gnolang.Node, _ gnolang.TransField, _ int, n gnolang.Node,
			stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
			if stage != gnolang.TRANS_ENTER {
				return n, gnolang.TRANS_CONTINUE
			}
			for _, l := range assignedIn(n) {
				if namePath(l) == want {
					found = true
				}
			}
			return n, gnolang.TRANS_CONTINUE
		})
	}
	return found
}

// sliceLoopInvariants carries a range-over-slice subject's permission through
// bodyIndexesName reports whether body contains an index expression `name[...]`,
// so an index-only `for i := range s { ... s[i] ... }` carries element
// permissions just like `for i, v := range s`.
func bodyIndexesName(body gnolang.Body, name string) bool {
	found := false
	for _, st := range body {
		gnolang.Transcribe(st, func(ns []gnolang.Node, ftype gnolang.TransField, index int,
			n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
			if found || stage != gnolang.TRANS_ENTER {
				return n, gnolang.TRANS_CONTINUE
			}
			if ix, ok := n.(*gnolang.IndexExpr); ok {
				if nx, ok := ix.X.(*gnolang.NameExpr); ok && string(nx.Name) == name {
					found = true
				}
			}
			return n, gnolang.TRANS_CONTINUE
		})
		if found {
			return true
		}
	}
	return false
}

// sliceLoopInvariants carries a range-over-slice subject's permission through
// the while loop, as envLoopInvariants carries a closure's: the header and
// its fields at the share held on entry (perm() taken there), the header's
// bounds, and, when the body reads the element, every element up to the
// capacity at the header's share.
func (t *translator) sliceLoopInvariants(b *strings.Builder, indent, subject, elem string, carryElem bool) []string {
	if !t.triggerSafe(subject) {
		return nil
	}
	var inv []string
	var share string // the header's share; the elements come with it when granted
	held := func(loc string) string {
		p := t.fresh("Perm")
		t.locals[p], t.types[p] = true, "Perm"
		fmt.Fprintf(b, "%svar %s: Perm\n%s%s := perm(%s)\n", indent, p, indent, p, loc)
		inv = append(inv, fmt.Sprintf("invariant %s >= none && acc(%s, %s)", p, loc, p))
		return p
	}
	// A field's header needs permission to the field itself; a local slice
	// header is named directly, and Viper's perm/acc refuse a bare local.
	fields := []string{subject + ".slice_arr", subject + ".slice_off", subject + ".slice_len", subject + ".slice_cap"}
	if strings.Contains(subject, ".") {
		fields = append([]string{subject}, fields...)
	}
	for i, f := range fields {
		p := held(f)
		if i == 0 {
			share = p
		}
	}
	// The header's bounds frame the element index the body computes.
	inv = append(inv, fmt.Sprintf("invariant %s.slice_off >= 0 && 0 <= %s.slice_len && %s.slice_len <= %s.slice_cap", subject, subject, subject, subject))
	// Every element up to the capacity at the header's share: the body reads
	// aloc(slice_arr, slice_off + index).elem, and ownsAll grants elements at
	// the same share as the header. A header-only hold (reads) grants no
	// elements, so this fails on entry instead of over-claiming them.
	if carryElem {
		k := t.bound()
		inv = append(inv, fmt.Sprintf("invariant forall %s: Int :: { aloc(%s.slice_arr, %s) } %s.slice_off <= %s && %s < %s.slice_off + %s.slice_cap ==> acc(aloc(%s.slice_arr, %s).%s, %s)",
			k, subject, k, subject, k, k, subject, subject, subject, k, elem, share))
	}
	return inv
}

// fullAccAllRe matches a whole-slice permission: accAll(name) or accAll(name, share).
var fullAccAllRe = regexp.MustCompile(`accAll\(\s*([A-Za-z_][A-Za-z0-9_]*)\s*(?:,\s*([^)]*))?\)`)

// topLevelFullAccAlls names the unconditional top-level accAll conjuncts of
// clause (inside a parenthesised AND-group too). <==>, ==> and || bind looser
// than &&, so a grant under one is conditional and earns nothing. Comments are
// stripped first: a quoted or commented operator is not code.
func topLevelFullAccAlls(clause string) map[string]string {
	out := map[string]string{}
	var walk func(string)
	walk = func(c string) {
		c = stripComments(c)
		for strings.HasPrefix(c, "(") && parenClose(c, 0) == len(c)-1 {
			c = strings.TrimSpace(c[1 : len(c)-1])
		}
		if conditionalTop(c) {
			return
		}
		if parts := splitClauseAt(c, "&&"); len(parts) > 1 {
			for _, p := range parts {
				walk(p)
			}
			return
		}
		m := fullAccAllRe.FindStringSubmatch(c)
		if m == nil || m[0] != c {
			return
		}
		if share := strings.TrimSpace(m[2]); share != "" && share != "write" && share != "1" {
			return
		}
		out[m[1]] = strings.TrimSpace(m[0])
	}
	walk(clause)
	return out
}

// conditionalTop: <==>, ==>, || and a quantifier's :: bind looser than &&
// (implications splits them first), and an ite call is conditional, so none
// of them grants anything unconditionally. All checks are quote-aware.
func conditionalTop(c string) bool {
	if indexTopLevel(c, "<==>") >= 0 || indexTopLevel(c, "==>") >= 0 ||
		indexTopLevel(c, "||") >= 0 || indexTopLevel(c, "::") >= 0 {
		return true
	}
	m := callHeadRe.FindStringSubmatch(c)
	return m != nil && m[1] == "ite"
}

// fullOwnedSlices names the parameters a requires clause grants a whole accAll
// (header and every element), with the clause that says so. Only an
// UNCONDITIONAL full grant counts: a fractional or conditional contract
// admits an aliased caller.
func (t *translator) fullOwnedSlices(fd *gnolang.FuncDecl) map[string]string {
	out := map[string]string{}
	// A lifted function literal has no source position and no own contract.
	if fd == nil || fd.GetSpan().Pos.Line <= 0 {
		return out
	}
	params := map[string]bool{}
	for _, p := range fd.Type.Params {
		if n := string(p.Name); n != "" && n != "_" {
			params[n] = true
		}
	}
	if fd.IsMethod {
		params[string(fd.Recv.Name)] = true
	}
	for _, clause := range t.annotationsAbove(fd.GetSpan().Pos.Line) {
		body, ok := strings.CutPrefix(strings.TrimSpace(clause), "requires ")
		if !ok {
			continue
		}
		for name, grant := range topLevelFullAccAlls(body) {
			if params[name] {
				out[name] = grant
			}
		}
	}
	return out
}

// viperName is how a Gno parameter is spelled in the emitted Viper.
func (t *translator) viperName(name string) string {
	if local := t.rename[name]; local != "" {
		return local
	}
	return ident(name)
}

// carriedRangeUnsafe reports whether a loop body ranging over slice `subj`
// (which it appends to) could mutate elements in the entry prefix [0..len-1]
// or rebind `subj` via something other than `subj = append(subj, ...)`.
func (t *translator) carriedRangeUnsafe(body gnolang.Body, subj string) bool {
	unsafe := false
	isSelfAppend := func(a *gnolang.AssignStmt) bool {
		if a.Op != gnolang.ASSIGN || len(a.Lhs) != 1 || len(a.Rhs) != 1 {
			return false
		}
		ne, ok := a.Lhs[0].(*gnolang.NameExpr)
		if !ok || t.viperName(string(ne.Name)) != subj {
			return false
		}
		call, ok := a.Rhs[0].(*gnolang.CallExpr)
		if !ok {
			return false
		}
		if t.ti.builtin(call.Func) != "append" || len(call.Args) == 0 {
			return false
		}
		arg0, ok := call.Args[0].(*gnolang.NameExpr)
		return ok && t.viperName(string(arg0.Name)) == subj
	}
	for _, stmt := range body {
		gnolang.Transcribe(stmt, func(_ []gnolang.Node, _ gnolang.TransField, _ int, n gnolang.Node, st gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
			if st != gnolang.TRANS_ENTER || unsafe {
				return n, gnolang.TRANS_CONTINUE
			}
			switch x := n.(type) {
			case *gnolang.AssignStmt:
				if isSelfAppend(x) {
					// Still inspect append's extra arguments for side-effecting calls.
					call := x.Rhs[0].(*gnolang.CallExpr)
					for _, arg := range call.Args[1:] {
						if t.hasUserCall(arg) {
							unsafe = true
						}
					}
					return n, gnolang.TRANS_SKIP
				}
				for _, l := range x.Lhs {
					switch lx := l.(type) {
					case *gnolang.IndexExpr, *gnolang.StarExpr, *gnolang.SelectorExpr:
						unsafe = true
					case *gnolang.NameExpr:
						if x.Op != gnolang.DEFINE && t.viperName(string(lx.Name)) == subj {
							unsafe = true
						}
					default:
						unlisted(l, kAny) // nothing else is a place to write to
					}
				}
			case *gnolang.RangeStmt: // into places: the layer rewrites one into names
				unsafe = unsafe || len(assignedIn(x)) > 0
			case *gnolang.IncDecStmt:
				switch x.X.(type) {
				case *gnolang.IndexExpr, *gnolang.StarExpr, *gnolang.SelectorExpr:
					unsafe = true
				case *gnolang.NameExpr: // a number, so neither the slice nor its memory
				default:
					unlisted(x.X, kAny) // nothing else is a place to write to
				}
			case *gnolang.CallExpr:
				if b := t.ti.builtin(x.Func); b == "len" || b == "cap" {
					return n, gnolang.TRANS_CONTINUE
				}
				unsafe = true
			default:
				unlisted(n, kWrites|kRuns) // a new name is not the slice; the parts are visited
			}
			return n, gnolang.TRANS_CONTINUE
		})
	}
	return unsafe
}

// loopCarriedSlices maps each slice local the loop body reassigns through
// append to its element field. Only a local already declared (in t.locals) is
// carried: one declared inside the body is fresh every turn and carrying it
// would snapshot a name that does not exist yet.
func (t *translator) loopCarriedSlices(body gnolang.Body) map[string]string {
	out := map[string]string{}
	for _, s := range body {
		gnolang.Transcribe(s, func(_ []gnolang.Node, _ gnolang.TransField, _ int, n gnolang.Node,
			stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
			if stage != gnolang.TRANS_ENTER {
				return n, gnolang.TRANS_CONTINUE
			}
			st, ok := n.(*gnolang.AssignStmt)
			if !ok {
				return n, gnolang.TRANS_CONTINUE
			}
			for i, l := range st.Lhs {
				name, ok := l.(*gnolang.NameExpr)
				if !ok || i >= len(st.Rhs) {
					continue
				}
				call, ok := st.Rhs[i].(*gnolang.CallExpr)
				if !ok {
					continue
				}
				if t.ti.builtin(call.Func) != "append" || len(call.Args) == 0 {
					continue
				}
				first, ok := call.Args[0].(*gnolang.NameExpr)
				if !ok || first.Name != name.Name {
					continue
				}
				// A reassigned parameter is emitted under its rename and its
				// local copy (xs_l := xs) is made at function entry, so the
				// loop can snapshot it like any other pre-loop local.
				v := ident(string(name.Name))
				if !t.locals[v] {
					continue
				}
				if local := t.rename[string(name.Name)]; local != "" {
					v = local
				}
				if typ := t.ti.at(name.GetSpan()); typ != nil {
					if elem := t.sliceElem(typ); elem != "" {
						out[v] = elem
					}
				}
			}
			return n, gnolang.TRANS_CONTINUE
		})
	}
	return out
}

// detachesField reports whether assigning a whole value of typ detaches a
// pointer to one of its fields: typ, or a struct or array nested in it by
// value, has a field whose address was taken, or an array field sliced.
func (t *translator) detachesField(typ types.Type, seen map[types.Type]bool) bool {
	if typ == nil || seen[typ] {
		return false
	}
	seen[typ] = true
	switch u := typ.Underlying().(type) {
	case *types.Array:
		return t.detachesField(u.Elem(), seen)
	case *types.Struct:
		name := t.structOwner(typ)
		for i := 0; i < u.NumFields(); i++ {
			f := u.Field(i)
			if name != "" {
				key := name + "_" + f.Name()
				if t.refField[key] {
					return true
				}
				if _, heap := t.heapArray[key]; heap {
					return true
				}
			}
			if ft := f.Type(); isStructValue(ft) || isArrayType(ft) {
				if t.detachesField(ft, seen) {
					return true
				}
			}
		}
	}
	return false
}

// refuseWholeArrayAssign refuses a whole array (or a struct holding one) over
// a location a slice or pointer may share: the Gno VM gives the variable a new
// array, so modelling Go's in-place overwrite would verify another program.
func (t *translator) refuseWholeArrayAssign(fd *gnolang.FuncDecl) {
	const msg = "assigning a whole array to an array that a slice or pointer may share is unsupported: the Gno VM gives the variable a new array (assign element by element)"
	const structMsg = "assigning a whole struct to %s is unsupported: it holds an array a slice or pointer may share, and the Gno VM gives the variable a new array (assign element by element)"
	const addrMsg = "assigning a whole struct to a struct whose field address is taken is unsupported: the Gno VM gives the location a new struct (assign field by field)"
	shared, structShared := map[string]bool{}, map[string]bool{}
	mark := func(e gnolang.Expr) {
		switch x := e.(type) {
		case *gnolang.NameExpr:
			if !t.ti.isGlobal(x.GetSpan()) && isArrayType(t.ti.at(x.GetSpan())) {
				shared[string(x.Name)] = true
			}
		case *gnolang.IndexExpr:
			if n, ok := x.X.(*gnolang.NameExpr); ok && !t.ti.isGlobal(n.GetSpan()) && isArrayType(t.ti.at(n.GetSpan())) {
				shared[string(n.Name)] = true
			}
		case *gnolang.SelectorExpr:
			if n, ok := x.X.(*gnolang.NameExpr); ok && isArrayType(t.ti.at(x.GetSpan())) {
				structShared[string(n.Name)] = true
			}
		case *gnolang.CallExpr, *gnolang.CompositeLitExpr, *gnolang.KeyValueExpr, *gnolang.FuncLitExpr: // a new value, in no variable
		case *gnolang.StarExpr, *gnolang.RefExpr, *gnolang.SliceExpr, *gnolang.TypeAssertExpr: // a pointer to an array is refused where it is made
		default:
			unlisted(e, kValue) // only a place in a variable can be shared
		}
	}
	type overwrite struct {
		at  gnolang.Node
		dst gnolang.Expr
		typ types.Type
	}
	var overwrites []overwrite
	assign := func(at gnolang.Node, op gnolang.Word, dst ...gnolang.Expr) {
		for _, l := range dst {
			// In a multi-value `:=` redefinition (`a, y := f()`), an already-in-scope
			// LHS variable is overwritten just like `=`.
			if l != nil && (op == gnolang.ASSIGN || op == gnolang.DEFINE && t.ti.redefines(l.GetSpan())) {
				overwrites = append(overwrites, overwrite{at, l, t.ti.at(l.GetSpan())})
			}
		}
	}
	gnolang.Transcribe(fd, func(ns []gnolang.Node, ftype gnolang.TransField, index int,
		n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
		if stage != gnolang.TRANS_ENTER {
			return n, gnolang.TRANS_CONTINUE
		}
		switch x := n.(type) {
		case *gnolang.SliceExpr:
			mark(x.X)
		case *gnolang.RefExpr:
			mark(x.X)
		case *gnolang.RangeStmt:
			mark(x.X)
			assign(x, x.Op, x.Key, x.Value)
		case *gnolang.AssignStmt:
			assign(x, x.Op, x.Lhs...)
		case *gnolang.ReturnStmt:
			// `return v` assigns the named results of the function it leaves.
			typ := fd.Type
			for _, a := range ns {
				if lit, ok := a.(*gnolang.FuncLitExpr); ok {
					typ = lit.Type
				}
			}
			if len(x.Results) > 0 {
				for i := range typ.Results {
					if r := &typ.Results[i]; r.Name != "" {
						overwrites = append(overwrites, overwrite{x, &r.NameExpr, t.ti.at(r.Type.GetSpan())})
					}
				}
			}
		case *gnolang.CallExpr: // a method's own &x.f or x.f[:] is refused, or seen by detachesField
		case *gnolang.IncDecStmt: // a number
		default:
			unlisted(n, kWrites|kHands) // only what shares or writes a place; the parts are visited
		}
		return n, gnolang.TRANS_CONTINUE
	})
	for _, x := range overwrites {
		typ := x.typ
		if isStructValue(typ) && t.detachesField(typ, map[types.Type]bool{}) {
			t.errorf(x.at.GetSpan(), addrMsg)
			continue
		}
		n, named := x.dst.(*gnolang.NameExpr)
		switch {
		case !isArrayType(typ):
			if named && structShared[string(n.Name)] && isStructValue(typ) {
				t.errorf(x.at.GetSpan(), structMsg, n.Name)
			}
		case !named, n.Name != "_" && (t.ti.isGlobal(n.GetSpan()) || shared[string(n.Name)]):
			t.errorf(x.at.GetSpan(), msg)
		}
	}
}

func cloneStrMap(m map[string]string) map[string]string {
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func intersectStrMap(a, b map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range a {
		if bv, ok := b[k]; ok && bv == v {
			out[k] = v
		}
	}
	return out
}

func unionStrMap(a, b map[string]string) map[string]string {
	out := cloneStrMap(a)
	for k, v := range b {
		out[k] = v
	}
	return out
}

func cloneSetMap(m map[string]map[string]bool) map[string]map[string]bool {
	out := make(map[string]map[string]bool, len(m))
	for k, vs := range m {
		cp := make(map[string]bool, len(vs))
		for v := range vs {
			cp[v] = true
		}
		out[k] = cp
	}
	return out
}

func unionSetMap(a, b map[string]map[string]bool) map[string]map[string]bool {
	out := cloneSetMap(a)
	for k, vs := range b {
		if out[k] == nil {
			out[k] = map[string]bool{}
		}
		for v := range vs {
			out[k][v] = true
		}
	}
	return out
}

// clearRefAliasesWrittenIn drops must-alias entries for any local variable
// assigned inside the given loop nodes (body, post, or range bindings), so the
// loop body cannot assume a pre-loop alias that a later iteration overwrites.
func (t *translator) clearRefAliasesWrittenIn(body gnolang.Body, extra ...gnolang.Node) {
	if len(t.refAlias) == 0 {
		return
	}
	dropExpr := func(e gnolang.Expr) {
		if n, ok := e.(*gnolang.NameExpr); ok && n != nil {
			delete(t.refAlias, string(n.Name))
		}
	}
	scan := func(root gnolang.Node) {
		if root == nil {
			return
		}
		gnolang.Transcribe(root, func(ns []gnolang.Node, ftype gnolang.TransField, index int,
			n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
			if stage != gnolang.TRANS_ENTER {
				return n, gnolang.TRANS_CONTINUE
			}
			switch x := n.(type) {
			case *gnolang.AssignStmt:
				for _, l := range x.Lhs {
					dropExpr(l)
				}
			case *gnolang.DeclStmt:
				for _, d := range x.Body {
					if vd, ok := d.(*gnolang.ValueDecl); ok {
						for i := range vd.NameExprs {
							delete(t.refAlias, string(vd.NameExprs[i].Name))
						}
					}
				}
			case *gnolang.RangeStmt:
				dropExpr(x.Key)
				dropExpr(x.Value)
			case *gnolang.IncDecStmt, *gnolang.CallExpr: // no pointer counts up, and one a call can change has no entry (noteRefAlias)
			case *gnolang.ValueDecl, *gnolang.SwitchStmt, *gnolang.FuncLitExpr: // seen in its DeclStmt; bindSwitchVar; lifted alone
			default:
				unlisted(n, kWrites|kBinds) // only what gives a name a value; the parts are visited
			}
			return n, gnolang.TRANS_CONTINUE
		})
	}
	for _, st := range body {
		scan(st)
	}
	for _, node := range extra {
		if e, ok := node.(gnolang.Expr); ok {
			dropExpr(e)
		} else {
			scan(node)
		}
	}
}

func hasNamedResult(fd *gnolang.FuncDecl) bool {
	if fd == nil {
		return false
	}
	for _, r := range fd.Type.Results {
		if r.Name != "" && r.Name != "_" {
			return true
		}
	}
	return false
}

// rangeBodyWritesName reports whether body assigns, inc/decs, or takes the
// address of the local variable name.
func rangeBodyWritesName(body gnolang.Body, name string) bool {
	if name == "" || name == "_" {
		return false
	}
	written := false
	check := func(e gnolang.Expr) {
		if ne, ok := e.(*gnolang.NameExpr); ok && ne != nil && string(ne.Name) == name {
			written = true
		}
	}
	for _, st := range body {
		gnolang.Transcribe(st, func(ns []gnolang.Node, ftype gnolang.TransField, index int,
			n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
			if written {
				return n, gnolang.TRANS_SKIP
			}
			if stage != gnolang.TRANS_ENTER {
				return n, gnolang.TRANS_CONTINUE
			}
			switch x := n.(type) {
			case *gnolang.AssignStmt:
				for _, l := range x.Lhs {
					check(l)
				}
			case *gnolang.IncDecStmt:
				check(x.X)
			case *gnolang.RefExpr:
				check(x.X)
			case *gnolang.RangeStmt:
				check(x.Key)
				check(x.Value)
			case *gnolang.CallExpr: // an i.M() that takes &i gives i a box, which the caller looks at
			default:
				unlisted(n, kWrites) // only what writes; the parts are visited
			}
			return n, gnolang.TRANS_CONTINUE
		})
	}
	return written
}

// forLoopFreshCells implements Go 1.22 / GnoVM per-iteration scoping for
// variables declared in a for loop's init clause (`for i := ...; ...; ...`):
// when i's address is taken or a closure captures it, the next iteration (and
// the post statement) gets a fresh heap cell holding a copy of i's value so
// post mutations cannot overwrite pointers/closures captured in earlier turns.
func (t *translator) forLoopFreshCells(b *strings.Builder, x *gnolang.ForStmt, indent string) {
	as, ok := x.Init.(*gnolang.AssignStmt)
	if !ok || as.Op != gnolang.DEFINE {
		return
	}
	for _, l := range as.Lhs {
		ne, ok := l.(*gnolang.NameExpr)
		if !ok || ne == nil || ne.Name == "_" {
			continue
		}
		name := string(ne.Name)
		if _, isStruct := t.boxedStruct[name]; isStruct {
			cell := t.cellName(name)
			if !t.locals[cell] {
				continue
			}
			// GnoVM OpForLoop (gnovm/pkg/gnolang/op_exec.go) shallow-copies
			// HeapItemValue{Value: hiv.Value} without deep-copying *StructValue,
			// so post mutations alias pointers captured in earlier iterations.
			// Refuse rather than emit a Go 1.22 deep copy that contradicts GnoVM.
			t.errorf(x.GetSpan(), "for loop variable %s of struct type whose address is taken or captured is unsupported: GnoVM shallow-copies the struct across iterations, aliasing pointers captured in earlier turns", name)
			return
		}
		if field, isBoxed := t.boxed[name]; isBoxed {
			cell := t.cellName(name)
			if !t.locals[cell] {
				continue
			}
			if typ := t.ti.at(ne.GetSpan()); typ != nil {
				switch nonNil(typ).(type) {
				case *types.Struct, *types.Array:
					t.errorf(x.GetSpan(), "for loop variable %s of struct/array type whose address is taken or captured is unsupported: GnoVM shallow-copies it across iterations, aliasing pointers captured in earlier turns", name)
					return
				}
			}
			tmp := t.fresh("Ref")
			fmt.Fprintf(b, "%svar %s: Ref\n", indent, tmp)
			fmt.Fprintf(b, "%s%s := new(%s)\n", indent, tmp, field)
			fmt.Fprintf(b, "%s%s.%s := %s.%s\n", indent, tmp, field, cell, field)
			fmt.Fprintf(b, "%s%s := %s\n", indent, cell, tmp)
			continue
		}
		if _, isArr := t.boxedArr[name]; isArr {
			cell := t.cellName(name)
			if !t.locals[cell] {
				continue
			}
			t.errorf(x.GetSpan(), "for loop variable %s of array type whose address is taken or captured is unsupported: GnoVM shallow-copies the array across iterations, aliasing pointers captured in earlier turns", name)
			return
		}
	}
}
