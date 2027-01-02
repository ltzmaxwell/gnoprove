package main

// What a ticket says beside itself: one on t.n says t is not nil, one on s[0]
// that s has that element. Where nothing checks a call, its caller owes that in
// words, unless the body panics on it before it does anything.

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"regexp"
	"slices"
	"strings"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
)

// ticketFact is one: text for the reader; path the expression that panics
// without it, read through when through is set (t of t.n), else itself (s[0]).
type ticketFact struct {
	text, path string
	through    bool
	when       string // a parameter: the fact is owed only where it is true
	always     bool   // the function promises to return, so a panic on path breaks that
}

// noteTicketFacts records what fd's tickets say, for a call that checks nothing.
func (t *translator) noteTicketFacts(fd *gnolang.FuncDecl, contract, author []string, renamed map[string]string) {
	if !t.isEntryDecl(fd) {
		return
	}
	names := map[string]string{} // Viper name -> Gno name
	for _, f := range append(append([]gnolang.FieldTypeExpr(nil), fd.Recv), fd.Type.Params...) {
		if n := string(f.Name); n != "" && n != "_" {
			names[ident(n)] = n
			names[renamed[n]] = n
		}
	}
	delete(names, "")
	t.noteEntryHead(fd, names)
	said := map[string]bool{}
	silent := len(t.tinv.invs) == 0 && len(t.entryRules) == 0
	for _, c := range author {
		kw, r := splitLeadingWord(stripViperComments(c))
		if kw == "ensures" && r != "true" && !t.ticketsOnly(r) {
			silent = false
		}
		if kw == "requires" {
			for _, conj := range splitClauseAt(r, "&&") {
				said[dropBrackets(stripParens(conj))] = !conditionalTop(r)
			}
		}
	}
	if t.factReqs == nil {
		t.factReqs = map[string][]ticketFact{}
	}
	name := gnoDisplayName(fd)
	if t.silent == nil {
		t.silent = map[string]bool{}
	}
	t.silent[name] = silent
	add := func(f ticketFact) {
		f.always = t.nopanic[t.declName(fd)]
		if !slices.Contains(t.factReqs[name], f) {
			t.factReqs[name] = append(t.factReqs[name], f)
		}
	}
	for _, c := range contract {
		if kw, r := splitLeadingWord(stripViperComments(c)); kw == "requires" {
			t.ticketFacts(r, nil, nil, func(recv, field string, guards []string) {
				pred, content := strings.CutPrefix(field, contentFact)
				if content && globTxtRe.MatchString(recv) {
					return // this package filled it, under the model's own rules
				}
				if field == typeFact || field == unreadFact || content {
					when := ""
					for _, g := range guards {
						if _, beside := strings.CutPrefix(g, besideGuard); !beside {
							when += t.guardText(g)
						}
					}
					if field == unreadFact {
						add(ticketFact{text: when + gnoLens(gnoNil(t.grantRecvText(elemText(recv)))), path: recv})
						return
					}
					if content {
						path := gnoLens(gnoNil(t.grantRecvText(elemText(dropBrackets(recv)))))
						if root := reIdent.FindString(path); strings.HasPrefix(path, root) && names[root] != "" {
							path = names[root] + path[len(root):]
						}
						add(ticketFact{text: when + fmt.Sprintf(t.predSays[pred], path)})
						return
					}
					at := strings.LastIndex(recv, ".(")
					add(ticketFact{text: when + recv[:at] + " holds a " + strings.TrimSuffix(recv[at+2:], ")"), path: recv})
					return
				}
				recv = dropBrackets(recv)
				if strings.Contains(recv, "globals()") || globTxtRe.MatchString(recv) || said[recv+" != null"] || said["null != "+recv] {
					return // a clause over package state is told whole
				}
				var under []string // the guards a reader is told of
				for _, g := range guards {
					g, beside := strings.CutPrefix(g, besideGuard)
					if !beside {
						under = append(under, g)
					}
					for _, conj := range splitClauseAt(dropBrackets(g), "&&") {
						if g := stripParens(conj); g == recv+" != null" || g == "null != "+recv {
							return
						}
					}
				}
				// A shape not known here is told in the words there are, never dropped.
				path := gnoLens(t.grantRecvText(elemText(recv)))
				if root := reIdent.FindString(path); strings.HasPrefix(path, root) && names[root] != "" {
					path = names[root] + path[len(root):]
				}
				when, guard := "", ""
				for _, g := range under {
					when += t.guardText(g)
				}
				if len(under) == 1 {
					guard = names[under[0]]
				}
				if !strings.HasPrefix(field, "elem_") {
					add(ticketFact{text: when + path + " != nil", path: path, through: true, when: guard})
				} else if s, i, ok := cutIndex(path); ok && len(under) == 0 {
					add(ticketFact{text: "len(" + s + ") > " + i, path: path})
				}
			})
		}
	}
}

