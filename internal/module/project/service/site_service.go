package projectservice

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	projectcontract "go_wp/internal/module/project/contract"
	projectdto "go_wp/internal/module/project/dto"
	projectenums "go_wp/internal/module/project/enums"
	projectmodel "go_wp/internal/module/project/model"
	"go_wp/pkg/database"
	"go_wp/pkg/enums"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
	"go_wp/pkg/rls"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// SiteService 管理工程下的多前台站点、域名绑定与外观副本。
type SiteService struct {
	db                  *gorm.DB
	sites               *projectmodel.SiteModel
	themes              *projectmodel.Model
	registry            *HostRegistry
	onReload            func(ctx context.Context) error
	onAppearanceChanged func(ctx context.Context, projectID, siteID string) error
}

func NewSiteService(db *gorm.DB, registry *HostRegistry) *SiteService {
	if registry == nil {
		registry = NewHostRegistry()
	}
	return &SiteService{
		db:       db,
		sites:    projectmodel.NewSiteModel(db),
		themes:   projectmodel.NewProjectModel(db),
		registry: registry,
	}
}

func (s *SiteService) SetReloadHook(fn func(ctx context.Context) error) {
	s.onReload = fn
}

func (s *SiteService) SetOnAppearanceChanged(fn func(ctx context.Context, projectID, siteID string) error) {
	s.onAppearanceChanged = fn
}

func (s *SiteService) HostRegistry() *HostRegistry {
	return s.registry
}

var _ projectcontract.SiteReader = (*SiteService)(nil)

// stripThemeSourceIDs 复制外观 JSON 并移除 themeId 等皮肤来源标识，保证站点与主题库完全解耦。
func stripThemeSourceIDs(raw json.RawMessage) (json.RawMessage, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return json.RawMessage("{}"), nil
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, facing.WithStatus(projectenums.Err(projectenums.ErrInvalidSettings), 400)
	}
	if m == nil {
		return json.RawMessage("{}"), nil
	}
	// 移除来源标识与非皮肤的导航/业务入口字段（AGENTS / multi-storefront §2.1）。
	delete(m, "themeId")
	delete(m, "theme_id")
	delete(m, "mobileToolbar")
	out, err := json.Marshal(m)
	if err != nil {
		return nil, err
	}
	return json.RawMessage(out), nil
}

func generateVerifyToken() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return "gowp-verify=" + hex.EncodeToString(b[:])
}

