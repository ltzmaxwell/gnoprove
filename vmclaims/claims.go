// Writing the claims: what the VM printed, said to be something else.
package main

import (
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"regexp"
	"strings"
)

// points are the prints of d whose arguments a claim can be about.
func points(d ast.Decl) (out []*ast.ExprStmt) {
	ast.Inspect(d, func(n ast.Node) bool {
		if es, ok := n.(*ast.ExprStmt); ok {
			if c, ok := es.X.(*ast.CallExpr); ok && len(c.Args) > 0 && c.Ellipsis == 0 {
				if id, ok := c.Fun.(*ast.Ident); ok && id.Name == "println" {
					out = append(out, es)
				}
				if se, ok := c.Fun.(*ast.SelectorExpr); ok && se.Sel.Name == "Println" {
					if id, ok := se.X.(*ast.Ident); ok && id.Name == "fmt" {
						out = append(out, es)
					}
				}
			}
		}
		return true
	})
	return
}

// helper prints each argument with its type, so the claim knows how to spell it.
const helper = `
func vt__p(i int, args ...any) {
	print("@@")
	print(i)
	for _, a := range args {
		switch v := a.(type) {
		case int:
			print("|int|"); print(v)
		case int8:
			print("|int8|"); print(v)
		case int16:
			print("|int16|"); print(v)
		case int32:
			print("|int32|"); print(v)
		case int64:
			print("|int64|"); print(v)
		case uint:
			print("|uint|"); print(v)
		case uint8:
			print("|uint8|"); print(v)
		case uint16:
			print("|uint16|"); print(v)
		case uint32:
			print("|uint32|"); print(v)
		case uint64:
			print("|uint64|"); print(v)
		case bool:
			print("|bool|"); print(v)
		case string:
			print("|string|"); print(vt__s.Quote(v))
		default:
			print("|?|"); print(v)
		}
	}
	println()
}
`

// split cuts a list "(a T),(b U)" at its top-level commas.
func split(s string) (out []string) {
	depth, from, quoted := 0, 0, false
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case quoted && c == '\\':
			i++
		case c == '"':
			quoted = !quoted
		case quoted:
		case c == '(' || c == '[' || c == '{':
			depth++
		case c == ')' || c == ']' || c == '}':
			depth--
		case c == ',' && depth == 0:
			out, from = append(out, s[from:i]), i+1
		}
	}
	if s != "" {
		out = append(out, s[from:])
	}
	return
}

var scalar = regexp.MustCompile(`^\((-?\d+|true|false|"(?:[^"\\]|\\.)*") [\w./]+\)$`)

// parts reads the VM's text for a composite value, as equations about nm.
func parts(nm, s string) (out []string) {
	s = strings.TrimSpace(s)
	if m := scalar.FindStringSubmatch(s); m != nil {
		return []string{nm + " == " + m[1]}
	}
	if strings.HasPrefix(s, "(") && strings.HasSuffix(s, ")") {
		if i := strings.Index(s, "] "); i > 0 && (strings.HasPrefix(s, "(array[") || strings.HasPrefix(s, "(slice[")) {
			s = s[1 : strings.LastIndex(s[:len(s)-1], "] ")+1]
		}
	}
	for _, p := range []string{"array[", "slice["} {
		if strings.HasPrefix(s, p) && strings.HasSuffix(s, "]") && !strings.HasPrefix(s, p+"0x") {
			els := split(s[len(p) : len(s)-1])
			out = append(out, fmt.Sprintf("len(%s) == %d", nm, len(els)))
			for i, e := range els {
				if i < 12 {
					out = append(out, parts(fmt.Sprintf("%s[%d]", nm, i), e)...)
				}
			}
		}
	}
	return
}

// test is one of the VM's own test files.
type test struct {
	text string
	fset *token.FileSet
	file *ast.File
}

var ending = regexp.MustCompile(`(?m)^// (Output|Error|Realm|TypeCheckError|Gas|Storage|Events|Preprocessed|Stacktrace|Alloc).*:`)

