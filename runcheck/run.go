//go:build runcheck

package runcheck

import (
	"fmt"
	"math/big"
	"regexp"
	"slices"
	"strings"
)

const maxSteps = 3000000

// Finding is a belief of the translation the VM shows to be false.
type Finding struct {
	Fn    string
	Line  int    // in the emitted file
	Point string // entry, call, return, assume, promise
	What  string
}

func (f Finding) String() string { return fmt.Sprintf("%s:%d %s: %s", f.Fn, f.Line, f.Point, f.What) }

// ended: the VM panicked, where the translation says nothing goes on.
type ended struct{}

// Result of one recorded run of one function.
type Result struct {
	Found   *Finding
	Refused string // a check of the translation itself fails: the prover would say no
	Unknown string // the runner had to stop
	Skipped string // the caller broke a promise, so no proof speaks of the call
	Checked int    // beliefs compared with the VM
	Blind   int    // beliefs it could not compare
	Unsure  string // a check of the translation that it could not decide
	Doubt   string // a condition only the prover can settle: if it says no, a finding means nothing
}

type (
	stop   struct{ why string }
	refuse struct{ why string }
	jump   struct{ label string }
	found  struct{ Finding }
)

type run struct {
	p        *Prog
	act      *Act
	fn       *Func
	mine     func(m string, pre bool, c *Clause) bool // written by the author, not by the tool
	refs     map[any]*ref
	nrefs    int
	st       *state
	env      env
	old      map[string]*state
	terms    map[string]RV
	epoch    int
	stale    map[loc]string // beliefs the last call made false, unless forgotten now
	where    int
	kid      int
	some     int // values of an append already put in
	steps    int
	depth    int
	lost     bool     // a call was not recorded: the snapshot may be old
	mul      *big.Rat // the share of a bundle being folded
	vars     map[string]*Type
	entering bool // taking what the function requires
	boxes    map[string]*big.Int
	realms   map[string]int   // the number of a realm, by the VM's name for it
	owned    []ownerOf        // said of an object the VM has not shown yet
	laws     map[string][]law // what the axioms say of each function
	met      map[string]bool  // the applications they were asked of
	Result
}

// ownerOf is a promise that x was made under the realm of number n.
type ownerOf struct {
	x    *ref
	n    *big.Int
	line int
}

// Check runs the translation of a recorded function beside the record.
func Check(p *Prog, a *Act, mine func(string, bool, *Clause) bool) (res Result) {
	fn := p.Methods[strings.ReplaceAll(a.Fn, ".", "_")]
	if g := p.Methods["init_genesis"]; a.Start && g != nil {
		fn = g // several init functions, put together
	}
	if fn == nil || !fn.HasBody {
		return Result{Unknown: "no body in the translation"}
	}
	if a.Cut {
		return Result{Unknown: "too large to record"}
	}
	r := &run{p: p, act: a, fn: fn, mine: mine, refs: map[any]*ref{}, env: env{}, old: map[string]*state{},
		terms: map[string]RV{}, stale: map[loc]string{}, where: fn.Line}
	defer func() {
		switch e := recover().(type) {
		case nil:
		case stop:
			r.Unknown = e.why
		case refuse:
			r.Refused = e.why
		case found:
			r.Found = &e.Finding
		case ended:
		case jump:
			r.Unknown = "goto " + e.label
		default:
			panic(e)
		}
		res = r.Result
	}()
	r.st = &state{vals: map[loc]RV{}, perm: map[loc]*big.Rat{}, snap: a.In}
	r.enter()
	r.block(fn.Code)
	if a.Done {
		r.leave()
	}
	return
}

func (r *run) fail(point, what string) {
	panic(found{Finding{r.fn.Name, r.where, point, what}})
}

func (r *run) enter() {
	in, a := r.act.In, r.act
	for i, p := range r.fn.Params {
		r.env[p.Name] = unk{"parameter " + p.Name}
		if i < len(a.Params) {
			n := a.Params[i]
			if v, ok := in.Locals[n]; ok {
				r.env[p.Name] = r.conv(in, v, p.T, in.Static[n], in.Canon(in.At[n]))
			}
		}
	}
	for _, p := range r.fn.Results {
		r.env[p.Name] = unk{"result not set"}
	}
	for i := range r.fn.Pre { // the author's words first: they say if this call counts
		if c := &r.fn.Pre[i]; r.mine(r.fn.Name, true, c) && r.pure(c.E, r.env, r.st) == no {
			r.Skipped = "the caller breaks a requires"
			panic(stop{r.Skipped})
		}
	}
	r.entering = true
	defer func() { r.entering = false }()
	for i := range r.fn.Pre {
		c := &r.fn.Pre[i]
		r.where = c.Line
		r.take(c.E, r.env, r.st, one, func(e *Node, v RV) {
			if v == no {
				r.fail("entry", text(e))
			}
			r.count(v)
		})
	}
	for _, p := range r.st.perm { // one list given as two: no caller holds two whole tickets for a place
		if p.Cmp(one) > 0 {
			r.Skipped = "the caller gives one object as two"
			panic(stop{r.Skipped})
		}
	}
	r.old[""] = r.st.copy()
}

