package livechatservice

import (
	"context"
	"strings"

	livechatdto "go_wp/internal/module/livechat/dto"
	livechatenums "go_wp/internal/module/livechat/enums"
	livechatmodel "go_wp/internal/module/livechat/model"
	"go_wp/pkg/clock"
	json "go_wp/pkg/jsonx"
)

func defaultSettingsEntity(projectID string) *livechatmodel.SettingsEntity {
	kw, _ := json.Marshal([]string{"人工", "客服", "转人工", "投诉", "报价"})
	return &livechatmodel.SettingsEntity{
		ProjectID:              projectID,
		Enabled:                false,
		WidgetTitle:            "在线客服",
		WelcomeText:            "您好！请问有什么可以帮您的？",
		ThemeColor:             "#2563eb",
		Position:               livechatenums.PositionBottomRight,
		HandoffEnabled:         true,
		RoleCode:               "sales",
		FirstReplyTimeoutSec:   60,
		MaxConcurrent:          5,
		MaxConsecutiveTimeouts: 2,
		DailyAITokenBudget:     200000,
		HandoffKeywordsJSON:    kw,
	}
}

func parseKeywordsJSON(raw []byte) []string {
	var out []string
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &out)
	}
	return out
}

func splitKeywords(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	normalized := strings.ReplaceAll(raw, "，", ",")
	parts := strings.Split(normalized, ",")
	seen := make(map[string]struct{}, len(parts))
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if _, ok := seen[p]; ok {
			continue
		}
		seen[p] = struct{}{}
		out = append(out, p)
	}
	return out
}

// GetSettings 读取指定工程的在线客服配置，无记录时返回出厂默认值。
func (s *Service) GetSettings(ctx context.Context, projectID string) (*livechatdto.SettingsResp, error) {
	pid, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	return s.settingsForProject(ctx, pid)
}

func (s *Service) settingsForProject(ctx context.Context, pid string) (*livechatdto.SettingsResp, error) {
	row, err := s.settings.Get(ctx, pid)
	if err != nil {
		return nil, err
	}
	if row == nil {
		row = defaultSettingsEntity(pid)
	}
	return toSettingsResp(row), nil
}

// PublicConfig 为公开悬浮球与静态构建环节提供安全外观配置。
func (s *Service) PublicConfig(ctx context.Context, projectID string) (*livechatdto.PublicWidgetConfigResp, error) {
	st, err := s.GetSettings(ctx, projectID)
	if err != nil {
		return nil, err
	}
	return &livechatdto.PublicWidgetConfigResp{
		ProjectID:      st.ProjectID,
		Enabled:        st.Enabled,
		WidgetTitle:    st.WidgetTitle,
		WelcomeText:    st.WelcomeText,
		ThemeColor:     st.ThemeColor,
		Position:       st.Position,
		HandoffEnabled: st.HandoffEnabled,
	}, nil
}

// SaveSettings 保存客服设置并同步 modules.livechat.enabled 给静态发布编译器使用。
func (s *Service) SaveSettings(ctx context.Context, req *livechatdto.SettingsSaveReq) (*livechatdto.SettingsResp, error) {
	if req == nil {
		return nil, livechatenums.Err(livechatenums.ErrLcBadParam)
	}
	if err := req.Validate(); err != nil {
		return nil, err
	}
	pid, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	def := defaultSettingsEntity(pid)
	title := strings.TrimSpace(req.WidgetTitle)
	if title == "" {
		title = def.WidgetTitle
	}
	welcome := strings.TrimSpace(req.WelcomeText)
	if welcome == "" {
		welcome = def.WelcomeText
	}
	color := strings.TrimSpace(req.ThemeColor)
	if color == "" {
		color = def.ThemeColor
	}
	pos := strings.TrimSpace(req.Position)
	if pos == "" {
		pos = def.Position
	}
	roleCode := strings.TrimSpace(req.RoleCode)
	if roleCode == "" {
		roleCode = def.RoleCode
	}
	timeoutSec := req.FirstReplyTimeoutSec
	if timeoutSec < 0 {
		timeoutSec = 0
	}
	maxConc := req.MaxConcurrent
	if maxConc <= 0 {
		maxConc = def.MaxConcurrent
	}
	maxTimeouts := req.MaxConsecutiveTimeouts
	if maxTimeouts <= 0 {
		maxTimeouts = def.MaxConsecutiveTimeouts
	}
	budget := req.DailyAIBudget
	if budget < 0 {
		budget = def.DailyAITokenBudget
	}
	keywords := splitKeywords(req.HandoffKeywordsRaw)
	if len(keywords) == 0 {
		keywords = parseKeywordsJSON(def.HandoffKeywordsJSON)
	}
	kwJSON, _ := json.Marshal(keywords)

	entity := &livechatmodel.SettingsEntity{
		ProjectID:              pid,
		Enabled:                req.Enabled,
		WidgetTitle:            title,
		WelcomeText:            welcome,
		ThemeColor:             color,
		Position:               pos,
		HandoffEnabled:         req.HandoffEnabled,
		RoleCode:               roleCode,
		FirstReplyTimeoutSec:   timeoutSec,
		MaxConcurrent:          maxConc,
		MaxConsecutiveTimeouts: maxTimeouts,
		DailyAITokenBudget:     budget,
		HandoffKeywordsJSON:    kwJSON,
		SystemPrompt:           strings.TrimSpace(req.SystemPrompt),
		UpdatedAt:              clock.Now(ctx),
	}
	if err := s.settings.Upsert(ctx, pid, entity); err != nil {
		return nil, err
	}
	if s.moduleSettings != nil {
		modCfg, _ := json.Marshal(map[string]any{"enabled": entity.Enabled})
		if err := s.moduleSettings.SaveModuleSettings(ctx, pid, "livechat", modCfg); err != nil {
			return nil, err
		}
	}
	return toSettingsResp(entity), nil
}

func toSettingsResp(e *livechatmodel.SettingsEntity) *livechatdto.SettingsResp {
	kw := parseKeywordsJSON(e.HandoffKeywordsJSON)
	return &livechatdto.SettingsResp{
		ProjectID:              e.ProjectID,
		Enabled:                e.Enabled,
		WidgetTitle:            e.WidgetTitle,
		WelcomeText:            e.WelcomeText,
		ThemeColor:             e.ThemeColor,
		Position:               e.Position,
		HandoffEnabled:         e.HandoffEnabled,
		RoleCode:               e.RoleCode,
		FirstReplyTimeoutSec:   e.FirstReplyTimeoutSec,
		MaxConcurrent:          e.MaxConcurrent,
		MaxConsecutiveTimeouts: e.MaxConsecutiveTimeouts,
		DailyAIBudget:          e.DailyAITokenBudget,
		HandoffKeywords:        kw,
		HandoffKeywordsRaw:     strings.Join(kw, ", "),
		SystemPrompt:           e.SystemPrompt,
	}
}
