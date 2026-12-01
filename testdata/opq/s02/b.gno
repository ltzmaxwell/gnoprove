package s02

var kept *T

func keep(p *T) { kept = p }
func fire()     { kept.X = 7 }
