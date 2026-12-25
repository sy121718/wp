package workbenchhttp

import (
	"bytes"
	"net/http"
	"net/url"
	"strings"
	"sync"

	"go_wp/internal/builder/extensions/presets"
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	pagecontract "go_wp/internal/module/page/contract"
	workbenchdto "go_wp/internal/module/workbench/dto"
	workbenchenums "go_wp/internal/module/workbench/enums"
	workbenchservice "go_wp/internal/module/workbench/service"
	"go_wp/internal/templates"
	"go_wp/pkg/binding"
	"go_wp/pkg/builder"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/response"
	"go_wp/pkg/storage/upload"
	"go_wp/pkg/utils"
	"go_wp/pkg/web"
	"go_wp/pkg/web/safepath"
)

// Workbench 渲染工作台编辑器页面：按查询参数分流页面、全局块、模板与实例。
func (h *Handle) Workbench(c *web.Ctx) (any, error) {
	req, err := binding.Query[workbenchdto.EditorQueryReq](c)
	if err != nil {
		return nil, err
	}
	if blockID := strings.TrimSpace(req.Block); blockID != "" {
		return h.workbenchBlock(c, blockID, req)
	}
	if templateID := strings.TrimSpace(req.Template); templateID != "" {
		return h.workbenchTemplate(c, templateID, req)
	}
	if instanceID := strings.TrimSpace(req.Instance); instanceID != "" {
		return h.workbenchInstance(c, instanceID, req)
	}
	pageID := strings.TrimSpace(req.ID)
	if pageID == "" {
		return nil, facing.WithStatus(facing.New(workbenchenums.ErrMissingPageID), http.StatusBadRequest)
	}

	page, err := h.svc.PageByID(c.Request().Context(), pageID)
	if err != nil {
		return nil, facing.WithStatus(facing.New(workbenchenums.ErrPageNotFound), http.StatusNotFound)
	}
	documentJSON, meta, fail := h.pageCanvasFacts(c, page)
	if fail != nil {
		return nil, facing.WithStatus(fail, http.StatusInternalServerError)
	}

	langs, defaultLang, currentLang, err := h.canvasLangFacts(c, page.ProjectID, req.Lang)
	if err != nil {
		return nil, err
	}
	pagePQ := url.Values{}
	pagePQ.Set("id", page.ID)
	if strings.TrimSpace(currentLang) != "" {
		pagePQ.Set("lang", currentLang)
	}
	pagePreviewQS := pagePQ.Encode()
	return renderCanvas(c, &meta, documentJSON, &workbenchdto.CanvasPageResp{
		Title:        workbenchservice.PageSEOTitle(page),
		TitleKind:    "page",
		TitleSubject: page.DraftPath,
		IsBlock:      false,
		DraftPath:    page.DraftPath,
		Version:      page.DraftVersion,
		Langs:        langs, DefaultLang: defaultLang, CurrentLang: currentLang,
		PreviewQS:  pagePreviewQS,
		PreviewURL: "/workbench/preview?id=" + url.QueryEscape(page.ID) + "&editor=1&lang=" + url.QueryEscape(currentLang),
	})
}

// canvasLangFacts 解析本次编辑语种：空值回退主语言，同时给顶栏切换器列出启用语种。
func (h *Handle) canvasLangFacts(c *web.Ctx, projectID, requested string) (langs []string, defaultLang, currentLang string, err error) {
	langs, defaultLang, err = h.svc.ProjectLangs(c.Request().Context(), projectID)
	if err != nil {
		return nil, "", "", err
	}
	currentLang = strings.TrimSpace(requested)
	if currentLang == "" {
		currentLang = defaultLang
	}
	return langs, defaultLang, currentLang, nil
}

