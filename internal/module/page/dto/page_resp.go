package pagedto

import (
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/utils"
)

type PageResp struct {
	ID                string  `json:"id"`
	ProjectID         string  `json:"projectId"`
	SiteID            string  `json:"-"` // 仅供服务间传递已核验的站点归属。
	ThemeID           string  `json:"themeId,omitempty"`
	Kind              string  `json:"kind"`
	ContentTargetType string  `json:"contentTargetType"`
	ContentTargetID   *string `json:"contentTargetId,omitempty"`
	// SourceArticleID 是只读出处（文章复制为独立页面时记录），创建后不再变化。
	SourceArticleID  *string         `json:"sourceArticleId,omitempty"`
	DraftPath        string          `json:"draftPath"`
	ActivePath       *string         `json:"activePath,omitempty"`
	StagedArtifactID *string         `json:"stagedArtifactId,omitempty"`
	ActiveArtifactID *string         `json:"activeArtifactId,omitempty"`
	DraftDocument    json.RawMessage `json:"draftDocument"`
	DraftVersion     int64           `json:"draftVersion"`
	DocumentDigest   string          `json:"documentDigest,omitempty"`
	Stale            bool            `json:"stale"`
	CreatedAt        utils.JSONTime  `json:"createdAt"`
	UpdatedAt        utils.JSONTime  `json:"updatedAt"`

	Publications []PagePublicationResp `json:"publications,omitempty"`

	LangStatus string `json:"langStatus,omitempty"`
}

type PagePublicationResp struct {
	Lang         string          `json:"lang"`
	ActivePath   string          `json:"activePath"`
	ArtifactID   *string         `json:"artifactId,omitempty"`
	ArtifactHash string          `json:"artifactHash,omitempty"`
	PublishedAt  *utils.JSONTime `json:"publishedAt,omitempty"`
}

type PageDraftResp struct {
	ID            string          `json:"id"`
	ProjectID     string          `json:"projectId"`
	DraftPath     string          `json:"draftPath"`
	DraftDocument json.RawMessage `json:"draftDocument"`
	UpdatedAt     utils.JSONTime  `json:"updatedAt"`
}

type PageTitleResp struct {
	ID string `json:"id"`

	Kind      string `json:"kind"`
	DraftPath string `json:"draftPath"`

	ActivePath *string `json:"activePath,omitempty"`
	SEOTitle   string  `json:"seoTitle"`
}

// ArticleCopyResp 是「由某篇文章创建的独立页面」的一条副本事实。
//
// 它只回答「这个副本是谁、草稿在哪、上线了没有、各语言激活路径是什么」：
// 工作台链接、文案与展示状态由模板生成，不在后端拼界面句。
type ArticleCopyResp struct {
	PageID     string `json:"pageId"`
	ProjectID  string `json:"projectId"`
	DraftPath  string `json:"draftPath"`
	ActivePath string `json:"activePath,omitempty"`
	Published  bool   `json:"published"`

	// Publications 是各语言已激活的公开路径（只含产物仍在使用中的语言）。
	Publications []PagePublicationResp `json:"publications,omitempty"`
}

type RevisionResp struct {
	ID            string          `json:"id"`
	PageID        string          `json:"pageId"`
	Version       int64           `json:"version"`
	DraftPath     string          `json:"draftPath"`
	DraftDocument json.RawMessage `json:"draftDocument"`
	SourceHash    string          `json:"sourceHash"`
	CreatedAt     utils.JSONTime  `json:"createdAt"`
}

// DraftPreviewResp 只描述当前可保存的草稿，不承诺发布校验通过或预留路径。
type DraftPreviewResp struct {
	DryRun           bool             `json:"dryRun"`
	Summary          string           `json:"summary"`
	WouldAffectCount int              `json:"wouldAffectCount"`
	DiffPreview      DraftPreviewDiff `json:"diffPreview"`
}

type DraftPreviewDiff struct {
	Valid           bool   `json:"valid"`
	ProjectID       string `json:"projectId"`
	SiteID          string `json:"siteId"`
	ID              string `json:"id,omitempty"`
	Kind            string `json:"kind"`
	DraftPath       string `json:"draftPath"`
	ExpectedVersion int64  `json:"expectedVersion,omitempty"`
}
