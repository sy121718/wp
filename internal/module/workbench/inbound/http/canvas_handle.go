package workbenchhttp

import (
	"bytes"
	mw "go_wp/pkg/middleware"
	"net/http"
	"net/url"
	"strings"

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
	"go_wp/pkg/response"
	"go_wp/pkg/storage/upload"
	"go_wp/pkg/utils"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
	"go_wp/pkg/web/safepath"
)

// CanvasLayoutTemplate 是工作台编辑器画布布局模板。
const CanvasLayoutTemplate = "workbench/layout"

// Workbench 渲染工作台编辑器页面：按查询参数分流页面、全局块、模板与实例。
func (h *Handle) Workbench(c *web.Ctx) {
	req, err := binding.ParseQuery[workbenchdto.EditorQueryReq](c)
	if err != nil {
		pageview.FailParam(c, "workbench")
		return
	}
	if blockID := strings.TrimSpace(req.Block); blockID != "" {
		h.workbenchBlock(c, blockID, req.ReturnURL, req.EntityType, req.EntityID, req.ProjectID)
		return
	}
	if templateID := strings.TrimSpace(req.Template); templateID != "" {
		h.workbenchTemplate(c, templateID, req.EntityType, req.EntityID, req.ProjectID)
		return
	}
	if instanceID := strings.TrimSpace(req.Instance); instanceID != "" {
		h.workbenchInstance(c, instanceID, req.ProjectID)
		return
	}
	pageID := strings.TrimSpace(req.ID)
	if pageID == "" {
		pageview.FailStatus(c, http.StatusBadRequest, "workbench", facing.New(workbenchenums.ErrMissingPageID))
		return
	}

	page, err := h.svc.PageByID(c.Request().Context(), pageID)
	if err != nil {
		pageview.FailStatus(c, http.StatusNotFound, "workbench", facing.New(workbenchenums.ErrPageNotFound))
		return
	}
	documentJSON, meta, fail := h.pageCanvasFacts(c, page)
	if fail != nil {
		pageview.FailStatus(c, http.StatusInternalServerError, "workbench", fail)
		return
	}

	schemas, err := componentsForCanvas()
	if err != nil {
		logger.Scene(workbenchErrScene).With("path", c.Request().URL.Path).Error(err, "组件 schema 生成失败")
		pageview.FailStatus(c, http.StatusInternalServerError, "workbench", facing.New(workbenchenums.ErrComponentSchemaBuildFailed))
		return
	}
	schemasJSON, err := json.Marshal(schemas)
	if err != nil {
		logger.Scene(workbenchErrScene).With("path", c.Request().URL.Path).Error(err, "组件 schema 序列化失败")
		pageview.FailStatus(c, http.StatusInternalServerError, "workbench", facing.New(workbenchenums.ErrComponentSchemaEncodeFailed))
		return
	}
	langs, defaultLang, currentLang := h.canvasLangFacts(c, page.ProjectID, req.Lang)
	meta.Lang = currentLang
	metaJSON, ok := h.canvasMetaJSON(c, &meta)
	if !ok {
		return
	}
	pagePQ := url.Values{}
	pagePQ.Set("id", page.ID)
	if strings.TrimSpace(currentLang) != "" {
		pagePQ.Set("lang", currentLang)
	}
	pagePreviewQS := pagePQ.Encode()
	pageview.RenderPage(c, CanvasLayoutTemplate, &workbenchdto.CanvasPageResp{
		Title:        workbenchservice.PageSEOTitle(page),
		TitleKind:    "page",
		TitleSubject: page.DraftPath,
		PageID:       page.ID,
		IsBlock:      false,
		DraftPath:    page.DraftPath,
		Version:      page.DraftVersion,
		Langs:        langs, DefaultLang: defaultLang, CurrentLang: currentLang,
		Document:    utils.JsonSafe(string(documentJSON)),
		Meta:        utils.JsonSafe(string(metaJSON)),
		Schemas:     utils.JsonSafe(string(schemasJSON)),
		JSVer:       templates.StaticJSVersion(),
		EditorEntry: workbenchservice.EditorEntryURL(!mw.DevMode()),
		PreviewQS:   pagePreviewQS,
		PreviewURL:  "/workbench/preview?id=" + url.QueryEscape(page.ID) + "&editor=1&lang=" + url.QueryEscape(currentLang),
	})
}

// canvasLangFacts 解析本次编辑语种：空值回退主语言，同时给顶栏切换器列出启用语种。
func (h *Handle) canvasLangFacts(c *web.Ctx, projectID, requested string) (langs []string, defaultLang, currentLang string) {
	langs, defaultLang = h.svc.ProjectLangs(c.Request().Context(), projectID)
	currentLang = strings.TrimSpace(requested)
	if currentLang == "" {
		currentLang = defaultLang
	}
	return langs, defaultLang, currentLang
}

