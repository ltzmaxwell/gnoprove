package main

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"go/types"
	"maps"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
	"github.com/gnolang/gno/tm2/pkg/std"
)

// The VM oracle: the Gno-expressible part of each exported function's
// contract restated as a `gno test`, run on deterministic samples that
// satisfy its requires. Heap permissions, old over heap and ghost calls are
// not restatable; such contracts are skipped and counted.

const ogenPrefix = "gnoproveOracle"

// ogenImpure skips a whole contract: the VM would run the callee's side
// effects inside the assertion, between the call and the check.
const ogenImpure = "calls a non-pure function"

// ogenVariants is how many samples each parameter type offers: zeros,
// ones, max values, mixed.
const ogenVariants = 4

// ogenMaxSamples caps the sample tuples one test runs.
const ogenMaxSamples = 64

// ogenRandMin and ogenRandMax bound the random variants one sampler carries:
// enough that a fuzz tuple usually draws a fresh value, few enough to read.
const (
	ogenRandMin = 8
	ogenRandMax = 64
)

type ogenPkg struct {
	fset    *token.FileSet
	file    *ast.File
	pkg     *types.Package
	lines   []string
	imports map[string]string // local name -> path, of the input file
	used    map[string]string // imports the generated file needs

	pure       map[string]bool      // "F", "T.M", "pkg.F" -> declared pure
	methodPure map[string]string    // method name -> pure, impure or shipped
	typeInv    map[string][2]string // "T" -> [varName, expr] from `// @ invariant T(v): expr`
	samplers   map[string]string    // type and length hint -> helper name
	helperSrc  []string
	badConst   map[*types.Const]bool // built from a rounded value

	fuzz int   // -fuzz: extra sample tuples per contract
	seed int64 // -fuzz: the PRNG seed
	rng  *rand.Rand

	randCases int // random variants each sampler carries when -fuzz is on
	edgeDraw  int // small-integer draws so far, so -16..16 is swept

	evilEmitted    bool // adversarial String()/Error() re-entry helper emitted
	panicEmitted   bool // adversarial panicking String()/Error() helper emitted
	reaches        bool // the helper of ticketGuard emitted
	samplerNopanic bool // current test checks nopanic, so panicking interface draws apply
}

// ogenOpts selects the fuzz samples; the zero value is the fixed run.
type ogenOpts struct {
	Fuzz int
	Seed int64
	Only map[string]bool // -only: labels to restate; nil restates every contract
}

type ogenResult struct {
	src       string
	expressed int
	skipped   []string // "<func>: <reason>"
	premises  []string // translator premises the file restates, verbatim
}

// runOracleGen is the -oracle entry point.
// ogenOnly parses -only: a comma-separated list of function labels.
func ogenOnly(s string) map[string]bool {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	m := map[string]bool{}
	for _, n := range strings.Split(s, ",") {
		if n = strings.TrimSpace(n); n != "" {
			m[n] = true
		}
	}
	return m
}

func runOracleGen(input, out string, opts ogenOpts) int {
	src, err := os.ReadFile(input)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	res, err := oracleGenerateOpts(input, src, opts)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if opts.Fuzz > 0 {
		fmt.Printf("seed %d: %s\n", opts.Seed, ogenSummary(res))
	} else {
		fmt.Println(ogenSummary(res))
	}
	if res.expressed == 0 && len(res.premises) == 0 && opts.Fuzz == 0 {
		return 0
	}
	if out == "" {
		out = strings.TrimSuffix(input, ".gno") + "_oracle_test.gno"
	}
	if err := os.WriteFile(out, []byte(res.src), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if opts.Fuzz == 0 {
		fmt.Println("wrote", out)
	}
	return 0
}

func ogenSummary(r *ogenResult) string {
	s := fmt.Sprintf("expressed %d contracts, skipped %d", r.expressed, len(r.skipped))
	if len(r.skipped) > 0 {
		s += " (" + strings.Join(r.skipped, "; ") + ")"
	}
	if n := len(r.premises); n > 0 {
		s += fmt.Sprintf("; restated %d %s", n, plural(n, "premise"))
	}
	return s
}

// ogenLoad type-checks the package of path the way the translator does.
func ogenLoad(path string, src []byte) (*ogenPkg, error) {
	name := packageName(src)
	mpkg := &std.MemPackage{
		Name:  name,
		Path:  "gno.land/p/translated/" + name,
		Files: packageFiles(path, src),
		Type:  gnolang.MPUserProd,
	}
	gofset, _, gofs, _, _, err := gnolang.GoParseMemPackage(mpkg, nil)
	if err != nil || len(gofs) == 0 {
		return nil, fmt.Errorf("%s: cannot parse: %v", path, err)
	}
	imp := newGnoImporter(path)
	conf := types.Config{
		Error:                    func(error) {},
		Importer:                 imp,
		DisableUnusedImportCheck: true,
	}
	info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{},
		Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{}}
	checked, _ := conf.Check(mpkg.Path, gofset, gofs, info)
	markInexactConsts(gofs, info, imp.badConst)
	p := &ogenPkg{fset: gofset, pkg: checked, badConst: imp.badConst, lines: strings.Split(string(src), "\n"),
		imports: map[string]string{}, used: map[string]string{}, samplers: map[string]string{},
		pure: map[string]bool{}, methodPure: map[string]string{}, typeInv: map[string][2]string{}}
	for _, f := range gofs {
		if filepath.Base(gofset.Position(f.Pos()).Filename) == filepath.Base(path) {
			p.file = f
		}
	}
	if p.file == nil || checked == nil {
		return nil, fmt.Errorf("%s: not found in its package", path)
	}
	p.collectPure(gofs, mpkg.Files)
	p.collectTypeInvariants()
	for _, im := range p.file.Imports {
		ipath, _ := strconv.Unquote(im.Path.Value)
		local := ipath[strings.LastIndex(ipath, "/")+1:]
		if im.Name != nil {
			local = im.Name.Name
		}
		p.imports[local] = ipath
	}
	return p, nil
}

// oracleGenerate is oracleGenerateOpts with no fuzz samples.
func oracleGenerate(path string, src []byte) (*ogenResult, error) {
	return oracleGenerateOpts(path, src, ogenOpts{})
}

// oracleGenerateOpts type-checks the package of path the way the translator
// does and emits the test file's text.
func oracleGenerateOpts(path string, src []byte, opts ogenOpts) (*ogenResult, error) {
	p, err := ogenLoad(path, src)
	if err != nil {
		return nil, err
	}
	name := p.pkg.Name()
	p.fuzz, p.seed = opts.Fuzz, opts.Seed
	if p.fuzz > 0 {
		p.rng = rand.New(rand.NewSource(p.seed))
		p.randCases = p.fuzz
		if p.randCases < ogenRandMin {
			p.randCases = ogenRandMin
		}
		if p.randCases > ogenRandMax {
			p.randCases = ogenRandMax
		}
	}

	res := &ogenResult{}
	var tests []string
	for _, d := range p.file.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok {
			continue
		}
		label := ogenLabel(fd)
		if !fd.Name.IsExported() {
			// Unexported functions are skipped in default -oracle output,
			// but allowed when explicitly named via -only (e.g. hunt.sh).
			if opts.Only == nil || (!opts.Only[label] && !opts.Only[strings.ReplaceAll(label, ".", "_")]) {
				continue
			}
		}
		clauses := p.contractOf(fd)
		if len(clauses) == 0 {
			continue
		}
		// -only narrows the run to the functions the prover claims verified.
		if opts.Only != nil && !opts.Only[label] && !opts.Only[strings.ReplaceAll(label, ".", "_")] {
			continue
		}
		// A skipped contract must not leave its imports or samplers behind.
		used, samplers, nh := maps.Clone(p.used), maps.Clone(p.samplers), len(p.helperSrc)
		evilWas, panicWas, reachesWas := p.evilEmitted, p.panicEmitted, p.reaches
		test, why := p.testFor(fd, label, clauses)
		if why != "" {
			p.used, p.samplers, p.helperSrc = used, samplers, p.helperSrc[:nh]
			p.evilEmitted, p.panicEmitted, p.reaches = evilWas, panicWas, reachesWas
			res.skipped = append(res.skipped, label+": "+why)
			continue
		}
		res.expressed++
		tests = append(tests, test)
	}
	if test, names := p.notNilTest(); test != "" {
		res.premises = names
		tests = append(tests, test)
	}

	var b strings.Builder
	if opts.Fuzz > 0 {
		fmt.Fprintf(&b, "// Code generated by gnoprove -oracle -fuzz %d -seed %d from %s. DO NOT EDIT.\n\n", opts.Fuzz, opts.Seed, filepath.Base(path))
	} else {
		fmt.Fprintf(&b, "// Code generated by gnoprove -oracle from %s. DO NOT EDIT.\n\n", filepath.Base(path))
	}
	fmt.Fprintf(&b, "package %s\n", name)
	if len(tests) > 0 {
		p.used["testing"] = "testing"
	}
	locals := make([]string, 0, len(p.used))
	for l := range p.used {
		locals = append(locals, l)
	}
	sort.Strings(locals)
	if len(locals) > 0 {
		b.WriteString("\nimport (\n")
		for _, l := range locals {
			if ip := p.used[l]; l == ip[strings.LastIndex(ip, "/")+1:] {
				fmt.Fprintf(&b, "\t%q\n", ip)
			} else {
				fmt.Fprintf(&b, "\t%s %q\n", l, ip)
			}
		}
		b.WriteString(")\n")
	}
	for _, h := range p.helperSrc {
		b.WriteString("\n" + strings.TrimSuffix(h, "\n"))
	}
	for _, t := range tests {
		b.WriteString("\n" + t)
	}
	res.src = b.String()
	return res, nil
}

