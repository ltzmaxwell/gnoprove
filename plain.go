package main

// The layer between the source and its translation: a statement whose order
// matters is rewritten, on its own line, so that what is read first stands
// first. The result is Gno again, so the VM can run both forms (plain_test.go).
//
//	isNil(c.f, put(c))   =>   pg1 := c.f; isNil(pg1, put(c))

import (
	"bytes"
	"cmp"
	"fmt"
	"go/ast"
	"go/scanner"
	"go/token"
	"go/types"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
)

type plain struct {
	ti    *typeIndex
	info  *types.Info
	src   []byte
	held  map[types.Object][2]int
	name  string
	n     int
	edits []edit

	defs  []string          // of the statement at hand
	from  int               // where it starts
	why   string            // why it stays as written
	ran   bool              // a call has moved to a line before
	must  bool              // the order needs a line before
	roots map[ast.Expr]bool // what a place is reached through
	recvs map[ast.Expr]recv // what a method is called on
	fixed map[types.Object]bool
	left  map[int]string

	stands map[string]string // a name made here: what it stands for
}

// recv is a value receiver, which the VM copies before the arguments run:
// itself, or what the pointer it is points to.
type recv struct{ before, after string }

// more: the receiver is not what the text names, but read through it.
func (r recv) more() bool { return r != recv{} }

// edit puts text in place of src[from:to]; an empty range is an insertion.
type edit struct {
	from, to int
	text     string
}

// plainGno is src with every statement plain, or as it was where the layer has
// no form for it; p.left has the line and the reason. Line numbers do not change.
func plainGno(src []byte, ti *typeIndex) (out []byte, p *plain) {
	p = &plain{ti: ti, src: src, roots: map[ast.Expr]bool{}, recvs: map[ast.Expr]recv{}, left: map[int]string{}, stands: map[string]string{}}
	if ti == nil || ti.goInfo == nil {
		return src, p
	}
	ti.asPure = map[int]bool{}
	p.info, p.held = ti.goInfo, (&translator{ti: ti}).fileHolds().at
	p.setOnce()
	for p.name = "pg"; strings.Contains(string(src), p.name); p.name += "g" {
	}
	for _, f := range ti.goFiles {
		if filepath.Base(ti.goFset.PositionFor(f.Pos(), false).Filename) == ti.self {
			p.blocks(f)
		}
	}
	if len(p.edits) == 0 {
		return src, p
	}
	return []byte(p.text(0, len(src))), p
}

// inPlainGno is the files at paths in plain Gno, with their types. Text the
// checker likes less than the source (a goto over a new name) is not used.
func inPlainGno(paths []string, srcs [][]byte) (_ [][]byte, tis []*typeIndex) {
	was := checkFiles(paths, srcs)
	defer func() {
		for i, ti := range tis {
			ti.noteSpread()
			ti.written = was[i].shares
			ti.misplaced = crowded(string(srcs[i]))
		}
	}()
	outs, ps := slices.Clone(srcs), make([]*plain, len(paths))
	split := false
	for i, ti := range was {
		outs[i], ps[i] = plainGno(srcs[i], ti)
		ti.notPlain = ps[i].left
		split = split || !bytes.Equal(outs[i], srcs[i])
	}
	if !split {
		return srcs, was
	}
	worse := func(now []*typeIndex) bool {
		for i, ti := range now {
			if ti.goInfo == nil || ti.goErrs > was[i].goErrs {
				return true
			}
		}
		return false
	}
	now := checkFiles(paths, outs)
	if worse(now) {
		for i := range paths { // which of them is it
			one := slices.Clone(srcs)
			one[i] = outs[i]
			if bytes.Equal(outs[i], srcs[i]) || !worse(checkFiles(paths, one)) {
				continue
			}
			outs[i] = srcs[i]
			for _, e := range ps[i].edits {
				ps[i].left[1+bytes.Count(srcs[i][:e.from], []byte("\n"))] = "a goto passes it, or the split line does not type-check"
			}
			ps[i].stands = nil
		}
		now = checkFiles(paths, outs)
	}
	for i, ti := range now {
		ti.stands, ti.notPlain, ti.asPure = ps[i].stands, ps[i].left, was[i].asPure
		ti.vmTypes, ti.runeInts = was[i].vmTypes, was[i].runeInts // the VM runs the source, whose places the split may hide
	}
	return outs, now
}

// noteSpread notes each f(g()) that is left: checks read a call's arguments
// one by one, and that one has several.
func (ti *typeIndex) noteSpread() {
	for _, f := range ti.goFiles {
		if filepath.Base(ti.goFset.PositionFor(f.Pos(), false).Filename) != ti.self {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if x, ok := n.(*ast.CallExpr); ok && spreads(x, ti.goInfo) != nil {
				if line := ti.goFset.PositionFor(x.Pos(), false).Line; ti.notPlain[line] == "" {
					ti.notPlain[line] = "one call gives all the arguments of another"
				}
			}
			return true
		})
	}
}

// refuseNotPlain refuses what the layer left as written: the translation
// takes a statement's parts in the order they stand.
func (t *translator) refuseNotPlain() {
	for _, line := range slices.Sorted(maps.Keys(t.ti.notPlain)) {
		t.errorf(lineSpan(line), "unsupported: this statement reads something before a call that may change it, and cannot be split here to show that order (%s): put its parts on lines of their own", t.ti.notPlain[line])
	}
}

