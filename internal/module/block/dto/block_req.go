package blockdto

import (
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	blockenums "go_wp/internal/module/block/enums"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/web/bulkids"
)

type CreateReq struct {
	ProjectID string          `json:"projectId" form:"projectId" binding:"required"`
	Name      string          `json:"name" form:"name" binding:"required,max=100"`
	Kind      string          `json:"kind" form:"kind"`
	Category  string          `json:"category" form:"category"`
	ReuseMode string          `json:"reuseMode" form:"reuseMode"`
	Document  json.RawMessage `json:"document" form:"-" binding:"excluded_with=PresetKey"`

	PresetKey     string `json:"presetKey,omitempty" form:"presetKey" binding:"required_with=PresetVersion,max=100"`
	PresetVersion int    `json:"presetVersion,omitempty" form:"presetVersion" binding:"required_with=PresetKey,excluded_without=PresetKey,omitempty,min=1,max=2147483647"`
}

func (r *CreateReq) Validate() error {
	if r.PresetKey == "" {
		if r.PresetVersion == 0 {
			return nil
		}
	} else if utf8.RuneCountInString(r.PresetKey) <= 100 && r.PresetVersion > 0 && r.PresetVersion <= 2147483647 && len(r.Document) == 0 {
		return nil
	}
	return blockenums.Err(blockenums.ErrBlockPresetInvalid)
}

func (r *CreateReq) BindForm(values url.Values) error {
	if documents, present := values["document"]; present {
		if r.PresetKey != "" || len(documents) != 1 {
			return blockenums.Err(blockenums.ErrBlockPresetInvalid)
		}
		r.Document = json.RawMessage(documents[0])
	}
	return r.Validate()
}

type UpdateReq struct {
	ID        string          `json:"id" form:"id" binding:"required"`
	Name      string          `json:"name" form:"name" binding:"required,max=100"`
	Kind      string          `json:"kind" form:"kind"`
	Category  string          `json:"category" form:"category"`
	ReuseMode string          `json:"reuseMode" form:"reuseMode"`
	Document  json.RawMessage `json:"document" form:"document"`

	ExpectedVersion uint64 `json:"expectedVersion" form:"expectedVersion" binding:"required,min=1,max=9223372036854775807"`
}

type SaveContentReq struct {
	ID       string          `json:"id" form:"id" binding:"required"`
	Name     string          `json:"name" form:"name"`
	Document json.RawMessage `json:"document" form:"document"`

	ExpectedVersion uint64 `json:"expectedVersion" form:"expectedVersion" binding:"required,min=1,max=9223372036854775807"`
}

type DetailReq struct {
	ProjectID string `form:"projectId" json:"projectId" binding:"required"`
	ID        string `form:"id" json:"id" binding:"required"`
}

type ListReq struct {
	ProjectID string `json:"projectId" form:"projectId" binding:"required"`
	Kind      string `json:"kind" form:"kind"`
	Category  string `json:"category" form:"category"`
	ReuseMode string `json:"reuseMode" form:"reuseMode"`
}

// BlocksPageQueryReq 是区块管理页的查询串。
type BlocksPageQueryReq struct {
	ProjectID string `form:"project"`
}

type DeleteReq struct {
	ID string `json:"id" form:"id" binding:"required"`
}

type BulkDeleteReq struct {
	IDs []string `json:"ids" form:"ids" binding:"required,min=1,dive,required"`
}

type CloneReq struct {
	ID string `json:"id" form:"id" binding:"required"`
}

// 页面表单只声明普通控件能表达的字段；文档内容走复杂编辑器的明确 JSON 输入。
// 字段名与 blocks.html / 工作台预设对话框的控件一一对应。

type CreateForm struct {
	ProjectID     string `form:"projectId" binding:"required"`
	Name          string `form:"name" binding:"required,max=100"`
	Kind          string `form:"kind"`
	Category      string `form:"category"`
	ReuseMode     string `form:"reuseMode"`
	PresetKey     string `form:"presetKey" binding:"required_with=PresetVersion,max=100"`
	PresetVersion string `form:"presetVersion" binding:"required_with=PresetKey"`
}

// CreateRequest 解析预设版本并核对它与预设键的组合。
func (r *CreateForm) CreateRequest() (*CreateReq, error) {
	version, err := strconv.ParseInt(strings.TrimSpace(r.PresetVersion), 10, 64)
	if err != nil {
		version = 0
	}
	if (r.PresetKey != "" && version < 1) || (r.PresetKey == "" && version != 0) {
		return nil, blockenums.Err(blockenums.ErrBlockPresetInvalid)
	}
	return &CreateReq{ProjectID: r.ProjectID, Name: r.Name, Kind: r.Kind, Category: r.Category,
		ReuseMode: r.ReuseMode, PresetKey: r.PresetKey, PresetVersion: int(version)}, nil
}

type DeleteForm struct {
	ID string `form:"id" binding:"required"`
}

// BlockEditForm 是编辑块整页的主表单：只改名字 / 类型 / 分类 / 复用方式，
// 正文仍归工作台（复杂编辑器走明确 JSON 输入），版本戳用于并发冲突判定。
type BlockEditForm struct {
	ID              string `form:"id" binding:"required"`
	Name            string `form:"name" binding:"required,max=100"`
	Kind            string `form:"kind"`
	Category        string `form:"category"`
	ReuseMode       string `form:"reuseMode"`
	ExpectedVersion string `form:"expectedVersion" binding:"required"`
}

type BulkDeleteForm struct {
	IDs []string `form:"ids"`

	// HasIDsField 记录表单里是否出现过 ids 键：表单编码下「完全没有 ids」
	// 与「ids 全为空」语义不同，只有前者是缺形状。
	HasIDsField bool `form:"-"`
}

func (r *BulkDeleteForm) BindForm(values url.Values) error {
	_, r.HasIDsField = values["ids"]
	return nil
}

// DeleteRequest 区分未提交 ids 与提交空选择，并核对批量上限。
func (r *BulkDeleteForm) DeleteRequest() (*BulkDeleteReq, error) {
	if !r.HasIDsField {
		return nil, blockenums.Err(blockenums.ErrBlockParamRequired)
	}
	ids, err := bulkids.Normalize(r.IDs)
	if err != nil {
		return nil, err
	}
	return &BulkDeleteReq{IDs: ids}, nil
}

// BlockEditPageQueryReq 是块编辑整页的查询参数。
type BlockEditPageQueryReq struct {
	ProjectID string `form:"project"`
	ID        string `form:"id"`
}

// OpenAPIBlockProjectQuery 是 Open API v1 按工程读取单个区块的查询参数。
type OpenAPIBlockProjectQuery struct {
	ProjectID string `form:"projectId" binding:"required"`
}

// OpenAPIBlockUpdateReq 是 Open API v1 更新区块内容的 JSON 入参（需携带 expectedVersion 乐观锁）。
type OpenAPIBlockUpdateReq struct {
	ProjectID       string          `json:"projectId"`
	Name            string          `json:"name" binding:"required,max=100"`
	Kind            string          `json:"kind"`
	Category        string          `json:"category"`
	ReuseMode       string          `json:"reuseMode"`
	Document        json.RawMessage `json:"document"`
	ExpectedVersion uint64          `json:"expectedVersion" binding:"required,min=1,max=9223372036854775807"`
}
