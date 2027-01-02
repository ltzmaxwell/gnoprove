// PKGPATH: gno.land/p/demo/svcv
package svcv

type T struct{ n int }

type L []int

type K struct{ k int }

var def = &K{1}

// @ ensures ownsAll(result) && len(result) == 1
func (p *T) list() []int { return []int{1} }

// @ requires p != nil
// @ ensures result == 1
func (d *K) use(p *T) int {
	x := L(p.list())
	return len(x)
}

// @ ensures result == 1
func F1() int { return def.use(&T{}) }
