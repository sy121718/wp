package projectservice

import (
	"strings"
	"testing"

	projectcontract "go_wp/internal/module/project/contract"
	json "go_wp/pkg/jsonx"
)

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
func TestStripProjectOwnedSettings(t *testing.T) {
	raw := []byte(`{"siteName":"S","modules":{"cart":{"a":1}},"headScripts":"<script>1</script>","bodyScripts":"<script>2</script>","langURLMode":"all_prefix","custom":"keep"}`)
	got, err := stripProjectOwnedSettings(raw)
	if err != nil {
		t.Fatalf("stripProjectOwnedSettings 失败: %v", err)
	}
	s := string(got)
	for _, forbidden := range []string{`"modules"`, `"headScripts"`, `"bodyScripts"`, `"langURLMode"`} {
		if strings.Contains(s, forbidden) {
			t.Errorf("结果不应保留 %s: %s", forbidden, s)
		}
	}
	if !strings.Contains(s, `"siteName":"S"`) || !strings.Contains(s, `"custom":"keep"`) {
		t.Errorf("结果应保留普通键与未知键: %s", s)
	}
}
func TestMergeSiteSettingsLeavesSiteScriptsUntouched(t *testing.T) {
	raw := json.RawMessage(`{"headScripts":"<script>h</script>","bodyScripts":"<script>b</script>","siteName":"旧站名"}`)
	got, err := mergeSiteSettings(raw, projectcontract.SiteSettings{SiteName: "新站名"})
	if err != nil {
		t.Fatalf("mergeSiteSettings: %v", err)
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(got, &obj); err != nil {
		t.Fatalf("合并结果不是 JSON 对象: %v", err)
	}
	var head, body string
	if err := json.Unmarshal(obj["headScripts"], &head); err != nil || head != "<script>h</script>" {
		t.Errorf("主设置保存不应改动 headScripts: %s (%v)", obj["headScripts"], err)
	}
	if err := json.Unmarshal(obj["bodyScripts"], &body); err != nil || body != "<script>b</script>" {
		t.Errorf("主设置保存不应改动 bodyScripts: %s (%v)", obj["bodyScripts"], err)
	}
}
