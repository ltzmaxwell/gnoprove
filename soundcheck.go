package main

// Independent translator-aware soundness checks over emitted Viper.
//
// Unlike selfCheck (which only inspects Viper syntax/types from text), these
// checks use the translator's own semantic tables (t.dynamic, t.localIface,
// t.sibling, t.assumedSib, t.opaqueSet, t.globals, t.globalCell, t.globalNeed,
// t.reentrantHavoc) to verify that the emitted Viper actually obeys the
// forget-by-default and global-cell rules.
//
// Why translator knowledge is required: in emitted Viper text, an addressed
// scalar global (`var X int; _ = &X`) and a pointer global (`var P *int`) both
// read `globals().glob_<name>.ptr_Int`. Only the translator knows which one
// is a cell (whose pointer field must never be forgotten, while its value cell
// must be) and which one is a mutable pointer global (whose pointer field
// itself must be forgotten).

import (
	"fmt"
	"slices"
	"sort"
	"strings"
)

// selfCheckWithTranslator runs the text-level selfCheck plus the
// translator-aware emitted soundness checks when t is non-nil.
func selfCheckWithTranslator(vpr string, t *translator) []string {
	out := selfCheck(vpr)
	if t != nil {
		out = append(out, checkEmittedSoundness(vpr, t)...)
		out = append(out, unnamedTickets(vpr, t)...)
	}
	return out
}

