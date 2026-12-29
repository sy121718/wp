package auth

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/pquerna/otp/totp"
	"github.com/redis/go-redis/v9"
	"go_wp/pkg/facing"
)

// RFC 6238 附录 B 的公开测试数据。
const testAdminSecret = "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"
const testAdminBindings = `{"1":"` + testAdminSecret + `","2":"MFRGGZDFMZTWQ2LKNNWG23TPOBYXE43U"}`

func newOTPClient(t *testing.T, addr string) *redis.Client {
	t.Helper()
	client := redis.NewClient(&redis.Options{Addr: addr, MaxRetries: -1, ContextTimeoutEnabled: true})
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	})
	return client
}

func adminVerifyFixture(t *testing.T, addr string) *AdminTOTP {
	t.Helper()
	v, err := NewAdminTOTP(testAdminBindings, newOTPClient(t, addr))
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func otpStatus(t *testing.T, err error, want int) {
	t.Helper()
	got, _ := facing.StatusOf(err)
	if got != want {
		t.Fatalf("状态 %d，预期 %d，错误 %v", got, want, err)
	}
}

func otpCode(t *testing.T, at time.Time) string {
	t.Helper()
	v, err := totp.GenerateCode(testAdminSecret, at)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestAdminTOTPConfig(t *testing.T) {
	if v, err := NewAdminTOTP("", nil); err != nil || v != nil || v.Has(1) {
		t.Fatal("空配置应关闭")
	}
	if _, err := NewAdminTOTP(testAdminBindings, nil); err == nil {
		t.Fatal("启用时必须配置 Redis")
	}
	client := newOTPClient(t, miniredis.RunT(t).Addr())
	for _, raw := range []string{" ", "{}", "null", "[]", `{"1":""}`, `{"1":"short"}`, `{"0":"` + testAdminSecret + `"}`, `{"01":"` + testAdminSecret + `"}`, `{"1":"` + testAdminSecret + `","1":"MFRGGZDFMZTWQ2LKNNWG23TPOBYXE43U"}`, `{"1":"` + testAdminSecret + `","2":"` + strings.ToLower(testAdminSecret) + `"}`, `{"1":"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"}`, `{"1":"` + testAdminSecret + `!"}`} {
		if v, err := NewAdminTOTP(raw, client); err == nil || v != nil || strings.Contains(err.Error(), testAdminSecret) {
			t.Fatal("无效配置未拒绝或错误泄密")
		}
	}
	v, err := NewAdminTOTP(testAdminBindings, client)
	if err != nil || !v.Has(1) || !v.Has(2) || v.Has(3) {
		t.Fatal("绑定范围不符")
	}
	otpStatus(t, v.Verify(t.Context(), 3, "123456"), 401)
}

func TestAdminTOTPWindowAndReplay(t *testing.T) {
	at := time.Unix(1234567890, 0)
	for _, delta := range []int{-2, -1, 0, 1, 2} {
		t.Run(fmt.Sprint(delta), func(t *testing.T) {
			m := miniredis.RunT(t)
			a, b := adminVerifyFixture(t, m.Addr()), adminVerifyFixture(t, m.Addr())
			code := otpCode(t, at.Add(time.Duration(delta)*30*time.Second))
			err := a.verifyAt(t.Context(), 1, code, at)
			if delta < -1 || delta > 1 {
				otpStatus(t, err, 401)
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			otpStatus(t, b.verifyAt(t.Context(), 1, code, at), 401)
			if delta == 0 {
				if code != "005924" {
					t.Fatal("六位动态码应保留前导零")
				}
				otpStatus(t, b.verifyAt(t.Context(), 1, code, at.Add(30*time.Second)), 401)
				if err := b.verifyAt(t.Context(), 1, otpCode(t, at.Add(30*time.Second)), at.Add(30*time.Second)); err != nil {
					t.Fatal(err)
				}
			}
			m.FastForward(121 * time.Second)
			if len(m.Keys()) != 0 {
				t.Fatal("计数没有过期")
			}
		})
	}
}

func TestAdminTOTPLimitAndFaults(t *testing.T) {
	m := miniredis.RunT(t)
	a, b := adminVerifyFixture(t, m.Addr()), adminVerifyFixture(t, m.Addr())
	at := time.Unix(1234567890, 0)
	for i, code := range []string{"", " 005924", "00000", "abcdef", "111111"} {
		otpStatus(t, []*AdminTOTP{a, b}[i%2].verifyAt(t.Context(), 1, code, at), 401)
	}
	otpStatus(t, b.verifyAt(t.Context(), 1, otpCode(t, at), at), 401)
	other, err := totp.GenerateCode(a.secrets[2], at)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.verifyAt(t.Context(), 2, other, at); err != nil {
		t.Fatal("账号隔离失效", err)
	}
	m.FastForward(59 * time.Second)
	otpStatus(t, b.verifyAt(t.Context(), 1, otpCode(t, at), at), 401)
	m.FastForward(2 * time.Second)
	if err := b.verifyAt(t.Context(), 1, otpCode(t, at), at); err != nil {
		t.Fatal("失败窗口被延长", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	otpStatus(t, b.Verify(ctx, 1, "123456"), 503)
	m.Close()
	otpStatus(t, a.Verify(t.Context(), 1, "123456"), 503)
}

func TestAdminTOTPConcurrentConsumption(t *testing.T) {
	m := miniredis.RunT(t)
	clients := []*AdminTOTP{adminVerifyFixture(t, m.Addr()), adminVerifyFixture(t, m.Addr())}
	at := time.Unix(1234567890, 0)
	code := otpCode(t, at)
	var wg sync.WaitGroup
	var accepted atomic.Int32
	for i := range 16 {
		wg.Go(func() {
			if err := clients[i%2].verifyAt(t.Context(), 1, code, at); err == nil {
				accepted.Add(1)
			} else if status, _ := facing.StatusOf(err); status != 401 {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if accepted.Load() != 1 {
		t.Fatalf("同一动态码被消费 %d 次", accepted.Load())
	}
}
