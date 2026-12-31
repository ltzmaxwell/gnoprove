package main

import (
	"slices"
	"strings"
)

// noteOwnHelper records a pure function or predicate whose text is not, word
// for word, a shipped module's: a shipped rule that uses it was not tested so.
func (t *translator) noteOwnHelper(decl string) {
	n := normClause(decl)
	if tmpl, ok := instances[n]; ok {
		n = tmpl
	}
	if name := ghostCallName(decl); name != "" && !shippedDecl(n) {
		if t.ownHelpers == nil {
			t.ownHelpers = map[string]bool{}
		}
		t.ownHelpers[ident(name)] = true
	}
}

// listReachedInText completes the premises from the Viper text itself: every
// assumed pure function a method with a body reaches, through whatever lies
// between (a library rule, a raw function). And a rule that reaches a helper
// the program wrote is not the one the oracle runs.
func (t *translator) listReachedInText(vpr string) {
	if len(t.pureAssumed)+len(t.pureTested)+len(t.ownHelpers) == 0 {
		return
	}
	decls := vprDecls(vpr)
	reach := func(from ...string) map[string]bool {
		seen := map[string]bool{}
		for len(from) > 0 {
			d, word := decls[from[len(from)-1]], from[len(from)-1]
			from = from[:len(from)-1]
			if d == nil && t.ownHelpers[word] {
				seen[word] = true // a raw domain's function
			}
			if d == nil || seen[d.name] {
				continue
			}
			seen[d.name] = true
			for _, text := range append(slices.Clone(d.head), d.body) {
				from = append(from, strings.FieldsFunc(text, func(r rune) bool {
					return r != '$' && (r > 127 || !isWordByte(byte(r)))
				})...)
			}
		}
		return seen
	}
	var proved []string
	for _, n := range sortedKeys(decls) {
		if decls[n].kind == "method" && decls[n].hasBody {
			proved = append(proved, n)
		}
	}
	reached := reach(proved...)
	for _, name := range t.pureAssumed {
		if reached[name] && !slices.Contains(t.premises, name) {
			t.premises = append(t.premises, name)
		}
	}
	for _, name := range t.pureTested {
		if reached[name] && !slices.Contains(t.oracleChecked, name) {
			t.oracleChecked = append(t.oracleChecked, name)
		}
	}
	if len(t.ownHelpers) == 0 {
		return
	}
	t.oracleChecked = slices.DeleteFunc(t.oracleChecked, func(p string) bool {
		for n := range reach(p) {
			if n != p && t.ownHelpers[n] {
				if !slices.Contains(t.premises, p) {
					t.premises = append(t.premises, p)
				}
				return true
			}
		}
		return false
	})
}
