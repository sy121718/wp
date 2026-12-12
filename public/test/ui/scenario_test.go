//go:build uitest

package ui_test

import (
	"fmt"
	json "go_wp/pkg/jsonx"
	"net/url"
	"strings"
	"time"

	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
	"go_wp/pkg/test/browser"
)

// overlayTrigger 是当前页可安全打开的抽屉 / 弹窗触发器。
type overlayTrigger struct {
	Kind string `json:"kind"`
	Text string `json:"text"`
}

// runPages 遍历一级目录与二级页面，并在每页试一遍页签、视图、浮层、批量与首个抽屉/弹窗。
// 返回逐条结果；报告、故障与门禁由调用方分别调用 printSuite / printIssues / CheckGate。
func runPages(s *browser.Session, settle time.Duration) ([]browser.StepResult, error) {
	var results []browser.StepResult

	railExpr := `JSON.stringify(Array.from(document.querySelectorAll('.rail-btn')).map(function(b){
	  return {group: b.getAttribute('data-group') || '', first: b.getAttribute('data-first-url') || b.getAttribute('href') || '', title: b.textContent.trim()};
	}))`
	var groups []NavGroup
	if err := evalJSON(s, railExpr, &groups); err != nil {
		return nil, fmt.Errorf("读取一级目录失败: %w", err)
	}
	if len(groups) == 0 {
		return nil, fmt.Errorf("后台一级目录没有入口")
	}
	// 每个目录只遍历自己的菜单，按实际链接去重。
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
		if err := clickPage(s, clickRailHrefExpr(g.First), g.First, settle); err != nil {
			results = append(results, browser.StepResult{Kind: "页面切换", From: "起始页", Target: g.Title, Err: err.Error()})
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
		if err := clickPage(s, clickRailExpr(g.Group), g.First, settle); err != nil {
			results = append(results, browser.StepResult{Kind: "页面切换", From: "一级目录", Target: g.Title, Err: err.Error()})
			continue
		}
		results = append(results, readStep(s, "页面切换", "一级目录", g.Title, 0))
		results = append(results, testInteractions(s, g.Title)...)

		var links []NavLink
		linkExpr := fmt.Sprintf(`JSON.stringify(Array.from(document.querySelectorAll('#subnav .subnav-group[data-group]')).
		  filter(node => node.getAttribute('data-group') === %s).
		  flatMap(node => Array.from(node.querySelectorAll('a.tree-link, a.subnav-overview'))).map(function(a){
		    return {text: a.textContent.trim(), href: a.getAttribute('href') || '', current: a.getAttribute('aria-current') === 'page'};
		  }))`, jsString(g.Group))
		if err := evalJSON(s, linkExpr, &links); err != nil {
			return results, fmt.Errorf("读取 %s 二级目录失败: %w", g.Title, err)
		}
		for _, l := range links {
			if l.Href == "" || l.Current || visited[l.Href] {
				continue
			}
			visited[l.Href] = true
			fmt.Printf("  [页面] %s → %s ...\n", g.Title, l.Text)
			before := len(s.Anims())
			if err := clickPage(s, clickByHrefExpr(g.Group, l.Href), l.Href, settle); err != nil {
				results = append(results, browser.StepResult{Kind: "页面切换", From: g.Title, Target: l.Text, Err: err.Error()})
				continue
			}
			results = append(results, readStep(s, "页面切换", g.Title, l.Text, before))
			results = append(results, testInteractions(s, l.Text)...)
		}
		// 回直达页，下一组的一级点击才会走「跳转到组首」分支。
		if err := s.Navigate(s.BaseURL() + "/admin"); err != nil {
			return results, err
		}
		_ = s.Sleep(500 * time.Millisecond)
	}

	results = append(results, testShell(s)...)
	return results, nil
}

func clickPage(s *browser.Session, expr, target string, settle time.Duration) error {
	if err := s.ClickAndWait(expr, target, settle); err != nil {
		return err
	}
	u, err := url.Parse(target)
	if err != nil {
		return err
	}
	return s.WaitFor(fmt.Sprintf(`location.pathname === %s && !!document.querySelector('#adminMainContent')`, jsString(u.EscapedPath())), time.Second)
}

// testInteractions 在当前页依次测试页签、视图切换、日期/下拉浮层、批量选择，再测抽屉与弹窗。
func testInteractions(s *browser.Session, pageName string) []browser.StepResult {
	var out []browser.StepResult
	out = append(out, testTabs(s, pageName)...)
	out = append(out, testViewToggle(s, pageName)...)
	out = append(out, testPickers(s, pageName)...)
	out = append(out, testBulk(s, pageName)...)
	out = append(out, testOverlays(s, pageName)...)
	return out
}

