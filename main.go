// gnoprove translates a .gno file into Viper IVL and, with -verify, runs
// Silicon on the result and maps the errors back to .gno line numbers.
//
// P0.5 skeleton: see docs/design.md for what it covers and what it does not.
package main

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// pinnedImage is the Silicon backend the certificates carry; -image overrides it.
const pinnedImage = "ghcr.io/viperproject/gobra@sha256:866c80ba6435841e106896f414a4a38cda71e4bb85de25e9bd00bc2d718843f4"

// pinnedCarbonImage is the Carbon image built by the planner from
// docker/carbon/Dockerfile (see the README beside it). It is not pushed to a
// registry yet, so certificates pin it by its local image id; -image-carbon
// overrides it.
const pinnedCarbonImage = "sha256:89ee98b4e6eec2038a11b79f623702288a57335dd3619b795242c8a4b24d87d3"

var image = pinnedImage
var carbonImage = pinnedCarbonImage
var backend = "silicon" // -backend: silicon (default) or carbon
var checkOverflow bool  // -check-overflow: assert integer arithmetic does not overflow or underflow

// defaultZ3Dir looks for a host-installed Z3 binary when -z3 is omitted:
// $GNOPROVE_Z3/bin, $GNOPROVE_Z3, then ~/.gnoprove/z3/bin. Returns the first
// directory containing a regular `z3` file, or "".
func defaultZ3Dir() string {
	var candidates []string
	if env := strings.TrimSpace(os.Getenv("GNOPROVE_Z3")); env != "" {
		candidates = append(candidates, filepath.Join(env, "bin"), env)
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		candidates = append(candidates, filepath.Join(home, ".gnoprove", "z3", "bin"))
	}
	for _, dir := range candidates {
		if info, err := os.Stat(filepath.Join(dir, "z3")); err == nil && !info.IsDir() {
			return dir
		}
	}
	return ""
}

// printVersion names what a certificate from this binary would record. With
// no -z3 the label is get-z3.sh's, from $GNOPROVE_Z3 or ~/.gnoprove/z3.
func printVersion(w io.Writer, z3dir string) {
	z3 := "image default"
	if z3dir != "" {
		z3 = z3Label(z3dir)
	} else {
		dir := os.Getenv("GNOPROVE_Z3")
		if home, err := os.UserHomeDir(); dir == "" && err == nil {
			dir = filepath.Join(home, ".gnoprove", "z3")
		}
		if b, err := os.ReadFile(filepath.Join(dir, "VERSION")); dir != "" && err == nil && strings.TrimSpace(string(b)) != "" {
			z3 = strings.TrimSpace(string(b))
		}
	}
	fmt.Fprintf(w, "gnoprove %s\nimage %s\ncarbon %s\nz3 %s\n", proverVersion(), image, carbonImage, z3)
}

