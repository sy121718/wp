package fxcontract

import "context"

// Rate 是一条汇率事实（追加式历史中的一行）。
type Rate struct {
	RateID      int64
	BaseCode    string
	QuoteCode   string
	Rate        string
	EffectiveAt string // RFC3339
	Source      string
	// StaleWarning 为真表示这条汇率已超过告警天数，取价方应提示但不一定阻断。
	StaleWarning bool
}

// FrozenFX 是全站通用的「冻结汇率」内嵌结构：
// 业务单据在建单时把当时的汇率与本币金额固化下来，后续改汇率不影响已建单据。
type FrozenFX struct {
	Currency string // 单据原币种
	FXRate   string // 原币 → 本币 的汇率（空 = 同币种、无需换算）
	FXRateID int64  // 引用的 currency_rates.id（0 = 同币种或未固化）
	BaseCode string // 本币币种
	// BaseAmount 由调用方按业务金额 × FXRate 计算，框架不代替业务做金额换算。
}

// Settings 是汇率同步设置的事实（每工程一行）。
type Settings struct {
	ProjectID             string
	AutoSyncEnabled       bool
	Provider              string
	DeviationThresholdPct int
	StaleAlertDays        int
	BlockOnStale          bool
}

// Service 是汇率只读契约 + 设置读写 + 手工新增 + 同步日志确认。
//
// 业务模块（order / cart / inventory ...）只能经本契约取汇率与主币种，
// 不得自己直读 currency_rates 表。
type Service interface {
	// BaseCurrency 返回站点主币种（读 sysconfig 的 trade.default_currency）。
	BaseCurrency(ctx context.Context, projectID string) (string, error)

	// RateAt 取 effective_at <= at 的最新一条汇率。
	// 取不到返回 ErrRateNotFound（绝不静默按 1 处理）；
	// 超过告警天数带 StaleWarning；开启阻断时返回 ErrRateStale。
	RateAt(ctx context.Context, req *RateAtReq) (*Rate, error)

	// ListRates 返回某币对的历史（生效时间倒序），供设置页展示。
	ListRates(ctx context.Context, req *ListRatesReq) ([]*Rate, error)

	// AddManualRate 手工追加一条 manual 汇率。
	AddManualRate(ctx context.Context, req *AddManualRateReq) (*Rate, error)

	// GetSettings / SaveSettings 读写信箱化设置（带审计）。
	GetSettings(ctx context.Context, projectID string) (*Settings, error)
	SaveSettings(ctx context.Context, req *SaveSettingsReq) (*Settings, error)

	// ListSyncLogs 同步日志（含待人工确认）。
	ListSyncLogs(ctx context.Context, req *ListSyncLogsReq) ([]*SyncLog, error)

	// ResolvePending 人工确认或忽略一条待确认汇率。
	ResolvePending(ctx context.Context, req *ResolvePendingReq) error

	// ListSettingAudits 取本模块的设置变更审计（设置页展示用）。
	ListSettingAudits(ctx context.Context, projectID, key string, limit int) ([]*SettingAudit, error)
}

type RateAtReq struct {
	ProjectID string
	Base      string
	Quote     string
	At        string // RFC3339；空 = 现在
}

type ListRatesReq struct {
	ProjectID string
	Base      string
	Quote     string
	Limit     int
}

type AddManualRateReq struct {
	ProjectID    string
	Base         string
	Quote        string
	Rate         string
	EffectiveAt  string
	OperatorID   string
	OperatorName string
}

type SaveSettingsReq struct {
	ProjectID             string
	AutoSyncEnabled       bool
	Provider              string
	DeviationThresholdPct int
	StaleAlertDays        int
	BlockOnStale          bool
	OperatorID            string
	OperatorName          string
}

type SyncLog struct {
	CanResolve   bool `json:"-"`
	ID           string
	BaseCode     string
	QuoteCode    string
	Rate         string
	PreviousRate string
	DeviationPct string
	SyncDay      string
	Status       string
	Message      string
	RateID       int64
	CreateTime   string
}

type ListSyncLogsReq struct {
	ProjectID string
	Status    string
	Limit     int
}

type ResolvePendingReq struct {
	ProjectID    string
	LogID        string
	Approve      bool
	OperatorID   string
	OperatorName string
}

// SettingAudit 是一条设置变更记录。
type SettingAudit struct {
	SettingKey   string
	OldValue     string
	NewValue     string
	OperatorName string
	CreateTime   string
}

// RateProvider 是汇率来源：可在组合根替换（默认实现 + 测试 mock）。
type RateProvider interface {
	// Name 返回提供方标识（与 fx_settings.provider 对应）。
	Name() string
	// Fetch 取 base→quote 的汇率（字符串形式的十进制，由服务端校验正数）。
	Fetch(ctx context.Context, base, quote string) (rate string, err error)
}
