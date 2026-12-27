package aiservice

import (
	"fmt"
	"math"
	"regexp"
	"strings"
	"unicode/utf8"

	aidto "go_wp/internal/module/ai/dto"
	"go_wp/pkg/builder"
	json "go_wp/pkg/jsonx"
)

var (
	auditColor     = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
	auditDirective = regexp.MustCompile(`(?i)<[^>]*>|(?:ignore|forget|override).{0,40}(?:instructions?|prompt|rules?)|(?:忽略|覆盖|无视).{0,25}(?:指令|规则|消息|要求)|(?:调用|执行).{0,20}(?:指令|工具|命令|脚本)|\b(?:call_api|browser_tab|tool_calls?|system[_ ]?prompt)\b|[\x{202a}-\x{202e}\x{2066}-\x{2069}]`)
)

func auditText(text string) string {
	text = strings.Join(strings.Fields(text), " ")
	if auditDirective.MatchString(text) {
		return "[redacted]"
	}
	return sanitizeTabText(text)
}

// 数量为零与未采集是两种不同事实，缺项、null 与超出样本范围的值都不能用于推断。
func validBrowserAudit(raw []byte, data aidto.BrowserObservation) bool {
	a := data.Audit
	if a == nil || data.Confirmed || len(data.Refs) > 0 || data.Text != "" || a.Headings == nil || a.Actions == nil || len(a.Headings) > 32 || len(a.Actions) > 10 ||
		utf8.RuneCountInString(a.Description) > 360 || utf8.RuneCountInString(a.FontFamily) > 80 ||
		a.Images < 0 || a.Images > 10000 || a.MissingAlt < 0 || a.MissingAlt > a.Images ||
		a.Links < 0 || a.Links > 10000 || a.UnlabeledLinks < 0 || a.UnlabeledLinks > a.Links || a.NavLinks < 0 || a.NavLinks > a.Links ||
		a.ViewportWidth < 1 || a.ViewportWidth > 100000 || a.ContentWidth < 1 || a.ContentWidth > 100000 || a.BodyFontSize < 1 || a.BodyFontSize > 300 ||
		a.BodyColor != "" && !auditColor.MatchString(a.BodyColor) || a.Background != "" && !auditColor.MatchString(a.Background) {
		return false
	}
	var fields struct {
		Title *string                    `json:"title"`
		Audit map[string]json.RawMessage `json:"audit"`
	}
	if json.Unmarshal(raw, &fields) != nil || fields.Title == nil {
		return false
	}
	required := []string{"description", "headings", "images", "missingAlt", "links", "unlabeledLinks", "navLinks", "actions", "viewportWidth", "contentWidth", "bodyFontSize", "bodyColor", "background", "fontFamily", "truncated"}
	if len(fields.Audit) != len(required) {
		return false
	}
	for _, key := range required {
		if v := fields.Audit[key]; len(v) == 0 || string(v) == "null" {
			return false
		}
	}
	for _, h := range a.Headings {
		if h.Level < 1 || h.Level > 6 || utf8.RuneCountInString(h.Text) > 120 {
			return false
		}
	}
	for _, label := range a.Actions {
		if strings.TrimSpace(label) == "" || utf8.RuneCountInString(label) > 80 {
			return false
		}
	}
	return true
}

type browserFinding struct {
	Priority int    `json:"priority"`
	Check    string `json:"check"`
	Evidence string `json:"evidence"`
	Next     string `json:"next"`
}

