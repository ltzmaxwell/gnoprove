package main

import (
	"fmt"
	"github.com/gnolang/gno/gnovm/pkg/gnolang"
	"go/types"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// stubFor declares a function the file calls but does not declare -- one from
// a sibling file of the same package, or from an import. The stub has no
// body and no contract, so it constrains nothing: that is the honest reading
// of an external whose specification we have not been given.
func (t *translator) stubFor(fn gnolang.Expr, name string, argc int, spread, inert bool) {
	if _, done := t.extern[name]; done || t.declared[name] {
		return
	}
	obj := t.ti.externFuncAt(fn.GetSpan(), calleeName(fn))
	pkgName := ""
	var sig *types.Signature
	if obj == nil {
		// Calling a package-level variable of another package whose type is
		// a function: the variable holds the function, so the call has the
		// value's signature and nothing declares it. Declare the stub here
		// rather than emit a call to nothing.
		sel, isSel := fn.(*gnolang.SelectorExpr)
		if !isSel || !t.ti.isPackage(sel.X.GetSpan()) {
			return
		}
		if n, ok := sel.X.(*gnolang.NameExpr); ok {
			pkgName = string(n.Name)
		}
		var isFunc bool
		sig, isFunc = nonNil(t.ti.at(fn.GetSpan())).(*types.Signature)
		if !isFunc {
			return
		}
	} else {
		var ok bool
		sig, ok = obj.Type().(*types.Signature)
		if !ok {
			return
		}
	}
	// A shipped clause-less assume for this Go object promises nothing
	// about the heap: the stub keeps that contract, so nothing is
	// forgotten after the call (T250). An explicitly `use`d clause-less
	// variadic assume for a non-realm library whose params and results
	// are all immutable basic values (e.g. md.Link) qualifies by the same
	// argument: no reference crosses the boundary and import cycles forbid
	// touching the caller's package globals.
	noop := t.adoptClauselessAssume(obj)
	if !noop && t.isInertVariadicAssume(obj, sig) {
		noop = true
		if t.assumedNoop == nil {
			t.assumedNoop = map[string]bool{}
		}
		t.assumedNoop[foreignObjKey(obj)] = true
	}
	if !noop && inert {
		noop = true
	}
	if !noop {
		t.noteDynamic(name, sig)
	}
	// A sibling file's function, unseen here, may write any global and run
	// a stored handler: a call to it re-enters (reentrancy.go).
	if obj != nil && obj.Pkg() == t.ti.pkg && !shimFuncs[obj.Name()] {
		t.dynamic[name], t.sibling[name] = true, true
	}

	var params []string
	add := func(typ types.Type) {
		v := t.viperOf(typ)
		if v == "" {
			v = "Ref"
		}
		params = append(params, fmt.Sprintf("a%d: %s", len(params), v))
	}
	if sig.Recv() != nil {
		if m := t.objModelAt(sig.Recv().Type()); m != nil && m.opaque {
			params = append(params, "a0: Ref")
		} else {
			add(sig.Recv().Type())
		}
	}
	for i := 0; i < sig.Params().Len(); i++ {
		add(sig.Params().At(i).Type())
	}
	// A variadic call written f(a, b, c) passes its arguments flat, so each
	// extra one has the slice's ELEMENT type -- declaring them as []T gave
	// chain.Emit a list of Refs where strings were passed. One written
	// f(xs...) passes the slice itself, and then []T is exactly right.
	if sig.Variadic() && !spread && len(params) > 0 {
		last := sig.Params().At(sig.Params().Len() - 1).Type()
		elem := last
		if sl, ok := last.Underlying().(*types.Slice); ok {
			elem = sl.Elem()
		}
		// The declared variadic parameter itself was added as the slice;
		// replace it, then fill out the arity the call site shows.
		params = params[:len(params)-1]
		for len(params) < argc {
			add(elem)
		}
	}
	if len(params) != argc {
		return // an arity we cannot match: leave the backend to say so
	}
	// A stub promises nothing; it never takes the ghost top, even for a
	// non-crossing signature. Only declarations this translation emits with
	// the frame model's own parameter do (callNeedsTop).

	var results []string
	for i := 0; i < sig.Results().Len(); i++ {
		v := t.viperOf(sig.Results().At(i).Type())
		if v == "" {
			v = "Ref"
		}
		results = append(results, fmt.Sprintf("r%d: %s", i, v))
		t.resultTypes[name] = append(t.resultTypes[name], v)
		if i == 0 {
			t.sigs[name] = v
		}
	}
	t.results[name] = sig.Results().Len()
	decl := fmt.Sprintf("\nmethod %s(%s)", name, strings.Join(params, ", "))
	if len(results) > 0 {
		decl += fmt.Sprintf("\n  returns (%s)", strings.Join(results, ", "))
	}
	if inert && obj != nil && obj.Name() == "Errorf" && len(results) == 1 && t.resultTypes[name][0] == "Ref" {
		decl += "\n  ensures r0 != null"
	}
	if inert && obj != nil {
		if p := t.viperForeignName(obj); p != "" && !slices.Contains(t.premises, p) {
			t.premises = append(t.premises, p)
		}
	}
	// noContract keys on package IDENTITY, not the declared name: a foreign
	// package whose name equals this file's is still contract-less (att_name).
	where := "a sibling file"
	if obj != nil && obj.Pkg() != nil && obj.Pkg() != t.ti.pkg {
		where = "package " + obj.Pkg().Name()
	} else if pkgName != "" {
		where = "package " + pkgName
	}
	t.declared[name] = true
	if where != "a sibling file" && !noop {
		t.noContract[name] = true
	}
	if noop {
		t.extern[name] = fmt.Sprintf("// %s, declared in %s: an assumed clause-less contract, so it changes nothing%s\n", name, where, decl)
	} else {
		t.extern[name] = fmt.Sprintf("// %s, declared in %s: no contract, so it promises nothing%s\n", name, where, decl)
	}
	t.externOrder = append(t.externOrder, name)
}

// clauselessAssumeQualifies: a clause-less `assume func` may be read as
// "changes nothing" only for a package-level function whose every parameter
// is a value type that cannot carry a reference (T250 R2).
func clauselessAssumeQualifies(decl string) bool {
	n := normClause(decl)
	rest, ok := strings.CutPrefix(n, "assume func ")
	if !ok || strings.HasPrefix(rest, "(") {
		return false // not a package-level function
	}
	open := strings.Index(rest, "(")
	if open < 0 {
		return false
	}
	shut := closeParen(rest, open+1)
	if shut <= open+1 {
		return false
	}
	params := strings.TrimSpace(rest[open+1 : shut-1])
	if params == "" {
		return true
	}
	for _, p := range splitTopLevel(params) {
		fields := strings.Fields(p)
		if len(fields) == 0 {
			return false
		}
		typ := fields[len(fields)-1]
		if v, ok := strings.CutPrefix(typ, "..."); ok {
			if v != "string" {
				return false
			}
			continue
		}
		switch typ {
		case "string", "bool", "int", "int8", "int16", "int32", "int64",
			"uint", "uint8", "uint16", "uint32", "uint64",
			"byte", "rune", "float32", "float64", "complex64", "complex128":
		default:
			return false
		}
	}
	return true
}

// clauselessSignatureMatches checks the REAL object's signature against the
// declaration's shape: package-level, string parameters, same result list.
func clauselessSignatureMatches(decl string, sig *types.Signature) bool {
	if sig == nil || sig.Recv() != nil {
		return false
	}
	if sig.Variadic() != declVariadic(decl) {
		return false
	}
	params := sig.Params()
	for i := 0; i < params.Len(); i++ {
		t := params.At(i).Type()
		if sig.Variadic() && i == params.Len()-1 {
			sl, ok := t.(*types.Slice)
			if !ok || !isStringBasic(sl.Elem()) {
				return false
			}
			continue
		}
		if !isStringBasic(t) {
			return false
		}
	}
	want := declResults(decl)
	if want == nil || len(want) != sig.Results().Len() {
		return false
	}
	for i, w := range want {
		if types.TypeString(sig.Results().At(i).Type(), typeQualifier) != w {
			return false
		}
	}
	return true
}

func isStringBasic(t types.Type) bool {
	b, ok := t.(*types.Basic)
	return ok && b.Kind() == types.String
}

// isInertVariadicAssume reports whether obj is an explicitly `use`d
// clause-less variadic assume from a non-realm package whose parameters and
// results are all immutable basic values. Both stubFor and opaque.classifyCall
// share this predicate so the two passes never disagree.
func (t *translator) isInertVariadicAssume(obj *types.Func, sig *types.Signature) bool {
	return obj != nil && obj.Pkg() != nil &&
		!isRealmPath(obj.Pkg().Path()) &&
		t.assumedVariadic[t.viperForeignName(obj)] &&
		clauselessVariadicSigInert(sig)
}

// isInertUfmtCall reports whether call is an explicitly `use`d call to
// ufmt.Sprintf or ufmt.Errorf whose EVERY actual argument at the call site is
// a Go basic value or builtin address (no user-defined types, interfaces,
// pointers, structs, or slices that could carry a custom String()/Error()
// method). Both callTarget and opaque.classifyCall share this predicate.
func (t *translator) isInertUfmtCall(call *gnolang.CallExpr, obj *types.Func) bool {
	if call == nil || call.Varg || obj == nil || obj.Pkg() == nil {
		return false
	}
	p := obj.Pkg().Path()
	if p != "gno.land/p/nt/ufmt/v0" && p != "gno.land/p/demo/ufmt" {
		return false
	}
	if obj.Name() != "Sprintf" && obj.Name() != "Errorf" {
		return false
	}
	if !t.assumedVariadic[t.viperForeignName(obj)] {
		return false
	}
	for _, a := range call.Args {
		typ := t.ti.at(a.GetSpan())
		if typ == nil {
			return false
		}
		typ = types.Unalias(typ)
		switch u := typ.(type) {
		case *types.Basic:
			if u.Kind() == types.Invalid {
				return false
			}
		case *types.Named:
			if u.Obj() == nil || u.Obj().Name() != "address" {
				return false
			}
			if u.Obj().Pkg() != nil && u.Obj().Pkg().Path() != gnoBuiltinsPkg {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// clauselessVariadicSigInert reports whether a package-level variadic
// signature passes and returns only immutable basic values (no pointers,
// slices, maps, interfaces, structs, or function values).
func clauselessVariadicSigInert(sig *types.Signature) bool {
	if sig == nil || sig.Recv() != nil || !sig.Variadic() {
		return false
	}
	params := sig.Params()
	for i := 0; i < params.Len(); i++ {
		pt := params.At(i).Type()
		if i == params.Len()-1 {
			sl, ok := pt.(*types.Slice)
			if !ok {
				return false
			}
			pt = sl.Elem()
		}
		if _, ok := pt.(*types.Basic); !ok {
			return false
		}
	}
	results := sig.Results()
	for i := 0; i < results.Len(); i++ {
		if _, ok := results.At(i).Type().(*types.Basic); !ok {
			return false
		}
	}
	return true
}

func typeQualifier(p *types.Package) string {
	if p == nil {
		return ""
	}
	return p.Name()
}

// declVariadic reports whether a declaration's last parameter is variadic.
func declVariadic(decl string) bool {
	n := normClause(decl)
	open := strings.Index(n, "(")
	if open < 0 {
		return false
	}
	ps := splitTopLevel(strings.TrimSpace(n[open+1 : closeParen(n, open+1)-1]))
	if len(ps) == 0 {
		return false
	}
	f := strings.Fields(ps[len(ps)-1])
	return len(f) > 0 && strings.HasPrefix(f[len(f)-1], "...")
}

// declResults extracts a declaration's result types as written; nil on a
// shape it cannot read, so an unreadable declaration is never adopted.
func declResults(decl string) []string {
	n := normClause(decl)
	open := strings.Index(n, "(")
	if open < 0 {
		return nil
	}
	rest := strings.TrimSpace(n[closeParen(n, open+1):])
	if rest == "" {
		return []string{}
	}
	if strings.HasPrefix(rest, "(") && strings.HasSuffix(rest, ")") {
		rest = rest[1 : len(rest)-1]
	}
	var out []string
	for _, r := range splitTopLevel(rest) {
		f := strings.Fields(r)
		if len(f) == 0 {
			return nil
		}
		out = append(out, f[len(f)-1])
	}
	return out
}

type shippedClauselessEntry struct {
	pkgPath string
	decl    string
}

// shippedClauselessByName indexes qualifying clause-less shipped `assume func`
// declarations by Go function name once, avoiding rescanning embedded speclib
// modules on every foreign call.
var shippedClauselessByName = sync.OnceValue(func() map[string][]shippedClauselessEntry {
	out := map[string][]shippedClauselessEntry{}
	for _, m := range specModules() {
		b, err := shippedSpecs.ReadFile("speclib/" + m + ".spec")
		if err != nil {
			continue
		}
		_, _, body := splitModule(string(b))
		for _, d := range splitGhostDecls(strings.TrimSpace(body)) {
			n := normClause(d)
			if !strings.HasPrefix(n, "assume func ") || strings.Contains(n, "\n") ||
				!clauselessAssumeQualifies(d) {
				continue
			}
			bare, _, ok := strings.Cut(strings.TrimPrefix(n, "assume func "), "(")
			if !ok {
				continue
			}
			dp, df, dotted := strings.Cut(strings.TrimSpace(bare), ".")
			if !dotted || df == "" {
				continue
			}
			out[df] = append(out[df], shippedClauselessEntry{pkgPath: dp, decl: d})
		}
	}
	return out
})

// shippedClauselessFor finds the shipped clause-less declaration for obj,
// resolved through the type checker and bound by package path and Go name.
func (t *translator) shippedClauselessFor(obj *types.Func) (string, bool) {
	if obj == nil || obj.Pkg() == nil || t.ti == nil || t.ti.pkg == nil {
		return "", false
	}
	if sig, ok := obj.Type().(*types.Signature); !ok || sig.Recv() != nil {
		return "", false
	}
	entries := shippedClauselessByName()[obj.Name()]
	if len(entries) == 0 {
		return "", false
	}
	for _, e := range entries {
		var owner *types.Func
		for _, imp := range t.ti.pkg.Imports() {
			// Origin, not spelling: a user package may be named or pathed
			// like a stdlib one, and only the shipped one is the premise.
			if imp.Path() == e.pkgPath && t.ti.stdlibPkg[imp.Path()] {
				owner, _ = imp.Scope().Lookup(obj.Name()).(*types.Func)
			}
		}
		if owner == nil || foreignObjKey(owner) != foreignObjKey(obj) {
			continue
		}
		sig, _ := owner.Type().(*types.Signature)
		if clauselessSignatureMatches(e.decl, sig) {
			return e.decl, true
		}
	}
	return "", false
}

// adoptClauselessAssume binds obj to a shipped clause-less assume that
// qualifies, so a call to it is not opaque and its stub carries that.
func (t *translator) adoptClauselessAssume(obj *types.Func) bool {
	if obj == nil {
		return false
	}
	key := foreignObjKey(obj)
	if t.assumedNoop[key] {
		return true
	}
	decl, ok := t.shippedClauselessFor(obj)
	if !ok {
		return false
	}
	if t.assumedNoop == nil {
		t.assumedNoop = map[string]bool{}
	}
	if t.assumedLib == nil {
		t.assumedLib = map[string]bool{}
	}
	if t.assumedVariadic == nil {
		t.assumedVariadic = map[string]bool{}
	}
	t.assumedNoop[key] = true
	name := t.viperForeignName(obj)
	t.assumedLib[name] = true
	if sig, ok := obj.Type().(*types.Signature); ok && sig.Variadic() {
		t.assumedVariadic[name] = true
	}
	if clauselessOracleRuns(decl) {
		if !slices.Contains(t.oracleChecked, name) {
			t.oracleChecked = append(t.oracleChecked, name)
		}
	} else if !slices.Contains(t.premises, name) {
		t.premises = append(t.premises, name)
	}
	return true
}

// clauselessOracleRuns links a clause-less declaration to an oracle test by
// its exact text: moduleContracts carries only clauses, so oracleRuns cannot.
func clauselessOracleRuns(decl string) bool {
	return oracleClausesCached()[normClause(decl)]
}

// bound names a quantifier's variable. Viper puts it in the method's
// namespace, so it has to be as unique as a temporary.
func (t *translator) bound() string {
	name := t.escapeDerived(fmt.Sprintf("q%d", t.tmp))
	t.tmp++
	return name
}

// havocBound names a bound variable in an opaque-call forget term. kind keeps
// a slice (q), map (k) or nested element (r, m) apart, as the fixed names did;
// its own counter keeps the names fresh without shifting the temporaries.
func (t *translator) havocBound(kind byte) string {
	name := t.escapeDerived(fmt.Sprintf("h%c%d", kind, t.havoc))
	t.havoc++
	return name
}

func (t *translator) fresh(typ string) string {
	name := t.escapeDerived(fmt.Sprintf("tmp%d", t.tmp))
	t.tmp++
	t.types[name] = typ
	return name
}

// freshNamed is fresh with a caller's prefix: same counter, so the name is
// unique in the method it is declared in.
func (t *translator) freshNamed(prefix, typ string) string {
	name := t.escapeDerived(fmt.Sprintf("%s%d", prefix, t.tmp))
	t.tmp++
	t.types[name] = typ
	return name
}

// noteDynamic records a call whose callee is decided at runtime: a method on
// ANY interface (universe `error`, stdlib interfaces like `fmt.Stringer` or
// `io.Reader`, unnamed `interface{...}`, local, or `gno.land/`). A STATIC
// call into another package cannot come back into this one -- Gno forbids
// import cycles, so the callee cannot even name its caller -- but an interface
// value can hold anything, including code that calls straight back in. That is
// the one shape where the model's "the callee holds no permission, so it cannot
// touch this" stops being an argument about reachability.
//
// The builtins shim models `realm` (and `chain/runtime.Realm`) as interfaces
// too; those are sealed VM values, not user code, so they are left out.
func (t *translator) noteDynamic(name string, sig *types.Signature) {
	recv := sig.Recv()
	if recv == nil {
		return
	}
	if _, isIface := recv.Type().Underlying().(*types.Interface); !isIface {
		return
	}
	if isRealmType(recv.Type()) || isRuntimeRealmType(recv.Type()) {
		return
	}
	t.dynamic[name] = true
}

// fnvalueKeyFromViper names the trampoline for one function-value shape:
// the Viper types of its parameters and results, with the same tags the
// stub uses, so a literal and its call agree on which stub forwards it.
func fnvalueKeyFromViper(params, results []string) string {
	tag := func(v string) string {
		return strings.NewReplacer("[", "", "]", "", " ", "").Replace(v)
	}
	key := "fnvalue"
	for _, v := range params {
		key += "_" + tag(v)
	}
	key += "_r"
	for _, v := range results {
		key += "_" + tag(v)
	}
	return key
}

// unknownCall names the stub for calling a function value nothing has
// bound a contract to.
//
// Refusing was the cautious answer and it cost 541 call sites in
// examples/gno.land/r alone. The honest one is already built: a
// function value IS the dynamic case P9 is about. It can hold
// anything, including code that calls back into this package, so the
// stub promises nothing and is marked dynamic -- which makes the
// caller forget whatever an exported function could reach, exactly as
// a call through an interface does.
//
// One stub per shape, because Viper has no polymorphism: the name
// carries the Viper types, so `func(int) bool` and `func(string) bool`
// do not share one.
func (t *translator) viperOrRef(typ types.Type) string {
	v := t.viperOf(typ)
	if v == "" {
		v = "Ref"
	}
	return v
}

func fnvalueTag(v string) string {
	return strings.NewReplacer("[", "", "]", "", " ", "").Replace(v)
}

// fnvalueKey names the function-value trampoline for a signature, so a
// lifted literal and a call site agree on which shape they are (T120).
func (t *translator) fnvalueKey(sig *types.Signature) string {
	if sig == nil || sig.Variadic() {
		return ""
	}
	key := "fnvalue"
	for i := 0; i < sig.Params().Len(); i++ {
		key += "_" + fnvalueTag(t.viperOrRef(sig.Params().At(i).Type()))
	}
	key += "_r"
	for i := 0; i < sig.Results().Len(); i++ {
		key += "_" + fnvalueTag(t.viperOrRef(sig.Results().At(i).Type()))
	}
	return key
}

func (t *translator) unknownCall(sig *types.Signature) (string, bool) {
	if sig == nil || sig.Variadic() {
		return "", false // a variadic value would need a stub per arity
	}
	key := t.fnvalueKey(sig)
	params := []string{envParam + ": Ref"}
	var shapeParams, shapeResults []string
	for i := 0; i < sig.Params().Len(); i++ {
		v := t.viperOrRef(sig.Params().At(i).Type())
		params = append(params, fmt.Sprintf("a%d: %s", i, v))
		shapeParams = append(shapeParams, v)
	}
	var results []string
	var resultTypes []string
	for i := 0; i < sig.Results().Len(); i++ {
		v := t.viperOrRef(sig.Results().At(i).Type())
		results = append(results, fmt.Sprintf("r%d: %s", i, v))
		resultTypes = append(resultTypes, v)
		shapeResults = append(shapeResults, v)
	}
	// A function-value call may run a closure in this frame, so the trampoline
	// carries the ghost top for any non-crossing shape (T120).
	if t.frameMode() && !isCrossingSig(sig) {
		params = append(params, "top: Int")
		t.topParam[key] = true
	}
	key = fnvalueKeyFromViper(shapeParams, shapeResults)
	if t.declared[key] {
		return key, true
	}

	decl := fmt.Sprintf("// a function value with no contract bound to it: it may be\n"+
		"// anything, so it promises nothing and may call back in\nmethod %s(%s)",
		key, strings.Join(params, ", "))
	if len(results) > 0 {
		decl += fmt.Sprintf("\n  returns (%s)", strings.Join(results, ", "))
	}
	// A plain literal's body may read or write package variables: the stub
	// forwards the literal's own terms, guarded by its tag, so a caller holds
	// the globals at the call and gets them back after it (T123).
	for _, c := range t.litGlobalClauses("", key) {
		decl += "\n  " + c
	}
	t.extern[key] = decl + "\n"
	t.externOrder = append(t.externOrder, key)
	t.declared[key] = true
	t.dynamic[key] = true
	t.results[key] = len(results)
	t.resultTypes[key] = resultTypes
	if len(resultTypes) > 0 {
		t.sigs[key] = resultTypes[0]
	}
	return key, true
}

// fnvalueRequires injects, into a function-value trampoline's declaration,
// the captured-realm frame precondition of each literal of its shape. The
// implication is per tag, exactly as ClosureEnv's own body is: only the
// literal that captured the realm owes the frame fact (T120).
func (t *translator) fnvalueRequires(decl string, reqs map[int][]string) string {
	if len(reqs) == 0 {
		return decl
	}
	var tags []int
	for tag := range reqs {
		tags = append(tags, tag)
	}
	sort.Ints(tags)
	var clauses []string
	for _, tag := range tags {
		for _, term := range reqs[tag] {
			clauses = append(clauses, fmt.Sprintf("requires (closureTag(%s) == %d ==> %s == top)", envParam, tag, term))
		}
	}
	lines := strings.Split(decl, "\n")
	for i, line := range lines {
		if !strings.HasPrefix(strings.TrimSpace(line), "method ") {
			continue
		}
		at := i + 1
		if at < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[at]), "returns ") {
			at++ // Viper reads requires only after returns
		}
		out := slices.Clone(lines[:at])
		for _, c := range clauses {
			out = append(out, "  "+c)
		}
		out = append(out, lines[at:]...)
		return strings.Join(out, "\n")
	}
	return decl
}

// checkValueRecv refuses a value-receiver method whose body may write, copy,
// or escape a field the copy shares with the caller's struct (directly, via a
// second shared field, via a nested/promoted struct field, or via a local
// alias of the receiver). The only use of a shared field allowed is a direct
// call of an assumed method that requires a fractional share of its receiver.
func (t *translator) checkValueRecv(fd *gnolang.FuncDecl) {
	recv := string(fd.Recv.Name)
	typ := t.ti.at(fd.Recv.Type.GetSpan())
	if _, isPtr := nonNil(typ).(*types.Pointer); typ == nil || isPtr || recv == "" || recv == "_" {
		return
	}
	field, ftype := t.sharedField(typ)
	if field == "" {
		return
	}
	st, isStruct := nonNil(typ).(*types.Struct)
	bare := t.structOwner(typ)
	refused := false
	refuse := func(span gnolang.Span, ft string) {
		if ft == "" {
			ft = ftype
		}
		refused = true
		t.errorf(span, "%s holds %s by value, and %s has pointer methods, so it cannot be used by value: a copy would share the object Go copies, through a value receiver, which is unsupported",
			structNameOfGo(typ), ft, ft)
	}
	gnolang.Transcribe(&gnolang.BlockStmt{Body: fd.Body}, func(ns []gnolang.Node, ftyp gnolang.TransField, index int,
		n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
		base, ok := n.(*gnolang.NameExpr)
		if stage != gnolang.TRANS_ENTER || refused || !ok || string(base.Name) != recv {
			return n, gnolang.TRANS_CONTINUE
		}
		// Skip struct-literal field keys (`S{b: 1}`) and shadowed locals of another type.
		if len(ns) >= 1 {
			if kv, isKV := ns[len(ns)-1].(*gnolang.KeyValueExpr); isKV && kv.Key == base {
				if len(ns) >= 2 {
					if cl, isCL := ns[len(ns)-2].(*gnolang.CompositeLitExpr); isCL {
						if _, isSt := nonNil(deref(t.ti.at(cl.GetSpan()))).(*types.Struct); isSt {
							return n, gnolang.TRANS_CONTINUE
						}
					}
				}
			}
		}
		if bt := t.ti.at(base.GetSpan()); bt != nil && !types.Identical(nonNil(bt), nonNil(typ)) {
			return n, gnolang.TRANS_CONTINUE
		}
		// Only a direct field selection `recv.F` can avoid copying the shared ref.
		if len(ns) < 1 {
			refuse(base.GetSpan(), ftype)
			return n, gnolang.TRANS_CONTINUE
		}
		sel, isSel := ns[len(ns)-1].(*gnolang.SelectorExpr)
		if !isSel || sel.X != base {
			refuse(base.GetSpan(), ftype)
			return n, gnolang.TRANS_CONTINUE
		}
		if !isStruct {
			refuse(sel.GetSpan(), ftype)
			return n, gnolang.TRANS_CONTINUE
		}
		var sf *types.Var
		for i := 0; i < st.NumFields(); i++ {
			if st.Field(i).Name() == string(sel.Sel) {
				sf = st.Field(i)
				break
			}
		}
		if sf == nil {
			// Promoted field or method call on recv: may touch or alias a shared field.
			refuse(sel.GetSpan(), ftype)
			return n, gnolang.TRANS_CONTINUE
		}
		if t.refStruct[bare+"_"+sf.Name()] != "" {
			if len(ns) >= 3 {
				if sel2, ok := ns[len(ns)-2].(*gnolang.SelectorExpr); ok && sel2.X == sel {
					if call, ok := ns[len(ns)-3].(*gnolang.CallExpr); ok && call.Func == sel2 &&
						t.readShare[t.methodCallee(sel2)] {
						return n, gnolang.TRANS_CONTINUE
					}
				}
			}
			sfType := types.TypeString(sf.Type(), func(p *types.Package) string { return p.Name() })
			refuse(sel.GetSpan(), sfType)
			return n, gnolang.TRANS_CONTINUE
		}
		if subF, subType := t.sharedField(sf.Type()); subF != "" {
			refuse(sel.GetSpan(), subType)
			return n, gnolang.TRANS_CONTINUE
		}
		return n, gnolang.TRANS_CONTINUE
	})
}

// methodCallee is the Viper name a method call x.m resolves to.
func (t *translator) methodCallee(fn *gnolang.SelectorExpr) string {
	recv := t.typeNameOf(t.ti.at(fn.X.GetSpan()))
	if m := t.ti.methodOf(fn.GetSpan(), string(fn.Sel)); m != nil {
		if sig, ok := m.Type().(*types.Signature); ok && sig.Recv() != nil {
			recv = t.typeNameOf(sig.Recv().Type())
		}
	}
	if recv == "" {
		return ""
	}
	return methodName(recv, string(fn.Sel))
}

// fractionalOnly reports whether every acc(...) a contract requires of its
// receiver takes a fraction or wildcard, and at least one does.
func fractionalOnly(clauses, recv string) bool {
	word := regexp.MustCompile(`\b` + regexp.QuoteMeta(recv) + `\b`)
	found := false
	for _, line := range strings.Split(clauses, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "requires") {
			continue
		}
		for rest := line; ; {
			at := strings.Index(rest, "acc(")
			if at < 0 {
				break
			}
			rest = rest[at+3:]
			end := matchParen(rest)
			if end < 0 {
				return false
			}
			args := splitTopLevel(rest[1:end])
			rest = rest[end+1:]
			if !word.MatchString(args[0]) {
				continue
			}
			if len(args) < 2 || !isFraction(strings.TrimSpace(args[len(args)-1])) {
				return false
			}
			found = true
		}
	}
	return found
}

func isFraction(share string) bool {
	if share == "wildcard" {
		return true
	}
	num, den, ok := strings.Cut(share, "/")
	n, err1 := strconv.Atoi(strings.TrimSpace(num))
	d, err2 := strconv.Atoi(strings.TrimSpace(den))
	return ok && err1 == nil && err2 == nil && n > 0 && n < d
}

// ---------- slots ----------

// slotOfSel is the contract of the slot field sel names ("" if it is not
// one), and the field as Owner.f; "" for both if sel is not a field.
func (t *translator) slotOfSel(sel *gnolang.SelectorExpr) (string, string) {
	if t.ti.isPackage(sel.X.GetSpan()) || t.ti.methodOf(sel.GetSpan(), string(sel.Sel)) != nil {
		return "", ""
	}
	owner := t.ti.at(sel.X.GetSpan())
	if path := t.ti.embedPath(sel.GetSpan(), string(sel.Sel)); len(path) > 0 {
		owner = path[len(path)-1].Type()
	}
	name := t.typeNameOf(owner)
	if name == "" {
		return "", ""
	}
	return t.slotFields[name+"_"+string(sel.Sel)], name + "." + string(sel.Sel)
}

// slotGlobal is the contract of the package-level slot n names, or "".
func (t *translator) slotGlobal(n *gnolang.NameExpr) string {
	if t.locals[string(n.Name)] || !t.ti.isGlobal(n.GetSpan()) {
		return ""
	}
	return t.slotGlobals[string(n.Name)]
}

// fnPlace is a function-typed field or package-level variable a reads:
// its slot contract ("" if unmarked), its name, and whether it is one.
func (t *translator) fnPlace(a gnolang.Expr) (string, string, bool) {
	if _, fn := nonNil(t.ti.at(a.GetSpan())).(*types.Signature); !fn {
		return "", "", false
	}
	switch v := a.(type) {
	case *gnolang.SelectorExpr:
		if c, what := t.slotOfSel(v); what != "" {
			return c, "the field " + what, true
		}
	case *gnolang.NameExpr:
		if !t.locals[string(v.Name)] && t.ti.isGlobal(v.GetSpan()) {
			return t.slotGlobals[string(v.Name)], "the package-level " + string(v.Name), true
		}
	case *gnolang.IndexExpr, *gnolang.StarExpr: // never a slot, and &slot is refused
	case *gnolang.CallExpr, *gnolang.FuncLitExpr, *gnolang.TypeAssertExpr: // a value, not a place
	default:
		unlisted(a, kValue) // nothing else is a function
	}
	return "", "", false
}

// slotStore is the value rhs puts into a slot bound to c. Whatever a
// parameter bound to c accepts is accepted, each owing its fit; a slot or a
// parameter bound to another contract is refused. The slot keeps the env.
func (t *translator) slotStore(what, c string, rhs gnolang.Expr, pre *[]string, indent string) string {
	if n, ok := rhs.(*gnolang.NameExpr); ok && t.ti.isUniverse(n, "nil") {
		return "null"
	}
	if n, ok := rhs.(*gnolang.NameExpr); ok {
		if d := t.callbackOf[string(n.Name)]; d != "" && d != c {
			t.errorf(rhs.GetSpan(), "storing %s, bound to %s, in %s is unsupported: it is a slot bound to %s", n.Name, d, what, c)
			return "0"
		}
	}
	if _, src, ok := t.fnPlace(rhs); ok && t.globalRoot(rhs) != "" {
		t.errorf(rhs.GetSpan(), "storing %s in %s is unsupported: it is read through the package-level %s, whose permission and env the store does not carry", src, what, t.globalRoot(rhs))
		return "0"
	}
	if d, src, ok := t.fnPlace(rhs); ok && d != c {
		why := "it has no `// @ slot` contract"
		if d != "" {
			why = "it is a slot bound to " + d
		}
		t.errorf(rhs.GetSpan(), "storing %s in %s, a slot bound to %s, is unsupported: %s", src, what, c, why)
		return "0"
	}
	v := t.callArg(rhs, c, nil, "", pre, indent)
	t.closeAfter = slices.DeleteFunc(t.closeAfter, func(o string) bool { return o == v })
	return v
}

// slotDest is a slot a value is bound for, and how to name it.
type slotDest struct{ what, contract string }

// markSlotLit routes each value of a struct literal bound for a slot field
// through slotStore, and refuses a function bound for an unmarked one.
func (t *translator) markSlotLit(x *gnolang.CompositeLitExpr) {
	typ := t.ti.at(x.GetSpan())
	st, ok := nonNil(typ).Underlying().(*types.Struct)
	owner := t.typeNameOf(typ)
	if !ok || owner == "" {
		return
	}
	for i, kv := range x.Elts {
		name := ""
		if k, ok := kv.Key.(*gnolang.NameExpr); ok {
			name = string(k.Name)
		} else if kv.Key == nil && i < st.NumFields() {
			name = st.Field(i).Name()
		}
		if name == "" {
			continue
		}
		what := "the field " + owner + "." + name
		if c := t.slotFields[owner+"_"+name]; c != "" {
			t.slotValues[kv.Value] = slotDest{what, c}
		} else if f, _, _ := types.LookupFieldOrMethod(typ, false, t.ti.pkg, name); f != nil {
			if _, fn := f.Type().Underlying().(*types.Signature); fn && !f.Exported() && t.unslottedValue(what, kv.Value) {
				t.slotValues[kv.Value] = slotDest{what, ""} // refused: read as 0
			}
		}
	}
}

// unslotted refuses a function stored into a function-typed place with no
// `// @ slot`: nothing says what a call through it may do. An exported place
// is not refused: another package can store into it with no fit anyway, so
// the stored function escapes (proved as an entry) and a call is opaque.
func (t *translator) unslotted(target, rhs gnolang.Expr) bool {
	c, what, ok := t.fnPlace(target)
	if !ok || c != "" {
		return false
	}
	if t.fnEscapes(target) {
		return false
	}
	return t.unslottedValue(what, rhs)
}

// fnEscapes reports whether a is an exported function-typed field or
// package-level variable: a function stored there leaves the package, so it
// escapes rather than being refused (`// @ slot` needs an unexported place).
func (t *translator) fnEscapes(a gnolang.Expr) bool {
	switch v := a.(type) {
	case *gnolang.SelectorExpr:
		if t.ti.isPackage(v.X.GetSpan()) || t.ti.methodOf(v.GetSpan(), string(v.Sel)) != nil {
			return false
		}
		return exported(string(v.Sel))
	case *gnolang.NameExpr:
		return exported(string(v.Name))
	default:
		unlisted(a, 0) // false: the caller refuses it
	}
	return false
}

func (t *translator) unslottedValue(what string, rhs gnolang.Expr) bool {
	val := ""
	switch v := rhs.(type) {
	case *gnolang.NameExpr:
		if t.pkgFuncNamed(v) != "" || t.ti.externFuncAt(v.GetSpan(), string(v.Name)) != nil {
			val = string(v.Name)
		}
	case *gnolang.SelectorExpr:
		if t.ti.isPackage(v.X.GetSpan()) {
			if _, fn := nonNil(t.ti.at(v.GetSpan())).(*types.Signature); fn {
				val = v.String()
			}
		} else if t.ti.methodOf(v.GetSpan(), string(v.Sel)) != nil {
			val = "the method value ." + string(v.Sel)
		}
	case *gnolang.FuncLitExpr: // proved on its own, for any caller
	case *gnolang.CallExpr, *gnolang.IndexExpr, *gnolang.StarExpr, *gnolang.TypeAssertExpr: // from elsewhere: a call of it is opaque
	default:
		unlisted(rhs, kValue) // nothing else is a function
	}
	if val == "" {
		return false
	}
	t.errorf(rhs.GetSpan(), "storing %s in %s is unsupported: it has no contract; mark it `// @ slot C`", val, what)
	return true
}

// slotCall is the call through a slot: C_call on its value, which must not
// be nil. A package-level one may re-enter, as an interface call may.
func (t *translator) slotCall(call *gnolang.CallExpr, c string, pre *[]string, indent string) (string, string) {
	v := t.expr(call.Func, pre, indent)
	if slices.ContainsFunc(call.Args, t.hasUserCall) {
		// The VM reads the function before the arguments, which may replace it.
		v = t.snapValueForced(v, "Ref", pre, indent, true)
	}
	*pre = append(*pre, fmt.Sprintf("%sassert %s != null // calling a nil slot panics", indent, v))
	if _, global := call.Func.(*gnolang.NameExpr); global {
		t.reenterCalls[call] = true
	}
	return c + "_call", v
}

// slotReentry is the stub a call through a package-level slot is followed
// by: dynamic, so whatever an exported function reaches is forgotten.
