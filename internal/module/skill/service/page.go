package skillservice

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"

	skilldto "go_wp/internal/module/skill/dto"
	"go_wp/pkg/seo/compliance"
	"golang.org/x/net/html"
)

// 组件来自现有画布。只给页面结构和素材缺口，不产生虚构链接或执行创建操作。
var sectionChoices = []struct {
	match                  *regexp.Regexp
	title, component, task string
}{
	{regexp.MustCompile(`(?i)咖啡(?:$|[^机])|选豆|手冲|冲煮|奶咖|\b(coffee|espresso)\b`), "按喝法选豆", "tabs", "先选黑咖啡或奶咖，再按冲煮器具选豆。切换后核对豆袋图、风味说明和商品去向是否一致"},
	{regexp.MustCompile(`(?i)音频|耳机|音响|音箱|声卡|功放|\b(audio|headphones?|speakers?)\b`), "音频设备搭配", "table", "从声源和使用环境出发，按监听、外放或录音核对输入输出接口与配件。静音声场动画标明示意，不能充当试听"},
	{regexp.MustCompile(`(?i)家具|家居|沙发|扶手椅|软装|\b(furniture|sofas?)\b`), "家具摆位与材质", "gallery", "从坐下、取物等日常动作展示完整空间，再放大材质并说明净空量法。窄屏核对热点仍指向对应商品，保留文字入口"},
	{regexp.MustCompile(`(?i)工况|工业设备|工业选型|机械设备|\bindustrial\b`), "按工况选型", "table", "先列工作环境与限制，再用统一单位比较材料、型号和性能。缺失参数标待核实，询价前列明所需资料"},
	{regexp.MustCompile(`(?i)目的地|旅游|旅行路线|\b(travel|tourism)\b`), "目的地与行程", "timeline", "从一段真实旅途开始，把换乘、步行距离与开放限制放在对应站点。关闭图片后也能读懂起终点与预约条件"},
	{regexp.MustCompile(`(?i)菜单|餐厅|分类|多组|品类|菜品|系列|\b(menu|category|categories)\b`), "分类浏览", "tabs", "按使用场景或真实分类分组，切换时保持分组标题可见"},
	{regexp.MustCompile(`(?i)作品|相册|图片|画廊|摄影|案例|\b(photos?|gallery|portfolio)\b`), "主视觉与实例", "gallery", "展示经授权的原图与真实图注；无素材时用说明文字，不引入占位外链"},
	{regexp.MustCompile(`(?i)规格|参数|型号|产品|商品|对比|比较|选型|尺寸|容量|[0-9]\s*(cm|mm|kg|ml|瓦|升)|\b(specs?|products?|compare|vs)\b`), "规格与选择依据", "table", "以核实的规格和一致的单位逐行对照，未提供的数据留空"},
	{regexp.MustCompile(`(?i)活动|议程|报名|课程|流程|日程|步骤|使用方法|行程|\b(steps?|event|schedule|itinerary|course)\b`), "步骤与顺序", "timeline", "按实际先后顺序列出准备条件与结果，时间不明时不编造日期"},
	{regexp.MustCompile(`(?i)常见问题|问题|问答|售后|政策|服务|\b(faq|questions?|support)\b`), "常见问题", "faq", "使用可展开的原生问答，每一项用真实资料简短作答"},
	{regexp.MustCompile(`(?i)咨询|预约|报名|联系|询价|\b(contact|booking|appointment|quote)\b`), "联系与登记", "form", "只收集办理所需字段，提交前注明用途并核实接收方和成功提示"},
}

