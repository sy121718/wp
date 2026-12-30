// go_wp 针对集合键折叠、计数及复用的回归测试。
// SPDX-License-Identifier: Apache-2.0

package collections

import (
	"slices"
	"strconv"
	"testing"

	utils "github.com/corazawaf/coraza/v3/internal/strings"
	"github.com/corazawaf/coraza/v3/types/variables"
)

func TestCanonicalCollectionKey(t *testing.T) {
	for _, key := range []string{"", "id", "a-z09_!", "Set-Cookie", "Kelvin", "世界", "\xffAÉ"} {
		if got, want := lowerKey(key), utils.ToLower(key); got != want {
			t.Fatalf("键 %q 得到 %q，预期 %q", key, got, want)
		}
		m := NewMap(variables.TX)
		m.SetIndex(key, 0, "first")
		m.SetIndex(utils.ToLower(key), 0, "second")
		m.SetIndex(key, 1, "third")
		if got := m.Get(key); !slices.Equal(got, []string{"second", "third"}) || len(m.FindAll()) != 2 {
			t.Fatalf("同键覆盖和追加后结果异常，键 %q，结果 %v", key, got)
		}
	}
	sensitive := NewCaseSensitiveKeyMap(variables.TX)
	sensitive.SetIndex("X", 0, "A")
	sensitive.SetIndex("x", 0, "B")
	if len(sensitive.FindAll()) != 2 {
		t.Fatal("区分大小写的集合合并了不同键")
	}
}

func TestCollectionTotalsAndRetainedKeys(t *testing.T) {
	m := NewNamedCollection(variables.ArgsGet)
	m.Set("a", nil)
	m.SetIndex("A", 0, "one")
	m.Add("a", "two")
	m.Add("b", "three")
	m.AddAlias("alias", "four")
	held := m.FindAll()
	names := m.Names(variables.ArgsGetNames)
	if len(held) != 3 || len(names.FindAll()) != 4 || held[0].Key() != "A" || held[1].Key() != "a" || held[2].Key() != "b" {
		t.Fatal("重复键、别名或插入顺序有误")
	}
	old := m.data["a"]
	m.Set("a", []string{"short"})
	if old[1] != (keyValue{}) || len(m.FindAll()) != 2 || held[1].Value() != "two" {
		t.Fatal("缩短值数组后保留了旧引用或改变了快照")
	}
	keys := m.keys
	m.Remove("b")
	if keys[1] != "" || len(names.FindAll()) != 2 || m.TotalSize() != len("ashort") {
		t.Fatal("删除后未清空尾项或计数错误")
	}
	m.Reset()
	if keys[0] != "" || len(names.FindAll()) != 0 || m.TotalValues() != 0 {
		t.Fatal("重置后保留了旧引用或计数")
	}
	for i := 0; i <= maxRetainedKeys; i++ {
		m.Add(strconv.Itoa(i), "v")
	}
	m.Reset()
	if cap(m.keys) != 0 {
		t.Fatal("过大的键切片未释放")
	}
}
