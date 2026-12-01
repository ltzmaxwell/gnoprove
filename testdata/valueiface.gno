package valueiface

// A struct value in a literal's interface field is boxed: the field holds a
// reference, as it does when the value is assigned to it.
type Handler interface {
	Handle() int
}

type stub struct{}

// @ ensures res == 7
func (s stub) Handle() (res int) { return 7 }

type Resource struct {
	Handler Handler
	Name    string
}

// @ ensures res != nil
func New() (res *Resource) {
	return &Resource{Handler: stub{}, Name: "edit"}
}

// @ ensures res == 7
func Value() (res int) {
	r := Resource{Handler: stub{}}
	var s stub
	res = s.Handle()
	_ = r.Handler.Handle()
	return res
}

func Map() map[string]Handler {
	return map[string]Handler{"a": stub{}}
}

func Slice() []Handler {
	return []Handler{stub{}}
}
