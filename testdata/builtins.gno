package demo

// Gno's builtins, modelled rather than stubbed: each one is emitted where
// it is used, with a contract that says what it does.

type Node struct {
	key  string
	size int
}

type Pair struct {
	inner Node
	tag   string
}

// new(T) is a fresh zeroed object, and the zeros are visible to the proof.
// @ ensures acc(res.key) && acc(res.size)
// @ ensures res.size == 0
func fresh() (res *Node) { return new(Node) }

// new of a non-struct is the one-cell object a pointer to it names.
// @ ensures acc(*res) && *res == 0
func cell() (res *int) { return new(int) }

// cap reads the capacity the header has carried since append needed it.
// @ requires acc(s, 1/2)
// @ ensures  acc(s, 1/2)
// @raw ensures res == s.slice_cap
func room(s []int) (res int) { return cap(s) }

// min and max fold into conditionals, variadic or not.
// @ ensures res == 3
func pick() (res int) { return min(3, 7) + max(-1, 0) }

// copy holds the destination for writing and the source for reading, so
// the two ranges cannot overlap.
// @ requires acc(d) && acc(sr, 1/2)
// @raw requires forall k: Int :: 0 <= k && k < d.slice_len ==> acc(aloc(d.slice_arr, d.slice_off + k).elem_Int)
// @raw requires forall k: Int :: 0 <= k && k < sr.slice_len ==> acc(aloc(sr.slice_arr, sr.slice_off + k).elem_Int, 1/2)
// @ ensures  acc(d) && acc(sr, 1/2)
// @raw ensures forall k: Int :: 0 <= k && k < d.slice_len ==> acc(aloc(d.slice_arr, d.slice_off + k).elem_Int)
// @raw ensures forall k: Int :: 0 <= k && k < sr.slice_len ==> acc(aloc(sr.slice_arr, sr.slice_off + k).elem_Int, 1/2)
// @ ensures  res >= 0
func dup(d []int, sr []int) (res int) { return copy(d, sr) }

// A nested struct field has no literal zero in Viper, so new builds one
// from its own fields' zeros.
// @ ensures acc(res.inner) && acc(res.tag)
// @raw ensures res.Pair_inner == Node_v_mk(Seq[Int](), 0)
func pair() (res *Pair) { return new(Pair) }
