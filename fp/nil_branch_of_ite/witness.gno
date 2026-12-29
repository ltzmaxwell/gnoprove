package nilbranchofi

type T struct{ n int }

// @ ensures result == ite(p == nil, nil, p)
func G(p *T) any { return p }
