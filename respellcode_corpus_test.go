//go:build corpus

package main

import (
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// bracketed is src with every expression of its code in brackets, wherever Go
// allows a pair: each check must see through them.
func bracketed(src string) (string, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "w.gno", src, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return "", err
	}
	pkgs := map[string]bool{"_": true, "cross": true}
	for _, im := range f.Imports {
		pkgs[importName(im)] = true
	}
	in := map[int]string{}
	wrap := func(es ...ast.Expr) {
		for _, e := range es {
			switch x := e.(type) {
			case nil, *ast.ParenExpr, *ast.KeyValueExpr, *ast.Ellipsis, *ast.FuncLit, *ast.CompositeLit,
				*ast.ArrayType, *ast.MapType, *ast.FuncType, *ast.StructType, *ast.InterfaceType:
				continue
			case *ast.Ident:
				if pkgs[x.Name] {
					continue
				}
			}
			a, b := fset.Position(e.Pos()).Offset, fset.Position(e.End()).Offset
			in[a] += "("
			in[b] = ")" + in[b]
		}
	}
	for _, d := range f.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok || fd.Body == nil {
			continue
		}
		var visit func(n ast.Node) bool
		visit = func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.ArrayType, *ast.MapType, *ast.FuncType, *ast.StructType, *ast.InterfaceType:
				return false
			case *ast.CompositeLit:
				for _, e := range x.Elts {
					ast.Inspect(e, visit)
				}
				return false
			case *ast.AssignStmt:
				if x.Tok != token.DEFINE {
					wrap(x.Lhs...)
				}
				wrap(x.Rhs...)
			case *ast.IncDecStmt:
				wrap(x.X)
			case *ast.RangeStmt:
				if x.Tok == token.ASSIGN {
					wrap(x.Key, x.Value)
				}
				wrap(x.X)
			case *ast.ReturnStmt:
				wrap(x.Results...)
			case *ast.IfStmt:
				wrap(x.Cond)
			case *ast.BinaryExpr:
				wrap(x.X, x.Y)
			case *ast.UnaryExpr:
				wrap(x.X)
			case *ast.StarExpr:
				wrap(x.X)
			case *ast.IndexExpr:
				wrap(x.X, x.Index)
			case *ast.SliceExpr:
				wrap(x.X, x.Low, x.High, x.Max)
			case *ast.TypeAssertExpr:
				wrap(x.X)
				ast.Inspect(x.X, visit)
				return false
			case *ast.TypeSwitchStmt: // x.(type) takes no brackets
				if x.Init != nil {
					ast.Inspect(x.Init, visit)
				}
				ast.Inspect(x.Body, visit)
				return false
			case *ast.CaseClause:
				for _, s := range x.Body { // a case may be a type
					ast.Inspect(s, visit)
				}
				return false
			case *ast.CallExpr:
				wrap(x.Args...)
				if s, ok := x.Fun.(*ast.SelectorExpr); ok {
					wrap(s.X)
				}
			case *ast.SelectorExpr:
				if _, call := x.X.(*ast.CallExpr); !call {
					wrap(x.X)
				}
			case *ast.KeyValueExpr:
				wrap(x.Value)
			case *ast.ValueSpec:
				wrap(x.Values...)
				for _, v := range x.Values {
					ast.Inspect(v, visit)
				}
				return false
			}
			return true
		}
		ast.Inspect(fd.Body, visit)
	}
	// A pair asked for twice is one pair too many, not a mistake.
	var out strings.Builder
	for i := 0; i <= len(src); i++ {
		out.WriteString(in[i])
		if i < len(src) {
			out.WriteByte(src[i])
		}
	}
	return out.String(), nil
}

