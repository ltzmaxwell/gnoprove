package main

import (
	"cmp"
	"fmt"
	"go/ast"
	"go/constant"
	"go/parser"
	"go/token"
	"go/types"
	"math/big"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
)

// The ghost language's EXPRESSIONS: one Gno expression at a time, out of
// the go/ast the clause was parsed into. spec.go holds the scope and the
// clauses around them.

func (s *specTrans) expr(e ast.Expr) string {
	if v, typ := s.specConst(e); v != nil && isFloaty(typ) {
		return s.floatAt(e, typ)
	}
	switch x := e.(type) {
	case *ast.Ident:
		return s.ident(x)
	case *ast.ParenExpr:
		return "(" + s.expr(x.X) + ")"
	case *ast.BasicLit:
		return s.literal(x)
	case *ast.SelectorExpr:
		return s.selector(x)
	case *ast.UnaryExpr:
		return s.unary(x)
	case *ast.BinaryExpr:
		return s.binary(x)
	case *ast.CallExpr:
		return s.call(x)
	case *ast.CompositeLit:
		return s.compositeLit(x)
	case *ast.IndexExpr:
		return s.index(x)
	case *ast.StarExpr:
		return s.deref(x)
	case *ast.TypeAssertExpr:
		return s.unbox(x)
	default:
		unlisted(e, 0) // refused below
	}
	return s.fail("%T is not in the ghost language yet; use `// @raw`", e)
}

// constantText renders a compile-time constant as Viper writes it.
func constantText(v constant.Value) string {
	switch v.Kind() {
	case constant.Int:
		return v.ExactString()
	case constant.Bool:
		return fmt.Sprintf("%t", constant.BoolVal(v))
	case constant.String:
		return stringLiteral(v.ExactString())
	}
	return ""
}

func (s *specTrans) ident(x *ast.Ident) string {
	switch x.Name {
	case "nil", "true", "false":
		if !s.builtinName(x.Name) {
			return s.fail("the program declares its own %s, so a contract cannot use that name", x.Name)
		}
	}
	switch x.Name {
	case "nil":
		return "null"
	case "true", "false":
		return x.Name
	}
	if s.sc.bound[x.Name] {
		return ident(x.Name)
	}
	if other := s.sc.clash[x.Name]; other != "" && !s.sc.inRequires && (x.Name != "result" || !s.inBody) {
		return s.fail("%s is the unnamed result here and also %s, so which one it means is not known, which is unsupported: rename that or name the result", x.Name, other)
	}
	if !s.inBody && s.sc.inRequires && s.sc.resultVars[x.Name] {
		return s.fail("return value `%s` cannot be used in a precondition", x.Name)
	}
	if why := s.t.unseen(x.Name); why != "" && s.inBody {
		return s.fail("%s, which is unsupported: name what the rule can read", why)
	}
	if s.twoTypes(x.Name) {
		return s.fail("this function declares %s with more than one type, so which one it means is not known, which is unsupported: rename one", x.Name)
	}
	if local, ok := s.t.loopNames[x.Name]; ok && s.inBody {
		if field, ok := s.t.boxed[local]; ok {
			return s.t.cellName(local) + "." + field
		}
		return cmp.Or(s.t.rename[local], ident(local))
	}
	gnoName := x.Name
	if gno, ok := s.sc.renamed[x.Name]; ok {
		gnoName = gno
	}
	// A ghost statement reads a celled variable through its cell, and a
	// literal reads a capture through its closure.
	if ba, ok := s.t.boxedArr[gnoName]; ok && s.inBody {
		hdr := s.t.cellName(gnoName)
		if loc, captured := s.t.arrCell[gnoName]; captured {
			hdr = loc
		}
		return s.t.arrView(hdr, ba) // a sliced local array: its buffer, read now
	}
	if field, ok := s.t.boxed[gnoName]; ok && s.inBody {
		return s.t.cellName(gnoName) + "." + field
	}
	if local, ok := s.t.rename[gnoName]; ok && s.inBody && strings.HasPrefix(local, envParam+".") {
		return local
	}
	if own := s.t.contractOnly[x.Name]; own != "" && s.inBody {
		return s.fail("%s is unsupported here: this function literal's contract calls its parameter %s so, and the code may mean another %s (name the literal's parameter as the contract does)", x.Name, own, x.Name)
	}
	if gno, ok := s.sc.renamed[x.Name]; ok {
		if local, renamed := s.t.rename[gno]; renamed && s.inBody {
			return local
		}
		return ident(gno)
	}
	if _, ok := s.sc.names[x.Name]; ok {
		// Viper's `result` is the return value only in a postcondition. A
		// body ghost (loop invariant, assert) reads the result variable, so
		// a named result `result` resolves to its mangled local (R93).
		if !s.inBody && (x.Name == "result" || (s.sc.resultName != "" && x.Name == s.sc.resultName)) {
			if s.sc.resultAlias != "" {
				return s.sc.resultAlias
			}
			return "result"
		}
		// A ghost STATEMENT is about the body's state, so a parameter the
		// body assigns is named by the local copy the body uses. A
		// contract clause is not: there the parameter means the value that
		// was passed in, which is the whole point of keeping the name.
		if s.inBody {
			if local, renamed := s.t.rename[x.Name]; renamed {
				return local
			}
		}
		return ident(x.Name)
	}
	if local, ok := s.t.rename[x.Name]; ok && s.inBody { // a type switch's name is each clause's own variable
		return local
	}
	if _, own := s.t.bodyNames[x.Name]; own && s.inBody && s.sc.pkg != nil && s.sc.pkg.Scope().Lookup(x.Name) != nil {
		return s.fail("the package and this function both declare %s, so which one it means is not known, which is unsupported: rename the local", x.Name)
	}
	// A package-level variable the package assigns to lives in a field,
	// and the contract has to name the same location the body writes.
	// An external `assume func` contract belongs to an imported package and
	// must never capture globals or package declarations of the importing package.
	if !s.sc.externalAssume {
		if _, written := s.t.globals[x.Name]; written {
			return s.t.globalSlot(x.Name)
		}
		if s.sc.pkg != nil {
			if obj := s.sc.pkg.Scope().Lookup(x.Name); obj != nil {
				// One nothing assigns is the bodiless function the body calls.
				if v, isVar := obj.(*types.Var); isVar {
					return s.t.constGlobal(x.Name, v.Type())
				}
				// A package-level constant has no Viper declaration -- the code
				// translator inlines its value -- so a specification naming one
				// has to inline it too, or it reads as an undeclared variable.
				if c, isConst := obj.(*types.Const); isConst {
					if inexactVal(c.Val()) || s.t.ti != nil && s.t.ti.badConst[c] {
						return s.fail("%s", inexactConstMsg)
					}
					if lit := constantText(c.Val()); lit != "" {
						if c.Val().Kind() == constant.String {
							s.t.nameString(c.Val().ExactString())
							// The body names a long constant by its strLit_
							// helper; so does the contract, or == compares bytes.
							return s.t.specStringConst(c.Val().ExactString())
						}
						return lit
					}
				}
				return ident(x.Name)
			}
		}
	}
	if x.Name == "result" && s.sc.noResult != "" {
		return s.fail("%s", s.sc.noResult)
	}
	// A ghost declaration from a /*@ ... @*/ block is not in the program's
	// scope, so an unknown name is passed through rather than rejected.
	return ident(x.Name)
}

func (s *specTrans) literal(x *ast.BasicLit) string {
	switch x.Kind.String() {
	case "STRING":
		s.t.nameString(x.Value)
		return stringLiteral(x.Value)
	case "FLOAT":
		return s.floatAt(x, nil)
	case "CHAR":
		if r, ok := unquoteRuneLit(x.Value); ok {
			return strconv.Itoa(int(r))
		}
		return s.fail("unsupported rune literal %s in specification", x.Value)
	case "IMAG":
		return s.fail("imaginary literal %s is unsupported in specifications", x.Value)
	}
	// Viper reads decimal only, so 0xC2, 1_000, and uint64/big literals have to be spelled out.
	clean := strings.ReplaceAll(x.Value, "_", "")
	if n, err := strconv.ParseInt(clean, 0, 64); err == nil {
		return strconv.FormatInt(n, 10)
	}
	if u, err := strconv.ParseUint(clean, 0, 64); err == nil {
		return strconv.FormatUint(u, 10)
	}
	if bi, ok := new(big.Int).SetString(clean, 0); ok {
		return bi.String()
	}
	return s.fail("unsupported literal %s in specification", x.Value)
}

// inferTopType returns the inferred Go type of a top-level specification
// expression src, or nil when indeterminate.
func (s *specTrans) inferTopType(src string) types.Type {
	src = strings.TrimSpace(src)
	if src == "" {
		return nil
	}
	if _, ok := splitQuantifier(src); ok {
		return types.Typ[types.Bool]
	}
	if rest, ok := strings.CutPrefix(src, "unfolding "); ok {
		if at := indexTopLevel(rest, " in "); at >= 0 {
			return s.inferTopType(rest[at+4:])
		}
	}
	expr, err := goTree(src)
	if err != nil {
		return nil
	}
	return s.typeOfSpec(expr)
}

// specTypesCompatible reports whether a specification expression of Go type got
// can legally be used where Go type want is expected in Viper.
func specTypesCompatible(t *translator, got, want types.Type) bool {
	if got == nil || want == nil {
		return true
	}
	if want == funcPlaceholder || types.IsInterface(nonNilRaw(want)) {
		return true
	}
	gotV := t.viperOf(got)
	wantV := t.viperOf(want)
	if gotV == "Ref" && wantV == "Ref" && refKind(got) != nil && refKind(want) != nil {
		return typeKey(got) == typeKey(want) || typeKey(refKind(got)) == typeKey(refKind(want))
	}
	if gotV == "" || wantV == "" || gotV == wantV {
		return true
	}
	if got == types.Typ[types.UntypedNil] {
		return wantV == "Ref" || strings.HasPrefix(wantV, "Seq[") || strings.HasPrefix(wantV, "Map[")
	}
	if b, ok := got.(*types.Basic); ok && (b.Info()&types.IsUntyped != 0) {
		switch b.Kind() {
		case types.UntypedInt, types.UntypedRune:
			return wantV == "Int" || wantV == "Flt"
		case types.UntypedFloat:
			return wantV == "Flt"
		case types.UntypedString:
			return wantV == "Seq[Int]"
		case types.UntypedBool:
			return wantV == "Bool"
		}
	}
	if (isSliceType(got) || isMapType(got)) && wantV == "Ref" {
		return true
	}
	// Value-held structs that this encoding stores as a Ref (avl.Tree,
	// bptree.Tree, addrset.Set, opaque object models, runtime.Realm, empty
	// struct) are passed as Ref to ghost predicates/functions expecting *T/Ref.
	if isStructValue(got) && wantV == "Ref" {
		if isAvlTree(got) || isBPTree(got) || t.objModelAt(got) != nil ||
			isEmptyStruct(got) || isRealmValueType(got) || (t.frameMode() && isRuntimeRealmType(got)) {
			return true
		}
		// Any named struct whose pointer is used with a predicate/function
		// expecting *ThatStruct (e.g. `ASet(s)` where `s` is `addrset.Set`
		// and `ASet` takes `*addrset.Set`).
		if wp, ok := nonNilRaw(want).(*types.Pointer); ok && types.Identical(nonNilRaw(got), nonNilRaw(wp.Elem())) {
			return true
		}
	}
	return false
}

// refKind is what typ is made of when it is a pointer, a slice or a map.
func refKind(typ types.Type) types.Type {
	switch u := typ.Underlying().(type) {
	case *types.Pointer, *types.Slice, *types.Map:
		return u
	}
	return nil
}

// typeOfSpec gives the Go type of a spec expression, which is what decides
// whether a field is a heap location or an ADT destructor.
func (s *specTrans) typeOfSpec(e ast.Expr) types.Type {
	switch x := e.(type) {
	case *ast.BasicLit:
		// A literal in a spec is untyped until the context names its type:
		// address("") is a conversion, and its operand is an untyped string.
		switch x.Kind {
		case token.STRING:
			return types.Typ[types.UntypedString]
		case token.INT:
			return types.Typ[types.UntypedInt]
		case token.FLOAT:
			return types.Typ[types.UntypedFloat]
		case token.CHAR:
			return types.Typ[types.UntypedRune]
		case token.IMAG:
			return types.Typ[types.UntypedComplex]
		}
	case *ast.Ident:
		if typ := s.bodyType(x.Name); typ != nil {
			return typ
		}
		if typ, ok := s.sc.names[x.Name]; ok {
			return typ
		}
		if s.inBody && !s.sc.bound[x.Name] {
			if typ := s.t.localGoType(s.fd, x.Name); typ != nil {
				return typ
			}
		}
		if x.Name == "true" || x.Name == "false" {
			return types.Typ[types.Bool]
		}
		// A package-level variable or constant is typed by its declaration,
		// unless the body has a variable of that name: ident refuses it there.
		if _, own := s.t.bodyNames[x.Name]; s.sc.pkg != nil && !s.sc.bound[x.Name] && !(own && s.inBody) {
			switch v := s.sc.pkg.Scope().Lookup(x.Name).(type) {
			case *types.Var, *types.Const:
				return v.Type()
			}
		}
		return nil
	case *ast.ParenExpr:
		return s.typeOfSpec(x.X)
	case *ast.SelectorExpr:
		if v := s.importedVar(x); v != nil {
			return v.Type()
		}
		base := s.typeOfSpec(x.X)
		if base == nil {
			return nil
		}
		if ptr, ok := base.Underlying().(*types.Pointer); ok {
			base = ptr.Elem()
		}
		st, ok := base.Underlying().(*types.Struct)
		if !ok {
			return nil
		}
		for i := 0; i < st.NumFields(); i++ {
			if st.Field(i).Name() == x.Sel.Name {
				return st.Field(i).Type()
			}
		}
		if s.sc.pkg != nil { // a field promoted from an embedded struct
			if v, ok := lookupField(base, s.sc.pkg, x.Sel.Name); ok {
				return v.Type()
			}
		}
	case *ast.BinaryExpr:
		// Arithmetic and concatenation keep their operands' type; a typed
		// operand wins over an untyped constant (Go's rule), on either side.
		switch x.Op.String() {
		case "+", "-", "*", "/", "%":
			return joinTypes(s.typeOfSpec(x.X), s.typeOfSpec(x.Y))
		case "&&", "||":
			// A named bool stays one; beside a plain one the VM and Go differ.
			lt, rt := s.typeOfSpec(x.X), s.typeOfSpec(x.Y)
			if lt == nil || rt == nil || !types.Identical(lt, rt) {
				return nil
			}
			return lt
		case "==", "!=", "<", "<=", ">", ">=":
			return types.Typ[types.Bool]
		}
	case *ast.UnaryExpr:
		return s.typeOfSpec(x.X)
	case *ast.StarExpr:
		if ptr, ok := nonNilType(s.typeOfSpec(x.X)).(*types.Pointer); ok {
			return ptr.Elem()
		}
	case *ast.IndexExpr:
		// s[i], a[i], and m[k]: the element, so that a field or inner slice can be named.
		typ := s.typeOfSpec(x.X)
		if typ != nil && isStringy(typ) {
			return types.Typ[types.Uint8]
		}
		switch base := nonNilType(typ).(type) {
		case *types.Slice:
			return base.Elem()
		case *types.Array:
			return base.Elem()
		case *types.Map:
			return base.Elem()
		}
	case *ast.TypeAssertExpr:
		// v.(T): T, so any(v.(address)) boxes as an address
		if name, ok := x.Type.(*ast.Ident); ok {
			return s.t.resolveTypeName(name.Name)
		}
		// v.(*T) and v.(*pkg.T): the pointer, so v.(*T).f names a field
		if st, ok := x.Type.(*ast.StarExpr); ok {
			if typ := s.t.resolveTypeName(exprText(st.X)); typ != nil {
				return types.NewPointer(typ)
			}
		}
		// v.([]T): a slice asserted out of an interface (e.g. stored(t, k).([]*Role))
		if arr, ok := x.Type.(*ast.ArrayType); ok && arr.Len == nil {
			if typ := s.t.resolveTypeName(exprText(x.Type)); typ != nil {
				return typ
			}
		}
	case *ast.CompositeLit:
		// T{} and T{...}: the type the literal names, so a clause may
		// compare a value against it or read a field of it.
		return s.t.resolveTypeName(exprText(x.Type))
	case *ast.CallExpr:
		// old(e) and view(s) have e's and s's type: view(s)[k].f names a field.
		if fn, ok := x.Fun.(*ast.Ident); ok && (fn.Name == "old" || fn.Name == "view") && len(x.Args) == 1 {
			return s.typeOfSpec(x.Args[0])
		}
		if fn, ok := x.Fun.(*ast.Ident); ok && (fn.Name == "unfolding" || fn.Name == "oldAt") && len(x.Args) == 2 {
			return s.typeOfSpec(x.Args[1])
		}
		if fn, ok := x.Fun.(*ast.Ident); ok && fn.Name == "__quant__" && len(x.Args) == 1 {
			return types.Typ[types.Bool]
		}
		if fn, ok := x.Fun.(*ast.Ident); ok && !s.t.declared[fn.Name] {
			switch fn.Name {
			case "implies", "has", "owned", "same", "strLtIrreflF", "strLtTransF", "strLtTotalF":
				return types.Typ[types.Bool]
			case "any":
				// only where == on the boxed value is not plain sameness
				if len(x.Args) == 1 {
					if typ := s.typeOfSpec(x.Args[0]); s.wholeAny || typ == nil || s.t.eqValue(typ) || types.IsInterface(typ) || !types.Comparable(typ) {
						return types.Universe.Lookup("any").Type()
					}
				}
			case "ite":
				if len(x.Args) == 3 {
					lt, rt := s.typeOfSpec(x.Args[1]), s.typeOfSpec(x.Args[2])
					switch {
					case isNilWord(x.Args[1]) || rt != nil && types.IsInterface(rt):
						return rt
					case isNilWord(x.Args[2]) || lt != nil && types.IsInterface(lt):
						return lt
					}
					return joinTypes(lt, rt)
				}
			}
		}
		// len and cap are int, so C of nopanic if wraps len(s) + k like the VM.
		if fn, ok := x.Fun.(*ast.Ident); ok && (fn.Name == "len" || fn.Name == "cap") && len(x.Args) == 1 && s.builtinName(fn.Name) {
			return types.Typ[types.Int]
		}
		// a conversion T(e) has type T
		if fn, ok := x.Fun.(*ast.Ident); ok && len(x.Args) == 1 && !ghostWords[fn.Name] && s.t.ghostResult[fn.Name] == nil {
			if _, isVar := s.sc.names[fn.Name]; !isVar {
				if tn, ok := s.lookupTypeName(fn.Name); ok {
					return tn
				}
			}
		}
		// A ghost function declared in a /*@ ... @*/ block: its result type
		// is not in go/types, so the block records it. A predicate of the same
		// name (e.g. raw `predicate originCaller()` shadowing std/realm) is an
		// assertion, not a typed value.
		if fn, ok := x.Fun.(*ast.Ident); ok {
			if s.t.preds[ident(fn.Name)] {
				return nil
			}
			if rt, known := s.t.ghostResult[fn.Name]; known {
				return rt
			}
		}
		// recv.M(...): the method's own result. Without this a chained
		// call -- rlm.Previous().Address() -- cannot be typed, so the
		// outer call has no receiver it can name.
		if sel, ok := x.Fun.(*ast.SelectorExpr); ok {
			if _, f := s.importedFunc(sel); f != nil {
				return soleResult(f)
			}
			recv := s.typeOfSpec(sel.X)
			if recv == nil {
				return nil
			}
			return soleResult(lookupMethod(recv, s.sc.pkg, sel.Sel.Name))
		}
		// A function the package declares, which a specification may call
		// when it is marked `// @ pure`.
		if fn, ok := x.Fun.(*ast.Ident); ok && s.sc.pkg != nil {
			f, _ := s.sc.pkg.Scope().Lookup(fn.Name).(*types.Func)
			return soleResult(f)
		}
	default:
		unlisted(e, 0) // a clause with any other kind is refused by expr
	}
	return nil
}