// CreateInitialDraftSiteTx 仅用于创建工程时同事务建立初始默认草稿站，允许域名/语言/外观留空。
func (s *SiteService) CreateInitialDraftSiteTx(ctx context.Context, tx *gorm.DB, projectID, projectName string) (*projectmodel.SiteEntity, error) {
	now := time.Now().UTC()
	name := strings.TrimSpace(projectName)
	if name == "" {
		name = "默认站点"
	}
	e := &projectmodel.SiteEntity{
		ID:            uuid.NewString(),
		ProjectID:     projectID,
		Code:          "default",
		Name:          name,
		Status:        projectdto.SiteStatusDraft,
		IsDefault:     true,
		Appearance:    json.RawMessage("{}"),
		Settings:      json.RawMessage("{}"),
		DefaultLang:   "",
		EnabledLangs:  database.TextArray{},
		ConfigVersion: 1,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	if err := s.sites.CreateSiteTx(ctx, tx, e); err != nil {
		return nil, err
	}
	return e, nil
}

// CreateSite 新增站点：必须填写合法且未被全局占用的主域名，不要求 DNS 已解析。
func (s *SiteService) CreateSite(ctx context.Context, req *projectdto.SiteCreateReq) (*projectdto.SiteResp, error) {
	if req == nil {
		return nil, facing.WithStatus(projectenums.Err(projectenums.ErrInvalidParam), 400)
	}
	projectID := strings.TrimSpace(req.ProjectID)
	code := strings.TrimSpace(req.Code)
	name := strings.TrimSpace(req.Name)
	if projectID == "" || code == "" || name == "" || utf8.RuneCountInString(code) > 64 || utf8.RuneCountInString(name) > 120 {
		return nil, facing.WithStatus(projectenums.Err(projectenums.ErrInvalidParam), 400)
	}
	domain, err := projectdto.NormalizeDomain(req.PrimaryDomain)
	if err != nil {
		return nil, facing.WithStatus(projectenums.Err(projectenums.ErrDomainName), 400)
	}

	var appearance json.RawMessage
	if tid := strings.TrimSpace(req.ThemeID); tid != "" {
		theme, terr := s.themes.GetTheme(ctx, projectID, tid)
		if terr != nil {
			return nil, facing.WithStatus(projectenums.Err(projectenums.ErrThemeNotFound), 404)
		}
		appearance, err = stripThemeSourceIDs(theme.Settings)
		if err != nil {
			return nil, err
		}
	} else {
		appearance, err = stripThemeSourceIDs(req.Appearance)
		if err != nil {
			return nil, err
		}
	}

	settings := req.Settings
	if len(settings) == 0 {
		settings = json.RawMessage("{}")
	}

	enabledLangs := make(database.TextArray, 0, len(req.EnabledLangs))
	for _, l := range req.EnabledLangs {
		if l = strings.TrimSpace(l); l != "" {
			enabledLangs = append(enabledLangs, l)
		}
	}
	defaultLang := strings.TrimSpace(req.DefaultLang)
	if defaultLang != "" {
		found := false
		for _, l := range enabledLangs {
			if l == defaultLang {
				found = true
				break
			}
		}
		if !found {
			return nil, facing.WithStatus(projectenums.Err(projectenums.ErrSiteLang), 400)
		}
	}

	now := time.Now().UTC()
	site := &projectmodel.SiteEntity{
		ID:            uuid.NewString(),
		ProjectID:     projectID,
		Code:          code,
		Name:          name,
		Status:        projectdto.SiteStatusDraft,
		IsDefault:     false,
		Appearance:    appearance,
		Settings:      settings,
		DefaultLang:   defaultLang,
		EnabledLangs:  enabledLangs,
		ConfigVersion: 1,
		CreatedAt:     now,
		UpdatedAt:     now,
	}

	err = rls.InProjectScope(ctx, s.db, projectID, func(tx *gorm.DB) error {
		if err := s.sites.CreateSiteTx(ctx, tx, site); err != nil {
			if database.IsUniqueViolation(err) {
				return facing.WithStatus(projectenums.Err(projectenums.ErrSiteCodeUsed), 409)
			}
			return err
		}
		claim := &projectmodel.DomainClaimEntity{
			Domain:          domain,
			Purpose:         projectdto.DomainPurposeStorefront,
			ProjectID:       &projectID,
			ClaimRevision:   1,
			VerifyStatus:    projectdto.DomainVerifyPending,
			VerifyToken:     generateVerifyToken(),
			CertStatus:      projectdto.CertStatusUnmanaged,
			ApplyState:      projectdto.DomainApplyPending,
			AppliedRevision: 0,
			CreatedAt:       now,
			UpdatedAt:       now,
		}
		if err := s.sites.CreateDomainClaimTx(ctx, tx, claim); err != nil {
			if database.IsUniqueViolation(err) {
				return facing.WithStatus(projectenums.Err(projectenums.ErrDomainTaken), 409)
			}
			return err
		}
		sd := &projectmodel.SiteDomainEntity{
			Domain:        domain,
			ProjectID:     projectID,
			SiteID:        site.ID,
			Purpose:       projectdto.DomainPurposeStorefront,
			IsPrimary:     true,
			ClaimRevision: 1,
			CreatedAt:     now,
			UpdatedAt:     now,
		}
		if err := s.sites.CreateSiteDomainTx(ctx, tx, sd); err != nil {
			if database.IsUniqueViolation(err) {
				return facing.WithStatus(projectenums.Err(projectenums.ErrDomainTaken), 409)
			}
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetSite(ctx, projectID, site.ID)
}

func (s *SiteService) GetSite(ctx context.Context, projectID, siteID string) (*projectdto.SiteResp, error) {
	var resp *projectdto.SiteResp
	err := rls.InProjectScope(ctx, s.db, projectID, func(tx *gorm.DB) error {
		txCtx := tx.Statement.Context
		e, err := s.sites.GetSiteByID(txCtx, projectID, siteID)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return facing.WithStatus(projectenums.Err(enums.ErrNotFound), 404)
			}
			return err
		}
		domains, err := s.listDomainsWithClaims(txCtx, projectID, siteID)
		if err != nil {
			return err
		}
		resp = toSiteResp(e, domains)
		return nil
	})
	return resp, err
}

func (s *SiteService) GetDefaultSite(ctx context.Context, projectID string) (*projectdto.SiteResp, error) {
	var resp *projectdto.SiteResp
	err := rls.InProjectScope(ctx, s.db, projectID, func(tx *gorm.DB) error {
		txCtx := tx.Statement.Context
		e, err := s.sites.GetDefaultSite(txCtx, projectID)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return facing.WithStatus(projectenums.Err(enums.ErrNotFound), 404)
			}
			return err
		}
		domains, err := s.listDomainsWithClaims(txCtx, projectID, e.ID)
		if err != nil {
			return err
		}
		resp = toSiteResp(e, domains)
		return nil
	})
	return resp, err
}

