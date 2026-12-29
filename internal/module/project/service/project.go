package projectservice

import (
	"context"
	"errors"
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"gorm.io/gorm"

	projectcontract "go_wp/internal/module/project/contract"
	projectdto "go_wp/internal/module/project/dto"
	projectenums "go_wp/internal/module/project/enums"
	projectmodel "go_wp/internal/module/project/model"
	"go_wp/pkg/cache"
	"go_wp/pkg/database"
	"go_wp/pkg/i18n"
	"go_wp/pkg/logger"
	"go_wp/pkg/rls"
	"go_wp/pkg/task"
	"go_wp/pkg/utils"
)

var _ projectcontract.ModuleSettingsPort = (*Service)(nil)

type Service struct {
	features          featureRegistry
	onThemeChanged    func(context.Context, string, string) error
	onFeaturesChanged func(context.Context, string, []string) error
	model             *projectmodel.Model

	retire projectcontract.LocaleRetirePort

	structureTemplateOpts projectcontract.StructureTemplateOptionsPort

	// templateCheck 是主题写事务内的模板存在性复核端口；设置引用结构模板时必需。
	templateCheck projectcontract.TemplateExistenceTxReader

	cacheInitOnce       sync.Once
	cacheMu             sync.Mutex
	cacheEpoch          uint64
	detailCache         *cache.LocalCache[string, projectdto.ProjectResp]
	moduleSettingsCache *cache.LocalCache[string, map[string]json.RawMessage]
}

const (
	projectCacheTTL      = 15 * time.Second
	projectCacheCapacity = 256
)

func cloneProjectResp(r projectdto.ProjectResp) projectdto.ProjectResp {
	if len(r.Settings) > 0 {
		r.Settings = append(json.RawMessage(nil), r.Settings...)
	}
	return r
}

func cloneModuleSettingsMap(in map[string]json.RawMessage) map[string]json.RawMessage {
	if in == nil {
		return nil
	}
	out := make(map[string]json.RawMessage, len(in))
	for k, v := range in {
		if len(v) > 0 {
			out[k] = append(json.RawMessage(nil), v...)
		} else {
			out[k] = v
		}
	}
	return out
}

func (s *Service) ensureCaches() {
	s.cacheInitOnce.Do(func() {
		if s.detailCache == nil {
			s.detailCache = cache.NewLocalCache(cache.LocalOptions[string, projectdto.ProjectResp]{
				Capacity:    projectCacheCapacity,
				Shards:      4,
				TTL:         projectCacheTTL,
				CopyOnRead:  cloneProjectResp,
				CopyOnWrite: cloneProjectResp,
			})
		}
		if s.moduleSettingsCache == nil {
			s.moduleSettingsCache = cache.NewLocalCache(cache.LocalOptions[string, map[string]json.RawMessage]{
				Capacity:    projectCacheCapacity,
				Shards:      4,
				TTL:         projectCacheTTL,
				CopyOnRead:  cloneModuleSettingsMap,
				CopyOnWrite: cloneModuleSettingsMap,
			})
		}
	})
}

func (s *Service) invalidateProjectCache(projectID string) {
	pid := strings.TrimSpace(projectID)
	s.ensureCaches()
	s.cacheMu.Lock()
	s.cacheEpoch++
	s.detailCache.Delete(pid)
	s.moduleSettingsCache.Delete(pid)
	s.cacheMu.Unlock()
}

// ProjectLinkDeps 是工程的晚接依赖：主题和站点重建、结构模板与语言退役。
type ProjectLinkDeps struct {
	OnThemeChanged     func(context.Context, string, string) error
	OnFeaturesChanged  func(context.Context, string, []string) error
	StructureTemplates projectcontract.StructureTemplateOptionsPort
	TemplateExistence  projectcontract.TemplateExistenceTxReader
	LocaleRetire       projectcontract.LocaleRetirePort
}

