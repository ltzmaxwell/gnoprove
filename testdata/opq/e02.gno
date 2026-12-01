package e02

import "x/lib"

// self-referring type through a foreign interface field
// @ ensures res0 == 1
func Iface() int {
	n2 := &lib.IN{V: 1}
	n1 := &lib.IN{Next: n2}
	n := &lib.IN{Next: n1}
	lib.SetIN(n)
	return n2.V
}
