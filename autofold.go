package main

import (
	"fmt"
	"regexp"
	"strings"
)

// autoFold enables automatic predicate unfold/fold insertion in emitted Viper
// methods when a method requires and ensures a bodied predicate, accesses its
// fields, and does not manually fold/unfold or pass the predicate folded to a
// callee or re-entering call.
var autoFold bool

var (
	reFieldDotAccess = regexp.MustCompile(`\.([A-Za-z_]\w*)\b`)
	reNilGuard       = regexp.MustCompile(`^\(?((?:globals\(\)\.)?[A-Za-z_]\w*)\s*!=\s*null\)?$`)
)

type autoFoldPred struct {
	name  string
	args  string
	share string // "" for full write, e.g. "1/2" for fractional
	guard string // "" for unconditional, or e.g. "n != null" for nil-guarded
	gvar  string // identifier guarded by != null, if guard != ""
}

func (p autoFoldPred) key() string {
	return p.guard + "|" + p.name + "(" + p.args + ")|" + p.share
}

func (p autoFoldPred) predAcc() string {
	if p.share != "" {
		return fmt.Sprintf("acc(%s(%s), %s)", p.name, p.args, p.share)
	}
	return fmt.Sprintf("%s(%s)", p.name, p.args)
}

func (p autoFoldPred) stmt(kw string) string {
	core := fmt.Sprintf("%s %s", kw, p.predAcc())
	if p.guard != "" {
		return fmt.Sprintf("if (%s) { %s }", p.guard, core)
	}
	return core
}

