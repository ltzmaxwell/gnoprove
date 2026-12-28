package vref

type Box struct{ V int }

type Ref struct{ B *Box }

func (r Ref) Do() { r.B.V = 9 }

type Doer interface{ Do() }
