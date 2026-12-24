package feature

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	masterdataservice "go_wp/internal/module/masterdata/service"
	presentationdto "go_wp/internal/module/presentation/dto"
	productdto "go_wp/internal/module/product/dto"
	producthttp "go_wp/internal/module/product/inbound/http"
	productservice "go_wp/internal/module/product/service"
	"go_wp/internal/templates"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

func (f *detailFixture) withPublishAttemptPort() {
	f.products.Link(productservice.ProductLinkDeps{Presentations: f.pres})
}

func TestPublishAttemptsRecordsEveryPublish(t *testing.T) {
	f := newDetailFixture(t)
	if f == nil {
		return
	}
	f.withPublishAttemptPort()
	ctx := context.Background()

	productID := f.createProduct(t, "留痕商品", "attempt-live", "发布两次", 39, 49)
	f.publish(t, productID, "/products/attempt-live")

	first, err := f.products.ProductPublishAttempts(ctx, &productdto.PublishAttemptListReq{ProjectID: f.projectID, ProductID: productID})
	if err != nil {
		t.Fatalf("读发布历史失败: %v", err)
	}
	if !first.Ready {
		t.Fatal("端口已装配，Ready 应为 true")
	}
	if first.Total != 1 || len(first.Rows) != 1 {
		t.Fatalf("建实例应自动留一行（全记的前提），实际 total=%d rows=%d", first.Total, len(first.Rows))
	}
	row := first.Rows[0]
	if row.Outcome != "success" {
		t.Fatalf("首次发布应记成功: %+v", row)
	}
	if row.Trigger != "create" {
		t.Fatalf("建实例触发的发布应记 create: %+v", row)
	}
	if row.CreatedAt.TimeOrZero().IsZero() {
		t.Fatalf("必须返回原始发布时刻，由前端格式化: %+v", row)
	}
	if row.ArtifactVersion == 0 || row.ArtifactHash == "" {
		t.Fatalf("成功的尝试要指向产物版本与 hash: %+v", row)
	}

	if _, err := f.pres.UpdateURL(ctx, &presentationdto.UpdateURLReq{
		ProjectID: f.projectID, EntityType: "product", EntityID: productID, NewPath: "/products/attempt-live-2",
	}); err != nil {
		t.Fatalf("改 URL 失败: %v", err)
	}
	list, err := f.products.ProductPublishAttempts(ctx, &productdto.PublishAttemptListReq{ProjectID: f.projectID, ProductID: productID})
	if err != nil {
		t.Fatalf("读发布历史失败: %v", err)
	}
	if list.Total != 2 || len(list.Rows) != 2 {
		t.Fatalf("第二次发布后应有 2 行，实际 total=%d rows=%d", list.Total, len(list.Rows))
	}
	if list.Rows[0].ID <= list.Rows[1].ID {
		t.Fatalf("新行必须排在前面（倒序）: %+v", list.Rows)
	}
	if list.Rows[0].Trigger != "update_url" {
		t.Fatalf("改 URL 触发的发布应记 update_url: %+v", list.Rows[0])
	}
}

