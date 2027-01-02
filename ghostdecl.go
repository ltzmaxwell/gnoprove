package main

// The ghost DECLARATIONS: predicates, pure functions, assumed contracts
// and callback contracts. These are what a package writes once and binds
// to many functions, so they are declared ahead of every body.

import (
	"cmp"
	"fmt"
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	"go/types"
	"regexp"
	"slices"
	"strings"
	"sync"
)

// resolveTypeName turns a Gno type written in a specification into the Go
// type it names: a basic type, something the package declares, or a pointer
// to either.
func (t *translator) resolveTypeName(name string) types.Type {
	if rest, ok := strings.CutPrefix(name, "*"); ok {
		if elem := t.resolveTypeName(rest); elem != nil {
			return types.NewPointer(elem)
		}
		return nil
	}
	if rest, ok := strings.CutPrefix(name, "[]"); ok {
		if elem := t.resolveTypeName(rest); elem != nil {
			return types.NewSlice(elem)
		}
		return nil
	}
	switch name {
	case "int":
		return types.Typ[types.Int]
	case "int8":
		return types.Typ[types.Int8]
	case "int16":
		return types.Typ[types.Int16]
	case "int32", "rune":
		return types.Typ[types.Int32]
	case "int64":
		return types.Typ[types.Int64]
	case "uint":
		return types.Typ[types.Uint]
	case "uint8", "byte":
		return types.Typ[types.Uint8]
	case "uint16":
		return types.Typ[types.Uint16]
	case "uint32":
		return types.Typ[types.Uint32]
	case "uint64":
		return types.Typ[types.Uint64]
	case "bool":
		return types.Typ[types.Bool]
	case "string":
		return types.Typ[types.String]
	case "address":
		// A named type in the program, not a builtin: a method on it must
		// resolve to the name its call sites use.
		if t.ti != nil && t.ti.pkg != nil {
			if obj, ok := t.ti.pkg.Scope().Lookup("address").(*types.TypeName); ok {
				return obj.Type()
			}
		}
		return types.Typ[types.String]
	case "any", "error":
		return types.NewInterfaceType(nil, nil)
	}
	if t.ti == nil || t.ti.pkg == nil {
		return nil
	}
	// A type from an import, named as the program names it: avl.Tree.
	// One import further is allowed too: unsafe.OriginSend returns a
	// chain.Coins though the file imports only chain/runtime/unsafe.
	if pkgName, bare, ok := strings.Cut(name, "."); ok {
		return t.ti.typeNamed(pkgName, bare)
	}
	if obj, ok := t.ti.pkg.Scope().Lookup(name).(*types.TypeName); ok {
		return obj.Type()
	}
	return nil
}

// splitGhostDecls divides a /*@ ... @*/ block into its declarations, each
// ending where its braces close.
func splitGhostDecls(block string) []string {
	block = strings.ReplaceAll(block, "\r\n", "\n")
	block = strings.ReplaceAll(block, "\r", "\n")
	if rest, ok := strings.CutPrefix(block, rawBlockMark); ok {
		return []string{rawBlockMark + rest}
	}
	// Split on the keywords, not on braces: a quantifier's trigger is also
	// written in braces, and a declaration may have no body at all.
	// A `function` starts a declaration only at the block's top level:
	// inside a domain it is a member, not a declaration of its own.
	depth := 0
	isHead := func(code string) bool {
		s := strings.TrimLeft(code, " \t")
		if depth == 0 && headAfter(s, "function") {
			return true
		}
		for _, kw := range []string{"predicate", "pure func", "assume pure func", "assume func", "contract"} {
			if headAfter(s, kw) {
				return true
			}
		}
		return false
	}
	var out []string
	var cur []string
	st := &lexState{}
	for _, line := range strings.Split(block, "\n") {
		code := lexLine(line, st)
		if isHead(code) && len(cur) > 0 && !onlyComments(cur) {
			// Trailing comments belong to what they introduce, not to the
			// declaration above them.
			split := len(cur)
			for split > 0 && onlyComments(cur[split-1:]) {
				split--
			}
			out = append(out, strings.Join(cur[:split], "\n"))
			cur = append([]string{}, cur[split:]...)
		}
		if strings.TrimSpace(line) == "" && len(cur) > 0 && onlyComments(cur) {
			continue // a comment block keeps its blank line out
		}
		cur = append(cur, line)
		depth += braceDelta(code)
	}
	if len(cur) > 0 {
		out = append(out, strings.Join(cur, "\n"))
	}
	return out
}

// nestedGhostOpener reports the first line of a declaration that opens
// another ghost block; a block declares one ghost (T325 A239).
func nestedGhostOpener(src string) (string, bool) {
	for _, line := range strings.Split(src, "\n") {
		if t := strings.TrimSpace(line); strings.HasPrefix(t, "/*@") {
			return t, true
		}
	}
	return "", false
}

// braceDelta is the net brace depth one lexed line changes.
func braceDelta(code string) int {
	return strings.Count(code, "{") - strings.Count(code, "}")
}

// lexState carries an open block comment or raw string across lines. Viper's
// lexical grammar is Go's: `//`, `/* … */`, and the three quote forms.
type lexState struct {
	inBlock bool
	inRaw   bool
}

// step returns the index just past the lexical item at i. An item one byte
// long is code; anything longer is a comment or a literal.
func (st *lexState) step(line string, i int) int {
	if st.inBlock {
		if j := strings.Index(line[i:], "*/"); j >= 0 {
			st.inBlock = false
			return i + j + 2
		}
		return len(line)
	}
	if st.inRaw {
		if j := strings.IndexByte(line[i:], '`'); j >= 0 {
			st.inRaw = false
			return i + j + 1
		}
		return len(line)
	}
	switch line[i] {
	case '/':
		if i+1 < len(line) && line[i+1] == '/' {
			return len(line)
		}
		if i+1 < len(line) && line[i+1] == '*' {
			st.inBlock = true
			if j := strings.Index(line[i+2:], "*/"); j >= 0 {
				st.inBlock = false
				return i + j + 4
			}
			return len(line)
		}
	case '"', '\'':
		for j := i + 1; j < len(line); j++ {
			if line[j] == '\\' {
				j++
			} else if line[j] == line[i] {
				return j + 1
			}
		}
		return len(line)
	case '`':
		if j := strings.IndexByte(line[i+1:], '`'); j >= 0 {
			return i + j + 2
		}
		st.inRaw = true
		return len(line)
	}
	return i + 1
}

// advanceLex steps st through line from from, so a comment or literal opened
// there is carried to the next line.
func advanceLex(st *lexState, line string, from int) {
	for i := from; i < len(line); {
		i = st.step(line, i)
	}
}

// lexLine blanks every comment and quoted literal out of line, keeping byte
// positions so callers may index the result like the source.
func lexLine(line string, st *lexState) string {
	var b strings.Builder
	for i := 0; i < len(line); {
		j := st.step(line, i)
		if j == i+1 {
			b.WriteByte(line[i])
		} else {
			b.WriteString(strings.Repeat(" ", j-i))
		}
		i = j
	}
	return b.String()
}

// headAfter reports whether s starts with kw and then whitespace or its end;
// Viper ignores how much whitespace there is.
func headAfter(s, kw string) bool {
	if !strings.HasPrefix(s, kw) {
		return false
	}
	rest := s[len(kw):]
	return rest == "" || rest[0] == ' ' || rest[0] == '\t' || rest[0] == '\n'
}

// onlyComments reports whether the lines so far are nothing but comments and
// blanks, so a declaration's own doc comment stays attached to it.
func onlyComments(lines []string) bool {
	for _, l := range lines {
		s := strings.TrimSpace(l)
		if s != "" && !strings.HasPrefix(s, "//") {
			return false
		}
	}
	return true
}

// realmContextModel names the bodyless pure functions std/realm declares for
// the realm-context builtins (T199). A clause's call to one is read from the
// frame model; the declaration itself emits no Viper function.
var realmContextModel = map[string]bool{
	"currentRealm": true, "previousRealm": true, "originCaller": true,
}

// rawDeclName matches a `function F(...)` or `predicate P(...)` in a verbatim
// block. Viper ignores whitespace, so the name may start on the next line. A
// domain member is unqualified-callable; only a body, which Viper cannot
// nest, is a local scope (T199).
var rawDeclName = regexp.MustCompile(`\b(?:function|predicate)\s+([A-Za-z_][A-Za-z0-9_]*)\s*\(`)

// noteRawDecls registers the names a verbatim declaration introduces, so a
// realm-context model word never overrides the user's own declaration (T199).
func (t *translator) noteRawDecls(text string) {
	var scan strings.Builder
	st := &lexState{}
	for _, line := range strings.Split(text, "\n") {
		scan.WriteString(lexLine(line, st)) // a comment's brace is not the block's
		scan.WriteString("\n")
	}
	s := scan.String()
	for _, m := range rawDeclName.FindAllStringSubmatchIndex(s, -1) {
		if strings.Count(s[:m[0]], "{")-strings.Count(s[:m[0]], "}") <= 1 {
			t.declared[s[m[2]:m[3]]] = true
		}
	}
}

