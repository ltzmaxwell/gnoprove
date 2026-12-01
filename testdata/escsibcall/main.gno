// Do calls bump, which sib.gno declares: translated alone, the call re-enters
// (assert, havoc every global held, no assume after), so Do must FAIL at exit.
// @ invariant a == b
package escsibcall

var a, b int

func Do() {
	bump()
}
