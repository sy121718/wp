package contenttemplatehttp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
	contenttemplateenums "go_wp/internal/module/contenttemplate/enums"
	"go_wp/internal/templates"
	json "go_wp/pkg/jsonx"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

type ctArticleCreateStub struct {
	contenttemplatecontract.ContentTemplateService
	got *contenttemplatedto.CreateReq
	err error
}

func (s *ctArticleCreateStub) Create(_ context.Context, req *contenttemplatedto.CreateReq) (*contenttemplatedto.TemplateResp, error) {
	s.got = req
	if s.err != nil {
		return nil, s.err
	}
	return &contenttemplatedto.TemplateResp{ID: "tpl-article"}, nil
}

func postArticleTemplateCreate(t *testing.T, svc contenttemplatecontract.ContentTemplateService, form url.Values) (*httptest.ResponseRecorder, string) {
	t.Helper()
	r := web.New(nil)
	pageview.InstallOnRouter(r)
	r.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "templates"), true))
	r.Use(pageview.FailureMiddleware(pageview.RenderFailure))
	r.Use(pageview.UseSuccess(pageview.NewSuccessWriter()))
	r.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	r.POST("/admin/content-templates/create-article", (&Handle{create: svc.Create}).CreateArticleTemplate)
	req := httptest.NewRequest(http.MethodPost, "/admin/content-templates/create-article", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec, rec.Body.String()
}

// 只读取创建入口关心的节点语义，避免把预设文案、布局层数或 JSON 排版当作接口约定。
type presetNode struct {
	Type     string
	Props    struct{ Tag, Text, Source, Value string }
	Bindings map[string]struct{ Field string }
	Children []presetNode
}

func presetNodes(t *testing.T, raw json.RawMessage) []presetNode {
	t.Helper()
	var doc struct{ Root []presetNode }
	if err := json.Unmarshal(raw, &doc); err != nil || len(doc.Root) == 0 {
		t.Fatalf("默认文档解析失败或缺少根节点：%v", err)
	}
	nodes := doc.Root
	for i := 0; i < len(nodes); i++ {
		nodes = append(nodes, nodes[i].Children...)
	}
	return nodes
}

// TestCreateArticleTemplateUsesDefaultArticleDocument 钉住页面写端点的业务形状：
// 只收工程与名称，实体类型固定 article、角色固定 detail，默认文档必须可解析且含文章绑定。
func TestCreateArticleTemplateUsesDefaultArticleDocument(t *testing.T) {
	stub := &ctArticleCreateStub{}
	rec, body := postArticleTemplateCreate(t, stub, url.Values{"project": {"p1"}, "name": {" 文章详情页 "}})
	if rec.Code != http.StatusOK {
		t.Fatalf("创建失败：status=%d body=%s", rec.Code, body)
	}
	if rec.Header().Get("X-UI-Action") != "1" || !strings.Contains(body, `"code":200`) {
		t.Errorf("成功应返回 Action JSON 200：hdr=%q %s", rec.Header().Get("X-UI-Action"), body)
	}
	if strings.Contains(body, `data-form-next`) {
		t.Errorf("去向已由发起页面提供，成功片段不应再携带导航链接：%s", body)
	}
	if stub.got == nil {
		t.Fatal("未调用 service.Create")
	}
	if stub.got.EntityType != "article" || stub.got.TemplateRole != "detail" {
		t.Errorf("实体类型/角色错误：%+v", stub.got)
	}
	if stub.got.ProjectID != "p1" || stub.got.Name != "文章详情页" {
		t.Errorf("工程/名称应去空白后传入：%+v", stub.got)
	}
	nodes := presetNodes(t, stub.got.DraftDocument)
	// 相关文章卡片也会绑定文章标题，必须单独验证详情主标题。
	if !slices.ContainsFunc(nodes, func(n presetNode) bool {
		return n.Type == "core.heading" && n.Props.Tag == "h1" && n.Bindings["text"].Field == "article.title"
	}) || !slices.ContainsFunc(nodes, func(n presetNode) bool { return n.Type == "core.articleContent" }) {
		t.Error("默认详情文档应包含绑定 article.title 的主标题和文章正文组件")
	}
}

