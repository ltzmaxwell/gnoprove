// Command dyn runs realm filetest scenarios on the VM and checks the static
// exposed set: every object a transaction leaves reachable from another realm
// must be named by an EXPOSED entry of gnoprove -realms (T113).
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	gno "github.com/gnolang/gno/gnovm/pkg/gnolang"
	"github.com/gnolang/gno/tm2/pkg/store"
)

var debug bool

// scenario is one z_*_filetest.gno and the package workspace that imports it.
type scenario struct {
	name string
	root string
	file string
	run  string
}

// recStore keeps the transaction store RunFiletest builds; the final object
// graph lives there, not in opts.TestStore.
type recStore struct {
	gno.Store
	last  gno.TransactionStore
	paths map[string]bool
}

func (r *recStore) BeginTransaction(a, b store.Store, c *store.GasContext, m store.GasMeter) gno.TransactionStore {
	r.last = r.Store.BeginTransaction(a, b, c, m)
	return r.last
}

func (r *recStore) GetPackage(path string, isImport bool) *gno.PackageValue {
	pv := r.Store.GetPackage(path, isImport)
	if pv != nil {
		r.paths[path] = true
	}
	return pv
}

func main() {
	var roots []string
	var gnoRoot, bin, out string
	flag.Func("root", "a scenario tree to scan (repeatable)", func(s string) error {
		roots = append(roots, s)
		return nil
	})
	flag.StringVar(&gnoRoot, "gno", "", "the pinned gno checkout (default $GNOROOT or ../../gno)")
	flag.StringVar(&bin, "gnoprove", "", "the gnoprove binary that prints the static EXPOSED lines")
	flag.StringVar(&out, "out", "", "the report file (default stdout)")
	flag.BoolVar(&debug, "debug", false, "print resolution diagnostics to stderr")
	flag.Parse()
	if gnoRoot == "" {
		gnoRoot = os.Getenv("GNOROOT")
	}
	if gnoRoot == "" {
		gnoRoot = "../../gno"
	}
	var err error
	if gnoRoot, err = filepath.Abs(gnoRoot); err != nil {
		fatal("gno root: %v", err)
	}
	if bin == "" {
		fatal("-gnoprove is required")
	}
	if len(roots) == 0 {
		roots = []string{"oracle/realms"}
	}
	rep := &report{}
	for _, root := range roots {
		runRoot(rep, root, gnoRoot, bin)
	}
	s := rep.text()
	if out == "" {
		fmt.Print(s)
		return
	}
	if err := os.WriteFile(out, []byte(s), 0o644); err != nil {
		fatal("write %s: %v", out, err)
	}
}

func fatal(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "dyn: "+format+"\n", args...)
	os.Exit(1)
}

// report collects the totals and the per-scenario lines.
type report struct {
	body                        []string
	scenarios, misses, dynUnits int
	staticEntries, resolved     int
	unresolved, skipped, over   int
	unchecked                   int
	untranslated                int
}

func (r *report) text() string {
	var b strings.Builder
	b.WriteString("# oracle/EXPOSURE_DYN: written by check-exposure-dyn.sh (T113)." + "\n")
	b.WriteString("# The static exposed set (gnoprove -realms EXPOSED) is checked against the VM object graph:" + "\n")
	b.WriteString("# every object a scenario leaves reachable from another realm must map to a static entry." + "\n")
	fmt.Fprintf(&b, "scenarios: %d\n", r.scenarios)
	fmt.Fprintf(&b, "misses: %d\n", r.misses)
	fmt.Fprintf(&b, "dynamic-units: %d\n", r.dynUnits)
	fmt.Fprintf(&b, "static-entries: %d\n", r.staticEntries)
	fmt.Fprintf(&b, "static-resolved: %d\n", r.resolved)
	fmt.Fprintf(&b, "static-unresolved: %d\n", r.unresolved)
	fmt.Fprintf(&b, "over-approximation: %d\n", r.over)
	fmt.Fprintf(&b, "unchecked (realm refused): %d\n", r.unchecked)
	fmt.Fprintf(&b, "unchecked (untranslated): %d\n", r.untranslated)
	fmt.Fprintf(&b, "skipped: %d\n", r.skipped)
	b.WriteString("\n")
	for _, l := range r.body {
		b.WriteString(l + "\n")
	}
	return b.String()
}

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// discover finds each z_*_filetest.gno and the nearest gnomod.toml above it.
func discover(root string) []scenario {
	var out []scenario
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasPrefix(d.Name(), "z_") || !strings.HasSuffix(d.Name(), "_filetest.gno") {
			return nil
		}
		dir := filepath.Dir(p)
		wr := dir
		for {
			if exists(filepath.Join(wr, "gnomod.toml")) {
				break
			}
			parent := filepath.Dir(wr)
			if parent == wr {
				wr = dir
				break
			}
			wr = parent
		}
		name, _ := filepath.Rel(root, p)
		out = append(out, scenario{name: name, root: wr, file: p, run: realmPathOfFile(p)})
		return nil
	})
	if err != nil {
		fatal("scan %s: %v", root, err)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].name < out[j].name })
	return out
}

// realmPathOfFile reads the filetest PKGPATH directive.
func realmPathOfFile(p string) string {
	b, err := os.ReadFile(p)
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if rest, ok := strings.CutPrefix(line, "// PKGPATH:"); ok {
			return strings.TrimSpace(rest)
		}
	}
	return ""
}

func moduleOf(dir string) string {
	b, err := os.ReadFile(filepath.Join(dir, "gnomod.toml"))
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "module") {
			continue
		}
		i := strings.Index(line, "\"")
		j := strings.LastIndex(line, "\"")
		if i >= 0 && j > i {
			return line[i+1 : j]
		}
	}
	return ""
}

// collectPkgs maps every module under the scenario roots to its directory.
func collectPkgs(roots []string) (map[string]string, []string) {
	pkgs := map[string]string{}
	var conflicts []string
	for _, root := range roots {
		filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() || d.Name() != "gnomod.toml" {
				return nil
			}
			mod := moduleOf(filepath.Dir(p))
			if mod == "" {
				return nil
			}
			dir := filepath.Dir(p)
			if prev, ok := pkgs[mod]; ok && prev != dir {
				conflicts = append(conflicts, mod)
				return nil
			}
			pkgs[mod] = dir
			return nil
		})
	}
	return pkgs, conflicts
}
