package knowledgeservice

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"math"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	aicontract "go_wp/internal/module/ai/contract"
	knowledgecontract "go_wp/internal/module/knowledge/contract"
	knowledgedto "go_wp/internal/module/knowledge/dto"
	knowledgeenums "go_wp/internal/module/knowledge/enums"
	knowledgemodel "go_wp/internal/module/knowledge/model"
	projectcontract "go_wp/internal/module/project/contract"
	json "go_wp/pkg/jsonx"
)

const (
	chunkSize     = 800
	chunkOverlap  = 100
	documentLimit = 1 << 20
	chunkLimit    = 5000
	searchLimit   = 20
	searchMax     = 100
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

// Service 是工程级知识库。
type Service struct {
	m        *knowledgemodel.Model
	projects projectcontract.ProjectLister
	ai       EmbeddingAI
}

// New 构造知识库服务。
func New(db *gorm.DB, projects projectcontract.ProjectLister) *Service {
	return &Service{m: knowledgemodel.New(db), projects: projects}
}

// KnowledgeLinkDeps 是知识库的晚接依赖：embedding 端口缺失时走 keyword/trgm。
type KnowledgeLinkDeps struct {
	AI EmbeddingAI
}

// Link 接齐知识库的晚接端口。
func (s *Service) Link(d KnowledgeLinkDeps) {
	if s == nil || d.AI == nil {
		return
	}
	s.ai = d.AI
}

// Page 返回知识文档库页的工程选择与文档列表。
func (s *Service) Page(ctx context.Context, projectID string) (*knowledgedto.KnowledgePageResp, error) {
	projects, err := s.projectOptions(ctx)
	if err != nil {
		return nil, err
	}
	selected := selectedProject(projects, projectID)
	resp := &knowledgedto.KnowledgePageResp{
		Projects: projects, Selected: selected, Documents: []knowledgedto.DocumentRow{},
	}
	if selected == "" {
		return resp, nil
	}
	rows, err := s.m.ListDocuments(ctx, selected, 200)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		resp.Documents = append(resp.Documents, knowledgedto.DocumentRow{
			ID: row.ID, DocKey: row.DocKey, Title: row.Title, DocType: row.DocType,
			VersionNo: row.VersionNo, ChunkCount: row.ChunkCount, SourceURI: row.SourceURI,
			UpdatedAt: row.UpdateTime.Format("2006-01-02 15:04"),
		})
	}
	return resp, nil
}

// RetrievalPage 返回检索测试页的工程选择与检索能力。
func (s *Service) RetrievalPage(ctx context.Context, projectID string) (*knowledgedto.KnowledgeRetrievalPageResp, error) {
	projects, err := s.projectOptions(ctx)
	if err != nil {
		return nil, err
	}
	selected := selectedProject(projects, projectID)
	vectorAvailable, _ := s.m.VectorAvailable(ctx)
	return &knowledgedto.KnowledgeRetrievalPageResp{
		Projects: projects, Selected: selected, VectorAvailable: vectorAvailable,
	}, nil
}

