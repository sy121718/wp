package jet

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	jet "go_wp/pkg/view/engine"
)

// hookSet 构造一个接上给定统计钩子的内存模板 Set。
func hookSet(t *testing.T, stats *RenderStats) *jet.Set {
	t.Helper()
	loader := jet.NewInMemLoader()
	loader.Set("page.html", `<p>{{ .Name }}</p>`)
	set := jet.NewSet(
		loader,
		jet.WithTemplateNameExtensions([]string{"", ".html"}),
		jet.WithRenderHooks(stats.Hooks()),
	)
	injectGlobals(set)
	return set
}

func TestRenderStatsCountsRenders(t *testing.T) {
	stats := NewRenderStats()
	set := hookSet(t, stats)

	var out strings.Builder
	if err := set.RenderContext(context.Background(), &out, "page.html", nil, map[string]string{"Name": "a"}); err != nil {
		t.Fatalf("渲染失败：%v", err)
	}
	if out.String() != "<p>a</p>" {
		t.Fatalf("渲染结果不符：%q", out.String())
	}

	snap := stats.Snapshot()
	if snap.Total != 1 || snap.Slow != 0 {
		t.Fatalf("应计数 1 次、0 次慢渲染，实际 total=%d slow=%d", snap.Total, snap.Slow)
	}
	if snap.LastErrorText != "" || snap.LastErrorTemplate != "" {
		t.Fatalf("成功渲染不应记录错误：%+v", snap)
	}
	if snap.SlowThreshold != SlowRenderThreshold {
		t.Fatalf("快照应带上判定线 %v，实际 %v", SlowRenderThreshold, snap.SlowThreshold)
	}
}

// TestRenderStatsSlowAndErrorSummary 直接驱动钩子，验证慢渲染判定与错误摘要截断。
func TestRenderStatsSlowAndErrorSummary(t *testing.T) {
	stats := NewRenderStats()
	stats.observe(context.Background(), "fast.html", time.Millisecond, nil)
	stats.observe(context.Background(), "slow.html", 2*SlowRenderThreshold, nil)

	long := strings.Repeat("内部错误 ", 60) + "\n\t堆栈第二行"
	stats.noteError("broken.html", errors.New(long))

	snap := stats.Snapshot()
	if snap.Total != 2 || snap.Slow != 1 {
		t.Fatalf("应 total=2 slow=1，实际 total=%d slow=%d", snap.Total, snap.Slow)
	}
	if snap.LastErrorTemplate != "broken.html" {
		t.Fatalf("应记录模板名，实际 %q", snap.LastErrorTemplate)
	}
	if strings.Contains(snap.LastErrorText, "\n") {
		t.Fatalf("错误摘要必须压成一行：%q", snap.LastErrorText)
	}
	if utf8.RuneCountInString(snap.LastErrorText) > maxRenderErrorRunes+1 { // +1 是截断省略号
		t.Fatalf("错误摘要应截断到 %d 字符内，实际 %d：%q",
			maxRenderErrorRunes, utf8.RuneCountInString(snap.LastErrorText), snap.LastErrorText)
	}
	if !strings.HasSuffix(snap.LastErrorText, "…") {
		t.Fatalf("超长错误应带截断省略号：%q", snap.LastErrorText)
	}
}

// TestRenderStatsConcurrent 给并发安全留证据：-race 下多 goroutine 同时写、同时读。
func TestRenderStatsConcurrent(t *testing.T) {
	stats := NewRenderStats()
	const (
		writers = 8
		perWork = 50
	)

	var wg sync.WaitGroup
	wg.Add(writers)
	for i := 0; i < writers; i++ {
		go func(id int) {
			defer wg.Done()
			for j := 0; j < perWork; j++ {
				stats.observe(context.Background(), "page.html", time.Millisecond, nil)
				if j%10 == 0 {
					stats.noteError("page.html", errors.New("并发渲染失败"))
					_ = stats.Snapshot()
				}
			}
		}(i)
	}
	wg.Wait()

	snap := stats.Snapshot()
	if want := int64(writers * perWork); snap.Total != want {
		t.Fatalf("并发计数应为 %d，实际 %d", want, snap.Total)
	}
	if snap.LastErrorTemplate != "page.html" || snap.LastErrorText == "" {
		t.Fatalf("并发写入后仍应能读到完整错误摘要：%+v", snap)
	}
}

// TestRenderStatsNilSafe 保证没接统计的渲染路径（现成 Set）零副作用。
func TestRenderStatsNilSafe(t *testing.T) {
	var stats *RenderStats
	stats.observe(context.Background(), "page.html", time.Second, errors.New("x"))
	stats.noteError("page.html", errors.New("x"))
	if got := stats.Snapshot(); got.Total != 0 || got.LastErrorText != "" {
		t.Fatalf("nil 统计应保持零值：%+v", got)
	}
}

// TestHTMLRenderViewRecordsStats 走生产入口（View → jetInstance → RenderContext → 钩子），
// 确认页面渲染器的统计确实由这条链路写出来。
func TestHTMLRenderViewRecordsStats(t *testing.T) {
	stats := NewRenderStats()
	set := hookSet(t, stats)
	render := &HTMLRender{set: set, stats: stats}

	ok := httptest.NewRecorder()
	if err := render.View(ok, httptest.NewRequest(http.MethodGet, "/", nil), http.StatusOK,
		"page.html", map[string]string{"Name": "b"}); err != nil {
		t.Fatalf("渲染失败：%v", err)
	}
	if ok.Body.String() != "<p>b</p>" {
		t.Fatalf("渲染结果不符：%q", ok.Body.String())
	}
	if snap := stats.Snapshot(); snap.Total != 1 || snap.LastErrorTemplate != "" {
		t.Fatalf("成功渲染应计数 1 次且无错误：%+v", snap)
	}

	// 模板不存在：失败必须仍然走 TemplateRenderError，且摘要进统计。
	bad := httptest.NewRecorder()
	err := render.View(bad, httptest.NewRequest(http.MethodGet, "/", nil), http.StatusOK, "missing.html", nil)
	if err == nil {
		t.Fatal("缺模板应返回错误")
	}
	var tplErr *TemplateRenderError
	if !errors.As(err, &tplErr) || tplErr.Template != "missing.html" {
		t.Fatalf("失败出口应保持 TemplateRenderError 语义：%v", err)
	}
	if bad.Body.Len() != 0 {
		t.Fatalf("失败时不应写出正文：%q", bad.Body.String())
	}
	snap := stats.Snapshot()
	if snap.Total != 2 {
		t.Fatalf("失败渲染也应计数，实际 total=%d", snap.Total)
	}
	if snap.LastErrorTemplate != "missing.html" || snap.LastErrorText == "" {
		t.Fatalf("失败摘要应记录模板名与错误文本：%+v", snap)
	}
}