// checkEmittedSoundness checks emitted Viper method bodies against the
// translator's dynamic-call and global-cell tables:
//  1. Every emitted call to a dynamic/opaque callee (`t.dynamic`, `t.localIface`,
//     `fnvalue_*`, `t.sibling`, `t.assumedSib`, or `t.opaqueSet`) must be
//     followed at depth 0 (before the next non-forget call or block exit) by
//     `slot_reentry()`.
//  2. No forget in any dynamic call's forget window (nor any forget-tagged
//     exhale) may exhale an addressed global's immutable cell pointer
//     (`globals().glob_<g>` when `t.globalCell[g] != ""`).
//  3. After every dynamic call in a method that holds permission to a mutable
//     global `g` (`g ∈ t.globalNeed[m]`, `g ∈ t.globals`), the call's depth-0
//     forget window must unconditionally exhale the full held permission of
//     `g`'s exact mutable location:
//       - `globals().glob_<g>.<cell>` when `t.globalCell[g] != ""`
//       - every field of `t.globalStructFields(g, "")` (or whole `loc`) for struct globals,
//         or every field through a copy of `loc` taken between the call and slot_reentry
//       - `havoc_<ident(g)>` / `havoc_<ident(g)>_*` or whole `loc` for objects trees
//       - `globals().glob_<g>` otherwise (including pointer globals `var P *T`)
//     unless an upheld `noreentry` latch assert guards the call.
func checkEmittedSoundness(vpr string, t *translator) []string {
	if t == nil || vpr == "" {
		return nil
	}
	methods, methodDecls := scanViperMethodBodies(vpr)
	if len(methods) == 0 {
		return nil
	}

	// Dynamic/opaque callees known to the translator (excluding slot_reentry itself).
	// A callee declared as a Viper `method` is never hidden by a same-named `t.pure`.
	isDynamicCallee := func(callee string) bool {
		if callee == "" || callee == slotReentry {
			return false
		}
		if t.pure[callee] && !methodDecls[callee] {
			return false
		}
		if t.dynamic[callee] || t.localIface[callee] || strings.HasPrefix(callee, "fnvalue_") ||
			t.sibling[callee] || t.assumedSib[callee] {
			return true
		}
		_, inOpaque := t.opaqueSet[callee]
		return inOpaque
	}

	// Addressed globals whose cell pointer field must never be forgotten.
	cellPtrLocs := map[string]string{} // "globals().glob_X" -> gno name
	for g, cell := range t.globalCell {
		if cell != "" {
			cellPtrLocs[globalLoc(g)] = g
		}
	}

	var faults []string
	seen := map[string]bool{}
	addFault := func(msg string) {
		if !seen[msg] {
			seen[msg] = true
			faults = append(faults, msg)
		}
	}

	checkCellPtrNotForgotten := func(methodName, line string) {
		for loc, g := range cellPtrLocs {
			if exhalesAnyExactLoc(line, loc) {
				addFault(fmt.Sprintf("method %s forgets addressed global %s's cell pointer (%s) instead of its value cell (%s.%s)",
					methodName, g, loc, loc, t.globalCell[g]))
			}
		}
	}

	for _, mb := range methods {
		if (strings.HasPrefix(mb.name, "__vprobe_") || strings.HasPrefix(mb.name, "fit_")) && t.gnoNames[mb.name] == "" {
			continue
		}
		// Rule 2 (global scan over tagged forget exhales, in addition to the
		// comment-free per-call forget window scan below).
		if len(cellPtrLocs) > 0 {
			for idx, rawLine := range mb.rawBodyLines {
				if isForgetExhaleLine(rawLine) {
					checkCellPtrNotForgotten(mb.name, mb.bodyLines[idx])
				}
			}
		}

		needGlobals := t.globalNeed[mb.name]
		latchGlobals := t.reentrantHavoc[latchKey(mb.name)]

		// Scan statements in mb.bodyLines for dynamic/opaque calls.
		for i, line := range mb.bodyLines {
			callees := callStmtTargets(line)
			for _, callee := range callees {
				if !isDynamicCallee(callee) {
					continue
				}

				// Collect ONLY this call's own depth-0 forget window: stop at the
				// closing brace of the enclosing block OR at the next depth-0 call
				// statement that is not slot_reentry / havoc_*.
				window := callForgetWindow(mb.bodyLines, i+1)

				// Rule 2 (comment-independent): no exhale in this call's forget
				// window may exhale an addressed global's immutable cell pointer.
				if len(cellPtrLocs) > 0 {
					for _, wl := range window {
						checkCellPtrNotForgotten(mb.name, wl)
					}
				}

				// Rule 1: every dynamic/opaque call must be followed at depth 0
				// (before the next non-forget call or block exit) by slot_reentry().
				hasReentry := false
				for _, wl := range window {
					if callStmtTarget(wl) == slotReentry {
						hasReentry = true
						break
					}
				}
				if !hasReentry {
					addFault(fmt.Sprintf("method %s calls dynamic callee %s without a following %s() forget frame",
						mb.name, callee, slotReentry))
					continue
				}

				// Rule 3: every mutable global held by this method's requires must
				// be unconditionally forgotten (full held share) in this call's window.
				if len(needGlobals) == 0 || isInitMethodName(mb.name, t.gnoNames[mb.name]) {
					continue
				}
				// An upheld noreentry latch asserted right before this call blocks
				// re-entry for the latch's guarded globals (checked via exact assert
				// statements immediately preceding the call, and not applicable to
				// same-package fnvalue_ calls which can still run closures).
				if !strings.HasPrefix(callee, "fnvalue_") && hasLatchAssertBefore(mb.bodyLines, i, latchGlobals) {
					continue
				}
				for _, g := range needGlobals {
					if t.globals[g] == "" {
						continue
					}
					loc := globalLoc(g)
					// Only require forgetting globals whose permission appears in
					// this method's own requires header (exact token boundary).
					if !headerMentionsLoc(mb.header, loc) {
						continue
					}
					// Objects trees must be forgotten via havoc_<ident(g)> / havoc_<ident(g)>_own or whole loc.
					if t.tinv.objTrees[g] != nil {
						if windowForgetsTree(window, g, loc) {
							continue
						}
						addFault(fmt.Sprintf("method %s calls dynamic callee %s without forgetting objects-tree global %s (%s)",
							mb.name, callee, g, loc))
						continue
					}
					// Addressed global cell: must forget loc.<cell>, NOT loc.
					if cell := t.globalCell[g]; cell != "" {
						want := loc + "." + cell
						if windowExhalesFullLoc(window, want) {
							continue
						}
						addFault(fmt.Sprintf("method %s calls dynamic callee %s without forgetting addressed global %s's cell (%s)",
							mb.name, callee, g, want))
						continue
					}
					// A struct global never moves, so its cell may stay when every
					// field is forgotten through a copy of it taken after the call.
					if fs := t.emittedFields(t.structCellFields(loc)); len(fs) > 0 {
						if v := capturedCell(mb.bodyLines, i+1, loc); v != "" &&
							!slices.ContainsFunc(fs, func(f string) bool {
								return !windowExhalesFullLoc(window, v+strings.TrimPrefix(f, loc))
							}) {
							continue
						}
					}
					// Struct-value global held as individual fields: every field
					// must be forgotten (or whole loc).
					if sf := t.emittedFields(t.globalStructFields(g, "")); len(sf) > 0 {
						if windowExhalesFullLoc(window, loc) || windowExhalesAllStructFields(window, sf) {
							continue
						}
						addFault(fmt.Sprintf("method %s calls dynamic callee %s without forgetting struct global %s (%s)",
							mb.name, callee, g, loc))
						continue
					}
					// Regular mutable global (including pointer globals var P *T):
					// must unconditionally exhale full held permission on loc itself.
					if windowExhalesFullLoc(window, loc) {
						continue
					}
					addFault(fmt.Sprintf("method %s calls dynamic callee %s without forgetting mutable global %s (%s)",
						mb.name, callee, g, loc))
				}
			}
		}
	}

	sort.Strings(faults)
	return faults
}