func designPage(in skilldto.AnalysisInput) skilldto.SkillReport {
	title := clip(in.Query, 100)
	reader := strings.TrimSpace(in.Audience)
	if reader == "" {
		reader = "首次访问者"
	}
	brief := strings.Join([]string{in.Query, in.Audience, in.Text, strings.Join(in.Keywords, " ")}, " ")
	var refs []string
	for _, s := range in.Sources {
		brief += " " + s.Excerpt
		if len(refs) < 3 {
			refs = append(refs, sourceRef(s)+" · "+clip(s.Excerpt, 100))
		}
	}
	r := skilldto.SkillReport{}
	add := func(component, section, task string, refs []string) {
		r.Outline = append(r.Outline, section)
		r.Findings = append(r.Findings, skilldto.SkillFinding{Kind: component, Title: section, Detail: task, Action: "原生组件 " + component, Evidence: refs})
	}
	add("heading", "首屏与读者任务", fmt.Sprintf("围绕“%s”，用唯一 H1 说明%s能完成什么。用简短正文说明适用范围，先给结果再解释。", title, reader), nil)
	chosen := make(map[string]bool)
	for _, s := range sectionChoices {
		if !chosen[s.component] && s.match.MatchString(brief) {
			chosen[s.component] = true
			add(s.component, s.title, s.task, refs)
		}
	}
	if len(r.Outline) == 1 {
		add("card", "可选方向与适用场景", "围绕读者任务列出有资料支持的选项，每张卡只说明一个场景与判断条件。", refs)
	}
	if len(refs) == 0 && strings.TrimSpace(in.Text) == "" {
		r.Limitations = append(r.Limitations, "缺少正文或来源，发布前补齐真实内容、可用素材及授权。")
	}
	if len(in.Pages) > 0 {
		var links []string
		for _, p := range in.Pages[:min(3, len(in.Pages))] {
			links = append(links, p.Title+" · "+p.URL)
		}
		add("button", "下一步", "仅从现有入口选择与目标相符的一项，核实目标页可用后再绑定。", links)
	} else {
		r.Limitations = append(r.Limitations, "未提供目标页面，不生成未知链接。上线前确认主按钮或表单的实际去向。")
	}
	// 评审步骤不计入页面内容区，也不声称已执行浏览器验证。
	r.Findings = append(r.Findings,
		skilldto.SkillFinding{Kind: "distinction", Title: "行业差异化评审", Detail: "遮住品牌名和配色，对照同行的首屏构图、内容顺序与关键动作。", Action: "若替换图文就能套用另一行业，围绕读者的第一项选择重排页面。"},
		skilldto.SkillFinding{Kind: "motion", Title: "滚动动效评审", Detail: "只在有助理解的段落设计进入、中段、离开三个状态，优先用位移与透明度，避免前后景文字重叠。", Action: "正向滚动、回滚和快速跳过，减弱动态效果或不支持时间线时检查全文按序可见。"},
		skilldto.SkillFinding{Kind: "interaction", Title: "操作评审", Detail: "用键盘和触屏走完主要任务，核对结果内容与所选状态一致，返回时保留选择。", Action: "检查 Tab 焦点可见、弹窗 Esc 关闭后焦点回到触发项，手机底栏和软键盘不遮挡操作。"},
	)
	r.Summary = fmt.Sprintf("为%s规划 %d 个内容区，优先呈现能完成主要任务的信息。", reader, len(r.Outline))
	r.Limitations = append(r.Limitations, "每个组件只承载一个信息层次。窄屏改为单列，表格允许横向滚动，切换和展开控件可用键盘操作。不要虚构价格、评价、服务承诺或地址。")
	return r
}

type htmlFacts struct {
	seen                                 bool
	h1, titles, descriptions, missingAlt int
	jumps                                []int
}

func inspectMarkup(raw string) htmlFacts {
	z := html.NewTokenizer(strings.NewReader(raw))
	var f htmlFacts
	line, prev := 1, 0
	for {
		typ := z.Next()
		if typ == html.ErrorToken {
			break
		}
		start := line
		line += strings.Count(string(z.Raw()), "\n")
		if typ != html.StartTagToken && typ != html.SelfClosingTagToken {
			continue
		}
		t := z.Token()
		switch t.Data {
		case "html", "head", "body", "title", "meta", "link", "article", "section", "main", "div", "p", "h1", "h2", "h3", "h4", "h5", "h6", "img", "table", "ul", "ol", "a":
			f.seen = true
		}
		switch t.Data {
		case "h1", "h2", "h3", "h4", "h5", "h6":
			level := int(t.Data[1] - '0')
			if level == 1 {
				f.h1++
			}
			if level > prev+1 {
				f.jumps = append(f.jumps, start)
			}
			prev = level
		case "title":
			f.titles++
		case "meta":
			desc, content := false, false
			for _, a := range t.Attr {
				if a.Key == "name" && strings.EqualFold(a.Val, "description") {
					desc = true
				}
				if a.Key == "content" && strings.TrimSpace(a.Val) != "" {
					content = true
				}
			}
			if desc && content {
				f.descriptions++
			}
		case "img":
			alt := false
			for _, a := range t.Attr {
				if a.Key == "alt" {
					alt = true
				}
			}
			if !alt {
				f.missingAlt++
			}
		}
	}
	return f
}