const (
	typeFact     = "(type)"    // in place of a ticket's field: x.(T) says that x holds a T
	unreadFact   = "(unread)"  // a clause with a ticket in a shape not known here
	contentFact  = "(content)" // and the hidden predicate that says it: see predSays
	forEachGuard = "forall "
	besideGuard  = "beside " // what the same printed clause says next to the ticket
)

// guardText is a guard as the reader's Gno has it, with what follows it said.
func (t *translator) guardText(g string) string {
	if vars, ok := strings.CutPrefix(g, forEachGuard); ok {
		var names []string
		for _, v := range strings.Split(vars, ",") {
			n, _, _ := strings.Cut(v, ":")
			names = append(names, strings.TrimSpace(n))
		}
		return "for each " + strings.Join(names, ", ") + ": "
	}
	return gnoLens(gnoNil(t.grantRecvText(elemText(dropBrackets(g))))) + " ==> "
}

// gnoLens is Viper text with x.slice_len written as len(x).
func gnoLens(g string) string {
	g = gnoViews(g)
	for _, part := range [][2]string{{".slice_len", "len"}, {".slice_cap", "cap"}} {
		for {
			i := strings.Index(g, part[0])
			if i < 0 {
				break
			}
			from := i
			for from > 0 && pathByte(g[from-1]) {
				from--
			}
			g = g[:from] + part[1] + "(" + g[from:i] + ")" + g[i+len(part[0]):]
		}
	}
	return g
}

// gnoViews is Viper text with viewRef(s) written as view(s), and |s| as len(s).
func gnoViews(g string) string {
	g = reIdent.ReplaceAllStringFunc(g, func(w string) string {
		if elem, ok := strings.CutPrefix(w, "view"); ok && elem != "" && elem[0] < 'a' && elem[0] != '_' {
			return "view"
		}
		return w
	})
	for strings.Count(g, "|") >= 2 && !strings.Contains(g, "||") {
		i := strings.IndexByte(g, '|')
		j := i + 1 + strings.IndexByte(g[i+1:], '|')
		g = g[:i] + "len(" + g[i+1:j] + ")" + g[j+1:]
	}
	return g
}

// pathByte: b may stand in a name or a path of them.
func pathByte(b byte) bool {
	return b == '.' || b == '_' || b >= '0' && b <= '9' || b|32 >= 'a' && b|32 <= 'z'
}

// dropBrackets is s without the brackets round a bare path: (t).n is t.n.
func dropBrackets(s string) string {
	for i := 0; i < len(s); i++ {
		if s[i] != '(' || i > 0 && (pathByte(s[i-1]) || s[i-1] == ']') {
			continue
		}
		from, j := i+1, i+1
		for j < len(s) && s[j] == ' ' {
			from, j = from+1, j+1
		}
		for j < len(s) && pathByte(s[j]) {
			j++
		}
		to := j
		for j < len(s) && s[j] == ' ' {
			j++
		}
		if to > from && j < len(s) && s[j] == ')' {
			s = s[:i] + s[from:to] + s[j+1:]
			i = -1 // the brackets around it may be bare now
		}
	}
	return s
}

