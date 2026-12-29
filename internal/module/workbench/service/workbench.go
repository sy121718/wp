package service

import (
	"context"
	"errors"
	json "go_wp/pkg/jsonx"
	"net/url"
	"strings"
	"sync"

	blockcontract "go_wp/internal/module/block/contract"
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	contenttemplateenums "go_wp/internal/module/contenttemplate/enums"
	navigationcontract "go_wp/internal/module/navigation/contract"
	pagecontract "go_wp/internal/module/page/contract"
	presentationenums "go_wp/internal/module/presentation/enums"
	productcontract "go_wp/internal/module/product/contract"
	workbenchdto "go_wp/internal/module/workbench/dto"
	workbenchenums "go_wp/internal/module/workbench/enums"
	"go_wp/pkg/builder"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/builder/editor"
)

func (s *Service) PageByID(ctx context.Context, pageID string) (*pagecontract.PageResp, error) {
	if s == nil || s.pages == nil {
		// 装配期自检：正常启动路径到不了这里（routers 装配保证 pages 非 nil）。
		// service 不造界面词条 —— 这里给的是诊断事实，不是给用户看的句子；
		// handler 目前把它当「页面取不到」处理，状态码语义待收口（见台账）。
		return nil, errors.New("workbench: page service not assembled")
	}
	projectID, err := s.pages.ProjectOfPage(ctx, pageID)
	if err != nil {
		return nil, err
	}
	return s.pages.Detail(ctx, &pagecontract.DetailReq{ProjectID: projectID, ID: pageID})
}

func (s *Service) ThemeSettingsOf(ctx context.Context, page *pagecontract.PageResp) (json.RawMessage, error) {
	if page.SiteID != "" {
		if s.sites == nil || page.ProjectID == "" {
			return nil, errors.New("页面站点读取未就绪")
		}
		site, err := s.sites.GetSite(ctx, page.ProjectID, page.SiteID)
		if err != nil {
			return nil, err
		}
		if site == nil || site.ProjectID != page.ProjectID || site.ID != page.SiteID {
			return nil, errors.New("页面站点归属不一致")
		}
		return site.Appearance, nil
	}
	if page.ThemeID == "" {
		return nil, nil
	}
	theme, err := s.projects.GetTheme(ctx, page.ThemeID)
	if err != nil {
		return nil, err
	}
	if theme == nil || theme.ProjectID != page.ProjectID || theme.ID != page.ThemeID {
		return nil, errors.New("页面关联主题不存在或不属于当前工程")
	}
	return theme.Settings, nil
}

// BlockSummaries 返回画布可引用的块事实，不带文档和其他明细。
func (s *Service) BlockSummaries(ctx context.Context, projectID string) []workbenchdto.BlockSummary {
	blocks, err := s.blocks.List(ctx, &blockcontract.ListReq{ProjectID: projectID})
	if err != nil {
		return []workbenchdto.BlockSummary{}
	}
	out := make([]workbenchdto.BlockSummary, 0, len(blocks))
	for _, b := range blocks {
		out = append(out, workbenchdto.BlockSummary{
			ID: b.ID, ProjectID: b.ProjectID, Name: b.Name, Kind: b.Kind, Category: b.Category,
			ReuseMode: b.ReuseMode, PresetKey: b.PresetKey, PresetVersion: b.PresetVersion,
		})
	}
	return out
}

func (s *Service) TemplateByID(ctx context.Context, templateID, projectID string) (*contenttemplatecontract.TemplateResp, error) {
	if pid := strings.TrimSpace(projectID); pid != "" {
		return s.contentTemplates.GetScoped(ctx, pid, templateID)
	}
	return s.contentTemplates.Get(ctx, &contenttemplatecontract.GetReq{ID: templateID})
}

func TemplatePreviewQuery(templateID, entityType, entityID, projectID, lang string) string {
	q := url.Values{}
	q.Set("template", templateID)
	q.Set("entityType", entityType)
	if entityID != "" {
		q.Set("entityId", entityID)
	}
	q.Set("editor", "1")
	if projectID != "" {
		q.Set("projectId", projectID)
	}
	if strings.TrimSpace(lang) != "" {
		q.Set("lang", strings.TrimSpace(lang))
	}
	return q.Encode()
}

func (s *Service) BlockByID(ctx context.Context, blockID string) (*blockcontract.BlockResp, error) {
	return s.blocks.Detail(ctx, &blockcontract.DetailReq{ID: blockID})
}

