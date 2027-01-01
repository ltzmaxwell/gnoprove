package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
)

// flagStability classifies every CLI flag declared in main.go as "core" or
// "experimental" (pinned against main.go and docs/stability.md by
// TestP22StabilitySurfacePinned).
var flagStability = map[string]string{
	// Core flags
	"audit":             "core",
	"auto-fold":         "core",
	"backend":           "core",
	"cache-only":        "core",
	"callargs":          "core",
	"cert":              "core",
	"check-overflow":    "core",
	"counterexample":    "core",
	"excerpt":           "core",
	"exposed-only":      "core",
	"func":              "core",
	"gate":              "core",
	"image":             "core",
	"image-carbon":      "core",
	"no-cache":          "core",
	"o":                 "core",
	"output-json":       "core",
	"partial":           "core",
	"pkgpath":           "core",
	"realms":            "core",
	"recheck":           "core",
	"recheck-any-image": "core",
	"registry":          "core",
	"replay":            "core",
	"safety":            "core",
	"spec":              "core",
	"speclib":           "core",
	"speclist":          "core",
	"strict-ai":         "core",
	"vacuity":           "core",
	"verify":            "core",
	"version":           "core",
	"z3":                "core",

	// Experimental flags (cannot print "verified" or "PROVED")
	"auto-frame":         "experimental",
	"check":              "experimental",
	"config":             "experimental",
	"doctor":             "experimental",
	"emit-lean-manifest": "experimental",
	"emit-spec":          "experimental",
	"errors":             "experimental",
	"fuzz":               "experimental",
	"gno":                "experimental",
	"incremental":        "experimental",
	"init":               "experimental",
	"init-spec":          "experimental",
	"isolate-methods":    "experimental",
	"lean-dir":           "experimental",
	"lean-manifest":      "experimental",
	"local":              "experimental",
	"lsp":                "experimental",
	"mutate":             "experimental",
	"mutate-dry-run":     "experimental",
	"mutate-file":        "experimental",
	"mutate-limit":       "experimental",
	"needs":              "experimental",
	"no-stamps":          "experimental",
	"only":               "experimental",
	"oracle":             "experimental",
	"profile":            "experimental",
	"report":             "experimental",
	"report-md":          "experimental",
	"repro":              "experimental",
	"repro-run":          "experimental",
	"sarif":              "experimental",
	"scan":               "experimental",
	"seed":               "experimental",
	"typestats":          "experimental",
	"warm":               "experimental",
	"warm-stop":          "experimental",
	"prefetch":           "experimental",
	"j":                  "experimental",
}

var (
	configMode          bool
	emitSpecMode        bool
	reportMDMode        bool
	reproMode           bool
	sarifMode           bool
	typestatsMode       bool
	recheckExperimental bool
)

// isExperimentalRun reports whether any experimental verification mode or
// wrapper (such as -incremental, -isolate-methods, -profile, -lean-manifest,
// -auto-frame, -no-stamps, -config, -warm, -local, -emit-spec, -report-md,
// -repro/-repro-run, -sarif, -typestats, any CLI flag classified "experimental"
// in flagStability, or GNOPROVE_EXPERIMENTAL=1 from gnoprove-mcp) is active.
// Experimental runs cannot print "verified" or "PROVED".
func isExperimentalRun() bool {
	if incrementalMode || isolateMode || profileMode ||
		warmMode || localSolver || configMode || emitSpecMode || reportMDMode || reproMode || sarifMode || typestatsMode ||
		recheckExperimental ||
		strings.TrimSpace(leanManifestFlag) != "" ||
		autoFrame || noStamps ||
		os.Getenv("GNOPROVE_EXPERIMENTAL") == "1" {
		return true
	}
	expFlag := false
	flag.Visit(func(f *flag.Flag) {
		if flagStability[f.Name] != "experimental" {
			return
		}
		v := strings.TrimSpace(f.Value.String())
		if v == "" || v == "false" || v == "0" {
			return
		}
		expFlag = true
	})
	return expFlag
}

// backendStatus records what the verification pipeline did on a target.
type backendStatus string

const (
	backendStatusNotRun    backendStatus = "not_run"
	backendStatusError     backendStatus = "error"
	backendStatusStrictAI  backendStatus = "strict_ai_rejected"
	backendStatusRefused   backendStatus = "refused"
	backendStatusSelfCheck backendStatus = "fault"
	backendStatusNothing   backendStatus = "nothing_translated"
	backendStatusVerified  backendStatus = "verified"
	backendStatusFailed    backendStatus = "failed"
)

