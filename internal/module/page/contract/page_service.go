package pagecontract

import (
	"context"
	"errors"
	json "go_wp/pkg/jsonx"
	"time"

	"gorm.io/gorm"

	blockcontract "go_wp/internal/module/block/contract"
	pagedto "go_wp/internal/module/page/dto"
)

type (
	CreateReq     = pagedto.CreateReq
	SaveDraftReq  = pagedto.SaveDraftReq
	ListReq       = pagedto.ListReq
	DetailReq     = pagedto.DetailReq
	RevisionReq   = pagedto.RevisionReq
	RevisionResp  = pagedto.RevisionResp
	DeleteReq     = pagedto.DeleteReq
	PageResp      = pagedto.PageResp
	PageDraftResp = pagedto.PageDraftResp

	PageLangStateResp = pagedto.PageLangStateResp

	TranslationMissResp = pagedto.TranslationMissResp

	PageTitleResp = pagedto.PageTitleResp
	BuildReq      = pagedto.BuildReq
	PublishReq    = pagedto.PublishReq

	// ArticleCopyListReq / ArticleCopyResp 是「按来源文章列出独立页面副本」的只读查询形状。
	ArticleCopyListReq = pagedto.ArticleCopyListReq
	ArticleCopyResp    = pagedto.ArticleCopyResp

	PageBuildJobReq = pagedto.PageBuildJobReq
	RollbackReq     = pagedto.RollbackReq
	UpdateURLReq    = pagedto.UpdateURLReq
	PublishResp     = pagedto.PublishResp

	StalePageListReq       = pagedto.StalePageListReq
	StalePageListResp      = pagedto.StalePageListResp
	StalePageResp          = pagedto.StalePageResp
	StaleImpactSummaryResp = pagedto.StaleImpactSummaryResp

	SEOPatrolReq          = pagedto.SEOPatrolReq
	SEOPatrolResp         = pagedto.SEOPatrolResp
	SEOArtifactItemResp   = pagedto.SEOArtifactItemResp
	SEOFindingItemResp    = pagedto.SEOFindingItemResp
	SEOUncheckedRouteResp = pagedto.SEOUncheckedRouteResp

	RedirectListReq           = pagedto.RedirectListReq
	RedirectFormQueryReq      = pagedto.RedirectFormQueryReq
	RedirectListResp          = pagedto.RedirectListResp
	RedirectItemResp          = pagedto.RedirectItemResp
	RedirectCreateReq         = pagedto.RedirectCreateReq
	RedirectUpdateReq         = pagedto.RedirectUpdateReq
	RedirectToggleReq         = pagedto.RedirectToggleReq
	RedirectDeleteReq         = pagedto.RedirectDeleteReq
	RedirectMergeReq          = pagedto.RedirectMergeReq
	RedirectProjectOptionResp = pagedto.RedirectProjectOptionResp
)

type PreviewProblem struct {
	Msg string

	cause error
}

func NewPreviewProblem(msg string, cause error) *PreviewProblem {
	return &PreviewProblem{Msg: msg, cause: cause}
}

func (p *PreviewProblem) Error() string {
	if p == nil {
		return ""
	}
	return p.Msg
}

func (p *PreviewProblem) Unwrap() error {
	if p == nil {
		return nil
	}
	return p.cause
}

var (
	ErrPreviewInvalidDocument = errors.New("预览文档解析失败")

	ErrPreviewCompileFailed = errors.New("预览编译失败")
)

type DependencyPageRef struct {
	ID string

	Title string
}

type PageDependencyLookup interface {
	FindPagesByDependency(ctx context.Context, projectID, dependencyKind, dependencyKey string) (
		refs []DependencyPageRef, err error)
}

type PagePathKindLookup interface {
	KindsOfPaths(ctx context.Context, projectID string, paths []string) (map[string]string, error)
}

type PageMenuStalePort interface {
	MarkMenuStaleTx(ctx context.Context, tx *gorm.DB, projectID, kind string, at time.Time) (n int64, err error)
}

