package main

import (
	"fmt"
	"github.com/gnolang/gno/gnovm/pkg/gnolang"
	"go/ast"
	"go/constant"
	"go/scanner"
	"go/token"
	"go/types"
	"maps"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// ---------- the realm invariant ----------

// A realm's state outlives the call that changed it, and a transaction
// boundary is nothing more than an exported function returning. So the
// property a chain reader wants -- *this holds between transactions* --
// is an ordinary obligation on every exported entry point: it may
// assume the invariant on the way in and has to re-establish it on the
// way out. A function that breaks it fails, which is the point.
//
//	// @ invariant count >= 0
//	package counter
//
// Scoped to the file, like `use`. An unexported function is left
// alone: it is reachable only from one that carries the invariant,
// and making it carry one too would force every helper to restore a
// property mid-change.

// realmInvariants returns the file-level `// @ invariant` clauses, in
// source order, consuming them so no contract picks one up as its own.
func (t *translator) realmInvariants() []string {
	var out []string
	st := &lexState{}
	for i, line := range t.lines {
		if st.inRaw || st.inBlock {
			advanceLex(st, line, 0)
			continue
		}
		text := strings.TrimSpace(line)
		rest, ok := strings.CutPrefix(text, "// @")
		if !ok {
			advanceLex(st, line, 0)
			continue
		}
		clause, ok := strings.CutPrefix(strings.TrimSpace(rest), "invariant ")
		if !ok {
			advanceLex(st, line, 0)
			continue
		}
		// A loop invariant sits inside a body, indented, and belongs to
		// the statement below it. A realm invariant is at the margin.
		if strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
			advanceLex(st, line, 0)
			continue
		}
		t.used[i] = true
		t.oneMeaning(clause, i+1, t.ti)
		if m := typeInvRe.FindStringSubmatch(strings.TrimSpace(clause)); m != nil {
			t.noteTypeInv(m[1], m[2], m[3], i+1)
			advanceLex(st, line, 0)
			continue
		}
		out = append(out, strings.TrimSpace(clause))
		advanceLex(st, line, 0)
	}
	return out
}

// entryRule is one package-level parametric rule (`// @ rule <name>: <expr>`),
// automatically checked as a postcondition on every exported entry point.
type entryRule struct {
	name string
	expr string
}

// parseEntryRule parses `rule <name>: <expr>` or `rule <expr>`.
func parseEntryRule(trimmed string, idx int) (entryRule, bool) {
	rest, ok := strings.CutPrefix(trimmed, "rule ")
	if !ok {
		return entryRule{}, false
	}
	rest = strings.TrimSpace(rest)
	if rest == "" {
		return entryRule{}, false
	}
	if colon := strings.IndexByte(rest, ':'); colon > 0 {
		cand := strings.TrimSpace(rest[:colon])
		if isSimpleIdent(cand) && strings.TrimSpace(rest[colon+1:]) != "" {
			return entryRule{name: cand, expr: strings.TrimSpace(rest[colon+1:])}, true
		}
	}
	return entryRule{name: fmt.Sprintf("rule%d", idx+1), expr: rest}, true
}

func isSimpleIdent(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		ok := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_' || (i > 0 && c >= '0' && c <= '9')
		if !ok {
			return false
		}
	}
	return true
}

// realmRules returns the margin-level `// @ rule ...` declarations in source
// order, consuming them so no function contract picks them up as its own.
func (t *translator) realmRules() []entryRule {
	var out []entryRule
	st := &lexState{}
	for i, line := range t.lines {
		if st.inRaw || st.inBlock {
			advanceLex(st, line, 0)
			continue
		}
		text := strings.TrimSpace(line)
		rest, ok := strings.CutPrefix(text, "// @")
		if !ok {
			advanceLex(st, line, 0)
			continue
		}
		if strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
			advanceLex(st, line, 0)
			continue
		}
		r, ok := parseEntryRule(strings.TrimSpace(rest), len(t.entryRules)+len(out))
		if !ok {
			advanceLex(st, line, 0)
			continue
		}
		t.used[i] = true
		t.oneMeaning(r.expr, i+1, t.ti)
		out = append(out, r)
		advanceLex(st, line, 0)
	}
	return out
}

// oneMeaning refuses a rule that names a package by a name the package's files
// give to different ones: every file reads the rule. home is the file it is
// written in, nil for a rules file.
func (t *translator) oneMeaning(rule string, line int, home *typeIndex) {
	for _, name := range qualifiers(rule) {
		var is *types.Package
		if home != nil && home.pkg != nil {
			if is = home.fileImports[name]; is == nil {
				is, _ = home.importNamed(name)
			}
		}
		for _, ti := range t.pkgTIs {
			if ti == nil || ti.pkg == nil {
				continue
			}
			p, other := ti.importNamed(name)
			if p == nil || other != nil {
				continue
			}
			if is != nil && p.Path() != is.Path() {
				t.errorf(lineSpan(line), "unsupported: `%s` names `%s`, which is %s in one file and %s in another, and every file reads this rule: rename an import", rule, name, is.Path(), p.Path())
				return
			}
			is = p
		}
	}
}

// qualifiers are the names before a dot in a promise, each once.
func qualifiers(src string) []string {
	var s scanner.Scanner
	fset := token.NewFileSet()
	s.Init(fset.AddFile("", -1, len(src)), []byte(src), func(token.Position, string) {}, 0)
	var out []string
	last, name := token.ILLEGAL, ""
	for {
		_, tok, lit := s.Scan()
		if tok == token.EOF {
			return out
		}
		if tok == token.PERIOD && name != "" && !slices.Contains(out, name) {
			out = append(out, name)
		}
		if name = ""; tok == token.IDENT && last != token.PERIOD {
			name = lit
		}
		last = tok
	}
}

// ruleMentionedGlobals returns every package-level variable referenced by rule
// expression expr directly (`g` or `glob_g`) OR transitively through any
// package-level ghost predicate/pure func or `// @ pure` Go function/method.
func (t *translator) ruleMentionedGlobals(expr string) map[string]bool {
	words := map[string]bool{}
	for _, w := range identWord.FindAllString(expr, -1) {
		words[w] = true
	}
	// Build a name -> text/identifiers map for ghost decls and Go pure funcs.
	expand := map[string][]string{}
	for _, fn := range t.pkgFiles {
		for _, d := range fn.Decls {
			fd, ok := d.(*gnolang.FuncDecl)
			if !ok || len(fd.Body) == 0 {
				continue
			}
			fname := string(fd.Name)
			var bodyWords []string
			gnolang.Transcribe(&gnolang.BlockStmt{Body: fd.Body}, func(_ []gnolang.Node, _ gnolang.TransField, _ int,
				n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
				if stage == gnolang.TRANS_ENTER {
					if ne, ok := n.(*gnolang.NameExpr); ok {
						bodyWords = append(bodyWords, string(ne.Name))
					}
				}
				return n, gnolang.TRANS_CONTINUE
			})
			expand[fname] = append(expand[fname], bodyWords...)
			expand[t.declName(fd)] = append(expand[t.declName(fd)], bodyWords...)
		}
	}
	for _, src := range t.pkgGhostBlocks {
		for _, decl := range splitGhostDecls(src) {
			if name := ghostCallName(decl); name != "" {
				expand[name] = append(expand[name], identWord.FindAllString(decl, -1)...)
			}
		}
	}
	// Fixed-point transitive closure over called helpers / predicates.
	for changed := true; changed; {
		changed = false
		for w := range words {
			for _, sub := range expand[w] {
				if !words[sub] {
					words[sub] = true
					changed = true
				}
			}
		}
	}
	out := map[string]bool{}
	for gv := range t.pkgVarNames {
		g := string(gv)
		if words[g] || words["glob_"+g] {
			out[g] = true
		}
	}
	return out
}

// ruleGlobals names every package-level variable mentioned in a parametric rule.
func (t *translator) ruleGlobals() []string {
	var out []string
	seen := map[string]bool{}
	for _, r := range t.entryRules {
		for g := range t.ruleMentionedGlobals(r.expr) {
			seen[g] = true
		}
	}
	for _, name := range t.globalOrder {
		if seen[name] {
			out = append(out, name)
		}
	}
	return out
}

// ruleReport formats the parametric entry rules for CLI/audit output.
func (t *translator) ruleReport() []string {
	if len(t.entryRules) == 0 {
		return nil
	}
	out := make([]string, 0, len(t.entryRules))
	for _, r := range t.entryRules {
		out = append(out, fmt.Sprintf("%s: %s", r.name, r.expr))
	}
	return out
}

// invariantGlobals names the package-level variables an invariant
// mentions. An exported function has to hold permission to them even
// when it never touches them itself, or it cannot state the invariant
// it is obliged to restore.
func (t *translator) invariantGlobals() []string {
	var out []string
	invs := readAll(t.invariants)
	for _, name := range t.globalOrder {
		if namesAny(invs, name) {
			out = append(out, name)
		}
	}
	return out
}

func reWord(name string) *regexp.Regexp {
	return regexp.MustCompile(`\b` + regexp.QuoteMeta(name) + `\b`)
}

// ---------- what bounds the work ----------

// A `decreases` measure is already a bound on the work: a quantity
// over the inputs that falls by at least one each time round, so the
// loop or the recursion runs at most that many times. Nothing new is
// proved by reporting it -- the backend checked it to accept the
// contract at all -- but it is the honest answer to the question
// people ask about gas, in the function's own terms and with no
// prices in it.
//
// `decreases` with no measure is Viper for "this obviously
// terminates", which bounds nothing, so it is reported as that. Every
// other method head is reported too: one with a body and no clause is
// not proved to terminate, and a bodiless stub has nothing to check.
func measuresOf(vpr string) []string {
	cleaned := stripViperComments(vpr)
	isWord := func(b byte) bool {
		return b == '_' || (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9')
	}
	topKws := []string{"method", "function", "predicate", "field", "domain", "define", "adt", "import", "axiom"}
	atDeclBoundary := func(pos int) bool {
		for k := pos - 1; k >= 0; k-- {
			switch cleaned[k] {
			case ' ', '\t', '\r':
				continue
			case '\n', '}':
				return true
			default:
				return false
			}
		}
		return true
	}
	var starts []int
	depth := 0
	for i := 0; i < len(cleaned); i++ {
		switch cleaned[i] {
		case '{':
			depth++
			continue
		case '}':
			if depth > 0 {
				depth--
			}
			continue
		}
		if depth != 0 || (i > 0 && isWord(cleaned[i-1])) || !atDeclBoundary(i) {
			continue
		}
		for _, kw := range topKws {
			if strings.HasPrefix(cleaned[i:], kw) {
				end := i + len(kw)
				// A top-level Viper declaration keyword is always followed by
				// whitespace before its name/body (never `(`, as in the map
				// expression `domain(m.map_Int_Int)`).
				if end < len(cleaned) && (cleaned[end] == ' ' || cleaned[end] == '\t' || cleaned[end] == '\n' || cleaned[end] == '\r') {
					starts = append(starts, i)
					i = end - 1
					break
				}
			}
		}
	}

	var out []string
	bodies := map[string]string{}
	unprovedFn := map[string]bool{}
	emptyDecFns := map[string]bool{}
	var bare []string // bodied functions with no clause; verdict waits on the call graph
	bodiless := 0
	for idx, st := range starts {
		end := len(cleaned)
		if idx+1 < len(starts) {
			end = starts[idx+1]
		}
		chunk := strings.TrimSpace(cleaned[st:end])
		m := rawDeclHeadRe.FindStringSubmatchIndex(chunk)
		if m == nil {
			continue
		}
		// Must be a signature `method/function Name(`
		afterName := strings.TrimSpace(chunk[m[5]:])
		if !strings.HasPrefix(afterName, "(") {
			continue
		}
		isFunc := chunk[m[2]:m[3]] == "function"
		name := chunk[m[4]:m[5]]
		headText, bodyText, hasBody := splitViperDeclBody(chunk)
		if !hasBody {
			if isFunc {
				bodiless++
			} else {
				out = append(out, name+": "+noBody)
			}
			continue
		}
		verdict := ""
		// Extract decreases from contract clauses after the signature's closing `)`.
		clauseArea := headText
		if open := strings.IndexByte(headText, '('); open >= 0 {
			if cl := matchParen(headText[open:]); cl >= 0 {
				clauseArea = headText[open+cl+1:]
			}
		}
		if isFunc {
			// Scan both contract clauses (requires/ensures) and bodyText so
			// pure functions recursing via requires/ensures are never reported
			// as non-recursive.
			bodies[name] = clauseArea + "\n" + bodyText
		}
		for _, dec := range extractDecreasesClauses(clauseArea) {
			if isUnprovedDecreases(dec) {
				verdict = "*"
				break
			}
			if verdict == "" {
				if dec == "" {
					verdict = oneStep
				} else {
					verdict = dec
				}
			}
		}
		// Loop-level `decreases *` / `decreases _` / conditional `decreases ... if ...`
		// inside a method body also disables termination checking and must surface
		// in TERMINATES, graded verdicts, and -strict-ai.
		if !isFunc && verdict != "_" && verdict != "*" {
			for _, dec := range extractDecreasesClauses(bodyText) {
				if isUnprovedDecreases(dec) {
					verdict = "*"
					break
				}
			}
		}
		switch {
		case verdict == "_" || verdict == "*":
			out = append(out, name+": "+decreasesWild)
			if isFunc {
				unprovedFn[name] = true
			}
		case verdict == oneStep && isFunc:
			emptyDecFns[name] = true
		case verdict != "":
			out = append(out, name+": "+verdict)
		case isFunc:
			bare = append(bare, name)
		default:
			out = append(out, name+": "+noProof)
		}
	}
	calls := map[string][]string{}
	for f, b := range bodies {
		for _, c := range reCallee.FindAllStringSubmatch(b, -1) {
			if _, ok := bodies[c[1]]; ok {
				calls[f] = append(calls[f], c[1])
			}
		}
	}
	for _, f := range bare {
		if reaches(calls, f) {
			unprovedFn[f] = true
		}
	}
	for f := range emptyDecFns {
		if reaches(calls, f) {
			unprovedFn[f] = true
		}
	}
	for f := range emptyDecFns {
		if reachesAny(calls, f, unprovedFn) {
			out = append(out, f+": "+fnRecursive)
		} else {
			out = append(out, f+": "+oneStep)
		}
	}
	for _, f := range bare {
		if reachesAny(calls, f, unprovedFn) {
			out = append(out, f+": "+fnRecursive)
		} else {
			out = append(out, f+": "+fnFlat)
		}
	}
	sort.Strings(out)
	if bodiless > 0 {
		out = append(out, fmt.Sprintf("%d bodiless %s (uninterpreted, nothing runs)", bodiless, plural(bodiless, "function")))
	}
	return out
}

var (
	reDecreasesKW   = regexp.MustCompile(`\bdecreases\b`)
	reCondDecreases = regexp.MustCompile(`\bif\b`)
	reNextClauseKW  = regexp.MustCompile(`\b(?:requires|ensures|invariant|decreases)\b`)
)

// extractDecreasesClauses finds every `decreases ...` clause anywhere in
// comment-stripped Viper text (including mid-line clauses such as
// `invariant true decreases *` and multi-line `decreases\n *`), returning the
// trimmed expression/body of each.
func extractDecreasesClauses(text string) []string {
	var out []string
	locs := reDecreasesKW.FindAllStringIndex(text, -1)
	for _, loc := range locs {
		rest := text[loc[1]:]
		if stop := reNextClauseKW.FindStringIndex(rest); stop != nil {
			rest = rest[:stop[0]]
		}
		if idx := strings.IndexAny(rest, "{}"); idx >= 0 {
			rest = rest[:idx]
		}
		// Collapse internal newlines/tabs so multi-line `decreases\n  *`
		// normalizes to `*` while still preserving words like `0 if false`.
		out = append(out, oneBlank(rest))
	}
	return out
}

// isUnprovedDecreases reports whether a Viper `decreases` clause disables
// termination checking (wildcard `*`/`_` or conditional `... if <cond>`).
func isUnprovedDecreases(clause string) bool {
	c := strings.TrimSpace(clause)
	return c == "*" || c == "_" || reCondDecreases.MatchString(c)
}

// splitViperDeclBody splits a top-level Viper `method` or `function` chunk
// (already stripped of comments/strings and isolated from subsequent top-level
// declarations) into its header+clauses and body. Because Viper has no brace
// expressions that end a clause, a bodied declaration ends with a balanced `{ ... }`.
func splitViperDeclBody(chunk string) (head, body string, hasBody bool) {
	trimmed := strings.TrimRight(chunk, " \t\r\n;")
	if !strings.HasSuffix(trimmed, "}") {
		return trimmed, "", false
	}
	depth := 0
	for i := len(trimmed) - 1; i >= 0; i-- {
		switch trimmed[i] {
		case '}':
			depth++
		case '{':
			depth--
			if depth == 0 {
				return trimmed[:i], trimmed[i+1 : len(trimmed)-1], true
			}
		}
	}
	return trimmed, "", false
}

// reachesAny reports whether f is in targets or transitively calls any function in targets.
func reachesAny(calls map[string][]string, f string, targets map[string]bool) bool {
	if targets[f] {
		return true
	}
	seen := map[string]bool{f: true}
	stack := append([]string{}, calls[f]...)
	for len(stack) > 0 {
		g := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if targets[g] {
			return true
		}
		if !seen[g] {
			seen[g] = true
			stack = append(stack, calls[g]...)
		}
	}
	return false
}

// bodyOf is a declaration's body lines, cut at the next top-level
// declaration so a predicate or domain in between adds no calls.
func bodyOf(lines []string) string {
	for i, line := range lines {
		if reTopDecl.MatchString(line) {
			return strings.Join(lines[:i], "\n")
		}
	}
	return strings.Join(lines, "\n")
}

// reaches reports whether f calls itself back, directly or through others.
func reaches(calls map[string][]string, f string) bool {
	seen := map[string]bool{}
	stack := append([]string{}, calls[f]...)
	for len(stack) > 0 {
		g := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if g == f {
			return true
		}
		if !seen[g] {
			seen[g] = true
			stack = append(stack, calls[g]...)
		}
	}
	return false
}

var (
	reDeclHead = regexp.MustCompile(`(?m)^(method|function) (\w+)\(`)
	reCallee   = regexp.MustCompile(`\b(\w+)\(`)
)

// methodHead is the clause lines of a method, up to the `{` that opens
// its body. Reaching the next declaration first means it has none:
// searching on would find another declaration's body.
func methodHead(rest string) ([]string, bool) {
	lines := strings.Split(rest, "\n")
	for i, line := range lines {
		if strings.HasPrefix(line, "{") {
			return lines[:i], true
		}
		if reTopDecl.MatchString(line) {
			return nil, false
		}
	}
	return nil, false
}

var reTopDecl = regexp.MustCompile(`^(method|function|predicate|field|domain|define|adt)\b`)

const (
	oneStep       = "(no measure: terminates in one step)"
	noProof       = "NO TERMINATION PROOF (no decreases clause; proved only if it returns)"
	decreasesWild = "NO TERMINATION PROOF (decreases wildcard does not prove termination)"
	noBody        = "no body, so nothing checks it terminates (an assumed or external stub)"

	fnFlat      = "terminates (not recursive, no measure needed)"
	fnRecursive = "NO TERMINATION PROOF (recursive, no decreases clause; an unsound axiom if it does not terminate)"
)

// terminatesLine says, of every Viper method and function, what bounds
// it or that nothing does; bodiless functions are counted, not named.
func terminatesLine(m []string) string {
	if len(m) == 0 {
		return ""
	}
	return "TERMINATES (every Viper method and function), and what bounds the work: " +
		strings.Join(m, "; ")
}

// premisesLine separates a premise an oracle runs on the VM from
// one nothing checks. The prover assumes both; only the second is bare.
func premisesLine(checked, unchecked []string) string {
	var parts []string
	if len(checked) > 0 {
		parts = append(parts, "tested on the VM by an oracle (check-premises.sh): "+
			strings.Join(checked, ", "))
	}
	if len(unchecked) > 0 {
		parts = append(parts, "nothing checks them: "+strings.Join(unchecked, ", "))
	}
	if len(parts) == 0 {
		return ""
	}
	return "PREMISES (contracts the proof assumes): " + strings.Join(parts, "; ")
}

// readsLine splits READS the way premisesLine splits PREMISES: a read is
// tested only when an oracle quotes its shipped declaration.
func readsLine(reads, checked []string) string {
	var tested, unchecked []string
	for _, r := range reads {
		if slices.Contains(checked, r) {
			tested = append(tested, r)
		} else {
			unchecked = append(unchecked, r)
		}
	}
	var parts []string
	if len(tested) > 0 {
		parts = append(parts, "tested on the VM by an oracle (check-premises.sh): "+
			strings.Join(tested, ", "))
	}
	if len(unchecked) > 0 {
		parts = append(parts, "nothing checks them: "+strings.Join(unchecked, ", "))
	}
	if len(parts) == 0 {
		return ""
	}
	return "READS (assumed to be functions of their argument and nothing more): " +
		strings.Join(parts, "; ")
}

// noteStructGlobals gives a package-level variable of struct type a
// location even when nothing assigns it. A struct is a Ref wherever
// else it is stored, and the methods on it take one; leaving this as
// a nullary function returning the ADT passed a value where a
// reference was wanted.
func (t *translator) noteStructGlobals(vd *gnolang.ValueDecl) {
	if vd.Type == nil {
		return // `var x = f()`: no written type to read it off
	}
	// The DECLARATION's type, not the index: the index records where an
	// expression is used, and a declaration is not a use. A package-level
	// struct variable lives in a heap slot (globals().glob_x) and is never
	// copied by its declaration, so check struct-ness without refuseShared.
	if typ := t.ti.at(vd.Type.GetSpan()); typ != nil {
		if !isStructValue(typ) || t.adtFor(typ) == "" {
			return
		}
	} else if v := t.viperType(vd.Type); !strings.HasSuffix(v, "_v") {
		return
	}
	for _, name := range vd.NameExprs {
		// The state object is already written out by now, so one nothing
		// assigns gets its field through the late path, as a sibling's does.
		if _, seen := t.globals[string(name.Name)]; !seen {
			t.lateGlobalField(string(name.Name))
		}
	}
}

// lateGlobalField declares the package's state object and one field,
// after the body that needed them has already been translated. The
// ordinary path declares them up front from the file's own
// declarations; a package-level variable a SIBLING file declares is
// only discovered when a body reads it.
func (t *translator) lateGlobalField(name string) {
	const obj = "\x00globals"
	if !t.globalsDeclared && t.extern[obj] == "" {
		t.extern[obj] = "// The package's own state; see globals.go.\nfunction globals(): Ref\n"
		t.externOrder = append(t.externOrder, obj)
	}
	key := "\x00" + globalField(name)
	if t.extern[key] != "" {
		return
	}
	t.extern[key] = fmt.Sprintf("// %s, declared in another file of this package.\nfield %s: Ref\n",
		name, globalField(name))
	t.externOrder = append(t.externOrder, key)
	t.touchGlobal(name, false)
	t.globals[name] = "Ref"
}

// invariantReport is what a certificate records about a realm
// invariant: the clause, and the package state it covers. What it
// cannot reach matters as much -- an object held in a tree, an object
// two realms share, an object orphaned out of scope -- and no list
// here can name those, so the certificate carries the limit in words
// beside the clause.
func (t *translator) invariantReport() []string {
	covers := t.invariantGlobals()
	if len(covers) == 0 {
		covers = []string{"(nothing this model can name)"}
	}
	tail := "; not over anything held in a tree, shared with another realm, or orphaned"
	if t.tinv.treePred && len(t.invariantTrees()) > 0 {
		tail = "; a tree's balances through avl/ledger, not an object held in one, shared with another realm, or orphaned"
	}
	if len(t.tinv.objTrees) > 0 {
		var objs []string
		for _, m := range t.tinv.objModels {
			objs = append(objs, "*"+m.arg)
		}
		tail = "; over the " + strings.Join(objs, " and ") + " objects a tree holds, through avl/objects; not over one shared with another realm, or orphaned"
	}
	var out []string
	for _, inv := range t.invariants {
		if t.tinv.pkgPlaced[inv] {
			out = append(out, inv+" -- over "+strings.Join(covers, ", ")+tail)
		}
	}
	// A tree's balances and total are covered through avl/ledger's model;
	// an object held in one is still not.
	for _, inv := range t.tinv.invs {
		if inv.placed {
			out = append(out, fmt.Sprintf("%s(%s): %s -- over each %s an exported entry receives or returns; "+
				"not over an object held in a tree, shared with another realm, or orphaned", inv.typ, inv.binder, inv.clause, inv.typ))
		}
	}
	return out
}

// ---------- the reentrancy guard ----------

// A dynamic call makes the model forget whatever an exported function
// could reach, because that callee can call one. A realm that guards
// against re-entry has already ruled it out, and should get its
// invariant back:
//
//	// @ noreentry executing
//
// says `executing` is the latch. The claim is checked, not believed:
// the functions that set the latch protect what they touch, and every
// exported function that may WRITE a protected location has to require
// the latch clear, or the claim is refused. Writers of other state may
// stay unlatched (commondao's Vote does, on purpose); the model still
// forgets what they can change. That is
// the discipline r/nt/commondao enforces with a panic in
// enterExecute; stating it in the contract is what makes it provable
// rather than merely true.
//
// With the claim upheld, a function that sets the latch keeps the
// protected locations across its dynamic calls -- every door that
// writes one asks for the latch to be clear.

// reentryGuards returns the `// @ noreentry` latches a file declares.
func (t *translator) reentryGuards() []string {
	var out []string
	for i, line := range t.lines {
		if strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
			continue
		}
		rest, ok := strings.CutPrefix(strings.TrimSpace(line), "// @")
		if !ok {
			continue
		}
		if g, ok := strings.CutPrefix(strings.TrimSpace(rest), "noreentry "); ok {
			out = append(out, strings.TrimSpace(g))
			t.used[i] = true
		}
	}
	return out
}

