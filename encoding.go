package main

// The type side: what a Gno type becomes in Viper, and the names the
// encoding uses for it. A struct by value is an ADT, a struct by pointer
// is a reference with one heap field per Go field, a slice is a header
// over a backing array, a map is an object holding a Viper Map.

import (
	"fmt"
	"go/types"
	"math/big"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
)

// adtName, ctorName and destructor name the ADT that represents a struct
// *value*. A struct behind a pointer stays on the heap, in prefixed fields;
// a struct value is copied on assignment, which is what an ADT gives us.
func adtName(structName string) string  { return structName + "_v" }
func ctorName(structName string) string { return structName + "_v_mk" }

// A field name is always emitted behind its type's prefix, so it cannot
// collide with a Viper keyword and must not be mangled -- a specification
// refers to it by its Go name.
func destructor(structName, field string) string {
	return structName + "_v_" + field
}

// fieldCollidesValue: a field called v declares T_v, the value encoding's
// own name, so such a struct has no encoding that Viper can read.
func fieldCollidesValue(n string) bool { return n == "v" || strings.HasPrefix(n, "v_") }

// collidingValueField names the first field that would collide with the
// struct's value encoding, if any.
func collidingValueField(st *types.Struct) string {
	for i := 0; i < st.NumFields(); i++ {
		if n := st.Field(i).Name(); fieldCollidesValue(n) {
			return n
		}
	}
	return ""
}

// declaredInSiblingFile reports whether a named struct is declared in
// another file of the package being translated. A struct from an imported
// package is not one, however the importer names it.
func (t *translator) declaredInSiblingFile(typ types.Type) bool {
	named, ok := types.Unalias(typ).(*types.Named)
	if !ok || named.Obj() == nil || t.ti == nil || t.ti.pkg == nil || named.Obj().Pkg() != t.ti.pkg {
		return false
	}
	f := t.ti.goFset.File(named.Obj().Pos())
	return f != nil && filepath.Base(f.Name()) != t.ti.self
}

// refuseSiblingUse reports a use of a sibling struct whose field collides
// with the value encoding, as typeDecl does at the declaration. A plain v
// field collides only on the heap; a v_X field collides on every use.
func (t *translator) refuseSiblingUse(typ types.Type, span gnolang.Span, heap bool) bool {
	typ = types.Unalias(typ)
	if ptr, ok := typ.(*types.Pointer); ok {
		typ = types.Unalias(ptr.Elem())
	}
	if !t.declaredInSiblingFile(typ) {
		return false
	}
	st, ok := typ.Underlying().(*types.Struct)
	if !ok {
		return false
	}
	field := collidingValueField(st)
	if field == "" || (field == "v" && !heap) {
		return false
	}
	name := t.structKeyOf(typ)
	if slices.Contains(t.refusedSiblingValues, name) {
		return true
	}
	t.refusedSiblingValues = append(t.refusedSiblingValues, name)
	t.errorf(span, "a field named %s collides with the %s value type; rename it to translate this struct", field, adtName(name))
	return true
}

// siblingValueFieldRefused reports whether a use refused a sibling struct
// because one of its fields collides with the value encoding.
func (t *translator) siblingValueFieldRefused(name string) bool {
	return slices.Contains(t.refusedSiblingValues, name)
}

// refuseStruct records a struct whose encoding cannot be declared, so every
// selector on it is refused rather than emitted with a name nothing declares.
func (t *translator) refuseStruct(name string) {
	if t.refusedStructs == nil {
		t.refusedStructs = map[string]bool{}
	}
	t.refusedStructs[name] = true
}

// zeroValue is Go's zero value in the Viper type.
func zeroValue(viperType string) string {
	switch {
	case viperType == "Int":
		return "0"
	case viperType == "Bool":
		return "false"
	case viperType == "Flt":
		return "fZero()"
	case strings.HasPrefix(viperType, "Seq["):
		return viperType + "()"
	case strings.HasSuffix(viperType, "_v"):
		return "" // a nested struct value has no literal zero here
	default:
		return "null"
	}
}

// structKeyOf names a struct type uniquely: a bare name for this package, and
// a qualified one otherwise, so two packages' Tree cannot collide.
// typeNameOf names any named type the way declarations do, so a method's
// call site and its declaration agree. Method names are qualified by their
// receiver type: two types in one file may both declare Get.
func (t *translator) typeNameOf(typ types.Type) string {
	if typ == nil {
		return ""
	}
	if ptr, ok := typ.Underlying().(*types.Pointer); ok {
		typ = ptr.Elem()
	}
	if st, ok := types.Unalias(typ).(*types.Struct); ok {
		return anonStructName(st)
	}
	named, ok := types.Unalias(typ).(*types.Named)
	if !ok {
		return ""
	}
	return t.qualName(named.Obj())
}

// qualName names a declared type: each part doubles its `_` and one `_`
// joins them, so a local avl_Tree (avl__Tree) never meets avl.Tree
// (avl_Tree): struct keys and tags are injective (C7-4).
func (t *translator) qualName(obj *types.TypeName) string {
	if t.isLocalPkg(obj.Pkg()) {
		return dblUnderscore(obj.Name())
	}
	return dblUnderscore(strings.TrimSuffix(t.pkgQual(obj.Pkg()), "_")) + "_" + dblUnderscore(obj.Name())
}

func dblUnderscore(s string) string { return strings.ReplaceAll(s, "_", "__") }

// isLocalPkg reports whether pkg is the package being translated: by path,
// since another package may share its name.
func (t *translator) isLocalPkg(pkg *types.Package) bool {
	if pkg == nil {
		return true
	}
	if t.ti != nil && t.ti.pkg != nil {
		return pkg.Path() == t.ti.pkg.Path()
	}
	return pkg.Name() == t.pkg
}

// pkgQual is the prefix naming another package's types: its name, unless two
// reachable packages (or this one) share that name, then its escaped path.
func (t *translator) pkgQual(pkg *types.Package) string {
	if t.ti != nil && t.ti.pkg != nil && t.pkgPathsOf != t.ti.pkg {
		t.pkgPaths, t.pkgPathsOf = map[string]map[string]bool{}, t.ti.pkg
		var walk func(p *types.Package)
		walk = func(p *types.Package) {
			if t.pkgPaths[p.Name()] == nil {
				t.pkgPaths[p.Name()] = map[string]bool{}
			}
			if t.pkgPaths[p.Name()][p.Path()] {
				return
			}
			t.pkgPaths[p.Name()][p.Path()] = true
			for _, q := range p.Imports() {
				walk(q)
			}
		}
		walk(t.ti.pkg)
	}
	if t.pkgPaths == nil {
		t.pkgPaths = map[string]map[string]bool{}
	}
	paths := t.pkgPaths[pkg.Name()]
	if paths == nil {
		paths = map[string]bool{}
		t.pkgPaths[pkg.Name()] = paths
	}
	paths[pkg.Path()] = true // a package reached some other way still counts
	if len(paths) > 1 || pkg.Name() == t.pkg {
		return escPath(pkg.Path()) + "_"
	}
	return pkg.Name()
}

// escPath spells a package path as an identifier, one-to-one for valid
// paths: [a-z0-9] kept, '/' as '_', any other byte as _X<hex>.
func escPath(path string) string {
	var b strings.Builder
	for i := 0; i < len(path); i++ {
		switch c := path[i]; {
		case c >= 'a' && c <= 'z', c >= '0' && c <= '9':
			b.WriteByte(c)
		case c == '/':
			b.WriteByte('_')
		default:
			fmt.Fprintf(&b, "_X%02X", c)
		}
	}
	return b.String()
}

// ownMethod is methodName for a type of this package, by its name in Gno. Any
// other spelling misses the declaration of a type with an underscore.
func ownMethod(recv, method string) string { return methodName(dblUnderscore(recv), method) }

// methodName is the flat Viper name of a method on a named receiver type.
func methodName(recv, method string) string {
	if recv == "" {
		return ident(method)
	}
	return mangleNonASCII(recv) + "_" + ident(method)
}

// structFieldName mangles non-ASCII field names and numbers duplicate blank
// `_` fields (`_`, `_1`, `_2`, ...) so Viper never sees duplicate field names.
func structFieldName(name string, blankCount *int) string {
	if name == "_" {
		*blankCount++
		if *blankCount > 1 {
			return fmt.Sprintf("_%d", *blankCount-1)
		}
		return "_"
	}
	return mangleNonASCII(name)
}

// structOwner is structKeyOf through one pointer: the struct a selector reads.
func (t *translator) structOwner(typ types.Type) string {
	if typ == nil {
		return ""
	}
	if ptr, ok := typ.Underlying().(*types.Pointer); ok {
		typ = ptr.Elem()
	}
	return t.structKeyOf(typ)
}

// ownStruct is structOwner for a struct of this package only: how a library's
// fields are held is not this package's to change.
func (t *translator) ownStruct(typ types.Type) string {
	if ptr, ok := nonNil(typ).(*types.Pointer); ok {
		typ = ptr.Elem()
	}
	if n, ok := types.Unalias(typ).(*types.Named); ok && !t.isLocalPkg(n.Obj().Pkg()) {
		return ""
	}
	return t.structOwner(typ)
}

func (t *translator) structKeyOf(typ types.Type) string {
	if st, ok := types.Unalias(typ).(*types.Struct); ok {
		return anonStructName(st)
	}
	named, ok := types.Unalias(typ).(*types.Named)
	if !ok {
		return ""
	}
	if _, ok := named.Underlying().(*types.Struct); !ok {
		return ""
	}
	return t.qualName(named.Obj())
}

// unaliasIndex replaces every recorded type by the one it aliases: `type B =
// p.Board` is p.Board, and the encoding keys structs by their *types.Named.
func (ti *typeIndex) unaliasIndex() {
	if ti == nil {
		return
	}
	for k, v := range ti.bySpan {
		ti.bySpan[k] = deepUnalias(v)
	}
	for k, v := range ti.narrowest {
		ti.narrowest[k] = deepUnalias(v)
	}
	for _, cs := range ti.fromStart {
		for i := range cs {
			cs[i].typ = deepUnalias(cs[i].typ)
		}
	}
}

