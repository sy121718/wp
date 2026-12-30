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
	return &sieveStore[K, V]{capacity: capacity}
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

	// 空分片只保留容量。首次写入时再按完整容量预留，避免填充过程中反复扩表。
	if s.items == nil {
		s.items = make(map[K]*sieveNode[K, V], s.capacity)
	} else if len(s.items) >= s.capacity {
		evicted, evictKey, evictVal = s.evictOne()
	}

	n := &sieveNode[K, V]{key: key, val: val}
	s.pushHead(n)
	s.items[key] = n
	return evicted, evictKey, evictVal
}

// evictOne 按 SIEVE 规则淘汰一个未访问节点。
//
// 扫描方向：hand 沿 prev（tail → head，即从最旧往最新）推进，遇到 visited 就清零并
// 继续，遇到未访问节点才淘汰。扫到 head 后必须绕回 tail 继续——否则一次全表
// visited 的清扫会停在新旧方向的尽头，退化到「无条件淘汰 tail」，把刚被访问过的
// 热点直接踢掉，而且后半段的 visited 标记留在原地不清理。
//
// 防死循环：绕回后第一圈已把所有标记清零，第二圈必定能选中一个节点，因此
// 2*capacity+1 次比较是足够的安全上限；真越过上限说明 hand/visited 维护被改坏，
// 此时退化为淘汰 tail 而不是空转。
func (s *sieveStore[K, V]) evictOne() (bool, K, V) {
	if len(s.items) == 0 {
		return false, zeroKeyOf[K](), zeroValOf[V]()
	}

	s.ensureHand()

	limit := 2*s.capacity + 1
	for steps := 0; s.hand != nil && steps < limit; steps++ {
		if s.hand.visited {
			s.hand.visited = false
			s.hand = s.hand.prev
			if s.hand == nil {
				// 绕回最旧端，开始下一圈。
				s.hand = s.tail
			}
			continue
		}
		return s.unlinkVictim(s.hand)
	}

	// 仅在 hand/visited 维护被改坏（超出扫描上限仍选不出节点）时才会走到。
	return s.evictTail()
}

// unlinkVictim 摘除并返回被淘汰节点，同时把 hand 交给它的 prev（更旧侧不变量由 ensureHand 复核）。
func (s *sieveStore[K, V]) unlinkVictim(victim *sieveNode[K, V]) (bool, K, V) {
	s.hand = victim.prev
	s.unlink(victim)
	delete(s.items, victim.key)
	s.ensureHand()
	return true, victim.key, victim.val
}

// evictTail 无条件淘汰最旧节点，仅作不可达防御。
func (s *sieveStore[K, V]) evictTail() (bool, K, V) {
	if s.tail == nil {
		return false, zeroKeyOf[K](), zeroValOf[V]()
	}
	return s.unlinkVictim(s.tail)
}

func zeroKeyOf[K comparable]() K {
	var zero K
	return zero
}

func zeroValOf[V any]() V {
	var zero V
	return zero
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
	// 在定期清理时回收空表，避免普通删除和立即重写同一个键时反复分配。
	if len(s.items) == 0 {
		s.items = nil
	}
	return removed
}

func (s *sieveStore[K, V]) clear() {
	s.items = nil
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