// latchCheck is what a declared latch protects and whether it holds.
// The latched functions are those that may set it; the locations they
// hold or write are protected, and every exported writer of one must
// require the latch clear. A writer of other state need not: re-entry
// through it is allowed, and the model still forgets what it can change.
type latchCheck struct {
	guard      string
	badGuard   string   // reason the guard global itself cannot be trusted (exported/addressed)
	protects   []string // locations a latched function holds or writes
	open       []string // outside-reachable locations nothing protects
	unlatched  []string // exported functions that do not require the latch clear
	unverified []string // exported writers that rely on `requires !guard` without a runtime check
	offenders  []string // "<fn> writes <location>"
	latched    map[string]bool
}

func (l latchCheck) upheld() bool {
	return l.badGuard == "" && len(l.latched) > 0 && len(l.offenders) == 0
}

// requiresNegatedGlobal reports whether pres unconditionally requires
// `!globals().<field>` (or `globals().<field> == false`) as a top-level
// conjunct, rejecting disjunctions (`!executing || true`) and implications
// (`cond ==> !executing`).
func requiresNegatedGlobal(pres []string, field string) bool {
	target := "globals()." + field
	stripParens := func(s string) string {
		s = strings.TrimSpace(s)
		for len(s) > 1 && s[0] == '(' && parenClose(s, 0) == len(s)-1 {
			s = strings.TrimSpace(s[1 : len(s)-1])
		}
		return s
	}
	var matchConj func(expr string) bool
	matchConj = func(expr string) bool {
		expr = stripParens(expr)
		if expr == "" || conditionalTop(expr) || indexTopLevel(expr, "?") >= 0 {
			return false
		}
		if parts := splitClauseAt(expr, "&&"); len(parts) > 1 {
			for _, p := range parts {
				if matchConj(p) {
					return true
				}
			}
			return false
		}
		if rest, ok := strings.CutPrefix(expr, "!"); ok {
			return stripParens(rest) == target
		}
		if lhs, rhs, ok := strings.Cut(expr, "=="); ok {
			l, r := stripParens(lhs), stripParens(rhs)
			return (l == target && r == "false") || (l == "false" && r == target)
		}
		return false
	}
	for _, line := range pres {
		r, ok := strings.CutPrefix(strings.TrimSpace(line), "requires ")
		if !ok {
			continue
		}
		if matchConj(r) {
			return true
		}
	}
	return false
}

// isFullAccShare reports whether an acc(...) permission term grants a full
// write share (or an unknown/possibly-full permission expression), parsing the
// second argument at top-level parenthesis depth so commas inside `aloc(a, i)`
// never fool it into treating a full write permission as a read share.
func isFullAccShare(h string) bool {
	s := strings.TrimSpace(h)
	if !strings.HasPrefix(s, "acc(") || !strings.HasSuffix(s, ")") {
		return true
	}
	parts := splitClauseAt(s[4:len(s)-1], ",")
	if len(parts) < 2 {
		return true
	}
	perm := strings.TrimSpace(parts[1])
	switch perm {
	case "", "write", "1", "1/1":
		return true
	case "none", "wildcard":
		return false
	}
	// Fractional literal n/d: read-only strictly when 0 <= n < d.
	if numS, denS, ok := strings.Cut(perm, "/"); ok {
		num, err1 := strconv.Atoi(strings.TrimSpace(numS))
		den, err2 := strconv.Atoi(strings.TrimSpace(denS))
		if err1 == nil && err2 == nil && den > 0 && num >= 0 && num < den {
			return false
		}
	}
	return true
}

// guardHolds checks one latch against what the first pass read out of
// the emitted Viper. A full share in a precondition is a write. Locations
// match by alias key (locKeys), as the havoc does, not by spelling.
func (t *translator) guardHolds(guard string, methods map[string]reentrantFn, outside map[string]bool, preds map[string][]string) latchCheck {
	guardField := globalField(guard)
	reach := reachableKeys(outside, preds)
	keysOf := func(loc string) []string { return locKeys(loc, preds, map[string]bool{}) }
	reachable := func(loc string) bool {
		for _, k := range keysOf(loc) {
			if reach[k] {
				return true
			}
		}
		return false
	}
	// What a function holds (full shares only, for writes), and the
	// globals it may write: an assumed contract carries no acc term.
	held := func(name string, f reentrantFn, full bool) []string {
		var out []string
		for _, h := range f.held {
			if reachable(accLocation(h)) && (!full || isFullAccShare(h)) {
				out = append(out, accLocation(h))
			}
		}
		for g := range t.globalWrit[name] {
			if strings.HasPrefix(g, "\x00") {
				continue // a tree's predicate, not a location
			}
			out = append(out, globalLoc(g))
		}
		return uniq(out)
	}
	l := latchCheck{guard: guard, latched: map[string]bool{}}
	if token.IsExported(guard) {
		l.badGuard = guard + " is exported and may be cleared outside the package"
		return l
	}
	if t.globalAddressed[guard] || t.globalCell[guard] != "" {
		l.badGuard = guard + " has its address taken and may be cleared through a pointer"
		return l
	}
	protected, keys := map[string]bool{}, map[string]bool{}
	for name, f := range methods {
		if t.globalWrit[name][guard] || t.globalWrite[name][guard] {
			l.latched[name] = true
			for _, loc := range held(name, f, false) {
				protected[loc] = true
				for _, k := range keysOf(loc) {
					keys[k] = true
				}
			}
		}
	}
	guarded := func(loc string) bool {
		for _, k := range keysOf(loc) {
			if keys[k] {
				return true
			}
		}
		return false
	}
	for name, f := range methods {
		gno := t.gnoNames[name]
		if at := t.litDoors[name]; at != "" {
			gno = at
		} else if t.outside.calls[name] != "" {
			gno = t.outside.calls[name]
		} else if !t.isEntry(name) {
			continue
		}
		if requiresNegatedGlobal(f.pre, guardField) {
			// Check whether this entry actually enforces `guard` at runtime
			// before mutating protected state; a `// @ requires !guard`
			// comment alone does not stop an adversarial re-entering callee.
			writesGuarded := false
			for _, loc := range held(name, f, true) {
				if guarded(loc) {
					writesGuarded = true
					break
				}
			}
			if !writesGuarded {
				for g := range t.globalMut[name] {
					if !strings.HasPrefix(g, "\x00") && guarded(globalLoc(g)) {
						writesGuarded = true
						break
					}
				}
			}
			if writesGuarded && !t.entryEnforcesLatch(name, guard) {
				l.unverified = append(l.unverified, gno)
			}
			continue
		}
		l.unlatched = append(l.unlatched, gno)
		seenOff := map[string]bool{}
		for _, loc := range held(name, f, true) {
			if guarded(loc) && !seenOff[loc] {
				seenOff[loc] = true
				l.offenders = append(l.offenders, gno+" writes "+loc)
			}
		}
		for g := range t.globalMut[name] {
			if strings.HasPrefix(g, "\x00") {
				continue
			}
			loc := globalLoc(g)
			if guarded(loc) && !seenOff[loc] {
				seenOff[loc] = true
				l.offenders = append(l.offenders, gno+" writes "+loc)
			}
		}
	}
	for loc := range protected {
		l.protects = append(l.protects, loc)
		if who := t.outsideWriterOf(loc); who != "" || len(t.siblings) > 0 {
			does := " writes "
			if who == "" {
				who, does = "a file not checked in this run ("+t.siblingFiles()+")", " may write "
			}
			l.offenders = append(l.offenders, who+does+loc)
		}
	}
	// Open: an outside location some key of which no latched function holds.
	for loc := range outside {
		for _, k := range keysOf(loc) {
			if reach[k] && !keys[k] {
				l.open = append(l.open, loc)
				break
			}
		}
	}
	for _, xs := range [][]string{l.protects, l.open, l.unlatched, l.unverified, l.offenders} {
		sort.Strings(xs)
	}
	return l
}

// entryEnforcesLatch reports whether methodName checks the bool latch global
// `guard` at runtime (abruptly panicking or returning if `guard` is set)
// before executing any state-mutating statement, either directly or via a
// leading same-package guard helper (such as commondao's `enterExecute()`).
func (t *translator) entryEnforcesLatch(methodName, guard string) bool {
	if len(t.pkgFiles) == 0 || guard == "" {
		return false
	}
	fds := map[string]*gnolang.FuncDecl{}
	fdTI := map[*gnolang.FuncDecl]*typeIndex{}
	for i, fn := range t.pkgFiles {
		var ti *typeIndex
		if i < len(t.pkgTIs) {
			ti = t.pkgTIs[i]
		}
		for _, d := range fn.Decls {
			if fd, ok := d.(*gnolang.FuncDecl); ok && len(fd.Body) > 0 {
				fds[t.declName(fd)] = fd
				fdTI[fd] = ti
			}
		}
	}
	pkgShadows := func(name string) bool {
		if t.declared[name] || t.pkgVarNames[gnolang.Name(name)] {
			return true
		}
		if t.ti != nil && t.ti.pkg != nil && t.ti.pkg.Scope().Lookup(name) != nil {
			return true
		}
		return false
	}
	panicShadowed := pkgShadows("panic")
	fdShadows := func(fd *gnolang.FuncDecl, name string) bool {
		if fd == nil {
			return true
		}
		if fd.IsMethod && string(fd.Recv.Name) == name {
			return true
		}
		for _, f := range fd.Type.Params {
			if string(f.Name) == name {
				return true
			}
		}
		for _, f := range fd.Type.Results {
			if string(f.Name) == name {
				return true
			}
		}
		return false
	}
	isGuardCond := func(e gnolang.Expr, fd *gnolang.FuncDecl, negated bool) bool {
		if e == nil {
			return false
		}
		ti := fdTI[fd]
		switch x := e.(type) {
		case *gnolang.NameExpr:
			return !negated && string(x.Name) == guard
		case *gnolang.UnaryExpr:
			if x.Op == gnolang.NOT {
				if nm, ok := x.X.(*gnolang.NameExpr); ok {
					return negated && string(nm.Name) == guard
				}
			}
		case *gnolang.BinaryExpr:
			if x.Op == gnolang.EQL || x.Op == gnolang.NEQ {
				wantTrue := !negated
				if x.Op == gnolang.NEQ {
					wantTrue = !wantTrue
				}
				checkPair := func(a, b gnolang.Expr) bool {
					nm, ok := a.(*gnolang.NameExpr)
					if !ok || string(nm.Name) != guard {
						return false
					}
					lit, ok := b.(*gnolang.NameExpr)
					if !ok {
						return false
					}
					want := "false"
					if wantTrue {
						want = "true"
					}
					if string(lit.Name) != want || pkgShadows(want) || fdShadows(fd, want) {
						return false
					}
					if ti != nil && !ti.isUniverse(lit, want) {
						return false
					}
					return true
				}
				return checkPair(x.Left, x.Right) || checkPair(x.Right, x.Left)
			}
		default:
			unlisted(x, 0) // false: no check of the latch is seen here
		}
		return false
	}
	var isPureExpr func(e gnolang.Expr, ti *typeIndex) bool
	isPureExpr = func(e gnolang.Expr, ti *typeIndex) bool {
		if e == nil {
			return true
		}
		switch x := e.(type) {
		case *gnolang.BasicLitExpr, *gnolang.NameExpr:
			return true
		case *gnolang.UnaryExpr:
			return x.Op != gnolang.ARROW && isPureExpr(x.X, ti)
		case *gnolang.BinaryExpr:
			return isPureExpr(x.Left, ti) && isPureExpr(x.Right, ti)
		case *gnolang.SelectorExpr:
			return isPureExpr(x.X, ti)
		case *gnolang.CallExpr:
			// Allow read-only builtin realm frame queries such as `cur.IsCurrent()`
			// or `cur.Previous().Address()`, but never user-defined methods or
			// arbitrary function calls that could mutate state before the latch.
			if sel, ok := x.Func.(*gnolang.SelectorExpr); ok && len(x.Args) == 0 && isPureExpr(sel.X, ti) {
				if ti != nil {
					if rt := ti.at(sel.X.GetSpan()); isRealmType(rt) || isRuntimeRealmType(rt) {
						switch string(sel.Sel) {
						case "IsCurrent", "IsCode", "IsUser", "IsUserCall", "IsUserRun", "Address", "PkgPath", "Previous":
							return true
						}
					}
				}
			}
			return false
		default:
			unlisted(x, 0) // false: it may do anything
		}
		return false
	}
	var terminatesBody func(body gnolang.Body, fd *gnolang.FuncDecl, depth int) bool
	terminatesBody = func(body gnolang.Body, fd *gnolang.FuncDecl, depth int) bool {
		// Require a single unconditional abort statement so `goto`, `break`,
		// `continue`, local `panic := ...`, or preceding state writes can
		// never slip past the abort branch.
		if len(body) != 1 {
			return false
		}
		ti := fdTI[fd]
		switch s := body[0].(type) {
		case *gnolang.ReturnStmt:
			// A `return` inside a called helper (depth > 0) returns only to its
			// caller, NOT out of the exported entry — only `panic(...)` aborts
			// the entry from inside a helper.
			if depth != 0 {
				return false
			}
			for _, r := range s.Results {
				if !isPureExpr(r, ti) {
					return false
				}
			}
			return true
		case *gnolang.ExprStmt:
			if c, ok := s.X.(*gnolang.CallExpr); ok {
				if nm, ok := c.Func.(*gnolang.NameExpr); ok && string(nm.Name) == "panic" &&
					!panicShadowed && !fdShadows(fd, "panic") {
					for _, a := range c.Args {
						if !isPureExpr(a, ti) {
							return false
						}
					}
					return true
				}
			}
		case *gnolang.BlockStmt:
			return terminatesBody(s.Body, fd, depth)
		default:
			unlisted(s, 0) // false: the body may go on
		}
		return false
	}
	isPureGuardFunc := func(cfd *gnolang.FuncDecl) bool {
		if cfd == nil || len(cfd.Body) == 0 {
			return false
		}
		ti := fdTI[cfd]
		for _, st := range cfd.Body {
			ifs, ok := st.(*gnolang.IfStmt)
			if !ok || ifs.Init != nil || len(ifs.Else.Body) != 0 ||
				!isPureExpr(ifs.Cond, ti) || !terminatesBody(ifs.Then.Body, cfd, 1) {
				return false
			}
		}
		return true
	}
	var checkBody func(fd *gnolang.FuncDecl, depth int) bool
	checkBody = func(fd *gnolang.FuncDecl, depth int) bool {
		if fd == nil || depth > 4 || fdShadows(fd, guard) {
			return false
		}
		ti := fdTI[fd]
		for _, stmt := range fd.Body {
			switch s := stmt.(type) {
			case *gnolang.IfStmt:
				if s.Init == nil {
					if isGuardCond(s.Cond, fd, false) && terminatesBody(s.Then.Body, fd, depth) {
						return true
					}
					if isGuardCond(s.Cond, fd, true) && terminatesBody(s.Else.Body, fd, depth) {
						return true
					}
				}
				// Allow skipping a leading pure `if cond { panic(...) }` with no Else
				// (e.g. `if !cur.IsCurrent() { panic(...) }`).
				if s.Init == nil && len(s.Else.Body) == 0 && isPureExpr(s.Cond, ti) && terminatesBody(s.Then.Body, fd, depth) {
					continue
				}
				return false
			case *gnolang.ExprStmt:
				c, ok := s.X.(*gnolang.CallExpr)
				if !ok {
					return false
				}
				for _, a := range c.Args {
					if !isPureExpr(a, ti) {
						return false
					}
				}
				var callee string
				switch fn := c.Func.(type) {
				case *gnolang.NameExpr:
					if fdShadows(fd, string(fn.Name)) || (ti != nil && (ti.isLocalVar(fn.GetSpan()) || ti.isGlobal(fn.GetSpan()))) {
						return false
					}
					callee = ident(string(fn.Name))
				case *gnolang.SelectorExpr:
					callee = t.methodCallee(fn)
				default:
					unlisted(fn, 0) // no callee: false below
				}
				if callee == "" {
					return false
				}
				cfd := fds[callee]
				if cfd == nil {
					return false
				}
				if checkBody(cfd, depth+1) {
					return true
				}
				// Allow skipping a leading strictly pure guard helper (e.g.
				// `assertCurrent(cur)`) that only checks pure conditions and panics.
				if isPureGuardFunc(cfd) {
					continue
				}
				return false
			default:
				return false
			}
		}
		return false
	}
	return checkBody(fds[methodName], 0)
}

