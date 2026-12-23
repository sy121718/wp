package blueprintservice

import (
	"context"
	"errors"
	json "go_wp/pkg/jsonx"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	blueprintcontract "go_wp/internal/module/blueprint/contract"
	blueprintdto "go_wp/internal/module/blueprint/dto"
	blueprintenums "go_wp/internal/module/blueprint/enums"
	blueprintmodel "go_wp/internal/module/blueprint/model"
	"go_wp/pkg/builder"
)

type Service struct {
	m *blueprintmodel.Model
}

// NewService 接数据库句柄，在本模块内组合 Model。
func NewService(db *gorm.DB) *Service { return &Service{m: blueprintmodel.NewModel(db)} }

var _ blueprintcontract.BlueprintService = (*Service)(nil)

func (s *Service) Create(ctx context.Context, req *blueprintdto.CreateReq) (res *blueprintdto.BlueprintResp, err error) {
	if req == nil || req.Name == "" {
		return nil, blueprintenums.Err(blueprintenums.ErrInvalidParam)
	}
	if !blueprintmodel.IsValidKind(req.Kind) {
		return nil, blueprintenums.Err(blueprintenums.ErrInvalidKind)
	}

	doc, err := validateDocument(req.DraftDocument)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	e := &blueprintmodel.BlueprintEntity{
		ID: uuid.NewString(), Name: req.Name, Kind: req.Kind,
		DraftDocument: doc, DraftVersion: 1, CreatedAt: now, UpdatedAt: now,
		ProjectID: nil, Visibility: "public", Status: "active",
	}

	if err = s.m.CreateWithVersion(ctx, e, &blueprintmodel.VersionEntity{
		ID: uuid.NewString(), BlueprintID: e.ID, Version: 1, Document: doc, CreatedAt: now,
		ProjectID: nil, Visibility: "public",
	}); err != nil {
		return nil, err
	}
	return toResp(e), nil
}

func (s *Service) Update(ctx context.Context, req *blueprintdto.UpdateReq) (res *blueprintdto.BlueprintResp, err error) {
	if req == nil || req.ID == "" {
		return nil, blueprintenums.Err(blueprintenums.ErrInvalidParam)
	}
	e, err := s.m.Get(ctx, req.ID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, blueprintenums.Err(blueprintenums.ErrNotFound)
		}
		return nil, err
	}
	if req.ExpectedVersion > 0 && req.ExpectedVersion != e.DraftVersion {
		return nil, blueprintenums.DraftVersionConflict()
	}
	doc, err := validateDocument(req.DraftDocument)
	if err != nil {
		return nil, err
	}
	expectedVersion := e.DraftVersion
	e.DraftDocument = doc
	e.DraftVersion = expectedVersion + 1
	e.UpdatedAt = time.Now().UTC()

	if err = s.m.SaveWithVersion(ctx, expectedVersion, e, &blueprintmodel.VersionEntity{
		ID: uuid.NewString(), BlueprintID: e.ID, Version: e.DraftVersion, Document: doc, CreatedAt: e.UpdatedAt,
		ProjectID: e.ProjectID, Visibility: e.Visibility,
	}); err != nil {
		if errors.Is(err, blueprintmodel.ErrDraftVersionConflict) {
			return nil, blueprintenums.DraftVersionConflict()
		}
		return nil, err
	}
	return toResp(e), nil
}

func (s *Service) Publish(ctx context.Context, req *blueprintdto.PublishReq) (res *blueprintdto.BlueprintResp, err error) {
	if req == nil || req.ID == "" {
		return nil, blueprintenums.Err(blueprintenums.ErrInvalidParam)
	}
	e, err := s.m.Get(ctx, req.ID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, blueprintenums.Err(blueprintenums.ErrNotFound)
		}
		return nil, err
	}

	if _, err = s.m.GetVersion(ctx, e.ID, e.DraftVersion); err == nil {
		return toResp(e), nil
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	now := time.Now().UTC()
	if err = s.m.CreateVersion(ctx, &blueprintmodel.VersionEntity{
		ID: uuid.NewString(), BlueprintID: e.ID, Version: e.DraftVersion, Document: e.DraftDocument, CreatedAt: now,
		ProjectID: e.ProjectID, Visibility: e.Visibility,
	}); err != nil {
		return nil, err
	}
	return toResp(e), nil
}