// EditorEntryURL 返回工作台应加载的编辑器入口。
//
// 非 release 模式加载未打包的 ES 模块入口：浏览器里断点看到的是源文件与真实行号，
// 不必为调试重新打包；release 模式加载单文件产物。两处入口在复合资产里始终存在。
func EditorEntryURL(release bool) string {
	if release {
		return "/static/js/editor-app/bundle.min.js"
	}
	return "/static/js/editor-app/index.js"
}

// PageSEOTitle 提取页面草稿显式配置的 SEO 标题；空字符串由模板回退到路径/默认标题。
func PageSEOTitle(page *pagecontract.PageResp) string {
	if page == nil || strings.TrimSpace(page.ID) == "" {
		return ""
	}
	var doc struct {
		Settings struct {
			SEO struct {
				Title string `json:"title"`
			} `json:"seo"`
		} `json:"settings"`
	}
	_ = json.Unmarshal(page.DraftDocument, &doc)
	return doc.Settings.SEO.Title
}

type OutlineNode = editor.OutlineNode

type PreviewDocKind int

const (
	PreviewDocPage PreviewDocKind = iota

	PreviewDocBlock

	PreviewDocStructureTemplate
)

func PreviewDocKindName(kind PreviewDocKind) string {
	switch kind {
	case PreviewDocBlock:
		return "block"
	case PreviewDocStructureTemplate:
		return "structure_template"
	default:
		return "page"
	}
}

type PreviewOutcome int

const (
	PreviewOK PreviewOutcome = iota

	PreviewInvalidDocument

	PreviewCompileRejected

	PreviewInternal
)

func (s *Service) RenderPreview(ctx context.Context, document json.RawMessage, projectID, currentPath, lang string, withEditorBridge bool) ([]byte, PreviewOutcome, error) {
	html, err := s.pages.CompilePreview(ctx, document, projectID, currentPath, lang, withEditorBridge)
	if err != nil {
		switch {
		case errors.Is(err, pagecontract.ErrPreviewInvalidDocument):
			return nil, PreviewInvalidDocument, err
		case errors.Is(err, pagecontract.ErrPreviewCompileFailed):
			return nil, PreviewCompileRejected, err
		default:
			return nil, PreviewInternal, err
		}
	}
	return html, PreviewOK, nil
}

func ClassifyPreviewRejection(document json.RawMessage, kind PreviewDocKind, err error) (problem, key string) {

	var pp *pagecontract.PreviewProblem
	if errors.As(err, &pp) {
		if msg := strings.TrimSpace(pp.Msg); msg != "" {
			return msg, ""
		}
	}

	if k, ok := PreviewCompileFacingKey(document, kind, err); ok {
		return "", k
	}
	return "", ""
}

func PreviewCompileFacingKey(document json.RawMessage, kind PreviewDocKind, compileErr error) (string, bool) {
	if errors.Is(compileErr, builder.ErrPublishedActionUnavailable) {
		return workbenchenums.ErrPreviewActionTargetUnavailable, true
	}
	if errors.Is(compileErr, core.ErrContentResolverRequired) {
		if kind == PreviewDocStructureTemplate {
			return workbenchenums.ErrStructureTemplateFieldBinding, true
		}
		return workbenchenums.ErrPreviewFieldBindingUnsupported, true
	}
	page, err := builder.ParsePage(document)
	if err != nil || page == nil {
		return "", false
	}
	if _, verr := builder.ValidatePageTolerant(page); verr != nil {
		return workbenchenums.ErrPreviewDocumentInvalid, true
	}
	return "", false
}

func TemplatePreviewFacingKey(raw string) (string, bool) {
	switch {
	case strings.Contains(raw, contenttemplateenums.ErrFieldBindingInvalid):
		return workbenchenums.ErrTemplateFieldBindingInvalid, true
	case strings.Contains(raw, presentationenums.ErrTemplateTypeMismatch):
		return workbenchenums.ErrTemplateEntityTypeMismatch, true
	case strings.Contains(raw, presentationenums.ErrProjectRequired),
		strings.Contains(raw, presentationenums.ErrProjectNotFound):
		return workbenchenums.ErrTemplateProjectScope, true
	}
	return "", false
}

func InstanceSaveFacingKey(raw string) (string, bool) {
	switch {
	case strings.Contains(raw, presentationenums.ErrBuildFailed):
		return workbenchenums.ErrInstanceSaveRejected, true
	case strings.Contains(raw, presentationenums.ErrProjectRequired),
		strings.Contains(raw, presentationenums.ErrProjectNotFound):
		return workbenchenums.ErrTemplateProjectScope, true
	}
	return "", false
}

