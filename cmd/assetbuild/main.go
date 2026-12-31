// assetbuild 是构建期资产工具：把编辑器 ES 模块打成单文件，并压缩指定的静态 JS/CSS。
//
// 它只在开发/构建阶段运行，不进入服务进程，也不被 cmd/main.go import：
//
//	go run ./cmd/assetbuild          # 重新生成产物
//	go run ./cmd/assetbuild -check   # 校验仓库里的产物是否过期（门禁用）
//
// 源文件仍是唯一真源；产物提交进仓库是因为 go:embed 需要编译期存在。
// 产物必须确定性：同一输入生成相同字节，--check 与 CI 都依赖这一点。
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"flag"
	"fmt"
	"go/format"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/evanw/esbuild/pkg/api"
	"github.com/tdewolff/minify/v2"
	"github.com/tdewolff/minify/v2/css"
	"github.com/tdewolff/minify/v2/js"

	"go_wp/pkg/publish"
	"go_wp/pkg/publish/staticasset"
)

// staticRoots 是 /static 复合资产的源树；预压缩覆盖的正是这一份。
var staticRoots = []string{
	"pkg/view/ui/assets",
	"pkg/builder/editor/assets",
	"internal/templates/static",
}

const (
	editorBundleRel  = "internal/templates/static/js/editor-app/bundle.min.js"
	adminUIBundleRel = "internal/templates/static/js/ui/admin-ui.bundle.min.js"
	homeEntryRel     = "internal/templates/src/js/home-workbench/index.ts"
	homeBundleRel    = "internal/templates/static/js/ui/home-workbench.bundle.js"
	trackEntryRel    = "internal/templates/src/js/track.ts"
	trackBundleRel   = "internal/templates/static/js/track.js"
	adminUIEntryRel  = "internal/templates/src/js/admin-ui-bundle.ts"
	trixScriptRel    = "internal/templates/static/vendor/trix/trix.umd.js"
	trixScriptOut    = "internal/templates/static/vendor/trix/trix.umd.min.js"
	themeCSSRel      = "pkg/view/ui/assets/css/theme.css"
	themeCSSOut      = "pkg/view/ui/assets/css/theme.min.css"
	uiCSSSrcDir      = "pkg/view/ui/src/css"
	uiCSSIndexRel    = "pkg/builder/ui_css_index_gen.go"
	uiCSSRel         = "pkg/view/ui/assets/css/ui.css"
	uiCSSOut         = "pkg/view/ui/assets/css/ui.min.css"

	// 图标库是**多文件源 → 单文件产物**：icons.ts 静态 import 两个生成的数据模块，
	// 浏览器只能加载一个经典脚本（icons-loader.js 按 /static/js/icons.js 拉取），
	// 所以这里必须打包，不能逐文件转译。
	iconsEntryRel = "internal/templates/src/js/icons.ts"
	iconsOutRel   = "internal/templates/static/js/icons.js"

	// 画布桥脚本：预览 iframe（sandbox 不透明源）里的外链经典脚本，import 编辑器几何模块。
	bridgeEntryRel = "internal/module/workbench/http/scripts/editor_bridge.ts"
	bridgeOutRel   = "internal/templates/static/js/workbench/editor_bridge.js"

	markerJS  = "// 由 go run ./cmd/assetbuild 生成；请修改源文件后重新生成。\n"
	markerCSS = "/* 由 go run ./cmd/assetbuild 生成；请修改源文件后重新生成。 */\n"

	// 小于该体积的静态文件预压缩收益不足，保留运行时 gzip。
	precompressThreshold = 4096
)

type generated struct {
	rel  string
	data []byte
}

// markerTS 标记「由 .ts 转译而来」的产物。
//
// 它与手写 JS 必须可区分：-check 靠它判定哪些产物是自有的、源删了该报陈旧。
// 普通注释会被 esbuild 在打包时删掉，不会漏进 bundle。
const markerTS = "// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。\n"

