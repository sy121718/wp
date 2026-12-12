package browser

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"
)

// RunOnce 对一次换页做抓帧与观察：点击目标、等待稳定、读回结果，可选把帧落盘。
func RunOnce(s *Session, o OnceOptions) error {
	if o.RecordFrames {
		q := int64(70)
		if _, err := chromedp.Call(s.ctx, page.StartScreencast, page.StartScreencastParams{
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
})()`, jsString(o.Selector), jsString(o.ToText))
	res, err := s.ClickExpr(clickExpr)
	if err != nil {
		return fmt.Errorf("执行点击失败: %w", err)
	}
	if res != "clicked" {
		return fmt.Errorf("未找到文本为 %q 的链接（选择器 %s）", o.ToText, o.Selector)
	}
	if err := s.Sleep(o.Settle); err != nil {
		return fmt.Errorf("等待换页稳定失败: %w", err)
	}
	if o.RecordFrames {
		_, _ = chromedp.Call(s.ctx, page.StopScreencast, cdp.Empty{})
	}

	doc, readErr := s.ReadDoc()

	var saved int
	var frameDir string
	frames := s.Frames()
	if o.RecordFrames && len(frames) > 0 {
		frameDir = filepath.Join(o.OutDir, time.Now().Format("20060102-150405"))
		if err := os.MkdirAll(frameDir, 0o755); err != nil {
			return fmt.Errorf("创建帧目录失败: %w", err)
		}
		t0 := frames[0].Timestamp
		for i, f := range frames {
			ms := int((f.Timestamp - t0) * 1000)
			name := filepath.Join(frameDir, fmt.Sprintf("frame-%03d-%05dms.jpg", i, ms))
			if err := os.WriteFile(name, f.Data, 0o644); err != nil {
				return fmt.Errorf("写帧失败: %w", err)
			}
			saved++
		}
	}

	printOnceReport(o, saved, frameDir, doc, s.Anims(), readErr)
	return nil
}

// printOnceReport 输出单次换页的人读摘要。
func printOnceReport(o OnceOptions, savedFrames int, frameDir string, doc Doc, anims []Anim, readErr error) {
	fmt.Printf("导航：%s → %q（%s）\n", o.From, o.ToText, o.Selector)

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
	for _, sh := range doc.Shifts {
		cls += sh.Value
	}
	fmt.Printf("布局偏移（layout-shift，无用户输入）：%d 条，累计 %.4f\n", len(doc.Shifts), cls)
	for i, sh := range doc.Shifts {
		if i >= 5 {
			fmt.Printf("  … 其余 %d 条省略\n", len(doc.Shifts)-5)
			break
		}
		fmt.Printf("  - t=%dms value=%.4f", sh.Time, sh.Value)
		if len(sh.Sources) > 0 {
			fmt.Printf("，来源：")
			for j, src := range sh.Sources {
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
