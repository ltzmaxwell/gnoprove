package main

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"math"
	"strconv"
)

// specConst is the value of a constant number in a rule, worked out exactly
// as Go does, and its type; nil when e is not one.
func (s *specTrans) specConst(e ast.Expr) (constant.Value, types.Type) {
	switch x := e.(type) {
	case *ast.ParenExpr:
		return s.specConst(x.X)
	case *ast.BasicLit:
		switch x.Kind {
		case token.INT, token.FLOAT, token.CHAR:
			if v := constant.MakeFromLiteral(x.Value, x.Kind, 0); v.Kind() != constant.Unknown {
				return v, s.typeOfSpec(x)
			}
		}
	case *ast.Ident:
		_, own := s.t.bodyNames[x.Name]
		_, named := s.sc.names[x.Name]
		if s.sc.pkg == nil || s.sc.bound[x.Name] || s.sc.externalAssume || named || own && s.inBody {
			return nil, nil
		}
		c, ok := s.sc.pkg.Scope().Lookup(x.Name).(*types.Const)
		if ok && isNumeric(c.Type()) && !(s.t.ti != nil && s.t.ti.badConst[c]) {
			return c.Val(), c.Type()
		}
	case *ast.UnaryExpr:
		if v, typ := s.specConst(x.X); v != nil && (x.Op == token.SUB || x.Op == token.ADD) {
			return constant.UnaryOp(x.Op, v, 0), typ
		}
	case *ast.BinaryExpr:
		return s.specConstOp(x)
	default:
		unlisted(e, 0) // nil: written out part by part, like any other value
	}
	return nil, nil
}

func (s *specTrans) specConstOp(x *ast.BinaryExpr) (constant.Value, types.Type) {
	op := x.Op
	if op != token.ADD && op != token.SUB && op != token.MUL && op != token.QUO {
		return nil, nil
	}
	l, lt := s.specConst(x.X)
	r, rt := s.specConst(x.Y)
	if l == nil || r == nil || op == token.QUO && constant.Sign(r) == 0 {
		return nil, nil
	}
	typ := joinTypes(lt, rt)
	if isFloaty(typ) {
		l, r = roundConst(constant.ToFloat(l), typ), roundConst(constant.ToFloat(r), typ)
	} else if op == token.QUO {
		op = token.QUO_ASSIGN // integers divide as integers
	}
	v := constant.BinaryOp(l, op, r)
	if isFloaty(typ) {
		v = roundConst(v, typ)
	}
	return v, typ
}

func isNumeric(typ types.Type) bool {
	b, ok := typ.Underlying().(*types.Basic)
	return ok && b.Info()&(types.IsInteger|types.IsFloat) != 0
}

// roundConst is v as a value of typ; an untyped one stays exact.
func roundConst(v constant.Value, typ types.Type) constant.Value {
	if isUntyped(typ) {
		return v
	}
	f, _ := constant.Float64Val(v)
	if isFloat32Type(typ) {
		f32, _ := constant.Float32Val(v)
		f = float64(f32)
	}
	if math.IsInf(f, 0) {
		return constant.MakeUnknown()
	}
	return constant.MakeFloat64(f)
}

// floatAt renders the constant number e where a float of type want is wanted,
// as the body's constants are; "" when e is not one.
func (s *specTrans) floatAt(e ast.Expr, want types.Type) string {
	v, typ := s.specConst(e)
	if v == nil {
		return ""
	}
	if !isUntyped(typ) && want != nil && kindOf(typ) != kindOf(want) {
		return s.fail("unsupported: `%s` is a %s and a %s is wanted here", types.ExprString(e), typ, want)
	}
	if want == nil || isUntyped(want) {
		want = types.Typ[types.Float64]
	}
	if v = constant.ToFloat(v); v.Kind() == constant.Unknown {
		return s.fail("`%s` has no value as a %s", types.ExprString(e), want)
	}
	if inexactVal(v) {
		return s.fail("%s", inexactConstMsg)
	}
	if k := kindOf(typ); isFloat32Type(want) && (k == types.UntypedInt || k == types.UntypedRune) && pastExact(v) {
		return s.fail("unsupported: `%s` in a float32: the VM rounds a whole number this big twice, so write float32(float64(...)) around it", types.ExprString(e))
	}
	if v = roundConst(v, want); v.Kind() == constant.Unknown {
		return s.fail("`%s` does not fit a %s", types.ExprString(e), want)
	}
	f, _ := constant.Float64Val(v)
	name := s.t.floatConst(strconv.FormatFloat(f, 'g', -1, 64))
	if isFloat32Type(want) {
		return "fRound32(" + name + ")"
	}
	return name
}

// toFloat puts e, rendered as text, where a float of type want is wanted.
func (s *specTrans) toFloat(e ast.Expr, text string, want types.Type) string {
	if out := s.floatAt(e, want); out != "" || s.err != "" {
		return out
	}
	typ := s.typeOfSpec(e)
	switch {
	case typ == nil || !isUntyped(typ):
		return text
	case isFloat32Type(want):
		return s.fail("unsupported: `%s` is a choice between constants, and a %s rounds each: compare inside each branch", types.ExprString(e), want)
	case isFloaty(typ):
		return text
	}
	return "fFromInt(" + text + ")"
}
