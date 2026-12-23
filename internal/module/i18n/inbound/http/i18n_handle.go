package i18nhttp

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"go_wp/pkg/web"

	"go_wp/internal/middleware/builtin"
	i18ndto "go_wp/internal/module/i18n/dto"
	i18nenums "go_wp/internal/module/i18n/enums"
	sysconfigcontract "go_wp/internal/module/sysconfig/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/i18n"
	"go_wp/pkg/logger"
	"go_wp/pkg/view"
)

const (
	I18nPageTemplate     = "admin/system/i18n"
	I18nFormPageTemplate = "admin/system/i18n_form.html"
	i18nEntryPageSize    = 50

	i18nErrScene = "i18n"
)

// Handle 是全局词条管理的页面与写端点。
type Handle struct {
	pages i18nPageMarker

	dict sysconfigcontract.DictReader
}

type i18nPageMarker interface {
	MarkStaleForI18n(ctx context.Context) error

	// MarkStaleForI18nKeys 按命中的词条 key 精准失效（逐 key 依赖，见 docs/i18n-l10n-upgrade.md §2）。
	MarkStaleForI18nKeys(ctx context.Context, keys []string) error
}

func NewHandle() *Handle { return &Handle{} }

func NewHandleWithDeps(pages i18nPageMarker, dict sysconfigcontract.DictReader) *Handle {
	return &Handle{pages: pages, dict: dict}
}

// markI18nStale 只失效真正引用过这些 key 的页面；空 key 集合不动任何页面。
func (h *Handle) markI18nStale(c *web.Ctx, keys ...string) {
	if h == nil || h.pages == nil || len(keys) == 0 {
		return
	}
	if err := h.pages.MarkStaleForI18nKeys(c.Request().Context(), keys); err != nil {
		logger.Scene(i18nErrScene).
			With("user_id", builtin.CurrentUserID(c)).
			Error(err, "词条变更后标记站点待重建失败")
	}
}

// I18nEntriesPage 渲染按 key 聚合的多语言对照视图。
func (h *Handle) I18nEntriesPage(c *web.Ctx) {
	req, err := binding.ParseQuery[i18ndto.I18nListReq](c)
	if err != nil {
		view.FailStatus(c, http.StatusBadRequest, i18nErrScene, err)
		return
	}
	ctx := c.Request().Context()
	opts := h.langOptions(ctx)
	langs := h.langCodes(ctx, opts)
	// 聚合结果与两个筛选维度同源：维度读失败按整页失败处理，不渲染成「词库空了」。
	facts, err := i18n.ListKeyPageFacts(ctx, req.KeyFilter(i18nEntryPageSize), langs)
	if err != nil {
		view.FailStatus(c, http.StatusInternalServerError, i18nErrScene, err)
		return
	}
	view.RenderPage(c, I18nPageTemplate, i18ndto.BuildListView(req, facts, langs, opts))
}

// langCodes 决定对照视图的语言列顺序：出厂两种语言在前，再补齐 UI 已启用及词库中实际存在译文的语种。
func (h *Handle) langCodes(ctx context.Context, opts []sysconfigcontract.DictOption) []string {
	out := make([]string, 0, 4)
	seen := make(map[string]bool, 4)
	add := func(code string) {
		code = strings.TrimSpace(code)
		if code == "" || seen[code] {
			return
		}
		seen[code] = true
		out = append(out, code)
	}
	add(i18n.LangZhCN)
	add(i18n.LangEnUS)
	for _, o := range opts {
		if o.UIAvailable {
			add(o.Code)
		}
	}
	if existing, err := i18n.ActiveLangs(ctx); err == nil {
		for _, code := range existing {
			add(code)
		}
	}
	return out
}

// langOptions 读取语言字典；读不到时退回空清单（页面仍可用，新建时可手输 key 对应的语言由字典缺失可知）。
func (h *Handle) langOptions(ctx context.Context) []sysconfigcontract.DictOption {
	if h.dict == nil {
		return nil
	}
	opts, err := h.dict.ListDictOptions(ctx, "language")
	if err != nil {
		return nil
	}
	return opts
}

