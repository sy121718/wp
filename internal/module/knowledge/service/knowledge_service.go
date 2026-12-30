package knowledgeservice

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
	"gorm.io/gorm"

	aicontract "go_wp/internal/module/ai/contract"
	knowledgecontract "go_wp/internal/module/knowledge/contract"
	knowledgedto "go_wp/internal/module/knowledge/dto"
	knowledgeenums "go_wp/internal/module/knowledge/enums"
	knowledgemodel "go_wp/internal/module/knowledge/model"

	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
	"go_wp/pkg/queue"
	"go_wp/pkg/rls"
	"go_wp/pkg/web/actor"
)

func validateUUIDParam(raw string) error {
	if _, err := uuid.Parse(strings.TrimSpace(raw)); err != nil {
		return knowledgeenums.Err(knowledgeenums.ErrKnowledgeInvalid)
	}
	return nil
}

func mapRLSErr(err error) error {
	if errors.Is(err, rls.ErrInvalidProjectID) {
		return knowledgeenums.Err(knowledgeenums.ErrKnowledgeInvalid)
	}
	return err
}

const (
	// TaskKnowledgeBuildSpace 是知识库向量空间异步重建的持久化队列任务类型。
	TaskKnowledgeBuildSpace = "knowledge:space:build"
	buildJobMaxRetry        = 2
	buildJobUniqueTTL       = 30 * time.Minute
)

// BuildSpacePayload 只保存工程与空间标识，绝不把向量结果塞进通用队列 JSON。
type BuildSpacePayload struct {
	ProjectID string `json:"projectId"`
	SpaceID   string `json:"spaceId"`
}

// ErrBuildSuperseded 透出模型层围栏失效错误。
var ErrBuildSuperseded = knowledgemodel.ErrBuildSuperseded

const (
	chunkSize     = 800
	chunkOverlap  = 100
	documentLimit = 1 << 20
	chunkLimit    = 5000
	searchLimit   = 20
	searchMax     = 100

	// BuildSpaceTimeout 是单次向量重建的默认有界总超时。
	BuildSpaceTimeout    = 2 * time.Minute
	buildStatusTimeout   = 5 * time.Second
	buildingStaleTimeout = 15 * time.Minute
)

var (
	docKeyPattern    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,99}$`)
	htmlDocPattern   = regexp.MustCompile(`(?i)<(p|div|h[1-6]|ul|ol|li|table|article|section|br|span)\b`)
	mdHeadingPattern = regexp.MustCompile(`(?m)^#{1,6}\s+`)
	mdFencePattern   = regexp.MustCompile("(?m)^```")
)

// EmbeddingAI 是知识库所需的 AI embedding 端口。
type EmbeddingAI interface {
	Embed(ctx context.Context, req *aicontract.EmbeddingReq) (*aicontract.EmbeddingResult, error)
	ListProviders(ctx context.Context) ([]aicontract.Provider, error)
}

// Service 处理个人、平台与工程知识库。
type Service struct {
	m               *knowledgemodel.Model
	projects        ProjectDirectory
	ai              EmbeddingAI
	canListProjects func(int64) (bool, error)
	canPublish      func(int64) (bool, error)
}

// New 构造知识库服务。
func New(db *gorm.DB, projects ProjectDirectory) *Service {
	return &Service{m: knowledgemodel.New(db), projects: projects}
}

// KnowledgeLinkDeps 是知识库的晚接依赖：embedding 端口缺失时走 keyword/trgm。
type KnowledgeLinkDeps struct {
	AI              EmbeddingAI
	CanListProjects func(int64) (bool, error)
	CanPublish      func(int64) (bool, error)
}

// Link 接齐知识库的晚接端口。
func (s *Service) Link(d KnowledgeLinkDeps) {
	if s == nil {
		return
	}
	if d.AI != nil {
		s.ai = d.AI
	}
	if d.CanListProjects != nil {
		s.canListProjects = d.CanListProjects
	}
	if d.CanPublish != nil {
		s.canPublish = d.CanPublish
	}
}

// Page 返回知识文档库页的工程选择与文档列表。
func (s *Service) Page(ctx context.Context, projectID string) (*knowledgedto.KnowledgePageResp, error) {
	projects, err := s.projectOptions(ctx, projectID)
	if err != nil {
		return nil, err
	}
	selected := strings.TrimSpace(projectID)
	resp := &knowledgedto.KnowledgePageResp{
		Projects: projects, Selected: selected, Documents: []knowledgedto.DocumentRow{},
	}
	var rows []knowledgemodel.DocumentRow
	if selected == "" {
		rows, err = accountTx(ctx, s, false, func(tx *gorm.DB, uid int64) ([]knowledgemodel.DocumentRow, error) {
			return knowledgemodel.ListAccountTx(tx, uid, 200)
		})
	} else {
		rows, err = s.m.ListDocuments(ctx, selected, 200)
	}
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		resp.Documents = append(resp.Documents, knowledgedto.DocumentRow{
			Scope: knowledgeScope(selected, "", row.OwnerID), ID: row.ID, DocKey: row.DocKey, Title: row.Title, DocType: row.DocType,
			VersionNo: row.VersionNo, ChunkCount: row.ChunkCount, SourceURI: row.SourceURI,
			UpdatedAt: row.UpdateTime.Format("2006-01-02 15:04"),
		})
	}
	return resp, nil
}

