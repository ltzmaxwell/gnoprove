package main

import (
	"fmt"
	"strings"
)

// classifyDiagnostic assigns a plain-English root-cause triage category so
// developers and AI agents immediately distinguish confirmed bugs, overflow
// risks, missing permissions/invariants, timeouts, and strict-AI violations.
func classifyDiagnostic(d jsonDiagnostic, reproStatus string) string {
	switch d.Kind {
	case "strict_ai":
		return "strict_ai_violation"
	case "vacuity":
		return "vacuous_spec"
	case "refusal":
		return "translator_refusal"
	case "fault":
		return "internal_fault"
	}
	low := strings.ToLower(d.Message + " " + d.Generated)
	switch {
	case strings.Contains(low, "timed out"):
		return "timeout"
	case strings.Contains(low, "insufficient permission") || strings.Contains(low, "might not have permission"):
		return "missing_permission"
	case strings.Contains(low, "loop invariant"):
		return "missing_invariant"
	case strings.Contains(low, "re-enter") || strings.Contains(low, "reentrancy"):
		return "reentrancy_risk"
	case strings.Contains(low, "9223372036854775807") || strings.Contains(low, "-9223372036854775808") ||
		strings.Contains(low, "18446744073709551615") || strings.Contains(low, "overflow") || strings.Contains(low, "underflow"):
		if reproStatus == "confirmed_bug" {
			return "confirmed_bug"
		}
		return "overflow_risk"
	case reproStatus == "confirmed_bug":
		return "confirmed_bug"
	default:
		return "contract_violation"
	}
}

// buildCounterexampleTrace converts a flat `where:` string (such as
// "height = 0, totalGrant = 0, old(totalGrant) = 6754, claimed = 6754, result = 6754")
// into a chronological, easy-to-read step-by-step execution trace.
func buildCounterexampleTrace(fnName, message, where string) []string {
	where = strings.TrimPrefix(strings.TrimSpace(where), "where: ")
	if where == "" {
		return nil
	}
	var before, after []string
	var resVal string
	for _, rawPart := range strings.Split(where, ", ") {
		part := strings.TrimSpace(rawPart)
		k, v, ok := strings.Cut(part, " = ")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		switch {
		case strings.HasPrefix(k, "old(") && strings.HasSuffix(k, ")"):
			inner := strings.TrimSuffix(strings.TrimPrefix(k, "old("), ")")
			before = append(before, fmt.Sprintf("%s = %s", inner, v))
		case k == "result" || k == "res0":
			resVal = v
		default:
			after = append(after, fmt.Sprintf("%s = %s", k, v))
		}
	}
	var trace []string
	if len(before) > 0 {
		trace = append(trace, "1. Before call: "+strings.Join(before, ", "))
	}
	step := len(trace) + 1
	if fnName != "" {
		if len(after) > 0 {
			trace = append(trace, fmt.Sprintf("%d. Call & state in %s: %s", step, fnName, strings.Join(after, ", ")))
		} else {
			trace = append(trace, fmt.Sprintf("%d. Call: %s(...)", step, fnName))
		}
	} else if len(after) > 0 {
		trace = append(trace, fmt.Sprintf("%d. State: %s", step, strings.Join(after, ", ")))
	}
	if resVal != "" {
		trace = append(trace, fmt.Sprintf("%d. Returned: result = %s", len(trace)+1, resVal))
	}
	if message != "" {
		trace = append(trace, fmt.Sprintf("%d. Failed check: %s", len(trace)+1, message))
	}
	return trace
}

// enrichReportDiagnostics populates root-cause Category and step-by-step Trace
// on every diagnostic in rep.
func enrichReportDiagnostics(rep *jsonReport) {
	for i := range rep.Diagnostics {
		d := &rep.Diagnostics[i]
		if d.Category == "" {
			d.Category = classifyDiagnostic(*d, rep.ReproStatus)
		}
		if len(d.Trace) == 0 && d.Where != "" {
			d.Trace = buildCounterexampleTrace(d.Func, d.Message, d.Where)
		}
	}
}

// renderMarkdownReport formats one or more target reports into a crisp GitHub
// PR-comment / Actions Step Summary Markdown document.
func renderMarkdownReport(reports []jsonReport, title string) string {
	var b strings.Builder
	if title == "" {
		title = "gnoprove Formal Verification Summary"
	}
	totalCovered := 0
	totalDiags := 0
	allPassed := true
	for i := range reports {
		enrichReportDiagnostics(&reports[i])
		vr := verdictRecordFromJSON(reports[i])
		totalCovered += vr.FunctionsChecked
		totalDiags += len(reports[i].Diagnostics)
		if vr.exitCode() != 0 {
			allPassed = false
		}
	}

	badge := "✅ PASSED"
	if !allPassed {
		badge = "❌ FAILED"
	}
	fmt.Fprintf(&b, "## %s — %s\n\n", title, badge)
	fmt.Fprintf(&b, "| Target | Verdict | Functions Covered | Findings | GnoVM Repro |\n")
	fmt.Fprintf(&b, "| --- | --- | ---: | ---: | --- |\n")
	for _, r := range reports {
		vr := verdictRecordFromJSON(r)
		icon := "✅"
		if vr.exitCode() != 0 {
			icon = "❌"
		}
		repro := "—"
		if r.ReproStatus != "" {
			repro = "`" + r.ReproStatus + "`"
		}
		fmt.Fprintf(&b, "| `%s` | %s `%s` | %d | %d | %s |\n",
			r.Input, icon, r.Verdict, vr.FunctionsChecked, len(r.Diagnostics), repro)
	}
	fmt.Fprintf(&b, "\n**Total:** %d function(s) covered, %d finding(s).\n", totalCovered, totalDiags)
	head := "\n### Passing, but outside the tested range\n\n"
	for _, r := range reports {
		if vr := verdictRecordFromJSON(r); vr.exitCode() == 0 && len(vr.OutsideRange) > 0 {
			fmt.Fprintf(&b, "%s- `%s`: %s\n", head, r.Input, strings.Join(rangeNames(vr.OutsideRange), ", "))
			head = ""
		}
	}

	if totalDiags > 0 {
		b.WriteString("\n### Findings & Root-Cause Triage\n\n")
		for _, r := range reports {
			for _, d := range r.Diagnostics {
				loc := d.File
				if loc == "" {
					loc = r.Input
				}
				if d.Line > 0 {
					loc = fmt.Sprintf("%s:%d", loc, d.Line)
				}
				fn := d.Func
				if fn == "" {
					fn = "package"
				}
				fmt.Fprintf(&b, "- **[`%s`]** `%s` (`%s`): %s\n", d.Category, loc, fn, d.Message)
				if len(d.Trace) > 0 {
					b.WriteString("  <details><summary>Step-by-step counterexample trace</summary>\n\n")
					b.WriteString("  ```text\n")
					for _, step := range d.Trace {
						fmt.Fprintf(&b, "  %s\n", step)
					}
					b.WriteString("  ```\n  </details>\n")
				}
				if d.Hint != "" {
					fmt.Fprintf(&b, "  - *Fix hint:* %s\n", d.Hint)
				}
			}
		}
	}
	return b.String()
}