func main() {
	out := flag.String("o", "", "write Viper IVL here (default: <input>.vpr)")
	verify := flag.Bool("verify", false, "run the Viper backend on the generated file")
	backendFlag := flag.String("backend", "silicon", "verifier to run: silicon (default) or carbon")
	reportDir := flag.String("report", "", "translate every .gno under this directory and report coverage; several directories, comma-separated, are measured one after another")
	typestats := flag.Bool("typestats", false, "report how much type information was available")
	z3 := flag.String("z3", "", "a Z3 binary to use instead of the one in the image (a directory containing z3; auto-detects $GNOPROVE_Z3 or ~/.gnoprove/z3/bin when omitted; pass 'none' for image default)")
	runCheck := flag.Bool("check", false, "with -report: run the Viper backend over each translated file")
	errorLog := flag.String("errors", "", "with -report -check: write every backend error line here")
	partial := flag.Bool("partial", false, "write the output even when some functions did not translate")
	vacuity := flag.Bool("vacuity", false, "ask whether each contract can be satisfied at all")
	gate := flag.Bool("gate", false, "with -verify: print which functions the backend rejects; no vacuity probes, and no proof is claimed")
	safety := flag.Bool("safety", false, "prove only what needs no annotation: division by zero and index bounds, with the author's contracts dropped")
	certOut := flag.String("cert", "", "write a certificate here: runs the backend and both vacuity probes, and records what was not covered")
	pkgPath := flag.String("pkgpath", "", "with -cert: the package path this source belongs to")
	excerpt := flag.Bool("excerpt", false, "with -cert: this source is an excerpt of -pkgpath, not the whole package")
	recheck := flag.String("recheck", "", "re-run a certificate over the source named and report every way the answer differs")
	callArgs := flag.String("callargs", "", "print the gnokey call that files this certificate")
	registry := flag.String("registry", "gno.land/r/ltzmaxwell/proofs/v0", "with -callargs: the registry realm to file with")
	speclib := flag.String("speclib", "", "a directory of .spec modules searched before the shipped library")
	speclist := flag.Bool("speclist", false, "name every module in the shipped specification library and exit")
	imageFlag := flag.String("image", pinnedImage, "the Silicon image to run; -cert and -recheck need it by digest (ref@sha256:...) or resolvable to one")
	carbonImageFlag := flag.String("image-carbon", pinnedCarbonImage, "the Carbon image to run; like -image for -backend carbon")
	anyImage := flag.Bool("recheck-any-image", false, "with -recheck: run even when the certificate names a different image digest")
	flag.BoolVar(&noCache, "no-cache", false, "run the backend even when a cached verdict matches (the run is still stored)")
	counterexample := flag.Bool("counterexample", false, "with -verify or -cert: under each failing assertion, print the values the backend's counterexample gives its Gno names")
	replay := flag.String("replay", "", "write the replay plan of this certificate's proved clauses over file.gno (stdout, or -o)")
	oracle := flag.Bool("oracle", false, "write a gno test restating each Gno-expressible contract (default: <input>_oracle_test.gno, or -o)")
	fuzz := flag.Int("fuzz", 0, "with -oracle: add N sample tuples drawn from a PRNG seeded with -seed")
	seed := flag.Int64("seed", 0, "with -oracle -fuzz: the PRNG seed; the same seed writes the same file")
	only := flag.String("only", "", "with -oracle: restate only these comma-separated function labels (a method is Type.Method)")
	showVersion := flag.Bool("version", false, "print the prover version, the pinned image digest and the Z3 label, and exit")
	realmsDir := flag.String("realms", "", "prove each .gno file of this directory as one realm (its `// PKGPATH:` line), the others abstracted; -o names an output directory")
	exposedOnly := flag.Bool("exposed-only", false, "with -realms: print each realm's EXPOSED line and stop, without the invariant refusal and without writing Viper")
	flag.BoolVar(&noStamps, "no-stamps", false, "test hook: drop the post-allocation stamps (a mutant the stamp fixture must fail under)")
	cacheOnlyFlag := flag.Bool("cache-only", false, "with -gate: use a stored verdict only; on a miss print CACHE MISS and exit 3")
	outputJSON := flag.Bool("output-json", false, "emit machine-readable JSON diagnostics and verification summary on stdout")
	sarif := flag.Bool("sarif", false, "emit SARIF 2.1.0 JSON on stdout for GitHub Code Scanning and CI")
	audit := flag.Bool("audit", false, "security audit preset: enables -verify -vacuity -strict-ai -auto-fold -counterexample")
	strictAI := flag.Bool("strict-ai", false, "AI soundness gate: reject // @raw, /*@raw*/, body assume/inhale, local assume func, assumed bodies, and -partial")
	repro := flag.Bool("repro", false, "with -verify: write failing counterexamples as runnable <input>_repro_test.gno tests (implies -counterexample)")
	reproRun := flag.Bool("repro-run", false, "with -verify: generate repro tests and run them on GnoVM via `gno test` to classify confirmed_bug vs executed_no_panic (implies -repro)")
	gnoBin := flag.String("gno", "", "path to the gno CLI binary for -repro-run (defaults to GNOBIN, ./bin/gno, or PATH)")
	flag.BoolVar(&autoFold, "auto-fold", false, "automatically unfold/fold bodied predicates required and ensured by a function when its body accesses their fields")
	flag.BoolVar(&autoFrame, "auto-frame", false, "automatically infer default receiver/parameter struct-field and slice permissions for unannotated functions")
	flag.StringVar(&sidecarSpecFlag, "spec", "", "comma-separated out-of-band .spec.gno file(s) attaching // @ contracts and invariants without modifying target .gno files")
	flag.BoolVar(&checkOverflow, "check-overflow", false, "assert that signed and unsigned integer arithmetic (+, -, *, unary -, MinInt/-1) does not overflow or underflow")
	flag.BoolVar(&warmMode, "warm", os.Getenv("GNOPROVE_WARM") == "1", "reuse a persistent warm Silicon JVM container (or set GNOPROVE_WARM=1)")
	flag.BoolVar(&localSolver, "local", os.Getenv("GNOPROVE_LOCAL") == "1", "run Silicon natively on host JVM + host Z3 with zero Docker (see sh get-solver.sh and -doctor)")
	flag.BoolVar(&incrementalMode, "incremental", false, "per-method incremental proof cache: skip re-verifying methods whose body and file interface skeleton have not changed")
	flag.BoolVar(&isolateMode, "isolate-methods", false, "verify each uncached method individually so slow or timing-out functions are attributed to exact Gno lines without losing sibling verdicts")
	flag.StringVar(&funcFilterFlag, "func", "", "with -verify: verify only these comma-separated function/method names (e.g. Transfer,Dec.Add); non-selected methods stay as modular contracts (refused with -cert)")
	flag.BoolVar(&profileMode, "profile", false, "with -verify: verify each method individually and print a sorted per-method solver timing profile flagging slow hotspots")
	warmStop := flag.Bool("warm-stop", false, "stop and remove any running gnoprove warm Silicon containers and exit")
	doctor := flag.Bool("doctor", false, "check local Go, Docker, Z3, native -local solver, gno CLI, and Lean 4 setup and exit")
	reportMD := flag.String("report-md", "", "write a GitHub-flavored Markdown verification summary (with root-cause triage and step-by-step traces) to this file")
	initDir := flag.Bool("init", false, "scaffold .github/workflows/gnoprove-audit.yml, gnoprove.toml, and .gnoprove/SKILL.md in the target directory (default '.') and exit")
	initSpec := flag.Bool("init-spec", false, "generate a companion .spec.gno skeleton for a .gno file or package directory (stdout, or -o) and exit")
	configFile := flag.String("config", "", "run verification over all [[target]] entries in a gnoprove.toml config file")
	mutateFlag := flag.Bool("mutate", false, "run spec mutation-strength testing on a .gno file or package directory (injects single-site bugs and reports kill rate)")
	mutateLimit := flag.Int("mutate-limit", 0, "with -mutate: cap the number of mutants tested (0 = all)")
	mutateDryRun := flag.Bool("mutate-dry-run", false, "with -mutate: list generated mutants without invoking the verifier")
	mutateFile := flag.String("mutate-file", "", "with -mutate on a package directory: mutate only these comma-separated .gno basenames")
	emitSpecOut := flag.String("emit-spec", "", "with -verify -vacuity: export the package's machine-verified public contracts as a reusable .spec module for compositional cross-package proofs")
	flag.StringVar(&leanManifestFlag, "lean-manifest", "", "path to a Lean 4 premise manifest JSON (labels matching speclib assume clauses as claimed in Lean, not checked by gnoprove; stays on PREMISES)")
	emitLeanManifest := flag.String("emit-lean-manifest", "", "run `lake exe check-axioms` in -lean-dir, hash matching speclib assume clauses, and write a verified Lean 4 premise manifest JSON")
	leanDir := flag.String("lean-dir", "lean", "path to the Lean 4 companion Lake project for -emit-lean-manifest")
	needsFlag := flag.Bool("needs", false, "fast zero-Docker readiness report: ready functions, refusals (flagging Lean 4 candidates), unmodeled stubs, and premise tiers")
	scanFlag := flag.Bool("scan", false, "run fast advisory zero-spec AST heuristic scanner (not formal proofs; capped below HIGH) with CLI/JSON/SARIF output")
	lspFlag := flag.Bool("lsp", false, "start a JSON-RPC 2.0 Language Server over stdio (live diagnostics, // @ hover docs, per-function verify CodeLenses for VS Code / Neovim / Zed)")
	prefetchFile := flag.String("prefetch", "", "replay the calls recorded in this file (by GNOPROVE_RECORD) in parallel, to fill the verdict cache; prints a summary only")
	prefetchJobs := flag.Int("j", 0, "with -prefetch: calls at a time (default: twice the prover slots)")
	flag.Parse()
	if *prefetchFile != "" {
		os.Exit(runPrefetch(*prefetchFile, cmp.Or(*prefetchJobs, 2*proverSlots())))
	}
	recordCall()
	explicitFlags := map[string]bool{}
	flag.Visit(func(f *flag.Flag) { explicitFlags[f.Name] = true })
	if *z3 == "none" {
		*z3 = ""
	} else if *z3 == "" {
		*z3 = defaultZ3Dir()
	}
	if *doctor {
		os.Exit(runDoctor(*z3, *gnoBin, os.Stdout))
	}
	if *initDir {
		dir := "."
		if flag.NArg() > 0 {
			dir = flag.Arg(0)
		}
		if err := runInit(dir, os.Stdout); err != nil {
			fatal("init: %v", err)
		}
		return
	}
	if *initSpec {
		if flag.NArg() != 1 {
			fmt.Fprintln(os.Stderr, "usage: gnoprove -init-spec [-o out.spec.gno] file.gno")
			os.Exit(2)
		}
		if err := runInitSpec(flag.Arg(0), *out, os.Stdout); err != nil {
			fatal("init-spec: %v", err)
		}
		return
	}
	if *warmStop {
		fmt.Printf("stopped %d native warm Silicon JVM(s)\n", stopAllWarmLocal())
		n, err := stopWarmContainers()
		if err != nil {
			fatal("warm-stop: %v", err)
		}
		fmt.Printf("stopped %d warm Silicon container(s)\n", n)
		return
	}
	if *audit {
		*verify = true
		*vacuity = true
		*strictAI = true
		autoFold = true
		*counterexample = true
	}
	structuredOut := *outputJSON || *sarif
	cacheOnly = *cacheOnlyFlag && *gate
	if structuredOut {
		cacheOut = os.Stderr
		vacuityOut = os.Stderr
	}
	if *reproRun {
		*repro = true
	}
	typestatsMode = *typestats
	if *repro {
		*counterexample = true
	}
	if *showVersion {
		printVersion(os.Stdout, *z3)
		return
	}
	if *backendFlag != "silicon" && *backendFlag != "carbon" {
		fmt.Fprintf(os.Stderr, "-backend must be silicon or carbon, not %q\n", *backendFlag)
		os.Exit(2)
	}
	backend = *backendFlag
	userSpeclib = *speclib
	image = *imageFlag
	carbonImage = *carbonImageFlag
	if *certOut != "" || *recheck != "" {
		if backend == "carbon" {
			img, err := certImage(carbonImage, dockerDigest)
			if err != nil {
				fatal("%v", err)
			}
			carbonImage = img
		} else {
			img, err := certImage(image, dockerDigest)
			if err != nil {
				fatal("%v", err)
			}
			image = img
		}
	}
	if *speclist {
		for _, name := range specModules() {
			fmt.Println(name)
		}
		return
	}
	if *lspFlag {
		os.Exit(newLSPServer(os.Stdin, os.Stdout).run())
	}
	if *emitLeanManifest != "" {
		if err := runEmitLeanManifest(*leanDir, *speclib, *emitLeanManifest); err != nil {
			fatal("emit-lean-manifest: %v", err)
		}
		return
	}
	if strings.TrimSpace(leanManifestFlag) != "" {
		if _, err := loadLeanManifest(leanManifestFlag); err != nil {
			fatal("%v", err)
		}
	}
	if *needsFlag {
		if flag.NArg() != 1 {
			fmt.Fprintln(os.Stderr, "usage: gnoprove -needs [-spec file.spec.gno] [-speclib dir] [-lean-manifest manifest.json] [-output-json] <file.gno|pkgdir>")
			os.Exit(2)
		}
		os.Exit(runNeeds(flag.Arg(0), *outputJSON, os.Stdout))
	}
	if *scanFlag {
		if flag.NArg() != 1 {
			fmt.Fprintln(os.Stderr, "usage: gnoprove -scan [-output-json|-sarif] <file.gno|pkgdir>")
			os.Exit(2)
		}
		os.Exit(runScan(flag.Arg(0), *outputJSON, *sarif, os.Stdout))
	}
	if *mutateFlag {
		if flag.NArg() != 1 {
			fmt.Fprintln(os.Stderr, "usage: gnoprove -mutate [-spec file.spec.gno] [-only Fn1,Fn2] [-mutate-file a.gno] [-mutate-limit N] [-mutate-dry-run] <file.gno|pkgdir>")
			os.Exit(2)
		}
		rc := runMutate(flag.Arg(0), mutateOptions{
			Limit:      *mutateLimit,
			DryRun:     *mutateDryRun,
			Only:       ogenOnly(*only),
			OnlyFiles:  ogenOnly(*mutateFile),
			OutputJSON: *outputJSON,
			ReportMD:   *reportMD,
			StrictAI:   *strictAI,
			Vacuity:    *vacuity,
			Z3Dir:      *z3,
		}, os.Stdout)
		os.Exit(rc)
	}
	if *certOut != "" && strings.TrimSpace(funcFilterFlag) != "" {
		fatal("-func cannot be combined with -cert: a filtered run does not prove the whole package")
	}
	if *certOut != "" && *gate {
		fatal("-gate cannot be combined with -cert: -gate skips vacuity probes and claims no proof")
	}
	if *emitSpecOut != "" {
		if !*verify || !*vacuity {
			fatal("-emit-spec requires -verify -vacuity so only machine-verified contracts are exported")
		}
		if strings.TrimSpace(funcFilterFlag) != "" {
			fatal("-emit-spec cannot be combined with -func: whole-package verification is required before exporting contracts")
		}
	}
	if *callArgs != "" {
		os.Exit(printCallArgs(*callArgs, *registry))
	}
	if *oracle {
		if flag.NArg() != 1 {
			fmt.Fprintln(os.Stderr, "usage: gnoprove -oracle [-o file_oracle_test.gno] file.gno")
			os.Exit(2)
		}
		os.Exit(runOracleGen(flag.Arg(0), *out, ogenOpts{Fuzz: *fuzz, Seed: *seed, Only: ogenOnly(*only)}))
	}
	if *replay != "" {
		if flag.NArg() != 1 {
			fmt.Fprintln(os.Stderr, "usage: gnoprove -replay cert.json [-o plan.json] file.gno")
			os.Exit(2)
		}
		os.Exit(runReplayPlan(*replay, flag.Arg(0), *out))
	}
	emitSpecMode = *emitSpecOut != ""
	reportMDMode = *reportMD != ""
	reproMode = *repro || *reproRun
	sarifMode = *sarif
	if *recheck != "" {
		if flag.NArg() != 1 {
			fmt.Fprintln(os.Stderr, "usage: gnoprove -recheck cert.json [-spec file.spec.gno] [-pkgpath path] [-partial] [-z3 dir] [-backend silicon|carbon] [-image ref@sha256:...] [-image-carbon ref] [-recheck-any-image] file.gno")
			os.Exit(2)
		}
		// A re-check that replays this machine's cache checks nothing.
		if !explicitFlags["no-cache"] {
			noCache = true
		}
		recheckPkgPath = strings.TrimSpace(*pkgPath)
		rc := recheckCert(*recheck, flag.Arg(0), *z3, *partial, *anyImage)
		printCacheSummary()
		os.Exit(rc)
	}
	if *realmsDir != "" {
		// The same entry gate the single-file path applies: -realms -verify
		// without -vacuity would report a function verified under an entry
		// nothing checked. The nopanic-if gate runs below under -vacuity.
		if *verify && !*vacuity && !*gate {
			fmt.Fprintln(os.Stderr, "-realms -verify requires -vacuity: without it a function can be reported verified while its entry contract is unsatisfiable; re-run with -realms -verify -vacuity")
			os.Exit(2)
		}
		if *exposedOnly {
			os.Exit(runRealmsExposedOnly(*realmsDir))
		}
		os.Exit(runRealmsModeStrict(*realmsDir, *out, *z3, *verify, *vacuity, *partial, *safety, *gate, *strictAI))
	}
	if *reportDir != "" {
		// Several roots, measured one after another and each labelled.
		// Every figure this project has ever quoted came from p/ alone,
		// and nothing in the output said so; r/ is where the realms are.
		roots := strings.Split(*reportDir, ",")
		// Read the revision before any work: a run takes hours, and a
		// header printed at the end of a root would name whatever HEAD had
		// become by then.
		ownRev()
		code := 0
		for i, root := range roots {
			if len(roots) > 1 {
				if i > 0 {
					fmt.Println()
				}
				fmt.Printf("================ %s ================\n", root)
			}
			log := *errorLog
			if log != "" && len(roots) > 1 {
				log = fmt.Sprintf("%s.%d", log, i)
			}
			if rc := report(root, *runCheck, *z3, log, *vacuity, *safety); rc != 0 {
				code = rc
			}
		}
		if *runCheck {
			printCacheSummary()
		}
		os.Exit(code)
	}
	if *configFile != "" {
		boolPtr := func(b bool) *bool { return &b }
		var overrides targetOptions
		if explicitFlags["audit"] && *audit {
			overrides.Verify = boolPtr(true)
			overrides.Vacuity = boolPtr(true)
			overrides.StrictAI = boolPtr(true)
			overrides.AutoFold = boolPtr(true)
			overrides.Counterexample = boolPtr(true)
		}
		if explicitFlags["verify"] {
			overrides.Verify = boolPtr(*verify)
		}
		if explicitFlags["vacuity"] {
			overrides.Vacuity = boolPtr(*vacuity)
		}
		if explicitFlags["strict-ai"] {
			overrides.StrictAI = boolPtr(*strictAI)
		}
		if explicitFlags["check-overflow"] {
			overrides.CheckOverflow = boolPtr(checkOverflow)
		}
		if explicitFlags["auto-fold"] {
			overrides.AutoFold = boolPtr(autoFold)
		}
		if explicitFlags["auto-frame"] {
			overrides.AutoFrame = boolPtr(autoFrame)
		}
		if explicitFlags["counterexample"] {
			overrides.Counterexample = boolPtr(*counterexample)
		}
		if explicitFlags["repro"] {
			overrides.Repro = boolPtr(*repro)
		}
		if explicitFlags["repro-run"] {
			overrides.ReproRun = boolPtr(*reproRun)
		}
		if explicitFlags["warm"] {
			overrides.Warm = boolPtr(warmMode)
		}
		if explicitFlags["incremental"] {
			overrides.Incremental = boolPtr(incrementalMode)
		}
		if explicitFlags["partial"] {
			overrides.Partial = boolPtr(*partial)
		}
		if explicitFlags["safety"] {
			overrides.Safety = boolPtr(*safety)
		}
		rc := runConfig(*configFile, overrides, *z3, *gnoBin, *outputJSON, *sarif, *reportMD, os.Stdout, os.Stderr)
		os.Exit(rc)
	}
	// -verify without -vacuity would prove postconditions under an entry
	// nothing checked: an impossible requires makes every one of them hold.
	// It stops before any proof; no verified line is ever printed. -gate is
	// the nightly's use: the failing functions, never a proof claim.
	if *verify && !*vacuity && !*gate {
		fmt.Fprintln(os.Stderr, "-verify requires -vacuity: without it a function can be reported verified while its entry contract is unsatisfiable; re-run with -verify -vacuity")
		os.Exit(2)
	}
	if flag.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "usage: gnoprove [-o out.vpr] [-verify -vacuity] file.gno")
		fmt.Fprintln(os.Stderr, "       gnoprove -config gnoprove.toml [-sarif | -output-json]")
		fmt.Fprintln(os.Stderr, "       gnoprove -init-spec [-o out.spec.gno] file.gno")
		os.Exit(2)
	}

	rep, rc := runSingleTarget(singleTargetOpts{
		input:          flag.Arg(0),
		out:            *out,
		z3dir:          *z3,
		gnoBin:         *gnoBin,
		specFlag:       sidecarSpecFlag,
		verify:         *verify,
		vacuity:        *vacuity,
		gate:           *gate,
		strictAI:       *strictAI,
		checkOverflow:  checkOverflow,
		autoFold:       autoFold,
		autoFrame:      autoFrame,
		counterexample: *counterexample,
		repro:          *repro,
		reproRun:       *reproRun,
		warm:           warmMode,
		incremental:    incrementalMode,
		partial:        *partial,
		safety:         *safety,
		typestats:      *typestats,
		certOut:        *certOut,
		pkgPath:        *pkgPath,
		excerpt:        *excerpt,
		structured:     structuredOut,
	})
	if *reportMD != "" {
		md := renderMarkdownReport([]jsonReport{rep}, "gnoprove Audit Summary")
		if err := os.WriteFile(*reportMD, []byte(md), 0o644); err != nil {
			fmt.Fprintf(os.Stderr, "gnoprove: write -report-md %s: %v\n", *reportMD, err)
		}
	}
	if structuredOut && *certOut == "" {
		_ = writeStructuredReport(os.Stdout, rep, *sarif)
	}
	if *emitSpecOut != "" && rc == 0 && rep.Record != nil && rep.Record.Backend == backendStatusVerified && rep.Record.Filter == "full" && rep.Record.FunctionsDropped == 0 && rep.Record.exitCode() == 0 {
		var sidecars []string
		if sidecarSpecFlag != "" {
			sidecars = strings.Split(sidecarSpecFlag, ",")
		}
		specText, serr := emitVerifiedSpecWithPremises(flag.Arg(0), sidecars, reportUntestedPremises(rep))
		if serr != nil {
			fatal("emit-spec: %v", serr)
		}
		if merr := os.MkdirAll(filepath.Dir(*emitSpecOut), 0o755); merr != nil {
			fatal("emit-spec mkdir: %v", merr)
		}
		if werr := os.WriteFile(*emitSpecOut, []byte(specText), 0o644); werr != nil {
			fatal("emit-spec write: %v", werr)
		}
		if !structuredOut {
			fmt.Printf("COMPOSE: exported verified contracts -> %s\n", *emitSpecOut)
		}
	}
	if rc != 0 {
		os.Exit(rc)
	}
}

