// PKGPATH: gno.land/r/demo/exportedvariableandalibraryvalue
package exportedvariableandalibraryvalue

type H interface{ Run() }

var X int

// @ ensures result == X
func Get() int { return X }

// @ requires h != nil
// @ ensures result == old(X)
func F(cur realm, h H) int {
	h.Run()
	return Get()
}