// joinTypes is the type of an operator's two sides, as Go has it: the typed
// one, or the wider constant. Nil when a side's type is not known.
func joinTypes(lt, rt types.Type) types.Type {
	if lt != nil && !isUntyped(lt) {
		return lt
	}
	if rt != nil && !isUntyped(rt) {
		return rt
	}
	if lt == nil || rt == nil {
		return nil
	}
	if lt.(*types.Basic).Kind() < rt.(*types.Basic).Kind() {
		return rt
	}
	return lt
}

// runeSum: e is a constant built on a rune, which the VM can hold as an int
// where Go has an int32.
func (s *specTrans) runeSum(e ast.Expr) bool {
	typ, ok := s.goType(e).(*types.Basic)
	_, lit := ast.Unparen(e).(*ast.BasicLit)
	return ok && typ.Kind() == types.UntypedRune && !lit
}

// lookupField finds a field of typ, promoted or its own.
func lookupField(typ types.Type, pkg *types.Package, name string) (*types.Var, bool) {
	obj, _, _ := types.LookupFieldOrMethod(typ, true, pkg, name)
	v, ok := obj.(*types.Var)
	return v, ok
}

// goType is e's type with any(...) an any, where typeOfSpec leaves out the
// type of one that Viper's == compares rightly.
func (s *specTrans) goType(e ast.Expr) types.Type {
	defer func(was bool) { s.wholeAny = was }(s.wholeAny)
	s.wholeAny = true
	return s.typeOfSpec(e)
}

func isNilWord(e ast.Expr) bool {
	id, ok := ast.Unparen(e).(*ast.Ident)
	return ok && id.Name == "nil"
}

// into is e, rendered as text, put where a want is wanted. Go converts it by
// itself there: a value that goes into an interface is boxed, nil is not.
func (s *specTrans) into(e ast.Expr, text string, want types.Type) string {
	if want == nil || isNilWord(e) || s.err != "" {
		return text
	}
	if isFloaty(want) {
		return s.toFloat(e, text, want)
	}
	if !types.IsInterface(want) {
		// Gno would not compile it, and the model would read the address as the value.
		// A struct field named for its address, `Tree(b.posts)`, is meant.
		if got := s.goType(e); got != nil && !types.IsInterface(got) && isPointer(got) != isPointer(want) &&
			!isStructValue(deref(got)) && !isStructValue(deref(want)) {
			return s.fail("unsupported: `%s` is a %s and a %s is wanted here", types.ExprString(e), got, want)
		}
		if isString(want) {
			if wide := s.wideList(e); wide != nil {
				return s.fail("unsupported: `%s` is a list of %s and a %s is wanted here", types.ExprString(e), wide, want)
			}
			s.place(e)
		}
		return text
	}
	s.place(e)
	return s.boxed(e, s.value(e, text), want)
}

// place notes the names whose value makes up e, which goes where only a string
// or an interface can be: whatever the prover puts there for them is a string.
func (s *specTrans) place(e ast.Expr) {
	switch x := ast.Unparen(e).(type) {
	case *ast.Ident:
		if s.t.placed != nil {
			s.t.placed[x.Name] = true
		}
	case *ast.BinaryExpr:
		if x.Op == token.ADD {
			s.place(x.X)
			s.place(x.Y)
		}
	case *ast.CallExpr: // a conversion
		if id, ok := x.Fun.(*ast.Ident); ok && len(x.Args) == 1 && s.builtinName(id.Name) && (id.Name == "string" || id.Name == "address" || id.Name == "any") {
			s.place(x.Args[0])
		}
	default:
		unlisted(e, 0) // a name not noted is refused where a string has to be known
	}
}

// wideList is the type of the numbers in e when they may not be bytes: the
// model writes such a list and a string alike, so nothing else tells them apart.
func (s *specTrans) wideList(e ast.Expr) types.Type {
	switch x := ast.Unparen(e).(type) {
	case *ast.BinaryExpr:
		return cmp.Or(s.wideList(x.X), s.wideList(x.Y))
	case *ast.SliceExpr:
		return s.wideList(x.X)
	case *ast.CallExpr:
		switch exprText(x.Fun) {
		case "ite":
			if len(x.Args) == 3 {
				return cmp.Or(s.wideList(x.Args[1]), s.wideList(x.Args[2]))
			}
		case "old":
			if len(x.Args) == 1 {
				return s.wideList(x.Args[0])
			}
		}
	default:
		unlisted(e, 0) // told by its type, below
	}
	var elem types.Type
	switch u := typeUnder(s.goType(e)).(type) {
	case *types.Slice:
		elem = u.Elem()
	case *types.Array:
		elem = u.Elem()
	}
	if elem == nil || intWidth(elem) == "U8" {
		return nil
	}
	return elem
}

// boxed is into for a text that is e's content already (values).
func (s *specTrans) boxed(e ast.Expr, text string, want types.Type) string {
	if s.err != "" || want == nil || !types.IsInterface(want) || isNilWord(e) {
		return text
	}
	typ := s.goType(e)
	if typ == nil {
		return s.fail("unsupported: cannot tell what type `%s` has, and it goes into an interface", types.ExprString(e))
	}
	if types.IsInterface(typ) {
		return text
	}
	if s.runeSum(e) {
		return s.fail("unsupported: `%s` goes into an interface, and the VM may hold it as an int or an int32: write int(...) or int32(...) around it", types.ExprString(e))
	}
	if s.nilBranch(e) {
		return s.fail("unsupported: the nil in `%s` goes into an interface, as nil or as a typed nil: write any(...) around the other branch", types.ExprString(e))
	}
	return s.t.box(text, typ)
}

// nilBranch: e is an ite with a bare nil for one of its values.
func (s *specTrans) nilBranch(e ast.Expr) bool {
	x, ok := ast.Unparen(e).(*ast.CallExpr)
	if !ok {
		return false
	}
	fn, ok := x.Fun.(*ast.Ident)
	if !ok || s.t.declared[fn.Name] || len(x.Args) == 0 {
		return false
	}
	switch fn.Name {
	case "ite":
		return slices.ContainsFunc(x.Args[1:], func(a ast.Expr) bool { return isNilWord(a) || s.nilBranch(a) })
	case "old", "oldAt", "unfolding":
		return s.nilBranch(x.Args[len(x.Args)-1])
	}
	return false
}

// ifaceType is e's type when that is an interface, or nil.
func (s *specTrans) ifaceType(e ast.Expr) types.Type {
	if typ := s.goType(e); typ != nil && types.IsInterface(typ) {
		return typ
	}
	return nil
}

// lookupMethod finds a method on a type, through a pointer and through
// an embedded field, the way a call site reaches it.
func lookupMethod(recv types.Type, pkg *types.Package, name string) *types.Func {
	obj, _, _ := types.LookupFieldOrMethod(recv, true, pkg, name)
	f, _ := obj.(*types.Func)
	return f
}

// soleResult is the type a function returns, when it returns exactly one.
// A specification is an expression, so nothing else can be used in it.
func soleResult(f *types.Func) types.Type {
	if f == nil {
		return nil
	}
	sig, ok := f.Type().(*types.Signature)
	if !ok || sig.Results().Len() != 1 {
		return nil
	}
	return sig.Results().At(0).Type()
}

func (s *specTrans) selector(x *ast.SelectorExpr) string {
	x = throughStar(x)
	// The clause has no file position of its own; blame the declaration it
	// sits on, so a colliding sibling struct refuses instead of emitting a
	// field nothing declares.
	span := noSpan
	if s.fd != nil {
		span = s.fd.GetSpan()
	}
	if _, why := s.importedPkg(x.X); why != "" {
		return s.fail("%s", why)
	}
	if v := s.importedVar(x); v != nil {
		if !frozenPkg(v.Pkg()) {
			return s.fail("`%s` is a variable of %s, which may change it at any call", exprText(x), v.Pkg().Path())
		}
		return s.t.frozenImport(v)
	}
	base := s.typeOfSpec(x.X)
	if base == nil {
		return s.fail("cannot tell what `%s` is", exprText(x.X))
	}
	owner := s.t.typeNameOf(base)
	if owner == "" {
		return s.fail("`%s` is not a struct", exprText(x.X))
	}
	// A promoted field belongs to the embedded struct that declares it, so
	// the contract has to walk down to it exactly as the code does.
	if obj, idx, _ := types.LookupFieldOrMethod(base, true, s.sc.pkg, x.Sel.Name); obj != nil {
		if path := embedFields(base, idx); len(path) > 0 {
			projected, ptyp, penc, ok := s.t.projectEmbedded(s.expr(x.X), base, s.encOf(x.X, base), path)
			inner := ""
			if ok {
				inner = s.t.ownerOfType(ptyp, penc)
			}
			if inner == "" {
				return s.fail("`%s` is promoted through an embedded field this cannot read out", x.Sel.Name)
			}
			if penc != "Ref" && isStructValue(ptyp) {
				return fmt.Sprintf("%s.%s", projected, destructor(inner, x.Sel.Name))
			}
			s.t.heapFieldsFor(inner, ptyp, span)
			return fmt.Sprintf("%s.%s_%s%s", projected, inner, x.Sel.Name, dot(s.cellOf(x)))
		}
	}
	if m := s.t.objModelAt(base); m != nil && m.opaque && s.hasField(base, x.Sel.Name) {
		return s.opaqueField(x.Sel.Name, base, m, s.expr(x.X))
	}
	if !s.hasField(base, x.Sel.Name) {
		return s.fail("`%s` has no field %s", owner, x.Sel.Name)
	}
	if _, seen := lookupField(base, s.sc.pkg, x.Sel.Name); !seen {
		if why := s.t.hiddenField(base, x.Sel.Name); why != "" {
			return s.fail("%s", why)
		}
	}
	cell := s.cellOf(x)
	// An addressed struct local keeps its fields on the heap under its cell
	// (or closure capture box), matching translate.go's heapStructLoc.
	if id, ok := x.X.(*ast.Ident); ok && s.inBody && !s.sc.bound[id.Name] && isStructValue(base) {
		gnoName := id.Name
		if gno, ok := s.sc.renamed[id.Name]; ok {
			gnoName = gno
		}
		if key, boxed := s.t.boxedStruct[gnoName]; boxed {
			loc := s.t.cellName(gnoName)
			if capLoc, captured := s.t.boxCell[gnoName]; captured {
				loc = capLoc
			}
			owner := s.t.heapOwner(key)
			s.t.heapFieldsFor(owner, base, span)
			return fmt.Sprintf("%s.%s_%s%s", loc, owner, x.Sel.Name, dot(cell))
		}
	}
	text := s.expr(x.X)
	// o.a.n where o.a is a struct field held as a heap object: a.n is a
	// location in it, as it is in the code, not a destructor on a value.
	if inner, ok := x.X.(*ast.SelectorExpr); ok && s.refStructOf(inner) != "" {
		s.t.heapFieldsFor(owner, base, span)
		return fmt.Sprintf("%s.%s_%s%s", text, owner, x.Sel.Name, dot(cell))
	}
	// A struct global held as an object (see globalStructFields) keeps its
	// fields on the heap, as the code reads them, though Go holds a value.
	if id, ok := x.X.(*ast.Ident); ok && isStructValue(base) && s.t.globals[id.Name] == "Ref" {
		if _, local := s.sc.names[id.Name]; !local {
			if key := strings.TrimSuffix(s.t.adtFor(base), "_v"); key != "" {
				owner := s.t.heapOwner(key)
				s.t.heapFieldsFor(owner, base, span)
				return fmt.Sprintf("%s.%s_%s%s", text, owner, x.Sel.Name, dot(cell))
			}
		}
	}
	// A struct behind a pointer keeps its fields on the heap; a struct value
	// is an ADT, whose fields are read with a destructor -- and the ADT holds
	// the value itself, since copying a struct copies the field.
	if isStructValue(base) {
		s.t.heapOrAdt(base)
		return fmt.Sprintf("%s.%s", text, destructor(owner, x.Sel.Name))
	}
	s.t.heapFieldsFor(owner, base, span)
	return fmt.Sprintf("%s.%s_%s%s", text, owner, x.Sel.Name, dot(cell))
}

func (s *specTrans) hasField(typ types.Type, name string) bool {
	if ptr, ok := typ.Underlying().(*types.Pointer); ok {
		typ = ptr.Elem()
	}
	st, ok := typ.Underlying().(*types.Struct)
	if !ok {
		return false
	}
	for i := 0; i < st.NumFields(); i++ {
		if st.Field(i).Name() == name {
			return true
		}
	}
	return false
}

// exprHasResource reports whether e contains a Viper permission/resource
// assertion (acc/owns/reads/predicate call outside unfolding/perm), which
// Viper rejects inside pure boolean operators (||, !, ==, !=, ==> LHS, ite cond).
func (s *specTrans) exprHasResource(e ast.Expr) bool {
	if e == nil {
		return false
	}
	switch x := e.(type) {
	case *ast.ParenExpr:
		return s.exprHasResource(x.X)
	case *ast.UnaryExpr:
		return s.exprHasResource(x.X)
	case *ast.BinaryExpr:
		return s.exprHasResource(x.X) || s.exprHasResource(x.Y)
	case *ast.CallExpr:
		if id, ok := x.Fun.(*ast.Ident); ok {
			switch id.Name {
			case "perm":
				return false
			case "unfolding":
				if len(x.Args) == 2 {
					return s.exprHasResource(x.Args[1])
				}
				return false
			case "acc", "accAll", "owns", "reads", "ownsAll", "readsAll", "validTree", "readTree", "ClosureEnv":
				return true
			case "implies":
				if len(x.Args) == 2 {
					return s.exprHasResource(x.Args[0]) || s.exprHasResource(x.Args[1])
				}
			case "ite":
				if len(x.Args) == 3 {
					return s.exprHasResource(x.Args[0]) || s.exprHasResource(x.Args[1]) || s.exprHasResource(x.Args[2])
				}
			case "old":
				if len(x.Args) == 1 {
					return s.exprHasResource(x.Args[0])
				}
			default:
				if s.t.preds[id.Name] || s.t.preds[ident(id.Name)] {
					return true
				}
			}
		}
	default:
		unlisted(e, 0) // Viper itself rejects a permission anywhere else
	}
	return false
}

