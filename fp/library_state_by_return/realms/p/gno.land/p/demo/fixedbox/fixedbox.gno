package fixedbox

type Box struct{ V int }

// box is fixed once the package is deployed: the VM panics on a write to it.
var box = &Box{V: 1}

func get() *Box { return box }

func Set() { get().V = 2 }
