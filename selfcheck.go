package main

// Structural checks over the emitted Viper, run after every file is
// written. Each catches a fault that costs the backend a whole file, and
// each has caught a real one: a call to nothing (a keyword-named local, a
// boxed parameter's lost rename, a method on an anonymous interface), a
// field nothing declares (a method value read as a field, a promoted field
// read off the struct that embeds it), and a wrong argument count (a local
// variadic call passing its arguments flat), and a parameter with no name.

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Viper keywords and built-ins, which are not calls to anything we declare.
var viperBuiltin = map[string]bool{}

func init() {
	for w := range viperKeywords {
		viperBuiltin[w] = true
	}
	for _, w := range strings.Fields(`range int bool ref distinct string`) {
		viperBuiltin[w] = true
	}
}

var (
	reComment = regexp.MustCompile(`(?m)//.*$`)
	reDecl    = regexp.MustCompile(`(?m)^\s*(?:unique\s+)?(?:method|function|predicate|adt)\s+([A-Za-z_$][\w$]*)`)
	reCtor    = regexp.MustCompile(`([A-Za-z_$][\w$]*_v_mk)\s*\(`)
	reCall    = regexp.MustCompile(`([A-Za-z_$][\w$]*)\s*\(`)
)

// undeclaredCalls names everything the file calls that it never declares.
// A call to nothing costs the backend the whole file, and the translator has
// produced them three ways: a keyword-named local, a boxed parameter's lost
// rename, and a method on an anonymous interface type.
func undeclaredCalls(vpr string) []string {
	src := stripViperComments(vpr)
	declared := map[string]bool{}
	for _, m := range reDecl.FindAllStringSubmatch(src, -1) {
		declared[m[1]] = true
	}
	for _, m := range reCtor.FindAllStringSubmatch(src, -1) {
		declared[m[1]] = true
	}
	seen := map[string]bool{}
	var out []string
	for _, m := range reCall.FindAllStringSubmatchIndex(src, -1) {
		// Not a selector: `x.f(` is a field, not a global name. Nor a bracket on
		// the next line: it opens a statement, `(c ? m[1] : null).f := 5`.
		if m[2] > 0 && (src[m[2]-1] == '.' || isWordByte(src[m[2]-1])) || strings.Contains(src[m[3]:m[1]], "\n") {
			continue
		}
		name := src[m[2]:m[3]]
		if declared[name] || viperBuiltin[name] || seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

func isWordByte(b byte) bool {
	return b == '_' || b == '$' || (b >= '0' && b <= '9') ||
		(b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

var (
	reField = regexp.MustCompile(`(?m)^\s*field\s+([\w$]+)\s*:`)
	reDtor  = regexp.MustCompile(`\w+_v_mk\(([^)]*)\)`)
	reNamed = regexp.MustCompile(`([\w$]+)\s*:`)
	reSel   = regexp.MustCompile(`\.([A-Za-z_][\w$]*)`)
)

// undeclaredFields names every field the file reads that it never declares.
// The scan sees every link of a chain, so `x.f.g` names g and not just f;
// `..` ranges and decimal points are not selectors.
func undeclaredFields(vpr string) []string {
	src := stripViperComments(vpr)
	declared := map[string]bool{}
	for _, m := range reField.FindAllStringSubmatch(src, -1) {
		declared[m[1]] = true
	}
	for _, m := range reDtor.FindAllStringSubmatch(src, -1) {
		for _, d := range reNamed.FindAllStringSubmatch(m[1], -1) {
			declared[d[1]] = true
		}
	}
	seen := map[string]bool{}
	var out []string
	for _, m := range reSel.FindAllStringSubmatchIndex(src, -1) {
		// Half of a `..` range or a decimal point is not a selector.
		if m[0] > 0 && src[m[0]-1] == '.' {
			continue
		}
		// A digit ends a token, not the word: res0.g is a selector, 1.5 is
		// not; only a word that starts with a digit is a number.
		if i := m[0] - 1; i >= 0 && src[i] >= '0' && src[i] <= '9' {
			for i >= 0 && isWordByte(src[i]) {
				i--
			}
			if src[i+1] >= '0' && src[i+1] <= '9' {
				continue
			}
		}
		name := src[m[2]:m[3]]
		if declared[name] || seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

var reSigStart = regexp.MustCompile(`(?:method|function|predicate)\s+([A-Za-z_$][\w$]*)\(`)

// closeParenOK returns the index just past the ')' matching the '(' at i-1,
// and whether a matching ')' was found before EOF.
func closeParenOK(src string, i int) (int, bool) {
	depth := 1
	for ; i < len(src) && depth > 0; i++ {
		switch src[i] {
		case '(':
			depth++
		case ')':
			depth--
		}
	}
	return i, depth == 0
}

// closeParen returns the index just past the ')' matching the '(' at open-1.
func closeParen(src string, i int) int {
	end, _ := closeParenOK(src, i)
	return end
}

// topLevelArgs counts comma-separated items, respecting nesting.
func topLevelArgs(s string) int {
	if strings.TrimSpace(s) == "" {
		return 0
	}
	depth, n := 0, 1
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		case ',':
			if depth == 0 {
				n++
			}
		}
	}
	return n
}

// arityMismatches names every call whose argument count is not the callee's.
// A variadic function translated from this file takes one slice, and calls
// to it passed their arguments flat -- four of them in p/moul/authz.
func arityMismatches(vpr string) []string {
	src := stripViperComments(vpr)
	want := map[string]int{}
	for _, m := range reSigStart.FindAllStringSubmatchIndex(src, -1) {
		end, ok := closeParenOK(src, m[1])
		if !ok || end <= m[1] {
			continue
		}
		want[src[m[2]:m[3]]] = topLevelArgs(src[m[1] : end-1])
	}
	var out []string
	for _, m := range reCall.FindAllStringSubmatchIndex(src, -1) {
		if m[2] > 0 && (src[m[2]-1] == '.' || isWordByte(src[m[2]-1])) {
			continue
		}
		name := src[m[2]:m[3]]
		n, known := want[name]
		if !known || viperBuiltin[name] {
			continue
		}
		end, ok := closeParenOK(src, m[1])
		if !ok || end <= m[1] {
			continue
		}
		if got := topLevelArgs(src[m[1] : end-1]); got != n {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

// selfCheck reports faults in the emitted Viper that cost the backend a
// whole file. They are translator bugs, not refusals: the function thought
// it had translated. Named INTERNAL so a run says plainly that the fault is
// ours and not the program's.
func selfCheck(vpr string) []string {
	var out []string
	if got := unbalancedParens(vpr); len(got) > 0 {
		out = append(out, "has unclosed parameter/call parentheses, which Viper cannot parse: "+strings.Join(got, ", "))
	}
	if got := undeclaredCalls(vpr); len(got) > 0 {
		out = append(out, "calls what the file never declares: "+strings.Join(got, ", "))
	}
	if got := methodCallsInExpr(vpr); len(got) > 0 {
		out = append(out, "calls a Viper method in a contract/expression (only functions/predicates allowed): "+strings.Join(got, ", "))
	}
	if got := nonPredicateAcc(vpr); len(got) > 0 {
		out = append(out, "uses acc(...) on a non-predicate: "+strings.Join(got, ", "))
	}
	if got := badLabelledOld(vpr); len(got) > 0 {
		out = append(out, "invalid labelled old[L]: "+strings.Join(got, ", "))
	}
	if got := oldInRequires(vpr); len(got) > 0 {
		out = append(out, "uses old(...) in a precondition, pure function, or predicate: "+strings.Join(got, ", "))
	}
	if got := resultInRequires(vpr); len(got) > 0 {
		out = append(out, "uses result/out-parameter in a precondition: "+strings.Join(got, ", "))
	}
	if got := badFoldUnfold(vpr); len(got) > 0 {
		out = append(out, "invalid fold/unfold target (must be a declared predicate application): "+strings.Join(got, ", "))
	}
	if got := clauseOrderErrors(vpr); len(got) > 0 {
		out = append(out, "requires clause appears after ensures (invalid Viper clause order): "+strings.Join(got, ", "))
	}
	if got := pureFuncPrecondCycle(vpr); len(got) > 0 {
		out = append(out, "pure function recurses via its precondition: "+strings.Join(got, ", "))
	}
	if got := impureFunctionEnsures(vpr); len(got) > 0 {
		out = append(out, "pure function ensures clause contains permission/acc(...) or impure body/predicate (must be pure Bool): "+strings.Join(got, ", "))
	}
	if got := impureOld(vpr); len(got) > 0 {
		out = append(out, "old(...) wraps permission or predicate assertion (must be pure): "+strings.Join(got, ", "))
	}
	if got := impureExists(vpr); len(got) > 0 {
		out = append(out, "exists quantifier contains permission or predicate assertion (must be pure Bool): "+strings.Join(got, ", "))
	}
	if got := unframedGlobalReadsInFunctions(vpr); len(got) > 0 {
		out = append(out, "pure function reads mutable package global without permission: "+strings.Join(got, ", "))
	}
	if got := badTriggerTernary(vpr); len(got) > 0 {
		out = append(out, "quantifier trigger contains a conditional (? :), which Viper rejects: "+strings.Join(got, ", "))
	}
	if got := badQuantifierTriggers(vpr); len(got) > 0 {
		out = append(out, "quantifier trigger is not valid in Viper: "+strings.Join(got, ", "))
	}
	if got := badResourceInOr(vpr); len(got) > 0 {
		out = append(out, "permission or predicate assertion inside || (Viper requires pure Bool): "+strings.Join(got, ", "))
	}
	if got := undeclaredFields(vpr); len(got) > 0 {
		out = append(out, "reads fields the file never declares: "+strings.Join(got, ", "))
	}
	if got := badAssignTargets(vpr); len(got) > 0 {
		out = append(out, "assigns to a non-location (indexed expression or ADT destructor), which Viper cannot parse: "+strings.Join(got, ", "))
	}
	if got := badStmtPrefixes(vpr); len(got) > 0 {
		out = append(out, "contains an invalid ghost statement prefix in method body: "+strings.Join(got, ", "))
	}
	if got := arityMismatches(vpr); len(got) > 0 {
		out = append(out, "calls with the wrong number of arguments: "+strings.Join(got, ", "))
	}
	if got := resultArity(vpr); len(got) > 0 {
		out = append(out, "binds the wrong number of results: "+strings.Join(got, ", "))
	}
	if got := duplicateIdentifiers(vpr); len(got) > 0 {
		out = append(out, "names Viper would see declared twice, which costs the whole file: "+strings.Join(got, ", "))
	}
	if got := undeclaredResults(vpr); len(got) > 0 {
		out = append(out, "contracts naming a result that is not declared: "+strings.Join(got, ", "))
	}
	if got := strayTemporaries(vpr); len(got) > 0 {
		out = append(out, "temporaries used in a body that does not declare them: "+strings.Join(got, ", "))
	}
	if got := nonLocalBindings(vpr); len(got) > 0 {
		out = append(out, "call results bound to something Viper cannot assign: "+strings.Join(got, ", "))
	}
	if got := untypedDecls(vpr); len(got) > 0 {
		out = append(out, "declares a variable with no type, which Viper cannot parse: "+strings.Join(got, ", "))
	}
	if got := undeclaredLocals(vpr); len(got) > 0 {
		out = append(out, "names used in a body that nothing there declares: "+strings.Join(got, ", "))
	}
	if got := unnamedParams(vpr); len(got) > 0 {
		out = append(out, "declares a parameter with no name, which Viper cannot parse: "+strings.Join(got, ", "))
	}
	if got := keywordDecls(vpr); len(got) > 0 {
		out = append(out, "declares a name that is a Viper keyword, which Viper cannot parse: "+strings.Join(got, ", "))
	}
	return out
}

// unbalancedParens reports any method/function/predicate header whose '(' is
// never closed (or only closes after the next declaration starts).
func unbalancedParens(vpr string) []string {
	src := stripViperComments(vpr)
	sigs := reSigStart.FindAllStringSubmatchIndex(src, -1)
	seen := map[string]bool{}
	var out []string
	for i, m := range sigs {
		limit := len(src)
		if i+1 < len(sigs) {
			limit = sigs[i+1][0]
		}
		end, ok := closeParenOK(src, m[1])
		name := src[m[2]:m[3]]
		if (!ok || end > limit) && !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

var (
	reMethodOnly  = regexp.MustCompile(`(?m)^\s*method\s+([A-Za-z_$][\w$]*)\(`)
	reFuncOnly    = regexp.MustCompile(`(?m)^\s*(?:unique\s+)?function\s+([A-Za-z_$][\w$]*)\(`)
	rePredOnly    = regexp.MustCompile(`(?m)^\s*predicate\s+([A-Za-z_$][\w$]*)\(`)
	reAccCall     = regexp.MustCompile(`\bacc\(\s*([A-Za-z_$][\w$]*)\s*\(`)
	reOldLabelUse = regexp.MustCompile(`\bold\[\s*([A-Za-z_$][\w$]*)\s*\]`)
	reOldCallUse  = regexp.MustCompile(`\bold\s*\(`)
)

// methodCallsInExpr catches calls to Viper `method` declarations inside
// contracts (`requires`/`ensures`/`invariant`) or inside `function`/`predicate`
// bodies, where Viper only allows `function` or `predicate` calls.
func methodCallsInExpr(vpr string) []string {
	src := stripViperComments(vpr)
	methods := map[string]bool{}
	for _, m := range reMethodOnly.FindAllStringSubmatch(src, -1) {
		methods[m[1]] = true
	}
	if len(methods) == 0 {
		return nil
	}
	seen := map[string]bool{}
	var out []string
	scan := func(where, text string) {
		for _, m := range reCall.FindAllStringSubmatchIndex(text, -1) {
			if m[2] > 0 && (text[m[2]-1] == '.' || isWordByte(text[m[2]-1])) {
				continue
			}
			callee := text[m[2]:m[3]]
			if methods[callee] && !seen[where+":"+callee] {
				seen[where+":"+callee] = true
				out = append(out, where+" calls method "+callee)
			}
		}
	}
	heads := reBodyHead.FindAllStringSubmatchIndex(src, -1)
	for i, m := range heads {
		kind := src[m[2]:m[3]]
		decl := src[m[4]:m[5]]
		end := len(src)
		if i+1 < len(heads) {
			end = heads[i+1][0]
		}
		chunk := src[m[0]:end]
		if kind == "function" || kind == "predicate" {
			// Skip signature head up to closing ')'.
			if open := strings.IndexByte(chunk, '('); open >= 0 {
				if closeAt, ok := closeParenOK(chunk, open+1); ok && closeAt < len(chunk) {
					scan(decl, chunk[closeAt:])
				}
			}
			continue
		}
		if kind == "method" {
			for _, line := range reContract.FindAllString(chunk, -1) {
				scan(decl, line)
			}
		}
	}
	sort.Strings(out)
	return out
}

// nonPredicateAcc catches `acc(Name(...))` where Name is a Viper function or
// method rather than a predicate (ignoring field reads like
// `acc(aloc(a, k).elem_Int)` or `acc(globals().glob_x)` where a `.` follows).
func nonPredicateAcc(vpr string) []string {
	src := stripViperComments(vpr)
	nonPred := map[string]bool{}
	for _, m := range reMethodOnly.FindAllStringSubmatch(src, -1) {
		nonPred[m[1]] = true
	}
	for _, m := range reFuncOnly.FindAllStringSubmatch(src, -1) {
		nonPred[m[1]] = true
	}
	seen := map[string]bool{}
	var out []string
	for _, m := range reAccCall.FindAllStringSubmatchIndex(src, -1) {
		name := src[m[2]:m[3]]
		if !nonPred[name] || seen[name] {
			continue
		}
		// m[1] is right after the '(' of Name(. Skip if followed by '.' (field access)
		// or '[' (sequence element projection such as `acc(viewRef(s)[k].Field)`).
		end, ok := closeParenOK(src, m[1])
		if ok {
			p := end
			for p < len(src) && (src[p] == ' ' || src[p] == '\t') {
				p++
			}
			if p < len(src) && (src[p] == '.' || src[p] == '[') {
				continue
			}
		}
		seen[name] = true
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// badLabelledOld catches `old[L]` used in a contract (`requires`/`ensures`)
// or referencing a label `L` not declared inside the same method.
func badLabelledOld(vpr string) []string {
	src := stripViperComments(vpr)
	heads := reBodyHead.FindAllStringSubmatchIndex(src, -1)
	seen := map[string]bool{}
	var out []string
	for i, m := range heads {
		kind := src[m[2]:m[3]]
		if kind != "method" && kind != "function" && kind != "predicate" {
			continue
		}
		decl := src[m[4]:m[5]]
		end := len(src)
		if i+1 < len(heads) {
			end = heads[i+1][0]
		}
		chunk := src[m[0]:end]
		brace := strings.IndexByte(chunk, '{')
		headPart := chunk
		bodyPart := ""
		if brace >= 0 {
			headPart = chunk[:brace]
			bodyPart = chunk[brace:]
		}
		// Labelled old[L] is forbidden in method/function contracts (requires/ensures).
		for _, om := range reOldLabelUse.FindAllStringSubmatch(headPart, -1) {
			msg := decl + " uses old[" + om[1] + "] in contract"
			if !seen[msg] {
				seen[msg] = true
				out = append(out, msg)
			}
		}
		if bodyPart != "" {
			labels := map[string]bool{}
			for _, lm := range reLabelDecl.FindAllStringSubmatch(bodyPart, -1) {
				labels[lm[1]] = true
			}
			for _, om := range reOldLabelUse.FindAllStringSubmatch(bodyPart, -1) {
				if !labels[om[1]] {
					msg := decl + " uses undeclared label " + om[1]
					if !seen[msg] {
						seen[msg] = true
						out = append(out, msg)
					}
				}
			}
		}
	}
	sort.Strings(out)
	return out
}

// oldInRequires catches `old(...)` in any `method` `requires` clause or
// anywhere inside a Viper `function` or `predicate` declaration.
func oldInRequires(vpr string) []string {
	src := stripViperComments(vpr)
	heads := reBodyHead.FindAllStringSubmatchIndex(src, -1)
	seen := map[string]bool{}
	var out []string
	for i, m := range heads {
		kind := src[m[2]:m[3]]
		decl := src[m[4]:m[5]]
		end := len(src)
		if i+1 < len(heads) {
			end = heads[i+1][0]
		}
		chunk := src[m[0]:end]
		if kind == "function" || kind == "predicate" {
			if reOldCallUse.MatchString(chunk) && !seen[decl] {
				seen[decl] = true
				out = append(out, decl)
			}
			continue
		}
		if kind != "method" {
			continue
		}
		headPart, _, _ := splitViperDeclBody(chunk)
		inReq := false
		for _, line := range strings.Split(headPart, "\n") {
			tr := strings.TrimSpace(line)
			switch {
			case clauseStarts(tr, "requires"):
				inReq = true
			case clauseStarts(tr, "ensures"), clauseStarts(tr, "decreases"):
				inReq = false
			}
			if inReq && reOldCallUse.MatchString(tr) && !seen[decl] {
				seen[decl] = true
				out = append(out, decl)
			}
		}
	}
	sort.Strings(out)
	return out
}

// resultInRequires catches `result` in a Viper `function`'s `requires` clauses
// and return parameter names in a Viper `method`'s `requires` clauses.
func resultInRequires(vpr string) []string {
	src := stripViperComments(vpr)
	heads := reBodyHead.FindAllStringSubmatchIndex(src, -1)
	seen := map[string]bool{}
	var out []string
	for i, m := range heads {
		kind := src[m[2]:m[3]]
		if kind != "method" && kind != "function" {
			continue
		}
		decl := src[m[4]:m[5]]
		end := len(src)
		if i+1 < len(heads) {
			end = heads[i+1][0]
		}
		chunk := src[m[0]:end]
		headPart, _, _ := splitViperDeclBody(chunk)
		forbidden := map[string]bool{}
		if kind == "function" {
			forbidden["result"] = true
		} else if sm := reSigParams.FindStringSubmatch(headPart); sm != nil && sm[3] != "" {
			for _, p := range reParamName.FindAllStringSubmatch(sm[3], -1) {
				forbidden[p[1]] = true
			}
		}
		if len(forbidden) == 0 {
			continue
		}
		var reqBuf strings.Builder
		inReq := false
		for _, line := range strings.Split(headPart, "\n") {
			tr := strings.TrimSpace(line)
			switch {
			case clauseStarts(tr, "requires"):
				inReq = true
			case clauseStarts(tr, "ensures"), clauseStarts(tr, "decreases"):
				inReq = false
			}
			if inReq {
				reqBuf.WriteString(tr)
				reqBuf.WriteByte(' ')
			}
		}
		reqText := reqBuf.String()
		if reqText == "" {
			continue
		}
		// Skip names shadowed by quantifier/let binders in the requires text.
		shadowed := map[string]bool{}
		for _, qm := range reQuantBinder.FindAllStringSubmatch(reqText, -1) {
			for _, part := range splitViperList(qm[1]) {
				if bn, _, ok := strings.Cut(part, ":"); ok {
					shadowed[strings.TrimSpace(bn)] = true
				}
			}
		}
		for _, lm := range reLetBinder.FindAllStringSubmatch(reqText, -1) {
			shadowed[strings.TrimSpace(lm[1])] = true
		}
		checkSet := map[string]bool{}
		for name := range forbidden {
			if !shadowed[name] {
				checkSet[name] = true
			}
		}
		if len(checkSet) > 0 && exprMentionsAny(reqText, checkSet) && !seen[decl] {
			seen[decl] = true
			out = append(out, decl)
		}
	}
	sort.Strings(out)
	return out
}

// badFoldUnfold catches `fold <x>` or `unfold <x>` statements in method bodies
// whose target is not a declared predicate application (`P(...)` or `acc(P(...)[, p])`).
func badFoldUnfold(vpr string) []string {
	src := stripViperComments(vpr)
	preds := map[string]bool{}
	for _, m := range rePredOnly.FindAllStringSubmatch(src, -1) {
		preds[m[1]] = true
	}
	heads := reBodyHead.FindAllStringSubmatchIndex(src, -1)
	seen := map[string]bool{}
	var out []string
	for i, m := range heads {
		if src[m[2]:m[3]] != "method" {
			continue
		}
		decl := src[m[4]:m[5]]
		end := len(src)
		if i+1 < len(heads) {
			end = heads[i+1][0]
		}
		_, bodyPart, hasBody := splitViperDeclBody(src[m[0]:end])
		if !hasBody {
			continue
		}
		for _, line := range strings.Split(bodyPart, "\n") {
			tr := strings.TrimSpace(line)
			var target string
			if rest, ok := cutSpecKW(tr, "fold"); ok {
				target = rest
			} else if rest, ok := cutSpecKW(tr, "unfold"); ok {
				target = rest
			} else {
				continue
			}
			c := stripOuterViperParens(target)
			if strings.HasPrefix(c, "acc(") && parenClose(c, 3) == len(c)-1 {
				parts := splitClauseAt(strings.TrimSpace(c[4:len(c)-1]), ",")
				if len(parts) >= 1 && len(parts) <= 2 {
					c = strings.TrimSpace(parts[0])
				} else {
					c = ""
				}
			}
			cm := callHeadRe.FindStringSubmatch(c)
			valid := cm != nil && parenClose(c, len(cm[0])-1) == len(c)-1 && preds[cm[1]]
			if !valid {
				msg := decl + ": " + tr
				if !seen[msg] {
					seen[msg] = true
					out = append(out, msg)
				}
			}
		}
	}
	sort.Strings(out)
	return out
}

// clauseOrderErrors catches Viper contracts where a `requires` clause appears
// after an `ensures` clause (which Viper's parser rejects).
func clauseOrderErrors(vpr string) []string {
	src := stripViperComments(vpr)
	heads := reBodyHead.FindAllStringSubmatchIndex(src, -1)
	seen := map[string]bool{}
	var out []string
	for i, m := range heads {
		kind := src[m[2]:m[3]]
		if kind != "method" && kind != "function" {
			continue
		}
		decl := src[m[4]:m[5]]
		end := len(src)
		if i+1 < len(heads) {
			end = heads[i+1][0]
		}
		headPart, _, _ := splitViperDeclBody(src[m[0]:end])
		sawEnsures := false
		for _, line := range strings.Split(headPart, "\n") {
			tr := strings.TrimSpace(line)
			if clauseStarts(tr, "ensures") {
				sawEnsures = true
			} else if sawEnsures && clauseStarts(tr, "requires") && !seen[decl] {
				seen[decl] = true
				out = append(out, decl)
			}
		}
	}
	sort.Strings(out)
	return out
}

// pureFuncPrecondCycle catches Viper `function` declarations that recurse
// (directly or mutually) through their own `requires` precondition, which
// Silicon always rejects with a consistency error.
func pureFuncPrecondCycle(vpr string) []string {
	src := stripViperComments(vpr)
	heads := reBodyHead.FindAllStringSubmatchIndex(src, -1)
	funcs := map[string]bool{}
	reqCalls := map[string][]string{}
	allCalls := map[string][]string{}
	for i, m := range heads {
		if src[m[2]:m[3]] != "function" {
			continue
		}
		name := src[m[4]:m[5]]
		funcs[name] = true
		end := len(src)
		if i+1 < len(heads) {
			end = heads[i+1][0]
		}
		chunk := src[m[0]:end]
		headPart, bodyPart, _ := splitViperDeclBody(chunk)
		open := strings.IndexByte(headPart, '(')
		clausePart := ""
		if open >= 0 {
			if cl, ok := closeParenOK(headPart, open+1); ok && cl < len(headPart) {
				clausePart = headPart[cl:]
			}
		}
		inReq := false
		for _, line := range strings.Split(clausePart, "\n") {
			tr := strings.TrimSpace(line)
			switch {
			case clauseStarts(tr, "requires"):
				inReq = true
			case clauseStarts(tr, "ensures"), clauseStarts(tr, "decreases"):
				inReq = false
			}
			if inReq {
				for _, cm := range reCall.FindAllStringSubmatch(tr, -1) {
					reqCalls[name] = append(reqCalls[name], cm[1])
				}
			}
		}
		for _, cm := range reCall.FindAllStringSubmatch(clausePart+"\n"+bodyPart, -1) {
			allCalls[name] = append(allCalls[name], cm[1])
		}
	}
	var out []string
	for fn := range funcs {
		// BFS starting from fn's precondition calls to see if fn is reachable.
		visited := map[string]bool{}
		queue := append([]string(nil), reqCalls[fn]...)
		for len(queue) > 0 {
			cur := queue[0]
			queue = queue[1:]
			if !funcs[cur] {
				continue
			}
			if cur == fn {
				out = append(out, fn)
				break
			}
			if visited[cur] {
				continue
			}
			visited[cur] = true
			queue = append(queue, allCalls[cur]...)
		}
	}
	sort.Strings(out)
	return out
}

var (
	reKwDecl    = regexp.MustCompile(`(?m)^\s*(?:unique\s+)?(?:method|function|predicate|adt|domain|field|axiom|label)\s+([A-Za-z_$][\w$]*)`)
	reKwLocal   = regexp.MustCompile(`(?m)^\s*var\s+([A-Za-z_$][\w$]*)\s*:`)
	reKwReturns = regexp.MustCompile(`returns\s*\(`)
	reKwParam   = regexp.MustCompile(`^\s*([A-Za-z_$][\w$]*)\s*:`)
)

// keywordDecls names every declaration -- method, function, predicate, adt,
// domain, field, axiom, label, parameter, result or local -- that is a Viper
// keyword: ident mangles each, so one that is not skipped it.
func keywordDecls(vpr string) []string {
	src := stripViperComments(vpr)
	seen := map[string]bool{}
	var out []string
	add := func(name string) {
		if viperKeywords[name] && !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	for _, re := range []*regexp.Regexp{reKwDecl, reKwLocal} {
		for _, m := range re.FindAllStringSubmatch(src, -1) {
			add(m[1])
		}
	}
	var opens []int
	for _, m := range reSigStart.FindAllStringIndex(src, -1) {
		opens = append(opens, m[1])
	}
	for _, m := range reKwReturns.FindAllStringIndex(src, -1) {
		opens = append(opens, m[1])
	}
	for _, open := range opens {
		end, ok := closeParenOK(src, open)
		if !ok || end <= open {
			continue
		}
		for _, p := range splitTopLevel(src[open : end-1]) {
			if m := reKwParam.FindStringSubmatch(p); m != nil {
				add(m[1])
			}
		}
	}
	sort.Strings(out)
	return out
}

var reNamedParam = regexp.MustCompile(`^\s*[A-Za-z_$][\w$]*\s*:`)

// unnamedParams names every method, function or predicate with a parameter
// that has no name: a lifted `func(address) bool` emitted `lit4(f: Ref, : Ref)`.
func unnamedParams(vpr string) []string {
	src := stripViperComments(vpr)
	seen := map[string]bool{}
	var out []string
	for _, m := range reSigStart.FindAllStringSubmatchIndex(src, -1) {
		name := src[m[2]:m[3]]
		end, ok := closeParenOK(src, m[1])
		if !ok || end <= m[1] {
			continue
		}
		params := src[m[1] : end-1]
		if strings.TrimSpace(params) == "" || seen[name] {
			continue
		}
		for _, p := range splitTopLevel(params) {
			if !reNamedParam.MatchString(p) {
				seen[name] = true
				out = append(out, name)
				break
			}
		}
	}
	sort.Strings(out)
	return out
}

var reBind = regexp.MustCompile(`(?m)^\s*([A-Za-z_$][\w$, ]*?)\s*:=\s*([A-Za-z_$][\w$]*)\(`)

// resultArity is what a method binds when it is called: `a, b := f(x)` has
// to match f's own `returns`. The argument side of this caught four wrong
// calls in p/moul/authz; the result side is the same question asked of the
// other end.
func resultArity(vpr string) []string {
	src := stripViperComments(vpr)
	want := map[string]int{}
	for _, m := range reSigStart.FindAllStringSubmatchIndex(src, -1) {
		end, ok := closeParenOK(src, m[1])
		if !ok || end > len(src) {
			continue
		}
		rest := src[end:]
		if nl := strings.IndexByte(rest, '\n'); nl >= 0 {
			rest = rest[:nl]
		}
		r := strings.Index(rest, "returns")
		if r < 0 || strings.TrimSpace(rest[:r]) != "" {
			continue // no results, or something else on the line
		}
		open := end + r + len("returns")
		for open < len(src) && (src[open] == ' ' || src[open] == '\t') {
			open++
		}
		if open >= len(src) || src[open] != '(' {
			continue
		}
		rend, rok := closeParenOK(src, open+1)
		if !rok || rend <= open+1 {
			continue
		}
		want[src[m[2]:m[3]]] = topLevelArgs(src[open+1 : rend-1])
	}
	seen := map[string]bool{}
	var out []string
	for _, m := range reBind.FindAllStringSubmatch(src, -1) {
		n, known := want[m[2]]
		if !known || n == 0 || seen[m[2]] {
			continue
		}
		if topLevelArgs(m[1]) != n {
			seen[m[2]] = true
			out = append(out, m[2])
		}
	}
	sort.Strings(out)
	return out
}

var (
	reHead   = regexp.MustCompile(`(?m)^(method|function)\s+([A-Za-z_$][\w$]*)\(`)
	reResult = regexp.MustCompile(`\bres\d+\b`)
)

// undeclaredResults names every declaration whose contract mentions a
// result it does not have. A `// @ pure` function kept the `res0` the rest
// of the tool teaches, while Viper calls a function's result `result`, and
// the backend threw away every file that held one.
func undeclaredResults(vpr string) []string {
	src := stripViperComments(vpr)
	heads := reHead.FindAllStringSubmatchIndex(src, -1)
	var out []string
	for i, m := range heads {
		end := len(src)
		if i+1 < len(heads) {
			end = heads[i+1][0]
		}
		// The contract is between the signature's ')' and the body's '{'.
		from, ok := closeParenOK(src, m[1])
		if !ok || from > end {
			continue
		}
		decl := src[m[4]:m[5]]
		kind := src[m[2]:m[3]]
		body := strings.IndexByte(src[from:end], '{')
		if body < 0 {
			body = end - from
		}
		head, contract := src[from:from+body], src[from:from+body]
		if r := strings.Index(head, "returns"); kind == "method" && r >= 0 {
			open := from + r + len("returns")
			for open < len(src) && (src[open] == ' ' || src[open] == '\t') {
				open++
			}
			if open < len(src) && src[open] == '(' {
				shut, sok := closeParenOK(src, open+1)
				if !sok || shut > from+body {
					continue
				}
				contract = src[shut : from+body]
				head = src[open:shut]
			}
		} else {
			head = ""
		}
		declared := map[string]bool{}
		for _, r := range reResult.FindAllString(head, -1) {
			declared[r] = true
		}
		for _, r := range reResult.FindAllString(contract, -1) {
			if !declared[r] {
				out = append(out, decl+" names "+r)
				break
			}
		}
	}
	sort.Strings(out)
	return out
}

var (
	reSigParams = regexp.MustCompile(`(?m)^(?:unique\s+)?(?:method|function|predicate)\s+([\w$]+)\(([^)]*)\)(?:\s*returns\s*\(([^)]*)\))?`)
	reParamName = regexp.MustCompile(`([\w$]+)\s*:`)
	reTopLevel     = regexp.MustCompile(`(?m)^\s*(?:unique\s+)?(?:method|function|predicate|adt|domain|field|axiom)\s+([\w$]+)`)
	reCheckAdtCtor = regexp.MustCompile(`(?m)^\s+([\w$]+_v_mk)\s*\(`)
	reLocalVar     = regexp.MustCompile(`(?m)^\s+var ([\w$]+):`)
	reLabelDecl = regexp.MustCompile(`(?m)^\s+label\s+([\w$]+)\b`)
)

// duplicateIdentifiers names everything Viper would see as declared
// twice. It has one namespace per file, so a ghost `pure func
// callerOf` collides with a package function of that name AND with a
// body's own `callerOf := ...`, and either duplicate is a parse error
// that costs the whole file -- it cost ownable all three of its proofs
// once and testdata/agree.gno all of its the next hour. The ghost
// language lets an author name anything, so this cannot be prevented,
// only caught before Docker is involved.
//
// Two methods may each have a local of one name; a local only clashes
// with a top-level declaration.
func duplicateIdentifiers(vpr string) []string {
	src := stripViperComments(vpr)
	top := map[string]int{}
	for _, m := range reTopLevel.FindAllStringSubmatch(src, -1) {
		top[m[1]]++
	}
	for _, m := range reCheckAdtCtor.FindAllStringSubmatch(src, -1) {
		top[m[1]]++
	}
	seen := map[string]bool{}
	var out []string
	for name, n := range top {
		if n > 1 {
			seen[name] = true
			out = append(out, name+" (declared "+strconv.Itoa(n)+" times)")
		}
	}
	for _, m := range reLocalVar.FindAllStringSubmatch(src, -1) {
		if top[m[1]] > 0 && !seen[m[1]] {
			seen[m[1]] = true
			out = append(out, m[1]+" (a local and a declaration)")
		}
	}
	// A parameter or result counts too (both against top-level declarations
	// and against duplicate parameter names in the same signature).
	for _, m := range reSigParams.FindAllStringSubmatch(src, -1) {
		inSig := map[string]bool{}
		for _, part := range []string{m[2], m[3]} {
			for _, p := range reParamName.FindAllStringSubmatch(part, -1) {
				if inSig[p[1]] && !seen[m[1]+":"+p[1]] {
					seen[m[1]+":"+p[1]] = true
					out = append(out, p[1]+" (duplicate parameter in "+m[1]+")")
				}
				inSig[p[1]] = true
				if top[p[1]] > 0 && !seen[p[1]] {
					seen[p[1]] = true
					out = append(out, p[1]+" (a parameter and a declaration)")
				}
			}
		}
	}
	// Labels live in the same namespace as declarations, parameters, locals,
	// and other labels of the same method.
	heads := reHead.FindAllStringSubmatchIndex(src, -1)
	for i, hm := range heads {
		end := len(src)
		if i+1 < len(heads) {
			end = heads[i+1][0]
		}
		chunk := src[hm[0]:end]
		mname := src[hm[4]:hm[5]]
		scope := map[string]bool{}
		paramScope := map[string]bool{}
		if sm := reSigParams.FindStringSubmatch(chunk); sm != nil {
			for _, part := range []string{sm[2], sm[3]} {
				for _, p := range reParamName.FindAllStringSubmatch(part, -1) {
					if paramScope[p[1]] && !seen["pp:"+mname+":"+p[1]] {
						seen["pp:"+mname+":"+p[1]] = true
						out = append(out, p[1]+" (duplicate parameter/result in "+mname+")")
					}
					scope[p[1]] = true
					paramScope[p[1]] = true
				}
			}
		}
		localScope := map[string]bool{}
		for _, lv := range reLocalVar.FindAllStringSubmatch(chunk, -1) {
			if paramScope[lv[1]] && !seen["pl:"+mname+":"+lv[1]] {
				seen["pl:"+mname+":"+lv[1]] = true
				out = append(out, lv[1]+" (a local and a parameter in "+mname+")")
			}
			if localScope[lv[1]] && !seen["ll:"+mname+":"+lv[1]] {
				seen["ll:"+mname+":"+lv[1]] = true
				out = append(out, lv[1]+" (duplicate local in "+mname+")")
			}
			localScope[lv[1]] = true
			scope[lv[1]] = true
		}
		lblSeen := map[string]bool{}
		for _, lm := range reLabelDecl.FindAllStringSubmatch(chunk, -1) {
			lbl := lm[1]
			if lblSeen[lbl] && !seen["lbl:"+mname+":"+lbl] {
				seen["lbl:"+mname+":"+lbl] = true
				out = append(out, lbl+" (duplicate label in "+mname+")")
			}
			lblSeen[lbl] = true
			if top[lbl] > 0 && !seen["lbltop:"+lbl] {
				seen["lbltop:"+lbl] = true
				out = append(out, lbl+" (a label and a declaration)")
			}
			if scope[lbl] && !seen["lblscope:"+mname+":"+lbl] {
				seen["lblscope:"+mname+":"+lbl] = true
				out = append(out, lbl+" (a label and a parameter/local in "+mname+")")
			}
		}
	}
	sort.Strings(out)
	return out
}

var reTmp = regexp.MustCompile(`\btmp\d+(?:\$|\b)`)

// strayTemporaries names a temporary used in a body that nothing in that
// body declares. Temporaries are ours, generated with a shape no author
// writes, so unlike a general scope check this cannot mistake a user's
// name for a fault -- and it is the whole class the other checks missed:
// per-call state draining into the wrong body emitted `unfold
// ClosureEnv(tmp15)` inside a lifted literal, undeclared there, and the
// backend threw the file away.
func strayTemporaries(vpr string) []string {
	src := stripViperComments(vpr)
	heads := reHead.FindAllStringSubmatchIndex(src, -1)
	var out []string
	for i, m := range heads {
		end := len(src)
		if i+1 < len(heads) {
			end = heads[i+1][0]
		}
		body := src[m[0]:end]
		declared := map[string]bool{}
		for _, d := range reLocalVar.FindAllStringSubmatch(body, -1) {
			declared[d[1]] = true
		}
		seen := map[string]bool{}
		for _, u := range reTmp.FindAllString(body, -1) {
			if !declared[u] && !seen[u] {
				seen[u] = true
				out = append(out, src[m[4]:m[5]]+" uses "+u)
			}
		}
	}
	sort.Strings(out)
	return out
}

var reMultiBind = regexp.MustCompile(`(?m)^\s*([^\n:=]+?)\s*:=\s*([A-Za-z_$][\w$]*)\(`)
var reBareName = regexp.MustCompile(`^[A-Za-z_$][\w$]*$`)

// nonLocalBindings names a call whose results are bound to something that
// is not a local variable. Viper's method call takes local targets only, so
// `node.Node_leftNode, updated := Node_Set_g(...)` costs the whole file --
// and it sat in avl, this project's own flagship example, and in
// p/jeronimoalbi/pager. The result is caught in a local and the field
// written after.
func nonLocalBindings(vpr string) []string {
	src := stripViperComments(vpr)
	var out []string
	for _, m := range reMultiBind.FindAllStringSubmatch(src, -1) {
		// Only a comma at depth zero separates targets: `aloc(a, i).f` is
		// one target, and splitting it in two reported a fault in slices
		// that was not there.
		parts := splitTopLevel(m[1])
		if len(parts) < 2 {
			continue
		}
		for _, p := range parts {
			if !reBareName.MatchString(strings.TrimSpace(p)) {
				out = append(out, strings.TrimSpace(p)+" := "+m[2]+"(...)")
				break
			}
		}
	}
	sort.Strings(out)
	return out
}

// splitTopLevel cuts a target list at the commas that separate it, leaving
// those inside a call or an index alone.
func splitTopLevel(s string) []string {
	var out []string
	depth, last := 0, 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(', '[':
			depth++
		case ')', ']':
			depth--
		case ',':
			if depth == 0 {
				out = append(out, s[last:i])
				last = i + 1
			}
		}
	}
	return append(out, s[last:])
}

var (
	reBodyHead     = regexp.MustCompile(`(?m)^\s*(?:unique\s+)?(method|function|predicate|adt|domain|field)\s+([A-Za-z_$][\w$]*)`)
	reLocalVarDecl = regexp.MustCompile(`(?m)^\s*var\s+([A-Za-z_$][\w$]*)\s*:`)
	reParamDecl = regexp.MustCompile(`\b([A-Za-z_$][\w$]*)\s*:\s*[A-Za-z]`)
	reBaseUse   = regexp.MustCompile(`(?:^|[^\w.$])([A-Za-z_$][\w$]*)\.[A-Za-z_$]`)
	reTarget    = regexp.MustCompile(`(?m)^\s*([A-Za-z_$][\w$]*(?:\s*,\s*[A-Za-z_$][\w$]*)*)\s*:=`)
)

// viperBoundScope records a quantifier (`forall`/`exists`) or `let` binding
// valid strictly within [start, end) byte offsets of a Viper expression/chunk.
type viperBoundScope struct {
	start, end int
	names      map[string]bool
}

// findViperScopedBinders scans text left-to-right and returns the exact byte
// spans where quantifier (`forall`/`exists`) and `let x ==` binders are in
// scope (each bounded by its enclosing parenthesis depth, or end of line/text
// when at top level).
func findViperScopedBinders(text string) []viperBoundScope {
	isWord := func(b byte) bool {
		return b == '_' || b == '$' || (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9')
	}
	type openScope struct {
		depth int
		idx   int
	}
	var scopes []viperBoundScope
	var stack []openScope
	depth := 0
	for i := 0; i < len(text); {
		c := text[i]
		if c == '(' {
			depth++
			i++
			continue
		}
		if c == ')' {
			if depth > 0 {
				depth--
			}
			for len(stack) > 0 && stack[len(stack)-1].depth > depth {
				top := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				scopes[top.idx].end = i
			}
			i++
			continue
		}
		if c == '\n' && depth == 0 {
			// A top-level (unparenthesized) quantifier spans indented
			// continuation lines (e.g. `requires forall k: Ref :: ...\n  acc(k.F)`),
			// and ends at the next clause/statement/brace or blank line.
			next := text[i+1:]
			if nl := strings.IndexByte(next, '\n'); nl >= 0 {
				next = next[:nl]
			}
			tr := strings.TrimSpace(next)
			endsTop := tr == "" || tr == "{" || tr == "}"
			if !endsTop {
				for _, kw := range []string{"requires ", "ensures ", "invariant ", "decreases", "var ", "assert ", "assume ", "inhale ", "exhale ", "fold ", "unfold ", "label ", "if ", "while ", "method ", "function ", "predicate "} {
					if strings.HasPrefix(tr, kw) {
						endsTop = true
						break
					}
				}
			}
			if endsTop {
				for len(stack) > 0 && stack[len(stack)-1].depth == 0 {
					top := stack[len(stack)-1]
					stack = stack[:len(stack)-1]
					scopes[top.idx].end = i
				}
			}
			i++
			continue
		}
		if (c == 'f' || c == 'e' || c == 'l') && (i == 0 || !isWord(text[i-1])) {
			for _, kw := range []string{"forall", "exists"} {
				if strings.HasPrefix(text[i:], kw) && (i+len(kw) == len(text) || !isWord(text[i+len(kw)])) {
					colon := strings.Index(text[i+len(kw):], "::")
					if colon >= 0 {
						hdr := text[i+len(kw) : i+len(kw)+colon]
						names := map[string]bool{}
						for _, bm := range reParamDecl.FindAllStringSubmatch(hdr, -1) {
							names[bm[1]] = true
						}
						if len(names) > 0 {
							idx := len(scopes)
							scopes = append(scopes, viperBoundScope{start: i, end: len(text), names: names})
							stack = append(stack, openScope{depth: depth, idx: idx})
						}
						i = i + len(kw) + colon + 2
						goto nextChar
					}
				}
			}
			if strings.HasPrefix(text[i:], "let") && (i+3 == len(text) || !isWord(text[i+3])) {
				rest := text[i+3:]
				if eq := strings.Index(rest, "=="); eq >= 0 {
					vname := strings.TrimSpace(rest[:eq])
					if vname != "" && !strings.ContainsAny(vname, " \t\n()[]{}") {
						idx := len(scopes)
						scopes = append(scopes, viperBoundScope{start: i, end: len(text), names: map[string]bool{vname: true}})
						stack = append(stack, openScope{depth: depth, idx: idx})
					}
					i = i + 3 + eq + 2
					goto nextChar
				}
			}
		}
		i++
	nextChar:
	}
	return scopes
}

func isScopedBoundAt(scopes []viperBoundScope, name string, pos int) bool {
	for _, sc := range scopes {
		if pos >= sc.start && pos < sc.end && sc.names[name] {
			return true
		}
	}
	return false
}

// undeclaredLocals names an identifier a method or function body reads a
// field of, or assigns, that neither its signature nor a binder in scope
// declares: an addressed local's cell written before anything allocated it,
// or a quantifier variable leaked outside its quantifier body.
func undeclaredLocals(vpr string) []string {
	src := stripViperComments(vpr)
	heads := reBodyHead.FindAllStringSubmatchIndex(src, -1)
	global := map[string]bool{}
	for _, m := range reAnyDecl.FindAllStringSubmatch(src, -1) {
		global[m[1]] = true
	}
	var out []string
	for i, m := range heads {
		kind := src[m[2]:m[3]]
		if kind != "method" && kind != "function" && kind != "predicate" {
			continue
		}
		end := len(src)
		if i+1 < len(heads) {
			end = heads[i+1][0]
		}
		body := src[m[0]:end]
		declared := map[string]bool{}
		if kind == "function" {
			declared["result"] = true
		}
		// Collect signature parameters and returns (all header lines before
		// requires/ensures/decreases/`{`), body `var x: T` declarations, and
		// `label L` declarations as method-wide. Quantifier (`forall`/`exists`)
		// and `let` binders are scoped strictly to their enclosing expression.
		var sigHdr strings.Builder
		bodyStart := len(body)
		{
			inHdr := true
			off := 0
			for _, ln := range strings.SplitAfter(body, "\n") {
				tr := strings.TrimSpace(ln)
				if inHdr {
					if strings.HasPrefix(tr, "requires ") || strings.HasPrefix(tr, "ensures ") ||
						strings.HasPrefix(tr, "decreases") || strings.HasPrefix(tr, "{") {
						inHdr = false
					} else if strings.HasPrefix(tr, "axiom ") || strings.HasPrefix(tr, "}") ||
						strings.HasPrefix(tr, "field ") || strings.HasPrefix(tr, "domain ") ||
						strings.HasPrefix(tr, "adt ") {
						break // bodiless declaration (e.g. domain function)
					} else if idx := strings.Index(ln, "{"); idx >= 0 {
						sigHdr.WriteString(ln[:idx])
						bodyStart = off + idx + 1
						break
					} else {
						sigHdr.WriteString(ln)
					}
				}
				if !inHdr {
					if strings.HasPrefix(tr, "{") {
						bodyStart = off + strings.Index(ln, "{") + 1
						break
					}
					if tr != "" && !strings.HasPrefix(tr, "requires ") && !strings.HasPrefix(tr, "ensures ") &&
						!strings.HasPrefix(tr, "decreases") && !strings.HasPrefix(tr, "invariant ") {
						// Indented continuation of a contract clause or bodiless decl followed by axiom/}.
						if strings.HasPrefix(tr, "axiom ") || strings.HasPrefix(tr, "}") ||
							strings.HasPrefix(tr, "field ") || strings.HasPrefix(tr, "domain ") ||
							strings.HasPrefix(tr, "adt ") {
							break
						}
					}
				}
				off += len(ln)
			}
		}
		for _, d := range reParamDecl.FindAllStringSubmatch(sigHdr.String(), -1) {
			declared[d[1]] = true
		}
		for _, d := range reLocalVarDecl.FindAllStringSubmatch(body, -1) {
			declared[d[1]] = true
		}
		for _, lm := range reLabelDecl.FindAllStringSubmatch(body, -1) {
			declared[lm[1]] = true
		}
		scopes := findViperScopedBinders(body)
		seen := map[string]bool{}
		report := func(u string) {
			if !declared[u] && !seen[u] {
				seen[u] = true
				out = append(out, src[m[4]:m[5]]+" uses "+u)
			}
		}
		for _, u := range reBaseUse.FindAllStringSubmatchIndex(body, -1) {
			name := body[u[2]:u[3]]
			if !isScopedBoundAt(scopes, name, u[2]) {
				report(name)
			}
		}
		for _, u := range reTarget.FindAllStringSubmatch(body, -1) {
			for _, n := range strings.Split(u[1], ",") {
				report(strings.TrimSpace(n))
			}
		}
		for _, loc := range reContract.FindAllStringIndex(body, -1) {
			line := body[loc[0]:loc[1]]
			for _, u := range scopedContractNames(line, global, kind == "function") {
				report(u)
			}
		}
		// Scan all expression tokens inside method, function, and predicate
		// bodies (RHS of :=, assert/assume/exhale/inhale, conditions, call
		// args, and predicate/function bodies) for bare undeclared identifiers.
		if bodyStart < len(body) {
			// Bound scan strictly to the declaration's own `{ ... }` block so
			// trailing domain axioms / fields / ADTs are never scanned as locals.
			bodyEnd := len(body)
			depth := 1
			for k := bodyStart; k < len(body); k++ {
				if body[k] == '{' {
					depth++
				} else if body[k] == '}' {
					depth--
					if depth == 0 {
						bodyEnd = k
						break
					}
				}
			}
			inner := body[bodyStart:bodyEnd]
			curOff := bodyStart
			for _, ln := range strings.SplitAfter(inner, "\n") {
				tr := strings.TrimSpace(ln)
				if tr == "" || strings.HasPrefix(tr, "var ") || strings.HasPrefix(tr, "label ") ||
					strings.HasPrefix(tr, "goto ") || strings.HasPrefix(tr, "requires ") ||
					strings.HasPrefix(tr, "ensures ") || strings.HasPrefix(tr, "invariant ") ||
					strings.HasPrefix(tr, "decreases") {
					curOff += len(ln)
					continue
				}
				for _, u := range scopedBodyNames(ln, curOff, scopes, global, kind == "function") {
					report(u)
				}
				curOff += len(ln)
			}
		}
	}
	sort.Strings(out)
	return out
}

var (
	reContract = regexp.MustCompile(`(?m)^\s*(?:requires|ensures|invariant)\b.*$`)
	reAnyDecl  = regexp.MustCompile(`(?m)^\s*(?:unique\s+)?(?:method|function|predicate|adt|domain|field)\s+([A-Za-z_$][\w$]*)`)
	reSpecWord = regexp.MustCompile(`[A-Za-z_$][\w$]*`)
)

// scopedContractNames lists bare free names a contract line reads outside any
// enclosing quantifier (`forall`/`exists`) or `let` binder scope.
func scopedContractNames(line string, global map[string]bool, allowResult bool) []string {
	scopes := findViperScopedBinders(line)
	var out []string
	for _, m := range reSpecWord.FindAllStringIndex(line, -1) {
		w := line[m[0]:m[1]]
		before := strings.TrimRight(line[:m[0]], " \t")
		after := strings.TrimLeft(line[m[1]:], " \t")
		if (viperBuiltin[w] && (w != "result" || allowResult)) || global[w] || strings.HasSuffix(before, ".") || strings.HasPrefix(after, "(") ||
			(m[0] > 0 && line[m[0]-1] >= '0' && line[m[0]-1] <= '9') {
			continue
		}
		if isScopedBoundAt(scopes, w, m[0]) {
			continue
		}
		out = append(out, w)
	}
	return out
}

// scopedBodyNames lists bare free identifiers in one body line (starting at
// baseOff within the enclosing declaration), respecting enclosing quantifier/
// let scopes, type annotations (`: T`), label brackets (`old[L]`), `new(...)`
// field lists, selectors, and call heads.
func scopedBodyNames(line string, baseOff int, scopes []viperBoundScope, global map[string]bool, allowResult bool) []string {
	// Blank out `new(...)` argument lists since they name Viper fields, not locals.
	if strings.Contains(line, "new(") {
		var b strings.Builder
		for i := 0; i < len(line); {
			if strings.HasPrefix(line[i:], "new(") && (i == 0 || !isWordByte(line[i-1])) {
				if end, ok := closeParenOK(line, i+4); ok {
					b.WriteString(strings.Repeat(" ", end-i))
					i = end
					continue
				}
			}
			b.WriteByte(line[i])
			i++
		}
		line = b.String()
	}
	var out []string
	for _, m := range reSpecWord.FindAllStringIndex(line, -1) {
		w := line[m[0]:m[1]]
		before := strings.TrimRight(line[:m[0]], " \t")
		after := strings.TrimLeft(line[m[1]:], " \t")
		if (viperBuiltin[w] && (w != "result" || allowResult)) || global[w] ||
			strings.HasSuffix(before, ".") || strings.HasPrefix(after, "(") ||
			(m[0] > 0 && line[m[0]-1] >= '0' && line[m[0]-1] <= '9') {
			continue
		}
		// Skip type names in `: T` or `[T]` type annotations (e.g. `forall i: Int`,
		// `Seq[Foo_v]`) and label names in `old[L](...)`.
		if strings.HasSuffix(before, ":") && !strings.HasSuffix(before, "::") {
			continue
		}
		if strings.HasSuffix(before, "[") && strings.HasPrefix(after, "]") {
			if prev := strings.TrimRight(strings.TrimSuffix(before, "["), " \t"); strings.HasSuffix(prev, "old") || strings.HasSuffix(prev, "Seq") || strings.HasSuffix(prev, "Set") || strings.HasSuffix(prev, "Multiset") || strings.HasSuffix(prev, "Map") {
				continue
			}
		}
		// Skip binder declaration names (`forall x: T`, `exists x: T`, `let x ==`).
		if strings.HasPrefix(after, ":") && !strings.HasPrefix(after, "::") && !strings.HasPrefix(after, ":=") {
			continue
		}
		if isScopedBoundAt(scopes, w, baseOff+m[0]) {
			continue
		}
		out = append(out, w)
	}
	return out
}

var reUntypedDecl = regexp.MustCompile(`(?m)^\s*var\s+([A-Za-z_$][\w$]*):\s*$`)

// badTriggerTernary catches Viper quantifier triggers `{ ... }` after `::`
// containing a conditional ternary `? :` expression, which Silicon rejects as
// an invalid trigger. Scans all consecutive trigger groups `{ t1 } { t2 }`.
// invalidViperTriggerTerm reports whether a single Viper trigger term is
// structurally illegal in Viper (ternary, bare variable/literal, arithmetic,
// comparison, or boolean operator at top level; sequence concat `++`, `in`,
// function applications, and sequence/map indexing are permitted).
func invalidViperTriggerTerm(term string) bool {
	t := strings.TrimSpace(term)
	for strings.HasPrefix(t, "(") {
		if end, ok := closeParenOK(t, 1); ok && end == len(t) {
			t = strings.TrimSpace(t[1 : len(t)-1])
			continue
		}
		break
	}
	if t == "" {
		return true
	}
	if strings.Contains(t, "?") {
		return true
	}
	// Sequence/set/map cardinality `|expr|` is a legal Viper trigger.
	if len(t) >= 3 && t[0] == '|' && t[len(t)-1] == '|' && !strings.Contains(t, "||") {
		return false
	}
	// Bare identifier or number literal (no '(', '[', '++', or ' in ').
	allWord := true
	for i := 0; i < len(t); i++ {
		if !isWordByte(t[i]) {
			allWord = false
			break
		}
	}
	if allWord {
		return true
	}
	// Reject top-level arithmetic, comparison, or logical operators (allowing `++`, `|...|`, and ` in `).
	depth := 0
	for i := 0; i < len(t); i++ {
		switch t[i] {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		}
		if depth != 0 {
			continue
		}
		c := t[i]
		if c == '+' {
			if i+1 < len(t) && t[i+1] == '+' {
				i++
				continue
			}
			return true
		}
		if c == '|' {
			if i+1 < len(t) && t[i+1] == '|' {
				return true
			}
			continue
		}
		switch c {
		case '-', '*', '/', '%', '=', '<', '>', '!', '&':
			return true
		}
	}
	return false
}

func badTriggerTernary(vpr string) []string {
	src := stripViperComments(vpr)
	var out []string
	seen := map[string]bool{}
	for i := 0; i+1 < len(src); i++ {
		if src[i] != ':' || src[i+1] != ':' {
			continue
		}
		p := i + 2
		for {
			for p < len(src) && (src[p] == ' ' || src[p] == '\t' || src[p] == '\n' || src[p] == '\r') {
				p++
			}
			if p >= len(src) || src[p] != '{' {
				break
			}
			depth := 1
			q := p + 1
			for q < len(src) && depth > 0 {
				switch src[q] {
				case '{':
					depth++
				case '}':
					depth--
				}
				q++
			}
			if depth != 0 {
				break
			}
			trig := strings.TrimSpace(src[p+1 : q-1])
			if strings.Contains(trig, "?") && !seen[trig] {
				seen[trig] = true
				out = append(out, trig)
			}
			p = q
		}
	}
	sort.Strings(out)
	return out
}

func badQuantifierTriggers(vpr string) []string {
	src := stripViperComments(vpr)
	var out []string
	seen := map[string]bool{}
	for i := 0; i+1 < len(src); i++ {
		if src[i] != ':' || src[i+1] != ':' {
			continue
		}
		p := i + 2
		for {
			for p < len(src) && (src[p] == ' ' || src[p] == '\t' || src[p] == '\n' || src[p] == '\r') {
				p++
			}
			if p >= len(src) || src[p] != '{' {
				break
			}
			depth := 1
			q := p + 1
			for q < len(src) && depth > 0 {
				switch src[q] {
				case '{':
					depth++
				case '}':
					depth--
				}
				q++
			}
			if depth != 0 {
				break
			}
			trig := strings.TrimSpace(src[p+1 : q-1])
			bad := false
			for _, term := range splitViperList(trig) {
				if invalidViperTriggerTerm(term) {
					bad = true
					break
				}
			}
			if bad && !seen[trig] {
				seen[trig] = true
				out = append(out, trig)
			}
			p = q
		}
	}
	sort.Strings(out)
	return out
}

// badResourceInOr reports contract/predicate expressions where a predicate
// invocation or acc(...) appears directly inside a boolean `||` disjunction
// (outside unfolding/perm), which Viper rejects with incompatible type `<predicate>`.
func badResourceInOr(vpr string) []string {
	src := stripViperComments(vpr)
	preds := map[string]bool{}
	for _, m := range rePredOnly.FindAllStringSubmatch(src, -1) {
		preds[m[1]] = true
	}
	hasDirectResource := func(expr string) string {
		// Strip `unfolding <pred> in` headers and `perm(...)` calls so pure
		// expressions using them are not flagged.
		cleaned := stripPureResourceWrappers(expr)
		for _, m := range reCall.FindAllStringSubmatchIndex(cleaned, -1) {
			if m[2] > 0 && (cleaned[m[2]-1] == '.' || isWordByte(cleaned[m[2]-1])) {
				continue
			}
			name := cleaned[m[2]:m[3]]
			if name == "acc" || preds[name] {
				return name
			}
		}
		return ""
	}
	var out []string
	seen := map[string]bool{}
	for _, ln := range strings.Split(src, "\n") {
		if !strings.Contains(ln, "||") {
			continue
		}
		tr := strings.TrimSpace(ln)
		if strings.HasPrefix(tr, "//") {
			continue
		}
		// Find every `||` occurrence and inspect its immediately adjacent
		// disjunction operands (splitting at outer `==>` / `&&` / parens).
		for _, part := range splitOrOperands(tr) {
			if hit := hasDirectResource(part); hit != "" && !seen[hit] {
				seen[hit] = true
				out = append(out, hit)
			}
		}
	}
	sort.Strings(out)
	return out
}

func stripPureResourceWrappers(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		if strings.HasPrefix(s[i:], "perm(") && (i == 0 || !isWordByte(s[i-1])) {
			if end, ok := closeParenOK(s, i+5); ok {
				i = end
				continue
			}
		}
		if strings.HasPrefix(s[i:], "unfolding ") && (i == 0 || !isWordByte(s[i-1])) {
			if inIdx := strings.Index(s[i:], " in "); inIdx >= 0 {
				i += inIdx + 4
				continue
			}
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

// splitOrOperands returns operand slices of every `||` disjunction in s
// (even nested inside parens or on the LHS of `==>`), excluding pure clauses
// that have no `||`.
func splitOrOperands(s string) []string {
	var out []string
	var walk func(seg string)
	walk = func(seg string) {
		seg = strings.TrimSpace(seg)
		if !strings.Contains(seg, "||") {
			return
		}
		// Split on top-level `==>` first (`||` binds tighter than `==>`).
		if parts := splitTopOp(seg, "==>"); len(parts) > 1 {
			for _, p := range parts {
				walk(p)
			}
			return
		}
		if parts := splitTopOp(seg, "||"); len(parts) > 1 {
			for _, p := range parts {
				out = append(out, strings.TrimSpace(p))
			}
			return
		}
		// Recurse into parenthesized subexpressions.
		for i := 0; i < len(seg); i++ {
			if seg[i] == '(' {
				if end, ok := closeParenOK(seg, i+1); ok {
					walk(seg[i+1 : end-1])
					i = end - 1
				}
			}
		}
	}
	walk(s)
	return out
}

func splitTopOp(s, op string) []string {
	var parts []string
	depth := 0
	start := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			if depth > 0 {
				depth--
			}
		default:
			if depth == 0 && strings.HasPrefix(s[i:], op) {
				parts = append(parts, s[start:i])
				i += len(op) - 1
				start = i + 1
			}
		}
	}
	parts = append(parts, s[start:])
	return parts
}

// untypedDecls names a `var x:` with nothing after the colon: a name whose
// type the translator never learned, which costs the whole file.
func untypedDecls(vpr string) []string {
	var out []string
	seen := map[string]bool{}
	for _, m := range reUntypedDecl.FindAllStringSubmatch(vpr, -1) {
		if !seen[m[1]] {
			seen[m[1]] = true
			out = append(out, m[1])
		}
	}
	sort.Strings(out)
	return out
}

// badAssignTargets catches illegal Viper assignment targets such as sequence
// indexing (`a[0] := ...`) or ADT destructor fields (`s.S_v_x := ...`) that
// are not declared heap `field`s.
func badAssignTargets(vpr string) []string {
	src := stripViperComments(vpr)
	heapFields := map[string]bool{}
	for _, m := range reField.FindAllStringSubmatch(src, -1) {
		heapFields[m[1]] = true
	}
	adtDtors := map[string]bool{}
	for _, m := range reDtor.FindAllStringSubmatch(src, -1) {
		for _, d := range reNamed.FindAllStringSubmatch(m[1], -1) {
			if !heapFields[d[1]] {
				adtDtors[d[1]] = true
			}
		}
	}
	var out []string
	seen := map[string]bool{}
	var curMethod string
	var formals map[string]bool
	inBody := false
	depth := 0
	for _, line := range strings.Split(src, "\n") {
		tr := strings.TrimSpace(line)
		if depth == 0 && strings.HasPrefix(tr, "method ") {
			curMethod = ""
			formals = nil
			inBody = false
			if lp := strings.IndexByte(tr, '('); lp > len("method ") {
				curMethod = strings.TrimSpace(tr[len("method "):lp])
				if rp, ok := closeParenOK(tr, lp+1); ok && rp > lp+1 {
					formals = map[string]bool{}
					for _, param := range splitTopLevel(tr[lp+1 : rp-1]) {
						if col := strings.IndexByte(param, ':'); col > 0 {
							pname := strings.TrimSpace(param[:col])
							if pname != "" {
								formals[pname] = true
							}
						}
					}
				}
			}
		} else if depth == 0 && (strings.HasPrefix(tr, "function ") || strings.HasPrefix(tr, "predicate ") || strings.HasPrefix(tr, "domain ") || strings.HasPrefix(tr, "adt ")) {
			curMethod = ""
			formals = nil
			inBody = false
		}
		if curMethod != "" && !inBody && lineOpensMethodBody(tr) {
			inBody = true
		}
		if idx := strings.Index(tr, ":="); idx > 0 {
			lhs := strings.TrimSpace(tr[:idx])
			if lhs != "" && !strings.HasPrefix(lhs, "var ") && !strings.HasPrefix(lhs, "//") {
				for _, part := range strings.Split(lhs, ",") {
					p := strings.TrimSpace(part)
					if p == "" {
						continue
					}
					// Sequence/map bracket index on LHS (e.g. `a[0] := ...`) is illegal Viper.
					if strings.HasSuffix(p, "]") {
						if !seen[p] {
							seen[p] = true
							out = append(out, p)
						}
						continue
					}
					// ADT destructor on LHS (e.g. `s.S_v_x := ...`) is illegal Viper.
					if dot := strings.LastIndexByte(p, '.'); dot >= 0 {
						f := strings.TrimSpace(p[dot+1:])
						if adtDtors[f] && !seen[p] {
							seen[p] = true
							out = append(out, p)
						}
						continue
					}
					// Bare assignment to an immutable method formal parameter is illegal Viper.
					if inBody && formals[p] {
						key := curMethod + "." + p + " (immutable formal parameter)"
						if !seen[key] {
							seen[key] = true
							out = append(out, key)
						}
					}
				}
			}
		}
		if inBody {
			depth += strings.Count(tr, "{") - strings.Count(tr, "}")
			if depth <= 0 {
				depth = 0
				curMethod = ""
				formals = nil
				inBody = false
			}
		}
	}
	sort.Strings(out)
	return out
}

// hasImpureAcc reports whether a Viper expression/clause contains an `acc(...)`
// permission predicate outside an `unfolding acc(...) in ...` expression.
func hasImpureAcc(expr string) bool {
	s := stripViperComments(expr)
	for start := 0; start < len(s); {
		idx := strings.Index(s[start:], "acc(")
		if idx < 0 {
			return false
		}
		pos := start + idx
		if pos > 0 && isWordByte(s[pos-1]) {
			start = pos + 4
			continue
		}
		// `unfolding acc(P(...), ...)` is a pure expression in Viper.
		prefix := strings.TrimRight(s[:pos], " \t(")
		if strings.HasSuffix(prefix, "unfolding") {
			if len(prefix) == len("unfolding") || !isWordByte(prefix[len(prefix)-len("unfolding")-1]) {
				start = pos + 4
				continue
			}
		}
		return true
	}
	return false
}

// hasImpureResource reports whether expr contains an `acc(...)` permission or a
// bare call to any predicate in preds outside `unfolding ... in` / `perm(...)`.
func hasImpureResource(expr string, preds map[string]bool) bool {
	if hasImpureAcc(expr) {
		return true
	}
	if len(preds) == 0 {
		return false
	}
	s := stripViperComments(expr)
	for _, m := range reCall.FindAllStringSubmatchIndex(s, -1) {
		if m[2] > 0 && (s[m[2]-1] == '.' || isWordByte(s[m[2]-1])) {
			continue
		}
		name := s[m[2]:m[3]]
		if !preds[name] {
			continue
		}
		prefix := strings.TrimRight(s[:m[2]], " \t(")
		if strings.HasSuffix(prefix, "unfolding") && (len(prefix) == len("unfolding") || !isWordByte(prefix[len(prefix)-len("unfolding")-1])) {
			continue
		}
		if strings.HasSuffix(prefix, "perm") && (len(prefix) == len("perm") || !isWordByte(prefix[len(prefix)-len("perm")-1])) {
			continue
		}
		if strings.HasSuffix(prefix, "acc") && (len(prefix) == len("acc") || !isWordByte(prefix[len(prefix)-len("acc")-1])) {
			// `acc(P(...))` inside `unfolding acc(P(...))` is already checked by hasImpureAcc.
			continue
		}
		return true
	}
	return false
}

func declaredPredicatesSet(src string) map[string]bool {
	preds := map[string]bool{}
	for _, m := range rePredOnly.FindAllStringSubmatch(src, -1) {
		preds[m[1]] = true
	}
	return preds
}

// impureFunctionEnsures catches Viper `function` declarations whose `ensures`
// clause OR body contains an impure permission (`acc(...)`) or predicate call,
// which Silicon rejects with "found incompatible type '<impure>'".
func impureFunctionEnsures(vpr string) []string {
	src := stripViperComments(vpr)
	preds := declaredPredicatesSet(src)
	lines := strings.Split(src, "\n")
	reFunc := regexp.MustCompile(`^function\s+([A-Za-z_$][\w$]*)\s*\(`)
	var out []string
	seen := map[string]bool{}
	mark := func(fn string) {
		if !seen[fn] {
			seen[fn] = true
			out = append(out, fn)
		}
	}
	for i := 0; i < len(lines); i++ {
		m := reFunc.FindStringSubmatch(lines[i])
		if m == nil {
			continue
		}
		fn := m[1]
		inBody := false
		inEnsures := false
		depth := 0
		if open := strings.IndexByte(lines[i], '{'); open >= 0 {
			bodyPart := lines[i][open:]
			if hasImpureResource(bodyPart, preds) {
				mark(fn)
			}
			depth = strings.Count(bodyPart, "{") - strings.Count(bodyPart, "}")
			if depth <= 0 {
				continue
			}
			inBody = true
		}
		for j := i + 1; j < len(lines); j++ {
			tr := strings.TrimSpace(lines[j])
			if tr == "" {
				continue
			}
			if !inBody {
				if isSoundTopLevelDecl(tr) {
					break
				}
				if lineOpensMethodBody(tr) {
					inBody = true
					inEnsures = false
					for _, ch := range tr {
						if ch == '{' {
							depth++
						} else if ch == '}' {
							depth--
						}
					}
					if hasImpureResource(tr, preds) {
						mark(fn)
					}
					if depth <= 0 {
						break
					}
					continue
				}
				if len(lines[j]) > 0 && lines[j][0] != ' ' && lines[j][0] != '\t' {
					break
				}
				switch {
				case strings.HasPrefix(tr, "ensures "):
					inEnsures = true
				case strings.HasPrefix(tr, "requires "), strings.HasPrefix(tr, "decreases "):
					inEnsures = false
				}
				if inEnsures && hasImpureResource(tr, preds) {
					mark(fn)
				}
				continue
			}
			if hasImpureResource(tr, preds) {
				mark(fn)
			}
			for _, ch := range tr {
				if ch == '{' {
					depth++
				} else if ch == '}' {
					depth--
				}
			}
			if depth <= 0 {
				break
			}
		}
	}
	sort.Strings(out)
	return out
}

// impureOld catches `old(...)` wrapping `acc(...)` or a predicate application.
func impureOld(vpr string) []string {
	src := stripViperComments(vpr)
	preds := declaredPredicatesSet(src)
	var out []string
	seen := map[string]bool{}
	for _, m := range reOldCallUse.FindAllStringIndex(src, -1) {
		open := m[1] - 1
		end, ok := closeParenOK(src, open+1)
		if !ok || end <= open+1 {
			continue
		}
		inner := strings.TrimSpace(src[open+1 : end-1])
		if hasImpureResource(inner, preds) && !seen[inner] {
			seen[inner] = true
			out = append(out, "old("+inner+")")
		}
	}
	sort.Strings(out)
	return out
}

// impureExists catches `exists ... :: ...` containing `acc(...)` or predicates.
func impureExists(vpr string) []string {
	src := stripViperComments(vpr)
	preds := declaredPredicatesSet(src)
	reEx := regexp.MustCompile(`\bexists\s+[^:\n]+::`)
	var out []string
	seen := map[string]bool{}
	for _, m := range reEx.FindAllStringIndex(src, -1) {
		// Scan to the end of the enclosing paren or line.
		p := m[1]
		depth := 0
		for p < len(src) {
			if src[p] == '\n' && depth == 0 {
				break
			}
			if src[p] == '(' {
				depth++
			} else if src[p] == ')' {
				if depth == 0 {
					break
				}
				depth--
			}
			p++
		}
		body := strings.TrimSpace(src[m[1]:p])
		if hasImpureResource(body, preds) && !seen[body] {
			seen[body] = true
			out = append(out, body)
		}
	}
	sort.Strings(out)
	return out
}

// unframedGlobalReadsInFunctions catches bodied Viper `function` declarations
// that read `globals().glob_<G>` in their body or `ensures` without framing
// `acc(globals().glob_<G>` in their `requires` (or unfolding a predicate).
func unframedGlobalReadsInFunctions(vpr string) []string {
	src := stripViperComments(vpr)
	lines := strings.Split(src, "\n")
	reFunc := regexp.MustCompile(`^function\s+([A-Za-z_$][\w$]*)\s*\(`)
	reGlob := regexp.MustCompile(`globals\(\)\.(glob_[A-Za-z0-9_$]+)`)
	var out []string
	seen := map[string]bool{}
	for i := 0; i < len(lines); i++ {
		m := reFunc.FindStringSubmatch(lines[i])
		if m == nil {
			continue
		}
		fn := m[1]
		var reqs, ens, body strings.Builder
		depth := 0
		inBody := false
		for j := i + 1; j < len(lines); j++ {
			ln := lines[j]
			tr := strings.TrimSpace(ln)
			if !inBody {
				if tr == "" {
					continue
				}
				if strings.HasPrefix(tr, "requires ") {
					reqs.WriteString(tr)
					reqs.WriteByte('\n')
					continue
				}
				if strings.HasPrefix(tr, "ensures ") {
					ens.WriteString(tr)
					ens.WriteByte('\n')
					continue
				}
				if strings.HasPrefix(tr, "decreases") {
					continue
				}
				if strings.HasPrefix(tr, "{") {
					inBody = true
				} else {
					break
				}
			}
			if inBody {
				body.WriteString(ln)
				body.WriteByte('\n')
				for k := 0; k < len(ln); k++ {
					switch ln[k] {
					case '{':
						depth++
					case '}':
						depth--
					}
				}
				i = j
				if depth <= 0 {
					break
				}
			}
		}
		if !inBody {
			continue
		}
		reqStr := reqs.String()
		checkStr := ens.String() + "\n" + body.String()
		if strings.Contains(checkStr, "unfolding ") {
			continue // predicate unfolding may frame globals
		}
		for _, gm := range reGlob.FindAllStringSubmatch(checkStr, -1) {
			gf := gm[1]
			reAcc := regexp.MustCompile(`acc\(\s*globals\(\)\.` + regexp.QuoteMeta(gf) + `\s*[,)]`)
			if !reAcc.MatchString(reqStr) {
				tag := fn + " reads " + gf
				if !seen[tag] {
					seen[tag] = true
					out = append(out, tag)
				}
			}
		}
	}
	sort.Strings(out)
	return out
}

// badStmtPrefixes catches invalid gnoprove-only keywords (such as a second
// `after` from `// @ after after assert true`) that leaked into Viper method
// statement position.
func badStmtPrefixes(vpr string) []string {
	var out []string
	seen := map[string]bool{}
	reMethod := regexp.MustCompile(`^\s*method\s+([A-Za-z_][A-Za-z0-9_]*)`)
	lines := strings.Split(vpr, "\n")
	for i := 0; i < len(lines); i++ {
		m := reMethod.FindStringSubmatch(lines[i])
		if m == nil {
			continue
		}
		mname := m[1]
		depth := 0
		inBody := false
		for j := i + 1; j < len(lines); j++ {
			ln := stripViperLineComment(lines[j])
			tr := strings.TrimSpace(ln)
			if !inBody {
				if strings.HasPrefix(tr, "{") {
					inBody = true
				} else if tr == "" || strings.HasPrefix(tr, "requires ") || strings.HasPrefix(tr, "ensures ") || strings.HasPrefix(tr, "decreases") {
					continue
				} else {
					break
				}
			}
			if inBody {
				if rest, ok := cutSpecKW(tr, "after"); ok && !strings.HasPrefix(rest, ":=") {
					tag := mname + ": " + tr
					if !seen[tag] {
						seen[tag] = true
						out = append(out, tag)
					}
				}
				for k := 0; k < len(ln); k++ {
					switch ln[k] {
					case '{':
						depth++
					case '}':
						depth--
					}
				}
				i = j
				if depth <= 0 {
					break
				}
			}
		}
	}
	sort.Strings(out)
	return out
}
