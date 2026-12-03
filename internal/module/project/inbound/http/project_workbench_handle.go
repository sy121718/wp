package projecthttp

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"

	projectcontract "go_wp/internal/module/project/contract"
	projectdto "go_wp/internal/module/project/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/builder"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/response"
	seoscore "go_wp/pkg/seo"
	"go_wp/pkg/seo/scoreview"
	pageview "go_wp/pkg/view"
)

const (
	GlobalPanelFragmentTemplate   = "fragments/global_panel"
	SettingsPanelFragmentTemplate = "fragments/settings_panel"
	SeoScoreFragmentTemplate      = "fragments/seo_score"
)

func requestScoreLang(c *gin.Context) string {
	return response.RequestLanguage(c)
}

var themeOverrideKinds = map[string]bool{"color": true}

func themeOverrideFields(overrides map[string]any) []projectdto.ThemeOverrideFieldResp {
	var out []projectdto.ThemeOverrideFieldResp
	for _, g := range themeFieldGroups {
		for _, f := range g.Fields {
			if !themeOverrideKinds[f.Kind] {
				continue
			}
			out = append(out, projectdto.ThemeOverrideFieldResp{
				Label: g.Title + " · " + f.Label,
				Path:  "settings.themeOverride." + f.Path,
				Value: propString(overrides, f.Path),
			})
		}
	}
	return out
}

type scoreView = scoreview.View

type workbenchPanelHandle struct {
	projects projectcontract.ProjectService
}

// WorkbenchSettingsPanel 是复杂编辑器面板：输入是明确 JSON 对象（整份编辑器文档），
// 输出是 HTML 片段。用显式 JSON 绑定声明唯一输入协议，不按 Content-Type 自动选择。
func WorkbenchSettingsPanel(c *gin.Context) {
	(&workbenchPanelHandle{}).SettingsPanel(c)
}

func (h *workbenchPanelHandle) SettingsPanel(c *gin.Context) {
	// 原生 JSON 绑定：面板只收 application/json，不按 Content-Type 自动选择。
	req, err := binding.ParseJSON[projectdto.SettingsPanelReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "project", err)
		return
	}
	pageview.RenderBare(c, SettingsPanelFragmentTemplate, h.panelView(c.Request.Context(), *req))
}

// panelView 补齐当前编辑对象和工程可用的结构覆盖选项。
func (h *workbenchPanelHandle) panelView(ctx context.Context, req projectdto.SettingsPanelReq) *projectdto.SettingsPanelView {
	view := settingsPanelViewOf(req)
	resp := view.Settings.(projectdto.SettingsViewResp)
	resp.ProjectID = strings.TrimSpace(req.ProjectID)
	entityType := strings.TrimSpace(req.EntityType)
	switch {
	case entityType == "header":
		resp.IsHeaderTemplate = true
	case resp.ProjectID != "" && entityType == "" && h != nil && h.projects != nil:
		resp.ShowStructureOverrides = true
		hydrateSettingsStructureOptions(ctx, h.projects, resp.ProjectID, &resp)
	}
	view.Settings = resp
	return view
}

// settingsPanelViewOf 由整份文档与（可选的）新访问密码构造面板视图。
// 密码只在服务端 bcrypt，回填的是哈希；明文不进文档、不进响应。
func settingsPanelViewOf(req projectdto.SettingsPanelReq) *projectdto.SettingsPanelView {
	view := settingsViewOf(req.Document)
	if pwd := req.AccessPassword; pwd != "" {
		patched, hash, err := applyAccessPassword(req.Document, pwd)
		if err != nil {
			view.AccessError = err.Error()
		} else {
			view = settingsViewOf(patched)
			view.AccessHash = hash
		}
	}
	return &projectdto.SettingsPanelView{Settings: view}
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

func WorkbenchSeoScorePanel(c *gin.Context) {
	req, err := binding.ParseJSON[projectdto.SeoScorePanelReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "project", err)
		return
	}
	pageview.RenderBare(c, SeoScoreFragmentTemplate, &projectdto.SeoScorePanelView{Score: scoreViewOf(req.Document, req.URL, requestScoreLang(c), projectTr(c))})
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

func settingsViewOf(doc json.RawMessage) projectdto.SettingsViewResp {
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
		ThemeOverrides:    themeOverrideFields(parsed.Settings.ThemeOverride),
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

func hydrateSettingsStructureOptions(ctx context.Context, projects projectcontract.ProjectService, projectID string, resp *projectdto.SettingsViewResp) {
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

func scoreViewOf(doc json.RawMessage, pageURL, lang string, _ ...func(key, fallback string) string) scoreView {
	if len(doc) == 0 {
		return scoreView{}
	}
	res, err := seoscore.ScoreDocument(doc, pageURL, lang)
	if err != nil || res == nil {
		return scoreView{}
	}
	sv := scoreview.Of(res)

	settings := settingsViewOf(doc)
	sv.SerpTitle = settings.SEOTitle
	sv.HasSerpTitle = strings.TrimSpace(settings.SEOTitle) != ""
	sv.SerpDesc = settings.SEODescription
	sv.HasSerpDesc = strings.TrimSpace(settings.SEODescription) != ""
	sv.SerpURL = pageURL
	if strings.TrimSpace(pageURL) == "" {
		sv.SerpURL = "https://example.com/page"
	}
	sv.HasSerpURL = true
	return sv
}
func WorkbenchGlobalPanel(c *gin.Context) {
	req, err := binding.ParseJSON[projectdto.GlobalPanelReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "project", err)
		return
	}
	pageview.RenderBare(c, GlobalPanelFragmentTemplate, globalPanelViewOf(*req))
}

// globalPanelViewOf 由主题标识与该主题的设置对象构造面板视图。
// 未挂主题时给空态（ThemeID 为空），由模板显示「未挂接主题」提示。
//
// 面板只负责渲染设置文档里的设计令牌；页眉/页脚/公告槽这些**面板不渲染**的
// 绑定事实必须原样带回去再提交 —— 保存端点是整份主题设置，缺键会被当成
// 「本页未编辑」而按零值覆盖。
func globalPanelViewOf(req projectdto.GlobalPanelReq) *projectdto.GlobalPanelView {
	themeID := strings.TrimSpace(req.ThemeID)
	if themeID == "" {
		return &projectdto.GlobalPanelView{ThemeID: ""}
	}
	var settings map[string]any
	if len(req.Settings) > 0 {
		_ = json.Unmarshal(req.Settings, &settings)
	}
	view := &projectdto.GlobalPanelView{ThemeID: themeID, Groups: buildThemeGroups(settings)}
	view.HeaderTemplateID = propString(settings, "headerTemplateId")
	view.FooterTemplateID = propString(settings, "footerTemplateId")
	if slots, ok := settings["slotTemplates"].(map[string]any); ok {
		slotMap := map[string]string{}
		for k, raw := range slots {
			if s, ok := raw.(string); ok && strings.TrimSpace(s) != "" {
				slotMap[k] = strings.TrimSpace(s)
			}
		}
		if len(slotMap) > 0 {
			view.SlotTemplates = slotMap
		}
	}
	return view
}