// scattered is src with each function in a file of its own; what one file's
// code does counts in all of them.
func scattered(name, src string, backwards bool) (map[string]string, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, name, src, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	lines := strings.SplitAfter(src, "\n")
	line := func(p token.Pos) int { return fset.Position(p).Line }
	taken, parts := make([]bool, len(lines)+2), []string{}
	for _, d := range f.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok {
			continue
		}
		from, to := line(fd.Pos()), line(fd.End())
		for from > 1 && strings.HasPrefix(lines[from-2], "//") {
			from--
		}
		parts = append(parts, strings.Join(lines[from-1:to], ""))
		for l := from; l <= to; l++ {
			taken[l] = true
		}
	}
	var rest strings.Builder
	for i, l := range lines {
		if !taken[i+1] {
			rest.WriteString(l)
		}
	}
	out := map[string]string{"m_" + name: rest.String()}
	head := "package " + f.Name.Name + "\n\n"
	if i := strings.Index(src, "// PKGPATH:"); i >= 0 {
		head = src[i:i+strings.IndexByte(src[i:], '\n')+1] + head
	}
	for i, p := range parts {
		at := "a" // before the rest, or after it
		if backwards == (i%2 == 0) {
			at = "z"
		}
		out[fmt.Sprintf("%s%02d_%s", at, i, name)] = head + imports(f) + p
	}
	for n, text := range out {
		if text, err = onlyUsed(text); err != nil {
			return nil, err
		}
		out[n] = text
	}
	return out, nil
}

func imports(f *ast.File) string {
	var b strings.Builder
	for _, im := range f.Imports {
		name := ""
		if im.Name != nil {
			name = im.Name.Name + " "
		}
		fmt.Fprintf(&b, "import %s%s\n", name, im.Path.Value)
	}
	return b.String() + "\n"
}

// importName is what im is called in its file: its alias, or its folder's name.
func importName(im *ast.ImportSpec) string {
	if im.Name != nil {
		return im.Name.Name
	}
	path, _ := strconv.Unquote(im.Path.Value)
	parts := strings.Split(path, "/")
	if last := parts[len(parts)-1]; len(parts) > 1 && len(last) > 1 && last[0] == 'v' && last[1] >= '0' && last[1] <= '9' {
		parts = parts[:len(parts)-1]
	}
	return parts[len(parts)-1]
}

// onlyUsed blanks the imports text does not use, and keeps every line.
func onlyUsed(text string) (string, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "x.gno", text, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return "", err
	}
	used := map[string]bool{}
	ast.Inspect(f, func(n ast.Node) bool {
		if s, ok := n.(*ast.SelectorExpr); ok {
			if id, ok := s.X.(*ast.Ident); ok {
				used[id.Name] = true
			}
		}
		return true
	})
	b := []byte(text)
	for _, im := range f.Imports {
		name := importName(im)
		if used[name] || name == "_" || name == "." {
			continue
		}
		from, to := fset.Position(im.Pos()).Offset, fset.Position(im.End()).Offset
		if !strings.Contains(text[:from], "import (") || strings.HasSuffix(strings.TrimRight(text[:from], " "), "import") {
			from = strings.LastIndex(text[:from], "import")
		}
		for i := from; i < to; i++ {
			b[i] = ' '
		}
	}
	return string(b), nil
}

type stopped struct {
	refused       bool
	forgets, owns int
	why           string
}

// equalCase is one package of the ledger: its files, beside the realms and the
// libraries it imports.
type equalCase struct {
	name   string
	files  map[string]string // with gnomod.toml
	others map[string]string // the other realms of its folder
	libs   string
}

func equalCases(t *testing.T) []equalCase {
	read := func(pat string) map[string]string {
		out := map[string]string{}
		names, _ := filepath.Glob(pat)
		for _, n := range names {
			if strings.HasSuffix(n, "_test.gno") || strings.HasSuffix(n, "_filetest.gno") {
				continue
			}
			b, err := os.ReadFile(n)
			if err != nil {
				t.Fatal(err)
			}
			out[filepath.Base(n)] = string(b)
		}
		return out
	}
	dirs, _ := filepath.Glob("fp/*")
	if list := os.Getenv("EQUAL_DIRS"); list != "" { // a file of other folders like those of fp/
		b, err := os.ReadFile(list)
		if err != nil {
			t.Fatal(err)
		}
		dirs = strings.Fields(string(b))
	}
	var out []equalCase
	for _, dir := range dirs {
		if only := os.Getenv("EQUAL_ONLY"); only != "" && !strings.Contains(dir, only) {
			continue
		}
		realms := read(filepath.Join(dir, "realms", "*.gno"))
		for n, src := range realms {
			c := equalCase{name: dir + "/" + n, files: map[string]string{n: src}, others: maps.Clone(realms)}
			delete(c.others, n)
			if c.libs, _ = filepath.Abs(filepath.Join(dir, "realms", "p")); !isDir(c.libs) {
				c.libs = ""
			}
			out = append(out, c)
		}
		if _, err := os.Stat(filepath.Join(dir, "witness.gno")); err == nil {
			c := equalCase{name: dir, files: read(filepath.Join(dir, "*.gno"))}
			maps.Copy(c.files, read(filepath.Join(dir, "gnomod.toml")))
			out = append(out, c)
		}
	}
	return out
}

