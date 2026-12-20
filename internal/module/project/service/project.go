package projectservice

import (
	"context"
	"errors"
	"fmt"
	json "go_wp/pkg/jsonx"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"gorm.io/gorm"

	projectcontract "go_wp/internal/module/project/contract"
	projectdto "go_wp/internal/module/project/dto"
	projectenums "go_wp/internal/module/project/enums"
	projectmodel "go_wp/internal/module/project/model"
	"go_wp/pkg/facing"
	"go_wp/pkg/i18n"
	"go_wp/pkg/logger"
	"go_wp/pkg/utils"
)

var _ projectcontract.ProjectService = (*Service)(nil)

var _ projectcontract.ModuleSettingsPort = (*Service)(nil)

type Service struct {
	model *projectmodel.Model

	retire projectcontract.LocaleRetirePort

	structureTemplateOpts projectcontract.StructureTemplateOptionsPort

	// templateCheck 是主题写事务内的模板存在性复核端口；设置引用结构模板时必需。
	templateCheck projectcontract.TemplateExistenceTxReader
}

// ProjectLinkDeps 是工程的晚接依赖：结构模板选项、模板存在性复核与语言退役。
type ProjectLinkDeps struct {
	StructureTemplates projectcontract.StructureTemplateOptionsPort
	TemplateExistence  projectcontract.TemplateExistenceTxReader
	LocaleRetire       projectcontract.LocaleRetirePort
}

// Link 接齐工程的晚接端口；nil 字段不会覆盖已接好的端口。
func (s *Service) Link(d ProjectLinkDeps) {
	if s == nil {
		return
	}
	if d.StructureTemplates != nil {
		s.structureTemplateOpts = d.StructureTemplates
	}
	if d.TemplateExistence != nil {
		s.templateCheck = d.TemplateExistence
	}
	if d.LocaleRetire != nil {
		s.retire = d.LocaleRetire
	}
}

// NewService 接数据库句柄，在本模块内组合 Model。
func NewService(db *gorm.DB) *Service {
	return &Service{model: projectmodel.NewProjectModel(db)}
}

var (
	ErrProjectNotFound = projectenums.Err(projectenums.ErrProjectNotFound)
	ErrProjectRequired = projectenums.Err(projectenums.ErrProjectRequired)
	ErrInvalidName     = projectenums.Err(projectenums.ErrInvalidName)
	ErrInvalidSettings = projectenums.Err(projectenums.ErrInvalidSettings)
	ErrInvalidParam    = projectenums.Err(projectenums.ErrInvalidParam)
)

