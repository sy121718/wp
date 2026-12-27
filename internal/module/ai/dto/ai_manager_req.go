package aidto

type ManagerScope struct {
	ProjectID string `form:"projectId" binding:"max=64"`
	SiteID    string `form:"siteId" binding:"max=64"`
}

type ManagerQuery struct {
	ManagerScope
	Panel    string `form:"panel" binding:"required,oneof=memory daily"`
	Category string `form:"category" binding:"omitempty,oneof=preference experience fact"`
	Search   string `form:"search" binding:"max=80"`
	Page     int    `form:"page" binding:"min=0,max=1000000"`
}

type ManagerRecord struct {
	ManagerScope
	ID      string `form:"id" binding:"omitempty,uuid"`
	Version int64  `form:"version" binding:"min=0"`
}

type MemoryWriteReq struct {
	ManagerRecord
	Category string `form:"category" binding:"required,oneof=preference experience fact"`
	Key      string `form:"key" binding:"required,max=80"`
	Content  string `form:"content" binding:"required,max=800"`
}

type ScheduleWriteReq struct {
	ManagerRecord
	Expert      string `form:"expert" binding:"max=64"`
	Goal        string `form:"goal" binding:"required,max=2000"`
	Clock       string `form:"clock" binding:"required,len=5"`
	Frequency   string `form:"frequency" binding:"required,oneof=daily workdays weekly page_live"`
	Weekday     int    `form:"weekday" binding:"min=0,max=7"`
	Workflow    string `form:"workflow" binding:"omitempty,oneof=operations seo proactive"`
	ProviderKey string `form:"providerKey" binding:"required,max=50"`
	Model       string `form:"model" binding:"required,max=120"`
}

type ScheduleActionReq struct {
	ManagerRecord
	Action string `form:"action" binding:"required,oneof=pause resume run delete"`
}

type CapabilityQuery struct {
	ManagerScope
	Panel        string `form:"panel" binding:"omitempty,oneof=actions pages"`
	Domain       string `form:"domain" binding:"max=64"`
	Search       string `form:"search" binding:"max=80"`
	Availability string `form:"availability" binding:"omitempty,oneof=read confirm scope unsupported report"`
}

type MemorySwitchReq struct {
	ManagerScope
	Action string `form:"action" binding:"required,oneof=pause resume"`
}

type ToolDecisionReq struct {
	ManagerScope
	ToolKey string `form:"toolKey" binding:"required,max=48"`
	Version int64  `form:"version" binding:"required,min=1"`
	Action  string `form:"action" binding:"required,oneof=enable ignore disable"`
}

type ReviewToolReq struct {
	ManagerScope
	ToolKey string `form:"toolKey" binding:"required,max=48"`
	Version int64  `form:"version" binding:"required,min=1"`
}

type OperationWriteReq struct {
	ManagerRecord
	NoticeID string `form:"noticeId" binding:"omitempty,uuid"`
	Metric   string `form:"metric" binding:"required,max=40"`
	Action   string `form:"action" binding:"required,oneof=start accept dismiss handled recheck learn reopen forget read"`
	Note     string `form:"note" binding:"max=200"`
}
