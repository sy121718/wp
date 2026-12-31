package builder

import (
	"fmt"
	"math"

	"github.com/google/uuid"
)

// EditorMetadata 只属于编辑文档，不参与访客产物。
type EditorMetadata struct {
	// DesignOrigins 由服务端按节点、属性和值核验，仅供设计接管时识别来源。
	DesignOrigins map[string]string `json:"designOrigins,omitempty"`
	// 整站主题包内独立的内容模板不一定出现在节点引用里。只记录新建资源的标识，供再次打包使用。
	SourceThemeID    string                   `json:"sourceThemeId,omitempty"`
	ThemeTemplateIDs []string                 `json:"themeTemplateIds,omitempty"`
	Guides           map[string][]EditorGuide `json:"guides,omitempty"`
}
type EditorGuide struct {
	ID       string  `json:"id"`
	Axis     string  `json:"axis"`
	Position float64 `json:"position"`
}

func validateEditorMetadata(m *EditorMetadata) error {
	if m == nil {
		return nil
	}
	for key, value := range m.DesignOrigins {
		if len(key) != 22 || len(value) > 29 {
			return fmt.Errorf("设计属性来源无效")
		}
	}
	if m.SourceThemeID != "" && uuid.Validate(m.SourceThemeID) != nil {
		return fmt.Errorf("来源主题标识无效")
	}
	for _, id := range m.ThemeTemplateIDs {
		if uuid.Validate(id) != nil {
			return fmt.Errorf("随主题导入的模板标识无效")
		}
	}
	if len(m.Guides) > 3 {
		return fmt.Errorf("参考线设备数量超限")
	}
	for device, guides := range m.Guides {
		if device != "desktop" && device != "tablet" && device != "mobile" {
			return fmt.Errorf("无效参考线设备: %s", device)
		}
		if len(guides) > 100 {
			return fmt.Errorf("单端参考线超过100条")
		}
		ids := map[string]bool{}
		for _, g := range guides {
			if len(g.ID) == 0 || len(g.ID) > 64 || ids[g.ID] {
				return fmt.Errorf("无效或重复参考线ID")
			}
			ids[g.ID] = true
			if g.Axis != "x" && g.Axis != "y" {
				return fmt.Errorf("无效参考线方向")
			}
			if math.IsNaN(g.Position) || math.IsInf(g.Position, 0) || math.Abs(g.Position) > 1000000 {
				return fmt.Errorf("参考线坐标越界")
			}
		}
	}
	return nil
}
