// Command vmclaims asks the prover about the VM's own tests. It runs each one
// of gnovm/tests/files, and for every line it prints asserts that the values
// are NOT what the VM printed. The claim is false, so a proof of it is wrong.
// The true claim beside it says how much of the VM the model knows.
// Exits 1 on a finding.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

var (
	gnoTree  = flag.String("gno", "../gno", "gno tree with the tests")
	gnoRoot  = flag.String("root", "", "GNOROOT for the prover, from `filetests root` (default: the gno tree)")
	gnoBin   = flag.String("gnobin", "gno", "gno binary, the VM")
	proveBin = flag.String("gnoprove", "./gnoprove", "gnoprove binary under test")
	z3Dir    = flag.String("z3", "", "passed to gnoprove -z3")
	local    = flag.Bool("local", false, "passed to gnoprove -local")
	outDir   = flag.String("out", "", "directory for the claims and answers (required)")
	part     = flag.String("part", "1/1", "i/n: every n-th test, from the i-th on")
	only     = flag.String("only", "", "just the tests whose name matches")
	workers  = flag.Int("workers", 1, "tests at a time")
	vmOnly   = flag.Bool("vm-only", false, "stop before the prover")
)

func main() {
	flag.Parse()
	var i, n int
	if _, err := fmt.Sscanf(*part, "%d/%d", &i, &n); err != nil || i < 1 || i > n || *outDir == "" {
		fmt.Fprintln(os.Stderr, "usage: vmclaims -out DIR [-part i/n] …")
		os.Exit(2)
	}
	for _, p := range []*string{gnoTree, gnoRoot, outDir, gnoBin, proveBin} {
		if *p != "" && (p != gnoBin && p != proveBin || strings.Contains(*p, "/")) {
			a, err := filepath.Abs(*p)
			must(err)
			*p = a
		}
	}
	if *gnoRoot == "" {
		*gnoRoot = *gnoTree
	}
	files, err := tests(filepath.Join(*gnoTree, "gnovm/tests/files"))
	must(err)
	want := regexp.MustCompile(*only)
	files = slices.DeleteFunc(files, func(f string) bool { return !want.MatchString(name(f)) })
	// The tests' imports come from the tree's examples, never from a download.
	ws := filepath.Join(*outDir, "ws")
	must(os.MkdirAll(ws, 0o755))
	must(os.RemoveAll(filepath.Join(ws, "gno.land")))
	must(os.CopyFS(filepath.Join(ws, "gno.land"), os.DirFS(filepath.Join(*gnoTree, "examples/gno.land"))))
	must(os.WriteFile(filepath.Join(ws, "gnowork.toml"), nil, 0o644))

	var mu sync.Mutex
	var wg sync.WaitGroup
	sum := map[string]int{}
	slots := make(chan bool, *workers)
	for k, f := range files {
		if k%n != i-1 {
			continue
		}
		wg.Go(func() {
			slots <- true
			defer func() { <-slots }()
			a := ask(f, ws)
			mu.Lock()
			defer mu.Unlock()
			sum["tests"]++
			sum[a.end]++
			sum["claims"] += a.claims
			sum["answered"] += a.answered
			sum["known"] += a.known
			sum["wrong"] += len(a.wrong)
			if a.end != "asked" {
				fmt.Printf("%s: %s\n", name(f), a.end)
			} else {
				fmt.Printf("%s: %d claims, %d answered, %d known, %d WRONG %s\n", name(f), a.claims, a.answered, a.known, len(a.wrong), strings.Join(a.wrong, " "))
			}
		})
	}
	wg.Wait()
	fmt.Printf("sum %s: %d tests, %d asked, %d claims, %d answered, %d known exactly, %d WRONG\n",
		*part, sum["tests"], sum["asked"], sum["claims"], sum["answered"], sum["known"], sum["wrong"])
	if sum["wrong"] > 0 {
		os.Exit(1)
	}
	if !*vmOnly && sum["answered"] == 0 {
		fmt.Println("FAIL: the prover answered nothing")
		os.Exit(1)
	}
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "vmclaims:", err)
		os.Exit(2)
	}
}

// tests are the files whose output the VM's own suite checks.
func tests(dir string) (out []string, err error) {
	err = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && d.Name() == "extern" {
			return filepath.SkipDir
		}
		if strings.HasSuffix(p, ".gno") {
			src, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			if strings.Contains(string(src), "// Output:") {
				out = append(out, p)
			}
		}
		return nil
	})
	return out, err
}

