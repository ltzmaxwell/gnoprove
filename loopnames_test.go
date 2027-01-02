package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/gnolang/gno/tm2/pkg/std"
)

// What the VM and Go take for two variables is refused, and by loopNames: the
// comparison with what the VM has loaded finds nothing more.
func TestNamesOfLoops(t *testing.T) {
	for src, plain := range map[string]bool{
		"x := n; for x := 0; x < 1; x++ { for x = range l { } }; return x":                                     false,
		"x := n; for x := 0; x < 1; x++ { for _, x = range l { } }; return x":                                  false,
		"for x := 0; x < 1; x++ { for x = range l { } }; return n":                                             false,
		"x := n; for x := 0; x < 1; x++ { for x := range l[x:] { return x + 1 } }; return x":                   false,
		"for x := 0; x < 1; x++ { x := 5; for x := x; x < 9; x++ { return x } }; return n":                     false,
		"for x := 0; x < 1; x++ { x := 5; for x, y := x, 1; x < 9; x++ { return x + y } }; return n":           false,
		"for n := n; n < 9; n++ { return n }; return n":                                                        false,
		"x := n; for x := 0; x < 1; x++ { type x struct{ a *x }; var p x; _ = p }; return x":                   false,
		"for x := 0; x < 1; x++ { for x := x; x < 9; x++ { return x } }; return n":                             true,
		"for x := 0; x < 1; x++ { x := x; x++; return x }; return n":                                           true,
		"for x := 0; x < 1; x++ { var x = x + 1; return x }; return n":                                         true,
		"for x := 0; x < 1; x++ { x, y := x + 1, x; return x + y }; return n":                                  true,
		"for x := 0; x < 1; x++ { for y := range l[x:] { return y + x } }; return n":                           true,
		"for x := 0; x < 1; x++ { for x := range l { return x + 1 } }; return n":                               true,
		"for x := 0; x < 1; x++ { for x, y := range l { return x + y } }; return n":                            true,
		"for x := 0; x < 1; x++ { { x := 4; n += x }; n += x }; return n":                                      true,
		"for x := 0; x < 1; x++ { if x := n; x > 0 { return x }; n += x }; return n":                           true,
		"for x := 0; x < 1; x++ { if x := x; x > 0 { return x } else { n += x }; n += x }; return n":           true,
		"for x := 0; x < 1; x++ { switch x := x + 1; x { case 1: n += x; x := 2; n += x }; n += x }; return n": true,
		"for x := 0; x < 1; x++ { p := T{x: x}; n += p.x }; return n":                                          true,
		"for x := 0; x < 1; x++ { m := map[int]int{x: x}; n += m[x] }; return n":                               true,
		"x := 0; for x = 0; x < 1; x++ { for x = range l { } }; return x":                                      true,
		"x := n; for range l { for x = range l { } }; return x":                                                true,
		"for x, y := 0, 1; x < 1; x, y = x + 1, y { l[x] = y; for l[x] = range l { } }; return n":              true,
		"for x := range l { for x := x; x < 9; x++ { return x } }; return n":                                   false,
	} {
		file := "package prog\n\ntype T struct{ x int }\n\nfunc F(n int, l []int) int {\n\t" + src + "\n}\n"
		c := checkPackage("prog.gno", []*std.MemFile{{Name: "prog.gno", Body: file}})
		if c.errs > 0 {
			t.Errorf("%s: no Go", src)
			continue
		}
		said := 0
		for _, f := range c.gofs {
			loopNames(f, c.info, func(*ast.Ident) { said++ })
		}
		why, typed := c.refusedByVM()
		if (said == 0) != plain || (why+typed == "") != plain {
			t.Errorf("%s: loopNames names %d, the VM says %q, its names %q", src, said, why, typed)
		}
	}
}

