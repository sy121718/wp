package builder

import (
	"strings"

	"golang.org/x/net/html"

	"go_wp/pkg/builder/core"
)

// nodeClassPrefix 与 core.NodeClass 的前缀一致；两边改动必须同步。
const nodeClassPrefix = "sky-c-"

// workflowLazyNoScript 是关闭 JS 时的兜底：load 目标在 HTML 里带着 hidden 与
// data-wb-wf-lazy，靠样式表隐藏；没有脚本就永远等不到「去掉 lazy」的那一步，
// 所以这里把隐藏整体撤回，宁可多显示内容也不要吐一个空版位。
const workflowLazyNoScript = `<noscript><style>[data-wb-wf-lazy]{display:revert!important;visibility:visible!important}</style></noscript>`

// applyWorkflowMarkup 把节点工作流转成产物里可运行的三样东西：
//
//  1. 每个有规则的节点在自己 HTML 之后跟一段 <script type="application/json" data-wb-wf="ID">；
//  2. 被 show/hide/toggle/load 引用的目标节点带上 data-wb-wf-target="ID"；
//  3. load 的目标初始隐藏（hidden + data-wb-wf-lazy），并在页尾给出 noscript 兜底。
//
// 为什么在 HTML 串上做定点拼接而不是在模板里输出：属性要落在「目标节点自己的根元素」
// 上，而那根元素由各自组件的模板写出（48 个组件、各写各的），模板层没有统一插入点。
// 拼接只改起始标签的属性区与节点元素的收尾处，其余字节原样透传 —— 这既是确定性构建
// 的要求（同一输入同一字节），也避免用 html.Render 重排整棵树带来的转义漂移。
func applyWorkflowMarkup(roots []*core.Node, markup string, preview bool) (string, error) {
	return applyWorkflowMarkupWithOptions(roots, markup, preview, preview)
}