func (s *Service) Get(ctx context.Context, req *blueprintdto.GetReq) (res *blueprintdto.BlueprintResp, err error) {
	if req == nil || req.ID == "" {
		return nil, blueprintenums.Err(blueprintenums.ErrInvalidParam)
	}
	e, err := s.m.Get(ctx, req.ID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, blueprintenums.Err(blueprintenums.ErrNotFound)
		}
		return nil, err
	}
	return toResp(e), nil
}

func (s *Service) List(ctx context.Context, req *blueprintdto.ListReq) (list []*blueprintdto.BlueprintResp, err error) {
	if req == nil {
		req = &blueprintdto.ListReq{}
	}
	if req.Kind != "" && !blueprintmodel.IsValidKind(req.Kind) {
		return nil, blueprintenums.Err(blueprintenums.ErrInvalidKind)
	}
	rows, err := s.m.List(ctx, req.Kind)
	if err != nil {
		return nil, err
	}
	out := make([]*blueprintdto.BlueprintResp, 0, len(rows))
	for _, r := range rows {
		out = append(out, toResp(r))
	}
	return out, nil
}

func (s *Service) Delete(ctx context.Context, req *blueprintdto.DeleteReq) (err error) {
	if req == nil || req.ID == "" {
		return blueprintenums.Err(blueprintenums.ErrInvalidParam)
	}
	e, err := s.m.Get(ctx, req.ID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return blueprintenums.Err(blueprintenums.ErrNotFound)
		}
		return err
	}
	return s.m.DeleteScoped(ctx, e.ID, e.Visibility, e.ProjectID)
}

func (s *Service) InitPageDocument(ctx context.Context, blueprintID string) (doc json.RawMessage, err error) {
	if strings.TrimSpace(blueprintID) == "" {
		return nil, blueprintenums.Err(blueprintenums.ErrInvalidParam)
	}
	ver, err := s.m.LatestVersion(ctx, blueprintID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, blueprintenums.Err(blueprintenums.ErrNotFound)
		}
		return nil, err
	}
	page, err := builder.ParsePage(ver.Document)
	if err != nil {
		return nil, blueprintenums.Err(blueprintenums.ErrDataInvalid)
	}

	cloned := builder.ClonePageWithNewIDs(page)
	out, err := json.Marshal(cloned)
	if err != nil {
		return nil, blueprintenums.Err(blueprintenums.ErrDataInvalid)
	}
	return out, nil
}

// ListVisibleForProject 仅返回公共蓝图与当前工程私有蓝图。
func (s *Service) ListVisibleForProject(ctx context.Context, projectID, kind string) ([]*blueprintdto.BlueprintResp, error) {
	if kind != "" && !blueprintmodel.IsValidKind(kind) {
		return nil, blueprintenums.Err(blueprintenums.ErrInvalidKind)
	}
	rows, err := s.m.ListVisible(ctx, strings.TrimSpace(projectID), kind)
	if err != nil {
		return nil, err
	}
	out := make([]*blueprintdto.BlueprintResp, 0, len(rows))
	for _, r := range rows {
		out = append(out, toResp(r))
	}
	return out, nil
}

// CreatePrivateFromPage 将源页指定草稿快照另存为当前工程私有蓝图（清除源页身份、脚本与主题固化）。
func (s *Service) CreatePrivateFromPage(ctx context.Context, projectID, name, kind string, doc json.RawMessage) (*blueprintdto.BlueprintResp, error) {
	projectID = strings.TrimSpace(projectID)
	name = strings.TrimSpace(name)
	if projectID == "" || name == "" {
		return nil, blueprintenums.Err(blueprintenums.ErrInvalidParam)
	}
	if !blueprintmodel.IsValidKind(kind) {
		return nil, blueprintenums.Err(blueprintenums.ErrInvalidKind)
	}
	sanitized, err := stripPageSiteBindings(doc)
	if err != nil {
		return nil, err
	}
	cleaned, err := validateDocument(sanitized)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	pid := projectID
	e := &blueprintmodel.BlueprintEntity{
		ID:            uuid.NewString(),
		Name:          name,
		Kind:          kind,
		DraftDocument: cleaned,
		DraftVersion:  1,
		CreatedAt:     now,
		UpdatedAt:     now,
		ProjectID:     &pid,
		Visibility:    "private",
		Status:        "active",
	}
	v := &blueprintmodel.VersionEntity{
		ID:          uuid.NewString(),
		BlueprintID: e.ID,
		Version:     1,
		Document:    cleaned,
		CreatedAt:   now,
		ProjectID:   &pid,
		Visibility:  "private",
	}
	if err := s.m.CreateWithVersion(ctx, e, v); err != nil {
		return nil, err
	}
	return toResp(e), nil
}

