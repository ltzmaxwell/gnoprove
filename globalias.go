package main

import (
	"fmt"
	"go/types"
	"math/big"
	"regexp"
	"slices"
	"strings"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
)

// An entry's requires is assumed, and the model never learns which pointer
// globals the program made equal (`var gb = (*B)(ga)`), so two grants over
// them would let Viper conclude ga != gb from nothing (A172).

var globRootRe = regexp.MustCompile(`(?:globals\(\)\.glob_([A-Za-z0-9_]+)|glob_([A-Za-z0-9_]+)\(\))`)

// globalGrant is one permission atom of a clause whose receiver is
// rooted at a package-level variable.
type globalGrant struct {
	key, recv, root string
	deep, opaque    bool
	amt             *big.Rat // the share granted; nil when not a constant
	param           bool     // rooted at a formal of the entry, not a global
	auto            bool     // a grant the type gives (*T for non-struct T), not the author
	vkey            string   // the Viper field, keyed by its owner's shape
	rec             string   // the recursive predicate instance this grant unfolds from
	cond            bool     // under a guard the caller picks: it still earns a premise
	guard           string   // the guarded clause, read for a stated `a != b`
	quant           bool     // receiver references a forall-bound variable (e.g. ownsAll)
	slot            bool     // with quant: one slice's own cells, one for each index
}

// refuseAliasedGlobalGrants refuses an entry whose requires holds two grants
// on the same field or predicate through receivers rooted at package
// variables that the package does not keep distinct.
func (t *translator) refuseAliasedGlobalGrants(fd *gnolang.FuncDecl, clauses, auto []string, params map[string]bool) {
	if !t.isEntryDecl(fd) {
		return
	}
	t.grantParams, t.grantRecHit = params, nil
	defer func() { t.grantParams = nil }()
	var gs []globalGrant
	for k, c := range append(append([]string(nil), clauses...), auto...) {
		r, ok := strings.CutPrefix(strings.TrimSpace(c), "requires ")
		if !ok {
			continue
		}
		for _, conj := range splitClauseAt(r, "&&") {
			if conditionalTop(r) {
				conj = r // || binds looser than &&: the whole clause is one guarded grant
			}
			in := strings.TrimSpace(conj)
			for len(in) > 1 && in[0] == '(' && parenClose(in, 0) == len(in)-1 {
				in = strings.TrimSpace(in[1 : len(in)-1])
			}
			cond := conditionalTop(in)
			for _, g := range t.globalGrants(conj, 0, big.NewRat(1, 1)) {
				g.auto, g.cond = k >= len(clauses), cond
				if cond {
					g.guard = in
				}
				gs = append(gs, g)
			}
			if conditionalTop(r) {
				break
			}
		}
	}
	if t.overGranted(fd, gs) {
		return
	}
	var autoGlobal [][2]globalGrant
	for i := range gs {
		for j := range gs {
			a, b := gs[i], gs[j]
			if j <= i || a.param && b.param || !sameKey(a.key, b.key) {
				continue
			}
			if a.param || b.param {
				p, g := a, b
				if b.param {
					p, g = b, a
				}
				if p.auto {
					// the type's own grant: printed as a premise, not refused (T302)
					autoGlobal = append(autoGlobal, [2]globalGrant{p, g})
					continue
				}
				if (!g.deep || g.ownSlots()) && t.confinedGlobal(g.root) {
					// an unexported, read-only fresh slice of basic values (or direct
					// non-deep value struct) that never leaves the package cannot alias
					// any parameter or its backing array
					continue
				}
				// a caller of an entry can hand it the object a global holds
				t.errorf(fd.GetSpan(), "requires over %s and %s is unsupported: a caller may pass the object %s holds, "+
					"and the contract would then hold no state (grant the global's state or the parameter's, not both)",
					p.root, g.root, g.root)
				return
			}
			if a.recv == b.recv && !a.opaque && !b.opaque || t.distinctGlobals(a, b) {
				continue
			}
			t.errorf(fd.GetSpan(), "requires over %s and %s is unsupported: the package may make them the same object, "+
				"and the contract would then hold no state (store only &T{...} or new(T) in pointer globals it grants together)",
				a.root, b.root)
			return
		}
	}
	t.paramAliasPremises(fd, gs, autoGlobal)
}

var ownSlotsRe = regexp.MustCompile(`^aloc\(\(*(?:globals\(\)\.glob_\w+|glob_\w+\(\))\)*\.slice_arr, `)

// ownSlots: the grant is on slots of the slice a package variable holds.
func (g globalGrant) ownSlots() bool { return ownSlotsRe.MatchString(g.recv) }

// sameKey: ".?" is a struct field of an owner not yet known and matches any
// field; "*" is an opaque predicate's footprint and matches anything.
func sameKey(a, b string) bool {
	return a == b || a == "*" || b == "*" || a == ".?" && strings.HasPrefix(b, ".") || b == ".?" && strings.HasPrefix(a, ".")
}

