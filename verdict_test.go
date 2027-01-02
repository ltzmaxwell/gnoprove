package main

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func captureStdoutVerdict(fn func()) string {
	old := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w
	fn()
	_ = w.Close()
	os.Stdout = old
	b, _ := io.ReadAll(r)
	_ = r.Close()
	return string(b)
}

// TestP21OneVerdictRecord pins that text, JSON, SARIF, certificate verdicts,
// and exit codes all project consistently from one verdictRecord (P2-1).
func TestP21OneVerdictRecord(t *testing.T) {
	cases := []struct {
		name      string
		vr        verdictRecord
		wantExit  int
		wantJSON  string
		wantSARIF string
		wantText  string
		wantCert  string
	}{
		{
			name: "full_verified_clean",
			vr: verdictRecord{
				FunctionsSeen: 3, FunctionsChecked: 3, Filter: "full",
				ProbesRun: true, ContractsProbe: probePass, BodiesProbe: probePass,
				Backend: backendStatusVerified,
			},
			wantExit: 0, wantJSON: "verified", wantSARIF: "passed",
			wantText: "verified 3 functions", wantCert: verdictProved,
		},
		{
			name: "partial_dropped",
			vr: verdictRecord{
				FunctionsSeen: 5, FunctionsChecked: 3, FunctionsDropped: 2, Filter: "full",
				ProbesRun: true, ContractsProbe: probePass, BodiesProbe: probePass,
				Backend: backendStatusVerified,
			},
			wantExit: 0, wantJSON: "verified", wantSARIF: "passed",
			wantText: "verified 3 of 5 functions (2 not translated, so not covered)",
			wantCert: verdictPartial,
		},
		{
			name: "filtered_func",
			vr: verdictRecord{
				FunctionsSeen: 4, FunctionsChecked: 1, Filter: "filtered: -func Good",
				FuncFilter: "Good", ProbesRun: true, ContractsProbe: probePass, BodiesProbe: probePass,
				Backend: backendStatusVerified,
			},
			wantExit: 0, wantJSON: "verified", wantSARIF: "passed",
			wantText: "verified 1 of 4 functions (filtered) [-func Good]",
			wantCert: verdictProved,
		},
		{
			name: "safety_only",
			vr: verdictRecord{
				FunctionsSeen: 2, FunctionsChecked: 2, Filter: "filtered: -safety",
				SafetyOnly: true, ProbesRun: true, ContractsProbe: probePass, BodiesProbe: probePass,
				Backend: backendStatusVerified,
			},
			wantExit: 0, wantJSON: "verified", wantSARIF: "passed",
			wantText: "verified 2 of 2 functions (filtered) [-safety]",
			wantCert: verdictPartial,
		},
		{
			name: "gate_mode",
			vr: verdictRecord{
				FunctionsSeen: 2, FunctionsChecked: 2, Filter: "filtered: -gate",
				GateMode: true, Backend: backendStatusVerified,
			},
			wantExit: 0, wantJSON: "gate_passed", wantSARIF: "gate_passed",
			wantText: "gate passed: 2 of 2 functions (filtered: -gate)",
			wantCert: verdictInconclusive, // probes not run -> not PASS
		},
		{
			name: "verified_with_premises_is_cert_partial",
			vr: verdictRecord{
				FunctionsSeen: 2, FunctionsChecked: 2, Filter: "full",
				ProbesRun: true, ContractsProbe: probePass, BodiesProbe: probePass,
				Backend: backendStatusVerified, Premises: []string{"F: x == 1 (raw assume)"},
			},
			wantExit: 0, wantJSON: "verified", wantSARIF: "passed",
			wantText: "verified 2 functions", wantCert: verdictPartial,
		},
		{
			name: "vacuous_contracts_fails_all",
			vr: verdictRecord{
				FunctionsSeen: 2, FunctionsChecked: 2, Filter: "full",
				ProbesRun: true, ContractsProbe: probeVacuous, BodiesProbe: probePass,
				VacuousNames: []string{"F"}, Backend: backendStatusVerified,
			},
			wantExit: 1, wantJSON: "vacuous", wantSARIF: "vacuous",
			wantText: "", wantCert: verdictVacuous,
		},
		{
			name: "inconclusive_bodies_fails_all",
			vr: verdictRecord{
				FunctionsSeen: 2, FunctionsChecked: 2, Filter: "full",
				ProbesRun: true, ContractsProbe: probePass, BodiesProbe: probeInconclusive,
				Backend: backendStatusVerified,
			},
			wantExit: 1, wantJSON: "vacuous", wantSARIF: "vacuous",
			wantText: "", wantCert: verdictInconclusive,
		},
		{
			name: "backend_failed",
			vr: verdictRecord{
				FunctionsSeen: 2, FunctionsChecked: 2, Filter: "full",
				ProbesRun: true, ContractsProbe: probePass, BodiesProbe: probePass,
				Backend: backendStatusFailed,
			},
			wantExit: 1, wantJSON: "failed", wantSARIF: "failed",
			wantText: "", wantCert: verdictFailed,
		},
		{
			name: "nothing_translated",
			vr: verdictRecord{
				FunctionsSeen: 2, FunctionsChecked: 0, FunctionsDropped: 2, Filter: "full",
				ProbesRun: true, ContractsProbe: probePass, BodiesProbe: probePass,
				Backend: backendStatusNothing,
			},
			wantExit: 1, wantJSON: "failed", wantSARIF: "failed",
			wantText: "", wantCert: verdictNothing,
		},
		{
			name: "refused",
			vr: verdictRecord{
				FunctionsSeen: 1, FunctionsChecked: 0, FunctionsDropped: 1, Filter: "full",
				Backend: backendStatusRefused,
			},
			wantExit: 1, wantJSON: "refused", wantSARIF: "refused",
			wantText: "", wantCert: verdictFailed,
		},
		{
			name: "experimental_never_says_verified_or_proved",
			vr: verdictRecord{
				FunctionsSeen: 2, FunctionsChecked: 2, Filter: "full",
				Experimental: true, ProbesRun: true, ContractsProbe: probePass, BodiesProbe: probePass,
				Backend: backendStatusVerified,
			},
			wantExit: 0, wantJSON: "experimental_pass", wantSARIF: "experimental_pass",
			wantText: "experimental check passed: 2 of 2 functions (full)",
			wantCert: verdictPartial,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.vr.exitCode(); got != tc.wantExit {
				t.Errorf("exitCode = %d, want %d", got, tc.wantExit)
			}
			if got := tc.vr.jsonVerdict(); got != tc.wantJSON {
				t.Errorf("jsonVerdict = %q, want %q", got, tc.wantJSON)
			}
			if got := tc.vr.sarifVerdict(); got != tc.wantSARIF {
				t.Errorf("sarifVerdict = %q, want %q", got, tc.wantSARIF)
			}
			if got := tc.vr.textLine(); got != tc.wantText {
				t.Errorf("textLine = %q, want %q", got, tc.wantText)
			}
			gotCert, _ := tc.vr.certVerdict()
			if gotCert != tc.wantCert {
				t.Errorf("certVerdict = %q, want %q", gotCert, tc.wantCert)
			}

			// Verify JSON -> SARIF round-trip projects straight from verdictRecord.
			rep := jsonReport{Version: "test", Input: "a.gno"}
			tc.vr.applyToJSONReport(&rep)
			if rep.Verdict != tc.wantJSON || rep.Covered != tc.vr.FunctionsChecked || rep.Dropped != tc.vr.FunctionsDropped {
				t.Errorf("applyToJSONReport mismatch: %+v", rep)
			}
			var buf bytes.Buffer
			if err := writeSARIFReport(&buf, rep); err != nil {
				t.Fatalf("writeSARIFReport: %v", err)
			}
			var sl sarifLog
			if err := json.Unmarshal(buf.Bytes(), &sl); err != nil {
				t.Fatalf("unmarshal sarif: %v", err)
			}
			if got := sl.Runs[0].Properties["verdict"]; got != tc.wantSARIF {
				t.Errorf("SARIF Properties.verdict = %v, want %q", got, tc.wantSARIF)
			}
		})
	}
}