// I18nEntryNewPage 渲染词条新建页：单条 key+lang 的表单，不放列表。
func (h *Handle) I18nEntryNewPage(c *web.Ctx) {
	view.RenderPage(c, I18nFormPageTemplate, &i18ndto.I18nFormPageView{
		LangOptions: h.langOptions(c),
	})
}

// I18nEntryEditPage 渲染词条编辑页：key 与语言只读，内容可改。
func (h *Handle) I18nEntryEditPage(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	req, err := binding.ParseQuery[i18ndto.I18nEditReq](c)
	if err != nil {
		view.FailParam(c, i18nErrScene)
		return
	}
	if strings.TrimSpace(req.Key) == "" || strings.TrimSpace(req.Lang) == "" {
		view.FailStatus(c, http.StatusBadRequest, i18nErrScene, i18nenums.BadRequest())
		return
	}
	entry, err := i18n.GetEntry(c.Request().Context(), req.Key, req.Lang)
	if err != nil {
		if errors.Is(err, i18n.ErrEntryNotFound) {
			view.FailStatus(c, http.StatusNotFound, i18nErrScene, i18nenums.BadRequest())
		} else {
			view.FailScene(c, i18nErrScene, err)
		}
		return
	}
	view.RenderPage(c, I18nFormPageTemplate, &i18ndto.I18nFormPageView{
		Entry:       entry,
		LangOptions: h.langOptions(c),
	})
}

// i18nWriteActions 是表单 action 到写分支的唯一分发表。
//
// 放在包级而不是 handler 里的 switch：控制器只做「绑定 → 分发 → 出口」，
// 新增一个 action 只改这张表（判据见 AGENTS.md 分层表）。
var i18nWriteActions = map[string]func(*Handle, *web.Ctx, i18ndto.I18nWriteReq){
	"create":         (*Handle).i18nWriteUpsert,
	"update":         (*Handle).i18nWriteUpsert,
	"delete":         (*Handle).i18nWriteDelete,
	"bulkDelete":     (*Handle).i18nWriteBulkDelete,
	"restoreDefault": (*Handle).i18nWriteRestoreDefault,
}

// I18nEntryWrite 绑定页面表单，调用词库端口并交 Jet 输出操作结果。
func (h *Handle) I18nEntryWrite(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	req, err := binding.ParseForm[i18ndto.I18nWriteReq](c)
	if err != nil {
		view.FailStatus(c, http.StatusBadRequest, i18nErrScene, err)
		return
	}
	if err := req.Validate(); err != nil {
		view.FailStatus(c, http.StatusBadRequest, i18nErrScene, err)
		return
	}
	if write := i18nWriteActions[req.Action]; write != nil {
		write(h, c, *req)
	}
}

// isI18nEntryNotFound 兼容 pkg/i18n.UpdateEntry / RestoreDefault 直接返回 gorm.ErrRecordNotFound 的现状
// （不在此层直接 import gorm；根因需在 pkg/i18n/admin.go 中统一返回 i18n.ErrEntryNotFound）。
func isI18nEntryNotFound(err error) bool {
	if err == nil {
		return false
	}
	return errors.Is(err, i18n.ErrEntryNotFound) || strings.EqualFold(strings.TrimSpace(err.Error()), "record not found")
}

func (h *Handle) i18nWriteUpsert(c *web.Ctx, req i18ndto.I18nWriteReq) {
	entry := i18n.Entry{
		Key: req.Key, Lang: req.Lang, Value: req.Value,
		Category: req.Category, Remark: req.Remark, Status: 1,
	}
	var err error
	if req.Action == "update" {
		err = i18n.UpdateEntry(c.Request().Context(), entry)
	} else {
		err = i18n.SaveEntry(c.Request().Context(), entry)
	}
	if err != nil {
		if isI18nEntryNotFound(err) {
			view.FailStatus(c, http.StatusNotFound, i18nErrScene, i18nenums.BadRequest())
			return
		}
		view.FailScene(c, i18nErrScene, err)
		return
	}
	h.markI18nStale(c, req.Key)
	view.Success(c)
}

