//go:build runcheck

package runcheck

import (
	"math/big"
	"strings"
)

type loc struct {
	o *ref
	f string
}

type pred struct {
	n string
	a []RV
	p *big.Rat
}

// state is the heap as the translation sees it: what it read or wrote (vals),
// the tickets it holds, and the VM's snapshot for the rest.
type state struct {
	vals  map[loc]RV
	perm  map[loc]*big.Rat
	preds []pred
	snap  *Snap
	epoch int // a new number whenever a bundle of tickets is given away whole
}

func (s *state) copy() *state {
	n := &state{vals: map[loc]RV{}, perm: map[loc]*big.Rat{}, preds: append([]pred(nil), s.preds...), snap: s.snap, epoch: s.epoch}
	for k, v := range s.vals {
		n.vals[k] = v
	}
	for k, v := range s.perm {
		n.perm[k] = v
	}
	return n
}

type env map[string]RV

func (e env) with(n string, v RV) env {
	c := make(env, len(e)+1)
	for k, x := range e {
		c[k] = x
	}
	c[n] = v
	return c
}

func isUnk(v RV) bool { _, ok := v.(unk); return ok }

func (r *run) read(s *state, x *ref, f string) RV {
	x = x.find()
	if x == nil {
		return unk{"null." + f}
	}
	k := loc{x, f}
	if s != r.st { // an earlier state still files x under the name it had then
		for q, v := range s.vals {
			if q.f == f && q.o != x && q.o.find() == x {
				s.vals[k] = v
				delete(s.vals, q)
				break
			}
		}
	}
	if v, ok := s.vals[k]; ok {
		if y, ok := v.(*ref); ok {
			return y.find()
		}
		return v
	}
	v := r.load(s.snap, x, f)
	s.vals[k] = v
	return v
}

var (
	yes RV = true
	no  RV = false
	one    = big.NewRat(1, 1)
	zip    = new(big.Rat)
	// a wildcard: some positive share, too small to add up to anything
	tiny = big.NewRat(1, 1<<40)
)

func not(v RV) RV {
	if b, ok := v.(bool); ok {
		return !b
	}
	return v
}

// eq compares two values: true, false or unk.
func (r *run) eq(a, b RV) RV {
	v := r.eq0(a, b)
	if isUnk(v) && boxed(a) && boxed(b) {
		if x, y := r.typeTag(a, r.st), r.typeTag(b, r.st); x != nil && y != nil && x.Cmp(y) != 0 {
			return false
		}
	}
	return v
}

func boxed(v RV) bool {
	switch v.(type) {
	case app, *vbox, *ref:
		return true
	}
	return false
}

