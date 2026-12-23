package livechatdto

import (
	"regexp"
	"strings"

	"github.com/google/uuid"

	livechatenums "go_wp/internal/module/livechat/enums"
)

func isValidUUID(raw string) bool {
	_, err := uuid.Parse(strings.TrimSpace(raw))
	return err == nil
}

var hexColorPattern = regexp.MustCompile(`^#[0-9a-fA-F]{3,8}$`)

// ConvListQuery 是后台会话列表与页面查询入参。
type ConvListQuery struct {
	Page           int    `query:"page" form:"page" json:"page"`
	Limit          int    `query:"limit" form:"limit" json:"limit"`
	ProjectID      string `query:"projectId" form:"projectId" json:"projectId"`
	Status         string `query:"status" form:"status" json:"status"`
	Keyword        string `query:"keyword" form:"keyword" json:"keyword"`
	ConversationID string `query:"id" form:"id" json:"id"`
}

func (q *ConvListQuery) GetPage() int {
	if q == nil || q.Page <= 0 {
		return 1
	}
	return q.Page
}

func (q *ConvListQuery) GetLimit() int {
	if q == nil || q.Limit <= 0 {
		return 20
	}
	if q.Limit > 100 {
		return 100
	}
	return q.Limit
}

// ProjectQuery 是通用工程查询入参。
type ProjectQuery struct {
	ProjectID string `query:"projectId" form:"projectId" json:"projectId"`
}

// ConvDetailQuery 是局部加载单个会话详情入参。
type ConvDetailQuery struct {
	ProjectID string `query:"projectId" form:"projectId" json:"projectId"`
	ID        string `query:"id" form:"id" json:"id"`
}

func (q *ConvDetailQuery) Validate() error {
	if q == nil || !isValidUUID(q.ID) {
		return livechatenums.Err(livechatenums.ErrLcBadParam)
	}
	if strings.TrimSpace(q.ProjectID) != "" && !isValidUUID(q.ProjectID) {
		return livechatenums.Err(livechatenums.ErrLcBadParam)
	}
	return nil
}

// AgentReplyReq 是后台坐席回复访客表单/JSON 请求。
type AgentReplyReq struct {
	ProjectID      string `form:"projectId" json:"projectId"`
	ConversationID string `form:"conversationId" json:"conversationId" binding:"required"`
	Content        string `form:"content" json:"content" binding:"required"`
}

func (r *AgentReplyReq) Validate() error {
	if r == nil || !isValidUUID(r.ConversationID) || strings.TrimSpace(r.Content) == "" {
		return livechatenums.Err(livechatenums.ErrLcBadParam)
	}
	if strings.TrimSpace(r.ProjectID) != "" && !isValidUUID(r.ProjectID) {
		return livechatenums.Err(livechatenums.ErrLcBadParam)
	}
	if len([]rune(r.Content)) > 4000 {
		return livechatenums.Err(livechatenums.ErrLcBadParam)
	}
	return nil
}

// ConvActionReq 是接管 / 交回 AI / 结束会话通用动作请求。
type ConvActionReq struct {
	ProjectID      string `form:"projectId" json:"projectId"`
	ConversationID string `form:"conversationId" json:"conversationId" binding:"required"`
}

func (r *ConvActionReq) Validate() error {
	if r == nil || !isValidUUID(r.ConversationID) {
		return livechatenums.Err(livechatenums.ErrLcBadParam)
	}
	if strings.TrimSpace(r.ProjectID) != "" && !isValidUUID(r.ProjectID) {
		return livechatenums.Err(livechatenums.ErrLcBadParam)
	}
	return nil
}

// PresenceReq 是坐席切换在线状态请求。
type PresenceReq struct {
	Presence string `form:"presence" json:"presence" binding:"required"`
}

func (r *PresenceReq) Validate() error {
	if r == nil {
		return livechatenums.Err(livechatenums.ErrLcBadParam)
	}
	switch strings.TrimSpace(r.Presence) {
	case livechatenums.PresenceOnline, livechatenums.PresenceBusy, livechatenums.PresenceOffline:
		return nil
	default:
		return livechatenums.Err(livechatenums.ErrLcBadParam)
	}
}

