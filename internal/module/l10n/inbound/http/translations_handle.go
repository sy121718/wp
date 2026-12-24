package l10nhttp

import (
	"context"
	"net/http"
	"sort"
	"strings"

	l10ncontract "go_wp/internal/module/l10n/contract"
	l10ndto "go_wp/internal/module/l10n/dto"
	l10nenums "go_wp/internal/module/l10n/enums"
	l10nservice "go_wp/internal/module/l10n/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/i18n"
	"go_wp/pkg/l10n"
	"go_wp/pkg/response"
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
func (h *Handle) TranslationsPage(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[l10ndto.ListReq](c)
	if err != nil {
		return nil, facing.WithStatus(err, http.StatusBadRequest)
	}
	data, err := h.listData(c, *req)
	if err != nil {
		return nil, facing.WithStatus(err, response.ErrorStatus(err))
	}
	return c.View(TranslationsListTemplate, data), nil
}

// TranslationsListJSON 是列表的数据出口（MCP/外部消费者）。
func (h *Handle) TranslationsListJSON(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[l10ndto.ListReq](c)
	if err != nil {
		return nil, facing.WithStatus(err, http.StatusBadRequest)
	}
	data, err := h.listData(c, *req)
	if err != nil {
		return nil, facing.WithStatus(err, response.ErrorStatus(err))
	}
	return web.OK(data), nil
}

// TranslationsEditorPage 渲染某实体某语种的槽位对照工作台。
func (h *Handle) TranslationsEditorPage(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[l10ndto.ListReq](c)
	if err != nil {
		return nil, facing.WithStatus(err, http.StatusBadRequest)
	}
	if strings.TrimSpace(req.ProjectID) == "" || strings.TrimSpace(req.EntityType) == "" || strings.TrimSpace(req.EntityID) == "" {
		return nil, facing.WithStatus(l10nenums.Err(l10nenums.ErrInvalidParam), http.StatusBadRequest)
	}
	data, err := h.editorData(c, *req)
	if err != nil {
		return nil, facing.WithStatus(err, response.ErrorStatus(err))
	}
	return c.View(TranslationsEditorTemplate, data), nil
}

// TranslationsSlotList 是工作台的局部片段出口（保存后原地刷新）。
func (h *Handle) TranslationsSlotList(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[l10ndto.ListReq](c)
	if err != nil {
		return nil, facing.WithStatus(err, http.StatusBadRequest)
	}
	if strings.TrimSpace(req.ProjectID) == "" || strings.TrimSpace(req.EntityType) == "" || strings.TrimSpace(req.EntityID) == "" {
		return nil, facing.WithStatus(l10nenums.Err(l10nenums.ErrInvalidParam), http.StatusBadRequest)
	}
	data, err := h.editorData(c, *req)
	if err != nil {
		return nil, facing.WithStatus(err, response.ErrorStatus(err))
	}
	return c.Fragment(TranslationsSlotsTemplate, data), nil
}

// TranslationsWrite 是槽位写入口：mode=draft 存草稿，mode=approve 存并审核生效，
// action=clear 回退主语言，action=tm 套用翻译记忆。全部走同一份写入服务。
func (h *Handle) TranslationsWrite(c *web.Ctx) (web.Result, error) {
	c.SetHeader("Cache-Control", "no-store")
	req, err := binding.Form[l10ndto.SlotReq](c)
	if err != nil {
		return nil, facing.WithStatus(err, http.StatusBadRequest)
	}
	return h.writeSlot(c, *req)
}

// TranslationsBatchWrite 是一整屏槽位的批量落定入口：mode=draft 只存草稿，
// mode=approve 存草稿并生效；成功后重渲染整块槽位区。
func (h *Handle) TranslationsBatchWrite(c *web.Ctx) (web.Result, error) {
	c.SetHeader("Cache-Control", "no-store")
	req, err := binding.Form[l10ndto.BatchSaveReq](c)
	if err != nil {
		return nil, facing.WithStatus(err, http.StatusBadRequest)
	}
	return h.writeBatch(c, *req)
}

// writeBatch 落整屏槽位并回刷槽位区：业务聚合在 service，控制器只做接线。
func (h *Handle) writeBatch(c *web.Ctx, req l10ndto.BatchSaveReq) (web.Result, error) {
	req.Normalize()
	ctx := c.Request().Context()
	if _, err := h.svc.SaveBatch(ctx, &req); err != nil {
		return nil, facing.WithStatus(err, response.ErrorStatus(err))
	}
	data, err := h.editorData(c, l10ndto.ListReq{
		ProjectID: req.ProjectID, EntityType: req.EntityType, EntityID: req.EntityID,
		Lang: req.Lang, Limit: 200,
	})
	if err != nil {
		return nil, facing.WithStatus(err, response.ErrorStatus(err))
	}
	return c.Fragment(TranslationsSlotsTemplate, data), nil
}

// writeSlot 落一次槽位写入并回刷整块槽位区。
func (h *Handle) writeSlot(c *web.Ctx, req l10ndto.SlotReq) (web.Result, error) {
	if err := h.applySlot(c, req); err != nil {
		return nil, facing.WithStatus(err, response.ErrorStatus(err))
	}
	data, err := h.editorData(c, listReqOf(req))
	if err != nil {
		return nil, facing.WithStatus(err, response.ErrorStatus(err))
	}
	return c.Fragment(TranslationsSlotsTemplate, data), nil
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
func (h *Handle) TranslationsExport(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[l10ndto.ListReq](c)
	if err != nil {
		return nil, facing.WithStatus(err, http.StatusBadRequest)
	}
	return nil, h.writeExport(c, *req)
}

func (h *Handle) writeExport(c *web.Ctx, req l10ndto.ListReq) error {
	if strings.TrimSpace(req.ProjectID) == "" || strings.TrimSpace(req.EntityType) == "" || strings.TrimSpace(req.EntityID) == "" {
		return facing.WithStatus(l10nenums.Err(l10nenums.ErrInvalidParam), http.StatusBadRequest)
	}
	data, err := h.editorData(c, req)
	if err != nil {
		return facing.WithStatus(err, response.ErrorStatus(err))
	}
	if strings.EqualFold(strings.TrimSpace(req.Format), "csv") {
		h.attachment(c, "localization-", "csv", exportCSV(data))
		return nil
	}
	h.attachmentJSON(c, map[string]any{
		"entityType": data.EntityType, "entityId": data.EntityID, "lang": data.Lang,
		"slots": exportSlots(data.Rows),
	})
	return nil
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
func (h *Handle) TranslationsImport(c *web.Ctx) (web.Result, error) {
	c.SetHeader("Cache-Control", "no-store")
	req, err := binding.Form[l10ndto.ImportReq](c)
	if err != nil {
		return nil, facing.WithStatus(err, http.StatusBadRequest)
	}
	return h.writeImport(c, *req)
}

func (h *Handle) writeImport(c *web.Ctx, req l10ndto.ImportReq) (web.Result, error) {
	pairs, err := parseImport(strings.TrimSpace(req.Format), req.Payload)
	if err != nil {
		return nil, facing.WithStatus(err, http.StatusBadRequest)
	}
	written, err := h.saveImportedSlots(c, req, pairs)
	if err != nil {
		return nil, facing.WithStatus(err, response.ErrorStatus(err))
	}
	return c.Fragment("admin/l10n/components/import_result.html", l10ndto.ImportResult{Count: written}), nil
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
			Text: pair.Text, Engine: l10n.EngineImport, AllowOverwrite: true,
		})
	}
	return h.svc.SaveDrafts(c.Request().Context(), ins)
}

