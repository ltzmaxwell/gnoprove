package avl

type ITree interface {
	// read operations

	Size() int
	Has(key string) bool
	Get(key string) any
	GetByIndex(index int) (key string, value any)
	Iterate(start, end string, cb IterCbFn) bool
	ReverseIterate(start, end string, cb IterCbFn) bool
	IterateByOffset(offset int, count int, cb IterCbFn) bool
	ReverseIterateByOffset(offset int, count int, cb IterCbFn) bool

	// write operations

	Set(key string, value any) (updated bool)
	Remove(key string) (value any, removed bool)
}

type IterCbFn func(key string, value any) bool

//----------------------------------------
// Tree

// The zero struct can be used as an empty tree.
type Tree struct {
	node *Node
}

// NewTree creates a new empty AVL tree.
func NewTree() *Tree {
	return &Tree{
		node: nil,
	}
}

// Size returns the number of key-value pair in the tree.
func (tree *Tree) Size() int {
	return tree.node.Size()
}

// Has checks whether a key exists in the tree.
// It returns true if the key exists, otherwise false.
func (tree *Tree) Has(key string) (has bool) {
	return tree.node.Has(key)
}

// Get retrieves the value associated with the given key.
// It returns the value if the key exists, or nil if it doesn't.
// Note that a key stored with a nil value is indistinguishable
// from an absent key; use Has to check for existence.
// This allows for a simpler usage pattern with type assertions:
//
//	if value, ok := tree.Get("key").(MyType); ok {
//	    // use value
//	}
// @ requires acc(TreeMem(tree), 1/2)
// @ requires treeSorted(tree)
// @ ensures  acc(TreeMem(tree), 1/2)
// @ ensures  treeSize(tree) == old(treeSize(tree))
// @ ensures  treeHeight(tree) == old(treeHeight(tree))
// @ ensures  treeSorted(tree)
// @ ensures  treeBalanced(tree) == old(treeBalanced(tree))
// @ ensures  old(treeNoNil(tree)) ==> treeNoNil(tree)
// @ ensures  same(result, old(treeValueAt(tree, key)))
// @ ensures  forall k string :: {treeInTree(tree, k)} treeInTree(tree, k) == old(treeInTree(tree, k))
// @ ensures  forall k string :: {treeValueAt(tree, k)} same(treeValueAt(tree, k), old(treeValueAt(tree, k)))
// @ decreases
func (tree *Tree) Get(key string) any {
	// @ unfold acc(TreeMem(tree), 1/2)
	// @ assert tree.node == nil || sorted(tree.node)
	// @ assert sortedOrd(tree.node, "", false, "", false)
	// @ assert tree.node == nil || ordered(tree.node, "", false, "", false)
	_, value, _ := tree.node.Get(key)
	// @ assert tree.node == nil || ordered(tree.node, "", false, "", false)
	// @ assert orderedSorted(tree.node)
	// @ assert tree.node == nil || sorted(tree.node)
	// @ fold acc(TreeMem(tree), 1/2)
	// @ assert treeSorted(tree)
	// @ assert old(treeNoNil(tree)) ==> treeNoNil(tree)
	return value
}

// GetByIndex retrieves the key-value pair at the specified index in the tree.
// It returns the key and value at the given index.
func (tree *Tree) GetByIndex(index int) (key string, value any) {
	return tree.node.GetByIndex(index)
}

// Set inserts a key-value pair into the tree.
// If the key already exists, the value will be updated.
// It returns a boolean indicating whether the key was newly inserted or updated.
// @ requires owns(TreeMem(tree))
// @ requires treeSize(tree) < MaxSize()
// @ requires treeSorted(tree)
// @ ensures  owns(TreeMem(tree))
// @ ensures  treeSorted(tree)
// @ ensures  updated == old(treeInTree(tree, key))
// @ ensures  forall k string :: {treeInTree(tree, k)} treeInTree(tree, k) == (k == key || old(treeInTree(tree, k)))
// @ ensures  forall k string :: {treeValueAt(tree, k)} same(treeValueAt(tree, k), ite(k == key, value, old(treeValueAt(tree, k))))
// @ ensures  value != nil && old(treeNoNil(tree)) ==> treeNoNil(tree)
// @ ensures  treeSize(tree) == ite(updated, old(treeSize(tree)), old(treeSize(tree)) + 1)
// @ ensures  treeHeight(tree) <= old(treeHeight(tree)) + 1
// @ decreases
func (tree *Tree) Set(key string, value any) (updated bool) {
	// @ unfold owns(TreeMem(tree))
	// @ assert tree.node == nil || sorted(tree.node)
	newnode, updated := tree.node.Set(key, value)
	// @ assert updated == old(treeInTree(tree, key))
	tree.node = newnode
	// @ fold owns(TreeMem(tree))
	// @ assert treeSorted(tree)
	// @ assert forall k string :: {treeInTree(tree, k)} treeInTree(tree, k) == (k == key || old(treeInTree(tree, k)))
	// @ assert forall k string :: {treeValueAt(tree, k)} same(treeValueAt(tree, k), ite(k == key, value, old(treeValueAt(tree, k))))
	// @ assert value != nil && old(treeNoNil(tree)) ==> treeNoNil(tree)
	return updated
}

