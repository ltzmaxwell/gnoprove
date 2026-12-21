package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// A long script can be made fast without changing it: every call it makes
// is recorded (GNOPROVE_RECORD), and the next run first replays the record
// in parallel with -prefetch, so the verdict cache holds what the script
// then asks for in order. The replay decides nothing: a stale or wrong
// record only costs time, since verdicts are keyed on what is proved.

// recordedCall is one gnoprove invocation: where it ran, with what.
type recordedCall struct {
	Dir  string   `json:"dir"`
	Env  []string `json:"env"`
	Args []string `json:"args"`
}

// runSettings say where and how a run proves, never what: the replaying
// run's own values hold, or a replay would fill another run's cache.
var runSettings = map[string]bool{
	"GNOPROVE_RECORD": true, "GNOPROVE_CACHE": true, "GNOPROVE_SLOTS": true, "GNOPROVE_SLOT_DIR": true,
	"GNOPROVE_WARM": true, "GNOPROVE_WARM_DIR": true, "GNOPROVE_JVM_HEAP": true, "GNOPROVE_ROUND": true,
}

// prefetchAllowedEnv lists the only recorded environment variables that
// recordCall records and prefetchEnv allows a JSONL record to supply.
// Solver binaries, jars, host routing (PATH, DOCKER_HOST, GNOPROVE_LOCAL,
// GNOPROVE_SILICON_JAR, GNOPROVE_HOST_Z3, Z3, GNOPROVE_Z3) and dynamic linker
// overrides are never taken from a recorded file.
var prefetchAllowedEnv = map[string]bool{
	"GNOROOT":                    true,
	"GNOPATH":                    true,
	"GNOPROVE_TIMEOUT":           true,
	"GNOPROVE_TRANSLATE_TIMEOUT": true,
	"GNOPROVE_TYPEBOUND":         true,
	"GNOPROVE_EXPERIMENTAL":      true,
}

// A timeout is never a cached verdict: a later run may have the time. Within
// one round of a script (GNOPROVE_ROUND, a folder the script owns) it is
// remembered, so the in-order pass does not wait again for what its prefetch
// just waited for. A remembered timeout is still a timeout: never a pass.
func roundTimeoutPath(key string) string {
	dir := os.Getenv("GNOPROVE_ROUND")
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, key[:32]+"-"+strconv.FormatInt(int64(siliconLimit()), 36)+".timeout")
}

func roundTimeout(key string) (siliconResult, bool) {
	p := roundTimeoutPath(key)
	if p == "" {
		return siliconResult{}, false
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return siliconResult{}, false
	}
	return siliconResult{code: -1, timedOut: true, text: string(b)}, true
}

func noteRoundTimeout(key string, r siliconResult) {
	if p := roundTimeoutPath(key); p != "" {
		_ = os.WriteFile(p, []byte(r.text), 0o644)
	}
}

// recordCall appends this invocation to $GNOPROVE_RECORD, if it is set.
func recordCall() {
	path := os.Getenv("GNOPROVE_RECORD")
	if path == "" {
		return
	}
	dir, _ := os.Getwd()
	c := recordedCall{Dir: dir, Args: os.Args[1:]}
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		if prefetchAllowedEnv[k] && !runSettings[k] {
			c.Env = append(c.Env, kv)
		}
	}
	sort.Strings(c.Env)
	b, err := json.Marshal(c)
	if err != nil {
		return
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	_, _ = f.Write(append(b, '\n')) // one write: appends from parallel calls do not interleave
	f.Close()
}

// prefetchSkips are calls a replay must not repeat: they change files.
var prefetchSkips = map[string]bool{"-update": true, "-warm-stop": true, "-emit-lean-manifest": true, "-lsp": true}

// runPrefetch replays the calls recorded in path, jobs at a time, longest
// first by the times the last replay took; it prints a summary only.
func runPrefetch(path string, jobs int) int {
	f, err := os.Open(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "prefetch: %v\n", err)
		return 1
	}
	var calls []recordedCall
	var keys []string
	seen := map[string]bool{}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<24)
	for sc.Scan() {
		var c recordedCall
		if json.Unmarshal(sc.Bytes(), &c) != nil || seen[sc.Text()] || skipPrefetch(c.Args) {
			continue
		}
		seen[sc.Text()] = true
		calls = append(calls, c)
		keys = append(keys, sc.Text())
	}
	f.Close()

	timesPath := path + ".times"
	times := map[string]float64{}
	if b, err := os.ReadFile(timesPath); err == nil {
		_ = json.Unmarshal(b, &times)
	}
	order := make([]int, len(calls))
	for i := range order {
		order[i] = i
	}
	// Unknown first (likely new, so uncached), then the slowest.
	rank := func(i int) float64 {
		if t, ok := times[keys[i]]; ok {
			return t
		}
		return 1e9
	}
	sort.SliceStable(order, func(a, b int) bool { return rank(order[a]) > rank(order[b]) })

	self, err := os.Executable()
	if err != nil {
		fmt.Fprintf(os.Stderr, "prefetch: %v\n", err)
		return 1
	}
	var mu sync.Mutex
	newTimes := map[string]float64{}
	work := make(chan int)
	var wg sync.WaitGroup
	start := time.Now()
	for w := 0; w < max(1, jobs); w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range work {
				c := calls[i]
				cmd := exec.Command(self, c.Args...)
				cmd.Dir = c.Dir
				cmd.Env = prefetchEnv(c.Env)
				t0 := time.Now()
				_ = cmd.Run() // output is not read: the cache is what this fills
				mu.Lock()
				newTimes[keys[i]] = time.Since(t0).Seconds()
				mu.Unlock()
			}
		}()
	}
	for _, i := range order {
		work <- i
	}
	close(work)
	wg.Wait()
	if b, err := json.Marshal(newTimes); err == nil {
		_ = os.WriteFile(timesPath, b, 0o644)
	}
	fmt.Printf("prefetch: %d calls, %d at a time, %s\n", len(calls), jobs, time.Since(start).Round(time.Second))
	return 0
}

func skipPrefetch(args []string) bool {
	for _, a := range args {
		if prefetchSkips[strings.SplitN(a, "=", 2)[0]] {
			return true
		}
	}
	return false
}

// prefetchEnv is this environment with ONLY allowlisted recorded variables
// (prefetchAllowedEnv) applied from rec, never recording and never permitting
// a recorded file to override PATH, DOCKER_HOST, solver binaries, or run settings.
func prefetchEnv(rec []string) []string {
	var env []string
	recKeys := map[string]bool{}
	var filteredRec []string
	for _, kv := range rec {
		k, _, ok := strings.Cut(kv, "=")
		if !ok || runSettings[k] || !prefetchAllowedEnv[k] {
			continue
		}
		recKeys[k] = true
		filteredRec = append(filteredRec, kv)
	}
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		if k == "GNOPROVE_RECORD" {
			continue
		}
		if recKeys[k] {
			continue
		}
		env = append(env, kv)
	}
	env = append(env, filteredRec...)
	return env
}