func (s *specTrans) unary(x *ast.UnaryExpr) string {
	switch x.Op.String() {
	case "!":
		if s.exprHasResource(x.X) {
			return s.fail("permission or predicate assertion is not allowed inside unary !")
		}
		out := s.expr(x.X)
		if sv := s.knownSort(x.X); sv != "" && sv != "Bool" {
			return s.fail("type mismatch in specification: unary ! expects Bool, got %s", sv)
		}
		return "!(" + out + ")"
	case "-":
		out := s.expr(x.X)
		sv := s.knownSort(x.X)
		if sv != "" && sv != "Int" && sv != "Flt" {
			return s.fail("type mismatch in specification: unary - expects numeric operand, got %s", sv)
		}
		if sv == "Flt" || isFloaty(s.typeOfSpec(x.X)) {
			return fmt.Sprintf("fNeg(%s)", out)
		}
		return s.wrapped(x.X, "-("+out+")")
	}
	return s.fail("unary %s is not in the ghost language", x.Op)
}

func (s *specTrans) binary(x *ast.BinaryExpr) string {
	op := x.Op.String()
	// Short-circuit: the right side's tests are owed only where it is read.
	if op == "&&" || op == "||" {
		if op == "||" && (s.exprHasResource(x.X) || s.exprHasResource(x.Y)) {
			return s.fail("permission or predicate assertion is not allowed inside || (use ==> or ite instead)")
		}
		left, dl := s.sub(x.X)
		right, dr := s.sub(x.Y)
		if ls := s.knownSort(x.X); ls != "" && ls != "Bool" {
			return s.fail("type mismatch in specification: operator %s expects Bool, got %s", op, ls)
		}
		if rs := s.knownSort(x.Y); rs != "" && rs != "Bool" {
			return s.fail("type mismatch in specification: operator %s expects Bool, got %s", op, rs)
		}
		s.owe(dl)
		if dr != "" {
			if op == "&&" && strings.Contains(left, "acc(") {
				s.owe(dr) // a permission is no guard: the test is owed outright
			} else if op == "&&" {
				s.owe(fmt.Sprintf("(%s ==> %s)", left, dr))
			} else {
				s.owe(fmt.Sprintf("(!(%s) ==> %s)", left, dr))
			}
		}
		return fmt.Sprintf("%s %s %s", left, op, right)
	}
	if (op == "==" || op == "!=") && (s.exprHasResource(x.X) || s.exprHasResource(x.Y)) {
		return s.fail("permission or predicate assertion is not allowed inside %s", op)
	}
	left, right := s.expr(x.X), s.expr(x.Y)
	if op == "==" || op == "!=" {
		left, right = s.values(x.X, left, x.Y, right)
	}
	lt, rt := s.typeOfSpec(x.X), s.typeOfSpec(x.Y)
	ls, rs := s.knownSort(x.X), s.knownSort(x.Y)
	strOp := s.isStringOperand(x.X) || s.isStringOperand(x.Y)
	fltOp := isFloaty(lt) || isFloaty(rt)
	if fltOp && op != "&&" && op != "||" && op != "%" {
		okF := func(sv string, typ types.Type) bool {
			return sv == "" || sv == "Flt" || (sv == "Int" && isUntyped(typ))
		}
		if !okF(ls, lt) || !okF(rs, rt) {
			return s.fail("type mismatch in specification: float operator %s expects numeric operands, got %s and %s", op, ls, rs)
		}
		typ := joinTypes(lt, rt)
		left, right = s.toFloat(x.X, left, typ), s.toFloat(x.Y, right, typ)
	}
	switch op {
	case "+", "-", "*", "/", "%", "<", "<=", ">", ">=":
		if strOp && (op == "+" || op == "<" || op == "<=" || op == ">" || op == ">=") {
			if (ls != "" && ls != "Seq[Int]") || (rs != "" && rs != "Seq[Int]") {
				return s.fail("type mismatch in specification: string operator %s expects string operands, got %s and %s", op, ls, rs)
			}
		} else if fltOp && op != "%" {
			// Already type-checked and coerced above.
		} else {
			if ls != "" && ls != "Int" {
				return s.fail("type mismatch in specification: operator %s expects Int, got %s", op, ls)
			}
			if rs != "" && rs != "Int" {
				return s.fail("type mismatch in specification: operator %s expects Int, got %s", op, rs)
			}
		}
	}
	switch op {
	case "&&", "||", "+", "-", "*", "==", "!=", "<=", ">=", "<", ">":
		if s.t.specWrap && (op == "+" || op == "-" || op == "*") && !strOp && !fltOp {
			return s.wrapped(x, fmt.Sprintf("(%s %s %s)", left, op, right))
		}
	case "/":
		if fltOp {
			v := fmt.Sprintf("fDiv(%s, %s)", left, right)
			if isFloat32Type(lt) || isFloat32Type(rt) {
				return "fRound32(" + v + ")"
			}
			return v
		}
		if s.t.specWrap {
			// MinInt / -1 wraps on the VM, as the body's division does.
			v := fmt.Sprintf("gnoQuo(%s, %s)", left, right)
			return fmt.Sprintf("(%s == -1 ? %s : %s)", right, s.wrapped(x, "-("+left+")"), v)
		}
		// Not Viper's \\: that one is Euclidean. See gnoQuo in the prelude.
		return fmt.Sprintf("gnoQuo(%s, %s)", left, right)
	case "%":
		return fmt.Sprintf("gnoRem(%s, %s)", left, right)
	default:
		return s.fail("operator %s is not in the ghost language", op)
	}
	// A float is an uninterpreted value, so an operator on one is the
	// domain's function -- Viper would otherwise read `+` on it as
	// permission arithmetic. Equality uses fEq (no reflexivity axiom, NaN != NaN).
	if fltOp {
		f32 := isFloat32Type(lt) || isFloat32Type(rt)
		round := func(v string) string {
			if f32 {
				return "fRound32(" + v + ")"
			}
			return v
		}
		switch op {
		case "==":
			return fmt.Sprintf("fEq(%s, %s)", left, right)
		case "!=":
			return fmt.Sprintf("!fEq(%s, %s)", left, right)
		case "<":
			return fmt.Sprintf("fLt(%s, %s)", left, right)
		case ">":
			return fmt.Sprintf("fLt(%s, %s)", right, left)
		case "<=":
			return fmt.Sprintf("fLe(%s, %s)", left, right)
		case ">=":
			return fmt.Sprintf("fLe(%s, %s)", right, left)
		case "+":
			return round(fmt.Sprintf("fAdd(%s, %s)", left, right))
		case "-":
			return round(fmt.Sprintf("fSub(%s, %s)", left, right))
		case "*":
			return round(fmt.Sprintf("fMul(%s, %s)", left, right))
		}
		return s.fail("operator %s on a float is not in the ghost language", op)
	}
	// A struct or array holding a float or blank `_` field expands via floatEq
	// (matching code translation in translate.go so specs and code agree).
	// Interface equality/inequality in specs always matches Gno runtime ==
	// via ifaceEq / ifaceRefEq so non-reflexive NaN (`a != a`) and blank-field
	// structs agree between code and specification even when the package itself
	// mentions no local float type.
	if op == "==" || op == "!=" {
		lt, rt := s.typeOfSpec(x.X), s.typeOfSpec(x.Y)
		lNil, rNil := isNilWord(x.X), isNilWord(x.Y)
		if rNil && !lNil && ls != "" && ls != "Ref" {
			return s.fail("type mismatch in specification: cannot compare %s with nil", ls)
		}
		if lNil && !rNil && rs != "" && rs != "Ref" {
			return s.fail("type mismatch in specification: cannot compare nil with %s", rs)
		}
		if !isNilWord(x.X) && !isNilWord(x.Y) {
			left, right = s.boxed(x.X, left, s.ifaceType(x.Y)), s.boxed(x.Y, right, s.ifaceType(x.X))
		}
		// Viper's == is sameness, which a NaN breaks: with a side of unknown
		// type and nothing plain on the other, that could be the wrong one.
		if !lNil && !rNil && s.err == "" && !s.plainSame(x.X, lt) && !s.plainSame(x.Y, rt) && (lt == nil || rt == nil) {
			return s.fail("cannot tell what type %s compares, so whether it is plain sameness is not known, which is unsupported", types.ExprString(x))
		}
		if lt != nil && rt != nil && !lNil && !rNil && !isUntypedNil(lt) && !isUntypedNil(rt) {
			li, ri := types.IsInterface(nonNil(lt)), types.IsInterface(nonNil(rt))
			if li || ri {
				var sp gnolang.Span
				if s.fd != nil {
					sp = s.fd.GetSpan()
				}
				if eq, handled := s.t.ifaceEq(lt, rt, left, right, sp); handled {
					if op == "!=" {
						return "!(" + eq + ")"
					}
					return eq
				}
			}
			// Reject obvious Viper sort mismatches between two non-interface concrete
			// types (e.g. `res0 == "hello"` on an int result) before emitting Viper.
			if !li && !ri {
				if lv, rv := s.viperSortOfSpec(x.X, lt), s.viperSortOfSpec(x.Y, rt); lv != "" && rv != "" && lv != rv {
					return s.fail("type mismatch in specification: cannot compare %s (%s) with %s (%s)", lt, lv, rt, rv)
				}
			}
		}
		if (s.t.eqValue(lt) || s.t.eqValue(rt)) && lt != nil && rt != nil &&
			!types.IsInterface(lt) && !types.IsInterface(rt) {
			typ := lt
			if !s.t.eqValue(typ) {
				typ = rt
			}
			var sp gnolang.Span
			if s.fd != nil {
				sp = s.fd.GetSpan()
			}
			if eq, ok := s.t.floatEq(typ, left, right, sp); ok {
				if op == "!=" {
					return "!(" + eq + ")"
				}
				return eq
			}
			return s.fail("equality on a type holding a float or a blank field is unsupported: fEq cannot encode this shape")
		}
	}
	// Comparing strings means comparing byte sequences, and Viper has no
	// ordering on those: the prelude defines one. Joining them is ++, not
	// +, which on a sequence means something else.
	if s.isStringOperand(x.X) || s.isStringOperand(x.Y) {
		switch op {
		case "+":
			return fmt.Sprintf("(%s ++ %s)", left, right)
		case "<":
			return fmt.Sprintf("strLt(%s, %s)", left, right)
		case ">":
			return fmt.Sprintf("strLt(%s, %s)", right, left)
		case "<=":
			return fmt.Sprintf("!strLt(%s, %s)", right, left)
		case ">=":
			return fmt.Sprintf("!strLt(%s, %s)", left, right)
		}
	}
	// A slice compared against nil in a contract uses isNilSlice so zero
	// slice headers (`var s []T`, `[]T(nil)`, zero struct fields) compare == nil.
	if op == "==" || op == "!=" {
		lNil, rNil := isNilWord(x.X), isNilWord(x.Y)
		if other := map[bool]ast.Expr{true: x.X, false: x.Y}[rNil]; lNil != rNil && s.goType(other) == nil {
			return s.fail("unsupported: cannot tell what type `%s` has, and it is compared with nil", types.ExprString(other))
		}
		if rNil && isSliceType(s.typeOfSpec(x.X)) {
			s.t.nilSliceHelper()
			if op == "!=" {
				return fmt.Sprintf("!isNilSlice(%s)", left)
			}
			return fmt.Sprintf("isNilSlice(%s)", left)
		}
		if lNil && isSliceType(s.typeOfSpec(x.Y)) {
			s.t.nilSliceHelper()
			if op == "!=" {
				return fmt.Sprintf("!isNilSlice(%s)", right)
			}
			return fmt.Sprintf("isNilSlice(%s)", right)
		}
	}
	return fmt.Sprintf("%s %s %s", left, op, right)
}

// wrapped is v under the VM's wrap when the translator reads C of nopanic if
// (specWrap); an operand of unknown type there is refused, not left exact.
func (s *specTrans) wrapped(x ast.Expr, v string) string {
	if !s.t.specWrap {
		return v
	}
	typ := s.typeOfSpec(x)
	if isUntyped(typ) {
		return v
	}
	if typ == nil {
		return s.fail("arithmetic on an operand of unknown type: %s", types.ExprString(x))
	}
	return wrapTo(typ, v)
}

// builtinName reports that name is not shadowed by a spec binder or the package.
func (s *specTrans) builtinName(name string) bool {
	if _, ok := s.sc.names[name]; ok {
		return false
	}
	return s.sc.pkg == nil || s.sc.pkg.Scope().Lookup(name) == nil
}

func isUntyped(typ types.Type) bool {
	b, ok := typ.(*types.Basic)
	return ok && b.Info()&types.IsUntyped != 0
}

// isFloaty reports whether a type is a float, whose operators go to the
// uninterpreted domain rather than to Viper's own.
func isFloaty(typ types.Type) bool {
	if typ == nil {
		return false
	}
	b, ok := typ.Underlying().(*types.Basic)
	return ok && b.Info()&types.IsFloat != 0
}

func isStringy(typ types.Type) bool {
	if typ == nil {
		return false
	}
	b, ok := typ.Underlying().(*types.Basic)
	return ok && b.Info()&types.IsString != 0
}

// isStringOperand: a string-typed expression or a string literal.
func (s *specTrans) isStringOperand(e ast.Expr) bool {
	if lit, ok := ast.Unparen(e).(*ast.BasicLit); ok {
		return lit.Kind.String() == "STRING"
	}
	return isStringy(s.typeOfSpec(e))
}

// opaqueField names a field of an imported object held opaque. The package
// that declares the type owns the field, so no fact about it is ours: the
// claim reads an uninterpreted function minted per call site, so two reads
// -- an old one and a current one -- are never assumed equal. The other
// package may change the field between transactions.
func (s *specTrans) opaqueField(name string, base types.Type, m *objModel, recv string) string {
	st := m.structType()
	f := fieldNamed(st, name)
	if f == nil {
		return s.fail("`%s` has no field %s", m.arg, name)
	}
	res := s.t.viperOf(f.Type())
	if res == "" {
		return s.fail("the field %s of %s has no Viper type", name, m.arg)
	}
	fn := fmt.Sprintf("unsupported_field_%s_%s_opaque%d", m.suffix, name, s.t.tmp)
	s.t.tmp++
	s.t.declared[fn], s.t.pure[fn], s.t.results[fn] = true, true, 1
	s.t.sigs[fn] = res
	s.t.extern[fn] = fmt.Sprintf("// the field %s of %s, which that package declares: held opaque, so nothing is known of it\nfunction %s(a0: Ref): %s\n",
		name, m.arg, fn, res)
	s.t.externOrder = append(s.t.externOrder, fn)
	return fmt.Sprintf("%s(%s)", fn, recv)
}

// Another package owns the object and changes it between transactions, so
// the call is a fresh unknown: a Viper function with no contract, minted per
// call site, which keeps two evaluations -- an old one and a current one --
// from being assumed equal. A method call in a body is the same call, but as
// a method stub it is unconstrained on every invocation already.
func (s *specTrans) opaqueMethodCall(sel *ast.SelectorExpr, args []ast.Expr) string {
	recv := s.typeOfSpec(sel.X)
	m := s.t.objModelAt(recv)
	if m == nil || !m.opaque {
		return ""
	}
	obj, _, _ := types.LookupFieldOrMethod(recv, true, s.sc.pkg, sel.Sel.Name)
	f, ok := obj.(*types.Func)
	if !ok {
		return ""
	}
	sig, ok := f.Type().(*types.Signature)
	if !ok || sig.Results().Len() != 1 {
		return s.fail("calling %s on the opaque %s: only a one-result method may appear in a specification", sel.Sel.Name, m.arg)
	}
	res := s.t.viperOf(sig.Results().At(0).Type())
	if res == "" {
		return s.fail("the result of %s on the opaque %s has no Viper type", sel.Sel.Name, m.arg)
	}
	params := []string{"a0: " + map[bool]string{true: "Ref", false: s.t.viperOf(recv)}[s.t.viperOf(recv) == ""]}
	vals := []string{s.expr(sel.X)}
	for i, a := range args {
		typ := s.t.viperOf(s.typeOfSpec(a))
		if typ == "" {
			return s.fail("argument %d of %s on the opaque %s has no Viper type", i+1, sel.Sel.Name, m.arg)
		}
		params = append(params, fmt.Sprintf("a%d: %s", i+1, typ))
		vals = append(vals, s.expr(a))
	}
	name := fmt.Sprintf("%s_opaque%d", methodName(s.t.typeNameOf(recv), sel.Sel.Name), s.t.tmp)
	s.t.tmp++
	decl := fmt.Sprintf("// a call through a %s, held opaque: a fresh unknown every time\nfunction %s(%s): %s\n",
		m.arg, name, strings.Join(params, ", "), res)
	s.t.declared[name], s.t.pure[name], s.t.results[name] = true, true, 1
	s.t.sigs[name] = res
	s.t.extern[name] = decl
	s.t.externOrder = append(s.t.externOrder, name)
	return fmt.Sprintf("%s(%s)", name, strings.Join(vals, ", "))
}

