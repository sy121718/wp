package i18nhttp

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"go_wp/internal/middleware/builtin"
	i18ndto "go_wp/internal/module/i18n/dto"
	i18nenums "go_wp/internal/module/i18n/enums"
	sysconfigcontract "go_wp/internal/module/sysconfig/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/i18n"
	"go_wp/pkg/logger"
	"go_wp/pkg/pagination"
	"go_wp/pkg/reqparams"
	"go_wp/pkg/view"
)

const (
	I18nPageTemplate            = "admin/system/i18n"
	I18nFormPageTemplate        = "admin/system/i18n_form.html"
	I18nFormWriteResultTemplate = "admin/partials/form_write_result.html"

	i18nEntryPageSize = 50

	i18nErrScene = "i18n"
)

// Handle 是全局词条管理的页面与写端点。
type Handle struct {
	pages i18nPageMarker

	dict sysconfigcontract.DictReader
}

type i18nPageMarker interface {
	MarkStaleForI18n(ctx context.Context) error
}

func NewHandle() *Handle { return &Handle{} }

func (h *Handle) SetPageMarker(m i18nPageMarker) { h.pages = m }

func (h *Handle) SetDictReader(r sysconfigcontract.DictReader) { h.dict = r }

func (h *Handle) markI18nStale(c *gin.Context) {
	if h == nil || h.pages == nil {
		return
	}
	if err := h.pages.MarkStaleForI18n(c.Request.Context()); err != nil {
		logger.Scene(i18nErrScene).
			With("user_id", builtin.CurrentUserID(c)).
			Error(err, "词条变更后标记站点待重建失败")
	}
}

func (h *Handle) I18nEntriesPage(c *gin.Context) {
	req, err := binding.ParseQuery[i18ndto.I18nListReq](c)
	if err != nil {
		view.FailStatus(c, http.StatusBadRequest, i18nErrScene, err)
		return
	}
	page := req.GetPage()
	filter := i18n.EntryFilter{
		Keyword:  strings.TrimSpace(req.Keyword),
		Lang:     strings.TrimSpace(req.Lang),
		Category: strings.TrimSpace(req.Category),
		Limit:    i18nEntryPageSize,
		Offset:   (page - 1) * i18nEntryPageSize,
	}
	items, total, err := i18n.ListEntries(c.Request.Context(), filter)
	if err != nil {
		view.FailStatus(c, http.StatusInternalServerError, i18nErrScene, err)
		return
	}
	// 分类下拉读失败不能假成功：忽略 err 会渲染成「没有任何分类」，
	// 用户以为词库空了。列表本身已经读出来了，但页面是整体事实，失败就整页失败。
	categories, err := i18n.Categories(c.Request.Context())
	if err != nil {
		view.FailStatus(c, http.StatusInternalServerError, i18nErrScene, err)
		return
	}
	data := &i18ndto.I18nListView{
		Entries:    items,
		Keyword:    filter.Keyword,
		LangFilter: filter.Lang,
		CatFilter:  filter.Category,
		Categories: categories,
	}

	data.LangOptions = h.langOptions(c)

	base := reqparams.FilterBaseURL("/admin/i18n", map[string]string{
		"keyword":  filter.Keyword,
		"lang":     filter.Lang,
		"category": filter.Category,
	})

	if !view.AttachPaginationView(data, "", nil, pagination.Page{
		Total: total, Page: page, Limit: i18nEntryPageSize, Base: base,
	}) {
		logger.Scene(i18nErrScene).Error(errors.New("文案词条视图缺少 Pagination 字段"), "分页事实挂载失败")
	}
	view.RenderPage(c, I18nPageTemplate, data)
}

// langOptions 读取语言字典；读不到时退回空清单（页面仍可用，新建时可手输 key 对应的语言由字典缺失可知）。
func (h *Handle) langOptions(c *gin.Context) []sysconfigcontract.DictOption {
	if h.dict == nil {
		return nil
	}
	opts, err := h.dict.ListDictOptions(c.Request.Context(), "language")
	if err != nil {
		return nil
	}
	return opts
}