func (h *Handle) workbenchBlock(c *web.Ctx, blockID string, req *workbenchdto.EditorQueryReq) (*workbenchdto.CanvasPageResp, error) {
	block, err := h.svc.BlockByID(c.Request().Context(), blockID)
	if err != nil || block == nil {
		if err != nil {
			logger.Scene(workbenchErrScene).With("path", c.Request().URL.Path).With("blockId", blockID).Error(err, "全局块读取失败")
		}
		return nil, facing.WithStatus(facing.New(workbenchenums.ErrBlockNotFound), http.StatusNotFound)
	}
	documentJSON, err := canvasDocument(block.Document)
	if err != nil {
		logger.Scene(workbenchErrScene).With("path", c.Request().URL.Path).With("blockId", blockID).Error(err, "块文档序列化失败")
		return nil, facing.WithStatus(facing.New(workbenchenums.ErrBlockEncodeFailed), http.StatusInternalServerError)
	}
	entityType, entityID, projectID := blockEntityContext(req.EntityType, req.EntityID, req.ProjectID, block.ProjectID)
	meta := h.canvasMeta(c, EditTargetBlock, block.ID, block.ProjectID)
	meta.SaveBase, meta.BlockName, meta.Kind = EditTargetBlock, new(block.Name), new(block.Kind)
	meta.Version, meta.ReturnURL = new(block.Version), safepath.LocalReturnPath(req.ReturnURL)
	if entityType != "" && entityID != "" {
		meta.EntityType, meta.EntityID = new(entityType), new(entityID)
	}
	langs, defaultLang, currentLang, err := h.canvasLangFacts(c, block.ProjectID, req.Lang)
	if err != nil {
		return nil, err
	}
	return renderCanvas(c, &meta, documentJSON, &workbenchdto.CanvasPageResp{
		TitleKind:    "block",
		TitleSubject: block.Name,
		IsBlock:      true,
		Version:      block.Version,
		Langs:        langs, DefaultLang: defaultLang, CurrentLang: currentLang,
		PreviewURL: blockPreviewURL(block.ID, currentLang, entityType, entityID, projectID),
	})
}

func blockEntityContext(rawEntityType, rawEntityID, rawProjectID, fallbackProjectID string) (entityType, entityID, projectID string) {
	entityType = strings.TrimSpace(rawEntityType)
	entityID = strings.TrimSpace(rawEntityID)
	projectID = strings.TrimSpace(rawProjectID)
	if projectID == "" {
		projectID = fallbackProjectID
	}
	return entityType, entityID, projectID
}

func blockPreviewURL(blockID, lang, entityType, entityID, projectID string) string {
	q := url.Values{}
	q.Set("id", blockID)
	q.Set("editor", "1")
	q.Set("lang", lang)
	if entityType != "" && entityID != "" {
		q.Set("entityType", entityType)
		q.Set("entityId", entityID)
		q.Set("projectId", projectID)
	}
	return "/workbench/block/preview?" + q.Encode()
}

func (h *Handle) workbenchTemplate(c *web.Ctx, templateID string, req *workbenchdto.EditorQueryReq) (*workbenchdto.CanvasPageResp, error) {
	if !h.svc.ContentTemplatesReady() {

		logger.Scene(workbenchErrScene).With("path", c.Request().URL.Path).
			Warn("内容模板编辑能力未装配")
		return nil, facing.WithStatus(facing.New(workbenchenums.ErrContentTemplateEditNotAssembled), http.StatusServiceUnavailable)
	}

	rawPID := strings.TrimSpace(req.ProjectID)
	tpl, err := h.svc.TemplateByID(c.Request().Context(), templateID, rawPID)
	if err != nil {
		logger.Scene(workbenchErrScene).With("path", c.Request().URL.Path).With("templateId", templateID).
			Error(err, "内容模板读取失败")
		return nil, facing.WithStatus(facing.New(workbenchenums.ErrTemplateNotFound), http.StatusNotFound)
	}
	tplPID := strings.TrimSpace(tpl.ProjectID)
	if rawPID != "" && tplPID != "" && rawPID != tplPID {
		return nil, facing.WithStatus(facing.New(workbenchenums.ErrTemplateNotFound), http.StatusNotFound)
	}

	noEntity := contenttemplatecontract.IsEntitylessTemplate(tpl.EntityType, tpl.TemplateRole)
	entityID := strings.TrimSpace(req.EntityID)
	entityType := strings.TrimSpace(req.EntityType)
	if entityType == "" || noEntity {

		entityType = tpl.EntityType
	}
	if noEntity {

		entityID = ""
	} else if entityID == "" {
		entityMsg := response.FillText(c, workbenchenums.ErrPreviewEntityIDRequired,
			workbenchShortFallbacks[workbenchenums.ErrPreviewEntityIDRequired], map[string]string{"type": entityType})
		return nil, facing.WithStatus(facing.NewText(entityMsg), http.StatusBadRequest)
	}

	if !noEntity && h.templatePreview == nil {
		logger.Scene(workbenchErrScene).With("path", c.Request().URL.Path).With("mode", "template-preview").
			Warn("模板预览能力未装配")
		return nil, facing.WithStatus(facing.New(workbenchenums.ErrContentTemplateEditNotAssembled), http.StatusServiceUnavailable)
	}
	if noEntity && h.pages == nil {
		logger.Scene(workbenchErrScene).With("path", c.Request().URL.Path).With("mode", "structure-preview").
			Warn("无实体模板预览能力未装配")
		return nil, facing.WithStatus(facing.New(workbenchenums.ErrStructureTemplatePreviewNotAssembled), http.StatusServiceUnavailable)
	}
	projectID := rawPID
	if projectID == "" {
		projectID = tplPID
	}
	documentJSON, err := canvasDocument(tpl.DraftDocument)
	if err != nil {
		logger.Scene(workbenchErrScene).With("path", c.Request().URL.Path).With("templateId", templateID).
			Error(err, "模板文档序列化失败")
		return nil, facing.WithStatus(facing.New(workbenchenums.ErrTemplateEncodeFailed), http.StatusInternalServerError)
	}
	meta := h.canvasMeta(c, EditTargetTemplate, tpl.ID, projectID)
	meta.SaveBase = EditTargetTemplate
	meta.TemplateName = new(tpl.Name)
	meta.EntityType = new(entityType)
	meta.EntityID = new(entityID)
	meta.NoEntity = new(noEntity)
	meta.Version = new(tpl.DraftVersion)
	langs, defaultLang, currentLang, err := h.canvasLangFacts(c, projectID, req.Lang)
	if err != nil {
		return nil, err
	}
	previewQS := workbenchservice.TemplatePreviewQuery(tpl.ID, entityType, entityID, projectID, currentLang)
	return renderCanvas(c, &meta, documentJSON, &workbenchdto.CanvasPageResp{
		TitleKind:    "template",
		TitleSubject: tpl.Name,
		IsBlock:      false,
		IsTemplate:   true,
		Langs:        langs, DefaultLang: defaultLang, CurrentLang: currentLang,

		IsStructureTemplate: noEntity,
		PreviewQS:           previewQS,
		PreviewURL:          "/workbench/template/preview?" + previewQS,
	})
}