// PageBuildTask 是批量提交页面构建队列任务的轻量入参（声明在 pagecontract 内以保持 page->build 无反向依赖）。
type PageBuildTask struct {
	PageID         string
	ProjectID      string
	Lang           string
	Intent         string
	DraftVersion   int64
	BuildInputHash string
}

type BuildQueueEnqueuer interface {
	EnqueuePageBuild(ctx context.Context, pageID, projectID, lang, intent string, draftVersion int64, buildInputHash string) error
	EnqueuePageBuilds(ctx context.Context, tasks []PageBuildTask) (int, error)
}

const (
	BuildIntentManual = "manual"

	BuildIntentDependency = "dependency"
)

const RebuildBatchCapacity = 20

type PageService interface {
	PageDependencyLookup

	PagePathKindLookup

	Create(ctx context.Context, req *pagedto.CreateReq) (res *pagedto.PageResp, err error)

	List(ctx context.Context, req *pagedto.ListReq) (res []pagedto.PageResp, err error)

	UntranslatedPageLangs(ctx context.Context, projectID string) (rows []TranslationMissResp, err error)

	PageLangStates(ctx context.Context, pageID string) (rows []PageLangStateResp, err error)

	ExcludePageLang(ctx context.Context, pageID, lang string) (retired int, err error)

	RestorePageLang(ctx context.Context, pageID, lang string) error

	ListPageTitles(ctx context.Context, projectID string) (res []pagedto.PageTitleResp, err error)
	Detail(ctx context.Context, req *pagedto.DetailReq) (res *pagedto.PageResp, err error)

	ProjectOfPage(ctx context.Context, pageID string) (projectID string, err error)

	ListDrafts(ctx context.Context) (res []pagedto.PageDraftResp, err error)

	// ListDraftsByProject 只读指定工程的草稿文档，替代跨全工程拉取后内存过滤。
	ListDraftsByProject(ctx context.Context, projectID string) (res []pagedto.PageDraftResp, err error)
	SaveDraft(ctx context.Context, req *pagedto.SaveDraftReq) (res *pagedto.PageResp, err error)
	ListRevisions(ctx context.Context, req *pagedto.RevisionReq) (res []pagedto.RevisionResp, err error)

	CompilePreview(ctx context.Context, docJSON []byte, projectID, currentPath, lang string, canvasFrames bool) (html []byte, err error)

	Build(ctx context.Context, req *pagedto.BuildReq) (res *pagedto.PublishResp, err error)

	RunPageBuildJob(ctx context.Context, req *pagedto.PageBuildJobReq) (err error)

	Publish(ctx context.Context, req *pagedto.PublishReq) (res *pagedto.PublishResp, err error)

	PublishAllLanguages(ctx context.Context, req *pagedto.PublishReq) (res *pagedto.PublishAllResp, err error)

	Rollback(ctx context.Context, req *pagedto.RollbackReq) (res *pagedto.PublishResp, err error)

	UpdateURL(ctx context.Context, req *pagedto.UpdateURLReq) (res *pagedto.PublishResp, err error)

	RebuildArtifact(ctx context.Context, req *pagedto.RebuildArtifactReq) (res *pagedto.RebuildArtifactResp, err error)

	GarbageCollectArtifacts(ctx context.Context, req *pagedto.GCArtifactsReq) (res *pagedto.GCArtifactsResp, err error)

	PurgeRetention(ctx context.Context) (deletedRevisions int64, err error)

	SEOPatrol(ctx context.Context, req *pagedto.SEOPatrolReq) (res *pagedto.SEOPatrolResp, err error)

	AuditPublication(ctx context.Context) (res *pagedto.PublicationAuditResp, err error)

	Delete(ctx context.Context, req *pagedto.DeleteReq) (err error)

	// ListArticleCopies 按工程 + 来源文章列出复制出来的独立页面副本（只读出处）。
	ListArticleCopies(ctx context.Context, req *pagedto.ArticleCopyListReq) (res []pagedto.ArticleCopyResp, err error)

	// BulkDelete 在同一次事务里删除整批页面：任一目标缺失 / 非法 / 仍被引用都整批拒绝，
	// 不返回部分成功。
	BulkDelete(ctx context.Context, req *pagedto.BulkDeleteReq) (err error)

	// BulkDeleteRedirect 在同一次事务里删除整批重定向：任一目标非法 / 不存在 / 归属变化
	// 都整批拒绝，不返回部分成功。
	BulkDeleteRedirect(ctx context.Context, req *pagedto.RedirectBulkDeleteReq) (err error)

	RefreshThemeForTheme(ctx context.Context, themeID string, theme json.RawMessage) error

	RefreshStructureForTheme(ctx context.Context, themeID string, structure json.RawMessage) error

	MarkStaleForTheme(ctx context.Context, themeID string) (ids []string, err error)

	MarkStaleForBlock(ctx context.Context, blockID string) (ids []string, err error)

	MarkStaleByRegistryVersion(ctx context.Context, current string) (ids []string, err error)

	MarkStaleForI18n(ctx context.Context) error

	// MarkStaleForI18nKeys 按真实命中的词条 key 精准失效（逐 key 依赖）。
	MarkStaleForI18nKeys(ctx context.Context, keys []string) error

	MarkStaleByDependency(ctx context.Context, kind, key string) (ids []string, err error)

	RebuildStale(ctx context.Context, ids []string) error

	RebuildStaleStrict(ctx context.Context, ids []string) error

	CountBlockReference(ctx context.Context, blockID string) (int64, error)

	ListBlockSourceRefs(ctx context.Context, blockID string) ([]blockcontract.BlockUsage, error)

	ListStalePages(ctx context.Context, req *pagedto.StalePageListReq) (res *pagedto.StalePageListResp, err error)

	AttachThemeToUnassigned(ctx context.Context, projectID, themeID string) error

	ReskinProjectForTheme(ctx context.Context, projectID, themeID string, theme, structure json.RawMessage) error

	ListRedirects(ctx context.Context, req *pagedto.RedirectListReq) (res *pagedto.RedirectListResp, err error)

	CreateRedirect(ctx context.Context, req *pagedto.RedirectCreateReq) (res *pagedto.RedirectItemResp, err error)

	UpdateRedirect(ctx context.Context, req *pagedto.RedirectUpdateReq) (res *pagedto.RedirectItemResp, err error)

	ToggleRedirect(ctx context.Context, req *pagedto.RedirectToggleReq) (res *pagedto.RedirectItemResp, err error)

	DeleteRedirect(ctx context.Context, req *pagedto.RedirectDeleteReq) (err error)

	MergeRedirectChain(ctx context.Context, req *pagedto.RedirectMergeReq) (res *pagedto.RedirectItemResp, err error)
}

type PageQueryReader interface {
	ListPageTitles(ctx context.Context, projectID string) (res []pagedto.PageTitleResp, err error)
}

// ArticleCopyReader 是「文章复制出的独立页面」的只读查询端口：
// 内容模块经它列出某篇文章在指定工程里创建了哪些副本，以及各自的草稿与公开路径。
// 它不跨模块读内容表 —— 文章 id 由调用方传入，页面侧只回页面事实。
type ArticleCopyReader interface {
	ListArticleCopies(ctx context.Context, req *pagedto.ArticleCopyListReq) (res []pagedto.ArticleCopyResp, err error)
}

type previewPageIDKey struct{}

// WithPreviewPageID 让工作台预览携带真实页面 ID，加载该页已审译文快照。
func WithPreviewPageID(ctx context.Context, pageID string) context.Context {
	return context.WithValue(ctx, previewPageIDKey{}, pageID)
}

// PreviewPageID 读取工作台预览携带的页面 ID（缺失返回空串）。
func PreviewPageID(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	id, _ := ctx.Value(previewPageIDKey{}).(string)
	return id
}
