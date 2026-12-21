package main

import (
	"fmt"
	"os"
	"regexp"
	"strings"
)

var strictAssumeFuncRe = regexp.MustCompile(`\bassume\s+(?:pure\s+)?func\b`)

// strictViolation is one escape hatch rejected by -strict-ai.
type strictViolation struct {
	File    string
	Line    int
	Rule    string
	Message string
	Hint    string
}

func (v strictViolation) String() string {
	if v.Line > 0 {
		return fmt.Sprintf("%s:%d: [strict-ai:%s] %s", v.File, v.Line, v.Rule, v.Message)
	}
	return fmt.Sprintf("%s: [strict-ai:%s] %s", v.File, v.Rule, v.Message)
}

// checkStrictAI enforces the anti-reward-hacking gate for AI-generated realms:
// no raw Viper injection, no body assume/inhale, no local `assume func`,
// no assumed bodies, and no -partial bypass.
func checkStrictAI(paths []string, t *translator, partial bool) []strictViolation {
	var out []strictViolation
	primary := ""
	if len(paths) > 0 {
		primary = paths[0]
	}
	if partial {
		out = append(out, strictViolation{
			File:    primary,
			Rule:    "no_partial",
			Message: "-partial is disallowed under -strict-ai: every function in the package must translate",
			Hint:    "Fix all translation refusals instead of passing -partial.",
		})
	}
	if t != nil && t.safety {
		out = append(out, strictViolation{
			File:    primary,
			Rule:    "no_safety",
			Message: "-safety is disallowed under -strict-ai/-audit: every author contract must be verified",
			Hint:    "Remove -safety so all requires/ensures contracts are checked.",
		})
	}
	if strings.TrimSpace(funcFilterFlag) != "" {
		out = append(out, strictViolation{
			File:    primary,
			Rule:    "no_func_filter",
			Message: fmt.Sprintf("-func=%s is disallowed under -strict-ai/-audit: filtering skips functions and contracts in the package", funcFilterFlag),
			Hint:    "Remove -func so the full package is verified.",
		})
	}
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		out = append(out, scanStrictAISource(p, string(b))...)
	}
	if strings.TrimSpace(sidecarSpecFlag) != "" {
		for _, raw := range strings.Split(sidecarSpecFlag, ",") {
			p := strings.TrimSpace(raw)
			if p == "" {
				continue
			}
			b, err := os.ReadFile(p)
			if err != nil {
				continue
			}
			out = append(out, scanStrictAISource(p, string(b))...)
		}
	}
	var loadedSpecs []string
	if t != nil {
		loadedSpecs = t.userSpecFiles
	} else if strings.TrimSpace(userSpeclib) != "" {
		var uses []string
		for _, p := range paths {
			if b, err := os.ReadFile(p); err == nil {
				uses = append(uses, ghostUseNames(b)...)
			}
		}
		if strings.TrimSpace(sidecarSpecFlag) != "" {
			for _, raw := range strings.Split(sidecarSpecFlag, ",") {
				if p := strings.TrimSpace(raw); p != "" {
					if b, err := os.ReadFile(p); err == nil {
						uses = append(uses, ghostUseNames(b)...)
					}
				}
			}
		}
		var scratch translator
		expandSpec(&scratch, uses, map[string]bool{})
		loadedSpecs = scratch.userSpecFiles
	}
	for _, p := range loadedSpecs {
		b, rerr := os.ReadFile(p)
		if rerr != nil {
			continue
		}
		out = append(out, scanStrictAISpeclib(p, string(b))...)
	}
	if t != nil {
		for _, fn := range t.assumed {
			out = append(out, strictViolation{
				File:    primary,
				Rule:    "no_assumed_body",
				Message: fmt.Sprintf("assumed function body %q is disallowed under -strict-ai", fn),
				Hint:    "Remove the assume marker so the function body is verified.",
			})
		}
		for _, raw := range t.userRawViper {
			out = append(out, strictViolation{
				File:    primary,
				Rule:    "no_raw_viper",
				Message: fmt.Sprintf("raw Viper escape hatch (%s) is disallowed under -strict-ai", raw),
				Hint:    "Rewrite using Gno specification syntax or a shipped `// @ use` module.",
			})
		}
		for _, decl := range t.userAssumedDecl {
			out = append(out, strictViolation{
				File:    primary,
				Rule:    "no_local_assume_func",
				Message: fmt.Sprintf("user-supplied assumed declaration (%s) is disallowed under -strict-ai", decl),
				Hint:    "Use a shipped specification module via `// @ use \"...\"` or provide a verified body.",
			})
		}
		for _, m := range t.vprMeasures {
			switch {
			case strings.Contains(m, fnRecursive):
				out = append(out, strictViolation{
					File:    primary,
					Rule:    "no_recursive_pure",
					Message: fmt.Sprintf("unproved recursive pure function (%s) is disallowed under -strict-ai", m),
					Hint:    "Add a valid `// @ decreases <measure>` clause so the pure function provably terminates.",
				})
			case strings.Contains(m, decreasesWild):
				out = append(out, strictViolation{
					File:    primary,
					Rule:    "no_unchecked_decreases",
					Message: fmt.Sprintf("unchecked decreases wildcard (%s) is disallowed under -strict-ai", m),
					Hint:    "Replace `decreases _` / `decreases *` with an explicit decreasing measure.",
				})
			}
		}
		// Belt-and-suspenders: catch any raw/ghost assume, inhale, axiom, domain,
		// raw assignment, raw goto, raw inhale-exhale, raw control-flow, or
		// bodiless raw function/method recorded in premises
		// (shipped embedded speclib/ modules like chain/banker remain allowed by -strict-ai
		// while staying on PREMISES and certificates).
		for _, pr := range t.premises {
			if t.shippedPremises[pr] {
				continue
			}
			if strings.Contains(pr, "assumed at genesis") {
				out = append(out, strictViolation{
					File:    primary,
					Rule:    "no_genesis_assume",
					Message: fmt.Sprintf("unverified genesis invariant assumption in proof premises: %s", pr),
					Hint:    "Establish the invariant predicate in init() (e.g. via `// @ fold ...`) instead of assuming a user predicate at genesis.",
				})
				continue
			}
			if strings.HasSuffix(pr, "(raw assume)") || strings.HasSuffix(pr, "(raw inhale)") ||
				strings.HasSuffix(pr, "(raw axiom)") || strings.HasSuffix(pr, "(raw domain)") ||
				strings.HasSuffix(pr, "(raw assignment)") || strings.HasSuffix(pr, "(raw goto)") ||
				strings.HasSuffix(pr, "(raw inhale-exhale)") || strings.HasSuffix(pr, "(raw control-flow)") ||
				strings.HasSuffix(pr, "(raw bodiless function)") || strings.HasSuffix(pr, "(raw bodiless method)") ||
				strings.HasSuffix(pr, "(assume)") || strings.HasSuffix(pr, "(inhale)") {
				already := false
				for _, v := range out {
					if v.Rule == "no_raw_viper" || v.Rule == "no_body_assume" {
						already = true
						break
					}
				}
				if !already {
					out = append(out, strictViolation{
						File:    primary,
						Rule:    "no_body_assume",
						Message: fmt.Sprintf("unverified assumption in proof premises: %s", pr),
						Hint:    "Eliminate ghost assume/inhale statements and prove the property from preconditions or invariants.",
					})
				}
			}
		}
	}
	return out
}

