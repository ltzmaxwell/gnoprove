//go:build runcheck

package runcheck

import (
	"bytes"
	"fmt"
	"io"
	"maps"
	"math/big"
	"os"
	"path/filepath"
	"slices"
	"strings"

	gno "github.com/gnolang/gno/gnovm/pkg/gnolang"
	"github.com/gnolang/gno/gnovm/pkg/packages"
	"github.com/gnolang/gno/gnovm/pkg/test"
)

// Limits: past them an activation is dropped and counted, never guessed.
const (
	maxActs  = 12    // recorded runs of one function
	maxKids  = 80    // calls inside one run
	maxCells = 20000 // values in one snapshot
)

type frame struct {
	idx   int // its place in m.Frames
	block int // its first block
	act   *Act
}

type recorder struct {
	own   map[any]Place // where each struct or array value was last seen
	want  func(pkg string) bool
	m     *gno.Machine
	stack []frame
	count map[string]int
	acts  []*Act
	Drop  int
	at    gno.Node // the call a snapshot is taken after
	names map[gno.BlockNode]map[string]bool
	start map[string]*Act // by package: its start values and init functions
	of    *gno.PackageValue
}

func (r *recorder) ours(fv *gno.FuncValue) bool {
	return r.want(fv.PkgPath) && !strings.HasSuffix(string(fv.FileName), "_test.gno")
}

// starting is the run that m's calls belong to while a package starts: nothing
// of a test lies below them then. A package loaded again starts anew.
func (r *recorder) starting(m *gno.Machine) *Act {
	pv := m.Package
	if low := m.Frames[0].Func; pv == nil || !r.want(pv.PkgPath) || !r.ours(low) && low.PkgPath != ".uverse" {
		return nil
	}
	if r.of != pv {
		r.of = pv
		r.begin(pv.PkgPath)
	}
	return r.start[pv.PkgPath]
}

func (r *recorder) begin(pkg string) *Act {
	a := &Act{Pkg: pkg, Fn: "init", Start: true, In: newSnap()}
	if old := r.start[pkg]; old != nil {
		r.acts = slices.DeleteFunc(r.acts, func(x *Act) bool { return x == old })
	}
	if r.start == nil {
		r.start = map[string]*Act{}
	}
	r.start[pkg] = a
	r.acts = append(r.acts, a)
	return a
}

