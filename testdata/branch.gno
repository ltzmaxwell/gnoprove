package demo

// Viper has no break or continue, but it has goto. A break jumps past the
// construct it leaves; a continue jumps to the step that closes a loop
// body, so the post statement still runs. A break inside a switch leaves
// only the switch, which is what Go means by it.

// @ requires acc(s, 1/2)
// @raw requires forall k: Int :: 0 <= k && k < s.slice_len ==> acc(aloc(s.slice_arr, s.slice_off + k).elem_Int, 1/2)
// @ ensures  acc(s, 1/2)
// @ ensures  res >= -1
func find(s []int, x int) (res int) {
	res = -1
	// @raw invariant acc(s.slice_arr, 1/2) && acc(s.slice_off, 1/2) && acc(s.slice_len, 1/2) && acc(s.slice_cap, 1/2)
	// @raw invariant forall k: Int :: 0 <= k && k < s.slice_len ==> acc(aloc(s.slice_arr, s.slice_off + k).elem_Int, 1/2)
	// @ invariant i <= len(s)
	// @ invariant 0 <= i
	// @ invariant res >= -1
	for i := 0; i < len(s); i = i + 1 {
		if s[i] == x {
			res = i
			break
		}
	}
	return res
}

// continue runs the step, so the loop still makes progress. Without the
// label sitting before `i = i + 1` this would not terminate.
// @ requires n >= 0
// @ ensures  res >= 0
func oddsUpTo(n int) (res int) {
	res = 0
	// @ invariant res <= i
	// @ invariant 0 <= i && i <= n + 1 && res >= 0
	for i := 0; i < n; i = i + 1 {
		if i%2 == 0 {
			continue
		}
		res = res + 1
	}
	return res
}

// A break inside a switch leaves the case, not the loop: the tail of the
// body still runs on every iteration.
// @ requires n >= 0 && n <= 3074457345618258602
// @ ensures  res >= 0
func inSwitch(n int) (res int) {
	res = 0
	// @ invariant i <= n && res <= 3 * i
	// @ invariant 0 <= i && res >= 0
	for i := 0; i < n; i = i + 1 {
		switch i {
		case 0:
			res = res + 1
			break
		case 1:
			res = res + 2
		}
		res = res + 1
	}
	return res
}
