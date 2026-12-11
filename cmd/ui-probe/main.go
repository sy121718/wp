// Command ui-probe 用 chromedp 驱动本机 Chrome，对后台一次整页导航做「抓帧 + 动画语义」探针：
//
//   - 监听 CDP Animation 域：记录 CSS 过渡/动画与 View Transition 的名称、类型、时长；
//   - 在新文档注入 pagereveal / layout-shift 观察器：报告跨文档过渡是否生效、布局偏移多少；
//   - 可选把 Page.startScreencast 的帧落盘，按时间戳命名，便于逐帧回看。
//
// 用法：
//
//	go run ./cmd/ui-probe -from /admin/coupons -to-text 全部订单
//	go run ./cmd/ui-probe -link-selector '.rail a.rail-btn' -to-text 仪表盘
//	go run ./cmd/ui-probe -headless=false            # 打开可见窗口观察
//	go run ./cmd/ui-probe -frames=false              # 只跑语义断言，不落盘帧
//
// 前置：服务以 debug 模式运行（/admin/dev-login 一键登录才可用）。探针每次启动一个独立的
// headless Chrome（临时 profile），不影响你在用的浏览器。
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/chromedp/cdproto/animation"
	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"
)

// animRecord 是 Animation 域里一条动画事件的摘要。
type animRecord struct {
	Name     string
	Type     string
	Duration float64
	Delay    float64
}

// frameRecord 是一张 screencast 帧。
type frameRecord struct {
	Data      []byte
	Timestamp float64 // CDP 元数据里的单调秒
}

// probeDoc 是从目标文档读回的观察结果（由注入脚本写入 window）。
type probeDoc struct {
	VT     string  `json:"vt"`
	Shifts []shift `json:"shifts"`
	Anims  []struct {
		Name  string `json:"name"`
		Type  string `json:"type"`
		State string `json:"state"`
	} `json:"anims"`
}

type shift struct {
	Value   float64    `json:"v"`
	Time    int64      `json:"t"`
	Sources []shiftSrc `json:"src"`
}

// shiftSrc 是布局偏移的来源元素及前后矩形。
type shiftSrc struct {
	Node    string  `json:"n"`
	Prev    []int64 `json:"pr"`
	Current []int64 `json:"cr"`
}

// 事件回调与主流程共享的收集区。
var (
	probeMu     sync.Mutex
	probeAnims  []animRecord
	probeFrames []frameRecord
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "ui-probe:", err)
		os.Exit(1)
	}
}

