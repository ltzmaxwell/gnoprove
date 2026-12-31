// PKGPATH: gno.land/r/demo/variablereadbeforeacall
package variablereadbeforeacall

import "gno.land/p/demo/num"

type H interface{ Run() }

var X int

var B = &num.Box{}

func init() { X = 7 }

// @ requires h != nil
// @ ensures X > 0 && X < 100 ==> result == X - 1
func F(h H) int {
	return X - run(h)
}

// @ requires h != nil
// @ ensures result == 1
func run(h H) int {
	h.Run()
	return 1
}
