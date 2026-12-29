package captcha

import (
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"go_wp/pkg/facing"
)

func TestSharedImageAcrossInstances(t *testing.T) {
	server := miniredis.RunT(t)
	newNode := func() *CaptchaService {
		client := redis.NewClient(&redis.Options{Addr: server.Addr(), MaxRetries: -1, ContextTimeoutEnabled: true})
		t.Cleanup(func() {
			if err := client.Close(); err != nil {
				t.Error(err)
			}
		})
		images, err := NewSharedImages(client, strings.Repeat("a", 32))
		if err != nil {
			t.Fatal(err)
		}
		return &CaptchaService{config: &Config{SharedImages: images, Length: 6, ExpireTime: time.Minute}}
	}
	a, b := newNode(), newNode()
	issue := func() (string, string) {
		id, code, err := a.IssueDigits(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		return id, code
	}
	id, code := issue()
	raw, err := server.Get("gowp:login:image:" + id)
	if err != nil || strings.Contains(raw, code) {
		t.Fatal("答案未保护")
	}
	var accepted atomic.Int32
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Go(func() {
			ok, err := []*CaptchaService{a, b}[i%2].VerifyImage(t.Context(), id, code)
			if err != nil {
				t.Error(err)
			}
			if ok {
				accepted.Add(1)
			}
		})
	}
	wg.Wait()
	if accepted.Load() != 1 {
		t.Fatal("一次性消费失败", accepted.Load())
	}
	id, code = issue()
	for _, input := range []string{"invalid", code} {
		if ok, err := b.VerifyImage(t.Context(), id, input); ok || err != nil {
			t.Fatal("错答必须消耗题目")
		}
	}
	id, code = issue()
	server.FastForward(61 * time.Second)
	if ok, err := b.VerifyImage(t.Context(), id, code); ok || err != nil {
		t.Fatal("过期题目仍可用")
	}
	server.Close()
	_, _, err = b.GenerateImage(t.Context())
	if status, _ := facing.StatusOf(err); status != 503 {
		t.Fatal("故障仍签发验证码", err)
	}
	if ok, err := b.VerifyImage(t.Context(), id, code); ok || err == nil {
		t.Fatal("故障放行")
	}
}