func (t *translator) distinctGlobals(a, b globalGrant) bool {
	if a.deep || b.deep || a.root == b.root {
		return false
	}
	return t.unaliasedGlobal(a.root) && t.unaliasedGlobal(b.root)
}

// unaliasedGlobal: a value global is its own object; a pointer, map, slice
// or interface global only ever holds fresh objects and is never addressed.
func (t *translator) unaliasedGlobal(name string) bool {
	if t.ti == nil || t.ti.pkg == nil {
		return false
	}
	v, ok := t.ti.pkg.Scope().Lookup(name).(*types.Var)
	if !ok {
		return false
	}
	switch v.Type().Underlying().(type) {
	case *types.Pointer, *types.Map, *types.Slice, *types.Interface, *types.Chan, *types.Signature:
		return !v.Exported() && !t.globalShare[name]
	}
	return true
}

// confinedGlobal reports whether name is an unexported, read-only package-level
// slice/map/pointer initialized to a fresh literal that never escapes the
// package (never returned, stored, addressed, captured, or passed to any
// external/exported/dynamic call). No external caller can pass such an object
// as an argument to an entry function.
func (t *translator) confinedGlobal(name string) bool {
	if name == "" || t.ti == nil || t.ti.pkg == nil || len(t.pkgFiles) == 0 {
		return false
	}
	// Must be unexported.
	if name[0] >= 'A' && name[0] <= 'Z' {
		return false
	}
	v, ok := t.ti.pkg.Scope().Lookup(name).(*types.Var)
	if !ok {
		return false
	}
	// An unexported value struct that is never addressed and has no pointer
	// methods lives in its own package-frame slot: no pointer to it can ever
	// exist or alias an entry parameter.
	if _, isStruct := v.Type().Underlying().(*types.Struct); isStruct && !t.globalAddressed[name] && !hasPointerMethods(v.Type()) {
		addrTaken := false
		for _, fn := range t.pkgFiles {
			gnolang.Transcribe(fn, func(ns []gnolang.Node, _ gnolang.TransField, _ int, cur gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
				if stage != gnolang.TRANS_ENTER || addrTaken {
					return cur, gnolang.TRANS_CONTINUE
				}
				ref, ok := cur.(*gnolang.RefExpr)
				if !ok {
					return cur, gnolang.TRANS_CONTINUE
				}
				e := ref.X
				for e != nil {
					switch x := e.(type) {
					case *gnolang.SelectorExpr:
						e = x.X
					case *gnolang.IndexExpr:
						e = x.X
					case *gnolang.NameExpr:
						if string(x.Name) == name && t.ti.isGlobal(x.GetSpan()) {
							addrTaken = true
						}
						e = nil
					default:
						e = nil
					}
				}
				return cur, gnolang.TRANS_CONTINUE
			})
		}
		if !addrTaken {
			return true
		}
	}
	if _, written := t.globals[name]; written {
		return false
	}
	sl, isSlice := v.Type().Underlying().(*types.Slice)
	if !isSlice {
		return false
	}
	if _, basicElem := sl.Elem().Underlying().(*types.Basic); !basicElem {
		return false
	}
	// Verify initializer is a fresh slice literal (no aliasing with other globals).
	freshInit := false
	for _, fn := range t.pkgFiles {
		for _, d := range fn.Decls {
			vd, ok := d.(*gnolang.ValueDecl)
			if !ok || len(vd.Values) != len(vd.NameExprs) {
				continue
			}
			for i, ne := range vd.NameExprs {
				if string(ne.Name) == name {
					if cl, ok := vd.Values[i].(*gnolang.CompositeLitExpr); ok && cl != nil {
						freshInit = true
					}
				}
			}
		}
	}
	if !freshInit {
		return false
	}
	// Every reference to name across all package files must be strictly confined:
	// only read via index/len/cap/range or passed directly to an unexported
	// same-package function whose parameter itself only reads via index/len/cap/range.
	escaped := false
	for _, fn := range t.pkgFiles {
		gnolang.Transcribe(fn, func(ns []gnolang.Node, _ gnolang.TransField, _ int, cur gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
			if stage != gnolang.TRANS_ENTER || escaped {
				return cur, gnolang.TRANS_CONTINUE
			}
			ne, ok := cur.(*gnolang.NameExpr)
			if !ok || string(ne.Name) != name {
				return cur, gnolang.TRANS_CONTINUE
			}
			if !t.ti.isGlobal(ne.GetSpan()) {
				return cur, gnolang.TRANS_CONTINUE
			}
			if len(ns) == 0 {
				escaped = true
				return cur, gnolang.TRANS_CONTINUE
			}
			parent := ns[len(ns)-1]
			switch p := parent.(type) {
			case *gnolang.ValueDecl:
				// Declaration LHS only; RHS would copy the slice header.
				isLHS := false
				for i := range p.NameExprs {
					if p.NameExprs[i].GetSpan() == ne.GetSpan() {
						isLHS = true
						break
					}
				}
				if !isLHS {
					escaped = true
				}
			case *gnolang.IndexExpr:
				if p.X != ne {
					escaped = true
				}
			case *gnolang.RangeStmt:
				if p.X != ne {
					escaped = true
				}
			case *gnolang.CallExpr:
				if fnExpr, ok := p.Func.(*gnolang.NameExpr); ok {
					fnName := string(fnExpr.Name)
					if t.ti.isBuiltin(fnExpr.GetSpan()) && (fnName == "len" || fnName == "cap") {
						return cur, gnolang.TRANS_CONTINUE
					}
					// Direct call to an unexported same-package function whose
					// parameter does not escape.
					if fnName != "" && !(fnName[0] >= 'A' && fnName[0] <= 'Z') {
						argIdx := -1
						for idx, a := range p.Args {
							if a.GetSpan() == ne.GetSpan() {
								argIdx = idx
								break
							}
						}
						if argIdx >= 0 && t.paramReadOnlyConfined(fnName, argIdx) {
							return cur, gnolang.TRANS_CONTINUE
						}
					}
				}
				escaped = true
			default:
				escaped = true
			}
			return cur, gnolang.TRANS_CONTINUE
		})
	}
	return !escaped
}

