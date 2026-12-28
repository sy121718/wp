package feature

import (
	"context"
	"go_wp/pkg/cache"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	cartdto "go_wp/internal/module/cart/dto"
	cartservice "go_wp/internal/module/cart/service"
	orderdto "go_wp/internal/module/order/dto"
	projectcontract "go_wp/internal/module/project/contract"
	usercontract "go_wp/internal/module/user/contract"
	userdto "go_wp/internal/module/user/dto"
	usermodel "go_wp/internal/module/user/model"
	userservice "go_wp/internal/module/user/service"
	"go_wp/pkg/rls"
	"go_wp/public/test/support"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func (f *cartFixture) setSiteFeatures(t *testing.T, site string, mask projectcontract.FeatureSet) {
	t.Helper()
	err := rls.InProjectScope(t.Context(), f.db, f.projectID, func(tx *gorm.DB) error {
		return tx.Table("sites").Where("id = ? AND project_id = ?", site, f.projectID).Update("feature_mask", int64(mask)).Error
	})
	if err != nil {
		t.Fatal(err)
	}
	if err = f.projects.ReloadFeatures(t.Context()); err != nil {
		t.Fatal(err)
	}
	if actual := f.projects.Features(f.projectID, site); actual != mask {
		t.Fatalf("本站功能为 %b，预期 %b", actual, mask)
	}
}

// 只记录扩展表名称，不写出查询中的访客数据。
type commerceQueries struct {
	logger.Interface
	mu     sync.Mutex
	tables []string
}

func (q *commerceQueries) Trace(_ context.Context, _ time.Time, sql func() (string, int64), _ error) {
	text, _ := sql()
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, table := range []string{"cart_snapshots", "user_saved_lists", "product_bundle_items", "product_purchase_rules", "order_tax_rules", "order_tax_refunds", "gift_cards", "order_benefit_facts"} {
		if strings.Contains(text, table) {
			q.tables = append(q.tables, table)
		}
	}
}

func TestCommerceDisabledAndSingleListPG(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	q := &commerceQueries{Interface: db.Logger}
	f := cartFixtureOnDB(t, db.Session(&gorm.Session{Logger: q}), offlineGateway{})
	f.setShippingPolicy(t, 0, 0)
	p, v := f.addProduct(t, "普通商品", 10, 25)
	site := f.publishCartProducts(t, "optional.example.test", p)
	ctx := cartservice.WithSiteScope(t.Context(), site, "optional.example.test")
	saved := cartservice.NewSavedService(f.users, f.products, f.projects)
	who := usercontract.SavedOwner{ProjectID: f.projectID, SiteID: site, GuestKey: uuid.NewString()}
	change := func(list string) error {
		return saved.Change(ctx, who, &cartdto.SavedChangeReq{ProjectID: f.projectID, List: list, Operation: "add", VariantID: v})
	}
	both := &cartdto.SavedQueryReq{ProjectID: f.projectID, Wishlist: true, Compare: true}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	check(change("wishlist"))
	f.setSiteFeatures(t, site, 0)
	q.mu.Lock()
	q.tables = nil
	q.mu.Unlock()
	if _, err := saved.Board(ctx, who, both); err == nil || change("wishlist") == nil || change("compare") == nil {
		t.Fatal("关闭后旧页面仍能读写清单")
	}
	if _, err := f.orders.TaxRules(ctx, &orderdto.TaxScopeReq{ProjectID: f.projectID, SiteID: site}); err == nil {
		t.Fatal("关闭后仍能读取本站税率")
	}
	snap, err := f.cart.Add(ctx, &cartdto.CartAddReq{ProjectID: f.projectID, VariantID: v, Quantity: 1})
	check(err)
	req := f.checkoutReq(snap.Cookie)
	quote, err := f.cart.CheckoutQuote(ctx, req)
	check(err)
	req.QuoteToken = quote.QuoteToken
	res, err := f.cart.Checkout(ctx, req)
	check(err)
	if quote.Total != 1000 || res.OrderID == 0 {
		t.Fatalf("基础结账异常 %+v", res)
	}
	q.mu.Lock()
	touched := strings.Join(q.tables, ",")
	q.mu.Unlock()
	if touched != "" {
		t.Fatalf("关闭后仍访问扩展表 %s", touched)
	}
	f.setSiteFeatures(t, site, projectcontract.FeatureCompare)
	check(change("compare"))
	board, err := saved.Board(ctx, who, both)
	check(err)
	if board.WishlistEnabled || !board.CompareEnabled || len(board.Wishlist) != 0 || len(board.Compare) != 1 || change("wishlist") == nil {
		t.Fatal("单开对比时心愿单未隔离")
	}
	if _, err := saved.Board(ctx, who, &cartdto.SavedQueryReq{ProjectID: f.projectID, Wishlist: true}); err == nil {
		t.Fatal("未配置对比组件仍读取对比")
	}
	f.setSiteFeatures(t, site, projectcontract.FeatureWishlist)
	board, err = saved.Board(ctx, who, both)
	check(err)
	if board.CompareEnabled || !board.WishlistEnabled || len(board.Compare) != 0 || len(board.Wishlist) != 1 || change("compare") == nil {
		t.Fatal("重开心愿单时数据丢失或对比未隔离")
	}
}

func TestCommerceLoginRespectsListScopePG(t *testing.T) {
	if _, err := exec.LookPath("redis-server"); err != nil {
		t.Skip("登录归属测试需本机 redis-server")
	}
	if err := cache.Init(cache.Config{Addrs: []string{startCartBrowserRedis(t)}}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cache.Close() })
	db := support.NewMigratedPGTestDB(t)
	q := &commerceQueries{Interface: db.Logger}
	f := cartFixtureOnDB(t, db.Session(&gorm.Session{Logger: q}), offlineGateway{})
	p, v := f.addProduct(t, "清单归属", 10, 25)
	site := f.publishCartProducts(t, "login.example.test", p)
	ctx := cartservice.WithSiteScope(t.Context(), site, "login.example.test")
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	hash, err := bcrypt.GenerateFromPassword([]byte("Travel-Pass-42"), bcrypt.MinCost)
	check(err)
	user := &usermodel.UserEntity{Username: "list-buyer", Email: "list@example.invalid", Password: string(hash), Status: 1}
	check(f.db.Create(user).Error)
	who := usercontract.SavedOwner{ProjectID: f.projectID, SiteID: site, GuestKey: uuid.NewString()}
	saved := cartservice.NewSavedService(f.users, f.products, f.projects)
	for _, list := range []string{"compare", "wishlist"} {
		check(saved.Change(ctx, who, &cartdto.SavedChangeReq{ProjectID: f.projectID, List: list, Operation: "add", VariantID: v}))
	}
	login := func() {
		t.Helper()
		_, e := f.users.Login(ctx, &userdto.LoginReq{Account: user.Username, Password: "Travel-Pass-42"}, userservice.SessionMeta{SavedGuest: who, IP: "127.0.0.1"})
		check(e)
	}
	f.setSiteFeatures(t, site, 0)
	q.mu.Lock()
	q.tables = nil
	q.mu.Unlock()
	login()
	q.mu.Lock()
	touched := strings.Join(q.tables, ",")
	q.mu.Unlock()
	if touched != "" {
		t.Fatalf("全关登录仍访问扩展表 %s", touched)
	}
	f.setSiteFeatures(t, site, projectcontract.FeatureCompare)
	login()
	f.setSiteFeatures(t, site, projectcontract.FeatureCompare|projectcontract.FeatureWishlist)
	both := &cartdto.SavedQueryReq{ProjectID: f.projectID, Wishlist: true, Compare: true}
	member := who
	member.UserID = user.ID
	a, err := saved.Board(ctx, member, both)
	check(err)
	g, err := saved.Board(ctx, who, both)
	check(err)
	if len(a.Compare) != 1 || len(a.Wishlist) != 0 || len(g.Compare) != 0 || len(g.Wishlist) != 1 {
		t.Fatal("单开商品对比的登录越界转移或丢失心愿单")
	}
}

// 模拟结构同步后未重建消费资格的存量订单。重复执行不能改变已处理的资格。
func reconcileOldOrder(t *testing.T, f *cartFixture, id uint64, want projectcontract.FeatureSet) {
	t.Helper()
	script, err := os.ReadFile("../../../../scripts/reconcile-order-benefits.sql")
	if err != nil {
		t.Fatal(err)
	}
	growthCheck(t, f.db.Table("orders").Where("id=? AND project_id=?", id, f.projectID).Update("has_benefit_fact", nil).Error)
	growthCheck(t, f.db.Table("order_benefit_facts").Where("order_id=? AND project_id=?", id, f.projectID).Update("consumer_mask", 0).Error)
	for range 2 {
		growthCheck(t, f.db.Exec(string(script)).Error)
		var mask int64
		growthCheck(t, f.db.Table("order_benefit_facts").Where("order_id=? AND project_id=?", id, f.projectID).Pluck("consumer_mask", &mask).Error)
		if projectcontract.FeatureSet(mask) != want {
			t.Fatalf("补全历史订单 %d 的实际消费资格为 %b，预期 %b", id, mask, want)
		}
	}
}