func main() {
	browserDir := flag.Bool("browser-dir", false, "仅导出未打包的本机浏览器扩展到 tmp/browser-extension")
	check := flag.Bool("check", false, "只校验产物是否与源文件一致，不写文件")
	sourcemap := flag.Bool("sourcemap", false, "同时生成本地调试用 sourcemap（不入库，-check 不校验）")
	flag.Parse()

	root, err := repoRoot()
	if err != nil {
		fail(err)
	}
	if *browserDir {
		if *check || *sourcemap {
			fail(fmt.Errorf("-browser-dir 不能与其他模式一起使用"))
		}
		if err := writeBrowserDir(root); err != nil {
			fail(err)
		}
		return
	}
	files, err := buildAll(root)
	if err != nil {
		fail(err)
	}
	if *sourcemap && !*check {
		if _, err := buildEditorSourcemap(root); err != nil {
			fail(err)
		}
		fmt.Println("已生成 internal/templates/static/js/editor-app/bundle.min.js.map（本地调试用，不入库）")
	}

	if *check {
		drift := 0
		for _, f := range files {
			old, rerr := os.ReadFile(filepath.Join(root, f.rel))
			if rerr != nil {
				fmt.Fprintf(os.Stderr, "✗ 缺少产物：%s（运行 go run ./cmd/assetbuild）\n", f.rel)
				drift++
				continue
			}
			if !bytes.Equal(old, f.data) {
				fmt.Fprintf(os.Stderr, "✗ 产物已过期：%s（旧 %d B / 新 %d B，运行 go run ./cmd/assetbuild）\n", f.rel, len(old), len(f.data))
				drift++
			}
		}
		// 源文件已删或已低于阈值的旧 .gz 同样算漂移：只报告，不在这里删文件。
		stale, serr := stalePrecompressedFiles(root, keepSet(files))
		if serr != nil {
			fail(serr)
		}
		for _, rel := range stale {
			fmt.Fprintf(os.Stderr, "✗ 残留预压缩产物：%s（源文件已不可预压缩，运行 go run ./cmd/assetbuild 清理）\n", rel)
			drift++
		}
		// .ts 源已删、转译产物还在：它已经无人认领，却仍会被 /static 与 bundle 读到。
		orphan, oerr := staleTranspiledJS(root, keepSet(files))
		if oerr != nil {
			fail(oerr)
		}
		for _, rel := range orphan {
			fmt.Fprintf(os.Stderr, "✗ 残留转译产物：%s（对应的 .ts 源已删除，运行 go run ./cmd/assetbuild 清理）\n", rel)
			drift++
		}
		if err := checkGitignoreBlock(root, files); err != nil {
			fmt.Fprintf(os.Stderr, "✗ %v\n", err)
			drift++
		}
		if drift > 0 {
			os.Exit(1)
		}
		fmt.Printf("✓ 资产产物与源文件一致（%d 个）\n", len(files))
		return
	}

	stale, err := stalePrecompressedFiles(root, keepSet(files))
	if err != nil {
		fail(err)
	}
	for _, rel := range stale {
		if err := os.Remove(filepath.Join(root, rel)); err != nil && !os.IsNotExist(err) {
			fail(err)
		}
		fmt.Printf("%-72s 已清理（源文件不再可预压缩）\n", rel)
	}

	orphan, err := staleTranspiledJS(root, keepSet(files))
	if err != nil {
		fail(err)
	}
	for _, rel := range orphan {
		if err := os.Remove(filepath.Join(root, rel)); err != nil && !os.IsNotExist(err) {
			fail(err)
		}
		fmt.Printf("%-72s 已清理（对应的 .ts 源已删除）\n", rel)
	}

	for _, f := range files {
		path := filepath.Join(root, f.rel)
		if old, rerr := os.ReadFile(path); rerr == nil && bytes.Equal(old, f.data) {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			fail(err)
		}
		if err := os.WriteFile(path, f.data, 0o644); err != nil {
			fail(err)
		}
		fmt.Printf("%-72s %8d B\n", f.rel, len(f.data))
	}
	if err := writeGitignoreBlock(root, files); err != nil {
		fail(err)
	}
}

const (
	gitignoreBegin = "# BEGIN assetbuild (由 go run ./cmd/assetbuild 自动维护，请勿手改)"
	gitignoreEnd   = "# END assetbuild"
)

func renderGitignoreBlock(files []generated) string {
	rels := make([]string, 0, len(files))
	for _, f := range files {
		if f.rel == staticEmbedManifestRel || f.rel == uiCSSIndexRel {
			continue
		}
		rels = append(rels, "/"+filepath.ToSlash(f.rel))
	}
	sort.Strings(rels)
	var b strings.Builder
	b.WriteString(gitignoreBegin + "\n")
	for _, r := range rels {
		b.WriteString(r + "\n")
	}
	b.WriteString(gitignoreEnd)
	return b.String()
}

func checkGitignoreBlock(root string, files []generated) error {
	p := filepath.Join(root, ".gitignore")
	raw, err := os.ReadFile(p)
	if err != nil {
		return fmt.Errorf("读取 .gitignore 失败: %w", err)
	}
	want := renderGitignoreBlock(files)
	s := string(raw)
	bi := strings.Index(s, gitignoreBegin)
	ei := strings.Index(s, gitignoreEnd)
	if bi < 0 || ei < 0 || ei < bi {
		return fmt.Errorf(".gitignore 缺少 assetbuild 受管区块（运行 go run ./cmd/assetbuild）")
	}
	got := s[bi : ei+len(gitignoreEnd)]
	if got != want {
		return fmt.Errorf(".gitignore 的 assetbuild 受管区块已过期（运行 go run ./cmd/assetbuild）")
	}
	return nil
}

func writeGitignoreBlock(root string, files []generated) error {
	p := filepath.Join(root, ".gitignore")
	oldBytes, err := os.ReadFile(p)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	want := renderGitignoreBlock(files)
	s := string(oldBytes)
	bi := strings.Index(s, gitignoreBegin)
	ei := strings.Index(s, gitignoreEnd)
	var next string
	if bi >= 0 && ei >= bi {
		next = s[:bi] + want + s[ei+len(gitignoreEnd):]
	} else {
		if s != "" && !strings.HasSuffix(s, "\n") {
			s += "\n"
		}
		if s != "" {
			s += "\n"
		}
		next = s + want + "\n"
	}
	if next == string(oldBytes) {
		return nil
	}
	return os.WriteFile(p, []byte(next), 0o644)
}

