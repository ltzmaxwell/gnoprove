package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"go/types"
	"maps"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
)

// sidecarSpecFlag is the comma-separated list of out-of-band specification
// files passed via -spec. Each file uses standard Gno/Go syntax containing
// package-level `// @ invariant ...` clauses and/or `// @ ...` contract blocks
// directly above `func Name(...)` or `func (r *T) Name(...)` stubs. Specs are
// attached in memory by declaration name so the target .gno source files need
// zero edits and all diagnostics preserve original line numbers.
var sidecarSpecFlag string

// addSpecFiles is one -spec on the command line; given twice, both count.
func addSpecFiles(files string) error {
	if sidecarSpecFlag != "" {
		files = sidecarSpecFlag + "," + files
	}
	sidecarSpecFlag = files
	return nil
}

// sidecarNopanicAttr holds, on a function a rules file calls nopanic, the
// nopanicLines of the source alone.
const sidecarNopanicAttr = "gnoprove.sidecarNopanic"

// nopanicLines is how many `nopanic` lines a function has, and what they say.
type nopanicLines struct {
	n    int
	info nopanicIfInfo
}

// sidecarInvariants returns all package-level invariants declared across
// every comma-separated -spec file, using the same parser and `//@`
// normalization as attachSidecarSpecs so genesis checking can never drift.
func sidecarInvariants() []string {
	if strings.TrimSpace(sidecarSpecFlag) == "" {
		return nil
	}
	var out []string
	for _, rawPath := range strings.Split(sidecarSpecFlag, ",") {
		path := strings.TrimSpace(rawPath)
		if path == "" {
			continue
		}
		ps, err := parseSidecarFile(path)
		if err != nil {
			continue
		}
		out = append(out, ps.invariants...)
	}
	return out
}

// sidecarTexts is the -spec files as they are written.
func sidecarTexts() (out []string) {
	for _, path := range strings.Split(sidecarSpecFlag, ",") {
		if b, err := os.ReadFile(strings.TrimSpace(path)); err == nil {
			out = append(out, string(b))
		}
	}
	return out
}

// unreadSidecars is the X.spec.gno beside each X.gno of a run without -spec.
func unreadSidecars(paths []string) (out []string) {
	if strings.TrimSpace(sidecarSpecFlag) != "" {
		return nil
	}
	for _, path := range paths {
		spec := strings.TrimSuffix(path, ".gno") + ".spec.gno"
		if _, err := os.Stat(spec); err == nil && !slices.Contains(paths, spec) {
			out = append(out, spec)
		}
	}
	return out
}

type sidecarSig struct {
	recv   string   // receiver name in sidecar stub, or "" if unnamed / not a method
	params []string // positional parameter names in sidecar stub ("" for unnamed)
	fd     *ast.FuncDecl
}

type parsedSidecar struct {
	uses        []string
	ghostBlocks []ghostBlock
	invariants  []string
	rules       []entryRule
	typeInvs    []struct{ typ, name, body string }
	funcs       map[string][]string   // declName -> joined // @ clauses
	funcSigs    map[string]sidecarSig // declName -> receiver/parameter names declared in sidecar stub
	loops       map[string][][]string // declName -> per-loop // @ clauses in AST order
	slotFields  map[string][]string   // TypeName_fieldName -> // @ slot C clauses
	slotVars    map[string][]string   // varName -> // @ slot C clauses
	file        *ast.File
	repeated    []string // functions written more than once
}

