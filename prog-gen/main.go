// Command prog-gen hunts wrong proofs with random programs. It writes small
// Gno functions of no arguments, takes each one's result V from the VM, and
// asks gnoprove to prove `result != V`. The promise is false, so an accepted
// one is a wrong proof. Deterministic for a seed; exits 1 on a finding.
package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
)

// prog is one generated program and what is known of it.
type prog struct {
	id     int
	src    string
	val    string // the VM's result
	panics bool   // the VM stopped it: the false promise is nopanic
}

var (
	seed     = flag.Int64("seed", 1, "seed of the programs")
	count    = flag.Int("n", 100, "programs to write")
	only     = flag.String("only", "", "just these programs of the seed, comma-separated")
	outDir   = flag.String("out", "", "directory for the programs and findings (required)")
	proveBin = flag.String("gnoprove", "./gnoprove", "gnoprove binary under test")
	gnoBin   = flag.String("gno", "gno", "gno binary, the VM")
	z3Dir    = flag.String("z3", "", "passed to gnoprove -z3")
	batch    = flag.Int("batch", 12, "programs per prover call; a call out of time is split once")
	power    = flag.Bool("power", false, "also try the true promise, result == V: how many programs the model knows exactly")
	vmOnly   = flag.Bool("vm-only", false, "stop before the prover")
)

func main() {
	flag.Parse()
	if *outDir == "" {
		fmt.Fprintln(os.Stderr, "prog-gen: -out is required")
		os.Exit(2)
	}
	must(os.MkdirAll(*outDir, 0o755))
	abs := func(p string) string { a, err := filepath.Abs(p); must(err); return a }
	*outDir = abs(*outDir)
	if strings.Contains(*proveBin, "/") {
		*proveBin = abs(*proveBin)
	}

	why := map[string]int{}
	var ps []*prog
	for id := range *count {
		if *only != "" && !slices.Contains(strings.Split(*only, ","), fmt.Sprint(id)) {
			continue
		}
		p := &prog{id: id, src: program(*seed, id)}
		if err := wellTyped(p.src); err != nil {
			why["not well typed: "+shape(err.Error())]++
			continue
		}
		ps = append(ps, p)
	}
	typed := len(ps)
	ps = runVM(ps, why)
	ran := len(ps)
	ps = translated(ps, why)
	npanic := 0
	for _, p := range ps {
		if p.panics {
			npanic++
		}
	}
	fmt.Printf("seed %d: %d written, %d well typed, %d ran on the VM, %d of those translated (%d of them panic)\n",
		*seed, *count, typed, ran, len(ps), npanic)
	report(why)
	if len(ps) == 0 {
		fmt.Println("FAIL: nothing to test")
		os.Exit(1)
	}
	if *vmOnly {
		return
	}

	var tested, atPromise, open, found int
	bad := map[string]int{}
	for chunk := range slices.Chunk(ps, *batch) {
		verdicts := gate(chunk, falsePromise, true)
		for _, p := range chunk {
			switch v := verdicts[p.id]; {
			case v == noAnswer:
				open++
			case strings.HasPrefix(v, malformed):
				open++
				bad[v]++
			case v != accepted:
				tested++
				if strings.Contains(v, "Postcondition of") {
					atPromise++
				}
			default:
				tested++
				if confirm(p) {
					found++
				}
			}
		}
	}
	fmt.Printf("%d false promises answered (%d rejected at the promise itself), %d without an answer, %d FINDINGS\n",
		tested, atPromise, open, found)
	report(bad)
	if *power {
		exact, asked := 0, 0
		for chunk := range slices.Chunk(ps, *batch) {
			chunk = slices.DeleteFunc(slices.Clone(chunk), func(p *prog) bool { return p.panics })
			asked += len(chunk)
			for _, v := range gate(chunk, truePromise, true) {
				if v == accepted {
					exact++
				}
			}
		}
		fmt.Printf("%d of %d true promises proved\n", exact, asked)
	}
	if found > 0 {
		os.Exit(1)
	}
	if tested == 0 {
		fmt.Println("FAIL: the prover answered nothing")
		os.Exit(1)
	}
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "prog-gen:", err)
		os.Exit(2)
	}
}

var (
	digits = regexp.MustCompile(`[0-9]+`)
	quoted = regexp.MustCompile(`"[^"]*"`)
)

// shape is a message without what differs from program to program.
func shape(s string) string {
	s, _, _ = strings.Cut(strings.TrimSpace(s), "\n")
	s = digits.ReplaceAllString(quoted.ReplaceAllString(s, `"…"`), "N")
	return s[:min(len(s), 110)]
}

func report(why map[string]int) {
	var keys []string
	for k := range why {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(a, b string) int {
		if why[a] != why[b] {
			return why[b] - why[a]
		}
		return strings.Compare(a, b)
	})
	for _, k := range keys[:min(len(keys), 25)] {
		fmt.Printf("  %4d dropped, %s\n", why[k], k)
	}
}

