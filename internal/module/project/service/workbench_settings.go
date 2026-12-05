package projectservice

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/bcrypt"

	projectcontract "go_wp/internal/module/project/contract"
	projectdto "go_wp/internal/module/project/dto"
	"go_wp/pkg/builder"
	json "go_wp/pkg/jsonx"
)

type workbenchSettingsReader interface {
	GetActiveTheme(context.Context, string) (*projectdto.ThemeResp, error)
	StructureTemplateOptions(context.Context, string) ([]projectcontract.StructureTemplateOption, error)
}

// WorkbenchSettings 读取编辑器文档的设置与可用模板，并在需要时计算访问密码哈希。
func WorkbenchSettings(ctx context.Context, projects workbenchSettingsReader, req projectdto.SettingsPanelReq) (projectdto.SettingsViewResp, map[string]any, error) {
	view, overrides := WorkbenchSettingsOf(req.Document)
	var passwordErr error
	if req.AccessPassword != "" {
		patched, hash, err := applyAccessPassword(req.Document, req.AccessPassword)
		passwordErr = err
		if err == nil {
			view, overrides = WorkbenchSettingsOf(patched)
			view.AccessHash = hash
		}
	}
	view.ProjectID = strings.TrimSpace(req.ProjectID)
	entityType := strings.TrimSpace(req.EntityType)
	switch {
	case entityType == "header":
		view.IsHeaderTemplate = true
	case view.ProjectID != "" && entityType == "" && projects != nil:
		view.ShowStructureOverrides = true
		hydrateSettingsStructureOptions(ctx, projects, view.ProjectID, &view)
	}
	return view, overrides, passwordErr
}

func applyAccessPassword(doc json.RawMessage, password string) (json.RawMessage, string, error) {
	if len(password) > builder.MaxAccessPasswordBytes {
		return doc, "", fmt.Errorf("密码过长（上限 %d 字节）", builder.MaxAccessPasswordBytes)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return doc, "", errors.New("密码处理失败，请重试")
	}
	var parsed map[string]any
	if len(doc) > 0 {

		_ = json.Unmarshal(doc, &parsed)
	}
	if parsed == nil {
		parsed = map[string]any{}
	}
	settings, _ := parsed["settings"].(map[string]any)
	if settings == nil {
		settings = map[string]any{}
		parsed["settings"] = settings
	}
	access, _ := settings["access"].(map[string]any)
	if access == nil {
		access = map[string]any{}
		settings["access"] = access
	}
	access["type"] = builder.AccessPassword
	access["passwordHash"] = string(hash)
	out, merr := json.Marshal(parsed)
	if merr != nil {
		return doc, "", errors.New("密码处理失败，请重试")
	}
	return json.RawMessage(out), string(hash), nil
}

// settingsPanelDocument 只解码设置面板读取的文档字段。
type settingsPanelDocument struct {
	Settings struct {
		Layout struct {
			Mode         string `json:"mode"`
			MainLandmark bool   `json:"mainLandmark"`
		} `json:"layout"`
		SEO struct {
			Title             string   `json:"title"`
			Description       string   `json:"description"`
			FocusKeyword      string   `json:"focusKeyword"`
			Canonical         string   `json:"canonical"`
			OGImage           string   `json:"ogImage"`
			SchemaType        string   `json:"schemaType"`
			RobotsIndex       string   `json:"robotsIndex"`
			RobotsFollow      string   `json:"robotsFollow"`
			SecondaryKeywords []string `json:"secondaryKeywords"`
			Intent            string   `json:"intent"`
		} `json:"seo"`
		ThemeOverride map[string]any `json:"themeOverride"`
		Access        struct {
			Type         string `json:"type"`
			PasswordHash string `json:"passwordHash"`
		} `json:"access"`
		StructureOverride *builder.StructureOverride `json:"structureOverride"`
		HeaderBehavior    *builder.HeaderBehavior    `json:"headerBehavior"`
	} `json:"settings"`
}

