package knowledgeservice

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	knowledgecontract "go_wp/internal/module/knowledge/contract"
	knowledgedto "go_wp/internal/module/knowledge/dto"
	knowledgeenums "go_wp/internal/module/knowledge/enums"
	knowledgemodel "go_wp/internal/module/knowledge/model"
	projectcontract "go_wp/internal/module/project/contract"
)

const (
	chunkSize     = 800
	chunkOverlap  = 100
	documentLimit = 1 << 20
	chunkLimit    = 5000
	searchLimit   = 20
	searchMax     = 100
)

var docKeyPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,99}$`)

// Service 是工程级知识库。
type Service struct {
	m        *knowledgemodel.Model
	projects projectcontract.ProjectService
}

// New 构造知识库服务。
func New(db *gorm.DB, projects projectcontract.ProjectService) *Service {
	return &Service{m: knowledgemodel.New(db), projects: projects}
}

// Page 返回知识库页的工程选择与文档列表。
func (s *Service) Page(ctx context.Context, projectID string) (*knowledgedto.KnowledgePageResp, error) {
	projects, err := s.projectOptions(ctx)
	if err != nil {
		return nil, err
	}
	selected := strings.TrimSpace(projectID)
	if selected == "" && len(projects) > 0 {
		selected = projects[0].ID
	}
	resp := &knowledgedto.KnowledgePageResp{Projects: projects, Selected: selected, Documents: []knowledgedto.DocumentRow{}}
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
	docType := strings.TrimSpace(req.DocType)
	if docType == "" {
		docType = "doc"
	}
	sourceURI := strings.TrimSpace(req.SourceURI)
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

// SearchPage 返回页面检索结果。
func (s *Service) SearchPage(ctx context.Context, projectID, query string) (*knowledgedto.KnowledgeSearchResp, error) {
	hits, err := s.Search(ctx, knowledgecontract.SearchReq{ProjectID: projectID, Query: query, Limit: 20})
	if err != nil {
		return nil, err
	}
	out := &knowledgedto.KnowledgeSearchResp{Query: strings.TrimSpace(query), Hits: make([]knowledgedto.SearchHitRow, 0, len(hits))}
	for _, hit := range hits {
		out.Hits = append(out.Hits, knowledgedto.SearchHitRow{
			DocumentID: hit.DocumentID, Title: hit.Title, DocKey: hit.DocKey,
			VersionNo: hit.VersionNo, ChunkNo: hit.ChunkNo, StartOffset: hit.StartOffset,
			EndOffset: hit.EndOffset, Snippet: hit.Snippet,
		})
	}
	return out, nil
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