// hook runs at the end of a call's entry (leave false) and just before its
// frame is popped by a return (leave true). A frame that vanished between two
// events was left by a panic.
func (r *recorder) hook(m *gno.Machine, leave bool) {
	if m != r.m {
		r.m, r.stack = m, nil
	}
	i := len(m.Frames) - 1
	fr := &m.Frames[i]
	for n := len(r.stack); n > 0 && (r.stack[n-1].idx > i || !leave && r.stack[n-1].idx == i); n = len(r.stack) {
		if a := r.stack[n-1].act; a != nil {
			a.Panicked, a.Why = true, why(m)
		}
		r.stack = r.stack[:n-1]
	}
	var parent *Act
	if !leave {
		start := r.starting(m)
		if n := len(r.stack); n > 0 {
			parent = r.stack[n-1].act
		} else if i == 0 {
			parent = start
		}
		f := frame{idx: i, block: fr.NumBlocks}
		name := funcName(fr.Func)
		if i == 0 && start != nil && strings.HasPrefix(name, "init.") {
			f.act = start // the translation writes the bodies one after the other
			r.stack = append(r.stack, f)
			return
		}
		if r.ours(fr.Func) && fr.Func.NativePkg == "" {
			key := fr.Func.PkgPath + "." + name
			if r.count[key]++; r.count[key] <= maxActs {
				f.act = &Act{Pkg: fr.Func.PkgPath, Fn: name, Line: funcLine(m, fr.Func), Parent: parent}
				for _, p := range fr.Func.GetType(m.Store).Params {
					f.act.Params = append(f.act.Params, string(p.Name))
				}
				if m.Realm != nil {
					f.act.Rlm = m.Realm.ID.String()
				}
				f.act.In = r.snap(m, f.act, f.block, len(m.Blocks))
				r.acts = append(r.acts, f.act)
				if start == nil {
					r.started(f.act)
				}
			}
		}
		r.stack = append(r.stack, f)
		return
	}
	n := len(r.stack)
	if n == 0 || r.stack[n-1].idx != i {
		return
	}
	top := r.stack[n-1]
	r.stack = r.stack[:n-1]
	from := len(m.Blocks)
	if n > 1 {
		parent, from = r.stack[n-2].act, r.stack[n-2].block
	} else if i == 0 {
		if parent = r.starting(m); parent == top.act {
			return // an init: the package's first user sees what it left
		}
	}
	if m.Exception != nil && m.Exception != fr.LastException { // it leaves by a panic
		if top.act != nil {
			top.act.Panicked, top.act.Why = true, why(m)
		}
		return
	}
	var rt []any
	for _, t := range fr.Func.GetType(m.Store).Results {
		rt = append(rt, t.Type)
	}
	nres := len(rt)
	if a := top.act; a != nil {
		a.Out = r.snap(m, a, top.block, len(m.Blocks))
		a.Res, a.ResT = r.results(m, a.Out, nres), rt
		a.Done = true
	}
	if parent != nil && !parent.Cut {
		if len(parent.Kids) == maxKids {
			parent.Cut = true
			return
		}
		k := &Kid{Pkg: fr.Func.PkgPath, Fn: funcName(fr.Func), Act: top.act, Defer: fr.IsDefer, Native: fr.Func.PkgPath == ".uverse"}
		r.at = nil
		if !fr.IsDefer {
			r.at = fr.Source
		}
		k.After = r.snap(m, parent, from, fr.NumBlocks)
		r.at = nil
		k.Res, k.ResT = r.results(m, k.After, nres), rt
		if call, ok := fr.Source.(*gno.CallExpr); ok && k.Native && k.Fn == "append" && !call.Varg {
			k.More = len(call.Args) - 2
		}
		parent.Kids = append(parent.Kids, k)
	}
}

// started: the first call from outside sees what the start has left.
func (r *recorder) started(a *Act) {
	s := r.start[a.Pkg]
	if s == nil {
		s = r.begin(a.Pkg)
	}
	if !s.Done {
		s.Done, s.Out = true, a.In
	}
}

func funcName(fv *gno.FuncValue) string {
	n := string(fv.Name)
	if fv.IsClosure || n == "" {
		return "func"
	}
	if fv.IsMethod {
		if ft, ok := fv.Type.(*gno.FuncType); ok && len(ft.Params) > 0 {
			t := ft.Params[0].Type
			if p, ok := t.(*gno.PointerType); ok {
				t = p.Elt
			}
			if d, ok := t.(*gno.DeclaredType); ok {
				return string(d.Name) + "." + n
			}
		}
	}
	return n
}

func funcLine(m *gno.Machine, fv *gno.FuncValue) int {
	if s := fv.GetSource(m.Store); s != nil {
		return s.GetLine()
	}
	return 0
}

func (r *recorder) results(m *gno.Machine, s *Snap, n int) []Val {
	c := &copier{s: s, st: m.Store}
	var out []Val
	for _, tv := range m.Values[len(m.Values)-n:] {
		out = append(out, c.val(tv))
	}
	maps.Copy(r.own, s.Own) // the caller may keep only the address of a field
	return out
}

func newSnap() *Snap {
	return &Snap{Objs: map[any]*Obj{}, Locals: map[string]Val{}, Globals: map[string]Val{}, Twice: map[string]bool{},
		At: map[string]Place{}, Static: map[string]any{}, Own: map[any]Place{}, Rlm: map[any]string{}}
}