type viperMethodBody struct {
	name         string
	header       string
	bodyLines    []string // comment- and string-stripped lines
	rawBodyLines []string // original lines (for comment-tagged forget scans)
}

// isInitMethodName reports whether name is a Viper package-init method (`init`
// or synthetic `init_<digits>` whose Gno name is "init" or unset), never
// matching user functions like `init_cache` or `func init_1()`.
func isInitMethodName(name, gnoName string) bool {
	if name == "init" {
		return true
	}
	if gnoName != "" && gnoName != "init" {
		return false
	}
	rest, ok := strings.CutPrefix(name, "init_")
	if !ok || rest == "" {
		return false
	}
	for i := 0; i < len(rest); i++ {
		if rest[i] < '0' || rest[i] > '9' {
			return false
		}
	}
	return true
}

// scanViperMethodBodies extracts every top-level Viper `method` with a `{ ... }`
// body and returns both the list of method bodies and the set of all declared
// Viper method names (including bodiless stubs). Both `//` and `/* ... */`
// comments (and strings) are stripped before structural scanning.
func scanViperMethodBodies(vpr string) ([]viperMethodBody, map[string]bool) {
	rawLines := strings.Split(vpr, "\n")
	lines := strings.Split(stripViperComments(vpr), "\n")
	var out []viperMethodBody
	declared := map[string]bool{}
	for i := 0; i < len(lines); i++ {
		trimmed := strings.TrimSpace(lines[i])
		if !strings.HasPrefix(trimmed, "method ") {
			continue
		}
		rest := strings.TrimSpace(strings.TrimPrefix(trimmed, "method "))
		open := strings.IndexByte(rest, '(')
		if open <= 0 {
			continue
		}
		name := strings.TrimSpace(rest[:open])
		if name == "" || strings.ContainsAny(name, " \t") {
			continue
		}
		declared[name] = true

		// Walk forward until either a `{` opens the method body (an unclosed
		// brace on that line, never a balanced quantifier trigger `{ f(x) }`
		// on a multi-line requires/ensures continuation), or a new top-level
		// declaration starts (meaning this method is a bodiless stub).
		hdrStart := i
		bodyOpen := -1
		for j := i; j < len(lines); j++ {
			code := strings.TrimSpace(lines[j])
			if j > i && isSoundTopLevelDecl(code) {
				i = j - 1
				break
			}
			if lineOpensMethodBody(code) {
				bodyOpen = j
				break
			}
		}
		if bodyOpen < 0 {
			continue
		}

		// Match braces from bodyOpen to find the closing `}` of the method.
		depth := 0
		bodyClose := -1
		for j := bodyOpen; j < len(lines); j++ {
			code := lines[j]
			for k := 0; k < len(code); k++ {
				switch code[k] {
				case '{':
					depth++
				case '}':
					depth--
					if depth == 0 {
						bodyClose = j
					}
				}
				if bodyClose >= 0 {
					break
				}
			}
			if bodyClose >= 0 {
				break
			}
		}
		if bodyClose < 0 {
			continue
		}

		header := strings.Join(lines[hdrStart:bodyOpen], "\n")
		var body, rawBody []string
		if bodyOpen+1 < bodyClose {
			body = lines[bodyOpen+1 : bodyClose]
			rawBody = rawLines[bodyOpen+1 : bodyClose]
		}
		out = append(out, viperMethodBody{
			name:         name,
			header:       header,
			bodyLines:    body,
			rawBodyLines: rawBody,
		})
		i = bodyClose
	}
	return out, declared
}