func (r *run) count(v RV) {
	if isUnk(v) {
		r.Blind++
	} else {
		r.Checked++
	}
}

func (r *run) leave() {
	r.confirm("return")
	out := r.act.Out
	for i, p := range r.fn.Results {
		if i >= len(r.act.Res) {
			break
		}
		w := r.conv(out, r.act.Res[i], p.T, r.act.ResT[i], nil)
		r.agree("return", p.Name, r.env[p.Name], w)
	}
	r.settle(out)
	r.confirm("return")
	for i := range r.fn.Pos {
		c := &r.fn.Pos[i]
		r.where = c.Line
		v := r.pure(c.E, r.env, r.st)
		if v == no {
			p := "ensures"
			if r.mine(r.fn.Name, false, c) {
				p = "written ensures"
			}
			r.fail(p, text(c.E))
		}
		r.count(v)
	}
}

// agree compares a value the runner computed with the VM's, and learns which
// VM object a reference made by the runner is.
func (r *run) agree(point, name string, a, b RV) {
	r.meet(a, b)
	v := r.eq(a, b)
	if v == no {
		r.fail(point, fmt.Sprintf("%s: the translation has %s, the VM %s", name, show(a), show(b)))
	}
	r.count(v)
}

func (r *run) meet(a, b RV) {
	switch x := a.(type) {
	case *ref:
		y, ok := b.(*ref)
		if !ok {
			return
		}
		x, y = x.find(), y.find()
		if x == nil || y == nil || x == y || x.id != nil || y.taken {
			return
		}
		if _, ok := y.id.(hdr); ok {
			if _, ok := r.st.vals[loc{x, "slice_arr"}]; !ok {
				return
			}
		}
		r.merge(x, y)
	case seqv:
		if y, ok := b.(seqv); ok && len(x) == len(y) {
			for i := range x {
				r.meet(x[i], y[i])
			}
		}
	case adtv:
		if y, ok := b.(adtv); ok && x.c == y.c {
			r.meet(seqv(x.a), seqv(y.a))
		}
	case mapv:
		if y, ok := b.(mapv); ok {
			for i, k := range x.k {
				if v, ok := r.get(y, k); ok {
					r.meet(x.v[i], v)
				}
			}
		}
	}
}

// merge says the runner's x is the VM's y; what x holds is met in turn.
func (r *run) merge(x, y *ref) {
	was, is := regexp.MustCompile(`\b`+show(x)+`\b`), show(y)
	x.to, y.taken = y, true
	for k, v := range r.terms {
		if was.MatchString(k) {
			delete(r.terms, k)
			r.terms[was.ReplaceAllLiteralString(k, is)] = v
		}
	}
	for _, s := range r.states() {
		for k, v := range s.vals {
			if k.o == x {
				delete(s.vals, k)
				s.vals[loc{y, k.f}] = v
			}
		}
		for k, v := range s.perm {
			if k.o == x {
				delete(s.perm, k)
				n := loc{y, k.f}
				if s.perm[n] != nil {
					v = new(big.Rat).Add(v, s.perm[n])
				}
				s.perm[n] = v
			}
		}
	}
	for i, c := range x.cells {
		if c = c.find(); c.id == nil {
			r.merge(c, r.aloc(y, i))
		}
	}
}

func (r *run) states() []*state {
	l := []*state{r.st}
	for _, s := range r.old {
		l = append(l, s)
	}
	return l
}