// probeOutcome records the result of a vacuity probe (contracts or bodies).
type probeOutcome string

const (
	probeNotRun       probeOutcome = "NOT_RUN"
	probePass         probeOutcome = "PASS"
	probeVacuous      probeOutcome = "VACUOUS"
	probeInconclusive probeOutcome = "INCONCLUSIVE"
	probeNotChecked   probeOutcome = "NOT-CHECKED"
)

// verdictRecord is the single trusted verdict struct from which CLI text,
// JSON, SARIF, certificate verdicts, and process exit codes are all projected.
// No output path computes its own verdict.
type verdictRecord struct {
	FunctionsSeen    int           `json:"functions_seen"`
	FunctionsChecked int           `json:"functions_checked"`
	FunctionsDropped int           `json:"functions_dropped"`
	Filter           string        `json:"filter"` // "full" or "filtered: ..."
	FuncFilter       string        `json:"func_filter,omitempty"`
	SafetyOnly       bool          `json:"safety_only,omitempty"`
	GateMode         bool          `json:"gate_mode,omitempty"`
	Excerpt          bool          `json:"excerpt,omitempty"`
	Experimental     bool          `json:"experimental,omitempty"`
	PkgPath          string        `json:"pkg_path,omitempty"`
	ProbesRun        bool          `json:"probes_run"`
	ContractsProbe   probeOutcome  `json:"contracts_probe"`
	BodiesProbe      probeOutcome  `json:"bodies_probe"`
	VacuousNames     []string      `json:"vacuous_names,omitempty"`
	Backend          backendStatus `json:"backend_status"`

	// Premise & coverage accounting shared with certificates and JSON output.
	AssumedCount       int      `json:"assumed_count,omitempty"`
	Premises           []string `json:"premises,omitempty"`
	PremisesTested     []string `json:"premises_tested,omitempty"`
	PremisesLean       []string `json:"premises_lean,omitempty"`
	ReentrancyCount      int      `json:"reentrancy_count,omitempty"`
	WritesThroughCount   int      `json:"writes_through_count,omitempty"`
	NopanicPremisesCount int      `json:"nopanic_premises_count,omitempty"`
	InferredCount        int      `json:"inferred_count,omitempty"`
	ReadsCount           int      `json:"reads_count,omitempty"`
	CallbacksCount       int      `json:"callbacks_count,omitempty"`
	RefusedCount         int      `json:"refused_count,omitempty"`
	Measures             []string `json:"measures,omitempty"`
	RawViperCount        int      `json:"raw_viper_count,omitempty"`
	UsesFloats           bool     `json:"uses_floats,omitempty"`
	UsesBits             bool     `json:"uses_bits,omitempty"`
	ViperScanned         bool     `json:"viper_scanned,omitempty"`
	OutsideRange         []string `json:"outside_range,omitempty"` // see testedrange.go
}

// newVerdictRecord initializes a verdictRecord from a completed translation
// and run options (before or after backend and vacuity probes).
func newVerdictRecord(t *translator, funcFilter string, safety, gate, excerpt bool) verdictRecord {
	var emitted []string
	dropped := 0
	var premises, tested, lean, measures []string
	var assumed, reads, callbacks, refused int
	if t != nil {
		emitted = t.emitted
		dropped = len(t.dropped)
		premises, tested = splitPremises(t.premises, t.oracleChecked)
		lean = append([]string{}, t.leanChecked...)
		measures = append([]string{}, t.vprMeasures...)
		assumed = len(t.assumed)
		reads = len(t.reads)
		callbacks = len(t.bindings)
		refused = len(t.refusals())
	}
	checked, seen := filteredMethodCounts(emitted, dropped, funcFilter)
	if len(emitted) == 0 && strings.TrimSpace(funcFilter) == "" {
		checked, seen = 0, dropped
	}
	return verdictRecord{
		FunctionsSeen:    seen,
		FunctionsChecked: checked,
		FunctionsDropped: dropped,
		Filter:           filterScope(funcFilter, safety, gate),
		FuncFilter:       strings.TrimSpace(funcFilter),
		SafetyOnly:       safety,
		GateMode:         gate,
		Excerpt:          excerpt,
		Experimental:     isExperimentalRun(),
		ProbesRun:        false,
		ContractsProbe:   probeNotRun,
		BodiesProbe:      probeNotRun,
		Backend:          backendStatusNotRun,
		AssumedCount:     assumed,
		Premises:         premises,
		PremisesTested:   tested,
		PremisesLean:     lean,
		ReadsCount:       reads,
		CallbacksCount:   callbacks,
		RefusedCount:     refused,
		Measures:         measures,
	}
}