// lineOpensMethodBody reports whether code opens a Viper method body (`{` on
// its own line, or a line whose `{` count exceeds its `}` count and is not a
// requires/ensures clause). Balanced trigger braces like `{ f(x) }` on a
// multi-line requires continuation have delta 0 and return false.
func lineOpensMethodBody(code string) bool {
	if code == "{" {
		return true
	}
	if strings.HasPrefix(code, "requires ") || strings.HasPrefix(code, "ensures ") {
		return false
	}
	delta := 0
	for i := 0; i < len(code); i++ {
		switch code[i] {
		case '{':
			delta++
		case '}':
			delta--
		}
	}
	return delta > 0
}

func stripViperComment(line string) string {
	if idx := strings.Index(line, "//"); idx >= 0 {
		return line[:idx]
	}
	return line
}

func isSoundTopLevelDecl(trimmed string) bool {
	for _, kw := range []string{"method ", "function ", "unique function ", "predicate ", "field ", "domain ", "adt "} {
		if strings.HasPrefix(trimmed, kw) {
			return true
		}
	}
	return false
}

// callStmtTargets extracts every Viper method call statement on a line,
// handling trailing `;`, same-line `{ ... }` wrappers (e.g. `if (c) { f(); }`,
// `{ f() }`), and semicolon-separated statements.
func callStmtTargets(line string) []string {
	code := strings.TrimSpace(stripViperComment(line))
	if code == "" {
		return nil
	}
	// Peel leading `if (...) {`, `while (...) {`, `else {`, or `{` and trailing `}`
	// so single-line braced calls are still checked as call statements.
	for {
		c := strings.TrimSpace(code)
		switch {
		case strings.HasPrefix(c, "{"):
			code = strings.TrimSpace(c[1:])
			continue
		case strings.HasPrefix(c, "}"):
			code = strings.TrimSpace(c[1:])
			continue
		case strings.HasPrefix(c, "else"):
			rest := strings.TrimSpace(c[4:])
			if strings.HasPrefix(rest, "{") || strings.HasPrefix(rest, "if ") || strings.HasPrefix(rest, "if(") {
				code = rest
				continue
			}
		case strings.HasPrefix(c, "if ") || strings.HasPrefix(c, "if(") || strings.HasPrefix(c, "while ") || strings.HasPrefix(c, "while("):
			open := strings.IndexByte(c, '(')
			if open > 0 {
				if end, ok := closeParenOK(c, open+1); ok {
					rest := strings.TrimSpace(c[end:])
					if strings.HasPrefix(rest, "{") {
						code = strings.TrimSpace(rest[1:])
						continue
					}
				}
			}
		}
		break
	}
	code = strings.TrimSpace(strings.TrimRight(code, "}"))
	var out []string
	for _, seg := range strings.Split(code, ";") {
		if callee := callStmtTarget(seg); callee != "" {
			out = append(out, callee)
		}
	}
	return out
}

