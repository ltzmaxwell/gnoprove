package main

import (
	"fmt"
	"go/token"
	"go/types"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
)

// What a function body is assembled from: the frames a break or a goto
// jumps to, the locals and the cells that give them a location, the
// targets an assignment writes to, and the names a closure captures.

// simpleTargets reports targets a simultaneous assignment can write to
// one after another once the values are in hand. The shapes left out --
// an addressed struct, a struct value's field, a heap-held field -- are
// rebuilt rather than assigned, and rebuilding reads the other targets.
func (t *translator) simpleTargets(lhs []gnolang.Expr) bool {
	for _, l := range lhs {
		switch e := l.(type) {
		case *gnolang.NameExpr:
			if _, boxed := t.boxedStruct[string(e.Name)]; boxed {
				return false
			}
			if _, _, boxed := t.arrBox(e); boxed {
				return false
			}
		case *gnolang.IndexExpr:
		case *gnolang.SelectorExpr:
			if isStructValue(t.ti.at(e.X.GetSpan())) || t.refStructOf(e) != "" {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func (t *translator) resultName(fd *gnolang.FuncDecl, i int) string {
	if i < len(fd.Type.Results) {
		// A named result is an identifier like any other: `exists` is a Viper
		// keyword, and the signature already mangles it.
		// A blank result is unnamed too: two `_` in one signature collide.
		if name := string(fd.Type.Results[i].Name); name != "" && name != "_" {
			return ident(name)
		}
	}
	return fmt.Sprintf("res%d", i)
}

func (t *translator) isLastStmt(fd *gnolang.FuncDecl, s gnolang.Stmt) bool {
	return len(fd.Body) > 0 && fd.Body[len(fd.Body)-1] == s
}

func writeAll(b *strings.Builder, lines []string) {
	for _, l := range lines {
		b.WriteString(l + "\n")
	}
}

// orderContract puts preconditions before postconditions, which Viper
// requires and Gno source does not.
func orderContract(lines []string) []string {
	// A clause may arrive with more than one line in it -- binding a
	// callback states both a precondition and a postcondition -- and Viper
	// wants every requires before every ensures, so they are separated
	// first. A line that does not open a clause continues the one above it.
	var flat []string
	for _, l := range lines {
		for _, part := range strings.Split(l, "\n") {
			trimmed := strings.TrimSpace(part)
			if len(flat) > 0 && !strings.HasPrefix(trimmed, "requires") && !strings.HasPrefix(trimmed, "ensures") {
				flat[len(flat)-1] += "\n" + part
				continue
			}
			flat = append(flat, trimmed)
		}
	}
	lines = flat

	var requires, ensures, rest []string
	for _, l := range lines {
		switch {
		case strings.HasPrefix(l, "requires"):
			requires = append(requires, l)
		case strings.HasPrefix(l, "ensures"):
			ensures = append(ensures, l)
		default:
			rest = append(rest, l)
		}
	}
	return append(append(requires, ensures...), rest...)
}

// dedupClauses removes repeated clauses. Several generators contribute to
// one contract (the carried globals, an invariant, a callee's field
// permissions), and a permission clause may arrive from more than one of
// them. Whitespace differs between generators, so the comparison normalizes
// it.
func dedupClauses(lines []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, l := range lines {
		key := oneBlank(l)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, l)
	}
	return out
}

// dedupAccLocations removes a repeated acc(loc, share) term from a contract.
// A lifted literal's contract draws from several generators (its entry
// globals, T119's callee-path clauses, the re-stated invariant), and two
// permissions to one location would ask more than the location has (T123).
// requires and ensures are deduplicated separately: a location appears in
// both by design.
func dedupAccLocations(lines []string) []string {
	var req, ens, rest []string
	for _, l := range lines {
		switch {
		case strings.HasPrefix(l, "requires"):
			req = append(req, l)
		case strings.HasPrefix(l, "ensures"):
			ens = append(ens, l)
		default:
			rest = append(rest, l)
		}
	}
	return append(append(dedupAccKind(req), dedupAccKind(ens)...), rest...)
}

// addTreeFieldReads grants the field read beside its tree predicate: P(f)
// is keyed on the reference f holds, so a callee that cannot read f cannot
// use the tree. A read the author wrote is kept, and a bare read is no tree.
func (t *translator) addTreeFieldReads(lines []string) []string {
	out, _ := t.treeFieldReads(lines, false, t.preds, t.predMayOwn)
	return out
}

// addAssumedTreeFieldReads is addTreeFieldReads for a contract nothing
// checks: its ensures never gains a field read the author did not write, since
// that read would promise the callee leaves the field alone. drift names them.
func (t *translator) addAssumedTreeFieldReads(lines []string) (out, drift []string) {
	return t.treeFieldReads(lines, true, t.preds, t.predMayOwn)
}

// assumedDriftMsg refuses an assumed ensures whose tree needs a field read the
// author did not write: added, it would promise a write nothing checks is absent.
func assumedDriftMsg(hops []string) string {
	return "an assumed ensures names a tree below a parameter's field (" + strings.Join(hops, ", ") +
		"); nothing checks that the callee leaves that field alone, so write the read in the ensures yourself"
}

// predMayOwn reports whether an instance of predicate p may hold a share of
// the field named field. A tree predicate holds the tree, never the field
// naming it.
func (t *translator) predMayOwn(p, field string) bool {
	return predMayOwn(p, field, t.preds, t.predAcc, map[string]bool{})
}

func predMayOwn(p, field string, preds map[string]bool, bodies map[string]predAccs, seen map[string]bool) bool {
	if treeAccLoc(p+"(x)") != "" || seen[p] {
		return false
	}
	seen[p] = true
	pa, ok := bodies[p]
	if !ok {
		// Abstract or not yet declared: an assumed contract may trade it for
		// any field, so it may hold anything.
		return true
	}
	for _, q := range heldPreds(pa.body, preds) {
		if predMayOwn(q, field, preds, bodies, seen) {
			return true
		}
	}
	accs, _ := splitAccBody(pa.body)
	for _, a := range accs {
		if strings.HasSuffix(a.loc, "."+field) {
			return true
		}
	}
	return false
}

var reCallHead = regexp.MustCompile(`\b([A-Za-z_]\w*)\(`)

// heldPreds names the predicates text may hold: every acc(P(...)) and every
// application of a declared predicate, acc or not.
func heldPreds(text string, preds map[string]bool) []string {
	var out []string
	accs, _ := splitAccBody(text)
	for _, a := range accs {
		if m := reCallHead.FindStringSubmatchIndex(a.loc); m != nil && m[0] == 0 && matchClose(a.loc, m[1]) == len(a.loc) {
			out = append(out, a.loc[m[2]:m[3]])
		}
	}
	for _, m := range reCallHead.FindAllStringSubmatch(text, -1) {
		if preds[m[1]] {
			out = append(out, m[1])
		}
	}
	return out
}

// treeFieldReads: a field a predicate instance in the same clause set may
// hold (mayOwn) gets no share on top, as for a field the author named.
func (t *translator) treeFieldReads(lines []string, assumed bool, declared map[string]bool, mayOwn func(p, field string) bool) (out, drift []string) {
	// held is keyed on the field name, not the spelling: x.t and y.t may be
	// one location, and a share on top of a whole one asks more than it has.
	held := map[string]map[string]bool{"requires": {}, "ensures": {}}
	preds := map[string][]string{}
	kindOf := func(l string) string {
		if strings.HasPrefix(l, "requires") {
			return "requires"
		}
		if strings.HasPrefix(l, "ensures") {
			return "ensures"
		}
		return ""
	}
	for _, l := range lines {
		kind := kindOf(l)
		if kind == "" {
			continue
		}
		// Any acc names a held location, guarded or not: a share added on
		// top of a guarded whole one asks more than the location has.
		if _, body, ok := splitClauseLine(l); ok {
			accs, _ := splitAccBody(body)
			for _, a := range accs {
				held[kind][fieldName(a.loc)] = true
			}
			preds[kind] = append(preds[kind], heldPreds(body, declared)...)
		}
	}
	add := map[int][]string{}
	for _, pass := range []string{"requires", "ensures"} {
		for i, l := range lines {
			if kindOf(l) == pass {
				var d []string
				add[i], d = t.treeLineReads(l, pass, held, assumed, func(hop string) bool {
					return slices.ContainsFunc(preds[pass], func(p string) bool { return mayOwn(p, fieldName(hop)) })
				})
				drift = append(drift, d...)
			}
		}
	}
	out = make([]string, 0, len(lines))
	for i, l := range lines {
		if len(add[i]) > 0 {
			// The read comes first: acc(Tree(f)) names f, and Viper
			// evaluates the conjuncts left to right.
			if _, body, ok := splitClauseLine(l); ok {
				l = clausePrefix(l) + strings.Join(add[i], " && ") + " && " + body
			}
		}
		out = append(out, l)
	}
	return out, drift
}

// fieldName is the last field a location names: what held is keyed on.
func fieldName(loc string) string {
	return loc[strings.LastIndex(loc, ".")+1:]
}

// treeLineReads is the field reads one clause line's tree accs need. An
// assumed ensures gets none: each un-held hop is drift, for the author to write.
func (t *translator) treeLineReads(l, kind string, held map[string]map[string]bool, assumed bool, predHeld func(hop string) bool) (add, drift []string) {
	for _, c := range treeConjuncts(l) {
		if !c.acc {
			continue
		}
		loc := treeAccLoc(c.tok.loc)
		if loc == "" {
			continue
		}
		// Any positive share reads the reference; the author's own
		// share is never raised, and an owned reference is owed whole.
		share := "1/4"
		switch c.tok.share {
		case "", "write", "1":
			share = ""
		}
		for _, hop := range fieldHops(loc) {
			if held[kind][fieldName(hop)] || t.adtDestructor(hop) || strings.HasPrefix(hop, "globals()") || predHeld(hop) {
				continue
			}
			if assumed && kind == "ensures" {
				drift = append(drift, hop)
				continue
			}
			held[kind][fieldName(hop)] = true
			add = append(add, accTerm(hop, share))
		}
	}
	return add, drift
}

// treeConj is one top-level conjunct of a clause line, named when it is a
// standalone acc(...) term.
type treeConj struct {
	acc bool
	tok accToken
}

// treeConjuncts splits one clause line at its top-level && signs.
func treeConjuncts(l string) []treeConj {
	prefix, body, ok := splitClauseLine(l)
	if !ok || prefix == "" {
		return nil
	}
	var out []treeConj
	for _, c := range topConjuncts(body) {
		if t, ok := accConjunct(strings.TrimSpace(c)); ok {
			out = append(out, treeConj{acc: true, tok: t})
			continue
		}
		out = append(out, treeConj{})
	}
	return out
}

// fieldHops is a field path and every field on the way in: each hop is a
// reference the body reads to reach the tree.
func fieldHops(loc string) []string {
	depth := 0
	var out []string
	for i := 0; i < len(loc); i++ {
		switch loc[i] {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		case '.':
			// A prefix with no dot is the variable itself, not a field.
			if depth == 0 && i > 0 && strings.Contains(loc[:i], ".") {
				out = append(out, loc[:i])
			}
		}
	}
	if len(out) == 0 && !strings.Contains(loc, ".") {
		return nil
	}
	return append(out, loc)
}

// treeAccLoc is the reference a tree or set predicate's acc names, "" when
// the location is not one.
func treeAccLoc(loc string) string {
	for _, p := range []string{"Tree(", "MapTree(", "BTree(", "ASet("} {
		if strings.HasPrefix(loc, p) && strings.HasSuffix(loc, ")") {
			return strings.TrimSpace(loc[len(p) : len(loc)-1])
		}
	}
	return ""
}

// topConjuncts splits a clause body at its top-level && signs.
func topConjuncts(body string) []string {
	var out []string
	depth, start := 0, 0
	for i := 0; i < len(body); i++ {
		switch body[i] {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		case '&':
			if depth == 0 && strings.HasPrefix(body[i:], "&&") {
				out = append(out, body[start:i])
				start = i + 2
				i++
			}
		}
	}
	return append(out, body[start:])
}

// accConjunct reports whether one top-level conjunct is an acc(...) term.
func accConjunct(c string) (accToken, bool) {
	if !strings.HasPrefix(c, "acc(") || matchClose(c, 4) != len(c) {
		return accToken{}, false
	}
	loc, share := splitAcc(c)
	return accToken{text: c, loc: loc, share: share}, true
}

// dedupAccKind rewrites the pure acc-conjunction lines of one kind, keeping
// only the strongest term for each location. A line carrying anything else
// (a forall, a length fact) is left as written.
func dedupAccKind(lines []string) []string {
	best := map[string]string{}
	keepAt := map[string]int{}
	type pt struct{ loc, share string }
	parsed := make([][]pt, len(lines))
	for i, l := range lines {
		terms, ok := pureAccTerms(l)
		if !ok {
			continue
		}
		for _, t := range terms {
			parsed[i] = append(parsed[i], pt{t.loc, t.share})
			if cur, seen := best[t.loc]; !seen || shareRank(t.share) > shareRank(cur) {
				best[t.loc] = t.share
				keepAt[t.loc] = i
			}
		}
	}
	var out []string
	for i, l := range lines {
		terms, ok := pureAccTerms(l)
		if !ok {
			out = append(out, l)
			continue
		}
		var kept []string
		for _, t := range terms {
			if best[t.loc] == t.share && keepAt[t.loc] == i {
				kept = append(kept, t.text)
			}
		}
		if len(kept) == len(terms) {
			out = append(out, l)
			continue
		}
		if len(kept) > 0 {
			out = append(out, clausePrefix(l)+strings.Join(kept, " && "))
		}
	}
	return out
}

// accToken is one acc(loc, share) term of a clause line.
type accToken struct {
	text  string
	loc   string
	share string
}

// unguarded is the ticket inside `(base != null ==> acc(base.f))`, or term.
func unguarded(term string) string {
	in, ok := strings.CutPrefix(term, "(")
	if !ok || matchClose(term, 1) != len(term) {
		return term
	}
	base, acc, ok := strings.Cut(in[:len(in)-1], " != null ==> ")
	if !ok || !strings.HasPrefix(acc, "acc("+base+".") {
		return term
	}
	return acc
}

// pureAccTerms reports whether a clause line is only a conjunction of acc
// terms, each perhaps guarded by its own object, and returns them.
func pureAccTerms(l string) ([]accToken, bool) {
	_, body, ok := splitClauseLine(l)
	if !ok {
		return nil, false
	}
	var accs []accToken
	for _, c := range topConjuncts(body) {
		c = strings.TrimSpace(c)
		text := unguarded(c)
		if !strings.HasPrefix(text, "acc(") || matchClose(text, 4) != len(text) {
			return nil, false
		}
		loc, share := splitAcc(text)
		accs = append(accs, accToken{text: c, loc: loc, share: share})
	}
	if len(accs) == 0 {
		return nil, false
	}
	return accs, true
}

// splitClauseLine splits a contract clause into its keyword and body.
func splitClauseLine(l string) (prefix, body string, ok bool) {
	for _, p := range []string{"requires", "ensures"} {
		if strings.HasPrefix(l, p) {
			return p, strings.TrimSpace(strings.TrimPrefix(l, p)), true
		}
	}
	return "", "", false
}

// splitAccBody walks a clause body and returns its acc(...) terms plus the
// text around them.
func splitAccBody(body string) ([]accToken, []string) {
	var accs []accToken
	var segs []string
	var b strings.Builder
	for i := 0; i < len(body); {
		if strings.HasPrefix(body[i:], "acc(") {
			end := matchClose(body, i+4)
			if end < 0 {
				b.WriteString(body[i:])
				break
			}
			segs = append(segs, b.String())
			b.Reset()
			text := body[i:end]
			loc, share := splitAcc(text)
			accs = append(accs, accToken{text: text, loc: loc, share: share})
			i = end
			continue
		}
		b.WriteByte(body[i])
		i++
	}
	segs = append(segs, b.String())
	return accs, segs
}

// matchClose returns the index just past the ) that closes the ( at start-1,
// or -1 if none does.
func matchClose(s string, start int) int {
	depth := 1
	for i := start; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return i + 1
			}
		}
	}
	return -1
}

