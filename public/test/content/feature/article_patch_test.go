package feature

import (
	"context"
	"fmt"
	"github.com/google/uuid"
	contentdto "go_wp/internal/module/content/dto"
	contenthttp "go_wp/internal/module/content/inbound/http"
	"go_wp/pkg/platform"
	"go_wp/pkg/web"
	"go_wp/public/test/support"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestArticlePatchPreservesOtherFields(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	pid := uuid.NewString()
	support.SeedProjectRow(t, db, pid, "文章部分更新")
	ctx := context.Background()
	engine := web.New(nil)
	m, err := contenthttp.NewContentModule(contenthttp.ContentDeps{Platform: &platform.Platform{DB: db, Router: engine, API: engine.Group("/api"), AdminPages: engine.Group("/admin"), OpenAPI: engine.Group("/api/v1").JSON()}})
	if err != nil {
		t.Fatal(err)
	}
	m.Setup()
	svc := m.Service
	item, err := svc.Create(ctx, &contentdto.CreateReq{ProjectID: pid, EntityType: "article", Slug: "initial", Data: map[string]any{"title": "原题", "body": "正文", "seoTitle": "搜索标题", "excerpt": "摘要"}})
	if err != nil {
		t.Fatal(err)
	}
	patch := func(fields string) error {
		req := httptest.NewRequest("PATCH", "/api/v1/articles/"+item.ID, strings.NewReader(fmt.Sprintf(`{"projectId":%q,%s}`, pid, fields)))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)
		if rec.Code != 200 || !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") || rec.Header().Get("X-UI-Action") != "" {
			return fmt.Errorf("PATCH %d %.200s", rec.Code, rec.Body.String())
		}
		return nil
	}
	if err := patch(`"slug":"updated"`); err != nil {
		t.Fatal(err)
	}
	ch := make(chan error, 2)
	for key, value := range map[string]string{"title": "新题", "excerpt": "新摘要"} {
		go func() {
			ch <- patch(fmt.Sprintf(`"data":{%q:%q}`, key, value))
		}()
	}
	for range 2 {
		if err := <-ch; err != nil {
			t.Fatal(err)
		}
	}
	got, err := svc.Get(ctx, &contentdto.GetReq{ProjectID: pid, ID: item.ID})
	if err != nil || got.Slug != "updated" || got.Data["title"] != "新题" || got.Data["body"] != "正文" || got.Data["seoTitle"] != "搜索标题" || got.Data["excerpt"] != "新摘要" {
		t.Fatalf("部分更新丢字段 %+v %v", got, err)
	}
}
