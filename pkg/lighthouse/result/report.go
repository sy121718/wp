// Package result 定义移动页面体检的公开结果，不依赖测量进程和代理。
package result

// Report 只保留分类分、性能读数和可操作的诊断，不向调用方传递原始 LHR、截图或页面片段。
type Report struct {
	LCPElement *LCPElement    `json:"lcpElement,omitempty"`
	Scores     map[string]int `json:"scores"`
	Incomplete bool           `json:"incomplete"`
	Metrics    Metrics        `json:"metrics"`
	Issues     []Issue        `json:"issues"`
}

// Metrics 除 CLS 是原始偏移分数外，其他值均为毫秒。
type Metrics struct {
	FCP float64 `json:"fcp"`
	LCP float64 `json:"lcp"`
	TBT float64 `json:"tbt"`
	CLS float64 `json:"cls"`
	SI  float64 `json:"si"`
}

type Issue struct {
	Category string  `json:"category"`
	Kind     string  `json:"kind"`
	NodeID   string  `json:"nodeId,omitempty"`
	Resource string  `json:"resource,omitempty"`
	Value    float64 `json:"value,omitempty"`
}
