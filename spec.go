package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	"go/types"
	"maps"
	"math/big"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
)

// The ghost language: specifications written in Gno rather than in Viper.
//
// A spec and the code it constrains have to agree about the encoding -- that
// a field is T_f, that a struct value is an ADT, that a string is a sequence
// of bytes. Writing specs in raw Viper means the author has to know all of
// that, and every change to the encoding silently invalidates what they
// wrote. So a spec goes through the same name resolution and the same
// encoding decisions as the code.
//
// What v1 does not cover -- quantifiers, slice views, fold and unfold --
// stays available through `// @raw`, verbatim.

// specScope is what a name may refer to inside one function's contract: its
// receiver, parameters and results, then whatever the package declares.
type specScope struct {
	names map[string]types.Type
	recv  string // the receiver's name, one of names
	pkg   *types.Package
	// Inside a pure function the result is Viper's `result`, whatever the
	// Gno declaration called it.
	resultName string
	// `result` is reserved in Viper, so an assumed method renames it.
	resultAlias string
	// Why `result` is refused: the method has no single result.
	noResult string
	// Go name -> the name renameShadowing gave a parameter shadowing a
	// package function: the contract means the parameter, as the body does.
	renamed map[string]string
	// True while translating a predicate body (which has no method-entry
	// parameter-bounds inhale, so acc(slice) carries slice header bounds).
	inPred bool
	// True while translating an `assume func` contract (whose slice return
	// values have no method-entry inhale for callers).
	inAssume bool
	// True when the `assume func` targets an imported package's function/method:
	// its clauses must never capture globals or package vars of the importing package.
	externalAssume bool
	// True while translating a `requires` or `preserves` clause (forbids old/result).
	inRequires bool
	// True while translating a pure function (forbids old).
	inPure bool
	// True where a text is taken as given although nothing here proves it:
	// a plain assume, and what a contract says of a function value's call.
	given bool
	strict bool // a clause may use this text under a `!`: see specTrans.strict
	// Return value names forbidden in preconditions (`requires` / `preserves`).
	resultVars map[string]bool
	// Quantifier variables: never a body local, even in a ghost statement.
	bound map[string]bool
	// res0, result: what else the program calls so, when the result is unnamed.
	clash map[string]string
}

func (sc *specScope) markResultVar(name string) {
	if name == "" {
		return
	}
	if sc.resultVars == nil {
		sc.resultVars = map[string]bool{}
	}
	sc.resultVars[name] = true
}

// spelled is the name the tree now has for the parameter or result a rule
// calls name: one that shares a function's name was renamed.
func (sc *specScope) spelled(name string) string {
	if gno, ok := sc.renamed[name]; ok {
		return gno
	}
	return name
}

// scopeFor builds the scope of a function's contract from go/types, so a
// specification resolves names against the real program.
func (t *translator) scopeFor(fd *gnolang.FuncDecl) *specScope {
	sc := &specScope{names: map[string]types.Type{}, pkg: t.ti.pkg}
	if t.ti == nil || t.ti.pkg == nil {
		return sc
	}
	sig := t.signatureOf(fd)
	if sig == nil {
		return sc
	}
	paramOrRecv := map[string]bool{}
	if recv := sig.Recv(); recv != nil && recv.Name() != "" {
		sc.names[recv.Name()], sc.recv = recv.Type(), recv.Name()
		paramOrRecv[recv.Name()] = true
	}
	add := func(tup *types.Tuple, isParam bool) {
		for i := 0; i < tup.Len(); i++ {
			if v := tup.At(i); v.Name() != "" {
				sc.names[v.Name()] = v.Type()
				if isParam {
					paramOrRecv[v.Name()] = true
				} else if !paramOrRecv[v.Name()] {
					sc.markResultVar(v.Name())
				}
			}
		}
	}
	add(sig.Params(), true)
	add(sig.Results(), false)
	sc.renamed = map[string]string{}
	rename := func(goName string, gno gnolang.Name) {
		if goName != "" && goName != string(gno) {
			sc.renamed[goName] = string(gno)
		}
	}
	if recv := sig.Recv(); recv != nil && fd.IsMethod {
		rename(recv.Name(), fd.Recv.Name)
	}
	for _, pair := range []struct {
		tup *types.Tuple
		fs  gnolang.FieldTypeExprs
	}{{sig.Params(), fd.Type.Params}, {sig.Results(), fd.Type.Results}} {
		if pair.tup.Len() == len(pair.fs) {
			for i := range pair.fs {
				rename(pair.tup.At(i).Name(), pair.fs[i].Name)
			}
		}
	}
	// An unnamed result is still nameable: the generated method calls it
	// res0, res1 and so on, and a contract that wants a field of one --
	// `acc(res0.set)` -- needs its type and not just the name.
	for i := 0; i < sig.Results().Len(); i++ {
		if v := sig.Results().At(i); noName(v) {
			rn := fmt.Sprintf("res%d", i)
			sc.noteClash(rn, t.nameClash(rn, sig))
			sc.names[rn] = v.Type()
			if !paramOrRecv[rn] {
				sc.markResultVar(rn)
			}
		}
	}
	// Beside a named result, a parameter called result is only that parameter.
	if sig.Results().Len() == 1 && (noName(sig.Results().At(0)) || !paramOrRecv["result"] && !sc.resultVars["result"]) {
		sc.noteClash("result", t.nameClash("result", sig))
	}
	if sig.Results().Len() > 1 && noName(sig.Results().At(0)) {
		sc.noteClash("result", t.nameClash("result", sig))
	}
	if sig.Results().Len() == 1 && !paramOrRecv["result"] {
		sc.markResultVar("result")
	}
	return sc
}

// noName: no Gno code can say v.
func noName(v *types.Var) bool { return v.Name() == "" || v.Name() == "_" }

// litSigAttr holds the signature of a function literal on the declaration its
// body is translated as, which has no name to look up.
const litSigAttr gnolang.GnoAttribute = "gnoprove:litSig"

// signatureOf finds the go/types signature of a declared function, looking
// through the package scope for a function and through the receiver's method
// set for a method.
func (t *translator) signatureOf(fd *gnolang.FuncDecl) *types.Signature {
	pkg := t.ti.pkg
	if pkg == nil {
		return nil
	}
	if sig, ok := fd.GetAttribute(litSigAttr).(*types.Signature); ok {
		return sig
	}
	if !fd.IsMethod {
		obj := pkg.Scope().Lookup(string(fd.Name))
		fn, ok := obj.(*types.Func)
		if name := string(fd.Name); !ok && (name == "init" || name == "_") {
			return nil
		} else if !ok {
			return t.noSignature(fd)
		}
		sig, _ := fn.Type().(*types.Signature)
		return sig
	}
	recv := strings.TrimPrefix(gnoTypeString(fd.Recv.Type), "*")
	obj := pkg.Scope().Lookup(recv)
	named, ok := obj.(*types.TypeName)
	if !ok {
		return t.noSignature(fd)
	}
	n, ok := named.Type().(*types.Named)
	if !ok {
		return t.noSignature(fd)
	}
	for i := 0; i < n.NumMethods(); i++ {
		m := n.Method(i)
		if m.Name() == string(fd.Name) {
			sig, _ := m.Type().(*types.Signature)
			return sig
		}
	}
	return t.noSignature(fd)
}

// noSignature: fd was not found, which only a file go/types did not read, a
// test file, explains.
func (t *translator) noSignature(fd *gnolang.FuncDecl) *types.Signature {
	if slices.ContainsFunc(t.ti.goFiles, func(f *ast.File) bool {
		return filepath.Base(t.ti.goFset.Position(f.Package).Filename) == t.ti.self
	}) {
		panic(unlistedKind{check: "signatureOf", n: fd})
	}
	return nil
}

// cutSpecKW splits a leading specification keyword followed by ASCII space,
// tab, CR/LF, or end-of-string. Matching tabs prevents whitespace evasion
// (e.g. `ensures\t[A, B]` falling through to verbatim Viper).
func cutSpecKW(s, kw string) (string, bool) {
	if !strings.HasPrefix(s, kw) {
		return "", false
	}
	r := s[len(kw):]
	if r == "" {
		return "", true
	}
	if r[0] == ' ' || r[0] == '\t' || r[0] == '\r' || r[0] == '\n' {
		return strings.TrimSpace(r), true
	}
	return "", false
}

// packageClause translates a rule written at package level where it lands on
// one function. Its names mean what the package declares, whatever fd's own
// are called; own lists the ones it may take from fd (a rule's cur, a type
// rule's object). Any other name of fd's would be captured, so it is refused.
func (t *translator) packageClause(line string, sc *specScope, fd *gnolang.FuncDecl, own ...string) string {
	at := *sc
	at.names, at.renamed = maps.Clone(sc.names), maps.Clone(sc.renamed)
	at.resultVars = maps.Clone(sc.resultVars)
	_, expr, _ := strings.Cut(strings.TrimSpace(line), " ")
	p := readPromise(expr)
	names, ok := p.names, p.read
	for _, n := range slices.Sorted(maps.Keys(sc.names)) {
		if slices.Contains(own, n) || ok && !names[n] {
			continue
		}
		if !ok || !t.packageName(n) {
			t.specClauseErr(fd, line, fmt.Sprintf("it applies to the whole package, so it cannot name %s, which only this function declares", n))
			return ""
		}
		delete(at.names, n)
		delete(at.renamed, n)
		delete(at.resultVars, n)
	}
	return t.specClause(line, &at, fd)
}

// packageName: n means something outside any function: the package declares
// it, this file imports it, or it is built in.
func (t *translator) packageName(n string) bool {
	if t.ti == nil || t.ti.pkg == nil {
		return false
	}
	return t.ti.pkg.Scope().Lookup(n) != nil || t.ti.fileImports[n] != nil || types.Universe.Lookup(n) != nil
}

// specClause translates one `// @` line. The keyword is passed through and
// the expression after it is translated from Gno.
func (t *translator) specClause(line string, sc *specScope, fd *gnolang.FuncDecl) string {
	if rest, ok := cutSpecKW(line, "raw"); ok {
		if rest == "" {
			t.specClauseErr(fd, line, "expected Viper text after raw")
			return ""
		}
		if hasUnclosedBlockComment(rest) {
			t.specClauseErr(fd, line, "unclosed block comment in raw clause")
			return ""
		}
		if why := goesOn(rest, true); why != "" {
			t.specClauseErr(fd, line, why)
			return ""
		}
		t.rawTexts = append(t.rawTexts, rest)
		t.noteUserRawViper("raw clause: " + rest)
		t.noteEmittedRawClause(rest, fd)
		return rest // verbatim Viper, the escape hatch
	}
	for _, kw := range []string{"requires", "ensures", "invariant", "preserves", "decreases"} {
		rest, ok := cutSpecKW(line, kw)
		if !ok {
			continue
		}
		if rest == "" {
			if kw == "decreases" {
				return "decreases"
			}
			t.specClauseErr(fd, line, "expected an expression after "+kw)
			return ""
		}
		// `cb is NodeVisitor` binds a parameter to a callback contract, and
		// with it the right to use whatever that callback captured: calling
		// it is impossible otherwise. The binding itself is an assumption
		// about every caller, so it is also reported as a premise.
		if param, binding, bound := strings.Cut(strings.TrimSpace(rest), " is "); bound {
			param, binding = strings.TrimSpace(param), strings.TrimSpace(binding)
			if kw != "requires" && token.IsIdentifier(param) {
				t.specClauseErr(fd, line, "unsupported: only a requires binds a callback, for only that makes each caller's function checked: write requires "+rest)
				return ""
			}
			if !token.IsIdentifier(param) {
				t.specClauseErr(fd, line, fmt.Sprintf("callback binding subject %q must be a parameter identifier", param))
				return ""
			}
			if _, inScope := sc.names[param]; !inScope {
				t.specClauseErr(fd, line, fmt.Sprintf("callback binding subject %q is not a parameter in scope", param))
				return ""
			}
			if sc.recv != "" && param == sc.recv {
				t.specClauseErr(fd, line, fmt.Sprintf("unsupported: %s is the receiver, and no call checks what a receiver is: pass the function as a parameter", param))
				return ""
			}
			contract, ctx := binding, []string(nil)
			// `cb is IterCb(t, start, end)` also names the context the
			// callback's clauses read: the first parameters of the contract,
			// supplied by the call (the tree and its range) rather than by
			// the walk. They become parameters of the lifted literal.
			if open := strings.Index(binding, "("); open >= 0 {
				shut := strings.LastIndex(binding, ")")
				if shut < open || strings.TrimSpace(binding[shut+1:]) != "" {
					t.specClauseErr(fd, line, "expected `)` after the context")
					return ""
				}
				contract = strings.TrimSpace(binding[:open])
				for _, n := range strings.Split(binding[open+1:shut], ",") {
					if n = strings.TrimSpace(n); n != "" {
						ctx = append(ctx, n)
					}
				}
			}
			if !token.IsIdentifier(contract) || !t.contracts[contract] {
				t.specClauseErr(fd, line, fmt.Sprintf("no contract named %s", contract))
				return ""
			}
			cp := t.contractParams[contract]
			if len(ctx) > len(cp) {
				t.specClauseErr(fd, line, fmt.Sprintf("%s has %d parameters, not %d context names", contract, len(cp), len(ctx)))
				return ""
			}
			for i, n := range ctx {
				if cp[i] != n {
					t.specClauseErr(fd, line, fmt.Sprintf("context %s is not parameter %d of %s", n, i+1, contract))
					return ""
				}
			}
			name := sc.spelled(param)
			t.callbackOf[name] = contract
			t.noteSpecCall(ident(contract))
			if len(ctx) > 0 {
				t.callbackCtx[name] = ctx
			}
			// Named by the function it belongs to: two functions' cb are
			// different callbacks, and the report should say whose.
			where := param
			if fd != nil {
				where = t.declName(fd) + "." + param
			}
			t.bindings = append(t.bindings, fmt.Sprintf("%s is %s", where, binding))
			return fmt.Sprintf("requires ClosureEnv(%s)\n  ensures  ClosureEnv(%s)", ident(name), ident(name))
		}
		// `self` in a contract is a method value's receiver: the value carries
		// the clause in its env, and each fit translates it per receiver type.
		if _, bound := sc.names["self"]; fd == nil && !bound {
			if p := readPromise(rest); p.read && p.names["self"] {
				for _, n := range slices.Sorted(maps.Keys(p.names)) {
					if _, other := sc.names[n]; n == "result" || n == "old" || (n != "self" && other) {
						t.errs = append(t.errs, fmt.Sprintf("0: in `%s`: a clause naming self may name nothing else "+
							"of the contract, nor old: it names %s", strings.TrimSpace(line), n))
						return ""
					}
				}
				t.selfMarks++
				return kw + " " + selfMark + strings.TrimSpace(rest)
			}
		}
		clauseSC := *sc
		if kw == "requires" || kw == "preserves" {
			clauseSC.inRequires = true
		}
		var out, err string
		if kw == "decreases" {
			trimmedRest := strings.TrimSpace(rest)
			if trimmedRest == "*" || trimmedRest == "_" {
				out = trimmedRest
			} else {
				var decType types.Type
				out, decType, err = t.specExprWithType(trimmedRest, &clauseSC, fd, nil)
				if err == "" && decType != nil {
					if vt := t.viperOf(decType); vt != "" && vt != "Int" && vt != "Ref" {
						err = fmt.Sprintf("decreases measure must have integer type, got %s", decType.String())
					}
				}
			}
		} else {
			out, err = t.specBoolExpr(strings.TrimSpace(rest), &clauseSC, fd)
		}
		if err != "" {
			// A ghost declaration has no enclosing function to blame.
			if fd == nil {
				t.errs = append(t.errs, fmt.Sprintf("0: in `%s`: %s", strings.TrimSpace(line), err))
			} else {
				t.errorf(fd.GetSpan(), "in `%s`: %s", strings.TrimSpace(line), err)
			}
			return ""
		}
		if kw == "preserves" {
			return "requires " + out + "\n  ensures  " + out
		}
		return kw + " " + out
	}
	// Not a clause we know: refuse unclosed block comments so a single line
	// cannot comment out generated Viper, record raw usage for -strict-ai, and
	// inspect whatever Viper text is emitted so unchecked assumptions stay on PREMISES.
	if hasUnclosedBlockComment(line) {
		t.specClauseErr(fd, line, "unclosed block comment in ghost clause")
		return ""
	}
	if why := goesOn(line, true); why != "" {
		t.specClauseErr(fd, line, why)
		return ""
	}
	t.rawTexts = append(t.rawTexts, line)
	t.noteUserRawViper("raw clause: " + line)
	t.noteEmittedRawClause(line, fd)
	return line
}

