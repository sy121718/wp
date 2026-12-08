package l10nhttp

import (
	"context"
	"errors"
	"net/http"
	"sort"
	"strings"

	l10ncontract "go_wp/internal/module/l10n/contract"
	l10ndto "go_wp/internal/module/l10n/dto"
	l10nservice "go_wp/internal/module/l10n/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/i18n"
	"go_wp/pkg/l10n"
	"go_wp/pkg/response"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
)

const (
	TranslationsListTemplate   = "admin/l10n/translations.html"
	TranslationsEditorTemplate = "admin/l10n/translation_editor.html"
	TranslationsSlotsTemplate  = "admin/l10n/components/slot_list.html"

	translationErrScene = "l10n"
)

// entityTypeLabels 是实体类型的中文名兜底；真实文案由模板用词条取。
var entityTypeOrder = []string{
	l10n.EntityPage, l10n.EntityBlock, l10n.EntityProduct, l10n.EntityCategory,
	l10n.EntityArticle, l10n.EntityNavigation,
}

// Handle 是统一翻译中心的页面与写端点。
type Handle struct {
	svc      *l10nservice.Service
	projects func(ctx context.Context) ([]l10ncontract.ProjectOption, error)
	langs    func(ctx context.Context, projectID string) ([]string, error)
}

// TranslationsPage 渲染实体列表与完成度。
func (h *Handle) TranslationsPage(c *web.Ctx) {
	req, err := binding.ParseQuery[l10ndto.ListReq](c)
	if err != nil {
		view.FailStatus(c, http.StatusBadRequest, translationErrScene, err)
		return
	}
	data, err := h.listData(c, *req)
	if err != nil {
		h.fail(c, err)
		return
	}
	view.RenderPage(c, TranslationsListTemplate, data)
}

// TranslationsListJSON 是列表的数据出口（MCP/外部消费者）。
func (h *Handle) TranslationsListJSON(c *web.Ctx) {
	req, err := binding.ParseQuery[l10ndto.ListReq](c)
	if err != nil {
		view.FailStatus(c, http.StatusBadRequest, translationErrScene, err)
		return
	}
	data, err := h.listData(c, *req)
	if err != nil {
		h.failJSON(c, err)
		return
	}
	response.Success(c, data)
}

// TranslationsEditorPage 渲染某实体某语种的槽位对照工作台。
func (h *Handle) TranslationsEditorPage(c *web.Ctx) {
	req, err := binding.ParseQuery[l10ndto.ListReq](c)
	if err != nil {
		view.FailStatus(c, http.StatusBadRequest, translationErrScene, err)
		return
	}
	data, err := h.editorData(c, *req)
	if err != nil {
		h.fail(c, err)
		return
	}
	view.RenderPage(c, TranslationsEditorTemplate, data)
}

// TranslationsSlotList 是工作台的局部片段出口（保存后原地刷新）。
func (h *Handle) TranslationsSlotList(c *web.Ctx) {
	req, err := binding.ParseQuery[l10ndto.ListReq](c)
	if err != nil {
		view.FailStatus(c, http.StatusBadRequest, translationErrScene, err)
		return
	}
	data, err := h.editorData(c, *req)
	if err != nil {
		h.fail(c, err)
		return
	}
	view.RenderFragment(c, TranslationsSlotsTemplate, data)
}

// TranslationsWrite 是槽位写入口：mode=draft 存草稿，mode=approve 存并审核生效，
// action=clear 回退主语言，action=tm 套用翻译记忆。全部走同一份写入服务。
func (h *Handle) TranslationsWrite(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	req, err := binding.ParseForm[l10ndto.SlotReq](c)
	if err != nil {
		view.FailStatus(c, http.StatusBadRequest, translationErrScene, err)
		return
	}
	h.writeSlot(c, *req)
}

// writeSlot 落一次槽位写入并回刷整块槽位区。
func (h *Handle) writeSlot(c *web.Ctx, req l10ndto.SlotReq) {
	if err := h.applySlot(c, req); err != nil {
		h.fail(c, err)
		return
	}
	data, err := h.editorData(c, listReqOf(req))
	if err != nil {
		h.fail(c, err)
		return
	}
	view.RenderFragment(c, TranslationsSlotsTemplate, data)
}

