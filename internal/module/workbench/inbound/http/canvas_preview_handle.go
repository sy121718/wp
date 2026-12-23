package workbenchhttp

import (
	"errors"
	mw "go_wp/pkg/middleware"
	"net/http"
	"net/url"
	"strings"

	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
	presentationcontract "go_wp/internal/module/presentation/contract"
	presentationdto "go_wp/internal/module/presentation/dto"
	presentationenums "go_wp/internal/module/presentation/enums"
	workbenchdto "go_wp/internal/module/workbench/dto"
	workbenchenums "go_wp/internal/module/workbench/enums"
	workbenchservice "go_wp/internal/module/workbench/service"
	"go_wp/internal/templates"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
	"go_wp/pkg/response"
	"go_wp/pkg/utils"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

func (h *Handle) previewTemplateTarget(c *web.Ctx, templateID, projectID string) (tpl *contenttemplatedto.TemplateResp, ok bool) {
	if !h.svc.ContentTemplatesReady() {
		pageview.FailStatus(c, http.StatusServiceUnavailable, "workbench", facing.New(workbenchenums.ErrContentTemplateEditNotAssembled))
		return nil, false
	}
	tpl, err := h.svc.TemplateByID(c.Request().Context(), templateID, projectID)
	if err != nil {
		pageview.FailStatus(c, http.StatusNotFound, "workbench", facing.New(workbenchenums.ErrTemplateNotFound))
		return nil, false
	}
	return tpl, true
}

// TemplatePreview 按查询串预览模板或呈现实例。
func (h *Handle) TemplatePreview(c *web.Ctx) {
	req, err := binding.ParseQuery[workbenchdto.TemplatePreviewQueryReq](c)
	if err != nil {
		pageview.FailParam(c, "workbench")
		return
	}
	withEditorBridge := req.Editor == "1"
	if instanceID := strings.TrimSpace(req.Instance); instanceID != "" {
		h.renderInstancePreview(c, instanceID, req.ProjectID, "", nil, withEditorBridge)
		return
	}
	templateID := strings.TrimSpace(req.Template)
	if templateID == "" {
		pageview.FailStatus(c, http.StatusBadRequest, "workbench", facing.New(workbenchenums.ErrTemplateParamRequired))
		return
	}
	projectID := req.ProjectID
	tpl, ok := h.previewTemplateTarget(c, templateID, projectID)
	if !ok {
		return
	}
	if contenttemplatecontract.IsEntitylessTemplate(tpl.EntityType, tpl.TemplateRole) {

		h.renderStructureTemplatePreview(c, tpl.DraftDocument, projectID, "", withEditorBridge)
		return
	}
	if h.templatePreview == nil {
		pageview.FailStatus(c, http.StatusServiceUnavailable, "workbench", facing.New(workbenchenums.ErrContentTemplatePreviewNotAssembled))
		return
	}
	entityType := strings.TrimSpace(req.EntityType)
	entityID := strings.TrimSpace(req.EntityID)
	if entityType == "" || entityID == "" {
		pageview.FailStatus(c, http.StatusBadRequest, "workbench", facing.New(workbenchenums.ErrPreviewParamsRequired))
		return
	}
	h.renderTemplatePreview(c, templateID, entityType, entityID, projectID, "", nil, withEditorBridge)
}

// TemplatePreviewDraft 用表单提交的草稿预览模板或实例。
func (h *Handle) TemplatePreviewDraft(c *web.Ctx) {
	req, err := binding.ParseForm[workbenchdto.TemplatePreviewDraftReq](c)
	if err != nil {
		pageview.FailParam(c, "workbench")
		return
	}
	templateID := strings.TrimSpace(req.ID)
	document := json.RawMessage(req.DraftDocument)
	if req.InstanceID != "" && len(document) > 0 {
		h.renderInstancePreview(c, req.InstanceID, req.ProjectID, req.Lang, document, true)
		return
	}
	if templateID == "" || len(document) == 0 {
		pageview.FailStatus(c, http.StatusBadRequest, "workbench", facing.New(workbenchenums.ErrPreviewParamsIncomplete))
		return
	}
	projectID := req.ProjectID
	tpl, ok := h.previewTemplateTarget(c, templateID, projectID)
	if !ok {
		return
	}
	if contenttemplatecontract.IsEntitylessTemplate(tpl.EntityType, tpl.TemplateRole) {
		h.renderStructureTemplatePreview(c, document, projectID, req.Lang, true)
		return
	}
	if h.templatePreview == nil {
		pageview.FailStatus(c, http.StatusServiceUnavailable, "workbench", facing.New(workbenchenums.ErrContentTemplatePreviewNotAssembled))
		return
	}
	entityType := strings.TrimSpace(req.EntityType)
	entityID := strings.TrimSpace(req.EntityID)
	if entityType == "" || entityID == "" {
		pageview.FailStatus(c, http.StatusBadRequest, "workbench", facing.New(workbenchenums.ErrPreviewParamsIncomplete))
		return
	}
	h.renderTemplatePreview(c, templateID, entityType, entityID, projectID, req.Lang, document, true)
}

func (h *Handle) renderStructureTemplatePreview(c *web.Ctx, document json.RawMessage,
	projectID, rawLang string, withEditorBridge bool) {
	if h.pages == nil {
		pageview.FailStatus(c, http.StatusServiceUnavailable, "workbench", facing.New(workbenchenums.ErrStructureTemplatePreviewNotAssembled))
		return
	}
	if len(document) == 0 {
		pageview.FailStatus(c, http.StatusBadRequest, "workbench", facing.New(workbenchenums.ErrTemplateDocumentEmpty))
		return
	}
	lang := strings.TrimSpace(rawLang)
	if lang == "" {
		lang = previewQueryLang(c)
	}
	h.renderPreview(c, document, projectID, "", withEditorBridge, lang, workbenchservice.PreviewDocStructureTemplate)
}

func (h *Handle) renderTemplatePreview(c *web.Ctx, templateID, entityType, entityID, projectID, lang string,
	draftDocument json.RawMessage, withEditorBridge bool) {
	h.renderEntityPreview(c, &presentationdto.PreviewInstanceReq{
		EntityType: entityType, EntityID: entityID, TemplateID: templateID,
		ProjectID: projectID, Lang: strings.TrimSpace(lang), DraftDocument: draftDocument,
	}, withEditorBridge)
}

func (h *Handle) renderInstancePreview(c *web.Ctx, instanceID, projectID, lang string, document json.RawMessage, withEditorBridge bool) {
	h.renderEntityPreview(c, &presentationdto.PreviewInstanceReq{
		InstanceID: instanceID, ProjectID: projectID, Lang: strings.TrimSpace(lang), DraftDocument: document,
	}, withEditorBridge)
}

func (h *Handle) renderEntityPreview(c *web.Ctx, req *presentationdto.PreviewInstanceReq, withEditorBridge bool) {
	if req != nil && strings.TrimSpace(req.Lang) == "" {
		req.Lang = previewQueryLang(c)
	}
	if h.templatePreview == nil {
		pageview.FailStatus(c, http.StatusServiceUnavailable, "workbench", facing.New(workbenchenums.ErrContentTemplatePreviewNotAssembled))
		return
	}
	res, err := h.templatePreview.PreviewInstance(c.Request().Context(), req)
	if err != nil {

		logger.Scene("content_template").With("path", c.Request().URL.Path).Error(err, "模板编译失败")

		message := workbenchCompileFallbackText(c)
		if key, ok := workbenchservice.TemplatePreviewFacingKey(err.Error()); ok {
			if text := workbenchFacingText(c, key); text != "" {
				message = text
			}
		}
		pageview.FailStatus(c, http.StatusUnprocessableEntity, "workbench", facing.NewText(message))
		return
	}
	html := res.HTML
	if withEditorBridge {
		html, err = renderEditorBridge(html, canvasBridgeTr(c))
		if err != nil {
			pageview.FailScene(c, "workbench", err)
			return
		}
	}
	c.Bytes(http.StatusOK, "text/html; charset=utf-8", []byte(html))
}

// SetInstanceOverrideDeps 注入呈现实例服务；由模块构造期接齐。
func (h *Handle) SetInstanceOverrideDeps(instances presentationcontract.PresentationService) {
	h.instances = instances
}

func (h *Handle) workbenchInstance(c *web.Ctx, instanceID, projectID string) {
	if h.instances == nil {
		logger.Scene(workbenchErrScene).With("path", c.Request().URL.Path).
			Warn("实例编辑能力未装配")
		pageview.FailStatus(c, http.StatusServiceUnavailable, "workbench", facing.New(workbenchenums.ErrInstanceEditNotAssembled))
		return
	}
	ctx := c.Request().Context()
	inst, err := h.instances.Get(ctx, &presentationdto.GetReq{ID: instanceID, ProjectID: projectID})
	if err != nil {
		logger.Scene(workbenchErrScene).With("path", c.Request().URL.Path).With("instanceId", instanceID).
			Error(err, "呈现实例读取失败")
		pageview.FailStatus(c, http.StatusNotFound, "workbench", facing.New(workbenchenums.ErrInstanceNotFound))
		return
	}

	document := inst.Document
	if len(document) == 0 {

		pageview.FailStatus(c, http.StatusUnprocessableEntity, "workbench", facing.New(workbenchenums.ErrInstanceNoDocument))
		return
	}
	documentJSON, derr := canvasDocument(document)
	if derr != nil {

		logger.Scene(workbenchErrScene).With("path", c.Request().URL.Path).With("instanceId", instanceID).
			Error(derr, "实例文档序列化失败")
		pageview.FailStatus(c, http.StatusInternalServerError, "workbench", facing.New(workbenchenums.ErrDraftEncodeFailed))
		return
	}

	renderMode := strings.TrimSpace(inst.RenderMode)
	if renderMode != presentationdto.RenderModeDocument {
		renderMode = presentationdto.RenderModeTemplate
	}
	langs, defaultLang, currentLang := h.canvasLangFacts(c, inst.ProjectID, queryLang(c))
	meta := h.canvasMeta(c, EditTargetInstance, inst.ID, inst.ProjectID)
	meta.Lang = currentLang
	meta.SaveBase = EditTargetInstance
	meta.Version = new(inst.DraftVersion)
	meta.EntityType = new(inst.EntityType)
	meta.EntityID = new(inst.EntityID)
	meta.InstanceMode = true
	meta.RenderMode = renderMode
	metaJSON, ok := h.canvasMetaJSON(c, &meta)
	if !ok {
		return
	}
	schemas, serr := componentsForCanvas()
	if serr != nil {
		logger.Scene(workbenchErrScene).With("path", c.Request().URL.Path).With("instanceId", instanceID).
			Error(serr, "组件 schema 生成失败")
		pageview.FailStatus(c, http.StatusInternalServerError, "workbench", facing.New(workbenchenums.ErrComponentSchemaBuildFailed))
		return
	}
	schemasJSON, serr2 := json.Marshal(schemas)
	if serr2 != nil {
		logger.Scene(workbenchErrScene).With("path", c.Request().URL.Path).With("instanceId", instanceID).
			Error(serr2, "组件 schema 序列化失败")
		pageview.FailStatus(c, http.StatusInternalServerError, "workbench", facing.New(workbenchenums.ErrComponentSchemaEncodeFailed))
		return
	}

	pq := url.Values{}
	pq.Set("instance", inst.ID)
	pq.Set("entityType", inst.EntityType)
	pq.Set("entityId", inst.EntityID)
	pq.Set("editor", "1")
	pq.Set("projectId", inst.ProjectID)
	if strings.TrimSpace(currentLang) != "" {
		pq.Set("lang", currentLang)
	}
	previewQS := pq.Encode()
	pageview.RenderPage(c, CanvasLayoutTemplate, &workbenchdto.CanvasPageResp{
		TitleKind: "instance",
		PageID:    inst.ID,
		Langs:     langs, DefaultLang: defaultLang, CurrentLang: currentLang,
		IsBlock:     false,
		IsTemplate:  true,
		Document:    utils.JsonSafe(string(documentJSON)),
		Meta:        utils.JsonSafe(string(metaJSON)),
		Schemas:     utils.JsonSafe(string(schemasJSON)),
		PreviewQS:   previewQS,
		JSVer:       templates.StaticJSVersion(),
		EditorEntry: workbenchservice.EditorEntryURL(!mw.DevMode()),
		PreviewURL:  "/workbench/template/preview?" + previewQS,

		InstanceMode: true,
		RenderMode:   renderMode,
	})
}

// InstanceSave 保存实例的独立文档。
func (h *Handle) InstanceSave(c *web.Ctx) {
	if h.instances == nil {

		pageview.FailStatus(c, http.StatusServiceUnavailable, "workbench", facing.New(response.InternalKey))
		return
	}
	body, err := binding.ParseJSON[presentationdto.WorkbenchSaveReq](c)
	if err != nil || body.Override().InstanceID == "" || len(body.DraftDocument) == 0 {
		pageview.FailStatus(c, http.StatusBadRequest, "workbench", workbenchShortError(workbenchenums.ErrSaveParamsIncomplete))
		return
	}
	req := body.Override()
	res, err := h.instances.SaveOverrideDocument(c.Request().Context(), req)
	if err != nil {
		h.failInstanceSave(c, err)
		return
	}
	mode := presentationdto.RenderModeTemplate
	if res != nil && res.RenderMode != "" {
		mode = res.RenderMode
	}

	response.SuccessWithMessage(c, "", map[string]any{"renderMode": mode})
}

// InstanceReapply 在编辑器内把独立文档实例切回「跟随云模板」模式。
func (h *Handle) InstanceReapply(c *web.Ctx) (web.Result, error) {
	if h.instances == nil {
		return nil, facing.WithStatus(facing.New(response.InternalKey), http.StatusServiceUnavailable)
	}
	req, err := binding.JSON[presentationdto.ReapplyPresetReq](c)
	if err != nil {
		return nil, err
	}
	res, err := h.instances.ReapplyPreset(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}
	return web.OK(map[string]any{"renderMode": res.RenderMode}), nil
}

func (h *Handle) failInstanceSave(c *web.Ctx, err error) {
	if strings.TrimSpace(err.Error()) == presentationenums.ErrDetachConfirmRequired {
		pageview.FailStatus(c, http.StatusConflict, "workbench", workbenchShortError(workbenchenums.ErrDetachConfirmRequired))
		return
	}
	if errors.Is(err, presentationenums.DraftVersionConflict()) || strings.TrimSpace(err.Error()) == presentationenums.ErrDraftClash {
		msg := response.MessageOf(c, workbenchErrScene, facing.New(presentationenums.ErrDraftClash))
		response.ErrorWithData(c, http.StatusConflict, msg, map[string]string{"errorKey": presentationenums.ErrDraftClash})
		return
	}
	logger.Scene("workbench").With("path", c.Request().URL.Path).Error(err, "实例文档保存失败")
	message := workbenchCompileFallbackText(c)
	if key, ok := workbenchservice.InstanceSaveFacingKey(err.Error()); ok {
		if text := workbenchFacingText(c, key); text != "" {
			message = text
		}
	}
	pageview.FailStatus(c, http.StatusUnprocessableEntity, "workbench", facing.NewText(message))
}
