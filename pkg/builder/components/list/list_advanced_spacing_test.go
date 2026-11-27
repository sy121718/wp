package list

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

// 作者在「布局」页签里设的外距 / 内距必须压过组件基底的重置。
//
// 组件基底（list.css 的 `& { margin: 0; padding: 0 }`）与作者设置用的是同一个
// 单类名选择器，同特异度下后写者胜。组件的 CompileCSS 一旦排在 CompileAdvanced
// 之后，用户把内距改成 100px 页面也毫无反应——这条用例锁住层叠结果，而不只是
// 「规则存在」。
func TestAdvancedSpacingBeatsComponentReset(t *testing.T) {
	doc := `{
		"items": [{"text": "a"}, {"text": "b"}],
		"advanced": {
			"margin": {"desktop": {"top": "10px"}},
			"padding": {"desktop": {"top": "100px"}}
		}
	}`
	node := &core.Node{ID: "sp", Type: Type, Props: []byte(doc)}
	ctx := &core.RenderContext{CSS: &core.CSSBuckets{}}
	if _, err := nodeViewOf(node, false, ctx); err != nil {
		t.Fatalf("nodeViewOf: %v", err)
	}
	css := ctx.CSS.String()

	got := rootDeclarationMap(css, "."+core.NodeClass("sp"))
	for prop, want := range map[string]string{
		"padding-top":    "100px",
		"padding-right":  "0",
		"padding-bottom": "0",
		"padding-left":   "0",
		"margin-top":     "10px",
		"margin-right":   "0",
		"margin-bottom":  "0",
		"margin-left":    "0",
	} {
		if got[prop] != want {
			t.Errorf("%s = %q，期望 %q（作者设置被组件重置吃掉了）\n%s", prop, got[prop], want, css)
		}
	}
}

// 四边都填时走简写 padding: a b c d，同样要压过组件重置。
func TestAdvancedSpacingAllSides(t *testing.T) {
	doc := `{
		"items": [{"text": "a"}],
		"advanced": {"padding": {"desktop": {"top": "1px", "right": "2px", "bottom": "3px", "left": "4px"}}}
	}`
	node := &core.Node{ID: "sp4", Type: Type, Props: []byte(doc)}
	ctx := &core.RenderContext{CSS: &core.CSSBuckets{}}
	if _, err := nodeViewOf(node, false, ctx); err != nil {
		t.Fatalf("nodeViewOf: %v", err)
	}
	got := rootDeclarationMap(ctx.CSS.String(), "."+core.NodeClass("sp4"))
	for prop, want := range map[string]string{
		"padding-top":    "1px",
		"padding-right":  "2px",
		"padding-bottom": "3px",
		"padding-left":   "4px",
	} {
		if got[prop] != want {
			t.Errorf("%s = %q，期望 %q", prop, got[prop], want)
		}
	}
}

// rootDeclarationMap 按 CSS 出现顺序累加某选择器的根级声明，返回层叠后的结果。
// 只认整行等于 sel+" {" 的规则块（后代选择器 `sel .x {` 不算）。
func rootDeclarationMap(css, sel string) map[string]string {
	out := map[string]string{}
	lines := strings.Split(css, "\n")
	for i := 0; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) != sel+" {" {
			continue
		}
		j := i + 1
		for ; j < len(lines) && strings.TrimSpace(lines[j]) != "}"; j++ {
			decl := strings.TrimSuffix(strings.TrimSpace(lines[j]), ";")
			k, v, ok := strings.Cut(decl, ":")
			if !ok {
				continue
			}
			k, v = strings.TrimSpace(k), strings.TrimSpace(v)
			if k == "padding" || k == "margin" {
				top, right, bottom, left := expandShorthand(strings.Fields(v))
				out[k+"-top"], out[k+"-right"] = top, right
				out[k+"-bottom"], out[k+"-left"] = bottom, left
				continue
			}
			out[k] = v
		}
		i = j
	}
	return out
}

// expandShorthand 按 CSS 简写规则把 1~4 个值展开成上右下左。
func expandShorthand(v []string) (top, right, bottom, left string) {
	switch len(v) {
	case 1:
		return v[0], v[0], v[0], v[0]
	case 2:
		return v[0], v[1], v[0], v[1]
	case 3:
		return v[0], v[1], v[2], v[1]
	case 4:
		return v[0], v[1], v[2], v[3]
	}
	return "", "", "", ""
}
