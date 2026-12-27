package seoenums

import (
	"net/http"

	"go_wp/pkg/enums"
	"go_wp/pkg/facing"
)

// 外部服务与连接状态；provider 同时用于连接表与工程绑定。
const (
	ProviderGoogle     = "google"
	ProviderDataForSEO = "dataforseo"
	ProviderGSC        = "gsc"
	ProviderGA4        = "ga4"
)

const (
	StatusDisconnected = "disconnected"
	StatusConfigured   = "configured"
	StatusConnected    = "connected"
	StatusError        = "error"
)

// 站点流量健康度等级与异常因子标识（纯事实码，展示文案由模板取词）。
const (
	HealthInsufficient = "insufficient"
	HealthExcellent    = "excellent"
	HealthGood         = "good"
	HealthWatch        = "watch"
	HealthRisk         = "risk"

	FactorHealthy       = "healthy"
	FactorGSCClicksDrop = "gsc_clicks_drop"
	FactorGSCImprDrop   = "gsc_impr_drop"
	FactorGSCCTRDrop    = "gsc_ctr_drop"
	FactorGSCPosWorse   = "gsc_pos_worse"
	FactorGA4SessDrop   = "ga4_sess_drop"
	FactorSiteViewsDrop = "site_views_drop"
	FactorSyncError     = "sync_error"
)

// 业务错误 key：声明只在这里给，文案由词库/模板取词。
const (
	ErrNoCipher          = "seoNoCipher"
	ErrProviderInvalid   = "seoProviderBad"
	ErrConnectionMissing = "seoConnMissing"
	ErrOAuthState        = "seoOAuthState"
	ErrOAuthFail         = "seoOAuthFail"
	ErrNotConnected      = "seoNotConn"
	ErrProjectBad        = "seoProjectBad"
	ErrIndexInvalid      = "seoIndexBad"
	ErrCrawlInvalid      = "seoCrawlBad"
	ErrCrawlMissing      = "seoCrawlMissing"
	ErrCrawlRunning      = "seoCrawlRunning"
	ErrTargetBlocked     = "ErrSeoBlocked"
	ErrSitemapFetch      = "seoSitemapFail"
	ErrReportInvalid     = "seoReportBad"
	ErrReportMissing     = "seoReportMiss"
	ErrTaskInvalid       = "seoTaskBad"
	ErrTaskMissing       = "seoTaskMissing"
	ErrTaskState         = "seoTaskState"
	ErrTaskEmpty         = "seoTaskEmpty"
	ErrPaidConfirm       = "seoPaidConfirm"
	ErrRepeatHold        = "seoRepeatHold"
	ErrResearchInvalid   = "seoResearchBad"
	ErrResearchFail      = "seoResearchErr"
	// ErrConnectionBad 是「连通性自检没通过」：上游拒了凭据、超时或返回业务失败。
	ErrConnectionBad     = "seoConnBad"
	ErrJobInvalid        = "seoJobBad"
	ErrJobMissing        = "seoJobMissing"
	ErrJobState          = "seoJobState"
	ErrJobNoClaim        = "seoJobNoClaim"
	ErrBudgetMissing     = "ErrSeoNeedBudg"
	ErrBudgetAmount      = "seoBudgetAmount"
	ErrBudgetExceeded    = "ErrSeoOverBudg"
	ErrReservationGone   = "seoResvGone"
	ErrApprovalRequired  = "ErrSeoNeedAppr"
	ErrApprovalMismatch  = "ErrSeoApprClash"
	ErrApprovalExpired   = "ErrSeoApprStale"
	ErrUnknownOutcome    = "ErrSeoResultUnk"
	ErrWriterCannotAudit = "seoWriterAudit"
	ErrReviewerRole      = "seoReviewerRole"
	ErrJobDependency     = "ErrSeoJobDeps"
	ErrJobQuota          = "seoJobQuota"
)

// Err 把 key 转成带状态码的业务错误事实。
func Err(key string) error {
	err := facing.New(key)
	if status := StatusOf(key); status != 0 {
		return facing.WithStatus(err, status)
	}
	return err
}

// StatusOf 给出错误 key 的状态码；0 表示按默认业务失败处理。
func StatusOf(key string) int {
	switch key {
	case ErrNoCipher:
		return http.StatusInternalServerError
	case ErrProviderInvalid, ErrOAuthState, ErrProjectBad, ErrIndexInvalid,
		ErrCrawlInvalid, ErrTargetBlocked, ErrReportInvalid, ErrTaskInvalid, ErrTaskEmpty,
		ErrResearchInvalid, ErrPaidConfirm, ErrJobInvalid, ErrBudgetAmount:
		return http.StatusBadRequest
	case ErrConnectionMissing, ErrCrawlMissing, ErrReportMissing, ErrTaskMissing,
		ErrJobMissing, ErrBudgetMissing, ErrReservationGone:
		return http.StatusNotFound
	case ErrRepeatHold, ErrNotConnected, ErrCrawlRunning, ErrTaskState, ErrJobState, ErrJobNoClaim,
		ErrBudgetExceeded, ErrApprovalMismatch, ErrApprovalExpired, ErrUnknownOutcome,
		ErrWriterCannotAudit, ErrJobQuota:
		return http.StatusConflict
	case ErrApprovalRequired, ErrReviewerRole:
		return http.StatusForbidden
	case ErrOAuthFail, ErrSitemapFetch, ErrResearchFail, ErrJobDependency, ErrConnectionBad:
		return http.StatusBadGateway
	}
	return 0
}

// MsgSaved 是连接保存成功的消息事实。
const MsgSaved = enums.MsgOperationSuccess
