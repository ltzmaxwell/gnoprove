package main

// -realms <dir>: each .gno file of the directory is one realm, named by its
// `// PKGPATH:` line, proved on its own; the other realms resolve for types
// only, and a call into one is today's static or re-entering call.

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
	"go/types"
)

// checkCurCall refuses §2 row 3's cur-call (T118): a crossing function of
// another realm called with the caller's own cur, at a call site in this
// realm's code. cross(cur) is the way in, and an own crossing function called
// with cur stays a plain call. Handing out a value with a crossing method is
// not refused: whether the holder calls it with its own cur is the holder
// realm's code, which the VM rejects there and proves on its own.
func (t *translator) checkCurCall(call *gnolang.CallExpr) {
	own := t.ownPath()
	if t.ti == nil || t.ti.pkg == nil || !isRealmPath(own) || len(call.Args) == 0 {
		return
	}
	sig, realm, known := t.curCallee(call)
	if !isCrossingSig(sig) {
		return
	}
	if known && (realm == "" || realm == own) {
		return // the same realm's crossing function: row 3's plain call
	}
	curIdx := 0
	if sel, ok := call.Func.(*gnolang.SelectorExpr); ok && t.ti.denotesType(sel.X.GetSpan()) {
		curIdx = 1 // method expression: Args[0] is the receiver, Args[1] is cur
	}
	isBadCur := false
	if inner, isig := t.multiArg(call); inner != nil {
		// Multi-return forwarding f(g()): g() cannot be cross(...), so any
		// realm value forwarded in the cur position is a cur-call.
		if curIdx < isig.Results().Len() && isRealmType(isig.Results().At(curIdx).Type()) {
			isBadCur = true
		}
	} else if curIdx < len(call.Args) {
		if !t.ti.isCrossCallExpr(call.Args[curIdx]) && isRealmType(t.ti.at(call.Args[curIdx].GetSpan())) {
			isBadCur = true
		}
	}
	if isBadCur {
		where := realm
		if !known || where == "" {
			where = "an unknown realm"
		}
		t.errorf(call.GetSpan(), "unsupported: cannot cur-call %s: a crossing function of %s called with the caller's cur from %s; use cross(cur)",
			callText(call.Func), where, own)
	}
}

func (ti *typeIndex) isCrossCallExpr(e gnolang.Expr) bool {
	c, ok := e.(*gnolang.CallExpr)
	return ok && ti.builtin(c.Func) == "cross"
}

// curCallee is the signature called at call, the realm its code runs in, and
// whether that realm is known: a concrete function or method names its
// package, a dynamic target is decided by the points-to result.
func (t *translator) curCallee(call *gnolang.CallExpr) (*types.Signature, string, bool) {
	fn := call.Func
	var sig *types.Signature
	switch x := fn.(type) {
	case *gnolang.NameExpr:
		var obj *types.Func
		if obj = t.ti.externFuncAt(fn.GetSpan(), string(x.Name)); obj == nil {
			obj = t.ti.ownFunc(x)
		}
		if obj == nil {
			return t.funcValue(x) // a function value: whatever it holds
		}
		sig, _ = obj.Type().(*types.Signature)
		realm, known := t.pkgRealm(obj.Pkg())
		return sig, realm, known
	case *gnolang.SelectorExpr:
		if t.ti.isPackage(x.X.GetSpan()) {
			obj := t.ti.externFuncAt(fn.GetSpan(), string(x.Sel))
			if obj == nil {
				return nil, "", false
			}
			sig, _ = obj.Type().(*types.Signature)
			realm, known := t.pkgRealm(obj.Pkg())
			return sig, realm, known
		}
		m := t.ti.methodOf(fn.GetSpan(), string(x.Sel))
		if m == nil {
			return t.funcValue(fn) // a field or variable of function type
		}
		sig, _ = m.Type().(*types.Signature)
		if sig != nil && sig.Recv() != nil && types.IsInterface(sig.Recv().Type()) {
			recvExpr := x.X
			if t.ti.denotesType(x.X.GetSpan()) && len(call.Args) > 0 {
				recvExpr = call.Args[0]
			}
			realm, known := t.ifaceRealm(recvExpr)
			return sig, realm, known
		}
		realm, known := t.pkgRealm(m.Pkg())
		return sig, realm, known
	default:
		unlisted(x, 0) // refused as a call target
	}
	return nil, "", false
}

// pkgRealm: the realm p's code runs in, known when p is a realm at all.
func (t *translator) pkgRealm(p *types.Package) (string, bool) {
	if p == nil {
		return "", false
	}
	if t.isLocalPkg(p) {
		return t.ownPath(), true
	}
	if isRealmPath(p.Path()) {
		return p.Path(), true
	}
	return "", true
}