// Link 接齐工程的晚接端口；nil 字段不会覆盖已接好的端口。
func (s *Service) Link(d ProjectLinkDeps) {
	if s == nil {
		return
	}
	if d.OnThemeChanged != nil {
		s.onThemeChanged = d.OnThemeChanged
	}
	if d.OnFeaturesChanged != nil {
		s.onFeaturesChanged = d.OnFeaturesChanged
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
	s := &Service{model: projectmodel.NewProjectModel(db)}
	s.ensureCaches()
	return s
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
	settings, err := generalSettings(nil, req.Settings)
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
	if err = s.model.TransactionScoped(ctx, e.ID, func(tx *gorm.DB) error {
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
	return toResp(e)
}

func (s *Service) Detail(ctx context.Context, req *projectdto.DetailReq) (res *projectdto.ProjectResp, err error) {
	if req == nil || strings.TrimSpace(req.ID) == "" {
		return nil, ErrProjectNotFound
	}
	id := strings.TrimSpace(req.ID)
	s.ensureCaches()
	s.cacheMu.Lock()
	epoch := s.cacheEpoch
	s.cacheMu.Unlock()
	if cached, ok := s.detailCache.Get(id); ok && !database.InTx(ctx) {
		return &cached, nil
	}
	e, err := s.model.GetByID(ctx, id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrProjectNotFound
	}
	if err != nil {
		return nil, err
	}
	out, err := toResp(e)
	if err != nil {
		return nil, err
	}
	s.cacheMu.Lock()
	if epoch == s.cacheEpoch && !database.InTx(ctx) {
		s.detailCache.Set(id, *out)
	}
	s.cacheMu.Unlock()
	return out, nil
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
	err = s.model.Transaction(ctx, func(tx *gorm.DB) error {
		existing, err := s.model.GetByIDForUpdateTx(ctx, tx, req.ID)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrProjectNotFound
		}
		if err != nil {
			return err
		}
		settings, err := generalSettings(existing.Settings, req.Settings)
		if err != nil {
			return err
		}
		return s.model.UpdateTx(ctx, tx, req.ID, name, settings, time.Now().UTC())
	})
	if err != nil {
		return nil, err
	}
	s.invalidateProjectCache(req.ID)
	e, err := s.model.GetByID(ctx, req.ID)
	if err != nil {
		return nil, err
	}
	return toResp(e)
}

// 通用设置允许回传未变化的脚本。省略时沿用锁内原值，新增、改写及大小写别名一律拒绝。
func generalSettings(oldRaw, newRaw json.RawMessage) (json.RawMessage, error) {
	oldObj, newObj := map[string]json.RawMessage{}, map[string]json.RawMessage{}
	if len(oldRaw) > 0 && (json.Unmarshal(oldRaw, &oldObj) != nil || oldObj == nil) {
		return nil, ErrInvalidSettings
	}
	if len(newRaw) > 0 && (json.Unmarshal(newRaw, &newObj) != nil || newObj == nil) {
		return nil, ErrInvalidSettings
	}
	for key, val := range newObj {
		// 模块只能从各自授权入口保存。包括旧表单回传的开关也以锁内数据为准。
		if strings.EqualFold(key, "modules") {
			delete(newObj, key)
			continue
		}
		if !strings.EqualFold(key, "headScripts") && !strings.EqualFold(key, "bodyScripts") {
			continue
		}
		var prev, next *string
		if (key != "headScripts" && key != "bodyScripts") || json.Unmarshal(oldObj[key], &prev) != nil || json.Unmarshal(val, &next) != nil || prev == nil || next == nil || *prev != *next {
			return nil, ErrInvalidSettings
		}
	}
	for _, key := range []string{"modules", "headScripts", "bodyScripts", "langURLMode"} {
		if _, supplied := newObj[key]; !supplied && oldObj[key] != nil {
			newObj[key] = oldObj[key]
		}
	}
	return json.Marshal(newObj)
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
	_, scope, inTx := database.ActiveTx(ctx)
	if scope != "" && scope != pid {
		return nil, rls.ErrProjectScopeMismatch
	}
	s.ensureCaches()
	s.cacheMu.Lock()
	epoch := s.cacheEpoch
	if !inTx {
		if byNS, ok := s.moduleSettingsCache.Get(pid); ok {
			if cached, hit := byNS[ns]; hit {
				s.cacheMu.Unlock()
				return cached, nil
			}
		}
	}
	s.cacheMu.Unlock()
	raw, err := s.model.GetModuleSettings(ctx, pid, ns)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrProjectNotFound
	}
	if err != nil {
		return nil, err
	}
	// 事务内必须读到未提交的自身写入，缓存只接收未跨过失效点的已提交值。
	s.cacheMu.Lock()
	if inTx || epoch != s.cacheEpoch {
		s.cacheMu.Unlock()
		return raw, nil
	}
	byNS, _ := s.moduleSettingsCache.Get(pid)
	if byNS == nil {
		byNS = make(map[string]json.RawMessage, 4)
	}
	if len(raw) > 0 {
		byNS[ns] = append(json.RawMessage(nil), raw...)
	} else {
		byNS[ns] = nil
	}
	s.moduleSettingsCache.Set(pid, byNS)
	s.cacheMu.Unlock()
	return raw, nil
}

// SaveModuleSettings 原子保存指定工程下某模块的 JSON 配置对象。
func (s *Service) SaveModuleSettings(ctx context.Context, projectID, namespace string, data json.RawMessage) error {
	pid := strings.TrimSpace(projectID)
	ns := strings.TrimSpace(namespace)
	if pid == "" || !isValidModuleNamespace(ns) {
		return ErrInvalidParam
	}
	if _, scope, _ := database.ActiveTx(ctx); scope != "" && scope != pid {
		return rls.ErrProjectScopeMismatch
	}
	normalized, err := normalizeSettings(data)
	if err != nil {
		return err
	}
	err = s.model.SaveModuleSettings(ctx, pid, ns, normalized, time.Now().UTC())
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrProjectNotFound
	}
	if err == nil {
		invalidate := func() { s.invalidateProjectCache(pid) }
		if !task.AfterCommit(ctx, invalidate) {
			invalidate()
		}
	}
	return err
}

