package l10nservice

import (
	"context"
	"errors"
	"strings"
	"sync"

	"gorm.io/gorm"

	l10ncontract "go_wp/internal/module/l10n/contract"
	l10nenums "go_wp/internal/module/l10n/enums"
	l10nmodel "go_wp/internal/module/l10n/model"
	"go_wp/pkg/cache"
	"go_wp/pkg/l10n"
	"go_wp/pkg/publish"
	"go_wp/pkg/rls"
)

// DependencyInvalidator 是发布失效端口（组合根接 *publish.Fanout）。
// 生效写与删除只失效读过该实体的产物，不按 scope 粗粒度整站失效。
type DependencyInvalidator interface {
	Invalidate(ctx context.Context, kind, key string)
}

// Deps 是本地化服务的装配依赖声明。
type Deps struct {
	DB *gorm.DB

	// Registry 由组合根显式构造并注入（AGENTS.md 不变量 9）。
	Registry *l10n.Registry

	// Invalidator 为 nil 时只写库不标记待重建。
	Invalidator DependencyInvalidator

	// SlugPolicy 按工程解析站点语言 URL 方案与语言清单，供 slug 槽位归一化
	// 与保留前缀校验。由组合根注入（读 project 配置）；nil 时只做基础语法校验。
	SlugPolicy func(ctx context.Context, projectID string) (publish.SlugPolicy, error)

	// Directory 是按实体类型列举实体的只读目录，由组合根填入各模块实现。
	Directory *Directory

	// Locales 返回工程启用语种与主语言（组合根注入 project 读口）。
	Locales func(ctx context.Context, projectID string) (langs []string, defaultLang string, err error)

	// Translator 是槽位级 AI 翻译端口（实现在 ai 模块 outbound，由组合根注入）。
	// nil 时手动派发返回 ErrTranslatorUnavailable，自动派发静默不入队。
	Translator l10n.SlotTranslator

	// ProjectIDs 返回全部工程 id，供后台 worker 重启后恢复 pending 作业。
	// nil 时只消费本进程内被唤醒的工程。
	ProjectIDs func(ctx context.Context) ([]string, error)

	// MaxConcurrency 是进程级 AI 作业并发上限（单工程上限由工程设置收紧）。
	MaxConcurrency int

	// Progress 是 AI 预译进度广播端口（组合根注入 *realtime.Hub）。
	// 为 nil 时只读进度查询照常工作，状态变更不推送。
	Progress ProgressBroadcaster
}

// Service 提供本地化快照、写入与实体 Provider 注册。
type Service struct {
	db          *gorm.DB
	model       *l10nmodel.Model
	registry    *l10n.Registry
	invalidator DependencyInvalidator
	slugPolicy  func(ctx context.Context, projectID string) (publish.SlugPolicy, error)
	directory   *Directory
	locales     func(ctx context.Context, projectID string) (langs []string, defaultLang string, err error)

	translator     l10n.SlotTranslator
	roleKeys       func(string) []string
	experts        l10ncontract.MarketExperts
	jobs           *l10nmodel.JobModel
	settings       *l10nmodel.SettingModel
	projectIDs     func(ctx context.Context) ([]string, error)
	maxConcurrency int
	// progress 是 AI 预译进度广播端口，装配期一次写入。
	progress ProgressBroadcaster

	// sourceCache 是内容译文读路径（TranslateSources）的进程内热缓存，
	// 键为 l10n:{projectID}:{lang}:{field}:{hash}；写入路径提交后精确失效。
	sourceCache *cache.LocalCache[string, string]

	mu       sync.Mutex
	projects map[string]struct{}
	wake     chan struct{}
}

// New 构造服务。Registry 由组合根显式构造并注入（AGENTS.md 不变量 9）。
func New(d Deps) *Service {
	registry := d.Registry
	if registry == nil {
		registry = l10n.NewRegistry()
	}
	directory := d.Directory
	if directory == nil {
		directory = NewDirectory()
	}
	maxConcurrency := d.MaxConcurrency
	if maxConcurrency <= 0 {
		maxConcurrency = 4
	}
	return &Service{
		db: d.DB, model: l10nmodel.New(d.DB), registry: registry,
		invalidator: d.Invalidator, slugPolicy: d.SlugPolicy,
		directory: directory, locales: d.Locales,
		translator: d.Translator, jobs: l10nmodel.NewJobModel(d.DB),
		settings: l10nmodel.NewSettingModel(d.DB), projectIDs: d.ProjectIDs,
		maxConcurrency: maxConcurrency, progress: d.Progress,
		sourceCache: newSourceCache(),
		projects:    make(map[string]struct{}), wake: make(chan struct{}, 1),
	}
}

// facingL10nErr 把 Provider 返回的内部哨兵错误收敛成带 key 的业务错误；
// 其余错误保持原样，由出口按内部错误归口成 500。
func facingL10nErr(err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, l10n.ErrNotFound):
		return l10nenums.Err(l10nenums.ErrNoEntity)
	case errors.Is(err, l10n.ErrInvalidKey):
		return l10nenums.Err(l10nenums.ErrInvalidParam)
	case errors.Is(err, l10n.ErrConflict):
		return l10nenums.Err(l10nenums.ErrConflict)
	}
	return err
}

