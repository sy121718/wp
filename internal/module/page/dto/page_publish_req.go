package pagedto

import json "go_wp/pkg/jsonx"

type BuildReq struct {
	// 手动检查携带未保存的文档。省略文档时，检查本次正常构建的暂存产物。
	Performance     bool            `json:"performance,omitzero" form:"-"`
	AuditDocument   json.RawMessage `json:"auditDocument,omitempty" form:"-"`
	ID              string          `json:"id" form:"id" binding:"required"`
	ExpectedVersion int64           `json:"expectedVersion" form:"expectedVersion"`
	// DocumentDigest 是保存草稿时返回的规范化文档摘要，用于确认发布/构建的是刚保存的草稿。
	DocumentDigest string `json:"documentDigest" form:"documentDigest"`

	Lang string `json:"lang" form:"lang"`
}

type PageBuildJobReq struct {
	ID   string `json:"id" form:"id" binding:"required"`
	Lang string `json:"lang" form:"lang"`

	Intent         string `json:"intent" form:"intent"`
	DraftVersion   int64  `json:"draftVersion" form:"draftVersion"`
	BuildInputHash string `json:"buildInputHash" form:"buildInputHash"`
}

type PublishReq struct {
	ID string `json:"id" form:"id" binding:"required"`

	// DocumentDigest 与保存草稿返回的摘要比对，防止发布到未保存或被他人改写的草稿。
	DocumentDigest string `json:"documentDigest" form:"documentDigest"`

	Lang string `json:"lang" form:"lang"`

	AllLangs bool `json:"allLangs" form:"allLangs"`
}

type RollbackReq struct {
	ID         string `json:"id" form:"id" binding:"required"`
	TargetHash string `json:"targetHash" form:"targetHash" binding:"required"`

	Lang string `json:"lang" form:"lang"`
}

type UpdateURLReq struct {
	ID           string `json:"id" form:"id" binding:"required"`
	NewPath      string `json:"newPath" form:"newPath" binding:"required"`
	WithRedirect bool   `json:"withRedirect" form:"withRedirect"`

	Lang string `json:"lang" form:"lang"`
}

type RebuildArtifactReq struct {
	ArtifactID string `json:"artifactId" form:"artifactId" binding:"required"`
}

type GCArtifactsReq struct {
	RetentionDays int `json:"retentionDays" form:"retentionDays"`

	DryRun *bool `json:"dryRun" form:"dryRun"`
}
