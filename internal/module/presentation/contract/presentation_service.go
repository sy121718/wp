package presentationcontract

import (
	"context"
	"time"

	"gorm.io/gorm"

	blockcontract "go_wp/internal/module/block/contract"
	presentationdto "go_wp/internal/module/presentation/dto"
	"go_wp/pkg/pagination"
	"go_wp/pkg/publish"
)

type ListReq = presentationdto.ListReq

// DetailTarget 标识工程内的详情实体。仅新建实例使用默认路径，重建沿用既有绑定。
type DetailTarget struct {
	SiteID      string
	EntityID    string
	DefaultPath string
}

// DetailBatchPort 统一处理详情实例的整批发布与下线。
type DetailBatchPort interface {
	PublishDetails(ctx context.Context, projectID, entityType string, targets []DetailTarget) error
	UnpublishDetails(ctx context.Context, projectID, entityType string, ids []string) error
}

// InstancePreviewer 只为编辑器提供预览能力。
type InstancePreviewer interface {
	PreviewInstance(ctx context.Context, req *PreviewInstanceReq) (*PreviewInstanceResp, error)
}

type PresentationService interface {
	DetailBatchPort

	// CheckEntityPublications 按目标核对详情发布账与本地激活产物，不代表站点已启用或外网可访问。
	CheckEntityPublications(ctx context.Context, projectID, entityType, entityID string, targets []PublicationTarget) ([]PublicationCheck, error)

	CreateInstance(ctx context.Context, req *presentationdto.CreateInstanceReq) (res *presentationdto.InstanceResp, err error)

	Rebuild(ctx context.Context, req *presentationdto.RebuildReq) (res *presentationdto.InstanceResp, err error)

	GetByEntity(ctx context.Context, req *presentationdto.GetByEntityReq) (res *presentationdto.InstanceResp, err error)

	InstancePreviewer

	UpdateURL(ctx context.Context, req *presentationdto.UpdateURLReq) (res *presentationdto.InstanceResp, err error)

	DetailTemplateModePort

	PublishRecordPort

	PublishAttemptPort

	ClearOverride(ctx context.Context, req *presentationdto.ClearOverrideReq) (res *presentationdto.InstanceResp, err error)

	MarkStaleByRegistryVersion(ctx context.Context, current string) (ids []string, err error)

	MarkStaleForI18n(ctx context.Context) error

	Get(ctx context.Context, req *presentationdto.GetReq) (res *presentationdto.InstanceResp, err error)

	NavigationPaths(ctx context.Context, projectID, siteID, entityType string) (map[string]string, error)

	List(ctx context.Context, req *presentationdto.ListReq) (list []*presentationdto.InstanceResp, err error)

	Delete(ctx context.Context, req *presentationdto.DeleteReq) (err error)

	EnsureArchiveInstance(ctx context.Context, req *presentationdto.EnsureArchiveReq) (res *presentationdto.EnsureArchiveResp, err error)

	MarkStaleByDependency(ctx context.Context, kind, key string) (ids []string, err error)
	RebuildStale(ctx context.Context, ids []string) error

	ListBlockSourceRefs(ctx context.Context, blockID string) ([]blockcontract.BlockUsage, error)

	ListArtifactHashes(ctx context.Context) (hashes []string, err error)

	// SubmitSiteForm 只收当前激活的表单，受保护页面使用本次访客请求的只读访问判定。
	SubmitSiteForm(ctx context.Context, req *presentationdto.SiteFormSubmitReq, allows func(*publish.GuardMeta, string) bool) error

	FormInbox(ctx context.Context, req *presentationdto.SiteFormInboxQuery) (*SiteFormInbox, error)
	// FormInboxExport 取当前筛选下的全部收件（上限 5000 行）并组装 CSV 字节，供导出下载。
	FormInboxExport(ctx context.Context, req *presentationdto.SiteFormInboxQuery) ([]byte, error)

	UpdateFormSubmissionStatus(ctx context.Context, req *presentationdto.SiteFormInboxStatusFormReq) error

	BulkUpdateFormSubmissionStatus(ctx context.Context, req *presentationdto.SiteFormInboxBulkStatusFormReq) error

	BulkDeleteFormSubmissions(ctx context.Context, req *presentationdto.SiteFormInboxBulkDeleteFormReq) error
	RetryFormNotification(ctx context.Context, req *presentationdto.FormNotificationRetryReq) error
}

