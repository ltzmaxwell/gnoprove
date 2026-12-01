// Command filetests turns gno's interrealm tests into a corpus for -realms
// (T104b): `prep` writes one realms directory per filetest and txtar, and the
// imported realms once each; `score` reads gnoprove's output for each and
// writes oracle/FILETESTS. Run by check-filetests.sh.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: filetests prep|score|ci -gno <root> -work <dir> ...")
		os.Exit(2)
	}
	fs := flag.NewFlagSet(os.Args[1], flag.ExitOnError)
	gno := fs.String("gno", "", "the pinned gno checkout")
	work := fs.String("work", "", "the work directory prep writes and score reads")
	out := fs.String("out", "", "score: where FILETESTS goes")
	rec := fs.String("recorded", "", "ci: the recorded oracle/FILETESTS")
	stamp := fs.String("stamp", "", "score: the header's stamp line")
	diag := fs.String("diagnoses", "", "score: the hand-written DISAGREE diagnoses")
	trOnly := fs.Bool("translate", false, "score: the outputs are translation only (a preview)")
	fs.Parse(os.Args[2:])
	var err error
	switch os.Args[1] {
	case "prep":
		err = prep(*gno, *work)
	case "root":
		err = fakeRoot(*gno, *out)
	case "score":
		err = score(*work, *out, *stamp, *diag, !*trOnly)
	case "ci":
		err = ci(*work, *rec)
	default:
		err = fmt.Errorf("unknown command %s", os.Args[1])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "filetests:", err)
		os.Exit(1)
	}
}

// entry is one corpus row: a filetest under one of its globs, or a txtar.
type entry struct {
	Name, Dir, Deps, Kind, Msg string
}

const filesDir = "gnovm/tests/files"
const txtarDir = "gno.land/pkg/integration/testdata"

// fakeRoot lays out a GNOROOT for the importer as the VM's filetest runner
// sees it: gnovm/tests/stdlibs over gnovm/stdlibs, file by file, and
// filetests/extern/<x> beside examples. Every file is a symlink.
func fakeRoot(gno, root string) error {
	link := func(from, to string) error {
		os.Remove(to)
		return os.Symlink(from, to)
	}
	for _, src := range []string{"gnovm/stdlibs", "gnovm/tests/stdlibs"} {
		base := filepath.Join(gno, src)
		err := filepath.WalkDir(base, func(p string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			rel, _ := filepath.Rel(base, p)
			to := filepath.Join(root, "gnovm/stdlibs", rel)
			if d.IsDir() {
				return os.MkdirAll(to, 0o755)
			}
			return link(p, to)
		})
		if err != nil {
			return err
		}
	}
	if err := os.MkdirAll(filepath.Join(root, "examples/filetests"), 0o755); err != nil {
		return err
	}
	for from, to := range map[string]string{"examples/gno.land": "examples/gno.land",
		"examples/quarantined": "examples/quarantined", "gnovm/tests/files/extern": "examples/filetests/extern"} {
		if err := link(filepath.Join(gno, from), filepath.Join(root, to)); err != nil {
			return err
		}
	}
	return nil
}

func prep(gno, work string) error {
	if gno == "" || work == "" {
		return fmt.Errorf("prep needs -gno and -work")
	}
	var rows []entry
	deps := map[string]bool{}
	seen := map[string]bool{}
	for _, glob := range []string{"zrealm*.gno", "*cross*.gno"} {
		ms, _ := filepath.Glob(filepath.Join(gno, filesDir, glob))
		sort.Strings(ms)
		for _, m := range ms {
			base := strings.TrimSuffix(filepath.Base(m), ".gno")
			dir := filepath.Join(work, "f", base)
			src, err := os.ReadFile(m)
			if err != nil {
				return err
			}
			if !seen[base] {
				seen[base] = true
				if err := writeMain(dir, filepath.Base(m), src); err != nil {
					return err
				}
				for _, d := range realmImports(gno, src) {
					closeDeps(gno, d, deps)
				}
			}
			kind, msg := expected(string(src))
			rows = append(rows, entry{filesDir + "/" + filepath.Base(m), dir, strings.Join(realmImports(gno, src), ","), kind, msg})
		}
	}
	for d := range deps {
		files, err := pkgFiles(filepath.Join(gno, "examples", d))
		if err != nil {
			return err
		}
		if err := writeMerged(filepath.Join(work, "d", sanitize(d)), d, files); err != nil {
			return err
		}
	}
	ts, _ := filepath.Glob(filepath.Join(gno, txtarDir, "interrealm_*.txtar"))
	sort.Strings(ts)
	for _, t := range ts {
		e, err := prepTxtar(t, filepath.Join(work, "t"))
		if err != nil {
			return err
		}
		rows = append(rows, e)
	}
	var b strings.Builder
	for _, r := range rows {
		rel, _ := filepath.Rel(work, r.Dir) // relative: the work directory can be moved and rescored
		fmt.Fprintf(&b, "%s\t%s\t%s\t%s\t%s\n", r.Name, rel, r.Deps, r.Kind, r.Msg)
	}
	var db strings.Builder
	for _, d := range sortedKeys(deps) {
		fmt.Fprintf(&db, "%s\t%s\n", d, filepath.Join("d", sanitize(d)))
	}
	if err := os.WriteFile(filepath.Join(work, "deps.tsv"), []byte(db.String()), 0o644); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(work, "manifest.tsv"), []byte(b.String()), 0o644)
}