// notNilTest restates the premise the translator records for each
// `var ErrX = errors.New(...)` (calls.go): the variable is not nil.
func (p *ogenPkg) notNilTest() (string, []string) {
	var b strings.Builder
	var premises []string
	for _, d := range p.file.Decls {
		gd, ok := d.(*ast.GenDecl)
		if !ok || gd.Tok != token.VAR {
			continue
		}
		for _, sp := range gd.Specs {
			vs := sp.(*ast.ValueSpec)
			for i, n := range vs.Names {
				if i >= len(vs.Values) || n.Name == "_" || !ogenErrorsNew(vs.Values[i]) {
					continue
				}
				pr := notNilPremise(n.Name)
				premises = append(premises, pr)
				fmt.Fprintf(&b, "\t// %s\n\tif %s == nil {\n\t\tt.Errorf(%q)\n\t}\n", pr, n.Name, n.Name+" is nil")
			}
		}
	}
	if len(premises) == 0 {
		return "", nil
	}
	return "func TestGnoproveOraclePremises(t *testing.T) {\n" + b.String() + "}\n", premises
}

// ogenErrorsNew is the translator's test (noteGlobalInit): a call to New
// selected from the name errors.
func ogenErrorsNew(e ast.Expr) bool {
	c, ok := e.(*ast.CallExpr)
	if !ok {
		return false
	}
	sel, ok := c.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "New" {
		return false
	}
	x, ok := sel.X.(*ast.Ident)
	return ok && x.Name == "errors"
}

func ogenLabel(fd *ast.FuncDecl) string {
	if fd.Recv == nil || len(fd.Recv.List) == 0 {
		return fd.Name.Name
	}
	t := fd.Recv.List[0].Type
	if s, ok := t.(*ast.StarExpr); ok {
		t = s.X
	}
	if id, ok := t.(*ast.Ident); ok {
		return id.Name + "." + fd.Name.Name
	}
	return fd.Name.Name
}

var ogenTypeInvRe = regexp.MustCompile(`^invariant\s+([A-Za-z_][A-Za-z0-9_]*)\s*\(\s*([A-Za-z_][A-Za-z0-9_]*)\s*\)\s*:\s*(.+)$`)

// collectTypeInvariants records `// @ invariant T(v): expr` declarations in
// the file so synthetic samples of T / *T satisfy T's assumed type invariant.
func (p *ogenPkg) collectTypeInvariants() {
	for _, line := range p.lines {
		rest, ok := strings.CutPrefix(strings.TrimSpace(line), "// @")
		if !ok {
			continue
		}
		if m := ogenTypeInvRe.FindStringSubmatch(strings.TrimSpace(rest)); m != nil {
			p.typeInv[m[1]] = [2]string{m[2], strings.TrimSpace(m[3])}
		}
	}
}

// typeInvGuard returns an expressible Gno guard enforcing q's type invariant
// on synthetic samples (or "" if q has no expressible type invariant).
func (p *ogenPkg) typeInvGuard(q ogenParam, locals map[string]bool) string {
	t := q.typ
	isPtr := false
	if ptr, ok := t.(*types.Pointer); ok {
		isPtr = true
		t = ptr.Elem()
	}
	named, ok := t.(*types.Named)
	if !ok || named.Obj() == nil || named.Obj().Pkg() != p.pkg {
		return ""
	}
	inv, ok := p.typeInv[named.Obj().Name()]
	if !ok {
		return ""
	}
	var conds []string
	if isPtr {
		conds = append(conds, q.name+" != nil")
	}
	for _, conj := range ogenConjuncts(inv[1]) {
		e, err := parser.ParseExpr(implications(conj))
		if err != nil || ogenIsAcc(e) {
			continue
		}
		subst := substIdent(e, inv[0], q.name)
		if p.expressible(subst, locals, false) == "" {
			conds = append(conds, p.print(subst))
		}
	}
	return strings.Join(conds, " && ")
}

func substIdent(e ast.Expr, from, to string) ast.Expr {
	switch x := e.(type) {
	case *ast.Ident:
		if x.Name == from {
			return ast.NewIdent(to)
		}
		return x
	case *ast.ParenExpr:
		return &ast.ParenExpr{X: substIdent(x.X, from, to)}
	case *ast.UnaryExpr:
		return &ast.UnaryExpr{Op: x.Op, X: substIdent(x.X, from, to)}
	case *ast.BinaryExpr:
		return &ast.BinaryExpr{Op: x.Op, X: substIdent(x.X, from, to), Y: substIdent(x.Y, from, to)}
	case *ast.SelectorExpr:
		return &ast.SelectorExpr{X: substIdent(x.X, from, to), Sel: x.Sel}
	case *ast.IndexExpr:
		return &ast.IndexExpr{X: substIdent(x.X, from, to), Index: substIdent(x.Index, from, to)}
	case *ast.StarExpr:
		return &ast.StarExpr{X: substIdent(x.X, from, to)}
	case *ast.TypeAssertExpr:
		return &ast.TypeAssertExpr{X: substIdent(x.X, from, to), Type: x.Type}
	case *ast.SliceExpr:
		return &ast.SliceExpr{X: substIdent(x.X, from, to), Low: substIdent(x.Low, from, to),
			High: substIdent(x.High, from, to), Max: substIdent(x.Max, from, to), Slice3: x.Slice3}
	case *ast.CallExpr:
		c := *x
		c.Fun = substIdent(x.Fun, from, to)
		c.Args = make([]ast.Expr, len(x.Args))
		for i, a := range x.Args {
			c.Args[i] = substIdent(a, from, to)
		}
		return &c
	default:
		unlisted(x, 0) // unchanged: only literals are left, and expressible refuses those
	}
	return e
}

// contractOf is the `// @` block above fd, continuation lines joined.
func (p *ogenPkg) contractOf(fd *ast.FuncDecl) []string {
	var out []string
	for _, c := range ogenBlock(p.lines, p.fset.Position(fd.Pos()).Line) {
		if strings.HasPrefix(c, "requires ") || strings.HasPrefix(c, "ensures ") ||
			strings.HasPrefix(c, "preserves ") || c == "nopanic" || strings.HasPrefix(c, "nopanic ") {
			out = append(out, c)
		}
	}
	return out
}

// ogenBlock is the `// @` block above line (1-based) of lines.
func ogenBlock(lines []string, line int) []string {
	var raw []string
	for _, i := range annotationLines(lines, line) {
		raw = append([]string{specClauseText(lines[i])}, raw...)
	}
	var block []string
	for _, c := range raw {
		if len(block) > 0 && !opensClause(c) {
			block[len(block)-1] = joinClause(block[len(block)-1], c)
			continue
		}
		block = append(block, c)
	}
	return block
}

var ogenShippedPureRe = regexp.MustCompile(`(?m)^assume pure func (?:\(\w+ \*?(\w+)\) (\w+)|(\w+)\.(\w+))\(`)

// collectPure records the package's `// @ pure` functions and methods, and
// those a shipped module assumes pure, keyed "F", "T.M" or "pkg.F".
func (p *ogenPkg) collectPure(gofs []*ast.File, files []*std.MemFile) {
	bodies := map[string][]string{}
	for _, f := range files {
		bodies[f.Name] = strings.Split(f.Body, "\n")
	}
	for _, f := range gofs {
		lines := bodies[filepath.Base(p.fset.Position(f.Pos()).Filename)]
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok {
				continue
			}
			pure := slices.Contains(ogenBlock(lines, p.fset.Position(fd.Pos()).Line), "pure")
			key := ogenLabel(fd)
			if fd.Recv != nil {
				if !pure || p.methodPure[fd.Name.Name] == "impure" {
					p.methodPure[fd.Name.Name] = "impure"
				} else {
					p.methodPure[fd.Name.Name] = "pure"
				}
			}
			p.pure[key] = pure
		}
	}
	for _, m := range specModules() {
		src, err := specModule(m)
		if err != nil {
			continue
		}
		for _, g := range ogenShippedPureRe.FindAllStringSubmatch(src, -1) {
			if g[2] != "" {
				p.pure[g[1]+"."+g[2]] = true
				if p.methodPure[g[2]] == "" {
					p.methodPure[g[2]] = "shipped"
				}
			} else {
				p.pure[g[3]+"."+g[4]] = true
			}
		}
	}
}