func (s *SiteService) ListSites(ctx context.Context, projectID string) ([]projectdto.SiteResp, error) {
	var out []projectdto.SiteResp
	err := rls.InProjectScope(ctx, s.db, projectID, func(tx *gorm.DB) error {
		txCtx := tx.Statement.Context
		list, err := s.sites.ListSitesByProject(txCtx, projectID)
		if err != nil {
			return err
		}
		allDomains, err := s.listDomainsWithClaims(txCtx, projectID, "")
		if err != nil {
			return err
		}
		bySite := make(map[string][]projectdto.SiteDomainResp, len(list))
		for _, d := range allDomains {
			bySite[d.SiteID] = append(bySite[d.SiteID], d)
		}
		out = make([]projectdto.SiteResp, 0, len(list))
		for i := range list {
			out = append(out, *toSiteResp(&list[i], bySite[list[i].ID]))
		}
		return nil
	})
	return out, err
}

func (s *SiteService) ListSiteDomains(ctx context.Context, projectID, siteID string) ([]projectdto.SiteDomainResp, error) {
	var out []projectdto.SiteDomainResp
	err := rls.InProjectScope(ctx, s.db, projectID, func(tx *gorm.DB) error {
		var err error
		out, err = s.listDomainsWithClaims(tx.Statement.Context, projectID, siteID)
		return err
	})
	return out, err
}

func (s *SiteService) listDomainsWithClaims(ctx context.Context, projectID, siteID string) ([]projectdto.SiteDomainResp, error) {
	rows, err := s.sites.ListSiteDomainsWithClaims(ctx, projectID, siteID)
	if err != nil {
		return nil, err
	}
	out := make([]projectdto.SiteDomainResp, 0, len(rows))
	for _, r := range rows {
		out = append(out, projectdto.SiteDomainResp{
			Domain:        r.Domain,
			ProjectID:     r.ProjectID,
			SiteID:        r.SiteID,
			IsPrimary:     r.IsPrimary,
			ClaimRevision: r.ClaimRevision,
			VerifyStatus:  r.VerifyStatus,
			VerifyToken:   r.VerifyToken,
			CertStatus:    r.CertStatus,
			CertExpiresAt: r.CertExpiresAt,
			ApplyState:    r.ApplyState,
			LastError:     r.LastError,
			CreatedAt:     r.CreatedAt,
			UpdatedAt:     r.UpdatedAt,
		})
	}
	return out, nil
}