// paramReadOnlyConfined reports whether same-package function fnName exists
// and only ever uses its argIdx-th parameter in len/cap/index/range (never
// returning, storing, slicing, addressing, or passing it elsewhere).
func (t *translator) paramReadOnlyConfined(fnName string, argIdx int) bool {
	for _, fn := range t.pkgFiles {
		for _, d := range fn.Decls {
			fd, ok := d.(*gnolang.FuncDecl)
			if !ok || fd.IsMethod || string(fd.Name) != fnName {
				continue
			}
			if argIdx < 0 || argIdx >= len(fd.Type.Params) {
				return false
			}
			pname := string(fd.Type.Params[argIdx].Name)
			if pname == "" || pname == "_" {
				return true
			}
			escaped := false
			for _, st := range fd.Body {
				gnolang.Transcribe(st, func(ns []gnolang.Node, _ gnolang.TransField, _ int, cur gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
					if stage != gnolang.TRANS_ENTER || escaped {
						return cur, gnolang.TRANS_CONTINUE
					}
					ne, ok := cur.(*gnolang.NameExpr)
					if !ok || string(ne.Name) != pname {
						return cur, gnolang.TRANS_CONTINUE
					}
					if len(ns) == 0 {
						escaped = true
						return cur, gnolang.TRANS_CONTINUE
					}
					switch p := ns[len(ns)-1].(type) {
					case *gnolang.IndexExpr:
						if p.X != ne {
							escaped = true
						}
					case *gnolang.RangeStmt:
						if p.X != ne {
							escaped = true
						}
					case *gnolang.CallExpr:
						if fe, ok := p.Func.(*gnolang.NameExpr); ok && t.ti.isBuiltin(fe.GetSpan()) && (fe.Name == "len" || fe.Name == "cap") {
							return cur, gnolang.TRANS_CONTINUE
						}
						escaped = true
					default:
						escaped = true
					}
					return cur, gnolang.TRANS_CONTINUE
				})
			}
			return !escaped
		}
	}
	return false
}

