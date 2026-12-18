package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A recorded call carries what decides its verdict -- its folder, flags and
// the GNOPROVE_* settings -- and never the recording switch itself.
func TestRecordCallKeepsWhatDecidesTheVerdict(t *testing.T) {
	rec := filepath.Join(t.TempDir(), "calls")
	t.Setenv("GNOPROVE_RECORD", rec)
	t.Setenv("GNOPROVE_TIMEOUT", "7s")
	orig := os.Args
	t.Cleanup(func() { os.Args = orig })
	os.Args = []string{"gnoprove", "-verify", "x.gno"}
	recordCall()
	recordCall()
	b, err := os.ReadFile(rec)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	if len(lines) != 2 {
		t.Fatalf("want 2 records, got %d", len(lines))
	}
	var c recordedCall
	if err := json.Unmarshal([]byte(lines[0]), &c); err != nil {
		t.Fatal(err)
	}
	env := strings.Join(c.Env, " ")
	if strings.Join(c.Args, " ") != "-verify x.gno" || !strings.Contains(env, "GNOPROVE_TIMEOUT=7s") || strings.Contains(env, "GNOPROVE_RECORD") {
		t.Fatalf("record %+v", c)
	}
}

// A replay proves what was recorded, where this run says: a record from a
// run with its own cache must not send the replay's verdicts there.
func TestPrefetchUsesThisRunsSettings(t *testing.T) {
	t.Setenv("GNOPROVE_CACHE", "/mine")
	t.Setenv("GNOPROVE_RECORD", "/rec")
	t.Setenv("GNOPROVE_TIMEOUT", "1s")
	env := strings.Join(prefetchEnv([]string{"GNOPROVE_CACHE=/theirs", "GNOPROVE_TIMEOUT=9s"}), " ")
	if !strings.Contains(env, "GNOPROVE_CACHE=/mine") || strings.Contains(env, "/theirs") ||
		!strings.Contains(env, "GNOPROVE_TIMEOUT=9s") || strings.Contains(env, "TIMEOUT=1s") || strings.Contains(env, "GNOPROVE_RECORD") {
		t.Fatalf("replay env: %s", env)
	}
	rec := filepath.Join(t.TempDir(), "calls")
	t.Setenv("GNOPROVE_RECORD", rec)
	recordCall()
	if b, _ := os.ReadFile(rec); strings.Contains(string(b), "GNOPROVE_CACHE") {
		t.Fatalf("a run setting was recorded: %s", b)
	}
}

func TestPrefetchSkipsCallsThatChangeFiles(t *testing.T) {
	if !skipPrefetch([]string{"-update", "x.gno"}) || skipPrefetch([]string{"-verify", "-o", "u.vpr", "x.gno"}) {
		t.Fatal("wrong skip decision")
	}
}

// The warm server's temporary name is rewritten to the caller's, whatever
// folder and suffix the server gave it.
func TestWarmTempNameRewrite(t *testing.T) {
	for in, want := range map[string]string{
		"(warm_42.vpr@12.3--12.9)":                      "(v.vpr@12.3--12.9)",
		"/var/folders/x/T/warm_7_123456.vpr@3.1":        "v.vpr@3.1",
		"Parse error in /tmp/warm_7_99.vpr, line 1":     "Parse error in v.vpr, line 1",
		"no temp name here: warm_x.vpr and swarm_1.vpr": "no temp name here: warm_x.vpr and swarm_1.vpr",
	} {
		if got := rewriteWarmTempName(in, "v.vpr"); got != want {
			t.Errorf("%q -> %q, want %q", in, got, want)
		}
	}
}
