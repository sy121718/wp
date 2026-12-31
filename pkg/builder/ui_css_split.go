package builder

import (
	"crypto/sha256"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"

	"github.com/tdewolff/minify/v2"
	cssmin "github.com/tdewolff/minify/v2/css"
)

const (
	sectionTriggerClasses = iota + 1
	sectionTriggerPublic
)

type uiCSSOwner int

const (
	_ uiCSSOwner = iota
	ownerBackend
)

type uiCSSSection struct {
	id string

	trigger int

	owner uiCSSOwner

	files []string
	form  bool
}

func uiCSSSections() []uiCSSSection {
	return []uiCSSSection{
		{id: "head", trigger: sectionTriggerPublic},
		{id: "select", trigger: sectionTriggerClasses, files: []string{"select.js"}},
		{id: "confirm", trigger: sectionTriggerClasses, files: []string{"confirm.js"}},
		{id: "modal", trigger: sectionTriggerClasses, files: []string{"modal.js"}},
		{id: "toast", trigger: sectionTriggerClasses},
		{id: "drawer", trigger: sectionTriggerClasses, files: []string{"drawer.js"}},
		{id: "colorfield", trigger: sectionTriggerClasses, files: []string{"colorfield.js"}},
		{id: "busy", trigger: sectionTriggerClasses},

		{id: "base-doc", trigger: sectionTriggerPublic},
		{id: "tokens", trigger: sectionTriggerPublic},
		{id: "buttons", trigger: sectionTriggerClasses, files: []string{"spring.js", "split_button.js"}},
		{id: "cards", trigger: sectionTriggerClasses},
		{id: "tables", trigger: sectionTriggerClasses},

		{id: "forms", trigger: sectionTriggerClasses, form: true, files: []string{"select.js"}},
		{id: "input-controls", trigger: sectionTriggerClasses, form: true, files: []string{"scrub.js", "vernier.js", "segmented.js", "reset_dot.js"}},
		{id: "input-editing", trigger: sectionTriggerClasses, form: true, files: []string{"swipe_check.js", "guarded_switch.js", "count_ring.js", "inline_edit.js", "split_button.js"}},
		{id: "input-tools", trigger: sectionTriggerClasses, form: true, files: []string{"push_range.js", "aspect_lock.js", "priority_toolbar.js", "token_search.js", "privacy_mask.js"}},
		{id: "interaction-motion", trigger: sectionTriggerClasses, files: []string{"themetoggle.js"}},
		{id: "micro-charts", trigger: sectionTriggerClasses, form: true, files: []string{"micro_charts.js"}},
		{id: "native-controls", trigger: sectionTriggerClasses, form: true},

		{id: "badges", trigger: sectionTriggerClasses},
		{id: "pagination", trigger: sectionTriggerClasses},
		{id: "utilities", trigger: sectionTriggerPublic},
		{id: "themetoggle", trigger: sectionTriggerClasses, files: []string{"themetoggle.js"}},

		{id: "langswitch", trigger: sectionTriggerClasses, owner: ownerBackend},

		{id: "tabs", trigger: sectionTriggerClasses},

		// 增强下拉运行时才创建 [popover].wbs-menu，普通原生下拉不需要浮层。
		{id: "request-progress", trigger: sectionTriggerClasses, files: []string{"select.js"}},
	}
}