func TestCreateArticleTemplateRejectsMissingName(t *testing.T) {
	stub := &ctArticleCreateStub{}
	rec, body := postArticleTemplateCreate(t, stub, url.Values{"project": {"p1"}, "name": {"  "}})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("空名称应回 400，实际 %d：%s", rec.Code, body)
	}
	if stub.got != nil {
		t.Error("空名称不应调用 service.Create")
	}
}

func TestCreateArticleTemplateServiceFailureRendersErrorZone(t *testing.T) {
	stub := &ctArticleCreateStub{err: contenttemplateenums.Err(contenttemplateenums.ErrInvalidParam)}
	rec, body := postArticleTemplateCreate(t, stub, url.Values{"project": {"p1"}, "name": {"文章详情页"}})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("业务拒绝应回 400，实际 %d：%s", rec.Code, body)
	}
	if strings.Contains(body, "</html>") {
		t.Error("失败不该重渲整页")
	}
	if stub.got == nil {
		t.Fatal("失败前应先调用 service.Create")
	}
}

func TestCreateTemplateSupportsAllCategories(t *testing.T) {
	cases := []struct {
		entityType string
		role       string
		wantRole   string
		matches    func(presetNode) bool
	}{
		{"header", "", "detail", func(n presetNode) bool { return n.Type == "core.container" && n.Props.Tag == "header" }},
		{"footer", "", "detail", func(n presetNode) bool { return n.Type == "core.container" && n.Props.Tag == "footer" }},
		{"announcement", "", "detail", func(n presetNode) bool {
			return (n.Type == "core.announcementbar" || n.Type == "core.text") && strings.TrimSpace(n.Props.Text) != ""
		}},
		{"popup", "", "detail", func(n presetNode) bool { return n.Type == "core.button" && n.Props.Text != "" && n.Props.Value != "" }},
		{"product", "archive", "archive", func(n presetNode) bool { return n.Type == "core.collectionLoop" && n.Props.Source == "content:product" }},
		{"article", "archive", "archive", func(n presetNode) bool { return n.Type == "core.collectionLoop" && n.Props.Source == "content:article" }},
		{"commerce", "cart", "cart", func(n presetNode) bool { return n.Type == "core.cartIcon" }},
		{"commerce", "checkout", "checkout", func(n presetNode) bool { return n.Type == "core.checkoutForm" }},
		{"system", "404", "404", func(n presetNode) bool { return n.Type == "core.heading" && strings.HasPrefix(n.Props.Text, "404") }},
		{"system", "search", "search", func(n presetNode) bool { return n.Type == "core.searchResults" }},
	}
	// 不同类型可能共享组件，但不应错误地领到同一份默认文档。
	seen := make(map[string]string)
	for _, tc := range cases {
		t.Run(tc.entityType+"/"+tc.role, func(t *testing.T) {
			stub := &ctArticleCreateStub{}
			r := web.New(nil)
			r.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "templates"), true))
			r.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
			pageview.InstallOnRouter(r)
			r.POST("/admin/content-templates/create", (&Handle{create: stub.Create}).CreateTemplate)

			form := url.Values{
				"project":      {"p1"},
				"name":         {"测试模板"},
				"entityType":   {tc.entityType},
				"templateRole": {tc.role},
			}
			req := httptest.NewRequest(http.MethodPost, "/admin/content-templates/create", strings.NewReader(form.Encode()))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
			}
			if stub.got == nil || stub.got.EntityType != tc.entityType || stub.got.TemplateRole != tc.wantRole {
				t.Fatalf("CreateReq mismatch: %+v", stub.got)
			}
			doc := string(stub.got.DraftDocument)
			if previous, ok := seen[doc]; ok {
				t.Fatalf("默认文档与 %s 重复", previous)
			}
			seen[doc] = t.Name()
			if !slices.ContainsFunc(presetNodes(t, stub.got.DraftDocument), tc.matches) {
				t.Fatalf("默认文档缺少 %s/%s 所需组件或属性", tc.entityType, tc.wantRole)
			}
		})
	}
}
