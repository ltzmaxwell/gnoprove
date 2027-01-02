package main

// The shipped specification library: the predicates, pure functions and
// assumed contracts a package uses rather than retypes. A source file pulls
// a module in with `// @ use "avl/ledger"`, and a module may use another.
//
// A module is text in exactly the ghost language of a /*@ ... @*/ block, so
// nothing here is a second notation -- moving a declaration into the library
// is a cut and a paste.

import (
	"embed"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
)

//go:embed speclib
var shippedSpecs embed.FS

// userSpeclib is a directory searched before the shipped library, so a
// project can write modules of its own and override ours. Set by -speclib.
var userSpeclib string

// composedSpeclib is a temporary directory populated by verified upstream
// targets during multi-target compositional runs (gnoprove.toml depends_on /
// export_spec), searched before userSpeclib and the shipped library.
// composedAllowed restricts which exported specs the current target may load
// (only those exported by its declared depends_on targets); composedStrict
// records which exports came from a strict_ai=true verified target.
var (
	composedSpeclib string
	composedAllowed map[string]bool
	composedStrict  map[string]bool
)

// specModule reads one module by the name a `use` clause writes.
func specModule(name string) (string, error) {
	src, _, err := specModuleResolved(name)
	return src, err
}

// specModuleResolved reads one module by the name a `use` clause writes and
// returns its text along with the host path read when resolved from userSpeclib
// ("" for strictly-verified composed specs or shipped embedded modules).
func specModuleResolved(name string) (text, userPath string, err error) {
	if name == "" || strings.HasPrefix(name, "/") || strings.Contains(name, "..") {
		return "", "", fmt.Errorf("%q is not a specification module name", name)
	}
	if composedSpeclib != "" {
		p := filepath.Join(composedSpeclib, filepath.FromSlash(name)+".spec")
		if b, err := os.ReadFile(p); err == nil {
			if composedAllowed != nil && !composedAllowed[name] {
				return "", "", fmt.Errorf("composed specification module %q is not in this target's depends_on list", name)
			}
			// Non-strict composed exports must never masquerade as shipped modules
			// under -strict-ai: return p as userPath so inShippedSpeclib() is false.
			if composedStrict != nil && !composedStrict[name] {
				return string(b), p, nil
			}
			return string(b), "", nil
		}
	}
	if userSpeclib != "" {
		p := filepath.Join(userSpeclib, filepath.FromSlash(name)+".spec")
		if b, err := os.ReadFile(p); err == nil {
			return string(b), p, nil
		}
	}
	b, err := shippedSpecs.ReadFile("speclib/" + name + ".spec")
	if err != nil {
		return "", "", fmt.Errorf("no specification module named %q; `gnoprove -speclist` names the ones there are", name)
	}
	return string(b), "", nil
}

// shippedModule reports whether a module is part of the tool's own library:
// present in the embedded tree and not shadowed by a user -speclib directory.
func shippedModule(name string) bool {
	if _, err := shippedSpecs.ReadFile("speclib/" + name + ".spec"); err != nil {
		return false
	}
	for _, dir := range []string{composedSpeclib, userSpeclib} {
		if dir != "" {
			if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(name)+".spec")); err == nil {
				return false
			}
		}
	}
	return true
}

