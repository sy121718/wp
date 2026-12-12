package builder

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// 悬停有视觉变化但整份样式没有任何过渡的组件：鼠标下是瞬时跳变，属低危手感项。
// 新组件引入同类问题会失败；整改后把对应条目从基线删除，基线自身也要对账。
var hoverNoTransitionBaseline = map[string]string{
	"addtocart":       "悬停只换底色，瞬时切换",
	"announcementbar": "悬停只换底色，瞬时切换",
	"brandlogo":       "悬停只换透明度，瞬时切换",
	"carticon":        "悬停只换底色，瞬时切换",
	"cookiebanner":    "悬停只换底色，瞬时切换",
	"entitycomments":  "悬停链接只换文字色，瞬时切换",
	"list":            "列表项悬停只换底色，瞬时切换",
	"marquee":         "悬停按钮只换底色，瞬时切换",
	"searchresults":   "悬停推荐项只换底色，瞬时切换",
}

var (
	reSourceHoverState = regexp.MustCompile(`@hover\b|:hover`)
	reSourceTransition = regexp.MustCompile(`(?m)(?:^|[;{\s])transition(?:-[a-z-]+)?\s*:`)
)

// TestHoverFeedbackHasTransition 对账组件样式的悬停过渡覆盖，防止新组件继续加瞬时跳变。
func TestHoverFeedbackHasTransition(t *testing.T) {
	seen := map[string]bool{}
	var unexpected []string
	for _, root := range componentRoots {
		entries, err := os.ReadDir(root)
		if err != nil {
			t.Fatalf("读取组件目录 %s 失败: %v", root, err)
		}
		for _, entry := range entries {
			name := entry.Name()
			if !entry.IsDir() || name == "views" || name == "presets" {
				continue
			}
			files, err := filepath.Glob(filepath.Join(root, name, "*.css"))
			if err != nil {
				t.Fatalf("%s 样式清单失败: %v", name, err)
			}
			hover, transition := false, false
			for _, file := range files {
				raw, err := os.ReadFile(file)
				if err != nil {
					t.Fatalf("读取 %s 失败: %v", file, err)
				}
				// 注释里会讨论 @hover，不能把它们当成真实规则。
				body := maskCSSNonCode(string(raw))
				hover = hover || reSourceHoverState.MatchString(body)
				transition = transition || reSourceTransition.MatchString(body)
			}
			if !hover || transition {
				continue
			}
			seen[name] = true
			if _, ok := hoverNoTransitionBaseline[name]; !ok {
				unexpected = append(unexpected, name)
			}
		}
	}
	slices.Sort(unexpected)
	if len(unexpected) > 0 {
		t.Errorf("以下组件的悬停样式没有任何过渡，属于新引入的瞬时跳变；补 transition 或写明理由的基线条目：%s",
			strings.Join(unexpected, "、"))
	}
	for name, reason := range hoverNoTransitionBaseline {
		if !seen[name] {
			t.Errorf("基线条目 %s（%s）已不再命中：组件已补过渡或已移除悬停，请删除该条目", name, reason)
		}
	}
}