// applyAutoFold inserts matching `unfold` (at body entry, after hoisted var
// declarations) and `fold` (at body exit, after `label ret_end`) for bodied
// predicates that a method both requires and ensures (unconditionally or under
// a simple `x != null` guard), whenever the body touches one of the
// predicate's fields and does not already fold/unfold it or require it folded
// inside the body.
//
// Soundness: this pass only emits standard Viper `unfold`/`fold` statements
// before selfCheck and Silicon verification, so it can never introduce a false
// proof.
func applyAutoFold(vpr string) string {
	preds := predicateBodies(vpr)

	// Map each bodied predicate name to the set of Viper field names in its body.
	predFields := map[string]map[string]bool{}
	for name, accs := range preds {
		fs := map[string]bool{}
		for _, a := range accs {
			loc := accLocation(a)
			if i := strings.LastIndexByte(loc, '.'); i >= 0 {
				fs[loc[i+1:]] = true
			}
		}
		if len(fs) > 0 {
			predFields[name] = fs
		}
	}
	if len(predFields) == 0 && !strings.Contains(vpr, "while (") {
		return vpr
	}

	// Build maps of method name -> predicate names required/ensured so we never
	// unfold a predicate a callee expects folded or double-fold one a callee returns.
	methodReqPreds := map[string]map[string]bool{}
	methodEnsPreds := map[string]map[string]bool{}
	heads := reMethodHead.FindAllStringSubmatchIndex(vpr, -1)
	for i, m := range heads {
		end := len(vpr)
		if i+1 < len(heads) {
			end = heads[i+1][0]
		}
		mname := vpr[m[2]:m[3]]
		headEnd := strings.Index(vpr[m[0]:end], "\n{")
		head := vpr[m[1]:end]
		if headEnd >= 0 {
			head = vpr[m[1] : m[0]+headEnd]
		}
		for _, p := range clausePreds(head, "requires", predFields) {
			if methodReqPreds[mname] == nil {
				methodReqPreds[mname] = map[string]bool{}
			}
			methodReqPreds[mname][p.name] = true
		}
		for _, p := range clausePreds(head, "ensures", predFields) {
			if methodEnsPreds[mname] == nil {
				methodEnsPreds[mname] = map[string]bool{}
			}
			methodEnsPreds[mname][p.name] = true
		}
	}

	// Rewrite eligible methods from back to front so byte offsets stay valid.
	out := vpr
	for i := len(heads) - 1; i >= 0; i-- {
		m := heads[i]
		end := len(vpr)
		if i+1 < len(heads) {
			end = heads[i+1][0]
		}
		mname := vpr[m[2]:m[3]]
		if mname == "init" || strings.HasPrefix(mname, "init_") ||
			strings.HasPrefix(mname, "fit_") || strings.HasPrefix(mname, "npif_") {
			continue
		}
		chunk := vpr[m[0]:end]
		braceRel := strings.Index(chunk, "\n{\n")
		if braceRel < 0 {
			continue // bodyless stub
		}
		closeRel := strings.LastIndex(chunk, "\n}\n")
		if closeRel < 0 {
			if strings.HasSuffix(chunk, "\n}") {
				closeRel = len(chunk) - 2
			} else {
				continue
			}
		}
		head := chunk[:braceRel]
		body := chunk[braceRel+3 : closeRel]

		reqs := clausePreds(head, "requires", predFields)
		enss := clausePreds(head, "ensures", predFields)
		if len(enss) == 0 && !strings.Contains(body, "while (") {
			continue
		}
		reqSet := map[string]bool{}
		for _, r := range reqs {
			reqSet[r.key()] = true
		}
		ensSet := map[string]bool{}
		for _, e := range enss {
			ensSet[e.key()] = true
		}

		// Collect fields accessed in the body and callees invoked by the body.
		bodyFields := map[string]bool{}
		for _, fm := range reFieldDotAccess.FindAllStringSubmatch(body, -1) {
			bodyFields[fm[1]] = true
		}
		calleeNeeds := map[string]bool{}
		calleeReturns := map[string]bool{}
		for _, cm := range reCallStmt.FindAllStringSubmatch(body, -1) {
			for p := range methodReqPreds[cm[1]] {
				calleeNeeds[p] = true
			}
			for p := range methodEnsPreds[cm[1]] {
				calleeReturns[p] = true
			}
		}
		manualOrReentry := func(name string) bool {
			return strings.Contains(body, "unfold "+name+"(") ||
				strings.Contains(body, "unfold acc("+name+"(") ||
				strings.Contains(body, "fold "+name+"(") ||
				strings.Contains(body, "fold acc("+name+"(") ||
				strings.Contains(body, "exhale "+name+"(") ||
				strings.Contains(body, "exhale acc("+name+"(") ||
				strings.Contains(body, "assert "+name+"(") ||
				strings.Contains(body, "assert acc("+name+"(")
		}
		touchesPred := func(name string) bool {
			for f := range predFields[name] {
				if bodyFields[f] {
					return true
				}
			}
			return false
		}

		var chosen []autoFoldPred
		seenKey := map[string]bool{}
		for _, r := range reqs {
			if seenKey[r.key()] || !ensSet[r.key()] {
				continue
			}
			// If nil-guarded on gvar, skip if gvar is reassigned or exhaled in the body.
			if r.gvar != "" && (strings.Contains(body, r.gvar+" :=") ||
				(strings.HasPrefix(r.gvar, "globals().") && strings.Contains(body, "exhale acc("+r.gvar))) {
				continue
			}
			if manualOrReentry(r.name) || calleeNeeds[r.name] || !touchesPred(r.name) {
				continue
			}
			seenKey[r.key()] = true
			chosen = append(chosen, r)
		}
		// Constructor / postcondition-only fold: when a method ensures a full
		// predicate it did not require, allocates/writes its fields, and no
		// callee already returns it folded, emit `fold` at exit.
		var foldOnly []autoFoldPred
		for _, e := range enss {
			if seenKey[e.key()] || reqSet[e.key()] || e.share != "" {
				continue
			}
			if manualOrReentry(e.name) || calleeReturns[e.name] || !touchesPred(e.name) {
				continue
			}
			seenKey[e.key()] = true
			foldOnly = append(foldOnly, e)
		}
		newHead := autoUnfoldContracts(head, reqs, enss, predFields)
		newBody := body
		if len(chosen) > 0 || len(foldOnly) > 0 {
			newBody = injectAutoFold(body, chosen, foldOnly)
		}
		if strings.Contains(newBody, "while (") {
			newBody = carryPredFieldsInLoops(head, newBody, chosen, preds)
			newBody = unfoldQuantifiedLoopPreds(newBody, preds)
		}
		if newHead == head && newBody == body {
			continue
		}
		newChunk := newHead + "\n{\n" + newBody + chunk[closeRel:]
		out = out[:m[0]] + newChunk + out[end:]
	}
	return out
}