var plainNameRe = regexp.MustCompile(`\bpg+[0-9]+\b`)

// asWritten is msg with the source text in place of the names made for it.
func (ti *typeIndex) asWritten(msg string) string {
	if ti == nil || len(ti.stands) == 0 {
		return msg
	}
	return plainNameRe.ReplaceAllStringFunc(msg, func(n string) string { return cmp.Or(ti.stands[n], n) })
}

// embedded is the path of embedded fields a promoted method is reached by,
// the type of the last, and whether a pointer stands among those before it.
func embedded(s *types.Selection) (path string, last types.Type, through bool) {
	typ := s.Recv()
	if ptr, ok := typeUnder(typ).(*types.Pointer); ok {
		typ = ptr.Elem()
	}
	for _, i := range s.Index()[:len(s.Index())-1] {
		if ptr, ok := typeUnder(typ).(*types.Pointer); ok {
			typ, through = ptr.Elem(), true
		}
		st, ok := typeUnder(typ).(*types.Struct)
		if !ok {
			break
		}
		path, typ = path+"."+st.Field(i).Name(), st.Field(i).Type()
	}
	return path, typ, through
}

// heldName is the variable the name e reads, also through a name made here.
func (ti *typeIndex) heldName(e gnolang.Expr) string {
	x, ok := e.(*gnolang.NameExpr)
	if !ok {
		return ""
	}
	return cmp.Or(ti.stands[string(x.Name)], string(x.Name))
}

// shareLine gives the clauses above a line to its statements, for the layer
// puts several on one: a loop's go to the loop, `after` to the last, and the
// others stand before the first.
func shareLine(clauses []string, stmts []gnolang.Stmt) map[gnolang.Stmt][]string {
	first, last, loop := stmts[0], stmts[0], gnolang.Stmt(nil)
	for _, s := range stmts {
		if s.GetSpan().Pos.Line != first.GetSpan().Pos.Line {
			break
		}
		if last = s; loop == nil && isLoop(s) {
			loop = s
		}
	}
	of, to := map[gnolang.Stmt][]string{}, first
	for _, c := range clauses {
		_, after := cutSpecKW(strings.TrimSpace(c), "after")
		switch {
		case after:
			to = last
		case loop != nil && (strings.HasPrefix(c, "invariant ") || strings.HasPrefix(c, "decreases")):
			to = loop
		case opensClause(c):
			to = first
		}
		of[to] = append(of[to], c)
	}
	return of
}

// setOnce finds the variables that no call can change: nothing writes them
// after their declaration, or only a line of an init, which nobody calls.
// Code outside may set an exported one: wit.X.Set(5), wit.Box.Put(&wit.X).
func (p *plain) setOnce() {
	p.fixed = map[types.Object]bool{}
	for id, o := range p.info.Defs {
		if v, ok := o.(*types.Var); ok && id != nil && !v.IsField() && !(packageVar(v) && (v.Exported() && setByMethod(v.Type()) || p.ti.setOutside(v, v.Pkg().Name()))) {
			p.fixed[o] = true
		}
	}
	for _, f := range p.ti.goFiles {
		var inInit *ast.FuncDecl
		var walk func(n ast.Node) bool
		walk = func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.FuncDecl:
				if inInit = nil; x.Recv == nil && x.Name.Name == "init" {
					inInit = x
				}
			case *ast.FuncLit: // it may run later
				was := inInit
				inInit = nil
				ast.Inspect(x.Body, walk)
				inInit = was
				return false
			default:
				unlisted(x, 0) // the writes are writeSites', below
			}
			_, assigns := n.(*ast.AssignStmt)
			for _, e := range writeSites(n, p.info) {
				v := p.writes(e) // nil for `:=` of a new name
				if v == nil || inInit != nil && assigns && packageVar(v) {
					continue
				}
				delete(p.fixed, v)
			}
			return true
		}
		ast.Inspect(f, walk)
	}
}

// setByMethod says whether a method called on a variable of type typ, or on a
// part of it, may write it: it has a pointer receiver.
func setByMethod(typ types.Type) bool {
	if n, ok := types.Unalias(typ).(*types.Named); ok {
		for i := range n.NumMethods() {
			if isPointer(n.Method(i).Signature().Recv().Type()) {
				return true
			}
		}
	}
	switch u := typ.Underlying().(type) {
	case *types.Struct:
		for i := range u.NumFields() {
			if setByMethod(u.Field(i).Type()) {
				return true
			}
		}
	case *types.Array:
		return setByMethod(u.Elem())
	}
	return false
}

// writes is the variable that a write to the place e changes, nil when it
// goes through a pointer, a map or a slice.
func (p *plain) writes(e ast.Expr) *types.Var {
	for {
		switch x := ast.Unparen(e).(type) {
		case *ast.Ident:
			v, _ := p.info.Uses[x].(*types.Var)
			return v
		case *ast.SelectorExpr:
			if s := p.info.Selections[x]; s == nil {
				v, _ := p.info.Uses[x.Sel].(*types.Var)
				return v
			} else if s.Indirect() {
				return nil
			}
			e = x.X
		case *ast.IndexExpr:
			if _, ok := typeUnder(p.info.TypeOf(x.X)).(*types.Array); !ok {
				return nil
			}
			e = x.X
		default:
			return nil
		}
	}
}

