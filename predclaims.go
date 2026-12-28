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
	plainPred = regexp.MustCompile(`(?:\bacc\(\s*)?\b(\w+)\(\s*(?:\w+\s*(?:,\s*\w+\s*)*)?\)(?:\s*(?:,[^()]*)?\))?`)
	callsOut  = regexp.MustCompile(`\w\(`)
	fieldRead = regexp.MustCompile(`\.([A-Za-z_][\w$]*)`)
)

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
		rest := plainOwn.ReplaceAllString(body, " true ")
		rest = plainPred.ReplaceAllStringFunc(rest, func(s string) string {
			if p := plainPred.FindStringSubmatch(s)[1]; declared[p] {
				holds[name] = append(holds[name], p)
				return " true "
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

// accPaths leaves of each `acc(a.b.f, p)` what it reads to get there: a.b.
func accPaths(s string) string {
	return accPath.ReplaceAllString(s, "$1")
}

var accPath = regexp.MustCompile(`\bacc\(\s*(\w+(?:\.\w+)*)\.\w+\s*(?:,[^()]*)?\)`)

// envClaims lists the method values whose contract says what a field behind
// the receiver holds: a call nobody knows may change it, as in predClaims.
func (t *translator) envClaims() []int {
	var out []int
	for _, tag := range slices.Sorted(maps.Keys(t.selfOf)) {
		all := t.selfOf[tag]
		if slices.ContainsFunc(all, func(own string) bool { return t.envClaim(own, all) }) {
			out = append(out, tag)
		}
	}
	return out
}

// deepOwn is a ticket for what a capture leads to: `acc(fval.env_p.T_n)`.
var deepOwn = regexp.MustCompile(`\bacc\(\s*(\w+\.\w+(?:\.\w+)+)`)

func (t *translator) envClaim(own string, all []string) bool {
	if strings.Contains(withoutAcc(own), "aloc(") {
		return true
	}
	once := t.onceNames()
	for _, m := range deepOwn.FindAllStringSubmatch(strings.Join(all, " && "), -1) {
		if once[m[1][strings.LastIndex(m[1], ".")+1:]] {
			continue
		}
		at := regexp.MustCompile(regexp.QuoteMeta(m[1]) + `\b`)
		if at.MatchString(regexp.MustCompile(`\bacc\(\s*`+regexp.QuoteMeta(m[1])+`\s*[,)]`).ReplaceAllString(own, "")) {
			return true
		}
	}
	for name, claims := range t.predClaims {
		if claims && reWord(name).MatchString(own) {
			return true
		}
	}
	return false
}

// envField is a ticket for a field of the receiver a method value holds.
var envField = regexp.MustCompile(`^acc\(\w+\.\w+\.\w+(\s*,\s*[\w/]+)?\)$`)

// closureOwn is what an opaque call leaves of a method value whose contract
// says what a field holds: the receiver and its fields, at any value.
func (t *translator) closureOwn() string {
	var parts []string
	for _, tag := range t.envClaims() {
		own := t.envOf[tag][:1:1]
		for _, c := range t.selfOf[tag] {
			for _, one := range topConjuncts(c) {
				if one = strings.TrimSpace(one); envField.MatchString(one) {
					own = append(own, one)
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