// deepUnalias resolves aliases through pointers, slices, arrays and maps,
// rebuilding a composite type only when one of its parts was an alias.
func deepUnalias(typ types.Type) types.Type {
	switch x := typ.(type) {
	case *types.Alias:
		return deepUnalias(types.Unalias(x))
	case *types.Pointer:
		if e := deepUnalias(x.Elem()); e != x.Elem() {
			return types.NewPointer(e)
		}
	case *types.Slice:
		if e := deepUnalias(x.Elem()); e != x.Elem() {
			return types.NewSlice(e)
		}
	case *types.Array:
		if e := deepUnalias(x.Elem()); e != x.Elem() {
			return types.NewArray(e, x.Len())
		}
	case *types.Map:
		k, e := deepUnalias(x.Key()), deepUnalias(x.Elem())
		if k != x.Key() || e != x.Elem() {
			return types.NewMap(k, e)
		}
	}
	return typ
}

// adtFor returns the ADT name for a struct value type, generating the
// declaration from go/types when the struct is declared in another package.
func (t *translator) adtFor(typ types.Type) string {
	key := t.structKeyOf(typ)
	if key == "" {
		return ""
	}
	// No value encoding for a struct whose array field is on the heap:
	// the ADT would carry the header, so a copy would share the buffer.
	// Every caller refuses rather than guessing when there is no ADT.
	if t.hasHeapArray(key) {
		return ""
	}
	if t.fields[key] != nil {
		return adtName(key)
	}

	st, ok := typ.Underlying().(*types.Struct)
	if !ok {
		return ""
	}
	// A field named v only collides once this struct's heap fields are
	// declared (`field T_v`), which heapFieldsFor refuses; a value-only
	// struct has no heap field and its T_v ADT is the only declaration.
	t.fields[key] = []structField{} // registered before recursing
	// struct{} registered before its declaration is re-registered after
	// typeDecl clears it; listing it twice emitted its ADT twice.
	if !slices.Contains(t.adtOrder, key) {
		t.adtOrder = append(t.adtOrder, key)
	}

	// Addressed fields are recorded under the bare type name, which is what
	// the heap-field path uses too; the ADT's own key may be qualified.
	bare := t.structOwner(typ)
	// Remembered so that naming this struct's heap fields later can declare
	// them: an imported struct used by value gets an ADT here and nothing
	// else, and the first &x or copy then names fields nobody declared.
	// Under both spellings, because the heap fields are qualified by the
	// package and the addressed-field table is not.
	if bare != "" {
		t.structType[bare] = typ
	}
	t.structType[key] = typ

	var parts []string
	blankCount := 0
	for i := 0; i < st.NumFields(); i++ {
		f := st.Field(i)
		fname := structFieldName(f.Name(), &blankCount)
		ft := t.viperOf(f.Type())
		if ft == "" {
			ft = "Ref"
		}
		_, held, cell := t.boxing(bare+"_"+fname, ft)
		t.fields[key] = append(t.fields[key], structField{fname, held, cell, f.Type()})
		parts = append(parts, fmt.Sprintf("%s: %s", destructor(key, fname), held))
	}
	where := "declared in another package"
	if _, anon := types.Unalias(typ).(*types.Struct); anon {
		where = "an anonymous struct, keyed by its fields"
	}
	t.adts[key] = fmt.Sprintf("\n// %s, %s\nadt %s {\n  %s(%s)\n}\n",
		key, where, adtName(key), ctorName(key), strings.Join(parts, ", "))
	return adtName(key)
}

// ownerOf names the struct a selector reads from, since Viper's fields are
// global and ours are prefixed with the type.
func (t *translator) ownerOf(x *gnolang.SelectorExpr) string {
	if typ := t.ti.at(x.X.GetSpan()); isStructValue(typ) {
		t.refuseSiblingUse(typ, x.GetSpan(), false)
		if name := t.adtFor(typ); name != "" {
			return strings.TrimSuffix(name, "_v")
		}
	}
	// A struct behind a pointer: its heap fields are named by the QUALIFIED
	// type name, the one allocation uses too. The bare name is not unique.
	if name := t.typeNameOf(t.ti.at(x.X.GetSpan())); name != "" && t.structOwner(t.ti.at(x.X.GetSpan())) != "" {
		t.heapFieldsFor(name, t.ti.at(x.X.GetSpan()), x.GetSpan())
		return name
	}
	if typ := strings.TrimPrefix(t.gnoTypeOf(x.X), "*"); typ != "" && t.structs[dblUnderscore(typ)] {
		return dblUnderscore(typ)
	}
	if len(t.structs) == 1 {
		for name := range t.structs {
			return name
		}
	}
	t.errorf(x.GetSpan(), "selector .%s needs type information", x.Sel)
	return "Unknown"
}

func (t *translator) viperType(expr gnolang.Expr) string {
	// Prefer what go/types resolved: it covers qualified types (std.Address),
	// named types from other files, and Gno's own vocabulary through the
	// builtins shim.
	if typ := t.ti.at(expr.GetSpan()); typ != nil {
		t.refuseSiblingUse(typ, expr.GetSpan(), false)
		if t.frameMode() && isRuntimeRealmType(typ) {
			return "Ref"
		}
		if isStructValue(typ) {
			// A struct holding a sliced array field cannot be a value
			// here: the field is a header, and copying the value would
			// share the buffer where Go copies it. Refused rather than
			// aliased, because aliasing is the one error that verifies.
			if name := t.structOwner(typ); t.hasHeapArray(name) {
				t.errorf(expr.GetSpan(),
					"%s holds an array this package slices, so it cannot be used by value: a copy would share the buffer that Go copies, which is unsupported", structNameOfGo(typ))
				return "Ref"
			}
			// A value receiver is exempt here only: checkValueRecv refuses
			// its body unless every use of the shared field is a read.
			if !t.valueRecv && t.refuseShared(expr.GetSpan(), typ) {
				return "Ref"
			}
			if name := t.adtFor(typ); name != "" {
				return name
			}
			// struct{} has one value and no fields, so there is no ADT to
			// build: it is the unit value, which is a reference.
			if isEmptyStruct(typ) {
				return "Ref"
			}
			t.errorf(expr.GetSpan(), "unsupported struct value type")
			return "Ref"
		}
		if arr, isArr := typ.Underlying().(*types.Array); isArr {
			if !t.valueRecv && t.refuseShared(expr.GetSpan(), typ) {
				return "Ref"
			}
			for e := arr.Elem(); ; {
				if isStructValue(e) {
					if name := t.structOwner(e); t.hasHeapArray(name) {
						t.errorf(expr.GetSpan(),
							"%s holds an array this package slices, so it cannot be used by value: a copy would share the buffer that Go copies, which is unsupported", structNameOfGo(e))
						return "Ref"
					}
					break
				}
				if sub, ok := e.Underlying().(*types.Array); ok {
					e = sub.Elem()
					continue
				}
				break
			}
			if v := t.viperOf(typ); v != "" {
				return v
			}
		}
		if v := viperTypeOfGo(typ); v != "" {
			return v
		}
	}

	switch e := expr.(type) {
	case *gnolang.NameExpr:
		switch string(e.Name) {
		case "int", "int8", "int16", "int32", "int64",
			"uint", "uint8", "uint16", "uint32", "uint64", "byte", "rune":
			return "Int"
		case "bool":
			return "Bool"
		case "string":
			return "Seq[Int]"
		case "float32", "float64":
			return "Flt"
		case "any", "error", "realm":
			// an interface value: a reference, possibly null
			return "Ref"
		case "nil":
			// `case nil:` in a type switch binds the nil interface itself
			return "Ref"
		case "address":
			// Gno's address is a named string
			return "Seq[Int]"
		default:
			if t.structs[dblUnderscore(string(e.Name))] {
				return "Ref"
			}
			t.errorf(e.GetSpan(), "unsupported type %s", e.Name)
			return "Ref"
		}
	case *gnolang.StarExpr:
		return "Ref"
	case *gnolang.SliceTypeExpr:
		return "Ref" // a slice header
	case *gnolang.ArrayTypeExpr:
		// A Go array is a value: assigning or passing it copies. Viper's
		// sequences have exactly those semantics.
		return "Seq[" + t.viperType(e.Elt) + "]"
	default:
		t.errorf(expr.GetSpan(), "unsupported type expression %T", expr)
		return "Ref"
	}
}

// gnoTypeString renders a type expression back, enough to recognise slices
// and their element types.
func gnoTypeString(expr gnolang.Expr) string {
	switch e := expr.(type) {
	case *gnolang.NameExpr:
		return string(e.Name)
	case *gnolang.StarExpr:
		return "*" + gnoTypeString(e.X)
	case *gnolang.SliceTypeExpr:
		return "[]" + gnoTypeString(e.Elt)
	case *gnolang.ArrayTypeExpr:
		return "[...]" + gnoTypeString(e.Elt)
	case *gnolang.SelectorExpr:
		// pkg.T. We have no model for it, but a stable name is enough to
		// give it a tag of its own, which makes a type assertion to it an
		// unknown test rather than a refusal.
		return gnoTypeString(e.X) + "." + string(e.Sel)
	default:
		return ""
	}
}

// embeddedName is Go's rule for an embedded field: it is called after its
// type, with any pointer and package qualifier dropped.
func embeddedName(typ gnolang.Expr) string {
	name := strings.TrimPrefix(gnoTypeString(typ), "*")
	if i := strings.LastIndexByte(name, '.'); i >= 0 {
		name = name[i+1:]
	}
	return name
}

// elemField picks the element field for a slice's element type.
// mapField names the field a map's contents live in. A Gno map is a
// reference -- two variables can name the same one -- so the Viper Map is
// held in an object rather than being the value itself. There is one field
// per key/value type pair, declared where it is used.
func (t *translator) mapField(typ types.Type) string {
	m, ok := nonNil(typ).(*types.Map)
	if !ok {
		return ""
	}
	k, v := t.viperOf(m.Key()), t.viperOf(m.Elem())
	if k == "" || v == "" {
		return ""
	}
	if arr, ok := m.Key().Underlying().(*types.Array); ok && k == "Seq[Int]" && intWidth(arr.Elem()) != "U8" {
		t.wideKeyMap = typ
	}
	name := "map_" + viperTag(k) + "_" + viperTag(v)
	if t.mapFields[name] == "" {
		t.mapFields[name] = fmt.Sprintf("field %s: Map[%s, %s]\n", name, k, v)
		t.mapOrder = append(t.mapOrder, name)
	}
	return name
}