func (r *run) eq0(a, b RV) RV {
	if u, ok := a.(unk); ok {
		return u
	}
	if u, ok := b.(unk); ok {
		return u
	}
	if x, ok := ratOf(a); ok {
		if y, ok := ratOf(b); ok {
			return x.Cmp(y) == 0
		}
		return unk{"mixed =="}
	}
	switch x := a.(type) {
	case bool:
		if y, ok := b.(bool); ok {
			return x == y
		}
	case *ref:
		x = x.find()
		switch y := b.(type) {
		case *ref:
			y = y.find()
			if x == y {
				return true
			}
			if x == nil || y == nil {
				if x == nil {
					x = y
				}
				if h, ok := x.id.(hdr); ok && h.arr == nil {
					return unk{"a nil slice"}
				}
				return false
			}
			if x.id == nil && !x.taken || y.id == nil && !y.taken {
				// the VM's name for the runner's object is not known yet
				if x.id != nil || y.id != nil {
					return unk{"not matched with the VM yet"}
				}
				return false
			}
			_, h1 := x.id.(hdr)
			_, h2 := y.id.(hdr)
			if h1 && h2 {
				return unk{"slices"}
			}
			return false
		case *vbox, app:
			if x == nil {
				if v, ok := b.(*vbox); ok {
					return v.v.K == KNil && v.v.T == nil
				}
				return false
			}
		}
	case *vbox:
		switch y := b.(type) {
		case *ref:
			return r.eq(b, a)
		case app:
			if strings.HasPrefix(y.f, "box") && len(y.a) == 1 {
				if v := r.eq(r.unbox(x, y.a[0]), y.a[0]); v == no {
					return false
				}
			}
			return unk{"boxes"}
		case *vbox:
			if x == y {
				return true
			}
			return unk{"boxes"}
		}
	case app:
		switch y := b.(type) {
		case app:
			if x.f == y.f && r.eq(seqv(x.a), seqv(y.a)) == yes {
				return true
			}
			if x.f == y.f && strings.HasPrefix(x.f, "box") {
				return r.eq(seqv(x.a), seqv(y.a))
			}
			return unk{"terms"}
		case *ref, *vbox:
			return r.eq(b, a)
		}
	case seqv:
		if y, ok := b.(seqv); ok {
			if len(x) != len(y) {
				return false
			}
			var res RV = true
			for i := range x {
				switch q := r.eq(x[i], y[i]).(type) {
				case bool:
					if !q {
						return false
					}
				default:
					res = q
				}
			}
			return res
		}
	case adtv:
		if y, ok := b.(adtv); ok {
			if x.c != y.c {
				return false
			}
			return r.eq(seqv(x.a), seqv(y.a))
		}
	case mapv:
		if y, ok := b.(mapv); ok {
			if len(x.k) != len(y.k) {
				return false
			}
			var res RV = true
			for i := range x.k {
				w, ok := r.get(y, x.k[i])
				if u, un := w.(unk); un {
					res = u
				} else if !ok {
					return false
				} else if q := r.eq(x.v[i], w); q == no {
					return false
				} else if isUnk(q) {
					res = q
				}
			}
			return res
		}
	case setv:
		if y, ok := b.(setv); ok {
			var res RV = true
			for _, p := range [][2]setv{{x, y}, {y, x}} {
				for _, e := range p[0] {
					if q := r.in(e, seqv(p[1])); q == no {
						return false
					} else if q != yes {
						res = q
					}
				}
			}
			return res
		}
	}
	return unk{"=="}
}

func (r *run) unbox(b *vbox, like RV) RV {
	switch like.(type) {
	case *big.Int:
		if b.v.K == KInt {
			return b.v.I
		}
	case bool:
		if b.v.K == KBool {
			return b.v.B
		}
	case seqv:
		if b.v.K == KStr {
			return bytesOf(b.v.S)
		}
	}
	return unk{"unbox"}
}

func (r *run) get(m mapv, k RV) (RV, bool) {
	var u RV
	for i := range m.k {
		switch q := r.eq(m.k[i], k); {
		case q == yes:
			return m.v[i], true
		case q != no:
			u = q
		}
	}
	if u != nil {
		return u, false
	}
	return nil, false
}

func (r *run) in(x RV, s seqv) RV {
	var res RV = false
	for _, e := range s {
		switch q := r.eq(e, x).(type) {
		case bool:
			if q {
				return true
			}
		default:
			res = q
		}
	}
	return res
}

func intOf(v RV) (int, bool) {
	if i, ok := v.(*big.Int); ok && i.IsInt64() && i.Int64() > -1<<31 && i.Int64() < 1<<31 {
		return int(i.Int64()), true
	}
	return 0, false
}

func clip(n, hi int) int { return max(0, min(n, hi)) }

