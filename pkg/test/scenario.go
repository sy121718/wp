package test

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/chromedp/chromedp"
)

// overlayTrigger 是当前页可安全打开的抽屉 / 弹窗触发器。
type overlayTrigger struct {
	Kind string `json:"kind"`
	Text string `json:"text"`
}

// RunPages 遍历一级目录与二级页面，并在每页试一遍页签、视图、浮层、批量与首个抽屉/弹窗。
// 返回逐条结果；报告、故障与门禁由调用方分别调用 PrintSuite / PrintIssues / CheckGate。
func RunPages(s *Session, settle time.Duration, gate GateConfig) ([]StepResult, error) {
	var results []StepResult

	railExpr := `JSON.stringify(Array.from(document.querySelectorAll('.rail-btn')).map(function(b){
	  return {group: b.getAttribute('data-group') || '', first: b.getAttribute('data-first-url') || b.getAttribute('href') || '', title: b.textContent.trim()};
	}))`
	var groups []NavGroup
	if err := evalJSON(s, railExpr, &groups); err != nil {
		return nil, fmt.Errorf("读取一级目录失败: %w", err)
	}
	// 二级栏的 DOM 里包含所有目录的链接（非激活组只是 CSS 隐藏），
	// 每个组都会枚举出同一批页面 —— 用全局 visited 去重，每页只走一次。
	visited := map[string]bool{}
	for _, g := range groups {
		if g.First != "" {
			visited[g.First] = true
		}
	}

	// 直达页（仪表盘这类无二级栏的一级项）：从起始页点一次，随后停在直达页上继续遍历目录。
	// 导航完成以「文档指纹变化」为准（点击可能被重定向或多跳），不按目标路径对等。
	for _, g := range groups {
		if g.Group != "" || g.First == "" {
			continue
		}
		fmt.Printf("[页面] 起始页 → %s ...\n", g.Title)
		before := len(s.Anims())
		if err := s.ClickAndWait(clickRailHrefExpr(g.First), "直达链接 "+g.First, settle); err != nil {
			results = append(results, StepResult{Kind: "页面切换", From: "起始页", Target: g.Title, Err: err.Error()})
			continue
		}
		results = append(results, readStep(s, "页面切换", "起始页", g.Title, before))
		results = append(results, testInteractions(s, g.Title)...)
	}

	// 目录页：从直达页点一级目录 → 组首页；再逐个点组内二级链接。
	for _, g := range groups {
		if g.Group == "" || g.First == "" {
			continue
		}
		fmt.Printf("[目录] %s → %s ...\n", "一级目录", g.Title)
		if err := s.ClickAndWait(clickRailExpr(g.Group), "一级目录 "+g.Title, settle); err != nil {
			results = append(results, StepResult{Kind: "页面切换", From: "一级目录", Target: g.Title, Err: err.Error()})
			continue
		}
		results = append(results, readStep(s, "页面切换", "一级目录", g.Title, 0))
		results = append(results, testInteractions(s, g.Title)...)

		var links []NavLink
		linkExpr := `JSON.stringify(Array.from(document.querySelectorAll('#subnav a.tree-link, #subnav a.subnav-overview')).map(function(a){
		  return {text: a.textContent.trim(), href: a.getAttribute('href') || '', current: a.getAttribute('aria-current') === 'page'};
		}))`
		if err := evalJSON(s, linkExpr, &links); err != nil {
			continue
		}
		for _, l := range links {
			if l.Href == "" || l.Current || visited[l.Href] {
				continue
			}
			visited[l.Href] = true
			fmt.Printf("  [页面] %s → %s ...\n", g.Title, l.Text)
			before := len(s.Anims())
			if err := s.ClickAndWait(clickByHrefExpr(l.Href), "二级链接 "+l.Href, settle); err != nil {
				results = append(results, StepResult{Kind: "页面切换", From: g.Title, Target: l.Text, Err: err.Error()})
				continue
			}
			results = append(results, readStep(s, "页面切换", g.Title, l.Text, before))
			results = append(results, testInteractions(s, l.Text)...)
		}
		// 回直达页，下一组的一级点击才会走「跳转到组首」分支。
		if err := s.Navigate(s.base + "/admin"); err != nil {
			return results, err
		}
		_ = s.Sleep(500 * time.Millisecond)
	}

	results = append(results, testShell(s)...)
	_ = gate // 门禁判定由调用方 CheckGate 完成；保留参数便于后续内联扩展
	return results, nil
}

