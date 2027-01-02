package main

import (
	"go/types"
	"reflect"
	"slices"
	"unsafe"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
)

// inlineFn is a package function a genesis initializer may call: its body is
// one `return e`, it takes no function- or interface-typed parameter and holds
// no function literal. effectFree also checks e, which may call no package
// function, so nothing recursive is inlined.
type inlineFn struct {
	params    []gnolang.Name
	types     []types.Type
	paramUses map[gnolang.Name]int
	ret       gnolang.Expr
	ti        *typeIndex // of the callee's file, which may not be the caller's
	file      int
}

// inlineSet is the package's inlineable functions.
type inlineSet struct {
	fns map[gnolang.Name]*inlineFn
}

// inlineFuncs collects the package's inlineable functions.
func inlineFuncs(files []*gnolang.FileNode, tis []*typeIndex) inlineSet {
	set := inlineSet{fns: map[gnolang.Name]*inlineFn{}}
	for i, fn := range files {
		inlineFile(set, i, fn, tis[i])
	}
	return set
}

func inlineFile(set inlineSet, file int, fn *gnolang.FileNode, ti *typeIndex) {
	for _, d := range fn.Decls {
		fd, ok := d.(*gnolang.FuncDecl)
		if !ok || fd.IsMethod || fd.Name == "init" || len(fd.Body) != 1 || ti == nil || ti.pkg == nil {
			continue
		}
		ret, ok := fd.Body[0].(*gnolang.ReturnStmt)
		if !ok || len(ret.Results) != 1 || hasFuncLit(ret.Results[0]) {
			continue
		}
		obj, ok := ti.pkg.Scope().Lookup(string(fd.Name)).(*types.Func)
		if !ok {
			continue
		}
		sig := obj.Type().(*types.Signature)
		if sig.Variadic() {
			continue
		}
		// The call's value has the declared result type, which the returned
		// expression put in its place must have too: a nil *P in an interface
		// is not a nil interface.
		res, got := sig.Results().At(0).Type(), ti.at(ret.Results[0].GetSpan())
		if ti.isNil(ret.Results[0]) || got == nil || !types.Identical(got, res) && !types.IsInterface(res) {
			continue
		}
		f := &inlineFn{ret: ret.Results[0], ti: ti, file: file}
		for i := 0; i < sig.Params().Len(); i++ {
			f.types = append(f.types, sig.Params().At(i).Type())
			switch sig.Params().At(i).Type().Underlying().(type) {
			case *types.Signature, *types.Interface:
				f = nil
			}
			if f == nil {
				break
			}
		}
		if f == nil {
			continue
		}
		for _, p := range fd.Type.Params {
			f.params = append(f.params, p.Name)
		}
		if t := sig.Params(); addressesParam(ret.Results[0], ti, func(n gnolang.Name) bool {
			i := slices.Index(f.params, n)
			return i >= 0 && !isPointer(t.At(i).Type())
		}) {
			continue // each call has its own parameter; the argument is shared
		}
		f.paramUses = map[gnolang.Name]int{}
		gnolang.Transcribe(cloneExpr(ret.Results[0]), func(_ []gnolang.Node, ft gnolang.TransField, _ int, m gnolang.Node, st gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
			if x, ok := m.(*gnolang.NameExpr); ok && st == gnolang.TRANS_ENTER && !ti.fieldKey(x, ft) {
				f.paramUses[x.Name]++
			}
			return m, gnolang.TRANS_CONTINUE
		})
		set.fns[fd.Name] = f
	}
}

