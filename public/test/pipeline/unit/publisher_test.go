package unit

import (
	"context"
	"errors"
	publish "go_wp/pkg/publish"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"go_wp/internal/builder/publish"
)

const (
	docV1 = `{"settings":{"layout":{"mode":"full"}},"root":[]}`

	docV2 = `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"h1","type":"core.heading","props":{"text":"你好"}}]}`
)

func newPublisherEnv(t *testing.T, opts ...publish.Option) (*publish.Publisher, *publish.LocalStore, *publish.LocalPublicationStore, string) {
	t.Helper()
	// 发布编译会把运行时脚本写入共享资产池（默认在工作目录下的 public/runtime），
	// 测试隔离到临时根目录，避免在源码树里留下未跟踪产物。
	t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())
	root := t.TempDir()
	store := &publish.LocalStore{Root: root}
	pub := &publish.LocalPublicationStore{ActiveRoot: filepath.Join(root, "public/active")}
	// 不注入编译函数就构建会显式失败；测试统一用应用默认编译。
	p := pipeline.NewPublisher(store, pub, append([]publish.Option{publish.WithCompile(pipeline.DefaultCompile)}, opts...)...)
	return p, store, pub, root
}

func activeHTML(t *testing.T, pub *publish.LocalPublicationStore, path string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(pub.ActiveRoot, strings.TrimPrefix(path, "/"), "index.html"))
	if err != nil {
		t.Fatalf("读取激活产物失败: %v", err)
	}
	return string(data)
}

