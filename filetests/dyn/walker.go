package main

import (
	"fmt"

	gno "github.com/gnolang/gno/gnovm/pkg/gnolang"
)

// walkGraph indexes the object store the way the brief describes: an object
// is a unit with the heap item that holds it, and its realm is the PkgID it
// was allocated under (owner chains fall back when a PkgID is unstamped).
type walkGraph struct {
	st    gno.TransactionStore
	paths map[string]string
}

func newWalkGraph(st gno.TransactionStore, paths []string) *walkGraph {
	w := &walkGraph{st: st, paths: map[string]string{}}
	for _, p := range paths {
		w.paths[pkgKey(gno.PkgIDFromPkgPath(p))] = p
	}
	return w
}

func pkgKey(pid gno.PkgID) string {
	k, _ := pid.MarshalAmino()
	return k
}

func (w *walkGraph) obj(oid gno.ObjectID) (o gno.Object) {
	if oid.IsZero() {
		return nil
	}
	defer func() {
		if recover() != nil {
			o = nil
		}
	}()
	return w.st.GetObjectSafe(oid)
}

func (w *walkGraph) realmPath(pid gno.PkgID) string {
	if !pid.IsRealmPkg() {
		return ""
	}
	if p, ok := w.paths[pkgKey(pid)]; ok {
		return p
	}
	return "pkg:" + pkgKey(pid)[:12]
}

// realmOf follows the owner chain first (a foreign-typed field inside an own
// struct is owned by the own struct), then falls back to the allocation PkgID.
func (w *walkGraph) realmOf(o gno.Object) string {
	if o == nil {
		return ""
	}
	seen := map[gno.ObjectID]bool{}
	cur := o
	for i := 0; i < 10; i++ {
		oid := cur.GetOwnerID()
		if oid.IsZero() || seen[oid] {
			break
		}
		seen[oid] = true
		cur = w.obj(oid)
		if cur == nil {
			break
		}
		if r := w.realmPath(cur.GetObjectID().PkgID); r != "" {
			return r
		}
	}
	if r := w.realmPath(o.GetObjectID().PkgID); r != "" {
		return r
	}
	if hi, ok := o.(*gno.HeapItemValue); ok {
		return w.realmOfValue(hi.Value)
	}
	return ""
}

func (w *walkGraph) realmOfValue(tv gno.TypedValue) string {
	if o, ok := tv.V.(gno.Object); ok {
		return w.realmOf(o)
	}
	if rv, ok := tv.V.(gno.RefValue); ok && rv.PkgPath != "" {
		return rv.PkgPath
	}
	return ""
}

// unitOf collapses an object with the heap item that holds it: static
// witnesses may name either side of that pair.
func (w *walkGraph) unitOf(o gno.Object) gno.ObjectID {
	oid := o.GetObjectID()
	if _, ok := o.(*gno.HeapItemValue); ok {
		return oid
	}
	owner := w.obj(o.GetOwnerID())
	if hi, ok := owner.(*gno.HeapItemValue); ok {
		if ho, ok := hi.Value.V.(gno.Object); ok && ho.GetObjectID() == oid {
			return hi.GetObjectID()
		}
	}
	return oid
}

func (w *walkGraph) unitRealm(uid gno.ObjectID) string {
	return w.realmOf(w.obj(uid))
}

// unitPath renders a unit for a report line: its realm as the prefix.
func (w *walkGraph) unitPath(uid gno.ObjectID) string {
	o := w.obj(uid)
	if o == nil {
		return uid.String()
	}
	r := w.realmOf(o)
	if r == "" {
		r = pkgKey(uid.PkgID)
	}
	return r + ":" + uid.String()
}

type step struct {
	tv   gno.TypedValue
	step string
}

func (w *walkGraph) walk(tv gno.TypedValue, path string, visit func(gno.Object, gno.ObjectID, string)) {
	type item struct {
		tv   gno.TypedValue
		path string
	}
	q := []item{{tv, path}}
	seen := map[gno.ObjectID]bool{}
	for len(q) > 0 {
		it := q[0]
		q = q[1:]
		if o, ok := it.tv.V.(gno.Object); ok {
			oid := o.GetObjectID()
			if seen[oid] {
				continue
			}
			seen[oid] = true
			visit(o, oid, it.path)
		}
		for _, ch := range w.children(it.tv) {
			q = append(q, item{ch.tv, it.path + ch.step})
		}
	}
}

func (w *walkGraph) children(tv gno.TypedValue) []step {
	var out []step
	switch v := tv.V.(type) {
	case *gno.HeapItemValue:
		out = append(out, step{v.Value, ""})
	case gno.PointerValue:
		out = append(out, w.pointerSteps(v)...)
	case *gno.PointerValue:
		out = append(out, w.pointerSteps(*v)...)
	case gno.RefValue:
		if !v.ObjectID.IsZero() {
			if o := w.obj(v.ObjectID); o != nil {
				out = append(out, step{gno.TypedValue{V: o}, "[*]"})
			}
		}
	case *gno.SliceValue:
		if o := w.baseObject(v.Base); o != nil {
			out = append(out, step{gno.TypedValue{V: o}, "[*]"})
		}
	case *gno.StructValue:
		names := structFields(tv.T)
		for i := range v.Fields {
			s := fmt.Sprintf(".%d", i)
			if i < len(names) && names[i] != "" {
				s = "." + names[i]
			}
			out = append(out, step{v.Fields[i], s})
		}
	case *gno.ArrayValue:
		for i := range v.List {
			out = append(out, step{v.List[i], "[*]"})
		}
	case *gno.MapValue:
		if v.List != nil {
			for it := v.List.Head; it != nil; it = it.Next {
				out = append(out, step{it.Key, "[*]"}, step{it.Value, "[*]"})
			}
		}
	case *gno.FuncValue:
		for i := range v.Captures {
			out = append(out, step{v.Captures[i], ""})
		}
	case *gno.BoundMethodValue:
		out = append(out, step{v.Receiver, ""})
		if v.Func != nil {
			out = append(out, step{gno.TypedValue{V: v.Func}, ""})
		}
	case *gno.Block:
		for i := range v.Values {
			out = append(out, step{v.Values[i], ""})
		}
	case *gno.PackageValue:
		out = append(out, w.valueStep(v.Block, ""))
	}
	return out
}

func (w *walkGraph) pointerSteps(v gno.PointerValue) []step {
	var out []step
	if v.TV != nil {
		out = append(out, step{*v.TV, "[*]"})
	}
	if o := w.baseObject(v.Base); o != nil {
		out = append(out, step{gno.TypedValue{V: o}, "[*]"})
	}
	return out
}

func (w *walkGraph) valueStep(v gno.Value, st string) step {
	return step{gno.TypedValue{V: v}, st}
}

func (w *walkGraph) baseObject(v gno.Value) gno.Object {
	switch b := v.(type) {
	case nil:
		return nil
	case gno.RefValue:
		return w.obj(b.ObjectID)
	case gno.Object:
		return b
	}
	return nil
}

func structFields(t gno.Type) []string {
	st := structTypeOf(t)
	if st == nil {
		return nil
	}
	out := make([]string, len(st.Fields))
	for i, f := range st.Fields {
		out[i] = string(f.Name)
	}
	return out
}

func structTypeOf(t gno.Type) *gno.StructType {
	switch tt := t.(type) {
	case *gno.StructType:
		return tt
	case *gno.DeclaredType:
		return structTypeOf(tt.Base)
	case *gno.PointerType:
		return structTypeOf(tt.Elt)
	}
	return nil
}