func (t *translator) specClauseErr(fd *gnolang.FuncDecl, line, msg string) {
	if fd == nil {
		t.errs = append(t.errs, fmt.Sprintf("0: in `%s`: %s", strings.TrimSpace(line), msg))
	} else {
		t.errorf(fd.GetSpan(), "in `%s`: %s", strings.TrimSpace(line), msg)
	}
}

// selfMark keeps a contract's clause on `self` out of C_call: `requires
// true`, with the clause as a comment that a method value's fit reads back.
const selfMark = "true // on self, carried by the value: "

var reSelf = regexp.MustCompile(`\bself\b`)

// specExpr parses a Gno expression and emits its Viper form.
func (t *translator) specExpr(src string, sc *specScope, fd *gnolang.FuncDecl) (string, string) {
	s := &specTrans{t: t, sc: sc, fd: fd}
	out := s.text(strings.TrimSpace(src))
	return t.slotEnvs(out), s.err
}

// specExprWithType parses a Gno expression, returns its Viper form, inferred
// Go type (or nil if indeterminate), and any translation error.
// want is the type it is put in, or nil.
func (t *translator) specExprWithType(src string, sc *specScope, fd *gnolang.FuncDecl, want types.Type) (string, types.Type, string) {
	s := &specTrans{t: t, sc: sc, fd: fd, want: want}
	trimmed := strings.TrimSpace(src)
	out := s.text(trimmed)
	if s.err != "" {
		return t.slotEnvs(out), nil, s.err
	}
	return t.slotEnvs(out), s.inferTopType(trimmed), ""
}

// specBoolExpr parses a Gno assertion/boolean specification clause and rejects
// top-level non-boolean expressions (e.g. `requires 1`).
func (t *translator) specBoolExpr(src string, sc *specScope, fd *gnolang.FuncDecl) (string, string) {
	s := &specTrans{t: t, sc: sc, fd: fd, wantBool: true}
	out := s.text(strings.TrimSpace(src))
	return t.slotEnvs(out), s.err
}

// specStmt is specExpr for a ghost STATEMENT, which is about the body's
// state rather than about the parameters as they were passed.
func (t *translator) specStmt(src string, sc *specScope, fd *gnolang.FuncDecl) (string, string) {
	s := &specTrans{t: t, sc: sc, fd: fd, inBody: true}
	out := s.text(strings.TrimSpace(src))
	return t.slotEnvs(out), s.err
}

// specBoolStmt is specStmt for boolean/assertion ghost statements
// (invariant, assert, assume, inhale, exhale).
func (t *translator) specBoolStmt(src string, sc *specScope, fd *gnolang.FuncDecl) (string, string) {
	s := &specTrans{t: t, sc: sc, fd: fd, inBody: true, wantBool: true}
	out := s.text(strings.TrimSpace(src))
	return t.slotEnvs(out), s.err
}

// validPredApp reports whether translated Viper expression vpr is syntactically
// a predicate application (`P(args)` or `acc(P(args)[, perm])`) and does not
// name a known pure function, method, or Viper builtin.
func (t *translator) validPredApp(vpr string) bool {
	c := strings.TrimSpace(vpr)
	for strings.HasPrefix(c, "(") && parenClose(c, 0) == len(c)-1 {
		c = strings.TrimSpace(c[1 : len(c)-1])
	}
	if strings.HasPrefix(c, "acc(") && parenClose(c, 3) == len(c)-1 {
		inner := strings.TrimSpace(c[4 : len(c)-1])
		parts := splitClauseAt(inner, ",")
		if len(parts) < 1 || len(parts) > 2 {
			return false
		}
		c = strings.TrimSpace(parts[0])
	}
	m := callHeadRe.FindStringSubmatch(c)
	if m == nil || parenClose(c, len(m[0])-1) != len(c)-1 {
		return false
	}
	name := m[1]
	if viperBuiltin[name] || name == "acc" || name == "old" || name == "perm" || name == "unfolding" {
		return false
	}
	if t != nil {
		if t.pure[name] || t.pureDecls[name] {
			return false
		}
		if _, isGhostFn := t.ghostResult[name]; isGhostFn {
			return false
		}
	}
	return true
}

// text translates a specification expression, which Go's parser cannot read
// whole: `forall k int :: P` is not Go syntax, so the quantifiers are peeled
// off here and the rest handed to the parser.
func (s *specTrans) text(src string) string {
	want := s.want // only the whole expression goes there, not its parts
	s.want = nil
	src, bad := s.sugar().desugar(src)
	if bad != "" {
		return s.fail("%s", bad)
	}
	if q, ok := splitQuantifier(src); ok {
		if want != nil && types.IsInterface(want) {
			return s.fail("unsupported: a quantifier put in an interface")
		}
		return s.quantifier(q)
	}
	// `unfolding P in e` reads under a predicate without opening it for
	// good. Not Go syntax, so it is peeled off like the quantifiers.
	if rest, ok := strings.CutPrefix(src, "unfolding "); ok {
		if at := indexTopLevel(rest, " in "); at >= 0 {
			predTrans := &specTrans{t: s.t, sc: s.sc, fd: s.fd, inBody: s.inBody, inTrigger: s.inTrigger}
			pred := predTrans.text(strings.TrimSpace(rest[:at]))
			if predTrans.err != "" {
				return s.fail("%s", predTrans.err)
			}
			if !s.t.validPredApp(pred) {
				return s.fail("unfolding target must be a predicate application, got `%s`", strings.TrimSpace(rest[:at]))
			}
			s.want = want
			body := s.text(strings.TrimSpace(rest[at+4:]))
			return fmt.Sprintf("(unfolding %s in %s)", pred, body)
		}
	}
	e, err := goTree(src)
	if err != nil {
		return s.fail("cannot parse: %v", err)
	}
	if s.holds == nil {
		s.holds = map[ast.Expr]bool{}
	}
	heldQuantifiers(e, s.holds)
	// A failed v.(T) panics on the VM, so the clause holds only with its tests.
	text, def := s.sub(e)
	text = s.into(e, text, want)
	if s.wantBool && s.err == "" {
		if sv := s.knownSort(e); sv != "" && sv != "Bool" {
			return s.fail("type mismatch in specification: clause expects Bool, got %s", sv)
		}
	}
	if def != "" && !s.inTrigger {
		return fmt.Sprintf("(%s && (%s))", def, text)
	}
	return text
}

// heldQuantifiers marks the quantifiers of e that stand under no negation, so
// that proving more of one only proves more of e.
func heldQuantifiers(e ast.Expr, held map[ast.Expr]bool) {
	switch x := e.(type) {
	case *ast.ParenExpr:
		heldQuantifiers(x.X, held)
	case *ast.BinaryExpr:
		if x.Op == token.LAND || x.Op == token.LOR {
			heldQuantifiers(x.X, held)
			heldQuantifiers(x.Y, held)
		}
	case *ast.CallExpr:
		fn, ok := x.Fun.(*ast.Ident)
		switch {
		case !ok:
		case fn.Name == "__quant__" && len(x.Args) == 1:
			held[x.Args[0]] = true
		case fn.Name == "implies" && len(x.Args) == 2:
			heldQuantifiers(x.Args[1], held)
		case fn.Name == "ite" && len(x.Args) == 3:
			heldQuantifiers(x.Args[1], held)
			heldQuantifiers(x.Args[2], held)
		}
	default:
		unlisted(e, 0) // one left unmarked is read the strict way
	}
}

// quantified is `forall k T :: {trigger} body`, taken apart.
type quantified struct {
	kind string // forall or exists
	name string
	typ  string
	body string
}

// splitQuantifier recognises a leading quantifier and splits it at the
// first `::` outside brackets.
func splitQuantifier(src string) (quantified, bool) {
	var q quantified
	for _, kw := range []string{"forall ", "exists "} {
		if strings.HasPrefix(src, kw) {
			q.kind = strings.TrimSpace(kw)
			break
		}
	}
	if q.kind == "" {
		return q, false
	}
	at := indexTopLevel(src, "::")
	if at < 0 {
		return q, false
	}
	head := strings.Fields(strings.TrimSpace(src[len(q.kind):at]))
	if len(head) != 2 {
		return q, false
	}
	q.name, q.typ = head[0], head[1]
	q.body = strings.TrimSpace(src[at+2:])
	return q, true
}

// indexTopLevel finds sep outside any brackets, quoted text and comments.
func indexTopLevel(src, sep string) int {
	depth := 0
	for i := 0; i+len(sep) <= len(src); i++ {
		c := src[i]
		if c == '"' || c == '\'' || c == '`' {
			i = scanQuoted(src, i) - 1
			continue
		}
		if c == '/' && i+1 < len(src) && (src[i+1] == '/' || src[i+1] == '*') {
			i = scanComment(src, i) - 1
			continue
		}
		switch c {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		}
		if depth == 0 && strings.HasPrefix(src[i:], sep) {
			return i
		}
	}
	return -1
}

// scanQuoted returns the index just past the quoted literal starting at
// src[i] ("…", '…' or `…`). The standard quotes honour backslash escapes; a
// backtick raw string does not, so a trailing `\` cannot eat its close.
func scanQuoted(src string, i int) int {
	q := src[i]
	for j := i + 1; j < len(src); j++ {
		if src[j] == q {
			return j + 1
		}
		if q != '`' && src[j] == '\\' {
			j++
		}
	}
	return len(src)
}

// scanComment returns the index just past the comment starting at src[i]
// ("//" to end of line, "/*" to "*/"); unterminated runs to the end.
func scanComment(src string, i int) int {
	if src[i+1] == '/' {
		if j := strings.IndexByte(src[i:], '\n'); j >= 0 {
			return i + j + 1
		}
		return len(src)
	}
	if j := strings.Index(src[i+2:], "*/"); j >= 0 {
		return i + 2 + j + 2
	}
	return len(src)
}

// stripComments replaces /* */ and drops // comments outside quoted text, so
// only code is left for the operator scans.
func stripComments(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '"' || c == '\'' || c == '`':
			j := scanQuoted(s, i)
			b.WriteString(s[i:j])
			i = j - 1
		case c == '/' && i+1 < len(s) && s[i+1] == '/':
			return strings.TrimSpace(b.String())
		case c == '/' && i+1 < len(s) && s[i+1] == '*':
			i = scanComment(s, i) - 1
			b.WriteByte(' ')
		default:
			b.WriteByte(c)
		}
	}
	return strings.TrimSpace(b.String())
}

// quantifier binds the variable, translates any triggers, then the body --
// which may be another quantifier. Untriggered nested ones of one kind become
// one quantifier, so a trigger on the innermost covers every variable.
func (s *specTrans) quantifier(q quantified) string {
	sc := s.sc
	var vars, names, ranges, strs []string
	kind := q.kind
	for {
		goType := s.t.resolveTypeName(q.typ)
		if goType == nil {
			return s.fail("unknown type %s in %s", q.typ, q.kind)
		}
		viper := s.t.viperOf(goType)
		if viper == "" {
			return s.fail("cannot quantify over %s", q.typ)
		}
		sc = sc.withBound(q.name, goType)
		vars = append(vars, ident(q.name)+": "+viper)
		names = append(names, q.name)
		if kind == "exists" || s.strict || s.sc.strict || s.assumed() && !boundedBy(q.body, q.name) {
			in, ok := s.t.valueRange(ident(q.name), goType, 0)
			given := kind != "exists" && !s.strict && !s.sc.strict
			if !ok && given && s.sc.inAssume && s.t.shipped {
				in, ok = s.t.narrowRange(ident(q.name), goType, 0)
			}
			// A shipped rule holds of every list of numbers, bytes or not. An
			// author's is true of strings alone: its trigger must see to it.
			if given || s.t.shipped && s.sc.inAssume {
				in = slices.DeleteFunc(in, func(r string) bool { return strings.HasPrefix(r, "(forall ") })
				if isString(goType) && !s.t.shipped {
					strs = append(strs, q.name)
				}
			}
			if !ok {
				return s.fail("%s over %s is unsupported here: the values of that type cannot be told from others", kind, q.typ)
			}
			ranges = append(ranges, in...)
		} else {
			in, ok := s.t.narrowRange(ident(q.name), goType, 0)
			if !ok {
				return s.fail("%s over %s is unsupported here: the values of that type cannot be told from others", kind, q.typ)
			}
			ranges = append(ranges, in...)
		}
		next, ok := splitQuantifier(q.body)
		if !ok || next.kind != q.kind {
			break
		}
		q.name, q.typ, q.body = next.name, next.typ, next.body
	}

	// A ghost statement's quantifier reads the body's state too.
	inner := &specTrans{t: s.t, sc: sc, fd: s.fd, inBody: s.inBody, strict: s.strict}
	triggers, body := splitTriggers(q.body)
	if len(triggers) == 0 {
		// No trigger is a gamble on the prover's inference; refused, except a
		// permission over slice elements, which Silicon's QPs trigger themselves
		// (its only term, aloc(arr, off + k), holds arithmetic).
		trig, ok := inner.inferTrigger(body, names)
		if ok {
			triggers = []string{trig}
		} else if !strings.Contains(body, "acc(") {
			return s.fail("%s over %s has no term that can trigger it; write one as {term}", kind, strings.Join(names, ", "))
		}
	}
	// No permission is added for the elements a for each reads: a share beside
	// the author's ownsAll sums past whole, so only an empty slice would do.
	var parts []string
	outer := s.t.placed
	defer func() { s.t.placed = outer }()
	for _, trig := range triggers {
		var terms []string
		s.t.placed, s.t.keyPlaced = map[string]bool{}, false
		trigTrans := &specTrans{t: s.t, sc: inner.sc, fd: s.fd, inTrigger: true, inBody: s.inBody}
		for _, term := range splitArgs(trig) {
			text := trigTrans.text(term)
			terms = append(terms, text)
		}
		if trigTrans.err != "" && s.err == "" {
			s.err = trigTrans.err
		}
		for _, name := range strs {
			if !s.t.placed[name] && s.err == "" {
				return s.fail("unsupported: a list of numbers may stand for %s in {%s}, and this forall is taken as given: trigger it by %s as the argument of a function or the key of a map", name, trig, name)
			}
		}
		if len(strs) > 0 && s.t.keyPlaced {
			at := gnolang.Span{}
			if s.fd != nil {
				at = s.fd.GetSpan()
			}
			s.t.stringKeyRule = &at
		}
		parts = append(parts, "{"+strings.Join(terms, ", ")+"}")
	}
	if len(strs) > 0 && len(triggers) == 0 {
		return s.fail("unsupported: a list of numbers may stand for %s, and this forall is taken as given: write a trigger with %s as the argument of a function or the key of a map", strs[0], strs[0])
	}
	s.t.placed = outer
	inner.wantBool = true
	out := inner.text(body)
	if inner.err != "" && s.err == "" {
		s.err = inner.err
	}
	if s.err == "" && q.kind == "exists" && hasImpureResource(out, s.t.preds) {
		s.err = "exists quantifier cannot contain permission/acc(...) or predicate assertions"
	}
	trigger := ""
	if len(parts) > 0 {
		trigger = strings.Join(parts, " ") + " "
	}
	// Viper's Int has no width. An int in a clause's own forall stays a whole
	// number, like contract arithmetic: the stronger thing to prove.
	if len(ranges) > 0 {
		op := " ==> "
		if kind == "exists" {
			op = " && "
		}
		out = strings.Join(ranges, " && ") + op + "(" + out + ")"
	}
	return fmt.Sprintf("(%s %s :: %s%s)", q.kind, strings.Join(vars, ", "), trigger, out)
}