func (p *plain) at(pos token.Pos) int { return p.ti.goFset.PositionFor(pos, false).Offset }

// text is src[from:to] with the edits in it made, an outer one before an inner.
func (p *plain) text(from, to int) string {
	var in []edit
	for _, e := range slices.Backward(p.edits) { // of two for one place, the later
		if e.from >= from && e.to <= to {
			in = append(in, e)
		}
	}
	slices.SortStableFunc(in, func(a, b edit) int {
		empty := func(e edit) int { return min(1, e.to-e.from) }
		return cmp.Or(a.from-b.from, empty(a)-empty(b), b.to-a.to)
	})
	var b strings.Builder
	for _, e := range in {
		if e.from < from {
			continue // inside one already made
		}
		b.Write(p.src[from:e.from])
		b.WriteString(e.text)
		from = e.to
	}
	b.Write(p.src[from:to])
	return b.String()
}

// blocks makes the statements under n plain, those of an inner function first:
// the text of a statement around it is then taken with them.
func (p *plain) blocks(n ast.Node) {
	var lists [][]ast.Stmt
	ast.Inspect(n, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.FuncDecl:
			if p.pure(x) {
				p.ti.asPure[p.line(x)] = true
				return false
			}
		case *ast.BlockStmt:
			lists = append(lists, x.List)
		case *ast.CaseClause:
			lists = append(lists, x.Body)
		default:
			unlisted(x, 0) // holds no list of statements
		}
		return true
	})
	for _, list := range slices.Backward(lists) {
		for _, s := range list {
			p.stmt(s)
			for l, ok := s.(*ast.LabeledStmt); ok; l, ok = s.(*ast.LabeledStmt) {
				s = l.Stmt
			}
			if x, ok := s.(*ast.RangeStmt); ok && x.Tok == token.ASSIGN {
				p.loopVars(x)
			}
		}
	}
	if f, ok := n.(*ast.File); ok {
		for _, d := range f.Decls {
			if g, ok := d.(*ast.GenDecl); ok && g.Tok == token.VAR {
				s := &ast.DeclStmt{Decl: g}
				p.try(s, "a package variable", func() { p.simple(s) })
			}
		}
	}
}

// pure: fd is marked `// @ pure`: one expression, whose calls write nothing.
func (p *plain) pure(fd *ast.FuncDecl) bool {
	lines := strings.Split(string(p.src[:p.at(fd.Pos())]), "\n")
	for _, i := range annotationLines(lines, len(lines)) {
		if specClauseText(lines[i]) == "pure" {
			return true
		}
	}
	name := ident(fd.Name.Name)
	if fd.Recv != nil && len(fd.Recv.List) == 1 {
		name = ownMethod(strings.TrimPrefix(types.ExprString(fd.Recv.List[0].Type), "*"), fd.Name.Name)
	}
	for _, path := range splitSpecList(sidecarSpecFlag) {
		if side, err := parseSidecarFile(path); err == nil && slices.Contains(side.funcs[name], "pure") {
			return true
		}
	}
	return false
}

// stmt makes s plain with lines before it. Where a line before would run at
// another time (a loop's condition, a label, an else), s must be plain already.
func (p *plain) stmt(s ast.Stmt) {
	switch x := s.(type) {
	case *ast.IfStmt:
		p.first(s, x.Init, x.Cond)
		for x, ok := x.Else.(*ast.IfStmt); ok; x, ok = x.Else.(*ast.IfStmt) {
			made := len(p.edits)
			p.first(x, x.Init, x.Cond)
			if start, end := p.at(x.Pos()), p.at(x.End()); len(p.edits) > made { // else { ...; if }
				p.edits = append(p.edits, edit{start, start, "{ "}, edit{end, end, " }"})
			}
		}
	case *ast.SwitchStmt:
		p.first(s, x.Init, x.Tag)
		for _, c := range x.Body.List { // switchStmt keeps the tag and tests in order
			for _, e := range c.(*ast.CaseClause).List {
				p.try(c, "a case", func() { p.inner(e) })
			}
		}
	case *ast.TypeSwitchStmt:
		p.first(s, x.Init, nil)
		p.try(s, unless(x.Init), func() { p.simple(x.Assign) })
	case *ast.ForStmt:
		p.first(s, x.Init, nil)
		p.try(s, "a loop condition", func() { p.inner(x.Cond) })
		p.try(s, "a loop step", func() { p.simple(x.Post) })
	case *ast.RangeStmt:
		p.try(s, "", func() { p.inner(x.X) })
		if x.Tok == token.ASSIGN && (p.calls(x.Key) || p.calls(x.Value)) {
			p.left[p.line(s)] = "a loop variable"
		}
	case *ast.LabeledStmt:
		made := len(p.edits)
		if p.stmt(x.Stmt); len(p.edits) > made {
			p.edits = p.edits[:made]
			p.left[p.line(x)] = "a label"
		}
	default:
		p.try(s, "", func() { p.simple(s) })
	}
}

