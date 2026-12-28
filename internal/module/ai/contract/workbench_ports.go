package aicontract

import (
	"context"
	"time"

	aidto "go_wp/internal/module/ai/dto"
)

// WorkbenchProject 是 AI 工作台可见的工程摘要（解耦 project 模块，直透 DTO 类型别名）。
type WorkbenchProject = aidto.WorkbenchProjectItem

// WorkbenchSkill 是 AI 工作台可见的技能摘要（解耦 skill 模块，直透 DTO 类型别名）。
type WorkbenchSkill = aidto.WorkbenchSkillItem

// WorkbenchSite 保留归属供 AI 核验，不携带站点配置、域名和发布信息。
type WorkbenchSite struct {
	ProjectID, ID, Name string
}

// WorkbenchKnowledge 只包含检索片段、引用标识和站点归属。
type WorkbenchKnowledge struct {
	Scope, SiteID, SourceType, DocKey, Title, Snippet string
	VersionNo, ChunkNo                                int
}

// ActiveSiteDirectory 只提供已授权工程内的候选名称，实际绑定仍需回查站点。
type ActiveSiteDirectory interface {
	ActiveSiteNames(projectIDs []string) []WorkbenchSite
}

// WorkbenchContextPort 由组合根接线，仅提供工作台所需的上下文。
type WorkbenchContextPort interface {
	ListProjects(ctx context.Context) ([]WorkbenchProject, error)
	ListSites(ctx context.Context, projectID string) ([]WorkbenchSite, error)
	GetSite(ctx context.Context, projectID, siteID string) (*WorkbenchSite, error)
	SearchKnowledge(ctx context.Context, projectID, siteID, query string, limit int) ([]WorkbenchKnowledge, error)
	ListSkills(ctx context.Context, projectID string) ([]WorkbenchSkill, error)
	RunSkill(ctx context.Context, projectID, skillKey, params string, actorID uint64) (string, error)
	RecallDesign(ctx context.Context, projectID, topic, query string) (string, error)
}

// PageCommitReader 只读已完成的站点发布事件，调用前必须校验账号、工程、站点和页面读取权限。
type PageCommit struct {
	ID          int64
	Path        string
	CompletedAt time.Time
}
type PageCommitReader interface {
	PageCommits(ctx context.Context, project, site string, at time.Time, id int64) ([]PageCommit, error)
}

// DraftPreviewCompiler 按当前工程和站点的实际外观编译尚未保存的候选文档。
type DraftPreviewCompiler interface {
	CompileDraftPreview(ctx context.Context, document []byte, projectID, siteID, currentPath, lang string) ([]byte, error)
}
