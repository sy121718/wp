package pipeline

import (
	"context"
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"

	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/builder"
	"go_wp/pkg/builder/components/layoutslot"
	"go_wp/pkg/logger"
)

func MergeActiveThemeIntoDocument(ctx context.Context, project projectcontract.ProjectReader, projectID string, doc json.RawMessage) (json.RawMessage, error) {
	pageStructure, perr := ParseStructureBindings(doc)
	if perr != nil {
		pageStructure = builder.StructureBindings{}
	}
	override, _ := ParseStructureOverride(doc)
	if project == nil {
		return mergeThemeAbsent(doc, pageStructure, override)
	}
	theme, err := project.GetActiveTheme(ctx, projectID)
	if err != nil || theme == nil {
		return mergeThemeAbsent(doc, pageStructure, override)
	}

	var themeSettings struct {
		HeaderTemplate string            `json:"headerTemplateId"`
		FooterTemplate string            `json:"footerTemplateId"`
		SlotTemplates  map[string]string `json:"slotTemplates"`
	}
	if len(theme.Settings) > 0 {
		if err := json.Unmarshal(theme.Settings, &themeSettings); err != nil {
			logger.Scene("build").With("err", err).Warn("主题设置解析失败")
			return mergeThemeAbsent(doc, pageStructure, override)
		}
	}
	themeSnapshot := json.RawMessage(`{}`)
	if merged := builder.MergeThemeRawJSON(theme.Settings, themeOverrideOf(doc)); len(merged) > 0 {
		themeSnapshot = merged
	}
	if doc, err = mergeSettingsKey(doc, "theme", themeSnapshot); err != nil {
		return nil, err
	}
	merged := MergeStructureWithOverride(pageStructure, builder.StructureBindings{
		HeaderTemplateID: themeSettings.HeaderTemplate,
		FooterTemplateID: themeSettings.FooterTemplate,
		SlotTemplates:    themeSettings.SlotTemplates,
	}, override)
	structureJSON, _ := json.Marshal(structureFields(merged))
	return mergeSettingsKey(doc, "structure", structureJSON)
}

func resolveSlotOverride(overrideVal, fallback string) string {
	v := strings.TrimSpace(overrideVal)
	if v == builder.StructureSlotHidden {
		return ""
	}
	if v != "" {
		return v
	}
	return strings.TrimSpace(fallback)
}

// MergeStructureWithOverride 按单页覆写（跟随主题 / 本页隐藏 / 指定模板）与主题默认归并最终结构绑定。
func MergeStructureWithOverride(page, theme builder.StructureBindings, override *builder.StructureOverride) builder.StructureBindings {
	if override == nil {
		return MergeStructureBindings(page, theme)
	}
	out := builder.StructureBindings{
		HeaderTemplateID: resolveSlotOverride(override.HeaderTemplateID, theme.HeaderTemplateID),
		FooterTemplateID: resolveSlotOverride(override.FooterTemplateID, theme.FooterTemplateID),
	}
	mergedTpl := MergeStructureBindings(page, theme).SlotTemplates
	if mergedTpl == nil {
		mergedTpl = map[string]string{}
	}
	named := map[string]string{
		layoutslot.SlotAnnouncement: override.AnnouncementTemplateID,
		layoutslot.SlotPopup:        override.PopupTemplateID,
	}
	for slot, ov := range named {
		res := resolveSlotOverride(ov, theme.SlotTemplates[slot])
		if res == "" {
			delete(mergedTpl, slot)
		} else {
			mergedTpl[slot] = res
		}
	}
	if len(mergedTpl) > 0 {
		out.SlotTemplates = mergedTpl
	}
	return out
}

func MergeStructureBindings(page, theme builder.StructureBindings) builder.StructureBindings {
	out := builder.StructureBindings{
		HeaderTemplateID: page.HeaderTemplateID,
		FooterTemplateID: page.FooterTemplateID,
	}
	if out.HeaderTemplateID == "" {
		out.HeaderTemplateID = theme.HeaderTemplateID
	}
	if out.FooterTemplateID == "" {
		out.FooterTemplateID = theme.FooterTemplateID
	}

	mergedTpl := map[string]string{}
	for slot, id := range theme.SlotTemplates {
		if id != "" {
			mergedTpl[slot] = id
		}
	}
	for slot, id := range page.SlotTemplates {
		if id != "" {
			mergedTpl[slot] = id
		}
	}
	if len(mergedTpl) > 0 {
		out.SlotTemplates = mergedTpl
	}
	return out
}

func structureFields(b builder.StructureBindings) map[string]any {
	fields := map[string]any{}
	if b.HeaderTemplateID != "" {
		fields["headerTemplateId"] = b.HeaderTemplateID
	}
	if b.FooterTemplateID != "" {
		fields["footerTemplateId"] = b.FooterTemplateID
	}
	if len(b.SlotTemplates) > 0 {
		fields["slotTemplates"] = b.SlotTemplates
	}
	return fields
}

func mergeThemeAbsent(doc json.RawMessage, pageStructure builder.StructureBindings, override *builder.StructureOverride) (json.RawMessage, error) {
	var err error
	if doc, err = mergeSettingsKey(doc, "theme", json.RawMessage(`{}`)); err != nil {
		return nil, err
	}
	eff := MergeStructureWithOverride(pageStructure, builder.StructureBindings{}, override)
	structureJSON, _ := json.Marshal(structureFields(eff))
	return mergeSettingsKey(doc, "structure", structureJSON)
}

func ParseStructureOverride(docJSON []byte) (*builder.StructureOverride, error) {
	var page struct {
		Settings struct {
			StructureOverride *builder.StructureOverride `json:"structureOverride"`
		} `json:"settings"`
	}
	if err := json.Unmarshal(docJSON, &page); err != nil {
		return nil, err
	}
	return page.Settings.StructureOverride, nil
}

func ParseStructureBindings(docJSON []byte) (builder.StructureBindings, error) {
	var page struct {
		Settings struct {
			Structure builder.StructureBindings `json:"structure"`
		} `json:"settings"`
	}
	if err := json.Unmarshal(docJSON, &page); err != nil {
		return builder.StructureBindings{}, err
	}
	return page.Settings.Structure, nil
}

func themeOverrideOf(doc json.RawMessage) json.RawMessage {
	var page struct {
		Settings struct {
			ThemeOverride json.RawMessage `json:"themeOverride"`
		} `json:"settings"`
	}
	if err := json.Unmarshal(doc, &page); err != nil {
		return nil
	}
	return page.Settings.ThemeOverride
}

func mergeSettingsKey(doc json.RawMessage, key string, value json.RawMessage) (json.RawMessage, error) {
	// 保留文档全部顶层键（含 editor 画布参考线等元数据），只改 settings[key]。
	out := map[string]json.RawMessage{}
	if len(doc) > 0 {
		if err := json.Unmarshal(doc, &out); err != nil {
			return nil, fmt.Errorf("页面文档解析失败: %w", err)
		}
	}
	settings := map[string]json.RawMessage{}
	if raw, ok := out["settings"]; ok && len(raw) > 0 && string(raw) != "null" {
		if err := json.Unmarshal(raw, &settings); err != nil {
			return nil, fmt.Errorf("页面 settings 解析失败: %w", err)
		}
	}
	settings[key] = value
	settingsBytes, err := json.Marshal(settings)
	if err != nil {
		return nil, err
	}
	out["settings"] = settingsBytes
	return json.Marshal(out)
}