var componentsForCanvas = sync.OnceValues(func() (string, error) {
	return encodeCanvasSchemas(builder.ComponentSchemas())
})

// encodeCanvasSchemas 缓存前一次性完成编码和脚本转义，组件描述与请求无关。
func encodeCanvasSchemas(schemas map[string]json.RawMessage, err error) (string, error) {
	if err != nil {
		logger.Scene(workbenchErrScene).Error(err, "组件 schema 生成失败")
		return "", facing.WithStatus(facing.New(workbenchenums.ErrComponentSchemaBuildFailed), http.StatusInternalServerError)
	}
	raw, err := json.Marshal(schemas)
	if err != nil {
		logger.Scene(workbenchErrScene).Error(err, "组件 schema 序列化失败")
		return "", facing.WithStatus(facing.New(workbenchenums.ErrComponentSchemaEncodeFailed), http.StatusInternalServerError)
	}
	return utils.JsonSafe(string(raw)), nil
}

// renderCanvas 统一序列化四类编辑目标的元数据和组件描述，向画布交付同一套启动数据。
func renderCanvas(c *web.Ctx, meta *workbenchdto.CanvasMeta, document json.RawMessage, view *workbenchdto.CanvasPageResp) (*workbenchdto.CanvasPageResp, error) {
	schemas, err := componentsForCanvas()
	if err != nil {
		return nil, err
	}
	meta.Lang = view.CurrentLang
	metaJSON, err := json.Marshal(meta)
	if err != nil {
		logger.Scene(workbenchErrScene).With("path", c.Request().URL.Path).With("target", view.TitleKind).With("id", meta.PageID).Error(err, "工作台编辑器元数据序列化失败")
		return nil, facing.WithStatus(facing.New(workbenchenums.ErrEditorMetaEncodeFailed), http.StatusInternalServerError)
	}
	view.PageID = meta.PageID
	view.Document = utils.JsonSafe(string(document))
	view.Meta = utils.JsonSafe(string(metaJSON))
	view.Schemas = schemas
	view.JSVer = templates.StaticJSVersion()
	view.EditorEntry = workbenchservice.EditorEntryURL(!mw.DevMode())
	return view, nil
}

// canvasMeta 装配各宿主都提供的元数据，宿主专属字段由各入口设置。
func (h *Handle) canvasMeta(c *web.Ctx, kind, id, projectID string) workbenchdto.CanvasMeta {
	return workbenchdto.CanvasMeta{
		MediaBaseURL: upload.BaseURL(), BusinessPresets: presets.BusinessPresets(),
		ComponentActions: builder.ComponentActions(), Target: workbenchTargetOf(kind),
		PageID: id, ProjectID: projectID, Blocks: h.svc.BlockSummaries(c.Request().Context(), projectID),
	}
}