// specModules names every module in the shipped library.
func specModules() []string {
	var out []string
	entries, _ := shippedSpecs.ReadDir("speclib")
	var walk func(dir string)
	walk = func(dir string) {
		es, _ := shippedSpecs.ReadDir(dir)
		for _, e := range es {
			p := dir + "/" + e.Name()
			if e.IsDir() {
				walk(p)
				continue
			}
			if name, ok := strings.CutSuffix(strings.TrimPrefix(p, "speclib/"), ".spec"); ok {
				out = append(out, name)
			}
		}
	}
	for _, e := range entries {
		if e.IsDir() {
			walk("speclib/" + e.Name())
			continue
		}
		if name, ok := strings.CutSuffix(e.Name(), ".spec"); ok {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

var (
	shippedNamesOnce sync.Once
	shippedNames     map[string]string
)

// shippedModuleNames maps every bare function or predicate a shipped module
// declares to the module that declares it, so a call to one of them can say
// which module the file forgot to use.
func shippedModuleNames() map[string]string {
	shippedNamesOnce.Do(func() {
		shippedNames = map[string]string{}
		for _, name := range specModules() {
			src, err := specModule(name)
			if err != nil {
				continue
			}
			_, _, body := splitModule(src)
			for _, d := range splitGhostDecls(strings.TrimSpace(body)) {
				if n := ghostCallName(d); n != "" {
					if _, seen := shippedNames[n]; !seen {
						shippedNames[n] = name
					}
				}
			}
		}
	})
	return shippedNames
}

// ghostCallName is the bare function or predicate name a ghost declaration
// declares: "" for a method, a contract, or anything else.
func ghostCallName(decl string) string {
	body := strings.TrimSpace(decl)
	for {
		line, rest, found := strings.Cut(body, "\n")
		t := strings.TrimSpace(line)
		// A nested opener is malformed and refused, but the names under it
		// still count: a sibling must not read an accessor of that name
		// (T325 A239, T318 a8).
		if t != "" && !strings.HasPrefix(t, "//") && !strings.HasPrefix(t, "/*@") {
			break
		}
		if !found {
			return ""
		}
		body = rest
	}
	for _, kw := range []string{"assume pure func ", "assume func ", "pure func ", "predicate ", "contract "} {
		rest, ok := strings.CutPrefix(body, kw)
		if !ok {
			continue
		}
		rest = strings.TrimSpace(rest)
		if strings.HasPrefix(rest, "(") {
			return "" // a method, named through its receiver
		}
		// A type-parameter list ends the name too: `f[T any]()` (T318 U3).
		if open := strings.IndexAny(rest, "(["); open > 0 {
			return strings.TrimSpace(rest[:open])
		}
		return ""
	}
	return ""
}

// splitModule takes a module apart: the comment block it opens with is the
// module's own documentation, the `use` clauses after it are what it builds
// on, and the rest is ghost text of exactly the shape a /*@ ... @*/ block
// holds. A later comment belongs to the declaration below it, so only the
// unbroken run of comments at the very top is documentation.
func splitModule(src string) (doc []string, uses []string, rest string) {
	lines := strings.Split(src, "\n")
	i := 0
	for ; i < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i]), "//"); i++ {
		doc = append(doc, strings.TrimSpace(lines[i]))
	}
	var body []string
	header := true
	for _, line := range lines[i:] {
		text := strings.TrimSpace(line)
		if header {
			if name, ok := parseUse(text); ok {
				uses = append(uses, name)
				continue
			}
			if text != "" && !strings.HasPrefix(text, "//") {
				header = false
			}
		}
		body = append(body, line)
	}
	return doc, uses, strings.Join(body, "\n")
}

// parseUse reads `use "avl/ledger"` and returns the name; a module taking a
// type, `use "avl/objects" Swap`, comes back as "avl/objects Swap".
func parseUse(line string) (string, bool) {
	rest, ok := strings.CutPrefix(line, "use ")
	if !ok {
		return "", false
	}
	rest = strings.TrimSpace(rest)
	arg := ""
	if i := strings.LastIndex(rest, "\" "); i > 0 && rest[0] == '"' {
		arg = strings.TrimSpace(rest[i+2:])
		rest = rest[:i+1]
		if !typeArgRe.MatchString(arg) {
			return "", false
		}
	}
	if len(rest) < 2 || rest[0] != '"' || rest[len(rest)-1] != '"' {
		return "", false
	}
	if arg != "" {
		return rest[1:len(rest)-1] + " " + arg, true
	}
	return rest[1 : len(rest)-1], true
}

var typeArgRe = regexp.MustCompile(`^\*?[A-Za-z_][A-Za-z0-9_]*(?:\.[A-Za-z_][A-Za-z0-9_]*)?$`)

// A module written over a type parameter T: `T`, `*T` and a `_T` suffix are
// the type, and each assumed method gets the type in its name, so two
// models of avl.Tree can sit in one package and a call picks its own.
var (
	typeParamRe  = regexp.MustCompile(`\bT\b`)
	typeSuffixRe = regexp.MustCompile(`_T\b`)
	assumeHeadRe = regexp.MustCompile(`(?m)^(assume func \([^)]*\) )([A-Za-z_][A-Za-z0-9_]*)\(`)
)

// instances maps an instantiated contract, normalised, back to the module's
// own text, which is what an oracle quotes.
var instances = map[string]string{}

