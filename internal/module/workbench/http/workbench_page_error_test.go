package workbenchhttp

import (
	"context"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	workbenchservice "go_wp/internal/module/workbench/service"
	json "go_wp/pkg/jsonx"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"

	blockcontract "go_wp/internal/module/block/contract"
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	pagedto "go_wp/internal/module/page/dto"
	presentationcontract "go_wp/internal/module/presentation/contract"
	workbenchenums "go_wp/internal/module/workbench/enums"
	"go_wp/internal/templates"
	"go_wp/pkg/builder"
	"go_wp/pkg/facing"
	"go_wp/pkg/i18n"
	"go_wp/pkg/response"
	"go_wp/pkg/view"
	"go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

type workbenchPageStub struct {
	workbenchservice.PagePreviewPort
	projectErr error

	page *pagedto.PageResp
}

func (s *workbenchPageStub) ProjectOfPage(_ context.Context, _ string) (string, error) {
	if s.projectErr != nil {
		return "", s.projectErr
	}
	return "project-1", nil
}

func (s *workbenchPageStub) Detail(_ context.Context, _ *pagedto.DetailReq) (*pagedto.PageResp, error) {
	if s.page == nil {
		return nil, errors.New("stub: 页面记录不存在")
	}
	return s.page, nil
}

func newWorkbenchDocumentRouter(t *testing.T, path string, handler any) *web.Router {
	t.Helper()
	router := web.New(nil)
	jet.InstallRenderScope()
	router.SetRenderer(templates.NewJetHTMLRender("../../../templates", true))
	view.InstallOnRouter(router)
	router.Group("").Page().GET(path, handler)
	if err := router.Group(path).BindViews(); err != nil {
		t.Fatal(err)
	}
	return router
}

func assertWorkbenchPageError(t *testing.T, rec *httptest.ResponseRecorder, wantCode int, wantText string) string {
	t.Helper()
	body := rec.Body.String()
	if rec.Code != wantCode || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/html") ||
		!strings.Contains(body, "<!DOCTYPE html>") || !strings.Contains(body, "data-ui-error") || !strings.Contains(body, wantText) {
		t.Fatalf("期望整页错误 %d %q，得到 %d %s", wantCode, wantText, rec.Code, body)
	}
	return body
}

// assertWorkbenchJSONError 断言数据出口的 JSON 信封，并返回 message 供调用方续断业务文案。
func assertWorkbenchJSONError(t *testing.T, rec *httptest.ResponseRecorder, wantCode int, wantText string) string {
	t.Helper()

	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "application/json") {
		t.Fatalf("失败出口必须是 JSON（Content-Type 含 application/json），得到 %q：%s", ct, rec.Body.String())
	}

	var body struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("失败响应不是合法 JSON：%v，实际：%s", err, rec.Body.String())
	}
	if rec.Code != wantCode || body.Code != wantCode {
		t.Fatalf("状态码应为 %d，得到 HTTP %d / code %d：%s", wantCode, rec.Code, body.Code, rec.Body.String())
	}
	if strings.TrimSpace(body.Message) == "" {
		t.Fatalf("message 不能为空：%s", rec.Body.String())
	}
	if wantText != "" && !strings.Contains(body.Message, wantText) {
		t.Fatalf("message 应含 %q，实际 %q", wantText, body.Message)
	}
	return body.Message
}

func TestWorkbenchPageErrorRendersDocument(t *testing.T) {
	// 词库注入值照生产 seed 抄：取词收口后 message 归词库，不注入就会落到裸 key。
	i18n.InjectForTest(map[string]map[string]string{
		workbenchenums.ErrMissingPageID: {"zh-CN": "缺少页面 id"},
	}, nil)
	t.Cleanup(func() { i18n.InjectForTest(nil, nil) })

	router := newWorkbenchDocumentRouter(t, "/workbench", workbenchModeDeps{pages: &workbenchPageStub{}}.newHandle().Workbench)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/workbench?lang=zh-CN", nil))

	msg := assertWorkbenchPageError(t, rec, http.StatusBadRequest, "缺少页面 id")
	if strings.Contains(msg, workbenchenums.ErrMissingPageID) {
		t.Errorf("message 漏出了 i18n key：%q", msg)
	}
}

