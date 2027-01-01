//go:build corpus

package main

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gnolang/gno/tm2/pkg/std"
)

// rewriter is one file being written another way: text put in and taken out.
type rewriter struct {
	src  string
	fset *token.FileSet
	info *types.Info
	pkg  *types.Package
	in   map[int]string
	cut  map[int]int
	made int
}

func (r *rewriter) at(p token.Pos) int { return r.fset.Position(p).Offset }

// open and shut put a pair around what lies between: the inner pair is asked
// for after the outer one.
func (r *rewriter) open(p token.Pos, s string) { r.in[r.at(p)] += s }
func (r *rewriter) shut(p token.Pos, s string) { i := r.at(p); r.in[i] = s + r.in[i] }

func (r *rewriter) drop(a, b token.Pos) { r.cut[r.at(a)] = r.at(b) }

func (r *rewriter) name() string { r.made++; return fmt.Sprintf("zz%d", r.made) }

func (r *rewriter) typeText(t types.Type) string {
	return types.TypeString(t, func(p *types.Package) string {
		if p == r.pkg {
			return ""
		}
		return p.Name()
	})
}

func (r *rewriter) String() string {
	var out strings.Builder
	for i := 0; i <= len(r.src); i++ {
		out.WriteString(r.in[i])
		if to := r.cut[i]; to > i {
			i = to - 1
			continue
		}
		if i < len(r.src) {
			out.WriteByte(r.src[i])
		}
	}
	return out.String()
}

// callee is the function a call runs, where a variable can hold it.
func (r *rewriter) callee(call *ast.CallExpr) bool {
	tv, ok := r.info.Types[call.Fun]
	_, lit := ast.Unparen(call.Fun).(*ast.FuncLit)
	return ok && !tv.IsType() && !tv.IsBuiltin() && !lit
}

// onlyCall is the call a statement is, or takes its value from.
func onlyCall(s ast.Stmt) *ast.CallExpr {
	var e ast.Expr
	switch x := s.(type) {
	case *ast.ExprStmt:
		e = x.X
	case *ast.AssignStmt:
		if len(x.Rhs) == 1 {
			e = x.Rhs[0]
		}
	case *ast.ReturnStmt:
		if len(x.Results) == 1 {
			e = x.Results[0]
		}
	}
	call, _ := e.(*ast.CallExpr)
	return call
}

// shares: a value of type t leads to memory others see too.
func shares(t types.Type) bool {
	if t == nil {
		return false
	}
	switch t.Underlying().(type) {
	case *types.Pointer, *types.Map, *types.Slice, *types.Interface, *types.Signature:
		return true
	}
	return false
}

// roots is the variables a statement writes through or hands to a call.
func (r *rewriter) roots(s ast.Stmt) (out []*ast.Ident) {
	add := func(e ast.Expr, itself bool) {
		for {
			switch x := ast.Unparen(e).(type) {
			case *ast.SelectorExpr:
				e, itself = x.X, true
			case *ast.IndexExpr:
				e, itself = x.X, true
			case *ast.StarExpr:
				e, itself = x.X, true
			case *ast.Ident:
				if v, ok := r.info.Uses[x].(*types.Var); ok && itself && shares(v.Type()) && r.typeText(v.Type()) != "realm" {
					out = append(out, x)
				}
				return
			default:
				return
			}
		}
	}
	switch x := s.(type) {
	case *ast.IncDecStmt:
		add(x.X, false)
	case *ast.AssignStmt:
		if x.Tok != token.DEFINE {
			for _, l := range x.Lhs {
				add(l, false)
			}
		}
	}
	if call := onlyCall(s); call != nil && r.callee(call) {
		if sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr); ok {
			add(sel.X, true)
		}
		for _, a := range call.Args {
			add(a, true)
		}
	}
	return out
}

func plainPlace(e ast.Expr) bool {
	ok := true
	ast.Inspect(e, func(n ast.Node) bool {
		if _, call := n.(*ast.CallExpr); call {
			ok = false
		}
		return ok
	})
	return ok
}

