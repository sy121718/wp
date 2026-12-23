package unit

import (
	"context"
	json "go_wp/pkg/jsonx"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"

	blueprintdto "go_wp/internal/module/blueprint/dto"
	blueprintmodel "go_wp/internal/module/blueprint/model"
	blueprintservice "go_wp/internal/module/blueprint/service"

	"go_wp/public/test/support"
)

const pageDocument = `{"settings":{"layout":{"mode":"full"}},"root":[]}`

const nestedDocument = `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"c1","type":"core.container","props":{"tag":"section","layout":{"engine":"flex","flex":{"direction":"column"}}},"children":[{"id":"h1","type":"core.heading","props":{"text":"你好"}}]}]}`

func newService(t *testing.T) (*blueprintservice.Service, *gorm.DB) {
	t.Helper()
	db, err := support.NewPGTestDB(t)
	if err != nil {
		t.Skipf("本地 PostgreSQL 不可用：%v", err)
		return nil, nil
	}
	if err := db.AutoMigrate(&blueprintmodel.BlueprintEntity{}, &blueprintmodel.VersionEntity{}); err != nil {
		t.Fatalf("AutoMigrate 失败: %v", err)
	}
	return blueprintservice.NewService(db), db
}

func TestBlueprintCreate(t *testing.T) {
	svc, db := newService(t)
	if svc == nil {
		return
	}
	ctx := context.Background()

	res, err := svc.Create(ctx, &blueprintdto.CreateReq{
		Name:          "首页蓝图",
		Kind:          "home",
		DraftDocument: json.RawMessage(pageDocument),
	})
	if err != nil {
		t.Fatalf("创建失败: %v", err)
	}
	if res.DraftVersion != 1 {
		t.Fatalf("初始 draft_version 应为 1: %d", res.DraftVersion)
	}

	ver, err := blueprintmodel.NewModel(db).LatestVersion(ctx, res.ID)
	if err != nil {
		t.Fatalf("LatestVersion 应存在: %v", err)
	}
	if ver.Version != 1 {
		t.Fatalf("初始版本号应为 1: %d", ver.Version)
	}
}

func TestBlueprintUpdate(t *testing.T) {
	svc, db := newService(t)
	if svc == nil {
		return
	}
	ctx := context.Background()

	res, err := svc.Create(ctx, &blueprintdto.CreateReq{
		Name:          "文章蓝图",
		Kind:          "article",
		DraftDocument: json.RawMessage(pageDocument),
	})
	if err != nil {
		t.Fatalf("创建失败: %v", err)
	}

	res2, err := svc.Update(ctx, &blueprintdto.UpdateReq{
		ID:            res.ID,
		DraftDocument: json.RawMessage(nestedDocument),
	})
	if err != nil {
		t.Fatalf("更新失败: %v", err)
	}
	if res2.DraftVersion != 2 {
		t.Fatalf("draft_version 应递增为 2: %d", res2.DraftVersion)
	}

	var versions []blueprintmodel.VersionEntity
	if err := db.Where("blueprint_id = ?", res.ID).Find(&versions).Error; err != nil {
		t.Fatalf("查询版本失败: %v", err)
	}
	if len(versions) != 2 {
		t.Fatalf("版本数应为 2: %d", len(versions))
	}
}

func TestBlueprintInitPageDocument(t *testing.T) {
	svc, _ := newService(t)
	if svc == nil {
		return
	}
	ctx := context.Background()

	res, err := svc.Create(ctx, &blueprintdto.CreateReq{
		Name:          "嵌套蓝图",
		Kind:          "page",
		DraftDocument: json.RawMessage(nestedDocument),
	})
	if err != nil {
		t.Fatalf("创建失败: %v", err)
	}

	got, err := svc.InitPageDocument(ctx, res.ID)
	if err != nil {
		t.Fatalf("InitPageDocument 失败: %v", err)
	}

	var page struct {
		Root []struct {
			ID       string `json:"id"`
			Type     string `json:"type"`
			Children []struct {
				ID   string `json:"id"`
				Type string `json:"type"`
			} `json:"children"`
		} `json:"root"`
	}
	if err := json.Unmarshal(got, &page); err != nil {
		t.Fatalf("返回 AST 解析失败: %v", err)
	}
	if len(page.Root) != 1 || len(page.Root[0].Children) != 1 {
		t.Fatalf("AST 结构不完整（应为 1 根 + 1 子）: %s", got)
	}

	gotIDs := []string{page.Root[0].ID, page.Root[0].Children[0].ID}
	for _, id := range gotIDs {
		if _, err := uuid.Parse(id); err != nil {
			t.Fatalf("node.ID 应为合法 UUID: %q", id)
		}
		if id == "c1" || id == "h1" {
			t.Fatalf("node.ID 不应保留原 ID: %q", id)
		}
	}
	if page.Root[0].ID == page.Root[0].Children[0].ID {
		t.Fatalf("复制后各 node.ID 应互不相同: %q", page.Root[0].ID)
	}
	if page.Root[0].Type != "core.container" || page.Root[0].Children[0].Type != "core.heading" {
		t.Fatalf("组件类型应原样保留: %s", got)
	}
}