func TestWorkbenchPageErrorDistinguishesMissingParamPageGoneAndServerFault(t *testing.T) {

	i18n.InjectForTest(map[string]map[string]string{
		workbenchenums.ErrMissingPageID:     {"zh-CN": "缺少页面 id"},
		workbenchenums.ErrPageNotFound:      {"zh-CN": "页面不存在"},
		workbenchenums.ErrDraftEncodeFailed: {"zh-CN": "草稿文档序列化失败"},
	}, nil)
	t.Cleanup(func() { i18n.InjectForTest(nil, nil) })

	rawErr := errors.New(`pq: relation "pages" does not exist`)

	badDraft := &pagedto.PageResp{
		ID: "page-1", ProjectID: "project-1",
		DraftDocument: json.RawMessage("{ 这不是 JSON"),
	}

	cases := []struct {
		name       string
		stub       *workbenchPageStub
		url        string
		wantStatus int
		wantText   string
	}{
		{"缺参：请求事实", &workbenchPageStub{}, "/workbench?lang=zh-CN", http.StatusBadRequest, "缺少页面 id"},
		{"页面取不到：目标事实", &workbenchPageStub{projectErr: rawErr}, "/workbench?id=page-1&lang=zh-CN", http.StatusNotFound, "页面不存在"},
		{"草稿序列化失败：未知内部异常", &workbenchPageStub{page: badDraft}, "/workbench?id=page-1&lang=zh-CN", http.StatusInternalServerError, "草稿文档序列化失败"},
	}
	allTexts := make([]string, 0, len(cases))
	for _, tc := range cases {
		allTexts = append(allTexts, tc.wantText)
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			router := newWorkbenchDocumentRouter(t, "/workbench", workbenchModeDeps{pages: tc.stub}.newHandle().Workbench)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.url, nil))

			msg := assertWorkbenchPageError(t, rec, tc.wantStatus, tc.wantText)
			for _, other := range allTexts {
				if other != tc.wantText && strings.Contains(msg, other) {
					t.Errorf("三档文案必须互不混同：本页（%s）出现了别档文案 %q", tc.wantText, other)
				}
			}

			for _, leak := range []string{rawErr.Error(), "这不是 JSON", "invalid character"} {
				if strings.Contains(msg, leak) {
					t.Errorf("内部原文漏进了响应体：%q", leak)
				}
			}
		})
	}
}

func TestWorkbenchPageErrorTextFollowsRequestLanguage(t *testing.T) {
	i18n.InjectForTest(map[string]map[string]string{
		workbenchenums.ErrPageNotFound: {"zh-CN": "页面不存在", "en-US": "Page not found"},
	}, nil)
	t.Cleanup(func() { i18n.InjectForTest(nil, nil) })

	for _, tc := range []struct{ lang, want string }{
		{"zh-CN", "页面不存在"},
		{"en-US", "Page not found"},
	} {
		t.Run(tc.lang, func(t *testing.T) {
			stub := &workbenchPageStub{projectErr: errors.New("stub: 取不到")}
			router := newWorkbenchDocumentRouter(t, "/workbench", workbenchModeDeps{pages: stub}.newHandle().Workbench)
			req := httptest.NewRequest(http.MethodGet, "/workbench?id=page-1", nil)
			req.Header.Set("Accept-Language", tc.lang)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			msg := assertWorkbenchPageError(t, rec, http.StatusNotFound, tc.want)
			if strings.Contains(msg, workbenchenums.ErrPageNotFound) {
				t.Errorf("%s 的 message 漏出了 i18n key：%q", tc.lang, msg)
			}
		})
	}
}

type workbenchBlockStub struct {
	blockcontract.BlockService
	block *blockcontract.BlockResp
	err   error
}

func (s *workbenchBlockStub) List(_ context.Context, _ *blockcontract.ListReq) ([]blockcontract.BlockResp, error) {
	return nil, nil
}

