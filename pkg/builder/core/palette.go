package core

import (
	"fmt"
	"maps"
	"slices"
)

const (
	PaletteCategoryBasic      = "basic"
	PaletteCategoryLayout     = "layout"
	PaletteCategoryTypography = "typography"
	PaletteCategoryMedia      = "media"
	PaletteCategoryNavigation = "navigation"
	PaletteCategoryForm       = "form"
	PaletteCategoryCommerce   = "commerce"
	PaletteCategoryContent    = "content"
	PaletteCategoryMarketing  = "marketing"
)

type PaletteMeta struct {
	MotionParts []string `json:"motionParts,omitempty"`
	// 编辑器用相同的声明筛选可接收替换文字、切换项目的目标。
	WorkflowText   string `json:"workflowText,omitempty"`
	WorkflowSwitch bool   `json:"workflowSwitch,omitempty"`

	Type string `json:"type"`

	DisplayName string `json:"displayName"`

	Hint string `json:"hint"`

	Category string `json:"category"`

	// Icon 与 Keywords 由组件自声明，后端统一导出给编辑器组件库（中英搜索关键词）。
	Icon     string   `json:"icon,omitempty"`
	Keywords []string `json:"keywords,omitempty"`

	DefaultProps map[string]any `json:"defaultProps,omitempty"`

	// ContentKeys 是 DefaultProps 中只服务编辑器插入的内容字段。
	// 服务端校验/编译/发布不会补这些键：没选图、没填正文、没有图集项必须保持为空，
	// 由组件的 incomplete 规则阻断发布；编辑器仍用完整 DefaultProps 给新节点打底。
	ContentKeys []string `json:"-"`

	NeedsEntityContext bool `json:"-"`

	RequiredEntityTypes []string `json:"requiredEntityTypes,omitempty"`
}

type PaletteProvider interface {
	Palette() PaletteMeta
}

func ValidatePaletteMeta(typeName string, spec any, meta PaletteMeta) (err error) {
	if meta.DisplayName == "" {
		return fmt.Errorf("组件库显示名（DisplayName）不能为空")
	}
	switch meta.Category {
	case PaletteCategoryBasic, PaletteCategoryLayout, PaletteCategoryTypography, PaletteCategoryMedia,
		PaletteCategoryNavigation, PaletteCategoryForm, PaletteCategoryCommerce, PaletteCategoryContent,
		PaletteCategoryMarketing:
	default:
		return fmt.Errorf("组件库分组 %q 未知", meta.Category)
	}
	if meta.Type != "" && meta.Type != typeName {
		return fmt.Errorf("组件库元数据的 Type %q 与注册类型 %q 不一致", meta.Type, typeName)
	}
	if len(meta.DefaultProps) == 0 {
		return nil
	}
	names := jsonFieldNames(spec)
	for k := range meta.DefaultProps {
		if !names[k] {
			return fmt.Errorf("默认 Props 的字段 %q 不在组件 Props 中（键名拼错即拒绝）", k)
		}
	}
	for _, k := range meta.ContentKeys {
		if !names[k] {
			return fmt.Errorf("内容默认字段 %q 不在组件 Props 中（键名拼错即拒绝）", k)
		}
		if _, ok := meta.DefaultProps[k]; !ok {
			return fmt.Errorf("内容默认字段 %q 没有对应的 DefaultProps 值", k)
		}
	}
	return nil
}

func PaletteOf(typeName string) (meta PaletteMeta, ok bool) {
	comp, err := Lookup(typeName)
	if err != nil {
		return PaletteMeta{}, false
	}
	pp, isPalette := comp.(PaletteProvider)
	if !isPalette {
		return PaletteMeta{}, false
	}
	meta = pp.Palette()
	meta.WorkflowText = workflowTextKind(typeName)
	meta.WorkflowSwitch = SupportsSync(typeName)
	meta.MotionParts = slices.Sorted(maps.Keys(registry[typeName].motionParts))
	if meta.Type == "" {
		meta.Type = typeName
	}
	if meta.DisplayName == "" || meta.Category == "" {
		return PaletteMeta{}, false
	}
	return meta, true
}