// realmFrameCall maps a realm method to its frame reading in a specification,
// the same expression a call site in the body gets (gnoprove-realms.md §2).
// It returns "" for a realm method the frame model does not read.
func (s *specTrans) realmFrameCall(name, recv string) string {
	t := s.t
	switch name {
	case "IsCurrent":
		// A crossing function's contract runs before it mints its own frame,
		// and the caller's cur is not that frame: refuse rather than equate them.
		if t.topEntry != "" {
			return s.fail("IsCurrent in a crossing function's contract is not modelled (the callee's frame is not the caller's)")
		}
		if t.top == "" {
			return s.fail("IsCurrent reads the caller's frame, and this declaration takes no ghost top")
		}
		t.declareFrameOf()
		return fmt.Sprintf("(frameOf(%s) == %s)", recv, t.top)
	case "Previous":
		t.declareFrameOf()
		t.declareFrameHelp("framePrev")
		return fmt.Sprintf("framePrev(frameOf(%s))", recv)
	case "PkgPath":
		t.declareFrameHelp("frameRealmPath")
		return fmt.Sprintf("frameRealmPath(%s)", recv)
	case "Address":
		t.declareFrameHelp("frameRealmAddr")
		return fmt.Sprintf("frameRealmAddr(%s)", recv)
	case "IsUser":
		t.declareFrameHelp("frameIsUser")
		return fmt.Sprintf("frameIsUser(%s)", recv)
	case "IsUserCall":
		t.declareFrameHelp("frameIsUserCall")
		return fmt.Sprintf("frameIsUserCall(%s)", recv)
	case "IsUserRun":
		t.declareFrameHelp("frameIsUserRun")
		return fmt.Sprintf("frameIsUserRun(%s)", recv)
	case "IsCode":
		t.declareFrameHelp("frameIsCode")
		return fmt.Sprintf("frameIsCode(%s)", recv)
	}
	return ""
}

// compositeLit is a struct value written in a clause, T{} or T{Field: e}:
// Viper builds a struct value with its ADT constructor, and a field left out
// takes its zero, which is what Go gives it.
func (s *specTrans) compositeLit(x *ast.CompositeLit) string {
	typ := s.t.resolveTypeName(exprText(x.Type))
	if typ == nil {
		return s.fail("cannot tell what type `%s` names", exprText(x.Type))
	}
	st, ok := typ.Underlying().(*types.Struct)
	if !ok {
		return s.fail("a composite literal of `%s` in a specification: only a struct value is a term here", exprText(x.Type))
	}
	key := s.t.structKeyOf(typ)
	if s.t.adtFor(typ) == "" {
		return s.fail("a composite literal of `%s` in a specification: its value has no encoding here", exprText(x.Type))
	}
	fields := s.t.fields[key]
	if len(fields) < st.NumFields() {
		return s.fail("a composite literal of `%s` in a specification: its fields are not known here", exprText(x.Type))
	}
	vals := make([]string, len(fields))
	done := make([]bool, len(fields))
	for i, el := range x.Elts {
		if kv, isKV := el.(*ast.KeyValueExpr); isKV {
			id, isID := kv.Key.(*ast.Ident)
			if !isID {
				return s.fail("a composite literal of `%s` in a specification: a key must name a field", exprText(x.Type))
			}
			at := -1
			for j, f := range fields {
				if f.name == id.Name {
					at = j
				}
			}
			if at < 0 {
				return s.fail("a composite literal of `%s` in a specification: it has no field `%s`", exprText(x.Type), id.Name)
			}
			if ft := s.typeOfSpec(kv.Value); ft != nil && fields[at].goTyp != nil && !specTypesCompatible(s.t, ft, fields[at].goTyp) {
				return s.fail("a composite literal of `%s`: field `%s` has type %s, expected %s", exprText(x.Type), id.Name, s.t.viperOf(ft), s.t.viperOf(fields[at].goTyp))
			}
			vals[at], done[at] = s.into(kv.Value, s.expr(kv.Value), fields[at].goTyp), true
			continue
		}
		if i >= len(fields) {
			return s.fail("a composite literal of `%s` in a specification: more values than fields", exprText(x.Type))
		}
		if ft := s.typeOfSpec(el); ft != nil && fields[i].goTyp != nil && !specTypesCompatible(s.t, ft, fields[i].goTyp) {
			return s.fail("a composite literal of `%s`: field `%s` has type %s, expected %s", exprText(x.Type), fields[i].name, s.t.viperOf(ft), s.t.viperOf(fields[i].goTyp))
		}
		vals[i], done[i] = s.into(el, s.expr(el), fields[i].goTyp), true
	}
	for i, f := range fields {
		if done[i] {
			continue
		}
		if vals[i] = s.t.fieldZero(f); vals[i] == "" {
			return s.fail("a composite literal of `%s` in a specification: the zero of field `%s` has no literal", exprText(x.Type), f.name)
		}
	}
	return fmt.Sprintf("%s(%s)", ctorName(key), strings.Join(vals, ", "))
}

// hiddenFunc: a call to name in this rule could mean a variable of the
// function: one that holds a function, or one that hides the package's name.
// A realm word has its own refusal (realmWordBound).
func (s *specTrans) hiddenFunc(name string) bool {
	if s.t.realmContext[name] {
		return false
	}
	typ, own := s.sc.names[name]
	isFunc := false
	if typ != nil {
		_, isFunc = typ.Underlying().(*types.Signature)
	}
	if s.inBody {
		fn, used := s.t.bodyNames[name]
		own, isFunc = own || used, isFunc || fn
	}
	return isFunc || own && s.sc.pkg != nil && s.sc.pkg.Scope().Lookup(name) != nil
}

// importedPkg is the package a clause's qualifier names: clauses use package
// names, so one this file gives to another package, or two share, is refused.
func (s *specTrans) importedPkg(x ast.Expr) (p *types.Package, why string) {
	id, ok := x.(*ast.Ident)
	if !ok || s.sc.names[id.Name] != nil || s.t.ti == nil || s.t.ti.pkg == nil {
		return nil, ""
	}
	p, here := s.t.ti.importNamed(id.Name)
	if _, own := s.t.bodyNames[id.Name]; own && p != nil && s.inBody {
		return nil, fmt.Sprintf("`%s` is an import and also a variable of this function, which is unsupported: rename the variable", id.Name)
	}
	if here != nil {
		return nil, fmt.Sprintf("`%s` is this file's name for %s, and also the name of %s: rename the import", id.Name, here.Path(), p.Path())
	}
	return p, ""
}

// importedFunc resolves pkg.F, pkg an import rather than a name in scope, to
// the Viper name a call site in the body gets, and F's go/types object.
func (s *specTrans) importedFunc(sel *ast.SelectorExpr) (string, *types.Func) {
	p, _ := s.importedPkg(sel.X)
	if p == nil {
		return "", nil
	}
	f, _ := p.Scope().Lookup(sel.Sel.Name).(*types.Func)
	return ident(p.Name() + "_" + sel.Sel.Name), f
}

// importedVar resolves pkg.V, pkg an import rather than a name in scope.
func (s *specTrans) importedVar(sel *ast.SelectorExpr) *types.Var {
	p, _ := s.importedPkg(sel.X)
	if p == nil {
		return nil
	}
	v, _ := p.Scope().Lookup(sel.Sel.Name).(*types.Var)
	return v
}

// pureOwnedBy refuses a pure name a foreign f's call resolves to when no
// contract bound to f declared it: names are not one-to-one with Go
// functions, so a local `globalread_ReadPlus` must not stand in for f.
func (t *translator) pureOwnedBy(name string, f *types.Func) string {
	if f == nil || t.isLocalPkg(f.Pkg()) || !t.pure[name] {
		return ""
	}
	if slices.ContainsFunc(t.assumeObj[name], func(o *types.Func) bool { return foreignObjKey(o) == foreignObjKey(f) }) {
		return ""
	}
	return "shares its Viper name " + name + " with another declaration"
}

// funcCalled is the Gno function or method x calls, or nil.
func (s *specTrans) funcCalled(x *ast.CallExpr) *types.Func {
	switch fn := ast.Unparen(x.Fun).(type) {
	case *ast.SelectorExpr:
		if _, f := s.importedFunc(fn); f != nil {
			return f
		}
		if recv := s.typeOfSpec(fn.X); recv != nil {
			return lookupMethod(recv, s.sc.pkg, fn.Sel.Name)
		}
	case *ast.Ident:
		if s.sc.pkg != nil {
			f, _ := s.sc.pkg.Scope().Lookup(fn.Name).(*types.Func)
			return f
		}
	default:
		unlisted(fn, 0) // no name to call: refused by call
	}
	return nil
}

