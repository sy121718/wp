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

	projectdto "go_wp/internal/module/project/dto"
	apptemplates "go_wp/internal/templates"
)

// 真实管理页和浏览器核对选择状态与请求载荷。隔离 PG 用例另验安装和回读。
func TestSiteThemeDesignImportBrowser(t *testing.T) {
	if os.Getenv("GOWP_EDITOR_BROWSER") != "1" {
		t.Skip("按需启用 Chrome")
	}
	data := themeRenderData(t, &projectdto.ThemeManagePageResp{
		Projects: []projectdto.ProjectResp{{ID: "p1", Name: "样板工程"}}, SelectedProjectID: "p1",
		Sites: []projectdto.SiteResp{{ID: "s1", Code: "shop", Name: "商店"}},
	})
	data["canAccess"] = func(string, ...string) bool { return true }
	markup, err := render(t, newAdminTestSet(), "admin/project/theme", data)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(markup, `id="pack-design"`) {
		t.Fatal("缺少整站导入策略")
	}
	assets, err := apptemplates.EmbeddedStaticFS()
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("/static/", http.StripPrefix("/static/", http.FileServer(assets)))
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if _, err := w.Write([]byte(markup)); err != nil {
			t.Error(err)
		}
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	_, source, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("无法定位导入表单夹具")
	}
	out, err := exec.CommandContext(t.Context(), "node", filepath.Join(filepath.Dir(source), "site_theme_import_browser.test.cjs"), server.URL).CombinedOutput()
	if err != nil {
		t.Fatalf("导入表单交互失败 %v\n%s", err, out)
	}
	t.Log(string(out))
}