// funcValue is a call through a function value: the points-to result decides
// what it may hold (an own function or literal is row 3; ext, a local or no
// result is an unknown realm, which is refused).
func (t *translator) funcValue(fn gnolang.Expr) (*types.Signature, string, bool) {
	sig, _ := nonNil(t.ti.at(fn.GetSpan())).(*types.Signature)
	n, ok := fn.(*gnolang.NameExpr)
	if !ok || t.pt == nil || !t.ti.isGlobal(n.GetSpan()) {
		return sig, "", false
	}
	if t.fnAlias[string(n.Name)] != "" {
		return sig, t.ownPath(), true
	}
	objs := t.pt.objectsAt(string(n.Name))
	if len(objs) == 0 {
		return sig, "", false
	}
	for _, o := range objs {
		if o == extObj || !(strings.HasPrefix(o, "fnval:") || t.pt.lits[o]) {
			return sig, "", false
		}
	}
	return sig, t.ownPath(), true
}

// ifaceRealm: what an interface value may hold, by the points-to result. A
// global whose objects are all this realm's own is own; ext and no objects
// are unknown, and unknown is refused, since it may be anyone's.
func (t *translator) ifaceRealm(x gnolang.Expr) (string, bool) {
	n, ok := x.(*gnolang.NameExpr)
	if !ok || t.pt == nil || t.ti == nil || !t.ti.isGlobal(n.GetSpan()) {
		return "", false
	}
	objs := t.pt.objectsAt(string(n.Name))
	if len(objs) == 0 {
		return "", false
	}
	foreign := ""
	for _, o := range objs {
		if o == extObj {
			return "", false
		}
		r := t.realmOfType(t.pt.objs[o].typ)
		switch {
		case r == "":
			return "", false
		case r != t.ownPath():
			foreign = r
		}
	}
	if foreign != "" {
		return foreign, true
	}
	return t.ownPath(), true
}

// realmOfType: the realm a value of this type's methods run in ("" when the
// type names no realm).
func (t *translator) realmOfType(typ types.Type) string {
	if typ == nil {
		return ""
	}
	for {
		p, ok := types.Unalias(typ).(*types.Pointer)
		if !ok {
			break
		}
		typ = p.Elem()
	}
	n, ok := types.Unalias(typ).(*types.Named)
	if !ok || n.Obj().Pkg() == nil || types.IsInterface(typ) {
		return "" // an interface's dynamic value names no realm
	}
	if t.isLocalPkg(n.Obj().Pkg()) {
		return t.ownPath()
	}
	if isRealmPath(n.Obj().Pkg().Path()) {
		return n.Obj().Pkg().Path()
	}
	return ""
}

// frameMode reports whether the file under translation is a realm file, so
// the frame model (T120) applies: realm identity is only tracked there.
func (t *translator) frameMode() bool {
	return t.ti != nil && t.ti.realm != ""
}

// isCrossingSig: the first parameter is `cur realm`.
func isCrossingSig(sig *types.Signature) bool {
	return sig != nil && sig.Params().Len() > 0 && isRealmType(sig.Params().At(0).Type())
}

func isRealmType(typ types.Type) bool {
	n, ok := types.Unalias(typ).(*types.Named)
	if !ok || n.Obj().Pkg() == nil || n.Obj().Pkg().Path() != gnoBuiltinsPkg {
		return false
	}
	return n.Obj().Name() == "realm"
}

// isRuntimeRealmType reports whether typ is the VM's `chain/runtime`.Realm
// value: the frame model reads it as the realm Ref, like cur, not as the
// runtime_Realm_v value struct the old stub path carried (T122 round 4).
func isRuntimeRealmType(typ types.Type) bool {
	n, ok := types.Unalias(nonNilRaw(typ)).(*types.Named)
	if !ok || n.Obj() == nil || n.Obj().Pkg() == nil {
		return false
	}
	return n.Obj().Name() == "Realm" && n.Obj().Pkg().Path() == "chain/runtime"
}

// realmFiles maps a -realms package path to its one file, for the importer.
var realmFiles = map[string]string{}

// realmFileSet holds the same files by absolute path: such a file is a
// package alone, whatever else shares its directory.
var realmFileSet = map[string]bool{}

// realmPrevFacts maps a callee realm path to the caller realm path(s) of each
// of its crossing functions, found by a text pass over the same -realms
// directory (T122). It is NOT assumed at an entry (T286): a caller fact must
// come from a run-time check. Kept for a future closed-world PREMISE mode.
var realmPrevFacts = map[string]map[string][]string{}