// ghostDecl translates one declaration out of a /*@ ... @*/ block. Anything
// it does not recognise is passed through, so Viper stays available.
func (t *translator) ghostDecl(src string) string {
	t.shipped = shippedDecl(templateOf(src))
	defer func() { t.shipped = false }()
	if rest, ok := strings.CutPrefix(src, rawBlockMark); ok {
		if w := declares(rest); w != "" && !slices.Contains(rawDeclWords, w) {
			return t.ghostError(src, "unsupported: raw text that starts with `"+w+"` would go on with the declaration above it: start with one of "+strings.Join(rawDeclWords, ", "))
		}
		t.noteUserRawViper("raw block")
		t.noteRawDecls(rest)
		t.noteRawBlockPremise(rest)
		t.noteRawText(rest)
		return rest // verbatim Viper
	}
	// A block declares one ghost. A nested opener is author text this parser
	// cannot model, so refusing it beats dropping the text (T325 A239).
	if line, ok := nestedGhostOpener(src); ok {
		return t.ghostError(src, "a ghost block opens another `"+line+"`; a block declares one ghost and closes with @*/")
	}
	// A declaration's own comment comes through as part of it: keep it, and
	// decide what to do from the first line that is not one.
	var lead []string
	body := src
	for {
		line, rest, found := strings.Cut(body, "\n")
		trimmed := strings.TrimSpace(line)
		if trimmed != "" && !strings.HasPrefix(trimmed, "//") {
			break
		}
		if trimmed != "" {
			lead = append(lead, trimmed)
		}
		if !found {
			body = ""
			break
		}
		body = rest
	}
	keep := func(out string) string {
		if len(lead) == 0 {
			return out
		}
		return strings.Join(lead, "\n") + "\n" + out
	}
	body = strings.TrimSpace(body)
	if headAfter(body, "predicate") || headAfter(body, "pure func") {
		t.noteOwnHelper(body)
	}
	switch {
	case headAfter(body, "predicate"):
		return keep(t.ghostPredicate(body))
	case headAfter(body, "pure func"):
		return keep(t.ghostFunction(body))
	case headAfter(body, "contract"):
		return keep(t.ghostContract(body))
	case headAfter(body, "assume pure func"):
		return keep(t.ghostAssume(body, true))
	case headAfter(body, "assume func"):
		return keep(t.ghostAssume(body, false))
	}
	// Alone, a clause would attach to whatever declaration is printed before it.
	if first, _, _ := strings.Cut(body, "\n"); opensClause(strings.TrimSpace(first)) {
		return t.ghostError(src, "a ghost block holds no contract: write it as `// @` lines above the function")
	}
	// Passed through verbatim (a `function`/`predicate`/`domain` not in the ghost
	// language): register the names it emits, so the model word never wins,
	// mark raw Viper usage for -strict-ai, and record any assumption-introducing
	// keywords on PREMISES.
	t.noteUserRawViper("raw block")
	t.noteRawDecls(src)
	t.noteRawBlockPremise(src)
	t.noteRawText(src)
	return src
}

// splitParams splits a parameter list on commas that are not inside
// brackets, so `cb func(a, b int) bool` stays one parameter.
func splitParams(inside string) []string {
	var out []string
	depth, start := 0, 0
	for i, r := range inside {
		switch r {
		case '(', '[':
			depth++
		case ')', ']':
			depth--
		case ',':
			if depth == 0 {
				out = append(out, inside[start:i])
				start = i + 1
			}
		}
	}
	return append(out, inside[start:])
}