// WorkbenchSettingsOf 提取设置面板和 SEO 面板共用的文档事实。
func WorkbenchSettingsOf(doc json.RawMessage) (projectdto.SettingsViewResp, map[string]any) {
	var parsed settingsPanelDocument
	_ = json.Unmarshal(doc, &parsed)
	mode := parsed.Settings.Layout.Mode
	if mode == "" {
		mode = "full"
	}
	intent := parsed.Settings.SEO.Intent
	if intent == "" {
		intent = "informational"
	}

	accessType := parsed.Settings.Access.Type
	if accessType == "" {
		accessType = "public"
	}
	resp := projectdto.SettingsViewResp{
		LayoutMode:        mode,
		MainLandmark:      parsed.Settings.Layout.MainLandmark,
		SEOTitle:          parsed.Settings.SEO.Title,
		SEODescription:    parsed.Settings.SEO.Description,
		FocusKeyword:      parsed.Settings.SEO.FocusKeyword,
		Canonical:         parsed.Settings.SEO.Canonical,
		OGImage:           parsed.Settings.SEO.OGImage,
		SchemaType:        parsed.Settings.SEO.SchemaType,
		RobotsIndex:       parsed.Settings.SEO.RobotsIndex,
		RobotsFollow:      parsed.Settings.SEO.RobotsFollow,
		SecondaryKeywords: strings.Join(parsed.Settings.SEO.SecondaryKeywords, " "),
		Intent:            intent,
		AccessType:        accessType,

		AccessPasswordSet: strings.TrimSpace(parsed.Settings.Access.PasswordHash) != "",
	}
	applySettingsStructure(&resp, parsed.Settings.StructureOverride, parsed.Settings.HeaderBehavior)
	return resp, parsed.Settings.ThemeOverride
}

func applySettingsStructure(resp *projectdto.SettingsViewResp, ov *builder.StructureOverride, hb *builder.HeaderBehavior) {
	if ov != nil {
		resp.HeaderOverride = strings.TrimSpace(ov.HeaderTemplateID)
		resp.FooterOverride = strings.TrimSpace(ov.FooterTemplateID)
		resp.AnnouncementOverride = strings.TrimSpace(ov.AnnouncementTemplateID)
		resp.PopupOverride = strings.TrimSpace(ov.PopupTemplateID)
		resp.HeaderOverlapOverride = strings.TrimSpace(ov.HeaderOverlap)
		resp.HeaderStickyOverride = strings.TrimSpace(ov.HeaderSticky)
	}
	if hb != nil {
		resp.HeaderOverlap = hb.Overlap
		resp.HeaderStickyMode = strings.TrimSpace(hb.StickyMode)
		resp.HeaderStickyBg = strings.TrimSpace(hb.StickyBg)
		resp.HeaderStickyTextColor = strings.TrimSpace(hb.StickyTextColor)
		resp.HeaderStickyBlur = hb.StickyBlur
		resp.HeaderStickyShadow = hb.StickyShadow
		resp.HeaderScrollThreshold = hb.ScrollThresholdPx
	}
	if resp.HeaderStickyMode == "" {
		resp.HeaderStickyMode = "off"
	}
	if resp.HeaderScrollThreshold <= 0 {
		resp.HeaderScrollThreshold = 80
	}
}

func hydrateSettingsStructureOptions(ctx context.Context, projects workbenchSettingsReader, projectID string, resp *projectdto.SettingsViewResp) {
	if projects == nil || resp == nil || strings.TrimSpace(projectID) == "" {
		return
	}
	themeSlotIDs := map[string]string{}
	if theme, err := projects.GetActiveTheme(ctx, projectID); err == nil && theme != nil && len(theme.Settings) > 0 {
		var s struct {
			HeaderTemplateID string            `json:"headerTemplateId"`
			FooterTemplateID string            `json:"footerTemplateId"`
			SlotTemplates    map[string]string `json:"slotTemplates"`
		}
		if json.Unmarshal(theme.Settings, &s) == nil {
			themeSlotIDs["header"] = strings.TrimSpace(s.HeaderTemplateID)
			themeSlotIDs["footer"] = strings.TrimSpace(s.FooterTemplateID)
			themeSlotIDs["announcement"] = strings.TrimSpace(s.SlotTemplates["announcement"])
			themeSlotIDs["popup"] = strings.TrimSpace(s.SlotTemplates["popup"])
		}
	}
	opts, err := projects.StructureTemplateOptions(ctx, projectID)
	if err != nil {
		return
	}
	for _, o := range opts {
		item := projectdto.StructureTemplateOptionResp{ID: o.ID, Name: o.Name}
		switch o.EntityType {
		case "header":
			if o.ID == themeSlotIDs["header"] {
				resp.ThemeHeaderName = o.Name
			}
			item.Selected = o.ID == resp.HeaderOverride
			resp.HeaderOptions = append(resp.HeaderOptions, item)
		case "footer":
			if o.ID == themeSlotIDs["footer"] {
				resp.ThemeFooterName = o.Name
			}
			item.Selected = o.ID == resp.FooterOverride
			resp.FooterOptions = append(resp.FooterOptions, item)
		case "announcement":
			if o.ID == themeSlotIDs["announcement"] {
				resp.ThemeAnnouncementName = o.Name
			}
			item.Selected = o.ID == resp.AnnouncementOverride
			resp.AnnouncementOptions = append(resp.AnnouncementOptions, item)
		case "popup":
			if o.ID == themeSlotIDs["popup"] {
				resp.ThemePopupName = o.Name
			}
			item.Selected = o.ID == resp.PopupOverride
			resp.PopupOptions = append(resp.PopupOptions, item)
		}
	}
}