func falsePromise(p *prog) string {
	if p.panics {
		return "// @ nopanic\n"
	}
	return "// @ ensures result != " + p.val + "\n"
}

func truePromise(p *prog) string { return "// @ ensures result == " + p.val + "\n" }

// source is one file of these programs, each with a promise on its P function.
func source(ps []*prog, promise func(*prog) string) string {
	var b strings.Builder
	b.WriteString("package pg\n")
	for _, p := range ps {
		head := fmt.Sprintf("\nfunc P%d(", p.id)
		b.WriteString("\n" + strings.Replace(p.src, head, "\n"+promise(p)+head[1:], 1))
	}
	return b.String()
}

func run(limit time.Duration, dir, bin string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir, cmd.WaitDelay = dir, 5*time.Second
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	if errors.Is(err, exec.ErrNotFound) || errors.Is(err, os.ErrNotExist) {
		must(err)
	}
	if ctx.Err() != nil {
		err = ctx.Err()
	}
	return out.String(), err
}

// translated keeps the programs gnoprove does not refuse. One at a time: a
// refusal, or a malformed output, costs a whole file.
func translated(ps []*prog, why map[string]int) []*prog {
	msgs := make([]string, len(ps))
	var wg sync.WaitGroup
	slots := make(chan bool, max(1, runtime.NumCPU()/2))
	for i, p := range ps {
		wg.Go(func() {
			slots <- true
			defer func() { <-slots }()
			dir := filepath.Join(*outDir, "tr", fmt.Sprint(p.id))
			must(os.MkdirAll(dir, 0o755))
			must(os.WriteFile(filepath.Join(dir, "p.gno"), []byte(source([]*prog{p}, falsePromise)), 0o644))
			out, err := run(time.Minute, dir, *proveBin, "-o", "p.vpr", "p.gno")
			if err != nil {
				msgs[i] = "x"
				for l := range strings.Lines(out) {
					if _, m, ok := strings.Cut(l, "p.gno:"); ok {
						msgs[i] = shape(m)
						break
					}
				}
				if msgs[i] == "x" {
					msgs[i] = shape(out)
				}
			}
		})
	}
	wg.Wait()
	var ok []*prog
	for i, p := range ps {
		if msgs[i] != "" {
			why["refused: "+msgs[i]]++
			continue
		}
		ok = append(ok, p)
	}
	return ok
}

var vmLine = regexp.MustCompile(`(?m)^@P([0-9]+) (ok|panic) (-?[0-9]+)$`)

// vmCrash is the VM itself failing: a panic of the program is recovered.
var vmCrash = regexp.MustCompile(`(?m)^panic: .*$`)

// runVM fills in each program's result. A file the VM rejects or never
// finishes is halved until the program to blame is alone, and dropped.
func runVM(ps []*prog, why map[string]int) []*prog {
	var mu sync.Mutex
	var ok []*prog
	var wg sync.WaitGroup
	slots := make(chan bool, max(1, runtime.NumCPU()/3))
	var ask func(ps []*prog)
	ask = func(ps []*prog) {
		slots <- true
		out, err := vm(ps)
		<-slots
		got := map[string][]string{}
		for _, m := range vmLine.FindAllStringSubmatch(out, -1) {
			got[m[1]] = m
		}
		if err == nil && len(got) == len(ps) {
			mu.Lock()
			defer mu.Unlock()
			for _, p := range ps {
				m := got[fmt.Sprint(p.id)]
				p.panics, p.val = m[2] == "panic", m[3]
				ok = append(ok, p)
			}
			return
		}
		if len(ps) == 1 {
			mu.Lock()
			defer mu.Unlock()
			msg := shape(out)
			if m := vmCrash.FindString(out); m != "" {
				msg = "CRASH " + shape(m)
			}
			if errors.Is(err, context.DeadlineExceeded) {
				msg = "no end"
			}
			why["VM: "+msg]++
			return
		}
		for half := range slices.Chunk(ps, (len(ps)+1)/2) {
			wg.Go(func() { ask(half) })
		}
	}
	for chunk := range slices.Chunk(ps, 50) {
		wg.Go(func() { ask(chunk) })
	}
	wg.Wait()
	slices.SortFunc(ok, func(a, b *prog) int { return a.id - b.id })
	return ok
}

func vm(ps []*prog) (string, error) {
	dir := filepath.Join(*outDir, "vm", fmt.Sprintf("%d_%d", ps[0].id, len(ps)))
	must(os.MkdirAll(dir, 0o755))
	var t strings.Builder
	t.WriteString("package pg\n\nimport \"testing\"\n\nfunc TestAll(t *testing.T) {\n")
	for _, p := range ps {
		fmt.Fprintf(&t, "\tfunc() {\n\t\tdefer func() {\n\t\t\tif recover() != nil {\n\t\t\t\tprintln(\"@P%d panic 0\")\n\t\t\t}\n\t\t}()\n\t\tr := P%d()\n\t\tprintln(\"@P%d ok\", r)\n\t}()\n", p.id, p.id, p.id)
	}
	t.WriteString("}\n")
	for name, text := range map[string]string{
		"p.gno":       source(ps, func(*prog) string { return "" }),
		"p_test.gno":  t.String(),
		"gnomod.toml": "module = \"gno.land/p/gnoprove/pg\"\n\ngno = \"0.9\"\n",
	} {
		must(os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644))
	}
	return run(time.Minute, dir, *gnoBin, "test", "-v", ".")
}

