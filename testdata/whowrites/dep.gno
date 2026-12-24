// PKGPATH: gno.land/p/whowrites/dep
package dep

type Cell struct{ V int }

func (c *Cell) Set(v int)     { c.V = v }
func Apply(c *Cell, f func(*Cell)) { f(c) }
func Id(c *Cell) *Cell        { return c }
