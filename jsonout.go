package main

import (
	"encoding/json"
	"io"
	"strconv"
	"strings"
)

// jsonReport is the machine-readable output emitted by -output-json for AI
// agents, editors, and CI pipelines.
type jsonReport struct {
	Record               *verdictRecord   `json:"-"`
	Version              string           `json:"version"`
	Input                string           `json:"input"`
	Verdict              string           `json:"verdict"`
	Grade                string           `json:"grade,omitempty"`
	UncheckedAssumptions []string         `json:"unchecked_assumptions,omitempty"`
	OutsideRange         []string         `json:"outside_range,omitempty"` // what made verdict "conditional"
	Scope                string           `json:"scope,omitempty"`
	Covered              int              `json:"covered"`
	Dropped              int              `json:"dropped"`
	VprPath              string           `json:"vpr_path,omitempty"`
	VprLines             int              `json:"vpr_lines,omitempty"`
	StrictAI             bool             `json:"strict_ai,omitempty"`
	AutoFold             bool             `json:"auto_fold,omitempty"`
	ReproFile            string           `json:"repro_file,omitempty"`
	ReproStatus          string           `json:"repro_status,omitempty"`
	ReproOutput          string           `json:"repro_output,omitempty"`
	Diagnostics          []jsonDiagnostic `json:"diagnostics"`
	Invariants           []string         `json:"invariants,omitempty"`
	Premises             *jsonPremises    `json:"premises,omitempty"`
	Reentered            []string         `json:"reentered,omitempty"`
	WritesThrough        []string         `json:"writes_through,omitempty"`
	Exposed              string           `json:"exposed,omitempty"`
	Assumed              []string         `json:"assumed,omitempty"`
	Latches              []string         `json:"latches,omitempty"`
}

type jsonPremises struct {
	Lean     []string `json:"lean,omitempty"`
	Tested   []string `json:"tested,omitempty"`
	Untested []string `json:"untested,omitempty"`
}

type jsonDiagnostic struct {
	File      string   `json:"file,omitempty"`
	Line      int      `json:"line,omitempty"`
	Kind      string   `json:"kind"` // refusal | strict_ai | fault | verification_failure | vacuity
	Category  string   `json:"category,omitempty"`
	Rule      string   `json:"rule,omitempty"`
	Func      string   `json:"func,omitempty"`
	Message   string   `json:"message"`
	Generated string   `json:"generated,omitempty"`
	Hint      string   `json:"hint,omitempty"`
	Where     string   `json:"where,omitempty"`
	Trace     []string `json:"trace,omitempty"`
}

func writeJSONReport(w io.Writer, r jsonReport) error {
	if r.Diagnostics == nil {
		r.Diagnostics = []jsonDiagnostic{}
	}
	enrichReportDiagnostics(&r)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(r)
}

// parseTranslatorError turns a `LINE: message` translator refusal into a
// structured jsonDiagnostic with an actionable hint.
func parseTranslatorError(input, errStr string) jsonDiagnostic {
	line := 0
	msg := errStr
	if numStr, rest, ok := strings.Cut(errStr, ":"); ok {
		if n, err := strconv.Atoi(strings.TrimSpace(numStr)); err == nil {
			line = n
			msg = strings.TrimSpace(rest)
		}
	}
	return jsonDiagnostic{
		File:    input,
		Line:    line,
		Kind:    "refusal",
		Message: msg,
		Hint:    hintForDiagnostic("refusal", msg, ""),
	}
}

// parseBackendError maps a Silicon/Carbon `.vpr@LINE.` error line back to Gno
// coordinates, function name, generated Viper line, counterexample `where:`,
// and an actionable fix hint.
func parseBackendError(gnoPath, vpr, line, where string, gnoLine map[string]int) jsonDiagnostic {
	d := jsonDiagnostic{
		File:    gnoPath,
		Kind:    "verification_failure",
		Message: humanizeViper(strings.TrimSpace(line)),
		Where:   strings.TrimPrefix(strings.TrimSpace(where), "where: "),
	}
	if m := posRe.FindStringSubmatch(line); m != nil {
		if n, err := strconv.Atoi(m[1]); err == nil {
			generated := strings.Split(vpr, "\n")
			if n-1 >= 0 && n-1 < len(generated) {
				d.Generated = strings.TrimSpace(generated[n-1])
			}
			for _, r := range declRanges(vpr) {
				if r.start <= n && n <= r.end {
					d.Func = r.name
					if ln := gnoLine[r.name]; ln > 0 {
						d.Line = ln
					}
					break
				}
			}
		}
	}
	d.Hint = hintForDiagnostic(d.Kind, d.Message, d.Generated)
	return d
}

