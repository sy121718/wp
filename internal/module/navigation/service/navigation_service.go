package navigationservice

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	blockcontract "go_wp/internal/module/block/contract"
	l10ncontract "go_wp/internal/module/l10n/contract"
	navigationcontract "go_wp/internal/module/navigation/contract"
	navigationdto "go_wp/internal/module/navigation/dto"
	navigationenums "go_wp/internal/module/navigation/enums"
	navigationmodel "go_wp/internal/module/navigation/model"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/l10n"
	"go_wp/pkg/logger"
	"go_wp/pkg/rls"
	"go_wp/pkg/utils"
	"go_wp/pkg/utils/sitetz"
)

const (
	kindHeader       = "header"
	kindHeaderMobile = "header_mobile"
	kindFooter       = "footer"
	kindFooterMobile = "footer_mobile"
)

const (
	sourceCustom   = "custom"
	sourcePage     = "page"
	sourceArticle  = "article"
	sourceProduct  = "product"
	sourceCategory = "category"
	sourceBlock    = "block"
)

const (
	targetSelf  = "self"
	targetBlank = "blank"
)

// NavigationRenderer 是导航片段的渲染端口；实现由展示层提供，组合根注入。
type NavigationRenderer interface {
	Render(view navigationdto.NavigationFragmentView) (string, error)
}

type Service struct {
	m *navigationmodel.Model

	projects projectcontract.ProjectLister
	sites    projectcontract.SiteReader
	blocks   blockcontract.BlockReader

	sources navigationcontract.SourceResolver

	writeTx TxRunner

	menuPages navigationcontract.PageStalePort

	menuInstances navigationcontract.PresentationStalePort
	menuQueue     navigationcontract.MenuStaleEnqueuePort

	enqueuer l10ncontract.PreTranslateEnqueuer

	renderer NavigationRenderer
}

// NewService 交出导航服务：库表在内部组合，工程是构造实参。写端口、来源解析、
// 失效派发与译文写服务属于跨模块端口，仍由应用启动层回填。
func NewService(db *gorm.DB, projects projectcontract.ProjectLister) *Service {
	m := navigationmodel.NewModel(db)
	s := &Service{m: m, projects: projects}
	s.writeTx = m
	return s
}

type NavigationWriteDeps struct {
	Pages navigationcontract.PageStalePort

	Instances navigationcontract.PresentationStalePort

	Queue navigationcontract.MenuStaleEnqueuePort
}

// NavigationLinkDeps 是导航的晚接依赖：写端口、来源解析与渲染端口。
type NavigationLinkDeps struct {
	Sites      projectcontract.SiteReader
	Blocks     blockcontract.BlockReader
	WritePorts NavigationWriteDeps
	Source     navigationcontract.SourceResolver
	// L10nEnqueuer 接主语言内容变更的异步预译端口。
	L10nEnqueuer l10ncontract.PreTranslateEnqueuer
	// Renderer 接导航片段渲染端口（由展示层实现注入）。
	Renderer NavigationRenderer
}

// Link 接齐导航的晚接端口；nil 字段不会覆盖已接好的端口。
func (s *Service) Link(d NavigationLinkDeps) {
	if s == nil {
		return
	}
	if d.Sites != nil {
		s.sites = d.Sites
	}
	if d.Blocks != nil {
		s.blocks = d.Blocks
	}
	// 写端口是一组完整能力：只要给了任意一个，就按整组替换，
	// 让缺项（含显式 nil）保留 fail-closed 判定；整组为空则不动已有端口。
	w := d.WritePorts
	if w.Pages != nil || w.Instances != nil || w.Queue != nil {
		s.menuPages, s.menuInstances = w.Pages, w.Instances
		s.menuQueue = w.Queue
	}
	if d.L10nEnqueuer != nil {
		s.enqueuer = d.L10nEnqueuer
	}
	if d.Source != nil {
		s.sources = d.Source
	}
	if d.Renderer != nil {
		s.renderer = d.Renderer
	}
}

func (s *Service) writePortsReady() error {
	if s == nil || s.m == nil || s.writeTx == nil {
		return navigationenums.ErrTranslationWriteUnavailableError()
	}
	if s.menuPages == nil || s.menuInstances == nil || s.menuQueue == nil {
		return navigationenums.ErrTranslationWriteUnavailableError()
	}
	return nil
}