func parseSidecarFile(path string) (*parsedSidecar, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("-spec %s: %w", path, err)
	}
	asWritten := raw
	raw = normalizeSpecCommentPrefix(raw)
	lines := strings.Split(string(raw), "\n")

	fset := token.NewFileSet()
	af, err := parser.ParseFile(fset, path, raw, parser.ParseComments)
	if err != nil {
		return nil, fmt.Errorf("-spec %s: parse error: %w", path, err)
	}

	ps := &parsedSidecar{
		funcs:      map[string][]string{},
		funcSigs:   map[string]sidecarSig{},
		loops:      map[string][][]string{},
		slotFields: map[string][]string{},
		slotVars:   map[string][]string{},
		file:       af,
	}

	// 0. Collect /*@ ... @*/ ghost blocks from the sidecar file using the
	//    exact same lexer/scanner as inline .gno files.
	tmp := &translator{lines: lines, used: map[int]bool{}}
	ps.ghostBlocks = tmp.ghostBlocks()
	if len(tmp.errs) > 0 {
		return nil, fmt.Errorf("-spec %s: %s", path, strings.Join(tmp.errs, "; "))
	}

	// 1. Collect // @ use "..." directives and margin-level package/type invariants.
	claimed := map[int]bool{}
	st := &lexState{}
	for i, line := range lines {
		if !st.inBlock && !st.inRaw {
			text := strings.TrimSpace(line)
			if rest, ok := strings.CutPrefix(text, "// @"); ok {
				trimmed := strings.TrimSpace(rest)
				if mod, ok := parseUse(trimmed); ok {
					ps.uses = append(ps.uses, mod)
					claimed[i] = true
				} else if !strings.HasPrefix(line, " ") && !strings.HasPrefix(line, "\t") {
					if r, ok := parseEntryRule(trimmed, len(ps.rules)); ok {
						ps.rules = append(ps.rules, r)
						claimed[i] = true
					} else if clause, ok := strings.CutPrefix(trimmed, "invariant "); ok {
						clause = strings.TrimSpace(clause)
						if m := typeInvRe.FindStringSubmatch(clause); m != nil {
							ps.typeInvs = append(ps.typeInvs, struct{ typ, name, body string }{m[1], m[2], m[3]})
						} else {
							ps.invariants = append(ps.invariants, clause)
						}
						claimed[i] = true
					}
				}
			}
		}
		advanceLex(st, line, 0)
	}

	// 2. Collect // @ blocks directly above each func declaration, plus any
	//    per-loop // @ blocks above `for {}` placeholders inside the stub body,
	//    and any `// @ slot C` annotations above struct fields or package vars.
	for _, d := range af.Decls {
		if gd, ok := d.(*ast.GenDecl); ok {
			switch gd.Tok {
			case token.TYPE:
				for _, spec := range gd.Specs {
					ts, ok := spec.(*ast.TypeSpec)
					if !ok || ts.Name == nil {
						continue
					}
					st, ok := ts.Type.(*ast.StructType)
					if !ok || st.Fields == nil {
						continue
					}
					for _, f := range st.Fields.List {
						lno := fset.Position(f.Pos()).Line
						var slots []string
						clauses, idxs := collectRawSpecAbove(lines, lno, false)
						for ci, cl := range clauses {
							if strings.HasPrefix(cl, "slot ") {
								slots = append(slots, cl)
								for _, ln := range idxs[ci] {
									claimed[ln] = true
								}
							}
						}
						if len(slots) == 0 {
							continue
						}
						for _, nm := range f.Names {
							k := dblUnderscore(ts.Name.Name) + "_" + nm.Name
							ps.slotFields[k] = append(ps.slotFields[k], slots...)
						}
					}
				}
			case token.VAR:
				for _, spec := range gd.Specs {
					vs, ok := spec.(*ast.ValueSpec)
					if !ok {
						continue
					}
					lno := fset.Position(vs.Pos()).Line
					var slots []string
					clauses, idxs := collectRawSpecAbove(lines, lno, false)
					for ci, cl := range clauses {
						if strings.HasPrefix(cl, "slot ") {
							slots = append(slots, cl)
							for _, ln := range idxs[ci] {
								claimed[ln] = true
							}
						}
					}
					if len(slots) == 0 {
						continue
					}
					for _, nm := range vs.Names {
						ps.slotVars[nm.Name] = append(ps.slotVars[nm.Name], slots...)
					}
				}
			}
			continue
		}
		fd, ok := d.(*ast.FuncDecl)
		if !ok {
			continue
		}
		key := astFuncDeclKey(fd)
		if key == "" {
			continue
		}
		line := fset.Position(fd.Pos()).Line
		clauses, idxs := collectRawSpecAbove(lines, line, true)
		if len(clauses) > 0 {
			if _, dup := ps.funcSigs[key]; dup {
				ps.repeated = append(ps.repeated, key)
			}
			ps.funcs[key] = append(ps.funcs[key], clauses...)
			ps.funcSigs[key] = extractSidecarSig(fd)
			for _, g := range idxs {
				for _, ln := range g {
					claimed[ln] = true
				}
			}
		}
		if fd.Body != nil {
			var loopSpecs [][]string
			ast.Inspect(fd.Body, func(n ast.Node) bool {
				if _, isLit := n.(*ast.FuncLit); isLit {
					return false
				}
				switch n.(type) {
				case *ast.ForStmt, *ast.RangeStmt:
					lno := fset.Position(n.Pos()).Line
					lclauses, lidxs := collectRawSpecAbove(lines, lno, false)
					loopSpecs = append(loopSpecs, lclauses)
					for ci, g := range lidxs {
						if _, np := cutSpecKW(lclauses[ci], "nopanic"); np {
							continue // read above a function only
						}
						for _, ln := range g {
							claimed[ln] = true
						}
					}
				default:
					unlisted(n, kLoops) // only loops have rules above them
				}
				return true
			})
			if len(loopSpecs) > 0 {
				ps.loops[key] = append(ps.loops[key], loopSpecs...)
			}
		}
	}

	// 3. Reject any // @ clause in the sidecar that attached to no declaration
	//    (e.g. separated from its func by a doc comment, trailing at EOF, or
	//    placed above an unsupported declaration).
	st = &lexState{}
	for i, line := range lines {
		text := strings.TrimSpace(line)
		if !st.inBlock && !st.inRaw && strings.HasPrefix(text, "// @") {
			if msg := unreadClause(specClauseText(text)); msg != "" {
				return nil, fmt.Errorf("-spec %s:%d: %s", path, i+1, msg)
			}
			if msg := unknownFirst(lines, i); msg != "" {
				return nil, fmt.Errorf("-spec %s:%d: %s", path, i+1, msg)
			}
		}
		if !st.inBlock && !st.inRaw && !claimed[i] {
			if rest, ok := strings.CutPrefix(text, "// @"); ok {
				return nil, fmt.Errorf("-spec %s:%d: unattached // @ clause %q (must sit directly above a func, loop, field, or var)", path, i+1, strings.TrimSpace(rest))
			}
		}
		advanceLex(st, line, 0)
	}
	// What a source file refuses as unread, a sidecar does too (FP-203).
	if out := unreadRules(asWritten); len(out) > 0 {
		return nil, fmt.Errorf("-spec %s:%s", path, out[0])
	}

	return ps, nil
}

