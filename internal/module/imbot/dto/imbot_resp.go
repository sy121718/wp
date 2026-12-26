package imbotdto

import (
	"time"

	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/im"
	"go_wp/pkg/pagination"
	"go_wp/pkg/utils"
)

// BotResp 是 IM 机器人对外展示对象；绝不输出密钥原文或密文。
type BotResp struct {
	CanTest       bool           `json:"-"`
	CanInspect    bool           `json:"-"`
	CanBindDirect bool           `json:"-"`
	NextStatus    int            `json:"-"`
	ID            string         `json:"id"`
	Name          string         `json:"name"`
	Platform      string         `json:"platform"`
	AppID         string         `json:"appId"`
	Configured    bool           `json:"configured"`
	BaseURL       string         `json:"baseUrl"`
	Status        int            `json:"status"`
	Remark        string         `json:"remark"`
	ConnState     string         `json:"connState"`
	ConnError     string         `json:"connError,omitempty"`
	ConnectedAt   utils.JSONTime `json:"connectedAt,omitempty"`
	UpdateTime    utils.JSONTime `json:"updateTime"`
	UpdatedAt     time.Time      `json:"-"`
}

// ReportJobResp 是定时汇报任务的展示对象。
type ReportJobResp struct {
	ID          string         `json:"id"`
	ProjectID   string         `json:"projectId"`
	BotID       string         `json:"botId"`
	BotName     string         `json:"botName"`
	BotPlatform string         `json:"botPlatform"`
	Name        string         `json:"name"`
	TargetType  string         `json:"targetType"`
	TargetID    string         `json:"targetId"`
	CronExpr    string         `json:"cronExpr"`
	Metrics     []string       `json:"metrics"`
	AISummary   bool           `json:"aiSummary"`
	Status      int            `json:"status"`
	LastRunAt   utils.JSONTime `json:"lastRunAt,omitempty"`
	LastRunTime time.Time      `json:"-"`
	LastStatus  string         `json:"lastStatus"`
	LastError   string         `json:"lastError"`
	UpdateTime  utils.JSONTime `json:"updateTime"`
	UpdatedAt   time.Time      `json:"-"`
}

// DeliveryLogResp 是投递审计流水展示对象。
type DeliveryLogResp struct {
	ID            int64          `json:"id"`
	ProjectID     string         `json:"projectId"`
	BotID         string         `json:"botId"`
	BotName       string         `json:"botName"`
	JobID         string         `json:"jobId"`
	BizType       string         `json:"bizType"`
	TargetType    string         `json:"targetType"`
	TargetID      string         `json:"targetId"`
	Title         string         `json:"title"`
	Status        string         `json:"status"`
	PlatformMsgID string         `json:"platformMsgId"`
	ErrorMsg      string         `json:"errorMsg"`
	CreateTime    utils.JSONTime `json:"createTime"`
	CreatedAt     time.Time      `json:"-"`
}

// ReportSection 描述数据汇报中的一个指标分段。
type ReportSection struct {
	Key   string   `json:"key"`
	Title string   `json:"title"`
	Lines []string `json:"lines"`
}

// AlertReq 是供其他模块发实时业务告警的请求对象。
type AlertReq struct {
	ProjectID  string `json:"projectId"`
	BotID      string `json:"botId"`
	TargetType string `json:"targetType"`
	TargetID   string `json:"targetId"`
	Title      string `json:"title"`
	Markdown   string `json:"markdown"`
}

// AdminBindingResp 是管理员与 IM 账号绑定关系的展示对象。
type AdminBindingResp struct {
	CanUnbind      bool           `json:"-"`
	ID             int64          `json:"id"`
	BotID          string         `json:"botId"`
	BotName        string         `json:"botName"`
	BotPlatform    string         `json:"botPlatform"`
	ExternalUserID string         `json:"externalUserId"`
	ExternalName   string         `json:"externalName"`
	AdminUserID    uint64         `json:"adminUserId"`
	AdminName      string         `json:"adminName"`
	AllowWrite     bool           `json:"allowWrite"`
	Status         int            `json:"status"`
	CreateTime     utils.JSONTime `json:"createTime"`
	CreatedAt      time.Time      `json:"-"`
}

// BindCodeResp 是一次性 IM 绑定码与发送指令回执。
type BindCodeResp struct {
	Code         string `json:"code"`
	Command      string `json:"command"`
	ExpiresInSec int    `json:"expiresInSec"`
}

// BotsPageResp 是机器人管理页的模板数据。
type BotsPageResp struct {
	Bots     []BotResp
	Bindings []AdminBindingResp
}

// BotFormPageResp 是机器人新建/编辑抽屉的模板数据。
type BotFormPageResp struct {
	IsEdit bool
	Bot    BotResp
}

// BotTestPageResp 是机器人测试发送抽屉的模板数据。
type BotTestPageResp struct {
	Bot BotResp
}

// ReportsPageResp 是数据汇报与投递日志页的模板数据。
type ReportsPageResp struct {
	Projects        []projectcontract.ProjectResp
	SelectedProject string
	Jobs            []ReportJobResp
	Logs            []*DeliveryLogResp
	pagination.Result[*DeliveryLogResp]
}

// ReportFormPageResp 是汇报任务新建/编辑抽屉的模板数据。
type ReportFormPageResp struct {
	Projects        []projectcontract.ProjectResp
	SelectedProject string
	IsEdit          bool
	Job             ReportJobResp
	Bots            []BotResp
	HasTraffic      bool
	HasOrders       bool
	HasInventory    bool
}

// AdminChoice 是通讯录直接绑定的后台管理员下拉项。
type AdminChoice struct {
	ID          uint64
	Username    string
	DisplayName string
}

// BotCapabilitiesPageResp 是机器人权限体检抽屉的模板数据。
type BotCapabilitiesPageResp struct {
	Bot        BotResp
	Report     *im.CapabilityReport
	ProbeError string
}

// DirectBindDrawerResp 是通讯录直连绑定抽屉的模板数据。
type DirectBindDrawerResp struct {
	Bot       BotResp
	Admins    []AdminChoice
	Members   []im.ExternalUser
	LoadError string
}