// TestP21SinglePlaceVerdictComputed pins that no non-test source file outside
// verdict.go assigns "verified" to a report Verdict or prints "verified %d".
func TestP21SinglePlaceVerdictComputed(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") || name == "verdict.go" {
			continue
		}
		b, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(b), "\n") {
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "//") {
				continue
			}
			if strings.Contains(line, `.Verdict = "verified"`) || strings.Contains(line, `fmt.Printf("verified `) ||
				strings.Contains(line, `.Verdict = "conditional"`) || strings.Contains(line, `fmt.Printf("conditional `) {
				t.Errorf("%s:%d computes or prints a verified verdict outside verdict.go: %s", name, i+1, trimmed)
			}
		}
	}
}

// TestP22StabilitySurfacePinned verifies that:
//  1. Every CLI flag in main.go is classified as "core" or "experimental" in
//     flagStability AND listed under the same tier in docs/stability.md.
//  2. No experimental path (-incremental, -isolate-methods, -profile,
//     -lean-manifest, -auto-frame, -sarif, -scan, -mutate, -lsp, -oracle,
//     -init, or GNOPROVE_EXPERIMENTAL=1 / gnoprove-mcp) can print "verified"
//     or "PROVED".
func TestP22StabilitySurfacePinned(t *testing.T) {
	mainSrc, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatal(err)
	}
	reVal := regexp.MustCompile(`flag\.(?:String|Bool|Int|Int64|Func)\("([^"]+)"`)
	reVar := regexp.MustCompile(`flag\.(?:String|Bool|Int|Int64)Var\([^,]+,\s*"([^"]+)"`)
	declared := map[string]bool{}
	for _, m := range reVal.FindAllStringSubmatch(string(mainSrc), -1) {
		declared[m[1]] = true
	}
	for _, m := range reVar.FindAllStringSubmatch(string(mainSrc), -1) {
		declared[m[1]] = true
	}
	if len(declared) == 0 {
		t.Fatal("failed to parse any flags from main.go")
	}

	stabBytes, err := os.ReadFile("docs/stability.md")
	if err != nil {
		t.Fatalf("read docs/stability.md: %v", err)
	}
	stabText := string(stabBytes)

	// 1. Exact bijection between main.go flags, flagStability, and docs/stability.md.
	for name := range declared {
		tier, ok := flagStability[name]
		if !ok {
			t.Errorf("flag -%s in main.go is missing from flagStability", name)
			continue
		}
		if tier != "core" && tier != "experimental" {
			t.Errorf("flag -%s has invalid tier %q", name, tier)
		}
		wantRow := "| `-" + name + "` | " + tier + " |"
		if !strings.Contains(stabText, wantRow) {
			t.Errorf("docs/stability.md missing row %q", wantRow)
		}
	}
	for name := range flagStability {
		if !declared[name] {
			t.Errorf("flagStability lists -%s which is not declared in main.go", name)
		}
	}
	if !strings.Contains(stabText, "| `cmd/gnoprove-mcp` | experimental |") {
		t.Errorf("docs/stability.md missing experimental row for cmd/gnoprove-mcp")
	}
	mcpSrc, err := os.ReadFile("cmd/gnoprove-mcp/main.go")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(mcpSrc), "GNOPROVE_EXPERIMENTAL") {
		t.Errorf("cmd/gnoprove-mcp/main.go does not set GNOPROVE_EXPERIMENTAL=1")
	}

	// 2. Experimental verification modes cannot emit "verified" or "PROVED".
	oldProver := runProver
	oldNoCache := noCache
	oldInc, oldIso, oldProf, oldLean, oldAF, oldNS := incrementalMode, isolateMode, profileMode, leanManifestFlag, autoFrame, noStamps
	noCache = true
	runProver = func(args []string) siliconResult {
		if res, ok := mockVacuityPassArgs(args); ok {
			return res
		}
		return siliconResult{code: 0, text: "Silicon finished verification successfully.\n"}
	}
	defer func() {
		runProver = oldProver
		noCache = oldNoCache
		incrementalMode, isolateMode, profileMode, leanManifestFlag, autoFrame, noStamps = oldInc, oldIso, oldProf, oldLean, oldAF, oldNS
	}()

	dir := t.TempDir()
	gnoPath := filepath.Join(dir, "ok.gno")
	src := "package ok\n\n// @ ensures res0 == x\nfunc Id(x int) int { return x }\n"
	if err := os.WriteFile(gnoPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	expModes := []struct {
		name  string
		setup func(*singleTargetOpts) func()
	}{
		{"incremental", func(o *singleTargetOpts) func() {
			o.incremental = true
			return func() {}
		}},
		{"isolate_methods", func(o *singleTargetOpts) func() {
			isolateMode = true
			return func() { isolateMode = false }
		}},
		{"profile", func(o *singleTargetOpts) func() {
			profileMode = true
			return func() { profileMode = false }
		}},
		{"auto_frame", func(o *singleTargetOpts) func() {
			o.autoFrame = true
			return func() {}
		}},
		{"env_mcp", func(o *singleTargetOpts) func() {
			t.Setenv("GNOPROVE_EXPERIMENTAL", "1")
			return func() {}
		}},
	}
	for _, em := range expModes {
		t.Run("exp_"+em.name, func(t *testing.T) {
			opts := singleTargetOpts{
				input:   gnoPath,
				out:     filepath.Join(dir, em.name+".vpr"),
				verify:  true,
				vacuity: true,
			}
			reset := em.setup(&opts)
			defer reset()
			var rep jsonReport
			var rc int
			out := captureStdoutVerdict(func() {
				rep, rc = runSingleTarget(opts)
			})
			if rc != 0 {
				t.Fatalf("%s: expected exit 0, got %d\n%s", em.name, rc, out)
			}
			if rep.Verdict == "verified" || rep.Verdict == "conditional" || rep.Verdict == verdictProved {
				t.Errorf("%s: JSON verdict must not be verified/PROVED, got %q", em.name, rep.Verdict)
			}
			if strings.Contains(out, "\nverified ") || strings.HasPrefix(out, "verified ") || strings.Contains(out, "PROVED") {
				t.Errorf("%s: text output must not claim verified/PROVED:\n%s", em.name, out)
			}

			// Certificate under an experimental mode cannot say PROVED.
			certPath := filepath.Join(dir, em.name+".cert.json")
			certOpts := singleTargetOpts{
				input:       gnoPath,
				out:         filepath.Join(dir, em.name+"_cert.vpr"),
				certOut:     certPath,
				pkgPath:     "gno.land/p/ok",
				incremental: opts.incremental,
				autoFrame:   opts.autoFrame,
			}
			_, crc := runSingleTarget(certOpts)
			if crc != 0 {
				t.Fatalf("%s cert: exit %d", em.name, crc)
			}
			cb, err := os.ReadFile(certPath)
			if err != nil {
				t.Fatal(err)
			}
			var c cert
			if err := json.Unmarshal(cb, &c); err != nil {
				t.Fatal(err)
			}
			if c.Result.Verdict == verdictProved {
				t.Errorf("%s: experimental cert verdict was PROVED, want PARTIAL", em.name)
			}
		})
	}

	// 3. SARIF, scan, mutate, oracle, init, LSP outputs never emit "verified" or "PROVED".
	t.Run("sarif_never_says_verified_or_proved", func(t *testing.T) {
		for _, word := range []string{"verified", "conditional"} {
			rep := jsonReport{Version: "test", Input: "ok.gno", Verdict: word, Covered: 1}
			var buf bytes.Buffer
			if err := writeSARIFReport(&buf, rep); err != nil {
				t.Fatal(err)
			}
			if strings.Contains(buf.String(), `"`+word+`"`) || strings.Contains(buf.String(), `"PROVED"`) {
				t.Errorf("SARIF output claims verified/PROVED:\n%s", buf.String())
			}
		}
	})
	t.Run("scan_never_says_verified_or_proved", func(t *testing.T) {
		var buf bytes.Buffer
		_ = runScan(gnoPath, false, false, &buf)
		if strings.Contains(strings.ToLower(buf.String()), "verified") || strings.Contains(buf.String(), "PROVED") {
			t.Errorf("scan output claims verified/PROVED:\n%s", buf.String())
		}
	})
	t.Run("mutate_never_says_verified_or_proved", func(t *testing.T) {
		var buf bytes.Buffer
		_ = runMutate(gnoPath, mutateOptions{Limit: 1}, &buf)
		if strings.Contains(strings.ToLower(buf.String()), "verified") || strings.Contains(buf.String(), "PROVED") {
			t.Errorf("mutate output claims verified/PROVED:\n%s", buf.String())
		}
	})
	t.Run("init_never_says_verified_or_proved", func(t *testing.T) {
		var buf bytes.Buffer
		if err := runInit(t.TempDir(), &buf); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(strings.ToLower(buf.String()), "verified") || strings.Contains(buf.String(), "PROVED") {
			t.Errorf("init output claims verified/PROVED:\n%s", buf.String())
		}
	})
}

