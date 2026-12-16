package architecture

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// 契约包依赖方向门禁（原 scripts/check-contract-deps.sh 的 Go 测试版）。
//
// 判据：对每个 internal/module/*/contract 包跑 `go list -deps`（传递闭包），
// 结果中出现 go_wp/pkg/builder/(core|style|plugincomp) 即违规。契约包只允许依赖
// go_wp/pkg/builder/source（纯数据形状，自身零 builder 内部依赖）。
//
// 为什么查传递闭包：经 builder/plugincomp 拖入 builder/core 与直接 import 同样
// 越界；只查直接 import 会给「多绕一层」留后门。
//
// 豁免清单：public/test/architecture/testdata/contract-deps-allow.txt，每行
// `包路径  # 理由`。格式错误、空理由、重复登记都失败；条目不再命中（技债已还清）
// 也失败，要求收口清单。

const contractDepsAllowRelPath = "public/test/architecture/testdata/contract-deps-allow.txt"

// forbiddenContractDepsPattern 末尾的 $ 是必要的：没有它，builder/corex 之类的
// 包会被误判成 builder/core。
var forbiddenContractDepsPattern = regexp.MustCompile(`^go_wp/pkg/builder/(core|style|plugincomp)$`)

// parseContractDepsAllow 解析豁免清单。返回 包路径 -> 理由。
// 空行与 # 开头的注释行跳过；其余行必须含 # 且包路径与理由均非空；重复登记失败。
func parseContractDepsAllow(content string) (map[string]string, error) {
	allowed := make(map[string]string)
	lines := strings.Split(content, "\n")
	for i, rawLine := range lines {
		lineNo := i + 1
		line := strings.TrimSuffix(rawLine, "\r")
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}

		hash := strings.IndexByte(line, '#')
		if hash < 0 {
			return nil, fmt.Errorf("第 %d 行格式不对（需要「<包路径>  # <理由>」）：%s", lineNo, line)
		}
		key := strings.TrimSpace(line[:hash])
		reason := strings.TrimSpace(line[hash+1:])
		if key == "" || reason == "" {
			return nil, fmt.Errorf("第 %d 行格式不对（包路径与理由均不得为空）：%s", lineNo, line)
		}
		if strings.ContainsAny(key, " \t\r\n") {
			return nil, fmt.Errorf("第 %d 行格式不对（包路径含空白）：%s", lineNo, line)
		}
		if _, exists := allowed[key]; exists {
			return nil, fmt.Errorf("第 %d 行重复登记：%s", lineNo, key)
		}
		allowed[key] = reason
	}
	return allowed, nil
}

// parseGoListDeps 把 `go list -deps` 的多行输出拆成去空白的包路径列表。
func parseGoListDeps(output string) []string {
	var deps []string
	for _, line := range strings.Split(output, "\n") {
		if dep := strings.TrimSpace(line); dep != "" {
			deps = append(deps, dep)
		}
	}
	return deps
}

// findForbiddenContractDeps 从依赖列表中筛出禁止到达的 builder 包，去重并排序。
func findForbiddenContractDeps(deps []string) []string {
	seen := make(map[string]struct{})
	var hits []string
	for _, dep := range deps {
		dep = strings.TrimSpace(dep)
		if !forbiddenContractDepsPattern.MatchString(dep) {
			continue
		}
		if _, ok := seen[dep]; ok {
			continue
		}
		seen[dep] = struct{}{}
		hits = append(hits, dep)
	}
	sort.Strings(hits)
	return hits
}

// staleContractDepsAllowEntries 返回清单中已不再命中的条目（排序后）。
func staleContractDepsAllowEntries(allowed map[string]string, matched map[string]bool) []string {
	var stale []string
	for pkg := range allowed {
		if !matched[pkg] {
			stale = append(stale, pkg)
		}
	}
	sort.Strings(stale)
	return stale
}

// discoverContractPackageDirs 找出仓库内全部 internal/module/*/contract 包目录，
// 返回相对仓库根、以 / 分隔的路径（与豁免清单中的键一致）。
func discoverContractPackageDirs(root string) ([]string, error) {
	matches, err := filepath.Glob(filepath.Join(root, "internal", "module", "*", "contract"))
	if err != nil {
		return nil, err
	}
	var dirs []string
	for _, match := range matches {
		info, err := os.Stat(match)
		if err != nil {
			return nil, err
		}
		if !info.IsDir() {
			continue
		}
		rel, err := filepath.Rel(root, match)
		if err != nil {
			return nil, err
		}
		dirs = append(dirs, filepath.ToSlash(rel))
	}
	sort.Strings(dirs)
	return dirs, nil
}