// RetrievalPage 返回检索测试页的工程选择与检索能力。
func (s *Service) RetrievalPage(ctx context.Context, projectID string) (*knowledgedto.KnowledgeRetrievalPageResp, error) {
	projects, err := s.projectOptions(ctx, projectID)
	if err != nil {
		return nil, err
	}
	selected := strings.TrimSpace(projectID)
	var vectorAvailable bool
	if selected == "" {
		if _, err := accountIdentity(ctx); err != nil {
			return nil, err
		}
	} else {
		vectorAvailable, err = s.m.VectorAvailable(ctx)
		if err != nil {
			return nil, err
		}
	}
	return &knowledgedto.KnowledgeRetrievalPageResp{
		Projects: projects, Selected: selected, VectorAvailable: vectorAvailable,
	}, nil
}

// VectorsPage 返回向量空间页的工程、空间与供应商。
func (s *Service) VectorsPage(ctx context.Context, projectID string, canSave bool) (*knowledgedto.KnowledgeVectorsPageResp, error) {
	projects, err := s.projectOptions(ctx, projectID)
	if err != nil {
		return nil, err
	}
	selected := selectedProject(projects, projectID)
	resp := &knowledgedto.KnowledgeVectorsPageResp{
		Projects: projects, Selected: selected,
		Spaces: []knowledgedto.EmbeddingSpaceRow{}, Providers: []knowledgedto.EmbeddingProviderOption{},
	}
	if selected == "" {
		return resp, nil
	}
	vectorAvailable, err := s.m.VectorAvailable(ctx)
	if err != nil {
		return nil, err
	}
	resp.VectorAvailable = vectorAvailable
	spaces, err := s.m.ListSpaces(ctx, selected)
	if err != nil {
		return nil, err
	}
	for _, space := range spaces {
		resp.Spaces = append(resp.Spaces, knowledgedto.EmbeddingSpaceRow{
			ID: space.ID, SpaceKey: space.SpaceKey, Name: space.Name, ProviderKey: space.ProviderKey,
			Model: space.Model, Dimensions: space.Dimensions, Status: space.Status,
			LastError: space.LastError, Embeddings: space.Embeddings,
			CanBuild: vectorAvailable && s.ai != nil,
		})
	}
	if canSave && vectorAvailable && s.ai != nil {
		providers, err := s.ai.ListProviders(ctx)
		if err != nil {
			return nil, err
		}
		for _, provider := range providers {
			resp.Providers = append(resp.Providers, knowledgedto.EmbeddingProviderOption{ID: provider.ID, Name: provider.DisplayName})
		}
	}
	return resp, nil
}

func selectedProject(projects []knowledgedto.ProjectOption, projectID string) string {
	selected := strings.TrimSpace(projectID)
	if selected == "" && len(projects) > 0 {
		selected = projects[0].ID
	}
	return selected
}

// Import 导入或追加一个文档版本；相同 doc_key 生成新版本。
func (s *Service) Import(ctx context.Context, req *knowledgedto.KnowledgeImportReq) error {
	return s.importDocument(ctx, req, false)
}

func (s *Service) importDocument(ctx context.Context, req *knowledgedto.KnowledgeImportReq, platform bool) error {
	if req == nil {
		return knowledgeenums.Err(knowledgeenums.ErrKnowledgeInvalid)
	}
	projectID := strings.TrimSpace(req.Project)
	title := strings.TrimSpace(req.Title)
	content := strings.TrimSpace(req.Content)
	if title == "" || content == "" || len(content) > documentLimit {
		return knowledgeenums.Err(knowledgeenums.ErrKnowledgeInvalid)
	}
	if err := s.authorizeProject(ctx, projectID); err != nil {
		return err
	}
	docKey := strings.TrimSpace(req.DocKey)
	if docKey == "" {
		docKey = "doc-" + uuid.NewString()
	}
	if !docKeyPattern.MatchString(docKey) {
		return knowledgeenums.Err(knowledgeenums.ErrKnowledgeInvalid)
	}
	hash := sha256.Sum256([]byte(content))
	contentHash := hex.EncodeToString(hash[:])
	sourceURI := strings.TrimSpace(req.SourceURI)
	docType := strings.TrimSpace(req.DocType)
	if docType == "" {
		docType = detectDocType(sourceURI, content)
	}
	doc := &knowledgemodel.Document{
		ID: uuid.NewString(), ProjectID: projectID, DocKey: docKey, DocType: docType,
		Title: title, SourceURI: sourceURI, Visibility: "project", OwnerModule: "knowledge",
	}
	version := &knowledgemodel.Version{
		ID: uuid.NewString(), ProjectID: projectID, Content: content,
		ContentSHA256: contentHash, SourceURI: sourceURI, ObservedAt: s.now(),
	}
	chunks := buildChunks(projectID, content)
	if projectID == "" {
		return s.saveAccount(ctx, platform, doc, version, chunks)
	}
	err := s.m.SaveVersion(ctx, projectID, doc, version, chunks)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return knowledgeenums.Err(knowledgeenums.ErrKnowledgeMissing)
	}
	return err
}