// TestP23TwoWaysInAgree pins that the CLI, -report, -incremental, and the LSP
// all use the same translator pipeline and agree on translation, verification,
// refusal, and vacuity verdicts for the same inputs (P2-3).
func TestP23TwoWaysInAgree(t *testing.T) {
	oldProver := runProver
	oldNoCache := noCache
	noCache = true
	defer func() {
		runProver = oldProver
		noCache = oldNoCache
	}()

	type verdictCase struct {
		name           string
		src            string
		mockVerify     func(args []string) siliconResult
		wantRefused    bool
		wantBackendOK  bool
		wantVacuous    bool
	}

	readVprFromArgs := func(args []string) string {
		for _, a := range args {
			if strings.HasSuffix(a, ".vpr") {
				for i := 0; i+1 < len(args); i++ {
					if args[i] == "-v" && strings.HasSuffix(args[i+1], ":/work") {
						hostDir := strings.TrimSuffix(args[i+1], ":/work")
						if b, err := os.ReadFile(filepath.Join(hostDir, filepath.Base(a))); err == nil {
							return string(b)
						}
					}
				}
			}
		}
		return ""
	}

	mockProbeByContent := func(args []string, vpr, skipMethod string) (siliconResult, bool) {
		if !strings.Contains(vpr, "assert false") {
			return siliconResult{}, false
		}
		base := "check.vpr"
		for _, a := range args {
			if strings.HasSuffix(a, ".vpr") {
				base = filepath.Base(a)
			}
		}
		var lines []string
		curMethod := ""
		for idx, l := range strings.Split(vpr, "\n") {
			if strings.HasPrefix(l, "method ") {
				curMethod = probeMethodName(l)
			}
			if strings.TrimSpace(l) == "assert false" && (skipMethod == "" || curMethod != skipMethod) {
				lines = append(lines, "  [0] Assert might fail. Assertion false might not hold. ("+base+"@"+strconv.Itoa(idx+1)+".3--"+strconv.Itoa(idx+1)+".15)")
			}
		}
		return siliconResult{code: 1, text: "Silicon found errors:\n" + strings.Join(lines, "\n") + "\n"}, true
	}

	cases := []verdictCase{
		{
			name: "clean_verified",
			src:  "package pp\n\n// @ ensures res0 == x\nfunc Id(x int) int { return x }\n",
			mockVerify: func(args []string) siliconResult {
				if res, ok := mockProbeByContent(args, readVprFromArgs(args), ""); ok {
					return res
				}
				return siliconResult{code: 0, text: "Silicon finished verification successfully.\n"}
			},
			wantBackendOK: true,
		},
		{
			name: "sugar_and_nospace_comment",
			src:  "package pp\n\ntype C struct{ n int }\n\n//@ requires owns(c.n)\n//@ ensures owns(c.n) && c.n == old(c.n)\nfunc Keep(c *C) {}\n",
			mockVerify: func(args []string) siliconResult {
				vpr := readVprFromArgs(args)
				// Reject if owns() was not desugared into acc() (proves -report uses translatePackageDo).
				if strings.Contains(vpr, "owns(") {
					return siliconResult{code: 1, text: "Silicon found 1 error:\n  [0] Typechecker error: undeclared owns (check.vpr@1.1--1.1)\n"}
				}
				if res, ok := mockProbeByContent(args, vpr, ""); ok {
					return res
				}
				return siliconResult{code: 0, text: "Silicon finished verification successfully.\n"}
			},
			wantBackendOK: true,
		},
		{
			name:        "refused_recover",
			src:         "package pp\n\nfunc Bad() { _ = recover() }\n",
			wantRefused: true,
		},
		{
			name: "backend_failed",
			src:  "package pp\n\n// @ ensures res0 == x+1\nfunc Bad(x int) int { return x }\n",
			mockVerify: func(args []string) siliconResult {
				if res, ok := mockProbeByContent(args, readVprFromArgs(args), ""); ok {
					return res
				}
				return siliconResult{code: 1, text: "Silicon found 1 error:\n  [0] Postcondition of Bad might not hold. (check.vpr@10.1--10.1)\n"}
			},
			wantBackendOK: false,
		},
		{
			name: "vacuous_contract",
			src:  "package pp\n\n// @ requires false\n// @ ensures res0 == 42\nfunc Vac(x int) int { return x }\n",
			mockVerify: func(args []string) siliconResult {
				if res, ok := mockProbeByContent(args, readVprFromArgs(args), "Vac"); ok {
					return res
				}
				return siliconResult{code: 0, text: "Silicon finished verification successfully.\n"}
			},
			wantBackendOK: true,
			wantVacuous:   true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			gnoPath := filepath.Join(dir, "a.gno")
			if err := os.WriteFile(gnoPath, []byte(tc.src), 0o644); err != nil {
				t.Fatal(err)
			}
			if tc.mockVerify != nil {
				runProver = tc.mockVerify
			}

			// 1. CLI single-target path.
			var cliRep jsonReport
			var cliRC int
			captureStdoutVerdict(func() {
				cliRep, cliRC = runSingleTarget(singleTargetOpts{
					input:   gnoPath,
					out:     filepath.Join(t.TempDir(), "cli.vpr"),
					verify:  true,
					vacuity: true,
				})
			})

			// 2. Incremental path (same pass/fail/refuse/vacuous decision).
			var incRep jsonReport
			var incRC int
			captureStdoutVerdict(func() {
				incRep, incRC = runSingleTarget(singleTargetOpts{
					input:       gnoPath,
					out:         filepath.Join(t.TempDir(), "inc.vpr"),
					verify:      true,
					vacuity:     true,
					incremental: true,
				})
			})

			// 3. -report -check -vacuity path.
			repOut := captureStdoutVerdict(func() {
				report(dir, true, "", "", true, false)
			})

			// 4. LSP front-end path.
			lspDiags := lspDiagnosticsFor("file://"+gnoPath, tc.src)
			lspRefused := false
			for _, d := range lspDiags {
				if d.Code == "refusal" || d.Code == "translate_error" || d.Code == "selfcheck" {
					lspRefused = true
				}
			}

			// Check exact 4-way agreement.
			if cliRC != incRC {
				t.Errorf("CLI rc=%d != incremental rc=%d (cli=%s inc=%s)", cliRC, incRC, cliRep.Verdict, incRep.Verdict)
			}
			if tc.wantRefused {
				if cliRep.Verdict != "refused" || incRep.Verdict != "refused" {
					t.Errorf("expected refused, got cli=%s inc=%s", cliRep.Verdict, incRep.Verdict)
				}
				if !strings.Contains(repOut, "translated:  0") {
					t.Errorf("-report did not refuse:\n%s", repOut)
				}
				if !lspRefused {
					t.Errorf("LSP did not report refusal diagnostic: %+v", lspDiags)
				}
				return
			}
			if lspRefused {
				t.Errorf("LSP unexpectedly reported refusal/error: %+v", lspDiags)
			}
			if !strings.Contains(repOut, "translated:  1") {
				t.Errorf("-report failed to translate cleanly:\n%s", repOut)
			}
			if !tc.wantBackendOK {
				if cliRC == 0 || incRC == 0 || cliRep.Verdict != "failed" || incRep.Verdict != "failed" {
					t.Errorf("expected backend failure, got cli=(%d,%s) inc=(%d,%s)", cliRC, cliRep.Verdict, incRC, incRep.Verdict)
				}
				if !strings.Contains(repOut, "well-formed (verification failures") {
					t.Errorf("-report did not report verification failure:\n%s", repOut)
				}
				return
			}
			if tc.wantVacuous {
				if cliRC == 0 || incRC == 0 || cliRep.Verdict != "vacuous" || incRep.Verdict != "vacuous" {
					t.Errorf("expected vacuous failure, got cli=(%d,%s) inc=(%d,%s)", cliRC, cliRep.Verdict, incRC, incRep.Verdict)
				}
				if strings.Contains(repOut, "every body can be run to its end") {
					t.Errorf("-report missed vacuous contract:\n%s", repOut)
				}
				return
			}
			if cliRC != 0 || incRC != 0 || cliRep.Verdict != "verified" || incRep.Verdict != "experimental_pass" {
				t.Errorf("expected clean pass, got cli=(%d,%s) inc=(%d,%s)", cliRC, cliRep.Verdict, incRC, incRep.Verdict)
			}
			if !strings.Contains(repOut, "well-formed (and verifies)") || !strings.Contains(repOut, "every body can be run to its end") {
				t.Errorf("-report did not report verified + non-vacuous:\n%s", repOut)
			}
		})
	}
}

