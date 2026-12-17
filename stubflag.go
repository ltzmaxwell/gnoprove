package main

import (
	"fmt"
	"github.com/gnolang/gno/gnovm/pkg/gnolang"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"regexp"
	"sort"
	"strings"
)

// cutStubFlag takes a speclib stub's `nopanic` or `nopanic if C` line out of
// its declaration: the rest of the text is the contract as before.
func cutStubFlag(src string) (out, cond string, flagged bool, err string) {
	lines := strings.Split(src, "\n")
	keep := lines[:1]
	for _, l := range lines[1:] {
		w := strings.TrimSpace(l)
		if w != "nopanic" && !strings.HasPrefix(w, "nopanic ") {
			keep = append(keep, l)
			continue
		}
		if flagged {
			return src, "", false, "a second nopanic line"
		}
		flagged = true
		if w == "nopanic" {
			continue
		}
		c, ok := strings.CutPrefix(w, "nopanic if ")
		if c = strings.TrimSpace(c); !ok || c == "" {
			return src, "", false, "a nopanic line is `nopanic` or `nopanic if C`"
		}
		cond = strings.Join(strings.Fields(c), " ")
	}
	return strings.Join(keep, "\n"), cond, flagged, ""
}

// stubFlagDecl records a flagged stub and returns its npif_ function, if
// conditional. Only a shipped module may flag; C names only the receiver
// and parameters, with no call, so it says nothing the VM cannot see.
func (t *translator) stubFlagDecl(name, bare, recvName, recvType, params, cond string, sc *specScope) (string, string) {
	if t.specModule == "" {
		return "", "nopanic on an assume func in a user file is unsupported: only a shipped speclib stub may carry it"
	}
	obj := t.stubObject(bare, recvType)
	if obj != nil {
		sig := obj.Type().(*types.Signature)
		for i := 0; i < sig.Params().Len(); i++ {
			if _, fn := sig.Params().At(i).Type().Underlying().(*types.Signature); fn {
				return "", "nopanic on a stub that takes a callback is unsupported"
			}
		}
	} else if strings.Contains(params, "func(") || strings.Contains(params, "CbFn") {
		return "", "nopanic on a stub that takes a callback is unsupported"
	}
	t.stubFlag[name] = cond
	show := strings.TrimSuffix(bare, "_"+strings.ReplaceAll(strings.TrimPrefix(strings.TrimSpace(t.specModuleArg), "*"), ".", "_"))
	if recvType != "" {
		show = "(" + recvType + ")." + show
	}
	if cond != "" {
		show += " if " + cond
	}
	// No shipped stub's flag rests on a proof of the library: its oracle row is the evidence.
	t.stubShow[name] = show + " [VM oracle]"
	if obj != nil {
		k := foreignObjKey(obj)
		t.stubObjs[k] = name
		t.stubWrites[k] = stubRecvWritable(obj) && !t.readShare[name]
	} else if recvName != "" {
		t.stubWriteNames[name] = true // unresolved: fail safe, a write
	}
	if cond == "" {
		return "", ""
	}
	allowed := map[string]bool{"nil": true, "true": true, "false": true}
	if recvName != "" {
		allowed[recvName] = true
	}
	var args []string
	for _, p := range strings.Split(params, ", ") {
		n, _, _ := strings.Cut(p, ":")
		if n = strings.TrimSpace(n); n != "" {
			allowed[n] = true
			args = append(args, p)
		}
	}
	e, perr := parser.ParseExpr(cond)
	if perr != nil {
		return "", "nopanic if: the condition does not parse"
	}
	bad := ""
	ast.Inspect(e, func(n ast.Node) bool {
		switch x := n.(type) {
		case nil, *ast.BinaryExpr, *ast.UnaryExpr, *ast.ParenExpr:
		case *ast.BasicLit:
			if x.Kind != token.INT {
				bad = "a non-integer literal"
			}
		case *ast.Ident:
			if !allowed[x.Name] {
				bad = "a name other than the receiver and parameters (" + x.Name + ")"
			}
		default:
			bad = fmt.Sprintf("a %T", n)
		}
		return bad == ""
	})
	if bad != "" {
		return "", "nopanic if: " + bad + " in a stub condition is unsupported"
	}
	// Exact arithmetic: the flag's C is written so no term can wrap.
	out, ok := strings.CutPrefix(strings.TrimSpace(t.specClause("requires "+cond, sc, nil)), "requires ")
	if !ok || strings.TrimSpace(out) == "" {
		return "", "nopanic if: the condition does not translate"
	}
	return fmt.Sprintf("function npif_%s(%s): Bool\n{\n  %s\n}\n", name, strings.Join(args, ", "), strings.TrimSpace(out)), ""
}

