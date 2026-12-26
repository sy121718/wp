package feature

import (
	"context"
	"go_wp/internal/templates"
	"go_wp/pkg/i18n"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	mailcontract "go_wp/internal/module/mail/contract"
	maildto "go_wp/internal/module/mail/dto"
	mailenums "go_wp/internal/module/mail/enums"
	mailhttp "go_wp/internal/module/mail/inbound/http"
	mailmodel "go_wp/internal/module/mail/model"
	"go_wp/pkg/web"
)

func TestTrackTokenSignAndVerify(t *testing.T) {
	f := newAccountFixture(t)
	if f == nil {
		return
	}
	payload := maildto.TrackPayload{LogID: 7, CampaignID: 3, ContactID: 11, URL: "https://shop.example.com/p/1"}
	token, err := f.svc.SignTrackToken(payload)
	if err != nil {
		t.Fatal(err)
	}
	back, err := f.svc.ParseTrackToken(token)
	if err != nil {
		t.Fatalf("验签失败: %v", err)
	}
	if back.LogID != 7 || back.CampaignID != 3 || back.ContactID != 11 || back.URL != payload.URL {
		t.Fatalf("载荷还原不一致: %+v", back)
	}

	dot := strings.LastIndex(token, ".")
	tampered := "A" + token[1:dot] + token[dot:]
	if _, err := f.svc.ParseTrackToken(tampered); err == nil {
		t.Fatal("篡改后的 token 必须验签失败")
	}

	other := mailmodel.NewMailModel(f.db)
	_ = other
}

func TestInjectTrackingRewritesLinksAndAddsPixel(t *testing.T) {
	f := newAccountFixture(t)
	if f == nil {
		return
	}
	t.Setenv("WP_SITE_BASE_URL", "https://site.example.com")
	html := `<p>你好</p><a href="https://shop.example.com/promo">去商城</a>` +
		`<a href="mailto:a@b.com">写信</a><a href="#top">回到顶部</a>`
	out, err := f.svc.InjectTracking(html, maildto.TrackPayload{LogID: 1, CampaignID: 2, ContactID: 3})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "https://site.example.com/_t/o/") {
		t.Fatal("打开像素应为站点绝对地址")
	}
	if !strings.Contains(out, "https://site.example.com/_t/c/") {
		t.Fatal("点击链接应为站点绝对地址")
	}
	if strings.Contains(out, `href="https://shop.example.com/promo"`) {
		t.Fatal("原始外链应已被改写")
	}

	if !strings.Contains(out, `href="mailto:a@b.com"`) || !strings.Contains(out, `href="#top"`) {
		t.Fatal("mailto / 锚点不该被改写")
	}

	idx := strings.Index(out, "/_t/c/")
	start := idx + len("/_t/c/")
	end := strings.IndexAny(out[start:], `"`)
	token := out[start : start+end]
	p, err := f.svc.ParseTrackToken(token)
	if err != nil {
		t.Fatalf("改写后的 token 验不过: %v", err)
	}
	if p.URL != "https://shop.example.com/promo" {
		t.Fatalf("点击目标还原错误: %q", p.URL)
	}
}

func newTrackingRouter(t *testing.T) (*web.Router, *fixture) {
	t.Helper()
	f := newAccountFixture(t)
	if f == nil {
		return nil, nil
	}
	router := web.New(nil)
	// 退订成功页由 Jet 渲染：与生产一样装配模板引擎、统一出口与请求级取词作用域。
	router.SetRenderer(templates.NewJetHTMLRender("../../../../internal/templates", true))
	pageview.InstallOnRouter(router)
	// 退订成功是提示类响应：与生产一样装共享成功出口与请求级取词作用域。
	router.Use(pageview.UseSuccess(pageview.NewSuccessWriter()))
	router.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	// 生产装配会从库里加载词库；测试夹具走内存注入，否则取词只落兜底、语言切换无从验证。
	i18n.InjectForTest(map[string]map[string]string{
		"mailUnsubDone": {
			"zh-CN": "%s 不会再收到我们的营销邮件。",
			"en-US": "%s will no longer receive our marketing emails.",
		},
		mailenums.ErrUnsubscribeLinkInvalid: {
			"zh-CN": "退订链接无效或已过期",
			"en-US": "This unsubscribe link is invalid or has expired",
		},
	}, nil)
	t.Cleanup(func() { i18n.InjectForTest(nil, nil) })
	tracking := mailhttp.NewTrackingHandle(mailcontract.TrackingService(f.svc))
	router.Stream().GET("/_t/o/:token", web.StrictNoStore, tracking.Open)
	router.Fragment().GET("/_t/c/:token", tracking.Click)
	router.Fragment().GET("/_t/u/:token", tracking.Unsubscribe)
	router.Fragment().POST("/_t/u/:token", tracking.UnsubscribeOneClick)
	return router, f
}