func (s *workbenchBlockStub) Detail(_ context.Context, _ *blockcontract.DetailReq) (*blockcontract.BlockResp, error) {
	if s.err != nil {
		return nil, s.err
	}
	if s.block == nil {
		return nil, errors.New("stub: 块记录不存在")
	}
	return s.block, nil
}

type workbenchTemplateStub struct {
	contenttemplatecontract.ContentTemplateService
	tpl *contenttemplatecontract.TemplateResp
	err error
}

func (s *workbenchTemplateStub) Get(_ context.Context, _ *contenttemplatecontract.GetReq) (*contenttemplatecontract.TemplateResp, error) {
	return s.answer()
}

func (s *workbenchTemplateStub) GetScoped(_ context.Context, _, _ string) (*contenttemplatecontract.TemplateResp, error) {
	return s.answer()
}

func (s *workbenchTemplateStub) answer() (*contenttemplatecontract.TemplateResp, error) {
	if s.err != nil {
		return nil, s.err
	}
	return s.tpl, nil
}

type workbenchTemplatePreviewStub struct{}

func (workbenchTemplatePreviewStub) PreviewInstance(context.Context, *presentationcontract.PreviewInstanceReq) (*presentationcontract.PreviewInstanceResp, error) {
	return &presentationcontract.PreviewInstanceResp{}, nil
}

type workbenchInstanceStub struct {
	presentationcontract.PresentationService
	inst  *presentationcontract.InstanceResp
	saved *presentationcontract.SaveOverrideReq
	err   error
}

func (s *workbenchInstanceStub) Get(_ context.Context, _ *presentationcontract.GetReq) (*presentationcontract.InstanceResp, error) {
	if s.err != nil {
		return nil, s.err
	}
	if s.inst == nil {
		return nil, errors.New("stub: 实例记录不存在")
	}
	return s.inst, nil
}

type workbenchModeDeps struct {
	pages            workbenchservice.PagePreviewPort
	blocks           blockcontract.BlockService
	contentTemplates contenttemplatecontract.ContentTemplateService
	templatePreview  presentationcontract.InstancePreviewer
	instances        presentationcontract.PresentationService
}

func (d workbenchModeDeps) newHandle() *Handle {

	h := New(workbenchservice.New(d.pages, nil, d.blocks, d.contentTemplates, nil, nil), d.pages, nil, nil, d.templatePreview, nil)
	h.instances = d.instances
	return h
}

