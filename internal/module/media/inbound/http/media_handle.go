package mediahttp

import (
	"archive/zip"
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
	mediaservice "go_wp/internal/module/media/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/logger"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"

	"github.com/gin-gonic/gin"
	ginbinding "github.com/gin-gonic/gin/binding"
)

// MediaPageTemplate 是媒体库后台页的模板。
const MediaPageTemplate = "admin/media/media"

// MediaUploadPageTemplate 是上传页模板。
const MediaUploadPageTemplate = "admin/media/media_upload"

// MediaEditPageTemplate 是附件编辑页模板。
const MediaEditPageTemplate = "admin/media/media_edit"

// Handle 是媒体数据接口的控制器集合。
type Handle struct {
	svc mediacontract.MediaService
}

// NewHandle 构造媒体数据接口控制器。
func NewHandle(svc mediacontract.MediaService) *Handle {
	return &Handle{svc: svc}
}

// MediaPage 渲染媒体库后台页。
func MediaPage(c *gin.Context) {
	pageview.RenderPage(c, MediaPageTemplate, &mediadto.MediaPageResp{
		Title: mediaenums.Heading,
		JSVer: mediaLibJsVer(),
	})
}

// MediaUploadPage 渲染上传页：上传是独立动作，不与浏览列表混在同一屏。
func MediaUploadPage(c *gin.Context) {
	pageview.RenderPage(c, MediaUploadPageTemplate, &mediadto.MediaPageResp{
		Title: mediaenums.Heading,
		JSVer: mediaLibJsVer(),
	})
}

// MediaEditPage 渲染单个附件的编辑页：只读事实 + 一个保存表单。
func (h *Handle) MediaEditPage(c *gin.Context) {
	req, err := binding.ParseQuery[mediadto.MediaEditQuery](c)
	if err != nil || req.ID == 0 {
		pageview.FailParam(c, "media")
		return
	}
	att, derr := h.svc.Detail(c.Request.Context(), &mediadto.DetailReq{ID: req.ID})
	if derr != nil {
		pageview.FailScene(c, "media", derr)
		return
	}
	tree, terr := h.svc.CategoryTree(c.Request.Context())
	if terr != nil {
		pageview.FailStatus(c, http.StatusInternalServerError, "media", terr)
		return
	}
	extra := mediadto.ParseExtraInfo(att.ExtraInfo)
	view := &mediadto.MediaEditPageResp{
		Title: mediaenums.Heading, ID: att.ID, FileName: att.FileName, FileType: att.FileType,
		MimeType: att.MimeType, FileSize: att.FileSize, URL: att.URL,
		CreateTime: att.CreateTime,
		Alt:        extra.Alt, Caption: extra.Title, Description: extra.Description,
		Categories: mediaCategoryOptions(tree, 0),
	}
	if att.CategoryID != nil {
		view.CategoryID = *att.CategoryID
	}
	pageview.RenderPage(c, MediaEditPageTemplate, view)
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
func (h *Handle) MediaEditSave(c *gin.Context) {
	form, err := binding.ParseForm[mediadto.MediaEditForm](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "media", mediaenums.Err(mediaenums.MsgBadRequest))
		return
	}
	fileName := strings.TrimSpace(form.FileName)
	categoryID := form.CategoryID
	alt, title, description := form.Alt, form.Title, form.Description
	if uerr := h.svc.UpdateAttachment(c.Request.Context(), &mediadto.AttachmentUpdateReq{
		ID: form.ID, FileName: &fileName, CategoryID: &categoryID,
		Alt: &alt, Title: &title, Description: &description,
	}); uerr != nil {
		pageview.FailScene(c, "media", uerr)
		return
	}
	pageview.Success(c)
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

func (h *Handle) Upload(c *gin.Context) {
	var form mediadto.UploadReq
	if err := c.ShouldBindWith(&form, ginbinding.FormMultipart); err != nil || form.File == nil {
		pageview.FailMessage(c, "media", mediaenums.ErrUploadEmpty, "")
		return
	}
	att, err := h.svc.Upload(c.Request.Context(), form.File, form.CategoryIDValue())
	if err != nil {
		pageview.FailScene(c, "media", err)
		return
	}
	response.SuccessWithMessage(c, mediaenums.MsgSuccess, att)
}

func (h *Handle) List(c *gin.Context) {
	req, err := binding.ParseQuery[mediadto.ListReq](c)
	if err != nil {
		pageview.FailParam(c, "media")
		return
	}

	resp, err := h.svc.List(c.Request.Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusInternalServerError, "media", err)
		return
	}
	response.Success(c, resp)
}