func (r *run) ev(e *Node, en env, s *state) RV {
	if r.steps++; r.steps > maxSteps {
		panic(stop{"too long"})
	}
	switch e.Op {
	case "num":
		return e.N
	case "str":
		return bytesOf(e.S)
	case "id":
		switch e.S {
		case "true":
			return true
		case "false":
			return false
		case "null":
			return null
		case "none":
			return zip
		case "write":
			return one
		case "wildcard":
			return tiny
		}
		if v, ok := en[e.S]; ok {
			if x, ok := v.(*ref); ok {
				return x.find()
			}
			return v
		}
		return unk{"name " + e.S}
	case "typed":
		return r.ev(e.A[0], en, s)
	case "neg":
		if v, ok := r.ev(e.A[0], en, s).(*big.Int); ok {
			return new(big.Int).Neg(v)
		}
		return unk{"-"}
	case "!":
		return not(r.ev(e.A[0], en, s))
	case "?":
		switch c := r.ev(e.A[0], en, s).(type) {
		case bool:
			if c {
				return r.ev(e.A[1], en, s)
			}
			return r.ev(e.A[2], en, s)
		default:
			a, b := r.ev(e.A[1], en, s), r.ev(e.A[2], en, s)
			if r.eq(a, b) == yes {
				return a
			}
			return c
		}
	case "&&", "||", "==>":
		a := r.ev(e.A[0], en, s)
		if e.Op == "==>" {
			a = not(a)
		}
		end := e.Op != "&&"
		if a == end {
			return end
		}
		b := r.ev(e.A[1], en, s)
		if b == end || a == !end {
			return b
		}
		return a
	case "<==>", "==":
		return r.eq(r.ev(e.A[0], en, s), r.ev(e.A[1], en, s))
	case "!=":
		return not(r.eq(r.ev(e.A[0], en, s), r.ev(e.A[1], en, s)))
	case "<", "<=", ">", ">=", "+", "-", "*", "/", "\\", "%":
		return arith(e.Op, r.ev(e.A[0], en, s), r.ev(e.A[1], en, s))
	case "++", "union", "intersection", "setminus", "subset":
		return r.joins(e.Op, r.ev(e.A[0], en, s), r.ev(e.A[1], en, s))
	case "in":
		x, b := r.ev(e.A[0], en, s), r.ev(e.A[1], en, s)
		switch y := b.(type) {
		case seqv:
			return r.in(x, y)
		case setv:
			return r.in(x, seqv(y))
		case mapv:
			return r.in(x, y.k)
		}
		return unk{"in"}
	case "len":
		switch x := r.ev(e.A[0], en, s).(type) {
		case seqv:
			return big64(int64(len(x)))
		case setv:
			return big64(int64(len(x)))
		case mapv:
			return big64(int64(len(x.k)))
		}
		return unk{"length"}
	case ".":
		switch x := r.ev(e.A[0], en, s).(type) {
		case *ref:
			return r.read(s, x, e.S)
		case adtv:
			c := r.p.Ctors[x.c]
			for i, p := range c.Params {
				if p.Name == e.S {
					return x.a[i]
				}
			}
			if strings.HasPrefix(e.S, "is") {
				return e.S == "is"+x.c
			}
		}
		return unk{"." + e.S}
	case "[]":
		x, i := r.ev(e.A[0], en, s), r.ev(e.A[1], en, s)
		switch y := x.(type) {
		case seqv:
			if n, ok := intOf(i); ok && n >= 0 && n < len(y) {
				return y[n]
			}
		case mapv:
			if v, ok := r.get(y, i); ok {
				return v
			}
		}
		return unk{"index"}
	case "[:=]":
		x, i, v := r.ev(e.A[0], en, s), r.ev(e.A[1], en, s), r.ev(e.A[2], en, s)
		switch y := x.(type) {
		case seqv:
			if n, ok := intOf(i); ok && n >= 0 && n < len(y) {
				c := append(seqv(nil), y...)
				c[n] = v
				return c
			}
		case mapv:
			return r.put(y, i, v)
		}
		return unk{"update"}
	case "[..]":
		q, ok := r.ev(e.A[0], en, s).(seqv)
		if !ok {
			return unk{"part"}
		}
		lo, hi := 0, len(q)
		for i, p := range []*int{&lo, &hi} {
			if e.A[i+1] != nil {
				n, ok := intOf(r.ev(e.A[i+1], en, s))
				if !ok {
					return unk{"part"}
				}
				*p = clip(n, len(q))
			}
		}
		if lo > hi {
			return seqv{}
		}
		return q[lo:hi]
	case "seq":
		return seqv(r.evs(e.A, en, s))
	case "set":
		return setv(r.evs(e.A, en, s))
	case "map":
		var m RV = mapv{}
		for i := 0; i+1 < len(e.A); i += 2 {
			mm, ok := m.(mapv)
			if !ok {
				return m
			}
			m = r.put(mm, r.ev(e.A[i], en, s), r.ev(e.A[i+1], en, s))
		}
		return m
	case "let":
		return r.ev(e.A[1], en.with(e.S, r.ev(e.A[0], en, s)), s)
	case "unfolding":
		return r.ev(e.A[1], en, s)
	case "old":
		o := r.old[e.S]
		if o == nil {
			return unk{"old[" + e.S + "]"}
		}
		return r.ev(e.A[0], en, o)
	case "forall", "exists":
		end := e.Op == "exists"
		var res RV = !end
		all := r.each(e, en, s, func(en env, body *Node) bool {
			switch q := r.ev(body, en, s).(type) {
			case bool:
				if q == end {
					res = end
					return false
				}
			default:
				res = q
			}
			return true
		})
		if !all && res == !end {
			return unk{"a range that is not known"}
		}
		return res
	case "call":
		return r.call(e, en, s)
	}
	return unk{e.Op}
}

