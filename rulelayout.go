package main

// Where a rule stands decides what it is about: at the left margin it is the
// package's, indented it belongs to the statement below. So a rule line must
// stand where gofmt puts it, and text right under one must not look like its
// rest. These checks read the file before its wrapped rules are joined.

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// unreadRules names every rule line of a source file, as written, that nothing
// reads or that is read for something else than it stands at.
func unreadRules(src []byte) []string {
	lines := strings.Split(string(src), "\n")
	spaceAfterSlashes(lines)
	text := strings.Join(lines, "\n")
	out := detachedSpecs(text)
	seen := map[int]bool{}
	for _, m := range out {
		seen[leadingLine(m)] = true
	}
	for _, m := range append(movedRules(text), looseRests(text)...) {
		if n := leadingLine(m); !seen[n] {
			seen[n] = true
			out = append(out, m)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return leadingLine(out[i]) < leadingLine(out[j]) })
	return out
}

// ruleComments are the `// @` comments of src that stand alone on their line.
func ruleComments(src string) (at []token.Position, ok bool) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "", src, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return nil, false
	}
	lines := strings.Split(src, "\n")
	for _, c := range comments(f) {
		p := fset.PositionFor(c.Pos(), false)
		if strings.HasPrefix(c.Text, "// @") && strings.HasPrefix(strings.TrimSpace(lines[p.Line-1]), "//") {
			at = append(at, p)
		}
	}
	return at, true
}

func comments(f *ast.File) (out []*ast.Comment) {
	for _, g := range f.Comments {
		out = append(out, g.List...)
	}
	return out
}

// movedRules refuses a rule line that gofmt would move to or from the margin.
func movedRules(src string) (out []string) {
	was, ok := ruleComments(src)
	tidy, err := format.Source([]byte(src))
	if !ok || err != nil || len(was) == 0 || bytes.Equal(tidy, []byte(src)) {
		return nil // translation reports what does not parse
	}
	now, _ := ruleComments(string(tidy))
	lines := strings.Split(src, "\n")
	for i, p := range was {
		if len(now) != len(was) {
			return []string{fmt.Sprintf("%d: unsupported: gofmt changes which comments of this file are contract lines: run it, and look at them again", p.Line)}
		}
		if (p.Column == 1) != (now[i].Column == 1) {
			to := "indents it, and then it is about the statement below"
			if now[i].Column == 1 {
				to = "puts it at the left margin, and then it is about the declaration or the package"
			}
			out = append(out, fmt.Sprintf("%d: unsupported: the contract line `%s` does not stand where gofmt puts it: gofmt %s", p.Line, strings.TrimSpace(lines[p.Line-1]), to))
		}
	}
	return out
}

// looseRests refuses a plain comment line that reads as the rest of the rule
// above it: one right under it that begins with a sign, or one further down in
// the same comment that begins with a sign no list of notes begins with.
func looseRests(src string) (out []string) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "", src, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return nil
	}
	for _, g := range f.Comments {
		rule, last := false, 0
		for _, c := range g.List {
			line := fset.PositionFor(c.Pos(), false).Line
			if strings.HasPrefix(c.Text, "// @") {
				if last = line; specClauseText(c.Text) != "" {
					rule = opensAny(specClauseText(c.Text), firstWords) || !mention(c.Text)
				}
				continue
			}
			if strings.HasPrefix(c.Text, "/*@") {
				continue
			}
			text, slashes := strings.CutPrefix(c.Text, "//")
			if !slashes {
				text = strings.TrimSuffix(strings.TrimPrefix(c.Text, "/*"), "*/")
			}
			text = strings.TrimSpace(text)
			inside, at := strings.CutPrefix(text, "@")
			r, _ := utf8.DecodeRuneInString(strings.TrimSpace(inside))
			if !slashes && at && r != utf8.RuneError && !unicode.IsLetter(r) && r != '@' {
				out = append(out, fmt.Sprintf("%d: unsupported: `%s` is not read as part of a contract: write `// @ ` or `/*@ … @*/`", line, strings.ReplaceAll(c.Text, "\n", " ")))
				continue
			}
			if !rule || text == "" || strings.HasPrefix(text, "//") {
				continue
			}
			if line == last+1 && !unicode.IsLetter(r) && r != '`' && r != '"' || restSign(text) {
				out = append(out, fmt.Sprintf("%d: unsupported: the line `%s` is not read as part of the contract above it: write `// @ ` before it, or begin it with a word", line, c.Text))
			}
		}
	}
	return out
}

// restSign: text begins with a sign that only the rest of an expression begins with.
func restSign(text string) bool {
	for _, sign := range []string{"&&", "||", "==", "!=", "<", ">", "+ ", "% ", "/ "} {
		if strings.HasPrefix(text, sign) {
			return true
		}
	}
	return false
}
