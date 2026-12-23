package feature

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	artifactservice "go_wp/internal/module/artifact/service"
	pagedto "go_wp/internal/module/page/dto"
	pageservice "go_wp/internal/module/page/service"
	projectservice "go_wp/internal/module/project/service"
	pubservice "go_wp/internal/module/publication/service"
	"go_wp/pkg/rls"
	"go_wp/public/test/support"
)

func TestArtifactGCProtectsRoutesUnderRLS(t *testing.T) {
	t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())
	ctx := context.Background()
	db := support.NewMigratedPGTestDB(t)
	tx := db.Begin()
	defer tx.Rollback()
	exec := func(query string, args ...any) {
		t.Helper()
		if err := tx.Exec(query, args...).Error; err != nil {
			t.Fatal(err)
		}
	}
	var projects, refs []string
	var unused string
	for i := 0; i < 2; i++ {
		pid, site, page := uuid.NewString(), uuid.NewString(), uuid.NewString()
		projects = append(projects, pid)
		support.SeedProjectRow(t, tx, pid, pid)
		exec(`INSERT INTO sites(id,project_id,code,name,status,is_default) VALUES(?,?,'main','main','draft',true)`, site, pid)
		exec(`INSERT INTO pages(id,project_id,site_id,kind,content_target_type,draft_path,draft_document,draft_version,stale,create_time,update_time)
 VALUES(?,?,?,'home','none','/about','{"root":[]}'::jsonb,1,false,now(),now())`, page, pid, site)
		for n := 0; n <= i; n++ {
			id := uuid.NewString()
			exec(`INSERT INTO page_artifacts(id,page_id,version,source_document,page_document_schema_version,source_hash,build_input_hash,artifact_provider,artifact_key,artifact_hash,compiler_version,registry_version,manifest,created_by,create_time)
 VALUES(?,?,1,'{}',1,'src','in','local','key',?,'1','1','{}',?,now()-interval '60 days')`, id, page, strings.ReplaceAll(id, "-", "")+strings.ReplaceAll(id, "-", ""), uuid.NewString())
			if n == 1 {
				unused = id
				continue
			}
			refs = append(refs, id)
			exec(`INSERT INTO page_routes(project_id,site_id,path,page_id,route_kind,artifact_id,update_time) VALUES(?,?,'/about',?,'active',?,now())`, pid, site, page, id)
		}
	}
	role := "gc_refs_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	exec("CREATE ROLE " + role + " NOLOGIN NOSUPERUSER NOBYPASSRLS")
	exec("GRANT USAGE ON SCHEMA public TO " + role)
	exec("GRANT SELECT ON ALL TABLES IN SCHEMA public TO " + role)
	exec("SET LOCAL ROLE " + role)
	var active bool
	if err := tx.Raw("SELECT row_security_active('page_routes')").Scan(&active).Error; err != nil || !active {
		t.Fatalf("路由必须启用 RLS: %v", err)
	}
	var n int64
	if err := tx.Table("page_routes").Count(&n).Error; err != nil || n != 0 {
		t.Fatalf("未绑定作用域时应不可见: %d %v", n, err)
	}
	routes := pubservice.NewService(tx)
	ids, err := routes.ListReferencedArtifactIDs(ctx, projects)
	if err != nil || len(ids) != 2 || !slices.Contains(ids, refs[0]) || !slices.Contains(ids, refs[1]) {
		t.Fatalf("双工程引用缺失 %v %v", ids, err)
	}
	if partial, err := routes.ListReferencedArtifactIDs(ctx, []string{projects[0], ""}); !errors.Is(err, rls.ErrInvalidProjectID) || partial != nil {
		t.Fatalf("后一个作用域失败不得交付部分清单：%v %v", partial, err)
	}

	svc := pageservice.NewService(tx, artifactservice.NewService(tx), routes, projectservice.NewService(tx), nil, nil, nil, nil)
	svc.Link(pageservice.PageLinkDeps{ArtifactOwners: func(context.Context) ([]string, error) { return nil, nil }})
	result, err := svc.GarbageCollectArtifacts(ctx, &pagedto.GCArtifactsReq{})
	if err != nil || result.Scanned != 1 || len(result.Items) != 1 || result.Items[0].ID != unused || result.Items[0].Action != "would_delete" {
		t.Fatalf("只允许无引用产物进入回收候选：%+v err=%v", result, err)
	}
	failed := errors.New("实例引用读取失败")
	svc.Link(pageservice.PageLinkDeps{ArtifactOwners: func(context.Context) ([]string, error) { return nil, failed }})
	dryRun := false
	if result, err := svc.GarbageCollectArtifacts(ctx, &pagedto.GCArtifactsReq{DryRun: &dryRun}); !errors.Is(err, failed) || result != nil {
		t.Fatalf("引用读取失败必须中止实际清理：%+v %v", result, err)
	}
}
