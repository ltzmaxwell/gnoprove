package num

type Box struct{ N int }

func (b *Box) Set() { b.N = 5 }

func Load(d **Box, b *Box) { *d = b }
