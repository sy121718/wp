package browser

import (
	"context"
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"
	"sync"
	"time"

	"github.com/chromedp/cdproto/animation"
	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/remote"
)

// Session 是一次浏览器会话：驱动、事件采集与页面观察都挂在这里。
type Session struct {
	base   string
	ctx    context.Context
	cancel context.CancelFunc

	mu      sync.Mutex
	anims   []Anim
	frames  []Frame
	issues  []Issue
	reqURLs map[string]string
}

// observer 注入到每个新文档：记录文档指纹（导航完成判定）、pagereveal（过渡是否生效）
// 与 layout-shift（偏移值、时间、来源节点及前后矩形）。
const observer = `(function(){
  try{ window.__uiProbeDocId = 'doc-' + Date.now() + '-' + Math.random(); }catch(_){}
  function label(n){
    if(!n) return 'null';
    var c = n.className;
    if(c && typeof c !== 'string') c = (c.baseVal || '');
    c = String(c || '').trim().replace(/\s+/g,'.');
    return (n.tagName || n.nodeName).toLowerCase() + (n.id ? '#'+n.id : '') + (c ? '.'+c : '');
  }
  function rect(r){ return r ? [Math.round(r.x),Math.round(r.y),Math.round(r.width),Math.round(r.height)] : null; }
  try{
    window.__uiProbeShifts=[];
    new PerformanceObserver(function(l){
      l.getEntries().forEach(function(e){
        if(e.hadRecentInput) return;
        window.__uiProbeShifts.push({
          v:Math.round(e.value*10000)/10000,
          t:Math.round(e.startTime),
          src:(e.sources||[]).map(function(s){ return {n:label(s.node), pr:rect(s.previousRect), cr:rect(s.currentRect)}; })
        });
      });
    }).observe({type:'layout-shift',buffered:true});
    window.__uiProbeObserveShifts = PerformanceObserver.supportedEntryTypes.includes('layout-shift');
  }catch(_){}
  try{
    addEventListener('pagereveal',function(e){
      try{ window.__uiProbeVT = e.viewTransition ? 'active' : 'none'; }catch(_){}
    });
  }catch(_){}
})();`

// Open 启动（或连接）浏览器并挂上事件采集与观察器。
func Open(parent context.Context, o Options) (*Session, error) {
	if o.Base == "" {
		return nil, fmt.Errorf("缺少服务地址")
	}
	opts := append(chromedp.DefaultExecAllocatorOptions[:],
		chromedp.Flag("window-size", "1440,900"),
		chromedp.Flag("hide-scrollbars", true),
	)
	if o.UserDataDir != "" {
		opts = append(opts, chromedp.Flag("user-data-dir", o.UserDataDir))
	}
	if o.Hover {
		opts = append(opts, chromedp.Flag("blink-settings", "primaryHoverType=2,availableHoverTypes=2,primaryPointerType=4,availablePointerTypes=4"))
	}
	if !o.Headless {
		opts = append(opts, chromedp.VisibleWindow)
	}

	var allocCtx context.Context
	var cancelAlloc context.CancelFunc
	if o.Attach != "" {
		allocCtx, cancelAlloc = remote.NewAllocator(parent, o.Attach)
	} else {
		allocCtx, cancelAlloc = chromedp.NewExecAllocator(parent, opts...)
	}
	ctx, cancelCtx := chromedp.NewContext(allocCtx)
	s := &Session{
		base:    strings.TrimRight(o.Base, "/"),
		ctx:     ctx,
		reqURLs: map[string]string{},
		cancel: func() {
			cancelCtx()
			cancelAlloc()
		},
	}
	if err := chromedp.Listen(ctx, s.onEvent); err != nil {
		s.Close()
		return nil, fmt.Errorf("挂事件监听失败: %w", err)
	}
	for _, step := range []struct {
		name string
		run  func() error
	}{
		{"启用 Page 域", func() error { _, err := chromedp.Call(ctx, page.Enable, page.EnableParams{}); return err }},
		{"启用 Animation 域", func() error { _, err := chromedp.Call(ctx, animation.Enable, cdp.Empty{}); return err }},
		{"启用 Runtime 域", func() error { _, err := chromedp.Call(ctx, runtime.Enable, cdp.Empty{}); return err }},
		{"启用 Network 域", func() error { _, err := chromedp.Call(ctx, network.Enable, network.EnableParams{}); return err }},
		{"注入观察器", func() error {
			_, err := chromedp.Call(ctx, page.AddScriptToEvaluateOnNewDocument,
				page.AddScriptToEvaluateOnNewDocumentParams{Source: observer})
			return err
		}},
	} {
		if err := step.run(); err != nil {
			s.Close()
			return nil, fmt.Errorf("%s失败: %w", step.name, err)
		}
	}
	return s, nil
}

