// PKGPATH: gno.land/r/gnoprove/realms/c119autoaddr
// The zrealm_ref8 shape: gTree.Set auto-addresses a struct-valued own
// package variable, in init, in main and inside closure literals.
package c119autoaddr

type Tree struct{ size int }

// @ requires owns(t.size)
// @ ensures owns(t.size)
func (t *Tree) Set(k string, v int) { t.size += v }

// @ requires reads(t.size)
// @ ensures reads(t.size)
// @ ensures result == t.size
func (t *Tree) Size() int           { return t.size }

var gTree Tree

func withCallback(fn func()) { fn() }

func init() {
	gTree.Set("a", 1)
	withCallback(func() { gTree.Set("b", 2) })
}

func main(cur realm) {
	gTree.Set("c", 3)
	withCallback(func() { gTree.Set("d", 4) })
	println(gTree.Size())
}