// splitAcc splits one acc(...) term into its location and share.
func splitAcc(text string) (loc, share string) {
	inner := text[4 : len(text)-1] // drop "acc(" and the closing ")"
	depth := 0
	for i := 0; i < len(inner); i++ {
		switch inner[i] {
		case '(':
			depth++
		case ')':
			depth--
		case ',':
			if depth == 0 {
				return strings.TrimSpace(inner[:i]), strings.TrimSpace(inner[i+1:])
			}
		}
	}
	return strings.TrimSpace(inner), ""
}

// shareRank orders permission shares so a full share wins over a half.
func shareRank(s string) int {
	switch s {
	case "":
		return 3
	case "wildcard":
		return 2
	case "1/2", "1/4":
		return 1
	}
	return 0
}

// clausePrefix returns the keyword that opens a clause line.
func clausePrefix(l string) string {
	if strings.HasPrefix(l, "requires") {
		return "requires "
	}
	if strings.HasPrefix(l, "ensures") {
		return "ensures "
	}
	return ""
}

// assignedParams lists the parameters a function assigns to. Viper's
// parameters are immutable, so those get a local copy, and the contract keeps
// referring to the value that was passed in.
func (t *translator) assignedParams(fd *gnolang.FuncDecl) []string {
	params := map[string]bool{}
	for _, p := range fd.Type.Params {
		params[string(p.Name)] = true
	}
	if fd.IsMethod {
		params[string(fd.Recv.Name)] = true
	}
	// A blank parameter is no variable: `_ = x` in the body assigns nothing.
	delete(params, "_")
	delete(params, "")
	var found []string
	seen := map[string]bool{}
	note := func(name string) {
		if params[name] && !seen[name] {
			seen[name] = true
			found = append(found, name)
		}
	}

	// At any depth: an assignment inside a loop or a switch still makes the
	// parameter mutable, and Viper's parameters are not.
	gnolang.Transcribe(fd, func(ns []gnolang.Node, ftype gnolang.TransField, index int,
		n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
		if stage != gnolang.TRANS_ENTER {
			return n, gnolang.TRANS_CONTINUE
		}
		// x++ assigns x (or rebuilds the value x.f sits in) as x = x + 1 does.
		var lhs []gnolang.Expr
		switch st := n.(type) {
		case *gnolang.IncDecStmt:
			lhs = []gnolang.Expr{st.X}
		case *gnolang.AssignStmt:
			lhs = st.Lhs
		case *gnolang.RangeStmt:
			lhs = writeTargets(st)
		default:
			return n, gnolang.TRANS_CONTINUE
		}
		for _, l := range lhs {
			note(t.assignedRoot(l))
		}
		return n, gnolang.TRANS_CONTINUE
	})
	return found
}

