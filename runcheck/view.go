//go:build runcheck

package runcheck

import (
	"fmt"
	"math/big"
	"strings"

	gno "github.com/gnolang/gno/gnovm/pkg/gnolang"
)

// RV is a value of the runner: *big.Int, bool, *big.Rat, *ref, seqv, mapv,
// setv, adtv, app, *vbox or unk.
type RV any

type (
	seqv []RV
	setv []RV
	mapv struct{ k, v []RV }
	adtv struct {
		c string
		a []RV
	}
	app struct { // a function nobody defines, applied
		f string
		a []RV
	}
	vbox struct { // a value the VM holds in an interface
		v Val
	}
	unk struct{ why string } // not known; it can hide a mistake, never make one
)

// ref is a Viper reference. id names what it is in the VM; nil: made by the
// runner and not met in the VM yet.
type ref struct {
	id    any
	to    *ref // merged into
	cells map[int]*ref
	n     int
	taken bool // a reference the runner made is this one
}

// hdr is a slice value: Viper gives it a reference, the VM does not.
type hdr struct {
	arr           any
	off, len, cap int
}

type globalsId struct{}

func (r *ref) find() *ref {
	for r != nil && r.to != nil {
		r = r.to
	}
	return r
}

var null = (*ref)(nil)

func iface(t any) bool {
	g, ok := t.(gno.Type)
	if !ok || g == nil {
		return false
	}
	_, ok = gno.BaseOf(g).(*gno.InterfaceType)
	return ok
}

// entry is what a snapshot holds at one place.
type entry struct {
	rlm    string
	val    Val
	static any
	has    bool
	obj    *Obj
}

func (s *Snap) madeBy(id any) string {
	if e := s.index()[id]; e != nil {
		return e.rlm
	}
	return ""
}

func (s *Snap) index() map[any]*entry {
	if s.idx != nil {
		return s.idx
	}
	m := map[any]*entry{}
	get := func(k any) *entry {
		e := m[k]
		if e == nil {
			e = &entry{}
			m[k] = e
		}
		return e
	}
	put := func(k any, v Val, t any) {
		e := get(k)
		if e.has && t == nil {
			return
		}
		e.val, e.static, e.has = v, t, true
	}
	for id, o := range s.Objs {
		c := s.Canon(id)
		switch id.(type) {
		case Place:
			put(c, o.F[0], nil)
		case *gno.StructValue:
			get(c).obj = o
			var fs []gno.FieldType
			if t, ok := o.T.(gno.Type); ok {
				if st, ok := gno.BaseOf(t).(*gno.StructType); ok {
					fs = st.Fields
				}
			}
			for i, f := range o.F {
				var t any
				if i < len(fs) {
					t = fs[i].Type
				}
				put(Place{c, i}, f, t)
			}
		case *gno.ArrayValue:
			get(c).obj = o
			for i, f := range o.F {
				put(Place{c, i}, f, o.T)
			}
		default:
			get(c).obj = o
		}
	}
	for id, o := range s.Rlm {
		get(s.Canon(id)).rlm = o
	}
	s.idx = m
	return m
}

func (r *run) refOf(id any) *ref {
	if x := r.refs[id]; x != nil {
		return x.find()
	}
	r.nrefs++
	x := &ref{id: id, n: r.nrefs}
	r.refs[id] = x
	return x
}

func (r *run) aloc(a *ref, i int) *ref {
	a = a.find()
	if a == nil {
		return nil
	}
	if a.id != nil {
		return r.refOf(Place{a.id, i})
	}
	if c := a.cells[i]; c != nil {
		return c.find()
	}
	if a.cells == nil {
		a.cells = map[int]*ref{}
	}
	c := r.fresh()
	a.cells[i] = c
	return c
}

func (r *run) fresh() *ref {
	r.nrefs++
	return &ref{n: r.nrefs}
}

func bytesOf(s string) seqv {
	q := make(seqv, len(s))
	for i := range q {
		q[i] = big64(int64(s[i]))
	}
	return q
}

