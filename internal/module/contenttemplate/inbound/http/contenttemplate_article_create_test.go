package contenttemplatehttp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
	contenttemplateenums "go_wp/internal/module/contenttemplate/enums"
	"go_wp/internal/templates"
	json "go_wp/pkg/jsonx"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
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
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.HTMLRender = templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "..", "templates"), true)
	r.Use(pageview.FailureMiddleware(pageview.RenderFailure))
	r.Use(pageview.UseSuccess(pageview.NewSuccessWriter()))
	r.Use(func(c *gin.Context) { text.AttachScope(c); c.Next() })
	r.POST("/admin/content-templates/create-article", pageview.HTMLFragment, NewHandle(svc).CreateArticleTemplate)
	req := httptest.NewRequest(http.MethodPost, "/admin/content-templates/create-article", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec, rec.Body.String()
}

// TestCreateArticleTemplateUsesDefaultArticleDocument 钉住页面写端点的业务形状：
// 只收工程与名称，实体类型固定 article、角色固定 detail，默认文档必须可解析且含文章绑定。
func TestCreateArticleTemplateUsesDefaultArticleDocument(t *testing.T) {
	stub := &ctArticleCreateStub{}
	rec, body := postArticleTemplateCreate(t, stub, url.Values{"project": {"p1"}, "name": {" 文章详情页 "}})
	if rec.Code != http.StatusOK {
		t.Fatalf("创建失败：status=%d body=%s", rec.Code, body)
	}
	if !strings.Contains(body, `role="status"`) {
		t.Errorf("成功应走统一成功出口：%s", body)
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
	if !json.Valid(stub.got.DraftDocument) {
		t.Fatalf("默认文档不是合法 JSON：%s", stub.got.DraftDocument)
	}
	if !strings.Contains(string(stub.got.DraftDocument), `"core.articleHeader"`) ||
		!strings.Contains(string(stub.got.DraftDocument), `"core.articleContent"`) ||
		!strings.Contains(string(stub.got.DraftDocument), `"dataMode":"current"`) {
		t.Errorf("默认文档应包含当前文章头与正文组件：%s", stub.got.DraftDocument)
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
