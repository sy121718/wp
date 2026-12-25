package mediahttp

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	mediacontract "go_wp/internal/module/media/contract"
	mediadto "go_wp/internal/module/media/dto"
	mediaenums "go_wp/internal/module/media/enums"
	mediarender "go_wp/internal/module/media/render"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/logger"
	"go_wp/pkg/response"
	"go_wp/pkg/storage/upload"
	"go_wp/pkg/web"
)

// Handle 是媒体数据接口的控制器集合。
type Handle struct {
	svc mediacontract.MediaService
}

// NewHandle 构造媒体数据接口控制器。
func NewHandle(svc mediacontract.MediaService) *Handle {
	return &Handle{svc: svc}
}

// MediaPage 渲染媒体库后台页。
func MediaPage(c *web.Ctx) (any, error) {
	return &mediadto.MediaPageResp{
		Title: mediaenums.Heading,
		JSVer: mediaLibJsVer(),
	}, nil
}

// MediaUploadPage 渲染上传页：上传是独立动作，不与浏览列表混在同一屏。
func MediaUploadPage(c *web.Ctx) (any, error) {
	exts := upload.DefaultAllowedExtensions()
	maxBytes := upload.DefaultMaxSize()

	return &mediadto.MediaPageResp{
		Title:       mediaenums.Heading,
		JSVer:       mediaLibJsVer(),
		MaxBytes:    maxBytes,
		MaxSize:     humanSize(maxBytes),
		AllowedExts: strings.Join(exts, "、"),
		AcceptAttr:  strings.Join(exts, ","),
	}, nil
}

// humanSize 把字节数折成上传页要展示的一行人类可读上限。
func humanSize(size int64) string {
	if size <= 0 {
		return ""
	}
	const unit = 1024
	if size < unit {
		return fmt.Sprintf("%d B", size)
	}
	value := float64(size)
	for _, suffix := range []string{"KB", "MB", "GB"} {
		value /= unit
		if value < unit {
			return fmt.Sprintf("%.0f %s", value, suffix)
		}
	}
	return fmt.Sprintf("%.0f TB", value/unit)
}

// MediaEditPage 渲染单个附件的编辑页：只读事实 + 一个保存表单。
func (h *Handle) MediaEditPage(c *web.Ctx) (any, error) {
	req, err := binding.Query[mediadto.MediaEditQuery](c)
	if err != nil || req.ID == 0 {
		return nil, facing.WithStatus(mediaenums.Err(mediaenums.MsgBadRequest), http.StatusBadRequest)
	}
	ctx := c.Request().Context()

	att, derr := h.svc.Detail(ctx, &mediadto.DetailReq{ID: req.ID})
	if derr != nil {
		return nil, derr
	}

	tree, terr := h.svc.CategoryTree(ctx)
	if terr != nil {
		return nil, facing.WithStatus(terr, http.StatusInternalServerError)
	}

	extra := mediadto.ParseExtraInfo(att.ExtraInfo)
	view := &mediadto.MediaEditPageResp{
		Title: mediaenums.Heading, ID: att.ID, FileName: att.FileName, FileType: att.FileType,
		MimeType: att.MimeType, FileSize: att.FileSize, FileSizeText: humanSize(att.FileSize), URL: att.URL,
		CreateTime: att.CreateTime,
		Alt:        extra.Alt, Caption: extra.Title, Description: extra.Description,
		Categories: mediaCategoryOptions(tree, 0),
	}
	if att.CategoryID != nil {
		view.CategoryID = *att.CategoryID
	}

	return view, nil
}

// mediaCategoryOptions 把分类树摊平成下拉项，层级作为事实交给模板。
func mediaCategoryOptions(nodes []mediadto.CategoryTreeNode, depth int) []mediadto.MediaCategoryOption {
	out := make([]mediadto.MediaCategoryOption, 0, len(nodes))
	for _, n := range nodes {
		out = append(out, mediadto.MediaCategoryOption{ID: n.ID, Name: n.CategoryName, Depth: depth})
		out = append(out, mediaCategoryOptions(n.Children, depth+1)...)
	}
	return out
}