func buildAll(root string) ([]generated, error) {
	out := make([]generated, 0, 16)
	extension, err := buildBrowserArchive(root)
	if err != nil {
		return nil, err
	}
	out = append(out, extension)

	transpiled, overlay, err := buildTranspiledTS(root)
	if err != nil {
		return nil, err
	}
	out = append(out, transpiled...)

	// 打包必须吃本次转译结果：磁盘上的 .js 还是上一版，直接用会让 bundle
	// 落后一个版本 —— 与预压缩踩过的是同一个坑。
	bundle, err := buildEditorBundle(root, overlay)
	if err != nil {
		return nil, err
	}
	out = append(out, generated{rel: editorBundleRel, data: append([]byte(markerJS), bundle...)})

	for _, entry := range []struct{ src, out string }{
		{adminUIEntryRel, adminUIBundleRel},
		{homeEntryRel, homeBundleRel},
		{trackEntryRel, trackBundleRel},
	} {
		js, err := buildInlineBundle(root, entry.src, true)
		if err != nil {
			return nil, err
		}
		out = append(out, generated{rel: entry.out, data: append([]byte(markerJS), js...)})
	}

	iconsJS, err := buildInlineBundle(root, iconsEntryRel, false)
	if err != nil {
		return nil, err
	}
	out = append(out, generated{rel: iconsOutRel, data: append([]byte(markerTS), iconsJS...)})

	bridgeJS, err := buildBridgeBundle(root)
	if err != nil {
		return nil, err
	}
	out = append(out, generated{rel: bridgeOutRel, data: append([]byte(markerJS), bridgeJS...)})

	m := minify.New()
	m.AddFunc("text/css", css.Minify)
	m.AddFunc("application/javascript", js.Minify)

	trixSrc, err := os.ReadFile(filepath.Join(root, trixScriptRel))
	if err != nil {
		return nil, fmt.Errorf("读取 %s: %w", trixScriptRel, err)
	}
	trix, err := m.Bytes("application/javascript", trixSrc)
	if err != nil {
		return nil, fmt.Errorf("压缩 %s: %w", trixScriptRel, err)
	}
	// Trix 的版权头不是 /*! 形式，压缩器会删掉；显式从源文件保留。
	trixOut := append([]byte(markerJS), leadingComment(trixSrc)...)
	trixOut = append(trixOut, trix...)
	out = append(out, generated{rel: trixScriptOut, data: trixOut})

	theme, err := minifyFile(m, root, themeCSSRel, "text/css")
	if err != nil {
		return nil, err
	}
	out = append(out, generated{rel: themeCSSOut, data: append([]byte(markerCSS), theme...)})

	uiCSSBytes, index, err := buildUICSS(root)
	if err != nil {
		return nil, err
	}
	out = append(out, generated{rel: uiCSSRel, data: uiCSSBytes}, generated{rel: uiCSSIndexRel, data: index})

	// 压缩器会原地改写部分声明，保留与分片索引一致的预览源码。
	uiCSS, err := m.Bytes("text/css", bytes.Clone(uiCSSBytes))
	if err != nil {
		return nil, fmt.Errorf("压缩 %s: %w", uiCSSRel, err)
	}
	out = append(out, generated{rel: uiCSSOut, data: append([]byte(markerCSS), uiCSS...)})

	// 预压缩必须基于**本次生成的产物**，否则会拿磁盘上的旧 min.css 去压，
	// 生成出来的 .gz 与写盘后的源永远差一个版本。
	fresh := make(map[string][]byte, len(out))
	for _, f := range out {
		fresh[f.rel] = f.data
	}
	precompressed, err := buildPrecompressed(root, fresh)
	if err != nil {
		return nil, err
	}
	manifest, err := renderStaticEmbedManifest(root, fresh)
	if err != nil {
		return nil, err
	}
	out = append(out, generated{rel: staticEmbedManifestRel, data: manifest})
	return append(out, precompressed...), nil
}

const staticEmbedManifestRel = "internal/templates/static_embed_manifest.go"

// renderStaticEmbedManifest 生成 internal/templates 静态资产的显式嵌入清单：
// 排除 *.test.cjs、*-test-env.cjs 与 *.map，避免测试辅助文件与 sourcemap 进入生产二进制。
func renderStaticEmbedManifest(root string, fresh map[string][]byte) ([]byte, error) {
	files, err := staticFiles(root, fresh)
	if err != nil {
		return nil, err
	}
	paths := make([]string, 0, len(files))
	for _, f := range files {
		if !strings.HasPrefix(f.repoRel, "internal/templates/static/") {
			continue
		}
		if strings.HasSuffix(f.repoRel, ".test.cjs") || strings.HasSuffix(f.repoRel, "-test-env.cjs") ||
			strings.HasSuffix(f.repoRel, ".map") || strings.HasSuffix(f.repoRel, ".gz") ||
			strings.HasSuffix(f.repoRel, ".br") || strings.HasSuffix(f.repoRel, "_test.go") {
			continue
		}
		paths = append(paths, strings.TrimPrefix(f.repoRel, "internal/templates/"))
	}
	sort.Strings(paths)
	var b strings.Builder
	b.WriteString("// 由 go run ./cmd/assetbuild 生成；请勿手改。\n")
	b.WriteString("// 显式清单排除 *.test.cjs、*-test-env.cjs 与 *.map 进入生产二进制。\n")
	b.WriteString("package templates\n\nimport \"embed\"\n\n")
	for i := 0; i < len(paths); i += 8 {
		end := i + 8
		if end > len(paths) {
			end = len(paths)
		}
		b.WriteString("//go:embed " + strings.Join(paths[i:end], " ") + "\n")
	}
	b.WriteString("var staticAssetsFS embed.FS\n")
	return []byte(b.String()), nil
}

