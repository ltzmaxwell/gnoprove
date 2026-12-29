package main

import (
	"strings"
	"testing"
)

// TestRuleSeesIndirectWrites: an entry with no cur that writes ruled state by
// a closure, a stored function or an interface method is refused.
func TestRuleSeesIndirectWrites(t *testing.T) {
	const head = "// PKGPATH: gno.land/r/test/bank\npackage bank\n\n" +
		"// @ rule only_owner: owns(bal) && (bal != old(bal) ==> cur.Previous().Address() == owner)\n\n" +
		"var bal int\nvar other int\nvar owner address = \"g1owner\"\n\ntype Panel struct{ n int }\ntype act interface{ Do() }\ntype zero struct{}\n\nfunc (zero) Do() { bal = 0 }\n\nfunc reset() { bal = 0 }\n\n"
	for name, body := range map[string]string{
		"deferred literal":  "func (p *Panel) Go() { defer func() { bal = 0 }() }\n",
		"literal called":    "func (p *Panel) Go() { func() { bal = 0 }() }\n",
		"stored literal":    "var hook = func() { bal = 0 }\n\nfunc (p *Panel) Go() { hook() }\n",
		"stored function":   "var hook func() = reset\n\nfunc (p *Panel) Go() { hook() }\n",
		"function in a map": "var hooks = map[string]func(){\"a\": reset}\n\nfunc (p *Panel) Go() { hooks[\"a\"]() }\n",
		"local function":    "func (p *Panel) Go() { f := reset; f() }\n",
		"interface":         "var a act = zero{}\n\nfunc (p *Panel) Go() { a.Do() }\n",
		"deferred call":     "func (p *Panel) Go() { defer reset() }\n",
	} {
		_, refused := translateSrc(t, head+body)
		all := strings.Join(refused, "\n")
		if !strings.Contains(all, "rule only_owner names cur, but non-crossing entry (*Panel).Go writes bal") && !strings.Contains(all, "unsupported: the rule `only_owner") {
			t.Errorf("%s: the rule was skipped: %v", name, refused)
		}
	}
	for name, body := range map[string]string{
		"reads only":        "func (p *Panel) Go() int { defer func() { p.n = 1 }(); return bal }\n",
		"another variable":  "var hook = func() { other = 0 }\n\nfunc (p *Panel) Go() { hook() }\n",
		"caller's callback": "func (p *Panel) Go(f func()) { f() }\n",
	} {
		_, refused := translateSrc(t, head[:strings.Index(head, "type zero")]+body)
		if strings.Contains(strings.Join(refused, "\n"), "rule only_owner") {
			t.Errorf("%s: refused under the rule: %v", name, refused)
		}
	}
}
