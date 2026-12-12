package browser

import (
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
	json "go_wp/pkg/jsonx"
)

// VisualReport 区分可复现的渲染错误、排版建议和无法自动确定的背景。
type VisualReport struct {
	Errors, Advice, Review []string
	Measured               int
}

//go:embed visual.js
var inspectVisual string

//go:embed layout.js
var inspectLayout string

// QualityFinding 记录一项可定位的视觉异常，不携带页面正文。
type QualityFinding struct {
	Category string `json:"category"`
	Rule     string `json:"rule"`
	Target   string `json:"target"`
	Detail   string `json:"detail"`
	Level    string `json:"level"`
}

// QualityReport 按维度记录实际采样数，零次采样与检查通过分开统计。
type QualityReport struct {
	Coverage map[string]int   `json:"coverage"`
	Findings []QualityFinding `json:"findings"`
}

// LogQuality 将每个视口的覆盖与异常分行记录，避免长列表被 go test -json 拆成不完整的事件。
func (r QualityReport) LogQuality(t testing.TB, page string, width int64, theme, sample string) {
	t.Helper()
	log := func(label string, value any) {
		t.Helper()
		data, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("%s %s", label, data)
	}
	log("VISUAL-SAMPLE", map[string]any{"page": page, "width": width, "theme": theme, "sample": sample, "coverage": r.Coverage, "count": len(r.Findings)})
	for _, f := range r.Findings {
		log("VISUAL-FINDING", map[string]any{"sample": sample, "finding": f})
		if f.Level == "error" {
			t.Errorf("%s %dpx %s: %s", page, width, f.Target, f.Detail)
		}
	}
}

//go:embed quality.js
var inspectQuality string

// InspectQuality 检查内容分布、视觉层级、同类样式、内容完整性和首屏平衡。
func (s *Session) InspectQuality(root, items, primary string) (QualityReport, error) {
	return s.InspectQualityWith(root, items, primary, nil, false)
}

// InspectQualityWith 追加业务必需字段，并可只测几何（纯间隔组件不冒充内容检查）。
func (s *Session) InspectQualityWith(root, items, primary string, required []string, geometryOnly bool) (QualityReport, error) {
	if required == nil {
		required = []string{}
	}
	req, err := json.Marshal(required)
	if err != nil {
		return QualityReport{}, err
	}
	expr := fmt.Sprintf("(%s)({root:%s,items:%s,primary:%s,required:%s,geometryOnly:%t})",
		inspectQuality, jsString(root), jsString(items), jsString(primary), req, geometryOnly)
	return Eval[QualityReport](s, expr)
}

// InspectLayout 检查内容区内同级列表项。列数为零时只提示可疑留白，非空主图选择器要求逐项加载成功。
func (s *Session) InspectLayout(root, items string, columns int, media string) (VisualReport, error) {
	expr := fmt.Sprintf("(%s)({root:%s,items:%s,columns:%d,media:%s})", inspectLayout, jsString(root), jsString(items), columns, jsString(media))
	return Eval[VisualReport](s, expr)
}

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