func (s *Service) Exists(ctx context.Context, id string) (exists bool, err error) {
	trimmed := strings.TrimSpace(id)
	if trimmed == "" {
		return false, nil
	}
	if _, err = s.Detail(ctx, &projectdto.DetailReq{ID: trimmed}); errors.Is(err, ErrProjectNotFound) {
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
		return "", ErrProjectRequired
	}
	if id := strings.TrimSpace(explicit); id != "" {
		ok, err := s.Exists(ctx, id)
		if err != nil {
			return "", err
		}
		if !ok {
			return "", ErrProjectNotFound
		}
		return id, nil
	}
	list, err := s.List(ctx)
	if err != nil {
		return "", err
	}
	if len(list) != 1 {
		return "", ErrProjectRequired
	}
	return list[0].ID, nil
}

func normalizeSettings(raw json.RawMessage) (json.RawMessage, error) {
	if len(raw) == 0 {
		return json.RawMessage(`{}`), nil
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil || obj == nil {
		return nil, ErrInvalidSettings
	}
	normalized, err := json.Marshal(obj)
	if err != nil {
		return nil, ErrInvalidSettings
	}
	return normalized, nil
}

// 工程通用读口只公开模块布尔开关。配置正文由对应业务入口检查权限后单独读取。
func projectSettingsView(raw json.RawMessage) (json.RawMessage, error) {
	if len(raw) == 0 {
		return raw, nil
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(raw, &root); err != nil || root == nil {
		return nil, ErrInvalidSettings
	}
	visible := make(map[string]map[string]bool)
	for key, value := range root {
		if !strings.EqualFold(key, "modules") {
			continue
		}
		delete(root, key)
		if key != "modules" {
			continue
		}
		var modules map[string]json.RawMessage
		if err := json.Unmarshal(value, &modules); err != nil {
			return nil, ErrInvalidSettings
		}
		for ns, data := range modules {
			var fields map[string]json.RawMessage
			if err := json.Unmarshal(data, &fields); err != nil {
				return nil, ErrInvalidSettings
			}
			if flag := string(fields["enabled"]); flag == "true" || flag == "false" {
				visible[ns] = map[string]bool{"enabled": flag == "true"}
			}
		}
	}
	if len(visible) > 0 {
		flags, err := json.Marshal(visible)
		if err != nil {
			return nil, err
		}
		root["modules"] = flags
	}
	return json.Marshal(root)
}

func toResp(e *projectmodel.ProjectEntity) (*projectdto.ProjectResp, error) {
	settings, err := projectSettingsView(e.Settings)
	if err != nil {
		return nil, err
	}
	return &projectdto.ProjectResp{
		ID: e.ID, Name: e.Name, Settings: settings, CreatedAt: utils.NewJSONTime(e.CreatedAt), UpdatedAt: utils.NewJSONTime(e.UpdatedAt),
	}, nil
}

func (s *Service) List(ctx context.Context) (res []projectdto.ProjectResp, err error) {
	entities, err := s.model.ListAll(ctx)
	if err != nil {
		return nil, err
	}
	res = make([]projectdto.ProjectResp, 0, len(entities))
	for i := range entities {
		item, err := toResp(&entities[i])
		if err != nil {
			return nil, err
		}
		res = append(res, *item)
	}
	return res, nil
}

// ListProjectOptions 向可选的工程目录消费者提供轻量列表。
func (s *Service) ListProjectOptions(ctx context.Context) ([]struct{ ID, Name string }, error) {
	return s.model.ListProjectOptions(ctx)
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
	raw, gerr := s.model.ShippingSettings(ctx, id)
	if gerr != nil {
		return projectdto.ShippingPolicy{}, gerr
	}
	var fields struct {
		ShippingBaseFee       int64 `json:"shippingBaseFee"`
		ShippingFreeThreshold int64 `json:"shippingFreeThreshold"`
	}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &fields); err != nil {
			return projectdto.ShippingPolicy{}, err
		}
	}
	policy, nerr := projectdto.NormalizeShippingPolicy(fields.ShippingBaseFee, fields.ShippingFreeThreshold)
	if nerr != nil {
		return projectdto.ShippingPolicy{}, nerr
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
		return nil, errors.New("结构模板候选端口未装配")
	}
	return s.structureTemplateOpts.ListStructureTemplateOptions(ctx, projectID)
}

