package rulewithcurandamethodgivenoutlater

// @ use "std/realm"
// @ rule owner: total != old(total) ==> cur.Previous().Address() == boss
var total int

const boss = address("g1jg8mtutu9khhfwc4nxmuhcpftf0pajdhfvsqf5")

type I interface{ put(x int) }

func Set(cur realm, x int) {
	if cur.Previous().Address() != boss {
		return
	}
	var i I = one
	i.put(x)
}

func Total() int { return total }
