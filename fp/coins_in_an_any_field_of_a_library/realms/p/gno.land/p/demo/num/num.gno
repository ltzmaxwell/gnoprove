package num

import (
	"chain"
)

type H struct{ V any }

func (h *H) Bump() { h.V.(chain.Coins)[0].Amount = 7 }