func TestWorkbenchModeErrorBranchesRenderDocument(t *testing.T) {

	// 这一族用例断的是「响应体里给用户看的文案」。取词收口后 enums 只声明 key，
	// 成品句归词库，所以必须先把生产词库里的这些词条注入进来 —— 否则缺词会落到
	// 共享归口文案（系统内部错误），测的就不是本来的业务事实了。
	// 期望值一律照生产 seed 抄，不为了迁就代码改短改长：
	// 292 是 workbench.err.* 的首屏批次，viewmode 相关词条各自在自己的迁移里。
	i18n.InjectForTest(map[string]map[string]string{
		workbenchenums.ErrBlockNotFound:                        {"zh-CN": "全局块不存在"},
		workbenchenums.ErrBlockEncodeFailed:                    {"zh-CN": "块文档序列化失败"},
		workbenchenums.ErrTemplateEncodeFailed:                 {"zh-CN": "模板文档序列化失败"},
		workbenchenums.ErrDraftEncodeFailed:                    {"zh-CN": "草稿文档序列化失败"},
		workbenchenums.ErrPreviewEntityIDRequired:              {"zh-CN": "缺少 {type} 的样例实体 id"},
		workbenchenums.ErrTemplateNotFound:                     {"zh-CN": "模板不存在"},
		workbenchenums.ErrInstanceNotFound:                     {"zh-CN": "实例不存在"},
		workbenchenums.ErrInstanceNoDocument:                   {"zh-CN": "这个实例还没有可编辑的文档"},
		workbenchenums.ErrContentTemplateEditNotAssembled:      {"zh-CN": "内容模板编辑能力未装配"},
		workbenchenums.ErrInstanceEditNotAssembled:             {"zh-CN": "实例编辑能力未装配"},
		workbenchenums.ErrStructureTemplatePreviewNotAssembled: {"zh-CN": "无实体模板预览能力未装配"},
	}, nil)
	t.Cleanup(func() { i18n.InjectForTest(nil, nil) })

	rawErr := errors.New(`pq: relation "blocks" does not exist`)
	goodDoc := json.RawMessage(`{"type":"root"}`)
	badJSON := json.RawMessage("{ 这不是 JSON")

	blockBad := &blockcontract.BlockResp{ID: "block-1", ProjectID: "project-1", Name: "页眉", Kind: "header", Document: badJSON}
	tplOK := &contenttemplatecontract.TemplateResp{ID: "tpl-1", Name: "商品卡", EntityType: "product", DraftDocument: goodDoc}
	tplBad := &contenttemplatecontract.TemplateResp{ID: "tpl-1", Name: "商品卡", EntityType: "product", DraftDocument: badJSON}
	tplHeader := &contenttemplatecontract.TemplateResp{ID: "tpl-2", Name: "页眉", EntityType: contenttemplatecontract.EntityTypeHeader, DraftDocument: goodDoc}
	instBad := &presentationcontract.InstanceResp{ID: "inst-1", ProjectID: "project-1", EntityType: "product", EntityID: "42", Document: badJSON}
	instNoDoc := &presentationcontract.InstanceResp{ID: "inst-1", ProjectID: "project-1", EntityType: "product", EntityID: "42"}

	const (
		blockURL = "/workbench?block=block-1&lang=zh-CN"
		tplURL   = "/workbench?template=tpl-1&entityType=product&entityId=42&lang=zh-CN"
		instURL  = "/workbench?instance=inst-1&lang=zh-CN"
	)

	cases := []struct {
		name       string
		deps       workbenchModeDeps
		url        string
		wantStatus int
		wantText   string
	}{
		{"块不存在：目标事实",
			workbenchModeDeps{blocks: &workbenchBlockStub{err: rawErr}}, blockURL,
			http.StatusNotFound, "全局块不存在"},
		{"块文档序列化失败：未知内部异常",
			workbenchModeDeps{blocks: &workbenchBlockStub{block: blockBad}}, blockURL,
			http.StatusInternalServerError, "块文档序列化失败"},
		{"模板编辑能力未装配：服务事实",
			workbenchModeDeps{}, "/workbench?template=tpl-1&lang=zh-CN",
			http.StatusServiceUnavailable, "内容模板编辑能力未装配"},
		{"模板不存在：目标事实",
			workbenchModeDeps{contentTemplates: &workbenchTemplateStub{err: rawErr}}, tplURL,
			http.StatusNotFound, "模板不存在"},

		{"普通模板缺样例实体：请求事实（{type} 替换）",
			workbenchModeDeps{contentTemplates: &workbenchTemplateStub{tpl: tplOK}, templatePreview: workbenchTemplatePreviewStub{}},
			"/workbench?template=tpl-1&entityType=product&lang=zh-CN",
			http.StatusBadRequest, "product"},
		{"模板预览能力未装配：服务事实",
			workbenchModeDeps{contentTemplates: &workbenchTemplateStub{tpl: tplOK}}, tplURL,
			http.StatusServiceUnavailable, "内容模板编辑能力未装配"},
		{"无实体模板预览能力未装配：服务事实",
			workbenchModeDeps{contentTemplates: &workbenchTemplateStub{tpl: tplHeader}}, "/workbench?template=tpl-2&lang=zh-CN",
			http.StatusServiceUnavailable, "无实体模板预览能力未装配"},
		{"模板文档序列化失败：未知内部异常",
			workbenchModeDeps{contentTemplates: &workbenchTemplateStub{tpl: tplBad}, templatePreview: workbenchTemplatePreviewStub{}}, tplURL,
			http.StatusInternalServerError, "模板文档序列化失败"},
		{"实例编辑能力未装配：服务事实",
			workbenchModeDeps{}, instURL,
			http.StatusServiceUnavailable, "实例编辑能力未装配"},
		{"实例不存在：目标事实",
			workbenchModeDeps{instances: &workbenchInstanceStub{err: rawErr}}, instURL,
			http.StatusNotFound, "实例不存在"},

		{"实例无可编辑文档：业务状态（facing 文案）",
			workbenchModeDeps{instances: &workbenchInstanceStub{inst: instNoDoc}}, instURL,
			http.StatusUnprocessableEntity, "这个实例还没有可编辑的文档"},
		{"实例文档序列化失败：未知内部异常",
			workbenchModeDeps{instances: &workbenchInstanceStub{inst: instBad}}, instURL,
			http.StatusInternalServerError, "草稿文档序列化失败"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			router := newWorkbenchDocumentRouter(t, "/workbench", tc.deps.newHandle().Workbench)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.url, nil))

			msg := assertWorkbenchPageError(t, rec, tc.wantStatus, tc.wantText)

			for _, leak := range []string{
				rawErr.Error(), "这不是 JSON", "invalid character", "{type}",
				workbenchenums.ErrBlockNotFound, workbenchenums.ErrTemplateNotFound,
				workbenchenums.ErrInstanceNotFound, workbenchenums.ErrPreviewEntityIDRequired,
				workbenchenums.ErrComponentSchemaEncodeFailed,
			} {
				if strings.Contains(msg, leak) {
					t.Errorf("响应体里漏出了不该出现的原文 / key：%q", leak)
				}
			}
		})
	}
}