// snap copies what the blocks of one frame and the package variables reach.
func (r *recorder) snap(m *gno.Machine, a *Act, from, to int) *Snap {
	s := newSnap()
	c := &copier{s: s, st: m.Store, call: r.at}
	if from < len(m.Blocks) {
		if src := m.Blocks[from].GetSource(m.Store); src != nil {
			maps.Copy(s.Twice, r.reused(src))
		}
	}
	for i := from; i < to && i < len(m.Blocks); i++ {
		b := m.Blocks[i]
		if b.GetSource(m.Store) == nil {
			continue
		}
		c.block(b, s.Locals, s.Twice)
	}
	if pv := m.Store.GetPackage(a.Pkg, false); pv != nil {
		c.block(pv.GetBlock(m.Store), s.Globals, nil)
	}
	if c.n > maxCells {
		a.Cut = true
	}
	// A struct reached only through a pointer to its field sits where it was,
	// unless another value is there now.
	if r.own == nil {
		r.own = map[any]Place{}
	}
	for v, p := range r.own {
		if _, ok := s.Own[v]; !ok && s.Objs[p] == nil && s.Objs[p.Base] == nil {
			s.Own[v] = p
		}
	}
	maps.Copy(r.own, s.Own)
	return s
}

// reused lists the names that two scopes of a function declare: a slot of one
// may be read for the other.
func (r *recorder) reused(fn gno.BlockNode) map[string]bool {
	if d, ok := r.names[fn]; ok {
		return d
	}
	seen, twice := map[string]bool{}, map[string]bool{}
	gno.Transcribe(fn, func(_ []gno.Node, _ gno.TransField, _ int, n gno.Node, st gno.TransStage) (gno.Node, gno.TransCtrl) {
		if b, ok := n.(gno.BlockNode); ok && st == gno.TRANS_ENTER {
			for _, x := range b.GetBlockNames() {
				twice[string(x)] = seen[string(x)]
				seen[string(x)] = true
			}
		}
		return n, gno.TRANS_CONTINUE
	})
	if r.names == nil {
		r.names = map[gno.BlockNode]map[string]bool{}
	}
	r.names[fn] = twice
	return twice
}

type copier struct {
	s  *Snap
	st gno.Store
	n  int

	call gno.Node
}

// later reports that a name's declaration holds the call or comes after it: in
// a loop its slot is of an earlier turn, or already cleared for this one.
func (c *copier) later(src []gno.NameSource, i int) bool {
	if c.call == nil || i >= len(src) {
		return false
	}
	var at gno.Node
	switch d := src[i].Origin.(type) {
	case *gno.AssignStmt, *gno.ValueDecl:
		at = d
	default:
		return false
	}
	call, decl := c.call.GetSpan(), at.GetSpan()
	return !call.IsZero() && !decl.IsZero() && call.Pos.Compare(decl.End) < 0
}

func (c *copier) block(b *gno.Block, to map[string]Val, twice map[string]bool) {
	src := b.GetSource(c.st)
	c.owner(b)
	names, types, from := src.GetBlockNames(), src.GetStaticBlock().Types, src.GetNameSources()
	for i, n := range names {
		if i >= len(b.Values) || n == "_" || twice != nil && c.later(from, i) {
			continue
		}
		at := Place{b, i}
		v := c.at(b.Values[i], at)
		if h, ok := v.Cell.(*gno.HeapItemValue); ok {
			at = Place{h, 0}
		}
		if v.K == KFunc && twice == nil {
			if _, ok := v.Id.(*gno.FuncValue); ok && !v.Id.(*gno.FuncValue).IsClosure && string(v.Id.(*gno.FuncValue).Name) == string(n) {
				continue // a declared function, not a variable
			}
		}
		if _, ok := to[string(n)]; ok && twice != nil {
			twice[string(n)] = true
		}
		to[string(n)] = v
		key := string(n)
		if twice == nil {
			key = "." + key // a package variable
		}
		c.s.At[key] = at
		if i < len(types) {
			c.s.Static[key] = types[i]
		}
	}
}

func big64(i int64) *big.Int { return big.NewInt(i) }