// line is the LATCH report: what the latch protects, and what it does
// not -- objects held in a tree are not modelled, so no latch covers them.
func (l latchCheck) line() string {
	if !l.upheld() {
		return fmt.Sprintf("LATCH %s: not upheld: %s", l.guard, l.why())
	}
	none := func(xs []string, empty string) string {
		if len(xs) == 0 {
			return empty
		}
		return strings.Join(xs, ", ")
	}
	open := "anything held in a tree or outside the model"
	if len(l.open) > 0 {
		open = strings.Join(l.open, ", ") + ", and " + open
	}
	return fmt.Sprintf("LATCH %s: upheld; protects: %s; not protected: %s; unlatched entry points: %s",
		l.guard, none(l.protects, "nothing this model names"), open, none(l.unlatched, "none"))
}

// why is the reason a latch is not upheld.
func (l latchCheck) why() string {
	if l.badGuard != "" {
		return l.badGuard
	}
	if len(l.latched) == 0 {
		return "nothing sets " + l.guard
	}
	return strings.Join(l.offenders, "; ") + " without requiring !" + l.guard
}

// touchGlobalsNamedIn records the globals a function's own annotations
// mention. A contract reads what it names, so it needs the permission
// even when the body never touches it.
// A parameter, receiver or result of that name hides the global there.
func (t *translator) touchGlobalsNamedIn(clauses []string, fd *gnolang.FuncDecl) {
	if t.inMethod == "" || len(t.globalOrder) == 0 {
		return
	}
	hidden := map[string]bool{}
	if fd.IsMethod {
		hidden[string(fd.Recv.Name)] = true
	}
	for _, f := range append(append(gnolang.FieldTypeExprs{}, fd.Type.Params...), fd.Type.Results...) {
		hidden[string(f.Name)] = true
	}
	read := readAll(clauses)
	for _, name := range t.globalOrder {
		if !hidden[name] && namesAny(read, name) {
			t.touchGlobal(name, false)
		}
	}
}

// noteGlobalPathsNamedIn records the literal-indexed element-field paths a
// function's own annotations read, with the read share a contract needs.
// The body walk sees them, but the clauses themselves are not walked for
// paths, only for the globals they name.
func (t *translator) noteGlobalPathsNamedIn(clauses []string, fd *gnolang.FuncDecl, sc *specScope) {
	if t.inMethod == "" || len(t.globalOrder) == 0 || t.ti == nil || t.ti.pkg == nil {
		return
	}
	hidden := map[string]bool{}
	if fd.IsMethod {
		hidden[string(fd.Recv.Name)] = true
	}
	for _, f := range append(append(gnolang.FieldTypeExprs{}, fd.Type.Params...), fd.Type.Results...) {
		hidden[string(f.Name)] = true
	}
	for _, clause := range clauses {
		rest := strings.TrimSpace(clause)
		if _, raw := cutSpecKW(rest, "raw"); raw {
			continue
		}
		expr := ""
		for _, kw := range []string{"requires", "ensures", "preserves", "decreases"} {
			if e, ok := cutSpecKW(rest, kw); ok {
				expr = e
				break
			}
		}
		if expr == "" {
			continue
		}
		t.noteGlobalPathsInSpec(expr, sc, hidden)
	}
}

// noteGlobalPathsInSpec walks one contract expression for global element
// paths g[k].f with a literal k, and records each field path as a read.
func (t *translator) noteGlobalPathsInSpec(src string, sc *specScope, hidden map[string]bool) {
	_ = visitPromise(src, func(n ast.Node, bound map[string]bool) bool { // unreadable: specClause says so
		sel, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		own := maps.Clone(hidden)
		maps.Copy(own, bound)
		name, idx, ok := t.literalElemGlobalSpec(sel.X, sc, own)
		if !ok {
			return true
		}
		s := &specTrans{t: t, sc: sc}
		// A value-struct field is an ADT destructor, not a heap field: the
		// path term ends at the heap field that holds the value itself. The
		// inner selector visit records that field.
		if base := s.typeOfSpec(sel.X); base != nil && isStructValue(base) {
			return true
		}
		loc := s.expr(sel)
		if s.err != "" || loc == "false" {
			return true
		}
		t.noteGlobalPathTerm(name, loc, false, idx)
		return true
	})
}

// literalElemGlobalSpec is literalElemGlobal for a clause AST: g[k].f with a
// literal k on a package array of pointer-to-struct elements.
func (t *translator) literalElemGlobalSpec(e ast.Expr, sc *specScope, hidden map[string]bool) (name, idx string, ok bool) {
	if t.ti == nil || t.ti.pkg == nil {
		return "", "", false
	}
	var index ast.Expr
	for {
		switch x := e.(type) {
		case *ast.SelectorExpr:
			e = x.X
		case *ast.IndexExpr:
			if index != nil {
				return "", "", false // only the root index is allowed
			}
			index = x.Index
			e = x.X
		case *ast.Ident:
			if index == nil || hidden[x.Name] {
				return "", "", false
			}
			if _, local := sc.names[x.Name]; local {
				return "", "", false
			}
			if _, written := t.globals[x.Name]; !written {
				return "", "", false
			}
			lit, ok := literalIndexAST(index)
			if !ok {
				return "", "", false
			}
			v, ok := t.ti.pkg.Scope().Lookup(x.Name).(*types.Var)
			if !ok {
				return "", "", false
			}
			arr, ok := v.Type().Underlying().(*types.Array)
			if !ok {
				return "", "", false
			}
			ptr, ok := arr.Elem().(*types.Pointer)
			if !ok || !isStructValue(ptr.Elem()) {
				return "", "", false
			}
			return x.Name, lit, true
		default:
			return "", "", false
		}
	}
}

// literalIndexAST renders a literal integer index in a clause, or reports it
// is not one.
func literalIndexAST(e ast.Expr) (string, bool) {
	bl, ok := e.(*ast.BasicLit)
	if !ok {
		return "", false
	}
	v := constant.MakeFromLiteral(bl.Value, bl.Kind, 0)
	if v.Kind() != constant.Int {
		return "", false
	}
	return v.ExactString(), true
}

// refuseSliceGlobalElem refuses a write to an element of a package-level
// slice: no clause grants its backing array, so it could only ever fail
// for permission, and a refusal names why.
func (t *translator) refuseSliceGlobalElem(l gnolang.Expr) bool {
	ix, ok := l.(*gnolang.IndexExpr)
	if !ok || t.ti == nil || t.ti.pkg == nil {
		return false
	}
	name, ok := ix.X.(*gnolang.NameExpr)
	if !ok || t.locals[string(name.Name)] {
		return false
	}
	v, ok := t.ti.pkg.Scope().Lookup(string(name.Name)).(*types.Var)
	if !ok {
		return false
	}
	if _, isSlice := v.Type().Underlying().(*types.Slice); !isSlice {
		return false
	}
	t.errorf(l.GetSpan(), "writing an element of the package-level slice %s is unsupported: no clause grants its backing array", name.Name)
	return true
}

// ---------- type invariants, and trees an invariant names ----------

// A type invariant is written once, on the type, naming its binder:
//
//	// @ invariant PrivateLedger(led): led.totalSupply == sum(led.balances)
//
// (`PrivateLedger:` binds the one name that selects its fields, and is
// refused when that is ambiguous or a package-level name). It is owed by
// every exported entry that receives or returns a T: assumed on a T it
// receives and owed on it at exit, owed on a T it returns. Each is granted
// the fields the clause reads, and an avl.Tree field's predicate, at its
// share: whole where it may write it (or a method it calls on the T may),
// a half where it only reads.

type typeInv struct {
	typ, binder, clause string
	line                int
	placed, tried       bool
}

type treeInvState struct {
	invs        []typeInv
	boxed       []boxed                      // what the package hands on
	pkgPlaced   map[string]bool              // package invariant -> an exported function owes it
	writes      map[string]map[string]bool   // slotKey(method, name) -> fields, treeKey(f), "*" it may write
	recvOf      map[string]string            // method on an invariant type -> its receiver name
	author      map[string]string            // method -> its own annotations, raw
	treePred    bool                         // a module in use declares predicate Tree
	objT        string                       // the value type avl/objects is instantiated over
	objModels   []*objModel                  // every `use "avl/objects" T` model
	objTrees    map[string]*objModel         // package trees the spec names through obj/has/keyOf
	mapStruct   string                       // `use "avl/map" S`: S's avl.Tree fields are maps
	mapPtrField string                       // the one *avl.Tree field the alias guard accepted
	pkgMap      bool                         // `use "avl/pkgmap"`: package-level trees are value maps
	boundOf     map[string]string            // method -> the objects quantifier's variable, when k is taken
	fdOf        map[string]*gnolang.FuncDecl // method -> its declaration, for a call site's ghost arguments
}

