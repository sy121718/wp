package navigationservice

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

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

type Service struct {
	m *navigationmodel.Model

	projects projectcontract.ProjectLister

	sources navigationcontract.SourceResolver

	writeTx TxRunner

	menuPages navigationcontract.PageStalePort

	menuInstances navigationcontract.PresentationStalePort
	menuItems     navigationcontract.MenuItemStalePort

	menuItemInstances navigationcontract.MenuItemPresentationStalePort
	menuQueue         navigationcontract.MenuStaleEnqueuePort

	enqueuer l10ncontract.PreTranslateEnqueuer

	staleMenu navigationcontract.MenuStaleDispatcher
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

	Items navigationcontract.MenuItemStalePort

	ItemInstances navigationcontract.MenuItemPresentationStalePort

	Queue navigationcontract.MenuStaleEnqueuePort
}

// NavigationLinkDeps 是导航的晚接依赖：写端口、来源解析与菜单失效派发。
type NavigationLinkDeps struct {
	WritePorts NavigationWriteDeps
	Source     navigationcontract.SourceResolver
	StaleMenu  navigationcontract.MenuStaleDispatcher
	// L10nEnqueuer 接主语言内容变更的异步预译端口。
	L10nEnqueuer l10ncontract.PreTranslateEnqueuer
}

// Link 接齐导航的晚接端口；nil 字段不会覆盖已接好的端口。
func (s *Service) Link(d NavigationLinkDeps) {
	if s == nil {
		return
	}
	// 写端口是一组完整能力：只要给了任意一个，就按整组替换，
	// 让缺项（含显式 nil）保留 fail-closed 判定；整组为空则不动已有端口。
	w := d.WritePorts
	if w.Pages != nil || w.Instances != nil || w.Items != nil ||
		w.ItemInstances != nil || w.Queue != nil {
		s.menuPages, s.menuInstances = w.Pages, w.Instances
		s.menuItems, s.menuItemInstances = w.Items, w.ItemInstances
		s.menuQueue = w.Queue
	}
	if d.L10nEnqueuer != nil {
		s.enqueuer = d.L10nEnqueuer
	}
	if d.Source != nil {
		s.sources = d.Source
	}
	if d.StaleMenu != nil {
		s.staleMenu = d.StaleMenu
	}
}

func (s *Service) writePortsReady() error {
	if s == nil || s.m == nil || s.writeTx == nil {
		return navigationenums.ErrTranslationWriteUnavailableError()
	}
	if s.menuPages == nil || s.menuInstances == nil ||
		s.menuItems == nil || s.menuItemInstances == nil || s.menuQueue == nil {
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
		if t, perr := time.ParseInLocation(layout, s, time.Local); perr == nil {
			return &t, nil
		}
	}
	return nil, navigationenums.Err(navigationenums.ErrInvalidParam)
}

func (s *Service) validateParentTx(ctx context.Context, tx *gorm.DB, projectID, kind, selfID string, parentID *string) error {
	if parentID == nil {
		return nil
	}
	rows, err := s.m.ListTx(ctx, tx, projectID, kind)
	if err != nil {
		return err
	}
	found := false
	for _, r := range rows {
		if r.ID == *parentID {
			found = true
			break
		}
	}
	if !found {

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

func (s *Service) SourceGroups(ctx context.Context, projectID string) (groups []navigationcontract.SourceGroup, err error) {
	if s.sources == nil {
		return nil, nil
	}
	return s.sources.Candidates(ctx, projectID)
}

func (s *Service) resolveSourceTitles(ctx context.Context, projectID string, nodes []*navigationdto.NavigationNode) {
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
	resolved, err := s.sources.ResolveSources(ctx, projectID, refs)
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

func (s *Service) invalidateMenu(ctx context.Context, projectID, kind string) {
	projectID = strings.TrimSpace(projectID)
	kind = strings.TrimSpace(kind)
	if projectID == "" || kind == "" {

		return
	}
	if s.staleMenu == nil {
		logger.Scene("navigation").With("project_id", projectID).With("kind", kind).
			Error(errors.New("导航失效派发端口未注入"),
				"导航变更未派发 stale，已发布页面/实例会停在旧导航上；请检查装配（wiring: navigation.Link）")
		return
	}
	if err := s.staleMenu.InvalidateMenu(ctx, projectID, kind); err != nil {
		logger.Scene("navigation").With("project_id", projectID).With("kind", kind).
			Error(err, "导航变更后的失效派发失败（产物保持原状，需手动重建）")
	}
}

func (s *Service) markMenuStaleInTx(ctx context.Context, tx *gorm.DB, projectID, kind string, at time.Time) error {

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

	if _, err := s.menuItems.MarkNavigationStaleTx(ctx, tx, projectID, navigationID); err != nil {
		return err
	}

	if _, err := s.menuItemInstances.MarkInstanceNavigationStaleTx(ctx, tx, projectID, navigationID, time.Now().UTC()); err != nil {
		return err
	}
	return nil
}