// at reads a value and notes where it sits.
func (c *copier) at(tv gno.TypedValue, p Place) Val {
	v := c.val(tv)
	if v.Cell == nil && (v.K == KStruct || v.K == KArray) {
		c.s.Own[v.Id] = p
	}
	return v
}

func (c *copier) val(tv gno.TypedValue) Val {
	c.n++
	if tv.T == nil {
		return Val{K: KNil}
	}
	if h, ok := tv.V.(*gno.HeapItemValue); ok {
		if tv.T.Kind() == gno.HeapItemKind { // a captured or address-taken variable
			v := c.at(h.Value, Place{h, 0})
			v.Cell = h
			c.cell(Place{h, 0}, v)
			c.owner(h)
			return v
		}
	}
	if ref, ok := tv.V.(gno.RefValue); ok {
		tv.V = c.st.GetObject(ref.ObjectID).(gno.Value)
	}
	v := Val{T: tv.T}
	switch b := gno.BaseOf(tv.T).(type) {
	case gno.PrimitiveType:
		switch tv.T.Kind() {
		case gno.BoolKind:
			v.K, v.B = KBool, tv.GetBool()
		case gno.StringKind:
			v.K, v.S = KStr, tv.GetString()
		case gno.IntKind:
			v.K, v.I = KInt, big64(tv.GetInt())
		case gno.Int8Kind:
			v.K, v.I = KInt, big64(int64(tv.GetInt8()))
		case gno.Int16Kind:
			v.K, v.I = KInt, big64(int64(tv.GetInt16()))
		case gno.Int32Kind:
			v.K, v.I = KInt, big64(int64(tv.GetInt32()))
		case gno.Int64Kind:
			v.K, v.I = KInt, big64(tv.GetInt64())
		case gno.UintKind:
			v.K, v.I = KInt, new(big.Int).SetUint64(tv.GetUint())
		case gno.Uint8Kind:
			if d, ok := tv.V.(gno.DataByteValue); ok {
				v.K, v.I = KInt, big64(int64(d.GetByte()))
			} else {
				v.K, v.I = KInt, big64(int64(tv.GetUint8()))
			}
		case gno.Uint16Kind:
			v.K, v.I = KInt, big64(int64(tv.GetUint16()))
		case gno.Uint32Kind:
			v.K, v.I = KInt, big64(int64(tv.GetUint32()))
		case gno.Uint64Kind:
			v.K, v.I = KInt, new(big.Int).SetUint64(tv.GetUint64())
		}
	case *gno.PointerType:
		p, ok := tv.V.(gno.PointerValue)
		if !ok {
			v.K = KNil
			return v
		}
		p.GetBase(c.st)
		return c.pointer(v, p)
	case *gno.SliceType:
		s, ok := tv.V.(*gno.SliceValue)
		if !ok || s.GetBase(c.st) == nil {
			v.K = KNil
			return v
		}
		a := s.GetBase(c.st)
		c.array(a, b.Elt)
		v.K, v.Id, v.Off, v.Len, v.Cap = KSlice, a, s.Offset, s.Length, s.Maxcap
	case *gno.ArrayType:
		a, ok := tv.V.(*gno.ArrayValue)
		if ok {
			c.array(a, b.Elt)
			v.K, v.Id, v.Len = KArray, a, b.Len
		}
	case *gno.StructType:
		if s, ok := tv.V.(*gno.StructValue); ok {
			c.strct(s, tv.T)
			v.K, v.Id = KStruct, s
		}
	case *gno.MapType:
		m, ok := tv.V.(*gno.MapValue)
		if !ok {
			v.K = KNil
			return v
		}
		c.mapv(m, tv.T)
		v.K, v.Id = KMap, m
	case *gno.FuncType:
		v.K, v.Id = KFunc, tv.V
		if tv.V == nil {
			v.K = KNil
		}
	}
	return v
}

