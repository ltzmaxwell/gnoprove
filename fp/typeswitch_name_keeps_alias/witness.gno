// PKGPATH: gno.land/r/demo/typeswitch_name_keeps_alias
package typeswitch_name_keeps_alias

type T struct{ N int }

var g T

func F() int {
	g.N = 1
	return h(&T{N: 7})
}

// @ ensures result == g.N
func h(x any) int {
	if p := &g; p.N == 0 {
		return 0
	}
	switch p := x.(type) {
	case *T:
		return p.N
	}
	return g.N
}