func uiCSSSectionResourcesWithoutStyle() map[string]string {
	return map[string]string{
		"site-pointer.js":      "指针交互行为叠加在现有节点上，无独立控件样式",
		"site-data.js":         "公开数据读取的行为基座，无样式，外观由宿主页面提供",
		"site-preview.js":      "统一受控模拟预览状态，只有行为，无独立样式",
		"site-actions.js":      "解析后组件动作的行为分发，无样式，外观归宿主组件",
		"site-order-tools.js":  "顾客订单工具仅提供交互行为，沿用订单详情组件的布局",
		"site-orders.js":       "订单售后JSON视图行为，外观由订单组件静态CSS提供",
		"requires_js.js":       "放行依赖脚本的提交按钮，只有行为，无样式",
		"showif.js":            "表单字段条件显示的行为脚本，无样式，外观由表单组件 CSS 提供",
		"read.js":              "按需HTML读取与迟到响应保护的行为基座，无样式，片段外观由真实业务模板提供",
		"request.js":           "原生写请求基座，只有行为，无独立样式",
		"site-business.js":     "账号私密卡片交互行为，样式由启用卡片的账号组件提供",
		"site-recent.js":       "访客授权的最近浏览记录行为，外观由购物车图标组件提供",
		"site-saved.js":        "清单交互行为，样式由启用清单的组件提供",
		"site-gift-payment.js": "结算礼品卡选择行为，沿用支付方式控件样式",
		"site-commerce.js":     "消费购物车事实的行为脚本，外观由静态壳与组件样式提供",
		"site-user.js":         "消费访客会话和账号表单 HTML 回执的行为脚本，外观由静态账号表单提供",
		"site-loop.js":         "集合分页行为只更新当前锚点，样式由构建期组件提供",
		"site-catalog.js":      "列表与搜索JSON视图行为，外观由组件静态CSS提供",
		"site-product.js":      "商品事实展示的行为脚本，无样式，外观归宿主组件",
		"site-variant.js":      "商品规格联动：按 data-sky-variant-* 原地替换已渲染内容，无样式，外观归宿主组件",
		"native-form.js":       "原生表单提交行为由事件委托处理，无样式",
		"_util.js":             "基座助手：只提供 WBUI 注册表与工具函数，无样式",
		"index.js":             "基座入口：DOM 扫描与局部更新后重扫，无样式",
		"iconfield.js":         "图标选择字段的外观属于宿主页面的表单布局（后台外壳的 theme.css），没有独立基座段；产物里没有它的消费方",
	}
}

type uiCSSChunk struct {
	uiCSSSection
	text string
}

// 只有与构建时原文完全一致的基座才可复用字节偏移。自定义样式始终整份保留。
func splitUICSS(src string) ([]uiCSSChunk, bool, error) {
	if fmt.Sprintf("%x", sha256.Sum256([]byte(src))) != uiCSSDigest {
		return nil, false, nil
	}
	sections := uiCSSSections()
	if len(uiCSSIndex) != len(sections) {
		return nil, false, fmt.Errorf("公共样式索引有 %d 段，选择表有 %d 段", len(uiCSSIndex), len(sections))
	}
	chunks := make([]uiCSSChunk, len(sections))
	start := 0
	for i, entry := range uiCSSIndex {
		if entry.id != sections[i].id || entry.end <= start || entry.end > len(src) {
			return nil, false, fmt.Errorf("公共样式段 %s 索引不匹配，期望 %s，范围 [%d,%d)", entry.id, sections[i].id, start, entry.end)
		}
		chunks[i] = uiCSSChunk{sections[i], src[start:entry.end]}
		start = entry.end
	}
	if start != len(src) {
		return nil, false, fmt.Errorf("公共样式索引只覆盖 %d/%d 字节", start, len(src))
	}
	return chunks, true, nil
}

func sectionClasses(text string) htmlFeatures {
	out := htmlFeatures{}
	for _, m := range reSectionClass.FindAllStringSubmatch(maskCSSNonCode(text), -1) {
		out[strings.ToLower(m[1])] = struct{}{}
	}
	return out
}

var reSectionClass = regexp.MustCompile("[.]([a-zA-Z][a-zA-Z0-9_-]*)")

type uiStyleSection struct {
	uiCSSSection
	text    string
	classes htmlFeatures
	compact func() (string, error)
}

// 只保留最近一份分段 ui.css 的索引。命中按完整源码判断，页面的特征与命中结果不进缓存。
var uiStyleCache struct {
	sync.Mutex
	source   string
	sections []uiStyleSection
}