// writeMain copies a filetest into its own -realms directory; one with no
// PKGPATH runs as "main" on the VM, so it is named that.
func writeMain(dir, name string, src []byte) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if !regexp.MustCompile(`(?m)^// PKGPATH:`).Match(src) {
		src = append([]byte("// PKGPATH: main\n"), src...)
	}
	return os.WriteFile(filepath.Join(dir, name), src, 0o644)
}

func imports(src []byte) []string {
	f, err := parser.ParseFile(token.NewFileSet(), "", src, parser.ImportsOnly)
	if err != nil {
		return nil
	}
	var out []string
	for _, im := range f.Imports {
		p, _ := strconv.Unquote(im.Path.Value)
		out = append(out, p)
	}
	return out
}

// realmImports are the /r/ packages a file imports that the examples tree holds.
func realmImports(gno string, src []byte) []string {
	var out []string
	for _, p := range imports(src) {
		if strings.Contains(p, "/r/") {
			if _, err := os.Stat(filepath.Join(gno, "examples", p)); err == nil {
				out = append(out, p)
			}
		}
	}
	return out
}

func closeDeps(gno, p string, acc map[string]bool) {
	if acc[p] {
		return
	}
	acc[p] = true
	files, _ := pkgFiles(filepath.Join(gno, "examples", p))
	for _, f := range files {
		for _, d := range realmImports(gno, f.body) {
			closeDeps(gno, d, acc)
		}
	}
}

type srcFile struct {
	name string
	body []byte
}

func pkgFiles(dir string) ([]srcFile, error) {
	es, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []srcFile
	for _, e := range es {
		n := e.Name()
		if e.IsDir() || !strings.HasSuffix(n, ".gno") || strings.HasSuffix(n, "_test.gno") || strings.HasSuffix(n, "_filetest.gno") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, n))
		if err != nil {
			return nil, err
		}
		out = append(out, srcFile{n, b})
	}
	return out, nil
}

// writeMerged writes a package as one file under its PKGPATH: -realms takes
// one file per realm. The import blocks are joined; the rest is verbatim.
func writeMerged(dir, pkgpath string, files []srcFile) error {
	if len(files) == 0 {
		return fmt.Errorf("%s: no files", pkgpath)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	name := ""
	var specs []string
	have := map[string]bool{}
	var rest strings.Builder
	for _, sf := range files {
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, sf.name, sf.body, parser.ImportsOnly)
		if err != nil {
			return fmt.Errorf("%s/%s: %v", pkgpath, sf.name, err)
		}
		name = f.Name.Name
		end := fset.Position(f.Name.End()).Offset
		for _, im := range f.Imports {
			s := im.Path.Value
			if im.Name != nil {
				s = im.Name.Name + " " + s
			}
			if !have[s] {
				have[s] = true
				specs = append(specs, s)
			}
		}
		for _, d := range f.Decls {
			end = max(end, fset.Position(d.End()).Offset)
		}
		fmt.Fprintf(&rest, "\n// ---- %s\n%s\n", sf.name, sf.body[end:])
	}
	var b strings.Builder
	fmt.Fprintf(&b, "// PKGPATH: %s\npackage %s\n", pkgpath, name)
	if len(specs) > 0 {
		b.WriteString("\nimport (\n")
		for _, s := range specs {
			b.WriteString("\t" + s + "\n")
		}
		b.WriteString(")\n")
	}
	b.WriteString(rest.String())
	fn := name + ".gno"
	if len(files) == 1 {
		fn = files[0].name
	}
	return os.WriteFile(filepath.Join(dir, fn), []byte(b.String()), 0o644)
}