// Delete 软删除文档；后续检索立即不可见。
func (s *Service) Delete(ctx context.Context, projectID, documentID string) error {
	return s.deleteDocument(ctx, projectID, documentID, false)
}

func (s *Service) deleteDocument(ctx context.Context, projectID, documentID string, platform bool) error {
	projectID = strings.TrimSpace(projectID)
	documentID = strings.TrimSpace(documentID)
	if err := validateUUIDParam(documentID); err != nil {
		return err
	}
	var deleted bool
	var err error
	if projectID == "" {
		deleted, err = accountTx(ctx, s, platform, func(tx *gorm.DB, owner int64) (bool, error) {
			return knowledgemodel.DeleteAccountTx(tx, owner, documentID)
		})
	} else {
		if err := s.authorizeProject(ctx, projectID); err != nil {
			return err
		}
		deleted, err = s.m.SoftDelete(ctx, projectID, documentID)
	}
	if err != nil {
		return mapRLSErr(err)
	}
	if !deleted {
		return knowledgeenums.Err(knowledgeenums.ErrKnowledgeMissing)
	}
	return nil
}

// Search 实现跨模块检索契约（S04：按工程与站点隔离，严禁跨站返回其他站点专属资料）。
func (s *Service) Search(ctx context.Context, req knowledgecontract.SearchReq) ([]knowledgecontract.Hit, error) {
	projectID := strings.TrimSpace(req.ProjectID)
	siteID := strings.TrimSpace(req.SiteID)
	query := strings.TrimSpace(req.Query)
	if (projectID == "" && siteID != "") || query == "" {
		return nil, knowledgeenums.Err(knowledgeenums.ErrKnowledgeInvalid)
	}
	// 访客客服和工程后台任务由服务端确定工程。仅允许原有非空工程契约，仍按工程 RLS 和站点条件过滤。
	if projectID != "" && actor.From(ctx).System() && s.projects != nil {
		if err := validateUUIDParam(projectID); err != nil {
			return nil, err
		}
	} else if err := s.authorizeProject(ctx, projectID); err != nil {
		return nil, err
	}
	if siteID != "" {
		if err := validateUUIDParam(siteID); err != nil {
			return nil, err
		}
	}
	limit := req.Limit
	if limit <= 0 {
		limit = searchLimit
	}
	if limit > searchMax {
		limit = searchMax
	}
	preset, err := designPreset(query, siteID)
	if err != nil {
		return nil, err
	}
	var terms []string
	if req.NaturalLanguage && preset == nil {
		terms = chinesePhrases(query)
	}
	search := knowledgemodel.ChunkQuery{Text: query, Limit: limit, ExactDocKey: preset != nil, IncludeTitle: req.NaturalLanguage, Phrases: terms}
	var rows []knowledgemodel.SearchHit
	if projectID == "" {
		rows, err = accountTx(ctx, s, false, func(tx *gorm.DB, uid int64) ([]knowledgemodel.SearchHit, error) {
			return knowledgemodel.SearchAccountTx(tx, uid, search)
		})
	} else {
		rows, err = s.m.SearchChunksScoped(ctx, projectID, siteID, search)
	}
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 && preset != nil {
		return []knowledgecontract.Hit{*preset}, nil
	}
	hits := make([]knowledgecontract.Hit, 0, len(rows))
	for _, row := range rows {
		sid := ""
		if row.SiteID != nil {
			sid = *row.SiteID
		}
		hits = append(hits, knowledgecontract.Hit{
			Scope: knowledgeScope(projectID, sid, row.OwnerID), DocumentID: row.DocumentID, SiteID: sid, SourceType: row.DocType,
			DocKey: row.DocKey, Title: row.Title,
			DocumentVersionID: row.DocumentVersionID, VersionNo: row.VersionNo,
			ChunkID: row.ChunkID, ChunkNo: row.ChunkNo,
			StartOffset: row.StartOffset, EndOffset: row.EndOffset,
			Snippet: snippetOf(row.Content, matchedPhrase(row.Content, query, terms)), ObservedAt: row.ObservedAt,
		})
	}
	return hits, nil
}

