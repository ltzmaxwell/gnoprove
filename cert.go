package main

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime/debug"
	"slices"
	"sort"
	"strings"
	"time"
)

// A certificate is what a proof run leaves behind: enough for someone else
// to re-run it, and enough to see what it did not cover. The second half is
// the point -- a record that drops the premises is a sticker, not evidence.
// v2: measures lists every Viper method and function; premisesTested lists
// the clauses an oracle runs on the VM, and premises only those nothing checks.
const certSchema = "gnoprove/cert/v2"

// schemaRows says which result rows a record of this schema can be compared
// on today, and why the others cannot. An unknown schema is an error.
func schemaRows(schema string) (skip []string, reason string, err error) {
	switch schema {
	case certSchema:
		return nil, "", nil
	case "gnoprove/cert/v1":
		return []string{"premises", "premisesTested", "measures"}, "meaning changed in v2", nil
	}
	return nil, "", fmt.Errorf("certificate schema %q, expected %q", schema, certSchema)
}

type cert struct {
	Schema  string      `json:"schema"`
	Package certPackage `json:"package"`
	Prover  certProver  `json:"prover"`
	Backend certBackend `json:"backend"`
	// Backends records every engine that produced a verdict for this source,
	// keyed by engine name ("silicon", "carbon"). Backend stays the engine
	// that produced Result, for v2 records that predate the second checker.
	Backends map[string]certBackend `json:"backends,omitempty"`
	Result   certResult             `json:"result"`
}

// certPackage binds the claim to source text. Scope is "package" or
// "excerpt": an excerpt is byte-identical to lines of the package it names
// and is still not that package, so it can never certify a deployed one.
type certPackage struct {
	Path string `json:"path"`
	// Source lists the command-line paths this certificate was run on, so
	// check-backends.sh can reconstruct them for -recheck.
	Source      []string   `json:"source,omitempty"`
	Scope       string     `json:"scope"`
	SrcHash     string     `json:"srcHash"`
	SpeclibHash string     `json:"speclibHash,omitempty"`
	Files       []certFile `json:"files"`
	// For a source check-verbatim.sh pairs with an on-chain package: how
	// many of that package's exported functions this run proves.
	Coverage string `json:"coverage,omitempty"`
}

// certPackageFor records the source of a certificate: the command-line
// paths, the canonical hash over them (plus any attached -spec files), and
// each file's hash.
func certPackageFor(pkgPath, scope string, paths []string) certPackage {
	hashPaths := append([]string{}, paths...)
	hashPaths = append(hashPaths, splitSpecList(sidecarSpecFlag)...)
	var libHash string
	if lib := strings.TrimSpace(userSpeclib); lib != "" {
		libHash = localDigest(lib)
	}
	return certPackage{
		Path:        pkgPath,
		Source:      append([]string{}, paths...),
		Scope:       scope,
		SrcHash:     hashFiles(hashPaths),
		SpeclibHash: libHash,
		Files:       fileHashes(hashPaths),
	}
}

type certFile struct {
	Name  string `json:"name"`
	Hash  string `json:"hash"`
	Lines int    `json:"lines"`
}

type certProver struct {
	Name    string   `json:"name"`
	Version string   `json:"version"`
	Commit  string   `json:"commit"`
	Args    []string `json:"args"`
}

// certBackend pins what answered the question. Nothing above Z3 changed
// between a proof that finished in 17s and one that crashed after 1h54m,
// so a certificate that does not name the solver cannot be re-run.
type certBackend struct {
	Image   string `json:"image"`
	Z3      string `json:"z3"`
	Timeout string `json:"timeout"`
}

// certResult is the claim and, in every other field, its price. Verdict is
// the weakest link, never the headline.
type certResult struct {
	Verdict              string   `json:"verdict"`
	Grade                string   `json:"grade,omitempty"`
	UncheckedAssumptions []string `json:"uncheckedAssumptions,omitempty"`
	Summary              string   `json:"summary"`
	UsesFloats           bool     `json:"usesFloats,omitempty"`
	UsesBits             bool     `json:"usesBits,omitempty"`
	ViperScanned         bool     `json:"viperScanned,omitempty"`
	// What lies outside the tested range (testedrange.go), with its place;
	// null in a record written before there was one.
	OutsideRange []string `json:"outsideRange"`
	RawViper     []string `json:"rawViper,omitempty"`
	Proved       []string `json:"proved"`
	Assumed      []string `json:"assumed"`
	NotCovered   []string `json:"notCovered"`
	// Premises nothing checks; PremisesTested, those whose shipped clause
	// an oracle (check-premises.sh) runs on the VM; PremisesLean, those
	// listed in a -lean-manifest JSON (claimed in Lean, not re-checked by
	// gnoprove; still kept on PREMISES and still forces PARTIAL).
	Premises       []string `json:"premises"`
	PremisesTested []string `json:"premisesTested"`
	PremisesLean   []string `json:"premisesLean,omitempty"`
	// Weaker than a premise: assumed to give the same answer for the
	// same argument, and nothing else. A frame read is one of these.
	Reads []string `json:"reads"`
	// Where the proof rests on a dynamic call not calling back. Each
	// entry names the function, the call, and the exported way in.
	Reentrancy []string `json:"reentrancy"`
	// T107c: a /p/ or stdlib call that may write through a possibly foreign
	// pointer, slice or map argument, so the call asserts it is this realm's.
	WritesThrough []string `json:"writesThrough,omitempty"`
	// What bounds the work, per function: a `decreases` measure is a
	// quantity over the inputs that falls each time round, so it is
	// also the number of times round. The honest answer to a gas
	// question, in the function's own terms.
	Measures []string `json:"measures"`
	// A realm invariant and the package state it covers. It holds
	// between transactions because every exported entry point owes
	// it; what it cannot reach is said beside it.
	Invariants []string `json:"invariants"`
	// What a caller owes before each entry: its author's requires clauses
	// beyond permission. Obligations checked at every in-package call, not premises.
	Requires []certRequire `json:"requires"`
	// The owned clauses no author wrote (T110): "F: requires owned(p) (inferred)".
	Inferred []string `json:"inferred,omitempty"`
	// The functions carrying `// @ nopanic` that this run proved to return
	// whenever their requires hold (T287c, N7).
	Nopanic   []string    `json:"nopanic"`
	Callbacks []string    `json:"callbacks"`
	Refused   []string    `json:"refused"`
	Vacuity   certVacuity `json:"vacuity"`
	Model     []string    `json:"model"`
	// Optional, still v2: -recheck ignores it, since a model is one witness
	// among many and another solver run may pick another.
	Counterexamples []certCounterexample `json:"counterexamples,omitempty"`
	// Per listed function, the flagged speclib stubs it rests on (T307b):
	// "F: (*avl.Tree).Get if t != nil". Absent when none does.
	NopanicPremises []string `json:"nopanicPremises,omitempty"`
}

// certRequire is one precondition of an entry, as its author wrote it.
type certRequire struct {
	Func   string `json:"func"`
	Clause string `json:"clause"`
}

// certCounterexample is the where: line -counterexample prints under one
// failing assertion, keyed by file.gno:LINE of the Gno declaration and the
// backend's message without its .vpr position, so -o does not change it.
type certCounterexample struct {
	Assertion string `json:"assertion"`
	Where     string `json:"where"`
}

// certVacuity carries both probes separately: a contradictory loop
// invariant passes the first and fails the second, and collapsing them
// would hide exactly that case.
type certVacuity struct {
	Contracts string   `json:"contracts"`
	Bodies    string   `json:"bodies"`
	Vacuous   []string `json:"vacuous"`
	Unread    []string `json:"unread"`
}

// Verdicts, worst first. The verdict is computed from the lists, never
// asserted: a run that proves eight functions on seven assumed premises is
// PARTIAL, whatever the backend said.
const (
	verdictFailed       = "FAILED"
	verdictVacuous      = "VACUOUS"
	verdictInconclusive = "INCONCLUSIVE"
	verdictNothing      = "NOTHING-PROVED"
	verdictPartial      = "PARTIAL"
	verdictProved       = "PROVED"
)

// modelCaveats is what no run of this translator can establish, so it is
// recorded on every certificate rather than left for a reader to remember.
var modelCaveats = []string{
	"the generated Viper is a model of Gno; if the model is wrong the prover proves the wrong thing",
	"realms, gas and persistence are not modelled at all",
	"a proof is only as good as its specification",
}

// notNilSuffix ends the premise the translator records for a package-level
// `var ErrX = errors.New(...)` (calls.go); oracle/errors_new tests the class.
const notNilSuffix = " is not nil (errors.New never returns it)"

const errorsNewClause = "assume func errors.New(text string) error\nensures result != nil"

func notNilPremise(name string) string { return name + notNilSuffix }

// splitPremises moves to tested each premise whose class an oracle runs.
func splitPremises(premises, checked []string) (untested, tested []string) {
	tested = append([]string{}, checked...)
	untested = []string{}
	byOracle := oracleClausesCached()[errorsNewClause]
	for _, p := range premises {
		// A ghost premise in a body translated twice (init) is one premise.
		if slices.Contains(untested, p) || slices.Contains(tested, p) {
			continue
		}
		if byOracle && strings.HasSuffix(p, notNilSuffix) {
			tested = append(tested, p)
		} else {
			untested = append(untested, p)
		}
	}
	return untested, tested
}

