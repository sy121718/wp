package cache

// SIEVE 淘汰核心（NSDI'24）：插入、命中、淘汰都是 O(1)。
//
// 与 LRU 的关键差异：命中只把节点标成 visited，不移动链表节点；淘汰由一个
// 从 tail 向 head 推进的 hand 指针完成——遇到 visited 就清零并前移，遇到
// 未访问的节点才真正淘汰。这样一次性全表扫描只会给每个节点打一次标记，
// 不会把真正的热点挤出去（LRU 在这种扫描下会被完全冲掉）。
//
// 本类型不是并发安全的：所有调用都必须由所属分片的 sync.Mutex 保护。
type sieveNode[K comparable, V any] struct {
	key     K
	val     V
	visited bool
	prev    *sieveNode[K, V] // 指向更新的一侧（head 方向）
	next    *sieveNode[K, V] // 指向更旧的一侧（tail 方向）
}

type sieveStore[K comparable, V any] struct {
	items    map[K]*sieveNode[K, V]
	head     *sieveNode[K, V]
	tail     *sieveNode[K, V]
	hand     *sieveNode[K, V]
	capacity int
}

func newSieveStore[K comparable, V any](capacity int) *sieveStore[K, V] {
	if capacity < 1 {
		capacity = 1
	}
	return &sieveStore[K, V]{
		items:    make(map[K]*sieveNode[K, V], capacity),
		capacity: capacity,
	}
}

func (s *sieveStore[K, V]) len() int {
	return len(s.items)
}

// get 读取并标记 visited；命中不移动链表节点。
func (s *sieveStore[K, V]) get(key K) (V, bool) {
	if n, ok := s.items[key]; ok {
		n.visited = true
		return n.val, true
	}
	var zero V
	return zero, false
}

// peek 只读，不改 visited。
func (s *sieveStore[K, V]) peek(key K) (V, bool) {
	if n, ok := s.items[key]; ok {
		return n.val, true
	}
	var zero V
	return zero, false
}

// set 写入键值；容量已满时先按 SIEVE 规则淘汰一个节点并返回它。
func (s *sieveStore[K, V]) set(key K, val V) (evicted bool, evictKey K, evictVal V) {
	if n, ok := s.items[key]; ok {
		n.val = val
		n.visited = true
		return false, evictKey, evictVal
	}

	if len(s.items) >= s.capacity {
		evicted, evictKey, evictVal = s.evictOne()
	}

	n := &sieveNode[K, V]{key: key, val: val}
	s.pushHead(n)
	s.items[key] = n
	return evicted, evictKey, evictVal
}

// evictOne 按 SIEVE 规则淘汰一个未访问节点。
func (s *sieveStore[K, V]) evictOne() (bool, K, V) {
	var zeroKey K
	var zeroVal V

	s.ensureHand()
	for s.hand != nil {
		if s.hand.visited {
			s.hand.visited = false
			s.hand = s.hand.prev
			continue
		}
		victim := s.hand
		// 先挪 hand 再摘链：unlink 会清掉 victim 的前后指针。
		s.hand = victim.prev
		s.unlink(victim)
		delete(s.items, victim.key)
		if s.hand == nil {
			s.hand = s.tail
		}
		return true, victim.key, victim.val
	}

	// 理论上不可达（链表非空时 hand 必能落到某个节点），保守兜底淘汰 tail。
	if s.tail != nil {
		victim := s.tail
		s.hand = victim.prev
		s.unlink(victim)
		delete(s.items, victim.key)
		if s.hand == nil {
			s.hand = s.tail
		}
		return true, victim.key, victim.val
	}
	return false, zeroKey, zeroVal
}

// ensureHand 在 hand 失效（为空或已不在表中）时把它复位到 tail。
func (s *sieveStore[K, V]) ensureHand() {
	if s.hand == nil {
		s.hand = s.tail
		return
	}
	if _, ok := s.items[s.hand.key]; !ok {
		s.hand = s.tail
	}
}

// delete 移除节点；若待删节点正好是 hand，先把 hand 前移，避免悬空指针。
func (s *sieveStore[K, V]) delete(key K) bool {
	n, ok := s.items[key]
	if !ok {
		return false
	}
	if s.hand == n {
		s.hand = n.prev
	}
	s.unlink(n)
	delete(s.items, key)
	if s.hand == nil {
		s.hand = s.tail
	}
	return true
}

// deleteExpired 清理已过期节点，返回清理条数，供后台 Janitor 使用。
func (s *sieveStore[K, V]) deleteExpired(nowNano int64, isExpired func(V, int64) bool) int {
	removed := 0
	for k, n := range s.items {
		if !isExpired(n.val, nowNano) {
			continue
		}
		if s.hand == n {
			s.hand = n.prev
		}
		s.unlink(n)
		delete(s.items, k)
		removed++
	}
	if s.hand == nil {
		s.hand = s.tail
	}
	s.ensureHand()
	return removed
}

func (s *sieveStore[K, V]) clear() {
	s.items = make(map[K]*sieveNode[K, V], s.capacity)
	s.head, s.tail, s.hand = nil, nil, nil
}

func (s *sieveStore[K, V]) pushHead(n *sieveNode[K, V]) {
	n.prev = nil
	n.next = s.head
	if s.head != nil {
		s.head.prev = n
	}
	s.head = n
	if s.tail == nil {
		s.tail = n
	}
}

func (s *sieveStore[K, V]) unlink(n *sieveNode[K, V]) {
	if n.prev != nil {
		n.prev.next = n.next
	} else {
		s.head = n.next
	}
	if n.next != nil {
		n.next.prev = n.prev
	} else {
		s.tail = n.prev
	}
	n.prev, n.next = nil, nil
}
