package livechatservice

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	livechatdto "go_wp/internal/module/livechat/dto"
	livechatenums "go_wp/internal/module/livechat/enums"
	"go_wp/pkg/clock"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/utils"
)

const settingsNamespace = "livechat"

var errSettingsPortMissing = errors.New("在线客服未装配工程模块设置端口")

// moduleSettings 是工程 settings.modules.livechat 的完整配置，归属取自工程，不重复存入对象。
type moduleSettings struct {
	Enabled                bool      `json:"enabled"`
	WidgetTitle            string    `json:"widget_title"`
	WelcomeText            string    `json:"welcome_text"`
	ThemeColor             string    `json:"theme_color"`
	Position               string    `json:"position"`
	HandoffEnabled         bool      `json:"handoff_enabled"`
	RoleCode               string    `json:"role_code"`
	FirstReplyTimeoutSec   int       `json:"first_reply_timeout_sec"`
	MaxConcurrent          int       `json:"max_concurrent"`
	MaxConsecutiveTimeouts int       `json:"max_consecutive_timeouts"`
	DailyAIBudget          int       `json:"daily_ai_token_budget"`
	HandoffKeywords        []string  `json:"handoff_keywords_json"`
	SystemPrompt           string    `json:"system_prompt"`
	UpdatedAt              time.Time `json:"update_time"`
}

func defaultSettings() moduleSettings {
	return moduleSettings{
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
		DailyAIBudget:          200000,
		HandoffKeywords:        []string{"人工", "客服", "转人工", "投诉", "报价"},
	}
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
	if s.moduleSettings == nil {
		return nil, errSettingsPortMissing
	}
	raw, err := s.moduleSettings.GetModuleSettings(ctx, pid, settingsNamespace)
	if err != nil {
		return nil, err
	}
	// 只给缺失的字段补厂值，显式关闭转人工、零超时和零预算均需保留。
	cfg := defaultSettings()
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &cfg); err != nil {
			return nil, fmt.Errorf("解析工程在线客服设置失败: %w", err)
		}
	}
	return cfg.response(pid), nil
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

// SaveSettings 整体替换工程下的在线客服配置，静态发布与在线接待读取同一个开关。
func (s *Service) SaveSettings(ctx context.Context, req *livechatdto.SettingsSaveReq) (*livechatdto.SettingsResp, error) {
	if err := req.Validate(); err != nil {
		return nil, err
	}
	pid, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	if s.moduleSettings == nil {
		return nil, errSettingsPortMissing
	}
	cfg := defaultSettings()
	cfg.Enabled = req.Enabled
	cfg.WidgetTitle = utils.FirstNonEmpty(req.WidgetTitle, cfg.WidgetTitle)
	cfg.WelcomeText = utils.FirstNonEmpty(req.WelcomeText, cfg.WelcomeText)
	cfg.ThemeColor = utils.FirstNonEmpty(req.ThemeColor, cfg.ThemeColor)
	cfg.Position = utils.FirstNonEmpty(req.Position, cfg.Position)
	cfg.HandoffEnabled = req.HandoffEnabled
	cfg.RoleCode = utils.FirstNonEmpty(req.RoleCode, cfg.RoleCode)
	cfg.FirstReplyTimeoutSec = req.FirstReplyTimeoutSec
	if req.MaxConcurrent > 0 {
		cfg.MaxConcurrent = req.MaxConcurrent
	}
	if req.MaxConsecutiveTimeouts > 0 {
		cfg.MaxConsecutiveTimeouts = req.MaxConsecutiveTimeouts
	}
	cfg.DailyAIBudget = req.DailyAIBudget
	if keywords := splitKeywords(req.HandoffKeywordsRaw); len(keywords) > 0 {
		cfg.HandoffKeywords = keywords
	}
	cfg.SystemPrompt = strings.TrimSpace(req.SystemPrompt)
	cfg.UpdatedAt = clock.Now(ctx)
	raw, err := json.Marshal(cfg)
	if err != nil {
		return nil, fmt.Errorf("编码工程在线客服设置失败: %w", err)
	}
	if err := s.moduleSettings.SaveModuleSettings(ctx, pid, settingsNamespace, raw); err != nil {
		return nil, err
	}
	return cfg.response(pid), nil
}

func (e *moduleSettings) response(projectID string) *livechatdto.SettingsResp {
	return &livechatdto.SettingsResp{
		ProjectID:              projectID,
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
		DailyAIBudget:          e.DailyAIBudget,
		HandoffKeywords:        e.HandoffKeywords,
		HandoffKeywordsRaw:     strings.Join(e.HandoffKeywords, ", "),
		SystemPrompt:           e.SystemPrompt,
	}
}