// astFuncDeclKey returns the canonical gnoprove declaration key matching
// translator.declName: "FuncName" for functions and "RecvType_MethodName"
// for methods (stripping pointer `*` on the receiver type).
func astFuncDeclKey(fd *ast.FuncDecl) string {
	if fd == nil || fd.Name == nil {
		return ""
	}
	name := fd.Name.Name
	if fd.Recv == nil || len(fd.Recv.List) == 0 {
		return ident(name)
	}
	expr := fd.Recv.List[0].Type
	if star, ok := expr.(*ast.StarExpr); ok {
		expr = star.X
	}
	if id, ok := expr.(*ast.Ident); ok {
		return ownMethod(id.Name, name)
	}
	return ident(name)
}

// collectRawSpecAbove collects the contiguous `// @` lines above 1-based line,
// joining continuation lines identically to translator.annotationsAbove, and
// returns both the joined clauses and the 0-based line indices belonging to
// each clause. Which lines belong is annotationLines' rule, the translator's
// own, so a clause is never exported that was not read. When skipMarginInv is
// true, margin-level `// @ invariant` and `// @ rule` lines are skipped.
func collectRawSpecAbove(lines []string, line int, skipMarginInv bool) ([]string, [][]int) {
	if line < 2 || line-2 >= len(lines) {
		return nil, nil
	}
	type rawLine struct {
		text string
		idx  int
	}
	var raw []rawLine
	for _, i := range annotationLines(lines, line) {
		clause := specClauseText(lines[i])
		if _, ok := parseUse(clause); ok {
			for len(raw) > 0 && !opensClause(raw[0].text) {
				raw = raw[1:]
			}
			continue
		}
		if skipMarginInv && (strings.HasPrefix(clause, "invariant ") || strings.HasPrefix(clause, "rule ")) &&
			!strings.HasPrefix(lines[i], " ") && !strings.HasPrefix(lines[i], "\t") {
			for len(raw) > 0 && !opensClause(raw[0].text) {
				raw = raw[1:]
			}
			continue
		}
		raw = append([]rawLine{{text: clause, idx: i}}, raw...)
	}
	var out []string
	var idxs [][]int
	for _, r := range raw {
		if len(out) > 0 && !opensClause(r.text) {
			out[len(out)-1] = joinClause(out[len(out)-1], r.text)
			idxs[len(idxs)-1] = append(idxs[len(idxs)-1], r.idx)
			continue
		}
		out = append(out, r.text)
		idxs = append(idxs, []int{r.idx})
	}
	return out, idxs
}

