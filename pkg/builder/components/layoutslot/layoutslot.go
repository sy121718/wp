package layoutslot

import (
	_ "embed"
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"

	"go_wp/pkg/builder/components/globalref"
	"go_wp/pkg/builder/core"
)

const Type = "core.layoutSlot"

const (
	SlotAnnouncement = "announcement"
	SlotHeader       = "header"
	SlotFooter       = "footer"
	SlotPopup        = "popup"
)

const structureTemplateRefPrefix = "__structure_template__"

// StructureTemplateRef 把结构模板 ID 编码为槽位引用，与普通全局块 ID 区分。
func StructureTemplateRef(templateID string) string {
	return structureTemplateRefPrefix + templateID
}

// IsStructureTemplateRef 报告槽位引用是否指向结构模板。
func IsStructureTemplateRef(ref string) bool {
	return strings.HasPrefix(ref, structureTemplateRefPrefix)
}

func init() {
	core.Register(&Component{}, nodeViewOf)
	core.RegisterTemplate("layoutslot", layoutslotTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns:    []string{"initHeaderShells"},
		Feats:  []string{"data-sky-header"},
		Source: enhanceJS,
	})
}

type View struct {
	globalref.View
	HasHeaderShell       bool
	HeaderOverlap        bool
	HeaderSticky         string
	HeaderThreshold      int
	HeaderBlur           bool
	HeaderShadow         bool
	HeaderHasStickyColor bool
	HeaderStyle          string
}

func (v View) DeclareFeatures() (attrs, classes []string) {
	if v.HasHeaderShell {
		return []string{"data-sky-header"}, nil
	}
	return nil, nil
}

func buildHeaderStyle(h *core.HeaderBehavior) string {
	if h == nil {
		return ""
	}
	var parts []string
	if bg := strings.TrimSpace(h.StickyBg); bg != "" && core.IsSafeCSSValue(bg) {
		parts = append(parts, "--sky-hdr-sticky-bg:"+bg)
	}
	if fg := strings.TrimSpace(h.StickyTextColor); fg != "" && core.IsSafeCSSValue(fg) {
		parts = append(parts, "--sky-hdr-sticky-color:"+fg)
	}
	return strings.Join(parts, ";")
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	p, err := decode(node)
	if err != nil {
		return nil, fmt.Errorf("节点 %s: %w", node.ID, err)
	}
	kind := "block"
	if IsStructureTemplateRef(p.BlockID) {
		kind = "template"
	}
	slot := &core.SlotFrame{Slot: p.Slot, Ref: p.BlockID, RefKind: kind, NodeID: node.ID}
	frame, err := globalref.BuildReferenceView(node, topLevel, ctx, "layoutslot", p.BlockID, slot)
	if err != nil {
		return nil, err
	}
	if ctx != nil && ctx.CanvasSlotFrames && frame.SlotFrame == nil {
		frame.SlotFrame = slot
	}
	gv, _ := frame.V.(globalref.View)
	view := View{View: gv}
	if !gv.IsPlaceholder && p.Slot == SlotHeader && p.Header != nil && p.Header.IsActive() {
		view.HasHeaderShell = true
		view.HeaderOverlap = p.Header.Overlap
		view.HeaderSticky = p.Header.EffectiveStickyMode()
		view.HeaderThreshold = p.Header.NormalizedThreshold()
		view.HeaderBlur = p.Header.StickyBlur
		view.HeaderShadow = p.Header.StickyShadow
		if fg := strings.TrimSpace(p.Header.StickyTextColor); fg != "" && core.IsSafeCSSValue(fg) {
			view.HeaderHasStickyColor = true
		}
		view.HeaderStyle = buildHeaderStyle(p.Header)
		if ctx != nil && ctx.CSS != nil {
			if cerr := core.ApplyComponentCSSTmpl(ctx.CSS, ".sky-header-shell", layoutslotCSS, nil); cerr != nil {
				panic(fmt.Sprintf("layoutslot 样式解析失败: %v", cerr))
			}
		}
	}
	frame.V = view
	core.DeclareViewFeatures(&view, ctx)
	return frame, nil
}

type Component struct{}