// applySlot 按 action（或 mode）选择写入语义：清空、套用记忆、保存并审核、存草稿。
func (h *Handle) applySlot(c *web.Ctx, req l10ndto.SlotReq) error {
	ctx := c.Request().Context()
	action := strings.TrimSpace(req.Action)
	if action == "" && strings.TrimSpace(req.Mode) == "approve" {
		action = "approve"
	}
	switch action {
	case "clear":
		return h.svc.RestoreDefault(ctx, req.ProjectID, req.EntityType, req.EntityID, req.SlotPath, req.Lang)
	case "tm":
		_, err := h.svc.ApplyTranslationMemory(ctx, h.draftInput(req))
		return err
	case "approve":
		return h.saveAndApprove(ctx, req)
	default:
		_, err := h.svc.SaveDraft(ctx, h.draftInput(req))
		return err
	}
}

func (h *Handle) saveAndApprove(ctx context.Context, req l10ndto.SlotReq) error {
	row, err := h.svc.SaveDraft(ctx, h.draftInput(req))
	if err != nil {
		return err
	}
	_, err = h.svc.ApproveDraft(ctx, l10nservice.ApproveInput{
		ProjectID: req.ProjectID, EntityType: req.EntityType, EntityID: req.EntityID,
		SlotPath: req.SlotPath, Lang: req.Lang,
		ExpectedVersion: row.Version, ExpectedSourceHash: derefString(row.DraftSourceHash),
	})
	return err
}

func (h *Handle) draftInput(req l10ndto.SlotReq) l10nservice.DraftInput {
	return l10nservice.DraftInput{
		ProjectID: req.ProjectID, EntityType: req.EntityType, EntityID: req.EntityID,
		SlotPath: req.SlotPath, Lang: req.Lang, Text: req.Text,
		ExpectedVersion: req.ExpectedVersion, ExpectedSourceHash: req.ExpectedSourceHash,
	}
}

func listReqOf(req l10ndto.SlotReq) l10ndto.ListReq {
	return l10ndto.ListReq{
		ProjectID: req.ProjectID, EntityType: req.EntityType, EntityID: req.EntityID,
		Lang: req.Lang, Limit: 200,
	}
}

// TranslationsExport 以一个实体为范围导出译文：json 保留结构，csv 只给槽位与文本。
func (h *Handle) TranslationsExport(c *web.Ctx) {
	req, err := binding.ParseQuery[l10ndto.ListReq](c)
	if err != nil {
		view.FailStatus(c, http.StatusBadRequest, translationErrScene, err)
		return
	}
	h.writeExport(c, *req)
}

func (h *Handle) writeExport(c *web.Ctx, req l10ndto.ListReq) {
	data, err := h.editorData(c, req)
	if err != nil {
		h.fail(c, err)
		return
	}
	if strings.EqualFold(strings.TrimSpace(req.Format), "csv") {
		h.attachment(c, "localization-", "csv", exportCSV(data))
		return
	}
	h.attachmentJSON(c, map[string]any{
		"entityType": data.EntityType, "entityId": data.EntityID, "lang": data.Lang,
		"slots": exportSlots(data.Rows),
	})
}

// exportCSV 把槽位导成两列 CSV：路径与当前生效值（无生效值取草稿）。
func exportCSV(data l10ndto.EditorPageView) string {
	lines := []string{"slot_path,text"}
	for _, row := range data.Rows {
		text := row.Approved
		if text == "" {
			text = row.Draft
		}
		lines = append(lines, csvCell(row.Path)+","+csvCell(text))
	}
	return strings.Join(lines, string(rune(10)))
}

// TranslationsImport 导入 JSON/CSV 槽位译文；每行写草稿，失败立即中止并回滚已写行。
func (h *Handle) TranslationsImport(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	req, err := binding.ParseForm[l10ndto.ImportReq](c)
	if err != nil {
		view.FailStatus(c, http.StatusBadRequest, translationErrScene, err)
		return
	}
	h.writeImport(c, *req)
}

func (h *Handle) writeImport(c *web.Ctx, req l10ndto.ImportReq) {
	pairs, err := parseImport(strings.TrimSpace(req.Format), req.Payload)
	if err != nil {
		view.FailStatus(c, http.StatusBadRequest, translationErrScene, err)
		return
	}
	written, err := h.saveImportedSlots(c, req, pairs)
	if err != nil {
		h.fail(c, err)
		return
	}
	view.RenderFragment(c, "admin/l10n/components/import_result.html", l10ndto.ImportResult{Count: written})
}

