package dialog

import (
	"fmt"
	"strings"

	json "go_wp/pkg/jsonx"

	"go_wp/pkg/builder/core"
)

type View struct {
	Trigger          string
	HasTrigger       bool
	ModalID          string
	Title            string
	HasTitle         bool
	Content          string
	Role             string
	CloseText        string
	Overlay          bool
	Visible          bool
	AutoTrigger      bool
	TriggerMode      string
	TriggerDelaySec  int
	TriggerScrollPct int
	FrequencyMode    string
	FrequencyDays    int
	PopupKey         string
}

func CompileCSS(id string, p *Props, b *core.CSSBuckets) { compileCSS(id, p, b) }

// DeclareFeatures 把增强脚本要读的属性登记进编译期特征表。
func (v View) DeclareFeatures() (attrs, classes []string) {
	return []string{"data-dialog"}, nil
}

func BuildView(p *Props) View {
	trigger := strings.TrimSpace(p.Trigger)
	title := strings.TrimSpace(p.Title)
	close := strings.TrimSpace(p.CloseText)
	if close == "" {
		close = tFallback("dialogclose", "关闭")
	}
	triggerMode := strings.TrimSpace(p.TriggerMode)
	autoTrigger := triggerMode != "" && triggerMode != "manual"
	freqMode := strings.TrimSpace(p.FrequencyMode)
	if freqMode == "always" {
		freqMode = ""
	}
	popupKey := strings.TrimSpace(p.PopupKey)
	if popupKey == "" {
		popupKey = strings.TrimSpace(p.ModalID)
	}
	return View{
		Trigger:          trigger,
		HasTrigger:       !p.HideTrigger && trigger != "",
		ModalID:          strings.TrimSpace(p.ModalID),
		Title:            title,
		HasTitle:         title != "",
		Content:          strings.TrimSpace(p.Content),
		Role:             roleOf(p.Role),
		CloseText:        close,
		Overlay:          p.Overlay,
		Visible:          p.Visible,
		AutoTrigger:      autoTrigger,
		TriggerMode:      triggerMode,
		TriggerDelaySec:  p.TriggerDelaySec,
		TriggerScrollPct: p.TriggerScrollPct,
		FrequencyMode:    freqMode,
		FrequencyDays:    p.FrequencyDays,
		PopupKey:         popupKey,
	}
}

// tFallback 只在 Go 侧给按钮文案兜底；模板可见中文统一走 t(...)。
func tFallback(_, fallback string) string { return fallback }

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	var p Props
	if len(node.Props) > 0 {
		if err := json.Unmarshal(node.Props, &p); err != nil {
			return nil, fmt.Errorf("节点 %s props 反序列化失败: %w", node.ID, err)
		}
	}
	children, err := ctx.BuildChildren(node.Children)
	if err != nil {
		return nil, err
	}
	classes := core.AdvancedClasses(node, &p, ctx, CompileCSS)
	view := BuildView(&p)
	if !ctx.PrimaryCopy() && view.ModalID != "" {
		view.ModalID = ctx.DOMID(view.ModalID)
	}
	if view.AutoTrigger && view.PopupKey == "" {
		view.PopupKey = node.ID
	}
	core.DeclareViewFeatures(&view, ctx)
	return &core.NodeView{
		Type: Type, Template: "dialog", NodeID: node.ID,
		Classes: strings.Join(classes, " "), TopLevel: topLevel, Props: p, Children: children, V: view,
	}, nil
}
