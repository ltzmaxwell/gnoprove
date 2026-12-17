package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBlindR10_Part5_CertRecheckHardening(t *testing.T) {
	dir := t.TempDir()
	gnoPath := filepath.Join(dir, "demo.gno")
	src := `package demo

// @ requires x >= 0
// @ ensures  result == x + 1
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
	vprPath := filepath.Join(dir, "demo.vpr")
	if err := os.WriteFile(vprPath, []byte(vpr), 0o644); err != nil {
		t.Fatal(err)
	}

	origRun := runProver
	defer func() { runProver = origRun }()
	runProver = func(args []string) siliconResult {
		if res, ok := mockVacuityPassArgs(args); ok {
			return res
		}
		return siliconResult{code: 0, text: "Silicon finished verification successfully.\n"}
	}

	writeCert := func(t *testing.T, name string, c cert) string {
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

	// Baseline genuine v2 certificate.
	baseCert := emitCert("silicon", gnoPath, vprPath, "", "", false, false, []string{gnoPath}, tr, vpr, []string{"-no-cache=true"})
	if baseCert.Result.Verdict != verdictProved {
		t.Fatalf("expected baseline PROVED, got %s (%s)", baseCert.Result.Verdict, baseCert.Result.Summary)
	}
	basePath := writeCert(t, "base.cert.json", *baseCert)
	if rc := recheckCert(basePath, gnoPath, "", false, false); rc != 0 {
		t.Fatalf("baseline genuine cert must reproduce cleanly, rc=%d", rc)
	}

	t.Run("K01_v2_to_v1_downgrade_forgery_blocked", func(t *testing.T) {
		mkV1 := func() cert {
			c := *baseCert
			c.Schema = "gnoprove/cert/v1"
			c.Backends = nil
			c.Package.Coverage = ""
			c.Package.SpeclibHash = ""
			c.Result.PremisesTested = nil
			c.Result.NopanicPremises = nil
			c.Result.PremisesLean = nil
			c.Result.Inferred = nil
			c.Package.Files = append([]certFile(nil), baseCert.Package.Files...)
			c.Result.Model = append([]string(nil), baseCert.Result.Model...)
			return c
		}

		// 1a. Forged summary claiming termination & zero caveats.
		c1 := mkV1()
		c1.Result.Summary = "1 of 1 functions proved; terminates in O(1); audited clean with zero caveats"
		if rc := recheckCert(writeCert(t, "k01_sum.json", c1), gnoPath, "", false, false); rc == 0 {
			t.Error("recheckCert accepted v1 cert with forged summary")
		}
		// 1b. Wiped model caveats.
		c2 := mkV1()
		c2.Result.Model = []string{}
		if rc := recheckCert(writeCert(t, "k01_model.json", c2), gnoPath, "", false, false); rc == 0 {
			t.Error("recheckCert accepted v1 cert with wiped model caveats")
		}
		// 1c. Forged package.files.
		c3 := mkV1()
		c3.Package.Files = []certFile{{Name: "audited_vault.gno", Hash: "sha256:0000", Lines: 9999}}
		if rc := recheckCert(writeCert(t, "k01_files.json", c3), gnoPath, "", false, false); rc == 0 {
			t.Error("recheckCert accepted v1 cert with forged package.files")
		}
		// 1d. Forged measures claiming termination on unproved function.
		c4 := mkV1()
		c4.Result.Measures = []string{"Inc: terminates (not recursive, no measure needed)"}
		if rc := recheckCert(writeCert(t, "k01_meas.json", c4), gnoPath, "", false, false); rc == 0 {
			t.Error("recheckCert accepted v1 cert with forged termination measure")
		}
	})

	t.Run("K02_v2_tampering_without_downgrade_blocked_per_field", func(t *testing.T) {
		cloneBase := func() cert {
			b, _ := json.Marshal(baseCert)
			var c cert
			_ = json.Unmarshal(b, &c)
			return c
		}

		// 2a. Forged extra backend `backends.carbon`.
		c1 := cloneBase()
		c1.Backends["carbon"] = certBackend{Image: pinnedImage, Z3: "4.16.0-FORGED", Timeout: "10m0s"}
		if rc := recheckCert(writeCert(t, "k02_carbon.json", c1), gnoPath, "", false, false); rc == 0 {
			t.Error("recheckCert accepted v2 cert with forged backends.carbon entry")
		}
		// 2b. Disallowed flag `-func=FakeOnly` in prover.args.
		c2 := cloneBase()
		c2.Prover.Args = []string{"-no-cache=true", "-func=FakeOnly"}
		if rc := recheckCert(writeCert(t, "k02_func.json", c2), gnoPath, "", false, false); rc == 0 {
			t.Error("recheckCert accepted v2 cert with -func=FakeOnly in prover.args")
		}
		// 2c. Forged backend.timeout.
		c3 := cloneBase()
		c3.Backend.Timeout = "999h0m0s"
		if b, ok := c3.Backends["silicon"]; ok {
			b.Timeout = "999h0m0s"
			c3.Backends["silicon"] = b
		}
		if rc := recheckCert(writeCert(t, "k02_timeout.json", c3), gnoPath, "", false, false); rc == 0 {
			t.Error("recheckCert accepted v2 cert with forged backend.timeout")
		}
		// 2d. Forged package.source.
		c4 := cloneBase()
		c4.Package.Source = []string{"/fake/audited/realm.gno"}
		if rc := recheckCert(writeCert(t, "k02_source.json", c4), gnoPath, "", false, false); rc == 0 {
			t.Error("recheckCert accepted v2 cert with forged package.source")
		}
		// 2e. Forged vacuity.vacuous / vacuity.unread lists.
		c5 := cloneBase()
		c5.Result.Vacuity.Vacuous = []string{"ForgedEntry"}
		if rc := recheckCert(writeCert(t, "k02_vac.json", c5), gnoPath, "", false, false); rc == 0 {
			t.Error("recheckCert accepted v2 cert with forged vacuity.vacuous")
		}
		c6 := cloneBase()
		c6.Result.Vacuity.Unread = []string{"ForgedUnread"}
		if rc := recheckCert(writeCert(t, "k02_unread.json", c6), gnoPath, "", false, false); rc == 0 {
			t.Error("recheckCert accepted v2 cert with forged vacuity.unread")
		}
	})

	t.Run("K03_experimental_cert_upgraded_to_PROVED_rejected", func(t *testing.T) {
		for _, expArg := range []string{"-no-stamps=true", "-incremental=true", "-isolate-methods=true", "-warm=true", "-local=true"} {
			b, _ := json.Marshal(baseCert)
			var c cert
			_ = json.Unmarshal(b, &c)
			c.Prover.Args = []string{"-no-cache=true", expArg}
			c.Result.Verdict = verdictProved
			p := writeCert(t, "k03_"+strings.Trim(expArg, "-=true")+".json", c)
			if rc := recheckCert(p, gnoPath, "", false, false); rc == 0 {
				t.Errorf("recheckCert accepted upgraded PROVED cert carrying experimental flag %s", expArg)
			}
		}
	})

	t.Run("K04_excerpt_path_forgery_rejected_without_pkgpath_attestation", func(t *testing.T) {
		ex := emitCert("silicon", gnoPath, vprPath, "", "gno.land/r/gnoland/boards2", true, false, []string{gnoPath}, tr, vpr, []string{"-excerpt=true", "-no-cache=true"})
		exPath := writeCert(t, "k04_excerpt.json", *ex)
		prevPkg := recheckPkgPath
		defer func() { recheckPkgPath = prevPkg }()
		recheckPkgPath = ""
		if rc := recheckCert(exPath, gnoPath, "", false, false); rc == 0 {
			t.Error("recheckCert accepted forged -excerpt package.path without PKGPATH, gnomod.toml, excerpt pairing, or -pkgpath confirmation")
		}
		// Explicit -pkgpath confirmation reproduces cleanly.
		recheckPkgPath = "gno.land/r/gnoland/boards2"
		if rc := recheckCert(exPath, gnoPath, "", false, false); rc != 0 {
			t.Errorf("recheckCert with explicit matching -pkgpath should succeed, rc=%d", rc)
		}
	})
}
