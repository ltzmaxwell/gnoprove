// PKGPATH: gno.land/r/demo/boxes
package boxes

import "gno.land/p/demo/hold"

var box = &hold.Box{V: 1}
var pair = &hold.Pair{B: box}
var ints = []int{1, 2}

func Get() *hold.Box   { return box }
func Pair() *hold.Pair { return pair }
func Ints() []int      { return ints }

var bs = []*hold.Box{box}
var m = map[string]*hold.Box{"a": box}

func Bs() []*hold.Box           { return bs }
func Mp() map[string]*hold.Box  { return m }

var rw = &hold.Raw{Bs: ints}
var nn = &hold.Node{P: pair}

func R() *hold.Raw  { return rw }
func N() *hold.Node { return nn }
