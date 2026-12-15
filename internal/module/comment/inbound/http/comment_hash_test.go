package commenthttp

import "testing"

func TestHashClientIPUsesPepper(t *testing.T) {
	a := hashClientIP("pepper-a", "203.0.113.9")
	b := hashClientIP("pepper-b", "203.0.113.9")
	if a == b {
		t.Fatal("不同 pepper 必须得到不同来源哈希")
	}
	if got := hashClientIP("pepper-a", "203.0.113.9"); got != a {
		t.Fatal("同一 pepper 与 IP 应得到稳定哈希")
	}
	if len(a) != 32 {
		t.Fatalf("来源哈希应为 16 字节 hex（32 字符），实际 %d", len(a))
	}
	if hashClientIP("pepper-a", "  ") != "" {
		t.Fatal("空 IP 应返回空串")
	}
}