// SettingsSaveReq 是后台保存悬浮球与客服路由设置请求。
type SettingsSaveReq struct {
	ProjectID              string `form:"projectId" json:"projectId"`
	Enabled                bool   `form:"enabled" json:"enabled"`
	WidgetTitle            string `form:"widgetTitle" json:"widgetTitle"`
	WelcomeText            string `form:"welcomeText" json:"welcomeText"`
	ThemeColor             string `form:"themeColor" json:"themeColor"`
	Position               string `form:"position" json:"position"`
	HandoffEnabled         bool   `form:"handoffEnabled" json:"handoffEnabled"`
	RoleCode               string `form:"roleCode" json:"roleCode"`
	FirstReplyTimeoutSec   int    `form:"firstReplyTimeoutSec" json:"firstReplyTimeoutSec"`
	MaxConcurrent          int    `form:"maxConcurrent" json:"maxConcurrent"`
	MaxConsecutiveTimeouts int    `form:"maxConsecutiveTimeouts" json:"maxConsecutiveTimeouts"`
	DailyAIBudget          int    `form:"dailyAiBudget" json:"dailyAiBudget"`
	HandoffKeywordsRaw     string `form:"handoffKeywords" json:"handoffKeywords"`
	SystemPrompt           string `form:"systemPrompt" json:"systemPrompt"`
}

func (r *SettingsSaveReq) Validate() error {
	if r == nil {
		return livechatenums.Err(livechatenums.ErrLcBadParam)
	}
	if strings.TrimSpace(r.ThemeColor) != "" && !hexColorPattern.MatchString(strings.TrimSpace(r.ThemeColor)) {
		return livechatenums.Err(livechatenums.ErrLcBadParam)
	}
	pos := strings.TrimSpace(r.Position)
	if pos != "" && pos != livechatenums.PositionBottomRight && pos != livechatenums.PositionBottomLeft {
		return livechatenums.Err(livechatenums.ErrLcBadParam)
	}
	if r.FirstReplyTimeoutSec < 0 || r.FirstReplyTimeoutSec > 86400 {
		return livechatenums.Err(livechatenums.ErrLcBadParam)
	}
	if r.MaxConcurrent < 0 || r.MaxConcurrent > 100 {
		return livechatenums.Err(livechatenums.ErrLcBadParam)
	}
	if r.MaxConsecutiveTimeouts < 0 || r.MaxConsecutiveTimeouts > 20 {
		return livechatenums.Err(livechatenums.ErrLcBadParam)
	}
	if r.DailyAIBudget < 0 || r.DailyAIBudget > 50000000 {
		return livechatenums.Err(livechatenums.ErrLcBadParam)
	}
	if strings.TrimSpace(r.ProjectID) != "" && !isValidUUID(r.ProjectID) {
		return livechatenums.Err(livechatenums.ErrLcBadParam)
	}
	if len([]rune(r.WidgetTitle)) > 80 || len([]rune(r.WelcomeText)) > 400 || len([]rune(r.RoleCode)) > 64 {
		return livechatenums.Err(livechatenums.ErrLcBadParam)
	}
	if len([]rune(r.HandoffKeywordsRaw)) > 2000 {
		return livechatenums.Err(livechatenums.ErrLcBadParam)
	}
	if len([]rune(r.SystemPrompt)) > 4000 {
		return livechatenums.Err(livechatenums.ErrLcBadParam)
	}
	return nil
}

// VisitorSessionReq 是访客开启/恢复会话请求。
type VisitorSessionReq struct {
	ProjectID      string `json:"projectId"`
	SourceURL      string `json:"sourceUrl"`
	VisitorName    string `json:"visitorName"`
	VisitorContact string `json:"visitorContact"`
}

func (r *VisitorSessionReq) Validate() error {
	if r == nil {
		return livechatenums.Err(livechatenums.ErrLcBadParam)
	}
	if len([]rune(r.VisitorName)) > 80 || len([]rune(r.VisitorContact)) > 80 || len([]rune(r.SourceURL)) > 500 {
		return livechatenums.Err(livechatenums.ErrLcBadParam)
	}
	return nil
}

// VisitorMessageReq 是访客发送咨询消息请求。
type VisitorMessageReq struct {
	ProjectID string `json:"projectId"`
	Content   string `json:"content" binding:"required"`
}

func (r *VisitorMessageReq) Validate() error {
	if r == nil || strings.TrimSpace(r.Content) == "" || len([]rune(r.Content)) > 2000 {
		return livechatenums.Err(livechatenums.ErrLcBadParam)
	}
	return nil
}

// VisitorHandoffReq 是访客请求转人工请求。
type VisitorHandoffReq struct {
	ProjectID string `json:"projectId"`
}