func (s *specTrans) call(x *ast.CallExpr) string {
	if id, ok := x.Fun.(*ast.Ident); ok && s.hiddenFunc(id.Name) {
		return s.fail("%s is also a variable of this function, so which one the call means is not known, which is unsupported: rename the variable", id.Name)
	}
	if f := s.funcCalled(x); f != nil && f.Type().(*types.Signature).Variadic() && !x.Ellipsis.IsValid() {
		return s.fail("unsupported: %s takes any number of arguments (...), which a specification cannot gather into a slice: pass it one, as %s(xs...)", exprText(x.Fun), exprText(x.Fun))
	}
	// pkg.F(a): an imported function, named as the body names a call to it.
	// Only a pure one (an `assume pure func`) is a Viper function.
	if sel, isSel := x.Fun.(*ast.SelectorExpr); isSel {
		if _, why := s.importedPkg(sel.X); why != "" {
			return s.fail("%s", why)
		}
		if name, f := s.importedFunc(sel); name != "" {
			if !s.t.pure[name] && s.t.useGnoSpec(f) {
				if !s.t.declareGnoSpecCall(f, name) {
					why := s.t.gnoSpecReason(f)
					if why == "" {
						why = "it has no shape a pure function may carry"
					}
					return s.fail("`%s` %s, so it is not a pure function a specification may call", exprText(x.Fun), why)
				}
			}
			if !s.t.pure[name] {
				return s.fail("`%s` has no pure contract, so a specification cannot call it", exprText(x.Fun))
			}
			if why := s.t.pureOwnedBy(name, f); why != "" {
				return s.fail("`%s` %s, so a specification cannot call it", exprText(x.Fun), why)
			}
			args := make([]string, len(x.Args))
			for i, a := range x.Args {
				args[i] = s.expr(a)
				if f == nil {
					continue // a package whose source was not found
				}
				if ps := f.Type().(*types.Signature).Params(); i < ps.Len() {
					args[i] = s.into(a, args[i], ps.At(i).Type())
				}
			}
			return fmt.Sprintf("%s(%s)", name, strings.Join(args, ", "))
		}
	}
	// x.M(a): a method, named the way the code translator names it. Only a
	// pure function may appear in a Viper expression, so M had better be
	// marked `// @ pure`. A method on an opaque imported object is the
	// exception: it is a fresh unknown at every call site.
	if sel, isSel := x.Fun.(*ast.SelectorExpr); isSel {
		recv := s.typeOfSpec(sel.X)
		if recv == nil {
			return s.fail("cannot tell what `%s` is", exprText(sel.X))
		}
		if s.t.frameMode() && (isRealmType(recv) || isRuntimeRealmType(recv)) {
			if out := s.realmFrameCall(sel.Sel.Name, s.expr(sel.X)); out != "" {
				return out
			}
		}
		if out := s.opaqueMethodCall(sel, x.Args); out != "" {
			return out
		}
		// The method's own receiver decides the name, as it does at a call
		// site: an aliased or promoted method belongs to the type that
		// declares it, not to the one written here.
		recvName := s.t.typeNameOf(recv)
		base := s.expr(sel.X)
		obj, idx, _ := types.LookupFieldOrMethod(recv, true, s.sc.pkg, sel.Sel.Name)
		var fn *types.Func
		if obj != nil {
			if f, isFunc := obj.(*types.Func); isFunc {
				fn = f
				if sig, isSig := f.Type().(*types.Signature); isSig && sig.Recv() != nil {
					recvName = s.t.typeNameOf(deref(sig.Recv().Type()))
				}
			}
		}
		// The std/realm module declares its methods on the ghost `realm`
		// type, not on runtime.Realm, so name the receiver that way.
		if isRealmType(recv) || isRuntimeRealmType(recv) {
			if ghost := s.t.typeNameOf(s.t.resolveTypeName("realm")); ghost != "" {
				recvName = ghost
			}
		}
		// A promoted method's receiver is the embedded field. Naming the
		// method after the type that declares it but passing the struct
		// that embeds it states the contract about the wrong object.
		projectedToADT := false
		if path := embedFields(recv, idx); len(path) > 0 {
			projected, _, penc, ok := s.t.projectEmbedded(base, recv, s.encOf(sel.X, recv), path)
			if !ok {
				return s.fail("`%s` is promoted through an embedded field this cannot read out", sel.Sel.Name)
			}
			base = projected
			projectedToADT = penc != "Ref"
		}
		// A value-map tree has no method a specification may call: Viper
		// takes a pure function as a term there, so Get reads treeStored
		// and Has is its null test. Set writes the tree, so a contract
		// cannot name it at all.
		if s.t.tinv.pkgMap && isAvlTree(recv) {
			switch sel.Sel.Name {
			case "Get":
				if len(x.Args) == 1 {
					return fmt.Sprintf("treeStored(%s, %s)", base, s.expr(x.Args[0]))
				}
			case "Has":
				if len(x.Args) == 1 {
					return fmt.Sprintf("(treeStored(%s, %s) != null)", base, s.expr(x.Args[0]))
				}
			case "Set":
				return s.fail("calling Set in a specification is unsupported: a contract cannot write the value-map tree")
			}
		}
		name := methodName(recvName, sel.Sel.Name)
		// A Gno package's generated spec declares its API where a clause
		// calls it, unless a spec module already did. A method that reads
		// heap or has no explicit pure contract is refused.
		if !s.t.pure[name] && fn != nil && s.t.useGnoSpec(fn) {
			if !s.t.declared[name] {
				s.t.declareGnoSpecCall(fn, name)
			}
			if !s.t.pure[name] {
				why := s.t.gnoSpecReason(fn)
				if why == "" {
					why = "it has no shape a pure function may carry"
				}
				return s.fail("`%s` %s, so a specification cannot call it", exprText(x.Fun), why)
			}
		}
		if isRealmType(recv) || isRuntimeRealmType(recv) {
			if !s.t.pure[name] && !s.t.pureDecls[name] && !s.t.preds[name] {
				return s.fail("`%s` has no pure contract (and requires the realm frame model `// PKGPATH:` or `gnomod.toml`), so a specification cannot call it", exprText(x.Fun))
			}
		} else if fn != nil {
			if why := s.t.pureOwnedBy(name, fn); why != "" {
				return s.fail("`%s` %s, so a specification cannot call it", exprText(x.Fun), why)
			}
			if (s.t.isLocalPkg(fn.Pkg()) || s.t.declared[name] || s.bodyCallsSel(sel.Sel.Name)) && !s.t.pure[name] && !s.t.pureDecls[name] && !s.t.preds[name] {
				return s.fail("`%s` has no pure contract, so a specification cannot call it", exprText(x.Fun))
			}
		}
		if fn != nil && !projectedToADT {
			if sig, ok := fn.Type().(*types.Signature); ok && sig.Recv() != nil {
				if on := heldAt(recv, idx); isPointer(sig.Recv().Type()) && !isPointer(on) && !types.IsInterface(on) && !isStructValue(on) {
					return s.fail("unsupported: `%s` takes the address of `%s`, and a specification reads its value: call it on a pointer", exprText(x.Fun), exprText(sel.X))
				}
				if on := heldAt(recv, idx); isPointer(on) && !isPointer(sig.Recv().Type()) && !isStructValue(deref(on)) {
					if len(idx) > 1 {
						return s.fail("unsupported: `%s` reads what an embedded pointer points to: name the embedded field", exprText(x.Fun))
					}
					base = s.deref(&ast.StarExpr{X: sel.X}) // Go copies *p for a method on the value
				}
				base = s.coerceValueStruct(sel.X, base, sig.Recv().Type(), exprText(x.Fun))
			}
		}
		args := []string{base}
		var paramSig *types.Signature
		if fn != nil {
			paramSig, _ = fn.Type().(*types.Signature)
		}
		for i, a := range x.Args {
			argText := s.expr(a)
			if paramSig != nil && i < paramSig.Params().Len() {
				argText = s.into(a, s.coerceValueStruct(a, argText, paramSig.Params().At(i).Type(), exprText(x.Fun)), paramSig.Params().At(i).Type())
			}
			args = append(args, argText)
		}
		return fmt.Sprintf("%s(%s)", name, strings.Join(args, ", "))
	}
	fn, ok := x.Fun.(*ast.Ident)
	if !ok {
		return s.fail("only a function or a method may be called in a specification")
	}
	// glob_X(): the field of a global the package writes. A spec ghost with
	// that name shadows it package-wide, and a package-scope function shadows
	// it, while a non-func object does not (T179). A ghost whose Viper name is
	// the field's own name cannot be declared beside it: refuse, never read
	// the field in its place (T179 fix5).
	if s.sc.pkg != nil && s.sc.names[fn.Name] == nil && !s.t.realmContext[fn.Name] {
		obj := s.sc.pkg.Scope().Lookup(fn.Name)
		if v, isVar := obj.(*types.Var); isVar {
			if _, isFn := v.Type().Underlying().(*types.Signature); isFn {
				return s.fail("unsupported: %s is a variable of this package, and a specification cannot call what it holds: rename the variable if a word of the contract language or a ghost is meant", fn.Name)
			}
		}
		if tn, isType := obj.(*types.TypeName); isType && len(x.Args) == 1 && (fn.Name == "old" || s.t.ghostNames[fn.Name] || s.t.pkgGhostNames[fn.Name]) {
			// With an argument it cannot convert, only the ghost is meant.
			if from := s.goType(x.Args[0]); from == nil || types.ConvertibleTo(from, tn.Type()) {
				return s.fail("unsupported: %s is a type of this package, and also a word of the contract language or a ghost: rename the type", fn.Name)
			}
		}
	}
	if len(x.Args) == 0 {
		var obj types.Object
		if s.sc.pkg != nil {
			obj = s.sc.pkg.Scope().Lookup(fn.Name)
		}
		_, isFunc := obj.(*types.Func)
		ghost := s.t.ghostNames[fn.Name] || s.t.pkgGhostNames[fn.Name]
		// Independent of t.declared: a global this clause read earlier
		// declared the field's name, and the ghost still collides (T179 fix7).
		if ghost {
			if _, ok := s.t.ghostCollision(string(fn.Name)); ok {
				s.t.refuseGhostCollision(string(fn.Name), lineSpan(1))
				return "false"
			}
		}
		if !s.t.declared[ident(fn.Name)] && !isFunc && !ghost {
			for name := range s.t.globals {
				if fn.Name == globalField(name) {
					return s.t.globalSlot(name)
				}
			}
		}
	}
	if ghostWords[fn.Name] && s.sc.pkg != nil {
		obj := s.sc.pkg.Scope().Lookup(fn.Name)
		if _, isFunc := obj.(*types.Func); isFunc || s.t.ownGhosts[fn.Name] {
			return s.fail("%s( is unsupported: this package declares %s, and it is also a word of the contract language; rename the function", fn.Name, fn.Name)
		}
	}
	if g := s.guardedCall(fn.Name, x.Args); g != "" {
		return g
	}
	args := make([]string, len(x.Args))
	for i, a := range x.Args {
		if star, ok := a.(*ast.StarExpr); ok && fn.Name == "acc" {
			if typ := s.typeOfSpec(a); typ != nil && isStructValue(typ) {
				args[i] = s.expr(star.X) // a place, not a value: access expands its fields
				continue
			}
		}
		args[i] = s.expr(a)
	}
	// any(e): a value stored in an interface, the same bridge the translator
	// emits at an assignment into one. A struct value boxes, like an int.
	if fn.Name == "any" && len(args) == 1 {
		return s.into(x.Args[0], args[0], types.Universe.Lookup("any").Type())
	}
	switch fn.Name {
	case samePlace:
		return fmt.Sprintf("%s == old(%s)", args[0], args[0])
	case "owned":
		// owned(p): p is stamped by the realm proved (gnoprove-realms.md §1).
		if len(args) != 1 || s.t.declared["owned"] {
			break // the package's own owned
		}
		if s.t.stampMode() == "" {
			return s.fail("owned(p) needs the package path: a `// PKGPATH:` line or a gnomod.toml")
		}
		// Since T108, slice write checks stamp the slice header Ref directly
		// (rlm(s) == ctx), matching every other Ref type.
		return fmt.Sprintf("rlm(%s) == %s", args[0], s.t.ctxExpr())
	case "same":
		// same(a, b): mathematical / representation identity (Viper ==),
		// valid even for floats (NaN) or opaque `any` values where Gno `==`
		// is irreflexive or panics on uncomparable dynamic types.
		if s.t.declared["same"] {
			break // the package's own function named same
		}
		if len(args) != 2 {
			return s.fail("same takes two arguments")
		}
		left, right := s.values(x.Args[0], args[0], x.Args[1], args[1])
		lt, rt := s.typeOfSpec(x.Args[0]), s.typeOfSpec(x.Args[1])
		ls, rs := s.knownSort(x.Args[0]), s.knownSort(x.Args[1])
		lNil, rNil := isNilWord(x.Args[0]), isNilWord(x.Args[1])
		if lt != nil && rt != nil && !lNil && !rNil && !isUntypedNil(lt) && !isUntypedNil(rt) {
			if li, ri := types.IsInterface(nonNil(lt)), types.IsInterface(nonNil(rt)); !li && !ri {
				if lv, rv := s.viperSortOfSpec(x.Args[0], lt), s.viperSortOfSpec(x.Args[1], rt); lv != "" && rv != "" && lv != rv {
					return s.fail("type mismatch in specification: same cannot compare %s (%s) with %s (%s)", lt, lv, rt, rv)
				}
			}
		} else if ls != "" && rs != "" && ls != rs && s.ifaceType(x.Args[0]) == nil && s.ifaceType(x.Args[1]) == nil {
			return s.fail("type mismatch in specification: same cannot compare %s with %s", ls, rs)
		}
		if !lNil && !rNil {
			left, right = s.boxed(x.Args[0], left, s.ifaceType(x.Args[1])), s.boxed(x.Args[1], right, s.ifaceType(x.Args[0]))
		}
		if s.err == "" && isFloaty(lt) && isFloaty(rt) { // a constant takes the other side's width
			left, right = s.toFloat(x.Args[0], left, joinTypes(lt, rt)), s.toFloat(x.Args[1], right, joinTypes(lt, rt))
		}
		return fmt.Sprintf("(%s == %s)", left, right)
	case "implies":
		if len(args) != 2 {
			return s.fail("an implication needs both sides")
		}
		return fmt.Sprintf("(%s ==> %s)", args[0], args[1])
	case "old":
		if len(args) != 1 {
			return s.fail("old takes one argument")
		}
		if s.exprHasResource(x.Args[0]) || hasImpureResource(args[0], s.t.preds) {
			return s.fail("old(...) cannot wrap permission or predicate assertions")
		}
		if !s.inBody && s.sc.inRequires {
			return s.fail("old(...) is not allowed in preconditions")
		}
		if s.sc.inPure {
			return s.fail("old(...) is not allowed in pure functions")
		}
		if s.sc.inPred {
			return s.fail("old(...) is not allowed in predicate bodies")
		}
		if s.refuseMovedOld(x.Args[0], "") {
			return ""
		}
		return fmt.Sprintf("old(%s)", args[0])
	case "strLtIrreflF":
		if len(args) != 1 {
			return s.fail("strLtIrreflF takes one string argument")
		}
		if !s.isStringOperand(x.Args[0]) {
			return s.fail("strLtIrreflF takes a string argument")
		}
		return fmt.Sprintf("strLtIrreflF(%s)", args[0])
	case "strLtTransF":
		if len(args) != 3 {
			return s.fail("strLtTransF takes three string arguments")
		}
		for _, a := range x.Args {
			if !s.isStringOperand(a) {
				return s.fail("strLtTransF takes string arguments")
			}
		}
		return fmt.Sprintf("strLtTransF(%s, %s, %s)", args[0], args[1], args[2])
	case "strLtTotalF":
		if len(args) != 2 {
			return s.fail("strLtTotalF takes two string arguments")
		}
		for _, a := range x.Args {
			if !s.isStringOperand(a) {
				return s.fail("strLtTotalF takes string arguments")
			}
		}
		return fmt.Sprintf("strLtTotalF(%s, %s)", args[0], args[1])
	case "acc":
		return s.access(x, args)
	case "accAll":
		return s.accessAll(x, args)
	case "len":
		if len(args) != 1 {
			return s.fail("len takes one argument")
		}
		return s.length(x.Args[0], args[0])
	case "cap":
		// a slice's capacity is its header's: what its elements are held up to
		if len(args) == 1 {
			if typ := s.typeOfSpec(x.Args[0]); typ != nil && !isSequence(x.Args[0]) && isSliceType(typ) {
				return args[0] + ".slice_cap"
			}
		}
		return s.fail("cap takes one slice")
	case "has":
		// has(t, key) on a tree is avl/objects' own function, not this one.
		if len(args) == 2 {
			if typ := s.typeOfSpec(x.Args[0]); typ != nil && isAvlTree(typ) {
				break
			}
		}
		// A map read gives the zero value for a key that is not there, so
		// "the value is zero" and "the key is missing" are not the same
		// claim and a contract needs a word for the second.
		if len(args) != 2 {
			return s.fail("has takes a map and a key")
		}
		typ := nonNil(s.typeOfSpec(x.Args[0]))
		if !isMapType(typ) {
			return s.fail("has needs a map")
		}
		field := s.t.mapField(typ)
		if field == "" {
			return s.fail("a map with this key or value type is not in the ghost language")
		}
		mapKeyType := typ.Underlying().(*types.Map).Key()
		if kt := s.typeOfSpec(x.Args[1]); kt != nil && !specTypesCompatible(s.t, kt, mapKeyType) {
			return s.fail("has: map key has type %s, expected %s", s.t.viperOf(kt), s.t.viperOf(mapKeyType))
		}
		s.t.keyPlaced = s.t.keyPlaced || isString(mapKeyType)
		k, ok := s.t.blankCanon(mapKeyType, s.into(x.Args[1], args[1], mapKeyType))
		if !ok {
			return s.fail("a map key holding a blank field is not in the ghost language here")
		}
		return fmt.Sprintf("(%s in domain(%s.%s))", k, args[0], field)
	case "ite":
		if len(args) != 3 {
			return s.fail("ite takes a condition and two results")
		}
		return fmt.Sprintf("(%s ? %s : %s)", args[0], args[1], args[2])
	case "view":
		if len(args) != 1 {
			return s.fail("view takes one slice")
		}
		typ := s.typeOfSpec(x.Args[0])
		fn := viewFunc(typ)
		// A slice of struct values has its view declared beside its append.
		if sl, ok := nonNilType(typ).(*types.Slice); ok && isStructValue(sl.Elem()) {
			if field := s.t.sliceElem(typ); field != "" {
				elem := strings.TrimPrefix(field, "elem_")
				s.t.viewHelper(elem)
				fn = "view" + elem
			}
		}
		if fn == "" {
			return s.fail("view needs a slice")
		}
		return fmt.Sprintf("%s(%s)", fn, args[0])
	}
	// A realm-context model function (T199): the frame expression a body's
	// read gets, not a Viper call. Only an unbound name is the builtin; a
	// local, parameter, package-level or user declaration of it wins.
	if s.t.realmContext[fn.Name] && !s.t.declared[fn.Name] {
		if s.realmWordBound(fn.Name) {
			return s.fail("`%s()` names a binding that shadows the realm-context builtin: a specification cannot call a function value", fn.Name)
		}
		if out := s.realmContextCall(fn.Name); out != "" {
			return out
		}
	}
	// A contract names the shape of a function value, not a function: a call
	// to it has no Viper target, so refuse rather than emit an unknown call
	// (T199 fix 6).
	if s.t.contracts[fn.Name] {
		return s.fail("`%s` names a contract, not a function: a specification cannot call it", fn.Name)
	}
	// T(e) between string, bool, int and int64 kinds keeps the value: the
	// encoding is the same, and no narrowing happens.
	if len(args) == 1 && fn.Name != "any" && s.t.ghostResult[fn.Name] == nil && !s.t.preds[fn.Name] {
		if _, isVar := s.sc.names[fn.Name]; !isVar {
			if tt, ok := s.lookupTypeName(fn.Name); ok {
				if !sameKindConv(tt, s.typeOfSpec(x.Args[0])) {
					return s.fail("the conversion %s is unsupported: only between string, bool, int and int64 kinds of the same encoding", types.ExprString(x))
				}
				return args[0]
			}
		}
	}
	// Tree(f) on an avl/map field is that model's state: MapTree.
	if fn.Name == "Tree" && len(args) == 1 {
		if sel, ok := x.Args[0].(*ast.SelectorExpr); ok && s.t.avlMapField(s.typeOfSpec(sel.X), sel.Sel.Name) {
			return fmt.Sprintf("MapTree(%s)", args[0])
		}
	}
	// A name a shipped module declares is a call to that module's ghost
	// declaration; without the `use`, nothing declares it.
	if mod, ok := shippedModuleNames()[fn.Name]; ok && !s.t.ghostNames[fn.Name] && !s.t.pkgGhostNames[fn.Name] {
		return s.fail("`%s` is declared by the specification module %q, which this file does not use", fn.Name, mod)
	}
	if s.t.refusedGhosts[fn.Name] {
		return s.fail("`%s` is a ghost declaration that could not be translated", fn.Name)
	}
	if s.sc != nil && s.sc.pkg != nil {
		if obj := s.sc.pkg.Scope().Lookup(fn.Name); obj != nil {
			if fobj, isFunc := obj.(*types.Func); isFunc {
				vn := ident(fn.Name)
				if !s.t.pure[vn] && !s.t.pureDecls[vn] && !s.t.preds[vn] && !s.t.ghostNames[fn.Name] && !s.t.pkgGhostNames[fn.Name] {
					return s.fail("`%s` is not a pure function, so a specification cannot call it", fn.Name)
				}
				if sig, ok := fobj.Type().(*types.Signature); ok {
					for i, a := range x.Args {
						if i < sig.Params().Len() {
							args[i] = s.coerceValueStruct(a, args[i], sig.Params().At(i).Type(), fn.Name)
							if len(s.t.ghostParams[fn.Name]) != len(x.Args) { // or below
								args[i] = s.into(a, args[i], sig.Params().At(i).Type())
							}
						}
					}
				}
			}
		}
	}
	if ptypes := s.t.ghostParams[fn.Name]; len(ptypes) == len(x.Args) {
		for i, arg := range x.Args {
			if argT := s.typeOfSpec(arg); argT != nil && ptypes[i] != nil && !specTypesCompatible(s.t, argT, ptypes[i]) {
				got, want := s.t.viperOf(argT), s.t.viperOf(ptypes[i])
				if got == want {
					got, want = argT.String(), ptypes[i].String()
				}
				return s.fail("argument %d of %s has type %s, expected %s", i+1, fn.Name, got, want)
			}
			if ptypes[i] != nil {
				args[i] = s.into(arg, s.coerceValueStruct(arg, args[i], ptypes[i], fn.Name), ptypes[i])
			}
		}
	}
	s.t.noteSpecCall(ident(fn.Name))
	return fmt.Sprintf("%s(%s)", ident(fn.Name), strings.Join(args, ", "))
}

// coerceValueStruct converts or refuses a heap-held Ref struct value (a struct
// package global, a boxed struct local, a reference-held struct field, or an
// auto-dereferenced pointer) passed to a pure function/method expecting an ADT
// value struct. Empty structs reconstruct cleanly as `<adt>_mk()`; non-empty
// heap-held structs are refused cleanly rather than emitting a Viper `Ref`
// where an ADT is declared.
func (s *specTrans) coerceValueStruct(e ast.Expr, rendered string, paramTyp types.Type, callee string) string {
	if paramTyp == nil || !isStructValue(paramTyp) {
		return rendered
	}
	adt := s.t.adtFor(paramTyp)
	if adt == "" {
		return rendered
	}
	isHeapRef := false
	if et := s.typeOfSpec(e); et != nil {
		if _, isPtr := types.Unalias(et).Underlying().(*types.Pointer); isPtr {
			isHeapRef = true
		}
	}
	if !isHeapRef {
		isHeapRef = s.heldStruct(e)
	}
	if !isHeapRef {
		return rendered
	}
	if st, ok := types.Unalias(paramTyp).Underlying().(*types.Struct); ok && st.NumFields() == 0 {
		s.t.heapOrAdt(paramTyp)
		return adt + "_mk()"
	}
	return s.fail("passing heap-held struct `%s` by value to `%s` in a specification is unsupported", exprText(e), callee)
}

// heldAt is the type a selected method is called on: typ, or the embedded
// field the selection path idx goes through last.
func heldAt(typ types.Type, idx []int) types.Type {
	for len(idx) > 1 {
		st, ok := deref(typ).Underlying().(*types.Struct)
		if !ok {
			break
		}
		typ, idx = st.Field(idx[0]).Type(), idx[1:]
	}
	return typ
}

// realmWordBound reports whether the program binds name in this scope: a
// parameter or local, a package-level declaration, or a ghost declaration.
// ident resolves a body's renames, lifted captures and heap cells, so every
// map it reads counts too (T199). Such a name is the author's.
func (s *specTrans) realmWordBound(name string) bool {
	if _, bound := s.sc.names[name]; bound {
		return true
	}
	if s.t.locals[name] {
		return true
	}
	if s.t.loopVars[name] {
		return true
	}
	if s.inBody {
		// A lifted literal's spec may name an enclosing binding that its
		// code never reads, so it never became a capture (T199 fix 4).
		if s.t.lifting > 0 && s.t.litOuter[name] {
			return true
		}
		gno := name
		if renamed, ok := s.sc.renamed[name]; ok {
			gno = renamed
		}
		// A boxed local keeps its name in these maps while t.locals holds
		// only its cell, and its rename was dropped (T199 fix 3).
		for _, m := range []map[string]string{s.t.rename, s.t.loopNames, s.t.boxed, s.t.boxCell, s.t.boxedStruct} {
			if _, bound := m[name]; bound {
				return true
			}
			if _, bound := m[gno]; bound {
				return true
			}
		}
		if _, bound := s.t.boxedArr[name]; bound {
			return true
		}
		if _, bound := s.t.boxedArr[gno]; bound {
			return true
		}
	}
	return s.sc.pkg != nil && s.sc.pkg.Scope().Lookup(name) != nil
}

// realmContextCall maps a realm-context spec-model function (std/realm, T199)
// to the frame expression a body's read of the same builtin gets. The frame id
// is the ghost top of the enclosing declaration; one that takes no top -- a
// pure function, or a module declaration read outside a body -- has none.
func (s *specTrans) realmContextCall(name string) string {
	t := s.t
	if !t.frameMode() {
		return s.fail("`%s()` needs the frame model: a `// PKGPATH:` line or a gnomod.toml", name)
	}
	if t.top == "" || !t.locals[t.top] || t.curFD != nil && t.pure[t.declName(t.curFD)] {
		return s.fail("`%s()` reads the caller's frame, and this declaration takes no ghost top", name)
	}
	switch name {
	case "currentRealm":
		t.declareFrameHelp("frameCurrent")
		return fmt.Sprintf("frameCurrent(%s)", t.top)
	case "previousRealm":
		t.declareFrameHelp("framePrev")
		return fmt.Sprintf("framePrev(%s)", t.top)
	case "originCaller":
		t.declareFrameHelp("frameOrigin")
		t.declareFrameHelp("frameRealmAddr")
		return fmt.Sprintf("frameRealmAddr(frameOrigin(%s))", t.top)
	}
	return ""
}

