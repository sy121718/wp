package projecthttp

import (
	json "go_wp/pkg/jsonx"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	projectcontract "go_wp/internal/module/project/contract"
)

func postSiteScriptsSave(t *testing.T, projects projectcontract.ProjectService, form url.Values) *httptest.ResponseRecorder {
	t.Helper()
	router := newProjectUITestEngine(t)
	h := NewSiteSettingsAdminHandle(projects, nil, nil)
	router.Group("").Fragment().POST("/admin/settings/scripts/save", h.SaveSiteScripts)

	req := httptest.NewRequest(http.MethodPost, "/admin/settings/scripts/save", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func TestSaveSiteScriptsWritesAndPreservesOtherSettings(t *testing.T) {
	projects := &fakeShippingProjects{settings: json.RawMessage(`{"siteName":"旧站名","unknownKey":"keep","headScripts":"<script>old</script>"}`)}
	rec := postSiteScriptsSave(t, projects, url.Values{
		"projectId":   {"p1"},
		"headScripts": {siteSettingsScriptsSample},
		"bodyScripts": {"<script>body()</script>"},
	})
	assertJumpOK(t, rec)
	obj := settingsOf(t, projects)
	var head, body, name, unknown string
	if err := json.Unmarshal(obj["headScripts"], &head); err != nil || head != siteSettingsScriptsSample {
		t.Errorf("headScripts 未按提交值落库: %s (%v)", obj["headScripts"], err)
	}
	if err := json.Unmarshal(obj["bodyScripts"], &body); err != nil || body != "<script>body()</script>" {
		t.Errorf("bodyScripts 未按提交值落库: %s (%v)", obj["bodyScripts"], err)
	}
	if err := json.Unmarshal(obj["siteName"], &name); err != nil || name != "旧站名" {
		t.Errorf("其它设置被改动: %s", obj["siteName"])
	}
	if err := json.Unmarshal(obj["unknownKey"], &unknown); err != nil || unknown != "keep" {
		t.Errorf("未知键被删掉: %s", obj["unknownKey"])
	}
}

func TestSaveSiteScriptsRejectsStructuralTag(t *testing.T) {
	projects := &fakeShippingProjects{settings: json.RawMessage(`{}`)}
	rec := postSiteScriptsSave(t, projects, url.Values{
		"projectId":   {"p1"},
		"headScripts": {"<html><script>alert(1)</script>"},
	})
	assertJumpErr(t, rec, "结构性标签")
	if projects.updates != 0 {
		t.Fatalf("非法脚本不应落库，实际写入 %d 次", projects.updates)
	}
}

func TestSaveSiteScriptsEmptyClearsKeys(t *testing.T) {
	projects := &fakeShippingProjects{settings: json.RawMessage(`{"headScripts":"<script>h</script>","bodyScripts":"<script>b</script>","siteName":"保留"}`)}
	rec := postSiteScriptsSave(t, projects, url.Values{"projectId": {"p1"}})
	assertJumpOK(t, rec)
	obj := settingsOf(t, projects)
	if _, ok := obj["headScripts"]; ok {
		t.Errorf("清空 Head 脚本应删除 headScripts 键")
	}
	if _, ok := obj["bodyScripts"]; ok {
		t.Errorf("清空 Body 脚本应删除 bodyScripts 键")
	}
	if _, ok := obj["siteName"]; !ok {
		t.Errorf("其它设置被误删")
	}
}
