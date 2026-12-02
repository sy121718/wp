package maildto

import json "go_wp/pkg/jsonx"

// SaveSegmentReq 是分群新建/编辑请求。
type SaveSegmentReq struct {
	ID            uint64          `json:"id" form:"id"`
	Name          string          `json:"name" form:"name"`
	ConditionJSON json.RawMessage `json:"conditionJson" form:"-"`
	OperatorID    uint64          `json:"-" form:"-"`
}

// SegmentPreviewReq 是分群人数预览请求。
type SegmentPreviewReq struct {
	ID uint64 `json:"id" form:"id"`
	// Name 只为「预览按钮复用保存表单、字段随表单一起提交」而接受，预览本身不读它。
	Name          string          `json:"name" form:"name"`
	ConditionJSON json.RawMessage `json:"conditionJson" form:"condition_json"`
}

// SaveListReq 是列表新建/编辑请求。
type SaveListReq struct {
	ID          uint64 `json:"id" form:"id"`
	Name        string `json:"name" form:"name"`
	Description string `json:"description" form:"description"`
	DoubleOptIn bool   `json:"doubleOptIn" form:"doubleOptIn"`
	IsPublic    bool   `json:"isPublic" form:"isPublic"`
	OperatorID  uint64 `json:"-" form:"-"`
}

// SubscribeReq 是公共订阅表单请求。
type SubscribeReq struct {
	Email     string `json:"email" form:"email"`
	ListID    uint64 `json:"listId" form:"listId"`
	ConsentIP string `json:"-" form:"-"`
	// CaptchaID / Captcha 是站点验证码参数：公共表单防机器人，与登录同一套 pkg/captcha。
	CaptchaID string `json:"captchaId" form:"captchaId"`
	Captcha   string `json:"captcha" form:"captcha"`
}

// PreferenceSaveForm 是偏好中心保存表单：action 为 subscribe 或 unsubscribe。
type PreferenceSaveForm struct {
	Token   string   `form:"token"`
	Action  string   `form:"action"`
	ListIDs []uint64 `form:"listIds"`
}

// SegmentSaveForm 是分群保存表单（HTML 出口）。
type SegmentSaveForm struct {
	ID            string `form:"id"`
	Name          string `form:"name"`
	ConditionJSON string `form:"condition_json"`
}

// SegmentPreviewForm 是分群预览表单。
type SegmentPreviewForm struct {
	// ID / Name 仅因「预览按钮复用保存表单」而随表单提交，预览不读取。
	ID            string `form:"id"`
	Name          string `form:"name"`
	ConditionJSON string `form:"condition_json"`
}

// DomainAuthQuery 是域名认证检查请求。
type DomainAuthQuery struct {
	Domain   string `form:"domain"`
	Selector string `form:"selector"`
}

// ContactIDQuery 是联系人相关只读端点的查询参数。
type ContactIDQuery struct {
	ID uint64 `form:"id" listquery:"id"`
}

// TemplateRollbackForm 是模板回滚表单。
type TemplateRollbackForm struct {
	TemplateKey string `form:"template_key"`
	Locale      string `form:"locale"`
	Version     string `form:"version"`
}

// TemplateVersionQuery 是模板历史版本查询参数。
type TemplateVersionQuery struct {
	TemplateID uint64 `form:"templateId" listquery:"templateId"`
}
