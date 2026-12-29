package rfcfv144

var most = 50

func Cap(n int) int {
	if n > most {
		return most
	}
	return n
}