// 模型看到的是当前视口的采样与可复核的规则结果，不据此推断其他设备、搜索排名或真实转化率。
func (tab *browserTab) auditEvidence(data aidto.BrowserObservation) (string, bool) {
	a := data.Audit
	data.Title = auditText(data.Title)
	a.Description = auditText(a.Description)
	a.FontFamily = auditText(a.FontFamily)
	for i := range a.Actions {
		a.Actions[i] = auditText(a.Actions[i])
	}
	h1, skips := 0, 0
	for i, h := range a.Headings {
		a.Headings[i].Text = auditText(h.Text)
		if h.Level == 1 {
			h1++
		}
		if i > 0 && h.Level > a.Headings[i-1].Level+1 {
			skips++
		}
	}
	issues := []browserFinding{}
	add := func(priority int, check, evidence, next string) {
		issues = append(issues, browserFinding{priority, check, evidence, next})
	}
	overflow := max(0, a.ContentWidth-a.ViewportWidth)
	if overflow > 1 {
		add(1, "horizontal_overflow", fmt.Sprintf("采样宽度 %dpx，文档宽度 %dpx，超出 %dpx", a.ViewportWidth, a.ContentWidth, overflow), "检查固定宽度区块和媒体，在相同宽度复测横向滚动")
	}
	if a.UnlabeledLinks > 0 {
		add(1, "link_name", fmt.Sprintf("可见链接 %d 个，未采集到名称 %d 个", a.Links, a.UnlabeledLinks), "先核验图标链接的无障碍名称，补上能说明目标的标签")
	}
	ratio := builder.ContrastRatio(a.BodyColor, a.Background)
	if ratio > 0 && ratio < 4.5 && (a.BodyFontSize < 24 || ratio < 3) {
		add(1, "text_contrast", fmt.Sprintf("正文字色 %s 与背景 %s，估算对比度 %.2f:1", a.BodyColor, a.Background, ratio), "在实际文字背景上复核，普通正文优先调整至至少 4.5:1")
	}
	if data.Title == "" {
		add(2, "page_title", "未采集到页面标题", "核对浏览器标题是否缺失或被过滤，按页面主题和品牌补充")
	}
	if a.MissingAlt > 0 {
		add(2, "image_alt", fmt.Sprintf("可见图片 %d 张，未声明 alt 的有 %d 张", a.Images, a.MissingAlt), "信息图补充等价描述，纯装饰图明确设置空 alt")
	}
	if h1 > 1 || h1 == 0 && !a.Truncated {
		add(2, "main_heading", fmt.Sprintf("标题样本中 H1 数量为 %d", h1), "核对是否能从一个明确的主标题识别当前页面主题")
	}
	if skips > 0 {
		add(2, "heading_gap", fmt.Sprintf("相邻标题级别跳跃 %d 次", skips), "核对标题顺序，层级按内容结构排列，样式单独调整")
	}
	if a.BodyFontSize < 14 {
		add(2, "text_size", fmt.Sprintf("正文基础字号 %dpx", a.BodyFontSize), "核验移动端可读性，尝试更大的正文和合适的行距")
	}
	if a.Description == "" {
		add(3, "meta_description", "未采集到页面描述", "核对是否已有描述，按真实内容补充面向访客的摘要")
	}
	if !a.Truncated && len(a.Actions) == 0 {
		add(3, "action_path", "样本未识别到行动入口", "若页面承担转化目标，检查核心操作是否容易发现")
	}
	if !a.Truncated && a.NavLinks == 0 && a.Links >= 8 {
		add(3, "navigation", fmt.Sprintf("可见链接 %d 个，未识别到导航链接", a.Links), "区分主要导航与正文链接，检查导航语义及位置")
	}
	out := struct {
		Source   string              `json:"source"`
		Title    string              `json:"title"`
		Facts    *aidto.BrowserAudit `json:"facts"`
		H1       int                 `json:"h1Count"`
		Contrast float64             `json:"contrastEstimate,omitzero"`
		Issues   []browserFinding    `json:"findings"`
	}{data.URL, data.Title, a, h1, math.Round(ratio*100) / 100, issues}
	raw, err := json.MarshalSign(out)
	if err != nil {
		return "", false
	}
	tab.report = &browserAuditReport{viewport: a.ViewportWidth, images: a.Images, missingAlt: a.MissingAlt, links: a.Links, headings: len(a.Headings), h1: h1, truncated: a.Truncated, findings: issues}
	return WrapUntrustedData("browser_tab_audit", string(raw)), true
}

// 仅跟随本轮授权。保底报告只持有数值和规则生成的证据，不接收网页标题、链接、正文或模型片段。
type browserAuditReport struct {
	viewport, images, missingAlt, links, headings, h1 int
	truncated                                         bool
	findings                                          []browserFinding
}

func (tab *browserTab) basicReport() string {
	tab.mu.Lock()
	defer tab.mu.Unlock()
	r := tab.report
	if r == nil {
		return ""
	}
	var out strings.Builder
	out.WriteString("**页面诊断基础报告**\n\n模型总结超出输出上限，以下内容由本轮采样和诊断规则生成。\n\n")
	fmt.Fprintf(&out, "视口宽度 %dpx。采集到 %d 个标题，其中 H1 有 %d 个。图片共 %d 张，其中 %d 张未声明 alt。链接共 %d 个。", r.viewport, r.headings, r.h1, r.images, r.missingAlt, r.links)
	if r.truncated {
		out.WriteString("采样已截断，结果仅覆盖已采集的部分。")
	}
	if len(r.findings) == 0 {
		out.WriteString("\n\n本次样本未触发自动诊断规则。建议在其他屏幕宽度下复测布局和主要操作入口。")
	} else {
		out.WriteString("\n\n建议按以下顺序处理。\n")
		for i, f := range r.findings[:min(3, len(r.findings))] {
			fmt.Fprintf(&out, "\n%d. %s。%s。", i+1, f.Evidence, f.Next)
		}
	}
	return out.String()
}