func run() error {
	base := flag.String("base", "http://127.0.0.1:8080", "服务根地址")
	from := flag.String("from", "/admin/coupons", "起始页路径（会经 /admin/dev-login 登录后进入）")
	toText := flag.String("to-text", "", "要点击的链接文本（必填，去除首尾空白后精确匹配）")
	linkSelector := flag.String("link-selector", "#subnav a", "链接选择器")
	recordFrames := flag.Bool("frames", true, "是否把 screencast 帧落盘（套餐模式下忽略）")
	outDir := flag.String("out", "tmp/ui-probe", "帧输出根目录")
	headless := flag.Bool("headless", true, "是否无头运行")
	settle := flag.Duration("settle", 1500*time.Millisecond, "每次操作后等待稳定时长")
	timeout := flag.Duration("timeout", 45*time.Second, "整次探针超时（套餐模式自动放宽到 15m）")
	suite := flag.String("suite", "", "套餐模式：pages=遍历全部页面切换并试开抽屉/弹窗；空=单次切换")
	gate := flag.Bool("gate", false, "门禁模式：套餐结果超过阈值时以退出码 1 结束（供测试脚本/CI 调用）")
	maxSwitchCLS := flag.Float64("max-switch-cls", 0.02, "门禁：单次换页允许的最大累计 CLS")
	maxInteractionCLS := flag.Float64("max-interaction-cls", 0.02, "门禁：单次交互（抽屉/浮层/批量/外壳）允许的最大累计 CLS（富文本挂载约 0.011）")
	allowVTSkip := flag.Bool("allow-vt-skip", false, "门禁：允许换页未走 View Transition（默认不允许）")
	flag.Parse()

	if *suite == "" && strings.TrimSpace(*toText) == "" {
		return errors.New("必须提供 -to-text（要点击的菜单文本），或用 -suite pages 跑套餐")
	}
	if *suite != "" && *timeout == 45*time.Second {
		*timeout = 15 * time.Minute
	}

	// 观察器注入到每个新文档：pagereveal 记录跨文档过渡是否带上 viewTransition；
	// layout-shift 记录没有用户输入的偏移（CLS 来源），供导航后读取。
	const observer = `(function(){
  try{ window.__uiProbeDocId = 'doc-' + Date.now() + '-' + Math.random(); }catch(_){}
  function label(n){
    if(!n) return 'null';
    var c = n.className;
    if(c && typeof c !== 'string') c = (c.baseVal || '');
    c = String(c || '').trim().replace(/\s+/g,'.');
    return n.tagName.toLowerCase() + (n.id ? '#'+n.id : '') + (c ? '.'+c : '');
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
  }catch(_){}
  try{
    addEventListener('pagereveal',function(e){
      try{ window.__uiProbeVT = e.viewTransition ? 'active' : 'none'; }catch(_){}
    });
  }catch(_){}
})();`

	opts := append(chromedp.DefaultExecAllocatorOptions[:],
		chromedp.Flag("window-size", "1440,900"),
		chromedp.Flag("hide-scrollbars", true),
	)
	if !*headless {
		opts = append(opts, chromedp.VisibleWindow)
	}
	allocCtx, cancelAlloc := chromedp.NewExecAllocator(context.Background(), opts...)
	defer cancelAlloc()

	ctx, cancelCtx := chromedp.NewContext(allocCtx)
	defer cancelCtx()
	ctx, cancelTimeout := context.WithTimeout(ctx, *timeout)
	defer cancelTimeout()

	// 事件监听先挂上，再启用域/导航，避免漏掉第一帧和最早动画。
	if err := chromedp.Listen(ctx, func(ev any) {
		switch e := ev.(type) {
		case *animation.EventAnimationStarted:
			a := e.Animation
			if a == nil {
				return
			}
			rec := animRecord{Name: a.Name, Type: string(a.Type)}
			if a.Source != nil {
				rec.Duration = a.Source.Duration
				rec.Delay = a.Source.Delay
			}
			probeMu.Lock()
			probeAnims = append(probeAnims, rec)
			probeMu.Unlock()
		case *page.EventScreencastFrame:
			ts := 0.0
			if e.Metadata != nil {
				ts = float64(e.Metadata.Timestamp)
			}
			probeMu.Lock()
			probeFrames = append(probeFrames, frameRecord{Data: e.Data, Timestamp: ts})
			probeMu.Unlock()
			// 帧必须回 ack，否则 Chrome 不再推下一帧；回调在事件分发里同步执行，
			// 直接 Call 会等不到回复，放到 goroutine 里发。
			go func(id int64) {
				_, _ = chromedp.Call(ctx, page.ScreencastFrameAck, page.ScreencastFrameAckParams{SessionID: id})
			}(e.SessionID)
		}
	}); err != nil {
		return fmt.Errorf("挂事件监听失败: %w", err)
	}

	// ===== 启用域、注入观察器、登录并进入起始页 =====
	if _, err := chromedp.Call(ctx, page.Enable, page.EnableParams{}); err != nil {
		return fmt.Errorf("启用 Page 域失败: %w", err)
	}
	if _, err := chromedp.Call(ctx, animation.Enable, cdp.Empty{}); err != nil {
		return fmt.Errorf("启用 Animation 域失败: %w", err)
	}
	if _, err := chromedp.Call(ctx, page.AddScriptToEvaluateOnNewDocument,
		page.AddScriptToEvaluateOnNewDocumentParams{Source: observer}); err != nil {
		return fmt.Errorf("注入观察器失败: %w", err)
	}

	entry := *from
	loginURL := strings.TrimRight(*base, "/") + "/admin/dev-login?to=" + url.QueryEscape(entry)
	if err := chromedp.Do(ctx,
		chromedp.Navigate(loginURL),
		chromedp.WaitReady(chromedp.CSS("body")),
	); err != nil {
		return fmt.Errorf("打开起始页失败（服务是否以 debug 模式运行？）: %w", err)
	}

	// 套餐模式：遍历所有页面与覆盖层，不走单次抓帧路径。
	if *suite != "" {
		return runSuite(ctx, *base, *settle, gateConfig{
			Enabled:           *gate,
			MaxSwitchCLS:      *maxSwitchCLS,
			MaxInteractionCLS: *maxInteractionCLS,
			AllowVTSkip:       *allowVTSkip,
		})
	}

	// 先开录再点，避免漏掉第一帧。
	if *recordFrames {
		q := int64(70)
		if _, err := chromedp.Call(ctx, page.StartScreencast, page.StartScreencastParams{
			Format:        page.StartScreencastFormatJpeg,
			Quality:       &q,
			MaxWidth:      1440,
			MaxHeight:     900,
			EveryNthFrame: 1,
		}); err != nil {
			return fmt.Errorf("启动 screencast 失败: %w", err)
		}
	}

	clickExpr := fmt.Sprintf(`(function(){
  var sel=%s, text=%s;
  var el=Array.prototype.find.call(document.querySelectorAll(sel),function(n){return n.textContent.trim()===text;});
  if(!el) return 'not-found';
  el.click();
  return 'clicked';
})()`, jsString(*linkSelector), jsString(*toText))

	clickResult, err := chromedp.Run(ctx, chromedp.Evaluate[string](clickExpr))
	if err != nil {
		return fmt.Errorf("执行点击失败: %w", err)
	}
	if clickResult != "clicked" {
		return fmt.Errorf("未找到文本为 %q 的链接（选择器 %s）", *toText, *linkSelector)
	}

	if err := chromedp.Do(ctx, chromedp.Sleep(*settle)); err != nil {
		return fmt.Errorf("等待换页稳定失败: %w", err)
	}

	if *recordFrames {
		_, _ = chromedp.Call(ctx, page.StopScreencast, cdp.Empty{})
	}

	// ===== 读回新文档的观察结果 =====
	doc, readErr := readProbeDoc(ctx)

	// ===== 落盘帧 =====
	var saved int
	var frameDir string
	probeMu.Lock()
	collected := append([]frameRecord(nil), probeFrames...)
	probeMu.Unlock()
	if *recordFrames && len(collected) > 0 {
		frameDir = filepath.Join(*outDir, time.Now().Format("20060102-150405"))
		if err := os.MkdirAll(frameDir, 0o755); err != nil {
			return fmt.Errorf("创建帧目录失败: %w", err)
		}
		t0 := collected[0].Timestamp
		for i, f := range collected {
			ms := int((f.Timestamp - t0) * 1000)
			name := filepath.Join(frameDir, fmt.Sprintf("frame-%03d-%05dms.jpg", i, ms))
			if err := os.WriteFile(name, f.Data, 0o644); err != nil {
				return fmt.Errorf("写帧失败: %w", err)
			}
			saved++
		}
	}

	// ===== 报告 =====
	printReport(*from, *toText, *linkSelector, saved, frameDir, doc, snapshotAnims(), readErr)
	return nil
}

