package response

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

var statusAssertionMarkers = []string{
	"StatusBadRequest", "StatusInternalServerError", "StatusNotFound",
	"StatusConflict", "StatusForbidden", "StatusUnauthorized",
	"StatusUnprocessableEntity", "StatusRequestEntityTooLarge", "StatusTooManyRequests",
	"!= 400", "!= 500", "== 400", "== 500",
}

func TestErrorAutoConsumersHaveStatusCodeAssertions(t *testing.T) {
	const moduleRoot = "../../internal/module"
	const testRoot = "../../public/test"

	consumers := map[string]bool{}
	walkErr := filepath.Walk(moduleRoot, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		slashed := filepath.ToSlash(path)
		if !strings.HasSuffix(slashed, ".go") || strings.HasSuffix(slashed, "_test.go") {
			return nil
		}
		if !strings.Contains(slashed, "/inbound/http/") {
			return nil
		}
		raw, rerr := os.ReadFile(path)
		if rerr != nil || !usesUnifiedFailureExit(string(raw)) {
			return nil
		}
		rel := strings.TrimPrefix(slashed, moduleRoot+"/")
		consumers[strings.SplitN(rel, "/", 2)[0]] = true
		return nil
	})
	if walkErr != nil {
		t.Fatalf("遍历模块目录失败: %v", walkErr)
	}
	if len(consumers) == 0 {
		t.Fatal("没有扫到任何 ErrorAuto 消费者，路径写错了（测试会变成空转）")
	}

	var gaps []string
	for mod := range consumers {
		// 路由级状态断言既可以在模块 feature，也可以在模块内的路由/handler 测试里。
		checked := false
		for _, dir := range []string{
			filepath.Join(testRoot, mod),
			filepath.Join(moduleRoot, mod, "inbound", "http"),
		} {
			if info, statErr := os.Stat(dir); statErr != nil || !info.IsDir() {
				continue
			}
			checked = true
			if dirHasStatusAssertion(dir) {
				checked = false
				break
			}
		}
		if checked {
			gaps = append(gaps, mod)
		}
	}
	sort.Strings(gaps)
	t.Logf("用了 ErrorAuto 的模块 %d 个，其中没有状态码断言的 %d 个：%v", len(consumers), len(gaps), gaps)

	for _, mod := range gaps {
		t.Errorf("模块 %s 使用统一失败出口但缺少路由级错误状态码断言，请覆盖真实失败请求", mod)
	}
}

// usesUnifiedFailureExit 识别经 pkg/view 统一失败出口写入的模块。
func usesUnifiedFailureExit(src string) bool {
	for _, marker := range []string{
		".FailStatus(", ".FailScene(", ".FailParam(", ".FailMessage(",
	} {
		if strings.Contains(src, marker) {
			return true
		}
	}
	return false
}

func dirHasStatusAssertion(dir string) bool {
	found := false
	_ = filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || !strings.HasSuffix(path, "_test.go") {
			return nil
		}
		raw, rerr := os.ReadFile(path)
		if rerr != nil {
			return nil
		}
		src := string(raw)
		for _, marker := range statusAssertionMarkers {
			if strings.Contains(src, marker) {
				found = true
				return nil
			}
		}
		return nil
	})
	return found
}
