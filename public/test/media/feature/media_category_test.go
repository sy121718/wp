package feature

import (
	"context"
	"testing"
	"time"

	mediadto "go_wp/internal/module/media/dto"
	mediamodel "go_wp/internal/module/media/model"
	mediaservice "go_wp/internal/module/media/service"

	"go_wp/public/test/support"

	mediarender "go_wp/internal/module/media/render"
	"gorm.io/gorm"
)

func newMediaService(t *testing.T) (*gorm.DB, *mediaservice.Service) {
	t.Helper()
	db := support.NewMigratedPGTestDB(t)
	return db, mediaservice.NewService(db, mediarender.Renderer{})
}

func seedAttachment(t *testing.T, db *gorm.DB, categoryID *uint64, name, fileType, mime string) uint64 {
	t.Helper()
	now := time.Now()
	url := "/storage/test-" + name
	e := &mediamodel.AttachmentEntity{
		CategoryID:  categoryID,
		FileName:    name,
		FilePath:    "test/" + name,
		FileSize:    1024,
		FileType:    fileType,
		MimeType:    &mime,
		StorageType: "local",
		URL:         &url,
		Status:      1,
		CreateTime:  now,
	}
	if err := db.Create(e).Error; err != nil {
		t.Fatalf("插入附件失败: %v", err)
	}
	return e.ID
}

func TestMediaCategoryTreeCRUD(t *testing.T) {
	db, svc := newMediaService(t)
	ctx := context.Background()

	root, err := svc.CreateCategory(ctx, &mediadto.CategoryCreateReq{CategoryName: "品牌素材"})
	if err != nil {
		t.Fatalf("创建顶级分类失败: %v", err)
	}
	child, err := svc.CreateCategory(ctx, &mediadto.CategoryCreateReq{ParentID: root.ID, CategoryName: "Logo"})
	if err != nil {
		t.Fatalf("创建子分类失败: %v", err)
	}

	if _, err = svc.CreateCategory(ctx, &mediadto.CategoryCreateReq{ParentID: root.ID, CategoryName: "  Logo "}); err == nil {
		t.Fatalf("同级重名应被拒绝")
	}

	parent := child.ID
	if err = svc.UpdateCategory(ctx, &mediadto.CategoryUpdateReq{ID: root.ID, ParentID: &parent}); err == nil {
		t.Fatalf("移动到自己的子分类下应被拒绝")
	}

	name := "品牌 Logo"
	if err = svc.UpdateCategory(ctx, &mediadto.CategoryUpdateReq{ID: child.ID, CategoryName: &name}); err != nil {
		t.Fatalf("改名称失败: %v", err)
	}

	if err = svc.DeleteCategory(ctx, &mediadto.CategoryDeleteReq{ID: root.ID}); err == nil {
		t.Fatalf("有子级的分类删除应被拒绝")
	}

	if err = svc.DeleteCategory(ctx, &mediadto.CategoryDeleteReq{ID: child.ID}); err != nil {
		t.Fatalf("删除叶子分类失败: %v", err)
	}
	tree, err := svc.CategoryTree(ctx)
	if err != nil || len(tree) != 1 || len(tree[0].Children) != 0 {
		t.Fatalf("分类树应只剩根节点: %+v err=%v", tree, err)
	}
	_ = db
}

func TestMediaCategoryDeleteDetachesAttachments(t *testing.T) {
	db, svc := newMediaService(t)
	ctx := context.Background()
	root, _ := svc.CreateCategory(ctx, &mediadto.CategoryCreateReq{CategoryName: "素材"})

	cid := root.ID
	seedAttachment(t, db, &cid, "a.png", "image", "image/png")
	seedAttachment(t, db, &cid, "b.png", "image", "image/png")

	if err := svc.DeleteCategory(ctx, &mediadto.CategoryDeleteReq{ID: root.ID}); err != nil {
		t.Fatalf("删除分类失败: %v", err)
	}
	resp, err := svc.List(ctx, &mediadto.ListReq{Page: 1, Limit: 20})
	if err != nil {
		t.Fatalf("列表查询失败: %v", err)
	}
	if resp.Total != 2 {
		t.Fatalf("附件应保留且移入未分类: total=%d", resp.Total)
	}
	for _, item := range resp.List {
		if item.CategoryID != nil && *item.CategoryID != 0 {
			t.Fatalf("附件分类应被清空: %+v", item)
		}
	}
}

