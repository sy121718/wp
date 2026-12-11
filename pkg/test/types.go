// Package test 是本仓的 UI 测试基座：基于 CDP（chromedp）驱动 Chrome，把后台壳的
// 导航、覆盖层与布局观察做成可直接调用的能力，供 public/test/ui 的场景测试使用。
//
// 它只依赖 chromedp/cdproto 与标准库，不 import internal；业务语义不在这里，
// 后台壳的交互语义（菜单、抽屉、页签、浮层、批量条）按 CSS 契约表达。
package test

import "time"

// Options 是浏览器会话的启动参数。
type Options struct {
	// Base 是服务根地址（如 http://127.0.0.1:8080）；Login 拼 dev-login 用。
	Base string
	// Headless 为 false 时打开可见窗口。
	Headless bool
	// UserDataDir 非空时使用固定 profile（保留登录态与偏好）。
	UserDataDir string
	// Attach 非空时连接已有浏览器（浏览器级 WebSocket 调试地址），不再自行启动。
	Attach string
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
	VT     string  `json:"vt"`
	Shifts []Shift `json:"shifts"`
	Anims  []struct {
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

// GateConfig 是门禁阈值；Enabled=false 时只出报告，不改变退出码。
type GateConfig struct {
	Enabled           bool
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

// NavGroup 是一级目录及其首个页面（套餐遍历用）。
type NavGroup struct {
	Group string `json:"group"`
	First string `json:"first"`
	Title string `json:"title"`
}

// NavLink 是二级栏里的一个页面链接。
type NavLink struct {
	Text    string `json:"text"`
	Href    string `json:"href"`
	Current bool   `json:"current"`
}