// saveImportedSlots 单事务写全部导入槽位：全成或全败，失败时错误里带可定位槽位。
func (h *Handle) saveImportedSlots(c *web.Ctx, req l10ndto.ImportReq, pairs []importPair) (int, error) {
	if len(pairs) == 0 {
		return 0, nil
	}
	ins := make([]l10nservice.DraftInput, 0, len(pairs))
	for _, pair := range pairs {
		ins = append(ins, l10nservice.DraftInput{
			ProjectID: req.ProjectID, EntityType: req.EntityType,
			EntityID: req.EntityID, SlotPath: pair.Path, Lang: req.Lang,
			Text: pair.Text, Engine: l10n.EngineImport,
		})
	}
	return h.svc.SaveDrafts(c.Request().Context(), ins)
}

func (h *Handle) listData(c *web.Ctx, req l10ndto.ListReq) (l10ndto.ListPageView, error) {
	ctx := c.Request().Context()
	out := l10ndto.ListPageView{
		ProjectID: req.ProjectID, EntityType: req.EntityType, Lang: req.Lang,
		Keyword: req.Keyword, Sync: req.Sync, Draft: req.Draft,
		ReqPath: c.Request().URL.Path,
	}
	projects, err := h.projectOptions(ctx)
	if err != nil {
		return out, err
	}
	out.Projects = make([]l10ndto.ProjectOption, 0, len(projects))
	for _, p := range projects {
		out.Projects = append(out.Projects, l10ndto.ProjectOption{ID: p.ID, Name: p.Name})
	}
	if out.ProjectID == "" && len(projects) > 0 {
		out.ProjectID = projects[0].ID
	}
	langs, err := h.langOptions(ctx, out.ProjectID)
	if err != nil {
		return out, err
	}
	out.Langs = langs
	if out.Lang == "" && len(langs) > 1 {
		out.Lang = langs[1]
	}
	if out.Lang == "" && len(langs) == 1 {
		out.Lang = langs[0]
	}
	out.Types = h.availableTypes()
	if out.EntityType == "" && len(out.Types) > 0 {
		out.EntityType = out.Types[0]
	}
	out.AIAvailable = h.svc.TranslatorReady()
	out.Setting = h.settingView(ctx, out.ProjectID)
	if out.ProjectID == "" || out.EntityType == "" || out.Lang == "" {
		return out, nil
	}
	res, err := h.svc.ListEntities(ctx, l10nservice.ListInput{
		ProjectID: out.ProjectID, EntityType: out.EntityType, Lang: out.Lang,
		Keyword: out.Keyword, Page: req.Page, Limit: req.Limit,
		Sync: out.Sync, Draft: out.Draft,
	})
	if err != nil {
		return out, err
	}
	out.Rows = entityRowViews(res.Items)
	out.Total = res.Total
	out.Page = res.Page
	out.Limit = res.Limit
	return out, nil
}

// settingView 读工程预译设置；无行时给零值，表单按 version 0 走首次保存。
func (h *Handle) settingView(ctx context.Context, projectID string) l10ndto.SettingView {
	if projectID == "" {
		return l10ndto.SettingView{}
	}
	st, err := h.svc.Settings(ctx, projectID)
	if err != nil {
		return l10ndto.SettingView{}
	}
	return l10ndto.SettingView{
		ProjectID: st.ProjectID, AutoTranslate: st.AutoTranslate,
		ProviderKey: st.ProviderKey, Model: st.Model,
		MaxConcurrency: st.MaxConcurrency, BatchLimit: st.BatchLimit, Version: st.Version,
	}
}

// entityRowViews 把目录条目投影成列表行。
func entityRowViews(items []l10nservice.EntityListItem) []l10ndto.EntityRowView {
	rows := make([]l10ndto.EntityRowView, 0, len(items))
	for _, item := range items {
		rows = append(rows, l10ndto.EntityRowView{
			ID: item.ID, Title: item.Title, Path: item.Path,
			Slots: item.Slots, Missing: item.Missing, Stale: item.Stale,
			Synced: item.Synced, DraftReady: item.DraftReady, DraftStale: item.DraftStale,
		})
	}
	return rows
}

