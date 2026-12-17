// Do calls bump, which sib.gno declares: translated alone, the call re-enters
// (assert, havoc every global held, no assume after), so Do must FAIL at exit.
// @ invariant a == b
package escsibcall

var a, b int

var hs = map[string]func(){}

func fix() {
	if a != b {
		a = 1
		b = 2
	}
}

func Reg(k string) { hs[k] = fix }

func Do() {
	bump()
}
