// Command prog-gen hunts wrong proofs with random programs. It writes small
// Gno functions of no arguments, takes each one's result V from the VM, and
// asks gnoprove to prove `result != V`. The promise is false, so an accepted
// one is a wrong proof. Deterministic for a seed; exits 1 on a finding.
//
// With -realm each program is part of a realm that shares state with another
// one, and a proof of one that the VM stops is wrong with no promise at all.
// Of every third the claim is about its state: the VM makes several calls and
// leaves V in a variable, and gnoprove is asked that it never holds V.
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
	"strconv"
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
	why    string // the VM's message, for a realm program it stopped
	state  string // what the VM left in the first variable after several calls
}

// ofState: the claim about program id is on the realm's state.
func ofState(id int) bool { return *realm && !*starting && id%3 == 2 }

const stateClaim = "// @ invariant "

// foreign: the realm programs of -range have no library and no other realm.
func foreign() bool { return *realm && !*inside }

var (
	seed     = flag.Int64("seed", 1, "seed of the programs")
	count    = flag.Int("n", 100, "programs to write")
	only     = flag.String("only", "", "just these programs of the seed, comma-separated")
	outDir   = flag.String("out", "", "directory for the programs and findings (required)")
	proveBin = flag.String("gnoprove", "./gnoprove", "gnoprove binary under test")
	gnoBin   = flag.String("gno", "gno", "gno binary, the VM")
	z3Dir    = flag.String("z3", "", "passed to gnoprove -z3")
	batch    = flag.Int("batch", 12, "programs per prover call; a call out of time is split once (-realm: always 1)")
	power    = flag.Bool("power", false, "also try the true promise, result == V: how many programs the model knows exactly")
	realm    = flag.Bool("realm", false, "write realm programs: package state, a library and another realm")
	vmOnly   = flag.Bool("vm-only", false, "stop before the prover")
	pairs    = flag.Bool("pairs", false, "write every pair of a type, a place and a use, instead of random programs; -n limits how many, and seeds 0, 1, 2 … take one share after the other")
	inside   = flag.Bool("range", false, "write programs of the tested range only (docs/vm-core.md)")
	alone    = flag.Bool("twists", false, "write each twist of twists.go by itself, in every place; all inside the tested range")
	starting = flag.Bool("starts", false, "write each package start of starts.go by itself, in every layout of files")
	after    = flag.Bool("after", false, "with -starts: P runs the init functions, so a library changes after its start")
	ruled    = flag.Bool("rules", false, "write functions that compute what their rule says, for -bare: is the rule read as it is written?")
	writeOut = flag.Bool("write", false, "write each program to OUT/ID/pg.gno and stop")
	bare     = flag.Bool("bare", false, "translate without the false promise, for the run check; stops before the prover")
)