// settle moves to a later snapshot. A belief still held by a ticket and false
// now is stale: a finding, unless the translation forgets it next.
func (r *run) settle(s *Snap) {
	for round := 0; round < 4; round++ { // objects are met through others
		for k, v := range r.st.vals {
			if k.o.find() == nil || k.o.find().id == nil {
				continue
			}
			r.meet(v, r.load(s, k.o.find(), k.f))
		}
	}
	held := r.covered(r.st)
	for k := range held {
		if k.o.find().id != nil {
			r.read(r.st, k.o, k.f)
		}
	}
	for k, v := range r.st.vals {
		if k.o.id == nil {
			if !held[k] {
				r.st.vals[k] = unk{"not held during a call"}
			}
			continue
		}
		if held[k] {
			w := r.load(s, k.o, k.f)
			switch q := r.eq(v, w); {
			case q == no:
				r.stale[k] = fmt.Sprintf(".%s: the translation has %s, the VM %s", k.f, show(v), show(w))
				continue
			case isUnk(q) && isUnk(w):
				continue
			}
			r.count(true)
		}
		delete(r.st.vals, k)
	}
	r.st.snap, r.lost = s, false
	r.owned = slices.DeleteFunc(r.owned, func(o ownerOf) bool {
		n := r.owner(o.x, s)
		if n != nil && n.Cmp(o.n) != 0 {
			r.where = o.line
			r.fail("owner", fmt.Sprintf("rlm: the translation has %s, the VM %s", o.n, n))
		}
		if n != nil {
			r.count(true)
		}
		return n != nil
	})
}

func (r *run) confirm(point string) {
	for _, m := range r.stale {
		r.fail(point, m)
	}
}

// covered lists the places the state holds a ticket for, also inside bundles.
func (r *run) covered(s *state) map[loc]bool {
	m := map[loc]bool{}
	for k, p := range s.perm {
		if p.Sign() > 0 {
			m[k] = true
		}
	}
	for _, p := range s.preds {
		r.inside(p, s, m, 0)
	}
	return m
}

func (r *run) inside(p pred, s *state, m map[loc]bool, depth int) {
	f := r.p.Preds[p.n]
	if f == nil || f.Body == nil || depth > 60 {
		return
	}
	en := env{}
	for i, q := range f.Params {
		en[q.Name] = p.a[i]
	}
	r.tickets(f.Body, en, s, one, func(k loc, _ *big.Rat) { m[k] = true },
		func(q pred) { r.inside(q, s, m, depth+1) }, nil)
}

// tickets walks an assertion: each place, each bundle, and each plain
// condition in it.
func (r *run) tickets(e *Node, en env, s *state, mul *big.Rat, at func(loc, *big.Rat), bundle func(pred), cond func(*Node, env)) {
	if !r.owns(e) {
		if cond != nil {
			cond(e, en)
		}
		return
	}
	switch e.Op {
	case "&&":
		r.tickets(e.A[0], en, s, mul, at, bundle, cond)
		r.tickets(e.A[1], en, s, mul, at, bundle, cond)
	case "==>", "?":
		c, ok := r.ev(e.A[0], en, s).(bool)
		if !ok && r.entering && r.act.Start {
			return
		}
		if !ok {
			panic(stop{"a ticket under a condition that is not known: " + text(e.A[0]) + " " + show(r.ev(e.A[0], en, s))})
		}
		if c {
			r.tickets(e.A[1], en, s, mul, at, bundle, cond)
		} else if e.Op == "?" {
			r.tickets(e.A[2], en, s, mul, at, bundle, cond)
		}
	case "let":
		r.tickets(e.A[1], en.with(e.S, r.ev(e.A[0], en, s)), s, mul, at, bundle, cond)
	case "unfolding":
		r.tickets(e.A[1], en, s, mul, at, bundle, cond)
	case "forall":
		r.each(e, en, s, func(en env, b *Node) bool {
			r.tickets(b, en, s, mul, at, bundle, cond)
			return true
		})
	case "call":
		p, amt := e, one
		if e.S == "acc" {
			p = e.A[0]
			if len(e.A) > 1 {
				a, ok := ratOf(r.ev(e.A[1], en, s))
				if !ok {
					panic(stop{"a share that is not known: " + text(e.A[1])})
				}
				amt = a
			}
		}
		amt = new(big.Rat).Mul(amt, mul)
		if p.Op == "." {
			x, ok := r.ev(p.A[0], en, s).(*ref)
			if !ok && r.entering && r.act.Start {
				return // of what a package variable holds before it is set
			}
			if !ok {
				panic(stop{"a ticket for a place that is not known: " + text(p)})
			}
			if x = x.find(); x == nil {
				if cond != nil && amt.Sign() > 0 {
					cond(&Node{Op: "id", S: "false"}, en)
				}
				return
			}
			at(loc{x, p.S}, amt)
			return
		}
		bundle(pred{p.S, r.evs(p.A, en, s), amt})
	default:
		panic(stop{"a ticket under " + e.Op})
	}
}