// emitCert runs the backend and both vacuity probes and records all three
// answers. It is deliberately not reachable without running them: a
// certificate written from a translation alone would claim a proof that
// never happened.
func emitCert(engine, input, target, z3dir, pkgPath string, excerpt, safety bool, paths []string, t *translator, vpr string, args []string) *cert {
	scope := "package"
	if excerpt {
		scope = "excerpt"
	}
	if safety {
		scope += " (safety-only)"
	}
	if pkgPath == "" {
		if dp := declaredPkgPath(paths); dp != "" {
			pkgPath = dp
		} else if _, ep := excerptOf(paths); ep != "" {
			pkgPath = ep
		} else {
			pkgPath = "(unnamed source at " + filepath.ToSlash(input) + ")"
		}
	}

	c := newCert(engine, z3dir, pkgPath, scope, paths, args)

	r := &c.Result
	r.Proved = gnoNamesOf(t, t.emitted)
	r.Assumed = gnoNamesOf(t, t.assumed)
	r.NotCovered = gnoNamesOf(t, t.notCovered)
	r.UsesFloats, r.UsesBits = detectCoreDomains(vpr)
	r.ViperScanned = vpr != "" && t != nil
	r.OutsideRange = t.outsideRange(vpr)
	r.Premises, r.PremisesTested = splitPremises(t.premises, t.oracleChecked)
	r.PremisesLean = append([]string{}, t.leanChecked...)
	r.Reads = append([]string{}, t.reads...)
	r.Reentrancy = t.dynamicHavocs(vpr)
	r.WritesThrough = append([]string{}, t.launderWrites...)
	sort.Strings(r.WritesThrough)
	r.RawViper = append([]string{}, t.userRawViper...)
	sort.Strings(r.RawViper)
	r.Measures = measuresOf(vpr)
	r.Invariants = t.invariantReport()
	r.Requires = t.entryRequires(paths, vpr)
	r.Inferred = t.inferredClauses()
	if cov, _ := excerptCoverage(paths, r.Proved); cov != "" {
		c.Package.Coverage = cov
	}
	r.Callbacks = append([]string{}, t.bindings...)
	r.Refused = t.refusals()
	r.Model = append([]string{}, modelCaveats...)
	if excerpt {
		r.Model = append(r.Model,
			"this source is an excerpt of "+pkgPath+", not the package as deployed")
	}
	for _, s := range [][]string{r.Proved, r.Assumed, r.NotCovered, r.Premises, r.PremisesTested, r.PremisesLean, r.Callbacks, r.Refused} {
		sort.Strings(s)
	}

	// A certificate must never replay an unauthenticated disk verdict cache
	// (matching recheckCert's fresh-run guarantee).
	defer func(prevNoCache bool) { noCache = prevNoCache }(noCache)
	noCache = true

	proofRes := backendRun(target, z3dir)
	proof := proofRes.text
	verified := backendVerified(proofRes)
	if !verified {
		for _, l := range failureLines(proof) {
			fmt.Println("the prover says: " + l)
		}
	}
	// runSilicon's blocked rule: a successful verdict or a positioned line
	// is a report; a timeout, crash or unattributed failure is not (N4).
	blocked := !(verified || backendReported(proof)) || exceptionLine(proof) != "" || unattributedFailure(proof, vpr)
	// Mark vacuous nopanic-if conditions before r.Nopanic and the body gate so
	// t.nopanicVacuous is populated before r.Nopanic is computed (LOW-02).
	npifVac, _, npifWhy := npifVacuity(t, target, z3dir, vpr)
	r.Nopanic = t.nopanicNames(failedMethods(proof, vpr), blocked)
	r.NopanicPremises = t.nopanicStubPremises(failedMethods(proof, vpr), blocked)
	if len(r.Nopanic) > 0 && t.nopanicSmokeVerified(target, z3dir, vpr) {
		fmt.Println("NOPANIC: none (encoding proves false)")
		r.Nopanic, r.NopanicPremises = []string{}, nil
	}
	sort.Strings(r.Nopanic)
	if !verified && cxPaths != nil {
		// A second run, so the verdict comes from the same backend
		// arguments -recheck uses.
		c.Result.Counterexamples = counterexamples(backendOutput(target, z3dir, cxArgs...), vpr, cxScopeOf(cxPaths))
	}
	c.Result.Vacuity = runVacuityProbes(t, target, z3dir, vpr)
	// A `nopanic if C` whose C cannot hold is an empty promise: marked as a
	// vacuous contract is, under its listed entry.
	if vac, why := npifVac, npifWhy; why != "" {
		if c.Result.Vacuity.Contracts == "PASS" {
			c.Result.Vacuity.Contracts = "INCONCLUSIVE"
		}
	} else if len(vac) > 0 {
		for _, v := range vac {
			c.Result.Vacuity.Vacuous = append(c.Result.Vacuity.Vacuous, gnoNameOr(t, v)+" if "+t.nopanicCond[v])
		}
		sort.Strings(c.Result.Vacuity.Vacuous)
		c.Result.Vacuity.Contracts = "VACUOUS"
	}
	c.judge(verified)
	return c
}

// judge fills in what the lists of c come to.
func (c *cert) judge(verified bool) {
	vr := verdictRecordFromCert(c, verified)
	c.Result.Verdict, c.Result.Summary = vr.certVerdict()
	c.Result.Grade, c.Result.UncheckedAssumptions = "", nil
	if g, assumptions := vr.grade(); g != gradeNone {
		c.Result.Grade = string(g)
		c.Result.UncheckedAssumptions = assumptions
	}
}

// newCert is a certificate's header: what ran, on what, with which flags.
func newCert(engine, z3dir, pkgPath, scope string, paths, args []string) *cert {
	if !hasDigest(backendImage()) {
		fatal("image %s has no digest; pass -image or -image-carbon <ref@sha256:...>", backendImage())
	}
	rec := certBackend{Image: backendImage(), Z3: z3Label(z3dir), Timeout: siliconLimit().String()}
	return &cert{
		Schema:   certSchema,
		Package:  certPackageFor(pkgPath, scope, paths),
		Prover:   certProver{Name: "gnoprove", Version: proverVersion(), Commit: buildCommit(), Args: claimArgs(args)},
		Backend:  rec,
		Backends: map[string]certBackend{engine: rec},
	}
}

// pathFlags are main.go's flags whose value is a file or directory.
var pathFlags = map[string]bool{
	"z3": true, "speclib": true, "spec": true, "realms": true, "o": true, "cert": true,
	"report": true, "errors": true, "recheck": true, "callargs": true, "replay": true,
	"lean-manifest": true, "report-md": true, "config": true, "emit-spec": true,
	"gno": true, "lean-dir": true, "emit-lean-manifest": true,
}

