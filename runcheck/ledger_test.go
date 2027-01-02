//go:build runcheck

package runcheck

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

var numbered = regexp.MustCompile(`\b(top|tmp|q|hq|r)\d*\b`)

// author says which clauses are the author's own: those the same file loses
// when its requires and ensures are taken out.
func author(p *Prog, bare *Prog) func(string, bool, *Clause) bool {
	set := func(f *Func, pre bool) map[string]bool {
		m := map[string]bool{}
		if f != nil {
			cs := f.Pos
			if pre {
				cs = f.Pre
			}
			for _, c := range cs {
				m[numbered.ReplaceAllString(text(c.E), "$1")] = true
			}
		}
		return m
	}
	return func(m string, pre bool, c *Clause) bool {
		if bare == nil {
			return true
		}
		return !set(bare.Methods[m], pre)[numbered.ReplaceAllString(text(c.E), "$1")]
	}
}

func read(t *testing.T, path string) *Prog {
	if path == "-" {
		return nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	p, err := Parse(string(b))
	if err != nil {
		t.Logf("%s: %v", path, err)
		return nil
	}
	return p
}

// lay builds the package of a ledger example as scripts/fp-count.sh does.
func lay(t *testing.T, name string) (dir, path string, pkgs map[string]string) {
	dir = t.TempDir()
	src := filepath.Join("..", "fp", name)
	if d := os.Getenv("RUNCHECK_FP"); d != "" {
		src = filepath.Join(d, name)
	}
	sh := `cp "$1"/*.gno "$2"/; rm -f "$2/witness.spec.gno"; if [ -d "$1/realms" ]; then cp -R "$1/realms/." "$2"/; fi; chmod -R u+w "$2"`
	if out, err := exec.Command("sh", "-c", sh, "sh", src, dir).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	pkgs = map[string]string{}
	b, err := os.ReadFile(filepath.Join(dir, "vm_test.gno"))
	if err != nil {
		t.Fatal(err)
	}
	pkg := regexp.MustCompile(`(?m)^package (\w+)`).FindStringSubmatch(string(b))[1]
	files, _ := filepath.Glob(filepath.Join(dir, "*.gno"))
	_, lib := os.Stat(filepath.Join(dir, "p"))
	for _, f := range files {
		b, _ := os.ReadFile(f)
		if len(pkg) < 2 {
			b = []byte(strings.Replace(string(b), "package "+pkg+"\n", "package zz\n", 1))
			os.WriteFile(f, b, 0o644)
		}
		if m := regexp.MustCompile(`(?m)^// PKGPATH: (\S+)`).FindStringSubmatch(string(b)); m != nil &&
			filepath.Base(f) != "witness.gno" && lib == nil {
			d := strings.TrimSuffix(f, ".gno")
			os.Mkdir(d, 0o755)
			os.Rename(f, filepath.Join(d, filepath.Base(f)))
			pkgs[m[1]] = d
			os.WriteFile(filepath.Join(d, "gnomod.toml"), []byte("module = \""+m[1]+"\"\n"), 0o644)
		}
	}
	if len(pkg) < 2 {
		pkg = "zz"
	}
	path = "gno.land/r/" + pkg
	w, _ := os.ReadFile(filepath.Join(dir, "witness.gno"))
	if m := regexp.MustCompile(`(?m)^// PKGPATH: (gno\.land/p/\S+)`).FindSubmatch(w); m != nil { // the VM freezes a library
		path = string(m[1])
	}
	os.WriteFile(filepath.Join(dir, "gnomod.toml"), []byte("module = \""+path+"\"\n"), 0o644)
	filepath.Walk(filepath.Join(dir, "p"), func(p string, i os.FileInfo, err error) error {
		if err == nil && filepath.Base(p) == "gnomod.toml" {
			b, _ := os.ReadFile(p)
			if m := regexp.MustCompile(`module = "(.*)"`).FindStringSubmatch(string(b)); m != nil {
				pkgs[m[1]] = filepath.Dir(p)
			}
		}
		return nil
	})
	return dir, path, pkgs
}

// TestOldBuilds runs old translations of the ledger's examples, listed in
// $RUNCHECK_ROWS as "name number group file.vpr bare.vpr", beside the VM.
func TestOldBuilds(t *testing.T) {
	f, err := os.Open(os.Getenv("RUNCHECK_ROWS"))
	if err != nil {
		t.Skip("no RUNCHECK_ROWS")
	}
	only := os.Getenv("RUNCHECK_ONLY")
	total := map[string]int{}
	seen := map[string]bool{}
	part, parts := 0, 1
	fmt.Sscanf(os.Getenv("RUNCHECK_PART"), "%d/%d", &part, &parts)
	line := 0
	for sc := bufio.NewScanner(f); sc.Scan(); {
		w := strings.Fields(sc.Text())
		if line++; line%parts != part {
			continue
		}
		if only != "" && !regexp.MustCompile(only).MatchString(w[0]) {
			continue
		}
		p, bare := read(t, w[3]), read(t, w[4])
		if p == nil {
			fmt.Println(w[2], w[1], w[0], "NOT READ")
			continue
		}
		dir, path, pkgs := lay(t, w[0])
		rec, err := Record(Root(), dir, path, pkgs, func(q string) bool { return q == path })
		if err != nil && len(rec.acts) == 0 {
			fmt.Println(w[2], w[1], w[0], "NOT RUN", strings.ReplaceAll(err.Error(), "\n", " "))
			continue
		}
		best, note := "missed", stopped(rec.acts)
		if len(note) > 0 {
			best = "FOUND"
		}
		n := 0
		for _, a := range rec.acts {
			if a.Fn == "func" {
				continue
			}
			n++
			r := Check(p, a, author(p, bare))
			s := fmt.Sprintf("%s ok %d/%d", a.Fn, r.Checked, r.Checked+r.Blind)
			switch {
			case r.Found != nil:
				s = r.Found.String() + doubt(r)
				if r.Found.Point == "written ensures" {
					if best != "FOUND" {
						best = "written"
					}
				} else {
					best = "FOUND"
				}
			case r.Skipped != "":
				s = a.Fn + " skipped"
			case r.Refused != "":
				s = a.Fn + " REFUSED " + r.Refused
				if len(w[2]) == 1 { // an old build's file, which the prover took
					best = "FOUND"
				}
			case r.Unknown != "":
				s = a.Fn + " ? " + r.Unknown
			}
			if len(s) > 230 {
				s = s[:230]
			}
			note = append(note, s)
		}
		total[w[2]+" "+best]++
		if best == "FOUND" {
			seen[w[1]] = true
		}
		fmt.Println(w[2], w[1], w[0], best, n, "runs")
		if len(note) > 6 && only == "" {
			note = note[:6]
		}
		for _, s := range note {
			fmt.Println("     ", s)
		}
	}
	fmt.Println("total", total, "causes found:", len(seen))
}

func doubt(r Result) string {
	if r.Doubt == "" {
		return ""
	}
	return " (if " + r.Doubt + ")"
}

// TestPackages runs the packages listed in $RUNCHECK_PKGS as "name import-path
// folder file.vpr bare.vpr" with their own tests: every finding is either a
// wrong translation or a bug of the runner.
func TestPackages(t *testing.T) {
	f, err := os.Open(os.Getenv("RUNCHECK_PKGS"))
	if err != nil {
		t.Skip("no RUNCHECK_PKGS")
	}
	only := regexp.MustCompile(os.Getenv("RUNCHECK_ONLY"))
	part, parts := 0, 1
	fmt.Sscanf(os.Getenv("RUNCHECK_PART"), "%d/%d", &part, &parts)
	line := 0
	for sc := bufio.NewScanner(f); sc.Scan(); {
		w := strings.Fields(sc.Text())
		if line++; line%parts != part || !only.MatchString(w[0]) {
			continue
		}
		p, bare := read(t, w[3]), read(t, w[4])
		if p == nil {
			fmt.Println("PKG", w[0], "NOT READ")
			continue
		}
		rec, err := Record(Root(), w[2], w[1], nil, func(q string) bool { return q == w[1] })
		if err != nil && len(rec.acts) == 0 {
			e := strings.ReplaceAll(err.Error(), "\n", " ")
			fmt.Println("PKG", w[0], "NOT RUN", e[:min(len(e), 200)])
			continue
		}
		n := map[string]int{}
		said := map[string]bool{}
		say := func(kind, s string) {
			if n[kind]++; !said[s] {
				said[s] = true
				fmt.Println("  ", kind, w[0], s[:min(len(s), 260)])
			}
		}
		good, blind := 0, 0
		for _, a := range rec.acts {
			r := Check(p, a, author(p, bare))
			good, blind = good+r.Checked, blind+r.Blind
			switch {
			case r.Found != nil:
				say("FOUND", r.Found.String()+doubt(r))
			case r.Skipped != "":
				n["skipped"]++
			case r.Refused != "":
				say("REFUSED", a.Fn+" "+r.Refused)
			case strings.HasPrefix(r.Unknown, "no body"):
				n["nobody"]++
			case r.Unknown != "":
				say("UNKNOWN", a.Fn+" "+r.Unknown)
			default:
				n["ok"]++
			}
		}
		fmt.Println("PKG", w[0], len(rec.acts), n, "beliefs", good, "blind", blind)
	}
}

// forbidden: the VM stops a run because of who runs or who owns, not because
// of a value.
var forbidden = regexp.MustCompile(`readonly tainted|immutable post-init|external-realm|cannot allocate|private realm|cannot persist`)

// stopped names the functions the VM lets no run of through: a proof "if it
// returns" says nothing of them, so the translation has to refuse them.
func stopped(acts []*Act) (out []string) {
	runs, stops, last := map[string]int{}, map[string]int{}, map[string]string{}
	for _, a := range acts {
		if a.Fn == "func" || a.Start {
			continue
		}
		runs[a.Fn]++
		if m := forbidden.FindString(a.Why); a.Panicked && m != "" {
			stops[a.Fn]++
			last[a.Fn] = m
		}
	}
	for fn, n := range stops {
		if n == runs[fn] {
			out = append(out, fn+": the VM stops every run ("+last[fn]+"), and nothing refuses it")
		}
	}
	slices.Sort(out)
	return out
}

// TestPrograms runs the random programs of `prog-gen -bare -out $RUNCHECK_PROGS`.
// Nobody wrote a promise in them, so every finding is the translation's own.
func TestPrograms(t *testing.T) {
	root := os.Getenv("RUNCHECK_PROGS")
	if root == "" {
		t.Skip("no RUNCHECK_PROGS")
	}
	only := regexp.MustCompile(os.Getenv("RUNCHECK_ONLY"))
	part, parts := 0, 1
	fmt.Sscanf(os.Getenv("RUNCHECK_PART"), "%d/%d", &part, &parts)
	dirs, _ := filepath.Glob(filepath.Join(root, "one", "*"))
	n, good, blind := map[string]int{}, 0, 0
	for i, dir := range dirs {
		id := filepath.Base(dir)
		if i%parts != part || !only.MatchString(id) {
			continue
		}
		path, file, from := "gno.land/p/gnoprove/pg", filepath.Join(root, "tr", id, "p.vpr"), filepath.Join(root, "tr", id, "p.gno")
		var pkgs map[string]string
		if _, err := os.Stat(file); err != nil {
			m, _ := filepath.Glob(filepath.Join(root, "tr", id, "p.out.d", "pg.vpr"))
			if len(m) == 0 {
				fmt.Println("PROG", id, "NO TRANSLATION")
				n["none"]++
				continue
			}
			path, file, from = "gno.land/r/gnoprove/pg", m[0], filepath.Join(root, "tr", id, "p", "pg.gno")
			pkgs = map[string]string{"gno.land/r/gnoprove/pgo": filepath.Join(dir, "pgo"), "gno.land/p/gnoprove/pgl": filepath.Join(dir, "pgl")}
		}
		if _, err := os.Stat(from); err != nil { // -range: a folder each, and a realm that uses no other
			from = filepath.Join(root, "tr", id, "p", "pg.gno")
			if mod, _ := os.ReadFile(filepath.Join(dir, "gnomod.toml")); strings.Contains(string(mod), "/r/") {
				path = "gno.land/r/gnoprove/pg"
			}
		}
		p := read(t, file)
		if p == nil {
			fmt.Println("PROG", id, "NOT READ")
			n["unread"]++
			continue
		}
		at, by := dir, path
		if _, err := os.Stat(filepath.Join(dir, "tst")); err == nil { // called from another package, as on chain
			at, by, pkgs = filepath.Join(dir, "tst"), filepath.Dir(path)+"/tst", map[string]string{path: dir}
		}
		rec, err := Record(Root(), at, by, pkgs, func(q string) bool { return q == path })
		if len(rec.acts) == 0 {
			fmt.Println("PROG", id, "NOT RUN", err)
			n["norun"]++
			continue
		}
		n["programs"]++
		var found []string
		refused := "" // a function whose own proof fails: what its callers believe is no finding
		src, err := os.ReadFile(from)
		if err != nil {
			t.Fatal(err)
		}
		nopanic := strings.Contains(string(src), "// @ nopanic\nfunc P")
		if strings.Contains(string(src), "// PKGPATH: ") { // a file with no path gets no more than "conditional"
			found = stopped(rec.acts)
		}
		for _, a := range rec.acts {
			r := Check(p, a, func(string, bool, *Clause) bool { return false })
			good, blind = good+r.Checked, blind+r.Blind
			switch {
			case r.Found != nil:
				found = append(found, r.Found.String()+doubt(r))
			case r.Skipped != "":
				n["skipped"]++
			case r.Refused != "":
				n["REFUSED"]++
				refused = a.Fn + " " + r.Refused
				if strings.Contains(string(src), "\nfunc r"+id+"(") { // prog-gen -rules: each rule there is true
					found = append(found, refused)
					refused = ""
				}
			case strings.HasPrefix(r.Unknown, "no body"): // a literal, read where it stands
				n["nobody"]++
			case r.Unknown != "":
				n["UNKNOWN"]++
				fmt.Println("  UNKNOWN", id, a.Fn, r.Unknown)
			case nopanic && a.Panicked && r.Unsure != "":
				n["UNSURE"]++
				fmt.Println("  UNSURE", id, a.Fn, r.Unsure)
			case nopanic && a.Panicked:
				found = append(found, a.Fn+": the VM panicked, and no check of the translation fails")
			default:
				n["ok"]++
			}
		}
		kind := "FOUND"
		if refused != "" {
			kind = "REFUSED"
			fmt.Println("  REFUSED", id, refused)
		}
		for _, f := range found {
			n[kind]++
			fmt.Println("  "+kind, id, f)
		}
	}
	fmt.Println("total", n, "beliefs", good, "blind", blind)
	if n["FOUND"] > 0 || good == 0 {
		t.Errorf("%d beliefs the VM shows to be false, %d held", n["FOUND"], good)
	}
}