// clausePreds extracts top-level predicate applications (including simple
// `x != null ==> P(...)` nil-guarded predicates) from `requires` or `ensures`
// lines of a Viper method header.
func clausePreds(head, kw string, predFields map[string]map[string]bool) []autoFoldPred {
	var out []autoFoldPred
	for _, line := range strings.Split(head, "\n") {
		trimmed := strings.TrimSpace(line)
		rest, ok := strings.CutPrefix(trimmed, kw+" ")
		if !ok {
			continue
		}
		if idx := strings.Index(rest, "//"); idx >= 0 {
			rest = strings.TrimSpace(rest[:idx])
		}
		for _, conj := range splitClauseAt(rest, "&&") {
			c := strings.TrimSpace(conj)
			// Strip balanced outer parentheses, e.g. `(n != null ==> acc(Mem(n), 1/2))`.
			for strings.HasPrefix(c, "(") && parenClose(c, 0) == len(c)-1 {
				c = strings.TrimSpace(c[1 : len(c)-1])
			}
			if strings.Contains(c, "forall") || strings.Contains(c, "unfolding") {
				continue
			}
			guard, gvar := "", ""
			if idx := indexTopLevel(c, "==>"); idx >= 0 {
				lhs := strings.TrimSpace(c[:idx])
				rhs := strings.TrimSpace(c[idx+3:])
				for strings.HasPrefix(rhs, "(") && parenClose(rhs, 0) == len(rhs)-1 {
					rhs = strings.TrimSpace(rhs[1 : len(rhs)-1])
				}
				m := reNilGuard.FindStringSubmatch(lhs)
				if m == nil {
					continue
				}
				guard = m[1] + " != null"
				gvar = m[1]
				c = rhs
			}
			share := ""
			inner := c
			if strings.HasPrefix(c, "acc(") && strings.HasSuffix(c, ")") {
				inner = strings.TrimSpace(c[4 : len(c)-1])
				if k := topComma(inner); k >= 0 {
					share = strings.TrimSpace(inner[k+1:])
					inner = strings.TrimSpace(inner[:k])
				}
			}
			open := strings.IndexByte(inner, '(')
			if open <= 0 || !strings.HasSuffix(inner, ")") {
				continue
			}
			pname := strings.TrimSpace(inner[:open])
			if _, ok := predFields[pname]; !ok {
				continue
			}
			pargs := strings.TrimSpace(inner[open+1 : len(inner)-1])
			out = append(out, autoFoldPred{name: pname, args: pargs, share: share, guard: guard, gvar: gvar})
		}
	}
	return out
}

// injectAutoFold places `unfold` statements right after hoisted `var`
// declarations at the top of body, and matching `fold` statements at the end
// of body (after `label ret_end`, which all returns jump to).
func injectAutoFold(body string, preds, foldOnly []autoFoldPred) string {
	lines := strings.Split(body, "\n")
	insertAt := 0
	for insertAt < len(lines) {
		tr := strings.TrimSpace(lines[insertAt])
		if strings.HasPrefix(tr, "var ") || tr == "" {
			insertAt++
			continue
		}
		break
	}
	var unfolds, folds []string
	for _, p := range preds {
		unfolds = append(unfolds, "  "+p.stmt("unfold")+" // auto-fold")
	}
	for i := len(preds) - 1; i >= 0; i-- {
		folds = append(folds, "  "+preds[i].stmt("fold")+" // auto-fold")
	}
	for _, p := range foldOnly {
		folds = append(folds, "  "+p.stmt("fold")+" // auto-fold")
	}
	var out []string
	out = append(out, lines[:insertAt]...)
	out = append(out, unfolds...)
	out = append(out, lines[insertAt:]...)
	out = append(out, folds...)
	return strings.Join(out, "\n")
}