// globalGrants lists acc(R.f ...) and P(R ...) atoms of a Viper clause
// whose receiver R starts at a package variable; scale is the share of the
// predicate whose body this is (nil when not a constant).
func (t *translator) globalGrants(clause string, depth int, scale *big.Rat) []globalGrant {
	var out []globalGrant
	clause = inlineLets(clause)
	var qvars map[string]bool
	if ms := forallVarRe.FindAllStringSubmatch(clause, -1); len(ms) > 0 {
		qvars = map[string]bool{}
		for _, m := range ms {
			qvars[m[1]] = true
		}
	}
	usesQuantVar := func(s string) bool {
		if len(qvars) == 0 {
			return false
		}
		for _, w := range identRe.FindAllStringIndex(s, -1) {
			if (w[0] == 0 || s[w[0]-1] != '.') && qvars[s[w[0]:w[1]]] {
				return true
			}
		}
		return false
	}
	for i := 0; i < len(clause); i++ {
		// `unfolding P(x) in e` opens an already-held predicate to read e; it
		// does not grant a second share of P(x).
		if strings.HasPrefix(clause[i:], "unfolding ") && (i == 0 || !isIdentByte(clause[i-1])) {
			j := i + len("unfolding ")
			par := 0
			for j < len(clause) {
				switch clause[j] {
				case '(':
					par++
				case ')':
					par--
				}
				if par == 0 && strings.HasPrefix(clause[j:], " in ") {
					i = j + len(" in ") - 1
					break
				}
				j++
			}
			continue
		}
		c := clause[i]
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_') || (i > 0 && isIdentByte(clause[i-1])) {
			continue
		}
		m := callHeadRe.FindStringSubmatch(clause[i:])
		if m == nil {
			continue
		}
		open := i + len(m[0]) - 1
		end := parenClose(clause, open)
		if end < 0 {
			continue
		}
		arg := strings.TrimSpace(splitClauseAt(clause[open+1:end], ",")[0])
		var g globalGrant
		as := splitClauseAt(clause[open+1:end], ",")
		if h := callHeadRe.FindStringSubmatch(arg); m[1] == "acc" && h != nil && t.preds[h[1]] {
			// acc(P(x), q): P's body at q times its own shares
			pe := parenClose(arg, len(h[0])-1)
			if pe < 0 {
				continue
			}
			g.quant = usesQuantVar(arg[len(h[0]):pe])
			out = append(out, t.predFootprint(h[1], arg[len(h[0]):pe], g, depth, mulShare(scale, grantAmount(as)))...)
			i = end
			continue
		}
		if m[1] != "acc" {
			if t.preds[m[1]] {
				g.quant = usesQuantVar(clause[open+1:end])
				out = append(out, t.predFootprint(m[1], clause[open+1:end], g, depth, scale)...)
				i = end
			}
			continue
		}
		dot := strings.LastIndexByte(arg, '.')
		if dot < 0 {
			continue
		}
		g.amt = mulShare(scale, grantAmount(as))
		g.recv, g.key, g.vkey = arg[:dot], t.grantField(arg[dot+1:]), t.viperFieldKey(arg[dot+1:])
		g.quant = usesQuantVar(g.recv)
		if in, ok := strings.CutPrefix(g.recv, "aloc("); ok && parenClose(g.recv, 4) == len(g.recv)-1 {
			g.slot = !usesQuantVar(splitClauseAt(in, ",")[0])
		}
		if g.recv != "globals()" { // the variables themselves: no object of anyone
			t.rootGrant(&g)
			out = append(out, g)
		}
	}
	return out
}

// inlineLets reads `let x == (E) in B` as B with E for x, so that a grant
// through x shows what it is rooted at.
func inlineLets(clause string) string {
	for from := 0; ; {
		m := letHeadRe.FindStringSubmatchIndex(clause[from:])
		if m == nil {
			return clause
		}
		at, name, open := from+m[0], clause[from+m[2]:from+m[3]], from+m[1]-1
		end := parenClose(clause, open)
		if end < 0 || !strings.HasPrefix(clause[end+1:], " in ") {
			from += m[1]
			continue
		}
		val, rest := stripParens(clause[open:end+1]), clause[end+1+len(" in "):]
		if len(splitClauseAt(val, " ")) > 1 { // an operator: q.f is about all of it
			val = "(" + val + ")"
		}
		re := regexp.MustCompile(`\b` + name + `\b`)
		clause = clause[:at] + re.ReplaceAllLiteralString(rest, val)
		from = at
	}
}

var letHeadRe = regexp.MustCompile(`\blet ([A-Za-z_]\w*) == \(`)

// getterGrant: g is on what a pure function returns, some object of the package.
func (t *translator) getterGrant(g *globalGrant) bool {
	if !slices.ContainsFunc(callRe.FindAllStringSubmatch(g.recv, -1), func(m []string) bool { return m[1] != "globals" && m[1] != "aloc" && m[1] != "domain" }) {
		return false
	}
	g.root, g.deep = t.grantRecvText(g.recv), true
	return true
}

// rootGrant fills g's root from its receiver, false when no global is in it.
func (t *translator) rootGrant(g *globalGrant) {
	rm := globRootRe.FindStringSubmatchIndex(g.recv)
	for rm != nil && rm[0] > 0 && isIdentByte(g.recv[rm[0]-1]) {
		next := globRootRe.FindStringSubmatchIndex(g.recv[rm[1]:])
		if next == nil {
			if !t.getterGrant(g) {
				anyGrant(g)
			}
			return
		}
		for k := range next {
			if next[k] >= 0 {
				next[k] += rm[1]
			}
		}
		rm = next
	}
	if rm == nil {
		if !t.paramGrant(g) && !t.getterGrant(g) {
			anyGrant(g)
		}
		return
	}
	if rm[2] >= 0 {
		g.root = g.recv[rm[2]:rm[3]]
	} else {
		g.root = g.recv[rm[4]:rm[5]]
	}
	// a receiver that only starts at a global (aloc(glob_s()..), .f.g) is deep
	g.deep = rm[0] != 0 || rm[1] != len(g.recv)
	if rm[0] == 0 && g.deep && strings.HasPrefix(g.recv[rm[1]:], ".") && t.globalCell[g.root] != "" &&
		g.recv[rm[1]+1:] == t.globalCell[g.root] {
		g.deep = false
	}
}

