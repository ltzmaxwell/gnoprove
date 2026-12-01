package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/constant"
	"go/parser"
	"go/printer"
	"go/token"
	"go/types"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/gnolang/gno/gno.land/pkg/sdk/vm"
)

// check evaluates a gnoprove -replay plan against the replay: each proved
// clause of a realm function, on every successful slice tx calling it, over
// the call's arguments, its caller, and the realm's getters read by the
// state probes before and after the tx.

const atomMark = "t56#"

var started = time.Now()

type plan struct {
	Certificate string `json:"certificate"`
	Proved      []string
	Funcs       []planFunc
	Getters     []planFunc
	Clauses     []planClause
	NotChecked  []struct{ Func, Kind, Text, Why string } `json:"notChecked"`
	GhostReads  []string                                 `json:"ghostReads"`
}

type planFunc struct {
	Name   string
	Params []planValue
	Result *planValue
}

type planValue struct{ Name, Kind, Type string }

type planClause struct {
	Func, Kind, Text, Expr string
	Olds                   []struct{ Name, Expr string }
	State                  bool
}

// instance is one clause on one realm call of one tx.
type instance struct {
	row, msg  int
	clause    int
	height    int64
	pre, post []string // getter reads, as Gno, from the probe before / after
	expr      ast.Expr // with arguments and caller as Go literals
	olds      map[string]ast.Expr
	isolated  bool // the probes see this call's own state
	bindings  string
}

func check(planPath, gnoroot, genesis, archive, realm, probe, nodeDir, gasMode string, from, to int64, allBal, mutate bool) error {
	data, err := os.ReadFile(planPath)
	if err != nil {
		return err
	}
	var pl plan
	if err := json.Unmarshal(data, &pl); err != nil {
		return err
	}
	fmt.Printf("certificate: %s proved: %s\n", pl.Certificate, strings.Join(pl.Proved, ", "))
	for _, g := range pl.GhostReads {
		fmt.Printf("ghost read: %s\n", g)
	}
	for _, c := range pl.Clauses {
		fmt.Printf("clause: %s %s %s\n", c.Func, c.Kind, c.Text)
	}
	for _, c := range pl.NotChecked {
		fmt.Printf("not checked: %s %s %s (%s)\n", c.Func, c.Kind, c.Text, c.Why)
	}
	funcs := map[string]planFunc{}
	for _, f := range pl.Funcs {
		funcs[f.Name] = f
	}
	getters := map[string]planFunc{}
	for _, g := range pl.Getters {
		getters[g.Name] = g
	}
	pkg := realm[strings.LastIndex(realm, "/")+1:]

	var insts []*instance
	atoms := func(i int, r row) (before, after []string) {
		if r.Result.Height < from || r.Result.Height > to || !r.Result.OK {
			return nil, nil
		}
		vmIdx, nvm := -1, 0
		for _, m := range r.Tx.Tx.Msgs {
			if m.Route() == "vm" {
				nvm++
			}
		}
		pre, post := map[string]bool{}, map[string]bool{}
		for j, m := range r.Tx.Tx.Msgs {
			if m.Route() == "vm" {
				vmIdx++
			}
			c, ok := m.(vm.MsgCall)
			if !ok || c.PkgPath != realm {
				continue
			}
			f, ok := funcs[c.Func]
			if !ok || len(c.Args) != len(f.Params) {
				continue
			}
			env, binds := map[string]ast.Expr{}, []string{"caller=" + c.Caller.String()}
			env["gnoproveCaller"] = gnoLit(planValue{Kind: "string", Type: "address"}, c.Caller.String())
			for k, q := range f.Params {
				env[q.Name] = gnoLit(q, c.Args[k])
				binds = append(binds, q.Name+"="+clip(c.Args[k]))
			}
			for ci, cl := range pl.Clauses {
				if cl.Func != c.Func {
					continue
				}
				in := &instance{row: i, msg: j, clause: ci, height: r.Result.Height, olds: map[string]ast.Expr{},
					bindings: strings.Join(binds, " ")}
				read := func(into *[]string, seen map[string]bool) func(call *ast.CallExpr) ast.Expr {
					return func(call *ast.CallExpr) ast.Expr {
						a := gnoText(call)
						*into = append(*into, a)
						seen[a] = true
						return nil
					}
				}
				for _, o := range cl.Olds {
					in.olds[o.Name] = subst(mustParse(o.Expr), env, read(&in.pre, pre), pkg)
				}
				e := mustParse(cl.Expr)
				if cl.Kind == "requires" {
					in.expr = subst(e, env, read(&in.pre, pre), pkg)
				} else {
					in.expr = subst(e, env, read(&in.post, post), pkg)
				}
				first, last := vmIdx == 0, vmIdx == nvm-1
				in.isolated = (len(in.pre) == 0 || first) && (len(in.post) == 0 || last)
				insts = append(insts, in)
			}
		}
		return sortedKeys(pre), sortedKeys(post)
	}

	report := func(rows []row, outs []outcome) error {
		if mutate {
			if err := mutateFirst(pl.Clauses, insts, rows, outs); err != nil {
				return err
			}
		}
		return evaluate(pl, insts, rows, outs, getters, pkg, from, to)
	}
	return runWith(gnoroot, genesis, archive, realm, probe, nodeDir, gasMode, from, to, allBal, hooks{atoms: atoms, report: report})
}