// assumed: a reader of this text takes it as given, and in Go's meaning.
func (s *specTrans) assumed() bool {
	return s.sc.inRequires || s.sc.inAssume || s.sc.inPred || s.sc.inPure || s.sc.given
}

// boundedBy: the quantifier's body speaks only of a name that is a number, or
// between a number and a length or another number, so a range adds nothing.
func boundedBy(body, name string) bool {
	if next, ok := splitQuantifier(body); ok {
		return next.name != name && boundedBy(next.body, name)
	}
	_, body = splitTriggers(body)
	e, err := goTree(body)
	if err != nil {
		return false
	}
	is := func(e ast.Expr) bool { id, ok := ast.Unparen(e).(*ast.Ident); return ok && id.Name == name }
	number := func(e ast.Expr) bool { // one an int64 holds
		v, _ := numberIn(e)
		return v != nil && v.IsInt64()
	}
	size := func(e ast.Expr) bool { // a length, or a number that is not negative
		if c, ok := ast.Unparen(e).(*ast.CallExpr); ok {
			return types.ExprString(c.Fun) == "len"
		}
		v, _ := numberIn(e)
		return v != nil && v.IsInt64() && v.Sign() >= 0
	}
	low, high := false, false
	var walk func(e ast.Expr)
	walk = func(e ast.Expr) {
		x, ok := ast.Unparen(e).(*ast.BinaryExpr)
		if !ok {
			return
		}
		small, big := x.X, x.Y
		switch x.Op {
		case token.LAND:
			walk(x.X)
			walk(x.Y)
			return
		case token.EQL:
			if is(small) && number(big) || is(big) && number(small) {
				low, high = true, true
			}
			return
		case token.GEQ, token.GTR:
			small, big = big, small
		case token.LEQ, token.LSS:
		default:
			return
		}
		low = low || is(big) && number(small)
		if sum, ok := ast.Unparen(small).(*ast.BinaryExpr); ok && sum.Op == token.ADD && size(sum.Y) {
			small = sum.X // less than the sum
		}
		high = high || is(small) && (number(big) || size(big))
	}
	for { // a ==> (b ==> c) holds where a or b does not
		call, ok := ast.Unparen(e).(*ast.CallExpr)
		if !ok || types.ExprString(call.Fun) != "implies" || len(call.Args) != 2 {
			return low && high
		}
		walk(call.Args[0])
		e = call.Args[1]
	}
}

// numberIn is the whole number a literal spells, with a minus or without.
func numberIn(e ast.Expr) (*big.Int, bool) {
	switch x := ast.Unparen(e).(type) {
	case *ast.BasicLit:
		if x.Kind == token.INT {
			return new(big.Int).SetString(x.Value, 0)
		}
	case *ast.UnaryExpr:
		if v, ok := numberIn(x.X); ok && x.Op == token.SUB {
			return v.Neg(v), true
		}
	default:
		unlisted(e, 0) // no bound is seen, so the range is written out
	}
	return nil, false
}

// splitTriggers peels any {...} groups from the front of a quantifier body.
func splitTriggers(body string) ([]string, string) {
	var triggers []string
	for strings.HasPrefix(body, "{") {
		end := indexTopLevelClose(body)
		if end < 0 {
			break
		}
		triggers = append(triggers, body[1:end])
		body = strings.TrimSpace(body[end+1:])
	}
	return triggers, body
}