func TestPublishAttemptsPagingIsCumulativeAndStable(t *testing.T) {
	f := newDetailFixture(t)
	if f == nil {
		return
	}
	f.withPublishAttemptPort()
	ctx := context.Background()

	productID := f.createProduct(t, "分页商品", "attempt-page", "发四次", 19, 19)
	f.publish(t, productID, "/products/attempt-page")
	for i, p := range []string{"/products/attempt-page-b", "/products/attempt-page-c", "/products/attempt-page-d"} {
		if _, err := f.pres.UpdateURL(ctx, &presentationdto.UpdateURLReq{
			ProjectID: f.projectID, EntityType: "product", EntityID: productID, NewPath: p,
		}); err != nil {
			t.Fatalf("第 %d 次改 URL 失败: %v", i+2, err)
		}
	}

	p1, err := f.products.ProductPublishAttempts(ctx, &productdto.PublishAttemptListReq{
		ProjectID: f.projectID, ProductID: productID, Page: 1, Size: 2,
	})
	if err != nil {
		t.Fatalf("读第 1 页失败: %v", err)
	}
	if len(p1.Rows) != 2 || !p1.HasMore || p1.Total != 4 {
		t.Fatalf("size=2 的第 1 页应给 2 行且还有更多（total=4）: rows=%d hasMore=%v total=%d",
			len(p1.Rows), p1.HasMore, p1.Total)
	}

	p2, err := f.products.ProductPublishAttempts(ctx, &productdto.PublishAttemptListReq{
		ProjectID: f.projectID, ProductID: productID, Page: 2, Size: 2,
	})
	if err != nil {
		t.Fatalf("读第 2 页失败: %v", err)
	}
	if len(p2.Rows) != 2 || p2.HasMore || p2.Total != 4 {
		t.Fatalf("第 2 页应仅返回当页 2 条且没有更多（total=4）: rows=%d hasMore=%v total=%d",
			len(p2.Rows), p2.HasMore, p2.Total)
	}

	seen := map[int64]bool{}
	combined := append(append([]productdto.PublishAttemptRowResp{}, p1.Rows...), p2.Rows...)
	for i, row := range combined {
		if seen[row.ID] {
			t.Fatalf("两页之间存在重复行 id=%d", row.ID)
		}
		seen[row.ID] = true
		if i > 0 {
			prev := combined[i-1]
			curTime, prevTime := time.Time(row.CreatedAt), time.Time(prev.CreatedAt)
			if curTime.After(prevTime) || (curTime.Equal(prevTime) && row.ID >= prev.ID) {
				t.Fatalf("稳定倒序被破坏: prev=(%v,%d) cur=(%v,%d)", prevTime, prev.ID, curTime, row.ID)
			}
		}
	}
	if len(seen) != 4 {
		t.Fatalf("两页合并应合计 4 条不重不漏，实际 %d", len(seen))
	}

	p3, err := f.products.ProductPublishAttempts(ctx, &productdto.PublishAttemptListReq{
		ProjectID: f.projectID, ProductID: productID, Page: 3, Size: 2,
	})
	if err != nil {
		t.Fatalf("读第 3 页失败: %v", err)
	}
	if len(p3.Rows) != 0 || p3.HasMore || p3.Total != 4 {
		t.Fatalf("末页之后应返回空且 HasMore=false（total=4）: rows=%d hasMore=%v total=%d",
			len(p3.Rows), p3.HasMore, p3.Total)
	}

	// 同时间戳下的稳定顺序校验：把 4 条记录更新为同一 create_time，按 id DESC 切页仍无交集。
	sameTime := time.Time(combined[0].CreatedAt)
	if err := f.db.Table("presentation_publish_attempts").
		Where("id IN ?", []int64{combined[0].ID, combined[1].ID, combined[2].ID, combined[3].ID}).
		Update("create_time", sameTime).Error; err != nil {
		t.Fatalf("设置同时间戳失败: %v", err)
	}
	s1, err := f.products.ProductPublishAttempts(ctx, &productdto.PublishAttemptListReq{
		ProjectID: f.projectID, ProductID: productID, Page: 1, Size: 2,
	})
	if err != nil {
		t.Fatalf("同时间戳读第 1 页失败: %v", err)
	}
	s2, err := f.products.ProductPublishAttempts(ctx, &productdto.PublishAttemptListReq{
		ProjectID: f.projectID, ProductID: productID, Page: 2, Size: 2,
	})
	if err != nil {
		t.Fatalf("同时间戳读第 2 页失败: %v", err)
	}
	if len(s1.Rows) != 2 || len(s2.Rows) != 2 || !s1.HasMore || s2.HasMore || s1.Total != 4 || s2.Total != 4 {
		t.Fatalf("同时间戳分页口径异常: p1=(%d,%v,%d) p2=(%d,%v,%d)",
			len(s1.Rows), s1.HasMore, s1.Total, len(s2.Rows), s2.HasMore, s2.Total)
	}
	sAll := append(append([]productdto.PublishAttemptRowResp{}, s1.Rows...), s2.Rows...)
	for i := 1; i < len(sAll); i++ {
		if sAll[i].ID >= sAll[i-1].ID {
			t.Fatalf("同时间戳应按 id 严格倒序: %+v", sAll)
		}
	}

	// 真实片段模板渲染：第 1 页 2 行 + outerHTML 替换按钮（page=2）；第 2 页 2 行且无加载更多。
	engine := web.New(nil)
	engine.SetRenderer(templates.NewJetHTMLRender(attrTemplateRoot(), true))
	pageview.InstallOnRouter(engine)
	h := producthttp.NewProductHandle(producthttp.ProductHandleDeps{Service: f.products, Reader: f.products})
	engine.Group("").Scene("product").Fragment().GET("/api/product/publish-attempts", h.ProductPublishAttempts)

	rec1 := httptest.NewRecorder()
	engine.ServeHTTP(rec1, httptest.NewRequest(http.MethodGet,
		"/api/product/publish-attempts?project="+f.projectID+"&productId="+productID+"&page=1&size=2", nil))
	if rec1.Code != http.StatusOK {
		t.Fatalf("第 1 页片段状态异常: %d %s", rec1.Code, rec1.Body.String())
	}
	body1 := rec1.Body.String()
	if got := strings.Count(body1, "data-row"); got != 2 {
		t.Fatalf("第 1 页应渲染 2 行 data-row，实际 %d", got)
	}
	if !strings.Contains(body1, `data-read-target="this"`) || !strings.Contains(body1, `data-read-swap="outerHTML"`) || !strings.Contains(body1, "page=2") {
		t.Fatalf("第 1 页缺少 outerHTML 累计加载按钮: %s", body1)
	}

	rec2 := httptest.NewRecorder()
	engine.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet,
		"/api/product/publish-attempts?project="+f.projectID+"&productId="+productID+"&page=2&size=2", nil))
	if rec2.Code != http.StatusOK {
		t.Fatalf("第 2 页片段状态异常: %d %s", rec2.Code, rec2.Body.String())
	}
	body2 := rec2.Body.String()
	if got := strings.Count(body2, "data-row"); got != 2 {
		t.Fatalf("第 2 页应渲染 2 行 data-row，实际 %d", got)
	}
	if strings.Contains(body2, "data-read-src=") {
		t.Fatalf("末页不应再渲染加载更多按钮: %s", body2)
	}

	again, err := f.products.ProductPublishAttempts(ctx, &productdto.PublishAttemptListReq{
		ProjectID: f.projectID, ProductID: productID, Page: 1, Size: 2,
	})
	if err != nil {
		t.Fatalf("重读第 1 页失败: %v", err)
	}
	for i := 0; i < 2; i++ {
		if again.Rows[i].ID != s1.Rows[i].ID {
			t.Fatalf("重复请求同一页不该得到不同的行：%d != %d", again.Rows[i].ID, s1.Rows[i].ID)
		}
	}
}

func TestPublishAttemptsNotWired(t *testing.T) {
	f := newDetailFixture(t)
	if f == nil {
		return
	}
	productID := f.createProduct(t, "未接线商品", "attempt-nowire", "没接端口", 9, 9)
	unwired := productservice.NewService(f.db, f.projects, masterdataservice.NewService(f.db, f.projects), nil)
	res, err := unwired.ProductPublishAttempts(context.Background(),
		&productdto.PublishAttemptListReq{ProjectID: f.projectID, ProductID: productID})
	if err != nil {
		t.Fatalf("未装配档不该报错（那是部署侧提示）: %v", err)
	}
	if res.Ready {
		t.Fatal("没接端口时 Ready 必须是 false")
	}
	if len(res.Rows) != 0 {
		t.Fatalf("未装配时不该伪造行: %+v", res.Rows)
	}
}
