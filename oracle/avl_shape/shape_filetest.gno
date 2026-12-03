// PKGPATH: gno.land/r/gnoprove/oracle/avl_shape/runshape
package runshape

import (
	"fmt"

	"gno.land/p/nt/avl/v0"
)

var keys = []string{
	"k00", "k01", "k02", "k03", "k04", "k05", "k06", "k07", "k08", "k09",
	"k10", "k11", "k12", "k13", "k14", "k15", "k16", "k17", "k18", "k19",
	"k20", "k21", "k22", "k23", "k24", "k25", "k26", "k27", "k28", "k29",
	"k30", "k31", "k32", "k33", "k34", "k35", "k36", "k37", "k38", "k39",
}

func main() {
	tree := avl.NewTree()
	model := make(map[string]int64)
	state := int64(20260206)
	next := func() int64 {
		state = (state*1103515245 + 12345) % 2147483648
		return state
	}
	for op := 0; op < 360; op++ {
		r := next()
		key := keys[int(r%int64(len(keys)))]
		if r%3 == 0 {
			delete(model, key)
			tree.Remove(key)
		} else {
			val := r % 97
			model[key] = val
			tree.Set(key, val)
		}
		check(op, tree, model, keys)
	}
	println("avl shape: 360 ops kept leaves strictly increasing and count == Size")
}

// check panics at the first Set/Remove after which the tree and the model
// disagree: a shared node repeats a key and a cycle never ends.
func check(op int, tree *avl.Tree, model map[string]int64, keys []string) {
	prev, first, n := "", true, 0
	tree.Iterate("", "", func(k string, _ any) bool {
		if !first && !(prev < k) {
			panic(fmt.Sprintf("op %d: leaves not increasing: %s then %s", op, prev, k))
		}
		first = false
		prev = k
		n++
		if n > 10000 {
			panic(fmt.Sprintf("op %d: Iterate does not end", op))
		}
		return false
	})
	if n != tree.Size() {
		panic(fmt.Sprintf("op %d: visited %d leaves, Size %d", op, n, tree.Size()))
	}
	if n != len(model) {
		panic(fmt.Sprintf("op %d: visited %d leaves, model %d", op, n, len(model)))
	}
	for _, k := range keys {
		v, ok := model[k]
		if tree.Has(k) != ok {
			panic(fmt.Sprintf("op %d: Has(%s) disagrees with the model", op, k))
		}
		got := tree.Get(k)
		if !ok {
			if got != nil {
				panic(fmt.Sprintf("op %d: Get(%s) returned a value for a removed key", op, k))
			}
			continue
		}
		if got == nil || got.(int64) != v {
			panic(fmt.Sprintf("op %d: Get(%s) disagrees with the model", op, k))
		}
	}
}

// Output:
// avl shape: 360 ops kept leaves strictly increasing and count == Size
