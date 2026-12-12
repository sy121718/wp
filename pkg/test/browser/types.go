// Package browser 提供 CDP 浏览器会话、动作、故障采集和布局观测。
package browser

import "time"

// Options 是浏览器会话的启动参数。
type Options struct {
	// Base 是服务根地址（如 http://127.0.0.1:8080）。
	Base string
	// Headless 为 false 时打开可见窗口。
	Headless bool
	// UserDataDir 非空时使用固定 profile（保留登录态与偏好）。
	UserDataDir string
	// Attach 非空时连接已有浏览器（浏览器级 WebSocket 调试地址），不再自行启动。
	Attach string
	// Hover 让无头浏览器具备鼠标悬停能力（hover:hover / pointer:fine）。
	// 无头 Chrome 默认 hover:none，@media (hover: hover) 里的样式不会生效。
	Hover bool
}

// Anim 是 Animation 域里一条动画事件的摘要。
type Anim struct {
	Name     string
	Type     string
	Duration float64
	Delay    float64
}

// Frame 是一张 screencast 帧。
type Frame struct {
	Data      []byte
	Timestamp float64
}

// Issue 是页面级故障：未捕获异常、失败请求或 4xx/5xx 响应。
type Issue struct {
	Kind   string
	Detail string
	URL    string
}

// ShiftSrc 是布局偏移的来源元素及前后矩形。
type ShiftSrc struct {
	Node    string  `json:"n"`
	Prev    []int64 `json:"pr"`
	Current []int64 `json:"cr"`
}

// Shift 是一次布局偏移。
type Shift struct {
	Value   float64    `json:"v"`
	Time    int64      `json:"t"`
	Sources []ShiftSrc `json:"src"`
}

// Doc 是从页面注入观察器读回的当前文档事实。
type Doc struct {
	ObservingShifts bool    `json:"observingShifts"`
	VT              string  `json:"vt"`
	Shifts          []Shift `json:"shifts"`
	Anims           []struct {
		Name  string `json:"name"`
		Type  string `json:"type"`
		State string `json:"state"`
	} `json:"anims"`
}

// StepResult 是套餐里的一次操作结果。
type StepResult struct {
	Kind    string // 页面切换 / 抽屉 / 弹窗 / 页签 / 视图 / 浮层 / 批量 / 外壳
	From    string
	Target  string
	VT      string
	CLS     float64
	Sources []string
	Anims   []string
	Opened  bool
	Err     string
}

// GateConfig 是门禁阈值与必测场景。
type GateConfig struct {
	RequiredKinds     []string
	MaxSwitchCLS      float64
	MaxInteractionCLS float64
	AllowVTSkip       bool
}

// OnceOptions 是单次换页抓帧的参数。
type OnceOptions struct {
	From         string
	ToText       string
	Selector     string
	RecordFrames bool
	OutDir       string
	Settle       time.Duration
}
