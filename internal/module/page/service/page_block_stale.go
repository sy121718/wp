package pageservice

import (
	"context"
	"errors"
	"strings"

	presentationcontract "go_wp/internal/module/presentation/contract"
	projectcontract "go_wp/internal/module/project/contract"
	publish "go_wp/pkg/publish"
	"go_wp/pkg/logger"
)

// 块变更失效传播需要的三组能力。它们是反向端口：由页面、实例、项目模块实现，
// 传播方只持最小接口，既能在生产里把 Service 直接当实现传进来，也能在单测里
// 用 spy 验证「两条发布来源都收到变更」。
type blockThemeLookup interface {
	ListThemesByBlockID(ctx context.Context, blockID string) ([]projectcontract.ThemeResp, error)
}

type blockPageStale interface {
	MarkStaleForTheme(ctx context.Context, themeID string) ([]string, error)
	MarkStaleForBlock(ctx context.Context, blockID string) ([]string, error)
	RebuildStale(ctx context.Context, ids []string) error
}

type blockInstanceStale interface {
	MarkStaleByDependency(ctx context.Context, kind, key string) ([]string, error)
}

// SetBlockStaleInstances 注入块变更失效传播需要的自动发布实例契约。
//
// 传「实例服务」而不是实例模块的 model：页面侧只负责把变更标成待重建，
// 具体哪些实例受影响由实例模块自己判。
func (s *Service) SetBlockStaleInstances(svc presentationcontract.PresentationService) {
	if s == nil {
		return
	}
	s.blockStaleInstances = svc
}

// PropagateBlockStale 把一次全局块变更传导到页面与自动发布实例。
func (s *Service) PropagateBlockStale(ctx context.Context, blockID string) error {
	if s == nil {
		return nil
	}
	if s.project == nil {
		return errors.New("页面模块未装配项目契约：无法反查绑定块的主题")
	}
	if s.blockStaleInstances == nil {
		return errors.New("页面模块未装配自动发布实例契约：块变更无法传导到实例")
	}
	return propagateBlockStale(ctx, s.project, s, s.blockStaleInstances, blockID)
}

// propagateBlockStale 是变更传播的实际流程。
//
// 区块是变更发起方，但「哪些已发布内容需要重编」是发布领域的领域事实：
// 主题槽位绑定、页面直接引用、实例依赖三条关系都必须覆盖，漏掉任一条，
// 线上就停在旧块内容上。标记阶段同步失败直接返回；重建阶段异步执行，
// 失败只记录并保持待重建状态，下一次触发会重新带上这些页面。
func propagateBlockStale(ctx context.Context, themes blockThemeLookup, pages blockPageStale,
	instances blockInstanceStale, blockID string) error {
	blockID = strings.TrimSpace(blockID)
	if blockID == "" {
		return nil
	}

	pageIDs := make([]string, 0, 8)
	bound, err := themes.ListThemesByBlockID(ctx, blockID)
	if err != nil {
		logger.Scene("block").With("block_id", blockID).Error(err, "反查绑定块的主题失败")
		return err
	}
	for _, t := range bound {
		ids, merr := pages.MarkStaleForTheme(ctx, t.ID)
		if merr != nil {
			logger.Scene("block").With("block_id", blockID).With("theme_id", t.ID).Error(merr, "标记页面待重建失败")
			return merr
		}
		pageIDs = append(pageIDs, ids...)
	}
	ids, err := pages.MarkStaleForBlock(ctx, blockID)
	if err != nil {
		logger.Scene("block").With("block_id", blockID).Error(err, "反查引用块页面标待重建失败")
		return err
	}
	pageIDs = append(pageIDs, ids...)

	dep := publish.BlockKey(blockID)
	instIDs, err := instances.MarkStaleByDependency(ctx, dep.Kind, dep.Key)
	if err != nil {
		logger.Scene("block").With("block_id", blockID).Error(err, "标记引用块的自动发布实例待重建失败")
		return err
	}

	publish.RebuildAsync("block", pages, pageIDs)
	if rebuilder, ok := instances.(publish.StaleRebuilder); ok {
		publish.RebuildAsync("block", rebuilder, instIDs)
	} else {
		logger.Scene("block").Warn("自动发布实例未实现依赖失效重建接口（publish.StaleRebuilder）：实例保持待重建，等下次触发")
	}
	return nil
}