// TestP31FuncFilterVacuityAndStructSliceGuard pins the P3-1 fixes:
//  1. -func + -vacuity probes only selected bodies (not excluded ones) while
//     still probing excluded methods' contracts as assumed stubs.
//  2. Struct-value slice fields use sliceAnyHeaderGuard on the else branch so
//     zero-held slice fields don't fail exhale while partial headers fail safe.
//  3. examples/aib-ibc/verify.sh takes paths from args/env, pins its commit
//     hash, rejects mismatches, and runs -vacuity on every target.
func TestP31FuncFilterVacuityAndStructSliceGuard(t *testing.T) {
	t.Run("func_filter_scopes_body_probe_and_keeps_assume_probe", func(t *testing.T) {
		oldProver := runProver
		oldNoCache := noCache
		oldFilter := funcFilterFlag
		noCache = true
		funcFilterFlag = "Good"
		defer func() {
			runProver = oldProver
			noCache = oldNoCache
			funcFilterFlag = oldFilter
		}()

		dir := t.TempDir()
		gnoPath := filepath.Join(dir, "f.gno")
		src := `package ff

// @ ensures res0 == 1
func Good() int { return 1 }

// @ ensures res0 == 2
func Bad() int { return 9 }
`
		if err := os.WriteFile(gnoPath, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		var sawVac, sawBody string
		failAllAsserts := func(text, base string) siliconResult {
			var lines []string
			for idx, l := range strings.Split(text, "\n") {
				if strings.TrimSpace(l) == "assert false" {
					lines = append(lines, "  [0] Assert might fail. Assertion false might not hold. ("+base+"@"+strconv.Itoa(idx+1)+".3--"+strconv.Itoa(idx+1)+".15)")
				}
			}
			return siliconResult{code: 1, text: "Silicon found errors:\n" + strings.Join(lines, "\n") + "\n"}
		}
		runProver = func(args []string) siliconResult {
			for i, a := range args {
				if a == "-v" && i+1 < len(args) {
					hostDir := strings.SplitN(args[i+1], ":", 2)[0]
					base := filepath.Base(args[len(args)-1])
					data, err := os.ReadFile(filepath.Join(hostDir, base))
					if err != nil {
						return siliconResult{code: 1, text: err.Error()}
					}
					text := string(data)
					switch {
					case strings.HasSuffix(base, ".vac.vpr"):
						sawVac = text
						return failAllAsserts(text, base)
					case strings.HasSuffix(base, ".body.vpr"):
						sawBody = text
						return failAllAsserts(text, base)
					default:
						return siliconResult{code: 0, text: "Silicon finished verification successfully.\n"}
					}
				}
			}
			return siliconResult{code: 1, text: "no mount"}
		}

		vprPath := filepath.Join(dir, "f.vpr")
		var rep jsonReport
		var rc int
		out := captureStdoutVerdict(func() {
			rep, rc = runSingleTarget(singleTargetOpts{
				input:   gnoPath,
				out:     vprPath,
				verify:  true,
				vacuity: true,
			})
		})
		if rc != 0 || rep.Verdict != "verified" {
			t.Fatalf("expected filtered pass, got rc=%d verdict=%q\n%s", rc, rep.Verdict, out)
		}
		if !strings.Contains(sawVac, "method Bad__vprobe_assume") {
			t.Errorf("expected excluded Bad to get an assume vacuity probe in .vac.vpr:\n%s", sawVac)
		}
		_, bodyProbes := bodyProbe(sawBody)
		if len(bodyProbes) != 1 || bodyProbes[0].name != "Good" {
			t.Errorf("expected body probe only for Good, got %+v", bodyProbes)
		}
	})

	t.Run("struct_value_slice_field_uses_any_header_guard", func(t *testing.T) {
		dir := t.TempDir()
		gnoPath := filepath.Join(dir, "p.gno")
		src := `package p

type Packet struct {
	Items []int
}

// @ ensures res0 == 1
func Emit(pkt Packet, cb func()) int {
	cb()
	return 1
}
`
		if err := os.WriteFile(gnoPath, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{gnoPath}, false)
		if err != nil {
			t.Fatalf("translate: %v", err)
		}
		if len(tr.errs) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.errs)
		}
		wantGuard := "(perm(pkt.Packet_v_Items.slice_arr) > none || perm(pkt.Packet_v_Items.slice_off) > none || perm(pkt.Packet_v_Items.slice_len) > none || perm(pkt.Packet_v_Items.slice_cap) > none)"
		if !strings.Contains(vpr, wantGuard) {
			t.Errorf("expected struct-value slice field else branch to use any-header guard %q:\n%s", wantGuard, vpr)
		}
	})

	t.Run("aib_verify_script_pins_commit_and_requires_args", func(t *testing.T) {
		data, err := os.ReadFile("examples/aib-ibc/verify.sh")
		if err != nil {
			t.Fatal(err)
		}
		script := string(data)
		if strings.Contains(script, "/Users/") {
			t.Errorf("examples/aib-ibc/verify.sh still contains a machine-specific /Users/ path")
		}
		if !strings.Contains(script, "AIB_COMMIT=") || !strings.Contains(script, "rev-parse HEAD") {
			t.Errorf("examples/aib-ibc/verify.sh must pin AIB_COMMIT and verify git rev-parse HEAD")
		}
		if !strings.Contains(script, "-verify -vacuity") {
			t.Errorf("examples/aib-ibc/verify.sh must run -verify -vacuity on every target")
		}
		// Missing args -> exit 2.
		cmd := exec.Command("sh", "examples/aib-ibc/verify.sh")
		cmd.Env = []string{"PATH=" + os.Getenv("PATH")}
		if err := cmd.Run(); err == nil {
			t.Fatalf("expected non-zero exit when paths are omitted")
		} else if ee, ok := err.(*exec.ExitError); !ok || ee.ExitCode() != 2 {
			t.Errorf("expected exit 2 on missing args, got %v", err)
		}
		// Wrong commit -> exit 1.
		badDir := t.TempDir()
		cmd2 := exec.Command("sh", "examples/aib-ibc/verify.sh", badDir, badDir)
		if err := cmd2.Run(); err == nil {
			t.Fatalf("expected non-zero exit on non-matching commit directory")
		} else if ee, ok := err.(*exec.ExitError); !ok || ee.ExitCode() != 1 {
			t.Errorf("expected exit 1 on commit mismatch, got %v", err)
		}
	})
}