func splitSpecList(val string) []string {
	var out []string
	for _, p := range strings.Split(val, ",") {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func specArgDigest(val string) string {
	ps := splitSpecList(val)
	if len(ps) == 1 {
		return localDigest(ps[0])
	}
	h := sha256.New()
	for _, p := range ps {
		fmt.Fprintf(h, "%s\n", localDigest(p))
	}
	return "<local>@sha256:" + hex.EncodeToString(h.Sum(nil))
}

// certBoolFlag reports whether a boolean CLI flag (e.g. -check-overflow,
// -check-overflow=true, --strict-ai) was enabled in args, using last-occurrence
// precedence matching Go's flag package.
func certBoolFlag(args []string, target string) bool {
	res := false
	for _, a := range args {
		if !strings.HasPrefix(a, "-") {
			continue
		}
		name, val, eq := strings.Cut(strings.TrimLeft(a, "-"), "=")
		if name != target {
			continue
		}
		if !eq {
			res = true
			continue
		}
		v := strings.ToLower(strings.TrimSpace(val))
		res = v == "true" || v == "1" || v == "t" || v == "yes"
	}
	return res
}

// certConflictingBoolFlag reports whether a boolean flag appears more than once
// in args with contradictory values (e.g. `-strict-ai=false` and `-strict-ai=true`).
func certConflictingBoolFlag(args []string, target string) bool {
	seen, prev := false, false
	for _, a := range args {
		if !strings.HasPrefix(a, "-") {
			continue
		}
		name, val, eq := strings.Cut(strings.TrimLeft(a, "-"), "=")
		if name != target {
			continue
		}
		cur := true
		if eq {
			v := strings.ToLower(strings.TrimSpace(val))
			cur = v == "true" || v == "1" || v == "t" || v == "yes"
		}
		if seen && cur != prev {
			return true
		}
		seen, prev = true, cur
	}
	return false
}

func certArgValue(args []string, target string) (string, bool) {
	found := false
	out := ""
	for i := 0; i < len(args); i++ {
		a := args[i]
		if !strings.HasPrefix(a, "-") {
			continue
		}
		name, val, eq := strings.Cut(strings.TrimLeft(a, "-"), "=")
		if name != target {
			continue
		}
		if eq {
			out, found = val, true
			continue
		}
		if i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
			out, found = args[i+1], true
			continue
		}
		out, found = "true", true
	}
	return out, found
}

// claimArgs drops -z3 (backend.z3 names the solver) and replaces every other
// absolute path-flag value by a content digest: a published certificate keeps
// what the run read (a -speclib overrides shipped specs) but no local path.
func claimArgs(args []string) []string {
	out := []string{}
	for i := 0; i < len(args); i++ {
		a := args[i]
		name, val, eq := strings.Cut(strings.TrimLeft(a, "-"), "=")
		if !strings.HasPrefix(a, "-") || !pathFlags[name] {
			out = append(out, a)
			continue
		}
		kept := []string{a}
		if !eq && i+1 < len(args) {
			i++ // the value is the next argument
			val = args[i]
			kept = append(kept, val)
		}
		switch {
		case name == "z3":
		case name == "spec":
			hasAbs := false
			for _, p := range splitSpecList(val) {
				if filepath.IsAbs(p) {
					hasAbs = true
					break
				}
			}
			if hasAbs {
				out = append(out, "-spec="+specArgDigest(val))
			} else {
				out = append(out, kept...)
			}
		case filepath.IsAbs(val):
			out = append(out, "-"+name+"="+localDigest(val))
		default:
			out = append(out, kept...)
		}
	}
	return out
}

// localDigest names a local file or directory by content: sha256 over each
// readable regular file's slash path below p, size and bytes, in name order.
// Links are followed and anything unreadable skipped, as the speclib loader does.
func localDigest(p string) string {
	h := sha256.New()
	open := map[string]bool{} // directories being walked, by real path
	var walk func(f, rel string)
	walk = func(f, rel string) {
		fi, err := os.Stat(f)
		if err != nil {
			return
		}
		if fi.Mode().IsRegular() {
			if b, err := os.ReadFile(f); err == nil {
				fmt.Fprintf(h, "%s\n%d\n", rel, len(b))
				h.Write(b)
			}
			return
		}
		real, err := filepath.EvalSymlinks(f)
		if !fi.IsDir() || err != nil || open[real] {
			return
		}
		open[real] = true
		defer delete(open, real)
		ents, _ := os.ReadDir(f)
		for _, e := range ents {
			walk(filepath.Join(f, e.Name()), strings.TrimPrefix(rel+"/"+e.Name(), "/"))
		}
	}
	walk(p, "")
	return "<local>@sha256:" + hex.EncodeToString(h.Sum(nil))
}

// counterexamples pairs each backend error with its where: line.
func counterexamples(text, vpr string, sc *cxScope) []certCounterexample {
	var out []certCounterexample
	lines := strings.Split(text, "\n")
	ranges := methodRanges(vpr)
	for i, line := range lines {
		if !strings.Contains(line, ".vpr@") || isViperWarningLine(line) {
			continue
		}
		if w := sc.whereFor(line, lines[i+1:], ranges); w != "" {
			out = append(out, certCounterexample{sc.assertionKey(line, ranges), strings.TrimPrefix(w, "  where: ")})
		}
	}
	return out
}

// runVacuityProbes asks both questions and records each answer on its own.
// An INCONCLUSIVE probe is a gap, not a pass: reading silence as a result
// is the mistake the vacuity check exists to catch.
func runVacuityProbes(t *translator, target, z3dir, vpr string) certVacuity {
	v := certVacuity{Vacuous: []string{}, Unread: []string{}}

	probeText, probes := vacuityProbeWithFacts(vpr, t.pureEmitted(), t.vacTypeFacts())
	probePath := strings.TrimSuffix(target, ".vpr") + ".vac.vpr"
	if err := writeVpr(probePath, []byte(probeText)); err != nil {
		return certVacuity{Contracts: "INCONCLUSIVE", Bodies: "INCONCLUSIVE"}
	}
	vacuous, unread, why := vacuityVerdict(backendOutput(probePath, z3dir), probes, nil)
	v.Contracts = probeStatus(vacuous, unread, why)
	v.Vacuous = append(v.Vacuous, vacuous...)
	v.Unread = append(v.Unread, unread...)

	bodyPath := strings.TrimSuffix(target, ".vpr") + ".body.vpr"
	br := bodyVacuity(vpr, func(text string) string {
		if err := writeVpr(bodyPath, []byte(text)); err != nil {
			return ""
		}
		return backendOutput(bodyPath, z3dir)
	})
	if br.why != "" {
		v.Bodies = "INCONCLUSIVE"
		return v
	}
	bVac := br.vacuous
	bUnread := append([]string{}, br.unread...)
	for _, name := range br.always {
		if !t.nopanic[name] || t.nopanicVacuous[name] {
			bUnread = append(bUnread, name)
		}
	}
	v.Bodies = probeStatus(bVac, bUnread, "")
	v.Vacuous = append(v.Vacuous, bVac...)
	v.Unread = append(v.Unread, bUnread...)
	sort.Strings(v.Vacuous)
	sort.Strings(v.Unread)
	return v
}

func probeStatus(vacuous, unread []string, why string) string {
	switch {
	case why != "":
		return "INCONCLUSIVE"
	case len(vacuous) > 0:
		return "VACUOUS"
	case len(unread) > 0:
		return "NOT-CHECKED"
	}
	return "PASS"
}

// verdictOf computes a certificate's verdict and summary from the single
// canonical verdictRecord (verdict.go).
func verdictOf(c *cert, verified bool) (string, string) {
	return verdictRecordFromCert(c, verified).certVerdict()
}

// recheckPkgPath holds an explicit `-pkgpath` passed to `-recheck` when
// verifying an excerpt whose source has no PKGPATH, gnomod.toml, or verbatim
// pairing.
var recheckPkgPath string

// validateCertProverArgs checks that every flag in prover.args is a known flag
// that `-cert` can legitimately record (rejecting partial-filtering or unknown
// flags like `-func=FakeOnly` or `-gate`, empty/whitespace-padded tokens,
// flag-shaped values like `-timeout -func=...`, invalid flag values, and
// conflicting duplicates).
func validateCertProverArgs(args []string) error {
	allowedBool := map[string]bool{
		"verify": true, "vacuity": true, "strict-ai": true, "audit": true,
		"excerpt": true, "safety": true, "check-overflow": true, "auto-fold": true,
		"auto-frame": true, "partial": true, "no-cache": true, "no-stamps": true,
		"incremental": true, "isolate-methods": true, "warm": true, "local": true,
		"profile": true, "sarif": true, "repro": true, "repro-run": true,
		"typestats": true, "v": true, "quiet": true, "explain": true,
		"measures": true, "premises": true, "print-vpr": true,
	}
	allowedVal := map[string]bool{
		"backend": true, "image": true, "image-carbon": true,
		"spec": true, "speclib": true, "timeout": true,
		"lean-manifest": true, "emit-lean-manifest": true, "lean-dir": true,
		"emit-spec": true, "report-md": true,
	}
	seenVal := map[string]string{}
	for i := 0; i < len(args); i++ {
		raw := args[i]
		if raw == "" || raw != strings.TrimSpace(raw) || strings.ContainsAny(raw, "\x00\n\r\t") {
			return fmt.Errorf("ARGS DIFFER: empty or whitespace-padded token %q in prover.args", raw)
		}
		if !strings.HasPrefix(raw, "-") || raw == "-" || raw == "--" || strings.HasPrefix(raw, "---") {
			return fmt.Errorf("ARGS DIFFER: unexpected non-flag token %q in prover.args", raw)
		}
		flagPart, eqVal, hasEq := strings.Cut(raw, "=")
		name := strings.TrimLeft(flagPart, "-")
		if name == "" {
			return fmt.Errorf("ARGS DIFFER: malformed flag token %q in prover.args", raw)
		}
		if allowedBool[name] {
			isFalse := false
			if hasEq {
				switch strings.ToLower(eqVal) {
				case "true", "1", "t":
				case "false", "0", "f":
					isFalse = true
				default:
					return fmt.Errorf("ARGS DIFFER: invalid boolean value %q for -%s in prover.args", eqVal, name)
				}
			}
			// A certificate run always runs both verification and vacuity;
			// `-verify=false` / `-vacuity=false` cannot legitimately appear.
			if isFalse && (name == "verify" || name == "vacuity" || name == "strict-ai" || name == "audit") {
				return fmt.Errorf("ARGS DIFFER: disallowed false boolean %q in prover.args", raw)
			}
			if certConflictingBoolFlag(args, name) {
				return fmt.Errorf("ARGS DIFFER: certificate records conflicting duplicate -%s flags in prover.args", name)
			}
			continue
		}
		if allowedVal[name] {
			val := eqVal
			if !hasEq {
				if i+1 >= len(args) {
					return fmt.Errorf("ARGS DIFFER: flag %q in prover.args missing value", raw)
				}
				i++
				val = args[i]
			}
			if val == "" || val != strings.TrimSpace(val) || strings.ContainsAny(val, "\x00\n\r\t") {
				return fmt.Errorf("ARGS DIFFER: invalid empty or whitespace-padded value %q for -%s in prover.args", val, name)
			}
			if strings.HasPrefix(val, "-") {
				return fmt.Errorf("ARGS DIFFER: flag-shaped value %q for -%s in prover.args", val, name)
			}
			switch name {
			case "backend":
				if val != "silicon" && val != "carbon" {
					return fmt.Errorf("ARGS DIFFER: unsupported -backend value %q in prover.args", val)
				}
			case "timeout":
				d, err := time.ParseDuration(val)
				if err != nil || d <= 0 {
					return fmt.Errorf("ARGS DIFFER: invalid -timeout value %q in prover.args", val)
				}
			case "image", "image-carbon":
				if !hasDigest(val) {
					return fmt.Errorf("ARGS DIFFER: floating image %q for -%s in prover.args", val, name)
				}
			}
			if prev, dup := seenVal[name]; dup && prev != val {
				return fmt.Errorf("ARGS DIFFER: certificate records conflicting duplicate -%s flags in prover.args", name)
			}
			seenVal[name] = val
			continue
		}
		return fmt.Errorf("ARGS DIFFER: disallowed or unreplayable flag %q in prover.args", raw)
	}
	return nil
}

// canonicalV1Summary returns the legacy v1 summary format corresponding to got
// (combining untested and oracle-tested premises into a single count, matching
// gnoprove/cert/v1 records like testdata/cert/v1.json).
func canonicalV1Summary(got *cert) string {
	v := verdictRecordFromCert(got, got.Result.Verdict != verdictFailed)
	tail := fmt.Sprintf("; vacuity %s/%s", v.ContractsProbe, v.BodiesProbe)
	if v.Excerpt && !v.SafetyOnly {
		tail += "; an excerpt of " + v.PkgPath + ", not the package"
	}
	count := fmt.Sprintf("%d of %d functions proved", v.FunctionsChecked, v.FunctionsSeen)
	switch {
	case v.Backend == backendStatusFailed || v.Backend == backendStatusError || v.Backend == backendStatusRefused || v.Backend == backendStatusStrictAI || v.Backend == backendStatusSelfCheck:
		return "the backend did not verify this file" + tail
	case v.Backend == backendStatusNothing || v.FunctionsChecked == 0:
		return "no function translated, so nothing is covered" + tail
	case v.probesVacuous():
		return count + ", but " + strings.Join(v.VacuousNames, ", ") +
			" cannot be satisfied, so nothing proved under them means anything" + tail
	case !v.ProbesRun || !v.probesPassed():
		return count + ", vacuity could not be read" + tail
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
	if n := v.AssumedCount; n > 0 {
		costs = append(costs, fmt.Sprintf("%d contracts assumed, not checked", n))
	}
	if n := len(v.Premises) + len(v.PremisesTested); n > 0 {
		costs = append(costs, fmt.Sprintf("%d %s assumed", n, plural(n, "premise")))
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
	if len(costs) == 0 {
		return count + ", nothing assumed" + tail
	}
	return count + " on " + strings.Join(costs, ", ") + tail
}

// certArgsHasExperimental reports whether prover.args records any flag
// classified "experimental" in flagStability with a non-false/non-empty value.
func certArgsHasExperimental(args []string) bool {
	for i := 0; i < len(args); i++ {
		raw := strings.TrimSpace(args[i])
		if !strings.HasPrefix(raw, "-") {
			continue
		}
		flagPart, val, hasEq := strings.Cut(raw, "=")
		name := strings.TrimLeft(flagPart, "-")
		if flagStability[name] != "experimental" {
			continue
		}
		if !hasEq {
			// Bare boolean experimental flag `-no-stamps` or `-val <next>`.
			if i+1 < len(args) && !strings.HasPrefix(strings.TrimSpace(args[i+1]), "-") {
				v := strings.TrimSpace(args[i+1])
				i++
				if v != "" && v != "false" && v != "0" {
					return true
				}
				continue
			}
			return true
		}
		v := strings.ToLower(strings.TrimSpace(val))
		if v != "" && v != "false" && v != "0" {
			return true
		}
	}
	return false
}

// certSourcesMatch verifies that want.Package.Source matches got.Package.Source
// (allowing relative-vs-absolute paths to the same source file while rejecting
// forged basenames or unrelated paths like `/fake/audited/realm.gno`).
func certSourcesMatch(wantSrc, gotSrc []string) bool {
	if len(wantSrc) == 0 {
		return true
	}
	if len(wantSrc) != len(gotSrc) {
		return false
	}
	for i := range wantSrc {
		w := filepath.ToSlash(filepath.Clean(wantSrc[i]))
		g := filepath.ToSlash(filepath.Clean(gotSrc[i]))
		if w == g {
			continue
		}
		if filepath.Base(w) != filepath.Base(g) {
			return false
		}
		aw, errW := filepath.Abs(wantSrc[i])
		ag, errG := filepath.Abs(gotSrc[i])
		if errW == nil && errG == nil {
			awSlash := filepath.ToSlash(aw)
			agSlash := filepath.ToSlash(ag)
			if awSlash == agSlash {
				continue
			}
			if !filepath.IsAbs(wantSrc[i]) && strings.HasSuffix(agSlash, "/"+strings.TrimPrefix(w, "./")) {
				continue
			}
			if !filepath.IsAbs(gotSrc[i]) && strings.HasSuffix(awSlash, "/"+strings.TrimPrefix(g, "./")) {
				continue
			}
		}
		return false
	}
	return true
}

// recheckCert re-runs a certificate over source and reports every way the
// answer differs. This is the whole trust model: the registry stores a
// claim, and anyone with Docker can falsify it.
func recheckCert(certPath, input, z3dir string, partial, anyImage bool) int {
	data, err := os.ReadFile(certPath)
	check(err)
	var want cert
	check(json.Unmarshal(data, &want))
	skip, reason, err := schemaRows(want.Schema)
	if err != nil {
		fatal("%v", err)
	}
	if len(skip) > 0 {
		fmt.Printf("schema %s: not compared: %s (%s)\n",
			strings.TrimPrefix(want.Schema, "gnoprove/cert/"), strings.Join(skip, ", "), reason)
	}

	// -recheck independently falsifies a certificate; it must never replay
	// unauthenticated verdicts from $GNOPROVE_CACHE.
	defer func(prevNoCache bool) { noCache = prevNoCache }(noCache)
	noCache = true

	// Honour -spec, -speclib, and semantic/experimental verification flags
	// recorded in the certificate; reject missing, mismatched, or disallowed flags.
	defer func(prevSpec, prevLib string, prevOverflow, prevFold, prevFrame, prevNoStamps, prevExp bool) {
		sidecarSpecFlag = prevSpec
		userSpeclib = prevLib
		checkOverflow = prevOverflow
		autoFold = prevFold
		autoFrame = prevFrame
		noStamps = prevNoStamps
		recheckExperimental = prevExp
	}(sidecarSpecFlag, userSpeclib, checkOverflow, autoFold, autoFrame, noStamps, recheckExperimental)

	if err := validateCertProverArgs(want.Prover.Args); err != nil {
		fmt.Println(err)
		return 1
	}

	wantSpec, hasWantSpec := certArgValue(want.Prover.Args, "spec")
	gotSpec := strings.TrimSpace(sidecarSpecFlag)
	if hasWantSpec {
		if gotSpec == "" {
			if strings.HasPrefix(wantSpec, "<local>@sha256:") {
				fmt.Printf("SPEC DIFFERS: certificate was produced with -spec=%s; pass -spec <file> to recheck\n", wantSpec)
				return 1
			}
			for _, p := range splitSpecList(wantSpec) {
				if _, err := os.Stat(p); err != nil {
					fmt.Printf("SPEC DIFFERS: certificate records -spec=%s (%v)\n", wantSpec, err)
					return 1
				}
			}
			sidecarSpecFlag = wantSpec
		} else if strings.HasPrefix(wantSpec, "<local>@sha256:") {
			if gotDig := specArgDigest(gotSpec); gotDig != wantSpec {
				fmt.Printf("SPEC DIFFERS: certificate records -spec=%s, got %s\n", wantSpec, gotDig)
				return 1
			}
		} else if wantSpec != gotSpec && specArgDigest(gotSpec) != specArgDigest(wantSpec) {
			fmt.Printf("SPEC DIFFERS: certificate records -spec=%s, got -spec=%s\n", wantSpec, gotSpec)
			return 1
		}
	} else if gotSpec != "" {
		fmt.Printf("SPEC DIFFERS: certificate was produced without -spec, but -spec=%s was given\n", gotSpec)
		return 1
	}

	wantLib, hasWantLib := certArgValue(want.Prover.Args, "speclib")
	gotLib := strings.TrimSpace(userSpeclib)
	if hasWantLib {
		if gotLib == "" {
			if strings.HasPrefix(wantLib, "<local>@sha256:") {
				fmt.Printf("SPECLIB DIFFERS: certificate was produced with -speclib=%s; pass -speclib <dir> to recheck\n", wantLib)
				return 1
			}
			if _, err := os.Stat(wantLib); err != nil {
				fmt.Printf("SPECLIB DIFFERS: certificate records -speclib=%s (%v)\n", wantLib, err)
				return 1
			}
			userSpeclib = wantLib
		} else if strings.HasPrefix(wantLib, "<local>@sha256:") {
			if gotDig := localDigest(gotLib); gotDig != wantLib {
				fmt.Printf("SPECLIB DIFFERS: certificate records -speclib=%s, got %s\n", wantLib, gotDig)
				return 1
			}
		} else if want.Package.SpeclibHash == "" && wantLib != gotLib && localDigest(gotLib) != localDigest(wantLib) {
			fmt.Printf("SPECLIB DIFFERS: certificate records -speclib=%s, got -speclib=%s\n", wantLib, gotLib)
			return 1
		}
	} else if gotLib != "" {
		fmt.Printf("SPECLIB DIFFERS: certificate was produced without -speclib, but -speclib=%s was given\n", gotLib)
		return 1
	}
	if want.Schema == certSchema && hasWantLib && !strings.HasPrefix(wantLib, "<local>@sha256:") && want.Package.SpeclibHash == "" {
		fmt.Printf("SPECLIB DIFFERS: v2 certificate records -speclib=%s without speclibHash\n", wantLib)
		return 1
	}
	if want.Package.SpeclibHash != "" {
		curLib := strings.TrimSpace(userSpeclib)
		if curLib == "" {
			fmt.Printf("SPECLIB DIFFERS: certificate records speclibHash=%s; pass -speclib <dir> to recheck\n", want.Package.SpeclibHash)
			return 1
		}
		if gotDig := localDigest(curLib); gotDig != want.Package.SpeclibHash {
			fmt.Printf("SPECLIB DIFFERS: certificate records speclibHash=%s, got %s\n", want.Package.SpeclibHash, gotDig)
			return 1
		}
	}
	if certBoolFlag(want.Prover.Args, "check-overflow") {
		checkOverflow = true
	}
	if certBoolFlag(want.Prover.Args, "auto-fold") || certBoolFlag(want.Prover.Args, "audit") {
		autoFold = true
	}
	if certBoolFlag(want.Prover.Args, "auto-frame") {
		autoFrame = true
	}
	if certBoolFlag(want.Prover.Args, "no-stamps") {
		noStamps = true
	}
	if certBoolFlag(want.Prover.Args, "partial") {
		partial = true
	}
	if certArgsHasExperimental(want.Prover.Args) {
		recheckExperimental = true
	}
	if err := validCertProverMeta(want.Prover, want.Schema); err != nil {
		fmt.Printf("PROVER DIFFERS: %v\n", err)
		return 1
	}
	wantStrictAI := certBoolFlag(want.Prover.Args, "strict-ai") || certBoolFlag(want.Prover.Args, "audit")
	if wantStrictAI {
		if certBoolFlag(want.Prover.Args, "safety") || certBoolFlag(want.Prover.Args, "partial") {
			fmt.Println("PROVER DIFFERS: certificate claims -strict-ai/-audit alongside -safety or -partial")
			return 1
		}
		if _, hasFunc := certArgValue(want.Prover.Args, "func"); hasFunc {
			fmt.Println("PROVER DIFFERS: certificate claims -strict-ai/-audit alongside -func")
			return 1
		}
	}
	if want.Schema != certSchema && wantStrictAI {
		fmt.Printf("SCHEMA DIFFERS: %s predates -strict-ai/-audit and cannot claim strict-ai\n", want.Schema)
		return 1
	}
	if want.Schema != certSchema && (want.Backends != nil || want.Package.Coverage != "" || want.Package.SpeclibHash != "" ||
		want.Result.PremisesTested != nil || want.Result.NopanicPremises != nil || want.Result.PremisesLean != nil ||
		want.Result.UsesFloats || want.Result.UsesBits ||
		len(want.Result.WritesThrough) > 0 || len(want.Result.RawViper) > 0) {
		fmt.Printf("SCHEMA DIFFERS: %s certificate carries v2-only fields (possible v2->v1 downgrade tampering)\n", want.Schema)
		return 1
	}

	paths, err := inputFiles(input)
	check(err)
	hashPaths := append([]string{}, paths...)
	hashPaths = append(hashPaths, splitSpecList(sidecarSpecFlag)...)
	if got := hashFiles(hashPaths); got != want.Package.SrcHash {
		fmt.Printf("SOURCE DIFFERS: certificate is for %s, %s hashes to %s\n",
			want.Package.SrcHash, input, got)
		return 1
	}
	// The record that governs this run: the engine's own entry when the
	// certificate has one, else its single Backend (always Silicon in v2).
	rec := certBackendFor(want, backend)
	if rec.Image == "" {
		rec = want.Backend
	}
	carbonCrossCheck := backend == "carbon" && certBackendFor(want, "carbon").Image == ""
	if wantBackendArg, hasBackendArg := certArgValue(want.Prover.Args, "backend"); hasBackendArg {
		if wantBackendArg != backend && !(carbonCrossCheck && wantBackendArg == "silicon") {
			fmt.Printf("BACKENDS DIFFER: certificate prover.args records -backend=%s, this %s recheck did not use it\n", wantBackendArg, backend)
			return 1
		}
	}
	if wantTimeoutArg, hasTimeoutArg := certArgValue(want.Prover.Args, "timeout"); hasTimeoutArg && !anyImage && !carbonCrossCheck {
		if d, err := time.ParseDuration(wantTimeoutArg); err != nil || d.String() != siliconLimit().String() {
			fmt.Printf("TIMEOUT DIFFERS: certificate prover.args records -timeout=%s, this run uses %s\n", wantTimeoutArg, siliconLimit())
			return 1
		}
	}
	if wantImgArg, hasImgArg := certArgValue(want.Prover.Args, "image"); hasImgArg {
		siliconRec := certBackendFor(want, "silicon")
		if siliconRec.Image == "" {
			siliconRec = want.Backend
		}
		if siliconRec.Image != "" && wantImgArg != siliconRec.Image {
			fmt.Printf("IMAGE DIFFERS: certificate prover.args records -image=%s, disagreeing with backend.image %s\n", wantImgArg, siliconRec.Image)
			return 1
		}
		if backend == "silicon" && !anyImage && !carbonCrossCheck && wantImgArg != backendImage() {
			fmt.Printf("IMAGE DIFFERS: certificate prover.args records -image=%s, this run uses %s\n", wantImgArg, backendImage())
			return 1
		}
	}
	if wantCImgArg, hasCImgArg := certArgValue(want.Prover.Args, "image-carbon"); hasCImgArg {
		carbonRec := certBackendFor(want, "carbon")
		if carbonRec.Image != "" && wantCImgArg != carbonRec.Image {
			fmt.Printf("IMAGE DIFFERS: certificate prover.args records -image-carbon=%s, disagreeing with backends.carbon.image %s\n", wantCImgArg, carbonRec.Image)
			return 1
		}
		if backend == "carbon" && !anyImage && wantCImgArg != backendImage() {
			fmt.Printf("IMAGE DIFFERS: certificate prover.args records -image-carbon=%s, this run uses %s\n", wantCImgArg, backendImage())
			return 1
		}
	}
	if want.Schema == certSchema && want.Backends != nil {
		for bk := range want.Backends {
			if bk != "silicon" && bk != "carbon" {
				fmt.Printf("BACKENDS DIFFER: certificate claims unknown backend %q\n", bk)
				return 1
			}
			if bk != backend && !(carbonCrossCheck && bk == "silicon") {
				fmt.Printf("BACKENDS DIFFER: certificate claims backend %q which this %s recheck did not verify\n", bk, backend)
				return 1
			}
		}
		if eb, ok := want.Backends[backend]; ok {
			if want.Backend.Image != eb.Image {
				fmt.Printf("IMAGE DIFFERS: certificate backend.image (%q) disagrees with backends.%s.image (%q)\n",
					want.Backend.Image, backend, eb.Image)
				return 1
			}
			if want.Backend.Z3 != eb.Z3 {
				fmt.Printf("Z3 DIFFERS: certificate backend.z3 (%q) disagrees with backends.%s.z3 (%q)\n",
					want.Backend.Z3, backend, eb.Z3)
				return 1
			}
			if want.Backend.Timeout != eb.Timeout {
				fmt.Printf("TIMEOUT DIFFERS: certificate backend.timeout (%q) disagrees with backends.%s.timeout (%q)\n",
					want.Backend.Timeout, backend, eb.Timeout)
				return 1
			}
		}
	}
	if carbonCrossCheck {
		// Carbon is the second checker: running it against a Silicon record
		// before any Carbon entry exists is a cross-check, not an image move.
		rec = certBackend{}
	}
	if !carbonCrossCheck {
		if rec.Image == "" {
			if !anyImage {
				fmt.Println("IMAGE DIFFERS: certificate records no backend image; pass -recheck-any-image to compare anyway")
				return 1
			}
		} else if err := recheckImage(rec.Image, backendImage(), anyImage); err != nil {
			fmt.Println(err)
			return 1
		}
	}

	wantSafety := certBoolFlag(want.Prover.Args, "safety") || (want.Schema != certSchema && strings.Contains(want.Package.Scope, "safety-only"))
	wantExcerpt := certBoolFlag(want.Prover.Args, "excerpt") || (want.Schema != certSchema && strings.HasPrefix(want.Package.Scope, "excerpt"))
	vpr, t, err := translatePackage(paths, wantSafety)
	check(err)
	if faults := selfCheckWithTranslator(vpr, t); len(faults) > 0 {
		for _, f := range faults {
			fmt.Println("SELF-CHECK FAILED:", f)
		}
		return 1
	}
	if wantStrictAI {
		if viols := checkStrictAI(paths, t, partial); len(viols) > 0 {
			for _, v := range viols {
				fmt.Println("STRICT-AI FAILED:", v.String())
			}
			return 1
		}
	}
	if len(t.errs) > 0 && !partial {
		fmt.Printf("TRANSLATION FAILED: %s\n", strings.Join(t.refusals(), "; "))
		return 1
	}
	// A re-check writes its Viper to a temporary directory: it must not
	// overwrite the golden files it is checking against.
	dir, err := os.MkdirTemp("", "gnoprove-recheck")
	check(err)
	defer os.RemoveAll(dir)
	target := filepath.Join(dir, "recheck.vpr")
	check(os.WriteFile(target, []byte(vpr), 0o644))
	prevCxPaths := cxPaths
	if len(want.Result.Counterexamples) > 0 {
		cxPaths = paths
	}
	got := emitCert(backend, input, target, z3dir, want.Package.Path,
		wantExcerpt, wantSafety, paths, t, vpr, want.Prover.Args)
	cxPaths = prevCxPaths

	if out := got.Result.OutsideRange; want.Result.OutsideRange == nil && len(out) > 0 {
		fmt.Printf("OUTSIDE THE TESTED RANGE (the certificate does not say so): %s\n", strings.Join(out, ", "))
		if want.Result.Verdict != verdictProved {
			got.Result.OutsideRange = nil
			got.judge(got.Result.Verdict != verdictFailed)
		}
	}
	diffs := compareResults(want.Result, got.Result, skip)
	if !anyImage && !carbonCrossCheck && rec.Z3 != got.Backend.Z3 {
		diffs = append(diffs, fmt.Sprintf("backend.z3: %q -> %q", rec.Z3, got.Backend.Z3))
	}
	if !anyImage && !carbonCrossCheck && (rec.Timeout == "" || rec.Timeout != got.Backend.Timeout) {
		diffs = append(diffs, fmt.Sprintf("backend.timeout: %q -> %q", rec.Timeout, got.Backend.Timeout))
	}
	if want.Package.Scope != got.Package.Scope {
		diffs = append(diffs, fmt.Sprintf("package.scope: %q -> %q", want.Package.Scope, got.Package.Scope))
	}
	if len(want.Package.Source) == 0 || !certSourcesMatch(want.Package.Source, got.Package.Source) {
		diffs = append(diffs, fmt.Sprintf("package.source: %v -> %v", want.Package.Source, got.Package.Source))
	}
	srcPkg := declaredPkgPath(paths)
	if srcPkg == "" {
		_, srcPkg = excerptOf(paths)
	}
	if srcPkg != "" && want.Package.Path != srcPkg {
		diffs = append(diffs, fmt.Sprintf("package.path: %q -> %q", want.Package.Path, srcPkg))
	} else if srcPkg == "" {
		if inner, ok := strings.CutPrefix(want.Package.Path, "(unnamed source at "); ok && strings.HasSuffix(inner, ")") {
			inner = strings.TrimSuffix(inner, ")")
			if inner == "" || !certSourcesMatch([]string{inner}, []string{input}) {
				diffs = append(diffs, fmt.Sprintf("package.path: %q does not match source %q", want.Package.Path, filepath.ToSlash(input)))
			}
		} else if !wantExcerpt || recheckPkgPath == "" || recheckPkgPath != want.Package.Path {
			diffs = append(diffs, fmt.Sprintf("package.path: %q claimed with no PKGPATH, gnomod.toml, or verbatim-excerpt pairing", want.Package.Path))
		}
	}
	// Enforce v2 completeness and prevent field-deletion / v1-downgrade tampering.
	if want.Schema == certSchema {
		if want.Result.Requires == nil && len(got.Result.Requires) > 0 {
			diffs = append(diffs, fmt.Sprintf("requires: <omitted> -> %v", got.Result.Requires))
		}
		if want.Result.NopanicPremises == nil && len(got.Result.NopanicPremises) > 0 {
			diffs = append(diffs, fmt.Sprintf("nopanicPremises: <omitted> -> %v", got.Result.NopanicPremises))
		}
		if want.Result.Inferred == nil && len(got.Result.Inferred) > 0 {
			diffs = append(diffs, fmt.Sprintf("inferred: <omitted> -> %v", got.Result.Inferred))
		}
		if !reflect.DeepEqual(orEmpty(want.Result.PremisesLean), orEmpty(got.Result.PremisesLean)) {
			diffs = append(diffs, fmt.Sprintf("premisesLean: %v -> %v", want.Result.PremisesLean, got.Result.PremisesLean))
		}
		if want.Result.Summary != got.Result.Summary {
			diffs = append(diffs, fmt.Sprintf("summary: %q -> %q", want.Result.Summary, got.Result.Summary))
		}
		if !reflect.DeepEqual(want.Package.Files, got.Package.Files) {
			diffs = append(diffs, fmt.Sprintf("package.files: %v -> %v", want.Package.Files, got.Package.Files))
		}
		if want.Package.Coverage != got.Package.Coverage {
			diffs = append(diffs, fmt.Sprintf("package.coverage: %q -> %q", want.Package.Coverage, got.Package.Coverage))
		}
		if !reflect.DeepEqual(orEmpty(want.Result.Model), orEmpty(got.Result.Model)) {
			diffs = append(diffs, fmt.Sprintf("model: %v -> %v", want.Result.Model, got.Result.Model))
		}
	} else {
		// Legacy v1 compatibility without permitting forgery of files, model
		// caveats, premises (untested or oracle-tested), inferred/nopanic
		// premises, measures, or summaries (K-01).
		if !reflect.DeepEqual(want.Package.Files, got.Package.Files) {
			diffs = append(diffs, fmt.Sprintf("package.files (v1): %v -> %v", want.Package.Files, got.Package.Files))
		}
		for _, mc := range got.Result.Model {
			if !slices.Contains(want.Result.Model, mc) {
				diffs = append(diffs, fmt.Sprintf("model (v1 missing caveat): %q", mc))
			}
		}
		const legacyV1InterfaceCaveat = "a call through an interface is assumed not to call back into this package"
		for _, mc := range want.Result.Model {
			if !slices.Contains(got.Result.Model, mc) && mc != legacyV1InterfaceCaveat {
				diffs = append(diffs, fmt.Sprintf("model (v1 unexpected claim): %q", mc))
			}
		}
		for _, p := range got.Result.Premises {
			if !slices.Contains(want.Result.Premises, p) {
				diffs = append(diffs, fmt.Sprintf("premises (v1 missing unchecked premise): %q", p))
			}
		}
		for _, p := range got.Result.PremisesTested {
			if !slices.Contains(want.Result.Premises, p) {
				diffs = append(diffs, fmt.Sprintf("premises (v1 missing tested premise): %q", p))
			}
		}
		for _, p := range want.Result.Premises {
			if !slices.Contains(got.Result.Premises, p) && !slices.Contains(got.Result.PremisesTested, p) {
				diffs = append(diffs, fmt.Sprintf("premises (v1 unexpected claim): %q", p))
			}
		}
		if want.Result.Requires == nil && len(got.Result.Requires) > 0 {
			diffs = append(diffs, fmt.Sprintf("requires (v1 omitted): %v", got.Result.Requires))
		}
		if want.Result.Inferred == nil && len(got.Result.Inferred) > 0 {
			diffs = append(diffs, fmt.Sprintf("inferred (v1 omitted): %v", got.Result.Inferred))
		}
		if len(got.Result.NopanicPremises) > 0 {
			diffs = append(diffs, fmt.Sprintf("nopanicPremises (v1 cannot represent): %v", got.Result.NopanicPremises))
		}
		v1Summary := canonicalV1Summary(got)
		if want.Result.Summary != got.Result.Summary && want.Result.Summary != v1Summary {
			diffs = append(diffs, fmt.Sprintf("summary (v1): %q -> %q", want.Result.Summary, v1Summary))
		}
		gotMeasureRHS := map[string]string{}
		unprovedTermFns := map[string]bool{}
		for _, m := range got.Result.Measures {
			if fn, rhs, ok := strings.Cut(m, ":"); ok {
				fn = strings.TrimSpace(fn)
				gotMeasureRHS[fn] = strings.TrimSpace(rhs)
				if strings.Contains(m, "NO TERMINATION PROOF") {
					unprovedTermFns[fn] = true
				}
			}
		}
		seenUnproved := map[string]bool{}
		for _, wm := range want.Result.Measures {
			if strings.HasSuffix(wm, " bodiless functions (uninterpreted, nothing runs)") ||
				strings.HasSuffix(wm, " bodiless function (uninterpreted, nothing runs)") {
				if !slices.Contains(got.Result.Measures, wm) {
					diffs = append(diffs, fmt.Sprintf("measures (v1 unexpected bodiless count): %q", wm))
				}
				continue
			}
			fn, rest, ok := strings.Cut(wm, ":")
			if !ok {
				diffs = append(diffs, fmt.Sprintf("measures (v1 malformed entry): %q", wm))
				continue
			}
			fn = strings.TrimSpace(fn)
			rest = strings.TrimSpace(rest)
			wantRHS, known := gotMeasureRHS[fn]
			if !known {
				diffs = append(diffs, fmt.Sprintf("measures (v1 unknown function %s): %q", fn, wm))
				continue
			}
			if unprovedTermFns[fn] {
				if rest != wantRHS && rest != noProof && rest != fnRecursive && rest != decreasesWild {
					diffs = append(diffs, fmt.Sprintf("measures (v1 claims termination or alters %s): %q", fn, wm))
				} else {
					seenUnproved[fn] = true
				}
			} else if rest != wantRHS && !validV1MeasureAlias(rest, wantRHS) {
				diffs = append(diffs, fmt.Sprintf("measures (v1 forged measure for %s): %q -> %q", fn, rest, wantRHS))
			}
		}
		for fn := range unprovedTermFns {
			if !seenUnproved[fn] {
				diffs = append(diffs, fmt.Sprintf("measures (v1 missing NO TERMINATION PROOF for %s)", fn))
			}
		}
	}
	if len(diffs) > 0 {
		if backend == "carbon" {
			fmt.Printf("BACKENDS DISAGREE from %s (silicon record vs carbon run):\n", certPath)
			fmt.Printf("  silicon: %s -- %s\n", want.Result.Verdict, want.Result.Summary)
			fmt.Printf("  carbon:  %s -- %s\n", got.Result.Verdict, got.Result.Summary)
		} else {
			fmt.Printf("RESULT DIFFERS from %s:\n", certPath)
		}
		for _, d := range diffs {
			fmt.Println("  " + d)
		}
		return 1
	}
	if backend == "carbon" {
		fmt.Printf("backends agree (silicon record vs carbon): %s\n  %s\n", got.Result.Verdict, got.Result.Summary)
		return certExitCode(got.Result.Verdict)
	}
	fmt.Printf("reproduced: %s\n  %s\n", got.Result.Verdict, got.Result.Summary)
	return certExitCode(got.Result.Verdict)
}

// failureLines are the first lines of the prover's answer that say what failed.
func failureLines(proof string) []string {
	var out []string
	for _, l := range strings.Split(proof, "\n") {
		l = strings.TrimSpace(l)
		if len(out) < 5 && !isViperWarningLine(l) && (strings.Contains(l, " might ") || strings.Contains(l, "timed out") || strings.Contains(l, siliconThrew)) {
			out = append(out, l)
		}
	}
	return out
}

// compareResults compares what the two runs claim, field by field, except
// the rows in skip. The model caveats are fixed text and never compared.
func compareResults(want, got certResult, skip []string) []string {
	var out []string
	if want.Verdict != got.Verdict {
		out = append(out, fmt.Sprintf("verdict: %s -> %s", want.Verdict, got.Verdict))
	}
	if want.UsesFloats != got.UsesFloats {
		out = append(out, fmt.Sprintf("usesFloats: %v -> %v", want.UsesFloats, got.UsesFloats))
	}
	if want.UsesBits != got.UsesBits {
		out = append(out, fmt.Sprintf("usesBits: %v -> %v", want.UsesBits, got.UsesBits))
	}
	if !slices.Contains(skip, "grade") {
		if want.ViperScanned != got.ViperScanned {
			out = append(out, fmt.Sprintf("viperScanned: %v -> %v", want.ViperScanned, got.ViperScanned))
		}
		if want.Grade != got.Grade {
			out = append(out, fmt.Sprintf("grade: %s -> %s", want.Grade, got.Grade))
		}
		if !reflect.DeepEqual(orEmpty(want.UncheckedAssumptions), orEmpty(got.UncheckedAssumptions)) {
			out = append(out, fmt.Sprintf("uncheckedAssumptions: %v -> %v", want.UncheckedAssumptions, got.UncheckedAssumptions))
		}
	}
	for _, f := range []struct {
		name      string
		want, got []string
	}{
		{"proved", want.Proved, got.Proved},
		{"assumed", want.Assumed, got.Assumed},
		{"notCovered", want.NotCovered, got.NotCovered},
		{"premises", want.Premises, got.Premises},
		{"premisesTested", want.PremisesTested, got.PremisesTested},
		{"reads", want.Reads, got.Reads},
		{"reentrancy", want.Reentrancy, got.Reentrancy},
		{"writesThrough", want.WritesThrough, got.WritesThrough},
		{"rawViper", want.RawViper, got.RawViper},
		{"measures", want.Measures, got.Measures},
		{"invariants", want.Invariants, got.Invariants},
		{"callbacks", want.Callbacks, got.Callbacks},
		{"refused", want.Refused, got.Refused},
		{"nopanic", want.Nopanic, got.Nopanic},
	} {
		if slices.Contains(skip, f.name) {
			continue
		}
		if !reflect.DeepEqual(orEmpty(f.want), orEmpty(f.got)) {
			out = append(out, fmt.Sprintf("%s: %v -> %v", f.name, f.want, f.got))
		}
	}
	if want.OutsideRange != nil && !slices.Contains(skip, "outsideRange") && !reflect.DeepEqual(want.OutsideRange, orEmpty(got.OutsideRange)) {
		out = append(out, fmt.Sprintf("outsideRange: %v -> %v", want.OutsideRange, got.OutsideRange))
	}
	// A record written before requires existed has none to compare.
	if want.Requires != nil && !slices.Contains(skip, "requires") && !reflect.DeepEqual(want.Requires, orNone(got.Requires)) {
		out = append(out, fmt.Sprintf("requires: %v -> %v", want.Requires, got.Requires))
	}
	if want.NopanicPremises != nil && !slices.Contains(skip, "nopanicPremises") && !reflect.DeepEqual(want.NopanicPremises, orEmpty(got.NopanicPremises)) {
		out = append(out, fmt.Sprintf("nopanicPremises: %v -> %v", want.NopanicPremises, got.NopanicPremises))
	}
	// A record written before T110 has no inferred clauses to compare.
	if want.Inferred != nil && !slices.Contains(skip, "inferred") && !reflect.DeepEqual(want.Inferred, orEmpty(got.Inferred)) {
		out = append(out, fmt.Sprintf("inferred: %v -> %v", want.Inferred, got.Inferred))
	}
	if want.Vacuity.Contracts != got.Vacuity.Contracts || want.Vacuity.Bodies != got.Vacuity.Bodies {
		out = append(out, fmt.Sprintf("vacuity: %s/%s -> %s/%s",
			want.Vacuity.Contracts, want.Vacuity.Bodies, got.Vacuity.Contracts, got.Vacuity.Bodies))
	}
	if !reflect.DeepEqual(orEmpty(want.Vacuity.Vacuous), orEmpty(got.Vacuity.Vacuous)) {
		out = append(out, fmt.Sprintf("vacuity.vacuous: %v -> %v", want.Vacuity.Vacuous, got.Vacuity.Vacuous))
	}
	if !reflect.DeepEqual(orEmpty(want.Vacuity.Unread), orEmpty(got.Vacuity.Unread)) {
		out = append(out, fmt.Sprintf("vacuity.unread: %v -> %v", want.Vacuity.Unread, got.Vacuity.Unread))
	}
	if got.Verdict != "FAILED" {
		if len(want.Counterexamples) > 0 {
			out = append(out, fmt.Sprintf("counterexamples: %d -> 0", len(want.Counterexamples)))
		}
	} else if (len(want.Counterexamples) > 0 || len(got.Counterexamples) > 0) && !reflect.DeepEqual(want.Counterexamples, got.Counterexamples) {
		out = append(out, fmt.Sprintf("counterexamples: %v -> %v", want.Counterexamples, got.Counterexamples))
	}
	return out
}

var (
	reCertProverVersion = regexp.MustCompile(`^v?[0-9]+\.[0-9]+(?:\.[0-9]+)?(?:-(?:dev|rc\.[0-9]+|0\.[0-9]{14}-([0-9a-f]{12})))?(?:\+dirty)?$`)
	reCertProverCommit  = regexp.MustCompile(`^[0-9a-f]{7,40}(?:[+-]dirty)?$`)
)

func validCertProverVersion(v string) bool {
	return v == "(devel)" || reCertProverVersion.MatchString(v)
}

func validCertProverCommit(c string) bool {
	return c == "unknown" || reCertProverCommit.MatchString(c)
}

var validCertProverArgNames = map[string]bool{
	"audit": true, "auto-fold": true, "auto-frame": true, "backend": true,
	"check-overflow": true, "excerpt": true, "func": true, "gate": true,
	"image": true, "image-carbon": true, "incremental": true, "isolate-methods": true,
	"local": true, "no-cache": true, "no-stamps": true, "partial": true,
	"repro": true, "safety": true, "spec": true, "speclib": true,
	"strict-ai": true, "timeout": true, "vacuity": true, "verify": true, "warm": true,
}

func validCertProverMeta(p certProver, schema string) error {
	if p.Name != "gnoprove" || !validCertProverVersion(p.Version) || !validCertProverCommit(p.Commit) {
		return fmt.Errorf("certificate records invalid prover metadata (%q %q %q)", p.Name, p.Version, p.Commit)
	}
	if m := reCertProverVersion.FindStringSubmatch(p.Version); len(m) > 1 && m[1] != "" {
		bareCommit := strings.TrimSuffix(strings.TrimSuffix(p.Commit, "+dirty"), "-dirty")
		if bareCommit != m[1] && !strings.HasPrefix(bareCommit, m[1]) {
			return fmt.Errorf("certificate prover.version %q commit disagrees with prover.commit %q", p.Version, p.Commit)
		}
	}
	seenArg := map[string]bool{}
	for _, a := range p.Args {
		if !strings.HasPrefix(a, "-") || a == "-" || a == "--" || strings.HasPrefix(a, "---") {
			return fmt.Errorf("certificate prover.args contains invalid flag %q", a)
		}
		flagPart, _, hasEq := strings.Cut(a, "=")
		name := strings.TrimLeft(flagPart, "-")
		if !validCertProverArgNames[name] {
			return fmt.Errorf("certificate prover.args contains unrecognized or non-claim flag %q", a)
		}
		if schema == certSchema {
			if !hasEq {
				return fmt.Errorf("certificate prover.args contains non-canonical flag %q (expected -%s=<value>)", a, name)
			}
			if seenArg[name] {
				return fmt.Errorf("certificate prover.args repeats flag %q", name)
			}
		}
		seenArg[name] = true
	}
	return nil
}

func validV1MeasureAlias(wantRHS, gotRHS string) bool {
	canonical := map[string]bool{
		oneStep: true,
		fnFlat:  true,
	}
	return canonical[wantRHS] && canonical[gotRHS]
}

func orNone(s []certRequire) []certRequire {
	if s == nil {
		return []certRequire{}
	}
	return s
}

func orEmpty(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// declaredPkgPath extracts an explicit `// PKGPATH: ...` header from paths or
// a `module = "..."` line from a sibling gnomod.toml, returning "" if none.
func declaredPkgPath(paths []string) string {
	for _, p := range paths {
		if b, err := os.ReadFile(p); err == nil {
			for _, line := range strings.Split(string(b), "\n") {
				if rest, ok := strings.CutPrefix(strings.TrimSpace(line), "// PKGPATH:"); ok {
					if v := strings.TrimSpace(rest); v != "" {
						return v
					}
				}
			}
		}
	}
	if len(paths) > 0 {
		gm := filepath.Join(filepath.Dir(paths[0]), "gnomod.toml")
		if b, err := os.ReadFile(gm); err == nil {
			for _, line := range strings.Split(string(b), "\n") {
				k, v, ok := strings.Cut(strings.TrimSpace(line), "=")
				if ok && strings.TrimSpace(k) == "module" {
					v = strings.Trim(strings.TrimSpace(v), `"'`)
					if v != "" {
						return v
					}
				}
			}
		}
	}
	return ""
}

// hashFiles is the canonical hash of a package's source: every file in
// name order, each as name, byte length and bytes. The length is what stops
// two different splits of the same text hashing alike.
func hashFiles(paths []string) string {
	names := append([]string{}, paths...)
	sort.Strings(names)
	h := sha256.New()
	for _, p := range names {
		src, err := os.ReadFile(p)
		check(err)
		fmt.Fprintf(h, "%s\n%d\n", filepath.Base(p), len(src))
		h.Write(src)
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil))
}

func fileHashes(paths []string) []certFile {
	out := make([]certFile, 0, len(paths))
	for _, p := range paths {
		src, err := os.ReadFile(p)
		check(err)
		sum := sha256.Sum256(src)
		out = append(out, certFile{
			Name:  filepath.Base(p),
			Hash:  "sha256:" + hex.EncodeToString(sum[:]),
			Lines: strings.Count(string(src), "\n"),
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// gnoNamesOf maps the Viper names a run reports back to the Gno
// declarations they came from. A name with no mapping is a generated one --
// a lifted function literal -- and is reported as it is rather than hidden.
func gnoNamesOf(t *translator, names []string) []string {
	out := make([]string, 0, len(names))
	for _, n := range names {
		if gno, ok := t.gnoNames[n]; ok {
			out = append(out, gno)
			continue
		}
		out = append(out, n+" (generated)")
	}
	return out
}

// version is set by `-ldflags -X main.version=v...` for a tagged build;
// otherwise the release version in version.go is recorded.
var version string

func proverVersion() string {
	if version != "" {
		return version
	}
	return Version
}

// buildCommit is the revision go build stamped in. A certificate naming no
// revision cannot be re-run against the prover that wrote it.
func buildCommit() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "unknown"
	}
	for _, s := range info.Settings {
		if s.Key == "vcs.revision" {
			if len(s.Value) > 12 {
				return s.Value[:12]
			}
			return s.Value
		}
	}
	return "unknown"
}

// certBackendFor is the record for engine in c, or the single v2 Backend when
// the engine is silicon and no per-engine entries exist.
func certBackendFor(c cert, engine string) certBackend {
	if c.Backends != nil {
		if b, ok := c.Backends[engine]; ok {
			return b
		}
	}
	if engine == "silicon" && c.Backend.Image != "" {
		return c.Backend
	}
	return certBackend{}
}

// certImage is the image a certificate runs and records: a digest, never a
// tag, so whoever re-runs it gets the same backend. A tag with no local
// digest is refused rather than recorded.
func certImage(ref string, inspect func(string) string) (string, error) {
	if hasDigest(ref) {
		return ref, nil
	}
	if d := inspect(ref); hasDigest(d) {
		return d, nil
	}
	return "", fmt.Errorf("image %s has no digest here, so a certificate could not name it: docker pull it, or pass -image/-image-carbon <ref@sha256:...>", ref)
}

// imageIDRe is the Id docker reports for a locally built image: it has no
// RepoDigests until pushed, so the Id is the only digest a certificate can pin.
var imageIDRe = regexp.MustCompile(`^sha256:[0-9a-fA-F]{64}$`)

func hasDigest(ref string) bool {
	return strings.Contains(ref, "@sha256:") || imageIDRe.MatchString(ref)
}

func digestOf(ref string) string {
	if i := strings.LastIndex(ref, "@"); i >= 0 && strings.HasPrefix(ref[i+1:], "sha256:") {
		return ref[i+1:]
	}
	return ref
}

// dockerDigest is the repo digest docker holds for ref, or the image's Id for
// a locally built image, or "".
func dockerDigest(ref string) string {
	out, err := exec.Command("docker", "image", "inspect",
		"--format", "{{if .RepoDigests}}{{index .RepoDigests 0}}{{end}}", ref).Output()
	if err != nil {
		return ""
	}
	if d := strings.TrimSpace(string(out)); hasDigest(d) {
		return d
	}
	out, err = exec.Command("docker", "image", "inspect", "--format", "{{.Id}}", ref).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// recheckImage refuses a re-run on another backend than the one recorded,
// unless the caller asked for exactly that. Both the digest and the full
// image reference (registry/repo/tag) must match so a certificate cannot
// spoof its registry/tag metadata (e.g. for on-chain -callargs) while
// reusing a real digest.
func recheckImage(recorded, running string, anyImage bool) error {
	if anyImage || (hasDigest(recorded) && recorded == running) {
		return nil
	}
	return fmt.Errorf("IMAGE DIFFERS: certificate names %s, this run would use %s; pass -image or -image-carbon %s, or -recheck-any-image to compare anyway", recorded, running, recorded)
}

// z3Version is the solver's version, if it can be determined at all. The
// empty directory means the image's own Z3, which the image digest pins.
func z3Version(z3dir string) (string, bool) {
	if localSolver && backend == "silicon" { // the host's own Z3 runs, not z3dir's
		d := localJarDigest(defaultHostZ3Exe(z3dir))
		return strings.Replace(d, "local-jar:", "host z3 ", 1), d != ""
	}
	if z3dir == "" {
		return "image default", true
	}
	// get-z3.sh's VERSION first: its Linux binary does not run on a Mac host.
	for _, v := range []string{filepath.Join(z3dir, "..", "VERSION"), filepath.Join(z3dir, "VERSION")} {
		if b, err := os.ReadFile(v); err == nil && len(strings.TrimSpace(string(b))) > 0 {
			return strings.TrimSpace(string(b)), true
		}
	}
	out, err := exec.Command(filepath.Join(z3dir, "z3"), "--version").Output()
	if err != nil || strings.TrimSpace(string(out)) == "" {
		return "", false
	}
	return strings.TrimSpace(string(out)), true
}

func z3Label(z3dir string) string {
	if v, ok := z3Version(z3dir); ok {
		return v
	}
	return "unknown" // never the directory: a certificate must not carry a local path
}

// printCallArgs emits the gnokey call that files a certificate. The order
// is AttestFields' parameter order: MsgCall builds only primitive
// arguments, so a certificate reaches the chain as its fields.
func printCallArgs(certPath, realmPath string) int {
	// Validate and build all arguments BEFORE printing anything to stdout so
	// malformed/invalid-schema certs never emit a partial gnokey command.
	args := callArgs(certPath)
	fmt.Printf("gnokey maketx call -pkgpath %s -func AttestFields \\\n", shellQuote(realmPath))
	for _, a := range args {
		fmt.Printf("  -args %s \\\n", shellQuote(a))
	}
	fmt.Println("  -gas-fee 1000000ugnot -gas-wanted 20000000 -broadcast -chainid gnoland-1 <key>")
	return 0
}

// callArgs reads a certificate into AttestFields' arguments, in order.
func callArgs(certPath string) []string {
	data, err := os.ReadFile(certPath)
	check(err)
	var c cert
	check(json.Unmarshal(data, &c))
	if _, _, err := schemaRows(c.Schema); err != nil {
		fatal("%v", err)
	}
	r := c.Result
	return []string{
		c.Package.Path,
		c.Package.Scope,
		c.Package.SrcHash,
		fmt.Sprintf("%s %s (%s)", c.Prover.Name, c.Prover.Version, c.Prover.Commit),
		fmt.Sprintf("%s, z3 %s", c.Backend.Image, c.Backend.Z3),
		r.Verdict,
		r.Summary,
		r.Vacuity.Contracts + "/" + r.Vacuity.Bodies,
		fmt.Sprint(len(r.Proved)),
		fmt.Sprint(len(r.Assumed)),
		fmt.Sprint(len(r.NotCovered)),
		// The registry field means "premises assumed", as in v1; v2 splits
		// them into untested and oracle-tested, and the prover assumes both,
		// so counting Premises alone would under-report a v2 certificate.
		fmt.Sprint(len(r.Premises) + len(r.PremisesTested)),
	}
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func writeCert(path string, c *cert) {
	data, err := json.MarshalIndent(c, "", "  ")
	check(err)
	check(os.WriteFile(path, append(data, '\n'), 0o644))
	fmt.Printf("%s: %s\n  %s\n", path, c.Result.Verdict, c.Result.Summary)
}

func plural(n int, word string) string {
	if n == 1 {
		return word
	}
	return word + "s"
}

// verbatimPairs is check-verbatim.sh's list of excerpts and the packages,
// under gno.land/ of a gno checkout's examples, each is drawn from.
//
//go:embed scripts/check-verbatim.sh
var verbatimScript string

var pairRe = regexp.MustCompile(`\("([^"]+)",\s*"([^"]+)"\)`)

// excerptOf is the package check-verbatim.sh pairs every one of paths
// with, as a directory under examples/gno.land/ and as a package path.
func excerptOf(paths []string) (dir, pkgPath string) {
	for _, p := range paths {
		abs, err := filepath.Abs(p)
		if err != nil {
			return "", ""
		}
		abs = filepath.ToSlash(abs)
		found := ""
		for _, m := range pairRe.FindAllStringSubmatch(verbatimScript, -1) {
			if strings.HasSuffix(abs, "/"+m[1]) {
				found = m[2]
			}
		}
		if found == "" || (dir != "" && found != dir) {
			return "", ""
		}
		dir = found
	}
	return dir, "gno.land/" + strings.TrimPrefix(dir, "../quarantined/gno.land/")
}

// excerptCoverage is "N of M exported functions of <pkgpath>": N of proved
// among the M the on-chain package declares. Empty for an unpaired source.
func excerptCoverage(paths, proved []string) (string, bool) {
	dir, pkgPath := excerptOf(paths)
	if dir == "" {
		return "", false
	}
	root := gnoRoot(filepath.Dir(paths[0]))
	files, _ := filepath.Glob(filepath.Join(root, "examples", "gno.land", filepath.FromSlash(dir), "*.gno"))
	upstream := map[string]bool{}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.gno") {
			continue
		}
		af, err := parser.ParseFile(token.NewFileSet(), f, nil, parser.SkipObjectResolution)
		if err != nil {
			continue
		}
		for _, d := range af.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok && exported(astDisplayName(fd)) {
				upstream[astDisplayName(fd)] = true
			}
		}
	}
	if root == "" || len(upstream) == 0 {
		return fmt.Sprintf("? of ? exported functions of %s (no gno checkout here to count them)", pkgPath), false
	}
	n := 0
	for _, g := range proved {
		if upstream[g] {
			n++
		}
	}
	return fmt.Sprintf("%d of %d exported functions of %s", n, len(upstream), pkgPath), n == len(upstream)
}