// buildUICSS 按文件名顺序把 pkg/view/ui/src/css/*.css 合成为 ui.css：
// - 00-head.css 保留首字节文件头注释（供预览态标识识别），其规则包入 @layer base；
// - 按职责分别包入 @layer base / @layer components / @layer utilities，块内规则保持 0 缩进。
func buildUICSS(root string) ([]byte, []byte, error) {
	dir := filepath.Join(root, uiCSSSrcDir)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, nil, fmt.Errorf("读取 %s: %w", uiCSSSrcDir, err)
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".css") {
			continue
		}
		names = append(names, e.Name())
	}
	sort.Strings(names)
	if len(names) == 0 {
		return nil, nil, fmt.Errorf("%s 下没有找到分段 CSS 源", uiCSSSrcDir)
	}
	var b, index strings.Builder
	index.WriteString("// Code generated by go run ./cmd/assetbuild; DO NOT EDIT.\n\npackage builder\n\n")
	index.WriteString("var uiCSSIndex = [...]struct { id string; end int }{\n")
	seen := make(map[string]bool)
	for _, name := range names {
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return nil, nil, fmt.Errorf("读取 %s/%s: %w", uiCSSSrcDir, name, err)
		}
		id := strings.TrimSuffix(name, ".css")
		if len(id) > 3 && id[0] >= '0' && id[0] <= '9' && id[1] >= '0' && id[1] <= '9' && id[2] == '-' {
			id = id[3:]
		}
		if id == "" || seen[id] {
			return nil, nil, fmt.Errorf("公共样式分片名为空或重复: %s", name)
		}
		seen[id] = true
		layer := uiSectionLayer(id)
		src := string(raw)
		if id == "head" {
			// 首段文件头注释留在 @layer 外，保证预览态识别 /* ui.css — */ 且不破坏首字节注释。
			if end := strings.Index(src, "*/"); strings.HasPrefix(src, "/*") && end >= 0 {
				headEnd := end + 2
				for headEnd < len(src) && (src[headEnd] == '\n' || src[headEnd] == '\r') {
					headEnd++
				}
				b.WriteString(src[:headEnd])
				src = src[headEnd:]
			}
		}
		writeLayeredBlock(&b, layer, src)
		fmt.Fprintf(&index, "{%q,%d},\n", id, b.Len())
	}
	data := []byte(b.String())
	fmt.Fprintf(&index, "}\n\nconst uiCSSDigest = %q\n", fmt.Sprintf("%x", sha256.Sum256(data)))
	table, err := format.Source([]byte(index.String()))
	if err != nil {
		return nil, nil, fmt.Errorf("生成公共样式索引: %w", err)
	}
	return data, table, nil
}

func uiSectionLayer(id string) string {
	switch id {
	case "head", "base-doc", "tokens":
		return "base"
	case "utilities":
		return "utilities"
	default:
		return "components"
	}
}

func writeLayeredBlock(b *strings.Builder, layer, body string) {
	b.WriteString("@layer ")
	b.WriteString(layer)
	b.WriteString(" {\n")
	b.WriteString(body)
	if !strings.HasSuffix(body, "\n") {
		b.WriteByte('\n')
	}
	b.WriteString("}\n")
}