// callStmtTarget returns the called method name if line is a Viper method call
// statement (`callee(...)` or `a, b := callee(...)`), or "".
func callStmtTarget(line string) string {
	code := strings.TrimSpace(stripViperComment(line))
	code = strings.TrimSpace(strings.TrimSuffix(code, ";"))
	if code == "" {
		return ""
	}
	for _, kw := range []string{
		"var ", "assert ", "assume ", "exhale ", "inhale ", "fold ", "unfold ",
		"if ", "if(", "else", "while ", "while(", "label ", "goto ", "invariant ",
		"requires ", "ensures ", "{", "}",
	} {
		if strings.HasPrefix(code, kw) {
			return ""
		}
	}
	rhs := code
	if _, after, ok := strings.Cut(code, ":="); ok {
		rhs = strings.TrimSpace(after)
	}
	open := strings.IndexByte(rhs, '(')
	if open <= 0 || !strings.HasSuffix(rhs, ")") {
		return ""
	}
	end, ok := closeParenOK(rhs, open+1)
	if !ok || end != len(rhs) {
		return ""
	}
	callee := strings.TrimSpace(rhs[:open])
	if callee == "" || viperBuiltin[callee] {
		return ""
	}
	for i := 0; i < len(callee); i++ {
		if !isWordByte(callee[i]) {
			return ""
		}
	}
	return callee
}

// callForgetWindow returns ONLY the depth-0 statements in the same block
// immediately following a dynamic/opaque call, stopping at:
//   - the closing `}` of the enclosing block, OR
//   - the next depth-0 method call statement that is neither `slot_reentry`
//     nor a `havoc_*` forget stub (so a second call's forget can never satisfy
//     an earlier call whose forget was dropped).
//
// Lines inside nested `{ ... }` sub-blocks (e.g., `if (c) { ... }`) are NOT
// returned, so a branch-only forget cannot satisfy an unconditional forget.
func callForgetWindow(lines []string, start int) []string {
	gotoTargets := map[string]bool{}
	for _, l := range lines {
		c := stripViperComment(l)
		if _, after, ok := strings.Cut(c, "goto "); ok {
			if fs := strings.Fields(after); len(fs) > 0 {
				gotoTargets[strings.TrimRight(fs[0], ";}")] = true
			}
		}
	}
	var out []string
	depth := 0
	for i := start; i < len(lines); i++ {
		code := stripViperComment(lines[i])
		trimmed := strings.TrimSpace(code)

		// At depth 0, stop before the next non-forget call statement or
		// control-flow jump/label. Pure `old[opq_*]` snapshot labels emitted by
		// opaqueForget (never targeted by any `goto`) do not break the window.
		if depth == 0 {
			if strings.HasPrefix(trimmed, "goto ") {
				return out
			}
			if rest, ok := strings.CutPrefix(trimmed, "label "); ok {
				lbl := strings.TrimRight(strings.TrimSpace(rest), ";")
				if !strings.HasPrefix(lbl, "opq_") || gotoTargets[lbl] {
					return out
				}
			}
			for _, c := range callStmtTargets(lines[i]) {
				if c != slotReentry && !strings.HasPrefix(c, "havoc_") {
					return out
				}
			}
		}

		lineDepthBefore := depth
		hasBrace := false
		for k := 0; k < len(code); k++ {
			switch code[k] {
			case '{':
				depth++
				hasBrace = true
			case '}':
				depth--
				hasBrace = true
				if depth < 0 {
					return out
				}
			}
		}
		// Keep only unconditional depth-0 lines (exclude nested branches like
		// `if (c) { exhale ... }` and any lines inside them).
		if lineDepthBefore == 0 && depth == 0 && !hasBrace && trimmed != "" {
			out = append(out, lines[i])
		}
	}
	return out
}

func isForgetExhaleLine(line string) bool {
	trimmed := strings.TrimSpace(line)
	if !strings.HasPrefix(trimmed, "exhale ") {
		return false
	}
	return strings.Contains(line, "// opaque call:") ||
		strings.Contains(line, "// a call through") ||
		strings.Contains(line, "// an assumed same-package") ||
		strings.Contains(line, "// a call with no contract")
}

// headerMentionsLoc reports whether a method's header mentions loc on a token
// boundary (preventing `globals().glob_x` from matching `globals().glob_xy`).
func headerMentionsLoc(header, loc string) bool {
	for idx := 0; ; {
		pos := strings.Index(header[idx:], loc)
		if pos < 0 {
			return false
		}
		after := idx + pos + len(loc)
		if after >= len(header) || !isWordByte(header[after]) {
			return true
		}
		idx = after
	}
}

