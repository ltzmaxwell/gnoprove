// PKGPATH: gno.land/r/realmthroughapointer
package realmthroughapointer

type T struct{ Box any }

var saved T

var n int

// @ requires owns(p.Box)
// @ ensures owns(p.Box)
func set(p *T, x any) { p.Box = x }

// @ ensures n == 5
func F(cur realm) {
	var w T
	set(&w, cur)
	saved = w
	n = 5
}