// loopVars gives a range loop that assigns variables new ones of its own, so
// that each write of a variable is an assignment:
//
//	for i, v = range xs {   =>   for pg1, pg2 := range xs { i, v = pg1, pg2;
func (p *plain) loopVars(x *ast.RangeStmt) {
	var made, vars []string
	names := []string{"_", "_"}
	for i, e := range []ast.Expr{x.Key, x.Value} {
		if e == nil {
			names = names[:i]
			break
		}
		id, ok := ast.Unparen(e).(*ast.Ident)
		if !ok {
			return // a place, not a name
		}
		if id.Name == "_" {
			continue
		}
		p.n++
		names[i] = fmt.Sprintf("%s%d", p.name, p.n)
		p.stands[names[i]] = id.Name
		made, vars = append(made, names[i]), append(vars, id.Name)
	}
	if len(made) == 0 {
		return
	}
	last := x.Key
	if x.Value != nil {
		last = x.Value
	}
	body := p.at(x.Body.Lbrace) + 1
	p.edits = append(p.edits,
		edit{p.at(x.Key.Pos()), p.at(last.End()), strings.Join(names, ", ")},
		edit{p.at(x.TokPos), p.at(x.TokPos) + 1, ":="},
		edit{body, body, " " + strings.Join(vars, ", ") + " = " + strings.Join(made, ", ") + ";"})
}

// first: s runs init and then reads cond, once.
func (p *plain) first(s, init ast.Stmt, cond ast.Expr) {
	p.try(s, "", func() { p.simple(init) })
	p.try(s, unless(init), func() { p.inner(cond) })
}

func unless(init ast.Stmt) string {
	if init != nil {
		return "what follows a first statement"
	}
	return ""
}

// try runs f and puts the names it made before s; with a reason in bar, or one
// found on the way, s stays as written.
func (p *plain) try(s ast.Stmt, bar string, f func()) {
	made := len(p.edits)
	p.defs, p.why, p.must, p.from = nil, "", false, p.at(s.Pos())
	f()
	if len(p.defs) > 0 && bar != "" {
		if !p.must && p.why == "" { // only a receiver to be made once: refuseRunTwice looks
			p.edits = p.edits[:made]
			return
		}
		p.why = cmp.Or(p.why, bar)
	}
	if p.why != "" {
		p.left[p.line(s)] = p.why
		p.edits = p.edits[:made]
	} else if len(p.defs) > 0 {
		p.edits = append(p.edits, edit{p.from, p.from, strings.Join(p.defs, "; ") + "; "})
	}
}

func (p *plain) line(n ast.Node) int { return p.ti.goFset.PositionFor(n.Pos(), false).Line }

func (p *plain) simple(s ast.Stmt) {
	switch x := s.(type) {
	case *ast.ExprStmt:
		p.inner(x.X)
	case *ast.AssignStmt:
		var ops []ast.Expr
		if x.Tok != token.DEFINE {
			for _, l := range x.Lhs {
				ops = append(ops, p.place(l)...)
			}
			// The translation makes what the right side allocates first.
			first := slices.ContainsFunc(ops, p.calls) && slices.ContainsFunc(x.Rhs, func(e ast.Expr) bool { return !p.stable(e) })
			p.must = p.must || first
			p.twice(x.Tok != token.ASSIGN || first, ops)
		}
		p.arrange(append(ops, x.Rhs...))
	case *ast.ReturnStmt:
		p.arrange(x.Results)
	case *ast.DeferStmt:
		p.inner(x.Call)
	case *ast.IncDecStmt:
		ops := p.place(x.X)
		p.twice(true, ops)
		// A map's entry is translated twice, to read it and to write it.
		if ix, ok := ast.Unparen(x.X).(*ast.IndexExpr); ok && isMapType(p.ti.goInfo.TypeOf(ix.X)) && slices.ContainsFunc(ops, p.calls) {
			p.must = true
		}
		p.arrange(ops)
	case *ast.DeclStmt:
		if g, ok := x.Decl.(*ast.GenDecl); ok && g.Tok == token.VAR {
			for i, spec := range g.Specs {
				made := len(p.defs)
				if p.arrange(spec.(*ast.ValueSpec).Values); i > 0 && len(p.defs) > made {
					p.why = cmp.Or(p.why, "a list of variables")
				}
			}
		}
	default:
		unlisted(s, kWrites|kBinds|kHands|kRuns) // evaluates nothing; a block's lines are made plain by themselves
	}
}

// twice: ops lead to a place that is read and written, so a call in them gets
// a name and runs once.
func (p *plain) twice(both bool, ops []ast.Expr) {
	for _, op := range ops {
		p.roots[op] = p.roots[op] || both
	}
}

// arrange: ops are evaluated in this order; what stands before the last call
// is given a name of its own unless nothing can change it.
func (p *plain) arrange(ops []ast.Expr) {
	last := -1
	for i, op := range ops {
		if p.calls(op) {
			last = i
		}
	}
	for i, op := range ops[:last+1] {
		switch {
		case i < last && (!p.stable(op) || p.recvs[op].more()):
			_, now := p.recvs[op]
			p.must = true
			p.hold(op, now)
		case p.roots[op] && p.calls(op):
			p.hold(op, true)
		case i == last:
			p.inner(op)
		}
	}
}