func extractSidecarSig(fd *ast.FuncDecl) sidecarSig {
	s := sidecarSig{fd: fd}
	if fd.Recv != nil && len(fd.Recv.List) > 0 && len(fd.Recv.List[0].Names) > 0 {
		s.recv = fd.Recv.List[0].Names[0].Name
	}
	if fd.Type != nil && fd.Type.Params != nil {
		for _, fl := range fd.Type.Params.List {
			if len(fl.Names) == 0 {
				s.params = append(s.params, "")
			} else {
				for _, nm := range fl.Names {
					s.params = append(s.params, nm.Name)
				}
			}
		}
	}
	return s
}

// attachSidecarSpecs parses any -spec files and attaches their package
// invariants and per-function contracts to the translator without modifying
// any target .gno source file.
func (t *translator) attachSidecarSpecs(files []*gnolang.FileNode, srcs [][]string) {
	if strings.TrimSpace(sidecarSpecFlag) == "" {
		return
	}
	if t.sidecarAt == nil {
		t.sidecarAt = map[*string][]string{}
	}
	// Map canonical declName -> pointer to the declaration's source line,
	// declName -> FuncDecl, declName -> pointers to each loop's source line,
	// TypeName_fieldName -> pointer to struct field line, and
	// varName -> pointer to package-level var decl line.
	declLines := map[string]*string{}
	declFDs := map[string]*gnolang.FuncDecl{}
	declLoops := map[string][]*string{}
	fieldLines := map[string]*string{}
	varLines := map[string]*string{}
	for i, fn := range files {
		for _, d := range fn.Decls {
			switch x := d.(type) {
			case *gnolang.TypeDecl:
				if st, ok := x.Type.(*gnolang.StructTypeExpr); ok {
					for _, f := range st.Fields {
						lno := f.GetSpan().Pos.Line
						if lno >= 1 && lno-1 < len(srcs[i]) {
							fieldLines[dblUnderscore(string(x.Name))+"_"+string(f.Name)] = &srcs[i][lno-1]
						}
					}
				}
				continue
			case *gnolang.ValueDecl:
				lno := x.GetSpan().Pos.Line
				if lno >= 1 && lno-1 < len(srcs[i]) {
					for _, n := range x.NameExprs {
						varLines[string(n.Name)] = &srcs[i][lno-1]
					}
				}
				continue
			case *gnolang.FuncDecl: // below
			default:
				unlisted(x, kAny) // an import
			}
			fd, ok := d.(*gnolang.FuncDecl)
			if !ok {
				continue
			}
			key := t.declName(fd)
			line := fd.GetSpan().Pos.Line
			if line >= 1 && line-1 < len(srcs[i]) {
				declLines[key] = &srcs[i][line-1]
			}
			declFDs[key] = fd
			var loops []*string
			for _, st := range fd.Body {
				gnolang.Transcribe(st, func(ns []gnolang.Node, ftype gnolang.TransField, index int,
					n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
					if stage != gnolang.TRANS_ENTER {
						return n, gnolang.TRANS_CONTINUE
					}
					if _, isLit := n.(*gnolang.FuncLitExpr); isLit {
						return n, gnolang.TRANS_SKIP
					}
					switch n.(type) {
					case *gnolang.ForStmt, *gnolang.RangeStmt:
						lno := n.GetSpan().Pos.Line
						if lno >= 1 && lno-1 < len(srcs[i]) {
							loops = append(loops, &srcs[i][lno-1])
						}
					default:
						unlisted(n, kLoops) // only loops have rules above them
					}
					return n, gnolang.TRANS_CONTINUE
				})
			}
			declLoops[key] = loops
		}
	}

	code := readDecls(srcs)
	nopanics := map[*gnolang.FuncDecl]*nopanicLines{}
	for _, rawPath := range strings.Split(sidecarSpecFlag, ",") {
		path := strings.TrimSpace(rawPath)
		if path == "" {
			continue
		}
		ps, err := parseSidecarFile(path)
		if err != nil {
			t.errs = append(t.errs, err.Error())
			continue
		}
		for _, key := range ps.repeated {
			t.errs = append(t.errs, fmt.Sprintf("-spec %s: %s is written twice: refused, put its promises above one signature", path, key))
		}
		for _, diff := range code.differences(ps.file) {
			t.errs = append(t.errs, fmt.Sprintf("-spec %s: %s: refused, the promises would be read with the source's", path, diff))
		}
		t.sidecarUses = append(t.sidecarUses, ps.uses...)
		for _, u := range ps.uses {
			if u == "avl/pkgmap" {
				t.pkgHasValueMap = true
			}
		}
		t.sidecarGhosts = append(t.sidecarGhosts, ps.ghostBlocks...)
		t.invariants = append(t.invariants, ps.invariants...)
		t.entryRules = append(t.entryRules, ps.rules...)
		for _, diff := range t.otherImports(ps.file) {
			t.errs = append(t.errs, fmt.Sprintf("-spec %s: %s: refused, the promises would be read with the source's", path, diff))
		}
		for _, inv := range ps.invariants {
			t.oneMeaning(inv, 0, nil)
		}
		for _, r := range ps.rules {
			t.oneMeaning(r.expr, 0, nil)
		}
		for _, ti := range ps.typeInvs {
			t.oneMeaning(ti.body, 0, nil)
			t.noteTypeInv(ti.typ, ti.name, ti.body, 0)
		}
		for key, clauses := range ps.funcs {
			ptr, ok := declLines[key]
			if !ok {
				t.errs = append(t.errs, fmt.Sprintf("-spec %s: function or method %q not found in target package", path, key))
				continue
			}
			if fd := declFDs[key]; fd != nil {
				if sig, hasSig := ps.funcSigs[key]; hasSig {
					if errMsg := checkSidecarParamNames(path, key, sig, fd); errMsg != "" {
						t.errs = append(t.errs, errMsg)
						continue
					}
					if diff := signatureDiff(sig.fd, code.funcs[key]); diff != "" {
						t.errs = append(t.errs, fmt.Sprintf("-spec %s: %s: refused, %s", path, key, diff))
						continue
					}
					if n := hiddenName(sig.fd, code.funcs[key], clauses); n != "" {
						t.errs = append(t.errs, fmt.Sprintf("-spec %s: %s: refused, `%s` in its promises is a name the source gives and the signature here leaves out", path, key, n))
						continue
					}
				}
				// Apply nopanic / nopanic if attributes on fd so the pre-body
				// nopanic collection in decls.go sees sidecar nopanic clauses.
				// attachSidecarSpecs runs in both analysePasses and the main
				// pass over the same AST, so count the lines within this pass,
				// of every rules file, plus any inline // @ nopanic on fd.
				np := nopanics[fd]
				if np == nil {
					np = &nopanicLines{}
					if inline, ok := fd.GetAttribute(sidecarNopanicAttr).(nopanicLines); ok {
						*np = inline // as the source has it, from the first pass
					} else if inline, _ := fd.GetAttribute(nopanicAttr).(bool); inline {
						np.n = 1
						np.info, _ = fd.GetAttribute(nopanicIfAttr).(nopanicIfInfo)
					}
					nopanics[fd] = np
				}
				inline, sawSidecar := *np, false
				for _, clause := range clauses {
					cond, isIf := strings.CutPrefix(clause, "nopanic if")
					if isIf && cond != "" && cond[0] != ' ' && cond[0] != '\t' && cond[0] != '(' {
						isIf = false
					}
					if clause == "nopanic" || isIf {
						sawSidecar = true
						np.n++
						if np.n > 1 {
							np.info.dup = true
						}
						if isIf {
							np.info.cond, np.info.isIf = strings.TrimSpace(cond), true
						}
					}
				}
				if sawSidecar {
					fd.SetAttribute(nopanicAttr, true)
					if _, seen := fd.GetAttribute(sidecarNopanicAttr).(nopanicLines); !seen {
						fd.SetAttribute(sidecarNopanicAttr, inline)
					}
					fd.SetAttribute(nopanicIfAttr, np.info)
				}
			}
			t.sidecarAt[ptr] = append(t.sidecarAt[ptr], clauses...)
		}
		for key, loopSpecs := range ps.loops {
			if _, ok := declLines[key]; !ok {
				t.errs = append(t.errs, fmt.Sprintf("-spec %s: function or method %q not found in target package", path, key))
				continue
			}
			targetLoops := declLoops[key]
			if len(loopSpecs) > len(targetLoops) {
				t.errs = append(t.errs, fmt.Sprintf("-spec %s: function %q has %d loop(s), sidecar specifies %d", path, key, len(targetLoops), len(loopSpecs)))
				continue
			}
			for idx, clauses := range loopSpecs {
				if len(clauses) > 0 {
					t.sidecarAt[targetLoops[idx]] = append(t.sidecarAt[targetLoops[idx]], clauses...)
				}
			}
		}
		for key, clauses := range ps.slotFields {
			ptr, ok := fieldLines[key]
			if !ok {
				t.errs = append(t.errs, fmt.Sprintf("-spec %s: struct field %q not found in target package", path, key))
				continue
			}
			t.sidecarAt[ptr] = append(t.sidecarAt[ptr], clauses...)
		}
		for key, clauses := range ps.slotVars {
			ptr, ok := varLines[key]
			if !ok {
				t.errs = append(t.errs, fmt.Sprintf("-spec %s: package variable %q not found in target package", path, key))
				continue
			}
			t.sidecarAt[ptr] = append(t.sidecarAt[ptr], clauses...)
		}
	}
}