type singleTargetOpts struct {
	input          string
	out            string
	z3dir          string
	gnoBin         string
	specFlag       string
	verify         bool
	vacuity        bool
	gate           bool
	strictAI       bool
	checkOverflow  bool
	autoFold       bool
	autoFrame      bool
	counterexample bool
	repro          bool
	reproRun       bool
	warm           bool
	incremental    bool
	partial        bool
	safety         bool
	typestats      bool
	certOut        string
	pkgPath        string
	excerpt        bool
	structured     bool
}

// runSingleTarget runs translation, strict-AI checks, self-check, vacuity
// probes, and Silicon/Carbon verification on one .gno file or package
// directory. Both the single-target CLI path and -config gnoprove.toml call
// this function so their behavior can never diverge.
func runSingleTarget(opts singleTargetOpts) (jsonReport, int) {
	sidecarSpecFlag = opts.specFlag
	checkOverflow = opts.checkOverflow
	autoFold = opts.autoFold
	autoFrame = opts.autoFrame
	warmMode = opts.warm
	incrementalMode = opts.incremental

	input := opts.input
	paths, err := inputFiles(input)
	if err != nil {
		if !opts.structured {
			fmt.Fprintf(os.Stderr, "gnoprove: %v\n", err)
		}
		return jsonReport{
			Version:     proverVersion(),
			Input:       input,
			Verdict:     "error",
			Diagnostics: []jsonDiagnostic{{File: input, Kind: "fault", Message: err.Error()}},
		}, 1
	}
	if len(paths) == 0 {
		msg := fmt.Sprintf("no .gno files in %s", input)
		if !opts.structured {
			fmt.Fprintf(os.Stderr, "gnoprove: %s\n", msg)
		}
		return jsonReport{
			Version:     proverVersion(),
			Input:       input,
			Verdict:     "error",
			Diagnostics: []jsonDiagnostic{{File: input, Kind: "fault", Message: msg}},
		}, 1
	}

	if opts.verify && !opts.vacuity && !opts.gate {
		msg := "-verify requires -vacuity: without it a function can be reported verified while its entry contract is unsatisfiable; re-run with -verify -vacuity"
		if !opts.structured {
			fmt.Fprintln(os.Stderr, msg)
		}
		return jsonReport{
			Version:     proverVersion(),
			Input:       input,
			Verdict:     "error",
			Diagnostics: []jsonDiagnostic{{File: input, Kind: "fault", Message: msg}},
		}, 2
	}

	// The same AST GnoVM runs: go/parser, then gnolang's own conversion.
	vpr, t, err := translatePackage(paths, opts.safety)
	if err != nil {
		if !opts.structured {
			fmt.Fprintf(os.Stderr, "gnoprove: %v\n", err)
		}
		return jsonReport{
			Version:     proverVersion(),
			Input:       input,
			Verdict:     "error",
			Diagnostics: []jsonDiagnostic{{File: input, Kind: "fault", Message: err.Error()}},
		}, 1
	}
	target := vprTarget(opts.out, input, paths)

	if opts.strictAI {
		if viols := checkStrictAI(paths, t, opts.partial); len(viols) > 0 {
			vr := newVerdictRecord(t, funcFilterFlag, opts.safety, opts.gate, opts.excerpt)
			vr.withEmittedViper(t, vpr)
			vr.Backend = backendStatusStrictAI
			rep := buildJSONReport(input, target, vpr, t, paths, opts.strictAI, autoFold)
			vr.applyToJSONReport(&rep)
			for _, v := range viols {
				rep.Diagnostics = append(rep.Diagnostics, jsonDiagnostic{
					File: v.File, Line: v.Line, Kind: "strict_ai", Rule: v.Rule, Message: v.Message, Hint: v.Hint,
				})
			}
			for _, e := range t.errs {
				rep.Diagnostics = append(rep.Diagnostics, parseTranslatorError(input, e))
			}
			if !opts.structured {
				for _, v := range viols {
					fmt.Fprintln(os.Stderr, v.String())
					if v.Hint != "" {
						fmt.Fprintf(os.Stderr, "  hint: %s\n", v.Hint)
					}
				}
			}
			return rep, vr.exitCode()
		}
	}

	if !opts.structured {
		for _, p := range paths {
			if n := accNotice(p); n != "" {
				fmt.Fprintf(os.Stderr, "%s: %s\n", p, n)
			}
		}
		ti := t.ti
		if opts.typestats {
			fmt.Printf("types: ok=%v indexed=%d lookups=%d hits=%d misses=%d\n",
				ti.ok, len(ti.bySpan), ti.hits+ti.misses, ti.hits, ti.misses)
		}
		for _, l := range t.latchReport(vpr) {
			fmt.Println(l)
		}
		for _, e := range t.errs {
			fmt.Fprintf(os.Stderr, "%s:%s\n", input, e)
		}
	}
	if len(t.errs) > 0 && !opts.partial {
		vr := newVerdictRecord(t, funcFilterFlag, opts.safety, opts.gate, opts.excerpt)
		vr.withEmittedViper(t, vpr)
		vr.Backend = backendStatusRefused
		rep := buildJSONReport(input, target, vpr, t, paths, opts.strictAI, autoFold)
		vr.applyToJSONReport(&rep)
		for _, e := range t.errs {
			rep.Diagnostics = append(rep.Diagnostics, parseTranslatorError(input, e))
		}
		return rep, vr.exitCode()
	}

	if opts.out != "" && len(paths) == 1 && !strings.HasSuffix(opts.out, ".vpr") {
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			if !opts.structured {
				fmt.Fprintf(os.Stderr, "gnoprove: %v\n", err)
			}
			return jsonReport{Version: proverVersion(), Input: input, Verdict: "error", Diagnostics: []jsonDiagnostic{{File: input, Kind: "fault", Message: err.Error()}}}, 1
		}
	}
	if !opts.structured {
		if line := runPremisesLine(t); line != "" {
			fmt.Println(line)
		}
		if line := readsLine(t.reads, t.readsChecked); line != "" {
			fmt.Println(line)
		}
		if line := requiresLine(t.entryRequires(paths, vpr)); line != "" {
			fmt.Println(line)
		}
		if line := t.inferredLine(); line != "" {
			fmt.Println(line)
		}
		if !opts.verify && (!opts.vacuity || opts.certOut != "") {
			if line := t.nopanicReport(nil, false, false); line != "" {
				fmt.Println(line)
			}
		}
		for _, inv := range t.invariantReport() {
			fmt.Printf("INVARIANT (%s): %s\n", invariantHead(paths, gnoNamesOf(t, t.emitted)), inv)
		}
		for _, rule := range t.ruleReport() {
			fmt.Printf("RULE (checked on every exported entry point): %s\n", rule)
		}
		if line := terminatesLine(measuresOf(vpr)); line != "" {
			fmt.Println(line)
		}
		for _, r := range t.dynamicHavocs(vpr) {
			fmt.Printf("RE-ENTERED (a call through an interface may come back in, so the model forgets): %s\n", r)
		}
		for _, w := range t.launderWrites {
			fmt.Printf("WRITES-THROUGH (a /p/ call may write its argument, so the call asserts it is this realm's): %s\n", w)
		}
		if line := t.exposedLine(); line != "" {
			fmt.Println(line)
		}
		if line := t.asLibraryLine(); line != "" {
			fmt.Println(line)
		}
		if len(t.bindings) > 0 {
			fmt.Printf("CALLBACKS (a callback supplied by a file in this run is checked against the contract, any other is assumed): %s\n",
				strings.Join(markPanicFits(t.bindings, vpr), ", "))
		}
		if len(t.assumed) > 0 {
			fmt.Printf("ASSUMED (body not translated, contract taken on trust): %s\n",
				strings.Join(t.assumed, ", "))
		}
		for _, spec := range unreadSidecars(paths) {
			fmt.Printf("NOT READ (its promises count only with -spec): %s\n", spec)
		}
	}
	if faults := selfCheckWithTranslator(vpr, t); len(faults) > 0 {
		vr := newVerdictRecord(t, funcFilterFlag, opts.safety, opts.gate, opts.excerpt)
		vr.withEmittedViper(t, vpr)
		vr.Backend = backendStatusSelfCheck
		rep := buildJSONReport(input, target, vpr, t, paths, opts.strictAI, autoFold)
		vr.applyToJSONReport(&rep)
		for _, f := range faults {
			rep.Diagnostics = append(rep.Diagnostics, jsonDiagnostic{
				File: input, Kind: "fault", Message: f,
			})
		}
		if !opts.structured {
			reportFaultList(faults, os.Stderr)
		}
		return rep, vr.exitCode()
	}
	if err := writeVpr(target, []byte(vpr)); err != nil {
		if !opts.structured {
			fmt.Fprintf(os.Stderr, "gnoprove: %v\n", err)
		}
		vr := newVerdictRecord(t, funcFilterFlag, opts.safety, opts.gate, opts.excerpt)
		vr.withEmittedViper(t, vpr)
		vr.Backend = backendStatusError
		rep := jsonReport{Version: proverVersion(), Input: input, Diagnostics: []jsonDiagnostic{{File: input, Kind: "fault", Message: err.Error()}}}
		vr.applyToJSONReport(&rep)
		return rep, vr.exitCode()
	}
	if !opts.structured {
		fmt.Printf("%s -> %s (%d lines)\n", input, target, strings.Count(vpr, "\n"))
	}

	if opts.certOut != "" {
		if opts.counterexample {
			cxPaths = paths
		}
		c := emitCert(backend, input, target, opts.z3dir, opts.pkgPath, opts.excerpt, opts.safety, paths, t, vpr, certArgs())
		writeCert(opts.certOut, c)
		vr := verdictRecordFromCert(c, c.Result.Verdict != verdictFailed)
		rep := buildJSONReport(input, target, vpr, t, paths, opts.strictAI, autoFold)
		rep.Record = &vr
		rep.Scope = vr.Filter
		rep.Covered = vr.FunctionsChecked
		rep.Dropped = vr.FunctionsDropped
		rep.Verdict = c.Result.Verdict
		return rep, certExitCode(c.Result.Verdict)
	}

	vr := newVerdictRecord(t, funcFilterFlag, opts.safety, opts.gate, opts.excerpt)
	vr.withEmittedViper(t, vpr)
	if !opts.verify && !opts.vacuity {
		rep := buildJSONReport(input, target, vpr, t, paths, opts.strictAI, autoFold)
		vr.applyToJSONReport(&rep)
		return rep, vr.exitCode()
	}

	worst := 0
	var body bodyProbeResult
	npifReport := func() int { return 0 }
	if opts.vacuity {
		vr.ProbesRun = true
		vr.ContractsProbe = probePass
		vr.BodiesProbe = probePass
		probeVpr := vpr
		if ff := parseFuncFilter(funcFilterFlag); len(ff) > 0 {
			filtered, kept, total := filterViperMethods(vpr, ff, true)
			if len(kept) == 0 {
				if !opts.structured {
					fmt.Fprintf(os.Stderr, "-func filter matched 0 of %d methods\n", total)
				}
				vr.ContractsProbe = probeInconclusive
				vr.BodiesProbe = probeInconclusive
				vr.Backend = backendStatusFailed
				rep := buildJSONReport(input, target, vpr, t, paths, opts.strictAI, autoFold)
				vr.applyToJSONReport(&rep)
				return rep, vr.exitCode()
			}
			probeVpr = filtered
		}
		probeText, probes := vacuityProbeWithFacts(probeVpr, t.pureEmitted(), t.vacTypeFacts())
		probePath := strings.TrimSuffix(target, ".vpr") + ".vac.vpr"
		check(writeVpr(probePath, []byte(probeText)))
		bodyPath := strings.TrimSuffix(target, ".vpr") + ".body.vpr"
		// The probes and the proof are independent: start them together.
		// Each file is on disk first, as a later in-order run leaves it.
		pre := [][2]string{{filepath.Base(probePath), probeText}}
		if bt, _ := bodyProbe(probeVpr); bt != "" {
			check(writeVpr(bodyPath, []byte(bt)))
			pre = append(pre, [2]string{filepath.Base(bodyPath), bt})
		}
		if opts.verify && !profileMode && funcFilterFlag == "" && !isolateMode && !incrementalMode {
			pre = append(pre, [2]string{filepath.Base(target), vpr})
		}
		cleanupPrewarm := prewarmBackend(opts.z3dir, pre...)
		defer cleanupPrewarm() // no prover or memo entry outlives this run
		if cRC := reportVacuity(backendOutput(probePath, opts.z3dir), probes, preKind, nil); cRC != 0 {
			worst = max(worst, cRC)
			vr.ContractsProbe = probeVacuous
		}

		npifVac, npifN, npifWhy := npifVacuity(t, target, opts.z3dir, probeVpr)
		npifReport = func() int { return reportNopanicIf(t, npifVac, npifN, npifWhy) }
		body = bodyVacuity(probeVpr, func(text string) string {
			check(writeVpr(bodyPath, []byte(text)))
			return backendOutput(bodyPath, opts.z3dir)
		})
		if !opts.verify {
			bRC := reportBodyVacuity(t, body)
			nRC := npifReport()
			if bRC != 0 {
				vr.BodiesProbe = probeVacuous
			}
			if nRC != 0 {
				vr.ContractsProbe = probeVacuous
			}
			worst = max(worst, bRC, nRC)
			if !opts.structured {
				if line := t.nopanicReport(nil, false, false); line != "" {
					fmt.Println(line)
				}
			}
			rep := buildJSONReport(input, target, vpr, t, paths, opts.strictAI, autoFold)
			vr.applyToJSONReport(&rep)
			return rep, vr.exitCode()
		}
	}
	if opts.verify {
		var sc *cxScope
		if opts.counterexample {
			sc = cxScopeOf(paths)
		}
		rc, failed, blocked, diags, reproCases := runSiliconDetailed(target, input, vpr, opts.z3dir, len(t.emitted), len(t.dropped), sc, t.gnoLine, false, !opts.structured)
		reproPath := ""
		reproStatus := ""
		reproOutput := ""
		if opts.repro && len(reproCases) > 0 {
			if rp, rerr := writeReproFile(input, paths, reproCases); rerr == nil && rp != "" {
				reproPath = rp
				if opts.reproRun {
					reproStatus, reproOutput = runReproOnGnoVM(opts.gnoBin, paths, rp)
				}
				if !opts.structured {
					if reproStatus != "" {
						fmt.Printf("repro -> %s (%d test cases, gno test: %s)\n", rp, len(reproCases), reproStatus)
					} else {
						fmt.Printf("repro -> %s (%d test cases)\n", rp, len(reproCases))
					}
				}
			}
		}
		if opts.vacuity {
			var unread []string
			for _, m := range body.unread {
				if !failed[m] {
					unread = append(unread, m)
				}
			}
			body.unread = unread
			bRC := reportBodyVacuity(t, body)
			nRC := npifReport()
			if bRC != 0 {
				vr.BodiesProbe = probeVacuous
			}
			if nRC != 0 {
				vr.ContractsProbe = probeVacuous
			}
			worst = max(worst, bRC, nRC)
		}
		if rc == 0 {
			if len(t.emitted) == 0 {
				vr.Backend = backendStatusNothing
			} else {
				vr.Backend = backendStatusVerified
			}
		} else {
			vr.Backend = backendStatusFailed
		}
		vr.NopanicPremisesCount = len(t.nopanicStubPremises(failed, blocked))
		if !opts.structured {
			if line := vr.rangeLine(); line != "" {
				fmt.Println(line)
			}
			if gl := vr.gradeLine(); gl != "" {
				fmt.Println(gl)
			}
			if line := vr.textLine(); line != "" {
				fmt.Println(line)
			}
		}
		rep := buildJSONReport(input, target, vpr, t, paths, opts.strictAI, autoFold)
		vr.applyToJSONReport(&rep)
		rep.ReproFile = reproPath
		rep.ReproStatus = reproStatus
		rep.ReproOutput = reproOutput
		rep.Diagnostics = append(rep.Diagnostics, diags...)
		if !opts.structured && (opts.vacuity || !opts.gate) {
			if len(t.nopanicNames(failed, blocked)) > 0 && t.nopanicSmokeVerified(target, opts.z3dir, vpr) {
				fmt.Println("NOPANIC: none (encoding proves false)")
			} else if line := t.nopanicReport(failed, blocked, true); line != "" {
				fmt.Println(line)
			}
		}
		return rep, vr.exitCode()
	}
	rep := buildJSONReport(input, target, vpr, t, paths, opts.strictAI, autoFold)
	vr.applyToJSONReport(&rep)
	return rep, vr.exitCode()
}

