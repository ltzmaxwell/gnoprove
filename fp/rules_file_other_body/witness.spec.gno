package rfob146

func Limit() int { return 10 }

// @ ensures result <= Limit()
func Cap(n int) int