// elemText is Viper text with each element place as Gno's s[i], inner ones first.
func elemText(s string) string {
	for {
		at := strings.LastIndex(s, "aloc(")
		if at < 0 {
			return s
		}
		end := parenClose(s, at+4)
		if end < 0 {
			return s
		}
		args := splitClauseAt(s[at+5:end], ",")
		list, isList := strings.CutSuffix(strings.TrimSpace(args[0]), ".slice_arr")
		if len(args) != 2 || !isList {
			return s
		}
		i, isIndex := strings.CutPrefix(strings.TrimSpace(args[1]), list+".slice_off + ")
		rest := s[end+1:]
		if f, ok := strings.CutPrefix(rest, ".elem_"); ok {
			rest = strings.TrimPrefix(f, reIdent.FindString(f))
		} else {
			isIndex = false
		}
		if !isIndex {
			return s
		}
		s = s[:at] + list + "[" + i + "]" + rest
	}
}

// gnoNil is Viper text with its null written as Gno's.
func gnoNil(s string) string {
	return reIdent.ReplaceAllStringFunc(s, func(w string) string {
		if w == "null" {
			return "nil"
		}
		return w
	})
}

// cutIndex splits s[i].
func cutIndex(p string) (s, i string, ok bool) {
	open := strings.LastIndexByte(p, '[')
	if open < 0 || !strings.HasSuffix(p, "]") {
		return "", "", false
	}
	return p[:open], p[open+1 : len(p)-1], true
}

// ticketFacts gives found each ticket of a Viper clause: its receiver, its
// field, and the guards it stands under. in lists the predicates being opened.
func (t *translator) ticketFacts(clause string, guards, in []string, found func(recv, field string, guards []string)) {
	c := stripParens(clause)
	if rest, ok := strings.CutPrefix(c, "forall "); ok {
		if vars, body, ok := strings.Cut(rest, "::"); ok {
			body = strings.TrimSpace(body)
			for strings.HasPrefix(body, "{") && strings.Contains(body, "}") { // a trigger
				body = strings.TrimSpace(body[strings.Index(body, "}")+1:])
			}
			t.ticketFacts(body, append(slices.Clone(guards), forEachGuard+vars), in, found)
		}
		return
	}
	if i := indexTopLevel(c, "==>"); i >= 0 && indexTopLevel(c, "<==>") < 0 {
		t.ticketFacts(c[i+3:], append(slices.Clone(guards), stripParens(c[:i])), in, found)
		return
	}
	if i := indexTopLevel(c, "?"); i >= 0 {
		if j := indexTopLevel(c[i:], ":"); j >= 0 {
			t.ticketFacts(c[i+1:i+j], append(slices.Clone(guards), stripParens(c[:i])), in, found)
			t.ticketFacts(c[i+j+1:], append(slices.Clone(guards), "!("+stripParens(c[:i])+")"), in, found)
		}
		return
	}
	if cs := splitClauseAt(c, "&&"); len(cs) > 1 {
		if len(guards) > 0 && len(in) == 0 { // a conditional clause is told whole, a predicate's body is not
			guards = slices.Clone(guards)
			for _, conj := range cs {
				if indexTopLevel(conj, "==>") < 0 && strings.Contains(conj, "null") {
					guards = append(guards, besideGuard+stripParens(conj))
				}
			}
		}
		for _, conj := range cs {
			t.ticketFacts(conj, guards, in, found)
		}
		return
	}
	if x := t.assertGno[c]; x != "" {
		found(x, typeFact, guards)
		return
	}
	m := callHeadRe.FindStringSubmatch(c)
	if m == nil || parenClose(c, len(m[0])-1) != len(c)-1 {
		if t.holdsTicket(c) {
			found(c, unreadFact, guards)
		}
		return
	}
	args := splitClauseAt(c[len(m[0]):len(c)-1], ",")
	if m[1] == "acc" {
		arg := strings.TrimSpace(args[0])
		if h := callHeadRe.FindStringSubmatch(arg); h != nil && t.preds[h[1]] && parenClose(arg, len(h[0])-1) == len(arg)-1 {
			t.ticketFacts(arg, guards, in, found)
		} else if dot := strings.LastIndexByte(arg, '.'); dot > 0 && !strings.HasPrefix(arg[dot+1:], "slice_") {
			recv := arg[:dot]
			if strings.HasPrefix(arg[dot+1:], "elem_") {
				recv = arg // grantRecvText reads the whole location as s[i]
			}
			found(recv, arg[dot+1:], guards)
		}
		return
	}
	pa, ok := t.predAcc[m[1]]
	if t.predSays[m[1]] != "" && len(args) == 1 {
		found(strings.TrimSpace(args[0]), contentFact+m[1], guards)
		return
	}
	if !ok || pa.body == "" || len(pa.formals) != len(args) || slices.Contains(in, m[1]) {
		return
	}
	sub := map[string]string{}
	for i, f := range pa.formals {
		sub[f] = strings.TrimSpace(args[i])
	}
	body := reIdent.ReplaceAllStringFunc(noBraces(pa.body), func(w string) string {
		if a, ok := sub[w]; ok {
			return a
		}
		return w
	})
	t.ticketFacts(body, guards, append(slices.Clone(in), m[1]), found)
}

