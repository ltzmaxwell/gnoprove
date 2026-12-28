package wgclz

/*@
contract Rem(n int) int
  ensures result == n
    % 3
@*/

// @ requires f is Rem
func Use(f func(int) int, n int) int { return f(n) }

func F(n int) int {
	return Use(func(k int) int {
		r := k % 3
		if r < 0 {
			r += 3
		}
		return r
	}, n)
}
