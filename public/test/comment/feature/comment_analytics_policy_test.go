package commentfeature

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"

	commentcontract "go_wp/internal/module/comment/contract"
	commentdto "go_wp/internal/module/comment/dto"
	commentenums "go_wp/internal/module/comment/enums"
	commenthttp "go_wp/internal/module/comment/inbound/http"
	commentservice "go_wp/internal/module/comment/service"
	contentdto "go_wp/internal/module/content/dto"
	contentservice "go_wp/internal/module/content/service"
	masterdatacontract "go_wp/internal/module/masterdata/contract"
	productdto "go_wp/internal/module/product/dto"
	productmodel "go_wp/internal/module/product/model"
	productservice "go_wp/internal/module/product/service"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	usermodel "go_wp/internal/module/user/model"
	userservice "go_wp/internal/module/user/service"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/web"
	"go_wp/public/test/support"
)

type noopMasterData struct {
	masterdatacontract.MasterDataService
}

func (noopMasterData) RecordChanges(context.Context, []*masterdatacontract.ChangeInput) error {
	return nil
}

func (noopMasterData) RecordChangesTx(context.Context, *gorm.DB, []*masterdatacontract.ChangeInput) error {
	return nil
}

type staticPurchaseChecker struct {
	bought map[uint64]bool
}

func (s *staticPurchaseChecker) HasPurchasedProduct(_ context.Context, _ string, userID uint64, _ string) (bool, error) {
	return s.bought[userID], nil
}