// anyGrant roots a grant whose place nothing names (forall p *T :: owns(p.f)).
func anyGrant(g *globalGrant) { g.root, g.param, g.deep = g.recv, true, true }

// predFootprint is P(args) as the direct grants its body makes, every formal
// bound. A bodiless P is a resource keyed by its name on each global argument
// (Viper bounds no predicate's amount); a body it cannot expand matches anything.
func (t *translator) predFootprint(p, args string, g globalGrant, depth int, scale *big.Rat) []globalGrant {
	var as []string
	for _, a := range splitClauseAt(args, ",") {
		as = append(as, strings.TrimSpace(a))
	}
	pa, ok := t.predAcc[p]
	bodiless := !ok || pa.body == "" // notePreds keeps no entry for a bodiless predicate
	selfRec := 0
	for _, q := range t.grantPreds {
		if q == p {
			selfRec++
		}
	}
	if bodiless || len(pa.formals) != len(as) || strings.Contains(pa.body, "forall") || depth > 8 || selfRec >= 2 {
		var out []globalGrant
		if len(as) == 0 && !bodiless {
			g.recv, g.key, g.vkey, g.opaque, g.amt = p+"()", "*", "*", true, scale
			anyGrant(&g)
			return []globalGrant{g}
		}
		for _, a := range as {
			h := g
			h.recv, h.key = a, p+"()"
			if !bodiless {
				h.key, h.opaque, h.amt = "*", true, scale
			}
			h.vkey = h.key
			t.rootGrant(&h)
			h.deep = h.deep || h.opaque
			out = append(out, h)
		}
		return out
	}
	first := true
	for _, q := range t.grantPreds {
		if q == p {
			if t.grantRecHit == nil {
				t.grantRecHit = map[string]bool{}
			}
			t.grantRecHit[p], first = true, false
		}
	}
	t.grantPreds = append(t.grantPreds, p)
	defer func() { t.grantPreds = t.grantPreds[:len(t.grantPreds)-1] }()
	sub := map[string]string{}
	var names []string
	for k, f := range pa.formals {
		sub[f] = as[k]
		names = append(names, regexp.QuoteMeta(f))
	}
	re := regexp.MustCompile(`\b(?:` + strings.Join(names, "|") + `)\b`)
	body := re.ReplaceAllStringFunc(pa.body, func(f string) string { return sub[f] })
	out := t.globalGrants(body, depth+1, scale)
	if g.quant {
		for k := range out {
			out[k].quant = true
		}
	}
	if first && t.grantRecHit[p] {
		// grants one recursive instance unfolds to: their separation is the
		// predicate's own (no cycle), printed once by paramAliasPremises
		for k := range out {
			out[k].rec = p + "(" + strings.Join(as, ", ") + ")"
		}
	}
	return out
}

// grantField is a heap field's Go name, since same-shape structs later share
// fields (T298); ".?" for a field of an owner not yet known, matching any.
func (t *translator) grantField(f string) string {
	for owner, sf := range t.fieldShapes {
		for _, d := range sf.decls {
			if name, _, _ := strings.Cut(d, ":"); owner+"_"+name == f {
				return "." + name
			}
		}
	}
	for _, p := range []string{"glob_", "slice_", "elem_", "ptr_", "map_", "str_"} {
		if strings.HasPrefix(f, p) {
			return "." + f
		}
	}
	return ".?"
}