func (h *Handle) listData(c *web.Ctx, req l10ndto.ListReq) (l10ndto.ListPageView, error) {
	ctx := c.Request().Context()
	syncs := mergeL10nSyncValues(req.Sync, req.Syncs)
	out := l10ndto.ListPageView{
		ProjectID: req.ProjectID, EntityType: req.EntityType, Lang: req.Lang,
		Keyword: req.Keyword, Sync: strings.Join(syncs, ","), Syncs: syncs, Draft: req.Draft,
		ReqPath: c.Request().URL.RequestURI(),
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
	defaultLang := h.defaultLangOf(ctx, out.ProjectID)
	langs, err := h.langOptions(ctx, out.ProjectID)
	if err != nil {
		return out, err
	}
	out.Langs = langs
	if out.Lang == "" {
		out.Lang = pickDefaultTargetLang(langs, defaultLang)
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
	// 页面已回填工程 / 类型 / 语种默认值，查询串其余筛选与分页原样交给 service。
	req.ProjectID, req.EntityType, req.Lang = out.ProjectID, out.EntityType, out.Lang
	res, err := h.svc.ListEntities(ctx, req)
	if err != nil {
		return out, err
	}
	out.Rows = res.Items
	out.Total = res.Total
	out.Page = res.Page
	out.Limit = res.Limit
	out.Pagination = res.PageFacts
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

func (h *Handle) editorData(c *web.Ctx, req l10ndto.ListReq) (l10ndto.EditorPageView, error) {
	ctx := c.Request().Context()
	defaultLang := h.defaultLangOf(ctx, req.ProjectID)
	out := l10ndto.EditorPageView{
		ProjectID: req.ProjectID, EntityType: req.EntityType,
		DefaultLang: defaultLang, Lang: req.Lang,
	}
	langs, err := h.langOptions(ctx, req.ProjectID)
	if err != nil {
		return out, err
	}
	out.Langs = langs
	if out.Lang == "" {
		out.Lang = pickDefaultTargetLang(langs, defaultLang)
	}
	if req.EntityType == "" {
		return out, nil
	}
	detail, err := h.svc.EntityDetailOf(ctx, req.ProjectID, req.EntityType, req.EntityID, out.Lang)
	if err != nil {
		return out, err
	}
	out.EntityID = detail.EntityID
	out.EntityKind = detail.EntityKind
	out.Lang = detail.Lang
	out.Title = firstNonEmptyStr(detail.Title, detail.EntityID)
	out.TypeKey, out.TypeFallb = entityTypeLabelOf(req.EntityType)
	out.Path = detail.Path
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

// entityTypeLabelOf 把实体类型翻成中文名：编辑页标题不该出现 article_category 这种机器名。
func entityTypeLabelOf(entityType string) (key, fallback string) {
	switch entityType {
	case "article":
		return "l10nEntArticle", "文章"
	case "article_category":
		return "l10nEntArtCat", "文章分类"
	case "product":
		return "l10nEntProduct", "商品"
	case "category":
		return "l10nTypeCat", "商品分类"
	case "page":
		return "l10nEntPage", "页面"
	case "block":
		return "l10nEntBlock", "区块"
	case "collection":
		return "l10nEntCollect", "集合"
	case "navigation":
		return "l10nTypeNav", "导航"
	default:
		return "", entityType
	}
}

// firstNonEmptyStr 交第一个非空串，用于标题兜底。
func firstNonEmptyStr(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func (h *Handle) projectOptions(ctx context.Context) ([]l10ncontract.ProjectOption, error) {
	if h.projects == nil {
		return nil, nil
	}
	return h.projects(ctx)
}

// defaultLangOf 优先返回工程主语言；工程未配置主语言时回退系统默认语言。
func (h *Handle) defaultLangOf(ctx context.Context, projectID string) string {
	if h.svc != nil && strings.TrimSpace(projectID) != "" {
		if _, def := h.svc.LocalesOf(ctx, projectID); strings.TrimSpace(def) != "" {
			return strings.TrimSpace(def)
		}
	}
	return i18n.GetDefaultLang()
}

// pickDefaultTargetLang 选出首个非主语言作为默认目标语种；只有主语言时退回首个可用语种。
func pickDefaultTargetLang(langs []string, defaultLang string) string {
	if len(langs) == 0 {
		return ""
	}
	def := strings.TrimSpace(defaultLang)
	for _, l := range langs {
		if !strings.EqualFold(strings.TrimSpace(l), def) {
			return l
		}
	}
	return langs[0]
}

func (h *Handle) langOptions(ctx context.Context, projectID string) ([]string, error) {
	defaultLang := h.defaultLangOf(ctx, projectID)
	// 主语言先进 seen 并排在首位，否则合并工程语言时会重复或错位。
	seen := map[string]bool{defaultLang: true}
	out := []string{defaultLang}
	appendLang := func(lang string) {
		lang = strings.TrimSpace(lang)
		if lang == "" || seen[lang] {
			return
		}
		seen[lang] = true
		out = append(out, lang)
	}
	if h.svc != nil && strings.TrimSpace(projectID) != "" {
		if svcLangs, _ := h.svc.LocalesOf(ctx, projectID); len(svcLangs) > 0 {
			for _, lang := range svcLangs {
				appendLang(lang)
			}
		}
	}
	if h.langs == nil || strings.TrimSpace(projectID) == "" {
		return withAvailableLangs(out, seen), nil
	}
	langs, err := h.langs(ctx, projectID)
	if err != nil {
		return nil, err
	}
	for _, lang := range langs {
		appendLang(lang)
	}
	return withAvailableLangs(out, seen), nil
}

// withAvailableLangs 在工程只配出一种语言（或完全没配）时补上系统可用语言，
// 保证翻译中心始终有第二个语种可切 —— 只有默认语言时这一页没有任何可译目标。
func withAvailableLangs(out []string, seen map[string]bool) []string {
	if len(out) > 1 {
		return out
	}
	for _, lang := range i18n.AvailableLangs() {
		lang = strings.TrimSpace(lang)
		if lang == "" || seen[lang] {
			continue
		}
		seen[lang] = true
		out = append(out, lang)
	}
	return out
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

func (h *Handle) attachment(c *web.Ctx, prefix, ext, body string) {
	c.SetHeader("Content-Type", "text/csv; charset=utf-8")
	c.SetHeader("Content-Disposition", "attachment; filename="+prefix+"localization."+ext)
	c.String(http.StatusOK, body)
}

func (h *Handle) attachmentJSON(c *web.Ctx, payload any) {
	c.SetHeader("Content-Disposition", "attachment; filename=localization.json")
	c.JSON(http.StatusOK, payload)
}

type exportSlot struct {
	Path string `json:"path"`
	Text string `json:"text"`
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

// mergeL10nSyncValues 按逗号拆分 CSV 多值筛选（与 service 的 normalizeSyncFilters 同协议），
// 不属于 utils.MergeTrimmed 的单位/多值切片语义，保留独立实现。
func mergeL10nSyncValues(single string, many []string) []string {
	seen := make(map[string]struct{}, len(many)+1)
	out := make([]string, 0, len(many)+1)
	appendCSV := func(raw string) {
		for _, part := range strings.Split(raw, ",") {
			v := strings.TrimSpace(part)
			if v == "" {
				continue
			}
			if _, ok := seen[v]; ok {
				continue
			}
			seen[v] = struct{}{}
			out = append(out, v)
		}
	}
	appendCSV(single)
	for _, v := range many {
		appendCSV(v)
	}
	return out
}
