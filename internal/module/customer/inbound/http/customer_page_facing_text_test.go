package customerhttp

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	customerenums "go_wp/internal/module/customer/enums"
	userenums "go_wp/internal/module/user/enums"
	"go_wp/internal/templates"
	"go_wp/pkg/facing"
	"go_wp/pkg/i18n"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
	"go_wp/pkg/web/webtest"
	"go_wp/public/lang"
)

var customerFacingInjectedEntries = map[string]map[string]string{
	userenums.MsgCustomerDisabled:      {"zh-CN": "账号已停用", "en-US": "EN-CUSTOMER-DISABLED"},
	userenums.ErrCustomerStatusInvalid: {"zh-CN": "账号状态取值不合法", "en-US": "EN-STATUS-INVALID"},
	response.InternalKey:               {"zh-CN": "系统内部错误，请稍后重试", "en-US": "EN-INTERNAL"},
}

func customerFacingLangCtx(t *testing.T, lang string) *web.Ctx {
	t.Helper()
	c := webtest.Context(nil, httptest.NewRecorder())
	c.SetRequest(httptest.NewRequest(http.MethodGet, "/admin/customers", nil))
	if lang != "" {
		c.Request().Header.Set("Accept-Language", lang)
	}
	return c
}

func TestCustomerErrMsgCarriesFactThenTranslates(t *testing.T) {
	i18n.InjectForTest(customerFacingInjectedEntries, nil)
	t.Cleanup(func() { i18n.InjectForTest(nil, nil) })

	fact := customerErrMsg(customerFacingLangCtx(t, "zh-CN"), errors.New(userenums.ErrCustomerStatusInvalid))
	if fact.Key != userenums.ErrCustomerStatusInvalid || fact.Fallback != userenums.ErrCustomerStatusInvalid {
		t.Fatalf("结论应原样带出 key 与兜底，实际 %+v", fact)
	}
	if fact.Empty() {
		t.Fatal("命中业务错误时结论不应为空 —— 空结论会让模板的 HasErr 判成假、提示条整条消失")
	}

	if got := customerNoticeText(customerFacingLangCtx(t, "zh-CN"), errors.New(userenums.ErrCustomerStatusInvalid)); got != "账号状态取值不合法" {
		t.Errorf("zh-CN 页面出口应给译文，实际 %q（裸 key 说明少了取词那一层）", got)
	}
	if got := customerNoticeText(customerFacingLangCtx(t, "en-US"), errors.New(userenums.ErrCustomerStatusInvalid)); got != "EN-STATUS-INVALID" {
		t.Errorf("en-US 页面出口应给英文译文，实际 %q", got)
	}

	text := facing.Msg{Fallback: "会员等级暂时读不出来"}
	if got := response.MsgText(customerFacingLangCtx(t, "en-US"), text); got != "会员等级暂时读不出来" {
		t.Errorf("成品结论应原样输出，实际 %q", got)
	}
}

func TestCustomerErrMsgFallsBackToInternalFact(t *testing.T) {
	i18n.InjectForTest(customerFacingInjectedEntries, nil)
	t.Cleanup(func() { i18n.InjectForTest(nil, nil) })

	c := customerFacingLangCtx(t, "en-US")
	raw := `pq: relation "users" does not exist`

	fact := customerErrMsg(c, errors.New(raw))
	if fact.Key != response.InternalKey {
		t.Errorf("非业务错误应落归口 key，实际 %q", fact.Key)
	}
	if got := customerNoticeText(c, errors.New(raw)); got != "EN-INTERNAL" {
		t.Errorf("归口文案应按当前语言取词，实际 %q", got)
	}
	if got := customerNoticeText(c, errors.New(raw)); got == raw {
		t.Error("数据库原文不得进页面（只进日志）")
	}

	if msg := customerErrMsg(c, nil); !msg.Empty() {
		t.Errorf("nil error 应给空结论，实际 %+v", msg)
	}
	// 无错误时 MsgText 交共享归口文案是共享出口的行为；这里只断言不返回内部原文。
	if got := customerNoticeText(c, nil); strings.Contains(got, "SQLSTATE") {
		t.Errorf("nil error 不得产出内部原文，实际 %q", got)
	}
}

func TestCustomerNoticeResolvesEnumKeyByLanguage(t *testing.T) {
	renderWrite := func(lang, key string) string {
		e := web.New(nil)
		pageview.InstallOnRouter(e)
		e.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "..", "templates"), true))
		e.Use(pageview.FailureMiddleware(pageview.RenderFailure))
		e.Use(pageview.UseSuccess(pageview.NewSuccessWriter()))
		e.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
		e.Group("").Fragment().POST("/write", func(c *web.Ctx) (web.Result, error) {
			return customerWriteResult(key), nil
		})
		req := httptest.NewRequest(http.MethodPost, "/write", nil)
		if lang != "" {
			req.Header.Set("Accept-Language", lang)
		}
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		return rec.Body.String()
	}

	key := userenums.MsgCustomerEnabled
	i18n.InjectForTest(map[string]map[string]string{
		key: {"zh-CN": "账号已启用", "en-US": "EN-CUSTOMER-ENABLED"},
	}, nil)
	t.Cleanup(func() { i18n.InjectForTest(nil, nil) })

	if got := renderWrite("zh-CN", key); !strings.Contains(got, "账号已启用") {
		t.Errorf("zh-CN 回执应给译文，实际 %q", got)
	}
	if got := renderWrite("en-US", key); !strings.Contains(got, "EN-CUSTOMER-ENABLED") {
		t.Errorf("en-US 回执应给英文译文，实际 %q（裸 key 或恒中文说明少了取词那一层）", got)
	}

	i18n.InjectForTest(nil, nil)
	if got := renderWrite("en-US", userenums.MsgCustomerDisabled); !strings.Contains(got, "账号已停用") {
		t.Errorf("词条缺失时应落中文兜底，实际 %q", got)
	}
}

func customerNoticeText(c *web.Ctx, err error) string {
	return response.MsgText(c, customerErrMsg(c, err))
}

func useCustomerFailureMessages(t *testing.T) {
	t.Helper()
	seed, err := lang.Load()
	if err != nil {
		t.Fatal(err)
	}
	data := map[string]map[string]string{}
	codes := map[string]int{}
	for _, key := range []string{
		customerenums.KeyCustomerFilterRfmUnavailable, customerenums.KeyCustomerFilterSegmentUnavailable, customerenums.KeyCustomerFilterTierTruncated, customerenums.KeyCustomerFilterTierUnavailable,
		customerenums.KeyCustomerCohortUnavailable, customerenums.KeyCustomerCapabilityMissing, customerenums.KeyCustomerRfmUnavailable, customerenums.KeyCustomerFilterActUnavailable, customerenums.KeyCustomerProjectInvalid,
	} {
		data[key] = map[string]string{}
		for _, locale := range []string{lang.LangZhCN, lang.LangEnUS} {
			entry, ok := seed.Lookup(locale, key)
			if !ok || entry.Value == "" || entry.HTTPCode != response.ErrorStatus(customerenums.Err(key)) {
				t.Fatalf("客户错误词条与状态码不一致 %s %s", locale, key)
			}
			data[key][locale] = entry.Value
			codes[key] = entry.HTTPCode
		}
	}
	i18n.InjectForTest(data, codes)
	t.Cleanup(func() { i18n.InjectForTest(nil, nil) })
}