func applyWorkflowMarkupWithOptions(roots []*core.Node, markup string, allowMissingTargets, disableRuntime bool) (string, error) {
	type nodeWorkflow struct {
		id string
		wf *core.Workflow
	}

	var ordered []nodeWorkflow
	nodesByID := make(map[string]*core.Node)
	seen := map[string]bool{}
	var walk func(nodes []*core.Node) error
	walk = func(nodes []*core.Node) error {
		for _, n := range nodes {
			if n == nil {
				continue
			}
			nodesByID[n.ID] = n
			wf, err := core.NodeWorkflow(n)
			if err != nil {
				return err
			}
			if !wf.Active().IsEmpty() && !seen[n.ID] {
				seen[n.ID] = true
				ordered = append(ordered, nodeWorkflow{id: n.ID, wf: wf})
			}
			if err := walk(n.Children); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(roots); err != nil {
		return "", err
	}
	if len(ordered) == 0 {
		return markup, nil
	}
	// 预览/画布阶段允许目标暂时缺失（作者正在改名或刚删掉节点），发布必须解析得到。
	if !allowMissingTargets {
		if err := core.ValidateWorkflowTargets(roots); err != nil {
			return "", err
		}
	}

	targets := map[string]bool{}
	lazy := map[string]bool{}
	scripts := make(map[string]string, len(ordered))
	for _, nw := range ordered {
		// 所属节点也是默认触发元素。让脚本紧邻节点，避免只引用别处的规则被挪到页尾。
		targets[nw.id] = true
		t, l := core.WorkflowRefs(nw.wf)
		for id := range t {
			targets[id] = true
		}
		for id := range l {
			lazy[id] = true
		}
		script, err := core.WorkflowScriptHTML(nw.id, nw.wf, disableRuntime)
		if err != nil {
			return "", err
		}
		scripts[nw.id] = script
	}

	attrByClass := make(map[string]string, len(targets))
	for id := range targets {
		attrs := " data-wb-wf-target=\"" + id + "\""
		if kind := core.WorkflowTextCarrier(nodesByID[id]); kind != "" {
			attrs += ` data-wb-wf-text="` + kind + `"`
		}
		if lazy[id] && !disableRuntime {
			attrs += " hidden data-wb-wf-lazy=\"1\""
		}
		attrByClass[nodeClassPrefix+id] = attrs
	}

	spliced, emitted := spliceWorkflowMarkup(markup, attrByClass, scripts)
	var out strings.Builder
	out.Grow(len(spliced) + 512)
	out.WriteString(spliced)

	// 漏掉的脚本（元素没闭合、或根元素被组件渲染成非元素形状）按文档顺序补在末尾：
	// 规则一定进产物，绝不给「有时生效有时不生效」的产物。
	for _, nw := range ordered {
		if emitted[nw.id] {
			continue
		}
		out.WriteString(scripts[nw.id])
	}
	if !disableRuntime && len(lazy) > 0 {
		out.WriteString(workflowLazyNoScript)
	}
	return out.String(), nil
}

// spliceWorkflowMarkup 单次扫描完成属性注入与脚本插入，未命中的 token 原样透传。
func spliceWorkflowMarkup(markup string, attrByClass map[string]string, scripts map[string]string) (string, map[string]bool) {
	var out strings.Builder
	out.Grow(len(markup) + 512)
	emitted := map[string]bool{}

	z := html.NewTokenizer(strings.NewReader(markup))
	// 元素栈只记「这个起始标签属于哪个节点」；普通元素记空串，用于配对结束标签。
	var stack []string
	for {
		tt := z.Next()
		if tt == html.ErrorToken {
			break
		}
		raw := string(z.Raw())
		switch tt {
		case html.StartTagToken, html.SelfClosingTagToken:
			tag, hasAttr := z.TagName()
			name := strings.ToLower(string(tag))
			var class string
			for hasAttr {
				key, val, more := z.TagAttr()
				if strings.EqualFold(string(key), "class") {
					class = string(val)
				}
				hasAttr = more
			}
			nodeID := ""
			attrs := ""
			for _, token := range strings.Fields(class) {
				if !strings.HasPrefix(token, nodeClassPrefix) {
					continue
				}
				if extra, ok := attrByClass[token]; ok {
					nodeID = strings.TrimPrefix(token, nodeClassPrefix)
					attrs += extra
				}
			}
			if attrs == "" {
				out.WriteString(raw)
			} else {
				out.WriteString(injectStartTagAttrs(raw, attrs))
			}
			switch {
			case tt == html.SelfClosingTagToken || isVoidElement(name):
				if nodeID != "" && scripts[nodeID] != "" && !emitted[nodeID] {
					out.WriteString(scripts[nodeID])
					emitted[nodeID] = true
				}
			default:
				stack = append(stack, nodeID)
			}
		case html.EndTagToken:
			out.WriteString(raw)
			if len(stack) == 0 {
				continue
			}
			nodeID := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if nodeID != "" && scripts[nodeID] != "" && !emitted[nodeID] {
				out.WriteString(scripts[nodeID])
				emitted[nodeID] = true
			}
		default:
			out.WriteString(raw)
		}
	}
	return out.String(), emitted
}

// injectStartTagAttrs 把属性插在起始标签的结束符之前，保留原有属性顺序与引号风格。
func injectStartTagAttrs(raw, attrs string) string {
	end := strings.LastIndex(raw, ">")
	if end < 0 {
		return raw
	}
	if end > 0 && raw[end-1] == '/' {
		return raw[:end-1] + attrs + raw[end-1:]
	}
	return raw[:end] + attrs + raw[end:]
}

// isVoidElement 是 HTML 的空元素（没有结束标签、也不会进入元素栈）。
func isVoidElement(name string) bool {
	switch name {
	case "area", "base", "br", "col", "embed", "hr", "img", "input",
		"link", "meta", "param", "source", "track", "wbr":
		return true
	}
	return false
}