// stubObject is the go/types function a flagged stub stands for. A typed
// module's instance carries a suffix (Get_S) the object does not.
func (t *translator) stubObject(bare, recvType string) *types.Func {
	if t.ti == nil || t.ti.pkg == nil {
		return nil
	}
	if t.specModuleArg != "" {
		suffix := strings.ReplaceAll(strings.TrimPrefix(strings.TrimSpace(t.specModuleArg), "*"), ".", "_")
		bare = strings.TrimSuffix(bare, "_"+suffix)
	}
	if recvType == "" {
		pkgName, fn, ok := strings.Cut(bare, ".")
		if !ok {
			return nil
		}
		for _, imp := range t.ti.pkg.Imports() {
			if imp.Name() == pkgName {
				if f, isFunc := imp.Scope().Lookup(fn).(*types.Func); isFunc {
					return f
				}
			}
		}
		return nil
	}
	owner := t.resolveTypeName(recvType)
	if owner == nil {
		return nil
	}
	obj, _, _ := types.LookupFieldOrMethod(owner, true, t.ti.pkg, bare)
	f, _ := obj.(*types.Func)
	return f
}

// stubRecvWritable: a method can write its receiver unless the receiver is
// a value of a basic kind (string, int, bool), which holds no reference.
func stubRecvWritable(f *types.Func) bool {
	sig, _ := f.Type().(*types.Signature)
	if sig == nil || sig.Recv() == nil {
		return false
	}
	_, basic := sig.Recv().Type().Underlying().(*types.Basic)
	return !basic
}

// stubWriteCheck gives a flagged stub that writes its receiver (avl Set,
// Remove) the realm write check an assignment to *recv would get; with no
// stamp to check, a foreign receiver is refused. False when refused.
func (t *translator) stubWriteCheck(call *gnolang.CallExpr, pre *[]string, indent string) bool {
	sel, ok := call.Func.(*gnolang.SelectorExpr)
	if !ok || t.ti.isPackage(sel.X.GetSpan()) {
		return true
	}
	m := t.ti.methodOf(sel.GetSpan(), string(sel.Sel))
	if m == nil || !t.stubWrites[foreignObjKey(m)] && !t.stubWriteNames[t.methodCallee(sel)] {
		return true
	}
	var w writeTarget
	if len(t.ti.embedPath(sel.GetSpan(), string(sel.Sel))) > 0 {
		// Through an embedded field: the tree is not sel.X, so check an unknown object.
		w = writeTarget{}
	} else if p, isPtr := nonNil(t.ti.at(sel.X.GetSpan())).Underlying().(*types.Pointer); isPtr {
		w = t.refTarget(sel.X, p.Elem())
	} else if w, ok = t.targetOf(sel.X); !ok {
		t.nopanicRefuse(call.GetSpan(), "a library write the realm check cannot name")
		return false
	}
	if t.stampMode() == "" {
		if w.obj != nil && !w.global && t.nopanicForeignTarget(w.obj) {
			t.nopanicRefuse(call.GetSpan(), "write through a pointer with no realm check")
			return false
		}
		return true
	}
	// Conservative: a method on a stored object may run in its owner's realm,
	// which gnoprove does not model, so the VM may allow what this refuses.
	for _, l := range t.checkTarget(w, "", indent) {
		*pre = append(*pre, strings.Replace(l, "// nopanic: realm write; "+writeCheckMsg, stubWriteMsg, 1))
	}
	return true
}

const stubWriteMsg = "// nopanic: library write to an object this realm may not own (conservative: not modelled, the VM may allow it)"

// nilIfaceCompare reports `v == nil` or `v != nil` for an interface v, nil
// being the universe's (a shadowing local is not): the VM compares it
// without looking at v's dynamic type, so it cannot panic.
func (t *translator) nilIfaceCompare(x *gnolang.BinaryExpr) bool {
	isNil := func(e gnolang.Expr) bool {
		n, ok := e.(*gnolang.NameExpr)
		return ok && t.ti != nil && t.ti.objectAt(n.GetSpan()) == types.Universe.Lookup("nil")
	}
	iface := func(e gnolang.Expr) bool {
		typ := t.ti.at(e.GetSpan())
		return typ != nil && types.IsInterface(typ)
	}
	return (isNil(x.Left) && iface(x.Right)) || (isNil(x.Right) && iface(x.Left))
}