func sanitize(p string) string { return strings.NewReplacer("/", "_", ".", "_").Replace(p) }

// --- the expected ending

var directives = map[string]bool{"Output": true, "Error": true, "Realm": true, "TypeCheckError": true,
	"Events": true, "Stacktrace": true, "Preprocessed": true, "Storage": true, "Gas": true}

var dirRe = regexp.MustCompile(`^// ([A-Za-z]+):\s*(.*)$`)

// blocks reads a filetest's trailing directive blocks.
func blocks(src string) map[string]string {
	out := map[string]string{}
	cur := ""
	for _, line := range strings.Split(src, "\n") {
		if m := dirRe.FindStringSubmatch(line); m != nil && directives[m[1]] {
			cur = m[1]
			out[cur] += m[2]
			continue
		}
		if cur != "" && strings.HasPrefix(line, "//") {
			out[cur] += "\n" + strings.TrimPrefix(strings.TrimPrefix(line, "//"), " ")
			continue
		}
		cur = ""
	}
	return out
}

// ownership classes the VM's own messages (gnovm/pkg/gnolang: machine.go,
// uverse.go, op_expressions.go, alloc.go, realm.go); "" is not ownership.
func ownership(msg string) string {
	for _, k := range []struct{ kind, re string }{
		{"write", `cannot directly modify readonly tainted object|readonly tainted (slice|map)|cannot directly mutate \S+ from`},
		{"frozen", `package is immutable post-init`},
		{"conversion", `illegal conversion (of readonly or externally stored value|to external realm type)`},
		{"construct", `cannot allocate \S+ in realm`},
		{"cross", `cannot cur-call to external realm function|cross: rlm is not the current cur`},
		{"persist", `cannot persist realm value`},
		{"banker", `banker can only be instantiated for the current realm|invalid denom|can only send coins from realm that created banker`},
	} {
		if regexp.MustCompile(k.re).MatchString(msg) {
			return k.kind
		}
	}
	return ""
}

// expected names the ending: own:<kind> (an ownership panic, :recovered when
// the file catches it and prints it), err (an error of another kind), ok.
func expected(src string) (string, string) {
	b := blocks(src)
	if e, ok := b["Error"]; ok {
		msg := firstLine(e)
		if k := ownership(e); k != "" {
			return "own:" + k, msg
		}
		return "err", msg
	}
	if e, ok := b["TypeCheckError"]; ok {
		if k := ownership(e); k != "" {
			return "own:" + k, firstLine(e)
		}
		return "err", firstLine(e)
	}
	if k := ownership(b["Output"]); k != "" {
		for _, l := range strings.Split(b["Output"], "\n") {
			if ownership(l) != "" {
				return "own:" + k + ":recovered", strings.TrimSpace(l)
			}
		}
	}
	return "ok", ""
}

func firstLine(s string) string {
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			return l
		}
	}
	return ""
}

// --- txtar

var addpkgRe = regexp.MustCompile(`-pkgdir \$WORK/(\S+) -pkgpath (\S+)`)
var loadpkgRe = regexp.MustCompile(`^loadpkg (\S+) \$WORK/(\S+)`)
var runRe = regexp.MustCompile(`maketx run \S+ \$WORK/(\S+\.gno)`)

