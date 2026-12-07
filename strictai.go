package main

import (
	"fmt"
	"os"
	"strings"
)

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
	if t != nil {
		for _, fn := range t.assumed {
			out = append(out, strictViolation{
				File:    primary,
				Rule:    "no_assumed_body",
				Message: fmt.Sprintf("assumed function body %q is disallowed under -strict-ai", fn),
				Hint:    "Remove the assume marker so the function body is verified.",
			})
		}
		// Belt-and-suspenders: catch any raw/ghost assume or inhale recorded in premises.
		for _, pr := range t.premises {
			if strings.HasSuffix(pr, "(raw assume)") || strings.HasSuffix(pr, "(raw inhale)") ||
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
			if strings.HasPrefix(trimmed, "assume func ") || strings.Contains(trimmed, " assume func ") {
				out = append(out, strictViolation{
					File:    path,
					Line:    lineNo,
					Rule:    "no_local_assume_func",
					Message: "local `assume func` inside a ghost block is disallowed under -strict-ai",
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
				} else if strings.Contains(rest, "assume func ") {
					out = append(out, strictViolation{
						File:    path,
						Line:    lineNo,
						Rule:    "no_local_assume_func",
						Message: "local `assume func` inside a ghost block is disallowed under -strict-ai",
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

		// Check single-line // @raw and // @ ... directives.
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
			continue
		}

		if rest, ok := strings.CutPrefix(norm, "// @"); ok {
			clause := strings.TrimSpace(rest)
			if strings.HasPrefix(clause, "raw ") || clause == "raw" {
				out = append(out, strictViolation{
					File:    path,
					Line:    lineNo,
					Rule:    "no_raw_viper",
					Message: "`// @ raw` raw Viper directive is disallowed under -strict-ai",
					Hint:    "Rewrite using Gno specification syntax (`owns`, `reads`, `for each`, `unchanged`, `requires`, `ensures`).",
				})
				continue
			}
			// Check body-level assume / inhale / exhale (including `after assume ...`).
			bodyClause := clause
			if after, ok := strings.CutPrefix(bodyClause, "after "); ok {
				bodyClause = strings.TrimSpace(after)
			}
			for _, kw := range []string{"assume ", "inhale "} {
				if strings.HasPrefix(bodyClause, kw) {
					out = append(out, strictViolation{
						File:    path,
						Line:    lineNo,
						Rule:    "no_body_assume",
						Message: fmt.Sprintf("`// @ %s...` is disallowed under -strict-ai", strings.TrimSpace(kw)),
						Hint:    "Remove the unverified assumption; strengthen preconditions (`// @ requires`), loop invariants, or package invariants instead.",
					})
					break
				}
			}
		}
	}
	return out
}
