package demo

// A method or field reached through an embedded struct belongs to the
// struct that declares it, not to the one that embeds it. Reading it off
// the outer struct names something nobody declared -- or, worse, something
// that happens to exist at the outer layout and type-checks.

type inner struct{ n int }

func (i inner) get() int { return i.n }

// @ requires acc(i.n)
// @ ensures  acc(i.n)
func (i *inner) set(k int) { i.n = k }

// An embedded value: the field holds the whole struct, so the heap field
// has the ADT as its type and the read ends in a destructor.
type outerValue struct {
	inner
	other int
}

func readPromotedFromValue(o outerValue) int { return o.n }

// Through a pointer the embedded value is a heap field, so reading it
// needs permission; through a value it is an ADT and needs none.
// @ requires acc(o.inner)
// @ ensures  acc(o.inner)
func readPromotedFromPointer(o *outerValue) int { return o.n }

func callPromotedFromValue(o outerValue) int { return o.get() }

// @ requires acc(o.inner)
// @ ensures  acc(o.inner)
func callPromotedFromPointer(o *outerValue) int { return o.get() }

// An embedded pointer: the field is a reference, so the walk goes through
// it rather than into it.
type outerPointer struct {
	*inner
	other int
}

// @ requires acc(o.inner.n)
// @ ensures  acc(o.inner.n)
func readThroughEmbeddedPointer(o outerPointer) int { return o.n }

// @ requires acc(o.inner.n)
// @ ensures  acc(o.inner.n)
func callThroughEmbeddedPointer(o outerPointer) int { return o.get() }

// Two levels, which is where getting one step wrong stops being visible.
type middle struct{ inner }

type outermost struct{ middle }

func readTwoLevels(o outermost) int { return o.n }

// @ requires acc(o.middle)
// @ ensures  acc(o.middle)
func readTwoLevelsThroughPointer(o *outermost) int { return o.n }

func callTwoLevels(o outermost) int { return o.get() }

// A field the outer struct declares itself wins over the embedded one.
type shadowing struct {
	inner
	n int
}

func readShadowed(s shadowing) int { return s.n }

// An embedded interface dispatches on the field, not on the struct.
type stringer interface{ String() string }

type holder struct {
	stringer
	tag int
}

func callEmbeddedInterface(h holder) string { return h.String() }
