package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// annotationLines is the one rule for which `// @` lines belong to the code at
// line (1-based): their 0-based indices, nearest first. Plain comments between
// them do not end the block, so a doc comment may sit below a contract; a
// blank line above such a comment does.
func annotationLines(lines []string, line int) []int {
	var out []int
	plain := false
	for i := line - 2; i >= 0 && i < len(lines); i-- {
		text := strings.TrimSpace(lines[i])
		switch {
		case text == "":
			if plain {
				return out
			}
		case strings.HasPrefix(text, "// @"):
			out = append(out, i)
		case strings.HasPrefix(text, "// // @"), strings.HasPrefix(text, "// //@"):
			// a clause commented out
		case strings.HasPrefix(text, "//"):
			plain = true
		default:
			return out
		}
	}
	return out
}

// blockSpec finds a contract line in a /* */ comment, which nothing reads.
// `/*@ ` is read elsewhere. A lone @ opens a contract on the lines below it.
func blockSpec(comment string) (line int, found bool) {
	if !strings.HasPrefix(comment, "/*") || strings.HasPrefix(comment, "/*@") {
		return 0, false
	}
	marked := strings.HasSuffix(comment, "@*/")
	for i, text := range strings.Split(strings.TrimSuffix(comment[2:], "*/"), "\n") {
		clause, at := afterSigns(text)
		marked = marked || at && clause == ""
		if at && (readsAsSpec(clause) || strings.Contains(text, "@ ") && clause != "") ||
			marked && saysContract(clause) {
			return i, true
		}
	}
	return 0, false
}

// signSpec is the clause of a // comment that has other signs before its @:
// `// - @ ensures x`. One commented out, `// // @`, is meant not to be read.
func signSpec(comment string) string {
	text, ok := strings.CutPrefix(comment, "//")
	if !ok || strings.HasPrefix(strings.TrimSpace(text), "@") || strings.HasPrefix(strings.TrimSpace(text), "//") {
		return ""
	}
	if clause, at := afterSigns(text); at && readsAsSpec(clause) {
		return clause
	}
	return ""
}

// buriedSpec is the contract that stands after other text on a comment's line,
// "F gives two. @ ensures x", or "". In quotes it is a mention.
func buriedSpec(text string) string {
	for i := 0; i < len(text); i++ {
		switch c := text[i]; {
		case c == '`' || c == '"':
			if n := strings.IndexByte(text[i+1:], c); n >= 0 {
				i += n + 1
			}
		case c == '@':
			clause := strings.TrimSpace(text[i+1:])
			word := strings.ToLower(reFirstWord.FindString(clause))
			if before, _ := utf8.DecodeLastRuneInString(text[:i]); before == '\'' || unicode.IsLetter(before) || unicode.IsDigit(before) {
				continue // '@', or an address
			}
			marked := strings.HasSuffix(text[:i], "// ") || strings.HasSuffix(text[:i], "//") || strings.HasSuffix(text[:i], "/*") && strings.Trim(text[:i], "/* ") != "" && !strings.HasPrefix(clause, "...")
			if saysContract(word) || saysContract(word+"s") || slices.Contains([]string{"nopanic", "assert", "assume"}, word) ||
				marked && (!mention("// @"+text[i+1:]) && clause != "" && !unicode.IsLetter(rune(clause[0])) || opensAny(clause, firstWords) || reGhostSet.MatchString(clause)) {
				return clause
			}
		}
	}
	return ""
}

// buriedIn is buriedSpec of the first line of a comment that has one. What is
// commented out, `// // @`, is meant not to be read.
func buriedIn(comment string) (clause string, line int) {
	if strings.HasPrefix(comment, "/*@") || strings.HasPrefix(strings.TrimSpace(comment[2:]), "//") {
		return "", 0
	}
	text := strings.TrimLeft(comment[2:], " \t")
	if strings.HasPrefix(comment, "//") {
		text = strings.TrimPrefix(text, "@")
	}
	for i, l := range strings.Split(strings.TrimSuffix(text, "*/"), "\n") {
		if clause = buriedSpec(l); clause != "" {
			return clause, i
		}
	}
	return "", 0
}

