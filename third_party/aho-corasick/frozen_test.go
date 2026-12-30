package aho_corasick

import (
	"math/rand"
	"testing"
)

func TestFrozenIndexLimits(t *testing.T) {
	const maxInt = uint64(^uint(0) >> 1)
	const maxIndex = uint64(^uint32(0))
	states, offsets := maxIndex, maxIndex
	if maxInt <= maxIndex {
		states, offsets = maxInt-1, maxInt
	}
	if !fitsFrozen(states, offsets, offsets) {
		t.Fatal("边界值应能完整保存")
	}
	if fitsFrozen(states+1, 0, 0) || fitsFrozen(0, offsets+1, 0) || fitsFrozen(0, 0, offsets+1) {
		t.Fatal("状态、哨兵或偏移越界时必须保留构造期表示")
	}
}

// 逐状态对照原有转移和匹配逻辑，同时覆盖重复项、包含关系与完整字节范围。
func TestFrozenSemantics(t *testing.T) {
	dict := [][]byte{[]byte("a"), []byte("A"), []byte("this"), []byte("his"), []byte("thistle"),
		[]byte("ø"), []byte("词库测试"), []byte("词库"), []byte("词库")}
	for i := 255; i >= 0; i-- {
		dict = append(dict, []byte{'a', 'b', 'c', 'd', 'e', 'f', 'g', byte(i)})
	}
	rng := rand.New(rand.NewSource(42))
	for i := 0; i < 1600; i++ {
		part := make([]byte, 1+rng.Intn(14))
		if _, err := rng.Read(part); err != nil {
			t.Fatal(err)
		}
		dict = append(dict, part)
	}
	var fullSparse bool
	for _, kind := range []matchKind{StandardMatch, LeftMostFirstMatch, LeftMostLongestMatch} {
		for _, fold := range []bool{false, true} {
			builder := newNFABuilder(kind, fold)
			n := builder.build(dict)
			if checkFrozen(t, n, fold) {
				fullSparse = true
			}
		}
	}
	if !fullSparse {
		t.Fatal("缺少覆盖全部 256 字节的稀疏表样本")
	}
}

// 小词表的未使用字节会合并成同一列。覆盖非连续字节、重复项、起始状态
// 自环关闭及匹配空串，检查只读表的列与编译器完整字节转移完全一致。
func TestFrozenByteClasses(t *testing.T) {
	for _, words := range [][][]byte{
		{[]byte("AbCd"), []byte("abAB"), []byte("ABcd"), []byte("cd"), {'A', 'b', 0}, {'a', 'B', 255}},
		{nil, []byte("a"), []byte("z"), []byte("aa")},
		nil,
	} {
		for _, kind := range []matchKind{StandardMatch, LeftMostFirstMatch, LeftMostLongestMatch} {
			for _, fold := range []bool{false, true} {
				for _, anchored := range []bool{false, true} {
					builder := newNFABuilder(kind, fold)
					builder.anchored = anchored
					n := builder.build(words)
					if n.byteClasses.isSingleton() {
						t.Fatal("未覆盖合并字节类")
					}
					checkFrozen(t, n, fold)
					if len(n.frozen.edges) >= 256*3 {
						t.Fatalf("小词表仍保留整行空列，转移数 %d", len(n.frozen.edges))
					}
				}
			}
		}
	}
}

func checkFrozen(t *testing.T, n *iNFA, fold bool) bool {
	t.Helper()
	var fullSparse bool
	original := *n
	n.freeze(fold)
	if n.states != nil || n.frozen == nil || n.IsValid(stateID(len(original.states))) {
		t.Fatal("构造期状态未清空或哨兵状态不正确")
	}
	for i, s := range original.states {
		id := stateID(i)
		if sp := s.trans.sparse; sp != nil && len(sp.inner) == 256 {
			fullSparse = true
		}
		if !n.IsValid(id) || n.MatchCount(id) != original.MatchCount(id) || n.IsMatchState(id) != s.isMatch() {
			t.Fatalf("状态 %d 匹配数变化", i)
		}
		if n.GetMatch(id, len(s.matches), 17) != nil {
			t.Fatal("输出索引越界")
		}
		for j := range s.matches {
			got, want := n.GetMatch(id, j, 17), original.GetMatch(id, j, 17)
			if got == nil || *got != *want {
				t.Fatalf("状态 %d 第 %d 个输出不一致", i, j)
			}
		}
		for b := 0; b < 256; b++ {
			got, want := n.NextState(id, byte(b)), original.NextState(id, byte(b))
			if got != want {
				t.Fatalf("模式 %d 折叠 %t 状态 %d 字节 %d 实际 %d 预期 %d", original.matchKind, fold, i, b, got, want)
			}
		}
	}
	return fullSparse
}
