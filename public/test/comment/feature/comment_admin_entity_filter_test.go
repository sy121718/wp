package commentfeature

import (
	"context"
	"testing"

	commentdto "go_wp/internal/module/comment/dto"
)

// TestAdminListFiltersByExactEntity：文章列表的「评论」入口按 entityId 深链进来，
// 审核页必须只显示那一条实体的评论，而不是把整类对象的评论一起端上来。
func TestAdminListFiltersByExactEntity(t *testing.T) {
	svc, _ := setupCommentService(t)
	ctx := context.Background()

	target := submitAndApprove(t, svc, "article", "post-target", "目标文章的评论", 61)
	other := submitAndApprove(t, svc, "article", "post-other", "另一篇文章的评论", 61)
	product := submitAndApprove(t, svc, "product", "post-target", "同 id 但不同对象类型", 61)

	res, err := svc.AdminList(ctx, &commentdto.AdminListReq{
		ProjectID: testProjectID, EntityType: "article", EntityID: "post-target", Page: 1, PageSize: 20,
	})
	if err != nil {
		t.Fatalf("按实体筛选失败: %v", err)
	}
	if res.Total != 1 || len(res.Items) != 1 {
		t.Fatalf("只应命中目标文章的一条评论: total=%d items=%d", res.Total, len(res.Items))
	}
	got := res.Items[0].ID
	if got != target || got == other || got == product {
		t.Fatalf("命中的评论不对: got=%d want=%d (other=%d product=%d)", got, target, other, product)
	}

	// 不传 entityId 时仍是整类对象：筛选是收窄，不是默认过滤。
	all, err := svc.AdminList(ctx, &commentdto.AdminListReq{ProjectID: testProjectID, EntityType: "article", Page: 1, PageSize: 20})
	if err != nil {
		t.Fatalf("不带实体筛选失败: %v", err)
	}
	if all.Total != 2 {
		t.Fatalf("文章类应命中两条: total=%d", all.Total)
	}
}