func checkPage(in skilldto.AnalysisInput) skilldto.SkillReport {
	raw := in.Text
	facts := inspectMarkup(raw)
	if !facts.seen && strings.TrimSpace(raw) == "" {
		raw = in.Query
		facts = inspectMarkup(raw)
	}
	var r skilldto.SkillReport
	add := func(kind, title, detail, action string, line int) {
		r.Findings = append(r.Findings, skilldto.SkillFinding{Kind: kind, Title: title, Detail: detail, Action: action, Line: line})
	}
	if !facts.seen {
		r.Summary = "未提供可检测的 HTML。以下仅是页面生成与上线前检查清单。"
		add("checklist", "搜索意图与首屏", "围绕“"+clip(in.Query, 120)+"”识别读者任务与核心实体。", "首屏直接回答问题，设置一个焦点词与唯一 H1，按顺序组织 H2 和 H3", 0)
		add("checklist", "标题与描述", "标题准确表达本页用途，描述给出可验证的信息。", "核对正文与链接，避免关键词堆砌、虚构评价或未经证实的承诺", 0)
		add("checklist", "收录与结构化数据", "页面主地址、索引指令和站点地图应一致。", "仅用真实站点信息设置 canonical，FAQ 与页面可见内容一致，不虚构排名和流量", 0)
		return r
	}
	a := compliance.Artifact{HTML: []byte(raw)}
	if len(in.Pages) == 1 {
		u, _ := url.Parse(in.Pages[0].URL)
		a.URL = u.EscapedPath()
		if a.URL == "" {
			a.URL = "/"
		}
		if u.IsAbs() {
			a.SiteBaseURL = u.Scheme + "://" + u.Host
		}
	}
	report := compliance.Inspect(a)
	for _, f := range report.Findings {
		if a.URL == "" && f.Rule == compliance.RuleCanonicalPathMismatch || a.SiteBaseURL == "" && f.Rule == compliance.RuleCanonicalExternal {
			continue
		}
		add(string(f.Level), f.Rule, f.Evidence, f.Expect, 0)
	}
	if facts.titles > 1 {
		add("error", "title.multiple", fmt.Sprintf("有 %d 个页面标题。", facts.titles), "只保留一个准确的页面标题", 0)
	}
	if facts.descriptions != 1 {
		add("warn", "description.count", fmt.Sprintf("有 %d 个非空页面描述。", facts.descriptions), "设置一个概括实际内容的页面描述", 0)
	}
	if facts.h1 != 1 {
		add("error", "heading.h1", fmt.Sprintf("有 %d 个 H1。", facts.h1), "保留一个与主任务相关的 H1", 0)
	}
	if len(facts.jumps) > 0 {
		add("warn", "heading.order", fmt.Sprintf("检测到 %d 处标题跨级。", len(facts.jumps)), "按内容层次依次使用标题，先检查首个跨级位置", facts.jumps[0])
	}
	if facts.missingAlt > 0 {
		add("warn", "image.alt", fmt.Sprintf("%d 张图片缺少 alt 属性。", facts.missingAlt), "为内容图片描述用途，为装饰图片明确设置空 alt", 0)
	}
	if report.Index.Explicit && !report.Index.Index {
		add("review", "robots.noindex", "当前声明禁止索引。", "核对这是否符合页面用途", 0)
	}
	r.Summary = fmt.Sprintf("仅检查所给 HTML，识别 %d 个主标题和 %d 个有效描述，列出 %d 项待处理信息。", facts.h1, facts.descriptions, len(r.Findings))
	r.Limitations = []string{"仅分析静态片段，未访问网站或验证真实收录、跨页链接、站点地图和排名。"}
	if a.SiteBaseURL == "" {
		r.Limitations = append(r.Limitations, "没有唯一的完整页面地址，无法核实主地址域名。")
	}
	return r
}
