package hold

type Box struct{ V int }

var Clear = func(b *Box) { b.V = 0 }