// reportFilteredOrVerified projects the text verdict line through the single
// canonical verdictRecord (verdict.go).
func reportFilteredOrVerified(covered, dropped int, emitted []string, funcFilter string, safety, gate bool) {
	checked, seen := filteredMethodCounts(emitted, dropped, funcFilter)
	if len(emitted) == 0 {
		checked, seen = covered, covered+dropped
	}
	vr := verdictRecord{
		FunctionsSeen:    seen,
		FunctionsChecked: checked,
		FunctionsDropped: dropped,
		Filter:           filterScope(funcFilter, safety, gate),
		FuncFilter:       strings.TrimSpace(funcFilter),
		SafetyOnly:       safety,
		GateMode:         gate,
		Backend:          backendStatusVerified,
	}
	if line := vr.textLine(); line != "" {
		fmt.Println(line)
	}
}

// cxPaths, when set, are the sources a certificate's counterexamples are
// named from: -counterexample was given with -cert.
var cxPaths []string

// runSilicon shells out to the selected Viper backend. The verifier itself
// stays a black box; we only generate for it and translate its answers back.
// runSilicon reports what the backend said, and how much of the file the
// claim actually covers.
func runSilicon(vprPath, gnoPath, vpr, z3dir string, covered, dropped int, sc *cxScope, gnoLine map[string]int, say bool) (int, map[string]bool, bool) {
	rc, failed, blocked, _, _ := runSiliconDetailed(vprPath, gnoPath, vpr, z3dir, covered, dropped, sc, gnoLine, say, true)
	return rc, failed, blocked
}