// otherImports lists the imports of a rules file that a source file does not
// have, or gives another package's name: the promises are read with the source's.
func (t *translator) otherImports(af *ast.File) []string {
	var out []string
	for _, spec := range af.Imports {
		path, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			continue
		}
		var imp *types.Package
		for _, ti := range t.pkgTIs {
			if ti != nil && ti.pkg != nil && imp == nil {
				if i := slices.IndexFunc(ti.pkg.Imports(), func(p *types.Package) bool { return p.Path() == path }); i >= 0 {
					imp = ti.pkg.Imports()[i]
				}
			}
		}
		if imp == nil {
			out = append(out, fmt.Sprintf("it imports %s, which the source does not", path))
			continue
		}
		name := imp.Name()
		if spec.Name != nil {
			name = spec.Name.Name
		}
		for _, ti := range t.pkgTIs {
			if ti == nil || ti.pkg == nil {
				continue
			}
			if p, _ := ti.importNamed(name); p != nil && p.Path() != path {
				out = append(out, fmt.Sprintf("`%s` is %s here and %s in the source", name, path, p.Path()))
				break
			}
		}
	}
	return out
}

// checkSidecarParamNames rejects a sidecar stub whose receiver or parameter
// names disagree with the target Gno declaration (preventing a mismatched
// parameter name from silently resolving to a package global).
func checkSidecarParamNames(path, key string, sig sidecarSig, fd *gnolang.FuncDecl) string {
	if fd.IsMethod && sig.recv != "" && sig.recv != "_" {
		wantRecv := string(fd.Recv.Name)
		if wantRecv != sig.recv {
			return fmt.Sprintf("-spec %s: receiver of %s is named %q in sidecar, but %q in source", path, key, sig.recv, wantRecv)
		}
	}
	if len(sig.params) != len(fd.Type.Params) {
		return fmt.Sprintf("-spec %s: %s has %d parameter(s) in sidecar, but %d in source", path, key, len(sig.params), len(fd.Type.Params))
	}
	for i, got := range sig.params {
		if got == "" || got == "_" {
			continue
		}
		want := string(fd.Type.Params[i].Name)
		if want != got {
			return fmt.Sprintf("-spec %s: parameter %d of %s is named %q in sidecar, but %q in source", path, i+1, key, got, want)
		}
	}
	return ""
}