var (
	typeInvRe = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_]*)(?:\(\s*([A-Za-z_][A-Za-z0-9_]*)\s*\))?\s*:\s+(\S.*)$`)
)

// treeKey marks a tree's predicate, not its field, in a write set.
func treeKey(name string) string { return "\x00tree " + name }

func slotKey(method, name string) string { return method + "\x00" + name }

func lineSpan(line int) gnolang.Span {
	return gnolang.Span{Pos: gnolang.Pos{Line: line}}
}

// isAvlTree reports whether typ is avl.Tree or *avl.Tree.
func isAvlTree(typ types.Type) bool {
	if p, ok := typ.(*types.Pointer); ok {
		typ = p.Elem()
	}
	n, ok := typ.(*types.Named)
	return ok && n.Obj().Name() == "Tree" && n.Obj().Pkg() != nil && avlPathRe.MatchString(n.Obj().Pkg().Path())
}

// isBPTree reports whether typ is bptree.BPTree or *bptree.BPTree.
func isBPTree(typ types.Type) bool {
	if p, ok := typ.(*types.Pointer); ok {
		typ = p.Elem()
	}
	n, ok := typ.(*types.Named)
	return ok && n.Obj().Name() == "BPTree" && n.Obj().Pkg() != nil && bptreePathRe.MatchString(n.Obj().Pkg().Path())
}

// structNamed is the struct type this package declares under name.
func (t *translator) structNamed(name string) *types.Struct {
	if t.ti == nil || t.ti.pkg == nil {
		return nil
	}
	tn, ok := t.ti.pkg.Scope().Lookup(name).(*types.TypeName)
	if !ok {
		return nil
	}
	st, _ := tn.Type().Underlying().(*types.Struct)
	return st
}

func fieldNamed(st *types.Struct, name string) *types.Var {
	for i := 0; i < st.NumFields(); i++ {
		if st.Field(i).Name() == name {
			return st.Field(i)
		}
	}
	return nil
}

// packageLevel reports whether name is declared at package or universe scope.
func (t *translator) packageLevel(name string) bool {
	return (t.ti != nil && t.ti.pkg != nil && t.ti.pkg.Scope().Lookup(name) != nil) || types.Universe.Lookup(name) != nil
}

// noteTypeInv records `T(r): clause` or `T: clause`, or refuses it by name.
func (t *translator) noteTypeInv(typ, binder, clause string, line int) {
	head := typ + ":"
	if binder != "" {
		head = typ + "(" + binder + "):"
	}
	refuse := func(why string, args ...any) {
		t.errorf(lineSpan(line), "unsupported: the invariant `%s %s`, because %s", head, clause, fmt.Sprintf(why, args...))
	}
	st := t.structNamed(typ)
	if st == nil {
		refuse("%s is not a struct type this package declares", typ)
		return
	}
	if err := visitPromise(clause, func(ast.Node, map[string]bool) bool { return true }); err != nil {
		refuse("cannot parse type invariant expression: %v", err)
		return
	}
	selecting := selectors(clause, st)
	if binder == "" {
		if len(selecting) != 1 {
			refuse("%d names select a field of %s, so the binder is not clear: write %s(r):", len(selecting), typ, typ)
			return
		}
		binder = selecting[0]
	}
	if t.packageLevel(binder) {
		refuse("its binder %s names a package-level declaration: write %s(r): with a fresh name", binder, typ)
		return
	}
	if !slices.Contains(selecting, binder) {
		refuse("it reads no field of %s through %s", typ, binder)
		return
	}
	var badMsg string
	callFuns2 := map[ast.Expr]bool{}
	_ = visitPromise(clause, func(n ast.Node, _ map[string]bool) bool {
		if badMsg != "" {
			return false
		}
		if call, ok := n.(*ast.CallExpr); ok {
			callFuns2[call.Fun] = true
			return true
		}
		sel, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		base := bareValue(sel.X)
		if id, ok := base.(*ast.Ident); ok && id.Name == binder {
			if f := fieldNamed(st, sel.Sel.Name); f != nil && f.Exported() {
				badMsg = fmt.Sprintf("it reads the exported field %s, which code outside the package may write at any time", sel.Sel.Name)
				return false
			}
		}
		if inner, ok := base.(*ast.SelectorExpr); ok {
			if id, ok := bareValue(inner.X).(*ast.Ident); ok && id.Name == binder {
				// A method of a basic-typed field (r.owner.IsValid()) is a function
				// of the field's value and reads no further location.
				if f := fieldNamed(st, inner.Sel.Name); callFuns2[sel] && f != nil && isBasicValue(f.Type()) {
					return true
				}
				badMsg = fmt.Sprintf("it reads %s.%s.%s, a field of a field, and only the T's own fields are granted", binder, inner.Sel.Name, sel.Sel.Name)
				return false
			}
		}
		return true
	})
	if badMsg != "" {
		refuse("%s", badMsg)
		return
	}
	if inv := (typeInv{typ: typ, binder: binder, clause: clause, line: line}); !t.dropInvs[inv.key()] {
		t.tinv.invs = append(t.tinv.invs, inv)
	}
}

// invariantTrees are the package-level trees a package invariant names.
func (t *translator) invariantTrees() map[string]bool {
	out := map[string]bool{}
	if t.ti == nil || t.ti.pkg == nil {
		return out
	}
	invs := readAll(t.invariants)
	for _, name := range t.ti.pkg.Scope().Names() {
		v, ok := t.ti.pkg.Scope().Lookup(name).(*types.Var)
		if ok && isAvlTree(v.Type()) && namesAny(invs, name) {
			out[name] = true
		}
	}
	return out
}

// noteInvariantTrees gives each package variable an invariant names a
// location, so the clause names the field the body writes and a tree's
// globals clause can carry its predicate.
func (t *translator) noteInvariantTrees() {
	if t.ti == nil || t.ti.pkg == nil {
		return
	}
	var clauses []string
	clauses = append(clauses, t.invariants...)
	for _, inv := range t.tinv.invs {
		clauses = append(clauses, inv.clause)
	}
	read := readAll(clauses)
	for _, name := range t.ti.pkg.Scope().Names() {
		v, ok := t.ti.pkg.Scope().Lookup(name).(*types.Var)
		if _, seen := t.globals[name]; !ok || seen || !namesAny(read, name) {
			continue
		}
		t.noteGlobal(name, t.viperOf(v.Type()))
	}
}

// treeTerm is the predicate of an invariant's package tree, at the share
// the method needs; "" where none is due or the author wrote one.
func (t *translator) treeTerm(method, name string) string {
	if t.tinv.objTrees[name] != nil {
		return ""
	}
	if !t.tinv.treePred || !t.invariantTrees()[name] ||
		regexp.MustCompile(`Tree\(\s*`+regexp.QuoteMeta(name)+`\s*\)`).MatchString(t.tinv.author[method]) {
		return ""
	}
	share := ", 1/2"
	if t.globalWrit[method][treeKey(name)] {
		share = ""
	}
	return "acc(Tree(" + globalLoc(name) + ")" + share + ")"
}

// markTreeGlobalWrites notes a call that needs a package tree whole.
func (t *translator) markTreeGlobalWrites(fd *gnolang.FuncDecl, method string, trees map[string]bool) {
	if len(trees) == 0 || fd.Body == nil {
		return
	}
	gnolang.Transcribe(fd, func(ns []gnolang.Node, ftyp gnolang.TransField, index int,
		n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
		x, ok := n.(*gnolang.NameExpr)
		if stage != gnolang.TRANS_ENTER || !ok || !trees[string(x.Name)] || !t.ti.isGlobal(x.GetSpan()) || len(ns) < 2 {
			return n, gnolang.TRANS_CONTINUE
		}
		if sel, ok := ns[len(ns)-1].(*gnolang.SelectorExpr); ok && sel.X == x && t.tinv.objTrees[string(x.Name)] != nil {
			if call, ok := ns[len(ns)-2].(*gnolang.CallExpr); !ok || call.Func != sel || (sel.Sel != "Set" && sel.Sel != "Remove") {
				return n, gnolang.TRANS_CONTINUE
			}
		} else if sel, ok := ns[len(ns)-1].(*gnolang.SelectorExpr); ok && sel.X == x {
			if call, ok := ns[len(ns)-2].(*gnolang.CallExpr); !ok || call.Func != sel || t.readShare[t.methodCallee(sel)] {
				return n, gnolang.TRANS_CONTINUE
			}
		}
		if t.globalWrite[method] == nil {
			t.globalWrite[method] = map[string]bool{}
		}
		t.globalWrite[method][treeKey(string(x.Name))] = true
		return n, gnolang.TRANS_CONTINUE
	})
}

// invSlot is one T an entry receives (its receiver or a parameter) or
// returns, as its contract names it; bad says why no clause can go there.
type invSlot struct {
	name, typ, bad string
	ptr, out       bool
}

// invTypeOf resolves typ (through Go type aliases and one optional pointer) to
// a local type name in invTypes, reporting whether it was a pointer.
func (t *translator) invTypeOf(typ types.Type, invTypes map[string]bool) (base string, ptr bool, ok bool) {
	if typ == nil {
		return "", false, false
	}
	u := types.Unalias(typ)
	if p, isPtr := u.(*types.Pointer); isPtr {
		ptr = true
		u = types.Unalias(p.Elem())
	}
	if n, isNamed := u.(*types.Named); isNamed && n.Obj() != nil {
		if t.ti == nil || t.ti.pkg == nil || n.Obj().Pkg() == nil || n.Obj().Pkg() == t.ti.pkg {
			if invTypes[n.Obj().Name()] {
				return n.Obj().Name(), ptr, true
			}
		}
	}
	return "", false, false
}

// invSlots lists fd's slots of the given invariant types.
func (t *translator) invSlots(fd *gnolang.FuncDecl, invTypes map[string]bool) []invSlot {
	var out []invSlot
	add := func(name, ts string, goTyp types.Type, variadic, result bool, i int) {
		if strings.HasPrefix(ts, "...") {
			variadic = true
			ts = strings.TrimPrefix(ts, "...")
		}
		var base string
		var ptr, matched bool
		if goTyp != nil {
			checkTyp := goTyp
			if variadic {
				if sl, isSl := types.Unalias(checkTyp).(*types.Slice); isSl {
					checkTyp = sl.Elem()
				}
			}
			base, ptr, matched = t.invTypeOf(checkTyp, invTypes)
		}
		if !matched {
			base, ptr = strings.TrimPrefix(ts, "*"), strings.HasPrefix(ts, "*")
			matched = invTypes[base]
		}
		if !matched {
			return
		}
		s := invSlot{name: name, typ: base, ptr: ptr, out: result}
		switch {
		case variadic:
			s.bad = "it takes a variadic " + ts
		case result && name == "":
			s.name = fmt.Sprintf("res%d", i)
		case name == "" || name == "_":
			s.bad = "a " + ts + " it handles has no name to state it on"
		}
		out = append(out, s)
	}
	sig := t.signatureOf(fd)
	if fd.IsMethod {
		var recvTyp types.Type
		if sig != nil && sig.Recv() != nil {
			recvTyp = sig.Recv().Type()
		}
		add(string(fd.Recv.Name), gnoTypeString(fd.Recv.Type), recvTyp, false, false, 0)
	}
	for i, p := range fd.Type.Params {
		ts := gnoTypeString(p.Type)
		variadic := strings.HasPrefix(ts, "...")
		if sig != nil && sig.Variadic() && i == len(fd.Type.Params)-1 {
			variadic = true
			if !strings.HasPrefix(ts, "...") {
				ts = "..." + strings.TrimPrefix(ts, "[]")
			}
		}
		var paramTyp types.Type
		if sig != nil && i < sig.Params().Len() {
			paramTyp = sig.Params().At(i).Type()
		}
		add(string(p.Name), ts, paramTyp, variadic, false, 0)
	}
	for i, r := range fd.Type.Results {
		var resTyp types.Type
		if sig != nil && i < sig.Results().Len() {
			resTyp = sig.Results().At(i).Type()
		}
		add(string(r.Name), gnoTypeString(r.Type), resTyp, false, true, i)
	}
	return out
}

func (t *translator) invTypes() map[string]bool {
	out := map[string]bool{}
	for _, inv := range t.tinv.invs {
		out[inv.typ] = true
	}
	return out
}

// findTreeWrites records, before the bodies are translated, what each
// entry may write of a T it receives, and of a package tree an invariant names.
func (t *translator) findTreeWrites(files []*gnolang.FileNode, srcs [][]string, tis []*typeIndex) {
	t.tinv.author = map[string]string{}
	t.tinv.writes = map[string]map[string]bool{}
	t.tinv.recvOf = map[string]string{}
	t.tinv.fdOf = map[string]*gnolang.FuncDecl{}
	t.refuseUnownedInvariants(files, tis)
	invTypes := t.invTypes()
	trees := t.invariantTrees()
	for n := range t.tinv.objTrees {
		trees[n] = true
	}
	if len(invTypes) == 0 && len(trees) == 0 {
		return
	}
	calls := map[string][]string{}
	for i, fn := range files {
		t.lines, t.ti = srcs[i], tis[i]
		for _, d := range fn.Decls {
			fd, ok := d.(*gnolang.FuncDecl)
			if !ok {
				continue
			}
			name := t.declName(fd)
			t.tinv.author[name] = strings.Join(t.annotationsAbove(fd.GetSpan().Pos.Line), "\n")
			t.markTreeGlobalWrites(fd, name, trees)
			t.markObjectWrites(fd, name)
			t.noteBound(fd, name)
			t.tinv.fdOf[name] = fd
			if fd.IsMethod {
				recvMatched := invTypes[strings.TrimPrefix(gnoTypeString(fd.Recv.Type), "*")]
				if !recvMatched {
					if sig := t.signatureOf(fd); sig != nil && sig.Recv() != nil {
						_, _, recvMatched = t.invTypeOf(sig.Recv().Type(), invTypes)
					}
				}
				if recvMatched {
					t.tinv.recvOf[name] = string(fd.Recv.Name)
				}
			}
			for _, s := range t.invSlots(fd, invTypes) {
				if !s.out && s.bad == "" {
					k := slotKey(name, s.name)
					t.tinv.writes[k], calls[k] = t.slotWrites(fd, s.name, t.structNamed(s.typ))
				}
			}
		}
	}
	for changed := true; changed; {
		changed = false
		for k, cs := range calls {
			for _, c := range cs {
				for w := range t.tinv.writes[slotKey(c, t.tinv.recvOf[c])] {
					if !t.tinv.writes[k][w] {
						t.tinv.writes[k][w], changed = true, true
					}
				}
			}
		}
	}
}

// slotWrites is what fd writes directly of the T named name, and the
// methods it calls on it. A T used other than through a field or a method
// call may be written anywhere: "*".
func (t *translator) slotWrites(fd *gnolang.FuncDecl, name string, st *types.Struct) (map[string]bool, []string) {
	w := map[string]bool{}
	var calls []string
	if fd.Body == nil || st == nil {
		return w, nil
	}
	gnolang.Transcribe(fd, func(ns []gnolang.Node, ftyp gnolang.TransField, index int,
		n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
		x, ok := n.(*gnolang.NameExpr)
		if stage != gnolang.TRANS_ENTER || !ok || string(x.Name) != name || len(ns) < 2 {
			return n, gnolang.TRANS_CONTINUE
		}
		sel, ok := ns[len(ns)-1].(*gnolang.SelectorExpr)
		if !ok || sel.X != x {
			w["*"] = true
			return n, gnolang.TRANS_CONTINUE
		}
		f := string(sel.Sel)
		if fieldNamed(st, f) == nil {
			if call, ok := ns[len(ns)-2].(*gnolang.CallExpr); ok && call.Func == sel {
				calls = append(calls, t.methodCallee(sel))
			} else {
				w["*"] = true // a method value: who knows what it is run with
			}
			return n, gnolang.TRANS_CONTINUE
		}
		// Climb the place sel heads (x.f.g, x.f[k], *x.f) to what uses it.
		var top gnolang.Node = sel
		k := len(ns) - 2
		for ; k >= 0; k-- {
			switch a := ns[k].(type) {
			case *gnolang.SelectorExpr:
				if a.X == top {
					top = a
					continue
				}
			case *gnolang.IndexExpr:
				if a.X == top {
					top = a
					continue
				}
			case *gnolang.StarExpr:
				if a.X == top {
					top = a
					continue
				}
			default:
				unlisted(a, 0) // it uses the place, and is judged below
			}
			break
		}
		if k < 0 {
			return n, gnolang.TRANS_CONTINUE
		}
		switch a := ns[k].(type) {
		case *gnolang.AssignStmt:
			for _, l := range a.Lhs {
				if l == top {
					w[f] = true
				}
			}
		case *gnolang.IncDecStmt:
			w[f] = true
		case *gnolang.RangeStmt:
			if a.Key == top || a.Value == top {
				w[f] = true
			}
		case *gnolang.SliceExpr:
			if a.X == top && t.isArrayExpr(a.X) { // a second name for the array
				w[f] = true
			}
		case *gnolang.RefExpr:
			w[f], w[treeKey(f)] = true, true
		case *gnolang.CallExpr:
			m, isSel := top.(*gnolang.SelectorExpr)
			switch {
			case a.Func == top && isSel && m.X == sel:
				if !t.readShare[t.methodCallee(m)] {
					w[treeKey(f)] = true
				}
			case a.Func == top:
				w[f] = true
			default:
				w[f], w[treeKey(f)] = true, true // handed on
			}
		case *gnolang.IndexExpr, *gnolang.TypeAssertExpr: // an index, or a copy of what the field holds
		default:
			unlisted(a, kWrites|kLeads) // the rest reads the field's value
		}
		return n, gnolang.TRANS_CONTINUE
	})
	return w, calls
}

// authorSides splits a method's own clauses into requires and ensures.
func (t *translator) authorSides(method string) (req, ens string) {
	var r, e []string
	for _, l := range strings.Split(t.tinv.author[method], "\n") {
		switch {
		case strings.HasPrefix(l, "requires"):
			r = append(r, l)
		case strings.HasPrefix(l, "ensures"):
			e = append(e, l)
		}
	}
	return strings.Join(r, "\n"), strings.Join(e, "\n")
}

// typeInvGrants is the permission one slot needs to state its clauses, as
// Gno spec terms, and that each field it only reads keeps its value (none
// where a dynamic call may re-enter and change it). A permission the author
// grants is left to the author; one granted on one side only is refused.
func (t *translator) typeInvGrants(method string, fd *gnolang.FuncDecl, s invSlot, clauses []string) (grants, frames []string, asym string) {
	st := t.structNamed(s.typ)
	if st == nil {
		return nil, nil, ""
	}
	req, ens := t.authorSides(method)
	joined := strings.Join(clauses, "\n")
	contractText := req + "\n" + ens
	written := t.tinv.writes[slotKey(method, s.name)]
	bodyFields := map[string]bool{}
	if fd != nil && !s.out {
		gnolang.Transcribe(fd, func(ns []gnolang.Node, ftype gnolang.TransField, index int, n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
			if stage == gnolang.TRANS_ENTER {
				if sel, ok := n.(*gnolang.SelectorExpr); ok {
					if nm, ok := sel.X.(*gnolang.NameExpr); ok && string(nm.Name) == s.name {
						bodyFields[string(sel.Sel)] = true
					}
				}
			}
			return n, gnolang.TRANS_CONTINUE
		})
	}
	share := func(key string) string {
		if s.out || written["*"] || written[key] {
			return ""
		}
		return ", 1/2"
	}
	reentered := len(t.reentrantHavoc[method]) > 0
	// authored reports whether the author grants it; asym is set when one side only.
	authored := func(re *regexp.Regexp, what string) bool {
		r, e := re.MatchString(req), re.MatchString(ens)
		if !s.out && r != e {
			asym = "the author grants " + what + " on one side of the contract only"
		}
		return e || (!s.out && r)
	}
	for i := 0; i < st.NumFields(); i++ {
		f := st.Field(i).Name()
		loc := regexp.QuoteMeta(s.name + "." + f)
		mentionedInInv := regexp.MustCompile(`\b` + loc + `\b`).MatchString(joined)
		mentionedInContract := regexp.MustCompile(`\b`+loc+`\b`).MatchString(contractText) ||
			(s.out && s.name == "res0" && regexp.MustCompile(`\bresult\.`+regexp.QuoteMeta(f)+`\b`).MatchString(contractText))
		touchedInBody := bodyFields[f] || written[f]
		if !mentionedInInv && !mentionedInContract && !touchedInBody {
			continue
		}
		// The author may spell the grant owns/reads, and the result `result`.
		at := loc
		if s.out && s.name == "res0" {
			at = "(?:" + loc + "|result\\." + regexp.QuoteMeta(f) + ")"
		}
		fieldAuthored := authored(regexp.MustCompile(`\b(?:acc|owns|reads)\(\s*`+at+`\b`), "acc("+s.name+"."+f+")")
		if s.ptr && !fieldAuthored {
			grants = append(grants, "acc("+s.name+"."+f+share(f)+")")
			if share(f) != "" && !reentered {
				frame := s.name + "." + f + " == old(" + s.name + "." + f + ")"
				if isStructValue(st.Field(i).Type()) {
					frame = samePlace + "(" + s.name + "." + f + ")"
				}
				frames = append(frames, frame)
			}
		}
		pred := "Tree"
		if s.typ == t.tinv.mapStruct && isAvlTree(st.Field(i).Type()) {
			pred = "MapTree"
		}
		if (t.tinv.treePred || pred == "MapTree") && isAvlTree(st.Field(i).Type()) &&
			(mentionedInInv || touchedInBody || !fieldAuthored) &&
			!authored(regexp.MustCompile(`\b`+pred+`\(\s*`+at+`\s*\)`), pred+"("+s.name+"."+f+")") {
			grants = append(grants, "acc("+pred+"("+s.name+"."+f+")"+share(treeKey(f))+")")
		}
	}
	return grants, frames, asym
}

// typeInvClauses places the type invariants on every T an exported entry
// receives or returns: the grants, which go before the author's clauses,
// and the clauses, after them. One it cannot place is refused by name.
func (t *translator) typeInvClauses(fd *gnolang.FuncDecl, scope *specScope) (pre, post []string) {
	if len(t.tinv.invs) == 0 {
		return nil, nil
	}
	method, who := t.declName(fd), gnoDisplayName(fd)
	for _, s := range t.invSlots(fd, t.invTypes()) {
		var clauses []string
		var idx []int
		for i := range t.tinv.invs {
			inv := &t.tinv.invs[i]
			if inv.typ != s.typ {
				continue
			}
			inv.tried = true
			refuse := func(why string, args ...any) {
				t.errorf(fd.GetSpan(), "unsupported in %s: the invariant `%s(%s): %s`, because %s", who, inv.typ, inv.binder, inv.clause, fmt.Sprintf(why, args...))
			}
			if s.bad != "" {
				refuse("%s", s.bad)
				continue
			}
			p := readPromise(inv.clause)
			names, captured := p.names, ""
			for _, n := range slices.Sorted(maps.Keys(names)) {
				if _, hidden := scope.names[n]; hidden && n != inv.binder {
					captured = n
					break
				}
			}
			if captured != "" {
				refuse("it reads %s, which %s declares as its own", captured, who)
				continue
			}
			clause, ok := p.renamed(inv.binder, s.name)
			if !ok {
				refuse("it cannot be read for %s", s.name)
				continue
			}
			clauses, idx = append(clauses, clause), append(idx, i)
		}
		if len(clauses) == 0 {
			continue
		}
		grants, frames, asym := t.typeInvGrants(method, fd, s, clauses)
		if t.nopanicOn() && s.ptr && !s.out {
			// A grant to a *T's fields is a hidden ticket for row 6 (F1).
			for i := range grants {
				grants[i] = "(" + s.name + " != nil ==> " + grants[i] + ")"
			}
		} else if !t.nopanicOn() && s.ptr && !s.out && len(grants) > 0 && t.isEntryDecl(fd) {
			// An unguarded `requires acc(p.f)` from a type invariant assumes
			// `p != nil`: disclose it honestly on REQUIRES and certificates so
			// callers and downstream composed specs never treat nil as covered.
			cr := certRequire{Func: who, Clause: s.name + " != nil"}
			if !slices.Contains(t.typeInvNonNilReqs, cr) {
				t.typeInvNonNilReqs = append(t.typeInvNonNilReqs, cr)
			}
		}
		if asym != "" {
			t.errorf(fd.GetSpan(), "unsupported in %s: the invariant on %s, because %s", who, s.name, asym)
			continue
		}
		t.touchGlobalsNamedIn(clauses, fd)
		if s.ptr && !s.out {
			_, onlyIf := t.nopanicCond[t.inMethod]
			if (!t.nopanicOn() || onlyIf) && t.mayPanicMidway(fd, s) {
				t.notePremise(fmt.Sprintf("panics: %s does not panic after it writes to %s, or nobody recovers and uses %s again (`// @ nopanic` proves it)", who, s.name, s.name))
			}
			if t.litPanicsMidway(fd, s) {
				t.notePremise(fmt.Sprintf("panics: a function literal in %s does not panic after it writes to %s, or nobody recovers and uses %s again", who, s.name, s.name))
			}
		}
		guard := ""
		if s.out && s.ptr {
			guard = s.name + " != nil ==> "
		}
		if all := strings.Join(grants, " && "); all != "" && s.out {
			pre = append(pre, t.specClause("ensures "+guard+"("+all+")", scope, fd))
		} else if all != "" {
			pre = append(pre, t.specClause("requires "+all, scope, fd), t.specClause("ensures "+all, scope, fd))
		}
		// A nopanic *T may be called on nil: its clauses hold only on an object,
		// guarded after translation (a quantifier does not parse under ==>).
		inGuard := func(c string) string {
			if !t.nopanicOn() || !s.ptr || s.out {
				return c
			}
			lines := strings.Split(c, "\n")
			for i, l := range lines {
				kw, r, ok := strings.Cut(strings.TrimSpace(l), " ")
				if ok && (kw == "requires" || kw == "ensures") && strings.TrimSpace(r) != "" {
					lines[i] = l[:len(l)-len(strings.TrimLeft(l, " "))] + kw + " (" + s.name + " != null ==> (" + strings.TrimSpace(r) + "))"
				}
			}
			return strings.Join(lines, "\n")
		}
		if len(frames) > 0 {
			pre = append(pre, inGuard(t.specClause("ensures "+strings.Join(frames, " && "), scope, fd)))
		}
		for k, c := range clauses {
			var out []string
			if s.out {
				out = []string{t.specClause("ensures "+guard+"("+c+")", scope, fd)}
			} else {
				out = []string{inGuard(t.specClause("requires "+c, scope, fd)), inGuard(t.specClause("ensures "+c, scope, fd))}
			}
			if strings.TrimSpace(out[0]) == "" {
				t.errorf(fd.GetSpan(), "unsupported in %s: the invariant `%s: %s`, because it does not translate there", who, s.typ, c)
				continue
			}
			post = append(post, out...)
			t.tinv.invs[idx[k]].placed = true
		}
	}
	return pre, post
}

