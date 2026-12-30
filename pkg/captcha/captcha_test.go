package captcha

import (
	"fmt"
	"strings"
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

func TestMemoryStoreExactIDsAndOverwrites(t *testing.T) {
	store := &MemoryStore{maxEntries: 8}
	svc := &CaptchaService{store: store, config: &Config{ExpireTime: time.Minute}}
	const id = "0123456789abcdef0123456789abcdef"
	const short = "a\x00bcdef"
	svc.save(id, short)
	for _, key := range []string{"", strings.ToUpper(id), "x" + id[1:], "prefix_" + id, strings.Repeat("x", 1024)} {
		value := &Captcha{Code: "123", ExpiresAt: time.Now().Add(time.Minute)}
		store.Set(key, value)
		if got := store.Take(key); got != value {
			t.Fatalf("自定义 ID 长度 %d 未取回原值", len(key))
		}
	}
	first := store.Take(id)
	if first == nil || first.Code != short {
		t.Fatal("原题号被其他键覆盖，或答案字节丢失")
	}
	for _, code := range []string{"", short, "12345678", strings.Repeat("多字节", 50)} {
		svc.save(id, "old")
		svc.save(id, code)
		if got := store.Take(id); got == nil || got.Code != code || store.Take(id) != nil {
			t.Fatalf("覆盖后未能消费唯一答案，长度 %d", len(code))
		}
	}
	original := &Captcha{Code: "old", ExpiresAt: time.Now().Add(-time.Hour)}
	svc.save(id, "123")
	store.Set(id, original)
	if got := store.Take(id); got != original {
		t.Fatal("公开 Set 应保留原指针，Take 也应取回已过期的条目")
	}
	store.Set(id, original)
	svc.save(id, "456")
	if !svc.Verify(id, "456") || store.Take(id) != nil || first.Code != short {
		t.Fatal("覆盖外部条目后未能唯一消费，或影响先前取出的答案")
	}
}

func TestMemoryStoreBatchExpiry(t *testing.T) {
	const count = 256
	store := &MemoryStore{maxEntries: count}
	svc := &CaptchaService{store: store, config: &Config{}}
	for i := range count {
		svc.config.ExpireTime = time.Hour
		if i%3 == 0 {
			svc.config.ExpireTime = -time.Hour
		}
		id := fmt.Sprintf("%032x", i)
		if i%2 == 0 {
			svc.save(id, "123")
		} else {
			store.Set(id, &Captcha{Code: "123", ExpiresAt: time.Now().Add(svc.config.ExpireTime)})
		}
	}
	store.Set("trigger", &Captcha{ExpiresAt: time.Now().Add(time.Minute)})
	if store.Take("trigger") == nil {
		t.Fatal("集中清理后新题丢失")
	}
	for i := range count {
		got := store.Take(fmt.Sprintf("%032x", i))
		if (got == nil) != (i%3 == 0) || (got != nil && got.Code != "123") {
			t.Fatalf("集中清理后第 %d 项的存留或取值错误", i)
		}
	}
	h := &store.entries
	if h.Len() != 0 || len(h.positions) != 0 || len(h.custom) != 0 {
		t.Fatal("已消费或过期的验证码仍保留在索引中")
	}
	for _, e := range h.items[:cap(h.items)] {
		if e != (captchaEntry{}) {
			t.Fatal("已释放的槽位未清空")
		}
	}
}

func TestMemoryStoreUpdateAtCapacity(t *testing.T) {
	store := &MemoryStore{maxEntries: 2}
	svc := &CaptchaService{store: store, config: &Config{ExpireTime: time.Minute}}
	const id = "00000000000000000000000000000000"
	svc.save(id, "first")
	store.Set("second", &Captcha{ExpiresAt: time.Now().Add(2 * time.Minute)})
	svc.config.ExpireTime = 3 * time.Minute
	svc.save(id, "updated")
	if store.entries.Len() != 2 {
		t.Fatal("更新既有 ID 时不应淘汰其他条目")
	}
	store.Set("last", &Captcha{ExpiresAt: time.Now().Add(time.Minute)})
	if store.Take("second") != nil || !svc.Verify(id, "updated") || store.Take("last") == nil {
		t.Fatal("满表时应按更新后的到期时间淘汰已有项，且保留新题")
	}
}

type recordingStore struct {
	*MemoryStore
	writes int
}

func (s *recordingStore) Set(id string, value *Captcha) {
	s.writes++
	s.MemoryStore.Set(id, value)
}

func TestGeneratedCaptchasUseCustomStore(t *testing.T) {
	store := &recordingStore{MemoryStore: &MemoryStore{maxEntries: 4}}
	svc := &CaptchaService{store: store, config: &Config{ExpireTime: time.Minute, Length: 6}}
	if !svc.Verify(svc.Generate()) || !svc.Verify(svc.GenerateAlphanumeric()) || !svc.Verify(svc.GenerateWithPrefix("prefix")) {
		t.Fatal("自定义存储的数字、字母或前缀验证码未通过")
	}
	id, _, answer := svc.GenerateMath()
	if !svc.Verify(id, answer) || store.writes != 4 {
		t.Fatal("自定义存储必须收到每种题型的写入")
	}
}
