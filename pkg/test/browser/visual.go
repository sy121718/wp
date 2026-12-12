package browser

import (
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
)

// VisualReport 区分可复现的渲染错误、排版建议和无法自动确定的背景。
type VisualReport struct {
	Errors, Advice, Review []string
	Measured               int
}

//go:embed visual.js
var inspectVisual string

// InspectVisual 检查一组同角色文字，操作目标还要求滚动后中心可命中。
// role 采用 Material 3 的 body、label、title、headline、display；建议不作为硬门禁。
func (s *Session) InspectVisual(selector, role string, interactive bool) (VisualReport, error) {
	expr := fmt.Sprintf("(%s)(%s,%s,%t)", inspectVisual, jsString(selector), jsString(role), interactive)
	return Eval[VisualReport](s, expr)
}

// InspectVisible 只测当前布局中可见的叶子文字，不滚动，也不触发隐藏的菜单或操作。
func (s *Session) InspectVisible(selector, role string) (VisualReport, error) {
	expr := fmt.Sprintf(`(() => {
		const nodes = Array.from(document.querySelectorAll(%s)).filter(el =>
			el instanceof HTMLElement && el.checkVisibility({opacityProperty:true,visibilityProperty:true}) &&
			el.getBoundingClientRect().width > 1 && el.getBoundingClientRect().height > 1 &&
			!el.closest('[aria-hidden=true], [inert], :disabled') && el.innerText.trim() &&
			!Array.from(el.children).some(c => c.innerText?.trim()));
		if (!nodes.length) return {measured:0,errors:[],review:[],advice:[]};
		return (%s)(nodes,%s,false);
	})()`, jsString(selector), inspectVisual, jsString(role))
	return Eval[VisualReport](s, expr)
}

// CheckVisual 用于要求确定结论的纯色样本。复杂背景请用 InspectVisual 单列复核。
func (s *Session) CheckVisual(t testing.TB, selector, role string, interactive bool) {
	t.Helper()
	r, err := s.InspectVisual(selector, role, interactive)
	if err != nil {
		t.Fatalf("视觉采样 %s: %v", selector, err)
	}
	t.Logf("%s 实测对比度 %d 处，排版建议 %v，待复核 %v", selector, r.Measured, r.Advice, r.Review)
	if len(r.Errors) != 0 {
		t.Fatalf("%s: %s", selector, strings.Join(r.Errors, "; "))
	}
	if r.Measured == 0 || len(r.Review) != 0 {
		t.Fatalf("%s 必测样本缺少确定的对比度结论：%v", selector, r.Review)
	}
}

// CaptureFailure 在受控夹具失败时保留视口截图。须在关闭会话前 defer 调用。
func (s *Session) CaptureFailure(t testing.TB) {
	if !t.Failed() {
		return
	}
	dir := os.Getenv("GOWP_TEST_EVIDENCE")
	if dir == "" {
		return
	}
	name := filepath.Join(dir, strings.ReplaceAll(t.Name(), "/", "_")+".png")
	png, err := chromedp.Run(s.ctx, chromedp.CaptureScreenshot())
	if err == nil {
		err = os.MkdirAll(dir, 0o700)
	}
	if err == nil {
		err = os.WriteFile(name, png, 0o600)
	}
	if err != nil {
		t.Errorf("保留失败截图: %v", err)
		return
	}
	t.Logf("失败截图：%s", name)
}
