package feature

import (
	"context"
	workbenchservice "go_wp/internal/module/workbench/service"
	json "go_wp/pkg/jsonx"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	pagedto "go_wp/internal/module/page/dto"
	workbenchhttp "go_wp/internal/module/workbench/http"
	"go_wp/internal/templates"
	"go_wp/pkg/view"

	"go_wp/pkg/web"
)

func TestWorkbenchPreviewDraft(t *testing.T) {
	db, svc, projectID := newPageService(t)
	ctx := context.Background()
	initialDocument := `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"heading-initial","type":"core.heading","props":{"text":"初始标题"}}]}`
	created, err := svc.Create(ctx, &pagedto.CreateReq{
		ProjectID: projectID, SiteID: defaultSiteIDForProject(t, db, projectID),
		Kind:              "home",
		ContentTargetType: "none",
		DraftPath:         "/workbench-preview",
		DraftDocument:     json.RawMessage(initialDocument),
	})
	if err != nil {
		t.Fatalf("创建测试页面失败: %v", err)
	}
	before, err := svc.Detail(ctx, &pagedto.DetailReq{ProjectID: projectID, ID: created.ID})
	if err != nil {
		t.Fatalf("查询初始草稿失败: %v", err)
	}

	handle := workbenchhttp.New(workbenchservice.New(svc, nil, nil, nil, nil, nil), svc, nil, nil, nil, nil)
	router := web.New(nil)
	view.InstallOnRouter(router)
	pages := router.Scene("workbench").Page()
	pages.GET("/workbench/preview", handle.Preview)
	pages.POST("/workbench/preview", handle.PreviewDraft)

	getRecorder := httptest.NewRecorder()
	router.ServeHTTP(getRecorder, httptest.NewRequest(http.MethodGet, "/workbench/preview?id="+created.ID+"&editor=1", nil))
	if getRecorder.Code != http.StatusOK || !strings.Contains(getRecorder.Body.String(), "初始标题") || !strings.Contains(getRecorder.Body.String(), `class="sky-c-heading-initial"`) || !strings.Contains(getRecorder.Body.String(), `<script src="/static/js/workbench/editor_bridge.js?`) {
		t.Fatalf("已保存草稿预览失败: status=%d body=%s", getRecorder.Code, getRecorder.Body.String())
	}

	temporaryDocument := `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"heading-1","type":"core.heading","props":{"text":"未保存即时预览"}}]}`
	body := url.Values{
		"id":              {created.ID},
		"expectedVersion": {"1"},
		"draftDocument":   {temporaryDocument},
	}.Encode()
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/workbench/preview", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("临时预览失败: status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), "未保存即时预览") || !strings.Contains(recorder.Body.String(), `class="sky-c-heading-1"`) || !strings.Contains(recorder.Body.String(), `<script src="/static/js/workbench/editor_bridge.js?`) {
		t.Fatalf("临时预览缺少编译内容或编辑器桥接: %s", recorder.Body.String())
	}

	// 顶栏独立预览与画布共用草稿 POST，只有画布会带编辑器覆盖层。
	standalone := httptest.NewRecorder()
	request = httptest.NewRequest(http.MethodPost, "/workbench/preview", strings.NewReader(body+"&editor=0"))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	router.ServeHTTP(standalone, request)
	preview := standalone.Body.String()
	if standalone.Code != http.StatusOK || !strings.Contains(preview, "未保存即时预览") ||
		!strings.Contains(preview, `name="site-preview-mode" content="readonly"`) ||
		strings.Contains(preview, "editor_bridge.js") || strings.Contains(preview, "初始标题") {
		t.Fatalf("独立预览应使用当前草稿、保留只读模式且去掉编辑桥: status=%d body=%s", standalone.Code, preview)
	}

	page, err := svc.Detail(ctx, &pagedto.DetailReq{ProjectID: projectID, ID: created.ID})
	if err != nil {
		t.Fatalf("查询测试页面失败: %v", err)
	}
	if string(page.DraftDocument) != string(before.DraftDocument) || page.DraftVersion != before.DraftVersion || page.UpdatedAt != before.UpdatedAt {
		t.Fatalf("临时预览不得修改草稿: %+v", page)
	}
}

func TestWorkbenchPreviewDraftRejectsStaleVersion(t *testing.T) {
	db, svc, projectID := newPageService(t)
	ctx := context.Background()
	created, err := svc.Create(ctx, &pagedto.CreateReq{
		ProjectID: projectID, SiteID: defaultSiteIDForProject(t, db, projectID),
		Kind:              "home",
		ContentTargetType: "none",
		DraftPath:         "/workbench-preview-stale",
		DraftDocument:     json.RawMessage(pageDocument),
	})
	if err != nil {
		t.Fatalf("创建测试页面失败: %v", err)
	}

	handle := workbenchhttp.New(workbenchservice.New(svc, nil, nil, nil, nil, nil), svc, nil, nil, nil, nil)
	router := web.New(nil)
	router.SetRenderer(templates.NewJetHTMLRender("../../../../internal/templates", true))
	view.InstallOnRouter(router)
	router.Scene("workbench").Page().POST("/workbench/preview", handle.PreviewDraft)
	body := url.Values{
		"id":              {created.ID},
		"expectedVersion": {"2"},
		"draftDocument":   {pageDocument},
	}.Encode()
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/workbench/preview", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusConflict {
		t.Fatalf("旧版本临时预览应拒绝: status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}
