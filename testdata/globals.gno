// Gno has package-level variables; Viper has none. They live as fields
// of one object here, so they have a location and can be written, and
// a function that touches one says so in its contract -- including a
// function that only touches one by calling something that does.
// @ invariant count >= 0
package counter

var (
	count int
	name  string
)

// @ ensures res0 == count
func Count() int { return count }

// @ requires count < 9223372036854775807
// @ ensures count == old(count) + 1
func Bump() { count = count + 1 }

// Reached only through the call, so the permission has to arrive here
// without anyone writing it down.
// @ requires count < 9223372036854775807 - 1
// @ ensures count == old(count) + 2
func BumpTwice() {
	Bump()
	Bump()
}

// @ ensures count == 0 && name == to
func Reset(to string) {
	count = 0
	name = to
}

// Touches no global at all: its contract must stay as the author wrote
// it, with nothing added.
// @ requires -9223372036854775808 <= a + b && a + b <= 9223372036854775807
// @ ensures res0 == a + b
func Add(a, b int) int { return a + b }

// `n++` does not go through the plain assignment path, so the write
// has to be recorded for it too: a read share where a write is needed
// fails with "insufficient permission" in a function that looks
// entirely ordinary. r/demo/counter is four lines long and was one.
// @ requires count < 9223372036854775807
// @ ensures count == old(count) + 1
func Tick() int {
	count++
	return count
}

// And a compound assignment, which is a third path again.
// @ requires count < 9223372036854775807 - 2
// @ ensures count == old(count) + 3
func Thrice() { count += 3 }

// The other half of the invariant: a withdraw that checks keeps it,
// and so verifies. testdata/badinvariant.gno is the one that does not.
// @ ensures res0 ==> count == old(count) - n
// @ ensures !res0 ==> count == old(count)
func Take(n int) (res0 bool) {
	if n < 0 || n > count {
		return false
	}
	count = count - n
	return true
}
