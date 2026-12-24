package feature

import (
	"context"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/publish"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	pagedto "go_wp/internal/module/page/dto"

	"go_wp/pkg/web"
)

func artifactRootOf(t *testing.T) string {
	t.Helper()
	root := os.Getenv("GO_WP_ARTIFACT_ROOT")
	if root == "" {
		t.Fatal("测试产物根未注入")
	}
	return root
}
func TestStaticFaceServesActiveArtifact(t *testing.T) {
	db, svc, projectID := newPageService(t)
	siteID := defaultSiteIDForProject(t, db, projectID)
	ctx := context.Background()

	page, err := svc.Create(ctx, &pagedto.CreateReq{
		ProjectID: projectID, SiteID: siteID, Kind: "home", ContentTargetType: "none",
		DraftPath: "/smoke", DraftDocument: json.RawMessage(docV2),
	})
	if err != nil {
		t.Fatalf("创建 Page 失败: %v", err)
	}
	if _, err = svc.Build(ctx, &pagedto.BuildReq{ID: page.ID}); err != nil {
		t.Fatalf("构建失败: %v", err)
	}
	if _, err = svc.Publish(ctx, &pagedto.PublishReq{ID: page.ID}); err != nil {
		t.Fatalf("发布失败: %v", err)
	}

	activeDir := activeSpace(t, siteID)
	entry := filepath.Join(activeDir, "smoke", "index.html")
	data, err := os.ReadFile(entry)
	if err != nil {
		t.Fatalf("激活入口不存在: %v", err)
	}
	if !strings.Contains(string(data), "<!DOCTYPE html>") || !strings.Contains(string(data), "你好") {
		t.Fatalf("直出内容错误:\n%s", data)
	}

	router := web.New(nil)
	router.StaticFS("/site", http.Dir(activeDir))

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/site/smoke/", nil))
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), "你好") {
		t.Fatalf("静态访问面响应错误: code=%d body=%s", recorder.Code, recorder.Body.String())
	}
}

func activeSpace(t *testing.T, siteID string) string {
	t.Helper()
	path, err := publish.SpaceRoot(publish.ActiveRoot(), siteID)
	if err != nil {
		t.Fatal(err)
	}
	return path
}