func (h *Handle) Detail(c *gin.Context) {
	req, err := binding.ParseQuery[mediadto.DetailReq](c)
	if err != nil {
		pageview.FailParam(c, "media")
		return
	}

	att, err := h.svc.Detail(c.Request.Context(), req)
	if err != nil {
		pageview.FailScene(c, "media", err)
		return
	}
	response.Success(c, att)
}

func (h *Handle) Delete(c *gin.Context) {
	req, err := binding.ParseJSON[mediadto.DeleteReq](c)
	if err != nil {
		pageview.FailParam(c, "media")
		return
	}

	if err := h.svc.Delete(c.Request.Context(), req); err != nil {
		pageview.FailScene(c, "media", err)
		return
	}
	response.SuccessWithMessage(c, mediaenums.MsgSuccess, nil)
}

func (h *Handle) Replace(c *gin.Context) {
	// 替换是明确的 multipart 上传：文件头与 id 一起绑定，只解析一次请求体。
	var form mediadto.ReplaceReq
	if err := c.ShouldBindWith(&form, ginbinding.FormMultipart); err != nil {
		pageview.FailMessage(c, "media", mediaenums.MsgBadRequest, "")
		return
	}
	if form.ID == 0 {
		pageview.FailMessage(c, "media", mediaenums.MsgBadRequest, "")
		return
	}
	if form.File == nil {
		pageview.FailMessage(c, "media", mediaenums.ErrUploadEmpty, "")
		return
	}
	id := form.ID
	file := form.File
	att, err := h.svc.Replace(c.Request.Context(), id, file)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "media", err)
		return
	}
	response.SuccessWithMessage(c, mediaenums.MsgSuccess, att)
}

func (h *Handle) References(c *gin.Context) {
	query, err := binding.ParseQuery[mediadto.ReferencesQuery](c)
	if err != nil {
		pageview.FailMessage(c, "media", mediaenums.MsgBadRequest, "")
		return
	}
	refs, err := h.svc.References(c.Request.Context(), query.ID)
	if err != nil {
		pageview.FailScene(c, "media", err)
		return
	}
	response.Success(c, refs)
}

func (h *Handle) CategoryTree(c *gin.Context) {
	tree, err := h.svc.CategoryTree(c.Request.Context())
	if err != nil {
		pageview.FailStatus(c, http.StatusInternalServerError, "media", err)
		return
	}
	response.Success(c, tree)
}

func (h *Handle) CategoryCreate(c *gin.Context) {
	req, err := binding.ParseJSON[mediadto.CategoryCreateReq](c)
	if err != nil {
		pageview.FailParam(c, "media")
		return
	}
	res, err := h.svc.CreateCategory(c.Request.Context(), req)
	if err != nil {
		pageview.FailScene(c, "media", err)
		return
	}
	response.Success(c, res)
}

func (h *Handle) CategoryUpdate(c *gin.Context) {
	req, err := binding.ParseJSON[mediadto.CategoryUpdateReq](c)
	if err != nil {
		pageview.FailParam(c, "media")
		return
	}
	if err := h.svc.UpdateCategory(c.Request.Context(), req); err != nil {
		pageview.FailScene(c, "media", err)
		return
	}
	response.Success(c, nil)
}