// testInteractions 在当前页依次测试页签、视图切换、日期/下拉浮层、批量选择，再测抽屉与弹窗。
func testInteractions(s *Session, pageName string) []StepResult {
	var out []StepResult
	out = append(out, testTabs(s, pageName)...)
	out = append(out, testViewToggle(s, pageName)...)
	out = append(out, testPickers(s, pageName)...)
	out = append(out, testBulk(s, pageName)...)
	out = append(out, testOverlays(s, pageName)...)
	return out
}

// clickAndMeasure 执行一次点击、等待，再汇总动作之后的偏移；check 用于判定目标是否真的出现。
func clickAndMeasure(s *Session, kind, pageName, target, clickExpr string, wait time.Duration, check string) StepResult {
	animFrom := len(s.Anims())
	shiftFrom := s.ShiftCount()
	res, err := s.ClickExpr(clickExpr)
	if err != nil || res != "clicked" {
		return StepResult{Kind: kind, From: pageName, Target: target, Err: "触发器不可用"}
	}
	_ = s.Sleep(wait)
	r := readStepSince(s, kind, pageName, target, animFrom, shiftFrom)
	if check != "" {
		opened, _ := Eval[bool](s, check)
		r.Opened = opened
	}
	return r
}

// testOverlays 在当前页尝试打开第一个抽屉与第一个弹窗，记录是否打开及布局偏移。
func testOverlays(s *Session, pageName string) []StepResult {
	var out []StepResult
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
	if err := evalJSON(s, triggerExpr, &t); err != nil {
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
		animFrom := len(s.Anims())
		shiftFrom := s.ShiftCount()
		clickExpr := fmt.Sprintf(`(function(){
		  var els=Array.prototype.slice.call(document.querySelectorAll(%s));
		  for(var i=0;i<els.length;i++){
		    var b=els[i];
		    if(b.tagName!=='BUTTON'||b.getAttribute('type')!=='button')continue;
		    b.click(); return 'clicked';
		  }
		  return 'not-found';
		})()`, jsString(sel))
		res, err := s.ClickExpr(clickExpr)
		if err != nil || res != "clicked" {
			continue
		}
		_ = s.Sleep(700 * time.Millisecond)
		opened, _ := checkOpened(s, tr.Kind)
		r := readStepSince(s, tr.Kind, pageName, tr.Text, animFrom, shiftFrom)
		r.Opened = opened
		out = append(out, r)
		// Esc 对抽屉与弹窗统一生效；关闭后再测下一个。
		_ = s.Do(chromedp.KeyEvent("Escape"), chromedp.Sleep(300*time.Millisecond))
	}
	return out
}

// testTabs 逐页签点击，确认目标面板可见并测偏移。
func testTabs(s *Session, pageName string) []StepResult {
	var out []StepResult
	const listExpr = `JSON.stringify(Array.from(document.querySelectorAll('[role="tab"]')).filter(function(t){
	  if (t.getClientRects().length === 0) return false;
	  // 带 href 的“页签”其实是导航链接（如 analytics 的 tab 化入口），点了会离开页面。
	  if (t.tagName === 'A' && t.getAttribute('href')) return false;
	  return true;
	}).map(function(t){ return {label: t.textContent.trim(), controls: t.getAttribute('aria-controls') || ''}; }))`
	var tabs []struct {
		Label    string `json:"label"`
		Controls string `json:"controls"`
	}
	if err := evalJSON(s, listExpr, &tabs); err != nil || len(tabs) < 2 {
		return out
	}
	for i, tab := range tabs {
		if i >= 6 || tab.Controls == "" {
			continue
		}
		clickExpr := fmt.Sprintf(`(function(){var t=document.querySelector('[role="tab"][aria-controls=%s]'); if(!t) return 'not-found'; t.click(); return 'clicked';})()`, jsString(tab.Controls))
		check := fmt.Sprintf(`(function(){var p=document.getElementById(%s); return !!p && !p.hidden && getComputedStyle(p).display !== 'none';})()`, jsString(tab.Controls))
		out = append(out, clickAndMeasure(s, "页签", pageName, tab.Label, clickExpr, 350*time.Millisecond, check))
	}
	return out
}

