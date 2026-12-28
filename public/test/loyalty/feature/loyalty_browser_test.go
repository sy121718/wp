package feature

import (
	"bytes"
	"context"
	projectcontract "go_wp/internal/module/project/contract"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/internal/routers"
	"go_wp/pkg/database"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/web"
	"go_wp/public/test/support"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestBenefitAdminWritesBrowser(t *testing.T) {
	if os.Getenv("GOWP_BENEFIT_BROWSER") != "1" {
		t.Skip("设置GOWP_BENEFIT_BROWSER=1运行真实后台表单验收")
	}
	script, err := filepath.Abs("testdata/admin-benefits.py")
	if err != nil {
		t.Fatal(err)
	}
	cfg := support.NewComponentTestConfig(t)
	t.Setenv("GOWP_SERVER_MODE", "test")
	t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())
	t.Chdir(t.TempDir())
	var assembly *routers.Assembly
	var projectID, siteID string
	engine, cleanup, err := support.SetupTestBootstrap(support.BootstrapOptions{ConfigPath: cfg, InitComponents: true, RouteRegistrar: func(r *web.Router) {
		db, err := database.GetDB()
		if err != nil {
			t.Fatal(err)
		}
		projects := projectservice.NewService(db)
		p, err := projects.Create(t.Context(), &projectdto.CreateReq{Name: "权益界面验收工程"})
		if err != nil {
			t.Fatal(err)
		}
		sites := projectservice.NewSiteService(db, nil)
		rows, err := sites.ListSites(t.Context(), p.ID)
		if err != nil || len(rows) == 0 {
			t.Fatal(err)
		}
		projectID, siteID = p.ID, rows[0].ID
		if err := db.Table("sites").Where("project_id=? AND id=?", projectID, siteID).Update("status", projectdto.SiteStatusActive).Error; err != nil {
			t.Fatal(err)
		}
		support.EnableFeatures(t, db, projectID, siteID, projectcontract.FeatureAffiliate|projectcontract.FeatureLoyalty)
		var e error
		assembly, e = routers.BuildAssembly(t.Context(), r, nil)
		if e != nil {
			assembly.Stop()
			t.Fatal(e)
		}
	}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		assembly.Stop()
		if err := cleanup(); err != nil {
			t.Error(err)
		}
	})
	db, err := database.GetDB()
	if err != nil {
		t.Fatal(err)
	}
	if err := support.SeedTestAdmin(t, db, support.TestAdminUsername, support.TestAdminPassword); err != nil {
		t.Fatal(err)
	}
	admin, err := support.LoginAdminSession(t, engine, support.TestAdminUsername, support.TestAdminPassword)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(engine)
	t.Cleanup(server.Close)
	raw, err := json.Marshal(map[string]string{"origin": server.URL, "cookie": admin.Cookie, "project": projectID, "site": siteID, "screenshots": t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "python3", script)
	cmd.Stdin = bytes.NewReader(raw)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("权益表单浏览器失败: %v\n%s", err, output)
	}
	var earn int64
	if err := db.Table("loyalty_policies").Select("earn_per_100").Where("project_id=? AND site_id=?", projectID, siteID).Scan(&earn).Error; err != nil || earn != 7 {
		t.Fatalf("真实积分表单保存不一致: %d %v", earn, err)
	}
	var rate int
	if err := db.Table("affiliate_programs").Select("rate_bp").Where("project_id=? AND site_id=?", projectID, siteID).Scan(&rate).Error; err != nil || rate != 750 {
		t.Fatalf("真实推广表单保存不一致: %d %v", rate, err)
	}
	t.Log(string(output))
}