func (r *run) evs(a []*Node, en env, s *state) []RV {
	v := make([]RV, len(a))
	for i := range a {
		v[i] = r.ev(a[i], en, s)
	}
	return v
}

func (r *run) put(m mapv, k, v RV) RV {
	c := mapv{append([]RV(nil), m.k...), append([]RV(nil), m.v...)}
	for i := range c.k {
		switch q := r.eq(c.k[i], k); {
		case q == yes:
			c.v[i] = v
			return c
		case q != no:
			return q
		}
	}
	c.k, c.v = append(c.k, k), append(c.v, v)
	return c
}

func arith(op string, a, b RV) RV {
	x, ok1 := a.(*big.Int)
	y, ok2 := b.(*big.Int)
	if !ok1 || !ok2 || op == "/" {
		p, ok1 := ratOf(a)
		q, ok2 := ratOf(b)
		if !ok1 || !ok2 {
			if isUnk(a) {
				return a
			}
			if isUnk(b) {
				return b
			}
			return unk{op}
		}
		c := p.Cmp(q)
		switch op {
		case "<":
			return c < 0
		case "<=":
			return c <= 0
		case ">":
			return c > 0
		case ">=":
			return c >= 0
		case "+":
			return new(big.Rat).Add(p, q)
		case "-":
			return new(big.Rat).Sub(p, q)
		case "*":
			return new(big.Rat).Mul(p, q)
		case "/":
			if q.Sign() != 0 {
				return new(big.Rat).Quo(p, q)
			}
		}
		return unk{op}
	}
	c := x.Cmp(y)
	switch op {
	case "<":
		return c < 0
	case "<=":
		return c <= 0
	case ">":
		return c > 0
	case ">=":
		return c >= 0
	case "+":
		return new(big.Int).Add(x, y)
	case "-":
		return new(big.Int).Sub(x, y)
	case "*":
		return new(big.Int).Mul(x, y)
	}
	if y.Sign() == 0 {
		return unk{"/0"}
	}
	q, m := new(big.Int).DivMod(x, y, new(big.Int)) // 0 <= m, as in Viper
	if op == "%" {
		return m
	}
	return q
}

func (r *run) joins(op string, a, b RV) RV {
	if x, ok := a.(seqv); ok && op == "++" {
		if y, ok := b.(seqv); ok {
			return append(append(seqv{}, x...), y...)
		}
		return unk{op}
	}
	x, ok1 := a.(setv)
	y, ok2 := b.(setv)
	if !ok1 || !ok2 {
		return unk{op}
	}
	var out setv
	if op == "union" {
		out = append(out, y...)
	}
	var res RV = true
	for _, e := range x {
		q := r.in(e, seqv(y))
		if q != yes && q != no {
			return q
		}
		switch {
		case op == "union" && q == no, op == "setminus" && q == no, op == "intersection" && q == yes:
			out = append(out, e)
		case op == "subset" && q == no:
			res = false
		}
	}
	if op == "subset" {
		return res
	}
	return out
}