// hold evaluates e before the statement, under a name. now: nothing else runs
// between that and its use, so a struct or array may be copied there.
func (p *plain) hold(e ast.Expr, now bool) {
	from, to := p.at(e.Pos()), p.at(e.End())
	p.ran = p.ran || p.calls(e)
	recv := p.recvs[e]
	if recv.more() && p.calls(e) {
		delete(p.recvs, e)
		p.hold(e, true)
		p.define(e, recv.before+p.text(from, to)+recv.after)
		return
	}
	if p.inner(e); !recv.more() && slices.ContainsFunc(p.edits, func(d edit) bool { return d.from == from && d.to == to }) {
		return // it has one
	}
	typ := p.info.TypeOf(e)
	switch nonNil(typ).(type) {
	case nil:
		p.why = cmp.Or(p.why, "no type")
	case *types.Struct, *types.Array:
		if !now && p.shares(e) { // the VM copies it once the whole list is read (lateplaces.go)
			p.why = cmp.Or(p.why, "a struct or array, which the VM copies only once the whole list is read")
		}
	case *types.Interface:
		if !now && p.shares(e) {
			p.why = cmp.Or(p.why, "a struct or array, which the VM copies only once the whole list is read")
		}
	case *types.Tuple:
		p.why = cmp.Or(p.why, "several values")
	case *types.Basic:
		if p.untyped(e) && !plainBool(typ) {
			p.why = cmp.Or(p.why, "a type taken from the place it goes to")
		}
	}
	p.define(e, recv.before+p.text(from, to)+recv.after)
}

// shares: the interface value e may hold a struct or array that the VM has not
// copied yet (sharesPlace, lateplaces.go).
func (p *plain) shares(e ast.Expr) bool {
	for {
		switch x := e.(type) {
		case *ast.ParenExpr:
			e = x.X
			continue
		case *ast.TypeAssertExpr:
			e = x.X
			continue
		case *ast.CallExpr:
			if p.info.Types[x.Fun].IsType() && len(x.Args) == 1 {
				e = x.Args[0]
				continue
			}
			typ := p.info.TypeOf(x)
			if typ == nil || !isPlainPlace(typ) && !types.IsInterface(typ) {
				return false
			}
			return !newWriteScan(p.ti, p.ti.codeIndexOf(), false, true).freshCall(x, map[ast.Node]bool{})
		case *ast.CompositeLit:
			return false
		default:
			unlisted(x, 0) // a struct or array read from a place may be shared; an interface got its copy when it was stored
		}
		return isPlainPlace(p.info.TypeOf(e))
	}
}

// define names text, on one line, and puts the name in e's place, after with
// as many line ends as e had.
func (p *plain) define(e ast.Expr, text string) {
	lines := strings.Count(text, "\n")
	if lines > 0 && !oneLine(text) {
		// It cannot be one line. As it stands, it keeps its line numbers if it
		// and the lines made before it hold all the statement has up to its end.
		if bytes.Count(p.src[p.from:p.at(e.End())], []byte("\n")) != lines+strings.Count(strings.Join(p.defs, ""), "\n") {
			p.why = cmp.Or(p.why, "several lines")
		}
		lines = 0
	} else {
		text = strings.ReplaceAll(text, "\n", " ")
	}
	if p.why != "" {
		return
	}
	p.ran = p.ran || p.calls(e)
	p.n++
	name := fmt.Sprintf("%s%d", p.name, p.n)
	p.stands[name] = oneBlank(string(p.src[p.at(e.Pos()):p.at(e.End())]))
	p.defs = append(p.defs, name+" := "+text)
	if lines > 0 {
		name = "(" + strings.Repeat("\n", lines) + name + ")" // a line may end after "("
	}
	p.edits = append(p.edits, edit{p.at(e.Pos()), p.at(e.End()), name})
}

// oneLine: text means the same with its line ends taken for blanks: none of
// them ends a statement, a field or a comment, or stands in a string.
func oneLine(text string) bool {
	fs := token.NewFileSet()
	var sc scanner.Scanner
	sc.Init(fs.AddFile("", -1, len(text)), []byte(text), nil, scanner.ScanComments)
	for {
		_, tok, lit := sc.Scan()
		switch {
		case tok == token.EOF, tok == token.SEMICOLON && lit == "\n" && sc.ErrorCount == 0 && atEnd(&sc):
			return sc.ErrorCount == 0
		case tok == token.COMMENT, tok == token.SEMICOLON && lit == "\n", tok == token.STRING && strings.Contains(lit, "\n"):
			return false
		}
	}
}

// atEnd: nothing follows; the scanner ends a text with a line end of its own.
func atEnd(sc *scanner.Scanner) bool {
	_, tok, _ := sc.Scan()
	return tok == token.EOF
}

func plainBool(t types.Type) bool {
	b, ok := types.Unalias(t).(*types.Basic)
	return ok && b.Info()&types.IsBoolean != 0
}

