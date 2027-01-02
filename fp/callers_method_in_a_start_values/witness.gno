// PKGPATH: gno.land/p/demo/svcm
package svcm

type T struct{ n int }

type K struct{ k int }

var def = &K{1}

// @ ensures ownsAll(result) && len(result) == 1
func (p *T) list() []int { return []int{1} }

// @ requires p != nil
// @ ensures result == 5
func (d *K) use(p *T) int {
	q := p.list()
	q[0] = 5
	return q[0]
}

// @ ensures result == 5
func F1() int { return def.use(&T{}) }