// ghostModules are the modules whose ghost functions a nopanic contract may
// call: their consistency is proved on a golden copy and run by the oracle
// (C80). Every other bodiless function with an ensures stays refused.
var ghostModules = map[string]bool{"avl/ledger": true, "avl/map": true}

var ghostFuncRe = regexp.MustCompile(`(?m)^function ([A-Za-z_][A-Za-z0-9_$]*)\(`)

// noteGhostExempt records the functions a ghostModules declaration emits.
func (t *translator) noteGhostExempt(out string) {
	if !ghostModules[t.specModule] {
		return
	}
	for _, m := range ghostFuncRe.FindAllStringSubmatch(out, -1) {
		if !strings.HasPrefix(m[1], "npif_") {
			t.ghostExempt[m[1]] = true
		}
	}
}

// stubsUnder is every flagged stub name's proof rests on, through any
// callee, as the report names them; nil when none.
func (t *translator) stubsUnder(name string) []string {
	seen := map[string]bool{name: true}
	set := map[string]bool{}
	stack := []string{name}
	for len(stack) > 0 {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for _, c := range t.nopanicCalls[n] {
			if _, ok := t.stubFlag[c]; ok {
				set[t.stubShow[c]] = true
			}
			if !seen[c] {
				seen[c] = true
				stack = append(stack, c)
			}
		}
	}
	out := make([]string, 0, len(set))
	for s := range set {
		out = append(out, s)
	}
	sort.Strings(out)
	if len(out) == 0 {
		return nil
	}
	return out
}

// nopanicStubPremises is the certificate's "F: stub" lines for the listed
// functions; nil when no listed function rests on a stub flag.
func (t *translator) nopanicStubPremises(failed map[string]bool, blocked bool) []string {
	ok := t.nopanicProved(failed, blocked)
	var out []string
	for _, name := range t.emitted {
		if !ok[name] {
			continue
		}
		for _, s := range t.stubsUnder(name) {
			out = append(out, gnoNameOr(t, name)+": "+s)
		}
	}
	sort.Strings(out)
	return out
}

var (
	genFuncRe   = regexp.MustCompile(`(?m)^\s*function (\w+)\(`)
	genBinderRe = regexp.MustCompile(`forall \w+: [^:]+ ::`)
	genIdentRe  = regexp.MustCompile(`[A-Za-z_]\w*`)
)

// generatedExempt names the translator's own box domains and not-nil
// globals that N6 may skip: each axiom or ensures names only its own
// functions (plus typeOf, unbox readers and null), so no two can contradict.
func (t *translator) generatedExempt() map[string]bool {
	out := map[string]bool{}
	for _, nf := range t.notNilFlat {
		want := fmt.Sprintf("function %s(): Ref\n  ensures result != null\n", nf[1])
		wantPtr := want + "  ensures ptrKind(typeOf(result))\n"
		if strings.HasSuffix(t.extern[nf[1]], want) || strings.HasSuffix(t.extern[nf[1]], wantPtr) {
			out[nf[1]] = true
		}
	}
	for k, text := range t.extern {
		if !strings.HasPrefix(k, "boxnamed ") && !strings.HasPrefix(k, "box ") && !strings.HasPrefix(k, "nilbox ") {
			continue
		}
		own := map[string]bool{}
		for _, m := range genFuncRe.FindAllStringSubmatch(text, -1) {
			own[m[1]] = true
		}
		ok := len(own) > 0
		for _, line := range strings.Split(text, "\n") {
			ax, found := strings.CutPrefix(strings.TrimSpace(line), "axiom")
			if !found {
				continue
			}
			for _, id := range genIdentRe.FindAllString(genBinderRe.ReplaceAllString(ax, ""), -1) {
				if !own[id] && id != "v" && id != "typeOf" && id != "null" && !strings.HasPrefix(id, "unbox") {
					ok = false
				}
			}
		}
		if ok {
			for n := range own {
				out[n] = true
			}
		}
	}
	return out
}