// SearchPage 返回页面检索结果；mode=hybrid 时失败会回退 keyword。
func (s *Service) SearchPage(ctx context.Context, projectID, query, mode string) (*knowledgedto.KnowledgeSearchResp, error) {
	if s.canListProjects != nil {
		if _, err := accountIdentity(ctx); err != nil {
			return nil, err
		}
	}
	query = strings.TrimSpace(query)
	keywordHits, err := s.Search(ctx, knowledgecontract.SearchReq{ProjectID: projectID, Query: query, Limit: 20})
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(projectID) != "" && strings.TrimSpace(mode) == "hybrid" && s.ai != nil {
		if vectorHits, verr := s.hybridHits(ctx, projectID, query); verr == nil && len(vectorHits) > 0 {
			keywordHits = mergeKnowledgeHits(vectorHits, keywordHits, 20)
			mode = "hybrid"
		} else {
			mode = "keyword_fallback"
		}
	} else {
		mode = "keyword"
	}
	out := &knowledgedto.KnowledgeSearchResp{
		Query: query, Mode: mode,
		Hits: make([]knowledgedto.SearchHitRow, 0, len(keywordHits)),
	}
	for _, hit := range keywordHits {
		out.Hits = append(out.Hits, knowledgedto.SearchHitRow{
			Scope: hit.Scope, DocumentID: hit.DocumentID, Title: hit.Title, DocKey: hit.DocKey,
			VersionNo: hit.VersionNo, ChunkNo: hit.ChunkNo, StartOffset: hit.StartOffset,
			EndOffset: hit.EndOffset, Snippet: hit.Snippet,
		})
	}
	return out, nil
}

// SaveSpace 创建或更新向量空间；换模型时清空旧向量。
func (s *Service) SaveSpace(ctx context.Context, req *knowledgedto.EmbeddingSpaceSaveReq) error {
	if req == nil || strings.TrimSpace(req.Project) == "" || strings.TrimSpace(req.SpaceKey) == "" ||
		strings.TrimSpace(req.Name) == "" || req.ProviderID <= 0 || strings.TrimSpace(req.Model) == "" {
		return knowledgeenums.Err(knowledgeenums.ErrKnowledgeInvalid)
	}
	if err := s.authorizeProject(ctx, req.Project); err != nil {
		return err
	}
	if s.ai == nil {
		return knowledgeenums.Err(knowledgeenums.ErrKnowledgeDependency)
	}
	available, err := s.m.VectorAvailable(ctx)
	if err != nil {
		return err
	}
	if !available {
		return knowledgeenums.Err(knowledgeenums.ErrKnowledgeDependency)
	}
	providers, err := s.ai.ListProviders(ctx)
	if err != nil {
		return err
	}
	providerKey := ""
	for _, provider := range providers {
		if provider.ID == req.ProviderID {
			providerKey = provider.ProviderKey
			break
		}
	}
	if providerKey == "" {
		return knowledgeenums.Err(knowledgeenums.ErrKnowledgeInvalid)
	}
	projectID := strings.TrimSpace(req.Project)
	spaceKey := strings.TrimSpace(req.SpaceKey)
	existing, err := s.m.SpaceByKey(ctx, projectID, spaceKey)
	if err != nil {
		return err
	}
	space := &knowledgemodel.EmbeddingSpace{
		ID: uuid.NewString(), ProjectID: projectID, SpaceKey: spaceKey, Name: strings.TrimSpace(req.Name),
		ProviderID: req.ProviderID, ProviderKey: providerKey, Model: strings.TrimSpace(req.Model),
		Dimensions: 1536, Distance: "cosine", Normalization: "l2", Status: "inactive",
	}
	resetEmbeddings := false
	if existing != nil {
		space.ID = existing.ID
		if existing.ProviderID == req.ProviderID && existing.Model == space.Model {
			space.Status = existing.Status
		} else {
			resetEmbeddings = true
		}
	}
	return s.m.SaveSpace(ctx, projectID, space, resetEmbeddings)
}

// RegisterTaskHandlers 向全局持久化队列注册知识库向量重建消费者。
func (s *Service) RegisterTaskHandlers() {
	if s == nil {
		return
	}
	queue.Register(TaskKnowledgeBuildSpace, s.handleBuildSpace)
}

func (s *Service) handleBuildSpace(ctx context.Context, raw []byte) error {
	var p BuildSpacePayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return fmt.Errorf("knowledge: 解析构建任务载荷失败: %w", err)
	}
	// worker 任务持有队列租约；重试时可以接管上一次崩溃遗留的 building 占用。
	err := s.buildSpace(ctx, p.ProjectID, p.SpaceID, true)
	if err == nil {
		return nil
	}
	if isPermanentBuildError(err) {
		return nil
	}
	return err
}