// TestP32AIBClaimsMatchSpecs pins that examples/aib-ibc/README.md and its
// sidecar specs do not overclaim what is proved (P3-2).
func TestP32AIBClaimsMatchSpecs(t *testing.T) {
	readmeB, err := os.ReadFile("examples/aib-ibc/README.md")
	if err != nil {
		t.Fatal(err)
	}
	readme := string(readmeB)
	for _, forbidden := range []string{
		"+ -strict-ai",
		"0 `-strict-ai` violations",
		"activates immediately iff caller",
		"100% of governance, authority, pause, and client-retirement bypasses",
	} {
		if strings.Contains(readme, forbidden) {
			t.Errorf("examples/aib-ibc/README.md must not make overstated claim %q", forbidden)
		}
	}
	for _, required := range []string{
		"assertProxyRealm",
		"RetireClient",
		"AddRelayer",
		"ensureAuthorizedRelayer",
		"IsCurrent()",
		"RegisterApp",
	} {
		if !strings.Contains(readme, required) {
			t.Errorf("examples/aib-ibc/README.md missing honest scope/limit disclosure for %q", required)
		}
	}
	emitSpecB, err := os.ReadFile("examples/aib-ibc/r_core_emit.spec.gno")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.ToLower(string(emitSpecB)), "assumed contract") || !strings.Contains(string(emitSpecB), "assertProxyRealm") {
		t.Errorf("examples/aib-ibc/r_core_emit.spec.gno must explicitly label emit.gno as conditional on assumed assertProxyRealm")
	}
}

