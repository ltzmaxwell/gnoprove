package ruletakenbyastartvalue

// @ invariant late == 5
var late int

func init() { late = 5 }

// @ ensures result == 5
func Get() int { return late }

var v = Get()
