package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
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

const sidecarNopanicAttr = "gnoprove.sidecarNopanic"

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

type sidecarSig struct {
	recv   string   // receiver name in sidecar stub, or "" if unnamed / not a method
	params []string // positional parameter names in sidecar stub ("" for unnamed)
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
}

func parseSidecarFile(path string) (*parsedSidecar, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("-spec %s: %w", path, err)
	}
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
						clauses, idxs := collectRawSpecAbove(lines, lno, false, true)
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
							k := ts.Name.Name + "_" + nm.Name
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
					clauses, idxs := collectRawSpecAbove(lines, lno, false, true)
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
		clauses, idxs := collectRawSpecAbove(lines, line, true, true)
		if len(clauses) > 0 {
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
					lclauses, lidxs := collectRawSpecAbove(lines, lno, false, true)
					loopSpecs = append(loopSpecs, lclauses)
					for _, g := range lidxs {
						for _, ln := range g {
							claimed[ln] = true
						}
					}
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
		if !st.inBlock && !st.inRaw && !claimed[i] {
			text := strings.TrimSpace(line)
			if rest, ok := strings.CutPrefix(text, "// @"); ok {
				return nil, fmt.Errorf("-spec %s:%d: unattached // @ clause %q (must sit directly above a func, loop, field, or var)", path, i+1, strings.TrimSpace(rest))
			}
		}
		advanceLex(st, line, 0)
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
		return methodName(id.Name, name)
	}
	return ident(name)
}

// collectRawSpecAbove collects the contiguous `// @` lines above 1-based line,
// joining continuation lines identically to translator.annotationsAbove, and
// returns both the joined clauses and the 0-based line indices belonging to
// each clause. When skipMarginInv is true, margin-level `// @ invariant` and
// `// @ rule` lines are skipped. When allowCommented is true (sidecar
// `.spec.gno` scaffolding), commented-out `// // @` template lines are skipped;
// for inline `.gno` sources allowCommented MUST be false to match
// translator.annotationsAbove identically.
func collectRawSpecAbove(lines []string, line int, skipMarginInv, allowCommented bool) ([]string, [][]int) {
	if line < 2 || line-2 >= len(lines) {
		return nil, nil
	}
	type rawLine struct {
		text string
		idx  int
	}
	var raw []rawLine
	for i := line - 2; i >= 0; i-- {
		text := strings.TrimSpace(lines[i])
		if text == "" {
			continue
		}
		if allowCommented && (strings.HasPrefix(text, "// // @") || strings.HasPrefix(text, "// //@")) {
			continue
		}
		rest, ok := strings.CutPrefix(text, "// @")
		if !ok {
			break
		}
		clause := strings.TrimSpace(rest)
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
			out[len(out)-1] += " " + r.text
			idxs[len(idxs)-1] = append(idxs[len(idxs)-1], r.idx)
			continue
		}
		out = append(out, r.text)
		idxs = append(idxs, []int{r.idx})
	}
	return out, idxs
}

func extractSidecarSig(fd *ast.FuncDecl) sidecarSig {
	var s sidecarSig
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
							fieldLines[string(x.Name)+"_"+string(f.Name)] = &srcs[i][lno-1]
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
					}
					return n, gnolang.TRANS_CONTINUE
				})
			}
			declLoops[key] = loops
		}
	}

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
		t.sidecarUses = append(t.sidecarUses, ps.uses...)
		for _, u := range ps.uses {
			if u == "avl/pkgmap" {
				t.pkgHasValueMap = true
			}
		}
		t.sidecarGhosts = append(t.sidecarGhosts, ps.ghostBlocks...)
		t.invariants = append(t.invariants, ps.invariants...)
		t.entryRules = append(t.entryRules, ps.rules...)
		for _, ti := range ps.typeInvs {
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
				}
				// Apply nopanic / nopanic if attributes on fd so the pre-body
				// nopanic collection in decls.go sees sidecar nopanic clauses.
				// attachSidecarSpecs runs in both analysePasses and the main
				// pass over the same AST, so only count duplicates within this
				// pass (plus any inline // @ nopanic on fd itself).
				nopanics := 0
				info := nopanicIfInfo{}
				if inline, _ := fd.GetAttribute(nopanicAttr).(bool); inline {
					if _, fromSidecar := fd.GetAttribute(sidecarNopanicAttr).(bool); !fromSidecar {
						nopanics = 1
						info, _ = fd.GetAttribute(nopanicIfAttr).(nopanicIfInfo)
					}
				}
				sawSidecar := false
				for _, clause := range clauses {
					cond, isIf := strings.CutPrefix(clause, "nopanic if")
					if isIf && cond != "" && cond[0] != ' ' && cond[0] != '\t' && cond[0] != '(' {
						isIf = false
					}
					if clause == "nopanic" || isIf {
						sawSidecar = true
						nopanics++
						if nopanics > 1 {
							info.dup = true
						}
						if isIf {
							info.cond, info.isIf = strings.TrimSpace(cond), true
						}
					}
				}
				if sawSidecar {
					fd.SetAttribute(nopanicAttr, true)
					fd.SetAttribute(sidecarNopanicAttr, true)
					fd.SetAttribute(nopanicIfAttr, info)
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
