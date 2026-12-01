package compareimage

import (
	"fmt"
	json "go_wp/pkg/jsonx"
	"strconv"
	"strings"

	"go_wp/pkg/builder/core"
)

type View struct {
	// Before/After 是归一后的图片地址；两者都可用才产出视图。
	BeforeSrc, AfterSrc string

	BeforeAlt, AfterAlt     string
	BeforeLabel, AfterLabel string

	// Pos 是夹紧后的初始分隔位置（0~100 的整数串）：
	// 模板用它同时写 range 的 value 与根节点的 --sky-ci-pos。
	Pos string
}

// BuildView 归一渲染数据，并把初始位置夹紧到 0~100。
//
// 缺图与坏地址都返回 core.ErrIncompleteNode：预览按未完成占位、发布被挡住。
// 校验路径（Validate）已经拦在前面，这里兜住「不经过 Validate 的渲染入口」——
// 绑定结果、扩展注入的节点同样会走到这条路径。
func BuildView(p *Props) (View, error) {
	before, after := strings.TrimSpace(p.BeforeSrc), strings.TrimSpace(p.AfterSrc)
	for _, s := range []struct{ name, url string }{
		{"处理前图片", before},
		{"处理后图片", after},
	} {
		if s.url == "" {
			return View{}, fmt.Errorf("%w: 前后对比需要处理前与处理后两张图片", core.ErrIncompleteNode)
		}
		if !core.IsSafeURL(s.url) {
			return View{}, fmt.Errorf("%w: %s地址不可用: %q", core.ErrIncompleteNode, s.name, s.url)
		}
	}
	return View{
		BeforeSrc:   before,
		AfterSrc:    after,
		BeforeAlt:   strings.TrimSpace(p.BeforeAlt),
		AfterAlt:    strings.TrimSpace(p.AfterAlt),
		BeforeLabel: strings.TrimSpace(p.BeforeLabel),
		AfterLabel:  strings.TrimSpace(p.AfterLabel),
		Pos:         strconv.Itoa(clampPos(p.InitialPos)),
	}, nil
}

func CompileCSS(id string, p *Props, b *core.CSSBuckets) { compileCSS(id, p, b) }

// DeclareFeatures 登记增强脚本的触发属性。
func (v View) DeclareFeatures() (attrs, classes []string) {
	return []string{"data-compare-image"}, nil
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	var p Props
	if len(node.Props) > 0 {
		if err := json.Unmarshal(node.Props, &p); err != nil {
			return nil, fmt.Errorf("节点 %s props 反序列化失败: %w", node.ID, err)
		}
	}
	classes := core.AdvancedClasses(node, &p, ctx, CompileCSS)
	view, err := BuildView(&p)
	if err != nil {
		return nil, fmt.Errorf("节点 %s: %w", node.ID, err)
	}
	core.DeclareViewFeatures(&view, ctx)
	return &core.NodeView{Type: Type, Template: "compareimage", NodeID: node.ID,
		Classes: strings.Join(classes, " "), TopLevel: topLevel, Props: p, V: view}, nil
}