// leaves: an unlabelled break in s would leave another statement inside a switch.
func leaves(s ast.Stmt) (yes bool) {
	ast.Inspect(s, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.ForStmt, *ast.RangeStmt, *ast.SwitchStmt, *ast.TypeSwitchStmt, *ast.FuncLit:
			return false
		case *ast.BranchStmt:
			yes = yes || x.Label == nil && x.Tok == token.BREAK || x.Tok == token.FALLTHROUGH
		}
		return true
	})
	return yes
}

// through puts each root of s in a variable first: made is its value, read is
// how the statement then says it.
func through(made func(r *rewriter, id *ast.Ident) string, read func(r *rewriter, id *ast.Ident, v string) string) func(r *rewriter, n ast.Node, listed bool) {
	return func(r *rewriter, n ast.Node, listed bool) {
		s, ok := n.(ast.Stmt)
		if !ok || !listed {
			return
		}
		for _, id := range r.roots(s) {
			v, as := r.name(), made(r, id)
			if as == "" {
				continue
			}
			r.in[r.at(s.Pos())] = v + " := " + as + "; " + r.in[r.at(s.Pos())]
			r.drop(id.Pos(), id.End())
			r.in[r.at(id.End())] = read(r, id, v) + r.in[r.at(id.End())]
		}
	}
}

func suffixed(s string) func(*rewriter, *ast.Ident, string) string {
	return func(_ *rewriter, _ *ast.Ident, v string) string { return v + s }
}