// buildTranspiledTS 把 tsTrees 里的每个 .ts 逐文件转译成同名 .js。
//
// 逐文件而不是打包：这些模块在浏览器里由相对路径互相 import，打包会破坏
// 开发态逐模块调试（/static/js/editor/*.js 是要能单独打开断点的）。
// 类型在转译时被擦除，不产生运行时开销；同一输入两次输出字节相同。
//
// 第二个返回值是「构建期覆盖层」：逻辑键 → 本次转译出的 JS 字节。
// 同一次运行的后续步骤（打包）必须读它，不能回头读磁盘上的旧产物。
func buildTranspiledTS(root string) ([]generated, map[string][]byte, error) {
	var out []generated
	overlay := map[string][]byte{}
	for _, tree := range staticasset.Trees {
		srcBase := filepath.Join(root, tree.Src)
		if _, err := os.Stat(srcBase); err != nil {
			continue
		}
		err := filepath.WalkDir(srcBase, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !strings.HasSuffix(d.Name(), ".ts") || strings.HasSuffix(d.Name(), ".d.ts") {
				return nil
			}
			rel, rerr := filepath.Rel(srcBase, p)
			if rerr != nil {
				return rerr
			}
			for _, skip := range tree.Exclude {
				if strings.HasPrefix(filepath.ToSlash(rel), skip+"/") {
					return nil
				}
			}
			// 打包入口不走逐文件转译：它的产物由 buildInlineBundle 单独生成，
			// 在这里再转一份会得到两个 icons.js。
			for _, bundled := range tree.BundleFiles {
				if filepath.ToSlash(rel) == bundled {
					return nil
				}
			}
			raw, rerr := os.ReadFile(p)
			if rerr != nil {
				return fmt.Errorf("读取 %s: %w", p, rerr)
			}
			// 经典全局脚本（enhance.ts 的 runSiteEnhancements 被生成代码按名调用）与
			// 内联增强脚本（按 block.Fns 原名拼进 runSiteEnhancements）不能改标识符名。
			// 画布桥脚本（js/workbench）保留标识符：它是预览 iframe 的外链脚本，
			// 桥接契约的符号名（bridgeText / WB_SKY_PREFIX / syncNodeStyles）同时被
			// 源码级门禁与浏览器夹具按名断言。
			preserveGlobals := strings.HasPrefix(tree.Key, "inline/") ||
				(tree.Key == "js" && filepath.ToSlash(rel) == "enhance.ts") ||
				tree.Key == "js/workbench"
			res := api.Transform(string(raw), api.TransformOptions{
				Loader:            api.LoaderTS,
				Format:            api.FormatESModule,
				Target:            api.ES2022,
				Charset:           api.CharsetUTF8,
				Sourcemap:         api.SourceMapNone,
				Sourcefile:        filepath.ToSlash(filepath.Join(tree.Key, rel)),
				MinifyWhitespace:  true,
				MinifySyntax:      true,
				MinifyIdentifiers: !preserveGlobals,
				// 浏览器直接加载这份产物：不允许注释/调试信息混进来。
				LegalComments: api.LegalCommentsNone,
			})
			if len(res.Errors) > 0 {
				return fmt.Errorf("转译 %s: %s", p, res.Errors[0].Text)
			}
			relOut := tree.ProductPath(rel)
			data := append([]byte(markerTS), res.Code...)
			out = append(out, generated{rel: relOut, data: data})
			// 打包侧的临时目录按 /static 逻辑键布局，键去掉属主前缀。
			overlay[path.Join(tree.Key, strings.TrimSuffix(rel, ".ts")+".js")] = res.Code
			return nil
		})
		if err != nil {
			return nil, nil, err
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].rel < out[j].rel })
	return out, overlay, nil
}

func isTranspiledJS(path string) (bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer f.Close()
	head := make([]byte, len(markerTS))
	n, err := io.ReadFull(f, head)
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return false, err
	}
	return string(head[:n]) == markerTS, nil
}

// staleTranspiledJS 返回本工具生成、但已无对应 .ts 源的产物。
//
// 判定靠首行 markerTS，不靠「.js 是否在 tsTrees 下」：同目录里还有手写 JS
// （methods/* 尚未迁移），按目录删会连手写文件一起删掉。
func staleTranspiledJS(root string, keep map[string]bool) (stale []string, err error) {
	for _, tree := range staticasset.Trees {
		base := filepath.Join(root, tree.Out)
		if _, serr := os.Stat(base); serr != nil {
			continue
		}
		werr := filepath.WalkDir(base, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(d.Name(), ".js") {
				return err
			}
			rel, rerr := filepath.Rel(root, p)
			if rerr != nil {
				return rerr
			}
			rel = filepath.ToSlash(rel)
			if keep[rel] {
				return nil
			}
			generated, err := isTranspiledJS(p)
			if err != nil {
				return err
			}
			if generated {
				stale = append(stale, rel)
			}
			return nil
		})
		if werr != nil {
			return nil, fmt.Errorf("遍历转译产物 %s: %w", tree.Out, werr)
		}
	}
	sort.Strings(stale)
	return stale, nil
}

// buildPrecompressed 为 /static 的可压缩资产生成确定性 .gz。
//
// 与运行时 gzip 输出等价（load 后再按同一 Accept-Encoding 触发），区别只在压一次：
// 小文件不生成，让运行时保持原逻辑。已存在的 .gz 若原生文件已删除，会被清掉，
// 避免 /static 上残留无人认领的旧压缩版本。
func buildPrecompressed(root string, fresh map[string][]byte) ([]generated, error) {
	files, err := staticFiles(root, fresh)
	if err != nil {
		return nil, err
	}
	out := make([]generated, 0, len(files))
	seen := make(map[string]bool, len(files))
	for _, f := range files {
		// 本次刚生成的产物优先：磁盘上可能还是上一个版本。
		data, fromMemory := fresh[f.repoRel]
		if !fromMemory {
			var rerr error
			if data, rerr = os.ReadFile(f.abs); rerr != nil {
				return nil, fmt.Errorf("读取 %s: %w", f.repoRel, rerr)
			}
		}
		if !publish.IsPrecompressible(f.logical, len(data)) || len(data) < precompressThreshold {
			continue
		}
		gz, err := publish.GzipDeterministic(data)
		if err != nil {
			return nil, err
		}
		key := f.repoRel + publish.PrecompressedSuffix
		out = append(out, generated{rel: key, data: gz})
		seen[key] = true
	}
	return out, nil
}