// hintForDiagnostic produces a concise, Gno-level remediation hint for common
// translator refusals and Viper verification failures.
func hintForDiagnostic(kind, msg, generated string) string {
	low := strings.ToLower(msg + " " + generated)
	switch {
	case strings.Contains(low, "insufficient permission") || strings.Contains(low, "might not have permission"):
		return "Add `//@ owns(...)` or `//@ reads(...)` for the accessed field/object, or run with `-auto-fold` / add `//@ unfold` if it lives inside a predicate."
	case strings.Contains(low, "a call that may re-enter owes the invariant"):
		return "Restore the package invariant before calling external realms or interfaces, or guard re-entry with `//@ noreentry <flag>`."
	case strings.Contains(low, "postcondition") && strings.Contains(low, "might not hold"):
		return "Check the counterexample values (`where:`); either fix the implementation bug, strengthen `//@ requires`, or add a loop `//@ invariant`."
	case strings.Contains(low, "loop invariant") && (strings.Contains(low, "might not be preserved") || strings.Contains(low, "might not hold on entry")):
		return "Ensure the loop `//@ invariant` holds before the loop starts and is re-established at the end of every iteration."
	case strings.Contains(low, "precondition") && strings.Contains(low, "might not hold"):
		return "Establish the callee's `//@ requires` clauses (including permissions and bounds) before the call."
	case strings.Contains(low, "write check:") || strings.Contains(low, "illegal write"):
		return "Only mutate objects owned by this realm; ensure the target is allocated by this realm or guarded by `owned(...)`."
	case strings.Contains(low, "cross:"):
		return "Ensure `cross(cur)` is called with the current realm token from a crossing function."
	case strings.Contains(low, "banker:"):
		return "Check banker realm authority (`from == realm address`), positive coin amounts, and valid denoms before calling banker methods."
	case strings.Contains(low, "// overflow") || strings.Contains(low, "integer overflow") || strings.Contains(low, "bounds("):
		return "Guard integer arithmetic against overflow/underflow (bound inputs in `//@ requires` or use checked arithmetic from `math/overflow`)."
	case strings.Contains(low, "division by zero") || strings.Contains(low, "divisor"):
		return "Guard the division with a non-zero check (`d != 0`) or require `d != 0` in `//@ requires`."
	case strings.Contains(low, "index out of bounds") || strings.Contains(low, "slice bounds"):
		return "Guard slice/array indexing with `0 <= i && i < len(s)` or carry the bound in a precondition/loop invariant."
	case strings.Contains(low, "function value with no static target"):
		return "Pass a statically known function/literal or annotate the callback slot with `//@ slot <Contract>`."
	case strings.Contains(low, "self-referring type"):
		return "Avoid passing unbounded recursive foreign structs to contract-less calls, or use a shipped spec module (`//@ use \"avl/objects\"`)."
	case strings.Contains(low, "inside a loop with a quantified invariant"):
		return "An opaque call inside a loop with slice/map permissions hits a Silicon snapshot limit (T254). Give the callee an explicit contract (or `//@ use` speclib module), or move the call outside the loop."
	case strings.Contains(low, "whose reach the model cannot bound"):
		return "A contract-less callee receives a slice/object whose mutations gnoprove cannot bound. Annotate the callee, load a `//@ use` speclib module, or avoid passing mutable slices to unannotated helpers."
	case strings.Contains(low, "whose cell the model cannot name") || strings.Contains(low, "*float"):
		return "Avoid passing untyped `any` or `*float` pointers across contract-less calls; use concrete types or add a callee contract."
	case strings.Contains(low, "its go type is unknown"):
		return "Give the variable an explicit concrete Go type or add a contract to the opaque callee."
	case strings.Contains(low, "array held in a cell is not modelled"):
		return "Addressed/sliced fixed-size arrays cannot be forgotten across opaque calls; use a slice or annotate the callee."
	case strings.Contains(low, "recover() is unsupported"):
		return "gnoprove treats panic as an aborted path and does not model recover(); keep recover() in a thin wrapper outside the verified core."
	case strings.Contains(low, "viper declarations in a file with nopanic"):
		return "Move inline `/*@ predicate ... */` declarations out of files using `//@ nopanic`, or omit `nopanic` on predicate methods."
	case strings.Contains(low, "vacuous") || kind == "vacuity":
		return "A precondition or invariant is contradictory (or a body cannot reach its exit); relax the `//@ requires` or check unreachable panics."
	default:
		return ""
	}
}

// buildJSONReport populates the shared metadata fields of a jsonReport from a
// completed translation.
func buildJSONReport(input, vprPath, vpr string, t *translator, paths []string, strictAI, autoFold bool) jsonReport {
	r := jsonReport{
		Version:       proverVersion(),
		Input:         input,
		Covered:       len(t.emitted),
		Dropped:       len(t.dropped),
		VprPath:       vprPath,
		VprLines:      strings.Count(vpr, "\n"),
		StrictAI:      strictAI,
		AutoFold:      autoFold,
		Diagnostics:   []jsonDiagnostic{},
		Invariants:    t.invariantReport(),
		Reentered:     t.dynamicHavocs(vpr),
		WritesThrough: t.launderWrites,
		Exposed:       t.exposedLine(),
		Assumed:       t.assumed,
		Latches:       t.latchReport(vpr),
	}
	untested, tested := splitPremises(t.premises, t.oracleChecked)
	leanClaimed := append([]string{}, t.leanChecked...)
	if len(leanClaimed) > 0 || len(tested) > 0 || len(untested) > 0 {
		r.Premises = &jsonPremises{Lean: leanClaimed, Tested: tested, Untested: untested}
	}
	return r
}

// filterScope describes whether a run verified the full package or was
// restricted by -func, -safety, or -gate.
func filterScope(funcFilter string, safety, gate bool) string {
	var parts []string
	if f := strings.TrimSpace(funcFilter); f != "" {
		parts = append(parts, "-func "+f)
	}
	if safety {
		parts = append(parts, "-safety")
	}
	if gate {
		parts = append(parts, "-gate")
	}
	if len(parts) == 0 {
		return "full"
	}
	return "filtered: " + strings.Join(parts, ", ")
}

// filteredMethodCounts returns (checked, total) user function counts for a run,
// accounting for -func filtering when set.
func filteredMethodCounts(emitted []string, dropped int, funcFilter string) (int, int) {
	total := len(emitted) + dropped
	if strings.TrimSpace(funcFilter) == "" {
		return len(emitted), total
	}
	f := parseFuncFilter(funcFilter)
	checked := 0
	for _, m := range emitted {
		if matchesFuncFilter(m, f) {
			checked++
		}
	}
	return checked, total
}
