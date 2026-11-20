// assetbuild 是构建期资产工具：把编辑器 ES 模块打成单文件，并压缩指定的静态 JS/CSS。
//
// 它只在开发/构建阶段运行，不进入服务进程，也不被 cmd/main.go import：
//   go run ./cmd/assetbuild          # 重新生成产物
//   go run ./cmd/assetbuild -check   # 校验仓库里的产物是否过期（门禁用）
//
// 源文件仍是唯一真源；产物提交进仓库是因为 go:embed 需要编译期存在。
// 产物必须确定性：同一输入生成相同字节，--check 与 CI 都依赖这一点。
package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/evanw/esbuild/pkg/api"
	"github.com/tdewolff/minify/v2"
	"github.com/tdewolff/minify/v2/css"
	"github.com/tdewolff/minify/v2/js"
)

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
)

type generated struct {
	rel  string
	data []byte
}

func main() {
	check := flag.Bool("check", false, "只校验产物是否与源文件一致，不写文件")
	flag.Parse()

	root, err := repoRoot()
	if err != nil {
		fail(err)
	}
	files, err := buildAll(root)
	if err != nil {
		fail(err)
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
		if drift > 0 {
			os.Exit(1)
		}
		fmt.Printf("✓ 资产产物与源文件一致（%d 个）\n", len(files))
		return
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
	out = append(out, generated{rel: themeCSSOut, data: append([]byte(markerCSS), theme...) })

	uiCSS, err := minifyFile(m, root, uiCSSRel, "text/css")
	if err != nil {
		return nil, err
	}
	out = append(out, generated{rel: uiCSSOut, data: append([]byte(markerCSS), uiCSS...) })

	return out, nil
}

// buildEditorBundle 把应用宿主与编辑器工具两个源树合并到临时目录后打包。
// 运行时两条源由复合 FS 拼成 /static/js/{editor-app,editor}/，构建期用同一布局即可。
func buildEditorBundle(root string) ([]byte, error) {
	tmp, err := os.MkdirTemp("", "assetbuild-editor-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)

	trees := []struct{ from, to string }{
		{filepath.Join(root, "internal/templates/static/js/editor-app"), filepath.Join(tmp, "js/editor-app")},
		{filepath.Join(root, "pkg/builder/editor/assets/js/editor"), filepath.Join(tmp, "js/editor")},
	}
	for _, t := range trees {
		if err := copyTree(t.from, t.to); err != nil {
			return nil, err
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
		Sourcemap:         api.SourceMapNone,
		Write:             false,
		LogLevel:          api.LogLevelWarning,
	})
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