// Remove removes a key-value pair from the tree.
// It returns the removed value and a boolean indicating whether the key was found and removed.
// @ requires owns(TreeMem(tree))
// @ requires treeSorted(tree)
// @ ensures  owns(TreeMem(tree))
// @ ensures  treeSorted(tree)
// @ ensures  removed == old(treeInTree(tree, key))
// @ ensures  removed ==> same(value, old(treeValueAt(tree, key)))
// @ ensures  !removed ==> value == nil
// @ ensures  forall k string :: {treeInTree(tree, k)} treeInTree(tree, k) == (k != key && old(treeInTree(tree, k)))
// @ ensures  forall k string :: {treeValueAt(tree, k)} same(treeValueAt(tree, k), ite(k == key, nil, old(treeValueAt(tree, k))))
// @ ensures  treeSize(tree) == ite(removed, old(treeSize(tree)) - 1, old(treeSize(tree)))
// @ ensures  treeHeight(tree) <= old(treeHeight(tree))
// @ ensures  old(treeNoNil(tree)) ==> treeNoNil(tree)
// @ decreases
func (tree *Tree) Remove(key string) (value any, removed bool) {
	// @ unfold owns(TreeMem(tree))
	// @ assert tree.node == nil || sorted(tree.node)
	newnode, _, value, removed := tree.node.Remove(key)
	// @ assert removed == old(treeInTree(tree, key))
	tree.node = newnode
	// @ fold owns(TreeMem(tree))
	// @ assert treeSorted(tree)
	// @ assert forall k string :: {treeInTree(tree, k)} treeInTree(tree, k) == (k != key && old(treeInTree(tree, k)))
	// @ assert forall k string :: {treeValueAt(tree, k)} same(treeValueAt(tree, k), ite(k == key, nil, old(treeValueAt(tree, k))))
	// @ assert treeSize(tree) == ite(removed, old(treeSize(tree)) - 1, old(treeSize(tree)))
	// @ assert treeHeight(tree) <= old(treeHeight(tree))
	// @ assert old(treeNoNil(tree)) ==> treeNoNil(tree)
	return value, removed
}

// Iterate performs an in-order traversal of the tree within the specified key range.
// It calls the provided callback function for each key-value pair encountered.
// If the callback returns true, the iteration is stopped.
// @ requires cb is IterCb
// @ requires owns(tree.node) && reads(tree.node.key) && reads(tree.node.value)
// @ ensures  owns(tree.node) && reads(tree.node.key) && reads(tree.node.value)
func (tree *Tree) Iterate(start, end string, cb IterCbFn) bool {
	return tree.node.TraverseInRange(start, end, true, true,
		func(node *Node) bool {
			return cb(node.Key(), node.Value())
		},
	)
}

// ReverseIterate performs a reverse in-order traversal of the tree within the specified key range.
// It calls the provided callback function for each key-value pair encountered.
// If the callback returns true, the iteration is stopped.
func (tree *Tree) ReverseIterate(start, end string, cb IterCbFn) bool {
	return tree.node.TraverseInRange(start, end, false, true,
		func(node *Node) bool {
			return cb(node.Key(), node.Value())
		},
	)
}

// IterateByOffset performs an in-order traversal of the tree starting from the specified offset.
// It calls the provided callback function for each key-value pair encountered, up to the specified count.
// If the callback returns true, the iteration is stopped.
func (tree *Tree) IterateByOffset(offset int, count int, cb IterCbFn) bool {
	return tree.node.TraverseByOffset(offset, count, true, true,
		func(node *Node) bool {
			return cb(node.Key(), node.Value())
		},
	)
}

// ReverseIterateByOffset performs a reverse in-order traversal of the tree starting from the specified offset.
// It calls the provided callback function for each key-value pair encountered, up to the specified count.
// If the callback returns true, the iteration is stopped.
func (tree *Tree) ReverseIterateByOffset(offset int, count int, cb IterCbFn) bool {
	return tree.node.TraverseByOffset(offset, count, false, true,
		func(node *Node) bool {
			return cb(node.Key(), node.Value())
		},
	)
}

// Verify that Tree implements TreeInterface
var _ ITree = (*Tree)(nil)