// owns says whether an assertion speaks of tickets.
func (r *run) owns(e *Node) bool {
	if e == nil {
		return false
	}
	if e.Op == "call" {
		return e.S == "acc" || r.p.Preds[e.S] != nil
	}
	if e.Op == "forall" || e.Op == "&&" {
		for _, a := range e.A {
			if r.owns(a) {
				return true
			}
		}
		return false
	}
	switch e.Op {
	case "==>", "let", "unfolding":
		return r.owns(e.A[1])
	case "?":
		return r.owns(e.A[1]) || r.owns(e.A[2])
	}
	return false
}

// pure evaluates the plain conditions of an assertion.
func (r *run) pure(e *Node, en env, s *state) RV {
	var res RV = true
	r.tickets(e, en, s, one, func(loc, *big.Rat) {}, func(pred) {}, func(e *Node, en env) {
		switch v := r.ev(e, en, s); {
		case v == no:
			res = no
		case isUnk(v) && res == yes:
			res = v
		}
	})
	return res
}

// take adds the tickets of an assertion and passes on its conditions.
func (r *run) take(e *Node, en env, s *state, mul *big.Rat, cond func(*Node, RV)) {
	r.tickets(e, en, s, mul, func(k loc, p *big.Rat) {
		if o := s.perm[k]; o != nil {
			p = new(big.Rat).Add(o, p)
		}
		s.perm[k] = p
	}, func(p pred) {
		if p.p.Sign() == 0 {
			return
		}
		for i, q := range s.preds {
			if q.n == p.n && r.same(q.a, p.a) {
				s.preds[i].p = new(big.Rat).Add(q.p, p.p)
				return
			}
		}
		s.preds = append(s.preds, p)
	}, func(e *Node, en env) {
		v := r.ev(e, en, s)
		if isUnk(v) && r.learn(e, en, s) {
			v = true
		}
		cond(e, v)
	})
}

func (r *run) same(a, b []RV) bool { return r.eq(seqv(a), seqv(b)) == yes }

// give removes the tickets of an assertion. What no ticket covers any more is
// forgotten: read anew from the VM.
func (r *run) give(e *Node, en env, what string) {
	gone := map[loc]*big.Rat{}
	var bundles []pred
	mul := one
	if r.mul != nil {
		mul = r.mul
	}
	r.tickets(e, en, r.st, mul, func(k loc, p *big.Rat) {
		if o := gone[k]; o != nil {
			p = new(big.Rat).Add(o, p)
		}
		gone[k] = p
	}, func(p pred) { bundles = append(bundles, p) }, func(e *Node, en env) {
		v := r.ev(e, en, r.st)
		if v == no {
			panic(refuse{fmt.Sprintf("line %d: %s fails: %s", r.where, what, text(e))})
		}
		if isUnk(v) && r.Doubt == "" {
			r.Doubt = text(e)
		}
	})
	lost := map[loc]bool{}
	for k, p := range gone {
		h := r.st.perm[k]
		if h == nil {
			h = zip
		}
		if p.Cmp(tiny) <= 0 && h.Sign() > 0 {
			continue // a wildcard always leaves some
		}
		if h.Cmp(p) < 0 {
			panic(refuse{fmt.Sprintf("line %d: %s needs a ticket for o%d.%s", r.where, what, k.o.n, k.f)})
		}
		if h = new(big.Rat).Sub(h, p); h.Sign() == 0 {
			delete(r.st.perm, k)
			lost[k] = true
		} else {
			r.st.perm[k] = h
		}
	}
	for _, p := range bundles {
		if p.p.Sign() == 0 {
			continue
		}
		ok := false
		for i, q := range r.st.preds {
			if q.n != p.n || !r.same(q.a, p.a) || q.p.Cmp(p.p) < 0 {
				continue
			}
			ok = true
			if p.p.Cmp(tiny) <= 0 {
				break
			}
			if h := new(big.Rat).Sub(q.p, p.p); h.Sign() > 0 {
				r.st.preds[i].p = h
			} else {
				r.st.preds = append(append([]pred(nil), r.st.preds[:i]...), r.st.preds[i+1:]...)
				r.epoch++
				r.st.epoch = r.epoch
				r.inside(p, r.st, lost, 0)
			}
			break
		}
		if !ok && r.p.Preds[p.n].HasBody {
			panic(refuse{fmt.Sprintf("line %d: %s needs %s%s", r.where, what, p.n, show(seqv(p.a)))})
		}
	}
	if len(lost) == 0 {
		return
	}
	still := r.covered(r.st)
	for k := range lost {
		if still[k] {
			continue
		}
		if k.o.id == nil || r.lost {
			r.st.vals[k] = unk{"forgotten ." + k.f}
		} else {
			// Written here since the last snapshot: the VM's value now is not known.
			v, ok := r.st.vals[k]
			delete(r.st.vals, k)
			if id := k.o.find().id; ok && r.stale[k] == "" && id != nil && r.eq(v, r.load(r.st.snap, k.o.find(), k.f)) != yes {
				r.st.vals[k] = unk{"written, then given up"}
			}
		}
		delete(r.stale, k)
	}
}