// holdsTicket: a ticket or a predicate stands somewhere in the clause.
func (t *translator) holdsTicket(clause string) bool {
	for _, w := range reCallWord.FindAllStringSubmatch(clause, -1) {
		if w[1] == "acc" || t.preds[w[1]] {
			return true
		}
	}
	return false
}

var reCallWord = regexp.MustCompile(`\b(\w+)\(`)

// noBraces is a predicate's body without the braces round it.
func noBraces(body string) string {
	body = strings.TrimSpace(body)
	if in, ok := strings.CutPrefix(body, "{"); ok {
		body = strings.TrimSpace(strings.TrimSuffix(in, "}"))
	}
	return body
}

// panicsFirst: no run of fd's body without the fact returns, writes or calls
// anything: it panics on f.path before.
func (t *translator) panicsFirst(fd *ast.FuncDecl, f ticketFact) bool {
	if fd == nil || fd.Body == nil || f.always {
		return false
	}
	w := &firstUse{ti: t.ti, fact: f, silent: t.silent[astDisplayName(fd)], deep: 4, rules: t.ti.rulesIn(fd.Body)}
	end := w.stmts(fd.Body.List)
	return end == useHit || end == useNone && w.silent && len(w.rules) == 0
}

type useEnd int

const (
	useNone useEnd = iota // nothing yet
	useHit                // it has panicked, or returned with nothing done
	useStop               // something may have happened
)

type firstUse struct {
	ti     *typeIndex
	fact   ticketFact
	silent bool        // the function promises nothing that a run writing nothing breaks
	deep   int         // how many more bodies of helpers may be read
	rules  []token.Pos // where the body states something, in order
}

// then is a, or b where nothing has happened yet.
func (a useEnd) then(b func() useEnd) useEnd {
	if a != useNone {
		return a
	}
	return b()
}

func (w *firstUse) exprs(es ...ast.Expr) useEnd {
	for _, e := range es {
		if end := w.expr(e); end != useNone {
			return end
		}
	}
	return useNone
}

// values is the right side of an assignment to n places: v, ok := x.(T) does
// not panic where v := x.(T) does.
func (w *firstUse) values(n int, es []ast.Expr) useEnd {
	if n == 2 && len(es) == 1 {
		if x, ok := ast.Unparen(es[0]).(*ast.TypeAssertExpr); ok {
			return w.expr(x.X)
		}
	}
	return w.exprs(es...)
}

// maybe is e where it may not be evaluated at all.
func (w *firstUse) maybe(end useEnd) useEnd {
	if end == useStop {
		return useStop
	}
	return useNone
}

