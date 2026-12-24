package feature

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/google/uuid"
	"go_wp/pkg/web"

	l10nhttp "go_wp/internal/module/l10n/inbound/http"
	l10nservice "go_wp/internal/module/l10n/service"
	"go_wp/internal/templates"
	"go_wp/pkg/l10n"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/public/test/support"
)

// 翻译中心写端点：未登记的实体类型必须是 400，且错误页不泄漏内部原文。
func TestTranslationsWriteRejectsUnknownEntityType(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	if db == nil {
		t.Skip("本地 PostgreSQL 不可用")
	}
	svc := l10nservice.New(l10nservice.Deps{DB: db, Registry: l10n.NewRegistry()})

	router := web.New(nil)
	router.SetRenderer(templates.NewJetHTMLRender("../../../../internal/templates", true))
	pageview.InstallOnRouter(router)
	router.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	h := l10nhttp.NewHandle(svc, nil, nil)
	router.Group("").Fragment().POST("/api/translations/save", h.TranslationsWrite)
	if err := router.Group("/api/translations/save").BindViews(); err != nil {
		t.Fatal(err)
	}

	form := url.Values{}
	form.Set("projectId", uuid.NewString())
	form.Set("entityType", "nosuch")
	form.Set("entityId", uuid.NewString())
	form.Set("slotPath", "notes")
	form.Set("lang", "en-US")
	form.Set("text", "hello")

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/translations/save", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("未登记的实体类型应以 400 拒绝（参数无可定位实体），实际 %d: %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "SQLSTATE") {
		t.Fatalf("错误页不得泄漏内部原文：%s", rec.Body.String())
	}
}