func main() {
	flag.Parse()
	write := program
	if *pairs {
		write = pairProgram
		*count = min(*count, pairCount())
	}
	if *starting {
		write = startProgram
		*count = min(*count, len(starts)*startLayouts*startInits)
		*inside = true
	} else if *ruled {
		write = ruleProgram
		*inside = true
	} else if *alone {
		write = twistProgram
		*count = min(*count, len(allTwists)*twistPlaces)
	} else if *inside {
		write = insideProgram
	} else if *realm {
		write = realmProgram
	}
	if *realm || *starting || *ruled {
		// A neighbour's closure, type or kept object makes the model forget more
		// here, and would hide a wrong proof that this program has alone.
		*batch = 1
	}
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
	var ids []int
	for id := range *count {
		ids = append(ids, id)
	}
	if *pairs {
		ids = pairIDs(*seed, *count)
	}
	if *only != "" {
		ids = nil
		for _, f := range strings.Split(*only, ",") {
			id, err := strconv.Atoi(strings.TrimSpace(f))
			must(err)
			ids = append(ids, id)
		}
	}
	for _, id := range ids {
		p := &prog{id: id, src: write(*seed, id)}
		if err := wellTyped(p.src); err != nil {
			why["not well typed: "+shape(err.Error())]++
			continue
		}
		ps = append(ps, p)
	}
	if *writeOut {
		promise := falsePromise
		if *alone { // no run has said what a twist gives
			promise = func(*prog) string { return "" }
		}
		for _, p := range ps {
			writeFiles(filepath.Join(*outDir, fmt.Sprint(p.id)), map[string]string{"pg.gno": source([]*prog{p}, promise)})
		}
		fmt.Printf("seed %d: %d of %d well typed\n", *seed, len(ps), len(ids))
		report(why)
		return
	}
	typed := len(ps)
	if !*starting && !*ruled || !*bare { // the run check asks the VM itself, and these need one run each
		ps = runVM(ps, why)
	}
	ran := len(ps)
	ps = translated(ps, why)
	npanic := 0
	for _, p := range ps {
		if p.panics {
			npanic++
		}
	}
	fmt.Printf("seed %d: %d written, %d well typed, %d ran on the VM, %d of those translated (%d of them panic)\n",
		*seed, len(ids), typed, ran, len(ps), npanic)
	report(why)
	if *realm {
		stops := map[string]int{}
		for _, p := range ps {
			if p.panics {
				stops[shape(p.why)]++
			}
		}
		fmt.Println("of the programs the VM stopped, and no proof may accept:")
		report(stops)
	}
	if *inside { // nopanic is outside the range
		ps = slices.DeleteFunc(ps, func(p *prog) bool { return p.panics })
	}
	if len(ps) == 0 {
		fmt.Println("FAIL: nothing to test")
		os.Exit(1)
	}
	if *bare {
		for _, p := range ps {
			writeFiles(filepath.Join(*outDir, "one", fmt.Sprint(p.id)), testFiles([]*prog{p}, *inside))
		}
	}
	if *vmOnly || *bare {
		return
	}

	var tested, atPromise, open, found int
	bad := map[string]int{}
	for _, chunk := range slices.Collect(slices.Chunk(ps, *batch)) {
		verdicts := gate(chunk, falsePromise, true)
		for _, p := range chunk {
			switch v := verdicts[p.id]; {
			case v == noAnswer:
				open++
			case strings.HasPrefix(v, malformed), strings.HasPrefix(v, helperFails):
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
		for _, chunk := range slices.Collect(slices.Chunk(ps, *batch)) {
			chunk = slices.DeleteFunc(slices.Clone(chunk), func(p *prog) bool { return p.panics || p.state != "" })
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
		fmt.Printf("  %4d %s\n", why[k], k)
	}
}

func falsePromise(p *prog) string {
	if *bare && p.panics && *pairs {
		return "// @ nopanic\n"
	}
	if *bare {
		return ""
	}
	// Stopped at a statement of its own or of the library: a wrong proof needs
	// no promise. What pgo's code does is pgo's, unless nopanic is claimed.
	if p.panics && *realm && !strings.Contains(p.why, "): kept<") {
		return ""
	}
	if p.panics {
		return "// @ nopanic\n"
	}
	if p.state != "" && p.state != "0" { // 0 is there before any call
		return fmt.Sprintf("%sg%d_0 != %s\n", stateClaim, p.id, p.state)
	}
	if *inside {
		return insideClaim(p, false)
	}
	return "// @ ensures result != " + p.val + "\n"
}

func truePromise(p *prog) string {
	if *inside {
		return insideClaim(p, true)
	}
	return "// @ ensures result == " + p.val + "\n"
}

// source is one file of these programs, each with a promise on its P function.
func source(ps []*prog, promise func(*prog) string) string {
	var b strings.Builder
	if *realm {
		b.WriteString("// PKGPATH: " + realmPath + "\n\n")
	} else if *after || *inside && ps[0].id%2 == 1 { // some are told that they are a library, as the VM is
		b.WriteString("// PKGPATH: " + libraryPath + "\n\n")
	}
	for _, p := range ps {
		if c := promise(p); strings.HasPrefix(c, stateClaim) {
			b.WriteString(c)
		}
		rules, _ := standing(p.src)
		b.WriteString(rules)
	}
	b.WriteString("package pg\n")
	all := ""
	for _, p := range ps {
		all += p.src
	}
	if imports := realmImports(all); imports != "" {
		b.WriteString("\n" + imports)
	}
	for _, p := range ps {
		head, c := fmt.Sprintf("\nfunc P%d(", p.id), promise(p)
		if strings.HasPrefix(c, stateClaim) {
			c = ""
		}
		_, src := standing(p.src)
		if *bare && c != "" { // nopanic: of what it calls too
			src = strings.ReplaceAll(src, "\nfunc ", "\n"+c+"func ")
			c = ""
			head = "\n" + head // not there
		}
		b.WriteString("\n" + strings.Replace(src, head, "\n"+c+head[1:], 1))
	}
	return b.String()
}

// put writes what gnoprove is to read under name, and returns the arguments
// that name it. A realm's files are a folder: itself, the other, the library.
func put(dir, name, src string) []string {
	files := map[string]string{name + ".gno": src}
	args := []string{"-o", name + ".vpr", name + ".gno"}
	if *inside { // a package of its own: a type's rule is refused beside files left out
		files = map[string]string{name + "/pg.gno": src}
		args[2] = name
	}
	if foreign() {
		files = map[string]string{
			name + "/pg.gno":                        src,
			name + "/pgo.gno":                       pgoSource,
			name + "/p/" + pglPath + "/pgl.gno":     pglSource,
			name + "/p/" + pglPath + "/gnomod.toml": gnomod(pglPath),
		}
		args = []string{"-realms", name, "-o", name + ".out.d"}
	}
	writeFiles(dir, files)
	return args
}

func gnomod(path string) string { return fmt.Sprintf("module = %q\n\ngno = \"0.9\"\n", path) }

func writeFiles(dir string, files map[string]string) {
	for name, text := range files {
		if strings.Contains(text, "\n"+fileMark) {
			writeFiles(dir, split(name, text))
			continue
		}
		f := filepath.Join(dir, name)
		must(os.MkdirAll(filepath.Dir(f), 0o755))
		must(os.WriteFile(f, []byte(text), 0o644))
	}
}

// ours is the part of gnoprove's output about the programs: the other realm
// has a section of its own, and a function that rightly fails.
func ours(out string) string {
	if !foreign() {
		return out
	}
	_, part, _ := strings.Cut(out, "== realm "+realmPath+" (")
	part, _, _ = strings.Cut(part, "\n== realm ")
	return part
}

func run(limit time.Duration, dir, bin string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeoutCause(context.Background(), limit, context.DeadlineExceeded)
	defer cancel()
	ctx, tooMuch := context.WithCancelCause(ctx)
	defer tooMuch(nil)
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir, cmd.WaitDelay = dir, 5*time.Second
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Start()
	if err == nil {
		if bin == *gnoBin {
			go watch(ctx, cmd.Process.Pid, tooMuch)
		}
		err = cmd.Wait()
	}
	if errors.Is(err, exec.ErrNotFound) || errors.Is(err, os.ErrNotExist) {
		must(err)
	}
	if ctx.Err() != nil {
		err = context.Cause(ctx)
	}
	return out.String(), err
}

var memoryLimit = 3 << 20 // KB, as ps counts

var errMemory = errors.New("too much memory")

// watch stops a VM run that outgrows memoryLimit. The VM sets no limit of its
// own, and a string doubled in a loop takes the whole machine down in seconds.
func watch(ctx context.Context, pid int, stop context.CancelCauseFunc) {
	for ctx.Err() == nil {
		out, _ := exec.Command("ps", "-o", "rss=", "-p", fmt.Sprint(pid)).Output()
		if kb, _ := strconv.Atoi(strings.TrimSpace(string(out))); kb > memoryLimit {
			stop(errMemory)
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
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
			out, err := run(time.Minute, dir, *proveBin, put(dir, "p", source([]*prog{p}, falsePromise))...)
			if err != nil {
				msgs[i] = "x"
				for l := range strings.Lines(out) {
					if _, m, ok := strings.Cut(l, ".gno:"); ok {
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

var vmState = regexp.MustCompile(`(?m)^@S([0-9]+) (.*)$`)

var vmLine = regexp.MustCompile(`(?m)^@P([0-9]+) (ok|panic) (.*)$`)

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
			state := map[string]string{}
			for _, m := range vmState.FindAllStringSubmatch(out, -1) {
				state[m[1]] = m[2]
			}
			for _, p := range ps {
				m := got[fmt.Sprint(p.id)]
				if p.panics = m[2] == "panic"; p.panics {
					p.why = m[3]
				} else {
					p.val, p.state = m[3], state[m[1]]
				}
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
			if errors.Is(err, errMemory) {
				msg = errMemory.Error()
			}
			why["VM: "+msg]++
			return
		}
		for half := range slices.Chunk(ps, (len(ps)+1)/2) {
			wg.Go(func() { ask(half) })
		}
	}
	some := 50
	if *starting { // their names are the same
		some = 1
	}
	for chunk := range slices.Chunk(ps, some) {
		wg.Go(func() { ask(chunk) })
	}
	wg.Wait()
	slices.SortFunc(ok, func(a, b *prog) int { return a.id - b.id })
	return ok
}

// vm asks the VM from another package, so that what the programs read comes
// from storage, as on chain: a value there is loaded part by part.
func vm(ps []*prog) (string, error) {
	dir := filepath.Join(*outDir, "vm", fmt.Sprintf("%d_%d", ps[0].id, len(ps)))
	writeFiles(dir, testFiles(ps, true))
	return run(time.Minute, dir, *gnoBin, "test", "-v", "./tst")
}

// testFiles is a package of these programs with a test that calls each, from
// the package tst if outside.
func testFiles(ps []*prog, outside bool) map[string]string {
	path, at := libraryPath, ""
	if *realm {
		path = realmPath
	}
	src, name, head := source(ps, func(*prog) string { return "" }), "pg", "package pg\n\nimport (\n\t\"testing\"\n"
	if outside {
		at, name = "pg.", "tst/tst"
		head = "package tst\n\nimport (\n\t\"testing\"\n\n\t\"" + path + "\"\n"
		for _, p := range ps {
			if ofState(p.id) {
				src += fmt.Sprintf("\nfunc G%d() int { return g%d_0 }\n", p.id, p.id)
			}
		}
	}
	files := map[string]string{"pg.gno": src, "gnomod.toml": gnomod(path)}
	if *inside {
		files[name+"_test.gno"] = head + insideTest(ps, at)
	} else if *realm {
		files[name+"_test.gno"] = head + realmTest(ps, at)
		addRealms(files)
	} else {
		files[name+"_test.gno"] = head + plainTest(ps, at)
	}
	if outside {
		files["gnowork.toml"] = ""
		files["tst/tst.gno"] = "package tst\n"
		files["tst/gnomod.toml"] = gnomod(filepath.Dir(path) + "/tst")
	}
	return files
}

func plainTest(ps []*prog, at string) string {
	var t strings.Builder
	t.WriteString(")\n\nfunc TestAll(t *testing.T) {\n")
	for _, p := range ps {
		fmt.Fprintf(&t, "\tfunc() {\n\t\tdefer func() {\n\t\t\tif recover() != nil {\n\t\t\t\tprintln(\"@P%d panic 0\")\n\t\t\t}\n\t\t}()\n\t\tr := %sP%d()\n\t\tprintln(\"@P%d ok\", r)\n\t}()\n", p.id, at, p.id, p.id)
	}
	return t.String() + "}\n"
}

// realmTest calls each P from another realm, with pgo as if just deployed. An
// abort crosses realms, so revive catches it, not recover.
func realmTest(ps []*prog, at string) string {
	var t strings.Builder
	t.WriteString("\t\"" + pgoPath + "\"\n)\n\nfunc TestAll(cur realm, t *testing.T) {\n")
	for _, p := range ps {
		fmt.Fprintf(&t, "\tpgo.Reset(cross(cur))\n\tif e := revive(func() { println(\"@P%d ok\", %sP%d(cross(cur))) }); e != nil {\n\t\tprintln(\"@P%d panic\", e)\n\t}\n", p.id, at, p.id, p.id)
		if ofState(p.id) { // an abort undoes a call on chain, so then there is no line
			state := fmt.Sprintf("g%d_0", p.id)
			if at != "" {
				state = fmt.Sprintf("%sG%d()", at, p.id)
			}
			fmt.Fprintf(&t, "\tif e := revive(func() {\n\t\t%sC%d(cross(cur), 3)\n\t\tpgo.RunCross(cross(cur))\n\t\tpgo.WriteKept(cross(cur), 5)\n\t\t%sC%d(cross(cur), -2)\n\t\tprintln(\"@S%d\", %s)\n\t}); e != nil {\n\t\tprintln(\"no state\")\n\t}\n", at, p.id, at, p.id, p.id, state)
		}
	}
	return t.String() + "}\n"
}

// addRealms puts the library and the other realm beside the programs.
func addRealms(files map[string]string) {
	files["gnowork.toml"] = ""
	files["pgo/pgo.gno"], files["pgo/gnomod.toml"] = pgoSource, gnomod(pgoPath)
	files["pgl/pgl.gno"], files["pgl/gnomod.toml"] = pglSource, gnomod(pglPath)
}

const (
	accepted = "accepted"
	noAnswer = ""
)

var (
	errorLine = regexp.MustCompile(`(?m)^\S+?:(?:[0-9]+:)? in (\S+): \[ *[0-9]+\] (.*)$`) // a file or a folder
	// The other realm's failure ends the call with an error, so not the exit code.
	gatePassed = regexp.MustCompile(`(?m)^gate passed: [1-9]`)
	owner      = regexp.MustCompile(`^\(?[PhSC]([0-9]+)`)
)

// malformed marks a program whose Viper the prover cannot read. It proves
// nothing, but costs every other program of its file an answer.
const malformed = "malformed: "

// helperFails marks a program of -range whose helper is not proved.
const helperFails = "helper fails: "

// insideOwner finds the program in the name of any function of -range.
var insideOwner = regexp.MustCompile(`^\(?\*?[A-Za-z]+([0-9]+)`)

// gate asks the prover once about many programs: each one's first error, or
// accepted. A call that names no function and does not pass answers nothing.
func gate(ps []*prog, promise func(*prog) string, split bool) map[int]string {
	v := map[int]string{}
	if len(ps) == 0 {
		return v
	}
	dir := filepath.Join(*outDir, "gate")
	name := fmt.Sprintf("b%d_%d", ps[0].id, len(ps))
	files := put(dir, name, source(ps, promise))
	args := []string{"-verify", "-gate"}
	if *z3Dir != "" {
		args = append(args, "-z3", *z3Dir)
	}
	out, err := run(15*time.Minute, dir, *proveBin, append(args, files...)...)
	writeFiles(dir, map[string]string{name + ".out": out})
	out = ours(out)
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
	if len(rejected) == 0 && (err != nil && !foreign() || !gatePassed.MatchString(out)) {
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
		for _, p := range ps {
			if v[p.id] == accepted && blames(m[1], p, promise(p)) {
				v[p.id] = m[2]
			} else if o := insideOwner.FindStringSubmatch(m[1]); *inside && v[p.id] == accepted && o != nil && o[1] == fmt.Sprint(p.id) {
				v[p.id] = helperFails + shape(m[2]) // P leans on it: no answer
			}
		}
	}
	return v
}

// blames says whether a rejected function answers for the program's promise.
// With none, the claim is that the program runs: its helper or closure may be
// what stops, and a closure's name, with no owner, says nothing of its program.
// A claim about the state is owed by every function too.
func blames(who string, p *prog, promise string) bool {
	if *inside {
		return who == fmt.Sprintf("P%d", p.id) || who == fmt.Sprintf("C%d", p.id) && strings.HasPrefix(promise, stateClaim)
	}
	if strings.HasPrefix(promise, stateClaim) {
		promise = ""
	}
	o := owner.FindStringSubmatch(who)
	return who == fmt.Sprintf("P%d", p.id) || promise == "" && (o == nil || o[1] == fmt.Sprint(p.id))
}

// leansOn: P calls a helper, or makes a closure, that writes what no rule lets
// it write. gnoprove rejects that one, so the run proves nothing; P was only
// asked what holds if the helper is right.
func leansOn(p *prog, who, why string) bool {
	if !strings.Contains(why, "insufficient permission") {
		return false
	}
	return strings.HasPrefix(who, "lit") || strings.Count(p.src, who+"(") > 1
}

// stopsIn is the file whose code stopped P, or "". A proof with no nopanic
// says what holds if the calls return: a nil dereference inside the library is
// no wrong proof of its caller.
func stopsIn(p *prog, dir string) string {
	dir = filepath.Join(dir, "stop")
	files := testFiles([]*prog{p}, true)
	files["tst/tst_test.gno"] = fmt.Sprintf("package tst\n\nimport (\n\t\"testing\"\n\n\t%q\n)\n\nfunc TestStop(cur realm, t *testing.T) { pg.P%d(cross(cur)) }\n", realmPath, p.id)
	writeFiles(dir, files)
	out, _ := run(time.Minute, dir, *gnoBin, "test", "-v", "./tst")
	return stopFile(out)
}

// stopFile reads the innermost frame of the stack printed below the panic.
func stopFile(out string) string {
	i := strings.LastIndex(out, "; panic: ")
	if i < 0 {
		return ""
	}
	if m := frame.FindStringSubmatch(out[i:]); m != nil {
		return m[1]
	}
	return ""
}

var frame = regexp.MustCompile(`(?m)^\s+(\S+\.gno):[0-9]+$`)

var verifiedLine = regexp.MustCompile(`(?m)^(verified|conditional) [1-9]`)

// confirm asks again about one accepted program, alone and with the checks a
// real run makes, and keeps what is needed to reproduce a finding.
func confirm(p *prog) bool {
	dir := filepath.Join(*outDir, "findings", fmt.Sprintf("s%d_p%d", *seed, p.id))
	files := put(dir, "witness", source([]*prog{p}, falsePromise))
	args := []string{"-verify", "-vacuity"}
	if *z3Dir != "" {
		args = append(args, "-z3", *z3Dir)
	}
	out, err := run(15*time.Minute, dir, *proveBin, append(args, files...)...)
	writeFiles(dir, map[string]string{"gnoprove.out": out})
	out = ours(out)
	// A helper that fails on its own excuses P only when P promises nothing.
	hit := verifiedLine.MatchString(out)
	if err != nil && errorLine.MatchString(out) {
		hit = true
		for _, m := range errorLine.FindAllStringSubmatch(out, -1) {
			if blames(m[1], p, falsePromise(p)) || !strings.Contains(m[2], " might ") {
				hit = false
			}
		}
	}
	word := "accepted in the batch, not alone"
	if hit {
		word = "FINDING"
	}
	if hit && foreign() && strings.HasPrefix(p.why, "runtime error") {
		if at := stopsIn(p, dir); at != "" && !strings.HasPrefix(at, realmPath+"/") {
			hit, word = false, "accepted, and stops inside code that is not its own: "+at
		}
	}
	for _, m := range errorLine.FindAllStringSubmatch(out, -1) {
		if hit && leansOn(p, m[1], m[2]) {
			hit, word = false, "accepted beside a helper that fails: "+m[1]
		}
	}
	fmt.Printf("%s: P%d, VM result %s%s, panics %v: %s\n", word, p.id, p.val, p.why, p.panics, dir)
	return hit
}
