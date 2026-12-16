package pagedto

import json "go_wp/pkg/jsonx"

// OpenAPIPageProjectQuery 是 Open API v1 页面查询或删除的工程作用域查询参数。
type OpenAPIPageProjectQuery struct {
	ProjectID string `form:"projectId" binding:"required"`
}

// OpenAPIPagePatchReq 是 Open API v1 更新页面路径或整份草稿文档的 JSON 入参。
type OpenAPIPagePatchReq struct {
	ProjectID       string          `json:"projectId" binding:"required"`
	ExpectedVersion int64           `json:"expectedVersion" binding:"required,min=1"`
	DraftPath       string          `json:"draftPath" binding:"required"`
	DraftDocument   json.RawMessage `json:"draftDocument" binding:"required"`
}

// OpenAPIPageBuildReq 是 Open API v1 构建页面的 JSON 入参。
type OpenAPIPageBuildReq struct {
	ProjectID       string `json:"projectId" binding:"required"`
	ExpectedVersion int64  `json:"expectedVersion"`
	Lang            string `json:"lang"`
}

// OpenAPIPagePublishReq 是 Open API v1 发布页面的 JSON 入参。
type OpenAPIPagePublishReq struct {
	ProjectID string `json:"projectId" binding:"required"`
	Lang      string `json:"lang"`
	AllLangs  bool   `json:"allLangs"`
}

// OpenAPIPageRollbackReq 是 Open API v1 回滚页面版本的 JSON 入参。
type OpenAPIPageRollbackReq struct {
	ProjectID  string `json:"projectId" binding:"required"`
	TargetHash string `json:"targetHash" binding:"required"`
	Lang       string `json:"lang"`
}

// NodeInsertReq 是向页面草稿树指定父节点与索引插入组件节点的 JSON 入参。
type NodeInsertReq struct {
	ProjectID       string          `json:"projectId" binding:"required"`
	ExpectedVersion int64           `json:"expectedVersion" binding:"required,min=1"`
	ParentID        string          `json:"parentId"`
	Index           *int            `json:"index"`
	Node            json.RawMessage `json:"node" binding:"required"`
}

// NodePatchReq 是局部修改页面草稿树中单个节点 Props 或元信息的 JSON 入参。
type NodePatchReq struct {
	ProjectID       string         `json:"projectId" binding:"required"`
	ExpectedVersion int64          `json:"expectedVersion" binding:"required,min=1"`
	NodeID          string         `json:"nodeId" binding:"required"`
	Props           map[string]any `json:"props"`
	Name            *string        `json:"name"`
	Hidden          *bool          `json:"hidden"`
	Locked          *bool          `json:"locked"`
}

// NodeMoveReq 是移动页面草稿树节点到目标父节点与位置的 JSON 入参（禁止移动到自身或后代）。
type NodeMoveReq struct {
	ProjectID       string `json:"projectId" binding:"required"`
	ExpectedVersion int64  `json:"expectedVersion" binding:"required,min=1"`
	NodeID          string `json:"nodeId" binding:"required"`
	TargetParentID  string `json:"targetParentId"`
	TargetIndex     *int   `json:"targetIndex"`
}

// NodeDeleteReq 是从页面草稿树删除非根节点的 JSON 入参。
type NodeDeleteReq struct {
	ProjectID       string `json:"projectId" binding:"required"`
	ExpectedVersion int64  `json:"expectedVersion" binding:"required,min=1"`
	NodeID          string `json:"nodeId" binding:"required"`
}

// NodeOpPreviewResp 是节点级原子操作的结果（支持 dryRun 预演与实写提交）。
type NodeOpPreviewResp struct {
	DryRun       bool            `json:"dryRun"`
	PageID       string          `json:"pageId"`
	DraftVersion int64           `json:"draftVersion"`
	NodeID       string          `json:"nodeId"`
	Summary      string          `json:"summary"`
	Warnings     []string        `json:"warnings,omitempty"`
	DiffPreview  any             `json:"diffPreview,omitempty"`
	PreviewURL   string          `json:"previewUrl,omitempty"`
	Page         *PageResp       `json:"page,omitempty"`
}