// I18nEntryNewPage 渲染词条新建页：单条 key+lang 的表单，不放列表。
func (h *Handle) I18nEntryNewPage(c *gin.Context) {
	view.RenderPage(c, I18nFormPageTemplate, &i18ndto.I18nFormPageView{
		LangOptions: h.langOptions(c),
		CancelHref:  "/admin/i18n",
	})
}

// I18nEntryEditPage 渲染词条编辑页：key 与语言只读，内容可改。
func (h *Handle) I18nEntryEditPage(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	req, err := binding.ParseQuery[i18ndto.I18nEditReq](c)
	if err != nil {
		view.FailParam(c, i18nErrScene)
		return
	}
	if strings.TrimSpace(req.Key) == "" || strings.TrimSpace(req.Lang) == "" {
		view.FailStatus(c, http.StatusBadRequest, i18nErrScene, i18nenums.BadRequest())
		return
	}
	entry, err := i18n.GetEntry(c.Request.Context(), req.Key, req.Lang)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			view.FailStatus(c, http.StatusNotFound, i18nErrScene, i18nenums.BadRequest())
		} else {
			view.FailScene(c, i18nErrScene, err)
		}
		return
	}
	view.RenderPage(c, I18nFormPageTemplate, &i18ndto.I18nFormPageView{
		Entry:       entry,
		LangOptions: h.langOptions(c),
		CancelHref:  "/admin/i18n",
	})
}

// I18nEntryWrite 绑定页面表单，调用词库端口并交 Jet 输出操作结果。
func (h *Handle) I18nEntryWrite(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	req, err := binding.ParseForm[i18ndto.I18nWriteReq](c)
	if err != nil {
		view.FailStatus(c, http.StatusBadRequest, i18nErrScene, err)
		return
	}
	if err := req.Validate(); err != nil {
		view.FailStatus(c, http.StatusBadRequest, i18nErrScene, err)
		return
	}
	switch req.Action {
	case "create", "update":
		h.i18nWriteUpsert(c, *req)
	case "delete":
		h.i18nWriteDelete(c, *req)
	case "bulkDelete":
		h.i18nWriteBulkDelete(c, *req)
	}
}

func (h *Handle) i18nWriteUpsert(c *gin.Context, req i18ndto.I18nWriteReq) {
	entry := i18n.Entry{
		Key: req.Key, Lang: req.Lang, Value: req.Value,
		Category: req.Category, Remark: req.Remark, Status: 1,
	}
	var err error
	if req.Action == "update" {
		err = i18n.UpdateEntry(c.Request.Context(), entry)
	} else {
		err = i18n.SaveEntry(c.Request.Context(), entry)
	}
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			view.FailStatus(c, http.StatusNotFound, i18nErrScene, i18nenums.BadRequest())
			return
		}
		view.FailScene(c, i18nErrScene, err)
		return
	}
	h.markI18nStale(c)
	view.RenderFragment(c, I18nFormWriteResultTemplate, &view.FormWriteResultView{Next: "i18n"})
}

func (h *Handle) i18nWriteDelete(c *gin.Context, req i18ndto.I18nWriteReq) {
	if err := i18n.DeleteEntry(c.Request.Context(), req.Key, req.Lang); err != nil {
		view.FailScene(c, i18nErrScene, err)
		return
	}
	h.markI18nStale(c)
	view.Success(c)
}

// i18nWriteBulkDelete 把原始提交交给词库端口做形状/上限校验，再原子批量删除。
// 归一与形状判断都在词库层，控制器只负责把端口错误映射成页面出口。
func (h *Handle) i18nWriteBulkDelete(c *gin.Context, req i18ndto.I18nWriteReq) {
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
	if _, err := i18n.DeleteEntries(c.Request.Context(), refs); err != nil {
		view.FailScene(c, i18nErrScene, i18nBulkDeleteError(err))
		return
	}
	h.markI18nStale(c)
	// 纯成功只给公共一句提示：删除条数属明细，不进入成功消息。
	view.Success(c)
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
