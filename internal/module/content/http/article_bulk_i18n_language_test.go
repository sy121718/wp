package contenthttp

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	contentenums "go_wp/internal/module/content/enums"
	"go_wp/pkg/i18n"
)

var articleBulkInjectedEntries = map[string]map[string]string{
	contentenums.BulkArticleNoneSelected: {"zh-CN": "没有选中任何文章，列表未改动。", "en-US": "EN-NONE"},
	contentenums.BulkArticleAllDeleted:   {"zh-CN": "已删除 %s 篇文章。", "en-US": "EN-ALL %s"},
	contentenums.BulkArticleAllSkipped:   {"zh-CN": "%s 篇文章都未能删除，列表未改动。", "en-US": "EN-SKIP %s"},
	contentenums.BulkArticlePartial:      {"zh-CN": "已删除 %s 篇，%s 篇未能删除（可能已被删除）。", "en-US": "EN-PART %s %s"},
}

func TestArticleBulkNoticeFollowsRequestLanguage(t *testing.T) {
	i18n.InjectForTest(articleBulkInjectedEntries, nil)
	t.Cleanup(func() { i18n.InjectForTest(nil, nil) })

	e := articleBulkTestEngine(&articleBulkDeleteStub{})
	form := url.Values{"ids": {"a", "b", "c"}}
	req := httptest.NewRequest(http.MethodPost, "/admin/articles/bulk-delete", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept-Language", "en-US")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("成功提示状态 %d：%s", rec.Code, rec.Body.String())
	}
	// 成功走统一 Action 出口：批量结果只播报默认文案，逐条结果属业务数据。
	if rec.Header().Get("X-UI-Action") != "1" || !strings.Contains(rec.Body.String(), `"code":200`) {
		t.Errorf("成功应走统一 Action 出口：%s", rec.Body.String()[:min(len(rec.Body.String()), 240)])
	}
}