func runSiliconDetailed(vprPath, gnoPath, vpr, z3dir string, covered, dropped int, sc *cxScope, gnoLine map[string]int, say, printText bool) (int, map[string]bool, bool, []jsonDiagnostic, []reproCase) {
	funcFilter := parseFuncFilter(funcFilterFlag)
	run := func(extra []string) siliconResult {
		switch {
		case profileMode:
			return runBackendProfiled(vprPath, vpr, z3dir, funcFilter, extra...)
		case len(funcFilter) > 0:
			return runBackendFiltered(vprPath, vpr, z3dir, funcFilter, extra...)
		case isolateMode:
			return runBackendIsolated(vprPath, vpr, z3dir, extra...)
		case incrementalMode:
			return runBackendIncremental(vprPath, vpr, z3dir, extra...)
		default:
			return backendRun(vprPath, z3dir, extra...)
		}
	}
	res := run(nil)
	text := res.text
	if backendVerified(res) {
		// "verified" on its own would be a lie when functions were dropped:
		// a file whose specifications do not translate drops every function
		// and then has nothing left to fail.
		if covered == 0 {
			if printText {
				fmt.Println("NOTHING VERIFIED: no function translated")
			}
			return 1, nil, false, []jsonDiagnostic{{File: gnoPath, Kind: "verification_failure", Message: "no function translated"}}, nil
		}
		if say && printText {
			reportFilteredOrVerified(covered, dropped, nil, funcFilterFlag, false, false)
		}
		return 0, nil, false, nil, nil
	}
	// Run Silicon's --exhaleMode 1 --counterexample resolved pass only when
	// verification actually failed (matching cert.go). This avoids Silicon
	// crashes on sequence slicing during passing proofs and keeps the cache
	// key shared; if the counterexample pass itself crashes, keep the original
	// failure diagnostics.
	if sc != nil && backendReported(text) && exceptionLine(text) == "" {
		if cxRes := run(cxArgs); backendReported(cxRes.text) && exceptionLine(cxRes.text) == "" {
			res = cxRes
			text = cxRes.text
		}
	}

	reported := backendReported(text)
	failed := failedMethods(text, vpr)
	lines := strings.Split(text, "\n")
	ranges := methodRanges(vpr)
	var diags []jsonDiagnostic
	var repros []reproCase
	for i, line := range lines {
		if strings.Contains(line, ".vpr@") {
			where := ""
			if sc != nil && !isViperWarningLine(line) {
				where = sc.whereFor(line, lines[i+1:], ranges)
				if rc, ok := extractReproCase(sc, vpr, line, lines[i+1:]); ok {
					repros = append(repros, rc)
				}
			}
			if !isViperWarningLine(line) {
				diags = append(diags, parseBackendError(gnoPath, vpr, line, where, gnoLine))
			}
			if printText {
				fmt.Println(mapBack(line, gnoPath, vpr, gnoLine))
				if where != "" {
					fmt.Println(where)
				}
			}
		}
	}
	// A crash beside some errors is still a crash: those errors are not all.
	if !reported || exceptionLine(text) != "" {
		faultMsg := backendFault(res)
		diags = append(diags, jsonDiagnostic{File: gnoPath, Kind: "fault", Message: faultMsg})
		if printText {
			// Silicon failed in a way we do not recognise -- a crash, a timeout, a
			// parse error without a position. Say so rather than going quiet.
			fmt.Println(faultMsg)
			fmt.Fprintln(os.Stderr, "verification did not report a result; the backend said:")
			lines := strings.Split(strings.TrimSpace(text), "\n")
			if len(lines) > 12 {
				lines = lines[len(lines)-12:]
			}
			for _, line := range lines {
				fmt.Fprintln(os.Stderr, "  "+line)
			}
		}
	}
	blocked := !reported || exceptionLine(text) != "" || unattributedFailure(text, vpr)
	return 1, failed, blocked, diags, repros
}