// learn uses "place == value" to set a place nobody has set.
func (r *run) learn(e *Node, en env, s *state) bool {
	switch e.Op {
	case "&&":
		a := r.learn(e.A[0], en, s)
		return r.learn(e.A[1], en, s) && a
	case "==>":
		if r.ev(e.A[0], en, s) == yes {
			return r.learn(e.A[1], en, s)
		}
		return false
	case "forall":
		ok := true
		return r.each(e, en, s, func(en env, b *Node) bool {
			if isUnk(r.ev(b, en, s)) && !r.learn(b, en, s) {
				ok = false
			}
			return true
		}) && ok
	case "!", "call":
		n, v := e, yes
		if e.Op == "!" {
			n, v = e.A[0], no
		}
		return n.Op == "call" && r.set(n, v, en, s)
	case "==":
		a, b := r.ev(e.A[0], en, s), r.ev(e.A[1], en, s)
		if isUnk(a) && !isUnk(b) {
			return r.set(e.A[0], b, en, s)
		}
		if isUnk(b) && !isUnk(a) {
			return r.set(e.A[1], a, en, s)
		}
		x, ok1 := a.(*ref)
		y, ok2 := b.(*ref)
		if ok1 && ok2 && x.find() != nil && y.find() != nil {
			if x.find().id != nil {
				x, y = y, x
			}
			r.meet(x, y)
			return x.find() == y.find()
		}
	}
	return false
}

func (r *run) set(e *Node, v RV, en env, s *state) bool {
	switch e.Op {
	case ".":
		x, ok := r.ev(e.A[0], en, s).(*ref)
		if !ok || x.find() == nil || x.find().id != nil {
			return false // the VM knows better
		}
		s.vals[loc{x.find(), e.S}] = v
		return true
	case "id":
		if _, ok := en[e.S]; ok { // of the callee, when this is its promise
			en[e.S] = v
			if r.depth == 0 {
				r.env[e.S] = v
			}
			return true
		}
	case "call":
		f := r.p.Funcs[e.S]
		if f != nil && f.HasBody || f == nil && r.p.Domain[e.S] == nil {
			return false
		}
		a := r.evs(e.A, en, s)
		if k, ok := r.key(e.S, a, s); ok {
			r.terms[k] = v
			if n, isInt := v.(*big.Int); isInt && e.S == "rlm" {
				r.owned = append(r.owned, ownerOf{a[0].(*ref), n, r.where})
			}
			return true
		}
	}
	return false
}

// key names what a function without a body gives; one that reads through a
// ticket may give something else once the ticket has been away.
func (r *run) key(f string, a []RV, s *state) (string, bool) {
	k := f
	if m := r.p.Funcs[f]; m != nil {
		for i := range m.Pre {
			if strings.Contains(text(m.Pre[i].E), "acc(") {
				k += fmt.Sprint(" #", s.epoch)
				break
			}
		}
	}
	for _, x := range a {
		if isUnk(x) {
			return "", false
		}
		k += " " + show(x)
	}
	return k, true
}

func (r *run) block(b []*Stmt) {
	for i := 0; i < len(b); {
		l := r.stmt(b[i])
		i++
		if l == "" {
			continue
		}
		at := -1
		for j, s := range b {
			if s.Op == "label" && s.S == l {
				at = j
			}
		}
		if at < 0 {
			panic(jump{l})
		}
		i = at
	}
}