// runtimeScriptOf 从发布文档的外链 defer script 读取共享资产池里的运行时脚本正文。
func runtimeScriptOf(t *testing.T, doc string) string {
	t.Helper()
	const marker = `<script defer src="/_assets/js/`
	i := strings.Index(doc, marker)
	if i < 0 {
		t.Fatalf("发布文档缺少外链运行时脚本: %s", doc[:minInt(len(doc), 300)])
	}
	rest := doc[i+len(`<script defer src="`):]
	end := strings.Index(rest, `"`)
	if end < 0 {
		t.Fatalf("运行时脚本外链未闭合: %s", doc[i:minInt(len(doc), i+200)])
	}
	url := rest[:end]
	data, err := os.ReadFile(filepath.Join(publish.SharedAssetRoot(), strings.TrimPrefix(url, "/")))
	if err != nil {
		t.Fatalf("读取运行时脚本 %s 失败: %v", url, err)
	}
	return string(data)
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func TestPublisherCompileAndActivate(t *testing.T) {
	p, store, pub, _ := newPublisherEnv(t)
	a, err := p.CompileAndActivate(context.Background(), publish.BuildInput{
		PageID: "page-1", Lang: "zh-CN", Path: "/about", DocJSON: []byte(docV1),
	})
	if err != nil {
		t.Fatalf("编译激活失败: %v", err)
	}
	if a.Hash == "" || a.Manifest.Lang != "zh-CN" || a.CanonicalPath != "/about" {
		t.Fatalf("产物事实不完整: %+v", a)
	}
	if _, err := store.GetArtifact(publish.ArtifactLocator(a.Hash)); err != nil {
		t.Fatalf("产物未落盘: %v", err)
	}
	if html := activeHTML(t, pub, "/about"); !strings.Contains(html, "<!DOCTYPE html>") {
		t.Errorf("激活路径入口应为完整文档:\n%s", html)
	}
}

func TestPublisherDeterminism(t *testing.T) {
	p, _, _, _ := newPublisherEnv(t)
	in := publish.BuildInput{PageID: "page-1", Lang: "zh-CN", Path: "/about", DocJSON: []byte(docV1)}
	h1, err := p.CompileArtifact(context.Background(), in)
	if err != nil {
		t.Fatalf("首次构建失败: %v", err)
	}
	h2, err := p.CompileArtifact(context.Background(), in)
	if err != nil {
		t.Fatalf("再次构建失败: %v", err)
	}
	if h1.Hash != h2.Hash {
		t.Errorf("确定性构建失效: %s vs %s", h1.Hash, h2.Hash)
	}
	if string(h1.Entries["index.html"]) != string(h2.Entries["index.html"]) {
		t.Error("同输入两次构建 index.html 字节不一致")
	}
}

func TestPublisherCompileFailureDoesNotWriteArtifact(t *testing.T) {
	p, _, _, root := newPublisherEnv(t, publish.WithCompile(func(context.Context, publish.BuildInput) ([]byte, error) {
		return nil, errors.New("编译炸了")
	}))
	if _, err := p.CompileArtifact(context.Background(), publish.BuildInput{
		PageID: "page-1", Lang: "zh-CN", Path: "/about", DocJSON: []byte(docV1),
	}); err == nil {
		t.Fatal("编译失败必须返回错误")
	}
	if entries, err := os.ReadDir(filepath.Join(root, "artifacts")); err == nil && len(entries) > 0 {
		t.Fatalf("编译失败时不应落盘产物，实际有 %d 个：%v", len(entries), entries)
	}
}

func TestPublisherCompileRequiresInjectedCompileFn(t *testing.T) {
	root := t.TempDir()
	p := publish.NewPublisher(&publish.LocalStore{Root: root}, &publish.LocalPublicationStore{ActiveRoot: filepath.Join(root, "active")}, nil)
	if _, err := p.CompileArtifact(context.Background(), publish.BuildInput{
		PageID: "page-1", Lang: "zh-CN", Path: "/about", DocJSON: []byte(docV1),
	}); err == nil {
		t.Fatal("未注入编译函数必须显式失败")
	}
}

func TestPublisherVerifyArtifactAtPath(t *testing.T) {
	p, _, _, _ := newPublisherEnv(t)
	a, err := p.CompileArtifact(context.Background(), publish.BuildInput{
		PageID: "page-1", Lang: "zh-CN", Path: "/about", DocJSON: []byte(docV1),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := p.VerifyArtifactAtPath("/about", a.Hash); err != nil {
		t.Fatalf("路径一致时应通过: %v", err)
	}
	if err := p.VerifyArtifactAtPath("/legacy", a.Hash); err == nil {
		t.Fatal("路径不一致必须拒绝激活")
	}
	if err := p.VerifyArtifactAtPath("/about", "missing-hash"); err == nil {
		t.Fatal("不存在的产物必须拒绝")
	}
}

func TestPublisherConcurrentCompileAndActivateDifferentLangs(t *testing.T) {
	p, _, pub, _ := newPublisherEnv(t)
	inputs := []publish.BuildInput{
		{PageID: "page-1", Lang: "zh-CN", Path: "/zh-CN/about", DocJSON: []byte(docV1)},
		{PageID: "page-1", Lang: "en-US", Path: "/en-US/about", DocJSON: []byte(docV2)},
	}
	arts := make([]*publish.Artifact, len(inputs))
	errs := make([]error, len(inputs))
	var wg sync.WaitGroup
	for i := range inputs {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			arts[i], errs[i] = p.CompileAndActivate(context.Background(), inputs[i])
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("并发构建 %d 失败: %v", i, err)
		}
	}
	if arts[0].Hash == arts[1].Hash {
		t.Fatal("不同语言的产物 hash 不应相同")
	}
	for i, in := range inputs {
		if got := activeHTML(t, pub, in.Path); !strings.Contains(got, "<!DOCTYPE html>") {
			t.Errorf("%s 激活内容不完整", in.Path)
		}
		if arts[i].Manifest.Lang != in.Lang {
			t.Errorf("%s 产物语言串扰: %q", in.Path, arts[i].Manifest.Lang)
		}
	}
}

func TestPublisherPackageGeneratesGuardFiles(t *testing.T) {
	guard := func([]byte, string) (map[string][]byte, *publish.ManifestAccess, error) {
		return map[string][]byte{
			publish.GuardMetaFileName: []byte(`{"version":1,"type":"password"}`),
			publish.GuardPageFileName: []byte("<html>guard</html>"),
		}, &publish.ManifestAccess{Type: "password"}, nil
	}
	root := t.TempDir()
	store := &publish.LocalStore{Root: root}
	input := publish.PackageInput{
		HTML:         []byte("<!DOCTYPE html><html><body>guarded</body></html>"),
		Manifest:     &publish.Manifest{ManifestSchemaVersion: publish.ManifestSchemaVersion, PageDocumentSchemaVersion: 1, SourceID: "p1", SourceType: publish.SourceTypePresentation, CanonicalPath: "/p/about"},
		GuardDocJSON: []byte(`{"settings":{"access":{"type":"password"}}}`),
		GuardLang:    "zh-CN",
	}
	a, loc, err := publish.PackageArtifact(store, guard, input)
	if err != nil {
		t.Fatalf("统一封包失败: %v", err)
	}
	if len(a.Entries[publish.GuardMetaFileName]) == 0 || len(a.Entries[publish.GuardPageFileName]) == 0 {
		t.Fatalf("产物缺少 guard.json / guard.html: %v", a.Entries)
	}
	if a.Manifest.Access == nil || a.Manifest.Access.Type != "password" {
		t.Fatalf("manifest 未记录 access: %+v", a.Manifest.Access)
	}
	if len(a.Entries["manifest.json"]) == 0 || len(a.Entries["index.html"]) == 0 {
		t.Fatal("产物缺少 index.html 或 manifest.json")
	}
	if loc.Key == "" {
		t.Fatal("封包未返回落盘定位")
	}
	if _, _, err := publish.PackageArtifact(store, nil, publish.PackageInput{
		HTML: input.HTML, Manifest: &publish.Manifest{ManifestSchemaVersion: publish.ManifestSchemaVersion}, GuardDocJSON: []byte("{}"),
	}); err == nil {
		t.Fatal("缺少守卫解析函数且有页面文档时必须显式失败")
	}
}

func TestDefaultCompileIncludesOnlyUsedClientAssets(t *testing.T) {
	t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())
	doc := `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"form","type":"core.form","props":{"fields":[{"type":"select","name":"city","label":"城市","options":["北京","上海"]}]}},{"id":"counter","type":"core.counter","props":{"end":12.5,"decimals":1}}]}`
	input := publish.BuildInput{DocJSON: []byte(doc)}
	out, err := pipeline.DefaultCompile(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	again, err := pipeline.DefaultCompile(context.Background(), input)
	if err != nil || string(again) != string(out) {
		t.Fatalf("重复编译必须字节一致：%v", err)
	}
	script := runtimeScriptOf(t, string(out))
	for _, required := range []string{"wbs-trigger", "function initCounters"} {
		if !strings.Contains(script, required) {
			t.Errorf("默认编译运行时脚本缺少 %s", required)
		}
	}
	for _, unused := range []string{"function initSliders"} {
		if strings.Contains(script, unused) {
			t.Errorf("默认编译运行时脚本不应携带 %s", unused)
		}
	}
}

func TestDefaultCompilePlainPageHasNoClientAssets(t *testing.T) {
	t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())
	out, err := pipeline.DefaultCompile(context.Background(), publish.BuildInput{DocJSON: []byte(docV2)})
	if err != nil {
		t.Fatal(err)
	}
	body := string(out)
	if strings.Contains(body, "site-preview-mode") || strings.Contains(body, "sky-preview-notice") {
		t.Fatal("默认发布编译不应携带模拟预览标识")
	}
	script := runtimeScriptOf(t, body)

	for _, unwanted := range []string{"WBUI", ".wbs-trigger"} {
		if strings.Contains(script, unwanted) {
			t.Errorf("纯内容产物运行时脚本不应包含 %s", unwanted)
		}
	}

	if got := strings.Count(body, "<script"); got != 1 {
		t.Fatalf("纯内容产物应只含外链运行时脚本这一个 <script>，实际 %d 个", got)
	}
	if !strings.Contains(script, "gw_src") || !strings.Contains(script, "gw_sess") {
		t.Error("注入的运行时脚本不是流量采集脚本")
	}

	for _, empty := range []string{"<script></script>", "<script>\n</script>", "<script>\n\n</script>"} {
		if strings.Contains(body, empty) {
			t.Errorf("不应输出空脚本 %q", empty)
		}
	}
}

func TestDefaultCompileRejectsIncompleteNode(t *testing.T) {
	doc := []byte(`{"root":[{"id":"unfinished","type":"core.text","props":{"mode":"plaintext"}}]}`)
	if _, err := pipeline.DefaultCompile(context.Background(), publish.BuildInput{DocJSON: doc}); err == nil {
		t.Fatal("默认发布编译必须拒绝未完成文本")
	}
}
