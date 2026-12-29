package workbenchhttp

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"

	contentcontract "go_wp/internal/module/content/contract"
	l10ncontract "go_wp/internal/module/l10n/contract"
	presentationcontract "go_wp/internal/module/presentation/contract"
	presentationenums "go_wp/internal/module/presentation/enums"
	productcontract "go_wp/internal/module/product/contract"
	workbenchdto "go_wp/internal/module/workbench/dto"
	workbenchenums "go_wp/internal/module/workbench/enums"
	workbenchservice "go_wp/internal/module/workbench/service"
	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
	mw "go_wp/pkg/middleware"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

type stubProductSearch struct {
	productcontract.ProductDataSource
	searchCalls  int
	resolveCalls int
	pagerCalls   int
}

func (s *stubProductSearch) ResolveCollection(_ context.Context, _ string, _ map[string]string) ([]map[string]any, error) {
	s.resolveCalls++
	return []map[string]any{{"id": "p1", "name": "商品1"}}, nil
}
func (s *stubProductSearch) ResolveCollectionPage(_ context.Context, _ string, _ core.CollectionQuery) (core.CollectionPage, error) {
	s.pagerCalls++
	return core.CollectionPage{Items: []map[string]any{{"id": "p1", "name": "商品1"}}}, nil
}
func (s *stubProductSearch) SearchPublishedProducts(context.Context, string, string, int) ([]*productcontract.ProductSearchHit, error) {
	s.searchCalls++
	return nil, nil
}

type stubArticlePort struct{}

func (stubArticlePort) ArticleOptions(context.Context, string, string, []string, int) ([]*contentcontract.ArticleOption, error) {
	return []*contentcontract.ArticleOption{{ID: "a1", Title: "文章1"}}, nil
}

func TestWave4BArticleSearchRequiresProjectID(t *testing.T) {
	svc := workbenchservice.New(nil, nil, nil, nil, nil, nil)
	svc.Link(workbenchservice.WorkbenchLinkDeps{Articles: stubArticlePort{}})
	h := New(svc, nil, nil, nil, nil, nil)
	router := web.New(nil)
	pageview.InstallOnRouter(router)
	router.JSON().POST("/workbench/article-search", h.ArticleSearch)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/workbench/article-search", strings.NewReader(`{"q":"hi","ids":[]}`))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("缺少 projectId 应返回 400，实际 %d: %s", w.Code, w.Body.String())
	}
	if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("响应应为 JSON，实际 Content-Type=%q body=%s", ct, w.Body.String())
	}
	var env struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil {
		t.Fatalf("响应不是合法 JSON：%v body=%s", err, w.Body.String())
	}
	if env.Code != http.StatusBadRequest || strings.TrimSpace(env.Message) == "" {
		t.Fatalf("错误信封不符：%+v", env)
	}
}

func TestWave4BTemplatePreviewDraftForwardsFormLang(t *testing.T) {
	recorder := &instancePreviewRecorder{}
	h := New(workbenchservice.New(nil, nil, nil, nil, nil, nil), nil, nil, nil, recorder, nil)
	router := web.New(nil)
	router.POST("/workbench/template/preview", h.TemplatePreviewDraft)

	form := url.Values{
		"instance":      {"inst-1"},
		"projectId":     {"proj-1"},
		"draftDocument": {`{"settings":{},"root":[]}`},
		"lang":          {"en-US"},
	}
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/workbench/template/preview", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK || recorder.request == nil || recorder.request.Lang != "en-US" {
		t.Fatalf("表单 lang 未透传至预览请求: status=%d req=%+v", w.Code, recorder.request)
	}
}

func TestWave4BProductSearchItemsEmptyKeywordAndMissingProject(t *testing.T) {
	stub := &stubProductSearch{}
	svc := workbenchservice.New(nil, nil, nil, nil, stub, nil)

	items, err := svc.ProductSearchItems(context.Background(), "", "", []string{"p1"}, 10)
	if err != nil || len(items) != 0 || stub.resolveCalls != 0 {
		t.Fatalf("空 projectId + ids 不应调用 ResolveCollection: items=%v err=%v calls=%d", items, err, stub.resolveCalls)
	}

	items, err = svc.ProductSearchItems(context.Background(), "proj-1", "   ", nil, 10)
	if err != nil || len(items) != 1 || stub.searchCalls != 0 || stub.pagerCalls != 1 {
		t.Fatalf("空关键词应跳过 SearchPort 改走分页列表: items=%v err=%v search=%d pager=%d",
			items, err, stub.searchCalls, stub.pagerCalls)
	}
}

func TestWave4BL10nSlotViewsCopiesApprovedSourceAndSuggestions(t *testing.T) {
	panel := workbenchdto.InspectorPanelResp{Slots: l10ncontract.EditorSlots{Rows: []l10ncontract.EditorSlot{{
		Path:           "t1.text",
		Source:         "新标题",
		Approved:       "Old Title",
		ApprovedSource: "旧标题",
		Suggestions:    []l10ncontract.MemorySuggestion{{SourceText: "标题", Text: "Title"}},
	}}}}
	got := panel.Slots.Rows
	if len(got) != 1 || got[0].ApprovedSource != "旧标题" || len(got[0].Suggestions) != 1 || got[0].Suggestions[0].Text != "Title" {
		t.Fatalf("ApprovedSource 或 Suggestions 丢失: %+v", got)
	}
}

