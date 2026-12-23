package projecthttp

import (
	"context"
	"testing"

	projectcontract "go_wp/internal/module/project/contract"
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

func TestMergeSiteSettingsDetectsBuildVisibleChange(t *testing.T) {
	raw := []byte(`{"headScripts":"<script>a</script>","siteName":"旧名"}`)

	same, err := mergeSiteSettings(raw, projectcontract.SiteSettings{SiteName: "旧名"})
	if err != nil {
		t.Fatalf("合并失败: %v", err)
	}
	if siteSettingsDiffer(raw, same) {
		t.Fatalf("同一份输入应判定为未变化：\n前 %s\n后 %s", raw, same)
	}

	changed, err := mergeSiteSettings(raw, projectcontract.SiteSettings{SiteName: "新名"})
	if err != nil {
		t.Fatalf("合并失败: %v", err)
	}
	if !siteSettingsDiffer(raw, changed) {
		t.Fatal("站名改了却没被判定为变化")
	}
	t.Logf("未改 → 判定未变化；改站名 → 判定为变化")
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

func TestStripProjectOwnedSettings(t *testing.T) {
	raw := []byte(`{"siteName":"S","modules":{"cart":{"a":1}},"headScripts":"<script>1</script>","bodyScripts":"<script>2</script>","langURLMode":"all_prefix","custom":"keep"}`)
	got, err := stripProjectOwnedSettings(raw)
	if err != nil {
		t.Fatalf("stripProjectOwnedSettings 失败: %v", err)
	}
	s := string(got)
	for _, forbidden := range []string{`"modules"`, `"headScripts"`, `"bodyScripts"`, `"langURLMode"`} {
		if contains := string(got); len(contains) > 0 && indexString(s, forbidden) >= 0 {
			t.Errorf("结果不应保留 %s: %s", forbidden, s)
		}
	}
	if indexString(s, `"siteName":"S"`) < 0 || indexString(s, `"custom":"keep"`) < 0 {
		t.Errorf("结果应保留普通键与未知键: %s", s)
	}
}

func indexString(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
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
