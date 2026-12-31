package num

type Box struct{ N int }

func Set(f func() *Box) { f().N = 5 }
