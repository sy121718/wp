// Package waf 提供只检查请求的 Coraza 与 CRS 观察引擎。
package waf

import "time"

const (
	MinBodyLimit int64 = 64 << 10
	MaxBodyLimit int64 = 2 << 20

	BodyInspectionDisabled      = "disabled"
	BodyInspectionNone          = "none"
	BodyInspectionFull          = "full"
	BodyInspectionMultipart     = "multipart"
	BodyInspectionTooLarge      = "too_large"
	BodyInspectionUnsupported   = "unsupported"
	BodyInspectionReadError     = "read_error"
	BodyInspectionEngineError   = "engine_error"
	BodyInspectionMetadataLimit = "metadata_limit"
)

// Config 只包含观察策略，不提供拦截或任意规则执行入口。
type Config struct {
	Enabled       bool  `json:"enabled"`
	BodyLimit     int64 `json:"bodyLimit"`
	ParanoiaLevel int   `json:"paranoiaLevel"`
}

func DefaultConfig() Config {
	return Config{Enabled: true, BodyLimit: 1 << 20, ParanoiaLevel: 1}
}

// Metadata 由已匹配路由和可信代理链提供，不接收原始 URL 或查询值。
type Metadata struct {
	RequestID   string `json:"requestId"`
	Route       string `json:"route"`
	ClientIP    string `json:"clientIp"`
	CountryCode string `json:"countryCode"`
}

// Match 只保留规则事实，不保留匹配原文、规则载荷或请求头。
type Match struct {
	ID       int `json:"id"`
	Severity int `json:"severity"`
}

type Result struct {
	Metadata
	Time           time.Time `json:"time"`
	Method         string    `json:"method"`
	BodyInspection string    `json:"bodyInspection"`
	Matches        []Match   `json:"matches"`
	Error          bool      `json:"error"`
}

// Status 是当前生效策略与本进程观测计数。
type Status struct {
	Config
	EngineVersion string `json:"engineVersion"`
	CRSVersion    string `json:"crsVersion"`
	Requests      uint64 `json:"requests"`
	Matched       uint64 `json:"matched"`
	Skipped       uint64 `json:"skipped"`
	Errors        uint64 `json:"errors"`
}
