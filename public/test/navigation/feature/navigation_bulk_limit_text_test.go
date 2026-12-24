package feature

import (
	"context"
	"errors"
	json "go_wp/pkg/jsonx"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	navigationcontract "go_wp/internal/module/navigation/contract"
	navigationdto "go_wp/internal/module/navigation/dto"
	navigationhttp "go_wp/internal/module/navigation/inbound/http"
	navigationservice "go_wp/internal/module/navigation/service"
	"go_wp/pkg/i18n"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	bulkids "go_wp/pkg/web/bulkids"

	"go_wp/internal/templates"
	"go_wp/pkg/web"
)

func navBulkOverLimitIDs() []string {
	ids := make([]string, 0, bulkids.MaxIDs+1)
	for i := 0; i < bulkids.MaxIDs+1; i++ {
		ids = append(ids, "00000000-0000-0000-0000-"+strconv.Itoa(1000000000000+i))
	}
	return ids
}

func navBulkOverLimitJSONBody() string {
	ids := navBulkOverLimitIDs()
	quoted := make([]string, 0, len(ids))
	for _, id := range ids {
		quoted = append(quoted, `"`+id+`"`)
	}
	return `{"ids":[` + strings.Join(quoted, ",") + `]}`
}

func navJSONErrMessage(t *testing.T, body string) string {
	t.Helper()
	var resp struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal([]byte(body), &resp); err != nil {
		t.Fatalf("响应不是 JSON：%v（%s）", err, body)
	}
	return resp.Message
}

func navBulkOverLimitRawError() error {
	_, err := bulkids.Normalize(navBulkOverLimitIDs())
	return err
}

// navOverLimitService 把批量删除交给真实 service 的上限判定：
// 超限在触库前就返回带 Count/Max 的受控错误，不需要 PG。
type navOverLimitService struct {
	navigationcontract.NavigationService
}

func (navOverLimitService) BulkDelete(ctx context.Context, req *navigationdto.BulkDeleteReq) error {
	return navigationservice.NewService(nil, nil).BulkDelete(ctx, req)
}

func TestNavigationsBulkDeleteOverLimitUsesControlledText(t *testing.T) {
	engine := web.New(nil)
	engine.SetRenderer(templates.NewJetHTMLRender("../../../../internal/templates", true))
	pageview.InstallOnRouter(engine)
	engine.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	engine.POST("/api/navigation/delete-bulk", navigationhttp.NewHandle(navOverLimitService{}, nil, nil).DeleteBulk)

	i18n.InjectForTest(map[string]map[string]string{
		bulkids.MsgTooMany: {"zh-CN": "一次最多操作 %s 项，当前 %s 项，请分批进行"},
	}, nil)
	t.Cleanup(func() { i18n.InjectForTest(nil, nil) })

	rawErr := navBulkOverLimitRawError()
	if rawErr == nil || !errors.Is(rawErr, bulkids.ErrTooMany) {
		t.Fatalf("反证失败：超限应返回命中 sentinel 的错误，实际 %v", rawErr)
	}
	over := strconv.Itoa(bulkids.MaxIDs + 1)
	if !strings.Contains(rawErr.Error(), over) {
		t.Fatalf("反证失败：原文应带本次条数 %s，实际 %v", over, rawErr)
	}

	form := url.Values{}
	for _, id := range navBulkOverLimitIDs() {
		form.Add("ids", id)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/navigation/delete-bulk",
		strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("超限应整批拒绝（400，不部分执行），实际 %d，body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if rec.Header().Get("X-UI-Action") != "1" || !strings.Contains(body, `"code":400`) {
		t.Fatalf("超限应回 Action JSON 错误信封：hdr=%q body=%s", rec.Header().Get("X-UI-Action"), body)
	}
	if !strings.Contains(body, strconv.Itoa(bulkids.MaxIDs)) || !strings.Contains(body, over) {
		t.Fatalf("受控提示应带上限 %d 与本次条数 %s，实际 %q", bulkids.MaxIDs, over, body)
	}
	for _, tok := range []string{
		"SQLSTATE", "42P02", "constraint", "uuid", "invalid input syntax", "bulkids:",
	} {
		if strings.Contains(body, tok) {
			t.Errorf("响应泄漏内部细节 %q：%s", tok, body)
		}
	}
}