// invalidateEntity 标记读过该实体槽位的产物待重建。
// 草稿写入不调它：草稿不进构建，线上不该因此失效。
func (s *Service) invalidateEntity(ctx context.Context, entityType, entityID string) {
	if s == nil || s.invalidator == nil || entityType == "" || entityID == "" {
		return
	}
	key := publish.L10nKey(entityType, entityID)
	s.invalidator.Invalidate(ctx, key.Kind, key.Key)
}

// TranslatorReady 报告是否装配了 AI 翻译器。
func (s *Service) TranslatorReady() bool { return s != nil && s.translator != nil }

// SetTranslator 由组合根在 AI 模块装配完成后注入（装配期一次写入，worker 启动在其后）。
func (s *Service) SetTranslator(t l10n.SlotTranslator, roleKeys func(string) []string, experts l10ncontract.MarketExperts) {
	if s == nil {
		return
	}
	s.translator = t
	s.roleKeys = roleKeys
	s.experts = experts
}

// Model 暴露模型给同模块的装配代码。
func (s *Service) Model() *l10nmodel.Model { return s.model }

// LocalesOf 返回工程启用语种与主语言；未注入读口时返回零值。
func (s *Service) LocalesOf(ctx context.Context, projectID string) (langs []string, defaultLang string, err error) {
	if s == nil || s.locales == nil {
		return nil, "", nil
	}
	return s.locales(ctx, projectID)
}

// Directory 暴露实体目录，供组合根注册各业务模块的列举实现。
func (s *Service) Directory() *Directory { return s.directory }

// Registry 暴露槽位注册表，供组合根注册各实体 Provider。
func (s *Service) Registry() *l10n.Registry { return s.registry }

// SnapshotFor 读取多个实体在指定语言下的已审译文，冻结成发布快照。
// 空语言集合表示所有已存语言；空实体集合返回 nil。
func (s *Service) SnapshotFor(ctx context.Context, projectID string, refs []l10n.EntityRef, langs []string) (*publish.L10nSnapshot, error) {
	idsByType := make(map[string][]string, len(refs))
	for _, ref := range refs {
		if ref.Empty() {
			continue
		}
		idsByType[ref.Type] = append(idsByType[ref.Type], ref.ID)
	}
	if len(idsByType) == 0 {
		return nil, nil
	}
	langSet := make(map[string]bool, len(langs))
	for _, lang := range langs {
		lang = strings.TrimSpace(lang)
		if lang != "" {
			langSet[lang] = true
		}
	}
	var rows []publish.L10nRow
	for entityType, ids := range idsByType {
		stored, err := s.model.ApprovedRows(ctx, projectID, entityType, ids)
		if err != nil {
			return nil, err
		}
		for _, row := range stored {
			if len(langSet) > 0 && !langSet[row.Lang] {
				continue
			}
			if row.ApprovedText == nil || *row.ApprovedText == "" {
				continue
			}
			rows = append(rows, publish.L10nRow{
				EntityType: row.EntityType,
				EntityID:   row.EntityID,
				SlotPath:   row.SlotPath,
				Lang:       row.Lang,
				FieldKind:  string(row.FieldKind),
				Text:       *row.ApprovedText,
				SourceHash: derefString(row.ApprovedSourceHash),
			})
		}
	}
	// 显式商品绑定直接消费冻结快照，必须与商品集合一样排除过期或不安全的长描述。
	rows, err := s.currentProductHTML(ctx, projectID, rows)
	if err != nil {
		return nil, err
	}
	return publish.NewL10nSnapshot(rows), nil
}

func (s *Service) currentProductHTML(ctx context.Context, projectID string, rows []publish.L10nRow) ([]publish.L10nRow, error) {
	seen := make(map[string]bool)
	var ids []string
	for _, row := range rows {
		if row.EntityType == l10n.EntityProduct && row.SlotPath == "description" && !seen[row.EntityID] {
			ids = append(ids, row.EntityID)
			seen[row.EntityID] = true
		}
	}
	if len(ids) == 0 {
		return rows, nil
	}
	provider, _ := s.registry.ProviderOf(l10n.EntityProduct)
	var slots map[string][]l10n.SourceSlot
	if batch, ok := provider.(l10n.BatchSlotProvider); ok {
		var err error
		slots, err = rls.InProjectScopeTx(ctx, s.db, projectID, func(tx *gorm.DB) (map[string][]l10n.SourceSlot, error) {
			return batch.SlotsBatch(ctx, tx, projectID, ids)
		})
		if err != nil {
			return nil, err
		}
	}
	hashes := make(map[string]string, len(ids))
	for id, fields := range slots {
		for _, field := range fields {
			if field.Path == "description" && field.Kind == l10n.KindHTML {
				if hash, err := l10n.SourceHash(field.Text, field.Kind); err == nil {
					hashes[id] = hash
				}
			}
		}
	}
	out := rows[:0]
	for _, row := range rows {
		if row.EntityType == l10n.EntityProduct && row.SlotPath == "description" {
			if row.FieldKind != string(l10n.KindHTML) || row.SourceHash == "" || hashes[row.EntityID] != row.SourceHash {
				continue
			}
			clean, err := l10n.SanitizeHTML(row.Text)
			if err != nil || clean == "" {
				continue
			}
			row.Text = clean
		}
		out = append(out, row)
	}
	return out, nil
}

func derefString(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}