// exhalesAnyExactLoc reports whether line exhales `acc(<loc>...)` at exact
// location loc (used for Rule 2: any exhale of an addressed global's cell
// pointer is a fault, regardless of permission amount).
func exhalesAnyExactLoc(line, loc string) bool {
	code := stripViperComment(line)
	if !strings.Contains(code, "exhale ") {
		return false
	}
	needle := "acc(" + loc
	for idx := 0; ; {
		pos := strings.Index(code[idx:], needle)
		if pos < 0 {
			return false
		}
		after := idx + pos + len(needle)
		if after < len(code) && (code[after] == ',' || code[after] == ')' || code[after] == ' ') {
			return true
		}
		idx = after
	}
}

// stepHeldPermVars updates live `v -> loc` bindings (from `v := perm(loc)`) as
// windowExhalesFullLoc walks depth-0 lines in order:
//   - any inhale, unfold, fold, or call clears all live perm bindings (new
//     permission may have arrived since perm(loc) was sampled),
//   - any single- or multi-target assignment deletes every assigned LHS name
//     before recording a fresh `v := perm(loc)` binding,
//   - an assignment inside braces is already excluded by callForgetWindow, and
//     any brace encountered here defensively clears live bindings as well.
func stepHeldPermVars(held map[string]string, line string) {
	code := strings.TrimSpace(stripViperComment(line))
	if code == "" {
		return
	}
	if strings.ContainsAny(code, "{}") ||
		strings.HasPrefix(code, "inhale ") ||
		strings.HasPrefix(code, "unfold ") ||
		strings.HasPrefix(code, "fold ") ||
		callStmtTarget(line) != "" {
		clear(held)
		return
	}
	lhs, rhs, ok := strings.Cut(code, ":=")
	if !ok {
		return
	}
	targets := strings.Split(lhs, ",")
	for _, t := range targets {
		delete(held, strings.TrimSpace(t))
	}
	if len(targets) != 1 {
		return
	}
	v := strings.TrimSpace(targets[0])
	if v == "" || strings.ContainsAny(v, " \t()") {
		return
	}
	rhs = strings.TrimSpace(rhs)
	if inner, ok := strings.CutPrefix(rhs, "perm("); ok && strings.HasSuffix(inner, ")") {
		loc := strings.TrimSpace(inner[:len(inner)-1])
		if loc != "" {
			held[v] = loc
		}
	}
}

// exhalesFullExactLoc reports whether line unconditionally exhales the full
// held permission on exact location loc. Uses a strict allowlist:
//   - `exhale acc(loc)`
//   - `exhale acc(loc, write)` or `exhale acc(loc, 1/1)`
//   - `exhale acc(loc, perm(loc))`
//   - `exhale acc(loc, v)` where v is currently live-bound to `perm(loc)` with
//     no intervening inhale, unfold, fold, call, or overwrite of v
// Rejects any conditional exhale (`==>` or `?`) and any other permission term.
func exhalesFullExactLoc(line, loc string, heldVars map[string]string) bool {
	code := strings.TrimSpace(stripViperComment(line))
	if !strings.HasPrefix(code, "exhale ") {
		return false
	}
	if strings.Contains(code, "==>") || strings.Contains(code, "?") {
		return false
	}
	needle := "acc(" + loc
	for idx := 0; ; {
		pos := strings.Index(code[idx:], needle)
		if pos < 0 {
			return false
		}
		after := idx + pos + len(needle)
		if after >= len(code) {
			return false
		}
		if code[after] == ')' {
			return true // acc(loc) = full write
		}
		if code[after] == ',' || code[after] == ' ' {
			end, ok := closeParenOK(code, idx+pos+len("acc("))
			if !ok {
				return false
			}
			rest := strings.TrimSpace(code[after : end-1])
			if rest == "" {
				return true
			}
			if !strings.HasPrefix(rest, ",") {
				idx = after
				continue
			}
			permExpr := strings.TrimSpace(rest[1:])
			if permExpr == "write" || permExpr == "1/1" || permExpr == "perm("+loc+")" {
				return true
			}
			if heldVars != nil && heldVars[permExpr] == loc {
				return true
			}
			return false
		}
		idx = after
	}
}