// matchParen gives the index of the ")" closing the "(" that opens s, so a
// function-typed parameter's own parentheses do not end the list early.
func matchParen(s string) int {
	depth := 0
	for i, r := range s {
		switch r {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func isValidGhostDeclName(name string, allowDot bool) bool {
	if name == "" || strings.ContainsAny(name, "\r\n;{}()/*:=") {
		return false
	}
	if base, rest, hasBr := strings.Cut(name, "["); hasBr {
		if !strings.HasSuffix(rest, "]") {
			return false
		}
		name = strings.TrimSpace(base)
	}
	if strings.ContainsAny(name, " \t") {
		return false
	}
	if allowDot {
		if pkg, fn, dotted := strings.Cut(name, "."); dotted {
			return token.IsIdentifier(pkg) && token.IsIdentifier(fn)
		}
	}
	return token.IsIdentifier(name)
}

func (t *translator) signatureHead(head string) (name, params string, sc *specScope, err string) {
	name, params, _, sc, err = t.signatureHeadTyped(head)
	return name, params, sc, err
}

func (t *translator) signatureHeadTyped(head string) (name, params string, paramTypes []types.Type, sc *specScope, err string) {
	if strings.ContainsAny(head, "\r\n") {
		return "", "", nil, nil, "signature header must not contain newlines"
	}
	open := strings.Index(head, "(")
	closeAt := strings.LastIndex(head, ")")
	if open < 0 || closeAt < open {
		return "", "", nil, nil, "expected a parameter list"
	}
	if strings.TrimSpace(head[closeAt+1:]) != "" {
		return "", "", nil, nil, fmt.Sprintf("unexpected trailing text in signature %q", strings.TrimSpace(head[closeAt+1:]))
	}
	name = strings.TrimSpace(head[:open])
	if !isValidGhostDeclName(name, true) {
		return "", "", nil, nil, fmt.Sprintf("invalid ghost declaration name %q", name)
	}
	sc = &specScope{names: map[string]types.Type{}, renamed: map[string]string{}, pkg: t.ti.pkg}

	var out []string
	inside := strings.TrimSpace(head[open+1 : closeAt])
	if inside != "" {
		for _, p := range splitParams(inside) {
			pName, typeText, cut := strings.Cut(strings.TrimSpace(p), " ")
			typeText = strings.TrimSpace(typeText)
			if !cut || pName == "" || typeText == "" {
				return "", "", nil, nil, fmt.Sprintf("expected `name type`, got %q", strings.TrimSpace(p))
			}
			if !token.IsIdentifier(pName) {
				return "", "", nil, nil, fmt.Sprintf("invalid parameter name %q", pName)
			}
			vName := ident(pName)
			if t.pkgFuncs[vName] {
				vName += "_p"
				sc.renamed[pName] = vName
			}
			// A function-typed parameter is a callback: a reference here,
			// with whatever contract `is` binds to it saying the rest.
			if strings.HasPrefix(typeText, "func(") {
				if strings.ContainsAny(typeText, "\r\n;") || strings.Contains(typeText, "//") || strings.Contains(typeText, "/*") {
					return "", "", nil, nil, fmt.Sprintf("invalid function parameter type %q", typeText)
				}
				if expr, err := parser.ParseExpr(typeText); err != nil {
					return "", "", nil, nil, fmt.Sprintf("invalid function parameter type %q", typeText)
				} else if _, ok := expr.(*ast.FuncType); !ok {
					return "", "", nil, nil, fmt.Sprintf("invalid function parameter type %q", typeText)
				}
				sc.names[pName] = funcPlaceholder
				paramTypes = append(paramTypes, funcPlaceholder)
				out = append(out, fmt.Sprintf("%s: Ref", vName))
				continue
			}
			goType := t.resolveTypeName(typeText)
			if goType == nil {
				return "", "", nil, nil, "unknown type " + typeText
			}
			viper := t.viperOf(goType)
			if viper == "" {
				return "", "", nil, nil, "cannot use " + typeText + " in a ghost declaration"
			}
			sc.names[pName] = goType
			paramTypes = append(paramTypes, goType)
			out = append(out, fmt.Sprintf("%s: %s", vName, viper))
		}
	}
	return name, strings.Join(out, ", "), paramTypes, sc, ""
}

// paramNames are the parameters of a signature signatureHeadTyped accepted.
func paramNames(head string) []string {
	var out []string
	if inside := strings.TrimSpace(head[strings.Index(head, "(")+1 : strings.LastIndex(head, ")")]); inside != "" {
		for _, p := range splitParams(inside) {
			out = append(out, strings.Fields(p)[0])
		}
	}
	return out
}

// noteHead records what a ghost declaration takes and gives before any body is
// read, so a call above the declaration converts its arguments all the same.
func (t *translator) noteHead(src string) {
	name := ghostCallName(src)
	at := strings.Index(src, name+"(")
	if name == "" || at < 0 {
		return
	}
	pure := strings.HasSuffix(strings.TrimSpace(src[:at]), "pure func") && !strings.HasSuffix(strings.TrimSpace(src[:at]), "assume pure func")
	if !pure && !strings.HasSuffix(strings.TrimSpace(src[:at]), "predicate") {
		return
	}
	head := src[at:]
	if h, _, _, ok := splitFunctionBody(head); ok {
		head = h
	}
	closeAt := strings.Index(head, ")")
	if closeAt < 0 {
		return
	}
	_, _, ptypes, _, err := t.signatureHeadTyped(head[:closeAt+1])
	if err != "" {
		return // refused where it is translated
	}
	if t.ghostParams == nil {
		t.ghostParams = map[string][]types.Type{}
	}
	t.ghostParams[name] = ptypes
	if res, _, _ := strings.Cut(strings.TrimSpace(head[closeAt+1:]), "\n"); pure {
		if typ := t.resolveTypeName(strings.TrimSpace(res)); typ != nil {
			t.ghostResult[name] = typ
		}
	}
}

// ghostPredicate translates `predicate P(x T) { body }`.
func (t *translator) ghostPredicate(src string) string {
	// No body: an abstract predicate, standing for state this proof does not
	// look inside -- an imported structure's own invariant, say.
	after := strings.TrimSpace(src[len("predicate"):])
	head, body, tail, hasBody := splitBraces(after)
	if tail != "" {
		return t.ghostError(src, afterBody(tail))
	}
	if !hasBody {
		head = after
	}
	name, params, ptypes, sc, err := t.signatureHeadTyped(head)
	if err != "" {
		return t.ghostError(src, err)
	}
	if !isValidGhostDeclName(name, false) {
		return t.ghostError(src, fmt.Sprintf("invalid predicate name %q", name))
	}
	// Emitted as a Viper predicate, so a call to it is the user's declaration
	// and must never be read as the realm-context model (T199).
	t.declared[name] = true
	if t.ghostParams == nil {
		t.ghostParams = map[string][]types.Type{}
	}
	t.ghostParams[name] = ptypes
	if !hasBody {
		return fmt.Sprintf("predicate %s(%s)", ident(name), params)
	}
	if t.predBodies == nil {
		t.predBodies = map[string]predText{}
	}
	t.predBodies[name] = predText{formals: paramNames(head), types: ptypes, src: body}
	sc.inPred = true
	sc.noResult = fmt.Sprintf("predicate %s has no return value, so result cannot be used here", name)
	out, err := t.specBoolExpr(body, sc, nil)
	if err != "" {
		delete(t.declared, name)
		delete(t.ghostParams, name)
		t.refusedGhosts[name] = true
		return t.ghostError(src, err)
	}
	// Record sized-integer bounds for predicate parameters so predicate vacuity
	// probes catch unsatisfiable constraints like `predicate Bad(x uint8) { x > 300 }`.
	t.recordGhostVacTypeFacts(ident(name)+"__vprobe_pred", params, ptypes)
	return fmt.Sprintf("predicate %s(%s) {\n  %s\n}", ident(name), params, out)
}

// ghostFunction translates `pure func F(x T) R <clauses> { body }`.
func (t *translator) ghostFunction(src string) string {
	rest := strings.TrimSpace(src[len("pure func"):])
	head, body, extra, ok := splitFunctionBody(rest)
	if extra != "" {
		return t.ghostError(src, afterBody(extra))
	}
	if !ok {
		// No body: a definitional function, pinned only by its
		// postconditions. The prelude's view functions are the same shape.
		head, body = rest, ""
	}
	closeAt := strings.Index(head, ")")
	if closeAt < 0 {
		return t.ghostError(src, "expected a parameter list")
	}
	name, params, ptypes, sc, err := t.signatureHeadTyped(head[:closeAt+1])
	if err != "" {
		if name != "" {
			t.refusedGhosts[name] = true
		}
		return t.ghostError(src, err)
	}
	if !isValidGhostDeclName(name, false) {
		t.refusedGhosts[name] = true
		return t.ghostError(src, fmt.Sprintf("invalid pure func name %q", name))
	}

	// After the parameters: the result type, then any clauses, one per line.
	tail := strings.TrimSpace(head[closeAt+1:])
	lines := strings.SplitN(tail, "\n", 2)
	resultType := t.resolveTypeName(strings.TrimSpace(lines[0]))
	if resultType == nil {
		t.refusedGhosts[name] = true
		return t.ghostError(src, "unknown result type "+strings.TrimSpace(lines[0]))
	}
	_, resultIsParam := sc.names["result"]
	sc = sc.with("result", resultType)
	sc.inPure = true
	if !resultIsParam {
		sc.markResultVar("result")
	}
	t.ghostResult[name] = resultType
	if w := intWidth(resultType); w != "" {
		if t.pureRetWidth == nil {
			t.pureRetWidth = map[string]string{}
		}
		t.pureRetWidth[ident(name)] = w
	}
	if t.ghostParams == nil {
		t.ghostParams = map[string][]types.Type{}
	}
	t.ghostParams[name] = ptypes

	var clauses []string
	var reqLines []string
	errsBefore := len(t.errs)
	if len(lines) == 2 {
		for _, line := range clauseLines(lines[1]) {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			if line == "decreases" {
				clauses = append(clauses, line)
				continue
			}
			tr := t.specClause(line, sc, nil)
			if strings.HasPrefix(tr, "ensures ") && hasImpureResource(tr, t.preds) {
				delete(t.ghostResult, name)
				delete(t.ghostParams, name)
				t.refusedGhosts[name] = true
				return t.ghostError(src, fmt.Sprintf("pure func %s: ensures clause cannot contain permission/acc(...) or predicate assertions (Viper functions must have pure postconditions)", name))
			}
			if strings.HasPrefix(tr, "requires ") {
				reqLines = append(reqLines, tr)
			}
			clauses = appendSpecClause(clauses, line, tr)
		}
	}
	if len(t.errs) > errsBefore {
		delete(t.ghostResult, name)
		delete(t.ghostParams, name)
		t.refusedGhosts[name] = true
		return t.ghostError(src, clauseDropped)
	}
	// A bodiless pure func reads the heap only through the acc(...) its
	// preconditions name, so in Viper it ignores in-place mutation of anything
	// else (e.g. `a.Add(a, 1)` leaving `uval(a)` unchanged). Every parameter
	// that can reach the heap must appear inside a required acc(...).
	// Refuse outside reviewed shipped speclib modules (typed ones included).
	n := normClause(src)
	if tmpl, ok := instances[n]; ok {
		n = tmpl
	}
	if body == "" && !shippedDecl(n) {
		var accArgs []string // translated, so reads(e) and owns(e) count too
		for _, c := range clauses {
			if strings.HasPrefix(c, "requires") {
				accArgs = append(accArgs, accArguments(c)...)
			}
		}
		var heapParams []string
		for pname, ptype := range sc.names {
			if pname == "result" || ptype == nil || !reachesHeap(ptype, map[types.Type]bool{}) {
				continue
			}
			word := regexp.MustCompile(`\b` + regexp.QuoteMeta(ident(pname)) + `\b`)
			if !slices.ContainsFunc(accArgs, word.MatchString) {
				heapParams = append(heapParams, pname)
			}
		}
		if len(heapParams) > 0 {
			slices.Sort(heapParams)
			delete(t.ghostResult, name)
			t.refusedGhosts[name] = true
			return t.ghostError(src, fmt.Sprintf(
				"pure func %s takes heap-reaching parameter(s) %s outside any required acc(...): "+
					"in Viper a pure function without permission ignores in-place mutations; "+
					"add `requires acc(Pred(%s), wildcard)`",
				name, strings.Join(heapParams, ", "), heapParams[0]))
		}
	}
	var out string
	if body != "" {
		var bodyType types.Type
		var err string
		sc.strict = true
		if out, bodyType, err = t.specExprWithType(body, sc, nil, resultType); err != "" {
			delete(t.ghostResult, name)
			delete(t.ghostParams, name)
			t.refusedGhosts[name] = true
			return t.ghostError(src, err)
		}
		if hasImpureResource(out, t.preds) {
			delete(t.ghostResult, name)
			delete(t.ghostParams, name)
			t.refusedGhosts[name] = true
			return t.ghostError(src, fmt.Sprintf("pure func %s: body cannot contain permission/acc(...) or predicate assertions (Viper functions must be pure)", name))
		}
		if bodyType != nil && !specTypesCompatible(t, bodyType, resultType) {
			delete(t.ghostResult, name)
			delete(t.ghostParams, name)
			t.refusedGhosts[name] = true
			return t.ghostError(src, fmt.Sprintf("pure func %s: body has type %s, expected %s",
				name, t.viperOf(bodyType), t.viperOf(resultType)))
		}
		if !strings.Contains(out, "unfolding ") {
			reqJoined := strings.Join(reqLines, "\n")
			reGlob := regexp.MustCompile(`globals\(\)\.(glob_[A-Za-z0-9_$]+)`)
			for _, gm := range reGlob.FindAllStringSubmatch(out, -1) {
				gf := gm[1]
				if !strings.Contains(reqJoined, "acc(globals()."+gf) {
					delete(t.ghostResult, name)
					delete(t.ghostParams, name)
					t.refusedGhosts[name] = true
					gname := strings.TrimPrefix(gf, "glob_")
					return t.ghostError(src, fmt.Sprintf("pure func %s reads mutable package variable %s without permission (add `requires reads(%s, 1/2)`)", name, gname, gname))
				}
			}
		}
	}
	// A realm-context model function is a clause word, not a Viper function:
	// its call becomes the frame expression at the use site (T199).
	if body == "" && len(clauses) == 0 && realmContextModel[name] {
		t.realmContext[name] = true
		return fmt.Sprintf("// %s(): a realm-context builtin, read from the frame model", name)
	}
	// Emitted as a Viper function, so a call to it is a call to the user's
	// declaration and must never be read as the realm-context model (T199).
	t.declared[name] = true

	// A bodiless function's postconditions are taken on trust: a premise,
	// but only one the proof reaches (listed once every body is translated).
	// A bodied ghost pure func must still be probed by vacuity so `requires false`
	// cannot slip through.
	if body != "" {
		if !slices.Contains(t.ghostPure, ident(name)) {
			t.ghostPure = append(t.ghostPure, ident(name))
		}
	}
	if body == "" && slices.ContainsFunc(clauses, func(c string) bool { return strings.HasPrefix(c, "ensures") }) {
		t.noteUserAssumedDecl("bodiless pure func " + name)
		if !t.ownText && pureOracleRuns(src) {
			t.pureTested = append(t.pureTested, ident(name))
		} else {
			t.pureAssumed = append(t.pureAssumed, ident(name))
		}
	}

	if !slices.ContainsFunc(clauses, func(c string) bool { return strings.HasPrefix(c, "requires") }) {
		if t.stateFree == nil {
			t.stateFree = map[string]bool{}
		}
		t.stateFree[ident(name)] = true // no tickets, so no heap read
	}
	t.recordGhostVacTypeFacts(ident(name), params, ptypes)

	var b strings.Builder
	fmt.Fprintf(&b, "function %s(%s): %s\n", ident(name), params, t.viperOf(resultType))
	for _, c := range orderGhostClauses(clauses) {
		fmt.Fprintf(&b, "  %s\n", c)
	}
	if body == "" {
		return strings.TrimRight(b.String(), "\n")
	}
	fmt.Fprintf(&b, "{ %s }", out)
	return b.String()
}

// splitBraces separates a declaration's head from the body in its first pair
// of braces. tail is the code after them, which nothing would read.
func splitBraces(src string) (head, body, tail string, ok bool) {
	return cutBody(src, strings.Index(src, "{"))
}

// cutBody cuts src at the body whose brace opens at open.
func cutBody(src string, open int) (head, body, tail string, ok bool) {
	if open < 0 {
		return "", "", "", false
	}
	closeAt := closeBrace(src, open)
	if closeAt < 0 {
		return "", "", "", false
	}
	tail = strings.TrimSpace(src[closeAt+1:])
	for strings.HasPrefix(tail, "//") || strings.HasPrefix(tail, "/*") {
		tail = strings.TrimSpace(tail[scanComment(tail, 0):])
	}
	tail, _, _ = strings.Cut(tail, "\n")
	return strings.TrimSpace(src[:open]), strings.TrimSpace(src[open+1 : closeAt]), tail, true
}

// closeBrace is where the brace at open closes, or -1: braces inside quotes
// and comments are text.
func closeBrace(src string, open int) int {
	depth := 0
	for i := open; i < len(src); i++ {
		switch c := src[i]; {
		case c == '"' || c == '\'' || c == '`':
			i = scanQuoted(src, i) - 1
		case c == '/' && i+1 < len(src) && (src[i+1] == '/' || src[i+1] == '*'):
			i = scanComment(src, i) - 1
		case c == '{':
			depth++
		case c == '}':
			if depth--; depth == 0 {
				return i
			}
		}
	}
	return -1
}

func afterBody(tail string) string {
	return fmt.Sprintf("nothing reads %q after the closing brace, which is unsupported: a condition belongs above the body or inside it", tail)
}

// splitFunctionBody separates a pure function's head (signature and any
// clauses) from the body in its braces. A quantifier trigger inside a
// clause is also written in braces, so the body is only a brace that starts
// its own line, or an inline brace on the signature's line (single-line
// functions such as `pure func callerOf(r realm) address { ... }`).
func splitFunctionBody(src string) (head, body, tail string, ok bool) {
	for i := 0; i < len(src); i++ {
		if src[i] != '\n' {
			continue
		}
		j := i + 1
		for j < len(src) && (src[j] == ' ' || src[j] == '\t') {
			j++
		}
		if j < len(src) && src[j] == '{' {
			return cutBody(src, j)
		}
	}
	firstNL := strings.Index(src, "\n")
	if firstNL < 0 {
		firstNL = len(src)
	}
	if open := strings.Index(src, "{"); open >= 0 && open < firstNL {
		return cutBody(src, open)
	}
	return "", "", "", false
}

// clauseDropped: a declaration missing one clause is a weaker contract, and a
// missing ticket clause makes the model believe more than the VM guarantees.
const clauseDropped = "a clause above did not translate, so the whole declaration is refused rather than kept without it"

func (t *translator) ghostError(src, err string) string {
	first := strings.SplitN(strings.TrimSpace(src), "\n", 2)[0]
	t.errs = append(t.errs, fmt.Sprintf("0: in ghost declaration `%s`: %s", first, err))
	return ""
}

// ghostAssume declares an imported function's contract. A client proof needs
// one: without it every call into a dependency is a black hole. Nothing here
// is checked -- the contract is a premise, and the report names it as such.
//
//	assume func (t *avl.Tree) Set(key string, value any) bool
//	  ensures sum(t) == old(sum(t)) - old(bal(t, key)) + value
// assumeDeclSigKey extracts a canonical key for an `assume [pure] func`
// declaration (e.g. "strings.SplitN" or "strings.Builder.Grow") so a user
// ghost block overrides an implied speclib declaration of the same function.
func assumeDeclSigKey(decl string) string {
	body := strings.TrimSpace(decl)
	for {
		line, rest, found := strings.Cut(body, "\n")
		t := strings.TrimSpace(line)
		if t != "" && !strings.HasPrefix(t, "//") {
			break
		}
		if !found {
			return ""
		}
		body = rest
	}
	for _, kw := range []string{"assume pure func ", "assume func "} {
		rest, ok := strings.CutPrefix(body, kw)
		if !ok {
			continue
		}
		rest = strings.TrimSpace(rest)
		if strings.HasPrefix(rest, "(") {
			closeAt := strings.Index(rest, ")")
			if closeAt < 0 {
				return ""
			}
			fields := strings.Fields(rest[1:closeAt])
			if len(fields) != 2 {
				return ""
			}
			recvType := strings.TrimPrefix(fields[1], "*")
			after := strings.TrimSpace(rest[closeAt+1:])
			if open := strings.Index(after, "("); open > 0 {
				return recvType + "." + strings.TrimSpace(after[:open])
			}
			return ""
		}
		if open := strings.Index(rest, "("); open > 0 {
			return strings.TrimSpace(rest[:open])
		}
	}
	return ""
}

func (t *translator) ghostAssume(src string, pure bool) string {
	kw := "assume func"
	if pure {
		kw = "assume pure func"
	}
	src, flag, flagged, ferr := cutStubFlag(src)
	if ferr != "" {
		return t.ghostError(src, ferr)
	}
	rest := strings.TrimSpace(src[len(kw):])

	// A variadic library function promising nothing, `assume func chain.Emit(typ
	// string, attrs ...string)`: its per-arity stubs stay, and count as assumed.
	if head, _, _ := strings.Cut(rest, "\n"); !pure && !strings.HasPrefix(rest, "(") &&
		strings.Contains(head, "...") && !strings.Contains(rest, "\n") {
		if bare, _, ok := strings.Cut(head, "("); ok && strings.Contains(bare, ".") {
			pkgName, fn, _ := strings.Cut(strings.TrimSpace(bare), ".")
			name := ident(pkgName + "_" + fn)
			if t.assumedVariadic == nil {
				t.assumedVariadic = map[string]bool{}
			}
			t.assumedVariadic[name] = true
			t.noteUserAssumedDecl("assume func " + name)
			if !t.ownText && oracleRuns(src) {
				t.oracleChecked = append(t.oracleChecked, name)
			} else {
				t.premises = append(t.premises, name)
			}
			return "// " + name + ": assumed, variadic, promises nothing (a stub per arity)"
		}
	}

	// An optional receiver, written as Gno writes it.
	var recvName, recvType string
	if strings.HasPrefix(rest, "(") {
		closeAt := strings.Index(rest, ")")
		if closeAt < 0 {
			return t.ghostError(src, "expected a receiver")
		}
		fields := strings.Fields(rest[1:closeAt])
		if len(fields) != 2 {
			return t.ghostError(src, "a receiver is a name and a type")
		}
		if !token.IsIdentifier(fields[0]) {
			return t.ghostError(src, fmt.Sprintf("invalid receiver name %q", fields[0]))
		}
		recvName, recvType = fields[0], fields[1]
		rest = strings.TrimSpace(rest[closeAt+1:])
	}

	closeAt := matchParen(rest)
	if closeAt < 0 {
		return t.ghostError(src, "expected a parameter list")
	}
	bare, params, sc, err := t.signatureHead(rest[:closeAt+1])
	if err != "" {
		return t.ghostError(src, err)
	}

	// pkg.F is named as the call sites name it, so one assumed contract
	// covers every call into that package's function.
	name := ident(bare)
	// The Go object the contract is written for: a contract must bind to it,
	// never to the mangled Viper string alone (T235r2 B).
	var fnObj *types.Func
	var wantPaths []string
	if pkgName, fn, dotted := strings.Cut(bare, "."); dotted {
		name = ident(pkgName + "_" + fn)
		wantPaths = t.moduleExpectedPkgPaths(pkgName)
		if t.ti != nil && t.ti.pkg != nil {
			named, _ := t.ti.importNamed(pkgName)
			for _, imp := range t.ti.pkg.Imports() {
				if len(wantPaths) > 0 && !slices.Contains(wantPaths, imp.Path()) || len(wantPaths) == 0 && imp != named {
					continue
				}
				if f, isFunc := imp.Scope().Lookup(fn).(*types.Func); isFunc {
					fnObj = f
				}
			}
		}
	} else if recvType == "" && t.ti != nil && t.ti.pkg != nil {
		if f, isFunc := t.ti.pkg.Scope().Lookup(bare).(*types.Func); isFunc {
			fnObj = f
		}
	}
	if recvType != "" {
		owner := t.resolveTypeName(recvType)
		if owner == nil {
			return t.ghostError(src, "unknown receiver type "+recvType)
		}
		if rpkg, _, dotted := strings.Cut(strings.TrimPrefix(recvType, "*"), "."); dotted {
			wantPaths = t.moduleExpectedPkgPaths(rpkg)
		} else if t.composeModPath[t.specModule] != "" {
			wantPaths = []string{t.composeModPath[t.specModule]}
		}
		// Named exactly as a call site names it, so the stub is replaced
		// rather than duplicated. The method's own receiver decides that
		// name, which is not always the type the author wrote: a promoted
		// or aliased method belongs to the type that declares it.
		recv := t.typeNameOf(deref(owner))
		if obj, _, _ := types.LookupFieldOrMethod(owner, true, t.ti.pkg, bare); obj != nil {
			if f, isFunc := obj.(*types.Func); isFunc {
				if len(wantPaths) == 0 || f.Pkg() == nil || slices.Contains(wantPaths, f.Pkg().Path()) {
					fnObj = f
				}
				if sig, isSig := f.Type().(*types.Signature); isSig && sig.Recv() != nil {
					recv = t.typeNameOf(deref(sig.Recv().Type()))
				}
			}
		}
		name = methodName(recv, bare)
		sc = sc.with(recvName, owner)
		sc.recv = recvName
		recvVName := ident(recvName)
		if t.pkgFuncs[recvVName] {
			recvVName += "_p"
			if sc.renamed == nil {
				sc.renamed = map[string]string{}
			}
			sc.renamed[recvName] = recvVName
		}
		params = strings.TrimPrefix(
			fmt.Sprintf("%s: %s, %s", recvVName, t.viperOf(owner), params), ", ")
		params = strings.TrimSuffix(params, ", ")
	}

	if t.assumedLib[name] {
		return ""
	}
	// After the parameters: an optional result type, then the clauses.
	// The result type, if there is one, is the rest of the signature LINE --
	// trimming the whole tail first would pull the next line's `requires`
	// up into it, which is how a contract over `func()` was read as one
	// returning a type called "requires".
	first, more, hasMore := strings.Cut(rest[closeAt+1:], "\n")
	lines := []string{first}
	if hasMore {
		lines = append(lines, more)
	}
	var returns string
	if head := strings.TrimSpace(lines[0]); head != "" {
		// One result is `result`; several are `result0`, `result1`, ...
		// so an arity the call sites expect can still be declared.
		names := []string{head}
		multi := strings.HasPrefix(head, "(") && strings.HasSuffix(head, ")")
		if multi {
			names = strings.Split(strings.TrimSuffix(strings.TrimPrefix(head, "("), ")"), ",")
		}
		var outs []string
		for i, n := range names {
			rt := t.resolveTypeName(strings.TrimSpace(n))
			if rt == nil {
				return t.ghostError(src, "unknown result type "+strings.TrimSpace(n))
			}
			rname := fmt.Sprintf("result%d", i)
			switch {
			case multi:
				if _, collision := sc.names[rname]; collision {
					return t.ghostError(src, fmt.Sprintf("assume func parameter name %q collides with return name %q; rename the parameter", rname, rname))
				}
				sc = sc.with(rname, rt)
				sc.markResultVar(rname)
			case pure:
				// A Viper function's value really is `result`.
				if _, collision := sc.names["result"]; collision {
					return t.ghostError(src, "assume pure func parameter name \"result\" collides with return value; rename the parameter")
				}
				rname = "result"
				sc = sc.with("result", rt)
				sc.markResultVar("result")
				if w := intWidth(rt); w != "" {
					if t.pureRetWidth == nil {
						t.pureRetWidth = map[string]string{}
					}
					t.pureRetWidth[name] = w
				}
			default:
				// `result` is Viper's own keyword for a function's value, so
				// a method cannot declare it: the author still writes it.
				if _, collision := sc.names["result"]; collision {
					return t.ghostError(src, "assume func parameter name \"result\" collides with return value; rename the parameter")
				}
				rname = "res0"
				sc.resultAlias = rname
				sc = sc.with("result", rt)
				sc.markResultVar("result")
				sc.markResultVar("res0")
			}
			outs = append(outs, fmt.Sprintf("%s: %s", rname, t.viperOf(rt)))
			t.resultTypes[name] = append(t.resultTypes[name], t.viperOf(rt))
			if i == 0 {
				t.sigs[name] = t.viperOf(rt)
			}
		}
		returns = fmt.Sprintf(" returns (%s)", strings.Join(outs, ", "))
		t.results[name] = len(outs)
	} else {
		t.results[name] = 0
	}

	var clauses []string
	errsBefore := len(t.errs)
	sc.inAssume = true
	if pure {
		sc.inPure = true
	}
	if strings.Contains(bare, ".") || strings.Contains(recvType, ".") || (fnObj != nil && fnObj.Pkg() != nil && !t.isLocalPkg(fnObj.Pkg())) {
		sc.externalAssume = true
	}
	t.callbackOf, t.callbackCtx = map[string]string{}, map[string][]string{} // those of this function alone
	if len(lines) == 2 {
		for _, line := range clauseLines(lines[1]) {
			if line = strings.TrimSpace(line); line != "" {
				if line == "mutates" {
					if !pure {
						if t.mutatesArgs == nil {
							t.mutatesArgs = map[string]bool{}
						}
						t.mutatesArgs[name] = true
					}
					continue
				}
				tr := t.specClause(line, sc, nil)
				if pure && strings.HasPrefix(tr, "ensures ") && hasImpureResource(tr, t.preds) {
					return t.ghostError(src, fmt.Sprintf("assume pure func %s: ensures clause cannot contain permission/acc(...) or predicate assertions (Viper functions must have pure postconditions)", name))
				}
				clauses = appendSpecClause(clauses, line, tr)
			}
		}
	}
	if len(t.errs) > errsBefore {
		return t.ghostError(src, clauseDropped)
	}
	clauses, drift := t.addAssumedTreeFieldReads(clauses)
	if len(drift) > 0 {
		return t.ghostError(src, assumedDriftMsg(drift))
	}

	// A callback parameter bound here must bind at the call sites too, or a
	// literal supplied to an assumed function would be lifted unchecked --
	// the contract would constrain the caller and not the callback.
	t.runsParam[name] = true
	if t.paramContract[name] == nil {
		t.paramContract[name] = map[int]string{}
	}
	for i, p := range strings.Split(params, ", ") {
		pname, _, _ := strings.Cut(p, ":")
		if c := t.callbackOf[strings.TrimSpace(pname)]; c != "" {
			// The receiver leads the Viper parameters but is not one of the
			// Gno call's arguments, which is what the index counts.
			at := i
			if recvType != "" {
				at--
			}
			t.paramContract[name][at] = c
			if ctx := t.callbackCtx[strings.TrimSpace(pname)]; len(ctx) > 0 {
				if t.paramCtx[name] == nil {
					t.paramCtx[name] = map[int][]string{}
				}
				t.paramCtx[name][at] = ctx
			}
		}
	}

	// A value receiver may call this on a field it shares only if the call
	// cannot write that field's object; see checkValueRecv.
	if recvName != "" && len(lines) == 2 {
		t.readShare[name] = fractionalOnly(lines[1], recvName)
	}

	// Registered as declared so no stub is generated for it, and recorded so
	// the verdict can say which assumed contracts an oracle tests on
	// the VM and which nothing checks.
	t.declared[name] = true
	if len(wantPaths) > 0 {
		if t.assumePkgPath == nil {
			t.assumePkgPath = map[string][]string{}
		}
		t.assumePkgPath[name] = wantPaths
	}
	if fnObj != nil {
		if t.assumeObj == nil {
			t.assumeObj = map[string][]*types.Func{}
		}
		t.assumeObj[name] = append(t.assumeObj[name], fnObj)
		t.noteAssumedFn(fnObj, strings.Join(lines[1:], "\n"))
		if t.boundArg == nil {
			t.boundArg = map[string]map[int]bool{}
		}
		bound := map[int]bool{}
		for at := range t.paramContract[name] {
			bound[at] = true
		}
		t.boundArg[fnObj.FullName()] = bound
	}
	if t.assumedLib == nil {
		t.assumedLib = map[string]bool{}
	}
	t.assumedLib[name] = true
	if recvName != "" && t.viperOf(sc.names[recvName]) == "Ref" {
		if t.assumedRefRecv == nil {
			t.assumedRefRecv = map[string]bool{}
		}
		t.assumedRefRecv[name] = true
	}
	// A same-package function may write any global, reach through any
	// never-reassigned global pointer, or re-enter through stored handlers:
	// no import cycle rules that out, so its call forgets everything an
	// unassumed sibling forgets.
	samePkgAssumed := !pure && fnObj != nil && fnObj.Pkg() == t.ti.pkg && !shimFuncs[fnObj.Name()]
	if samePkgAssumed {
		t.assumedSib[name], t.dynamic[name] = true, true
	}
	// A non-pure assumed method on a foreign interface (e.g. grc20.Teller) or
	// taking a non-sealed method-bearing interface (e.g. sort.Interface) performs
	// dynamic dispatch and may re-enter exported entries or mutate arg reach.
	// So does one that runs a function its argument holds: a router's handler.
	if !pure && (assumeIsDynamicInterface(sc, recvName) || t.ti.runsHeldFunc(fnObj) && assumeHoldsFunc(sc)) {
		t.dynamic[name] = true
		if t.mutatesArgs == nil {
			t.mutatesArgs = map[string]bool{}
		}
		t.mutatesArgs[name] = true
	}
	if pure {
		t.noteUserAssumedDecl("assume pure func " + name)
	} else {
		t.noteUserAssumedDecl("assume func " + name)
	}
	switch {
	case pure && len(clauses) == 0:
		t.reads = append(t.reads, name)
		if !t.ownText && oracleReadRuns(src) {
			t.readsChecked = append(t.readsChecked, name)
		}
	case !samePkgAssumed && !t.ownText && oracleRuns(src):
		t.oracleChecked = append(t.oracleChecked, name)
	default:
		// A Lean manifest is an unchecked claim until Lean is actually run on
		// it: record the claim for labelling, and keep name in t.premises so
		// neither PREMISES nor cert/JSON drops it as discharged.
		if lvl, ok := leanProves(name, src); ok {
			t.leanChecked = append(t.leanChecked, name)
			if t.leanCheckedLvl == nil {
				t.leanCheckedLvl = map[string]string{}
			}
			t.leanCheckedLvl[name] = lvl
		}
		t.premises = append(t.premises, name)
	}
	if pure {
		t.pure[name] = true
	}

	var b strings.Builder
	if flagged {
		npif, err := t.stubFlagDecl(name, bare, recvName, recvType, params, flag, sc)
		if err != "" {
			return t.ghostError(src, err)
		}
		if t.nopanicPkg() { // only a nopanic package asserts flags
			b.WriteString(npif)
		}
	}
	if pure {
		// A function, not a method: only a function may be named in a
		// specification, which is the point of assuming a pure import.
		fmt.Fprintf(&b, "function %s(%s): %s\n", name, params, t.sigs[name])
	} else {
		fmt.Fprintf(&b, "method %s(%s)%s\n", name, params, returns)
	}
	for _, c := range orderContract(clauses) {
		fmt.Fprintf(&b, "  %s\n", c)
	}
	return strings.TrimRight(b.String(), "\n")
}

func isVMSealedInterface(typ types.Type) bool {
	if typ == nil {
		return false
	}
	if isRealmType(typ) || isRuntimeRealmType(typ) {
		return true
	}
	if named, ok := types.Unalias(typ).(*types.Named); ok {
		if named.Obj().Pkg() != nil && named.Obj().Pkg().Path() == "chain/banker" && named.Obj().Name() == "Banker" {
			return true
		}
	}
	if iface, ok := types.Unalias(typ).Underlying().(*types.Interface); ok && iface.NumMethods() == 0 {
		return true
	}
	return false
}

func assumeIsDynamicInterface(sc *specScope, recvName string) bool {
	if sc == nil {
		return false
	}
	if recvName != "" {
		if rt := sc.names[recvName]; rt != nil {
			if _, ok := types.Unalias(rt).Underlying().(*types.Interface); ok && !isVMSealedInterface(rt) {
				return true
			}
		}
	}
	for pname, pt := range sc.names {
		if pname == "result" || pname == recvName || pt == nil {
			continue
		}
		if iface, ok := types.Unalias(pt).Underlying().(*types.Interface); ok && iface.NumMethods() > 0 && !isVMSealedInterface(pt) {
			return true
		}
	}
	return false
}

// ghostContract declares what any function value of a given shape promises.
// Viper has no function values, so the contract becomes the method that a
// call through one goes to. Two things follow from it: a call site must
// hand over the footprint the contract requires, and a function literal
// passed where the contract is expected has to be checked against it.
//
//	contract NodeVisitor(n *Node) bool
//	  requires acc(Mem(n), 1/2)
//	  ensures  acc(Mem(n), 1/2)
func (t *translator) ghostContract(src string) string {
	rest := strings.TrimSpace(src[len("contract"):])
	closeAt := matchParen(rest)
	if closeAt < 0 {
		return t.ghostError(src, "expected a parameter list")
	}
	name, params, sc, err := t.signatureHead(rest[:closeAt+1])
	if err != "" {
		return t.ghostError(src, err)
	}
	if !isValidGhostDeclName(name, false) {
		return t.ghostError(src, fmt.Sprintf("invalid contract name %q", name))
	}
	// The Gno types of the parameters, so a lifted literal's ghost
	// statements can name the context the walk supplies.
	paramGo := map[string]types.Type{}
	for n, typ := range sc.names {
		paramGo[n] = typ
	}
	// Parameter names and types are kept: a literal checked against this
	// contract is emitted with them, so the clauses below still name its
	// arguments.
	var pnames, ptypes []string
	if params != "" {
		for _, p := range strings.Split(params, ", ") {
			nm, ty, _ := strings.Cut(p, ": ")
			pnames, ptypes = append(pnames, nm), append(ptypes, ty)
		}
	}
	// The function value itself leads, as a receiver does for a method.
	params = strings.TrimSuffix(envParam+": Ref, "+params, ", ")
	// A call through a callback contract may run a closure in this frame,
	// so the trampoline carries the ghost top unless the contract's first
	// parameter is a realm (a crossing callback mints its own).
	crossingContract := len(pnames) > 0 && isRealmType(paramGo[pnames[0]])
	if t.frameMode() && !crossingContract {
		params += ", top: Int"
		t.topParam[name+"_call"] = true
	} else if t.frameMode() {
		delete(t.topParam, name+"_call")
	}

	// The result type, if any, is on the signature's line: a contract with
	// no result starts its clauses on the next one.
	lines := strings.SplitN(rest[closeAt+1:], "\n", 2)
	if c := strings.Index(lines[0], "//"); c >= 0 {
		lines[0] = lines[0][:c] // a comment after the signature is not its result
	}
	var returns string
	if head := strings.TrimSpace(lines[0]); head != "" {
		rt := t.resolveTypeName(head)
		if rt == nil {
			return t.ghostError(src, "unknown result type "+head)
		}
		sc.resultAlias = "res0"
		sc = sc.with("result", rt)
		returns = fmt.Sprintf(" returns (res0: %s)", t.viperOf(rt))
		t.sigs[name+"_call"] = t.viperOf(rt)
		t.resultTypes[name+"_call"] = []string{t.viperOf(rt)}
		t.results[name+"_call"] = 1
	} else {
		t.results[name+"_call"] = 0
		sc.noResult = fmt.Sprintf("contract %s has no result: `result` names nothing", name)
	}

	var clauses []string
	errsBefore := len(t.errs)
	sc.given = true
	if len(lines) == 2 {
		for _, line := range clauseLines(lines[1]) {
			if line = strings.TrimSpace(line); line != "" {
				clauses = appendSpecClause(clauses, line, t.specClause(line, sc, nil))
			}
		}
	}
	sc.given = false
	if len(t.errs) > errsBefore {
		return t.ghostError(src, clauseDropped)
	}

	t.contracts[name] = true
	t.contractParams[name], t.contractTypes[name] = pnames, ptypes
	t.contractGo[name] = paramGo
	t.declared[name+"_call"] = true
	// The bare name is the author's too: a call to it must not become the
	// realm-context frame model (T199 fix 6).
	t.declared[name] = true
	// A contract some fitted body re-enters through carries that body's
	// obligations: whoever calls through it holds the invariant and the
	// globals the fitted bodies need, so a re-entering call is sound there.
	own := len(clauses)
	if t.reContract[name] {
		held := uniq(append(slices.Clone(t.contractNeed[name]), t.invariantGlobals()...))
		if all := t.globalTermsFor(held, name+"_call"); all != "" {
			clauses = append(clauses, "requires "+all, "ensures  "+all)
		}
		for _, inv := range t.invariants {
			clauses = append(clauses, t.packageClause("requires "+inv, sc, nil), t.packageClause("ensures  "+inv, sc, nil))
		}
	} else if all := t.globalTermsFor(t.contractNeed[name], name+"_call"); all != "" {
		// A body fitted here writes what it needs while the call runs: the
		// call takes those globals, or its caller would keep them framed.
		clauses = append(clauses, "requires "+all, "ensures  "+all)
	}
	t.contractRan[name] = slices.Clone(clauses[own:])
	t.contractClauses[name] = clauses
	t.contractSig[name] = rest[:closeAt+1] + " " + strings.TrimSpace(lines[0])

	var b strings.Builder
	fmt.Fprintf(&b, "// a call through any function value bound to %s\nmethod %s_call(%s)%s\n",
		name, name, params, returns)
	// Calling a closure uses what it captured, so the caller hands over its
	// environment and gets it back. Without this a callback could not read
	// the variables it closed over.
	all := append([]string{"requires ClosureEnv(" + envParam + ")", "ensures  ClosureEnv(" + envParam + ")"}, clauses...)
	// A contract a fitted body re-enters through already carries that body's
	// globals unconditionally (above); the per-tag guarded clauses would ask
	// for them twice.
	if !t.reContract[name] && len(t.contractNeed[name]) == 0 {
		all = append(all, t.litGlobalClauses(name, "")...)
	}
	t.contractOwed[name] = slices.ContainsFunc(all[1:], func(c string) bool { return strings.HasPrefix(c, "requires") })
	for _, c := range dedupAccLocations(orderContract(t.addTreeFieldReads(all))) {
		fmt.Fprintf(&b, "  %s\n", c)
	}
	return strings.TrimRight(b.String(), "\n")
}

// oracleReadRuns says whether a clause-less pure read is, word for word, a
// shipped module's read that an oracle quotes above a stability test.
func oracleReadRuns(src string) bool {
	n := normClause(src)
	if strings.Contains(n, "\n") || !oracleClausesCached()[n] {
		return false
	}
	return shippedDecl(n)
}

// pureOracleRuns says whether a bodiless pure function is, word for word, a
// shipped module's and every one of its ensures lines is quoted by an oracle
// above a test (`// pure func F(...)` then indented clauses, then `func Test`).
func pureOracleRuns(src string) bool {
	n := templateOf(src)
	if !shippedDecl(n) {
		return false
	}
	lines := strings.Split(n, "\n")
	pureQuotesMu.Lock()
	if pureQuotes == nil || pureQuotesFor != oracleSrc {
		pureQuotesFor, pureQuotes = oracleSrc, pureOracleQuotes()
	}
	quoted := pureQuotes[lines[0]]
	pureQuotesMu.Unlock()
	for _, l := range lines[1:] {
		if strings.HasPrefix(l, "ensures") && !quoted[oneBlank(l)] {
			return false
		}
	}
	return true
}

// noteSpecCall records a ghost call site: from a verified function it is a
// seed, from a ghost declaration it is an edge that only counts if the
// declaration itself is reached.
func (t *translator) noteSpecCall(name string) {
	if t.inMethod != "" {
		t.specSeeds[name] = true
		return
	}
	if t.specOwner == "" {
		return
	}
	if t.specCalls[t.specOwner] == nil {
		t.specCalls[t.specOwner] = map[string]bool{}
	}
	t.specCalls[t.specOwner][name] = true
}

// listPureAssumed appends the assumed pure functions a proof reaches: those a
// verified function's contract or body calls, directly or through another
// reached ghost declaration.
func (t *translator) listPureAssumed() {
	reached := map[string]bool{}
	for n := range t.specSeeds {
		reached[n] = true
	}
	for grew := true; grew; {
		grew = false
		for n := range reached {
			if !t.specDecls[n] {
				continue
			}
			for c := range t.specCalls[n] {
				if !reached[c] {
					reached[c], grew = true, true
				}
			}
		}
	}
	for _, name := range t.pureAssumed {
		if reached[name] && !slices.Contains(t.premises, name) {
			t.premises = append(t.premises, name)
		}
	}
	// An oracle tests the function, but it is still a premise only when
	// the proof reaches it; otherwise it is a definition nobody used.
	for _, name := range t.pureTested {
		if reached[name] && !slices.Contains(t.oracleChecked, name) {
			t.oracleChecked = append(t.oracleChecked, name)
		}
	}
}

// templateOf is src normalised, or the declaration it is an instance of.
func templateOf(src string) string {
	n := normClause(src)
	return cmp.Or(instances[n], n)
}

// shippedDecl says whether some shipped module declares n (normalised).
func shippedDecl(n string) bool { return shippedDecls()[n] }

// shippedDecls is every shipped module's declaration, normalised; the
// embedded library never changes, so it is read once.
var shippedDecls = sync.OnceValue(func() map[string]bool {
	out := map[string]bool{}
	for _, m := range specModules() {
		b, err := shippedSpecs.ReadFile("speclib/" + m + ".spec")
		if err != nil {
			continue
		}
		_, _, body := splitModule(string(b))
		for _, d := range splitGhostDecls(strings.TrimSpace(body)) {
			out[normClause(d)] = true
		}
	}
	return out
})

// pureQuotesFor and pureQuotes memoise pureOracleQuotes for one oracleSrc.
var (
	pureQuotesMu  sync.Mutex
	pureQuotesFor string
	pureQuotes    map[string]map[string]bool
)

// pureOracleQuotes maps each `pure func` head an oracle quotes above a test
// function to the clause lines quoted under it, spaces collapsed.
func pureOracleQuotes() map[string]map[string]bool {
	out := map[string]map[string]bool{}
	lines := strings.Split(oracleSrc, "\n")
	for i := 0; i < len(lines); i++ {
		head, ok := strings.CutPrefix(strings.TrimSpace(lines[i]), "// ")
		if !ok || !strings.HasPrefix(head, "pure func ") {
			continue
		}
		var clauses []string
		j := i + 1
		for ; j < len(lines); j++ {
			rest, ok := strings.CutPrefix(strings.TrimSpace(lines[j]), "//")
			if !ok || !strings.HasPrefix(rest, "  ") {
				break
			}
			clauses = append(clauses, oneBlank(rest))
		}
		for j < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[j]), "//") {
			j++
		}
		fn := strings.TrimSpace(strings.TrimPrefix(head, "pure func "))
		open := strings.IndexByte(fn, '(')
		if open < 0 {
			// Prose, not a quote: `// pure func bal is the balance ...`.
			continue
		}
		fn = strings.TrimSpace(fn[:open])
		if j < len(lines) && strings.HasPrefix(lines[j], "func Test") && testCalls(lines, j, fn) {
			if out[head] == nil {
				out[head] = map[string]bool{}
			}
			for _, c := range clauses {
				out[head][c] = true
			}
		}
	}
	return out
}

// testCalls reports whether the test function starting at line j calls
// name in a position that always runs. Calls inside a closure, a conditional
// body, a loop body or after a return or panic are not calls the test makes.
func testCalls(lines []string, j int, name string) bool {
	src := testFuncText(lines, j)
	if src == "" {
		return false
	}
	f, err := parser.ParseFile(token.NewFileSet(), "", "package p\n"+src, parser.SkipObjectResolution)
	if err != nil {
		return false
	}
	parents := map[ast.Node]ast.Node{}
	var stack []ast.Node
	ast.Inspect(f, func(n ast.Node) bool {
		if n == nil {
			stack = stack[:len(stack)-1]
			return true
		}
		if len(stack) > 0 {
			parents[n] = stack[len(stack)-1]
		}
		stack = append(stack, n)
		return true
	})
	fd, _ := f.Decls[0].(*ast.FuncDecl)
	if fd == nil || fd.Body == nil {
		return false
	}
	// A local declared in the test shadows a package-level helper of the
	// same name, so a call of it tests nothing.
	local := map[string]bool{}
	for _, fl := range []*ast.FieldList{fd.Type.Params, fd.Type.Results} {
		if fl == nil {
			continue
		}
		for _, field := range fl.List {
			for _, n := range field.Names {
				local[n.Name] = true
			}
		}
	}
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		switch s := n.(type) {
		case *ast.AssignStmt:
			if s.Tok == token.DEFINE {
				for _, e := range s.Lhs {
					if id, ok := e.(*ast.Ident); ok {
						local[id.Name] = true
					}
				}
			}
		case *ast.GenDecl:
			for _, spec := range s.Specs {
				if vs, ok := spec.(*ast.ValueSpec); ok {
					for _, id := range vs.Names {
						local[id.Name] = true
					}
				}
			}
		case *ast.RangeStmt:
			if s.Tok == token.DEFINE {
				for _, e := range []ast.Expr{s.Key, s.Value} {
					if id, ok := e.(*ast.Ident); ok {
						local[id.Name] = true
					}
				}
			}
		case *ast.FuncLit, *ast.TypeSwitchStmt: // a call inside one does not count; its := is an AssignStmt
		case *ast.FuncDecl, *ast.ValueSpec: // fd itself; in a GenDecl
		default:
			unlisted(s, kBinds) // declares no name
		}
		return true
	})
	if local[name] {
		return false
	}
	found := false
	ast.Inspect(f, func(n ast.Node) bool {
		c, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		id, ok := c.Fun.(*ast.Ident)
		if !ok || id.Name != name {
			return true
		}
		var child ast.Node = c
		for p := parents[c]; p != nil; child, p = p, parents[p] {
			switch s := p.(type) {
			case *ast.BinaryExpr:
				if (s.Op == token.LAND || s.Op == token.LOR) && child == s.Y {
					return true
				}
			case *ast.FuncLit:
				return true
			case *ast.IfStmt:
				if child == s.Body || child == s.Else {
					return true
				}
			case *ast.ForStmt:
				if child == s.Body || child == s.Post {
					return true
				}
			case *ast.RangeStmt:
				if child == s.Body {
					return true
				}
			case *ast.SwitchStmt:
				if child == s.Body {
					return true
				}
			case *ast.TypeSwitchStmt:
				if child == s.Body {
					return true
				}
			case *ast.SelectStmt:
				if child == s.Body {
					return true
				}
			case *ast.CaseClause, *ast.CommClause:
				return true
			case *ast.BlockStmt:
				if child != s.List[0] {
					return true
				}
			default:
				unlisted(s, kLoops|kBranches) // only these run a part of theirs some of the time
			}
		}
		found = true
		return true
	})
	return found
}

