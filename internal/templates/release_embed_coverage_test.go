package templates

import (
	"errors"
	"io/fs"
	"net/http"
	"os"
	"strings"
	"testing"
	"testing/fstest"

	jetpkg "go_wp/pkg/view/jet"
	"go_wp/pkg/view/jet/jettest"
	uipkg "go_wp/pkg/view/ui"
)

// releaseTemplateRoots 是 release loader 必须覆盖的模板逻辑根。
// 应用侧磁盘目录与 pkg/view/ui 的公共 UI 目录共同组成发布模板集。
var releaseTemplateRoots = []string{"admin", "workbench", "site"}

// releaseTemplateLayer 是一层模板源：应用磁盘目录或 pkg/view/ui 的 embed。
type releaseTemplateLayer struct {
	name string
	fsys fs.FS
}

// TestReleaseLoaderCoversAllPageTemplates 守住 P0 缺陷：
// 生产 embed 必须能按逻辑键打开后台、工作台、访客响应与公共部件。
func TestReleaseLoaderCoversAllPageTemplates(t *testing.T) {
	loader, err := newPageLoader(appTemplatesFS)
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
	loader, err := newPageLoader(appTemplatesFS)
	if err != nil {
		t.Fatal(err)
	}
	shell := jettest.New(jetpkg.NewJetSetFromLoader(loader))
	// 邮件和导航的 Jet 片段走独立加载器，扩展名补全和相对路径都不同。
	htmlSet, err := fragmentTemplateSet()
	if err != nil {
		t.Fatal(err)
	}
	textSet, err := textFragmentSet()
	if err != nil {
		t.Fatal(err)
	}
	fragments, textFragments := jettest.New(htmlSet), jettest.New(textSet)
	standalone, err := fs.Glob(fragmentsFS, "fragments/*")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range standalone {
		checker, other := fragments, textSet
		if strings.HasSuffix(file, ".txt") {
			checker, other = textFragments, htmlSet
		}
		name := strings.TrimPrefix(file, "fragments/")
		if err := checker.Check(name, jettest.Context{}); err != nil {
			t.Errorf("%s：%v", file, err)
		}
		if _, err := other.GetTemplate(name); err == nil {
			t.Errorf("%s 被错误的渲染器加载", file)
		}
	}
	files := embeddedTemplateKeys(t)
	for _, name := range files {
		if err := shell.Check(name, jettest.Context{}); err != nil {
			t.Errorf("%s：%v", name, err)
		}
	}
	t.Logf("页面模板 %d 个，独立片段 %d 个", len(files), len(standalone))
}

func embeddedTemplateKeys(t *testing.T) []string {
	t.Helper()
	composite, err := newUICompositeFS(appTemplatesFS)
	if err != nil {
		t.Fatal(err)
	}
	files := composite.files
	var keys []string
	for _, name := range files {
		if strings.HasSuffix(name, ".html") {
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
				if d.IsDir() || (!strings.HasSuffix(p, ".html") && !strings.HasSuffix(p, ".txt")) {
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

func TestAdminTemplateNamesMatchDiskLayout(t *testing.T) {
	loader, err := newPageLoader(appTemplatesFS)
	if err != nil {
		t.Fatalf("构建 embed loader 失败: %v", err)
	}
	for _, name := range []string{"admin/login.html", "admin/layout.html", "admin/dashboard.html", "site/mail_preference.html", "site/visitor_message.txt", "workbench/settings_panel.html"} {
		if !loader.Exists(name) {
			t.Errorf("模板 %s 在 embed loader 里不存在（名字与磁盘路径不一致）", name)
		}
	}
	if loader.Exists("login.html") {
		t.Error("embed loader 的根被抬到了 admin/ 之下：模板名与磁盘路径对不上")
	}
}

func TestEmbeddedStaticFSServesAssets(t *testing.T) {
	fsys, err := EmbeddedStaticFS()
	if err != nil {
		t.Fatalf("构建 embed 静态文件系统失败: %v", err)
	}
	file, err := fsys.Open("/css/ui.css")
	if err != nil {
		t.Fatalf("embed 中读不到 /css/ui.css: %v", err)
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil {
		t.Fatalf("stat 失败: %v", err)
	}
	if info.Size() == 0 {
		t.Error("css/ui.css 大小为 0")
	}

	underscore, err := fsys.Open("/js/ui/_util.js")
	if err != nil {
		t.Errorf("js/ui/_util.js 未打进 embed（embed 指令需要 all: 前缀）: %v", err)
	} else {
		_ = underscore.Close()
	}
}

func TestEmbeddedStaticFSRejectsDirListing(t *testing.T) {
	fsys, err := EmbeddedStaticFS()
	if err != nil {
		t.Fatalf("构建 embed 静态文件系统失败: %v", err)
	}
	// 发布索引可以只暴露文件；同时用确实有目录的文件系统验证包装器。
	withDir := noDirListFS{inner: http.FS(fstest.MapFS{"css/test.css": {Data: []byte("body{}")}})}
	for _, tc := range []struct {
		name         string
		files        http.FileSystem
		allowMissing bool
	}{{"发布资源", fsys, true}, {"有目录的包装器", withDir, false}} {
		t.Run(tc.name, func(t *testing.T) {
			dir, err := tc.files.Open("/css")
			if tc.allowMissing && errors.Is(err, fs.ErrNotExist) {
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			defer dir.Close()
			if entries, err := dir.Readdir(0); err == nil || len(entries) != 0 {
				t.Fatalf("目录列表不可用时不应返回条目，得到 %v，err=%v", entries, err)
			}
		})
	}
}