// i18nWriteRestoreDefault 把运营改过的译文恢复成内嵌种子出厂值。
func (h *Handle) i18nWriteRestoreDefault(c *web.Ctx, req i18ndto.I18nWriteReq) {
	if _, err := i18n.RestoreDefault(c.Request().Context(), req.Key, req.Lang); err != nil {
		switch {
		case errors.Is(err, i18n.ErrI18nDefaultMissing):
			view.FailStatus(c, http.StatusBadRequest, i18nErrScene, i18nenums.BadRequest())
		case isI18nEntryNotFound(err):
			view.FailStatus(c, http.StatusNotFound, i18nErrScene, i18nenums.BadRequest())
		default:
			view.FailScene(c, i18nErrScene, err)
		}
		return
	}
	h.markI18nStale(c, req.Key)
	view.Success(c)
}

func (h *Handle) i18nWriteDelete(c *web.Ctx, req i18ndto.I18nWriteReq) {
	if err := i18n.DeleteEntry(c.Request().Context(), req.Key, req.Lang); err != nil {
		view.FailScene(c, i18nErrScene, err)
		return
	}
	h.markI18nStale(c, req.Key)
	view.Success(c)
}

// i18nWriteBulkDelete 把原始提交交给词库端口做形状/上限校验，再原子批量删除。
// 归一与形状判断都在词库层，控制器只负责把端口错误映射成页面出口。
func (h *Handle) i18nWriteBulkDelete(c *web.Ctx, req i18ndto.I18nWriteReq) {
	refs, err := i18n.ParseEntryRefs(req.IDs)
	if err != nil {
		switch {
		case errors.Is(err, i18n.ErrEntryRefShape):
			// 只给一句参数错误：坏标识本身不回显进响应。
			view.FailStatus(c, http.StatusBadRequest, i18nErrScene, i18nenums.BadRequest())
		case errors.Is(err, i18n.ErrI18nSelectionEmpty):
			view.FailScene(c, i18nErrScene, i18nenums.Err(i18nenums.ErrI18nSelectionEmpty))
		default:
			view.FailScene(c, i18nErrScene, err)
		}
		return
	}
	if _, err := i18n.DeleteEntries(c.Request().Context(), refs); err != nil {
		view.FailScene(c, i18nErrScene, i18nBulkDeleteError(err))
		return
	}
	h.markI18nStale(c, entryRefKeys(refs)...)
	// 纯成功只给公共一句提示：删除条数属明细，不进入成功消息。
	view.Success(c)
}

// entryRefKeys 取出去重后的待失效词条 key（同一 key 的多语言删除只失效一次）。
func entryRefKeys(refs []i18n.EntryRef) []string {
	seen := make(map[string]bool, len(refs))
	keys := make([]string, 0, len(refs))
	for _, r := range refs {
		if r.Key == "" || seen[r.Key] {
			continue
		}
		seen[r.Key] = true
		keys = append(keys, r.Key)
	}
	return keys
}

// i18nBulkDeleteError 把词库层的缺失事实映射为模块错误声明。
func i18nBulkDeleteError(err error) error {
	var missing *i18n.MissingEntriesError
	if errors.As(err, &missing) {
		refs := make([]i18nenums.I18nEntryRef, 0, len(missing.Items))
		for _, m := range missing.Items {
			refs = append(refs, i18nenums.I18nEntryRef{Key: m.Key, Lang: m.Lang})
		}
		return i18nenums.MissingI18nEntries(refs)
	}
	if errors.Is(err, i18n.ErrI18nSelectionEmpty) {
		return i18nenums.Err(i18nenums.ErrI18nSelectionEmpty)
	}
	return err
}