// viperTag makes a Viper type name usable inside an identifier.
func viperTag(viper string) string {
	switch viper {
	case "Seq[Int]":
		return "Str"
	}
	return strings.NewReplacer("[", "_", "]", "", ", ", "_", " ", "").Replace(viper)
}

// mapTypeOf gives the Viper Map type for a Gno map, for an empty literal.
func (t *translator) mapTypeOf(typ types.Type) string {
	m, ok := nonNil(typ).(*types.Map)
	if !ok {
		return ""
	}
	return fmt.Sprintf("Map[%s, %s]", t.viperOf(m.Key()), t.viperOf(m.Elem()))
}

// sliceElem names the element field for a slice type. A struct element is
// a value, so it needs a field of its own ADT type rather than a Ref:
// storing the ADT in elem_Ref is what made these slices ill-typed.
func (t *translator) sliceElem(typ types.Type) string {
	elem := elemTypeOf(typ)
	if elem == nil {
		return ""
	}
	sl := sliceLike{elem}
	if isStructValue(sl.Elem()) {
		adt := t.adtFor(sl.Elem())
		if adt == "" {
			return ""
		}
		name := "elem_" + adt
		if t.elemFields[name] == "" {
			t.elemFields[name] = fmt.Sprintf("field %s: %s\n", name, adt)
			t.elemOrder = append(t.elemOrder, name)
		}
		return name
	}
	// An array element is a value, as an array local is: a field of its
	// sequence sort, not a Ref the locals it is read into cannot hold.
	if _, isArr := sl.Elem().Underlying().(*types.Array); isArr {
		v := t.viperOf(sl.Elem())
		if v == "" || v == "Ref" {
			return ""
		}
		// Not viperTag: an [N]int would share elem_Str with strings.
		name := "elem_Arr_" + strings.NewReplacer("[", "_", "]", "", ", ", "_", " ", "").Replace(v)
		if t.elemFields[name] == "" {
			t.elemFields[name] = fmt.Sprintf("field %s: %s\n", name, v)
			t.elemOrder = append(t.elemOrder, name)
		}
		return name
	}
	// A float element lives in a Flt field, declared when a slice needs one.
	if viperTypeOfGo(sl.Elem()) == "Flt" {
		if t.elemFields["elem_Flt"] == "" {
			t.elemFields["elem_Flt"] = "field elem_Flt: Flt\n"
			t.elemOrder = append(t.elemOrder, "elem_Flt")
		}
		return "elem_Flt"
	}
	return sliceElemField(typ)
}

func (t *translator) elemField(gnoSliceType string) string {
	elem, ok := strings.CutPrefix(gnoSliceType, "[]")
	if !ok {
		return ""
	}
	switch {
	case isIntType(elem):
		return "elem_Int"
	case elem == "bool":
		return "elem_Bool"
	case elem == "string":
		return "elem_Str"
	default:
		return "elem_Ref"
	}
}

// boxing decides how a struct field is stored. A field whose address is
// taken is a location in its own right, so the heap field holds a reference
// to it; the value form keeps the value, because copying a struct copies
// the field rather than sharing it. Returns the heap field's type, the
// value's type, and the cell a scalar sits in.
func (t *translator) boxing(key, viper string) (heap, held, cell string) {
	if !t.refField[key] {
		return viper, viper, ""
	}
	if cell = ptrField(viper); cell != "" {
		t.cellField[key] = cell
		return "Ref", viper, cell
	}
	t.refStruct[key] = strings.TrimSuffix(viper, "_v")
	return "Ref", "Ref", ""
}

// cellName is the heap cell standing for an addressed variable. A cell whose
// spelling is a name the body uses gets a $, which no Gno name can hold.
func (t *translator) cellName(name string) string {
	cell := name + "_c"
	if len(t.localGo[cell]) > 0 || len(t.localObj[cell]) > 0 {
		cell += "$"
	}
	return cell
}

// pointeeField gives the cell field a dereference of e reads, or "" when e
// points at a struct, whose fields are locations in their own right.
func (t *translator) pointeeField(e gnolang.Expr) string {
	typ := t.ti.at(e.GetSpan())
	if typ == nil {
		return ""
	}
	ptr, ok := typ.Underlying().(*types.Pointer)
	if !ok {
		return ""
	}
	// A struct behind the pointer IS its fields, so there is no cell. A
	// pointer to a pointer is not that: **T has a cell holding the *T.
	// An empty struct encoded as Ref (unitValue(), i.e. no ADT) uses a ptr_Ref
	// cell just like new(struct{}) and var s struct{}; &s.
	if isStructValue(ptr.Elem()) && !t.isUnitStruct(ptr.Elem()) {
		return ""
	}
	return ptrField(t.viperOf(ptr.Elem()))
}

// ptrField is the cell field holding a pointee of the given Viper type.
// A struct behind a pointer keeps its own fields instead, so it has none.
func ptrField(viper string) string {
	switch viper {
	case "Int":
		return "ptr_Int"
	case "Bool":
		return "ptr_Bool"
	case "Seq[Int]":
		return "ptr_Str"
	case "Ref":
		return "ptr_Ref"
	case "Flt":
		return "ptr_Flt"
	case "Seq[Bool]":
		return "ptr_SeqBool"
	case "Seq[Seq[Int]]":
		return "ptr_SeqStr"
	case "Seq[Ref]":
		return "ptr_SeqRef"
	case "Seq[Flt]":
		return "ptr_SeqFlt"
	}
	return ""
}

// nonNil keeps the underlying type lookup total.
func nonNil(typ types.Type) types.Type {
	if typ == nil {
		return types.Typ[types.Invalid]
	}
	return typ.Underlying()
}

// heapOrAdt registers whatever declaration a struct value needs, so a
// specification mentioning a type the code never touched still type-checks.
func (t *translator) heapOrAdt(typ types.Type) { t.adtFor(typ) }

// noSpan marks a heap-field request with no expression to blame: a
// speculative lookup, which must not report a collision.
var noSpan gnolang.Span

// heapFieldsFor declares the heap fields of a struct reached through a
// pointer whose type is declared in another file or package. Without them
// every selector on it is an undeclared field.
func (t *translator) heapFieldsFor(name string, typ types.Type, span gnolang.Span) {
	key := "fields " + name
	if name == "" || typ == nil || t.structs[name] || t.extern[key] != "" {
		return
	}
	under := typ
	if ptr, ok := under.Underlying().(*types.Pointer); ok {
		under = ptr.Elem()
	}
	st, ok := under.Underlying().(*types.Struct)
	if !ok {
		return
	}
	if field := collidingValueField(st); field != "" && t.structKeyOf(under) == name {
		// A sibling struct's heap field would be named after the value
		// encoding, so say it here rather than emit a field nothing declares.
		if span.Pos.Line > 0 && t.declaredInSiblingFile(under) {
			t.errorf(span, "a field named %s collides with the %s value type; rename it to translate this struct", field, adtName(name))
		}
		t.refuseStruct(name)
		return
	}

	var b strings.Builder
	var decls []string
	fmt.Fprintf(&b, "// *%s, declared outside this file: its heap fields\n", name)
	blankCount := 0
	for i := 0; i < st.NumFields(); i++ {
		f := st.Field(i)
		fname := structFieldName(f.Name(), &blankCount)
		ft := t.viperOf(f.Type())
		if _, sliced := t.heapArray[name+"_"+fname]; ft == "" || sliced {
			ft = "Ref" // a sliced array field holds a header, as in decls.go
		}
		heap, held, _ := t.boxing(name+"_"+fname, ft)
		t.types[name+"_"+fname] = held
		fmt.Fprintf(&b, "field %s_%s: %s\n", name, fname, heap)
		decls = append(decls, fname+": "+heap)
	}
	t.noteFieldShape(name, st, decls)
	t.extern[key] = b.String()
	t.externOrder = append(t.externOrder, key)
}

// isUnitStruct reports whether typ is an empty struct encoded as Viper Ref
// (`unitValue()`) rather than a named ADT (`T_v`).
func (t *translator) isUnitStruct(typ types.Type) bool {
	return isEmptyStruct(typ) && t.adtFor(typ) == ""
}

// zeroOfType is Go's zero value for Go type typ: unitValue() for struct{},
// arrayZero for [N]T held as a sequence, and zeroFor for everything else
// (recursing into nested struct ADTs).
func (t *translator) zeroOfType(typ types.Type) string {
	if typ == nil {
		return ""
	}
	if t.isUnitStruct(typ) {
		return t.unitValue()
	}
	vt := t.viperOf(typ)
	if arr, ok := nonNil(typ).Underlying().(*types.Array); ok && strings.HasPrefix(vt, "Seq[") {
		return t.arrayZero(arr, vt)
	}
	return t.zeroFor(vt)
}

// zeroFor is Go's zero value. A nested struct value has no literal zero in
// Viper, so it is built from its fields' zeros, recursively.
func (t *translator) zeroFor(viper string) string {
	if z := zeroValue(viper); z != "" {
		return z
	}
	name := strings.TrimSuffix(viper, "_v")
	fields, ok := t.fields[name]
	if !ok {
		return ""
	}
	values := make([]string, len(fields))
	for i, f := range fields {
		if values[i] = t.fieldZero(f); values[i] == "" {
			return ""
		}
	}
	return fmt.Sprintf("%s(%s)", ctorName(name), strings.Join(values, ", "))
}

// elemViper is the Viper type an element field holds. The four in the
// prelude are named for the type rather than spelled with it; a slice of
// struct values names its ADT directly.
func (t *translator) elemViper(elem string) string {
	if v, ok := map[string]string{"Int": "Int", "Bool": "Bool", "Str": "Seq[Int]", "Ref": "Ref"}[elem]; ok {
		return v
	}
	// An array element's sort is the one its field was declared with.
	if decl, ok := strings.CutPrefix(t.elemFields["elem_"+elem], "field elem_"+elem+": "); ok && strings.HasPrefix(elem, "Arr_") {
		return strings.TrimSpace(decl)
	}
	return elem
}

func isIntType(name string) bool {
	switch name {
	case "int", "int8", "int16", "int32", "int64",
		"uint", "uint8", "uint16", "uint32", "uint64", "byte", "rune":
		return true
	}
	return false
}