// verdictRecordFromCert builds the canonical verdictRecord for a certificate.
func verdictRecordFromCert(c *cert, verified bool) verdictRecord {
	r := c.Result
	total := len(r.Proved) + len(r.Assumed) + len(r.NotCovered)
	be := backendStatusFailed
	if verified {
		if len(r.Proved) == 0 {
			be = backendStatusNothing
		} else {
			be = backendStatusVerified
		}
	}
	safety := strings.Contains(c.Package.Scope, "safety-only") || certBoolFlag(c.Prover.Args, "safety")
	excerpt := strings.HasPrefix(c.Package.Scope, "excerpt") || certBoolFlag(c.Prover.Args, "excerpt")
	gate := certBoolFlag(c.Prover.Args, "gate")
	funcFilter, _ := certArgValue(c.Prover.Args, "func")
	experimental := isExperimentalRun() || certArgsHasExperimental(c.Prover.Args)
	scope := filterScope(funcFilter, safety, gate)
	return verdictRecord{
		FunctionsSeen:        total,
		FunctionsChecked:     len(r.Proved),
		FunctionsDropped:     len(r.NotCovered),
		Filter:               scope,
		FuncFilter:           strings.TrimSpace(funcFilter),
		SafetyOnly:           safety,
		GateMode:             gate,
		Excerpt:              excerpt,
		Experimental:         experimental,
		PkgPath:              c.Package.Path,
		ProbesRun:            true,
		ContractsProbe:       probeOutcome(r.Vacuity.Contracts),
		BodiesProbe:          probeOutcome(r.Vacuity.Bodies),
		VacuousNames:         append([]string{}, r.Vacuity.Vacuous...),
		Backend:              be,
		AssumedCount:         len(r.Assumed),
		Premises:             append([]string{}, r.Premises...),
		PremisesTested:       append([]string{}, r.PremisesTested...),
		PremisesLean:         append([]string{}, r.PremisesLean...),
		ReentrancyCount:      len(r.Reentrancy),
		WritesThroughCount:   len(r.WritesThrough),
		NopanicPremisesCount: len(r.NopanicPremises),
		InferredCount:        len(r.Inferred),
		ReadsCount:           len(r.Reads),
		CallbacksCount:       len(r.Callbacks),
		RefusedCount:         len(r.Refused),
		Measures:             append([]string{}, r.Measures...),
		RawViperCount:        len(r.RawViper),
		UsesFloats:           r.UsesFloats,
		UsesBits:             r.UsesBits,
		ViperScanned:         r.ViperScanned,
		OutsideRange:         append([]string{}, r.OutsideRange...),
	}
}

func (v verdictRecord) probesPassed() bool {
	if !v.ProbesRun {
		return true
	}
	return v.ContractsProbe == probePass && v.BodiesProbe == probePass
}

func (v verdictRecord) probesVacuous() bool {
	return v.ProbesRun && (v.ContractsProbe == probeVacuous || v.BodiesProbe == probeVacuous)
}

// exitCode is the single process exit code decision for every core and
// structured path (0 = pass, 1 = failed/vacuous/refused/inconclusive).
func (v verdictRecord) exitCode() int {
	switch v.Backend {
	case backendStatusError, backendStatusStrictAI, backendStatusRefused, backendStatusSelfCheck, backendStatusNothing, backendStatusFailed:
		return 1
	case backendStatusNotRun:
		if !v.probesPassed() {
			return 1
		}
		return 0
	case backendStatusVerified:
		if v.FunctionsChecked == 0 || !v.probesPassed() {
			return 1
		}
		return 0
	default:
		return 1
	}
}

// certExitCode maps a certificate's persisted verdict string to an exit code.
func certExitCode(verdict string) int {
	switch verdict {
	case verdictProved, verdictPartial:
		return 0
	default:
		return 1
	}
}

// jsonVerdict returns the canonical JSON verdict label from this record.
func (v verdictRecord) jsonVerdict() string {
	switch v.Backend {
	case backendStatusError:
		return "error"
	case backendStatusStrictAI:
		return "strict_ai_rejected"
	case backendStatusRefused:
		return "refused"
	case backendStatusSelfCheck:
		return "fault"
	case backendStatusNothing, backendStatusFailed:
		return "failed"
	case backendStatusNotRun:
		if !v.probesPassed() {
			return "vacuous"
		}
		return "translated"
	case backendStatusVerified:
		if v.FunctionsChecked == 0 {
			return "failed"
		}
		if !v.probesPassed() {
			return "vacuous"
		}
		if v.GateMode {
			return "gate_passed"
		}
		if v.Experimental {
			return "experimental_pass"
		}
		return v.passWord()
	default:
		return "error"
	}
}