func isPermanentBuildError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, ErrBuildSuperseded) {
		return false
	}
	if status, ok := facing.StatusOf(err); ok && status == http.StatusConflict {
		return false
	}
	return errors.Is(err, knowledgeenums.Err(knowledgeenums.ErrKnowledgeInvalid)) ||
		errors.Is(err, knowledgeenums.Err(knowledgeenums.ErrKnowledgeMissing))
}

// EnqueueBuildSpace 校验工程作用域与前置条件后，把构建请求事务性入队到 sys_jobs。
// 同一 (projectId, spaceId) 在活动态由 uq_sys_jobs_unique_key 自动幂等去重，并返回可查询的任务状态。
func (s *Service) EnqueueBuildSpace(ctx context.Context, projectID, spaceID string) (*knowledgedto.BuildSpaceJobResp, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	projectID = strings.TrimSpace(projectID)
	spaceID = strings.TrimSpace(spaceID)
	if projectID == "" || spaceID == "" {
		return nil, knowledgeenums.Err(knowledgeenums.ErrKnowledgeInvalid)
	}
	if err := s.authorizeProject(ctx, projectID); err != nil {
		return nil, err
	}
	if err := validateUUIDParam(spaceID); err != nil {
		return nil, err
	}
	if s.ai == nil {
		return nil, knowledgeenums.Err(knowledgeenums.ErrKnowledgeDependency)
	}
	if !queue.SupportsTxEnqueue() || !queue.IsInited() {
		return nil, facing.WithStatus(
			fmt.Errorf("%w: 知识库向量异步重建需要持久队列（请配置 queue.enabled=true、queue.provider=postgres，并在消费实例开启 queue.run_worker=true）；当前持久任务不支持任务级取消", knowledgeenums.Err(knowledgeenums.ErrKnowledgeDependency)),
			http.StatusServiceUnavailable,
		)
	}
	available, err := s.m.VectorAvailable(ctx)
	if err != nil || !available {
		return nil, knowledgeenums.Err(knowledgeenums.ErrKnowledgeDependency)
	}
	exists, err := s.m.EnqueueSpaceBuildInScope(ctx, projectID, spaceID, func(tx *gorm.DB) error {
		return queue.EnqueueTx(ctx, tx, TaskKnowledgeBuildSpace, BuildSpacePayload{
			ProjectID: projectID,
			SpaceID:   spaceID,
		}, queue.WithUnique(buildJobUniqueTTL), queue.WithMaxRetry(buildJobMaxRetry))
	})
	if err != nil {
		if errors.Is(err, queue.ErrTxEnqueueUnsupported) {
			return nil, knowledgeenums.Err(knowledgeenums.ErrKnowledgeDependency)
		}
		return nil, err
	}
	if !exists {
		return nil, knowledgeenums.Err(knowledgeenums.ErrKnowledgeMissing)
	}
	return s.BuildSpaceStatus(ctx, projectID, spaceID)
}

// BuildSpaceStatus 在工程作用域下查询向量空间状态及最近一条持久构建作业。
func (s *Service) BuildSpaceStatus(ctx context.Context, projectID, spaceID string) (*knowledgedto.BuildSpaceJobResp, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	projectID = strings.TrimSpace(projectID)
	spaceID = strings.TrimSpace(spaceID)
	if projectID == "" || spaceID == "" {
		return nil, knowledgeenums.Err(knowledgeenums.ErrKnowledgeInvalid)
	}
	if err := s.authorizeProject(ctx, projectID); err != nil {
		return nil, err
	}
	if err := validateUUIDParam(spaceID); err != nil {
		return nil, err
	}
	space, err := s.m.SpaceByID(ctx, projectID, spaceID)
	if err != nil {
		return nil, mapRLSErr(err)
	}
	if space == nil {
		return nil, knowledgeenums.Err(knowledgeenums.ErrKnowledgeMissing)
	}
	resp := &knowledgedto.BuildSpaceJobResp{
		ProjectID:   projectID,
		SpaceID:     spaceID,
		SpaceStatus: space.Status,
		LastError:   space.LastError,
		UpdatedAt:   space.UpdateTime.UTC().Format(time.RFC3339),
	}
	job, jerr := s.m.LatestBuildJob(ctx, TaskKnowledgeBuildSpace, projectID, spaceID)
	if jerr != nil {
		return nil, jerr
	}
	if job != nil {
		resp.JobID = job.ID
		resp.JobState = job.State
		resp.Attempt = job.Attempt
		resp.MaxAttempts = job.MaxAttempts
		resp.JobError = job.LastError
	}
	return resp, nil
}

