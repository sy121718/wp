package feature

import (
	"errors"
	"go_wp/pkg/web/webtest"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	mailhttp "go_wp/internal/module/mail/inbound/http"
	"go_wp/internal/templates"
	"go_wp/pkg/i18n"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
	bulkids "go_wp/pkg/web/bulkids"
)

func mailBulkOverLimitForm() url.Values {
	form := url.Values{}
	for i := 0; i < bulkids.MaxIDs+1; i++ {
		form.Add("ids", strconv.Itoa(i+1))
	}
	return form
}

func TestMailAccountsBulkDeleteOverLimitUsesControlledText(t *testing.T) {
	i18n.InjectForTest(map[string]map[string]string{
		bulkids.MsgTooMany: {"zh-CN": bulkids.TooManyTemplate, "en-US": "LIMIT %s / GOT %s"},
	}, nil)
	t.Cleanup(func() { i18n.InjectForTest(nil, nil) })
	engine := web.New(nil)
	engine.SetRenderer(templates.NewJetHTMLRender("../../../../internal/templates", true))
	pageview.InstallOnRouter(engine)
	engine.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	handle := mailhttp.NewHandle(nil, nil, nil)
	engine.POST("/admin/mail/accounts/bulk-delete", handle.MailAccountsBulkDelete)

	probe := webtest.Context(nil, httptest.NewRecorder())
	probe.SetRequest(httptest.NewRequest(http.MethodPost, "/admin/mail/accounts/bulk-delete",
		strings.NewReader(mailBulkOverLimitForm().Encode())))
	probe.Request().Header.Set("Content-Type", "application/x-www-form-urlencoded")
	_ = probe.Request().ParseForm()
	_, rawErr := bulkids.Normalize(probe.Request().PostForm["ids"])
	if rawErr == nil || !errors.Is(rawErr, bulkids.ErrTooMany) {
		t.Fatalf("反证失败：超限应返回命中 sentinel 的错误，实际 %v", rawErr)
	}

	form := mailBulkOverLimitForm()
	req := httptest.NewRequest(http.MethodPost, "/admin/mail/accounts/bulk-delete", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	body := rec.Body.String()
	if rec.Code != http.StatusBadRequest || rec.Header().Get("X-UI-Action") != "1" || !strings.Contains(body, `"code":400`) {
		t.Fatalf("超限应返回 400 动作错误 JSON：%d %s", rec.Code, firstN(body, 300))
	}
	over := strconv.Itoa(bulkids.MaxIDs + 1)
	if !strings.Contains(body, strconv.Itoa(bulkids.MaxIDs)) {
		t.Fatalf("受控提示应带上限 %d；正文前 600 字：\n%s", bulkids.MaxIDs, firstN(body, 600))
	}
	if !strings.Contains(body, over) {
		t.Fatalf("受控提示应带本次条数 %s（旧的模块重组实现丢掉的正是这个数）；正文前 600 字：\n%s", over, firstN(body, 600))
	}
	assertMailLeakFree(t, "批量删除超限的错误片段", body)
}
