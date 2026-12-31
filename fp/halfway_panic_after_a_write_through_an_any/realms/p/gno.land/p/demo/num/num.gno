package num

type C struct{ N int }

type K struct{ X any }

func (k *K) Fire() { k.X.(*C).N = 5 }
