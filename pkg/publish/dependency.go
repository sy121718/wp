package publish

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"go_wp/pkg/logger"
	"go_wp/pkg/task"
)

const (
	DepKindDirectContent = "direct_content"

	DepKindContentCollection = "content_collection"

	DepKindContentTemplate = "content_template"

	DepKindNavigation = "navigation"

	DepKindMenu = "menu"

	DepKindMedia = "media"

	DepKindBlock = "block"

	DepKindPageTarget         = "page_target"
	DepKindPresentationTarget = "presentation_target"

	DepKindSiteSetting = "site_setting"

	DepKindI18N = "i18n"

	// DepKindL10n 是内容槽位（sys_localization）依赖：键 l10n:<type>:<id>。
	// 一个实体的任一槽位生效写只失效真正读过该实体的产物。
	DepKindL10n = "l10n"

	DepKindRuntime = "runtime"
)

type DepKey struct {
	Kind string
	Key  string
}

func DirectContentKey(entityType, entityID string) DepKey {
	return DepKey{Kind: DepKindDirectContent, Key: entityType + ":" + entityID}
}

func ContentCollectionKey(entityType string) DepKey {
	return DepKey{Kind: DepKindContentCollection, Key: "collection:content:" + entityType}
}

func ContentTemplateKey(templateID string) DepKey {
	return DepKey{Kind: DepKindContentTemplate, Key: "content_template:" + templateID}
}

func BlockKey(blockID string) DepKey {
	return DepKey{Kind: DepKindBlock, Key: "block:" + blockID}
}

func MenuKey(projectID, kind string) DepKey {
	return DepKey{Kind: DepKindMenu, Key: "menu:" + projectID + ":" + kind}
}

// L10nKey 返回某实体内容槽位的依赖键。
func L10nKey(entityType, entityID string) DepKey {
	return DepKey{Kind: DepKindL10n, Key: "l10n:" + entityType + ":" + entityID}
}

func NavigationKey(navigationID string) DepKey {
	return DepKey{Kind: DepKindNavigation, Key: "navigation:" + navigationID}
}

type DependencyTarget interface {
	MarkProjectStaleByDependency(ctx context.Context, projectID, kind, key string) ([]string, error)
	MarkStaleByDependency(ctx context.Context, kind, key string) ([]string, error)
}

type targetEntry struct {
	sourceType string
	target     DependencyTarget
}

type projectStaleRebuilder interface {
	RebuildProjectStale(ctx context.Context, projectID string, ids []string) error
}

type StaleRebuilder interface {
	RebuildStale(ctx context.Context, ids []string) error
}

type Fanout struct {
	mu          sync.RWMutex
	targets     []targetEntry
	rebuilders  map[string]StaleRebuilder
	syncRebuild bool
	runner      *task.Runner
}

func NewFanout() *Fanout {
	return &Fanout{
		rebuilders: map[string]StaleRebuilder{},
		// 异步重建由统一 Runner 托管：并发上限、单任务超时、panic 恢复与停机排空。
		runner: task.NewRunner(task.RunnerOptions{
			DefaultTimeout: 2 * time.Minute,
			MaxConcurrent:  4,
			OnError:        func(err error) { logger.Scene("dependency").Error(err, "异步依赖重建失败") },
		}),
	}
}

// Wait 进入停机关闭状态并等待在途异步重建完成（调用方必须在关闭数据库之前调用）。
func (f *Fanout) Wait(ctx context.Context) error {
	if f == nil || f.runner == nil {
		return nil
	}
	return f.runner.Wait(ctx)
}