func TestMediaListFilters(t *testing.T) {
	db, svc := newMediaService(t)
	ctx := context.Background()
	root, _ := svc.CreateCategory(ctx, &mediadto.CategoryCreateReq{CategoryName: "产品图"})
	cid := root.ID
	seedAttachment(t, db, &cid, "product.png", "image", "image/png")
	seedAttachment(t, db, &cid, "video.mp4", "video", "video/mp4")
	seedAttachment(t, db, nil, "doc.pdf", "document", "application/pdf")

	byCat, err := svc.List(ctx, &mediadto.ListReq{Page: 1, Limit: 20, CategoryID: &cid})
	if err != nil || byCat.Total != 2 {
		t.Fatalf("按分类筛选应命中 2 项: total=%d err=%v", byCat.Total, err)
	}

	last, err := svc.List(ctx, &mediadto.ListReq{Page: 99, Limit: 1, CategoryID: &cid})
	if err != nil || last.Total != 2 || last.Page != 2 || len(last.List) != 1 || last.List[0].ID != byCat.List[1].ID || last.Pagination.Start != 2 || last.Pagination.End != 2 || last.Pagination.PrevPage != 1 || last.Pagination.HasNext {
		t.Fatalf("越界分页未返回筛选后的末页与目标：%+v err=%v", last, err)
	}
	byType, err := svc.List(ctx, &mediadto.ListReq{Page: 1, Limit: 20, FileType: "video"})
	if err != nil || byType.Total != 1 {
		t.Fatalf("按类型筛选应命中 1 项: total=%d err=%v", byType.Total, err)
	}

	bySearch, err := svc.List(ctx, &mediadto.ListReq{Page: 1, Limit: 20, Search: "product"})
	if err != nil || bySearch.Total != 1 {
		t.Fatalf("按名称搜索应命中 1 项: total=%d err=%v", bySearch.Total, err)
	}

	both, err := svc.List(ctx, &mediadto.ListReq{Page: 1, Limit: 20, CategoryID: &cid, FileType: "image"})
	if err != nil || both.Total != 1 {
		t.Fatalf("组合筛选应命中 1 项: total=%d err=%v", both.Total, err)
	}
}

func TestMediaUpdateAttachmentMeta(t *testing.T) {
	db, svc := newMediaService(t)
	ctx := context.Background()
	root, _ := svc.CreateCategory(ctx, &mediadto.CategoryCreateReq{CategoryName: "素材"})
	id := seedAttachment(t, db, nil, "x.png", "image", "image/png")

	cid := root.ID
	alt, title, desc := "替代文本", "标题", "说明"
	if err := svc.UpdateAttachment(ctx, &mediadto.AttachmentUpdateReq{
		ID: id, CategoryID: &cid, Alt: &alt, Title: &title, Description: &desc,
	}); err != nil {
		t.Fatalf("更新附件失败: %v", err)
	}
	resp, err := svc.Detail(ctx, &mediadto.DetailReq{ID: id})
	if err != nil {
		t.Fatalf("详情查询失败: %v", err)
	}
	if resp.CategoryID == nil || *resp.CategoryID != cid {
		t.Fatalf("分类未更新: %+v", resp.CategoryID)
	}
	if resp.ExtraInfo == "" {
		t.Fatalf("ExtraInfo 应写入 alt/title/description")
	}

	zero := uint64(0)
	if err := svc.UpdateAttachment(ctx, &mediadto.AttachmentUpdateReq{ID: id, CategoryID: &zero}); err != nil {
		t.Fatalf("移入未分类失败: %v", err)
	}
	resp2, _ := svc.Detail(ctx, &mediadto.DetailReq{ID: id})
	if resp2.CategoryID != nil {
		t.Fatalf("移入未分类后 CategoryID 应为空: %+v", resp2.CategoryID)
	}
}
