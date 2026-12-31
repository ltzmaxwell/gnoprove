package main

// Viper an author writes stands by itself: it neither goes on with the line
// printed above it nor closes what that line belongs to.

import (
	"slices"
	"strings"
)

// rawDeclWords start a declaration in Viper.
var rawDeclWords = []string{"function", "method", "predicate", "domain", "define", "field", "adt", "import"}

// wordsOfViper are the words of Viper text, comments and strings left out.
func wordsOfViper(text string) []string {
	return strings.FieldsFunc(stripViperComments(text), func(r rune) bool {
		return r != '$' && (r > 127 || !isWordByte(byte(r)))
	})
}

// noteRawText records an author's Viper declarations and their names: a rule of
// a used module that says one is not the rule the oracle runs.
func (t *translator) noteRawText(text string) {
	t.rawTexts = append(t.rawTexts, text)
	words := wordsOfViper(text)
	for i, kind := range words[:max(0, len(words)-1)] {
		if slices.Contains(rawDeclWords, kind) {
			if t.ownHelpers == nil {
				t.ownHelpers = map[string]bool{}
			}
			t.ownHelpers[words[i+1]] = true
		}
	}
}

// rawWholes joins raw lines that follow each other, for one may go on with the
// author's own above it: the first has them all, the others "", no raw line nil.
func rawWholes(lines []string) []*string {
	out := make([]*string, len(lines))
	var whole *string
	for i, l := range lines {
		rest, raw := cutSpecKW(l, "raw")
		switch {
		case !raw:
			whole = nil
		case whole == nil:
			whole = &rest
			out[i] = whole
		default:
			*whole += "\n" + rest
			out[i] = new(string)
		}
	}
	return out
}

// closing is the place after the ) that closes the ( code starts with, 0 when
// it starts with none or nothing closes it.
func closing(code string) int {
	depth := 0
	for i := range len(code) {
		switch code[i] {
		case '(':
			depth++
		case ')':
			depth--
		}
		if depth == 0 {
			if code[i] == ')' {
				return i + 1
			}
			return 0
		}
	}
	return 0
}

// openEnded: an if, else or while of code, which has no comments, lacks its
// braces, so it would take the statement below. A while must end the text.
func openEnded(code string) bool {
	for i := 0; i < len(code); {
		j := i
		for j < len(code) && isWordByte(code[j]) {
			j++
		}
		word, rest := code[i:j], strings.TrimSpace(code[j:])
		if word == "while" {
			return true
		}
		if word == "if" || word == "elseif" {
			rest = strings.TrimSpace(rest[closing(rest):])
		}
		if (word == "if" || word == "elseif" || word == "else") && !strings.HasPrefix(rest, "{") {
			return true
		}
		i = max(j, i+1)
	}
	return false
}

// declares is the word a raw block's first declaration starts with, past any
// annotation like @name("…").
func declares(text string) string {
	code := strings.TrimSpace(stripViperComments(text))
	for strings.HasPrefix(code, "@") {
		at := strings.TrimLeftFunc(code[1:], func(r rune) bool { return r < 128 && isWordByte(byte(r)) })
		n := closing(strings.TrimSpace(at))
		if n == 0 {
			break
		}
		code = strings.TrimSpace(strings.TrimSpace(at)[n:])
	}
	if w := wordsOfViper(code); len(w) > 0 {
		return w[0]
	}
	return ""
}

// goesOn says why a raw clause or statement does not stand by itself, "" when it does.
func goesOn(text string, clause bool) string {
	code := strings.TrimSpace(stripViperComments(text))
	if code == "" {
		return ""
	}
	first := ""
	words := wordsOfViper(text)
	if len(words) > 0 && strings.HasPrefix(code, words[0]) {
		first = words[0]
	}
	infix := []string{"in", "union", "intersection", "setminus", "subset", "else", "elseif"}
	switch {
	case clause && !slices.Contains([]string{"requires", "ensures", "invariant", "decreases"}, first):
		return "unsupported: raw text that is no requires, ensures, invariant or decreases would go on with the clause above it: write it whole on one line"
	case !clause && (first == "" && !strings.ContainsRune("{}@", rune(code[0])) || slices.Contains(infix, first)):
		return "unsupported: raw text that starts with an operator would go on with the statement above it: write it whole on one line"
	case !clause && !strings.HasSuffix(code, "}") && openEnded(code):
		return "unsupported: a raw `if` or `while` without its own braces would take the statement below it: write it whole on one line"
	}
	for _, w := range words {
		if w != "domain" && slices.Contains(rawDeclWords, w) {
			return "unsupported: a raw line that says `" + w + "` begins a declaration: write it in a /*@raw … @*/ block"
		}
	}
	return ""
}

// refuseMacros refuses an author's macro whose name the generated text also
// says: Viper would put the macro's body there, whatever the word stood for.
func (t *translator) refuseMacros(vpr string) {
	macros := map[string]bool{}
	for _, text := range t.rawTexts {
		words := wordsOfViper(text)
		for i, w := range words {
			if w == "define" && i+1 < len(words) {
				macros[words[i+1]] = true
			}
		}
	}
	if len(macros) == 0 {
		return
	}
	for _, text := range t.rawTexts {
		vpr = strings.ReplaceAll(vpr, text, " ")
	}
	for _, w := range wordsOfViper(vpr) {
		if macros[w] {
			delete(macros, w)
			t.errs = append(t.errs, "0: unsupported: the raw macro "+w+" takes a word the generated file says: rename it")
		}
	}
}