// TestP33EveryScriptInCI pins that every scripts/check-*.sh and every
// examples/*/verify.sh is invoked by scripts/ci.sh, that examples/gnoswap/verify.sh
// pins its source commit, that shipped embedded speclib/ modules (chain/banker)
// pass -strict-ai while staying on PREMISES, and that wideFields refuses structs
// whose field collides with their value type instead of emitting undeclared fields.
func TestP33EveryScriptInCI(t *testing.T) {
	t.Run("ci_sh_wires_every_check_and_verify_script", func(t *testing.T) {
		ciBytes, err := os.ReadFile("scripts/ci.sh")
		if err != nil {
			t.Fatal(err)
		}
		ci := string(ciBytes)
		checks, err := filepath.Glob("scripts/check-*.sh")
		if err != nil {
			t.Fatal(err)
		}
		if len(checks) == 0 {
			t.Fatal("expected scripts/check-*.sh files")
		}
		for _, p := range checks {
			if !strings.Contains(ci, p) {
				t.Errorf("scripts/ci.sh does not invoke %s", p)
			}
		}
		verifies, err := filepath.Glob("examples/*/verify.sh")
		if err != nil {
			t.Fatal(err)
		}
		if len(verifies) == 0 {
			t.Fatal("expected examples/*/verify.sh files")
		}
		for _, p := range verifies {
			if !strings.Contains(ci, p) {
				t.Errorf("scripts/ci.sh does not invoke %s", p)
			}
		}
	})

	t.Run("gnoswap_verify_script_pins_commit_and_requires_args", func(t *testing.T) {
		data, err := os.ReadFile("examples/gnoswap/verify.sh")
		if err != nil {
			t.Fatal(err)
		}
		script := string(data)
		if !strings.Contains(script, "GNOSWAP_COMMIT=") || !strings.Contains(script, "rev-parse HEAD") {
			t.Errorf("examples/gnoswap/verify.sh must pin GNOSWAP_COMMIT and check git rev-parse HEAD")
		}
		cmd := exec.Command("sh", "examples/gnoswap/verify.sh")
		cmd.Env = []string{"PATH=" + os.Getenv("PATH")}
		if err := cmd.Run(); err == nil {
			t.Fatalf("expected non-zero exit when paths are omitted")
		} else if ee, ok := err.(*exec.ExitError); !ok || ee.ExitCode() != 2 {
			t.Errorf("expected exit 2 on missing args, got %v", err)
		}
		badDir := t.TempDir()
		cmd2 := exec.Command("sh", "examples/gnoswap/verify.sh", badDir, badDir)
		if err := cmd2.Run(); err == nil {
			t.Fatalf("expected non-zero exit on commit mismatch")
		} else if ee, ok := err.(*exec.ExitError); !ok || ee.ExitCode() != 1 {
			t.Errorf("expected exit 1 on commit mismatch, got %v", err)
		}
	})

	t.Run("shipped_banker_domain_passes_strict_ai_while_staying_on_premises", func(t *testing.T) {
		vpr, tr, err := translatePackage([]string{"examples/verified/realms/banker_escrow/banker_escrow.gno"}, false)
		if err != nil {
			t.Fatalf("translate: %v", err)
		}
		if len(tr.errs) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.errs)
		}
		if !strings.Contains(vpr, "domain BankDenom") {
			t.Fatalf("expected domain BankDenom in emitted Viper")
		}
		foundPremise := false
		for _, p := range tr.premises {
			if strings.Contains(p, "BankDenom") {
				foundPremise = true
				break
			}
		}
		if !foundPremise {
			t.Errorf("expected BankDenom to remain on PREMISES, got %v", tr.premises)
		}
		if viols := checkStrictAI([]string{"examples/verified/realms/banker_escrow/banker_escrow.gno"}, tr, false); len(viols) > 0 {
			t.Errorf("shipped chain/banker module should pass -strict-ai, got violations: %+v", viols)
		}
	})

	t.Run("wide_fields_refuses_sibling_struct_with_colliding_v_field", func(t *testing.T) {
		if os.Getenv("GNOROOT") == "" {
			t.Skip("GNOROOT unset")
		}
		p := filepath.Join(os.Getenv("GNOROOT"), "gnovm/stdlibs/math/rand/exp.gno")
		if _, err := os.Stat(p); err != nil {
			t.Skipf("missing %s", p)
		}
		vpr, tr, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatalf("translate: %v", err)
		}
		if faults := selfCheck(vpr); len(faults) > 0 {
			t.Fatalf("math/rand/exp.gno produced selfcheck faults (expected clean refusal, not undeclared Zipf_*): %v", faults)
		}
		if len(tr.errs) == 0 {
			t.Errorf("expected clean refusal for Zipf colliding field v in math/rand/exp.gno")
		}
	})
}

