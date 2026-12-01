// Command make-component 生成符合全部门禁规则的新组件骨架，并自动刷新注册文件。
//
// 用法：
//
//	go run ./cmd/make-component [-display "显示名"] [-hint "提示"] [-interactive] <name>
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
}

func main() {
	display := flag.String("display", "", "编辑器组件库显示名（默认使用组件名）")
	hint := flag.String("hint", "基础组件", "编辑器组件库副标题提示")
	interactive := flag.Bool("interactive", false, "同时生成 enhance.ts 交互增强脚本骨架")
	flag.Parse()

	if flag.NArg() != 1 {
		fatalf("用法：go run ./cmd/make-component [-display \"显示名\"] [-hint \"提示\"] [-interactive] <name>")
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
	opts := options{name: name, display: disp, hint: strings.TrimSpace(*hint), interactive: *interactive}
	if err := scaffold(root, opts); err != nil {
		fatalf("%v", err)
	}

	// 自动刷新 builtins.go。
	gen := exec.Command("go", "run", "./cmd/gen-components")
	gen.Dir = root
	gen.Stdout = os.Stdout
	gen.Stderr = os.Stderr
	if err := gen.Run(); err != nil {
		fatalf("刷新注册文件失败: %v", err)
	}
	fmt.Printf("✓ 已生成组件 %s（pkg/builder/components/%s/）\n", name, name)
	fmt.Println("  提示：若在模板里使用 t(\"key\", \"中文兜底\") 取词，请同步将 key 登记到 public/schema/tables/sys_i18n.sql。")
}

func scaffold(root string, opts options) error {
	if !nameRe.MatchString(opts.name) {
		return fmt.Errorf("组件名 %q 非法", opts.name)
	}
	dir := filepath.Join(root, "pkg/builder/components", opts.name)
	if _, err := os.Stat(dir); err == nil {
		return fmt.Errorf("组件目录已存在：pkg/builder/components/%s", opts.name)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}

	files := map[string]string{
		opts.name + ".go":      renderGo(opts),
		"jet.go":               renderJetGo(opts),
		opts.name + ".jet":     renderJet(opts),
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
	enhanceInit := ""
	enhanceEmbed := ""
	if o.interactive {
		fn := "init" + pascal(o.name)
		enhanceInit = fmt.Sprintf(`
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns:    []string{%q},
		Feats:  []string{"data-%s"},
		Source: enhanceJS,
	})`, fn, o.name)
		enhanceEmbed = "\n//go:embed assets/enhance.js\nvar enhanceJS string\n"
	}
	return fmt.Sprintf(`// Package %s 实现 %s 组件。
package %s

import (
	_ "embed"
	"fmt"

	json "go_wp/pkg/jsonx"

	"go_wp/pkg/builder/core"
)

const Type = "core.%s"

func init() {
	core.Register(&Component{}, nodeViewOf)
	core.RegisterTemplate(%q, componentTemplate)%s
}

type Component struct{}

func (c *Component) Type() string           { return Type }
func (c *Component) Translatable() []string { return []string{"text"} }
func (c *Component) PropsSpec() any         { return &Props{} }

func (c *Component) Palette() core.PaletteMeta {
	return core.PaletteMeta{
		Type:     Type,
		Category: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{
			"text": %q,
		},
		DisplayName: %q,
		Hint:        %q,
	}
}

type Props struct {
	Text     string             `+"`json:\"text,omitempty\" ct:\"text,maxlen=200,sec=content,label=文案\"`"+`
	Advanced core.AdvancedProps `+"`json:\"advanced\" ct:\"group\"`"+`
}

func (c *Component) Validate(node *core.Node, ids map[string]bool) (err error) {
	if err = core.ValidateNodeID(node.ID, node.Name, ids); err != nil {
		return err
	}
	if len(node.Children) > 0 {
		return fmt.Errorf("节点 %%s: 该组件为原子组件，不允许子节点", node.ID)
	}
	var p Props
	if len(node.Props) > 0 {
		if err = json.Unmarshal(node.Props, &p); err != nil {
			return fmt.Errorf("节点 %%s props 反序列化失败: %%w", node.ID, err)
		}
	}
	if adv := core.AdvancedOf(&p); adv != nil {
		if err = core.ValidateAdvanced(adv, node.ID, ids); err != nil {
			return err
		}
	}
	return core.ValidateSpec(&p, node.ID)
}

//go:embed %s.css
var componentCSS string

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	if err := core.ApplyComponentCSSTmpl(b, sel, componentCSS, map[string]string{}); err != nil {
		panic(fmt.Sprintf("%s 组件样式解析失败: %%v", err))
	}
}

//go:embed %s.jet
var componentTemplate string
%s`, o.name, o.display, o.name, o.name, o.name, enhanceInit, o.display, o.display, o.hint, o.name, o.name, o.name, enhanceEmbed)
}

func renderJetGo(o options) string {
	featMethod := ""
	featCall := ""
	if o.interactive {
		featMethod = fmt.Sprintf(`
// DeclareFeatures 把增强脚本要读的属性登记进编译期特征表。
func (v View) DeclareFeatures() (attrs, classes []string) {
	return []string{"data-%s"}, nil
}
`, o.name)
		featCall = "\n\tcore.DeclareViewFeatures(&view, ctx)"
	}
	return fmt.Sprintf(`package %s

import (
	"fmt"
	"strings"

	json "go_wp/pkg/jsonx"

	"go_wp/pkg/builder/core"
)

type View struct {
	Text string
}

func CompileCSS(id string, p *Props, b *core.CSSBuckets) { compileCSS(id, p, b) }

func BuildView(p *Props) View {
	text := strings.TrimSpace(p.Text)
	if text == "" {
		text = %q
	}
	return View{Text: text}
}
%s
func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	var p Props
	if len(node.Props) > 0 {
		if err := json.Unmarshal(node.Props, &p); err != nil {
			return nil, fmt.Errorf("节点 %%s props 反序列化失败: %%w", node.ID, err)
		}
	}
	classes := core.AdvancedClasses(node, &p, ctx, CompileCSS)
	view := BuildView(&p)
	core.ApplyI18n(&view, ctx)%s
	return &core.NodeView{
		Type: Type, Template: %q, NodeID: node.ID,
		Classes: strings.Join(classes, " "), TopLevel: topLevel, Props: p, V: view,
	}, nil
}
`, o.name, o.display, featMethod, featCall, o.name)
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

func TestBuildViewAndCompileCSS(t *testing.T) {
	c := &Component{}
	if err := c.Validate(&core.Node{ID: "n1", Type: Type, Props: []byte("{\"text\":\"hello\"}")}, map[string]bool{}); err != nil {
		t.Fatalf("Validate: %%v", err)
	}
	var b core.CSSBuckets
	CompileCSS("n1", &Props{Text: "hello"}, &b)
	css := b.String()
	if !strings.Contains(css, "var(--sky-c-surface, #fff)") {
		t.Fatalf("CSS 缺少令牌兜底:\n%%s", css)
	}
	if strings.Contains(css, "@hover") {
		t.Fatalf("@hover 应在构建期展开:\n%%s", css)
	}
	v := BuildView(&Props{Text: "hello"})
	if v.Text != "hello" {
		t.Fatalf("Text = %%q, want hello", v.Text)
	}
}
`, o.name)
}

func renderEnhanceTS(o options) string {
	fn := "init" + pascal(o.name)
	return fmt.Sprintf(`// %s 交互增强脚本（修改后运行 go run ./cmd/assetbuild）。
function %s() {
    var roots = document.querySelectorAll<HTMLElement>('[data-%s]');
    roots.forEach(function (el) {
        if (el.dataset.bound === '1') return;
        el.dataset.bound = '1';
    });
}
if (typeof window !== 'undefined') {
    (window as unknown as Record<string, unknown>).%s = %s;
    document.addEventListener('DOMContentLoaded', %s);
    if (document.readyState !== 'loading') %s();
}
`, o.name, fn, o.name, fn, fn, fn, fn)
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
if (typeof window !== 'undefined') {
  window.%s = %s;
  document.addEventListener('DOMContentLoaded', %s);
  if (document.readyState !== 'loading') %s();
}
`, fn, o.name, fn, fn, fn, fn)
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
