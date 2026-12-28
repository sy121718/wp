package pubservice

import (
	"context"
	"strings"
	"sync"

	"gorm.io/gorm"

	projectcontract "go_wp/internal/module/project/contract"
	pubcontract "go_wp/internal/module/publication/contract"
	pubdto "go_wp/internal/module/publication/dto"
	pubenums "go_wp/internal/module/publication/enums"
	pubmodel "go_wp/internal/module/publication/model"
	"go_wp/pkg/utils"
	"go_wp/pkg/web/pathkit"
)

var _ pubcontract.PublicationService = (*Service)(nil)

// PathKindLookup 是发布侧用于区分页面路径类型（普通页面/文章等）的只读端口。
type PathKindLookup interface {
	KindsOfPaths(ctx context.Context, projectID string, paths []string) (map[string]string, error)
}

type Service struct {
	model     *pubmodel.Model
	pageKinds PathKindLookup
	features  projectcontract.FeatureReader

	siteFilesMu      sync.Mutex
	siteFilesWg      sync.WaitGroup
	siteFilesPending map[string]*siteFilesTimer
	siteFilesRunning map[string]bool
	siteFilesDirty   map[string]siteFilesRequest
}

// NewService 接数据库句柄，在本模块内组合 Model。
func NewService(db *gorm.DB) *Service {
	return &Service{model: pubmodel.NewPublicationModel(db)}
}

func (s *Service) Model() *pubmodel.Model {
	return s.model
}

// PublicationLinkDeps 是发布服务的晚接依赖。
type PublicationLinkDeps struct {
	// PagePathKinds 供分组 sitemap 区分文章与普通页面。
	PagePathKinds PathKindLookup
	Features      projectcontract.FeatureReader
}

// Link 接齐发布服务的晚接端口。
func (s *Service) Link(d PublicationLinkDeps) {
	if s == nil {
		return
	}
	if d.PagePathKinds != nil {
		s.pageKinds = d.PagePathKinds
	}
	if d.Features != nil {
		s.features = d.Features
	}
}

func normalizePath(raw string) (string, error) {
	p, err := pathkit.NormalizeRoutePath(raw)
	if err != nil {
		return "", pubenums.Err(pubenums.ErrInvalidParam)
	}
	return p, nil
}

func strPtr(s string) *string { return &s }

func routeResp(e *pubmodel.RouteEntity) *pubdto.RouteResp {
	return &pubdto.RouteResp{
		ProjectID: e.ProjectID, Path: e.Path, PageID: e.PageID,
		PresentationID: e.PresentationID,
		RouteKind:      e.RouteKind, ArtifactID: e.ArtifactID, UpdatedAt: utils.NewJSONTime(e.UpdatedAt),
	}
}

type routeOwner struct {
	pageID         string
	presentationID string

	projectID string
}

func parseRouteOwner(pageID, presentationID string) (routeOwner, error) {
	o := routeOwner{
		pageID:         strings.TrimSpace(pageID),
		presentationID: strings.TrimSpace(presentationID),
	}
	if (o.pageID == "") == (o.presentationID == "") {
		return routeOwner{}, pubenums.Err(pubenums.ErrInvalidParam)
	}
	return o, nil
}

func (o routeOwner) sourceType() string {
	if o.projectID != "" {
		return pubdto.ReceiptSourceProject
	}
	if o.presentationID != "" {
		return pubdto.ReceiptSourcePresentation
	}
	return pubdto.ReceiptSourcePage
}

func (o routeOwner) sourceID() string {
	if o.projectID != "" {
		return o.projectID
	}
	if o.presentationID != "" {
		return o.presentationID
	}
	return o.pageID
}

func (o routeOwner) pageIDPtr() *string {
	if o.pageID == "" {
		return nil
	}
	return strPtr(o.pageID)
}

func (o routeOwner) presentationIDPtr() *string {
	if o.presentationID == "" {
		return nil
	}
	return strPtr(o.presentationID)
}
