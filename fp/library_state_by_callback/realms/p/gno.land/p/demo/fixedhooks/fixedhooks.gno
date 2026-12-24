package fixedhooks

type Box struct{ V int }

type Reg struct{ hooks []func(*Box) }

var fixed = &Box{V: 1}

func (r *Reg) Add(f func(*Box)) { r.hooks = append(r.hooks, f) }

func (r *Reg) Run() {
	for _, h := range r.hooks {
		h(fixed)
	}
}

func Each(f func(*Box)) { f(fixed) }
