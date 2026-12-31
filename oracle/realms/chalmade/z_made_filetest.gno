// PKGPATH: gno.land/r/gnoprove/realms/chalmade/runmade
package runmade

import v "gno.land/r/gnoprove/realms/chalmadev"

type emb struct{ v.S }

type fld struct{ X v.S }

type open struct{ E *int }

var i = 7

func main(cur realm) {
	try("copy", func() { c := *v.Get(); c.E = &i; v.Put(cross(cur), &c) })
	try("zero", func() { var c v.S; c.E = &i; v.Put(cross(cur), &c) })
	try("embedded", func() { var m emb; m.E = &i; v.Put(cross(cur), &m.S) })
	try("field", func() { var m fld; m.X.E = &i; v.Put(cross(cur), &m.X) })
	try("element", func() { m := make([]v.S, 2); m[1].E = &i; v.Put(cross(cur), &m[1]) })
	try("from any", func() { var a any = *v.Get(); c := a.(v.S); c.E = &i; v.PutV(cross(cur), c) })
	try("parameter", func() { func(c v.S) { c.E = &i; v.PutV(cross(cur), c) }(*v.Get()) })
	try("plain copy", func() { c := *v.Get(); v.Put(cross(cur), &c) })
	println("E", v.SE())
	m := &open{E: &i}
	try("conversion", func() { v.PutOpen(cross(cur), (*v.Open)(m)) })
	i = 9
	println("Open.E", v.OpenE())
}

func try(how string, f func()) {
	defer func() { println(how, recover() == nil) }()
	f()
}

// Output:
// copy false
// zero false
// embedded false
// field false
// element false
// from any false
// parameter false
// plain copy true
// E 1
// conversion true
// Open.E 9