// listContractPackageDeps 对单个契约包执行 `go list -deps`，返回传递依赖包路径。
// 编译不过时返回错误，调用方必须失败而不能降级成「没命中」。
func listContractPackageDeps(root, pkgDir string) ([]string, error) {
	cmd := exec.Command("go", "list", "-deps", "./"+pkgDir)
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("%w\n%s", err, strings.TrimSpace(string(out)))
	}
	return parseGoListDeps(string(out)), nil
}

// TestContractDepsAllowListFormat 校验仓库内豁免清单本身格式合法。
func TestContractDepsAllowListFormat(t *testing.T) {
	root := repoRoot(t)
	data, err := os.ReadFile(filepath.Join(root, contractDepsAllowRelPath))
	if err != nil {
		t.Fatalf("读取豁免清单失败：%v", err)
	}
	allowed, err := parseContractDepsAllow(string(data))
	if err != nil {
		t.Fatalf("%s 格式错误：%v", contractDepsAllowRelPath, err)
	}
	t.Logf("豁免清单格式合法，登记 %d 条", len(allowed))
}

// TestContractPackagesDoNotReachForbiddenBuilderPackages 对全部契约包检查传递依赖，
// 禁止到达 builder/core、builder/style、builder/plugincomp；豁免条目必须仍命中。
func TestContractPackagesDoNotReachForbiddenBuilderPackages(t *testing.T) {
	root := repoRoot(t)

	allowData, err := os.ReadFile(filepath.Join(root, contractDepsAllowRelPath))
	if err != nil {
		t.Fatalf("读取豁免清单失败：%v", err)
	}
	allowed, err := parseContractDepsAllow(string(allowData))
	if err != nil {
		t.Fatalf("%s 格式错误：%v", contractDepsAllowRelPath, err)
	}

	dirs, err := discoverContractPackageDirs(root)
	if err != nil {
		t.Fatalf("扫描契约包目录失败：%v", err)
	}
	if len(dirs) == 0 {
		t.Fatal("未找到任何 internal/module/*/contract 包，门禁不能空跑")
	}

	matched := make(map[string]bool)
	var violations []string

	for _, pkgDir := range dirs {
		deps, err := listContractPackageDeps(root, pkgDir)
		if err != nil {
			t.Fatalf("✗ %s：go list -deps 失败 —— 契约包当前编译不过，依赖方向无法判定。\n%s", pkgDir, err)
		}
		hits := findForbiddenContractDeps(deps)
		if len(hits) == 0 {
			continue
		}
		if reason, ok := allowed[pkgDir]; ok {
			matched[pkgDir] = true
			t.Logf("⚠ %s — 已登记（待修）：%s；命中：%s", pkgDir, reason, strings.Join(hits, ", "))
			continue
		}
		violations = append(violations, fmt.Sprintf("%s：%s", pkgDir, strings.Join(hits, ", ")))
	}

	stale := staleContractDepsAllowEntries(allowed, matched)

	if len(violations) > 0 {
		t.Errorf("✗ 契约包依赖方向违规（%d 个）：\n  %s\n  契约包只能依赖 pkg/builder/source（纯数据形状）；core / style / plugincomp 会把 builder/core 拖进契约层，反向即成型环。\n  待修但暂不修的，写进 %s 并写明理由。",
			len(violations), strings.Join(violations, "\n  "), contractDepsAllowRelPath)
	}
	if len(stale) > 0 {
		t.Errorf("✗ 豁免清单里这些条目已经不再命中（类型已下沉 / 契约被改名或删除）：\n  %s\n  请从 %s 删掉 —— 技债还清了就要收口，清单只增不减会掩盖回归。",
			strings.Join(stale, "\n  "), contractDepsAllowRelPath)
	}
	if len(violations) > 0 || len(stale) > 0 {
		return
	}
	t.Logf("✓ 契约包依赖方向无违规（检查 %d 个契约包，豁免登记 %d 条）", len(dirs), len(allowed))
}