// prepTxtar writes each package of an integration test as one realm file;
// a MsgRun script is an ephemeral realm, named gno.land/r/run/<file> here.
func prepTxtar(path, work string) (entry, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return entry{}, err
	}
	name := filepath.Base(path)
	dir := filepath.Join(work, strings.TrimSuffix(name, ".txtar"))
	script, files := parseTxtar(string(data))
	pkgOf := map[string]string{} // directory -> pkgpath
	byDir := map[string][]srcFile{}
	mods := map[string]string{}
	for _, f := range files {
		d := filepath.Dir(f.name)
		switch {
		case filepath.Base(f.name) == "gnomod.toml":
			if m := regexp.MustCompile(`(?m)^module\s*=\s*"([^"]+)"`).FindStringSubmatch(string(f.body)); m != nil {
				mods[d] = m[1]
			}
		case strings.HasSuffix(f.name, ".gno") && !strings.HasSuffix(f.name, "_test.gno"):
			byDir[d] = append(byDir[d], srcFile{filepath.Base(f.name), f.body})
		}
	}
	// A `!` command is expected to fail: the stderr that follows is its
	// expectation, and it belongs to the realm the command calls.
	type rawExpect struct{ pkg, fn, kind, msg string }
	var raws []rawExpect
	sc := bufio.NewScanner(strings.NewReader(script))
	failing := false
	var cmdPkg, cmdFn string
	for sc.Scan() {
		l := strings.TrimSpace(sc.Text())
		if m := addpkgRe.FindStringSubmatch(l); m != nil {
			pkgOf[strings.TrimSuffix(m[1], "/")] = m[2]
		}
		if m := loadpkgRe.FindStringSubmatch(l); m != nil {
			pkgOf[strings.TrimSuffix(m[2], "/")] = m[1]
		}
		if strings.HasPrefix(l, "! ") {
			failing = true
			cmdPkg, cmdFn = commandTarget(strings.TrimSpace(strings.TrimPrefix(l, "! ")))
			continue
		}
		if failing && strings.HasPrefix(l, "stderr ") {
			if k := ownership(l); k != "" {
				msg := strings.Trim(strings.TrimPrefix(l, "stderr "), "'")
				raws = append(raws, rawExpect{cmdPkg, cmdFn, k, msg})
			}
		}
		if !strings.HasPrefix(l, "stderr") && !strings.HasPrefix(l, "stdout") && l != "" && !strings.HasPrefix(l, "#") {
			failing = false
			cmdPkg, cmdFn = "", ""
		}
	}
	pkgForDir := func(d string) string {
		if p := pkgOf[d]; p != "" {
			return p
		}
		return mods[d]
	}
	var kinds []string
	var msgs []string
	for _, r := range raws {
		if !contains(kinds, r.kind) {
			kinds = append(kinds, r.kind)
		}
		pkg, fn := r.pkg, r.fn
		if pkg != "" {
			pkg, fn = calledRealm(byDir, pkgForDir, pkg, fn, r.kind)
			msgs = append(msgs, encodeExpect(pkg, fn, r.msg))
		} else {
			msgs = append(msgs, r.msg)
		}
	}
	// every package of the txtar, as one realm file per directory
	runs := map[string]bool{}
	for _, m := range runRe.FindAllStringSubmatch(script, -1) {
		runs[m[1]] = true
	}
	for _, d := range sortedKeys(byDir) {
		pkg := pkgOf[d]
		if pkg == "" {
			pkg = mods[d]
		}
		if pkg == "" {
			// MsgRun scripts: one realm per file
			for _, f := range byDir[d] {
				if !runs[d+"/"+f.name] {
					continue
				}
				p := "gno.land/r/run/" + strings.TrimSuffix(f.name, ".gno")
				if err := writeMerged(filepath.Join(dir, "run_"+strings.TrimSuffix(f.name, ".gno")), p, []srcFile{f}); err != nil {
					return entry{}, err
				}
			}
			continue
		}
		if err := writeMerged(filepath.Join(dir, sanitize(pkg)), pkg, byDir[d]); err != nil {
			return entry{}, err
		}
	}
	// -realms reads one directory: flatten the per-package directories.
	flat := filepath.Join(dir, "realms")
	if err := os.MkdirAll(flat, 0o755); err != nil {
		return entry{}, err
	}
	subs, _ := os.ReadDir(dir)
	for _, s := range subs {
		if !s.IsDir() || s.Name() == "realms" {
			continue
		}
		fs, _ := os.ReadDir(filepath.Join(dir, s.Name()))
		for _, f := range fs {
			b, _ := os.ReadFile(filepath.Join(dir, s.Name(), f.Name()))
			if err := os.WriteFile(filepath.Join(flat, s.Name()+"__"+f.Name()), b, 0o644); err != nil {
				return entry{}, err
			}
		}
		os.RemoveAll(filepath.Join(dir, s.Name()))
	}
	kind := "ok"
	if len(kinds) > 0 {
		kind = "own:" + strings.Join(kinds, "+")
	}
	return entry{name, flat, "", kind, strings.Join(msgs, " | ")}, nil
}

