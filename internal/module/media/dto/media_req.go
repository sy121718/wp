package mediadto

import (
	"mime/multipart"
	"strconv"
	"strings"
)

type CategoryCreateReq struct {
	ParentID     uint64 `form:"parent_id" json:"parent_id"`
	CategoryName string `form:"category_name" json:"category_name" binding:"required,max=100"`
	SortOrder    int    `form:"sort_order" json:"sort_order"`
}

type CategoryUpdateReq struct {
	ID           uint64  `form:"id" json:"id" binding:"required"`
	CategoryName *string `form:"category_name" json:"category_name" binding:"omitempty,max=100"`
	ParentID     *uint64 `form:"parent_id" json:"parent_id"`
	SortOrder    *int    `form:"sort_order" json:"sort_order"`
}

type CategoryDeleteReq struct {
	ID uint64 `form:"id" json:"id" binding:"required"`
}

type AttachmentUpdateReq struct {
	ID          uint64  `form:"id" json:"id" binding:"required"`
	FileName    *string `form:"file_name" json:"file_name" binding:"omitempty,max=255"`
	CategoryID  *uint64 `form:"category_id" json:"category_id"`
	Alt         *string `form:"alt" json:"alt" binding:"omitempty,max=500"`
	Title       *string `form:"title" json:"title" binding:"omitempty,max=500"`
	Description *string `form:"description" json:"description" binding:"omitempty,max=2000"`
}

type ListReq struct {
	Page       int     `form:"page" json:"page"`
	Limit      int     `form:"limit" json:"limit"`
	FileType   string  `form:"file_type" json:"file_type"`
	CategoryID *uint64 `form:"category_id" json:"category_id"`
	Search     string  `form:"search" json:"search"`

	Uncategorized bool `form:"uncategorized" json:"uncategorized"`

	Cursor string `form:"cursor" json:"cursor"`
}

func (r *ListReq) GetPage() int {
	if r.Page <= 0 {
		return 1
	}
	return r.Page
}

func (r *ListReq) GetLimit() int {
	if r.Limit <= 0 || r.Limit > 100 {
		return 20
	}
	return r.Limit
}

func (r *ListReq) GetOffset() int {
	return (r.GetPage() - 1) * r.GetLimit()
}

// DetailReq / DeleteReq 的 ProjectID 保留但不强制：sys_attachment 不是工程隔离表，
// 前端删除请求本来就不带它，强制必填只会让批量删除整体 400。
type DetailReq struct {
	ProjectID string `form:"projectId" json:"projectId"`
	ID        uint64 `form:"id" json:"id" binding:"required"`
}

type DeleteReq struct {
	ProjectID string `form:"projectId" json:"projectId"`
	ID        uint64 `json:"id" form:"id" binding:"required"`
}

// ReferencesQuery 是附件引用查询的查询串。
type ReferencesQuery struct {
	ID uint64 `form:"id" binding:"required"`
}

// DownloadQuery 是单个附件下载的查询串。
type DownloadQuery struct {
	ID uint64 `form:"id" binding:"required"`
}

// DownloadBatchQuery 是批量下载的查询串：ids 为逗号分隔的附件 id。
type DownloadBatchQuery struct {
	IDs string `form:"ids"`
}

type VariantsGenerateReq struct {
	ID uint64 `json:"id" form:"id" binding:"required"`
}

// UploadReq 是媒体上传的唯一 multipart 输入，文件与分类均只来自请求体。
type UploadReq struct {
	File       *multipart.FileHeader `form:"file"`
	CategoryID string                `form:"category_id"`
}

func (r *UploadReq) CategoryIDValue() *uint64 {
	raw := strings.TrimSpace(r.CategoryID)
	if raw == "" {
		return nil
	}
	id, err := strconv.ParseUint(raw, 10, 64)
	if err != nil || id == 0 {
		return nil
	}
	return &id
}

// ReplaceReq 是媒体替换的 multipart 表单：文件字段必须是 *multipart.FileHeader，
// 声明成其他类型会被 Gin 的 multipart 映射拒绝（ErrMultiFileHeader）。
type ReplaceReq struct {
	ID   uint64                `form:"id"`
	File *multipart.FileHeader `form:"file"`
}

// OpenAPIMediaUpdateReq 是 Open API v1 更新媒体附件元数据的 JSON 入参。
type OpenAPIMediaUpdateReq struct {
	FileName    *string `json:"file_name" binding:"omitempty,max=255"`
	CategoryID  *uint64 `json:"category_id"`
	Alt         *string `json:"alt" binding:"omitempty,max=500"`
	Title       *string `json:"title" binding:"omitempty,max=500"`
	Description *string `json:"description" binding:"omitempty,max=2000"`
}