func (c *Component) Type() string { return Type }

func (c *Component) PropsSpec() any { return &props{} }

type props struct {
	Slot    string               `json:"slot" ct:"string,maxlen=32,label=槽位" l10n:"-"`
	BlockID string               `json:"blockId" ct:"string,maxlen=64,sec=content,label=全局块 ID" l10n:"-"`
	Header  *core.HeaderBehavior `json:"header,omitempty"`
}

func decodeProps(node *core.Node) (p props, err error) {
	if len(node.Props) > 0 {
		if err = json.Unmarshal(node.Props, &p); err != nil {
			return p, fmt.Errorf("节点 %s props 反序列化失败: %w", node.ID, err)
		}
	}
	return p, nil
}

func decode(node *core.Node) (p props, err error) {
	p, err = decodeProps(node)
	if err != nil {
		return p, err
	}
	p.Slot = strings.TrimSpace(p.Slot)
	if !IsValidSlot(p.Slot) {
		return p, fmt.Errorf("节点 %s: 未知槽位 %q", node.ID, p.Slot)
	}
	if strings.TrimSpace(p.BlockID) == "" {
		return p, fmt.Errorf("节点 %s: blockId 不能为空", node.ID)
	}
	return p, nil
}

func IsValidSlot(slot string) bool {
	return PositionOf(slot) != 0
}

func PositionOf(slot string) int {
	switch slot {
	case SlotAnnouncement:
		return -20
	case SlotHeader:
		return -10
	case SlotFooter:
		return 10
	case SlotPopup:
		return 200
	default:
		return 0
	}
}

func SlotOf(node *core.Node) (string, error) {
	p, err := decode(node)
	if err != nil {
		return "", err
	}
	return p.Slot, nil
}

func BlockIDOf(node *core.Node) (string, error) {
	p, err := decode(node)
	if err != nil {
		return "", err
	}
	return p.BlockID, nil
}

func NewNode(slot, blockID string) *core.Node {
	return NewNodeWithHeader(slot, blockID, nil)
}

func NewNodeWithHeader(slot, blockID string, header *core.HeaderBehavior) *core.Node {
	raw, _ := json.Marshal(props{Slot: slot, BlockID: blockID, Header: header})
	return &core.Node{
		ID:    "__layout_" + slot,
		Type:  Type,
		Props: raw,
	}
}

func (c *Component) Validate(node *core.Node, ids map[string]bool) (err error) {
	if err = core.ValidateNodeID(node.ID, node.Name, ids); err != nil {
		return err
	}
	if len(node.Children) > 0 {
		return fmt.Errorf("节点 %s: 结构槽位为叶子节点，不允许子节点", node.ID)
	}
	p, derr := decodeProps(node)
	if derr != nil {
		return derr
	}
	// 先查格式与非法值，再区分两种“未完成”：空槽位、合法槽位缺 blockId。
	if err = core.ValidateSpec(&p, node.ID); err != nil {
		return err
	}
	if err = p.Header.Validate(); err != nil {
		return fmt.Errorf("节点 %s: %w", node.ID, err)
	}
	p.Slot = strings.TrimSpace(p.Slot)
	if p.Slot == "" {
		return fmt.Errorf("%w: 节点 %s: 尚未选择槽位", core.ErrIncompleteNode, node.ID)
	}
	if !IsValidSlot(p.Slot) {
		return fmt.Errorf("节点 %s: 未知槽位 %q", node.ID, p.Slot)
	}
	if strings.TrimSpace(p.BlockID) == "" {
		return fmt.Errorf("%w: 节点 %s: 尚未选择全局块", core.ErrIncompleteNode, node.ID)
	}
	return nil
}

//go:embed layoutslot.jet
var layoutslotTemplate string

//go:embed layoutslot.css
var layoutslotCSS string

//go:embed assets/enhance.js
var enhanceJS string

func BuildView(node *core.Node, block core.BlockResolver) (globalref.View, []*core.Node, error) {
	view, roots, err := globalref.BuildView(node, block)
	if view.IsPlaceholder {
		if slot, serr := SlotOf(node); serr == nil {
			view.Slot = slot
		}
	}
	return view, roots, err
}