// UpdateSite 更新站点名称、简介、默认语言与启用语言，并保留 sites.settings 中的其余字段（如 salesMode）。
func (s *SiteService) UpdateSite(ctx context.Context, req *projectdto.SiteUpdateReq) (*projectdto.SiteResp, error) {
	if req == nil || strings.TrimSpace(req.ProjectID) == "" || strings.TrimSpace(req.ID) == "" {
		return nil, facing.WithStatus(projectenums.Err(projectenums.ErrInvalidParam), 400)
	}
	name := strings.TrimSpace(req.Name)
	if name == "" || utf8.RuneCountInString(name) > 120 {
		return nil, facing.WithStatus(projectenums.Err(projectenums.ErrInvalidParam), http.StatusBadRequest)
	}
	defaultLang := strings.TrimSpace(req.DefaultLang)
	enabledLangs := make(database.TextArray, 0, len(req.EnabledLangs))
	seen := make(map[string]bool, len(req.EnabledLangs))
	for _, raw := range req.EnabledLangs {
		l := strings.TrimSpace(raw)
		if l == "" || seen[l] {
			continue
		}
		seen[l] = true
		enabledLangs = append(enabledLangs, l)
	}
	if defaultLang != "" && !seen[defaultLang] {
		enabledLangs = append([]string{defaultLang}, enabledLangs...)
	}

	var updated *projectmodel.SiteEntity
	var domains []projectdto.SiteDomainResp
	var isActive bool
	err := rls.InProjectScope(ctx, s.db, req.ProjectID, func(tx *gorm.DB) error {
		txCtx := tx.Statement.Context
		cur, err := s.sites.LockSiteTx(txCtx, tx, req.ProjectID, req.ID)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return facing.WithStatus(projectenums.Err(enums.ErrNotFound), 404)
			}
			return err
		}
		isActive = cur.Status == projectdto.SiteStatusActive
		if isActive && defaultLang == "" {
			return facing.WithStatus(projectenums.Err(projectenums.ErrSiteLang), http.StatusBadRequest)
		}
		merged := map[string]any{}
		if len(cur.Settings) > 0 && string(cur.Settings) != "null" {
			_ = json.Unmarshal(cur.Settings, &merged)
		}
		if len(req.Settings) > 0 && string(req.Settings) != "null" {
			patch := map[string]any{}
			if uerr := json.Unmarshal(req.Settings, &patch); uerr != nil {
				return facing.WithStatus(projectenums.Err(projectenums.ErrInvalidSettings), 400)
			}
			for k, v := range patch {
				merged[k] = v
			}
		}
		rawSettings, merr := json.Marshal(merged)
		if merr != nil {
			return merr
		}
		affected, uerr := s.sites.UpdateSiteTx(txCtx, tx, req.ProjectID, req.ID, req.ExpectedVersion, map[string]any{
			"name":           name,
			"settings":       json.RawMessage(rawSettings),
			"default_lang":   defaultLang,
			"enabled_langs":  enabledLangs,
			"config_version": gorm.Expr("config_version + 1"),
			"update_time":    time.Now().UTC(),
		})
		if uerr != nil {
			return uerr
		}
		if affected == 0 {
			return facing.WithStatus(projectenums.Err(projectenums.ErrSiteStale), 409)
		}
		updated, err = s.sites.GetSiteByID(txCtx, req.ProjectID, req.ID)
		if err != nil {
			return err
		}
		domains, err = s.listDomainsWithClaims(txCtx, req.ProjectID, req.ID)
		if err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if isActive && s.onReload != nil {
		if rerr := s.onReload(ctx); rerr != nil {
			logger.Scene("project").With("project", req.ProjectID).With("site", req.ID).Error(rerr, "站点更新后重载域名路由失败")
			return nil, rerr
		}
	}
	return toSiteResp(updated, domains), nil
}

