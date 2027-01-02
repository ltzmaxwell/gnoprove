package main

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/constant"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// The replay plan: the proved exported functions' clauses that a chain
// replay can evaluate, rewritten over the tx's arguments, its caller and
// reads through the realm's own getters. replay/check.go evaluates them.

const (
	rpCaller = "gnoproveCaller"
	rpOld    = "gnoproveOld"
)

type replayPlan struct {
	Certificate string         `json:"certificate"`
	Proved      []string       `json:"proved"`
	Funcs       []rpFunc       `json:"funcs"`
	Getters     []rpFunc       `json:"getters"`
	Clauses     []rpClause     `json:"clauses"`
	NotChecked  []rpNotChecked `json:"notChecked"`
	GhostReads  []string       `json:"ghostReads"` // ghost call -> getter, from a proved ensures
}

// rpFunc is an exported function: its non-realm parameters, in call order.
type rpFunc struct {
	Name   string    `json:"name"`
	Params []rpValue `json:"params"`
	Result *rpValue  `json:"result,omitempty"`
}

// rpValue is a basic value: Kind is int, bool or string; Type its Gno type.
type rpValue struct {
	Name string `json:"name,omitempty"`
	Kind string `json:"kind"`
	Type string `json:"type"`
}

type rpClause struct {
	Func string     `json:"func"`
	Kind string     `json:"kind"` // requires or ensures
	Text string     `json:"text"`
	Expr string     `json:"expr"`
	Olds []rpOldVal `json:"olds"`
	// State: the clause reads the realm through a getter, so it is only
	// evaluated where the tx's state probe is this call's own state.
	State bool `json:"state"`
}

type rpOldVal struct {
	Name string `json:"name"`
	Expr string `json:"expr"`
}

type rpNotChecked struct {
	Func string `json:"func"`
	Kind string `json:"kind"`
	Text string `json:"text"`
	Why  string `json:"why"`
}

// rpGhost is `result == g(args)` from a proved getter: g(args) is read on
// the chain by calling the getter.
type rpGhost struct {
	getter string
	call   *ast.CallExpr
	params []string
}