// calleePure says whether a contract may call c: a builtin, a conversion,
// or a function or method declared pure.
func (p *ogenPkg) calleePure(c *ast.CallExpr) bool {
	switch f := c.Fun.(type) {
	case *ast.Ident:
		switch p.pkg.Scope().Lookup(f.Name).(type) {
		case *types.TypeName:
			return true
		case *types.Func:
			return p.pure[f.Name]
		}
		switch types.Universe.Lookup(f.Name).(type) {
		case *types.Builtin, *types.TypeName:
			return true
		case nil:
			return true // a ghost name, reported as such by expressible
		}
		return false
	case *ast.SelectorExpr:
		if id, ok := f.X.(*ast.Ident); ok && p.imports[id.Name] != "" {
			return p.pure[id.Name+"."+f.Sel.Name]
		}
		// By name: every method of this name in the package must be pure.
		mp := p.methodPure[f.Sel.Name]
		return mp == "pure" || mp == "shipped"
	default:
		unlisted(f, 0) // false: the contract is not restated
	}
	return false
}

// ogenParam is one value the test passes: the receiver or a parameter.
type ogenParam struct {
	name     string
	typ      types.Type
	variadic bool
}

// testFor emits one test, or says why the contract is not restatable.
func (p *ogenPkg) testFor(fd *ast.FuncDecl, label string, clauses []string) (string, string) {
	obj, _ := p.pkg.Scope().Lookup(fd.Name.Name).(*types.Func)
	if fd.Recv != nil {
		obj = p.methodObj(fd)
	}
	if obj == nil {
		return "", "no type information"
	}
	sig := obj.Type().(*types.Signature)
	if sig.TypeParams().Len() > 0 || sig.RecvTypeParams().Len() > 0 {
		return "", "generic"
	}
	var params []ogenParam
	if r := sig.Recv(); r != nil {
		params = append(params, ogenParam{name: ogenName(r.Name(), "Recv", 0), typ: r.Type()})
	}
	for i := 0; i < sig.Params().Len(); i++ {
		v := sig.Params().At(i)
		params = append(params, ogenParam{name: ogenName(v.Name(), "Arg", i), typ: v.Type(),
			variadic: sig.Variadic() && i == sig.Params().Len()-1})
	}
	locals := map[string]bool{"result": sig.Results().Len() == 1}
	for _, q := range params {
		locals[q.name] = true
	}
	var resNames []string
	for i := 0; i < sig.Results().Len(); i++ {
		locals[fmt.Sprintf("res%d", i)] = true
		resNames = append(resNames, sig.Results().At(i).Name())
		if n := sig.Results().At(i).Name(); n != "" && n != "_" {
			locals[n] = true
		}
	}
	if locals["t"] || locals["testing"] {
		return "", "a parameter or result named t or testing"
	}

	var requires, ensures []string
	lenHint := map[string]int{}
	var partial []string
	var olds []string // precomputed `gnoproveOldN := e`
	isNopanic := false
	for _, c := range clauses {
		if c == "nopanic" {
			isNopanic = true
			continue
		}
		kw, rest, _ := strings.Cut(c, " ")
		rest = strings.TrimSpace(rest)
		// `nopanic if C` allows a panic outside C, so C guards the samples.
		if kw == "nopanic" {
			isNopanic = true
			guard, ok := strings.CutPrefix(rest, "if ")
			if !ok {
				continue
			}
			kw, rest = "requires", guard
		}
		if strings.Contains(rest, " is ") {
			return "", "callback binding"
		}
		for _, conj := range ogenConjuncts(rest) {
			e, err := parser.ParseExpr(implications(conj))
			if err != nil {
				if kw == "ensures" {
					partial = append(partial, "ensures `"+conj+"` is not Go syntax")
					continue
				}
				return "", "requires `" + conj + "` is not Go syntax"
			}
			if ogenIsAcc(e) {
				// A permission: every sample owns its values, if they are there.
				if g := p.ticketGuard(e, params, locals); g != "" && kw != "ensures" {
					requires = append(requires, g)
				}
				continue
			}
			if kw != "ensures" {
				var pre []string
				r, why := p.rewriteOld(e, fd, &pre, 0)
				if why == "" && len(pre) > 0 {
					why = "old in a precondition"
				}
				if why == "" {
					why = p.expressible(r, locals, false)
				}
				if why != "" {
					return "", "requires `" + conj + "`: " + why
				}
				requires = append(requires, p.print(r))
				ogenLenHints(e, lenHint)
			}
			if kw != "requires" {
				var pre []string
				e2, why := p.rewriteOld(e, fd, &pre, len(olds))
				for _, o := range pre {
					locals[strings.Fields(o)[0]] = true
				}
				if why == "" {
					why = p.expressible(e2, locals, true)
				}
				if strings.HasPrefix(why, ogenImpure) {
					return "", "ensures `" + conj + "`: " + why
				}
				if why != "" {
					partial = append(partial, "ensures `"+conj+"`: "+why)
					continue
				}
				olds = append(olds, pre...)
				ensures = append(ensures, strconv.Quote(conj), p.print(e2))
			}
		}
	}
	if len(ensures) == 0 && !isNopanic {
		why := "no ensures clause to check"
		if len(partial) > 0 {
			why = strings.Join(partial, "; ")
		}
		return "", why
	}

	// Samples, one helper per parameter type, shared across tests. A receiver,
	// or a parameter a contract reads through, must not get a nil draw.
	read := strings.Join(requires, " ")
	for i := 0; i < len(ensures); i += 2 {
		read += " " + ensures[i+1]
	}
	var b strings.Builder
	testName := "TestGnoproveOracle_" + strings.ReplaceAll(label, ".", "_")
	var helpers []string
	prevNopanic := p.samplerNopanic
	p.samplerNopanic = isNopanic
	defer func() { p.samplerNopanic = prevNopanic }()
	for i, q := range params {
		nonNil := false
		if _, ok := q.typ.Underlying().(*types.Pointer); ok {
			nonNil = fd.Recv != nil && i == 0
			if !nonNil && ogenReadsName(read, q.name) {
				nonNil = true
			}
		}
		key := fmt.Sprintf("%s/%d", p.typeString(q.typ), lenHint[q.name])
		if nonNil {
			key += "/nonnil"
		}
		if isNopanic {
			key += "/nopanic"
		}
		h, ok := p.samplers[key]
		if !ok {
			h = fmt.Sprintf("%sSample%d", ogenPrefix, len(p.samplers))
			body, why := p.sampler(h, q.typ, lenHint[q.name], nonNil)
			if why != "" {
				return "", q.name + ": " + why
			}
			p.samplers[key] = h
			p.helperSrc = append(p.helperSrc, body)
		}
		helpers = append(helpers, h)
	}
	if len(partial) > 0 {
		fmt.Fprintf(&b, "// Not restated: %s\n", strings.ReplaceAll(strings.Join(partial, "; "), "\n", " "))
	}
	fmt.Fprintf(&b, "func %s(t *testing.T) {\n\tchecked := 0\n", testName)
	if p.fuzz > 0 {
		b.WriteString("\tskipped := 0\n")
	}
	if p.fuzz > 0 && !isNopanic {
		b.WriteString("\treturned := 0\n")
	}
	fmt.Fprintf(&b, "\tfor _, ks := range [][]int{%s} {\n", p.tuples(params))
	var args []string
	for i, q := range params {
		fmt.Fprintf(&b, "\t\t%s := %s(ks[%d])\n", q.name, helpers[i], i)
		if i > 0 || fd.Recv == nil {
			a := q.name
			if q.variadic {
				a += "..."
			}
			args = append(args, a)
		}
	}
	// Enforce type invariants on synthetic samples (not on stateful
	// constructor-created values, whose invariant violation is a real bug).
	synthRequires := append([]string{}, requires...)
	for _, q := range params {
		if g := p.typeInvGuard(q, locals); g != "" {
			synthRequires = append(synthRequires, g)
		}
	}
	if len(synthRequires) > 0 {
		if p.fuzz > 0 {
			fmt.Fprintf(&b, "\t\tif !(%s) {\n\t\t\tskipped++\n\t\t\tcontinue\n\t\t}\n", strings.Join(synthRequires, " && "))
		} else {
			fmt.Fprintf(&b, "\t\tif !(%s) {\n\t\t\tcontinue\n\t\t}\n", strings.Join(synthRequires, " && "))
		}
	}
	b.WriteString("\t\tchecked++\n")
	callee := fd.Name.Name
	if fd.Recv != nil {
		callee = params[0].name + "." + callee
	}
	call := fmt.Sprintf("%s(%s)", callee, strings.Join(args, ", "))
	// Without nopanic a panic breaks no promise: drop that sample, run the rest.
	mayPanic := p.fuzz > 0 && !isNopanic
	emitBody := func(out *strings.Builder, ind, sampleExpr string) {
		inner := ind
		if mayPanic {
			fmt.Fprintf(out, "%sfunc() {\n%s\tdefer func() { _ = recover() }()\n", ind, ind)
			inner = ind + "\t"
		}
		if isNopanic {
			fmt.Fprintf(out, "%sfunc() {\n%s\tdefer func() {\n%s\t\tif r := recover(); r != nil {\n%s\t\t\tt.Errorf(\"%%s: nopanic violated (panicked: %%v) on sample %%v\", %q, r, %s)\n%s\t\t}\n%s\t}()\n",
				ind, ind, ind, ind, label, sampleExpr, ind, ind)
			inner = ind + "\t"
		}
		for _, o := range olds {
			fmt.Fprintf(out, "%s%s\n", inner, o)
		}
		if n := sig.Results().Len(); n > 0 {
			var rs []string
			for i := 0; i < n; i++ {
				rs = append(rs, fmt.Sprintf("res%d", i))
			}
			fmt.Fprintf(out, "%s%s := %s\n", inner, strings.Join(rs, ", "), call)
			for i, r := range rs {
				fmt.Fprintf(out, "%s_ = %s\n", inner, r)
				if nm := resNames[i]; nm != "" && nm != "_" && nm != r {
					fmt.Fprintf(out, "%s%s := %s\n%s_ = %s\n", inner, nm, r, inner, nm)
				}
			}
			if n == 1 && resNames[0] != "result" {
				fmt.Fprintf(out, "%sresult := res0\n%s_ = result\n", inner, inner)
			}
		} else {
			fmt.Fprintf(out, "%s%s\n", inner, call)
		}
		for i := 0; i < len(ensures); i += 2 {
			fmt.Fprintf(out, "%sif !(%s) {\n%s\tt.Errorf(\"%%s: ensures %%s does not hold on sample %%v\", %q, %s, %s)\n%s}\n",
				inner, ensures[i+1], inner, label, ensures[i], sampleExpr, inner)
		}
		if mayPanic {
			fmt.Fprintf(out, "%sreturned++\n", inner)
		}
		if isNopanic || mayPanic {
			fmt.Fprintf(out, "%s}()\n", ind)
		}
	}
	emitBody(&b, "\t\t", "ks")
	b.WriteString("\t}\n")
	if p.fuzz > 0 {
		p.emitStatefulChecks(&b, fd, params, requires, emitBody)
		fmt.Fprintf(&b, "\tif skipped > 0 {\n\t\tt.Logf(\"%%s: %%d samples skipped, requires does not hold\", %q, skipped)\n\t}\n", label)
	}
	b.WriteString("\tif checked == 0 {\n")
	fmt.Fprintf(&b, "\t\tt.Fatalf(\"%%s: no sample satisfies the requires\", %q)\n\t}\n", label)
	if mayPanic {
		fmt.Fprintf(&b, "\tif returned == 0 {\n\t\tt.Fatalf(\"%%s: no sample returned\", %q)\n\t}\n", label)
	}
	b.WriteString("}\n")
	return b.String(), ""
}