// assignedRoot names the variable an assignment to l assigns: l itself,
// or the struct value (or array) a field or element write rebuilds; ""
// when the write goes through a reference instead.
func (t *translator) assignedRoot(l gnolang.Expr) string {
	// Keep 1D slice/map `s[i] = e` top-level behavior for assignedParams
	// while recursing strictly through value containers (arrays/structs)
	// for nested targets like `a[0][0] = e`, `a[0].V = e`, `v.a[0][0] = e`.
	if ix, ok := l.(*gnolang.IndexExpr); ok {
		if n, ok := ix.X.(*gnolang.NameExpr); ok {
			return string(n.Name)
		}
	}
	return t.assignedValueRoot(l)
}

func (t *translator) assignedValueRoot(l gnolang.Expr) string {
	switch target := l.(type) {
	case *gnolang.NameExpr:
		return string(target.Name)
	case *gnolang.IndexExpr:
		if t.ti != nil && isArrayType(t.ti.at(target.X.GetSpan())) {
			return t.assignedValueRoot(target.X)
		}
	case *gnolang.SelectorExpr:
		if t.ti != nil && isStructValue(t.ti.at(target.X.GetSpan())) {
			return t.assignedValueRoot(target.X)
		}
	case *gnolang.StarExpr: // through a pointer
	default:
		unlisted(l, kAny) // nothing else is a place to write to
	}
	return ""
}

