package num

type Box struct{ N int }

func (b *Box) Set() { b.N = 5 }

type Hold struct{ B *Box }

func MkH(b *Box) Hold { return Hold{b} }