func TestBlueprintRejectInvalidKind(t *testing.T) {
	svc, _ := newService(t)
	if svc == nil {
		return
	}
	ctx := context.Background()

	if _, err := svc.Create(ctx, &blueprintdto.CreateReq{
		Name:          "非法蓝图",
		Kind:          "gallery",
		DraftDocument: json.RawMessage(pageDocument),
	}); err == nil {
		t.Fatalf("非法 Kind 应拒绝")
	}
}

func TestBlueprintUpdateRejectsStaleExpectedVersion(t *testing.T) {
	svc, _ := newService(t)
	if svc == nil {
		return
	}
	ctx := context.Background()
	res, err := svc.Create(ctx, &blueprintdto.CreateReq{
		Name: "乐观锁蓝图", Kind: "article", DraftDocument: json.RawMessage(pageDocument),
	})
	if err != nil {
		t.Fatalf("创建失败: %v", err)
	}
	updated, err := svc.Update(ctx, &blueprintdto.UpdateReq{
		ID: res.ID, ExpectedVersion: res.DraftVersion, DraftDocument: json.RawMessage(nestedDocument),
	})
	if err != nil || updated.DraftVersion != 2 {
		t.Fatalf("版本匹配时应成功并递增: %+v err=%v", updated, err)
	}
	if _, err = svc.Update(ctx, &blueprintdto.UpdateReq{
		ID: res.ID, ExpectedVersion: 1, DraftDocument: json.RawMessage(pageDocument),
	}); err == nil {
		t.Fatal("过期 expectedVersion 应被拒绝")
	}
}

func TestBlueprintPrivateVersionsInheritScope(t *testing.T) {
	svc, db := newService(t)
	if svc == nil {
		return
	}
	ctx := context.Background()
	projectID := uuid.NewString()
	priv, err := svc.CreatePrivateFromPage(ctx, projectID, "私有蓝图", "page", json.RawMessage(pageDocument))
	if err != nil {
		t.Fatalf("创建私有蓝图失败: %v", err)
	}
	updated, err := svc.Update(ctx, &blueprintdto.UpdateReq{
		ID: priv.ID, ExpectedVersion: priv.DraftVersion, DraftDocument: json.RawMessage(nestedDocument),
	})
	if err != nil {
		t.Fatalf("更新私有蓝图失败: %v", err)
	}
	var v2 blueprintmodel.VersionEntity
	if err := db.Where("blueprint_id = ? AND version = ?", priv.ID, updated.DraftVersion).First(&v2).Error; err != nil {
		t.Fatalf("查询 v2 失败: %v", err)
	}
	if v2.Visibility != "private" || v2.ProjectID == nil || *v2.ProjectID != projectID {
		t.Fatalf("Update 新版本未继承私有作用域: visibility=%q project_id=%v", v2.Visibility, v2.ProjectID)
	}

	// 删除 v2 版本行以强制 Publish 重建该版本，验证 Publish 同样继承作用域。
	if err := db.Where("id = ?", v2.ID).Delete(&blueprintmodel.VersionEntity{}).Error; err != nil {
		t.Fatalf("删除 v2 失败: %v", err)
	}
	if _, err := svc.Publish(ctx, &blueprintdto.PublishReq{ID: priv.ID}); err != nil {
		t.Fatalf("Publish 私有蓝图失败: %v", err)
	}
	var republished blueprintmodel.VersionEntity
	if err := db.Where("blueprint_id = ? AND version = ?", priv.ID, updated.DraftVersion).First(&republished).Error; err != nil {
		t.Fatalf("查询重建版本失败: %v", err)
	}
	if republished.Visibility != "private" || republished.ProjectID == nil || *republished.ProjectID != projectID {
		t.Fatalf("Publish 新版本未继承私有作用域: visibility=%q project_id=%v", republished.Visibility, republished.ProjectID)
	}
}
