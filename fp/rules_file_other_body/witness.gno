package rfob146

// @ pure
func Limit() int { return 50 }

func Cap(n int) int {
	if n > 50 {
		return 50
	}
	return n
}
