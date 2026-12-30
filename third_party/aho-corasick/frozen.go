package aho_corasick

// frozenNFA 只用于构造结束后的只读匹配。按状态编号连续保存边和匹配结果，
// 每个状态与下一个状态的起点划定区间，尾部哨兵给出最后一个区间的终点。
type frozenNFA struct {
	nodes   []frozenNode
	labels  []byte
	edges   []uint32
	outputs []pattern
}

type frozenNode struct {
	fail, edge, output uint32
}

// 状态表还要多存一个哨兵。偏移量需要能同时表示为 uint32 和本机切片下标。
func fitsFrozen(states, edges, outputs uint64) bool {
	const maxInt = uint64(^uint(0) >> 1)
	const maxIndex = uint64(^uint32(0))
	return states < maxInt && states <= maxIndex &&
		edges <= maxInt && edges <= maxIndex &&
		outputs <= maxInt && outputs <= maxIndex
}

func (n *iNFA) freeze() {
	var edges, outputs uint64
	for _, s := range n.states {
		if s.trans.sparse != nil {
			edges += uint64(len(s.trans.sparse.inner))
		} else {
			edges += uint64(len(s.trans.dense.inner))
		}
		outputs += uint64(len(s.matches))
	}
	// 超大字典保留构造期表示，避免截断、拒收或丢失匹配结果。
	if !fitsFrozen(uint64(len(n.states)), edges, outputs) {
		return
	}
	f := &frozenNFA{
		nodes:   make([]frozenNode, len(n.states)+1),
		edges:   make([]uint32, 0, edges),
		labels:  make([]byte, edges),
		outputs: make([]pattern, 0, outputs),
	}
	for i, s := range n.states {
		f.nodes[i] = frozenNode{uint32(s.fail), uint32(len(f.edges)), uint32(len(f.outputs))}
		f.outputs = append(f.outputs, s.matches...)
		if s.trans.sparse != nil {
			for _, edge := range s.trans.sparse.inner {
				f.labels[len(f.edges)] = edge.b
				f.edges = append(f.edges, uint32(edge.s))
			}
		} else {
			for _, target := range s.trans.dense.inner {
				f.edges = append(f.edges, uint32(target))
			}
		}
	}
	f.nodes[len(n.states)] = frozenNode{edge: uint32(edges), output: uint32(outputs)}
	n.frozen = f
	n.states = nil
}

func (f *frozenNFA) nextState(id stateID, b byte) stateID {
	for {
		node := f.nodes[id]
		end := f.nodes[id+1].edge
		next := failedStateID
		// setNextState 按字节升序去重。恰好 256 项时，稀疏表也可按字节直接定位。
		if end-node.edge == 256 {
			next = stateID(f.edges[node.edge+uint32(b)])
		} else {
			for i := node.edge; i < end; i++ {
				if f.labels[i] == b {
					next = stateID(f.edges[i])
					break
				}
			}
		}
		if next != failedStateID {
			return next
		}
		id = stateID(node.fail)
	}
}