// accessAll is acc() for a whole slice: the header, its bounds, and every
// element up to the capacity. acc(s) gives the header alone, because an
// author who also names elements would otherwise ask for them twice and
// make the contract unsatisfiable -- so the two are separate words rather
// than one that sometimes means more.
func (s *specTrans) accessAll(x *ast.CallExpr, args []string) string {
	if len(args) == 0 || len(args) > 2 || len(x.Args) != len(args) {
		return s.fail("accAll takes a slice and an optional fraction")
	}
	typ := s.typeOfSpec(x.Args[0])
	if typ == nil {
		return s.fail("cannot tell what `%s` is", exprText(x.Args[0]))
	}
	// An array field the package slices is a slice header here, so it
	// takes the same permission and the same elements.
	_, isSlice := typ.Underlying().(*types.Slice)
	if !isSlice {
		_, isSlice = s.heapArrayOf(x.Args[0])
	}
	if !isSlice {
		return s.fail("accAll is for a slice")
	}
	field := s.t.sliceElem(typ)
	if field == "" {
		return s.fail("a slice of this element type is not supported")
	}
	perm := ""
	if len(args) == 2 {
		perm = s.permission(x.Args[1])
	}
	h := args[0]
	k := s.t.bound()
	// An indexed slice element (s[i] where s is [][]T) or map value (m[k] where
	// m is map[K][]T): bind the inner slice via `let` so arithmetic/map-lookups
	// never enter the forall trigger. A slice slot also needs acc on s[i]; a
	// map value lives inside the map's value field (framed by acc(m)).
	if idx, isIdx := x.Args[0].(*ast.IndexExpr); isIdx {
		sl := s.t.bound()
		innerHdr := fmt.Sprintf("%s && %s && %s && %s && %s.slice_off >= 0 && 0 <= %s.slice_len && %s.slice_len <= %s.slice_cap",
			accTerm(sl+".slice_arr", perm),
			accTerm(sl+".slice_off", perm),
			accTerm(sl+".slice_len", perm),
			accTerm(sl+".slice_cap", perm),
			sl, sl, sl, sl)
		body := fmt.Sprintf("(let %s == (%s) in (%s && (forall %s: Int :: { aloc(%s.slice_arr, %s) } %s.slice_off <= %s && %s < %s.slice_off + %s.slice_cap ==> %s)))",
			sl, h, innerHdr, k, sl, k, sl, k, k, sl, sl,
			accTerm(fmt.Sprintf("aloc(%s.slice_arr, %s).%s", sl, k, field), perm))
		if base := s.typeOfSpec(idx.X); base != nil && isMapType(base) {
			return body
		}
		hdr := s.access(&ast.CallExpr{Fun: x.Fun, Args: x.Args}, args)
		return fmt.Sprintf("%s && %s", hdr, body)
	}
	hdr := s.access(&ast.CallExpr{Fun: x.Fun, Args: x.Args}, args)
	// Over the backing array's own index: a trigger may hold no arithmetic
	// or conditional expression (? :), or non-variable call results (other than
	// the pure globals() anchor), so bind complex slice expressions first.
	if strings.ContainsAny(strings.ReplaceAll(h, "globals()", ""), "?+-(") {
		sl := s.t.bound()
		return fmt.Sprintf("%s && (let %s == (%s) in (forall %s: Int :: { aloc(%s.slice_arr, %s) } %s.slice_off <= %s && %s < %s.slice_off + %s.slice_cap ==> %s))",
			hdr, sl, h, k, sl, k, sl, k, k, sl, sl,
			accTerm(fmt.Sprintf("aloc(%s.slice_arr, %s).%s", sl, k, field), perm))
	}
	return fmt.Sprintf("%s && (forall %s: Int :: { aloc(%s.slice_arr, %s) } %s.slice_off <= %s && %s < %s.slice_off + %s.slice_cap ==> %s)",
		hdr, k, h, k, h, k, k, h, h,
		accTerm(fmt.Sprintf("aloc(%s.slice_arr, %s).%s", h, k, field), perm))
}

// access checks that acc() names a location rather than a value: permission
// to a computed expression is meaningless, and Viper's message for it is not.
func (s *specTrans) access(x *ast.CallExpr, args []string) string {
	if len(args) == 0 || len(args) > 2 || len(x.Args) != len(args) {
		return s.fail("acc takes a location and an optional fraction")
	}
	perm := ""
	if len(args) == 2 {
		perm = s.permission(x.Args[1])
	}
	switch arg := x.Args[0].(type) {
	case *ast.StarExpr:
		// acc(*p) on a pointer to a locally declared struct grants permission
		// to every direct heap field of *p, using the same per-field framing
		// rules (slices, maps, addressed field cells) as writing each field out.
		if base := s.typeOfSpec(arg.X); base != nil {
			if ptr, ok := nonNilType(base).(*types.Pointer); ok && isStructValue(ptr.Elem()) {
				return s.structFieldsAccess(arg, args[0], ptr.Elem(), perm)
			}
		}
	case *ast.SelectorExpr:
		return s.accessSelector(arg, args[0], perm, true)
	case *ast.CallExpr:
		// acc(P(x)): permission to a ghost predicate (or glob_X() field).
		if !strings.HasPrefix(args[0], "globals().glob_") {
			head := args[0]
			if i := strings.IndexByte(head, '('); i > 0 {
				head = strings.TrimSpace(head[:i])
			} else {
				return s.fail("acc(%s) requires a predicate or heap location", types.ExprString(arg))
			}
			if s.t.pure[head] {
				return s.fail("acc(%s) requires a predicate, not pure function %s", types.ExprString(arg), head)
			}
			if !s.sc.inPred && !s.sc.inAssume && head != "ClosureEnv" && !s.t.preds[head] {
				return s.fail("acc(%s) requires a declared predicate, not %s", types.ExprString(arg), head)
			}
		}
	case *ast.IndexExpr:
		// acc(s[i]): permission to one element of a slice.
		loc := s.element(arg)
		if loc == "" {
			return s.fail("acc on this index is not supported")
		}
		return accTerm(loc+"."+s.t.sliceElem(s.typeOfSpec(arg.X)), perm)
	case *ast.TypeAssertExpr:
		// acc(v.([]T)): header and bounds of a slice asserted out of an interface.
		if typ := s.typeOfSpec(arg); typ != nil {
			if _, ok := typ.Underlying().(*types.Slice); ok {
				name := s.expr(arg)
				hdr := fmt.Sprintf("%s && %s && %s && %s",
					accTerm(name+".slice_arr", perm),
					accTerm(name+".slice_off", perm),
					accTerm(name+".slice_len", perm),
					accTerm(name+".slice_cap", perm))
				return fmt.Sprintf("%s && %s.slice_off >= 0 && 0 <= %s.slice_len && %s.slice_len <= %s.slice_cap",
					hdr, name, name, name, name)
			}
		}
		return s.fail("acc needs a location: a field, a *pointer, s[i], a slice or a predicate")
	case *ast.Ident:
		// acc(m) on a map: the one field its contents live in.
		if typ := s.typeOfSpec(arg); isMapType(typ) {
			if field := s.t.mapField(typ); field != "" {
				return accTerm(s.expr(arg)+"."+field, perm)
			}
		}
		// acc(p) on a pointer: the cell it names, same as acc(*p). A pointer
		// to a struct has no single location, so it keeps the longer form.
		if typ := s.typeOfSpec(arg); typ != nil {
			if ptr, ok := typ.Underlying().(*types.Pointer); ok {
				if field := ptrField(s.t.viperOf(ptr.Elem())); field != "" {
					return accTerm(s.expr(arg)+"."+field, perm)
				}
			}
		}
		// acc(s): the slice's own header, which has no Gno field names.
		// A package-level slice global has no method-entry parameter inhale,
		// so its header bounds come with acc(s) just as they do for a struct's
		// slice field above (slice_off is not a Gno name).
		if typ := s.typeOfSpec(arg); typ != nil {
			if _, ok := typ.Underlying().(*types.Slice); ok {
				name := s.expr(arg)
				hdr := fmt.Sprintf("%s && %s && %s && %s",
					accTerm(name+".slice_arr", perm),
					accTerm(name+".slice_off", perm),
					accTerm(name+".slice_len", perm),
					accTerm(name+".slice_cap", perm))
				// A package-level slice global or a returned slice has no method-entry
				// parameter inhale (and slice_off is not a Gno field name), so its
				// header bounds come with acc(s) just as they do for a struct's slice
				// field above. For a real function's result, the callee proves the bounds.
				isRes := name == "res0" || strings.HasPrefix(name, "result") ||
					(s.sc != nil && s.sc.resultName != "" && name == s.sc.resultName)
				if strings.HasPrefix(name, "glob_") || strings.HasPrefix(name, "globals().glob_") || s.inBody || (s.sc != nil && (s.sc.inPred || isRes)) {
					return fmt.Sprintf("%s && %s.slice_off >= 0 && 0 <= %s.slice_len && %s.slice_len <= %s.slice_cap",
						hdr, name, name, name, name)
				}
				return hdr
			}
		}
		return s.fail("acc needs a location: a field, a *pointer, s[i], a slice or a predicate")
	default:
		return s.fail("acc needs a location: a field, a *pointer, s[i], a slice or a predicate")
	}
	return accTerm(args[0], perm)
}

// accessSelector emits acc() for a single struct-field selector, including
// slice header bounds, map field access, and addressed-field cell hops.
func (s *specTrans) accessSelector(arg *ast.SelectorExpr, loc, perm string, includeBaseHops bool) string {
	// A field of an opaque imported object is no location: its reads are
	// fresh unknowns, so a permission to it grants nothing (grc20/token's
	// wildcard reads under `use "avl/objects" grc20.Token`).
	if strings.HasPrefix(loc, "unsupported_field_") {
		return "true"
	}
	// A field read off an ADT -- a parameter or local that IS a struct
	// value, rather than a field the translator keeps on the heap --
	// is a destructor, not a location: the value is the whole thing
	// and its parts have no addresses. Exception: a slice or map field
	// inside a struct value holds a heap Ref whose header/contents DO
	// have locations, so acc/accAll on it grants permission to the
	// slice header or map field without demanding acc(h) on the ADT slot.
	isADT := s.t.adtDestructor(loc)
	// A slice field: the field holds the header, and len() and the
	// elements are read through it, so permission to one without the
	// other says nothing usable.
	if typ := s.typeOfSpec(arg); typ != nil {
		_, isSlice := typ.Underlying().(*types.Slice)
		if !isSlice {
			_, isSlice = s.heapArrayOf(arg)
		}
		if isSlice {
			h := loc
			// The header's bounds come with the type, as they do for a
			// slice parameter, and there is no way to write them in a
			// specification: slice_off is not a Gno name.
			hdr := fmt.Sprintf("%s && %s && %s && %s && %s",
				accTerm(h+".slice_arr", perm),
				accTerm(h+".slice_off", perm),
				accTerm(h+".slice_len", perm),
				accTerm(h+".slice_cap", perm),
				fmt.Sprintf("%s.slice_off >= 0 && 0 <= %s.slice_len && %s.slice_len <= %s.slice_cap", h, h, h, h))
			if isADT {
				return hdr
			}
			return fmt.Sprintf("%s && %s", accTerm(h, perm), hdr)
		}
		if isMapType(typ) {
			if field := s.t.mapField(typ); field != "" {
				if isADT {
					return accTerm(loc+"."+field, perm)
				}
				return fmt.Sprintf("%s && %s", accTerm(loc, perm), accTerm(loc+"."+field, perm))
			}
		}
	}
	if isADT {
		return s.fail("acc on %s is not a location: it reads a field out of a struct value, and the parts of a value have no addresses",
			exprText(arg))
	}
	// A field whose address is taken holds a reference to its value, so
	// permission to the value is framed only alongside the reference --
	// and so is every such hop on the way in.
	var hops []string
	if includeBaseHops {
		hops = s.framingTerms(arg, perm)
	} else if s.cellOf(arg) != "" {
		hops = []string{accTerm(s.slotOf(arg), perm)}
	}
	if len(hops) > 0 {
		return strings.Join(append(hops, accTerm(loc, perm)), " && ")
	}
	return accTerm(loc, perm)
}

// structFieldsAccess expands acc(*p, perm) for a pointer p to a declared local
// struct into the conjunction of acc() over every direct heap field of *p.
func (s *specTrans) structFieldsAccess(arg *ast.StarExpr, baseText string, elem types.Type, perm string) string {
	if m := s.t.objModelAt(types.NewPointer(elem)); m != nil && m.opaque {
		return s.fail("acc(*%s) is not supported: %s is opaque here", exprText(arg.X), elem)
	}
	sname := s.t.structKeyOf(elem)
	if sname == "" || !s.t.structs[sname] || len(s.t.fields[sname]) == 0 {
		return s.fail("acc(*%s) is not supported: struct %s has no declared heap fields here", exprText(arg.X), elem)
	}
	var terms []string
	if inner, ok := arg.X.(*ast.SelectorExpr); ok {
		terms = append(terms, s.framingTerms(inner, perm)...)
	}
	st, _ := nonNil(elem).(*types.Struct)
	for i, sf := range s.t.fields[sname] {
		if sf.name == "_" || (st != nil && i < st.NumFields() && st.Field(i).Name() == "_") {
			terms = append(terms, accTerm(baseText+"."+sname+"_"+sf.name, perm))
			continue
		}
		sel := &ast.SelectorExpr{X: arg.X, Sel: ast.NewIdent(sf.name)}
		loc := s.selector(sel)
		if s.err != "" {
			return ""
		}
		term := s.accessSelector(sel, loc, perm, false)
		if s.err != "" {
			return ""
		}
		terms = append(terms, term)
	}
	return strings.Join(terms, " && ")
}

// deref reads *p: a struct is the value built from its fields, as the code's
// *p is, and anything else is the content of its one cell.
func (s *specTrans) deref(x *ast.StarExpr) string {
	base := s.typeOfSpec(x.X)
	text := s.expr(x.X)
	ptr, ok := nonNilType(base).(*types.Pointer)
	if !ok {
		return s.fail("`%s` is not a pointer", exprText(x.X))
	}
	if isStructValue(ptr.Elem()) {
		return s.structAt(x, text, ptr.Elem())
	}
	field := ptrField(s.t.viperOf(ptr.Elem()))
	if field == "" {
		return s.fail("cannot dereference `%s` in a specification", exprText(x.X))
	}
	return text + "." + field
}

// structAt is the struct p points at, as a value. The bare reference would make
// `*p == old(*p)` compare p with itself, which no write can break.
func (s *specTrans) structAt(x ast.Expr, ref string, elem types.Type) string {
	name := exprText(x)
	if m := s.t.objModelAt(types.NewPointer(elem)); m != nil && m.opaque {
		return s.fail("`%s` is not supported as a value: %s is opaque here; name its fields", name, elem)
	}
	if !types.Comparable(elem) {
		return s.fail("`%s` is not supported as a value: it holds a slice, map or function, whose content == does not see; name its fields", name)
	}
	v, ok := s.t.receiverCopy(ref, elem)
	if !ok {
		return s.fail("`%s` is not supported as a value: %s has no value encoding here; name its fields", name, elem)
	}
	key := s.t.structKeyOf(elem)
	for _, f := range s.t.fields[key] {
		if s.t.refStruct[key+"_"+f.name] != "" || s.t.refStruct[s.t.structOwner(elem)+"_"+f.name] != "" {
			return s.fail("`%s` is not supported as a value: its field %s is held as an object; name its fields", name, f.name)
		}
	}
	return v
}

// throughStar reads (*p).f as p.f: both name the field's location.
func throughStar(x *ast.SelectorExpr) *ast.SelectorExpr {
	if star, ok := ast.Unparen(x.X).(*ast.StarExpr); ok {
		return &ast.SelectorExpr{X: star.X, Sel: x.Sel}
	}
	return x
}

func nonNilType(typ types.Type) types.Type {
	if typ == nil {
		return types.Typ[types.Invalid]
	}
	return typ.Underlying()
}