// conv reads a VM value as the Viper type vt. static is the declared type of
// the place at it was read from.
func (r *run) conv(s *Snap, v Val, vt *Type, static, at any) RV {
	if v.K == KOther || v.K == KNil && v.T == nil && !iface(static) {
		return unk{"a value the VM has not set"}
	}
	if v.K == KNil && v.T == nil {
		return null
	}
	bad := unk{fmt.Sprintf("a %v read as %s", v.T, vt)}
	if vt.Name == "Ref" && iface(static) {
		if v.K == KPtr {
			return r.refOf(s.Canon(v.Id))
		}
		return &vbox{v}
	}
	switch vt.Name {
	case "Int":
		if v.K == KInt {
			return v.I
		}
	case "Bool":
		if v.K == KBool {
			return v.B
		}
	case "Seq":
		if v.K == KStr {
			return bytesOf(v.S)
		}
		if v.K == KArray {
			o := s.Objs[v.Id]
			if o == nil {
				return bad
			}
			q := make(seqv, len(o.F))
			for i := range q {
				q[i] = r.conv(s, o.F[i], vt.A[0], o.T, Place{s.Canon(v.Id), i})
			}
			return q
		}
	case "Map":
		if v.K == KNil {
			return mapv{}
		}
		if v.K == KMap {
			return r.convMap(s, v, vt)
		}
	case "Ref":
		t, _ := v.T.(gno.Type)
		if t == nil {
			return bad
		}
		switch gno.BaseOf(t).(type) {
		case *gno.PointerType, *gno.FuncType, *gno.MapType:
			if v.K == KNil {
				return null
			}
			return r.refOf(s.Canon(v.Id))
		case *gno.SliceType:
			if v.K == KNil {
				return r.refOf(hdr{})
			}
			return r.refOf(hdr{s.Canon(v.Id), v.Off, v.Len, v.Cap})
		}
		if at != nil {
			return r.refOf(at)
		}
		if v.K == KStruct || v.K == KArray {
			return r.refOf(s.Canon(v.Id))
		}
	default:
		c := r.p.Ctors[vt.Name+"_mk"]
		if v.K != KStruct || c == nil {
			return bad
		}
		o := s.Objs[v.Id]
		if o == nil {
			return bad
		}
		a := adtv{c: c.Name}
		for _, p := range c.Params {
			i, ft := field(o, p.Name)
			if i < 0 {
				a.a = append(a.a, unk{"field " + p.Name})
				continue
			}
			a.a = append(a.a, r.conv(s, o.F[i], p.T, ft, Place{s.Canon(v.Id), i}))
		}
		return a
	}
	return bad
}

func (r *run) convMap(s *Snap, v Val, vt *Type) RV {
	o := s.Objs[v.Id]
	t, _ := v.T.(gno.Type)
	if o == nil || t == nil || len(vt.A) != 2 {
		return unk{"a map"}
	}
	mt := gno.BaseOf(t).(*gno.MapType)
	var m mapv
	for i := 0; i+1 < len(o.F); i += 2 {
		m.k = append(m.k, r.conv(s, o.F[i], vt.A[0], mt.Key, nil))
		m.v = append(m.v, r.conv(s, o.F[i+1], vt.A[1], mt.Value, Place{v.Id, i + 1}))
	}
	return m
}

// owner numbers the realm x was made under, as the VM has it; nil: not known.
func (r *run) owner(x *ref, s *Snap) *big.Int {
	if x = x.find(); x == nil || x.id == nil || s == nil {
		return nil
	}
	id := x.id
	if h, ok := id.(hdr); ok {
		id = h.arr
	}
	if _, ok := id.(globalsId); ok {
		return big64(1)
	}
	for id != nil {
		if o := s.madeBy(id); o != "" {
			return r.realm(o)
		}
		p, ok := id.(Place)
		if !ok {
			break
		}
		id = p.Base
	}
	return nil
}

// realm is the file's number for a realm; one it does not name gets its own.
func (r *run) realm(id string) *big.Int {
	if id == "" {
		return nil
	}
	if r.realms == nil {
		r.realms = map[string]int{}
		for p, n := range r.p.Realms {
			r.realms[gno.PkgIDFromPkgPath(p).String()] = n
		}
	}
	n, ok := r.realms[id]
	if !ok {
		n = 1000 + len(r.realms)
		r.realms[id] = n
	}
	return big64(int64(n))
}

// field finds the field of a struct that a Viper field name ends with.
func field(o *Obj, name string) (int, any) {
	t, _ := o.T.(gno.Type)
	if t == nil {
		return -1, nil
	}
	st, ok := gno.BaseOf(t).(*gno.StructType)
	if !ok {
		return -1, nil
	}
	best, bi := "", -1
	for i, f := range st.Fields {
		if n := "_" + string(f.Name); strings.HasSuffix(name, n) && len(n) > len(best) {
			best, bi = n, i
		}
	}
	if bi < 0 {
		return -1, nil
	}
	return bi, st.Fields[bi].Type
}