// writeTargets lists what a statement writes to: the left of `=` and `op=`
// (not `:=`, which declares), and the operand of `++`/`--`.
func writeTargets(n gnolang.Node) []gnolang.Expr {
	switch st := n.(type) {
	case *gnolang.IncDecStmt:
		return []gnolang.Expr{st.X}
	case *gnolang.AssignStmt:
		if st.Op != gnolang.DEFINE {
			return st.Lhs
		}
	case *gnolang.RangeStmt:
		if st.Op == gnolang.ASSIGN { // `for k, v = range xs` writes k and v
			var out []gnolang.Expr
			for _, e := range []gnolang.Expr{st.Key, st.Value} {
				if e != nil {
					out = append(out, e)
				}
			}
			return out
		}
	case *gnolang.CallExpr: // delete and copy write behind a reference; &x, x[:] and x.M() give x a cell
	default:
		unlisted(n, kWrites) // nothing else writes
	}
	return nil
}

// capturedWrite is assignedRoot for a capture: the variable a write rebinds,
// counting a field or element write only on a struct value or an array,
// since through a slice, map or pointer it writes the heap instead.
func (t *translator) capturedWrite(l gnolang.Expr) *gnolang.NameExpr {
	name := t.assignedRoot(l)
	if name == "" || name == "_" {
		return nil
	}
	root, ok := rootExpr(l).(*gnolang.NameExpr)
	if !ok || string(root.Name) != name {
		return nil
	}
	if _, plain := l.(*gnolang.NameExpr); !plain {
		typ := t.ti.at(root.GetSpan())
		if !isStructValue(typ) && !isArrayType(typ) {
			return nil
		}
	}
	return root
}

// pushFrame opens a construct break can leave; loop also gives it the
// continue label. Go's break leaves the innermost loop or switch, continue
// the innermost loop, which is what frameFor walks the stack for.
func (t *translator) pushFrame(loop bool) *branchFrame {
	t.labelCount++
	f := &branchFrame{brk: fmt.Sprintf("brk%d", t.labelCount)}
	if loop {
		f.cont = fmt.Sprintf("cont%d", t.labelCount)
	}
	t.frames = append(t.frames, f)
	return f
}

// aliases is a copy of where the pointers lead now.
func (t *translator) aliases() aliasState {
	return aliasState{cloneStrMap(t.refAlias), cloneSetMap(t.refAliasGlobal), cloneStrMap(t.boxAlias)}
}

// mergeJumps adds, at a label, what the pointers named at each jump to it.
func (t *translator) mergeJumps(from []aliasState) {
	for _, a := range from {
		t.refAlias = intersectStrMap(t.refAlias, a.ref)
		t.refAliasGlobal = unionSetMap(t.refAliasGlobal, a.global)
		t.boxAlias = unionStrMap(a.box, t.boxAlias)
	}
}

func (t *translator) popFrame() { t.frames = t.frames[:len(t.frames)-1] }

func (t *translator) frameFor(continuing bool) *branchFrame {
	for i := len(t.frames) - 1; i >= 0; i-- {
		if continuing && t.frames[i].cont != "" {
			return t.frames[i]
		}
		if !continuing && t.frames[i].brk != "" {
			return t.frames[i]
		}
	}
	return nil
}

// declare emits a local declaration unless the name is already in scope: Go's
// := re-uses a name that is already declared, as long as one on the left is
// new, and Viper has no redeclaration.
// defineBoxedStruct creates the heap object standing for an addressed struct
// variable. Its initialiser may be a literal, another struct value, or
// nothing at all, in which case the fields take Go's zero values.
func (t *translator) defineBoxedStruct(b *strings.Builder, indent, name, key string,
	init gnolang.Expr, pre *[]string, fresh bool,
) {
	cell := t.cellName(name)
	fields := t.fields[key]
	values := make([]string, len(fields))
	for i, f := range fields {
		if values[i] = t.fieldZero(f); values[i] == "" {
			values[i] = zeroValue(f.viper)
		}
		if values[i] == "" {
			t.errorf(gnolang.Span{}, "zero-initializing addressed struct %s is unsupported: no zero value for field %s", key, f.name)
			return
		}
	}
	switch rhs := init.(type) {
	case nil:
	case *gnolang.CompositeLitExpr:
		values = t.literalValues(rhs, key, fields, pre, indent)
	default:
		from := t.expr(init, pre, indent)
		// A struct held as a heap object (x.f for a field whose address is
		// taken) is read through its heap fields, not ADT destructors.
		if sel, ok := init.(*gnolang.SelectorExpr); ok && t.refStructOf(sel) != "" {
			values = t.fieldsOfValue(from, key, true)
			break
		}
		for i, f := range fields {
			values[i] = fmt.Sprintf("%s.%s", from, destructor(key, f.name))
		}
	}
	writeAll(b, *pre)
	*pre = nil
	// A captured box lives at the closure's environment, and any other box
	// that already exists keeps its identity: a pointer or a closure that
	// took it earlier must see the write, not a fresh object.
	loc, captured := t.boxCell[name]
	if !captured {
		if fresh || !t.locals[cell] {
			t.storeBoxedStruct(b, indent, cell, key, values)
			return
		}
		loc = cell
	}
	t.storeIntoBox(b, indent, loc, key, values)
}

// storeIntoBox writes a struct value's fields into an existing box. The box
// keeps its identity, which is what an address taken elsewhere aliases.
func (t *translator) storeIntoBox(b *strings.Builder, indent, loc, key string, values []string) {
	owner := t.heapOwner(key)
	var stores []string
	for i, f := range t.fields[key] {
		if i >= len(values) {
			break
		}
		slot := fmt.Sprintf("%s.%s_%s", loc, owner, f.name)
		if f.cell != "" {
			slot += "." + f.cell // the value, not the cell it sits in
		}
		v := values[i]
		if i > 0 && strings.ContainsAny(v, ".(") { // it may read a field written above
			v = t.fresh(f.viper)
			t.locals[v], t.types[v] = true, f.viper
			fmt.Fprintf(b, "%svar %s: %s\n%s%s := %s\n", indent, v, f.viper, indent, v, values[i])
		}
		stores = append(stores, fmt.Sprintf("%s%s := %s\n", indent, slot, v))
	}
	for _, s := range stores {
		b.WriteString(s)
	}
}

// noteBoxAlias remembers that a pointer local names an addressed struct's
// box, so a statement reaching the box's fields through the pointer reopens
// a closure that holds them, not just one naming the struct itself.
func (t *translator) noteBoxAlias(lhs, rhs gnolang.Expr) {
	target, ok := lhs.(*gnolang.NameExpr)
	if !ok || target.Name == "_" {
		return
	}
	name := string(target.Name)
	switch x := rhs.(type) {
	case *gnolang.RefExpr:
		if n, ok := x.X.(*gnolang.NameExpr); ok {
			if _, boxed := t.boxedStruct[string(n.Name)]; boxed {
				t.boxAlias[name] = string(n.Name)
				return
			}
		}
	case *gnolang.NameExpr:
		if box, ok := t.boxAlias[string(x.Name)]; ok {
			t.boxAlias[name] = box
			return
		}
	default:
		unlisted(rhs, 0) // forgotten: a closure that holds the fields stays shut, and the proof fails
	}
	delete(t.boxAlias, name)
}

