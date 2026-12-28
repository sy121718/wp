package mailservice

import (
	"context"
	_ "embed"

	maildto "go_wp/internal/module/mail/dto"
	json "go_wp/pkg/jsonx"
)

// TemplatePreset 是一套内置模板预设：名称 key 与可直接编译的 body_json。
type TemplatePreset struct {
	Key      string       `json:"key"`
	NameKey  string       `json:"nameKey"`
	Category string       `json:"category"`
	Body     TemplateTree `json:"body"`
}

// 预设是可编辑的邮件文档，使用与用户保存的模板相同的节点结构。
//
//go:embed mail_template_presets.json
var templatePresetData []byte

func templatePresets() ([]TemplatePreset, error) {
	var presets []TemplatePreset
	if err := json.Unmarshal(templatePresetData, &presets, json.RejectUnknownMembers(true)); err != nil {
		return nil, err
	}
	return presets, nil
}

// ListTemplatePresets 列出内置预设（含可直接渲染的 body_json），供新建模板时选择。
func (s *Service) ListTemplatePresets(ctx context.Context) ([]maildto.TemplatePresetItem, error) {
	presets, err := templatePresets()
	if err != nil {
		return nil, err
	}
	out := make([]maildto.TemplatePresetItem, 0, len(presets))
	for _, p := range presets {
		body, err := json.Marshal(p.Body)
		if err != nil {
			return nil, err
		}
		out = append(out, maildto.TemplatePresetItem{
			Key: p.Key, NameKey: p.NameKey, Category: p.Category, BodyJSON: body,
		})
	}
	return out, nil
}
