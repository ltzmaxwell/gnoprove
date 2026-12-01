package globalias_list

type Node struct {
	val  int
	next *Node
}

var ga = &Node{}
var gl = &Node{next: ga}

/*@
predicate L(l *Node) {
  owns(l.val) && owns(l.next) && (l.next != nil ==> owns(L(l.next)))
}
@*/

// @ requires owns(L(gl)) && owns(ga.val)
// @ ensures res0 == 0
func Same() int {
	// @ unfold owns(L(gl))
	if gl.next == ga {
		return 1
	}
	return 0
}
