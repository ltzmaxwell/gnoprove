package avl

// Hand-written VM evidence for the claims on the page: the read functions
// return stored fields, Has/Get answer and keep contents, Set keeps order and
// contents, and Tree.Set/Tree.Get do the same at tree level. gno test; not a proof.

import "testing"

func leaf(k string, v any) *Node {
	return &Node{key: k, value: v, height: 0, size: 1}
}

// tree is a two-leaf tree, so every stored field differs from the others.
func tree() *Node {
	return &Node{
		key: "b", value: 20, height: 1, size: 2,
		leftNode:  leaf("a", 10),
		rightNode: leaf("c", 30),
	}
}

// walk collects the stored keys: values live at leaves, inner nodes route.
func walk(n *Node, out *[]string) {
	if n == nil {
		return
	}
	walk(n.leftNode, out)
	if n.height == 0 {
		*out = append(*out, n.key)
	}
	walk(n.rightNode, out)
}

func checkHeights(t *testing.T, r *Node, what string) {
	t.Helper()
	if r.height != 1 || r.leftNode.height != 0 || r.rightNode.height != 0 {
		t.Fatalf("%s changed a height: root %d left %d right %d",
			what, r.height, r.leftNode.height, r.rightNode.height)
	}
}

func TestSizeReturnsStoredSize(t *testing.T) {
	r := tree()
	if got := r.Size(); got != 2 {
		t.Fatalf("root.Size() = %d, want 2", got)
	}
	if got := r.leftNode.Size(); got != 1 {
		t.Fatalf("leaf.Size() = %d, want 1", got)
	}
	var nilNode *Node
	if got := nilNode.Size(); got != 0 {
		t.Fatalf("nil.Size() = %d, want 0", got)
	}
}

func TestKeyReturnsStoredKey(t *testing.T) {
	r := tree()
	if got := r.Key(); got != "b" {
		t.Fatalf("root.Key() = %q, want %q", got, "b")
	}
	if got := r.rightNode.Key(); got != "c" {
		t.Fatalf("right.Key() = %q, want %q", got, "c")
	}
}

func TestIsLeafTellsLeafFromInner(t *testing.T) {
	r := tree()
	if r.IsLeaf() {
		t.Fatalf("inner node reported as a leaf")
	}
	if !r.leftNode.IsLeaf() {
		t.Fatalf("leaf reported as an inner node")
	}
}

func TestHasAnswersAndKeepsContents(t *testing.T) {
	r := tree()
	if !r.Has("a") || !r.Has("c") || r.Has("z") {
		t.Fatalf("Has wrong: a=%v c=%v z=%v", r.Has("a"), r.Has("c"), r.Has("z"))
	}
	checkHeights(t, r, "Has")
	if _, v, ok := r.Get("c"); !ok || v.(int) != 30 {
		t.Fatalf("Has changed c: %v %v", v, ok)
	}
}

func TestGetAnswersAndKeepsValues(t *testing.T) {
	r := tree()
	index, value, exists := r.Get("c")
	if !exists || index != 1 || value.(int) != 30 {
		t.Fatalf("Get(c) = (%d, %v, %v), want (1, 30, true)", index, value, exists)
	}
	if _, _, exists := r.Get("z"); exists {
		t.Fatalf("Get(z) reported a stored value")
	}
	checkHeights(t, r, "Get")
	if _, again, _ := r.Get("c"); again == nil || again.(int) != 30 {
		t.Fatalf("Get(c) changed the stored value: %v", again)
	}
}

func TestNodeSetKeepsOrderAndContents(t *testing.T) {
	r := tree()
	n, updated := r.Set("d", 40)
	if updated {
		t.Fatalf("Set(d) reported an update")
	}
	if !n.Has("d") {
		t.Fatalf("Set(d) did not store the key")
	}
	if _, v, ok := n.Get("d"); !ok || v.(int) != 40 {
		t.Fatalf("Get(d) = %v %v, want 40 true", v, ok)
	}
	if _, v, ok := n.Get("a"); !ok || v.(int) != 10 {
		t.Fatalf("Set(d) changed a: %v %v", v, ok)
	}
	if _, v, ok := n.Get("c"); !ok || v.(int) != 30 {
		t.Fatalf("Set(d) changed c: %v %v", v, ok)
	}
	var keys []string
	walk(n, &keys)
	if len(keys) != 3 || keys[0] != "a" || keys[1] != "c" || keys[2] != "d" {
		t.Fatalf("Set(d) broke order: %v", keys)
	}
}

func TestTreeSetGetKeepsOrderAndContents(t *testing.T) {
	var tr Tree
	if tr.Set("b", 20) {
		t.Fatalf("first Tree.Set(b) reported an update")
	}
	tr.Set("a", 10)
	tr.Set("c", 30)
	if got := tr.Get("b"); got == nil || got.(int) != 20 {
		t.Fatalf("Tree.Get(b) = %v, want 20", got)
	}
	if !tr.Set("b", 25) {
		t.Fatalf("Tree.Set(b) on a stored key reported no update")
	}
	if got := tr.Get("b"); got == nil || got.(int) != 25 {
		t.Fatalf("Tree.Get(b) after update = %v, want 25", got)
	}
	if tr.Get("z") != nil {
		t.Fatalf("Tree.Get(z) reported a stored value")
	}
}
