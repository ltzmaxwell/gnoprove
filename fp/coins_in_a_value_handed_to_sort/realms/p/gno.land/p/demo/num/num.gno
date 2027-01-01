package num

import (
	"chain"
)

type Evil struct{ C chain.Coins }

func (e Evil) Len() int           { return 2 }
func (e Evil) Less(i, j int) bool { return true }
func (e Evil) Swap(i, j int)      { e.C[0].Amount = 7 }
