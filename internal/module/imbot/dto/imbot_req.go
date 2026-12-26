package imbotdto

import (
	"net/url"
	"strings"

	"github.com/google/uuid"

	imbotenums "go_wp/internal/module/imbot/enums"
	"go_wp/pkg/validate"
)

func isValidUUID(raw string) bool {
	_, err := uuid.Parse(strings.TrimSpace(raw))
	return err == nil
}

func checkUUID(raw string) error {
	if !isValidUUID(raw) {
		return imbotenums.Err(imbotenums.ErrImBadParam)
	}
	return nil
}

// ValidateCustomBaseURL 校验自定义上游端点必须是合法且非空 host 的 HTTPS（或企微 WSS）地址，禁止携带 userinfo。
func ValidateCustomBaseURL(platform, raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	u, err := url.Parse(raw)
	if err != nil || strings.TrimSpace(u.Host) == "" || u.User != nil {
		return imbotenums.Err(imbotenums.ErrImBadParam)
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme == "https" {
		return nil
	}
	if platform == imbotenums.PlatformWeComBot && scheme == "wss" {
		return nil
	}
	return imbotenums.Err(imbotenums.ErrImBadParam)
}

// BotFormReq 是新建或更新 IM 机器人的表单绑定请求。
type BotFormReq struct {
	ID        string `form:"id" json:"id"`
	Name      string `form:"name" json:"name"`
	Platform  string `form:"platform" json:"platform"`
	AppID     string `form:"appId" json:"appId"`
	AppSecret string `form:"appSecret" json:"appSecret"`
	BaseURL   string `form:"baseUrl" json:"baseUrl"`
	Status    int    `form:"status" json:"status"`
	Remark    string `form:"remark" json:"remark"`
}

// 新建时选择初始状态，编辑已有机器人只能通过独立的启停操作改状态。
func (r *BotFormReq) ValidatePresence(vals url.Values) error {
	if len(vals["id"]) > 1 {
		return imbotenums.Err(imbotenums.ErrImBadParam)
	}
	if strings.TrimSpace(vals.Get("id")) != "" {
		if vals.Has("status") {
			return imbotenums.Err(imbotenums.ErrImBadParam)
		}
		return nil
	}
	return requireBotStatus(vals)
}

func requireBotStatus(vals url.Values) error {
	if states := vals["status"]; len(states) != 1 || (states[0] != "0" && states[0] != "1") {
		return imbotenums.Err(imbotenums.ErrImBadParam)
	}
	return nil
}

func (r *BotFormReq) Validate() error {
	if r == nil {
		return imbotenums.Err(imbotenums.ErrImBadParam)
	}
	r.ID = strings.TrimSpace(r.ID)
	r.Name = strings.TrimSpace(r.Name)
	r.Platform = strings.TrimSpace(r.Platform)
	r.AppID = strings.TrimSpace(r.AppID)
	r.AppSecret = strings.TrimSpace(r.AppSecret)
	r.BaseURL = strings.TrimSpace(r.BaseURL)
	r.Remark = strings.TrimSpace(r.Remark)
	return validate.Check(
		validate.OneOf(&r.Status, imbotenums.Err(imbotenums.ErrImBadParam), imbotenums.StatusDisabled, imbotenums.StatusEnabled),
		validate.When(r.ID != "", func() error { return checkUUID(r.ID) }),
		validate.RequireString(&r.Name, imbotenums.Err(imbotenums.ErrImBadParam)),
		validate.MaxRunes(&r.Name, 120, imbotenums.Err(imbotenums.ErrImBadParam)),
		validate.OneOf(&r.Platform, imbotenums.Err(imbotenums.ErrImBadParam),
			imbotenums.PlatformFeishu, imbotenums.PlatformLark, imbotenums.PlatformDingTalk, imbotenums.PlatformWeComBot),
		validate.RequireString(&r.AppID, imbotenums.Err(imbotenums.ErrImBadParam)),
		validate.MaxRunes(&r.AppID, 200, imbotenums.Err(imbotenums.ErrImBadParam)),
		validate.When(r.ID == "", func() error {
			return validate.RequireString(&r.AppSecret, imbotenums.Err(imbotenums.ErrImBadParam))
		}),
		validate.MaxRunes(&r.BaseURL, 512, imbotenums.Err(imbotenums.ErrImBadParam)),
		ValidateCustomBaseURL(r.Platform, r.BaseURL),
		validate.MaxRunes(&r.Remark, 500, imbotenums.Err(imbotenums.ErrImBadParam)),
	)
}

// BotIDReq 用于按主键删除或查询机器人。
type BotIDReq struct {
	ID string `form:"id" json:"id"`
}

func (r *BotIDReq) Validate() error {
	if r == nil || strings.TrimSpace(r.ID) == "" {
		return imbotenums.Err(imbotenums.ErrImBadParam)
	}
	r.ID = strings.TrimSpace(r.ID)
	if !isValidUUID(r.ID) {
		return imbotenums.Err(imbotenums.ErrImBadParam)
	}
	return nil
}

// BotStatusReq 用于切换机器人启用/停用状态。
type BotStatusReq struct {
	ID     string `form:"id" json:"id"`
	Status int    `form:"status" json:"status"`
}

func (r *BotStatusReq) ValidatePresence(vals url.Values) error {
	if len(vals["id"]) != 1 {
		return imbotenums.Err(imbotenums.ErrImBadParam)
	}
	return requireBotStatus(vals)
}

func (r *BotStatusReq) Validate() error {
	if r == nil || strings.TrimSpace(r.ID) == "" {
		return imbotenums.Err(imbotenums.ErrImBadParam)
	}
	r.ID = strings.TrimSpace(r.ID)
	if !isValidUUID(r.ID) {
		return imbotenums.Err(imbotenums.ErrImBadParam)
	}
	return validate.OneOf(&r.Status, imbotenums.Err(imbotenums.ErrImBadParam),
		imbotenums.StatusDisabled, imbotenums.StatusEnabled)
}

// BotTestReq 用于后台测试发送 IM 消息。
type BotTestReq struct {
	ID         string `form:"id" json:"id"`
	TargetType string `form:"targetType" json:"targetType"`
	TargetID   string `form:"targetId" json:"targetId"`
	Content    string `form:"content" json:"content"`
}

func (r *BotTestReq) Validate() error {
	if r == nil {
		return imbotenums.Err(imbotenums.ErrImBadParam)
	}
	r.ID = strings.TrimSpace(r.ID)
	r.TargetType = strings.TrimSpace(r.TargetType)
	r.TargetID = strings.TrimSpace(r.TargetID)
	r.Content = strings.TrimSpace(r.Content)
	return validate.Check(
		validate.RequireString(&r.ID, imbotenums.Err(imbotenums.ErrImBadParam)),
		checkUUID(r.ID),
		validate.OneOf(&r.TargetType, imbotenums.Err(imbotenums.ErrImBadParam),
			imbotenums.TargetUser, imbotenums.TargetChat),
		validate.RequireString(&r.TargetID, imbotenums.Err(imbotenums.ErrImBadParam)),
		validate.RequireString(&r.Content, imbotenums.Err(imbotenums.ErrImBadParam)),
		validate.MaxRunes(&r.Content, 2000, imbotenums.Err(imbotenums.ErrImBadParam)),
	)
}

// ReportJobFormReq 是新建或更新定时数据汇报任务的表单绑定请求。
type ReportJobFormReq struct {
	ID              string `form:"id" json:"id"`
	ProjectID       string `form:"projectId" json:"projectId"`
	BotID           string `form:"botId" json:"botId"`
	Name            string `form:"name" json:"name"`
	TargetType      string `form:"targetType" json:"targetType"`
	TargetID        string `form:"targetId" json:"targetId"`
	CronExpr        string `form:"cronExpr" json:"cronExpr"`
	MetricTraffic   string `form:"metricTraffic" json:"metricTraffic"`
	MetricOrders    string `form:"metricOrders" json:"metricOrders"`
	MetricInventory string `form:"metricInventory" json:"metricInventory"`
	AISummary       string `form:"aiSummary" json:"aiSummary"`
	Status          int    `form:"status" json:"status"`
}

func (r *ReportJobFormReq) Validate() error {
	if r == nil {
		return imbotenums.Err(imbotenums.ErrImBadParam)
	}
	r.ID = strings.TrimSpace(r.ID)
	r.ProjectID = strings.TrimSpace(r.ProjectID)
	r.BotID = strings.TrimSpace(r.BotID)
	r.Name = strings.TrimSpace(r.Name)
	r.TargetType = strings.TrimSpace(r.TargetType)
	r.TargetID = strings.TrimSpace(r.TargetID)
	r.CronExpr = strings.TrimSpace(r.CronExpr)
	return validate.Check(
		validate.When(r.ID != "", func() error { return checkUUID(r.ID) }),
		validate.RequireString(&r.ProjectID, imbotenums.Err(imbotenums.ErrImProjReq)),
		checkUUID(r.ProjectID),
		validate.RequireString(&r.BotID, imbotenums.Err(imbotenums.ErrImBadParam)),
		checkUUID(r.BotID),
		validate.RequireString(&r.Name, imbotenums.Err(imbotenums.ErrImBadParam)),
		validate.MaxRunes(&r.Name, 120, imbotenums.Err(imbotenums.ErrImBadParam)),
		validate.OneOf(&r.TargetType, imbotenums.Err(imbotenums.ErrImBadParam),
			imbotenums.TargetUser, imbotenums.TargetChat),
		validate.RequireString(&r.TargetID, imbotenums.Err(imbotenums.ErrImBadParam)),
		validate.RequireString(&r.CronExpr, imbotenums.Err(imbotenums.ErrImCronBad)),
	)
}

// SelectedMetrics 返回勾选的汇报指标切片。
func (r *ReportJobFormReq) SelectedMetrics() []string {
	var out []string
	if isCheckedFlag(r.MetricTraffic) {
		out = append(out, imbotenums.MetricTraffic)
	}
	if isCheckedFlag(r.MetricOrders) {
		out = append(out, imbotenums.MetricOrders)
	}
	if isCheckedFlag(r.MetricInventory) {
		out = append(out, imbotenums.MetricInventory)
	}
	if len(out) == 0 {
		out = []string{imbotenums.MetricTraffic, imbotenums.MetricOrders, imbotenums.MetricInventory}
	}
	return out
}

// WantAISummary 返回是否启用 AI 经营简评。
func (r *ReportJobFormReq) WantAISummary() bool {
	return isCheckedFlag(r.AISummary)
}

func isCheckedFlag(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "on", "yes":
		return true
	default:
		return false
	}
}

