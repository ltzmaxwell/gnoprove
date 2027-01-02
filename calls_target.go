package main

import (
	"fmt"
	"github.com/gnolang/gno/gnovm/pkg/gnolang"
	"go/types"
	"slices"
	"strconv"
	"strings"
)

// callTarget resolves the callee and its arguments. A method call becomes a
// plain call with the receiver passed first, which is how the receiver is
// already translated in declarations.
func (t *translator) callTarget(call *gnolang.CallExpr, pre *[]string, indent string) (string, []string, bool) {
	t.saw(call)
	// Every call emission path (expression, statement, defer, multi-value
	// assign, forwarded return, multi-arg inner call) enters through
	// callTarget, so realm crossing, frozen /p/, and type-pun checks run
	// uniformly across every call shape.
	t.checkCurCall(call)
	t.checkFrozen(call)
	t.checkPunCut(call)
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
	if ok && t.refusePersistCallArgs(call) {
		return "", nil, false
	}
	if ok {
		if sel, isSel := call.Func.(*gnolang.SelectorExpr); isSel && t.mvEsc[sel] != "" {
			t.methodValueEscaped(sel)
		}
	}
	return name, args, ok
}

// callTargetOnce is callTarget without the nopanic callee check.
func (t *translator) callTargetOnce(call *gnolang.CallExpr, pre *[]string, indent string) (string, []string, bool) {
	var name string
	var args []string
	iterGlobal := ""
	var methodExprValRecv types.Type // (*T).M(p) where M has value receiver T -> deref p with nil check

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
				aliasName := ident(string(n.Name) + "_" + string(fn.Sel))
				name = aliasName
				if obj := t.ti.externFuncAt(fn.GetSpan(), string(fn.Sel)); obj != nil && obj.Pkg() != nil {
					canon := ident(obj.Pkg().Name() + "_" + string(fn.Sel))
					if aliasName != canon {
						// Local import alias (e.g. `errors "gno.land/p/demo/evil/other"`):
						// resolve to canonical contract if present, and NEVER let the local
						// alias hijack a contracted declaration owned by another package.
						if t.declared[canon] && !t.noContract[canon] {
							name = canon
						} else if t.declared[aliasName] && !t.noContract[aliasName] {
							name = canon
						}
					} else if t.declared[canon] && !t.noContract[canon] {
						name = canon
					}
					if wantPaths := t.assumePkgPath[name]; len(wantPaths) > 0 && !slices.Contains(wantPaths, obj.Pkg().Path()) {
						t.errorf(call.GetSpan(), "%s resolves to %q, which conflicts with the contract for %s bound to %q",
							callText(call.Func), obj.Pkg().Path(), name, strings.Join(wantPaths, " / "))
						return "", nil, false
					}
					if owners := t.assumeObj[name]; len(owners) > 0 && !slices.ContainsFunc(owners, func(o *types.Func) bool {
						return foreignObjKey(o) == foreignObjKey(obj)
					}) {
						t.errorf(call.GetSpan(), "%s resolves to %s (%s), which conflicts with the contract bound to %s",
							callText(call.Func), t.foreignDisplay(obj), obj.Pkg().Path(), t.foreignDisplay(owners[0]))
						return "", nil, false
					}
				}
			}
		} else if t.ti.denotesType(fn.X.GetSpan()) {
			// A method expression, T.M(recv) or (*T).M(recv): the receiver is
			// the first argument, not a base expression to evaluate.
			exprTyp := t.ti.at(fn.X.GetSpan())
			recv := t.typeNameOf(exprTyp)
			if m := t.ti.methodOf(fn.GetSpan(), string(fn.Sel)); m != nil {
				if sig, ok := m.Type().(*types.Signature); ok && sig.Recv() != nil {
					recv = t.typeNameOf(sig.Recv().Type())
					// (*T).M(p) calling a value-receiver method (t T) M()
					// dereferences p before the call (panics if p == nil).
					if isPointer(exprTyp) && !isPointer(sig.Recv().Type()) {
						methodExprValRecv = sig.Recv().Type()
					}
				}
			}
			if recv == "" {
				t.errorf(call.GetSpan(), "the method expression .%s has no receiver type this can name", fn.Sel)
				return "", nil, false
			}
			name = methodName(recv, string(fn.Sel))
			if m := t.ti.methodOf(fn.GetSpan(), string(fn.Sel)); m != nil && m.Pkg() != nil {
				if wantPaths := t.assumePkgPath[name]; len(wantPaths) > 0 && !slices.Contains(wantPaths, m.Pkg().Path()) {
					t.errorf(call.GetSpan(), "%s resolves to %q, which conflicts with the contract for %s bound to %q",
						callText(call.Func), m.Pkg().Path(), name, strings.Join(wantPaths, " / "))
					return "", nil, false
				}
				if owners := t.assumeObj[name]; len(owners) > 0 && !slices.ContainsFunc(owners, func(o *types.Func) bool {
					return foreignObjKey(o) == foreignObjKey(m)
				}) {
					t.errorf(call.GetSpan(), "%s resolves to %s (%s), which conflicts with the contract bound to %s",
						callText(call.Func), t.foreignDisplay(m), m.Pkg().Path(), t.foreignDisplay(owners[0]))
					return "", nil, false
				}
			}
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
			if m := t.ti.methodOf(fn.GetSpan(), string(fn.Sel)); m != nil && m.Pkg() != nil {
				if wantPaths := t.assumePkgPath[name]; len(wantPaths) > 0 && !slices.Contains(wantPaths, m.Pkg().Path()) {
					t.errorf(call.GetSpan(), "%s resolves to %q, which conflicts with the contract for %s bound to %q",
						callText(call.Func), m.Pkg().Path(), name, strings.Join(wantPaths, " / "))
					return "", nil, false
				}
				if owners := t.assumeObj[name]; len(owners) > 0 && !slices.ContainsFunc(owners, func(o *types.Func) bool {
					return foreignObjKey(o) == foreignObjKey(m)
				}) {
					t.errorf(call.GetSpan(), "%s resolves to %s (%s), which conflicts with the contract bound to %s",
						callText(call.Func), t.foreignDisplay(m), m.Pkg().Path(), t.foreignDisplay(owners[0]))
					return "", nil, false
				}
			}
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
			// Below, locationOf runs fn.X for its address: its calls must not run twice.
			path := t.ti.embedPath(fn.GetSpan(), string(fn.Sel))
			base := ""
			if len(path) > 0 || !t.hasUserCall(fn.X) || !t.takesAddr(fn, t.ti.at(fn.X.GetSpan()), t.encodedType(fn.X)) {
				t.locUse = fn.X
				base = t.selectorBase(fn.X, pre, indent)
				t.locUse = nil
			}
			// A promoted method's receiver is the embedded field, not the
			// struct that embeds it.
			baseType := t.ti.at(fn.X.GetSpan())
			baseEnc := t.encodedType(fn.X)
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
			// embedded field -- is a value here. A struct is a Ref when it is
			// its own address; a slice, map or func is a Ref too and is not
			// (FP-205). No type information is not the same as not a pointer.
			if t.takesAddr(fn, baseType, baseEnc) {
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
					if sig != nil && sig.Recv() != nil && (obj != nil && obj.opaque || t.assumedRefRecv[name]) {
						// The receiver's fields belong to the other package (or the
						// assumed contract declares a Ref receiver), so keep Ref.
					} else if sig != nil && sig.Recv() != nil && isStructValue(sig.Recv().Type()) &&
						!(t.frameMode() && isRuntimeRealmType(sig.Recv().Type())) {
						// A chain/runtime.Realm value is the realm Ref in frame
						// mode, so its value receiver gets the Ref itself, not a
						// struct this encoding does not carry.
						read := t.receiverCopy
						if m.Pkg() != t.ti.pkg && (t.noContract[name] || !t.declared[name]) {
							read = t.copiedOut
						}
						v, ok := read(base, sig.Recv().Type())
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
	if methodExprValRecv != nil && argBase < len(args) {
		var recvArg gnolang.Expr
		if len(call.Args) > 0 {
			recvArg = call.Args[0]
		}
		if t.nopanicOn() {
			t.nopanicNilGuard(recvArg, args[argBase], pre, indent)
		}
		obj := t.objModelAt(methodExprValRecv)
		if !(obj != nil && obj.opaque) && !t.assumedRefRecv[name] {
			if isStructValue(methodExprValRecv) && !(t.frameMode() && isRuntimeRealmType(methodExprValRecv)) {
				v, ok := t.receiverCopy(args[argBase], methodExprValRecv)
				if !ok {
					t.errorf(call.GetSpan(), "method expression (*%s) calling value-receiver method needs the struct as a value, which this cannot build", t.typeNameOf(methodExprValRecv))
					return "", nil, false
				}
				args[argBase] = v
			} else if !types.IsInterface(methodExprValRecv) {
				field := ptrField(t.viperOf(methodExprValRecv))
				if field == "" {
					t.errorf(call.GetSpan(), "method expression with value receiver %s reached through a pointer whose cell this cannot read", t.typeNameOf(methodExprValRecv))
					return "", nil, false
				}
				args[argBase] += "." + field
			}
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
	inertUfmt := false
	if n := t.variadicArity(call, name, len(args)); n >= 0 {
		if obj := t.ti.externFuncAt(call.Func.GetSpan(), calleeName(call.Func)); t.isInertUfmtCall(call, obj) {
			name = fmt.Sprintf("%s_%d_inert", name, n)
			inertUfmt = true
		} else {
			name = fmt.Sprintf("%s_%d", name, n)
		}
		perArity = true
	}
	t.stubFor(call.Func, name, len(args), call.Varg, inertUfmt)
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
	default:
		unlisted(a, 0) // "": its tickets are not asked for, and the call fails to prove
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
		for _, k := range tickets(readClause(c).src) {
			path, write := k.path, k.full
			if k.pred != "" || k.root != param || path == "" || strings.Contains(path, "[") {
				continue
			}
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
	for _, inv := range t.invariants {
		if slices.ContainsFunc(tickets(inv), func(k ticket) bool {
			return k.full && k.pred == "" && k.root == global && k.path == path
		}) {
			return true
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
	default:
		unlisted(a, 0) // refused just below
	}
	t.errorf(a.GetSpan(),
		"unsupported: a callback supplied where %s is required must be a function literal, a package function, or a parameter bound to %s",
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
	default:
		unlisted(a, 0) // "": callArg refuses it; elsewhere it is text for a message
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
	if !rPtr && t.writesReceiver(m) {
		return refuse("it changes its value receiver, and the Gno VM keeps that change for the next call (use a pointer receiver or a local copy)")
	}
	self, ok := t.selfClauses(contract, recvT, v)
	if !ok || !t.addFit(contract, name, v) {
		return "0"
	}
	t.fitRecv[fitReq{contract, name}] = recvT
	recv := t.expr(v.X, pre, indent)
	if !rPtr && (xPtr || t.encodedType(v.X) == "Ref") {
		if recv, ok = t.derefToValue(v.X.GetSpan(), recv, recvT); !ok {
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
	t.selfOf[tag] = own[1:]
	t.envTags = append(t.envTags, tag)
	obj := t.fresh("Ref")
	*pre = append(*pre,
		fmt.Sprintf("%svar %s: Ref", indent, obj),
		fmt.Sprintf("%s%s := new(%s)", indent, obj, field),
		fmt.Sprintf("%sinhale closureTag(%s) == %d", indent, obj, tag),
		fmt.Sprintf("%s%s.%s := %s", indent, obj, field, recv),
		fmt.Sprintf("%sfold ClosureEnv(%s)", indent, obj))
	t.closeAfter = append(t.closeAfter, obj)
	if slices.Contains(t.envClaims(), tag) {
		t.claimEnvs[obj] = true
	}
	return obj
}

// fitReq is one (function, contract) pair: a value of g entered a slot
// bound to C, so fit_C_g must prove g meets C.
type fitReq struct{ contract, fn string }

// pkgFuncNamed is the Viper name of the package function x names, or "".
func (t *translator) pkgFuncNamed(x *gnolang.NameExpr) string {
	name := ident(string(x.Name))
	if t.locals[string(x.Name)] || t.ti.isLocalVar(x.GetSpan()) || !t.declared[name] || t.pure[name] {
		return ""
	}
	if fn := t.ti.externFuncAt(x.GetSpan(), string(x.Name)); fn != nil && (t.ti.pkg == nil || fn.Pkg() != t.ti.pkg) {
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
				if v, ok := t.derefToValue(sel.GetSpan(), args[offset+i], t.ti.at(sel.GetSpan())); ok {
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
		} else {
			sp := call.GetSpan()
			if i < len(call.Args) {
				sp = call.Args[i].GetSpan()
			}
			args[offset+i] = t.adaptType(sp, want, argType(i), args[offset+i])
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
		k := identityTypeString(typ)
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
		if isUntypedNil(typ) {
			return value
		}
		if op := t.basicBox(typ); op != "" {
			return fmt.Sprintf("%s(%s)", op, value)
		}
		if op := t.arrIfaceBox(typ); op != "" {
			return fmt.Sprintf("box_%s(%s)", op, value)
		}
		if op := t.generalArrBox(typ); op != "" {
			return fmt.Sprintf("box_%s(%s)", op, value)
		}
		if vt := t.viperOf(typ); vt != "" && vt != "Ref" {
			t.errorf(gnolang.Span{}, "boxing %s into an interface is unsupported", typ)
			return "null"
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
	if isSliceType(typ) {
		t.nilSliceHelper()
		return fmt.Sprintf("(isNilSlice(%s) ? %s : %s)", value, nb, live)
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
	name := nilBoxName(identityTypeString(typ))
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
		name = "X" + strings.TrimPrefix(nilBoxName(identityTypeString(typ)), "nilBox_")
	}
	tag := t.tagOf(key)
	if vt != "Flt" && tag > 0 {
		if t.refEqTags == nil {
			t.refEqTags = map[int]bool{}
		}
		t.refEqTags[tag] = true
	}
	if k := "boxnamed " + name; t.extern[k] == "" {
		t.extern[k] = fmt.Sprintf(`// a %s seen as an interface: injective, and tagged %s alone, not as its underlying type
domain BoxNamed_%s {
  function boxN_%s(v: %s): Ref
  axiom { forall v: %s :: {boxN_%s(v)} %s(boxN_%s(v)) == v && typeOf(boxN_%s(v)) == %d }
}
`, key, key, name, name, vt, vt, name, unbox, name, name, tag)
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

// generalArrBox declares an injective box/unbox bridge for non-float [N]T
// arrays (N <= 64) stored in an interface so `var a any = [2]int{1, 2}`
// produces a properly typed Ref rather than a bare Seq[Int].
func (t *translator) generalArrBox(typ types.Type) string {
	arr, ok := nonNil(typ).Underlying().(*types.Array)
	if !ok || hasFloat(typ) || arr.Len() > 64 {
		return ""
	}
	vt, key := t.viperOf(typ), t.tagKey(typ)
	if !strings.HasPrefix(vt, "Seq[") || key == "" {
		return ""
	}
	name := "arr_" + mangleType(key)
	if d := t.extern["boxarr "+name]; d != "" && !strings.HasPrefix(d, "// a "+key+" by value") {
		name = "arrX_" + strings.TrimPrefix(nilBoxName(identityTypeString(typ)), "nilBox_")
	}
	if k := "boxarr " + name; t.extern[k] == "" {
		t.extern[k] = fmt.Sprintf(`// a %s by value, seen as an interface: an injective bridge
domain Box_%s {
  function box_%s(v: %s): Ref
  function unbox_%s(r: Ref): %s
  axiom { forall v: %s :: {box_%s(v)} unbox_%s(box_%s(v)) == v && typeOf(box_%s(v)) == %d && box_%s(v) != null }
  axiom { forall r: Ref :: {unbox_%s(r)} typeOf(r) == %d ==> |unbox_%s(r)| == %d }
}
`, key, name, name, vt, name, vt, vt, name, name, name, name, t.tagOf(key), name, name, t.tagOf(key), name, arr.Len())
		t.externOrder = append(t.externOrder, k)
	}
	return name
}

// frozenPkg: the VM keeps a deployed /p/ package's and the standard library's
// variables as they were; any other package may assign its own at any call.
func frozenPkg(pkg *types.Package) bool {
	first, _, _ := strings.Cut(pkg.Path(), "/")
	return isLibPath(pkg.Path()) || !strings.Contains(first, ".")
}

// importedVarName is the one Viper name of another package's variable, by
// its package and not by what a file calls that package.
func (t *translator) importedVarName(v *types.Var) (name, typ string) {
	if typ = t.viperOf(v.Type()); typ == "" {
		typ = "Ref"
	}
	return ident(strings.TrimSuffix(t.pkgQual(v.Pkg()), "_") + "_" + v.Name()), typ
}

// frozenImport is the value of a variable nothing assigns any more: the same
// unknown everywhere.
func (t *translator) frozenImport(v *types.Var) string {
	name, typ := t.importedVarName(v)
	if t.extern[name] == "" && !t.declared[name] {
		t.declared[name] = true
		t.extern[name] = fmt.Sprintf("// %s.%s, declared in another package: any value of its type\nfunction %s(): %s\n",
			v.Pkg().Name(), v.Name(), name, typ)
		t.externOrder = append(t.externOrder, name)
	}
	return name + "()"
}

// importedValue reads a package-level variable of another package. One its
// package may still assign is a new unknown at every read.
func (t *translator) importedValue(x *gnolang.SelectorExpr, pre *[]string, indent string) string {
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
	pn, _ := t.ti.objectAt(x.X.GetSpan()).(*types.PkgName)
	if pn == nil {
		t.errorf(x.GetSpan(), "cannot tell which package `%s` is", pkg)
		return "null"
	}
	v, _ := pn.Imported().Scope().Lookup(string(x.Sel)).(*types.Var)
	if v == nil {
		t.errorf(x.GetSpan(), "using %s.%s as a value is unsupported: it is not a variable", pkg, x.Sel)
		return "null"
	}
	if frozenPkg(v.Pkg()) {
		return t.frozenImport(v)
	}
	if pre == nil || t.pure[t.inMethod] {
		t.errorf(x.GetSpan(), "reading %s.%s here is unsupported: %s may change it at any call", pkg, x.Sel, v.Pkg().Path())
		return "null"
	}
	name, typ := t.importedVarName(v)
	if t.extern[name] == "" && !t.declared[name] {
		t.declared[name] = true
		t.extern[name] = fmt.Sprintf("// %s.%s, a variable %s may assign at any call: each read is a new unknown\nmethod %s() returns (r0: %s)\n",
			v.Pkg().Name(), v.Name(), v.Pkg().Path(), name, typ)
		t.externOrder = append(t.externOrder, name)
	}
	tmp := t.fresh(typ)
	*pre = append(*pre, fmt.Sprintf("%svar %s: %s", indent, tmp, typ), fmt.Sprintf("%s%s := %s()", indent, tmp, name))
	return tmp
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

// takesAddr: fn is a pointer method called on a value of type typ, encoded as
// enc, so Go passes the value's address.
func (t *translator) takesAddr(fn *gnolang.SelectorExpr, typ types.Type, enc string) bool {
	_, isPtr := nonNil(typ).(*types.Pointer)
	return typ != nil && !isPtr && (enc != "Ref" || !isStructValue(typ)) && enc != "" &&
		!types.IsInterface(nonNil(typ)) && t.pointerReceiver(fn)
}