// noteRefAlias remembers p := &s of a struct-valued package variable: p is
// the variable's location, and a field write through p needs its permissions.
func (t *translator) noteRefAlias(lhs, rhs gnolang.Expr) {
	t.noteGlobalAlias(lhs, rhs)
	n, ok := lhs.(*gnolang.NameExpr)
	if !ok || n.Name == "_" {
		return
	}
	name := string(n.Name)
	ref, ok := rhs.(*gnolang.RefExpr)
	if !ok {
		delete(t.refAlias, name)
		delete(t.refAliasGlobal, name)
		return
	}
	g, ok := ref.X.(*gnolang.NameExpr)
	if !ok || t.locals[string(g.Name)] || !t.ti.isGlobal(g.GetSpan()) {
		delete(t.refAlias, name)
		delete(t.refAliasGlobal, name)
		return
	}
	v, ok := t.ti.pkg.Scope().Lookup(string(g.Name)).(*types.Var)
	if !ok || !isStructValue(v.Type()) {
		delete(t.refAlias, name)
		delete(t.refAliasGlobal, name)
		return
	}
	if _, written := t.globals[string(g.Name)]; !written {
		delete(t.refAlias, name)
		delete(t.refAliasGlobal, name)
		return
	}
	// If the local itself is boxed (addressed or mutated by a closure), it
	// can change indirectly, so never record it as a must-alias in refAlias.
	if _, boxed := t.boxed[name]; boxed {
		delete(t.refAlias, name)
	} else {
		t.refAlias[name] = t.globalSlot(string(g.Name))
	}
	t.refAliasGlobal[name] = map[string]bool{string(g.Name): true}
}

func (t *translator) storeBoxedStruct(b *strings.Builder, indent, cell, key string, values []string) {
	if !t.locals[cell] {
		t.locals[cell] = true
		t.types[cell] = "Ref"
		fmt.Fprintf(b, "%svar %s: Ref\n", indent, cell)
	}
	for _, line := range t.allocStruct(cell, key, values, indent) {
		b.WriteString(line + "\n")
	}
}

// boxCopy gives an addressed variable a fresh cell holding a copy of v, the
// value just bound for it: a range variable each iteration, a call's result.
func (t *translator) boxCopy(b *strings.Builder, indent, name, v string) {
	if key, ok := t.boxedStruct[name]; ok {
		fields := t.fields[key]
		values := make([]string, len(fields))
		for i, f := range fields {
			values[i] = fmt.Sprintf("%s.%s", v, destructor(key, f.name))
		}
		if loc, ok := t.boxCell[name]; ok {
			t.storeIntoBox(b, indent, loc, key, values)
			return
		}
		t.storeBoxedStruct(b, indent, t.cellName(name), key, values)
		return
	}
	field, ok := t.boxed[name]
	if !ok {
		return
	}
	cell := t.cellName(name)
	if !t.locals[cell] {
		t.locals[cell], t.types[cell] = true, "Ref"
		fmt.Fprintf(b, "%svar %s: Ref\n", indent, cell)
	}
	fmt.Fprintf(b, "%s%s := new(%s)\n%s%s.%s := %s\n", indent, cell, field, indent, cell, field, v)
	writeAll(b, t.stamp(cell, indent))
}

// assignTarget translates the left of an assignment and refuses anything
// call-shaped. A package-level variable is a function here, and `f() := e`
// is not a parse error we should hand to the backend: it costs the file.
func (t *translator) assignTarget(l gnolang.Expr, pre *[]string, indent string) (string, bool) {
	if t.refuseChainCoinsMutation(l) || t.refuseCallbackAssign(l) {
		return "", false
	}
	if name, ok := l.(*gnolang.NameExpr); ok {
		if _, written := t.globals[string(name.Name)]; written && !t.locals[string(name.Name)] {
			if t.ti.isLocalVar(name.GetSpan()) {
				t.errorf(l.GetSpan(), "%s is a variable of this function here and the package's elsewhere, which is unsupported: rename the variable", name.Name)
				return "", false
			}
			t.touchGlobal(string(name.Name), true)
			return t.globalSlot(string(name.Name)), true
		}
	}
	// The old value is overwritten, not read: no range for it.
	saved := t.writeAt
	t.writeAt = l
	out := t.expr(l, pre, indent)
	t.writeAt = saved
	if strings.HasSuffix(out, "()") {
		// A package-level variable nothing assigns is a value with no
		// location. Reaching here means the pre-pass missed a write.
		t.errorf(l.GetSpan(), "assigning to a package-level variable is unsupported")
		return "", false
	}
	return out, true
}

// ghostStmt translates an annotation that sits among statements. A loop
// invariant is a specification like any other, so it goes through the ghost
// language; fold, unfold and assert are Viper's own and pass through.
// ghostScope is scopeFor, plus a lifted literal's parameters, which no
// declared signature names: a ghost statement must read the local copy a
// parameter the literal assigns is renamed to, not the parameter.
func (t *translator) ghostScope(fd *gnolang.FuncDecl) *specScope {
	sc := t.scopeFor(fd)
	for n, typ := range t.ghostCtx {
		if _, ok := sc.names[n]; !ok && typ != nil {
			sc.names[n] = typ
		}
	}
	if fd == nil || fd.Name != "" || t.lifting == 0 {
		return sc
	}
	for _, p := range fd.Type.Params {
		if _, ok := sc.names[string(p.Name)]; !ok && p.Name != "" && p.Name != "_" {
			sc.names[string(p.Name)] = t.ti.at(p.Type.GetSpan())
		}
	}
	return sc
}

// ghostStmt is one body ghost line. A nopanic body may not assume or
// inhale, however the line is spelled, so the emitted text is scanned by
// token and any raw text has its calls recorded (U2, F9).
func (t *translator) ghostStmt(clause string, fd *gnolang.FuncDecl) string {
	out, recorded := t.ghostStmtInner(clause, fd)
	if out != "" && !recorded {
		t.noteEmittedGhostStmt(out, fd)
		t.noteGhostCalls(out, fd)
	}
	if t.nopanicOn() && out != "" {
		if kw := ghostKeyword(out); kw != "" {
			t.nopanicRefuse(fd.GetSpan(), kw)
			return ""
		}
		t.nopanicNoteLine(out, rawGhostClause(clause), fd)
	}
	return out
}

