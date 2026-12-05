package main

import (
	"flag"
	"fmt"
	json "go_wp/pkg/jsonx"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// 用法：
//
//	go run ./cmd/t56-codemod                 # 只报告（默认 dry-run）
//	go run ./cmd/t56-codemod -write          # 实际改写能证明等价的规则
//	go run ./cmd/t56-codemod -report out.json
//
// 范围固定为 cmd/ internal/ pkg/ public/ 下的 .go 文件；
// 跳过 vendor 与 t56-codemod 自己（它按字面量描述 gin，不该被自己改写）。
func main() {
	write := flag.Bool("write", false, "实际写回文件（默认只报告）")
	report := flag.String("report", "", "把结构化报告写入该路径")
	skipFrom := flag.String("skip-from", "", "跳过的文件清单（每行一个相对路径），用于避开有未提交改动的文件")
	all := flag.Bool("all", false, "扫描所有引用 gin 或 pkg/web 的文件（规则新增后可复跑已迁移文件）")
	root := flag.String("root", ".", "仓库根目录")
	flag.Parse()

	skip := map[string]bool{}
	if *skipFrom != "" {
		raw, readErr := os.ReadFile(*skipFrom)
		if readErr != nil {
			fmt.Fprintf(os.Stderr, "读取跳过清单失败: %v\n", readErr)
			os.Exit(1)
		}
		for _, line := range strings.Split(string(raw), "\n") {
			if line = strings.TrimSpace(line); line != "" {
				skip[filepath.ToSlash(line)] = true
			}
		}
	}

	var (
		files []string
		err   error
	)
	if *all {
		files, err = webOrGinFiles(*root)
	} else {
		files, err = ginFiles(*root)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "扫描失败: %v\n", err)
		os.Exit(1)
	}

	type fileReport struct {
		Path    string      `json:"path"`
		Applied []string    `json:"applied"`
		Manual  []ManualHit `json:"manual"`
	}
	var (
		out      []fileReport
		changed  int
		manualNo int
	)
	skipped := 0
	for _, rel := range files {
		if skip[filepath.ToSlash(rel)] {
			skipped++
			continue
		}
		abs := filepath.Join(*root, rel)
		raw, readErr := os.ReadFile(abs)
		if readErr != nil {
			fmt.Fprintf(os.Stderr, "读取 %s 失败: %v\n", rel, readErr)
			continue
		}
		res := RewriteSource(string(raw))
		if len(res.Manual) > 0 {
			manualNo++
		}
		if res.Changed {
			changed++
			if *write {
				if werr := os.WriteFile(abs, []byte(res.Output), 0o644); werr != nil {
					fmt.Fprintf(os.Stderr, "写回 %s 失败: %v\n", rel, werr)
					continue
				}
			}
		}
		out = append(out, fileReport{Path: rel, Applied: res.Applied, Manual: res.Manual})
	}

	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })

	fmt.Printf("扫描 %d 个引用 gin 的文件（跳过 %d 个有未提交改动的）；可自动改写 %d 个；含待人工项 %d 个\n",
		len(files), skipped, changed, manualNo)
	if !*write {
		fmt.Println("（dry-run：未写回任何文件，加 -write 执行改写）")
	}

	// 人工项按名称汇总，便于判断下一批该先做哪部分。
	totals := map[string]int{}
	whys := map[string]string{}
	for _, fr := range out {
		for _, m := range fr.Manual {
			totals[m.Name] += m.Count
			whys[m.Name] = m.Why
		}
	}
	names := make([]string, 0, len(totals))
	for name := range totals {
		names = append(names, name)
	}
	sort.Slice(names, func(i, j int) bool { return totals[names[i]] > totals[names[j]] })
	fmt.Println("\n待人工处理（按出现次数）：")
	for _, name := range names {
		fmt.Printf("  %5d  %s\n         %s\n", totals[name], name, whys[name])
	}

	if *report != "" {
		payload, merr := json.MarshalIndent(struct {
			Files  []fileReport   `json:"files"`
			Totals map[string]int `json:"totals"`
		}{Files: out, Totals: totals}, "", "  ")
		if merr != nil {
			fmt.Fprintf(os.Stderr, "生成报告失败: %v\n", merr)
			os.Exit(1)
		}
		if werr := os.WriteFile(*report, payload, 0o644); werr != nil {
			fmt.Fprintf(os.Stderr, "写报告失败: %v\n", werr)
			os.Exit(1)
		}
		fmt.Printf("\n报告已写入 %s\n", *report)
	}
}

// webOrGinFiles 返回引用 pkg/web 或 gin 的 Go 文件：规则演进后要能复跑到已迁移文件。
func webOrGinFiles(root string) ([]string, error) {
	return scanFiles(root, `github\.com/gin-gonic/gin|go_wp/pkg/web`)
}

// ginFiles 返回引用 gin 的 Go 文件（相对 root、已排序）。
func ginFiles(root string) ([]string, error) {
	return scanFiles(root, `github\.com/gin-gonic/gin`)
}

func scanFiles(root, pattern string) ([]string, error) {
	cmd := exec.Command("rg", "-l", pattern, "cmd", "internal", "pkg", "public", "--glob", "*.go")
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok && exitErr.ExitCode() == 1 {
			return nil, nil // 零命中
		}
		return nil, err
	}
	var files []string
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		line = filepath.ToSlash(strings.TrimSpace(line))
		if line == "" || strings.HasPrefix(line, "cmd/t56-codemod/") {
			continue
		}
		files = append(files, line)
	}
	sort.Strings(files)
	return files, nil
}