// markSpaceStatusIfClaimedDetached 使用脱离调用方取消信号且带 5s 有界超时的上下文，
// 在 claimTime 围栏仍然有效时收尾空间状态（旧 worker 绝不覆盖新构建）。
func (s *Service) markSpaceStatusIfClaimedDetached(ctx context.Context, projectID, spaceID string, claimTime time.Time, status, errText string) error {
	base := ctx
	if base == nil {
		base = context.Background()
	}
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(base), buildStatusTimeout)
	defer cancel()
	_, err := s.m.MarkSpaceStatusIfClaimed(cleanupCtx, projectID, spaceID, claimTime, status, errText)
	if err != nil {
		logger.Scene("knowledge").
			With("project_id", projectID).
			With("space_id", spaceID).
			With("status", status).
			With("reason", errText).
			Error(err, "脱离取消信号收尾知识空间状态失败")
	}
	return err
}

// BuildSpace 为当前分块生成 embedding 并经 claimTime 围栏原子写入 HNSW 索引表。
func (s *Service) BuildSpace(ctx context.Context, projectID, spaceID string) error {
	if err := s.authorizeProject(ctx, projectID); err != nil {
		return err
	}
	return s.buildSpace(ctx, projectID, spaceID, false)
}

func (s *Service) buildSpace(ctx context.Context, projectID, spaceID string, workerRetry bool) error {
	if ctx == nil {
		ctx = context.Background()
	}
	buildCtx, cancel := context.WithTimeout(ctx, BuildSpaceTimeout)
	defer cancel()

	projectID = strings.TrimSpace(projectID)
	spaceID = strings.TrimSpace(spaceID)
	if projectID == "" || spaceID == "" {
		return knowledgeenums.Err(knowledgeenums.ErrKnowledgeInvalid)
	}
	if err := validateUUIDParam(projectID); err != nil {
		return err
	}
	if err := validateUUIDParam(spaceID); err != nil {
		return err
	}
	if s.ai == nil {
		return knowledgeenums.Err(knowledgeenums.ErrKnowledgeDependency)
	}
	available, err := s.m.VectorAvailable(buildCtx)
	if err != nil || !available {
		return knowledgeenums.Err(knowledgeenums.ErrKnowledgeDependency)
	}
	space, err := s.m.SpaceByID(buildCtx, projectID, spaceID)
	if err != nil {
		return err
	}
	if space == nil {
		return knowledgeenums.Err(knowledgeenums.ErrKnowledgeMissing)
	}
	claimed, claimTime, err := s.m.TryClaimSpaceBuilding(buildCtx, projectID, spaceID, s.now().Add(-buildingStaleTimeout))
	if err != nil {
		return err
	}
	if !claimed {
		// 队列租约过期后重试的 worker 可以接管崩溃遗留的短暂 building，避免任务被吞成成功。
		if workerRetry {
			claimed, claimTime, err = s.m.TakeoverSpaceBuilding(buildCtx, projectID, spaceID, s.now())
			if err != nil {
				return err
			}
		}
		if !claimed {
			return facing.WithStatus(fmt.Errorf("%w: 向量空间正在构建中，请勿重复触发", knowledgeenums.Err(knowledgeenums.ErrKnowledgeInvalid)), http.StatusConflict)
		}
	}
	settled := false
	defer func() {
		if !settled {
			errText := "build_aborted"
			if buildCtx.Err() != nil {
				errText = "build_canceled"
			}
			_ = s.markSpaceStatusIfClaimedDetached(ctx, projectID, spaceID, claimTime, "inactive", errText)
		}
	}()

	const maxBuildChunks = 5000
	chunks, err := s.m.ListCurrentChunks(buildCtx, projectID, maxBuildChunks+1)
	if err != nil {
		settled = true
		_ = s.markSpaceStatusIfClaimedDetached(ctx, projectID, spaceID, claimTime, "inactive", "chunk_read_failed")
		return err
	}
	if len(chunks) > maxBuildChunks {
		settled = true
		_ = s.markSpaceStatusIfClaimedDetached(ctx, projectID, spaceID, claimTime, "inactive", "chunk_limit_exceeded")
		return fmt.Errorf("%w: 当前分块超过单次重建上限 %d，已拒绝标记为 active", knowledgeenums.Err(knowledgeenums.ErrKnowledgeInvalid), maxBuildChunks)
	}
	if len(chunks) == 0 {
		settled = true
		_ = s.markSpaceStatusIfClaimedDetached(ctx, projectID, spaceID, claimTime, "inactive", "no_chunks")
		return knowledgeenums.Err(knowledgeenums.ErrKnowledgeInvalid)
	}
	const batchSize = 32
	rows := make([]knowledgemodel.ChunkEmbedding, 0, len(chunks))
	for start := 0; start < len(chunks); start += batchSize {
		if cerr := buildCtx.Err(); cerr != nil {
			settled = true
			_ = s.markSpaceStatusIfClaimedDetached(ctx, projectID, spaceID, claimTime, "inactive", "build_canceled")
			return cerr
		}
		end := start + batchSize
		if end > len(chunks) {
			end = len(chunks)
		}
		inputs := make([]string, 0, end-start)
		for _, chunk := range chunks[start:end] {
			inputs = append(inputs, chunk.Content)
		}
		embedded, eerr := s.ai.Embed(buildCtx, &aicontract.EmbeddingReq{
			ProviderID: space.ProviderID, Model: space.Model, Input: inputs,
		})
		if eerr != nil || embedded == nil || len(embedded.Vectors) != len(inputs) {
			errText := "embedding_failed"
			if buildCtx.Err() != nil {
				errText = "build_canceled"
			}
			settled = true
			_ = s.markSpaceStatusIfClaimedDetached(ctx, projectID, spaceID, claimTime, "inactive", errText)
			if eerr != nil {
				return eerr
			}
			return knowledgeenums.Err(knowledgeenums.ErrKnowledgeDependency)
		}
		for i, vector := range embedded.Vectors {
			if len(vector) != 1536 {
				settled = true
				_ = s.markSpaceStatusIfClaimedDetached(ctx, projectID, spaceID, claimTime, "inactive", "dimension_mismatch")
				return knowledgeenums.Err(knowledgeenums.ErrKnowledgeInvalid)
			}
			rows = append(rows, knowledgemodel.ChunkEmbedding{
				ChunkID: chunks[start+i].ID, DocumentVersionID: chunks[start+i].DocumentVersionID,
				Vector: vectorLiteral(normalizeVector(vector)),
			})
		}
	}
	if cerr := buildCtx.Err(); cerr != nil {
		settled = true
		_ = s.markSpaceStatusIfClaimedDetached(ctx, projectID, spaceID, claimTime, "inactive", "build_canceled")
		return cerr
	}
	settled = true
	if err := s.m.ReplaceEmbeddingsIfClaimed(buildCtx, projectID, spaceID, claimTime, rows); err != nil {
		if errors.Is(err, ErrBuildSuperseded) {
			return err
		}
		errText := "write_failed"
		if buildCtx.Err() != nil {
			errText = "build_canceled"
		}
		_ = s.markSpaceStatusIfClaimedDetached(ctx, projectID, spaceID, claimTime, "inactive", errText)
		return err
	}
	return nil
}

