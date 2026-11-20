// icon-catalog 从 Go 的图标目录生成前端数据模块。
//
// 为什么要有它：图标数据原本存了三份 —— svg/*.svg（Go embed）、
// pkg/view/ui/icons/catalog.go 的分类/标签/关键词、以及 internal/templates
// 里手写的 icons.ts。三者靠人肉保持同步，漂了不会报错（实测已经漂了一处：
// Go 的 FilterIcons 搜 keywords，前端 filter 只搜名字和标签）。
//
// 现在改成：**Go 是唯一真源，前端模块由它生成。**
//
//	go run ./cmd/icon-catalog          # 写入生成物
//	go run ./cmd/icon-catalog -check   # 校验生成物是否过期（门禁用）
//
// 生成物分两个文件，一起被 icons.ts import 并打包成单个 icons.js：
//
//	generated-icons.ts   SVG 内容（来自 embed 的 svg/*.svg）
//	generated-meta.ts    分类 / 标签 / 关键词（来自 catalog.go）
//
// 分文件是为了让 diff 可读：改一个图标只动 generated-icons.ts 里的一行。
package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"go_wp/pkg/view/ui/icons"
)

// 生成物位置：与 hand-written 的 icons.ts 同目录，由它 import。
const (
	outDir      = "internal/templates/src/js/icons"
	iconsOut    = outDir + "/generated-icons.ts"
	metaOut     = outDir + "/generated-meta.ts"
	headerLine  = "// 由 go run ./cmd/icon-catalog 生成，请勿手改。\n// 真源：pkg/view/ui/icons/svg/*.svg 与 pkg/view/ui/icons/catalog.go\n"
	checkHint   = "文件已过期，请运行 go run ./cmd/icon-catalog"
	filePerm    = 0o644
	dirPerm     = 0o755
	jsSingleQ   = '\''
	jsEscQuote  = "\\'"
	jsEscSlash  = "\\\\"
	indentSpace = "    "
)

func main() {
	check := flag.Bool("check", false, "只校验生成物是否与 Go 真源一致")
	flag.Parse()

	root, err := repoRoot()
	if err != nil {
		fail(err)
	}
	files, err := build()
	if err != nil {
		fail(err)
	}

	if *check {
		drift := 0
		for _, f := range files {
			old, rerr := os.ReadFile(filepath.Join(root, f.rel))
			if rerr != nil {
				fmt.Fprintf(os.Stderr, "✗ 缺少生成物：%s（%s）\n", f.rel, checkHint)
				drift++
				continue
			}
			if !bytes.Equal(old, f.data) {
				fmt.Fprintf(os.Stderr, "✗ %s：%s\n", f.rel, checkHint)
				drift++
			}
		}
		if drift > 0 {
			os.Exit(1)
		}
		fmt.Printf("✓ 图标数据与 Go 目录一致（%d 个文件）\n", len(files))
		return
	}

	for _, f := range files {
		path := filepath.Join(root, f.rel)
		if err := os.MkdirAll(filepath.Dir(path), dirPerm); err != nil {
			fail(err)
		}
		if err := os.WriteFile(path, f.data, filePerm); err != nil {
			fail(err)
		}
		fmt.Printf("%-52s %8d B\n", f.rel, len(f.data))
	}
}

type generated struct {
	rel  string
	data []byte
}

func build() ([]generated, error) {
	names := icons.IconNames()
	if len(names) < 1800 {
		return nil, fmt.Errorf("图标数量异常（%d，预期 ≥1800）：目录加载可能失败", len(names))
	}

	iconsJS, err := buildIconsModule(names)
	if err != nil {
		return nil, err
	}
	metaJS, err := buildMetaModule()
	if err != nil {
		return nil, err
	}
	return []generated{
		{rel: iconsOut, data: iconsJS},
		{rel: metaOut, data: metaJS},
	}, nil
}