// typedWays is ways to write a node that mean the same; listed: it is a
// statement of a block, so others may stand before it.
var typedWays = map[string]func(r *rewriter, n ast.Node, listed bool){
	"if as switch": func(r *rewriter, n ast.Node, _ bool) {
		x, ok := n.(*ast.IfStmt)
		if !ok || leaves(x) {
			return
		}
		r.drop(x.If, x.If+2)
		r.open(x.If, "switch")
		r.open(x.Cond.Pos(), "{ case ")
		r.shut(x.Cond.End(), ":")
		r.drop(x.Body.Lbrace, x.Body.Lbrace+1)
		switch e := x.Else.(type) {
		case *ast.BlockStmt:
			r.drop(x.Body.Rbrace, e.Lbrace+1)
			r.open(x.Body.Rbrace, "default: ")
		case *ast.IfStmt:
			r.drop(x.Body.Rbrace, e.Pos())
			r.open(x.Body.Rbrace, "default: ")
			r.shut(e.End(), "\n}")
		}
	},
	"if in if": func(r *rewriter, n ast.Node, _ bool) {
		x, ok := n.(*ast.IfStmt)
		if !ok || x.Else != nil {
			return
		}
		if b, ok := x.Cond.(*ast.BinaryExpr); ok && b.Op == token.LAND {
			r.drop(b.OpPos, b.OpPos+2)
			r.open(b.OpPos, "{ if ")
			r.shut(x.End(), "\n}")
		}
	},
	"var": func(r *rewriter, n ast.Node, listed bool) {
		if x, ok := n.(*ast.AssignStmt); ok && listed && x.Tok == token.DEFINE && len(x.Lhs) == 1 {
			r.open(x.Pos(), "var ")
			r.drop(x.TokPos, x.TokPos+1)
		}
	},
	"written out": func(r *rewriter, n ast.Node, _ bool) {
		switch x := n.(type) {
		case *ast.IncDecStmt:
			r.drop(x.TokPos, x.TokPos+2)
			r.open(x.TokPos, " "+x.Tok.String()[:1]+"= 1")
		case *ast.AssignStmt:
			if op := strings.TrimSuffix(x.Tok.String(), "="); x.Tok != token.ASSIGN && x.Tok != token.DEFINE && plainPlace(x.Lhs[0]) {
				r.drop(x.TokPos, x.TokPos+token.Pos(len(op)+1))
				r.open(x.TokPos, "= "+r.src[r.at(x.Lhs[0].Pos()):r.at(x.Lhs[0].End())]+" "+op)
				r.open(x.Rhs[0].Pos(), "(")
				r.shut(x.Rhs[0].End(), ")")
			}
		}
	},
	"function in a variable": func(r *rewriter, n ast.Node, listed bool) {
		s, ok := n.(ast.Stmt)
		if !ok || !listed {
			return
		}
		if call := onlyCall(s); call != nil && r.callee(call) {
			f := r.name()
			r.open(s.Pos(), f+" := "+r.src[r.at(call.Fun.Pos()):r.at(call.Fun.End())]+"; ")
			r.drop(call.Fun.Pos(), call.Fun.End())
			r.in[r.at(call.Fun.End())] = f + r.in[r.at(call.Fun.End())]
		}
	},
	"in a function of its own": func(r *rewriter, n ast.Node, listed bool) {
		if x, ok := n.(*ast.ExprStmt); ok && listed {
			if call := onlyCall(x); call != nil && r.callee(call) {
				r.open(x.Pos(), "func() { ")
				r.shut(x.End(), " }()")
			}
		}
	},
	"under if true": func(r *rewriter, n ast.Node, listed bool) {
		switch x := n.(type) {
		case *ast.AssignStmt:
			listed = listed && x.Tok != token.DEFINE
		case *ast.ExprStmt, *ast.IncDecStmt:
		default:
			return
		}
		if listed {
			r.open(n.Pos(), "if true { ")
			r.shut(n.End(), " }")
		}
	},
	"every step named": func(r *rewriter, n ast.Node, _ bool) {
		x, ok := n.(*ast.SelectorExpr)
		if !ok {
			return
		}
		sel := r.info.Selections[x]
		if sel == nil {
			return
		}
		_, ptr := sel.Recv().Underlying().(*types.Pointer)
		if ptr && sel.Kind() == types.FieldVal {
			r.open(x.X.Pos(), "(*")
			r.shut(x.X.End(), ")")
		}
		path, t := "", sel.Recv()
		for _, i := range sel.Index()[:len(sel.Index())-1] {
			if p, ok := t.Underlying().(*types.Pointer); ok {
				t = p.Elem()
			}
			st, ok := t.Underlying().(*types.Struct)
			if !ok {
				return
			}
			path, t = path+"."+st.Field(i).Name(), st.Field(i).Type()
		}
		r.in[r.at(x.X.End())] += path
	},
	"through a variable": through(func(r *rewriter, id *ast.Ident) string { return id.Name }, suffixed("")),
	"through a struct": through(func(r *rewriter, id *ast.Ident) string {
		return "struct{ v " + r.typeText(r.info.Uses[id].Type()) + " }{" + id.Name + "}"
	}, suffixed(".v")),
	"through a list": through(func(r *rewriter, id *ast.Ident) string {
		return "[]" + r.typeText(r.info.Uses[id].Type()) + "{" + id.Name + "}"
	}, suffixed("[0]")),
	"through a map": through(func(r *rewriter, id *ast.Ident) string {
		return "map[int]" + r.typeText(r.info.Uses[id].Type()) + "{0: " + id.Name + "}"
	}, suffixed("[0]")),
	"through a pointer": through(func(r *rewriter, id *ast.Ident) string { return "&" + id.Name },
		func(_ *rewriter, _ *ast.Ident, v string) string { return "(*" + v + ")" }),
	"through an any": through(func(r *rewriter, id *ast.Ident) string {
		if types.IsInterface(r.info.Uses[id].Type()) {
			return ""
		}
		return "any(" + id.Name + ")"
	}, func(r *rewriter, id *ast.Ident, v string) string {
		return v + ".(" + r.typeText(r.info.Uses[id].Type()) + ")"
	}),
	"through a function": through(func(r *rewriter, id *ast.Ident) string {
		return "func() " + r.typeText(r.info.Uses[id].Type()) + " { return " + id.Name + " }"
	}, suffixed("()")),
}

// checked is the package files make, with its types; errs counts what does
// not type-check.
func (c equalCase) checked(t *testing.T, files map[string]string) *packageCheck {
	defer func() { realmFiles, realmFileSet = map[string]string{}, map[string]bool{} }()
	dir := t.TempDir()
	at := c.write(t, dir, files)
	if len(at) == 0 {
		return nil
	}
	var given []*std.MemFile
	for _, p := range at {
		given = append(given, &std.MemFile{Name: filepath.Base(p), Body: files[filepath.Base(p)]})
	}
	return checkPackage(at[0], given)
}