func (s *Service) hybridHits(ctx context.Context, projectID, query string) ([]knowledgecontract.Hit, error) {
	space, err := s.m.ActiveSpace(ctx, projectID)
	if err != nil || space == nil {
		return nil, knowledgeenums.Err(knowledgeenums.ErrKnowledgeInvalid)
	}
	embedded, err := s.ai.Embed(ctx, &aicontract.EmbeddingReq{
		ProviderID: space.ProviderID, Model: space.Model, Input: []string{query},
	})
	if err != nil || embedded == nil || len(embedded.Vectors) != 1 || len(embedded.Vectors[0]) != 1536 {
		return nil, knowledgeenums.Err(knowledgeenums.ErrKnowledgeDependency)
	}
	rows, err := s.m.VectorSearch(ctx, projectID, space.ID, vectorLiteral(normalizeVector(embedded.Vectors[0])), 20)
	if err != nil {
		return nil, err
	}
	hits := make([]knowledgecontract.Hit, 0, len(rows))
	for _, row := range rows {
		hits = append(hits, knowledgecontract.Hit{
			Scope: "project", DocumentID: row.DocumentID, DocKey: row.DocKey, Title: row.Title,
			DocumentVersionID: row.DocumentVersionID, VersionNo: row.VersionNo,
			ChunkID: row.ChunkID, ChunkNo: row.ChunkNo, StartOffset: row.StartOffset,
			EndOffset: row.EndOffset, Snippet: snippetOf(row.Content, query),
		})
	}
	return hits, nil
}

func mergeKnowledgeHits(primary, secondary []knowledgecontract.Hit, limit int) []knowledgecontract.Hit {
	seen := map[string]bool{}
	out := make([]knowledgecontract.Hit, 0, limit)
	for _, hit := range append(primary, secondary...) {
		if seen[hit.ChunkID] {
			continue
		}
		seen[hit.ChunkID] = true
		out = append(out, hit)
		if len(out) >= limit {
			break
		}
	}
	return out
}

func normalizeVector(vector []float64) []float64 {
	var sum float64
	for _, value := range vector {
		sum += value * value
	}
	if sum == 0 {
		return vector
	}
	norm := math.Sqrt(sum)
	out := make([]float64, len(vector))
	for i, value := range vector {
		out[i] = value / norm
	}
	return out
}

