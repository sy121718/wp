package captcha

import (
	"testing"
	"time"
)

func TestVerifyDestroysCaptchaOnFailure(t *testing.T) {
	store := NewMemoryStore()
	defer func() { _ = store.Close() }()
	svc := &CaptchaService{store: store, config: &Config{Length: 6, ExpireTime: time.Minute}}
	id, code := svc.Generate()
	wrong := code + "x"
	if svc.Verify(id, wrong) {
		t.Fatal("错误验证码不应通过")
	}
	if store.Take(id) != nil {
		t.Fatal("校验失败后必须销毁该 captcha ID，防止反复猜测")
	}
	if svc.Verify(id, code) {
		t.Fatal("已销毁的 captcha ID 不能再次使用")
	}
}

func TestVerifyConsumesOnceConcurrently(t *testing.T) {
	store := NewMemoryStore()
	defer store.Close()
	svc := &CaptchaService{store: store, config: &Config{Length: 6, ExpireTime: time.Minute}}
	id, code := svc.Generate()
	start, done := make(chan struct{}), make(chan bool)
	for range 64 {
		go func() { <-start; done <- svc.Verify(id, code) }()
	}
	close(start)
	passed := 0
	for range 64 {
		if <-done {
			passed++
		}
	}
	if passed != 1 {
		t.Fatalf("并发通过次数 %d，预期 1", passed)
	}
}

func TestMemoryStoreEvictsOldestWhenFull(t *testing.T) {
	store := &MemoryStore{
		captchas:   make(map[string]*Captcha),
		maxEntries: 2,
		stopCh:     make(chan struct{}),
	}
	base := time.Now().Add(time.Minute)
	store.Set("oldest", &Captcha{Code: "111111", ExpiresAt: base})
	store.Set("newer", &Captcha{Code: "222222", ExpiresAt: base.Add(time.Minute)})
	store.Set("latest", &Captcha{Code: "333333", ExpiresAt: base.Add(2 * time.Minute)})

	if store.Take("oldest") != nil {
		t.Fatal("满表时应淘汰最早过期的条目")
	}
	if got := store.Take("latest"); got == nil || got.Code != "333333" {
		t.Fatalf("新写入的验证码必须保留且有效，实际 %+v", got)
	}
	if got := store.Take("newer"); got == nil || got.Code != "222222" {
		t.Fatalf("未最早过期的条目不应被误淘汰，实际 %+v", got)
	}
}