// index reads s[i]. A string is a sequence of bytes, so indexing it is
// Viper's own; a slice element lives behind a heap location, which v1 of the
// ghost language does not say yet.
func (s *specTrans) index(x *ast.IndexExpr) string {
	checkIntIndex := func() bool {
		if it := s.typeOfSpec(x.Index); it != nil && !specTypesCompatible(s.t, it, types.Typ[types.Int]) {
			s.fail("index expression must be an integer, got %s", it.String())
			return false
		}
		return true
	}
	if id, ok := x.X.(*ast.Ident); ok && s.inBody {
		if _, boxed := s.t.boxedArr[id.Name]; boxed {
			if !checkIntIndex() {
				return ""
			}
			return fmt.Sprintf("%s[%s]", s.expr(x.X), s.expr(x.Index)) // its view
		}
	}
	if isSequence(x.X) {
		if !checkIntIndex() {
			return ""
		}
		return fmt.Sprintf("%s[%s]", s.expr(x.X), s.expr(x.Index))
	}
	base := s.typeOfSpec(x.X)
	if isStringy(base) {
		if !checkIntIndex() {
			return ""
		}
		return fmt.Sprintf("%s[%s]", s.expr(x.X), s.expr(x.Index))
	}
	// An array field the package slices has its elements where a slice's
	// are, so it is indexed the same way -- before the plain-array case,
	// which Go's type still says this is.
	if _, heap := s.heapArrayOf(x.X); heap {
		if !checkIntIndex() {
			return ""
		}
		if loc := s.element(x); loc != "" {
			if s.inTrigger {
				return loc
			}
			return loc + "." + s.t.sliceElem(base)
		}
	}
	if base != nil {
		if _, ok := base.Underlying().(*types.Array); ok {
			if !checkIntIndex() {
				return ""
			}
			return fmt.Sprintf("%s[%s]", s.expr(x.X), s.expr(x.Index))
		}
	}
	// A map read that misses is the zero value in Gno, so a specification
	// says the same thing the code does rather than assuming the key.
	if isMapType(base) {
		field := s.t.mapField(base)
		zero := s.t.zeroOfType(base.Underlying().(*types.Map).Elem())
		if field == "" || zero == "" {
			return s.fail("a map with this key or value type is not in the ghost language")
		}
		mapKeyType := base.Underlying().(*types.Map).Key()
		if kt := s.typeOfSpec(x.Index); kt != nil && !specTypesCompatible(s.t, kt, mapKeyType) {
			return s.fail("map index key has type %s, expected %s", s.t.viperOf(kt), s.t.viperOf(mapKeyType))
		}
		s.t.keyPlaced = s.t.keyPlaced || isString(mapKeyType)
		m, k := s.expr(x.X), s.into(x.Index, s.expr(x.Index), mapKeyType)
		k, ok := s.t.blankCanon(mapKeyType, k)
		if !ok {
			return s.fail("a map key holding a blank field is not in the ghost language here")
		}
		return fmt.Sprintf("(%s in domain(%s.%s) ? %s.%s[%s] : %s)", k, m, field, m, field, k, zero)
	}
	if !checkIntIndex() {
		return ""
	}
	if loc := s.element(x); loc != "" {
		if s.inTrigger {
			return loc
		}
		return loc + "." + s.t.sliceElem(base)
	}
	return s.fail("indexing this is not in the ghost language yet; use `// @raw`")
}

// viewFunc names the ghost function giving a slice's contents as a
// sequence. A sequence is a value, so unlike s[k] it may appear in a
// trigger, which is what makes a frame over a slice expressible at all.
func viewFunc(typ types.Type) string {
	if typ == nil {
		return ""
	}
	sl, ok := typ.Underlying().(*types.Slice)
	if !ok {
		return ""
	}
	switch viperTypeOfGo(sl.Elem()) {
	case "Int":
		return "viewInt"
	case "Bool":
		return "viewBool"
	case "Seq[Int]":
		return "viewStr"
	case "Ref":
		return "viewRef"
	}
	return ""
}

// isSequence reports whether an expression already denotes a sequence, so
// indexing it is Viper's own rather than a heap lookup.
func isSequence(e ast.Expr) bool {
	switch x := e.(type) {
	case *ast.ParenExpr:
		return isSequence(x.X)
	case *ast.CallExpr:
		fn, ok := x.Fun.(*ast.Ident)
		if !ok {
			return false
		}
		if fn.Name == "view" {
			return true
		}
		return fn.Name == "old" && len(x.Args) == 1 && isSequence(x.Args[0])
	default:
		unlisted(e, 0) // indexed as its type says; the wrong way is ill-typed Viper
	}
	return false
}

// element is the heap location of s[i] for a slice: the element lives in the
// backing array, offset by where this slice starts.
func (s *specTrans) element(x *ast.IndexExpr) string {
	base := s.typeOfSpec(x.X)
	if base == nil {
		return ""
	}
	if _, ok := base.Underlying().(*types.Slice); !ok {
		// An array field the package slices has its elements in the same
		// place a slice's are, which is the whole reason it is on the heap.
		if _, heap := s.heapArrayOf(x.X); !heap {
			return ""
		}
	}
	if s.t.sliceElem(base) == "" {
		return ""
	}
	text := s.expr(x.X)
	return fmt.Sprintf("aloc(%s.slice_arr, %s.slice_off + %s)", text, text, s.expr(x.Index))
}

// framingTerms lists the permissions a field access needs before the
// location it names is framed: one per cell on the way in. A struct field
// held by reference is not one of them -- it has a Gno name, so the author
// writes `acc(o.in)` for it, and generating it too would ask for the
// permission twice and make the contract unsatisfiable.
func (s *specTrans) framingTerms(x *ast.SelectorExpr, perm string) []string {
	var out []string
	if inner, ok := x.X.(*ast.SelectorExpr); ok {
		out = append(out, s.framingTerms(inner, perm)...)
		if s.cellOf(inner) != "" {
			out = append(out, accTerm(s.slotOf(inner), perm))
		}
	}
	if s.cellOf(x) != "" {
		out = append(out, accTerm(s.slotOf(x), perm))
	}
	return out
}

// slotOf names the field itself, before any cell it holds is opened.
func (s *specTrans) slotOf(x *ast.SelectorExpr) string {
	text := s.expr(x)
	if cell := s.cellOf(x); cell != "" {
		return strings.TrimSuffix(text, "."+cell)
	}
	return text
}

// dot prefixes a field name with its separator, or gives nothing for "".
func dot(field string) string {
	if field == "" {
		return ""
	}
	return "." + field
}

// accTerm writes one acc(), with a fraction when one was given.
func accTerm(loc, perm string) string {
	if perm == "" {
		return fmt.Sprintf("acc(%s)", loc)
	}
	return fmt.Sprintf("acc(%s, %s)", loc, perm)
}

// permission reads the second argument of acc, where `/` makes a fraction
// of a permission rather than an integer division.
func (s *specTrans) permission(e ast.Expr) string {
	switch x := e.(type) {
	case *ast.BasicLit:
		return x.Value
	case *ast.Ident:
		if x.Name == "write" || x.Name == "wildcard" || x.Name == "none" {
			return x.Name
		}
	case *ast.ParenExpr:
		return s.permission(x.X)
	case *ast.BinaryExpr:
		if x.Op.String() == "/" {
			return fmt.Sprintf("%s/%s", s.permission(x.X), s.permission(x.Y))
		}
	default:
		unlisted(e, 0) // refused below
	}
	return s.fail("a permission is a fraction like 1/2, or write or wildcard")
}

// length is len() over the thing it is applied to: a string and a slice are
// different shapes in the encoding.
func (s *specTrans) length(arg ast.Expr, text string) string {
	typ := s.typeOfSpec(arg)
	if typ == nil || isSequence(arg) {
		return fmt.Sprintf("|%s|", text)
	}
	if _, ok := typ.Underlying().(*types.Slice); ok {
		return text + ".slice_len"
	}
	// An array field the package slices is a header, so its length is the
	// header's and not a sequence's.
	if _, heap := s.heapArrayOf(arg); heap {
		return text + ".slice_len"
	}
	if isMapType(typ) {
		if field := s.t.mapField(typ); field != "" {
			return fmt.Sprintf("|%s.%s|", text, field)
		}
	}
	if isStringy(typ) {
		return fmt.Sprintf("|%s|", text)
	}
	if _, ok := typ.Underlying().(*types.Array); ok {
		return fmt.Sprintf("|%s|", text)
	}
	return s.fail("len takes a string, slice, array, or map, not %s", typ.String())
}

// exprText renders a spec expression back for an error message.
func exprText(e ast.Expr) string {
	switch x := e.(type) {
	case *ast.Ident:
		return x.Name
	case *ast.SelectorExpr:
		return exprText(x.X) + "." + x.Sel.Name
	case *ast.ParenExpr:
		return exprText(x.X)
	case *ast.StarExpr:
		return "*" + exprText(x.X)
	case *ast.ArrayType:
		if x.Len == nil {
			return "[]" + exprText(x.Elt)
		}
	default:
		unlisted(e, 0) // text for a message; as the name of a type or a word it matches none
	}
	return fmt.Sprintf("%T", e)
}

// ---------- ghost declarations ----------
//
// A predicate or a pure function written in Gno. These are what let a
// specification talk about a linked structure at all, so leaving them in
// Viper would leave the ghost language unusable for most real code.

// signatureHead takes apart `name(a T, b U)` and gives the Viper parameter
// list plus a scope in which the body can be read.
// funcPlaceholder stands for a callback's type in a ghost scope. What it
// may touch comes from the contract `is` binds to it, not from the shape.
var funcPlaceholder = types.NewSignatureType(nil, nil, nil, types.NewTuple(), types.NewTuple(), false)

// guardedCall is implies, old or ite with each operand's tests owed only
// where the operand is read; "" for any other call.
func (s *specTrans) guardedCall(name string, args []ast.Expr) string {
	if s.t.declared[name] {
		return ""
	}
	switch {
	case name == "implies" && len(args) == 2:
		if s.exprHasResource(args[0]) {
			return s.fail("permission or predicate assertion is not allowed on the left side of ==>")
		}
		a, da := s.sub(args[0])
		b, db := s.sub(args[1])
		if ls := s.knownSort(args[0]); ls != "" && ls != "Bool" {
			return s.fail("type mismatch in specification: implication LHS expects Bool, got %s", ls)
		}
		if rs := s.knownSort(args[1]); rs != "" && rs != "Bool" {
			return s.fail("type mismatch in specification: implication RHS expects Bool, got %s", rs)
		}
		s.owe(da)
		if db != "" {
			s.owe(fmt.Sprintf("(%s ==> %s)", a, db))
		}
		return fmt.Sprintf("(%s ==> %s)", a, b)
	case name == "__quant__" && len(args) == 1:
		bl, ok := args[0].(*ast.BasicLit)
		if !ok {
			return s.fail("invalid nested quantifier")
		}
		inner, err := strconv.Unquote(bl.Value)
		if err != nil {
			return s.fail("invalid nested quantifier: %v", err)
		}
		defer func(was bool) { s.strict = was }(s.strict)
		s.strict = s.strict || !s.holds[args[0]]
		return s.text(inner)
	case name == "unfolding" && len(args) == 2:
		p, dp := s.sub(args[0])
		if s.err == "" && !s.t.validPredApp(p) {
			return s.fail("unfolding target must be a predicate application, got `%s`", exprText(args[0]))
		}
		s.owe(dp)
		b, db := s.sub(args[1])
		if db != "" {
			s.owe(fmt.Sprintf("(unfolding %s in %s)", p, db))
		}
		return fmt.Sprintf("(unfolding %s in %s)", p, b)
	case name == "oldAt" && len(args) == 2:
		if !s.inBody {
			return s.fail("old[L](e) is only allowed inside a function body, not in a contract clause")
		}
		lit, ok := args[0].(*ast.BasicLit)
		if !ok {
			return s.fail("old[L](e) needs a label name")
		}
		l, err := strconv.Unquote(lit.Value)
		if err != nil || !token.IsIdentifier(l) {
			return s.fail("old[L](e) needs a valid identifier label name")
		}
		if s.refuseMovedOld(args[1], l) {
			return ""
		}
		vl := ident(l)
		a, da := s.sub(args[1])
		if da != "" {
			s.owe(fmt.Sprintf("old[%s](%s)", vl, da))
		}
		return fmt.Sprintf("old[%s](%s)", vl, a)
	case name == "old" && len(args) == 1:
		if !s.inBody && s.sc.inRequires {
			return s.fail("old(...) is not allowed in preconditions")
		}
		if s.sc.inPure {
			return s.fail("old(...) is not allowed in pure functions")
		}
		if s.sc.inPred {
			return s.fail("old(...) is not allowed in predicate bodies")
		}
		if s.refuseMovedOld(args[0], "") {
			return ""
		}
		a, da := s.sub(args[0])
		if s.t.readsNoState(a) {
			return s.fail("old(%s) reads no state, so it is the same as %s: a clause saying it changed cannot hold", a, a)
		}
		if da != "" {
			s.owe(fmt.Sprintf("old(%s)", da))
		}
		return fmt.Sprintf("old(%s)", a)
	case name == "ite" && len(args) == 3:
		if s.exprHasResource(args[0]) {
			return s.fail("permission or predicate assertion is not allowed as the condition of ite")
		}
		c, dc := s.sub(args[0])
		a, da := s.sub(args[1])
		b, db := s.sub(args[2])
		if cs := s.knownSort(args[0]); cs != "" && cs != "Bool" {
			return s.fail("type mismatch in specification: ite condition expects Bool, got %s", cs)
		}
		if ls, rs := s.knownSort(args[1]), s.knownSort(args[2]); ls != "" && rs != "" && ls != rs {
			return s.fail("type mismatch in specification: ite branches have incompatible types %s and %s", ls, rs)
		}
		// It is of one type, which an interface it goes into remembers.
		if lt, rt := s.goType(args[1]), s.goType(args[2]); lt != nil && rt != nil && !isUntyped(lt) && !isUntyped(rt) &&
			!types.IsInterface(lt) && !types.IsInterface(rt) && !types.Identical(lt, rt) && !isNilWord(args[1]) && !isNilWord(args[2]) {
			return s.fail("unsupported: the two results of ite are a %s and a %s: convert one to the type of the other", lt, rt)
		}
		if want := s.ifaceType(&ast.CallExpr{Fun: ast.NewIdent(name), Args: args}); want != nil {
			a, b = s.into(args[1], a, want), s.into(args[2], b, want)
		} else if typ := joinTypes(s.typeOfSpec(args[1]), s.typeOfSpec(args[2])); isFloaty(typ) {
			a, b = s.toFloat(args[1], a, typ), s.toFloat(args[2], b, typ)
		}
		s.owe(dc)
		if da != "" || db != "" {
			s.owe(fmt.Sprintf("(%s ? %s : %s)", c, orTrue(da), orTrue(db)))
		}
		return fmt.Sprintf("(%s ? %s : %s)", c, a, b)
	}
	return ""
}

// bodyCallsSel reports whether the enclosing function's body calls a method
// named sel (so a method stub will be emitted for it even if not yet declared).
func (s *specTrans) bodyCallsSel(sel string) bool {
	if s.fd == nil || len(s.fd.Body) == 0 {
		return false
	}
	found := false
	s.t.eachNode(gnolang.Body(s.fd.Body), func(_ []gnolang.Node, n gnolang.Node) {
		if found {
			return
		}
		if ce, ok := n.(*gnolang.CallExpr); ok {
			if se, ok := ce.Func.(*gnolang.SelectorExpr); ok && string(se.Sel) == sel {
				found = true
			}
		}
	})
	return found
}

// orTrue returns "true" when def is empty.
func orTrue(def string) string {
	if def == "" {
		return "true"
	}
	return def
}

// unbox reads a basic value out of an interface: v.(int64) in Gno is the
// inverse of the boxing the translator emits where a value is stored in one.
func (s *specTrans) unbox(x *ast.TypeAssertExpr) string {
	if x.Type == nil {
		return s.fail("a type switch is not an expression")
	}
	te, ptr := x.Type, false
	if arr, ok := te.(*ast.ArrayType); ok && arr.Len == nil {
		typ := s.t.resolveTypeName(exprText(te))
		if typ == nil {
			return s.fail("unknown type %s", exprText(te))
		}
		v := s.expr(x.X)
		s.oweType(x, fmt.Sprintf("typeOf(%s) == %d", v, s.t.tagOf(s.t.tagKey(typ))))
		return v
	}
	if st, ok := te.(*ast.StarExpr); ok {
		te, ptr = st.X, true
	}
	name, ok := te.(*ast.Ident)
	if sel, isSel := te.(*ast.SelectorExpr); isSel && ptr {
		// v.(*pkg.T): an imported pointer type, named as the program names it
		if pkg, isPkg := sel.X.(*ast.Ident); isPkg {
			name, ok = &ast.Ident{Name: pkg.Name + "." + sel.Sel.Name}, true
		}
	}
	if !ok {
		return s.fail("cannot assert to %s in a specification", exprText(x.Type))
	}
	typ := s.t.resolveTypeName(name.Name)
	// resolveTypeName folds the sized ints into int; the tag must not.
	if b, ok := types.Universe.Lookup(name.Name).(*types.TypeName); ok && s.sc.names[name.Name] == nil {
		if _, basic := b.Type().(*types.Basic); basic {
			typ = b.Type()
		}
	}
	if typ == nil {
		return s.fail("unknown type %s", name.Name)
	}
	v := s.expr(x.X)
	if ptr {
		pt := types.NewPointer(typ)
		nb := s.t.nilBox(pt)
		s.oweType(x, fmt.Sprintf("(typeOf(%s) == %d || %s == %s)", v, s.t.tagOf(s.t.tagKey(pt)), v, nb))
		out := s.t.unboxPtr(v, nb, pt)
		s.t.assertGno[out] = types.ExprString(x)
		return out
	}
	fn := map[string]string{"Int": "unboxInt", "Bool": "unboxBool", "Seq[Int]": "unboxStr"}
	op, ok := fn[s.t.viperOf(typ)]
	if !ok {
		if !types.IsInterface(typ) {
			if tag, dop := s.t.dynUnbox(typ); dop != "" {
				s.oweType(x, fmt.Sprintf("typeOf(%s) == %d", v, tag))
				return fmt.Sprintf("%s(%s)", dop, v)
			}
		}
		return s.fail("%s is not a basic type: nothing to unbox", name.Name)
	}
	if types.IsInterface(typ) {
		return s.fail("%s is not a basic type: nothing to unbox", name.Name)
	}
	s.oweType(x, fmt.Sprintf("typeOf(%s) == %d", v, s.t.tagOf(s.t.tagKey(typ))))
	return fmt.Sprintf("%s(%s)", op, v)
}