var (
	ErrLocaleInvalid        = projectenums.Err(projectenums.ErrLocaleInvalid)
	ErrLangURLModeInvalid   = projectenums.Err(projectenums.ErrLangURLModeInvalid)
	ErrLocaleRetireNeeded   = errors.New("禁用语言需要确认")
	ErrLocaleRetireFailed   = errors.New("语言路由下线失败")
	ErrLocaleNoTranslations = projectenums.Err(projectenums.ErrLocaleNoTranslations)
	ErrLocaleStateChanged   = errors.New("站点语言配置已并发变更，请刷新后重试")
)

// LocaleRetireNeededError 携带禁用语言将影响的激活路径统计。
type LocaleRetireNeededError struct {
	Langs []string
	Total int
}

func (e *LocaleRetireNeededError) Error() string {
	return fmt.Sprintf("%s：禁用 %s 会让 %d 条已激活路径失去归属，确认后重试",
		ErrLocaleRetireNeeded, strings.Join(e.Langs, "、"), e.Total)
}

func (e *LocaleRetireNeededError) Unwrap() error { return ErrLocaleRetireNeeded }

// LocaleRetireFailedError 标明语言设置已提交，但发布撤回端口执行失败。
type LocaleRetireFailedError struct {
	Langs []string
	Err   error
}

func (e *LocaleRetireFailedError) Error() string {
	return fmt.Sprintf("%s：%s (%v)", ErrLocaleRetireFailed, strings.Join(e.Langs, "、"), e.Err)
}

func (e *LocaleRetireFailedError) Is(target error) bool {
	return target == ErrLocaleRetireFailed
}

func (e *LocaleRetireFailedError) Unwrap() error { return e.Err }

