package num

type Box struct{ n int }

type Src interface{ Ptr() *int }

func (b *Box) Do(h Src) { *h.Ptr() = 5 }