// VectorsPage 返回向量空间页的工程、空间与供应商。
func (s *Service) VectorsPage(ctx context.Context, projectID string) (*knowledgedto.KnowledgeVectorsPageResp, error) {
	projects, err := s.projectOptions(ctx)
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
	vectorAvailable, _ := s.m.VectorAvailable(ctx)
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
	if s.ai != nil {
		providers, perr := s.ai.ListProviders(ctx)
		if perr == nil {
			for _, provider := range providers {
				models := make([]string, 0, len(provider.Models))
				for _, model := range provider.Models {
					models = append(models, model.ID)
				}
				resp.Providers = append(resp.Providers, knowledgedto.EmbeddingProviderOption{
					ID: provider.ID, Name: provider.DisplayName, Models: models,
				})
			}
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

func (s *Service) projectOptions(ctx context.Context) ([]knowledgedto.ProjectOption, error) {
	if s.projects == nil {
		return nil, nil
	}
	list, err := s.projects.List(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]knowledgedto.ProjectOption, 0, len(list))
	for _, project := range list {
		out = append(out, knowledgedto.ProjectOption{ID: project.ID, Name: project.Name})
	}
	return out, nil
}

// Import 导入或追加一个文档版本；相同 doc_key 生成新版本。
func (s *Service) Import(ctx context.Context, req *knowledgedto.KnowledgeImportReq) error {
	if req == nil {
		return knowledgeenums.Err(knowledgeenums.ErrKnowledgeInvalid)
	}
	projectID := strings.TrimSpace(req.Project)
	title := strings.TrimSpace(req.Title)
	content := strings.TrimSpace(req.Content)
	if projectID == "" || title == "" || content == "" || len(content) > documentLimit {
		return knowledgeenums.Err(knowledgeenums.ErrKnowledgeInvalid)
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
	existing, err := s.m.DocumentByKey(ctx, projectID, docKey)
	if err != nil {
		return err
	}
	if existing != nil && existing.DeletedAt == nil {
		current, err := s.m.CurrentVersion(ctx, projectID, existing.ID)
		if err != nil {
			return err
		}
		if current != nil && current.ContentSHA256 == contentHash {
			return nil
		}
	}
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
	return s.m.SaveVersion(ctx, projectID, doc, version, chunks)
}

// Delete 软删除文档；后续检索立即不可见。
func (s *Service) Delete(ctx context.Context, projectID, documentID string) error {
	projectID = strings.TrimSpace(projectID)
	documentID = strings.TrimSpace(documentID)
	if projectID == "" || documentID == "" {
		return knowledgeenums.Err(knowledgeenums.ErrKnowledgeInvalid)
	}
	deleted, err := s.m.SoftDelete(ctx, projectID, documentID)
	if err != nil {
		return err
	}
	if !deleted {
		return knowledgeenums.Err(knowledgeenums.ErrKnowledgeMissing)
	}
	return nil
}

// Search 实现跨模块检索契约。
func (s *Service) Search(ctx context.Context, req knowledgecontract.SearchReq) ([]knowledgecontract.Hit, error) {
	projectID := strings.TrimSpace(req.ProjectID)
	query := strings.TrimSpace(req.Query)
	if projectID == "" || query == "" {
		return nil, knowledgeenums.Err(knowledgeenums.ErrKnowledgeInvalid)
	}
	limit := req.Limit
	if limit <= 0 {
		limit = searchLimit
	}
	if limit > searchMax {
		limit = searchMax
	}
	rows, err := s.m.SearchChunks(ctx, projectID, query, limit)
	if err != nil {
		return nil, err
	}
	hits := make([]knowledgecontract.Hit, 0, len(rows))
	for _, row := range rows {
		hits = append(hits, knowledgecontract.Hit{
			DocumentID: row.DocumentID, DocKey: row.DocKey, Title: row.Title,
			DocumentVersionID: row.DocumentVersionID, VersionNo: row.VersionNo,
			ChunkID: row.ChunkID, ChunkNo: row.ChunkNo,
			StartOffset: row.StartOffset, EndOffset: row.EndOffset,
			Snippet: snippetOf(row.Content, query),
		})
	}
	return hits, nil
}

// SearchPage 返回页面检索结果；mode=hybrid 时失败会回退 keyword。
func (s *Service) SearchPage(ctx context.Context, projectID, query, mode string) (*knowledgedto.KnowledgeSearchResp, error) {
	query = strings.TrimSpace(query)
	keywordHits, err := s.Search(ctx, knowledgecontract.SearchReq{ProjectID: projectID, Query: query, Limit: 20})
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(mode) == "hybrid" && s.ai != nil {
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
			DocumentID: hit.DocumentID, Title: hit.Title, DocKey: hit.DocKey,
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

// BuildSpace 为当前分块生成 embedding 并写入 HNSW 索引表。
func (s *Service) BuildSpace(ctx context.Context, projectID, spaceID string) error {
	projectID = strings.TrimSpace(projectID)
	spaceID = strings.TrimSpace(spaceID)
	if projectID == "" || spaceID == "" {
		return knowledgeenums.Err(knowledgeenums.ErrKnowledgeInvalid)
	}
	if s.ai == nil {
		return knowledgeenums.Err(knowledgeenums.ErrKnowledgeDependency)
	}
	available, err := s.m.VectorAvailable(ctx)
	if err != nil || !available {
		return knowledgeenums.Err(knowledgeenums.ErrKnowledgeDependency)
	}
	space, err := s.m.SpaceByID(ctx, projectID, spaceID)
	if err != nil {
		return err
	}
	if space == nil {
		return knowledgeenums.Err(knowledgeenums.ErrKnowledgeMissing)
	}
	chunks, err := s.m.ListCurrentChunks(ctx, projectID, 5000)
	if err != nil {
		return err
	}
	if len(chunks) == 0 {
		return knowledgeenums.Err(knowledgeenums.ErrKnowledgeInvalid)
	}
	_ = s.m.MarkSpaceStatus(ctx, projectID, spaceID, "building", "")
	const batchSize = 32
	rows := make([]knowledgemodel.ChunkEmbedding, 0, len(chunks))
	for start := 0; start < len(chunks); start += batchSize {
		end := start + batchSize
		if end > len(chunks) {
			end = len(chunks)
		}
		inputs := make([]string, 0, end-start)
		for _, chunk := range chunks[start:end] {
			inputs = append(inputs, chunk.Content)
		}
		embedded, eerr := s.ai.Embed(ctx, &aicontract.EmbeddingReq{
			ProviderID: space.ProviderID, Model: space.Model, Input: inputs,
		})
		if eerr != nil || embedded == nil || len(embedded.Vectors) != len(inputs) {
			_ = s.m.MarkSpaceStatus(ctx, projectID, spaceID, "inactive", "embedding_failed")
			if eerr != nil {
				return eerr
			}
			return knowledgeenums.Err(knowledgeenums.ErrKnowledgeDependency)
		}
		for i, vector := range embedded.Vectors {
			if len(vector) != 1536 {
				_ = s.m.MarkSpaceStatus(ctx, projectID, spaceID, "inactive", "dimension_mismatch")
				return knowledgeenums.Err(knowledgeenums.ErrKnowledgeInvalid)
			}
			rows = append(rows, knowledgemodel.ChunkEmbedding{
				ChunkID: chunks[start+i].ID, DocumentVersionID: chunks[start+i].DocumentVersionID,
				Vector: vectorLiteral(normalizeVector(vector)),
			})
		}
	}
	if err := s.m.ReplaceEmbeddings(ctx, projectID, spaceID, rows); err != nil {
		_ = s.m.MarkSpaceStatus(ctx, projectID, spaceID, "inactive", "write_failed")
		return err
	}
	return s.m.MarkSpaceStatus(ctx, projectID, spaceID, "active", "")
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
			DocumentID: row.DocumentID, DocKey: row.DocKey, Title: row.Title,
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

func snippetOf(content, query string) string {
	runes := []rune(content)
	queryRunes := []rune(strings.ToLower(query))
	lower := []rune(strings.ToLower(content))
	index := -1
	if len(queryRunes) > 0 {
		for i := 0; i+len(queryRunes) <= len(lower); i++ {
			match := true
			for j := range queryRunes {
				if lower[i+j] != queryRunes[j] {
					match = false
					break
				}
			}
			if match {
				index = i
				break
			}
		}
	}
	if index < 0 {
		index = 0
	}
	start := index - 100
	if start < 0 {
		start = 0
	}
	end := start + 240
	if end > len(runes) {
		end = len(runes)
	}
	return string(runes[start:end])
}

func (s *Service) now() time.Time { return time.Now().UTC() }