// MediaEditSave 是媒体编辑页的标准表单写：只改名称 / 分类 / 文案字段。
func (h *Handle) MediaEditSave(c *web.Ctx) error {
	form, err := binding.Form[mediadto.MediaEditForm](c)
	if err != nil {
		return facing.WithStatus(mediaenums.Err(mediaenums.MsgBadRequest), http.StatusBadRequest)
	}

	fileName := strings.TrimSpace(form.FileName)
	categoryID := form.CategoryID
	alt, title, description := form.Alt, form.Title, form.Description
	ctx := c.Request().Context()

	uerr := h.svc.UpdateAttachment(ctx, &mediadto.AttachmentUpdateReq{
		ID: form.ID, FileName: &fileName, CategoryID: &categoryID,
		Alt: &alt, Title: &title, Description: &description,
	})
	if uerr != nil {
		return uerr
	}

	return nil
}

// MediaEditDelete 是编辑页的删除动作：页面写请求走表单绑定与 Action 出口，
// 删除成功后由发起模板声明回到列表。
func (h *Handle) MediaEditDelete(c *web.Ctx) error {
	form, err := binding.Form[mediadto.DeleteReq](c)
	if err != nil {
		return facing.WithStatus(mediaenums.Err(mediaenums.MsgBadRequest), http.StatusBadRequest)
	}

	ctx := c.Request().Context()

	derr := h.svc.Delete(ctx, &mediadto.DeleteReq{ID: form.ID})
	if derr != nil {
		return derr
	}

	return nil
}

// mediaLibJsVer 用媒体脚本的修改时间作为版本戳，提示浏览器刷新缓存。
func mediaLibJsVer() string {
	latest := int64(0)
	for _, name := range []string{"media-lib.js", "media-admin.js"} {
		if fi, err := os.Stat(filepath.Join("internal", "templates", "static", "js", name)); err == nil && fi.ModTime().Unix() > latest {
			latest = fi.ModTime().Unix()
		}
	}
	if latest > 0 {
		return strconv.FormatInt(latest, 10)
	}
	return "0"
}

// 上传与替换共用请求体上限，其他绑定错误沿用各端点的参数错误。
func multipartError(err error, invalidKey string) error {
	var limit *http.MaxBytesError
	if errors.As(err, &limit) {
		return mediaenums.Err(mediaenums.ErrUploadTooLarge)
	}
	return mediaenums.Err(invalidKey)
}

func (h *Handle) Upload(c *web.Ctx) (web.Result, error) {
	var form mediadto.UploadReq
	if err := c.FormMultipart(&form); err != nil {
		return nil, multipartError(err, mediaenums.ErrUploadEmpty)
	}
	if form.File == nil {
		return nil, mediaenums.Err(mediaenums.ErrUploadEmpty)
	}
	att, err := h.svc.Upload(c.Request().Context(), form.File, form.CategoryIDValue())
	if err != nil {
		return nil, err
	}
	return web.OKMsg(mediaenums.MsgSuccess, att), nil
}

func (h *Handle) List(c *web.Ctx) (any, error) {
	req, err := binding.Query[mediadto.ListReq](c)
	if err != nil {
		return nil, err
	}

	ctx := c.Request().Context()

	resp, err := h.svc.List(ctx, req)
	if err != nil {
		return nil, err
	}

	return resp, nil
}

func (h *Handle) Detail(c *web.Ctx) (any, error) {
	req, err := binding.Query[mediadto.DetailReq](c)
	if err != nil {
		return nil, err
	}

	ctx := c.Request().Context()

	att, err := h.svc.Detail(ctx, req)
	if err != nil {
		return nil, err
	}

	return att, nil
}

