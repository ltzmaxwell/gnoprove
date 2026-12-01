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

type ogenPkg struct {
	fset    *token.FileSet
	file    *ast.File
	pkg     *types.Package
	lines   []string
	imports map[string]string // local name -> path, of the input file
	used    map[string]string // imports the generated file needs

	pure       map[string]bool   // "F", "T.M", "pkg.F" -> declared pure
	methodPure map[string]string // method name -> pure, impure or shipped
	samplers   map[string]string // type and length hint -> helper name
	helperSrc  []string
	badConst   map[*types.Const]bool // built from a rounded value
}

type ogenResult struct {
	src       string
	expressed int
	skipped   []string // "<func>: <reason>"
	premises  []string // translator premises the file restates, verbatim
}

// runOracleGen is the -oracle entry point.
func runOracleGen(input, out string) int {
	src, err := os.ReadFile(input)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	res, err := oracleGenerate(input, src)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	fmt.Println(ogenSummary(res))
	if res.expressed == 0 && len(res.premises) == 0 {
		return 0
	}
	if out == "" {
		out = strings.TrimSuffix(input, ".gno") + "_oracle_test.gno"
	}
	if err := os.WriteFile(out, []byte(res.src), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	fmt.Println("wrote", out)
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
		pure: map[string]bool{}, methodPure: map[string]string{}}
	for _, f := range gofs {
		if filepath.Base(gofset.Position(f.Pos()).Filename) == filepath.Base(path) {
			p.file = f
		}
	}
	if p.file == nil || checked == nil {
		return nil, fmt.Errorf("%s: not found in its package", path)
	}
	p.collectPure(gofs, mpkg.Files)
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

// oracleGenerate type-checks the package of path the way the translator
// does and emits the test file's text.
func oracleGenerate(path string, src []byte) (*ogenResult, error) {
	p, err := ogenLoad(path, src)
	if err != nil {
		return nil, err
	}
	name := p.pkg.Name()

	res := &ogenResult{}
	var tests []string
	for _, d := range p.file.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok || !fd.Name.IsExported() {
			continue
		}
		clauses := p.contractOf(fd)
		if len(clauses) == 0 {
			continue
		}
		label := ogenLabel(fd)
		// A skipped contract must not leave its imports or samplers behind.
		used, samplers, nh := maps.Clone(p.used), maps.Clone(p.samplers), len(p.helperSrc)
		test, why := p.testFor(fd, label, clauses)
		if why != "" {
			p.used, p.samplers, p.helperSrc = used, samplers, p.helperSrc[:nh]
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
	fmt.Fprintf(&b, "// Code generated by gnoprove -oracle from %s. DO NOT EDIT.\n\n", filepath.Base(path))
	fmt.Fprintf(&b, "package %s\n\nimport (\n", name)
	p.used["testing"] = "testing"
	locals := make([]string, 0, len(p.used))
	for l := range p.used {
		locals = append(locals, l)
	}
	sort.Strings(locals)
	for _, l := range locals {
		if ip := p.used[l]; l == ip[strings.LastIndex(ip, "/")+1:] {
			fmt.Fprintf(&b, "\t%q\n", ip)
		} else {
			fmt.Fprintf(&b, "\t%s %q\n", l, ip)
		}
	}
	b.WriteString(")\n")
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

// contractOf is the `// @` block above fd, continuation lines joined.
func (p *ogenPkg) contractOf(fd *ast.FuncDecl) []string {
	var out []string
	for _, c := range ogenBlock(p.lines, p.fset.Position(fd.Pos()).Line) {
		if strings.HasPrefix(c, "requires ") || strings.HasPrefix(c, "ensures ") || strings.HasPrefix(c, "preserves ") {
			out = append(out, c)
		}
	}
	return out
}

// ogenBlock is the `// @` block above line (1-based) of lines.
func ogenBlock(lines []string, line int) []string {
	var raw []string
	for i := line - 2; i >= 0 && i < len(lines); i-- {
		rest, ok := strings.CutPrefix(strings.TrimSpace(lines[i]), "// @")
		if !ok {
			break
		}
		raw = append([]string{strings.TrimSpace(rest)}, raw...)
	}
	var block []string
	for _, c := range raw {
		if len(block) > 0 && !opensClause(c) {
			block[len(block)-1] += " " + c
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
	for _, c := range clauses {
		kw, rest, _ := strings.Cut(c, " ")
		rest = strings.TrimSpace(rest)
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
				continue // a permission: every sample owns its values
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
	if len(ensures) == 0 {
		why := "no ensures clause to check"
		if len(partial) > 0 {
			why = strings.Join(partial, "; ")
		}
		return "", why
	}

	// Samples, one helper per parameter type, shared across tests.
	var b strings.Builder
	testName := "TestGnoproveOracle_" + strings.ReplaceAll(label, ".", "_")
	var helpers []string
	for _, q := range params {
		key := fmt.Sprintf("%s/%d", p.typeString(q.typ), lenHint[q.name])
		h, ok := p.samplers[key]
		if !ok {
			h = fmt.Sprintf("%sSample%d", ogenPrefix, len(p.samplers))
			body, why := p.sampler(h, q.typ, lenHint[q.name])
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
	fmt.Fprintf(&b, "\tfor _, ks := range [][]int{%s} {\n", ogenTuples(len(params)))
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
	if len(requires) > 0 {
		fmt.Fprintf(&b, "\t\tif !(%s) {\n\t\t\tcontinue\n\t\t}\n", strings.Join(requires, " && "))
	}
	b.WriteString("\t\tchecked++\n")
	for _, o := range olds {
		fmt.Fprintf(&b, "\t\t%s\n", o)
	}
	callee := fd.Name.Name
	if fd.Recv != nil {
		callee = params[0].name + "." + callee
	}
	call := fmt.Sprintf("%s(%s)", callee, strings.Join(args, ", "))
	if n := sig.Results().Len(); n > 0 {
		var rs []string
		for i := 0; i < n; i++ {
			rs = append(rs, fmt.Sprintf("res%d", i))
		}
		fmt.Fprintf(&b, "\t\t%s := %s\n", strings.Join(rs, ", "), call)
		for i, r := range rs {
			fmt.Fprintf(&b, "\t\t_ = %s\n", r)
			if n := resNames[i]; n != "" && n != "_" && n != r {
				fmt.Fprintf(&b, "\t\t%s := %s\n\t\t_ = %s\n", n, r, n)
			}
		}
		if n == 1 && resNames[0] != "result" {
			b.WriteString("\t\tresult := res0\n\t\t_ = result\n")
		}
	} else {
		fmt.Fprintf(&b, "\t\t%s\n", call)
	}
	for i := 0; i < len(ensures); i += 2 {
		fmt.Fprintf(&b, "\t\tif !(%s) {\n\t\t\tt.Errorf(\"%%s: ensures %%s does not hold on sample %%v\", %q, %s, ks)\n\t\t}\n",
			ensures[i+1], label, ensures[i])
	}
	b.WriteString("\t}\n\tif checked == 0 {\n")
	fmt.Fprintf(&b, "\t\tt.Fatalf(\"%%s: no sample satisfies the requires\", %q)\n\t}\n}\n", label)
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
	return ok && (id.Name == "acc" || id.Name == "accAll")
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
	n, err := strconv.Atoi(lit.Value)
	if err != nil {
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
				case "acc", "accAll", "implies", "perm", "unfolding":
					why = id.Name + " has no Gno form"
				}
			}
			if why == "" && !p.calleePure(x) {
				why = ogenImpure + " " + p.print(x.Fun)
			}
		case *ast.CompositeLit, *ast.FuncLit:
			why = "a literal the oracle does not restate"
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
func (p *ogenPkg) sampler(name string, t types.Type, n int) (string, string) {
	if n <= 0 {
		n = 3
	}
	ts := p.typeString(t)
	var b strings.Builder
	fmt.Fprintf(&b, "func %s(k int) %s {\n\tswitch k {\n", name, ts)
	for k := 0; k < ogenVariants; k++ {
		v, why := p.value(t, k, 0, n, 0)
		if why != "" {
			return "", why
		}
		if k < ogenVariants-1 {
			fmt.Fprintf(&b, "\tcase %d:\n\t\treturn %s\n", k, v)
		} else {
			fmt.Fprintf(&b, "\t}\n\treturn %s\n}\n\n", v)
		}
	}
	return b.String(), ""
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
	}
	return "", "cannot sample " + ts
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
