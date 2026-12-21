package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBlindR12_Part7_CertAndCacheHardening(t *testing.T) {
	// Fake Silicon backend returning clean verification and non-vacuous probes.
	origRun := runProver
	origNoCache := noCache
	noCache = true
	t.Cleanup(func() {
		runProver = origRun
		noCache = origNoCache
	})
	runProver = func(args []string) siliconResult {
		if res, ok := mockVacuityPassArgs(args); ok {
			return res
		}
		return siliconResult{text: "Silicon 1.1-SNAPSHOT\nSilicon finished verification successfully in 0.01s.\n", code: 0}
	}

	dir := t.TempDir()
	gnoPath := filepath.Join(dir, "tiny.gno")
	src := `// PKGPATH: gno.land/p/poc/tiny
package tiny

// @ pure
func Count(n int) int {
	return n + 1
}

// @ ensures result == x + 1
func Inc(x int) int {
	return x + 1
}
`
	if err := os.WriteFile(gnoPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	vpr, tr, err := translatePackage([]string{gnoPath}, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(tr.refusals()) > 0 {
		t.Fatalf("unexpected refusals: %v", tr.refusals())
	}
	vprPath := filepath.Join(dir, "tiny.vpr")
	if err := os.WriteFile(vprPath, []byte(vpr), 0o644); err != nil {
		t.Fatal(err)
	}
	base := emitCert("silicon", gnoPath, vprPath, "", "gno.land/p/poc/tiny", false, false, []string{gnoPath}, tr, vpr, nil)

	writeC := func(name string, c cert) string {
		t.Helper()
		b, err := json.MarshalIndent(c, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, b, 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	cloneC := func(in *cert) cert {
		b, _ := json.Marshal(in)
		var out cert
		_ = json.Unmarshal(b, &out)
		return out
	}

	t.Run("CERT1_v1_downgrade_forgeries_rejected", func(t *testing.T) {
		mkV1 := func() cert {
			c := cloneC(base)
			c.Schema = "gnoprove/cert/v1"
			c.Backends = nil
			c.Package.Coverage = ""
			c.Package.SpeclibHash = ""
			c.Result.PremisesTested = nil
			c.Result.NopanicPremises = nil
			c.Result.PremisesLean = nil
			c.Result.Summary = canonicalV1Summary(base)
			return c
		}
		// Control: genuine v1 cert reproduces.
		if rc := recheckCert(writeC("c1_ok.json", mkV1()), gnoPath, "", false, false); rc != 0 {
			t.Fatalf("control v1 cert failed recheck: rc=%d", rc)
		}

		// 1. Forged measure RHS on proved pure function `Count`.
		c1 := mkV1()
		for i, m := range c1.Result.Measures {
			if strings.HasPrefix(m, "Count:") {
				c1.Result.Measures[i] = "Count: FORGED_O1_GAS_BOUND_AUDITED"
			}
		}
		if rc := recheckCert(writeC("c1_measure.json", c1), gnoPath, "", false, false); rc == 0 {
			t.Error("CERT-1: accepted forged v1 measure RHS on Count")
		}

		// 2. Extra forged model claim appended to v1 cert.
		c2 := mkV1()
		c2.Result.Model = append(c2.Result.Model, "FORGED_MODEL_CLAIM: overflow and gas exhaustion are impossible")
		if rc := recheckCert(writeC("c1_model.json", c2), gnoPath, "", false, false); rc == 0 {
			t.Error("CERT-1: accepted extra forged claim in v1 result.model")
		}

		// 3. Cleared backend.timeout on v1 cert.
		c3 := mkV1()
		c3.Backend.Timeout = ""
		if rc := recheckCert(writeC("c1_timeout.json", c3), gnoPath, "", false, false); rc == 0 {
			t.Error("CERT-1: accepted cleared backend.timeout on v1 cert")
		}

		// 4. Cleared package.source on v1 cert.
		c4 := mkV1()
		c4.Package.Source = nil
		if rc := recheckCert(writeC("c1_source.json", c4), gnoPath, "", false, false); rc == 0 {
			t.Error("CERT-1: accepted empty package.source on v1 cert")
		}
	})

	t.Run("CERT2_v2_args_image_counterexamples_and_prover_meta_validated", func(t *testing.T) {
		// 1. -verify=false and -vacuity=false in prover.args rejected.
		for _, badArg := range []string{"-verify=false", "-vacuity=false", "-strict-ai=false", "-audit=false", "-counterexample"} {
			c := cloneC(base)
			c.Prover.Args = []string{badArg}
			if rc := recheckCert(writeC("c2_arg_"+strings.TrimLeft(badArg, "-")+".json", c), gnoPath, "", false, false); rc == 0 {
				t.Errorf("CERT-2: accepted disallowed prover.args entry %q", badArg)
			}
		}

		// 2. Mismatched -image=... in prover.args rejected.
		cImg := cloneC(base)
		cImg.Prover.Args = []string{"-image=evil/fake@sha256:0000000000000000000000000000000000000000000000000000000000000000"}
		if rc := recheckCert(writeC("c2_img.json", cImg), gnoPath, "", false, false); rc == 0 {
			t.Error("CERT-2: accepted mismatched -image in prover.args")
		}

		// 3. Forged counterexamples on PROVED cert rejected.
		cCE := cloneC(base)
		cCE.Result.Counterexamples = []certCounterexample{{Assertion: "FORGED", Where: "x = 0"}}
		if rc := recheckCert(writeC("c2_ce.json", cCE), gnoPath, "", false, false); rc == 0 {
			t.Error("CERT-2: accepted forged result.counterexamples on PROVED cert")
		}

		// 4. Malformed prover.commit / prover.version rejected.
		cCommit := cloneC(base)
		cCommit.Prover.Commit = "not-a-hex-sha"
		if rc := recheckCert(writeC("c2_commit.json", cCommit), gnoPath, "", false, false); rc == 0 {
			t.Error("CERT-2: accepted malformed prover.commit")
		}
		cVer := cloneC(base)
		cVer.Prover.Version = "official-audit-gold"
		if rc := recheckCert(writeC("c2_ver.json", cVer), gnoPath, "", false, false); rc == 0 {
			t.Error("CERT-2: accepted malformed prover.version")
		}
	})

	t.Run("CERT3_repro_recorded_in_certArgs_and_rechecks_cleanly", func(t *testing.T) {
		origCommandLine := flag.CommandLine
		fs := flag.NewFlagSet("test", flag.ContinueOnError)
		fs.Bool("repro", false, "")
		fs.String("cert", "", "")
		if err := fs.Parse([]string{"-repro=true", "-cert=out.json"}); err != nil {
			t.Fatal(err)
		}
		flag.CommandLine = fs
		args := certArgs()
		flag.CommandLine = origCommandLine
		if !strings.Contains(strings.Join(args, " "), "-repro=true") {
			t.Fatalf("CERT-3: expected -repro=true in certArgs(), got %v", args)
		}

		// A certificate produced with `-repro=true` (PARTIAL) reproduces cleanly.
		prevExp := recheckExperimental
		recheckExperimental = true
		cRepro := emitCert("silicon", gnoPath, vprPath, "", "gno.land/p/poc/tiny", false, false, []string{gnoPath}, tr, vpr, []string{"-repro=true"})
		recheckExperimental = prevExp
		if cRepro.Result.Verdict != "PARTIAL" {
			t.Fatalf("expected PARTIAL verdict with -repro=true, got %s", cRepro.Result.Verdict)
		}
		if rc := recheckCert(writeC("c3_repro.json", *cRepro), gnoPath, "", false, false); rc != 0 {
			t.Fatalf("CERT-3: -repro certificate failed its own recheck (rc=%d)", rc)
		}
	})

	t.Run("CACHE1_entryDigest_detects_code_timedout_and_metadata_tampering", func(t *testing.T) {
		cdir := t.TempDir()
		t.Setenv("GNOPROVE_CACHE", cdir)
		origOut := cacheOut
		var buf bytes.Buffer
		cacheOut = &buf
		t.Cleanup(func() { cacheOut = origOut })

		in := verdictInputs{
			key:       "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
			backend:   "silicon",
			image:     "ghcr.io/viperproject/gobra@sha256:aaa",
			z3:        "5.3.3",
			args:      []string{"--foo"},
			vprDigest: "sha256:bbb",
		}
		goodRes := siliconResult{
			text: "Silicon 1.1-SNAPSHOT\nSilicon finished verification successfully in 1.00s.\n",
			code: 0,
		}
		storeVerdict(in, goodRes)
		if got, ok := loadVerdict(in); !ok || got.code != 0 || got.timedOut {
			t.Fatalf("expected clean cache hit, got ok=%v res=%+v", ok, got)
		}

		entryPath := filepath.Join(cdir, in.key)
		raw, err := os.ReadFile(entryPath)
		if err != nil {
			t.Fatal(err)
		}
		mutate := func(label string, fn func(*cacheEntry)) {
			t.Helper()
			var e cacheEntry
			if err := json.Unmarshal(raw, &e); err != nil {
				t.Fatal(err)
			}
			fn(&e)
			b, _ := json.Marshal(e)
			if err := os.WriteFile(entryPath, b, 0o644); err != nil {
				t.Fatal(err)
			}
			buf.Reset()
			if _, ok := loadVerdict(in); ok {
				t.Errorf("CACHE-1: accepted tampered cache entry (%s)", label)
			}
			if !strings.Contains(buf.String(), "damaged") {
				t.Errorf("CACHE-1: expected damaged warning for %s, got %q", label, buf.String())
			}
		}

		mutate("timedOut+code", func(e *cacheEntry) { e.TimedOut = true; e.Code = 124 })
		mutate("code_only", func(e *cacheEntry) { e.Code = 1 })
		mutate("image", func(e *cacheEntry) { e.Image = "evil/img@sha256:000" })
		mutate("z3", func(e *cacheEntry) { e.Z3 = "9.9.9" })
		mutate("args", func(e *cacheEntry) { e.Args = []string{"--bar"} })
		mutate("vprDigest", func(e *cacheEntry) { e.VprDigest = "sha256:ccc" })
		mutate("missing_entryDigest", func(e *cacheEntry) { e.EntryDigest = "" })
	})
}
