package num

type Box struct{ N int }

var fixed = &Box{}

func (b *Box) SetN() { b.N = 5 }
func nop(b *Box)     {}

var ops = []func(*Box){nop, (*Box).SetN}

func Do() { ops[1](fixed) }
