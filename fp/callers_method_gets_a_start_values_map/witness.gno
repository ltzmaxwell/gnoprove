// PKGPATH: gno.land/p/demo/svmp
package svmp

type T struct{ n int }

type K struct{ k int }

var def = &K{1}

// @ requires q != nil && owns(q)
func (p *T) put(q map[string]int) { q["a"] = 5 }

// @ requires p != nil
// @ ensures result == 5
func (d *K) use(p *T) int {
	q := map[string]int{"b": 1}
	p.put(q)
	return 5
}

// @ ensures result == 5
func F1() int { return def.use(&T{}) }