func TestClickRedirectsToSignedTarget(t *testing.T) {
	router, f := newTrackingRouter(t)
	if router == nil {
		return
	}
	token, err := f.svc.SignTrackToken(maildto.TrackPayload{
		LogID: 1, CampaignID: 2, ContactID: 3, Purpose: maildto.TrackPurposeClick, URL: "https://shop.example.com/x",
	})
	if err != nil {
		t.Fatal(err)
	}
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/_t/c/"+token, nil))
	if recorder.Code != http.StatusFound {
		t.Fatalf("应 302，实际 %d", recorder.Code)
	}
	if loc := recorder.Header().Get("Location"); loc != "https://shop.example.com/x" {
		t.Fatalf("跳转目标错误: %q", loc)
	}

	recorder = httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/_t/c/bogus.token", nil))
	if recorder.Code == http.StatusFound {
		t.Fatal("无效 token 不该产生跳转")
	}
}

func TestOpenAlwaysReturnsPixel(t *testing.T) {
	router, f := newTrackingRouter(t)
	if router == nil {
		return
	}
	token, _ := f.svc.SignTrackToken(maildto.TrackPayload{LogID: 1, CampaignID: 2, ContactID: 3, Purpose: maildto.TrackPurposeUnsubscribe})
	for _, path := range []string{"/_t/o/" + token + ".gif", "/_t/o/bogus.gif"} {
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
		if recorder.Code != http.StatusOK {
			t.Fatalf("%s 应返回 200，实际 %d", path, recorder.Code)
		}
		if cc := recorder.Result().Header.Get("Cache-Control"); cc != "no-store, no-cache, must-revalidate, private" {
			t.Fatalf("%s 邮件像素的 Cache-Control = %q", path, cc)
		}
		if ct := recorder.Header().Get("Content-Type"); !strings.Contains(ct, "image/gif") {
			t.Fatalf("%s Content-Type 应为 image/gif，实际 %q", path, ct)
		}
	}
}

func TestUnsubscribeWritesSuppressionAndStatus(t *testing.T) {
	router, f := newTrackingRouter(t)
	if router == nil {
		return
	}
	ctx := context.Background()
	contact := &mailmodel.MailContactEntity{
		Email: "unsub@example.com", Source: mailmodel.ContactSourceImport, Status: mailmodel.ContactStatusSubscribed,
	}
	if err := f.m.CreateContact(ctx, contact); err != nil {
		t.Fatal(err)
	}
	token, err := f.svc.SignTrackToken(maildto.TrackPayload{LogID: 1, CampaignID: 2, ContactID: contact.ID, Purpose: maildto.TrackPurposeUnsubscribe})
	if err != nil {
		t.Fatal(err)
	}
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/_t/u/"+token, nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("退订应成功，实际 %d", recorder.Code)
	}

	row, err := f.m.GetContact(ctx, contact.ID)
	if err != nil {
		t.Fatal(err)
	}
	if row.Status != mailmodel.ContactStatusUnsubscribed {
		t.Fatalf("状态应为 unsubscribed，实际 %s", row.Status)
	}
	suppressed, err := f.m.IsSuppressed(ctx, "unsub@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if !suppressed {
		t.Fatal("退订必须同时写入抑制名单（只改状态的话，换个活动又会被发出去）")
	}

	// 提示类响应走共享成功出口：单根状态节点 + Jet 取词，不是 Go 内拼的整页。
	body := recorder.Body.String()
	if !strings.Contains(body, `role="status"`) || !strings.Contains(body, "</p>") {
		t.Fatalf("退订成功应交给共享成功出口渲染单根状态节点：\n%s", body)
	}
	if !strings.Contains(body, "不会再收到我们的营销邮件") {
		t.Fatalf("成功提示应按请求语言取词并带上收件地址：\n%s", body)
	}
	if strings.Contains(body, "<!DOCTYPE html>") {
		t.Fatalf("提示类响应不应另建整页文档：\n%s", body)
	}

	recorder = httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/_t/u/"+token, nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("重复退订应幂等成功，实际 %d", recorder.Code)
	}
}