// testViewToggle 切换一次列表/卡片视图（再切回，避免影响后续页）。
func testViewToggle(s *Session, pageName string) []StepResult {
	var out []StepResult
	const probeExpr = `(function(){var b=document.querySelector('[data-list-view-toggle]'); return b && b.getClientRects().length ? 'ok' : 'skip';})()`
	if res, err := Eval[string](s, probeExpr); err != nil || res != "ok" {
		return out
	}
	const clickExpr = `(function(){var b=document.querySelector('[data-list-view-toggle]'); if(!b) return 'not-found'; b.click(); return 'clicked';})()`
	out = append(out, clickAndMeasure(s, "视图", pageName, "列表/卡片", clickExpr, 500*time.Millisecond, ""))
	// 切回列表态。
	_, _ = s.ClickExpr(clickExpr)
	_ = s.Sleep(200 * time.Millisecond)
	return out
}

// testPickers 打开日期区间与自绘下拉（内容区内的第一个），确认浮层出现后 Esc 关闭。
func testPickers(s *Session, pageName string) []StepResult {
	var out []StepResult
	type picker struct {
		target string
		probe  string
		click  string
		check  string
	}
	pickers := []picker{
		{"日期区间", `(function(){var t=document.querySelector('.wbd-trigger'); return t && t.getClientRects().length ? 'ok':'skip';})()`,
			`(function(){var t=document.querySelector('.wbd-trigger'); if(!t) return 'not-found'; t.click(); return 'clicked';})()`,
			`!!document.querySelector('.wbd-pop:not([hidden])')`},
		{"下拉", `(function(){var t=document.querySelector('#adminMainContent .wbs-trigger'); return t && t.getClientRects().length ? 'ok':'skip';})()`,
			`(function(){var t=document.querySelector('#adminMainContent .wbs-trigger'); if(!t) return 'not-found'; t.click(); return 'clicked';})()`,
			`!!document.querySelector('.wbs-menu:not([hidden])')`},
	}
	for _, p := range pickers {
		if res, err := Eval[string](s, p.probe); err != nil || res != "ok" {
			continue
		}
		out = append(out, clickAndMeasure(s, "浮层", pageName, p.target, p.click, 350*time.Millisecond, p.check))
		_ = s.Do(chromedp.KeyEvent("Escape"), chromedp.Sleep(250*time.Millisecond))
	}
	return out
}

// testBulk 勾选全选，确认批量条出现后取消（不清空选择会污染后续页）。
func testBulk(s *Session, pageName string) []StepResult {
	var out []StepResult
	const probeExpr = `(function(){
	  var b=document.querySelector('[data-check-all]');
	  var rows=document.querySelectorAll('tbody [data-check-item]').length;
	  return b && rows > 0 && b.getClientRects().length ? 'ok' : 'skip';
	})()`
	if res, err := Eval[string](s, probeExpr); err != nil || res != "ok" {
		return out
	}
	const clickExpr = `(function(){var b=document.querySelector('[data-check-all]'); if(!b) return 'not-found'; b.click(); return 'clicked';})()`
	out = append(out, clickAndMeasure(s, "批量", pageName, "全选", clickExpr, 350*time.Millisecond, `!!document.querySelector('[data-bulk-bar]:not([hidden])')`))
	_, _ = s.ClickExpr(clickExpr)
	_ = s.Sleep(200 * time.Millisecond)
	return out
}

