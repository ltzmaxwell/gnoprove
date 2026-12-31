package num

type Er interface{ Error() string }

type W struct{ Er }

func Show(e Er) { println(W{e}) }