// 无效 token 必须走失败出口且不暴露内部原因。
func TestUnsubscribeInvalidTokenRejected(t *testing.T) {
	router, _ := newTrackingRouter(t)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/_t/u/bogus.token", nil))
	if recorder.Code == http.StatusOK {
		t.Fatalf("无效 token 不该 200，实际 %d", recorder.Code)
	}
	body := recorder.Body.String()
	for _, leak := range []string{"SQLSTATE", "sys_", "mail_contacts"} {
		if strings.Contains(body, leak) {
			t.Fatalf("失败响应泄漏内部原文 %q：\n%s", leak, body)
		}
	}
}

// TestUnsubscribeOneClick RFC 8058：正确请求体直接退订返回 200；缺参数或篡改 token 返回 4xx。
func TestUnsubscribeOneClick(t *testing.T) {
	router, f := newTrackingRouter(t)
	if router == nil {
		return
	}
	ctx := context.Background()
	contact := &mailmodel.MailContactEntity{
		Email: "oneclick@example.com", Source: mailmodel.ContactSourceImport, Status: mailmodel.ContactStatusSubscribed,
	}
	if err := f.m.CreateContact(ctx, contact); err != nil {
		t.Fatal(err)
	}
	token, err := f.svc.SignTrackToken(maildto.TrackPayload{LogID: 1, CampaignID: 2, ContactID: contact.ID, Purpose: maildto.TrackPurposeUnsubscribe})
	if err != nil {
		t.Fatal(err)
	}

	missing := httptest.NewRecorder()
	router.ServeHTTP(missing, httptest.NewRequest(http.MethodPost, "/_t/u/"+token,
		strings.NewReader("foo=bar")))
	if missing.Code != http.StatusBadRequest {
		t.Fatalf("缺少 One-Click 参数应 400，实际 %d", missing.Code)
	}

	tampered := httptest.NewRecorder()
	router.ServeHTTP(tampered, httptest.NewRequest(http.MethodPost, "/_t/u/A"+token[1:],
		strings.NewReader("List-Unsubscribe=One-Click")))
	if tampered.Code == http.StatusOK {
		t.Fatalf("篡改 token 不该 200，实际 %d", tampered.Code)
	}

	ok := httptest.NewRecorder()
	router.ServeHTTP(ok, httptest.NewRequest(http.MethodPost, "/_t/u/"+token,
		strings.NewReader("List-Unsubscribe=One-Click")))
	if ok.Code != http.StatusOK {
		t.Fatalf("合法 One-Click 退订应 200，实际 %d：%s", ok.Code, ok.Body.String())
	}
	if ct := ok.Header().Get("Content-Type"); ct != "text/plain; charset=utf-8" {
		t.Fatalf("One-Click 成功 Content-Type 应为 text/plain; charset=utf-8，实际 %q", ct)
	}
	if cl := ok.Header().Get("Content-Length"); cl == "" || cl == "0" {
		t.Fatalf("One-Click 成功应带非空 Content-Length，实际 %q", cl)
	}
	if strings.TrimSpace(ok.Body.String()) != "oneclick@example.com" {
		t.Fatalf("One-Click 成功正文不符：%q", ok.Body.String())
	}
	row, err := f.m.GetContact(ctx, contact.ID)
	if err != nil {
		t.Fatal(err)
	}
	if row.Status != mailmodel.ContactStatusUnsubscribed {
		t.Fatalf("One-Click 后联系人应为 unsubscribed，实际 %s", row.Status)
	}
	suppressed, err := f.m.IsSuppressed(ctx, contact.Email)
	if err != nil {
		t.Fatal(err)
	}
	if !suppressed {
		t.Fatal("One-Click 退订也必须写抑制名单")
	}
}