func sortedKeys(m map[string]bool) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	// deterministic order: the probe prints them by index
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j] < out[j-1]; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

// runnable says whether an instance counts: its tx succeeded here and on
// mainnet, and the probes ran.
func runnable(in *instance, outs []outcome, rows []row) bool {
	o := outs[in.row]
	return o.done && o.ok && rows[in.row].Result.OK
}

func evaluate(pl plan, insts []*instance, rows []row, outs []outcome, getters map[string]planFunc, pkg string, from, to int64) error {
	type tally struct{ ok, notIsolated int }
	per := make([]tally, len(pl.Clauses))
	txs := map[int]bool{}
	first, bad := "", 0
	for _, in := range insts {
		if !runnable(in, outs, rows) {
			continue
		}
		if !in.isolated {
			per[in.clause].notIsolated++
			continue
		}
		pre, post := atomValues(outs[in.row].beforeRaw), atomValues(outs[in.row].afterRaw)
		vals := map[string]string{}
		var missing string
		lookup := func(state map[string]string) func(call *ast.CallExpr) ast.Expr {
			return func(call *ast.CallExpr) ast.Expr {
				a := gnoText(call)
				v, ok := state[a]
				if !ok && missing == "" {
					missing = a
				}
				vals[a] = v
				g := getters[call.Fun.(*ast.SelectorExpr).Sel.Name]
				return goLit(g.Result.Kind, v)
			}
		}
		c := pl.Clauses[in.clause]
		env := map[string]ast.Expr{}
		for name, o := range in.olds {
			env[name] = subst(o, nil, lookup(pre), "")
		}
		e := subst(in.expr, env, nil, "")
		if c.Kind == "requires" {
			e = subst(e, nil, lookup(pre), "")
		} else {
			e = subst(e, nil, lookup(post), "")
		}
		if missing != "" {
			return fmt.Errorf("height %d: the probe did not print %s (before: %q, after: %q)", in.height, missing, outs[in.row].before, outs[in.row].after)
		}
		e = goForm(e)
		v, err := evalBool(e)
		if err != nil {
			return fmt.Errorf("height %d: %s %s %s: %v", in.height, c.Func, c.Kind, c.Text, err)
		}
		per[in.clause].ok++
		txs[in.row] = true
		if !v {
			bad++
			if first == "" {
				var vs []string
				for k, x := range vals {
					vs = append(vs, k+"="+x)
				}
				for name, o := range env {
					vs = append(vs, name+"="+gnoText(o))
				}
				first = fmt.Sprintf("disagreement at height %d: %s %s %s: %s %s", in.height, c.Func, c.Kind, c.Text,
					in.bindings, strings.Join(sortedKeys(setOf(vs)), " "))
			}
		}
	}
	n := 0
	for i, c := range pl.Clauses {
		t := per[i]
		if t.ok > 0 {
			n++
		}
		fmt.Printf("evaluated: %s %s %s: on %d calls; %d calls not isolated (another VM msg of the tx sits between the probe and the call)\n",
			c.Func, c.Kind, c.Text, t.ok, t.notIsolated)
	}
	fmt.Printf("checked: %d clauses over %d txs\n", n, len(txs))
	if first != "" {
		fmt.Println(first)
	} else {
		fmt.Printf("no disagreement over %d txs\n", len(txs))
	}
	drift, ran, ex := gasDrift(rows, outs, from, to)
	if ex != "" {
		fmt.Println("first gas drift: " + ex)
	}
	fmt.Printf("seconds: %d\n", int(time.Since(started).Seconds()))
	fmt.Printf("disagreements: %d\n", bad)
	fmt.Printf("gas drift: %d of %d txs\n", drift, ran)
	return nil
}