func (p *ogenPkg) methodObj(fd *ast.FuncDecl) *types.Func {
	t := fd.Recv.List[0].Type
	if s, ok := t.(*ast.StarExpr); ok {
		t = s.X
	}
	id, ok := t.(*ast.Ident)
	if !ok {
		return nil
	}
	tn, ok := p.pkg.Scope().Lookup(id.Name).(*types.TypeName)
	if !ok {
		return nil
	}
	named, ok := tn.Type().(*types.Named)
	if !ok {
		return nil
	}
	for i := 0; i < named.NumMethods(); i++ {
		if m := named.Method(i); m.Name() == fd.Name.Name {
			return m
		}
	}
	return nil
}

func ogenName(name, kind string, i int) string {
	if name == "" || name == "_" {
		return fmt.Sprintf("%s%s%d", ogenPrefix, kind, i)
	}
	return name
}

// tuples lists the fixed sample tuples, then with -fuzz draws N more from
// the seeded PRNG; each index selects one of the type's edge variants.
func (p *ogenPkg) tuples(params []ogenParam) string {
	n := len(params)
	base := ogenTuples(n)
	if p.fuzz <= 0 || n == 0 {
		return base
	}
	// Before any draw: one tuple per integer argument per sweep value, so a
	// contract false only at a small int is tried every night (A273). Then the
	// first nine sweep values (0..8, see sweepValues) paired across two integer
	// arguments, so a contract false only at a pair like (2,3) is tried too.
	var out []string
	sweeps := make([][]string, n)
	for j, q := range params {
		sweeps[j] = p.sweepValues(q.typ)
		for i := range sweeps[j] {
			ks := make([]string, n)
			for k := range ks {
				ks[k] = "0"
			}
			ks[j] = strconv.Itoa(ogenVariants + p.randCases + i)
			out = append(out, "{"+strings.Join(ks, ", ")+"}")
		}
	}
	baseIdx := ogenVariants + p.randCases
	for a := 0; a < n; a++ {
		for b := a + 1; b < n; b++ {
			na, nb := min(len(sweeps[a]), 9), min(len(sweeps[b]), 9)
			for ia := 0; ia < na; ia++ {
				for ib := 0; ib < nb; ib++ {
					ks := make([]string, n)
					for k := range ks {
						ks[k] = "0"
					}
					ks[a] = strconv.Itoa(baseIdx + ia)
					ks[b] = strconv.Itoa(baseIdx + ib)
					out = append(out, "{"+strings.Join(ks, ", ")+"}")
				}
			}
		}
	}
	out = append(out, base)
	for f := 0; f < p.fuzz; f++ {
		ks := make([]string, n)
		for j := range ks {
			if f < p.randCases {
				// Sweep every random variant so no draw is left unused.
				ks[j] = strconv.Itoa(ogenVariants + (f+j)%p.randCases)
			} else {
				ks[j] = strconv.Itoa(p.rng.Intn(ogenVariants + p.randCases))
			}
		}
		out = append(out, "{"+strings.Join(ks, ", ")+"}")
	}
	return strings.Join(out, ", ")
}

// ogenTuples lists the sample index tuples: the full product when it is
// small, otherwise a deterministic spread over it.
func ogenTuples(n int) string {
	total := 1
	for i := 0; i < n && total <= ogenMaxSamples; i++ {
		total *= ogenVariants
	}
	var out []string
	for s := 0; s < min(total, ogenMaxSamples); s++ {
		ks := make([]string, n)
		for j := 0; j < n; j++ {
			k := s
			if total > ogenMaxSamples {
				k = s/ipow(ogenVariants, j%3) + j
			} else {
				k = s / ipow(ogenVariants, n-1-j)
			}
			ks[j] = strconv.Itoa(k % ogenVariants)
		}
		out = append(out, "{"+strings.Join(ks, ", ")+"}")
	}
	return strings.Join(out, ", ")
}

func ipow(b, e int) int {
	r := 1
	for ; e > 0; e-- {
		r *= b
	}
	return r
}

// ogenConjuncts splits a clause on its top-level &&.
func ogenConjuncts(src string) []string {
	var out []string
	for {
		at := indexTopLevel(src, "&&")
		if at < 0 || strings.Contains(src, "==>") || strings.HasPrefix(src, "forall ") || strings.HasPrefix(src, "exists ") {
			return append(out, strings.TrimSpace(src))
		}
		out = append(out, strings.TrimSpace(src[:at]))
		src = src[at+2:]
	}
}

func ogenIsAcc(e ast.Expr) bool {
	for {
		pe, ok := e.(*ast.ParenExpr)
		if !ok {
			break
		}
		e = pe.X
	}
	c, ok := e.(*ast.CallExpr)
	if !ok {
		return false
	}
	id, ok := c.Fun.(*ast.Ident)
	return ok && (id.Name == "acc" || id.Name == "accAll" || id.Name == "owns" || id.Name == "reads")
}

