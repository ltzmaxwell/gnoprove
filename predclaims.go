package main

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
)

// predBody is one predicate with a body; the body runs to its closing brace.
var predBody = regexp.MustCompile(`\bpredicate\s+(\w+)\s*\([^)]*\)\s*\{`)

// plainOwn is a ticket for a field of a parameter, or a predicate over
// parameters: neither says anything about what a field holds.
var (
	plainOwn  = regexp.MustCompile(`\bacc\(\s*\w+\.\w+\s*(,[^()]*)?\)`)
	plainPred = regexp.MustCompile(`(?:\bacc\(\s*)?\b(\w+)\(\s*(?:\w+\s*(?:,\s*\w+\s*)*)?\)(?:\s*(,[^()]*)?\))?`)
	callsOut  = regexp.MustCompile(`\w\(`)
	fieldRead = regexp.MustCompile(`\.([A-Za-z_][\w$]*)`)
)

var (
	blockNote = regexp.MustCompile(`(?s)/\*.*?\*/`)
	dotSpace  = regexp.MustCompile(`\s*\.\s*`)
	openSpace = regexp.MustCompile(`([\w$]+)\s+\(`)
)

var specWord = map[string]bool{"requires": true, "ensures": true, "invariant": true, "if": true, "else": true}

// plainSpacing writes a Viper text the way the patterns here read it: nothing
// around a dot, and nothing between a name and its bracket.
func plainSpacing(s string) string {
	s = dotSpace.ReplaceAllString(blockNote.ReplaceAllString(s, " "), ".")
	return openSpace.ReplaceAllStringFunc(s, func(m string) string {
		w := openSpace.FindStringSubmatch(m)[1]
		if viperWords[w] && w != "acc" && w != "old" || specWord[w] {
			return m
		}
		return w + "("
	})
}

// onceNames is the Viper names of the fields set only while an object is built.
func (t *translator) onceNames() map[string]bool {
	out := map[string]bool{}
	if t.ti != nil {
		for _, f := range t.ti.once {
			out[t.qualName(f.typ)+"_"+f.fld.Name()] = true
		}
	}
	return out
}

// predClaims names the predicates of a Viper text that say more than which
// fields they own: a value, or a path through a field, not in once. Whoever
// writes the field may make that false. A holder of such a one says it too.
func predClaims(text string, once map[string]bool) map[string]bool {
	bodies := map[string]string{}
	for _, m := range predBody.FindAllStringSubmatchIndex(text, -1) {
		depth, end := 1, m[1]
		for ; end < len(text) && depth > 0; end++ {
			switch text[end] {
			case '{':
				depth++
			case '}':
				depth--
			}
		}
		bodies[text[m[2]:m[3]]] = strings.TrimSuffix(text[m[1]:end], "}")
	}
	declared := map[string]bool{}
	for _, m := range predDeclLine.FindAllStringSubmatch(text, -1) {
		declared[m[1]] = true
	}
	out, holds := map[string]bool{}, map[string][]string{}
	for name, body := range bodies {
		rest := plainOwn.ReplaceAllStringFunc(body, func(s string) string {
			return " true " + plainOwn.FindStringSubmatch(s)[1] // the share may read a field
		})
		rest = plainPred.ReplaceAllStringFunc(rest, func(s string) string {
			if m := plainPred.FindStringSubmatch(s); declared[m[1]] {
				holds[name] = append(holds[name], m[1])
				return " true " + m[2]
			}
			return s
		})
		rest = accPaths(rest)
		out[name] = callsOut.MatchString(rest) || slices.ContainsFunc(fieldRead.FindAllStringSubmatch(rest, -1),
			func(m []string) bool { return !once[m[1]] })
	}
	for again := true; again; {
		again = false
		for name, ps := range holds {
			for _, p := range ps {
				if out[p] && !out[name] {
					out[name], again = true, true
				}
			}
		}
	}
	return out
}

// accPaths leaves of each `acc(a.b.f, p)` what it reads: a.b and p.
func accPaths(s string) string {
	return accPath.ReplaceAllString(s, "$1$2")
}

var accPath = regexp.MustCompile(`\bacc\(\s*(\w+(?:\.\w+)*)\.\w+\s*(,[^()]*)?\)`)

// envClaims lists the method values whose contract says what a field behind
// the receiver holds: a call nobody knows may change it, as in predClaims.
func (t *translator) envClaims() []int {
	var out []int
	for _, tag := range slices.Sorted(maps.Keys(t.selfOf)) {
		if slices.ContainsFunc(t.selfOf[tag], t.envClaim) {
			out = append(out, tag)
		}
	}
	return out
}

