package pipeline

import (
	"context"
	"testing"
)

func TestLocaleCompileOptions(t *testing.T) {
	opts := LocaleCompileOptions("en-US")
	if len(opts) != 2 {
		t.Fatalf("expected 2 options, got %d", len(opts))
	}
}

func TestHighlightPath(t *testing.T) {

	got := HighlightPath(context.Background(), nil, "", "en-US", "/about")
	if got != "/en/about" {
		t.Fatalf("expected /en/about, got %q", got)
	}
}

func TestCompileFoundationContract(t *testing.T) {

	if len(LocaleCompileOptions("zh-CN")) != 2 {
		t.Fatal("LocaleCompileOptions must return language + snapshot")
	}

	if len(ClientAssetOptions()) < 4 {
		t.Fatal("ClientAssetOptions must include enhance/track/ui/css")
	}

	if len(AnalyticsCompileOptions(context.Background(), nil, "")) != 0 {
		t.Fatal("AnalyticsCompileOptions should be empty without project")
	}

	opts, err := SiteCompileOptions(SiteCompilePorts{}, SiteCompileParams{
		Ctx: context.Background(), ProjectID: "p1", Lang: "zh-CN", LogicalPath: "/x", CurrentPath: "/x",
	})
	if err != nil || len(opts) < 2 {
		t.Fatalf("SiteCompileOptions must inject project + current path, got %d err=%v", len(opts), err)
	}
}
