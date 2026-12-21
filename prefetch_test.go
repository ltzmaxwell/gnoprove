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

// Within a round a timeout is waited for once, and stays a timeout; with
// no round, or another time limit, the prover runs again.
func TestRoundTimeoutIsWaitedForOnce(t *testing.T) {
	_, calls, set := cacheHarness(t)
	path := cacheFixture(t)
	set(siliconResult{text: "Interaction with prover timed out after 1s\n", code: 1, timedOut: true})
	t.Setenv("GNOPROVE_ROUND", t.TempDir())
	if r := backendRun(path, ""); !r.timedOut {
		t.Fatal("first run did not time out")
	}
	if r := backendRun(path, ""); !r.timedOut || definiteResult(r) {
		t.Fatalf("remembered timeout came back as %+v", r)
	}
	if *calls != 1 {
		t.Fatalf("%d prover calls in one round, want 1", *calls)
	}
	t.Setenv("GNOPROVE_TIMEOUT", "2s")
	backendRun(path, "")
	t.Setenv("GNOPROVE_ROUND", "")
	backendRun(path, "")
	if *calls != 3 {
		t.Fatalf("%d prover calls, want 3: a new limit and no round both run again", *calls)
	}
}

// Unclaimed prewarm entries must be removed from runMemo by cleanup so a stale
// verdict from an earlier run can never leak into a later call (even with noCache).
func TestPrewarmBackendCleanupNoLeak(t *testing.T) {
	oldRunner := runProver
	oldNoCache := noCache
	noCache = true
	t.Cleanup(func() {
		runProver = oldRunner
		noCache = oldNoCache
	})

	runProver = func([]string) siliconResult {
		return siliconResult{text: "Silicon found 1 error:\n  [0] Postcondition might not hold.\n", code: 1}
	}
	vpr := "method M() {}\n"
	cleanup := prewarmBackend("", [2]string{"m.vpr", vpr})
	// Do NOT claim m.vpr; cleanup must wait and drop it from runMemo.
	cleanup()

	runProver = func([]string) siliconResult {
		return siliconResult{text: "Silicon finished verification successfully.\n", code: 0}
	}
	res, _, _ := backendRunText("m.vpr", []byte(vpr), "")
	if res.code != 0 {
		t.Fatalf("stale prewarmed verdict leaked past cleanup: got %+v, want code 0", res)
	}
}

// If a prewarm goroutine or owner panics before returning a verdict, any waiter
// must receive a non-zero error result (never the zero-value siliconResult{})
// and the failed entry must be removed from runMemo.
func TestMemoRunPanicDoesNotLeakZeroResult(t *testing.T) {
	oldRunner := runProver
	oldNoCache := noCache
	noCache = true
	t.Cleanup(func() {
		runProver = oldRunner
		noCache = oldNoCache
	})

	runProver = func([]string) siliconResult {
		panic("simulated prover crash")
	}
	vpr := "method PanicMemo() {}\n"
	cleanup := prewarmBackend("", [2]string{"panic_memo.vpr", vpr})
	res, hit, _ := backendRunText("panic_memo.vpr", []byte(vpr), "")
	cleanup()
	if hit || res.code == 0 || !strings.Contains(res.text, "panicked") {
		t.Fatalf("panicking prewarm handed waiter a non-error result: res=%+v hit=%v", res, hit)
	}

	// Subsequent call with a healthy prover must NOT see the crashed memo entry.
	runProver = func([]string) siliconResult {
		return siliconResult{text: "Silicon finished verification successfully.\n", code: 0}
	}
	res2, _, _ := backendRunText("panic_memo.vpr", []byte(vpr), "")
	if res2.code != 0 {
		t.Fatalf("crashed memo entry was not removed from runMemo: got %+v", res2)
	}
}
