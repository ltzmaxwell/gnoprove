package main

import (
	"fmt"
	"go/ast"
	"go/format"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// A rule in a body reads the x that the code there reads; where no x is there,
// or it has no value yet, the rule is refused. Every two of 27 ways to declare
// or set an x, with one rule at every place around them.
func TestRulesReadWhatTheCodeReads(t *testing.T) {
	forms := []string{
		"for x := 0; x < 3; x++ {\nB\n}", "for x := n; x < 9; x++ {\nB\nx++\n}", "for x, y := 0, 1; x < y; x++ {\nB\n}", "for i := 0; i < 3; i++ {\nB\n}",
		"for range l {\nB\n}", "for x := range l {\nB\n}", "for x := range l {\nB\nx++\n}", "for _, x := range l {\nB\n}", "for i, x := range l {\nn += i\nB\n}",
		"for x := range m {\nB\n}", "for _, x := range m {\nB\n}", "for x, y := range m {\nn += y\nB\n}", "for x := range \"abc\" {\nB\n}", "for _, x := range [3]int{1, 2, 3} {\nB\n}",
		"for x := 0; x < 3; x++ {\nB\np := &x\n*p += 1\n}",
		"if x := n; x > 3 {\nB\n} else {\nB\n}", "if n > 2 {\nx := 4\nn += x\nB\n}", "if n > 2 {\nB\n} else if x := n; x > 1 {\nB\n}",
		"switch x := n; x {\ncase 1:\nB\ndefault:\nB\n}", "switch {\ncase n > 1:\nx := 2\nn += x\nB\ndefault:\nB\n}",
		"x := n + 1\nn += x\nB", "var x int\nn += x\nB", "x, y := n, 1\nn += x + y\nB", "x := 7\np := &x\n*p = 4\nB",
		"f := func(x int) int {\nB\nreturn x\n}\nn += f(3)", "f := func() int {\nx := 3\nB\nreturn x\n}\nn += f()", "n++\nB",
	}
	type program struct{ with, without string } // the code's own read, or the rule alone
	var all []program
	for k := range len(forms) * len(forms) {
		// places are numbered from the front; each program has a rule at one.
		for at := 0; ; at++ {
			place, found := 0, false
			probe := func(next string, reads bool) string {
				place++
				here := place-1 == at/3
				loop := strings.HasPrefix(next, "for ")
				if !here || at%3 == 2 && !loop {
					found = found || here
					return next
				}
				found = true
				read := "n += x - 77MARK\n"
				if !reads {
					read = "n++\n"
				}
				switch at % 3 {
				case 0:
					return "// @ assert x == 77MARK\n" + read + next
				case 1:
					return read + "// @ assert x == 77MARK\n" + next
				}
				return "// @ invariant x == 77MARK\n" + strings.Replace(next, "{\n", "{\n"+read, 1)
			}
			body := func(reads bool) string {
				place = 0
				inner := forms[k/len(forms)]
				in := probe(strings.ReplaceAll(inner, "B", probe("", reads)), reads) + "\n" + probe("", reads)
				out := strings.Replace(forms[k%len(forms)], "B", in, 1)
				return probe(strings.ReplaceAll(out, "B", "n++"), reads) + "\n" + probe("", reads)
			}
			p := program{body(true), body(false)}
			if !found {
				break
			}
			if strings.Contains(p.with, "77MARK") {
				all = append(all, p)
			}
		}
	}
	const head = "package prog\n\n"
	heads := []string{"func F%d(n int, l []int, m map[string]int) int {\n%s\nreturn n\n}\n\n", "func F%d(n, x int, l []int, m map[string]int) int {\n%s\nreturn n\n}\n\n"}
	declares := regexp.MustCompile(`\bx(, y)? :=|\bx int|, x\b`)
	isGo := func(text string) error {
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, "p.go", head+text, 0)
		if err != nil {
			t.Fatalf("%v:\n%s", err, text)
		}
		_, err = (&types.Config{Importer: importer.Default()}).Check("prog", fset, []*ast.File{f}, nil)
		return err
	}
	var file strings.Builder
	file.WriteString(head)
	reads, texts := map[string]bool{}, map[string]string{}
	for i, p := range all {
		mark := fmt.Sprintf("77%05d", i)
		for h, head := range heads {
			if h == 1 && i%2 == 0 {
				continue
			}
			mark := fmt.Sprintf("%s%d", mark, h)
			text := strings.ReplaceAll(fmt.Sprintf(head, 2*i+h, p.with), "77MARK", mark)
			err := isGo(text)
			if err == nil {
				reads[mark] = true
			} else if text = strings.ReplaceAll(fmt.Sprintf(head, 2*i+h, p.without), "77MARK", mark); !strings.Contains(err.Error(), "undefined: x") || isGo(text) != nil {
				continue
			}
			texts[mark] = text
		}
	}
	marks := sortedKeys(texts)
	same, refusedRead, refusedGone := 0, 0, 0
	lost := map[string]string{}
	for len(marks) > 0 {
		part := marks[:min(120, len(marks))]
		marks = marks[len(part):]
		src := head
		for _, m := range part {
			src += texts[m]
		}
		name := filepath.Join(t.TempDir(), "prog.gno")
		out, err := format.Source([]byte(src))
		if err == nil {
			err = os.WriteFile(name, out, 0o644)
		}
		if err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{name}, false)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range part {
			rule := regexp.MustCompile(`(?m)^\s*(?:assert|invariant) (.*) == ` + m + `\b`).FindStringSubmatch(vpr)
			code := regexp.MustCompile(`([\w.]+) - ` + m + `\b`).FindStringSubmatch(vpr)
			switch {
			case rule == nil && reads[m]:
				refusedRead++
				lost[m] = strings.Join(slices.DeleteFunc(tr.refusals(), func(why string) bool { return !strings.Contains(why, m) }), "; ")
			case rule == nil:
				refusedGone++
			case !reads[m] && !declares.MatchString(texts[m]):
				// no x at all: the prover stops at the name
			case !reads[m]:
				t.Errorf("a rule reads %s where no x is:\n%s", rule[1], texts[m])
			case code == nil || code[1] != rule[1]:
				t.Errorf("the rule reads %s, the code %v:\n%s", rule[1], code, texts[m])
			default:
				same++
			}
		}
	}
	t.Logf("%d rules read what the code reads, %d refused, %d refused where no x is", same, refusedRead, refusedGone)
	if os.Getenv("RULESCOPE_LOST") != "" {
		for _, m := range sortedKeys(lost) {
			t.Logf("refused: %s\n%s", lost[m], texts[m])
		}
	}
	if same < 500 || refusedGone < 200 {
		t.Error("too few to say anything")
	}
}