// stmt runs one statement; it says which label to go to, if any.
func (r *run) stmt(s *Stmt) (to string) {
	if r.steps++; r.steps > maxSteps {
		panic(stop{"too long"})
	}
	r.where = s.Line
	sub := func(b []*Stmt) {
		defer func() {
			if e := recover(); e != nil {
				if j, ok := e.(jump); ok {
					to = j.label
					return
				}
				panic(e)
			}
		}()
		r.block(b)
	}
	switch s.Op {
	case "{":
		sub(s.Body)
	case "var":
		for _, v := range s.V {
			r.env[v.Name] = unk{"unset " + v.Name}
			if s.E != nil {
				r.env[v.Name] = r.ev(s.E, r.env, r.st)
			}
		}
	case "if":
		switch c := r.ev(s.E, r.env, r.st).(type) {
		case bool:
			if c {
				sub(s.Body)
			} else {
				sub(s.Else)
			}
		default:
			panic(stop{"a branch on " + text(s.E) + " " + show(c)})
		}
	case "while":
		inv := func() {
			for i := range s.Inv {
				if r.pure(s.Inv[i].E, r.env, r.st) == no {
					panic(refuse{fmt.Sprintf("line %d: a loop's rule does not hold: %s", r.where, text(s.Inv[i].E))})
				}
			}
		}
		inv()
		for to == "" {
			r.where = s.Line
			c, ok := r.ev(s.E, r.env, r.st).(bool)
			if !ok {
				panic(stop{"a loop on " + text(s.E)})
			}
			if !c {
				break
			}
			sub(s.Body)
			if to == "" {
				inv()
			}
		}
	case "label":
		r.old[s.S] = r.st.copy()
	case "goto":
		panic(jump{s.S})
	case "assert":
		switch v := r.pure(s.E, r.env, r.st); v {
		case no:
			panic(refuse{fmt.Sprintf("line %d: assert fails: %s", s.Line, text(s.E))})
		case yes:
		default:
			r.Unsure = fmt.Sprintf("line %d: %s", s.Line, text(s.E))
		}
	case "inhale", "assume":
		r.take(s.E, r.env, r.st, one, func(e *Node, v RV) {
			if v == no {
				if e.Op == "id" { // "assume false": this way is never taken
					if r.act.Done && !r.lost {
						r.fail("end", "the translation says this is never reached, and the VM returned")
					}
					panic(ended{})
				}
				r.fail("assume", text(e))
			}
			r.count(v)
		})
	case "exhale":
		r.give(s.E, r.env, "exhale")
	case "fold", "unfold":
		r.fold(s)
	case "new":
		x := r.fresh()
		for _, f := range s.Fields {
			if f == "*" {
				panic(stop{"new(*)"})
			}
			r.st.vals[loc{x, f}] = r.any(r.p.Fields[f], "unset ."+f)
			r.st.perm[loc{x, f}] = one
		}
		r.assign(s.L[0], x)
	case "do", "=":
		if s.E.Op == "call" {
			if m := r.p.Methods[s.E.S]; m != nil {
				res := r.method(m, r.evs(s.E.A, r.env, r.st))
				for i, l := range s.L {
					r.assign(l, res[i])
				}
				return
			}
		}
		if s.Op == "=" {
			r.assign(s.L[0], r.ev(s.E, r.env, r.st))
		}
	default:
		panic(stop{"statement " + s.Op})
	}
	return
}

// any is a value nothing is said about: a reference is a new one.
func (r *run) any(t *Type, why string) RV {
	if t != nil && t.Name == "Ref" && strings.HasSuffix(why, "slice_arr") {
		return r.fresh()
	}
	return unk{why}
}

func (r *run) assign(l *Node, v RV) {
	if l.Op == "id" {
		r.env[l.S] = v
		return
	}
	x, ok := r.ev(l.A[0], r.env, r.st).(*ref)
	if !ok {
		panic(stop{"a write to a place that is not known: " + text(l)})
	}
	if x = x.find(); x == nil {
		panic(refuse{fmt.Sprintf("line %d: a write through null", r.where)})
	}
	k := loc{x, l.S}
	if p := r.st.perm[k]; p == nil || p.Cmp(one) < 0 {
		panic(refuse{fmt.Sprintf("line %d: a write to %s without a full ticket", r.where, text(l))})
	}
	r.st.vals[k] = v
}

func (r *run) fold(s *Stmt) {
	e, amt := s.E, one
	if e.S == "acc" {
		if len(e.A) > 1 {
			a, ok := ratOf(r.ev(e.A[1], r.env, r.st))
			if !ok {
				panic(stop{"a share that is not known"})
			}
			amt = a
		}
		e = e.A[0]
	}
	f := r.p.Preds[e.S]
	if f == nil || !f.HasBody {
		panic(stop{"fold " + e.S})
	}
	en := env{}
	a := r.evs(e.A, r.env, r.st)
	for i, p := range f.Params {
		en[p.Name] = a[i]
	}
	if s.Op == "unfold" {
		ok := false
		for i, q := range r.st.preds {
			if q.n == e.S && r.same(q.a, a) && q.p.Cmp(amt) >= 0 {
				ok = true
				if h := new(big.Rat).Sub(q.p, amt); h.Sign() > 0 {
					r.st.preds[i].p = h
				} else {
					r.st.preds = append(append([]pred(nil), r.st.preds[:i]...), r.st.preds[i+1:]...)
					r.epoch++
					r.st.epoch = r.epoch
				}
				break
			}
		}
		if !ok {
			panic(refuse{fmt.Sprintf("line %d: unfold needs %s", r.where, text(e))})
		}
		r.take(f.Body, en, r.st, amt, func(e *Node, v RV) {
			if v == no {
				r.fail("assume", e2(f.Name, e))
			}
			r.count(v)
		})
		return
	}
	// fold: the same tickets move into the bundle; nothing is forgotten
	keep, stale := r.st.copy(), r.stale
	r.stale = map[loc]string{}
	r.giveMul(f.Body, en, amt)
	r.st.vals, r.stale = keep.vals, stale
	r.st.preds = append(r.st.preds, pred{e.S, a, amt})
}