// ticketGuard asks of a sample that the place a ticket names can be reached:
// owns(x.(*T).n) says that x holds a *T, and that it is not nil.
func (p *ogenPkg) ticketGuard(e ast.Expr, params []ogenParam, locals map[string]bool) string {
	c, ok := ast.Unparen(e).(*ast.CallExpr)
	if !ok || len(c.Args) == 0 {
		return ""
	}
	at := ast.Unparen(c.Args[0])
	switch x := at.(type) {
	case *ast.Ident:
		for _, q := range params {
			if _, ptr := q.typ.Underlying().(*types.Pointer); ptr && q.name == x.Name {
				return x.Name + " != nil"
			}
		}
		return ""
	case *ast.SelectorExpr, *ast.StarExpr, *ast.IndexExpr:
	default:
		return ""
	}
	if p.expressible(at, locals, false) != "" {
		return ""
	}
	if !p.reaches {
		p.reaches = true
		p.helperSrc = append(p.helperSrc, "func "+ogenPrefix+"Reaches(f func()) (ok bool) {\n\tdefer func() { ok = recover() == nil }()\n\tf()\n\treturn true\n}\n")
	}
	return ogenPrefix + "Reaches(func() { _ = " + p.print(at) + " })"
}

// ogenLenHints records `len(p) == N` and `len(p.f) == N` so a slice sample
// gets the length its requires asks for.
func ogenLenHints(e ast.Expr, hint map[string]int) {
	be, ok := e.(*ast.BinaryExpr)
	if !ok || be.Op != token.EQL {
		return
	}
	c, ok := be.X.(*ast.CallExpr)
	lit, ok2 := be.Y.(*ast.BasicLit)
	if !ok || !ok2 || len(c.Args) != 1 {
		return
	}
	if id, ok := c.Fun.(*ast.Ident); !ok || id.Name != "len" {
		return
	}
	const maxOgenSliceLen = 64
	n64, err := strconv.ParseInt(lit.Value, 0, 0)
	n := int(n64)
	if err != nil || n < 0 || n > maxOgenSliceLen {
		return
	}
	root := c.Args[0]
	for {
		if s, ok := root.(*ast.SelectorExpr); ok {
			root = s.X
			continue
		}
		break
	}
	if id, ok := root.(*ast.Ident); ok {
		hint[id.Name] = n
	}
}

// expressible says why e cannot run on the VM, or "" when it can.
func (p *ogenPkg) expressible(e ast.Expr, locals map[string]bool, post bool) string {
	why := ""
	ast.Inspect(e, func(n ast.Node) bool {
		if why != "" {
			return false
		}
		switch x := n.(type) {
		case *ast.Ident:
			switch {
			case locals[x.Name]:
				if !post && (x.Name == "result" || strings.HasPrefix(x.Name, "res")) && !p.isParam(x.Name, locals) {
					why = "names a result before the call"
				}
			case x.Name == "true" || x.Name == "false" || x.Name == "nil":
			case p.pkg.Scope().Lookup(x.Name) != nil:
			case p.imports[x.Name] != "":
				p.used[x.Name] = p.imports[x.Name]
			case types.Universe.Lookup(x.Name) != nil:
			default:
				why = "names " + x.Name + ", a ghost or unknown name"
			}
		case *ast.SelectorExpr:
			// Only X is a name; Sel is a field or method of it.
			if why = p.expressible(x.X, locals, post); why != "" {
				return false
			}
			return false
		case *ast.CallExpr:
			if id, ok := x.Fun.(*ast.Ident); ok {
				switch id.Name {
				case "old":
					why = "old over heap"
				case "acc", "accAll", "owns", "reads", "implies", "perm", "unfolding", "same":
					why = id.Name + " has no Gno form"
				}
			}
			if why == "" && !p.calleePure(x) {
				why = ogenImpure + " " + p.print(x.Fun)
			}
		case *ast.CompositeLit, *ast.FuncLit:
			why = "a literal the oracle does not restate"
		default:
			unlisted(n, kBuilds) // only names and literals may have no form in a test; parts are visited
		}
		return why == ""
	})
	return why
}

func (p *ogenPkg) isParam(name string, locals map[string]bool) bool {
	return locals[name] && name != "result" && !regexpRes(name)
}

func regexpRes(name string) bool {
	rest, ok := strings.CutPrefix(name, "res")
	if !ok || rest == "" {
		return false
	}
	_, err := strconv.Atoi(rest)
	return err == nil
}

// rewriteOld replaces old(e) by a copy taken before the call, when e is a
// value no call can change behind the copy's back; implies(a, b) becomes
// !a || b.
func (p *ogenPkg) rewriteOld(e ast.Expr, fd *ast.FuncDecl, pre *[]string, base int) (ast.Expr, string) {
	why := ""
	var walk func(ast.Expr) ast.Expr
	walk = func(e ast.Expr) ast.Expr {
		switch x := e.(type) {
		case *ast.CallExpr:
			if id, ok := x.Fun.(*ast.Ident); ok && len(x.Args) == 1 && id.Name == "old" {
				if fd == nil || fd.Body == nil {
					why = "old on bodiless declaration"
					return e
				}
				tv, err := types.Eval(p.fset, p.pkg, fd.Body.Lbrace+1, p.print(x.Args[0]))
				if err != nil || !ogenPlain(tv.Type) {
					why = "old over heap"
					return e
				}
				name := fmt.Sprintf("%sOld%d", ogenPrefix, base+len(*pre))
				*pre = append(*pre, fmt.Sprintf("%s := %s", name, p.print(x.Args[0])))
				return ast.NewIdent(name)
			}
			if id, ok := x.Fun.(*ast.Ident); ok && len(x.Args) == 2 && id.Name == "implies" {
				return &ast.BinaryExpr{Op: token.LOR,
					X: &ast.UnaryExpr{Op: token.NOT, X: &ast.ParenExpr{X: walk(x.Args[0])}},
					Y: &ast.ParenExpr{X: walk(x.Args[1])}}
			}
			c := *x
			c.Args = make([]ast.Expr, len(x.Args))
			for i, a := range x.Args {
				c.Args[i] = walk(a)
			}
			c.Fun = walk(x.Fun)
			return &c
		case *ast.ParenExpr:
			return &ast.ParenExpr{X: walk(x.X)}
		case *ast.UnaryExpr:
			return &ast.UnaryExpr{Op: x.Op, X: walk(x.X)}
		case *ast.BinaryExpr:
			return &ast.BinaryExpr{Op: x.Op, X: walk(x.X), Y: walk(x.Y)}
		case *ast.SelectorExpr:
			return &ast.SelectorExpr{X: walk(x.X), Sel: x.Sel}
		case *ast.IndexExpr:
			return &ast.IndexExpr{X: walk(x.X), Index: walk(x.Index)}
		default:
			unlisted(x, 0) // unchanged: an old or implies left inside is refused by expressible
		}
		return e
	}
	out := walk(e)
	return out, why
}

// ogenPlain is a type whose value a copy fully captures.
func ogenPlain(t types.Type) bool {
	switch u := t.Underlying().(type) {
	case *types.Basic:
		return true
	case *types.Array:
		return ogenPlain(u.Elem())
	case *types.Struct:
		for i := 0; i < u.NumFields(); i++ {
			if !ogenPlain(u.Field(i).Type()) {
				return false
			}
		}
		return true
	}
	return false
}

func (p *ogenPkg) print(e ast.Expr) string {
	var buf bytes.Buffer
	_ = printer.Fprint(&buf, token.NewFileSet(), e)
	return buf.String()
}

func (p *ogenPkg) typeString(t types.Type) string {
	return types.TypeString(t, func(other *types.Package) string {
		if other == p.pkg {
			return ""
		}
		p.used[other.Name()] = other.Path()
		return other.Name()
	})
}

// sampler emits `func name(k int) T` returning variant k of T.
func (p *ogenPkg) sampler(name string, t types.Type, n int, nonNil bool) (string, string) {
	if n <= 0 {
		n = 3
	}
	if n > 64 {
		return "", "length hint too large to sample"
	}
	ts := p.typeString(t)
	var b strings.Builder
	fmt.Fprintf(&b, "func %s(k int) %s {\n\tswitch k {\n", name, ts)
	var sweep []string
	if p.fuzz > 0 {
		sweep = p.sweepValues(t)
	}
	total := ogenVariants + p.randCases + len(sweep)
	for k := 0; k < total; k++ {
		var v, why string
		switch {
		case k < ogenVariants:
			v, why = p.value(t, k, 0, n, 0)
		case k < ogenVariants+p.randCases:
			v, why = p.randValue(t, n, 0, nonNil, k-ogenVariants)
		default:
			v = sweep[k-ogenVariants-p.randCases]
		}
		if why != "" {
			return "", why
		}
		if k < total-1 {
			fmt.Fprintf(&b, "\tcase %d:\n\t\treturn %s\n", k, v)
		} else {
			fmt.Fprintf(&b, "\t}\n\treturn %s\n}\n\n", v)
		}
	}
	return b.String(), ""
}