// declTexts is what a package declares, as text: a rules file repeats some of
// it, and a promise is read with the source's.
type declTexts struct {
	funcs map[string]*ast.FuncDecl
	names map[string]string   // constant value, variable type, or Type.field type
	order map[string][]string // a struct type's fields: P{1, 2} goes by it
}

func readDecls(srcs [][]string) declTexts {
	d := declTexts{funcs: map[string]*ast.FuncDecl{}, names: map[string]string{}, order: map[string][]string{}}
	for _, lines := range srcs {
		// a file go/parser cannot read was refused before this
		if af, _ := parser.ParseFile(token.NewFileSet(), "", strings.Join(lines, "\n"), 0); af != nil {
			d.add(af)
		}
	}
	return d
}

func (d declTexts) add(af *ast.File) {
	for _, decl := range af.Decls {
		switch x := decl.(type) {
		case *ast.FuncDecl:
			// Only init is declared twice: init, init_2, as initNames counts.
			key := astFuncDeclKey(x)
			for k := 2; d.funcs[key] != nil; k++ {
				key = fmt.Sprintf("%s_%d", astFuncDeclKey(x), k)
			}
			d.funcs[key] = x
		case *ast.GenDecl:
			d.addGroup(x)
		default:
			unlisted(x, kAny) // no other declaration there is
		}
	}
}

