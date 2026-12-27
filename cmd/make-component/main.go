// Command make-component 生成符合全部门禁规则的新组件骨架，并自动刷新注册文件。
//
// 用法：
//
//	go run ./cmd/make-component [-display "显示名"] [-hint "提示"] [-interactive] [-ext] <name>
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

var nameRe = regexp.MustCompile(`^[a-z][a-z0-9]{1,30}$`)

type options struct {
	name        string
	display     string
	hint        string
	interactive bool
	ext         bool
}

func (o options) baseDir() string {
	if o.ext {
		return "internal/builder/extensions"
	}
	return "pkg/builder/components"
}

func main() {
	display := flag.String("display", "", "编辑器组件库显示名（默认使用组件名）")
	hint := flag.String("hint", "基础组件", "编辑器组件库副标题提示")
	interactive := flag.Bool("interactive", false, "同时生成 enhance.ts 交互增强脚本骨架")
	ext := flag.Bool("ext", false, "生成到 internal/builder/extensions（业务扩展组件）")
	flag.Parse()

	if flag.NArg() != 1 {
		fatalf("用法：go run ./cmd/make-component [-display \"显示名\"] [-hint \"提示\"] [-interactive] [-ext] <name>")
	}
	name := strings.TrimSpace(flag.Arg(0))
	if !nameRe.MatchString(name) {
		fatalf("组件名 %q 非法：仅允许小写字母开头、由小写字母或数字组成，长度 2~31", name)
	}
	disp := strings.TrimSpace(*display)
	if disp == "" {
		disp = name
	}
	root, err := repoRoot()
	if err != nil {
		fatalf("%v", err)
	}
	opts := options{name: name, display: disp, hint: strings.TrimSpace(*hint), interactive: *interactive, ext: *ext}
	if err := scaffold(root, opts); err != nil {
		fatalf("%v", err)
	}
	gen := exec.Command("go", "run", "./cmd/gen-components")
	gen.Dir = root
	gen.Stdout, gen.Stderr = os.Stdout, os.Stderr
	if err := gen.Run(); err != nil {
		fatalf("刷新注册文件失败: %v", err)
	}
	fmt.Printf("✓ 已生成组件 %s（%s/%s/）\n", name, opts.baseDir(), name)
	fmt.Println("  提示：组件界面文案写在 Jet 模板 t(\"key\", \"中文兜底\")，并同步登记 public/lang/{zh-CN,en-US}/<module>.json 后运行 go run ./cmd/lang-seed --accept --write。")
	fmt.Println("  提示：新增组件后运行 go run ./cmd/gen-components && go run ./cmd/workbench-contracts && go run ./cmd/assetbuild。")
}

func scaffold(root string, opts options) error {
	if !nameRe.MatchString(opts.name) {
		return fmt.Errorf("组件名 %q 非法", opts.name)
	}
	dir := filepath.Join(root, filepath.FromSlash(opts.baseDir()), opts.name)
	if _, err := os.Stat(dir); err == nil {
		return fmt.Errorf("组件目录已存在：%s/%s", opts.baseDir(), opts.name)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	files := map[string]string{
		opts.name + ".go":      renderGo(opts),
		"jet.go":               renderJetGo(opts),
		opts.name + ".html":     renderJet(opts),
		opts.name + ".css":     renderCSS(opts),
		opts.name + "_test.go": renderTestGo(opts),
	}
	if opts.interactive {
		if err := os.MkdirAll(filepath.Join(dir, "assets"), 0o755); err != nil {
			return err
		}
		files["enhance.ts"] = renderEnhanceTS(opts)
		files[filepath.Join("assets", "enhance.js")] = renderEnhanceJS(opts)
	}
	for rel, content := range files {
		p := filepath.Join(dir, rel)
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			return fmt.Errorf("写入 %s 失败: %w", p, err)
		}
	}
	return nil
}