// The same in the code of a library the package uses.
func TestNamesOfLoopsInLibraries(t *testing.T) {
	for src, plain := range map[string]bool{
		"x := 0\n\tfor x := 0; x < 1; x++ {\n\t\tfor x = range l {\n\t\t}\n\t}\n\treturn x":                          false,
		"for x := 0; x < 1; x++ {\n\t\tx := 5\n\t\tfor x := x; x < 9; x++ {\n\t\t\treturn x\n\t\t}\n\t}\n\treturn 5": false,
		"x := 0\n\tfor y := 0; y < 1; y++ {\n\t\tfor x = range l {\n\t\t}\n\t}\n\treturn x":                          true,
	} {
		_, _, err := tryTempRealms(t, map[string]string{
			"p/gno.land/p/demo/q/gnomod.toml": "module = \"gno.land/p/demo/q\"\ngno = \"0.9\"\n",
			"p/gno.land/p/demo/q/q.gno":       "package q\n\nfunc F(l []int) int {\n\t" + src + "\n}\n",
			"w.gno":                           "// PKGPATH: gno.land/r/demo/w\npackage w\n\nimport \"gno.land/p/demo/q\"\n\nfunc G(l []int) int { return q.F(l) }\n",
		}, "w.gno")
		if said := err != nil && strings.Contains(err.Error(), "gno.land/p/demo/q: unsupported: a loop around a use of x declares a x too"); said == plain {
			t.Errorf("got %v for\n%s", err, src)
		}
	}
}