func e2(p string, e *Node) string { return "in " + p + ": " + text(e) }

func (r *run) giveMul(e *Node, en env, mul *big.Rat) {
	r.mul = mul
	defer func() { r.mul = nil }()
	r.give(e, en, "fold")
}

// method makes a call: its tickets go, the VM's own state after the call
// comes, and what the callee promises is compared with it.
func (r *run) method(m *Func, args []RV) []RV {
	line := r.where
	en := env{}
	for i, p := range m.Params {
		en[p.Name] = args[i]
	}
	k := r.next(m)
	part := k != nil && r.some < k.More && strings.HasPrefix(m.Name, "append")
	if part { // append(l, 1, 2): one call on the VM, and here one for each value
		k = nil
		r.some++
		r.kid--
	} else {
		r.some = 0
	}
	var owed *Node // at once: each clause reads what the one before gives up
	for i := range m.Pre {
		if owed == nil {
			owed = m.Pre[i].E
		} else {
			owed = &Node{Op: "&&", A: []*Node{owed, m.Pre[i].E}}
		}
	}
	switch {
	case part:
	case k != nil:
		r.confirm("call")
	case !r.act.Done && r.kid == len(r.act.Kids) && m.HasBody:
		if owed != nil { // the prover stops at a broken one, before the panic
			r.give(owed, en, m.Name+" requires")
		}
		panic(stop{"it panicked in " + m.Name})
	case r.act.Done && !r.act.Cut && r.ran(m) && !r.inFunc(m, r.act):
		r.fail("call", m.Name+" is called more often, or in another order, than on the VM")
	case m.Name != "slot_reentry":
		r.lost = true
	}
	r.depth++
	before := r.st.copy()
	if owed != nil {
		r.give(owed, en, m.Name+" requires")
	}
	r.where = line
	res := make([]RV, len(m.Results))
	for i, p := range m.Results {
		res[i] = unk{"result of " + m.Name}
		if part {
			res[i] = r.fresh()
		}
		if k != nil && i < len(k.Res) {
			res[i] = r.conv(k.After, k.Res[i], p.T, k.ResT[i], nil)
		}
	}
	if k != nil {
		for n, v := range k.After.Locals {
			// A parameter that is written to lives on under another name, x_l, and
			// one named like a word of Viper's under a third.
			vn := n
			for r.typeOfVar(vn+"_l") != nil {
				vn += "_l"
			}
			vt := r.typeOfVar(vn)
			w, ok := r.env[vn]
			if r.typeOfVar(n+"_c") != nil || r.typeOfVar(vn+"_c") != nil { // moved into a cell of its own
				continue
			}
			if v.K == KNil && v.T == nil { // not declared yet: w is of an earlier x
				continue
			}
			if !ok || vt == nil || k.After.Twice[n] || isUnk(w) {
				continue
			}
			now := r.conv(k.After, v, vt, k.After.Static[n], k.After.Canon(k.After.At[n]))
			if slices.ContainsFunc(r.fn.Results, func(p Param) bool { return p.Name == vn }) && r.eq(w, now) == no {
				continue // a return sets them one by one, the VM all at its end: leave compares them
			}
			r.agree("call", "local "+n, w, now)
		}
		if !m.HasBody && !k.Native && len(args) > 0 {
			r.unseen(args[0])
		}
		r.settle(k.After)
	}
	for i, p := range m.Results {
		en[p.Name] = res[i]
	}
	saved := r.old[""]
	r.old[""] = before
	for i := range m.Pos {
		c := &m.Pos[i]
		r.take(c.E, en, r.st, one, func(e *Node, v RV) {
			if k == nil {
				if v == no {
					panic(stop{"a call that was not recorded: " + m.Name})
				}
				return
			}
			if v == no {
				r.fail("promise", "of "+m.Name+": "+text(e))
			}
			r.count(v)
		})
	}
	r.old[""] = saved
	for i, p := range m.Results {
		res[i] = en[p.Name]
	}
	r.depth--
	return res
}