// autoUnfoldContracts rewrites direct field reads `<arg>.<Field>` in `requires`
// and `ensures` clauses to `(unfolding <pred> in <arg>.<Field>)` whenever the
// method header holds a bodied predicate `<pred>` owning `<Field>` and the line
// does not already unfold or grant permissions.
func autoUnfoldContracts(head string, reqs, enss []autoFoldPred, predFields map[string]map[string]bool) string {
	lines := strings.Split(head, "\n")
	changed := false
	rewriteLine := func(line string, preds []autoFoldPred) string {
		if len(preds) == 0 {
			return line
		}
		if strings.Contains(line, "unfolding ") || strings.Contains(line, "acc(") {
			return line
		}
		// Keep inline comment untouched.
		code, comment := line, ""
		if idx := strings.Index(line, "//"); idx >= 0 {
			code, comment = line[:idx], line[idx:]
		}
		out := code
		for _, p := range preds {
			if p.args == "" || strings.Contains(p.args, ",") {
				continue
			}
			// Skip lines that already mention the predicate itself.
			if strings.Contains(out, p.name+"(") {
				continue
			}
			for f := range predFields[p.name] {
				target := p.args + "." + f
				if !strings.Contains(out, target) {
					continue
				}
				re := regexp.MustCompile(`(^|[^A-Za-z0-9_.])` + regexp.QuoteMeta(target) + `\b`)
				repl := "${1}(unfolding " + p.predAcc() + " in " + target + ")"
				out = re.ReplaceAllString(out, repl)
			}
		}
		return out + comment
	}
	for i, line := range lines {
		trim := strings.TrimSpace(line)
		var next string
		switch {
		case strings.HasPrefix(trim, "requires "):
			next = rewriteLine(line, reqs)
		case strings.HasPrefix(trim, "ensures "):
			next = rewriteLine(line, enss)
		default:
			continue
		}
		if next != line {
			lines[i] = next
			changed = true
		}
	}
	if !changed {
		return head
	}
	return strings.Join(lines, "\n")
}

// carryPredFieldsInLoops injects `invariant acc(arg.field[, share])` into any
// while-loop inside an -auto-fold method for single-argument predicates that
// were unfolded at method entry, whenever the loop's existing invariant block
// does not already mention that field permission.
func carryPredFieldsInLoops(head, body string, chosen []autoFoldPred, preds map[string][]string) string {
	var carry []string
	seen := map[string]bool{}
	// Direct single-hop field permissions preserved in both requires and ensures
	// (e.g. from type invariants `//@ invariant Vault(v): ...` or `//@ preserves owns(x.f)`).
	reqAcc, ensAcc := map[string]bool{}, map[string]bool{}
	for _, line := range strings.Split(head, "\n") {
		tr := strings.TrimSpace(line)
		var dst map[string]bool
		if strings.HasPrefix(tr, "requires ") {
			dst = reqAcc
		} else if strings.HasPrefix(tr, "ensures ") {
			dst = ensAcc
		} else {
			continue
		}
		if strings.Contains(tr, "forall") || strings.Contains(tr, "==>") {
			continue
		}
		for _, a := range accTerms(tr) {
			loc := accLocation(a)
			dot := strings.IndexByte(loc, '.')
			if dot <= 0 || strings.LastIndexByte(loc, '.') != dot || strings.ContainsAny(loc, "()[] ") {
				continue
			}
			field := loc[dot+1:]
			if strings.HasPrefix(field, "slice_") {
				continue
			}
			dst[strings.TrimSpace(a)] = true
		}
	}
	for a := range reqAcc {
		if ensAcc[a] && !seen[a] {
			seen[a] = true
			carry = append(carry, a)
		}
	}
	for _, p := range chosen {
		if p.guard != "" || strings.Contains(p.args, ",") {
			continue
		}
		arg := strings.TrimSpace(p.args)
		if arg == "" {
			continue
		}
		for _, a := range preds[p.name] {
			loc := accLocation(a)
			// Only direct single-hop fields `formal.FieldName` (no nested calls/aloc).
			dot := strings.IndexByte(loc, '.')
			if dot <= 0 || strings.LastIndexByte(loc, '.') != dot || strings.ContainsAny(loc, "()[] ") {
				continue
			}
			field := loc[dot+1:]
			clause := fmt.Sprintf("acc(%s.%s)", arg, field)
			if p.share != "" {
				clause = fmt.Sprintf("acc(%s.%s, %s)", arg, field, p.share)
			}
			if !seen[clause] {
				seen[clause] = true
				carry = append(carry, clause)
			}
		}
	}
	if len(carry) == 0 {
		return body
	}
	lines := strings.Split(body, "\n")
	var out []string
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		out = append(out, line)
		trimmed := strings.TrimSpace(line)
		if !strings.HasPrefix(trimmed, "while (") {
			continue
		}
		// Inspect existing invariant block right after `while (...)`.
		var invBlock strings.Builder
		for j := i + 1; j < len(lines); j++ {
			t := strings.TrimSpace(lines[j])
			if strings.HasPrefix(t, "invariant ") || strings.HasPrefix(t, "decreases") {
				invBlock.WriteString(t)
				invBlock.WriteByte('\n')
				continue
			}
			break
		}
		existing := invBlock.String()
		indent := line[:len(line)-len(strings.TrimLeft(line, " \t"))]
		for _, c := range carry {
			// Skip if the loop already mentions acc(arg.field (any share).
			prefix := strings.TrimSuffix(c, ")")
			if comma := strings.IndexByte(prefix, ','); comma >= 0 {
				prefix = prefix[:comma]
			}
			if strings.Contains(existing, prefix) {
				continue
			}
			out = append(out, indent+"  invariant "+c)
		}
	}
	return strings.Join(out, "\n")
}

