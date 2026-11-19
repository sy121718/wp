package form

import (
	"fmt"

	"go_wp/pkg/builder/core"
	"go_wp/pkg/view/ui"
)

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
}

// FieldView 面向模板的字段视图；渲染入参是 ui.FormFieldView
//（jet 全局函数 formFieldHTML 消费），DOMID 按节点 ID 前缀拼成页内唯一值。
type FieldView struct {
	ui.FormFieldView

	// ShowIfField/ShowIfValue 非空时模板输出 data-show-if 声明，由控件层求值。
	ShowIfField string

	ShowIfValue string
}

type View struct {
	// Action 内建访客提交端点；组件不再接受任意 URL。
	Action string

	// PagePath 提交来源页路径：作为隐藏字段随表单提交，服务端按它反查
	// 发布实例里的表单声明做键白名单（site_form.go）。
	PagePath string

	// ProjectID 提交归属工程：隐藏字段随表单提交，写入按工程 RLS 隔离。
	ProjectID string

	// ScriptHint 无脚本提示（noscript）：ApplyI18n 按请求语言取词。
	ScriptHint string

	SubmitLabel string

	Fields []FieldView
}

const TextKeySubmit = "site.component.form.submit"

const TextKeyScriptHint = "site.component.form.scriptHint"

const textFallbackSubmit = "提交"

const textFallbackScriptHint = "请启用 JavaScript 后提交。"

// SubmitPath 内建提交端点：站点面（访客身份 + CSRF + 频率限制）统一收件。
const SubmitPath = "/api/site/form/submit"

func BuildView(p *Props, nodeID, pagePath, projectID string) View {
	submitLabel := p.SubmitLabel
	if submitLabel == "" {
		submitLabel = textFallbackSubmit
	}
	fields := make([]FieldView, 0, len(p.Fields))
	for _, f := range p.Fields {
		options := make([]ui.FormOptionView, 0, len(f.Options))
		for _, opt := range f.Options {
			options = append(options, ui.FormOptionView{Value: opt.Value, Label: opt.Label})
		}
		fields = append(fields, FieldView{
			FormFieldView: ui.FormFieldView{
				Type:        f.Type,
				Label:       f.Label,
				Name:        f.Name,
				DOMID:       fmt.Sprintf("sky-form-%s-%s", nodeID, f.Name),
				Required:    f.Required,
				Placeholder: f.Placeholder,
				Value:       f.Value,
				Options:     options,
				Min:         f.Min,
				Max:         f.Max,
				MinLength:   f.MinLength,
				MaxLength:   f.MaxLength,
				Pattern:     f.Pattern,
			},
			ShowIfField: f.ShowIfField,
			ShowIfValue: f.ShowIfValue,
		})
	}
	return View{
		Action:      SubmitPath,
		PagePath:    pagePath,
		ProjectID:   projectID,
		SubmitLabel: submitLabel,
		ScriptHint:  textFallbackScriptHint,
		Fields:      fields,
	}
}

func (v *View) ApplyI18n(text func(key, fallback string) string) {
	if v == nil {
		return
	}
	// ScriptHint 是界面固定文案，恒取词；SubmitLabel 尊重用户显式值，
	// 只有等于内置默认时才按请求语言取词（与改造前语义一致）。
	if text == nil {
		if v.SubmitLabel == "" {
			v.SubmitLabel = textFallbackSubmit
		}
		return
	}
	v.ScriptHint = text(TextKeyScriptHint, textFallbackScriptHint)
	if v.SubmitLabel != "" && v.SubmitLabel != textFallbackSubmit {
		return
	}
	v.SubmitLabel = text(TextKeySubmit, textFallbackSubmit)
}

func (v View) DeclareFeatures() (attrs, classes []string) {
	attrs = []string{"data-write", "data-write-session", "data-requires-js", "data-write-status", "hx-post", "hx-target", "hx-swap"}
	for _, f := range v.Fields {
		if f.Type == FieldSelect {
			attrs = append(attrs, "data-ui-select")
			break
		}
		if f.ShowIfField != "" {
			attrs = append(attrs, "data-show-if-field")
			break
		}
	}
	return attrs, nil
}