// unseen forgets the fields of a library's object that nothing in the file
// reads, and what they alone lead to: the library's model is silent on them.
func (r *run) unseen(v RV) {
	o, ok := v.(*ref)
	if !ok || o.find() == nil {
		return
	}
	for k, v := range r.st.vals {
		if k.o.find() != o.find() || r.p.Read[k.f] {
			continue
		}
		if in, ok := v.(*ref); ok && in.find() != nil {
			for j := range r.st.vals {
				if j.o.find() == in.find() {
					r.st.vals[j] = unk{"hidden in a library's object"}
				}
			}
		}
		r.st.vals[k] = unk{"hidden in a library's object"}
	}
}

func (r *run) typeOfVar(n string) *Type {
	if r.vars == nil {
		r.vars = map[string]*Type{}
		for _, p := range append(append([]Param(nil), r.fn.Params...), r.fn.Results...) {
			r.vars[p.Name] = p.T
		}
		var walk func([]*Stmt)
		walk = func(b []*Stmt) {
			for _, s := range b {
				for _, v := range s.V {
					r.vars[v.Name] = v.T
				}
				walk(s.Body)
				walk(s.Else)
			}
		}
		walk(r.fn.Code)
	}
	return r.vars[n]
}

var native = map[string]string{"append": "append", "copy": "copy", "mapDelete": "delete"}

// next finds the recorded call a call statement stands for.
func (r *run) next(m *Func) *Kid {
	kids, vn := r.act.Kids, strings.TrimSuffix(m.Name, "_g") // _g: of a generic type
	pick := func(ok func(*Kid) bool) *Kid {
		for i := r.kid; i < len(kids); i++ {
			if ok(kids[i]) {
				r.kid = i + 1
				return kids[i]
			}
		}
		return nil
	}
	for p, n := range native {
		if strings.HasPrefix(m.Name, p) && !m.HasBody {
			return pick(func(k *Kid) bool { return k.Native && k.Fn == n })
		}
	}
	k := pick(func(k *Kid) bool { return k.is(vn) })
	if k != nil {
		return k
	}
	if i := strings.LastIndex(vn, "_"); i >= 0 && !m.HasBody { // through an interface
		k = pick(func(k *Kid) bool { return !k.Native && strings.HasSuffix(k.Fn, "."+vn[i+1:]) })
		if k != nil {
			return k
		}
	}
	if strings.HasPrefix(vn, "fnvalue") || strings.HasSuffix(vn, "_call") {
		return pick(func(k *Kid) bool { return !k.Native })
	}
	return nil
}

func (k *Kid) is(m string) bool {
	n := strings.ReplaceAll(k.Fn, ".", "_")
	return !k.Native && (n == m || strings.HasSuffix(m, "_"+n))
}

// ran tells whether the VM called m at all from here.
func (r *run) ran(m *Func) bool {
	for _, k := range r.act.Kids {
		if m.HasBody && k.is(m.Name) {
			return true
		}
	}
	return false
}

// inFunc tells whether a function literal run from a called m: the translation
// writes a deferred literal's body out in place.
func (r *run) inFunc(m *Func, a *Act) bool {
	for _, k := range a.Kids {
		if k.Fn != "func" {
			continue
		}
		if k.Act == nil {
			return true
		}
		for _, j := range k.Act.Kids {
			if j.is(m.Name) {
				return true
			}
		}
		if r.inFunc(m, k.Act) {
			return true
		}
	}
	return false
}

// text writes an expression back, for messages.
func text(e *Node) string {
	if e == nil {
		return ""
	}
	a := make([]string, len(e.A))
	for i, x := range e.A {
		a[i] = text(x)
	}
	j := strings.Join(a, ", ")
	switch e.Op {
	case "num":
		return e.N.String()
	case "id":
		return e.S
	case "call":
		return e.S + "(" + j + ")"
	case ".":
		return a[0] + "." + e.S
	case "[]":
		return a[0] + "[" + a[1] + "]"
	case "len":
		return "|" + a[0] + "|"
	case "?":
		return "(" + a[0] + " ? " + a[1] + " : " + a[2] + ")"
	case "old":
		return "old(" + a[0] + ")"
	case "forall", "exists":
		return e.Op + " " + e.Vars[0].Name + " :: " + a[0]
	}
	if len(a) == 2 {
		return "(" + a[0] + " " + e.Op + " " + a[1] + ")"
	}
	return e.Op + "(" + j + ")"
}
