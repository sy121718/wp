package feature

import (
	"context"
	"errors"
	projecthttp "go_wp/internal/module/project/inbound/http"
	"go_wp/pkg/jsonx"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/pkg/facing"
	"go_wp/public/test/support"
)

func TestProjectCreatesDraftUnderRLS(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	tx := db.Begin()
	defer tx.Rollback()
	role := "draft_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	for _, q := range []string{"CREATE ROLE " + role + " NOLOGIN NOSUPERUSER NOBYPASSRLS", "GRANT USAGE ON SCHEMA public TO " + role, "GRANT SELECT,INSERT,UPDATE,DELETE ON ALL TABLES IN SCHEMA public TO " + role, "SET LOCAL ROLE " + role} {
		if err := tx.Exec(q).Error; err != nil {
			t.Fatal(err)
		}
	}
	var active bool
	if err := tx.Raw("SELECT row_security_active('sites')").Scan(&active).Error; err != nil || !active {
		t.Fatalf("sites 必须启用 RLS %v", err)
	}
	ctx := context.Background()
	svc := projectservice.NewService(tx)
	for _, lang := range []string{"", "zh-CN"} {
		p, err := svc.Create(ctx, &projectdto.CreateReq{Name: "受限建站" + lang, DefaultLang: lang})
		if err != nil {
			t.Fatal(err)
		}
		sites, err := projectservice.NewSiteService(tx, nil).ListSites(ctx, p.ID)
		if err != nil || len(sites) != 1 || !sites[0].IsDefault || sites[0].ProjectID != p.ID || sites[0].Status != projectdto.SiteStatusDraft {
			t.Fatalf("初始站异常 %+v %v", sites, err)
		}
	}
}