func (w *firstUse) is(e ast.Expr) bool { return types.ExprString(ast.Unparen(e)) == w.fact.path }

// truth is cond's value in a run without the fact, where that is known.
func (w *firstUse) truth(cond ast.Expr) (val, known bool) {
	cond = ast.Unparen(cond)
	if w.fact.when != "" && types.ExprString(cond) == w.fact.when {
		return true, true
	}
	switch x := cond.(type) {
	case *ast.UnaryExpr:
		val, known = w.truth(x.X)
		return !val, known && x.Op == token.NOT
	case *ast.BinaryExpr:
		if x.Op == token.LAND || x.Op == token.LOR {
			a, ka := w.truth(x.X)
			b, kb := w.truth(x.Y)
			or := x.Op == token.LOR
			if ka && a == or || kb && b == or {
				return or, true
			}
			return !or, ka && kb
		}
		l, r := types.ExprString(ast.Unparen(x.X)), types.ExprString(ast.Unparen(x.Y))
		if w.fact.through {
			null := l == w.fact.path && r == "nil" || r == w.fact.path && l == "nil"
			return x.Op == token.EQL, null && (x.Op == token.EQL || x.Op == token.NEQ)
		}
		if s, i, ok := cutIndex(w.fact.path); ok && l == "len("+s+")" {
			switch {
			case x.Op == token.EQL && r == "0" && i == "0", x.Op == token.LEQ && r == i:
				return true, true
			case x.Op == token.NEQ && r == "0" && i == "0", x.Op == token.GTR && r == i:
				return false, true
			}
		}
	default:
		unlisted(x, 0) // not known
	}
	return false, false
}

// helper: a call that hands on the pointer to a body that panics on it first.
func (w *firstUse) helper(call *ast.CallExpr) useEnd {
	if w.deep == 0 || !w.fact.through {
		return useStop
	}
	var id *ast.Ident
	sel, _ := ast.Unparen(call.Fun).(*ast.SelectorExpr)
	if sel != nil {
		id = sel.Sel
	} else if id, _ = ast.Unparen(call.Fun).(*ast.Ident); id == nil {
		return useStop
	}
	fn, _ := w.ti.objectOf(id).(*types.Func)
	if fn == nil {
		return useStop
	}
	u := w.ti.codeIndexOf().decls[fn]
	if u == nil {
		return useStop
	}
	name := ""
	if sel != nil && u.recv != nil && w.is(sel.X) && types.Identical(u.sig.Recv().Type(), w.ti.typeOfAST(sel.X)) {
		name = u.sig.Recv().Name()
	}
	for i, a := range call.Args {
		if name == "" && w.is(a) && w.isPointer(a) && i < u.sig.Params().Len() && isPointer(u.sig.Params().At(i).Type()) {
			name = u.sig.Params().At(i).Name()
		}
	}
	if name == "" || name == "_" {
		return useStop
	}
	in := &firstUse{ti: w.ti, fact: ticketFact{path: name, through: true}, deep: w.deep - 1, rules: w.ti.rulesIn(u.body)}
	if in.stmts(u.body.List) == useHit {
		return useHit
	}
	return useStop
}

func (w *firstUse) isPointer(e ast.Expr) bool {
	typ := w.ti.typeOfAST(e)
	return typ != nil && isPointer(typ)
}

