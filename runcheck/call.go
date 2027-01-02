//go:build runcheck

package runcheck

import (
	"maps"
	"math/big"
	"slices"
	"strings"
	"unicode/utf8"

	gno "github.com/gnolang/gno/gnovm/pkg/gnolang"
)

// call evaluates a function application.
func (r *run) call(e *Node, en env, s *state) RV {
	n := e.S
	if n == "perm" {
		return r.share(e.A[0], en, s)
	}
	if n == "acc" || r.p.Preds[n] != nil {
		return true
	}
	a := r.evs(e.A, en, s)
	if r.p.Ctors[n] != nil {
		return adtv{n, a}
	}
	if f := r.p.Funcs[n]; f != nil && f.HasBody {
		if r.depth > 200 {
			return unk{"deep recursion"}
		}
		r.depth++
		defer func() { r.depth-- }()
		in := env{}
		for i, p := range f.Params {
			in[p.Name] = a[i]
		}
		return r.ev(f.Body, in, s)
	}
	if n == "rlm" || n == "pctx" { // the VM knows better than a promise
		if o := r.whose(a); o != nil {
			return o
		}
	}
	if k, ok := r.key(n, a, s); ok {
		r.instantiate(n, k, a, s)
		if v, ok := r.terms[k]; ok {
			return v
		}
	}
	if v := r.known(n, a, s); v != nil {
		return v
	}
	for _, x := range a {
		if isUnk(x) {
			return x
		}
	}
	if v := r.promised(n, a, s); v != nil {
		return v
	}
	return unk{"function " + n}
}

// whose is the realm an object was made under, or without one the realm the
// function makes its own under.
func (r *run) whose(a []RV) *big.Int {
	if len(a) == 0 {
		return r.realm(r.act.Rlm)
	}
	x, _ := a[0].(*ref)
	return r.owner(x, r.st.snap)
}

// promised reads the value of a function without a body from its promise that
// "result == e": so the file writes a text constant.
func (r *run) promised(n string, a []RV, s *state) RV {
	f := r.p.Funcs[n]
	if f == nil || f.HasBody || r.depth > 200 {
		return nil
	}
	r.depth++
	defer func() { r.depth-- }()
	in := env{}
	for i, p := range f.Params {
		in[p.Name] = a[i]
	}
	for _, c := range f.Pos {
		e := c.E
		if e.Op != "==" || e.A[0].Op != "id" || e.A[0].S != "result" || strings.Contains(text(e.A[1]), "result") {
			continue
		}
		if v := r.ev(e.A[1], in, s); !isUnk(v) {
			return v
		}
	}
	return nil
}

// caller reads a field of a realm value: its address, its path or the realm
// before it. They never change, so the latest snapshot will do.
func (r *run) caller(v RV, name string) RV {
	x, ok := v.(*ref)
	if !ok || x == nil || r.st.snap == nil {
		return nil
	}
	e := r.st.snap.index()[x.find().id]
	if e == nil || e.obj == nil {
		return nil
	}
	t, _ := e.obj.T.(gno.Type)
	if t == nil {
		return nil
	}
	st, ok := gno.BaseOf(t).(*gno.StructType)
	if !ok {
		return nil
	}
	for i, f := range st.Fields {
		if string(f.Name) != name || i >= len(e.obj.F) {
			continue
		}
		vt := &Type{Name: "Seq", A: []*Type{{Name: "Int"}}}
		if name == "prev" {
			vt = &Type{Name: "Ref"}
		}
		return r.conv(r.st.snap, e.obj.F[i], vt, f.Type, nil)
	}
	return nil
}

func (r *run) share(p *Node, en env, s *state) RV {
	if p.Op == "." {
		v := r.ev(p.A[0], en, s)
		x, ok := v.(*ref)
		if !ok {
			b, box := v.(*vbox)
			if _, term := v.(app); term || box && (b.v.K == KInt || b.v.K == KBool || b.v.K == KStr) {
				return zip // a plain value in a box: nobody has a ticket for it
			}
			return unk{"perm"}
		}
		if v := s.perm[loc{x.find(), p.S}]; v != nil {
			return v
		}
		return zip
	}
	a := r.evs(p.A, en, s)
	for _, q := range s.preds {
		if q.n == p.S && r.same(q.a, a) {
			return q.p
		}
	}
	return zip
}

// law is an axiom about every application of one function.
type law struct {
	vars []string // in the order of the function's arguments
	body *Node
}

