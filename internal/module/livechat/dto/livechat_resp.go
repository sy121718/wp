package livechatdto

import (
	"go_wp/pkg/pagination"
	"go_wp/pkg/utils"
)

// PublicWidgetConfigResp 是公开悬浮球拉取的安全外观配置。
type PublicWidgetConfigResp struct {
	ProjectID      string `json:"projectId"`
	Enabled        bool   `json:"enabled"`
	WidgetTitle    string `json:"widgetTitle"`
	WelcomeText    string `json:"welcomeText"`
	ThemeColor     string `json:"themeColor"`
	Position       string `json:"position"`
	HandoffEnabled bool   `json:"handoffEnabled"`
}

// SettingsResp 是后台客服设置完整响应。
type SettingsResp struct {
	ProjectID              string   `json:"projectId"`
	Enabled                bool     `json:"enabled"`
	WidgetTitle            string   `json:"widgetTitle"`
	WelcomeText            string   `json:"welcomeText"`
	ThemeColor             string   `json:"themeColor"`
	Position               string   `json:"position"`
	HandoffEnabled         bool     `json:"handoffEnabled"`
	RoleCode               string   `json:"roleCode"`
	FirstReplyTimeoutSec   int      `json:"firstReplyTimeoutSec"`
	MaxConcurrent          int      `json:"maxConcurrent"`
	MaxConsecutiveTimeouts int      `json:"maxConsecutiveTimeouts"`
	DailyAIBudget          int      `json:"dailyAiBudget"`
	HandoffKeywords        []string `json:"handoffKeywords"`
	HandoffKeywordsRaw     string   `json:"handoffKeywordsRaw"`
	SystemPrompt           string   `json:"systemPrompt"`
}

// MessageResp 是单条聊天消息展示对象。
type MessageResp struct {
	ID             int64          `json:"id"`
	ConversationID string         `json:"conversationId"`
	SenderType     string         `json:"senderType"`
	SenderID       string         `json:"senderId"`
	SenderName     string         `json:"senderName"`
	Content        string         `json:"content"`
	CreateTime     utils.JSONTime `json:"createTime"`
}

// ConversationResp 是会话列表项对象。
type ConversationResp struct {
	ID                 string         `json:"id"`
	ProjectID          string         `json:"projectId"`
	ShortCode          int            `json:"shortCode"`
	VisitorName        string         `json:"visitorName"`
	VisitorContact     string         `json:"visitorContact"`
	SourceURL          string         `json:"sourceUrl"`
	Status             string         `json:"status"`
	AssignedAdminID    uint64         `json:"assignedAdminId"`
	AssignedAdminName  string         `json:"assignedAdminName"`
	IMChatID           string         `json:"imChatId"`
	LastMessagePreview string         `json:"lastMessagePreview"`
	LastMessageAt      utils.JSONTime `json:"lastMessageAt"`
	CreateTime         utils.JSONTime `json:"createTime"`
}

// ConversationDetailResp 是会话头部与消息记录聚合视图。
type ConversationDetailResp struct {
	ProjectID       string            `json:"projectId"`
	Conversation    *ConversationResp `json:"conversation"`
	Messages        []MessageResp     `json:"messages"`
	CanReply        bool              `json:"canReply"`
	CanTakeover     bool              `json:"canTakeover"`
	CanRelease      bool              `json:"canRelease"`
	CanClose        bool              `json:"canClose"`
	CanDissolveRoom bool              `json:"canDissolveRoom"`
}

// AgentStatusResp 是当前坐席在线状态。
type AgentStatusResp struct {
	AdminUserID         uint64 `json:"adminUserId"`
	Presence            string `json:"presence"`
	ConsecutiveTimeouts int    `json:"consecutiveTimeouts"`
}

// VisitorSessionResp 是访客会话建立/恢复响应。
type VisitorSessionResp struct {
	SessionID      string        `json:"sessionId"`
	ShortCode      int           `json:"shortCode"`
	Status         string        `json:"status"`
	HandoffEnabled bool          `json:"handoffEnabled"`
	Messages       []MessageResp `json:"messages"`
}

// VisitorSendResp 是访客发送消息或触发转人工的即时回执。
type VisitorSendResp struct {
	SessionID string        `json:"sessionId"`
	Status    string        `json:"status"`
	Messages  []MessageResp `json:"messages"`
}

// ProjectOption 是工程选择器选项。
type ProjectOption struct {
	ID   string
	Name string
}

// ConversationsPageResp 是营销→在线客服工作台页面数据。
type ConversationsPageResp struct {
	Projects      []ProjectOption
	ProjectID     string
	StatusFilter  string
	Keyword       string
	AgentPresence string
	Conversations pagination.Result[ConversationResp]
	Selected      *ConversationDetailResp
	CanReply      bool
	CanTakeover   bool
	CanRelease    bool
	CanClose      bool
	CanPresence   bool
}

// SettingsPageResp 是营销→客服设置页面数据。
type SettingsPageResp struct {
	Projects  []ProjectOption
	ProjectID string
	Settings  SettingsResp
	CanSave   bool
}
