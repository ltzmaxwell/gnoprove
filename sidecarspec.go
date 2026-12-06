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

type parsedSidecar struct {
	uses        []string
	ghostBlocks []ghostBlock
	invariants  []string
	typeInvs    []struct{ typ, name, body string }
	funcs       map[string][]string // declName -> joined // @ clauses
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

	ps := &parsedSidecar{funcs: map[string][]string{}}

	// 0. Collect /*@ ... @*/ ghost blocks from the sidecar file using the
	//    exact same lexer/scanner as inline .gno files.
	tmp := &translator{lines: lines, used: map[int]bool{}}
	ps.ghostBlocks = tmp.ghostBlocks()
	if len(tmp.errs) > 0 {
		return nil, fmt.Errorf("-spec %s: %s", path, strings.Join(tmp.errs, "; "))
	}

	// 1. Collect // @ use "..." directives and margin-level package/type invariants.
	for _, line := range lines {
		text := strings.TrimSpace(line)
		rest, ok := strings.CutPrefix(text, "// @")
		if !ok {
			continue
		}
		trimmed := strings.TrimSpace(rest)
		if mod, ok := parseUse(trimmed); ok {
			ps.uses = append(ps.uses, mod)
			continue
		}
		clause, ok := strings.CutPrefix(trimmed, "invariant ")
		if !ok {
			continue
		}
		if strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
			continue
		}
		clause = strings.TrimSpace(clause)
		if m := typeInvRe.FindStringSubmatch(clause); m != nil {
			ps.typeInvs = append(ps.typeInvs, struct{ typ, name, body string }{m[1], m[2], m[3]})
			continue
		}
		ps.invariants = append(ps.invariants, clause)
	}

	// 2. Collect // @ blocks directly above each func declaration.
	for _, d := range af.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok {
			continue
		}
		key := astFuncDeclKey(fd)
		if key == "" {
			continue
		}
		line := fset.Position(fd.Pos()).Line
		clauses := collectRawSpecAbove(lines, line)
		if len(clauses) > 0 {
			ps.funcs[key] = append(ps.funcs[key], clauses...)
		}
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
		return name
	}
	expr := fd.Recv.List[0].Type
	if star, ok := expr.(*ast.StarExpr); ok {
		expr = star.X
	}
	if id, ok := expr.(*ast.Ident); ok {
		return id.Name + "_" + name
	}
	return name
}

// collectRawSpecAbove collects the contiguous `// @` lines above 1-based line,
// joining continuation lines identically to translator.annotationsAbove.
func collectRawSpecAbove(lines []string, line int) []string {
	if line < 2 || line-2 >= len(lines) {
		return nil
	}
	var raw []string
	for i := line - 2; i >= 0; i-- {
		text := strings.TrimSpace(lines[i])
		if text == "" || strings.HasPrefix(text, "// // @") || strings.HasPrefix(text, "// //@") {
			continue
		}
		rest, ok := strings.CutPrefix(text, "// @")
		if !ok {
			break
		}
		clause := strings.TrimSpace(rest)
		if _, ok := parseUse(clause); ok {
			continue
		}
		if strings.HasPrefix(clause, "invariant ") &&
			!strings.HasPrefix(lines[i], " ") && !strings.HasPrefix(lines[i], "\t") {
			continue
		}
		raw = append([]string{clause}, raw...)
	}
	var out []string
	for _, clause := range raw {
		if len(out) > 0 && !opensClause(clause) {
			out[len(out)-1] += " " + clause
			continue
		}
		out = append(out, clause)
	}
	return out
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
	// Map canonical declName -> pointer to the declaration's source line.
	declLines := map[string]*string{}
	for i, fn := range files {
		for _, d := range fn.Decls {
			fd, ok := d.(*gnolang.FuncDecl)
			if !ok {
				continue
			}
			line := fd.GetSpan().Pos.Line
			if line >= 1 && line-1 < len(srcs[i]) {
				declLines[t.declName(fd)] = &srcs[i][line-1]
			}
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
		t.sidecarGhosts = append(t.sidecarGhosts, ps.ghostBlocks...)
		t.invariants = append(t.invariants, ps.invariants...)
		for _, ti := range ps.typeInvs {
			t.noteTypeInv(ti.typ, ti.name, ti.body, 0)
		}
		for key, clauses := range ps.funcs {
			ptr, ok := declLines[key]
			if !ok {
				t.errs = append(t.errs, fmt.Sprintf("-spec %s: function or method %q not found in target package", path, key))
				continue
			}
			t.sidecarAt[ptr] = append(t.sidecarAt[ptr], clauses...)
		}
	}
}
