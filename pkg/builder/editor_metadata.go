package builder

import (
	"fmt"
	"math"
)

// EditorMetadata 只属于编辑文档，不参与访客产物。
type EditorMetadata struct {
	Guides map[string][]EditorGuide `json:"guides,omitempty"`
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