// gasDrift counts the slice txs whose local gas differs from mainnet's: a
// count, not a failure, while the VM's gas is being recalibrated.
func gasDrift(rows []row, outs []outcome, from, to int64) (drift, ran int, first string) {
	for i, r := range rows {
		if h := r.Result.Height; h < from || h > to || !outs[i].done {
			continue
		}
		ran++
		if outs[i].gas != r.Result.Gas {
			if drift == 0 {
				first = fmt.Sprintf("height %d local %d mainnet %d", r.Result.Height, outs[i].gas, r.Result.Gas)
			}
			drift++
		}
	}
	return drift, ran, first
}

// clip quotes a tx argument for a disagreement line, cut at 40 bytes.
func clip(s string) string {
	if len(s) > 40 {
		return strconv.Quote(s[:40]) + "..."
	}
	return strconv.Quote(s)
}

func setOf(xs []string) map[string]bool {
	m := map[string]bool{}
	for _, x := range xs {
		m[x] = true
	}
	return m
}

// goForm drops address(...) around a string literal: the evaluator is Go,
// where an address is the string it is.
func goForm(e ast.Expr) ast.Expr {
	var walk func(ast.Expr) ast.Expr
	walk = func(e ast.Expr) ast.Expr {
		switch x := e.(type) {
		case *ast.ParenExpr:
			return &ast.ParenExpr{X: walk(x.X)}
		case *ast.UnaryExpr:
			return &ast.UnaryExpr{Op: x.Op, X: walk(x.X)}
		case *ast.BinaryExpr:
			return &ast.BinaryExpr{Op: x.Op, X: walk(x.X), Y: walk(x.Y)}
		case *ast.CallExpr:
			if id, ok := x.Fun.(*ast.Ident); ok && id.Name == "address" && len(x.Args) == 1 {
				return walk(x.Args[0])
			}
			c := &ast.CallExpr{Fun: x.Fun}
			for _, a := range x.Args {
				c.Args = append(c.Args, walk(a))
			}
			return c
		}
		return e
	}
	return walk(e)
}

// atomValues reads the probe's `t56#<atom> = value` lines, keyed by atom.
func atomValues(raw string) map[string]string {
	out := map[string]string{}
	for _, l := range strings.Split(raw, "\n") {
		if !strings.HasPrefix(l, atomMark) {
			continue
		}
		k, v, _ := strings.Cut(strings.TrimPrefix(l, atomMark), " = ")
		out[k] = v
	}
	return out
}

func mustParse(s string) ast.Expr {
	e, err := parser.ParseExpr(s)
	if err != nil {
		panic(fmt.Sprintf("plan expression %q: %v", s, err))
	}
	return e
}

