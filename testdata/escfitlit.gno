// A literal fitted to a re-entering contract that touches a package global
// itself: what the literal's own lifted body reads travels with it to the
// contract's call site, or the site has no permission for the global.
// @ invariant hits >= 0 && hits <= 1000
package escfitlit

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

// Lit reads the map from inside the literal and calls a stored handler:
// both are the literal's own lifted body, not a named callee.
func Lit(name string) {
	runC(func() {
		h := handlers["up"]
		h(name)
	})
}
