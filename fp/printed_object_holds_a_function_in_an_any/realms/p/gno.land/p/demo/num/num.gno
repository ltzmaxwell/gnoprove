package num

type Doer interface{ Do() }

type Fn func()

func (f Fn) Do() { f() }

type Er struct{ k func() }

func (e Er) Error() string { e.k(); return "x" }

type In struct{ g func() }

type Pa struct{ a any }

func Id(f func()) func() { return f }

type K struct{ x []any }

func New(k func()) *K { return &K{[]any{k}} }

func (h *K) String() string { h.x[0].(func())(); return "" }
