package cacheprovider

import (
	"strings"
	"testing"

	"github.com/alicebob/miniredis/v2"
)

func TestRedisClusterRejectsNonzeroDatabase(t *testing.T) {
	srv := miniredis.RunT(t)
	p := NewRedisProvider()
	t.Cleanup(func() {
		if err := p.Close(); err != nil {
			t.Error(err)
		}
	})
	if err := p.Init(Config{Addrs: []string{srv.Addr(), srv.Addr()}, DB: 15}); err == nil || !strings.Contains(err.Error(), "redis.db") || p.IsInited() {
		t.Fatal("多地址静默忽略逻辑库", err)
	}
	if err := p.Init(Config{Addrs: []string{srv.Addr()}, DB: 15}); err != nil {
		t.Fatal(err)
	}
	c, err := p.Client()
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Set(t.Context(), "test", "ok", 0).Err(); err != nil {
		t.Fatal(err)
	}
	if !srv.DB(15).Exists("test") || srv.DB(0).Exists("test") {
		t.Fatal("单地址应继续使用指定逻辑库")
	}
}
