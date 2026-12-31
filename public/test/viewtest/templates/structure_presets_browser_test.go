package templates

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	contenttemplateservice "go_wp/internal/module/contenttemplate/service"
	apptemplates "go_wp/internal/templates"
	jet "go_wp/pkg/view/engine"
	viewjet "go_wp/pkg/view/jet"
)

func TestStructurePresetFormBrowser(t *testing.T) {
	if os.Getenv("GOWP_EDITOR_BROWSER") != "1" {
		t.Skip("显式启用真实浏览器")
	}
	headers, footers, err := contenttemplateservice.StructurePresetGroups()
	if err != nil {
		t.Fatal(err)
	}
	data := siteStructureData()
	data["SelectedProject"] = "00000000-0000-4000-8000-000000000099"
	data["EntityType"] = "header"
	data["HeaderPresets"] = headers
	data["FooterPresets"] = footers
	data["canAccess"] = func(string, ...string) bool { return true }
	set := jet.NewSet(testTemplateLoader(), jet.WithTemplateNameExtensions([]string{"", ".html"}), viewjet.WithAdminSugar())
	injectGlobals(set)
	markup, err := render(t, set, "admin/contenttemplate/content_template_new", data)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(markup, "ct-header-preset") || !strings.Contains(markup, "</html>") {
		t.Fatal("真实模板未完整输出")
	}
	static, err := apptemplates.EmbeddedStaticFS()
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("/static/", http.StripPrefix("/static/", http.FileServer(static)))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if _, err := w.Write([]byte(markup)); err != nil {
			t.Errorf("浏览器样张响应失败: %v", err)
		}
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	_, source, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("无法确定浏览器夹具路径")
	}
	cmd := exec.CommandContext(t.Context(), "node", filepath.Join(filepath.Dir(source), "structure_presets_browser.test.cjs"), server.URL)
	evidence := os.Getenv("GOWP_PRESET_EVIDENCE")
	if evidence != "" {
		absolute, e := filepath.Abs(evidence)
		if e != nil {
			t.Fatal(e)
		}
		cmd.Env = append(os.Environ(), "GOWP_PRESET_EVIDENCE="+absolute)
	}
	result, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("真实表单浏览器失败: %v\n%s", err, result)
	}
	t.Log(string(result))
}