// ApplyAppearance 显式替换站点外观（拷贝皮肤规范化值，不保存 themeId，推进 config_version）。
func (s *SiteService) ApplyAppearance(ctx context.Context, req *projectdto.SiteAppearanceApplyReq) (*projectdto.SiteResp, error) {
	if req == nil || strings.TrimSpace(req.ProjectID) == "" || strings.TrimSpace(req.SiteID) == "" {
		return nil, facing.WithStatus(projectenums.Err(projectenums.ErrInvalidParam), 400)
	}
	var appearance json.RawMessage
	var err error
	if tid := strings.TrimSpace(req.ThemeID); tid != "" {
		theme, terr := s.themes.GetTheme(ctx, req.ProjectID, tid)
		if terr != nil {
			return nil, facing.WithStatus(projectenums.Err(projectenums.ErrThemeNotFound), 404)
		}
		appearance, err = stripThemeSourceIDs(theme.Settings)
	} else {
		appearance, err = stripThemeSourceIDs(req.Appearance)
	}
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	err = rls.InProjectScope(ctx, s.db, req.ProjectID, func(tx *gorm.DB) error {
		affected, err := s.sites.UpdateSiteTx(ctx, tx, req.ProjectID, req.SiteID, req.ExpectedVersion, map[string]any{
			"appearance":     appearance,
			"config_version": gorm.Expr("config_version + 1"),
			"update_time":    now,
		})
		if err != nil {
			return err
		}
		if affected == 0 {
			return facing.WithStatus(projectenums.Err(projectenums.ErrSiteStale), 409)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if s.onAppearanceChanged != nil {
		if err := s.onAppearanceChanged(ctx, req.ProjectID, req.SiteID); err != nil {
			return nil, err
		}
	}
	return s.GetSite(ctx, req.ProjectID, req.SiteID)
}

// SetDefaultSite 串行切换工程默认站，保证事务内恰好一个默认站。
func (s *SiteService) SetDefaultSite(ctx context.Context, projectID, siteID string) error {
	now := time.Now().UTC()
	return rls.InProjectScope(ctx, s.db, projectID, func(tx *gorm.DB) error {
		txCtx := tx.Statement.Context
		if err := s.sites.LockProjectForSiteTx(txCtx, tx, projectID); err != nil {
			return err
		}
		if _, err := s.sites.GetSiteByID(txCtx, projectID, siteID); err != nil {
			return facing.WithStatus(projectenums.Err(enums.ErrNotFound), 404)
		}
		if err := s.sites.ClearDefaultSiteTx(txCtx, tx, projectID, now); err != nil {
			return err
		}
		affected, err := s.sites.SetDefaultSiteTx(txCtx, tx, projectID, siteID, now)
		if err != nil {
			return err
		}
		if affected == 0 {
			return facing.WithStatus(projectenums.Err(enums.ErrNotFound), 404)
		}
		return nil
	})
}

// ActivateSite 校验主域与语言后激活站点，并在提交后刷新 HostRegistry。
func (s *SiteService) ActivateSite(ctx context.Context, projectID, siteID string) error {
	now := time.Now().UTC()
	err := rls.InProjectScope(ctx, s.db, projectID, func(tx *gorm.DB) error {
		txCtx := tx.Statement.Context
		site, err := s.sites.LockSiteTx(txCtx, tx, projectID, siteID)
		if err != nil {
			return mapSiteLockError(err)
		}
		if site.DefaultLang == "" || len(site.EnabledLangs) == 0 {
			return facing.WithStatus(projectenums.Err(projectenums.ErrSiteLang), 400)
		}
		domains, err := s.sites.ListSiteDomains(txCtx, projectID, siteID)
		if err != nil {
			return err
		}
		primaryCount := 0
		for _, d := range domains {
			if d.IsPrimary {
				primaryCount++
			}
		}
		if primaryCount != 1 {
			return facing.WithStatus(projectenums.Err(projectenums.ErrSitePrimary), 400)
		}
		_, err = s.sites.UpdateSiteTx(txCtx, tx, projectID, siteID, 0, map[string]any{
			"status":         projectdto.SiteStatusActive,
			"config_version": gorm.Expr("config_version + 1"),
			"update_time":    now,
		})
		return err
	})
	if err != nil {
		return err
	}
	if s.onReload != nil {
		return s.onReload(ctx)
	}
	return nil
}

// DisableSite 停用非默认站点：先封禁全部域名，再更新状态并刷新快照；事务失败时撤销封禁。
func (s *SiteService) DisableSite(ctx context.Context, projectID, siteID string) error {
	var hosts []string
	now := time.Now().UTC()
	err := rls.InProjectScope(ctx, s.db, projectID, func(tx *gorm.DB) error {
		txCtx := tx.Statement.Context
		if err := s.sites.LockProjectForSiteTx(txCtx, tx, projectID); err != nil {
			return err
		}
		site, err := s.sites.GetSiteByID(txCtx, projectID, siteID)
		if err != nil {
			return facing.WithStatus(projectenums.Err(enums.ErrNotFound), 404)
		}
		if site.IsDefault {
			return facing.WithStatus(projectenums.Err(projectenums.ErrSiteDefault), 409)
		}
		domains, err := s.sites.ListSiteDomains(txCtx, projectID, siteID)
		if err != nil {
			return err
		}
		for _, d := range domains {
			hosts = append(hosts, d.Domain)
		}
		// 撤销优先于状态变更：先在实时屏障中封禁受影响域名。
		s.registry.Revoke(hosts...)
		_, err = s.sites.UpdateSiteTx(txCtx, tx, projectID, siteID, 0, map[string]any{
			"status":         projectdto.SiteStatusDisabled,
			"config_version": gorm.Expr("config_version + 1"),
			"update_time":    now,
		})
		return err
	})
	if err != nil {
		if len(hosts) > 0 {
			s.registry.Unrevoke(hosts...)
		}
		return err
	}
	s.registry.finishRevocation(true, hosts...)
	if s.onReload != nil {
		return s.onReload(ctx)
	}
	return nil
}

// DeleteDraftSite 仅允许物理删除非默认的草稿站，并释放其域名占用；事务失败时撤销封禁。
func (s *SiteService) DeleteDraftSite(ctx context.Context, projectID, siteID string) error {
	var hosts []string
	err := rls.InProjectScope(ctx, s.db, projectID, func(tx *gorm.DB) error {
		txCtx := tx.Statement.Context
		// 先行锁站点行，与并发 BindDomain 互斥，防止残留孤儿 domain_claims。
		if _, lerr := s.sites.LockSiteTx(txCtx, tx, projectID, siteID); lerr != nil {
			return mapSiteLockError(lerr)
		}
		domains, err := s.sites.ListSiteDomains(txCtx, projectID, siteID)
		if err != nil {
			return err
		}
		for _, d := range domains {
			hosts = append(hosts, d.Domain)
		}
		s.registry.Revoke(hosts...)
		affected, err := s.sites.DeleteDraftSiteTx(txCtx, tx, projectID, siteID)
		if err != nil {
			return err
		}
		if affected == 0 {
			return facing.WithStatus(projectenums.Err(projectenums.ErrSiteDraft), 409)
		}
		for _, d := range domains {
			if err := s.sites.DeleteDomainClaimTx(txCtx, tx, d.Domain, projectdto.DomainPurposeStorefront); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		if len(hosts) > 0 {
			s.registry.Unrevoke(hosts...)
		}
		return err
	}
	s.registry.finishRevocation(true, hosts...)
	if s.onReload != nil {
		return s.onReload(ctx)
	}
	return nil
}

func mapSiteLockError(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return facing.WithStatus(projectenums.Err(enums.ErrNotFound), http.StatusNotFound)
	}
	return err
}

// 在线切换主域时，只能提升本站已经验证且尚未撤销的别名。
func (s *SiteService) promoteDomainTx(ctx context.Context, tx *gorm.DB, projectID, siteID, domain string, now time.Time) error {
	d, err := s.sites.LockSiteDomainClaimTx(ctx, tx, projectID, siteID, domain)
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	if d == nil || !domainCanServe(d.VerifyStatus, d.ApplyState) {
		return facing.WithStatus(projectenums.Err(projectenums.ErrDomainConflict), http.StatusConflict)
	}
	if d.IsPrimary {
		return nil
	}
	if err := s.sites.ClearPrimaryDomainTx(ctx, tx, projectID, siteID, now); err != nil {
		return err
	}
	return s.sites.SetPrimaryDomainTx(ctx, tx, projectID, siteID, domain, now)
}

// BindDomain 绑定新域名，启用站点的主域切换仅接受本站的已验证别名。
func (s *SiteService) BindDomain(ctx context.Context, req *projectdto.SiteDomainBindReq) error {
	if req == nil {
		return facing.WithStatus(projectenums.Err(projectenums.ErrInvalidParam), 400)
	}
	domain, err := projectdto.NormalizeDomain(req.Domain)
	if err != nil {
		return facing.WithStatus(projectenums.Err(projectenums.ErrDomainName), 400)
	}
	now := time.Now().UTC()
	err = rls.InProjectScope(ctx, s.db, req.ProjectID, func(tx *gorm.DB) error {
		txCtx := tx.Statement.Context
		site, err := s.sites.LockSiteTx(txCtx, tx, req.ProjectID, req.SiteID)
		if err != nil {
			return mapSiteLockError(err)
		}
		if req.IsPrimary && site.Status == projectdto.SiteStatusActive {
			return s.promoteDomainTx(txCtx, tx, req.ProjectID, req.SiteID, domain, now)
		}
		pid := req.ProjectID
		claim := &projectmodel.DomainClaimEntity{
			Domain:          domain,
			Purpose:         projectdto.DomainPurposeStorefront,
			ProjectID:       &pid,
			ClaimRevision:   1,
			VerifyStatus:    projectdto.DomainVerifyPending,
			VerifyToken:     generateVerifyToken(),
			CertStatus:      projectdto.CertStatusUnmanaged,
			ApplyState:      projectdto.DomainApplyPending,
			AppliedRevision: 0,
			CreatedAt:       now,
			UpdatedAt:       now,
		}
		if err := s.sites.CreateDomainClaimTx(ctx, tx, claim); err != nil {
			if database.IsUniqueViolation(err) {
				return facing.WithStatus(projectenums.Err(projectenums.ErrDomainTaken), 409)
			}
			return err
		}
		if req.IsPrimary {
			if err := s.sites.ClearPrimaryDomainTx(ctx, tx, req.ProjectID, req.SiteID, now); err != nil {
				return err
			}
		}
		sd := &projectmodel.SiteDomainEntity{
			Domain:        domain,
			ProjectID:     req.ProjectID,
			SiteID:        req.SiteID,
			Purpose:       projectdto.DomainPurposeStorefront,
			IsPrimary:     req.IsPrimary,
			ClaimRevision: 1,
			CreatedAt:     now,
			UpdatedAt:     now,
		}
		if err := s.sites.CreateSiteDomainTx(ctx, tx, sd); err != nil {
			if database.IsUniqueViolation(err) {
				return facing.WithStatus(projectenums.Err(projectenums.ErrDomainTaken), 409)
			}
			return err
		}
		return nil
	})
	if err != nil {
		return err
	}
	if s.onReload != nil {
		return s.onReload(ctx)
	}
	return nil
}

// VerifyDomainDNS 通过 DNS TXT 记录校验域名归属控制权（_gowp-challenge.<domain>）。
// lookupTXT 为 nil 时使用标准库 net.DefaultResolver.LookupTXT；验证结果绑定当前归属代次。
func (s *SiteService) VerifyDomainDNS(
	ctx context.Context,
	projectID, siteID, rawDomain string,
	lookupTXT func(ctx context.Context, name string) ([]string, error),
) error {
	domain, err := projectdto.NormalizeDomain(rawDomain)
	if err != nil {
		return facing.WithStatus(projectenums.Err(projectenums.ErrDomainName), 400)
	}
	var expectedToken string
	var claimRevision int64
	err = rls.InProjectScope(ctx, s.db, projectID, func(tx *gorm.DB) error {
		txCtx := tx.Statement.Context
		domains, derr := s.sites.ListSiteDomainsWithClaims(txCtx, projectID, siteID)
		if derr != nil {
			return derr
		}
		found := false
		for _, d := range domains {
			if d.Domain == domain {
				found = true
				claimRevision = d.ClaimRevision
				break
			}
		}
		if !found {
			return facing.WithStatus(projectenums.Err(enums.ErrNotFound), 404)
		}
		claim, cerr := s.sites.GetDomainClaim(txCtx, domain)
		if cerr != nil {
			return cerr
		}
		if claim.ClaimRevision != claimRevision {
			return facing.WithStatus(projectenums.Err(projectenums.ErrDomainStale), 409)
		}
		expectedToken = claim.VerifyToken
		return nil
	})
	if err != nil {
		return err
	}
	if lookupTXT == nil {
		lookupTXT = net.DefaultResolver.LookupTXT
	}
	challengeHost := "_gowp-challenge." + domain
	records, terr := lookupTXT(ctx, challengeHost)
	if terr != nil {
		now := time.Now().UTC()
		if uerr := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			return s.sites.UpdateDomainClaimApplyTx(ctx, tx, domain, claimRevision, projectdto.DomainApplyRetry, "DNS TXT 查询失败", now)
		}); uerr != nil {
			logger.Scene("project").With("project", projectID).With("site", siteID).With("domain", domain).Error(uerr, "回写域名 TXT 查询失败重试状态失败")
		}
		return facing.WithStatus(projectenums.Err(projectenums.ErrDomainTXT), 400)
	}
	matched := false
	for _, rec := range records {
		if strings.TrimSpace(rec) == expectedToken {
			matched = true
			break
		}
	}
	if !matched {
		now := time.Now().UTC()
		if uerr := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			return s.sites.UpdateDomainClaimApplyTx(ctx, tx, domain, claimRevision, projectdto.DomainApplyRetry, "TXT 记录值不匹配", now)
		}); uerr != nil {
			logger.Scene("project").With("project", projectID).With("site", siteID).With("domain", domain).Error(uerr, "回写域名 TXT 不匹配重试状态失败")
		}
		return facing.WithStatus(projectenums.Err(projectenums.ErrDomainTXT), 400)
	}
	now := time.Now().UTC()
	if err := rls.InProjectScope(ctx, s.db, projectID, func(tx *gorm.DB) error {
		affected, merr := s.sites.MarkDomainVerifiedTx(tx.Statement.Context, tx, projectID, domain, claimRevision, now)
		if merr != nil {
			return merr
		}
		if affected == 0 {
			return facing.WithStatus(projectenums.Err(projectenums.ErrDomainStale), 409)
		}
		return nil
	}); err != nil {
		return err
	}
	if s.onReload != nil {
		return s.onReload(ctx)
	}
	return nil
}

