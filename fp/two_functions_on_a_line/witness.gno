package tfoal160

func A(n int) int { return n }; func B(n int) int { return n }

// @ ensures result > 0
func C() int { return A(5) }
