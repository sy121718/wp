package architecture

import (
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// T56（去 Gin）是分批推进的：先证明新底座能编译、再按调用闭包迁移。
//
// 这条判据在这一过程中扮演台账 —— 它不禁止使用 gin，而是禁止**基线之外**的
// 新使用，同时要求基线只减不增（迁完的文件必须同步从清单里删掉）。
// 等全仓迁移完成，这个文件连同基线一起删除，并换成禁止 import 的硬判据。
const ginBaselinePath = "testdata/gin_baseline.txt"

// ginUsers 扫描真实 import 了 gin 的 Go 文件（相对仓库根、已排序）。
func ginUsers(t *testing.T) []string {
	t.Helper()
	cmd := exec.Command("rg", "-l", `github\.com/gin-gonic/gin`, "cmd", "internal", "pkg", "public", "--glob", "*.go")
	cmd.Dir = repoRoot(t) // 测试的 cwd 是本包目录，扫描必须在仓库根执行
	out, err := cmd.Output()
	if err != nil {
		// rg 在零命中时返回 1，此时输出为空、不应视为失败。
		if exitErr, ok := err.(*exec.ExitError); !ok || exitErr.ExitCode() != 1 {
			t.Fatalf("扫描 gin 使用点失败: %v", err)
		}
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	files := make([]string, 0, len(lines))
	for _, line := range lines {
		if line = strings.TrimSpace(line); line != "" {
			rel := filepath.ToSlash(line)
			// 迁移工具本身必须书写 gin 的字面量（规则表与测试夹具），
			// 它不是存量消费者，也不参与运行时。
			if strings.HasPrefix(rel, "cmd/t56-codemod/") {
				continue
			}
			files = append(files, rel)
		}
	}
	sort.Strings(files)
	return files
}

func readGinBaseline(t *testing.T) []string {
	t.Helper()
	raw, err := os.ReadFile(ginBaselinePath)
	if err != nil {
		t.Fatalf("读取 gin 基线失败: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		if line = strings.TrimSpace(line); line != "" {
			out = append(out, line)
		}
	}
	sort.Strings(out)
	return out
}

func TestNoNewGinDependency(t *testing.T) {
	current := ginUsers(t)
	baseline := readGinBaseline(t)

	inBaseline := make(map[string]bool, len(baseline))
	for _, f := range baseline {
		inBaseline[f] = true
	}
	inCurrent := make(map[string]bool, len(current))
	for _, f := range current {
		inCurrent[f] = true
	}

	var added, removed []string
	for _, f := range current {
		if !inBaseline[f] {
			added = append(added, f)
		}
	}
	for _, f := range baseline {
		if !inCurrent[f] {
			removed = append(removed, f)
		}
	}

	if len(added) > 0 {
		t.Fatalf("新增了 gin 使用点（T56 只允许迁移、不允许扩散）：\n%s\n"+
			"确需保留请说明理由；迁移完成应改为 pkg/web。", strings.Join(added, "\n"))
	}
	// 台账双向登记：迁完的文件必须从基线删掉，否则基线会掩盖回潮。
	if len(removed) > 0 {
		t.Fatalf("以下文件已不再使用 gin，请从 %s 删除对应行（基线只减不增）：\n%s",
			ginBaselinePath, strings.Join(removed, "\n"))
	}
}
