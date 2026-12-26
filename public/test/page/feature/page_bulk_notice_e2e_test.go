package feature

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	pagedto "go_wp/internal/module/page/dto"
	pageenums "go_wp/internal/module/page/enums"
	pagehttp "go_wp/internal/module/page/inbound/http"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/internal/templates"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"

	"github.com/google/uuid"
	"go_wp/pkg/web"
)

// TestBulkDeleteIsAllOrNothing 锁住批量删除的整批语义：
// 混入一个不存在的 id 时整批拒绝，已存在的页面一条都不能被删。
func TestBulkDeleteIsAllOrNothing(t *testing.T) {
	db, svc, projectID := newPageService(t)
	siteID := defaultSiteIDForProject(t, db, projectID)

	ids := make([]string, 0, 3)
	for _, path := range []string{"/bulk-a", "/bulk-b"} {
		page, err := svc.Create(t.Context(), &pagedto.CreateReq{
			ProjectID: projectID, SiteID: siteID, Kind: "home", ContentTargetType: "none",
			DraftPath: path, DraftDocument: []byte(pageDocument),
		})
		if err != nil {
			t.Fatalf("准备页面失败：%v", err)
		}
		ids = append(ids, page.ID)
	}
	// 第三个目标不存在：整批必须拒绝。
	ids = append(ids, uuid.NewString())

	proj := projectservice.NewService(db)
	h := pagehttp.NewPagesAdminHandle(svc, proj, nil, nil)

	engine := web.New(nil)
	engine.SetRenderer(templates.NewJetHTMLRender("../../../../internal/templates", true))
	pageview.InstallOnRouter(engine)
	engine.Use(pageview.UseSuccess(pageview.NewSuccessWriter()))
	engine.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	engine.Group("").SuccessFragment().POST("/admin/pages/bulk-delete", h.PagesBulkDelete).OnSuccess(pageenums.MsgPageDeleted, "页面删除成功")

	rec := postPageForm(engine, "/admin/pages/bulk-delete", url.Values{"ids": ids})
	if rec.Code < http.StatusBadRequest {
		t.Fatalf("混入缺失目标应整批拒绝，实际 %d（body=%s）", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "data-ui-error") {
		t.Fatalf("失败应渲染错误区：%s", rec.Body.String())
	}
	for _, id := range ids[:2] {
		var alive int64
		if err := db.Table("pages").Where("id = ? AND deleted_at IS NULL", id).Count(&alive).Error; err != nil {
			t.Fatalf("复核页面状态失败：%v", err)
		}
		if alive != 1 {
			t.Fatalf("整批被拒时页面 %s 必须仍在（不能部分删除）", id)
		}
	}

	// 全部合法：一次整批删除，成功走共享提示组件。
	rec = postPageForm(engine, "/admin/pages/bulk-delete", url.Values{"ids": ids[:2]})
	if rec.Code != http.StatusOK {
		t.Fatalf("全部合法应 200，实际 %d（body=%s）", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `role="status"`) || !strings.Contains(rec.Body.String(), "页面删除成功") || strings.Contains(rec.Body.String(), "已删除 1 个页面") {
		t.Fatalf("成功应走公共成功出口：%s", rec.Body.String())
	}
	for _, id := range ids[:2] {
		var alive int64
		if err := db.Table("pages").Where("id = ? AND deleted_at IS NULL", id).Count(&alive).Error; err != nil {
			t.Fatalf("复核页面状态失败：%v", err)
		}
		if alive != 0 {
			t.Fatalf("批量删除后页面 %s 应已删除", id)
		}
	}

	// 已删除的 id 再次删除：整批拒绝为「页面不存在」。
	rec = postPageForm(engine, "/admin/pages/bulk-delete", url.Values{"ids": ids[:1]})
	if rec.Code != http.StatusNotFound {
		t.Fatalf("重复删除应为 404，实际 %d（body=%s）", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), pageenums.ErrPageNotFound) &&
		!strings.Contains(rec.Body.String(), "data-ui-error") {
		t.Fatalf("重复删除应渲染失败片段：%s", rec.Body.String())
	}
}