// sarifVerdict returns the SARIF run property verdict from this record.
// SARIF is an experimental output path, so it never prints "verified" or "PROVED".
func (v verdictRecord) sarifVerdict() string {
	jv := v.jsonVerdict()
	if jv == v.passWord() || jv == verdictProved {
		return "passed"
	}
	return jv
}

// passWord is what a complete passing run is called.
func (v verdictRecord) passWord() string {
	if len(v.OutsideRange) > 0 {
		return string(gradeConditional)
	}
	return "verified"
}

// textLine returns the CLI text verdict line when verification succeeded
// (empty when the run did not pass or was translate-only).
func (v verdictRecord) textLine() string {
	if v.Backend != backendStatusVerified || v.exitCode() != 0 {
		return ""
	}
	if v.GateMode {
		return fmt.Sprintf("gate passed: %d of %d functions (%s)", v.FunctionsChecked, v.FunctionsSeen, v.Filter)
	}
	if v.Experimental {
		return fmt.Sprintf("experimental check passed: %d of %d functions (%s)", v.FunctionsChecked, v.FunctionsSeen, v.Filter)
	}
	tail := ""
	if len(v.OutsideRange) > 0 {
		tail = " (" + v.rangeClause() + ")"
	}
	if v.Filter != "" && v.Filter != "full" {
		return fmt.Sprintf("%s %d of %d functions (filtered) [%s]%s",
			v.passWord(), v.FunctionsChecked, v.FunctionsSeen, strings.TrimPrefix(v.Filter, "filtered: "), tail)
	}
	if v.FunctionsDropped > 0 {
		return fmt.Sprintf("%s %d of %d functions (%d not translated, so not covered)%s",
			v.passWord(), v.FunctionsChecked, v.FunctionsSeen, v.FunctionsDropped, tail)
	}
	return fmt.Sprintf("%s %d functions%s", v.passWord(), v.FunctionsChecked, tail)
}

// certVerdict computes the certificate verdict and one-line summary from this
// record: the weakest link across backend, coverage, vacuity, and premises.
func (v verdictRecord) certVerdict() (string, string) {
	tail := fmt.Sprintf("; vacuity %s/%s", v.ContractsProbe, v.BodiesProbe)
	if v.Excerpt && !v.SafetyOnly {
		tail += "; an excerpt of " + v.PkgPath + ", not the package"
	}
	count := fmt.Sprintf("%d of %d functions proved", v.FunctionsChecked, v.FunctionsSeen)

	switch {
	case v.Backend == backendStatusFailed || v.Backend == backendStatusError || v.Backend == backendStatusRefused || v.Backend == backendStatusStrictAI || v.Backend == backendStatusSelfCheck:
		return verdictFailed, "the backend did not verify this file" + tail
	case v.Backend == backendStatusNothing || v.FunctionsChecked == 0:
		return verdictNothing, "no function translated, so nothing is covered" + tail
	case v.probesVacuous():
		return verdictVacuous, count + ", but " + strings.Join(v.VacuousNames, ", ") +
			" cannot be satisfied, so nothing proved under them means anything" + tail
	case !v.ProbesRun || !v.probesPassed():
		return verdictInconclusive, count + ", vacuity could not be read" + tail
	}

	var costs []string
	if v.UsesFloats {
		costs = append(costs, "uninterpreted floating-point domain (Flt)")
	}
	if v.UsesBits {
		costs = append(costs, "uninterpreted bitwise operations domain (Bits)")
	}
	if n := v.RawViperCount; n > 0 {
		costs = append(costs, fmt.Sprintf("%d raw Viper %s (outside GnoVM core)", n, plural(n, "block")))
	}
	if v.SafetyOnly {
		costs = append(costs, "safety-only mode: author contracts were not checked")
	}
	if len(v.OutsideRange) > 0 {
		costs = append(costs, "code "+v.rangeClause())
	}
	if n := v.AssumedCount; n > 0 {
		costs = append(costs, fmt.Sprintf("%d contracts assumed, not checked", n))
	}
	if n := len(v.Premises); n > 0 {
		costs = append(costs, fmt.Sprintf("%d %s assumed that nothing checks", n, plural(n, "premise")))
	}
	if n := len(v.PremisesLean); n > 0 {
		costs = append(costs, fmt.Sprintf("%d %s claimed in Lean, not re-checked by gnoprove", n, plural(n, "premise")))
	}
	if n := len(v.PremisesTested); n > 0 {
		costs = append(costs, fmt.Sprintf("%d %s assumed and tested on the VM by an oracle (check-premises.sh)", n, plural(n, "premise")))
	}
	if n := v.ReentrancyCount; n > 0 {
		word := "places where a dynamic call made the model forget state"
		if n == 1 {
			word = "place where a dynamic call made the model forget state"
		}
		costs = append(costs, fmt.Sprintf("%d %s", n, word))
	}
	if n := v.WritesThroughCount; n > 0 {
		costs = append(costs, fmt.Sprintf("%d inter-realm writes-through %s", n, plural(n, "assertion")))
	}
	if n := v.NopanicPremisesCount; n > 0 {
		costs = append(costs, fmt.Sprintf("%d nopanic stub %s", n, plural(n, "premise")))
	}
	if n := v.InferredCount; n > 0 {
		costs = append(costs, fmt.Sprintf("%d inferred ownership %s", n, plural(n, "clause")))
	}
	if n := v.ReadsCount; n > 0 {
		word := "reads assumed to be functions"
		if n == 1 {
			word = "read assumed to be a function"
		}
		costs = append(costs, fmt.Sprintf("%d %s", n, word))
	}
	if n := v.FunctionsDropped; n > 0 {
		costs = append(costs, fmt.Sprintf("%d functions not covered", n))
	}
	if n := v.CallbacksCount; n > 0 {
		costs = append(costs, fmt.Sprintf("%d callback contracts bound", n))
	}
	if n := v.RefusedCount; n > 0 {
		costs = append(costs, fmt.Sprintf("%d constructs refused", n))
	}
	var unprovedRec int
	for _, m := range v.Measures {
		if strings.Contains(m, fnRecursive) || strings.Contains(m, decreasesWild) {
			unprovedRec++
		}
	}
	if unprovedRec > 0 {
		costs = append(costs, fmt.Sprintf("%d unproved recursive/wildcard termination %s", unprovedRec, plural(unprovedRec, "claim")))
	}
	if len(costs) == 0 && !v.Excerpt && !v.SafetyOnly && !v.Experimental && !v.GateMode {
		return verdictProved, count + ", nothing assumed" + tail
	}
	if len(costs) == 0 {
		return verdictPartial, count + ", nothing assumed" + tail
	}
	return verdictPartial, count + " on " + strings.Join(costs, ", ") + tail
}