// stalePrecompressedFiles 返回应被清理的旧 .gz（源文件已删或已低于阈值）。
// 是否删除由调用方决定：-check 必须只读，不能顺手改工作区。
func stalePrecompressedFiles(root string, keep map[string]bool) (stale []string, err error) {
	return stalePrecompressed(root, keep)
}

// keepSet 返回本次产物应保留的仓库相对路径集合。
func keepSet(files []generated) map[string]bool {
	keep := make(map[string]bool, len(files))
	for _, f := range files {
		keep[f.rel] = true
	}
	return keep
}

// staticFile 是一条静态资产：logical 与 /static 逻辑键一致，repoRel 是仓库相对路径。
type staticFile struct {
	logical string
	repoRel string
	abs     string
}

// staticFiles 把三层源树映射成 /static 逻辑键；同键在编译期应已由复合 FS 拒绝，
// 这里出现重复同样报错，不做静默覆盖。
func staticFiles(root string, fresh map[string][]byte) ([]staticFile, error) {
	out := make([]staticFile, 0, 256)
	seen := map[string]string{}
	seenRepo := map[string]bool{}
	for _, tree := range staticRoots {
		base := filepath.Join(root, tree)
		if _, err := os.Stat(base); os.IsNotExist(err) {
			continue
		}
		err := filepath.WalkDir(base, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			// .gz 是产物；.map 是本地调试产物（不入库、不预压缩）。
			if d.IsDir() || strings.HasSuffix(d.Name(), ".gz") || strings.HasSuffix(d.Name(), ".map") {
				return nil
			}
			rel, rerr := filepath.Rel(base, p)
			if rerr != nil {
				return rerr
			}
			logical := filepath.ToSlash(rel)
			repoRel, rerr := filepath.Rel(root, p)
			if rerr != nil {
				return rerr
			}
			slashRepo := filepath.ToSlash(repoRel)
			// 迁移源文件时，旧转译产物仍在磁盘上，但不应进入本轮清单或预压缩。
			if _, ok := fresh[slashRepo]; !ok && strings.HasSuffix(logical, ".js") {
				obsolete, err := isTranspiledJS(p)
				if err != nil {
					return err
				}
				if obsolete {
					return nil
				}
			}
			if prev, dup := seen[logical]; dup && prev != p {
				return fmt.Errorf("静态资产逻辑键重复：%s（%s 与 %s）", logical, prev, p)
			}
			seen[logical] = p
			seenRepo[slashRepo] = true
			out = append(out, staticFile{logical: logical, repoRel: slashRepo, abs: p})
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("遍历静态资产 %s: %w", tree, err)
		}
	}
	// 干净检出下磁盘尚未存在刚转译/打包出的文件：直接把内存里的 fresh 产物纳入预压缩候选，
	// 确保一次运行即可产出完整的 .js/.css + .gz，不依赖跑两遍。
	for repoRel := range fresh {
		if seenRepo[repoRel] || strings.HasSuffix(repoRel, ".gz") || strings.HasSuffix(repoRel, ".map") {
			continue
		}
		for _, tree := range staticRoots {
			prefix := tree + "/"
			if !strings.HasPrefix(repoRel, prefix) {
				continue
			}
			logical := strings.TrimPrefix(repoRel, prefix)
			abs := filepath.Join(root, filepath.FromSlash(repoRel))
			if prev, dup := seen[logical]; dup && prev != abs {
				return nil, fmt.Errorf("静态资产逻辑键重复：%s（%s 与 %s）", logical, prev, abs)
			}
			seen[logical] = abs
			seenRepo[repoRel] = true
			out = append(out, staticFile{logical: logical, repoRel: repoRel, abs: abs})
			break
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].repoRel < out[j].repoRel })
	return out, nil
}

func stalePrecompressed(root string, keep map[string]bool) (stale []string, err error) {
	for _, tree := range staticRoots {
		base := filepath.Join(root, tree)
		werr := filepath.WalkDir(base, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(d.Name(), ".gz") {
				return err
			}
			repoRel, rerr := filepath.Rel(root, p)
			if rerr != nil {
				return rerr
			}
			if !keep[filepath.ToSlash(repoRel)] {
				stale = append(stale, filepath.ToSlash(repoRel))
			}
			return nil
		})
		if werr != nil {
			return nil, fmt.Errorf("遍历预压缩产物 %s: %w", tree, werr)
		}
	}
	sort.Strings(stale)
	return stale, nil
}

// extractInlineSourcemap 拆出 esbuild inline map：返回去掉 sourceMappingURL 的 js 与 map 字节。
func extractInlineSourcemap(out []byte) (js, m []byte, ok bool) {
	const marker = "//# sourceMappingURL=data:application/json;base64,"
	idx := bytes.LastIndex(out, []byte(marker))
	if idx < 0 {
		return nil, nil, false
	}
	line := out[idx+len(marker):]
	if end := bytes.IndexByte(line, '\n'); end >= 0 {
		line = line[:end]
	}
	decoded, err := base64.StdEncoding.DecodeString(string(bytes.TrimSpace(line)))
	if err != nil {
		return nil, nil, false
	}
	js = bytes.TrimRight(out[:idx], "\n")
	return js, decoded, true
}