// loadRealms reads dir's realms, each file alone with its package path.
func loadRealms(dir string) ([]string, error) {
	realmFiles, realmFileSet = map[string]string{}, map[string]bool{} // one directory at a time
	realmPrevFacts = map[string]map[string][]string{}
	paths, err := filesOf(dir, func(name string) bool { return packageFile(name) || isFileTest(name) })
	if err != nil {
		return nil, err
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("no .gno files in %s", dir)
	}
	for _, p := range paths {
		src, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		pkg := pathLine(filepath.Base(p), string(src))
		if pkg == "" {
			return nil, fmt.Errorf("%s: no `// PKGPATH:` line: -realms names each realm by it", p)
		}
		if prev, dup := realmFiles[pkg]; dup && prev != p {
			return nil, fmt.Errorf("%s and %s both claim %s", prev, p, pkg)
		}
		abs, _ := filepath.Abs(p)
		realmFiles[pkg], realmFileSet[abs] = p, true
	}
	realmPrevFacts = scanRealmPrevFacts(paths)
	return paths, nil
}

// scanRealmPrevFacts finds every `pkg.F(cross(arg))` call in a -realms
// directory and records the caller's realm path for pkg's crossing function F.
// The fact is emitted as an entry assumption in F's own file, where the
// caller's realm value is otherwise not in scope (T122).
func scanRealmPrevFacts(paths []string) map[string]map[string][]string {
	facts := map[string]map[string][]string{}
	for _, p := range paths {
		src, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		caller := realmPathOf(p, src)
		af, err := parser.ParseFile(token.NewFileSet(), p, src, parser.ParseComments)
		if err != nil {
			continue
		}
		imports := map[string]string{}
		for _, imp := range af.Imports {
			path := strings.Trim(imp.Path.Value, `"`)
			if _, ok := realmFiles[path]; !ok {
				continue
			}
			name := ""
			if imp.Name != nil {
				name = imp.Name.Name
			} else if f, ok := realmFiles[path]; ok {
				if b, err := os.ReadFile(f); err == nil {
					name = packageName(b)
				}
			}
			if name == "" {
				name = path[strings.LastIndex(path, "/")+1:]
			}
			imports[name] = path
		}
		ast.Inspect(af, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			id, ok := sel.X.(*ast.Ident)
			if !ok {
				return true
			}
			callee, ok := imports[id.Name]
			if !ok {
				return true
			}
			if len(call.Args) == 0 {
				return true
			}
			cross, ok := call.Args[0].(*ast.CallExpr)
			if !ok {
				return true
			}
			cf, ok := cross.Fun.(*ast.Ident)
			if !ok || cf.Name != "cross" || len(cross.Args) != 1 {
				return true
			}
			if facts[callee] == nil {
				facts[callee] = map[string][]string{}
			}
			if !slices.Contains(facts[callee][sel.Sel.Name], caller) {
				facts[callee][sel.Sel.Name] = append(facts[callee][sel.Sel.Name], caller)
			}
			return true
		})
	}
	return facts
}

// realmVpr is where a realm's Viper goes: beside it, or in outDir.
func realmVpr(gno, outDir string) string {
	if outDir == "" {
		return strings.TrimSuffix(gno, ".gno") + ".vpr"
	}
	return filepath.Join(outDir, strings.TrimSuffix(filepath.Base(gno), ".gno")+".vpr")
}

// runRealms proves each realm of dir; the exit code is the worst.
func runRealms(dir, outDir, z3 string, verify, vacuity, partial bool) int {
	return runRealmsMode(dir, outDir, z3, verify, vacuity, partial, false, false)
}

func runRealmsMode(dir, outDir, z3 string, verify, vacuity, partial, safety, gateMode bool) int {
	return runRealmsModeStrict(dir, outDir, z3, verify, vacuity, partial, safety, gateMode, false)
}

