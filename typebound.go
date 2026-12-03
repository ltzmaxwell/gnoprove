package main

// The exposed set's rule of record (gnoprove-realms.md §3): an own object is
// exposed when its static type is reachable from the static type of an exit.
//
// Exits, by type: an exported function's or method's result and parameter
// types, and an exported method's receiver type; an exported variable's type;
// the type of every argument of a realm call, a dynamic call (a function or
// interface value) or a /p/ library call, the result types of a call to
// another package, and the receiver of a /p/ method call; the types of what
// every escaping closure captures, and its result types. Reachability follows
// a pointer to its element, a slice's, array's or channel's element, a map's
// key and value, every field of a struct, a function type's results, and an
// interface (or `any`), which reaches every type. Only declared types and
// signatures are read, so no expression shape can be missed. The points-to flow
// (pointsto.go) finds the witness path EXPOSED prints; it never removes what
// the type bound exposes, and the havoc and the refusal use the union.

import (
	"fmt"
	"go/types"
	"os"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
)

// typeBound is the set of types reachable from the exits, each with the
// first exit that reaches it; every is set once an interface is reached.
type typeBound struct {
	reached map[string]string // type key -> the exit that reaches it
	shallow map[string]string // an interface result recorded as itself, not reached through
	every   string            // the exit through which an interface reaches every type
	refined bool              // the measured variant (GNOPROVE_TYPEBOUND=2): see oracle/T104_TYPEBOUND
	own     func(*types.Package) bool
}

func typeKey(t types.Type) string { return types.TypeString(t, nil) }

// reach adds what t reaches, crediting how.
func (b *typeBound) reach(t types.Type, how string) {
	if t == nil {
		return
	}
	k := typeKey(t)
	if _, seen := b.reached[k]; seen {
		return
	}
	b.reached[k] = how
	switch u := t.Underlying().(type) {
	case *types.Pointer:
		b.reach(u.Elem(), how)
	case *types.Slice:
		b.reach(u.Elem(), how)
	case *types.Array:
		b.reach(u.Elem(), how)
	case *types.Chan:
		b.reach(u.Elem(), how)
	case *types.Map:
		b.reach(u.Key(), how)
		b.reach(u.Elem(), how)
	case *types.Struct:
		ownT := false
		if n, ok := types.Unalias(t).(*types.Named); ok && n.Obj().Pkg() != nil && b.own != nil {
			ownT = b.own(n.Obj().Pkg())
		}
		for i := 0; i < u.NumFields(); i++ {
			if b.refined && ownT && !u.Field(i).Exported() {
				continue // the variant: a holder cannot name an own type's unexported field
			}
			b.reach(u.Field(i).Type(), how)
		}
	case *types.Signature:
		for i := 0; i < u.Results().Len(); i++ {
			b.reach(u.Results().At(i).Type(), how)
		}
	case *types.Tuple:
		for i := 0; i < u.Len(); i++ {
			b.reach(u.At(i).Type(), how)
		}
	case *types.Interface:
		if b.every == "" {
			b.every = how
		}
	}
}

// reachResults adds the declared result types of fn, an imported callee. A
// multi-value result is a tuple type the flow exposes as one object.
func (b *typeBound) reachResults(fn *types.Func, how string) {
	sig, _ := fn.Type().(*types.Signature)
	if sig == nil {
		return
	}
	if sig.Results().Len() == 1 {
		b.reach(sig.Results().At(0).Type(), how)
		return
	}
	b.reach(sig.Results(), how) // a multi-value result is one tuple object
}

// reachResultElements adds each declared result element of fn but never
// recurses through an interface: a library's `error` is not an exit (A242).
// A multi-value result still counts as its tuple object.
func (b *typeBound) reachResultElements(fn *types.Func, how string) {
	sig, _ := fn.Type().(*types.Signature)
	if sig == nil {
		return
	}
	res := sig.Results()
	if res.Len() == 1 {
		b.reachResultElement(res.At(0).Type(), how)
		return
	}
	if _, seen := b.reached[typeKey(res)]; !seen {
		b.reached[typeKey(res)] = how
	}
	for i := 0; i < res.Len(); i++ {
		b.reachResultElement(res.At(i).Type(), how)
	}
}

