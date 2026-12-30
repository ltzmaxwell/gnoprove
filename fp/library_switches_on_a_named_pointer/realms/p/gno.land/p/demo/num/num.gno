package num

type Box struct{ N int }

type PB *Box

func Sw(b *Box) int {
	var p PB
	switch p {
	case b:
		return 1
	}
	return 2
}