// clickAndMeasure 执行一次点击、等待，再汇总动作之后的偏移；check 用于判定目标是否真的出现。
func clickAndMeasure(s *browser.Session, kind, pageName, target, clickExpr string, wait time.Duration, check string) browser.StepResult {
	animFrom := len(s.Anims())
	shiftFrom := s.ShiftCount()
	res, err := s.ClickExpr(clickExpr)
	if err != nil || res != "clicked" {
		return browser.StepResult{Kind: kind, From: pageName, Target: target, Err: "触发器不可用"}
	}
	var stateErr error
	if check != "" {
		stateErr = s.WaitFor(check, 4*time.Second)
	}
	if err := s.Sleep(wait); err != nil && stateErr == nil {
		stateErr = err
	}
	r := readStepSince(s, kind, pageName, target, animFrom, shiftFrom)
	if stateErr != nil {
		r.Err = stateErr.Error()
	}
	r.Opened = check != "" && stateErr == nil
	return r
}

// testOverlays 在当前页尝试打开第一个抽屉与第一个弹窗，记录是否打开及布局偏移。
func testOverlays(s *browser.Session, pageName string) []browser.StepResult {
	var out []browser.StepResult
	// 只点显式 type="button" 的触发器：默认 submit 的按钮在表单里会把「打开抽屉」变成提交写请求。
	const triggerExpr = `JSON.stringify((function(){
	  function pick(sel){
	    var els=Array.prototype.slice.call(document.querySelectorAll(sel));
	    for(var i=0;i<els.length;i++){
	      var b=els[i];
	      if(b.tagName!=='BUTTON'||b.getAttribute('type')!=='button'||b.disabled||!b.getClientRects().length)continue;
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
		return []browser.StepResult{{Kind: "浮层", From: pageName, Err: err.Error()}}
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
		    if(b.tagName!=='BUTTON'||b.getAttribute('type')!=='button'||b.disabled||!b.getClientRects().length)continue;
		    b.click(); return 'clicked';
		  }
		  return 'not-found';
		})()`, jsString(sel))
		res, err := s.ClickExpr(clickExpr)
		if err != nil || res != "clicked" {
			out = append(out, browser.StepResult{Kind: tr.Kind, From: pageName, Target: tr.Text, Err: "触发器不可用"})
			continue
		}
		opened := s.WaitFor(overlayReady(tr.Kind), 4*time.Second)
		_ = s.Sleep(350 * time.Millisecond)
		r := readStepSince(s, tr.Kind, pageName, tr.Text, animFrom, shiftFrom)
		r.Opened = opened == nil
		if opened != nil {
			r.Err = opened.Error()
		}
		if err := closeOverlay(s, tr.Kind); err != nil && r.Err == "" {
			r.Err = err.Error()
		}
		out = append(out, r)
	}
	return out
}

// testTabs 逐页签点击，确认目标面板可见并测偏移。
func testTabs(s *browser.Session, pageName string) []browser.StepResult {
	var out []browser.StepResult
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
func testViewToggle(s *browser.Session, pageName string) []browser.StepResult {
	var out []browser.StepResult
	const probeExpr = `(function(){var b=document.querySelector('[data-list-view-toggle]'); return b && b.getClientRects().length ? 'ok' : 'skip';})()`
	if res, err := browser.Eval[string](s, probeExpr); err != nil || res != "ok" {
		return out
	}
	const clickExpr = `(function(){var b=document.querySelector('[data-list-view-toggle]'); if(!b) return 'not-found'; b.click(); return 'clicked';})()`
	const mode = `document.documentElement.classList.contains('admin-list-view-cards')`
	cards, err := browser.Eval[bool](s, mode)
	if err != nil {
		return []browser.StepResult{{Kind: "视图", From: pageName, Err: err.Error()}}
	}
	check := fmt.Sprintf(`(%s) === %t`, mode, !cards)
	out = append(out, clickAndMeasure(s, "视图", pageName, "列表/卡片", clickExpr, 500*time.Millisecond, check))
	// 切回列表态。
	_, _ = s.ClickExpr(clickExpr)
	_ = s.Sleep(200 * time.Millisecond)
	return out
}

// testPickers 打开日期区间与自绘下拉（内容区内的第一个），确认浮层出现后 Esc 关闭。
func testPickers(s *browser.Session, pageName string) []browser.StepResult {
	var out []browser.StepResult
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
		if res, err := browser.Eval[string](s, p.probe); err != nil || res != "ok" {
			continue
		}
		out = append(out, clickAndMeasure(s, "浮层", pageName, p.target, p.click, 350*time.Millisecond, p.check))
		_ = s.Do(chromedp.KeyEvent(kb.Escape), chromedp.Sleep(250*time.Millisecond))
	}
	return out
}