func (h *Handle) Delete(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[mediadto.DeleteReq](c)
	if err != nil {
		return nil, err
	}

	if err := h.svc.Delete(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.OKMsg(mediaenums.MsgSuccess, nil), nil
}

func (h *Handle) Replace(c *web.Ctx) (web.Result, error) {
	var form mediadto.ReplaceReq
	if err := c.FormMultipart(&form); err != nil {
		return nil, multipartError(err, mediaenums.MsgBadRequest)
	}
	if form.ID == 0 {
		return nil, mediaenums.Err(mediaenums.MsgBadRequest)
	}
	if form.File == nil {
		return nil, mediaenums.Err(mediaenums.ErrUploadEmpty)
	}
	att, err := h.svc.Replace(c.Request().Context(), form.ID, form.File)
	if err != nil {
		return nil, err
	}
	return web.OKMsg(mediaenums.MsgSuccess, att), nil
}

func (h *Handle) References(c *web.Ctx) (any, error) {
	query, err := binding.Query[mediadto.ReferencesQuery](c)
	if err != nil {
		return nil, mediaenums.Err(mediaenums.MsgBadRequest)
	}

	ctx := c.Request().Context()

	refs, err := h.svc.References(ctx, query.ID)
	if err != nil {
		return nil, err
	}

	return refs, nil
}

func (h *Handle) CategoryTree(c *web.Ctx) (any, error) {
	ctx := c.Request().Context()

	tree, err := h.svc.CategoryTree(ctx)
	if err != nil {
		return nil, facing.WithStatus(err, http.StatusInternalServerError)
	}

	return tree, nil
}

func (h *Handle) CategoryCreate(c *web.Ctx) (any, error) {
	req, err := binding.JSON[mediadto.CategoryCreateReq](c)
	if err != nil {
		return nil, err
	}

	ctx := c.Request().Context()

	res, err := h.svc.CreateCategory(ctx, req)
	if err != nil {
		return nil, err
	}

	return res, nil
}

func (h *Handle) CategoryUpdate(c *web.Ctx) (any, error) {
	req, err := binding.JSON[mediadto.CategoryUpdateReq](c)
	if err != nil {
		return nil, err
	}

	ctx := c.Request().Context()

	err = h.svc.UpdateCategory(ctx, req)
	if err != nil {
		return nil, err
	}

	return nil, nil
}

func (h *Handle) CategoryDelete(c *web.Ctx) (any, error) {
	req, err := binding.JSON[mediadto.CategoryDeleteReq](c)
	if err != nil {
		return nil, err
	}

	ctx := c.Request().Context()

	err = h.svc.DeleteCategory(ctx, req)
	if err != nil {
		return nil, err
	}

	return nil, nil
}

func (h *Handle) UpdateAttachment(c *web.Ctx) (any, error) {
	req, err := binding.JSON[mediadto.AttachmentUpdateReq](c)
	if err != nil {
		return nil, err
	}

	ctx := c.Request().Context()

	err = h.svc.UpdateAttachment(ctx, req)
	if err != nil {
		return nil, err
	}

	return nil, nil
}

func (h *Handle) GenerateVariants(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[mediadto.VariantsGenerateReq](c)
	if err != nil {
		return nil, err
	}
	variants, err := h.svc.GenerateVariants(c.Request().Context(), req.ID)
	if err != nil {
		return nil, err
	}
	return web.OKMsg(mediaenums.MsgSuccess, variants), nil
}

func (h *Handle) Download(c *web.Ctx) (web.Result, error) {
	query, err := binding.Query[mediadto.DownloadQuery](c)
	if err != nil {
		return nil, mediaenums.Err(mediaenums.MsgBadRequest)
	}

	plan, err := h.svc.BuildDownloadPlan(c.Request().Context(), query.ID, response.RequestLanguage(c))
	if err != nil {
		return nil, err
	}
	writeZipResponse(c, plan)
	return nil, response.ErrHandled
}

func (h *Handle) DownloadBatch(c *web.Ctx) (web.Result, error) {
	query, err := binding.Query[mediadto.DownloadBatchQuery](c)
	if err != nil {
		return nil, mediaenums.Err(mediaenums.ErrDownloadEmpty)
	}
	ids := parseIDList(query.IDs)
	if len(ids) == 0 {
		return nil, mediaenums.Err(mediaenums.ErrDownloadEmpty)
	}
	plan, err := h.svc.BuildBatchDownloadPlan(c.Request().Context(), ids, response.RequestLanguage(c))
	if err != nil {
		return nil, err
	}
	writeZipResponse(c, plan)
	return nil, response.ErrHandled
}

// parseIDList 解析逗号分隔的附件 id，非法段与 0 值静默跳过。
func parseIDList(raw string) []uint64 {
	var ids []uint64
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		id, err := strconv.ParseUint(part, 10, 64)
		if err != nil || id == 0 {
			continue
		}
		ids = append(ids, id)
	}
	return ids
}

