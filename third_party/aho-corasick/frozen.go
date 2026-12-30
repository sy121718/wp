package aho_corasick

// frozenNFA 只用于构造结束后的只读匹配。按状态编号连续保存边和匹配结果，
// 每个状态与下一个状态的起点划定区间，尾部哨兵给出最后一个区间的终点。
type frozenNFA struct {
	start   stateID
	first   [256]uint32
	classes [256]byte
	width   uint32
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

func (n *iNFA) freeze(fold bool) {
	// 构造器保证词表出现的每个字节都是独立的等价类，未出现的连续字节
	// 共享一列。忽略大小写时 buildTrie 总是成对写入同一目标，只保留小写边。
	classes := n.byteClasses.bytes
	width := n.byteClasses.alphabetLen()
	if fold {
		for b := byte('A'); b <= 'Z'; b++ {
			classes[b] = classes[toAsciiLowercase(b)]
		}
	}
	omit := func(b byte) bool { return fold && b >= 'A' && b <= 'Z' }
	var edges, outputs uint64
	for i, s := range n.states {
		outputs += uint64(len(s.matches))
		if stateID(i) == n.startID {
			continue
		}
		if s.trans.sparse != nil {
			for _, edge := range s.trans.sparse.inner {
				if !omit(edge.b) {
					edges++
				}
			}
		} else {
			edges += uint64(width)
		}
	}
	// 超大字典保留构造期表示，避免截断、拒收或丢失匹配结果。
	if !fitsFrozen(uint64(len(n.states)), edges, outputs) {
		return
	}
	f := &frozenNFA{
		start:   n.startID,
		classes: classes,
		width:   uint32(width),
		nodes:   make([]frozenNode, len(n.states)+1),
		edges:   make([]uint32, 0, edges),
		labels:  make([]byte, edges),
		outputs: make([]pattern, 0, outputs),
	}
	for i, s := range n.states {
		f.nodes[i] = frozenNode{uint32(s.fail), uint32(len(f.edges)), uint32(len(f.outputs))}
		f.outputs = append(f.outputs, s.matches...)
		if stateID(i) == n.startID {
			// 起始状态由构造器补齐所有字节，保留单独的直查表。
			for b := range f.first {
				f.first[b] = uint32(s.nextState(byte(b)))
			}
			continue
		}
		if s.trans.sparse != nil {
			for _, edge := range s.trans.sparse.inner {
				if omit(edge.b) {
					continue
				}
				f.labels[len(f.edges)] = classes[edge.b]
				f.edges = append(f.edges, uint32(edge.s))
			}
		} else {
			for b, target := range s.trans.dense.inner {
				if b > 0 && n.byteClasses.bytes[b] == n.byteClasses.bytes[b-1] {
					continue
				}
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
		if id == f.start {
			return stateID(f.first[b])
		}
		key := f.classes[b]
		node := f.nodes[id]
		end := f.nodes[id+1].edge
		next := failedStateID
		// setNextState 按字节升序去重。稀疏边覆盖全部等价类时也可按列直接定位。
		if end-node.edge == f.width {
			next = stateID(f.edges[node.edge+uint32(key)])
		} else {
			for i := node.edge; i < end; i++ {
				if f.labels[i] == key {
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
