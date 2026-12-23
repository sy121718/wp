package contenttemplateservice

import (
	"context"
	"errors"
	json "go_wp/pkg/jsonx"
	publish "go_wp/pkg/publish"
	"strings"

	"gorm.io/gorm"

	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
	contenttemplateenums "go_wp/internal/module/contenttemplate/enums"
	contenttemplatemodel "go_wp/internal/module/contenttemplate/model"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/builder"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/logger"
	"go_wp/pkg/utils"
)

const systemCreator = "00000000-0000-0000-0000-000000000000"

type Service struct {
	m        *contenttemplatemodel.Model
	project  projectcontract.ProjectReader
	registry core.EntitySourceRegistry

	invalidator *publish.Fanout

	// 影响面反查的只读登记端口；未登记任何提供方时 Impact 回答「不可用」。
	impactProviders []contenttemplatecontract.ImpactProvider

	// refs 是删除事务内的引用反查端口；未装配时删除 fail-closed。
	refs contenttemplatecontract.TemplateReferenceTxReader
}

// NewService 交出内容模板服务：库表在内部组合，工程与实体源注册表是构造实参；
// 失效扇出与影响面读口属于跨模块端口，仍由应用启动层回填。
func NewService(db *gorm.DB, project projectcontract.ProjectReader,
	registry core.EntitySourceRegistry) *Service {
	return &Service{m: contenttemplatemodel.NewModel(db), project: project, registry: registry}
}

// ContentTemplateLinkDeps 是内容模板的晚接依赖：失效扇出与影响面反查登记口。
type ContentTemplateLinkDeps struct {
	Invalidator     *publish.Fanout
	ImpactProviders []contenttemplatecontract.ImpactProvider
	ReferencePort   contenttemplatecontract.TemplateReferenceTxReader
}

// Link 接齐内容模板的晚接端口；nil 字段不会覆盖已接好的端口。
func (s *Service) Link(d ContentTemplateLinkDeps) {
	if s == nil {
		return
	}
	if d.Invalidator != nil {
		s.invalidator = d.Invalidator
	}
	if d.ReferencePort != nil {
		s.refs = d.ReferencePort
	}
	if d.ImpactProviders != nil {
		providers := make([]contenttemplatecontract.ImpactProvider, 0, len(d.ImpactProviders))
		for _, p := range d.ImpactProviders {
			if p != nil {
				providers = append(providers, p)
			}
		}
		s.impactProviders = providers
	}
}

const ctInvalidatorSampleLimit = 5

func sampleDepIDs(ids []string) string {
	if len(ids) <= ctInvalidatorSampleLimit {
		return strings.Join(ids, ",")
	}
	return strings.Join(ids[:ctInvalidatorSampleLimit], ",") + ",…"
}

func (s *Service) notifyTemplateChanged(ctx context.Context, templateID string) {
	if s == nil || s.invalidator == nil || strings.TrimSpace(templateID) == "" {
		return
	}
	k := publish.ContentTemplateKey(templateID)
	affected := s.invalidator.InvalidateKeys(ctx, publish.DepKey{Kind: k.Kind, Key: k.Key})
	if len(affected) == 0 {
		logger.Scene("contenttemplate").With("kind", k.Kind).With("key", k.Key).
			Info("模板变更未命中任何产物（可能尚无页面 / 实例引用它）")
		return
	}
	entry := logger.Scene("contenttemplate").With("kind", k.Kind).With("key", k.Key)
	for _, st := range []string{publish.SourceTypePage, publish.SourceTypePresentation} {
		ids := affected[st]
		if len(ids) == 0 {
			continue
		}
		entry = entry.With(st+"_count", len(ids)).With(st+"_sample", sampleDepIDs(ids))
	}
	entry.Info("模板变更的失效影响面（已标记待重建）")
}

// ResolveStructureDocument 解析页面构建期结构模板文档，直接实现页面结构模板文档端口。
func (s *Service) ResolveStructureDocument(ctx context.Context, projectID, templateID string) ([]byte, error) {
	if s == nil {
		return nil, errors.New("contenttemplate 服务未装配")
	}
	tpl, err := s.ResolveTemplateByIDScoped(ctx, projectID, templateID)
	if err != nil {
		return nil, err
	}
	if tpl == nil || len(tpl.Document) == 0 {
		return nil, errors.New("结构模板无可用文档")
	}
	return tpl.Document, nil
}