// typeInvAtCall is the type invariants on a non-entry's *T receiver and
// parameters, as a re-entrant call inside it owes and then assumes them.
func (t *translator) typeInvAtCall(fd *gnolang.FuncDecl, scope *specScope) []string {
	if len(t.tinv.invs) == 0 {
		return nil
	}
	var out []string
	for _, s := range t.invSlots(fd, t.invTypes()) {
		if s.out || !s.ptr || s.bad != "" {
			continue
		}
		for _, inv := range t.tinv.invs {
			if inv.typ != s.typ {
				continue
			}
			p := readPromise(inv.clause)
			clause, ok := p.renamed(inv.binder, s.name)
			if !ok {
				t.errorf(fd.GetSpan(), "unsupported in %s: the invariant `%s(%s): %s`, because it reads %s, which %s declares as its own",
					gnoDisplayName(fd), inv.typ, inv.binder, inv.clause, s.name, gnoDisplayName(fd))
				continue
			}
			c := t.packageClause("requires "+clause, scope, fd, s.name)
			if r, ok := strings.CutPrefix(strings.TrimSpace(c), "requires "); ok {
				r = strings.TrimSpace(r)
				if t.nopanicOn() {
					r = "(" + s.name + " != null ==> (" + r + "))"
				}
				out = append(out, r)
			}
		}
	}
	return out
}

// key names inv among the package's invariants.
func (inv typeInv) key() string { return inv.typ + "(" + inv.binder + "): " + inv.clause }

// refuseInv refuses an invariant every entry would otherwise assume: the
// package is translated again without it, or -partial would believe it.
func (t *translator) refuseInv(key, msg string) {
	t.errs = append(t.errs, msg)
	if t.refusedInvs == nil {
		t.refusedInvs = map[string]string{}
	}
	t.refusedInvs[key] = msg
}

// refuseUnplacedInvariants refuses an invariant nothing owes: one no
// exported entry carries is a claim nobody checks.
func (t *translator) refuseUnplacedInvariants() {
	if len(t.initNames) == 0 { // initGenesis adds an init where there is none
		for _, inv := range t.invariants {
			t.errs = append(t.errs, fmt.Sprintf("0: unsupported: the invariant `%s`, because nothing owes it when the package starts", inv))
		}
	}
	for _, inv := range t.tinv.invs {
		if !inv.tried {
			t.errorf(lineSpan(inv.line), "unsupported: the invariant `%s(%s): %s`, because no exported entry receives or returns a %s, so nothing owes it",
				inv.typ, inv.binder, inv.clause, inv.typ)
		}
	}
	for _, inv := range t.invariants {
		if _, tried := t.tinv.pkgPlaced[inv]; !tried {
			t.errs = append(t.errs, fmt.Sprintf("0: unsupported: the invariant `%s`, because no exported function owes it", inv))
		}
	}
}

// collectPackageConcreteTypes gathers every concrete (non-interface) type
// declared at package scope or constructed inside the translated files (local
// named types and anonymous composite types such as struct{ *Embed; c *T }).
// Used by ifaceCanHold to check whether any wrapper type reaching T can sit
// inside an interface value.
func (t *translator) collectPackageConcreteTypes(tis []*typeIndex) []types.Type {
	if t.ti == nil || t.ti.pkg == nil {
		return nil
	}
	var out []types.Type
	seenNamed := map[*types.Named]bool{}
	add := func(ty types.Type) {
		if ty == nil {
			return
		}
		ty = types.Unalias(ty)
		if ptr, ok := ty.(*types.Pointer); ok {
			ty = types.Unalias(ptr.Elem())
		}
		if ty == nil {
			return
		}
		if _, isIface := ty.Underlying().(*types.Interface); isIface {
			return
		}
		if _, isBasic := ty.Underlying().(*types.Basic); isBasic {
			if _, isNamed := ty.(*types.Named); !isNamed {
				return
			}
		}
		if n, ok := ty.(*types.Named); ok {
			if n.Obj().Pkg() != t.ti.pkg || seenNamed[n] {
				return
			}
			seenNamed[n] = true
			out = append(out, n)
			return
		}
		for _, existing := range out {
			if types.Identical(existing, ty) {
				return
			}
		}
		out = append(out, ty)
	}
	for _, name := range t.ti.pkg.Scope().Names() {
		if tn, ok := t.ti.pkg.Scope().Lookup(name).(*types.TypeName); ok {
			add(tn.Type())
		}
	}
	for _, ti := range tis {
		if ti == nil {
			continue
		}
		spans := make([][4]int, 0, len(ti.bySpan))
		for sp := range ti.bySpan {
			spans = append(spans, sp)
		}
		slices.SortFunc(spans, func(a, b [4]int) int {
			for k := 0; k < 4; k++ {
				if a[k] != b[k] {
					return a[k] - b[k]
				}
			}
			return 0
		})
		for _, sp := range spans {
			add(ti.bySpan[sp])
		}
	}
	return out
}

// typeReaches reports whether a value of type root can be or reach a value of
// the package type named typ (through pointers, structs, slices, arrays, maps,
// channels, or interfaces that can hold a type reaching typ).
func (t *translator) typeReaches(typ string, root types.Type, cands []types.Type, seen map[*types.Named]bool, seenIface map[*types.Interface]bool) bool {
	if root == nil {
		return false
	}
	unaliased := types.Unalias(root)
	if iface, ok := unaliased.Underlying().(*types.Interface); ok {
		return t.ifaceCanHold(typ, unaliased, iface, cands, seen, seenIface)
	}
	switch x := unaliased.(type) {
	case *types.Pointer:
		return t.typeReaches(typ, x.Elem(), cands, seen, seenIface)
	case *types.Named:
		if x.Obj().Pkg() != t.ti.pkg {
			return false // it cannot name ours: one gets in through an interface, a place of its own
		}
		if x.Obj().Name() == typ {
			return true
		}
		if seen[x] {
			return false
		}
		seen[x] = true
		if st, ok := x.Underlying().(*types.Struct); ok {
			for i := 0; i < st.NumFields(); i++ {
				if t.typeReaches(typ, st.Field(i).Type(), cands, seen, seenIface) {
					return true
				}
			}
			return false
		}
		return t.typeReaches(typ, x.Underlying(), cands, seen, seenIface)
	case *types.Struct:
		for i := 0; i < x.NumFields(); i++ {
			if t.typeReaches(typ, x.Field(i).Type(), cands, seen, seenIface) {
				return true
			}
		}
	case *types.Slice:
		return t.typeReaches(typ, x.Elem(), cands, seen, seenIface)
	case *types.Array:
		return t.typeReaches(typ, x.Elem(), cands, seen, seenIface)
	case *types.Map:
		return t.typeReaches(typ, x.Key(), cands, seen, seenIface) ||
			t.typeReaches(typ, x.Elem(), cands, seen, seenIface)
	case *types.Chan:
		return t.typeReaches(typ, x.Elem(), cands, seen, seenIface)
	case *types.Signature:
		if r := x.Recv(); r != nil && t.typeReaches(typ, r.Type(), cands, seen, seenIface) {
			return true
		}
		if ps := x.Params(); ps != nil {
			for i := 0; i < ps.Len(); i++ {
				if t.typeReaches(typ, ps.At(i).Type(), cands, seen, seenIface) {
					return true
				}
			}
		}
		if rs := x.Results(); rs != nil {
			for i := 0; i < rs.Len(); i++ {
				if t.typeReaches(typ, rs.At(i).Type(), cands, seen, seenIface) {
					return true
				}
			}
		}
	case *types.Basic:
	default:
		return true // a kind of type nobody has looked at
	}
	return false
}

// ifaceCanHold reports whether an interface type iface (excluding VM-sealed
// realm/runtime.Realm) can hold a value of the package type named typ (as T or
// *T) or any wrapper type in the package that reaches typ.
func (t *translator) ifaceCanHold(typ string, root types.Type, iface *types.Interface, cands []types.Type, seen map[*types.Named]bool, seenIface map[*types.Interface]bool) bool {
	if isRealmType(root) || isRuntimeRealmType(root) {
		return false
	}
	if t.ti == nil || t.ti.pkg == nil {
		return true
	}
	if iface.NumMethods() == 0 {
		return true
	}
	if seenIface[iface] {
		return false
	}
	seenIface[iface] = true
	obj := t.ti.pkg.Scope().Lookup(typ)
	if obj == nil {
		return true
	}
	named := obj.Type()
	if types.Implements(named, iface) || types.Implements(types.NewPointer(named), iface) {
		return true
	}
	for _, cand := range cands {
		if types.Implements(cand, iface) || types.Implements(types.NewPointer(cand), iface) {
			if t.typeReaches(typ, cand, cands, maps.Clone(seen), seenIface) {
				return true
			}
		}
	}
	return false
}

// isDirectNamedType reports whether ty (as T or *T) is the package type named typ.
func isDirectNamedType(ty types.Type, pkg *types.Package, typ string) bool {
	if ty == nil {
		return false
	}
	ty = types.Unalias(ty)
	if ptr, ok := ty.(*types.Pointer); ok {
		ty = types.Unalias(ptr.Elem())
	}
	n, ok := ty.(*types.Named)
	return ok && n.Obj().Pkg() == pkg && n.Obj().Name() == typ
}

// holderOf names where a T sits in typ other than as the direct slot: a
// field, an element, a map entry, or an interface (including `any` and
// universe/foreign interfaces like `error` or `fmt.Stringer`) that T, *T, or
// any wrapper type reaching T implements.
func (t *translator) holderOf(typ string, root types.Type, where string, direct bool, cands []types.Type, seen map[*types.Named]bool, seenIface map[*types.Interface]bool) string {
	if root == nil {
		return ""
	}
	unaliased := types.Unalias(root)
	if iface, ok := unaliased.Underlying().(*types.Interface); ok {
		if t.ifaceCanHold(typ, unaliased, iface, cands, seen, seenIface) {
			return where
		}
		return ""
	}
	switch x := unaliased.(type) {
	case *types.Pointer:
		if _, twice := x.Elem().Underlying().(*types.Pointer); twice {
			direct = false // what a **T points at owes nothing
		}
		return t.holderOf(typ, x.Elem(), where, direct, cands, seen, seenIface)
	case *types.Named:
		if x.Obj().Pkg() != t.ti.pkg {
			return ""
		}
		if x.Obj().Name() == typ && !direct {
			return where
		}
		if seen[x] {
			return ""
		}
		seen[x] = true
		st, ok := x.Underlying().(*types.Struct)
		if !ok {
			return t.holderOf(typ, x.Underlying(), where, false, cands, seen, seenIface)
		}
		for i := 0; i < st.NumFields(); i++ {
			if h := t.holderOf(typ, st.Field(i).Type(), x.Obj().Name()+"."+st.Field(i).Name(), false, cands, seen, seenIface); h != "" {
				return h
			}
		}
	case *types.Struct:
		for i := 0; i < x.NumFields(); i++ {
			if h := t.holderOf(typ, x.Field(i).Type(), where+"."+x.Field(i).Name(), false, cands, seen, seenIface); h != "" {
				return h
			}
		}
	case *types.Slice:
		return t.holderOf(typ, x.Elem(), where, false, cands, seen, seenIface)
	case *types.Array:
		return t.holderOf(typ, x.Elem(), where, false, cands, seen, seenIface)
	case *types.Map:
		if h := t.holderOf(typ, x.Key(), where, false, cands, seen, seenIface); h != "" {
			return h
		}
		return t.holderOf(typ, x.Elem(), where, false, cands, seen, seenIface)
	case *types.Chan:
		return t.holderOf(typ, x.Elem(), where, false, cands, seen, seenIface)
	case *types.Signature:
		if r := x.Recv(); r != nil {
			if h := t.holderOf(typ, r.Type(), where, false, cands, seen, seenIface); h != "" {
				return h
			}
		}
		if ps := x.Params(); ps != nil {
			for i := 0; i < ps.Len(); i++ {
				if h := t.holderOf(typ, ps.At(i).Type(), where, false, cands, seen, seenIface); h != "" {
					return h
				}
			}
		}
		if rs := x.Results(); rs != nil {
			for i := 0; i < rs.Len(); i++ {
				if h := t.holderOf(typ, rs.At(i).Type(), where, false, cands, seen, seenIface); h != "" {
					return h
				}
			}
		}
	}
	return ""
}

// refuseUnownedInvariants refuses a type invariant some exported entry can
// break while owing nothing: a T held other than as a direct receiver,
// parameter or result (a field, an element, a package variable), or a
// package variable the clause reads that an exported entry writes.
func (t *translator) refuseUnownedInvariants(files []*gnolang.FileNode, tis []*typeIndex) {
	if len(t.tinv.invs) == 0 || t.ti == nil || t.ti.pkg == nil {
		return
	}
	cands := t.collectPackageConcreteTypes(tis)
	type root struct {
		typ      types.Type
		where    string
		direct   bool
		variadic bool
	}
	var roots []root
	exportedDecl := map[string]string{}
	for _, name := range t.ti.pkg.Scope().Names() {
		if v, ok := t.ti.pkg.Scope().Lookup(name).(*types.Var); ok {
			roots = append(roots, root{v.Type(), "the package variable " + name, false, false})
		}
	}
	for i, fn := range files {
		t.ti = tis[i]
		for _, d := range fn.Decls {
			fd, ok := d.(*gnolang.FuncDecl)
			if !ok || !t.isEntryDecl(fd) {
				continue
			}
			who := gnoDisplayName(fd)
			exportedDecl[t.declName(fd)] = who
			sig := t.signatureOf(fd)
			if sig == nil {
				continue
			}
			if r := sig.Recv(); r != nil {
				roots = append(roots, root{r.Type(), "the receiver of " + who, true, false})
			}
			for k := 0; k < sig.Params().Len(); k++ {
				p := sig.Params().At(k)
				isVar := sig.Variadic() && k == sig.Params().Len()-1
				roots = append(roots, root{p.Type(), "the parameter " + p.Name() + " of " + who, true, isVar})
			}
			for k := 0; k < sig.Results().Len(); k++ {
				roots = append(roots, root{sig.Results().At(k).Type(), "a result of " + who, true, false})
			}
		}
	}
	kept := t.tinv.invs[:0]
	for _, inv := range t.tinv.invs {
		refuse := func(why string, args ...any) {
			t.errorf(lineSpan(inv.line), "unsupported: the invariant `%s(%s): %s`, because %s", inv.typ, inv.binder, inv.clause, fmt.Sprintf(why, args...))
		}
		holder := ""
		for _, r := range roots {
			if r.variadic {
				if sl, ok := r.typ.(*types.Slice); ok && isDirectNamedType(sl.Elem(), t.ti.pkg, inv.typ) {
					continue // invSlots refuses a variadic T or *T by name
				}
			}
			if holder = t.holderOf(inv.typ, r.typ, r.where, r.direct, cands, map[*types.Named]bool{}, map[*types.Interface]bool{}); holder != "" {
				break
			}
		}
		if holder != "" {
			refuse("%s holds a %s; a type invariant needs every %s to be a direct receiver, parameter or result", holder, inv.typ, inv.typ)
			continue
		}
		if how := t.getsOut(inv, cands); how != "" {
			refuse("%s", how)
			continue
		}
		if m := t.promotedWriter(inv); m != "" {
			refuse("the method %s of an embedded field is called on a %s from outside too, and owes the rule nothing", m, inv.typ)
			continue
		}
		if o := t.ti.pkg.Scope().Lookup(inv.typ); o != nil {
			if f := openRead(o.Type(), t.ruleReads(o.Type(), inv.binder, inv.clause, false)); f != "" {
				refuse("it reads the exported field %s, which code outside the package may write at any time", f)
				continue
			}
		}
		if part := t.sharedRead(inv); part != "" {
			refuse("it reads what %s points at, and code outside the package may hold it too, through a copy of the %s or a value an entry returned", part, inv.typ)
			continue
		}
		names := readPromise(inv.clause).names
		writer, read, exportedVar, aliasedVar := "", "", "", ""
		for _, n := range slices.Sorted(maps.Keys(names)) {
			if _, isVar := t.ti.pkg.Scope().Lookup(n).(*types.Var); !isVar || n == inv.binder {
				continue
			}
			if token.IsExported(n) {
				exportedVar = n
				break
			}
			if t.globalAddressed[n] || t.globalCell[n] != "" || !t.unaliasedGlobal(n) {
				aliasedVar = n
				break
			}
			for _, m := range slices.Sorted(maps.Keys(exportedDecl)) {
				if t.globalWrit[m][n] || t.globalWrite[m][n] || t.globalMut[m][n] || t.globalWrit[m][treeKey(n)] {
					writer, read = exportedDecl[m], n
					break
				}
			}
			if writer != "" {
				break
			}
		}
		if exportedVar != "" {
			refuse("it reads the exported package variable %s, which code outside the package may write at any time", exportedVar)
			continue
		}
		if aliasedVar != "" {
			refuse("it reads the addressed or aliased package variable %s, which may be written indirectly while owing nothing on a %s", aliasedVar, inv.typ)
			continue
		}
		if writer != "" {
			refuse("it reads %s, which %s writes while owing nothing on a %s", read, writer, inv.typ)
			continue
		}
		if len(t.siblings) > 0 {
			refuse("%s may break it and is not checked in this run: give the package's directory instead of one file", t.siblingFiles())
			continue
		}
		if f, who := t.retypedField(inv.clause); f != "" {
			refuse("it reads the field %s, and %s lets it be written as another type, which owes no promise", f, who)
			continue
		}
		if read, who := t.outsideBreaker(inv.clause, inv.typ, inv.binder); read != "" {
			refuse("%s writes %s and owes no promise", who, read)
			continue
		}
		kept = append(kept, inv)
	}
	t.tinv.invs = kept
}

