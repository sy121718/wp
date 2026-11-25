package templates

import (
	jetpkg "go_wp/pkg/view/jet"
	"go_wp/pkg/view/jet/jettest"
	uipkg "go_wp/pkg/view/ui"
	"io/fs"
	"os"
	"strings"
	"testing"
)

// releaseTemplateRoots 是 release loader 必须覆盖的模板逻辑根。
// 应用侧磁盘目录与 pkg/view/ui 的公共 UI 目录共同组成发布模板集。
var releaseTemplateRoots = []string{"admin", "workbench", "fragments"}

// releaseTemplateLayer 是一层模板源：应用磁盘目录或 pkg/view/ui 的 embed。
type releaseTemplateLayer struct {
	name string
	fsys fs.FS
}

// TestReleaseLoaderCoversAllPageTemplates 守住 P0 缺陷：
// 生产 embed 必须能按逻辑键打开后台完整布局、根 partials、workbench 与 HTML fragments。
func TestReleaseLoaderCoversAllPageTemplates(t *testing.T) {
	loader, err := newAdminTemplateLoader()
	if err != nil {
		t.Fatalf("构建 release loader 失败：%v", err)
	}

	for _, rel := range pageTemplateFiles(t) {
		if !loader.Exists(rel) {
			t.Errorf("release loader 缺少模板 %s（生产环境将回退或渲染失败）", rel)
		}
	}
}

// TestReleaseLoaderResolvesTemplateReferences 通过 Jet 解析所有第一方模板及字面量 include。
func TestReleaseLoaderResolvesTemplateReferences(t *testing.T) {
	loader, err := newAdminTemplateLoader()
	if err != nil {
		t.Fatal(err)
	}
	shell := jettest.New(jetpkg.NewJetSetFromLoader(loader, false, []string{"", ".html"}))
	// 邮件和导航的 Jet 片段走独立加载器，扩展名补全和相对路径都不同。
	set, err := fragmentTemplateSet()
	if err != nil {
		t.Fatal(err)
	}
	fragments := jettest.New(set)
	standalone, err := fs.Glob(fragmentsFS, "fragments/*.jet")
	if err != nil {
		t.Fatal(err)
	}
	standaloneKeys := map[string]bool{}
	for _, file := range standalone {
		standaloneKeys[file] = true
		name := strings.TrimPrefix(file, "fragments/")
		if err := fragments.Check(name, jettest.Context{}); err != nil {
			t.Errorf("%s：%v", file, err)
		}
	}
	files := embeddedTemplateKeys(t)
	for _, name := range files {
		if !standaloneKeys[name] {
			if err := shell.Check(name, jettest.Context{}); err != nil {
				t.Errorf("%s：%v", name, err)
			}
		}
	}
	t.Logf("第一方模板解析 %d 个：复合 Set %d，独立片段 Set %d", len(files), len(files)-len(standalone), len(standalone))
}

func embeddedTemplateKeys(t *testing.T) []string {
	t.Helper()
	composite, err := newUICompositeFS(appTemplatesFS)
	if err != nil {
		t.Fatal(err)
	}
	files, err := composite.listAll()
	if err != nil {
		t.Fatal(err)
	}
	var keys []string
	for _, name := range files {
		if strings.HasSuffix(name, ".html") || strings.HasSuffix(name, ".jet") {
			keys = append(keys, name)
		}
	}
	return keys
}

// templateLayers 返回应用磁盘模板与 pkg/view/ui 公共模板两层源。
func templateLayers(t *testing.T) []releaseTemplateLayer {
	t.Helper()
	return []releaseTemplateLayer{
		{name: "app", fsys: os.DirFS(".")},
		{name: "pkg/view/ui", fsys: uipkg.TemplatesFS()},
	}
}

// pageTemplateFiles 列出全部发布模板逻辑键（两层源、逻辑键同形）。
func pageTemplateFiles(t *testing.T) []string {
	t.Helper()
	roots := append(append([]string{}, releaseTemplateRoots...), "admin/partials", "partials")
	seen := map[string]bool{}
	var files []string
	for _, layer := range templateLayers(t) {
		for _, root := range roots {
			err := fs.WalkDir(layer.fsys, root, func(p string, d fs.DirEntry, walkErr error) error {
				if walkErr != nil {
					if os.IsNotExist(walkErr) || walkErr == fs.ErrNotExist {
						return nil
					}
					return walkErr
				}
				if d.IsDir() || (!strings.HasSuffix(p, ".html") && !strings.HasSuffix(p, ".jet")) {
					return nil
				}
				if seen[p] {
					return nil
				}
				seen[p] = true
				files = append(files, p)
				return nil
			})
			if err != nil {
				t.Fatalf("遍历模板根 %s（%s）失败：%v", root, layer.name, err)
			}
		}
	}
	if len(files) == 0 {
		t.Fatal("没有找到任何模板文件，扫描根可能写错了")
	}
	return files
}

// readTemplateSource 按逻辑键从任一层源读模板正文。
func layeredTemplateSource(t *testing.T, name string) string {
	t.Helper()
	for _, layer := range templateLayers(t) {
		if b, err := fs.ReadFile(layer.fsys, name); err == nil {
			return string(b)
		}
	}
	t.Fatalf("两层源都读不到模板 %s", name)
	return ""
}