// typeOf is a best-effort type for an expression, from the declared types of
// fields, parameters and results.
func (t *translator) typeOf(e gnolang.Expr) string {
	switch x := e.(type) {
	case *gnolang.NameExpr:
		return t.types[string(x.Name)]
	case *gnolang.SelectorExpr:
		for name := range t.structs {
			if typ, ok := t.types[name+"_"+string(x.Sel)]; ok {
				return typ
			}
		}
	case *gnolang.BasicLitExpr:
		if strings.HasPrefix(x.Value, `"`) {
			return "Seq[Int]"
		}
		return "Int"
	default:
		unlisted(e, 0) // "": asked last, where nothing else knows a type
	}
	return ""
}

// viperTypeAt is the type of an expression according to go/types, falling back
// to what the translator recorded from declarations.
func (t *translator) viperTypeAt(e gnolang.Expr) string {
	// A sliced array field holds a header, whatever its Go type says.
	if _, heap := t.heapArrayOf(e); heap {
		return "Ref"
	}
	if typ := t.viperOf(t.ti.at(e.GetSpan())); typ != "" {
		return typ
	}
	return t.typeOf(e)
}

// viperOf maps a Go type to its Viper counterpart, sending a struct value to
// its ADT rather than to a reference.
func (t *translator) viperOf(typ types.Type) string {
	if t.frameMode() && isRuntimeRealmType(typ) {
		return "Ref"
	}
	if isStructValue(typ) {
		if name := t.adtFor(typ); name != "" {
			return name
		}
	}
	// An array holds its elements as values, not references: an element that
	// is a struct ADT (or an array of one, recursively) keeps its value sort.
	if arr, ok := nonNil(typ).(*types.Array); ok {
		if elem := t.viperOf(arr.Elem()); elem != "" && elem != "Ref" {
			return "Seq[" + elem + "]"
		}
	}
	return viperTypeOfGo(typ)
}

// gnoTypeOf is the Gno-level type of an expression, where the translator
// recorded one.
func (t *translator) gnoTypeOf(e gnolang.Expr) string {
	switch x := e.(type) {
	case *gnolang.NameExpr:
		return t.gnoType[string(x.Name)]
	case *gnolang.SelectorExpr:
		for name := range t.structs {
			if typ, ok := t.gnoType[name+"_"+string(x.Sel)]; ok {
				return typ
			}
		}
	case *gnolang.SliceExpr:
		return t.gnoTypeOf(x.X)
	default:
		unlisted(e, 0) // "": asked last, where nothing else knows a type
	}
	return ""
}

// isArrayExpr reports whether an expression has a Go array type.
func (t *translator) isArrayExpr(e gnolang.Expr) bool {
	// A sliced array FIELD is not one of these: it holds a slice header, so
	// every path that treats an array as a sequence has to leave it to the
	// slice machinery, which is where aliasing is real.
	if _, heap := t.heapArrayOf(e); heap {
		return false
	}
	if _, _, boxed := t.arrBox(e); boxed {
		return false // a sliced local array: also a header, read as a value only by name
	}
	// The type index decides when it knows; the name-keyed record is a fallback
	// (a selector there takes any struct's field of that name).
	if typ := t.ti.at(e.GetSpan()); typ != nil {
		return isArrayType(typ)
	}
	return strings.HasPrefix(t.gnoTypeOf(e), "[...]")
}

// heapArrayOf names the length of the array a selector reads, when that
// field is one the package slices and so lives on the heap.
func (t *translator) heapArrayOf(e gnolang.Expr) (int64, bool) {
	sel, ok := e.(*gnolang.SelectorExpr)
	if !ok {
		return 0, false
	}
	owner := t.structOwner(t.ti.at(sel.X.GetSpan()))
	if owner == "" {
		return 0, false
	}
	n, heap := t.heapArray[owner+"_"+string(sel.Sel)]
	return n, heap
}

// arrayLenOf reads the length out of an array type expression, or -1.
func arrayLenOf(expr gnolang.Expr) int64 {
	at, ok := expr.(*gnolang.ArrayTypeExpr)
	if !ok || at.Len == nil {
		return -1
	}
	lit, ok := at.Len.(*gnolang.BasicLitExpr)
	if !ok {
		return -1
	}
	n, err := strconv.ParseInt(lit.Value, 0, 64) // 010 is eight
	if err != nil {
		return -1
	}
	return n
}

// arrayLenOfExpr reads the length out of a syntactic array type expression OR
// a named type whose underlying Go type is an array (e.g. `type u256 [4]uint64`).
func (t *translator) arrayLenOfExpr(expr gnolang.Expr) int64 {
	if n := arrayLenOf(expr); n >= 0 {
		return n
	}
	if t.ti != nil && expr != nil {
		if typ := t.ti.at(expr.GetSpan()); typ != nil {
			if arr, ok := nonNil(typ).Underlying().(*types.Array); ok {
				return arr.Len()
			}
		}
	}
	return -1
}

// basicTags gives every basic kind a fixed negative tag of its own: the VM
// tells int from int64 at an assertion and at ==. byte and rune are aliases.
var basicTags = map[string]int{
	"int": -1, "bool": -2, "string": -3, "error": -4, "float64": -5,
	"float32": -6, "int8": -7, "int16": -8, "int32": -9, "rune": -9, "int64": -10,
	"uint": -11, "uint8": -12, "byte": -12, "uint16": -13, "uint32": -14,
	"uint64": -15, "uintptr": -16,
}

// tagOf numbers a type for the dynamic-type test. Basic types get fixed
// negative tags; named types are numbered as they are met, which is stable
// within a file.
func (t *translator) tagOf(name string) int {
	if tag, ok := basicTags[name]; ok {
		return tag
	}
	if tag, ok := t.tags[name]; ok {
		return tag
	}
	tag := len(t.tags) + 1
	t.tags[name] = tag
	return tag
}

// basicName is a basic type's name for its tag, the untyped kinds under the
// type a constant of that kind defaults to.
func basicName(b *types.Basic) string {
	switch b.Kind() {
	case types.UntypedInt:
		return "int"
	case types.UntypedRune:
		return "int32"
	case types.UntypedFloat:
		return "float64"
	case types.UntypedString:
		return "string"
	case types.UntypedBool:
		return "bool"
	}
	return types.Typ[b.Kind()].Name() // byte is uint8, rune is int32
}

// tagKey names a static type for its tag, injectively (C7-4): a basic type
// by its name, a struct by structTag of its Viper key, *T as "*" and T's key,
// and any other type by "=" and its full identity, package paths included.
func (t *translator) tagKey(ty types.Type) string {
	switch x := types.Unalias(ty).(type) {
	case *types.Pointer:
		if k := t.tagKey(x.Elem()); k != "" {
			return "*" + k
		}
		return ""
	case *types.Basic:
		return basicName(x)
	case *types.Named:
		if k := t.structKeyOf(x); k != "" {
			return structTag(k)
		}
		if x.Obj().Pkg() == nil {
			return x.Obj().Name() // error, tagged as basicTags says
		}
	case *types.Struct:
		// the key its box carries: an unnamed struct by Gno's identity
		if k := t.structKeyOf(x); k != "" {
			return structTag(k)
		}
	case nil:
		return ""
	}
	return "=" + identityTypeString(ty)
}

// structTag is the tag key of the struct whose Viper key is key: apart from
// every basic name and every other type's identity.
func structTag(key string) string { return "struct " + key }

// namedKey spells a named non-struct type: bare when it is this package's
// (or address), else qualified by its package path.
func (t *translator) namedKey(n *types.Named) string {
	obj := n.Obj()
	if obj == nil {
		return ""
	}
	pkg := obj.Pkg()
	if pkg == nil || pkg.Path() == gnoBuiltinsPkg || t.isLocalPkg(pkg) {
		return obj.Name()
	}
	return escPath(pkg.Path()) + "__" + obj.Name()
}

// tagFor names the tag of a type expression.
func (t *translator) tagFor(typ gnolang.Expr) int {
	if ty := t.ti.at(typ.GetSpan()); ty != nil {
		if k := t.tagKey(ty); k != "" {
			return t.tagOf(k)
		}
	}
	// No recorded type: the spelling, pointers kept apart from values.
	name := gnoTypeString(typ)
	ptr := strings.HasPrefix(name, "*")
	name = strings.ReplaceAll(dblUnderscore(strings.TrimPrefix(name, "*")), ".", "_")
	if name == "" {
		return 0
	}
	if ptr {
		name = "*" + name
	}
	return t.tagOf(name)
}

// isEmptyStruct reports whether a type is struct{} -- the value Gno stores
// in a tree that is being used as a set.
func isEmptyStruct(typ types.Type) bool {
	st, ok := nonNil(typ).Underlying().(*types.Struct)
	return ok && st.NumFields() == 0
}

// mangleType turns a type's printed form into something that can key a
// table, so two spellings of one anonymous interface agree.
func mangleType(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	return b.String()
}

// nilBoxName spells a type's identity string as a Viper name, injectively:
// `_` becomes `__`, `*` becomes `_p`, any other byte `_X` plus hex, so no two
// types that differ can share the one declaration. mangleType is not injective.
func nilBoxName(s string) string {
	var b strings.Builder
	b.WriteString("nilBox_")
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
			b.WriteByte(c)
		case c == '_':
			b.WriteString("__")
		case c == '*':
			b.WriteString("_p")
		default:
			fmt.Fprintf(&b, "_X%02X", c)
		}
	}
	return b.String()
}

func (s sliceLike) Elem() types.Type { return s.elem }

// elemTypeOf is the element type of a slice OR an array. A sliced array
// field is encoded as a slice, so the two answer the same question here.
func elemTypeOf(typ types.Type) types.Type {
	switch t := nonNil(typ).(type) {
	case *types.Slice:
		return t.Elem()
	case *types.Array:
		return t.Elem()
	}
	return nil
}

// hasHeapArray reports whether a struct has a field the package slices,
// which puts that field on the heap and takes the struct's value
// semantics away.
func (t *translator) hasHeapArray(name string) bool {
	if name == "" {
		return false
	}
	for key := range t.heapArray {
		if strings.HasPrefix(key, name+"_") {
			return true
		}
	}
	return false
}

// hasPointerMethods reports whether a named type declares a method with a
// pointer receiver, so that calling it on a value takes the value's address.
func hasPointerMethods(typ types.Type) bool {
	named, ok := types.Unalias(typ).(*types.Named)
	if !ok {
		return false
	}
	for i := 0; i < named.NumMethods(); i++ {
		if sig, ok := named.Method(i).Type().(*types.Signature); ok && sig.Recv() != nil {
			if _, ptr := sig.Recv().Type().(*types.Pointer); ptr {
				return true
			}
		}
	}
	return false
}

