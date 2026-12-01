package emptyglobal

// A package-level variable of an empty struct type that nothing assigns,
// passed by value and used as a method receiver.

type post struct{}

func (p post) Handle(x int) int { return x + 1 }

var handler post

func use(p post) int { return p.Handle(1) }

func Run() int {
	return use(handler) + handler.Handle(2)
}
