package num

type Box struct{ N int }

type K struct{ b *Box }

func (k *K) Set() { k.b.N = 5 }

func (k *K) Put(b *Box) { k.b = b }

type Cell struct{ B *Box }

type Putter interface{ Put(b *Box) }

type DoP interface{ Do(k Putter) }

func GoP(f DoP) { k := &K{b: &Box{}}; f.Do(k); k.Set() }

type DoK interface{ Do(k *K) }

func GoK(f DoK) { k := &K{b: &Box{}}; f.Do(k); k.Set() }

type DoC interface{ Do(c *Cell) }

func GoC(f DoC) { c := &Cell{&Box{}}; f.Do(c); c.B.N = 5 }

type DoM interface{ Do(m map[string]*Box) }

func GoM(f DoM) { m := map[string]*Box{"a": &Box{}}; f.Do(m); m["a"].N = 5 }

type DoS interface{ Do(s []*Box) }

func GoS(f DoS) { s := []*Box{&Box{}}; f.Do(s); s[0].N = 5 }

type DoPP interface{ Do(p **Box) }

func GoPP(f DoPP) { b := &Box{}; f.Do(&b); b.N = 5 }

type DoA interface{ Do(a any) }

func GoA(f DoA) { c := &Cell{&Box{}}; f.Do(c); c.B.N = 5 }

func FnP(f func(k Putter)) { k := &K{b: &Box{}}; f(k); k.Set() }

func FnK(f func(k *K)) { k := &K{b: &Box{}}; f(k); k.Set() }

func FnC(f func(c *Cell)) { c := &Cell{&Box{}}; f(c); c.B.N = 5 }

func FnM(f func(m map[string]*Box)) { m := map[string]*Box{"a": &Box{}}; f(m); m["a"].N = 5 }

func FnS(f func(s []*Box)) { s := []*Box{&Box{}}; f(s); s[0].N = 5 }

func FnPP(f func(p **Box)) { b := &Box{}; f(&b); b.N = 5 }

func FnA(f func(a any)) { c := &Cell{&Box{}}; f(c); c.B.N = 5 }

type G struct{ c *Cell }

func NewG() *G { return &G{&Cell{&Box{}}} }

func (g *G) Each(f func(c *Cell)) { f(g.c) }

func (g *G) SetAll() { g.c.B.N = 5 }