// testFuncText returns the test function starting at line j, found by
// scanning tokens so strings and comments cannot unbalance its braces.
func testFuncText(lines []string, j int) string {
	src := strings.Join(lines[j:], "\n")
	fset := token.NewFileSet()
	file := fset.AddFile("", fset.Base(), len(src))
	var s scanner.Scanner
	s.Init(file, []byte(src), nil, 0)
	depth, started := 0, false
	for {
		pos, tok, _ := s.Scan()
		if tok == token.EOF {
			return ""
		}
		if !started {
			if tok == token.FUNC {
				started = true
			}
			continue
		}
		switch tok {
		case token.LBRACE:
			depth++
		case token.RBRACE:
			depth--
			if depth == 0 {
				return src[:file.Offset(pos)+1]
			}
		}
	}
}

// wandWhy is the refusal for magic wands: an opaque call forgets every heap
// cell and predicate instance it can name, but a wand holds both out of reach.
func wandWhy() string {
	return "magic wands (--*, package, apply) are unsupported: an opaque call could not forget what a wand holds, so this file is unsupported"
}

// noteWandText refuses the file when a ghost declaration (a spec module in
// use, or a /*@ ... @*/ block) uses a wand.
func (t *translator) noteWandText(text string) {
	if strings.Contains(text, "--*") {
		t.wandWhy = wandWhy()
	}
}