func indexTopLevelClose(src string) int {
	depth := 0
	for i := 0; i < len(src); i++ {
		if src[i] == '"' || src[i] == '\'' || src[i] == '`' {
			i = scanQuoted(src, i) - 1
			continue
		}
		if src[i] == '/' && i+1 < len(src) && (src[i+1] == '/' || src[i+1] == '*') {
			i = scanComment(src, i) - 1
			continue
		}
		switch src[i] {
		case '{', '(', '[':
			depth++
		case '}', ')', ']':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

// splitArgs divides a trigger group on top-level commas.
func splitArgs(src string) []string {
	var out []string
	depth, last := 0, 0
	for i := 0; i < len(src); i++ {
		switch src[i] {
		case '"', '\'', '`':
			i = scanQuoted(src, i) - 1
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		case ',':
			if depth == 0 {
				out = append(out, strings.TrimSpace(src[last:i]))
				last = i + 1
			}
		}
	}
	return append(out, strings.TrimSpace(src[last:]))
}

// with returns the scope plus one bound name.
func (sc *specScope) with(name string, typ types.Type) *specScope {
	next := &specScope{
		names:       make(map[string]types.Type, len(sc.names)+1),
		recv:        sc.recv,
		pkg:         sc.pkg,
		resultName:  sc.resultName,
		resultAlias: sc.resultAlias,
		noResult:    sc.noResult,
		renamed:     sc.renamed,
		inPred:         sc.inPred,
		inAssume:       sc.inAssume,
		externalAssume: sc.externalAssume,
		inRequires:     sc.inRequires,
		inPure:         sc.inPure,
		given:          sc.given,
		strict:         sc.strict,
		resultVars:     sc.resultVars,
		clash:          sc.clash,
	}
	for k, v := range sc.names {
		next.names[k] = v
	}
	next.names[name] = typ
	next.bound = sc.bound
	return next
}

// withBound is with for a quantifier variable.
func (sc *specScope) withBound(name string, typ types.Type) *specScope {
	next := sc.with(name, typ)
	next.bound = map[string]bool{name: true}
	for k := range sc.bound {
		next.bound[k] = true
	}
	return next
}

// implications rewrites `a ==> b` into implies(a, b) and `a <==> b` into
// implies(a, b) && implies(b, a). Go has no operator of lower precedence than
// ||, so the split is done on the text: at bracket depth zero, right-associatively,
// and then inside each bracket group, since an implication nests as readily as
// anything else. `a <==> b` is the loosest binder, split before `==>` so the
// `==>` inside `<==>` is never misread.
func implications(src string) string {
	if at := indexTopLevel(src, "<==>"); at >= 0 {
		left := implications(strings.TrimSpace(src[:at]))
		right := implications(strings.TrimSpace(src[at+4:]))
		return fmt.Sprintf("implies(%s, %s) && implies(%s, %s)", left, right, right, left)
	}
	if at := indexTopLevel(src, "==>"); at >= 0 {
		left := implications(strings.TrimSpace(src[:at]))
		right := implications(strings.TrimSpace(src[at+3:]))
		return fmt.Sprintf("implies(%s, %s)", left, right)
	}
	var b strings.Builder
	for i := 0; i < len(src); i++ {
		if c := src[i]; c == '"' || c == '\'' || c == '`' {
			end := scanQuoted(src, i)
			b.WriteString(src[i:end])
			i = end - 1
			continue
		}
		if c := src[i]; c == '(' || c == '[' {
			end := i + indexTopLevelClose(src[i:])
			if end <= i {
				b.WriteByte(c)
				continue
			}
			b.WriteByte(c)
			b.WriteString(implications(src[i+1 : end]))
			b.WriteByte(src[end])
			i = end
			continue
		}
		b.WriteByte(src[i])
	}
	return b.String()
}

type specTrans struct {
	t  *translator
	sc *specScope
	fd *gnolang.FuncDecl
	// Inside a trigger, where Viper allows no heap read: s[k] stands for the
	// element's location rather than its value.
	inTrigger bool
	// A ghost statement is about the body's state; a contract clause is
	// about the parameters as passed. Only the former follows the rename
	// a body gets for a parameter it assigns.
	inBody bool
	// Top-level assertion/clause must be boolean (or permission/predicate).
	wantBool bool
	want     types.Type // the type the whole expression is put in, or nil
	wholeAny bool       // typeOfSpec types every any(...) (goType)
	// A quantifier read here may stand under a `!`: false for less than its
	// type's own values would then prove the clause.
	strict bool
	// The nested quantifiers the clause can only gain from, by their text.
	holds map[ast.Expr]bool
	err   string
	// The type tests the clause's assertions v.(T) owe, collected as the
	// operands are read; text puts them in front, && and || guard them.
	defs []string
}

// sub translates e with a fresh collector, giving its text and what it owes.
func (s *specTrans) sub(e ast.Expr) (text, def string) {
	saved := s.defs
	s.defs = nil
	text = s.expr(e)
	def = strings.Join(s.defs, " && ")
	s.defs = saved
	return text, def
}

// owe adds a definedness condition to the current collector.
func (s *specTrans) owe(def string) {
	if def != "" {
		s.defs = append(s.defs, def)
	}
}

func (s *specTrans) fail(format string, args ...any) string {
	if s.err == "" {
		s.err = fmt.Sprintf(format, args...)
	}
	return "false"
}

// ---------- annotations ----------

// annotationsAbove collects the `// @` block immediately above line (1-based).
func (t *translator) annotationsAbove(line int) []string {
	// Collected walking upwards, so put them back in source order before
	// joining: a continuation is read before the clause it continues.
	var raw []string
	nopanics := 0
	delete(t.nopanicIf, line)
	if line < 2 || line > len(t.lines) {
		// A synthetic block has no source line above it; a //line directive
		// can name one past the end, and then the file is refused.
		return nil
	}
	for _, i := range annotationLines(t.lines, line) {
		clause := specClauseText(t.lines[i])
		t.used[i] = true
		// A `use` clause is file-scoped and already consumed; it is not
		// part of the contract it happens to sit above. Never allow trailing
		// continuation lines to jump across a `use` directive onto an earlier clause.
		if _, ok := parseUse(clause); ok {
			if len(raw) > 0 && !opensClause(raw[0]) {
				if t.nopanicBad == nil {
					t.nopanicBad = map[int]bool{}
				}
				if !t.nopanicBad[line] {
					t.nopanicBad[line] = true
					t.errs = append(t.errs, fmt.Sprintf("%d: unexpected continuation line %q after `use` directive", i+1, raw[0]))
				}
				for len(raw) > 0 && !opensClause(raw[0]) {
					raw = raw[1:]
				}
			}
			continue
		}
		// The nopanic marker is not a clause: the encoding must not move.
		cond, isIf := strings.CutPrefix(clause, "nopanic if")
		if isIf && cond != "" && cond[0] != ' ' && cond[0] != '\t' && cond[0] != '(' {
			isIf = false
		}
		if clause == "nopanic" || isIf {
			if t.nopanicAt == nil {
				t.nopanicAt = map[int]bool{}
			}
			if t.nopanicIf == nil {
				t.nopanicIf = map[int]nopanicIfInfo{}
			}
			info := t.nopanicIf[line]
			if nopanics++; nopanics > 1 {
				info.dup = true
			}
			if isIf {
				// Lines below that open no clause continue C, not the block.
				cond = strings.TrimSpace(cond)
				for len(raw) > 0 && !opensClause(raw[0]) {
					cond = joinClause(cond, raw[0])
					raw = raw[1:]
				}
				info.cond, info.isIf = cond, true
			} else if len(raw) > 0 && !opensClause(raw[0]) {
				// Bare `// @ nopanic` takes no continuation lines; refuse so a
				// trailing `// @ && P` can never attach to a clause above it
				// while other parsers attach it to `nopanic`.
				if t.nopanicBad == nil {
					t.nopanicBad = map[int]bool{}
				}
				if !t.nopanicBad[line] {
					t.nopanicBad[line] = true
					name := "this declaration"
					if m := declNameRe.FindStringSubmatch(t.lines[line-1]); m != nil {
						name = m[1]
					}
					t.errs = append(t.errs, fmt.Sprintf("%d: unexpected continuation line %q after bare `nopanic` in %s", i+1, raw[0], name))
				}
				for len(raw) > 0 && !opensClause(raw[0]) {
					raw = raw[1:]
				}
			}
			t.nopanicIf[line] = info
			t.nopanicAt[line] = true
			continue
		}
		if strings.HasPrefix(clause, "nopanic") {
			if t.nopanicBad == nil {
				t.nopanicBad = map[int]bool{}
			}
			if !t.nopanicBad[line] {
				t.nopanicBad[line] = true
				word, _, _ := strings.Cut(strings.TrimSpace(strings.TrimPrefix(clause, "nopanic")), " ")
				name := "this declaration"
				if m := declNameRe.FindStringSubmatch(t.lines[line-1]); m != nil {
					name = m[1]
				}
				t.errs = append(t.errs, fmt.Sprintf("%d: nopanic if: the word %q after nopanic in %s is unsupported", line, word, name))
			}
			for len(raw) > 0 && !opensClause(raw[0]) {
				raw = raw[1:]
			}
			continue
		}
		// A margin-level invariant or rule is package-/type-scoped, already read
		// by realmInvariants/packageRules; an indented invariant is a loop's.
		if (strings.HasPrefix(clause, "invariant ") || strings.HasPrefix(clause, "rule ")) &&
			!strings.HasPrefix(t.lines[i], " ") && !strings.HasPrefix(t.lines[i], "\t") {
			for len(raw) > 0 && !opensClause(raw[0]) {
				raw = raw[1:]
			}
			continue
		}
		raw = append([]string{clause}, raw...)
	}

	block := slices.Clone(t.inferredAt[&t.lines[line-1]])
	for _, clause := range raw {
		// A line that does not open with a keyword continues the one before
		// it, so a long contract can be wrapped.
		if len(block) > len(t.inferredAt[&t.lines[line-1]]) && !opensClause(clause) {
			block[len(block)-1] = joinClause(block[len(block)-1], clause)
			continue
		}
		block = append(block, clause)
	}
	if extra := t.sidecarAt[&t.lines[line-1]]; len(extra) > 0 {
		for _, clause := range extra {
			cond, isIf := strings.CutPrefix(clause, "nopanic if")
			if isIf && cond != "" && cond[0] != ' ' && cond[0] != '\t' && cond[0] != '(' {
				isIf = false
			}
			if clause == "nopanic" || isIf {
				if t.nopanicAt == nil {
					t.nopanicAt = map[int]bool{}
				}
				if t.nopanicIf == nil {
					t.nopanicIf = map[int]nopanicIfInfo{}
				}
				info := t.nopanicIf[line]
				if isIf {
					info.cond, info.isIf = strings.TrimSpace(cond), true
				}
				t.nopanicIf[line] = info
				t.nopanicAt[line] = true
				continue
			}
			block = append(block, clause)
		}
	}
	return block
}

// rawBlockMark flags a ghost block written in Viper rather than in Gno.
const rawBlockMark = "\x00raw\n"

// rawText strips the escape-hatch marker from a clause that is emitted
// verbatim, so `raw` never reaches the output.
func rawText(clause string) string {
	if rest, ok := cutSpecKW(clause, "raw"); ok {
		return rest
	}
	return clause
}

var (
	// Match Viper assumption keywords: assume, inhale, axiom, and top-level
	// `domain Name` declarations (not Viper's built-in `domain(m)` map operator).
	rawAssumeKwRe = regexp.MustCompile(`\b(assume|inhale|axiom)\b|\b(domain)\s+[A-Za-z_$]`)
	rawGotoRe     = regexp.MustCompile(`\bgoto\b`)
	rawControlRe  = regexp.MustCompile(`\b(if|else|while)\b`)
	rawEnsuresRe  = regexp.MustCompile(`\bensures\b`)
	rawDeclHeadRe = regexp.MustCompile(`^\s*(?:unique\s+)?(function|method)\s+([A-Za-z_$][A-Za-z0-9_$]*)`)
)

// hasUnclosedBlockComment reports whether s opens a /* comment without closing
// it on the same snippet, or contains a stray */ that would close an enclosing
// comment (outside string literals and // line comments).
func hasUnclosedBlockComment(s string) bool {
	inBlock := false
	for i := 0; i < len(s); {
		if inBlock {
			if i+1 < len(s) && s[i] == '*' && s[i+1] == '/' {
				inBlock = false
				i += 2
				continue
			}
			i++
			continue
		}
		switch {
		case s[i] == '"':
			i++
			for i < len(s) && s[i] != '"' {
				if s[i] == '\\' && i+1 < len(s) {
					i += 2
					continue
				}
				i++
			}
			if i < len(s) {
				i++
			}
		case i+1 < len(s) && s[i] == '/' && s[i+1] == '/':
			for i < len(s) && s[i] != '\n' {
				i++
			}
		case i+1 < len(s) && s[i] == '/' && s[i+1] == '*':
			inBlock = true
			i += 2
		case i+1 < len(s) && s[i] == '*' && s[i+1] == '/':
			return true
		default:
			i++
		}
	}
	return inBlock
}

// hasUnbalancedBraces reports whether cleaned (comment/string-stripped) Viper
// text has unmatched `{` or `}` braces (e.g. `if (false) {` on a single line).
func hasUnbalancedBraces(cleaned string) bool {
	depth := 0
	for i := 0; i < len(cleaned); i++ {
		switch cleaned[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth < 0 {
				return true
			}
		}
	}
	return depth != 0
}

// hasRawInhaleExhale reports whether cleaned (comment/string-stripped) Viper
// text contains a Viper inhale-exhale expression `[e1, e2]`. Indexing (`s[i]`),
// map updates (`m[k := v]`), and generic type constructors (`Map[Int, Int]`)
// are preceded by a non-keyword identifier, `)`, or `]`, whereas `[e1, e2]`
// starts an expression (after start-of-string, operator, or keyword).
func hasRawInhaleExhale(cleaned string) bool {
	return !nopanicIndexBracketsOK(cleaned)
}

// stripViperComments removes // line comments, /* ... */ block comments, and
// string literals from raw Viper text so keyword checks only inspect code.
func stripViperComments(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		switch {
		case s[i] == '"':
			b.WriteByte(' ')
			i++
			for i < len(s) && s[i] != '"' {
				if s[i] == '\\' && i+1 < len(s) {
					i += 2
					continue
				}
				i++
			}
			if i < len(s) {
				i++
			}
		case i+1 < len(s) && s[i] == '/' && s[i+1] == '/':
			for i < len(s) && s[i] != '\n' {
				i++
			}
		case i+1 < len(s) && s[i] == '/' && s[i+1] == '*':
			b.WriteByte(' ')
			i += 2
			for i+1 < len(s) && !(s[i] == '*' && s[i+1] == '/') {
				if s[i] == '\n' {
					b.WriteByte('\n')
				}
				i++
			}
			if i+1 < len(s) {
				i += 2
			}
		default:
			b.WriteByte(s[i])
			i++
		}
	}
	return b.String()
}

// rawAssumeKeyword returns the first assumption-introducing Viper keyword
// (assume, inhale, axiom, domain) appearing anywhere in the non-comment code
// of text, or "" if none appears.
func rawAssumeKeyword(text string) string {
	if m := rawAssumeKwRe.FindStringSubmatch(stripViperComments(text)); m != nil {
		if m[1] != "" {
			return m[1]
		}
		return m[2]
	}
	return ""
}

type rawBodilessDecl struct {
	kind string
	name string
}

// rawBodilessEnsures finds every top-level body-less Viper `function` or
// `method` declaration carrying an `ensures` clause inside cleaned (comment-
// and string-stripped) Viper text.
func rawBodilessEnsures(cleaned string) []rawBodilessDecl {
	isWord := func(b byte) bool {
		return b == '_' || b == '$' || (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9')
	}
	topKws := []string{"function", "method", "predicate", "domain", "field", "define", "adt", "import", "axiom"}
	var starts []int
	depth := 0
	for i := 0; i < len(cleaned); i++ {
		switch cleaned[i] {
		case '{':
			depth++
			continue
		case '}':
			if depth > 0 {
				depth--
			}
			continue
		}
		if depth != 0 || (i > 0 && isWord(cleaned[i-1])) {
			continue
		}
		for _, kw := range topKws {
			if strings.HasPrefix(cleaned[i:], kw) {
				end := i + len(kw)
				if end == len(cleaned) || !isWord(cleaned[end]) {
					starts = append(starts, i)
					i = end - 1
					break
				}
			}
		}
	}
	var out []rawBodilessDecl
	for idx, st := range starts {
		end := len(cleaned)
		if idx+1 < len(starts) {
			end = starts[idx+1]
		}
		chunk := strings.TrimSpace(cleaned[st:end])
		m := rawDeclHeadRe.FindStringSubmatch(chunk)
		if m == nil {
			continue
		}
		if !rawEnsuresRe.MatchString(chunk) {
			continue
		}
		trimmed := strings.TrimRight(chunk, " \t\r\n;")
		if !strings.HasSuffix(trimmed, "}") {
			out = append(out, rawBodilessDecl{kind: m[1], name: m[2]})
		}
	}
	return out
}

func (t *translator) inShippedSpeclib() bool {
	return t.specModule != "" && !t.userSpecModules[t.specModule]
}

func (t *translator) noteUserRawViper(desc string) {
	if t.inShippedSpeclib() {
		return
	}
	if !slices.Contains(t.userRawViper, desc) {
		t.userRawViper = append(t.userRawViper, desc)
	}
}

func (t *translator) noteUserAssumedDecl(name string) {
	if t.inShippedSpeclib() {
		return
	}
	if !slices.Contains(t.userAssumedDecl, name) {
		t.userAssumedDecl = append(t.userAssumedDecl, name)
	}
}

func (t *translator) addPremiseOnce(p string) {
	if !slices.Contains(t.premises, p) {
		t.premises = append(t.premises, p)
	}
	if t.inShippedSpeclib() {
		if t.shippedPremises == nil {
			t.shippedPremises = map[string]bool{}
		}
		t.shippedPremises[p] = true
	}
}

func rawPremiseSummary(out, cleaned string, match func(string) bool) string {
	if !strings.Contains(out, "\n") {
		why := strings.TrimSpace(out)
		if _, c, ok := strings.Cut(why, "//"); ok {
			why = strings.TrimSpace(c)
		}
		return why
	}
	for _, line := range strings.Split(cleaned, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed != "" && match(trimmed) {
			return strings.TrimSpace(strings.TrimSuffix(trimmed, "{"))
		}
	}
	return ""
}

// noteEmittedViperPremises inspects emitted Viper text (regardless of how the
// source ghost comment or block was spelled) and records any unchecked
// assumption, bodiless function/method promise, raw assignment, or raw goto
// on t.premises.
func (t *translator) noteEmittedViperPremises(who, out string) {
	cleaned := stripViperComments(out)
	if kw := rawAssumeKeyword(out); kw != "" {
		summary := rawPremiseSummary(out, cleaned, func(l string) bool { return rawAssumeKwRe.MatchString(l) })
		if summary == "" {
			summary = kw
		}
		t.addPremiseOnce(fmt.Sprintf("%s: %s (raw %s)", who, summary, kw))
	}
	for _, b := range rawBodilessEnsures(cleaned) {
		t.addPremiseOnce(fmt.Sprintf("%s: %s %s (raw bodiless %s)", who, b.kind, b.name, b.kind))
	}
	if strings.Contains(cleaned, ":=") {
		summary := rawPremiseSummary(out, cleaned, func(l string) bool { return strings.Contains(l, ":=") })
		if summary == "" {
			summary = ":="
		}
		t.addPremiseOnce(fmt.Sprintf("%s: %s (raw assignment)", who, summary))
	}
	if rawGotoRe.MatchString(cleaned) {
		summary := rawPremiseSummary(out, cleaned, func(l string) bool { return rawGotoRe.MatchString(l) })
		if summary == "" {
			summary = "goto"
		}
		t.addPremiseOnce(fmt.Sprintf("%s: %s (raw goto)", who, summary))
	}
	if hasRawInhaleExhale(cleaned) {
		summary := rawPremiseSummary(out, cleaned, func(l string) bool { return hasRawInhaleExhale(l) })
		if summary == "" {
			summary = "[..., ...]"
		}
		t.addPremiseOnce(fmt.Sprintf("%s: %s (raw inhale-exhale)", who, summary))
	}
	for _, dec := range extractDecreasesClauses(cleaned) {
		if isUnprovedDecreases(dec) {
			t.addPremiseOnce(fmt.Sprintf("%s: decreases %s (raw unchecked termination)", who, dec))
		}
	}
	if who != "raw block" && (rawControlRe.MatchString(cleaned) || hasUnbalancedBraces(cleaned)) {
		summary := rawPremiseSummary(out, cleaned, func(l string) bool { return rawControlRe.MatchString(l) || hasUnbalancedBraces(l) })
		if summary == "" {
			summary = "control-flow"
		}
		t.addPremiseOnce(fmt.Sprintf("%s: %s (raw control-flow)", who, summary))
	}
}

// noteRawBlockPremise records any assumption-introducing construct in a
// verbatim Viper ghost block on t.premises.
func (t *translator) noteRawBlockPremise(src string) {
	t.noteEmittedViperPremises("raw block", src)
}

func (t *translator) noteEmittedRawClause(out string, fd *gnolang.FuncDecl) {
	who := "raw"
	if fd != nil && fd.Name != "" {
		who = string(fd.Name)
	}
	t.noteEmittedViperPremises(who, out)
}

func (t *translator) noteEmittedGhostStmt(out string, fd *gnolang.FuncDecl) {
	who := "raw"
	if fd != nil && fd.Name != "" {
		who = string(fd.Name)
	}
	t.noteEmittedViperPremises(who, out)
}

var ghostCallRe = regexp.MustCompile(`(?m)(?:^|[;{}])\s*([A-Za-z_]\w*)\s*\(`)

// noteGhostCalls reports a ghost statement that calls a function of the
// program: what it changes, it changes in the proof only.
func (t *translator) noteGhostCalls(out string, fd *gnolang.FuncDecl) {
	for _, m := range ghostCallRe.FindAllStringSubmatch(stripViperComments(out), -1) {
		if n := m[1]; t.declared[n] && !t.ghostNames[n] && !t.specDecls[n] {
			t.addPremiseOnce(fmt.Sprintf("%s: %s is called here in the proof only (raw call)", fd.Name, n))
		}
	}
}

// rawStmt strips the `raw ` prefix from a ghost statement emitted verbatim;
// premise accounting runs on the emitted Viper text in ghostStmt.
func (t *translator) rawStmt(clause string, fd *gnolang.FuncDecl) string {
	return rawText(clause)
}

// ghostPremise reports a ghost assume or inhale as a premise nothing checks,
// named by the function and its `// reason`, else its clause text.
func (t *translator) ghostPremise(kw, clause string, fd *gnolang.FuncDecl) {
	if (kw != "assume" && kw != "inhale") || fd == nil {
		return
	}
	why := strings.TrimSpace(clause)
	if _, c, ok := strings.Cut(why, "//"); ok {
		why = strings.TrimSpace(c)
	}
	t.premises = append(t.premises, fmt.Sprintf("%s: %s (%s)", fd.Name, why, kw))
}

// opensClause reports whether a specification line starts a new clause
// rather than continuing the previous one.
func opensClause(line string) bool {
	if line == "pure" || line == "nopanic" || line == "decreases" {
		return true
	}
	for _, kw := range []string{
		"requires", "ensures", "invariant", "preserves", "decreases", "raw",
		"fold", "unfold", "assert", "assume", "inhale", "exhale",
		// `after <stmt>` is a statement of its own, placed once the
		// statement below it has read its operands.
		"after", "slot", "label", "nopanic",
	} {
		if _, ok := cutSpecKW(line, kw); ok {
			return true
		}
	}
	return false
}

// ghostBlock is one /*@ ... @*/ block, and where its marker sits.
type ghostBlock struct {
	text string
	line int // 1-based line of the /*@ marker
	raw  bool
}

// ghostOpen splits a ghost opener into its content and raw marker. Viper
// ignores whitespace, so `/*@raw domain D {` is an opener carrying content.
func ghostOpen(text string) (rest string, raw, ok bool) {
	rest, ok = strings.CutPrefix(text, "/*@")
	if !ok {
		return "", false, false
	}
	if r, found := strings.CutPrefix(rest, "raw"); found &&
		(r == "" || r[0] == ' ' || r[0] == '\t' || r[0] == '\n') {
		return r, true, true
	}
	return rest, false, true
}

// midLineGhost finds a `/*@` that opens a block after code on a line,
// ignoring one inside a `//` comment, a `/* … */` comment or a literal
// (T199 fix 8: st carries a block comment or raw string across lines).
func midLineGhost(line string, st *lexState) int {
	for i := 0; i < len(line); {
		if !st.inBlock && !st.inRaw && strings.HasPrefix(line[i:], "/*@") {
			return i
		}
		i = st.step(line, i)
	}
	return -1
}

// ghostStart returns where a ghost block opens on line, or -1. A `/*@`
// opens one only when st is not inside a comment or literal (T199 fix 9).
func ghostStart(line string, st *lexState) int {
	if !st.inBlock && !st.inRaw {
		lead := len(line) - len(strings.TrimLeft(line, " \t"))
		if _, _, ok := ghostOpen(strings.TrimSpace(line)); ok {
			return lead
		}
	}
	return midLineGhost(line, st)
}

// ghostClose finds the `/* … */` comment's first `*/` in s: that is the
// ghost close only when the byte before it is `@`, or when it starts the line
// (the author wrote a plain closer on its own). A plain `*/` after content is
// malformed, never something a later `@*/` folds.
func ghostClose(s string, openerAt bool) (star int, ok, found bool) {
	j := strings.Index(s, "*/")
	if j < 0 {
		return -1, false, false
	}
	if j == 0 {
		return 0, true, true
	}
	return j, s[j-1] == '@', true
}

// ghostBlocks returns the /*@ ... @*/ declarations, in order. A delimiter
// line may carry content, and a block it cannot parse is refused, never
// silently dropped; st is stepped through every line (T199 fix 9).
func (t *translator) ghostBlocks() []ghostBlock {
	var blocks []ghostBlock
	var cur []string
	in, raw := false, false
	opened := 0
	st := &lexState{}
	for i, line := range t.lines {
		text := strings.TrimSpace(line)
		if in {
			t.used[i] = true
			if clause, ok := strings.CutPrefix(text, "// @"); ok && opensClause(strings.TrimSpace(clause)) {
				t.errs = append(t.errs, fmt.Sprintf("%d: `%s` is unsupported inside a ghost block, where it is a comment", i+1, text))
			}
			if star, ok, found := ghostClose(text, false); found {
				if !ok {
					t.errs = append(t.errs, fmt.Sprintf("a ghost block opened at line %d is not closed with `@*/`", opened))
					in = false
				} else {
					if star > 0 {
						if after := strings.TrimSpace(text[star+2:]); after != "" {
							t.errs = append(t.errs, fmt.Sprintf("line %d: a ghost block has text after `@*/`: %s", i+1, after))
						}
						if before := text[:star-1]; strings.TrimSpace(before) != "" {
							cur = append(cur, before)
						}
					}
					blocks = append(blocks, ghostBlock{text: tagRaw(strings.Join(cur, "\n"), raw), line: opened, raw: raw})
					in = false
				}
			} else {
				cur = append(cur, line)
			}
			advanceLex(st, line, 0)
			continue
		}
		// A block may start at line start or after code on its line: still
		// a block, so parse it where it sits, never drop it (T199 fix 6).
		at := ghostStart(line, st)
		if at < 0 {
			continue
		}
		rest, r, ok := ghostOpen(strings.TrimSpace(line[at:]))
		if !ok {
			continue
		}
		advanceLex(st, line, at)
		if star, ghost, found := ghostClose(rest, true); found {
			if !ghost {
				t.errs = append(t.errs, fmt.Sprintf("a ghost block opened at line %d is not closed with `@*/`", i+1))
				t.used[i] = true
				continue
			}
			if after := strings.TrimSpace(rest[star+2:]); after != "" {
				t.errs = append(t.errs, fmt.Sprintf("line %d: a ghost block has text after `@*/`: %s", i+1, after))
			}
			before := ""
			if star > 0 {
				before = rest[:star-1]
			}
			blocks = append(blocks, ghostBlock{text: tagRaw(strings.TrimSpace(before), r), line: i + 1, raw: r})
			t.used[i] = true
			continue
		}
		in, raw, opened, cur = true, r, i+1, nil
		t.used[i] = true
		if c := strings.TrimSpace(rest); c != "" {
			cur = append(cur, c)
		}
	}
	if in {
		t.errs = append(t.errs, fmt.Sprintf("a ghost block opened at line %d is never closed", opened))
	}
	return blocks
}

// tagRaw marks a block written in Viper rather than in Gno.
func tagRaw(block string, raw bool) string {
	if raw {
		return rawBlockMark + block
	}
	return block
}


// ghostBlockNames is every callable name the /*@ blocks in src declare. The
// ghost namespace is package-wide, so a sibling file's names count even when
// its text is not translated here (T179). It steps the same lexer as
// ghostBlocks, so a /*@ inside a comment or literal is never read as a block
// and the block boundaries agree with the translation (T199, T318).
func ghostBlockNames(src []byte) []string {
	var out []string
	var cur []string
	in, raw := false, false
	st := &lexState{}
	end := func() {
		block := strings.Join(cur, "\n")
		if raw {
			out = append(out, rawGhostNames(block)...)
			return
		}
		// Ghost text that is not recognised is emitted verbatim, and a
		// verbatim Viper declaration can follow a recognised head, so every
		// Viper keyword in the block declares a name (T318, r1 F2).
		out = append(out, rawGhostNames(block)...)
		for _, d := range splitGhostDecls(block) {
			if n := ghostCallName(d); n != "" {
				out = append(out, n)
			}
		}
	}
	for _, line := range strings.Split(string(src), "\n") {
		text := strings.TrimSpace(line)
		if in {
			if star, ok, found := ghostClose(text, false); found {
				if ok {
					if star > 0 {
						if before := text[:star-1]; strings.TrimSpace(before) != "" {
							cur = append(cur, before)
						}
					}
					end()
				}
				in = false
			} else {
				cur = append(cur, line)
			}
			advanceLex(st, line, 0)
			continue
		}
		at := ghostStart(line, st)
		if at < 0 {
			continue
		}
		rest, r, ok := ghostOpen(strings.TrimSpace(line[at:]))
		if !ok {
			continue
		}
		advanceLex(st, line, at)
		if star, ghost, found := ghostClose(rest, true); found {
			if ghost {
				before := ""
				if star > 0 {
					before = rest[:star-1]
				}
				cur, raw = []string{strings.TrimSpace(before)}, r
				end()
				cur, raw = nil, false
			}
			continue
		}
		in, raw = true, r
		cur = nil
		if c := strings.TrimSpace(rest); c != "" {
			cur = append(cur, c)
		}
	}
	return out
}

// rawGhostNames is every callable a /*@raw block declares. Verbatim Viper
// still lands in the file's namespace, so a name equal to a global's field
// collides exactly like a ghost (T179 fix8). Viper ignores leading
// whitespace, so the scan is unanchored. An ADT's own name and its
// constructors are top-level; only its fields are scoped (T317).
func rawGhostNames(block string) []string {
	src := reViperString.ReplaceAllString(block, "")
	src = reComment.ReplaceAllString(src, "")
	var out []string
	for _, m := range reAdtBody.FindAllStringSubmatch(src, -1) {
		out = append(out, strings.Fields(m[1])[1])
		for _, c := range reAdtCtor.FindAllStringSubmatch(m[0], -1) {
			out = append(out, c[1])
		}
	}
	src = reAdtBody.ReplaceAllString(src, "")
	for _, m := range reRawDecl.FindAllStringSubmatch(src, -1) {
		out = append(out, m[1])
	}
	return out
}

var (
	// Viper's string literal has no escapes: `\"` ends it (T318 U2).
	reViperString = regexp.MustCompile(`"[^"\n]*"`)
	reAdtBody     = regexp.MustCompile(`(?s)\b(adt\s+\w+)(\s*\[[^\[\]]*\])?\s*\{[^{}]*\}`)
	reAdtCtor     = regexp.MustCompile(`\b(\w+)\s*\(`)
	reRawDecl     = regexp.MustCompile(`\b(?:unique\s+)?(?:method|function|predicate|adt|domain|field|define)\s+(\w+)`)
)

// ---------- slots ----------

// findSlots reads `// @ slot C` above a function-typed struct field or
// package-level variable. Recorded before the ghost blocks, whose
// predicates name the slots; checked against C by checkSlots after them.
func (t *translator) findSlots(files []*gnolang.FileNode, srcs [][]string, tis []*typeIndex) {
	for i, fn := range files {
		t.lines, t.ti = srcs[i], tis[i]
		for _, d := range fn.Decls {
			switch x := d.(type) {
			case *gnolang.TypeDecl:
				st, ok := x.Type.(*gnolang.StructTypeExpr)
				if !ok {
					continue
				}
				for _, f := range st.Fields {
					if c := t.slotAbove(f.GetSpan().Pos.Line); c != "" {
						t.slotFields[dblUnderscore(string(x.Name))+"_"+string(f.Name)] = c
					}
				}
			case *gnolang.ValueDecl:
				if c := t.slotAbove(x.GetSpan().Pos.Line); c != "" {
					for _, n := range x.NameExprs {
						t.slotGlobals[string(n.Name)] = c
					}
				}
			default:
				unlisted(x, kSpells) // holds no field and no variable
			}
		}
	}
	// `type box2 box` has box's fields, so it has box's slots.
	defined := definedTypes(files)
	for changed := true; changed; {
		changed = false
		for to, from := range defined {
			for key, c := range t.slotFields {
				if f, ok := strings.CutPrefix(key, from+"_"); ok && t.slotFields[to+"_"+f] == "" {
					t.slotFields[to+"_"+f], changed = c, true
					t.slotFrom[to+"_"+f] = key
				}
			}
		}
	}
}

// definedTypes maps each `type A B` of the package to B, as struct keys.
func definedTypes(files []*gnolang.FileNode) map[string]string {
	defined := map[string]string{}
	for _, fn := range files {
		for _, d := range fn.Decls {
			if td, ok := d.(*gnolang.TypeDecl); ok {
				if n, ok := td.Type.(*gnolang.NameExpr); ok {
					defined[dblUnderscore(string(td.Name))] = dblUnderscore(string(n.Name))
				}
			}
		}
	}
	return defined
}

// holdsSlot names a slot field of the struct typ, or "".
func (t *translator) holdsSlot(typ types.Type) string {
	name := t.typeNameOf(typ)
	st, ok := deref(nonNil(typ)).Underlying().(*types.Struct)
	if !ok || name == "" {
		return ""
	}
	for i := 0; i < st.NumFields(); i++ {
		if t.slotFields[name+"_"+st.Field(i).Name()] != "" {
			return name + "." + st.Field(i).Name()
		}
	}
	return ""
}

// slotAbove is the contract a `// @ slot C` line above line names, or "".
func (t *translator) slotAbove(line int) string {
	slot := ""
	for _, clause := range t.annotationsAbove(line) {
		if c, ok := strings.CutPrefix(clause, "slot "); ok {
			if slot != "" {
				t.errorf(lineSpan(line), "a second contract, `// @ slot %s`, beside `// @ slot %s` is unsupported", strings.TrimSpace(c), slot)
			}
			slot = strings.TrimSpace(c)
		}
	}
	return slot
}

// checkSlots refuses a slot whose contract is unknown or of another shape,
// and an exported one: another package could store into it with no fit.
func (t *translator) checkSlots(files []*gnolang.FileNode, srcs [][]string, tis []*typeIndex) {
	check := func(span gnolang.Span, what string, exported bool, typ types.Type, c string) bool {
		sig, _ := nonNil(typ).Underlying().(*types.Signature)
		switch {
		case exported:
			t.errorf(span, "`// @ slot %s` on the exported %s is unsupported: an exported slot can be stored into from another package, which owes no fit", c, what)
		case !t.contracts[c]:
			t.errorf(span, "`// @ slot %s` on %s is unsupported: no contract named %s", c, what, c)
		case sig == nil:
			t.errorf(span, "`// @ slot %s` on %s is unsupported: it is not of function type", c, what)
		case hasPointerMethods(typ):
			t.errorf(span, "`// @ slot %s` on %s is unsupported: its type has pointer methods, and one can store into the slot with no fit", c, what)
		case sig.Variadic() || sig.Params().Len() != len(t.contractParams[c]) || sig.Results().Len() != t.results[c+"_call"]:
			t.errorf(span, "`// @ slot %s` on %s is unsupported: %s has the shape %s", c, what, c, t.contractSig[c])
		default:
			return true
		}
		return false
	}
	for i, fn := range files {
		t.lines, t.ti = srcs[i], tis[i]
		for _, d := range fn.Decls {
			switch x := d.(type) {
			case *gnolang.TypeDecl:
				st, ok := x.Type.(*gnolang.StructTypeExpr)
				if !ok {
					continue
				}
				var styp *types.Struct
				if obj := t.ti.pkg.Scope().Lookup(string(x.Name)); obj != nil {
					styp, _ = obj.Type().Underlying().(*types.Struct)
				}
				for _, f := range st.Fields {
					key := dblUnderscore(string(x.Name)) + "_" + string(f.Name)
					if c := t.slotFields[key]; c != "" {
						what := fmt.Sprintf("field %s.%s", x.Name, f.Name)
						var ft types.Type
						for fi := 0; styp != nil && fi < styp.NumFields(); fi++ {
							if styp.Field(fi).Name() == string(f.Name) {
								ft = styp.Field(fi).Type()
							}
						}
						if !check(f.GetSpan(), what, exported(string(x.Name)) || exported(string(f.Name)), ft, c) {
							delete(t.slotFields, key)
						}
					}
				}
			case *gnolang.ValueDecl:
				for vi, n := range x.NameExprs {
					c := t.slotGlobals[string(n.Name)]
					if c != "" {
						what := "package-level " + string(n.Name)
						var vt types.Type
						if obj := t.ti.pkg.Scope().Lookup(string(n.Name)); obj != nil {
							vt = obj.Type()
						}
						ok := check(x.GetSpan(), what, exported(string(n.Name)), vt, c)
						if ok && vi < len(x.Values) {
							t.errorf(x.GetSpan(), "an initial value for the slot %s is unsupported: store it in a function, where the store owes its fit", n.Name)
							ok = false
						}
						if !ok {
							delete(t.slotGlobals, string(n.Name))
						}
					}
					// Package-level var initializers are not translated as a method
					// body that runs fit checks, so any composite literal populating
					// a `// @ slot C` struct field (e.g. `var g = &box{f: bad}`) must
					// be refused here too.
					if len(t.slotFields) > 0 && vi < len(x.Values) {
						varName := string(n.Name)
						gnolang.Transcribe(x.Values[vi], func(_ []gnolang.Node, _ gnolang.TransField, _ int, nd gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
							if stage != gnolang.TRANS_ENTER {
								return nd, gnolang.TRANS_CONTINUE
							}
							lit, ok := nd.(*gnolang.CompositeLitExpr)
							if !ok || len(lit.Elts) == 0 {
								return nd, gnolang.TRANS_CONTINUE
							}
							lt := t.ti.at(lit.GetSpan())
							if lt == nil {
								return nd, gnolang.TRANS_CONTINUE
							}
							if ptr, ok := types.Unalias(lt).Underlying().(*types.Pointer); ok {
								lt = ptr.Elem()
							}
							st, ok := types.Unalias(lt).Underlying().(*types.Struct)
							if !ok {
								return nd, gnolang.TRANS_CONTINUE
							}
							sname := t.bareStruct(t.structKeyOf(lt))
							if sname == "" {
								return nd, gnolang.TRANS_CONTINUE
							}
							for ei, kv := range lit.Elts {
								if t.ti.builtin(kv.Value) == "nil" {
									continue
								}
								var fname string
								if kv.Key != nil {
									if kn, ok := kv.Key.(*gnolang.NameExpr); ok {
										fname = string(kn.Name)
									}
								} else if ei < st.NumFields() {
									fname = st.Field(ei).Name()
								}
								if fname != "" && t.slotFields[sname+"_"+fname] != "" {
									t.errorf(lit.GetSpan(), "an initial value for package-level %s populates the slot field %s.%s: store it in a function, where the store owes its fit",
										varName, sname, fname)
								}
							}
							return nd, gnolang.TRANS_CONTINUE
						})
					}
				}
			default:
				unlisted(x, kSpells) // as in findSlots
			}
		}
	}
	// A defined type's slot stands or falls with the one it copies.
	for changed := true; changed; {
		changed = false
		for key, from := range t.slotFrom {
			if t.slotFields[key] != "" && t.slotFields[from] == "" {
				delete(t.slotFields, key)
				changed = true
			}
		}
	}
}

// slotEnvs gives each slot a spec grants access to the environment of the
// value in it: a slot holds its closure's captures with any share of it.
func (t *translator) slotEnvs(viper string) string {
	if len(t.slotFields) == 0 && len(t.slotGlobals) == 0 {
		return viper
	}
	var b strings.Builder
	for i := 0; ; {
		at := strings.Index(viper[i:], "acc(")
		if at < 0 {
			b.WriteString(viper[i:])
			return b.String()
		}
		open := i + at + len("acc(")
		shut := closeParen(viper, open)
		if shut <= open {
			b.WriteString(viper[i:])
			return b.String()
		}
		b.WriteString(viper[i : i+at])
		term := viper[i+at : shut]
		if loc := accLocation(term); t.slotLoc(loc) != "" {
			fmt.Fprintf(&b, "(%s && (%s != null ==> ClosureEnv(%s)))", term, loc, loc)
		} else {
			b.WriteString(term)
		}
		i = shut
	}
}

// slotLoc is the contract of the slot a Viper location names, or "".
func (t *translator) slotLoc(loc string) string {
	if g, ok := strings.CutPrefix(loc, "globals()."); ok {
		for name, c := range t.slotGlobals {
			if g == globalField(name) {
				return c
			}
		}
		return ""
	}
	if i := strings.LastIndex(loc, "."); i >= 0 {
		return t.slotFields[loc[i+1:]]
	}
	return ""
}

// ---------- the sugar: readable forms over the clauses above ----------

// sugarCalls are the words that spell a ghost function where they are
// called; elsewhere a word keeps whatever the program declares it to be.
var sugarCalls = map[string]string{"held": "has", "object": "obj", "balance": "bal", "total": "sum",
	"owns": "acc", "reads": "acc", "ownsAll": "accAll", "readsAll": "accAll", "unchanged": ""}

var sugarHints = map[string]string{"held": "has(t, k)", "object": "obj(t, k)", "balance": "bal(t, k)",
	"total": "sum(t)", "owns": "acc(e)", "reads": "acc(e, 1/2)", "ownsAll": "accAll(s)", "readsAll": "accAll(s, 1/2)",
	"unchanged": "a == old(a)", "MaxInt64": "9223372036854775807", "MinInt64": "-9223372036854775808"}

var sugarConsts = map[string]string{"MaxInt64": "9223372036854775807", "MinInt64": "-9223372036854775808"}

var (
	resultNRe  = regexp.MustCompile(`^result([2-9]|[1-9][0-9]+)$`)
	maySugarRe = regexp.MustCompile(`for each |\b(held|object|balance|total|owns|reads|ownsAll|readsAll|unchanged|MaxInt64|MinInt64|result[0-9]*)\b`)
)

// sugarEnv is what desugaring a clause needs: its scope, its function, and
// whether the package uses avl/objects (a package tree is then an objects tree).
type sugarEnv struct {
	t       *translator
	sc      *specScope
	fd      *gnolang.FuncDecl
	objects bool
	inBody  bool
}

// declNameRe finds the name a func line declares, method or not.
var declNameRe = regexp.MustCompile(`^func\s+(?:\([^)]*\)\s*)?([A-Za-z_][A-Za-z0-9_]*)`)

func (s *specTrans) sugar() *sugarEnv {
	return &sugarEnv{t: s.t, sc: s.sc, fd: s.fd, objects: len(s.t.tinv.objModels) > 0, inBody: s.inBody}
}

// desugar turns the readable forms into the clause they stand for, as text;
// old syntax comes back unchanged.
func (e *sugarEnv) desugar(src string) (string, string) {
	src = strings.TrimSpace(src)
	if rest, ok := strings.CutPrefix(src, "for each "); ok {
		return e.forEach(rest)
	}
	if !maySugarRe.MatchString(src) {
		return src, ""
	}
	return e.words(src)
}

// specTok is one token of a clause, with its byte offsets.
type specTok struct {
	tok      token.Token
	lit      string
	pos, end int
}

func specTokens(src string) []specTok {
	fs := token.NewFileSet()
	f := fs.AddFile("", -1, len(src))
	var sc scanner.Scanner
	sc.Init(f, []byte(src), nil, 0)
	var out []specTok
	for {
		p, tok, lit := sc.Scan()
		if tok == token.EOF {
			return out
		}
		if tok == token.SEMICOLON && lit == "\n" {
			continue
		}
		off := f.Offset(p)
		n := len(lit)
		if lit == "" {
			n = len(tok.String())
		}
		out = append(out, specTok{tok, lit, off, off + n})
	}
}

// bareAt reports whether token i is an identifier read as a name, not a field:
// neither x.i nor the key of T{i: v}.
func bareAt(toks []specTok, i int) bool {
	return toks[i].tok == token.IDENT && (i == 0 || toks[i-1].tok != token.PERIOD) && !literalKey(toks, i)
}

// literalKey: token i stands before a lone colon right inside braces.
func literalKey(toks []specTok, i int) bool {
	if i+1 >= len(toks) || toks[i+1].tok != token.COLON || i+2 < len(toks) && toks[i+2].tok == token.COLON {
		return false
	}
	depth := 0
	for j := i - 1; j >= 0; j-- {
		switch toks[j].tok {
		case token.RPAREN, token.RBRACK, token.RBRACE:
			depth++
		case token.LPAREN, token.LBRACK, token.LBRACE:
			if depth == 0 {
				return toks[j].tok == token.LBRACE
			}
			depth--
		}
	}
	return false
}

func namesIdent(src, name string) bool {
	toks := specTokens(src)
	for i := range toks {
		if bareAt(toks, i) && toks[i].lit == name {
			return true
		}
	}
	return false
}

// tokClose is the index of the token closing the bracket at open.
func tokClose(toks []specTok, open int) int {
	depth := 0
	for i := open; i < len(toks); i++ {
		switch toks[i].tok {
		case token.LPAREN, token.LBRACK, token.LBRACE:
			depth++
		case token.RPAREN, token.RBRACK, token.RBRACE:
			if depth--; depth == 0 {
				return i
			}
		}
	}
	return -1
}

// tokArgs is the text of each top-level argument between toks[open] and toks[shut].
func tokArgs(src string, toks []specTok, open, shut int) []string {
	var out []string
	depth, from := 0, toks[open].end
	for i := open + 1; i < shut; i++ {
		switch toks[i].tok {
		case token.LPAREN, token.LBRACK, token.LBRACE:
			depth++
		case token.RPAREN, token.RBRACK, token.RBRACE:
			depth--
		case token.COMMA:
			if depth == 0 {
				out = append(out, strings.TrimSpace(src[from:toks[i].pos]))
				from = toks[i].end
			}
		}
	}
	if last := strings.TrimSpace(src[from:toks[shut].pos]); last != "" || len(out) > 0 {
		out = append(out, last)
	}
	return out
}

type specEdit struct {
	pos, end int
	text     string
}

func applyEdits(src string, edits []specEdit) string {
	sort.SliceStable(edits, func(i, j int) bool { return edits[i].pos < edits[j].pos })
	var b strings.Builder
	last := 0
	for _, ed := range edits {
		b.WriteString(src[last:ed.pos])
		b.WriteString(ed.text)
		last = ed.end
	}
	b.WriteString(src[last:])
	return b.String()
}

// words rewrites the sugar words: held, object, balance, total, owns,
// reads, ownsAll, unchanged, MaxInt64, MinInt64, result and resultN.
func (e *sugarEnv) words(src string) (string, string) {
	toks := specTokens(src)
	var edits []specEdit
	for i := 0; i < len(toks); i++ {
		tk := toks[i]
		if !bareAt(toks, i) {
			continue
		}
		called := i+1 < len(toks) && toks[i+1].tok == token.LPAREN
		if fn, ok := sugarCalls[tk.lit]; ok && called {
			if err := e.collides(tk.lit); err != "" {
				return "", err
			}
			shut := tokClose(toks, i+1)
			if shut < 0 {
				return "", fmt.Sprintf("%s( has no closing )", tk.lit)
			}
			args := tokArgs(src, toks, i+1, shut)
			switch tk.lit {
			case "unchanged":
				if len(args) == 0 {
					return "", "unchanged names at least one expression"
				}
				var parts []string
				for _, a := range args {
					a, err := e.words(a)
					if err != "" {
						return "", err
					}
					useSame, plain := false, false
					if parsed, perr := parser.ParseExpr(a); perr == nil && e.t != nil && e.sc != nil {
						switch parsed.(type) {
						case *ast.Ident, *ast.SelectorExpr, *ast.IndexExpr, *ast.CallExpr, *ast.ParenExpr, *ast.StarExpr, *ast.TypeAssertExpr, *ast.CompositeLit:
							plain = true
						default:
							unlisted(parsed, 0) // put in brackets
						}
						if typ := e.collType(parsed); typ != nil {
							switch nonNil(typ).(type) {
							case *types.Slice, *types.Map:
								return "", fmt.Sprintf("unchanged(%s) is unsupported: it would compare which slice or map this is, not what is in it; write unchanged(view(%s)) for what a slice holds, or %s == old(%s) for the same slice or map", a, a, a, a)
							}
							if holdsSliceOrMap(typ, e.sc.pkg, map[types.Type]bool{}) {
								return "", fmt.Sprintf("unchanged(%s) is unsupported: a slice or map in it is compared by which one it is, not by what is in it; write %s == old(%s) for that, or name the parts", a, a, a)
							}
							if (types.IsInterface(nonNil(typ)) && !isRealmType(typ) && !isRuntimeRealmType(typ)) || isFloaty(typ) || e.t.eqValue(typ) {
								useSame = true
							}
						}
					}
					if !plain {
						a = "(" + a + ")"
					}
					if useSame {
						parts = append(parts, "same("+a+", old("+a+"))")
					} else {
						parts = append(parts, a+" == old("+a+")")
					}
				}
				text := strings.Join(parts, " && ")
				if !sugarSeparated(toks, i, shut) {
					text = "(" + text + ")"
				}
				edits = append(edits, specEdit{tk.pos, toks[shut].end, text})
				i = shut
				continue
			case "reads", "readsAll":
				if len(args) == 0 {
					return "", fmt.Sprintf("%s takes at least one location", tk.lit)
				}
				if len(args) == 1 {
					if isShareText(args[0]) {
						return "", fmt.Sprintf("%s needs a location before the share", tk.lit)
					}
					edits = append(edits, specEdit{toks[shut].pos, toks[shut].pos, ", 1/2"})
					edits = append(edits, specEdit{tk.pos, tk.end, fn})
					continue
				}
				if len(args) == 2 && isShareText(args[1]) {
					if isShareText(args[0]) {
						return "", fmt.Sprintf("%s needs a location before the share", tk.lit)
					}
					edits = append(edits, specEdit{tk.pos, tk.end, fn})
					continue
				}
				share := "1/2"
				locs := args
				if isShareText(args[len(args)-1]) {
					share = strings.TrimSpace(args[len(args)-1])
					locs = args[:len(args)-1]
				}
				if len(locs) == 0 {
					return "", fmt.Sprintf("%s needs at least one location", tk.lit)
				}
				var parts []string
				for _, loc := range locs {
					if isShareText(loc) {
						return "", fmt.Sprintf("%s share must be the last argument", tk.lit)
					}
					loc, err := e.words(loc)
					if err != "" {
						return "", err
					}
					parts = append(parts, fmt.Sprintf("%s(%s, %s)", fn, loc, share))
				}
				text := strings.Join(parts, " && ")
				if !sugarSeparated(toks, i, shut) {
					text = "(" + text + ")"
				}
				edits = append(edits, specEdit{tk.pos, toks[shut].end, text})
				i = shut
				continue
			case "owns", "ownsAll":
				if len(args) == 0 {
					return "", fmt.Sprintf("%s takes at least one location", tk.lit)
				}
				if len(args) == 1 {
					if isShareText(args[0]) {
						return "", fmt.Sprintf("%s takes a location, not a share", tk.lit)
					}
					edits = append(edits, specEdit{tk.pos, tk.end, fn})
					continue
				}
				alt := "reads(e, q)"
				if tk.lit == "ownsAll" {
					alt = "readsAll(s, q)"
				}
				var parts []string
				for _, loc := range args {
					if isShareText(loc) {
						return "", fmt.Sprintf("%s grants full permission and takes no share; write %s for a share", tk.lit, alt)
					}
					loc, err := e.words(loc)
					if err != "" {
						return "", err
					}
					parts = append(parts, fmt.Sprintf("%s(%s)", fn, loc))
				}
				text := strings.Join(parts, " && ")
				if !sugarSeparated(toks, i, shut) {
					text = "(" + text + ")"
				}
				edits = append(edits, specEdit{tk.pos, toks[shut].end, text})
				i = shut
				continue
			}
			edits = append(edits, specEdit{tk.pos, tk.end, fn})
			continue
		}
		if called {
			continue
		}
		if lit, ok := sugarConsts[tk.lit]; ok {
			if err := e.collides(tk.lit); err != "" {
				return "", err
			}
			if tk.pos > 0 && strings.ContainsRune("+-", rune(src[tk.pos-1])) {
				lit = " " + lit
			}
			edits = append(edits, specEdit{tk.pos, tk.end, lit})
			continue
		}
		if name, err := e.resultWord(tk.lit); err != "" {
			return "", err
		} else if name != "" {
			edits = append(edits, specEdit{tk.pos, tk.end, name})
		}
	}
	return applyEdits(src, edits), ""
}

// isPermissionExpr reports whether e has the syntax of a Viper permission
// share accepted by specTrans.permission: a literal fraction like 1/2, or
// one of the share keywords write, wildcard, none.
func isPermissionExpr(e ast.Expr) bool {
	switch x := e.(type) {
	case *ast.BasicLit:
		return x.Kind == token.INT || x.Kind == token.FLOAT
	case *ast.Ident:
		return x.Name == "write" || x.Name == "wildcard" || x.Name == "none"
	case *ast.ParenExpr:
		return isPermissionExpr(x.X)
	case *ast.BinaryExpr:
		return x.Op == token.QUO && isPermissionExpr(x.X) && isPermissionExpr(x.Y)
	default:
		unlisted(e, 0) // read as a place, which acc refuses when it is none
	}
	return false
}

func isShareText(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" {
		return false
	}
	e, err := parser.ParseExpr(s)
	return err == nil && isPermissionExpr(e)
}

// sugarSeparated reports whether toks[from..to] stands where && and || bind
// looser than anything around it, so a conjunction needs no brackets there.
func sugarSeparated(toks []specTok, from, to int) bool {
	before := from == 0
	if !before {
		switch toks[from-1].tok {
		case token.LAND, token.LOR, token.LPAREN, token.COMMA, token.COLON, token.RBRACE:
			before = true
		case token.GTR: // the > of ==>
			before = from >= 2 && toks[from-2].tok == token.EQL
		}
	}
	after := to == len(toks)-1
	if !after {
		switch toks[to+1].tok {
		case token.LAND, token.LOR, token.RPAREN, token.COMMA:
			after = true
		case token.EQL:
			after = to+2 < len(toks) && toks[to+2].tok == token.GTR
		}
	}
	return before && after
}

// resultWord is the result a contract's `result` (of several) or `resultN`
// names, "" when the word is not one.
func (e *sugarEnv) resultWord(word string) (string, string) {
	if e.fd == nil {
		return "", ""
	}
	results := e.fd.Type.Results
	n := 0
	switch {
	case word == "result":
		if _, taken := e.sc.names["result"]; taken || len(results) < 2 {
			return "", ""
		}
		if e.inBody {
			if err := e.collides(word); err != "" {
				return "", err
			}
		}
	case resultNRe.MatchString(word):
		if err := e.collides(word); err != "" {
			return "", err
		}
		n, _ = strconv.Atoi(word[len("result"):])
		n--
		if n >= len(results) {
			return "", fmt.Sprintf("%s returns %d values, so `%s` names none of them", gnoDisplayName(e.fd), len(results), word)
		}
	case word == "result0" || word == "result1":
		// A ghost declaration with several results is named result0,
		// result1; a method's are res0, res1, and a Go function's `result`
		// or `result2` onwards.
		if _, declared := e.sc.names[word]; declared {
			return "", ""
		}
		return "", fmt.Sprintf("unsupported: a result is `result` or `result2` onwards, not `%s`", word)
	default:
		return "", ""
	}
	if r := results[n].Name; r != "" && r != "_" {
		return string(r), ""
	}
	return fmt.Sprintf("res%d", n), ""
}

// collides refuses a sugar word the contract's scope or the package
// already declares: there the word means the declaration.
func (e *sugarEnv) collides(word string) string {
	if e.inBody && e.t != nil {
		if _, own := e.t.bodyNames[word]; own {
			return fmt.Sprintf("unsupported: %s is a word of the contract language and also a local of this function, so which one it means is not known: rename the local", word)
		}
	}
	in := ""
	if e.fd != nil {
		in = " in " + gnoDisplayName(e.fd)
	}
	hint := sugarHints[word]
	if hint == "" {
		hint = "res" + strings.TrimPrefix(word, "result")
		if n, err := strconv.Atoi(strings.TrimPrefix(word, "result")); err == nil {
			hint = fmt.Sprintf("res%d", n-1)
		}
	}
	if _, ok := e.sc.names[word]; ok {
		return fmt.Sprintf("unsupported%s: %s is a name of this contract; write %s", in, word, hint)
	}
	if e.sc.pkg != nil && e.sc.pkg.Scope().Lookup(word) != nil {
		at := ""
		if n := e.t.declLine(word); n > 0 {
			at = fmt.Sprintf(" (line %d)", n)
		}
		return fmt.Sprintf("unsupported%s: %s is declared by this package%s; write %s", in, word, at, hint)
	}
	return ""
}

var declLineRe = regexp.MustCompile(`^\s*(?:(?:var|const|type)\s+|func\s+(?:\([^)]*\)\s*)?)?([A-Za-z_]\w*)\b`)

// declLine is the line of this file declaring name at package level, or 0.
func (t *translator) declLine(name string) int {
	block := false
	for i, line := range t.lines {
		text := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(text, "//"):
			continue
		case text == ")":
			block = false
			continue
		case regexp.MustCompile(`^(var|const|type)\s*\($`).MatchString(text):
			block = true
			continue
		}
		top := !strings.HasPrefix(line, " ") && !strings.HasPrefix(line, "\t")
		if m := declLineRe.FindStringSubmatch(text); m != nil && m[1] == name && ((top && m[0] != m[1]) || block) {
			return i + 1
		}
	}
	return 0
}

// forEach is `for each x in t: P`, `for each k, x in t: P` or `for each
// key k in t: P`, each with an optional `where W` before the colon: the
// quantifier over an objects tree, a ledger tree, a slice or an array.
func (e *sugarEnv) forEach(rest string) (string, string) {
	src := "for each " + rest
	in := indexTopLevel(rest, " in ")
	colon := indexTopLevel(rest, ":")
	if in < 0 || colon < in {
		return "", fmt.Sprintf("cannot read `%s`: write for each x in t: P", src)
	}
	head := strings.Fields(strings.ReplaceAll(rest[:in], ",", " , "))
	coll, body := strings.TrimSpace(rest[in+4:colon]), strings.TrimSpace(rest[colon+1:])
	where := ""
	if w := indexTopLevel(coll, " where "); w >= 0 {
		coll, where = strings.TrimSpace(coll[:w]), strings.TrimSpace(coll[w+len(" where "):])
	}
	key, elem, keyOnly := "", "", false
	switch {
	case len(head) == 2 && head[0] == "key":
		key, keyOnly = head[1], true
	case len(head) == 3 && head[1] == ",":
		key, elem = head[0], head[2]
	case len(head) == 1:
		elem = head[0]
	default:
		return "", fmt.Sprintf("cannot read the names of `%s`: write x, k, x or key k", src)
	}
	for _, n := range []string{key, elem} {
		if n != "" && !token.IsIdentifier(n) {
			return "", fmt.Sprintf("%s in `%s` is not a name", n, src)
		}
	}
	x, err := parser.ParseExpr(coll)
	if err != nil {
		return "", fmt.Sprintf("cannot parse %s in `%s`", coll, src)
	}
	typ := e.collType(x)
	if typ == nil {
		return "", fmt.Sprintf("cannot tell what %s is in `%s`", coll, src)
	}
	if key == "" {
		if namesIdent(body, "k") || namesIdent(where, "k") {
			return "", fmt.Sprintf("`%s` names k, which it binds as the key: name the key, for each k2, %s in %s", src, elem, coll)
		}
		key = "k"
		for next := "k_obj"; e.known(key) || namesIdent(coll+" "+body+" "+where, key); next += "b" {
			key = next
		}
	}
	// Bound, a name takes the place of the same name in the collection.
	if namesIdent(coll, key) || e.declares(key) {
		return "", fmt.Sprintf("the key %s of `%s` is already a name of the package or of %s; pick another", key, src, coll)
	}
	for _, m := range boundNameRe.FindAllStringSubmatch(body+" "+where, -1) {
		for _, n := range []string{m[1], m[2]} {
			if n != "" && (n == key || namesIdent(coll, n)) {
				return "", fmt.Sprintf("`%s` binds %s again inside, where %s needs it; pick another name", src, n, coll)
			}
		}
	}
	if _, taken := e.sc.names[key]; taken {
		return "", fmt.Sprintf("the key %s of `%s` is already a name of this contract; pick another", key, src)
	}
	base := coll
	switch x.(type) {
	case *ast.Ident, *ast.SelectorExpr, *ast.IndexExpr, *ast.CallExpr, *ast.ParenExpr:
	default:
		base = "(" + coll + ")"
	}
	var ktype, term, oldTerm, trig, guard string
	switch u := typ.Underlying().(type) {
	case *types.Map:
		return "", fmt.Sprintf("unsupported%s: for each over %s, a map: there is no map form; write forall k K :: {...} has(%s, k) ==> ...", e.where(), coll, coll)
	case *types.Slice:
		ktype, term, guard = "int", "view("+coll+")["+key+"]", "0 <= "+key+" && "+key+" < len(view("+coll+"))"
		oldTerm, trig = "old(view("+coll+"))["+key+"]", term
	case *types.Array:
		ktype, term, guard = "int", base+"["+key+"]", fmt.Sprintf("0 <= %s && %s < %d", key, key, u.Len())
		trig = term
	default:
		if isBPTree(typ) {
			// a bptree/map tree: x is the value stored under k, nil when absent
			ktype, term, trig = "string", "bstored("+coll+", "+key+")", "bstored("+coll+", "+key+")"
			oldTerm = "old(" + term + ")"
			if keyOnly || !(namesIdent(body, elem) || namesIdent(where, elem)) {
				return "", fmt.Sprintf("`%s` is over a bptree/map tree and names no value, so nothing triggers it: write for each k, v in %s and use v", src, coll)
			}
			break
		}
		if !isAvlTree(typ) {
			return "", fmt.Sprintf("unsupported%s: for each over %s, which is not an avl tree, a bptree, a slice or an array", e.where(), coll)
		}
		ktype = "string"
		if e.objects && e.packageVar(x) {
			term, guard = "obj("+coll+", "+key+")", "has("+coll+", "+key+")"
			trig = term
			if keyOnly {
				trig = guard
			}
		} else if sel, ok := x.(*ast.SelectorExpr); ok && e.t.avlMapField(e.collType(sel.X), sel.Sel.Name) {
			// an avl/map tree: x is the value stored under k, nil when absent
			term, trig = "stored("+coll+", "+key+")", "stored("+coll+", "+key+")"
			if keyOnly || !(namesIdent(body, elem) || namesIdent(where, elem)) {
				return "", fmt.Sprintf("`%s` is over an avl/map tree and names no value, so nothing triggers it: write for each k, v in %s and use v", src, coll)
			}
		} else {
			term, trig = "bal("+coll+", "+key+")", "bal("+coll+", "+key+")"
			if keyOnly || !(namesIdent(body, elem) || namesIdent(where, elem)) {
				return "", fmt.Sprintf("`%s` is over a ledger and names no balance, so nothing triggers it: write for each k, b in %s and use b", src, coll)
			}
		}
	}
	if keyOnly && ktype != "string" {
		return "", fmt.Sprintf("`%s`: for each key is for a tree; write for each k, x in %s", src, coll)
	}
	if elem != "" {
		body, where = substElem(body, elem, term, oldTerm), substElem(where, elem, term, oldTerm)
	}
	inner := &sugarEnv{t: e.t, sc: e.sc.with(key, types.Typ[types.String]), fd: e.fd, objects: e.objects}
	if ktype == "int" {
		inner.sc = e.sc.with(key, types.Typ[types.Int])
	}
	body, msg := inner.desugar(body)
	if msg != "" {
		return "", msg
	}
	if where != "" {
		if where, msg = inner.words(where); msg != "" {
			return "", msg
		}
		if indexTopLevel(where, "||") >= 0 || indexTopLevel(where, "==>") >= 0 {
			where = "(" + where + ")"
		}
	}
	cond := guard
	if where != "" {
		if cond != "" {
			cond += " && "
		}
		cond += where
	}
	// A nested for each is one quantifier over both keys, both triggers.
	if m := nestedForall.FindStringSubmatch(body); m != nil {
		if cond != "" {
			m[4] = cond + " ==> " + underArrow(m[4])
		}
		return fmt.Sprintf("forall %s %s :: forall %s %s :: {%s, %s} %s", key, ktype, m[1], m[2], trig, m[3], m[4]), ""
	}
	if cond != "" {
		body = cond + " ==> " + underArrow(body)
	}
	return fmt.Sprintf("forall %s %s :: {%s} %s", key, ktype, trig, body), ""
}

// underArrow puts body in parentheses when it holds an operator that would
// take `cond ==>` into its own left side.
func underArrow(body string) string {
	if indexTopLevel(body, "<==>") >= 0 || indexTopLevel(body, "?") >= 0 {
		return "(" + body + ")"
	}
	return body
}

// boundNameRe finds the names a quantifier or a for each binds.
var boundNameRe = regexp.MustCompile(`\b(?:forall|exists|for each(?: key)?)\s+(\w+)(?:\s*,\s*(\w+))?`)

// nestedForall reads the single-trigger quantifier forEach itself writes.
var nestedForall = regexp.MustCompile(`^forall (\w+) (\w+) :: \{([^{}]*)\} (.*)$`)

// holdsSliceOrMap: a value of typ holds a slice or a map, which `==` compares
// by identity. An interface does when a type of pkg or its imports that does
// fits it; `any` always.
func holdsSliceOrMap(typ types.Type, pkg *types.Package, seen map[types.Type]bool) bool {
	if seen[typ] {
		return false
	}
	seen[typ] = true
	switch u := nonNil(typ).(type) {
	case *types.Slice, *types.Map:
		return true
	case *types.Interface:
		if isRealmType(typ) || isRuntimeRealmType(typ) {
			return false
		}
		if u.NumMethods() == 0 || pkg == nil {
			return true
		}
		for _, p := range append([]*types.Package{pkg}, pkg.Imports()...) {
			for _, name := range p.Scope().Names() {
				tn, ok := p.Scope().Lookup(name).(*types.TypeName)
				if !ok || types.IsInterface(tn.Type()) || !types.Implements(tn.Type(), u) {
					continue
				}
				if holdsSliceOrMap(tn.Type(), pkg, seen) {
					return true
				}
			}
		}
	case *types.Array:
		return holdsSliceOrMap(u.Elem(), pkg, seen)
	case *types.Struct:
		for i := 0; i < u.NumFields(); i++ {
			if holdsSliceOrMap(u.Field(i).Type(), pkg, seen) {
				return true
			}
		}
	}
	return false
}

// declares: name is one of the package's own.
func (e *sugarEnv) declares(name string) bool {
	return e.sc.pkg != nil && e.sc.pkg.Scope().Lookup(name) != nil
}

// known: name is one of the package's, this contract's or the body's.
func (e *sugarEnv) known(name string) bool {
	_, own := e.t.bodyNames[name]
	_, taken := e.sc.names[name]
	return own || taken || e.declares(name)
}

func (e *sugarEnv) where() string {
	if e.fd == nil {
		return ""
	}
	return " in " + gnoDisplayName(e.fd)
}

// collType is the static type of a for each's collection; a package
// variable is typed by its declaration even where no body wrote it yet.
func (e *sugarEnv) collType(x ast.Expr) types.Type {
	if e.packageVar(x) {
		return e.sc.pkg.Scope().Lookup(x.(*ast.Ident).Name).Type()
	}
	return (&specTrans{t: e.t, sc: e.sc, fd: e.fd, inBody: e.inBody}).typeOfSpec(x)
}

func (e *sugarEnv) packageVar(x ast.Expr) bool {
	id, ok := x.(*ast.Ident)
	if !ok || e.sc.pkg == nil {
		return false
	}
	if _, local := e.sc.names[id.Name]; local {
		return false
	}
	_, isVar := e.sc.pkg.Scope().Lookup(id.Name).(*types.Var)
	return isVar
}

// substElem replaces the element's name by its term, and a slice's old(x)
// by old(view(s))[k], the form the corpus writes.
func substElem(src, elem, term, oldTerm string) string {
	toks := specTokens(src)
	var edits []specEdit
	for i := 0; i < len(toks); i++ {
		if !bareAt(toks, i) {
			continue
		}
		if oldTerm != "" && toks[i].lit == "old" && i+3 < len(toks) && toks[i+1].tok == token.LPAREN &&
			toks[i+2].tok == token.IDENT && toks[i+2].lit == elem && toks[i+3].tok == token.RPAREN {
			edits = append(edits, specEdit{toks[i].pos, toks[i+3].end, oldTerm})
			i += 3
			continue
		}
		if toks[i].lit == elem {
			edits = append(edits, specEdit{toks[i].pos, toks[i].end, term})
		}
	}
	return applyEdits(src, edits)
}

// desugarSources rewrites the sugar in contracts and file-level invariants
// before any pass reads them, so every pass that scans clause text (which
// trees are objects trees, which permissions an author wrote) sees the
// clause the sugar stands for. Line numbers do not move.
func desugarSources(files []*gnolang.FileNode, srcs [][]string, tis []*typeIndex) {
	for i, fn := range files {
		if i < len(tis) {
			placeVarNames(fn, tis[i])
		}
	}
	objects := false
	for _, lines := range srcs {
		for _, l := range lines {
			if rest, ok := strings.CutPrefix(strings.TrimSpace(l), "// @"); ok {
				if name, ok := parseUse(strings.TrimSpace(rest)); ok {
					if m, arg := splitUse(name); m == "avl/objects" && arg != "" {
						objects = true
					}
				}
			}
		}
	}
	for i, fn := range files {
		if i >= len(tis) || tis[i] == nil || tis[i].pkg == nil || !maySugarRe.MatchString(strings.Join(srcs[i], "\n")) {
			continue
		}
		lines := srcs[i]
		t := newTranslator(strings.Join(lines, "\n"), tis[i])
		for n, line := range lines {
			if strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
				continue
			}
			rest, ok := strings.CutPrefix(strings.TrimSpace(line), "// @")
			if !ok {
				continue
			}
			clause, ok := strings.CutPrefix(strings.TrimSpace(rest), "invariant ")
			if !ok || !maySugarRe.MatchString(clause) {
				continue
			}
			clause = strings.TrimSpace(clause)
			sc, head, expr := &specScope{names: map[string]types.Type{}, pkg: tis[i].pkg}, "", clause
			if m := typeInvRe.FindStringSubmatch(clause); m != nil {
				head, expr = clause[:len(clause)-len(m[3])], m[3]
				if sc = t.typeInvScope(m[1], m[2], m[3]); sc == nil {
					continue
				}
			}
			env := &sugarEnv{t: t, sc: sc, objects: objects}
			if out, err := env.desugar(expr); err == "" && out != expr {
				lines[n] = "// @ invariant " + head + out
			}
		}
		for _, d := range fn.Decls {
			if fd, ok := d.(*gnolang.FuncDecl); ok {
				t.desugarContract(fd, lines, objects)
			}
		}
	}
	inferSources(files, srcs, tis)
}