// sharedField names a field of a struct that is held by value in Go but as
// its own heap object here (because its type has pointer methods or its
// address is taken), checking nested struct values recursively.
func (t *translator) sharedField(typ types.Type) (field, ftype string) {
	field, ftype, _ = t.sharedFieldRec(typ, map[types.Type]bool{})
	return field, ftype
}

func (t *translator) sharedFieldRec(typ types.Type, seen map[types.Type]bool) (field, ftype string, ptrMethods bool) {
	for {
		arr, ok := nonNil(typ).Underlying().(*types.Array)
		if !ok {
			break
		}
		typ = arr.Elem()
	}
	if typ == nil || seen[typ] {
		return "", "", false
	}
	seen[typ] = true
	st, ok := nonNil(typ).(*types.Struct)
	bare := t.structOwner(typ)
	if !ok || bare == "" {
		return "", "", false
	}
	for i := 0; i < st.NumFields(); i++ {
		f := st.Field(i)
		if t.refStruct[bare+"_"+f.Name()] != "" {
			return f.Name(), types.TypeString(f.Type(), func(p *types.Package) string { return p.Name() }), hasPointerMethods(f.Type())
		}
		if subField, subType, subPtr := t.sharedFieldRec(f.Type(), seen); subType != "" {
			return f.Name() + "." + subField, subType, subPtr
		}
	}
	return "", "", false
}

// refuseShared refuses a value use of a struct holding such a field: a copy
// would share the object, where Go copies it.
func (t *translator) refuseShared(span gnolang.Span, typ types.Type) bool {
	for {
		arr, ok := nonNil(typ).(*types.Array)
		if !ok {
			break
		}
		typ = arr.Elem()
	}
	_, ftype, ptrMethods := t.sharedFieldRec(typ, map[types.Type]bool{})
	if ftype == "" {
		return false
	}
	if ptrMethods {
		t.errorf(span, "%s holds %s by value, and %s has pointer methods, so it cannot be used by value: a copy would share the object Go copies, which is unsupported",
			structNameOfGo(typ), ftype, ftype)
	} else {
		t.errorf(span, "%s holds %s by value as a heap object, so it cannot be used by value: a copy would share the object Go copies, which is unsupported",
			structNameOfGo(typ), ftype)
	}
	return true
}

// zeroObject allocates the zero value of owner's field when that field is a
// struct held as its own object: something takes its address, or its type has
// pointer methods.
func (t *translator) zeroObject(owner, field, indent string) ([]string, string) {
	key := t.refStruct[owner+"_"+field]
	if key == "" {
		return nil, ""
	}
	if isAvlTree(t.structType[key]) && t.assumedLib["avl_NewTree"] {
		obj := t.fresh("Ref")
		lines := []string{
			fmt.Sprintf("%svar %s: Ref", indent, obj),
			fmt.Sprintf("%s%s := avl_NewTree()", indent, obj),
			fmt.Sprintf("%sinhale typeOf(%s) == %d", indent, obj, t.tagOf("*"+structTag(key))),
		}
		lines = append(lines, t.stamp(obj, indent)...)
		return lines, obj
	}
	t.heapFieldsFor(t.heapOwner(key), t.structType[key], noSpan)
	if t.fields[key] == nil {
		return nil, ""
	}
	values := make([]string, len(t.fields[key]))
	for j, g := range t.fields[key] {
		values[j] = t.fieldZero(g)
	}
	obj := t.fresh("Ref")
	lines := append([]string{fmt.Sprintf("%svar %s: Ref", indent, obj)}, t.allocStruct(obj, key, values, indent)...)
	return lines, obj
}

// intWidth names a sized integer type's row in the prelude's range and wrap
// functions ("I64", "U8", ...); "" for an untyped constant or a non-integer.
func intWidth(typ types.Type) string {
	if typ == nil {
		return ""
	}
	b, ok := typ.Underlying().(*types.Basic)
	if !ok {
		return ""
	}
	switch b.Kind() {
	case types.Int, types.Int64:
		return "I64"
	case types.Int32:
		return "I32"
	case types.Int16:
		return "I16"
	case types.Int8:
		return "I8"
	case types.Uint, types.Uint64, types.Uintptr:
		return "U64"
	case types.Uint32:
		return "U32"
	case types.Uint16:
		return "U16"
	case types.Uint8:
		return "U8"
	}
	return ""
}

// intWidths is every row the prelude declares, narrowest first.
var intWidths = []string{"I8", "U8", "I16", "U16", "I32", "U32", "I64", "U64"}

// widthBounds is the range of a row: [lo, hi].
func widthBounds(w string) (lo, hi *big.Int) {
	bits, _ := strconv.Atoi(w[1:])
	one := big.NewInt(1)
	if w[0] == 'U' {
		return big.NewInt(0), new(big.Int).Sub(new(big.Int).Lsh(one, uint(bits)), one)
	}
	h := new(big.Int).Lsh(one, uint(bits-1))
	return new(big.Int).Neg(h), new(big.Int).Sub(h, one)
}

// widthFits reports whether every value of row from is a value of row to.
func widthFits(from, to string) bool {
	flo, fhi := widthBounds(from)
	tlo, thi := widthBounds(to)
	return tlo.Cmp(flo) <= 0 && fhi.Cmp(thi) <= 0
}

// wrapTo is the VM's value of integer arithmetic whose Go type is typ: it
// wraps on overflow, so the model does. typ unsized leaves v alone.
func wrapTo(typ types.Type, v string) string {
	if w := intWidth(typ); w != "" {
		return fmt.Sprintf("wrap%s(%s)", w, v)
	}
	return v
}

// sizedParams is the range of each sized integer parameter and receiver,
// by the name the method declares it under, and of what one reaches without
// a guard: a struct value's fields, and a pointee the method may read.
func (t *translator) sizedParams(fd *gnolang.FuncDecl) []string {
	var out []string
	if fd.IsMethod {
		out = append(out, t.sizedValue(recvName(fd), t.ti.at(fd.Recv.Type.GetSpan()))...)
	}
	for i, p := range fd.Type.Params {
		name := string(p.Name)
		if name == "" || name == "_" {
			name = fmt.Sprintf("a%d", i)
		}
		out = append(out, t.sizedValue(ident(name), t.ti.at(p.Type.GetSpan()))...)
	}
	return out
}

// sizedValue is the range facts of a value v of type typ. Behind a pointer
// each is guarded by holding the location, which is when reading it is defined.
func (t *translator) sizedValue(v string, typ types.Type) []string {
	if typ == nil {
		return nil
	}
	if w := intWidth(typ); w != "" {
		return []string{fmt.Sprintf("in%s(%s)", w, v)}
	}
	if ptr, ok := typ.Underlying().(*types.Pointer); ok {
		if w := intWidth(ptr.Elem()); w != "" {
			loc := v + ".ptr_Int"
			return []string{fmt.Sprintf("perm(%s) > none ==> in%s(%s)", loc, w, loc)}
		}
		owner := t.typeNameOf(ptr.Elem())
		if owner == "" || !t.structs[owner] {
			return nil
		}
		var out []string
		t.eachSizedField(owner, ptr.Elem(), func(f structField, w string) {
			if f.cell == "" {
				loc := fmt.Sprintf("%s.%s_%s", v, owner, f.name)
				out = append(out, fmt.Sprintf("perm(%s) > none ==> in%s(%s)", loc, w, loc))
			}
		})
		if st, ok := nonNilRaw(ptr.Elem()).Underlying().(*types.Struct); ok {
			for _, f := range t.fields[owner] {
				if f.cell != "" || f.viper == "Ref" {
					continue
				}
				for i := 0; i < st.NumFields(); i++ {
					if st.Field(i).Name() == f.name && isStructValue(st.Field(i).Type()) {
						loc := fmt.Sprintf("%s.%s_%s", v, owner, f.name)
						for _, sub := range t.sizedStructValue(loc, st.Field(i).Type(), 1) {
							out = append(out, fmt.Sprintf("perm(%s) > none ==> %s", loc, sub))
						}
					}
				}
			}
		}
		return out
	}
	if isStructValue(typ) {
		return t.sizedStructValue(v, typ, 0)
	}
	return nil
}

// vacTypeFact holds a Go-type sized-integer bound statement emitted into entry
// vacuity probes (vacuity.go) for a parameter, receiver, or package global.
type vacTypeFact struct {
	paramName  string   // identifier name in requires to gate emission ("" = always)
	needFields []string // Viper heap fields that must be declared in vpr
	needAloc   bool     // requires `function aloc(` in vpr
	lines      []string // 2-space indented Viper statements
}

type vacTypeFactSet struct {
	byMethod map[string][]vacTypeFact
	globals  []vacTypeFact
}

// recordVacTypeFacts records Go-type sized-integer bounds (scalars, pointers,
// value structs, slices, arrays, and maps) for method or pure function `name`
// so entry vacuity probes cannot treat sized-int container elements (like
// `[]uint8`) as unbounded Viper Ints.
func (t *translator) recordVacTypeFacts(name string, fd *gnolang.FuncDecl) {
	if fd == nil || t.ti == nil {
		return
	}
	var facts []vacTypeFact
	if fd.IsMethod {
		rn := recvName(fd)
		facts = append(facts, t.vacFactsForValue(rn, rn, t.ti.at(fd.Recv.Type.GetSpan()))...)
	}
	for i, p := range fd.Type.Params {
		pn := string(p.Name)
		if pn == "" || pn == "_" {
			pn = fmt.Sprintf("a%d", i)
		}
		vname := ident(pn)
		facts = append(facts, t.vacFactsForValue(vname, vname, t.ti.at(p.Type.GetSpan()))...)
	}
	if len(facts) == 0 {
		return
	}
	if t.vacFacts == nil {
		t.vacFacts = map[string][]vacTypeFact{}
	}
	t.vacFacts[name] = facts
}