// reRangeElemAssign matches the loop-top element binding of a slice range
// (`v := aloc(...).elem_Ref`) or map range (`v := <map>.map_...[k]`).
var reRangeElemAssign = regexp.MustCompile(`^([A-Za-z_]\w*)\s*:=\s*(?:aloc\(.+\)\.elem_Ref|.+\.map_[A-Za-z0-9_]+\[.+\])$`)

// unfoldQuantifiedLoopPreds automatically inserts matching `unfold`/`fold`
// statements around a range loop's element variable when the loop invariant
// holds a quantified bodied predicate (e.g. `forall k :: ... ==> acc(RowSlice(viewRef(s)[k]), 1/2)`
// or `forall qk :: ... ==> acc(QuerySlice(m[qk]))`), the loop body binds that
// element to a local variable and reads through it, and does not already
// manually unfold/fold the predicate or reassign the element variable.
func unfoldQuantifiedLoopPreds(body string, preds map[string][]string) string {
	if len(preds) == 0 {
		return body
	}
	lines := strings.Split(body, "\n")
	for i := 0; i < len(lines); i++ {
		trimmed := strings.TrimSpace(lines[i])
		if !strings.HasPrefix(trimmed, "while (") {
			continue
		}
		// Find opening `{` of the while loop and scan its invariants.
		openIdx := -1
		var quantPreds []autoFoldPred
		for j := i + 1; j < len(lines); j++ {
			t := strings.TrimSpace(lines[j])
			if t == "{" {
				openIdx = j
				break
			}
			if !strings.HasPrefix(t, "invariant ") || !strings.Contains(t, "forall ") {
				continue
			}
			for pname := range preds {
				if strings.Contains(body, "unfold "+pname+"(") ||
					strings.Contains(body, "unfold acc("+pname+"(") {
					continue
				}
				share, found := findQuantPredInLine(t, pname)
				if found {
					quantPreds = append(quantPreds, autoFoldPred{name: pname, share: share})
				}
			}
		}
		if openIdx < 0 || len(quantPreds) == 0 {
			continue
		}
		// Find matching closing `}` of this while loop.
		depth := 0
		closeIdx := -1
		for j := openIdx; j < len(lines); j++ {
			depth += strings.Count(lines[j], "{") - strings.Count(lines[j], "}")
			if depth == 0 {
				closeIdx = j
				break
			}
		}
		if closeIdx <= openIdx {
			continue
		}
		// Look at the top statements of the loop body for a range-element binding.
		bindIdx := -1
		elemVar := ""
		limit := openIdx + 5
		if limit > closeIdx {
			limit = closeIdx
		}
		for j := openIdx + 1; j < limit; j++ {
			t := strings.TrimSpace(lines[j])
			if m := reRangeElemAssign.FindStringSubmatch(t); m != nil {
				bindIdx = j
				elemVar = m[1]
				break
			}
		}
		if bindIdx < 0 || elemVar == "" {
			continue
		}
		// Refuse if elemVar is reassigned later inside the loop body.
		reassigned := false
		assignPrefix := elemVar + " :="
		for j := bindIdx + 1; j < closeIdx; j++ {
			if strings.HasPrefix(strings.TrimSpace(lines[j]), assignPrefix) {
				reassigned = true
				break
			}
		}
		if reassigned {
			continue
		}
		// Only unfold predicates whose fields/slice accesses are actually used on elemVar.
		loopText := strings.Join(lines[bindIdx+1:closeIdx], "\n")
		if !strings.Contains(loopText, elemVar+".") && !strings.Contains(loopText, ", "+elemVar+")") && !strings.Contains(loopText, "("+elemVar+")") {
			continue
		}
		var active []autoFoldPred
		for _, qp := range quantPreds {
			qp.args = elemVar
			active = append(active, qp)
		}
		// Rebuild lines with `unfold` right after bindIdx, `fold` before early
		// `goto ret_end` / `goto brk*` inside the loop, and `fold` before closeIdx.
		bindIndent := lines[bindIdx][:len(lines[bindIdx])-len(strings.TrimLeft(lines[bindIdx], " \t"))]
		var rebuilt []string
		for j := 0; j < len(lines); j++ {
			if j == closeIdx {
				for k := len(active) - 1; k >= 0; k-- {
					rebuilt = append(rebuilt, bindIndent+active[k].stmt("fold"))
				}
			}
			if j > bindIdx && j < closeIdx {
				tr := strings.TrimSpace(lines[j])
				if tr == "goto ret_end" || strings.HasPrefix(tr, "goto brk") {
					gIndent := lines[j][:len(lines[j])-len(strings.TrimLeft(lines[j], " \t"))]
					for k := len(active) - 1; k >= 0; k-- {
						rebuilt = append(rebuilt, gIndent+active[k].stmt("fold"))
					}
				}
			}
			rebuilt = append(rebuilt, lines[j])
			if j == bindIdx {
				for _, p := range active {
					rebuilt = append(rebuilt, bindIndent+p.stmt("unfold"))
				}
			}
		}
		lines = rebuilt
		i = closeIdx + len(active)*2
	}
	return strings.Join(lines, "\n")
}

// findQuantPredInLine checks whether a `forall` invariant line grants
// `acc(pname(...), share)` or `pname(...)` and returns its share ("" for write).
func findQuantPredInLine(line, pname string) (string, bool) {
	if idx := strings.Index(line, "acc("+pname+"("); idx >= 0 {
		rest := line[idx+len("acc("):]
		closeCall := parenClose(rest, len(pname))
		if closeCall < 0 {
			return "", false
		}
		after := strings.TrimSpace(rest[closeCall+1:])
		if strings.HasPrefix(after, ")") {
			return "", true
		}
		if strings.HasPrefix(after, ",") {
			after = strings.TrimSpace(after[1:])
			if closeAcc := strings.IndexByte(after, ')'); closeAcc > 0 {
				return strings.TrimSpace(after[:closeAcc]), true
			}
		}
		return "", false
	}
	if idx := strings.Index(line, pname+"("); idx >= 0 {
		// Ensure it's not part of a longer identifier.
		if idx > 0 {
			ch := line[idx-1]
			if (ch >= 'A' && ch <= 'Z') || (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9') || ch == '_' {
				return "", false
			}
		}
		return "", true
	}
	return "", false
}