func vectorLiteral(vector []float64) string {
	var builder strings.Builder
	builder.WriteByte('[')
	for i, value := range vector {
		if i > 0 {
			builder.WriteByte(',')
		}
		builder.WriteString(strconv.FormatFloat(value, 'f', 8, 64))
	}
	builder.WriteByte(']')
	return builder.String()
}

// detectDocType 在导入时自动识别文档类型；来源扩展名优先，再看正文形态。
func detectDocType(sourceURI, content string) string {
	if sourceURI != "" {
		if parsed, err := url.Parse(sourceURI); err == nil {
			switch strings.ToLower(path.Ext(parsed.Path)) {
			case ".md", ".markdown":
				return "markdown"
			case ".html", ".htm":
				return "html"
			case ".json":
				return "json"
			case ".csv":
				return "csv"
			case ".txt":
				return "text"
			case ".pdf":
				return "pdf"
			case ".docx":
				return "docx"
			}
		}
	}
	trimmed := strings.TrimSpace(content)
	if (strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[")) && json.Valid([]byte(trimmed)) {
		return "json"
	}
	if htmlDocPattern.MatchString(trimmed) {
		return "html"
	}
	if mdHeadingPattern.MatchString(trimmed) || mdFencePattern.MatchString(trimmed) {
		return "markdown"
	}
	return "text"
}

func buildChunks(projectID, content string) []knowledgemodel.Chunk {
	runes := []rune(content)
	if len(runes) == 0 {
		return nil
	}
	chunks := make([]knowledgemodel.Chunk, 0, (len(runes)+chunkSize-1)/chunkSize)
	for start := 0; start < len(runes) && len(chunks) < chunkLimit; {
		end := start + chunkSize
		if end > len(runes) {
			end = len(runes)
		}
		chunks = append(chunks, knowledgemodel.Chunk{
			ID: uuid.NewString(), ProjectID: projectID,
			ChunkNo: len(chunks), Content: string(runes[start:end]),
			StartOffset: start, EndOffset: end,
		})
		if end == len(runes) {
			break
		}
		start = end - chunkOverlap
	}
	return chunks
}

// snippetOf 在原始 rune 序列上按大小写不敏感匹配定位摘要窗口，避免 strings.ToLower 改变 rune 长度导致切片 panic。
// 短语只由连续汉字组成。优先三字组合，并在较长的问题中等距选取，避免仅命中开头的请求用语。
func chinesePhrases(query string) []string {
	const perSize = 12
	segments := strings.FieldsFunc(query, func(r rune) bool { return !unicode.Is(unicode.Han, r) })
	seen := make(map[string]bool)
	var terms []string
	for _, n := range []int{3, 2} {
		var group []string
		for _, segment := range segments {
			chars := []rune(segment)
			for i := 0; i+n <= len(chars); i++ {
				part := string(chars[i : i+n])
				switch part {
				case "参考", "请问", "帮我", "如何", "一下", "我们", "根据", "请帮", "帮忙", "提供", "使用":
					continue
				}
				if !seen[part] {
					group = append(group, part)
					seen[part] = true
				}
			}
		}
		if len(group) <= perSize {
			terms = append(terms, group...)
			continue
		}
		for i := range perSize {
			terms = append(terms, group[i*(len(group)-1)/(perSize-1)])
		}
	}
	return terms
}

func matchedPhrase(content, query string, terms []string) string {
	if len(terms) == 0 || strings.Contains(strings.ToLower(content), strings.ToLower(query)) {
		return query
	}
	for _, term := range terms {
		if strings.Contains(content, term) {
			return term
		}
	}
	return query
}

func snippetOf(content, query string) string {
	runes := []rune(content)
	if len(runes) == 0 {
		return ""
	}
	queryRunes := []rune(query)
	index := 0
	if len(queryRunes) > 0 && len(queryRunes) <= len(runes) {
		for i := 0; i+len(queryRunes) <= len(runes); i++ {
			if runesEqualFold(runes[i:i+len(queryRunes)], queryRunes) {
				index = i
				break
			}
		}
	}
	start := index - 100
	if start < 0 || start >= len(runes) {
		start = 0
	}
	end := start + 240
	if end > len(runes) {
		end = len(runes)
	}
	return string(runes[start:end])
}

func runesEqualFold(a, b []rune) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		ra, rb := a[i], b[i]
		if ra == rb || unicode.ToLower(ra) == unicode.ToLower(rb) {
			continue
		}
		if !runeSimpleFoldEqual(ra, rb) {
			return false
		}
	}
	return true
}

func runeSimpleFoldEqual(a, b rune) bool {
	if a == b {
		return true
	}
	for f := unicode.SimpleFold(a); f != a; f = unicode.SimpleFold(f) {
		if f == b {
			return true
		}
	}
	return false
}

func (s *Service) now() time.Time { return time.Now().UTC() }