// refuseTransitiveExportedInvReads checks that neither a type invariant nor a
// package invariant transitively reads an exported struct field or exported
// package variable through called Viper functions or predicates (such as ghost
// `pure func` helpers or `// @ pure` Go functions).
func (t *translator) refuseTransitiveExportedInvReads(vpr string) {
	if t.ti == nil || t.ti.pkg == nil || (len(t.invariants) == 0 && len(t.tinv.invs) == 0 && len(t.entryRules) == 0) {
		return
	}
	fnBodies, fnCalls := viperDeclGraph(vpr)
	if len(fnBodies) == 0 {
		return
	}
	reachable := func(seeds []string) []string {
		seen := map[string]bool{}
		var q []string
		for _, s := range seeds {
			id := ident(s)
			if _, ok := fnBodies[id]; ok && !seen[id] {
				seen[id] = true
				q = append(q, id)
			}
		}
		for i := 0; i < len(q); i++ {
			cur := q[i]
			for _, next := range fnCalls[cur] {
				if _, ok := fnBodies[next]; ok && !seen[next] {
					seen[next] = true
					q = append(q, next)
				}
			}
		}
		sort.Strings(q)
		return q
	}
	clauseCallees := func(clause string, extraBindings map[string]types.Type) []string {
		var out []string
		_ = visitPromise(clause, func(n ast.Node, _ map[string]bool) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			switch fun := ast.Unparen(call.Fun).(type) {
			case *ast.Ident:
				out = append(out, fun.Name)
			case *ast.SelectorExpr:
				selName := fun.Sel.Name
				resolved := false
				if id, ok := fun.X.(*ast.Ident); ok {
					var recvTyp types.Type
					if extraBindings != nil {
						recvTyp = extraBindings[id.Name]
					}
					if recvTyp == nil && t.ti != nil && t.ti.pkg != nil {
						if obj := t.ti.pkg.Scope().Lookup(id.Name); obj != nil {
							recvTyp = obj.Type()
						}
					}
					if recvTyp != nil {
						if rn := t.typeNameOf(recvTyp); rn != "" {
							out = append(out, methodName(rn, selName))
							resolved = true
						}
						if mf := lookupMethod(recvTyp, t.ti.pkg, selName); mf != nil {
							if sig, ok := mf.Type().(*types.Signature); ok && sig.Recv() != nil {
								if rn := t.typeNameOf(deref(sig.Recv().Type())); rn != "" {
									out = append(out, methodName(rn, selName))
									resolved = true
								}
							}
						}
					}
				}
				if !resolved {
					// Chained receiver (e.g. `getBox().getX()`) or field receiver:
					// include every declared Viper function/predicate matching *_<selName>.
					suffix := "_" + ident(selName)
					for fn := range fnBodies {
						if strings.HasSuffix(fn, suffix) {
							out = append(out, fn)
						}
					}
				}
			default:
				unlisted(fun, kAny&^kSpells) // a type converts, and calls nothing
			}
			return true
		})
		return out
	}

	// 1. Type invariants: check exported fields of the invariant's struct type.
	for _, inv := range t.tinv.invs {
		obj := t.ti.pkg.Scope().Lookup(inv.typ)
		tn, ok := obj.(*types.TypeName)
		if !ok {
			continue
		}
		st, ok := tn.Type().Underlying().(*types.Struct)
		if !ok {
			continue
		}
		var expFields []struct{ goName, heapPat, adtPat string }
		qualT := t.qualName(tn)
		for i := 0; i < st.NumFields(); i++ {
			f := st.Field(i)
			name := f.Name()
			if !f.Exported() {
				if !f.Embedded() {
					continue
				}
				inner := map[*types.Var]bool{}
				allFields(f.Type(), inner)
				if name = openRead(f.Type(), inner); name == "" {
					continue
				}
			}
			expFields = append(expFields, struct{ goName, heapPat, adtPat string }{
				goName:  name,
				heapPat: "." + qualT + "_" + f.Name(),
				adtPat:  "." + destructor(qualT, f.Name()),
			})
		}
		if len(expFields) == 0 {
			continue
		}
		callees := reachable(clauseCallees(inv.clause, map[string]types.Type{inv.binder: types.NewPointer(tn.Type())}))
		reported := false
		for _, callee := range callees {
			if reported {
				break
			}
			body := fnBodies[callee]
			for _, ef := range expFields {
				if containsIdentSuffix(body, ef.heapPat) || containsIdentSuffix(body, ef.adtPat) {
					t.refuseInv(inv.key(), fmt.Sprintf("%d: unsupported: the type invariant `%s(%s): %s`, because it transitively reads the exported field %s (via %s), which code outside the package may write at any time",
						inv.line, inv.typ, inv.binder, inv.clause, ef.goName, callee))
					reported = true
					break
				}
			}
		}
	}

	// 2. Package invariants and type invariants: check transitive reads of
	// exported package globals, and for type invariants also check transitive
	// reads of addressed/aliased globals or globals mutated by exported entries
	// that do not owe that type invariant.
	var allGlobals []string
	var expGlobals []string
	for _, name := range t.ti.pkg.Scope().Names() {
		if _, isVar := t.ti.pkg.Scope().Lookup(name).(*types.Var); isVar {
			allGlobals = append(allGlobals, name)
			if token.IsExported(name) {
				expGlobals = append(expGlobals, name)
			}
		}
	}
	sort.Strings(allGlobals)
	sort.Strings(expGlobals)
	if len(expGlobals) > 0 {
		for _, inv := range t.invariants {
			callees := reachable(clauseCallees(inv, nil))
			reported := false
			for _, callee := range callees {
				if reported {
					break
				}
				body := fnBodies[callee]
				for _, g := range expGlobals {
					gf := globalField(g)
					if containsIdentSuffix(body, "globals()."+gf) || strings.Contains(body, gf+"(") {
						t.refuseInv(inv, fmt.Sprintf("0: unsupported: the invariant `%s`, because it transitively reads the exported package variable %s (via %s), which code outside the package may write at any time",
							inv, g, callee))
						reported = true
						break
					}
				}
			}
		}
	}
	if len(allGlobals) > 0 && len(t.tinv.invs) > 0 {
		for _, inv := range t.tinv.invs {
			var scope map[string]types.Type
			if obj := t.ti.pkg.Scope().Lookup(inv.typ); obj != nil {
				if tn, ok := obj.(*types.TypeName); ok {
					scope = map[string]types.Type{inv.binder: types.NewPointer(tn.Type())}
				}
			}
			// Check EVERY exported entry (including entries that receive or return
			// *inv.typ): mutating a package global in Bump(b1) can preserve
			// inv(b1) while breaking inv(b2) on every other live *inv.typ instance.
			exportedAll := map[string]string{}
			for _, fd := range t.tinv.fdOf {
				if fd != nil && t.isEntry(t.declName(fd)) {
					exportedAll[t.declName(fd)] = gnoDisplayName(fd)
				}
			}
			callees := reachable(clauseCallees(inv.clause, scope))
			reported := false
			for _, callee := range callees {
				if reported {
					break
				}
				body := fnBodies[callee]
				for _, g := range allGlobals {
					gf := globalField(g)
					if !containsIdentSuffix(body, "globals()."+gf) && !strings.Contains(body, gf+"(") {
						continue
					}
					if token.IsExported(g) {
						t.refuseInv(inv.key(), fmt.Sprintf("%d: unsupported: the type invariant `%s(%s): %s`, because it transitively reads the exported package variable %s (via %s), which code outside the package may write at any time",
							inv.line, inv.typ, inv.binder, inv.clause, g, callee))
						reported = true
						break
					}
					if t.globalAddressed[g] || t.globalCell[g] != "" || !t.unaliasedGlobal(g) {
						t.refuseInv(inv.key(), fmt.Sprintf("%d: unsupported: the type invariant `%s(%s): %s`, because it transitively reads the addressed or aliased package variable %s (via %s), which may be written indirectly while owing nothing on a %s",
							inv.line, inv.typ, inv.binder, inv.clause, g, callee, inv.typ))
						reported = true
						break
					}
					for _, m := range slices.Sorted(maps.Keys(exportedAll)) {
						if t.globalWrit[m][g] || t.globalWrite[m][g] || t.globalMut[m][g] || t.globalWrit[m][treeKey(g)] {
							t.refuseInv(inv.key(), fmt.Sprintf("%d: unsupported: the type invariant `%s(%s): %s`, because it transitively reads %s (via %s), which %s writes (mutating a global can break other %s instances)",
								inv.line, inv.typ, inv.binder, inv.clause, g, callee, exportedAll[m], inv.typ))
							reported = true
							break
						}
					}
					if reported {
						break
					}
				}
			}
		}
	}

	t.refuseLooseInvariants(fnBodies, reachable)

	// 3. Package invariants, entry rules, and type invariants: check transitive
	// reads of exposed (borrow rule #2) or foreign-realm (`extObj`) package
	// globals through called `// @ pure` helpers or ghost predicates.
	perTx := func(clause string) string { return t.changesPerTx(clauseCallees(clause, nil), reachable, fnBodies) }
	for _, inv := range t.invariants {
		for _, conj := range topConjuncts(inv) {
			fn := perTx(conj)
			if fn == "" {
				continue
			}
			ok, why := t.vaultFloor(conj, func(e string) bool { return perTx(e) != "" })
			if ok {
				continue
			}
			if why != "" {
				t.refuseInv(inv, fmt.Sprintf("0: unsupported: the invariant `%s`, because others may spend this realm's coins between transactions: %s", inv, why))
			} else {
				t.refuseInv(inv, fmt.Sprintf(perTxMsg, inv, fn))
			}
			break
		}
	}
	for _, inv := range t.tinv.invs {
		scope := map[string]types.Type{}
		if tn, ok := t.ti.pkg.Scope().Lookup(inv.typ).(*types.TypeName); ok {
			scope[inv.binder] = types.NewPointer(tn.Type())
		}
		if fn := t.changesPerTx(clauseCallees(inv.clause, scope), reachable, fnBodies); fn != "" {
			t.refuseInv(inv.key(), fmt.Sprintf(perTxMsg, fmt.Sprintf("%s(%s): %s", inv.typ, inv.binder, inv.clause), fn))
		}
	}
	if t.pt != nil && len(allGlobals) > 0 {
		ptReachable := func(g string) []string {
			seen := map[string]bool{}
			var q []string
			for _, o := range t.pt.objectsAt(g) {
				if !seen[o] {
					seen[o] = true
					q = append(q, o)
				}
			}
			for i := 0; i < len(q); i++ {
				cur := q[i]
				prefix := cur + "."
				for cell, objs := range t.pt.pts {
					if !strings.HasPrefix(cell, prefix) {
						continue
					}
					for o := range objs {
						if !seen[o] {
							seen[o] = true
							q = append(q, o)
						}
					}
				}
			}
			sort.Strings(q)
			return q
		}
		checkTransitiveEw := func(clause string, scope map[string]types.Type, report func(msg string)) {
			callees := reachable(clauseCallees(clause, scope))
			for _, callee := range callees {
				body := fnBodies[callee]
				for _, g := range allGlobals {
					gf := globalField(g)
					if !containsIdentSuffix(body, "globals()."+gf) && !strings.Contains(body, gf+"(") {
						continue
					}
					for _, o := range ptReachable(g) {
						if o == extObj {
							report(fmt.Sprintf("0: unsupported: invariant %s transitively reads %s (via %s), which may hold an object from another realm that changes between transactions; drop it or restate it over what this realm allocates",
								clause, g, callee))
							return
						}
						if typ, ew := t.outWrites(o); ew {
							e := t.pt.exposed[o]
							how := e[0]
							if e[1] != "" && e[1] != g && !strings.HasPrefix(e[0], "stored into") {
								how += " (as " + e[1] + ")"
							}
							report(fmt.Sprintf("0: unsupported: invariant %s transitively reads %s (via %s), which left the realm by %s and may change between transactions (borrow rule #2); state it as a type invariant of %s (T105+) or drop it",
								clause, g, callee, how, typ))
							return
						}
					}
				}
			}
		}
		for _, inv := range t.invariants {
			checkTransitiveEw(inv, nil, func(msg string) {
				t.refuseInv(inv, msg)
			})
		}
		for _, r := range t.entryRules {
			checkTransitiveEw(r.expr, nil, func(msg string) {
				t.errs = append(t.errs, msg)
			})
		}
		for _, inv := range t.tinv.invs {
			var scope map[string]types.Type
			if obj := t.ti.pkg.Scope().Lookup(inv.typ); obj != nil {
				if tn, ok := obj.(*types.TypeName); ok {
					scope = map[string]types.Type{inv.binder: types.NewPointer(tn.Type())}
				}
			}
			checkTransitiveEw(inv.clause, scope, func(msg string) {
				t.refuseInv(inv.key(), msg)
			})
		}
	}
}

const perTxMsg = "0: unsupported: the invariant `%s`, because it reads %s, which may be another value in the next transaction while an invariant is taken to hold from one to the next (of the bank, only a lower bound on ugnot of this realm's own address stays true)"

// changesPerTx names one of fns that the chain, not this package, moves: a
// library function of no argument (the block height, the coins sent), or one
// that reads the bank, or a word for who called. "" for none; the chain's id
// never changes.
func (t *translator) changesPerTx(called []string, reachable func([]string) []string, bodies map[string]string) string {
	reached := reachable(called)
	for _, fn := range append(slices.Clone(called), reached...) {
		if realmContextModel[fn] || fn == "sentUgnot" {
			return fn + "()"
		}
	}
	for _, fn := range reached {
		if regexp.MustCompile(`\bacc\(Bank\(\)`).MatchString(bodies[fn]) {
			return fn
		}
		if objs := t.assumeObj[fn]; len(objs) > 0 && fn != "runtime_ChainID" &&
			strings.HasPrefix(bodies[fn], "function "+fn+"()") {
			return t.foreignDisplay(objs[0])
		}
	}
	return ""
}

func containsIdentSuffix(s, pat string) bool {
	for start := 0; start < len(s); {
		idx := strings.Index(s[start:], pat)
		if idx < 0 {
			return false
		}
		end := start + idx + len(pat)
		if end >= len(s) || !isWordByte(s[end]) {
			return true
		}
		start = end
	}
	return false
}

// viperDeclGraph extracts top-level Viper function and predicate texts and the
// identifiers each calls, for transitive invariant-read analysis.
func viperDeclGraph(vpr string) (map[string]string, map[string][]string) {
	src := reComment.ReplaceAllString(vpr, "")
	lines := strings.Split(src, "\n")
	bodies := map[string]string{}
	calls := map[string][]string{}
	reHead := regexp.MustCompile(`^(?:function|predicate)\s+([A-Za-z_$][\w$]*)\s*\(`)
	for i := 0; i < len(lines); i++ {
		m := reHead.FindStringSubmatch(lines[i])
		if m == nil {
			continue
		}
		name := m[1]
		var block strings.Builder
		depth := 0
		seenBrace := false
		for j := i; j < len(lines); j++ {
			ln := lines[j]
			if j > i && !seenBrace && len(ln) > 0 && ln[0] != ' ' && ln[0] != '\t' && ln[0] != '{' {
				break
			}
			block.WriteString(ln)
			block.WriteByte('\n')
			for k := 0; k < len(ln); k++ {
				switch ln[k] {
				case '{':
					depth++
					seenBrace = true
				case '}':
					depth--
				}
			}
			i = j
			if seenBrace && depth <= 0 {
				break
			}
		}
		txt := block.String()
		bodies[name] = txt
		seenCall := map[string]bool{}
		for _, cm := range reCall.FindAllStringSubmatchIndex(txt, -1) {
			if cm[2] > 0 && (txt[cm[2]-1] == '.' || isWordByte(txt[cm[2]-1])) {
				continue
			}
			cn := txt[cm[2]:cm[3]]
			if cn != name && !viperBuiltin[cn] && !seenCall[cn] {
				seenCall[cn] = true
				calls[name] = append(calls[name], cn)
			}
		}
	}
	return bodies, calls
}

// refuseExportedGlobalInvariants refuses any package-level `// @ invariant`
// that depends on an exported package variable: in Gno (especially p/ packages),
// callers outside the package can overwrite exported package variables directly
// without passing through any entry point.
func (t *translator) refuseExportedGlobalInvariants() {
	if len(t.invariants) == 0 || t.ti == nil || t.ti.pkg == nil {
		return
	}
	for _, inv := range t.invariants {
		names := readPromise(inv).names
		for _, n := range slices.Sorted(maps.Keys(names)) {
			if _, isVar := t.ti.pkg.Scope().Lookup(n).(*types.Var); !isVar {
				continue
			}
			if token.IsExported(n) {
				t.refuseInv(inv, fmt.Sprintf("0: unsupported: the invariant `%s`, because it reads the exported package variable %s, which code outside the package may write at any time", inv, n))
				break
			}
			if t.globalCell[n] != "" {
				t.refuseInv(inv, fmt.Sprintf("0: unsupported: the invariant `%s`, because it reads the addressed package variable %s, whose pointer may escape or be written indirectly", inv, n))
				break
			}
		}
	}
}

// pkgVarConstInit returns the Viper literal for package variable g when g is
// unexported, never addressed/aliased, never written anywhere in the package
// (including init(), var initializer helpers, or package-level closures), and
// has either no initializer (zero value) or a compile-time literal initializer.
// Returns "" otherwise.
func (t *translator) pkgVarConstInit(name string, files []*gnolang.FileNode) string {
	if token.IsExported(name) || t.globalAddressed[name] || t.globalCell[name] != "" || !t.unaliasedGlobal(name) {
		return ""
	}
	for _, ws := range t.globalWrit {
		if ws[name] {
			return ""
		}
	}
	for _, ws := range t.globalWrite {
		if ws[name] {
			return ""
		}
	}
	for _, ws := range t.globalMut {
		if ws[name] {
			return ""
		}
	}
	for _, fn := range files {
		for _, d := range fn.Decls {
			vd, ok := d.(*gnolang.ValueDecl)
			if !ok || vd.Const {
				continue
			}
			hasClosure := false
			for _, val := range vd.Values {
				gnolang.Transcribe(val, func(_ []gnolang.Node, _ gnolang.TransField, _ int, n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
					if stage == gnolang.TRANS_ENTER {
						if _, ok := n.(*gnolang.FuncLitExpr); ok {
							hasClosure = true
						}
					}
					return n, gnolang.TRANS_CONTINUE
				})
			}
			if hasClosure {
				return ""
			}
		}
	}
	for _, fn := range files {
		for _, d := range fn.Decls {
			vd, ok := d.(*gnolang.ValueDecl)
			if !ok || vd.Const {
				continue
			}
			for i, ne := range vd.NameExprs {
				if string(ne.Name) != name {
					continue
				}
				if len(vd.Values) == 0 {
					if t.ti != nil && t.ti.pkg != nil {
						if obj, ok := t.ti.pkg.Scope().Lookup(name).(*types.Var); ok {
							if z := t.zeroOfType(obj.Type()); z != "" {
								return z
							}
						}
					}
					return zeroValue(t.globals[name])
				}
				if i >= len(vd.Values) {
					return ""
				}
				switch v := vd.Values[i].(type) {
				case *gnolang.BasicLitExpr:
					if v.Kind == gnolang.INT {
						c := constant.MakeFromLiteral(v.Value, token.INT, 0)
						if c.Kind() == constant.Int {
							return c.ExactString()
						}
					}
					if v.Kind == gnolang.STRING && (v.Value == `""` || v.Value == "``") {
						return "strEmpty()"
					}
				case *gnolang.UnaryExpr:
					if v.Op == gnolang.SUB {
						if bl, ok := v.X.(*gnolang.BasicLitExpr); ok && bl.Kind == gnolang.INT {
							c := constant.MakeFromLiteral(bl.Value, token.INT, 0)
							if c.Kind() == constant.Int {
								return "-" + c.ExactString()
							}
						}
					}
				case *gnolang.NameExpr:
					switch b := t.ti.builtin(v); b {
					case "true", "false":
						return b
					case "nil":
						return "null"
					}
				default:
					unlisted(v, 0) // "": nothing is known of its start
				}
				return ""
			}
		}
	}
	return ""
}

