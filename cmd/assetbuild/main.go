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
	"encoding/base64"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/evanw/esbuild/pkg/api"
	"github.com/tdewolff/minify/v2"
	"github.com/tdewolff/minify/v2/css"
	"github.com/tdewolff/minify/v2/js"

	"go_wp/pkg/publish"
)

// staticRoots 是 /static 复合资产的源树；预压缩覆盖的正是这一份。
var staticRoots = []string{
	"pkg/view/ui/assets",
	"pkg/builder/editor/assets",
	"internal/templates/static",
}

const (
	editorBundleRel = "internal/templates/static/js/editor-app/bundle.min.js"
	trixScriptRel   = "internal/templates/static/vendor/trix/trix.umd.js"
	trixScriptOut   = "internal/templates/static/vendor/trix/trix.umd.min.js"
	themeCSSRel     = "pkg/view/ui/assets/css/theme.css"
	themeCSSOut     = "pkg/view/ui/assets/css/theme.min.css"
	uiCSSRel        = "pkg/view/ui/assets/css/ui.css"
	uiCSSOut        = "pkg/view/ui/assets/css/ui.min.css"

	markerJS  = "// 由 go run ./cmd/assetbuild 生成；请修改源文件后重新生成。\n"
	markerCSS = "/* 由 go run ./cmd/assetbuild 生成；请修改源文件后重新生成。 */\n"

	// 小于该体积的静态文件预压缩收益不足，保留运行时 gzip。
	precompressThreshold = 4096
)

type generated struct {
	rel  string
	data []byte
}

func main() {
	check := flag.Bool("check", false, "只校验产物是否与源文件一致，不写文件")
	sourcemap := flag.Bool("sourcemap", false, "同时生成本地调试用 sourcemap（不入库，-check 不校验）")
	flag.Parse()

	root, err := repoRoot()
	if err != nil {
		fail(err)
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

	for _, f := range files {
		path := filepath.Join(root, f.rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			fail(err)
		}
		if err := os.WriteFile(path, f.data, 0o644); err != nil {
			fail(err)
		}
		fmt.Printf("%-72s %8d B\n", f.rel, len(f.data))
	}
}

func buildAll(root string) ([]generated, error) {
	out := make([]generated, 0, 5)

	bundle, err := buildEditorBundle(root)
	if err != nil {
		return nil, err
	}
	out = append(out, generated{rel: editorBundleRel, data: append([]byte(markerJS), bundle...)})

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

	uiCSS, err := minifyFile(m, root, uiCSSRel, "text/css")
	if err != nil {
		return nil, err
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
	return append(out, precompressed...), nil
}

// buildPrecompressed 为 /static 的可压缩资产生成确定性 .gz。
//
// 与运行时 gzip 输出等价（load 后再按同一 Accept-Encoding 触发），区别只在压一次：
// 小文件不生成，让运行时保持原逻辑。已存在的 .gz 若原生文件已删除，会被清掉，
// 避免 /static 上残留无人认领的旧压缩版本。
func buildPrecompressed(root string, fresh map[string][]byte) ([]generated, error) {
	files, err := staticFiles(root)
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
func staticFiles(root string) ([]staticFile, error) {
	out := make([]staticFile, 0, 256)
	seen := map[string]string{}
	for _, tree := range staticRoots {
		base := filepath.Join(root, tree)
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
			if prev, dup := seen[logical]; dup && prev != p {
				return fmt.Errorf("静态资产逻辑键重复：%s（%s 与 %s）", logical, prev, p)
			}
			seen[logical] = p
			repoRel, rerr := filepath.Rel(root, p)
			if rerr != nil {
				return rerr
			}
			out = append(out, staticFile{logical: logical, repoRel: filepath.ToSlash(repoRel), abs: p})
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("遍历静态资产 %s: %w", tree, err)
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

func sizeOf(path string) int {
	info, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return int(info.Size())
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
func buildEditorBundle(root string) ([]byte, error) {
	res := editorBuild(root, api.SourceMapNone)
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

// buildEditorSourcemap 生成仅供本地调试的 sourcemap；不入库、不参与 -check。
//
// 用 inline 产出后自己拆出 map：esbuild 的外部 map 模式要求先有 output path，
// 而这里为了确定性一直用内存产出。map 里的 source 以临时目录为基准，只用于在
// 浏览器里看到原始文件与行号，不承诺跨机器可复现。
func buildEditorSourcemap(root string) (string, error) {
	res := editorBuild(root, api.SourceMapInline)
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
func editorBuild(root string, sourcemap api.SourceMap) api.BuildResult {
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