func TestComponentSchemaBuildFailureIsNotInducible(t *testing.T) {
	first, err := builder.ComponentSchemas()
	if err != nil {
		t.Fatalf("进程第一次构建组件 schema 就失败：%v（构建分支在请求路径上本就不可达，这里更无从覆盖）", err)
	}
	if len(first) == 0 {
		t.Fatal("组件 schema 为空：注册表没装配")
	}
}

func TestComponentSchemasReturnsIndependentCopy(t *testing.T) {
	const probe = "__independent_copy_probe__"

	first, err := builder.ComponentSchemas()
	if err != nil {
		t.Fatalf("取组件 schema 失败：%v", err)
	}
	first[probe] = json.RawMessage(`{"k":1}`)

	second, err := builder.ComponentSchemas()
	if err != nil {
		t.Fatalf("第二次取组件 schema 失败：%v", err)
	}
	if _, ok := second[probe]; ok {
		t.Error("改第一份返回值在第二次调用里看得见：返回的不是独立副本 —— " +
			"调用方合并自己的条目就是在写进程级缓存，并发画布请求会撞 map（DATA RACE）")
	}
	if reflect.ValueOf(first).Pointer() == reflect.ValueOf(second).Pointer() {
		t.Error("两次调用返回了同一张 map：缓存被按引用透传出去了")
	}

	if len(second) == 0 {
		t.Fatal("副本里没有内置组件 schema")
	}
}

func newWorkbenchErrorProbeRouter(t *testing.T, handler any) *web.Router {
	t.Helper()
	router := web.New(nil)
	router.SetRenderer(templates.NewJetHTMLRender("../../../templates", true))
	view.InstallOnRouter(router)
	router.Scene(workbenchErrScene).JSON().GET("/probe", handler)
	return router
}