// ReportJobIDReq 用于按主键与工程作用域删除或立即执行汇报任务。
type ReportJobIDReq struct {
	ID        string `form:"id" json:"id"`
	ProjectID string `form:"projectId" json:"projectId"`
}

func (r *ReportJobIDReq) Validate() error {
	if r == nil {
		return imbotenums.Err(imbotenums.ErrImBadParam)
	}
	r.ID = strings.TrimSpace(r.ID)
	r.ProjectID = strings.TrimSpace(r.ProjectID)
	return validate.Check(
		validate.RequireString(&r.ID, imbotenums.Err(imbotenums.ErrImBadParam)),
		checkUUID(r.ID),
		validate.RequireString(&r.ProjectID, imbotenums.Err(imbotenums.ErrImProjReq)),
		checkUUID(r.ProjectID),
	)
}

// BotEditQuery 是机器人编辑/测试抽屉的查询参数。
type BotEditQuery struct {
	ID string `form:"id"`
}

// ReportListQuery 是汇报页面、编辑抽屉与投递日志的分页查询参数。
type ReportListQuery struct {
	Project string `form:"project"`
	ID      string `form:"id"`
	Page    int    `form:"page"`
	Limit   int    `form:"limit"`
}

// BindCodeReq 是申请一次性 IM 绑定码的表单请求。
type BindCodeReq struct{}