// applyToJSONReport stamps the verdictRecord onto a jsonReport so JSON and
// SARIF always reflect the exact same verdictRecord as CLI text and exit code.
func (v verdictRecord) applyToJSONReport(rep *jsonReport) {
	vr := v
	rep.Record = &vr
	rep.Verdict = v.jsonVerdict()
	g, assumptions := v.grade()
	rep.Grade = string(g)
	rep.UncheckedAssumptions = assumptions
	rep.Scope = v.Filter
	rep.OutsideRange = v.OutsideRange
	rep.Covered = v.FunctionsChecked
	rep.Dropped = v.FunctionsDropped
}

// verdictRecordFromJSON reconstructs a verdictRecord when a jsonReport was
// built directly (e.g. in unit tests) without a populated Record pointer.
func verdictRecordFromJSON(r jsonReport) verdictRecord {
	if r.Record != nil {
		return *r.Record
	}
	be := backendStatusNotRun
	switch r.Verdict {
	case "verified", string(gradeConditional):
		be = backendStatusVerified
	case "gate_passed":
		be = backendStatusVerified
	case "failed", verdictFailed:
		be = backendStatusFailed
	case "refused":
		be = backendStatusRefused
	case "strict_ai_rejected":
		be = backendStatusStrictAI
	case "fault":
		be = backendStatusSelfCheck
	case "error":
		be = backendStatusError
	case "vacuous", verdictVacuous:
		be = backendStatusVerified
	}
	vr := verdictRecord{
		FunctionsSeen:    r.Covered + r.Dropped,
		FunctionsChecked: r.Covered,
		FunctionsDropped: r.Dropped,
		Filter:           r.Scope,
		GateMode:         r.Verdict == "gate_passed",
		Backend:          be,
		OutsideRange:     r.OutsideRange,
	}
	if r.Verdict == string(gradeConditional) && len(r.OutsideRange) == 0 {
		vr.OutsideRange = []string{outUnknown}
	}
	if vr.Filter == "" {
		vr.Filter = "full"
	}
	if r.Verdict == "vacuous" || r.Verdict == verdictVacuous {
		vr.ProbesRun = true
		vr.ContractsProbe = probeVacuous
		vr.BodiesProbe = probePass
	}
	return vr
}
