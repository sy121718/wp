package navigationservice

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"

	buildcontract "go_wp/internal/module/build/contract"
	navigationcontract "go_wp/internal/module/navigation/contract"
	pagecontract "go_wp/internal/module/page/contract"
	presentationcontract "go_wp/internal/module/presentation/contract"
	projectcontract "go_wp/internal/module/project/contract"
)

// NewWriteDepsFromServices 把各模块契约适配成写事务需要的五个端口。
//
// 适配放在导航模块内：页面 / 实例 / 构建各自是否实现了同事务标记，
// 只有写事务的语义能判断，装配层不该知道对应关系。
func NewWriteDepsFromServices(pages any,
	instances presentationcontract.PresentationService,
	queue buildcontract.BuildService) NavigationWriteDeps {
	return NavigationWriteDeps{
		Pages:         pageMenuStalePort{svc: pages},
		Instances:     presentationMenuStalePort{svc: instances},
		Items:         pageNavigationStalePort{svc: pages},
		ItemInstances: presentationNavigationStalePort{svc: instances},
		Queue:         buildMenuStalePort{svc: queue},
	}
}

type projectListerAdapter struct {
	svc projectcontract.ProjectLister
}

func (a projectListerAdapter) List(ctx context.Context) ([]ProjectEntry, error) {
	if a.svc == nil {
		return nil, errors.New("项目契约未装配：译文写服务无法枚举工程")
	}
	rows, err := a.svc.List(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]ProjectEntry, 0, len(rows))
	for _, row := range rows {
		out = append(out, ProjectEntry{ID: row.ID})
	}
	return out, nil
}

type pageMenuStalePort struct {
	svc any
}

func (p pageMenuStalePort) MarkMenuStaleTx(ctx context.Context, tx *gorm.DB,
	projectID, kind string, at time.Time) (int64, error) {
	marker, ok := p.svc.(pagecontract.PageMenuStalePort)
	if !ok {
		return 0, errors.New("页面模块未实现同事务菜单标记（PageMenuStalePort）")
	}
	return marker.MarkMenuStaleTx(ctx, tx, projectID, kind, at)
}

type presentationMenuStalePort struct {
	svc presentationcontract.PresentationService
}

func (p presentationMenuStalePort) MarkInstanceMenuStaleTx(ctx context.Context, tx *gorm.DB,
	projectID, kind string, at time.Time) (int64, error) {
	marker, ok := p.svc.(presentationcontract.PresentationStalePort)
	if !ok {
		return 0, errors.New("自动发布实例模块未实现同事务菜单标记（PresentationStalePort）")
	}
	return marker.MarkInstanceMenuStaleTx(ctx, tx, projectID, kind, at)
}

type presentationNavigationStalePort struct {
	svc presentationcontract.PresentationService
}

func (p presentationNavigationStalePort) MarkInstanceNavigationStaleTx(ctx context.Context, tx *gorm.DB,
	projectID, navigationID string, at time.Time) (int64, error) {
	marker, ok := p.svc.(presentationcontract.PresentationStalePort)
	if !ok {
		return 0, errors.New("自动发布实例模块未实现同事务按项菜单标记（PresentationStalePort）")
	}
	return marker.MarkInstanceNavigationStaleTx(ctx, tx, projectID, navigationID, at)
}

type buildMenuStalePort struct {
	svc buildcontract.BuildService
}

func (b buildMenuStalePort) EnqueueMenuStaleTx(ctx context.Context, tx *gorm.DB,
	projectID, kind string) (int64, error) {
	if b.svc == nil {
		return 0, errors.New("构建模块未装配：菜单失效无法入队")
	}
	return b.svc.EnqueueMenuStaleTx(ctx, tx, projectID, kind)
}

type pageNavigationStalePort struct {
	svc any
}

func (p pageNavigationStalePort) MarkNavigationStaleTx(ctx context.Context, tx *gorm.DB,
	projectID, navigationID string) (int64, error) {
	marker, ok := p.svc.(navigationcontract.MenuItemStalePort)
	if !ok {
		return 0, errors.New("页面模块未实现同事务按项菜单标记（navigation 契约 MenuItemStalePort）")
	}
	return marker.MarkNavigationStaleTx(ctx, tx, projectID, navigationID)
}
