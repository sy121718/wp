package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/chromedp/chromedp"
)

// navGroup 是一级目录及其首个页面。
type navGroup struct {
	Group string `json:"group"`
	First string `json:"first"`
	Title string `json:"title"`
}

// navLink 是二级栏里的一个页面链接。
type navLink struct {
	Text    string `json:"text"`
	Href    string `json:"href"`
	Current bool   `json:"current"`
}

// overlayTrigger 是当前页可安全打开的抽屉 / 弹窗触发器。
type overlayTrigger struct {
	Kind string `json:"kind"`
	Text string `json:"text"`
}

// stepResult 是套餐里的一次操作结果。
type stepResult struct {
	Kind    string // 页面切换 / 抽屉 / 弹窗
	From    string
	Target  string
	VT      string
	CLS     float64
	Sources []string
	Anims   []string
	Opened  bool
	Err     string
}

// runSuite 遍历一级目录与二级页面，并在每页尝试打开抽屉与弹窗，汇总报告。
// 套餐模式忽略 -frames：逐帧落盘只服务单次切换。
func runSuite(ctx context.Context, base string, settle time.Duration) error {
	var results []stepResult

	railExpr := `JSON.stringify(Array.from(document.querySelectorAll('.rail-btn')).map(function(b){
	  return {group: b.getAttribute('data-group') || '', first: b.getAttribute('data-first-url') || b.getAttribute('href') || '', title: b.textContent.trim()};
	}))`
	var groups []navGroup
	if err := evalJSON(ctx, railExpr, &groups); err != nil {
		return fmt.Errorf("读取一级目录失败: %w", err)
	}
	// 二级栏的 DOM 里包含**所有**目录的链接（非激活组只是 CSS 隐藏），
	// 所以每个组都会枚举出同一批页面 —— 用全局 visited 去重，每页只走一次。
	visited := map[string]bool{}
	for _, g := range groups {
		if g.First != "" {
			visited[g.First] = true
		}
	}

	// 直达页（仪表盘这类无二级栏的一级项）：从起始页点一次，随后停在直达页上继续遍历目录。
	// 导航完成以「文档 id 变化」为准（点击可能被重定向或多跳），不按目标路径对等。
	for _, g := range groups {
		if g.Group != "" || g.First == "" {
			continue
		}
		fmt.Printf("[页面] 起始页 → %s ...\n", g.Title)
		before := len(snapshotAnims())
		if err := clickAndWait(ctx, clickRailHrefExpr(g.First), "直达链接 "+g.First, settle); err != nil {
			results = append(results, stepResult{Kind: "页面切换", From: "起始页", Target: g.Title, Err: err.Error()})
			continue
		}
		results = append(results, readStep(ctx, "页面切换", "起始页", g.Title, before))
		results = append(results, testOverlays(ctx, g.Title)...)
	}

	// 目录页：从直达页点一级目录 → 组首页；再逐个点组内二级链接。
	for _, g := range groups {
		if g.Group == "" || g.First == "" {
			continue
		}
		fmt.Printf("[目录] %s → %s ...\n", "一级目录", g.Title)
		if err := clickAndWait(ctx, clickRailExpr(g.Group), "一级目录 "+g.Title, settle); err != nil {
			results = append(results, stepResult{Kind: "页面切换", From: "一级目录", Target: g.Title, Err: err.Error()})
			continue
		}
		results = append(results, readStep(ctx, "页面切换", "一级目录", g.Title, 0))
		results = append(results, testOverlays(ctx, g.Title)...)

		var links []navLink
		linkExpr := `JSON.stringify(Array.from(document.querySelectorAll('#subnav a.tree-link, #subnav a.subnav-overview')).map(function(a){
		  return {text: a.textContent.trim(), href: a.getAttribute('href') || '', current: a.getAttribute('aria-current') === 'page'};
		}))`
		if err := evalJSON(ctx, linkExpr, &links); err != nil {
			continue
		}
		for _, l := range links {
			if l.Href == "" || l.Current || visited[l.Href] {
				continue
			}
			visited[l.Href] = true
			fmt.Printf("  [页面] %s → %s ...\n", g.Title, l.Text)
			before := len(snapshotAnims())
			if err := clickAndWait(ctx, clickByHrefExpr(l.Href), "二级链接 "+l.Href, settle); err != nil {
				results = append(results, stepResult{Kind: "页面切换", From: g.Title, Target: l.Text, Err: err.Error()})
				continue
			}
			results = append(results, readStep(ctx, "页面切换", g.Title, l.Text, before))
			results = append(results, testOverlays(ctx, l.Text)...)
		}
		// 回直达页，下一组的一级点击才会走「跳转到组首」分支。
		if err := chromedp.Do(ctx, chromedp.Navigate(strings.TrimRight(base, "/")+"/admin"), chromedp.WaitReady(chromedp.CSS("body")), chromedp.Sleep(500*time.Millisecond)); err != nil {
			return err
		}
	}

	printSuite(results, settle.String())
	return nil
}