func instantiate(src, arg string) string {
	// An imported type is written `grc20.Token`: the T in a type position
	// stays as the program names it, while the suffix that makes a ghost
	// name unique has no dot in it.
	arg = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(arg), "*"))
	suffix := arg
	if strings.Contains(arg, ".") {
		suffix = strings.ReplaceAll(arg, ".", "_")
	}
	src = typeSuffixRe.ReplaceAllString(src, "_"+suffix)
	src = typeParamRe.ReplaceAllString(src, arg)
	return assumeHeadRe.ReplaceAllString(src, "${1}${2}_"+suffix+"(")
}

// typedModules are the modules written over a type parameter.
var typedModules = map[string]bool{"avl/objects": true, "avl/map": true}

// splitUse takes "avl/objects Swap" apart.
func splitUse(name string) (module, arg string) {
	module, arg, _ = strings.Cut(name, " ")
	return module, arg
}

// specImports returns the modules this file uses, in source order. A `use`
// clause is file-scoped: it may sit anywhere, and it is consumed here so no
// contract picks it up as one of its own lines.
func (t *translator) specImports() []string {
	var out []string
	st := &lexState{}
	for i, line := range t.lines {
		if st.inRaw || st.inBlock {
			advanceLex(st, line, 0)
			continue
		}
		text := strings.TrimSpace(line)
		rest, ok := strings.CutPrefix(text, "// @")
		if !ok {
			advanceLex(st, line, 0)
			continue
		}
		if name, ok := parseUse(strings.TrimSpace(rest)); ok {
			out = append(out, name)
			t.used[i] = true
		}
		advanceLex(st, line, 0)
	}
	return out
}

// packageUsesValueMap reports whether any file of the package names
// avl/pkgmap: the tree model is a package-wide decision, so a file that does
// not name it must not decide one way by being processed first.
func packageUsesValueMap(srcs [][]string) bool {
	for _, lines := range srcs {
		st := &lexState{}
		for _, line := range lines {
			if st.inRaw || st.inBlock {
				advanceLex(st, line, 0)
				continue
			}
			rest, ok := strings.CutPrefix(strings.TrimSpace(line), "// @")
			if !ok {
				advanceLex(st, line, 0)
				continue
			}
			if name, ok := parseUse(strings.TrimSpace(rest)); ok && name == "avl/pkgmap" {
				return true
			}
			advanceLex(st, line, 0)
		}
	}
	return false
}