func TestCommentSettingsSwitchRatingSyncAndAnalyticsExport(t *testing.T) {
	ctx := context.Background()
	db := support.NewMigratedPGTestDB(t)

	// 1. 建立真实工程、商品、两名用户，装配商品/文章/用户/评论全链路。
	projSvc := projectservice.NewService(db)
	proj, err := projSvc.Create(ctx, &projectdto.CreateReq{
		Name: "Comment Analytics Shop",
	})
	if err != nil {
		t.Fatalf("创建工程失败: %v", err)
	}
	projectID := proj.ID

	prodSvc := productservice.NewService(db, projSvc, noopMasterData{}, nil)
	prodSvc.Link(productservice.ProductLinkDeps{
		PurchaseChecker: &staticPurchaseChecker{bought: map[uint64]bool{101: true, 102: true}},
	})
	contentSvc := contentservice.NewService(db, nil, nil)
	contentSvc.Link(contentservice.ContentLinkDeps{ModuleSettings: projSvc})
	userSvc := userservice.NewService(db, nil, "TestShop")

	u1 := &usermodel.UserEntity{ID: 101, Username: "alice_shopper", Email: "alice@example.com", Password: "x", Status: 1}
	u2 := &usermodel.UserEntity{ID: 102, Username: "张三丰", Email: "zhang@example.com", Password: "x", Status: 1}
	if err := db.Create(u1).Error; err != nil {
		t.Fatalf("创建测试用户 u1 失败: %v", err)
	}
	if err := db.Create(u2).Error; err != nil {
		t.Fatalf("创建测试用户 u2 失败: %v", err)
	}

	prod, err := prodSvc.Create(ctx, &productdto.CreateReq{
		ProjectID: projectID,
		Name:      "旗舰咖啡机",
		Slug:      "flagship-espresso",
	})
	if err != nil {
		t.Fatalf("创建测试商品失败: %v", err)
	}
	productID := prod.ID

	policy := commentcontract.NewCompositePolicy(prodSvc, contentSvc)
	cmtSvc := commentservice.NewService(db, commentTypes(), policy)
	cmtSvc.Link(commentservice.CommentLinkDeps{
		ReviewHook: prodSvc,
		Authors:    userSvc,
	})

	// 2. 验证商品与文章开关关闭后：ListApproved 返回 commentsEnabled=false，Submit 拒绝并报 ErrCmtClosed。
	if err := prodSvc.SaveProductSettings(ctx, projectID, &productdto.ProductSettingsResp{
		CatalogPageSize:      24,
		DefaultProductStatus: "draft",
		DefaultBundleLayout:  "list",
		AllowComments:        false,
	}, "1", "admin"); err != nil {
		t.Fatalf("关闭商品评论失败: %v", err)
	}
	closedProdList, err := cmtSvc.ListApproved(ctx, &commentdto.ListReq{
		ProjectID: projectID, EntityType: "product", EntityID: productID,
	})
	if err != nil {
		t.Fatalf("ListApproved 失败: %v", err)
	}
	if closedProdList.CommentsEnabled {
		t.Fatalf("关闭商品评论后 CommentsEnabled 必须为 false: %+v", closedProdList)
	}
	if _, err := cmtSvc.Submit(ctx, &commentdto.SubmitReq{
		ProjectID: projectID, EntityType: "product", EntityID: productID, UserID: 101, Body: "关掉后不能发",
	}); err == nil || err.Error() != commentenums.ErrCommentsClosed {
		t.Fatalf("关闭商品评论后提交应返回 %s，实际 %v", commentenums.ErrCommentsClosed, err)
	}

	if err := contentSvc.SaveContentSettings(ctx, projectID, &contentdto.ContentSettingsResp{
		ArticlePageSize: 20,
		AllowComments:   false,
	}, "1", "admin"); err != nil {
		t.Fatalf("关闭文章评论失败: %v", err)
	}
	closedArtList, err := cmtSvc.ListApproved(ctx, &commentdto.ListReq{
		ProjectID: projectID, EntityType: "article", EntityID: "post-1",
	})
	if err != nil || closedArtList.CommentsEnabled {
		t.Fatalf("关闭文章评论后 CommentsEnabled 必须为 false: %+v err=%v", closedArtList, err)
	}
	if _, err := cmtSvc.Submit(ctx, &commentdto.SubmitReq{
		ProjectID: projectID, EntityType: "article", EntityID: "post-1", UserID: 101, Body: "文章关评不能发",
	}); err == nil || err.Error() != commentenums.ErrCommentsClosed {
		t.Fatalf("关闭文章评论后提交应返回 %s，实际 %v", commentenums.ErrCommentsClosed, err)
	}

	// 重新开启商品与文章评论。
	if err := prodSvc.SaveProductSettings(ctx, projectID, &productdto.ProductSettingsResp{
		CatalogPageSize:      24,
		DefaultProductStatus: "draft",
		DefaultBundleLayout:  "list",
		AllowComments:        true,
	}, "1", "admin"); err != nil {
		t.Fatalf("重新开启商品评论失败: %v", err)
	}
	if err := contentSvc.SaveContentSettings(ctx, projectID, &contentdto.ContentSettingsResp{
		ArticlePageSize: 20,
		AllowComments:   true,
	}, "1", "admin"); err != nil {
		t.Fatalf("重新开启文章评论失败: %v", err)
	}

	// 3. 评分校验 + 提交带星级、语言区、已购认证的评论。
	badRating := 6
	if _, err := cmtSvc.Submit(ctx, &commentdto.SubmitReq{
		ProjectID: projectID, EntityType: "product", EntityID: productID, UserID: 101,
		Body: "越界评分", Rating: &badRating,
	}); err == nil || err.Error() != commentenums.ErrRatingInvalid {
		t.Fatalf("越界评分应返回 %s，实际 %v", commentenums.ErrRatingInvalid, err)
	}

	r5 := 5
	c1, err := cmtSvc.Submit(ctx, &commentdto.SubmitReq{
		ProjectID: projectID, EntityType: "product", EntityID: productID, UserID: 101,
		Body: "萃取很稳，奶泡绵密", Rating: &r5, Locale: "zh-CN",
	})
	if err != nil {
		t.Fatalf("提交 5 星商品评论失败: %v", err)
	}
	r3 := 3
	c2, err := cmtSvc.Submit(ctx, &commentdto.SubmitReq{
		ProjectID: projectID, EntityType: "product", EntityID: productID, UserID: 102,
		Body: "Good machine, slightly noisy", Rating: &r3, Locale: "en-US",
	})
	if err != nil {
		t.Fatalf("提交 3 星商品评论失败: %v", err)
	}
	// 未过审父评论即使带评分也必须先返回 ErrParentInvalid，避免探测未过审 commentId。
	if _, err := cmtSvc.Submit(ctx, &commentdto.SubmitReq{
		ProjectID: projectID, EntityType: "product", EntityID: productID, UserID: 102,
		ParentID: c1.ID, Body: "赞同", Rating: &r5,
	}); err == nil || err.Error() != commentenums.ErrParentInvalid {
		t.Fatalf("回复未过审评论应先返回 %s，实际 %v", commentenums.ErrParentInvalid, err)
	}

	// 4. 审核通过两条评论：应同步写入 product_ratings，公开列表含 ratingSummary、verifiedPurchase 与脱敏 authorName。
	if _, err := cmtSvc.Review(ctx, &commentdto.ReviewReq{
		ProjectID: projectID, IDs: []int64{c1.ID, c2.ID}, Status: commentenums.StatusApproved, ReviewerID: 9,
	}); err != nil {
		t.Fatalf("审核通过失败: %v", err)
	}
	// 父评论已过审后，回复带评分必须返回 ErrRatingInvalid。
	if _, err := cmtSvc.Submit(ctx, &commentdto.SubmitReq{
		ProjectID: projectID, EntityType: "product", EntityID: productID, UserID: 102,
		ParentID: c1.ID, Body: "赞同", Rating: &r5,
	}); err == nil || err.Error() != commentenums.ErrRatingInvalid {
		t.Fatalf("回复带评分应返回 %s，实际 %v", commentenums.ErrRatingInvalid, err)
	}

	var syncedCount int64
	if err := db.Model(&productmodel.ProductRatingEntity{}).
		Where("product_id = ? AND source = ?", productID, "comment").
		Count(&syncedCount).Error; err != nil {
		t.Fatalf("查询 product_ratings 失败: %v", err)
	}
	if syncedCount != 2 {
		t.Fatalf("审核通过 2 条评分评论应同步写入 2 条 product_ratings，实际 %d", syncedCount)
	}

	pubList, err := cmtSvc.ListApproved(ctx, &commentdto.ListReq{
		ProjectID: projectID, EntityType: "product", EntityID: productID,
	})
	if err != nil {
		t.Fatalf("ListApproved 失败: %v", err)
	}
	if !pubList.CommentsEnabled || pubList.Total != 2 || len(pubList.Items) != 2 {
		t.Fatalf("公开评论列表状态异常: %+v", pubList)
	}
	if pubList.RatingSummary == nil || pubList.RatingSummary.Total != 2 || pubList.RatingSummary.Average != 4.0 {
		t.Fatalf("实时评分汇总异常: %+v", pubList.RatingSummary)
	}
	for _, it := range pubList.Items {
		if !it.VerifiedPurchase {
			t.Fatalf("已购买家评论应标记 VerifiedPurchase=true: %+v", it)
		}
		if it.AuthorName == "" || strings.Contains(it.AuthorName, "@") || it.AuthorName == "alice_shopper" || it.AuthorName == "张三丰" {
			t.Fatalf("公开 authorName 应脱敏且不泄露原文/邮箱: %+v", it)
		}
	}

	// 5. 驳回 3 星评论：对应的 product_ratings 应自动撤销，评分汇总即时回到 5.0 / 1 条。
	if _, err := cmtSvc.Review(ctx, &commentdto.ReviewReq{
		ProjectID: projectID, IDs: []int64{c2.ID}, Status: commentenums.StatusRejected, ReviewerID: 9,
	}); err != nil {
		t.Fatalf("驳回评论失败: %v", err)
	}
	if err := db.Model(&productmodel.ProductRatingEntity{}).
		Where("product_id = ? AND source = ?", productID, "comment").
		Count(&syncedCount).Error; err != nil {
		t.Fatalf("查询撤销后的 product_ratings 失败: %v", err)
	}
	if syncedCount != 1 {
		t.Fatalf("驳回后应只剩 1 条同步评分，实际 %d", syncedCount)
	}
	afterReject, err := cmtSvc.ListApproved(ctx, &commentdto.ListReq{
		ProjectID: projectID, EntityType: "product", EntityID: productID,
	})
	if err != nil || afterReject.RatingSummary == nil || afterReject.RatingSummary.Total != 1 || afterReject.RatingSummary.Average != 5.0 {
		t.Fatalf("驳回后评分汇总未更新: %+v err=%v", afterReject, err)
	}

	// 6. 验证后台数据分析导出端点（JSON / CSV / XLSX）。
	router := web.New(nil)
	handler := commenthttp.NewHandle(cmtSvc, projSvc, nil)
	router.Group("").Scene("comment").GET("/admin/comments/export", handler.CommentsExport)

	// 6a. JSON 导出
	recJSON := httptest.NewRecorder()
	reqJSON := httptest.NewRequest(http.MethodGet,
		fmt.Sprintf("/admin/comments/export?project=%s&format=json&fields=id,entityType,rating,verifiedPurchase,locale,authorName,body", projectID), nil)
	router.ServeHTTP(recJSON, reqJSON)
	if recJSON.Code != http.StatusOK {
		t.Fatalf("JSON 导出失败 status=%d body=%s", recJSON.Code, recJSON.Body.String())
	}
	var exported []map[string]any
	if err := json.Unmarshal(recJSON.Body.Bytes(), &exported); err != nil {
		t.Fatalf("JSON 导出解析失败: %v", err)
	}
	if len(exported) != 2 {
		t.Fatalf("JSON 导出应含 2 条评论，实际 %d", len(exported))
	}
	if exported[0]["locale"] == "" || exported[0]["authorName"] == "" || exported[0]["verifiedPurchase"] != true {
		t.Fatalf("JSON 导出分析字段缺失: %+v", exported[0])
	}

	// 6b. CSV 导出（UTF-8 BOM + 可解析）
	recCSV := httptest.NewRecorder()
	reqCSV := httptest.NewRequest(http.MethodGet,
		fmt.Sprintf("/admin/comments/export?project=%s&format=csv&fields=id,rating,verifiedPurchase,locale,body", projectID), nil)
	router.ServeHTTP(recCSV, reqCSV)
	if recCSV.Code != http.StatusOK || !strings.Contains(recCSV.Header().Get("Content-Type"), "text/csv") {
		t.Fatalf("CSV 导出响应异常 status=%d ct=%q", recCSV.Code, recCSV.Header().Get("Content-Type"))
	}
	rawCSV := recCSV.Body.Bytes()
	if !bytes.HasPrefix(rawCSV, []byte{0xEF, 0xBB, 0xBF}) {
		t.Fatalf("CSV 导出应带 UTF-8 BOM")
	}
	csvRows, err := csv.NewReader(bytes.NewReader(rawCSV[3:])).ReadAll()
	if err != nil || len(csvRows) != 3 {
		t.Fatalf("CSV 解析异常 rows=%d err=%v", len(csvRows), err)
	}

	// 6c. XLSX 导出
	recXLSX := httptest.NewRecorder()
	reqXLSX := httptest.NewRequest(http.MethodGet,
		fmt.Sprintf("/admin/comments/export?project=%s&format=xlsx&fields=id,rating,locale,body", projectID), nil)
	router.ServeHTTP(recXLSX, reqXLSX)
	if recXLSX.Code != http.StatusOK {
		t.Fatalf("XLSX 导出失败 status=%d", recXLSX.Code)
	}
	xf, err := excelize.OpenReader(bytes.NewReader(recXLSX.Body.Bytes()))
	if err != nil {
		t.Fatalf("XLSX 打开失败: %v", err)
	}
	defer func() { _ = xf.Close() }()
	sheetRows, err := xf.GetRows(xf.GetSheetName(0))
	if err != nil || len(sheetRows) != 3 {
		t.Fatalf("XLSX 行数应为 3（表头+2条），实际 %d err=%v", len(sheetRows), err)
	}
}