func isIdentByte(c byte) bool {
	return c == '_' || c == '.' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// paramGrant roots g at an entry formal named anywhere in its receiver:
// (x == nilBox() ? null : x).f and aloc(s.slice_arr, i).elem_Ref alike.
func (t *translator) paramGrant(g *globalGrant) bool {
	for _, w := range identRe.FindAllStringIndex(g.recv, -1) {
		n := g.recv[w[0]:w[1]]
		if (w[0] == 0 || g.recv[w[0]-1] != '.') && t.grantParams[n] {
			g.root, g.param, g.deep = n, true, n != g.recv
			return true
		}
	}
	return false
}

var identRe = regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_]*`)

// grantAmount is acc's share: whole with no second argument, a constant
// fraction, or nil when it is not a constant (wildcard, a variable).
func mulShare(a, b *big.Rat) *big.Rat {
	if a == nil || b == nil {
		return nil
	}
	return new(big.Rat).Mul(a, b)
}

// wildShare stands for a wildcard: some share above 0, below any the author writes.
var wildShare = new(big.Rat).SetFrac(big.NewInt(1), new(big.Int).Lsh(big.NewInt(1), 64))

func grantAmount(args []string) *big.Rat {
	if len(args) == 1 || strings.TrimSpace(args[1]) == "write" {
		return big.NewRat(1, 1)
	}
	switch strings.TrimSpace(args[1]) {
	case "none":
		return new(big.Rat)
	case "wildcard":
		return wildShare // above 0, so beside a whole share it sums past whole
	}
	r, ok := new(big.Rat).SetString(strings.ReplaceAll(strings.TrimSpace(args[1]), " ", ""))
	if !ok || r.Sign() <= 0 {
		return nil
	}
	return r
}

// overGranted refuses a location whose shares, one grant or several, may sum
// past whole: no state satisfies that requires, so it would prove anything.
func (t *translator) overGranted(fd *gnolang.FuncDecl, gs []globalGrant) bool {
	type loc struct{ recv, key, root string }
	sum, n := map[loc]*big.Rat{}, map[loc]int{}
	var order []loc
	for _, g := range gs {
		if strings.HasSuffix(g.key, "()") {
			continue // a bodiless predicate's amount is unbounded
		}
		if g.opaque && (g.amt == nil || g.amt.Cmp(big.NewRat(1, 1)) > 0) {
			t.errorf(fd.GetSpan(), "requires grants %s at a share above whole or not a constant: its body may then hold no state", g.recv)
			return true
		}
		if g.opaque {
			continue
		}
		l := loc{g.recv, g.key, g.root}
		if n[l] == 0 {
			order = append(order, l)
			sum[l] = new(big.Rat)
		}
		n[l]++
		if g.amt == nil || sum[l] == nil {
			sum[l] = nil
		} else {
			sum[l].Add(sum[l], g.amt)
		}
	}
	for _, l := range order {
		if sum[l] == nil || sum[l].Cmp(big.NewRat(1, 1)) > 0 {
			t.errorf(fd.GetSpan(), "requires grants %s more than whole: no state satisfies it, so the contract would prove anything",
				l.root+l.key)
			return true
		}
	}
	return false
}

// viperFieldKey is a heap field as Viper sees it once same-shape owners
// share fields (T298): A.n and B.n meet only when A and B have one shape,
// regardless of whether one struct boxed the field into a cell.
func (t *translator) viperFieldKey(f string) string {
	for owner, sf := range t.fieldShapes {
		for _, d := range sf.decls {
			if name, _, _ := strings.Cut(d, ":"); owner+"_"+name == f {
				return sf.shape + "\x00" + name
			}
		}
	}
	return f
}

// paramAliasPremises prints the separation an entry's requires lets Viper
// assume: grants on one field through different parameter-rooted receivers
// whose shares sum past whole hold no state if the caller passes one object.
func (t *translator) paramAliasPremises(fd *gnolang.FuncDecl, gs []globalGrant, autoGlobal [][2]globalGrant) {
	who := gnoDisplayName(fd)
	for _, pg := range autoGlobal {
		t.noteApart(who, fmt.Sprintf("%s != %s assumed by %s (grants on %s sum above whole)",
			t.grantRecvText(pg[0].recv), t.grantRecvText(pg[1].recv), who, strings.TrimPrefix(pg[0].key, ".")))
	}
	var keys []string
	byKey := map[string][]globalGrant{}
	var opaque []globalGrant
	slots := map[string]bool{} // the names below that stand for a slot of a slice, or for all of them
	for i, g := range gs {
		switch {
		case !g.param:
			continue
		case g.quant && !g.slot:
			// Viper itself asks that one clause's places differ among each other.
			if besides := grantedBeside(gs, i); g.amt == nil || g.amt.Cmp(big.NewRat(1, 2)) > 0 || besides == nil || besides.Add(besides, g.amt).Cmp(big.NewRat(1, 1)) > 0 {
				t.noteApart(who, fmt.Sprintf("%s is no other object granted %s, assumed by %s (a grant for each)",
					t.grantRecvText(g.recv), strings.TrimPrefix(g.key, "."), who))
			}
			continue
		case g.opaque && g.rec != "":
			continue // a recursion cut off: its fields are the ones already unfolded
		case g.opaque:
			opaque = append(opaque, g)
		default:
			if byKey[g.vkey] == nil {
				keys = append(keys, g.vkey)
			}
			byKey[g.vkey] = append(byKey[g.vkey], g)
		}
	}
	if len(keys) == 0 && len(opaque) > 0 {
		keys = []string{"*"}
	}
	recs := map[string]bool{}
	for _, k := range keys {
		group := append(append([]globalGrant(nil), byKey[k]...), opaque...)
		field := "a predicate's footprint"
		recvOf := func(g globalGrant) string {
			if g.rec != "" {
				return t.grantRecvText(g.rec) // one instance: its unfoldings count once, at the largest share
			}
			if g.slot && g.quant {
				in, _ := strings.CutPrefix(g.recv, "aloc(")
				all := "the granted slots of " + t.grantRecvText(strings.TrimSuffix(splitClauseAt(in, ",")[0], ".slice_arr"))
				slots[all] = true
				return all
			}
			if strings.HasPrefix(g.recv, "aloc(") && strings.HasPrefix(g.key, ".elem_") {
				one := t.grantRecvText(g.recv + g.key)
				slots[one] = true
				return one
			}
			return t.grantRecvText(g.recv)
		}
		var recvs []string
		for _, g := range group {
			if !g.opaque {
				field = strings.TrimPrefix(g.key, ".")
			}
			r := recvOf(g)
			if g.rec != "" {
				recs[r] = true
			}
			if !slices.Contains(recvs, r) {
				recvs = append(recvs, r)
			}
		}
		shares := func(skip func(globalGrant) bool) map[string]*big.Rat {
			share := map[string]*big.Rat{}
			for _, g := range group {
				if skip != nil && skip(g) {
					continue
				}
				r := recvOf(g)
				old, ok := share[r]
				switch {
				case ok && old == nil || g.amt == nil:
					share[r] = nil
				case !ok:
					share[r] = new(big.Rat).Set(g.amt)
				case g.rec != "":
					if g.amt.Cmp(old) > 0 {
						share[r] = new(big.Rat).Set(g.amt)
					}
				default:
					old.Add(old, g.amt)
				}
			}
			return share
		}
		share := shares(nil)
		sum := new(big.Rat)
		for _, r := range recvs {
			if sum == nil || share[r] == nil {
				sum = nil
				continue
			}
			sum.Add(sum, share[r])
		}
		if len(recvs) < 2 || sum != nil && sum.Cmp(big.NewRat(1, 1)) <= 0 {
			continue
		}
		// each pair whose two shares alone pass whole gets its own premise
		for i, a := range recvs {
			for _, b := range recvs[i+1:] {
				if !overWhole(share, a, b) {
					continue
				}
				// A guard stating a != b holds nothing when the caller aliases them.
				if !overWhole(shares(func(g globalGrant) bool { return g.cond && statesDistinct(g.guard, a, b) }), a, b) {
					continue
				}
				if slots[a] || slots[b] {
					t.noteApart(who, fmt.Sprintf("%s and %s are different places, assumed by %s (grants on a slot sum above whole)", a, b, who))
				} else if !t.hasPremise("separation: "+a+" != "+b+" assumed by "+who+" (") &&
					!t.hasPremise("separation: "+b+" != "+a+" assumed by "+who+" (") {
					t.noteApart(who, fmt.Sprintf("%s != %s assumed by %s (grants on %s sum above whole)", a, b, who, field))
				}
			}
		}
		if n, some := fewestOver(share, recvs); n > 0 {
			are := fmt.Sprintf("no %d of %s are one object", n, strings.Join(some, ", "))
			if n == len(some) {
				are = strings.Join(some, ", ") + " not all one object"
			}
			t.noteApart(who, fmt.Sprintf("%s, assumed by %s (grants on %s sum above whole)", are, who, field))
		}
	}
	for _, r := range sortedKeys(recs) {
		t.noteApart(who, fmt.Sprintf("%s assumed to have no cycle and no shared node by %s (a recursive predicate's unfoldings are distinct)", r, who))
	}
}

// grantedBeside sums what the other grants of gs give on gs[i]'s field, nil
// when that is not a constant.
func grantedBeside(gs []globalGrant, i int) *big.Rat {
	sum := new(big.Rat)
	for j, g := range gs {
		if j == i || g.vkey != gs[i].vkey && !g.opaque {
			continue
		}
		if g.amt == nil {
			return nil
		}
		sum.Add(sum, g.amt)
	}
	return sum
}

// fewestOver is how few of recvs, no two of them over whole by themselves,
// pass whole together, and which can be among them; 0 when none do.
func fewestOver(share map[string]*big.Rat, recvs []string) (int, []string) {
	whole := big.NewRat(1, 1)
	by := slices.DeleteFunc(slices.Clone(recvs), func(r string) bool { return share[r] == nil })
	slices.SortStableFunc(by, func(a, b string) int { return share[b].Cmp(share[a]) })
	fewest, some := 0, map[string]bool{}
	for i, a := range by {
		sum, with := new(big.Rat).Set(share[a]), []string{a}
		n := 0
		for _, b := range by[i+1:] {
			if overWhole(share, a, b) {
				continue
			}
			sum.Add(sum, share[b])
			with = append(with, b)
			if n == 0 && sum.Cmp(whole) > 0 {
				n = len(with)
			}
		}
		if n == 0 {
			continue
		}
		if fewest == 0 || n < fewest {
			fewest = n
		}
		for _, r := range with {
			some[r] = true
		}
	}
	return fewest, slices.DeleteFunc(slices.Clone(recvs), func(r string) bool { return !some[r] })
}

// noteApart prints a separation premise of who, and keeps it for a call that
// checks nothing (refuseOwedUnnamed).
func (t *translator) noteApart(who, what string) {
	t.notePremise("separation: " + what)
	t.holdsApart(who, what)
}

func (t *translator) holdsApart(who, what string) {
	if t.apart == nil {
		t.apart = map[string]string{}
	}
	if t.apart[who] == "" {
		what, _, _ = strings.Cut(what, " assumed ")
		t.apart[who] = strings.TrimSuffix(what, ",")
	}
}

// overWhole: a and b's shares (absent is none) may sum past whole.
func overWhole(share map[string]*big.Rat, a, b string) bool {
	sa, oka := share[a]
	sb, okb := share[b]
	if !oka || !okb {
		return false
	}
	return sa == nil || sb == nil || new(big.Rat).Add(sa, sb).Cmp(big.NewRat(1, 1)) > 0
}

// statesDistinct: the clause is `G ==> ...` where G, parentheses stripped, is
// an and-chain with a conjunct exactly a != b (either order); nothing else counts.
func statesDistinct(clause, a, b string) bool {
	clause = stripParens(strings.TrimPrefix(strings.TrimSpace(clause), "requires "))
	k := indexTopLevel(clause, "==>")
	if k < 0 || indexTopLevel(clause, "<==>") >= 0 {
		return false
	}
	g := stripParens(clause[:k])
	if indexTopLevel(g, "||") >= 0 || indexTopLevel(g, "::") >= 0 {
		return false
	}
	want := []string{a + "!=" + b, b + "!=" + a}
	for _, c := range splitClauseAt(g, "&&") {
		if slices.Contains(want, strings.Join(strings.Fields(stripParens(c)), "")) {
			return true
		}
	}
	return false
}

func stripParens(s string) string {
	s = strings.TrimSpace(s)
	for len(s) > 1 && s[0] == '(' && parenClose(s, 0) == len(s)-1 {
		s = strings.TrimSpace(s[1 : len(s)-1])
	}
	return s
}

func (t *translator) hasPremise(prefix string) bool {
	for _, p := range t.premises {
		if strings.HasPrefix(p, prefix) {
			return true
		}
	}
	return false
}

// dropPremise removes T302's per-field premise where the older named one covers the pair.
func (t *translator) dropPremise(prefixes ...string) {
	kept := t.premises[:0]
	for _, p := range t.premises {
		if !strings.HasPrefix(p, prefixes[0]) && !strings.HasPrefix(p, prefixes[1]) {
			kept = append(kept, p)
		}
	}
	t.premises = kept
}

func (t *translator) notePremise(p string) {
	for _, q := range t.premises {
		if q == p {
			return
		}
	}
	t.premises = append(t.premises, p)
}

var (
	forallVarRe = regexp.MustCompile(`\bforall\s+([A-Za-z_]\w*)\s*:`)
	nilBoxRe    = regexp.MustCompile(`\(([A-Za-z_]\w*) == nilBox\(\) \? null : ([A-Za-z_]\w*)\)`)
	alocRe    = regexp.MustCompile(`aloc\(([A-Za-z_][\w.]*)\.slice_arr, (?:([A-Za-z_][\w.]*)\.slice_off \+ )?([^()]*)\)\.elem_\w+`)
	globTxtRe = regexp.MustCompile(`globals\(\)\.glob_(\w+)|glob_(\w+)\(\)`)
	fieldTxRe = regexp.MustCompile(`\.([A-Za-z_]\w*)`)
)

// grantRecvText is a grant's Viper receiver as Gno: s.S_v_p is s.p,
// aloc(s.slice_arr, s.slice_off + i).elem_Ref is s[i], glob_g() is g.
func (t *translator) grantRecvText(r string) string {
	for v, g := range t.assertGno {
		if strings.HasPrefix(v, "(") {
			r = strings.ReplaceAll(r, v, g)
		}
	}
	r = nilBoxRe.ReplaceAllString(r, "$1")
	if k, rest, ok := strings.Cut(strings.TrimPrefix(r, "("), " in domain("); ok { // (k in domain(M) ? M[k] : null)
		if m, rest, ok := strings.Cut(rest, ") ? "); ok && rest == m+"["+k+"] : null)" {
			r = m[:max(strings.LastIndex(m, ".map_"), 0)] + "[" + k + "]"
		}
	}
	r = alocRe.ReplaceAllString(r, "$1[$3]")
	r = globTxtRe.ReplaceAllString(r, "$1$2")
	return fieldTxRe.ReplaceAllStringFunc(r, func(m string) string {
		f := m[1:]
		if strings.HasPrefix(f, "ptr_") {
			return m
		}
		for owner, sf := range t.fieldShapes {
			for _, d := range sf.decls {
				name, _, _ := strings.Cut(d, ":")
				if f == owner+"_"+name || f == owner+"_v_"+name {
					return "." + name
				}
			}
		}
		return m
	})
}