// buildEditorBundle 把应用宿主与编辑器工具两个源树合并到临时目录后打包。
// 运行时两条源由复合 FS 拼成 /static/js/{editor-app,editor}/，构建期用同一布局即可。
func buildEditorBundle(root string, overlay map[string][]byte) ([]byte, error) {
	res := editorBuild(root, api.SourceMapNone, overlay)
	if len(res.Errors) > 0 {
		for _, e := range res.Errors {
			fmt.Fprintf(os.Stderr, "esbuild: %s\n", e.Text)
		}
		return nil, fmt.Errorf("编辑器打包失败")
	}
	if len(res.OutputFiles) != 1 {
		return nil, fmt.Errorf("编辑器打包应只有 1 个产物，实际 %d", len(res.OutputFiles))
	}
	return res.OutputFiles[0].Contents, nil
}

// buildBridgeBundle 打包画布桥脚本（含几何模块）。桥脚本 import 编辑器 TS 源时写
// 的是 `.js` 扩展（与编辑器 bundle 的转译产物一致），这里用 resolve 插件把
// 不存在的 `.js` 映射到同名 `.ts` 源；不压缩标识符，保留桥接契约与门禁断言的符号名。
func buildBridgeBundle(root string) ([]byte, error) {
	tsImports := api.Plugin{
		Name: "ts-js-imports",
		Setup: func(build api.PluginBuild) {
			build.OnResolve(api.OnResolveOptions{Filter: `\.js$`}, func(args api.OnResolveArgs) (api.OnResolveResult, error) {
				if args.Path == "" {
					return api.OnResolveResult{}, nil
				}
				base := args.Path
				if !filepath.IsAbs(base) {
					base = filepath.Join(args.ResolveDir, base)
				}
				if _, err := os.Stat(base); err == nil {
					return api.OnResolveResult{}, nil
				}
				ts := strings.TrimSuffix(base, ".js") + ".ts"
				if _, err := os.Stat(ts); err == nil {
					return api.OnResolveResult{Path: ts}, nil
				}
				return api.OnResolveResult{}, nil
			})
		},
	}
	res := api.Build(api.BuildOptions{
		EntryPoints:      []string{filepath.Join(root, bridgeEntryRel)},
		AbsWorkingDir:    root,
		Bundle:           true,
		Format:           api.FormatIIFE,
		Platform:         api.PlatformBrowser,
		Target:           api.ES2022,
		Charset:          api.CharsetUTF8,
		LegalComments:    api.LegalCommentsNone,
		Write:            false,
		LogLevel:         api.LogLevelWarning,
		MinifyWhitespace: true,
		MinifySyntax:     true,
		Plugins:          []api.Plugin{tsImports},
	})
	if len(res.Errors) > 0 {
		for _, e := range res.Errors {
			fmt.Fprintf(os.Stderr, "esbuild: %s\n", e.Text)
		}
		return nil, fmt.Errorf("打包画布桥脚本失败")
	}
	if len(res.OutputFiles) != 1 {
		return nil, fmt.Errorf("画布桥脚本应只有 1 个产物，实际 %d", len(res.OutputFiles))
	}
	return res.OutputFiles[0].Contents, nil
}

// buildInlineBundle 把一个 TS 入口及其静态 import 打成一个经典脚本。
//
// 用途：源是多文件 ESM（行为 + 生成的数据模块），而浏览器只能加载一个
// 经典 <script>。Format 用 IIFE 而不是 ESM —— 这类脚本靠 window 挂全局，
// 不是模块。后台入口压缩，图标数据包沿用原生成方式。
func buildInlineBundle(root, entryRel string, minify bool) ([]byte, error) {
	// 访客脚本不依赖函数名。保留本地打包的 web-vitals 来源与许可声明。
	legal := api.LegalCommentsNone
	if entryRel == trackEntryRel {
		legal = api.LegalCommentsInline
	}
	res := api.Build(api.BuildOptions{
		EntryPoints:       []string{filepath.Join(root, entryRel)},
		MinifyWhitespace:  minify,
		MinifySyntax:      minify,
		MinifyIdentifiers: minify,
		KeepNames:         minify && entryRel != trackEntryRel,
		AbsWorkingDir:     root,
		Bundle:            true,
		Format:            api.FormatIIFE,
		Platform:          api.PlatformBrowser,
		Target:            api.ES2022,
		Charset:           api.CharsetUTF8,
		LegalComments:     legal,
		Write:             false,
		LogLevel:          api.LogLevelWarning,
	})
	if len(res.Errors) > 0 {
		for _, e := range res.Errors {
			fmt.Fprintf(os.Stderr, "esbuild: %s\n", e.Text)
		}
		return nil, fmt.Errorf("打包 %s 失败", entryRel)
	}
	if len(res.OutputFiles) != 1 {
		return nil, fmt.Errorf("%s 打包应只有 1 个产物，实际 %d", entryRel, len(res.OutputFiles))
	}
	return res.OutputFiles[0].Contents, nil
}

