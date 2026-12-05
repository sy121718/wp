package jet

import (
	"context"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	jet "go_wp/pkg/view/engine"
)

// SlowRenderThreshold 是「慢渲染」判定线：单次模板渲染超过它计一次慢渲染。
//
// 诊断页的「慢渲染(>50ms)」标签与它同源（阈值随快照一起交出去），
// 改这里页面标签同步变，不会出现两处各写一个 50ms。
const SlowRenderThreshold = 50 * time.Millisecond

// maxRenderErrorRunes 是最近错误摘要的截断上限（按字符计，不按字节）。
//
// 诊断页只展示一行摘要，引擎原样错误仍然只进日志，不上页面。
const maxRenderErrorRunes = 120

// RenderStatsSnapshot 是一次读取得到的渲染统计拷贝。
type RenderStatsSnapshot struct {
	Total             int64
	Slow              int64
	SlowThreshold     time.Duration
	LastErrorTemplate string
	LastErrorText     string
}

// RenderStats 汇总页面渲染的次数、慢渲染与最近一次错误。
//
// 计数用 atomic；最近错误用互斥锁保护（一次要写模板名与摘要素两字段，必须一致），
// 读取只有 Snapshot 一个出口并返回拷贝，读者不会看到半更新状态。
type RenderStats struct {
	total atomic.Int64
	slow  atomic.Int64

	mu       sync.Mutex
	lastTpl  string
	lastText string
}

// NewRenderStats 构造一份渲染统计。
func NewRenderStats() *RenderStats { return &RenderStats{} }

// Hooks 返回接在引擎渲染生命周期上的观测钩子：只记录，不改变渲染结果。
//
// 未注册钩子的 Set 在 RenderContext 里完全不进钩子分支，零额外开销。
func (s *RenderStats) Hooks() jet.RenderHooks {
	return jet.RenderHooks{AfterRender: s.observe}
}

// observe 在每次渲染结束后记录耗时与错误（成功与失败都会进来）。
func (s *RenderStats) observe(_ context.Context, templateName string, duration time.Duration, err error) {
	if s == nil {
		return
	}
	s.total.Add(1)
	if duration > SlowRenderThreshold {
		s.slow.Add(1)
	}
	if err != nil {
		s.noteError(templateName, err)
	}
}

// noteError 记录最近一次错误的摘要。
//
// 入口自己 recover 到的执行期异常不在钩子的 err 里，所以由渲染入口补记这条：
// 只写错误字段，不重复计数。
func (s *RenderStats) noteError(templateName string, err error) {
	if s == nil || err == nil {
		return
	}
	text := summarizeRenderError(err)
	s.mu.Lock()
	s.lastTpl = templateName
	s.lastText = text
	s.mu.Unlock()
}

// Snapshot 读取一份统计拷贝。
func (s *RenderStats) Snapshot() RenderStatsSnapshot {
	if s == nil {
		return RenderStatsSnapshot{SlowThreshold: SlowRenderThreshold}
	}
	s.mu.Lock()
	tpl, text := s.lastTpl, s.lastText
	s.mu.Unlock()
	return RenderStatsSnapshot{
		Total:             s.total.Load(),
		Slow:              s.slow.Load(),
		SlowThreshold:     SlowRenderThreshold,
		LastErrorTemplate: tpl,
		LastErrorText:     text,
	}
}

// summarizeRenderError 把引擎错误压成一行摘要。
//
// 空白（含换行）折叠成单个空格，再按字符截断：诊断页只露出一行摘要，
// 不把堆栈与引擎内部原文原样透到页面。
func summarizeRenderError(err error) string {
	text := strings.Join(strings.Fields(err.Error()), " ")
	if utf8.RuneCountInString(text) <= maxRenderErrorRunes {
		return text
	}
	return string([]rune(text)[:maxRenderErrorRunes]) + "…"
}

// pageRenderStats 是后台页面渲染器的统计。
//
// 装配期由 NewJetHTMLRenderWithSource 接到 Set 的 RenderHooks 上（唯一的写入点），
// 诊断页经 PageRenderStats 只读读取。其他 Set（组件集、测试集）不接钩子，
// 它们的渲染路径没有任何额外开销（AGENTS.md 不变量 9：引擎不认识业务，这里只记指标）。
var pageRenderStats = NewRenderStats()

// PageRenderStats 返回页面渲染统计的只读快照，是诊断页的唯一读口。
func PageRenderStats() RenderStatsSnapshot { return pageRenderStats.Snapshot() }