// Close 结束会话（连带关闭自行启动的浏览器）。
func (s *Session) Close() {
	if s.cancel != nil {
		s.cancel()
	}
}

// onEvent 收集动画、帧与页面故障事件。
func (s *Session) onEvent(ev any) {
	switch e := ev.(type) {
	case *animation.EventAnimationStarted:
		a := e.Animation
		if a == nil {
			return
		}
		rec := Anim{Name: a.Name, Type: string(a.Type)}
		if a.Source != nil {
			rec.Duration = a.Source.Duration
			rec.Delay = a.Source.Delay
		}
		s.mu.Lock()
		s.anims = append(s.anims, rec)
		s.mu.Unlock()
	case *page.EventScreencastFrame:
		ts := 0.0
		if e.Metadata != nil {
			ts = float64(e.Metadata.Timestamp)
		}
		s.mu.Lock()
		s.frames = append(s.frames, Frame{Data: e.Data, Timestamp: ts})
		s.mu.Unlock()
		// 帧必须回 ack，否则 Chrome 不再推下一帧；回调在事件分发里同步执行，
		// 直接 Call 会等不到回复，放到 goroutine 里发。
		go func(id int64) {
			_, _ = chromedp.Call(s.ctx, page.ScreencastFrameAck, page.ScreencastFrameAckParams{SessionID: id})
		}(e.SessionID)
	case *runtime.EventExceptionThrown:
		ed := e.ExceptionDetails
		if ed == nil {
			return
		}
		detail := ed.Text
		if ed.Exception != nil && ed.Exception.Description != "" {
			detail = ed.Exception.Description
		}
		// ResizeObserver 的循环告警是浏览器已知噪声，不算页面故障。
		if strings.Contains(detail, "ResizeObserver loop") {
			return
		}
		s.mu.Lock()
		s.issues = append(s.issues, Issue{Kind: "异常", Detail: firstLine(detail), URL: ed.URL})
		s.mu.Unlock()
	case *network.EventRequestWillBeSent:
		s.mu.Lock()
		if len(s.reqURLs) > 2000 {
			s.reqURLs = map[string]string{}
		}
		s.reqURLs[string(e.RequestID)] = e.Request.URL
		s.mu.Unlock()
	case *network.EventLoadingFailed:
		if e.Canceled || strings.Contains(e.ErrorText, "ERR_ABORTED") {
			return
		}
		if !issueResourceType(string(e.Type)) {
			return
		}
		s.mu.Lock()
		u := s.reqURLs[string(e.RequestID)]
		s.issues = append(s.issues, Issue{Kind: "请求失败", Detail: e.ErrorText, URL: u})
		s.mu.Unlock()
	case *network.EventResponseReceived:
		if e.Response == nil || e.Response.Status < 400 {
			return
		}
		if !issueResourceType(string(e.Type)) {
			return
		}
		s.mu.Lock()
		s.issues = append(s.issues, Issue{Kind: "HTTP " + fmt.Sprint(e.Response.Status), Detail: e.Response.StatusText, URL: e.Response.URL})
		s.mu.Unlock()
	}
}