// saysContract: clause begins with a word that little but a contract begins with.
func saysContract(clause string) bool {
	return slices.Contains([]string{"requires", "ensures", "preserves", "invariant", "decreases"}, reFirstWord.FindString(clause))
}

func readsAsSpec(clause string) bool {
	return meantAsClause(clause, []string{"use"}) || unreadClause(clause) != ""
}

// afterSigns is what follows the signs a comment line begins with, and whether
// an @ is the last of them. A quoted line is a mention of a contract.
func afterSigns(text string) (rest string, at bool) {
	rest = strings.TrimLeftFunc(text, func(r rune) bool {
		if r != '@' && (unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune("_`'\"", r)) {
			return false
		}
		if !unicode.IsSpace(r) {
			at = r == '@'
		}
		return true
	})
	return strings.TrimSpace(rest), at
}

// gluedSpecRe is a clause keyword with a sign right after it: `ensures(x > 0)`.
var gluedSpecRe = regexp.MustCompile(`^(requires|ensures|preserves|invariant|rule|noreentry|nopanic|decreases|pure|raw|fold|unfold|assert|assume|inhale|exhale|after|slot|label)[^\w\s]`)

// unreadClause says why a contract line, or the end of one, would be dropped.
func unreadClause(clause string) string {
	if m := gluedSpecRe.FindStringSubmatch(clause); m != nil {
		return fmt.Sprintf("unsupported: the contract line `%s` is not read: write a space after `%s`", clause, m[1])
	}
	note, ends := strings.CutPrefix(clause, stripComments(clause))
	note = strings.TrimLeft(note, " \t/*")
	if _, second, two := strings.Cut(clause, "// @"); two && opensClause(strings.TrimSpace(second)) {
		note = strings.TrimSpace(second)
	} else if !ends || !saysContract(note) {
		return ""
	}
	return fmt.Sprintf("unsupported: the contract `%s` on the same line is read as a note: put it on a line of its own", strings.TrimSpace(strings.TrimSuffix(note, "*/")))
}

// firstWords open a contract line besides opensClause's and fileKeyword's: the
// file's, and those of Viper statements that stand on their own.
var firstWords = []string{"use", "if", "var"}

// unknownFirst: the contract that begins at lines[i] opens with no word of the
// language, and would be read as a note. `// @alice` is one, unless it is a
// clause's word in another case.
func unknownFirst(lines []string, i int) string {
	text := strings.TrimSpace(lines[i])
	clause := specClauseText(text)
	if next, ok := strings.CutPrefix(strings.TrimSpace(strings.Join(lines[i+1:min(i+2, len(lines))], "")), "//"); ok && clause == "" && saysContract(strings.TrimSpace(next)) {
		return fmt.Sprintf("unsupported: the contract line `%s` is not read: write `// @ ` before it, on the same line", strings.TrimSpace(next))
	}
	if opensAny(clause, firstWords) || reGhostSet.MatchString(clause) || len(annotationLines(lines, i+1)) > 0 {
		return ""
	}
	if mention(text) && !meantAsClause(clause, firstWords) {
		return ""
	}
	return fmt.Sprintf("unsupported: the contract line `%s` is not read: no contract line begins with `%s`", clause, strings.Fields(clause + " ")[0])
}

// mention: the text of a comment that begins with an @ names somebody,
// `// @alice`, or is a line of a patch, `// @@ -2,9 +2,9 @@`.
func mention(text string) bool {
	r, n := utf8.DecodeRuneInString(strings.TrimPrefix(text, "// @"))
	return n == 0 || r == '@' || r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r)
}

// restOfRule: a comment line with no @ that begins with a sign between two rules,
// so that it reads as the rest of the contract line above it.
func restOfRule(text string) bool {
	text, ok := strings.CutPrefix(text, "//")
	text = strings.TrimSpace(text)
	return ok && slices.ContainsFunc([]string{"&&", "||", "==>", "<==>"}, func(sign string) bool { return strings.HasPrefix(text, sign) })
}

// opensAny: clause opens a contract line, or begins with one of also.
func opensAny(clause string, also []string) bool {
	return opensClause(clause) || fileKeyword(clause) || slices.Contains(also, reFirstWord.FindString(clause))
}