// randValue draws one value of t from the seeded PRNG. The draw covers the
// edge values (0, +/-1, the type's bounds) as well as the interior. r is the
// random variant index: integer draws use it to sweep -16..16 and 2^k+/-1.
func (p *ogenPkg) randValue(t types.Type, n, depth int, nonNil bool, r int) (string, string) {
	if depth > 4 {
		return "", "nested too deep to sample"
	}
	ts := p.typeString(t)
	switch u := t.Underlying().(type) {
	case *types.Basic:
		if u.Info()&types.IsFloat != 0 {
			return ogenRandFloat(p.rng, ts)
		}
		if u.Info()&types.IsInteger != 0 && r >= 0 && r%2 == 0 {
			return fmt.Sprintf("%s(%s)", ts, p.smallInt(u)), ""
		}
		lit, why := ogenRandBasic(p.rng, u)
		if why != "" {
			return "", why
		}
		return fmt.Sprintf("%s(%s)", ts, lit), ""
	case *types.Array:
		var es []string
		for j := 0; j < int(u.Len()); j++ {
			v, why := p.randValue(u.Elem(), n, depth+1, false, -1)
			if why != "" {
				return "", why
			}
			es = append(es, v)
		}
		return fmt.Sprintf("%s{%s}", ts, strings.Join(es, ", ")), ""
	case *types.Slice:
		ln := n
		if ln <= 0 {
			ln = p.rng.Intn(9)
		}
		var es []string
		for j := 0; j < ln; j++ {
			v, why := p.randValue(u.Elem(), 0, depth+1, false, -1)
			if why != "" {
				return "", why
			}
			es = append(es, v)
		}
		return fmt.Sprintf("%s{%s}", ts, strings.Join(es, ", ")), ""
	case *types.Struct:
		var fs []string
		for j := 0; j < u.NumFields(); j++ {
			f := u.Field(j)
			if !f.Exported() && f.Pkg() != p.pkg {
				return "", "unexported foreign field " + f.Name()
			}
			switch f.Type().Underlying().(type) {
			case *types.Pointer, *types.Map, *types.Interface, *types.Signature, *types.Chan:
				continue // left at its zero value
			}
			v, why := p.randValue(f.Type(), n, depth+1, false, -1)
			if why != "" {
				return "", why
			}
			fs = append(fs, f.Name()+": "+v)
		}
		return fmt.Sprintf("%s{%s}", ts, strings.Join(fs, ", ")), ""
	case *types.Pointer:
		if depth > 0 {
			return "nil", ""
		}
		if !nonNil && p.rng.Intn(3) == 0 {
			return "nil", ""
		}
		v, why := p.randValue(u.Elem(), n, depth+1, false, -1)
		if why != "" {
			return "", why
		}
		if _, ok := u.Elem().Underlying().(*types.Struct); ok {
			return "&" + v, ""
		}
		return fmt.Sprintf("func() %s { v := %s; return &v }()", ts, v), ""
	case *types.Interface:
		if u.Empty() {
			if p.samplerNopanic {
				switch p.rng.Intn(5) {
				case 0:
					return "nil", ""
				case 1:
					return "0", ""
				case 2:
					return `"a"`, ""
				case 3:
					p.ensureEvilHelper()
					return ogenPrefix + "Evil{}", ""
				default:
					p.ensurePanicHelper()
					return ogenPrefix + "Panic{}", ""
				}
			}
			switch p.rng.Intn(4) {
			case 0:
				return "nil", ""
			case 1:
				return "0", ""
			case 2:
				return `"a"`, ""
			default:
				p.ensureEvilHelper()
				return ogenPrefix + "Evil{}", ""
			}
		}
		if t.String() == "error" {
			if p.samplerNopanic {
				switch p.rng.Intn(3) {
				case 0:
					return "nil", ""
				case 1:
					p.ensureEvilHelper()
					return ogenPrefix + "Evil{}", ""
				default:
					p.ensurePanicHelper()
					return ogenPrefix + "Panic{}", ""
				}
			}
			if p.rng.Intn(2) == 0 {
				return "nil", ""
			}
			p.ensureEvilHelper()
			return ogenPrefix + "Evil{}", ""
		}
	}
	return "", "cannot sample " + ts
}

// ogenRandFloat returns a float expression with NaN, both infinities, -0 and
// finite draws in it. Gno's math has no NaN/Inf constructor, so the specials
// are IEEE divisions by zero.
func ogenRandFloat(rng *rand.Rand, ts string) (string, string) {
	switch rng.Intn(8) {
	case 0:
		return ts + "(0)", ""
	case 1:
		return ts + "(1)", ""
	case 2:
		return ts + "(-1)", ""
	case 3:
		return ts + "(func() float64 { z := 0.0; return z / z }())", ""
	case 4:
		return ts + "(func() float64 { z := 0.0; return 1 / z }())", ""
	case 5:
		return ts + "(func() float64 { z := 0.0; return -1 / z }())", ""
	case 6:
		return ts + "(func() float64 { z := 0.0; return -z }())", ""
	}
	v := float64(rng.Intn(2000001)-1000000) / 1000
	return fmt.Sprintf("%s(%v)", ts, v), ""
}

func ogenRandBasic(rng *rand.Rand, u *types.Basic) (string, string) {
	info := u.Info()
	switch {
	case info&types.IsBoolean != 0:
		return strconv.FormatBool(rng.Intn(2) == 1), ""
	case info&types.IsString != 0:
		const alphabet = "abcxyz0123_-"
		ln := rng.Intn(9)
		bs := make([]byte, ln)
		for i := range bs {
			bs[i] = alphabet[rng.Intn(len(alphabet))]
		}
		return strconv.Quote(string(bs)), ""
	case info&types.IsInteger != 0:
		bits := ogenBits(u.Kind())
		unsigned := info&types.IsUnsigned != 0
		full := uint64(math.MaxUint64)
		if bits < 64 {
			full = uint64(1)<<bits - 1
		}
		switch rng.Intn(10) {
		case 0:
			return "0", ""
		case 1:
			return "1", ""
		case 2:
			if !unsigned {
				return "-1", ""
			}
		case 3:
			return ogenIntLit(uint64(1)<<(bits-1), bits, unsigned), ""
		case 4:
			return ogenIntLit(full>>1, bits, unsigned), ""
		case 5, 6:
			// 2^k - 1 or 2^k + 1, k <= bits-1, wrapped to the type.
			k := uint(rng.Intn(bits))
			v := uint64(1) << k
			if rng.Intn(2) == 1 {
				v++
			} else {
				v--
			}
			return ogenIntLit(v, bits, unsigned), ""
		}
		return ogenIntLit(rng.Uint64(), bits, unsigned), ""
	}
	return "", "cannot sample " + u.Name()
}

// sweepValues is the deterministic A273 sweep for an integer type: the byte
// domain 0..255 first (a small value is false at any width), then -16..16
// (0..16 unsigned) and the edges (0, 1, min, max, max-1). The first nine
// entries are 0..8, which the pair sweep relies on.
func (p *ogenPkg) sweepValues(t types.Type) []string {
	u, ok := t.Underlying().(*types.Basic)
	if !ok || u.Info()&types.IsInteger == 0 {
		return nil
	}
	bits := ogenBits(u.Kind())
	unsigned := u.Info()&types.IsUnsigned != 0
	full := uint64(math.MaxUint64)
	if bits < 64 {
		full = uint64(1)<<bits - 1
	}
	var vals []uint64
	seen := map[uint64]bool{}
	add := func(v uint64) {
		v &= full
		if !seen[v] {
			seen[v] = true
			vals = append(vals, v)
		}
	}
	for v := uint64(0); v <= 255; v++ {
		add(v)
	}
	switch {
	case bits <= 8:
		for v := uint64(0); v <= full; v++ {
			add(v)
		}
	case unsigned:
		for v := uint64(0); v <= 16; v++ {
			add(v)
		}
		add(full)
		add(full - 1)
	default:
		for v := int64(-16); v <= 16; v++ {
			add(uint64(v))
		}
		add(uint64(1) << (bits - 1))
		add(full >> 1)
		add(full>>1 - 1)
	}
	ts := p.typeString(t)
	out := make([]string, len(vals))
	for i, v := range vals {
		out[i] = fmt.Sprintf("%s(%s)", ts, ogenIntLit(v, bits, unsigned))
	}
	return out
}