// BaseURL 返回会话配置的站点根地址。
func (s *Session) BaseURL() string { return s.base }

// Eval 在当前文档执行 JS 并把结果解成 T。
func Eval[T any](s *Session, expr string) (T, error) {
	return chromedp.Run(s.ctx, chromedp.Evaluate[T](expr))
}

// Do 依次执行无返回值动作。
func (s *Session) Do(actions ...chromedp.Action[chromedp.Void]) error {
	return chromedp.Do(s.ctx, actions...)
}

// Sleep 等待时长（受会话上下文约束）。
func (s *Session) Sleep(d time.Duration) error {
	return chromedp.Do(s.ctx, chromedp.Sleep(d))
}

// WaitFor 等待浏览器中的断言成立，超时与求值错误由调用方处理。
func (s *Session) WaitFor(expr string, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(s.ctx, timeout)
	defer cancel()
	for {
		ok, err := chromedp.Run(ctx, chromedp.Evaluate[bool](expr))
		if err != nil || ok {
			return err
		}
		if err := chromedp.Do(ctx, chromedp.Sleep(40*time.Millisecond)); err != nil {
			return fmt.Errorf("等待页面状态 %s：%w", expr, err)
		}
	}
}

// WaitBody 等 body 就绪。
func (s *Session) WaitBody() error {
	return chromedp.Do(s.ctx, chromedp.WaitReady(chromedp.CSS("body")))
}

// Navigate 直接跳转（不产生换页过渡）并等加载完成。
func (s *Session) Navigate(u string) error {
	return chromedp.Do(s.ctx, chromedp.Navigate(u), chromedp.WaitReady(chromedp.CSS("body")))
}

// Click 用真实指针点击 CSS 选择器对应的元素。
func (s *Session) Click(selector string, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(s.ctx, timeout)
	defer cancel()
	return chromedp.Do(ctx, chromedp.Click(chromedp.CSS(selector)))
}

// ConfirmClick 点击并确认一次预期的原生确认框，缺少确认框时返回错误。
func (s *Session) ConfirmClick(selector string, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(s.ctx, timeout)
	defer cancel()
	done := make(chan error, 1)
	dialogs := chromedp.Events(ctx, page.JavascriptDialogOpening)
	go func() {
		for event, err := range dialogs {
			if err != nil {
				done <- err
				return
			}
			if event.Type != page.DialogTypeConfirm {
				done <- fmt.Errorf("预期确认框，实际收到 %s", event.Type)
				return
			}
			_, err = chromedp.Call(ctx, page.HandleJavaScriptDialog, page.HandleJavaScriptDialogParams{Accept: true})
			done <- err
			return
		}
	}()
	if err := chromedp.Do(ctx, chromedp.Click(chromedp.CSS(selector))); err != nil {
		return err
	}
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return fmt.Errorf("未观察到确认框：%w", ctx.Err())
	}
}

// Hover 把真实指针移到元素中心，用于测量悬停态。元素需已可见。
func (s *Session) Hover(selector string, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(s.ctx, timeout)
	defer cancel()
	expr := fmt.Sprintf(`(() => {
		const el = document.querySelector(%s);
		if (!el) return null;
		el.scrollIntoView({block:'center', inline:'center'});
		const r = el.getBoundingClientRect();
		if (r.width < 1 || r.height < 1) return null;
		return [r.x + r.width / 2, r.y + r.height / 2];
	})()`, jsString(selector))
	center, err := chromedp.Run(ctx, chromedp.Evaluate[[]float64](expr))
	if err != nil {
		return err
	}
	if len(center) != 2 {
		return fmt.Errorf("悬停目标 %s 不可见", selector)
	}
	return chromedp.Do(ctx, chromedp.MouseEvent(chromedp.MouseMoved, center[0], center[1]))
}

