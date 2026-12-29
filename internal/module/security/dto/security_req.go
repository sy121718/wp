package securitydto

type SettingsReq struct {
	Version       int64 `form:"version" json:"version" validate:"required,min=1"`
	Enabled       bool  `form:"enabled" json:"enabled"`
	BodyLimit     int64 `form:"bodyLimit" json:"bodyLimit" validate:"min=65536,max=2097152"`
	ParanoiaLevel int   `form:"paranoiaLevel" json:"paranoiaLevel" validate:"min=1,max=4"`
}

type EventQuery struct {
	Page      string `form:"page"`
	Limit     string `form:"limit"`
	RequestID string `form:"requestId" validate:"max=128"`
	RuleID    int    `form:"ruleId" validate:"min=0,max=99999999"`
	Coverage  string `form:"coverage" validate:"max=32"`
}

// StatisticsQuery 仅选择已定义的观察统计时间范围。
type StatisticsQuery struct {
	Range string `form:"range" validate:"omitempty,oneof=today 7d"`
}

type ReviewQuery struct {
	Page string `form:"page"`
}

// FeedbackReq 的事件编号由服务端生成，与客户端请求 ID 无关。
type FeedbackReq struct {
	EventID string `form:"eventId" binding:"required,len=32,hexadecimal"`
	Version uint64 `form:"version" binding:"required,min=1,max=9223372036854775806"`
	Verdict string `form:"verdict" binding:"required,oneof=false_positive malicious clear"`
}