func (t *translator) recordGhostVacTypeFacts(name, params string, ptypes []types.Type) {
	if name == "" || len(ptypes) == 0 {
		return
	}
	pDeclList := splitViperList(params)
	if len(pDeclList) != len(ptypes) {
		return
	}
	var facts []vacTypeFact
	for i, pd := range pDeclList {
		if vn, _, ok := strings.Cut(pd, ":"); ok {
			vn = strings.TrimSpace(vn)
			if vn != "" && ptypes[i] != nil {
				facts = append(facts, t.vacFactsForValue(vn, vn, ptypes[i])...)
			}
		}
	}
	if len(facts) == 0 {
		return
	}
	if t.vacFacts == nil {
		t.vacFacts = map[string][]vacTypeFact{}
	}
	t.vacFacts[name] = facts
}

// vacTypeFacts builds the complete per-method and package-global sized-integer
// bound table for vacuityProbeWithFacts.
func (t *translator) vacTypeFacts() *vacTypeFactSet {
	if t == nil {
		return nil
	}
	set := &vacTypeFactSet{
		byMethod: t.vacFacts,
	}
	if t.ti != nil && t.ti.pkg != nil {
		scope := t.ti.pkg.Scope()
		for _, gname := range scope.Names() {
			v, ok := scope.Lookup(gname).(*types.Var)
			if !ok {
				continue
			}
			var expr string
			var needField string
			gtyp := v.Type()
			gfName := globalField(gname)
			if gv, ok := t.globals[gname]; ok {
				if t.globalCell[gname] != "" {
					continue
				}
				needField = gfName
				expr = "globals()." + gfName
				gtyp = heldAs(gtyp, gv)
			} else if t.extern[gfName] != "" {
				expr = gfName + "()"
			} else {
				continue
			}
			if needField != "" {
				vt := t.vacExistingViperOf(gtyp)
				if vt != "" && intWidth(gtyp) == "" {
					const ph = "__vp_g_ph__"
					gf := t.vacFactsForValue(gfName, ph, gtyp)
					for _, f := range gf {
						t.vacSeq++
						gVar := fmt.Sprintf("vp_g_%d", t.vacSeq)
						var wrapped []string
						wrapped = append(wrapped, fmt.Sprintf("  if (perm(%s) > none) {", expr))
						wrapped = append(wrapped, fmt.Sprintf("    var %s: %s", gVar, vt))
						wrapped = append(wrapped, fmt.Sprintf("    %s := %s", gVar, expr))
						for _, l := range f.lines {
							wrapped = append(wrapped, "  "+strings.ReplaceAll(l, ph, gVar))
						}
						wrapped = append(wrapped, "  }")
						f.lines = wrapped
						f.needFields = append([]string{needField}, f.needFields...)
						set.globals = append(set.globals, f)
					}
					continue
				}
			}
			gf := t.vacFactsForValue(gfName, expr, gtyp)
			for _, f := range gf {
				if needField != "" {
					// Guard heap-stored global reads by perm(globals().glob_g) > none.
					var wrapped []string
					wrapped = append(wrapped, fmt.Sprintf("  if (perm(%s) > none) {", expr))
					for _, l := range f.lines {
						wrapped = append(wrapped, "  "+l)
					}
					wrapped = append(wrapped, "  }")
					f.lines = wrapped
					f.needFields = append([]string{needField}, f.needFields...)
				}
				set.globals = append(set.globals, f)
			}
		}
	}
	if len(set.byMethod) == 0 && len(set.globals) == 0 {
		return nil
	}
	return set
}

func (t *translator) vacFactsForValue(matchName, v string, typ types.Type) []vacTypeFact {
	return t.vacFactsForValueRec(matchName, v, typ, map[string]int{}, 0)
}

func indentVacLines(lines []string, prefix string) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = prefix + l
	}
	return out
}

func replaceIndentVacLines(lines []string, oldVar, newVar, prefix string) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = prefix + strings.ReplaceAll(l, oldVar, newVar)
	}
	return out
}

// vacExistingADT returns the already-declared Viper ADT name for struct value
// typ without triggering any side-effecting ADT/extern emission.
func (t *translator) vacExistingADT(typ types.Type) string {
	if typ == nil || !isStructValue(typ) {
		return ""
	}
	owner := t.ownerOfType(typ, adtName(""))
	if owner == "" {
		return ""
	}
	name := adtName(owner)
	if t.adts[owner] != "" || t.declared[name] || strings.Contains(t.extern[name], "adt "+name) {
		return name
	}
	return ""
}

// vacExistingViperOf returns the Viper type string for typ without triggering
// any side-effecting ADT, field, or extern declaration.
func (t *translator) vacExistingViperOf(typ types.Type) string {
	if typ == nil {
		return ""
	}
	raw := nonNilRaw(typ)
	switch u := raw.Underlying().(type) {
	case *types.Basic:
		info := u.Info()
		switch {
		case info&types.IsInteger != 0:
			return "Int"
		case info&types.IsBoolean != 0:
			return "Bool"
		case info&types.IsString != 0:
			return "Seq[Int]"
		case info&types.IsFloat != 0:
			return "Flt"
		}
		return ""
	case *types.Pointer, *types.Slice, *types.Map, *types.Signature, *types.Interface:
		return "Ref"
	case *types.Array:
		ev := t.vacExistingViperOf(u.Elem())
		if ev == "" {
			return ""
		}
		return "Seq[" + ev + "]"
	case *types.Struct:
		return t.vacExistingADT(raw)
	}
	return ""
}