// UnbindDomain 解绑域名：先在事务内确认归属 (projectID, siteID) 并删除记录后再建立实时封禁屏障，
// 防止未授权方传入他人生产域名触发永久 404 DoS；事务失败时回滚屏障。
func (s *SiteService) UnbindDomain(ctx context.Context, projectID, siteID, rawDomain string) error {
	domain, err := projectdto.NormalizeDomain(rawDomain)
	if err != nil {
		return facing.WithStatus(projectenums.Err(projectenums.ErrDomainName), 400)
	}
	revoked := false
	err = rls.InProjectScope(ctx, s.db, projectID, func(tx *gorm.DB) error {
		txCtx := tx.Statement.Context
		site, err := s.sites.LockSiteTx(txCtx, tx, projectID, siteID)
		if err != nil {
			return mapSiteLockError(err)
		}
		if site.Status == projectdto.SiteStatusActive {
			domains, err := s.sites.ListSiteDomains(txCtx, projectID, siteID)
			if err != nil {
				return err
			}
			for _, d := range domains {
				if d.Domain == domain && d.IsPrimary {
					return facing.WithStatus(projectenums.Err(projectenums.ErrDomainConflict), http.StatusConflict)
				}
			}
		}
		affected, err := s.sites.DeleteSiteDomainTx(txCtx, tx, projectID, siteID, domain)
		if err != nil {
			return err
		}
		if affected == 0 {
			return facing.WithStatus(projectenums.Err(enums.ErrNotFound), 404)
		}
		s.registry.Revoke(domain)
		revoked = true
		return s.sites.DeleteDomainClaimTx(txCtx, tx, domain, projectdto.DomainPurposeStorefront)
	})
	if err != nil {
		if revoked {
			s.registry.Unrevoke(domain)
		}
		return err
	}
	s.registry.finishRevocation(true, domain)
	if s.onReload != nil {
		return s.onReload(ctx)
	}
	return nil
}