// meantAsClause is opensAny for a word in another case, or without its last s.
func meantAsClause(clause string, also []string) bool {
	word := reFirstWord.FindString(clause)
	low, rest := strings.ToLower(word), clause[len(word):]
	return opensAny(clause, also) || opensAny(low+rest, also) || opensAny(low+"s"+rest, also)
}

// reGhostSet is `g := g + 1`, a statement printed on PREMISES.
var reGhostSet = regexp.MustCompile(`^\w+\s*:=`)

var reFirstWord = regexp.MustCompile(`^\w*`)

// stmtClauses begin a clause of a statement: no function's contract holds one.
var stmtClauses = []string{"fold", "unfold", "assert", "assume", "inhale", "exhale", "after", "label", "raw", "invariant"}

// crowded refuses two loops, or under a contract line two statements, that begin
// on one line of src: a contract is about a line, so nothing says which it means.
func crowded(src string) (out []string) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "x.go", src, parser.SkipObjectResolution)
	if err != nil {
		return nil
	}
	at := func(p token.Pos) int { return fset.PositionFor(p, false).Line }
	lines := strings.Split(src, "\n")
	begins, loops, heads := map[int]int{}, map[int]int{}, map[int]bool{}
	var lits []*ast.FuncLit // those that begin no loop on their first line: a rule above is never read in them there
	list := func(stmts []ast.Stmt) {
		for _, s := range stmts {
			if !slices.ContainsFunc(lits, func(l *ast.FuncLit) bool {
				return l.Pos() <= s.Pos() && s.Pos() < l.End() && at(l.Body.Lbrace) == at(s.Pos())
			}) {
				begins[at(s.Pos())]++
			}
		}
	}
	ast.Inspect(f, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.FuncDecl:
			heads[at(x.Type.Func)] = true
		case *ast.FuncLit:
			loop := false
			ast.Inspect(x.Body, func(n ast.Node) bool {
				switch n.(type) {
				case *ast.ForStmt, *ast.RangeStmt:
					loop = loop || at(n.Pos()) == at(x.Body.Lbrace)
				default:
					unlisted(n, kLoops) // only a loop matters
				}
				return true
			})
			if !loop {
				lits = append(lits, x)
			}
		case *ast.BlockStmt:
			list(x.List)
			if at(x.Lbrace) < at(x.Rbrace) {
				begins[at(x.Rbrace)]++ // the lines above a } are read at the end of its block
			}
		case *ast.CaseClause:
			list(x.Body)
		case *ast.ForStmt, *ast.RangeStmt:
			loops[at(x.Pos())]++
		default:
			unlisted(x, kLoops) // holds no list of statements and begins no loop
		}
		return true
	})
	for line := range lines {
		line++
		ruled := begins[line] > 1 && slices.ContainsFunc(annotationLines(lines, line), func(i int) bool {
			c := specClauseText(lines[i])
			return slices.Contains(stmtClauses, reFirstWord.FindString(c)) || !heads[line] && opensClause(c)
		})
		if ruled || loops[line] > 1 {
			out = append(out, fmt.Sprintf("%d: unsupported: two statements begin on this line, and a contract is about a line: put each on a line of its own", line))
		}
	}
	return out
}