// oweType owes that x.X holds the type x names, and keeps how the author wrote
// that: a ticket on x.(*T).n says it too, and a caller has to be told.
func (s *specTrans) oweType(x *ast.TypeAssertExpr, owed string) {
	s.owe(owed)
	if s.t.assertGno == nil {
		s.t.assertGno = map[string]string{}
	}
	s.t.assertGno[stripParens(owed)] = types.ExprString(x)
}

// heapArrayOf reports whether a selector names an array field the package
// slices, which makes it a slice header here and gives it a slice's
// permission and elements.
func (s *specTrans) heapArrayOf(e ast.Expr) (int64, bool) {
	sel, ok := e.(*ast.SelectorExpr)
	if !ok {
		return 0, false
	}
	base := s.typeOfSpec(sel.X)
	if base == nil {
		return 0, false
	}
	owner := s.t.structOwner(base)
	if owner == "" {
		return 0, false
	}
	n, heap := s.t.heapArray[owner+"_"+sel.Sel.Name]
	return n, heap
}

// refStructOf names the struct a selector's field holds when that field is
// stored as a heap object, mirroring the code translator's rule so that a
// specification and the code it constrains agree on what a field is.
func (s *specTrans) refStructOf(sel *ast.SelectorExpr) string {
	base := s.typeOfSpec(sel.X)
	if base == nil {
		return ""
	}
	if path := s.pathTo(base, sel.Sel.Name); len(path) > 0 {
		return s.t.promotedStruct(base, s.encOf(sel.X, base), path, sel.Sel.Name)
	}
	owner := s.t.structOwner(base)
	if owner == "" {
		return ""
	}
	return s.t.refStruct[owner+"_"+sel.Sel.Name]
}

// knownSort returns the Viper sort of spec expression e when determinable
// (including `nil` -> "Ref"), or "" when e is an untyped ghost/permission form.
func (s *specTrans) knownSort(e ast.Expr) string {
	e = ast.Unparen(e)
	if id, ok := e.(*ast.Ident); ok && id.Name == "nil" {
		return "Ref"
	}
	typ := s.typeOfSpec(e)
	if typ == nil {
		return ""
	}
	return s.viperSortOfSpec(e, typ)
}

// viperSortOfSpec returns the emitted Viper sort of spec expression e whose
// Go type is typ, accounting for struct values held on the heap as Ref
// (addressed fields, struct globals, boxed locals).
func (s *specTrans) viperSortOfSpec(e ast.Expr, typ types.Type) string {
	for {
		switch x := e.(type) {
		case *ast.ParenExpr:
			e = x.X
			continue
		case *ast.CallExpr:
			if id, ok := x.Fun.(*ast.Ident); ok && (id.Name == "old" || id.Name == "oldAt") && len(x.Args) > 0 {
				e = x.Args[0]
				continue
			}
		default:
			unlisted(e, 0) // sorted by its type below; a wrong sort is ill-typed Viper
		}
		break
	}
	if sel, ok := e.(*ast.SelectorExpr); ok {
		if s.refStructOf(sel) != "" {
			return "Ref"
		}
		if base := s.typeOfSpec(sel.X); base != nil {
			if m := s.t.objModelAt(base); m != nil && m.opaque {
				return ""
			}
		}
	}
	if id, ok := e.(*ast.Ident); ok && isStructValue(typ) {
		if s.t.globals[id.Name] == "Ref" {
			if _, local := s.sc.names[id.Name]; !local {
				return "Ref"
			}
		}
		if s.inBody && !s.sc.bound[id.Name] {
			gnoName := id.Name
			if gno, ok := s.sc.renamed[id.Name]; ok {
				gnoName = gno
			}
			if _, boxed := s.t.boxedStruct[gnoName]; boxed {
				return "Ref"
			}
		}
	}
	return s.t.viperOf(typ)
}

// cellOf names the cell a selector's value sits in, mirroring the code
// translator: a field whose address is taken holds a reference to its value,
// so a specification has to open it the same way the code does.
func (s *specTrans) cellOf(sel *ast.SelectorExpr) string {
	base := s.typeOfSpec(sel.X)
	if base == nil {
		return ""
	}
	// Only a struct held as an object keeps the cells the code opens.
	enc := s.encOf(sel.X, base)
	if path := s.pathTo(base, sel.Sel.Name); len(path) > 0 {
		return s.t.promotedCell(base, enc, path, sel.Sel.Name)
	}
	if isStructValue(base) && enc != "Ref" {
		return ""
	}
	owner := s.t.structOwner(base)
	if owner == "" {
		return ""
	}
	return s.t.cellField[owner+"_"+sel.Sel.Name]
}

// pathTo is the embedded fields a promoted field of typ is reached through.
func (s *specTrans) pathTo(typ types.Type, name string) []*types.Var {
	if s.sc.pkg == nil {
		return nil
	}
	_, idx, _ := types.LookupFieldOrMethod(typ, true, s.sc.pkg, name)
	return embedFields(typ, idx)
}

// encOf is the Viper type e is held in: a struct value kept as an object (a
// package variable, an addressed local or field) is a Ref.
func (s *specTrans) encOf(e ast.Expr, typ types.Type) string {
	if isStructValue(typ) && s.viperSortOfSpec(e, typ) == "Ref" {
		return "Ref"
	}
	return s.t.viperOf(typ)
}

// adtDestructor reports whether a rendered location ends in an ADT
// destructor -- `r.ReadonlySet_v_set` rather than `r.set.Set_tree`. A
// destructor reads a part out of a value, so there is nothing to hold
// permission to. The field table decides, not the text: a user field whose
// name contains `_v_`, or a struct type named `..._v`, is not a destructor.
func (t *translator) adtDestructor(loc string) bool {
	if !strings.Contains(loc, ".") {
		return false
	}
	seg := loc[strings.LastIndexByte(loc, '.')+1:]
	for i := 0; i+3 <= len(seg); i++ {
		if seg[i:i+3] != "_v_" {
			continue
		}
		owner, field := seg[:i], seg[i+3:]
		if field == "" {
			continue
		}
		if owner == "" || t.structHasField(owner, field) {
			return true
		}
	}
	return false
}

// structHasField answers from the struct's field table, filling it first when
// adtFor has not generated this imported struct yet.
func (t *translator) structHasField(owner, field string) bool {
	if t.fields[owner] == nil {
		if typ := t.structType[owner]; typ != nil {
			t.adtFor(typ)
		}
	}
	for _, f := range t.fields[owner] {
		if f.name == field {
			return true
		}
	}
	return false
}

// inferTrigger picks the outermost term of a quantifier's body that mentions
// every bound name and is a legal trigger: a string join, an index by a bound
// name, or a call of a function. It answers false when no term qualifies.
func (s *specTrans) inferTrigger(body string, names []string) (string, bool) {
	src := implications(body)
	e, err := parser.ParseExpr(src)
	if err != nil {
		return "", false
	}
	bound := map[string]bool{}
	for _, n := range names {
		bound[n] = true
	}
	found := ""
	ast.Inspect(e, func(n ast.Node) bool {
		if found != "" {
			return false
		}
		x, ok := n.(ast.Expr)
		if !ok || !s.triggerTerm(x, bound) {
			return true
		}
		seen := map[string]bool{}
		ast.Inspect(x, func(m ast.Node) bool {
			if id, ok := m.(*ast.Ident); ok && bound[id.Name] {
				seen[id.Name] = true
			}
			return true
		})
		if len(seen) == len(bound) {
			found = src[x.Pos()-1 : x.End()-1] // ParseExpr's positions start at 1
		}
		return true
	})
	return found, found != ""
}

// triggerTerm: x may head a trigger, and nothing inside it is arithmetic or
// a comparison, which no trigger may hold over a bound name.
func (s *specTrans) triggerTerm(x ast.Expr, bound map[string]bool) bool {
	head := false
	switch x := x.(type) {
	case *ast.BinaryExpr:
		head = x.Op == token.ADD && (s.isStringOperand(x.X) || s.isStringOperand(x.Y))
	case *ast.IndexExpr:
		id, ok := ast.Unparen(x.Index).(*ast.Ident)
		base := s.typeOfSpec(x.X)
		// A slice element is aloc(arr, off + k): arithmetic, so no trigger.
		head = ok && bound[id.Name] && (isStringy(base) || isSequence(x.X) || isArrayValue(base))
	case *ast.CallExpr:
		head = !triggerlessCall(x)
	default:
		unlisted(x, 0) // no trigger: the author is asked for one
	}
	top := x
	if !head {
		return false
	}
	ok := true
	ast.Inspect(x, func(m ast.Node) bool {
		switch m := m.(type) {
		case *ast.BinaryExpr:
			if m.Op != token.ADD || !(s.isStringOperand(m.X) || s.isStringOperand(m.Y)) {
				ok = false
			}
		case *ast.UnaryExpr:
			ok = false
		case *ast.IndexExpr:
			// Below the head, a slice element would read as its location.
			if m != top && !isStringy(s.typeOfSpec(m.X)) && !isSequence(m.X) {
				ok = false
			}
		case *ast.CallExpr:
			if triggerlessCall(m) {
				ok = false
			}
		default:
			unlisted(m, 0) // a trigger only says where the prover looks: a poor one proves less
		}
		return ok
	})
	return ok
}

// triggerlessCall: the ghost language's own forms, which are not functions.
func triggerlessCall(x *ast.CallExpr) bool {
	id, ok := x.Fun.(*ast.Ident)
	if !ok {
		return false
	}
	switch id.Name {
	case "implies", "len", "cap", "acc", "accAll", "old", "oldAt", "view", "perm", "unfolding", "__quant__":
		return true
	case "same":
		return len(x.Args) == 2
	}
	return false
}

func isArrayValue(typ types.Type) bool {
	if typ == nil {
		return false
	}
	_, ok := typ.Underlying().(*types.Array)
	return ok
}

// lookupTypeName resolves a name that is a type, in the package or the
// universe; false for a function or anything else.
func (s *specTrans) lookupTypeName(name string) (types.Type, bool) {
	var obj types.Object
	if s.sc.pkg != nil {
		_, obj = s.sc.pkg.Scope().LookupParent(name, token.NoPos)
	} else {
		obj = types.Universe.Lookup(name)
	}
	if tn, ok := obj.(*types.TypeName); ok {
		return tn.Type(), true
	}
	return nil, false
}

// sameKindConv: to and from are both string, both bool, or both int/int64.
func sameKindConv(to, from types.Type) bool {
	kind := func(t types.Type) string {
		if t == nil {
			return ""
		}
		b, ok := t.Underlying().(*types.Basic)
		if !ok {
			return ""
		}
		switch b.Kind() {
		case types.String, types.UntypedString:
			return "s"
		case types.Bool, types.UntypedBool:
			return "b"
		case types.Int, types.Int64, types.UntypedInt:
			return "i"
		}
		return ""
	}
	return kind(to) != "" && kind(to) == kind(from)
}

// ghostWords are the calls a specification reads as its own, never as a
// conversion to a type of that name.
var ghostWords = map[string]bool{"any": true, "implies": true, "old": true, "acc": true, "accAll": true, "len": true, "has": true, "ite": true, "view": true, "cap": true, "same": true, "owned": true, "perm": true, "unfolding": true, "oldAt": true, "__quant__": true,
	"strLtIrreflF": true, "strLtTransF": true, "strLtTotalF": true}

// plainSame: for e of type typ, Gno's == is sameness, so Viper's == is right.
// any(e) of a plain e is, though typeOfSpec leaves it.
func (s *specTrans) plainSame(e ast.Expr, typ types.Type) bool {
	if typ != nil {
		return !types.IsInterface(typ) && !s.t.eqValue(typ)
	}
	switch x := ast.Unparen(e).(type) {
	case *ast.BinaryExpr, *ast.UnaryExpr:
		return true // a bool, or a number of a function written in Viper: no float
	case *ast.CallExpr:
		if fn, ok := x.Fun.(*ast.Ident); ok && len(x.Args) > 0 {
			switch {
			case fn.Name == "ite" && len(x.Args) == 3:
				return s.plainSame(x.Args[1], s.typeOfSpec(x.Args[1])) || s.plainSame(x.Args[2], s.typeOfSpec(x.Args[2]))
			case fn.Name == "old" && len(x.Args) == 1:
				return s.plainSame(x.Args[0], s.typeOfSpec(x.Args[0]))
			}
			return fn.Name == "strLt" || fn.Name == "any" && s.plainSame(x.Args[0], s.typeOfSpec(x.Args[0]))
		}
	default:
		unlisted(e, 0) // false: the caller refuses the ==
	}
	return false
}

// nowNamed is what a body rule's name is called in the tree now: x_s for a
// local hiding a parameter x, and its closure's field for a capture.
func (s *specTrans) nowNamed(name string) string {
	if now, ok := s.t.loopNames[name]; ok {
		return now
	}
	gno := s.sc.spelled(name)
	if now, ok := s.t.rename[gno]; ok && !strings.HasPrefix(now, envParam+".") {
		return now
	}
	return gno
}

// bodyType is the type of the variable a body rule's name reads, where the
// parameter list does not say it: a local, renamed or not, or a capture.
func (s *specTrans) bodyType(name string) types.Type {
	if !s.inBody || s.sc.bound[name] {
		return nil
	}
	now := s.nowNamed(name)
	if _, param := s.sc.names[name]; param && now == name {
		return nil
	}
	if own := s.t.localGo[now]; len(own) == 1 {
		return own[0]
	}
	return nil
}

// twoTypes reports whether a body rule's name could be locals of different
// types: they are told apart by a new name the rule cannot follow.
func (s *specTrans) twoTypes(name string) bool {
	if !s.inBody || s.sc.bound[name] {
		return false
	}
	now := s.nowNamed(name)
	_, param := s.sc.names[name]
	return len(s.t.localGo[now]) > 1 && !(param && now == name)
}

// localGoType types a body local for a ghost statement: from `x := e`
// (e's type) or `var x T`. Nil when undeclared, multi-valued, or when two
// declarations disagree.
func (t *translator) localGoType(fd *gnolang.FuncDecl, name string) types.Type {
	if fd == nil || t.ti == nil {
		return nil
	}
	var found types.Type
	clash := false
	note := func(typ types.Type) {
		switch {
		case typ == nil:
			clash = true
		case found == nil:
			found = typ
		case !types.Identical(found, typ):
			clash = true
		}
	}
	gnolang.Transcribe(fd, func(ns []gnolang.Node, ftype gnolang.TransField, index int,
		n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
		if stage != gnolang.TRANS_ENTER {
			return n, gnolang.TRANS_CONTINUE
		}
		switch st := n.(type) {
		case *gnolang.AssignStmt:
			if st.Op != gnolang.DEFINE {
				break
			}
			for i, l := range st.Lhs {
				if ne, ok := l.(*gnolang.NameExpr); ok && string(ne.Name) == name {
					if len(st.Lhs) != len(st.Rhs) {
						note(nil)
					} else {
						note(t.ti.at(st.Rhs[i].GetSpan()))
					}
				}
			}
		case *gnolang.ValueDecl:
			for _, ne := range st.NameExprs {
				if string(ne.Name) == name {
					if st.Type == nil {
						note(nil)
					} else {
						note(t.ti.at(st.Type.GetSpan()))
					}
				}
			}
		case *gnolang.RangeStmt:
			if st.Op != gnolang.DEFINE {
				break
			}
			if ne, ok := st.Key.(*gnolang.NameExpr); ok && string(ne.Name) == name {
				note(t.ti.at(ne.GetSpan()))
			}
			if ne, ok := st.Value.(*gnolang.NameExpr); ok && string(ne.Name) == name {
				note(t.ti.at(ne.GetSpan()))
			}
		case *gnolang.FuncDecl, *gnolang.FuncLitExpr, *gnolang.SwitchStmt: // the scope types a parameter, and bodyType, asked first, a switch's name
		default:
			unlisted(n, kBinds) // only what declares a local types it; the parts are visited
		}
		return n, gnolang.TRANS_CONTINUE
	})
	if !clash {
		return found
	}
	// A multi-value `:=` has no type in this walk, but go/types recorded
	// one on the variable: accept it when it is the only type (R94).
	var only types.Type
	for _, typ := range t.localGo[name] {
		switch {
		case typ == nil:
		case only == nil:
			only = typ
		case !types.Identical(only, typ):
			return nil
		}
	}
	return only
}

var callRe = regexp.MustCompile(`([A-Za-z_][A-Za-z0-9_]*)\(`)

// readsNoState reports whether e calls only ghost functions that read no
// state: no field, no global, no other call. Then old(e) is e.
func (t *translator) readsNoState(e string) bool {
	if strings.ContainsAny(e, ".[") {
		return false
	}
	calls := callRe.FindAllStringSubmatch(e, -1)
	if len(calls) == 0 {
		return false // a bare local or parameter: old() of it is harmless and common
	}
	for _, c := range calls {
		if !t.stateFree[c[1]] {
			return false
		}
	}
	return true
}
