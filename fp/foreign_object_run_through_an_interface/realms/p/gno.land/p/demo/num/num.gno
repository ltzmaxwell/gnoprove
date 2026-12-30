package num

type Box struct{ N int }

type Key struct{ N int }

func (k *Key) Put(b *Box) { b.N = 5 }

type HK struct{ K *Key }

func (h *HK) Write(b *Box) { h.K.Put(b) }

type Writer interface{ Write(b *Box) }
