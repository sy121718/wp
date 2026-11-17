package projecthttp

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"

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

type settingsView struct {
	LayoutMode        string
	MainLandmark      bool
	SEOTitle          string
	SEODescription    string
	FocusKeyword      string
	Canonical         string
	OGImage           string
	SchemaType        string
	RobotsIndex       string
	RobotsFollow      string
	SecondaryKeywords string
	Intent            string

	ThemeOverrides []themeOverrideFieldView

	AccessType string

	AccessPasswordSet bool

	AccessHash string

	AccessError string
}

type themeOverrideFieldView struct {
	Label string

	Path string

	Value string
}

var themeOverrideKinds = map[string]bool{"color": true}

func themeOverrideFields(overrides map[string]any) []themeOverrideFieldView {
	var out []themeOverrideFieldView
	for _, g := range themeFieldGroups {
		for _, f := range g.Fields {
			if !themeOverrideKinds[f.Kind] {
				continue
			}
			out = append(out, themeOverrideFieldView{
				Label: g.Title + " · " + f.Label,
				Path:  "settings.themeOverride." + f.Path,
				Value: themePathString(overrides, f.Path),
			})
		}
	}
	return out
}

func themePathString(obj map[string]any, path string) string {
	var cur any = obj
	for _, seg := range strings.Split(path, ".") {
		m, ok := cur.(map[string]any)
		if !ok {
			return ""
		}
		cur, ok = m[seg]
		if !ok {
			return ""
		}
	}
	s, _ := cur.(string)
	return s
}

type scoreView = scoreview.View

// WorkbenchSettingsPanel 是复杂编辑器面板：输入是明确 JSON 对象（整份编辑器文档），
// 输出是 HTML 片段。用显式 JSON 绑定声明唯一输入协议，不按 Content-Type 自动选择。
func WorkbenchSettingsPanel(c *gin.Context) {
	// 原生 JSON 绑定：面板只收 application/json，不按 Content-Type 自动选择。
	req, err := binding.ParseJSON[projectdto.SettingsPanelReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "project", err)
		return
	}
	pageview.RenderBare(c, SettingsPanelFragmentTemplate, settingsPanelViewOf(*req))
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

func settingsViewOf(doc json.RawMessage) settingsView {
	var parsed struct {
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
		} `json:"settings"`
	}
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
	return settingsView{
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
	view.HeaderBlockID = propString(settings, "headerBlockId")
	view.FooterBlockID = propString(settings, "footerBlockId")
	if slots, ok := settings["slots"].(map[string]any); ok {
		view.AnnouncementBlockID, _ = slots["announcement"].(string)
	}
	return view
}