func (c *copier) pointer(v Val, p gno.PointerValue) Val {
	v.K = KPtr
	if p.TV == nil {
		return v
	}
	t := *p.TV
	if ref, ok := t.V.(gno.RefValue); ok {
		t.V = c.st.GetObject(ref.ObjectID).(gno.Value)
	}
	at := Place{p.Base, p.Index}
	if b, ok := p.Base.(gno.Object); ok {
		c.owner(b)
	}
	if p.Base == nil {
		at = Place{p.TV, 0}
	}
	v.Id = at
	if _, ok := c.s.Objs[at]; !ok {
		c.cell(at, Val{})
		c.s.Objs[at].F[0] = c.at(t, at)
	}
	return v
}

// owner notes the realm o was made under; none when no realm was running.
func (c *copier) owner(o gno.Object) {
	if id := o.GetObjectInfo().ID.PkgID; !id.IsZero() {
		c.s.Rlm[o] = id.String()
	}
}

func (c *copier) cell(id any, v Val) {
	c.s.Objs[id] = &Obj{F: []Val{v}}
}

func (c *copier) strct(s *gno.StructValue, t gno.Type) {
	if _, ok := c.s.Objs[s]; ok || c.n > maxCells {
		return
	}
	o := &Obj{T: t}
	c.s.Objs[s] = o
	c.owner(s)
	for i := range s.Fields {
		o.F = append(o.F, c.at(s.Fields[i], Place{s, i}))
	}
}

func (c *copier) array(a *gno.ArrayValue, elt gno.Type) {
	if _, ok := c.s.Objs[a]; ok || c.n > maxCells {
		return
	}
	o := &Obj{T: elt}
	c.s.Objs[a] = o
	c.owner(a)
	if a.Data != nil {
		for _, b := range a.Data {
			c.n++
			o.F = append(o.F, Val{K: KInt, T: elt, I: big64(int64(b))})
		}
		return
	}
	for i := range a.List {
		o.F = append(o.F, c.at(a.List[i], Place{a, i}))
	}
}

func (c *copier) mapv(m *gno.MapValue, t gno.Type) {
	if _, ok := c.s.Objs[m]; ok || c.n > maxCells {
		return
	}
	o := &Obj{T: t}
	c.s.Objs[m] = o
	c.owner(m)
	if m.List == nil {
		return
	}
	for e := m.List.Head; e != nil; e = e.Next {
		o.F = append(o.F, c.val(e.Key), c.val(e.Value))
	}
}

func why(m *gno.Machine) string {
	if m.Exception == nil {
		return ""
	}
	return m.Exception.Sprint(m)
}

// Record runs the tests of the package in dir and records the runs of the
// functions declared in the packages want accepts. pkgs maps import paths to
// folders for packages that are not in the gno repository.
func Record(root, dir, path string, pkgs map[string]string, want func(string) bool) (r *recorder, err error) {
	r = &recorder{want: want, count: map[string]int{}}
	var list packages.PkgList
	for p, d := range pkgs {
		list = append(list, &packages.Package{ImportPath: p, Dir: d})
	}
	var out bytes.Buffer
	base, ts := test.StoreWithOptions(root, io.Discard, test.StoreOptions{WithExamples: true, Testing: true, Packages: list})
	opts := test.NewTestOptions(root, io.Discard, &out, list)
	opts.BaseStore, opts.TestStore = base, ts
	gno.RunHook = r.hook
	defer func() {
		gno.RunHook = nil
		if e := recover(); e != nil {
			err = fmt.Errorf("%v %s", e, out.String())
		}
		for _, f := range r.stack { // what the VM itself gave up in
			if f.act != nil && err != nil {
				f.act.Panicked, f.act.Why = true, err.Error()
			}
		}
	}()
	mpkg := gno.MustReadMemPackage(dir, path, gno.MPAnyAll)
	if e := test.Test(mpkg, dir, opts); e != nil {
		return r, fmt.Errorf("%v: %s", e, out.String())
	}
	return r, nil
}

// Root is the gno repository the tests load their packages from.
func Root() string {
	if g := os.Getenv("GNOROOT"); g != "" {
		return g
	}
	return filepath.Join("..", "..", "gno")
}
