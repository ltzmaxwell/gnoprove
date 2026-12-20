package main

// Independent translator-aware soundness checks over emitted Viper.
//
// Unlike selfCheck (which only inspects Viper syntax/types from text), these
// checks use the translator's own semantic tables (t.dynamic, t.localIface,
// t.globals, t.globalCell, t.globalNeed, t.reentrantHavoc) to verify that the
// emitted Viper actually obeys the forget-by-default and global-cell rules.
//
// Why translator knowledge is required: in emitted Viper text, an addressed
// scalar global (`var X int; _ = &X`) and a pointer global (`var P *int`) both
// read `globals().glob_<name>.ptr_Int`. Only the translator knows which one
// is a cell (whose pointer field must never be forgotten, while its value cell
// must be) and which one is a mutable pointer global (whose pointer field
// itself must be forgotten).

import (
	"fmt"
	"sort"
	"strings"
)

// selfCheckWithTranslator runs the text-level selfCheck plus the
// translator-aware emitted soundness checks when t is non-nil.
func selfCheckWithTranslator(vpr string, t *translator) []string {
	out := selfCheck(vpr)
	if t != nil {
		out = append(out, checkEmittedSoundness(vpr, t)...)
	}
	return out
}

// checkEmittedSoundness checks emitted Viper method bodies against the
// translator's dynamic-call and global-cell tables:
//  1. Every emitted call to a dynamic callee (`t.dynamic`, `t.localIface`, or
//     `fnvalue_*`) must be followed by `slot_reentry()` in the same block.
//  2. No forget in any method body may exhale an addressed global's immutable
//     cell pointer (`globals().glob_<g>` when `t.globalCell[g] != ""`).
//  3. After every dynamic call in a method that holds permission to a mutable
//     global `g` (`g ∈ t.globalNeed[m]`, `g ∈ t.globals`), the forget window
//     must exhale `g`'s exact mutable location:
//       - `globals().glob_<g>.<cell>` when `t.globalCell[g] != ""`
//       - `globals().glob_<g>` otherwise (including pointer globals `var P *T`)
//     unless `g` is protected by an upheld `noreentry` latch, is an objects
//     tree forgotten via `havoc_`, or is a struct-value global whose fields
//     are forgotten individually.
func checkEmittedSoundness(vpr string, t *translator) []string {
	if t == nil || vpr == "" {
		return nil
	}
	methods := scanViperMethodBodies(vpr)
	if len(methods) == 0 {
		return nil
	}

	// Dynamic callees known to the translator (excluding slot_reentry itself).
	isDynamicCallee := func(callee string) bool {
		if callee == "" || callee == slotReentry {
			return false
		}
		if t.pure[callee] {
			return false
		}
		return t.dynamic[callee] || t.localIface[callee] || strings.HasPrefix(callee, "fnvalue_")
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

	for _, mb := range methods {
		if strings.HasPrefix(mb.name, "__vprobe_") {
			continue
		}
		// Rule 2: never exhale an addressed global's cell pointer field as part
		// of a forget/re-entry havoc.
		for _, line := range mb.bodyLines {
			if len(cellPtrLocs) == 0 {
				break
			}
			if !isForgetExhaleLine(line) {
				continue
			}
			for loc, g := range cellPtrLocs {
				if exhalesExactLoc(line, loc) {
					addFault(fmt.Sprintf("method %s forgets addressed global %s's cell pointer (%s) instead of its value cell (%s.%s)",
						mb.name, g, loc, loc, t.globalCell[g]))
				}
			}
		}

		// Collect mutable globals this method requires in its Viper header.
		needGlobals := t.globalNeed[mb.name]
		latched := map[string]bool{}
		if len(t.reentrantHavoc[latchKey(mb.name)]) > 0 {
			// A method with an upheld noreentry latch may keep latched globals;
			// determine which globals are not in reentrantHavoc[mb.name].
			for _, g := range t.reentrantHavoc[latchKey(mb.name)] {
				latched[g] = true
			}
		}

		// Scan statements in mb.bodyLines for dynamic calls.
		for i, rawLine := range mb.bodyLines {
			callee := callStmtTarget(rawLine)
			if !isDynamicCallee(callee) {
				continue
			}

			// Collect the statements in the same block following this call
			// (before the block closes).
			window := sameBlockAfter(mb.bodyLines, i+1)

			// Rule 1: every dynamic call must be followed by slot_reentry().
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
			// be forgotten in the window after the dynamic call.
			if len(needGlobals) == 0 || mb.name == "init" || strings.HasPrefix(mb.name, "init_") {
				continue
			}
			// If an upheld noreentry latch is asserted right before this call,
			// the latch proves re-entry is blocked for its protected globals.
			if hasLatchAssertBefore(mb.bodyLines, i) {
				continue
			}
			for _, g := range needGlobals {
				if t.globals[g] == "" || latched[g] {
					continue
				}
				loc := globalLoc(g)
				// Only require forgetting globals whose permission appears in
				// this method's own requires header.
				if !strings.Contains(mb.header, loc) {
					continue
				}
				// Objects trees are forgotten via havoc_<tree>(...) or acc(loc).
				if t.tinv.objTrees[g] != nil {
					if windowForgetsTree(window, loc) {
						continue
					}
					addFault(fmt.Sprintf("method %s calls dynamic callee %s without forgetting objects-tree global %s (%s)",
						mb.name, callee, g, loc))
					continue
				}
				// Addressed global cell: must forget loc.<cell>, NOT loc.
				if cell := t.globalCell[g]; cell != "" {
					want := loc + "." + cell
					if windowExhalesLoc(window, want) {
						continue
					}
					addFault(fmt.Sprintf("method %s calls dynamic callee %s without forgetting addressed global %s's cell (%s)",
						mb.name, callee, g, want))
					continue
				}
				// Struct-value global held as individual fields: accept either
				// exhaling loc itself or any of its fields loc.<field>.
				if len(t.globalStructFields(g, "")) > 0 {
					if windowExhalesLoc(window, loc) || windowExhalesPrefix(window, loc+".") {
						continue
					}
					addFault(fmt.Sprintf("method %s calls dynamic callee %s without forgetting struct global %s (%s)",
						mb.name, callee, g, loc))
					continue
				}
				// Regular mutable global (including pointer globals var P *T):
				// must exhale loc itself.
				if windowExhalesLoc(window, loc) {
					continue
				}
				addFault(fmt.Sprintf("method %s calls dynamic callee %s without forgetting mutable global %s (%s)",
					mb.name, callee, g, loc))
			}
		}
	}

	sort.Strings(faults)
	return faults
}

type viperMethodBody struct {
	name      string
	header    string
	bodyLines []string
}

// scanViperMethodBodies extracts every top-level Viper `method` with a `{ ... }`
// body, preserving header text (including requires/ensures) and body lines.
func scanViperMethodBodies(vpr string) []viperMethodBody {
	lines := strings.Split(vpr, "\n")
	var out []viperMethodBody
	for i := 0; i < len(lines); i++ {
		trimmed := strings.TrimSpace(stripViperComment(lines[i]))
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

		// Walk forward until either a `{` opens the method body, or a new
		// top-level declaration starts (meaning this method is a bodiless stub).
		hdrStart := i
		bodyOpen := -1
		for j := i; j < len(lines); j++ {
			code := strings.TrimSpace(stripViperComment(lines[j]))
			if j > i && isSoundTopLevelDecl(code) {
				i = j - 1
				break
			}
			if strings.Contains(code, "{") {
				// Ignore `{` inside a quantifier trigger on a requires/ensures line.
				if !strings.HasPrefix(code, "requires ") && !strings.HasPrefix(code, "ensures ") {
					bodyOpen = j
					break
				}
			}
		}
		if bodyOpen < 0 {
			continue
		}

		// Match braces from bodyOpen to find the closing `}` of the method.
		depth := 0
		bodyClose := -1
		for j := bodyOpen; j < len(lines); j++ {
			code := stripViperComment(lines[j])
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
		var body []string
		if bodyOpen+1 < bodyClose {
			body = lines[bodyOpen+1 : bodyClose]
		}
		out = append(out, viperMethodBody{
			name:      name,
			header:    header,
			bodyLines: body,
		})
		i = bodyClose
	}
	return out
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

// callStmtTarget returns the called method name if line is a Viper method call
// statement (`callee(...)` or `a, b := callee(...)`), or "".
func callStmtTarget(line string) string {
	code := strings.TrimSpace(stripViperComment(line))
	if code == "" {
		return ""
	}
	// Statements that are never method calls.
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
	// Ensure the matching ')' of rhs[open] is the final character of rhs,
	// so `f(x) + g(y)` or `(a ? f() : g())` is not mistaken for a call statement.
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

// sameBlockAfter returns the lines from start up to (but not past) the closing
// brace of the block enclosing lines[start-1]. Nested sub-blocks (e.g. `if (g) { exhale ... }`)
// are included as part of the forget sequence.
func sameBlockAfter(lines []string, start int) []string {
	var out []string
	depth := 0
	for i := start; i < len(lines); i++ {
		code := stripViperComment(lines[i])
		// Check if a closing brace closes our enclosing block before anything else.
		for k := 0; k < len(code); k++ {
			switch code[k] {
			case '{':
				depth++
			case '}':
				depth--
				if depth < 0 {
					return out
				}
			}
		}
		out = append(out, lines[i])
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

// exhalesExactLoc reports whether an exhale line exhales `acc(<loc>, ...)` or
// `acc(<loc>)`, matching the exact location (so `globals().glob_X` does NOT
// match `globals().glob_X.ptr_Int`).
func exhalesExactLoc(line, loc string) bool {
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

func windowExhalesLoc(window []string, loc string) bool {
	for _, line := range window {
		if exhalesExactLoc(line, loc) {
			return true
		}
	}
	return false
}

func windowExhalesPrefix(window []string, prefix string) bool {
	needle := "acc(" + prefix
	for _, line := range window {
		code := stripViperComment(line)
		if strings.Contains(code, "exhale ") && strings.Contains(code, needle) {
			return true
		}
	}
	return false
}

func windowForgetsTree(window []string, loc string) bool {
	for _, line := range window {
		if exhalesExactLoc(line, loc) {
			return true
		}
		if c := callStmtTarget(line); strings.HasPrefix(c, "havoc_") {
			return true
		}
	}
	return false
}

func hasLatchAssertBefore(lines []string, callIdx int) bool {
	for i := callIdx - 1; i >= 0 && i >= callIdx-10; i-- {
		if strings.Contains(lines[i], "// noreentry latch must be held across dynamic call") {
			return true
		}
		// Stop looking back past a previous block boundary or call.
		code := strings.TrimSpace(stripViperComment(lines[i]))
		if code == "}" || callStmtTarget(lines[i]) != "" {
			break
		}
	}
	return false
}
