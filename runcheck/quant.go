//go:build runcheck

package runcheck

import "math/big"

const maxRange = 4000

// each runs f for every value the bound variables can take. It says false
// when some may be missing.
func (r *run) each(q *Node, en env, s *state, f func(env, *Node) bool) bool {
	all := true
	var rec func(i int, en env) bool
	rec = func(i int, en env) bool {
		if i == len(q.Vars) {
			return f(en, q.A[0])
		}
		vals, whole := r.domain(q.Vars[i], q.A[0], q.Op == "exists", en, s)
		if !whole {
			all = false
		}
		for _, v := range vals {
			if !rec(i+1, en.with(q.Vars[i].Name, v)) {
				return false
			}
		}
		return true
	}
	rec(0, en)
	return all
}

// guards are the conditions a quantified body starts with.
func guards(e *Node, exists bool, out []*Node) []*Node {
	switch {
	case exists && e.Op == "&&":
		return guards(e.A[1], true, guards(e.A[0], true, out))
	case exists:
		return append(out, e)
	case e.Op == "==>":
		return guards(e.A[1], false, guards(e.A[0], true, out))
	case e.Op == "forall":
		return guards(e.A[0], false, out)
	}
	return out
}

func has(e *Node, n string) bool {
	if e == nil {
		return false
	}
	if e.Op == "id" && e.S == n {
		return true
	}
	for _, a := range e.A {
		if has(a, n) {
			return true
		}
	}
	return false
}

func (r *run) domain(v Param, body *Node, exists bool, en env, s *state) ([]RV, bool) {
	is := func(e *Node) bool { return e.Op == "id" && e.S == v.Name }
	var lo, hi *big.Int
	for _, g := range guards(body, exists, nil) {
		if g.Op == "in" && is(g.A[0]) && !has(g.A[1], v.Name) {
			switch x := r.ev(g.A[1], en, s).(type) {
			case seqv:
				return r.once(x), true
			case setv:
				return x, true
			case mapv:
				return x.k, true
			}
		}
		if g.Op == "==" {
			for i := 0; i < 2; i++ {
				if is(g.A[i]) && !has(g.A[1-i], v.Name) {
					if x := r.ev(g.A[1-i], en, s); !isUnk(x) {
						return []RV{x}, true
					}
				}
			}
		}
		op, a, b := g.Op, g.A, (*Node)(nil)
		if len(a) != 2 {
			continue
		}
		x := a[0]
		b = a[1]
		if is(b) {
			x, b = b, x
			switch op {
			case "<":
				op = ">"
			case "<=":
				op = ">="
			case ">":
				op = "<"
			case ">=":
				op = "<="
			}
		}
		if !is(x) || has(b, v.Name) {
			continue
		}
		n, ok := r.ev(b, en, s).(*big.Int)
		if !ok {
			continue
		}
		switch op {
		case "<=":
			n = new(big.Int).Add(n, big64(1))
			fallthrough
		case "<":
			if hi == nil || n.Cmp(hi) < 0 {
				hi = n
			}
		case ">":
			n = new(big.Int).Add(n, big64(1))
			fallthrough
		case ">=":
			if lo == nil || n.Cmp(lo) > 0 {
				lo = n
			}
		}
	}
	if lo != nil && hi != nil {
		var out []RV
		for i := new(big.Int).Set(lo); i.Cmp(hi) < 0; i = new(big.Int).Add(i, big64(1)) {
			if len(out) == maxRange {
				return out, false
			}
			out = append(out, i)
		}
		return out, true
	}
	switch v.T.Name {
	case "Bool":
		return []RV{true, false}, true
	case "Ref":
		out := []RV{null}
		seen := map[*ref]bool{}
		add := func(x *ref) {
			if x = x.find(); x != nil && !seen[x] {
				seen[x] = true
				out = append(out, x)
			}
		}
		for k := range s.perm {
			add(k.o)
		}
		for _, p := range s.preds {
			for _, a := range p.a {
				if x, ok := a.(*ref); ok {
					add(x)
				}
			}
		}
		for _, a := range en {
			if x, ok := a.(*ref); ok {
				add(x)
			}
		}
		return out, false
	case "Int":
		return []RV{big64(0), big64(1), big64(-1), big64(2), big64(7)}, false
	}
	return nil, false
}

func (r *run) once(q seqv) []RV {
	var out seqv
	for _, x := range q {
		if r.in(x, out) != yes {
			out = append(out, x)
		}
	}
	return out
}