func (s *Service) Create(ctx context.Context, req *projectdto.CreateReq) (res *projectdto.ProjectResp, err error) {
	if req == nil {
		return nil, ErrInvalidParam
	}
	name := strings.TrimSpace(req.Name)
	if name == "" || utf8.RuneCountInString(name) > 200 {
		return nil, ErrInvalidName
	}
	settings, err := normalizeSettings(req.Settings)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	e := &projectmodel.ProjectEntity{
		ID: uuid.NewString(), Name: name, Settings: settings, CreatedAt: now, UpdatedAt: now,
	}
	var initLang string
	if raw := strings.TrimSpace(req.DefaultLang); raw != "" {
		if lang, lerr := normalizeLangCode(raw); lerr == nil && lang != "" {
			initLang = lang
		}
	}
	if err = s.model.Transaction(ctx, func(tx *gorm.DB) error {
		if cerr := s.model.CreateTx(ctx, tx, e); cerr != nil {
			return cerr
		}
		// 创建工程时同事务建立一个默认草稿站（允许域名、语言与外观留空）。
		siteSvc := NewSiteService(tx, nil)
		if _, serr := siteSvc.CreateInitialDraftSiteTx(ctx, tx, e.ID, e.Name); serr != nil {
			return serr
		}
		if initLang != "" {
			if lerr := s.model.ReplaceLocalesTx(ctx, tx, e.ID, []projectmodel.LocaleEntity{{
				ProjectID: e.ID, Lang: initLang, SortOrder: 0, IsDefault: true, Enabled: true, CreatedAt: now, UpdatedAt: now,
			}}); lerr != nil {
				return lerr
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}

	if _, terr := s.ensureDefaultThemeNamed(ctx, e.ID, req.ThemeName); terr != nil {
		logger.Scene("project").With("project", e.ID).Error(terr, "创建默认主题失败")
	}
	return toResp(e), nil
}

func (s *Service) Detail(ctx context.Context, req *projectdto.DetailReq) (res *projectdto.ProjectResp, err error) {
	if req == nil || strings.TrimSpace(req.ID) == "" {
		return nil, ErrProjectNotFound
	}
	e, err := s.model.GetByID(ctx, req.ID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrProjectNotFound
	}
	if err != nil {
		return nil, err
	}
	return toResp(e), nil
}

func (s *Service) Update(ctx context.Context, req *projectdto.UpdateReq) (res *projectdto.ProjectResp, err error) {
	if req == nil {
		return nil, ErrInvalidParam
	}
	if strings.TrimSpace(req.ID) == "" {
		return nil, ErrProjectNotFound
	}
	name := strings.TrimSpace(req.Name)
	if name == "" || utf8.RuneCountInString(name) > 200 {
		return nil, ErrInvalidName
	}
	settings, err := normalizeSettings(req.Settings)
	if err != nil {
		return nil, err
	}
	existing, err := s.model.GetByID(ctx, req.ID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrProjectNotFound
	} else if err != nil {
		return nil, err
	}
	settings = preserveModulesSettings(existing.Settings, settings)
	if err = s.model.Update(ctx, req.ID, name, settings, time.Now().UTC()); err != nil {
		return nil, err
	}
	e, err := s.model.GetByID(ctx, req.ID)
	if err != nil {
		return nil, err
	}
	return toResp(e), nil
}

// preserveModulesSettings 在整份站点设置保存时保留未传入的 settings.modules 命名空间。
func preserveModulesSettings(oldRaw, newRaw json.RawMessage) json.RawMessage {
	if len(oldRaw) == 0 {
		return newRaw
	}
	var oldObj, newObj map[string]any
	if json.Unmarshal(oldRaw, &oldObj) != nil || oldObj == nil {
		return newRaw
	}
	oldModules, ok := oldObj["modules"]
	if !ok || oldModules == nil {
		return newRaw
	}
	if json.Unmarshal(newRaw, &newObj) != nil || newObj == nil {
		return newRaw
	}
	if _, exists := newObj["modules"]; exists {
		return newRaw
	}
	newObj["modules"] = oldModules
	merged, err := json.Marshal(newObj)
	if err != nil {
		return newRaw
	}
	return merged
}

func isValidModuleNamespace(ns string) bool {
	if ns == "" || len(ns) > 32 {
		return false
	}
	for i := 0; i < len(ns); i++ {
		c := ns[i]
		if !((c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '_') {
			return false
		}
	}
	return true
}

// GetModuleSettings 读取指定工程下某模块的 JSON 配置对象（projects.settings.modules.<namespace>）。
func (s *Service) GetModuleSettings(ctx context.Context, projectID, namespace string) (json.RawMessage, error) {
	pid := strings.TrimSpace(projectID)
	ns := strings.TrimSpace(namespace)
	if pid == "" || !isValidModuleNamespace(ns) {
		return nil, ErrInvalidParam
	}
	raw, err := s.model.GetModuleSettings(ctx, pid, ns)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrProjectNotFound
	}
	return raw, err
}

// SaveModuleSettings 原子保存指定工程下某模块的 JSON 配置对象。
func (s *Service) SaveModuleSettings(ctx context.Context, projectID, namespace string, data json.RawMessage) error {
	pid := strings.TrimSpace(projectID)
	ns := strings.TrimSpace(namespace)
	if pid == "" || !isValidModuleNamespace(ns) {
		return ErrInvalidParam
	}
	normalized, err := normalizeSettings(data)
	if err != nil {
		return err
	}
	err = s.model.SaveModuleSettings(ctx, pid, ns, normalized, time.Now().UTC())
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrProjectNotFound
	}
	return err
}

func (s *Service) Exists(ctx context.Context, id string) (exists bool, err error) {
	if strings.TrimSpace(id) == "" {
		return false, nil
	}
	if _, err = s.model.GetByID(ctx, id); errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	return true, nil
}

// ResolveProjectID 解析显式传入或单工程默认工程 ID：
// 显式传入时校验工程存在性（不存在返回 404 ErrProjectNotFound）；
// 未传入时仅当系统内恰好存在一个工程时自动选中，否则返回 400 ErrProjectRequired。
func (s *Service) ResolveProjectID(ctx context.Context, explicit string) (string, error) {
	if s == nil || s.model == nil {
		return "", facing.WithStatus(ErrProjectRequired, http.StatusBadRequest)
	}
	if id := strings.TrimSpace(explicit); id != "" {
		ok, err := s.Exists(ctx, id)
		if err != nil {
			return "", err
		}
		if !ok {
			return "", facing.WithStatus(ErrProjectNotFound, http.StatusNotFound)
		}
		return id, nil
	}
	list, err := s.List(ctx)
	if err != nil {
		return "", err
	}
	if len(list) != 1 {
		return "", facing.WithStatus(ErrProjectRequired, http.StatusBadRequest)
	}
	return list[0].ID, nil
}

func normalizeSettings(raw json.RawMessage) (json.RawMessage, error) {
	if len(raw) == 0 {
		return json.RawMessage(`{}`), nil
	}
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil || obj == nil {
		return nil, ErrInvalidSettings
	}
	normalized, err := json.Marshal(obj)
	if err != nil {
		return nil, ErrInvalidSettings
	}
	return normalized, nil
}

func toResp(e *projectmodel.ProjectEntity) *projectdto.ProjectResp {
	return &projectdto.ProjectResp{
		ID: e.ID, Name: e.Name, Settings: e.Settings, CreatedAt: utils.NewJSONTime(e.CreatedAt), UpdatedAt: utils.NewJSONTime(e.UpdatedAt),
	}
}

func (s *Service) List(ctx context.Context) (res []projectdto.ProjectResp, err error) {
	entities, err := s.model.ListAll(ctx)
	if err != nil {
		return nil, err
	}
	res = make([]projectdto.ProjectResp, 0, len(entities))
	for i := range entities {
		res = append(res, projectdto.ProjectResp{
			ID: entities[i].ID, Name: entities[i].Name, Settings: entities[i].Settings,
			CreatedAt: utils.NewJSONTime(entities[i].CreatedAt), UpdatedAt: utils.NewJSONTime(entities[i].UpdatedAt),
		})
	}
	return res, nil
}

// ListProjectIDs 返回全部有效工程 ID 列表。
func (s *Service) ListProjectIDs(ctx context.Context) ([]string, error) {
	list, err := s.List(ctx)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(list))
	for i := range list {
		if id := strings.TrimSpace(list[i].ID); id != "" {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

func (s *Service) ListRetentionPolicies(ctx context.Context) (res []projectdto.RetentionPolicyResp, err error) {
	entities, err := s.model.ListRetentionPolicies(ctx)
	if err != nil {
		return nil, err
	}
	res = make([]projectdto.RetentionPolicyResp, 0, len(entities))
	for i := range entities {
		res = append(res, projectdto.RetentionPolicyResp{
			ProjectID:     entities[i].ID,
			RetentionDays: entities[i].AnalyticsRetentionDays,
		})
	}
	return res, nil
}

var _ projectcontract.ShippingPolicyReader = (*Service)(nil)

func (s *Service) ShippingPolicyOf(ctx context.Context, projectID string) (policy projectdto.ShippingPolicy, err error) {
	id := strings.TrimSpace(projectID)
	if id == "" {
		return projectdto.ShippingPolicy{}, nil
	}
	e, gerr := s.model.GetByID(ctx, id)
	if errors.Is(gerr, gorm.ErrRecordNotFound) {
		logger.Scene("project").With("project", id).
			Warn("读站点运费规则时工程不存在，本次结算按不收运费处理")
		return projectdto.ShippingPolicy{}, nil
	}
	if gerr != nil {
		return projectdto.ShippingPolicy{}, gerr
	}
	fields := projectdto.ParseSiteSettings(e.Settings)
	policy, nerr := projectdto.NormalizeShippingPolicy(fields.ShippingBaseFee, fields.ShippingFreeThreshold)
	if nerr != nil {

		logger.Scene("project").With("project", id).Error(nerr,
			"站点运费配置非法（负数或超上限），本次结算按不收运费处理；请到站点设置页改正")
		return projectdto.ShippingPolicy{}, nil
	}
	return policy, nil
}

func (s *Service) SiteLangURLMode(ctx context.Context, projectID string) (raw string, err error) {
	id := strings.TrimSpace(projectID)
	if id == "" {
		return "", nil
	}
	e, err := s.model.GetByID(ctx, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return "", nil
		}
		return "", err
	}
	if e == nil {
		return "", nil
	}
	return strings.TrimSpace(projectdto.ParseSiteSettings(e.Settings).LangURLMode), nil
}

func (s *Service) StructureTemplateOptions(ctx context.Context, projectID string) (
	opts []projectcontract.StructureTemplateOption, err error) {
	if strings.TrimSpace(projectID) == "" {
		return nil, nil
	}
	if s.structureTemplateOpts == nil {
		logger.Scene("theme").Warn("结构模板候选端口未装配：主题设置页的「选结构模板」下拉只有「不绑定」")
		return nil, nil
	}
	return s.structureTemplateOpts.ListStructureTemplateOptions(ctx, projectID)
}

var errLocaleInvalid = errors.New("语言清单不合法")

var errLocaleRetireNeeded = errors.New("禁用语言需要确认")

var ErrLocaleNoTranslations = errors.New("该语言没有任何界面词条")

func (s *Service) ListLocales(ctx context.Context, projectID string) (res []projectdto.LocaleResp, err error) {
	if strings.TrimSpace(projectID) == "" {
		return nil, errLocaleInvalid
	}
	rows, err := s.model.ListLocales(ctx, projectID)
	if err != nil {
		return nil, err
	}
	res = make([]projectdto.LocaleResp, 0, len(rows))
	for _, r := range rows {
		res = append(res, projectdto.LocaleResp{
			Lang: r.Lang, SortOrder: r.SortOrder, IsDefault: r.IsDefault, Enabled: r.Enabled,
		})
	}
	return res, nil
}

func (s *Service) EnabledLangs(ctx context.Context, projectID string) (langs []string, err error) {
	rows, err := s.model.ListLocales(ctx, projectID)
	if err != nil {

		return []string{i18n.GetDefaultLang()}, nil
	}
	for _, r := range rows {
		if r.Enabled {
			langs = append(langs, r.Lang)
		}
	}
	if len(langs) == 0 {
		return []string{i18n.GetDefaultLang()}, nil
	}
	return langs, nil
}

func (s *Service) DefaultLocale(ctx context.Context, projectID string) (lang string, err error) {
	rows, err := s.model.ListLocales(ctx, projectID)
	if err != nil {
		return i18n.GetDefaultLang(), nil
	}
	for _, r := range rows {
		if r.IsDefault {
			return r.Lang, nil
		}
	}
	return i18n.GetDefaultLang(), nil
}

func (s *Service) SaveLocales(ctx context.Context, req *projectdto.LocalesSaveReq) (res []projectdto.LocaleResp, err error) {
	if req == nil || strings.TrimSpace(req.ProjectID) == "" || len(req.Locales) == 0 {
		return nil, errLocaleInvalid
	}
	now := time.Now().UTC()
	seen := map[string]bool{}
	rows := make([]projectmodel.LocaleEntity, 0, len(req.Locales))
	defaultIdx := -1
	for idx, item := range req.Locales {
		lang, lerr := normalizeLangCode(item.Lang)
		if lerr != nil {
			return nil, lerr
		}
		if seen[lang] {
			return nil, errLocaleInvalid
		}
		seen[lang] = true
		enabled := true
		if item.Enabled != nil {
			enabled = *item.Enabled
		}
		if item.IsDefault {
			if defaultIdx >= 0 {
				return nil, errLocaleInvalid
			}
			if !enabled {
				return nil, errLocaleInvalid
			}
			defaultIdx = idx
		}
		rows = append(rows, projectmodel.LocaleEntity{
			ProjectID: req.ProjectID, Lang: lang, SortOrder: idx, IsDefault: false,
			Enabled: enabled, CreatedAt: now, UpdatedAt: now,
		})
	}

	if defaultIdx < 0 {
		for i := range rows {
			if rows[i].Enabled {
				defaultIdx = i
				break
			}
		}
		if defaultIdx < 0 {
			return nil, errLocaleInvalid
		}
	}
	rows[defaultIdx].IsDefault = true

	beforeEnabled := s.enabledLangsOf(ctx, req.ProjectID)
	wasEnabled := make(map[string]bool, len(beforeEnabled))
	for _, l := range beforeEnabled {
		wasEnabled[l] = true
	}
	newLangs := make([]string, 0, len(rows))
	for i := range rows {
		if rows[i].Enabled && !wasEnabled[rows[i].Lang] {
			newLangs = append(newLangs, rows[i].Lang)
		}
	}
	if len(newLangs) > 0 {
		counts, cerr := i18n.CountByLangs(ctx, newLangs)
		switch {
		case errors.Is(cerr, i18n.ErrI18nUnavailable):
			logger.Scene("project").With("project", req.ProjectID).With("langs", newLangs).
				Warn("词条存储未接入，跳过语言准入校验（生产装配下不会出现）")
		case cerr != nil:
			logger.Scene("project").With("project", req.ProjectID).With("langs", newLangs).
				Error(cerr, "校验语言词条数失败，本次保存被拒绝")
			return nil, cerr
		default:
			for _, lang := range newLangs {
				if counts[lang] == 0 {
					logger.Scene("project").With("project", req.ProjectID).With("lang", lang).
						Warn("新增/新启用的语言没有任何启用中的词条，拒绝保存")
					return nil, fmt.Errorf("%w: %s", ErrLocaleNoTranslations, lang)
				}
			}
		}
	}

	after := map[string]bool{}
	for i := range rows {
		if rows[i].Enabled {
			after[rows[i].Lang] = true
		}
	}
	removed := make([]string, 0, len(beforeEnabled))
	for _, lang := range beforeEnabled {
		if !after[lang] {
			removed = append(removed, lang)
		}
	}
	if len(removed) > 0 && s.retire != nil {
		total, impacted := s.localeRetireImpact(ctx, req.ProjectID, removed)
		if total > 0 && !req.ConfirmRetire {
			return nil, fmt.Errorf("%w：禁用 %s 会让 %d 条已激活路径失去归属，确认后重试",
				errLocaleRetireNeeded, strings.Join(impacted, "、"), total)
		}
	}
	if err = s.model.ReplaceLocales(ctx, req.ProjectID, rows); err != nil {
		return nil, err
	}

	if len(removed) > 0 {
		if s.retire == nil {
			logger.Scene("project").With("project", req.ProjectID).
				Warn("语言下线端口未接入，被禁用语言的路由不会被清理")
		} else {
			if _, rerr := s.retire.RetireLocales(ctx, req.ProjectID, removed); rerr != nil {
				return nil, fmt.Errorf("语言 %s 的路由下线失败: %w", strings.Join(removed, "、"), rerr)
			}
		}
	}
	return s.ListLocales(ctx, req.ProjectID)
}

func (s *Service) enabledLangsOf(ctx context.Context, projectID string) []string {
	list, err := s.ListLocales(ctx, projectID)
	if err != nil {
		return nil
	}
	out := make([]string, 0, len(list))
	for _, item := range list {
		if item.Enabled {
			out = append(out, item.Lang)
		}
	}
	return out
}

func (s *Service) localeRetireImpact(ctx context.Context, projectID string, langs []string) (total int, impacted []string) {
	byLang, err := s.retire.LocaleRetireImpacts(ctx, projectID, langs)
	if err != nil {
		return 0, nil
	}
	for _, lang := range langs {
		if n := byLang[lang]; n > 0 {
			total += n
			impacted = append(impacted, lang)
		}
	}
	return total, impacted
}

func normalizeLangCode(raw string) (string, error) {
	lang := strings.TrimSpace(raw)
	if lang == "" || len(lang) > 35 {
		return "", errLocaleInvalid
	}
	for _, r := range lang {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-':
		default:
			return "", errLocaleInvalid
		}
	}
	return lang, nil
}
