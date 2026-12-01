// Functions whose value escapes -- handed to an imported router, held in a
// package-level map, returned as a method value -- are proved as exported
// entries: each assumes and owes the package invariant, and every call that
// may re-enter (the router's, the handler's) owes it before and gets it back.
// @ invariant hits >= 0 && hits <= 1000
package escape

import (
	"strings"

	"gno.land/p/nt/mux/v0"
	"gno.land/p/nt/ufmt/v0"
)

var hits int

var handlers = map[string]func(string) string{
	"up":   shout,
	"echo": echo,
}

func renderHome(res *mux.ResponseWriter, req *mux.Request) {
	if hits < 1000 {
		hits = hits + 1
	}
	res.Write("home")
}

func shout(s string) string {
	if hits < 1000 {
		hits = hits + 1
	}
	return strings.ToUpper(s)
}

func echo(s string) string { return s }

// Render hands renderHome to a router it does not annotate; renderHome has
// escaped into mux, so router.Render may run it and owes the invariant too.
func Render(path string) string {
	router := mux.NewRouter()
	router.HandleFunc("", renderHome)
	return router.Render(path)
}

// Dispatch calls a stored handler: a dynamic call, owing the invariant.
func Dispatch(name, arg string) string {
	h, ok := handlers[name]
	if !ok {
		return ""
	}
	return h(arg)
}

// Twice runs a stored handler from a closure: the closure assumes the
// invariant, and the call of the closure here owes it.
func Twice(name, arg string) string {
	h, ok := handlers[name]
	if !ok {
		return ""
	}
	twice := func(a string) string { return h(h(a)) }
	return twice(arg)
}

/*@
contract Thunk()
@*/

// @ requires cb is Thunk
func runT(cb func()) { cb() }

// Lit hands a literal with a re-entering call to a contracted slot: every
// call through Thunk may re-enter, so runT's owes the invariant, and Lit
// keeps it across.
func Lit(name string) {
	h, ok := handlers[name]
	if !ok {
		return
	}
	runT(func() { h(name) })
}

/*@
contract Outer()
contract Inner()
@*/

// @ requires cb is Inner
func runInner(cb func()) { cb() }

// @ requires cb is Outer
func runOuter(cb func()) { cb() }

func viaHandler() {
	h, ok := handlers["echo"]
	if ok {
		h("x")
	}
}

// Nested reaches a stored handler only through Inner, from a literal fitted
// to Outer: re-entering is transitive, so runOuter's call owes the invariant.
func Nested() {
	runOuter(func() { runInner(viaHandler) })
}

type label struct{ n int }

// String is exported, and ufmt calls it through an interface it declares.
func (l label) String() string { return "label" }

// Label hands a label to ufmt: ufmt may run String, so the call re-enters.
func Label() string { return ufmt.Sprintf("%s", label{n: 1}) }

type stamp struct{ n int }

func (s stamp) show(res *mux.ResponseWriter, req *mux.Request) { res.Write("stamp") }

// Stamped stores a value-receiver method value and then changes the
// original: the value holds its own copy, and show claims nothing of either.
func Stamped(path string) string {
	s := stamp{n: 1}
	h := s.show
	s.n = 2
	router := mux.NewRouter()
	router.HandleFunc("", h)
	return router.Render(path)
}

// Alias stores echo under another name: a map is not a slot, so echo escapes.
func Alias(name string) { handlers[name] = echo }

type counter struct{ n int }

func (c *counter) reset() { hits = 0 }

// Resetter returns a method value: reset escapes and is proved as an entry.
func Resetter(c *counter) func() { return c.reset }