// readProbeDoc 读回当前文档注入的观察结果。
func readProbeDoc(ctx context.Context) (probeDoc, error) {
	const readExpr = `JSON.stringify({
  vt: window.__uiProbeVT || 'unset',
  shifts: window.__uiProbeShifts || [],
  anims: (document.getAnimations ? document.getAnimations({subtree:true}) : []).map(function(a){
    return {name: a.animationName || 'CSSTransition', type: a.constructor.name, state: a.playState};
  })
})`
	raw, err := chromedp.Run(ctx, chromedp.Evaluate[string](readExpr))
	var doc probeDoc
	if err != nil {
		return doc, err
	}
	err = json.Unmarshal([]byte(raw), &doc)
	return doc, err
}

// snapshotAnims 返回已收集动画事件的副本。
func snapshotAnims() []animRecord {
	probeMu.Lock()
	defer probeMu.Unlock()
	return append([]animRecord(nil), probeAnims...)
}

// printReport 输出人读摘要：过渡是否生效、动画事件、布局偏移、帧数。
func printReport(from, toText, selector string, savedFrames int, frameDir string, doc probeDoc, anims []animRecord, readErr error) {
	fmt.Printf("导航：%s → %q（%s）\n", from, toText, selector)

	switch doc.VT {
	case "active":
		fmt.Println("pagereveal：active（跨文档 View Transition 已生效）")
	case "none":
		fmt.Println("pagereveal：none（过渡被跳过：检查另一侧 opt-in、导航耗时是否超过 ~4s）")
	default:
		fmt.Println("pagereveal：unset（事件未触发或注入失败）")
	}

	vtCount := 0
	for _, a := range anims {
		if strings.Contains(a.Name, "view-transition") {
			vtCount++
		}
	}
	fmt.Printf("Animation 事件：共 %d 条，其中 View Transition 相关 %d 条\n", len(anims), vtCount)
	limit := len(anims)
	if limit > 12 {
		limit = 12
	}
	for _, a := range anims[:limit] {
		fmt.Printf("  - %-46s type=%-12s duration=%.0fms\n", a.Name, a.Type, a.Duration)
	}
	if len(anims) > limit {
		fmt.Printf("  … 其余 %d 条省略\n", len(anims)-limit)
	}

	var cls float64
	for _, s := range doc.Shifts {
		cls += s.Value
	}
	fmt.Printf("布局偏移（layout-shift，无用户输入）：%d 条，累计 %.4f\n", len(doc.Shifts), cls)
	for i, s := range doc.Shifts {
		if i >= 5 {
			fmt.Printf("  … 其余 %d 条省略\n", len(doc.Shifts)-5)
			break
		}
		fmt.Printf("  - t=%dms value=%.4f", s.Time, s.Value)
		if len(s.Sources) > 0 {
			fmt.Printf("，来源：")
			for j, src := range s.Sources {
				if j > 0 {
					fmt.Printf("；")
				}
				fmt.Printf("%s %v→%v", src.Node, src.Prev, src.Current)
			}
		}
		fmt.Println()
	}

	if len(doc.Anims) > 0 {
		fmt.Printf("换页后仍在跑的动画（document.getAnimations）：%d 条\n", len(doc.Anims))
	}
	for i, a := range doc.Anims {
		if i >= 5 {
			fmt.Printf("  … 其余省略\n")
			break
		}
		fmt.Printf("  - %s（%s，%s）\n", a.Name, a.Type, a.State)
	}

	if savedFrames > 0 {
		fmt.Printf("帧：%d 张 → %s\n", savedFrames, frameDir)
	} else if frameDir == "" {
		fmt.Println("帧：未录制（-frames=false 或无帧）")
	}
	if readErr != nil {
		fmt.Printf("读取页面观察结果失败：%v\n", readErr)
	}
}

// jsString 把任意文本转成安全的 JS 字符串字面量。
func jsString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}