// TestParseContractDepsAllow 用正反例覆盖豁免清单解析规则。
func TestParseContractDepsAllow(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    map[string]string
		wantErr bool
	}{
		{
			name:    "空文件与纯注释合法",
			content: "\n# 注释\n   # 缩进注释\n",
			want:    map[string]string{},
		},
		{
			name:    "合法条目与 CRLF 行尾",
			content: "# 头注释\r\ninternal/module/admin/contract  # 历史依赖待下沉\r\n",
			want:    map[string]string{"internal/module/admin/contract": "历史依赖待下沉"},
		},
		{
			name:    "包路径与理由两端空白被裁剪",
			content: "  internal/module/page/contract \t# \t 待修 \t \n",
			want:    map[string]string{"internal/module/page/contract": "待修"},
		},
		{
			name:    "理由允许包含额外井号",
			content: "internal/module/order/contract # 理由#含井号\n",
			want:    map[string]string{"internal/module/order/contract": "理由#含井号"},
		},
		{
			name:    "缺少分隔注释符失败",
			content: "internal/module/admin/contract 没有理由\n",
			wantErr: true,
		},
		{
			name:    "理由为空失败",
			content: "internal/module/admin/contract #   \n",
			wantErr: true,
		},
		{
			name:    "重复登记失败",
			content: "internal/module/admin/contract # 理由一\ninternal/module/admin/contract  # 理由二\n",
			wantErr: true,
		},
		{
			name:    "包路径含空白失败",
			content: "internal/module/admin /contract # 理由\n",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseContractDepsAllow(tt.content)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("期望解析失败，实际得到 %v", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("解析失败：%v", err)
			}
			if len(got) != len(tt.want) {
				t.Fatalf("条目数不符：got %v，want %v", got, tt.want)
			}
			for key, wantReason := range tt.want {
				if got[key] != wantReason {
					t.Fatalf("条目 %q 理由不符：got %q，want %q", key, got[key], wantReason)
				}
			}
		})
	}
}

// TestFindForbiddenContractDeps 用探针依赖数据覆盖命中、边界包名、去重与排序。
func TestFindForbiddenContractDeps(t *testing.T) {
	tests := []struct {
		name string
		deps string
		want []string
	}{
		{
			name: "命中三个禁止包并去重排序",
			deps: strings.Join([]string{
				"go_wp/pkg/builder/style",
				"go_wp/pkg/builder/core",
				"go_wp/pkg/builder/plugincomp",
				"go_wp/pkg/builder/core",
				"go_wp/pkg/builder/source",
			}, "\n"),
			want: []string{
				"go_wp/pkg/builder/core",
				"go_wp/pkg/builder/plugincomp",
				"go_wp/pkg/builder/style",
			},
		},
		{
			name: "前缀相似与子包不误判",
			deps: strings.Join([]string{
				"go_wp/pkg/builder/corex",
				"go_wp/pkg/builder/core/sub",
				"xgo_wp/pkg/builder/core",
				"go_wp/pkg/builder/source",
				"go_wp/pkg/richtext",
			}, "\n"),
			want: nil,
		},
		{
			name: "空白与空行被忽略",
			deps: "\n  go_wp/pkg/builder/plugincomp  \n\n",
			want: []string{"go_wp/pkg/builder/plugincomp"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := findForbiddenContractDeps(parseGoListDeps(tt.deps))
			if strings.Join(got, ",") != strings.Join(tt.want, ",") {
				t.Fatalf("命中结果不符：got %v，want %v", got, tt.want)
			}
		})
	}
}

// TestStaleContractDepsAllowEntries 用探针数据覆盖过期条目判定。
func TestStaleContractDepsAllowEntries(t *testing.T) {
	allowed := map[string]string{
		"internal/module/admin/contract": "理由",
		"internal/module/order/contract": "理由",
		"internal/module/page/contract":  "理由",
		"internal/module/media/contract": "理由",
	}
	t.Run("只命中部分时其余为过期且排序", func(t *testing.T) {
		got := staleContractDepsAllowEntries(allowed, map[string]bool{
			"internal/module/admin/contract": true,
		})
		want := []string{
			"internal/module/media/contract",
			"internal/module/order/contract",
			"internal/module/page/contract",
		}
		if strings.Join(got, ",") != strings.Join(want, ",") {
			t.Fatalf("过期条目不符：got %v，want %v", got, want)
		}
	})
	t.Run("全部命中则无过期条目", func(t *testing.T) {
		matched := make(map[string]bool)
		for pkg := range allowed {
			matched[pkg] = true
		}
		if got := staleContractDepsAllowEntries(allowed, matched); len(got) != 0 {
			t.Fatalf("期望无过期条目，got %v", got)
		}
	})
	t.Run("清单为空则无过期条目", func(t *testing.T) {
		if got := staleContractDepsAllowEntries(map[string]string{}, map[string]bool{}); len(got) != 0 {
			t.Fatalf("期望无过期条目，got %v", got)
		}
	})
}