// expandSpec returns every declaration the named modules bring in, each
// module expanded once and after the ones it uses. `seen` carries across
// files so a package declares a module once however many files use it.
// pkgHasValueMap says whether *any* file of the package names avl/pkgmap, so
// the model is chosen once per package and not by file order. Callers with
// one file may omit it; then this file's own names decide.
func expandSpec(src *translator, names []string, seen map[string]bool, pkgHasValueMap ...bool) ([]string, []error) {
	valueMap := slices.Contains(names, "avl/pkgmap")
	if len(pkgHasValueMap) > 0 {
		valueMap = pkgHasValueMap[0]
	}
	var decls []string
	var errs []error
	var visit func(name string, stack []string)
	visit = func(name string, stack []string) {
		// A Gno package's own API is its generated spec: the declarations
		// are made where a clause calls them, so there is nothing to expand.
		if isGnoPkgPath(name) {
			if seen[name] {
				return
			}
			seen[name] = true
			if src == nil || src.ti == nil || src.ti.pkg == nil {
				errs = append(errs, fmt.Errorf("`use %q`: no type information to read the package's spec", name))
				return
			}
			if src.gnoSpecPackage(name) == nil {
				errs = append(errs, fmt.Errorf("`use %q`: this file does not import that package", name))
				return
			}
			if src.gnoSpecPkgs == nil {
				src.gnoSpecPkgs = map[string]bool{}
			}
			src.gnoSpecPkgs[name] = true
			return
		}
		// A package that names avl/pkgmap states its own model for a
		// package-level tree, so the implied balance sheet does not apply:
		// both declare Tree, and one predicate has one meaning.
		if name == "avl/ledger" && valueMap {
			return
		}
		for _, s := range stack {
			if s == name {
				errs = append(errs, fmt.Errorf("specification module %q uses itself, through %s",
					name, strings.Join(stack, " -> ")))
				return
			}
		}
		module, arg := splitUse(name)
		if typedModules[module] != (arg != "") {
			if !seen["\x00"+name] {
				errs = append(errs, fmt.Errorf("specification module %q %s", module,
					map[bool]string{true: "names the type it holds: write `use \"" + module + "\" T`", false: "takes no type"}[typedModules[module]]))
			}
			seen["\x00"+name] = true
			return
		}
		if seen[name] {
			return
		}
		modSrc, userPath, err := specModuleResolved(module)
		if err != nil {
			errs = append(errs, err)
			seen[name] = true // report it once, not once per file
			return
		}
		if w := oddWord(modSrc); userPath != "" && w != "" {
			errs = append(errs, fmt.Errorf("specification module %q: the name `%s` holds letters other than a-z, A-Z, 0-9 and _: rename it", module, w))
			seen[name] = true
			return
		}
		if w := oddSign(modSrc); userPath != "" && w != "" {
			errs = append(errs, fmt.Errorf("specification module %q: %s", module, oddSignMsg(w)))
			seen[name] = true
			return
		}
		if src != nil && userPath != "" {
			if !slices.Contains(src.userSpecFiles, userPath) {
				src.userSpecFiles = append(src.userSpecFiles, userPath)
			}
			if src.userSpecModules == nil {
				src.userSpecModules = map[string]bool{}
			}
			src.userSpecModules[module] = true
		}
		// Verify import-path binding for composed specs (C-04): a spec exported
		// from `gno.land/p/demo/safe/util` must only bind when the consumer
		// actually imports that exact path (non-blank) and no other import
		// collides by package name OR local AST import alias.
		if wantImport, wantPkg := composeSpecBinding(modSrc); wantImport != "" && src != nil && src.ti != nil && src.ti.pkg != nil {
			if src.composeModPath == nil {
				src.composeModPath = map[string]string{}
			}
			src.composeModPath[module] = wantImport
			matched := false
			var conflict string
			var conflictHow string
			if len(src.pkgFiles) > 0 {
				for _, pf := range src.pkgFiles {
					for _, d := range pf.Decls {
						imp, ok := d.(*gnolang.ImportDecl)
						if !ok {
							continue
						}
						impPath := strings.Trim(imp.PkgPath, "\"")
						localAlias := string(imp.Name)
						if localAlias == "_" {
							continue // blank import cannot satisfy or bind a composed contract
						}
						if impPath == wantImport {
							matched = true
						}
						if wantPkg != "" && localAlias != "" && localAlias != "." && localAlias == wantPkg && impPath != wantImport {
							conflict = impPath
							conflictHow = "aliased as"
						}
					}
				}
			}
			for _, imp := range src.ti.pkg.Imports() {
				if len(src.pkgFiles) == 0 && imp.Path() == wantImport {
					matched = true
				}
				if wantPkg != "" && imp.Path() != wantImport && imp.Name() == wantPkg {
					conflict = imp.Path()
					conflictHow = "sharing name"
				}
			}
			if conflict != "" {
				errs = append(errs, fmt.Errorf("`use %q`: composed specification is bound to %q, which conflicts with imported package %q %s %q",
					module, wantImport, conflict, conflictHow, wantPkg))
				seen[name], seen[module] = true, true
				return
			}
			if !matched {
				errs = append(errs, fmt.Errorf("`use %q`: composed specification is bound to %q, which this package does not import",
					module, wantImport))
				seen[name], seen[module] = true, true
				return
			}
		}
		doc, uses, body := splitModule(modSrc)
		for _, u := range uses {
			visit(u, append(stack, name))
		}
		seen[name], seen[module] = true, true
		if arg != "" {
			for _, d := range splitGhostDecls(strings.TrimSpace(body)) {
				if n := normClause(d); strings.HasPrefix(n, "assume ") || strings.HasPrefix(n, "pure func ") || strings.HasPrefix(n, "predicate ") {
					instances[normClause(instantiate(d, arg))] = n
				}
			}
			body = instantiate(body, arg)
		}
		banner := append([]string{"// ---- " + name + " ----"}, doc...)
		decls = append(decls, rawBlockMark+strings.Join(banner, "\n"))
		for _, d := range splitGhostDecls(strings.TrimSpace(body)) {
			if strings.TrimSpace(d) != "" {
				decls = append(decls, d)
			}
		}
	}
	for _, name := range names {
		visit(name, nil)
	}
	return decls, errs
}