// ListStructureTemplateOptions 列出 header/footer 等结构模板候选，直接实现工程主题设置候选端口。
func (s *Service) ListStructureTemplateOptions(ctx context.Context, projectID string) ([]projectcontract.StructureTemplateOption, error) {
	if s == nil || strings.TrimSpace(projectID) == "" {
		return nil, nil
	}
	list, err := s.List(ctx, &contenttemplatecontract.ListReq{ProjectID: projectID})
	if err != nil {
		return nil, err
	}
	var opts []projectcontract.StructureTemplateOption
	for _, t := range list {
		if t == nil || !contenttemplatecontract.IsStructureTemplateType(t.EntityType) {
			continue
		}
		opts = append(opts, projectcontract.StructureTemplateOption{
			ID: t.ID, Name: t.Name, EntityType: t.EntityType, IsDefault: t.IsDefault,
		})
	}
	return opts, nil
}

func (s *Service) validEntityType(entityType string) bool {
	if contenttemplatemodel.IsStructureTemplateType(entityType) {
		return true
	}
	switch strings.TrimSpace(entityType) {
	case contenttemplatemodel.EntityTypeCommerce, contenttemplatemodel.EntityTypeSystem:
		return true
	}
	return s.registry != nil && s.registry.IsValidType(entityType)
}

var (
	_ contenttemplatecontract.ContentTemplateService = (*Service)(nil)
	_ projectcontract.StructureTemplateOptionsPort   = (*Service)(nil)
)

func structureSlotLabel(slot string) string {
	switch slot {
	case builder.SlotHeader:
		return "页眉"
	case builder.SlotFooter:
		return "页脚"
	case "announcement":
		return "公告条"
	case "popup":
		return "弹窗"
	default:
		return "结构槽位 " + slot
	}
}

func toResp(e *contenttemplatemodel.TemplateEntity) *contenttemplatedto.TemplateResp {
	cond := e.Conditions
	if len(cond) == 0 {
		cond = json.RawMessage(`{}`)
	}
	return &contenttemplatedto.TemplateResp{
		ProjectID:     e.ProjectID,
		ID:            e.ID,
		Name:          e.Name,
		EntityType:    e.EntityType,
		TemplateRole:  e.TemplateRole,
		IsDefault:     e.IsDefault,
		Conditions:    cond,
		Priority:      e.Priority,
		DraftVersion:  e.DraftVersion,
		DraftDocument: e.DraftDocument,
		UpdatedAt:     utils.NewJSONTime(e.UpdatedAt),
	}
}

func (s *Service) fanoutProjectIDs(ctx context.Context) ([]string, error) {
	if s == nil || s.project == nil {
		return nil, contenttemplateenums.Err(contenttemplateenums.ErrProjectRequired)
	}
	list, err := s.project.List(ctx)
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
		return nil, contenttemplateenums.Err(contenttemplateenums.ErrProjectRequired)
	}
	return ids, nil
}

func (s *Service) locateTemplate(ctx context.Context, id string) (*contenttemplatemodel.TemplateEntity, error) {
	ids, err := s.fanoutProjectIDs(ctx)
	if err != nil {
		return nil, err
	}
	var lastErr error = gorm.ErrRecordNotFound
	for _, projectID := range ids {
		if ctx.Err() != nil {
			break
		}
		e, gerr := s.m.Get(ctx, projectID, id)
		if gerr == nil {
			return e, nil
		}
		lastErr = gerr
		if !errors.Is(gerr, gorm.ErrRecordNotFound) {
			return nil, gerr
		}
	}
	return nil, lastErr
}

func (s *Service) resolveProjectID(ctx context.Context, explicit string) (string, error) {
	missingErr := contenttemplateenums.Err(contenttemplateenums.ErrProjectRequired)
	if s == nil {
		return "", missingErr
	}
	return projectcontract.Resolve(ctx, s.project, explicit, missingErr)
}