// isViperWarningLine reports whether a backend output line is a Viper/Silicon
// warning (e.g. "Type checker warning: ...", "warning: ...") rather than an
// error whose filename or method name happens to contain "warning".
func isViperWarningLine(line string) bool {
	low := strings.ToLower(strings.TrimSpace(line))
	return strings.HasPrefix(low, "warning:") ||
		strings.HasPrefix(low, "warning ") ||
		strings.HasPrefix(low, "[warning]") ||
		strings.Contains(low, " warning:")
}

// backendReported reports a backend run that gave at least one real result:
// a type-checker warning is not one, and counting it hid a timeout.
func backendReported(text string) bool {
	for _, line := range strings.Split(text, "\n") {
		if strings.Contains(line, ".vpr@") && !isViperWarningLine(line) {
			return true
		}
	}
	return false
}

// backendImage is the image reference the selected backend runs from.
func backendImage() string {
	if backend == "carbon" {
		return carbonImage
	}
	if localSolver {
		if d := localJarDigest(defaultSiliconJar()); d != "" {
			return d
		}
	}
	return image
}

// backendArgs builds the docker argument list for one run. Silicon and Carbon
// live in different images with different entry classes and Z3 paths; both
// still take the generated file at /work/<file>.
func backendArgs(vprPath, dir, z3dir string, extra ...string) []string {
	args := []string{"run", "--rm", "-v", dir + ":/work"}
	z3exe := "/usr/bin/z3"
	if z3dir != "" {
		abs, err := filepath.Abs(z3dir)
		check(err)
		args = append(args, "-v", abs+":/z3new:ro")
		z3exe = "/z3new/z3"
	}
	if backend == "carbon" {
		args = append(args, "--entrypoint", "java", carbonImage,
			"-Xss128m", "-cp", "/viper/backends/viperserver.jar", "viper.carbon.Carbon",
			"--boogieExe", "/viper/boogie/Binaries/Boogie", "--z3Exe", z3exe)
	} else {
		// The Silicon image ships Z3 4.16, which crashes on quantified-
		// permission proofs that 5.3.2 finishes in seconds. -z3 points at a
		// newer one.
		args = append(args, "--entrypoint", "java", image,
			"-Xss128m", "-cp", "/gobra/gobra.jar", "viper.silicon.SiliconRunner",
			"--logLevel", "ERROR", "--z3Exe", z3exe)
	}
	args = append(args, extra...)
	args = append(args, "/work/"+filepath.Base(vprPath))
	return args
}

// hasArg reports whether flag is already among the backend arguments.
func hasArg(args []string, flag string) bool {
	for _, a := range args {
		if a == flag {
			return true
		}
	}
	return false
}

// writeVpr writes generated Viper, refusing to follow a link: a checked repo
// could plant x.vpr as a link to any file the user can write.
func writeVpr(path string, data []byte) error {
	if fi, err := os.Lstat(path); err == nil && fi.Mode()&os.ModeSymlink != 0 && filepath.Dir(path) != "/dev" {
		return fmt.Errorf("%s is a link; remove it, or name another output with -o", path)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return err
	}
	wroteVpr.Store(path, string(data))
	return nil
}

// wroteVpr keeps the text this process wrote to each path: another run with the
// same -o may replace the file, or have it half written, before it is proved.
var wroteVpr sync.Map

// backendRun runs the selected backend over one file and hands back
// everything it said. The verifier stays a black box; we only generate for
// it and read its answers.
func backendRun(vprPath, z3dir string, extra ...string) siliconResult {
	var vpr []byte
	if text, ok := wroteVpr.Load(vprPath); ok {
		vpr = []byte(text.(string))
	} else {
		var err error
		vpr, err = os.ReadFile(vprPath)
		check(err)
	}
	r, hit, key := backendRunText(filepath.Base(vprPath), vpr, z3dir, extra...)
	if hit {
		fmt.Fprintf(cacheOut, "cache: verdict replayed (%s)\n", key[:12])
	}
	return r
}

// memoRun is a backend run in flight, or a prewarmed one not yet claimed:
// a request for the same key waits for it instead of starting another.
// valid is set only when backendRunKeyed returns normally; if the owner panics
// before returning, waiters see !valid and never mistake the zero siliconResult
// for a passing verification.
type memoRun struct {
	done  chan struct{}
	r     siliconResult
	hit   bool
	valid bool
}

var runMemo sync.Map // verdict key -> *memoRun

// prewarmBackend starts runs this process will ask for later, so they
// overlap; each is a file's basename and text. Entries are registered in
// runMemo synchronously before returning so callers never race ahead of the
// background goroutines, and the returned cleanup function waits for those
// goroutines and removes any unclaimed entries so nothing leaks across runs.
func prewarmBackend(z3dir string, files ...[2]string) func() {
	var wg sync.WaitGroup
	type entry struct {
		key string
		m   *memoRun
	}
	var owned []entry
	skipCache := noCache
	for _, f := range files {
		base, vpr := f[0], []byte(f[1])
		var extra []string
		if backend == "silicon" {
			extra = []string{"--exhaleMode", "1"}
		}
		in, cacheable := verdictKeyFor(backend, backendImage(), vpr, z3dir, extra)
		if !cacheable {
			continue
		}
		k := fmt.Sprintf("%s\x00%s\x00%t\x00%t", in.key, base, skipCache, in.warm)
		m := &memoRun{done: make(chan struct{})}
		if _, loaded := runMemo.LoadOrStore(k, m); loaded {
			continue
		}
		owned = append(owned, entry{key: k, m: m})
		wg.Add(1)
		go func(k string, in verdictInputs, skipCache bool, base string, vpr []byte, extra []string, m *memoRun) {
			defer wg.Done()
			defer func() {
				if rec := recover(); rec != nil {
					m.r = siliconResult{
						text: fmt.Sprintf("backend panicked during prewarm: %v\n", rec),
						code: 1,
					}
					m.valid = false
					runMemo.CompareAndDelete(k, m)
				}
				close(m.done)
			}()
			m.r, m.hit = backendRunKeyed(in, true, skipCache, base, vpr, z3dir, extra...)
			m.valid = true
		}(k, in, skipCache, base, vpr, extra, m)
	}
	return func() {
		wg.Wait()
		for _, e := range owned {
			runMemo.CompareAndDelete(e.key, e.m)
		}
	}
}

// backendRunText runs the backend over vpr, named base, and says whether the
// verdict was replayed from the cache and under which key. If a prewarmed or
// in-flight run for the same key is in runMemo, this waits for and claims it.
func backendRunText(base string, vpr []byte, z3dir string, extra ...string) (siliconResult, bool, string) {
	// Silicon needs the more complete exhale to split a share held over
	// possibly-equal cells; Carbon has no such option. cxArgs already has it.
	if backend == "silicon" && !hasArg(extra, "--exhaleMode") {
		extra = append([]string{"--exhaleMode", "1"}, extra...)
	}
	skipCache := noCache
	in, cacheable := verdictKeyFor(backend, backendImage(), vpr, z3dir, extra)
	if cacheable {
		k := fmt.Sprintf("%s\x00%s\x00%t\x00%t", in.key, base, skipCache, in.warm)
		m := &memoRun{done: make(chan struct{})}
		if prev, loaded := runMemo.LoadOrStore(k, m); loaded {
			p := prev.(*memoRun)
			<-p.done
			runMemo.CompareAndDelete(k, p)
			if !p.valid {
				r := p.r
				if r.code == 0 {
					r = siliconResult{text: "backend panicked before producing a verdict\n", code: 1}
				}
				return r, false, in.key
			}
			return p.r, p.hit, in.key
		}
		defer func() {
			runMemo.CompareAndDelete(k, m)
			close(m.done)
		}()
		m.r, m.hit = backendRunKeyed(in, cacheable, skipCache, base, vpr, z3dir, extra...)
		m.valid = true
		return m.r, m.hit, in.key
	}
	r, hit := backendRunKeyed(in, cacheable, skipCache, base, vpr, z3dir, extra...)
	return r, hit, in.key
}