// markExternallyConstructible records any local named struct type that an
// external package can zero-construct through an exported alias or exported
// value/array field of an exported struct.
func markExternallyConstructible(typ types.Type, pkg *types.Package, out map[string]bool, seen map[types.Type]bool) {
	if typ == nil || pkg == nil {
		return
	}
	u := types.Unalias(typ)
	if seen[u] {
		return
	}
	seen[u] = true
	if n, ok := u.(*types.Named); ok && n.Obj() != nil && n.Obj().Pkg() == pkg {
		out[n.Obj().Name()] = true
	}
	switch uu := u.Underlying().(type) {
	case *types.Struct:
		for i := 0; i < uu.NumFields(); i++ {
			f := uu.Field(i)
			// Any value field (exported, embedded/promoted, or unexported value)
			// of an externally constructible struct is zero-constructed when an
			// importer allocates `var x Outer`. Only pointer fields start nil.
			if _, isPtr := f.Type().Underlying().(*types.Pointer); !isPtr {
				markExternallyConstructible(f.Type(), pkg, out, seen)
			}
		}
	case *types.Array:
		markExternallyConstructible(uu.Elem(), pkg, out, seen)
	case *types.Slice:
		markExternallyConstructible(uu.Elem(), pkg, out, seen)
	case *types.Map:
		markExternallyConstructible(uu.Key(), pkg, out, seen)
		markExternallyConstructible(uu.Elem(), pkg, out, seen)
	}
}

// emitExportedTypeInvZeroChecks emits a synthetic Viper method
// `typeInvZero_<T>()` for every externally constructible struct T (exported
// directly, re-exported via an exported type alias, or held in an exported
// value/array field of an exported struct) that carries placed type invariants.
// Because external callers in Go/Gno can construct `&T{}` or `var x T` directly
// without calling any constructor in this package, the zero value of T must
// satisfy every type invariant on T.
func (t *translator) emitExportedTypeInvZeroChecks(files []*gnolang.FileNode) string {
	if len(t.tinv.invs) == 0 || t.ti == nil || t.ti.pkg == nil {
		return ""
	}
	extConstructible := map[string]bool{}
	sc := t.ti.pkg.Scope()
	for _, name := range sc.Names() {
		if !token.IsExported(name) {
			continue
		}
		if tn, ok := sc.Lookup(name).(*types.TypeName); ok {
			markExternallyConstructible(tn.Type(), t.ti.pkg, extConstructible, map[types.Type]bool{})
		}
	}
	byType := map[string][]typeInv{}
	for _, inv := range t.tinv.invs {
		if !inv.placed || (!token.IsExported(inv.typ) && !extConstructible[inv.typ]) {
			continue
		}
		byType[inv.typ] = append(byType[inv.typ], inv)
	}
	if len(byType) == 0 {
		return ""
	}
	var out strings.Builder
	for _, typ := range slices.Sorted(maps.Keys(byType)) {
		invs := byType[typ]
		tn, ok := t.ti.pkg.Scope().Lookup(typ).(*types.TypeName)
		if !ok {
			continue
		}
		key := t.typeNameOf(tn.Type())
		if key == "" {
			key = typ
		}
		if t.fields[key] == nil {
			t.adtFor(tn.Type())
		}
		fields := t.fields[key]
		if fields == nil {
			t.errorf(lineSpan(invs[0].line), "unsupported: type invariant on exported struct %s: cannot construct zero value because its fields are not known", typ)
			continue
		}
		values := make([]string, len(fields))
		badField := ""
		for i, f := range fields {
			values[i] = t.fieldZero(f)
			if values[i] == "" {
				badField = f.name
				break
			}
		}
		if badField != "" {
			t.errorf(lineSpan(invs[0].line), "unsupported: type invariant on exported struct %s: cannot construct zero value for field %s", typ, badField)
			continue
		}
		// Collect any read-only package globals mentioned by the clauses so
		// the synthetic zero-value check has read permission and knows their
		// package-level constant initializers (when no init() writes them).
		var reqs []string
		seenGlob := map[string]bool{}
		for _, inv := range invs {
			names := readPromise(inv.clause).names
			for _, n := range slices.Sorted(maps.Keys(names)) {
				if n == inv.binder || seenGlob[n] {
					continue
				}
				if _, isVar := t.ti.pkg.Scope().Lookup(n).(*types.Var); !isVar {
					continue
				}
				seenGlob[n] = true
				if cell := t.globalCell[n]; cell != "" {
					reqs = append(reqs, fmt.Sprintf("  requires acc(%s, 1/2) && %s != null && acc(%s.%s, 1/2)", globalLoc(n), globalLoc(n), globalLoc(n), cell))
				} else if _, isField := t.globals[n]; isField {
					reqs = append(reqs, fmt.Sprintf("  requires acc(%s, 1/2)", globalLoc(n)))
					if initVal := t.pkgVarConstInit(n, files); initVal != "" {
						reqs = append(reqs, fmt.Sprintf("  requires %s == %s", globalLoc(n), initVal))
					}
				}
			}
		}
		sc := &specScope{
			names: map[string]types.Type{"r": types.NewPointer(tn.Type())},
			pkg:   t.ti.pkg,
		}
		var asserts []string
		failed := false
		for _, inv := range invs {
			p, tr := readPromise(inv.clause), ""
			if clause, ok := p.renamed(inv.binder, "r"); ok {
				tr = strings.TrimSpace(t.specClause("requires "+clause, sc, nil))
			}
			if tr == "" {
				t.errorf(lineSpan(inv.line), "unsupported: zero-value check for exported struct invariant `%s(%s): %s` did not translate", typ, inv.binder, inv.clause)
				failed = true
				continue
			}
			for _, ln := range strings.Split(tr, "\n") {
				ln = strings.TrimSpace(ln)
				if body, ok := strings.CutPrefix(ln, "requires "); ok && strings.TrimSpace(body) != "" {
					asserts = append(asserts, "  assert "+strings.TrimSpace(body))
				}
			}
		}
		if failed || len(asserts) == 0 {
			continue
		}
		alloc := t.allocStruct("r", key, values, "  ")
		if len(alloc) == 0 {
			continue
		}
		fmt.Fprintf(&out, "\n// Exported struct %s can be zero-constructed outside the package (&%s{}),\n// so its zero value must satisfy every type invariant on %s.\n", typ, typ, typ)
		fmt.Fprintf(&out, "method typeInvZero_%s()\n", ident(typ))
		for _, rq := range reqs {
			out.WriteString(rq + "\n")
		}
		out.WriteString("{\n  var r: Ref\n")
		for _, line := range alloc {
			out.WriteString(line + "\n")
		}
		for _, a := range asserts {
			out.WriteString(a + "\n")
		}
		out.WriteString("}\n")
	}
	return out.String()
}

// runsUnknown: a call of fn runs a function value or an interface method, so
// what it returns is not read off a body.
func (t *translator) runsUnknown(fn gnolang.Expr) bool {
	switch f := fn.(type) {
	case *gnolang.NameExpr:
		return t.ti.isLocalVar(f.GetSpan()) || t.ti.isGlobal(f.GetSpan())
	case *gnolang.SelectorExpr:
		if t.ti.isPackage(f.X.GetSpan()) {
			return false
		}
		m := t.ti.methodOf(f.GetSpan(), string(f.Sel))
		return m == nil || types.IsInterface(m.Signature().Recv().Type()) &&
			!isRealmType(t.ti.at(f.X.GetSpan())) && !isRuntimeRealmType(t.ti.at(f.X.GetSpan()))
	default:
		unlisted(f, 0) // true: a literal, or a function out of another value
		return true
	}
}

// globalsHolding are the package's variables that may hold, or lead to, the
// object a value of type typ refers to.
func (t *translator) globalsHolding(typ types.Type) (out []string) {
	if tup, ok := typ.(*types.Tuple); ok {
		for v := range tup.Variables() {
			out = append(out, t.globalsHolding(v.Type())...)
		}
		return out
	}
	if typ == nil || !isRefCarrying(typ) || t.ti == nil || t.ti.pkg == nil {
		return nil
	}
	same := func(h types.Type) bool {
		return isRefCarrying(h) && (types.AssignableTo(h, typ) || types.AssignableTo(typ, h))
	}
	for _, name := range slices.Sorted(maps.Keys(t.pkgVarNames)) {
		if v, ok := t.ti.pkg.Scope().Lookup(string(name)).(*types.Var); ok && holdsType(v.Type(), same) {
			out = append(out, string(name))
		}
	}
	return out
}

// rootGlobalExpr walks selectors, indexes, slices, dereferences, composite
// literals, type assertions, conversions, append, and calls returning globals,
// returning every package-level variable reachable from e.
func (t *translator) rootGlobalExpr(e gnolang.Expr, aliases map[string]map[string]bool) []string {
	found := map[string]bool{}
	var walk func(cur gnolang.Expr)
	walk = func(cur gnolang.Expr) {
		if cur == nil {
			return
		}
		switch x := cur.(type) {
		case *gnolang.SelectorExpr:
			walk(x.X)
		case *gnolang.IndexExpr:
			walk(x.X)
		case *gnolang.SliceExpr:
			walk(x.X)
		case *gnolang.StarExpr:
			walk(x.X)
		case *gnolang.RefExpr:
			walk(x.X)
		case *gnolang.TypeAssertExpr:
			walk(x.X)
		case *gnolang.CompositeLitExpr:
			for i := range x.Elts {
				walk(x.Elts[i].Key)
				walk(x.Elts[i].Value)
			}
		case *gnolang.KeyValueExpr:
			walk(x.Key)
			walk(x.Value)
		case *gnolang.CallExpr:
			if t.ti != nil && t.ti.denotesType(x.Func.GetSpan()) && len(x.Args) == 1 {
				walk(x.Args[0])
				return
			}
			if t.ti.builtin(x.Func) == "append" {
				for _, a := range x.Args {
					walk(a)
				}
				return
			}
			if len(t.fnRetGlobals) > 0 {
				var callee string
				switch fn := x.Func.(type) {
				case *gnolang.NameExpr:
					callee = ident(string(fn.Name))
				case *gnolang.SelectorExpr:
					callee = t.methodCallee(fn)
				default:
					unlisted(fn, 0) // a function value: runsUnknown answers
				}
				for _, g := range t.fnRetGlobals[callee] {
					found[g] = true
				}
			}
			if t.runsUnknown(x.Func) {
				for _, g := range t.globalsHolding(t.ti.at(x.GetSpan())) {
					found[g] = true
				}
			}
		case *gnolang.NameExpr:
			name := string(x.Name)
			if t.ti != nil && t.ti.isGlobal(x.GetSpan()) && t.pkgVarNames[x.Name] {
				found[name] = true
				return
			}
			for g := range aliases[name] {
				found[g] = true
			}
		case *gnolang.FuncLitExpr:
			// a value of its own: what it names is reached by a call, which is asked about
		default:
			unlisted(x, kValue) // only a value can be, or hold, an object of a variable
		}
	}
	walk(e)
	if len(found) == 0 {
		return nil
	}
	return slices.Sorted(maps.Keys(found))
}

// stmtsMutateGlobals reports every package-level variable mutated within stmts
// (including through field writes, index writes, dereferences, local aliases,
// taking addresses, delete/copy, non-read-only method calls, or passing a
// reference-typed global as a call argument).
func (t *translator) stmtsMutateGlobals(stmts gnolang.Body, ownCallees *[]string, hasDyn *bool) map[string]bool {
	mut := map[string]bool{}
	if len(stmts) == 0 || len(t.pkgVarNames) == 0 {
		return mut
	}
	aliases := map[string]map[string]bool{}
	addAlias := func(local string, gs []string) bool {
		if local == "" || local == "_" || len(gs) == 0 {
			return false
		}
		if aliases[local] == nil {
			aliases[local] = map[string]bool{}
		}
		added := false
		for _, g := range gs {
			if !aliases[local][g] {
				aliases[local][g] = true
				added = true
			}
		}
		return added
	}
	mark := func(gs []string) {
		for _, g := range gs {
			mut[g] = true
		}
	}
	var isMutType func(typ types.Type, seen map[types.Type]bool) bool
	isMutType = func(typ types.Type, seen map[types.Type]bool) bool {
		if typ == nil {
			return false
		}
		typ = types.Unalias(typ)
		if seen[typ] {
			return false
		}
		seen[typ] = true
		switch u := typ.Underlying().(type) {
		case *types.Pointer, *types.Slice, *types.Map, *types.Interface, *types.Chan:
			return true
		case *types.Array:
			return isMutType(u.Elem(), seen)
		case *types.Struct:
			if hasPointerMethods(typ) || isAvlTree(typ) || isBPTree(typ) {
				return true
			}
			for i := 0; i < u.NumFields(); i++ {
				if isMutType(u.Field(i).Type(), seen) {
					return true
				}
			}
		}
		return false
	}
	isMutableGlobalType := func(g string) bool {
		if t.ti == nil || t.ti.pkg == nil {
			return true
		}
		v, ok := t.ti.pkg.Scope().Lookup(g).(*types.Var)
		if !ok {
			return true
		}
		return isMutType(v.Type(), map[types.Type]bool{})
	}
	lhsRootLocal := func(e gnolang.Expr) string {
		for e != nil {
			switch x := e.(type) {
			case *gnolang.NameExpr:
				if t.ti != nil && t.ti.isGlobal(x.GetSpan()) {
					return ""
				}
				return string(x.Name)
			case *gnolang.SelectorExpr:
				e = x.X
			case *gnolang.IndexExpr:
				e = x.X
			case *gnolang.StarExpr:
				e = x.X
			case *gnolang.SliceExpr:
				e = x.X
			case *gnolang.TypeAssertExpr:
				e = x.X
			case *gnolang.RefExpr:
				e = x.X
			default:
				return ""
			}
		}
		return ""
	}
	blk := &gnolang.BlockStmt{Body: stmts}
	// Phase 1: iterate local alias propagation to a fixed point so assignments
	// that appear later in a loop body (e.g. `if p != nil { p.owner = x }; p = cfg`)
	// or indirect stores into local structs/slices/arrays/maps/pointers
	// (`w.c = cfg; p := w.c; p.owner = ...`) propagate cleanly.
	for changed := true; changed; {
		changed = false
		gnolang.Transcribe(blk, func(_ []gnolang.Node, _ gnolang.TransField, _ int,
			n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
			if stage != gnolang.TRANS_ENTER {
				return n, gnolang.TRANS_CONTINUE
			}
			switch s := n.(type) {
			case *gnolang.AssignStmt:
				for i, lhs := range s.Lhs {
					if target := lhsRootLocal(lhs); target != "" && len(s.Rhs) > 0 {
						rhsIdx := i
						if len(s.Rhs) == 1 {
							rhsIdx = 0
						}
						if rhsIdx < len(s.Rhs) {
							if addAlias(target, t.rootGlobalExpr(s.Rhs[rhsIdx], aliases)) {
								changed = true
							}
						}
					}
				}
			case *gnolang.RangeStmt:
				for _, lhs := range []gnolang.Expr{s.Key, s.Value} {
					if target := lhsRootLocal(lhs); target != "" {
						if addAlias(target, t.rootGlobalExpr(s.X, aliases)) {
							changed = true
						}
					}
				}
			case *gnolang.ValueDecl:
				for i, ne := range s.NameExprs {
					if len(s.Values) > 0 {
						valIdx := i
						if len(s.Values) == 1 {
							valIdx = 0
						}
						if valIdx < len(s.Values) {
							if addAlias(string(ne.Name), t.rootGlobalExpr(s.Values[valIdx], aliases)) {
								changed = true
							}
						}
					}
				}
			case *gnolang.SwitchStmt: // its name is what it asks about
				if addAlias(string(s.VarName), t.rootGlobalExpr(s.X, aliases)) {
					changed = true
				}
			case *gnolang.CallExpr: // what a call keeps is marked below, but for copy
				if t.ti.builtin(s.Func) == "copy" && len(s.Args) == 2 &&
					addAlias(lhsRootLocal(s.Args[0]), t.rootGlobalExpr(s.Args[1], aliases)) {
					changed = true
				}
			case *gnolang.FuncLitExpr: // a call marks what it hands to the parameters
			case *gnolang.IncDecStmt: // a number names nothing
			default:
				unlisted(n, kWrites|kBinds) // only what gives a local a value
			}
			return n, gnolang.TRANS_CONTINUE
		})
	}
	// Phase 2: walk mutations and own callees with the converged alias map
	// (including closures defined inside the body so `fn := func() { ... }; fn()`
	// cannot smuggle a global mutation past a cur-referencing rule).
	gnolang.Transcribe(blk, func(ns []gnolang.Node, _ gnolang.TransField, _ int,
		n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
		if stage != gnolang.TRANS_ENTER {
			return n, gnolang.TRANS_CONTINUE
		}
		switch s := n.(type) {
		case *gnolang.AssignStmt:
			for _, lhs := range s.Lhs {
				mark(t.rootGlobalExpr(lhs, aliases))
			}
		case *gnolang.RangeStmt:
			if s.Op == gnolang.ASSIGN {
				if s.Key != nil {
					mark(t.rootGlobalExpr(s.Key, aliases))
				}
				if s.Value != nil {
					mark(t.rootGlobalExpr(s.Value, aliases))
				}
			}
		case *gnolang.IncDecStmt:
			mark(t.rootGlobalExpr(s.X, aliases))
		case *gnolang.RefExpr:
			mark(t.rootGlobalExpr(s.X, aliases))
		case *gnolang.CallExpr:
			markAllGlobals := func() {
				for _, a := range s.Args {
					for _, g := range t.rootGlobalExpr(a, aliases) {
						if isMutableGlobalType(g) {
							mut[g] = true
						}
					}
				}
				if hasDyn != nil {
					*hasDyn = true
					return
				}
				for gv := range t.pkgVarNames {
					mut[string(gv)] = true
				}
			}
			if t.ti != nil && t.ti.denotesType(s.Func.GetSpan()) {
				// Type conversion, e.g. int(x) or seqid.ID(1): does not mutate globals.
				break
			}
			switch fn := s.Func.(type) {
			case *gnolang.NameExpr:
				fname := string(fn.Name)
				isShadowed := t.declared[fname] ||
					(t.ti != nil && (t.ti.isGlobal(fn.GetSpan()) || t.ti.isLocalVar(fn.GetSpan())))
				if !isShadowed {
					switch fname {
					case "delete", "copy", "append", "clear":
						if len(s.Args) > 0 {
							mark(t.rootGlobalExpr(s.Args[0], aliases))
						}
						break
					case "len", "cap", "print", "println", "make", "new", "min", "max", "panic", "complex", "real", "imag", "close", "recover":
						// read-only or non-mutating builtins (only when unshadowed)
						break
					default:
						// Dynamic call through an undeclared function value.
						markAllGlobals()
					}
					break
				}
				if t.declared[fname] && (t.ti == nil || (!t.ti.isLocalVar(fn.GetSpan()) && !t.ti.isGlobal(fn.GetSpan()))) {
					if ownCallees != nil {
						*ownCallees = append(*ownCallees, fname)
					}
					for _, a := range s.Args {
						for _, g := range t.rootGlobalExpr(a, aliases) {
							if isMutableGlobalType(g) {
								mut[g] = true
							}
						}
					}
				} else {
					// Dynamic call through a function variable/parameter/global
					// (including one shadowing a builtin name).
					markAllGlobals()
				}
			case *gnolang.SelectorExpr:
				if t.ti != nil && t.ti.isPackage(fn.X.GetSpan()) {
					// Cross-realm call may re-enter this package and mutate any global.
					if ef := t.ti.externFuncAt(fn.GetSpan(), string(fn.Sel)); ef != nil && ef.Pkg() != nil && isRealmPath(ef.Pkg().Path()) {
						markAllGlobals()
					} else {
						for _, a := range s.Args {
							for _, g := range t.rootGlobalExpr(a, aliases) {
								if isMutableGlobalType(g) {
									mut[g] = true
								}
							}
						}
					}
					break
				}
				// Dynamic dispatch via an interface receiver (except VM runtime.Realm
				// queries like Address/PkgPath/Previous) or a struct function field
				// may invoke any unexported implementer or re-enter the package.
				if t.ti != nil {
					if rt := t.ti.at(fn.X.GetSpan()); rt != nil && !isRealmType(rt) && !isRuntimeRealmType(rt) {
						if types.IsInterface(nonNilRaw(rt).Underlying()) {
							markAllGlobals()
							break
						}
					}
					if t.ti.methodOf(fn.GetSpan(), string(fn.Sel)) == nil {
						if ft, ok := nonNilRaw(t.ti.at(fn.GetSpan())).(*types.Signature); ok && ft.Recv() == nil {
							markAllGlobals()
							break
						}
					}
				}
				callee := t.methodCallee(fn)
				if ownCallees != nil && callee != "" && t.declared[callee] {
					*ownCallees = append(*ownCallees, callee)
				}
				if !t.readShare[callee] {
					mark(t.rootGlobalExpr(fn.X, aliases))
				}
				if !t.readShare[callee] {
					for _, a := range s.Args {
						for _, g := range t.rootGlobalExpr(a, aliases) {
							if isMutableGlobalType(g) {
								mut[g] = true
							}
						}
					}
				}
			case *gnolang.FuncLitExpr:
				// Immediately invoked closure: its body is walked directly by Transcribe.
				for _, a := range s.Args {
					for _, g := range t.rootGlobalExpr(a, aliases) {
						if isMutableGlobalType(g) {
							mut[g] = true
						}
					}
				}
			default:
				// Indirect call (returned/indexed/dereferenced function value).
				markAllGlobals()
			}
		default:
			unlisted(n, kWrites) // names were followed above, and a part is visited
		}
		return n, gnolang.TRANS_CONTINUE
	})
	return mut
}

