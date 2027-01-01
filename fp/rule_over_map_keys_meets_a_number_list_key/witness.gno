package ruleovermapkeysmeetsanumberlistkey

// @ requires reads(m) && len(m) == 0
// @ requires forall s string :: {has(m, s)} len(s) == 1 && !has(m, s) ==> s[0] <= 255 || x == 5
// @ ensures result == 5
func B(x int, m map[string]int) int {
	m2 := map[[1]int]int{}
	if _, ok := m2[[1]int{300}]; ok {
		return 5
	}
	return x
}

type A [1]int

// @ requires reads(m) && len(m) == 0
// @ requires forall s address :: {has(m, s)} len(s) == 1 && !has(m, s) ==> s[0] <= 255 || x == 5
// @ ensures result == 5
func C(x int, m map[address]bool) int {
	m2 := map[A]bool{}
	if m2[A{300}] {
		return 5
	}
	return x
}