// subst rewrites e: identifiers in env are replaced; a call to a bare
// identifier is a getter, qualified with pkg (when pkg != "") and handed
// to getter (when non-nil) after its arguments are rewritten.
func subst(e ast.Expr, env map[string]ast.Expr, getter func(*ast.CallExpr) ast.Expr, pkg string) ast.Expr {
	var walk func(ast.Expr) ast.Expr
	walk = func(e ast.Expr) ast.Expr {
		switch x := e.(type) {
		case *ast.Ident:
			if v, ok := env[x.Name]; ok {
				return v
			}
			return x
		case *ast.ParenExpr:
			return &ast.ParenExpr{X: walk(x.X)}
		case *ast.UnaryExpr:
			return &ast.UnaryExpr{Op: x.Op, X: walk(x.X)}
		case *ast.BinaryExpr:
			return &ast.BinaryExpr{Op: x.Op, X: walk(x.X), Y: walk(x.Y)}
		case *ast.CallExpr:
			c := &ast.CallExpr{Fun: x.Fun}
			for _, a := range x.Args {
				c.Args = append(c.Args, walk(a))
			}
			if id, ok := x.Fun.(*ast.Ident); ok && pkg != "" && isUpper(id.Name) {
				c.Fun = &ast.SelectorExpr{X: ast.NewIdent(pkg), Sel: ast.NewIdent(id.Name)}
			}
			if _, ok := c.Fun.(*ast.SelectorExpr); ok && getter != nil {
				if r := getter(c); r != nil {
					return r
				}
			}
			return c
		}
		return e
	}
	return walk(e)
}

func isUpper(s string) bool { return s != "" && s[0] >= 'A' && s[0] <= 'Z' }

func gnoText(e ast.Expr) string {
	var b bytes.Buffer
	_ = printer.Fprint(&b, token.NewFileSet(), e)
	return b.String()
}

// gnoLit is the Gno literal of a tx argument: int64(5), address("g1...").
func gnoLit(q planValue, arg string) ast.Expr {
	return &ast.CallExpr{Fun: ast.NewIdent(q.Type), Args: []ast.Expr{goLit(q.Kind, arg)}}
}

// goLit is the untyped Go constant the evaluator folds: an address is a string.
func goLit(kind, v string) ast.Expr {
	switch kind {
	case "int":
		if _, err := strconv.ParseInt(v, 10, 64); err != nil {
			return &ast.BasicLit{Kind: token.STRING, Value: strconv.Quote("not an int: " + v)}
		}
		return &ast.BasicLit{Kind: token.INT, Value: v}
	case "bool":
		return ast.NewIdent(v)
	}
	return &ast.BasicLit{Kind: token.STRING, Value: strconv.Quote(v)}
}

// evalBool folds a closed expression of literals with go/types.
func evalBool(e ast.Expr) (bool, error) {
	src := gnoText(e)
	tv, err := types.Eval(token.NewFileSet(), types.NewPackage("replay", "replay"), token.NoPos, src)
	if err != nil {
		return false, fmt.Errorf("%s: %v", src, err)
	}
	if tv.Value == nil || tv.Value.Kind() != constant.Bool {
		return false, fmt.Errorf("%s: not a constant bool", src)
	}
	return constant.BoolVal(tv.Value), nil
}

// mutateFirst flips the first comparison of the first clause some
// counted instance evaluates: the checker's own negative.
func mutateFirst(clauses []planClause, insts []*instance, rows []row, outs []outcome) error {
	for ci, c := range clauses {
		var hit []*instance
		for _, in := range insts {
			if in.clause == ci && in.isolated && runnable(in, outs, rows) {
				hit = append(hit, in)
			}
		}
		if len(hit) == 0 {
			continue
		}
		e := mustParse(c.Expr)
		if !flipFirst(e) {
			continue
		}
		fmt.Printf("mutated: %s %s %s -> %s\n", c.Func, c.Kind, c.Expr, gnoText(e))
		clauses[ci].Text += " [mutated: " + gnoText(e) + "]"
		for _, in := range hit {
			flipFirst(in.expr)
		}
		for _, in := range insts {
			if in.clause == ci && !(in.isolated && runnable(in, outs, rows)) {
				flipFirst(in.expr)
			}
		}
		return nil
	}
	return fmt.Errorf("-mutate: no evaluated clause has a comparison to flip")
}

var flips = map[token.Token]token.Token{
	token.GEQ: token.LSS, token.LSS: token.GEQ, token.GTR: token.LEQ, token.LEQ: token.GTR,
	token.EQL: token.NEQ, token.NEQ: token.EQL,
}

func flipFirst(e ast.Expr) bool {
	done := false
	ast.Inspect(e, func(n ast.Node) bool {
		if done {
			return false
		}
		if b, ok := n.(*ast.BinaryExpr); ok {
			if f, ok := flips[b.Op]; ok {
				b.Op = f
				done = true
				return false
			}
		}
		return true
	})
	return done
}