func TestWorkbenchErrorKeysRenderJSONWithoutLeak(t *testing.T) {
	keys := []string{
		workbenchenums.ErrBlockNotFound,
		workbenchenums.ErrBlockEncodeFailed,
		workbenchenums.ErrTemplateNotFound,
		workbenchenums.ErrTemplateEncodeFailed,
		workbenchenums.ErrEditorMetaEncodeFailed,
		workbenchenums.ErrComponentSchemaBuildFailed,
		workbenchenums.ErrComponentSchemaEncodeFailed,
		workbenchenums.ErrContentTemplateEditNotAssembled,
		workbenchenums.ErrStructureTemplatePreviewNotAssembled,
		workbenchenums.ErrInstanceEditNotAssembled,
		workbenchenums.ErrInstanceNotFound,
		workbenchenums.ErrDraftEncodeFailed,
	}

	// 每个 key 给一条可辨识的译文：message 必须等于它而不是裸 key —— 这条比原先
	// 「渲染出非空消息槽」更硬，因为它同时证明「key 真的被词库换掉了」。
	dict := make(map[string]map[string]string, len(keys))
	for _, key := range keys {
		dict[key] = map[string]string{"zh-CN": "译文:" + key}
	}
	i18n.InjectForTest(dict, nil)
	t.Cleanup(func() { i18n.InjectForTest(nil, nil) })

	for _, key := range keys {
		t.Run(key, func(t *testing.T) {
			router := newWorkbenchErrorProbeRouter(t, func(c *web.Ctx) {
				response.ErrorWithMessage(c, http.StatusInternalServerError, key)
			})
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/probe?lang=zh-CN", nil))

			msg := assertWorkbenchJSONError(t, rec, http.StatusInternalServerError, "译文:")
			if msg == key {
				t.Errorf("message 是裸 key，说明取词没生效：%q", msg)
			}
			if msg != "译文:"+key {
				t.Errorf("message 应等于注入的译文，实际 %q", msg)
			}
		})
	}
}

func TestWorkbenchModesRenderSuccessDocument(t *testing.T) {
	i18n.InjectForTest(map[string]map[string]string{
		workbenchenums.TitleEditor:         {"zh-CN": "可视化编辑器"},
		workbenchenums.TitleBlockPrefix:    {"zh-CN": "编辑块："},
		workbenchenums.TitleTemplatePrefix: {"zh-CN": "编辑模板："},
		workbenchenums.TitleInstance:       {"zh-CN": "自定义本站页面"},
		workbenchenums.ModeFollowTemplate:  {"zh-CN": "跟随模板中"},
		workbenchenums.ModeDocument:        {"zh-CN": "独立文档"},
	}, nil)
	t.Cleanup(func() { i18n.InjectForTest(nil, nil) })

	goodDoc := json.RawMessage(`{"type":"root","children":[]}`)
	pageOK := &pagedto.PageResp{ID: "page-1", ProjectID: "project-1", DraftPath: "/home", DraftVersion: 2, DraftDocument: goodDoc}
	blockOK := &blockcontract.BlockResp{ID: "block-1", ProjectID: "project-1", Name: "页眉", Kind: "header", Document: goodDoc}
	tplOK := &contenttemplatecontract.TemplateResp{ID: "tpl-1", ProjectID: "project-1", Name: "商品卡", EntityType: "product", DraftDocument: goodDoc}
	instOK := &presentationcontract.InstanceResp{ID: "inst-1", ProjectID: "project-1", EntityType: "product", EntityID: "42", Document: goodDoc}

	cases := []struct {
		name string
		deps workbenchModeDeps
		url  string
		want []string
	}{
		{"页面模式", workbenchModeDeps{pages: &workbenchPageStub{page: pageOK}, blocks: &workbenchBlockStub{}}, "/workbench?id=page-1&lang=zh-CN", []string{"/home", "page-1"}},
		{"全局块模式", workbenchModeDeps{blocks: &workbenchBlockStub{block: blockOK}}, "/workbench?block=block-1&lang=zh-CN", []string{"页眉", "block-1"}},
		{"模板模式", workbenchModeDeps{blocks: &workbenchBlockStub{}, contentTemplates: &workbenchTemplateStub{tpl: tplOK}, templatePreview: workbenchTemplatePreviewStub{}}, "/workbench?template=tpl-1&entityType=product&entityId=42&lang=zh-CN", []string{"商品卡", "tpl-1"}},
		{"实例模式", workbenchModeDeps{blocks: &workbenchBlockStub{}, instances: &workbenchInstanceStub{inst: instOK}}, "/workbench?instance=inst-1&lang=zh-CN&returnUrl=%2Fadmin%2Fproducts%2Fedit%3Fproduct%3D42%23pd-layout", []string{"inst-1", "product", "保存并发布", `href="/admin/products/edit?product=42#pd-layout"`}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			router := newWorkbenchDocumentRouter(t, "/workbench", tc.deps.newHandle().Workbench)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.url, nil))

			body := rec.Body.String()
			if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/html") {
				t.Fatalf("期望 200 text/html，得到 %d %q：%s", rec.Code, rec.Header().Get("Content-Type"), body)
			}
			if strings.Contains(body, "data-ui-error") {
				t.Fatalf("成功响应不应包含错误标记：%s", body)
			}
			for _, w := range tc.want {
				if !strings.Contains(body, w) {
					t.Errorf("响应体缺少模式标识 %q", w)
				}
			}
		})
	}
}