// untyped: e, not a constant, takes its type from where it stands.
func (p *plain) untyped(e ast.Expr) bool {
	switch x := ast.Unparen(e).(type) {
	case *ast.BinaryExpr:
		switch x.Op {
		case token.EQL, token.NEQ, token.LSS, token.LEQ, token.GTR, token.GEQ:
			return true
		case token.SHL, token.SHR:
			return p.info.Types[x.X].Value != nil
		}
		return p.untyped(x.X) && p.untyped(x.Y)
	case *ast.UnaryExpr:
		return p.untyped(x.X)
	default:
		unlisted(x, 0) // only an operator or a constant gives a value without a type
	}
	return p.info.Types[e].Value != nil
}

// inner makes plain what evaluating e reads; e itself keeps its place.
func (p *plain) inner(e ast.Expr) {
	if e == nil || !p.calls(e) {
		return
	}
	switch x := e.(type) {
	case *ast.ParenExpr:
		p.inner(x.X)
	case *ast.CallExpr:
		if fun := ast.Unparen(x.Fun); p.slot(fun) && !p.calls(fun) {
			// A name of its own would have no contract: slotCall copies the
			// function first, if no call moves out of the arguments.
			ran := p.ran
			p.ran = false
			id, _ := fun.(*ast.Ident)
			p.arrange(x.Args)
			if p.spread(x); p.ran && !p.stable(fun) && (id == nil || !p.fixed[p.info.Uses[id]]) {
				p.why = cmp.Or(p.why, "a function value")
			}
			p.ran = p.ran || ran
			return
		}
		p.arrange(append(p.callee(x), x.Args...))
		p.spread(x)
	case *ast.BinaryExpr:
		if x.Op == token.LAND || x.Op == token.LOR {
			p.lazy(x)
			return
		}
		p.arrange([]ast.Expr{x.X, x.Y})
	case *ast.UnaryExpr:
		if _, lit := ast.Unparen(x.X).(*ast.CompositeLit); x.Op == token.AND && !lit {
			p.arrange(p.place(x.X))
			return
		}
		p.inner(x.X)
	case *ast.StarExpr:
		p.arrange(p.root(x.X))
	case *ast.SelectorExpr:
		p.arrange(p.root(x.X))
	case *ast.TypeAssertExpr:
		p.inner(x.X)
	case *ast.IndexExpr:
		p.arrange(append(p.root(x.X), x.Index))
	case *ast.SliceExpr:
		p.arrange(append(p.sliced(x.X), some(x.Low, x.High, x.Max)...))
	case *ast.CompositeLit:
		p.arrange(p.elements(x))
	default:
		p.why = cmp.Or(p.why, fmt.Sprintf("%T", e))
	}
}

// elements are what a literal reads, with those of a literal inside that names
// no type: `{p.X}` in [][]int{{p.X}, {f()}} cannot stand on a line of its own.
func (p *plain) elements(x *ast.CompositeLit) []ast.Expr {
	var ops []ast.Expr
	add := func(e ast.Expr) {
		if lit, ok := e.(*ast.CompositeLit); ok && lit.Type == nil {
			ops = append(ops, p.elements(lit)...)
			return
		}
		ops = append(ops, e)
	}
	_, isMap := nonNil(p.info.TypeOf(x)).(*types.Map)
	for _, el := range x.Elts {
		if kv, ok := el.(*ast.KeyValueExpr); ok {
			if isMap {
				add(kv.Key)
			}
			el = kv.Value
		}
		add(el)
	}
	return ops
}

// spread names what g gives in f(g()), so that a call has the arguments it
// shows (spreadArgs does it for code that is only read).
func (p *plain) spread(x *ast.CallExpr) {
	tup := spreads(x, p.info)
	if tup == nil {
		return
	}
	p.must, p.ran = true, true
	e, names := x.Args[0], make([]string, tup.Len())
	text := p.text(p.at(e.Pos()), p.at(e.End()))
	if strings.Contains(text, "\n") && !oneLine(text) {
		p.why = cmp.Or(p.why, "several lines")
	}
	if p.why != "" {
		return
	}
	for i := range names {
		p.n++
		names[i] = fmt.Sprintf("%s%d", p.name, p.n)
		p.stands[names[i]] = oneBlank(string(p.src[p.at(e.Pos()):p.at(e.End())]))
	}
	all := strings.Join(names, ", ")
	p.defs = append(p.defs, all+" := "+strings.ReplaceAll(text, "\n", " "))
	all = strings.Replace(all, " ", strings.Repeat("\n", strings.Count(text, "\n"))+" ", 1) // it keeps its lines
	p.edits = append(p.edits, edit{p.at(e.Pos()), p.at(e.End()), all})
}

