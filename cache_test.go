package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// cacheHarness points the cache at a scratch directory and replaces docker
// with a counter, so the test exercises the key, replay and store logic.
func cacheHarness(t *testing.T) (*bytes.Buffer, *int, func(siliconResult)) {
	t.Helper()
	t.Setenv("GNOPROVE_CACHE", t.TempDir())
	oldImage, oldNoCache, oldOut, oldRun := image, noCache, cacheOut, runProver
	var log bytes.Buffer
	image, noCache, cacheOut = pinnedImage, false, &log
	calls := 0
	set := func(r siliconResult) {
		runProver = func([]string) siliconResult { calls++; return r }
	}
	t.Cleanup(func() {
		image, noCache, cacheOut, runProver = oldImage, oldNoCache, oldOut, oldRun
	})
	return &log, &calls, set
}

func cacheFixture(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "x.vpr")
	if err := os.WriteFile(path, []byte("method m()\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func cacheEntries(t *testing.T, dir string) []string {
	t.Helper()
	ents, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range ents {
		out = append(out, filepath.Join(dir, e.Name()))
	}
	return out
}

func TestCacheReplaysValidatesAndStores(t *testing.T) {
	log, calls, set := cacheHarness(t)
	path := cacheFixture(t)
	answer := "Silicon found no errors\nVerification completed successfully\n"
	set(siliconResult{text: answer})

	a := backendRun(path, "")
	if *calls != 1 {
		t.Fatalf("first run: %d calls, want 1", *calls)
	}
	b := backendRun(path, "")
	if *calls != 1 {
		t.Fatalf("second run: %d calls, want 1 (replay)", *calls)
	}
	if b.text != a.text || b.code != a.code || b.timedOut != a.timedOut {
		t.Fatalf("replayed result differs: %+v vs %+v", b, a)
	}
	if !strings.Contains(log.String(), "cache: verdict replayed") {
		t.Fatalf("no replay line in %q", log.String())
	}

	dir := os.Getenv("GNOPROVE_CACHE")
	ents := cacheEntries(t, dir)
	if len(ents) != 1 {
		t.Fatalf("%d cache entries, want 1", len(ents))
	}
	data, err := os.ReadFile(ents[0])
	if err != nil {
		t.Fatal(err)
	}
	var e cacheEntry
	if err := json.Unmarshal(data, &e); err != nil {
		t.Fatal(err)
	}
	e.Text = "X" + e.Text[1:]
	if data, err = json.Marshal(e); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ents[0], data, 0o644); err != nil {
		t.Fatal(err)
	}

	log.Reset()
	if got := backendRun(path, ""); got.text != answer {
		t.Fatalf("corrupt entry replayed %q", got.text)
	}
	if *calls != 2 {
		t.Fatalf("corrupt entry: %d calls, want 2", *calls)
	}
	if !strings.Contains(log.String(), "mismatch") {
		t.Fatalf("no digest mismatch line in %q", log.String())
	}
	data, err = os.ReadFile(ents[0])
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &e); err != nil {
		t.Fatal(err)
	}
	if e.Text != answer || e.TextDigest != textDigest(e.Text) {
		t.Fatalf("entry not replaced: %q %q", e.Text, e.TextDigest)
	}

	// -no-cache runs and still stores: the next ordinary run replays.
	noCache = true
	backendRun(path, "")
	if *calls != 3 {
		t.Fatalf("-no-cache: %d calls, want 3", *calls)
	}
	noCache = false
	log.Reset()
	backendRun(path, "")
	if *calls != 3 || !strings.Contains(log.String(), "replayed") {
		t.Fatalf("after -no-cache store: %d calls, log %q", *calls, log.String())
	}

	// GNOPROVE_CACHE=off disables lookup and store.
	t.Setenv("GNOPROVE_CACHE", "off")
	if got := backendRun(path, ""); got.text != answer {
		t.Fatalf("cache off returned %q", got.text)
	}
	if *calls != 4 {
		t.Fatalf("cache off: %d calls, want 4", *calls)
	}
}

func TestCacheTimeoutNotStored(t *testing.T) {
	log, calls, set := cacheHarness(t)
	path := cacheFixture(t)
	set(siliconResult{text: "Interaction with prover timed out after 1s\n", code: 1, timedOut: true})
	backendRun(path, "")
	backendRun(path, "")
	if *calls != 2 {
		t.Fatalf("%d calls, want 2 (a timeout is never cached)", *calls)
	}
	if ents := cacheEntries(t, os.Getenv("GNOPROVE_CACHE")); len(ents) != 0 {
		t.Fatalf("timeout wrote %d cache entries", len(ents))
	}
	if strings.Contains(log.String(), "replayed") {
		t.Fatalf("timeout replayed: %q", log.String())
	}
}

func TestCacheKeyCoversInputs(t *testing.T) {
	cacheHarness(t)
	z3dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(z3dir, "VERSION"), []byte("4.16.1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(z3dir, "bin")
	if err := os.Mkdir(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	a, ok := verdictKeyFor("silicon", pinnedImage, []byte("method m()\n"), "", nil)
	if !ok {
		t.Fatal("key not built")
	}
	for _, other := range []struct {
		vpr  string
		z3   string
		args []string
	}{
		{"method n()\n", "", nil},
		{"method m()\n", bin, nil},
		{"method m()\n", "", []string{"--exhaleMode", "1"}},
	} {
		b, ok := verdictKeyFor("silicon", pinnedImage, []byte(other.vpr), other.z3, other.args)
		if !ok {
			t.Fatal("key not built")
		}
		if a.key == b.key {
			t.Fatalf("key ignores an input: %+v", other)
		}
	}
}