func TestWorkbenchModeExitShapes(t *testing.T) {
	// 四模式的成功与业务错误状态/文案已由 TestWorkbenchModesRenderSuccessDocument
	// 和 TestWorkbenchModeErrorBranchesRenderDocument 走真实 HTTP 链路覆盖。
	// 这里仅保留行为测试无法直接证明的约束：各模式入口不得用 c.String/c.HTML/
	// renderWorkbenchPageError 另造错误出口，且 renderCanvas 保留元数据序列化失败出口。
	fset := token.NewFileSet()
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("读包目录失败：%v", err)
	}
	funcs := make(map[string]*ast.FuncDecl)
	for _, e := range entries {
		n := e.Name()
		if e.IsDir() || !strings.HasSuffix(n, ".go") || strings.HasSuffix(n, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, n, nil, 0)
		if err != nil {
			t.Fatalf("解析 %s 失败：%v", n, err)
		}
		for _, decl := range file.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && fn.Body != nil {
				funcs[fn.Name.Name] = fn
			}
		}
	}

	bans := map[string][]string{
		"Workbench":             {"String", "HTML", "renderWorkbenchPageError"},
		"renderCanvas":          {"String", "HTML", "renderWorkbenchPageError"},
		"workbenchBlock":        {"String", "HTML", "renderWorkbenchPageError"},
		"workbenchTemplate":     {"String", "HTML", "renderWorkbenchPageError"},
		"workbenchInstance":     {"String", "HTML", "renderWorkbenchPageError"},
		"previewTemplateTarget": {"String", "HTML"},
	}
	for name, banned := range bans {
		fn, ok := funcs[name]
		if !ok {
			t.Fatalf("在包源码中找不到函数 %q", name)
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			var callee string
			switch fun := call.Fun.(type) {
			case *ast.Ident:
				callee = fun.Name
			case *ast.SelectorExpr:
				callee = fun.Sel.Name
			}
			for _, b := range banned {
				if callee == b {
					t.Errorf("%s 不得调用 %s 另造失败出口", name, b)
				}
			}
			return true
		})
	}
	hasMetaErr := false
	ast.Inspect(funcs["renderCanvas"].Body, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok && sel.Sel.Name == "ErrEditorMetaEncodeFailed" {
			hasMetaErr = true
		}
		return true
	})
	if !hasMetaErr {
		t.Errorf("renderCanvas 缺少 ErrEditorMetaEncodeFailed 失败出口")
	}
}

func TestCanvasSchemaEncoding(t *testing.T) {
	for _, tc := range []struct {
		key     string
		schemas map[string]json.RawMessage
		err     error
	}{
		{workbenchenums.ErrComponentSchemaBuildFailed, nil, errors.New("internal component error")},
		{workbenchenums.ErrComponentSchemaEncodeFailed, map[string]json.RawMessage{"bad": json.RawMessage("{")}, nil},
	} {
		raw, err := encodeCanvasSchemas(tc.schemas, tc.err)
		if code, _ := facing.StatusOf(err); code != http.StatusInternalServerError || !errors.Is(err, facing.New(tc.key)) || raw != "" {
			t.Errorf("组件描述失败应返回 500 和 %s，实际 %d %v %q", tc.key, code, err, raw)
		}
	}
	raw, err := encodeCanvasSchemas(map[string]json.RawMessage{"demo": json.RawMessage(`{"title":"</script>"}`)}, nil)
	var decoded map[string]map[string]string
	if err != nil || strings.Contains(raw, "</script>") || json.Unmarshal([]byte(raw), &decoded) != nil || decoded["demo"]["title"] != "</script>" {
		t.Fatalf("组件描述未安全保留原文，得到 %s %v", raw, err)
	}
}
