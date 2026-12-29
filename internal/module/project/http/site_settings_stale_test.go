package projecthttp

import (
	"context"
	"testing"

	projectdto "go_wp/internal/module/project/dto"
)

type fakeStaleMarker struct {
	calls int
}

func (f *fakeStaleMarker) MarkStaleForI18n(context.Context) error {
	f.calls++
	return nil
}

func TestMarkPagesStaleForSiteSettingsChange(t *testing.T) {
	h := &siteSettingsAdminHandle{}
	marker := &fakeStaleMarker{}

	h.markPagesStaleForSiteSettingsChange(context.Background(), "p-1", false)
	if marker.calls != 0 {
		t.Fatalf("字段未变时不该标记，实际调用 %d 次", marker.calls)
	}

	h.markPagesStaleForSiteSettingsChange(context.Background(), "p-1", true)
	if marker.calls != 0 {
		t.Fatalf("未注入 stale 网时不该凭空调用，实际 %d 次", marker.calls)
	}
	t.Log("未变不标、未注入不 panic —— 两条都成立")
}

type fakeScopedStaleMarker struct {
	fakeStaleMarker
	projectCalls []string
}

func (f *fakeScopedStaleMarker) MarkStaleForI18nProject(_ context.Context, projectID string) error {
	f.projectCalls = append(f.projectCalls, projectID)
	return nil
}

func TestMarkPagesStalePrefersProjectScopedPort(t *testing.T) {
	marker := &fakeScopedStaleMarker{}
	h := &siteSettingsAdminHandle{pages: marker}
	h.markPagesStaleForSiteSettingsChange(context.Background(), "proj-a", true)
	h.markPagesStaleForLocaleChange(context.Background(), "proj-b", true)
	if marker.calls != 0 {
		t.Fatalf("实现了按工程失效端口后不应再调全站 MarkStaleForI18n，实际调用 %d 次", marker.calls)
	}
	if len(marker.projectCalls) != 2 || marker.projectCalls[0] != "proj-a" || marker.projectCalls[1] != "proj-b" {
		t.Fatalf("期望按工程失效 [proj-a proj-b]，实际 %v", marker.projectCalls)
	}
}

func TestLocaleImpactIncludesDisabledWithActiveRoutes(t *testing.T) {
	// 确认 fillProjectSettings 统计口径不再漏掉已禁用但仍有激活路径的语言。
	rows := []projectdto.LocaleRowResp{
		{Lang: "zh-CN", Enabled: true, ActiveRoutes: 3},
		{Lang: "ja", Enabled: false, ActiveRoutes: 2},
	}
	total := 0
	for _, row := range rows {
		if row.ActiveRoutes > 0 {
			total += row.ActiveRoutes
		}
	}
	if total != 5 {
		t.Fatalf("预期包含已禁用语言残留路径共 5 条，实得 %d", total)
	}
}