// MoveMouse 把指针移到视口坐标，用于清除悬停态。
func (s *Session) MoveMouse(x, y float64) error {
	return chromedp.Do(s.ctx, chromedp.MouseEvent(chromedp.MouseMoved, x, y))
}

// ClickExpr 执行点击表达式，返回表达式结果（"clicked"/"not-found" 等）。
func (s *Session) ClickExpr(expr string) (string, error) {
	return Eval[string](s, expr)
}

// MustClick 执行点击表达式；结果不是 clicked 且没有报错时，按「找不到」返回。
func (s *Session) MustClick(expr, what string) error {
	res, err := s.ClickExpr(expr)
	if err != nil {
		return err
	}
	if res != "clicked" {
		return fmt.Errorf("%s 未找到", what)
	}
	return nil
}

// DocID 返回当前文档指纹。
func (s *Session) DocID() (string, error) {
	return Eval[string](s, "window.__uiProbeDocId || ''")
}

// WaitNewDoc 等文档指纹变化（点击后导航完成的最直接信号，兼容重定向）。
func (s *Session) WaitNewDoc(oldID string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		id, err := s.DocID()
		if err == nil && id != "" && id != oldID {
			return nil
		}
		_ = s.Sleep(40 * time.Millisecond)
	}
	return fmt.Errorf("等待新文档超时（旧 id=%s）", oldID)
}

// ClickAndWait 点击后等新文档出现，再等 body 与 settle。
func (s *Session) ClickAndWait(expr, what string, settle time.Duration) error {
	oldID, err := s.DocID()
	if err != nil {
		return err
	}
	if err := s.MustClick(expr, what); err != nil {
		return err
	}
	if err := s.WaitNewDoc(oldID, 6*time.Second); err != nil {
		return err
	}
	return chromedp.Do(s.ctx, chromedp.WaitReady(chromedp.CSS("body")), chromedp.Sleep(settle))
}

// ReadDoc 读回当前文档的观察结果。
func (s *Session) ReadDoc() (Doc, error) {
	const readExpr = `JSON.stringify({
  vt: window.__uiProbeVT || 'unset',
  observingShifts: window.__uiProbeObserveShifts === true,
  shifts: window.__uiProbeShifts || [],
  anims: (document.getAnimations ? document.getAnimations({subtree:true}) : []).map(function(a){
    return {name: a.animationName || 'CSSTransition', type: a.constructor.name, state: a.playState};
  })
})`
	raw, err := Eval[string](s, readExpr)
	var doc Doc
	if err != nil {
		return doc, err
	}
	if err := json.Unmarshal([]byte(raw), &doc); err != nil {
		return doc, err
	}
	if !doc.ObservingShifts {
		return doc, fmt.Errorf("当前文档未成功启用布局偏移观察器")
	}
	return doc, nil
}

// ShiftCount 返回当前文档已记录的 layout-shift 条数。
func (s *Session) ShiftCount() int {
	n, err := Eval[int](s, "(window.__uiProbeShifts||[]).length")
	if err != nil {
		return 0
	}
	return n
}

// Anims 返回已收集动画事件的副本。
func (s *Session) Anims() []Anim {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Anim(nil), s.anims...)
}

// Issues 返回已收集页面故障的副本。
func (s *Session) Issues() []Issue {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Issue(nil), s.issues...)
}

// Frames 返回已收集帧的副本。
func (s *Session) Frames() []Frame {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Frame(nil), s.frames...)
}

// jsString 把任意文本转成安全的 JS 字符串字面量。
func jsString(v string) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// firstLine 取错误首行，报告里不铺整段堆栈。
func firstLine(v string) string {
	if i := strings.IndexByte(v, '\n'); i >= 0 {
		return v[:i]
	}
	return v
}

// issueResourceType 只把文档、接口与脚本的失败算页面故障；
// 图片/字体等静态资源缺失记录噪音大，不进报告。
func issueResourceType(t string) bool {
	switch t {
	case "Document", "XHR", "Fetch", "Script":
		return true
	}
	return false
}