func (h *Handle) editorData(c *web.Ctx, req l10ndto.ListReq) (l10ndto.EditorPageView, error) {
	ctx := c.Request().Context()
	out := l10ndto.EditorPageView{ProjectID: req.ProjectID, EntityType: req.EntityType, Lang: req.Lang}
	langs, err := h.langOptions(ctx, req.ProjectID)
	if err != nil {
		return out, err
	}
	out.Langs = langs
	if out.Lang == "" && len(langs) > 0 {
		out.Lang = langs[0]
	}
	if req.EntityType == "" {
		return out, nil
	}
	detail, err := h.svc.EntityDetailOf(ctx, req.ProjectID, req.EntityType, req.EntityID, out.Lang)
	if err != nil {
		return out, err
	}
	out.EntityID = detail.EntityID
	out.Lang = detail.Lang
	rows := make([]l10ndto.EditorRow, 0, len(detail.Slots))
	for _, slot := range detail.Slots {
		row := l10ndto.EditorRow{
			Path: slot.Path, Kind: string(slot.Kind), Source: slot.Source,
			Approved: slot.Approved, ApprovedSource: slot.ApprovedSource,
			Draft: slot.Draft, DraftEngine: slot.DraftEngine, Version: slot.Version,
			Missing: slot.Missing, Stale: slot.Stale, Synced: slot.Synced, DraftStale: slot.DraftStale,
		}
		if mem, merr := h.svc.MemoryFor(ctx, req.ProjectID, req.EntityType, detail.EntityID, slot.Path, out.Lang); merr == nil {
			for _, hit := range mem {
				row.Suggestions = append(row.Suggestions, l10ndto.Suggestion{
					SourceText: hit.SourceText, Text: hit.Text, ApprovedAt: hit.ApprovedAt,
				})
			}
		}
		rows = append(rows, row)
	}
	out.Rows = rows
	return out, nil
}

func (h *Handle) projectOptions(ctx context.Context) ([]l10ncontract.ProjectOption, error) {
	if h.projects == nil {
		return nil, nil
	}
	return h.projects(ctx)
}

func (h *Handle) langOptions(ctx context.Context, projectID string) ([]string, error) {
	out := []string{i18n.GetDefaultLang()}
	if h.langs == nil || strings.TrimSpace(projectID) == "" {
		return out, nil
	}
	langs, err := h.langs(ctx, projectID)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for _, lang := range langs {
		lang = strings.TrimSpace(lang)
		if lang == "" || seen[lang] {
			continue
		}
		seen[lang] = true
		out = append(out, lang)
	}
	return out, nil
}

func (h *Handle) availableTypes() []string {
	out := make([]string, 0, len(entityTypeOrder))
	for _, t := range entityTypeOrder {
		if h.svc.Directory().Has(t) {
			out = append(out, t)
		}
	}
	if len(out) == 0 {
		out = append(out, h.svc.Directory().Types()...)
		sort.Strings(out)
	}
	return out
}

func (h *Handle) fail(c *web.Ctx, err error) {
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, l10n.ErrInvalidKey), errors.Is(err, l10nservice.ErrInvalidSlug),
		errors.Is(err, l10nservice.ErrSlugDefaultLang):
		status = http.StatusBadRequest
	case errors.Is(err, l10n.ErrNotFound), errors.Is(err, l10nservice.ErrUnknownEntityType):
		status = http.StatusNotFound
	case errors.Is(err, l10n.ErrConflict):
		status = http.StatusConflict
	}
	view.FailStatus(c, status, translationErrScene, err)
}

func (h *Handle) failJSON(c *web.Ctx, err error) {
	h.fail(c, err)
}

func (h *Handle) attachment(c *web.Ctx, prefix, ext, body string) {
	c.SetHeader("Content-Type", "text/csv; charset=utf-8")
	c.SetHeader("Content-Disposition", "attachment; filename="+prefix+"localization."+ext)
	c.String(http.StatusOK, body)
}

func (h *Handle) attachmentJSON(c *web.Ctx, payload any) {
	c.SetHeader("Content-Disposition", "attachment; filename=localization.json")
	response.Success(c, payload)
}

type exportSlot struct {
	Path string
	Text string
}

func exportSlots(rows []l10ndto.EditorRow) []exportSlot {
	out := make([]exportSlot, 0, len(rows))
	for _, row := range rows {
		text := row.Approved
		if text == "" {
			text = row.Draft
		}
		out = append(out, exportSlot{Path: row.Path, Text: text})
	}
	return out
}

func csvCell(s string) string {
	if !strings.ContainsAny(s, ",\"\n\r") {
		return s
	}
	return "\"" + strings.ReplaceAll(s, "\"", "\"\"") + "\""
}

func derefString(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}