// load reads x.f from a snapshot.
func (r *run) load(s *Snap, x *ref, f string) RV {
	vt := r.p.Fields[f]
	if vt == nil {
		return unk{"no field " + f}
	}
	if x.id == nil {
		return unk{"unset " + f}
	}
	if h, ok := x.id.(hdr); ok {
		switch f {
		case "slice_arr":
			if h.arr == nil {
				return r.refOf("no array")
			}
			return r.refOf(h.arr)
		case "slice_off":
			return big64(int64(h.off))
		case "slice_len":
			return big64(int64(h.len))
		case "slice_cap":
			return big64(int64(h.cap))
		}
		return unk{"slice ." + f}
	}
	if _, ok := x.id.(globalsId); ok {
		return r.global(s, strings.TrimPrefix(f, "glob_"), vt)
	}
	e := s.index()[x.id]
	if e == nil {
		return unk{"not reached in the VM: ." + f}
	}
	switch {
	case strings.HasPrefix(f, "ptr_"), strings.HasPrefix(f, "elem_"):
		if !e.has {
			return unk{"no value ." + f}
		}
		return r.conv(s, e.val, vt, e.static, x.id)
	case strings.HasPrefix(f, "map_"):
		if m, ok := x.id.(*gno.MapValue); ok && e.obj != nil {
			return r.convMap(s, Val{K: KMap, T: e.obj.T, Id: m}, vt)
		}
		return unk{"map ." + f}
	}
	if e.obj == nil {
		return unk{"no struct ." + f}
	}
	i, ft := field(e.obj, f)
	if i < 0 || i >= len(e.obj.F) {
		return unk{"no field ." + f}
	}
	if vt.Name == "Ref" && r.p.Celled[f] && !pointsToPlain(ft) {
		return r.refOf(Place{x.id, i})
	}
	return r.conv(s, e.obj.F[i], vt, ft, Place{x.id, i})
}

func (r *run) global(s *Snap, n string, vt *Type) RV {
	v, ok := s.Globals[n]
	if !ok && s == r.act.In && r.act.Start && vt.Name == "Ref" { // not set yet
		if v, ok := r.act.Out.Globals[n]; ok && v.K == KStruct { // but it has its place
			return r.conv(r.act.Out, v, vt, r.act.Out.Static["."+n], r.act.Out.Canon(r.act.Out.At["."+n]))
		}
	}
	if !ok {
		return unk{"package variable " + n}
	}
	return r.conv(s, v, vt, s.Static["."+n], s.Canon(s.At["."+n]))
}

func ratOf(v RV) (*big.Rat, bool) {
	switch x := v.(type) {
	case *big.Rat:
		return x, true
	case *big.Int:
		return new(big.Rat).SetInt(x), true
	}
	return nil, false
}

func show(v RV) string {
	switch x := v.(type) {
	case *ref:
		if x == nil {
			return "null"
		}
		return fmt.Sprintf("o%d", x.find().n)
	case *big.Int:
		return x.String()
	case *big.Rat:
		return x.RatString()
	case unk:
		return "?(" + x.why + ")"
	case seqv:
		t := make([]string, len(x))
		txt := len(x) > 0
		b := []byte{}
		for i, e := range x {
			t[i] = show(e)
			if n, ok := e.(*big.Int); ok && n.IsInt64() && n.Int64() >= 32 && n.Int64() < 127 {
				b = append(b, byte(n.Int64()))
			} else {
				txt = false
			}
		}
		if txt {
			return fmt.Sprintf("%q", b)
		}
		return "[" + strings.Join(t, " ") + "]"
	case adtv:
		return x.c + show(seqv(x.a))
	case app:
		return x.f + show(seqv(x.a))
	case mapv:
		var t []string
		for i := range x.k {
			t = append(t, show(x.k[i])+":"+show(x.v[i]))
		}
		return "{" + strings.Join(t, " ") + "}"
	case *vbox:
		return fmt.Sprintf("box %v", x.v.T)
	}
	return fmt.Sprint(v)
}

// pointsToPlain: a field of this type is read as x.f.ptr_T without a cell too.
func pointsToPlain(t any) bool {
	g, ok := t.(gno.Type)
	if !ok {
		return true
	}
	p, ok := gno.BaseOf(g).(*gno.PointerType)
	if !ok {
		return false
	}
	_, st := gno.BaseOf(p.Elt).(*gno.StructType)
	return !st
}
