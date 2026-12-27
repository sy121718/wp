package templates

import (
	"io/fs"
	"os"
	"path"
	"strings"
	"testing"
	"testing/fstest"

	viewjet "go_wp/pkg/view/jet"
	uipkg "go_wp/pkg/view/ui"
)

// TestUIMountCoversPublicPartials 保证公共 UI 模板能按原逻辑键从 pkg 层打开。
func TestUIMountCoversPublicPartials(t *testing.T) {
	composite, err := newUICompositeFS(fstest.MapFS{})
	if err != nil {
		t.Fatalf("构建复合 FS 失败：%v", err)
	}
	for _, key := range []string{
		"admin/partials/sidebar.html",
		"admin/partials/nav-nodes.html",
		"admin/partials/badge_shell.html",
		"admin/partials/task_status_badge.html",
		"admin/partials/ai_job_badge.html",
		"admin/partials/severity_badge.html",
		"admin/partials/pagination.html",
		"admin/partials/empty_state.html",
		"admin/partials/form_shell.html",
		"admin/partials/form_field.html",
		"admin/partials/drawer_shell.html",
		"admin/partials/csrf_field.html",
		"admin/partials/created_link.html",
		"admin/partials/write_success.html",
		"partials/ui_scripts.html",
	} {
		if _, err := composite.Open(key); err != nil {
			t.Errorf("公共 UI 逻辑键 %s 打不开：%v", key, err)
		}
	}

	// 逻辑键必须与磁盘属主同形：pkg 层就是这些文件的唯一实体。
	for _, key := range []string{"admin/partials/sidebar.html", "partials/ui_scripts.html"} {
		if _, err := uipkg.TemplatesFS().Open(key); err != nil {
			t.Errorf("pkg/view/ui 直接读不到 %s：%v", key, err)
		}
	}
}

// TestUIMountRejectsDuplicateLogicalKeys 守住「每个逻辑键只有一个实体属主」。
func TestUIMountRejectsDuplicateLogicalKeys(t *testing.T) {
	dup := fstest.MapFS{
		"admin/partials/badge_shell.html": &fstest.MapFile{Data: []byte("<span></span>")},
	}
	_, err := newUICompositeFS(dup)
	if err == nil {
		t.Fatal("应用侧与 pkg 侧同名模板必须显式报错，不能静默选一份")
	}
}

func TestComponentSetOnlyMountsPublicControls(t *testing.T) {
	loader, err := viewjet.NewComponentLoader(fstest.MapFS{})
	if err != nil {
		t.Fatal(err)
	}
	// 直接核对可见键，避免把后台模板的解析错误误当作未挂载。
	err = fs.WalkDir(uipkg.TemplatesFS(), ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		want := path.Dir(name) == "ui" && path.Ext(name) == ".html"
		if got := loader.Exists(name); got != want {
			t.Errorf("组件集中的 %s 可见=%t，期望 %t", name, got, want)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestSelectMountRejectsDuplicateOwners(t *testing.T) {
	dup := fstest.MapFS{uipkg.SelectTemplate: {Data: []byte("同名应用模板")}}
	if _, err := newComponentSet(dup); err == nil || !strings.Contains(err.Error(), uipkg.SelectTemplate) {
		t.Fatalf("组件集未拒绝同名控件：%v", err)
	}
	dir := t.TempDir()
	if err := os.CopyFS(dir, dup); err != nil {
		t.Fatal(err)
	}
	// 检查后台的实际装配入口，而不只检查底层复合 FS：不能吞掉冲突改读磁盘。
	defer func() {
		if err, ok := recover().(error); !ok || !strings.Contains(err.Error(), uipkg.SelectTemplate) {
			t.Fatalf("后台渲染器未显式拒绝重名控件：%v", err)
		}
	}()
	NewJetHTMLRender(dir, true)
}

// TestUIMountDoesNotShadowPrivateAppTemplates 保证业务模板仍由应用侧提供。
func TestUIMountDoesNotShadowPrivateAppTemplates(t *testing.T) {
	app := fstest.MapFS{
		"admin/product/products.html": &fstest.MapFile{Data: []byte("{{extends \"../layout.html\"}}")},
	}
	composite, err := newUICompositeFS(app)
	if err != nil {
		t.Fatalf("构建复合 FS 失败：%v", err)
	}
	body, err := fs.ReadFile(composite, "admin/product/products.html")
	if err != nil {
		t.Fatalf("读不到业务模板：%v", err)
	}
	if string(body) != `{{extends "../layout.html"}}` {
		t.Fatalf("业务模板内容被改写：%q", body)
	}
}
