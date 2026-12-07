package main

import (
	"fmt"
	"go/constant"
	"go/types"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
)

// Calls: what a call becomes, how its arguments are passed, and the stubs
// and boxes that stand in for what the model does not carry.

// ---------- calls ----------

func (t *translator) hoistCall(call *gnolang.CallExpr, pre *[]string, indent string) string {
	t.checkCurCall(call)
	t.checkFrozen(call)
	t.checkPunCut(call)
	if fn, ok := call.Func.(*gnolang.NameExpr); ok && !t.declared[string(fn.Name)] {
		switch string(fn.Name) {
		case "println", "print":
			// Output says nothing about what the code computes, but an
			// argument that calls a user function or method is still
			// evaluated for its effects; builtin-only arguments (len,
			// recover, field reads, conversions) have none. println itself
			// cannot panic, so a nopanic body may call it (M3), and its
			// arguments are translated so their asserts still fire.
			for _, a := range call.Args {
				if t.nopanicOn() || t.hasUserCall(a) {
					t.expr(a, pre, indent)
				}
			}
			return ""
		case "panic":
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
			// Execution stops here, so nothing after it has to be proved.
			*pre = append(*pre, indent+"assume false // panic")
			return ""
		case "recover":
			// A panic is `assume false`, so the path a recovered panic returns
			// through is cut: refused until that path is modelled.
			t.errorf(call.GetSpan(), "recover() is unsupported in %s: a recovered panic returns through a path the model cuts", t.inMethod)
			// Never emitted (the function is refused); kept so the rest of the body still translates.
			tmp := t.fresh("Ref")
			t.locals[tmp] = true
			*pre = append(*pre, fmt.Sprintf("%svar %s: Ref // recover(): unknown, so both branches hold", indent, tmp))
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
			switch string(fn.Sel) {
			case "IsCurrent":
				recv := t.expr(fn.X, pre, indent)
				t.declareFrameOf()
				return fmt.Sprintf("(frameOf(%s) == %s)", recv, t.top)
			case "Sub":
				if len(call.Args) == 1 {
					recv := t.expr(fn.X, pre, indent)
					t.expr(call.Args[0], pre, indent) // the subpath is a pure value; its name is not modelled
					t.declareFrameOf()
					s := t.fresh("Ref")
					t.locals[s] = true
					t.noteLocal(s, t.ti.at(call.GetSpan()), nil) // a realm the builtin derives
					*pre = append(*pre,
						fmt.Sprintf("%svar %s: Ref", indent, s),
						fmt.Sprintf("%sinhale frameOf(%s) == frameOf(%s)", indent, s, recv))
					return s
				}
			case "Previous":
				recv := t.expr(fn.X, pre, indent)
				t.declareFrameOf()
				t.declareFrameHelp("framePrev")
				return fmt.Sprintf("framePrev(frameOf(%s))", recv)
			case "PkgPath":
				recv := t.expr(fn.X, pre, indent)
				t.declareFrameHelp("frameRealmPath")
				return fmt.Sprintf("frameRealmPath(%s)", recv)
			case "Address":
				recv := t.expr(fn.X, pre, indent)
				t.declareFrameHelp("frameRealmAddr")
				return fmt.Sprintf("frameRealmAddr(%s)", recv)
			case "IsUser":
				recv := t.expr(fn.X, pre, indent)
				t.declareFrameHelp("frameIsUser")
				return fmt.Sprintf("frameIsUser(%s)", recv)
			case "IsUserCall":
				recv := t.expr(fn.X, pre, indent)
				t.declareFrameHelp("frameIsUserCall")
				return fmt.Sprintf("frameIsUserCall(%s)", recv)
			case "IsUserRun":
				recv := t.expr(fn.X, pre, indent)
				t.declareFrameHelp("frameIsUserRun")
				return fmt.Sprintf("frameIsUserRun(%s)", recv)
			case "IsCode":
				recv := t.expr(fn.X, pre, indent)
				t.declareFrameHelp("frameIsCode")
				return fmt.Sprintf("frameIsCode(%s)", recv)
			}
		}
	}
	// A converted value would fill the slots with no fit.
	if len(call.Args) == 1 && t.ti.denotesType(call.Func.GetSpan()) {
		// A conversion TO a foreign /r/ type produces a value only its
		// realm may allocate (§6 row 6).
		if t.checkConstruct(call.GetSpan(), t.ti.at(call.GetSpan())) {
			return "0"
		}
		if what := t.holdsSlot(t.ti.at(call.GetSpan())); what != "" {
			t.errorf(call.GetSpan(), "converting to %s is unsupported: it holds the slot %s, which a converted value would fill with no fit",
				t.typeNameOf(t.ti.at(call.GetSpan())), what)
			return "0"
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
		from := t.viperOf(t.ti.at(call.Args[0].GetSpan()))
		to := t.viperOf(t.ti.at(call.GetSpan()))
		// any(p) of a nil pointer is not nil: it goes through the box below.
		toIface := types.IsInterface(nonNil(t.ti.at(call.GetSpan()))) && isPointer(t.ti.at(call.Args[0].GetSpan()))
		if from != "" && from == to && !toIface {
			// A conversion the VM rejects when the value may be another
			// realm's object: refused, not cut, in a nopanic body (row 12).
			if t.nopanicOn() && t.ownPath() != "" && t.foreignObject(t.ti.at(call.Args[0].GetSpan())) {
				t.nopanicRefuse(call.GetSpan(), "conversion")
			}
			t.conversionCut(call)
			if from == "Int" && isIntegral(t.ti.at(call.GetSpan())) {
				return t.convertInt(call, call.Args[0], pre, indent)
			}
			v := t.expr(call.Args[0], pre, indent)
			if to == "Flt" && isFloat32Type(t.ti.at(call.GetSpan())) {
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
		t.lendEnv(call, name, args, pre, indent)
		t.invBefore(name, call, args, pre, indent)
		t.foreignWriteCall(call, args, pre, indent)
		t.ownVarStamp(call, pre, indent)
		t.npifCallAssert(call, name, args, pre, indent)
		*pre = append(*pre, fmt.Sprintf("%s%s(%s)", indent, name, strings.Join(args, ", ")))
		t.takeEnvBack(call, pre, indent)
		t.havocAfter(name, call, pre, indent)
		t.reopenClosures(pre, indent)
		return ""
	}
	return t.emitCall(call, name, args, pre, indent)[0]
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
			if fn, ok := x.Func.(*gnolang.NameExpr); ok && string(fn.Name) == "cross" && len(x.Args) == 1 {
				if arg, ok := x.Args[0].(*gnolang.NameExpr); ok && realmParams[string(arg.Name)] {
					crossed[string(arg.Name)] = true
				}
			}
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
			if fn, ok := y.Func.(*gnolang.NameExpr); ok && string(fn.Name) == "cross" && len(y.Args) == 1 {
				if arg, ok := y.Args[0].(*gnolang.NameExpr); ok && realmExpr[string(arg.Name)] != "" {
					crossed[string(arg.Name)] = true
				}
			}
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
// value in its own frame, whose previous is r; the caller's top must be r's
// own frame (T262, gnoprove-realms.md §2).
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
	*pre = append(*pre, fmt.Sprintf("%sassert frameOf(%s) == %s // cross: %s", indent, arg, t.top, crossCheckMsg))
	f := t.fresh("Int")
	newcur := t.fresh("Ref")
	t.locals[f], t.locals[newcur] = true, true
	t.noteLocal(newcur, t.ti.at(call.Args[0].GetSpan()), nil) // the realm the callee runs in
	*pre = append(*pre,
		fmt.Sprintf("%svar %s: Int", indent, f),
		fmt.Sprintf("%svar %s: Ref", indent, newcur),
		fmt.Sprintf("%sinhale frameOf(%s) == %s", indent, newcur, f),
		fmt.Sprintf("%sinhale framePrev(%s) == %s // cross: %s's previous realm is r", indent, f, arg, newcur),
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
		if len(args) == 2 && t.frameMode() {
			t.declareFrameOf()
			*pre = append(*pre, fmt.Sprintf("%sassert frameOf(%s) == %s // banker: rlm must be the current realm", indent, args[1], t.top))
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
			t.issueDenomFact(call.Args[1], args, pre, indent)
			*pre = append(*pre, fmt.Sprintf("%sassert validIssueDenom(bpkgpath(%s), %s) // banker: invalid denom", indent, args[0], args[2]))
		}
	case "banker_Banker_GetCoin":
		if len(args) == 3 {
			t.literalDenomFact(call.Args[1], args[2], pre, indent)
			*pre = append(*pre, fmt.Sprintf("%sassert validDenom(%s) // banker: invalid denom", indent, args[2]))
		}
	case "banker_Banker_TotalCoin":
		if len(args) == 2 {
			t.literalDenomFact(call.Args[0], args[1], pre, indent)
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
// decided at translation time with the chain's own rule.
func (t *translator) emitDenomFact(text, arg string, pre *[]string, indent string) {
	why := "valid by the chain's rule"
	fact := "validDenom"
	if !validBaseDenom(text) {
		why = "invalid by the chain's rule"
		fact = "!validDenom"
	}
	*pre = append(*pre, fmt.Sprintf("%sinhale %s(%s) // %q: %s", indent, fact, arg, text, why))
}

// coinDenomFacts inhales validDenom for every literal denom of a chain.Coins
// literal, and strLt for each sorted pair, so SendCoins' validity clauses
// are decidable at the literal. It also inhales validCoins(tmp) or its
// negation, decided at translation time from the literal's denoms and amounts.
func (t *translator) coinDenomFacts(x *gnolang.CompositeLitExpr, typ *types.Slice, tmp string, pre *[]string, indent string) {
	if gnoTypeString(x.Type) != "chain.Coins" {
		return
	}
	st, ok := nonNil(typ.Elem()).Underlying().(*types.Struct)
	if !ok {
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
	hasNonConst := false
	for i, kv := range x.Elts {
		de, ok := coinLiteralDenom(kv.Value, denomIdx)
		if !ok {
			return
		}
		text, ok := t.stringLiteralText(de)
		if !ok {
			return
		}
		ae, ok := coinLiteralAmountExpr(kv.Value, amountIdx)
		if !ok {
			return
		}
		if !validBaseDenom(text) || (i > 0 && denoms[i-1].text >= text) {
			denomsOK = false
		}
		af := amountFact{term: t.expr(ae, pre, indent)}
		if n, ok := coinLiteralAmount(kv.Value, amountIdx); ok {
			af.constant = true
			af.val = n
		} else {
			hasNonConst = true
		}
		denoms = append(denoms, denomFact{text, t.expr(de, pre, indent)})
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
	if !denomsOK {
		*pre = append(*pre, fmt.Sprintf("%sinhale !validCoins(%s) // invalid by the literal's denoms or amounts", indent, tmp))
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
	t.lendEnv(call, name, args, pre, indent)
	t.invBefore(name, call, args, pre, indent)
	t.foreignWriteCall(call, args, pre, indent)
	t.ownVarStamp(call, pre, indent)
	t.npifCallAssert(call, name, args, pre, indent)
	*pre = append(*pre, fmt.Sprintf("%s%s := %s(%s)", indent,
		strings.Join(targets, ", "), name, strings.Join(args, ", ")))
	*pre = append(*pre, t.libStamps(call, targets, indent)...)
	*pre = append(*pre, t.ownedAfterCall(name, targets, indent)...)
	t.takeEnvBack(call, pre, indent)
	t.havocAfter(name, call, pre, indent)
	t.reopenClosures(pre, indent)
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
	if (t.noContract[name] || t.sibling[name]) && !t.isPrimitiveUfmtCall(name, call) {
		if locs, caps := t.foreignArgLocs(call, t.noContract[name]); len(locs) > 0 {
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
		for _, a := range args {
			skip[a] = true
		}
		if t.lendSkip == nil {
			t.lendSkip = map[int]map[string]bool{}
		}
		t.lendSkip[n] = skip
		if t.lendKind == nil {
			t.lendKind = map[int]lendKind{}
		}
		t.lendKind[n] = lendKind{runLit: runLit, re: re, stub: strings.Contains(t.extern[name], "promises nothing")}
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
			for i, c := range lend.cells {
				out = append(out, fmt.Sprintf("%sinhale acc(%s, %s)", indent, c.loc, cellHeld[strings.TrimPrefix(trimmed, "@@back ")][i]))
				for _, f := range t.arrayLenFacts(c.loc, c.typ) {
					out = append(out, fmt.Sprintf("%sif (perm(%s) > none) { inhale %s }", indent, c.loc, f))
				}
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
		*pre = append(*pre, fmt.Sprintf("%sunfold ClosureEnv(%s)", indent, obj))
	}
	t.closeAfter = nil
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
		fmt.Fprintf(&b, "%sif (perm(ClosureEnv(%s)) > none) {\n%s  unfold ClosureEnv(%s)\n%s}\n", indent, obj, indent, obj, indent)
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
		fmt.Fprintf(&b, "%sif (perm(ClosureEnv(%s)) > none) {\n%s  unfold ClosureEnv(%s)\n%s}\n", indent, obj, indent, obj, indent)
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
	if t.ownPath() == "" {
		return
	}
	src := t.ti.at(call.Args[0].GetSpan())
	if !t.foreignObject(src) {
		return
	}
	t.cuts = append(t.cuts, fmt.Sprintf(
		"conversion at %s:%d from a value that may be another realm's object cuts the path: the VM rejects it (illegal conversion of readonly or externally stored value)",
		t.ti.self, call.GetSpan().Pos.Line))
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
	if isRealmPath(path) || !strings.Contains(path, "/p/") || t.specContracted(fn) {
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
	t.cuts = append(t.cuts, fmt.Sprintf(
		"conversion at %s:%d from a value that may be another realm's object cuts the path: the VM rejects it (illegal conversion of readonly or externally stored value)",
		t.ti.self, call.GetSpan().Pos.Line))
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
	return p != t.ownPath() && (isRealmPath(p) || strings.Contains(p, "/p/"))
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
	// `[]int(nil)` is Gno's way of writing a fresh empty slice to append
	// into. A nil slice has length and capacity zero, which is the same
	// header `var x []T` gets.
	if n, isNil := call.Args[0].(*gnolang.NameExpr); isNil && n.Name == "nil" && isSliceType(nonNil(to)) {
		if field := t.sliceElem(to); field != "" {
			return t.allocSlice("0", "0", field, pre, indent), true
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
		v := fmt.Sprintf("fFromInt(%s)", t.expr(call.Args[0], pre, indent))
		if isFloat32Type(to) {
			return "fRound32(" + v + ")", true
		}
		return v, true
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

// callTarget resolves the callee and its arguments. A method call becomes a
// plain call with the receiver passed first, which is how the receiver is
// already translated in declarations.
func (t *translator) callTarget(call *gnolang.CallExpr, pre *[]string, indent string) (string, []string, bool) {
	// A caller that emits the call line itself (multi-value assign, return
	// forwarding) gets the nopanic callee check here, right before that line.
	own := t.npifAtCall
	t.npifAtCall = false
	name, args, ok := t.callTargetOnce(call, pre, indent)
	t.npifAtCall = own
	if ok && t.nopanicOn() && !t.stubWriteCheck(call, pre, indent) {
		return "", nil, false
	}
	if ok && !own && t.nopanicOn() {
		if bad := t.nopanicCallee(call); bad != "" {
			t.errorf(call.GetSpan(), "nopanic %s calls %s, which is not nopanic", t.nopanicWho(), bad)
			return "", nil, false
		}
		t.npifCallAssert(call, name, args, pre, indent)
	}
	// Here, not in one caller: every path that emits a call -- an expression,
	// a statement, a multi-value assign, a forwarded return -- comes through.
	if ok && t.refuseDynamicFuncArgs(call, name) {
		return "", nil, false
	}
	return name, args, ok
}

// callTargetOnce is callTarget without the nopanic callee check.
func (t *translator) callTargetOnce(call *gnolang.CallExpr, pre *[]string, indent string) (string, []string, bool) {
	var name string
	var args []string
	iterGlobal := ""

	switch fn := call.Func.(type) {
	case *gnolang.NameExpr:
		name = ident(string(fn.Name))
		// Calling a function held in a variable: Viper has no such call. With
		// a contract bound to it, the call goes to that contract's method,
		// which is the only sound way to say what the callback may touch.
		// A function DECLARED elsewhere -- another file, the builtins
		// shim -- is not a function value: it is a direct call, and
		// the stub path below declares it. Only a name holding a
		// function is the value case.
		declaredElsewhere := t.ti.externFuncAt(fn.GetSpan(), string(fn.Name)) != nil
		// go/types says whether this name holds a value. A generated Viper
		// name that happens to match a variable is still that variable.
		_, holdsValue := t.ti.objectAt(fn.GetSpan()).(*types.Var)
		// a local named like a function holds a value: it shadows the function.
		// A package-level variable does too, even when its name is also a
		// method's mangled Viper name (V7, normal mode).
		if shadow := t.ti.isLocalVar(fn.GetSpan()) || t.ti.isGlobal(fn.GetSpan()) || holdsValue; shadow || !t.declared[name] && !declaredElsewhere {
			if _, isFunc := nonNil(t.ti.at(fn.GetSpan())).(*types.Signature); isFunc {
				if c := t.slotGlobal(fn); c != "" {
					var v string
					name, v = t.slotCall(call, c, pre, indent)
					args = append(args, v)
					break
				}
				if c, bound := t.callbackOf[string(fn.Name)]; bound {
					// Inside a literal the callback is a field of the
					// closure, so the value is whatever the name resolves to
					// here, not the name itself.
					args = append(args, t.outerName(string(fn.Name)))
					name = c + "_call"
					break
				}
				if t.ti.isBuiltin(fn.GetSpan()) {
					t.errorf(call.GetSpan(), "the builtin %s is unsupported", fn.Name)
					return "", nil, false
				}
				if sig, ok := nonNil(t.ti.at(fn.GetSpan())).(*types.Signature); ok {
					if stub, made := t.unknownCall(sig); made {
						args = append(args, t.expr(fn, pre, indent))
						name = stub
						t.lends++
						t.envCall[call] = t.lends
						break
					}
				}
				t.errorf(call.GetSpan(),
					"calling a function value is unsupported without a contract bound to it; see `is` in the README")
				return "", nil, false
			}
		}
	case *gnolang.SelectorExpr:
		name = ident(string(fn.Sel))
		if t.ti.isPackage(fn.X.GetSpan()) {
			// Nothing declares F of a package no root holds: refuse, not a call to nothing.
			if path := t.ti.missingImport(fn.X.GetSpan()); path != "" {
				t.errorf(call.GetSpan(), "import %s not found: there is no declaration of %s to call", path, fn.Sel)
				return "", nil, false
			}
			// pkg.F is not F: this file may declare an F of its own, and
			// silently calling that one would be worse than not translating.
			// If the import is aliased (e.g. `import susers "gno.land/r/sys/users"`),
			// resolve to the canonical package name when a shipped/ghost contract
			// is declared under it (matching opaque.go's classifyCall).
			if n, ok := fn.X.(*gnolang.NameExpr); ok {
				name = ident(string(n.Name) + "_" + string(fn.Sel))
				if !t.declared[name] {
					if obj := t.ti.externFuncAt(fn.GetSpan(), string(fn.Sel)); obj != nil && obj.Pkg() != nil {
						canon := ident(obj.Pkg().Name() + "_" + string(fn.Sel))
						if t.declared[canon] && !t.noContract[canon] {
							name = canon
						}
					}
				}
			}
		} else if t.ti.denotesType(fn.X.GetSpan()) {
			// A method expression, T.M(recv): the receiver is the first
			// argument, not a base expression to evaluate.
			recv := t.typeNameOf(t.ti.at(fn.X.GetSpan()))
			if m := t.ti.methodOf(fn.GetSpan(), string(fn.Sel)); m != nil {
				if sig, ok := m.Type().(*types.Signature); ok && sig.Recv() != nil {
					recv = t.typeNameOf(sig.Recv().Type())
				}
			}
			if recv == "" {
				t.errorf(call.GetSpan(), "the method expression .%s has no receiver type this can name", fn.Sel)
				return "", nil, false
			}
			name = methodName(recv, string(fn.Sel))
		} else {
			// x.f() where f is a FIELD holding a function, not a method.
			// Naming it like a method invents one: the call goes to Owner_f,
			// which nothing declares. It is the same case as calling a
			// function value, and gets the same answer.
			if t.ti.methodOf(fn.GetSpan(), string(fn.Sel)) == nil {
				if _, isFunc := nonNil(t.ti.at(fn.GetSpan())).(*types.Signature); isFunc {
					if c, _ := t.slotOfSel(fn); c != "" {
						var v string
						name, v = t.slotCall(call, c, pre, indent)
						args = append(args, v)
						break
					}
					if c, bound := t.callbackOf[string(fn.Sel)]; bound {
						args = append(args, t.expr(fn, pre, indent))
						name = c + "_call"
						break
					}
					if sig, ok := nonNil(t.ti.at(fn.GetSpan())).(*types.Signature); ok {
						if stub, made := t.unknownCall(sig); made {
							if v := t.opaqueFieldValue(fn, pre, indent); v != "" {
								args = append(args, v)
							} else {
								args = append(args, t.expr(fn, pre, indent))
							}
							name = stub
							t.lends++
							t.envCall[call] = t.lends
							break
						}
					}
					t.errorf(call.GetSpan(), "calling a function value is unsupported without a contract bound to it; see `is` in the README")
					return "", nil, false
				}
			}
			recv := t.typeNameOf(t.ti.at(fn.X.GetSpan()))
			// A promoted method belongs to the embedded type that declares it.
			if m := t.ti.methodOf(fn.GetSpan(), string(fn.Sel)); m != nil {
				if sig, ok := m.Type().(*types.Signature); ok && sig.Recv() != nil {
					recv = t.typeNameOf(sig.Recv().Type())
				}
			}
			// An unnamed receiver type -- an anonymous interface in a type
			// switch, say -- has no method to name: methodName would emit
			// a bare call to a function nobody declares.
			if recv == "" {
				t.errorf(call.GetSpan(), "calling .%s on an unnamed type is unsupported: there is no declaration to call", fn.Sel)
				return "", nil, false
			}
			name = methodName(recv, string(fn.Sel))
			if routed, ok := t.objectsRoute(fn, call, name); !ok {
				return "", nil, false
			} else {
				name = routed
			}
			if routed, ok := t.mapRoute(fn, call, name); !ok {
				return "", nil, false
			} else {
				name = routed
			}
			if t.inIterCb && (fn.Sel == "Set" || fn.Sel == "Remove") && isAvlTree(t.ti.at(fn.X.GetSpan())) {
				t.errorf(call.GetSpan(), "unsupported: calling %s on a tree inside an iteration callback (mutation during iteration)", fn.Sel)
				return "", nil, false
			}
			if iterMethod(name) {
				iterGlobal = t.globalVar(fn.X)
			}
			t.locUse = fn.X
			base := t.selectorBase(fn.X, pre, indent)
			t.locUse = nil
			// A promoted method's receiver is the embedded field, not the
			// struct that embeds it.
			baseType := t.ti.at(fn.X.GetSpan())
			baseEnc := t.encodedType(fn.X)
			path := t.ti.embedPath(fn.GetSpan(), string(fn.Sel))
			if len(path) > 0 {
				var ok bool
				base, baseType, baseEnc, ok = t.projectEmbedded(base, baseType, baseEnc, path)
				if !ok {
					t.errorf(call.GetSpan(), "a method promoted through an embedded field is unsupported here: the field .%s cannot be read out of the value it sits in", path[len(path)-1].Name())
					return "", nil, false
				}
			}
			recvTyp := baseEnc
			// A value receiver reached through a pointer: Go dereferences
			// and copies, so the callee gets the fields, not the object.
			// A pointer-receiver method on a value: Go takes the address,
			// so the call needs the location, not a copy of what is in it.
			// Only where the RECEIVER -- after any projection down to an
			// embedded field -- is a value here. A struct this does not
			// model is already a Ref, so its address is itself; and no type
			// information is not the same as not a pointer.
			if _, isPtr := nonNil(baseType).(*types.Pointer); baseType != nil && !isPtr &&
				baseEnc != "Ref" && baseEnc != "" &&
				!types.IsInterface(nonNil(baseType)) && t.pointerReceiver(fn) {
				// The implicit &receiver puts the value on the heap.
				if t.refuseSiblingUse(baseType, fn.GetSpan(), true) {
					return "", nil, false
				}
				addr, ok := t.locationOf(fn.X, pre, indent)
				if !ok || len(path) > 0 {
					t.errorf(call.GetSpan(), ".%s has a pointer receiver, so Go takes the address of what it is called on, and that has no location in this encoding", fn.Sel)
					return "", nil, false
				}
				base = addr
				recvTyp = "Ref"
			}
			// A struct value whose address was taken lives on the heap, so
			// go/types still calls it a value while it IS a reference here.
			// A value-receiver method then needs the fields read back out,
			// exactly as it does through a real pointer.
			_, ptr := nonNil(baseType).(*types.Pointer)
			// A value-receiver call through a pointer dereferences it: the
			// pointer-receiver call below does not, and is exempt (F5).
			if ptr && t.nopanicOn() {
				if m := t.ti.methodOf(fn.GetSpan(), string(fn.Sel)); m != nil {
					if sig, ok := m.Type().(*types.Signature); ok && sig.Recv() != nil && !isPointer(sig.Recv().Type()) {
						t.nopanicNilGuard(fn.X, base, pre, indent)
					}
				}
			}
			if ptr || baseEnc == "Ref" {
				if m := t.ti.methodOf(fn.GetSpan(), string(fn.Sel)); m != nil {
					sig, ok := m.Type().(*types.Signature)
					obj := (*objModel)(nil)
					if sig != nil && sig.Recv() != nil {
						obj = t.objModelAt(sig.Recv().Type())
					}
					if sig != nil && sig.Recv() != nil && obj != nil && obj.opaque {
						// The receiver's fields belong to the other package,
						// so a value receiver stays the object's Ref: the
						// call is an opaque stub, not a read of our fields.
					} else if sig != nil && sig.Recv() != nil && isStructValue(sig.Recv().Type()) &&
						!(t.frameMode() && isRuntimeRealmType(sig.Recv().Type())) {
						// A chain/runtime.Realm value is the realm Ref in frame
						// mode, so its value receiver gets the Ref itself, not a
						// struct this encoding does not carry.
						v, ok := t.derefToValue(base, sig.Recv().Type())
						if !ok {
							t.errorf(call.GetSpan(), "a value-receiver method reached through a pointer needs the struct %s as a value, which this cannot build", t.typeNameOf(sig.Recv().Type()))
							return "", nil, false
						}
						base = v
						recvTyp = t.viperOf(sig.Recv().Type())
					} else if ok && ptr && sig.Recv() != nil && !types.IsInterface(sig.Recv().Type()) {
						// A value receiver of a non-struct type through a pointer:
						// the callee gets what the cell holds.
						if _, recvPtr := sig.Recv().Type().(*types.Pointer); !recvPtr {
							field := ptrField(t.viperOf(sig.Recv().Type()))
							if field == "" {
								t.errorf(call.GetSpan(), ".%s has a value receiver of type %s, reached here through a pointer whose cell this cannot read", fn.Sel, t.typeNameOf(sig.Recv().Type()))
								return "", nil, false
							}
							base += "." + field
							recvTyp = t.viperOf(sig.Recv().Type())
						}
					}
				}
			}
			// The VM copies the receiver before it runs a call in the arguments.
			if slices.ContainsFunc(call.Args, t.hasUserCall) {
				base = t.snapValue(base, recvTyp, pre, indent)
			}
			args = append(args, base)
		}
	default:
		t.errorf(call.GetSpan(), "unsupported call target %T", call.Func)
		return "", nil, false
	}
	// A callback runs while the tree is being walked. Anything it calls
	// that writes package state could change the tree, however many helpers
	// away the write is: refused, not guessed at.
	if t.inIterCb && len(t.globalWrit[name]) > 0 {
		what := name
		if t.globalWrit[name][treeKey(t.litIterGlobal)] {
			what = name + " (the tree being walked)"
		}
		t.errorf(call.GetSpan(), "unsupported: calling %s inside an iteration callback in %s writes %s (mutation during iteration)", name, t.inMethod, what)
		return "", nil, false
	}
	argBase := len(args)
	if inner, isig := t.multiArg(call); inner != nil {
		if sig := t.ti.signatureAt(call.Func.GetSpan(), calleeName(call.Func)); sig == nil || sig.Variadic() ||
			len(t.paramContract[name]) > 0 {
			t.errorf(call.GetSpan(), "passing the %d results of a call straight to %s is unsupported here", isig.Results().Len(), name)
			return "", nil, false
		}
		if t.nopanicOn() {
			if bad := t.nopanicCallee(inner); bad != "" {
				t.errorf(inner.GetSpan(), "nopanic %s calls %s, which is not nopanic", t.nopanicWho(), bad)
				return "", nil, false
			}
		}
		own := t.npifAtCall
		t.npifAtCall = true // emitCall below asserts its callee condition
		iname, iargs, ok := t.callTarget(inner, pre, indent)
		t.npifAtCall = own
		if !ok {
			return "", nil, false
		}
		if t.declared[iname] {
			t.noteOwnCall(iname)
		}
		results := t.emitCall(inner, iname, iargs, pre, indent)
		if len(results) != isig.Results().Len() {
			t.errorf(call.GetSpan(), "passing the results of %s straight to %s is unsupported: its results are not known here", iname, name)
			return "", nil, false
		}
		args = append(args, results...)
	} else {
		defer t.snapOperands(call.Args, pre, indent)()
		for i, a := range call.Args {
			// A walk's context parameters are the call's arguments; when one
			// is a constant, the lifted callback is proved with it, so an
			// assertion about the bound is about the call's bound.
			if ctxs := t.paramCtx[name][i]; len(ctxs) > 0 {
				vals := map[string]string{}
				// The walk hands the callback its receiver as the tree. When
				// that receiver is a package global, pin it: the lifted literal
				// is proved on its own, so it must know the tree it walks.
				if len(args) > 0 && iterGlobal != "" && args[0] == globalLoc(iterGlobal) {
					vals[ctxs[0]] = args[0]
				}
				for j, cn := range ctxs {
					if j == 0 || j >= len(args) || j-1 >= len(call.Args) {
						continue
					}
					if _, ok := call.Args[j-1].(*gnolang.BasicLitExpr); ok {
						vals[cn] = args[j]
					}
				}
				t.litCtxVals = vals
			}
			args = append(args, t.callArg(a, t.paramContract[name][i], t.paramCtx[name][i], iterGlobal, pre, indent))
			t.litCtxVals = nil
		}
	}
	t.ownedAtValueCall(call, args[argBase:], pre, indent)
	t.launderCall(call, name, args, argBase, pre, indent)
	if obj := t.callObject(call); obj != nil {
		if why, bad := t.collide[name]; bad {
			t.errorf(call.GetSpan(), "two functions share the Viper name %s: %s; the call is unsupported", name, why)
			return "", nil, false
		}
		// A ghost pure of the same Viper name would stand in for the call:
		// Viper has one namespace, so the body would name the ghost (T190).
		if _, ghost := t.ghostResult[name]; ghost {
			t.errorf(call.GetSpan(), "%s is called here, but its Viper name %s is also a ghost function; rename the ghost", callText(call.Func), name)
			return "", nil, false
		}
		if why := t.pureOwnedBy(name, obj); why != "" {
			t.errorf(call.GetSpan(), "%s %s; the call is unsupported", callText(call.Func), why)
			return "", nil, false
		}
	}
	// A variadic function declared outside this file gets one stub per
	// arity. One stub cannot serve `Sprintf(f, a)` and `Sprintf(f, a, b)`:
	// Viper has no variadic method, so the first call site would fix the
	// shape and every other arity would be a wrong number of arguments.
	perArity := false
	if n := t.variadicArity(call, name, len(args)); n >= 0 {
		name = fmt.Sprintf("%s_%d", name, n)
		perArity = true
	}
	t.stubFor(call.Func, name, len(args), call.Varg)
	if t.argExprs != nil {
		t.argExprs[call] = slices.Clone(args)
	}
	t.boxArgs(call, args)
	// A variadic function translated from this file takes one slice, so a
	// call written f(a, b) has to pack its arguments into one -- which is
	// what Go does. An external one gets a stub per arity instead.
	if !perArity && t.declared[name] && !call.Varg {
		if sig := t.ti.signatureAt(call.Func.GetSpan(), calleeName(call.Func)); sig != nil && sig.Variadic() {
			packed, ok := t.packVariadic(args, sig, len(call.Args), pre, indent)
			if !ok {
				t.errorf(call.GetSpan(), "calling the variadic %s is unsupported here: its arguments cannot be packed into a slice", name)
				return "", nil, false
			}
			args = packed
		}
	}
	// Every site comes through here (`return f()`, `a, b := f()`, defer),
	// so the callee's need for package state is carried up from all of them.
	if t.declared[name] {
		t.noteOwnCall(name)
	}
	held := t.heldArgs(name, args)
	if t.callNeedsTop(call, name) {
		args = append(args, t.top)
	}
	args = append(args, held...)
	if t.callArgs != nil {
		t.callArgs[call] = args
	}
	return name, args, true
}

// callNeedsTop reports whether call's callee's declaration takes the ghost
// top: only declarations this translation emits with a top parameter (own
// functions, methods, lifted closure literals, and the function-value and
// callback trampolines). Stubs, assumed library methods and pure functions
// never take it (T120).
func (t *translator) callNeedsTop(call *gnolang.CallExpr, name string) bool {
	return t.frameMode() && t.topParam[name]
}

// calleeSlot is one actual passed to a declared callee, in parameter order.
type calleeSlot struct {
	name   string
	typ    types.Type
	actual gnolang.Expr
	recv   bool
}

// calleeFieldTerm is one field permission a callee's contract asks of a
// package-variable actual: its Viper location, the Gno spelling of that
// location (for invariant matching), and whether it is a write.
type calleeFieldTerm struct {
	loc   string
	gno   string
	write bool
}

var calleeAccRe = regexp.MustCompile(`\bacc\(\s*\*?([A-Za-z_]\w*)((?:\.\s*[A-Za-z_]\w*)+)\s*(?:,\s*([^()]*))?\s*\)`)

// noteCalleeGlobalFields adds, to the caller's inferred entry permissions,
// the fields a declared callee's contract requires of a package-variable
// actual: &g of a struct-valued variable (an auto-addressed receiver
// included) or a pointer variable g (T119 round 2).
func (t *translator) noteCalleeGlobalFields(call *gnolang.CallExpr, name string) {
	fd := t.ptFuncs[name]
	if fd == nil || t.ti == nil {
		return
	}
	clauses, _ := fd.GetAttribute(calleeClausesAttr).([]string)
	if len(clauses) == 0 {
		return
	}
	calleeTi := t.ptTi[name]
	if calleeTi == nil {
		return
	}
	var slots []calleeSlot
	switch fn := call.Func.(type) {
	case *gnolang.SelectorExpr:
		if t.ti.isPackage(fn.X.GetSpan()) {
			return
		}
		if t.ti.denotesType(fn.X.GetSpan()) {
			for _, a := range call.Args {
				slots = append(slots, calleeSlot{actual: a})
			}
			if len(slots) > 0 {
				slots[0].recv = true
			}
		} else {
			slots = append(slots, calleeSlot{actual: fn.X, recv: true})
		}
	default:
		for _, a := range call.Args {
			slots = append(slots, calleeSlot{actual: a})
		}
	}
	if len(slots) == 0 {
		return
	}
	saveTi := t.ti
	t.ti = calleeTi
	sig := t.signatureOf(fd)
	if sig == nil {
		t.ti = saveTi
		return
	}
	sc := t.scopeFor(fd)
	if sig.Recv() != nil {
		if !slots[0].recv {
			t.ti = saveTi
			return
		}
		slots[0].name = sig.Recv().Name()
		slots[0].typ = sig.Recv().Type()
	} else {
		for i := range slots {
			if i >= sig.Params().Len() {
				break
			}
			slots[i].name = sig.Params().At(i).Name()
			slots[i].typ = sig.Params().At(i).Type()
		}
	}
	t.ti = saveTi
	for _, s := range slots {
		if s.name == "" || !isPointer(s.typ) {
			continue
		}
		g := t.globalActualName(s.actual, s.recv)
		if g == "" {
			continue
		}
		t.ti = calleeTi
		terms := t.calleeClauseFields(clauses, sc, fd, s.name, g)
		t.ti = saveTi
		for _, term := range terms {
			t.noteCalleeGlobalTerm(g, term.loc, term.gno, term.write)
		}
	}
}

// globalActualName names the package variable an actual passes: an explicit
// &g of a struct-valued variable, a pointer variable g, or the receiver g
// auto-addressed by a pointer-receiver method call.
func (t *translator) globalActualName(a gnolang.Expr, recv bool) string {
	switch x := a.(type) {
	case *gnolang.RefExpr:
		n, ok := x.X.(*gnolang.NameExpr)
		if !ok || !t.ti.isGlobal(n.GetSpan()) {
			return ""
		}
		if isStructValue(t.ti.at(n.GetSpan())) {
			return string(n.Name)
		}
	case *gnolang.NameExpr:
		if !t.ti.isGlobal(x.GetSpan()) {
			return ""
		}
		typ := t.ti.at(x.GetSpan())
		if isPointer(typ) {
			return string(x.Name)
		}
		if recv && isStructValue(typ) {
			return string(x.Name)
		}
	}
	return ""
}

// calleeClauseFields reads one callee parameter's acc clauses and returns the
// matching global field terms, a full share for owns and a read share for
// reads; the Viper path comes from the callee's own spec scope. A package
// invariant the callee's generated contract carries can raise a read share
// to a full one: the caller must hold what the generated requires asks, not
// what the `// @` text guessed (T119 round 4).
func (t *translator) calleeClauseFields(clauses []string, sc *specScope, fd *gnolang.FuncDecl, param, global string) []calleeFieldTerm {
	var out []calleeFieldTerm
	for _, c := range clauses {
		for _, m := range calleeAccRe.FindAllStringSubmatch(c, -1) {
			if m[1] != param {
				continue
			}
			path := strings.ReplaceAll(m[2], " ", "")
			if path == "" {
				continue
			}
			share := strings.TrimSpace(m[3])
			write := share == "" || share == "write" || share == "1"
			if !write && t.invariantFieldFull(global, path) {
				write = true
			}
			encoded, err := t.specExpr(param+path, sc, fd)
			if err != "" || encoded == "" {
				continue
			}
			encoded = strings.TrimSpace(encoded)
			suffix, ok := strings.CutPrefix(encoded, param+".")
			if !ok || suffix == "" {
				continue
			}
			out = append(out, calleeFieldTerm{
				loc:   globalLoc(global) + "." + suffix,
				gno:   global + path,
				write: write,
			})
		}
	}
	return out
}

// invariantFieldFull reports whether a package invariant names the
// package-variable field global.path with a full share: owns, or an acc
// with no share, `write` or `1`. Such a term appears in a callee's
// generated requires whenever the callee owes the invariant, and the caller
// must match that share.
func (t *translator) invariantFieldFull(global, path string) bool {
	loc := regexp.QuoteMeta(global + path)
	owns := regexp.MustCompile(`\bowns\(\s*` + loc + `\s*\)`)
	full := regexp.MustCompile(`\bacc\(\s*` + loc + `\s*(?:,\s*([^()]*?))?\s*\)`)
	for _, inv := range t.invariants {
		if owns.MatchString(inv) {
			return true
		}
		for _, m := range full.FindAllStringSubmatch(inv, -1) {
			switch strings.TrimSpace(m[1]) {
			case "", "write", "1":
				return true
			}
		}
	}
	return false
}

// packVariadic replaces a call's trailing arguments with one slice holding
// them, which is the single parameter the callee declares.
func (t *translator) packVariadic(args []string, sig *types.Signature, argc int, pre *[]string, indent string) ([]string, bool) {
	offset := len(args) - argc // 1 when the receiver leads
	if offset < 0 {
		return nil, false
	}
	cut := offset + sig.Params().Len() - 1
	if cut < offset || cut > len(args) {
		return nil, false
	}
	sl, ok := sig.Params().At(sig.Params().Len() - 1).Type().Underlying().(*types.Slice)
	if !ok {
		return nil, false
	}
	field := t.sliceElem(sl)
	if field == "" {
		return nil, false
	}
	rest := args[cut:]
	n := strconv.Itoa(len(rest))
	tmp := t.allocSlice(n, n, field, pre, indent)
	for i, v := range rest {
		*pre = append(*pre, fmt.Sprintf("%saloc(%s.slice_arr, %d).%s := %s", indent, tmp, i, field, v))
	}
	return append(args[:cut:cut], tmp), true
}

// callArg translates one argument. Where the parameter is bound to a
// callback contract, the value supplied has to meet it: a literal is lifted
// carrying the contract's clauses, and a callback already bound to the same
// contract is passed through. Anything else is refused -- the call site is
// the only place the obligation can be discharged.
func (t *translator) callArg(a gnolang.Expr, contract string, ctx []string, iterGlobal string, pre *[]string, indent string) string {
	if contract == "" {
		return t.expr(a, pre, indent)
	}
	// A contract with context (an iteration callback) is supplied by a
	// literal: the tree and the range are parameters of the lifted method,
	// so a named function or a value cannot carry them.
	if len(ctx) > 0 {
		if _, ok := a.(*gnolang.FuncLitExpr); !ok {
			t.errorf(a.GetSpan(), "an iteration callback supplied where %s is required must be a function literal: the walk supplies its tree and range", contract)
			return "0"
		}
	}
	if sv, ok := a.(*gnolang.SelectorExpr); ok && !t.ti.isPackage(sv.X.GetSpan()) {
		if m := t.ti.methodOf(sv.GetSpan(), string(sv.Sel)); m != nil {
			return t.methodValue(sv, m, contract, pre, indent)
		}
	}
	if c, what, ok := t.fnPlace(a); ok {
		if g := t.globalRoot(a); g != "" {
			t.errorf(a.GetSpan(), "supplying %s where %s is required is unsupported: it is read through the package-level %s, whose permission and env the call does not carry", what, contract, g)
			return "0"
		}
		if c != contract {
			why := "it has no `// @ slot` contract"
			if c != "" {
				why = "it is a slot bound to " + c
			}
			t.errorf(a.GetSpan(), "supplying %s where %s is required is unsupported: %s", what, contract, why)
			return "0"
		}
		return t.expr(a, pre, indent)
	}
	if what := describeArg(a); what != "" && t.namesSelf(contract) {
		if n, ok := a.(*gnolang.NameExpr); !ok || t.callbackOf[string(n.Name)] != contract {
			t.errorf(a.GetSpan(), "supplying %s where %s is required is unsupported: %s names self, "+
				"and self has a binding only for a method value", what, contract, contract)
			return "0"
		}
	}
	switch v := a.(type) {
	case *gnolang.FuncLitExpr:
		save := t.litContract
		saveCtx, saveIter := t.litCtx, t.litIterGlobal
		t.litContract, t.litCtx, t.litIterGlobal = contract, ctx, iterGlobal
		out := t.expr(a, pre, indent)
		t.litContract, t.litCtx, t.litIterGlobal = save, saveCtx, saveIter
		return out
	case *gnolang.NameExpr:
		if t.callbackOf[string(v.Name)] == contract {
			return t.expr(a, pre, indent)
		}
		if g := t.pkgFuncNamed(v); g != "" {
			if !t.addFit(contract, g, v) {
				return "0"
			}
			return t.namedClosure(pre, indent)
		}
		if g := t.fnAlias[string(v.Name)]; g != "" {
			if !t.addFit(contract, g, v) {
				return "0"
			}
			t.slotUse = true
			defer func() { t.slotUse = false }()
			return t.expr(a, pre, indent)
		}
	}
	t.errorf(a.GetSpan(),
		"a callback supplied where %s is required must be a function literal, a package function, or a parameter bound to %s",
		contract, contract)
	return "0"
}

// describeArg names a function value for a refusal, or "" for anything else.
func describeArg(a gnolang.Expr) string {
	switch v := a.(type) {
	case *gnolang.FuncLitExpr:
		return "a function literal"
	case *gnolang.NameExpr:
		return string(v.Name)
	}
	return ""
}

// namesSelf: some clause of contract speaks of a method value's receiver.
func (t *translator) namesSelf(contract string) bool {
	for _, c := range t.contractClauses[contract] {
		if strings.Contains(c, selfMark) {
			return true
		}
	}
	return false
}

// selfClauses translates contract's clauses on `self` for a receiver of
// type recv: the requires and ensures, which must agree, since the value
// carries them in its env across every call.
func (t *translator) selfClauses(contract string, recv types.Type, at gnolang.Expr) ([]string, bool) {
	var req, ens []string
	sc := &specScope{names: map[string]types.Type{"self": recv}, pkg: t.ti.pkg}
	for _, c := range t.contractClauses[contract] {
		for _, part := range strings.Split(c, "\n") {
			head, rest, ok := strings.Cut(part, selfMark)
			if !ok {
				continue
			}
			kw := strings.TrimSpace(head)
			line := kw + " " + rest
			out, err := t.specExpr(strings.TrimSpace(rest), sc, nil)
			if err != "" {
				if at != nil {
					t.errorf(at.GetSpan(), "in `%s` of %s: a clause naming self may name nothing else: %s", line, contract, err)
				}
				return nil, false
			}
			if kw == "requires" {
				req = append(req, out)
			} else {
				ens = append(ens, out)
			}
		}
	}
	if !slices.Equal(req, ens) && at != nil {
		t.errorf(at.GetSpan(), "%s's clauses on self are unsupported unless its requires and ensures say the same: "+
			"the value carries them across every call", contract)
		return nil, false
	}
	return req, true
}

// methodValue is x.M entering a slot bound to contract: a closure whose env
// holds the receiver and C's clauses on self, owed fit_C_T_M.
func (t *translator) methodValue(v *gnolang.SelectorExpr, m *types.Func, contract string, pre *[]string, indent string) string {
	refuse := func(why string) string {
		t.errorf(v.GetSpan(), "passing the method value .%s where %s is required is unsupported: %s", v.Sel, contract, why)
		return "0"
	}
	sig, _ := m.Type().(*types.Signature)
	if sig == nil || sig.Recv() == nil || len(t.ti.embedPath(v.GetSpan(), string(v.Sel))) > 0 {
		return refuse("its receiver is promoted or unknown")
	}
	recvT := sig.Recv().Type()
	name := methodName(t.typeNameOf(recvT), string(v.Sel))
	vt := t.viperOf(recvT)
	if !t.declared[name] || vt == "" || types.IsInterface(recvT) {
		return refuse("it is not a method this package declares")
	}
	_, rPtr := recvT.(*types.Pointer)
	_, xPtr := nonNil(t.ti.at(v.X.GetSpan())).(*types.Pointer)
	switch {
	case rPtr && !xPtr:
		return refuse("its pointer receiver is the address of a value, which has no location in this encoding")
	case !rPtr && xPtr && !isStructValue(recvT):
		return refuse("its value receiver is read through a pointer whose cell this cannot read")
	}
	self, ok := t.selfClauses(contract, recvT, v)
	if !ok || !t.addFit(contract, name, v) {
		return "0"
	}
	t.fitRecv[fitReq{contract, name}] = recvT
	recv := t.expr(v.X, pre, indent)
	if !rPtr && (xPtr || t.encodedType(v.X) == "Ref") {
		if recv, ok = t.derefToValue(recv, recvT); !ok {
			return refuse("its value receiver cannot be read out of the object it sits in")
		}
	}
	t.litCount++
	tag := t.litCount
	field := t.escapeDerived(fmt.Sprintf("mv%d_self", tag))
	t.envFields = append(t.envFields, fmt.Sprintf("field %s: %s\n", field, vt))
	own := []string{fmt.Sprintf("acc(%s.%s, 1/2)", envParam, field)}
	for _, c := range self {
		own = append(own, reSelf.ReplaceAllString(c, envParam+"."+field))
	}
	t.envOf[tag] = own
	t.envTags = append(t.envTags, tag)
	obj := t.fresh("Ref")
	*pre = append(*pre,
		fmt.Sprintf("%svar %s: Ref", indent, obj),
		fmt.Sprintf("%s%s := new(%s)", indent, obj, field),
		fmt.Sprintf("%sinhale closureTag(%s) == %d", indent, obj, tag),
		fmt.Sprintf("%s%s.%s := %s", indent, obj, field, recv),
		fmt.Sprintf("%sfold ClosureEnv(%s)", indent, obj))
	t.closeAfter = append(t.closeAfter, obj)
	return obj
}

// fitReq is one (function, contract) pair: a value of g entered a slot
// bound to C, so fit_C_g must prove g meets C.
type fitReq struct{ contract, fn string }

// pkgFuncNamed is the Viper name of the package function x names, or "".
func (t *translator) pkgFuncNamed(x *gnolang.NameExpr) string {
	name := ident(string(x.Name))
	if t.locals[string(x.Name)] || !t.declared[name] || t.pure[name] ||
		t.ti.externFuncAt(x.GetSpan(), string(x.Name)) != nil {
		return ""
	}
	if _, ok := nonNil(t.ti.at(x.GetSpan())).(*types.Signature); !ok {
		return ""
	}
	return name
}

// addFit records that g must meet contract, once per pair.
func (t *translator) addFit(contract, g string, at gnolang.Expr) bool {
	sig, _ := nonNil(t.ti.at(at.GetSpan())).(*types.Signature)
	if sig == nil || sig.Variadic() || sig.Params().Len() != len(t.contractParams[contract]) ||
		sig.Results().Len() != t.results[contract+"_call"] {
		t.errorf(at.GetSpan(), "%s supplied where %s is required must have the shape %s",
			g, contract, t.contractSig[contract])
		return false
	}
	req := fitReq{contract, g}
	if !slices.Contains(t.fits, req) {
		t.fits = append(t.fits, req)
		t.bindings = append(t.bindings, fmt.Sprintf("fit_%s_%s checks %s against %s", contract, g, g, contract))
	}
	return true
}

// boxArgs wraps a struct value passed where the callee declares an
// interface. A struct value is an ADT and an interface value is a reference,
// so the two need an explicit, injective bridge.
func (t *translator) boxArgs(call *gnolang.CallExpr, args []string) {
	sig := t.ti.signatureAt(call.Func.GetSpan(), calleeName(call.Func))
	if sig == nil {
		return
	}
	// f(g()) passes g's results, so their types are g's declared ones.
	n, argType := len(call.Args), func(i int) types.Type { return t.ti.at(call.Args[i].GetSpan()) }
	_, isig := t.multiArg(call)
	if isig != nil {
		n, argType = isig.Results().Len(), func(i int) types.Type { return isig.Results().At(i).Type() }
	}
	offset := len(args) - n // 1 when the receiver leads
	if offset < 0 {
		return
	}
	if offset == 1 && sig.Recv() != nil && types.IsInterface(sig.Recv().Type()) {
		args[0] = t.box(args[0], t.ti.at(call.Func.GetSpan()))
	}
	for i := 0; i < n; i++ {
		// A heap-held struct field passed where a value is declared: Gno
		// copies it, so the callee gets the fields, not the object.
		if sel, isSel := call.Args[min(i, len(call.Args)-1)].(*gnolang.SelectorExpr); isSel && isig == nil {
			if key := t.refStructOf(sel); key != "" {
				if v, ok := t.derefToValue(args[offset+i], t.ti.at(sel.GetSpan())); ok {
					args[offset+i] = v
				}
			}
		}
		p := sig.Params()
		if p.Len() == 0 {
			break
		}
		at := i
		if at >= p.Len() {
			if !sig.Variadic() {
				break
			}
			at = p.Len() - 1
		}
		want := p.At(at).Type()
		// A variadic parameter is declared as a slice, but each argument
		// passed in its place has the element type -- unless the call
		// spreads a slice with `xs...`, where the slice itself is passed.
		if sig.Variadic() && at == p.Len()-1 && !call.Varg {
			if sl, ok := want.(*types.Slice); ok {
				want = sl.Elem()
			}
		}
		if types.IsInterface(want) {
			args[offset+i] = t.box(args[offset+i], argType(i))
		}
	}
}

// box lifts a struct value into a reference, declaring the bridge the first
// time the file needs it.
func (t *translator) box(value string, typ types.Type) string {
	if typ == nil {
		return value
	}
	if t.eqModeled(typ) {
		k := types.TypeString(typ, nil)
		if t.ifaceBoxed == nil {
			t.ifaceBoxed = map[string]bool{}
		}
		t.ifaceBoxed[k] = true
		if span, ok := t.ifacePending[k]; ok {
			delete(t.ifacePending, k)
			t.refuseIfaceEq(k, span)
		}
	}
	if t.isNilRef(typ) {
		return t.boxPtr(value, typ)
	}
	// A basic value in an interface: boxing is total and injective, so the
	// value survives a later assertion.
	if t.frameMode() && isRuntimeRealmType(typ) {
		return value // the frame model's realm value is already a Ref
	}
	if !isStructValue(typ) {
		if op := t.basicBox(typ); op != "" {
			return fmt.Sprintf("%s(%s)", op, value)
		}
		if op := t.arrIfaceBox(typ); op != "" {
			return fmt.Sprintf("box_%s(%s)", op, value)
		}
		return value
	}
	adt := t.adtFor(typ)
	if adt == "" {
		return value
	}
	name := strings.TrimSuffix(adt, "_v")
	t.boxDomain(name, adt)
	return fmt.Sprintf("box_%s(%s)", name, value)
}

// boxPtr is a pointer stored in an interface: the pointer itself, except a
// nil one (a non-nil interface holding a typed nil) and a retag class pointer,
// whose box carries its static type; unboxPtr undoes both.
func (t *translator) boxPtr(value string, typ types.Type) string {
	nb := t.nilBox(typ)
	if nb == "" {
		return value
	}
	live := value
	if g, ok := t.retagBox(typ); ok {
		live = fmt.Sprintf("gnoRetag(%s, %d)", value, g)
	}
	return fmt.Sprintf("(%s == null ? %s : %s)", value, nb, live)
}

// unboxPtr is the pointer of type typ an interface base holds, given its test.
func (t *translator) unboxPtr(base, nb string, typ types.Type) string {
	live := base
	if _, ok := t.retagBox(typ); ok {
		live = fmt.Sprintf("gnoUnretag(%s)", base)
	}
	return fmt.Sprintf("(%s == %s ? null : %s)", base, nb, live)
}

// nilBox is the interface holding a nil of pointer type typ: not nil, and
// tagged apart from every live pointer, so x.(*T) can give the nil back.
func (t *translator) nilBox(typ types.Type) string {
	key := t.tagKey(typ)
	if key == "" {
		return ""
	}
	// The name keys on the type's identity spelling, whose qualifier is the
	// package PATH: tagKey is not injective over types (*map[string]int and
	// *map_string_int share one key). The tag below still keys on tagKey.
	name := nilBoxName(nilBoxTypeString(typ))
	if k := "nilbox " + name; t.extern[k] == "" {
		t.extern[k] = fmt.Sprintf(`// a nil %s held by an interface: not nil, tagged apart from a live one
domain NilBox_%s {
  function %s(): Ref
  axiom { %s() != null && typeOf(%s()) == %d }
}
`, key, strings.TrimPrefix(name, "nilBox_"), name, name, name, t.tagOf("nil "+key))
		t.externOrder = append(t.externOrder, k)
	}
	return name + "()"
}

// basicBox names the bridge that lifts a value of a basic or named basic
// type into an interface; "" for any other type. Each distinct type has a
// bridge and a tag of its own: any(int64(1)) != any(1), as on the VM.
func (t *translator) basicBox(typ types.Type) string {
	basic, isBasic := types.Unalias(typ).(*types.Basic)
	if n, ok := types.Unalias(typ).(*types.Named); ok {
		if _, ok := n.Underlying().(*types.Basic); !ok {
			return ""
		}
	} else if !isBasic {
		return ""
	}
	if isBasic && basic.Info()&types.IsUntyped != 0 {
		typ = types.Default(basic)
	}
	vt := t.viperOf(typ)
	unbox := map[string]string{"Int": "unboxInt", "Bool": "unboxBool", "Seq[Int]": "unboxStr", "Flt": "unboxFlt"}[vt]
	key := t.tagKey(typ)
	if unbox == "" || key == "" {
		return ""
	}
	if isBasic {
		switch basicName(basic) {
		case "int":
			return "boxInt"
		case "bool":
			return "boxBool"
		case "string":
			return "boxStr"
		case "float64":
			return "boxFlt"
		}
	}
	// The short name, unless another type already holds it: mangleType is
	// not injective, and a shared box would share its tag (C7-4).
	name := key
	if n, ok := types.Unalias(typ).(*types.Named); ok {
		name = t.namedKey(n)
	}
	name = mangleType(name)
	if d := t.extern["boxnamed "+name]; d != "" && !strings.HasPrefix(d, "// a "+key+" seen") {
		name = "X" + strings.TrimPrefix(nilBoxName(nilBoxTypeString(typ)), "nilBox_")
	}
	if k := "boxnamed " + name; t.extern[k] == "" {
		t.extern[k] = fmt.Sprintf(`// a %s seen as an interface: injective, and tagged %s alone, not as its underlying type
domain BoxNamed_%s {
  function boxN_%s(v: %s): Ref
  axiom { forall v: %s :: {boxN_%s(v)} %s(boxN_%s(v)) == v && typeOf(boxN_%s(v)) == %d }
}
`, key, key, name, name, vt, vt, name, unbox, name, name, t.tagOf(key))
		t.externOrder = append(t.externOrder, k)
	}
	return "boxN_" + name
}

// boxDomain declares the bridge between a struct value and the reference an
// interface holds. Injective, and it remembers the tag: that is what makes
// a later assertion mean something.
func (t *translator) boxDomain(name, adt string) {
	key := "box " + name
	if t.extern[key] != "" {
		return
	}
	t.extern[key] = fmt.Sprintf(`// %s by value, seen as an interface: an injective bridge
domain Box_%s {
  function box_%s(v: %s): Ref
  function unbox_%s(r: Ref): %s
  axiom { forall v: %s :: {box_%s(v)} unbox_%s(box_%s(v)) == v }
  axiom { forall v: %s :: {box_%s(v)} typeOf(box_%s(v)) == %d }
}
`, name, name, name, adt, name, adt, adt, name, name, name, adt, name, name, t.tagOf(structTag(name)))
	t.externOrder = append(t.externOrder, key)
}

// arrIfaceBox declares the bridge lifting a float-holding array value into an
// interface and names it, or "" for any other array: ifaceEq reads it back
// to compare elements through fEq (A159).
func (t *translator) arrIfaceBox(typ types.Type) string {
	arr, ok := typ.Underlying().(*types.Array)
	if !ok || !hasFloat(typ) {
		return ""
	}
	// Float elements only: the length axiom below covers one level.
	if b, ok := arr.Elem().Underlying().(*types.Basic); !ok || b.Info()&types.IsFloat == 0 || arr.Len() > 64 {
		return ""
	}
	vt, key := t.viperOf(typ), t.tagKey(typ)
	if !strings.HasPrefix(vt, "Seq[") || key == "" {
		return ""
	}
	name := "arr_" + mangleType(key)
	if k := "boxarr " + name; t.extern[k] == "" {
		t.extern[k] = fmt.Sprintf(`// a %s by value, seen as an interface: an injective bridge
domain Box_%s {
  function box_%s(v: %s): Ref
  function unbox_%s(r: Ref): %s
  axiom { forall v: %s :: {box_%s(v)} unbox_%s(box_%s(v)) == v && typeOf(box_%s(v)) == %d }
  axiom { forall r: Ref :: {unbox_%s(r)} typeOf(r) == %d ==> |unbox_%s(r)| == %d }
}
`, key, name, name, vt, name, vt, vt, name, name, name, name, t.tagOf(key), name, t.tagOf(key), name, arr.Len())
		t.externOrder = append(t.externOrder, k)
	}
	return name
}

// importedValue names a package-level variable of another package and
// declares it abstractly: we have no contract for it, so it stands for any
// value of its type.
func (t *translator) importedValue(x *gnolang.SelectorExpr) string {
	pkg := ""
	if n, ok := x.X.(*gnolang.NameExpr); ok {
		pkg = string(n.Name)
	}
	// A function passed as a value is refused, as one of this package is:
	// it would share its name with the stub a call to it declares.
	if t.ti.externFuncAt(x.GetSpan(), string(x.Sel)) != nil {
		t.errorf(x.GetSpan(), "using %s.%s as a value is unsupported: it is a function, "+
			"and a function is not a value here", pkg, x.Sel)
		return "null"
	}
	if path := t.ti.missingImport(x.X.GetSpan()); path != "" {
		t.errorf(x.GetSpan(), "import %s not found: there is no declaration of %s to read", path, x.Sel)
		return "null"
	}
	name := ident(pkg + "_" + string(x.Sel))
	if t.extern[name] == "" && !t.declared[name] {
		typ := t.viperOf(t.ti.at(x.GetSpan()))
		if typ == "" {
			typ = "Ref"
		}
		t.declared[name] = true
		t.extern[name] = fmt.Sprintf(
			"// %s.%s, declared in another package: any value of its type\nfunction %s(): %s\n",
			pkg, x.Sel, name, typ)
		t.externOrder = append(t.externOrder, name)
	}
	return name + "()"
}

// globalValue names a package-level variable. Viper has no globals, so it
// becomes a function with no body: any value of its type, which is all we
// can honestly say about a variable the package may assign anywhere.
func (t *translator) globalValue(name string, span gnolang.Span) string {
	// One the package assigns to needs a location, not a value.
	if _, written := t.globals[name]; written {
		t.touchGlobal(name, false)
		return t.globalSlot(name)
	}
	return t.constGlobal(name, t.ti.at(span))
}

// stubFor declares a function the file calls but does not declare -- one from
// a sibling file of the same package, or from an import. The stub has no
// body and no contract, so it constrains nothing: that is the honest reading
// of an external whose specification we have not been given.
func (t *translator) stubFor(fn gnolang.Expr, name string, argc int, spread bool) {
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
	// forgotten after the call (T250).
	noop := t.adoptClauselessAssume(obj)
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

// shippedClauselessFor finds the shipped clause-less declaration for obj,
// resolved through the type checker and bound by package path and Go name.
func (t *translator) shippedClauselessFor(obj *types.Func) (string, bool) {
	if obj == nil || obj.Pkg() == nil || t.ti == nil || t.ti.pkg == nil {
		return "", false
	}
	if sig, ok := obj.Type().(*types.Signature); !ok || sig.Recv() != nil {
		return "", false
	}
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
			if !dotted || df != obj.Name() {
				continue
			}
			var owner *types.Func
			for _, imp := range t.ti.pkg.Imports() {
				// Origin, not spelling: a user package may be named or pathed
				// like a stdlib one, and only the shipped one is the premise.
				if imp.Path() == dp && t.ti.stdlibPkg[imp.Path()] {
					owner, _ = imp.Scope().Lookup(df).(*types.Func)
				}
			}
			if owner == nil || foreignObjKey(owner) != foreignObjKey(obj) {
				continue
			}
			sig, _ := owner.Type().(*types.Signature)
			if clauselessSignatureMatches(d, sig) {
				return d, true
			}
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
	return oracleClauses()[normClause(decl)]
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

// noteDynamic records a call whose callee is decided at runtime: a
// method on an interface another gno.land package declares. A STATIC
// call into another package cannot come back into this one -- Gno
// forbids import cycles, so the callee cannot even name its caller --
// but an interface value can hold anything, including code that calls
// straight back in. That is the one shape where the model's "the
// callee holds no permission, so it cannot touch this" stops being an
// argument about reachability.
//
// The builtins shim models `realm` and `address` as interfaces too;
// those are VM values, not user code, so they are left out.
func (t *translator) noteDynamic(name string, sig *types.Signature) {
	recv := sig.Recv()
	if recv == nil {
		return
	}
	if _, isIface := recv.Type().Underlying().(*types.Interface); !isIface {
		return
	}
	named, ok := recv.Type().(*types.Named)
	if !ok || named.Obj().Pkg() == nil {
		return
	}
	if strings.HasPrefix(named.Obj().Pkg().Path(), "gno.land/") {
		t.dynamic[name] = true
	}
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
		out := append([]string{}, lines[:i+1]...)
		for _, c := range clauses {
			out = append(out, "  "+c)
		}
		out = append(out, lines[i+1:]...)
		return strings.Join(out, "\n")
	}
	return decl
}

// checkValueRecv refuses a value-receiver method whose body may write a field
// the copy shares with the caller's struct. The only use allowed is a call
// of an assumed method that requires a fractional share of its receiver.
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
	refused := false
	gnolang.Transcribe(fd, func(ns []gnolang.Node, ftyp gnolang.TransField, index int,
		n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
		x, ok := n.(*gnolang.SelectorExpr)
		if stage != gnolang.TRANS_ENTER || refused || !ok || string(x.Sel) != field {
			return n, gnolang.TRANS_CONTINUE
		}
		if base, ok := x.X.(*gnolang.NameExpr); !ok || string(base.Name) != recv {
			return n, gnolang.TRANS_CONTINUE
		}
		if len(ns) >= 2 {
			if sel, ok := ns[len(ns)-1].(*gnolang.SelectorExpr); ok && sel.X == x {
				if call, ok := ns[len(ns)-2].(*gnolang.CallExpr); ok && call.Func == sel &&
					t.readShare[t.methodCallee(sel)] {
					return n, gnolang.TRANS_CONTINUE
				}
			}
		}
		refused = true
		t.errorf(x.GetSpan(), "%s holds %s by value, and %s has pointer methods, so it cannot be used by value: a copy would share the object Go copies, through a value receiver",
			structNameOfGo(typ), ftype, ftype)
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
	}
	return "", "", false
}

// slotStore is the value rhs puts into a slot bound to c. Whatever a
// parameter bound to c accepts is accepted, each owing its fit; a slot or a
// parameter bound to another contract is refused. The slot keeps the env.
func (t *translator) slotStore(what, c string, rhs gnolang.Expr, pre *[]string, indent string) string {
	if n, ok := rhs.(*gnolang.NameExpr); ok && n.Name == "nil" && !t.locals["nil"] {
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
	*pre = append(*pre, fmt.Sprintf("%sassert %s != null // calling a nil slot panics", indent, v))
	if _, global := call.Func.(*gnolang.NameExpr); global {
		t.reenterCalls[call] = true
	}
	return c + "_call", v
}

// slotReentry is the stub a call through a package-level slot is followed
// by: dynamic, so whatever an exported function reaches is forgotten.
const slotReentry = "slot_reentry"

// fnvalueArgLocs is what an opaque call through a function value may write
// through its arguments: each Ref (or slice/map) argument's reachable cells,
// which the handler receives and may change.
func (t *translator) fnvalueArgLocs(name string, call *gnolang.CallExpr) ([]string, []capRef) {
	if !strings.HasPrefix(name, "fnvalue_") {
		return nil, nil
	}
	t.reachSpan = call.GetSpan()
	t.resetIfaceSteps()
	sig, ok := nonNil(t.ti.at(call.Func.GetSpan())).(*types.Signature)
	if !ok {
		return nil, nil
	}
	args := t.callArgs[call]
	var out []string
	var caps []capRef
	for i := 0; i < sig.Params().Len() && i+1 < len(args); i++ {
		out = t.reachOf(out, args[i+1], sig.Params().At(i).Type(), nil, &caps, false)
	}
	return slices.DeleteFunc(out, func(l string) bool { return l == "" }), caps
}

// foreignArgLocs is what a contract-less foreign call may write through its
// arguments: the same reachable cells, with the receiver (if any) first. The
// full signature (receiver included) comes from the callee's declaration, not
// the method-value type of the call expression, which binds the receiver away.
func (t *translator) foreignArgLocs(call *gnolang.CallExpr, foreign bool) ([]string, []capRef) {
	t.reachSpan = call.GetSpan()
	t.resetIfaceSteps()
	var fn *types.Func
	switch f := call.Func.(type) {
	case *gnolang.SelectorExpr:
		if t.ti.isPackage(f.X.GetSpan()) {
			fn = t.ti.externFuncAt(f.GetSpan(), string(f.Sel))
		} else {
			fn = t.ti.methodOf(f.GetSpan(), string(f.Sel))
		}
	case *gnolang.NameExpr:
		fn = t.ti.externFuncAt(f.GetSpan(), string(f.Name))
	}
	if fn == nil {
		return nil, nil
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok {
		return nil, nil
	}
	args := t.callArgs[call]
	// A boxed struct value's reference field is read through a pure unbox with
	// no permission cell to guard: a foreign call through it cannot be bounded.
	refuseBoxed := func(typ types.Type) bool {
		if !foreign {
			return false
		}
		iface, ok := nonNil(typ).(*types.Interface)
		if !ok || !t.ifaceRefuses(typ) {
			return false
		}
		for _, c := range t.ifaceCandidates(iface) {
			if st, ok := nonNil(c).(*types.Struct); ok {
				for i := 0; i < st.NumFields(); i++ {
					if isReference(st.Field(i).Type()) {
						t.refuseReach(typ)
						return true
					}
				}
			}
		}
		return false
	}
	var out []string
	var caps []capRef
	i := 0
	// The receiver precedes the arguments and has the declared receiver type.
	if recv := sig.Recv(); recv != nil && i < len(args) {
		if refuseBoxed(recv.Type()) {
			return nil, nil
		}
		out = t.reachOf(out, args[i], recv.Type(), nil, &caps, false)
		i++
	}
	// f(g()) with several results: call.Args is one tuple, but each result is
	// passed by its declared parameter type, which the tuple type would hide.
	if inner, _ := t.multiArg(call); inner != nil {
		for j := 0; j < sig.Params().Len() && i < len(args); j++ {
			if refuseBoxed(sig.Params().At(j).Type()) {
				return nil, nil
			}
			out = t.reachOf(out, args[i], sig.Params().At(j).Type(), nil, &caps, false)
			i++
		}
		return slices.DeleteFunc(out, func(l string) bool { return l == "" }), caps
	}
	// Each argument's type comes from its declared parameter. A variadic
	// parameter is declared []T but the call site passes flattened T values
	// (unless it spreads a slice), so those remaining arguments take T.
	params := sig.Params()
	for j := 0; j < params.Len() && i < len(args); j++ {
		typ := params.At(j).Type()
		expr := args[i]
		// A boxed argument (any or a local interface) holds the argument's
		// concrete value: what a write through it reaches is that concrete
		// type, not the box, so use the unboxed expression and the argument's
		// static type. A foreign named interface is opaque (its concrete type
		// lives in that package): do not unbox, reach nothing.
		if _, isIface := nonNil(typ).(*types.Interface); isIface && t.ifaceRefuses(typ) {
			if ae := t.argExprs[call]; i < len(ae) {
				expr = ae[i]
			}
			if at := t.ti.at(call.Args[j].GetSpan()); at != nil {
				typ = at
			}
		}
		if sig.Variadic() && j == params.Len()-1 {
			if call.Varg {
				if refuseBoxed(typ) {
					return nil, nil
				}
				out = t.reachOf(out, expr, typ, nil, &caps, false)
				i++
				continue
			}
			elem := typ
			if sl, ok := typ.(*types.Slice); ok {
				elem = sl.Elem()
			}
			// Flattened variadic args take the ELEMENT type. An interface
			// element boxes each concrete value, so unbox it per argument
			// exactly as the non-variadic loop does (att_var1 ...any); a
			// foreign named interface is opaque, so it stays un-unboxed.
			first := params.Len() - 1
			for k := 0; k < len(call.Args)-first && i < len(args); k++ {
				etyp, eexpr := elem, args[i]
				if _, isIface := nonNil(etyp).(*types.Interface); isIface && t.ifaceRefuses(etyp) {
					if ae := t.argExprs[call]; i < len(ae) {
						eexpr = ae[i]
					}
					if at := t.ti.at(call.Args[first+k].GetSpan()); at != nil {
						etyp = at
					}
				}
				out = t.reachOf(out, eexpr, etyp, nil, &caps, false)
				i++
			}
			continue
		}
		if refuseBoxed(typ) {
			return nil, nil
		}
		out = t.reachOf(out, expr, typ, nil, &caps, false)
		i++
	}
	return slices.DeleteFunc(out, func(l string) bool { return l == "" }), caps
}

// capRef captures a reference that is both forgotten and read through for a
// deeper reach: the deeper locs read through tmp (the pre-havoc value) so
// forgetting the reference does not re-aim them at an arbitrary new target.
type capRef struct {
	ref   string // the reference expression, e.g. w.h_W_S
	tmp   string // a fresh local holding its value before the havoc
	typ   string // the Viper type of tmp, e.g. "Ref" or "Seq[Ref]"
	val   bool   // true: a pure value, always readable; skip the perm() guard
	guard string // the heap cell a pure value is read through, if any
}

// cap returns the expression a deeper reach reads through: ref unchanged when
// caps is nil (no capture wanted), else a fresh local the caller must assign
// ref into before the havoc.
func (t *translator) cap(ref string, caps *[]capRef) string {
	return t.capTyped(ref, "Ref", caps)
}

// capTyped is cap for a value whose Viper type is not Ref (an array's Seq).
func (t *translator) capTyped(ref, typ string, caps *[]capRef) string {
	if caps == nil {
		return ref
	}
	tmp := t.fresh(typ)
	*caps = append(*caps, capRef{ref, tmp, typ, false, ""})
	return tmp
}

// capValue captures a pure ADT value (a struct value's reference field). A
// value read through a heap field needs that cell's permission first (T223).
func (t *translator) capValue(ref string, caps *[]capRef) string {
	if caps == nil {
		return ref
	}
	tmp := t.fresh("Ref")
	guard := ""
	if i := strings.LastIndexByte(ref, '.'); i > 0 {
		if parent := ref[:i]; strings.Contains(parent, ".") && !strings.ContainsAny(parent, "()") &&
			!strings.Contains(parent, "_v_") {
			guard = parent
		}
	}
	*caps = append(*caps, capRef{ref, tmp, "Ref", true, guard})
	return tmp
}

// emitCaps writes the capture assignments `tmp := ref` before a havoc, so a
// deeper reach reads the pre-havoc reference value. The read is guarded on
// holding ref, so an unheld reference captures null and its reach is vacuous.
func emitCaps(pre *[]string, indent string, caps []capRef) {
	for _, c := range caps {
		if c.val && c.guard == "" {
			*pre = append(*pre,
				indent+"var "+c.tmp+": "+c.typ,
				indent+c.tmp+" := "+c.ref)
			continue
		}
		cell := c.guard
		if cell == "" {
			cell = c.ref
		}
		empty := "null"
		if strings.HasPrefix(c.typ, "Seq[") {
			empty = c.typ + "()"
		}
		*pre = append(*pre,
			indent+"var "+c.tmp+": "+c.typ,
			indent+"if (perm("+cell+") > none) {",
			indent+"  "+c.tmp+" := "+c.ref,
			indent+"} else {",
			indent+"  "+c.tmp+" := "+empty,
			indent+"}")
	}
}

// reachBlocked reports whether a write through an argument of type typ reaches
// nothing this model owns: a realm value is an identity marker in any mode (in
// frame mode `chain/runtime`.Realm is the same value), and an opaque imported
// object's fields belong to its own package.
func (t *translator) reachBlocked(typ types.Type) bool {
	d := deref(typ)
	if isRealmType(d) || t.frameMode() && isRuntimeRealmType(d) {
		return true
	}
	m := t.objModelAt(d)
	return m != nil && m.opaque
}

// refuseReach rejects the whole package: a contract-less call may write
// through an argument of type typ whose reach the model cannot bound, so the
// package is refused by name rather than the argument framed. Framing an
// unbounded reach is the unsound direction; refusing loses only completeness.
func (t *translator) refuseReach(typ types.Type) {
	name := t.typeNameOf(typ)
	if name == "" && typ != nil {
		name = typ.String()
	}
	t.errorf(t.reachSpan, "a contract-less call may write through its %s argument, whose reach the model cannot bound", name)
}

// sealedType reports whether typ names a foreign struct this output cannot
// open: every field unexported, no declaration naming one, no special model.
// Its reach stops there, self-reference included (T235 S1).
func (t *translator) sealedType(typ types.Type) bool {
	if typ == nil {
		return false
	}
	typ = types.Unalias(deref(typ))
	named, ok := typ.(*types.Named)
	if !ok || t.isLocalPkg(named.Obj().Pkg()) {
		return false
	}
	st, ok := named.Underlying().(*types.Struct)
	if !ok || t.reachBlocked(typ) {
		return false
	}
	text := ""
	if t.ti != nil {
		text = t.ti.declText
	}
	if text == "" {
		return false // no declaration text: do not guess sealed
	}
	key := t.structKeyOf(named)
	if key == "" {
		return false
	}
	// An embedded field is promoted: the package can name its cells (T235r2 A).
	// A field the body selects is likewise nameable, in any translated file.
	if t.fieldSel != nil && t.fieldSel[identityTypeString(named)] {
		return false
	}
	for i := 0; i < st.NumFields(); i++ {
		f := st.Field(i)
		if f.Embedded() || f.Exported() || strings.Contains(text, key+"_"+f.Name()) {
			return false
		}
	}
	return true
}

// ifaceRefuses reports whether a write through an interface value reaches
// heap the model cannot bound: `any`, `error` and a local interface can box a
// tracked value, so they refuse; a named interface from another package is
// opaque (its implementations live there and the caller holds no permission),
// so it reaches nothing.
func (t *translator) ifaceRefuses(typ types.Type) bool {
	named, ok := types.Unalias(typ).(*types.Named)
	return !ok || t.isLocalPkg(named.Obj().Pkg())
}

// reachOf appends to out the cells a callee may write through one argument of
// the given type held in expr, transitively: a pointer's pointee fields, a
// slice's backing elements, a map's contents, a struct value's reference
// fields, and the referent of a pointer to a non-struct. Shared by
// fnvalueArgLocs and foreignArgLocs. path holds the types seen on the chain:
// a repeat is a self-referring type, refused. caps collects captured refs.
func (t *translator) reachOf(out []string, expr string, typ types.Type, path []string, caps *[]capRef, union bool) []string {
	if t.reachBlocked(typ) || expr == "null" {
		return out // a nil literal reaches nothing
	}
	switch ty := nonNil(typ).(type) {
	case *types.Pointer:
		return append(out, t.argFieldLocs(expr, ty, path, caps, union)...)
	case *types.Slice:
		if r := t.sliceArgReach(expr, ty, path, union); r != "" {
			out = append(out, r)
		}
		if e := t.sliceArgElem(expr, ty, union); e != "" {
			out = append(out, e)
		}
		return out
	case *types.Map:
		m := t.mapField(ty)
		if m == "" {
			return out
		}
		if r := t.mapArgReach(expr, expr+"."+m, ty, path, union); r != "" {
			out = append(out, r)
		}
		return append(out, expr+"."+m)
	case *types.Struct:
		if isEmptyStruct(typ) {
			return out // empty struct has zero fields and cannot reach mutable heap
		}
		return t.structValueReach(out, expr, typ, path, caps, union)
	case *types.Array:
		// An array is copied by value, but its elements may alias the
		// caller's heap: reach through each of the fixed number. The field is
		// re-aimed, so an element ref read through the re-aimed seq would
		// point at an arbitrary target; capture the whole value first, and
		// reach the elements through it (an alias like p == a[0] survives).
		out = append(out, arrayLenPrefix+strconv.FormatInt(ty.Len(), 10)+":"+expr)
		deep := expr
		// Capture only a re-aimed heap field (a field access); a local array
		// passed by value is not re-aimed and has no readable permission, and
		// an element of an already-captured array is frozen by that capture.
		if caps != nil && !t.reachValue && strings.Contains(expr, ".") && !strings.Contains(expr, "[") {
			if vt := t.viperOf(typ); vt != "" {
				deep = t.capTyped(expr, vt, caps)
			}
		}
		for i := 0; i < int(ty.Len()); i++ {
			out = t.reachOf(out, fmt.Sprintf("%s[%d]", deep, i), ty.Elem(), path, caps, union)
		}
		return out
	case *types.Interface:
		// An interface value's static type names no cell: forget the union of
		// what every candidate implementer reaches (T223, R1-R10).
		return t.ifaceUnion(out, expr, typ, ty, path, caps)
	case *types.Basic:
		return out // a scalar value reaches nothing mutable
	case *types.Signature:
		// A function value, wherever reached, is the escape model's job
		// (mayRunLiteral, lendEnv, escapeScan): it adds no cell here (C45).
		return out
	default:
		// A channel or unresolved type reaches heap the model cannot
		// enumerate: refuse, never frame.
		t.refuseReach(typ)
		return out
	}
}

// ifaceUnion appends the reach of an interface-typed location: the union over
// every candidate implementer (T223). A repeated type on the path, or a
// candidate the walk cannot bound, refuses the function.
func (t *translator) ifaceUnion(out []string, expr string, typ types.Type, iface *types.Interface, path []string, caps *[]capRef) []string {
	key := "iface:" + identityTypeString(typ)
	if slices.Contains(path, key) {
		t.noteWide(typ)
		return out
	}
	path = append(slices.Clone(path), key)
	if t.invalidTypeAt(typ) {
		t.refuseReach(typ)
		return out
	}
	for _, cand := range t.ifaceCandidates(iface) {
		if t.invalidTypeAt(cand) {
			t.refuseReach(cand)
			continue
		}
		fn := false
		if why := t.strictBlocked(cand, map[types.Type]bool{}, &fn); why != "" {
			t.refuseReach(cand)
			continue
		}
		if t.sealedType(cand) {
			continue // a sealed implementer contributes no cell and no refusal (T235)
		}
		n := len(t.errs)
		out = t.ifaceCandidateReach(out, expr, cand, path, caps, true)
		if len(t.errs) > n {
			return out // one refusal reason is enough
		}
		if len(out) > ifaceTermsMax {
			t.refuseReach(typ) // more cells than any honest forget names
			return out
		}
	}
	return out
}

const ifaceTermsMax = 4000

// ifaceStep charges one candidate walk against the current forget's budget.
// Exceeding it refuses: a union whose expansion is this large is not bounded.
func (t *translator) ifaceStep() bool {
	if t.ti == nil {
		return true
	}
	t.ti.ifaceSteps++
	return t.ti.ifaceSteps <= 5000
}

// resetIfaceSteps starts a fresh budget for one call's or variable's reach.
func (t *translator) resetIfaceSteps() {
	if t.ti != nil {
		t.ti.ifaceSteps = 0
	}
}

// ifaceCandidates lists every type that implements iface, from the package
// scope and every recorded type, each as T and *T (T223 R2). Deterministic.
func (t *translator) ifaceCandidates(iface *types.Interface) []types.Type {
	if t.ti == nil {
		return nil
	}
	ck := identityTypeString(iface)
	if c, ok := t.ti.ifaceCands[ck]; ok {
		return c
	}
	type entry struct {
		key string
		typ types.Type
	}
	var entries []entry
	seen := map[string]bool{}
	add := func(typ types.Type) {
		if typ == nil {
			return
		}
		if _, isIface := nonNil(typ).(*types.Interface); isIface {
			return // an interface is not a concrete implementer
		}
		switch nonNil(typ).(type) {
		case *types.Tuple, *types.TypeParam, *types.Union:
			return // not a type a value can have
		case *types.Basic:
			if typ.Underlying().(*types.Basic).Info()&types.IsUntyped != 0 {
				return // an untyped constant is not a dynamic type
			}
		case *types.Pointer:
			switch e := nonNil(typ.Underlying().(*types.Pointer).Elem()).(type) {
			case *types.Tuple, *types.TypeParam, *types.Union:
				return // a pointer to something no value can have
			case *types.Basic:
				if e.Info()&types.IsUntyped != 0 {
					return
				}
			}
		}
		if !types.Implements(typ, iface) {
			return
		}
		k := identityTypeString(typ)
		if seen[k] {
			return
		}
		seen[k] = true
		entries = append(entries, entry{k, typ})
	}
	addBoth := func(typ types.Type) {
		add(typ)
		switch nonNil(typ).(type) {
		case *types.Interface:
			return // *I is the same union one cell down: do not recurse into it
		case *types.Pointer:
			return // *(*N) is a pointer to a pointer: the pointer itself is enough
		}
		add(types.NewPointer(typ))
	}
	if t.ti.pkg != nil {
		for _, name := range t.ti.pkg.Scope().Names() {
			if t.ti.builtinTypes[name] {
				continue
			}
			if tn, ok := t.ti.pkg.Scope().Lookup(name).(*types.TypeName); ok {
				addBoth(tn.Type())
			}
		}
	}
	for _, typ := range t.ti.candidates {
		addBoth(typ)
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].key < entries[j].key })
	out := make([]types.Type, len(entries))
	for i := range entries {
		out[i] = entries[i].typ
	}
	if t.ti.ifaceCands == nil {
		t.ti.ifaceCands = map[string][]types.Type{}
	}
	t.ti.ifaceCands[ck] = out
	return out
}

// invalidTypeAt memoizes invalidType per type: the union asks it of every
// candidate at every interface it meets (T223 R7).
func (t *translator) invalidTypeAt(typ types.Type) bool {
	if t.ti == nil {
		return invalidType(typ, map[types.Type]bool{})
	}
	if v, ok := t.ti.invalid[typ]; ok {
		return v
	}
	v := invalidType(typ, map[types.Type]bool{})
	if t.ti.invalid == nil {
		t.ti.invalid = map[types.Type]bool{}
	}
	t.ti.invalid[typ] = v
	return v
}

// ifaceCandidateReach walks one candidate the way T223 R3 says: a pointer to a
// struct like a *N variable, a struct value through its box, and a named
// slice, map or pointer as that type. Anything else refuses.
func (t *translator) ifaceCandidateReach(out []string, expr string, cand types.Type, path []string, caps *[]capRef, union bool) []string {
	if !t.ifaceStep() {
		t.refuseReach(cand)
		return out
	}
	switch u := nonNil(cand).(type) {
	case *types.Pointer:
		if _, ok := u.Elem().Underlying().(*types.Array); ok {
			t.refuseReach(cand) // a pointer to an array: no cell the model can name
			return out
		}
		if _, ok := nonNil(u.Elem()).(*types.Pointer); ok {
			t.refuseReach(cand) // **T is not a case the walk bounds
			return out
		}
		return t.reachOf(out, expr, cand, path, caps, union)
	case *types.Struct:
		adt := t.adtFor(cand)
		if adt == "" {
			t.refuseReach(cand) // no value encoding for it
			return out
		}
		name := strings.TrimSuffix(adt, "_v")
		t.boxDomain(name, adt)
		return t.structValueReach(out, "unbox_"+name+"("+expr+")", cand, path, caps, union)
	case *types.Slice, *types.Map:
		return t.reachOf(out, expr, cand, path, caps, union)
	case *types.Signature:
		return out // function values are the escape model's (C45)
	case *types.Basic:
		if u.Kind() == types.Invalid {
			t.refuseReach(cand)
		}
		return out
	default:
		t.refuseReach(cand) // a boxed array, a channel, an unresolved type
	}
	return out
}

// invalidType reports whether typ is or contains an Invalid type: an import
// the checker could not load, which no walk can bound (T223 R7).
func invalidType(typ types.Type, seen map[types.Type]bool) bool {
	if typ == nil || seen[typ] {
		return false
	}
	seen[typ] = true
	switch x := typ.(type) {
	case *types.Alias:
		return invalidType(types.Unalias(x), seen)
	case *types.Named:
		return invalidType(x.Underlying(), seen)
	case *types.Basic:
		return x.Kind() == types.Invalid
	case *types.Pointer:
		return invalidType(x.Elem(), seen)
	case *types.Slice:
		return invalidType(x.Elem(), seen)
	case *types.Array:
		return invalidType(x.Elem(), seen)
	case *types.Chan:
		return invalidType(x.Elem(), seen)
	case *types.Map:
		return invalidType(x.Key(), seen) || invalidType(x.Elem(), seen)
	case *types.Struct:
		for i := 0; i < x.NumFields(); i++ {
			if invalidType(x.Field(i).Type(), seen) {
				return true
			}
		}
	case *types.Interface:
		for i := 0; i < x.NumMethods(); i++ {
			if invalidType(x.Method(i).Type(), seen) {
				return true
			}
		}
	case *types.Signature:
		return invalidType(x.Params(), seen) || invalidType(x.Results(), seen)
	case *types.Tuple:
		for i := 0; i < x.Len(); i++ {
			if invalidType(x.At(i).Type(), seen) {
				return true
			}
		}
	}
	return false
}

// ifaceElemReach is the union reach of an interface read as a slice element,
// array element, map value or pointee: the candidate formulas conjoined, so a
// quantified forget covers every implementer (T223 R5).
func (t *translator) ifaceElemReach(expr string, typ types.Type, path []string) string {
	iface, ok := nonNil(typ).(*types.Interface)
	if !ok {
		return ""
	}
	key := "iface:" + identityTypeString(typ)
	if slices.Contains(path, key) {
		t.noteWide(typ)
		return ""
	}
	path = append(slices.Clone(path), key)
	if t.invalidTypeAt(typ) {
		t.refuseReach(typ)
		return ""
	}
	var parts []string
	for _, cand := range t.ifaceCandidates(iface) {
		if t.invalidTypeAt(cand) {
			t.refuseReach(cand)
			continue
		}
		if t.sealedType(cand) {
			continue // a sealed implementer contributes no cell and no refusal (T235)
		}
		fn := false
		n := len(t.errs)
		if why := t.strictBlocked(cand, map[types.Type]bool{}, &fn); why != "" {
			t.refuseReach(cand)
			return ""
		}
		if r := t.ifaceCandidateElemReach(expr, cand, path); r != "" {
			parts = append(parts, "("+r+")")
		}
		if len(t.errs) > n {
			return "" // one refusal reason is enough
		}
	}
	return strings.Join(parts, " && ")
}

// ifaceCandidateElemReach is ifaceCandidateReach as a permission formula (the
// nested walk used under a quantifier), not a list of locations.
func (t *translator) ifaceCandidateElemReach(expr string, cand types.Type, path []string) string {
	if !t.ifaceStep() {
		t.refuseReach(cand)
		return ""
	}
	switch u := nonNil(cand).(type) {
	case *types.Pointer:
		if _, ok := u.Elem().Underlying().(*types.Array); ok {
			t.refuseReach(cand) // a pointer to an array: no cell the model can name
			return ""
		}
		_, isStruct := u.Elem().Underlying().(*types.Struct)
		_, isNamed := types.Unalias(cand).(*types.Named)
		if isStruct || isNamed {
			if t.elemProbe {
				return t.ptrReach(expr, u, path) // what the nested probe refused on base
			}
			// Two slots may hold the same pointer, so a per-slot permission on
			// the pointee is not injective: keep the refusals, forget type-wide (T333).
			n := len(t.errs)
			t.ptrReach(expr, u, path)
			if len(t.errs) > n {
				return ""
			}
			t.noteNestedWide(cand)
			return ""
		}
		// A pointer to a pointer, slice or map: its reach reads through the
		// cell this term re-aims, so forget the candidate type-wide (T247).
		t.noteNestedWide(cand)
	case *types.Struct:
		adt := t.adtFor(cand)
		if adt == "" {
			t.refuseReach(cand)
			return ""
		}
		name := strings.TrimSuffix(adt, "_v")
		t.boxDomain(name, adt)
		return t.elemReach("unbox_"+name+"("+expr+")", cand, path)
	case *types.Slice, *types.Map:
		return t.elemReach(expr, cand, path)
	case *types.Signature:
		return ""
	case *types.Basic:
		if u.Kind() == types.Invalid {
			t.refuseReach(cand)
		}
		return ""
	default:
		t.refuseReach(cand)
	}
	return ""
}

// structValueReach is what a struct passed by value shares with the caller:
// its reference-typed fields' referents. The struct itself is copied, but a
// pointer, slice or map field's target is not, so it must be forgotten too.
func (t *translator) structValueReach(out []string, expr string, typ types.Type, path []string, caps *[]capRef, union bool) []string {
	if t.sealedType(typ) {
		return out // a sealed value's fields are not cells this file can name (T235)
	}
	key := t.structKeyOf(typ)
	if key == "" {
		return out
	}
	// A struct value's fields are pure ADT values (copied by value), so an
	// array field must never be captured with a perm()-guard: it holds no
	// permission. Mark the subtree so reachOf skips the re-aimed capture.
	old := t.reachValue
	t.reachValue = true
	defer func() { t.reachValue = old }()
	if t.fields[key] == nil {
		t.adtFor(typ)
	}
	if t.fields[key] == nil {
		return out
	}
	if slices.Contains(path, key) {
		t.noteWide(typ)
		return out
	}
	path = append(slices.Clone(path), key)
	for _, f := range t.fields[key] {
		loc := expr + "." + destructor(key, f.name)
		deep := loc
		// A reference field of a struct value is a pure ADT value, copied with
		// the struct: capture it (always readable) so a deeper reach reads the
		// pre-havoc referent after the enclosing field is re-aimed.
		if isReference(f.goTyp) {
			deep = t.capValue(loc, caps)
		}
		out = t.reachOf(out, deep, f.goTyp, path, caps, union)
	}
	return out
}

// sliceArgElem is the quantified element permission a handler holding a
// slice argument may write through: the header is copied but the backing
// array is shared, so its elements must be forgotten after an opaque call.
func (t *translator) sliceArgElem(expr string, typ types.Type, union bool) string {
	f := t.sliceElem(typ)
	if f == "" {
		return ""
	}
	if t.loopQuant == 0 && t.widePending[f] {
		return "" // the type-wide forget already takes every element cell
	}
	// A nil slice reaches nothing: the guard keeps a null header (a slice
	// field) from being read for its slice_arr/slice_off, which it has not.
	q := t.havocBound('q')
	body := fmt.Sprintf("(forall %s: Int :: { aloc(%s.slice_arr, %s) } %s.slice_off <= %s && %s < %s.slice_off + %s.slice_cap ==> acc(aloc(%s.slice_arr, %s).%s))",
		q, expr, q, expr, q, q, expr, expr, expr, q, f)
	if union {
		body = "(" + sliceHeaderGuard(expr) + " ==> " + body + ")"
	}
	return quantPrefix + fmt.Sprintf("(%s != null ==> %s)", expr, body)
}

// sliceHeaderGuard is the permission to the header cells a candidate's slice
// term reads: a union candidate the caller does not hold reaches nothing (T223).
func sliceHeaderGuard(expr string) string {
	return fmt.Sprintf("perm(%s.slice_arr) > none && perm(%s.slice_off) > none && perm(%s.slice_len) > none && perm(%s.slice_cap) > none",
		expr, expr, expr, expr)
}

// sliceArgReach is the quantified permission to the cells a slice's elements
// reach: a pointer element's pointee, a slice element's backing array. It is
// forgotten before the elements, while each element still equals the caller's
// alias, and taken straight back so the caller keeps its own structure with
// unknown values. "" when the elements reach nothing mutable.
func (t *translator) sliceArgReach(expr string, typ types.Type, path []string, union bool) string {
	elem := elemTypeOf(typ)
	f := t.sliceElem(typ)
	if elem == nil || f == "" {
		return ""
	}
	q := t.havocBound('q')
	reach := t.elemReach(fmt.Sprintf("aloc(%s.slice_arr, %s).%s", expr, q, f), elem, path)
	if reach == "" {
		return ""
	}
	body := fmt.Sprintf("(forall %s: Int :: { aloc(%s.slice_arr, %s) } %s.slice_off <= %s && %s < %s.slice_off + %s.slice_cap ==> %s)",
		q, expr, q, expr, q, q, expr, expr, reach)
	if union {
		body = "(" + sliceHeaderGuard(expr) + " ==> " + body + ")"
	}
	return keepPrefix + fmt.Sprintf("(%s != null ==> %s)", expr, body)
}

// mapArgReach is the quantified permission to the cells a map's values and
// keys reach, forgotten before the map field itself and taken straight back
// so the caller keeps its own structure with unknown values. The map is
// total, so a key is read only where it is in the domain. "" when nothing.
func (t *translator) mapArgReach(ref, field string, typ types.Type, path []string, union bool) string {
	m, ok := nonNil(typ).(*types.Map)
	if !ok {
		return ""
	}
	ktype := t.viperOf(m.Key())
	if ktype == "" {
		return ""
	}
	k := t.havocBound('k')
	var conds []string
	vr := t.elemReach(field+"["+k+"]", m.Elem(), path)
	// A key's reach reads the caller's own cells through the key value. It is
	// part of this keep term, exhaled and inhaled whole before the map field is
	// re-aimed, so it need not be re-read afterwards.
	kr := t.elemReach(k, m.Key(), path)
	switch {
	case kr != "":
		// Both are implications, so each needs its own parentheses.
		if vr != "" {
			conds = append(conds, "("+vr+")")
		}
		conds = append(conds, "("+kr+")")
	case vr != "":
		conds = append(conds, vr)
	}
	if len(conds) == 0 {
		return ""
	}
	// A nil map reaches nothing: guard on the reference, not the Map field.
	body := fmt.Sprintf("(forall %s: %s :: { %s[%s] } %s in domain(%s) ==> %s)", k, ktype, field, k, k, field, strings.Join(conds, " && "))
	if union {
		body = "(perm(" + field + ") > none ==> " + body + ")"
	}
	return keepPrefix + fmt.Sprintf("(%s != null ==> %s)", ref, body)
}

// isNilable reports whether a value of type typ can be nil in Go, so its
// Viper form is a Ref that may be null: a pointer, slice, map, interface,
// function or channel. A struct or array value is never null.
func isNilable(typ types.Type) bool {
	switch nonNil(typ).(type) {
	case *types.Pointer, *types.Slice, *types.Map, *types.Interface, *types.Signature, *types.Chan:
		return true
	}
	return false
}

// isReference reports whether a value of type typ is a heap-reaching reference
// the model tracks: a pointer, slice or map. Its reach reads through a cell the
// caller may hold, and through an escaped local slot it may be re-aimed.
func isReference(typ types.Type) bool {
	switch nonNil(typ).(type) {
	case *types.Pointer, *types.Slice, *types.Map:
		return true
	}
	return false
}

// ptrReach is the forget formula for a pointer element or value: the pointer's
// pointee cells and what those cells' reference values reach, each nilable hop
// guarded, so the formula nests under the caller's quantifier. Unlike
// argFieldLocs it emits no grant or capture term: a nested reach cannot re-aim
// the referent (there is nowhere to re-inhale the grant), so the pointee is
// reached through the re-aimed cell directly and each hop is guarded. "" when
// the pointee reaches nothing mutable.
func (t *translator) ptrReach(expr string, ptr *types.Pointer, path []string) string {
	s := ptr.Elem()
	if t.sealedType(s) {
		return "" // no cell below a sealed object is nameable here (T235)
	}
	key := t.structKeyOf(s)
	if key == "" {
		cell := ptrField(t.viperOf(s))
		if cell == "" {
			t.refuseReach(ptr) // *float, *[N]bool, *[N]*T: no cell the model can name
			return ""
		}
		ref := expr + "." + cell
		inner := []string{"acc(" + ref + ")"}
		switch nonNil(s).(type) {
		case *types.Pointer, *types.Slice, *types.Map:
			// The pointee is itself a reference: its reach reads through ref,
			// which this term re-aims, so those cells cannot be re-read after
			// the exhale. Forget the pointer's own cell and closure (T247).
			t.noteNestedWide(ptr)
			return ""
		case *types.Array:
			// Only a scalar-element array reaches here (ptrField names no
			// other Seq), and its elements reach nothing: the cell is the
			// whole pointee.
		case *types.Interface:
			if r := t.ifaceElemReach(ref, s, path); r != "" {
				inner = append(inner, "("+r+")")
			}
		case *types.Basic, *types.Signature:
			// the cell is the whole pointee; a function value is the escape model's
		default:
			t.refuseReach(s) // chan, unresolved
			return ""
		}
		return strings.Join(inner, " && ")
	}
	if slices.Contains(path, key) {
		t.noteWide(ptr)
		return ""
	}
	path = append(slices.Clone(path), key)
	if t.fields[key] == nil {
		t.adtFor(s)
	}
	if t.fields[key] == nil {
		return ""
	}
	t.heapFieldsFor(t.heapOwner(key), t.structType[key], noSpan)
	var parts []string
	for _, f := range t.fields[key] {
		loc := expr + "." + t.heapOwner(key) + "_" + f.name
		if f.cell != "" {
			loc += "." + f.cell
		}
		parts = append(parts, "acc("+loc+")")
		if fp, isPtr := nonNil(f.goTyp).(*types.Pointer); isPtr {
			// The pointee is read through the field's value, which a nested
			// reach cannot capture: it may alias an escaped local slot re-aimed
			// separately, so the deeper cells cannot be re-read. Refuse.
			if t.ptrReach(loc, fp, path) != "" {
				t.refuseReach(f.goTyp)
				return ""
			}
			continue
		}
		switch nonNil(f.goTyp).(type) {
		case *types.Slice, *types.Map:
			// A slice or map field's elements read through its header value,
			// the same un-capturable alias: refuse, never frame.
			if t.elemReach(loc, f.goTyp, path) != "" {
				t.refuseReach(f.goTyp)
				return ""
			}
		case *types.Array, *types.Struct:
			if r := t.elemReach(loc, f.goTyp, path); r != "" {
				parts = append(parts, "("+r+")")
			}
		case *types.Interface:
			if r := t.ifaceElemReach(loc, f.goTyp, path); r != "" {
				parts = append(parts, "("+r+")")
			}
		case *types.Basic, *types.Signature:
			// a scalar field needs nothing beyond the field itself; a function
			// value is the escape model's
		default:
			t.refuseReach(f.goTyp) // chan, unresolved
		}
	}
	return strings.Join(parts, " && ")
}

// elemProbeReach reports whether a nested container's element reach is a
// per-slot permission under the pre-T331 walk: a nested container is not
// injective, so it still refuses where the type-wide forget does not apply.
func (t *translator) elemProbeReach(expr string, elem types.Type, path []string) bool {
	old := t.elemProbe
	t.elemProbe = true
	defer func() { t.elemProbe = old }()
	return t.elemReach(expr, elem, path) != ""
}

// elemReach is the cells an element or map value of type elem reaches when
// read through expr, as a permission formula: a pointer's pointee fields, a
// slice's backing-array elements (quantified over r, so it nests under the
// caller's q or k), a map's contents and value referents, a struct value's
// reference fields, an array's elements. "" when elem reaches nothing mutable.
func (t *translator) elemReach(expr string, elem types.Type, path []string) string {
	if t.sealedType(elem) {
		return "" // no cell below a sealed object is nameable here (T235)
	}
	if n, ok := types.Unalias(elem).(*types.Named); ok {
		key := t.structKeyOf(n)
		if key == "" {
			key = "type:" + n.String()
		}
		if slices.Contains(path, key) {
			t.noteWide(elem)
			return ""
		}
		path = append(slices.Clone(path), key)
	}
	var body string
	switch e := nonNil(elem).(type) {
	case *types.Pointer:
		if t.elemProbe {
			body = t.ptrReach(expr, e, path) // what the nested probe refused on base
			break
		}
		// Keep every refusal the per-slot walk made, then forget type-wide:
		// two slots may hold the same pointer, so a per-slot permission on
		// the pointee is not injective (T331).
		n := len(t.errs)
		t.ptrReach(expr, e, path)
		if len(t.errs) > n {
			return ""
		}
		t.noteNestedWide(e)
		return ""
	case *types.Slice:
		f := t.sliceElem(elem)
		if f == "" {
			return ""
		}
		r := t.havocBound('r')
		loc := fmt.Sprintf("aloc(%s.slice_arr, %s).%s", expr, r, f)
		// A nested slice's elements read through loc, re-aimed by this very
		// term, so their deeper reach cannot be re-read after the exhale:
		// refuse, never frame.
		if t.elemProbeReach(loc, elemTypeOf(elem), path) {
			t.refuseReach(elem)
			return ""
		}
		body = fmt.Sprintf("(forall %s: Int :: { aloc(%s.slice_arr, %s) } %s.slice_off <= %s && %s < %s.slice_off + %s.slice_cap ==> acc(%s))",
			r, expr, r, expr, r, r, expr, expr, loc)
	case *types.Map:
		m := t.mapField(elem)
		if m == "" {
			return ""
		}
		if t.viperOf(e.Key()) == "" {
			return ""
		}
		fld := expr + "." + m
		k := t.havocBound('m')
		// The value and key reach read through fld, re-aimed by this very
		// term (acc(fld)), so they cannot be re-read after the exhale:
		// refuse, never frame.
		if t.elemProbeReach(fld+"["+k+"]", e.Elem(), path) ||
			t.elemProbeReach(k, e.Key(), path) {
			t.refuseReach(elem)
			return ""
		}
		body = "acc(" + fld + ")"
	case *types.Struct:
		key := t.structKeyOf(elem)
		if key == "" {
			return ""
		}
		if t.fields[key] == nil {
			t.adtFor(elem)
		}
		if t.fields[key] == nil {
			return ""
		}
		var parts []string
		for _, f := range t.fields[key] {
			if r := t.elemReach(expr+"."+destructor(key, f.name), f.goTyp, path); r != "" {
				parts = append(parts, "("+r+")")
			}
		}
		body = strings.Join(parts, " && ")
	case *types.Array:
		var parts []string
		for i := 0; i < int(e.Len()); i++ {
			if r := t.elemReach(fmt.Sprintf("%s[%d]", expr, i), e.Elem(), path); r != "" {
				parts = append(parts, "("+r+")")
			}
		}
		body = strings.Join(parts, " && ")
	case *types.Interface:
		body = t.ifaceElemReach(expr, elem, path)
	case *types.Basic, *types.Signature:
		return "" // a scalar reaches nothing mutable; a function value is the escape model's
	default:
		t.refuseReach(elem) // chan, unresolved
		return ""
	}
	if body == "" {
		return ""
	}
	// A nil element or value is a null Ref with no cells: the guard keeps the
	// exhale from reading a field of null, which the caller holds no permission
	// for (a nil slice header or nil pointer reaches nothing a handler can write).
	// A struct or array value is never null, so no guard.
	if isNilable(elem) {
		return fmt.Sprintf("%s != null ==> (%s)", expr, body)
	}
	return body
}

// argFieldLocs is every field of the object a Ref argument names, and the
// fields reachable through its pointer fields. path carries the struct keys
// seen along the current chain. A chain with no repeated key is acyclic and is
// followed to its leaves, however deep; a repeated key is a self-referring
// type, whose reach no fixed walk covers: the call is refused.
func (t *translator) argFieldLocs(expr string, typ types.Type, path []string, caps *[]capRef, union bool) []string {
	ptr, ok := nonNil(typ).(*types.Pointer)
	if !ok {
		return nil
	}
	if t.sealedType(ptr.Elem()) {
		return nil // no cell below a sealed object is nameable here (T235)
	}
	// Reaching through a pointer lands on heap fields, re-aimed by a lend;
	// clear any value marker an enclosing struct-value walk set.
	old := t.reachValue
	t.reachValue = false
	defer func() { t.reachValue = old }()
	key := t.structKeyOf(ptr.Elem())
	if key == "" {
		cell := ptrField(t.viperOf(ptr.Elem()))
		if cell == "" {
			t.refuseReach(typ) // *float, *[N]bool, *[N]*T: no cell the model can name
			return nil
		}
		ref := expr + "." + cell
		out := []string{ref}
		// A pointer to another pointer, slice or map reaches what its referent
		// reaches too (**T, *[]int, *map[..]): follow it. The reach is followed
		// twice: once through the captured old value, forgotten and taken back
		// (an alias like `t := s` still reads the old referent), and once granted
		// again through the re-aimed cell (a direct read reads the new referent).
		switch nonNil(ptr.Elem()).(type) {
		case *types.Pointer, *types.Slice, *types.Map:
			deep := t.cap(ref, caps)
			out = t.reachOf(out, deep, ptr.Elem(), path, caps, union)
		case *types.Array:
			out = t.reachOf(out, ref, ptr.Elem(), path, caps, union)
		case *types.Interface:
			out = t.reachOf(out, t.cap(ref, caps), ptr.Elem(), path, caps, union)
		case *types.Basic, *types.Signature:
			// the pointee's cell is already out; a function value is the escape model's
		default:
			t.refuseReach(ptr.Elem()) // chan, unresolved
		}
		return out
	}
	if slices.Contains(path, key) {
		t.noteWide(typ)
		return nil
	}
	path = append(slices.Clone(path), key)
	if t.fields[key] == nil {
		t.adtFor(ptr.Elem())
	}
	if t.fields[key] == nil {
		return nil
	}
	t.heapFieldsFor(t.heapOwner(key), t.structType[key], noSpan)
	var out []string
	for _, f := range t.fields[key] {
		loc := expr + "." + t.heapOwner(key) + "_" + f.name
		if f.cell != "" {
			loc += "." + f.cell
		}
		out = append(out, loc)
		// A pointer field's pointee is read through its value, so capture it
		// first: forgetting the field must not re-aim the pointee read.
		if _, isPtr := nonNil(f.goTyp).(*types.Pointer); isPtr {
			deep := t.cap(loc, caps)
			out = append(out, t.argFieldLocs(deep, f.goTyp, path, caps, union)...)
			continue
		}
		// A slice or map field's elements are read through its header value, so
		// capture that before the havoc; a struct value's reference fields follow.
		deep := loc
		if f.viper == "Ref" {
			deep = t.cap(loc, caps)
		}
		switch nonNil(f.goTyp).(type) {
		case *types.Slice, *types.Map, *types.Struct, *types.Array, *types.Interface:
			out = t.reachOf(out, deep, f.goTyp, path, caps, union)
		case *types.Basic, *types.Signature:
			// the field itself is already out; a function value is the escape model's
		default:
			t.refuseReach(f.goTyp) // chan, unresolved
		}
	}
	return out
}

// sameHavoc reports whether two forget terms are one term built twice: equal
// once the binders are erased. Comparison only; the emitted term is never
// rewritten.
var reHavocBinder = regexp.MustCompile(`\(forall ([A-Za-z_]\w*):`)
var reHavocTemp = regexp.MustCompile(`\b(tmp|held)\d+\b`)

func sameHavoc(a, b string) bool {
	return normalizeHavoc(a) == normalizeHavoc(b)
}

// sameHavocTerm also matches a copy the opaque forget wraps in a null or
// permission guard. Each capture is resolved to the expression it names:
// two captures of one base agree, two bases of one shape do not.
func sameHavocTerm(a, b string, capExpr map[string]string) bool {
	// Expand freezeQuant's captures first, but leave tmp/held names so the
	// next check still sees which read each side captured (A99).
	ea := expandOpq(strings.TrimPrefix(strings.TrimPrefix(a, quantPrefix), keepPrefix), capExpr)
	eb := expandOpq(strings.TrimPrefix(strings.TrimPrefix(b, quantPrefix), keepPrefix), capExpr)
	// Two different captures are not one value: a saved read and the live
	// site may be different objects. Only a shared capture (or a live
	// expression on one side) may be merged (A99).
	if ta, tb := reHavocTemp.FindAllString(ea, -1), reHavocTemp.FindAllString(eb, -1); !sameTempSet(ta, tb) {
		return false
	}
	na := normalizeHavoc(unfreezeQuant(uncapture(ea, capExpr)))
	nb := normalizeHavoc(unfreezeQuant(uncapture(eb, capExpr)))
	if na == nb {
		return true
	}
	return strings.HasPrefix(na, "(") && strings.HasSuffix(na, " ==> "+nb+")")
}

// expandOpq substitutes freezeQuant's opqh captures for the expression they
// hold, so a frozen term can be compared with the plain term it was built
// from. tmp and held captures are left named.
func expandOpq(s string, capExpr map[string]string) string {
	return reOpqCapture.ReplaceAllStringFunc(s, func(m string) string {
		if e, ok := capExpr[m]; ok {
			return e
		}
		return m
	})
}

var reOpqCapture = regexp.MustCompile(`\bopqh\d+\b`)

// unfreezeQuant drops the per-run snapshot amount freezeQuant wraps a
// quantified element permission in, so a frozen term compares equal to the
// plain term the opaque forget still holds. Only an opqP_ amount is dropped.
func unfreezeQuant(s string) string {
	var b strings.Builder
	for {
		i := strings.Index(s, "acc(")
		if i < 0 {
			b.WriteString(s)
			return b.String()
		}
		open := i + len("acc(")
		shut := closeParen(s, open)
		if shut <= open {
			b.WriteString(s)
			return b.String()
		}
		b.WriteString(s[:open])
		inner := s[open : shut-1]
		if k := topComma(inner); k >= 0 && strings.HasPrefix(strings.TrimSpace(inner[k+1:]), "opqP_") {
			b.WriteString(inner[:k])
		} else {
			b.WriteString(inner)
		}
		b.WriteByte(')')
		s = s[shut:]
	}
}

// sameTempSet: one term names no capture and may match anything; otherwise
// both must name exactly the same captures, in any order.
func sameTempSet(a, b []string) bool {
	if len(a) == 0 || len(b) == 0 {
		return true
	}
	sa, sb := map[string]bool{}, map[string]bool{}
	for _, x := range a {
		sa[x] = true
	}
	for _, x := range b {
		sb[x] = true
	}
	if len(sa) != len(sb) {
		return false
	}
	for x := range sa {
		if !sb[x] {
			return false
		}
	}
	return true
}

// uncapture substitutes every capture name with the expression it captured,
// following a capture of a capture until the text stops changing.
func uncapture(s string, capExpr map[string]string) string {
	for i := 0; i < 16; i++ {
		next := reCaptureRef.ReplaceAllStringFunc(s, func(m string) string {
			if e, ok := capExpr[m]; ok {
				return e
			}
			return m
		})
		if next == s {
			break
		}
		s = next
	}
	return s
}

// capturedExprs maps every capture emitted into pre so far to the expression
// it holds, so two copies of one base captured at different times agree. A
// frozen capture is a global read taken before a later call that may assign
// it, so it is not the live variable and is left out (A90).
func capturedExprs(pre []string, frozen map[string]bool) map[string]string {
	out := map[string]string{}
	for _, chunk := range pre {
		for _, l := range strings.Split(chunk, "\n") {
			m := reCaptured.FindStringSubmatch(l)
			if m == nil || frozen[m[1]] || strings.Contains(m[2], " ") || strings.HasPrefix(m[2], "null") || m[2] == "0" {
				continue
			}
			out[m[1]] = m[2]
		}
	}
	return out
}

// reCaptured also reads freezeQuant's opqh captures, so a frozen quantifier
// compares equal to the live base (an assignment of 0 is the null branch).
var reCaptured = regexp.MustCompile(`^\s*((?:tmp|opqh)\d+) := (\S.*)$`)

// reCaptureRef is uncapture's name set: the same, plus freezeQuant's token.
var reCaptureRef = regexp.MustCompile(`\b(tmp|held|opqh)\d+\b`)

func eraseHavocBinders(s string) string {
	for _, m := range reHavocBinder.FindAllStringSubmatch(s, -1) {
		s = regexp.MustCompile(`\b`+m[1]+`\b`).ReplaceAllString(s, "_")
	}
	return s
}

func normalizeHavoc(s string) string {
	return eraseHavocBinders(s)
}

// emittedHavocTerms reads back the quantified forget terms just emitted into
// pre, so the opaque forget can drop the copies they already took.
func emittedHavocTerms(pre []string, from int) []string {
	var out []string
	for _, line := range pre[from:] {
		s := strings.TrimSpace(line)
		if !strings.HasPrefix(s, "exhale ") {
			continue
		}
		s = strings.TrimPrefix(s, "exhale ")
		if i := strings.Index(s, " // "); i >= 0 {
			s = s[:i]
		}
		if strings.Contains(s, "forall") {
			out = append(out, s)
		}
	}
	return out
}

// emittedExhaledPreds returns the set of predicate instances (e.g.
// `Ledger(globals().glob_privateLedger)`) that were exhaled in pre[from:] and
// not inhaled back yet (because invAfter will re-establish them after the call).
func emittedExhaledPreds(pre []string, from int) map[string]bool {
	out := map[string]bool{}
	for _, line := range pre[from:] {
		s := strings.TrimSpace(line)
		if i := strings.Index(s, " // "); i >= 0 {
			s = strings.TrimSpace(s[:i])
		}
		if rest, ok := strings.CutPrefix(s, "exhale acc("); ok {
			if pred := predFromAccCall(rest); pred != "" {
				out[pred] = true
			}
			continue
		}
		if idx := strings.Index(s, "inhale acc("); idx >= 0 {
			if pred := predFromAccCall(s[idx+len("inhale acc("):]); pred != "" {
				delete(out, pred)
			}
		}
	}
	return out
}

// predFromAccCall extracts the predicate expression `P(args...)` from the tail
// of `acc(P(args...), perm)` or `acc(P(args...))`. Returns "" for field accesses.
func predFromAccCall(rest string) string {
	depth := 0
	for i := 0; i < len(rest); i++ {
		switch rest[i] {
		case '(':
			depth++
		case ')':
			if depth == 0 {
				cand := strings.TrimSpace(rest[:i])
				if rePredInst.MatchString(cand) && strings.HasSuffix(cand, ")") && !strings.HasPrefix(cand, "globals()") {
					return cand
				}
				return ""
			}
			depth--
		case ',':
			if depth == 0 {
				cand := strings.TrimSpace(rest[:i])
				if rePredInst.MatchString(cand) && strings.HasSuffix(cand, ")") && !strings.HasPrefix(cand, "globals()") {
					return cand
				}
				return ""
			}
		}
	}
	return ""
}

// havocAfter is what follows a call that may re-enter: the havoc, with each
// slot's env given up before its value is forgotten and taken back after.
func (t *translator) havocAfter(name string, call *gnolang.CallExpr, pre *[]string, indent string) {
	// callee keeps the original name: the contract-less, function-value and
	// sibling tests are about the callee, not the re-entry stub (T226).
	callee := name
	opaque := t.opaqueCall(callee) && !t.isPrimitiveUfmtCall(callee, call)
	// the opaque forget's captures come first: each nested forget then acts
	// on the object its path named when the call returned
	var opqOthers, opqFlat [][]string
	var opqCaps map[string]string
	if opaque {
		// A deferred call forgets again at the exit, when every local exists
		// (T229): record what the forget at the defer statement cannot see.
		if d := t.deferState; d != nil {
			d.opaqueCall, d.opaqueCallee, d.opaquePre = call, callee, slices.Clone(*pre)
		}
		groups := t.opaqueForget(call.GetSpan(), callee, *pre, indent)
		if t.noContract[callee] || t.sibling[callee] {
			// the argument forget below already takes these, pointees first (K1):
			// again after its element forget they would read havocked elements
			argLocs := t.argLocs[call]
			for i, g := range groups {
				groups[i] = slices.DeleteFunc(g, func(l string) bool {
					return strings.Contains(l, "forall") &&
						slices.ContainsFunc(argLocs, func(a string) bool { return sameHavoc(l, a) })
				})
			}
		}
		// only the new kind: a pre-existing opaque forget is never removed
		if t.localIface[callee] {
			t.dropInvCovered(groups, callee)
		}
		opqOthers, opqFlat, opqCaps = t.captureOpaque(groups, pre, indent)
	}
	dynFrom := len(*pre)
	if opaque || t.reenterCalls[call] || t.passesOwnFunc(call) || t.callsIntoFor(name, call) != "" ||
		t.reContract[strings.TrimSuffix(name, "_call")] && strings.HasSuffix(name, "_call") {
		if !t.declared[slotReentry] {
			t.extern[slotReentry] = "// a call through a package-level slot may re-enter: whatever an\n" +
				"// exported function can reach is forgotten after it\nmethod " + slotReentry + "()\n"
			t.externOrder = append(t.externOrder, slotReentry)
			t.declared[slotReentry], t.dynamic[slotReentry], t.results[slotReentry] = true, true, 0
		}
		*pre = append(*pre, indent+slotReentry+"()")
		name = slotReentry
	}
	// A loop holding such a call lets facts outside its invariant survive:
	// each enclosing loop forgets again after it (T235r2 D).
	if opaque || t.dynamic[name] {
		t.markLoopOpaque(callee)
	}
	// A contract-less foreign or sibling-file call promises nothing, so its
	// pointer, slice and map arguments may be written through: forget what
	// each reaches (T205).
	t.havocSpan = call.GetSpan()
	if t.noContract[callee] || t.sibling[callee] {
		if locs := t.argLocs[call]; len(locs) > 0 {
			t.havocLocList(locs, map[string]bool{}, pre, indent, "a call with no contract can change this")
		}
	}
	// W3 for a call with no re-entry: the opaque forget groups below are not
	// emitted, so its self-referring fields still have to go type-wide.
	if opaque && !t.dynamic[name] {
		t.emitWideForget(pre, indent, "opaque call: only private locals keep their facts")
	}
	if !t.dynamic[name] {
		return
	}
	var slots []string
	for _, loc := range t.reentrantHavoc[t.inMethod] {
		if t.slotLoc(loc) != "" {
			slots = append(slots, loc)
		}
	}
	for _, loc := range slots {
		g := t.fresh("Bool")
		*pre = append(*pre, fmt.Sprintf("%svar %s: Bool", indent, g),
			fmt.Sprintf("%s%s := perm(%s) > none && %s != null", indent, g, loc, loc),
			fmt.Sprintf("%sif (%s) {\n%s  exhale ClosureEnv(%s)\n%s}", indent, g, indent, loc, indent))
	}
	fvLocs, fvCaps := t.fnvalueArgLocs(callee, call)
	emitCaps(pre, indent, fvCaps)
	t.havocReachable(name, callee, fvLocs, pre, indent, opqCaps)
	// The argument forget and the opaque forget can build the same reach twice;
	// the second exhale would read what the first already re-aimed, so drop it.
	// Likewise, drop any predicate instance that havocReachable already exhaled
	// (and left exhaled until invAfter re-inhales the package invariant), so
	// emitOpaqueForget never tries to exhale an already-exhaled predicate.
	exhaledPreds := emittedExhaledPreds(*pre, dynFrom)
	if dyn := emittedHavocTerms(*pre, dynFrom); len(dyn) > 0 || len(exhaledPreds) > 0 {
		capExpr := capturedExprs(*pre, t.snapFrozen)
		for i := range opqOthers {
			opqOthers[i] = slices.DeleteFunc(opqOthers[i], func(l string) bool {
				if exhaledPreds[l] {
					return true
				}
				return len(dyn) > 0 && strings.Contains(l, "forall") &&
					slices.ContainsFunc(dyn, func(d string) bool { return sameHavocTerm(l, d, capExpr) })
			})
		}
	}
	t.objectsHavoc(call, pre, indent)
	if opaque {
		t.emitOpaqueForget(opqOthers, opqFlat, pre, indent, "opaque call: only private locals keep their facts", call.GetSpan())
	}
	// A sibling's function is proved in its own file, which owes nothing
	// here: the invariant is not given back after it, nor after a value.
	if !t.noInvBack(callee) {
		t.invAfter(pre, indent)
	}
	*pre = append(*pre, t.pendingShapes...)
	t.pendingShapes = nil
	for _, loc := range slots {
		*pre = append(*pre, fmt.Sprintf("%sif (perm(%s) > none && %s != null) { inhale ClosureEnv(%s) }",
			indent, loc, loc, loc))
	}
}

// globalRoot is the package-level variable a selector chain starts from,
// or "" (a package-level slot itself is its own place, not a root).
func (t *translator) globalRoot(e gnolang.Expr) string {
	sel, ok := e.(*gnolang.SelectorExpr)
	if !ok {
		return ""
	}
	for {
		switch x := sel.X.(type) {
		case *gnolang.SelectorExpr:
			sel = x
			continue
		case *gnolang.NameExpr:
			if !t.locals[string(x.Name)] && t.ti.isGlobal(x.GetSpan()) {
				return string(x.Name)
			}
		}
		return ""
	}
}

// globalVar names a package-level variable read as a bare name, or "".
func (t *translator) globalVar(e gnolang.Expr) string {
	if n, ok := e.(*gnolang.NameExpr); ok && !t.locals[string(n.Name)] && t.ti.isGlobal(n.GetSpan()) {
		return string(n.Name)
	}
	return t.globalRoot(e)
}

// iterMethod says whether a routed method name is one of the four tree
// walks: their callback may not write the tree it is walking.
func iterMethod(name string) bool {
	for _, base := range []string{
		"Tree_Iterate", "Tree_ReverseIterate",
		"Tree_IterateByOffset", "Tree_ReverseIterateByOffset",
	} {
		if strings.Contains(name, base) {
			return true
		}
	}
	return false
}

// objectsRoute sends a call on a tree of objects to avl/objects' contract
// for it, named after the value type; any other call keeps its name.
func (t *translator) objectsRoute(fn *gnolang.SelectorExpr, call *gnolang.CallExpr, name string) (string, bool) {
	x, ok := fn.X.(*gnolang.NameExpr)
	if !ok || !t.ti.isGlobal(x.GetSpan()) || !isAvlTree(t.ti.at(x.GetSpan())) {
		return name, true
	}
	m := t.tinv.objTrees[string(x.Name)]
	if m == nil {
		return name, true
	}
	routed := strings.TrimSuffix(name, ident(string(fn.Sel))) + string(fn.Sel) + "_" + m.suffix
	if !t.declared[routed] {
		t.errorf(call.GetSpan(), "calling %s on %s, a tree of *%s objects, is unsupported: avl/objects models Set, Get, Remove, Has, Size and the four Iterate methods", fn.Sel, x.Name, m.arg)
		return "", false
	}
	if fn.Sel == "Set" && len(call.Args) == 2 {
		if t.objModelAt(t.ti.at(call.Args[1].GetSpan())) == m {
			return routed, true
		}
		t.errorf(call.GetSpan(), "storing a value that is not statically a *%s in %s is unsupported: avl/objects holds *%s objects only", m.arg, x.Name, m.arg)
		return "", false
	}
	return routed, true
}

// mapRoute sends a call on an avl/map struct's tree field to avl/map's
// contract for it; any other call keeps its name.
func (t *translator) mapRoute(fn *gnolang.SelectorExpr, call *gnolang.CallExpr, name string) (string, bool) {
	sel, ok := fn.X.(*gnolang.SelectorExpr)
	if !ok || !t.avlMapField(t.ti.at(sel.X.GetSpan()), string(sel.Sel)) {
		return name, true
	}
	routed := strings.TrimSuffix(name, ident(string(fn.Sel))) + string(fn.Sel) + "_" + t.tinv.mapStruct
	if !t.declared[routed] {
		t.errorf(call.GetSpan(), "calling %s on %s, a tree of the avl/map struct %s, is unsupported: avl/map models Get, Set, Remove, Has and Size", fn.Sel, sel.Sel, t.tinv.mapStruct)
		return "", false
	}
	return routed, true
}

// opaqueFieldValue is a fresh value for a field of an opaque imported T
// object: the field is not in Mem_T, so it is read as anything.
func (t *translator) opaqueFieldValue(fn *gnolang.SelectorExpr, pre *[]string, indent string) string {
	m := t.objModelAt(t.ti.at(fn.X.GetSpan()))
	if m == nil {
		return ""
	}
	st := m.structType()
	if st == nil {
		return ""
	}
	if f := fieldNamed(st, string(fn.Sel)); f == nil || !m.opaque {
		return ""
	}
	v := t.fresh("Ref")
	*pre = append(*pre, indent+"var "+v+": Ref")
	return v
}

// retagBox is the tag a pointer of type typ takes in an interface when its
// object may have been made under another pointer type with the same struct
// underneath: the VM boxes the static type, so (*B)(pa) is a *B there (C7-5).
func (t *translator) retagBox(typ types.Type) (int, bool) {
	if t.retagClass == nil {
		t.retagClass = retagClasses([]*typeIndex{t.ti})
	}
	key, ok := ptrStructIdent(typ)
	if !ok || !t.retagClass[key] {
		return 0, false
	}
	k := t.tagKey(typ)
	if k == "" {
		return 0, false
	}
	if t.extern["retag"] == "" {
		t.extern["retag"] = `// a pointer in an interface, under the pointer type it was boxed as: the box
// carries that type, and gnoUnretag gives back the very object (C7-5)
domain GnoRetag {
  function gnoRetag(r: Ref, g: Int): Ref
  function gnoUnretag(b: Ref): Ref
  axiom { forall r: Ref, g: Int :: { gnoRetag(r, g) } r != null ==> gnoRetag(r, g) != null && typeOf(gnoRetag(r, g)) == g && gnoUnretag(gnoRetag(r, g)) == r }
}
`
		t.externOrder = append(t.externOrder, "retag")
	}
	return t.tagOf(k), true
}

// ptrStructIdent is the identity of the struct a pointer type points to, by
// its underlying type: *A, *B and `type P *A` share it when A and B match.
func ptrStructIdent(typ types.Type) (string, bool) {
	p, ok := nonNil(typ).Underlying().(*types.Pointer)
	if !ok {
		return "", false
	}
	st, ok := p.Elem().Underlying().(*types.Struct)
	if !ok {
		return "", false
	}
	return identityTypeString(st), true
}

// retagClasses marks each struct identity that two distinct pointer types
// in these files point to: only a pointer of such a type can be converted.
func retagClasses(tis []*typeIndex) map[string]bool {
	seen, class := map[string]string{}, map[string]bool{}
	note := func(ty types.Type) {
		key, ok := ptrStructIdent(ty)
		if !ok {
			return
		}
		id := identityTypeString(types.Unalias(ty))
		if prev, ok := seen[key]; !ok {
			seen[key] = id
		} else if prev != id {
			class[key] = true
		}
	}
	for _, ti := range tis {
		if ti == nil {
			continue
		}
		for _, ty := range ti.bySpan {
			note(ty)
		}
		for _, ty := range ti.narrowest {
			note(ty)
		}
	}
	return class
}
