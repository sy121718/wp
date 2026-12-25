package feature

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	contentdto "go_wp/internal/module/content/dto"
	contentservice "go_wp/internal/module/content/service"
	contenttemplatehttp "go_wp/internal/module/contenttemplate/inbound/http"
	contenttemplatemodel "go_wp/internal/module/contenttemplate/model"
	contenttemplateservice "go_wp/internal/module/contenttemplate/service"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
	"go_wp/public/test/support"
)

func TestArticleTemplatePreviewScope(t *testing.T) {
	ctx := context.Background()
	db := support.NewMigratedPGTestDB(t)
	projects := projectservice.NewService(db)
	contents := contentservice.NewService(db, nil, nil)
	contents.Link(contentservice.ContentLinkDeps{Projects: projects})
	newProject := func(name string) (string, string) {
		t.Helper()
		p, err := projects.Create(ctx, &projectdto.CreateReq{Name: name})
		if err != nil {
			t.Fatal(err)
		}
		a, err := contents.Create(ctx, &contentdto.CreateReq{ProjectID: p.ID, EntityType: "article", Slug: "example", Data: map[string]any{"title": name, "body": "正文"}})
		if err != nil {
			t.Fatal(err)
		}
		return p.ID, a.ID
	}
	pid, articleID := newProject("工程甲")
	other, _ := newProject("工程乙")
	const templateID = "66666666-6666-6666-6666-666666666666"
	if err := contenttemplatemodel.NewModel(db).Create(ctx, &contenttemplatemodel.TemplateEntity{ID: templateID, ProjectID: pid, Name: "文章详情", EntityType: "article", TemplateRole: "detail", DraftDocument: []byte("{}"), DraftVersion: 1}); err != nil {
		t.Fatal(err)
	}
	h := contenttemplatehttp.NewHandle(contenttemplateservice.NewService(db, projects, nil), contenttemplatehttp.ContentTemplatePagePorts{
		Projects: projects,
		SampleArticleID: func(ctx context.Context, projectID string) (string, error) {
			list, err := contents.List(ctx, &contentdto.ListReq{ProjectID: projectID, EntityType: "article", Limit: 1})
			if err != nil || len(list) == 0 {
				return "", err
			}
			return list[0].ID, nil
		},
	})
	engine := web.New(nil)
	pageview.InstallOnRouter(engine)
	engine.GET("/edit", h.ContentTemplateEditPage)
	for _, query := range []string{"&project=" + pid, "&projectId=" + pid + "&entityType=product", ""} {
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/edit?id="+templateID+query, nil))
		dest, err := url.Parse(rec.Header().Get("Location"))
		if err != nil || dest.Query().Get("projectId") != pid || dest.Query().Get("entityType") != "article" || dest.Query().Get("entityId") != articleID {
			t.Fatalf("样例跨工程或缺失 %d %v %v", rec.Code, dest, err)
		}
	}
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/edit?id="+templateID+"&project="+other, nil))
	if rec.Header().Get("Location") != "" || rec.Code < 400 {
		t.Fatalf("不能在其他工程打开模板 %d %v", rec.Code, rec.Header())
	}
}
