package projectservice

import (
	"context"
	"fmt"
	"strings"
	"time"

	projectdto "go_wp/internal/module/project/dto"
	projectmodel "go_wp/internal/module/project/model"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/rls"

	"gorm.io/gorm"
)

func domainCanServe(verifyStatus, applyState string) bool {
	return verifyStatus == projectdto.DomainVerifyVerified && applyState != projectdto.DomainApplyRevoked
}

func salesModeFromSettings(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s struct {
		SalesMode string `json:"salesMode"`
	}
	if err := json.Unmarshal(raw, &s); err != nil {
		return ""
	}
	return strings.TrimSpace(s.SalesMode)
}

// LoadHostBindings 从数据库按工程逐个进入 RLS 作用域装载已启用站点及已验证域名，
// 生成不可变的 HostBinding 映射。严禁无作用域扫描 FORCE RLS 表。
func LoadHostBindings(ctx context.Context, db *gorm.DB, siteHTTPS bool) (map[string]projectdto.HostBinding, error) {
	if db == nil {
		return nil, fmt.Errorf("数据库未初始化，无法加载 Host Registry")
	}
	projects := projectmodel.NewProjectModel(db)
	siteModel := projectmodel.NewSiteModel(db)

	projectList, err := projects.ListAll(ctx)
	if err != nil {
		return nil, fmt.Errorf("枚举工程列表失败: %w", err)
	}

	scheme := "http"
	if siteHTTPS {
		scheme = "https"
	}

	out := make(map[string]projectdto.HostBinding)
	for _, p := range projectList {
		err := rls.InProjectScope(ctx, db, p.ID, func(tx *gorm.DB) error {
			txCtx := tx.Statement.Context
			sites, serr := siteModel.ListActiveSitesByProject(txCtx, p.ID)
			if serr != nil {
				return fmt.Errorf("加载工程 %s 启用站点失败: %w", p.ID, serr)
			}
			if len(sites) == 0 {
				return nil
			}
			siteByID := make(map[string]projectmodel.SiteEntity, len(sites))
			for _, st := range sites {
				siteByID[st.ID] = st
			}
			domains, derr := siteModel.ListSiteDomainsWithClaims(txCtx, p.ID, "")
			if derr != nil {
				return fmt.Errorf("加载工程 %s 站点域名失败: %w", p.ID, derr)
			}
			primaryBySite := make(map[string]string, len(sites))
			for _, d := range domains {
				if d.IsPrimary && domainCanServe(d.VerifyStatus, d.ApplyState) {
					primaryBySite[d.SiteID] = d.Domain
				}
			}
			for _, d := range domains {
				st, ok := siteByID[d.SiteID]
				if !ok {
					continue
				}
				if !domainCanServe(d.VerifyStatus, d.ApplyState) {
					continue
				}
				primary := primaryBySite[d.SiteID]
				if primary == "" {
					continue
				}
				out[d.Domain] = projectdto.HostBinding{
					ProjectID:        p.ID,
					SiteID:           st.ID,
					SiteName:         st.Name,
					PrimaryHost:      primary,
					BaseURL:          scheme + "://" + primary,
					SalesMode:        salesModeFromSettings(st.Settings),
					ConfigVersion:    st.ConfigVersion,
					PublicationSpace: st.ID,
				}
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// LoadCertEligibleDomains 返回允许内嵌 Caddy 申请/续订证书的域名集合（独立于站点启用状态）。
// 包含：已验证且未撤销的平台管理域名（purpose='admin'）与访客站点域名（purpose='storefront'）。
// 这样站点无需先上线即可签发证书，同时严格拒绝未知 Host 或未验证域名触发签发。
func LoadCertEligibleDomains(ctx context.Context, db *gorm.DB) ([]string, error) {
	if db == nil {
		return nil, fmt.Errorf("数据库未初始化，无法加载可签发域名集合")
	}
	siteModel := projectmodel.NewSiteModel(db)
	claims, err := siteModel.ListCertEligibleDomains(ctx)
	if err != nil {
		return nil, fmt.Errorf("加载可签发域名集合失败: %w", err)
	}
	out := make([]string, 0, len(claims))
	for _, c := range claims {
		if d, derr := projectdto.NormalizeDomain(c.Domain); derr == nil {
			out = append(out, d)
		}
	}
	return out, nil
}

// SyncDomainCertStatuses 将证书目录扫描结果回写到 domain_claims（跳过 external 托管域名，仅在状态变化时更新）。
func SyncDomainCertStatuses(ctx context.Context, db *gorm.DB, certExpiry map[string]time.Time, caddyManaged bool, now time.Time) (int, error) {
	if db == nil {
		return 0, nil
	}
	siteModel := projectmodel.NewSiteModel(db)
	claims, err := siteModel.ListActiveDomainCertClaims(ctx)
	if err != nil {
		return 0, err
	}

	updated := 0
	for _, cl := range claims {
		if cl.CertStatus == projectdto.CertStatusExternal {
			continue
		}
		var wantStatus, wantErr string
		var wantExp *time.Time
		if rawExp, ok := certExpiry[strings.ToLower(strings.TrimSpace(cl.Domain))]; ok && !rawExp.IsZero() {
			exp := rawExp.UTC()
			wantExp = &exp
			if now.Before(exp) {
				wantStatus = projectdto.CertStatusReady
			} else {
				wantStatus = projectdto.CertStatusError
				wantErr = "certificate expired"
			}
		} else if caddyManaged && cl.VerifyStatus == projectdto.DomainVerifyVerified {
			wantStatus = projectdto.CertStatusPending
		} else {
			wantStatus = projectdto.CertStatusUnmanaged
		}

		sameExp := (cl.CertExpiresAt == nil && wantExp == nil) ||
			(cl.CertExpiresAt != nil && wantExp != nil && cl.CertExpiresAt.UTC().Equal(*wantExp))
		if cl.CertStatus == wantStatus && sameExp && cl.LastError == wantErr {
			continue
		}
		changed, err := siteModel.UpdateDomainCertStatus(ctx, cl, wantStatus, wantExp, wantErr, now)
		if err != nil {
			return updated, err
		}
		if changed {
			updated++
		}
	}
	return updated, nil
}