// shippedPkgPaths maps a short package name used inside a shipped `speclib/`
// module to its canonical Gno import path(s). Every shipped module declaring
// `assume [pure] func` over an external package MUST resolve here so a
// malicious package sharing the short name (e.g. `gno.land/p/evil/bech32`)
// can never hijack a shipped oracle-tested contract.
func shippedPkgPaths(module, pkgName string) []string {
	switch pkgName {
	case "errors", "strings", "strconv", "bytes", "time", "html", "regexp", "sort", "math", "chain":
		return []string{pkgName}
	case "bits":
		return []string{"math/bits"}
	case "overflow":
		return []string{"math/overflow"}
	case "url":
		return []string{"net/url"}
	case "bech32":
		return []string{"crypto/bech32"}
	case "banker":
		return []string{"chain/banker"}
	case "runtime":
		return []string{"chain/runtime"}
	case "unsafe":
		return []string{"chain/runtime/unsafe"}
	case "params":
		return []string{"chain/params"}
	case "markdown":
		return []string{"chain/markdown"}
	case "addrset":
		return []string{"gno.land/p/nt/addrset/v0", "gno.land/p/moul/addrset/v0"}
	case "avl":
		return []string{"gno.land/p/nt/avl/v0"}
	case "blog":
		return []string{"gno.land/p/gnoland/blog/v0"}
	case "bptree":
		return []string{"gno.land/p/nt/bptree/v0"}
	case "cford32":
		return []string{"gno.land/p/nt/cford32/v0"}
	case "coinsort":
		return []string{"gno.land/p/leon/coinsort/v0"}
	case "commondao":
		return []string{"gno.land/p/nt/commondao/v0"}
	case "ctg":
		return []string{"gno.land/p/leon/ctg/v0"}
	case "dao":
		return []string{"gno.land/r/gov/dao"}
	case "fifo":
		return []string{"gno.land/p/moul/fifo/v0"}
	case "fqname":
		return []string{"gno.land/p/nt/fqname/v0"}
	case "grc20":
		return []string{"gno.land/p/nt/grc20/v0"}
	case "grc20reg":
		return []string{"gno.land/r/nt/grc20reg/v0"}
	case "grc721":
		return []string{"gno.land/p/nt/grc721/v0"}
	case "md":
		if module == "md/mason" {
			return []string{"gno.land/p/mason/md/v0"}
		}
		return []string{"gno.land/p/moul/md/v0"}
	case "mdtable":
		return []string{"gno.land/p/moul/mdtable/v0"}
	case "mux":
		return []string{"gno.land/p/nt/mux/v0"}
	case "ownable":
		return []string{"gno.land/p/nt/ownable/v0"}
	case "realmpath":
		return []string{"gno.land/p/moul/realmpath/v0"}
	case "rotree":
		return []string{"gno.land/p/nt/avl/rotree/v0"}
	case "sanitize":
		return []string{"gno.land/p/nt/markdown/sanitize/v0"}
	case "seqid":
		return []string{"gno.land/p/nt/seqid/v0"}
	case "txlink":
		return []string{"gno.land/p/moul/txlink/v0"}
	case "uint256":
		return []string{"gno.land/p/onbloc/uint256/v0"}
	case "users":
		return []string{"gno.land/r/sys/users"}
	}
	return nil
}

// moduleExpectedPkgPaths returns the canonical import path(s) that an assumed
// declaration for pkgName inside the currently active spec module must bind to,
// or nil when no canonical path constraint applies.
func (t *translator) moduleExpectedPkgPaths(pkgName string) []string {
	if t.specModule == "" {
		return nil
	}
	if p := t.composeModPath[t.specModule]; p != "" {
		return []string{p}
	}
	if !t.userSpecModules[t.specModule] {
		return shippedPkgPaths(t.specModule, pkgName)
	}
	return nil
}

// composeSpecBinding extracts `// COMPOSE-IMPORT: <path>` and
// `// COMPOSE-PKGNAME: <name>` directives from a composed specification header.
func composeSpecBinding(modSrc string) (importPath, pkgName string) {
	for _, line := range strings.Split(modSrc, "\n") {
		tr := strings.TrimSpace(line)
		if !strings.HasPrefix(tr, "//") && tr != "" {
			break
		}
		if rest, ok := strings.CutPrefix(tr, "// COMPOSE-IMPORT:"); ok {
			importPath = strings.TrimSpace(rest)
		} else if rest, ok := strings.CutPrefix(tr, "// COMPOSE-PKGNAME:"); ok {
			pkgName = strings.TrimSpace(rest)
		}
	}
	return importPath, pkgName
}

