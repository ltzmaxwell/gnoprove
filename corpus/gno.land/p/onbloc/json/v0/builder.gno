package json

type NodeBuilder struct {
	node *Node
}

// @ ensures result != nil
func Builder() *NodeBuilder {
	return &NodeBuilder{node: ObjectNode("", nil)}
}

// The Write* methods mutate their builder through same-package node helpers
// that carry no contract here, so each promises only that it returns itself.
// @ requires b != nil
// @ requires b.node != nil
// @ requires reads(b.node)
// @ ensures  result == b
func (b *NodeBuilder) WriteString(key, value string) *NodeBuilder {
	b.node.AppendObject(key, StringNode("", value))
	return b
}

// @ requires b != nil
// @ requires b.node != nil
// @ requires reads(b.node)
// @ ensures  result == b
func (b *NodeBuilder) WriteNumber(key string, value float64) *NodeBuilder {
	b.node.AppendObject(key, NumberNode("", value))
	return b
}

// @ requires b != nil
// @ requires b.node != nil
// @ requires reads(b.node)
// @ ensures  result == b
func (b *NodeBuilder) WriteBool(key string, value bool) *NodeBuilder {
	b.node.AppendObject(key, BoolNode("", value))
	return b
}

// @ requires b != nil
// @ requires b.node != nil
// @ requires reads(b.node)
// @ ensures  result == b
func (b *NodeBuilder) WriteNull(key string) *NodeBuilder {
	b.node.AppendObject(key, NullNode(""))
	return b
}

// @ requires b != nil
// @ requires b.node != nil
// @ requires fn != nil
// @ requires reads(b.node)
// @ ensures  result == b
func (b *NodeBuilder) WriteObject(key string, fn func(*NodeBuilder)) *NodeBuilder {
	nestedBuilder := &NodeBuilder{node: ObjectNode("", nil)}
	fn(nestedBuilder)
	b.node.AppendObject(key, nestedBuilder.node)
	return b
}

// @ requires b != nil
// @ requires b.node != nil
// @ requires fn != nil
// @ requires reads(b.node)
// @ ensures  result == b
func (b *NodeBuilder) WriteArray(key string, fn func(*ArrayBuilder)) *NodeBuilder {
	arrayBuilder := &ArrayBuilder{nodes: []*Node{}}
	fn(arrayBuilder)
	b.node.AppendObject(key, ArrayNode("", arrayBuilder.nodes))
	return b
}

// @ requires b != nil
// @ requires reads(b.node)
// @ ensures  reads(b.node) && result == b.node
func (b *NodeBuilder) Node() *Node {
	return b.node
}

type ArrayBuilder struct {
	nodes []*Node
}

// @ requires ab != nil
// @ requires owns(ab.nodes)
// @ ensures  owns(ab.nodes) && result == ab && len(ab.nodes) == old(len(ab.nodes)) + 1
func (ab *ArrayBuilder) WriteString(value string) *ArrayBuilder {
	ab.nodes = append(ab.nodes, StringNode("", value))
	return ab
}

// @ requires ab != nil
// @ requires owns(ab.nodes)
// @ ensures  owns(ab.nodes) && result == ab && len(ab.nodes) == old(len(ab.nodes)) + 1
func (ab *ArrayBuilder) WriteNumber(value float64) *ArrayBuilder {
	ab.nodes = append(ab.nodes, NumberNode("", value))
	return ab
}

// @ requires ab != nil
// @ requires owns(ab.nodes)
// @ ensures  owns(ab.nodes) && result == ab && len(ab.nodes) == old(len(ab.nodes)) + 1
func (ab *ArrayBuilder) WriteInt(value int) *ArrayBuilder {
	return ab.WriteNumber(float64(value))
}

// @ requires ab != nil
// @ requires owns(ab.nodes)
// @ ensures  owns(ab.nodes) && result == ab && len(ab.nodes) == old(len(ab.nodes)) + 1
func (ab *ArrayBuilder) WriteBool(value bool) *ArrayBuilder {
	ab.nodes = append(ab.nodes, BoolNode("", value))
	return ab
}

// @ requires ab != nil
// @ requires owns(ab.nodes)
// @ ensures  owns(ab.nodes) && result == ab && len(ab.nodes) == old(len(ab.nodes)) + 1
func (ab *ArrayBuilder) WriteNull() *ArrayBuilder {
	ab.nodes = append(ab.nodes, NullNode(""))
	return ab
}

// @ requires ab != nil
// @ requires fn != nil
// @ requires owns(ab.nodes)
// @ ensures  owns(ab.nodes) && result == ab && len(ab.nodes) == old(len(ab.nodes)) + 1
func (ab *ArrayBuilder) WriteObject(fn func(*NodeBuilder)) *ArrayBuilder {
	nestedBuilder := &NodeBuilder{node: ObjectNode("", nil)}
	fn(nestedBuilder)
	ab.nodes = append(ab.nodes, nestedBuilder.node)
	return ab
}

// @ requires ab != nil
// @ requires fn != nil
// @ requires owns(ab.nodes)
// @ ensures  owns(ab.nodes) && result == ab && len(ab.nodes) == old(len(ab.nodes)) + 1
func (ab *ArrayBuilder) WriteArray(fn func(*ArrayBuilder)) *ArrayBuilder {
	nestedArrayBuilder := &ArrayBuilder{nodes: []*Node{}}
	fn(nestedArrayBuilder)
	ab.nodes = append(ab.nodes, ArrayNode("", nestedArrayBuilder.nodes))
	return ab
}