// buildIconsModule 生成 SVG 表。名字按字节序排，保证同一目录两次生成同一份字节。
func buildIconsModule(names []string) ([]byte, error) {
	var sb strings.Builder
	sb.WriteString(headerLine)
	sb.WriteString("\n/** 图标名 → SVG 标记。由 svg/*.svg 逐字节复制，不做任何改写。 */\n")
	sb.WriteString("export const ICONS: Record<string, string> = {\n")
	for _, name := range names {
		svg, ok := icons.IconSVG(name)
		if !ok || svg == "" {
			return nil, fmt.Errorf("图标 %q 的 SVG 为空", name)
		}
		// SVG 里出现单引号会截断字符串字面量。实测 1867 个文件里没有，
		// 但生成器不能依赖这个事实 —— 转义掉，真出现时产物仍然合法。
		svg = strings.ReplaceAll(svg, `\`, jsEscSlash)
		svg = strings.ReplaceAll(svg, "'", jsEscQuote)
		fmt.Fprintf(&sb, "%s'%s': '%s',\n", indentSpace, name, svg)
	}
	sb.WriteString("};\n")
	return []byte(sb.String()), nil
}

// buildMetaModule 生成分类、标签与关键词。
func buildMetaModule() ([]byte, error) {
	catalog := icons.Catalog()
	names := make([]string, 0, len(catalog))
	for name := range catalog {
		names = append(names, name)
	}
	sort.Strings(names)

	categoryOf := make(map[string]string, len(catalog))
	labels := make(map[string]string, len(catalog))
	keywords := make(map[string][]string, len(catalog))
	for _, name := range names {
		meta := catalog[name]
		if meta.Category == "" {
			return nil, fmt.Errorf("图标 %q 缺少分类", name)
		}
		if meta.Label == "" {
			return nil, fmt.Errorf("图标 %q 缺少标签", name)
		}
		categoryOf[name] = meta.Category
		labels[name] = meta.Label
		if len(meta.Keywords) > 0 {
			keywords[name] = meta.Keywords
		}
	}

	var sb strings.Builder
	sb.WriteString(headerLine)
	sb.WriteString("\n/** 图标名 → 分类键。 */\n")
	sb.WriteString("export const CATEGORY_OF: Record<string, string> = {\n")
	writeStringMap(&sb, categoryOf, names)
	sb.WriteString("};\n")

	sb.WriteString("\n/** 分类键的展示顺序（图标选择器的分类按钮按它排列）。 */\n")
	order := icons.CategoryOrder()
	fmt.Fprintf(&sb, "export const CATEGORY_ORDER: string[] = [%s];\n", quoteList(order))

	sb.WriteString("\n/** 分类键 → 中文名。 */\n")
	sb.WriteString("export const CATEGORY_LABELS: Record<string, string> = {\n")
	catLabels := icons.CategoryLabels()
	for _, key := range order {
		fmt.Fprintf(&sb, "%s'%s': '%s',\n", indentSpace, key, escapeJS(catLabels[key]))
	}
	sb.WriteString("};\n")

	sb.WriteString("\n/** 图标名 → 中文标签。 */\n")
	sb.WriteString("export const LABELS: Record<string, string> = {\n")
	writeStringMap(&sb, labels, names)
	sb.WriteString("};\n")

	sb.WriteString("\n/** 图标名 → 搜索关键词（含英文别名，跨语言检索用）。 */\n")
	sb.WriteString("export const KEYWORDS: Record<string, string[]> = {\n")
	for _, name := range names {
		kws, ok := keywords[name]
		if !ok {
			continue
		}
		fmt.Fprintf(&sb, "%s'%s': [%s],\n", indentSpace, name, quoteList(kws))
	}
	sb.WriteString("};\n")
	return []byte(sb.String()), nil
}

func writeStringMap(sb *strings.Builder, m map[string]string, order []string) {
	for _, name := range order {
		v, ok := m[name]
		if !ok {
			continue
		}
		fmt.Fprintf(sb, "%s'%s': '%s',\n", indentSpace, name, escapeJS(v))
	}
}

func quoteList(items []string) string {
	quoted := make([]string, len(items))
	for i, item := range items {
		quoted[i] = "'" + escapeJS(item) + "'"
	}
	return strings.Join(quoted, ", ")
}

func escapeJS(v string) string {
	v = strings.ReplaceAll(v, `\`, jsEscSlash)
	return strings.ReplaceAll(v, "'", jsEscQuote)
}

func repoRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("找不到仓库根目录（go.mod）")
		}
		dir = parent
	}
}

func fail(err error) {
	fmt.Fprintf(os.Stderr, "icon-catalog: %v\n", err)
	os.Exit(1)
}