func (f *Fanout) Register(sourceType string, t DependencyTarget) {
	if f == nil || t == nil || sourceType == "" {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.targets = append(f.targets, targetEntry{sourceType: sourceType, target: t})
}

// RequireSources 检查指定来源是否都已注册：缺一个，那个来源的内容更新既不会被
// 标记也不会自动重建。注册归各模块，这里只判结果。
func (f *Fanout) RequireSources(sourceTypes ...string) error {
	if f == nil {
		return nil
	}
	registered := map[string]bool{}
	for _, name := range f.RegisteredSourceTypes() {
		registered[name] = true
	}
	var missing []string
	for _, want := range sourceTypes {
		if !registered[want] {
			missing = append(missing, want)
		}
	}
	if len(missing) > 0 {
		return &missingSourcesError{missing: missing}
	}
	return nil
}

type missingSourcesError struct{ missing []string }

func (e *missingSourcesError) Error() string {
	return "依赖扇出缺少发布来源 " + strings.Join(e.missing, "、") +
		"：该来源的内容更新既不会被标记也不会自动重建"
}

func (f *Fanout) RegisteredSourceTypes() []string {
	if f == nil {
		return nil
	}
	f.mu.RLock()
	defer f.mu.RUnlock()
	out := make([]string, 0, len(f.targets))
	for _, e := range f.targets {
		out = append(out, e.sourceType)
	}
	return out
}

func (f *Fanout) SetSyncRebuild(v bool) {
	if f == nil {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.syncRebuild = v
}

func (f *Fanout) SetRebuilder(sourceType string, r StaleRebuilder) {
	if f == nil || sourceType == "" || r == nil {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.rebuilders == nil {
		f.rebuilders = map[string]StaleRebuilder{}
	}
	f.rebuilders[sourceType] = r
}

func (f *Fanout) Invalidate(ctx context.Context, kind, key string) {
	f.InvalidateKeys(ctx, DepKey{Kind: kind, Key: key})
}

// InvalidateBatch 批量提交一组依赖键失效并聚合重建。
func (f *Fanout) InvalidateBatch(ctx context.Context, keys []DepKey) {
	f.InvalidateKeys(ctx, keys...)
}

func (f *Fanout) InvalidateKeys(ctx context.Context, keys ...DepKey) map[string][]string {
	affected, err := f.invalidateKeys(ctx, "", keys)
	if err != nil {
		logger.Scene("dependency").Error(err, "依赖失效处理失败")
	}
	return affected
}

// InvalidateProjectBatch 为工程内的直接内容和集合依赖同步提交失效与重建请求。
// 任一目标失败都返回错误，由事件持有方决定重试。未指定工程时禁止退回全局广播。
func (f *Fanout) InvalidateProjectBatch(ctx context.Context, projectID string, keys []DepKey) error {
	if f == nil || strings.TrimSpace(projectID) == "" || len(keys) == 0 {
		return errors.New("缺少依赖失效工程、目标或键")
	}
	for _, key := range keys {
		if (key.Kind != DepKindDirectContent && key.Kind != DepKindContentCollection) || strings.TrimSpace(key.Key) == "" {
			return errors.New("无效的工程内容依赖键")
		}
	}
	_, err := f.invalidateKeys(ctx, projectID, keys)
	return err
}

func (f *Fanout) invalidateKeys(ctx context.Context, projectID string, keys []DepKey) (map[string][]string, error) {
	affected := map[string][]string{}
	if f == nil {
		return affected, nil
	}
	f.mu.RLock()
	targets := append([]targetEntry(nil), f.targets...)
	rebuilders := make(map[string]StaleRebuilder, len(f.rebuilders))
	for k, v := range f.rebuilders {
		rebuilders[k] = v
	}
	syncRebuild := f.syncRebuild
	f.mu.RUnlock()

	scoped := projectID != ""
	if scoped && len(targets) == 0 {
		return nil, errors.New("工程依赖失效目标未注册")
	}
	seen := map[string]map[string]bool{}
	for _, key := range keys {
		if key.Kind == "" || key.Key == "" || key.Kind == DepKindRuntime {
			continue
		}
		for _, entry := range targets {
			var ids []string
			var err error
			if scoped {
				ids, err = entry.target.MarkProjectStaleByDependency(ctx, projectID, key.Kind, key.Key)
				if err != nil {
					return nil, err
				}
			} else {
				ids, err = entry.target.MarkStaleByDependency(ctx, key.Kind, key.Key)
			}
			if err != nil {
				logger.Scene("dependency").With("kind", key.Kind).With("key", key.Key).
					With("source", entry.sourceType).Error(err, "依赖失效标记失败（已降级，不影响内容写入）")
				continue
			}
			if len(ids) == 0 {
				continue
			}
			st := entry.sourceType
			if seen[st] == nil {
				seen[st] = map[string]bool{}
			}
			for _, id := range ids {
				if id == "" || seen[st][id] {
					continue
				}
				seen[st][id] = true
				affected[st] = append(affected[st], id)
			}
		}
	}

	for st, ids := range affected {
		sort.Strings(ids)
		r := rebuilders[st]
		if scoped {
			strict, ok := r.(projectStaleRebuilder)
			if !ok {
				return nil, errors.New("工程依赖重建目标未注册")
			}
			if err := strict.RebuildProjectStale(ctx, projectID, ids); err != nil {
				return nil, err
			}
			continue
		}
		if r == nil {
			continue
		}
		rebuildIDs := append([]string(nil), ids...)
		if !syncRebuild && f.runner != nil {
			f.runner.Go(ctx, func(taskCtx context.Context) error {
				if err := r.RebuildStale(taskCtx, rebuildIDs); err != nil {
					return fmt.Errorf("来源 %s 重建 %d 项: %w", st, len(rebuildIDs), err)
				}
				return nil
			})
		} else if err := r.RebuildStale(ctx, rebuildIDs); err != nil {
			logger.Scene("dependency").With("source", st).With("count", len(rebuildIDs)).Error(err, "依赖重建失败，保留待重建状态")
		}
	}
	if scoped && ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return affected, nil
}