// testOverlays 在当前页尝试打开第一个抽屉与第一个弹窗，记录是否打开及布局偏移。
func testOverlays(ctx context.Context, pageName string) []stepResult {
	var out []stepResult
	// 只点显式 type="button" 的触发器：默认 submit 的按钮在表单里会把「打开抽屉」变成提交写请求。
	const triggerExpr = `JSON.stringify((function(){
	  function pick(sel){
	    var els=Array.prototype.slice.call(document.querySelectorAll(sel));
	    for(var i=0;i<els.length;i++){
	      var b=els[i];
	      if(b.tagName!=='BUTTON'||b.getAttribute('type')!=='button')continue;
	      return b;
	    }
	    return null;
	  }
	  return {
	    drawer: (function(){var b=pick('button[data-drawer-open]');return b?{kind:'抽屉',text:b.textContent.trim()}:null})(),
	    modal: (function(){var b=pick('button[data-modal-open]');return b?{kind:'弹窗',text:b.textContent.trim()}:null})()
	  };
	})())`
	var t struct {
		Drawer *overlayTrigger `json:"drawer"`
		Modal  *overlayTrigger `json:"modal"`
	}
	if err := evalJSON(ctx, triggerExpr, &t); err != nil {
		return out
	}
	for _, tr := range []*overlayTrigger{t.Drawer, t.Modal} {
		if tr == nil {
			continue
		}
		sel := "button[data-drawer-open]"
		if tr.Kind == "弹窗" {
			sel = "button[data-modal-open]"
		}
		before := len(snapshotAnims())
		shiftFrom := currentShiftCount(ctx)
		clickExpr := fmt.Sprintf(`(function(){
		  var els=Array.prototype.slice.call(document.querySelectorAll(%s));
		  for(var i=0;i<els.length;i++){
		    var b=els[i];
		    if(b.tagName!=='BUTTON'||b.getAttribute('type')!=='button')continue;
		    b.click(); return 'clicked';
		  }
		  return 'not-found';
		})()`, jsString(sel))
		res, err := chromedp.Run(ctx, chromedp.Evaluate[string](clickExpr))
		if err != nil || res != "clicked" {
			continue
		}
		_ = do(ctx, chromedp.Sleep(700*time.Millisecond))
		opened, _ := checkOpened(ctx, tr.Kind)
		r := readStep(ctx, tr.Kind, pageName, tr.Text, before)
		r.Opened = opened
		// 只计入打开动作之后新增的偏移：页面自身迟到的懒加载不算到抽屉头上。
		r.CLS = 0
		r.Sources = nil
		if doc, err := readProbeDoc(ctx); err == nil {
			for i, s := range doc.Shifts {
				if i < shiftFrom {
					continue
				}
				r.CLS += s.Value
				for _, src := range s.Sources {
					r.Sources = append(r.Sources, src.Node)
				}
			}
		}
		out = append(out, r)
		// Esc 对抽屉与弹窗统一生效；关闭后再测下一个。
		_ = do(ctx, chromedp.KeyEvent("Escape"), chromedp.Sleep(300*time.Millisecond))
	}
	return out
}

// checkOpened 判断抽屉 / 弹窗是否真的出现在页面上。
func checkOpened(ctx context.Context, kind string) (bool, error) {
	expr := `(function(){
	  if (%s === '抽屉') { return !!document.querySelector('.drawer-mask:not([hidden])') || !!document.querySelector('[data-drawer-fragment]'); }
	  return !!document.querySelector('dialog[open], .wb-modal[open]');
	})()`
	return chromedp.Run(ctx, chromedp.Evaluate[bool](fmt.Sprintf(expr, jsString(kind))))
}

// readStep 汇总当前文档的观察结果与本次新增动画。
func readStep(ctx context.Context, kind, from, target string, animFrom int) stepResult {
	r := stepResult{Kind: kind, From: from, Target: target, VT: "unset"}
	doc, err := readProbeDoc(ctx)
	if err == nil {
		r.VT = doc.VT
		for _, s := range doc.Shifts {
			r.CLS += s.Value
			for _, src := range s.Sources {
				r.Sources = append(r.Sources, src.Node)
			}
		}
	}
	all := snapshotAnims()
	if animFrom < len(all) {
		for _, a := range all[animFrom:] {
			r.Anims = append(r.Anims, a.Name)
		}
	}
	return r
}