// detachedSpecs names every contract line of a file that nothing reads: one
// attached to no function, statement or slot, one after code on its line, or
// one in a /* */ comment. Dropped, it would leave a proof of less than is read.
func detachedSpecs(src string) []string {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "", src, parser.ParseComments)
	if err != nil {
		return nil // translation reports it
	}
	lines := strings.Split(src, "\n")
	at := func(p token.Pos) int { return fset.PositionFor(p, false).Line }
	claimed := map[int]bool{}
	rests := fileRuleRests(lines)
	for i := range rests {
		claimed[i] = true
	}
	claim := func(line int, only string) {
		for _, i := range annotationLines(lines, line) {
			if only == "" || strings.HasPrefix(specClauseText(lines[i]), only) {
				claimed[i] = true
			}
		}
	}
	// `nopanic` is read above a function only.
	claimStmt := func(line int) {
		for _, i := range annotationLines(lines, line) {
			if _, np := cutSpecKW(specClauseText(lines[i]), "nopanic"); !np {
				claimed[i] = true
			}
		}
	}
	// A one-line literal's own statement does not own the lines above it: they
	// read as the literal's contract, which nothing checks.
	litLine := map[*ast.BlockStmt]int{}
	block := func(list []ast.Stmt, after int) {
		for _, s := range list {
			if _, ok := s.(*ast.CaseClause); ok {
				continue // nothing reads the lines above a `case`
			}
			for { // the lines are read above the statement, not above its label
				l, ok := s.(*ast.LabeledStmt)
				if !ok {
					break
				}
				s = l.Stmt
			}
			if br, ok := s.(*ast.BranchStmt); ok && br.Tok == token.FALLTHROUGH {
				continue // it is not a statement of the model, so nothing is put above it
			}
			if at(s.Pos()) > after {
				claimStmt(at(s.Pos()))
			}
		}
	}
	var out []string
	last := 0
	for _, d := range f.Decls { // contracts belong to a line, so to both
		if fd, ok := d.(*ast.FuncDecl); ok && at(fd.Pos()) == last {
			out = append(out, fmt.Sprintf("%d: unsupported: the function %s begins on the line where another declaration ends: put it on a line of its own", last, fd.Name.Name))
		}
		last = at(d.End())
	}
	inFunc := false
	ast.Inspect(f, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.FuncDecl:
			inFunc = true
			claim(at(x.Pos()), "")
			claim(at(x.Type.Func), "")
		case *ast.FuncLit:
			litLine[x.Body] = at(x.Body.Lbrace)
			return inFunc // nothing reads a contract in a package variable's literal
		case *ast.BlockStmt:
			block(x.List, litLine[x])
			if at(x.Rbrace) > litLine[x] {
				claimStmt(at(x.Rbrace))
			}
		case *ast.CaseClause:
			block(x.Body, 0)
		case *ast.GenDecl:
			inFunc = inFunc && x.Pos() > f.Decls[declAt(f, x.Pos())].Pos()
		default:
			unlisted(x, 0) // no list of statements, so no line a rule can stand above
		}
		return true
	})
	for _, n := range slotPlaces(f) {
		claim(at(n.Pos()), "slot ")
	}
	ast.Inspect(f, func(n ast.Node) bool {
		if x, ok := n.(*ast.BasicLit); ok && x.Kind == token.STRING {
			for i := at(x.Pos()); i < at(x.End()); i++ { // the lines after its first
				clause, spec := strings.CutPrefix(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(lines[i]), "//")), "@")
				if clause = strings.TrimSpace(clause); claimed[i] || spec && (readsAsSpec(clause) || opensAny(clause, firstWords)) {
					out = append(out, fmt.Sprintf("%d: unsupported: the line `%s` is text of a string but reads as a contract line: put other text before its `//`", i+1, strings.TrimSpace(lines[i])))
				}
			}
		}
		return true
	})
	for _, g := range f.Comments {
		for _, c := range g.List {
			line := at(c.Pos())
			if w := oddName(c.Text); w != "" {
				out = append(out, fmt.Sprintf("%d: unsupported: the name `%s` in a contract, because it holds letters other than a-z, A-Z, 0-9 and _: rename it", line, w))
				continue
			}
			if w := oddSign(c.Text); w != "" && (strings.HasPrefix(c.Text, "// @") || strings.HasPrefix(c.Text, "/*@")) {
				out = append(out, fmt.Sprintf("%d: %s", line, oddSignMsg(w)))
				continue
			}
			if i, ok := blockSpec(c.Text); ok {
				out = append(out, fmt.Sprintf("%d: unsupported: this contract is in a `/* */` comment, which is not read: write it as `// @` lines", line+i))
				continue
			}
			if clause, ok := lookalikeSpec(c.Text); ok {
				out = append(out, fmt.Sprintf("%d: unsupported: this comment reads as the contract line `%s` but is not one: a third slash, a wide or a hidden character stands where `// @ ` belongs", line, clause))
				continue
			}
			if clause := signSpec(c.Text); clause != "" {
				out = append(out, fmt.Sprintf("%d: unsupported: the contract line `%s` is not read: other signs stand before its `@`, so write it as `// @ `", line, clause))
				continue
			}
			buried, i := buriedIn(c.Text)
			if buried != "" {
				buried = fmt.Sprintf("%d: unsupported: the contract `%s` is not read: other text stands before it, so give it a `// @ ` line of its own, or put it in quotes", line+i, buried)
			}
			if !strings.HasPrefix(c.Text, "// @") {
				if buried != "" {
					out = append(out, buried)
				} else if line >= 2 && restOfRule(strings.TrimSpace(lines[line-1])) && strings.HasPrefix(strings.TrimSpace(lines[line-2]), "// @") {
					out = append(out, fmt.Sprintf("%d: unsupported: the line `%s` is not read as part of the contract above it: write `// @ ` before it", line, strings.TrimSpace(c.Text)))
				}
				continue
			}
			clause, text := specClauseText(c.Text), lines[line-1]
			if msg := unreadClause(clause); msg != "" {
				out = append(out, fmt.Sprintf("%d: %s", line, msg))
				continue
			}
			if buried != "" {
				out = append(out, buried)
				continue
			}
			if msg := unknownFirst(lines, line-1); msg != "" && strings.HasPrefix(strings.TrimSpace(text), "// @") {
				out = append(out, fmt.Sprintf("%d: %s", line, msg))
				continue
			}
			if head := marginRuleAbove(lines, line-1); head >= 0 && rests[line-1] != head {
				out = append(out, fmt.Sprintf("%d: unsupported: the contract line `%s` is not read as the rest of line %d: put it at the left margin, with nothing but comments between", line, clause, head+1))
				continue
			}
			if claimed[line-1] {
				continue
			}
			// A mention (`// @alice`) is prose, unless it continues a clause.
			own := strings.HasPrefix(strings.TrimSpace(text), "// @")
			above := own && line >= 2 && strings.HasPrefix(strings.TrimSpace(lines[line-2]), "// @")
			if !opensAny(clause, firstWords) && !reGhostSet.MatchString(clause) && !above && (own || mention(c.Text)) {
				continue
			}
			if !own {
				out = append(out, fmt.Sprintf("%d: the contract line `%s` follows code on its line, where it is not read: put it on its own line above", line, clause))
				continue
			}
			if _, use := parseUse(clause); use {
				continue
			}
			if !strings.HasPrefix(text, " ") && !strings.HasPrefix(text, "\t") && fileClause(clause) {
				continue
			}
			if strings.HasPrefix(clause, "slot ") {
				out = append(out, fmt.Sprintf("%d: the line `%s` is attached to nothing: a slot is a package variable or a field of a struct type declared at the top level", line, clause))
				continue
			}
			out = append(out, fmt.Sprintf("%d: the contract line `%s` is attached to nothing: put it directly above the function or statement it is about", line, clause))
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return leadingLine(out[i]) < leadingLine(out[j]) })
	return out
}