// Every way to declare or set an x, three deep, around uses of x: what
// loopNames lets through is to the VM what it is to Go, and little else is lost.
func TestNamesOfLoopsGrid(t *testing.T) {
	values := []string{"x", "(x + 1)", "func() int { return x }()", "(T{x: x}).x", "(map[int]int{x: x})[x]"}
	forms := []string{
		"for x := E; x < 9; x++ {\nB\n}", "for x = E; x < 9; x++ {\nB\n}", "for x, y := E, E; x < y; x, y = x+1, y {\nB\n}",
		"for x := range l[E:] {\nB\n}", "for _, x := range l[E:] {\nB\n}", "for x = range l[E:] {\nB\n}", "for _, (x) = range l[E:] {\nB\n}",
		"for l[x] = range l[E:] {\nB\n}", "for range l[E:] {\nB\n}",
		"if x := E; x > 0 {\nB\n} else {\nB\n}", "if x = E; x > 0 {\nB\n} else if x := E; x > 1 {\nB\n}",
		"switch x := E; x {\ncase E:\nB\ndefault:\nB\n}", "switch x := any(E).(type) {\ncase int:\nB\n}", "switch x := E; y := any(x).(type) {\ncase int:\nn += y\nB\n}",
		"{\nB\n}", "func(x int) {\nB\n}(E)", "func() (x int) {\nB\nreturn x\n}()", "defer func(y int) {\nB\n}(E)",
		"x := E\nB", "x, y := E, E\nn += y\nB", "var x = E\nB", "var x, y int = E, E\nn += y\nB", "var (\ny = E\nx = E\n)\nn += y\nB", "x = E\nB",
		"const x = 3\nB", "type x int\nn += int(x(1))", "p := &T{}\np.x = E\nn += p.x + p.get()\nB", "f := func(x int) int { return x }\nn += f(E)\nB",
	}
	const head = "package prog\n\ntype T struct{ x int }\n\nfunc (t *T) get() int { return t.x }\n\nvar x int\n"
	var build func(k, depth, value int) string
	build = func(k, depth, value int) string {
		if depth == 0 {
			return "n += x"
		}
		s := strings.ReplaceAll(forms[k%len(forms)], "E", values[(value+depth)%len(values)])
		return "n += x\n" + strings.ReplaceAll(s, "B", build(k/len(forms), depth-1, value)) + "\nn += x"
	}
	depth, count := 2, len(forms)*len(forms)
	if os.Getenv("LOOPNAMES_DEEP") != "" {
		depth, count = 3, count*len(forms)
	}
	var texts []string
	for k := range count {
		for i, first := range []string{"", "x := n\n"} {
			texts = append(texts, first+build(k, depth, k/len(forms)+k+i))
		}
	}
	// whole is a file of l, and of is which of l a line belongs to.
	whole := func(l []string) (file string, of func(line int) int) {
		b, starts := head, []int{}
		for i, body := range l {
			starts = append(starts, strings.Count(b, "\n")+1)
			b += fmt.Sprintf("func F%d(n int, l []int) int {\n%s\nreturn n\n}\n", i, body)
		}
		return b, func(line int) int { return sort.SearchInts(starts, line+1) - 1 }
	}
	var mu sync.Mutex
	var written, ours, same, lost int
	var wg sync.WaitGroup
	room := make(chan bool, 4)
	for part := range slices.Chunk(texts, 100) {
		wg.Add(1)
		room <- true
		go func() {
			defer func() { <-room; wg.Done() }()
			file, of := whole(part)
			fset := token.NewFileSet()
			f, err := parser.ParseFile(fset, "prog.gno", file, 0)
			if err != nil {
				t.Error(err)
				return
			}
			noGo, refused := map[int]bool{}, map[int]bool{}
			info := &types.Info{Uses: map[*ast.Ident]types.Object{}, Defs: map[*ast.Ident]types.Object{}}
			conf := types.Config{Error: func(err error) { noGo[of(fset.Position(err.(types.Error).Pos).Line)] = true }}
			_, _ = conf.Check("prog", fset, []*ast.File{f}, info)
			loopNames(f, info, func(id *ast.Ident) { refused[of(fset.Position(id.Pos()).Line)] = true })
			var fine []string
			alone := 0
			for i, body := range part {
				switch {
				case noGo[i]:
				case refused[i]:
					if one, _ := whole([]string{body}); i%7 == 0 {
						why, typed := checkPackage("prog.gno", []*std.MemFile{{Name: "prog.gno", Body: one}}).refusedByVM()
						alone++
						if why+typed == "" {
							mu.Lock()
							if lost++; lost < 20 {
								t.Logf("refused, and the same to the VM:\n%s", body)
							}
							mu.Unlock()
						}
					}
				default:
					fine = append(fine, body)
				}
			}
			stopped := 0
			for ; ; stopped++ {
				file, of := whole(fine)
				why, typed := checkPackage("prog.gno", []*std.MemFile{{Name: "prog.gno", Body: file}}).refusedByVM()
				if why+typed == "" {
					break
				}
				line := 0
				if at := regexp.MustCompile(`prog\.gno:(\d+)`).FindStringSubmatch(why + typed); at != nil {
					line, _ = strconv.Atoi(at[1])
				}
				i := of(line)
				if i < 0 {
					t.Errorf("%s%s", why, typed)
					break
				}
				if typed != "" {
					t.Errorf("let through, and yet %s:\n%s\nline: %s", typed, fine[i], strings.Split(file, "\n")[line-1])
				} else if !strings.Contains(why, "cannot change const status") {
					t.Errorf("let through, and the VM does not take it: %s:\n%s", why, fine[i])
				}
				fine = slices.Delete(fine, i, i+1)
			}
			mu.Lock()
			defer mu.Unlock()
			written, ours, same = written+len(part)-len(noGo), ours+alone, same+len(fine)
		}()
	}
	wg.Wait()
	t.Logf("%d programs are Go, %d let through, %d refused ones looked at, %d of them for nothing", written, same, ours, lost)
	if written < len(texts)/2 || same < written/4 || ours < 20 {
		t.Error("too few programs to say anything")
	}
}

// What is not Go gives an answer, not a crash.
func TestNotGoDoesNotCrash(t *testing.T) {
	for _, src := range []string{
		"func F(a int) { return a }",
		"func F(a int) int { return a, a }",
		"func F(a int) int { x := a, a; return x }",
		"var x = T{1, 2, 3}",
		"var x = T{(n): 1}",
		"var x = map[int]int{1, 2}",
		"func F() int { return G(1, 2) + G() }\n\nfunc G(a int) int { return a }",
	} {
		p := filepath.Join(t.TempDir(), "p.gno")
		if err := os.WriteFile(p, []byte("package p\n\ntype T struct{ n int }\n\n"+src+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		translatePackage([]string{p}, false)
	}
}