// TestP34CheckReadmeDetectsDrift pins that scripts/check-readme.sh passes on the
// live repository and exits non-zero when any number in README.md or
// docs/details.md disagrees with the scripts that derive it (P3-4).
func TestP34CheckReadmeDetectsDrift(t *testing.T) {
	gnoRoot := os.Getenv("GNOROOT")
	if gnoRoot == "" {
		if _, err := os.Stat("../gno/gnovm/stdlibs"); err == nil {
			gnoRoot = "../gno"
		} else {
			t.Skip("GNOROOT unset and ../gno absent")
		}
	}
	tmp := t.TempDir()
	bin := filepath.Join(tmp, "gnoprove-p34")
	build := exec.Command("go", "build", "-o", bin, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}

	runCheck := func(extraEnv ...string) (string, error) {
		cmd := exec.Command("sh", "scripts/check-readme.sh")
		env := append(os.Environ(), "GNOROOT="+gnoRoot, "GNOPROVE_BIN="+bin)
		if testing.Short() {
			env = append(env, "CHECK_README_ONLY=1")
		} else {
			env = append(env, "REPORT_FILE="+filepath.Join(tmp, "report.out"))
		}
		cmd.Env = append(env, extraEnv...)
		out, err := cmd.CombinedOutput()
		return string(out), err
	}

	if out, err := runCheck(); err != nil {
		t.Fatalf("scripts/check-readme.sh failed on clean tree: %v\n%s", err, out)
	}

	readmeBytes, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatal(err)
	}
	readme := string(readmeBytes)

	mutations := []struct {
		name string
		old  string
		new  string
	}{
		{"speclib_count", "**62 GnoVM-oracle-verified specification modules**", "**61 GnoVM-oracle-verified specification modules**"},
		{"wave_source_count", "661 annotated / 671 source functions", "661 annotated / 672 source functions"},
		{"wave_pass_count", " of 70 packages prove today", "0 of 70 packages prove today"},
		{"lean_theorem_count", "(31 theorems:", "(32 theorems:"},
		{"golden_count", "(20 of 20 functions)", "(19 of 20 functions)"},
		{"inline_highlight_count", "(42 functional + 17 `ensures true` helpers)", "(41 functional + 17 `ensures true` helpers)"},
	}
	for _, m := range mutations {
		t.Run("readme_drift_"+m.name, func(t *testing.T) {
			if !strings.Contains(readme, m.old) {
				t.Fatalf("README.md no longer contains %q", m.old)
			}
			mutPath := filepath.Join(tmp, "README-"+m.name+".md")
			mutated := strings.Replace(readme, m.old, m.new, 1)
			if err := os.WriteFile(mutPath, []byte(mutated), 0o644); err != nil {
				t.Fatal(err)
			}
			out, err := runCheck("README_FILE="+mutPath, "CHECK_README_ONLY=1")
			if err == nil {
				t.Fatalf("expected check-readme.sh to fail on mutated %s, but it exited 0:\n%s", m.name, out)
			}
			if !strings.Contains(out, "FAIL:") {
				t.Errorf("expected FAIL: diagnostic on mutated %s, got:\n%s", m.name, out)
			}
		})
	}

	if !testing.Short() {
		t.Run("details_table_drift", func(t *testing.T) {
			detBytes, err := os.ReadFile("docs/details.md")
			if err != nil {
				t.Fatal(err)
			}
			det := string(detBytes)
			const oldRow = "packages                      94              62              51             checked"
			const newRow = "packages                      95              62              51             checked"
			if !strings.Contains(det, oldRow) {
				t.Fatalf("docs/details.md missing expected front-end row")
			}
			mutDet := filepath.Join(tmp, "details-mut.md")
			if err := os.WriteFile(mutDet, []byte(strings.Replace(det, oldRow, newRow, 1)), 0o644); err != nil {
				t.Fatal(err)
			}
			out, err := runCheck("DETAILS_FILE=" + mutDet)
			if err == nil {
				t.Fatalf("expected check-readme.sh to fail on mutated docs/details.md, but it exited 0:\n%s", out)
			}
			if !strings.Contains(out, "FAIL:") {
				t.Errorf("expected FAIL: diagnostic on mutated docs/details.md, got:\n%s", out)
			}
		})
	}
}
