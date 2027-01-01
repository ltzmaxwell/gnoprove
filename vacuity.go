// A proof under a contract nothing can satisfy is a proof about nothing,
// and it reports success. This is the check for that: of every method, ask
// whether its precondition can be met at all.
package main

import (
	"fmt"
	"go/types"
	"io"
	"math/big"
	"os"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// vacuityOut is where reportVacuity, reportBodyVacuity, and reportNopanicIf
// write human-readable status lines. main sets it to os.Stderr under -output-json
// so stdout stays strictly valid JSON.
var vacuityOut io.Writer = os.Stdout

// vacuityProbe rewrites a generated program into one that asks that
// question. Each method keeps its preconditions, loses its postconditions,
// and gets `assert false` for a body. The reading is inverted: a probe that
// FAILS is the healthy one -- something can reach that line. A probe that
// verifies means the precondition is contradictory, so nothing can call the
// method and whatever was proved under it was proved of no execution.
//
// The returned probes say where each method begins and where its `assert
// false` landed, which is how the backend's positions are read back.
//
// A `// @ pure` function is emitted as a Viper `function`, which the method
// walk never sees, so each one named in pure also gets a synthetic entry
// method `name$pure`: its parameters and requires copied verbatim, its body
// `assert false`. A `$` cannot spell a Gno identifier, so it cannot collide.
func vacuityProbe(vpr string, pure []string) (string, []probe) {
	return vacuityProbeWithFacts(vpr, pure, nil)
}

func vacuityProbeWithFacts(vpr string, pure []string, facts *vacTypeFactSet) (string, []probe) {
	var out []string
	var probes []probe
	start := 0

	bodiedPreds := bodiedPredicateDecls(vpr)
	predByName := map[string]bodiedPred{}
	for _, pd := range bodiedPreds {
		predByName[pd.name] = pd
	}
	heapFields := declaredViperHeapFields(vpr)
	hasAloc := strings.Contains(vpr, "function aloc(")

	// Method body unfold counts: if a method body explicitly unfolds a
	// recursive predicate N times (e.g. `unfold Sneaky(6)`..`unfold Sneaky(0)`),
	// lift that method's vacuity probe depth so deep contradictions cannot hide
	// behind the default cap while keeping unrelated methods (like AVL) fast.
	bodyUnfolds := methodPredUnfoldCounts(vpr, predByName)

	emitTypeFacts := func(name string, reqLines []string) []string {
		if facts == nil || len(reqLines) == 0 {
			return nil
		}
		reqText := strings.Join(reqLines, "\n")
		expanded := reqText
		if len(predByName) > 0 {
			queue := []string{reqText}
			seenPred := map[string]bool{}
			for len(queue) > 0 {
				cur := queue[0]
				queue = queue[1:]
				for pName, pd := range predByName {
					if seenPred[pName] {
						continue
					}
					if strings.Contains(cur, pName+"(") {
						seenPred[pName] = true
						expanded += "\n" + pd.body
						queue = append(queue, pd.body)
					}
				}
			}
		}
		var res []string
		apply := func(fs []vacTypeFact) {
			for _, f := range fs {
				if f.needAloc && !hasAloc {
					continue
				}
				okFields := true
				for _, nf := range f.needFields {
					if !heapFields[nf] {
						okFields = false
						break
					}
				}
				if !okFields {
					continue
				}
				if f.paramName != "" &&
					!exprMentionsAny(expanded, map[string]bool{f.paramName: true}) &&
					!strings.Contains(expanded, f.paramName+"(") &&
					!strings.Contains(expanded, "."+f.paramName) {
					continue
				}
				res = append(res, f.lines...)
			}
		}
		apply(facts.byMethod[name])
		apply(facts.globals)
		return res
	}

	// emit the probe body for the method named, unfolding any required bodied
	// predicates first (so unsatisfiable concrete instantiations like Lie(0)
	// or implication-wrapped nested predicates like P() -> (true ==> Q(1))
	// are caught), inhaling Go-type sized-integer bounds for mentioned
	// parameters/containers/globals, and remembering where `assert false` landed.
	body := func(name string, reqLines []string) {
		out = append(out, "{")
		if len(predByName) > 0 && len(reqLines) > 0 {
			for _, u := range reqPredUnfoldsWithDepth(reqLines, predByName, bodyUnfolds[name]) {
				out = append(out, u)
			}
		}
		if tf := emitTypeFacts(name, reqLines); len(tf) > 0 {
			out = append(out, tf...)
		}
		out = append(out, "  assert false", "}")
		probes = append(probes, probe{name: name, start: start, assert: len(out) - 1})
	}

	type assumeMethod struct {
		name     string
		sigLine  string
		requires []string
		ensures  []string
	}
	var assumedMethods []assumeMethod
	var bodiedEnsMethods []assumeMethod

	const (
		copying = iota
		inContract
		inBody
	)
	state, name, depth := copying, "", 0
	var sigLine string
	var reqLines, ensLines, decLines []string
	var clauseKind string // "requires", "ensures", "decreases", ""
	inComment := false

	flushBodiless := func() {
		if len(ensLines) == 0 {
			// Stub with no ensures (only requires, or empty stub): probe in place.
			out = append(out, sigLine)
			start = len(out)
			out = append(out, reqLines...)
			out = append(out, decLines...)
			body(name, reqLines)
		} else {
			// Assumed contract with ensures: keep the bodiless declaration intact
			// so M$assume can call it and check that requires && ensures is
			// satisfiable, alongside M$pre for requires alone.
			out = append(out, sigLine)
			out = append(out, reqLines...)
			out = append(out, ensLines...)
			out = append(out, decLines...)
			assumedMethods = append(assumedMethods, assumeMethod{
				name:     name,
				sigLine:  sigLine,
				requires: append([]string(nil), reqLines...),
				ensures:  append([]string(nil), ensLines...),
			})
		}
		sigLine, reqLines, ensLines, decLines, clauseKind = "", nil, nil, nil, ""
	}

	for _, line := range strings.Split(vpr, "\n") {
		switch state {
		case inBody:
			// Count every brace in code, wherever it sits on the line: a raw
			// Viper body closes a block with `assert true }` or `} else {`,
			// and a brace in a comment or string is stripped first.
			if scanBraces(stripComment(line, &inComment), &depth) {
				state = copying
			}
		case inContract:
			switch {
			case strings.TrimSpace(line) == "{":
				out = append(out, sigLine)
				start = len(out)
				out = append(out, reqLines...)
				out = append(out, decLines...)
				body(name, reqLines)
				if len(ensLines) > 0 && name != "strLtTotal" && name != "strLtTrans" {
					bodiedEnsMethods = append(bodiedEnsMethods, assumeMethod{
						name:     name,
						sigLine:  sigLine,
						requires: append([]string(nil), reqLines...),
						ensures:  append([]string(nil), ensLines...),
					})
				}
				sigLine, reqLines, ensLines, decLines, clauseKind = "", nil, nil, nil, ""
				state, depth = inBody, 1
			case clauseStarts(line, "returns"):
				sigLine += " " + strings.TrimSpace(line)
			case clauseStarts(line, "requires"):
				reqLines = append(reqLines, line)
				clauseKind = "requires"
			case clauseStarts(line, "decreases"):
				decLines = append(decLines, line)
				clauseKind = "decreases"
			case clauseStarts(line, "ensures"):
				ensLines = append(ensLines, line)
				clauseKind = "ensures"
			case !startsDeclaration(line):
				// A clause continued onto the next line, kept with the clause
				// it belongs to. Raw Viper the author wrote may continue at any
				// indentation, column zero included.
				switch clauseKind {
				case "requires":
					reqLines = append(reqLines, line)
				case "decreases":
					decLines = append(decLines, line)
				case "ensures":
					ensLines = append(ensLines, line)
				}
			default:
				// no body: a method declared for something outside this
				// file. Its contract is assumed, so a contradiction in either
				// its requires or its ensures is the most dangerous kind.
				flushBodiless()
				if strings.HasPrefix(strings.TrimSpace(line), "method ") {
					name = probeMethodName(line)
					sigLine = strings.TrimSpace(line)
					state = inContract
					continue
				}
				out = append(out, line)
				state = copying
			}
		default:
			if strings.HasPrefix(strings.TrimSpace(line), "method ") {
				name = probeMethodName(line)
				sigLine = strings.TrimSpace(line)
				reqLines, ensLines, decLines, clauseKind = nil, nil, nil, ""
				state = inContract
				continue
			}
			out = append(out, line)
		}
	}
	if state == inContract {
		flushBodiless()
	}
	emitEnsUnfolds := func(ensLines []string, rets [][2]string, retVars []string) []string {
		if len(predByName) == 0 || len(ensLines) == 0 {
			return nil
		}
		var retParams []string
		for _, r := range rets {
			retParams = append(retParams, r[0])
		}
		sub := make([]string, len(ensLines))
		for i, l := range ensLines {
			if len(retParams) > 0 {
				sub[i] = substViperVars(l, retParams, retVars)
			} else {
				sub[i] = l
			}
		}
		return ensPredUnfolds(sub, predByName)
	}
	// Probes for assumed bodiless methods with ensures: check both requires
	// alone ($pre) and requires && ensures together ($assume), unfolding any
	// bodied predicates returned in ensures (V-04).
	for _, am := range assumedMethods {
		paramsRaw, paramNames, rets, ok := parseViperMethodSig(am.sigLine)
		if !ok {
			continue
		}
		start = len(out) + 1
		out = append(out, "method "+am.name+"__vprobe_pre"+paramsRaw)
		out = append(out, am.requires...)
		body(am.name, am.requires)

		start = len(out) + 1
		out = append(out, "method "+am.name+"__vprobe_assume"+paramsRaw)
		out = append(out, am.requires...)
		out = append(out, "{")
		used := map[string]bool{}
		for _, pn := range paramNames {
			used[pn] = true
		}
		var retVars []string
		for i, r := range rets {
			rv := fmt.Sprintf("vp_ret_%d", i)
			for used[rv] {
				rv += "_"
			}
			used[rv] = true
			out = append(out, fmt.Sprintf("  var %s: %s", rv, r[1]))
			retVars = append(retVars, rv)
		}
		call := fmt.Sprintf("%s(%s)", am.name, strings.Join(paramNames, ", "))
		if len(retVars) > 0 {
			out = append(out, "  "+strings.Join(retVars, ", ")+" := "+call)
		} else {
			out = append(out, "  "+call)
		}
		out = append(out, emitEnsUnfolds(am.ensures, rets, retVars)...)
		if tf := emitTypeFacts("", am.ensures); len(tf) > 0 {
			out = append(out, tf...)
		}
		out = append(out, "  assert false", "}")
		probes = append(probes, probe{name: am.name + " (assume)", start: start, assert: len(out) - 1})
	}
	// Probes for bodied methods with ensures: verify requires && ensures is
	// satisfiable (catches conditionally-contradictory pure funcs or
	// unsatisfiable predicates in ensures, V-03).
	for _, bm := range bodiedEnsMethods {
		paramsRaw, paramNames, rets, ok := parseViperMethodSig(bm.sigLine)
		if !ok {
			continue
		}
		specName := bm.name + "__vprobe_spec"
		specSig := strings.Replace(bm.sigLine, "method "+bm.name+"(", "method "+specName+"(", 1)
		if specSig == bm.sigLine {
			continue
		}
		// The probe starts at the spec method: a contract the backend rejects
		// there is this probe's, not a line belonging to no probe.
		start = len(out) + 1
		out = append(out, specSig)
		out = append(out, bm.requires...)
		out = append(out, bm.ensures...)

		out = append(out, "method "+bm.name+"__vprobe_post"+paramsRaw)
		out = append(out, bm.requires...)
		out = append(out, "{")
		used := map[string]bool{}
		for _, pn := range paramNames {
			used[pn] = true
		}
		var retVars []string
		for i, r := range rets {
			rv := fmt.Sprintf("vp_ret_%d", i)
			for used[rv] {
				rv += "_"
			}
			used[rv] = true
			out = append(out, fmt.Sprintf("  var %s: %s", rv, r[1]))
			retVars = append(retVars, rv)
		}
		call := fmt.Sprintf("%s(%s)", specName, strings.Join(paramNames, ", "))
		if len(retVars) > 0 {
			out = append(out, "  "+strings.Join(retVars, ", ")+" := "+call)
		} else {
			out = append(out, "  "+call)
		}
		out = append(out, emitEnsUnfolds(bm.ensures, rets, retVars)...)
		if tf := emitTypeFacts("", bm.ensures); len(tf) > 0 {
			out = append(out, tf...)
		}
		out = append(out, "  assert false", "}")
		probes = append(probes, probe{name: bm.name + " (ensures)", start: start, assert: len(out) - 1})
	}
	// Probes for bodiless assumed pure functions with ensures.
	for _, af := range assumedPureFunctionDecls(vpr) {
		start = len(out) + 1
		out = append(out, "method "+af.name+"__vprobe_assume"+af.params)
		out = append(out, af.requires...)
		out = append(out, "{")
		used := map[string]bool{}
		for _, pn := range af.paramNames {
			used[pn] = true
		}
		rv := "vp_ret_0"
		for used[rv] {
			rv += "_"
		}
		out = append(out, fmt.Sprintf("  var %s: %s", rv, af.retType))
		out = append(out, fmt.Sprintf("  %s := %s(%s)", rv, af.name, strings.Join(af.paramNames, ", ")))
		out = append(out, "  assert false", "}")
		probes = append(probes, probe{name: af.name + " (assume)", start: start, assert: len(out) - 1})
	}
	// The pure functions the translator emitted (including bodied ghost pure
	// functions): add each one's entry probe first, then (if it carries an
	// ensures clause) a second probe invoking it so an unsatisfiable `ensures`
	// (e.g. `ensures false` proved via a nested predicate) is caught as vacuous.
	for _, d := range pureFunctionDecls(vpr, pure) {
		start = len(out) + 1
		out = append(out, "method "+d.name+"$pure"+d.params)
		out = append(out, d.requires...)
		body(d.name, d.requires)
		if d.hasEns && d.retType != "" && d.validParams {
			start = len(out) + 1
			out = append(out, "method "+d.name+"__vprobe_pure_ens"+d.params)
			out = append(out, d.requires...)
			out = append(out, "{")
			used := map[string]bool{}
			for _, pn := range d.paramNames {
				used[pn] = true
			}
			rv := "vp_ret_0"
			for used[rv] {
				rv += "_"
			}
			out = append(out, fmt.Sprintf("  var %s: %s", rv, d.retType))
			out = append(out, fmt.Sprintf("  %s := %s(%s)", rv, d.name, strings.Join(d.paramNames, ", ")))
			out = append(out, "  assert false", "}")
			probes = append(probes, probe{name: d.name + " (ensures)", start: start, assert: len(out) - 1})
		}
	}
	// Probes for bodied predicates: an unsatisfiable predicate like
	// `predicate Impossible() { false }`, a multi-level chain `P() -> Q(1)`,
	// or an implication-wrapped chain `P() { true ==> Q(1) }` is opaque to
	// callers until unfolded, so unfold acc(P(args)) and recursively unfold
	// nested bodied predicate calls (including inside `cond ==> Q(...)` and
	// ternaries `cond ? A : B`, cycle-safe via visited) before assert false.
	for _, pd := range bodiedPreds {
		start = len(out) + 1
		out = append(out, "method "+pd.name+"__vprobe_pred"+pd.params)
		predCall := fmt.Sprintf("%s(%s)", pd.name, strings.Join(pd.paramNames, ", "))
		out = append(out, "  requires acc("+predCall+")")
		out = append(out, "{")
		out = append(out, "  unfold acc("+predCall+")")
		visits := map[string]int{pd.name: 1}
		seenCalls := map[string]bool{normPredCallKey(pd.name, pd.paramNames): true}
		budget := vacUnfoldBudget
		vwCounter := 0
		initBranch := 0
		if predIsBranching(pd, predByName) {
			initBranch = 1
		}
		out = append(out, nestedPredUnfolds(pd.body, predByName, visits, seenCalls, &budget, &vwCounter, initBranch, "  ", "", nil, nil)...)
		if tf := emitTypeFacts(pd.name+"__vprobe_pred", []string{pd.body}); len(tf) > 0 {
			out = append(out, tf...)
		}
		out = append(out, "  assert false", "}")
		probes = append(probes, probe{name: pd.name + " (predicate)", start: start, assert: len(out) - 1})
	}
	// Well-founded base-case probes for recursive predicate SCCs (G-06):
	// in Viper's iso-recursive separation logic, no recursive predicate (or
	// mutually-recursive cycle) can ever be finitely folded if replacing all
	// recursive calls within its SCC by `false` makes every member unsatisfiable.
	// This catches `Lie(N)` and `Br(N)` for ANY depth N in O(1) unfolds while
	// passing legitimate recursive predicates with a base case (e.g. AVL `Mem`).
	for sccIdx, scc := range recursivePredSCCs(bodiedPreds, predByName) {
		sccSet := map[string]bool{}
		for _, pn := range scc {
			sccSet[pn] = true
		}
		nonSCCPreds := map[string]bodiedPred{}
		for k, v := range predByName {
			if !sccSet[k] {
				nonSCCPreds[k] = v
			}
		}
		if len(scc) == 1 {
			pd := predByName[scc[0]]
			baseBody := replaceSCCPredCallsWithFalse(pd.body, sccSet)
			start = len(out) + 1
			out = append(out, "method "+pd.name+"__vprobe_wf"+pd.params)
			out = append(out, "  requires "+baseBody)
			out = append(out, "{")
			if len(nonSCCPreds) > 0 {
				budget := vacUnfoldBudget
				vwCounter := 0
				out = append(out, nestedPredUnfolds(baseBody, nonSCCPreds, map[string]int{}, map[string]bool{}, &budget, &vwCounter, 0, "  ", "", nil, nil)...)
			}
			if tf := emitTypeFacts(pd.name+"__vprobe_pred", []string{baseBody}); len(tf) > 0 {
				out = append(out, tf...)
			}
			out = append(out, "  assert false", "}")
			probes = append(probes, probe{name: pd.name + " (well-founded base case)", start: start, assert: len(out) - 1})
			continue
		}
		// Mutually-recursive SCC: well-founded iff at least one member has a
		// satisfiable base case. Branch on a free choice variable across members.
		probeName := fmt.Sprintf("vp_scc_%d__vprobe_wf", sccIdx)
		start = len(out) + 1
		out = append(out, fmt.Sprintf("method %s(vp_scc_choice: Int)", probeName))
		out = append(out, "{")
		for idx, pn := range scc {
			pd := predByName[pn]
			cond := fmt.Sprintf("if (vp_scc_choice == %d) {", idx)
			if idx > 0 {
				cond = fmt.Sprintf("} else if (vp_scc_choice == %d) {", idx)
			}
			out = append(out, "  "+cond)
			var freshNames []string
			paramDecls := parseParamNameTypes(pd.params)
			for pi, pt := range paramDecls {
				fn := fmt.Sprintf("vp_scc_%d_%d_%s", idx, pi, pt[0])
				freshNames = append(freshNames, fn)
				out = append(out, fmt.Sprintf("    var %s: %s", fn, pt[1]))
			}
			rawBase := replaceSCCPredCallsWithFalse(pd.body, sccSet)
			baseBody := rawBase
			if len(freshNames) == len(pd.paramNames) && len(freshNames) > 0 {
				baseBody = substViperVars(rawBase, pd.paramNames, freshNames)
			}
			out = append(out, "    inhale "+baseBody)
			if len(nonSCCPreds) > 0 {
				budget := vacUnfoldBudget
				vwCounter := 0
				out = append(out, nestedPredUnfolds(baseBody, nonSCCPreds, map[string]int{}, map[string]bool{}, &budget, &vwCounter, 0, "    ", "", nil, nil)...)
			}
			if tf := emitTypeFacts(pd.name+"__vprobe_pred", []string{rawBase}); len(tf) > 0 {
				for _, l := range tf {
					if len(freshNames) == len(pd.paramNames) && len(freshNames) > 0 {
						l = substViperVars(l, pd.paramNames, freshNames)
					}
					out = append(out, "  "+l)
				}
			}
		}
		out = append(out, "  } else {", "    assume false", "  }")
		out = append(out, "  assert false", "}")
		probes = append(probes, probe{name: strings.Join(scc, "/") + " (well-founded base case)", start: start, assert: len(out) - 1})
	}
	text := strings.Join(out, "\n")
	for _, w := range intWidths {
		if strings.Contains(text, "in"+w+"(") && !strings.Contains(text, "function in"+w+"(") {
			lo, hi := widthBounds(w)
			text += fmt.Sprintf("\nfunction in%s(a: Int): Bool { %s <= a && a <= %s }\n", w, lo, hi)
		}
	}
	return text, withOtherMembers(text, probes)
}

const (
	vacMaxLinearDepth = 5
	vacMaxBranchDepth = 1
	vacUnfoldBudget   = 24
)

// predIsBranching reports whether p's body invokes more than one bodied
// predicate (such as a binary tree predicate calling itself twice or a wrapper
// like MemS calling Mem twice). Limiting total branching depth across all
// predicates prevents exponential path blowup on tree specs like AVL while
// still unfolding branching predicates one level into their children (catching
// B(1) -> B(0) -> false) and keeping full linear depth (vacMaxLinearDepth).
func predIsBranching(p bodiedPred, preds map[string]bodiedPred) bool {
	count := 0
	for name := range preds {
		count += strings.Count(p.body, name+"(")
		if count > 1 {
			return true
		}
	}
	return false
}

func normPredCallKey(name string, args []string) string {
	var b strings.Builder
	b.WriteString(name)
	b.WriteByte('(')
	for i, a := range args {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(strings.ReplaceAll(strings.TrimSpace(a), " ", ""))
	}
	b.WriteByte(')')
	return b.String()
}

func clausePredUnfolds(lines []string, kw string, preds map[string]bodiedPred) []string {
	return clausePredUnfoldsWithDepth(lines, kw, preds, nil)
}

func clausePredUnfoldsWithDepth(lines []string, kw string, preds map[string]bodiedPred, extraDepth map[string]int) []string {
	var exprs []string
	var cur strings.Builder
	flush := func() {
		if s := strings.TrimSpace(cur.String()); s != "" {
			exprs = append(exprs, s)
		}
		cur.Reset()
	}
	for _, line := range lines {
		t := strings.TrimSpace(line)
		if idx := strings.Index(t, "//"); idx >= 0 {
			t = strings.TrimSpace(t[:idx])
		}
		if t == "" {
			continue
		}
		if rest, ok := cutSpecKW(t, kw); ok {
			flush()
			cur.WriteString(rest)
		} else {
			cur.WriteByte(' ')
			cur.WriteString(t)
		}
	}
	flush()
	var out []string
	vwCounter := 0
	constEnv := extractConstScalarEnv(exprs)
	effExtra := map[string]int{}
	for k, v := range extraDepth {
		effExtra[k] = v
	}
	if len(exprs) > 0 && len(preds) > 0 {
		joined := strings.Join(exprs, " && ")
		for _, m := range reCall.FindAllStringSubmatchIndex(joined, -1) {
			if m[2] > 0 && (joined[m[2]-1] == '.' || isWordByte(joined[m[2]-1])) {
				continue
			}
			pName := joined[m[2]:m[3]]
			pd, ok := preds[pName]
			if !ok || predIsBranching(pd, preds) {
				continue
			}
			openIdx := m[1] - 1
			closeIdx := parenClose(joined, openIdx)
			if closeIdx <= openIdx {
				continue
			}
			args := splitViperList(joined[openIdx+1 : closeIdx])
			for _, a := range args {
				sub := stripOuterViperParens(substConstEnv(a, constEnv))
				if n, err := strconv.Atoi(sub); err == nil && n > vacMaxLinearDepth {
					want := n + 2
					if want > 64 {
						want = 64
					}
					if want > effExtra[pName] {
						effExtra[pName] = want
					}
				}
			}
		}
	}
	budget := vacUnfoldBudget
	for _, d := range effExtra {
		if d > vacMaxLinearDepth {
			if d > 64 {
				d = 64
			}
			budget += d
		}
	}
	if budget > 128 {
		budget = 128
	}
	if len(exprs) > 0 {
		joined := strings.Join(exprs, " && ")
		out = append(out, nestedPredUnfolds(joined, preds, map[string]int{}, map[string]bool{}, &budget, &vwCounter, 0, "  ", "", effExtra, constEnv)...)
	}
	return out
}

// reqPredUnfolds extracts top-level `requires` expressions and produces unfold
// statements for any bodied predicate instances they grant.
func reqPredUnfolds(reqLines []string, preds map[string]bodiedPred) []string {
	return clausePredUnfoldsWithDepth(reqLines, "requires", preds, nil)
}

func reqPredUnfoldsWithDepth(reqLines []string, preds map[string]bodiedPred, extraDepth map[string]int) []string {
	return clausePredUnfoldsWithDepth(reqLines, "requires", preds, extraDepth)
}

// ensPredUnfolds extracts top-level `ensures` expressions and produces unfold
// statements for any bodied predicate instances they grant.
func ensPredUnfolds(ensLines []string, preds map[string]bodiedPred) []string {
	return clausePredUnfolds(ensLines, "ensures", preds)
}

// scaleVacPerm multiplies an enclosing unfold permission by an inner predicate
// permission using arbitrary-precision rationals so nested fractional
// permissions can never overflow int64 or divide by zero (S-01).
func scaleVacPerm(outer, inner string) string {
	o := strings.TrimSpace(outer)
	i := strings.TrimSpace(inner)
	if o == "write" {
		o = ""
	}
	if i == "write" {
		i = ""
	}
	if o == "" {
		return i
	}
	if i == "" {
		return o
	}
	if o == "wildcard" || i == "wildcard" {
		return "wildcard"
	}
	parseFrac := func(s string) (*big.Rat, bool) {
		s = strings.TrimSpace(s)
		if s == "" {
			return nil, false
		}
		if aStr, bStr, ok := strings.Cut(s, "/"); ok {
			a, ok1 := new(big.Int).SetString(strings.TrimSpace(aStr), 10)
			b, ok2 := new(big.Int).SetString(strings.TrimSpace(bStr), 10)
			if !ok1 || !ok2 || a.Sign() <= 0 || b.Sign() <= 0 {
				return nil, false
			}
			return new(big.Rat).SetFrac(a, b), true
		}
		v, ok := new(big.Int).SetString(s, 10)
		if !ok || v.Sign() <= 0 {
			return nil, false
		}
		return new(big.Rat).SetInt(v), true
	}
	r1, ok1 := parseFrac(o)
	r2, ok2 := parseFrac(i)
	if !ok1 || !ok2 {
		return "wildcard"
	}
	prod := new(big.Rat).Mul(r1, r2)
	if !prod.Num().IsInt64() || !prod.Denom().IsInt64() {
		return "wildcard"
	}
	if prod.IsInt() {
		if prod.Num().Cmp(big.NewInt(1)) == 0 {
			return ""
		}
		return prod.Num().String()
	}
	return prod.Num().String() + "/" + prod.Denom().String()
}

// splitTopTernary splits `cond ? thenBr : elseBr` at the top-level `?` and matching `:`.
func splitTopTernary(s string) (cond, thenBr, elseBr string, ok bool) {
	depth := 0
	qPos := -1
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		case '?':
			if depth == 0 && qPos < 0 {
				qPos = i
			}
		}
	}
	if qPos < 0 {
		return "", "", "", false
	}
	// Find matching ':' at depth 0, balancing nested ternaries.
	depth, qDepth := 0, 0
	cPos := -1
	for i := qPos + 1; i < len(s); i++ {
		switch s[i] {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		case '?':
			if depth == 0 {
				qDepth++
			}
		case ':':
			if depth == 0 {
				// Skip `::` quantifier separator.
				if i+1 < len(s) && s[i+1] == ':' {
					i++
					continue
				}
				if qDepth == 0 {
					cPos = i
					goto found
				}
				qDepth--
			}
		}
	}