func (w *firstUse) expr(e ast.Expr) useEnd {
	switch x := e.(type) {
	case nil, *ast.Ident, *ast.BasicLit, *ast.FuncLit:
		return useNone
	case *ast.ParenExpr:
		return w.expr(x.X)
	case *ast.SelectorExpr:
		return w.expr(x.X).then(func() useEnd {
			if v, ok := w.ti.objectOf(x.Sel).(*types.Var); ok && v.IsField() && w.fact.through && w.is(x.X) && w.isPointer(x.X) {
				return useHit
			}
			return useNone
		})
	case *ast.StarExpr:
		return w.expr(x.X).then(func() useEnd {
			if w.fact.through && w.is(x.X) && w.isPointer(x.X) {
				return useHit
			}
			return useNone
		})
	case *ast.IndexExpr:
		return w.exprs(x.X, x.Index).then(func() useEnd {
			if !w.fact.through && w.is(x) {
				return useHit
			}
			return useNone
		})
	case *ast.SliceExpr:
		return w.exprs(x.X, x.Low, x.High, x.Max)
	case *ast.TypeAssertExpr:
		return w.expr(x.X).then(func() useEnd {
			if !w.fact.through && w.is(x) {
				return useHit
			}
			return useNone
		})
	case *ast.UnaryExpr:
		if x.Op == token.AND || x.Op == token.ARROW {
			if _, lit := ast.Unparen(x.X).(*ast.CompositeLit); !lit {
				return useStop
			}
		}
		return w.expr(x.X)
	case *ast.BinaryExpr:
		return w.expr(x.X).then(func() useEnd {
			if x.Op == token.LAND || x.Op == token.LOR {
				return w.maybe(w.expr(x.Y))
			}
			return w.expr(x.Y)
		})
	case *ast.CompositeLit:
		for _, el := range x.Elts {
			if kv, ok := el.(*ast.KeyValueExpr); ok {
				el = kv.Value
			}
			if end := w.expr(el); end != useNone {
				return end
			}
		}
		return useNone
	case *ast.CallExpr:
		if w.ti.isTypeAST(x.Fun) {
			return w.exprs(x.Args...)
		}
		b := w.ti.builtinAST(x.Fun)
		if b == "" {
			if end := w.expr(x.Fun); end != useNone {
				return end
			}
		}
		for _, a := range x.Args {
			if b != "" && w.ti.isTypeAST(a) {
				continue
			}
			if end := w.expr(a); end != useNone {
				return end
			}
		}
		switch b {
		case "panic":
			return useHit
		case "len", "cap", "min", "max", "new", "make":
			return useNone
		}
		if sel, ok := ast.Unparen(x.Fun).(*ast.SelectorExpr); ok && isRealmType(w.ti.typeOfAST(sel.X)) {
			return useNone // the VM's own: reads only
		}
		return w.helper(x)
	default:
		unlisted(x, 0) // stop: nothing is said of what follows
	}
	return useStop
}

// local: a write to e is seen by this run alone, and leaves the path as it was.
func (w *firstUse) local(e ast.Expr) bool {
	e = ast.Unparen(e)
	for { // a field of a struct held by value
		sel, ok := e.(*ast.SelectorExpr)
		if !ok {
			break
		}
		typ := w.ti.typeOfAST(sel.X)
		if typ == nil || !isStructValue(typ) {
			return false
		}
		if v, ok := w.ti.objectOf(sel.Sel).(*types.Var); !ok || !v.IsField() {
			return false
		}
		e = ast.Unparen(sel.X)
	}
	id, ok := e.(*ast.Ident)
	if !ok || slices.Contains(reIdent.FindAllString(w.fact.path+" "+w.fact.when, -1), id.Name) {
		return false // path would name another place from here on
	}
	o := w.ti.objectOf(id)
	return id.Name == "_" || o != nil && o.Parent() != w.ti.pkg.Scope()
}

func (w *firstUse) stmts(list []ast.Stmt) useEnd {
	for _, s := range list {
		if len(w.rules) > 0 && w.rules[0] < s.Pos() {
			return useStop // what it says is claimed before any panic
		}
		if end := w.stmt(s); end != useNone {
			return end
		}
	}
	return useNone
}

// branches is the end of a statement that runs one of bodies, or none of them.
func (w *firstUse) branches(all bool, bodies ...[]ast.Stmt) useEnd {
	hits := 0
	for _, b := range bodies {
		switch w.stmts(b) {
		case useStop:
			return useStop
		case useHit:
			hits++
		}
	}
	if all && hits == len(bodies) {
		return useHit
	}
	return useNone
}