// addressesParam: e takes the address of a parameter, or of a part of one: by
// &, by slicing an array, or by naming a method of it.
func addressesParam(e gnolang.Expr, ti *typeIndex, param func(gnolang.Name) bool) bool {
	found := false
	gnolang.Transcribe(cloneExpr(e), func(_ []gnolang.Node, _ gnolang.TransField, _ int, n gnolang.Node, _ gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
		var at gnolang.Expr
		switch x := n.(type) {
		case *gnolang.RefExpr:
			at = x.X
		case *gnolang.SliceExpr:
			at = x.X
		case *gnolang.CallExpr:
			if sel, ok := x.Func.(*gnolang.SelectorExpr); ok {
				at = sel.X
			}
		case *gnolang.SelectorExpr: // p.M, not called, keeps &p
			if ti.methodOf(x.GetSpan(), string(x.Sel)) != nil {
				at = x.X
			}
		case *gnolang.NameExpr, *gnolang.IndexExpr, *gnolang.StarExpr, *gnolang.TypeAssertExpr: // a read
		default:
			unlisted(n, kLeads|kBinds) // only what takes an address matters; the parts are visited
		}
		for at != nil {
			switch x := at.(type) {
			case *gnolang.NameExpr:
				found = found || param(x.Name)
				at = nil
			case *gnolang.SelectorExpr:
				at = x.X
			case *gnolang.IndexExpr:
				at = x.X
			default:
				at = nil
			}
		}
		return n, gnolang.TRANS_CONTINUE
	})
	return found
}

// exprMayAllocate reports whether syntactically duplicating e (call-by-name)
// could allocate distinct heap objects or re-run a call.
func exprMayAllocate(e gnolang.Expr) bool {
	if e == nil {
		return false
	}
	alloc := false
	gnolang.Transcribe(cloneExpr(e), func(_ []gnolang.Node, _ gnolang.TransField, _ int, n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
		if stage != gnolang.TRANS_ENTER || alloc {
			return n, gnolang.TRANS_CONTINUE
		}
		switch n.(type) {
		case *gnolang.RefExpr, *gnolang.CompositeLitExpr, *gnolang.FuncLitExpr, *gnolang.CallExpr:
			alloc = true
			return n, gnolang.TRANS_SKIP
		default:
			unlisted(n, kBuilds|kRuns) // nothing else makes a new thing or runs code; the parts are visited
		}
		return n, gnolang.TRANS_CONTINUE
	})
	return alloc
}

// isNil: e is the bare nil, which has the type of the place it is put in.
func (ti *typeIndex) isNil(e gnolang.Expr) bool {
	n, ok := e.(*gnolang.NameExpr)
	return ok && ti.isUniverse(n, "nil")
}

// takes: each argument has its parameter's own type, so it can stand for it.
func (fn *inlineFn) takes(args []gnolang.Expr, ti *typeIndex) bool {
	for i, a := range args {
		if typ := ti.at(a.GetSpan()); i >= len(fn.types) || ti.isNil(a) || typ == nil || !types.Identical(typ, fn.types[i]) {
			return false
		}
	}
	return true
}

func (fn *inlineFn) safeForArgs(args []gnolang.Expr) bool {
	if fn == nil || len(args) != len(fn.params) {
		return false
	}
	for i, p := range fn.params {
		if fn.paramUses[p] > 1 && exprMayAllocate(args[i]) {
			return false
		}
	}
	return true
}

func hasFuncLit(e gnolang.Expr) bool {
	found := false
	gnolang.Transcribe(cloneExpr(e), func(_ []gnolang.Node, _ gnolang.TransField, _ int, n gnolang.Node, _ gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
		if _, ok := n.(*gnolang.FuncLitExpr); ok {
			found = true
			return n, gnolang.TRANS_SKIP
		}
		return n, gnolang.TRANS_CONTINUE
	})
	return found
}

