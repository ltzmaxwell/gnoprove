package num

type Box struct{ N int }

type Taker interface{ Fill(m map[int]*Box) }

func PutM(m map[int]*Box, b *Box) { m[1] = b }

func XI(i Taker) {
	m := map[int]*Box{}
	i.Fill(m)
	m[1].N = 5
}