func (s *workbenchInstanceStub) SaveOverrideDocument(_ context.Context, req *presentationcontract.SaveOverrideReq) (*presentationcontract.InstanceResp, error) {
	s.saved = req
	return s.inst, s.err
}

func TestWave4BFailInstanceSaveDraftClashReturnsErrorKey(t *testing.T) {
	const valid = `{"id":" i1 ","projectId":"p1","draftDocument":{"root":[]},"expectedVersion":7,"confirmDetach":true,"freezeBindings":true}`
	initial := strings.Replace(valid, `"expectedVersion":7`, `"expectedVersion":0`, 1)
	for _, tc := range []struct {
		name, body string
		err        error
		status     int
		key, mode  string
	}{
		{"初始零版本冲突", initial, presentationenums.DraftVersionConflict(), 409, presentationenums.ErrDraftClash, ""},
		{"草稿冲突", valid, presentationenums.DraftVersionConflict(), 409, presentationenums.ErrDraftClash, ""},
		{"包装冲突", valid, fmt.Errorf("private: %w", presentationenums.DraftVersionConflict()), 409, presentationenums.ErrDraftClash, ""},
		{"脱离确认", valid, presentationenums.Err(presentationenums.ErrDetachConfirmRequired), 409, workbenchenums.ErrDetachConfirmRequired, ""},
		{"包装脱离确认", valid, fmt.Errorf("private: %w", presentationenums.Err(presentationenums.ErrDetachConfirmRequired)), 409, workbenchenums.ErrDetachConfirmRequired, ""},
		{"保存拒绝", valid, fmt.Errorf("%s: private", presentationenums.ErrBuildFailed), 422, "", ""},
		{"未知内部错误", valid, fmt.Errorf("private"), 422, "", ""},
		{"文档缺失", `{"id":"i1"}`, nil, 400, "", ""},
		{"实例缺失", `{"id":" ","draftDocument":{}}`, nil, 400, "", ""},
		{"非法正文", "{", nil, 400, "", ""},
		{"分块请求超限", valid + strings.Repeat(" ", 256), nil, 413, "", ""},
		{"独立文档", valid, nil, 200, "", presentationcontract.RenderModeDocument},
		{"默认模式", valid, nil, 200, "", presentationcontract.RenderModeTemplate},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &workbenchInstanceStub{err: tc.err}
			if tc.mode == presentationcontract.RenderModeDocument {
				s.inst = &presentationcontract.InstanceResp{RenderMode: tc.mode, DraftVersion: 31}
			}
			h := &Handle{instances: s}
			router := web.New(nil)
			pageview.InstallOnRouter(router)
			router.Use(mw.RequestBodyLimitMiddleware(256, 256))
			router.Scene(workbenchErrScene).JSON().POST("/workbench/instance/save", h.InstanceSave)
			w := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/workbench/instance/save?lang=en-US", strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			req.ContentLength = -1
			router.ServeHTTP(w, req)
			var payload struct {
				Code    int
				Message string
				Data    map[string]any
			}
			if err := json.Unmarshal(w.Body.Bytes(), &payload); err != nil || !strings.Contains(w.Header().Get("Content-Type"), "application/json") {
				t.Fatalf("响应非 JSON: %v body=%s", err, w.Body.String())
			}
			if w.Code != tc.status || payload.Code != tc.status || strings.Contains(w.Body.String(), "private") || tc.status != 200 && (payload.Message == "" || payload.Message == tc.key) {
				t.Fatalf("期望 %d 和公开消息，实际 %d: %s", tc.status, w.Code, w.Body.String())
			}
			var want map[string]any
			if tc.key != "" {
				want = map[string]any{"errorKey": tc.key}
			}
			if tc.mode != "" {
				want = map[string]any{"renderMode": tc.mode}
				if s.inst != nil {
					want["draftVersion"] = float64(s.inst.DraftVersion)
				}
			}
			if !reflect.DeepEqual(payload.Data, want) {
				t.Fatalf("期望 data=%v，实际 %s", want, w.Body.String())
			}
			version := int64(7)
			if tc.body == initial {
				version = 0
			}
			if tc.body != valid && tc.body != initial {
				if s.saved != nil {
					t.Fatal("无效请求到达服务")
				}
			} else if s.saved == nil || s.saved.InstanceID != "i1" || s.saved.ProjectID != "p1" || s.saved.ExpectedVersion == nil || *s.saved.ExpectedVersion != version || !s.saved.ConfirmDetach || !s.saved.FreezeBindings || string(s.saved.Document) != `{"root":[]}` {
				t.Fatalf("实例写入参数不符 %+v", s.saved)
			}
		})
	}
}

func TestWave4BTemplatePreviewQueryEscapesAndIncludesLang(t *testing.T) {
	qs := workbenchservice.TemplatePreviewQuery("tpl&1", "product", "p 1", "proj=1", "en-US")
	u, err := url.ParseQuery(qs)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if u.Get("template") != "tpl&1" || u.Get("entityId") != "p 1" || u.Get("projectId") != "proj=1" || u.Get("lang") != "en-US" {
		t.Fatalf("查询参数转义或 lang 异常: %q -> %v", qs, u)
	}
}