func (t *translator) vacFactsForValueRec(matchName, v string, typ types.Type, seen map[string]int, depth int) []vacTypeFact {
	if typ == nil || depth > 4 {
		return nil
	}
	raw := nonNilRaw(typ)
	if w := intWidth(raw); w != "" {
		return []vacTypeFact{{
			paramName: matchName,
			lines:     []string{fmt.Sprintf("  inhale in%s(%s)", w, v)},
		}}
	}
	switch u := raw.Underlying().(type) {
	case *types.Pointer:
		if w := intWidth(u.Elem()); w != "" {
			loc := v + ".ptr_Int"
			return []vacTypeFact{{
				paramName:  matchName,
				needFields: []string{"ptr_Int"},
				lines:      []string{fmt.Sprintf("  if (%s != null && perm(%s) > none) { inhale in%s(%s) }", v, loc, w, loc)},
			}}
		}
		if _, isPtr := nonNilRaw(u.Elem()).Underlying().(*types.Pointer); isPtr {
			loc := v + ".ptr_Ref"
			const ph = "__vp_r_ptr__"
			subs := t.vacFactsForValueRec(matchName, ph, u.Elem(), seen, depth+1)
			var out []vacTypeFact
			for _, sf := range subs {
				t.vacSeq++
				rVar := fmt.Sprintf("vp_r_%d", t.vacSeq)
				lines := []string{
					fmt.Sprintf("  if (%s != null && perm(%s) > none) {", v, loc),
					fmt.Sprintf("    var %s: Ref", rVar),
					fmt.Sprintf("    %s := %s", rVar, loc),
				}
				lines = append(lines, replaceIndentVacLines(sf.lines, ph, rVar, "  ")...)
				lines = append(lines, "  }")
				nf := append([]string{"ptr_Ref"}, sf.needFields...)
				out = append(out, vacTypeFact{paramName: matchName, needFields: nf, needAloc: sf.needAloc, lines: lines})
			}
			return out
		}
		if isSliceType(u.Elem()) || isMapType(u.Elem()) {
			loc := v + ".ptr_Ref"
			const ph = "__vp_r_cont__"
			subs := t.vacFactsForValueRec(matchName, ph, u.Elem(), seen, depth+1)
			var out []vacTypeFact
			for _, sf := range subs {
				t.vacSeq++
				rVar := fmt.Sprintf("vp_r_%d", t.vacSeq)
				lines := []string{
					fmt.Sprintf("  if (%s != null && perm(%s) > none) {", v, loc),
					fmt.Sprintf("    var %s: Ref", rVar),
					fmt.Sprintf("    %s := %s", rVar, loc),
				}
				lines = append(lines, replaceIndentVacLines(sf.lines, ph, rVar, "  ")...)
				lines = append(lines, "  }")
				nf := append([]string{"ptr_Ref"}, sf.needFields...)
				out = append(out, vacTypeFact{paramName: matchName, needFields: nf, needAloc: sf.needAloc, lines: lines})
			}
			return out
		}
		owner := t.typeNameOf(u.Elem())
		if owner == "" || !t.structs[owner] || seen[owner] >= 2 {
			return nil
		}
		seen[owner]++
		defer func() { seen[owner]-- }()
		var out []vacTypeFact
		t.eachSizedField(owner, u.Elem(), func(f structField, w string) {
			if f.cell == "" {
				fn := owner + "_" + f.name
				loc := fmt.Sprintf("%s.%s", v, fn)
				out = append(out, vacTypeFact{
					paramName:  matchName,
					needFields: []string{fn},
					lines:      []string{fmt.Sprintf("  if (%s != null && perm(%s) > none) { inhale in%s(%s) }", v, loc, w, loc)},
				})
			}
		})
		if st, ok := nonNilRaw(u.Elem()).Underlying().(*types.Struct); ok {
			for _, f := range t.fields[owner] {
				if f.cell != "" {
					continue
				}
				var ft types.Type
				for i := 0; i < st.NumFields(); i++ {
					if st.Field(i).Name() == f.name {
						ft = st.Field(i).Type()
						break
					}
				}
				if ft == nil || intWidth(ft) != "" {
					continue
				}
				fn := owner + "_" + f.name
				loc := fmt.Sprintf("%s.%s", v, fn)
				if isStructValue(ft) && f.viper != "Ref" {
					for _, sub := range t.sizedStructValue(loc, ft, 1) {
						out = append(out, vacTypeFact{
							paramName:  matchName,
							needFields: []string{fn},
							lines:      []string{fmt.Sprintf("  if (%s != null && perm(%s) > none) { inhale %s }", v, loc, sub)},
						})
					}
					// Also recurse into reference/container fields inside a value-struct field.
					if vst, ok := nonNilRaw(ft).Underlying().(*types.Struct); ok {
						vOwner := t.ownerOfType(ft, adtName(""))
						if vOwner != "" {
							for _, vf := range t.fields[vOwner] {
								var vft types.Type
								for j := 0; j < vst.NumFields(); j++ {
									if vst.Field(j).Name() == vf.name {
										vft = vst.Field(j).Type()
										break
									}
								}
								if vft == nil || intWidth(vft) != "" || isStructValue(vft) || vf.viper == "" {
									continue
								}
								const ph = "__vp_r_vf__"
								vloc := fmt.Sprintf("%s.%s", loc, destructor(vOwner, vf.name))
								for _, sf := range t.vacFactsForValueRec(matchName, ph, heldAs(vft, vf.viper), seen, depth+1) {
									t.vacSeq++
									rVar := fmt.Sprintf("vp_r_%d", t.vacSeq)
									lines := []string{
										fmt.Sprintf("  if (%s != null && perm(%s) > none) {", v, loc),
										fmt.Sprintf("    var %s: %s", rVar, vf.viper),
										fmt.Sprintf("    %s := %s", rVar, vloc),
									}
									lines = append(lines, replaceIndentVacLines(sf.lines, ph, rVar, "  ")...)
									lines = append(lines, "  }")
									nf := append([]string{fn}, sf.needFields...)
									out = append(out, vacTypeFact{paramName: matchName, needFields: nf, needAloc: sf.needAloc, lines: lines})
								}
							}
						}
					}
					continue
				}
				// Recurse into nested pointer, slice, map, and array fields on `*Struct`.
				if f.viper == "" {
					continue
				}
				const ph = "__vp_r_fld__"
				for _, sf := range t.vacFactsForValueRec(matchName, ph, heldAs(ft, f.viper), seen, depth+1) {
					t.vacSeq++
					rVar := fmt.Sprintf("vp_r_%d", t.vacSeq)
					lines := []string{
						fmt.Sprintf("  if (%s != null && perm(%s) > none) {", v, loc),
						fmt.Sprintf("    var %s: %s", rVar, f.viper),
						fmt.Sprintf("    %s := %s", rVar, loc),
					}
					lines = append(lines, replaceIndentVacLines(sf.lines, ph, rVar, "  ")...)
					lines = append(lines, "  }")
					nf := append([]string{fn}, sf.needFields...)
					out = append(out, vacTypeFact{paramName: matchName, needFields: nf, needAloc: sf.needAloc, lines: lines})
				}
			}
		}
		return out
	case *types.Slice:
		elem := u.Elem()
		if w := intWidth(elem); w != "" {
			t.vacSeq++
			id := t.vacSeq
			arrVar := fmt.Sprintf("vp_arr_%d", id)
			idxVar := fmt.Sprintf("vp_i_%d", id)
			return []vacTypeFact{{
				paramName:  matchName,
				needFields: []string{"slice_arr", "elem_Int"},
				needAloc:   true,
				lines: []string{
					fmt.Sprintf("  if (%s != null && perm(%s.slice_arr) > none) {", v, v),
					fmt.Sprintf("    var %s: Ref", arrVar),
					fmt.Sprintf("    %s := %s.slice_arr", arrVar, v),
					fmt.Sprintf("    inhale forall %s: Int :: { aloc(%s, %s) } perm(aloc(%s, %s).elem_Int) > none ==> in%s(aloc(%s, %s).elem_Int)",
						idxVar, arrVar, idxVar, arrVar, idxVar, w, arrVar, idxVar),
					"  }",
				},
			}}
		}
		if isStructValue(elem) {
			adt := t.vacExistingADT(elem)
			if adt != "" {
				ef := "elem_" + adt
				t.vacSeq++
				id := t.vacSeq
				arrVar := fmt.Sprintf("vp_arr_%d", id)
				idxVar := fmt.Sprintf("vp_i_%d", id)
				subs := t.sizedStructValue(fmt.Sprintf("aloc(%s, %s).%s", arrVar, idxVar, ef), elem, 0)
				if len(subs) > 0 {
					return []vacTypeFact{{
						paramName:  matchName,
						needFields: []string{"slice_arr", ef},
						needAloc:   true,
						lines: []string{
							fmt.Sprintf("  if (%s != null && perm(%s.slice_arr) > none) {", v, v),
							fmt.Sprintf("    var %s: Ref", arrVar),
							fmt.Sprintf("    %s := %s.slice_arr", arrVar, v),
							fmt.Sprintf("    inhale forall %s: Int :: { aloc(%s, %s) } perm(aloc(%s, %s).%s) > none ==> (%s)",
								idxVar, arrVar, idxVar, arrVar, idxVar, ef, strings.Join(subs, " && ")),
							"  }",
						},
					}}
				}
			}
		}
		if pr, ok := nonNilRaw(elem).Underlying().(*types.Pointer); ok {
			if w := intWidth(pr.Elem()); w != "" {
				t.vacSeq++
				id := t.vacSeq
				arrVar := fmt.Sprintf("vp_arr_%d", id)
				idxVar := fmt.Sprintf("vp_i_%d", id)
				cell := fmt.Sprintf("aloc(%s, %s).elem_Ref", arrVar, idxVar)
				return []vacTypeFact{{
					paramName:  matchName,
					needFields: []string{"slice_arr", "elem_Ref", "ptr_Int"},
					needAloc:   true,
					lines: []string{
						fmt.Sprintf("  if (%s != null && perm(%s.slice_arr) > none) {", v, v),
						fmt.Sprintf("    var %s: Ref", arrVar),
						fmt.Sprintf("    %s := %s.slice_arr", arrVar, v),
						fmt.Sprintf("    inhale forall %s: Int :: { aloc(%s, %s) } perm(%s) > none && %s != null && perm(%s.ptr_Int) > none ==> in%s(%s.ptr_Int)",
							idxVar, arrVar, idxVar, cell, cell, cell, w, cell),
						"  }",
					},
				}}
			}
			if owner := t.typeNameOf(pr.Elem()); owner != "" && t.structs[owner] {
				var out []vacTypeFact
				t.eachSizedField(owner, pr.Elem(), func(f structField, w string) {
					if f.cell != "" {
						return
					}
					fn := owner + "_" + f.name
					t.vacSeq++
					id := t.vacSeq
					arrVar := fmt.Sprintf("vp_arr_%d", id)
					idxVar := fmt.Sprintf("vp_i_%d", id)
					cell := fmt.Sprintf("aloc(%s, %s).elem_Ref", arrVar, idxVar)
					out = append(out, vacTypeFact{
						paramName:  matchName,
						needFields: []string{"slice_arr", "elem_Ref", fn},
						needAloc:   true,
						lines: []string{
							fmt.Sprintf("  if (%s != null && perm(%s.slice_arr) > none) {", v, v),
							fmt.Sprintf("    var %s: Ref", arrVar),
							fmt.Sprintf("    %s := %s.slice_arr", arrVar, v),
							fmt.Sprintf("    inhale forall %s: Int :: { aloc(%s, %s) } perm(%s) > none && %s != null && perm(%s.%s) > none ==> in%s(%s.%s)",
								idxVar, arrVar, idxVar, cell, cell, cell, fn, w, cell, fn),
							"  }",
						},
					})
				})
				if len(out) > 0 {
					return out
				}
			}
		}
	case *types.Array:
		vt := t.vacExistingViperOf(raw)
		elem := u.Elem()
		if vt == "Seq[Int]" {
			if w := intWidth(elem); w != "" {
				t.vacSeq++
				idxVar := fmt.Sprintf("vp_i_%d", t.vacSeq)
				return []vacTypeFact{{
					paramName: matchName,
					lines: []string{
						fmt.Sprintf("  inhale forall %s: Int :: { %s[%s] } 0 <= %s && %s < |%s| ==> in%s(%s[%s])",
							idxVar, v, idxVar, idxVar, idxVar, v, w, v, idxVar),
					},
				}}
			}
		} else if strings.HasPrefix(vt, "Seq[") && isStructValue(elem) {
			t.vacSeq++
			idxVar := fmt.Sprintf("vp_i_%d", t.vacSeq)
			subs := t.sizedStructValue(fmt.Sprintf("%s[%s]", v, idxVar), elem, 0)
			if len(subs) > 0 {
				return []vacTypeFact{{
					paramName: matchName,
					lines: []string{
						fmt.Sprintf("  inhale forall %s: Int :: { %s[%s] } 0 <= %s && %s < |%s| ==> (%s)",
							idxVar, v, idxVar, idxVar, idxVar, v, strings.Join(subs, " && ")),
					},
				}}
			}
		} else if vt == "Seq[Ref]" {
			if pr, ok := nonNilRaw(elem).Underlying().(*types.Pointer); ok {
				if w := intWidth(pr.Elem()); w != "" {
					t.vacSeq++
					idxVar := fmt.Sprintf("vp_i_%d", t.vacSeq)
					cell := fmt.Sprintf("%s[%s]", v, idxVar)
					return []vacTypeFact{{
						paramName:  matchName,
						needFields: []string{"ptr_Int"},
						lines: []string{
							fmt.Sprintf("  inhale forall %s: Int :: { %s } 0 <= %s && %s < |%s| && %s != null && perm(%s.ptr_Int) > none ==> in%s(%s.ptr_Int)",
								idxVar, cell, idxVar, idxVar, v, cell, cell, w, cell),
						},
					}}
				}
				if owner := t.typeNameOf(pr.Elem()); owner != "" && t.structs[owner] {
					var out []vacTypeFact
					t.eachSizedField(owner, pr.Elem(), func(f structField, w string) {
						if f.cell != "" {
							return
						}
						fn := owner + "_" + f.name
						t.vacSeq++
						idxVar := fmt.Sprintf("vp_i_%d", t.vacSeq)
						cell := fmt.Sprintf("%s[%s]", v, idxVar)
						out = append(out, vacTypeFact{
							paramName:  matchName,
							needFields: []string{fn},
							lines: []string{
								fmt.Sprintf("  inhale forall %s: Int :: { %s } 0 <= %s && %s < |%s| && %s != null && perm(%s.%s) > none ==> in%s(%s.%s)",
									idxVar, cell, idxVar, idxVar, v, cell, cell, fn, w, cell, fn),
							},
						})
					})
					if len(out) > 0 {
						return out
					}
				}
			}
		} else if vt == "Ref" {
			if w := intWidth(elem); w != "" {
				t.vacSeq++
				idxVar := fmt.Sprintf("vp_i_%d", t.vacSeq)
				return []vacTypeFact{{
					paramName:  matchName,
					needFields: []string{"elem_Int"},
					needAloc:   true,
					lines: []string{
						fmt.Sprintf("  if (%s != null) {", v),
						fmt.Sprintf("    inhale forall %s: Int :: { aloc(%s, %s) } perm(aloc(%s, %s).elem_Int) > none ==> in%s(aloc(%s, %s).elem_Int)",
							idxVar, v, idxVar, v, idxVar, w, v, idxVar),
						"  }",
					},
				}}
			}
		}
	case *types.Map:
		kv, vv := t.vacExistingViperOf(u.Key()), t.vacExistingViperOf(u.Elem())
		if kv == "" || vv == "" {
			return nil
		}
		mfield := "map_" + viperTag(kv) + "_" + viperTag(vv)
		var out []vacTypeFact
		if w := intWidth(u.Elem()); w != "" && vv == "Int" {
			t.vacSeq++
			id := t.vacSeq
			mVar := fmt.Sprintf("vp_m_%d", id)
			kVar := fmt.Sprintf("vp_k_%d", id)
			out = append(out, vacTypeFact{
				paramName:  matchName,
				needFields: []string{mfield},
				lines: []string{
					fmt.Sprintf("  if (%s != null && perm(%s.%s) > none) {", v, v, mfield),
					fmt.Sprintf("    var %s: Map[%s, %s]", mVar, kv, vv),
					fmt.Sprintf("    %s := %s.%s", mVar, v, mfield),
					fmt.Sprintf("    inhale forall %s: %s :: { %s[%s] } (%s in domain(%s)) ==> in%s(%s[%s])",
						kVar, kv, mVar, kVar, kVar, mVar, w, mVar, kVar),
					"  }",
				},
			})
		} else if pr, ok := nonNilRaw(u.Elem()).Underlying().(*types.Pointer); ok && vv == "Ref" {
			if w := intWidth(pr.Elem()); w != "" {
				t.vacSeq++
				id := t.vacSeq
				mVar := fmt.Sprintf("vp_m_%d", id)
				kVar := fmt.Sprintf("vp_k_%d", id)
				valExpr := fmt.Sprintf("%s[%s]", mVar, kVar)
				out = append(out, vacTypeFact{
					paramName:  matchName,
					needFields: []string{mfield, "ptr_Int"},
					lines: []string{
						fmt.Sprintf("  if (%s != null && perm(%s.%s) > none) {", v, v, mfield),
						fmt.Sprintf("    var %s: Map[%s, %s]", mVar, kv, vv),
						fmt.Sprintf("    %s := %s.%s", mVar, v, mfield),
						fmt.Sprintf("    inhale forall %s: %s :: { %s } (%s in domain(%s)) && %s != null && perm(%s.ptr_Int) > none ==> in%s(%s.ptr_Int)",
							kVar, kv, valExpr, kVar, mVar, valExpr, valExpr, w, valExpr),
						"  }",
					},
				})
			} else if owner := t.typeNameOf(pr.Elem()); owner != "" && t.structs[owner] {
				t.eachSizedField(owner, pr.Elem(), func(f structField, w string) {
					if f.cell != "" {
						return
					}
					fn := owner + "_" + f.name
					t.vacSeq++
					id := t.vacSeq
					mVar := fmt.Sprintf("vp_m_%d", id)
					kVar := fmt.Sprintf("vp_k_%d", id)
					valExpr := fmt.Sprintf("%s[%s]", mVar, kVar)
					out = append(out, vacTypeFact{
						paramName:  matchName,
						needFields: []string{mfield, fn},
						lines: []string{
							fmt.Sprintf("  if (%s != null && perm(%s.%s) > none) {", v, v, mfield),
							fmt.Sprintf("    var %s: Map[%s, %s]", mVar, kv, vv),
							fmt.Sprintf("    %s := %s.%s", mVar, v, mfield),
							fmt.Sprintf("    inhale forall %s: %s :: { %s } (%s in domain(%s)) && %s != null && perm(%s.%s) > none ==> in%s(%s.%s)",
								kVar, kv, valExpr, kVar, mVar, valExpr, valExpr, fn, w, valExpr, fn),
							"  }",
						},
					})
				})
			}
		}
		if w := intWidth(u.Key()); w != "" && kv == "Int" {
			t.vacSeq++
			id := t.vacSeq
			mVar := fmt.Sprintf("vp_m_%d", id)
			kVar := fmt.Sprintf("vp_k_%d", id)
			out = append(out, vacTypeFact{
				paramName:  matchName,
				needFields: []string{mfield},
				lines: []string{
					fmt.Sprintf("  if (%s != null && perm(%s.%s) > none) {", v, v, mfield),
					fmt.Sprintf("    var %s: Map[%s, %s]", mVar, kv, vv),
					fmt.Sprintf("    %s := %s.%s", mVar, v, mfield),
					fmt.Sprintf("    inhale forall %s: Int :: { %s in domain(%s) } (%s in domain(%s)) ==> in%s(%s)",
						kVar, kVar, mVar, kVar, mVar, w, kVar),
					"  }",
				},
			})
		}
		return out
	}
	if isStructValue(raw) {
		var out []vacTypeFact
		if subs := t.sizedStructValue(v, raw, 0); len(subs) > 0 {
			lines := make([]string, len(subs))
			for i, s := range subs {
				lines[i] = "  inhale " + s
			}
			out = append(out, vacTypeFact{paramName: matchName, lines: lines})
		}
		if st, ok := raw.Underlying().(*types.Struct); ok {
			vOwner := t.ownerOfType(raw, adtName(""))
			if vOwner != "" {
				for _, vf := range t.fields[vOwner] {
					var vft types.Type
					for j := 0; j < st.NumFields(); j++ {
						if st.Field(j).Name() == vf.name {
							vft = st.Field(j).Type()
							break
						}
					}
					if vft == nil || intWidth(vft) != "" || isStructValue(vft) || vf.viper == "" {
						continue
					}
					const ph = "__vp_r_vs__"
					vloc := fmt.Sprintf("%s.%s", v, destructor(vOwner, vf.name))
					for _, sf := range t.vacFactsForValueRec(matchName, ph, heldAs(vft, vf.viper), seen, depth+1) {
						t.vacSeq++
						rVar := fmt.Sprintf("vp_r_%d", t.vacSeq)
						lines := []string{
							fmt.Sprintf("  var %s: %s", rVar, vf.viper),
							fmt.Sprintf("  %s := %s", rVar, vloc),
						}
						lines = append(lines, replaceIndentVacLines(sf.lines, ph, rVar, "")...)
						out = append(out, vacTypeFact{paramName: matchName, needFields: sf.needFields, needAloc: sf.needAloc, lines: lines})
					}
				}
			}
		}
		return out
	}
	return nil
}