// computeGlobalMutations builds the transitive map `method -> global -> true`
// for every package variable mutated directly, via fields/indexes/methods, or
// via same-package helper calls. Used by `// @ rule` non-crossing enforcement
// so mutating never-reassigned pointer/struct/AVL/slice/map globals cannot
// silently bypass a rule mentioning `cur`.
func (t *translator) computeGlobalMutations(files []*gnolang.FileNode, tis []*typeIndex) map[string]map[string]bool {
	out := map[string]map[string]bool{}
	if len(t.pkgVarNames) == 0 {
		return out
	}
	// First compute fixed-point fnRetGlobals and globalAliases: which package
	// globals each own function/method's return value(s) may alias (e.g.
	// `func getCfg() *Cfg { return cfg }`), and which package globals may point
	// to the same heap object (via package-level `var alias = cfg` or `init()`
	// / body assignments `alias = cfg`, `alias.Sub = cfg`, etc.).
	retSet := map[string]map[string]bool{}
	globalAliases := map[string]map[string]bool{}
	paramToGlobal := map[string]map[int]map[string]bool{}
	addParamGlobal := func(fn string, idx int, g string) bool {
		if g == "" || strings.HasPrefix(g, "\x01") {
			return false
		}
		if paramToGlobal[fn] == nil {
			paramToGlobal[fn] = map[int]map[string]bool{}
		}
		if paramToGlobal[fn][idx] == nil {
			paramToGlobal[fn][idx] = map[string]bool{}
		}
		if !paramToGlobal[fn][idx][g] {
			paramToGlobal[fn][idx][g] = true
			return true
		}
		return false
	}
	var isMutGlobalType func(typ types.Type, seen map[types.Type]bool) bool
	isMutGlobalType = func(typ types.Type, seen map[types.Type]bool) bool {
		if typ == nil {
			return false
		}
		typ = types.Unalias(typ)
		if seen[typ] {
			return false
		}
		seen[typ] = true
		switch u := typ.Underlying().(type) {
		case *types.Pointer, *types.Slice, *types.Map, *types.Interface, *types.Chan:
			return true
		case *types.Array:
			return isMutGlobalType(u.Elem(), seen)
		case *types.Struct:
			if hasPointerMethods(typ) || isAvlTree(typ) || isBPTree(typ) {
				return true
			}
			for i := 0; i < u.NumFields(); i++ {
				if isMutGlobalType(u.Field(i).Type(), seen) {
					return true
				}
			}
		}
		return false
	}
	isMutableGlobal := func(g string) bool {
		if t.ti == nil || t.ti.pkg == nil {
			return true
		}
		v, ok := t.ti.pkg.Scope().Lookup(g).(*types.Var)
		if !ok {
			return true
		}
		return isMutGlobalType(v.Type(), map[types.Type]bool{})
	}
	linkGlobals := func(g1, g2 string) bool {
		if g1 == "" || g2 == "" || g1 == g2 {
			return false
		}
		if !isMutableGlobal(g1) && !isMutableGlobal(g2) {
			return false
		}
		added := false
		if globalAliases[g1] == nil {
			globalAliases[g1] = map[string]bool{}
		}
		if !globalAliases[g1][g2] {
			globalAliases[g1][g2] = true
			added = true
		}
		if globalAliases[g2] == nil {
			globalAliases[g2] = map[string]bool{}
		}
		if !globalAliases[g2][g1] {
			globalAliases[g2][g1] = true
			added = true
		}
		return added
	}
	saveTi := t.ti
	for changed := true; changed; {
		changed = false
		t.fnRetGlobals = map[string][]string{}
		for fn, gs := range retSet {
			t.fnRetGlobals[fn] = slices.Sorted(maps.Keys(gs))
		}
		for i, fn := range files {
			t.ti = tis[i]
			for _, d := range fn.Decls {
				if vd, ok := d.(*gnolang.ValueDecl); ok && !vd.Const && len(vd.Values) > 0 {
					for idx, ne := range vd.NameExprs {
						g1 := string(ne.Name)
						if g1 == "" || g1 == "_" || !t.pkgVarNames[ne.Name] {
							continue
						}
						valIdx := idx
						if len(vd.Values) == 1 {
							valIdx = 0
						}
						if valIdx < len(vd.Values) {
							for _, g2 := range t.rootGlobalExpr(vd.Values[valIdx], nil) {
								if linkGlobals(g1, g2) {
									changed = true
								}
							}
						}
					}
					continue
				}
				fd, ok := d.(*gnolang.FuncDecl)
				if !ok || len(fd.Body) == 0 {
					continue
				}
				mname := t.declName(fd)
				var namedRets []string
				for _, rf := range fd.Type.Results {
					if rf.Name != "" && rf.Name != "_" {
						namedRets = append(namedRets, string(rf.Name))
					}
				}
				aliases := map[string]map[string]bool{}
				for pi, pf := range fd.Type.Params {
					if pf.Name != "" && pf.Name != "_" {
						aliases[string(pf.Name)] = map[string]bool{fmt.Sprintf("\x01p%d", pi): true}
					}
				}
				blk := &gnolang.BlockStmt{Body: fd.Body}
				lhsRootLocal := func(e gnolang.Expr) string {
					for e != nil {
						switch x := e.(type) {
						case *gnolang.NameExpr:
							if t.ti != nil && t.ti.isGlobal(x.GetSpan()) {
								return ""
							}
							return string(x.Name)
						case *gnolang.SelectorExpr:
							e = x.X
						case *gnolang.IndexExpr:
							e = x.X
						case *gnolang.StarExpr:
							e = x.X
						case *gnolang.SliceExpr:
							e = x.X
						case *gnolang.TypeAssertExpr:
							e = x.X
						case *gnolang.RefExpr:
							e = x.X
						default:
							return ""
						}
					}
					return ""
				}
				// named: the local name may now be what gs are.
				named := func(name string, gs []string) (added bool) {
					if name == "" || name == "_" || len(gs) == 0 {
						return false
					}
					if aliases[name] == nil {
						aliases[name] = map[string]bool{}
					}
					for _, g := range gs {
						added = added || !aliases[name][g]
						aliases[name][g] = true
					}
					return added
				}
				// kept: a part of a package variable under to now holds what gs are.
				kept := func(to gnolang.Expr, gs []string) (added bool) {
					for _, g1 := range t.rootGlobalExpr(to, aliases) {
						if strings.HasPrefix(g1, "\x01") {
							continue
						}
						for _, g2 := range gs {
							if piStr, isP := strings.CutPrefix(g2, "\x01p"); !isP {
								added = linkGlobals(g1, g2) || added
							} else if pi, err := strconv.Atoi(piStr); err == nil {
								added = addParamGlobal(mname, pi, g1) || added
							}
						}
					}
					return added
				}
				for aChanged := true; aChanged; {
					aChanged = false
					gnolang.Transcribe(blk, func(_ []gnolang.Node, _ gnolang.TransField, _ int,
						n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
						if stage != gnolang.TRANS_ENTER {
							return n, gnolang.TRANS_CONTINUE
						}
						switch s := n.(type) {
						case *gnolang.FuncLitExpr: // who calls it is not known here
							for _, p := range s.Type.Params {
								aChanged = named(string(p.Name), t.globalsHolding(t.ti.at(p.Type.GetSpan()))) || aChanged
							}
						case *gnolang.AssignStmt:
							for idx, lhs := range s.Lhs {
								if len(s.Rhs) == 0 {
									continue
								}
								rhsIdx := idx
								if len(s.Rhs) == 1 {
									rhsIdx = 0
								}
								if rhsIdx >= len(s.Rhs) {
									continue
								}
								rhsGs := t.rootGlobalExpr(s.Rhs[rhsIdx], aliases)
								if len(rhsGs) == 0 {
									continue
								}
								if target := lhsRootLocal(lhs); target != "" && target != "_" {
									if aliases[target] == nil {
										aliases[target] = map[string]bool{}
									}
									for _, g := range rhsGs {
										if !aliases[target][g] {
											aliases[target][g] = true
											aChanged = true
										}
									}
								}
								for _, g1 := range t.rootGlobalExpr(lhs, aliases) {
									if strings.HasPrefix(g1, "\x01") {
										continue
									}
									for _, g2 := range rhsGs {
										if piStr, isP := strings.CutPrefix(g2, "\x01p"); isP {
											if pi, err := strconv.Atoi(piStr); err == nil && addParamGlobal(mname, pi, g1) {
												changed = true
											}
											continue
										}
										if linkGlobals(g1, g2) {
											changed = true
										}
									}
								}
							}
						case *gnolang.SwitchStmt: // its name is what it asks about
							aChanged = named(string(s.VarName), t.rootGlobalExpr(s.X, aliases)) || aChanged
						case *gnolang.CallExpr:
							if t.ti.builtin(s.Func) == "copy" && len(s.Args) == 2 {
								gs := t.rootGlobalExpr(s.Args[1], aliases)
								aChanged = named(lhsRootLocal(s.Args[0]), gs) || aChanged
								changed = kept(s.Args[0], gs) || changed
							}
							var callee string
							isMethodExpr := false
							switch fn := s.Func.(type) {
							case *gnolang.NameExpr:
								callee = ident(string(fn.Name))
							case *gnolang.SelectorExpr:
								callee = t.methodCallee(fn)
								if t.ti != nil && t.ti.denotesType(fn.X.GetSpan()) {
									isMethodExpr = true
								}
							default:
								unlisted(fn, 0) // a function value: what a literal keeps is seen in its body
							}
							if pmap := paramToGlobal[callee]; len(pmap) > 0 {
								for ai, arg := range s.Args {
									pi := ai
									if isMethodExpr {
										pi = ai - 1
									}
									gs := pmap[pi]
									if len(gs) == 0 {
										continue
									}
									argGs := t.rootGlobalExpr(arg, aliases)
									for g1 := range gs {
										for _, g2 := range argGs {
											if piStr, isP := strings.CutPrefix(g2, "\x01p"); isP {
												if pi, err := strconv.Atoi(piStr); err == nil && addParamGlobal(mname, pi, g1) {
													changed = true
												}
												continue
											}
											if linkGlobals(g1, g2) {
												changed = true
											}
										}
									}
								}
							}
						case *gnolang.RangeStmt:
							rhsGs := t.rootGlobalExpr(s.X, aliases)
							if len(rhsGs) == 0 {
								break
							}
							for _, lhs := range []gnolang.Expr{s.Key, s.Value} {
								if target := lhsRootLocal(lhs); target != "" && target != "_" {
									if aliases[target] == nil {
										aliases[target] = map[string]bool{}
									}
									for _, g := range rhsGs {
										if !aliases[target][g] {
											aliases[target][g] = true
											aChanged = true
										}
									}
								}
								if s.Op == gnolang.ASSIGN {
									for _, g1 := range t.rootGlobalExpr(lhs, aliases) {
										if strings.HasPrefix(g1, "\x01") {
											continue
										}
										for _, g2 := range rhsGs {
											if piStr, isP := strings.CutPrefix(g2, "\x01p"); isP {
												if pi, err := strconv.Atoi(piStr); err == nil && addParamGlobal(mname, pi, g1) {
													changed = true
												}
												continue
											}
											if linkGlobals(g1, g2) {
												changed = true
											}
										}
									}
								}
							}
						case *gnolang.ValueDecl:
							for idx, ne := range s.NameExprs {
								if len(s.Values) == 0 {
									continue
								}
								valIdx := idx
								if len(s.Values) == 1 {
									valIdx = 0
								}
								if valIdx < len(s.Values) {
									if gs := t.rootGlobalExpr(s.Values[valIdx], aliases); len(gs) > 0 {
										if aliases[string(ne.Name)] == nil {
											aliases[string(ne.Name)] = map[string]bool{}
										}
										for _, g := range gs {
											if !aliases[string(ne.Name)][g] {
												aliases[string(ne.Name)][g] = true
												aChanged = true
											}
										}
									}
								}
							}
						case *gnolang.IncDecStmt: // a number names nothing
						default:
							unlisted(n, kWrites|kBinds) // only what gives a name or a place a value
						}
						return n, gnolang.TRANS_CONTINUE
					})
				}
				gnolang.Transcribe(blk, func(_ []gnolang.Node, _ gnolang.TransField, _ int,
					n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
					if stage != gnolang.TRANS_ENTER {
						return n, gnolang.TRANS_CONTINUE
					}
					if _, isLit := n.(*gnolang.FuncLitExpr); isLit {
						return n, gnolang.TRANS_SKIP
					}
					if s, ok := n.(*gnolang.ReturnStmt); ok {
						addRet := func(g string) {
							if g == "" || strings.HasPrefix(g, "\x01") {
								return
							}
							if retSet[mname] == nil {
								retSet[mname] = map[string]bool{}
							}
							if !retSet[mname][g] {
								retSet[mname][g] = true
								changed = true
							}
						}
						if len(s.Results) == 0 {
							for _, nr := range namedRets {
								for g := range aliases[nr] {
									addRet(g)
								}
							}
						} else {
							for _, res := range s.Results {
								for _, g := range t.rootGlobalExpr(res, aliases) {
									addRet(g)
								}
							}
						}
					}
					return n, gnolang.TRANS_CONTINUE
				})
			}
		}
		// Transitively close globalAliases and propagate aliases into retSet.
		for tChanged := true; tChanged; {
			tChanged = false
			for a, bs := range globalAliases {
				for b := range bs {
					for c := range globalAliases[b] {
						if c != a && !globalAliases[a][c] {
							globalAliases[a][c] = true
							tChanged = true
							changed = true
						}
					}
				}
			}
		}
		for fn, gs := range retSet {
			for g := range gs {
				for h := range globalAliases[g] {
					if !retSet[fn][h] {
						retSet[fn][h] = true
						changed = true
					}
				}
			}
		}
	}
	t.fnRetGlobals = map[string][]string{}
	for fn, gs := range retSet {
		t.fnRetGlobals[fn] = slices.Sorted(maps.Keys(gs))
	}

	callees := map[string][]string{}
	dynMethods := map[string]bool{}
	for i, fn := range files {
		t.ti = tis[i]
		for _, d := range fn.Decls {
			fd, ok := d.(*gnolang.FuncDecl)
			if !ok || len(fd.Body) == 0 {
				continue
			}
			mname := t.declName(fd)
			var cs []string
			dyn := false
			m := t.stmtsMutateGlobals(fd.Body, &cs, &dyn)
			if len(m) > 0 {
				out[mname] = m
			}
			if dyn {
				dynMethods[mname] = true
			}
			if len(cs) > 0 {
				callees[mname] = cs
			}
		}
	}
	t.ti = saveTi
	// Dynamic/reentrant calls can only mutate package globals that are either
	// mutated somewhere in this package, exported, or addressed/aliased — never
	// unexported read-only globals that nothing in the package writes.
	if len(dynMethods) > 0 {
		writtenAnywhere := map[string]bool{}
		for gv := range t.pkgVarNames {
			g := string(gv)
			if token.IsExported(g) || t.globalAddressed[g] || t.globalCell[g] != "" || !t.unaliasedGlobal(g) {
				writtenAnywhere[g] = true
			}
		}
		for _, ms := range out {
			for g := range ms {
				writtenAnywhere[g] = true
			}
		}
		for _, ms := range t.globalWrit {
			for g := range ms {
				writtenAnywhere[g] = true
			}
		}
		for _, ms := range t.globalWrite {
			for g := range ms {
				writtenAnywhere[g] = true
			}
		}
		if len(writtenAnywhere) > 0 {
			for m := range dynMethods {
				if out[m] == nil {
					out[m] = map[string]bool{}
				}
				for g := range writtenAnywhere {
					out[m][g] = true
				}
			}
		}
	}
	for m, cs := range t.globalCalls {
		for c := range cs {
			callees[m] = append(callees[m], c)
		}
	}
	for changed := true; changed; {
		changed = false
		for caller, cs := range callees {
			for _, c := range cs {
				for g := range out[c] {
					if out[caller] == nil {
						out[caller] = map[string]bool{}
					}
					if !out[caller][g] {
						out[caller][g] = true
						changed = true
					}
				}
			}
		}
	}
	// Expand mutations across package-level / init-time global aliases
	// (e.g. `var alias = cfg; alias.V = 999` also mutates `cfg`).
	if len(globalAliases) > 0 {
		expand := func(m string, gs map[string]bool) {
			for g := range gs {
				for h := range globalAliases[g] {
					if out[m] == nil {
						out[m] = map[string]bool{}
					}
					out[m][h] = true
				}
			}
		}
		for m, gs := range out {
			// Snapshot keys before mutating out[m].
			snap := maps.Clone(gs)
			expand(m, snap)
		}
		for m, gs := range t.globalWrit {
			expand(m, gs)
		}
		for m, gs := range t.globalWrite {
			expand(m, gs)
		}
	}
	return out
}