// printSuite 输出套餐结果：先逐条明细，再给最差三页。
func printSuite(results []stepResult, settleArg string) {
	var switches, overlays []stepResult
	for _, r := range results {
		if r.Kind == "页面切换" {
			switches = append(switches, r)
		} else {
			overlays = append(overlays, r)
		}
	}

	fmt.Printf("\n==== 页面切换 ====\n%-12s %-18s %-8s %-9s %s\n", "来源", "目标", "VT", "CLS", "备注")
	for _, r := range switches {
		note := ""
		if r.Err != "" {
			note = r.Err
		} else if r.CLS > 0 && len(r.Sources) > 0 {
			note = strings.Join(uniq(r.Sources), ", ")
		}
		fmt.Printf("%-12s %-18s %-8s %-9.4f %s\n", r.From, truncate(r.Target, 18), r.VT, r.CLS, note)
	}

	fmt.Printf("\n==== 抽屉 / 弹窗 ====\n%-14s %-6s %-16s %-6s %-9s %s\n", "页面", "类型", "触发器", "打开", "CLS", "动画")
	for _, r := range overlays {
		fmt.Printf("%-14s %-6s %-16s %-6v %-9.4f %s\n", truncate(r.From, 14), r.Kind, truncate(r.Target, 16), r.Opened, r.CLS, strings.Join(uniq(r.Anims), ","))
	}

	fmt.Printf("\n最差切换（CLS > 0）：\n")
	shown := 0
	for _, r := range sortedByCLS(switches) {
		if r.CLS <= 0 || shown >= 3 {
			break
		}
		fmt.Printf("  %.4f %s → %s（%s）\n", r.CLS, r.From, r.Target, strings.Join(uniq(r.Sources), ", "))
		shown++
	}
	if shown == 0 {
		fmt.Println("  无")
	}
	fmt.Printf("\n共 %d 次页面切换、%d 次抽屉/弹窗，settle=%s\n", len(switches), len(overlays), settleArg)
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

func uniq(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}

func sortedByCLS(in []stepResult) []stepResult {
	out := append([]stepResult(nil), in...)
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j].CLS > out[j-1].CLS; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

// ---- 小工具 ----

func do(ctx context.Context, actions ...chromedp.Action[chromedp.Void]) error {
	return chromedp.Do(ctx, actions...)
}

func evalJSON(ctx context.Context, expr string, out any) error {
	raw, err := chromedp.Run(ctx, chromedp.Evaluate[string](expr))
	if err != nil {
		return err
	}
	return json.Unmarshal([]byte(raw), out)
}

func clickRailExpr(group string) string {
	return fmt.Sprintf(`(function(){var b=document.querySelector('.rail-btn[data-group=%s]'); if(!b) return 'not-found'; b.click(); return 'clicked';})()`, jsString(group))
}

func clickRailHrefExpr(href string) string {
	return fmt.Sprintf(`(function(){var a=document.querySelector('a.rail-btn[href=%s]'); if(!a) return 'not-found'; a.click(); return 'clicked';})()`, jsString(href))
}

func clickByHrefExpr(href string) string {
	return fmt.Sprintf(`(function(){var a=Array.prototype.find.call(document.querySelectorAll('#subnav a'),function(n){return n.getAttribute('href')===%s;}); if(!a) return 'not-found'; a.click(); return 'clicked';})()`, jsString(href))
}

func mustClick(ctx context.Context, expr, what string) error {
	res, err := chromedp.Run(ctx, chromedp.Evaluate[string](expr))
	if err != nil {
		return err
	}
	if res != "clicked" {
		return fmt.Errorf("%s 未找到", what)
	}
	return nil
}

// clickAndWait 点击后等到「新文档 id」出现，再等 body 与 settle。
// 用文档 id 而不是目标路径：点击可能经过重定向或落到别的路径，按路径对等会误判超时。
func clickAndWait(ctx context.Context, expr, what string, settle time.Duration) error {
	oldID, err := docID(ctx)
	if err != nil {
		return err
	}
	if err := mustClick(ctx, expr, what); err != nil {
		return err
	}
	if err := waitNewDoc(ctx, oldID, 6*time.Second); err != nil {
		return err
	}
	return do(ctx, chromedp.WaitReady(chromedp.CSS("body")), chromedp.Sleep(settle))
}

func docID(ctx context.Context) (string, error) {
	return chromedp.Run(ctx, chromedp.Evaluate[string]("window.__uiProbeDocId || ''"))
}

// currentShiftCount 返回当前文档已记录的 layout-shift 条数，用于只统计动作之后的新增。
func currentShiftCount(ctx context.Context) int {
	n, err := chromedp.Run(ctx, chromedp.Evaluate[int]("(window.__uiProbeShifts||[]).length"))
	if err != nil {
		return 0
	}
	return n
}

func waitNewDoc(ctx context.Context, oldID string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		id, err := docID(ctx)
		if err == nil && id != "" && id != oldID {
			return nil
		}
		_ = do(ctx, chromedp.Sleep(40*time.Millisecond))
	}
	return fmt.Errorf("等待新文档超时（旧 id=%s）", oldID)
}