// scanStrictAISource inspects one Gno source file for disallowed AI escape hatches.
func scanStrictAISource(path, src string) []strictViolation {
	var out []strictViolation
	lines := strings.Split(src, "\n")
	inGhostBlock := false
	st := &lexState{}

	for i, line := range lines {
		lineNo := i + 1
		trimmed := strings.TrimSpace(line)

		if inGhostBlock {
			if strictAssumeFuncRe.MatchString(trimmed) {
				out = append(out, strictViolation{
					File:    path,
					Line:    lineNo,
					Rule:    "no_local_assume_func",
					Message: "local `assume func` / `assume pure func` inside a ghost block is disallowed under -strict-ai",
					Hint:    "Use a shipped specification module via `// @ use \"...\"` instead of declaring local `assume func` axioms.",
				})
			}
			if _, ok, found := ghostClose(trimmed, false); found && ok {
				inGhostBlock = false
			}
			advanceLex(st, line, 0)
			continue
		}

		// Check /*@ ... @*/ and /*@raw ... @*/ blocks.
		if at := ghostStart(line, st); at >= 0 {
			rest, isRaw, ok := ghostOpen(strings.TrimSpace(line[at:]))
			if ok {
				if isRaw {
					out = append(out, strictViolation{
						File:    path,
						Line:    lineNo,
						Rule:    "no_raw_viper",
						Message: "`/*@raw ... @*/` raw Viper block is disallowed under -strict-ai",
						Hint:    "Rewrite using Gno ghost declarations in `/*@ ... @*/` or a shipped `// @ use` module.",
					})
				} else if strictAssumeFuncRe.MatchString(rest) {
					out = append(out, strictViolation{
						File:    path,
						Line:    lineNo,
						Rule:    "no_local_assume_func",
						Message: "local `assume func` / `assume pure func` inside a ghost block is disallowed under -strict-ai",
						Hint:    "Use a shipped specification module via `// @ use \"...\"` instead of declaring local `assume func` axioms.",
					})
				}
				advanceLex(st, line, at)
				if _, _, found := ghostClose(rest, true); !found {
					inGhostBlock = true
				}
				continue
			}
		}

		// Check single-line // @raw and // @ ... directives (only outside /* ... */ block comments).
		if !st.inBlock {
			norm := trimmed
			if strings.HasPrefix(norm, "//@") {
				norm = "// @" + norm[len("//@"):]
			}
			if strings.HasPrefix(norm, "// @raw") && (len(norm) == len("// @raw") || norm[len("// @raw")] == ' ' || norm[len("// @raw")] == '\t') {
				out = append(out, strictViolation{
					File:    path,
					Line:    lineNo,
					Rule:    "no_raw_viper",
					Message: "`// @raw` raw Viper directive is disallowed under -strict-ai",
					Hint:    "Rewrite using Gno specification syntax (`owns`, `reads`, `for each`, `unchanged`, `requires`, `ensures`).",
				})
				advanceLex(st, line, 0)
				continue
			}

			if rest, ok := strings.CutPrefix(norm, "// @"); ok {
				clause := strings.TrimSpace(rest)
				if _, isRaw := cutSpecKW(clause, "raw"); isRaw {
					out = append(out, strictViolation{
						File:    path,
						Line:    lineNo,
						Rule:    "no_raw_viper",
						Message: "`// @ raw` raw Viper directive is disallowed under -strict-ai",
						Hint:    "Rewrite using Gno specification syntax (`owns`, `reads`, `for each`, `unchanged`, `requires`, `ensures`).",
					})
					advanceLex(st, line, 0)
					continue
				}
				// Check body-level assume / inhale (including `after assume ...`, space or tab).
				bodyClause := clause
				if after, ok := cutSpecKW(bodyClause, "after"); ok {
					bodyClause = after
				}
				for _, kw := range []string{"assume", "inhale"} {
					if _, ok := cutSpecKW(bodyClause, kw); ok {
						out = append(out, strictViolation{
							File:    path,
							Line:    lineNo,
							Rule:    "no_body_assume",
							Message: fmt.Sprintf("`// @ %s ...` is disallowed under -strict-ai", kw),
							Hint:    "Remove the unverified assumption; strengthen preconditions (`// @ requires`), loop invariants, or package invariants instead.",
						})
						break
					}
				}
			}
		}
		advanceLex(st, line, 0)
	}
	return out
}

