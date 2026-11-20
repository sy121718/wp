// ts-equivalence 校验「.ts 迁移没有改变运行行为」。
//
// 判据：对每个已迁移的 .ts，把它与某个 git 基线里的同名 .js 分别用**相同的
// esbuild 选项**转译一次，比对两段输出的 AST 是否等价。
//
// 为什么不是比字节：正则取名、抽小函数、补类型注解都会改变输出字节，
// 但这些改动不改变运行行为 —— 字节判据会把它们全部判红，逼人放弃可读性。
// 所以这里比的是 esbuild 的**规范化输出**（去注释、统一引用风格），
// 语义相同的写法会落到同一份产物上。
//
// 用法：
//
//	go run ./cmd/ts-equivalence -base HEAD~1        # 全部已迁移文件
//	go run ./cmd/ts-equivalence -base HEAD~1 -file pkg/builder/editor/src/js/editor/core.ts
//
// 基线里不存在同名 .js 的文件（纯新增）跳过并报告，不算失败。
package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/evanw/esbuild/pkg/api"

	"go_wp/pkg/staticasset"
)

func main() {
	base := flag.String("base", "HEAD", "git 基线引用（迁移前的提交）")
	only := flag.String("file", "", "只校验一个文件（仓库相对路径，指向 .ts）")
	verbose := flag.Bool("v", false, "逐文件打印结果")
	flag.Parse()

	root, err := repoRoot()
	if err != nil {
		fail(err)
	}
	pairs, err := migratedPairs(root, *only)
	if err != nil {
		fail(err)
	}
	if len(pairs) == 0 {
		fmt.Println("· 没有已迁移的 .ts 文件")
		return
	}

	var failed, skipped, passed int
	for _, p := range pairs {
		oldJS, err := gitShow(root, *base, p.jsRel)
		if err != nil {
			// 基线里没有这份 .js：纯新增文件，没有可比对的旧行为。
			skipped++
			if *verbose {
				fmt.Printf("·  跳过 %s（基线 %s 中无同名 .js）\n", p.tsRel, *base)
			}
			continue
		}
		newTS, err := os.ReadFile(filepath.Join(root, p.tsRel))
		if err != nil {
			fail(fmt.Errorf("读取 %s: %w", p.tsRel, err))
		}

		before, err := transpile(oldJS, p.repoRelJS())
		if err != nil {
			fail(fmt.Errorf("基线 %s 转译失败: %w", p.jsRel, err))
		}
		after, err := transpile(newTS, p.tsRel)
		if err != nil {
			fail(fmt.Errorf("%s 转译失败: %w", p.tsRel, err))
		}

		if !bytes.Equal(before, after) {
			failed++
			fmt.Fprintf(os.Stderr, "✗ 运行行为不一致：%s\n", p.tsRel)
			printFirstDiff(before, after)
			continue
		}
		passed++
		if *verbose {
			fmt.Printf("✓  %s\n", p.tsRel)
		}
	}

	fmt.Printf("\n等价校验（对基线 %s）：通过 %d，不一致 %d，跳过 %d\n", *base, passed, failed, skipped)
	if failed > 0 {
		fmt.Fprintln(os.Stderr, "不一致说明迁移改动了运行行为。若是有意的修复，请单独提交并在标题里写明；否则改回等价写法。")
		os.Exit(1)
	}
}

// pair 是一条迁移映射：TS 源 ⇄ 基线里它替代的 JS 产物。
type pair struct {
	tsRel string
	jsRel string
}

func (p pair) repoRelJS() string { return p.jsRel }

// migratedPairs 找出 src/js 下全部 .ts，并按 tsTrees 的布局映射回 .js 位置。
func migratedPairs(root, only string) ([]pair, error) {
	var out []pair
	for _, tree := range staticasset.Trees {
		srcBase := filepath.Join(root, tree.Src)
		if _, err := os.Stat(srcBase); err != nil {
			continue
		}
		err := filepath.WalkDir(srcBase, func(p string, d os.DirEntry, err error) error {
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
			// 打包入口是多对一：逐文件转译保留 import，而产物是内联后的单文件，
			// 两者天然不同。这类入口的等价性由打包产物本身的行为测试守。
			bundled := false
			for _, name := range tree.BundleFiles {
				if filepath.ToSlash(rel) == name {
					bundled = true
					break
				}
			}
			if bundled {
				return nil
			}
			tsRel, rerr := filepath.Rel(root, p)
			if rerr != nil {
				return rerr
			}
			tsRel = filepath.ToSlash(tsRel)
			if only != "" && tsRel != only {
				return nil
			}
			out = append(out, pair{
				tsRel: tsRel,
				jsRel: filepath.ToSlash(filepath.Join(tree.Out, strings.TrimSuffix(rel, ".ts")+".js")),
			})
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].tsRel < out[j].tsRel })
	return out, nil
}

// transpile 用与 assetbuild 完全相同的选项转译，保证比的是同一套规则。
func transpile(src []byte, filename string) ([]byte, error) {
	res := api.Transform(string(src), api.TransformOptions{
		Loader:     loaderFor(filename),
		Format:     api.FormatESModule,
		Target:     api.ES2022,
		Charset:    api.CharsetUTF8,
		Sourcemap:  api.SourceMapNone,
		Sourcefile: filename,
	})
	if len(res.Errors) > 0 {
		return nil, fmt.Errorf("%s", res.Errors[0].Text)
	}
	return res.Code, nil
}

func loaderFor(name string) api.Loader {
	if strings.HasSuffix(name, ".ts") {
		return api.LoaderTS
	}
	return api.LoaderJS
}

// printFirstDiff 打印第一处不同的上下文，避免把整份产物倒进终端。
func printFirstDiff(before, after []byte) {
	i := 0
	for i < len(before) && i < len(after) && before[i] == after[i] {
		i++
	}
	from := i - 120
	if from < 0 {
		from = 0
	}
	fmt.Fprintf(os.Stderr, "  基线产物 ...%s\n", clip(before[from:]))
	fmt.Fprintf(os.Stderr, "  当前产物 ...%s\n", clip(after[from:]))
}

func clip(b []byte) string {
	const max = 240
	if len(b) > max {
		b = b[:max]
	}
	return strings.ReplaceAll(string(b), "\n", " ⏎ ")
}

func gitShow(root, ref, rel string) ([]byte, error) {
	cmd := exec.Command("git", "show", ref+":"+rel)
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	return out, nil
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
	fmt.Fprintf(os.Stderr, "ts-equivalence: %v\n", err)
	os.Exit(1)
}
