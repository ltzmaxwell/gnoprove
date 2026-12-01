// On the base: INTERNAL: ... declared twice ...: maxDepth (a parameter and
// a declaration). Go scopes the parameter apart; Viper does not, so the
// parameter is renamed maxDepth_l (stdlibs/sort).
package demo

func maxDepth(n int) int { return n * 2 }

func walk(n, maxDepth int) int {
	if maxDepth == 0 {
		return n
	}
	return n + 1
}

func Start(n int) int { return walk(n, maxDepth(n)) }
