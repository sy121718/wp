package builder

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/CloudyKit/jet/v6"
	"github.com/spf13/viper"

	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
	jetpkg "go_wp/pkg/view/jet"
)

func componentSetWithBrokenTemplate(t *testing.T, name, source string) *jet.Set {
	t.Helper()
	dir := "../../internal/templates/components"
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("读取组件资产目录失败: %v", err)
	}
	files := make([]string, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			files = append(files, entry.Name())
		}
	}
	loader := jetpkg.NewFSLoader(os.DirFS(dir), files)
	for _, owned := range core.OwnedTemplateNames() {
		src, _ := core.OwnedTemplate(owned)
		loader.WithInline(owned+".jet", []byte(src))
	}
	// 覆盖必须放在最后：owned 模板的合并会覆盖同名 inline 源。
	loader.WithInline(name+".jet", []byte(source))
	return jetpkg.NewJetSetFromLoader(loader, false, []string{"", ".jet"})
}

func brokenHeadingSet(t *testing.T) *jet.Set {
	t.Helper()
	return componentSetWithBrokenTemplate(t, "heading", `半截输出{{ .V.NoSuchField }}`)
}

type renderFailureResolver map[string][]*core.Node

func (r renderFailureResolver) ResolveBlockRoot(blockID string) ([]*core.Node, error) {
	roots, ok := r[blockID]
	if !ok {
		return nil, errors.New("缺失块")
	}
	return roots, nil
}

func assertNodeRenderFailure(t *testing.T, err error, wantNode string) *core.NodeRenderError {
	t.Helper()
	var nodeErr *core.NodeRenderError
	if !errors.As(err, &nodeErr) {
		t.Fatalf("发布错误不是节点渲染错误: %v", err)
	}
	if !strings.Contains(nodeErr.NodeID, wantNode) {
		t.Fatalf("错误定位到节点 %q，期望最内层包含 %q: %v", nodeErr.NodeID, wantNode, err)
	}
	return nodeErr
}