// scanStrictAISpeclib inspects a user -speclib `.spec` module (which holds
// ghost-block text without `/*@ ... @*/` wrappers) for disallowed escape
// hatches under -strict-ai.
func scanStrictAISpeclib(path, src string) []strictViolation {
	var out []strictViolation
	for i, line := range strings.Split(src, "\n") {
		lineNo := i + 1
		code := strings.TrimSpace(stripViperComments(line))
		if code == "" {
			continue
		}
		if strictAssumeFuncRe.MatchString(code) {
			out = append(out, strictViolation{
				File:    path,
				Line:    lineNo,
				Rule:    "no_local_assume_func",
				Message: "`assume func` / `assume pure func` in user -speclib module is disallowed under -strict-ai",
				Hint:    "Use a shipped specification module instead of supplying unverified axioms via -speclib.",
			})
			continue
		}
		if _, isRaw := cutSpecKW(code, "raw"); isRaw || strings.Contains(code, "/*@raw") {
			out = append(out, strictViolation{
				File:    path,
				Line:    lineNo,
				Rule:    "no_raw_viper",
				Message: "raw Viper in user -speclib module is disallowed under -strict-ai",
				Hint:    "Remove raw Viper from user -speclib modules under -strict-ai.",
			})
			continue
		}
		if hasRawInhaleExhale(code) {
			out = append(out, strictViolation{
				File:    path,
				Line:    lineNo,
				Rule:    "no_raw_viper",
				Message: "raw inhale-exhale expression in user -speclib module is disallowed under -strict-ai",
				Hint:    "Remove inhale-exhale expressions from user -speclib modules under -strict-ai.",
			})
			continue
		}
		if kw := rawAssumeKeyword(code); kw != "" {
			out = append(out, strictViolation{
				File:    path,
				Line:    lineNo,
				Rule:    "no_raw_viper",
				Message: fmt.Sprintf("unverified `%s` in user -speclib module is disallowed under -strict-ai", kw),
				Hint:    "Remove unverified assumptions/axioms from user -speclib modules under -strict-ai.",
			})
			continue
		}
		if strings.Contains(code, ":=") || rawGotoRe.MatchString(code) {
			out = append(out, strictViolation{
				File:    path,
				Line:    lineNo,
				Rule:    "no_raw_viper",
				Message: "raw assignment/goto in user -speclib module is disallowed under -strict-ai",
				Hint:    "Remove raw Viper state mutation or control flow from user -speclib modules under -strict-ai.",
			})
		}
	}
	for _, b := range rawBodilessEnsures(stripViperComments(src)) {
		out = append(out, strictViolation{
			File:    path,
			Line:    1,
			Rule:    "no_raw_viper",
			Message: fmt.Sprintf("body-less raw %s %s with ensures in user -speclib module is disallowed under -strict-ai", b.kind, b.name),
			Hint:    "Remove unverified bodiless declarations from user -speclib modules under -strict-ai.",
		})
	}
	return out
}