// smallInt is the small-edge draw: -16..16 (0..16 unsigned), shifting with the
// seed so two seeds still differ. It advances a per-file counter.
func (p *ogenPkg) smallInt(u *types.Basic) string {
	bits := ogenBits(u.Kind())
	if u.Info()&types.IsUnsigned != 0 {
		v := (p.edgeDraw + int(p.seed)) % 17
		p.edgeDraw++
		return ogenIntLit(uint64((v+17)%17), bits, true)
	}
	o := (p.edgeDraw + int(p.seed)) % 33
	p.edgeDraw++
	return ogenIntLit(uint64(int64((o+33)%33-16)), bits, false)
}

// ogenIntLit prints v masked to the type as a literal of that type.
func ogenIntLit(v uint64, bits int, unsigned bool) string {
	full := uint64(math.MaxUint64)
	if bits < 64 {
		full = uint64(1)<<bits - 1
	}
	v &= full
	if unsigned {
		return strconv.FormatUint(v, 10)
	}
	if bits < 64 && v >= uint64(1)<<(bits-1) {
		return strconv.FormatInt(int64(v)-int64(1)<<bits, 10)
	}
	return strconv.FormatInt(int64(v), 10)
}

// ogenReadsName says whether the contract text reads a field or method of name.
func ogenReadsName(text, name string) bool {
	re := regexp.MustCompile(`\b` + regexp.QuoteMeta(name) + `\.`)
	return re.MatchString(text)
}

// value is variant k (zeros, ones, max, mixed) of t at element position i.
func (p *ogenPkg) value(t types.Type, k, i, n, depth int) (string, string) {
	if depth > 4 {
		return "", "nested too deep to sample"
	}
	ts := p.typeString(t)
	switch u := t.Underlying().(type) {
	case *types.Basic:
		lit, why := ogenBasic(u, k, i)
		if why != "" {
			return "", why
		}
		return fmt.Sprintf("%s(%s)", ts, lit), ""
	case *types.Array:
		var es []string
		for j := 0; j < int(u.Len()); j++ {
			v, why := p.value(u.Elem(), k, i+j, n, depth+1)
			if why != "" {
				return "", why
			}
			es = append(es, v)
		}
		return fmt.Sprintf("%s{%s}", ts, strings.Join(es, ", ")), ""
	case *types.Slice:
		var es []string
		for j := 0; j < n; j++ {
			v, why := p.value(u.Elem(), k, i+j, 3, depth+1)
			if why != "" {
				return "", why
			}
			es = append(es, v)
		}
		return fmt.Sprintf("%s{%s}", ts, strings.Join(es, ", ")), ""
	case *types.Struct:
		var fs []string
		for j := 0; j < u.NumFields(); j++ {
			f := u.Field(j)
			if !f.Exported() && f.Pkg() != p.pkg {
				return "", "unexported foreign field " + f.Name()
			}
			switch f.Type().Underlying().(type) {
			case *types.Pointer, *types.Map, *types.Interface, *types.Signature, *types.Chan:
				continue // left at its zero value
			}
			v, why := p.value(f.Type(), k, i+j, n, depth+1)
			if why != "" {
				return "", why
			}
			fs = append(fs, f.Name()+": "+v)
		}
		return fmt.Sprintf("%s{%s}", ts, strings.Join(fs, ", ")), ""
	case *types.Pointer:
		if depth > 0 {
			return "nil", ""
		}
		if _, ok := u.Elem().Underlying().(*types.Struct); ok {
			v, why := p.value(u.Elem(), k, i, n, depth+1)
			return "&" + v, why
		}
		v, why := p.value(u.Elem(), k, i, n, depth+1)
		if why != "" {
			return "", why
		}
		return fmt.Sprintf("func() %s { v := %s; return &v }()", ts, v), ""
	case *types.Interface:
		if u.Empty() {
			if p.samplerNopanic {
				switch k {
				case 0:
					return "nil", ""
				case 1:
					return `"a"`, ""
				case 2:
					p.ensureEvilHelper()
					return ogenPrefix + "Evil{}", ""
				default:
					p.ensurePanicHelper()
					return ogenPrefix + "Panic{}", ""
				}
			}
			switch k {
			case 0:
				return "nil", ""
			case 1:
				return "0", ""
			case 2:
				return `"a"`, ""
			default:
				p.ensureEvilHelper()
				return ogenPrefix + "Evil{}", ""
			}
		}
		if t.String() == "error" {
			switch k {
			case 0:
				return "nil", ""
			case 3:
				if p.samplerNopanic {
					p.ensurePanicHelper()
					return ogenPrefix + "Panic{}", ""
				}
				p.ensureEvilHelper()
				return ogenPrefix + "Evil{}", ""
			default:
				p.ensureEvilHelper()
				return ogenPrefix + "Evil{}", ""
			}
		}
	}
	return "", "cannot sample " + ts
}

type ogenHook struct {
	name  string
	guard string // optional expressible requires condition
}

type ogenCtor struct {
	name  string
	guard string
	ret   types.Type
}

// zeroArgHooks finds exported zero-arg package functions whose non-permission
// requires (if any) are expressible in Gno. Used to build adversarial callback
// values and stateful fuzz sequences without violating uncheckable preconditions.
func (p *ogenPkg) zeroArgHooks(exclude string) (mutators []ogenHook, closures []ogenHook, ctors []ogenCtor) {
	for _, d := range p.file.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok || fd.Recv != nil || !fd.Name.IsExported() || fd.Name.Name == "init" || fd.Name.Name == exclude {
			continue
		}
		obj, _ := p.pkg.Scope().Lookup(fd.Name.Name).(*types.Func)
		if obj == nil {
			continue
		}
		sig, ok := obj.Type().(*types.Signature)
		if !ok || sig.TypeParams().Len() > 0 || sig.Params().Len() != 0 {
			continue
		}
		guard, safe := p.zeroArgRequiresGuard(fd)
		if !safe {
			continue
		}
		switch sig.Results().Len() {
		case 0:
			mutators = append(mutators, ogenHook{name: fd.Name.Name, guard: guard})
		case 1:
			rt := sig.Results().At(0).Type()
			if csig, ok := rt.Underlying().(*types.Signature); ok && csig.Params().Len() == 0 && csig.Results().Len() == 0 {
				closures = append(closures, ogenHook{name: fd.Name.Name, guard: guard})
			} else if _, ok := rt.Underlying().(*types.Pointer); ok {
				ctors = append(ctors, ogenCtor{name: fd.Name.Name, guard: guard, ret: rt})
			}
		}
	}
	return mutators, closures, ctors
}

// zeroArgRequiresGuard returns the expressible boolean guard for a zero-arg
// function's requires clauses (ignoring permission-only acc/owns/reads), or
// safe=false if any requires clause cannot be checked in Gno.
func (p *ogenPkg) zeroArgRequiresGuard(fd *ast.FuncDecl) (string, bool) {
	var reqs []string
	emptyLocals := map[string]bool{}
	for _, c := range p.contractOf(fd) {
		if c == "nopanic" {
			continue
		}
		kw, rest, _ := strings.Cut(c, " ")
		rest = strings.TrimSpace(rest)
		if kw != "requires" && kw != "preserves" {
			continue
		}
		if strings.Contains(rest, " is ") {
			return "", false
		}
		for _, conj := range ogenConjuncts(rest) {
			e, err := parser.ParseExpr(implications(conj))
			if err != nil {
				return "", false
			}
			if ogenIsAcc(e) {
				continue
			}
			var pre []string
			r, why := p.rewriteOld(e, fd, &pre, 0)
			if why != "" || len(pre) > 0 {
				return "", false
			}
			if p.expressible(r, emptyLocals, false) != "" {
				return "", false
			}
			reqs = append(reqs, p.print(r))
		}
	}
	return strings.Join(reqs, " && "), true
}