func (d declTexts) addGroup(g *ast.GenDecl) {
	var typ ast.Expr
	var values []ast.Expr
	for i, spec := range g.Specs {
		switch s := spec.(type) {
		case *ast.TypeSpec:
			st, ok := s.Type.(*ast.StructType)
			alias := ""
			if s.Assign.IsValid() {
				alias = "= "
			}
			if !ok {
				d.names[s.Name.Name] = alias + typeText(s.Type)
				continue
			}
			d.names[s.Name.Name] = alias + "struct"
			d.order[s.Name.Name], _ = flatFields(st.Fields)
			for _, f := range st.Fields.List {
				if len(f.Names) == 0 {
					d.names[s.Name.Name+"."+typeText(f.Type)] = "embedded"
				}
				for _, n := range f.Names {
					d.names[s.Name.Name+"."+n.Name] = typeText(f.Type)
				}
			}
		case *ast.ValueSpec:
			if g.Tok == token.VAR {
				for _, n := range s.Names {
					d.names[n.Name] = "a variable"
					if s.Type != nil {
						d.names[n.Name] += " of type " + typeText(s.Type)
					}
				}
				continue
			}
			if len(s.Values) > 0 || s.Type != nil { // else the line above is repeated
				typ, values = s.Type, s.Values
			}
			for j, n := range s.Names {
				if j >= len(values) {
					continue
				}
				text := nodeText(values[j])
				if typ != nil {
					text = nodeText(typ) + "(" + text + ")"
				}
				if reWord("iota").MatchString(text) {
					text += fmt.Sprintf(" on line %d of its group", i+1)
				}
				d.names[n.Name] = text
			}
		default:
			unlisted(s, kAny) // an import
		}
	}
}

// differences lists what a rules file declares otherwise than the source.
func (d declTexts) differences(af *ast.File) []string {
	spec := declTexts{funcs: map[string]*ast.FuncDecl{}, names: map[string]string{}, order: map[string][]string{}}
	spec.add(af)
	var out []string
	for _, n := range slices.Sorted(maps.Keys(spec.names)) {
		if want, ok := d.names[n]; ok && want != spec.names[n] {
			out = append(out, fmt.Sprintf("%s is `%s` here and `%s` in the source", n, spec.names[n], want))
		} else if !ok && strings.Contains(n, ".") {
			out = append(out, fmt.Sprintf("the source has no field %s", n))
		}
	}
	for _, n := range slices.Sorted(maps.Keys(spec.order)) {
		got := spec.order[n]
		want := slices.DeleteFunc(slices.Clone(d.order[n]), func(f string) bool { return !slices.Contains(got, f) })
		if d.names[n] != "" && !slices.Equal(got, want) {
			out = append(out, fmt.Sprintf("the fields of %s are (%s) here and (%s) in the source", n, strings.Join(got, ", "), strings.Join(want, ", ")))
		}
	}
	for _, k := range slices.Sorted(maps.Keys(spec.funcs)) {
		got, want := onlyReturn(spec.funcs[k]), onlyReturn(d.funcs[k])
		if got != "" && d.funcs[k] != nil && got != want {
			out = append(out, fmt.Sprintf("the body of %s is `%s` here and not in the source", k, got))
		}
	}
	return out
}

