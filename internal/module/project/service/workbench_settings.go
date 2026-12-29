package projectservice

import (
	"context"
	projectenums "go_wp/internal/module/project/enums"
	"go_wp/pkg/facing"
	"go_wp/pkg/seo"
	"go_wp/pkg/seo/scoreview"
	"strings"

	"golang.org/x/crypto/bcrypt"

	projectcontract "go_wp/internal/module/project/contract"
	projectdto "go_wp/internal/module/project/dto"
	"go_wp/pkg/builder"
	"go_wp/pkg/crypto"
	json "go_wp/pkg/jsonx"
)

type workbenchSettingsReader interface {
	GetTheme(context.Context, string) (*projectdto.ThemeResp, error)
	StructureTemplateOptions(context.Context, string) ([]projectcontract.StructureTemplateOption, error)
}

// WorkbenchSettings 只把本次新设的密码哈希送回编辑器，不回显已保存的哈希。
func WorkbenchSettings(ctx context.Context, projects workbenchSettingsReader, sites projectcontract.SiteReader, req projectdto.SettingsPanelReq) (*projectdto.SettingsPanelView, error) {
	view := settingsOf(req.Document)
	if req.AccessPassword != "" {
		if len(req.AccessPassword) > builder.MaxAccessPasswordBytes {
			err := projectenums.Err(projectenums.ErrPanelPassword)
			return nil, facing.WithFields(err, map[string]facing.Msg{"accessPassword": {Key: projectenums.ErrPanelPassword}})
		}
		hash, err := crypto.HashPasswordContext(ctx, req.AccessPassword, bcrypt.DefaultCost)
		if err != nil {
			return nil, err
		}
		view.AccessPasswordSet = true
		view.AccessType = builder.AccessPassword
		view.AccessHash = string(hash)
	}
	view.ProjectID = strings.TrimSpace(req.ProjectID)
	entityType := strings.TrimSpace(req.EntityType)
	switch {
	case entityType == "header":
		view.IsHeaderTemplate = true
	case view.ProjectID != "" && entityType == "" && projects != nil:
		var bindings builder.StructureBindings
		// 有站点的页面只从该站点副本取值，不从来源主题或默认站点推测。
		if sid := strings.TrimSpace(req.SiteID); sid != "" {
			if sites == nil {
				return nil, projectenums.Err(projectenums.ErrInvalidParam)
			}
			site, err := sites.GetSite(ctx, view.ProjectID, sid)
			if err != nil {
				return nil, err
			}
			if site == nil || site.ID != sid || site.ProjectID != view.ProjectID {
				return nil, projectenums.Err(projectenums.ErrInvalidParam)
			}
			if len(site.Appearance) > 0 && json.Unmarshal(site.Appearance, &bindings) != nil {
				return nil, ErrInvalidThemeSettings
			}
		} else if id := strings.TrimSpace(req.ThemeID); id != "" {
			theme, err := projects.GetTheme(ctx, id)
			if err != nil {
				return nil, err
			}
			if theme == nil || theme.ProjectID != view.ProjectID || theme.ID != id {
				return nil, ErrThemeNotFound
			}
			if len(theme.Settings) > 0 && json.Unmarshal(theme.Settings, &bindings) != nil {
				return nil, ErrInvalidThemeSettings
			}
		}
		opts, err := projects.StructureTemplateOptions(ctx, view.ProjectID)
		if err != nil {
			return nil, err
		}
		view.ShowStructureOverrides = true
		groups := structureChoices(opts, bindings)
		view.HeaderOptions, view.ThemeHeaderName = groups["header"].options, groups["header"].name
		view.FooterOptions, view.ThemeFooterName = groups["footer"].options, groups["footer"].name
		view.AnnouncementOptions, view.ThemeAnnouncementName = groups["announcement"].options, groups["announcement"].name
		view.PopupOptions, view.ThemePopupName = groups["popup"].options, groups["popup"].name
	}
	return &projectdto.SettingsPanelView{Settings: view}, nil
}

func WorkbenchScore(req projectdto.SeoScorePanelReq, lang string) *projectdto.SeoScorePanelView {
	panel := &projectdto.SeoScorePanelView{}
	if len(req.Document) == 0 {
		return panel
	}
	res, err := seo.ScoreDocument(req.Document, req.URL, lang)
	if err != nil || res == nil {
		return panel
	}
	sv := scoreview.Of(res)
	settings := settingsOf(req.Document)
	sv.SerpTitle = settings.SEOTitle
	sv.HasSerpTitle = strings.TrimSpace(sv.SerpTitle) != ""
	sv.SerpDesc = settings.SEODescription
	sv.HasSerpDesc = strings.TrimSpace(sv.SerpDesc) != ""
	sv.SerpURL = strings.TrimSpace(req.URL)
	sv.HasSerpURL = sv.SerpURL != ""
	panel.Score = sv
	return panel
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
		Access struct {
			Type         string `json:"type"`
			PasswordHash string `json:"passwordHash"`
		} `json:"access"`
		StructureOverride *builder.StructureOverride `json:"structureOverride"`
		HeaderBehavior    *builder.HeaderBehavior    `json:"headerBehavior"`
	} `json:"settings"`
}

// settingsOf 提取设置面板和 SEO 面板共用的文档事实。
func settingsOf(doc json.RawMessage) projectdto.SettingsViewResp {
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
	return resp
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