// instantiate learns what the file's axioms say of n(a), once.
func (r *run) instantiate(n, key string, a []RV, s *state) {
	if r.laws == nil {
		r.laws, r.met = map[string][]law{}, map[string]bool{}
		for _, name := range slices.Sorted(maps.Keys(r.p.Axioms)) {
			e := r.p.Axioms[name].E
			if e.Op != "forall" {
				r.learn(e, env{}, s)
				continue
			}
			if f, l, ok := lawOf(e); ok {
				r.laws[f] = append(r.laws[f], l)
			}
		}
	}
	if len(r.laws[n]) == 0 || r.met[key] {
		return
	}
	r.met[key] = true
	r.depth++ // the axiom's variables are not the method's
	defer func() { r.depth-- }()
	for _, l := range r.laws[n] {
		in := env{}
		for i, v := range l.vars {
			in[v] = a[i]
		}
		r.learn(l.body, in, s)
	}
}

// lawOf finds the application that gives every variable of an axiom a value.
func lawOf(e *Node) (f string, l law, ok bool) {
	bound := map[string]bool{}
	for _, v := range e.Vars {
		bound[v.Name] = true
	}
	body := e.A[len(e.A)-1]
	var walk func(*Node)
	walk = func(x *Node) {
		if x == nil || ok {
			return
		}
		if x.Op == "call" && len(x.A) == len(bound) {
			var vs []string
			for _, a := range x.A {
				if a.Op == "id" && bound[a.S] && !slices.Contains(vs, a.S) {
					vs = append(vs, a.S)
				}
			}
			if len(vs) == len(bound) {
				f, l, ok = x.S, law{vs, body}, true
				return
			}
		}
		for _, a := range x.A {
			walk(a)
		}
	}
	walk(body)
	return
}

// typeTag is typeOf(v), if known.
func (r *run) typeTag(v RV, s *state) *big.Int {
	if k, ok := r.key("typeOf", []RV{v}, s); ok {
		if t, ok := r.terms[k].(*big.Int); ok {
			return t
		}
	}
	t, _ := r.known("typeOf", []RV{v}, s).(*big.Int)
	return t
}

func (r *run) known(n string, a []RV, s *state) RV {
	if n == "globals" {
		return r.refOf(globalsId{})
	}
	if strings.HasPrefix(n, "glob_") && len(a) == 0 {
		s := r.act.In
		if r.act.Start { // set once, and not by an init
			s = r.act.Out
		}
		return r.global(s, strings.TrimPrefix(n, "glob_"), r.p.Funcs[n].T)
	}
	if n == "closure" || n == "gnoRetag" || strings.HasPrefix(n, "nilBox") || strings.HasPrefix(n, "box") && len(a) == 1 {
		for _, x := range a {
			if isUnk(x) {
				return x
			}
		}
		return app{n, a}
	}
	if strings.HasPrefix(n, "view") && len(a) == 1 {
		return r.view(n, a[0], s)
	}
	if strings.HasPrefix(n, "unbox") && len(a) == 1 {
		if x, ok := a[0].(app); ok && "un"+x.f == n {
			return x.a[0]
		}
	}
	switch n {
	case "frameRealmAddr":
		return r.caller(a[0], "addr")
	case "frameRealmPath":
		return r.caller(a[0], "pkgPath")
	case "frameOf":
		if x, ok := a[0].(*ref); ok && x != nil {
			return app{n, a}
		}
	case "framePrev", "frameCurrent":
		if f, ok := a[0].(app); ok && f.f == "frameOf" {
			if n == "frameCurrent" {
				return f.a[0]
			}
			return r.caller(f.a[0], "prev")
		}
	case "aloc":
		x, ok1 := a[0].(*ref)
		i, ok2 := intOf(a[1])
		if ok1 && ok2 && x.find() != nil {
			return r.aloc(x, i)
		}
	case "domain", "enum":
		if m, ok := a[0].(mapv); ok {
			if n == "enum" {
				return seqv(m.k)
			}
			return setv(m.k)
		}
	case "range":
		if m, ok := a[0].(mapv); ok {
			return setv(m.v)
		}
	case "typeOf":
		switch x := a[0].(type) {
		case *ref:
			if x == nil {
				return big64(0)
			}
		case *vbox:
			if x.v.K == KNil && x.v.T == nil {
				return big64(0)
			}
			if t := r.tagOf(x.v); t != nil {
				return t
			}
		case app:
			if t, ok := r.tags()[x.f]; ok {
				return t
			}
		}
	case "closureTag":
		if x, ok := a[0].(app); ok && x.f == "closure" {
			return x.a[0]
		}
	case "unboxInt", "unboxBool", "unboxStr":
		switch x := a[0].(type) {
		case *vbox:
			like := map[string]RV{"unboxInt": big64(0), "unboxBool": true, "unboxStr": seqv{}}[n]
			return r.unbox(x, like)
		}
	case "isNilSlice":
		if x, ok := a[0].(*ref); ok {
			if x == nil {
				return true
			}
			if h, ok := x.id.(hdr); ok {
				return h.arr == nil
			}
		}
	case "strLt":
		x, ok1 := a[0].(seqv)
		y, ok2 := a[1].(seqv)
		if ok1 && ok2 {
			for i := 0; i < len(x) && i < len(y); i++ {
				p, ok1 := x[i].(*big.Int)
				q, ok2 := y[i].(*big.Int)
				if !ok1 || !ok2 {
					return unk{"strLt"}
				}
				if c := p.Cmp(q); c != 0 {
					return c < 0
				}
			}
			return len(x) < len(y)
		}
	case "strLtIrreflF", "strLtTransF", "strLtTotalF":
		return true
	case "strEmpty":
		return seqv{}
	case "bAnd", "bOr", "bXor", "bAndNot", "bShl", "bShr", "bNot":
		x, ok := a[0].(*big.Int)
		if !ok {
			break
		}
		if n == "bNot" {
			return new(big.Int).Not(x)
		}
		y, ok := a[1].(*big.Int)
		if !ok {
			break
		}
		z := new(big.Int)
		switch n {
		case "bAnd":
			return z.And(x, y)
		case "bOr":
			return z.Or(x, y)
		case "bXor":
			return z.Xor(x, y)
		case "bAndNot":
			return z.AndNot(x, y)
		}
		if k, ok := intOf(y); ok && k >= 0 && k < 4096 {
			if n == "bShl" {
				return z.Lsh(x, uint(k))
			}
			return z.Rsh(x, uint(k))
		}
	case "runesOf":
		if b, ok := text8(a[0]); ok {
			q := seqv{}
			for _, c := range b {
				q = append(q, big64(int64(c)))
			}
			return q
		}
	case "stringOf":
		if c, ok := intOf(a[0]); ok {
			return bytesOf(string(rune(c)))
		}
		if _, ok := a[0].(*big.Int); ok {
			return bytesOf(string(utf8.RuneError))
		}
	case "encodeRunes":
		if q, ok := a[0].(seqv); ok {
			t := ""
			for _, c := range q {
				k, ok := intOf(c)
				if !ok {
					return unk{n}
				}
				t += string(rune(k))
			}
			return bytesOf(t)
		}
	}
	return nil
}