type InspectorSchemaItem = editor.InspectorSchemaItem
type InspectorOption = editor.InspectorOption
type InspectorSubInput = editor.InspectorSubInput
type InspectorRangeRow = editor.InspectorRangeRow
type InspectorField = editor.InspectorField
type InspectorSection = editor.InspectorSection
type DocNode = editor.DocNode

// InspectorSections 用工具内核构建字段；实体引用与导航候选等业务选项经窄端口注入。
// 文案归模板 t() 取词，service 不接收翻译闭包。
func (s *Service) InspectorSections(ctx context.Context, node *DocNode, tab, projectID, device string) ([]InspectorSection, error) {
	schemas, err := builder.ComponentSchemas()
	if err != nil {
		return nil, err
	}
	// 同一检查器中的单选、多选和属性候选共用一次工程查询；手填模式不查询。
	options := sync.OnceValue(func() core.CollectionFilterOptions {
		if s == nil || s.products == nil || projectID == "" {
			return core.CollectionFilterOptions{}
		}
		opts, err := s.products.CollectionFilterOptions(ctx, productcontract.CollectionSourceProduct, projectID)
		if err != nil {
			return core.CollectionFilterOptions{}
		}
		return opts
	})
	return editor.BuildInspectorSections(ctx, editor.InspectorInput{
		Node: node, Schemas: schemas, Tab: tab, ProjectID: projectID,
		Device: device,
		Ports: editor.Ports{
			EntityRefOptions: func(ctx context.Context, projectID, refKind, selected string) []editor.InspectorOption {
				if refKind == "navigation" {
					return s.navigationInspectorOptions(ctx, projectID, selected)
				}
				return entityRefInspectorOptions(options(), refKind, selected)
			},
			NavigationKinds: func() []editor.InspectorOption { return navigationKindOptions() },
		},
	})
}

func entityRefInspectorOptions(opts core.CollectionFilterOptions, refKind, selected string) []InspectorOption {
	var out []InspectorOption
	var choices []core.CollectionFilterChoice
	switch refKind {
	case "category":
		choices = opts.Categories
	case "brand":
		choices = opts.Brands
	case "tag":
		choices = opts.Tags
	case "attribute":
		for _, attr := range opts.Attributes {
			for _, value := range attr.Values {
				out = append(out, InspectorOption{
					Value: attr.Key + ":" + value.Key, Group: attr.Name, Label: value.Name,
				})
			}
		}
	default:
		return out
	}
	for _, ch := range choices {
		out = append(out, InspectorOption{
			Value: ch.ID, Label: ch.Name, Selected: ch.ID == selected,
		})
	}
	return out
}

func (s *Service) navigationInspectorOptions(ctx context.Context, projectID, selected string) []InspectorOption {
	out := []InspectorOption{{Value: "", Any: true, Selected: selected == ""}}
	if s == nil || s.navigations == nil || projectID == "" {
		return out
	}
	rows, err := s.navigations.List(ctx, &navigationcontract.ListReq{ProjectID: projectID})
	if err != nil {
		return out
	}
	for _, row := range rows {
		if row == nil || row.ID == "" {
			continue
		}

		if row.ParentID != nil && *row.ParentID != "" {
			continue
		}
		out = append(out, InspectorOption{
			Value:    row.ID,
			Label:    row.Title,
			Kind:     row.Kind,
			Selected: row.ID == selected,
		})
	}
	return out
}

func navigationKindOptions() []InspectorOption {
	return []InspectorOption{
		{Value: "header", Kind: "header", Selected: true},
		{Value: "header_mobile", Kind: "header_mobile"},
		{Value: "footer", Kind: "footer"},
		{Value: "footer_mobile", Kind: "footer_mobile"},
	}
}

// NavigationKindKey 返回导航位置对应的词条 key（取词由调用侧消费协议完成）。
func NavigationKindKey(kind string) string {
	switch kind {
	case "header":
		return workbenchenums.InspectorNavKindHeader
	case "header_mobile":
		return workbenchenums.InspectorNavKindHeaderMobile
	case "footer":
		return workbenchenums.InspectorNavKindFooter
	case "footer_mobile":
		return workbenchenums.InspectorNavKindFooterMobile
	}
	return ""
}
