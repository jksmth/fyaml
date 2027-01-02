package filetree

import "go.yaml.in/yaml/v4"

func (o *TagOrigins) NextOrder() int {
	if o == nil {
		return 0
	}
	o.Seq++
	return o.Seq
}

func (o *TagOrigins) Stamp(n *yaml.Node, order int) {
	if o == nil || n == nil {
		return
	}
	if o.Order == nil {
		o.Order = map[*yaml.Node]int{}
	}
	o.Order[n] = order
	for _, child := range n.Content {
		o.Stamp(child, order)
	}
}

func (o *TagOrigins) NodeOrder(n *yaml.Node) int {
	if o == nil || n == nil {
		return 0
	}
	return o.Order[n]
}