found:
	if cPos < 0 {
		return "", "", "", false
	}
	return strings.TrimSpace(s[:qPos]), strings.TrimSpace(s[qPos+1 : cPos]), strings.TrimSpace(s[cPos+1:]), true
}

var reWildcardWord = regexp.MustCompile(`\bwildcard\b`)

// stripUnfoldingHeaders removes `unfolding <pred> in` prefixes (which are pure
// expressions in Viper, legal inside `if` conditions) so isImpureViperCond
// only rejects bare `acc(...)` / `wildcard` assertions outside unfolding.
func stripUnfoldingHeaders(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		if strings.HasPrefix(s[i:], "unfolding") &&
			(i == 0 || !isWordByte(s[i-1])) &&
			(i+9 < len(s) && !isWordByte(s[i+9])) {
			j := i + 9
			for j < len(s) && (s[j] == ' ' || s[j] == '\t' || s[j] == '\n') {
				j++
			}
			// Skip predicate access `acc(...)` or `Name(...)`.
			k := j
			for k < len(s) && isWordByte(s[k]) {
				k++
			}
			if k < len(s) && s[k] == '(' {
				closeIdx := parenClose(s, k)
				if closeIdx > k {
					j = closeIdx + 1
					for j < len(s) && (s[j] == ' ' || s[j] == '\t' || s[j] == '\n') {
						j++
					}
					if strings.HasPrefix(s[j:], "in") && (j+2 == len(s) || !isWordByte(s[j+2])) {
						b.WriteByte(' ')
						i = j + 2
						continue
					}
				}
			}
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

func isImpureViperCond(cond string) bool {
	stripped := stripUnfoldingHeaders(cond)
	if strings.Contains(stripped, "acc(") {
		return true
	}
	return reWildcardWord.MatchString(stripped)
}

// parseViperLet parses `let v == (expr) in body` (or `let v == expr in body`)
// at depth 0, returning (v, expr, body, true).
func parseViperLet(s string) (varName, rhs, body string, ok bool) {
	s = stripOuterViperParens(s)
	if !strings.HasPrefix(s, "let ") {
		return "", "", "", false
	}
	rest := strings.TrimSpace(s[4:])
	eq := strings.Index(rest, "==")
	if eq <= 0 {
		return "", "", "", false
	}
	varName = strings.TrimSpace(rest[:eq])
	if !isSimpleViperIdent(varName) {
		return "", "", "", false
	}
	afterEq := strings.TrimSpace(rest[eq+2:])
	depth := 0
	for i := 0; i < len(afterEq); i++ {
		switch afterEq[i] {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		}
		if depth == 0 && strings.HasPrefix(afterEq[i:], "in") &&
			(i > 0 && !isWordByte(afterEq[i-1])) &&
			(i+2 < len(afterEq) && !isWordByte(afterEq[i+2])) {
			rhs = stripOuterViperParens(afterEq[:i])
			body = strings.TrimSpace(afterEq[i+2:])
			if rhs != "" && body != "" {
				return varName, rhs, body, true
			}
			return "", "", "", false
		}
	}
	return "", "", "", false
}

func isSimpleViperIdent(s string) bool {
	if s == "" {
		return false
	}
	if s[0] >= '0' && s[0] <= '9' {
		return false
	}
	for i := 0; i < len(s); i++ {
		if !isWordByte(s[i]) {
			return false
		}
	}
	switch s {
	case "true", "false", "null", "none", "write", "wildcard":
		return false
	}
	return true
}

func substConstEnv(expr string, env map[string]string) string {
	if len(env) == 0 {
		return expr
	}
	keys := make([]string, 0, len(env))
	for k := range env {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	vals := make([]string, len(keys))
	for i, k := range keys {
		vals[i] = env[k]
	}
	return substViperVars(expr, keys, vals)
}

func allConstScalarArgsWithEnv(args []string, env map[string]string) bool {
	if len(args) == 0 {
		return false
	}
	if len(env) == 0 {
		return allConstScalarArgs(args)
	}
	sub := make([]string, len(args))
	for i, a := range args {
		sub[i] = substConstEnv(a, env)
	}
	return allConstScalarArgs(sub)
}

// extractConstScalarEnv collects top-level `v == <constScalar>` equalities
// across conjuncts (transitively) so `requires n == 3; requires Trap(n)` treats
// `n` as a known scalar constant for bounded branching predicate unfolding.
func extractConstScalarEnv(exprs []string) map[string]string {
	var conjs []string
	for _, e := range exprs {
		for _, c := range splitClauseAt(stripOuterViperParens(e), "&&") {
			c = stripOuterViperParens(c)
			if c != "" {
				conjs = append(conjs, c)
			}
		}
	}
	env := map[string]string{}
	for changed := true; changed; {
		changed = false
		for _, c := range conjs {
			lhs, op, rhs, ok := splitTopComparison(c)
			if !ok || op != "==" {
				continue
			}
			lhs = stripOuterViperParens(lhs)
			rhs = stripOuterViperParens(rhs)
			if isSimpleViperIdent(lhs) && env[lhs] == "" && allConstScalarArgsWithEnv([]string{rhs}, env) {
				env[lhs] = "(" + substConstEnv(rhs, env) + ")"
				changed = true
			} else if isSimpleViperIdent(rhs) && env[rhs] == "" && allConstScalarArgsWithEnv([]string{lhs}, env) {
				env[rhs] = "(" + substConstEnv(lhs, env) + ")"
				changed = true
			}
		}
	}
	if len(env) == 0 {
		return nil
	}
	return env
}

func mergeConstScalarEnv(base map[string]string, cond string) map[string]string {
	add := extractConstScalarEnv([]string{cond})
	if len(add) == 0 {
		return base
	}
	out := map[string]string{}
	for k, v := range base {
		out[k] = v
	}
	for k, v := range add {
		if out[k] == "" {
			out[k] = v
		}
	}
	return out
}

// predAllScalarParams reports whether every formal parameter of p has a pure
// non-Ref scalar type (Int, Bool, or Seq[Int]), i.e. never a heap/tree Ref.
func predAllScalarParams(p bodiedPred) bool {
	decls := parseParamNameTypes(p.params)
	if len(decls) == 0 {
		return false
	}
	for _, pt := range decls {
		switch pt[1] {
		case "Int", "Bool", "Seq[Int]":
		default:
			return false
		}
	}
	return true
}

func exprMentionsAny(expr string, names map[string]bool) bool {
	isWord := func(c byte) bool {
		return c == '_' || c == '$' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
	}
	for i := 0; i < len(expr); {
		if isWord(expr[i]) && (expr[i] < '0' || expr[i] > '9') {
			j := i + 1
			for j < len(expr) && isWord(expr[j]) {
				j++
			}
			prevDot := i > 0 && expr[i-1] == '.'
			nextParen := j < len(expr) && expr[j] == '('
			if !prevDot && !nextParen && names[expr[i:j]] {
				return true
			}
			i = j
			continue
		}
		i++
	}
	return false
}

func stripOuterViperParens(s string) string {
	s = strings.TrimSpace(s)
	for strings.HasPrefix(s, "(") && parenClose(s, 0) == len(s)-1 {
		s = strings.TrimSpace(s[1 : len(s)-1])
	}
	return s
}

func splitTopComparison(c string) (lhs, op, rhs string, ok bool) {
	c = stripOuterViperParens(c)
	depth := 0
	for i := 0; i < len(c); i++ {
		switch c[i] {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		}
		if depth != 0 {
			continue
		}
		for _, tok := range []string{"==", "<=", ">=", "<", ">"} {
			if !strings.HasPrefix(c[i:], tok) {
				continue
			}
			// Avoid matching `==>` or `!=` or `:=` or `<`/`>` inside `<=`/`>=`.
			if tok == "==" && i+2 < len(c) && c[i+2] == '>' {
				continue
			}
			if (tok == "<" || tok == ">") && i+1 < len(c) && c[i+1] == '=' {
				continue
			}
			if tok == "==" && i > 0 && (c[i-1] == '!' || c[i-1] == '<' || c[i-1] == '>' || c[i-1] == '=') {
				continue
			}
			return strings.TrimSpace(c[:i]), tok, strings.TrimSpace(c[i+len(tok):]), true
		}
	}
	return "", "", "", false
}

// extractQuantWitnesses extracts up to 2 concrete Int witnesses (e.g., lower
// and upper bounds from `0 <= k && k <= 1`, or equality `k == 0`) for binder
// name from top-level && conjuncts of cond.
func extractQuantWitnesses(name, typ, cond string, boundSet map[string]bool) []string {
	if typ != "Int" {
		return nil
	}
	if strings.TrimSpace(cond) == "" {
		return []string{"0"}
	}
	var eqW string
	var bounds []string
	addBound := func(w string) {
		if w == "" || slices.Contains(bounds, w) {
			return
		}
		if len(bounds) < 2 {
			bounds = append(bounds, w)
		}
	}
	for _, conj := range splitClauseAt(cond, "&&") {
		lhs, op, rhs, ok := splitTopComparison(conj)
		if !ok {
			continue
		}
		lhs = stripOuterViperParens(lhs)
		rhs = stripOuterViperParens(rhs)
		switch {
		case lhs == name && !exprMentionsAny(rhs, boundSet):
			switch op {
			case "==":
				eqW = rhs
			case ">=", "<=":
				addBound(rhs)
			case ">":
				addBound("((" + rhs + ") + 1)")
			case "<":
				addBound("((" + rhs + ") - 1)")
			}
		case rhs == name && !exprMentionsAny(lhs, boundSet):
			switch op {
			case "==":
				eqW = lhs
			case "<=", ">=":
				addBound(lhs)
			case "<":
				addBound("((" + lhs + ") + 1)")
			case ">":
				addBound("((" + lhs + ") - 1)")
			}
		}
	}
	if eqW != "" {
		return []string{eqW}
	}
	return bounds
}

// pureQuantPredConstraints extracts heap-free pure boolean constraints implied
// by bodied predicate applications in rhs (e.g. `BadAtOne(k)` with body
// `k != 1` yields `(k != 1)`). Returning a pure formula lets the vacuity probe
// inhale `forall k :: cond ==> pureBody(P(k))`, catching quantified predicates
// that fail at only one index in a range (such as `0 <= k <= 1` failing at 1).
func pureQuantPredConstraints(rhs string, preds map[string]bodiedPred) string {
	var parts []string
	isPureHeapFree := func(e string) bool {
		if e == "" || strings.Contains(e, "acc(") || strings.Contains(e, "unfolding ") || strings.Contains(e, ".") {
			return false
		}
		for pn := range preds {
			if strings.Contains(e, pn+"(") {
				return false
			}
		}
		return true
	}
	for _, conj := range splitClauseAt(rhs, "&&") {
		c := stripOuterViperParens(strings.TrimSpace(conj))
		if strings.HasPrefix(c, "acc(") {
			if cl := parenClose(c, 3); cl > 4 {
				inner := strings.TrimSpace(c[4:cl])
				if args := splitViperList(inner); len(args) >= 1 {
					c = stripOuterViperParens(strings.TrimSpace(args[0]))
				}
			}
		}
		open := strings.IndexByte(c, '(')
		if open <= 0 || !strings.HasSuffix(c, ")") || parenClose(c, open) != len(c)-1 {
			continue
		}
		pName := strings.TrimSpace(c[:open])
		pd, ok := preds[pName]
		if !ok {
			continue
		}
		callArgs := splitViperList(c[open+1 : len(c)-1])
		if len(callArgs) != len(pd.paramNames) {
			continue
		}
		var pureBodyParts []string
		for _, bc := range splitClauseAt(pd.body, "&&") {
			bc = strings.TrimSpace(bc)
			if isPureHeapFree(bc) {
				pureBodyParts = append(pureBodyParts, "("+substViperVars(bc, pd.paramNames, callArgs)+")")
			}
		}
		if len(pureBodyParts) > 0 {
			parts = append(parts, "("+strings.Join(pureBodyParts, " && ")+")")
		}
	}
	return strings.Join(parts, " && ")
}

// unfoldQuantifiedPred instantiates quantified predicate preconditions
// `forall k: T :: { trig } cond ==> acc(P(k))` (V-02) with universal pure
// constraints (catching single-point contradictions anywhere in the domain),
// concrete endpoint witnesses, and an existential fallback. Returns nil when
// rhs contains no bodied predicate calls (e.g., slice/array `accAll`).
func unfoldQuantifiedPred(c string, preds map[string]bodiedPred, visits map[string]int, seenCalls map[string]bool, budget *int, vwCounter *int, branchDepth int, indent, outerPerm string, extraDepth map[string]int, constEnv map[string]string) []string {
	rest := strings.TrimSpace(strings.TrimPrefix(c, "forall "))
	sep := strings.Index(rest, "::")
	if sep < 0 {
		return nil
	}
	bindersRaw := strings.TrimSpace(rest[:sep])
	qBody := strings.TrimSpace(rest[sep+2:])
	// Strip leading Viper triggers `{ ... }`.
	for strings.HasPrefix(qBody, "{") {
		depth := 0
		end := -1
		for i := 0; i < len(qBody); i++ {
			switch qBody[i] {
			case '{':
				depth++
			case '}':
				depth--
				if depth == 0 {
					end = i
					goto closedTrig
				}
			}
		}
	closedTrig:
		if end < 0 {
			return nil
		}
		qBody = strings.TrimSpace(qBody[end+1:])
	}
	qBody = stripOuterViperParens(qBody)
	if qBody == "" {
		return nil
	}
	var binderNames, binderTypes []string
	boundSet := map[string]bool{}
	for _, b := range splitViperList(bindersRaw) {
		bn, bt, ok := strings.Cut(b, ":")
		if !ok {
			return nil
		}
		bn = strings.TrimSpace(bn)
		bt = strings.TrimSpace(bt)
		if bn == "" || bt == "" {
			return nil
		}
		binderNames = append(binderNames, bn)
		binderTypes = append(binderTypes, bt)
		boundSet[bn] = true
	}
	if len(binderNames) == 0 {
		return nil
	}
	cond, rhs := "", qBody
	if imp := splitClauseAt(qBody, "==>"); len(imp) > 1 {
		cond = strings.TrimSpace(imp[0])
		rhs = strings.TrimSpace(strings.Join(imp[1:], " ==> "))
	}
	if cond != "" && isImpureViperCond(cond) {
		return nil
	}
	var pureUniversal []string
	if pureC := pureQuantPredConstraints(rhs, preds); pureC != "" {
		if cond == "" {
			pureUniversal = append(pureUniversal, fmt.Sprintf("%sinhale (forall %s :: %s)", indent, bindersRaw, pureC))
		} else {
			pureUniversal = append(pureUniversal, fmt.Sprintf("%sinhale (forall %s :: (%s) ==> (%s))", indent, bindersRaw, cond, pureC))
		}
	}
	// Check whether all binders have concrete witnesses (collecting up to 2
	// endpoint tuples when a single Int binder has both lower and upper bounds).
	witnessLists := make([][]string, len(binderNames))
	allConcrete := true
	for i := range binderNames {
		ws := extractQuantWitnesses(binderNames[i], binderTypes[i], cond, boundSet)
		if len(ws) == 0 {
			allConcrete = false
			break
		}
		witnessLists[i] = ws
	}
	makeExistential := func(exIndent string) []string {
		var wVars []string
		for range binderNames {
			wVars = append(wVars, fmt.Sprintf("vp_w_%d", *vwCounter))
			*vwCounter++
		}
		innerIndent := exIndent + "  "
		if cond == "" {
			innerIndent = exIndent
		}
		exRhs := substViperVars(rhs, binderNames, wVars)
		exInner := nestedPredUnfolds(exRhs, preds, visits, seenCalls, budget, vwCounter, branchDepth, innerIndent, outerPerm, extraDepth, constEnv)
		if len(exInner) == 0 {
			return nil
		}
		var block []string
		if cond == "" {
			for i, wv := range wVars {
				block = append(block, fmt.Sprintf("%svar %s: %s", exIndent, wv, binderTypes[i]))
			}
			block = append(block, exInner...)
			return block
		}
		exCond := substViperVars(cond, binderNames, wVars)
		block = append(block, fmt.Sprintf("%sif (exists %s :: (%s)) {", exIndent, bindersRaw, cond))
		for i, wv := range wVars {
			block = append(block, fmt.Sprintf("%s  var %s: %s", exIndent, wv, binderTypes[i]))
		}
		block = append(block, fmt.Sprintf("%s  inhale (%s)", exIndent, exCond))
		block = append(block, exInner...)
		block = append(block, exIndent+"}")
		return block
	}

	if allConcrete {
		witnesses := make([]string, len(binderNames))
		for i, ws := range witnessLists {
			witnesses[i] = ws[0]
		}
		subRhs := substViperVars(rhs, binderNames, witnesses)
		innerIndent := indent
		if cond != "" {
			innerIndent = indent + "  "
		}
		inner := nestedPredUnfolds(subRhs, preds, visits, seenCalls, budget, vwCounter, branchDepth, innerIndent, outerPerm, extraDepth, constEnv)
		if len(inner) == 0 {
			return pureUniversal
		}
		var out []string
		out = append(out, pureUniversal...)
		if cond == "" {
			out = append(out, inner...)
			return out
		}
		subCond := substViperVars(cond, binderNames, witnesses)
		out = append(out, indent+"if ("+subCond+") {")
		out = append(out, inner...)
		if exBlock := makeExistential(indent + "  "); len(exBlock) > 0 {
			out = append(out, indent+"} else {")
			out = append(out, exBlock...)
		}
		out = append(out, indent+"}")
		// If a single Int binder has a second distinct endpoint (e.g. upper bound
		// `1` alongside lower bound `0` in `0 <= k && k <= 1`), unfold it too when
		// distinct so resource contradictions at the upper endpoint are caught.
		if len(binderNames) == 1 && len(witnessLists[0]) > 1 {
			w0, w1 := witnessLists[0][0], witnessLists[0][1]
			subRhs2 := substViperVars(rhs, binderNames, []string{w1})
			inner2 := nestedPredUnfolds(subRhs2, preds, visits, seenCalls, budget, vwCounter, branchDepth, indent+"  ", outerPerm, extraDepth, constEnv)
			if len(inner2) > 0 {
				subCond2 := substViperVars(cond, binderNames, []string{w1})
				out = append(out, fmt.Sprintf("%sif ((%s) && !((%s) == (%s))) {", indent, subCond2, w1, w0))
				out = append(out, inner2...)
				out = append(out, indent+"}")
			}
		}
		return out
	}
	ex := makeExistential(indent)
	if len(pureUniversal) == 0 {
		return ex
	}
	return append(pureUniversal, ex...)
}

// nestedPredUnfolds collects `unfold acc(Q(args), perm)` statements (guarded
// by `if (cond) { ... }` when inside an implication `cond ==> rhs`, ternary
// `cond ? a : b`, or quantified permission `forall k: T :: cond ==> acc(Q(k))`)
// for bodied predicate calls in body, recursing into Q's body up to a bounded
// per-predicate depth so recursive predicates like `R(1) -> R(0) -> false` are
// caught (V-01, V-02) while guaranteeing termination and bounded probe size.
func nestedPredUnfolds(body string, preds map[string]bodiedPred, visits map[string]int, seenCalls map[string]bool, budget *int, vwCounter *int, branchDepth int, indent, outerPerm string, extraDepth map[string]int, constEnv map[string]string) []string {
	body = stripOuterViperParens(body)
	if body == "" || *budget <= 0 {
		return nil
	}
	// Run unfolding-guarded conjuncts first, then other guarded/quantified/let
	// conjuncts, then bare unconditional unfolds so any `unfolding Q() in ...`
	// or pure-function guard reading a sibling predicate still sees it folded.
	var unfoldingConjs, guardedConjs, directConjs []string
	for _, conj := range splitClauseAt(body, "&&") {
		c := stripOuterViperParens(conj)
		if c == "" {
			continue
		}
		isGuarded := strings.HasPrefix(c, "forall ") || strings.HasPrefix(c, "let ") || len(splitClauseAt(c, "==>")) > 1
		if !isGuarded {
			if _, _, _, ok := splitTopTernary(c); ok {
				isGuarded = true
			}
		}
		if isGuarded && strings.Contains(c, "unfolding ") {
			unfoldingConjs = append(unfoldingConjs, c)
		} else if isGuarded {
			guardedConjs = append(guardedConjs, c)
		} else {
			directConjs = append(directConjs, c)
		}
	}
	ordered := append(append(unfoldingConjs, guardedConjs...), directConjs...)

	var out []string
	spineFollowed := map[string]bool{}
	for _, c := range ordered {
		if *budget <= 0 {
			break
		}
		if strings.HasPrefix(c, "exists ") {
			continue
		}
		if letVar, letExpr, letBody, ok := parseViperLet(c); ok {
			if !isImpureViperCond(letExpr) {
				sub := substViperVars(letBody, []string{letVar}, []string{letExpr})
				out = append(out, nestedPredUnfolds(sub, preds, visits, seenCalls, budget, vwCounter, branchDepth, indent, outerPerm, extraDepth, constEnv)...)
			}
			continue
		}
		if strings.HasPrefix(c, "forall ") {
			out = append(out, unfoldQuantifiedPred(c, preds, visits, seenCalls, budget, vwCounter, branchDepth, indent, outerPerm, extraDepth, constEnv)...)
			continue
		}
		// Conditional implication `cond ==> rhs` MUST be checked before `||`:
		// in Viper precedence `||` binds tighter than `==>`, so `a || b ==> P(1)`
		// means `(a || b) ==> P(1)`.
		if imp := splitClauseAt(c, "==>"); len(imp) > 1 {
			cond := strings.TrimSpace(imp[0])
			rhs := strings.TrimSpace(strings.Join(imp[1:], " ==> "))
			if cond != "" && !strings.HasPrefix(cond, "forall ") && !strings.HasPrefix(cond, "exists ") && !isImpureViperCond(cond) {
				branchEnv := mergeConstScalarEnv(constEnv, cond)
				inner := nestedPredUnfolds(rhs, preds, visits, seenCalls, budget, vwCounter, branchDepth, indent+"  ", outerPerm, extraDepth, branchEnv)
				if len(inner) > 0 {
					out = append(out, indent+"if ("+cond+") {")
					out = append(out, inner...)
					out = append(out, indent+"}")
				}
			}
			continue
		}
		// Ternary `cond ? thenBr : elseBr` also binds looser than `||`.
		if cond, thenBr, elseBr, ok := splitTopTernary(c); ok {
			if cond != "" && !strings.HasPrefix(cond, "forall ") && !strings.HasPrefix(cond, "exists ") && !isImpureViperCond(cond) {
				thenEnv := mergeConstScalarEnv(constEnv, cond)
				tIn := nestedPredUnfolds(thenBr, preds, visits, seenCalls, budget, vwCounter, branchDepth, indent+"  ", outerPerm, extraDepth, thenEnv)
				eIn := nestedPredUnfolds(elseBr, preds, visits, seenCalls, budget, vwCounter, branchDepth, indent+"  ", outerPerm, extraDepth, constEnv)
				if len(tIn) > 0 || len(eIn) > 0 {
					out = append(out, indent+"if ("+cond+") {")
					out = append(out, tIn...)
					if len(eIn) > 0 {
						out = append(out, indent+"} else {")
						out = append(out, eIn...)
					}
					out = append(out, indent+"}")
				}
			}
			continue
		}
		if len(splitClauseAt(c, "||")) > 1 {
			continue
		}
		// Match either `acc(Q(args))`, `acc(Q(args), perm)`, or bare `Q(args)`.
		callText := c
		permText := ""
		if strings.HasPrefix(c, "acc(") && parenClose(c, 3) == len(c)-1 {
			inner := strings.TrimSpace(c[4 : len(c)-1])
			parts := splitClauseAt(inner, ",")
			if len(parts) >= 1 && len(parts) <= 2 {
				callText = strings.TrimSpace(parts[0])
				if len(parts) == 2 {
					permText = strings.TrimSpace(parts[1])
				}
			} else {
				continue
			}
		}
		m := callHeadRe.FindStringSubmatch(callText)
		if m == nil || parenClose(callText, len(m[0])-1) != len(callText)-1 {
			continue
		}
		qName := m[1]
		qPred, ok := preds[qName]
		if !ok {
			continue
		}
		maxLin := vacMaxLinearDepth
		if d := extraDepth[qName]; d > maxLin {
			if d > 64 {
				d = 64
			}
			maxLin = d
		}
		if visits[qName] >= maxLin {
			continue
		}
		argsRaw := strings.TrimSpace(callText[len(m[0]) : len(callText)-1])
		args := splitViperList(argsRaw)
		if len(args) != len(qPred.paramNames) {
			continue
		}
		callKey := normPredCallKey(qName, args)
		if seenCalls[callKey] {
			continue
		}
		*budget--
		effPerm := scaleVacPerm(outerPerm, permText)
		if effPerm != "" {
			out = append(out, fmt.Sprintf("%sunfold acc(%s, %s)", indent, callText, effPerm))
		} else {
			out = append(out, fmt.Sprintf("%sunfold acc(%s)", indent, callText))
		}
		// Substitute Q's formals with call arguments and recurse unless a
		// branching predicate has already hit vacMaxBranchDepth.
		// Beyond vacMaxBranchDepth we still unfold (bounded by budget and visit cap):
		// 1. constDeep: args resolve to pure scalar constants (including via requires `n == 3`);
		// 2. scalarDeep: predicate has only pure scalar params (never heap/tree Refs like AVL Mem);
		// 3. spineDeep: method body explicitly unfolds Q deeper than vacMaxBranchDepth (1 linear spine).
		branching := predIsBranching(qPred, preds)
		constLim := extraDepth[qName]
		if constLim < 3 {
			constLim = 3
		}
		if constLim > 16 {
			constLim = 16
		}
		constDeep := branching && branchDepth >= vacMaxBranchDepth &&
			visits[qName] < constLim && allConstScalarArgsWithEnv(args, constEnv)
		scalarLim := extraDepth[qName]
		if scalarLim < 4 {
			scalarLim = 4
		}
		if scalarLim > 16 {
			scalarLim = 16
		}
		scalarDeep := branching && branchDepth >= vacMaxBranchDepth &&
			predAllScalarParams(qPred) && visits[qName] < scalarLim
		spineLim := extraDepth[qName]
		if spineLim > 8 {
			spineLim = 8
		}
		spineDeep := branching && branchDepth >= vacMaxBranchDepth &&
			visits[qName] < spineLim && !spineFollowed[qName]
		if !branching || branchDepth < vacMaxBranchDepth || constDeep || scalarDeep || spineDeep {
			if spineDeep && !constDeep && !scalarDeep {
				spineFollowed[qName] = true
			}
			nextBranch := branchDepth
			if branching {
				nextBranch++
			}
			subBody := substViperVars(qPred.body, qPred.paramNames, args)
			visits[qName]++
			seenCalls[callKey] = true
			out = append(out, nestedPredUnfolds(subBody, preds, visits, seenCalls, budget, vwCounter, nextBranch, indent, effPerm, extraDepth, constEnv)...)
			delete(seenCalls, callKey)
			visits[qName]--
		}
	}
	return out
}

// allConstScalarArgs reports whether every Viper argument expression is a
// constant scalar (integer arithmetic, boolean literal/expression, or constant
// string/byte sequence literal — no heap/variable/Ref terms).
func allConstScalarArgs(args []string) bool {
	if len(args) == 0 {
		return false
	}
	isWord := func(b byte) bool {
		return b == '_' || (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9')
	}
	for _, a := range args {
		s := strings.TrimSpace(a)
		if s == "" {
			return false
		}
		hasAtom := false
		for i := 0; i < len(s); {
			c := s[i]
			switch {
			case c >= '0' && c <= '9':
				hasAtom = true
				i++
			case c == ' ' || c == '\t' || c == '(' || c == ')' || c == '+' || c == '-' || c == '*' || c == '/' ||
				c == '!' || c == '&' || c == '|' || c == '=' || c == '<' || c == '>' || c == ',':
				i++
			case c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z'):
				j := i + 1
				for j < len(s) && isWord(s[j]) {
					j++
				}
				w := s[i:j]
				switch {
				case w == "true" || w == "false" || w == "strEmpty" || w == "Seq" || strings.HasPrefix(w, "strLit_"):
					hasAtom = true
				default:
					return false
				}
				i = j
			default:
				return false
			}
		}
		if !hasAtom {
			return false
		}
	}
	return true
}

// methodPredUnfoldCounts counts explicit `unfold [acc(]P(...)[)]` statements
// in methods AND `unfolding [acc(]P(...)[)] in` expressions in pure functions
// so vacuity probes can match explicit deep unfold chains.
func methodPredUnfoldCounts(vpr string, preds map[string]bodiedPred) map[string]map[string]int {
	if len(preds) == 0 {
		return nil
	}
	reUnf := regexp.MustCompile(`\bunfold(?:ing)?\s+(?:acc\s*\(\s*)?([A-Za-z_$][\w$]*)\s*\(`)
	out := map[string]map[string]int{}
	cur := ""
	depth := 0
	inBody := false
	inComment := false
	for _, line := range strings.Split(vpr, "\n") {
		if !inBody {
			if strings.HasPrefix(line, "method ") {
				cur = probeMethodName(line)
			} else if strings.HasPrefix(line, "function ") {
				cur = probeMethodName("method " + strings.TrimPrefix(line, "function "))
			} else if cur != "" && strings.TrimSpace(line) == "{" {
				inBody, depth = true, 1
			} else if cur != "" && strings.HasPrefix(strings.TrimSpace(line), "{") {
				inBody, depth = true, 0
				clean := stripComment(line, &inComment)
				for _, m := range reUnf.FindAllStringSubmatch(clean, -1) {
					if _, ok := preds[m[1]]; ok {
						if out[cur] == nil {
							out[cur] = map[string]int{}
						}
						out[cur][m[1]]++
					}
				}
				if scanBraces(clean, &depth) {
					inBody, cur = false, ""
				}
			} else if startsDeclaration(line) && line != "" {
				cur = ""
			}
			continue
		}
		clean := stripComment(line, &inComment)
		for _, m := range reUnf.FindAllStringSubmatch(clean, -1) {
			if _, ok := preds[m[1]]; ok {
				if out[cur] == nil {
					out[cur] = map[string]int{}
				}
				out[cur][m[1]]++
			}
		}
		if scanBraces(clean, &depth) {
			inBody, cur = false, ""
		}
	}
	return out
}

// recursivePredSCCs computes all recursive strongly connected components
// (cycles of length >= 1) among bodiedPreds using Tarjan's algorithm.
func recursivePredSCCs(bodied []bodiedPred, predByName map[string]bodiedPred) [][]string {
	if len(bodied) == 0 {
		return nil
	}
	adj := map[string][]string{}
	for _, pd := range bodied {
		seen := map[string]bool{}
		for _, m := range reCall.FindAllStringSubmatchIndex(pd.body, -1) {
			if m[2] > 0 && (pd.body[m[2]-1] == '.' || isWordByte(pd.body[m[2]-1])) {
				continue
			}
			target := pd.body[m[2]:m[3]]
			if _, ok := predByName[target]; ok && !seen[target] {
				seen[target] = true
				adj[pd.name] = append(adj[pd.name], target)
			}
		}
		sort.Strings(adj[pd.name])
	}
	var names []string
	for _, pd := range bodied {
		names = append(names, pd.name)
	}
	sort.Strings(names)

	index := 0
	idxMap := map[string]int{}
	low := map[string]int{}
	onStack := map[string]bool{}
	var stack []string
	var sccs [][]string
	var strongConnect func(v string)
	strongConnect = func(v string) {
		index++
		idxMap[v] = index
		low[v] = index
		stack = append(stack, v)
		onStack[v] = true
		for _, w := range adj[v] {
			if idxMap[w] == 0 {
				strongConnect(w)
				if low[w] < low[v] {
					low[v] = low[w]
				}
			} else if onStack[w] && idxMap[w] < low[v] {
				low[v] = idxMap[w]
			}
		}
		if low[v] == idxMap[v] {
			var comp []string
			for {
				w := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				onStack[w] = false
				comp = append(comp, w)
				if w == v {
					break
				}
			}
			sort.Strings(comp)
			isRec := len(comp) > 1
			if !isRec && len(comp) == 1 {
				for _, w := range adj[comp[0]] {
					if w == comp[0] {
						isRec = true
						break
					}
				}
			}
			if isRec {
				sccs = append(sccs, comp)
			}
		}
	}
	for _, n := range names {
		if idxMap[n] == 0 {
			strongConnect(n)
		}
	}
	sort.Slice(sccs, func(i, j int) bool { return sccs[i][0] < sccs[j][0] })
	return sccs
}

// replaceSCCPredCallsWithFalse rewrites positive predicate applications to any
// predicate in sccSet (`acc(Q(...)[, perm])` or bare `Q(...)`, not preceded by
// `unfolding`) into `false` so the remaining formula characterizes the
// predicate's non-recursive base case.
func replaceSCCPredCallsWithFalse(body string, sccSet map[string]bool) string {
	var b strings.Builder
	for i := 0; i < len(body); {
		// Check `acc(Q(...)[, perm])`
		if strings.HasPrefix(body[i:], "acc(") && (i == 0 || !isWordByte(body[i-1])) {
			end := parenClose(body, i+3)
			if end > i+3 {
				prefix := strings.TrimRight(body[:i], " \t(")
				isUnfolding := strings.HasSuffix(prefix, "unfolding") &&
					(len(prefix) == len("unfolding") || !isWordByte(prefix[len(prefix)-len("unfolding")-1]))
				if !isUnfolding {
					inner := strings.TrimSpace(body[i+4 : end])
					if m := callHeadRe.FindStringSubmatch(inner); m != nil && sccSet[m[1]] {
						b.WriteString("false")
						i = end + 1
						continue
					}
				}
			}
		}
		// Check bare `Q(...)`
		if isWordByte(body[i]) && (i == 0 || (!isWordByte(body[i-1]) && body[i-1] != '.')) {
			j := i
			for j < len(body) && isWordByte(body[j]) {
				j++
			}
			word := body[i:j]
			if sccSet[word] {
				k := j
				for k < len(body) && (body[k] == ' ' || body[k] == '\t') {
					k++
				}
				if k < len(body) && body[k] == '(' {
					end := parenClose(body, k)
					prefix := strings.TrimRight(body[:i], " \t(")
					isUnfolding := strings.HasSuffix(prefix, "unfolding") &&
						(len(prefix) == len("unfolding") || !isWordByte(prefix[len(prefix)-len("unfolding")-1]))
					if end > k && !isUnfolding {
						b.WriteString("false")
						i = end + 1
						continue
					}
				}
			}
			b.WriteString(word)
			i = j
			continue
		}
		b.WriteByte(body[i])
		i++
	}
	return b.String()
}

func parseParamNameTypes(params string) [][2]string {
	s := strings.TrimSpace(params)
	s = strings.TrimPrefix(s, "(")
	s = strings.TrimSuffix(s, ")")
	if strings.TrimSpace(s) == "" {
		return nil
	}
	var out [][2]string
	for _, p := range splitViperList(s) {
		n, ty, ok := strings.Cut(p, ":")
		if !ok {
			continue
		}
		out = append(out, [2]string{strings.TrimSpace(n), strings.TrimSpace(ty)})
	}
	return out
}

func substViperVars(expr string, params, args []string) string {
	if len(params) == 0 {
		return expr
	}
	repl := map[string]string{}
	for i, p := range params {
		a := strings.TrimSpace(args[i])
		if strings.HasPrefix(a, "vp_w_") || strings.HasPrefix(a, "vp_ret_") {
			repl[p] = a
		} else {
			repl[p] = "(" + a + ")"
		}
	}
	// Collect binder names shadowed by `forall`/`exists`/`let` inside expr so we
	// never corrupt `forall k: Int` into `forall (arg): Int`.
	shadowed := map[string]bool{}
	for _, m := range reQuantBinder.FindAllStringSubmatch(expr, -1) {
		for _, part := range splitViperList(m[1]) {
			if bn, _, ok := strings.Cut(part, ":"); ok {
				shadowed[strings.TrimSpace(bn)] = true
			}
		}
	}
	for _, m := range reLetBinder.FindAllStringSubmatch(expr, -1) {
		shadowed[strings.TrimSpace(m[1])] = true
	}
	var b strings.Builder
	isWord := func(c byte) bool {
		return c == '_' || c == '$' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
	}
	for i := 0; i < len(expr); {
		if isWord(expr[i]) && (expr[i] < '0' || expr[i] > '9') {
			j := i + 1
			for j < len(expr) && isWord(expr[j]) {
				j++
			}
			w := expr[i:j]
			// Do not substitute field names after '.', function/predicate heads before '(',
			// or names shadowed by inner quantifiers/let binders.
			prevDot := i > 0 && expr[i-1] == '.'
			nextParen := j < len(expr) && expr[j] == '('
			if !prevDot && !nextParen && !shadowed[w] {
				if v, ok := repl[w]; ok {
					b.WriteString(v)
					i = j
					continue
				}
			}
			b.WriteString(w)
			i = j
			continue
		}
		b.WriteByte(expr[i])
		i++
	}
	return b.String()
}

var (
	reQuantBinder = regexp.MustCompile(`\b(?:forall|exists)\s+([A-Za-z_$][\w$]*\s*:\s*[^:]+?(?:,\s*[A-Za-z_$][\w$]*\s*:\s*[^:]+?)*)\s*::`)
	reLetBinder   = regexp.MustCompile(`\blet\s+([A-Za-z_$][\w$]*)\s*==`)
)

type bodiedPred struct {
	name, params string
	paramNames   []string
	body         string
}

// bodiedPredicateDecls finds every top-level Viper `predicate Name(params) { body }`
// declaration (excluding abstract bodiless predicates).
func bodiedPredicateDecls(vpr string) []bodiedPred {
	cleaned := stripViperComments(vpr)
	isWord := func(b byte) bool {
		return b == '_' || (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9')
	}
	topKws := []string{"method", "function", "predicate", "field", "domain", "define", "adt", "import", "axiom"}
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
		if depth != 0 || (i > 0 && isWord(cleaned[i-1])) {
			continue
		}
		for _, kw := range topKws {
			if strings.HasPrefix(cleaned[i:], kw) {
				end := i + len(kw)
				if end == len(cleaned) || !isWord(cleaned[end]) {
					starts = append(starts, i)
					i = end - 1
					break
				}
			}
		}
	}
	var out []bodiedPred
	for idx, st := range starts {
		end := len(cleaned)
		if idx+1 < len(starts) {
			end = starts[idx+1]
		}
		chunk := strings.TrimSpace(cleaned[st:end])
		rest, ok := cutSpecKW(chunk, "predicate")
		if !ok || rest == "" {
			continue
		}
		head, bodyText, hasBody := splitViperDeclBody(rest)
		if !hasBody {
			continue
		}
		open := strings.IndexByte(head, '(')
		if open < 0 {
			continue
		}
		closeAt := closeParen(head, open+1)
		if closeAt <= open {
			continue
		}
		name := strings.TrimSpace(head[:open])
		if name == "" || name == "ClosureEnv" || name == "ClosureOwn" {
			continue
		}
		var paramNames []string
		valid := true
		for _, p := range splitViperList(head[open+1 : closeAt-1]) {
			pname, _, cut := strings.Cut(p, ":")
			if !cut {
				valid = false
				break
			}
			paramNames = append(paramNames, strings.TrimSpace(pname))
		}
		if !valid {
			continue
		}
		out = append(out, bodiedPred{
			name:       name,
			params:     head[open:closeAt],
			paramNames: paramNames,
			body:       strings.TrimSpace(bodyText),
		})
	}
	return out
}

// splitViperList splits a comma-separated Viper parameter/return list outside
// square brackets (so `m: Map[Seq[Int], Int]` stays one entry).
func splitViperList(s string) []string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	var out []string
	depth, start := 0, 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '[', '(':
			depth++
		case ']', ')':
			depth--
		case ',':
			if depth == 0 {
				out = append(out, strings.TrimSpace(s[start:i]))
				start = i + 1
			}
		}
	}
	out = append(out, strings.TrimSpace(s[start:]))
	return out
}

// parseViperMethodSig parses `method Name(p0: T0, ...) [returns (r0: U0, ...)]`.
func parseViperMethodSig(sigLine string) (paramsRaw string, paramNames []string, rets [][2]string, ok bool) {
	open := strings.IndexByte(sigLine, '(')
	if open < 0 {
		return "", nil, nil, false
	}
	closeAt := closeParen(sigLine, open+1)
	if closeAt <= open {
		return "", nil, nil, false
	}
	paramsRaw = sigLine[open:closeAt]
	for _, p := range splitViperList(sigLine[open+1 : closeAt-1]) {
		pname, _, cut := strings.Cut(p, ":")
		if !cut {
			return "", nil, nil, false
		}
		paramNames = append(paramNames, strings.TrimSpace(pname))
	}
	rest := strings.TrimSpace(sigLine[closeAt:])
	if after, hasRet := strings.CutPrefix(rest, "returns"); hasRet {
		ro := strings.IndexByte(after, '(')
		if ro < 0 {
			return "", nil, nil, false
		}
		rc := closeParen(after, ro+1)
		if rc <= ro {
			return "", nil, nil, false
		}
		for _, r := range splitViperList(after[ro+1 : rc-1]) {
			rname, rtype, cut := strings.Cut(r, ":")
			if !cut {
				return "", nil, nil, false
			}
			rets = append(rets, [2]string{strings.TrimSpace(rname), strings.TrimSpace(rtype)})
		}
	}
	return paramsRaw, paramNames, rets, true
}

type assumedPureFn struct {
	name, params, retType string
	paramNames            []string
	requires              []string
}

var preludeBodilessFuncs = map[string]bool{
	"viewInt": true, "viewBool": true, "viewStr": true, "viewRef": true,
}

// startsTopViperKeyword reports whether trimmed begins a top-level Viper
// declaration regardless of leading indentation (used when scanning at brace
// depth 0 so indented raw ghost declarations cannot hide from vacuity).
func startsTopViperKeyword(trimmed string) bool {
	if trimmed == "" {
		return true
	}
	for _, kw := range []string{"method", "field", "function", "predicate", "domain", "adt", "import", "define"} {
		if _, ok := cutSpecKW(trimmed, kw); ok {
			return true
		}
	}
	return strings.HasPrefix(trimmed, "//")
}

// assumedPureFunctionDecls finds top-level bodiless `function` declarations
// with `ensures` (i.e. `assume pure func` contracts), excluding prelude view
// helpers. Tracks brace depth so indented top-level declarations are probed
// while functions nested inside `domain { ... }` blocks are skipped.
func assumedPureFunctionDecls(vpr string) []assumedPureFn {
	var out []assumedPureFn
	lines := strings.Split(vpr, "\n")
	depth := 0
	inBlock := false
	updateDepth := func(l string) {
		code := stripComment(l, &inBlock)
		for k := 0; k < len(code); k++ {
			switch code[k] {
			case '{':
				depth++
			case '}':
				if depth > 0 {
					depth--
				}
			}
		}
	}
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		if depth != 0 {
			updateDepth(line)
			continue
		}
		trimmedLine := strings.TrimSpace(line)
		if r, okU := cutSpecKW(trimmedLine, "unique"); okU {
			trimmedLine = r
		}
		restFn, ok := cutSpecKW(trimmedLine, "function")
		if !ok || restFn == "" {
			updateDepth(line)
			continue
		}
		// Support multi-line function headers (`function f(x: Int)\n  : Int` or
		// multi-line parameter lists).
		open := strings.IndexByte(restFn, '(')
		if open < 0 {
			updateDepth(line)
			continue
		}
		headEnd := i
		closeAt := closeParen(restFn, open+1)
		for closeAt <= open && headEnd+1 < len(lines) {
			nextTrim := strings.TrimSpace(lines[headEnd+1])
			if nextTrim == "" || strings.HasPrefix(nextTrim, "//") {
				headEnd++
				continue
			}
			if startsDeclaration(lines[headEnd+1]) || strings.HasPrefix(nextTrim, "{") {
				break
			}
			restFn += " " + nextTrim
			headEnd++
			closeAt = closeParen(restFn, open+1)
		}
		if closeAt <= open {
			updateDepth(line)
			continue
		}
		name := strings.TrimSpace(restFn[:open])
		if preludeBodilessFuncs[name] {
			updateDepth(line)
			continue
		}
		after := strings.TrimSpace(restFn[closeAt:])
		for after == "" && headEnd+1 < len(lines) {
			nextTrim := strings.TrimSpace(lines[headEnd+1])
			if nextTrim == "" || strings.HasPrefix(nextTrim, "//") {
				headEnd++
				continue
			}
			if strings.HasPrefix(nextTrim, ":") {
				after = nextTrim
				headEnd++
			}
			break
		}
		if !strings.HasPrefix(after, ":") {
			updateDepth(line)
			continue
		}
		retType := strings.TrimSpace(strings.TrimPrefix(after, ":"))
		if retType == "" && headEnd+1 < len(lines) {
			nextTrim := strings.TrimSpace(lines[headEnd+1])
			if nextTrim != "" && !strings.HasPrefix(nextTrim, "{") && !startsTopViperKeyword(nextTrim) &&
				!strings.HasPrefix(nextTrim, "requires") && !strings.HasPrefix(nextTrim, "ensures") && !strings.HasPrefix(nextTrim, "decreases") {
				retType = nextTrim
				headEnd++
			}
		}
		if retType == "" || strings.Contains(retType, "{") {
			updateDepth(line)
			continue
		}
		var paramNames []string
		validParams := true
		for _, p := range splitViperList(restFn[open+1 : closeAt-1]) {
			pname, _, cut := strings.Cut(p, ":")
			if !cut {
				validParams = false
				break
			}
			paramNames = append(paramNames, strings.TrimSpace(pname))
		}
		if !validParams {
			updateDepth(line)
			continue
		}
		for k := i; k <= headEnd; k++ {
			updateDepth(lines[k])
		}
		i = headEnd
		var reqs []string
		hasEns, hasBody, keepReq := false, false, false
		for j := i + 1; j < len(lines); j++ {
			next := lines[j]
			trimmed := strings.TrimSpace(next)
			if strings.HasPrefix(trimmed, "{") {
				hasBody = true
				updateDepth(next)
				i = j
				break
			}
			if startsDeclaration(next) || (depth == 0 && startsTopViperKeyword(trimmed)) {
				i = j - 1
				break
			}
			switch {
			case strings.HasPrefix(trimmed, "requires"):
				keepReq = true
				reqs = append(reqs, next)
			case strings.HasPrefix(trimmed, "ensures"):
				keepReq = false
				hasEns = true
			case strings.HasPrefix(trimmed, "decreases"):
				keepReq = false
			default:
				if keepReq {
					reqs = append(reqs, next)
				}
			}
			updateDepth(next)
			i = j
		}
		if !hasBody && hasEns {
			out = append(out, assumedPureFn{
				name:       name,
				params:     restFn[open:closeAt],
				retType:    retType,
				paramNames: paramNames,
				requires:   reqs,
			})
		}
	}
	return out
}

