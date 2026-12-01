package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// TestBackendArgs pins the docker argument shape for both engines. The Carbon
// image is built once by the planner (docker/carbon/Dockerfile); the unit test
// only checks the arguments, never runs docker.
func TestBackendArgs(t *testing.T) {
	oldBackend, oldImage, oldCarbon := backend, image, carbonImage
	t.Cleanup(func() { backend, image, carbonImage = oldBackend, oldImage, oldCarbon })

	dir := t.TempDir()
	path := filepath.Join(dir, "x.vpr")
	if err := os.WriteFile(path, []byte("method m()\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	image, carbonImage = pinnedImage, pinnedCarbonImage

	backend = "silicon"
	got := backendArgs(path, dir, "")
	want := []string{"run", "--rm", "-v", dir + ":/work", "--entrypoint", "java", pinnedImage,
		"-Xss128m", "-cp", "/gobra/gobra.jar", "viper.silicon.SiliconRunner",
		"--logLevel", "ERROR", "--z3Exe", "/usr/bin/z3", "/work/x.vpr"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("silicon args:\n got %q\nwant %q", got, want)
	}

	backend = "carbon"
	got = backendArgs(path, dir, "")
	wantCarbon := []string{"run", "--rm", "-v", dir + ":/work", "--entrypoint", "java", pinnedCarbonImage,
		"-Xss128m", "-cp", "/viper/backends/viperserver.jar", "viper.carbon.Carbon",
		"--boogieExe", "/viper/boogie/Binaries/Boogie", "--z3Exe", "/usr/bin/z3", "/work/x.vpr"}
	if !reflect.DeepEqual(got, wantCarbon) {
		t.Fatalf("carbon args:\n got %q\nwant %q", got, wantCarbon)
	}

	// -z3 mounts the host solver read-only and passes --z3Exe /z3new/z3, as
	// for Silicon; extra arguments land before the generated file.
	z3bin := filepath.Join(dir, "z3bin")
	if err := os.Mkdir(z3bin, 0o755); err != nil {
		t.Fatal(err)
	}
	got = backendArgs(path, dir, z3bin, "--counterexample", "native")
	wantZ3 := []string{"run", "--rm", "-v", dir + ":/work", "-v", z3bin + ":/z3new:ro",
		"--entrypoint", "java", pinnedCarbonImage,
		"-Xss128m", "-cp", "/viper/backends/viperserver.jar", "viper.carbon.Carbon",
		"--boogieExe", "/viper/boogie/Binaries/Boogie", "--z3Exe", "/z3new/z3",
		"--counterexample", "native", "/work/x.vpr"}
	if !reflect.DeepEqual(got, wantZ3) {
		t.Fatalf("carbon -z3 args:\n got %q\nwant %q", got, wantZ3)
	}
}

// TestCacheKeyBackend: a verdict is keyed by the engine and its image, so a
// Silicon answer is never replayed as Carbon's.
func TestCacheKeyBackend(t *testing.T) {
	cacheHarness(t)
	vpr := []byte("method m()\n")
	a, ok := verdictKeyFor("silicon", pinnedImage, vpr, "", nil)
	if !ok {
		t.Fatal("silicon key not built")
	}
	b, ok := verdictKeyFor("carbon", pinnedCarbonImage, vpr, "", nil)
	if !ok {
		t.Fatal("carbon key not built")
	}
	if a.key == b.key {
		t.Fatal("silicon and carbon share a cache key")
	}
	if a.backend != "silicon" || b.backend != "carbon" {
		t.Fatalf("backend not recorded: %q %q", a.backend, b.backend)
	}
	// Same backend and image, same text: same key.
	c, ok := verdictKeyFor("carbon", pinnedCarbonImage, vpr, "", nil)
	if !ok || c.key != b.key {
		t.Fatalf("carbon key not reproducible: %q vs %q", c.key, b.key)
	}
	// The image matters too, even under the same engine name.
	d, ok := verdictKeyFor("carbon", pinnedImage, vpr, "", nil)
	if !ok || d.key == b.key {
		t.Fatalf("carbon key ignores the image: %q vs %q", d.key, b.key)
	}
}

// TestCertBackends: a certificate records every engine that produced a
// verdict, and a v2 record with only Backend is still read as Silicon's.
func TestCertBackends(t *testing.T) {
	if !hasDigest(pinnedCarbonImage) || digestOf(pinnedCarbonImage) != pinnedCarbonImage {
		t.Fatalf("the local Carbon image id is not a pinnable digest: %q", pinnedCarbonImage)
	}
	c := cert{
		Schema:  certSchema,
		Backend: certBackend{Image: pinnedImage, Z3: "image default"},
		Backends: map[string]certBackend{
			"silicon": {Image: pinnedImage, Z3: "image default"},
			"carbon":  {Image: pinnedCarbonImage, Z3: "image default"},
		},
	}
	data, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	var back cert
	if err := json.Unmarshal(data, &back); err != nil {
		t.Fatal(err)
	}
	if got := certBackendFor(back, "silicon"); got.Image != pinnedImage {
		t.Errorf("silicon record = %q", got.Image)
	}
	if got := certBackendFor(back, "carbon"); got.Image != pinnedCarbonImage {
		t.Errorf("carbon record = %q", got.Image)
	}
	// A v2 certificate has no Backends; its Backend is Silicon's.
	old := cert{Backend: certBackend{Image: pinnedImage}}
	if got := certBackendFor(old, "silicon"); got.Image != pinnedImage {
		t.Errorf("v2 silicon record = %q", got.Image)
	}
	if got := certBackendFor(old, "carbon"); got.Image != "" {
		t.Errorf("v2 certificate invented a carbon record: %q", got.Image)
	}
}

// TestCarbonOutputParsing: Carbon's success line and Silicon-shaped failure
// lines (the planner's two sample outputs) are both definite verdicts, and a
// failure line maps back to the Gno source like Silicon's.
func TestCarbonOutputParsing(t *testing.T) {
	if !definiteResult(siliconResult{text: "carbon finished verification successfully\n"}) {
		t.Error("a Carbon success is not a definite result")
	}
	fail := "Carbon found 1 error\n[0] Postcondition of f might not hold. (x.vpr@3.10--3.20)\n"
	if !definiteResult(siliconResult{text: fail}) {
		t.Error("a Carbon failure listing is not a definite result")
	}
	vpr := "method f()\n{\n  assert false\n}\n"
	got := mapBack("[0] Postcondition of f might not hold. (x.vpr@3.10--3.20)", "a.gno", vpr, nil)
	if !strings.Contains(got, "a.gno: in f:") || !strings.Contains(got, "generated:") {
		t.Errorf("Carbon failure line did not map back: %q", got)
	}
}