func runRealmsModeStrict(dir, outDir, z3 string, verify, vacuity, partial, safety, gateMode, strictAI bool) int {
	paths, err := loadRealms(dir)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	if outDir != "" {
		check(os.MkdirAll(outDir, 0o755))
	}
	worst := 0
	for _, p := range paths {
		src, _ := os.ReadFile(p)
		fmt.Printf("== realm %s (%s)\n", realmPathOf(p, src), p)
		vpr, t, err := translatePackage([]string{p}, safety)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			worst = max(worst, 1)
			continue
		}
		if strictAI {
			if viols := checkStrictAI([]string{p}, t, partial); len(viols) > 0 {
				for _, v := range viols {
					fmt.Fprintln(os.Stderr, v.String())
					if v.Hint != "" {
						fmt.Fprintf(os.Stderr, "  hint: %s\n", v.Hint)
					}
				}
				worst = max(worst, 1)
				continue
			}
		}
		for _, e := range t.errs {
			fmt.Fprintf(os.Stderr, "%s:%s\n", p, e)
		}
		for _, c := range t.cuts {
			fmt.Printf("CUT %s\n", c)
		}
		if len(t.errs) > 0 && !partial {
			worst = max(worst, 1)
			continue
		}
		if faults := selfCheckWithTranslator(vpr, t); len(faults) > 0 {
			for _, fault := range faults {
				fmt.Fprintf(os.Stderr, "INTERNAL: the generated file %s\n", fault)
			}
			worst = max(worst, 1)
			continue
		}
		if line := runPremisesLine(t); line != "" {
			fmt.Println(line)
		}
		if line := requiresLine(t.entryRequires([]string{p}, vpr)); line != "" {
			fmt.Println(line)
		}
		if line := t.inferredLine(); line != "" {
			fmt.Println(line)
		}
		for _, inv := range t.invariantReport() {
			fmt.Printf("INVARIANT (%s): %s\n", invariantHead([]string{p}, gnoNamesOf(t, t.emitted)), inv)
		}
		for _, rule := range t.ruleReport() {
			fmt.Printf("RULE (checked on every exported entry point): %s\n", rule)
		}
		if line := terminatesLine(measuresOf(vpr)); line != "" {
			fmt.Println(line)
		}
		for _, r := range t.dynamicHavocs(vpr) {
			fmt.Printf("RE-ENTERED (a call through an interface may come back in, so the model forgets): %s\n", r)
		}
		for _, w := range t.launderWrites {
			fmt.Printf("WRITES-THROUGH (a /p/ call may write its argument, so the call asserts it is this realm's): %s\n", w)
		}
		if line := t.exposedLine(); line != "" {
			fmt.Println(line)
		}
		if len(t.bindings) > 0 {
			fmt.Printf("CALLBACKS (a callback supplied by a file in this run is checked against the contract, any other is assumed): %s\n",
				strings.Join(markPanicFits(t.bindings, vpr), ", "))
		}
		if len(t.assumed) > 0 {
			fmt.Printf("ASSUMED (body not translated, contract taken on trust): %s\n",
				strings.Join(t.assumed, ", "))
		}
		target := realmVpr(p, outDir)
		check(writeVpr(target, []byte(vpr)))
		fmt.Printf("%s -> %s (%d lines)\n", p, target, strings.Count(vpr, "\n"))
		vr := newVerdictRecord(t, funcFilterFlag, safety, gateMode, false)
		vr.withEmittedViper(t, vpr)
		vacGate := 0
		if vacuity {
			vr.ProbesRun = true
			vr.ContractsProbe = probePass
			vr.BodiesProbe = probePass
			// The same gate as -verify -vacuity, per realm file: a vacuous
			// nopanic if must not discharge an always-panicking body (T269).
			probeText, probes := vacuityProbeWithFacts(vpr, t.pureEmitted(), t.vacTypeFacts())
			probePath := strings.TrimSuffix(target, ".vpr") + ".vac.vpr"
			check(writeVpr(probePath, []byte(probeText)))
			if cRC := reportVacuity(backendOutput(probePath, z3), probes, preKind, nil); cRC != 0 {
				vacGate = max(vacGate, cRC)
				vr.ContractsProbe = probeVacuous
			}

			npifVac, npifN, npifWhy := npifVacuity(t, target, z3, vpr)
			bodyPath := strings.TrimSuffix(target, ".vpr") + ".body.vpr"
			if bRC := reportBodyVacuity(t, bodyVacuity(vpr, func(text string) string {
				check(writeVpr(bodyPath, []byte(text)))
				return backendOutput(bodyPath, z3)
			})); bRC != 0 {
				vacGate = max(vacGate, bRC)
				vr.BodiesProbe = probeVacuous
			}
			if nRC := reportNopanicIf(t, npifVac, npifN, npifWhy); nRC != 0 {
				vacGate = max(vacGate, nRC)
				vr.ContractsProbe = probeVacuous
			}
			worst = max(worst, vacGate)
		}
		if verify {
			// The backend runs even when a probe fired, so its own failures
			// (a nopanic assert false, a wrong-realm write) are reported;
			// text output and exit code come from the single verdictRecord.
			rc, failed, blocked := runSilicon(target, p, vpr, z3, len(t.emitted), len(t.dropped), nil, t.gnoLine, false)
			if rc == 0 {
				if len(t.emitted) == 0 {
					vr.Backend = backendStatusNothing
				} else {
					vr.Backend = backendStatusVerified
				}
			} else {
				vr.Backend = backendStatusFailed
			}
			vr.NopanicPremisesCount = len(t.nopanicStubPremises(failed, blocked))
			if line := vr.rangeLine(); line != "" {
				fmt.Println(line)
			}
			if gl := vr.gradeLine(); gl != "" {
				fmt.Println(gl)
			}
			if line := vr.textLine(); line != "" {
				fmt.Println(line)
			}
			worst = max(worst, vr.exitCode())
		}
	}
	return worst
}
