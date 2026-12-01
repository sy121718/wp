package buildservice

import (
	"context"
	"errors"
	"fmt"
	"strings"

	buildcontract "go_wp/internal/module/build/contract"
	builddto "go_wp/internal/module/build/dto"
	buildmodel "go_wp/internal/module/build/model"
	pagecontract "go_wp/internal/module/page/contract"
	presentationcontract "go_wp/internal/module/presentation/contract"
	publish "go_wp/pkg/publish"
)

var (
	errMenuStaleJobNil = errors.New("menu_stale 任务为空")

	errMenuStaleSourceID = errors.New("menu_stale 任务的 source_id 形状非法")

	errMenuStaleProjectMismatch = errors.New("menu_stale 任务的工程与 source_id 不一致")

	errMenuStaleKindMissing = errors.New("menu_stale 任务缺少菜单位置")
)

// menuStalePageRebuilder 是页面侧参与菜单失效重建的最小能力集合。
//
// 反向端口：调用方（构建）持窄接口，页面模块实现。ListStalePageIDs 只在
// 菜单失效这一条链路上用到，因此不进 pagecontract.PageService 的公共面。
type menuStalePageRebuilder interface {
	RebuildStaleStrict(ctx context.Context, ids []string) error
	ListStalePageIDs(ctx context.Context, projectID string) (ids []string, err error)
}

type menuStaleJob struct {
	ProjectID string
	Kind      string
}

// RegisterMenuStaleExecutor 在构建队列上注册 menu_stale 执行器。
//
// 菜单译文落库后产生的是「导航变了」这一事实：受影响的既有页面与自动发布实例
// 必须重编，否则线上还挂着旧导航。批次重建与实例收敛的流程归构建侧，
// 装配层只提供页面与实例的契约。
func (s *Service) RegisterMenuStaleExecutor(pages pagecontract.PageDependencyLookup,
	presentations presentationcontract.PresentationService) {
	if s == nil {
		return
	}
	if pages == nil {
		panic("menu_stale 执行器缺少页面服务")
	}
	rebuilder, ok := pages.(menuStalePageRebuilder)
	if !ok {
		panic("页面模块未同时提供严格重建与待重建 id 清单（RebuildStaleStrict + ListStalePageIDs）")
	}
	instances, ok := presentations.(presentationcontract.StaleRebuildPort)
	if !ok {
		panic("自动发布实例模块未实现同步重建端口（StaleRebuildPort）")
	}
	s.RegisterExecutor(buildmodel.SourceTypeMenuStale, func(ctx context.Context, job *builddto.Job) error {
		return executeMenuStaleJob(ctx, job, pages, rebuilder, instances)
	})
}

func decodeMenuStaleJob(job *builddto.Job) (menuStaleJob, error) {
	if job == nil {
		return menuStaleJob{}, errMenuStaleJobNil
	}
	projectID, kind, ok := buildcontract.SplitMenuStaleSourceID(job.SourceID)
	if !ok {
		return menuStaleJob{}, fmt.Errorf("%w: %q", errMenuStaleSourceID, job.SourceID)
	}
	if !strings.EqualFold(strings.TrimSpace(job.ProjectID), projectID) {
		return menuStaleJob{}, fmt.Errorf("%w: 任务 %q / source_id %q", errMenuStaleProjectMismatch, job.ProjectID, projectID)
	}
	kind = strings.TrimSpace(kind)
	if kind == "" {
		return menuStaleJob{}, errMenuStaleKindMissing
	}
	return menuStaleJob{ProjectID: projectID, Kind: kind}, nil
}

// executeMenuStaleJob 重建菜单变更影响到的全部页面，再收敛该工程的实例。
//
// 页面按 pagecontract.RebuildBatchCapacity 分块：超过容量会触发页面侧的
// overflow 入队与 ErrRebuildOverloaded。任一块失败即整体返回，不继续后续块，
// 也不跑实例收敛 —— 半截重建比不重建更难诊断。
func executeMenuStaleJob(ctx context.Context, job *builddto.Job,
	lookup pagecontract.PageDependencyLookup, rebuild menuStalePageRebuilder,
	instances presentationcontract.StaleRebuildPort) error {
	decoded, err := decodeMenuStaleJob(job)
	if err != nil {
		return err
	}

	key := publish.MenuKey(decoded.ProjectID, decoded.Kind)
	refs, err := lookup.FindPagesByDependency(ctx, decoded.ProjectID, key.Kind, key.Key)
	if err != nil {

		return err
	}
	directIDs := make([]string, 0, len(refs))
	for _, ref := range refs {
		if id := strings.TrimSpace(ref.ID); id != "" {
			directIDs = append(directIDs, id)
		}
	}

	staleIDs, serr := stalePageIDs(ctx, rebuild, decoded.ProjectID)
	if serr != nil {
		return serr
	}

	merged := mergePageIDs(directIDs, staleIDs)
	if err := rebuildStaleInChunks(ctx, rebuild, merged); err != nil {
		return err
	}
	if _, err := instances.RebuildStaleSync(ctx, decoded.ProjectID); err != nil {
		return err
	}
	return nil
}

func mergePageIDs(groups ...[]string) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0)
	for _, group := range groups {
		for _, raw := range group {
			id := strings.TrimSpace(raw)
			if id == "" {
				continue
			}
			if _, ok := seen[id]; ok {
				continue
			}
			seen[id] = struct{}{}
			out = append(out, id)
		}
	}
	return out
}

const menuStaleRebuildChunk = pagecontract.RebuildBatchCapacity

func rebuildStaleInChunks(ctx context.Context, rebuild menuStalePageRebuilder, ids []string) error {
	for start := 0; start < len(ids); start += menuStaleRebuildChunk {
		if err := ctx.Err(); err != nil {
			return err
		}
		end := start + menuStaleRebuildChunk
		if end > len(ids) {
			end = len(ids)
		}
		if err := rebuild.RebuildStaleStrict(ctx, ids[start:end]); err != nil {
			return fmt.Errorf("菜单失效重建第 %d-%d 页（共 %d）: %w", start+1, end, len(ids), err)
		}
	}
	return nil
}

func stalePageIDs(ctx context.Context, rebuild menuStalePageRebuilder, projectID string) ([]string, error) {
	ids, err := rebuild.ListStalePageIDs(ctx, projectID)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if trimmed := strings.TrimSpace(id); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out, nil
}