// capture is the first step of what a method value reads: `fval.mv1_self`.
var capture = regexp.MustCompile(`\b` + envParam + `\.\w+`)

func (t *translator) envClaim(own string) bool {
	for name, claims := range t.predClaims {
		if claims && reWord(name).MatchString(own) {
			return true
		}
	}
	said := capture.ReplaceAllString(withoutAcc(accPaths(own)), "") // tickets out, their shares kept
	if strings.Contains(said, "aloc(") {
		return true
	}
	return slices.ContainsFunc(fieldRead.FindAllStringSubmatch(said, -1), func(m []string) bool { return !t.fixed[m[1]] }) ||
		slices.ContainsFunc(callName.FindAllStringSubmatch(said, -1), func(m []string) bool { return t.heapFuncs[m[1]] })
}

var (
	callName = regexp.MustCompile(`([\w$]+)\(`)
	funcDecl = regexp.MustCompile(`\bfunction\s+([\w$]+)\s*\(`)
	macro    = regexp.MustCompile(`\bdefine\s+([\w$]+)`)
	nextDecl = regexp.MustCompile(`(?m)^\s*(?:function|method|predicate|field|domain|adt)\b`)
)

var (
	adtDecl   = regexp.MustCompile(`(?m)^adt \w+ \{\s*\w+\((.*)\)$`)
	adtPart   = regexp.MustCompile(`(\w+): `)
	fieldDecl = regexp.MustCompile(`(?m)^\s*field (\w+):`)
)

// fixedNames is once and the parts of structs held by value: a copy is what
// it is, whatever happens to the place it was copied from.
func fixedNames(text string, once map[string]bool) map[string]bool {
	out := map[string]bool{}
	for _, m := range adtDecl.FindAllStringSubmatch(text, -1) {
		for _, p := range adtPart.FindAllStringSubmatch(m[1], -1) {
			out[p[1]] = true
		}
	}
	for _, m := range fieldDecl.FindAllStringSubmatch(text, -1) {
		delete(out, m[1])
	}
	maps.Copy(out, once)
	return out
}

// heapFuncs names the functions of a Viper text that ask for a ticket, so
// their answer changes with what the ticket is for.
func heapFuncs(text string, preds map[string]bool) map[string]bool {
	out := map[string]bool{}
	for _, m := range funcDecl.FindAllStringSubmatchIndex(text, -1) {
		rest := text[m[1]:]
		if end := nextDecl.FindStringIndex(rest); end != nil {
			rest = rest[:end[0]]
		}
		named := slices.ContainsFunc(callName.FindAllStringSubmatch(rest, -1), func(m []string) bool { _, pred := preds[m[1]]; return pred })
		if named || strings.Contains(rest, "acc(") {
			out[text[m[2]:m[3]]] = true
		}
	}
	for _, m := range macro.FindAllStringSubmatch(text, -1) {
		out[m[1]] = true // it may stand for anything
	}
	return out
}

// envField is a ticket for a field of the receiver a method value holds, and
// envPred one for a predicate of it.
var (
	envField = regexp.MustCompile(`^acc\(\w+\.\w+\.\w+(\s*,\s*[\w/]+)?\)$`)
	envPred  = regexp.MustCompile(`^acc\((\w+)\(\w+\.\w+\)(\s*,\s*[\w/]+)?\)$`)
)

// closureOwn is what an opaque call leaves of a method value whose contract
// says what a field holds: the receiver and its fields, at any value.
func (t *translator) closureOwn() string {
	var parts []string
	for _, tag := range t.envClaims() {
		own := t.envOf[tag][:1:1]
		for _, c := range t.selfOf[tag] {
			for _, one := range topConjuncts(c) {
				one = strings.TrimSpace(one)
				if envField.MatchString(one) {
					own = append(own, one)
				} else if m := envPred.FindStringSubmatch(one); m != nil {
					if claims, pred := t.predClaims[m[1]]; pred && !claims {
						own = append(own, one)
					}
				}
			}
		}
		parts = append(parts, fmt.Sprintf("(closureTag(%s) == %d ==> %s)", envParam, tag, strings.Join(own, " && ")))
	}
	if parts == nil {
		return ""
	}
	return "predicate ClosureOwn(" + envParam + ": Ref) {\n  " + strings.Join(parts, " &&\n  ") + "\n}\n"
}