func TestRenderIsolation(t *testing.T) {
	t.Run("根节点坏 heading 预览只替换自身", func(t *testing.T) {
		page := frontendPage(t, `[
			{"id":"bad","type":"core.heading","props":{"text":"标题"}},
			{"id":"kept","type":"core.text","props":{"text":"兄弟内容保留"}}
		]`)
		compiled, err := Compile(page, WithComponentSet(brokenHeadingSet(t)), WithCompileMode(CompileModePreview))
		if err != nil {
			t.Fatalf("预览不应整页失败: %v", err)
		}
		if strings.Contains(compiled.HTML, "半截输出") {
			t.Fatalf("失败节点的半截输出泄漏:\n%s", compiled.HTML)
		}
		if !strings.Contains(compiled.HTML, `data-sky-render-failed="true"`) || !strings.Contains(compiled.HTML, `data-sky-id="bad"`) {
			t.Fatalf("占位缺少节点身份:\n%s", compiled.HTML)
		}
		if !strings.Contains(compiled.HTML, "兄弟内容保留") {
			t.Fatalf("兄弟内容被破坏:\n%s", compiled.HTML)
		}
	})

	t.Run("容器内坏 heading 发布定位实际节点", func(t *testing.T) {
		page := frontendPage(t, `[{"id":"outer-1","type":"core.container","props":{},"children":[
			{"id":"bad","type":"core.heading","props":{"text":"标题"}},
			{"id":"kept","type":"core.text","props":{"text":"兄弟内容保留"}}
		]}]`)
		set := brokenHeadingSet(t)
		compiled, err := Compile(page, WithComponentSet(set), WithCompileMode(CompileModePreview))
		if err != nil {
			t.Fatalf("预览不应整页失败: %v", err)
		}
		if !strings.Contains(compiled.HTML, `data-sky-id="bad"`) || !strings.Contains(compiled.HTML, "兄弟内容保留") {
			t.Fatalf("容器内失败未局部化:\n%s", compiled.HTML)
		}
		_, err = Compile(page, WithComponentSet(set), WithCompileMode(CompileModePublish))
		if err == nil {
			t.Fatal("发布必须失败")
		}
		assertNodeRenderFailure(t, err, "bad")
		if strings.Contains(err.Error(), "outer-1") {
			t.Fatalf("错误叠加了外层节点: %v", err)
		}
	})

	t.Run("cardstack 嵌套只保留最内层身份", func(t *testing.T) {
		page := frontendPage(t, `[{"id":"outer-2","type":"core.container","props":{},"children":[
			{"id":"stack-1","type":"core.cardstack","props":{},"children":[
				{"id":"bad-42","type":"core.heading","props":{"text":"标题"}},
				{"id":"kept-9","type":"core.text","props":{"text":"卡片兄弟内容"}}
			]}
		]}]`)
		set := brokenHeadingSet(t)
		compiled, err := Compile(page, WithComponentSet(set), WithCompileMode(CompileModePreview))
		if err != nil {
			t.Fatalf("预览不应整页失败: %v", err)
		}
		if !strings.Contains(compiled.HTML, `data-sky-id="bad-42"`) || !strings.Contains(compiled.HTML, "卡片兄弟内容") {
			t.Fatalf("嵌套失败未局部化:\n%s", compiled.HTML)
		}
		_, err = Compile(page, WithComponentSet(set), WithCompileMode(CompileModePublish))
		if err == nil {
			t.Fatal("发布必须失败")
		}
		assertNodeRenderFailure(t, err, "bad-42")
		if strings.Contains(err.Error(), "stack-1") || strings.Contains(err.Error(), "outer-2") {
			t.Fatalf("错误叠加了外层节点: %v", err)
		}
	})

	t.Run("引用块内坏节点", func(t *testing.T) {
		resolver := renderFailureResolver{
			"shared": {{ID: "ref-bad", Type: "core.heading", Props: json.RawMessage(`{"text":"标题"}`)}},
		}
		page := frontendPage(t, `[{"id":"ref-node","type":"core.globalref","props":{"blockId":"shared"}}]`)
		set := brokenHeadingSet(t)
		compiled, err := Compile(page, WithComponentSet(set), WithBlockResolver(resolver), WithCompileMode(CompileModePreview))
		if err != nil {
			t.Fatalf("预览不应整页失败: %v", err)
		}
		if !strings.Contains(compiled.HTML, "ref-bad") || !strings.Contains(compiled.HTML, `data-sky-render-failed="true"`) {
			t.Fatalf("引用块失败未局部化:\n%s", compiled.HTML)
		}
		_, err = Compile(page, WithComponentSet(set), WithBlockResolver(resolver), WithCompileMode(CompileModePublish))
		if err == nil {
			t.Fatal("发布必须失败")
		}
		nodeErr := assertNodeRenderFailure(t, err, "ref-bad")
		if nodeErr.NodeID == "ref-node" {
			t.Fatalf("错误使用了引用节点身份: %v", err)
		}
	})

	t.Run("菜单面板内坏节点", func(t *testing.T) {
		resolver := renderFailureResolver{
			"panel": {{ID: "panel-bad", Type: "core.heading", Props: json.RawMessage(`{"text":"标题"}`)}},
		}
		set := brokenHeadingSet(t)
		previewCtx := &core.RenderContext{
			Context:         context.Background(),
			CSS:             core.NewCSSBuckets(),
			Features:        core.NewFeatureSet(),
			IncompleteNodes: map[string]bool{},
			AllowIncomplete: true,
			Block:           resolver,
		}
		html, err := panelRenderer(previewCtx, resolver, set)("panel")
		if err != nil {
			t.Fatalf("预览面板不应整页失败: %v", err)
		}
		if !strings.Contains(html, "panel-bad") || !strings.Contains(html, `data-sky-render-failed="true"`) {
			t.Fatalf("面板失败未局部化:\n%s", html)
		}

		strictCtx := &core.RenderContext{
			Context:         context.Background(),
			CSS:             core.NewCSSBuckets(),
			Features:        core.NewFeatureSet(),
			IncompleteNodes: map[string]bool{},
			AllowIncomplete: false,
			Block:           resolver,
		}
		_, err = panelRenderer(strictCtx, resolver, set)("panel")
		if err == nil {
			t.Fatal("严格模式面板必须失败")
		}
		assertNodeRenderFailure(t, err, "panel-bad")
	})
}

func TestRenderIsolationStructuredLog(t *testing.T) {
	dir := t.TempDir()
	cfg := viper.New()
	cfg.Set("log.base_dir", dir)
	cfg.Set("log.level", "debug")
	if err := logger.Init(cfg); err != nil {
		t.Fatalf("初始化日志失败: %v", err)
	}
	defer func() {
		_ = logger.Close()
	}()

	page := frontendPage(t, `[{"id":"bad-log","type":"core.heading","props":{"text":"标题"}}]`)
	if _, err := Compile(page, WithComponentSet(brokenHeadingSet(t)), WithCompileMode(CompileModePreview)); err != nil {
		t.Fatalf("预览编译: %v", err)
	}
	if err := logger.Close(); err != nil {
		t.Fatalf("关闭日志失败: %v", err)
	}

	path := filepath.Join(dir, "build", "app-"+time.Now().Format("2006-01-02")+".log")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取 build 日志失败: %v", err)
	}
	logText := string(raw)
	for _, want := range []string{`"node_id":"bad-log"`, `"type":"core.heading"`, `"template":"heading"`} {
		if !strings.Contains(logText, want) {
			t.Fatalf("结构化日志缺少 %s:\n%s", want, logText)
		}
	}
}