// queryLang 读工作台页面查询串里的编辑语种。
func queryLang(c *web.Ctx) string {
	req, err := binding.ParseQuery[workbenchdto.EditorQueryReq](c)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(req.Lang)
}

func (h *Handle) workbenchBlock(c *web.Ctx, blockID, returnURL, rawEntityType, rawEntityID, rawProjectID string) {
	block, err := h.svc.BlockByID(c.Request().Context(), blockID)
	if err != nil || block == nil {
		if err != nil {
			logger.Scene(workbenchErrScene).With("path", c.Request().URL.Path).With("blockId", blockID).Error(err, "全局块读取失败")
		}
		pageview.FailStatus(c, http.StatusNotFound, "workbench", facing.New(workbenchenums.ErrBlockNotFound))
		return
	}
	documentJSON, err := canvasDocument(block.Document)
	if err != nil {
		logger.Scene(workbenchErrScene).With("path", c.Request().URL.Path).With("blockId", blockID).Error(err, "块文档序列化失败")
		pageview.FailStatus(c, http.StatusInternalServerError, "workbench", facing.New(workbenchenums.ErrBlockEncodeFailed))
		return
	}
	entityType, entityID, projectID := blockEntityContext(rawEntityType, rawEntityID, rawProjectID, block.ProjectID)
	meta := h.canvasMeta(c, EditTargetBlock, block.ID, block.ProjectID)
	meta.SaveBase, meta.BlockName, meta.Kind = EditTargetBlock, new(block.Name), new(block.Kind)
	meta.Version, meta.ReturnURL = new(block.Version), safepath.LocalReturnPath(returnURL)
	if entityType != "" && entityID != "" {
		meta.EntityType, meta.EntityID = new(entityType), new(entityID)
	}
	schemas, err := componentsForCanvas()
	if err != nil {
		logger.Scene(workbenchErrScene).With("path", c.Request().URL.Path).With("blockId", blockID).Error(err, "组件 schema 生成失败")
		pageview.FailStatus(c, http.StatusInternalServerError, "workbench", facing.New(workbenchenums.ErrComponentSchemaBuildFailed))
		return
	}
	schemasJSON, err := json.Marshal(schemas)
	if err != nil {
		logger.Scene(workbenchErrScene).With("path", c.Request().URL.Path).With("blockId", blockID).Error(err, "组件 schema 序列化失败")
		pageview.FailStatus(c, http.StatusInternalServerError, "workbench", facing.New(workbenchenums.ErrComponentSchemaEncodeFailed))
		return
	}
	langs, defaultLang, currentLang := h.canvasLangFacts(c, block.ProjectID, queryLang(c))
	meta.Lang = currentLang
	metaJSON, ok := h.canvasMetaJSON(c, &meta)
	if !ok {
		return
	}
	pageview.RenderPage(c, CanvasLayoutTemplate, &workbenchdto.CanvasPageResp{
		TitleKind:    "block",
		TitleSubject: block.Name,
		PageID:       block.ID,
		IsBlock:      true,
		Version:      block.Version,
		Langs:        langs, DefaultLang: defaultLang, CurrentLang: currentLang,
		Document:    utils.JsonSafe(string(documentJSON)),
		Meta:        utils.JsonSafe(string(metaJSON)),
		Schemas:     utils.JsonSafe(string(schemasJSON)),
		JSVer:       templates.StaticJSVersion(),
		EditorEntry: workbenchservice.EditorEntryURL(!mw.DevMode()),
		PreviewURL:  blockPreviewURL(block.ID, currentLang, entityType, entityID, projectID),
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

func (h *Handle) workbenchTemplate(c *web.Ctx, templateID, rawEntityType, rawEntityID, rawProjectID string) {
	if !h.svc.ContentTemplatesReady() {

		logger.Scene(workbenchErrScene).With("path", c.Request().URL.Path).
			Warn("内容模板编辑能力未装配")
		pageview.FailStatus(c, http.StatusServiceUnavailable, "workbench", facing.New(workbenchenums.ErrContentTemplateEditNotAssembled))
		return
	}

	rawPID := strings.TrimSpace(rawProjectID)
	tpl, err := h.svc.TemplateByID(c.Request().Context(), templateID, rawPID)
	if err != nil {
		logger.Scene(workbenchErrScene).With("path", c.Request().URL.Path).With("templateId", templateID).
			Error(err, "内容模板读取失败")
		pageview.FailStatus(c, http.StatusNotFound, "workbench", facing.New(workbenchenums.ErrTemplateNotFound))
		return
	}
	tplPID := strings.TrimSpace(tpl.ProjectID)
	if rawPID != "" && tplPID != "" && rawPID != tplPID {
		pageview.FailStatus(c, http.StatusNotFound, "workbench", facing.New(workbenchenums.ErrTemplateNotFound))
		return
	}

	noEntity := contenttemplatecontract.IsEntitylessTemplate(tpl.EntityType, tpl.TemplateRole)
	entityID := strings.TrimSpace(rawEntityID)
	entityType := strings.TrimSpace(rawEntityType)
	if entityType == "" || noEntity {

		entityType = tpl.EntityType
	}
	if noEntity {

		entityID = ""
	} else if entityID == "" {
		entityMsg := response.FillText(c, workbenchenums.ErrPreviewEntityIDRequired,
			workbenchShortFallbacks[workbenchenums.ErrPreviewEntityIDRequired], map[string]string{"type": entityType})
		pageview.FailStatus(c, http.StatusBadRequest, "workbench", facing.NewText(entityMsg))
		return
	}

	if !noEntity && h.templatePreview == nil {
		logger.Scene(workbenchErrScene).With("path", c.Request().URL.Path).With("mode", "template-preview").
			Warn("模板预览能力未装配")
		pageview.FailStatus(c, http.StatusServiceUnavailable, "workbench", facing.New(workbenchenums.ErrContentTemplateEditNotAssembled))
		return
	}
	if noEntity && h.pages == nil {
		logger.Scene(workbenchErrScene).With("path", c.Request().URL.Path).With("mode", "structure-preview").
			Warn("无实体模板预览能力未装配")
		pageview.FailStatus(c, http.StatusServiceUnavailable, "workbench", facing.New(workbenchenums.ErrStructureTemplatePreviewNotAssembled))
		return
	}
	projectID := rawPID
	if projectID == "" {
		projectID = tplPID
	}
	documentJSON, err := canvasDocument(tpl.DraftDocument)
	if err != nil {
		logger.Scene(workbenchErrScene).With("path", c.Request().URL.Path).With("templateId", templateID).
			Error(err, "模板文档序列化失败")
		pageview.FailStatus(c, http.StatusInternalServerError, "workbench", facing.New(workbenchenums.ErrTemplateEncodeFailed))
		return
	}
	meta := h.canvasMeta(c, EditTargetTemplate, tpl.ID, projectID)
	meta.SaveBase = EditTargetTemplate
	meta.TemplateName = new(tpl.Name)
	meta.EntityType = new(entityType)
	meta.EntityID = new(entityID)
	meta.NoEntity = new(noEntity)
	meta.Version = new(tpl.DraftVersion)
	schemas, err := componentsForCanvas()
	if err != nil {
		logger.Scene(workbenchErrScene).With("path", c.Request().URL.Path).With("templateId", templateID).
			Error(err, "组件 schema 生成失败")
		pageview.FailStatus(c, http.StatusInternalServerError, "workbench", facing.New(workbenchenums.ErrComponentSchemaBuildFailed))
		return
	}
	schemasJSON, err := json.Marshal(schemas)
	if err != nil {
		logger.Scene(workbenchErrScene).With("path", c.Request().URL.Path).With("templateId", templateID).
			Error(err, "组件 schema 序列化失败")
		pageview.FailStatus(c, http.StatusInternalServerError, "workbench", facing.New(workbenchenums.ErrComponentSchemaEncodeFailed))
		return
	}
	langs, defaultLang, currentLang := h.canvasLangFacts(c, projectID, queryLang(c))
	previewQS := workbenchservice.TemplatePreviewQuery(tpl.ID, entityType, entityID, projectID, currentLang)
	meta.Lang = currentLang
	metaJSON, ok := h.canvasMetaJSON(c, &meta)
	if !ok {
		return
	}
	pageview.RenderPage(c, CanvasLayoutTemplate, &workbenchdto.CanvasPageResp{
		TitleKind:    "template",
		TitleSubject: tpl.Name,
		PageID:       tpl.ID,
		IsBlock:      false,
		IsTemplate:   true,
		Langs:        langs, DefaultLang: defaultLang, CurrentLang: currentLang,

		IsStructureTemplate: noEntity,
		Document:            utils.JsonSafe(string(documentJSON)),
		Meta:                utils.JsonSafe(string(metaJSON)),
		Schemas:             utils.JsonSafe(string(schemasJSON)),
		PreviewQS:           previewQS,
		JSVer:               templates.StaticJSVersion(),
		EditorEntry:         workbenchservice.EditorEntryURL(!mw.DevMode()),
		PreviewURL:          "/workbench/template/preview?" + previewQS,
	})
}

// canvasMetaJSON 序列化画布元数据；失败走装配错误出口，控制器只判结果。
func (h *Handle) canvasMetaJSON(c *web.Ctx, meta *workbenchdto.CanvasMeta) ([]byte, bool) {
	raw, err := json.Marshal(meta)
	if err != nil {
		logger.Scene(workbenchErrScene).With("path", c.Request().URL.Path).With("pageId", meta.PageID).
			Error(err, "工作台编辑器元数据序列化失败")
		pageview.FailStatus(c, http.StatusInternalServerError, "workbench", facing.New(workbenchenums.ErrEditorMetaEncodeFailed))
		return nil, false
	}
	return raw, true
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