// reachResultElement records an interface result as itself -- the flow still
// allocates an object of that type (A243) -- but never sets every; any other
// type reaches what it holds.
func (b *typeBound) reachResultElement(t types.Type, how string) {
	if t == nil {
		return
	}
	if types.IsInterface(t) {
		k := typeKey(t)
		if _, seen := b.reached[k]; !seen {
			if _, ok := b.shallow[k]; !ok {
				b.shallow[k] = how
			}
		}
		return
	}
	b.reach(t, how)
}

// covers: an object of type t is exposed by the bound; and through which exit.
func (b *typeBound) covers(t types.Type) (string, bool) {
	if t == nil {
		return "", false
	}
	if how, ok := b.reached[typeKey(t)]; ok {
		return how, true
	}
	if how, ok := b.shallow[typeKey(t)]; ok {
		return how, true
	}
	if b.every != "" {
		return b.every + " (an interface there reaches every type)", true
	}
	return "", false
}

// typeExits computes the bound over the package's declarations and the calls
// of its bodies (their argument types only).
func (t *translator) typeExits(files []*gnolang.FileNode, srcs [][]string, tis []*typeIndex) *typeBound {
	b := &typeBound{reached: map[string]string{}, shallow: map[string]string{}, refined: os.Getenv("GNOPROVE_TYPEBOUND") == "2",
		own: func(pk *types.Package) bool { return t.isLocalPkg(pk) || t.ti != nil && pk == t.ti.pkg }}
	for i, f := range files {
		t.lines, t.ti = srcs[i], tis[i]
		if t.ti == nil || t.ti.pkg == nil || t.stampMode() == "p" {
			continue
		}
		for _, d := range f.Decls {
			switch x := d.(type) {
			case *gnolang.ValueDecl:
				for _, n := range x.NameExprs {
					if o := t.globalObj(string(n.Name)); o != nil && exported(string(n.Name)) {
						b.reach(o.Type(), "the exported variable "+string(n.Name))
					}
				}
			case *gnolang.FuncDecl:
				name := gnoDisplayName(x)
				if exported(name) || t.escapes[t.declName(x)] {
					if sig := t.funcSig(x); sig != nil {
						for j := 0; j < sig.Results().Len(); j++ {
							b.reach(sig.Results().At(j).Type(), name+"'s result type")
						}
						for j := 0; j < sig.Params().Len() && !b.refined; j++ {
							b.reach(sig.Params().At(j).Type(), name+"'s parameter types")
						}
						if x.IsMethod && sig.Recv() != nil {
							b.reach(sig.Recv().Type(), name+"'s receiver type")
						}
					}
				}
				if x.Body != nil {
					t.typeCallExits(b, x)
				}
			}
		}
	}
	return b
}

// funcSig is fd's signature, from the package scope.
func (t *translator) funcSig(fd *gnolang.FuncDecl) *types.Signature {
	if !fd.IsMethod {
		if f, ok := t.ti.pkg.Scope().Lookup(string(fd.Name)).(*types.Func); ok {
			sig, _ := f.Type().(*types.Signature)
			return sig
		}
		return nil
	}
	for _, n := range t.ti.pkg.Scope().Names() {
		tn, ok := t.ti.pkg.Scope().Lookup(n).(*types.TypeName)
		if !ok {
			continue
		}
		for _, typ := range []types.Type{tn.Type(), types.NewPointer(tn.Type())} {
			ms := types.NewMethodSet(typ)
			for k := 0; k < ms.Len(); k++ {
				if f, ok := ms.At(k).Obj().(*types.Func); ok && f.Name() == string(fd.Name) &&
					methodName(t.typeNameOf(f.Type().(*types.Signature).Recv().Type()), f.Name()) == t.declName(fd) {
					return f.Type().(*types.Signature)
				}
			}
		}
	}
	return nil
}

