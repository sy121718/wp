package productservice_test

import (
	"context"
	"sync"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"

	productservice "go_wp/internal/module/product/service"
	projectcontract "go_wp/internal/module/project/contract"
	projectdto "go_wp/internal/module/project/dto"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/l10n"
	"go_wp/pkg/publish"
	"go_wp/public/test/support"
)

type countingStore struct {
	mu        sync.Mutex
	calls     int
	snapshots int
}

func (c *countingStore) SnapshotFor(_ context.Context, _ string, _ []l10n.EntityRef, _ []string) (*publish.L10nSnapshot, error) {
	c.mu.Lock()
	c.snapshots++
	c.mu.Unlock()
	return nil, nil
}

func (c *countingStore) TranslateSources(ctx context.Context, projectID, lang string, items []l10n.SourceTranslation) (map[l10n.SourceTranslation]string, error) {
	c.mu.Lock()
	c.calls++
	c.mu.Unlock()
	return map[l10n.SourceTranslation]string{}, nil
}

var _ l10n.SourceTranslator = (*countingStore)(nil)

func TestCollectionRelatedTranslationQueryCountDoesNotGrowWithProducts(t *testing.T) {
	counts := map[int]int{}
	for _, n := range []int{2, 8} {
		db := support.NewMigratedPGTestDB(t)
		projectID := uuid.NewString()
		support.SeedProjectRow(t, db, projectID, "N 查询")

		brandID, catID, tagID := uuid.NewString(), uuid.NewString(), uuid.NewString()
		if err := db.Exec(`INSERT INTO product_brands (id, project_id, name, slug, sort, create_time, update_time)
			VALUES (?, ?, '品牌甲', 'brand-a', 1, now(), now())`, brandID, projectID).Error; err != nil {
			t.Fatalf("造品牌失败：%v", err)
		}
		if err := db.Exec(`INSERT INTO product_categories (id, project_id, name, slug, sort, create_time, update_time)
			VALUES (?, ?, '分类甲', 'cat-a', 1, now(), now())`, catID, projectID).Error; err != nil {
			t.Fatalf("造分类失败：%v", err)
		}
		if err := db.Exec(`INSERT INTO product_tags (id, project_id, name, slug, kind, rule_type, sort, create_time, update_time)
			VALUES (?, ?, '标签甲', 'tag-a', 'manual', '', 1, now(), now())`, tagID, projectID).Error; err != nil {
			t.Fatalf("造标签失败：%v", err)
		}
		for i := 0; i < n; i++ {
			if err := db.Exec(`INSERT INTO products
				(id, project_id, name, slug, sku_code, status, sort,
				 category_ids, primary_category_id, brand_id, tag_ids, create_time, update_time)
				VALUES (?, ?, ?, ?, ?, 'published', ?, ?::jsonb, ?, ?, ?::jsonb, now(), now())`,
				uuid.NewString(), projectID, "商品"+uuid.NewString()[:4], "p-"+uuid.NewString()[:8],
				"SKU-"+uuid.NewString()[:8], i+1,
				`["`+catID+`"]`, catID, brandID, `["`+tagID+`"]`).Error; err != nil {
				t.Fatalf("造商品失败：%v", err)
			}
		}

		store := &countingStore{}
		svc := productservice.NewService(db, nqueryProjectStub{projectID: projectID}, stubMasterDataChanges{}, store)

		ctx := core.WithBuildLang(core.WithBuildProjectID(context.Background(), projectID), "en-US")
		if _, err := svc.ResolveCollection(ctx, "content:product", nil); err != nil {
			t.Fatalf("取数失败：%v", err)
		}
		counts[n] = store.calls
		if store.snapshots != 1 {
			t.Fatalf("%d 件商品应合并为一次快照查询，实际 %d 次", n, store.snapshots)
		}
	}

	t.Logf("查询次数：2 个商品 %d 次，8 个商品 %d 次", counts[2], counts[8])

	if counts[8] > counts[2]*2 {
		t.Fatalf("商品 2 个时查询 %d 次、8 个时 %d 次 —— 关联翻译仍随商品数线性增长（N×C）。\n"+
			"应当整页只算一遍实体译文，商品数增加不该带来新的实体查询",
			counts[2], counts[8])
	}
}

type nqueryProjectStub struct {
	projectcontract.ProjectService
	projectID string
}

func (s nqueryProjectStub) List(context.Context) ([]projectdto.ProjectResp, error) {
	return []projectdto.ProjectResp{{ID: s.projectID}}, nil
}

func (s nqueryProjectStub) ResolveProjectID(context.Context, string) (string, error) {
	return s.projectID, nil
}

// Detail 只服务 URL 规则回退：本用例只数查询次数，工程详情一律当作缺失，
// 让集合项走默认路径模式；不回 nil 接口是硬要求，否则 URLPatternsOf 会打在 nil 上。
func (s nqueryProjectStub) Detail(context.Context, *projectcontract.DetailReq) (*projectdto.ProjectResp, error) {
	return nil, gorm.ErrRecordNotFound
}