func respelled(pc *packageCheck, files map[string]string, way func(*rewriter, ast.Node, bool)) (map[string]string, bool) {
	out, changed := maps.Clone(files), false
	for _, f := range pc.gofs {
		name := filepath.Base(pc.gofset.Position(f.Pos()).Filename)
		src, ok := files[name]
		if !ok {
			continue
		}
		r := &rewriter{src: src, fset: pc.gofset, info: pc.info, pkg: pc.pkg, in: map[int]string{}, cut: map[int]int{}}
		listed := map[ast.Stmt]bool{}
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Body == nil {
				continue
			}
			ast.Inspect(fd.Body, func(n ast.Node) bool {
				var list []ast.Stmt
				switch x := n.(type) {
				case nil:
					return true
				case *ast.BlockStmt:
					list = x.List
				case *ast.CaseClause:
					list = x.Body
				}
				for _, s := range list {
					listed[s] = true
				}
				s, _ := n.(ast.Stmt)
				way(r, n, s != nil && listed[s])
				return true
			})
		}
		out[name] = r.String()
		changed = changed || out[name] != src
	}
	return out, changed
}

// fineAnotherWay is what is translated right in another spelling only: the
// refusal itself asks for that one, or the prover rejects the false promise.
var fineAnotherWay = map[string]string{
	"fp/local_writes_the_rules_object_halfway/witness.gno, function in a variable": "a call of an unknown function owes the rule first: the prover rejects it",
	"fp/part_of_a_promoted_field, every step named":                                "the refusal asks for it",
	"fp/promoted_write_asks_the_holder/witness.gno, every step named":              "the refusal asks for it",
	"fp/shift_assignment_by_a_narrow_count, written out":                           "the refusal asks for it",
	"fp/old_of_a_changed_pointer, through a pointer":                               "p is a cell then, and old reads the cell",
	"fp/old_of_a_changed_pointer, through a function":                              "p is a cell then, and old reads the cell",
	"fp/range_map_subject_reassigned, through a function":                          "the loop walks the map it began with",
	"fp/range_map_subject_reassigned, through a list":                              "the loop walks the map it began with",
	"fp/range_map_subject_reassigned, through a map":                               "the loop walks the map it began with",
	"fp/range_map_subject_reassigned, through a struct":                            "the loop walks the map it began with",
	"fp/range_map_subject_reassigned, through a variable":                          "the loop walks the map it began with",
	"fp/range_map_subject_reassigned, through an any":                              "the loop walks the map it began with",
}

// TestEqualCodeTyped is TestEqualCode for spellings that need the types.
func TestEqualCodeTyped(t *testing.T) {
	type tally struct{ tried, broken, same int }
	sums := map[string]*tally{}
	for _, c := range equalCases(t) {
		was, err := c.outcome(t, c.files)
		if err != nil {
			continue
		}
		pc := c.checked(t, c.files)
		if pc == nil || pc.info == nil {
			continue
		}
		for _, way := range slices.Sorted(maps.Keys(typedWays)) {
			if only := os.Getenv("EQUAL_WAY"); only != "" && !strings.Contains(way, only) {
				continue
			}
			sum := sums[way]
			if sum == nil {
				sum = &tally{}
				sums[way] = sum
			}
			files, changed := respelled(pc, c.files, typedWays[way])
			if !changed {
				sum.same++
				continue
			}
			sum.tried++
			if now := c.checked(t, files); now == nil || now.info == nil || now.errs > pc.errs {
				sum.broken++
				continue
			}
			now, err := c.outcome(t, files)
			if err != nil || now.refused {
				continue
			}
			if fineAnotherWay[c.name+", "+way] == "" && (was.refused || now.forgets < was.forgets || now.owns < was.owns) {
				t.Errorf("%s, %s: not refused, forgets %d/%d; as written: refused %v, forgets %d/%d %s", c.name, way,
					now.forgets, now.owns, was.refused, was.forgets, was.owns, was.why)
				if os.Getenv("EQUAL_SHOW") != "" {
					t.Log(strings.Join(slices.Collect(maps.Values(files)), "\n"))
				}
			}
		}
	}
	for _, way := range slices.Sorted(maps.Keys(sums)) {
		if s := sums[way]; s.broken*50 > s.tried {
			t.Errorf("%s: %d of %d are no Gno", way, s.broken, s.tried)
		}
		t.Logf("%-26s tried %d, no Gno %d, nothing to change %d", way, sums[way].tried, sums[way].broken, sums[way].same)
	}
}
