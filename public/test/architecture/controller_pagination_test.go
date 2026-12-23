package architecture

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestControllerNoPaginationMath 守住「分页计数、越界夹页与偏移计算归 Service，Controller 只传页码与页大小并消费结果」：
// internal/module/*/inbound/http/*.go（排除 *_test.go）禁止调用共享分页计算入口
// 或手写 `(page - 1) * ...` / `(total + int64(...)` 页数换算，避免控制层重复分叉分页口径。
func TestControllerNoPaginationMath(t *testing.T) {
	root := repoRoot(t)
	pattern := filepath.Join(root, "internal", "module", "*", "inbound", "http", "*.go")
	files, err := filepath.Glob(pattern)
	if err != nil {
		t.Fatalf("枚举控制器文件失败: %v", err)
	}
	if len(files) == 0 {
		t.Fatal("未扫描到任何 internal/module/*/inbound/http/*.go 文件")
	}

	rules := []struct {
		name string
		re   *regexp.Regexp
	}{
		{"共享分页结果与窗口", regexp.MustCompile(`\bpagination\.(NewPage|NewResult|Window)\(`)},
		{"共享页参数归一", regexp.MustCompile(`\bpagination\.(ParsePageParams(With)?|NormalizePageParams|NormalizePaging)\(`)},
		{"pagination.ClampPage", regexp.MustCompile(`\bpagination\.ClampPage\(`)},
		{"pagination.PageOffset", regexp.MustCompile(`\bpagination\.PageOffset\(`)},
		{"pagination.Slice", regexp.MustCompile(`\bpagination\.Slice\(`)},
		{"handwritten page offset (page - 1) *", regexp.MustCompile(`\(\s*page\s*-\s*1\s*\)\s*\*`)},
		{"handwritten total page ceiling (total + int64(", regexp.MustCompile(`\(\s*total\s*\+\s*int64\(`)},
	}

	var violations []string
	for _, abs := range files {
		if strings.HasSuffix(abs, "_test.go") {
			continue
		}
		raw, rerr := os.ReadFile(abs)
		if rerr != nil {
			t.Fatalf("读取 %s 失败: %v", abs, rerr)
		}
		rel, _ := filepath.Rel(root, abs)
		lines := strings.Split(string(raw), "\n")
		for idx, line := range lines {
			trimmed := strings.TrimSpace(line)
			if trimmed == "" || strings.HasPrefix(trimmed, "//") {
				continue
			}
			for _, rule := range rules {
				if rule.re.MatchString(line) {
					violations = append(violations, rel+":"+strconvItoa(idx+1)+" 命中 "+rule.name+": "+trimmed)
				}
			}
		}
	}
	if len(violations) > 0 {
		t.Fatalf("发现控制器越界承担分页计算（共 %d 处；请收敛到 Service 的 List*Page 方法，由 Controller 只传 Page/Limit 并消费返回的 Total/Page/Limit）：\n%s",
			len(violations), strings.Join(violations, "\n"))
	}
}

func strconvItoa(v int) string {
	if v == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	return string(buf[i:])
}
