package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLocalSiliconArgsAndRunner(t *testing.T) {
	tmp := t.TempDir()
	jar := filepath.Join(tmp, "gobra.jar")
	z3 := filepath.Join(tmp, "z3")
	if err := os.WriteFile(jar, []byte("fake-jar-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(z3, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GNOPROVE_SILICON_JAR", jar)
	t.Setenv("GNOPROVE_HOST_Z3", z3)

	if got := defaultSiliconJar(); got != jar {
		t.Fatalf("defaultSiliconJar() = %q, want %q", got, jar)
	}
	if got := defaultHostZ3Exe(""); got != z3 {
		t.Fatalf("defaultHostZ3Exe() = %q, want %q", got, z3)
	}
	if dig := localJarDigest(jar); !strings.HasPrefix(dig, "local-jar:sha256:") {
		t.Fatalf("unexpected localJarDigest: %q", dig)
	}

	orig := localRunner
	t.Cleanup(func() { localRunner = orig })

	var captured []string
	localRunner = func(args []string) siliconResult {
		captured = append([]string{}, args...)
		return siliconResult{text: "Silicon finished verification successfully.\n", code: 0}
	}

	res := runLocalSilicon("/tmp/demo.vpr", "", "--exhaleMode", "1")
	if res.code != 0 || !strings.Contains(res.text, "successfully") {
		t.Fatalf("unexpected result: %+v", res)
	}
	joined := strings.Join(captured, " ")
	for _, want := range []string{
		"-Xss128m",
		"-cp " + jar,
		"viper.silicon.SiliconRunner",
		"--z3Exe " + z3,
		"--exhaleMode 1",
		"/tmp/demo.vpr",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("localSiliconArgs missing %q in %q", want, joined)
		}
	}
}

func TestRunDoctorPrintsReport(t *testing.T) {
	var buf bytes.Buffer
	_ = runDoctor("", "", &buf)
	out := buf.String()
	for _, want := range []string{"gnoprove doctor", "Docker + Silicon", "Local solver (-local)", "Summary:"} {
		if !strings.Contains(out, want) {
			t.Errorf("doctor output missing %q:\n%s", want, out)
		}
	}
}
