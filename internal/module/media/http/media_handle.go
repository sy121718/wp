package mediahttp

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	mediadto "go_wp/internal/module/media/dto"
	mediaenums "go_wp/internal/module/media/enums"
	mediarender "go_wp/internal/module/media/render"
	mediaservice "go_wp/internal/module/media/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/logger"
	"go_wp/pkg/response"
	"go_wp/pkg/storage/upload"
	"go_wp/pkg/web"
)

// 附件操作直接绑定同一个媒体服务的方法，列表与上传也供浏览器协议检查定位。
type attachmentActions struct {
	List    func(context.Context, *mediadto.ListReq) (*mediadto.ListResp, error)
	Upload  func(context.Context, *multipart.FileHeader, *uint64) (*mediadto.AttachmentResp, error)
	Replace func(context.Context, uint64, *multipart.FileHeader) (*mediadto.AttachmentResp, error)
	Delete  func(context.Context, *mediadto.DeleteReq) error
}

// Handle 是媒体数据接口的控制器集合。
type Handle struct {
	service     *mediaservice.Service
	attachments attachmentActions
}

func NewHandle(svc *mediaservice.Service) *Handle {
	return &Handle{service: svc, attachments: attachmentActions{
		List: svc.List, Upload: svc.Upload, Replace: svc.Replace, Delete: svc.Delete,
	}}
}

// MediaPage 渲染媒体库后台页。
func (h *Handle) MediaPage(c *web.Ctx) (any, error) {
	return &mediadto.MediaPageResp{
		OptimizationEnabled: h.service.OptimizationEnabled(),
		Title:               mediaenums.Heading,
		JSVer:               mediaLibJsVer(),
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
	if err != nil {
		return nil, err
	}
	ctx := c.Context()

	att, derr := h.service.Detail(ctx, &mediadto.DetailReq{ID: req.ID})
	if derr != nil {
		return nil, derr
	}

	tree, terr := h.service.CategoryTree(ctx)
	if terr != nil {
		return nil, terr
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
		return err
	}

	fileName := strings.TrimSpace(form.FileName)
	categoryID := form.CategoryID
	alt, title, description := form.Alt, form.Title, form.Description
	return h.service.UpdateAttachment(c.Context(), &mediadto.AttachmentUpdateReq{
		ID: form.ID, FileName: &fileName, CategoryID: &categoryID,
		Alt: &alt, Title: &title, Description: &description,
	})
}

// MediaEditDelete 是编辑页的删除动作：页面写请求走表单绑定与 Action 出口，
// 删除成功后由发起模板声明回到列表。
func (h *Handle) MediaEditDelete(c *web.Ctx) error {
	form, err := binding.Form[mediadto.DeleteFormReq](c)
	if err != nil {
		return err
	}
	return h.attachments.Delete(c.Context(), &mediadto.DeleteReq{IDs: []string{form.ID}})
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

func (h *Handle) Upload(c *web.Ctx) (any, error) {
	var form mediadto.UploadReq
	if err := c.FormMultipart(&form); err != nil {
		return nil, multipartError(err, mediaenums.ErrUploadEmpty)
	}
	if form.File == nil {
		return nil, mediaenums.Err(mediaenums.ErrUploadEmpty)
	}
	return h.attachments.Upload(c.Context(), form.File, form.CategoryIDValue())
}

func (h *Handle) List(c *web.Ctx) (any, error) {
	req, err := binding.Query[mediadto.ListReq](c)
	if err != nil {
		return nil, err
	}

	return h.attachments.List(c.Context(), req)
}

func (h *Handle) Detail(c *web.Ctx) (any, error) {
	req, err := binding.Query[mediadto.DetailReq](c)
	if err != nil {
		return nil, err
	}

	return h.service.Detail(c.Context(), req)
}

func (h *Handle) Delete(c *web.Ctx) (any, error) {
	req, err := binding.JSON[mediadto.DeleteReq](c)
	if err != nil {
		return nil, err
	}

	return nil, h.attachments.Delete(c.Context(), req)
}

func (h *Handle) Replace(c *web.Ctx) (any, error) {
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
	return h.attachments.Replace(c.Context(), form.ID, form.File)
}

func (h *Handle) References(c *web.Ctx) (any, error) {
	query, err := binding.Query[mediadto.ReferencesQuery](c)
	if err != nil {
		return nil, err
	}

	return h.service.References(c.Context(), query.ID)
}

func (h *Handle) CategoryTree(c *web.Ctx) (any, error) {
	return h.service.CategoryTree(c.Context())
}

func (h *Handle) CategoryCreate(c *web.Ctx) (any, error) {
	req, err := binding.JSON[mediadto.CategoryCreateReq](c)
	if err != nil {
		return nil, err
	}

	return h.service.CreateCategory(c.Context(), req)
}

func (h *Handle) CategoryUpdate(c *web.Ctx) (any, error) {
	req, err := binding.JSON[mediadto.CategoryUpdateReq](c)
	if err != nil {
		return nil, err
	}

	return nil, h.service.UpdateCategory(c.Context(), req)
}

func (h *Handle) CategoryDelete(c *web.Ctx) (any, error) {
	req, err := binding.JSON[mediadto.CategoryDeleteReq](c)
	if err != nil {
		return nil, err
	}

	return nil, h.service.DeleteCategory(c.Context(), req)
}

func (h *Handle) UpdateAttachment(c *web.Ctx) (any, error) {
	req, err := binding.JSON[mediadto.AttachmentUpdateReq](c)
	if err != nil {
		return nil, err
	}

	return nil, h.service.UpdateAttachment(c.Context(), req)
}

func (h *Handle) GenerateVariants(c *web.Ctx) (any, error) {
	req, err := binding.JSON[mediadto.VariantsGenerateReq](c)
	if err != nil {
		return nil, err
	}
	return h.service.GenerateVariants(c.Context(), req.ID)
}

func (h *Handle) Download(c *web.Ctx) (web.Result, error) {
	query, err := binding.Query[mediadto.DownloadQuery](c)
	if err != nil {
		return nil, err
	}

	plan, err := h.service.BuildDownloadPlan(c.Context(), query.ID, response.RequestLanguage(c))
	if err != nil {
		return nil, err
	}
	writeZipResponse(c, plan)
	return nil, response.ErrHandled
}

func (h *Handle) DownloadBatch(c *web.Ctx) (web.Result, error) {
	query, err := binding.Query[mediadto.DownloadBatchQuery](c)
	if err != nil {
		return nil, err
	}
	ids := parseIDList(query.IDs)
	if len(ids) == 0 {
		return nil, mediaenums.Err(mediaenums.ErrDownloadEmpty)
	}
	plan, err := h.service.BuildBatchDownloadPlan(c.Context(), ids, response.RequestLanguage(c))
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
	ext := name[len(name)-min(20, len(name)):]
	return name[:100] + "..." + ext
}