func backendRunKeyed(in verdictInputs, cacheable, skipCache bool, base string, vpr []byte, z3dir string, extra ...string) (siliconResult, bool) {
	if cacheable && !skipCache {
		if r, hit := loadVerdict(in); hit {
			cacheHits.Add(1)
			r.z3 = z3dir
			return r, true
		}
		if cacheOnly {
			// The nightly's gate: an uncached verdict is not paid for here.
			fmt.Println("CACHE MISS: no stored verdict")
			os.Exit(3)
		}
	}

	if cacheable && !skipCache {
		if r, ok := roundTimeout(in.key); ok {
			r.z3 = z3dir
			return r, false
		}
	}
	// The prover gets a private copy of the very bytes the cache key hashes:
	// a link beside the input names another file inside the container.
	dir, err := os.MkdirTemp("", "gnoprove-run")
	check(err)
	defer os.RemoveAll(dir)
	vprPath := filepath.Join(dir, base)
	check(os.WriteFile(vprPath, vpr, 0o644))

	slot, release := acquireProverSlot()
	defer release()
	var r siliconResult
	if localSolver && warmMode && backend == "silicon" {
		r = runLocalWarm(slot, vprPath, vpr, z3dir, extra...)
	} else if localSolver && backend == "silicon" {
		r = runLocalSilicon(vprPath, z3dir, extra...)
	} else if warmMode && backend == "silicon" {
		r = runWarmSilicon(vprPath, vpr, z3dir, extra...)
	} else {
		args := backendArgs(vprPath, dir, z3dir, extra...)
		// A prover that cannot finish is a gap to report, not something to
		// wait out: the image's Z3 4.16 spent 52 minutes on one
		// quantified-permission probe before this limit existed, and what it
		// would have said at the end of it was "could not be read" anyway.
		r = runProver(args)
	}
	cacheRuns.Add(1)
	r.z3 = z3dir
	if cacheable && r.timedOut {
		noteRoundTimeout(in.key, r)
	}
	if cacheable && definiteResult(r) {
		storeVerdict(in, r)
	}
	return r, false
}

// backendOutput is everything the backend said, for callers that only read it.
func backendOutput(vprPath, z3dir string, extra ...string) string {
	return backendRun(vprPath, z3dir, extra...).text
}

// siliconLimit is how long one backend run may take, in awake time: Go's
// clock stops while macOS sleeps, and so does the Docker VM. GNOPROVE_TIMEOUT
// overrides it; a slower prover is a reason to wait longer, not to edit this.
func siliconLimit() time.Duration {
	if v := os.Getenv("GNOPROVE_TIMEOUT"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			return d
		}
	}
	return 10 * time.Minute
}

// translateLimit bounds the front-end. A translation is milliseconds; a
// package that does not finish has hit a bug (an unbounded pass), not a slow
// prover, so the limit is short and firing it is a report, not a longer wait.
// GNOPROVE_TRANSLATE_TIMEOUT overrides it.
func translateLimit() time.Duration {
	if v := os.Getenv("GNOPROVE_TRANSLATE_TIMEOUT"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			return d
		}
	}
	return 2 * time.Minute
}

var posRe = regexp.MustCompile(`\.vpr@(\d+)\.`)

// mapBack rewrites a Silicon position into a .gno one. The skeleton keeps a
// line table by matching the generated line back to the source text; a real
// front-end carries positions through the AST instead.
// gnoLine names the line of each Viper method's Gno declaration, so a
// common error is `file.gno:LINE`; a fit has no Gno line and falls back.
func mapBack(line, gnoPath, vpr string, gnoLine map[string]int) string {
	m := posRe.FindStringSubmatch(line)
	if m == nil {
		return line
	}
	n, err := strconv.Atoi(m[1])
	if err != nil {
		return line
	}
	generated := strings.Split(vpr, "\n")
	if n-1 < 0 || n-1 >= len(generated) {
		return line
	}
	// Every error names the Viper method it sits in, which is the Gno
	// function it is about: a fit has no Gno line of its own, an invariant
	// owed at a re-entering call names the method owing it, and a callee's
	// precondition failure names the caller whose argument did not fit.
	where := ""
	loc := gnoPath
	for _, r := range declRanges(vpr) {
		if r.start <= n && n <= r.end {
			where = "in " + r.name + ": "
			if ln := gnoLine[r.name]; ln > 0 {
				loc = fmt.Sprintf("%s:%d", gnoPath, ln)
			}
			break
		}
	}
	// A failed write check is the VM's panic at that write: name it.
	note := ""
	switch {
	case strings.Contains(generated[n-1], "// write check: ") && !strings.Contains(line, "warning"):
		note = " (the VM panics here: " + writeCheckMsg + ")"
	case strings.Contains(generated[n-1], "// cross: ") && !strings.Contains(line, "warning"):
		note = " (the VM panics here: cross: " + crossCheckMsg + ")"
	case strings.Contains(generated[n-1], "// banker: ") && !strings.Contains(line, "warning"):
		note = " (banker: " + bankerCheckMsg(generated[n-1]) + ")"
	case strings.Contains(generated[n-1], "// overflow") && !strings.Contains(line, "warning"):
		note = " (integer overflow/underflow)"
	}
	note += ownedNote(line, generated[n-1], vpr)
	return fmt.Sprintf("%s: %s%s%s\n    generated: %s",
		loc, where, humanizeViper(strings.TrimSpace(line)), note, strings.TrimSpace(generated[n-1]))
}

var (
	humanVprPosRe  = regexp.MustCompile(`\s*\([^()]*\.vpr@[^()]*\)`)
	humanGlobRe    = regexp.MustCompile(`\bglobals\(\)\.glob_([A-Za-z_][A-Za-z0-9_]*)`)
	humanMapLenRe  = regexp.MustCompile(`\|([A-Za-z_][A-Za-z0-9_]*)\.map_[A-Za-z0-9_]+\|`)
	humanSliceLen  = regexp.MustCompile(`\b([A-Za-z_][A-Za-z0-9_]*)\.slice_len\b`)
	humanSliceCap  = regexp.MustCompile(`\b([A-Za-z_][A-Za-z0-9_]*)\.slice_cap\b`)
	humanCellRe    = regexp.MustCompile(`\b([A-Za-z_][A-Za-z0-9_]*)_c\.ptr_[A-Za-z0-9_]+\b`)
	humanStructFld = regexp.MustCompile(`\b([A-Za-z_][A-Za-z0-9_]*)\.[A-Z][A-Za-z0-9]*_([A-Za-z_][A-Za-z0-9_]*)\b`)
	humanIntBound  = regexp.MustCompile(`\bin([IU])(8|16|32|64)\(`)
	humanRes0Re    = regexp.MustCompile(`\bres0\b`)
	humanResNRe    = regexp.MustCompile(`\bres([1-9]\d*)\b`)
	humanLocalRe   = regexp.MustCompile(`\b([A-Za-z_][A-Za-z0-9_]*)_l\b`)
)

// humanizeViper rewrites internal Viper identifiers in a Silicon/Carbon error
// message back into readable Gno names while preserving the error structure.
func humanizeViper(msg string) string {
	s := humanVprPosRe.ReplaceAllString(msg, "")
	s = humanGlobRe.ReplaceAllStringFunc(s, func(m string) string {
		sub := humanGlobRe.FindStringSubmatch(m)[1]
		return strings.TrimSuffix(sub, "_g")
	})
	s = humanMapLenRe.ReplaceAllString(s, "len($1)")
	s = humanSliceLen.ReplaceAllString(s, "len($1)")
	s = humanSliceCap.ReplaceAllString(s, "cap($1)")
	s = humanCellRe.ReplaceAllString(s, "$1")
	s = humanStructFld.ReplaceAllString(s, "$1.$2")
	s = humanIntBound.ReplaceAllStringFunc(s, func(m string) string {
		sub := humanIntBound.FindStringSubmatch(m)
		if sub[1] == "U" {
			return "uint" + sub[2] + " bounds("
		}
		return "int" + sub[2] + " bounds("
	})
	s = humanRes0Re.ReplaceAllString(s, "result")
	s = humanResNRe.ReplaceAllString(s, "result$1")
	s = humanLocalRe.ReplaceAllString(s, "$1")
	return strings.TrimSpace(s)
}

// bankerCheckMsg is the VM panic a `// banker: ` note names, for mapBack.
func bankerCheckMsg(src string) string {
	if i := strings.Index(src, "// banker: "); i >= 0 {
		return strings.TrimSpace(src[i+len("// banker: "):])
	}
	return ""
}

// inputFiles is the one file named, or every .gno in the directory named.
// A package is the unit a developer works in, so a directory verifies as a
// whole rather than a file at a time.
func inputFiles(input string) ([]string, error) {
	info, err := os.Stat(input)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return []string{input}, nil
	}
	entries, err := os.ReadDir(input)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".gno") || strings.HasSuffix(name, "_test.gno") {
			continue
		}
		out = append(out, filepath.Join(input, name))
	}
	sort.Strings(out)
	return out, nil
}

// certArgs is the flags this run was actually given. A certificate that
// hides -partial claims a coverage the run did not have.
func certArgs() []string {
	var out []string
	flag.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "cert", "pkgpath", "o", "report", "errors", "counterexample", "z3", "output-json", "quiet":
			return // where output and tools live says nothing about the claim
		}
		out = append(out, "-"+f.Name+"="+f.Value.String())
	})
	sort.Strings(out)
	return out
}

// vprTarget is where the generated Viper goes: beside a single file, or
// named after the directory when a whole package was translated.
func vprTarget(out, input string, paths []string) string {
	if out != "" {
		if len(paths) == 1 && !strings.HasSuffix(out, ".vpr") {
			return filepath.Join(out, strings.TrimSuffix(filepath.Base(input), filepath.Ext(input))+".vpr")
		}
		return out
	}
	if len(paths) > 1 {
		return filepath.Join(input, filepath.Base(input)+".vpr")
	}
	return strings.TrimSuffix(input, filepath.Ext(input)) + ".vpr"
}

