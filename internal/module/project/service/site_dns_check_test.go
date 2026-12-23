package projectservice_test

import (
	"context"
	"errors"
	"testing"

	"go_wp/pkg/rls"
	"go_wp/public/schema"
	"go_wp/public/test/support"
	"gorm.io/gorm"

	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
)

func TestCheckDomainDNSReportsMatchMismatchAndTXT(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	if db == nil {
		t.Skip("本地 PostgreSQL 不可用，跳过")
	}
	if err := schema.Apply(db); err != nil {
		t.Fatalf("schema.Apply failed: %v", err)
	}
	ctx := context.Background()
	svc := projectservice.NewSiteService(db, projectservice.NewHostRegistry())
	const projID = "00000000-0000-0000-0000-000000000001"
	if err := db.Exec(`INSERT INTO projects (id, name, settings, create_time, update_time) VALUES (?, 'Test Project', '{}'::jsonb, now(), now()) ON CONFLICT DO NOTHING`, projID).Error; err != nil {
		t.Fatalf("insert test project failed: %v", err)
	}
	if err := rls.InProjectScope(ctx, db, projID, func(tx *gorm.DB) error {
		_, err := svc.CreateInitialDraftSiteTx(ctx, tx, projID, "Test Project")
		return err
	}); err != nil {
		t.Fatalf("CreateInitialDraftSiteTx failed: %v", err)
	}
	site, err := svc.GetDefaultSite(ctx, projID)
	if err != nil {
		t.Fatalf("GetDefaultSite failed: %v", err)
	}
	const domain = "dns-check-test.example.com"
	if err := svc.BindDomain(ctx, &projectdto.SiteDomainBindReq{
		ProjectID: projID, SiteID: site.ID, Domain: domain, IsPrimary: false,
	}); err != nil {
		t.Fatalf("BindDomain failed: %v", err)
	}
	domains, err := svc.ListSiteDomains(ctx, projID, site.ID)
	if err != nil {
		t.Fatal(err)
	}
	var token string
	for _, d := range domains {
		if d.Domain == domain {
			token = d.VerifyToken
			break
		}
	}
	if token == "" {
		t.Fatal("expected VerifyToken to be populated on SiteDomainResp")
	}

	// 1. IP 匹配 + TXT 匹配
	res, err := svc.CheckDomainDNS(ctx, projID, site.ID, domain, "203.0.113.10", &projectservice.DomainDNSResolver{
		LookupIP:    func(context.Context, string) ([]string, error) { return []string{"203.0.113.10"}, nil },
		LookupCNAME: func(context.Context, string) (string, error) { return "cname.example.com.", nil },
		LookupTXT:   func(context.Context, string) ([]string, error) { return []string{token}, nil },
		ServerIPs:   func(context.Context) []string { return []string{"203.0.113.10"} },
	})
	if err != nil {
		t.Fatalf("CheckDomainDNS failed: %v", err)
	}
	if !res.MatchedServer || !res.TXTMatched || res.CNAME != "cname.example.com" {
		t.Fatalf("unexpected check result: %+v", res)
	}

	// 2. 解析失败 + TXT 不匹配
	res2, err := svc.CheckDomainDNS(ctx, projID, site.ID, domain, "203.0.113.10", &projectservice.DomainDNSResolver{
		LookupIP:    func(context.Context, string) ([]string, error) { return nil, errors.New("nxdomain") },
		LookupCNAME: func(context.Context, string) (string, error) { return "", errors.New("none") },
		LookupTXT:   func(context.Context, string) ([]string, error) { return []string{"wrong"}, nil },
		ServerIPs:   func(context.Context) []string { return []string{"203.0.113.10"} },
	})
	if err != nil {
		t.Fatalf("CheckDomainDNS should not hard-fail on DNS lookup error: %v", err)
	}
	if res2.MatchedServer || res2.TXTMatched || res2.LookupErr == "" {
		t.Fatalf("unexpected failure check result: %+v", res2)
	}
}