func (s *Service) ListLocales(ctx context.Context, projectID string) (res []projectdto.LocaleResp, err error) {
	if strings.TrimSpace(projectID) == "" {
		return nil, ErrLocaleInvalid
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

func (s *Service) LocaleRetireImpacts(ctx context.Context, projectID string, langs []string) (map[string]int, error) {
	if strings.TrimSpace(projectID) == "" || len(langs) == 0 || s.retire == nil {
		return map[string]int{}, nil
	}
	return s.retire.LocaleRetireImpacts(ctx, projectID, langs)
}

func (s *Service) SaveLocales(ctx context.Context, req *projectdto.LocalesSaveReq) (res []projectdto.LocaleResp, err error) {
	if req == nil || strings.TrimSpace(req.ProjectID) == "" || len(req.Locales) == 0 {
		return nil, ErrLocaleInvalid
	}
	projectID := strings.TrimSpace(req.ProjectID)

	var (
		hasMode  bool
		nextMode i18n.SiteLangURLMode
	)
	if modeRaw := strings.TrimSpace(req.LangURLMode); modeRaw != "" {
		mode, merr := i18n.ParseSiteLangURLMode(modeRaw)
		if merr != nil {
			return nil, fmt.Errorf("%w: %s", ErrLangURLModeInvalid, modeRaw)
		}
		hasMode = true
		nextMode = mode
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
			return nil, ErrLocaleInvalid
		}
		seen[lang] = true
		enabled := true
		if item.Enabled != nil {
			enabled = *item.Enabled
		}
		if item.IsDefault {
			if defaultIdx >= 0 {
				return nil, ErrLocaleInvalid
			}
			if !enabled {
				return nil, ErrLocaleInvalid
			}
			defaultIdx = idx
		}
		rows = append(rows, projectmodel.LocaleEntity{
			ProjectID: projectID, Lang: lang, SortOrder: idx, IsDefault: false,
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
			return nil, ErrLocaleInvalid
		}
	}
	rows[defaultIdx].IsDefault = true

	beforeRows, err := s.model.ListLocales(ctx, projectID)
	if err != nil {
		return nil, err
	}
	wasEnabled := make(map[string]bool, len(beforeRows))
	for _, item := range beforeRows {
		if item.Enabled {
			wasEnabled[item.Lang] = true
		}
	}
	newLangs := make([]string, 0, len(rows))
	validatedNew := make(map[string]bool, len(rows))
	after := map[string]bool{}
	for i := range rows {
		if rows[i].Enabled {
			after[rows[i].Lang] = true
			if !wasEnabled[rows[i].Lang] {
				newLangs = append(newLangs, rows[i].Lang)
				validatedNew[rows[i].Lang] = true
			}
		}
	}
	if len(newLangs) > 0 {
		counts, cerr := i18n.CountByLangs(ctx, newLangs)
		switch {
		case errors.Is(cerr, i18n.ErrI18nUnavailable):
			logger.Scene("project").With("project", projectID).With("langs", newLangs).
				Warn("词条存储未接入，跳过语言准入校验（生产装配下不会出现）")
		case cerr != nil:
			logger.Scene("project").With("project", projectID).With("langs", newLangs).
				Error(cerr, "校验语言词条数失败，本次保存被拒绝")
			return nil, cerr
		default:
			for _, lang := range newLangs {
				if counts[lang] == 0 {
					logger.Scene("project").With("project", projectID).With("lang", lang).
						Warn("新增/新启用的语言没有任何启用中的词条，拒绝保存")
					return nil, fmt.Errorf("%w: %s", ErrLocaleNoTranslations, lang)
				}
			}
		}
	}

	retireCandidates := collectRetireCandidates(beforeRows, rows, after)
	var retireTargets []string
	if len(retireCandidates) > 0 {
		if s.retire != nil {
			total, impacted, ierr := s.localeRetireImpact(ctx, projectID, retireCandidates)
			if ierr != nil {
				logger.Scene("project").With("project", projectID).With("langs", retireCandidates).
					Error(ierr, "评估语言下线影响失败，本次保存被拒绝")
				return nil, ierr
			}
			if total > 0 && !req.ConfirmRetire {
				return nil, &LocaleRetireNeededError{Langs: impacted, Total: total}
			}
			retireTargets = impacted
		} else {
			for _, item := range beforeRows {
				if item.Enabled && !after[item.Lang] {
					retireTargets = append(retireTargets, item.Lang)
				}
			}
		}
	}

	confirmedRemoved := make(map[string]bool, len(retireCandidates))
	for _, lang := range retireCandidates {
		confirmedRemoved[lang] = true
	}

	// 将 projects.settings.langURLMode、project_locales 与待执行的语言下线回执放在同一工程作用域事务内原子提交。
	// 任一校验、锁冲突或持久化步骤失败都会整笔回滚，且不会触发发布下线或待重建失效。
	var retireReceiptID string
	intentPort, hasIntentPort := s.retire.(projectcontract.LocaleRetireIntentPort)
	if err = s.model.TransactionScoped(ctx, projectID, func(tx *gorm.DB) error {
		project, gerr := s.model.GetByIDForUpdateTx(ctx, tx, projectID)
		if errors.Is(gerr, gorm.ErrRecordNotFound) {
			return ErrProjectNotFound
		}
		if gerr != nil {
			return gerr
		}
		lockedBefore, lerr := s.model.ListLocalesTx(ctx, tx, projectID)
		if lerr != nil {
			return lerr
		}
		lockedEnabled := make(map[string]bool, len(lockedBefore))
		for _, item := range lockedBefore {
			if item.Enabled {
				lockedEnabled[item.Lang] = true
				if !after[item.Lang] && !confirmedRemoved[item.Lang] {
					return ErrLocaleStateChanged
				}
			}
		}
		for i := range rows {
			if rows[i].Enabled && !lockedEnabled[rows[i].Lang] && !validatedNew[rows[i].Lang] {
				return ErrLocaleStateChanged
			}
		}
		if hasMode {
			current := strings.TrimSpace(projectdto.ParseSiteSettings(project.Settings).LangURLMode)
			if current == "" {
				current = string(i18n.DefaultSiteLangURLMode())
			}
			if nextMode != i18n.SiteLangURLMode(current) {
				merged, merr := mergeLangURLMode(project.Settings, nextMode)
				if merr != nil {
					return merr
				}
				if uerr := s.model.UpdateSettingsTx(ctx, tx, projectID, merged, now); uerr != nil {
					return uerr
				}
			}
		}
		if rerr := s.model.ReplaceLocalesTx(ctx, tx, projectID, rows); rerr != nil {
			return rerr
		}
		if len(retireTargets) > 0 && hasIntentPort {
			id, ierr := intentPort.RegisterLocaleRetireTx(ctx, tx, projectID, retireTargets)
			if ierr != nil {
				return ierr
			}
			retireReceiptID = id
		}
		return nil
	}); err != nil {
		return nil, err
	}
	s.invalidateProjectCache(projectID)

	if len(retireTargets) > 0 {
		if s.retire == nil {
			logger.Scene("project").With("project", projectID).
				Warn("语言下线端口未接入，被禁用语言的路由不会被清理")
		} else if hasIntentPort && strings.TrimSpace(retireReceiptID) != "" {
			if _, rerr := intentPort.ExecuteLocaleRetireIntent(ctx, projectID, retireReceiptID, retireTargets); rerr != nil {
				logger.Scene("project").With("project", projectID).With("langs", retireTargets).
					With("receiptId", retireReceiptID).Error(rerr, "语言设置已提交，但路由下线失败（待办回执保持 pending 供收敛重试）")
				return nil, &LocaleRetireFailedError{Langs: retireTargets, Err: rerr}
			}
		} else {
			if _, rerr := s.retire.RetireLocales(ctx, projectID, retireTargets); rerr != nil {
				logger.Scene("project").With("project", projectID).With("langs", retireTargets).
					Error(rerr, "语言设置已提交，但路由下线失败")
				return nil, &LocaleRetireFailedError{Langs: retireTargets, Err: rerr}
			}
		}
	}
	return s.ListLocales(ctx, projectID)
}

// collectRetireCandidates 收集需要评估下线影响的语言：本次从启用变为禁用/移除的语言，
// 以及清单里显式处于禁用态的语言（用于上次提交后撤回失败时的安全重试收敛）。
func collectRetireCandidates(before []projectmodel.LocaleEntity, rows []projectmodel.LocaleEntity, afterEnabled map[string]bool) []string {
	seen := map[string]bool{}
	out := make([]string, 0)
	for _, item := range before {
		if item.Enabled && !afterEnabled[item.Lang] && !seen[item.Lang] {
			seen[item.Lang] = true
			out = append(out, item.Lang)
		}
	}
	for i := range rows {
		if !rows[i].Enabled && !seen[rows[i].Lang] {
			seen[rows[i].Lang] = true
			out = append(out, rows[i].Lang)
		}
	}
	return out
}

func mergeLangURLMode(raw json.RawMessage, mode i18n.SiteLangURLMode) (json.RawMessage, error) {
	obj := map[string]json.RawMessage{}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &obj); err != nil {
			return nil, err
		}
	}
	encoded, err := json.Marshal(string(mode))
	if err != nil {
		return nil, err
	}
	obj["langURLMode"] = encoded
	return json.Marshal(obj)
}

func (s *Service) localeRetireImpact(ctx context.Context, projectID string, langs []string) (total int, impacted []string, err error) {
	byLang, err := s.retire.LocaleRetireImpacts(ctx, projectID, langs)
	if err != nil {
		return 0, nil, err
	}
	for _, lang := range langs {
		if n := byLang[lang]; n > 0 {
			total += n
			impacted = append(impacted, lang)
		}
	}
	return total, impacted, nil
}

func normalizeLangCode(raw string) (string, error) {
	lang := strings.TrimSpace(raw)
	if lang == "" || len(lang) > 35 {
		return "", ErrLocaleInvalid
	}
	for _, r := range lang {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-':
		default:
			return "", ErrLocaleInvalid
		}
	}
	return lang, nil
}
