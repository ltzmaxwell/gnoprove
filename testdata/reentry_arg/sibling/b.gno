package p

func Break(l *Ledger) int { return l.Run(func() { l.total = -5 }) }
