package sysconfigservice

import (
	"testing"
	"time"
)

func TestVersionedCachePreventsStaleWriteAndExpires(t *testing.T) {
	var c versionedCache[string]
	now := time.Now()

	// 1. 读端获取 gen=0 后被写端 invalidate（gen=1），读端延迟回填必须被丢弃。
	_, startGen, hit := c.load(now)
	if hit {
		t.Fatal("初始缓存应未命中")
	}
	c.invalidate()
	c.storeIfGen(startGen, "stale-value", time.Minute, now)
	if _, _, hit := c.load(now); hit {
		t.Fatal("过期代际的延迟回填不得写入缓存")
	}

	// 2. 正确代际写入后在 TTL 内命中，过期后失效。
	_, gen, _ := c.load(now)
	c.storeIfGen(gen, "fresh-value", 10*time.Second, now)
	got, _, hit := c.load(now.Add(5 * time.Second))
	if !hit || got != "fresh-value" {
		t.Fatalf("TTL 内应命中 fresh-value，实际 hit=%v val=%q", hit, got)
	}
	if _, _, hit := c.load(now.Add(11 * time.Second)); hit {
		t.Fatal("超过 TTL 后应重新回源")
	}
}
