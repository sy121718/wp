package builder

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// 组合类问题的存量清单：多浮层各自记 body overflow，后开的会覆盖前一个的恢复值；
// 后台标签页仍被 setInterval 推进。新代码必须用共享计数与 visibilitychange，
// 存量修复后条目自然不再命中，留着不影响通过，删除即可。
var overlayLockBaseline = map[string]string{
	"pkg/builder/components/gallery/enhance-lightbox.ts": "旧实现各自记录 previousOverflow",
	"pkg/builder/components/image/enhance.ts":            "旧实现各自记录 previousOverflow",
	"pkg/view/ui/src/js/ui/preview-zoom.ts":              "旧实现直接改写 body overflow",
}

var backgroundTimerBaseline = map[string]string{
	"pkg/builder/components/arcgallery/enhance.ts":       "定时器未响应标签页隐藏",
	"pkg/builder/components/container/enhance-bg.ts":     "轮播定时器未响应标签页隐藏",
	"pkg/builder/components/countdown/enhance.ts":        "倒计时未响应标签页隐藏",
	"pkg/builder/components/gallery/enhance-carousel.ts": "轮播定时器未响应标签页隐藏",
	"pkg/builder/components/imagecarousel/enhance.ts":    "轮播定时器未响应标签页隐藏",
	"pkg/builder/components/slider/enhance.ts":           "轮播定时器未响应标签页隐藏",
	"pkg/builder/components/timeline/enhance.ts":         "自动轮播未响应标签页隐藏",
}

var compositionScanRoots = []string{
	"components",
	"../../internal/builder/extensions",
	"../view/ui/src/js/ui",
	"../../internal/templates/src/js",
}

// TestCompositionHygieneRatchets 静态检查两类组合契约：滚动锁共享计数、定时器响应标签页隐藏。
func TestCompositionHygieneRatchets(t *testing.T) {
	files := 0
	var lockOffenders, timerOffenders []string
	for _, root := range compositionScanRoots {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			name := d.Name()
			if d.IsDir() || !strings.HasSuffix(name, ".ts") || strings.Contains(name, ".test.") || strings.HasSuffix(name, ".d.ts") {
				return nil
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			body := string(raw)
			files++
			repoRel := repoRelative(t, path)
			if strings.Contains(body, "body.style.overflow") && !strings.Contains(body, "skyScrollLock") {
				lockOffenders = append(lockOffenders, repoRel)
			}
			if strings.Contains(body, "setInterval") && !strings.Contains(body, "visibilitychange") {
				timerOffenders = append(timerOffenders, repoRel)
			}
			return nil
		})
		if err != nil {
			t.Fatalf("扫描 %s 失败: %v", root, err)
		}
	}
	if files < 100 {
		t.Fatalf("只扫到 %d 个 TS 文件，扫描根可能写错了", files)
	}
	report := func(kind string, offenders []string, baseline map[string]string) {
		t.Helper()
		slices.Sort(offenders)
		for _, path := range offenders {
			if _, ok := baseline[path]; !ok {
				t.Errorf("%s：%s 未走共享约定，新代码不允许再各自实现", kind, path)
			}
		}
		var stale []string
		for path := range baseline {
			if !slices.Contains(offenders, path) {
				stale = append(stale, path)
			}
		}
		slices.Sort(stale)
		for _, path := range stale {
			t.Logf("%s：基线条目 %s 已不再命中（%s），可删除", kind, path, baseline[path])
		}
	}
	report("滚动锁", lockOffenders, overlayLockBaseline)
	report("后台定时器", timerOffenders, backgroundTimerBaseline)
}

// repoRelative 以 pkg/builder 为基准还原仓库相对路径，供基线匹配。
func repoRelative(t *testing.T, path string) string {
	t.Helper()
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatalf("定位仓库根失败: %v", err)
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		t.Fatalf("还原绝对路径 %s 失败: %v", path, err)
	}
	rel, err := filepath.Rel(root, abs)
	if err != nil {
		t.Fatalf("还原相对路径 %s 失败: %v", path, err)
	}
	return filepath.ToSlash(rel)
}