// SiteFormProjectOption 是表单收件箱工程筛选可选项。
type SiteFormProjectOption struct {
	ID   string
	Name string
}

// SiteFormInbox 是已核对来源的表单清单及收件列表，不含访客 IP 哈希。
type SiteFormInbox struct {
	SpamEnabled, NotifyEnabled                                              bool
	PageID, ProjectID, ProjectName, Path, Locale, Instance, Status, Keyword string
	SiteID                                                                  string
	Sites                                                                   []SiteFormProjectOption
	Projects                                                                []SiteFormProjectOption
	Forms                                                                   []string
	Rows                                                                    []SiteFormReceipt
	Pagination                                                              pagination.Page
}

// SiteFormReceipt 保存一次提交时的真实字段、值与处理状态。
type SiteFormReceipt struct {
	NotifyEnabled bool `json:"-"`
	IsSpam        bool
	StatusTargets []string `json:"-"`
	Notification  *FormNotificationStatus
	ID            int64
	PagePath      string
	Instance      string
	Status        string
	CreatedAt     time.Time
	Fields        map[string]string
}

// PublishedFormPages 从真实页面记录定位工程、站点及其当前已发布路径。
type PublishedFormPages interface {
	PublishedPagePath(ctx context.Context, projectID, pageID, lang string) (string, error)
	ProjectOfPage(ctx context.Context, pageID string) (string, error)
	SiteOfPage(ctx context.Context, pageID string) (string, error)
}

type ArchiveInstanceEnsurer interface {
	EnsureArchiveInstance(ctx context.Context, req *presentationdto.EnsureArchiveReq) (res *presentationdto.EnsureArchiveResp, err error)
}

type (
	GetReq            = presentationdto.GetReq
	WorkbenchSaveReq  = presentationdto.WorkbenchSaveReq
	SaveOverrideReq   = presentationdto.SaveOverrideReq
	CreateInstanceReq = presentationdto.CreateInstanceReq
	InstanceResp      = presentationdto.InstanceResp
	RebuildReq        = presentationdto.RebuildReq
	GetByEntityReq    = presentationdto.GetByEntityReq

	PreviewInstanceReq  = presentationdto.PreviewInstanceReq
	PreviewInstanceResp = presentationdto.PreviewInstanceResp

	UpdateURLReq     = presentationdto.UpdateURLReq
	EnsureArchiveReq = presentationdto.EnsureArchiveReq

	ReapplyPresetReq    = presentationdto.ReapplyPresetReq
	RollbackDocumentReq = presentationdto.RollbackDocumentReq
	RollbackArtifactReq = presentationdto.RollbackArtifactReq
	ListSnapshotsReq    = presentationdto.ListSnapshotsReq
	CountByTemplateReq  = presentationdto.CountByTemplateReq
)

const (
	RenderModeTemplate = presentationdto.RenderModeTemplate
	RenderModeDocument = presentationdto.RenderModeDocument
)

type PresentationStalePort interface {
	MarkInstanceMenuStaleTx(ctx context.Context, tx *gorm.DB, projectID, kind string, at time.Time) (n int64, err error)

	MarkInstanceNavigationStaleTx(ctx context.Context, tx *gorm.DB, projectID, navigationID string, at time.Time) (n int64, err error)
}

type StaleRebuildPort interface {
	RebuildStaleSync(ctx context.Context, projectID string) (rebuilt int, err error)
}

type BuildQueueEnqueuer interface {
	EnqueuePresentationBuild(ctx context.Context, presentationID, projectID string) error
	EnqueuePresentationBuilds(ctx context.Context, items [][2]string) (int, error)
}

// FormNotificationStatus 交付通知事实与允许动作，不包含SMTP内部错误。
type FormNotificationStatus struct {
	ID, SiteID, State, Recipient, FailureKind, ProviderMessageID string
	Round, Attempts                                              int
	CanRetry, NeedsReview                                        bool
	UpdatedAt                                                    time.Time
}
