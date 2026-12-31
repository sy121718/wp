package contenttemplateservice

import (
	"go_wp/internal/builder/extensions/presets"
	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
)

// StructurePresetGroups 提供去重结构组与全部样式变体；不向浏览器发送权威文档。
func StructurePresetGroups() (headers, footers []contenttemplatedto.ContentTemplatePresetGroup, err error) {
	options, err := presets.StructurePresetOptions()
	if err != nil {
		return nil, nil, err
	}
	groups := map[string][]contenttemplatedto.ContentTemplatePresetGroup{}
	positions := map[string]int{}
	for _, option := range options {
		key := option.Role + "/" + option.Group
		pos, exists := positions[key]
		if !exists {
			pos = len(groups[option.Role])
			positions[key] = pos
			groups[option.Role] = append(groups[option.Role], contenttemplatedto.ContentTemplatePresetGroup{ID: option.Group, Name: option.Label})
		}
		groups[option.Role][pos].Presets = append(groups[option.Role][pos].Presets,
			contenttemplatedto.ContentTemplatePresetOption{Key: option.Key, Version: option.Version, Label: option.Label})
	}
	return groups["header"], groups["footer"], nil
}