// read parses a test without what it expects. A file that uses fmt only to
// print a line says println instead, which the prover knows.
func read(src string) (*test, error) {
	if i := ending.FindStringIndex(src); i != nil {
		src = src[:i[0]]
	}
	if n := strings.Count(src, "fmt."); n > 0 && n == strings.Count(src, "fmt.Println(") {
		src = strings.ReplaceAll(src, "fmt.Println(", "println(")
		src = regexp.MustCompile(`(?m)^(import )?(\s*)"fmt"$`).ReplaceAllString(src, "")
	}
	t := &test{text: src, fset: token.NewFileSet()}
	var err error
	t.file, err = parser.ParseFile(t.fset, "x.gno", src, parser.ParseComments)
	return t, err
}

func (t *test) off(p token.Pos) int   { return t.fset.Position(p).Offset }
func (t *test) str(n ast.Node) string { return t.text[t.off(n.Pos()):t.off(n.End())] }

type edit struct {
	from, to int
	text     string
}

// edited is the text between two places with these edits, given in order.
func (t *test) edited(from, to int, es []edit) string {
	var b strings.Builder
	for _, e := range es {
		if e.from >= from {
			b.WriteString(t.text[from:e.from] + e.text)
			from = e.to
		}
	}
	return b.String() + t.text[from:to]
}

// asking is the test with every point printing its values with their types,
// or "" where there is none.
func (t *test) asking() string {
	var es []edit
	for _, d := range t.file.Decls {
		for _, p := range points(d) {
			c := p.X.(*ast.CallExpr)
			es = append(es, edit{t.off(c.Fun.Pos()), t.off(c.Lparen) + 1, fmt.Sprintf("vt__p(%d, ", len(es))})
		}
	}
	if len(es) == 0 {
		return ""
	}
	at := t.off(t.file.Name.End())
	es = append([]edit{{at, at, "; import vt__s \"strconv\""}}, es...)
	out := t.edited(0, len(t.text), es) + helper
	if strings.Contains(t.text, "fmt.Println") {
		out += "\nvar _ = fmt.Println\n"
	}
	return out
}

// printed reads what the first run of each point printed: type, value, type…
func printed(out string) map[int][]string {
	vals := map[int][]string{}
	for l := range strings.Lines(out) {
		_, l, ok := strings.Cut(strings.TrimRight(l, "\n"), "@@")
		n, rest, more := strings.Cut(l, "|")
		var k int
		if _, err := fmt.Sscan(n, &k); ok && more && err == nil && vals[k] == nil {
			vals[k] = strings.Split(rest, "|")
		}
	}
	return vals
}

// claims is the test with two more functions per point: NAME_vnK, a copy of
// the function that asserts the values of point K are not what the VM printed,
// and NAME_vpK, that they are. With alone, just the function of that ending.
func (t *test) claims(vals map[int][]string, alone string) (string, int) {
	var b strings.Builder
	b.WriteString(t.text)
	k, n := -1, 0
	for _, d := range t.file.Decls {
		fd, ok := d.(*ast.FuncDecl)
		for _, p := range points(d) {
			k++
			v, c := vals[k], p.X.(*ast.CallExpr)
			if !ok || len(v) != 2*len(c.Args) {
				continue
			}
			var names, args, eqs []string
			for i, a := range c.Args {
				if id, ok := a.(*ast.Ident); ok && id.Name == "nil" {
					continue
				}
				nm := fmt.Sprintf("vt%d_%d", k, i)
				names, args = append(names, nm), append(args, t.str(a))
				if v[2*i] != "?" {
					eqs = append(eqs, nm+" == "+v[2*i+1])
				} else {
					eqs = append(eqs, parts(nm, v[2*i+1])...)
				}
			}
			if len(eqs) == 0 {
				continue
			}
			n++
			said := strings.Join(eqs, " && ")
			for _, c := range [][2]string{{"n", "!(" + said + ")"}, {"p", said}} {
				ending := fmt.Sprintf("_v%s%d", c[0], k)
				if alone != "" && ending != alone {
					continue
				}
				list, end := strings.Join(names, ", "), t.off(fd.Name.End())
				body := fmt.Sprintf("%s := %s\nprintln(%s)\n// @ assert %s\n_ = %s\n", list, strings.Join(args, ", "), list, c[1], names[0])
				fmt.Fprintf(&b, "\n%s\n", t.edited(t.off(fd.Pos()), t.off(fd.End()),
					[]edit{{end, end, ending}, {t.off(p.Pos()), t.off(p.End()), body}}))
			}
		}
	}
	out := b.String()
	if nice, err := format.Source([]byte(out)); err == nil {
		out = string(nice)
	}
	return out, n
}