// lazy is && or ||: the right side runs only if the left one lets it, so what
// moves out of it moves into an if.
//
//	a.n > 0 && f(a.n, a.g())   =>   pg2 := a.n > 0; if pg2 { pg1 := a.n; pg2 = f(pg1, a.g()) }
func (p *plain) lazy(x *ast.BinaryExpr) {
	if p.inner(x.X); !p.calls(x.Y) {
		return
	}
	before := p.defs
	p.defs = nil
	p.inner(x.Y)
	right := p.defs
	if p.defs = before; len(right) == 0 {
		return // the translation reads the left side first (leftFirst)
	}
	if !plainBool(p.info.TypeOf(x)) {
		p.why = cmp.Or(p.why, "a type of its own for && or ||")
	}
	left, y, not := p.text(p.at(x.X.Pos()), p.at(x.X.End())), p.text(p.at(x.Y.Pos()), p.at(x.Y.End())), ""
	if x.Op == token.LOR {
		not = "!"
	}
	all := p.text(p.at(x.Pos()), p.at(x.End()))
	if strings.Contains(all+strings.Join(right, ""), "\n") && !oneLine(all+strings.Join(right, "")) {
		p.why = cmp.Or(p.why, "several lines")
	}
	if p.define(x, all); p.why != "" {
		return
	}
	name := fmt.Sprintf("%s%d", p.name, p.n)
	p.defs[len(p.defs)-1] = strings.ReplaceAll(fmt.Sprintf("%s := %s; if %s%s { %s; %s = %s }",
		name, left, not, name, strings.Join(right, "; "), name, y), "\n", " ")
}

func (p *plain) root(e ast.Expr) []ast.Expr {
	p.roots[e] = true
	return []ast.Expr{e}
}

// slot: fun is a variable, a field or an element that holds a function.
func (p *plain) slot(fun ast.Expr) bool {
	switch x := fun.(type) {
	case *ast.Ident:
		_, v := p.info.Uses[x].(*types.Var)
		return v
	case *ast.SelectorExpr:
		_, v := p.info.Uses[x.Sel].(*types.Var)
		return v
	case *ast.IndexExpr:
		return !p.info.Types[x].IsType()
	default:
		unlisted(x, 0) // false: callee gives the function a name, and a literal reads nothing
	}
	return false
}

// callee is what naming the function of a call reads: a receiver, or the
// address of one for a pointer method.
func (p *plain) callee(c *ast.CallExpr) []ast.Expr {
	if p.info.Types[c.Fun].IsType() {
		return nil
	}
	fun := ast.Unparen(c.Fun)
	sel, ok := fun.(*ast.SelectorExpr)
	if !ok {
		if _, lit := fun.(*ast.FuncLit); lit {
			return nil
		}
		return []ast.Expr{fun}
	}
	if id, ok := sel.X.(*ast.Ident); ok {
		if _, pkg := p.info.Uses[id].(*types.PkgName); pkg {
			return []ast.Expr{fun}
		}
	}
	s := p.info.Selections[sel]
	if s == nil || s.Kind() != types.MethodVal {
		return []ast.Expr{fun}
	}
	ops := p.root(sel.X)
	_, isPtr := nonNil(p.info.TypeOf(sel.X)).(*types.Pointer)
	_, ptrRecv := s.Obj().Type().(*types.Signature).Recv().Type().(*types.Pointer)
	if path, last, through := embedded(s); path != "" && slices.ContainsFunc(c.Args, p.calls) {
		_, lastPtr := typeUnder(last).(*types.Pointer)
		switch {
		case lastPtr && !ptrRecv:
			p.recvs[sel.X] = recv{"*", path}
			return ops
		case lastPtr || !ptrRecv: // an embedded interface among them
			p.recvs[sel.X] = recv{"", path}
			return ops
		case through:
			p.why = cmp.Or(p.why, "a promoted method") // of a part of what a pointer gives
		}
	}
	if ptrRecv && !isPtr {
		return p.place(sel.X)
	} else if !ptrRecv && isPtr {
		if slices.ContainsFunc(c.Args, p.calls) { // else the call itself copies it in time
			p.recvs[sel.X] = recv{before: "*"}
		}
	} else if !ptrRecv && !types.IsInterface(p.info.TypeOf(sel.X)) {
		p.recvs[sel.X] = recv{}
	}
	return ops
}

// sliced: slicing an array takes its address, anything else its value.
func (p *plain) sliced(e ast.Expr) []ast.Expr {
	if _, arr := nonNil(p.info.TypeOf(e)).(*types.Array); arr {
		return p.place(e)
	}
	return p.root(e)
}

// place is what finding the place e reads, in the VM's order (PushForPointer).
func (p *plain) place(e ast.Expr) []ast.Expr {
	switch x := e.(type) {
	case *ast.Ident:
		return nil
	case *ast.ParenExpr:
		return p.place(x.X)
	case *ast.StarExpr:
		return p.root(x.X)
	case *ast.SelectorExpr:
		if s := p.info.Selections[x]; s == nil {
			return nil // a variable of a package
		} else if len(s.Index()) > 1 && s.Indirect() {
			if _, ptr := nonNil(p.info.TypeOf(x.X)).(*types.Pointer); !ptr {
				p.why = cmp.Or(p.why, "a field promoted through a pointer")
			}
		}
		if _, ptr := nonNil(p.info.TypeOf(x.X)).(*types.Pointer); ptr {
			return p.root(x.X)
		}
		return p.place(x.X)
	case *ast.IndexExpr:
		if _, arr := nonNil(p.info.TypeOf(x.X)).(*types.Array); arr {
			return append(p.place(x.X), x.Index)
		}
		return append(p.root(x.X), x.Index)
	default:
		unlisted(x, 0) // read whole, under a name
	}
	return p.root(e)
}