func TestActiveSitePrimaryDomainGuard(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()
	p, err := projectservice.NewService(db).Create(ctx, &projectdto.CreateReq{Name: "主域工程"})
	if err != nil {
		t.Fatal(err)
	}
	svc := projectservice.NewSiteService(db, nil)
	const primary = "primary.example.org"
	const alias = "alias.example.org"
	site, err := svc.CreateSite(ctx, &projectdto.SiteCreateReq{ProjectID: p.ID, Code: "store", Name: "门户", PrimaryDomain: primary, DefaultLang: "zh-CN", EnabledLangs: []string{"zh-CN"}})
	if err != nil {
		t.Fatal(err)
	}
	bind := func(host string, main bool) error {
		return svc.BindDomain(ctx, &projectdto.SiteDomainBindReq{ProjectID: p.ID, SiteID: site.ID, Domain: host, IsPrimary: main})
	}
	verify := func(host string) {
		t.Helper()
		domains, err := svc.ListSiteDomains(ctx, p.ID, site.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range domains {
			if d.Domain == host {
				if err := svc.VerifyDomainDNS(ctx, p.ID, site.ID, host, func(context.Context, string) ([]string, error) { return []string{d.VerifyToken}, nil }); err != nil {
					t.Fatal(err)
				}
				return
			}
		}
		t.Fatal("未找到域名", host)
	}
	conflict := func(err error) {
		t.Helper()
		if status, _ := facing.StatusOf(err); status != http.StatusConflict {
			t.Fatalf("应返回冲突 %v", err)
		}
	}
	check := func(want string, hosts ...string) {
		t.Helper()
		bindings, err := projectservice.LoadHostBindings(ctx, db, true)
		if err != nil {
			t.Fatal(err)
		}
		for _, host := range hosts {
			got, ok := bindings[host]
			if (want == "") != (!ok) || (ok && (got.PrimaryHost != want || got.BaseURL != "https://"+want || got.SiteID != site.ID)) {
				t.Fatalf("主域应为 %q，实际 %s %+v", want, host, got)
			}
		}
	}
	if err := bind(alias, false); err != nil {
		t.Fatal(err)
	}
	if err := svc.ActivateSite(ctx, p.ID, site.ID); err != nil {
		t.Fatal(err)
	}
	conflict(bind("new.example.org", true))
	conflict(bind(alias, true))
	verify(alias)
	check("", alias, primary)
	verify(primary)
	check(primary, alias, primary)
	conflict(svc.UnbindDomain(ctx, p.ID, site.ID, primary))
	check(primary, alias, primary)
	if err := bind(alias, true); err != nil {
		t.Fatal(err)
	}
	check(alias, alias, primary)
	if err := svc.UnbindDomain(ctx, p.ID, site.ID, primary); err != nil {
		t.Fatal(err)
	}
	check(alias, alias)
	check("", primary)
}

func TestSiteReloadFailureRecovery(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()
	p, err := projectservice.NewService(db).Create(ctx, &projectdto.CreateReq{Name: "刷新工程"})
	if err != nil {
		t.Fatal(err)
	}
	r := projectservice.NewHostRegistry()
	svc := projectservice.NewSiteService(db, r)
	const primary = "live.example.org"
	const alias = "second.example.org"
	site, err := svc.CreateSite(ctx, &projectdto.SiteCreateReq{ProjectID: p.ID, Name: "在线门户", Code: "live", PrimaryDomain: primary, DefaultLang: "zh-CN", EnabledLangs: []string{"zh-CN"}})
	if err != nil {
		t.Fatal(err)
	}
	fail := false
	loadErr := errors.New("装载失败")
	svc.Link(projectservice.SiteLinkDeps{ReloadHook: func(ctx context.Context) error {
		return r.Reload(ctx, func(ctx context.Context) (map[string]projectdto.HostBinding, error) {
			if fail {
				return nil, loadErr
			}
			return projectservice.LoadHostBindings(ctx, db, true)
		})
	}})
	verify := func(host string) {
		t.Helper()
		ds, err := svc.ListSiteDomains(ctx, p.ID, site.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range ds {
			if d.Domain != host {
				continue
			}
			if err := svc.VerifyDomainDNS(ctx, p.ID, site.ID, host, func(context.Context, string) ([]string, error) { return []string{d.VerifyToken}, nil }); err != nil {
				t.Fatal(err)
			}
			return
		}
		t.Fatal("未找到域名", host)
	}
	check := func(host string, want bool) {
		t.Helper()
		if b, ok := r.ResolveHost(host); ok != want || ok && b.SiteID != site.ID {
			t.Fatalf("%s 预期可用 %v，实际 %+v", host, want, b)
		}
	}
	verify(primary)
	if err := svc.ActivateSite(ctx, p.ID, site.ID); err != nil {
		t.Fatal(err)
	}
	check(primary, true)
	fail = true
	if err := svc.DisableSite(ctx, p.ID, site.ID); !errors.Is(err, loadErr) {
		t.Fatal(err)
	}
	check(primary, false)
	if err := svc.DeleteDraftSite(ctx, p.ID, site.ID); err == nil {
		t.Fatal("已停用站点不能按草稿删除")
	}
	check(primary, false)
	fail = false
	if err := svc.ActivateSite(ctx, p.ID, site.ID); err != nil {
		t.Fatal(err)
	}
	check(primary, true)
	for i := 0; i < 2; i++ {
		if err := svc.BindDomain(ctx, &projectdto.SiteDomainBindReq{ProjectID: p.ID, SiteID: site.ID, Domain: alias}); err != nil {
			t.Fatal(err)
		}
		check(alias, false)
		verify(alias)
		check(alias, true)
		if i == 0 {
			fail = true
			if err := svc.UnbindDomain(ctx, p.ID, site.ID, alias); !errors.Is(err, loadErr) {
				t.Fatal(err)
			}
			check(alias, false)
			check(primary, true)
			fail = false
		}
	}
}

func TestSiteUpdateLanguageAndLength(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()
	p, err := projectservice.NewService(db).Create(ctx, &projectdto.CreateReq{Name: "语言工程"})
	if err != nil {
		t.Fatal(err)
	}
	svc := projectservice.NewSiteService(db, nil)
	site, err := svc.CreateSite(ctx, &projectdto.SiteCreateReq{ProjectID: p.ID, Name: "草稿", Code: "draft", PrimaryDomain: "language.example.org"})
	if err != nil {
		t.Fatal(err)
	}
	req := &projectdto.SiteUpdateReq{ProjectID: p.ID, ID: site.ID, Name: strings.Repeat("汉", 120), DefaultLang: "zh-CN"}
	got, err := svc.UpdateSite(ctx, req)
	if err != nil || len(got.EnabledLangs) != 1 || got.EnabledLangs[0] != "zh-CN" {
		t.Fatalf("未补默认语言 %+v %v", got, err)
	}
	if err := svc.ActivateSite(ctx, p.ID, site.ID); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, lang string }{{"清空", ""}, {strings.Repeat("汉", 121), "en-US"}} {
		req.Name, req.DefaultLang = tc.name, tc.lang
		_, err := svc.UpdateSite(ctx, req)
		if status, _ := facing.StatusOf(err); status != 400 {
			t.Fatalf("预期参数错误 %v", err)
		}
	}
	after, err := svc.GetSite(ctx, p.ID, site.ID)
	if err != nil || after.Name != got.Name || after.DefaultLang != "zh-CN" || len(after.EnabledLangs) != 1 {
		t.Fatalf("拒绝后原配置必须保留 %+v %v", after, err)
	}
}

func TestSiteJSONPreservesBusinessStatus(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()
	p, err := projectservice.NewService(db).Create(ctx, &projectdto.CreateReq{Name: "站点接口"})
	if err != nil {
		t.Fatal(err)
	}
	svc := projectservice.NewSiteService(db, nil)
	site, err := svc.GetDefaultSite(ctx, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	h := projecthttp.NewSiteHandle(svc)
	r := web.New(nil)
	view.InstallOnRouter(r)
	sg := r.Group("/api/sites")
	sg.JSON().POST("/create", h.Create)

	sg.JSON().GET("/{id}", h.Get)
	for _, tc := range []struct {
		method, path, body string
		status             int
	}{
		{"POST", "create", `{"projectId":"` + p.ID + `","name":"名称","code":"code","primaryDomain":"bad/domain"}`, 400},
		{"GET", uuid.NewString() + "?projectId=" + p.ID, "", 404},
		{"POST", "create", `{"projectId":"` + p.ID + `","name":"重复","code":"` + site.Code + `","primaryDomain":"duplicate.example.org"}`, 409},
	} {
		req := httptest.NewRequest(tc.method, "/api/sites/"+tc.path, strings.NewReader(tc.body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		var body struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		}
		if w.Code != tc.status || jsonx.Unmarshal(w.Body.Bytes(), &body) != nil || body.Message == "" || strings.Contains(body.Message, "ErrProjInternal") {
			t.Fatalf("预期 JSON %d，实际 %d %s", tc.status, w.Code, w.Body.String())
		}
	}
}

func TestDeleteDraftSiteReloadsAndVerifyClearsRetry(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()
	p, err := projectservice.NewService(db).Create(ctx, &projectdto.CreateReq{Name: "域名清理工程"})
	if err != nil {
		t.Fatal(err)
	}
	reloads := 0
	svc := projectservice.NewSiteService(db, projectservice.NewHostRegistry())
	svc.Link(projectservice.SiteLinkDeps{ReloadHook: func(context.Context) error {
		reloads++
		return nil
	}})
	site, err := svc.CreateSite(ctx, &projectdto.SiteCreateReq{
		ProjectID:     p.ID,
		Name:          "草稿站",
		Code:          "draft-clean",
		PrimaryDomain: "clean.example.org",
	})
	if err != nil {
		t.Fatal(err)
	}
	// 先模拟一次验证失败写入 retry 与 last_error。
	if err := svc.VerifyDomainDNS(ctx, p.ID, site.ID, "clean.example.org", func(context.Context, string) ([]string, error) {
		return []string{"wrong"}, nil
	}); err == nil {
		t.Fatal("TXT 不匹配应返回错误")
	}
	domains, err := svc.ListSiteDomains(ctx, p.ID, site.ID)
	if err != nil || len(domains) != 1 || !domains[0].CanVerify || domains[0].ApplyState != projectdto.DomainApplyRetry || domains[0].LastError == "" {
		t.Fatalf("失败后应写入 retry 与 last_error，实得 %+v (%v)", domains, err)
	}
	token := domains[0].VerifyToken
	if err := svc.VerifyDomainDNS(ctx, p.ID, site.ID, "clean.example.org", func(context.Context, string) ([]string, error) {
		return []string{token}, nil
	}); err != nil {
		t.Fatalf("TXT 匹配后应验证成功: %v", err)
	}
	domains, err = svc.ListSiteDomains(ctx, p.ID, site.ID)
	if err != nil || len(domains) != 1 {
		t.Fatalf("读取域名失败: %+v %v", domains, err)
	}
	if err := svc.VerifyDomainDNS(ctx, p.ID, site.ID, "clean.example.org", func(context.Context, string) ([]string, error) {
		t.Fatal("已验证的当前归属不应重复查询 DNS")
		return nil, nil
	}); err != nil {
		t.Fatal(err)
	}
	if domains[0].CanVerify || domains[0].VerifyStatus != projectdto.DomainVerifyVerified || domains[0].ApplyState != projectdto.DomainApplyApplied || domains[0].LastError != "" {
		t.Fatalf("验证成功后应清除错误并退出 retry，实得 %+v", domains[0])
	}
	beforeDelete := reloads
	if err := svc.DeleteDraftSite(ctx, p.ID, site.ID); err != nil {
		t.Fatalf("删除草稿站失败: %v", err)
	}
	if reloads != beforeDelete+1 {
		t.Fatalf("DeleteDraftSite 释放域名后应调用 onReload，期望 %d 次，实得 %d 次", beforeDelete+1, reloads)
	}
}

// DNS 查询不能持有数据库锁，期间被解绑并重新登记的同名域名不能继承旧结果。
func TestDomainVerificationRejectsReassignedClaim(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := t.Context()
	projects := projectservice.NewService(db)
	svc := projectservice.NewSiteService(db, nil)
	newProject := func(name string) string {
		p, err := projects.Create(ctx, &projectdto.CreateReq{Name: name})
		if err != nil {
			t.Fatal(err)
		}
		return p.ID
	}
	a, b := newProject("甲工程"), newProject("乙工程")
	newSite := func(pid, code string) string {
		s, err := svc.CreateSite(ctx, &projectdto.SiteCreateReq{ProjectID: pid, Code: code, Name: code, PrimaryDomain: code + "-primary.example.org"})
		if err != nil {
			t.Fatal(err)
		}
		return s.ID
	}
	origin, other, foreign := newSite(a, "origin"), newSite(a, "other"), newSite(b, "foreign")
	for _, tc := range []struct {
		name, host, project, site string
		match                     bool
	}{
		{"同站重绑不沿用旧挑战", "again.example.org", a, origin, true},
		{"换站不沿用旧挑战", "other.example.org", a, other, true},
		{"换工程不写入重试", "foreign.example.org", b, foreign, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bind := func(pid, sid string) string {
				if err := svc.BindDomain(ctx, &projectdto.SiteDomainBindReq{ProjectID: pid, SiteID: sid, Domain: tc.host}); err != nil {
					t.Fatal(err)
				}
				domains, err := svc.ListSiteDomains(ctx, pid, sid)
				if err != nil {
					t.Fatal(err)
				}
				for _, r := range domains {
					if r.Domain == tc.host && r.VerifyToken != "" {
						return r.VerifyToken
					}
				}
				t.Fatal("未找到新挑战")
				return ""
			}
			old := bind(a, origin)
			var fresh string
			err := svc.VerifyDomainDNS(ctx, a, origin, tc.host, func(context.Context, string) ([]string, error) {
				if err := svc.UnbindDomain(ctx, a, origin, tc.host); err != nil {
					t.Fatal(err)
				}
				fresh = bind(tc.project, tc.site)
				if tc.match {
					return []string{old}, nil
				}
				return nil, errors.New("DNS 超时")
			})
			if err == nil || fresh == old {
				t.Fatalf("旧结果不应通过 %v", err)
			}
			domains, err := svc.ListSiteDomains(ctx, tc.project, tc.site)
			if err != nil {
				t.Fatal(err)
			}
			for _, r := range domains {
				if r.Domain == tc.host {
					if r.VerifyToken != fresh || r.VerifyStatus != projectdto.DomainVerifyPending || r.ApplyState != projectdto.DomainApplyPending || r.LastError != "" {
						t.Fatal("新绑定被旧验证结果修改")
					}
					return
				}
			}
			t.Fatal("新绑定丢失")
		})
	}
}