// The oracles' own sources, one Gno package per module under oracle/:
// each clause an oracle tests is quoted in a comment directly above the
// `if` that tests it, so coverage is read here rather than kept as a list.
//
//go:embed oracle/*/*_test.gno
var oracleFS embed.FS

// oracleSrc is every oracle test file, joined; a variable so tests can edit it.
var oracleSrc = func() string {
	files, _ := fs.Glob(oracleFS, "oracle/*/*_test.gno")
	var b strings.Builder
	for _, f := range files {
		src, _ := oracleFS.ReadFile(f)
		b.Write(src)
		b.WriteString("\n")
	}
	return b.String()
}()

// normClause is a declaration's text without comments, blank lines or
// indentation, so a clause compares equal however it was laid out.
func normClause(src string) string {
	var out []string
	for _, line := range strings.Split(src, "\n") {
		line = strings.TrimSpace(line)
		// A stub's nopanic flag is checked by its own oracle row (T307b).
		if line != "" && !strings.HasPrefix(line, "//") && line != "nopanic" && !strings.HasPrefix(line, "nopanic ") {
			out = append(out, line)
		}
	}
	return strings.Join(out, "\n")
}

// oracleClauses is every clause an oracle test quotes AND exercises: the
// quote must be followed at once by an `if` that calls the function it names.
func oracleClauses() map[string]bool {
	out := map[string]bool{}
	lines := strings.Split(oracleSrc, "\n")
	for i := 0; i < len(lines); i++ {
		head, ok := strings.CutPrefix(strings.TrimSpace(lines[i]), "// ")
		if !ok || !strings.HasPrefix(head, "assume ") {
			continue
		}
		clause := []string{head}
		j := i + 1
		for ; j < len(lines); j++ {
			rest, ok := strings.CutPrefix(strings.TrimSpace(lines[j]), "//")
			if !ok || !strings.HasPrefix(rest, "  ") {
				break // a continuation is indented under the head
			}
			clause = append(clause, strings.TrimSpace(rest))
		}
		next := ""
		if j < len(lines) {
			next = strings.TrimSpace(lines[j])
		}
		if m := clauseMethod(head); m != "" && strings.HasPrefix(next, "if ") &&
			strings.Contains(next, "."+m+"(") {
			out[strings.Join(clause, "\n")] = true
		}
		i = j - 1
	}
	return out
}

// clauseMethod is the name an `assume ... func (r T) Name(...)` or an
// `assume ... func pkg.Name(...)` declares.
func clauseMethod(head string) string {
	_, rest, ok := strings.Cut(head, "func ")
	if !ok {
		return ""
	}
	if r, ok := strings.CutPrefix(rest, "("); ok {
		if _, rest, ok = strings.Cut(r, ")"); !ok {
			return ""
		}
	}
	name, _, ok := strings.Cut(strings.TrimSpace(rest), "(")
	if !ok {
		return ""
	}
	if _, after, ok := strings.Cut(name, "."); ok {
		name = after
	}
	return name
}

// shippedContracts is every `assume` in a shipped module that carries a
// clause, by normalised text. Not the -speclib override: the oracle ran ours.
func shippedContracts(module string) []string {
	b, err := shippedSpecs.ReadFile("speclib/" + module + ".spec")
	if err != nil {
		return nil
	}
	return moduleContracts(string(b))
}

// moduleContracts is shippedContracts on a module's text.
func moduleContracts(src string) []string {
	_, _, body := splitModule(src)
	var out []string
	for _, d := range splitGhostDecls(strings.TrimSpace(body)) {
		n := normClause(d)
		if strings.HasPrefix(n, "assume ") && strings.Contains(n, "\n") {
			out = append(out, n)
		}
	}
	return out
}

// stdModules names every shipped std/* module: the ones an import implies.
func stdModules() []string {
	var out []string
	for _, m := range specModules() {
		if strings.HasPrefix(m, "std/") {
			out = append(out, m)
		}
	}
	return out
}

var (
	oracleCacheMu  sync.Mutex
	oracleCacheSrc string
	oracleCacheMap map[string]bool

	shippedContractSetOnce sync.Once
	shippedContractSetVal  map[string]bool
)