func check(err error) {
	if err != nil {
		fatal("%v", err)
	}
}

func fatal(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(1)
}

// runRealmsExposedOnly is -realms -exposed-only: it stops after the points-to
// and exposure passes, so a realm whose invariant would be refused still gets
// its EXPOSED line. No Viper is written and no invariant refusal is printed.
func runRealmsExposedOnly(dir string) int {
	paths, err := loadRealms(dir)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	for _, p := range paths {
		src, _ := os.ReadFile(p)
		realm := realmPathOf(p, src)
		fmt.Printf("== realm %s (%s)\n", realm, p)
		_, t, err := translatePackage([]string{p}, false)
		if err != nil {
			fmt.Printf("UNTRANSLATED %s: %v\n", realm, err)
			continue
		}
		if line := t.exposedLine(); line != "" {
			fmt.Println(line)
		}
	}
	return 0
}

// runSilicon runs the prover in a named container and kills the container,
// not just the client, when the limit is reached. exec.CommandContext kills
// the `docker run` process; `--rm` detaches the container's life from it, so
// a timed-out prover kept a core at 100% and 6GB of a 7.75GB machine, and
// the next file in a corpus measure waited on it. One orphan stalled a run
// for over an hour today.
func dockerSilicon(args []string) (string, bool) {
	r := runDocker(args)
	return r.text, r.timedOut
}

// siliconResult is one backend run: everything it printed, its stderr on its
// own, and how it ended.
type siliconResult struct {
	text, stderr string
	code         int
	timedOut     bool
	z3           string // the -z3 directory; empty for the image's own Z3
}

// backendSuccessLine matches only the backend's own anchored final summary line
// on a clean verification, never a substring inside a message quoting user names.
var backendSuccessLine = regexp.MustCompile(
	`^(?i)(?:(?:silicon|carbon) finished verification successfully(?:\s+in\s+\S+)?|verification completed successfully)\.?$`,
)

// backendSummaryVerified reports whether text ends with a clean backend
// verification summary line and contains no prover exception or error count.
func backendSummaryVerified(text string) bool {
	if exceptionLine(text) != "" {
		return false
	}
	if m := backendFoundRe.FindStringSubmatch(text); m != nil {
		if n, err := strconv.Atoi(m[1]); err != nil || n > 0 {
			return false
		}
	}
	var last string
	for _, line := range strings.Split(text, "\n") {
		if s := strings.TrimSpace(line); s != "" {
			last = s
		}
	}
	return last != "" && backendSuccessLine.MatchString(last)
}

// backendVerified is the single source of truth for whether a backend run
// succeeded: exit status 0, not timed out, and ending with the backend's own
// clean verification summary line.
func backendVerified(r siliconResult) bool {
	return r.code == 0 && !r.timedOut && backendSummaryVerified(r.text)
}

// backendFault says how a run that produced no verdict ended.
func backendFault(r siliconResult) string {
	first := "(nothing on stderr)"
	for _, line := range strings.Split(r.stderr, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			first = line
			break
		}
	}
	switch {
	case exceptionLine(r.text) != "":
		which := "the image's Z3 crashed; -z3 points at a newer one"
		if r.z3 != "" {
			which = "the Z3 in " + r.z3 + " (given by -z3) crashed"
		}
		return fmt.Sprintf("refused by the backend: its prover crashed, so this file has no result (%s): %s", which, exceptionLine(r.text))
	case r.timedOut:
		return fmt.Sprintf("backend timed out after %s with no verdict; first stderr line: %s", siliconLimit(), first)
	case r.code != 0:
		return fmt.Sprintf("backend crashed: the backend exited with status %d and reported no error; first stderr line: %s", r.code, first)
	default:
		return fmt.Sprintf("backend exited 0 with no verdict; first stderr line: %s", first)
	}
}

// siliconThrew is how Silicon logs a method it gave up on: its prover died.
const siliconThrew = "An exception was thrown while verifying"

// exceptionLine is the first line where Silicon says it threw, or "".
func exceptionLine(text string) string {
	for _, line := range strings.Split(text, "\n") {
		if strings.Contains(line, siliconThrew) || strings.Contains(line, "Interaction with prover yielded null") {
			if i := strings.Index(line, siliconThrew); i >= 0 {
				line = line[i:]
			}
			return strings.TrimSpace(line)
		}
	}
	return ""
}

// crashGrace is how long Silicon may run on after a prover crash: it
// sometimes finishes, and sometimes waits on the dead prover until the limit.
const crashGrace = time.Minute

// throwWatch closes threw the first time Silicon's output says it threw.
type throwWatch struct {
	mu    *sync.Mutex
	buf   *bytes.Buffer
	threw chan struct{}
	once  *sync.Once
}

func (w throwWatch) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	n, err := w.buf.Write(p)
	all := w.buf.Bytes()
	if tail := len(p) + len(siliconThrew); len(all) > tail {
		all = all[len(all)-tail:]
	}
	if bytes.Contains(all, []byte(siliconThrew)) {
		w.once.Do(func() { close(w.threw) })
	}
	return n, err
}

// lockedBuffer lets stdout and stderr, copied on two goroutines, share one log.
type lockedBuffer struct {
	mu  *sync.Mutex
	buf *bytes.Buffer
}

func (l lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

func runDocker(args []string) siliconResult {
	name := fmt.Sprintf("gnoprove-%d", time.Now().UnixNano())
	// Pin the image's platform so Docker's mismatch warning on arm64 hosts is
	// not the first stderr line a backend fault reports.
	args = append([]string{args[0], "--name", name, "--platform", "linux/amd64"}, args[1:]...)
	ctx, cancel := context.WithTimeout(context.Background(), siliconLimit())
	defer cancel()
	cmd := exec.CommandContext(ctx, "docker", args...)
	// The limit did nothing on its own. CombinedOutput waits for the output
	// pipe to close, the container holds its write end, and `docker kill`
	// -- the thing that closes it -- only ran after that wait returned. One
	// file held 7.2GB of this machine for an hour and the measure sat
	// behind it. Kill the container the moment the deadline passes, and
	// bound the wait on the pipe whatever happens.
	cmd.WaitDelay = 15 * time.Second
	threw := make(chan struct{})
	go func() {
		select {
		case <-threw:
			select {
			case <-time.After(crashGrace):
				_ = exec.Command("docker", "kill", name).Run()
			case <-ctx.Done():
			}
		case <-ctx.Done():
		}
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			_ = exec.Command("docker", "kill", name).Run()
		}
	}()
	var mu sync.Mutex
	var all, stderr bytes.Buffer
	watch := throwWatch{&mu, &all, threw, &sync.Once{}}
	cmd.Stdout = watch
	cmd.Stderr = io.MultiWriter(watch, &stderr)
	err := cmd.Run()
	cancel() // stops the watcher once the run is over
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		// A client killed between create and start leaves the container
		// unkillable by the watcher's `docker kill`; remove it in any state.
		_ = exec.Command("docker", "rm", "-f", name).Run()
	}
	r := siliconResult{text: all.String(), stderr: stderr.String()}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		r.code = exit.ExitCode()
	} else if err != nil {
		r.code, r.stderr = -1, err.Error()+"\n"+r.stderr
	}
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		r.text += "\nInteraction with prover timed out after " + siliconLimit().String() + "\n"
		r.timedOut = true
	}
	return r
}

// markPanicFits notes each fit whose function can panic: the fit is
// discharged on that path, so it does not say the function is total.
func markPanicFits(bindings []string, vpr string) []string {
	p := panicking(vpr)
	out := make([]string, len(bindings))
	for i, b := range bindings {
		out[i] = b
		if w := strings.Fields(b); len(w) == 5 && strings.HasPrefix(w[0], "fit_") && (p[w[0]] || p[w[2]]) {
			out[i] += ": checked (a panic path proves nothing)"
		}
	}
	return out
}

// runPremisesLine is the PREMISES line split the way the certificate is.
func runPremisesLine(t *translator) string {
	untested, tested := splitPremises(t.premises, t.oracleChecked)
	untested = filterOutLean(untested, t.leanChecked)
	return premisesLineAll(t.leanChecked, t.leanCheckedLvl, tested, untested)
}

// requiresLine is REQUIRES: each entry's preconditions beyond permission.
func requiresLine(rs []certRequire) string {
	if len(rs) == 0 {
		return ""
	}
	parts := make([]string, len(rs))
	for i, r := range rs {
		parts[i] = r.Func + ": " + r.Clause
	}
	return "REQUIRES (what a caller owes before each entry): " + strings.Join(parts, "; ")
}

// invariantHead is the INVARIANT line's parenthesis; for an excerpt it
// says which share of the on-chain package's entries owe the invariant.
func invariantHead(paths, proved []string) string {
	head := "init owes it when package initialization ends, and every exported entry point and every function that escapes owes it on exit, so it holds between transactions"
	cov, all := excerptCoverage(paths, proved)
	if cov == "" {
		return head
	}
	if !all {
		head += " for the covered entries"
	}
	return head + "; coverage: " + cov
}

// reportFaults prints each structural fault and the closing line to w, and
// reports whether the generated file failed its own check.
func reportFaults(vpr string, w io.Writer) bool {
	return reportFaultList(selfCheck(vpr), w)
}

func reportFaultList(faults []string, w io.Writer) bool {
	for _, fault := range faults {
		fmt.Fprintf(w, "INTERNAL: the generated file %s\n", fault)
	}
	if len(faults) > 0 {
		fmt.Fprintln(w, "gnoprove: the generated file failed its own structural check, so it is not verified")
		return true
	}
	return false
}