// marginRuleAbove is the margin-level rule that lines[i] goes on by the look of
// it, or -1.
func marginRuleAbove(lines []string, i int) int {
	goesOn := func(clause string) bool {
		return !opensAny(clause, firstWords) && !reGhostSet.MatchString(clause)
	}
	if clause := specClauseText(lines[i]); clause == "" || !goesOn(clause) || !strings.HasPrefix(strings.TrimSpace(lines[i]), "// @") {
		return -1
	}
	for _, j := range annotationLines(lines, i+1) {
		if clause := specClauseText(lines[j]); !goesOn(clause) {
			if fileClause(clause) && strings.HasPrefix(lines[j], "// @") {
				return j
			}
			return -1
		}
	}
	return -1
}

// oddName is a name outside plain letters in the contract text of a comment, or
// "": contracts are matched as text in places that know plain letters only.
func oddName(comment string) string {
	src, ok := strings.CutPrefix(comment, "// @")
	if !ok {
		if src, ok = strings.CutPrefix(comment, "/*@"); !ok {
			return ""
		}
	}
	return oddWord(src)
}

func oddWord(src string) string {
	for _, tok := range specTokens(src) {
		if tok.tok == token.IDENT && strings.ContainsFunc(tok.lit, func(r rune) bool { return r > unicode.MaxASCII }) {
			return tok.lit
		}
	}
	return ""
}