// heldAs is the type a field's facts must be read at: a struct value whose
// address is taken is held as an object, and an array the package slices
// as a slice header (field viper "Ref"), not as the value Go declares.
func heldAs(ft types.Type, viper string) types.Type {
	if viper != "Ref" {
		return ft
	}
	if isStructValue(ft) {
		return types.NewPointer(ft)
	}
	if a, ok := nonNilRaw(ft).Underlying().(*types.Array); ok {
		return types.NewSlice(a.Elem())
	}
	return ft
}

// sizedStructValue recursively collects in<W>(...) range facts for every sized
// integer field inside a value struct and any nested value-struct fields.
func (t *translator) sizedStructValue(v string, typ types.Type, depth int) []string {
	if typ == nil || depth > 6 || !isStructValue(typ) {
		return nil
	}
	owner := t.ownerOfType(typ, adtName(""))
	st, ok := nonNilRaw(typ).Underlying().(*types.Struct)
	if owner == "" || !ok {
		return nil
	}
	var out []string
	for _, f := range t.fields[owner] {
		for i := 0; i < st.NumFields(); i++ {
			if st.Field(i).Name() != f.name {
				continue
			}
			ft := st.Field(i).Type()
			sub := fmt.Sprintf("%s.%s", v, destructor(owner, f.name))
			if f.viper == "Int" {
				if w := intWidth(ft); w != "" {
					out = append(out, fmt.Sprintf("in%s(%s)", w, sub))
				}
			} else if f.viper != "Ref" && isStructValue(ft) {
				out = append(out, t.sizedStructValue(sub, ft, depth+1)...)
			}
		}
	}
	return out
}

// eachSizedField calls fn on each declared field of owner whose type is sized.
func (t *translator) eachSizedField(owner string, typ types.Type, fn func(structField, string)) {
	st, ok := typ.Underlying().(*types.Struct)
	if owner == "" || !ok {
		return
	}
	for _, f := range t.fields[owner] {
		for i := 0; i < st.NumFields(); i++ {
			if st.Field(i).Name() == f.name && f.viper == "Int" {
				if w := intWidth(st.Field(i).Type()); w != "" {
					fn(f, w)
				}
			}
		}
	}
}

// fieldZero is a field's Go zero value: an array field held as a sequence
// is N zeroes of its element, struct{} is unitValue(), and nested ADTs build
// recursively.
func (t *translator) fieldZero(f structField) string {
	if f.goTyp != nil {
		if t.isUnitStruct(f.goTyp) {
			return t.unitValue()
		}
		if strings.HasPrefix(f.viper, "Seq[") {
			if arr, ok := f.goTyp.Underlying().(*types.Array); ok {
				return t.arrayZero(arr, f.viper)
			}
		}
	}
	return t.zeroFor(f.viper)
}

// arrayZero is [N]T{} in the sequence sort seq: N zeroes of its element
// sort (null for a Ref element, unitValue() for struct{}), through arrayConst
// past longArray.
func (t *translator) arrayZero(arr *types.Array, seq string) string {
	elem, ok := strings.CutPrefix(seq, "Seq[")
	if !ok || !strings.HasSuffix(elem, "]") {
		return ""
	}
	elem = strings.TrimSuffix(elem, "]")
	var zero string
	if t.isUnitStruct(arr.Elem()) {
		zero = t.unitValue()
	} else if inner, ok := arr.Elem().Underlying().(*types.Array); ok && strings.HasPrefix(elem, "Seq[") {
		zero = t.arrayZero(inner, elem)
	} else {
		zero = t.zeroFor(elem)
	}
	if zero == "" {
		return ""
	}
	if arr.Len() < 0 || arr.Len() > maxLitArrayLen {
		t.errorf(gnolang.Span{}, "array of length %d is unsupported (max %d)", arr.Len(), maxLitArrayLen)
		return ""
	}
	n := int(arr.Len())
	if n == 0 {
		return seq + "()"
	}
	values := make([]string, n)
	for i := range values {
		values[i] = zero
	}
	if n > longArray {
		return t.arrayConst(gnolang.Span{}, values, zero, elem)
	}
	return fmt.Sprintf("Seq(%s)", strings.Join(values, ", "))
}