// typeCallExits adds, for fd's body: every argument type of a realm, dynamic
// or library call, a /p/ method's receiver type, and the capture and result
// types of every escaping literal.
func (t *translator) typeCallExits(b *typeBound, fd *gnolang.FuncDecl) {
	t.escapeScan(fd)
	for x, why := range t.litEsc {
		if why == "" {
			continue
		}
		how := fmt.Sprintf("the literal at %s:%d, %s", t.ti.self, x.GetSpan().Pos.Line, why)
		b.reach(t.ti.at(x.GetSpan()), how)
		inner := declaredIn(x)
		t.eachNode(x.Body, func(_ []gnolang.Node, n gnolang.Node) {
			if nm, ok := n.(*gnolang.NameExpr); ok && !inner[string(nm.Name)] && !t.ti.isGlobal(nm.GetSpan()) {
				b.reach(t.ti.at(nm.GetSpan()), how)
			}
		})
	}
	for x, why := range t.refEsc {
		if why != "" {
			b.reach(t.ti.at(x.GetSpan()), "an address "+why)
		}
	}
	for x, why := range t.mvEsc {
		if why != "" {
			b.reach(t.ti.at(x.X.GetSpan()), "a method value's receiver, "+why)
		}
	}
	t.eachNode(fd.Body, func(_ []gnolang.Node, n gnolang.Node) {
		call, ok := n.(*gnolang.CallExpr)
		if !ok || t.ti.denotesType(call.Func.GetSpan()) {
			return
		}
		how, own := "", t.ownStaticCallee(call)
		if h := t.handsOver(call); h != "" {
			how = "an argument of " + h
		} else if sel, ok := call.Func.(*gnolang.SelectorExpr); ok && !own {
			if t.ti.isPackage(sel.X.GetSpan()) {
				how = "an argument of the library call " + callText(sel)
			} else if m := t.ti.methodOf(sel.GetSpan(), string(sel.Sel)); m != nil && m.Pkg() != t.ti.pkg {
				sig, _ := m.Type().(*types.Signature)
				if b.refined && sig != nil && sig.Recv() != nil && (t.assumedLib[methodName(t.typeNameOf(sig.Recv().Type()), m.Name())] ||
					t.assumedLib[methodName(t.typeNameOf(sig.Recv().Type()), m.Name())+"_g"]) {
					return // the variant: a contract-bound /p/ method keeps only what its contract says
				}
				how = "an argument of the library call " + callText(sel)
				b.reach(t.ti.at(sel.X.GetSpan()), "the receiver of the library call "+callText(sel))
			}
		}
		if how == "" {
			return
		}
		t.typeCallResults(b, call)
		for _, a := range call.Args {
			b.reach(t.ti.at(a.GetSpan()), how)
		}
	})
}

// typeCallResults reaches the declared results of a call whose arguments
// already escaped: a library call by element (never through an interface), a
// realm or own call whole, a dynamic call through the call's own type (A241).
func (t *translator) typeCallResults(b *typeBound, call *gnolang.CallExpr) {
	how := "a result of the call to " + callText(call.Func)
	if sel, ok := call.Func.(*gnolang.SelectorExpr); ok {
		if t.ti.isPackage(sel.X.GetSpan()) {
			if fn := t.ti.externFuncAt(sel.GetSpan(), string(sel.Sel)); fn != nil {
				if fn.Pkg() != nil && isRealmPath(fn.Pkg().Path()) {
					b.reachResults(fn, how)
				} else {
					b.reachResultElements(fn, how)
				}
			}
			return
		}
		if m := t.ti.methodOf(sel.GetSpan(), string(sel.Sel)); m != nil {
			if m.Pkg() == nil || m.Pkg() == t.ti.pkg || isRealmPath(m.Pkg().Path()) {
				b.reachResults(m, how)
			} else {
				b.reachResultElements(m, how)
			}
			return
		}
	}
	b.reach(t.ti.at(call.GetSpan()), how)
}

// applyTypeBound adds to the flow's exposed set every own object the type
// bound exposes; the flow keeps the witness where it has one.
func (t *translator) applyTypeBound(p *pointsTo, b *typeBound) {
	p.flowExposed = map[string]bool{}
	for o := range p.exposed {
		p.flowExposed[o] = true
	}
	for _, o := range sortedKeys(p.objs) {
		if _, out := p.exposed[o]; out || o == extObj {
			continue
		}
		typ := p.objs[o].typ
		if how, ok := b.covers(typ); ok {
			p.exposed[o] = [2]string{fmt.Sprintf("type %s reachable from %s", types.TypeString(typ, func(q *types.Package) string { return q.Name() }), how), p.witness(o)}
		}
	}
}
