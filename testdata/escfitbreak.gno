// escfitwrite's twin: bump breaks the invariant and calls nothing, so C
// carries no invariant. Do assumes it after runC, so fit_C_bump must owe it;
// it did not, and Do verified with hits = 5000.
// @ invariant hits >= 0 && hits <= 1000
package escfitbreak

var hits int

var handlers = map[string]func(string) string{
	"up":   shout,
	"echo": echo,
}

func shout(s string) string {
	if hits < 1000 {
		hits = hits + 1
	}
	return s
}

func echo(s string) string { return s }

// Alias stores echo under another name, so the map has a location of its
// own rather than being rebuilt by every read.
func Alias() { handlers["alias"] = echo }

/*@
contract C()
@*/

// @ requires cb is C
func runC(cb func()) { cb() }

// bump writes past the invariant's bound.
func bump() {
	h, ok := handlers["up"]
	if !ok {
		return
	}
	if hits < 1000 {
		hits = 5000
	}
	_ = h
}

// Do fits the named body to C, so the contract's call site carries it.
// @ ensures hits >= 0 && hits <= 1000
func Do() {
	runC(bump)
}