// inlineCalls is e with each call to an inlineable function replaced by its
// returned expression, the arguments put for the parameters. e is not changed.
func inlineCalls(e gnolang.Expr, set inlineSet, file int, ti *typeIndex) gnolang.Expr {
	return gnolang.Transcribe(cloneExpr(e), func(_ []gnolang.Node, _ gnolang.TransField, _ int, n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
		call, ok := n.(*gnolang.CallExpr)
		if !ok || stage != gnolang.TRANS_LEAVE {
			return n, gnolang.TRANS_CONTINUE
		}
		name, ok := call.Func.(*gnolang.NameExpr)
		if !ok {
			return n, gnolang.TRANS_CONTINUE
		}
		fn := set.fns[name.Name]
		if fn == nil || fn.file != file || !fn.safeForArgs(call.Args) {
			return n, gnolang.TRANS_CONTINUE
		}
		args := map[gnolang.Name]gnolang.Expr{}
		for i, p := range fn.params {
			args[p] = call.Args[i]
		}
		body := gnolang.Transcribe(cloneExpr(fn.ret), func(_ []gnolang.Node, ft gnolang.TransField, _ int, m gnolang.Node, st gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
			if x, ok := m.(*gnolang.NameExpr); ok && st == gnolang.TRANS_ENTER && !ti.fieldKey(x, ft) && args[x.Name] != nil {
				return args[x.Name], gnolang.TRANS_SKIP
			}
			return m, gnolang.TRANS_CONTINUE
		}).(gnolang.Expr)
		return body, gnolang.TRANS_CONTINUE
	}).(gnolang.Expr)
}

var nodeType = reflect.TypeOf((*gnolang.Node)(nil)).Elem()

// cloneExpr deep-copies an expression tree, keeping each node's span (Copy
// drops it, and the translator reads types by span) and no attribute data.
func cloneExpr(e gnolang.Expr) gnolang.Expr {
	return cloneValue(reflect.ValueOf(e)).Interface().(gnolang.Expr)
}

func cloneValue(v reflect.Value) reflect.Value {
	switch v.Kind() {
	case reflect.Interface:
		if v.IsNil() {
			return v
		}
		out := reflect.New(v.Type()).Elem()
		out.Set(cloneValue(v.Elem()))
		return out
	case reflect.Pointer:
		if v.IsNil() || !v.Type().Implements(nodeType) || v.Elem().Kind() != reflect.Struct {
			return v
		}
		out := reflect.New(v.Elem().Type())
		out.Elem().Set(v.Elem())
		cloneFields(out.Elem())
		return out
	case reflect.Slice:
		if v.IsNil() {
			return v
		}
		out := reflect.MakeSlice(v.Type(), v.Len(), v.Len())
		for i := 0; i < v.Len(); i++ {
			out.Index(i).Set(cloneValue(v.Index(i)))
		}
		return out
	case reflect.Struct: // the entries of a literal, held by value
		out := reflect.New(v.Type())
		out.Elem().Set(v)
		cloneFields(out.Elem())
		return out.Elem()
	}
	return v
}

func cloneFields(s reflect.Value) {
	for i := 0; i < s.NumField(); i++ {
		f, sf := s.Field(i), s.Type().Field(i)
		if sf.Type == reflect.TypeOf(gnolang.Attributes{}) {
			data := f.FieldByName("data")
			reflect.NewAt(data.Type(), unsafe.Pointer(data.UnsafeAddr())).Elem().Set(reflect.Zero(data.Type()))
			continue
		}
		if !sf.IsExported() {
			continue
		}
		switch f.Kind() {
		case reflect.Interface, reflect.Pointer, reflect.Slice:
			f.Set(cloneValue(f))
		case reflect.Struct:
			cloneFields(f)
		}
	}
}

// callsOtherFile: e calls an inlineable function of another file, which the
// head cannot inline (types are read per file), so the start stays unknown.
func callsOtherFile(e gnolang.Expr, set inlineSet, file int) bool {
	found := false
	gnolang.Transcribe(cloneExpr(e), func(_ []gnolang.Node, _ gnolang.TransField, _ int, n gnolang.Node, _ gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
		if c, ok := n.(*gnolang.CallExpr); ok {
			if name, ok := c.Func.(*gnolang.NameExpr); ok && set.fns[name.Name] != nil && set.fns[name.Name].file != file {
				found = true
			}
		}
		return n, gnolang.TRANS_CONTINUE
	})
	return found
}