// ghostKeyword names an assume or inhale token anywhere in emitted text.
func ghostKeyword(text string) string {
	for _, f := range strings.FieldsFunc(text, func(r rune) bool {
		return !(r == '_' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9')
	}) {
		if f == "assume" || f == "inhale" {
			return f
		}
	}
	return ""
}

// strayInvariant: Viper takes an invariant after a label for the label's, which
// nothing checks, and a loop that is left early ends in one.
func strayInvariant(clause string) string {
	return fmt.Sprintf("in `%s`: unsupported: an invariant that stands above no loop is checked by nobody: write assert", clause)
}

func (t *translator) ghostStmtInner(clause string, fd *gnolang.FuncDecl) (string, bool) {
	// `after <stmt>` is an ordinary ghost statement with a placement mark.
	// Translate what follows, and keep the mark for block() to act on.
	if rest, ok := cutSpecKW(clause, "after"); ok {
		if rest == "" {
			t.errorf(fd.GetSpan(), "in `%s`: expected a ghost statement after after", clause)
			return "", false
		}
		if _, dup := cutSpecKW(rest, "after"); dup {
			t.errorf(fd.GetSpan(), "in `%s`: duplicate `after` in ghost statement", clause)
			return "", false
		}
		return "after " + t.ghostStmt(rest, fd), true
	}
	// `raw <viper>` is the explicit escape hatch; forbid unclosed block
	// comments so a single line cannot comment out the generated method body.
	// Raw control-flow / unbalanced braces remain allowed under explicit `raw`
	// (recorded on PREMISES and rejected by -strict-ai).
	if rest, ok := cutSpecKW(clause, "raw"); ok {
		if rest == "" {
			t.errorf(fd.GetSpan(), "in `%s`: expected Viper statement after raw", clause)
			return "", false
		}
		if hasUnclosedBlockComment(rest) {
			t.errorf(fd.GetSpan(), "in `%s`: unclosed block comment in raw ghost statement", clause)
			return "", false
		}
		if _, inv := cutSpecKW(strings.TrimSpace(stripViperComments(rest)), "invariant"); inv && !t.aboveLoop {
			t.errorf(fd.GetSpan(), "%s", strayInvariant(clause))
			return "", false
		}
		whole := rest
		if t.rawWhole != nil {
			whole = *t.rawWhole
		}
		if why := goesOn(whole, false); why != "" {
			t.errorf(fd.GetSpan(), "in `%s`: %s", clause, why)
			return "", false
		}
		t.rawTexts = append(t.rawTexts, rest)
		t.noteUserRawViper("raw stmt: " + rest)
		return rest, false
	}
	if _, inv := cutSpecKW(strings.TrimSpace(stripViperComments(clause)), "invariant"); inv && !t.aboveLoop {
		t.errorf(fd.GetSpan(), "%s", strayInvariant(clause))
		return "", false
	}
	// `label L` names this point for old[L](e) further down.
	if l, ok := cutSpecKW(clause, "label"); ok {
		if l == "" || !token.IsIdentifier(l) {
			t.errorf(fd.GetSpan(), "in `%s`: expected a valid identifier label name", clause)
			return "", false
		}
		t.labelAt[l] = t.ruleLine
		return "label " + ident(l), false
	}
	for _, kw := range []string{"invariant", "decreases", "fold", "unfold", "assert", "assume", "inhale", "exhale"} {
		trimmed, ok := cutSpecKW(clause, kw)
		if !ok {
			continue
		}
		if trimmed == "" {
			if kw == "decreases" {
				return "decreases", false
			}
			t.errorf(fd.GetSpan(), "in `%s`: expected an expression after %s", clause, kw)
			return "", false
		}
		if kw == "decreases" && (trimmed == "*" || trimmed == "_") {
			return "decreases " + trimmed, false
		}
		var out, err string
		if kw == "decreases" || kw == "fold" || kw == "unfold" {
			out, err = t.specStmt(trimmed, t.ghostScope(fd), fd)
		} else {
			sc := t.ghostScope(fd)
			sc.given = kw == "assume" || kw == "inhale"
			out, err = t.specBoolStmt(trimmed, sc, fd)
		}
		if err != "" {
			t.errorf(fd.GetSpan(), "in `%s`: %s", clause, err)
			return "", false
		}
		if (kw == "fold" || kw == "unfold") && !t.validPredApp(out) {
			t.errorf(fd.GetSpan(), "in `%s`: %s target must be a predicate application, got `%s`", clause, kw, trimmed)
			return "", false
		}
		t.ghostPremise(kw, trimmed, fd)
		return kw + " " + out, kw == "assume" || kw == "inhale"
	}
	if hasUnclosedBlockComment(clause) {
		t.errorf(fd.GetSpan(), "in `%s`: unclosed block comment in ghost statement", clause)
		return "", false
	}
	if hasUnbalancedBraces(stripViperComments(clause)) {
		t.errorf(fd.GetSpan(), "in `%s`: unbalanced braces in ghost statement", clause)
		return "", false
	}
	if why := goesOn(clause, false); why != "" {
		t.errorf(fd.GetSpan(), "in `%s`: %s", clause, why)
		return "", false
	}
	t.rawTexts = append(t.rawTexts, clause)
	t.noteUserRawViper("raw stmt: " + clause)
	return t.rawStmt(clause, fd), false
}

// condition translates a test, and refuses to emit nothing: an expression
// that came out empty would silently become `if ()`, which is not a program.
func (t *translator) condition(e gnolang.Expr, pre *[]string, indent string) string {
	out := t.expr(e, pre, indent)
	if strings.TrimSpace(out) == "" {
		t.errorf(e.GetSpan(), "this condition did not translate to anything")
		return "false"
	}
	return out
}

// allocCell gives an addressed variable its heap cell, once. Returns true
// when the variable is boxed, so the caller writes through the cell instead
// of declaring a plain local.
func (t *translator) allocCell(b *strings.Builder, indent, name string, span gnolang.Span) bool {
	field, boxed := t.boxed[name]
	if !boxed {
		return false
	}
	cell := t.cellName(name)
	var obj types.Object
	if t.ti != nil {
		obj = t.ti.objectAt(span)
	}
	if t.locals[cell] {
		// Same Go variable re-appearing in `x, err := ...` keeps its cell;
		// a distinct shadowed variable in a sibling branch (e.g. switch cases)
		// needs its own cell allocation on that path.
		if obj == nil || t.cellAllocObj[obj] {
			return true
		}
		if t.cellAllocObj == nil {
			t.cellAllocObj = map[types.Object]bool{}
		}
		t.cellAllocObj[obj] = true
		fmt.Fprintf(b, "%s%s := new(%s)\n", indent, cell, field)
		writeAll(b, t.stamp(cell, indent))
		return true
	}
	t.locals[cell] = true
	t.types[cell] = "Ref"
	if obj != nil {
		if t.cellAllocObj == nil {
			t.cellAllocObj = map[types.Object]bool{}
		}
		t.cellAllocObj[obj] = true
	}
	fmt.Fprintf(b, "%svar %s: Ref\n%s%s := new(%s)\n", indent, cell, indent, cell, field)
	writeAll(b, t.stamp(cell, indent))
	return true
}

func (t *translator) declare(b *strings.Builder, indent, name, typ string) {
	if t.locals[name] {
		// Two sibling Gno scopes, one Viper name, two types. Viper has one
		// scope per method, so keeping the first would send the second
		// block's values to a variable that cannot hold them -- and a
		// wrong type is worse than a function this cannot translate.
		if was := t.types[name]; was != "" && typ != "" && was != typ {
			t.conflict = fmt.Sprintf("%s is declared as both %s and %s, and Viper has one scope per method", name, was, typ)
		}
		return
	}
	t.locals[name] = true
	t.types[name] = typ
	// The callers pass the Viper spelling: a Gno `fold` or `set` is already
	// mangled, and mangling it twice would rename it again (hq0_g -> hq0_g_g).
	fmt.Fprintf(b, "%svar %s: %s\n", indent, name, typ)
}

// rebuildValue makes the value a struct-value assignment leaves behind, and
// names what to store it in. An ADT has no locations, so setting a field
// means building the whole value again; a nested field means building every
// value on the way out, since each one is read with a destructor.
func (t *translator) rebuildValue(sel *gnolang.SelectorExpr, rhs string, pre *[]string, indent string) (target, value string) {
	// A package-level variable of an imported package has no location in
	// this encoding: its value is an abstract function, and the VM's own
	// readonly check is what rejects the write.
	if x, ok := sel.X.(*gnolang.SelectorExpr); ok && t.ti.isPackage(x.X.GetSpan()) {
		pkg := ""
		if n, ok := x.X.(*gnolang.NameExpr); ok {
			pkg = string(n.Name)
		}
		t.errorf(sel.GetSpan(), "unsupported: assigning a field of the imported package-level variable %s.%s: it is readonly here and has no location in this encoding", pkg, x.Sel)
		return "", ""
	}
	base := t.selectorBase(sel.X, pre, indent)
	owner := t.ownerOf(sel)
	args := make([]string, 0, len(t.fields[owner]))
	for _, f := range t.fields[owner] {
		if f.name == string(sel.Sel) {
			args = append(args, rhs)
			continue
		}
		args = append(args, fmt.Sprintf("%s.%s", base, destructor(owner, f.name)))
	}
	value = fmt.Sprintf("%s(%s)", ctorName(owner), strings.Join(args, ", "))

	// The base is itself a field of a value or an array element: rebuild outward.
	if inner, ok := sel.X.(*gnolang.SelectorExpr); ok && isStructValue(t.ti.at(inner.X.GetSpan())) && !t.boxedBase(inner) {
		return t.rebuildValue(inner, value, pre, indent)
	}
	if ix, ok := sel.X.(*gnolang.IndexExpr); ok && t.isArrayExpr(ix.X) {
		return t.rebuildArray(ix, value, pre, indent)
	}
	return base, value
}

func (t *translator) rebuildArray(ix *gnolang.IndexExpr, elemVal string, pre *[]string, indent string) (target, value string) {
	if t.nopanicOn() {
		t.nopanicRefuse(ix.GetSpan(), "index")
		return "", ""
	}
	arr := t.expr(ix.X, pre, indent)
	idx := t.expr(ix.Index, pre, indent)
	updated := fmt.Sprintf("%s[%s := %s]", arr, idx, elemVal)
	if inner, ok := ix.X.(*gnolang.IndexExpr); ok && t.isArrayExpr(inner.X) {
		return t.rebuildArray(inner, updated, pre, indent)
	}
	if sel, ok := ix.X.(*gnolang.SelectorExpr); ok && isStructValue(nonNil(t.ti.at(sel.X.GetSpan()))) && !t.boxedBase(sel) {
		return t.rebuildValue(sel, updated, pre, indent)
	}
	return arr, updated
}

// pointeeStruct names the struct an expression points at, or "" when it is
// not a pointer to one we know the fields of.
func (t *translator) pointeeStruct(e gnolang.Expr) string {
	ptr, ok := nonNil(t.ti.at(e.GetSpan())).(*types.Pointer)
	if !ok {
		return ""
	}
	key := t.structKeyOf(ptr.Elem())
	if key == "" || t.fields[key] == nil {
		return ""
	}
	return key
}

// refStructOf names the struct a selector's field holds when that field is
// stored as a heap object, or "" when it is not one.
func (t *translator) refStructOf(sel *gnolang.SelectorExpr) string {
	if path := t.ti.embedPath(sel.GetSpan(), string(sel.Sel)); len(path) > 0 {
		return t.promotedStruct(t.ti.at(sel.X.GetSpan()), t.encodedType(sel.X), path, string(sel.Sel))
	}
	owner := t.structOwner(t.ti.at(sel.X.GetSpan()))
	if owner == "" {
		return ""
	}
	return t.refStruct[owner+"_"+string(sel.Sel)]
}

// contains reports whether a name is already in a list.
func contains(xs []string, want string) bool {
	for _, x := range xs {
		if x == want {
			return true
		}
	}
	return false
}

// outerName is what a captured variable is called in the output of the
// function the literal sits in -- which is where its type was recorded.
func (t *translator) outerName(name string) string {
	if local, ok := t.rename[name]; ok {
		return local
	}
	return ident(name)
}

// litCaptures names the enclosing scope's variables a literal reads and
// assigns. HeapCaptures is filled by the preprocessor, which this translator
// does not run, so the free variables are found here.
func (t *translator) litCaptures(x *gnolang.FuncLitExpr, nested bool) (reads, assigns, unresolved []string) {
	own := map[string]bool{}
	for _, p := range x.Type.Params {
		own[string(p.Name)] = true
	}
	for _, r := range x.Type.Results {
		own[string(r.Name)] = true
	}
	// A variable in a cell is registered under the cell's name, so asking
	// t.locals about it would say it is not in scope and the literal would
	// capture nothing.
	outer := map[string]bool{}
	for k, v := range t.locals {
		outer[k] = v
	}
	for k := range t.boxed {
		outer[k] = true
	}
	for k := range t.boxedStruct {
		outer[k] = true
	}
	for k := range t.boxedArr {
		outer[k] = true
	}
	// A name Viper reserves (`result`) is declared under its mangled form,
	// so the Gno name is in scope when either spelling is. A local renamed
	// off a package function (`w` -> `w_l`) is still the local (T219).
	inScope := func(nm string) bool {
		if outer[nm] || outer[ident(nm)] {
			return true
		}
		renamed, ok := t.rename[nm]
		return ok && outer[renamed]
	}
	seenRead, seenAssign := map[string]bool{}, map[string]bool{}
	outside := map[string]bool{}
	// `T{Key: v}` names a field, not a variable. Kept apart from own so a
	// real capture that happens to share the name is still captured.
	fieldKey := map[string]bool{}

	// The type checker's answer first: own also holds what a nested literal or
	// another block declares by that name.
	isOwn := func(e *gnolang.NameExpr) bool {
		if v, ok := t.ti.objectAt(e.GetSpan()).(*types.Var); ok && !v.IsField() && !t.ti.notLocal(e.GetSpan()) {
			return t.ti.declaredIn(v, x.GetSpan())
		}
		return own[string(e.Name)]
	}

	noteWrites := func(n gnolang.Node) {
		for _, l := range writeTargets(n) {
			root := t.capturedWrite(l)
			if root == nil {
				continue
			}
			nm := string(root.Name)
			if inScope(nm) && !isOwn(root) && !seenAssign[nm] {
				seenAssign[nm] = true
				assigns = append(assigns, nm)
			}
		}
	}
	gnolang.Transcribe(x, func(ns []gnolang.Node, ftype gnolang.TransField, index int,
		n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
		if stage != gnolang.TRANS_ENTER {
			return n, gnolang.TRANS_CONTINUE
		}
		switch e := n.(type) {
		case *gnolang.RangeStmt:
			// `for _, v := range xs` declares v inside the literal, so it
			// is not a capture and not unresolved.
			if e.Op == gnolang.DEFINE {
				for _, k := range []gnolang.Expr{e.Key, e.Value} {
					if nm, ok := k.(*gnolang.NameExpr); ok {
						own[string(nm.Name)] = true
					}
				}
			}
			noteWrites(n)
		case *gnolang.CompositeLitExpr:
			for _, kv := range e.Elts {
				if k, ok := kv.Key.(*gnolang.NameExpr); ok {
					fieldKey[string(k.Name)] = true
				}
			}
		case *gnolang.FuncLitExpr:
			// A literal nested in this one brings its own names; they are
			// neither captures of this literal nor unresolved.
			if e != x {
				for _, p := range e.Type.Params {
					own[string(p.Name)] = true
				}
				for _, r := range e.Type.Results {
					own[string(r.Name)] = true
				}
			}
		case *gnolang.AssignStmt, *gnolang.IncDecStmt:
			if as, ok := e.(*gnolang.AssignStmt); ok && as.Op == gnolang.DEFINE {
				for _, l := range as.Lhs {
					if name, ok := l.(*gnolang.NameExpr); ok {
						own[string(name.Name)] = true
					}
				}
			}
			// Every write shape: `n++`, `n op= e`, `p.x = e`, `a[i] = e`.
			noteWrites(n)
		case *gnolang.NameExpr:
			nm := string(e.Name)
			if nm == "_" || seenRead[nm] || isOwn(e) || t.ti.notLocal(e.GetSpan()) || t.ti.isPackage(e.GetSpan()) {
				return n, gnolang.TRANS_CONTINUE
			}
			if !inScope(nm) {
				// Not in scope and not something that needs no scope. A
				// literal nested in another reads the outer literal's
				// frame, not the function's, so a variable two levels out
				// resolves to nothing and was emitted as a bare name.
				if nested && !fieldKey[nm] && t.unscoped(e) {
					outside[nm] = true
				}
				return n, gnolang.TRANS_CONTINUE
			}
			seenRead[nm] = true
			reads = append(reads, nm)
		case *gnolang.CallExpr: // delete and copy write behind a reference; &x, x[:] and x.M() give x a cell
		case *gnolang.ValueDecl, *gnolang.SwitchStmt: // isOwn knows their names from the type checker
		default:
			unlisted(n, kWrites|kBinds) // only what writes or names matters; the parts are visited
		}
		return n, gnolang.TRANS_CONTINUE
	})
	// An assigned capture is also read here; report it once, as an assignment.
	kept := reads[:0]
	for _, r := range reads {
		if !seenAssign[r] {
			kept = append(kept, r)
		}
	}
	for nm := range outside {
		if !seenRead[nm] && !seenAssign[nm] {
			unresolved = append(unresolved, nm)
		}
	}
	sort.Strings(unresolved)
	return kept, assigns, unresolved
}

// unscoped reports whether a name denotes a value that needed a scope: not
// a function, type, constant, package or package-level variable, each of
// which a literal can name without capturing anything.
func (t *translator) unscoped(e *gnolang.NameExpr) bool {
	nm := string(e.Name)
	span := e.GetSpan()
	// A builtin or predeclared name a local or the package declares is that
	// declaration, not universe, and it needs the same scope any local does (H1).
	if t.ti.isBuiltin(span) || (span.Pos.Line == 0 && (nm == "nil" || nm == "true" || nm == "false")) {
		return false
	}
	if t.declared[nm] || t.structs[nm] || t.ti.isGlobal(span) || t.ti.isPackage(span) {
		return false
	}
	if t.constantAt(span) != nil || t.ti.denotesType(span) {
		return false
	}
	return t.ti.at(span) != nil
}

// deferral is one `defer`, held until the function's exit. A closure is kept
// as statements to inline there; anything else is a call whose arguments Go
// evaluates now, so they are already in temporaries.
type deferral struct {
	body   gnolang.Body      // defer func(){ ... }()
	rename map[string]string // t.rename snapshot at the defer site (e.g. type-switch bindings)
	line   string            // or a rendered call
	span   gnolang.Span
	// An opaque deferred call forgets again at the exit, when every local
	// the function declares exists (T229).
	opaqueCall   *gnolang.CallExpr
	opaqueCallee string
	opaquePre    []string
}

// slot names where one result of a two-result assignment goes. Viper has
// no blank, so `_` gets a local nobody reads.
func (t *translator) slot(b *strings.Builder, indent string, lhs gnolang.Expr, typ string, define bool) (string, bool) {
	if n, ok := lhs.(*gnolang.NameExpr); ok && n.Name == "_" {
		name := t.fresh(typ)
		fmt.Fprintf(b, "%svar %s: %s\n", indent, name, typ)
		return name, true
	}
	if t.refuseChainCoinsMutation(lhs) || t.refuseCallbackAssign(lhs) {
		return "", false
	}
	if !define && t.refuseNonLocationTarget(lhs, "a comma-ok assignment") {
		return "", false
	}
	if n, ok := lhs.(*gnolang.NameExpr); ok && define {
		if t.boxedStruct[string(n.Name)] != "" {
			t.errorf(lhs.GetSpan(), "assigning an addressed struct local %s in a comma-ok assignment is unsupported", n.Name)
			return "", false
		}
		t.avoidGhostLocal(string(n.Name))
		t.allocCell(b, indent, string(n.Name), n.GetSpan())
	}
	var pre []string
	var name string
	if !define {
		t.noteGlobalWriteTo(lhs)
		var ok bool
		name, ok = t.assignTarget(lhs, &pre, indent)
		if !ok {
			return "", false
		}
	} else {
		name = t.expr(lhs, &pre, indent)
	}
	writeAll(b, pre)
	if define && !strings.Contains(name, ".") {
		t.declare(b, indent, name, typ)
	}
	return name, true
}

// avoidGhostLocal mangles a local whose Gno name is also a Viper declaration
// (a pure function or a spec predicate). Viper has one namespace per method,
// so `size := t.Size()` beside the model's `size(t)` would be declared twice
// and cost the whole file.
func (t *translator) avoidGhostLocal(gno string) {
	if t.rename[gno] != "" {
		return
	}
	if d := ident(gno); t.declared[d] || treeModelName(d) {
		t.rename[gno] = t.escapeDerived(d + "_l")
	}
}

// treeModelName: the tree library's pure functions, in scope before the
// bodies are read. `size := t.Size()` is common upstream and would
// otherwise be a second declaration of the model's size(t).
func treeModelName(n string) bool {
	switch n {
	case "has", "obj", "keyOf", "size", "treeRank", "bal", "sum", "keyCount", "keyRank":
		return true
	}
	return false
}
