package mailhttp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	mailcontract "go_wp/internal/module/mail/contract"
	maildto "go_wp/internal/module/mail/dto"
	mailenums "go_wp/internal/module/mail/enums"
	"go_wp/pkg/facing"
	"go_wp/pkg/i18n"
	"go_wp/pkg/jsonx"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

type subscribeStub struct {
	mailcontract.PreferenceService
	received *maildto.SubscribeReq
	err      error
}

func (s *subscribeStub) Subscribe(_ context.Context, req *maildto.SubscribeReq) (*maildto.SubscribeResp, error) {
	s.received = req
	if s.err != nil {
		return nil, s.err
	}
	return &maildto.SubscribeResp{Status: "pending"}, nil
}

func TestPublicMailSubscribeJSON(t *testing.T) {
	i18n.InjectForTest(map[string]map[string]string{mailenums.ErrCaptchaInvalid: {"zh-CN": "验证码错误或已过期", "en-US": "CAPTCHA is wrong or expired"}}, nil)
	t.Cleanup(func() { i18n.InjectForTest(nil, nil) })
	const valid = `{"email":"test@example.org","listId":17,"captchaId":"challenge","captcha":"answer"}`
	for _, tc := range []struct {
		name, body, lang, key, message string
		status                         int
	}{
		{"确认中", valid, "zh-CN", "", "", 200},
		{"验证码中文", valid, "zh-CN", mailenums.ErrCaptchaInvalid, "验证码错误或已过期", 400},
		{"验证码英文", valid, "en-US", mailenums.ErrCaptchaInvalid, "CAPTCHA is wrong or expired", 400},
		{"列表不存在", valid, "zh-CN", mailenums.ErrListNotFound, "", 404},
		{"非法 JSON", "{", "zh-CN", "", "", 400},
		{"请求体超限", strings.Repeat(" ", 64<<10) + valid, "zh-CN", "", "", 413},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := &subscribeStub{}
			if tc.key != "" {
				svc.err = mailenums.Err(tc.key)
			}
			r := web.New(nil)
			pageview.InstallOnRouter(r)
			var scene, key string
			r.SetErrorHandler(func(c *web.Ctx, s string, err error) {
				scene = s
				fact, _ := facing.FactOf(err)
				key = fact.Key
				pageview.FailScene(c, s, err)
			})
			setupMailPreferenceRoutes(r, svc)
			req := httptest.NewRequest(http.MethodPost, "/api/site/mail/subscribe", strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Accept-Language", tc.lang)
			req.Header.Set("Accept", "text/html")
			req.Header.Set("HX-Request", "true")
			req.RemoteAddr = "192.0.2.17:4231"
			req.Header.Set("X-Forwarded-For", "192.0.2.20")
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			var result struct {
				Code    int
				Message string
				Data    *maildto.SubscribeResp
			}
			if rec.Code != tc.status || !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") || jsonx.Unmarshal(rec.Body.Bytes(), &result) != nil || result.Code != tc.status {
				t.Fatalf("订阅响应状态或 JSON 不符: %d %s", rec.Code, rec.Body.String())
			}
			if tc.body != valid {
				if svc.received != nil {
					t.Fatal("非法请求不应进入订阅服务")
				}
			} else if got := svc.received; got == nil || got.Email != "test@example.org" || got.ListID != 17 || got.CaptchaID != "challenge" || got.Captcha != "answer" || got.ConsentIP != "192.0.2.17" {
				t.Fatalf("订阅请求绑定或来源 IP 不符: %+v", got)
			}
			if tc.status == 200 && (result.Data == nil || result.Data.Status != "pending") {
				t.Fatalf("缺少订阅状态: %s", rec.Body.String())
			}
			if tc.key != "" && (scene != mailErrScene || key != tc.key) {
				t.Fatalf("统一错误出口场景或错误键不符: %q %q", scene, key)
			}
			if tc.message != "" && result.Message != tc.message {
				t.Fatalf("验证码错误取词不符: %q", result.Message)
			}
		})
	}
}