// tagOf is the tag the file gives the type of a value in one of the VM's
// interfaces: by its kind, or by the box function its name is in.
func (r *run) tagOf(v Val) *big.Int {
	switch t := v.T.(type) {
	case gno.PrimitiveType:
		return r.tags()[map[gno.PrimitiveType]string{gno.IntType: "boxInt", gno.BoolType: "boxBool", gno.StringType: "boxStr"}[t]]
	case *gno.DeclaredType:
		for f, tag := range r.tags() {
			if strings.HasSuffix(f, "_"+string(t.Name)) && t.PkgPath == r.act.Pkg {
				return tag
			}
		}
	}
	return nil
}

// tags reads which type tag each box function gives from the file's axioms.
func (r *run) tags() map[string]*big.Int {
	if r.boxes != nil {
		return r.boxes
	}
	r.boxes = map[string]*big.Int{}
	var walk func(*Node)
	walk = func(e *Node) {
		if e == nil {
			return
		}
		if e.Op == "==" && e.A[0].Op == "call" && e.A[0].S == "typeOf" && e.A[0].A[0].Op == "call" {
			if v, ok := r.ev(e.A[1], env{}, r.st).(*big.Int); ok {
				r.boxes[e.A[0].A[0].S] = v
			}
		}
		for _, a := range e.A {
			walk(a)
		}
	}
	for _, c := range r.p.Axioms {
		walk(c.E)
	}
	return r.boxes
}

func text8(v RV) (string, bool) {
	q, ok := v.(seqv)
	if !ok {
		return "", false
	}
	b := make([]byte, len(q))
	for i, x := range q {
		n, ok := intOf(x)
		if !ok {
			return "", false
		}
		b[i] = byte(n)
	}
	return string(b), true
}

func (r *run) view(n string, v RV, s *state) RV {
	x, ok := v.(*ref)
	if !ok {
		return v
	}
	f := "elem_" + strings.TrimPrefix(n, "view")
	if x.find() == nil {
		return unk{"view of null"}
	}
	l, ok1 := intOf(r.read(s, x, "slice_len"))
	o, ok2 := intOf(r.read(s, x, "slice_off"))
	arr, ok3 := r.read(s, x, "slice_arr").(*ref)
	if !ok1 || !ok2 || !ok3 || l > maxRange {
		return unk{"view"}
	}
	q := make(seqv, 0, max(l, 0))
	for i := 0; i < l; i++ {
		q = append(q, r.read(s, r.aloc(arr, o+i), f))
	}
	return q
}
