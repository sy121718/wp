package templates

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

var (
	reCSSCommentBlock = regexp.MustCompile(`(?s)/\*.*?\*/`)
	reKeyframeDefName = regexp.MustCompile(`@keyframes\s+([^\s]+)`)
)

var templateKeyframeNames = map[string]string{
	"{{card.kf}}":                         "sky-cs-<id>-<n>（cardstack.go keyframesName）",
	"sky-ab-{{id}}":                       "sky-ab-<id>（announcementbar 每实例一份）",
	"sky-marquee-{{id}}":                  "sky-marquee-<id>（marquee 每实例一份）",
	"sky-bg-fade-d-{{slideCountDesktop}}": "sky-bg-fade-d-<n>（container 桌面图集）",
	"sky-bg-fade-t-{{slideCountTablet}}":  "sky-bg-fade-t-<n>（container 平板图集）",
	"sky-bg-fade-m-{{slideCountMobile}}":  "sky-bg-fade-m-<n>（container 手机图集）",
}

var runtimeKeyframePrefixes = []string{"sky-cs-", "sky-ab-", "sky-marquee-", "sky-bg-fade-"}

var vocabKeyframeSource = []string{
	"../../pkg/builder/core/keyframes/builtin.css",
	"../../pkg/builder/core/keyframes/animate.css",
}

func TestComponentKeyframesDoNotShadowVocabulary(t *testing.T) {
	vocab := readKeyframeNames(t, vocabKeyframeSource...)

	// 与运行时注册的词汇对账，捕捉静态扫描因解析口径变化而漏掉的关键帧。
	runtimeNames := core.KeyframeNames()
	sort.Strings(vocab)
	sort.Strings(runtimeNames)
	if len(vocab) == 0 || !slices.Equal(vocab, runtimeNames) {
		t.Fatalf("动效词汇表与运行时注册不一致：扫描 %v，注册 %v", vocab, runtimeNames)
	}
	vocabSet := make(map[string]bool, len(vocab))
	for _, n := range vocab {
		vocabSet[n] = true
	}

	var files []string
	for _, root := range []string{"../../pkg/builder/components", "../extensions"} {
		matches, err := filepath.Glob(root + "/*/*.css")
		if err != nil {
			t.Fatalf("枚举组件 CSS 失败: %v", err)
		}
		files = append(files, matches...)
	}
	if len(files) < 30 {
		t.Fatalf("只找到 %d 个组件 CSS（预期 ≥30）：路径口径可能已变", len(files))
	}

	var literal, templated []string
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatalf("读取 %s 失败: %v", f, err)
		}

		body := reCSSCommentBlock.ReplaceAllString(string(raw), "")
		for _, m := range reKeyframeDefName.FindAllStringSubmatch(body, -1) {
			name := strings.TrimSuffix(m[1], "{")
			if strings.Contains(name, "{{") {
				templated = append(templated, name)
				continue
			}
			literal = append(literal, name)
		}
	}
	// 阈值按当前两个属主（pkg 通用组件 + 业务扩展）的实际数量定；
	// 降到这里之前先确认不是扫描根失效，而不是删几个关键帧来凑数。
	if len(literal)+len(templated) < 14 {
		t.Fatalf("组件私有 @keyframes 只解析出 %d 处（预期 ≥15）：解析口径可能已失效",
			len(literal)+len(templated))
	}

	var shadowed []string
	for _, n := range literal {
		if vocabSet[n] {
			shadowed = append(shadowed, n)
		}
	}
	sort.Strings(shadowed)
	if len(shadowed) > 0 {
		t.Errorf("组件私有帧与共享词汇表同名（产物里两份定义会互相覆盖）: %v", shadowed)
	}

	registered := 0
	for _, n := range templated {
		ns, ok := templateKeyframeNames[n]
		if !ok {
			t.Errorf("组件 CSS 出现未登记的模板变量帧名 %q：请在 templateKeyframeNames 登记它的运行时命名空间", n)
			continue
		}
		if ns == "" {
			t.Errorf("模板变量帧名 %q 登记了空命名空间说明", n)
			continue
		}
		registered++
	}

	for _, p := range runtimeKeyframePrefixes {
		for _, n := range vocab {
			if strings.HasPrefix(n, p) {
				t.Errorf("词汇表条目 %q 落在组件运行时命名空间 %q 里：运行期会与组件私有帧同名", n, p)
			}
		}
	}

	t.Logf("组件私有关键帧 %d 处（字面量 %d + 模板 %d），其中已登记命名空间 %d 项；共享词汇表 %d 条",
		len(literal)+len(templated), len(literal), len(templated), registered, len(vocab))
	sort.Strings(literal)
	sort.Strings(templated)
	t.Logf("字面量私有帧: %v", literal)
	t.Logf("模板私有帧: %v", templated)
}

func readKeyframeNames(t *testing.T, paths ...string) []string {
	t.Helper()
	var out []string
	for _, p := range paths {
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("读取关键帧源 %s 失败: %v", p, err)
		}
		body := reCSSCommentBlock.ReplaceAllString(string(raw), "")
		for _, m := range reKeyframeDefName.FindAllStringSubmatch(body, -1) {
			out = append(out, strings.TrimSuffix(m[1], "{"))
		}
	}
	sort.Strings(out)
	return out
}