// pureEmitted lists the Viper names of the `// @ pure` declarations this file
// emitted. They are emitted as `function`, so the method walk must be told
// about them; a pure function with an impossible requires otherwise proves
// its ensures vacuously and reports verified.
func (t *translator) pureEmitted() []string {
	var out []string
	seen := map[string]bool{}
	for _, name := range t.emitted {
		if t.pure[name] && !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	for _, name := range t.ghostPure {
		if !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	return out
}

// pureFn is one emitted `function` declaration's entry requirement.
type pureFn struct {
	name, params string
	retType      string
	paramNames   []string
	validParams  bool
	hasEns       bool
	requires     []string
}

// pureFunctionDecls reads the `function NAME(params)` declarations in vpr
// whose name is in pure, keeping the requires lines verbatim. Continuations
// are kept with the clause they belong to; ensures and decreases are dropped.
func pureFunctionDecls(vpr string, pure []string) []pureFn {
	in := map[string]bool{}
	for _, name := range pure {
		in[name] = true
	}
	var out []pureFn
	lines := strings.Split(vpr, "\n")
	depth := 0
	inBlock := false
	updateDepth := func(l string) {
		code := stripComment(l, &inBlock)
		for k := 0; k < len(code); k++ {
			switch code[k] {
			case '{':
				depth++
			case '}':
				if depth > 0 {
					depth--
				}
			}
		}
	}
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		if depth != 0 {
			updateDepth(line)
			continue
		}
		trimmedLine := strings.TrimSpace(line)
		if r, okU := cutSpecKW(trimmedLine, "unique"); okU {
			trimmedLine = r
		}
		restFn, ok := cutSpecKW(trimmedLine, "function")
		if !ok || restFn == "" {
			updateDepth(line)
			continue
		}
		open := strings.IndexByte(restFn, '(')
		if open < 0 {
			updateDepth(line)
			continue
		}
		headEnd := i
		closeAt := closeParen(restFn, open+1)
		for closeAt <= open && headEnd+1 < len(lines) {
			nextTrim := strings.TrimSpace(lines[headEnd+1])
			if nextTrim == "" || strings.HasPrefix(nextTrim, "//") {
				headEnd++
				continue
			}
			if startsDeclaration(lines[headEnd+1]) || strings.HasPrefix(nextTrim, "{") {
				break
			}
			restFn += " " + nextTrim
			headEnd++
			closeAt = closeParen(restFn, open+1)
		}
		if closeAt <= open {
			updateDepth(line)
			continue
		}
		name := strings.TrimSpace(restFn[:open])
		if !in[name] {
			updateDepth(line)
			continue
		}
		after := strings.TrimSpace(restFn[closeAt:])
		for after == "" && headEnd+1 < len(lines) {
			nextTrim := strings.TrimSpace(lines[headEnd+1])
			if nextTrim == "" || strings.HasPrefix(nextTrim, "//") {
				headEnd++
				continue
			}
			if strings.HasPrefix(nextTrim, ":") {
				after = nextTrim
				headEnd++
			}
			break
		}
		retType := ""
		if strings.HasPrefix(after, ":") {
			rt := strings.TrimSpace(strings.TrimPrefix(after, ":"))
			if rt == "" && headEnd+1 < len(lines) {
				nextTrim := strings.TrimSpace(lines[headEnd+1])
				if nextTrim != "" && !strings.HasPrefix(nextTrim, "{") && !startsTopViperKeyword(nextTrim) &&
					!strings.HasPrefix(nextTrim, "requires") && !strings.HasPrefix(nextTrim, "ensures") && !strings.HasPrefix(nextTrim, "decreases") {
					rt = nextTrim
					headEnd++
				}
			}
			if rt != "" && !strings.Contains(rt, "{") {
				retType = rt
			}
		}
		for k := i; k <= headEnd; k++ {
			updateDepth(lines[k])
		}
		i = headEnd
		var paramNames []string
		validParams := true
		for _, p := range splitViperList(restFn[open+1 : closeAt-1]) {
			pname, _, cut := strings.Cut(p, ":")
			if !cut {
				validParams = false
				break
			}
			paramNames = append(paramNames, strings.TrimSpace(pname))
		}
		d := pureFn{
			name:        name,
			params:      restFn[open:closeAt],
			retType:     retType,
			paramNames:  paramNames,
			validParams: validParams,
		}
		keep := false
		for j := i + 1; j < len(lines); j++ {
			next := lines[j]
			trimmed := strings.TrimSpace(next)
			if strings.HasPrefix(trimmed, "{") || startsDeclaration(next) || (depth == 0 && startsTopViperKeyword(trimmed)) {
				i = j - 1
				break
			}
			switch {
			case strings.HasPrefix(trimmed, "requires"):
				keep = true
				d.requires = append(d.requires, next)
			case strings.HasPrefix(trimmed, "ensures"):
				keep = false
				d.hasEns = true
			case strings.HasPrefix(trimmed, "decreases"):
				keep = false
			default:
				if keep {
					d.requires = append(d.requires, next)
				}
			}
			updateDepth(next)
			i = j
		}
		out = append(out, d)
	}
	return out
}

// stripComment removes the `//` or `/* */` comments and the string literals
// from a Viper line, so a brace inside either is not counted as code. A block
// comment is tracked across lines.
func stripComment(line string, inBlock *bool) string {
	var b strings.Builder
	for i := 0; i < len(line); i++ {
		if *inBlock {
			if i+1 < len(line) && line[i] == '*' && line[i+1] == '/' {
				*inBlock = false
				i++
			}
			continue
		}
		c := line[i]
		if c == '"' {
			// A string literal carries no block brace: skip it whole, escapes
			// included, so a `{` or `}` inside one is not counted as code.
			i++
			for ; i < len(line); i++ {
				if line[i] == '\\' && i+1 < len(line) {
					i++
					continue
				}
				if line[i] == '"' {
					break
				}
			}
			continue
		}
		if c == '/' && i+1 < len(line) {
			if line[i+1] == '/' {
				break
			}
			if line[i+1] == '*' {
				*inBlock = true
				i++
				continue
			}
		}
		b.WriteByte(c)
	}
	return b.String()
}

// scanBraces updates depth for every brace in code, returning true when the
// method's own closing brace (depth returns to 0) is seen. A brace anywhere
// on the line counts: `assert true }` and `} else {` close and open blocks
// the same as a brace alone on its line.
func scanBraces(code string, depth *int) bool {
	for i := 0; i < len(code); i++ {
		switch code[i] {
		case '{':
			*depth = *depth + 1
		case '}':
			*depth = *depth - 1
			if *depth == 0 {
				return true
			}
		}
	}
	return false
}

// clauseStarts reports whether a line opens a contract clause of the given
// kind, whatever it is indented by.
func clauseStarts(line, kw string) bool {
	return strings.HasPrefix(strings.TrimSpace(line), kw)
}

// startsDeclaration reports whether a line begins something new at the top
// level, which is how a method with no body is told from a clause that ran
// onto another line.
func startsDeclaration(line string) bool {
	tr := strings.TrimSpace(line)
	if tr == "" {
		return true
	}
	for _, kw := range []string{"method ", "field ", "function ", "predicate ", "domain ", "adt ", "import ", "define "} {
		if strings.HasPrefix(tr, kw) {
			return true
		}
	}
	if line != strings.TrimLeft(line, " \t") {
		return false // indented: part of what came before
	}
	return strings.HasPrefix(line, "//")
}

// bodyProbe asks a second question: can the end of each body be reached?
// Everything is kept -- contract and statements -- and `assert false` is
// added last. A probe that VERIFIES means nothing reaches the end, so the
// invariants or inhales along the way contradict each other and whatever
// was proved after them was proved of no execution.
//
// A method that panics is left alone. Gno's panic becomes `assume false`,
// which makes the end unreachable on purpose, and flagging that would bury
// the real finds under every function that validates its arguments.
func bodyProbe(vpr string) (string, []probe) {
	// Identify bodiless callback contract methods (`*_call`) that carry an
	// ensures clause so we can also probe call-site reachability right after
	// each callback invocation (catches existentially satisfiable but
	// call-site-unsatisfiable callback contracts like `ensures x != 0` called
	// with `cb(0)`). Also identify methods and pure functions with `ensures`
	// whose `requires` consumes a recursive predicate (catches helper-based
	// unfolding of unsatisfiable deep predicates like `Deep(N)` for any N).
	cbMethods := bodilessCallbackMethods(vpr)
	bodiedPreds := bodiedPredicateDecls(vpr)
	predByName := map[string]bodiedPred{}
	for _, pd := range bodiedPreds {
		predByName[pd.name] = pd
	}
	recPreds := map[string]bool{}
	for _, scc := range recursivePredSCCs(bodiedPreds, predByName) {
		for _, pn := range scc {
			recPreds[pn] = true
		}
	}
	recMethods := methodsUsingPredsWithEnsures(vpr, recPreds)
	recPureFns := pureFnsUsingPredsWithEnsures(vpr, recPreds)

	var out []string
	var probes []probe
	start, name, depth, inBody := 0, "", 0, false
	inComment := false

	type cbProbeSpec struct {
		methodName string
		sigLine    string
		reqLines   []string
		decLines   []string
		bodyLines  []string
		label      string
		callIdx    int // index in bodyLines right after which `assert false` is inserted
	}
	var cbProbes []cbProbeSpec
	var curSig string
	var curReqs, curDecs, curBody []string
	curClause := ""
	inContract := false

	lines := strings.Split(vpr, "\n")
	for _, line := range lines {
		if !inBody {
			tr := strings.TrimSpace(line)
			if strings.HasPrefix(tr, "method ") {
				name, start = probeMethodName(tr), len(out)+1
				curSig, curReqs, curDecs, curBody, curClause, inContract = tr, nil, nil, nil, "", true
			} else if inContract {
				switch {
				case tr == "{":
					inBody, depth = true, 1
					inContract = false
				case clauseStarts(line, "returns"):
					curSig += " " + tr
				case clauseStarts(line, "requires"):
					curReqs = append(curReqs, line)
					curClause = "requires"
				case clauseStarts(line, "decreases"):
					curDecs = append(curDecs, line)
					curClause = "decreases"
				case clauseStarts(line, "ensures"):
					curClause = "ensures"
				case !startsDeclaration(line):
					switch curClause {
					case "requires":
						curReqs = append(curReqs, line)
					case "decreases":
						curDecs = append(curDecs, line)
					}
				default:
					name, inContract = "", false
				}
			} else if line != "" && !strings.HasPrefix(tr, "//") && startsDeclaration(line) {
				name = "" // a new declaration: the method before it had no body
			}
			out = append(out, line)
			continue
		}
		// A brace that opens or closes on the same line as code has to be
		// counted alike, or the method's own end is never found.
		if scanBraces(stripComment(line, &inComment), &depth) {
			out = append(out, "  assert false")
			probes = append(probes, probe{name: name, start: start, assert: len(out)})
			out = append(out, line)
			{
				addedIdx := map[int]bool{}
				recAdded := 0
				for idx, bl := range curBody {
					if cb := calledCallbackOnLine(bl, cbMethods); cb != "" {
						addedIdx[idx] = true
						cbProbes = append(cbProbes, cbProbeSpec{
							methodName: name,
							sigLine:    curSig,
							reqLines:   append([]string(nil), curReqs...),
							decLines:   append([]string(nil), curDecs...),
							bodyLines:  append([]string(nil), curBody...),
							label:      fmt.Sprintf("%s (after callback %s)", name, cb),
							callIdx:    idx,
						})
						continue
					}
					if recAdded >= 16 {
						continue
					}
					if rm := calledNamedMethodOnLine(bl, recMethods); rm != "" && rm != name && !addedIdx[idx] {
						addedIdx[idx] = true
						recAdded++
						cbProbes = append(cbProbes, cbProbeSpec{
							methodName: name,
							sigLine:    curSig,
							reqLines:   append([]string(nil), curReqs...),
							decLines:   append([]string(nil), curDecs...),
							bodyLines:  append([]string(nil), curBody...),
							label:      fmt.Sprintf("%s (after call %s)", name, rm),
							callIdx:    idx,
						})
						continue
					}
					if rf := calledPureFnOnStmtLine(bl, recPureFns); rf != "" && !addedIdx[idx] {
						addedIdx[idx] = true
						recAdded++
						cbProbes = append(cbProbes, cbProbeSpec{
							methodName: name,
							sigLine:    curSig,
							reqLines:   append([]string(nil), curReqs...),
							decLines:   append([]string(nil), curDecs...),
							bodyLines:  append([]string(nil), curBody...),
							label:      fmt.Sprintf("%s (after call %s)", name, rf),
							callIdx:    idx,
						})
						continue
					}
					// Probe reachability right after explicit author `unfold` statements
					// (or `assert unfolding ...`) so a branch that unfolds a
					// contradictory quantified or deep recursive predicate cannot
					// hide behind a sibling benign branch. Skip compiler-emitted
					// `unfold ClosureEnv(...)` statements, which are emitted inside
					// conditional `if (perm(ClosureEnv(f)) > none)` reopen guards
					// that are legitimately false when the closure was already open.
					blt := strings.TrimSpace(stripViperComment(bl))
					if ((strings.HasPrefix(blt, "unfold ") &&
						!strings.HasPrefix(blt, "unfold ClosureEnv(") &&
						!strings.HasPrefix(blt, "unfold ClosureOwn(") &&
						!strings.HasPrefix(blt, "unfold acc(ClosureEnv(")) ||
						(strings.HasPrefix(blt, "assert ") && strings.Contains(blt, "unfolding "))) && !addedIdx[idx] {
						addedIdx[idx] = true
						recAdded++
						cbProbes = append(cbProbes, cbProbeSpec{
							methodName: name,
							sigLine:    curSig,
							reqLines:   append([]string(nil), curReqs...),
							decLines:   append([]string(nil), curDecs...),
							bodyLines:  append([]string(nil), curBody...),
							label:      fmt.Sprintf("%s (after unfold)", name),
							callIdx:    idx,
						})
					}
				}
				if len(recPreds) > 0 {
					for _, endIdx := range recPredLoopExitIndices(curBody, recPreds) {
						if addedIdx[endIdx] || recAdded >= 16 {
							continue
						}
						addedIdx[endIdx] = true
						recAdded++
						cbProbes = append(cbProbes, cbProbeSpec{
							methodName: name,
							sigLine:    curSig,
							reqLines:   append([]string(nil), curReqs...),
							decLines:   append([]string(nil), curDecs...),
							bodyLines:  append([]string(nil), curBody...),
							label:      fmt.Sprintf("%s (after loop)", name),
							callIdx:    endIdx,
						})
					}
				}
			}
			inBody, name = false, ""
			continue
		}
		curBody = append(curBody, line)
		out = append(out, line)
	}
	for k, sp := range cbProbes {
		probeMethod := strings.Replace(sp.sigLine, "method "+sp.methodName+"(", fmt.Sprintf("method %s__vprobe_cb_%d(", sp.methodName, k), 1)
		if probeMethod == sp.sigLine {
			continue
		}
		pStart := len(out) + 1
		out = append(out, probeMethod)
		out = append(out, sp.reqLines...)
		out = append(out, sp.decLines...)
		out = append(out, "{")
		assertLine := 0
		for idx, bl := range sp.bodyLines {
			out = append(out, bl)
			if idx == sp.callIdx {
				indent := bl[:len(bl)-len(strings.TrimLeft(bl, " \t"))]
				out = append(out, indent+"assert false")
				assertLine = len(out)
			}
		}
		out = append(out, "}")
		if assertLine > 0 {
			probes = append(probes, probe{
				name:   sp.label,
				start:  pStart,
				assert: assertLine,
				end:    len(out),
			})
		}
	}
	text := strings.Join(out, "\n")
	for _, w := range intWidths {
		if strings.Contains(text, "in"+w+"(") && !strings.Contains(text, "function in"+w+"(") {
			lo, hi := widthBounds(w)
			text += fmt.Sprintf("\nfunction in%s(a: Int): Bool { %s <= a && a <= %s }\n", w, lo, hi)
		}
	}
	return text, withOtherMembers(text, probes)
}

func textMentionsAnyPred(text string, preds map[string]bool) bool {
	for pn := range preds {
		if strings.Contains(text, pn+"(") {
			return true
		}
	}
	return false
}

// methodsUsingPredsWithEnsures returns methods (bodied or bodiless) that carry
// at least one `ensures` clause and whose `requires` mentions a predicate in preds.
func methodsUsingPredsWithEnsures(vpr string, preds map[string]bool) map[string]bool {
	if len(preds) == 0 {
		return nil
	}
	out := map[string]bool{}
	inMethod := ""
	hasEns := false
	hasPred := false
	clause := ""
	flush := func() {
		if inMethod != "" && hasEns && hasPred {
			out[inMethod] = true
		}
		inMethod, hasEns, hasPred, clause = "", false, false, ""
	}
	for _, line := range strings.Split(vpr, "\n") {
		if strings.HasPrefix(line, "method ") {
			flush()
			inMethod = probeMethodName(line)
			continue
		}
		if inMethod == "" {
			continue
		}
		if line == "{" {
			flush()
			continue
		}
		switch {
		case clauseStarts(line, "requires"):
			clause = "requires"
			if textMentionsAnyPred(line, preds) {
				hasPred = true
			}
		case clauseStarts(line, "ensures"):
			clause = "ensures"
			hasEns = true
		case clauseStarts(line, "decreases"), clauseStarts(line, "returns"):
			clause = ""
		case !startsDeclaration(line):
			if clause == "requires" && textMentionsAnyPred(line, preds) {
				hasPred = true
			}
		default:
			flush()
		}
	}
	flush()
	return out
}

// pureFnsUsingPredsWithEnsures returns Viper `function` declarations that carry
// at least one `ensures` clause and whose `requires` mentions a predicate in preds.
func pureFnsUsingPredsWithEnsures(vpr string, preds map[string]bool) map[string]bool {
	if len(preds) == 0 {
		return nil
	}
	out := map[string]bool{}
	inFn := ""
	hasEns := false
	hasPred := false
	clause := ""
	flush := func() {
		if inFn != "" && hasEns && hasPred {
			out[inFn] = true
		}
		inFn, hasEns, hasPred, clause = "", false, false, ""
	}
	for _, line := range strings.Split(vpr, "\n") {
		if strings.HasPrefix(line, "function ") {
			flush()
			inFn = probeMethodName("method " + strings.TrimPrefix(line, "function "))
			continue
		}
		if inFn == "" {
			continue
		}
		if strings.HasPrefix(strings.TrimSpace(line), "{") {
			flush()
			continue
		}
		switch {
		case clauseStarts(line, "requires"):
			clause = "requires"
			if textMentionsAnyPred(line, preds) {
				hasPred = true
			}
		case clauseStarts(line, "ensures"):
			clause = "ensures"
			hasEns = true
		case clauseStarts(line, "decreases"):
			clause = ""
		case !startsDeclaration(line):
			if clause == "requires" && textMentionsAnyPred(line, preds) {
				hasPred = true
			}
		default:
			flush()
		}
	}
	flush()
	return out
}

var reNamedMethodStmt = regexp.MustCompile(`^\s*(?:[A-Za-z_$][\w$, ]*:=\s*)?([A-Za-z_$][\w$]*)\(`)

func calledNamedMethodOnLine(line string, methods map[string]bool) string {
	if len(methods) == 0 {
		return ""
	}
	m := reNamedMethodStmt.FindStringSubmatch(line)
	if m != nil && methods[m[1]] {
		return m[1]
	}
	return ""
}

func calledPureFnOnStmtLine(line string, fns map[string]bool) string {
	if len(fns) == 0 {
		return ""
	}
	t := strings.TrimSpace(line)
	if t == "" || strings.HasPrefix(t, "//") || strings.HasPrefix(t, "if ") || strings.HasPrefix(t, "if(") ||
		strings.HasPrefix(t, "while ") || strings.HasPrefix(t, "while(") || strings.HasPrefix(t, "}") ||
		strings.HasPrefix(t, "invariant ") || strings.HasPrefix(t, "label ") || strings.HasPrefix(t, "goto ") ||
		strings.HasSuffix(t, "{") {
		return ""
	}
	if idx := strings.Index(t, "//"); idx >= 0 {
		t = strings.TrimSpace(t[:idx])
	}
	for _, m := range reCall.FindAllStringSubmatchIndex(t, -1) {
		if m[2] > 0 && (t[m[2]-1] == '.' || isWordByte(t[m[2]-1])) {
			continue
		}
		fn := t[m[2]:m[3]]
		if fns[fn] {
			return fn
		}
	}
	return ""
}

// recPredLoopExitIndices returns the exit line index of every loop in
// bodyLines whose invariants mention a recursive predicate: the closing `}` for
// normal loops without `goto`, or the immediately following `label <brk>` when
// a loop (including `while (true)`) exits via `goto <brk>`.
func recPredLoopExitIndices(bodyLines []string, recPreds map[string]bool) []int {
	var out []int
	for i := 0; i < len(bodyLines); i++ {
		t := strings.TrimSpace(bodyLines[i])
		if !strings.HasPrefix(t, "while ") && !strings.HasPrefix(t, "while(") {
			continue
		}
		openP := strings.IndexByte(t, '(')
		if openP < 0 {
			continue
		}
		closeP := parenClose(t, openP)
		if closeP <= openP {
			continue
		}
		cond := stripOuterViperParens(t[openP+1 : closeP])
		hasRecInv := false
		bodyStart := -1
		for j := i + 1; j < len(bodyLines); j++ {
			jt := strings.TrimSpace(bodyLines[j])
			if jt == "{" {
				bodyStart = j
				break
			}
			if strings.HasPrefix(jt, "invariant ") && textMentionsAnyPred(jt, recPreds) {
				hasRecInv = true
			}
		}
		if !hasRecInv || bodyStart < 0 {
			continue
		}
		depth := 1
		inComment := false
		gotoTargets := map[string]bool{}
		endIdx := -1
		for j := bodyStart + 1; j < len(bodyLines); j++ {
			clean := stripComment(bodyLines[j], &inComment)
			if _, after, ok := strings.Cut(clean, "goto "); ok {
				if lbl := strings.Fields(after); len(lbl) > 0 {
					gotoTargets[strings.TrimRight(lbl[0], ";}")] = true
				}
			}
			if scanBraces(clean, &depth) {
				endIdx = j
				break
			}
		}
		if endIdx <= bodyStart {
			continue
		}
		if len(gotoTargets) > 0 {
			for k := endIdx + 1; k < len(bodyLines); k++ {
				kt := strings.TrimSpace(bodyLines[k])
				if kt == "" || strings.HasPrefix(kt, "//") {
					continue
				}
				if rest, ok := strings.CutPrefix(kt, "label "); ok {
					lbl := strings.TrimSpace(rest)
					if gotoTargets[lbl] {
						out = append(out, k)
					}
				}
				break
			}
			continue
		}
		if cond != "true" {
			out = append(out, endIdx)
		}
	}
	return out
}

// bodilessCallbackMethods returns the names of bodiless Viper methods ending
// in `_call` that carry at least one `ensures` clause (callback contracts).
func bodilessCallbackMethods(vpr string) map[string]bool {
	out := map[string]bool{}
	lines := strings.Split(vpr, "\n")
	inMethod := ""
	hasEns := false
	for _, line := range lines {
		if strings.HasPrefix(line, "method ") {
			if inMethod != "" && hasEns && strings.HasSuffix(inMethod, "_call") {
				out[inMethod] = true
			}
			inMethod = probeMethodName(line)
			hasEns = false
			continue
		}
		if inMethod == "" {
			continue
		}
		if line == "{" {
			inMethod, hasEns = "", false
			continue
		}
		if clauseStarts(line, "ensures") {
			hasEns = true
		} else if line != "" && !strings.HasPrefix(line, "//") && startsDeclaration(line) {
			if hasEns && strings.HasSuffix(inMethod, "_call") {
				out[inMethod] = true
			}
			inMethod, hasEns = "", false
		}
	}
	if inMethod != "" && hasEns && strings.HasSuffix(inMethod, "_call") {
		out[inMethod] = true
	}
	return out
}

var reCallbackStmt = regexp.MustCompile(`^\s*(?:[A-Za-z_][\w, ]*:=\s*)?([A-Za-z_]\w*_call)\(`)

func calledCallbackOnLine(line string, cbMethods map[string]bool) string {
	m := reCallbackStmt.FindStringSubmatch(line)
	if m != nil && cbMethods[m[1]] {
		return m[1]
	}
	return ""
}

// panicking names the methods whose end is unreachable by design, so
// markPanicFits can note that a fit is discharged only on the panic path.
func panicking(vpr string) map[string]bool {
	out := map[string]bool{}
	name := ""
	inComment := false
	for _, line := range strings.Split(vpr, "\n") {
		if strings.HasPrefix(line, "method ") {
			name = probeMethodName(line)
		}
		if panicLine(line, &inComment) {
			out[name] = true
		}
	}
	return out
}

// panicLine reports whether line is an emitted panic, matched on the code so
// a marker spelled inside comment text is not one.
func panicLine(line string, inComment *bool) bool {
	return strings.Contains(stripComment(line, inComment), "assume false") &&
		strings.Contains(line, "// panic")
}

// neutralizePanics drops every emitted panic line (`assume false // panic`)
// so a second body probe can ask whether the end is unreachable for another
// reason. Comment text is stripped before matching, so a marker spelled in a
// comment is not mistaken for one.
func neutralizePanics(vpr string) string {
	var out []string
	inComment := false
	for _, line := range strings.Split(vpr, "\n") {
		if panicLine(line, &inComment) {
			continue
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}

// bodyProbeResult is what the two body-probe runs established. vacuous is
// unreachable for a non-panic reason (the real finding); always is
// unreachable only because it panics, so it needs a NOPANIC clause.
type bodyProbeResult struct {
	probes  int
	vacuous []string
	unread  []string
	always  []string
	why     string
}

// bodyVacuity runs the body probe twice: once as emitted, and, only when
// something was silent, once with the panic lines removed. A method silent
// in the second run has an end unreachable for a reason that is not a panic.
func bodyVacuity(vpr string, run func(text string) string) bodyProbeResult {
	text, probes := bodyProbe(vpr)
	res := bodyProbeResult{probes: len(probes)}
	vac1, unread1, why := vacuityVerdict(run(text), probes, nil)
	if why != "" {
		res.why = why
		return res
	}
	res.unread = append(res.unread, unread1...)
	if len(vac1) == 0 {
		return res
	}
	ntext, nprobes := bodyProbe(neutralizePanics(vpr))
	vac2, unread2, why2 := vacuityVerdict(run(ntext), nprobes, nil)
	if why2 != "" {
		res.why = why2
		return res
	}
	res.unread = uniq(append(res.unread, unread2...))
	res.vacuous = vac2
	still := map[string]bool{}
	for _, n := range vac2 {
		still[n] = true
	}
	for _, n := range unread2 {
		still[n] = true
	}
	for _, n := range vac1 {
		if !still[n] {
			res.always = append(res.always, n)
		}
	}
	sort.Strings(res.always)
	return res
}

// reportBodyVacuity prints the body probe's answer under -vacuity and returns
// the process exit code. An always-panicking method is healthy only when its
// NOPANIC clause is already on the NOPANIC line.
func reportBodyVacuity(t *translator, r bodyProbeResult) int {
	if r.why != "" {
		fmt.Fprintf(vacuityOut, "INCONCLUSIVE: NOT CHECKED FOR VACUITY (%s): %s\n", bodyKind.label, r.why)
		return 1
	}
	code := 0
	if len(r.vacuous) > 0 {
		fmt.Fprintf(vacuityOut, "%s: %d of %d %s, so nothing proved under them means anything: %s\n",
			bodyKind.label, len(r.vacuous), r.probes, bodyKind.what, strings.Join(r.vacuous, ", "))
		code = 1
	}
	if len(r.unread) > 0 {
		fmt.Fprintf(vacuityOut, "NOT CHECKED FOR VACUITY: %d contracts the backend rejected before reading the body: %s\n",
			len(r.unread), strings.Join(r.unread, ", "))
		code = 1
	}
	var ungated, vacuousIf []string
	for _, name := range r.always {
		switch {
		case !t.nopanic[name]:
			ungated = append(ungated, gnoNameOr(t, name))
		case t.nopanicVacuous[name]:
			vacuousIf = append(vacuousIf, gnoNameOr(t, name))
		}
	}
	if len(ungated) > 0 {
		fmt.Fprintf(vacuityOut, "NOT CHECKED FOR VACUITY (always-panicking, no nopanic clause): %s\n", strings.Join(ungated, ", "))
		code = 1
	}
	if len(vacuousIf) > 0 {
		fmt.Fprintf(vacuityOut, "NOT CHECKED FOR VACUITY (always-panicking, vacuous nopanic if): %s\n", strings.Join(vacuousIf, ", "))
		code = 1
	}
	if code == 0 {
		fmt.Fprintf(vacuityOut, "no vacuity found: %d %s\n", r.probes, bodyKind.ok())
	}
	return code
}

// probeMethodName reads the name out of a `method f(...)` line.
func probeMethodName(line string) string {
	rest := strings.TrimPrefix(strings.TrimSpace(line), "method ")
	if i := strings.IndexByte(rest, '('); i >= 0 {
		return strings.TrimSpace(rest[:i])
	}
	return strings.TrimSpace(rest)
}

// reportVacuity reads the backend's answer to the probe. A method whose
// `assert false` was reported as failing is healthy: something reaches it.
// Silence about it means one of two things, and they are not the same --
// the contract is unsatisfiable, or the backend rejected the contract
// before it ever looked at the body. Returns the process exit code; a probe
// that could not be read is not a pass, so it fails the run.
// accountedFor reports whether a reported line belongs to some probe --
// its assert, or the method whose contract leads to it.
func accountedFor(line int, probes []probe) bool {
	for _, p := range probes {
		if line >= p.start && line <= max(p.assert, p.end) {
			return true
		}
		for _, o := range p.others {
			if line >= o[0] && line <= o[1] {
				return true
			}
		}
	}
	return false
}

// probeKind is what a silent probe means for the question being asked.
type probeKind struct{ label, what string }

var (
	preKind  = probeKind{"VACUOUS", "contracts cannot be satisfied"}
	bodyKind = probeKind{"UNREACHABLE", "bodies cannot be run to the end"}
)

func reportVacuity(output string, probes []probe, kind probeKind, skip map[string]bool) int {
	vacuous, unread, why := vacuityVerdict(output, probes, skip)
	if why != "" {
		fmt.Fprintf(vacuityOut, "INCONCLUSIVE: NOT CHECKED FOR VACUITY (%s): %s\n", kind.label, why)
		return 1
	}
	code := 0
	if len(vacuous) > 0 {
		fmt.Fprintf(vacuityOut, "%s: %d of %d %s, so nothing proved under them means anything: %s\n",
			kind.label, len(vacuous), len(probes), kind.what, strings.Join(vacuous, ", "))
		code = 1
	}
	if len(unread) > 0 {
		fmt.Fprintf(vacuityOut, "NOT CHECKED FOR VACUITY: %d contracts the backend rejected before reading the body: %s\n",
			len(unread), strings.Join(unread, ", "))
		code = 1
	}
	if code == 0 {
		fmt.Fprintf(vacuityOut, "no vacuity found: %d %s\n", len(probes)-len(skip), kind.ok())
	}
	return code
}

// vacuityVerdict reads the backend's answer to a probe run. A method whose
// `assert false` was reported as failing is healthy: something reaches it.
// Silence about it means one of two things, and they are not the same --
// the contract is unsatisfiable, or the backend never looked at the body.
// A non-empty third return says the run cannot be read at all.
func vacuityVerdict(output string, probes []probe, skip map[string]bool) (vacuous, unread []string, why string) {
	failed := map[int]bool{}
	for _, line := range strings.Split(output, "\n") {
		// The backend's type-checker warnings carry positions too, and
		// counting one as a reported fault would make every file look
		// unreadable. Only errors say something about a probe.
		if isViperWarningLine(line) {
			continue
		}
		if m := posRe.FindStringSubmatch(line); m != nil {
			// Every proof failure says "might"; anything else at a position
			// (a type or parse error, in any wording) means nothing was proved.
			if !strings.Contains(line, " might ") {
				return nil, nil, "the backend rejected the probe file before proving anything, so nothing can be read from it"
			}
			if n, err := strconv.Atoi(m[1]); err == nil {
				failed[n] = true
			}
		}
	}
	// The backend has to have said something, or we are reading silence as
	// a clean bill of health.
	if len(failed) == 0 && !backendSummaryVerified(output) {
		return nil, nil, "the backend reported nothing to read"
	}
	// Silence means "no fault found here", and that reading only holds if
	// the backend got through the whole file. A parse error, a prover
	// crash or any other whole-file failure leaves every probe silent, and
	// calling that a result would be the exact mistake this check exists
	// to catch -- reading a proof that never ran as a proof that passed.
	for _, marker := range []string{
		"Parse error",
		"Type error",
		"Consistency error",
		"Interaction with prover",
		"exception was thrown",
		"specified location is not",
		"expected function or predicate",
		"found incompatible type",
		"No matching identifier",
	} {
		if strings.Contains(output, marker) {
			return nil, nil, "the probe did not run through, so nothing can be read from it"
		}
	}
	// Nothing failed anywhere is the same shape: real vacuity is rare and
	// localised, so every probe silent means the run did not happen.
	if len(failed) == 0 && len(probes) > 1 {
		return nil, nil, "no probe reported at all, which is a failed run rather than a finding"
	}
	// An error the probes cannot account for -- an ill-typed declaration,
	// anything outside every method -- means the backend was answering a
	// different question, and the silence about the rest is not a result.
	// This check has now been wrong three times in the same way: by taking
	// what it was not told as something it was.
	for line := range failed {
		if !accountedFor(line, probes) {
			return nil, nil, fmt.Sprintf("the backend reported at line %d, which belongs to no probe, so the rest cannot be read", line)
		}
	}

	for _, p := range probes {
		if failed[p.assert] || skip[p.name] {
			continue
		}
		if p.rejected(failed) {
			unread = append(unread, p.name)
			continue
		}
		vacuous = append(vacuous, p.name)
	}
	sort.Strings(vacuous)
	sort.Strings(unread)
	return vacuous, unread, ""
}

// ok says what a clean run of this kind of probe established.
func (k probeKind) ok() string {
	if k.label == "VACUOUS" {
		return "contracts, none contradicts itself as far as the prover sees"
	}
	return "bodies, each can be run to the end as far as the prover sees"
}

// probe is one method's question, and where to read the answer.
type probe struct {
	name          string
	start, assert int // 1-based lines of the signature and of `assert false`
	// end is the method's last line when its body goes on past the assert:
	// a failure there is the copied body's own, on a path the assert is not on.
	end int
	// others are the spans of the file's other methods and functions: the
	// backend checks each alone, so an error there leaves this probe readable.
	others [][2]int
}

// withOtherMembers records on every probe the spans of the methods, functions
// and predicates that are no probe's. Accepting an error there can only leave
// a probe silent (read as vacuous), never make a vacuous one look reached.
func withOtherMembers(text string, probes []probe) []probe {
	lines := strings.Split(text, "\n")
	isDecl := func(l string) bool {
		for _, k := range []string{"method ", "function ", "predicate ", "domain ", "field ", "adt ", "define ", "import "} {
			if strings.HasPrefix(l, k) {
				return true
			}
		}
		return false
	}
	var spans [][2]int
	for i := 0; i < len(lines); i++ {
		l := lines[i]
		if !(strings.HasPrefix(l, "method ") || strings.HasPrefix(l, "function ") || strings.HasPrefix(l, "predicate ")) {
			continue
		}
		j := i + 1
		for j < len(lines) && !isDecl(lines[j]) {
			j++
		}
		s, e := i+1, j // 1-based, inclusive
		inProbe := false
		for _, p := range probes {
			if s <= max(p.assert, p.end) && p.start <= e {
				inProbe = true
				break
			}
		}
		if !inProbe {
			spans = append(spans, [2]int{s, e})
		}
		i = j - 1
	}
	for i := range probes {
		probes[i].others = spans
	}
	return probes
}

// rejected reports whether the backend complained about this method's
// contract rather than about its body, which leaves the question open. A
// failure past the assert does too: the backend may stop at the first one.
func (p probe) rejected(failed map[int]bool) bool {
	for line := p.start; line <= max(p.assert, p.end); line++ {
		if line != p.assert && failed[line] {
			return true
		}
	}
	return false
}

// npifProbe asks of each `nopanic if C` in conds: can C hold at entry? F's
// body is cut at its npc_entry snapshot, so its entry inhales stay, and
// `assert !npc_entry` ends it; other methods are dropped. A verified probe is vacuous.
func npifProbe(vpr string, conds map[string]string, globals []string) (string, []probe) {
	return npifProbeWithFacts(vpr, conds, globals, nil)
}

func npifProbeWithFacts(vpr string, conds map[string]string, globals []string, extraFacts map[string][]string) (string, []probe) {
	var out []string
	var probes []probe
	const (
		copying = iota
		inContract
		inBody
		skipping
	)
	state, name, start, keep, depth, inComment := copying, "", 0, false, 0, false
	snap := ""
	facts := npifEntryFacts(vpr, conds)
	for _, line := range strings.Split(vpr, "\n") {
		switch state {
		case inContract:
			switch {
			case line == "{":
				out = append(out, line)
				state, depth = inBody, 1
			case clauseStarts(line, "requires"):
				out, keep = append(out, line), true
			case clauseStarts(line, "ensures"), clauseStarts(line, "decreases"):
				keep = false
			case !startsDeclaration(line):
				if keep {
					out = append(out, line)
				}
			default:
				out = out[:start-1] // no body: no snapshot, no probe
				state = copying
			}
			if state != copying {
				continue
			}
		case inBody:
			if strings.HasPrefix(line, snap) {
				out = append(out, line)
				out = append(out, facts[name]...)
				out = append(out, extraFacts[name]...)
				out = append(out, globals...)
				out = append(out, "  assert !"+npcVar)
				probes = append(probes, probe{name: name, start: start, assert: len(out)})
				for range depth {
					out = append(out, "}")
				}
				state = skipping
			} else if scanBraces(stripComment(line, &inComment), &depth) {
				out = out[:start-1] // no snapshot: not a conditional claim
				state = copying
			} else {
				out = append(out, line)
			}
			continue
		case skipping:
			if depth > 0 || line == "{" {
				if depth == 0 {
					depth = 1
				} else if scanBraces(stripComment(line, &inComment), &depth) {
					depth, state = 0, copying
				}
				continue
			}
			if !startsDeclaration(line) {
				continue // a clause of a method with no body
			}
			state = copying
		}
		if strings.HasPrefix(line, "method ") {
			name = probeMethodName(line)
			if _, ok := conds[name]; ok {
				out = append(out, line)
				start, keep, state = len(out), false, inContract
				snap = "  " + npcVar + " := npif_" + name + "("
			} else {
				state, depth = skipping, 0
			}
			continue
		}
		out = append(out, line)
	}
	text := strings.Join(out, "\n")
	for _, w := range intWidths {
		if strings.Contains(text, "in"+w+"(") && !strings.Contains(text, "function in"+w+"(") {
			lo, hi := widthBounds(w)
			text += fmt.Sprintf("\nfunction in%s(a: Int): Bool { %s <= a && a <= %s }\n", w, lo, hi)
		}
	}
	return text, withOtherMembers(text, probes)
}

var npifFactRe = regexp.MustCompile(`^\s*inhale (?:perm\([^)]+\) > none ==> )?(in[A-Z]\w*)\((.*)\)\s*$`)

var npifGlobRe = regexp.MustCompile(`^glob_[\w$]*\(\)$`)

// npifEntryFacts are the type-range inhales hoisted to the cut: F's on terms C
// reads, F's parameter bounds unconditionally (including nested value-struct
// fields like `o.Outer_v_In.Inner_v_U`, since C may pass a parameter to a pure
// function), and every global's in the file. Only terms touching a declared
// Viper heap field are guarded by `perm(...) > none`; pure ADT destructors need
// no permission guard.
func npifEntryFacts(vpr string, conds map[string]string) map[string][]string {
	heapFields := declaredViperHeapFields(vpr)
	inhales, bodies := map[string][]string{}, map[string]string{}
	methodParams := map[string]map[string]bool{}
	var globals []string
	cur, fn := "", ""
	for _, line := range strings.Split(vpr, "\n") {
		switch {
		case strings.HasPrefix(line, "method "):
			cur, fn = probeMethodName(line), ""
			if _, pnames, _, ok := parseViperMethodSig(line); ok {
				pm := map[string]bool{}
				for _, pn := range pnames {
					pm[pn] = true
				}
				methodParams[cur] = pm
			}
		case strings.HasPrefix(line, "function npif_"):
			cur, fn = "", strings.TrimPrefix(probeMethodName("method "+strings.TrimPrefix(line, "function ")), "npif_")
		case startsDeclaration(line) && line != "":
			cur, fn = "", ""
		case cur != "":
			if m := npifFactRe.FindStringSubmatch(line); m != nil {
				inhales[cur] = append(inhales[cur], m[1]+"\x00"+m[2])
				if npifGlobRe.MatchString(m[2]) {
					globals = append(globals, m[1]+"\x00"+m[2])
				}
			}
		case fn != "" && !clauseStarts(line, "requires"):
			bodies[fn] += line + "\n"
		}
	}
	out := map[string][]string{}
	for name := range conds {
		seen := map[string]bool{}
		for _, f := range append(inhales[name], globals...) {
			pred, term, _ := strings.Cut(f, "\x00")
			re := regexp.MustCompile(`(^|[^\w$.])` + regexp.QuoteMeta(term) + `($|[^\w$(])`)
			root := term
			if dot := strings.IndexByte(root, '.'); dot > 0 {
				root = root[:dot]
			}
			isParam := methodParams[name][term] || methodParams[name][root]
			if seen[f] || !(isParam || re.MatchString(bodies[name]) || npifGlobRe.MatchString(term)) {
				continue
			}
			seen[f] = true
			fact := pred + "(" + term + ")"
			if guard := viperChainPermGuard(term, heapFields); guard != "" {
				fact = "(" + guard + ") ==> " + fact
			}
			out[name] = append(out[name], "  inhale "+fact)
		}
	}
	return out
}

// npifSizedFacts synthesizes sized-integer range inhales for `nopanic if`
// vacuity probes (G-07):
//  1. Every sized-integer struct field path framed by `acc(path.Field, ...)` in
//     the method's `requires` (e.g. `p.Outer_inner.Inner_u`), guarded by the
//     full permission chain so nested pointers are always well-formed.
//  2. Every call `fn(args)` inside `npif_<Method>` to a pure function returning
//     a sized integer type (e.g. `getU(p)` returning `uint64`), guarded by
//     `fn`'s own substituted preconditions (with `acc(...)` rewritten to
//     `perm(...) > none`).
func (t *translator) npifSizedFacts(vpr string, conds map[string]string) map[string][]string {
	if len(conds) == 0 {
		return nil
	}
	heapFields := declaredViperHeapFields(vpr)
	fieldWidths := t.sizedHeapFieldWidths(vpr)
	pureReqs := parseViperPureReqs(vpr)

	methodReqs := map[string][]string{}
	npifBodies := map[string]string{}
	curMethod, curNpif := "", ""
	inReq := false
	for _, line := range strings.Split(vpr, "\n") {
		switch {
		case strings.HasPrefix(line, "method "):
			curMethod, curNpif, inReq = probeMethodName(line), "", false
		case strings.HasPrefix(line, "function npif_"):
			curMethod, inReq = "", false
			curNpif = strings.TrimPrefix(probeMethodName("method "+strings.TrimPrefix(line, "function ")), "npif_")
		case line == "{" && curMethod != "":
			curMethod, inReq = "", false
		case startsDeclaration(line) && line != "":
			curMethod, curNpif, inReq = "", "", false
		case curMethod != "":
			if clauseStarts(line, "requires") {
				inReq = true
				methodReqs[curMethod] = append(methodReqs[curMethod], strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "requires")))
			} else if clauseStarts(line, "ensures") || clauseStarts(line, "decreases") || clauseStarts(line, "returns") {
				inReq = false
			} else if inReq {
				methodReqs[curMethod] = append(methodReqs[curMethod], strings.TrimSpace(line))
			}
		case curNpif != "" && !clauseStarts(line, "requires"):
			npifBodies[curNpif] += line + "\n"
		}
	}

	out := map[string][]string{}
	for name := range conds {
		seen := map[string]bool{}
		addFact := func(s string) {
			if s != "" && !seen[s] {
				seen[s] = true
				out[name] = append(out[name], "  inhale "+s)
			}
		}
		// 1. Sized struct fields framed in `requires`.
		if len(fieldWidths) > 0 {
			reqText := strings.Join(methodReqs[name], " ")
			for _, loc := range extractAccFieldPaths(reqText) {
				dot := strings.LastIndexByte(loc, '.')
				if dot <= 0 {
					continue
				}
				fname := strings.TrimSpace(loc[dot+1:])
				w := fieldWidths[fname]
				if w == "" {
					continue
				}
				guard := viperChainPermGuard(loc, heapFields)
				if guard != "" {
					addFact(fmt.Sprintf("(%s) ==> in%s(%s)", guard, w, loc))
				}
			}
		}
		// 2. Pure functions returning a sized integer called in npif_<name>.
		if len(t.pureRetWidth) > 0 && npifBodies[name] != "" {
			bodyStr := npifBodies[name]
			for _, cm := range reCall.FindAllStringSubmatchIndex(bodyStr, -1) {
				if cm[2] > 0 && (bodyStr[cm[2]-1] == '.' || isWordByte(bodyStr[cm[2]-1])) {
					continue
				}
				fn := bodyStr[cm[2]:cm[3]]
				w := t.pureRetWidth[fn]
				if w == "" {
					continue
				}
				end := parenClose(bodyStr, cm[1]-1)
				if end <= cm[1]-1 {
					continue
				}
				callExpr := bodyStr[cm[2] : end+1]
				argsRaw := strings.TrimSpace(bodyStr[cm[1]:end])
				args := splitViperList(argsRaw)
				if argsRaw == "" {
					args = nil
				}
				pr, hasPr := pureReqs[fn]
				if hasPr && len(pr.params) == len(args) && len(pr.reqs) > 0 {
					var guards []string
					for _, rq := range pr.reqs {
						sub := substViperVars(rq, pr.params, args)
						g := accToPermGuard(sub, heapFields)
						if g != "" {
							guards = append(guards, "("+g+")")
						}
					}
					if len(guards) > 0 {
						addFact(fmt.Sprintf("(%s) ==> in%s(%s)", strings.Join(guards, " && "), w, callExpr))
					} else {
						addFact(fmt.Sprintf("in%s(%s)", w, callExpr))
					}
				} else if !hasPr || len(pr.reqs) == 0 {
					addFact(fmt.Sprintf("in%s(%s)", w, callExpr))
				}
			}
		}
	}
	return out
}

func declaredViperHeapFields(vpr string) map[string]bool {
	out := map[string]bool{}
	for _, m := range reField.FindAllStringSubmatch(vpr, -1) {
		out[m[1]] = true
	}
	return out
}

// sizedHeapFieldWidths maps declared Viper `field <F>: Int` names to their Go
// sized-integer width ("U64", "I8", ...) using the translator's struct table.
func (t *translator) sizedHeapFieldWidths(vpr string) map[string]string {
	intFields := map[string]bool{}
	reIntField := regexp.MustCompile(`(?m)^\s*field\s+([\w$]+)\s*:\s*Int\b`)
	for _, m := range reIntField.FindAllStringSubmatch(vpr, -1) {
		intFields[m[1]] = true
	}
	if len(intFields) == 0 {
		return nil
	}
	out := map[string]string{}
	recordStruct := func(prefix string, typ types.Type) {
		if typ == nil || prefix == "" {
			return
		}
		st, ok := nonNilRaw(typ).Underlying().(*types.Struct)
		if !ok {
			return
		}
		for i := 0; i < st.NumFields(); i++ {
			f := st.Field(i)
			vf := prefix + "_" + f.Name()
			if intFields[vf] {
				if w := intWidth(f.Type()); w != "" {
					out[vf] = w
				}
			}
		}
	}
	for key, typ := range t.structType {
		recordStruct(key, typ)
	}
	if t.ti != nil && t.ti.pkg != nil {
		for _, name := range t.ti.pkg.Scope().Names() {
			if tn, ok := t.ti.pkg.Scope().Lookup(name).(*types.TypeName); ok {
				recordStruct(t.qualName(tn), tn.Type())
				recordStruct(name, tn.Type())
			}
		}
	}
	return out
}

type viperPureReq struct {
	params []string
	reqs   []string
}

func parseViperPureReqs(vpr string) map[string]viperPureReq {
	out := map[string]viperPureReq{}
	src := reComment.ReplaceAllString(vpr, "")
	lines := strings.Split(src, "\n")
	reFn := regexp.MustCompile(`^function\s+([A-Za-z_$][\w$]*)\s*\(([^)]*)\)`)
	for i := 0; i < len(lines); i++ {
		m := reFn.FindStringSubmatch(lines[i])
		if m == nil {
			continue
		}
		name := m[1]
		var pnames []string
		for _, pt := range parseParamNameTypes("(" + m[2] + ")") {
			pnames = append(pnames, pt[0])
		}
		var reqs []string
		inReq := false
		for j := i + 1; j < len(lines); j++ {
			ln := lines[j]
			tr := strings.TrimSpace(ln)
			if tr == "" {
				continue
			}
			if strings.HasPrefix(tr, "{") {
				break
			}
			if len(ln) > 0 && ln[0] != ' ' && ln[0] != '\t' {
				break
			}
			if strings.HasPrefix(tr, "requires ") {
				inReq = true
				reqs = append(reqs, strings.TrimSpace(strings.TrimPrefix(tr, "requires ")))
			} else if strings.HasPrefix(tr, "ensures ") || strings.HasPrefix(tr, "decreases") {
				inReq = false
			} else if inReq && len(reqs) > 0 {
				reqs[len(reqs)-1] += " " + tr
			}
		}
		out[name] = viperPureReq{params: pnames, reqs: reqs}
	}
	return out
}

// extractAccFieldPaths returns field-location arguments (containing `.`) from
// `acc(loc[, perm])` occurrences in text.
func extractAccFieldPaths(text string) []string {
	var out []string
	for i := 0; i < len(text); {
		idx := strings.Index(text[i:], "acc(")
		if idx < 0 {
			break
		}
		pos := i + idx
		if pos > 0 && isWordByte(text[pos-1]) {
			i = pos + 4
			continue
		}
		end := parenClose(text, pos+3)
		if end <= pos+3 {
			i = pos + 4
			continue
		}
		inner := strings.TrimSpace(text[pos+4 : end])
		parts := splitClauseAt(inner, ",")
		if len(parts) >= 1 {
			loc := strings.TrimSpace(parts[0])
			if strings.Contains(loc, ".") && !strings.ContainsAny(loc, " \t") {
				out = append(out, loc)
			}
		}
		i = end + 1
	}
	return out
}

// viperChainPermGuard builds `perm(p.f1) > none && perm(p.f1.f2) > none` for a
// field chain `p.f1.f2` so dereferencing every declared heap field along the
// path is guaranteed well-formed in Viper.
func viperChainPermGuard(loc string, heapFields map[string]bool) string {
	var segs []string
	start := 0
	depth := 0
	for i := 0; i < len(loc); i++ {
		switch loc[i] {
		case '(', '[':
			depth++
		case ')', ']':
			depth--
		case '.':
			if depth == 0 {
				segs = append(segs, loc[start:i])
				start = i + 1
			}
		}
	}
	segs = append(segs, loc[start:])
	if len(segs) < 2 {
		return ""
	}
	var checks []string
	prefix := segs[0]
	for i := 1; i < len(segs); i++ {
		prefix = prefix + "." + segs[i]
		if heapFields[segs[i]] {
			checks = append(checks, fmt.Sprintf("perm(%s) > none", prefix))
		}
	}
	return strings.Join(checks, " && ")
}

// accToPermGuard rewrites `acc(target[, perm])` inside a pure function's
// substituted precondition into well-formed `perm(target) > none` checks.
func accToPermGuard(expr string, heapFields map[string]bool) string {
	var b strings.Builder
	for i := 0; i < len(expr); {
		if strings.HasPrefix(expr[i:], "acc(") && (i == 0 || !isWordByte(expr[i-1])) {
			end := parenClose(expr, i+3)
			if end > i+3 {
				prefix := strings.TrimRight(expr[:i], " \t(")
				isUnf := strings.HasSuffix(prefix, "unfolding") &&
					(len(prefix) == len("unfolding") || !isWordByte(prefix[len(prefix)-len("unfolding")-1]))
				if !isUnf {
					inner := strings.TrimSpace(expr[i+4 : end])
					parts := splitClauseAt(inner, ",")
					if len(parts) >= 1 {
						target := strings.TrimSpace(parts[0])
						if cg := viperChainPermGuard(target, heapFields); cg != "" {
							b.WriteString("(" + cg + ")")
						} else {
							b.WriteString("perm(" + target + ") > none")
						}
						i = end + 1
						continue
					}
				}
			}
		}
		b.WriteByte(expr[i])
		i++
	}
	return strings.TrimSpace(b.String())
}

// npifGlobalFacts is the range of every sized-int package variable, from its
// declared type: C may read one through a pure call that no method reads.
func (t *translator) npifGlobalFacts(vpr string) []string {
	if t.ti == nil || t.ti.pkg == nil {
		return nil
	}
	var out []string
	for _, name := range t.ti.pkg.Scope().Names() {
		v, ok := t.ti.pkg.Scope().Lookup(name).(*types.Var)
		w := ""
		if ok {
			w = intWidth(v.Type())
		}
		flat := globalField(name)
		switch {
		case w == "":
		case strings.Contains(vpr, "\nfunction "+flat+"(): Int"):
			out = append(out, fmt.Sprintf("  inhale in%s(%s())", w, flat))
		case strings.Contains(vpr, "\nfield "+flat+": Int"):
			loc := globalLoc(name)
			out = append(out, fmt.Sprintf("  inhale perm(%s) > none ==> in%s(%s)", loc, w, loc))
		}
	}
	return out
}

// npifVacuity runs the npif probe and marks each vacuous F on t, returning
// the Viper names it marked; a non-empty why says the run cannot be read.
func npifVacuity(t *translator, target, z3dir, vpr string) (vacuous []string, n int, why string) {
	text, probes := npifProbeWithFacts(vpr, t.nopanicCond, t.npifGlobalFacts(vpr), t.npifSizedFacts(vpr, t.nopanicCond))
	// a global's width may be one the file never used, so the prelude lacks it
	for _, w := range intWidths {
		if strings.Contains(text, "in"+w+"(") && !strings.Contains(text, "function in"+w+"(") {
			lo, hi := widthBounds(w)
			text += fmt.Sprintf("\nfunction in%s(a: Int): Bool { %s <= a && a <= %s }\n", w, lo, hi)
		}
	}
	if len(probes) == 0 {
		return nil, 0, ""
	}
	path := strings.TrimSuffix(target, ".vpr") + ".npif.vpr"
	if err := writeVpr(path, []byte(text)); err != nil {
		return nil, len(probes), err.Error()
	}
	vac, unread, why := vacuityVerdict(backendOutput(path, z3dir), probes, nil)
	if why == "" && len(unread) > 0 {
		why = "the backend rejected the requires of " + strings.Join(unread, ", ")
	}
	for _, name := range vac {
		t.nopanicVacuous[name] = true
	}
	return vac, len(probes), why
}

// reportNopanicIf prints the npif probe's answer under -vacuity; a vacuous C
// shows on the NOPANIC line, so it does not stop the run. An INCONCLUSIVE
// probe is a gap, not a pass, and fails the run. The caller passes the probe
// result because marking must precede the body gate.
func reportNopanicIf(t *translator, vac []string, n int, why string) int {
	switch {
	case why != "":
		fmt.Fprintf(vacuityOut, "INCONCLUSIVE (NOPANIC IF): %s\n", why)
		return 1
	case len(vac) > 0:
		var names []string
		for _, v := range vac {
			names = append(names, gnoNameOr(t, v)+" if "+t.nopanicCond[v])
		}
		fmt.Fprintf(vacuityOut, "VACUOUS (NOPANIC IF): %d of %d conditions cannot hold under their requires, so the claim promises nothing: %s\n",
			len(vac), n, strings.Join(names, ", "))
		return 1
	}
	if n == 0 || len(vac) == 0 {
		if n > 0 {
			fmt.Fprintf(vacuityOut, "no vacuity found: %d nopanic conditions, each can hold as far as the prover sees\n", n)
		}
	}
	return 0
}
