package main

// A struct or array something points into is an object here, and its bare name
// is the reference. Comparing two references asks whether they are the same
// object, not whether they hold the same content, so every place that wants
// the content reads it through these.

import (
	"go/ast"
	"go/types"
	"strings"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
)

// valueExpr is e's value: its content where e is held as an object.
func (t *translator) valueExpr(e gnolang.Expr, pre *[]string, indent string) string {
	return t.heldValue(e, t.expr(e, pre, indent))
}

func (t *translator) heldValue(e gnolang.Expr, v string) string {
	typ := t.ti.at(e.GetSpan())
	if c, ok := e.(*gnolang.CallExpr); ok && len(c.Args) == 1 && t.ti.denotesType(c.Func.GetSpan()) && isPlainPlace(typ) {
		inner := t.heldValue(c.Args[0], v)
		if from := t.ti.at(c.Args[0].GetSpan()); inner != v && t.viperOf(from) != t.viperOf(typ) {
			t.errorf(e.GetSpan(), "converting the struct %s to another type here is unsupported: something points into it (copy it to a variable first)", exprSrc(c.Args[0]))
		}
		return inner
	}
	sel, ok := e.(*gnolang.SelectorExpr)
	if !ok || strings.HasSuffix(v, ")") {
		return v // not a place, or read already
	}
	if _, heap := t.heapArrayOf(sel); heap {
		if view := t.arrayView(typ, v); view != "" {
			return view
		}
	} else if t.refStructOf(sel) == "" {
		return v
	} else if out, ok := t.derefToValue(e.GetSpan(), v, typ); ok && t.heldField(typ) == "" {
		return out
	}
	t.errorf(e.GetSpan(), "%s cannot be used as a value here: something points into it, and a part of it has no value encoding", exprSrc(e))
	return v
}

// arrayView is the content of the array whose slice header is v, "" when its
// elements are held as objects.
func (t *translator) arrayView(typ types.Type, v string) string {
	arr, ok := nonNil(typ).Underlying().(*types.Array)
	if !ok || isPlainPlace(arr.Elem()) {
		return ""
	}
	elem := strings.TrimPrefix(t.sliceElem(types.NewSlice(arr.Elem())), "elem_")
	if elem == "" {
		return ""
	}
	t.viewHelper(elem)
	return "view" + elem + "(" + v + ")"
}

// heldField names a field of the struct typ that is itself held as an object.
func (t *translator) heldField(typ types.Type) string {
	key := t.structKeyOf(typ)
	for _, f := range t.fields[key] {
		for _, owner := range []string{key, t.structOwner(typ)} {
			if _, heap := t.heapArray[owner+"_"+f.name]; heap || t.refStruct[owner+"_"+f.name] != "" {
				return f.name
			}
		}
	}
	return ""
}

// samePlace(x.f) is the tool's own rule that a call left the struct held at x.f
// where it was; it says nothing about the content.
const samePlace = "__sameplace"

// values is both sides of a comparison in a rule. Beside a pointer or nil, a
// held struct names its place: `result == o.in` is `result == &o.in`.
func (s *specTrans) values(x ast.Expr, left string, y ast.Expr, right string) (string, string) {
	if s.isPointer(x) || s.isPointer(y) {
		return left, right
	}
	return s.value(x, left), s.value(y, right)
}

func (s *specTrans) isPointer(e ast.Expr) bool {
	if id, ok := e.(*ast.Ident); ok && id.Name == "nil" {
		return true
	}
	typ := s.typeOfSpec(e)
	if typ == nil {
		return false
	}
	_, ptr := types.Unalias(typ).Underlying().(*types.Pointer)
	return ptr
}

// value is e's content in a rule, given how e is rendered: a package-level
// struct, a variable or a field that is held as an object is read whole.
func (s *specTrans) value(e ast.Expr, text string) string {
	typ := s.typeOfSpec(e)
	if s.err != "" || typ == nil || !isPlainPlace(typ) {
		return text
	}
	switch x := ast.Unparen(e).(type) {
	case *ast.CallExpr:
		fn, ok := x.Fun.(*ast.Ident)
		if !ok || s.t.declared[fn.Name] || len(x.Args) == 0 {
			return text
		}
		last := x.Args[len(x.Args)-1]
		switch fn.Name {
		case "old", "oldAt", "unfolding":
			inner, _ := s.sub(last) // read before: its tests are owed there
			held := s.value(last, inner)
			if held == inner || s.err != "" {
				return text
			}
			if fn.Name == "old" {
				return "old(" + held + ")"
			}
		case "ite":
			for _, a := range x.Args[1:] {
				if v, _ := s.sub(a); s.value(a, v) != v {
					return s.fail("`%s` cannot be compared here: it is held as an object; name its fields", exprText(a))
				}
			}
			return text
		default:
			return text
		}
		return s.fail("`%s` cannot be compared under %s: it is held as an object; name its fields", exprText(last), fn.Name)
	case *ast.SelectorExpr:
		if _, heap := s.heapArrayOf(x); heap {
			if view := s.t.arrayView(typ, text); view != "" {
				return view
			}
			return s.fail("`%s` is not supported as a value: its elements are held as objects", exprText(e))
		}
	default:
		unlisted(x, 0) // its text is the value: *p reads every field, xs[i] is one
	}
	if !isStructValue(typ) || !s.heldStruct(e) {
		return text
	}
	if isAvlTree(typ) {
		return s.fail("`%s` cannot be compared: == on a tree compares its root, not its entries; compare the entries (bal, has) or the size", exprText(e))
	}
	return s.structAt(e, text, typ)
}

// heldStruct: the struct e names is an object, and its text the reference.
func (s *specTrans) heldStruct(e ast.Expr) bool {
	switch x := ast.Unparen(e).(type) {
	case *ast.Ident:
		if s.t.globals[x.Name] == "Ref" {
			if _, local := s.sc.names[x.Name]; !local {
				return true
			}
		}
		if s.inBody && !s.sc.bound[x.Name] {
			_, boxed := s.t.boxedStruct[s.sc.spelled(x.Name)]
			return boxed
		}
	case *ast.SelectorExpr:
		return s.refStructOf(x) != ""
	default:
		unlisted(x, 0) // false: its text is the value, as above
	}
	return false
}
