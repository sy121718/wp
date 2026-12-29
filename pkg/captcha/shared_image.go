package captcha

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"errors"
	"net/http"
	"time"

	"github.com/redis/go-redis/v9"
	"go_wp/pkg/facing"
)

// SharedImages 仅存带随机题号的答案 MAC，不保存明文验证码。
type SharedImages struct {
	client redis.UniversalClient
	key    []byte
}

func NewSharedImages(client redis.UniversalClient, secret string) (*SharedImages, error) {
	if client == nil || len(secret) < 32 {
		return nil, errors.New("共享图形验证需要 Redis 与应用密钥")
	}
	return &SharedImages{client: client, key: []byte(secret)}, nil
}

func (r *SharedImages) mac(id, code string) []byte {
	m := hmac.New(sha256.New, r.key)
	m.Write([]byte("gowp/login/image/v1/" + id + "/" + code))
	return m.Sum(nil)
}

func imageUnavailable() error {
	return facing.WithStatus(facing.New("secImageBusy"), http.StatusServiceUnavailable)
}

// IssueDigits 生成图形题的题号与绘图输入，答案只供服务端绘图及隔离测试使用。
func (s *CaptchaService) IssueDigits(ctx context.Context) (string, string, error) {
	r := s.config.SharedImages
	if r == nil {
		id, code := s.Generate()
		return id, code, nil
	}
	id, code := newCaptchaID(), s.generateDigitCode(s.config.Length)
	ctx, cancel := context.WithTimeout(ctx, 250*time.Millisecond)
	defer cancel()
	ok, err := r.client.SetNX(ctx, "gowp:login:image:"+id, r.mac(id, code), s.config.ExpireTime).Result()
	if err != nil || !ok {
		return "", "", imageUnavailable()
	}
	return id, code, nil
}

// VerifyImage 取出即失效，故障时不回退到本地答案。
func (s *CaptchaService) VerifyImage(ctx context.Context, id, code string) (bool, error) {
	r := s.config.SharedImages
	if r == nil {
		return s.Verify(id, code), nil
	}
	if len(id) != 32 {
		return false, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 250*time.Millisecond)
	defer cancel()
	value, err := r.client.GetDel(ctx, "gowp:login:image:"+id).Bytes()
	if errors.Is(err, redis.Nil) {
		return false, nil
	}
	if err != nil {
		return false, imageUnavailable()
	}
	return len(code) == s.config.Length && hmac.Equal(r.mac(id, code), value), nil
}