func (s *Service) withMenuWriteTx(ctx context.Context, projectID string, fn func(tx *gorm.DB) error) error {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return navigationenums.Err(navigationenums.ErrInvalidParam)
	}
	if err := s.writePortsReady(); err != nil {
		return err
	}
	canonical, perr := uuid.Parse(projectID)
	if perr != nil {
		return navigationenums.Err(navigationenums.ErrInvalidParam)
	}
	projectID = canonical.String()
	return s.writeTx.Transaction(ctx, func(tx *gorm.DB) error {
		if serr := rls.ScopeTx(tx, projectID); serr != nil {
			return serr
		}
		if lerr := rls.LockProjectContentWrite(ctx, tx, projectID); lerr != nil {
			return lerr
		}
		return fn(tx)
	})
}

var _ navigationcontract.NavigationService = (*Service)(nil)

// 未装配站点读口时保留工程级读取。已装配时默认站点失败不可放宽查询范围。
func (s *Service) defaultSiteID(ctx context.Context, projectID string) (string, error) {
	if s.sites == nil {
		return "", nil
	}
	site, err := s.sites.GetDefaultSite(ctx, strings.TrimSpace(projectID))
	if err != nil {
		return "", err
	}
	if site == nil || strings.TrimSpace(site.ID) == "" {
		return "", errors.New("导航默认站点返回空结果")
	}
	return strings.TrimSpace(site.ID), nil
}

func (s *Service) validateSiteOwnership(ctx context.Context, projectID, explicit string) (string, error) {
	raw := strings.TrimSpace(explicit)
	if raw == "" {
		return s.defaultSiteID(ctx, projectID)
	}
	parsed, err := uuid.Parse(raw)
	if err != nil {
		return "", navigationenums.Err(navigationenums.ErrInvalidParam)
	}
	canonical := parsed.String()
	if s != nil && s.sites != nil {
		site, serr := s.sites.GetSite(ctx, projectID, canonical)
		if serr != nil {
			return "", serr
		}
		if site == nil {
			return "", navigationenums.Err(navigationenums.ErrInvalidParam)
		}
	}
	return canonical, nil
}

// validatePanelBlock 核验面板块 UUID、工程归属及 global 复用模式，禁止跨工程引用或绑定 template 块。
func (s *Service) validatePanelBlock(ctx context.Context, projectID string, panelBlockID *string) error {
	if panelBlockID == nil {
		return nil
	}
	parsed, err := uuid.Parse(strings.TrimSpace(*panelBlockID))
	if err != nil {
		return navigationenums.Err(navigationenums.ErrInvalidParam)
	}
	canonical := parsed.String()
	*panelBlockID = canonical
	if s == nil || s.blocks == nil {
		return nil
	}
	blk, derr := s.blocks.Detail(ctx, &blockcontract.DetailReq{ProjectID: projectID, ID: canonical})
	if derr != nil || blk == nil {
		return navigationenums.Err(navigationenums.ErrInvalidParam)
	}
	if strings.TrimSpace(blk.ProjectID) != projectID {
		return navigationenums.Err(navigationenums.ErrInvalidParam)
	}
	if strings.TrimSpace(blk.ReuseMode) != "global" {
		return navigationenums.Err(navigationenums.ErrInvalidParam)
	}
	return nil
}