// testShell 测一次外壳交互：主题切换与侧栏固定（各切回原状态）。
func testShell(s *Session) []StepResult {
	var out []StepResult
	const readTheme = `(function(){return document.documentElement.getAttribute('data-theme') || '';})()`
	before, _ := Eval[string](s, readTheme)
	r := clickAndMeasure(s, "外壳", "品牌栏", "切换主题", `(function(){var b=document.querySelector('[data-theme-toggle]'); if(!b) return 'not-found'; b.click(); return 'clicked';})()`, 200*time.Millisecond, "")
	after, _ := Eval[string](s, readTheme)
	r.Opened = before != "" && after != before
	out = append(out, r)
	_, _ = s.ClickExpr(`(function(){var b=document.querySelector('[data-theme-toggle]'); b&&b.click();})()`)
	_ = s.Sleep(150 * time.Millisecond)

	// 固定按钮只在有二级栏的页面存在；直达页（仪表盘）先跳到一个组首页。
	if res, _ := Eval[string](s, `document.getElementById('pinBtn')?'ok':'skip'`); res != "ok" {
		if href, err := Eval[string](s, `(function(){var b=document.querySelector('.rail-btn[data-first-url]'); return b?b.getAttribute('data-first-url'):'';})()`); err == nil && href != "" {
			_ = s.Navigate(s.base + href)
			_ = s.Sleep(400 * time.Millisecond)
		}
	}
	pin := clickAndMeasure(s, "外壳", "品牌栏", "固定侧栏", `(function(){var b=document.getElementById('pinBtn'); if(!b) return 'not-found'; b.click(); return 'clicked';})()`, 300*time.Millisecond,
		`document.body.classList.contains('sidebar-pinned')`)
	out = append(out, pin)
	_, _ = s.ClickExpr(`(function(){var b=document.getElementById('pinBtn'); b&&b.click();})()`)
	_ = s.Sleep(150 * time.Millisecond)
	return out
}

// checkOpened 判断抽屉 / 弹窗是否真的出现在页面上。
func checkOpened(s *Session, kind string) (bool, error) {
	expr := `(function(){
	  if (%s === '抽屉') { return !!document.querySelector('.drawer-mask:not([hidden])') || !!document.querySelector('[data-drawer-fragment]'); }
	  return !!document.querySelector('dialog[open], .wb-modal[open]');
	})()`
	return Eval[bool](s, fmt.Sprintf(expr, jsString(kind)))
}

// readStep 汇总当前文档的观察结果与本次新增动画。
func readStep(s *Session, kind, from, target string, animFrom int) StepResult {
	return readStepSince(s, kind, from, target, animFrom, 0)
}

// readStepSince 只统计 shiftFrom 之后新增的布局偏移，用于「动作本身」的归因。
func readStepSince(s *Session, kind, from, target string, animFrom, shiftFrom int) StepResult {
	r := StepResult{Kind: kind, From: from, Target: target, VT: "unset"}
	doc, err := s.ReadDoc()
	if err == nil {
		r.VT = doc.VT
		for i, sh := range doc.Shifts {
			if i < shiftFrom {
				continue
			}
			r.CLS += sh.Value
			for _, src := range sh.Sources {
				r.Sources = append(r.Sources, src.Node)
			}
		}
	}
	all := s.Anims()
	if animFrom < len(all) {
		for _, a := range all[animFrom:] {
			r.Anims = append(r.Anims, a.Name)
		}
	}
	return r
}

// PrintSuite 输出套餐明细：先逐条，再给最差三页。
func PrintSuite(results []StepResult, settle string) {
	var switches, overlays []StepResult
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

	fmt.Printf("\n==== 覆盖层 / 交互 ====\n%-14s %-6s %-16s %-6s %-9s %s\n", "页面", "类型", "目标", "打开", "CLS", "动画")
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
	fmt.Printf("\n共 %d 次页面切换、%d 次覆盖层/交互，settle=%s\n", len(switches), len(overlays), settle)
}

// PrintIssues 输出页面级故障：未捕获异常、失败请求与 4xx/5xx（按 URL+类型去重）。
func PrintIssues(issues []Issue) {
	fmt.Printf("\n==== 页面故障 ====\n共 %d 条\n", len(issues))
	shown := 0
	seen := map[string]bool{}
	for _, it := range issues {
		key := it.Kind + "|" + it.URL + "|" + it.Detail
		if seen[key] {
			continue
		}
		seen[key] = true
		if shown >= 15 {
			fmt.Printf("  … 其余 %d 条省略\n", len(seen)-shown)
			break
		}
		fmt.Printf("  - %s %s\n    %s\n", it.Kind, it.URL, it.Detail)
		shown++
	}
}

// ---- 小工具 ----

func evalJSON(s *Session, expr string, out any) error {
	raw, err := Eval[string](s, expr)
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

func truncate(v string, n int) string {
	r := []rune(v)
	if len(r) <= n {
		return v
	}
	return string(r[:n-1]) + "…"
}

func uniq(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, v := range in {
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	return out
}

func sortedByCLS(in []StepResult) []StepResult {
	out := append([]StepResult(nil), in...)
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j].CLS > out[j-1].CLS; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}
