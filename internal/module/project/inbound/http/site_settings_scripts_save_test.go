package projecthttp_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	projectcontract "go_wp/internal/module/project/contract"
	projectdto "go_wp/internal/module/project/dto"
	projectenums "go_wp/internal/module/project/enums"
	projecthttp "go_wp/internal/module/project/inbound/http"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/internal/templates"
	"go_wp/pkg/i18n"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
	"go_wp/public/test/support"
)

func postSiteScriptsSave(t *testing.T, projects projectcontract.ProjectService, form url.Values) *httptest.ResponseRecorder {
	t.Helper()
	router := web.New(nil)
	router.SetRenderer(templates.NewJetHTMLRender("../../../../templates", true))
	view.InstallOnRouter(router)
	router.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	h := projecthttp.NewSiteSettingsAdminHandle(projects, nil, nil)
	router.Group("").SuccessFragment().POST("/admin/settings/scripts/save", h.SaveSiteScripts).OnSuccess(projectenums.MsgSiteSettingsSaved, "站点设置已保存")

	req := httptest.NewRequest(http.MethodPost, "/admin/settings/scripts/save", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func TestSaveSiteScriptsWritesAndPreservesOtherSettings(t *testing.T) {
	projects, id := scriptProject(t, `{"siteName":"旧站名","unknownKey":"keep","headScripts":"<script>old</script>"}`)
	rec := postSiteScriptsSave(t, projects, url.Values{
		"projectId":   {id},
		"headScripts": {siteSettingsScriptsSample},
		"bodyScripts": {"<script>body()</script>"},
	})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `role="status"`) {
		t.Fatalf("保存失败 %d %s", rec.Code, rec.Body.String())
	}
	obj := scriptSettings(t, projects, id)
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
	i18n.InjectForTest(map[string]map[string]string{projectenums.SiteSettingsHeadScriptsInvalid: {"zh-CN": "结构性标签"}}, nil)
	t.Cleanup(func() { i18n.InjectForTest(nil, nil) })
	projects, id := scriptProject(t, `{}`)
	rec := postSiteScriptsSave(t, projects, url.Values{
		"projectId":   {id},
		"headScripts": {"<html><script>alert(1)</script>"},
	})
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "data-ui-error") || !strings.Contains(rec.Body.String(), "结构性标签") {
		t.Fatalf("错误响应 %d %s", rec.Code, rec.Body.String())
	}
	if obj := scriptSettings(t, projects, id); len(obj) != 0 {
		t.Fatalf("非法脚本不应落库 %v", obj)
	}
}

func TestSaveSiteScriptsEmptyClearsKeys(t *testing.T) {
	projects, id := scriptProject(t, `{"headScripts":"<script>h</script>","bodyScripts":"<script>b</script>","siteName":"保留"}`)
	rec := postSiteScriptsSave(t, projects, url.Values{"projectId": {id}})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `role="status"`) {
		t.Fatalf("保存失败 %d %s", rec.Code, rec.Body.String())
	}
	obj := scriptSettings(t, projects, id)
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

func scriptProject(t *testing.T, raw string) (*projectservice.Service, string) {
	t.Helper()
	s := projectservice.NewService(support.NewMigratedPGTestDB(t))
	var settings map[string]string
	if err := json.Unmarshal([]byte(raw), &settings); err != nil {
		t.Fatal(err)
	}
	head, body := settings["headScripts"], settings["bodyScripts"]
	delete(settings, "headScripts")
	delete(settings, "bodyScripts")
	data, err := json.Marshal(settings)
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.Create(context.Background(), &projectdto.CreateReq{Name: "测试工程", Settings: data})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.UpdateScripts(context.Background(), &projectdto.SiteScriptsForm{ProjectID: p.ID, HeadScripts: head, BodyScripts: body}); err != nil {
		t.Fatal(err)
	}
	return s, p.ID
}
func scriptSettings(t *testing.T, s *projectservice.Service, id string) map[string]json.RawMessage {
	t.Helper()
	p, err := s.Detail(context.Background(), &projectdto.DetailReq{ID: id})
	if err != nil {
		t.Fatal(err)
	}
	var settings map[string]json.RawMessage
	if err := json.Unmarshal(p.Settings, &settings); err != nil {
		t.Fatal(err)
	}
	return settings
}

const siteSettingsScriptsSample = "<script>test()</script>"