func isDir(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

// write puts files at the folder at, beside the libraries c imports.
func (c equalCase) write(t *testing.T, at string, files map[string]string) (paths []string) {
	if err := os.MkdirAll(at, 0o755); err != nil {
		t.Fatal(err)
	}
	if c.libs != "" {
		if err := os.Symlink(c.libs, filepath.Join(at, "p")); err != nil {
			t.Fatal(err)
		}
	}
	for _, n := range slices.Sorted(maps.Keys(files)) {
		if err := os.WriteFile(filepath.Join(at, n), []byte(files[n]), 0o644); err != nil {
			t.Fatal(err)
		}
		if strings.HasSuffix(n, ".gno") {
			paths = append(paths, filepath.Join(at, n))
		}
	}
	return paths
}

// outcome translates files as the package of c.
func (c equalCase) outcome(t *testing.T, files map[string]string) (stopped, error) {
	dir := t.TempDir()
	defer func() { realmFiles, realmFileSet = map[string]string{}, map[string]bool{} }()
	if len(c.others) > 0 {
		c.write(t, filepath.Join(dir, "others"), c.others)
		if _, err := loadRealms(filepath.Join(dir, "others")); err != nil {
			t.Fatal(err)
		}
	}
	vpr, tr, err := translatePackage(c.write(t, filepath.Join(dir, "it"), files), false)
	if err != nil {
		return stopped{}, err
	}
	s := stopped{len(tr.refusals()) > 0, strings.Count(vpr, "not given back"), strings.Count(vpr, "ClosureOwn"), ""}
	if s.refused {
		s.why = tr.refusals()[0]
	}
	return s, nil
}

// TestEqualCode: each closed wrong proof stays closed when its code is written
// another way that means the same: in brackets, or a file for each function.
func TestEqualCode(t *testing.T) {
	ways := map[string]func(name, src string) (map[string]string, error){
		"brackets": func(name, src string) (map[string]string, error) {
			b, err := bracketed(src)
			if err == nil {
				_, err = format.Source([]byte(b))
			}
			return map[string]string{name: b}, err
		},
		"a file each":            func(name, src string) (map[string]string, error) { return scattered(name, src, false) },
		"a file each, backwards": func(name, src string) (map[string]string, error) { return scattered(name, src, true) },
	}
	tried := 0
	for _, c := range equalCases(t) {
		was, err := c.outcome(t, c.files)
		if err != nil {
			continue // it was no package
		}
		for way, as := range ways {
			files := map[string]string{}
			for n, src := range c.files {
				if !strings.HasSuffix(n, ".gno") {
					files[n] = src
					continue
				}
				other, err := as(n, src)
				if err != nil {
					t.Errorf("%s, %s: %v", c.name, way, err)
				}
				maps.Copy(files, other)
			}
			now, err := c.outcome(t, files)
			tried++
			if err != nil || now.refused {
				continue
			}
			if was.refused || now.forgets < was.forgets || now.owns < was.owns {
				t.Errorf("%s, %s: not refused, forgets %d/%d; as written: refused %v, forgets %d/%d %s", c.name, way,
					now.forgets, now.owns, was.refused, was.forgets, was.owns, was.why)
			}
		}
	}
	if tried < 1300 && os.Getenv("EQUAL_ONLY") == "" {
		t.Errorf("only %d rewritten packages", tried)
	}
}
