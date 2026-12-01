// A named body fitted to a re-entering contract that writes a global the
// contract carries: a write that preserves it is a valid fit, so the body
// is carried with full permission rather than a read share.
// @ invariant hits >= 0 && hits <= 1000
package escfitwrite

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

// Bump reads the map, calls a stored handler, and increments the invariant
// global under its bound: what it writes, it preserves.
func Bump() {
	h, ok := handlers["up"]
	if !ok {
		return
	}
	if hits < 1000 {
		hits = hits + 1
	}
	h("x")
}

// Do fits the named body to C, so the contract's call site carries it.
// @ ensures hits >= 0 && hits <= 1000
func Do() {
	runC(Bump)
}
