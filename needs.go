package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// needsReport is the fast, zero-Docker pre-flight inventory emitted by
// `gnoprove -needs <file.gno|pkgdir>` (inspired by go2lean's `needs` command).
// It tells an engineer or AI agent in <1s:
//   - which functions translate cleanly for Viper+Z3,
//   - which functions/constructs are refused (and which are pure bit-level /
//     fixed-point candidates for the Lean 4 companion backend),
//   - which external calls currently fall back to unmodeled stubs (need a
//     speclib `assume func` contract), and
//   - how active PREMISES split across Lean-proved, VM-oracle-tested, and
//     unchecked tiers.
type needsReport struct {
	Input           string          `json:"input"`
	ReadyFunctions  []string        `json:"ready_functions"`
	Refusals        []needsRefusal  `json:"refusals,omitempty"`
	UnmodeledStubs  []string        `json:"unmodeled_stubs,omitempty"`
	PremisesLean    []string        `json:"premises_lean,omitempty"`
	PremisesTested  []string        `json:"premises_tested,omitempty"`
	PremisesUnknown []string        `json:"premises_unchecked,omitempty"`
}

type needsRefusal struct {
	Message       string `json:"message"`
	LeanCandidate bool   `json:"lean_candidate,omitempty"`
}

// isLeanMathCandidate flags translator refusals that correspond to pure
// bit-level, fixed-point, or fixed-size limb-array math — the exact class
// where gnoprove's Lean 4 companion backend excels.
func isLeanMathCandidate(msg string) bool {
	low := strings.ToLower(msg)
	for _, kw := range []string{
		"indexing a non-slice",
		"bit",
		"shift",
		"fixed-size array",
		"array literal",
		"float",
	} {
		if strings.Contains(low, kw) {
			return true
		}
	}
	return false
}

var reStubMethod = regexp.MustCompile(`(?m)^method ([A-Za-z0-9_]+)\([^)]*\)(?: returns \([^)]*\))?\s*$`)

// unmodeledStubs finds external call stubs emitted with no body and no
// assumed speclib contract (i.e. empty Viper stubs promising nothing).
func unmodeledStubs(vpr string, tr *translator) []string {
	lines := strings.Split(vpr, "\n")
	var out []string
	seen := map[string]bool{}
	for i, line := range lines {
		m := reStubMethod.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		name := m[1]
		if name == "slot_reentry" || strings.HasPrefix(name, "fnvalue_") ||
			tr.assumedLib[name] || slices.Contains(tr.emitted, name) || seen[name] {
			continue
		}
		// Check that the method has no body (`{` on following indented/clause lines).
		hasBody := false
		for j := i + 1; j < len(lines); j++ {
			trimmed := strings.TrimSpace(lines[j])
			if trimmed == "" {
				break
			}
			if trimmed == "{" || strings.HasPrefix(trimmed, "{") {
				hasBody = true
				break
			}
			if strings.HasPrefix(trimmed, "method ") || strings.HasPrefix(trimmed, "function ") {
				break
			}
		}
		if !hasBody {
			seen[name] = true
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

func buildNeedsReport(input string) (needsReport, error) {
	paths, err := inputFiles(input)
	if err != nil {
		return needsReport{}, err
	}
	vpr, tr, err := translatePackage(paths, true)
	if err != nil {
		return needsReport{}, err
	}
	ready := gnoNamesOf(tr, tr.emitted)
	sort.Strings(ready)

	var refusals []needsRefusal
	for _, r := range tr.refusals() {
		refusals = append(refusals, needsRefusal{
			Message:       r,
			LeanCandidate: isLeanMathCandidate(r),
		})
	}
	stubs := unmodeledStubs(vpr, tr)
	untested, tested := splitPremises(tr.premises, tr.oracleChecked)
	leanProved := append([]string{}, tr.leanChecked...)
	untested = filterOutLean(untested, leanProved)
	sort.Strings(leanProved)
	sort.Strings(tested)
	sort.Strings(untested)

	return needsReport{
		Input:           input,
		ReadyFunctions:  ready,
		Refusals:        refusals,
		UnmodeledStubs:  stubs,
		PremisesLean:    leanProved,
		PremisesTested:  tested,
		PremisesUnknown: untested,
	}, nil
}

func runNeeds(input string, asJSON bool, w io.Writer) int {
	rep, err := buildNeedsReport(input)
	if err != nil {
		fmt.Fprintf(os.Stderr, "gnoprove -needs: %v\n", err)
		return 1
	}
	if asJSON {
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		_ = enc.Encode(rep)
		return 0
	}
	fmt.Fprintf(w, "Needs report for %s\n", rep.Input)
	fmt.Fprintf(w, "  Viper+Z3 ready:   %d function(s)\n", len(rep.ReadyFunctions))
	fmt.Fprintf(w, "  Refusals:         %d\n", len(rep.Refusals))
	leanCount := 0
	for _, r := range rep.Refusals {
		tag := ""
		if r.LeanCandidate {
			tag = "  [Lean 4 candidate]"
			leanCount++
		}
		fmt.Fprintf(w, "    - %s%s\n", r.Message, tag)
	}
	if leanCount > 0 {
		fmt.Fprintf(w, "  Hint: %d refusal(s) look like pure bit-level/fixed-point math suited for the Lean 4 companion backend (lean/GnoLean/).\n", leanCount)
	}
	fmt.Fprintf(w, "  Unmodeled stubs:  %d\n", len(rep.UnmodeledStubs))
	for _, s := range rep.UnmodeledStubs {
		fmt.Fprintf(w, "    - %s\n", s)
	}
	fmt.Fprintf(w, "  Premises:\n")
	fmt.Fprintf(w, "    Lean 4 proved (0 sorry): %d", len(rep.PremisesLean))
	if len(rep.PremisesLean) > 0 {
		fmt.Fprintf(w, " (%s)", strings.Join(rep.PremisesLean, ", "))
	}
	fmt.Fprintln(w)
	fmt.Fprintf(w, "    GnoVM oracle tested:     %d", len(rep.PremisesTested))
	if len(rep.PremisesTested) > 0 {
		fmt.Fprintf(w, " (%s)", strings.Join(rep.PremisesTested, ", "))
	}
	fmt.Fprintln(w)
	fmt.Fprintf(w, "    Unchecked:               %d", len(rep.PremisesUnknown))
	if len(rep.PremisesUnknown) > 0 {
		fmt.Fprintf(w, " (%s)", strings.Join(rep.PremisesUnknown, ", "))
	}
	fmt.Fprintln(w)
	return 0
}
