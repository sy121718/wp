package workbenchhttp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	contentcontract "go_wp/internal/module/content/contract"
	l10ncontract "go_wp/internal/module/l10n/contract"
	presentationenums "go_wp/internal/module/presentation/enums"
	productcontract "go_wp/internal/module/product/contract"
	workbenchservice "go_wp/internal/module/workbench/service"
	"go_wp/pkg/builder/core"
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
	svc := workbenchservice.New(nil, nil, nil, nil, nil)
	svc.Link(workbenchservice.WorkbenchLinkDeps{Articles: stubArticlePort{}})
	h := New(svc, nil, nil, nil, nil, nil)
	router := web.New(nil)
	router.POST("/workbench/article-search", h.ArticleSearch)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/workbench/article-search", strings.NewReader(`{"q":"hi","ids":[]}`))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("缺少 projectId 应返回 400，实际 %d: %s", w.Code, w.Body.String())
	}
}

func TestWave4BTemplatePreviewDraftForwardsFormLang(t *testing.T) {
	recorder := &instancePreviewRecorder{}
	h := New(workbenchservice.New(nil, nil, nil, nil, nil), nil, nil, nil, recorder, nil)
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
	svc := workbenchservice.New(nil, nil, nil, nil, stub)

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
	got := l10nSlotViews([]l10ncontract.EditorSlot{{
		Path:           "t1.text",
		Source:         "新标题",
		Approved:       "Old Title",
		ApprovedSource: "旧标题",
		Suggestions:    []l10ncontract.MemorySuggestion{{SourceText: "标题", Text: "Title"}},
	}})
	if len(got) != 1 || got[0].ApprovedSource != "旧标题" || len(got[0].Suggestions) != 1 || got[0].Suggestions[0].Text != "Title" {
		t.Fatalf("ApprovedSource 或 Suggestions 丢失: %+v", got)
	}
}

func TestWave4BFailInstanceSaveDraftClashReturnsErrorKey(t *testing.T) {
	h := New(workbenchservice.New(nil, nil, nil, nil, nil), nil, nil, nil, nil, nil)
	router := web.New(nil)
	router.POST("/workbench/instance/save", func(c *web.Ctx) {
		h.failInstanceSave(c, presentationenums.DraftVersionConflict())
	})
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/workbench/instance/save?lang=en-US", nil)
	router.ServeHTTP(w, req)
	if w.Code != http.StatusConflict {
		t.Fatalf("期望 409，实际 %d: %s", w.Code, w.Body.String())
	}
	var payload struct {
		Data struct {
			ErrorKey string `json:"errorKey"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &payload); err != nil {
		t.Fatalf("响应非 JSON: %v body=%s", err, w.Body.String())
	}
	if payload.Data.ErrorKey != presentationenums.ErrDraftClash {
		t.Fatalf("期望 errorKey=%q，实际 %q body=%s", presentationenums.ErrDraftClash, payload.Data.ErrorKey, w.Body.String())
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