// typeInvScope is the scope of `T(r): P` or `T: P`: the binder, found as
// noteTypeInv finds it; nil where it would refuse.
func (t *translator) typeInvScope(typ, binder, clause string) *specScope {
	st := t.structNamed(typ)
	tn, _ := t.ti.pkg.Scope().Lookup(typ).(*types.TypeName)
	if st == nil || tn == nil {
		return nil
	}
	if binder == "" {
		found := selectors(clause, st)
		if len(found) != 1 {
			return nil
		}
		binder = found[0]
	}
	return &specScope{names: map[string]types.Type{binder: types.NewPointer(tn.Type())}, pkg: t.ti.pkg}
}

// clauses writes out the sugar of a contract's clauses; one it cannot read stays.
func (e *sugarEnv) clauses(contract []string) []string {
	norm := make([]string, len(contract))
	for i, c := range contract {
		if kw, expr, ok := strings.Cut(strings.TrimSpace(c), " "); ok &&
			(kw == "requires" || kw == "ensures" || kw == "preserves") &&
			maySugarRe.MatchString(expr) {
			if out, err := e.desugar(expr); err == "" {
				c = kw + " " + out
			}
		}
		norm[i] = c
	}
	return norm
}

// desugarContract rewrites the sugar in the contract above fd. A clause
// wrapped over lines lands whole on its first line; the rest stay `// @`.
func (t *translator) desugarContract(fd *gnolang.FuncDecl, lines []string, objects bool) {
	above := annotationLines(lines, fd.GetSpan().Pos.Line)
	slices.Reverse(above)
	var groups [][]int
	for _, n := range above {
		c := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(lines[n]), "// @"))
		if _, ok := parseUse(c); ok {
			continue
		}
		if len(groups) > 0 && !opensClause(c) {
			groups[len(groups)-1] = append(groups[len(groups)-1], n)
			continue
		}
		groups = append(groups, []int{n})
	}
	var sc *specScope
	for _, g := range groups {
		joined := specClauseText(lines[g[0]])
		for _, n := range g[1:] {
			joined = joinClause(joined, specClauseText(lines[n]))
		}
		if !maySugarRe.MatchString(joined) {
			continue
		}
		kw, expr, ok := strings.Cut(joined, " ")
		if !ok || (kw != "requires" && kw != "ensures" && kw != "preserves") || strings.Contains(expr, " is ") {
			continue
		}
		if sc == nil {
			sc = t.scopeFor(fd)
		}
		expr = strings.TrimSpace(expr)
		out, err := (&sugarEnv{t: t, sc: sc, fd: fd, objects: objects}).desugar(expr)
		if err != "" || out == expr {
			continue
		}
		indent := lines[g[0]][:len(lines[g[0]])-len(strings.TrimLeft(lines[g[0]], " \t"))]
		lines[g[0]] = indent + "// @ " + kw + " " + out
		for _, n := range g[1:] {
			lines[n] = indent + "// @"
		}
	}
}