func (s *Service) projectIDs(ctx context.Context) ([]string, error) {
	if s == nil || s.m == nil {
		return nil, navigationenums.Err(navigationenums.ErrProjectRequired)
	}

	if s.projects == nil {
		return nil, navigationenums.Err(navigationenums.ErrProjectRequired)
	}
	list, err := s.projects.List(ctx)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(list))
	for i := range list {
		if id := strings.TrimSpace(list[i].ID); id != "" {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {

		return nil, navigationenums.Err(navigationenums.ErrProjectRequired)
	}
	return ids, nil
}

func (s *Service) locateNavigation(ctx context.Context, id string) (*navigationmodel.NavigationEntity, error) {
	ids, err := s.projectIDs(ctx)
	if err != nil {
		return nil, err
	}
	for _, projectID := range ids {
		if ctx.Err() != nil {
			break
		}
		e, gerr := s.m.Get(ctx, projectID, id)
		if gerr == nil {
			return e, nil
		}
		if !errors.Is(gerr, gorm.ErrRecordNotFound) {
			return nil, gerr
		}
	}
	return nil, gorm.ErrRecordNotFound
}

func parseExpectedUpdatedAt(raw *string) (*time.Time, error) {
	if raw == nil {
		return nil, nil
	}
	s := strings.TrimSpace(*raw)
	if s == "" {
		return nil, nil
	}
	for _, layout := range []string{time.RFC3339Nano, utils.LayoutSecond} {
		if t, perr := time.ParseInLocation(layout, s, sitetz.Location()); perr == nil {
			return &t, nil
		}
	}
	return nil, navigationenums.Err(navigationenums.ErrInvalidParam)
}

func (s *Service) validateParentTx(ctx context.Context, tx *gorm.DB, projectID, siteID, kind, selfID string, parentID *string) error {
	if parentID == nil {
		return nil
	}
	// 全 kind 读取同站点导航行：既校验父子 kind 一致，也防止跨 kind 历史边隐藏闭环。
	rows, err := s.m.ListBySiteTx(ctx, tx, projectID, siteID, "")
	if err != nil {
		return err
	}
	var parent *navigationmodel.NavigationEntity
	for _, r := range rows {
		if r.ID == *parentID {
			parent = r
			break
		}
	}
	if parent == nil || parent.Kind != kind {
		return navigationenums.Err(navigationenums.ErrInvalidParent)
	}
	if selfID == "" {
		return nil
	}

	for _, id := range navDescendantIDs(rows, selfID) {
		if id == *parentID {
			return navigationenums.Err(navigationenums.ErrInvalidParent)
		}
	}
	return nil
}

func hasNavChild(rows []*navigationmodel.NavigationEntity, parentID string) bool {
	for _, r := range rows {
		if r.ParentID != nil && *r.ParentID == parentID {
			return true
		}
	}
	return false
}

func staleVersionMessage(title string) error {
	return navigationenums.ErrDetail(navigationenums.ErrStaleVersion, compactLocation(title))
}

func compactLocation(title string) string {
	title = strings.TrimSpace(strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, title))
	if title == "" {
		return "-"
	}
	const maxRunes = 40
	if rs := []rune(title); len(rs) > maxRunes {
		return string(rs[:maxRunes]) + "…"
	}
	return title
}

func (s *Service) staleTitle(ctx context.Context, e *navigationmodel.NavigationEntity) string {
	if cur, err := s.m.Get(ctx, e.ProjectID, e.ID); err == nil && cur != nil && strings.TrimSpace(cur.Title) != "" {
		return cur.Title
	}
	return e.Title
}

func (s *Service) SourceGroups(ctx context.Context, projectID, siteID string) (groups []navigationcontract.SourceGroup, err error) {
	if s.sources == nil {
		return nil, nil
	}
	return s.sources.Candidates(ctx, projectID, siteID)
}

func (s *Service) resolveSourceTitles(ctx context.Context, projectID, siteID string, nodes []*navigationdto.NavigationNode) {
	if s.sources == nil || len(nodes) == 0 {
		return
	}
	var refs []navigationcontract.SourceRef
	seen := make(map[navigationcontract.SourceRef]struct{})
	var collect func(list []*navigationdto.NavigationNode)
	collect = func(list []*navigationdto.NavigationNode) {
		for _, n := range list {
			if n.SourceType != sourceCustom && n.SourceID != nil && *n.SourceID != "" {
				ref := navigationcontract.SourceRef{
					Type: strings.TrimSpace(n.SourceType),
					ID:   strings.TrimSpace(*n.SourceID),
				}
				if ref.Type != "" && ref.ID != "" {
					if _, ok := seen[ref]; !ok {
						seen[ref] = struct{}{}
						refs = append(refs, ref)
					}
				}
			}
			collect(n.Children)
		}
	}
	collect(nodes)
	if len(refs) == 0 {
		return
	}
	resolved, err := s.sources.ResolveSources(ctx, projectID, siteID, refs)
	if err != nil {
		logger.Scene("navigation").
			With("projectId", projectID).With("count", len(refs)).
			Warn("批量解析导航来源失败，回退记录自身标题/链接: " + err.Error())
		return
	}
	var apply func(list []*navigationdto.NavigationNode)
	apply = func(list []*navigationdto.NavigationNode) {
		for _, n := range list {
			if n.SourceType != sourceCustom && n.SourceID != nil && *n.SourceID != "" {
				ref := navigationcontract.SourceRef{
					Type: strings.TrimSpace(n.SourceType),
					ID:   strings.TrimSpace(*n.SourceID),
				}
				if hit, ok := resolved[ref]; ok {
					if hit.Title != "" {
						n.Title = hit.Title
					}
					if hit.URL != "" {
						n.Path = hit.URL
					}
				}
			}
			apply(n.Children)
		}
	}
	apply(nodes)
}