// InitPageDocumentForProject 按工程可见性初始化新页面草稿（公共或本工程私有蓝图），重建独立节点 ID。
func (s *Service) InitPageDocumentForProject(ctx context.Context, projectID, versionID string) (json.RawMessage, error) {
	if strings.TrimSpace(projectID) == "" || strings.TrimSpace(versionID) == "" {
		return nil, blueprintenums.Err(blueprintenums.ErrInvalidParam)
	}
	ver, err := s.m.GetVisibleVersion(ctx, strings.TrimSpace(projectID), strings.TrimSpace(versionID))
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, blueprintenums.Err(blueprintenums.ErrNotFound)
		}
		return nil, err
	}
	return cloneVersionDoc(ver)
}

// InitLatestPageDocumentForProject 按工程可见性读取蓝图最新版本并初始化新页面草稿（公共或本工程私有蓝图）。
func (s *Service) InitLatestPageDocumentForProject(ctx context.Context, projectID, blueprintID string) (json.RawMessage, error) {
	if strings.TrimSpace(projectID) == "" || strings.TrimSpace(blueprintID) == "" {
		return nil, blueprintenums.Err(blueprintenums.ErrInvalidParam)
	}
	ver, err := s.m.LatestVisibleVersion(ctx, strings.TrimSpace(projectID), strings.TrimSpace(blueprintID))
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, blueprintenums.Err(blueprintenums.ErrNotFound)
		}
		return nil, err
	}
	return cloneVersionDoc(ver)
}

func cloneVersionDoc(ver *blueprintmodel.VersionEntity) (json.RawMessage, error) {
	page, err := builder.ParsePage(ver.Document)
	if err != nil {
		return nil, blueprintenums.Err(blueprintenums.ErrDataInvalid)
	}
	cloned := builder.ClonePageWithNewIDs(page)
	out, err := json.Marshal(cloned)
	if err != nil {
		return nil, blueprintenums.Err(blueprintenums.ErrDataInvalid)
	}
	return out, nil
}

// stripPageSiteBindings 清除源页的合并外观、站点脚本和统计设置，避免跨站复制泄漏源站配置。
func stripPageSiteBindings(raw json.RawMessage) (json.RawMessage, error) {
	if len(raw) == 0 {
		return raw, nil
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, blueprintenums.Err(blueprintenums.ErrDataInvalid)
	}
	if settings, ok := m["settings"].(map[string]any); ok {
		delete(settings, "theme")
		delete(settings, "structure")
		delete(settings, "scripts")
		delete(settings, "analytics")
		delete(settings, "canonical")
		delete(settings, "sourcePageId")
		m["settings"] = settings
	}
	out, err := json.Marshal(m)
	if err != nil {
		return nil, blueprintenums.Err(blueprintenums.ErrDataInvalid)
	}
	return json.RawMessage(out), nil
}

func validateDocument(raw json.RawMessage) (json.RawMessage, error) {
	page, err := builder.ParsePage(raw)
	if err != nil {
		return nil, blueprintenums.Err(blueprintenums.ErrDataInvalid)
	}
	if err = builder.ValidatePage(page); err != nil {
		return nil, blueprintenums.Err(blueprintenums.ErrDataInvalid)
	}

	doc, err := json.Marshal(page)
	if err != nil {
		return nil, blueprintenums.Err(blueprintenums.ErrDataInvalid)
	}
	return doc, nil
}

func toResp(e *blueprintmodel.BlueprintEntity) *blueprintdto.BlueprintResp {
	return &blueprintdto.BlueprintResp{
		ID:            e.ID,
		Name:          e.Name,
		Kind:          e.Kind,
		DraftVersion:  e.DraftVersion,
		DraftDocument: e.DraftDocument,
		UpdatedAt:     e.UpdatedAt.Format("2006-01-02 15:04"),
	}
}
