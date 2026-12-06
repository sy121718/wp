package core

import (
	"testing"
	"unsafe"

	json "go_wp/pkg/jsonx"
)

func TestNodeLayoutAndDeterministicJSON(t *testing.T) {
	// Node 字段兼顾零内部对齐空洞与确定性 JSON 键序（AGENTS 不变量 5）。
	if got := unsafe.Sizeof(Node{}); got != 120 {
		t.Fatalf("core.Node Sizeof=%d，期望 120（仅允许末尾 bool 尾填充）", got)
	}
	n := &Node{
		ID:       "n1",
		Type:     "core.text",
		Props:    json.RawMessage(`{"text":"ok"}`),
		Children: []*Node{},
		Name:     "标题",
		Hidden:   true,
	}
	b1, err := json.Marshal(n)
	if err != nil {
		t.Fatal(err)
	}
	b2, err := json.Marshal(n)
	if err != nil {
		t.Fatal(err)
	}
	if string(b1) != string(b2) {
		t.Fatalf("Node 序列化不稳定：%s != %s", b1, b2)
	}
}