// emittedFields spells field places as the finished file does: structs of one
// shape share one set of field names there (unifyShapeFields).
func (t *translator) emittedFields(places []string) []string {
	out := make([]string, len(places))
	for i, p := range places {
		out[i] = renameFieldRefs(p, t.fieldRename)
	}
	return out
}

// capturedCell is the variable that holds loc's value from just after a call:
// `if (perm(loc) > none) { v := loc } ...`, before the call's slot_reentry()
// and before any other call. "" when there is none.
func capturedCell(lines []string, start int, loc string) string {
	for i := start; i+1 < len(lines); i++ {
		if callStmtTarget(lines[i]) != "" {
			return ""
		}
		if strings.TrimSpace(lines[i]) != "if (perm("+loc+") > none) {" {
			continue
		}
		if v, rhs, ok := strings.Cut(strings.TrimSpace(lines[i+1]), " := "); ok && rhs == loc && isIdent(v) {
			return v
		}
	}
	return ""
}

func windowExhalesFullLoc(window []string, loc string) bool {
	held := map[string]string{}
	for _, line := range window {
		if exhalesFullExactLoc(line, loc, held) {
			return true
		}
		stepHeldPermVars(held, line)
	}
	return false
}

// windowExhalesAllStructFields requires every field permission term emitted by
// t.globalStructFields(g, "") to parse as `acc(<loc>...)` and be unconditionally
// forgotten in window. Fails closed if any term does not parse as `acc(...)`.
func windowExhalesAllStructFields(window []string, fieldTerms []string) bool {
	if len(fieldTerms) == 0 {
		return false
	}
	var locs []string
	for _, term := range fieldTerms {
		s := strings.TrimSpace(term)
		if !strings.HasPrefix(s, "acc(") {
			return false
		}
		end, ok := closeParenOK(s, len("acc("))
		if !ok || end <= len("acc(") {
			return false
		}
		inner := s[len("acc(") : end-1]
		depth := 0
		comma := -1
		for i := 0; i < len(inner); i++ {
			switch inner[i] {
			case '(', '[', '{':
				depth++
			case ')', ']', '}':
				depth--
			case ',':
				if depth == 0 {
					comma = i
				}
			}
			if comma >= 0 {
				break
			}
		}
		loc := inner
		if comma >= 0 {
			loc = inner[:comma]
		}
		loc = strings.TrimSpace(loc)
		if loc == "" {
			return false
		}
		locs = append(locs, loc)
	}
	for _, fl := range locs {
		if !windowExhalesFullLoc(window, fl) {
			return false
		}
	}
	return true
}

// windowForgetsTree requires either an unconditional full exhale of loc or an
// exact call to g's own objects-tree havoc stub (`havoc_<ident(g)>` or
// `havoc_<ident(g)>_own`, never an unrelated `havoc_<ident(g)>_other`).
func windowForgetsTree(window []string, g, loc string) bool {
	if windowExhalesFullLoc(window, loc) {
		return true
	}
	want := "havoc_" + ident(g)
	wantOwn := want + "_own"
	for _, line := range window {
		if c := callStmtTarget(line); c == want || c == wantOwn {
			return true
		}
	}
	return false
}

// hasLatchAssertBefore requires an exact `assert globals().glob_<latch>`
// statement for EVERY latch global in latchGlobals immediately preceding the
// call (stopping at any non-assert statement so a latch write between the
// assert and the call invalidates it).
func hasLatchAssertBefore(lines []string, callIdx int, latchGlobals []string) bool {
	if len(latchGlobals) == 0 {
		return false
	}
	wantExact := make(map[string]bool, len(latchGlobals))
	for _, g := range latchGlobals {
		wantExact["assert "+globalLoc(g)] = true
	}
	seen := map[string]bool{}
	for i := callIdx - 1; i >= 0 && i >= callIdx-10; i-- {
		code := strings.TrimSpace(stripViperComment(lines[i]))
		if code == "" {
			continue
		}
		if !strings.HasPrefix(code, "assert ") {
			break
		}
		if wantExact[code] {
			seen[code] = true
		}
	}
	return len(seen) == len(wantExact)
}