func (h *Handle) CategoryDelete(c *gin.Context) {
	req, err := binding.ParseJSON[mediadto.CategoryDeleteReq](c)
	if err != nil {
		pageview.FailParam(c, "media")
		return
	}
	if err := h.svc.DeleteCategory(c.Request.Context(), req); err != nil {
		pageview.FailScene(c, "media", err)
		return
	}
	response.Success(c, nil)
}

func (h *Handle) UpdateAttachment(c *gin.Context) {
	req, err := binding.ParseJSON[mediadto.AttachmentUpdateReq](c)
	if err != nil {
		pageview.FailParam(c, "media")
		return
	}
	if err := h.svc.UpdateAttachment(c.Request.Context(), req); err != nil {
		pageview.FailScene(c, "media", err)
		return
	}
	response.Success(c, nil)
}

func (h *Handle) GenerateVariants(c *gin.Context) {
	req, err := binding.ParseJSON[mediadto.VariantsGenerateReq](c)
	if err != nil {
		pageview.FailParam(c, "media")
		return
	}
	variants, err := h.svc.GenerateVariants(c.Request.Context(), req.ID)
	if err != nil {
		pageview.FailScene(c, "media", err)
		return
	}
	response.SuccessWithMessage(c, mediaenums.MsgSuccess, variants)
}

func (h *Handle) Download(c *gin.Context) {
	query, err := binding.ParseQuery[mediadto.DownloadQuery](c)
	if err != nil {
		pageview.FailMessage(c, "media", mediaenums.MsgBadRequest, "")
		return
	}

	plan, err := h.svc.BuildDownloadPlan(c.Request.Context(), query.ID, response.RequestLanguage(c))
	if err != nil {
		pageview.FailScene(c, "media", err)
		return
	}
	writeZipResponse(c, plan)
}

func (h *Handle) DownloadBatch(c *gin.Context) {
	query, err := binding.ParseQuery[mediadto.DownloadBatchQuery](c)
	if err != nil {
		pageview.FailMessage(c, "media", mediaenums.ErrDownloadEmpty, "")
		return
	}
	ids := parseIDList(query.IDs)
	if len(ids) == 0 {
		pageview.FailMessage(c, "media", mediaenums.ErrDownloadEmpty, "")
		return
	}
	plan, err := h.svc.BuildBatchDownloadPlan(c.Request.Context(), ids, response.RequestLanguage(c))
	if err != nil {
		pageview.FailScene(c, "media", err)
		return
	}
	writeZipResponse(c, plan)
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

func writeZipResponse(c *gin.Context, plan *mediadto.DownloadPlan) {

	ascii := sanitizeAsciiFilename(plan.FileName)
	c.Header("Content-Type", "application/zip")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%q; filename*=UTF-8''%s",
		collapseFilename(ascii), url.PathEscape(plan.FileName)))

	zw := zip.NewWriter(c.Writer)
	defer func() { _ = zw.Close() }()
	for _, entry := range plan.Entries {
		fh := &zip.FileHeader{
			Name:     entry.Name,
			Method:   zip.Deflate,
			Modified: time.Now(),
		}
		w, err := zw.CreateHeader(fh)
		if err != nil {

			return
		}
		if entry.Content != "" {
			if _, err := io.WriteString(w, entry.Content); err != nil {
				return
			}
			continue
		}
		f, err := os.Open(entry.Path)
		if err != nil {

			text, renderErr := mediaservice.PackageReadFailedText(entry.Name, response.RequestLanguage(c))
			if renderErr != nil {
				_ = c.Error(renderErr)
				return
			}
			if _, err := io.WriteString(w, text); err != nil {
				return
			}
			continue
		}
		_, err = io.Copy(w, f)
		_ = f.Close()
		if err != nil {
			return
		}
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

func paramBindFail(c *gin.Context, err error) {
	if err != nil {

		logger.Scene("media").With("path", c.Request.URL.Path).
			With("detail", err.Error()).Warn("media 接口请求绑定失败")
	}
	pageview.FailParam(c, "media")
}