// calls: evaluating e runs code that may change what something else reads.
func (p *plain) calls(e ast.Expr) bool {
	found := false
	if e == nil {
		return false
	}
	ast.Inspect(e, func(n ast.Node) bool {
		c, ok := n.(*ast.CallExpr)
		if _, lit := n.(*ast.FuncLit); lit || found {
			return false
		}
		found = found || ok && !p.quiet(c)
		return !found
	})
	return found
}

// quiet: the call itself changes nothing: a conversion, a builtin that only
// reads, or one of the realm questions the frame model answers.
func (p *plain) quiet(c *ast.CallExpr) bool {
	if p.info.Types[c.Fun].IsType() {
		return true
	}
	if spreads(c, p.info) != nil {
		return false // to be split
	}
	switch p.ti.builtinAST(c.Fun) {
	case "":
	case "copy", "delete", "append", "clear", "panic", "recover", "revive":
		return false
	default:
		return true
	}
	sel, ok := ast.Unparen(c.Fun).(*ast.SelectorExpr)
	if !ok {
		return false
	}
	if id, ok := sel.X.(*ast.Ident); ok {
		if pkg, ok := p.info.Uses[id].(*types.PkgName); ok {
			if slices.Contains([]string{"strings", "strconv", "math", "math/bits", "unicode", "unicode/utf8"}, pkg.Imported().Path()) {
				return !slices.ContainsFunc(c.Args, p.shared) // of numbers and texts alone
			}
			return pkg.Imported().Path() == unsafePath &&
				slices.Contains([]string{"CurrentRealm", "PreviousRealm", "OriginCaller"}, sel.Sel.Name)
		}
	}
	typ := p.info.TypeOf(sel.X)
	return typ != nil && realmFrameMethod[sel.Sel.Name] && (isRealmType(typ) || isRuntimeRealmType(typ))
}

// stable: no call can change what e gives, and reading it cannot stop the run.
func (p *plain) stable(e ast.Expr) bool {
	if tv := p.info.Types[e]; tv.Value != nil || tv.IsType() || tv.IsNil() {
		return true
	}
	all := func(es ...ast.Expr) bool {
		return !slices.ContainsFunc(es, func(e ast.Expr) bool { return !p.stable(e) })
	}
	switch x := e.(type) {
	case *ast.ParenExpr:
		return p.stable(x.X)
	case *ast.BasicLit, *ast.FuncLit:
		return true
	case *ast.Ident:
		v, ok := p.info.ObjectOf(x).(*types.Var)
		if !ok {
			return true
		}
		_, held := p.held[v]
		return p.fixed[v] || !held && !packageVar(v)
	case *ast.SelectorExpr:
		s := p.info.Selections[x]
		if s == nil {
			_, v := p.info.Uses[x.Sel].(*types.Var)
			return !v
		}
		_, value := nonNil(p.info.TypeOf(x.X)).(*types.Struct)
		return s.Kind() == types.FieldVal && value && !s.Indirect() && p.stable(x.X)
	case *ast.BinaryExpr:
		return x.Op != token.QUO && x.Op != token.REM && x.Op != token.SHL && x.Op != token.SHR && all(x.X, x.Y)
	case *ast.UnaryExpr:
		if lit, ok := x.X.(*ast.CompositeLit); ok && x.Op == token.AND {
			return p.stable(lit)
		}
		return x.Op != token.AND && p.stable(x.X)
	case *ast.CompositeLit:
		for _, el := range x.Elts {
			if kv, ok := el.(*ast.KeyValueExpr); ok {
				if _, isMap := nonNil(p.info.TypeOf(x)).(*types.Map); isMap && !p.stable(kv.Key) {
					return false
				}
				el = kv.Value
			}
			if !p.stable(el) {
				return false
			}
		}
		return true
	case *ast.CallExpr:
		if p.calls(x) || !p.quiet(x) {
			return false
		}
		if p.info.Types[x.Fun].IsType() {
			return len(x.Args) == 1 && !p.shared(x.Args[0]) && p.stable(x.Args[0])
		}
		if b := p.ti.builtinAST(x.Fun); b != "" {
			return b == "cross" || b == "new" || (b == "len" || b == "cap") && isString(p.info.TypeOf(x.Args[0])) && p.stable(x.Args[0])
		}
		sel, ok := ast.Unparen(x.Fun).(*ast.SelectorExpr)
		if ok && p.info.Selections[sel] != nil {
			return realmFrameMethod[sel.Sel.Name] && p.stable(sel.X)
		}
		return ok && slices.Contains([]string{"OriginCaller", "CurrentRealm", "PreviousRealm"}, sel.Sel.Name)
	default:
		unlisted(x, 0) // false: it gets a name before the next call
	}
	return false
}

// shared: e's value has parts that others can write.
func (p *plain) shared(e ast.Expr) bool {
	_, basic := nonNil(p.info.TypeOf(e)).(*types.Basic)
	return !basic && !p.info.Types[e].IsNil()
}

func isString(t types.Type) bool {
	b, ok := nonNil(t).(*types.Basic)
	return ok && b.Info()&types.IsString != 0
}

func some(es ...ast.Expr) []ast.Expr {
	return slices.DeleteFunc(es, func(e ast.Expr) bool { return e == nil })
}