var pkgpathFlagRe = regexp.MustCompile(`-pkgpath(?:=|\s+)(\S+)`)
var funcFlagRe = regexp.MustCompile(`-func(?:=|\s+)(\S+)`)

// commandTarget is the realm (and function) a `!` command calls: its
// -pkgpath/-func, or the run script's ephemeral realm.
func commandTarget(cmd string) (pkg, fn string) {
	if m := pkgpathFlagRe.FindStringSubmatch(cmd); m != nil {
		pkg = m[1]
	}
	if m := funcFlagRe.FindStringSubmatch(cmd); m != nil {
		fn = m[1]
	}
	if pkg == "" {
		if m := runRe.FindStringSubmatch(cmd); m != nil {
			pkg = "gno.land/r/run/" + strings.TrimSuffix(filepath.Base(m[1]), ".gno")
		}
	}
	return pkg, fn
}

// expectMark separates an expectation's attribution from its text in the
// manifest (a tab-separated format).
const expectMark = "@@"

func encodeExpect(pkg, fn, msg string) string {
	if pkg == "" {
		return msg
	}
	return expectMark + pkg + expectMark + fn + expectMark + msg
}

func decodeExpect(s string) (pkg, fn, msg string, ok bool) {
	rest, found := strings.CutPrefix(s, expectMark)
	if !found {
		return "", "", s, false
	}
	pkg, rest, found = strings.Cut(rest, expectMark)
	if !found {
		return "", "", s, false
	}
	fn, msg, found = strings.Cut(rest, expectMark)
	if !found {
		return "", "", s, false
	}
	return pkg, fn, msg, true
}

// calledRealm is where a failing command's write expectation is observed:
// the first other /r/ function its function calls (owned.OverwriteA from
// caller.L1_MethodRealForeignWrite), else the command's own realm.
func calledRealm(byDir map[string][]srcFile, pkgForDir func(string) string, pkg, fn, kind string) (string, string) {
	if kind != "write" || fn == "" {
		return pkg, fn
	}
	for _, d := range sortedKeys(byDir) {
		if pkgForDir(d) != pkg {
			continue
		}
		aliases := map[string]string{}
		var target *ast.FuncDecl
		for _, f := range byDir[d] {
			af, err := parser.ParseFile(token.NewFileSet(), f.name, f.body, 0)
			if err != nil {
				continue
			}
			for _, im := range af.Imports {
				p, _ := strconv.Unquote(im.Path.Value)
				name := filepath.Base(p)
				if im.Name != nil {
					name = im.Name.Name
				}
				aliases[name] = p
			}
			for _, decl := range af.Decls {
				if fd, ok := decl.(*ast.FuncDecl); ok && fd.Name.Name == fn {
					target = fd
				}
			}
		}
		if target == nil || target.Body == nil {
			continue
		}
		calleePkg, calleeFn := "", ""
		ast.Inspect(target.Body, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			id, ok := sel.X.(*ast.Ident)
			if !ok {
				return true
			}
			p := aliases[id.Name]
			if calleePkg == "" && strings.Contains(p, "/r/") && p != pkg {
				calleePkg, calleeFn = p, sel.Sel.Name
			}
			return true
		})
		if calleePkg != "" {
			return calleePkg, calleeFn
		}
	}
	return pkg, fn
}

func parseTxtar(s string) (string, []srcFile) {
	var files []srcFile
	re := regexp.MustCompile(`(?m)^-- (\S+) --$`)
	idx := re.FindAllStringSubmatchIndex(s, -1)
	if len(idx) == 0 {
		return s, nil
	}
	script := s[:idx[0][0]]
	for i, m := range idx {
		end := len(s)
		if i+1 < len(idx) {
			end = idx[i+1][0]
		}
		body := []byte(s[m[1]+1 : end])
		if proseBlock(body) {
			continue // `##` lines are prose, not a source file
		}
		files = append(files, srcFile{s[m[2]:m[3]], body})
	}
	return script, files
}

// proseBlock: every non-blank line starts with `##`.
func proseBlock(body []byte) bool {
	seen := false
	for _, l := range strings.Split(string(body), "\n") {
		l = strings.TrimSpace(l)
		if l == "" {
			continue
		}
		seen = true
		if !strings.HasPrefix(l, "##") {
			return false
		}
	}
	return seen
}

func contains(xs []string, x string) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}

func sortedKeys[V any](m map[string]V) []string {
	var ks []string
	for k := range m {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
}
