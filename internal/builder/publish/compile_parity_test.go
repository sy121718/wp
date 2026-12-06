package pipeline

import (
	"context"
	"testing"
)

func TestDocumentCompileSharedLayers(t *testing.T) {
	ctx := context.Background()
	lang := "zh-CN"
	projectID := "proj-1"

	if len(LocaleCompileOptions(lang)) != 2 {
		t.Fatal("LocaleCompileOptions 应返回语言 + 快照两项")
	}
	if len(ClientAssetOptions()) == 0 {
		t.Fatal("ClientAssetOptions 不应为空")
	}
	_ = AnalyticsCompileOptions(ctx, nil, projectID)

	set, err := ComponentSet()
	if err != nil || set == nil {
		t.Fatalf("ComponentSet(): set=%v err=%v", set, err)
	}
	siteOpts, err := SiteCompileOptions(SiteCompilePorts{}, SiteCompileParams{
		Ctx: ctx, ProjectID: projectID, Lang: lang,
		LogicalPath: "/products/x", CurrentPath: "/products/x",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(siteOpts) < 2 {
		t.Fatalf("site opts 过少: %d", len(siteOpts))
	}
}