// noteWandSource scans the source's ghost statements: a raw `package` or
// `apply` statement is a wand, and any `--*` in ghost text is one too (T239 B).
// It is lexer-driven, so a `/*@` inside a comment or literal is not a block.
func (t *translator) noteWandSource(srcs [][]string) {
	for _, lines := range srcs {
		in := false
		st := &lexState{}
		for _, line := range lines {
			text := strings.TrimSpace(line)
			if in {
				if strings.Contains(text, "@*/") {
					in = false
				}
				if strings.Contains(text, "--*") {
					t.wandWhy = wandWhy()
				}
				advanceLex(st, line, 0)
				continue
			}
			if !st.inBlock && !st.inRaw && strings.HasPrefix(text, "// @") {
				clause := strings.TrimSpace(strings.TrimPrefix(text, "// @"))
				if raw, ok := strings.CutPrefix(clause, "raw "); ok {
					raw = strings.TrimSpace(raw)
					if strings.HasPrefix(raw, "package ") || strings.HasPrefix(raw, "apply ") {
						t.wandWhy = wandWhy()
					}
				}
				if strings.Contains(clause, "--*") {
					t.wandWhy = wandWhy()
				}
				continue
			}
			// A block that starts after code on its line is still a
			// block, and its text still must not use a wand (T199 fix 6).
			at := ghostStart(line, st)
			if at < 0 {
				continue
			}
			body := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line[at:]), "/*@"))
			in = !strings.Contains(body, "@*/")
			if strings.Contains(body, "--*") {
				t.wandWhy = wandWhy()
			}
			advanceLex(st, line, at)
		}
	}
}

