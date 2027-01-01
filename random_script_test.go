package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// runRandom runs scripts/random.sh for two seeds, one of each kind, with a
// stand-in for prog-gen: $kind is plain or realm.
func runRandom(t *testing.T, gen string) (out, dir string, ok bool) {
	t.Helper()
	dir = t.TempDir()
	stub := filepath.Join(dir, "gen")
	head := "#!/bin/sh\nkind=plain; case \" $* \" in *' -realm '*) kind=realm ;; esac\n" +
		"while [ $# -gt 0 ]; do [ \"$1\" = -out ] && w=$2; shift; done\n" +
		"good() { echo 'seed 9: 30 written, 20 well typed, 19 ran on the VM, 18 of those translated (2 of them panic)'\n" +
		"echo '17 false promises answered (11 rejected at the promise itself), 1 without an answer, 0 FINDINGS'; }\n"
	if err := os.WriteFile(stub, []byte(head+gen), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("sh", "scripts/random.sh", filepath.Join(dir, "out"))
	cmd.Env = append(os.Environ(), "GEN="+stub, "BIN=/bin/true", "GNOBIN=/bin/true", "MINUTES=0", "RUN=7", "PART=3/10")
	b, err := cmd.CombinedOutput()
	return string(b), filepath.Join(dir, "out"), err == nil
}

// A machine of the random-programs job must be red for a wrong proof, for a run
// that broke, and for a kind the prover never answered; green only otherwise.
func TestRandomScriptVerdict(t *testing.T) {
	const finding = "good | sed 's/ 0 FINDINGS/ 1 FINDINGS/'; mkdir -p $w/findings/s9_p4; echo x > $w/findings/s9_p4/witness.gno; exit 1\n"
	for _, c := range []struct {
		name, gen, want string
		ok              bool
	}{
		{"clean", "good\n", "| realm | 1 | 30 | 17 | 11 | 1 | 0 | 0 | 0 |", true},
		{"wrong proof", "[ $kind = plain ] && { good; exit 0; }\n" + finding, "| realm | 1 | 30 | 17 | 11 | 1 | 0 | 0 | 1 |", false},
		{"tool broke", "[ $kind = realm ] && { good; exit 0; }\necho panic: oops; exit 2\n", "| plain | 1 | 0 | 0 | 0 | 0 | 0 | 1 | 0 |", false},
		{"exit 1 with no reason", "good; exit 1\n", "| 1 | 0 |", false},
		{"prover never answered realms", "[ $kind = plain ] && { good; exit 0; }\necho 'FAIL: the prover answered nothing'; exit 1\n", "| realm | 1 | 0 | 0 |", false},
		{"unreadable", "good; echo '     3 malformed: x'; echo '     2 malformed: y'\n", "| 1 | 5 | 0 | 0 |", true},
	} {
		out, dir, ok := runRandom(t, c.gen)
		if ok != c.ok || !strings.Contains(out, c.want) {
			t.Errorf("%s: ok %v, want %v and %q in:\n%s", c.name, ok, c.ok, c.want, out)
		}
		if _, err := os.Stat(filepath.Join(dir, "findings", "s9_p4", "witness.gno")); (err == nil) != (c.name == "wrong proof") {
			t.Errorf("%s: witness: %v", c.name, err)
		}
	}
}

// Seeds differ between machines and runs, a VM crash is counted but not shown,
// and the total is red when a machine never finished.
func TestRandomScriptSeedsAndTotal(t *testing.T) {
	out, dir, ok := runRandom(t, "good; echo '     1 VM: CRASH panic: secret detail'\n")
	log, err := os.ReadFile(filepath.Join(dir, "realm-703001.log"))
	if err != nil || !ok || !strings.Contains(out, "seed plain 703000 ") {
		t.Fatalf("ok %v, %v:\n%s", ok, err, out)
	}
	if s := string(log); strings.Contains(s+out, "secret") || !strings.Contains(s, "1 VM: CRASH") || !strings.Contains(s, "-range -realm -n 30 -seed 703001") {
		t.Errorf("log:\n%s", s)
	}
	for machines, want := range map[string]bool{"1": true, "2": false} {
		cmd := exec.Command("sh", "scripts/random.sh", "-sum", dir)
		cmd.Env = append(os.Environ(), "MACHINES="+machines)
		if b, err := cmd.CombinedOutput(); (err == nil) != want {
			t.Errorf("%s machines: %v\n%s", machines, err, b)
		}
	}
}

// Three workers share a machine: each seed once, and one that dies is red.
func TestRandomScriptWorkers(t *testing.T) {
	t.Setenv("WORKERS", "3")
	out, _, ok := runRandom(t, "good\n")
	if !ok || !strings.Contains(out, "| plain | 2 | 60 | 34 |") || !strings.Contains(out, "| realm | 1 | 30 | 17 |") {
		t.Errorf("ok %v:\n%s", ok, out)
	}
	if out, _, ok = runRandom(t, "[ $kind = plain ] && { good; exit 0; }\ngood; rm \"$(dirname \"$w\")/log\"\n"); ok || !strings.Contains(out, "a worker stopped early") {
		t.Errorf("a worker that died is green:\n%s", out)
	}
	t.Setenv("WORKERS", "2")
	if out, _, ok = runRandom(t, "good\n"); ok {
		t.Errorf("2 workers would give each one kind only:\n%s", out)
	}
}
