// PKGPATH: gno.land/r/gnoprove/realms/subslicev

// GetFirst returns g[:1], which shares g's whole backing array: a holder can
// write g[1] through it (a /p/ helper's write, borrow rule #2), so the claim
// that g[1] survives Bump's hook call fails.
package subslicev

type Hook interface {
	Fire()
}

var g = []int{1, 2, 3}

var hook Hook

func SetHook(cur realm, h Hook) {
	hook = h
}

// @ requires ownsAll(g) && len(g) == 3 && cap(g) == 3
// @ ensures  ownsAll(g) && len(g) == 3 && cap(g) == 3
func GetFirst() []int {
	return g[:1]
}

// @ requires ownsAll(g) && len(g) == 3 && cap(g) == 3
// @ ensures  ownsAll(g)
// @ raw ensures glob_g().slice_cap > 1 ==> (let g == (Seq(0, aloc(glob_g().slice_arr, glob_g().slice_off + 1).elem_Int)) in g[1] == old(aloc(glob_g().slice_arr, glob_g().slice_off + 1).elem_Int)) // g[1], spelled so the report names it
func Bump(cur realm) {
	if hook != nil {
		hook.Fire()
	}
}