// onlyReturn is the body of a function that is one return, as text. A longer
// body in a rules file is there to hold the loops.
func onlyReturn(fd *ast.FuncDecl) string {
	if fd == nil || fd.Body == nil || len(fd.Body.List) != 1 {
		return ""
	}
	if ret, ok := fd.Body.List[0].(*ast.ReturnStmt); ok && len(ret.Results) > 0 {
		return nodeText(ret)
	}
	return ""
}

// hiddenName is a name the source gives a parameter, a result or the receiver
// that the rules file leaves out, though a promise there uses the word: the
// word would mean the source's.
func hiddenName(spec, src *ast.FuncDecl, clauses []string) string {
	if spec == nil || src == nil {
		return ""
	}
	read := readAll(clauses)
	for _, l := range [][2]*ast.FieldList{{spec.Recv, src.Recv}, {spec.Type.Params, src.Type.Params}, {spec.Type.Results, src.Type.Results}} {
		got, _ := flatFields(l[0])
		want, _ := flatFields(l[1])
		for i := 0; i < min(len(got), len(want)); i++ {
			if (got[i] == "" || got[i] == "_") && want[i] != "" && want[i] != "_" && namesAny(read, want[i]) {
				return want[i]
			}
		}
	}
	return ""
}

// signatureDiff compares the types of two signatures and the names of their
// results: a promise about `y` is about the source's y.
func signatureDiff(spec, src *ast.FuncDecl) string {
	if spec == nil || src == nil {
		return ""
	}
	_, gotT := flatFields(spec.Recv)
	_, wantT := flatFields(src.Recv)
	if !slices.Equal(gotT, wantT) {
		return fmt.Sprintf("its receiver is (%s) here and (%s) in the source", strings.Join(gotT, ", "), strings.Join(wantT, ", "))
	}
	_, gotT = flatFields(spec.Type.Params)
	_, wantT = flatFields(src.Type.Params)
	if !slices.Equal(gotT, wantT) {
		return fmt.Sprintf("its parameters are (%s) here and (%s) in the source", strings.Join(gotT, ", "), strings.Join(wantT, ", "))
	}
	gotN, gotT := flatFields(spec.Type.Results)
	wantN, wantT := flatFields(src.Type.Results)
	if !slices.Equal(gotT, wantT) {
		return fmt.Sprintf("its results are (%s) here and (%s) in the source", strings.Join(gotT, ", "), strings.Join(wantT, ", "))
	}
	for i, n := range gotN {
		if n != "" && n != "_" && n != wantN[i] {
			return fmt.Sprintf("result %d is named %q here and %q in the source", i+1, n, wantN[i])
		}
	}
	return ""
}

// typeText is a type as text. The parameter names inside a function type are no
// part of the type: func(int) and func(n int) read the same.
func typeText(e ast.Expr) string {
	ast.Inspect(e, func(n ast.Node) bool {
		if ft, ok := n.(*ast.FuncType); ok {
			ft.Params, ft.Results = unnamed(ft.Params), unnamed(ft.Results)
		}
		return true
	})
	return nodeText(e)
}

// nodeText is n as text, whole and on one line: types.ExprString leaves out
// what a literal holds.
func nodeText(n ast.Node) string {
	var b strings.Builder
	if err := printer.Fprint(&b, token.NewFileSet(), n); err != nil {
		return err.Error()
	}
	return oneBlank(b.String())
}

func unnamed(fl *ast.FieldList) *ast.FieldList {
	if fl == nil {
		return nil
	}
	out := &ast.FieldList{}
	for _, f := range fl.List {
		for range max(1, len(f.Names)) {
			out.List = append(out.List, &ast.Field{Type: f.Type})
		}
	}
	return out
}

func flatFields(fl *ast.FieldList) (names, typs []string) {
	if fl == nil {
		return nil, nil
	}
	for _, f := range fl.List {
		if len(f.Names) == 0 {
			names, typs = append(names, ""), append(typs, typeText(f.Type))
		}
		for _, n := range f.Names {
			names, typs = append(names, n.Name), append(typs, typeText(f.Type))
		}
	}
	return names, typs
}
