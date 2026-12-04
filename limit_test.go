package main

import (
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// TestProverLimitFires runs a container that cannot finish under a 2 s limit:
// runDocker must return promptly, say it timed out, and leave no container.
func TestProverLimitFires(t *testing.T) {
	// Opt-in: it starts a prover container, and one prover at a time is the
	// rule on a machine that may be measuring.
	if os.Getenv("GNOPROVE_LIMIT_TEST") == "" {
		t.Skip("set GNOPROVE_LIMIT_TEST=1 to run the container limit test")
	}
	if testing.Short() {
		t.Skip("skipping live Docker test in -short mode")
	}
	if exec.Command("docker", "image", "inspect", image).Run() != nil {
		t.Skip("docker or the " + image + " image is not available")
	}
	t.Setenv("GNOPROVE_TIMEOUT", "2s")
	before := gnoproveContainers(t)
	start := time.Now()
	r := runDocker([]string{"run", "--rm", "--entrypoint", "sleep", image, "600"})
	if d := time.Since(start); d > 30*time.Second {
		t.Errorf("runDocker took %s under a 2s limit", d)
	}
	if !r.timedOut || !strings.Contains(r.text, "timed out after 2s") {
		t.Errorf("timedOut=%v text=%q", r.timedOut, r.text)
	}
	if v, why := classify(r.text); v != "backend failed" || len(why) != 1 || why[0] != "timed out after 2s" {
		t.Errorf("classify = %q %q", v, why)
	}
	// Only a container this run created counts: another process may be
	// proving at the same time, and its container is not ours to judge.
	for name := range gnoproveContainers(t) {
		if !before[name] {
			t.Errorf("container left behind: %s", name)
		}
	}
}

func gnoproveContainers(t *testing.T) map[string]bool {
	out, err := exec.Command("docker", "ps", "-a", "--filter", "name=gnoprove-", "--format", "{{.Names}}").Output()
	if err != nil {
		t.Fatal(err)
	}
	set := map[string]bool{}
	for _, n := range strings.Fields(string(out)) {
		set[n] = true
	}
	return set
}