func (s *Service) markMenuStaleInTx(ctx context.Context, tx *gorm.DB, projectID, siteID, kind string, at time.Time) error {
	_ = strings.TrimSpace(siteID) // 下游 page/presentation/build 端口暂按 (projectID, kind) 标脏，待跨模块契约升级后透传 siteID。
	if _, perr := uuid.Parse(strings.TrimSpace(projectID)); perr != nil {
		return navigationenums.Err(navigationenums.ErrInvalidParam)
	}
	if _, err := s.menuPages.MarkMenuStaleTx(ctx, tx, projectID, kind, at); err != nil {
		return err
	}
	if _, err := s.menuInstances.MarkInstanceMenuStaleTx(ctx, tx, projectID, kind, at); err != nil {
		return err
	}
	if _, err := s.menuQueue.EnqueueMenuStaleTx(ctx, tx, projectID, kind); err != nil {
		return err
	}
	return nil
}

// SetL10nEnqueuer 接主语言内容变更的异步预译端口。
// enqueueAutoL10n 交异步预译派发，工程开关与限额在 l10n 服务内判定。
func (s *Service) enqueueAutoL10n(ctx context.Context, projectID, entityID string) {
	if s == nil || s.enqueuer == nil || projectID == "" || entityID == "" {
		return
	}
	s.enqueuer.EnqueueAuto(ctx, projectID, l10n.EntityNavigation, entityID)
}

func (s *Service) markNavigationStaleInTx(ctx context.Context, tx *gorm.DB, projectID, navigationID string) error {
	navigationID = strings.TrimSpace(navigationID)
	if navigationID == "" {
		return nil
	}

	if _, err := s.menuPages.MarkNavigationStaleTx(ctx, tx, projectID, navigationID); err != nil {
		return err
	}

	if _, err := s.menuInstances.MarkInstanceNavigationStaleTx(ctx, tx, projectID, navigationID, time.Now().UTC()); err != nil {
		return err
	}
	return nil
}

// EditSite 按菜单实际归属匹配本站信息。只有未指定站点的菜单才采用请求范围。
func EditSite(projectID, ownerID, requested string, sites []projectcontract.SiteResp) (string, *projectcontract.SiteResp) {
	id := strings.TrimSpace(ownerID)
	if id == "" {
		id = strings.TrimSpace(requested)
	}
	for i := range sites {
		if sites[i].ID == id && sites[i].ProjectID == projectID {
			return id, &sites[i]
		}
	}
	return strings.TrimSpace(ownerID), nil
}

func MenuProject(projects []projectcontract.ProjectResp, requested string) (string, error) {
	id := projectcontract.PickSelected(requested, projects)
	if id == "" {
		return "", nil
	}
	for _, p := range projects {
		if p.ID == id {
			return id, nil
		}
	}
	return "", navigationenums.Err(navigationenums.ErrInvalidParam)
}

// MenuSite 不指定时与 TreeBySite 的默认站点一致。显式请求未知站点时拒绝，不能改写成其他站点。
func MenuSite(sites []projectcontract.SiteResp, projectID, requested string) (string, error) {
	want := strings.TrimSpace(requested)
	selected := ""
	for _, site := range sites {
		if site.ProjectID != "" && site.ProjectID != projectID {
			return "", navigationenums.Err(navigationenums.ErrInvalidParam)
		}
		if site.ID == want || (want == "" && site.IsDefault) {
			selected = site.ID
		}
	}
	if selected == "" && (want != "" || len(sites) > 0) {
		return "", navigationenums.Err(navigationenums.ErrInvalidParam)
	}
	return selected, nil
}

func MenuSources(groups []navigationcontract.SourceGroup) []navigationdto.NavigationSourceGroup {
	sourceGroups := make([]navigationdto.NavigationSourceGroup, 0, len(groups))
	for _, g := range groups {
		usable := false
		for _, it := range g.Items {
			if strings.TrimSpace(it.URL) != "" {
				usable = true
				break
			}
		}
		sourceGroups = append(sourceGroups, navigationdto.NavigationSourceGroup{Type: g.Type, Items: g.Items, Usable: usable})
	}

	return sourceGroups
}
func ParentRows(rows []navigationdto.NavigationMenuRow) []navigationdto.NavigationMenuRow {
	parents := make([]navigationdto.NavigationMenuRow, 0, len(rows))
	for _, r := range rows {
		if r.Depth == 0 {
			parents = append(parents, r)
		}
	}
	return parents
}