func pascal(s string) string {
	if s == "" {
		return ""
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func renderGo(o options) string {
	enhanceInit, enhanceEmbed := "", ""
	if o.interactive {
		fn := "init" + pascal(o.name)
		enhanceInit = fmt.Sprintf(`
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns:           []string{%q},
		Feats:         []string{"data-%s"},
		Source:        enhanceJS,
		DeferViewport: true,
	})`, fn, o.name)
		enhanceEmbed = "\n//go:embed assets/enhance.js\nvar enhanceJS string\n"
	}
	return fmt.Sprintf(`// Package %s 实现 %s 组件（core.Atom[P] 契约：Props 解码/子节点禁用/Advanced 校验统一由 Atom 处理）。
package %s

import (
	_ "embed"
	"fmt"

	"go_wp/pkg/builder/core"
)

const Type = "core.%s"

func init() {
	core.Register(Widget, nodeViewOf)
	core.RegisterTemplate(%q, componentTemplate)%s
}

// Widget 是组件契约：Props 的 l10n/ct 标签即字段元数据唯一来源。
var Widget = core.Atom[Props]{
	Spec: core.AtomSpec[Props]{
		TypeName:        Type,
		DisplayName:     %q,
		Hint:            %q,
		PaletteCategory: core.PaletteCategoryBasic,
		PaletteIcon:     "component",
		DefaultProps: map[string]any{
			"text": %q,
		},
		ContentKeys: []string{"text"},
	},
}

type Component struct{}

func (c *Component) Type() string { return Type }
func (c *Component) PropsSpec() any { return &Props{} }
func (c *Component) Validate(node *core.Node, ids map[string]bool) error {
	return Widget.Validate(node, ids)
}
func (c *Component) Palette() core.PaletteMeta { return Widget.Palette() }

type Props struct {
	Text     string             `+"`json:\"text,omitempty\" ct:\"text,maxlen=200,sec=content,label=文案\" l10n:\"text\"`"+`
	Advanced core.AdvancedProps `+"`json:\"advanced\" ct:\"group\"`"+`
}

//go:embed %s.css
var componentCSS string

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
}

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	if err := core.ApplyComponentCSSTmpl(b, sel, componentCSS, map[string]string{}); err != nil {
		panic(fmt.Sprintf("%s 组件样式解析失败: %%v", err))
	}
}

//go:embed %s.html
var componentTemplate string
%s`, o.name, o.display, o.name, o.name, o.name, enhanceInit, o.display, o.hint, o.display, o.name, o.name, o.name, enhanceEmbed)
}

func renderJetGo(o options) string {
	featMethod, featCall := "", ""
	if o.interactive {
		featMethod = fmt.Sprintf(`func (v View) DeclareFeatures() (attrs, classes []string) {
	return []string{"data-%s"}, nil
}
`, o.name)
		featCall = "\n\tcore.DeclareViewFeatures(&view, ctx)"
	}
	return fmt.Sprintf(`package %s

import (
	"strings"

	"go_wp/pkg/builder/core"
)

type View struct {
	Text string
}

func BuildView(p *Props) View {
	text := strings.TrimSpace(p.Text)
	if text == "" {
		text = %q
	}
	return View{Text: text}
}
%s
func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	view, err := core.AtomViewOf(node, topLevel, ctx, Type, %q, CompileCSS, BuildView)
	if err != nil {
		return nil, err
	}%s
	return view, nil
}
`, o.name, o.display, featMethod, o.name, featCall)
}

func renderJet(o options) string {
	attr := ""
	if o.interactive {
		attr = fmt.Sprintf(` data-%s`, o.name)
	}
	return fmt.Sprintf(`<div class="{{ .Classes }} sky-%s"%s>{{ .V.Text }}</div>
`, o.name, attr)
}

func renderCSS(o options) string {
	return fmt.Sprintf(`/* %s.css — %s 组件样式。 */
& {
  box-sizing: border-box;
  display: block;
  padding: var(--sky-space-4, 8px) var(--sky-space-6, 12px);
  color: var(--sky-c-text, #111827);
  background: var(--sky-c-surface, #fff);
  border: var(--sky-border-width, 1px) solid var(--sky-c-border, #e5e7eb);
  border-radius: var(--sky-radius-md, 6px);
}
@hover &:hover { border-color: var(--sky-c-border-strong, #d1d5db); }
@active &:active { background: var(--sky-c-surface-alt, rgba(0,0,0,0.05)); }
`, o.name, o.display)
}

func renderTestGo(o options) string {
	return fmt.Sprintf(`package %s

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

func TestAtomContractAndBuildView(t *testing.T) {
	if err := Widget.Validate(&core.Node{ID: "n1", Type: Type, Props: []byte("{\"text\":\"hello\"}")}, map[string]bool{}); err != nil {
		t.Fatalf("Validate: %%v", err)
	}
	if err := Widget.Validate(&core.Node{ID: "n2", Type: Type, Props: []byte("{\"text\":\"x\"}"), Children: []*core.Node{{ID: "c1", Type: "core.text"}}}, map[string]bool{}); err == nil {
		t.Fatal("原子组件不应接受子节点")
	}
	var b core.CSSBuckets
	CompileCSS("n1", &Props{Text: "hello"}, &b)
	if !strings.Contains(b.String(), "var(--sky-c-surface, #fff)") {
		t.Fatalf("CSS 缺少令牌兜底: %%s", b.String())
	}
	if v := BuildView(&Props{Text: "hello"}); v.Text != "hello" {
		t.Fatalf("Text = %%q, want hello", v.Text)
	}
}
`, o.name)
}

func renderEnhanceTS(o options) string {
	fn := "init" + pascal(o.name)
	return fmt.Sprintf(`// %s 交互增强：由 DeferViewport 增强运行时按视口调用；函数必须可重复执行（幂等守卫），
// 且以经典全局函数形式产出（禁止 export，避免被打包成 ESM 无法内联进访客脚本）。
function %s(): void {
    var roots = document.querySelectorAll<HTMLElement>('[data-%s]');
    roots.forEach(function (el) {
        if (el.dataset.bound === '1') return;
        el.dataset.bound = '1';
    });
}
`, o.name, fn, o.name)
}

func renderEnhanceJS(o options) string {
	fn := "init" + pascal(o.name)
	return fmt.Sprintf(`// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
function %s() {
  var roots = document.querySelectorAll('[data-%s]');
  roots.forEach(function (el) {
    if (el.dataset.bound === '1') return;
    el.dataset.bound = '1';
  });
}
`, fn, o.name)
}

func repoRoot() (string, error) {
	wd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	cur := wd
	for {
		if _, err := os.Stat(filepath.Join(cur, "go.mod")); err == nil {
			return cur, nil
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return "", fmt.Errorf("未找到 go.mod（当前目录 %s）", wd)
		}
		cur = parent
	}
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(1)
}