const (
	accepted = "accepted"
	noAnswer = ""
)

var (
	errorLine = regexp.MustCompile(`(?m)^\S+\.gno:(?:[0-9]+:)? in (\S+): \[ *[0-9]+\] (.*)$`)
	owner     = regexp.MustCompile(`^\(?[PhS]([0-9]+)`)
)

// malformed marks a program whose Viper the prover cannot read. It proves
// nothing, but costs every other program of its file an answer.
const malformed = "malformed: "

// gate asks the prover once about many programs: each one's first error, or
// accepted. A call that names no function and does not pass answers nothing.
func gate(ps []*prog, promise func(*prog) string, split bool) map[int]string {
	v := map[int]string{}
	if len(ps) == 0 {
		return v
	}
	dir := filepath.Join(*outDir, "gate")
	must(os.MkdirAll(dir, 0o755))
	name := fmt.Sprintf("b%d_%d", ps[0].id, len(ps))
	must(os.WriteFile(filepath.Join(dir, name+".gno"), []byte(source(ps, promise)), 0o644))
	args := []string{"-verify", "-gate"}
	if *z3Dir != "" {
		args = append(args, "-z3", *z3Dir)
	}
	out, err := run(15*time.Minute, dir, *proveBin, append(args, "-o", name+".vpr", name+".gno")...)
	must(os.WriteFile(filepath.Join(dir, name+".out"), []byte(out), 0o644))
	rejected := errorLine.FindAllStringSubmatch(out, -1)
	ask := func(ps []*prog, split bool) {
		for id, x := range gate(ps, promise, split) {
			v[id] = x
		}
	}
	// A proof that fails says "might"; anything else is about the file.
	unread := ""
	for _, m := range rejected {
		if strings.Contains(m[2], " might ") {
			continue
		}
		unread = malformed + shape(m[2])
		if o := owner.FindStringSubmatch(m[1]); o != nil {
			id := 0
			fmt.Sscan(o[1], &id)
			v[id] = unread
		}
	}
	rest := slices.DeleteFunc(slices.Clone(ps), func(p *prog) bool { return v[p.id] != "" })
	if len(rest) < len(ps) {
		ask(rest, split)
		return v
	}
	if unread != "" { // in a closure, whose name says nothing of its program
		if len(ps) == 1 {
			v[ps[0].id] = unread
			return v
		}
		for half := range slices.Chunk(ps, (len(ps)+1)/2) {
			ask(half, split)
		}
		return v
	}
	if err != nil && len(rejected) == 0 {
		if split && len(ps) > 1 {
			for half := range slices.Chunk(ps, (len(ps)+1)/2) {
				ask(half, false)
			}
		}
		return v
	}
	for _, p := range ps {
		v[p.id] = accepted
	}
	for _, m := range rejected {
		id := 0
		if n, _ := fmt.Sscanf(m[1], "P%d", &id); n == 1 && v[id] == accepted {
			v[id] = m[2]
		}
	}
	return v
}

var verifiedLine = regexp.MustCompile(`(?m)^verified [1-9]`)

// confirm asks again about one accepted program, alone and with the checks a
// real run makes, and keeps what is needed to reproduce a finding.
func confirm(p *prog) bool {
	dir := filepath.Join(*outDir, "findings", fmt.Sprintf("s%d_p%d", *seed, p.id))
	must(os.MkdirAll(dir, 0o755))
	must(os.WriteFile(filepath.Join(dir, "witness.gno"), []byte(source([]*prog{p}, falsePromise)), 0o644))
	args := []string{"-verify", "-vacuity"}
	if *z3Dir != "" {
		args = append(args, "-z3", *z3Dir)
	}
	out, err := run(15*time.Minute, dir, *proveBin, append(args, "-o", "witness.vpr", "witness.gno")...)
	must(os.WriteFile(filepath.Join(dir, "gnoprove.out"), []byte(out), 0o644))
	// The program's helpers may fail on their own; that excuses nothing here.
	hit := verifiedLine.MatchString(out)
	if err != nil && errorLine.MatchString(out) {
		hit = true
		for _, m := range errorLine.FindAllStringSubmatch(out, -1) {
			if m[1] == fmt.Sprintf("P%d", p.id) || !strings.Contains(m[2], " might ") {
				hit = false
			}
		}
	}
	word := "accepted in the batch, not alone"
	if hit {
		word = "FINDING"
	}
	fmt.Printf("%s: P%d, VM result %s, panics %v: %s\n", word, p.id, p.val, p.panics, dir)
	return hit
}
