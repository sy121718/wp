package button

import (
	"bytes"
	"fmt"

	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
)

// PreDecodeLegacy 只在读取旧按钮时迁移，保留显式关闭与其它高级设置。
func (*Props) PreDecodeLegacy(raw json.RawMessage) (json.RawMessage, error) {
	if !bytes.Contains(raw, []byte(`"magnetic"`)) && !bytes.Contains(raw, []byte(`"hoverLift"`)) {
		return raw, nil
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, err
	}
	magnetic, hasMagnetic := fields["magnetic"]
	lift, hasLift := fields["hoverLift"]
	if !hasMagnetic && !hasLift {
		return raw, nil
	}
	var magnet bool
	if hasMagnetic {
		if err := json.Unmarshal(magnetic, &magnet); err != nil {
			return nil, fmt.Errorf("旧按钮磁吸配置无效: %w", err)
		}
		delete(fields, "magnetic")
	}
	if hasLift {
		if _, exists := fields["hoverTranslateY"]; !exists {
			fields["hoverTranslateY"] = lift
		}
		delete(fields, "hoverLift")
	}
	next, err := json.Marshal(fields)
	if err != nil || !magnet {
		return next, err
	}
	return core.MergePropsDefaults(next, map[string]any{
		"advanced": map[string]any{"interaction": map[string]any{"pointerEffect": "magnet"}},
	})
}