var accWordRe = regexp.MustCompile(`\bacc(All)?\(`)

// accNotice is a one-line notice for a file whose `// @` lines write acc
// outside raw: owns and reads say the same, and acc stays accepted.
func accNotice(path string) string {
	src, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	n := 0
	for _, l := range strings.Split(string(src), "\n") {
		rest, ok := strings.CutPrefix(strings.TrimSpace(l), "// @")
		if ok && !strings.HasPrefix(strings.TrimSpace(rest), "raw") && accWordRe.MatchString(rest) {
			n++
		}
	}
	if n == 0 {
		return ""
	}
	return fmt.Sprintf("notice: %d %s write acc outside raw; owns(e), reads(e) and reads(e, q) say the same, and acc stays accepted", n, plural(n, "clause line"))
}

// ---------- what a caller owes ----------

var predDeclRe = regexp.MustCompile(`(?m)^predicate (\w+)\(`)

// entryRequires lists each translated entry's author-written requires and
// preserves clauses, from the source as written (the sugar) plus any attached
// sidecar -spec files, except those that only ask for permission: the
// separation premise already names those. A bodied predicate whose body holds
// non-permission constraints (e.g. `predicate Impossible() { false }`) is NOT
// hidden as permission-only.
func (t *translator) entryRequires(paths []string, vpr string) []certRequire {
	entries := map[string]bool{}
	for _, m := range append(slices.Clone(t.emitted), t.assumed...) {
		// main is called from outside too, by whoever runs the program.
		if g, ok := t.gnoNames[m]; ok && (t.isEntry(m) || g == "main") {
			entries[g] = true
		}
	}
	bodies, names := map[string]string{}, map[string]bool{}
	for _, pd := range bodiedPredicateDecls(vpr) {
		bodies[pd.name] = pd.body
	}
	for _, m := range predDeclRe.FindAllStringSubmatch(vpr, -1) {
		names[m[1]] = true
	}
	preds := ticketPreds(names, bodies)
	allPaths := append([]string{}, paths...)
	for _, sp := range splitSpecList(sidecarSpecFlag) {
		if !slices.Contains(allPaths, sp) {
			allPaths = append(allPaths, sp)
		}
	}
	out := []certRequire{}
	for _, p := range allPaths {
		src, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		src = normalizeSpecCommentPrefix(src)
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, p, src, parser.SkipObjectResolution)
		if err != nil {
			continue
		}
		lines := strings.Split(string(src), "\n")
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || !entries[astDisplayName(fd)] {
				continue
			}
			for _, c := range authorClauses(lines, fset.Position(fd.Pos()).Line) {
				kw, rest := splitLeadingWord(c)
				if kw == "raw" {
					kw, rest = splitLeadingWord(rest)
				}
				clause := stripClauseComment(strings.TrimSpace(rest))
				if (kw != "requires" && kw != "preserves") || clause == "" {
					continue
				}
				if permissionOnly(clause, preds) {
					// over package state no caller can establish it: an assumption, listed
					_, why, ok := strings.Cut(strings.TrimSpace(rest)[len(clause):], "// assumed at entry:")
					if !ok && !t.overPackageState(clause, fd) {
						continue
					}
					if !ok {
						why = " (no reason given)"
					}
					clause += " -- assumed at entry:" + strings.TrimRight(why, " ")
				}
				cr := certRequire{Func: astDisplayName(fd), Clause: clause}
				if !slices.Contains(out, cr) {
					out = append(out, cr)
				}
			}
		}
	}
	fns := slices.Sorted(maps.Keys(t.ownedReq))
	for _, fn := range fns {
		cls := t.ownedReq[fn]
		if !entries[fn] {
			continue
		}
		for _, c := range cls {
			if !slices.Contains(out, certRequire{Func: fn, Clause: c}) {
				out = append(out, certRequire{Func: fn, Clause: c})
			}
		}
	}
	for _, fn := range slices.Sorted(maps.Keys(t.factReqs)) {
		for _, f := range t.factReqs[fn] {
			if cr := (certRequire{Func: fn, Clause: f.text}); entries[fn] && !slices.Contains(out, cr) && !t.panicsFirst(t.declNamed(fn), f) {
				out = append(out, cr)
			}
		}
	}
	for _, cr := range t.typeInvNonNilReqs {
		if entries[cr.Func] && !slices.Contains(out, cr) {
			out = append(out, cr)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Func < out[j].Func })
	return out
}