func (p *ogenPkg) ensureEvilHelper() {
	if p.evilEmitted {
		return
	}
	p.evilEmitted = true
	muts, closures, _ := p.zeroArgHooks("")
	var b strings.Builder
	fmt.Fprintf(&b, "type %sEvil struct{}\n", ogenPrefix)
	if len(muts) == 0 && len(closures) == 0 {
		fmt.Fprintf(&b, "func (%sEvil) String() string { return \"evil\" }\n", ogenPrefix)
		fmt.Fprintf(&b, "func (e %sEvil) Error() string { return e.String() }\n\n", ogenPrefix)
		p.helperSrc = append(p.helperSrc, b.String())
		return
	}
	fmt.Fprintf(&b, "var %sHookBusy bool\n", ogenPrefix)
	fmt.Fprintf(&b, "func (%sEvil) String() string {\n", ogenPrefix)
	fmt.Fprintf(&b, "\tif %sHookBusy {\n\t\treturn \"evil\"\n\t}\n", ogenPrefix)
	fmt.Fprintf(&b, "\t%sHookBusy = true\n\tdefer func() { %sHookBusy = false }()\n", ogenPrefix, ogenPrefix)
	for _, m := range muts {
		if m.guard != "" {
			fmt.Fprintf(&b, "\tfunc() { defer func() { _ = recover() }(); if %s { %s() } }()\n", m.guard, m.name)
		} else {
			fmt.Fprintf(&b, "\tfunc() { defer func() { _ = recover() }(); %s() }()\n", m.name)
		}
	}
	for _, ch := range closures {
		if ch.guard != "" {
			fmt.Fprintf(&b, "\tfunc() { defer func() { _ = recover() }(); if %s { if fn := %s(); fn != nil { fn() } } }()\n", ch.guard, ch.name)
		} else {
			fmt.Fprintf(&b, "\tfunc() { defer func() { _ = recover() }(); if fn := %s(); fn != nil { fn() } }()\n", ch.name)
		}
	}
	b.WriteString("\treturn \"evil\"\n}\n")
	fmt.Fprintf(&b, "func (e %sEvil) Error() string { return e.String() }\n\n", ogenPrefix)
	p.helperSrc = append(p.helperSrc, b.String())
}

func (p *ogenPkg) ensurePanicHelper() {
	if p.panicEmitted {
		return
	}
	p.panicEmitted = true
	var b strings.Builder
	fmt.Fprintf(&b, "type %sPanic struct{}\n", ogenPrefix)
	fmt.Fprintf(&b, "func (%sPanic) String() string { panic(\"%sPanic\") }\n", ogenPrefix, ogenPrefix)
	fmt.Fprintf(&b, "func (%sPanic) Error() string { panic(\"%sPanic\") }\n\n", ogenPrefix, ogenPrefix)
	p.helperSrc = append(p.helperSrc, b.String())
}

// emitStatefulChecks exercises multi-call package sequences (exported
// constructors, returned closures, and zero-arg mutators whose preconditions
// hold and which return without panicking) before re-checking fd's contract.
func (p *ogenPkg) emitStatefulChecks(b *strings.Builder, fd *ast.FuncDecl, params []ogenParam, requires []string, emitBody func(*strings.Builder, string, string)) {
	muts, closures, ctors := p.zeroArgHooks(fd.Name.Name)
	if len(params) == 0 {
		for _, ch := range closures {
			b.WriteString("\tfunc() {\n\t\tok := false\n\t\tfunc() {\n\t\t\tdefer func() { _ = recover() }()\n")
			if ch.guard != "" {
				fmt.Fprintf(b, "\t\t\tif !(%s) { return }\n", ch.guard)
			}
			fmt.Fprintf(b, "\t\t\tif fn := %s(); fn != nil {\n\t\t\t\tfn()\n\t\t\t}\n\t\t\tok = true\n\t\t}()\n", ch.name)
			b.WriteString("\t\tif !ok {\n\t\t\treturn\n\t\t}\n")
			if len(requires) > 0 {
				fmt.Fprintf(b, "\t\tif !(%s) {\n\t\t\treturn\n\t\t}\n", strings.Join(requires, " && "))
			}
			b.WriteString("\t\tchecked++\n")
			emitBody(b, "\t\t", strconv.Quote("stateful:"+ch.name))
			b.WriteString("\t}()\n")
		}
		for _, m := range muts {
			b.WriteString("\tfunc() {\n\t\tok := false\n\t\tfunc() {\n\t\t\tdefer func() { _ = recover() }()\n")
			if m.guard != "" {
				fmt.Fprintf(b, "\t\t\tif !(%s) { return }\n", m.guard)
			}
			fmt.Fprintf(b, "\t\t\t%s()\n\t\t\tok = true\n\t\t}()\n", m.name)
			b.WriteString("\t\tif !ok {\n\t\t\treturn\n\t\t}\n")
			if len(requires) > 0 {
				fmt.Fprintf(b, "\t\tif !(%s) {\n\t\t\treturn\n\t\t}\n", strings.Join(requires, " && "))
			}
			b.WriteString("\t\tchecked++\n")
			emitBody(b, "\t\t", strconv.Quote("stateful:"+m.name))
			b.WriteString("\t}()\n")
		}
		return
	}
	if len(params) == 1 && (len(muts) > 0 || len(closures) > 0) {
		q := params[0]
		ts := p.typeString(q.typ)
		for _, ct := range ctors {
			if !types.Identical(ct.ret, q.typ) {
				continue
			}
			for _, m := range muts {
				fmt.Fprintf(b, "\tfunc() {\n\t\tvar %s %s\n\t\tok := false\n\t\tfunc() {\n\t\t\tdefer func() { _ = recover() }()\n", q.name, ts)
				if ct.guard != "" {
					fmt.Fprintf(b, "\t\t\tif !(%s) { return }\n", ct.guard)
				}
				fmt.Fprintf(b, "\t\t\t%s = %s()\n", q.name, ct.name)
				if m.guard != "" {
					fmt.Fprintf(b, "\t\t\tif !(%s) { return }\n", m.guard)
				}
				fmt.Fprintf(b, "\t\t\t%s()\n\t\t\tok = true\n\t\t}()\n", m.name)
				fmt.Fprintf(b, "\t\tif !ok || %s == nil {\n\t\t\treturn\n\t\t}\n", q.name)
				if len(requires) > 0 {
					fmt.Fprintf(b, "\t\tif !(%s) {\n\t\t\treturn\n\t\t}\n", strings.Join(requires, " && "))
				}
				b.WriteString("\t\tchecked++\n")
				emitBody(b, "\t\t", strconv.Quote("stateful:"+ct.name+"+"+m.name))
				b.WriteString("\t}()\n")
			}
			for _, ch := range closures {
				fmt.Fprintf(b, "\tfunc() {\n\t\tvar %s %s\n\t\tok := false\n\t\tfunc() {\n\t\t\tdefer func() { _ = recover() }()\n", q.name, ts)
				if ct.guard != "" {
					fmt.Fprintf(b, "\t\t\tif !(%s) { return }\n", ct.guard)
				}
				fmt.Fprintf(b, "\t\t\t%s = %s()\n", q.name, ct.name)
				if ch.guard != "" {
					fmt.Fprintf(b, "\t\t\tif !(%s) { return }\n", ch.guard)
				}
				fmt.Fprintf(b, "\t\t\tif fn := %s(); fn != nil {\n\t\t\t\tfn()\n\t\t\t}\n\t\t\tok = true\n\t\t}()\n", ch.name)
				fmt.Fprintf(b, "\t\tif !ok || %s == nil {\n\t\t\treturn\n\t\t}\n", q.name)
				if len(requires) > 0 {
					fmt.Fprintf(b, "\t\tif !(%s) {\n\t\t\treturn\n\t\t}\n", strings.Join(requires, " && "))
				}
				b.WriteString("\t\tchecked++\n")
				emitBody(b, "\t\t", strconv.Quote("stateful:"+ct.name+"+"+ch.name))
				b.WriteString("\t}()\n")
			}
		}
	}
}

func ogenBasic(u *types.Basic, k, i int) (string, string) {
	info := u.Info()
	switch {
	case info&types.IsBoolean != 0:
		return strconv.FormatBool(k%2 == 1 || (k == 3 && i%2 == 0)), ""
	case info&types.IsString != 0:
		return strconv.Quote([]string{"", "a", "\xff\xff", "gno-" + strconv.Itoa(i)}[k]), ""
	case info&types.IsFloat != 0:
		return []string{"0", "1", "1e300", strconv.Itoa(i*7-3) + ".5"}[k], ""
	case info&types.IsInteger != 0:
		bits := ogenBits(u.Kind())
		unsigned := info&types.IsUnsigned != 0
		switch k {
		case 0:
			return "0", ""
		case 1:
			return "1", ""
		case 2:
			if unsigned {
				return strconv.FormatUint(uint64(math.MaxUint64)>>(64-bits), 10), ""
			}
			return strconv.FormatInt(int64(math.MaxInt64)>>(64-bits), 10), ""
		}
		mix := uint64(i+1)*0x9E3779B97F4A7C15 ^ 0x0123456789ABCDEF
		if unsigned {
			return strconv.FormatUint(mix>>(64-bits), 10), ""
		}
		v := int64(mix >> (65 - bits))
		if i%2 == 1 {
			v = -v
		}
		return strconv.FormatInt(v, 10), ""
	}
	return "", "cannot sample " + u.Name()
}

func ogenBits(k types.BasicKind) int {
	switch k {
	case types.Int8, types.Uint8:
		return 8
	case types.Int16, types.Uint16:
		return 16
	case types.Int32, types.Uint32:
		return 32
	}
	return 64
}