// buildEditorSourcemap 生成仅供本地调试的 sourcemap；不入库、不参与 -check。
//
// 用 inline 产出后自己拆出 map：esbuild 的外部 map 模式要求先有 output path，
// 而这里为了确定性一直用内存产出。map 里的 source 以临时目录为基准，只用于在
// 浏览器里看到原始文件与行号，不承诺跨机器可复现。
func buildEditorSourcemap(root string) (string, error) {
	// sourcemap 只用于本地调试，转译覆盖层在这里不重要：调用方已先跑过一次
	// 完整生成，磁盘上的 .js 就是本次结果。
	_, overlay, err := buildTranspiledTS(root)
	if err != nil {
		return "", err
	}
	res := editorBuild(root, api.SourceMapInline, overlay)
	if len(res.Errors) > 0 {
		for _, e := range res.Errors {
			fmt.Fprintf(os.Stderr, "esbuild: %s\n", e.Text)
		}
		return "", fmt.Errorf("编辑器 sourcemap 打包失败")
	}
	if len(res.OutputFiles) != 1 {
		return "", fmt.Errorf("sourcemap 打包应只有 1 个产物，实际 %d 个", len(res.OutputFiles))
	}
	js, m, ok := extractInlineSourcemap(res.OutputFiles[0].Contents)
	if !ok {
		return "", fmt.Errorf("产物里没有内联 sourcemap")
	}
	target := filepath.Join(root, editorBundleRel+".map")
	if err := os.WriteFile(target, m, 0o644); err != nil {
		return "", err
	}
	// 本地调试用的 js 也指向 map；它同样不入库。
	if err := os.WriteFile(filepath.Join(root, editorBundleRel), append(js, []byte("\n//# sourceMappingURL=bundle.min.js.map\n")...), 0o644); err != nil {
		return "", err
	}
	return target, nil
}

// editorBuild 把两棵源树合并到临时目录后打包；sourcemap 只在本地调试时开启。
//
// overlay 是本次转译产出的 JS（逻辑键 → 字节），在复制之后覆盖临时目录里的同名
// 文件：磁盘上那份是上一版的产物，直接打进去会让 bundle 落后一个版本。
func editorBuild(root string, sourcemap api.SourceMap, overlay map[string][]byte) api.BuildResult {
	tmp, err := os.MkdirTemp("", "assetbuild-editor-*")
	if err != nil {
		return api.BuildResult{Errors: []api.Message{{Text: err.Error()}}}
	}
	defer os.RemoveAll(tmp)

	trees := []struct{ from, to string }{
		{filepath.Join(root, "internal/templates/static/js/editor-app"), filepath.Join(tmp, "js/editor-app")},
		{filepath.Join(root, "pkg/builder/editor/assets/js/editor"), filepath.Join(tmp, "js/editor")},
	}
	for _, t := range trees {
		if err := copyTree(t.from, t.to); err != nil {
			return api.BuildResult{Errors: []api.Message{{Text: err.Error()}}}
		}
	}
	for key, data := range overlay {
		target := filepath.Join(tmp, filepath.FromSlash(key))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return api.BuildResult{Errors: []api.Message{{Text: err.Error()}}}
		}
		if err := os.WriteFile(target, data, 0o644); err != nil {
			return api.BuildResult{Errors: []api.Message{{Text: err.Error()}}}
		}
	}

	res := api.Build(api.BuildOptions{
		EntryPoints:       []string{filepath.Join(tmp, "js/editor-app/index.js")},
		AbsWorkingDir:     tmp,
		Bundle:            true,
		MinifyWhitespace:  true,
		MinifySyntax:      true,
		MinifyIdentifiers: true,
		Format:            api.FormatESModule,
		Platform:          api.PlatformBrowser,
		Target:            api.ES2020,
		Charset:           api.CharsetUTF8,
		LegalComments:     api.LegalCommentsNone,
		Sourcemap:         sourcemap,
		Write:             false,
		LogLevel:          api.LogLevelWarning,
	})
	return res
}

func minifyFile(m *minify.M, root, rel, kind string) ([]byte, error) {
	src, err := os.ReadFile(filepath.Join(root, rel))
	if err != nil {
		return nil, fmt.Errorf("读取 %s: %w", rel, err)
	}
	out, err := m.Bytes(kind, src)
	if err != nil {
		return nil, fmt.Errorf("压缩 %s: %w", rel, err)
	}
	return out, nil
}

// leadingComment 取源文件开头的 /* ... */ 注释（Trix 的版权头）。
func leadingComment(src []byte) []byte {
	if !bytes.HasPrefix(src, []byte("/*")) {
		return nil
	}
	end := bytes.Index(src, []byte("*/"))
	if end < 0 {
		return nil
	}
	return append(append([]byte{}, src[:end+2]...), '\n')
}

func copyTree(from, to string) error {
	return filepath.Walk(from, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, rerr := filepath.Rel(from, path)
		if rerr != nil {
			return rerr
		}
		target := filepath.Join(to, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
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
	fmt.Fprintf(os.Stderr, "assetbuild: %v\n", err)
	os.Exit(1)
}