func indexedUIStyles(source string) ([]uiStyleSection, error) {
	uiStyleCache.Lock()
	defer uiStyleCache.Unlock()
	if uiStyleCache.source == source {
		return uiStyleCache.sections, nil
	}
	chunks, ok, err := splitUICSS(source)
	if err != nil || !ok {
		return nil, err
	}
	sections := make([]uiStyleSection, 0, len(chunks))
	for _, chunk := range chunks {
		sec := chunk.uiCSSSection
		if sec.owner == ownerBackend {
			continue
		}
		text := chunk.text
		part := uiStyleSection{uiCSSSection: sec, text: text}
		if sec.trigger == sectionTriggerClasses {
			part.classes = sectionClasses(chunk.text)
		}
		// 仅在首次发布命中该段时压缩。预览仍能读取完整注释和原始声明。
		part.compact = sync.OnceValues(func() (string, error) {
			var out strings.Builder
			if err := cssmin.Minify(minify.New(), &out, strings.NewReader(text), nil); err != nil {
				return "", fmt.Errorf("压缩 ui.css 段 %s 失败: %w", sec.id, err)
			}
			return out.String(), nil
		})
		sections = append(sections, part)
	}
	uiStyleCache.source, uiStyleCache.sections = source, sections
	return sections, nil
}

func selectUIStyles(css string, scan htmlScan, compact bool) (string, error) {
	if strings.TrimSpace(css) == "" {
		return "", nil
	}
	sections, err := indexedUIStyles(css)
	if err != nil {
		return "", err
	}
	if sections == nil {
		return css, nil
	}
	usedFiles := map[string]bool{}
	for _, block := range uiBlocks {
		if block.hit(scan) {
			usedFiles[block.file] = true
		}
	}
	// 增强段夹在原生输入框和布局、勾选、折叠规则之间。先收齐依赖，再按源码顺序各输出一次。
	matched := make(map[string]bool)
	for _, sec := range sections {
		if sec.trigger == sectionTriggerPublic || !sec.hits(scan, usedFiles) {
			continue
		}
		matched[sec.id] = true
		if sec.form {
			matched["forms"] = true
			matched["native-controls"] = true
		}
	}
	// 工具控件的减弱动效声明与快捷键、主题切换和密码按钮动效共用最后一个媒体查询。
	_, shortcut := scan.attrs["data-shortcut"]
	_, password := scan.attrs["data-password-show"]
	if matched["input-tools"] || shortcut || password {
		matched["interaction-motion"] = true
	}
	if len(matched) == 0 {
		return "", nil
	}
	selected := make([]string, 0, len(sections))
	for _, sec := range sections {
		if sec.trigger != sectionTriggerPublic && !matched[sec.id] {
			continue
		}
		text := sec.text
		if compact {
			text, err = sec.compact()
			if err != nil {
				return "", err
			}
		}
		selected = append(selected, text)
	}
	return strings.Join(selected, ""), nil
}

func BackendExclusiveSectionClasses(css string) ([]string, error) {
	if strings.TrimSpace(css) == "" {
		return nil, nil
	}
	chunks, ok, err := splitUICSS(css)
	if err != nil || !ok {
		return nil, err
	}
	backend, other := map[string]bool{}, map[string]bool{}
	for _, c := range chunks {
		isBackend := c.owner == ownerBackend
		for cls := range sectionClasses(c.text) {
			if isBackend {
				backend[cls] = true
			} else {
				other[cls] = true
			}
		}
	}
	out := make([]string, 0, len(backend))
	for cls := range backend {
		if other[cls] {
			continue
		}
		out = append(out, cls)
	}
	sort.Strings(out)
	return out, nil
}

func (sec uiStyleSection) hits(scan htmlScan, usedFiles map[string]bool) bool {
	for _, f := range sec.files {
		if usedFiles[f] {
			return true
		}
	}
	for cls := range scan.classes {
		if _, ok := sec.classes[cls]; !ok {
			continue
		}
		// 分页、徽章和下拉等控件共用这些状态，单独出现不能证明存在某种控件。
		if cls == "is-active" || cls == "is-disabled" || sec.form && (strings.HasPrefix(cls, "is-") || cls == "has-hover") {
			continue
		}
		// 通用类单独出现时，不应触发容器或增强状态专属的组合选择器。
		switch sec.id {
		case "colorfield", "tabs", "input-controls": // .wbc > .form-input、.media-field-row .form-input、.form-input[data-scrub-active]
			if cls == "form-input" {
				continue
			}
		case "input-editing":
			if cls == "wbs-caret" {
				continue
			}
		case "request-progress": // .input-group > ...
			if cls == "form-input" || cls == "form-select" || cls == "btn" {
				continue
			}
		}
		return true
	}
	return false
}
