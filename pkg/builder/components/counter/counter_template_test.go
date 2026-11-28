package counter

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

// 标签必须在根元素内部：Advanced 的「宽度」「隐藏」只作用在根元素上，
// 标签作为兄弟节点时对它们完全没有反应（B16）。
func TestCounterTemplateLabelInsideRoot(t *testing.T) {
	src, ok := core.OwnedTemplate("counter")
	if !ok {
		t.Fatalf("counter 模板未注册")
	}
	labelAt := strings.Index(src, "sky-counter-label")
	if labelAt < 0 {
		t.Fatalf("模板里找不到标签元素:\n%s", src)
	}

	rootOpen, rootClose := rootDivSpan(t, src)
	if labelAt <= rootOpen || labelAt >= rootClose {
		t.Errorf("标签在根元素之外（根 [%d,%d)，标签 %d）：Advanced 宽度/隐藏对它无效\n%s", rootOpen, rootClose, labelAt, src)
	}
	if rest := strings.TrimSpace(src[rootClose+len("</div>"):]); rest != "" {
		t.Errorf("根元素之后还有兄弟节点（标签必须收进根元素）: %q", rest)
	}
}

// rootDivSpan 返回第一个 <div 的位置与与它配对的 </div> 的位置。
func rootDivSpan(t *testing.T, src string) (open, close int) {
	t.Helper()
	open, close = -1, -1
	depth := 0
	for i := 0; i < len(src); {
		switch {
		case strings.HasPrefix(src[i:], "</div>"):
			depth--
			if depth == 0 && close < 0 {
				close = i
			}
			i += len("</div>")
		case strings.HasPrefix(src[i:], "<div"):
			if open < 0 {
				open = i
			}
			depth++
			i += len("<div")
		default:
			i++
		}
	}
	if open < 0 || close < 0 {
		t.Fatalf("模板根元素结构不完整:\n%s", src)
	}
	return open, close
}
