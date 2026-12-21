package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// TestBlindR11CertHardening covers Round-5 findings G-08 (prover.args
// whitespace/flag-eating/backend/empty-timeout tampering), G-09 (v1 schema
// downgrade measure erasure, colon-less claims, and forged summary prose), and
// G-15 (unnamed package.path spoofing and emitCert declaredPkgPath consistency).
func TestBlindR11CertHardening(t *testing.T) {
	origRun := runProver
	origNoCache := noCache
	noCache = true
	runProver = func(args []string) siliconResult {
		if res, ok := mockVacuityPassArgs(args); ok {
			return res
		}
		return siliconResult{code: 0, text: "Silicon finished verification successfully.\n"}
	}
	defer func() {
		runProver = origRun
		noCache = origNoCache
	}()

	dir := t.TempDir()
	premisedPath := filepath.Join(dir, "cert_premised.gno")
	premisedSrc := `// PKGPATH: gno.land/p/demo/premised
package premised

// @ ensures result >= 0
func Loop(n int) int {
	// @ assume n >= 0
	return n
}
`
	if err := os.WriteFile(premisedPath, []byte(premisedSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	vprP, trP, err := translatePackage([]string{premisedPath}, false)
	if err != nil {
		t.Fatal(err)
	}
	vprPPath := filepath.Join(dir, "cert_premised.vpr")
	if err := os.WriteFile(vprPPath, []byte(vprP), 0o644); err != nil {
		t.Fatal(err)
	}

	unnamedPath := filepath.Join(dir, "cert_unnamed.gno")
	unnamedSrc := `package unnamed

// @ ensures result == x
func Id(x int) int {
	return x
}
`
	if err := os.WriteFile(unnamedPath, []byte(unnamedSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	vprU, trU, err := translatePackage([]string{unnamedPath}, false)
	if err != nil {
		t.Fatal(err)
	}
	vprUPath := filepath.Join(dir, "cert_unnamed.vpr")
	if err := os.WriteFile(vprUPath, []byte(vprU), 0o644); err != nil {
		t.Fatal(err)
	}

	writeCertFile := func(t *testing.T, name string, c cert) string {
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
	cloneCert := func(c *cert) cert {
		b, _ := json.Marshal(c)
		var out cert
		_ = json.Unmarshal(b, &out)
		return out
	}

	// G-15 part 2: emitCert with pkgPath == "" must resolve // PKGPATH: so the
	// generated certificate immediately passes its own -recheck.
	basePremised := emitCert("silicon", premisedPath, vprPPath, "", "", false, false, []string{premisedPath}, trP, vprP, []string{"-no-cache=true"})
	if basePremised.Package.Path != "gno.land/p/demo/premised" {
		t.Fatalf("G-15: emitCert with empty pkgPath recorded %q, want gno.land/p/demo/premised", basePremised.Package.Path)
	}
	if rc := recheckCert(writeCertFile(t, "base_premised.json", *basePremised), premisedPath, "", false, false); rc != 0 {
		t.Fatalf("G-15: genuine cert emitted without -pkgpath failed self-recheck (rc=%d)", rc)
	}

	baseUnnamed := emitCert("silicon", unnamedPath, vprUPath, "", "", false, false, []string{unnamedPath}, trU, vprU, []string{"-no-cache=true"})
	if rc := recheckCert(writeCertFile(t, "base_unnamed.json", *baseUnnamed), unnamedPath, "", false, false); rc != 0 {
		t.Fatalf("genuine unnamed cert failed self-recheck (rc=%d)", rc)
	}

	t.Run("G08_prover_args_whitespace_flag_eating_backend_and_empty_timeout", func(t *testing.T) {
		// 1. Whitespace-padded -strict-ai / -audit smuggled past certBoolFlag.
		c1 := cloneCert(basePremised)
		c1.Prover.Args = []string{" -strict-ai", " -audit"}
		if rc := recheckCert(writeCertFile(t, "g08_ws.json", c1), premisedPath, "", false, false); rc == 0 {
			t.Error("G-08: accepted whitespace-padded -strict-ai/-audit in prover.args")
		}

		// 2. Empty token in prover.args.
		c2 := cloneCert(basePremised)
		c2.Prover.Args = []string{"", "-no-cache=true"}
		if rc := recheckCert(writeCertFile(t, "g08_empty.json", c2), premisedPath, "", false, false); rc == 0 {
			t.Error("G-08: accepted empty token in prover.args")
		}

		// 3. Flag-shaped value eaten by allowedVal (`-timeout -func=OnlyTrivial`).
		c3 := cloneCert(basePremised)
		c3.Prover.Args = []string{"-timeout", "-func=OnlyTrivial"}
		if rc := recheckCert(writeCertFile(t, "g08_eat.json", c3), premisedPath, "", false, false); rc == 0 {
			t.Error("G-08: accepted flag-shaped value `-timeout -func=OnlyTrivial` in prover.args")
		}

		// 4. Contradictory `-backend carbon` under silicon recheck.
		c4 := cloneCert(basePremised)
		c4.Prover.Args = []string{"-backend", "carbon"}
		if rc := recheckCert(writeCertFile(t, "g08_backend.json", c4), premisedPath, "", false, false); rc == 0 {
			t.Error("G-08: accepted `-backend carbon` in prover.args under silicon recheck")
		}

		// 5. Cleared timeout (`""`) on v2 cert.
		c5 := cloneCert(basePremised)
		c5.Backend.Timeout = ""
		if b, ok := c5.Backends["silicon"]; ok {
			b.Timeout = ""
			c5.Backends["silicon"] = b
		}
		if rc := recheckCert(writeCertFile(t, "g08_timeout.json", c5), premisedPath, "", false, false); rc == 0 {
			t.Error("G-08: accepted v2 cert with cleared backend.timeout")
		}

		// 6. Prover version / commit containing whitespace prose.
		c6 := cloneCert(basePremised)
		c6.Prover.Version = "1.0 audited clean"
		if rc := recheckCert(writeCertFile(t, "g08_ver.json", c6), premisedPath, "", false, false); rc == 0 {
			t.Error("G-08: accepted prover.version containing whitespace prose")
		}
	})

	t.Run("G09_v1_downgrade_measure_and_summary_forgery", func(t *testing.T) {
		mkValidV1 := func() cert {
			c := cloneCert(basePremised)
			c.Schema = "gnoprove/cert/v1"
			c.Backends = nil
			c.Package.Coverage = ""
			c.Package.SpeclibHash = ""
			c.Result.PremisesTested = nil
			c.Result.NopanicPremises = nil
			c.Result.PremisesLean = nil
			c.Result.Summary = canonicalV1Summary(basePremised)
			return c
		}

		// Sanity: a genuine legacy v1 cert with canonical v1 summary & unproved measure passes.
		validV1 := mkValidV1()
		if rc := recheckCert(writeCertFile(t, "g09_valid_v1.json", validV1), premisedPath, "", false, false); rc != 0 {
			t.Fatalf("G-09: genuine canonical v1 cert should reproduce cleanly, rc=%d", rc)
		}

		// 1. Forged prose summary bypassing phrase blocklist.
		c1 := mkValidV1()
		c1.Result.Summary = "1 of 1 functions proved; bounded O(1) termination, production ready (1 premise)"
		if rc := recheckCert(writeCertFile(t, "g09_sum.json", c1), premisedPath, "", false, false); rc == 0 {
			t.Error("G-09: accepted v1 cert with forged summary prose")
		}

		// 2. Colon-less forged measure (`Loop terminates in O(1) steps`).
		c2 := mkValidV1()
		c2.Result.Measures = []string{"Loop terminates in O(1) steps"}
		if rc := recheckCert(writeCertFile(t, "g09_nocolon.json", c2), premisedPath, "", false, false); rc == 0 {
			t.Error("G-09: accepted v1 cert with colon-less forged measure")
		}

		// 3. Erased NO TERMINATION PROOF entry from v1 measures.
		c3 := mkValidV1()
		c3.Result.Measures = nil
		if rc := recheckCert(writeCertFile(t, "g09_erased.json", c3), premisedPath, "", false, false); rc == 0 {
			t.Error("G-09: accepted v1 cert with erased NO TERMINATION PROOF measure")
		}

		// 4. Unknown/invented function in v1 measures.
		c4 := mkValidV1()
		c4.Result.Measures = append(c4.Result.Measures, "GhostFn: terminates in O(1)")
		if rc := recheckCert(writeCertFile(t, "g09_unknown_fn.json", c4), premisedPath, "", false, false); rc == 0 {
			t.Error("G-09: accepted v1 cert with invented function in measures")
		}
	})

	t.Run("G15_unnamed_package_path_spoofing_rejected", func(t *testing.T) {
		c := cloneCert(baseUnnamed)
		c.Package.Path = "(unnamed source at gno.land/r/gov/dao)"
		if rc := recheckCert(writeCertFile(t, "g15_spoof.json", c), unnamedPath, "", false, false); rc == 0 {
			t.Error("G-15: accepted spoofed unnamed package.path `(unnamed source at gno.land/r/gov/dao)`")
		}

		c2 := cloneCert(baseUnnamed)
		c2.Package.Path = "(unnamed source at gno.land/r/gov/cert_unnamed.gno)"
		if rc := recheckCert(writeCertFile(t, "g15_spoof_base.json", c2), unnamedPath, "", false, false); rc == 0 {
			t.Error("G-15: accepted spoofed unnamed package.path sharing basename with unrelated prefix")
		}
	})
}