// splitLeadingWord splits s into its first whitespace-delimited token and the trimmed remainder.
func splitLeadingWord(s string) (string, string) {
	s = strings.TrimSpace(s)
	i := strings.IndexAny(s, " \t\r\n")
	if i < 0 {
		return s, ""
	}
	return s[:i], strings.TrimSpace(s[i:])
}

// astDisplayName is gnoDisplayName for a go/ast declaration.
func astDisplayName(fd *ast.FuncDecl) string {
	if fd.Recv == nil || len(fd.Recv.List) == 0 {
		return fd.Name.Name
	}
	return "(" + types.ExprString(fd.Recv.List[0].Type) + ")." + fd.Name.Name
}

// authorClauses is the `// @` block above line (1-based) as written, a
// wrapped clause joined, `use` lines dropped: annotationsAbove without inference.
func authorClauses(lines []string, line int) []string {
	above := annotationLines(lines, line)
	slices.Reverse(above)
	var out []string
	skipCont := false
	for _, n := range above {
		l := lines[n]
		c := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(l), "// @"))
		if c == "" {
			continue
		}
		if _, ok := parseUse(c); ok {
			skipCont = true
			continue
		}
		if (strings.HasPrefix(c, "invariant ") || strings.HasPrefix(c, "rule ")) &&
			!strings.HasPrefix(l, " ") && !strings.HasPrefix(l, "\t") {
			skipCont = true
			continue
		}
		if !opensClause(c) {
			if skipCont {
				continue
			}
			if len(out) > 0 {
				out[len(out)-1] = joinClause(out[len(out)-1], c)
				continue
			}
		}
		skipCont = false
		out = append(out, c)
	}
	return out
}

