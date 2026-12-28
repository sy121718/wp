package presentationdto

import (
	"strings"

	json "go_wp/pkg/jsonx"
)

type CreateInstanceReq struct {
	EntityType string `json:"entityType" form:"entityType" binding:"required"`
	EntityID   string `json:"entityId" form:"entityId" binding:"required"`
	URLPath    string `json:"urlPath" form:"urlPath" binding:"required"`

	ProjectID string `json:"projectId" form:"projectId"`
	SiteID    string `json:"siteId" form:"siteId"`

	TemplateID string `json:"templateId" form:"templateId"`

	InstanceRole string `json:"instanceRole" form:"instanceRole"`
}

type EnsureArchiveReq struct {
	ProjectID string `json:"projectId" form:"projectId"`
	SiteID    string `json:"siteId" form:"siteId"`

	EntityType string `json:"entityType" form:"entityType" required:"true"`
	EntityID   string `json:"entityId" form:"entityId" required:"true"`

	Slug string `json:"slug" form:"slug"`
}

type RebuildReq struct {
	EntityType   string `json:"entityType" form:"entityType"`
	InstanceRole string `json:"instanceRole" form:"instanceRole"`
	EntityID     string `json:"entityId" form:"entityId" binding:"required"`

	ProjectID string `json:"projectId" form:"projectId"`
	SiteID    string `json:"siteId" form:"siteId"`

	TemplateID string `json:"templateId" form:"templateId"`
}

type SaveOverrideReq struct {
	InstanceID string `json:"instanceId" form:"instanceId" binding:"required"`

	ProjectID string `json:"projectId" form:"projectId"`

	Document json.RawMessage `json:"document" form:"document" binding:"required"`

	// 画布首次保存的版本是 0；只有不指定版本的内部调用才使用 nil。
	ExpectedVersion *int64 `json:"expectedVersion" form:"expectedVersion"`

	ConfirmDetach bool `json:"confirmDetach" form:"confirmDetach"`

	// FreezeBindings 在固化转独立文档时把节点绑定落成静态 props：
	// 画布打开即是当时的真实内容，作者可就地改写而不牵动其它实体。
	FreezeBindings bool `json:"freezeBindings" form:"freezeBindings"`
}

type WorkbenchSaveReq struct {
	ID              string          `json:"id" form:"id"`
	ProjectID       string          `json:"projectId" form:"projectId"`
	DraftDocument   json.RawMessage `json:"draftDocument" form:"draftDocument"`
	ExpectedVersion int64           `json:"expectedVersion" form:"expectedVersion"`
	ConfirmDetach   bool            `json:"confirmDetach" form:"confirmDetach"`

	FreezeBindings bool `json:"freezeBindings" form:"freezeBindings"`
}

func (r *WorkbenchSaveReq) Override() *SaveOverrideReq {
	return &SaveOverrideReq{
		InstanceID:      strings.TrimSpace(r.ID),
		ProjectID:       r.ProjectID,
		Document:        r.DraftDocument,
		ExpectedVersion: &r.ExpectedVersion,
		ConfirmDetach:   r.ConfirmDetach,
		FreezeBindings:  r.FreezeBindings,
	}
}

type ClearOverrideReq struct {
	InstanceID string `json:"instanceId" form:"instanceId" binding:"required"`
	ProjectID  string `json:"projectId" form:"projectId"`
	TemplateID string `json:"templateId" form:"templateId"`
}

type ReapplyPresetReq struct {
	InstanceID string `json:"instanceId" form:"instanceId" binding:"required"`
	ProjectID  string `json:"projectId" form:"projectId"`

	TemplateID string `json:"templateId" form:"templateId"`
}

type RollbackArtifactReq struct {
	InstanceID string `json:"instanceId" form:"instanceId" binding:"required"`
	ProjectID  string `json:"projectId" form:"projectId"`

	TargetHash string `json:"targetHash" form:"targetHash" binding:"required"`
}

type RollbackDocumentReq struct {
	InstanceID string `json:"instanceId" form:"instanceId" binding:"required"`
	ProjectID  string `json:"projectId" form:"projectId"`
	SnapshotID string `json:"snapshotId" form:"snapshotId" binding:"required"`
}

type ListSnapshotsReq struct {
	InstanceID string `form:"instanceId" json:"instanceId" binding:"required"`
	ProjectID  string `form:"projectId" json:"projectId"`
	Limit      int    `form:"limit" json:"limit"`
}

type CountByTemplateReq struct {
	TemplateID string `json:"templateId" form:"templateId" binding:"required"`
	ProjectID  string `json:"projectId" form:"projectId"`
}

type UpdateURLReq struct {
	ID         string `json:"id" form:"id"`
	EntityType string `json:"entityType" form:"entityType"`
	EntityID   string `json:"entityId" form:"entityId"`

	ProjectID string `json:"projectId" form:"projectId"`
	SiteID    string `json:"siteId" form:"siteId"`

	NewPath string `json:"newPath" form:"newPath"`

	WithRedirect bool `json:"withRedirect" form:"withRedirect"`
}

type GetByEntityReq struct {
	EntityType   string `form:"entityType" binding:"required"`
	EntityID     string `form:"entityId" binding:"required"`
	InstanceRole string `form:"instanceRole" json:"instanceRole"`

	ProjectID string `form:"projectId" json:"projectId"`
	SiteID    string `form:"siteId" json:"siteId"`
}

type PreviewInstanceReq struct {
	InstanceID string `json:"instanceId" form:"instanceId"`
	EntityType string `json:"entityType" form:"entityType" binding:"required_without=InstanceID"`
	EntityID   string `json:"entityId" form:"entityId" binding:"required_without=InstanceID"`

	TemplateID string `json:"templateId" form:"templateId"`

	ProjectID string `json:"projectId" form:"projectId"`

	DraftDocument json.RawMessage `json:"draftDocument" form:"draftDocument"`

	// BlockID / BlockDocument 仅在预览态把指定全局块替换为当前编辑中的草稿文档（如文章正文块可视化预览）。
	BlockID       string          `json:"blockId" form:"blockId"`
	BlockDocument json.RawMessage `json:"blockDocument" form:"blockDocument"`

	Lang string `json:"lang" form:"lang"`
}

type GetReq struct {
	ID string `form:"id" binding:"required"`

	ProjectID string `form:"projectId" json:"projectId"`
}

type DeleteReq struct {
	ID string `form:"id" binding:"required"`

	ProjectID string `form:"projectId" json:"projectId"`
}

type ListReq struct {
	Lang string `form:"lang" json:"lang"`

	ActionTargetsOnly bool   `form:"actionTargetsOnly" json:"actionTargetsOnly"`
	EntityType        string `form:"entityType"`

	ProjectID string `form:"projectId" json:"projectId"`
	SiteID    string `form:"siteId" json:"siteId"`
}
