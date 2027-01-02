package main

import (
	"fmt"
	"github.com/gnolang/gno/gnovm/pkg/gnolang"
	"go/ast"
	"go/constant"
	"go/types"
	"maps"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// Calls: what a call becomes, how its arguments are passed, and the stubs
// and boxes that stand in for what the model does not carry.

// ---------- calls ----------

func (t *translator) hoistCall(call *gnolang.CallExpr, pre *[]string, indent string) string {
	if fn, ok := call.Func.(*gnolang.NameExpr); ok {
		if t.ti.unresolved(fn) && !t.declared[string(fn.Name)] {
			t.errorf(call.GetSpan(), "calling %s is unsupported: go/types did not resolve the name, so it may be the built-in or anything else", string(fn.Name))
			return ""
		}
		switch t.ti.builtin(fn) {
		case "println", "print":
			// Output says nothing about what the code computes, but:
			// 1. An argument that calls a user function or method is still
			//    evaluated for its effects.
			// 2. GnoVM's (*TypedValue).Fprint invokes String() or Error() on
			//    each argument that implements fmt.Stringer or error (including
			//    any interface value whose dynamic type may implement them).
			//    Those implicit VM calls can mutate globals, mutate through the
			//    argument, observe realm invariants, or panic.
			if t.printMayDispatch(call) {
				if t.nopanicOn() {
					t.errorf(call.GetSpan(), "nopanic %s calls %s with an argument that may invoke String()/Error(), which is unsupported", t.nopanicWho(), string(fn.Name))
					return ""
				}
				var args []string
				if inner, _ := t.multiArg(call); inner != nil {
					inName, inArgs, inOK := t.callTarget(inner, pre, indent)
					if !inOK {
						return ""
					}
					args = t.emitCall(inner, inName, inArgs, pre, indent)
				} else {
					for _, a := range call.Args {
						args = append(args, t.expr(a, pre, indent))
					}
				}
				if t.callArgs == nil {
					t.callArgs = map[*gnolang.CallExpr][]string{}
				}
				t.callArgs[call] = args
				t.launderPrint(call)
				stub := t.printDispatchStub(string(fn.Name))
				t.beforeCall(call, stub, args, pre, indent)
				*pre = append(*pre, fmt.Sprintf("%s%s()", indent, stub))
				t.afterCall(call, stub, nil, pre, indent)
				return ""
			}
			for _, a := range call.Args {
				if t.nopanicOn() || t.hasUserCall(a) {
					t.expr(a, pre, indent)
				}
			}
			return ""
		case "panic":
			// Soundness note on panic(v) argument dispatch: unlike print/println
			// (which return normally after calling v.String()/v.Error()), panic(v)
			// never returns. Because recover() and revive() are both refused below,
			// no panicking path can ever catch the panic, return normally, or let a
			// caller observe mutated state — and in the Gno VM an unhandled panic
			// aborts and rolls back the transaction. Under nopanic/safety mode,
			// reaching panic(v) is already rejected via `assert false`.
			if t.nopanicOn() {
				// A nopanic function must not reach a panic: the assert fails
				// unless the path cannot run under the requires.
				t.nopanicAssert("false", "panic", pre, indent)
				if t.npc != "" {
					// Outside C the path still ends here, as it does unclaimed.
					*pre = append(*pre, indent+"assume false // panic")
				}
				return ""
			}
			for _, a := range call.Args {
				if t.callsOwn(a) { // that call still owes what it requires
					t.expr(a, pre, indent)
				}
			}
			// Execution stops here, so nothing after it has to be proved.
			*pre = append(*pre, indent+"assume false // panic")
			return ""
		case "recover":
			// A panic is `assume false`, so the path a recovered panic returns
			// through is cut: refused until that path is modelled.
			t.errorf(call.GetSpan(), "recover() is unsupported in %s: a recovered panic returns through a path the model cuts", t.inMethod)
			// Never emitted (the function is refused); kept so the rest of the body still translates.
			tmp := t.fresh("Ref")
			*pre = append(*pre, fmt.Sprintf("%svar %s: Ref // recover(): unknown, so both branches hold", indent, tmp))
			return tmp
		case "revive":
			// revive(fn) executes fn() and catches panics along paths the model cuts.
			t.errorf(call.GetSpan(), "revive() is unsupported in %s: it runs a callback and catches panics along paths the model cuts", t.inMethod)
			tmp := t.fresh("Ref")
			*pre = append(*pre, fmt.Sprintf("%svar %s: Ref // revive(): unsupported", indent, tmp))
			return tmp
		case "cross":
			if t.frameMode() {
				return t.crossCall(call, pre, indent)
			}
		}
	}
	// unsafe.CurrentRealm()/PreviousRealm()/OriginCaller() are the frame
	// model's own view of the current chain, not opaque stubs (T122).
	if t.frameMode() {
		if fn, ok := call.Func.(*gnolang.SelectorExpr); ok && t.ti.isPackage(fn.X.GetSpan()) {
			if pkg, ok := fn.X.(*gnolang.NameExpr); ok && t.runtimeUnsafePkg(string(pkg.Name)) {
				switch string(fn.Sel) {
				case "CurrentRealm":
					t.declareFrameHelp("frameCurrent")
					return fmt.Sprintf("frameCurrent(%s)", t.top)
				case "PreviousRealm":
					t.declareFrameHelp("framePrev")
					return fmt.Sprintf("framePrev(%s)", t.top)
				case "OriginCaller":
					// OriginCaller is the ADDRESS at the walk's end, not the
					// realm value: frameRealmAddr(frameOrigin(top)) (gnoprove-realms.md §2).
					t.declareFrameHelp("frameOrigin")
					t.declareFrameHelp("frameRealmAddr")
					return fmt.Sprintf("frameRealmAddr(frameOrigin(%s))", t.top)
				}
			}
		}
	}
	// r.IsCurrent() and r.Sub(subpath) are the frame model's own view of a
	// realm value, not calls into the opaque realm stub. The other realm
	// methods have frame readings too: Previous() and PkgPath()/Address() are
	// frame relations (gnoprove-realms.md §2), and IsUser*/IsCode are their
	// derived predicates.
	if t.frameMode() {
		if fn, ok := call.Func.(*gnolang.SelectorExpr); ok &&
			(isRealmType(t.ti.at(fn.X.GetSpan())) || isRuntimeRealmType(t.ti.at(fn.X.GetSpan())) || t.unsafeRealmCall(fn.X)) {
			nilGuardRealm := func(recv string) {
				if t.nopanicOn() {
					t.nopanicAssert(fmt.Sprintf("%s != null", recv), "nil realm receiver", pre, indent)
				}
			}
			switch string(fn.Sel) {
			case "IsCurrent":
				recv := t.expr(fn.X, pre, indent)
				nilGuardRealm(recv)
				t.declareFrameOf()
				return fmt.Sprintf("(frameOf(%s) == %s)", recv, t.top)
			case "Sub":
				if len(call.Args) == 1 {
					if t.nopanicOn() {
						// Sub panics if receiver is nil, already synthesized/invalid, or subpath is invalid.
						t.nopanicRefuse(call.GetSpan(), "realm.Sub()")
						return "null"
					}
					recv := t.expr(fn.X, pre, indent)
					t.expr(call.Args[0], pre, indent) // the subpath is a pure value; its name is not modelled
					t.declareFrameOf()
					s := t.fresh("Ref")
					t.locals[s] = true
					t.noteLocal(s, t.ti.at(call.GetSpan()), nil) // a realm the builtin derives
					*pre = append(append(*pre, fmt.Sprintf("%svar %s: Ref", indent, s)), t.another(s, "Ref", indent)...)
					*pre = append(*pre, fmt.Sprintf("%sinhale frameOf(%s) == frameOf(%s)", indent, s, recv))
					if t.pure["bpkgaddr"] {
						t.declareFrameHelp("frameIsSub")
						*pre = append(*pre, fmt.Sprintf("%sinhale frameIsSub(%s)", indent, s))
					}
					return s
				}
			case "Previous":
				recv := t.expr(fn.X, pre, indent)
				nilGuardRealm(recv)
				t.declareFrameOf()
				t.declareFrameHelp("framePrev")
				if t.nopanicOn() {
					// Previous() panics on ANY user/origin frame (both UserCall AND
					// MsgRun UserRun scripts, which have IsCode() == true yet no
					// previous frame: "cannot seek beyond origin").
					t.declareFrameHelp("frameIsUser")
					t.nopanicAssert(fmt.Sprintf("!frameIsUser(%s)", recv), "realm.Previous() on user/origin frame", pre, indent)
					*pre = append(*pre, fmt.Sprintf("%sinhale framePrev(frameOf(%s)) != null", indent, recv))
				}
				return fmt.Sprintf("framePrev(frameOf(%s))", recv)
			case "PkgPath":
				recv := t.expr(fn.X, pre, indent)
				nilGuardRealm(recv)
				t.declareFrameHelp("frameRealmPath")
				return fmt.Sprintf("frameRealmPath(%s)", recv)
			case "Address":
				recv := t.expr(fn.X, pre, indent)
				nilGuardRealm(recv)
				t.declareFrameHelp("frameRealmAddr")
				return fmt.Sprintf("frameRealmAddr(%s)", recv)
			case "IsUser":
				recv := t.expr(fn.X, pre, indent)
				nilGuardRealm(recv)
				t.declareFrameHelp("frameIsUser")
				return fmt.Sprintf("frameIsUser(%s)", recv)
			case "IsUserCall":
				recv := t.expr(fn.X, pre, indent)
				nilGuardRealm(recv)
				t.declareFrameHelp("frameIsUserCall")
				return fmt.Sprintf("frameIsUserCall(%s)", recv)
			case "IsUserRun":
				recv := t.expr(fn.X, pre, indent)
				nilGuardRealm(recv)
				t.declareFrameHelp("frameIsUserRun")
				return fmt.Sprintf("frameIsUserRun(%s)", recv)
			case "IsCode":
				recv := t.expr(fn.X, pre, indent)
				nilGuardRealm(recv)
				t.declareFrameHelp("frameIsCode")
				return fmt.Sprintf("frameIsCode(%s)", recv)
			}
		}
	}
	// A converted value would fill the slots with no fit.
	if len(call.Args) == 1 && t.ti.denotesType(call.Func.GetSpan()) {
		// A conversion TO a foreign /r/ type produces a value only its
		// realm may allocate (§6 row 6).
		if t.checkConstruct(call.GetSpan(), t.ti.at(call.GetSpan()), false) {
			return "0"
		}
		if what := t.holdsSlot(t.ti.at(call.GetSpan())); what != "" {
			t.errorf(call.GetSpan(), "converting to %s is unsupported: it holds the slot %s, which a converted value would fill with no fit",
				t.typeNameOf(t.ti.at(call.GetSpan())), what)
			return "0"
		}
		if from := t.ti.at(call.Args[0].GetSpan()); retypes(t.ti.at(call.GetSpan()), from) {
			t.errorf(call.GetSpan(), "converting a %s to %s is unsupported: a write through it also changes the type of the value there, which this model keeps",
				t.shortType(from), t.shortType(t.ti.at(call.GetSpan())))
			return "0"
		}
		// Converting between chain.Coins and another slice type (e.g. []chain.Coin)
		// creates a shared-backing-array alias whose element mutations bypass
		// refuseChainCoinsMutation while AmountOf/validCoins remain pure over Ref.
		if t.pure["chain_Coins_AmountOf"] || t.declared["validCoins"] || t.pure["validCoins"] {
			fromT, toT := t.ti.at(call.Args[0].GetSpan()), t.ti.at(call.GetSpan())
			if fromT != nil && toT != nil && !types.IsInterface(nonNil(fromT)) && !types.IsInterface(nonNil(toT)) &&
				(isChainCoins(fromT) != isChainCoins(toT)) {
				t.errorf(call.GetSpan(), "converting between chain.Coins and another slice type is unsupported while chain/banker or chain/origsend models AmountOf/validCoins as pure over the slice")
				return "0"
			}
		}
		// (*[N]T)(s) panics when |s| < N, and the slice-to-pointer form is
		// the only conversion here with the same encoding and no check.
		if t.nopanicOn() {
			if p, ok := nonNil(t.ti.at(call.GetSpan())).(*types.Pointer); ok {
				if _, isArr := p.Elem().Underlying().(*types.Array); isArr {
					t.nopanicRefuse(call.GetSpan(), "array pointer")
					return "0"
				}
			}
		}
	}
	// T(x) is a conversion. Between types with the same Viper encoding --
	// a named string, a named int -- it is the identity.
	if len(call.Args) == 1 && t.ti.denotesType(call.Func.GetSpan()) {
		fromT := t.ti.at(call.Args[0].GetSpan())
		toT := t.ti.at(call.GetSpan())
		from := t.viperOf(fromT)
		to := t.viperOf(toT)
		// any(p) of a nil pointer, map, or slice is not nil: it goes through boxPtr below.
		toIface := types.IsInterface(nonNil(toT)) && t.isNilRef(fromT)
		if from != "" && from == to && !toIface {
			t.conversionCut(call)
			if from == "Int" && isIntegral(toT) {
				return t.convertInt(call, call.Args[0], pre, indent)
			}
			v := t.expr(call.Args[0], pre, indent)
			if to == "Flt" && isFloat32Type(toT) {
				return "fRound32(" + v + ")"
			}
			return v
		}
	}
	if out, done := t.conversion(call, pre, indent); done {
		return out
	}
	if t.nopanicOn() {
		if bad := t.nopanicCallee(call); bad != "" {
			t.errorf(call.GetSpan(), "nopanic %s calls %s, which is not nopanic", t.nopanicWho(), bad)
			return "0"
		}
	}
	own := t.npifAtCall
	t.npifAtCall = true // checked above; the assert goes before the call line
	name, args, ok := t.callTarget(call, pre, indent)
	t.npifAtCall = own
	if !ok {
		return "0"
	}
	// A call into this package carries the callee's need for the
	// package's own state up to the caller.
	if t.declared[name] {
		t.noteOwnCall(name)
		t.noteCalleeGlobalFields(call, name)
	}
	if (name == "coinsort_SortByBalance" || name == "coinsort_SortBy") && (t.declared["validCoins"] || t.pure["validCoins"]) {
		t.errorf(call.GetSpan(), "in-place sorting of chain.Coins via coinsort is unsupported while chain/banker models validCoins as pure over the slice")
		return "0"
	}
	t.bankerCallAssert(name, args, call, pre, indent)
	// A pure function is a Viper function: it is an expression, so it needs
	// no temporary, and a pure caller stays pure. A clause-declared foreign
	// function is pure only in a clause: a body call still promises nothing,
	// so it takes the opaque path and forgets what it may write.
	if t.pure[name] && !t.noContract[name] {
		return fmt.Sprintf("%s(%s)", name, strings.Join(args, ", "))
	}
	// A call that returns nothing is a statement, not a value: Viper rejects
	// an assignment whose right-hand side has no results.
	if n, known := t.results[name]; known && n == 0 {
		t.beforeCall(call, name, args, pre, indent)
		*pre = append(*pre, fmt.Sprintf("%s%s(%s)", indent, name, strings.Join(args, ", ")))
		t.afterCall(call, name, nil, pre, indent)
		return ""
	}
	res := t.emitCall(call, name, args, pre, indent)[0]
	if name == "gno0p9_realm_Sub" && t.pure["bpkgaddr"] {
		t.declareFrameHelp("frameIsSub")
		*pre = append(*pre, fmt.Sprintf("%sinhale frameIsSub(%s)", indent, res))
	}
	return res
}

// frameInferred: a NON-crossing function or method that crosses with a realm
// value it received as a plain parameter gets an inferred precondition that
// the value is the topmost crossing frame's cur (T120). A crossing function
// keeps its in-body assertion instead.
func (t *translator) frameInferred(fd *gnolang.FuncDecl) []string {
	if !t.frameMode() || fd.Body == nil {
		return nil
	}
	crossing := len(fd.Type.Params) > 0 && isRealmType(t.ti.at(fd.Type.Params[0].Type.GetSpan()))
	if crossing {
		return nil
	}
	realmParams := map[string]bool{}
	var order []string
	for _, p := range fd.Type.Params {
		if string(p.Name) == "" || string(p.Name) == "_" {
			continue
		}
		if isRealmType(t.ti.at(p.Type.GetSpan())) {
			realmParams[string(p.Name)] = true
			order = append(order, string(p.Name))
		}
	}
	if len(realmParams) == 0 {
		return nil
	}
	crossed := map[string]bool{}
	gnolang.Transcribe(fd, func(ns []gnolang.Node, ft gnolang.TransField, idx int,
		n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
		if stage != gnolang.TRANS_ENTER {
			return n, gnolang.TRANS_CONTINUE
		}
		switch x := n.(type) {
		case *gnolang.FuncLitExpr:
			return n, gnolang.TRANS_SKIP // the literal is lifted and checked on its own
		case *gnolang.CallExpr:
			if t.ti.builtin(x.Func) == "cross" && len(x.Args) == 1 {
				if arg, ok := x.Args[0].(*gnolang.NameExpr); ok && realmParams[string(arg.Name)] {
					crossed[string(arg.Name)] = true
				}
			}
		default:
			unlisted(n, 0) // with no rule added, the check at the cross fails to prove
		}
		return n, gnolang.TRANS_CONTINUE
	})
	var out []string
	for _, p := range order {
		if !crossed[p] {
			continue
		}
		out = append(out, fmt.Sprintf("requires frameOf(%s) == %s // inferred: cross(%s) inside", ident(p), t.top, p))
		if t.frameReq == nil {
			t.frameReq = map[string][]string{}
		}
		t.frameReq[gnoDisplayName(fd)] = append(t.frameReq[gnoDisplayName(fd)], fmt.Sprintf("frameOf(%s) == %s", ident(p), t.top))
	}
	return out
}

// frameInferredLit is frameInferred for a lifted closure literal: a literal
// with a realm-typed parameter or a captured realm that it crosses gets the
// same inferred precondition a named non-crossing function gets, so the
// in-body cross assert is discharged by the caller's frame id. realmExpr
// maps each realm-valued Gno name to the Viper expression the lifted body
// reads it as (a parameter name, or a closure-environment field).
func (t *translator) frameInferredLit(x *gnolang.FuncLitExpr, name, topName string, tag int, realmOrder []string, realmExpr map[string]string) []string {
	if !t.frameMode() || x.Body == nil || len(realmOrder) == 0 {
		return nil
	}
	crossed := map[string]bool{}
	gnolang.Transcribe(x, func(ns []gnolang.Node, ft gnolang.TransField, idx int,
		n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
		if stage != gnolang.TRANS_ENTER {
			return n, gnolang.TRANS_CONTINUE
		}
		switch y := n.(type) {
		case *gnolang.FuncLitExpr:
			if y != x {
				return n, gnolang.TRANS_SKIP
			}
		case *gnolang.CallExpr:
			if t.ti.builtin(y.Func) == "cross" && len(y.Args) == 1 {
				if arg, ok := y.Args[0].(*gnolang.NameExpr); ok && realmExpr[string(arg.Name)] != "" {
					crossed[string(arg.Name)] = true
				}
			}
		default:
			unlisted(n, 0) // with no rule added, the check at the cross fails to prove
		}
		return n, gnolang.TRANS_CONTINUE
	})
	var out []string
	for _, p := range realmOrder {
		if !crossed[p] {
			continue
		}
		expr := realmExpr[p]
		if strings.HasPrefix(expr, envParam+".") {
			// A captured realm is read out of the closure env, so the
			// precondition has to unfold ClosureEnv(fval) first; otherwise
			// the in-body assert has nothing to stand on (T120).
			out = append(out, fmt.Sprintf("requires unfolding ClosureEnv(%s) in frameOf(%s) == %s // inferred: cross(%s) inside", envParam, expr, topName, p))
			if t.frameReq == nil {
				t.frameReq = map[string][]string{}
			}
			t.frameReq[name] = append(t.frameReq[name], fmt.Sprintf("unfolding ClosureEnv(%s) in frameOf(%s) == %s", envParam, expr, topName))
			if sig, ok := nonNil(t.ti.at(x.GetSpan())).(*types.Signature); ok {
				if key := t.fnvalueKey(sig); key != "" {
					if t.fnvalueReq[key] == nil {
						t.fnvalueReq[key] = map[int][]string{}
					}
					t.fnvalueReq[key][tag] = append(t.fnvalueReq[key][tag], fmt.Sprintf("unfolding ClosureEnv(%s) in frameOf(%s)", envParam, expr))
				}
			}
			continue
		}
		out = append(out, fmt.Sprintf("requires frameOf(%s) == %s // inferred: cross(%s) inside", expr, topName, p))
		if t.frameReq == nil {
			t.frameReq = map[string][]string{}
		}
		t.frameReq[name] = append(t.frameReq[name], fmt.Sprintf("frameOf(%s) == %s", expr, topName))
	}
	return out
}

// crossCall translates the `cross(r)` builtin: the callee gets a FRESH realm
// value in its own frame, whose previous is a copy of r's fields (never r, so
// never current); the caller's top must be r's own frame (gnoprove-realms.md §2).
func (t *translator) crossCall(call *gnolang.CallExpr, pre *[]string, indent string) string {
	if len(call.Args) == 0 {
		return "0"
	}
	arg := t.expr(call.Args[0], pre, indent)
	if len(call.Args) != 1 {
		return arg
	}
	t.declareFrameOf()
	t.declareFrameHelp("framePrev")
	t.declareFrameHelp("frameRealmAddr")
	*pre = append(*pre, fmt.Sprintf("%sassert frameOf(%s) == %s // cross: %s", indent, arg, t.top, crossCheckMsg))
	f, newcur, prev := t.fresh("Int"), t.fresh("Ref"), t.fresh("Ref")
	for _, v := range []struct{ name, typ string }{{f, "Int"}, {newcur, "Ref"}, {prev, "Ref"}} {
		t.locals[v.name] = true
		if v.typ == "Ref" {
			t.noteLocal(v.name, t.ti.at(call.Args[0].GetSpan()), nil)
		}
		*pre = append(append(*pre, fmt.Sprintf("%svar %s: %s", indent, v.name, v.typ)), t.another(v.name, v.typ, indent)...)
	}
	*pre = append(*pre,
		fmt.Sprintf("%sinhale frameOf(%s) == %s", indent, newcur, f),
		fmt.Sprintf("%sinhale framePrev(%s) == %s // cross: %s's previous realm, a copy of r's fields and not r", indent, f, prev, newcur),
		fmt.Sprintf("%sinhale frameRealmPath(%s) == frameRealmPath(%s) && frameRealmAddr(%s) == frameRealmAddr(%s)", indent, prev, arg, prev, arg),
		fmt.Sprintf("%sinhale frameIsUserRun(%s) == frameIsUserRun(%s) && framePrev(frameOf(%s)) == framePrev(frameOf(%s))", indent, prev, arg, prev, arg),
	)
	return newcur
}

// validCoinsPremise is the keeper's IsValid refusal; the native banker's
// panic is not recoverable in Gno, so it stays allowlisted.
const validCoinsPremise = "the keeper refuses an invalid amt before moving anything, so SendCoins requires validCoins(amt) (banker: valid coins)"

// bankerCallAssert emits the chain banker's own checks the model can name
// (chain/banker.spec). Each is the VM's panic, with the `// banker: ` note
// the scorer reads; only when the module is loaded does the name exist.
func (t *translator) bankerCallAssert(name string, args []string, call *gnolang.CallExpr, pre *[]string, indent string) {
	if !t.pure["bpkgaddr"] {
		return
	}
	switch name {
	case "banker_NewBanker":
		if len(args) == 2 {
			if t.frameMode() {
				t.declareFrameOf()
				*pre = append(*pre, fmt.Sprintf("%sassert frameOf(%s) == %s // banker: rlm must be the current realm", indent, args[1], t.top))
			}
			t.declareFrameHelp("frameIsSub")
			*pre = append(*pre, fmt.Sprintf("%sassert %s == 2 || !frameIsSub(%s) // banker: sub-realm only supports BankerTypeRealmSend", indent, args[0], args[1]))
		}
	case "banker_Banker_SendCoins":
		if len(args) == 4 {
			*pre = append(*pre, fmt.Sprintf("%sassert %s == bpkgaddr(%s) // banker: from must be the banker's realm", indent, args[1], args[0]))
			if !slices.Contains(t.premises, validCoinsPremise) {
				t.premises = append(t.premises, validCoinsPremise)
			}
		}
	case "banker_Banker_IssueCoin", "banker_Banker_RemoveCoin":
		if len(args) == 4 {
			if len(call.Args) >= 2 {
				t.issueDenomFact(call.Args[1], args, pre, indent)
			}
			*pre = append(*pre, fmt.Sprintf("%sassert validIssueDenom(bpkgpath(%s), %s) // banker: invalid denom", indent, args[0], args[2]))
		}
	case "banker_Banker_GetCoin":
		if len(args) == 3 {
			if len(call.Args) >= 2 {
				t.literalDenomFact(call.Args[1], args[2], pre, indent)
			}
			*pre = append(*pre, fmt.Sprintf("%sassert validDenom(%s) // banker: invalid denom", indent, args[2]))
		}
	case "banker_Banker_TotalCoin":
		if len(args) == 2 {
			if len(call.Args) >= 1 {
				t.literalDenomFact(call.Args[0], args[1], pre, indent)
			}
			*pre = append(*pre, fmt.Sprintf("%sassert validDenom(%s) // banker: invalid denom", indent, args[1]))
		}
	}
}

// literalDenomFact decides a literal denom at translation time with the
// chain's own rule, so GetCoin(addr, "ugnot") verifies and an invalid
// literal such as "UPPERCASE" fails on the banker: invalid denom assertion.
func (t *translator) literalDenomFact(e gnolang.Expr, arg string, pre *[]string, indent string) {
	text, ok := t.stringLiteralText(e)
	if !ok {
		return
	}
	t.emitDenomFact(text, arg, pre, indent)
}

// emitDenomFact inhales validDenom (or its negation) for one literal denom,
// decided at translation time with the chain's own rule. Only emitted when
// validDenom is declared (chain/banker module loaded), and never inhales
// !validDenom for realm-issued `/...:...` denoms whose validity depends on the
// realm path format.
func (t *translator) emitDenomFact(text, arg string, pre *[]string, indent string) {
	if !t.declared["validDenom"] {
		return
	}
	if validBaseDenom(text) {
		*pre = append(*pre, fmt.Sprintf("%sinhale validDenom(%s) // %q: valid by the chain's rule", indent, arg, text))
		return
	}
	if looksLikeRealmDenom(text) {
		return
	}
	*pre = append(*pre, fmt.Sprintf("%sinhale !validDenom(%s) // %q: invalid by the chain's rule", indent, arg, text))
}

func looksLikeRealmDenom(s string) bool {
	return strings.HasPrefix(s, "/") && strings.Contains(s, ":")
}

// coinDenomFacts inhales validDenom for every literal denom of a chain.Coins
// literal, and strLt for each sorted pair, so SendCoins' validity clauses
// are decidable at the literal. It also inhales validCoins(tmp) or its
// negation, decided at translation time from the literal's denoms and amounts.
func (t *translator) coinDenomFacts(x *gnolang.CompositeLitExpr, typ *types.Slice, tmp string, eltAt []gnolang.Expr, values []string, pre *[]string, indent string) {
	if gnoTypeString(x.Type) != "chain.Coins" {
		return
	}
	if !t.declared["validCoins"] && !t.declared["validDenom"] {
		return
	}
	st, ok := nonNil(typ.Elem()).Underlying().(*types.Struct)
	if !ok {
		return
	}
	coinKey := t.structKeyOf(typ.Elem())
	if coinKey == "" {
		return
	}
	denomIdx, amountIdx := -1, -1
	for i := 0; i < st.NumFields(); i++ {
		switch st.Field(i).Name() {
		case "Denom":
			denomIdx = i
		case "Amount":
			amountIdx = i
		}
	}
	if denomIdx < 0 || amountIdx < 0 {
		return
	}
	type denomFact struct{ text, term string }
	type amountFact struct {
		term     string
		constant bool
		val      int64
	}
	var denoms []denomFact
	var amounts []amountFact
	denomsOK := true
	hasRealmDenom := false
	hasNonConst := false
	for idx, el := range eltAt {
		if el == nil {
			// Sparse keyed literal left a zero Coin{"", 0}, which is always invalid.
			denomsOK = false
			continue
		}
		de, ok := coinLiteralDenom(el, denomIdx)
		if !ok {
			return
		}
		text, ok := t.stringLiteralText(de)
		if !ok {
			return
		}
		if _, ok := coinLiteralAmountExpr(el, amountIdx); !ok {
			return
		}
		if looksLikeRealmDenom(text) {
			hasRealmDenom = true
			if len(denoms) > 0 && denoms[len(denoms)-1].text >= text {
				denomsOK = false
			}
		} else if !validBaseDenom(text) || (len(denoms) > 0 && denoms[len(denoms)-1].text >= text) {
			denomsOK = false
		}
		af := amountFact{term: t.fieldTermFromADT(values[idx], coinKey, amountIdx, "Amount")}
		if n, ok := coinLiteralAmount(el, amountIdx); ok {
			af.constant = true
			af.val = n
		} else {
			hasNonConst = true
		}
		dTerm := t.fieldTermFromADT(values[idx], coinKey, denomIdx, "Denom")
		denoms = append(denoms, denomFact{text, dTerm})
		amounts = append(amounts, af)
	}
	for _, d := range denoms {
		t.emitDenomFact(d.text, d.term, pre, indent)
	}
	for i := 0; i < len(denoms); i++ {
		for j := i + 1; j < len(denoms); j++ {
			if denoms[i].text < denoms[j].text {
				*pre = append(*pre, fmt.Sprintf("%sinhale strLt(%s, %s) // %q < %q", indent, denoms[i].term, denoms[j].term, denoms[i].text, denoms[j].text))
			}
		}
	}
	if !t.declared["validCoins"] {
		return
	}
	if !denomsOK {
		*pre = append(*pre, fmt.Sprintf("%sinhale !validCoins(%s) // invalid by the literal's denoms or amounts", indent, tmp))
		return
	}
	if hasRealmDenom {
		// Realm-issued denom validity is not decided syntactically here:
		// avoid inhaling either validCoins or !validCoins unconditionally.
		return
	}
	if !hasNonConst {
		valid := true
		for _, a := range amounts {
			if a.val <= 0 {
				valid = false
			}
		}
		fact, why := "validCoins", "valid by the literal's denoms and amounts"
		if !valid {
			fact, why = "!validCoins", "invalid by the literal's denoms or amounts"
		}
		*pre = append(*pre, fmt.Sprintf("%sinhale %s(%s) // %s", indent, fact, tmp, why))
		return
	}
	var conds []string
	for _, a := range amounts {
		if a.constant {
			if a.val > 0 {
				conds = append(conds, "true")
			} else {
				conds = append(conds, "false")
			}
			continue
		}
		conds = append(conds, fmt.Sprintf("%s > 0", a.term))
	}
	*pre = append(*pre, fmt.Sprintf("%sinhale validCoins(%s) == (%s) // valid when every amount is positive", indent, tmp, strings.Join(conds, " && ")))
}

// coinLiteralDenom reads the Denom field of one chain.Coin literal, or says
// no when the element is not a constant struct literal.
func coinLiteralDenom(e gnolang.Expr, denomIdx int) (gnolang.Expr, bool) {
	cv, ok := e.(*gnolang.CompositeLitExpr)
	if !ok {
		return nil, false
	}
	next := 0
	for _, kv := range cv.Elts {
		idx := next
		if kv.Key != nil {
			name, ok := kv.Key.(*gnolang.NameExpr)
			if !ok {
				return nil, false
			}
			if string(name.Name) != "Denom" {
				next++
				continue
			}
			idx = denomIdx
		}
		if idx == denomIdx {
			return kv.Value, true
		}
		next++
	}
	return nil, false
}

// coinLiteralAmountExpr reads the Amount field expression of one chain.Coin
// literal, or says no when the element is not a constant struct literal.
func coinLiteralAmountExpr(e gnolang.Expr, amountIdx int) (gnolang.Expr, bool) {
	cv, ok := e.(*gnolang.CompositeLitExpr)
	if !ok {
		return nil, false
	}
	next := 0
	for _, kv := range cv.Elts {
		idx := next
		if kv.Key != nil {
			name, ok := kv.Key.(*gnolang.NameExpr)
			if !ok {
				return nil, false
			}
			if string(name.Name) != "Amount" {
				next++
				continue
			}
			idx = amountIdx
		}
		if idx == amountIdx {
			return kv.Value, true
		}
		next++
	}
	return nil, false
}

// coinLiteralAmount reads the Amount field of one chain.Coin literal as an
// int64, or says no when the amount is not a constant literal.
func coinLiteralAmount(e gnolang.Expr, amountIdx int) (int64, bool) {
	ae, ok := coinLiteralAmountExpr(e, amountIdx)
	if !ok {
		return 0, false
	}
	lit, ok := ae.(*gnolang.BasicLitExpr)
	if !ok {
		return 0, false
	}
	n, err := strconv.ParseInt(strings.TrimSpace(lit.Value), 0, 64)
	if err != nil {
		return 0, false
	}
	return n, true
}

// stringLiteralText reports the compile-time string of a literal denom.
func (t *translator) stringLiteralText(e gnolang.Expr) (string, bool) {
	switch x := e.(type) {
	case *gnolang.BasicLitExpr:
		if strings.HasPrefix(x.Value, `"`) || strings.HasPrefix(x.Value, "`") {
			return unquoteString(x.Value), true
		}
	case *gnolang.ConstExpr, *gnolang.NameExpr:
		if v := t.constantAt(x.GetSpan()); v != nil && v.Kind() == constant.String {
			return constant.StringVal(v), true
		}
	default:
		unlisted(e, 0) // false: nothing is said about the coin's name
	}
	return "", false
}

// issueDenomFact emits the chain's assertCoinDenom facts for an IssueCoin or
// RemoveCoin denom written "/" ++ path ++ ":" ++ base: the base's validity at
// translation time, the equality tying the actual denom to the banker's own
// path, and the prefixed-validity assert the validIssueDenomPrefixed axiom
// proves. A denom of another shape keeps the single validIssueDenom assert.
func (t *translator) issueDenomFact(e gnolang.Expr, args []string, pre *[]string, indent string) {
	base, ok := t.issueDenomBase(e)
	if !ok {
		return
	}
	baseTerm := t.expr(base, pre, indent)
	baseText := unquoteString(base.Value)
	fact, why := "validBaseDenom", "valid by the chain's rule"
	if !validBaseDenom(baseText) {
		fact, why = "!validBaseDenom", "invalid by the chain's rule"
	}
	*pre = append(*pre, fmt.Sprintf("%sinhale %s(%s) // %q: %s", indent, fact, baseTerm, baseText, why))
	shaped := fmt.Sprintf("((Seq(47) ++ bpkgpath(%s)) ++ Seq(58)) ++ %s", args[0], baseTerm)
	*pre = append(*pre, fmt.Sprintf("%sassert %s == %s", indent, args[2], shaped))
	*pre = append(*pre, fmt.Sprintf("%sassert validIssueDenom(bpkgpath(%s), %s) // banker: invalid denom", indent, args[0], shaped))
}

// issueDenomBase reports the base literal of a denom concatenation of the
// chain's own shape "/" ++ path ++ ":" ++ base, if the source is one.
func (t *translator) issueDenomBase(e gnolang.Expr) (*gnolang.BasicLitExpr, bool) {
	var operands []gnolang.Expr
	var flatten func(gnolang.Expr) bool
	flatten = func(x gnolang.Expr) bool {
		if b, ok := x.(*gnolang.BinaryExpr); ok && b.Op == gnolang.ADD {
			return flatten(b.Left) && flatten(b.Right)
		}
		operands = append(operands, x)
		return true
	}
	if !flatten(e) || len(operands) < 3 {
		return nil, false
	}
	lit := func(x gnolang.Expr, want string) bool {
		b, ok := x.(*gnolang.BasicLitExpr)
		return ok && unquoteString(b.Value) == want
	}
	if !lit(operands[0], "/") || !lit(operands[len(operands)-2], ":") {
		return nil, false
	}
	base, ok := operands[len(operands)-1].(*gnolang.BasicLitExpr)
	if !ok {
		return nil, false
	}
	if !strings.HasPrefix(base.Value, `"`) && !strings.HasPrefix(base.Value, "`") {
		return nil, false
	}
	return base, true
}

// validBaseDenom applies the chain's isValidBaseDenom: 3..16 bytes, a
// lowercase letter first, then lowercase letters or digits; native ugnot.
func validBaseDenom(s string) bool {
	if s == "ugnot" {
		return true
	}
	if len(s) < 3 || len(s) > 16 {
		return false
	}
	for i, b := range []byte(s) {
		if i == 0 {
			if b < 'a' || b > 'z' {
				return false
			}
			continue
		}
		if (b < 'a' || b > 'z') && (b < '0' || b > '9') {
			return false
		}
	}
	return true
}

// ledgerCall reports the chain/banker ledger method called at call, if any.
// NewBanker/NewReadonlyBanker mint a handle and touch no ledger, so they do
// not count. The ledger permission rule keys on the same names the body emits.
func (t *translator) ledgerCall(call *gnolang.CallExpr) string {
	if t.ti == nil || !t.ti.ok {
		return ""
	}
	fn, ok := call.Func.(*gnolang.SelectorExpr)
	if !ok {
		return ""
	}
	name := string(fn.Sel)
	switch name {
	case "SendCoins", "IssueCoin", "RemoveCoin", "GetCoin", "GetCoins", "TotalCoin":
	default:
		return ""
	}
	if t.ti.isPackage(fn.X.GetSpan()) {
		if obj := t.ti.externFuncAt(fn.GetSpan(), name); obj != nil && obj.Pkg() != nil && obj.Pkg().Path() == "chain/banker" {
			return name
		}
		return ""
	}
	if m := t.ti.methodOf(fn.GetSpan(), name); m != nil && m.Pkg() != nil && m.Pkg().Path() == "chain/banker" {
		return name
	}
	return ""
}

// ledgerUse reports whether fd's contract or body touches the bank ledger,
// and whether it writes it (full permission) rather than only reads it.
func (t *translator) ledgerUse(fd *gnolang.FuncDecl, author []string) (use, full bool) {
	if !t.declared["Bank"] {
		return false, false
	}
	writes := map[string]bool{"SendCoins": true, "IssueCoin": true, "RemoveCoin": true}
	if fd.Body != nil {
		gnolang.Transcribe(fd, func(ns []gnolang.Node, ft gnolang.TransField, idx int,
			n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
			if stage != gnolang.TRANS_ENTER {
				return n, gnolang.TRANS_CONTINUE
			}
			switch x := n.(type) {
			case *gnolang.FuncLitExpr:
				return n, gnolang.TRANS_SKIP // lifted and contracted on its own
			case *gnolang.CallExpr:
				if name := t.ledgerCall(x); name != "" {
					use = true
					full = full || writes[name]
				}
			default:
				unlisted(n, 0) // a use that is missed gets no ticket, so the proof fails
			}
			return n, gnolang.TRANS_CONTINUE
		})
	}
	if full {
		return true, true
	}
	for _, c := range author {
		if strings.Contains(c, "coinbal(") || strings.Contains(c, "coinTotal(") ||
			strings.Contains(c, "ugnot(") || strings.Contains(c, "sentUgnot(") {
			return true, false
		}
		if strings.Contains(c, "banker_Banker_SendCoins") ||
			strings.Contains(c, "banker_Banker_IssueCoin") ||
			strings.Contains(c, "banker_Banker_RemoveCoin") {
			return true, true
		}
		if strings.Contains(c, "banker_Banker_") {
			return true, false
		}
	}
	return use, full
}

// litLedgerUse reports whether a lifted function literal's body touches the
// chain/banker ledger directly or through a direct same-package call.
func (t *translator) litLedgerUse(body gnolang.Body) (use, full bool) {
	u, f := t.ledgerUse(&gnolang.FuncDecl{Body: body}, nil)
	use, full = u, f
	if full || len(t.pkgFiles) == 0 {
		return use, full
	}
	called := map[string]bool{}
	for _, s := range body {
		gnolang.Transcribe(s, func(_ []gnolang.Node, _ gnolang.TransField, _ int, n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
			if stage != gnolang.TRANS_ENTER {
				return n, gnolang.TRANS_CONTINUE
			}
			if _, isLit := n.(*gnolang.FuncLitExpr); isLit {
				return n, gnolang.TRANS_SKIP
			}
			if call, ok := n.(*gnolang.CallExpr); ok {
				if ne, ok := call.Func.(*gnolang.NameExpr); ok {
					called[string(ne.Name)] = true
				}
			}
			return n, gnolang.TRANS_CONTINUE
		})
	}
	if len(called) == 0 {
		return use, full
	}
	for _, fn := range t.pkgFiles {
		for _, d := range fn.Decls {
			fd, ok := d.(*gnolang.FuncDecl)
			if !ok || fd.IsMethod || !called[string(fd.Name)] {
				continue
			}
			cu, cf := t.ledgerUse(fd, nil)
			use = use || cu
			full = full || cf
		}
	}
	return use, full
}

// ledgerClauses returns the bank permission clauses a function whose contract
// or body touches the ledger gains, first so later ledger clauses are
// well-formed. Full share for a write, wildcard for a read, deduped against
// what the contract already holds.
func (t *translator) ledgerClauses(fd *gnolang.FuncDecl, author, contract []string) []string {
	use, full := t.ledgerUse(fd, author)
	if !use {
		return nil
	}
	share := "wildcard"
	if full {
		share = ""
	}
	var out []string
	for _, kind := range []string{"requires", "ensures"} {
		if holdsAccShare(contract, kind, "Bank()", share) {
			continue
		}
		if share == "" {
			out = append(out, kind+" acc(Bank())")
		} else {
			out = append(out, kind+" acc(Bank(), wildcard)")
		}
	}
	return out
}

// holdsAccShare reports whether any clause of kind grants at least share to loc.
func holdsAccShare(lines []string, kind, loc, share string) bool {
	want := shareRank(share)
	for _, l := range lines {
		if !strings.HasPrefix(l, kind) {
			continue
		}
		_, body, ok := splitClauseLine(l)
		if !ok {
			continue
		}
		accs, _ := splitAccBody(body)
		for _, a := range accs {
			if a.loc == loc && shareRank(a.share) >= want {
				return true
			}
		}
	}
	return false
}

// untoldWrite is a place of the package's state, or the coins, that a callback
// bound to contract may change and that a call running it does not give up.
func (t *translator) untoldWrite(contract string, lit []string) string {
	if contract == "" {
		return ""
	}
	for _, l := range lit {
		if kind, body, ok := splitClauseLine(l); ok && kind == "requires" {
			accs, _ := splitAccBody(body)
			for _, a := range accs {
				if (a.share == "" || a.share == "write") && (strings.Contains(a.loc, "globals()") || a.loc == "Bank()") &&
					!holdsAccShare(t.contractRan[contract], "requires", a.loc, "") {
					return strings.ReplaceAll(a.loc, "globals().glob_", "")
				}
			}
		}
	}
	return ""
}

// beforeCall and afterCall frame every emitted call line, so no call site
// can skip a step: the multi-value form once skipped the forget. A deferred
// call is the one exception (deferStmt): it runs at the exit, not here.
func (t *translator) beforeCall(call *gnolang.CallExpr, name string, args []string, pre *[]string, indent string) {
	t.entryOwes(call, name, args, pre, indent)
	t.lendEnv(call, name, args, pre, indent)
	t.invBefore(name, call, args, pre, indent)
	t.foreignWriteCall(call, args, pre, indent)
	t.ownVarStamp(call, pre, indent)
	t.npifCallAssert(call, name, args, pre, indent)
}

func (t *translator) afterCall(call *gnolang.CallExpr, name string, targets []string, post *[]string, indent string) {
	*post = append(*post, t.libStamps(call, targets, indent)...)
	*post = append(*post, t.ownedAfterCall(name, targets, indent)...)
	t.takeEnvBack(call, post, indent)
	t.havocAfter(name, call, post, indent)
	t.ranCallbacks(name, call, post, indent)
	t.reopenClosures(post, indent)
}

// ranCallbacks: a function with no body here may have run the callbacks it was
// handed, so its call is followed by one call through each one's contract.
func (t *translator) ranCallbacks(name string, call *gnolang.CallExpr, post *[]string, indent string) {
	if !t.runsParam[name] {
		return
	}
	for _, c := range uniq(slices.Sorted(maps.Values(t.paramContract[name]))) {
		through := c + "_call"
		t.noteOwnCall(through)
		t.invBefore(through, call, nil, post, indent)
		if ran := t.contractRan[c]; len(ran) > 0 {
			stub := "ran_" + c
			if t.extern[stub] == "" {
				t.extern[stub] = "// a library may have run a callback bound to " + c + "\nmethod " + stub + "()\n  " +
					strings.Join(dedupAccLocations(orderContract(t.addTreeFieldReads(ran))), "\n  ")
				t.externOrder = append(t.externOrder, stub)
			}
			*post = append(*post, indent+stub+"()")
		}
		t.havocAfter(through, call, post, indent)
	}
}

// emitCall hoists a call with results into temporaries, one per result.
func (t *translator) emitCall(call *gnolang.CallExpr, name string, args []string, pre *[]string, indent string) []string {
	tmp := t.escapeDerived(fmt.Sprintf("tmp%d", t.tmp))
	t.tmp++
	// What the callee was DECLARED to return wins. go/types may not know the
	// callee at all -- an assumed contract replaces a Gno declaration -- and
	// when the two disagree the temporary gets a type the call cannot fill.
	typ, declared := t.sigs[name]
	if !declared {
		typ = t.viperOf(t.ti.at(call.GetSpan()))
	}
	if typ == "" {
		typ = "Int"
	}
	t.types[tmp] = typ
	// Several results and nobody reading them: Viper still wants a target
	// for each one, so the extras get locals nobody reads.
	targets := []string{tmp}
	decls := []string{fmt.Sprintf("%svar %s: %s", indent, tmp, typ)}
	for i := 1; i < t.results[name]; i++ {
		extra := t.fresh("Ref")
		if v, ok := t.resultTypes[name]; ok && i < len(v) {
			t.types[extra] = v[i]
		} else if sig := t.ti.signatureAt(call.Func.GetSpan(), calleeName(call.Func)); sig != nil &&
			i < sig.Results().Len() && t.viperOf(sig.Results().At(i).Type()) != "" {
			// Read when f(g()) passes it on, so it needs g's own type.
			t.types[extra] = t.viperOf(sig.Results().At(i).Type())
		}
		decls = append(decls, fmt.Sprintf("%svar %s: %s", indent, extra, t.types[extra]))
		targets = append(targets, extra)
	}
	*pre = append(*pre, decls...)
	t.beforeCall(call, name, args, pre, indent)
	*pre = append(*pre, fmt.Sprintf("%s%s := %s(%s)", indent,
		strings.Join(targets, ", "), name, strings.Join(args, ", ")))
	t.afterCall(call, name, targets, pre, indent)
	// after this call's own forget: its results hold its postcondition (A9)
	if tv := t.ti.at(call.GetSpan()); tv != nil {
		if tup, ok := tv.(*types.Tuple); ok {
			for i := 0; i < tup.Len() && i < len(targets); i++ {
				t.noteRefTemp(targets[i], tup.At(i).Type())
			}
		} else {
			t.noteRefTemp(tmp, tv)
		}
	}
	return targets
}

// multiArg is g in f(g()) when g returns several values, which Go passes
// to f as that many arguments.
func (t *translator) multiArg(call *gnolang.CallExpr) (*gnolang.CallExpr, *types.Signature) {
	if len(call.Args) != 1 {
		return nil, nil
	}
	inner, ok := call.Args[0].(*gnolang.CallExpr)
	if !ok {
		return nil, nil
	}
	sig := t.ti.signatureAt(inner.Func.GetSpan(), calleeName(inner.Func))
	if sig == nil || sig.Results().Len() < 2 {
		return nil, nil
	}
	return inner, sig
}

// envObj is a closure whose captures a call through an unknown function
// value may reach: one this body made, or the literal's own `f`. field is
// a capture it holds half of while the closure is open.
type envObj struct{ obj, field string }

// sharedCell is a cell several literals capture, each env holding a share:
// ref names it (read before the envs go), field is what it holds.
type sharedCell struct{ ref, field string }

// sharedCells is what a lend must take besides the envs: the share of each
// shared cell this body holds outside them, or the call could not write it.
func (t *translator) sharedCells() []sharedCell {
	out := append([]sharedCell(nil), t.shared...)
	var names []string
	for name, k := range t.cellShare {
		if _, boxed := t.boxed[name]; boxed && k > 1 {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	for _, name := range names {
		out = append(out, sharedCell{t.cellName(name), t.boxed[name]})
	}
	// A box several literals capture is shared field by field: each field is
	// a location the sibling environments hold a share of. Inside a literal
	// the box is its own env field, not cellName, so nothing is lent there.
	var boxes []string
	for name, k := range t.cellShare {
		if k <= 1 {
			continue
		}
		if _, boxed := t.boxedStruct[name]; boxed {
			if _, inLit := t.boxCell[name]; !inLit {
				boxes = append(boxes, name)
			}
		}
	}
	sort.Strings(boxes)
	for _, name := range boxes {
		key := t.boxedStruct[name]
		owner := t.heapOwner(key)
		t.heapFieldsFor(owner, t.structType[key], noSpan)
		for _, f := range t.fields[key] {
			out = append(out, sharedCell{t.cellName(name), owner + "_" + f.name})
		}
	}
	return out
}

// lendEnv and takeEnvBack bracket a call to an uncontracted stub with
// markers; expandLends fills them in once the body's closures are known.
// An argument read from a lent closure is read before it goes.
func (t *translator) lendEnv(call *gnolang.CallExpr, name string, args []string, pre *[]string, indent string) {
	// A contract-less call may write through its arguments: forget what they
	// reach after it. The reach's captures read the pre-lend value of a cell
	// the frame-exhale below re-aims, so walk it (and take the captures) here,
	// before the lend, and let havocAfter use the pre-walked locations.
	if (t.noContract[name] || t.sibling[name] || t.assumedSib[name] || t.mutatesArgs[name]) && !t.isPrimitiveUfmtCall(name, call) {
		if locs, caps := t.foreignArgLocs(call, t.noContract[name] || t.mutatesArgs[name]); len(locs) > 0 {
			if t.argLocs == nil {
				t.argLocs = map[*gnolang.CallExpr][]string{}
			}
			t.argLocs[call] = locs
			emitCaps(pre, indent, caps)
		}
	}
	n, ok := t.envCall[call]
	runLit := t.mayRunLiteral(call, name) && len(t.sharedCells()) > 0
	re := t.frameMayEscape() && t.reentryCall(name, call)
	if !ok && (runLit || re) {
		// A contracted call, or one handed a function value, may run a
		// literal sharing a cell: its siblings and leftover shares go too,
		// except a closure passed in, which the callee requires. A re-entry
		// point lends what left the frame (exposed.go).
		t.lends++
		n, ok = t.lends, true
		t.envCall[call] = n
		skip := map[string]bool{}
		for i, a := range args {
			if t.calleeConsumesClosureEnv(name, call, i) {
				skip[a] = true
			}
		}
		if t.lendSkip == nil {
			t.lendSkip = map[int]map[string]bool{}
		}
		t.lendSkip[n] = skip
		if t.lendKind == nil {
			t.lendKind = map[int]lendKind{}
		}
		t.lendKind[n] = lendKind{runLit: runLit, re: re, stub: strings.Contains(t.extern[name], "promises nothing"), call: call}
	}
	if !ok {
		return
	}
	k, has := t.lendKind[n]
	runLitLend := !has || k.runLit
	for i, a := range args {
		typ := "Ref"
		if !runLitLend {
			// a re-entry lend: only what is read through a closure env of this body
			if typ = t.lendArgType(call, args, i); typ == "" {
				continue
			}
		} else if i > 0 && i-1 < len(call.Args) {
			// The function-value trampoline leads with fval and the ghost top
			// is last, so the Gno argument behind the i-th rendered argument
			// is call.Args[i-1], and the trailing top never supplies a type.
			typ = t.viperOf(t.ti.at(call.Args[i-1].GetSpan()))
		}
		// An interface argument is rendered boxed: its value is a Ref, not the
		// operand's own type (T245: a lifted literal's ufmt call).
		if strings.HasPrefix(a, "box") || (strings.HasPrefix(a, "(") && strings.Contains(a, "nilBox_")) {
			typ = "Ref"
		}
		if !strings.Contains(a, ".") || typ == "" {
			continue
		}
		tmp := t.fresh(typ)
		*pre = append(*pre, fmt.Sprintf("%svar %s: %s", indent, tmp, typ), fmt.Sprintf("%s%s := %s", indent, tmp, a))
		args[i] = tmp
	}
	*pre = append(*pre, fmt.Sprintf("%s@@lend %d", indent, n))
}

func atoiOr(s string) int {
	n, _ := strconv.Atoi(strings.TrimSpace(s))
	return n
}

// mayRunLiteral: a call through a contract, or with a function value among
// its arguments.
func (t *translator) mayRunLiteral(call *gnolang.CallExpr, name string) bool {
	if c, ok := strings.CutSuffix(name, "_call"); ok && t.contractParams[c] != nil {
		return true
	}
	for _, a := range call.Args {
		if _, fn := nonNil(t.ti.at(a.GetSpan())).(*types.Signature); fn {
			return true
		}
	}
	return false
}

func (t *translator) takeEnvBack(call *gnolang.CallExpr, pre *[]string, indent string) {
	if n, ok := t.envCall[call]; ok {
		delete(t.envCall, call)
		*pre = append(*pre, fmt.Sprintf("%s@@back %d", indent, n))
	}
}

// calleeConsumesClosureEnv reports whether callee `name` requires
// `ClosureEnv(param_i)` for its i-th rendered Viper argument, so the caller
// must keep that closure folded (not exhale it in lendEnv) to satisfy the
// callee's precondition. Any other argument (such as an uncontracted `func()`
// parameter of `contract Runner(fn func())` or a stub) is NOT consumed by the
// callee, so lendEnv must exhale and re-inhale its ClosureEnv across the call.
func (t *translator) calleeConsumesClosureEnv(name string, call *gnolang.CallExpr, i int) bool {
	if i == 0 && strings.HasSuffix(name, "_call") {
		return true
	}
	if pm := t.paramContract[name]; len(pm) > 0 {
		argIdx := i
		if call != nil {
			if sel, ok := call.Func.(*gnolang.SelectorExpr); ok && !t.ti.isPackage(sel.X.GetSpan()) && t.ti.methodOf(sel.GetSpan(), string(sel.Sel)) != nil {
				argIdx = i - 1
			}
		}
		if argIdx >= 0 && pm[argIdx] != "" {
			return true
		}
	}
	if decl := t.extern[name]; decl != "" && strings.Contains(decl, "ClosureEnv(") {
		head := strings.SplitN(decl, "\n", 2)[0]
		if open := strings.IndexByte(head, '('); open >= 0 {
			if cl := closeParen(head, open+1); cl > open {
				ps := splitViperList(head[open+1 : cl-1])
				if i >= 0 && i < len(ps) {
					if pname, _, ok := strings.Cut(ps[i], ":"); ok {
						pname = strings.TrimSpace(pname)
						if pname != "" && strings.Contains(decl, "ClosureEnv("+pname+")") {
							return true
						}
					}
				}
			}
		}
	}
	return false
}

// expandLends gives every closure the body made to each stub call and takes
// it back unknown. Per closure and path: folded first if open (it holds the
// capture but not the predicate), skipped if not held at all.
func (t *translator) expandLends(body string) string {
	if !strings.Contains(body, "@@lend ") {
		return body
	}
	guards := map[string][][2]string{}
	shared := t.sharedCells()
	held := map[string][][2]string{}  // per marker: the cell ref and share it lent
	cellHeld := map[string][]string{} // per marker: the share of each escaped slot
	var out []string
	for _, line := range strings.Split(body, "\n") {
		trimmed := strings.TrimLeft(line, " ")
		indent := line[:len(line)-len(trimmed)]
		switch {
		case strings.HasPrefix(trimmed, "@@lend "):
			n := atoiOr(strings.TrimPrefix(trimmed, "@@lend "))
			lend := t.lentAt(n)
			var hs [][2]string
			for _, c := range lend.shared(shared) {
				ref, share := t.fresh("Ref"), t.fresh("Perm")
				hs = append(hs, [2]string{ref, share})
				out = append(out, fmt.Sprintf("%svar %s: Ref", indent, ref), fmt.Sprintf("%svar %s: Perm", indent, share))
				if strings.Contains(c.ref, ".") {
					out = append(out, fmt.Sprintf("%sif (perm(%s) > none) {", indent, c.ref),
						fmt.Sprintf("%s  %s := %s", indent, ref, c.ref), fmt.Sprintf("%s}", indent))
				} else {
					out = append(out, fmt.Sprintf("%s%s := %s", indent, ref, c.ref))
				}
			}
			var gs [][2]string
			for _, e := range t.envObjs {
				if !lend.objs[e.obj] {
					gs = append(gs, [2]string{})
					continue
				}
				open, lent := t.fresh("Bool"), t.fresh("Bool")
				gs = append(gs, [2]string{open, lent})
				out = append(out,
					fmt.Sprintf("%svar %s: Bool", indent, open),
					fmt.Sprintf("%svar %s: Bool", indent, lent),
					fmt.Sprintf("%s%s := perm(ClosureEnv(%s)) == none && perm(%s.%s) >= 1/2", indent, open, e.obj, e.obj, e.field),
					fmt.Sprintf("%sif (%s) {", indent, open),
					fmt.Sprintf("%s  fold ClosureEnv(%s)", indent, e.obj),
					fmt.Sprintf("%s}", indent),
					fmt.Sprintf("%s%s := perm(ClosureEnv(%s)) > none", indent, lent, e.obj),
					fmt.Sprintf("%sif (%s) {", indent, lent),
					fmt.Sprintf("%s  exhale ClosureEnv(%s)", indent, e.obj),
					fmt.Sprintf("%s}", indent))
			}
			for i, c := range lend.shared(shared) {
				out = append(out,
					fmt.Sprintf("%s%s := perm(%s.%s)", indent, hs[i][1], hs[i][0], c.field),
					fmt.Sprintf("%sexhale acc(%s.%s, %s)", indent, hs[i][0], c.field, hs[i][1]))
			}
			var cs []string
			for _, c := range lend.cells {
				if strings.HasPrefix(c.loc, quantPrefix) || strings.Count(c.loc, ".") > 1 {
					cs = append(cs, "")
					continue
				}
				h := t.fresh("Perm")
				cs = append(cs, h)
				out = append(out, fmt.Sprintf("%svar %s: Perm", indent, h), fmt.Sprintf("%s%s := perm(%s)", indent, h, c.loc),
					fmt.Sprintf("%sexhale acc(%s, %s) // %s's address left the frame: a re-entry may write it", indent, c.loc, h, c.gno))
			}
			guards[strings.TrimPrefix(trimmed, "@@lend ")] = gs
			held[strings.TrimPrefix(trimmed, "@@lend ")] = hs
			cellHeld[strings.TrimPrefix(trimmed, "@@lend ")] = cs
		case strings.HasPrefix(trimmed, "@@back "):
			n := atoiOr(strings.TrimPrefix(trimmed, "@@back "))
			lend := t.lentAt(n)
			var complexCells []string
			for i, c := range lend.cells {
				h := cellHeld[strings.TrimPrefix(trimmed, "@@back ")][i]
				if h == "" {
					complexCells = append(complexCells, c.loc)
					continue
				}
				out = append(out, fmt.Sprintf("%sinhale acc(%s, %s)", indent, c.loc, h))
				for _, f := range t.arrayLenFacts(c.loc, c.typ) {
					out = append(out, fmt.Sprintf("%sif (perm(%s) > none) { inhale %s }", indent, c.loc, f))
				}
			}
			if len(complexCells) > 0 {
				var cpre []string
				t.havocLocList(complexCells, nil, &cpre, indent, "an escaped receiver or address left the frame: a re-entry may write it")
				out = append(out, cpre...)
			}
			for i, h := range held[strings.TrimPrefix(trimmed, "@@back ")] {
				sh := lend.shared(shared)
				out = append(out, fmt.Sprintf("%sinhale acc(%s.%s, %s)", indent, h[0], sh[i].field, h[1]))
			}
			gs := guards[strings.TrimPrefix(trimmed, "@@back ")]
			for i, e := range t.envObjs {
				if i >= len(gs) {
					break
				}
				if gs[i][0] == "" {
					continue // passed to the callee, not lent
				}
				out = append(out,
					fmt.Sprintf("%sif (%s) {", indent, gs[i][1]),
					fmt.Sprintf("%s  inhale ClosureEnv(%s)", indent, e.obj),
					fmt.Sprintf("%s}", indent),
					fmt.Sprintf("%sif (%s) {", indent, gs[i][0]),
					fmt.Sprintf("%s  unfold ClosureEnv(%s)", indent, e.obj),
					fmt.Sprintf("%s}", indent))
			}
		default:
			out = append(out, line)
		}
	}
	return strings.Join(out, "\n")
}

// reopenClosures takes back what a closure captured. A literal made for one
// call is dead once it returns, so opening it hands the captures back to the
// caller -- which is what lets a function that lent out a callback still
// promise to return it.
func (t *translator) reopenClosures(pre *[]string, indent string) {
	for _, obj := range t.closeAfter {
		if t.claimEnvs[obj] {
			*pre = append(*pre, strings.TrimSuffix(t.reopenEnv(obj, indent), "\n"))
			continue
		}
		*pre = append(*pre, fmt.Sprintf("%sunfold ClosureEnv(%s)", indent, obj))
	}
	t.closeAfter = nil
}

// reopenEnv opens obj where it is still folded. After an opaque call one whose
// contract said what a field holds comes back as ClosureOwn, without that.
func (t *translator) reopenEnv(obj, indent string) string {
	s := fmt.Sprintf("%sif (perm(ClosureEnv(%s)) > none) {\n%s  unfold ClosureEnv(%s)\n%s}\n", indent, obj, indent, obj, indent)
	if t.claimEnvs[obj] {
		s += strings.ReplaceAll(s, "ClosureEnv(", "ClosureOwn(")
	}
	return s
}

// reopenOnEveryPath reopens, after a branching statement, each closure that
// was pending before it and was reopened on some path only: the paths that
// made no call still hold it folded.
func (t *translator) reopenOnEveryPath(pending []string, indent string) string {
	var b strings.Builder
	for _, obj := range pending {
		if contains(t.closeAfter, obj) {
			continue
		}
		b.WriteString(t.reopenEnv(obj, indent))
	}
	return b.String()
}

// openPendingFor unfolds, before s, each pending closure holding a cell s
// or its ghosts reach: while folded the cell is the closure's. Before a
// loop every pending closure opens, so the loop head sees one state.
func (t *translator) openPendingFor(s gnolang.Stmt, ghosts []string, indent string) string {
	if len(t.closeAfter) == 0 {
		return ""
	}
	names := map[string]bool{}
	gnolang.Transcribe(s, func(ns []gnolang.Node, ftype gnolang.TransField, index int,
		n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
		switch x := n.(type) {
		case *gnolang.FuncLitExpr:
			return n, gnolang.TRANS_SKIP // captures the cell, reads nothing yet
		case *gnolang.NameExpr:
			names[string(x.Name)] = true
		default:
			unlisted(n, 0) // a cell that is missed stays shut, with no ticket to read it
		}
		return n, gnolang.TRANS_CONTINUE
	})
	ghostText := strings.Join(ghosts, "\n")
	var b strings.Builder
	var keep []string
	for _, obj := range t.closeAfter {
		reached := isLoop(s)
		for _, c := range t.envCaps[obj] {
			if _, boxed := t.boxed[c.gno]; boxed && c.cell != "" &&
				(names[c.gno] || strings.Contains(ghostText, t.cellName(c.gno)+".")) {
				reached = true
			}
			if _, boxed := t.boxedArr[c.gno]; boxed {
				reached = true // any slice of it may read the elements the closure holds
			}
			if _, boxed := t.boxedStruct[c.gno]; boxed &&
				(names[c.gno] || strings.Contains(ghostText, t.cellName(c.gno)+".") ||
					t.boxAliasesReached(c.gno, names, ghostText)) {
				reached = true
			}
		}
		if !reached {
			keep = append(keep, obj)
			continue
		}
		b.WriteString(t.reopenEnv(obj, indent))
	}
	t.closeAfter = keep
	return b.String()
}

// boxAliasesReached reports whether s names, or its ghosts read through, a
// pointer local that aliases the given addressed struct's box. The pointer
// and the struct are one Ref, so a write through either touches it.
func (t *translator) boxAliasesReached(box string, names map[string]bool, ghostText string) bool {
	for alias, target := range t.boxAlias {
		if target == box && (names[alias] || strings.Contains(ghostText, alias+".")) {
			return true
		}
	}
	return false
}

// envLoopInvariants carries into a loop what the body holds of each
// closure: every location at the share held before the loop (perm()
// taken there), and each capture's value, so the body ends where it began.
func (t *translator) envLoopInvariants(b *strings.Builder, indent string) []string {
	if len(t.envObjs) == 0 {
		return nil
	}
	var inv []string
	snap := func(typ, val, guard string) string {
		v := t.fresh(typ)
		t.locals[v], t.types[v] = true, typ
		if guard == "" {
			fmt.Fprintf(b, "%svar %s: %s\n%s%s := %s\n", indent, v, typ, indent, v, val)
		} else {
			fmt.Fprintf(b, "%svar %s: %s\n%sif (%s) {\n%s  %s := %s\n%s}\n", indent, v, typ, indent, guard, indent, v, val, indent)
		}
		return v
	}
	held := func(loc, guard string) string {
		p := snap("Perm", "perm("+loc+")", guard)
		if guard == "" {
			inv = append(inv, fmt.Sprintf("invariant %s >= none && acc(%s, %s)", p, loc, p))
		} else {
			fmt.Fprintf(b, "%sif (!(%s)) {\n%s  %s := none\n%s}\n", indent, guard, indent, p, indent)
			inv = append(inv, fmt.Sprintf("invariant %s >= none && (%s ==> acc(%s, %s))", p, guard, loc, p))
		}
		return p
	}
	seen := map[string]bool{}
	for _, e := range t.envObjs {
		if seen[e.obj] {
			continue
		}
		seen[e.obj] = true
		held("ClosureEnv("+e.obj+")", "")
		for _, c := range t.envCaps[e.obj] {
			loc := e.obj + "." + c.field
			pf := held(loc, "")
			own := e.obj == envParam
			if c.typ != "" {
				// The literal's own env holds only what it was lent: a lend in
				// the body takes it away whole (settleKept drops the clause).
				mark := ""
				if own {
					mark = keptMark
				}
				v := snap(c.typ, loc, pf+" > none")
				if c.cell == "" {
					t.noteLocal(v, c.goTyp, nil) // a snapshot of the capture's value
				} else if c.goTyp != nil {
					t.noteLocal(v, types.NewPointer(c.goTyp), nil) // of its cell
				}
				inv = append(inv, fmt.Sprintf("%sinvariant %s > none ==> %s == %s", mark, pf, loc, v))
			}
			switch {
			case c.cell != "" && own:
				cell := loc + "." + c.cell
				pc := held(cell, pf+" > none")
				for _, f := range t.arrayLenFacts(cell, c.goTyp) {
					inv = append(inv, fmt.Sprintf("invariant %s > none && %s > none ==> %s", pf, pc, f))
				}
			case c.cell != "" && t.locals[t.cellName(c.gno)] && !seen[t.cellName(c.gno)]:
				seen[t.cellName(c.gno)] = true
				cell := t.cellName(c.gno) + "." + c.cell
				pc := held(cell, "")
				for _, f := range t.arrayLenFacts(cell, c.goTyp) {
					inv = append(inv, fmt.Sprintf("invariant %s > none ==> %s", pc, f))
				}
			case c.callback && own:
				held("ClosureEnv("+loc+")", pf+" > none")
			}
		}
	}
	return inv
}

// conversion handles the two conversions whose representations differ:
// []byte(s) copies a string's bytes into fresh backing memory, and
// string(b) reads a byte slice as the sequence it already is.
// conversionCut reports the path a conversion silently drops: the VM panics
// uncatchably on a conversion from a readonly object another realm handed
// out (§8.1), which no clause here states. Reading the value as its Viper
// encoding is the cut; the CUT line says where.
func (t *translator) conversionCut(call *gnolang.CallExpr) {
	if t.ownPath() == "" && !t.nopanicOn() {
		return
	}
	src := t.ti.at(call.Args[0].GetSpan())
	if !t.foreignObject(src) && !t.foreignValue(call.Args[0], t.ti.at(call.GetSpan())) {
		return
	}
	t.cutAt(call.GetSpan().Pos.Line)
}

// cutAt notes once that the conversion on line cuts the path.
func (t *translator) cutAt(line int) {
	if t.nopanicOn() {
		n := len(t.errs)
		t.nopanicRefuse(lineSpan(line), "conversion of a value another realm may hold")
		if slices.Contains(t.errs[:n], t.errs[n]) {
			t.errs = t.errs[:n] // seen as written and as a put
		}
		return
	}
	cut := fmt.Sprintf(
		"conversion at %s:%d from a value that may be another realm's object cuts the path: the VM rejects it (illegal conversion of readonly or externally stored value)",
		t.ti.self, line)
	if !slices.Contains(t.cuts, cut) {
		t.cuts = append(t.cuts, cut)
	}
}

// implicitCuts is conversionCut for the values of fd that become ones of
// another type with no conversion written: `var l L = oth.S`.
func (t *translator) implicitCuts(fd *gnolang.FuncDecl) {
	if t.ownPath() == "" && !t.nopanicOn() || t.ti.goFset == nil {
		return
	}
	var exprs map[[4]int]gnolang.Expr
	var lines []int
	for at, rs := range t.ti.retypesOf() {
		file := t.ti.goFset.File(at.Pos())
		if file == nil || filepath.Base(file.Name()) != t.ti.self {
			continue
		}
		p, end := t.ti.goFset.Position(at.Pos()), t.ti.goFset.Position(at.End())
		if p.Line < fd.GetSpan().Pos.Line || p.Line > fd.GetSpan().End.Line {
			continue
		}
		if exprs == nil {
			exprs = exprsOf(fd)
		}
		objs := []string{extObj}
		if rng, ok := at.(*ast.RangeStmt); ok {
			p, end = t.ti.goFset.Position(rng.X.Pos()), t.ti.goFset.Position(rng.X.End())
		}
		if e := exprs[[4]int{p.Line, p.Column, end.Line, end.Column}]; e != nil {
			objs = t.launderObjects(e)
			if _, ok := at.(*ast.RangeStmt); ok {
				objs = t.launderFieldObjects(objs, "[*]")
			}
		}
		for _, r := range rs {
			if t.checkConstruct(lineSpan(p.Line), r.to, false) {
				continue
			}
			if t.foreignObject(r.from) || t.foreignPart(r.from, r.to, objs) {
				lines = append(lines, p.Line)
			}
		}
	}
	slices.Sort(lines)
	for _, line := range lines {
		t.cutAt(line)
	}
}

// exprsOf is every expression of fd by where it stands.
func exprsOf(fd *gnolang.FuncDecl) map[[4]int]gnolang.Expr {
	out := map[[4]int]gnolang.Expr{}
	gnolang.Transcribe(fd, func(_ []gnolang.Node, _ gnolang.TransField, _ int,
		n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
		if e, ok := n.(gnolang.Expr); ok && stage == gnolang.TRANS_ENTER {
			if k := spanKey(e.GetSpan()); out[k] == nil {
				out[k] = e
			}
		}
		return n, gnolang.TRANS_CONTINUE
	})
	return out
}

// checkPunCut reports the path a /p/ type-pun converter drops: a library
// function taking *A and returning *B, A and B different named types with the
// same underlying struct (a conversion Go accepts), may convert the argument
// the call hands it, which the VM rejects when the value is readonly (§8.1).
func (t *translator) checkPunCut(call *gnolang.CallExpr) {
	if t.ownPath() == "" || len(call.Args) != 1 {
		return
	}
	fn := t.calleeFunc(call)
	if fn == nil || fn.Pkg() == nil {
		return
	}
	path := fn.Pkg().Path()
	if !isLibPath(path) || t.specContracted(fn) {
		return
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok || sig.Params().Len() != 1 || sig.Results().Len() != 1 {
		return
	}
	from, to := pointerNamed(sig.Params().At(0).Type()), pointerNamed(sig.Results().At(0).Type())
	if from == nil || to == nil || from == to || !types.Identical(from.Underlying(), to.Underlying()) {
		return
	}
	if !t.foreignObject(t.ti.at(call.Args[0].GetSpan())) {
		return
	}
	t.cutAt(call.GetSpan().Pos.Line)
}

// pointerNamed is *N for a pointer to a named type, else nil.
func pointerNamed(typ types.Type) *types.Named {
	ptr, ok := types.Unalias(typ).(*types.Pointer)
	if !ok {
		return nil
	}
	return namedType(ptr.Elem())
}

// foreignObject: a pointer to a type declared outside this package in a /r/
// or /p/ package, so the object it names may be another realm's.
func (t *translator) foreignObject(typ types.Type) bool {
	ptr, ok := types.Unalias(typ).(*types.Pointer)
	if !ok {
		return false
	}
	n := namedType(ptr.Elem())
	if n == nil || n.Obj().Pkg() == nil {
		return false
	}
	p := n.Obj().Pkg().Path()
	if t.isLocalPkg(n.Obj().Pkg()) {
		p = t.ownPath()
	}
	return p != t.ownPath() && (isRealmPath(p) || isLibPath(p))
}

// foreignValue: e is, or refers to, an object that may be another realm's, of a
// type not this package's; an entry's argument counts, its caller may be one.
// string(b) only reads it, which the VM allows.
func (t *translator) foreignValue(e gnolang.Expr, to types.Type) bool {
	return t.foreignPart(t.ti.at(e.GetSpan()), to, t.launderObjects(e))
}

// foreignPart is foreignValue for a value of type typ that is one of objs.
func (t *translator) foreignPart(typ, to types.Type, objs []string) bool {
	if t.ownPath() == "" && !t.ti.madeElsewhere(typ) { // a library runs for any realm: only what it makes is its caller's
		if _, basic := typeUnder(nonNil(typ)).(*types.Basic); basic || types.Identical(nonNilRaw(typ), nonNilRaw(to)) || len(objs) > 0 && !slices.ContainsFunc(objs, isExt) {
			return false
		}
		b, ok := typeUnder(to).(*types.Basic)
		return !ok || b.Info()&types.IsString == 0
	}
	if r := t.typeRealm(typ); r != "" && r != t.ownPath() || t.ti.madeElsewhere(typ) {
		return true // whatever holds it: its type says whose it is
	}
	unseen := len(objs) == 0 && t.stampMode() != "p" && t.pt != nil && t.pt.foreign.may(typ)
	if _, basic := typeUnder(typ).(*types.Basic); typ == nil || basic || t.typeRealm(typ) == t.ownPath() || !unseen && !mayBeForeign(objs) && !slices.ContainsFunc(objs, isFreshObj) {
		return false
	}
	b, ok := typeUnder(to).(*types.Basic)
	return !ok || b.Info()&types.IsString == 0
}

func (t *translator) conversion(call *gnolang.CallExpr, pre *[]string, indent string) (string, bool) {
	if len(call.Args) != 1 {
		return "", false
	}
	_, fromSliceExpr := call.Func.(*gnolang.SliceTypeExpr)
	if !fromSliceExpr && !t.ti.denotesType(call.Func.GetSpan()) {
		return "", false
	}
	to, from := t.ti.at(call.GetSpan()), t.ti.at(call.Args[0].GetSpan())
	t.conversionCut(call)
	// `[]int(nil)` is Gno's way of writing a fresh empty slice to append
	// into. A nil slice has length and capacity zero, which is the same
	// header `var x []T` gets.
	if n, isNil := call.Args[0].(*gnolang.NameExpr); isNil && t.ti.isUniverse(n, "nil") && isSliceType(nonNil(to)) {
		if field := t.sliceElem(to); field != "" {
			return t.allocNilSlice(field, pre, indent), true
		}
	}
	// error(v): a value converted to an interface is boxed, as when assigned.
	if to != nil && from != nil && types.IsInterface(to) && !types.IsInterface(from) {
		return t.boxTo(to, call.Args[0], t.expr(call.Args[0], pre, indent)), true
	}
	// A struct value converted to another struct type with the same fields
	// is a field-by-field rebuild: the ADT names differ, the fields do not.
	if isStructValue(to) && isStructValue(from) {
		keyTo, keyFrom := t.structKeyOf(to), t.structKeyOf(from)
		if keyTo != "" && keyFrom != "" && keyTo != keyFrom {
			t.adtFor(to)
			t.adtFor(from)
			src := t.expr(call.Args[0], pre, indent)
			args := make([]string, 0, len(t.fields[keyTo]))
			for _, f := range t.fields[keyTo] {
				found := false
				for _, g := range t.fields[keyFrom] {
					if g.name == f.name {
						args = append(args, fmt.Sprintf("%s.%s", src, destructor(keyFrom, g.name)))
						found = true
						break
					}
				}
				if !found {
					t.errorf(call.GetSpan(), "converting %s to %s is unsupported: %s has no field %s", keyFrom, keyTo, keyFrom, f.name)
					return "0", true
				}
			}
			return fmt.Sprintf("%s(%s)", ctorName(keyTo), strings.Join(args, ", ")), true
		}
	}
	switch {
	// int <-> float. Neither direction is the identity, and treating
	// int(f) as one claimed that a float equals its integer part.
	case isFloaty(nonNil(to)) && isIntegral(nonNil(from)):
		v := t.expr(call.Args[0], pre, indent)
		if isFloat32Type(to) {
			t.useInt32()
			return "fInt32(" + v + ")", true
		}
		return "fFromInt(" + v + ")", true
	case isIntegral(nonNil(to)) && isFloaty(nonNil(from)):
		return fmt.Sprintf("fToInt(%s)", t.expr(call.Args[0], pre, indent)), true
	case isByteSlice(to) && isStringy(from):
		arg := t.expr(call.Args[0], pre, indent)
		tmp := t.fresh("Ref")
		q := t.bound()
		// Gno copies here, so the memory is fresh and wholly ours.
		*pre = append(*pre,
			fmt.Sprintf("%svar %s: Ref", indent, tmp),
			fmt.Sprintf("%s%s := new(slice_arr, slice_off, slice_len, slice_cap)", indent, tmp),
			fmt.Sprintf("%s%s.slice_off := 0", indent, tmp),
			fmt.Sprintf("%s%s.slice_len := |%s|", indent, tmp, arg),
			fmt.Sprintf("%s%s.slice_cap := |%s|", indent, tmp, arg),
			fmt.Sprintf("%sinhale forall %s: Int :: { aloc(%s.slice_arr, %s) } 0 <= %s && %s < |%s| ==> acc(aloc(%s.slice_arr, %s).elem_Int)",
				indent, q, tmp, q, q, q, arg, tmp, q),
			fmt.Sprintf("%sinhale forall %s: Int :: { aloc(%s.slice_arr, %s) } 0 <= %s && %s < |%s| ==> aloc(%s.slice_arr, %s).elem_Int == %s[%s]",
				indent, q, tmp, q, q, q, arg, tmp, q, arg, q))
		*pre = append(*pre, t.stamp(tmp, indent)...)
		return tmp, true
	case isRuneSlice(to) && isStringy(from):
		// []rune(s) decodes: fresh memory holding the code points, however
		// many that is. runesOf says only that there are no more of them
		// than there are bytes.
		arg := t.expr(call.Args[0], pre, indent)
		tmp := t.fresh("Ref")
		q := t.bound()
		*pre = append(*pre,
			fmt.Sprintf("%svar %s: Ref", indent, tmp),
			fmt.Sprintf("%s%s := new(slice_arr, slice_off, slice_len, slice_cap)", indent, tmp),
			fmt.Sprintf("%s%s.slice_off := 0", indent, tmp),
			fmt.Sprintf("%s%s.slice_len := |runesOf(%s)|", indent, tmp, arg),
			fmt.Sprintf("%s%s.slice_cap := |runesOf(%s)|", indent, tmp, arg),
			fmt.Sprintf("%sinhale forall %s: Int :: { aloc(%s.slice_arr, %s) } 0 <= %s && %s < |runesOf(%s)| ==> acc(aloc(%s.slice_arr, %s).elem_Int)",
				indent, q, tmp, q, q, q, arg, tmp, q),
			fmt.Sprintf("%sinhale forall %s: Int :: { aloc(%s.slice_arr, %s) } 0 <= %s && %s < |runesOf(%s)| ==> aloc(%s.slice_arr, %s).elem_Int == runesOf(%s)[%s]",
				indent, q, tmp, q, q, q, arg, tmp, q, arg, q))
		*pre = append(*pre, t.stamp(tmp, indent)...)
		return tmp, true
	case isStringy(to) && isRuneSlice(from):
		// Back the other way: the bytes of those code points. Which bytes
		// is not described -- the same choice runesOf makes -- so this is
		// the view of the slice's elements, carried and not decoded.
		return fmt.Sprintf("encodeRunes(viewInt(%s))", t.expr(call.Args[0], pre, indent)), true
	case isStringy(to) && isByteSlice(from):
		return fmt.Sprintf("viewInt(%s)", t.expr(call.Args[0], pre, indent)), true
	case isStringy(to) && isIntegral(from):
		// string(r) is the UTF-8 encoding of one code point. Which bytes
		// those are is not said; that it is at least one byte is.
		return fmt.Sprintf("stringOf(%s)", t.expr(call.Args[0], pre, indent)), true
	case isStringy(to) && !isStringy(from):
		t.errorf(call.GetSpan(), "converting %s to a string is unsupported", describeIndexed(from))
		return "0", true
	}
	return "", false
}

// isByteSlice reports []byte, whose element encoding is the same Int a
// string's bytes use.
// isRuneSlice reports whether a type is []rune, whose elements are code
// points rather than bytes -- a different sequence from the string's own.
func isRuneSlice(typ types.Type) bool {
	if typ == nil {
		return false
	}
	sl, ok := typ.Underlying().(*types.Slice)
	if !ok {
		return false
	}
	b, ok := sl.Elem().Underlying().(*types.Basic)
	return ok && (b.Kind() == types.Rune || b.Kind() == types.Int32)
}

func isByteSlice(typ types.Type) bool {
	if typ == nil {
		return false
	}
	sl, ok := typ.Underlying().(*types.Slice)
	if !ok {
		return false
	}
	b, ok := sl.Elem().Underlying().(*types.Basic)
	return ok && (b.Kind() == types.Byte || b.Kind() == types.Uint8)
}

// isPrintBuiltin reports whether call is an unshadowed call to the builtin
// print or println.
func (t *translator) isPrintBuiltin(call *gnolang.CallExpr) (string, bool) {
	fn, ok := call.Func.(*gnolang.NameExpr)
	if !ok {
		return "", false
	}
	b := t.ti.builtin(fn)
	return b, b == "print" || b == "println"
}

func isBuiltinAddressType(typ types.Type) bool {
	n, ok := types.Unalias(typ).(*types.Named)
	if !ok || n.Obj() == nil || n.Obj().Name() != "address" {
		return false
	}
	return n.Obj().Pkg() == nil || n.Obj().Pkg().Path() == gnoBuiltinsPkg
}

// hasStringOrErrorMethod reports whether typ's method set includes a zero-arg
// String() string or Error() string method (the exact interfaces GnoVM's
// (*TypedValue).Fprint dispatches via m.Eval).
func hasStringOrErrorMethod(typ types.Type) bool {
	ms := types.NewMethodSet(typ)
	for i := 0; i < ms.Len(); i++ {
		fn, ok := ms.At(i).Obj().(*types.Func)
		if !ok || (fn.Name() != "String" && fn.Name() != "Error") {
			continue
		}
		sig, ok := fn.Type().(*types.Signature)
		if !ok || sig.Params().Len() != 0 || sig.Results().Len() != 1 {
			continue
		}
		if isStringBasic(types.Unalias(sig.Results().At(0).Type())) {
			return true
		}
	}
	return false
}

// typeMayDispatchPrint reports whether passing a value of type typ to GnoVM's
// print/println may invoke a user String() or Error() method.
func typeMayDispatchPrint(typ types.Type) bool {
	if typ == nil {
		return true
	}
	typ = types.Unalias(typ)
	if tup, ok := typ.(*types.Tuple); ok {
		for i := 0; i < tup.Len(); i++ {
			if typeMayDispatchPrint(tup.At(i).Type()) {
				return true
			}
		}
		return false
	}
	if isUntypedNil(typ) {
		return false
	}
	if _, ok := typ.(*types.Basic); ok {
		return false
	}
	if isBuiltinAddressType(typ) || isRealmType(typ) {
		return false
	}
	if types.IsInterface(typ) {
		return true
	}
	if p, ok := typ.Underlying().(*types.Pointer); ok {
		_, plain := typ.(*types.Pointer)
		if _, twice := p.Elem().Underlying().(*types.Pointer); !plain || twice || types.IsInterface(p.Elem()) {
			return true // the VM's search for a method stops on such a type
		}
	}
	return hasStringOrErrorMethod(typ)
}

func (t *translator) printArgCallsMethod(a gnolang.Expr) bool {
	return typeMayDispatchPrint(t.ti.at(a.GetSpan()))
}

func (t *translator) printMayDispatch(call *gnolang.CallExpr) bool {
	return slices.ContainsFunc(call.Args, t.printArgCallsMethod)
}

// printDispatchStub declares the dynamic, uncontracted stub emitted for a
// print/println call whose arguments may invoke String()/Error() in GnoVM.
func (t *translator) printDispatchStub(builtin string) string {
	name := "gno_" + builtin + "_dispatch"
	if !t.declared[name] {
		t.extern[name] = "// " + builtin + " may invoke String()/Error() on its argument(s) in GnoVM\nmethod " + name + "()\n"
		t.externOrder = append(t.externOrder, name)
		t.declared[name] = true
		t.dynamic[name] = true
		t.noContract[name] = true
		t.results[name] = 0
	}
	return name
}

// useInt32 declares fInt32, a whole number straight into a float32. The VM
// rounds it once, and what goes through a float64 twice: the same for a number
// the float64 holds exactly.
func (t *translator) useInt32() {
	if t.extern["fInt32"] == "" {
		t.extern["fInt32"] = `function fInt32(i: Int): Flt
  ensures -9007199254740992 <= i && i <= 9007199254740992 ==> result == fRound32(fFromInt(i))
`
		t.externOrder = append(t.externOrder, "fInt32")
	}
}