func toSiteResp(e *projectmodel.SiteEntity, domains []projectdto.SiteDomainResp) *projectdto.SiteResp {
	primary := ""
	for _, d := range domains {
		if d.IsPrimary {
			primary = d.Domain
			break
		}
	}
	langs := make([]string, len(e.EnabledLangs))
	copy(langs, e.EnabledLangs)
	siteDesc := ""
	if len(e.Settings) > 0 && string(e.Settings) != "null" {
		var sm struct {
			SiteDesc string `json:"siteDesc"`
		}
		if json.Unmarshal(e.Settings, &sm) == nil {
			siteDesc = sm.SiteDesc
		}
	}
	return &projectdto.SiteResp{
		CanActivate:    e.Status != projectdto.SiteStatusActive,
		CanDisable:     e.Status == projectdto.SiteStatusActive && !e.IsDefault,
		CanSetDefault:  !e.IsDefault,
		CanDeleteDraft: e.Status == projectdto.SiteStatusDraft && !e.IsDefault,

		ID:            e.ID,
		ProjectID:     e.ProjectID,
		Code:          e.Code,
		Name:          e.Name,
		SiteDesc:      siteDesc,
		Status:        e.Status,
		IsDefault:     e.IsDefault,
		Appearance:    e.Appearance,
		Settings:      e.Settings,
		DefaultLang:   e.DefaultLang,
		EnabledLangs:  langs,
		ConfigVersion: e.ConfigVersion,
		PrimaryDomain: primary,
		Domains:       domains,
		CreatedAt:     e.CreatedAt,
		UpdatedAt:     e.UpdatedAt,
	}
}
