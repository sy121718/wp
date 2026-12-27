package form

import (
	"go_wp/pkg/builder/core"
	"go_wp/pkg/publish"
)

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
}

// View 提供模板使用的表单字段和构建上下文，不生成控件 HTML。
type View struct {
	// FormID 是实际渲染节点的身份，同名字段可按表单关联各自的标签。
	FormID string

	// FormContract 由严格发布构建提供，模板每输出一张表单才登记该实例。
	FormContract func() string

	// PagePath 是提交来源页的发布路径。
	PagePath string

	// ProjectID 提交归属工程：隐藏字段随表单提交，写入按工程 RLS 隔离。
	ProjectID string

	// SubmitLabel 是作者显式填写的提交文案；空或等于内置默认时由模板 t 取词。
	SubmitLabel string

	SubmitDefault bool

	LabelFloating bool

	LabelHidden bool

	Fields []FormField
}

const TextKeySubmit = "siteFormSubmit"

const TextKeyScriptHint = "formScriptHint"

const TextKeyStepDecrease = "numstepdecrease"

const TextKeyStepIncrease = "numstepincrease"

const TextKeyTagInput = "taginputlabel"

const textFallbackSubmit = "提交"

// BuildView 将表单声明与本次构建的节点、来源页和工程交给模板。
func BuildView(p *Props, nodeID, pagePath, projectID string) View {
	return View{
		FormID:        nodeID,
		PagePath:      pagePath,
		ProjectID:     projectID,
		SubmitLabel:   p.SubmitLabel,
		SubmitDefault: p.SubmitLabel == "" || p.SubmitLabel == textFallbackSubmit,
		LabelFloating: p.LabelStyle == "floating",
		LabelHidden:   p.LabelStyle == "hidden",
		Fields:        p.Fields,
	}
}

// DeclareFeatures 只登记实际渲染的控件能力，字段顺序和重复字段不影响结果。
func (v View) DeclareFeatures() (attrs, classes []string) {
	attrs = []string{"data-write", "data-write-session", "data-site-read", "data-site-view", "data-requires-js", "data-write-status", "data-write-target", "data-write-swap"}
	classes = []string{"btn", "btn-primary"}
	var hasSelect, hasShowIf, hasStepper, hasTags, hasRange bool
	var hasInput, hasTextarea, hasCheckbox, hasRadio bool
	for _, f := range v.Fields {
		switch f.Type {
		case FieldSelect:
			hasSelect = true
		case FieldCheckbox:
			hasCheckbox = true
		case FieldRadio:
			hasRadio = hasRadio || (f.RadioStyle != "pill" && len(f.Options) > 0)
		case FieldTextarea:
			hasTextarea = true
		case FieldNumber:
			hasInput = hasInput || !f.Stepper
		case FieldText, FieldEmail, FieldDate, FieldTel, FieldURL:
			hasInput = true
		}
		hasShowIf = hasShowIf || (f.Type != FieldHeading && f.ShowIfField != "")
		hasStepper = hasStepper || (f.Type == FieldNumber && f.Stepper)
		hasTags = hasTags || f.Type == FieldTags
		hasRange = hasRange || f.Type == FieldRange
	}
	if hasInput {
		classes = append(classes, "form-input")
	}
	if hasTextarea {
		classes = append(classes, "form-textarea")
	}
	if hasCheckbox {
		classes = append(classes, "checkbox")
	}
	if hasRadio {
		classes = append(classes, "radio")
	}
	if hasSelect {
		classes = append(classes, "form-select")
		attrs = append(attrs, "data-ui-select")
	}
	if hasShowIf {
		attrs = append(attrs, "data-show-if-field")
	}
	if hasStepper {
		classes = append(classes, "wb-stepper")
		attrs = append(attrs, "data-form-stepper")
	}
	if hasTags {
		attrs = append(attrs, "data-form-tags")
	}
	if hasRange {
		attrs = append(attrs, "data-form-range")
	}
	return attrs, classes
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	return core.AtomViewOf(node, topLevel, ctx, Type, "form", CompileCSS, func(p *Props) View {
		v := BuildView(p, ctx.DOMID(node.ID), ctx.CurrentPath, ctx.ProjectID)
		if forms := ctx.Forms; forms != nil {
			v.PagePath = forms.Path()
			v.FormContract = func() string {
				fields := make([]publish.FormField, 0, len(v.Fields))
				for _, f := range v.Fields {
					if f.Type == FieldHeading {
						continue
					}
					d := publish.FormField{Name: f.Name, Required: f.Required, MaxLength: f.MaxLength, ShowIfField: f.ShowIfField, ShowIfValue: f.ShowIfValue}
					if f.Type == FieldSelect || f.Type == FieldRadio {
						d.Options = make([]string, 0, len(f.Options))
						for _, opt := range f.Options {
							d.Options = append(d.Options, opt.Value)
						}
					}
					fields = append(fields, d)
				}
				key, err := forms.Record(ctx.ProjectID, node.ID, node.Props, fields)
				if err != nil {
					panic(err) // 由节点模板的严格发布错误出口终止编译。
				}
				return key
			}
		}
		return v
	})
}