// testBulk 勾选全选，确认批量条出现后取消（不清空选择会污染后续页）。
func testBulk(s *browser.Session, pageName string) []browser.StepResult {
	var out []browser.StepResult
	const probeExpr = `(function(){
	  var b=document.querySelector('[data-check-all]');
	  var rows=document.querySelectorAll('tbody [data-check-item]').length;
	  return b && rows > 0 && b.getClientRects().length ? 'ok' : 'skip';
	})()`
	if res, err := browser.Eval[string](s, probeExpr); err != nil || res != "ok" {
		return out
	}
	const clickExpr = `(function(){var b=document.querySelector('[data-check-all]'); if(!b) return 'not-found'; b.click(); return 'clicked';})()`
	out = append(out, clickAndMeasure(s, "批量", pageName, "全选", clickExpr, 350*time.Millisecond, `!!document.querySelector('[data-bulk-bar]:not([hidden])')`))
	_, _ = s.ClickExpr(clickExpr)
	_ = s.Sleep(200 * time.Millisecond)
	return out
}

// testShell 测一次外壳交互：主题切换与侧栏固定（各切回原状态）。
func testShell(s *browser.Session) []browser.StepResult {
	var out []browser.StepResult
	const readTheme = `(function(){return document.documentElement.getAttribute('data-theme') || '';})()`
	before, _ := browser.Eval[string](s, readTheme)
	r := clickAndMeasure(s, "外壳", "品牌栏", "切换主题", `(function(){var b=document.querySelector('[data-theme-toggle]'); if(!b) return 'not-found'; b.click(); return 'clicked';})()`, 200*time.Millisecond, "")
	after, _ := browser.Eval[string](s, readTheme)
	r.Opened = before != "" && after != before
	out = append(out, r)
	_, _ = s.ClickExpr(`(function(){var b=document.querySelector('[data-theme-toggle]'); b&&b.click();})()`)
	_ = s.Sleep(150 * time.Millisecond)

	// 固定按钮只在有二级栏的页面存在；直达页（仪表盘）先跳到一个组首页。
	if res, _ := browser.Eval[string](s, `document.getElementById('pinBtn')?'ok':'skip'`); res != "ok" {
		if href, err := browser.Eval[string](s, `(function(){var b=document.querySelector('.rail-btn[data-first-url]'); return b?b.getAttribute('data-first-url'):'';})()`); err == nil && href != "" {
			_ = s.Navigate(s.BaseURL() + href)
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

// overlayReady 只接受已加载且可见的对应内容。
func overlayReady(kind string) string {
	if kind == "抽屉" {
		return `(function(){
		  const panel = document.querySelector('[data-drawer]:not([hidden])');
		  const body = panel?.querySelector('[data-drawer-body]:not([aria-busy="true"])');
		  const content = body?.firstElementChild;
		  return !!content?.getClientRects().length && !panel.querySelector('[data-write-status]:not([hidden])');
		})()`
	}
	return `!!document.querySelector('dialog[open], .wb-modal[open]')?.getClientRects().length`
}

func closeOverlay(s *browser.Session, kind string) error {
	if err := s.Do(chromedp.KeyEvent(kb.Escape)); err != nil {
		return err
	}
	if kind == "抽屉" {
		return s.WaitFor(`!document.querySelector('[data-drawer]:not([hidden])')`, 4*time.Second)
	}
	return s.WaitFor(`!document.querySelector('dialog[open], .wb-modal[open]')`, 4*time.Second)
}

// readStep 汇总当前文档的观察结果与本次新增动画。
func readStep(s *browser.Session, kind, from, target string, animFrom int) browser.StepResult {
	return readStepSince(s, kind, from, target, animFrom, 0)
}

// readStepSince 只统计 shiftFrom 之后新增的布局偏移，用于「动作本身」的归因。
func readStepSince(s *browser.Session, kind, from, target string, animFrom, shiftFrom int) browser.StepResult {
	r := browser.StepResult{Kind: kind, From: from, Target: target, VT: "unset"}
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
	} else {
		r.Err = err.Error()
	}
	all := s.Anims()
	if animFrom < len(all) {
		for _, a := range all[animFrom:] {
			r.Anims = append(r.Anims, a.Name)
		}
	}
	return r
}

// printSuite 输出套餐明细：先逐条，再给最差三页。
func printSuite(results []browser.StepResult, settle string) {
	var switches, overlays []browser.StepResult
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

// printIssues 输出页面级故障：未捕获异常、失败请求与 4xx/5xx（按 URL+类型去重）。
func printIssues(issues []browser.Issue) {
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

func evalJSON(s *browser.Session, expr string, out any) error {
	raw, err := browser.Eval[string](s, expr)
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

func clickByHrefExpr(group, href string) string {
	return fmt.Sprintf(`(function(){
	  const section = Array.from(document.querySelectorAll('#subnav .subnav-group[data-group]')).find(node => node.getAttribute('data-group') === %s);
	  const link = section && Array.from(section.querySelectorAll('a')).find(node => node.getAttribute('href') === %s);
	  if (!link) return 'not-found';
	  link.click();
	  return 'clicked';
	})()`, jsString(group), jsString(href))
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

func sortedByCLS(in []browser.StepResult) []browser.StepResult {
	out := append([]browser.StepResult(nil), in...)
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j].CLS > out[j-1].CLS; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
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

func jsString(v string) string {
	b, _ := json.Marshal(v)
	return string(b)
}
