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
	if svc.Verify(id, wrong, true) {
		t.Fatal("错误验证码不应通过")
	}
	if store.Get(id) != nil {
		t.Fatal("校验失败后必须销毁该 captcha ID，防止反复猜测")
	}
	if svc.Verify(id, code, true) {
		t.Fatal("已销毁的 captcha ID 不能再次使用")
	}
}
