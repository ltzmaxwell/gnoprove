// PKGPATH: gno.land/p/demo/peter

package peter

type Obj struct {
	N int
}

// New hands out a fresh peter object: alice's closure writes it under
// alice's authority, which the VM rejects.
func New() *Obj {
	return &Obj{N: 1}
}