func runReplayPlan(certPath, input, out string) int {
	plan, err := buildReplayPlan(certPath, input)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	data, _ := json.MarshalIndent(plan, "", "  ")
	if out == "" {
		fmt.Println(string(data))
		return 0
	}
	if err := os.WriteFile(out, append(data, '\n'), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

func buildReplayPlan(certPath, input string) (*replayPlan, error) {
	data, err := os.ReadFile(certPath)
	if err != nil {
		return nil, err
	}
	var c cert
	if err := json.Unmarshal(data, &c); err != nil {
		return nil, fmt.Errorf("%s: %v", certPath, err)
	}
	switch c.Result.Verdict {
	case verdictPartial, verdictProved:
	default:
		return nil, fmt.Errorf("%s: verdict %s, nothing to check", certPath, c.Result.Verdict)
	}
	paths, err := inputFiles(input)
	if len(c.Package.Files) > 1 {
		// A certificate over the package: the file is one of its files.
		paths, err = inputFiles(filepath.Dir(input))
	}
	if err != nil {
		return nil, err
	}
	if got := hashFiles(paths); got != c.Package.SrcHash {
		return nil, fmt.Errorf("SOURCE DIFFERS: %s is for %s, %s hashes to %s", certPath, c.Package.SrcHash, input, got)
	}
	src, err := os.ReadFile(input)
	if err != nil {
		return nil, err
	}
	p, err := ogenLoad(input, src)
	if err != nil {
		return nil, err
	}
	plan := &replayPlan{Certificate: certPath, Proved: c.Result.Proved}
	proved := map[string]bool{}
	for _, n := range c.Result.Proved {
		proved[n] = true
	}

	// Pass 1: the exported functions, and the getters' ghost reads.
	var ghosts []rpGhost
	var decls []*ast.FuncDecl
	for _, d := range p.file.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok || fd.Recv != nil || !fd.Name.IsExported() {
			continue
		}
		decls = append(decls, fd)
		f, realm, ok := rpSignature(p, fd)
		if !ok {
			continue
		}
		plan.Funcs = append(plan.Funcs, f)
		if realm != "" || f.Result == nil || !proved[f.Name] {
			continue
		}
		plan.Getters = append(plan.Getters, f)
		for _, cl := range p.contractOf(fd) {
			rest, ok := strings.CutPrefix(cl, "ensures ")
			if !ok {
				continue
			}
			e, err := parser.ParseExpr(strings.TrimSpace(rest))
			be, ok := e.(*ast.BinaryExpr)
			if err != nil || !ok || be.Op != token.EQL {
				continue
			}
			lhs, ok := be.X.(*ast.Ident)
			call, ok2 := be.Y.(*ast.CallExpr)
			if !ok || !ok2 || (lhs.Name != "result" && lhs.Name != "res0") {
				continue
			}
			if id, ok := call.Fun.(*ast.Ident); !ok || p.pkg.Scope().Lookup(id.Name) != nil || types.Universe.Lookup(id.Name) != nil {
				continue // only a ghost function needs a getter to read it
			}
			var names []string
			for _, q := range f.Params {
				names = append(names, q.Name)
			}
			ghosts = append(ghosts, rpGhost{getter: f.Name, call: call, params: names})
			plan.GhostReads = append(plan.GhostReads, fmt.Sprintf("%s read as %s(%s), by its proved ensures", p.print(call), f.Name, strings.Join(names, ", ")))
		}
	}
	getters := map[string]bool{}
	for _, g := range plan.Getters {
		getters[g.Name] = true
	}

	// Pass 2: each clause, rewritten or refused.
	for _, fd := range decls {
		name := fd.Name.Name
		f, realm, sigOK := rpSignature(p, fd)
		for _, cl := range p.contractOf(fd) {
			kw, rest, _ := strings.Cut(cl, " ")
			for _, conj := range ogenConjuncts(strings.TrimSpace(rest)) {
				refuse := func(why string) {
					plan.NotChecked = append(plan.NotChecked, rpNotChecked{name, kw, conj, why})
				}
				switch {
				case !proved[name]:
					refuse("the certificate does not prove " + name)
					continue
				case !sigOK:
					refuse("a parameter a transaction cannot carry")
					continue
				case kw == "preserves":
					refuse("preserves is not restated")
					continue
				}
				e, err := parser.ParseExpr(implications(conj))
				if err != nil {
					refuse("not Go syntax")
					continue
				}
				if ogenIsAcc(e) {
					refuse("a permission, not a value")
					continue
				}
				if bridge := rpBridge(conj, name, ghosts); bridge != "" {
					refuse(bridge)
					continue
				}
				params := map[string]bool{}
				for _, q := range f.Params {
					params[q.Name] = true
				}
				rw := &rpRewriter{p: p, ghosts: ghosts, getters: getters, params: params, realm: realm}
				out := rw.walk(e, false)
				if rw.why == "" && kw == "requires" && len(rw.olds) > 0 {
					rw.why = "old in a precondition"
				}
				if rw.why != "" {
					refuse(rw.why)
					continue
				}
				plan.Clauses = append(plan.Clauses, rpClause{Func: name, Kind: kw, Text: conj,
					Expr: p.print(out), Olds: rw.olds, State: rw.state})
			}
		}
	}
	for _, inv := range ogenInvariants(p.lines) {
		plan.NotChecked = append(plan.NotChecked, rpNotChecked{"(realm)", "invariant", inv, "an invariant over unexported state"})
	}
	return plan, nil
}

// ogenInvariants is the file-level `// @ invariant` clauses.
func ogenInvariants(lines []string) []string {
	var out []string
	for _, l := range lines {
		if rest, ok := strings.CutPrefix(l, "// @ invariant "); ok {
			out = append(out, strings.TrimSpace(rest))
		}
	}
	return out
}

// rpSignature is fd's non-realm parameters and single result, all basic;
// realm names the realm parameter, if there is one.
func rpSignature(p *ogenPkg, fd *ast.FuncDecl) (f rpFunc, realm string, ok bool) {
	obj, _ := p.pkg.Scope().Lookup(fd.Name.Name).(*types.Func)
	if obj == nil {
		return f, "", false
	}
	sig := obj.Type().(*types.Signature)
	f.Name = fd.Name.Name
	ok = true
	for i := 0; i < sig.Params().Len(); i++ {
		v := sig.Params().At(i)
		if n, isNamed := types.Unalias(v.Type()).(*types.Named); isNamed && n.Obj().Name() == "realm" {
			realm = v.Name()
			continue
		}
		val, good := rpBasic(v.Type())
		if !good {
			ok = false
		}
		val.Name = v.Name()
		f.Params = append(f.Params, val)
	}
	if sig.Results().Len() == 1 {
		if val, good := rpBasic(sig.Results().At(0).Type()); good {
			f.Result = &val
		}
	}
	return f, realm, ok
}

func rpBasic(t types.Type) (rpValue, bool) {
	b, ok := t.Underlying().(*types.Basic)
	if !ok {
		return rpValue{Type: t.String()}, false
	}
	v := rpValue{Type: types.TypeString(t, func(*types.Package) string { return "" })}
	switch info := b.Info(); {
	case info&types.IsInteger != 0:
		v.Kind = "int"
	case info&types.IsBoolean != 0:
		v.Kind = "bool"
	case info&types.IsString != 0:
		v.Kind = "string"
	default:
		return v, false
	}
	return v, true
}

// rpRewriter turns a clause into an expression over the tx's arguments
// (by parameter name), rpCaller, rpOld<i> and getter calls; why says what
// it could not restate.
type rpRewriter struct {
	p       *ogenPkg
	ghosts  []rpGhost
	getters map[string]bool
	params  map[string]bool
	realm   string
	olds    []rpOldVal
	state   bool
	why     string
}

func (r *rpRewriter) fail(format string, args ...any) ast.Expr {
	if r.why == "" {
		r.why = fmt.Sprintf(format, args...)
	}
	return ast.NewIdent("false")
}

func (r *rpRewriter) walk(e ast.Expr, inOld bool) ast.Expr {
	switch x := e.(type) {
	case *ast.BasicLit:
		return x
	case *ast.ParenExpr:
		return &ast.ParenExpr{X: r.walk(x.X, inOld)}
	case *ast.UnaryExpr:
		return &ast.UnaryExpr{Op: x.Op, X: r.walk(x.X, inOld)}
	case *ast.BinaryExpr:
		return &ast.BinaryExpr{Op: x.Op, X: r.walk(x.X, inOld), Y: r.walk(x.Y, inOld)}
	case *ast.Ident:
		return r.ident(x)
	case *ast.SelectorExpr:
		if r.isCaller(x) {
			return ast.NewIdent(rpCaller)
		}
		return r.fail("reads %s, a field or method the replay does not restate", r.p.print(x))
	case *ast.CallExpr:
		if r.isCaller(x) {
			return ast.NewIdent(rpCaller)
		}
		id, _ := x.Fun.(*ast.Ident)
		if id != nil && id.Name == "old" && len(x.Args) == 1 {
			if inOld {
				return r.fail("old inside old")
			}
			inner := r.walk(x.Args[0], true)
			name := fmt.Sprintf("%s%d", rpOld, len(r.olds))
			r.olds = append(r.olds, rpOldVal{Name: name, Expr: r.p.print(inner)})
			return ast.NewIdent(name)
		}
		for _, g := range r.ghosts {
			if bind, ok := rpMatch(g.call, x, g.params); ok {
				args := make([]ast.Expr, len(g.params))
				for i, n := range g.params {
					args[i] = r.walk(bind[n], inOld)
				}
				r.state = true
				return &ast.CallExpr{Fun: ast.NewIdent(g.getter), Args: args}
			}
		}
		if id == nil {
			return r.fail("calls %s, which the replay does not restate", r.p.print(x.Fun))
		}
		switch {
		case r.getters[id.Name]:
			r.state = true
		case id.Name == "len":
		case rpConversion(r.p, id.Name):
		default:
			return r.fail("calls %s, not a proved getter of the realm", id.Name)
		}
		c := &ast.CallExpr{Fun: id}
		for _, a := range x.Args {
			c.Args = append(c.Args, r.walk(a, inOld))
		}
		return c
	default:
		unlisted(e, 0) // not restated, and the line says so
	}
	return r.fail("%T is not restated", e)
}

func (r *rpRewriter) ident(x *ast.Ident) ast.Expr {
	switch {
	case r.params[x.Name]:
		return x
	case x.Name == "result" || regexpRes(x.Name):
		return r.fail("names a result, which the replay does not record")
	case x.Name == r.realm && r.realm != "":
		return r.fail("names the realm %s other than as its caller", x.Name)
	case x.Name == "true" || x.Name == "false":
		return x
	}
	switch o := r.p.pkg.Scope().Lookup(x.Name).(type) {
	case *types.Const:
		v := o.Val()
		if inexactVal(v) || r.p.badConst[o] {
			return r.fail("%s", inexactConstMsg)
		}
		if v.Kind() == constant.String {
			return &ast.BasicLit{Kind: token.STRING, Value: strconv.Quote(constant.StringVal(v))}
		}
		return &ast.BasicLit{Kind: token.INT, Value: v.ExactString()}
	case *types.Var:
		return r.fail("reads the package variable %s, which a probe cannot", x.Name)
	case nil:
	default:
		return r.fail("names %s", x.Name)
	}
	if types.Universe.Lookup(x.Name) != nil {
		return x
	}
	return r.fail("names %s, a ghost no getter reads", x.Name)
}

// isCaller is callerOf(cur) or cur.Previous().Address().
func (r *rpRewriter) isCaller(e ast.Expr) bool {
	if r.realm == "" {
		return false
	}
	c, ok := e.(*ast.CallExpr)
	if !ok {
		return false
	}
	if id, ok := c.Fun.(*ast.Ident); ok && id.Name == "callerOf" && len(c.Args) == 1 {
		a, ok := c.Args[0].(*ast.Ident)
		return ok && a.Name == r.realm
	}
	return r.p.print(e) == r.realm+".Previous().Address()"
}

func rpConversion(p *ogenPkg, name string) bool {
	_, ok := types.Universe.Lookup(name).(*types.TypeName)
	return ok || slices.Contains([]string{"address"}, name)
}

// rpMatch matches e against pat, where each of holes in pat binds any
// expression; it returns the bindings.
func rpMatch(pat, e ast.Expr, holes []string) (map[string]ast.Expr, bool) {
	bind := map[string]ast.Expr{}
	var match func(a, b ast.Expr) bool
	match = func(a, b ast.Expr) bool {
		if id, ok := a.(*ast.Ident); ok && slices.Contains(holes, id.Name) {
			if prev, seen := bind[id.Name]; seen {
				return rpText(prev) == rpText(b)
			}
			bind[id.Name] = b
			return true
		}
		switch x := a.(type) {
		case *ast.Ident:
			y, ok := b.(*ast.Ident)
			return ok && x.Name == y.Name
		case *ast.CallExpr:
			y, ok := b.(*ast.CallExpr)
			if !ok || len(x.Args) != len(y.Args) || !match(x.Fun, y.Fun) {
				return false
			}
			for i := range x.Args {
				if !match(x.Args[i], y.Args[i]) {
					return false
				}
			}
			return true
		default:
			unlisted(x, 0) // compared as written, so with no hole inside
		}
		return rpText(a) == rpText(b) && !usesAnyIdent(rpText(a), holes)
	}
	return bind, match(pat, e)
}

// rpBridge says why a getter's own ghost ensures is not checked: it is how
// the replay reads the ghost, so checking it would compare the getter with
// itself.
func rpBridge(conj, fn string, ghosts []rpGhost) string {
	for _, g := range ghosts {
		if g.getter == fn && strings.HasSuffix(conj, rpText(g.call)) {
			return "the replay reads " + rpText(g.call) + " through " + fn + " by this clause; checking it would compare " + fn + " with itself"
		}
	}
	return ""
}

func rpText(e ast.Expr) string { return (&ogenPkg{}).print(e) }