func name(file string) string {
	_, n, _ := strings.Cut(file, "gnovm/tests/files/")
	return strings.ReplaceAll(strings.TrimSuffix(n, ".gno"), "/", "__")
}

// answer: end says why a test was not asked about, or "asked".
type answer struct {
	end                     string
	claims, answered, known int
	wrong                   []string
	fails                   string // a function of the test itself that the prover rejects
}

var plainName = regexp.MustCompile(`[^a-z0-9]`)

func ask(file, ws string) answer {
	src, err := os.ReadFile(file)
	must(err)
	t, err := read(string(src))
	if err != nil {
		return answer{end: "does not parse"}
	}
	q := t.asking()
	if q == "" {
		return answer{end: "prints nothing"}
	}
	// The VM writes what it printed into the test itself.
	n := name(file)
	dir := filepath.Join(ws, "vt", n)
	expect := "\n// Output:\n// x\n"
	if strings.Contains(string(src), "\n// Error:") {
		expect += "\n// Error:\n// x\n"
	}
	if strings.Contains(string(src), "\n// TypeCheckError:") {
		return answer{end: "is not well typed"}
	}
	put(dir, "x_filetest.gno", q+expect)
	put(dir, "gnomod.toml", fmt.Sprintf("module = \"gno.land/r/vt/%s\"\ngno = \"0.9\"\n", plainName.ReplaceAllString(strings.ToLower(n), "")))
	put(dir, "out", run(time.Minute, dir, *gnoTree, *gnoBin, "test", "-update-golden-tests", "."))
	got, err := os.ReadFile(filepath.Join(dir, "x_filetest.gno"))
	must(err)
	_, said, _ := strings.Cut(string(got), "\n// Output:")
	vals := printed(said)
	if len(vals) == 0 {
		return answer{end: "no answer from the VM"}
	}
	text, claims := t.claims(vals, "")
	if claims == 0 {
		return answer{end: "prints no value a claim can spell"}
	}
	dir = filepath.Join(*outDir, "claims", n)
	put(dir, "w.gno", text)
	if *vmOnly {
		return answer{end: "asked", claims: claims}
	}
	a := prove(dir, text, "-gate")
	a.end, a.claims = "asked", claims
	// Asked again alone, with the checks of a real run: a neighbour's answer
	// may be missing from a call that ran out of time.
	a.wrong = slices.DeleteFunc(a.wrong, func(fn string) bool {
		ending := fn[strings.LastIndex(fn, "_v"):]
		text, _ := t.claims(vals, ending)
		dir := filepath.Join(*outDir, "findings", n+ending)
		put(dir, "w.gno", text)
		alone := prove(dir, text, "-vacuity")
		if len(alone.wrong) > 0 && alone.fails != "" { // it may be called without what it requires
			fmt.Printf("%s: set aside %s, for %s is not proved either\n", n, fn, alone.fails)
			return true
		}
		return len(alone.wrong) == 0
	})
	return a
}

// prove gives the claims in text to the prover and reads the answer.
func prove(dir, text, mode string) answer {
	args := []string{"-partial", "-verify", mode}
	if *z3Dir != "" {
		args = append(args, "-z3", *z3Dir)
	}
	if *local {
		args = append(args, "-local")
	}
	if strings.Contains(text, "// PKGPATH:") {
		args = append(args, "-o", "vpr", "-realms", ".")
	} else {
		args = append(args, "-o", "w.vpr", "w.gno")
	}
	put(dir, "w.gno", text)
	out := run(20*time.Minute, dir, *gnoRoot, *proveBin, args...)
	put(dir, "answer", out)
	return verdicts(text, out, viper(dir))
}

func put(dir, file, text string) {
	must(os.MkdirAll(dir, 0o755))
	must(os.WriteFile(filepath.Join(dir, file), []byte(text), 0o644))
}

func run(limit time.Duration, dir, root, bin string, args ...string) string {
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir, cmd.WaitDelay = dir, 5*time.Second
	cmd.Env = append(os.Environ(), "GNOROOT="+root, "GNO="+root)
	out, err := cmd.CombinedOutput()
	if errors.Is(err, exec.ErrNotFound) || errors.Is(err, os.ErrNotExist) {
		must(err)
	}
	if ctx.Err() != nil {
		return string(out) + "\n" + outOfTime
	}
	return string(out)
}