// BindingDeleteReq 用于解除一条管理员 IM 账号绑定。
type BindingDeleteReq struct {
	ID int64 `form:"id" json:"id"`
}

func (r *BindingDeleteReq) Validate() error {
	if r == nil {
		return imbotenums.Err(imbotenums.ErrImBadParam)
	}
	return validate.Positive(&r.ID, imbotenums.Err(imbotenums.ErrImBadParam))
}

// DirectBindReq 用于从平台通讯录直接将员工绑定给后台管理员。
type DirectBindReq struct {
	BotID          string `form:"botId" json:"botId"`
	AdminUserID    uint64 `form:"adminUserId" json:"adminUserId"`
	ExternalUserID string `form:"externalUserId" json:"externalUserId"`
	ExternalName   string `form:"externalName" json:"externalName"`
	// AllowWrite 可选写委托开关：nil 保持历史默认行为（true），显式传入 false 时降级为只读委托。
	AllowWrite *bool `form:"allowWrite" json:"allowWrite"`
}

func (r *DirectBindReq) Validate() error {
	if r == nil {
		return imbotenums.Err(imbotenums.ErrImBadParam)
	}
	r.BotID = strings.TrimSpace(r.BotID)
	r.ExternalUserID = strings.TrimSpace(r.ExternalUserID)
	r.ExternalName = strings.TrimSpace(r.ExternalName)
	if r.BotID == "" || !isValidUUID(r.BotID) || r.AdminUserID == 0 || r.ExternalUserID == "" {
		return imbotenums.Err(imbotenums.ErrImBadParam)
	}
	return nil
}