// canvasDocument 交编辑器要的草稿：补齐组件默认 props。
//
// 历史文档缺 controls 这类「构建侧默认开」的字段时，编译按默认值渲染，
// 检查器却只能看到缺失键 → 复选框显示未勾选。这里按注册默认值补键，
// 让编辑态与构建态看到同一份事实；root 缺失或字节未变时原样返回。
func canvasDocument(raw json.RawMessage) (json.RawMessage, error) {
	if len(raw) == 0 {
		return raw, nil
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	rootRaw, ok := doc["root"]
	if !ok {
		return raw, nil
	}
	var root []*core.Node
	if err := json.Unmarshal(rootRaw, &root); err != nil {
		return nil, err
	}
	if err := core.ApplyNodeDefaultsDeep(root); err != nil {
		return nil, err
	}
	next, err := json.Marshal(root)
	if err != nil {
		return nil, err
	}
	if bytes.Equal(next, rootRaw) {
		return raw, nil
	}
	doc["root"] = next
	return json.Marshal(doc)
}

// pageCanvasFacts 交页面画布要的草稿字节与元数据：序列化与主题事实归助手，
// 控制器只负责取页面与出口。
func (h *Handle) pageCanvasFacts(c *web.Ctx, page *pagecontract.PageResp) ([]byte, workbenchdto.CanvasMeta, *facing.Error) {
	documentJSON, err := canvasDocument(page.DraftDocument)
	if err != nil {
		logger.Scene(workbenchErrScene).With("path", c.Request().URL.Path).Error(err, "草稿文档序列化失败")
		return nil, workbenchdto.CanvasMeta{}, facing.New(workbenchenums.ErrDraftEncodeFailed)
	}
	meta := h.canvasMeta(c, EditTargetPage, page.ID, page.ProjectID)
	meta.DraftPath = page.DraftPath
	meta.Version = new(page.DraftVersion)
	meta.ThemeID = new(workbenchservice.ThemeIDOf(page))
	meta.ThemeSettings = new(h.svc.ThemeSettingsOf(c.Request().Context(), page))
	return documentJSON, meta, nil
}

const (
	EditTargetPage     = "page"
	EditTargetBlock    = "block"
	EditTargetTemplate = "template"

	EditTargetInstance = "instance"
)

var workbenchTargets = map[string]workbenchdto.EditTarget{
	EditTargetPage: {
		Type: EditTargetPage,
		Save: workbenchdto.TargetEndpoint{Path: "/api/page/draft/save"},
		SaveBody: workbenchdto.TargetSaveBody{
			IDKey: "id", DocumentKey: "draftDocument",
			VersionKey: "expectedVersion", PathKey: "draftPath",
		},

		Caps: workbenchdto.TargetCapabilities{Publish: true, Build: true, Rollback: true, History: true, URL: true},
	},
	EditTargetBlock: {
		Type: EditTargetBlock,
		Save: workbenchdto.TargetEndpoint{Path: "/admin/blocks/save-content"},
		SaveBody: workbenchdto.TargetSaveBody{
			IDKey: "id", DocumentKey: "document", VersionKey: "expectedVersion",
			Extras: map[string]string{"name": "blockName"},
		},

		Caps: workbenchdto.TargetCapabilities{},
	},
	EditTargetTemplate: {
		Type:     EditTargetTemplate,
		Save:     workbenchdto.TargetEndpoint{Path: "/api/contenttemplate/update"},
		SaveBody: workbenchdto.TargetSaveBody{IDKey: "id", DocumentKey: "draftDocument", VersionKey: "expectedVersion"},

		Caps: workbenchdto.TargetCapabilities{},
	},

	EditTargetInstance: {
		Type: EditTargetInstance,
		Save: workbenchdto.TargetEndpoint{Path: "/workbench/instance/save"},
		SaveBody: workbenchdto.TargetSaveBody{
			IDKey: "id", DocumentKey: "draftDocument", VersionKey: "expectedVersion",
			Extras: map[string]string{"projectId": "projectId"},
		},
		Caps: workbenchdto.TargetCapabilities{},
	},
}

func workbenchTargetOf(targetType string) workbenchdto.EditTarget {
	target, ok := EditTargetFor(targetType)
	if !ok {
		panic("工作台编辑目标未注册: " + targetType)
	}
	return target
}

// EditTargetFor 按类型返回编辑目标。
func EditTargetFor(targetType string) (workbenchdto.EditTarget, bool) {
	t, ok := workbenchTargets[targetType]
	return t, ok
}
