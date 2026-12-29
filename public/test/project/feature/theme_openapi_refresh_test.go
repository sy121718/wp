package feature

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	projectdto "go_wp/internal/module/project/dto"
	projecthttp "go_wp/internal/module/project/http"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/pkg/platform"
	"go_wp/pkg/web"
	"go_wp/public/test/support"
)

func TestThemeOpenAPIRefreshOnlyOnWrite(t *testing.T) {
	ctx := t.Context()
	r := web.New(nil)
	m := projecthttp.NewProjectModule(projecthttp.ProjectDeps{Platform: &platform.Platform{
		DB: support.NewMigratedPGTestDB(t), OpenAPI: r.Group("/api/v1").JSON(),
	}})
	m.Setup()
	project, err := m.Service.Create(ctx, &projectdto.CreateReq{Name: "主题预演"})
	if err != nil {
		t.Fatal(err)
	}
	themes, err := m.Service.ListThemes(ctx, project.ID)
	if err != nil || len(themes) == 0 {
		t.Fatalf("读取初始主题 %v", err)
	}
	original := themes[0]
	calls := 0
	m.Service.Link(projectservice.ProjectLinkDeps{OnThemeChanged: func(_ context.Context, pid, id string) error {
		if pid != project.ID || id != original.ID {
			t.Fatalf("刷新范围错误 %s %s", pid, id)
		}
		calls++
		return nil
	}})
	for _, suffix := range []string{"?dryRun=true", ""} {
		for path, fields := range map[string]string{
			"preset": `"preset":"minimal"`,
			"import": `"settings":{"colors":{"primary":"#008877"}}`,
			"update": `"name":"更新","settings":{"colors":{"primary":"#556677"}}`,
		} {
			calls = 0
			body := `{"id":"` + original.ID + `",` + fields + `}`
			req := httptest.NewRequest(http.MethodPost, "/api/v1/themes/"+path+suffix, strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("%s%s %d %s", path, suffix, rec.Code, rec.Body.String())
			}
			if suffix == "" {
				if calls != 1 {
					t.Fatalf("%s 写入后刷新 %d 次", path, calls)
				}
				continue
			}
			after, err := m.Service.GetTheme(ctx, original.ID)
			if err != nil || calls != 0 || after.Name != original.Name || string(after.Settings) != string(original.Settings) {
				t.Fatalf("%s 预演改变主题或触发刷新 %d 次 %v", path, calls, err)
			}
		}
	}
}