func (w *firstUse) stmt(s ast.Stmt) useEnd {
	switch x := s.(type) {
	case *ast.EmptyStmt:
		return useNone
	case *ast.ExprStmt:
		return w.expr(x.X)
	case *ast.BlockStmt:
		return w.stmts(x.List)
	case *ast.DeclStmt:
		if g, ok := x.Decl.(*ast.GenDecl); ok {
			for _, sp := range g.Specs {
				if v, ok := sp.(*ast.ValueSpec); ok {
					if end := w.values(len(v.Names), v.Values); end != useNone {
						return end
					}
					for _, n := range v.Names {
						if n.Name == w.fact.when || n.Name == reIdent.FindString(w.fact.path) {
							return useStop // the name means another variable now
						}
					}
				}
			}
		}
		return useNone
	case *ast.AssignStmt:
		return w.assign(x.Lhs, x.Rhs)
	case *ast.IncDecStmt:
		return w.assign([]ast.Expr{x.X}, nil)
	case *ast.ReturnStmt:
		return w.exprs(x.Results...).then(func() useEnd {
			if w.silent {
				return useHit
			}
			return useStop
		})
	case *ast.IfStmt:
		if x.Init != nil {
			if end := w.stmt(x.Init); end != useNone {
				return end
			}
		}
		return w.expr(x.Cond).then(func() useEnd {
			var els []ast.Stmt
			if x.Else != nil {
				els = []ast.Stmt{x.Else}
			}
			if val, known := w.truth(x.Cond); known && val {
				return w.stmts(x.Body.List)
			} else if known {
				return w.stmts(els)
			}
			return w.branches(true, x.Body.List, els)
		})
	case *ast.SwitchStmt, *ast.TypeSwitchStmt:
		var bodies [][]ast.Stmt
		var body *ast.BlockStmt
		end := useNone
		if sw, ok := x.(*ast.SwitchStmt); ok {
			body = sw.Body
			if sw.Init != nil {
				end = w.stmt(sw.Init)
			}
			end = end.then(func() useEnd { return w.expr(sw.Tag) })
		} else {
			ts := x.(*ast.TypeSwitchStmt)
			body = ts.Body
			if ts.Init != nil {
				end = w.stmt(ts.Init)
			}
			end = end.then(func() useEnd { return w.stmt(ts.Assign) })
		}
		return end.then(func() useEnd {
			for _, c := range body.List {
				cc := c.(*ast.CaseClause)
				for _, e := range cc.List {
					if !w.ti.isTypeAST(e) && w.expr(e) == useStop {
						return useStop
					}
				}
				bodies = append(bodies, cc.Body)
			}
			return w.branches(false, bodies...)
		})
	case *ast.RangeStmt:
		return w.expr(x.X).then(func() useEnd {
			for _, v := range []ast.Expr{x.Key, x.Value} {
				if v != nil && !w.local(v) {
					return useStop
				}
			}
			return w.maybe(w.stmts(x.Body.List))
		})
	default:
		unlisted(x, 0) // stop: nothing is said of what follows
	}
	return useStop
}

func (w *firstUse) assign(lhs, rhs []ast.Expr) useEnd {
	local := true
	for _, l := range lhs {
		if w.local(l) {
			continue
		}
		local = false
		// The address's own parts come first, then the values, then the write.
		switch x := ast.Unparen(l).(type) {
		case *ast.SelectorExpr:
			l = x.X
		case *ast.StarExpr:
			l = x.X
		case *ast.IndexExpr:
			if end := w.expr(x.Index); end != useNone {
				return end
			}
			l = x.X
		case *ast.Ident: // writing a name uses no ticket
		default:
			unlisted(x, kLeads) // nothing else stands left of =
		}
		if end := w.expr(l); end != useNone {
			return end
		}
	}
	if end := w.values(len(lhs), rhs); end != useNone || local {
		return end
	}
	if len(lhs) == 1 && w.expr(lhs[0]) == useHit {
		return useHit
	}
	return useStop
}
