package feature

import (
	"context"
	"errors"
	"fmt"
	"gorm.io/driver/postgres"

	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	admindto "go_wp/internal/module/admin/dto"
	adminservice "go_wp/internal/module/admin/service"
	d "go_wp/internal/module/businessentity/dto"
	m "go_wp/internal/module/businessentity/model"
	bs "go_wp/internal/module/businessentity/service"
	projectcontract "go_wp/internal/module/project/contract"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/pkg/database"
	"go_wp/pkg/jsonx"
	"go_wp/pkg/rls"
	"go_wp/pkg/web/actor"
	"go_wp/public/test/support"
	"gorm.io/gorm"
)

type projectStub struct{}

func (projectStub) Exists(context.Context, string) (bool, error) { return true, nil }
func (projectStub) GetSite(_ context.Context, p, s string) (*projectcontract.SiteResp, error) {
	return &projectcontract.SiteResp{ID: s, ProjectID: p, Status: "active"}, nil
}

type failedAudit struct{ *adminservice.Service }

func (f failedAudit) RecordGovernanceTx(context.Context, *gorm.DB, admindto.GovernanceAudit) error {
	return errors.New("审计注入失败")
}
func foundationDB(t *testing.T) *gorm.DB {
	t.Helper()
	if os.Getenv("GOWP_BUSINESSENTITY_PG") != "1" {
		t.Skip("需显式GOWP_BUSINESSENTITY_PG=1及独占PG环境")
	}
	for _, k := range []string{"PGHOST", "PGPORT", "PGUSER", "PGDATABASE"} {
		if os.Getenv(k) == "" {
			t.Fatalf("缺少独占环境 %s", k)
		}
	}
	return support.NewMigratedPGTestDB(t)
}
func TestGovernanceFoundationLifecycle(t *testing.T) {
	db := foundationDB(t)
	// schema出厂超管只作为隔离测试的真实账号，不写业务库。
	var id int64
	if err := db.Table("sys_admin").Where("status = ? AND is_admin = ?", 1, 1).Order("id").Pluck("id", &id).Error; err != nil || id == 0 {
		t.Fatalf("缺隔离超管: %v", err)
	}
	admin := adminservice.NewService(db)
	s, err := bs.NewService(bs.Deps{DB: db, Admin: admin, Projects: projectStub{}})
	if err != nil {
		t.Fatal(err)
	}
	ctx := actor.WithActor(context.Background(), actor.Actor{ID: id, Name: "隔离测试"})
	if _, err := s.CreateSubject(context.Background(), &d.CreateSubjectReq{Code: "zero", Name: "拒绝", Reason: "测试"}); err == nil {
		t.Fatal("接受System actor0")
	}
	first, err := s.CreateSubject(ctx, &d.CreateSubjectReq{Code: "test-" + uuid.NewString(), Name: "主体一", Reason: "创建测试"})
	if err != nil {
		t.Fatal(err)
	}
	detail, err := s.GetGovernance(ctx, first.ID)
	if err != nil || len(detail.Members) != 1 || len(detail.Sites) != 0 {
		t.Fatalf("创建隐含授权或详情错误: %+v %v", detail, err)
	}
	root := d.ResourceRef{Kind: "product", Key: uuid.NewString()}
	if err := s.Require(ctx, d.AccessRequest{SubjectID: first.ID, Resources: []d.ResourceRef{root}, Capabilities: []d.Capability{d.View}}); err == nil {
		t.Fatal("超管隐含资源授权")
	}
	if err := s.SetStatus(ctx, &d.SubjectStatusReq{RevisionReq: d.RevisionReq{SubjectID: first.ID, ExpectedAuthRevision: 9, Reason: "冲突"}}); err == nil {
		t.Fatal("错误revision未拒绝")
	}
	_, err = rls.InSubjectScopeTx(ctx, db, first.ID, uint64(id), func(tx *gorm.DB) (struct{}, error) {
		return struct{}{}, s.SetResourceGrantsTx(tx.Statement.Context, tx, d.ResourceGrantChange{SubjectID: first.ID, TargetAdminID: uint64(id), Resources: []d.ResourceRef{root}, Capability: d.View, Enabled: true, ExpectedAuthRevision: 1, Reason: "明确查看"})
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Require(ctx, d.AccessRequest{SubjectID: first.ID, Resources: []d.ResourceRef{root}, Capabilities: []d.Capability{d.View}}); err != nil {
		t.Fatal(err)
	}
	if err := s.Require(ctx, d.AccessRequest{SubjectID: first.ID, Resources: []d.ResourceRef{root}, Capabilities: []d.Capability{d.Edit}}); err == nil {
		t.Fatal("查看隐含编辑")
	}
	if err := s.SetStatus(ctx, &d.SubjectStatusReq{RevisionReq: d.RevisionReq{SubjectID: first.ID, ExpectedAuthRevision: 2, Reason: "保护历史"}}); err == nil {
		t.Fatal("有资源授权历史仍停用")
	}
	if err := s.SetMember(ctx, &d.MemberReq{RevisionReq: d.RevisionReq{SubjectID: first.ID, ExpectedAuthRevision: 2, Reason: "撤销成员"}, AdminID: uint64(id), Enabled: false}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetMember(ctx, &d.MemberReq{RevisionReq: d.RevisionReq{SubjectID: first.ID, ExpectedAuthRevision: 3, Reason: "重新登记"}, AdminID: uint64(id), Enabled: true}); err != nil {
		t.Fatal(err)
	}
	if err := s.Require(ctx, d.AccessRequest{SubjectID: first.ID, Resources: []d.ResourceRef{root}, Capabilities: []d.Capability{d.View}}); err == nil {
		t.Fatal("重新登记复活旧授权")
	}
	broken, err := bs.NewService(bs.Deps{DB: db, Admin: failedAudit{admin}, Projects: projectStub{}})
	if err != nil {
		t.Fatal(err)
	}
	code := "rollback-" + uuid.NewString()
	if _, err := broken.CreateSubject(ctx, &d.CreateSubjectReq{Code: code, Name: "回滚主体", Reason: "故障审计"}); err == nil {
		t.Fatal("审计错误未返回")
	}
	var n int64
	if err := db.Model(&m.Subject{}).Where("code = ?", code).Count(&n).Error; err != nil || n != 0 {
		t.Fatalf("审计失败未回滚: %d %v", n, err)
	}
	_, err = database.WithTx(ctx, db, func(tx *gorm.DB) (struct{}, error) {
		return struct{}{}, s.SetResourceGrantsTx(tx.Statement.Context, tx, d.ResourceGrantChange{SubjectID: first.ID, TargetAdminID: uint64(id), Resources: []d.ResourceRef{root}, Capability: d.View, Enabled: true, ExpectedAuthRevision: 4, Reason: "未绑定主体"})
	})
	if err == nil {
		t.Fatal("缺主体槽授权写入")
	}
}

func TestGovernanceRuntimeIsolation(t *testing.T) {
	db := foundationDB(t)
	role := "be_app_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:12]
	if err := db.Exec("CREATE ROLE " + role + " LOGIN NOSUPERUSER NOBYPASSRLS").Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Exec("DROP OWNED BY " + role).Error; err != nil {
			t.Error(err)
		}
		if err := db.Exec("DROP ROLE " + role).Error; err != nil {
			t.Error(err)
		}
	})
	for _, sql := range []string{"GRANT USAGE ON SCHEMA public TO " + role, "GRANT SELECT,INSERT,UPDATE ON ALL TABLES IN SCHEMA public TO " + role, "GRANT USAGE,SELECT ON ALL SEQUENCES IN SCHEMA public TO " + role, "GRANT EXECUTE ON FUNCTION public.be_subject(),public.be_actor(),public.be_is_active_admin(bigint,boolean),public.be_member(uuid,bigint),public.be_govern(uuid,bigint),public.be_resource(uuid,bigint,text,text,text),public.be_site(uuid,bigint,uuid,uuid,text),public.be_lock_scope(uuid,bigint) TO " + role} {
		if err := db.Exec(sql).Error; err != nil {
			t.Fatal(err)
		}
	}
	var name string
	if err := db.Raw("SELECT current_database()").Scan(&name).Error; err != nil {
		t.Fatal(err)
	}
	runtime, err := gorm.Open(postgres.Open(fmt.Sprintf("host=%s port=%s user=%s dbname=%s sslmode=disable", os.Getenv("PGHOST"), os.Getenv("PGPORT"), role, name)), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	pool, err := runtime.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := pool.Close(); err != nil {
			t.Error(err)
		}
	})
	var id int64
	if err := db.Table("sys_admin").Where("status=1 AND is_admin=1").Order("id").Pluck("id", &id).Error; err != nil || id == 0 {
		t.Fatal("无隔离超管", err)
	}
	admin := adminservice.NewService(runtime)
	s, err := bs.NewService(bs.Deps{DB: runtime, Admin: admin, Projects: projectStub{}})
	if err != nil {
		t.Fatal(err)
	}
	ctx := actor.WithActor(context.Background(), actor.Actor{ID: id})
	first, err := s.CreateSubject(ctx, &d.CreateSubjectReq{Code: uuid.NewString(), Name: "运行角色主体", Reason: "真实RLS"})
	if err != nil {
		t.Fatal(err)
	}
	page, err := s.ListGovernance(ctx, &d.SubjectQuery{Limit: 10})
	if err != nil || len(page.Items) != 1 {
		t.Fatalf("超管目录失败 %+v %v", page, err)
	}
	var n int64
	if err := runtime.Model(&m.Subject{}).Count(&n).Error; err != nil || n != 0 {
		t.Fatalf("无scope泄漏 %d %v", n, err)
	}
	detail, err := s.GetGovernance(ctx, first.ID)
	if err != nil || detail.Subject.ID != first.ID {
		t.Fatal(detail, err)
	}

	var ordinary int64
	if err := db.Table("sys_admin").Create(map[string]any{"username": "member-" + uuid.NewString(), "password": "unused", "status": 1, "is_admin": 0}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Table("sys_admin").Where("is_admin = 0").Order("id DESC").Limit(1).Pluck("id", &ordinary).Error; err != nil {
		t.Fatal(err)
	}
	if err := s.SetMember(ctx, &d.MemberReq{RevisionReq: d.RevisionReq{SubjectID: first.ID, ExpectedAuthRevision: 1, Reason: "普通成员"}, AdminID: uint64(ordinary), Enabled: true}); err != nil {
		t.Fatal(err)
	}
	memberCtx := actor.WithActor(context.Background(), actor.Actor{ID: ordinary})
	if err := s.WithinSubjectTx(memberCtx, first.ID, func(tx *gorm.DB) error {
		var found m.Subject
		return tx.Where("id = ?", first.ID).First(&found).Error
	}); err != nil {
		t.Fatalf("成员锁范围后读取失败: %v", err)
	}

	entered := make(chan struct{})
	release := make(chan struct{})
	memberDone := make(chan error, 1)
	go func() {
		memberDone <- s.WithinSubjectTx(memberCtx, first.ID, func(*gorm.DB) error { close(entered); <-release; return nil })
	}()
	<-entered
	revokeDone := make(chan error, 1)
	go func() {
		revokeDone <- s.SetMember(ctx, &d.MemberReq{RevisionReq: d.RevisionReq{SubjectID: first.ID, ExpectedAuthRevision: 2, Reason: "并发撤成员"}, AdminID: uint64(ordinary), Enabled: false})
	}()
	select {
	case err := <-revokeDone:
		close(release)
		t.Fatalf("成员持scope锁时撤权提前完成: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	close(release)
	if err := <-memberDone; err != nil {
		t.Fatal(err)
	}
	if err := <-revokeDone; err != nil {
		t.Fatal(err)
	}
	if err := s.WithinSubjectTx(memberCtx, first.ID, func(*gorm.DB) error { return nil }); err == nil {
		t.Fatal("撤权后仍获得scope")
	}

	second, err := s.CreateSubject(ctx, &d.CreateSubjectReq{Code: uuid.NewString(), Name: "站点作用域", Reason: "站点测试"})
	if err != nil {
		t.Fatal(err)
	}
	pid, siteA, siteB := uuid.NewString(), uuid.NewString(), uuid.NewString()
	if err := db.Table("projects").Create(map[string]any{"id": pid, "name": "隔离工程", "settings": "{}", "create_time": time.Now(), "update_time": time.Now()}).Error; err != nil {
		t.Fatal(err)
	}
	for _, sid := range []string{siteA, siteB} {
		if err := db.Table("sites").Create(map[string]any{"id": sid, "project_id": pid, "code": sid, "name": "隔离站点", "status": "active"}).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := s.BindProject(ctx, &d.BindProjectReq{RevisionReq: d.RevisionReq{SubjectID: second.ID, ExpectedAuthRevision: 1, Reason: "绑定工程"}, ProjectID: pid}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetSiteGrant(ctx, &d.SiteGrantReq{RevisionReq: d.RevisionReq{SubjectID: second.ID, ExpectedAuthRevision: 2, Reason: "站点查看"}, AdminID: uint64(id), SiteRef: d.SiteRef{ProjectID: pid, SiteID: siteA}, Capability: d.View, Enabled: true}); err != nil {
		t.Fatal(err)
	}
	if err := s.WithinBusinessTx(ctx, second.ID, d.SiteRef{ProjectID: pid, SiteID: siteA}, func(tx *gorm.DB) error {
		return s.WithinBusinessTx(tx.Statement.Context, second.ID, d.SiteRef{ProjectID: pid, SiteID: siteB}, func(*gorm.DB) error { return nil })
	}); err == nil {
		t.Fatal("同事务允许切站")
	}

	if err := s.SetSiteGrant(ctx, &d.SiteGrantReq{RevisionReq: d.RevisionReq{SubjectID: first.ID, ExpectedAuthRevision: 3, Reason: "跨主体拒绝"}, AdminID: uint64(id), SiteRef: d.SiteRef{ProjectID: pid, SiteID: siteA}, Capability: d.View, Enabled: true}); err == nil {
		t.Fatal("另一主体工程站点获权")
	}
	var staleCtx context.Context
	var staleTx *gorm.DB
	if err := s.WithinSubjectTx(ctx, second.ID, func(tx *gorm.DB) error { staleCtx = tx.Statement.Context; staleTx = tx; return nil }); err != nil {
		t.Fatal(err)
	}
	if err := s.SetResourceGrantsTx(staleCtx, staleTx, d.ResourceGrantChange{SubjectID: second.ID, TargetAdminID: uint64(id), Resources: []d.ResourceRef{{Kind: "product", Key: uuid.NewString()}}, Capability: d.View, Enabled: true, ExpectedAuthRevision: 3, Reason: "过期事务"}); err == nil {
		t.Fatal("已闭事务被复用")
	}
	unknown := d.ResourceRef{Kind: "article", Key: uuid.NewString()}
	if err := s.Require(ctx, d.AccessRequest{SubjectID: second.ID, Resources: []d.ResourceRef{unknown}, Capabilities: []d.Capability{d.View}, Site: &d.SiteRef{ProjectID: pid, SiteID: siteA}}); err == nil {
		t.Fatal("站点权隐含原稿权")
	}
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results <- s.SetStatus(ctx, &d.SubjectStatusReq{RevisionReq: d.RevisionReq{SubjectID: first.ID, ExpectedAuthRevision: 3, Reason: "并发停用"}})
		}()
	}
	wg.Wait()
	close(results)
	wins := 0
	for err := range results {
		if err == nil {
			wins++
		}
	}
	if wins != 1 {
		t.Fatalf("并发版本胜出数 %d", wins)
	}
	if err := s.WithinSubjectTx(ctx, first.ID, func(*gorm.DB) error { return nil }); err == nil {
		t.Fatal("停用主体仍进入普通作用域")
	}
}

type secondAuditFailure struct {
	*adminservice.Service
	calls int
}

func (f *secondAuditFailure) RecordGovernanceTx(ctx context.Context, tx *gorm.DB, v admindto.GovernanceAudit) error {
	f.calls++
	if f.calls == 2 {
		return errors.New("第二项审计注入失败")
	}
	return f.Service.RecordGovernanceTx(ctx, tx, v)
}
func TestGovernanceBatchAuditAtomicityAndRealProjectPorts(t *testing.T) {
	db := foundationDB(t)
	var id int64
	if err := db.Table("sys_admin").Where("status=1 AND is_admin=1").Order("id").Pluck("id", &id).Error; err != nil || id == 0 {
		t.Fatal("无隔离超管", err)
	}
	ctx := actor.WithActor(context.Background(), actor.Actor{ID: id, Name: "批量审计测试"})
	admin := adminservice.NewService(db)
	ports := bs.ProjectPorts{ExistsPort: projectservice.NewService(db), Sites: projectservice.NewSiteService(db, projectservice.NewHostRegistry())}
	service, err := bs.NewService(bs.Deps{DB: db, Admin: admin, Projects: ports})
	if err != nil {
		t.Fatal(err)
	}
	subject, err := service.CreateSubject(ctx, &d.CreateSubjectReq{Code: uuid.NewString(), Name: "批量授权主体", Reason: "核验审计"})
	if err != nil {
		t.Fatal(err)
	}
	resources := []d.ResourceRef{{Kind: "product", Key: "batch-a"}, {Kind: "article", Key: "batch-b"}}
	fail := &secondAuditFailure{Service: admin}
	broken, err := bs.NewService(bs.Deps{DB: db, Admin: fail, Projects: ports})
	if err != nil {
		t.Fatal(err)
	}
	request := d.ResourceGrantChange{SubjectID: subject.ID, TargetAdminID: uint64(id), Resources: resources, Capability: d.View, Enabled: true, ExpectedAuthRevision: 1, Reason: "批量明确授权"}
	grant := func(s *bs.Service) error {
		_, err := rls.InSubjectScopeTx(ctx, db, subject.ID, uint64(id), func(tx *gorm.DB) (struct{}, error) {
			return struct{}{}, s.SetResourceGrantsTx(tx.Statement.Context, tx, request)
		})
		return err
	}
	var beforeAudit int64
	if err := db.Table("sys_audit_logs").Count(&beforeAudit).Error; err != nil {
		t.Fatal(err)
	}
	if err := grant(broken); err == nil || fail.calls != 2 {
		t.Fatalf("第二项审计故障未命中: calls=%d err=%v", fail.calls, err)
	}
	var grants, afterAudit int64
	var afterSubject m.Subject
	if err := db.Model(&m.ResourceGrant{}).Where("subject_id = ?", subject.ID).Count(&grants).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Table("sys_audit_logs").Count(&afterAudit).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Where("id = ?", subject.ID).First(&afterSubject).Error; err != nil {
		t.Fatal(err)
	}
	if grants != 0 || afterAudit != beforeAudit || afterSubject.AuthRevision != 1 {
		t.Fatalf("批量失败未全回滚 grants=%d audit=%d/%d revision=%d", grants, afterAudit, beforeAudit, afterSubject.AuthRevision)
	}
	if err := grant(service); err != nil {
		t.Fatal(err)
	}
	var summaries []string
	if err := db.Table("sys_audit_logs").Where("module = ? AND action = ?", "businessentity", "governance.grant").Order("id").Pluck("query_summary", &summaries).Error; err != nil {
		t.Fatal(err)
	}
	if len(summaries) != 2 {
		t.Fatalf("成功批量审计不是逐项两条: %v", summaries)
	}
	seen := map[string]bool{}
	for _, raw := range summaries {
		var item struct {
			Subject    string `json:"s"`
			Kind       string `json:"k"`
			Target     string `json:"id"`
			Capability string `json:"a"`
			Before     int64  `json:"b"`
			After      int64  `json:"n"`
			Reason     string `json:"r"`
		}
		if err := jsonx.Unmarshal([]byte(raw), &item); err != nil {
			t.Fatal(err)
		}
		if item.Subject != subject.ID || item.Kind != "resource_grant" || item.Capability != "view" || item.Before != 1 || item.After != 2 || item.Reason != request.Reason {
			t.Fatalf("审计事实不精确: %s", raw)
		}
		seen[item.Target] = true
	}
	for _, r := range resources {
		key := fmt.Sprintf("%d:%s:%s", id, r.Kind, r.Key)
		if !seen[key] {
			t.Fatalf("缺完整目标admin/kind/key审计 %s: %v", key, summaries)
		}
	}
	if err := db.Model(&m.ResourceGrant{}).Where("subject_id = ? AND status = 'active'", subject.ID).Count(&grants).Error; err != nil || grants != 2 {
		t.Fatalf("成功批量grant数=%d %v", grants, err)
	}
	if err := db.Where("id = ?", subject.ID).First(&afterSubject).Error; err != nil || afterSubject.AuthRevision != 2 {
		t.Fatalf("批量revision应只增一次: %d %v", afterSubject.AuthRevision, err)
	}
	pid, sid := uuid.NewString(), uuid.NewString()
	if err := db.Table("projects").Create(map[string]any{"id": pid, "name": "真实端口工程", "settings": "{}", "create_time": time.Now(), "update_time": time.Now()}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Table("sites").Create(map[string]any{"id": sid, "project_id": pid, "code": sid, "name": "真实端口站点", "status": "active"}).Error; err != nil {
		t.Fatal(err)
	}
	if err := service.BindProject(ctx, &d.BindProjectReq{RevisionReq: d.RevisionReq{SubjectID: subject.ID, ExpectedAuthRevision: 2, Reason: "真实工程绑定"}, ProjectID: pid}); err != nil {
		t.Fatal(err)
	}
	if err := service.SetSiteGrant(ctx, &d.SiteGrantReq{RevisionReq: d.RevisionReq{SubjectID: subject.ID, ExpectedAuthRevision: 3, Reason: "真实站点校验"}, AdminID: uint64(id), SiteRef: d.SiteRef{ProjectID: pid, SiteID: sid}, Capability: d.View, Enabled: true}); err != nil {
		t.Fatal(err)
	}
	if err := service.Require(ctx, d.AccessRequest{SubjectID: subject.ID, Resources: resources, Capabilities: []d.Capability{d.View}, Site: &d.SiteRef{ProjectID: pid, SiteID: sid}}); err != nil {
		t.Fatalf("真实ProjectPorts消费失败: %v", err)
	}
}