func writeZipResponse(c *web.Ctx, plan *mediadto.DownloadPlan) {

	ascii := sanitizeAsciiFilename(plan.FileName)
	c.SetHeader("Content-Type", "application/zip")
	c.SetHeader("X-Content-Type-Options", "nosniff")
	c.SetHeader("Content-Disposition", fmt.Sprintf("attachment; filename=%q; filename*=UTF-8''%s",
		collapseFilename(ascii), url.PathEscape(plan.FileName)))

	zw := zip.NewWriter(c.Writer())
	for _, entry := range plan.Entries {
		fh := &zip.FileHeader{
			Name:     entry.Name,
			Method:   zip.Deflate,
			Modified: time.Now(),
		}
		w, err := zw.CreateHeader(fh)
		if err != nil {
			logger.Scene("media").With("entry", entry.Name).Error(err, "创建 ZIP 条目失败")
			_ = c.AddError(err)
			return
		}
		if entry.Content != "" {
			if _, err := io.WriteString(w, entry.Content); err != nil {
				logger.Scene("media").With("entry", entry.Name).Error(err, "写入 ZIP 条目内容失败")
				_ = c.AddError(err)
				return
			}
			continue
		}
		f, err := os.Open(entry.Path)
		if err != nil {
			text, renderErr := (mediarender.Renderer{}).PackageReadFailedText(entry.Name, response.RequestLanguage(c))
			if renderErr != nil {
				logger.Scene("media").With("entry", entry.Name).Error(renderErr, "生成 ZIP 读取失败说明失败")
				_ = c.AddError(renderErr)
				return
			}
			if _, err := io.WriteString(w, text); err != nil {
				logger.Scene("media").With("entry", entry.Name).Error(err, "写入 ZIP 读取失败说明失败")
				_ = c.AddError(err)
				return
			}
			continue
		}
		_, err = io.Copy(w, f)
		_ = f.Close()
		if err != nil {
			logger.Scene("media").With("entry", entry.Name).Error(err, "写入 ZIP 文件流失败")
			_ = c.AddError(err)
			return
		}
	}
	if err := zw.Close(); err != nil {
		logger.Scene("media").Error(err, "关闭 ZIP 输出流失败")
		_ = c.AddError(err)
	}
}

func sanitizeAsciiFilename(name string) string {
	var b strings.Builder
	for _, r := range name {
		if r < 0x20 || r > 0x7e {
			b.WriteRune('_')
			continue
		}
		if r == '"' || r == '\\' {
			b.WriteRune('_')
			continue
		}
		b.WriteRune(r)
	}
	out := strings.TrimSpace(b.String())
	if out == "" {
		return "media_package.zip"
	}
	return out
}

func collapseFilename(name string) string {
	if len(name) <= 120 {
		return name
	}
	ext := name[len(name)-intMin(20, len(name)):]
	return name[:100] + "..." + ext
}

func intMin(a, b int) int {
	if a < b {
		return a
	}
	return b
}