func shippedContractSet() map[string]bool {
	shippedContractSetOnce.Do(func() {
		shippedContractSetVal = map[string]bool{}
		for _, m := range specModules() {
			for _, c := range shippedContracts(m) {
				shippedContractSetVal[c] = true
			}
		}
	})
	return shippedContractSetVal
}

// oracleClausesCached returns oracleClauses(), rebuilding only if oracleSrc changed.
func oracleClausesCached() map[string]bool {
	oracleCacheMu.Lock()
	defer oracleCacheMu.Unlock()
	if oracleCacheMap != nil && oracleCacheSrc == oracleSrc {
		return oracleCacheMap
	}
	oracleCacheSrc = oracleSrc
	oracleCacheMap = oracleClauses()
	return oracleCacheMap
}

// oracleRuns says whether an assumed contract is, word for word, a clause
// of a shipped module that check-premises.sh runs on the VM. An
// author's own contract under the same name is not what an oracle ran.
func oracleRuns(src string) bool {
	n := normClause(src)
	if tmpl, ok := instances[n]; ok {
		n = tmpl
	}
	if !oracleClausesCached()[n] {
		return false
	}
	return shippedContractSet()[n]
}

// impliedPkgModules maps a non-standard import path (any /vN suffix dropped)
// to the module its import implies. avl/node is not here: it models the
// tree's inside, not its clients.
var impliedPkgModules = map[string]string{
	"gno.land/p/nt/avl":  "avl/ledger",
	"gno.land/p/moul/md": "md/format",
}

var versionless = regexp.MustCompile(`/v[0-9]+$`)

// impliedModules is every shipped std/* module named after a standard
// package the file imports, plus impliedPkgModules' entries. An implied
// module must be one whose every clause an oracle runs, so applying it
// unasked adds no untested premise.
func impliedModules(file *gnolang.FileNode) []string {
	var out []string
	for _, d := range file.Decls {
		imp, ok := d.(*gnolang.ImportDecl)
		if !ok {
			continue
		}
		name := ""
		if strings.Contains(strings.Split(imp.PkgPath, "/")[0], ".") {
			name = impliedPkgModules[versionless.ReplaceAllString(imp.PkgPath, "")]
		} else if imp.PkgPath == "chain/banker" {
			name = "chain/banker"
		} else if n := "std/" + imp.PkgPath[strings.LastIndex(imp.PkgPath, "/")+1:]; slices.Contains(stdModules(), n) {
			name = n
		}
		if name != "" && !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	// Builtin `address` has no import statement, so auto-load std/address
	// whenever the file names the builtin `address` type (100% oracle-tested).
	// Builtin `address` has no import statement, so auto-load std/address
	// when a file uses `address` and calls .String() or .IsValid().
	hasAddr, hasAddrMethod := false, false
	gnolang.Transcribe(file, func(ns []gnolang.Node, ftype gnolang.TransField, index int,
		n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
		if stage == gnolang.TRANS_ENTER {
			switch x := n.(type) {
			case *gnolang.NameExpr:
				if x.Name == "address" {
					hasAddr = true
				}
			case *gnolang.SelectorExpr:
				if x.Sel == "String" || x.Sel == "IsValid" {
					hasAddrMethod = true
				}
			default:
				unlisted(x, 0) // no model is added, so less is known
			}
		}
		return n, gnolang.TRANS_CONTINUE
	})
	if hasAddr && hasAddrMethod && !slices.Contains(out, "std/address") {
		out = append(out, "std/address")
	}
	return out
}

// dropImpliedForSpec drops the module an import implies when the file also
// `use`s that package's generated spec (or an explicit replacement model like
// `avl/set` for `avl/ledger`): the author's chosen model wins, and one name
// cannot be both a pure function and a method or carry conflicting contracts.
func dropImpliedForSpec(uses, implied []string) []string {
	for _, u := range uses {
		if u == "avl/set" {
			implied = slices.DeleteFunc(implied, func(x string) bool { return x == "avl/ledger" })
			continue
		}
		if u == "chain/banker_slice" {
			implied = slices.DeleteFunc(implied, func(x string) bool { return x == "chain/banker" })
			continue
		}
		if !isGnoPkgPath(u) {
			continue
		}
		m := impliedPkgModules[versionless.ReplaceAllString(u, "")]
		if m == "" {
			continue
		}
		implied = slices.DeleteFunc(implied, func(x string) bool { return x == m })
	}
	return implied
}