// stripClauseComment drops `//` and `/* */` comments outside quoted text.
func stripClauseComment(s string) string {
	return stripComments(s)
}

// splitClauseAt splits s at each sep outside brackets, quoted text and comments.
func splitClauseAt(s, sep string) []string {
	var out []string
	depth, start := 0, 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '"' || c == '\'' || c == '`' {
			i = scanQuoted(s, i) - 1
			continue
		}
		if c == '/' && i+1 < len(s) && (s[i+1] == '/' || s[i+1] == '*') {
			i = scanComment(s, i) - 1
			continue
		}
		switch {
		case c == '(' || c == '[' || c == '{':
			depth++
		case c == ')' || c == ']' || c == '}':
			depth--
		case depth == 0 && strings.HasPrefix(s[i:], sep):
			out = append(out, s[start:i])
			start = i + len(sep)
			i += len(sep) - 1
		}
	}
	return append(out, s[start:])
}

var permWords = map[string]bool{"owns": true, "reads": true, "ownsAll": true, "readsAll": true, "acc": true, "accAll": true}

var callHeadRe = regexp.MustCompile(`^([A-Za-z_]\w*)\(`)

// ticketPreds is those of names that hold tickets and state nothing else: with
// no body, or with a body of tickets and of such predicates.
func ticketPreds(names map[string]bool, bodies map[string]string) map[string]bool {
	out := map[string]bool{}
	for name := range names {
		if _, bodied := bodies[name]; !bodied {
			out[name] = true
		}
	}
	for changed := true; changed; {
		changed = false
		for name, body := range bodies {
			if !out[name] && permissionOnly(body, out) {
				out[name], changed = true, true
			}
		}
	}
	return out
}

// ticketsOnly: clause asks for tickets and states nothing, in its predicates either.
func (t *translator) ticketsOnly(clause string) bool {
	if len(t.ticketPredSet) == 0 || t.ticketPredsOf != len(t.preds) {
		bodies := map[string]string{}
		for name, pa := range t.predAcc {
			bodies[name] = noBraces(pa.body)
		}
		t.ticketPredSet, t.ticketPredsOf = ticketPreds(t.preds, bodies), len(t.preds)
	}
	return permissionOnly(clause, t.ticketPredSet)
}

// permissionOnly: every conjunct is owns/reads/ownsAll/acc/accAll, a
// predicate instance, or a `for each` over such conjuncts.
func permissionOnly(clause string, preds map[string]bool) bool {
	for _, a := range splitClauseAt(clause, "&&") {
		a = strings.TrimSpace(a)
		for strings.HasPrefix(a, "(") && parenClose(a, 0) == len(a)-1 {
			a = strings.TrimSpace(a[1 : len(a)-1])
		}
		if rest, ok := strings.CutPrefix(a, "for each "); ok {
			parts := splitClauseAt(rest, ":")
			if len(parts) < 2 || !permissionOnly(strings.Join(parts[1:], ":"), preds) {
				return false
			}
			continue
		}
		m := callHeadRe.FindStringSubmatch(a)
		if m == nil || !(permWords[m[1]] || preds[m[1]]) {
			return false
		}
		if parenClose(a, len(m[0])-1) != len(a)-1 {
			return false
		}
		// Inside owns(...), reads(...), acc(...): if an argument is a predicate
		// call P(...) (not a raw field/deref/index/aloc), require P to itself be
		// permission-only so `owns(P())` cannot smuggle boolean preconditions past REQUIRES.
		if permWords[m[1]] {
			inside := strings.TrimSpace(a[len(m[0]) : len(a)-1])
			for _, arg := range splitClauseAt(inside, ",") {
				arg = strings.TrimSpace(arg)
				for strings.HasPrefix(arg, "(") && parenClose(arg, 0) == len(arg)-1 {
					arg = strings.TrimSpace(arg[1 : len(arg)-1])
				}
				if im := callHeadRe.FindStringSubmatch(arg); im != nil && parenClose(arg, len(im[0])-1) == len(arg)-1 {
					if im[1] != "aloc" && im[1] != "globals" && !preds[im[1]] {
						return false
					}
				}
			}
		}
	}
	return true
}

// parenClose is the index of the bracket closing s[open], or -1.
func parenClose(s string, open int) int {
	depth := 0
	for i := open; i < len(s); i++ {
		c := s[i]
		if c == '"' || c == '\'' || c == '`' {
			i = scanQuoted(s, i) - 1
			continue
		}
		if c == '/' && i+1 < len(s) && (s[i+1] == '/' || s[i+1] == '*') {
			i = scanComment(s, i) - 1
			continue
		}
		switch c {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			if depth--; depth == 0 {
				return i
			}
		}
	}
	return -1
}

// overPackageState: in code not known to be /p/, the clause names a package
// variable and none of fd's parameters or its receiver.
func (t *translator) overPackageState(clause string, fd *ast.FuncDecl) bool {
	if t.stampMode() == "p" {
		return false
	}
	params := map[string]bool{}
	for _, fl := range []*ast.FieldList{fd.Recv, fd.Type.Params} {
		if fl == nil {
			continue
		}
		for _, f := range fl.List {
			for _, n := range f.Names {
				params[n.Name] = true
			}
		}
	}
	global := false
	for _, id := range reIdent.FindAllString(clause, -1) {
		if params[id] {
			return false
		}
		global = global || t.pkgVarNames[gnolang.Name(id)]
	}
	return global
}

var reIdent = regexp.MustCompile(`[A-Za-z_]\w*`)

// outsideQuotes reports whether src[i] is in neither quoted text nor a comment.
func outsideQuotes(src string, i int) bool {
	for j := 0; j < i; j++ {
		switch c := src[j]; {
		case c == '"' || c == '\'' || c == '`':
			j = scanQuoted(src, j) - 1
		case c == '/' && j+1 < len(src) && (src[j+1] == '/' || src[j+1] == '*'):
			j = scanComment(src, j) - 1
		}
		if j >= i {
			return false
		}
	}
	return true
}

// labelledOld rewrites old[L](e) to oldAt("L", e): the label is a name,
// not a variable the scope could resolve.
func labelledOld(src string) string {
	var b strings.Builder
	from := 0
	for _, m := range labelledOldRe.FindAllStringSubmatchIndex(src, -1) {
		if outsideQuotes(src, m[0]) {
			b.WriteString(src[from:m[0]] + `oldAt("` + src[m[2]:m[3]] + `", `)
			from = m[1]
		}
	}
	return b.String() + src[from:]
}

var labelledOldRe = regexp.MustCompile(`\bold\[([A-Za-z_][A-Za-z0-9_]*)\]\(`)

// nestedUnfolding rewrites a parenthesised `(unfolding P in e)` below the top
// of a clause, e.g. inside old(...), into the call unfolding(P, e) so Go's
// parser reads it; guardedCall prints it back.
func nestedUnfolding(src string) string {
	const head = "(unfolding "
	for from := 0; ; {
		i := strings.Index(src[from:], head)
		if i < 0 {
			return src
		}
		if i += from; !outsideQuotes(src, i) {
			from = i + 1
			continue
		}
		end := indexTopLevelClose(src[i:])
		if end < 0 {
			return src
		}
		inner := src[i+len(head) : i+end]
		at := indexTopLevel(inner, " in ")
		if at < 0 {
			return src
		}
		src = src[:i] + "(unfolding(" + strings.TrimSpace(inner[:at]) + ", " +
			strings.TrimSpace(inner[at+4:]) + ")" + src[i+end:]
	}
}

// nestedQuantifier rewrites parenthesised `(forall ...)` or `(exists ...)`
// appearing inside larger expressions (such as `p != nil ==> (forall k string :: ...)`)
// into `(__quant__("forall ..."))` so Go's parser can parse the surrounding
// expression and specexpr.go can delegate the inner quantifier back to s.text.
func nestedQuantifier(src string) string {
	for i := 0; i < len(src); i++ {
		c := src[i]
		if c == '"' || c == '\'' || c == '`' {
			i = scanQuoted(src, i) - 1
			continue
		}
		if c == '/' && i+1 < len(src) && (src[i+1] == '/' || src[i+1] == '*') {
			i = scanComment(src, i) - 1
			continue
		}
		if c != '(' {
			continue
		}
		rest := strings.TrimLeft(src[i+1:], " \t")
		if !strings.HasPrefix(rest, "forall ") && !strings.HasPrefix(rest, "exists ") {
			continue
		}
		end := indexTopLevelClose(src[i:])
		if end < 0 {
			continue
		}
		inner := strings.TrimSpace(src[i+1 : i+end])
		if _, ok := splitQuantifier(inner); !ok {
			continue
		}
		repl := "(__quant__(" + strconv.Quote(inner) + "))"
		src = src[:i] + repl + src[i+end+1:]
		i += len(repl) - 1
	}
	return src
}
