package pageservice

import (
	"testing"
	"time"
)

func TestPageProjectCacheEvictsExpiredAndBoundsSize(t *testing.T) {
	c := newPageProjectCache()
	now := time.Unix(1700000000, 0)
	c.set("expired", "p0", now.Add(-2*pageProjectCacheTTL))
	c.set("live", "p1", now)
	if got := c.get("expired", now); got != "" {
		t.Fatalf("过期项应被淘汰，实际 %q", got)
	}
	if got := c.get("live", now); got != "p1" {
		t.Fatalf("未过期项应命中，实际 %q", got)
	}
	for i := 0; i < pageProjectCacheMaxSize+50; i++ {
		id := "page-" + time.Duration(i).String()
		c.set(id, "p", now.Add(time.Duration(i)*time.Second))
	}
	c.mu.Lock()
	size := len(c.entries)
	c.mu.Unlock()
	if size > pageProjectCacheMaxSize {
		t.Fatalf("缓存容量必须有上限 %d，实际 %d", pageProjectCacheMaxSize, size)
	}
}