// reachesHeap: a value of typ can lead to a location another call may write
// (pointer, slice, map, chan, func, interface, or an aggregate holding one).
func reachesHeap(typ types.Type, seen map[types.Type]bool) bool {
	if seen[typ] {
		return false
	}
	seen[typ] = true
	switch u := typ.Underlying().(type) {
	case *types.Pointer, *types.Slice, *types.Map, *types.Chan, *types.Signature, *types.Interface:
		return true
	case *types.Array:
		return reachesHeap(u.Elem(), seen)
	case *types.Struct:
		for i := 0; i < u.NumFields(); i++ {
			if reachesHeap(u.Field(i).Type(), seen) {
				return true
			}
		}
	}
	return false
}

// orderGhostClauses puts requires before ensures while keeping each decreases
// clause as its own indented line (preserving ghost pure func layout).
func orderGhostClauses(clauses []string) []string {
	var req, ens, rest []string
	for _, c := range clauses {
		t := strings.TrimSpace(c)
		switch {
		case strings.HasPrefix(t, "requires"):
			req = append(req, c)
		case strings.HasPrefix(t, "ensures"):
			ens = append(ens, c)
		default:
			rest = append(rest, c)
		}
	}
	return append(append(req, ens...), rest...)
}

// clauseLines is a ghost declaration's clauses, one each: a line that opens
// none continues the one before it, as in a `// @` contract.
func clauseLines(src string) []string {
	var out []string
	for _, line := range strings.Split(src, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "//") {
			continue
		}
		if len(out) > 0 && line != "mutates" && out[len(out)-1] != "mutates" && !opensClause(line) {
			out[len(out)-1] = joinClause(out[len(out)-1], line)
			continue
		}
		out = append(out, line)
	}
	return out
}

// appendSpecClause appends the Viper clause(s) emitted by specClause,
// splitting multi-line output (such as `preserves` with spaces or tabs, or
// `cb is Contract`) so orderContract keeps every requires before every ensures.
func appendSpecClause(clauses []string, raw, out string) []string {
	if strings.Contains(out, "\n") {
		for _, part := range strings.Split(out, "\n") {
			if p := strings.TrimSpace(part); p != "" {
				clauses = append(clauses, p)
			}
		}
		return clauses
	}
	if strings.TrimSpace(out) == "" {
		return clauses
	}
	return append(clauses, out)
}

// accArguments returns the text inside each acc(...) of a clause.
func accArguments(clause string) []string {
	var out []string
	for i := 0; ; {
		j := strings.Index(clause[i:], "acc(")
		if j < 0 {
			return out
		}
		start := i + j + len("acc")
		if k := i + j; k > 0 && isIdentByte(clause[k-1]) {
			i = start
			continue
		}
		end := matchParen(clause[start:])
		if end < 0 {
			return append(out, clause[start:])
		}
		out = append(out, clause[start:start+end+1])
		i = start + end + 1
	}
}