// oddSign is a blank other than a space and a tab, or a sign that leaves no
// mark, outside the strings of a contract, or "": each reader of contracts has
// its own idea of what a blank is, so a clause read by one is missed by another.
func oddSign(src string) string {
	bad := ""
	outsideStrings(src, func(s string) string {
		for _, r := range s {
			if bad == "" && r != ' ' && r != '\t' && r != '\n' && r != '\r' && (unicode.IsControl(r) || hiddenOrSpace(r)) {
				bad = fmt.Sprintf("U+%04X", r)
			}
		}
		return s
	})
	return bad
}

func oddSignMsg(w string) string {
	return "unsupported: a contract holds the sign " + w + ", which looks like a blank or like nothing: write a plain space"
}

// outsideStrings is src with do applied to each part that is in no string or
// character literal.
func outsideStrings(src string, do func(string) string) string {
	var b strings.Builder
	from := 0
	for i := 0; i < len(src); i++ {
		q := src[i]
		if q != '"' && q != '`' && q != '\'' {
			continue
		}
		end := i + 1
		for end < len(src) && src[end] != q && (q == '`' || src[end] != '\n') {
			if q != '`' && src[end] == '\\' {
				end++
			}
			end++
		}
		if end >= len(src) || src[end] != q {
			continue // a lone quote, as in don't
		}
		b.WriteString(do(src[from:i]))
		b.WriteString(src[i : end+1])
		from, i = end+1, end
	}
	b.WriteString(do(src[from:]))
	return b.String()
}

// squeezed is s with every run of blanks made to.
func squeezed(s, to string) string {
	var b strings.Builder
	was := false
	for _, r := range s {
		blank := strings.ContainsRune(" \t\r\n\f", r)
		if !blank {
			b.WriteRune(r)
		} else if !was {
			b.WriteString(to)
		}
		was = blank
	}
	return b.String()
}

// oneBlank is src with every run of blanks outside a string made one space.
func oneBlank(src string) string {
	return strings.TrimSpace(outsideStrings(src, func(s string) string { return squeezed(s, " ") }))
}

// noBlank is src without blanks outside its strings.
func noBlank(src string) string {
	return outsideStrings(src, func(s string) string { return squeezed(s, "") })
}

// slotPlaces is what findSlots reads a `// @ slot` line above.
func slotPlaces(f *ast.File) []ast.Node {
	var out []ast.Node
	for _, d := range f.Decls {
		gd, ok := d.(*ast.GenDecl)
		if !ok {
			continue
		}
		for _, s := range gd.Specs {
			switch x := s.(type) {
			case *ast.ValueSpec:
				if gd.Tok == token.VAR {
					out = append(out, x)
				}
			case *ast.TypeSpec:
				if st, ok := x.Type.(*ast.StructType); ok {
					for _, fl := range st.Fields.List {
						out = append(out, fl)
					}
				}
			default:
				unlisted(x, kAny) // an import
			}
		}
	}
	return out
}

// declAt is the index of the file's declaration holding p.
func declAt(f *ast.File, p token.Pos) int {
	return slices.IndexFunc(f.Decls, func(d ast.Decl) bool { return d.Pos() <= p && p < d.End() })
}

// joinClause continues the clause a with the line b. A note ends at its line.
func joinClause(a, b string) string {
	return strings.TrimSpace(stripComments(a) + " " + stripComments(b))
}

func specClauseText(line string) string {
	return strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "// @"))
}

// fileClause reports a clause read at the margin wherever it sits.
func fileClause(clause string) bool {
	for _, kw := range []string{"invariant ", "rule ", "noreentry "} {
		if strings.HasPrefix(clause, kw) {
			return true
		}
	}
	return false
}

// fileKeyword reports a clause that opens with the keyword of one, whether or
// not the reader takes the rest: it wants one space there.
func fileKeyword(clause string) bool {
	return slices.ContainsFunc([]string{"invariant", "rule", "noreentry"}, func(kw string) bool {
		_, ok := cutSpecKW(clause, kw)
		return ok
	})
}

func leadingLine(msg string) (n int) {
	fmt.Sscanf(msg, "%d:", &n)
	return n
}
