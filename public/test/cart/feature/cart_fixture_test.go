package feature

import (
	"context"
	"errors"
	projectcontract "go_wp/internal/module/project/contract"
	json "go_wp/pkg/jsonx"
	"sync"
	"testing"

	"gorm.io/gorm"

	cartdto "go_wp/internal/module/cart/dto"
	cartservice "go_wp/internal/module/cart/service"
	giftcardservice "go_wp/internal/module/giftcard/service"
	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryservice "go_wp/internal/module/inventory/service"
	mailcontract "go_wp/internal/module/mail/contract"
	membershipservice "go_wp/internal/module/membership/service"
	orderdto "go_wp/internal/module/order/dto"
	orderservice "go_wp/internal/module/order/service"
	paymentcontract "go_wp/internal/module/payment/contract"
	productdto "go_wp/internal/module/product/dto"
	productservice "go_wp/internal/module/product/service"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	userservice "go_wp/internal/module/user/service"

	masterdataservice "go_wp/internal/module/masterdata/service"
	"go_wp/public/schema"
	"go_wp/public/test/support"
)

const cartTestSecret = "cart-feature-test-secret"

type fakeMail struct {
	// 容器按 MailService 取用邮件能力，测试只走事务发送。
	mailcontract.MailService
	mu    sync.Mutex
	calls []*mailcontract.SendInput
}

func (f *fakeMail) SendTransactional(_ context.Context, in *mailcontract.SendInput) (*mailcontract.SendOutcome, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, in)
	return &mailcontract.SendOutcome{Queued: true}, nil
}

func (f *fakeMail) findTemplate(key string) *mailcontract.SendInput {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.calls {
		if c.TemplateKey == key {
			return c
		}
	}
	return nil
}

type failingGateway struct{}

func (failingGateway) Initiate(context.Context, *paymentcontract.InitiateReq) (*paymentcontract.PaymentAction, error) {
	return nil, errors.New("测试通道不可用")
}

type offlineGateway struct{}

func (offlineGateway) Initiate(context.Context, *paymentcontract.InitiateReq) (*paymentcontract.PaymentAction, error) {
	return &paymentcontract.PaymentAction{Type: "none", Instructions: "Test transfer"}, nil
}

type cartFixture struct {
	cart      *cartservice.Service
	orders    *orderservice.Service
	products  *productservice.Service
	inventory *inventoryservice.Service
	users     *userservice.Service
	projects  *projectservice.Service
	mail      *fakeMail
	db        *gorm.DB
	projectID string
	warehouse string
}

func newCartFixture(t *testing.T) *cartFixture {
	t.Helper()
	return newCartFixtureWithGateway(t, offlineGateway{})
}

func newCartFixtureWithGateway(t *testing.T, gateway paymentcontract.CheckoutPort) *cartFixture {
	t.Helper()
	db := support.NewMigratedPGTestDB(t)
	if err := schema.Apply(db); err != nil {
		t.Fatalf("执行生产数据种子失败: %v", err)
	}
	if db == nil {
		return nil
	}
	return cartFixtureOnDB(t, db, gateway)
}

func cartFixtureOnDB(t *testing.T, db *gorm.DB, gateway paymentcontract.CheckoutPort) *cartFixture {
	t.Helper()
	ctx := t.Context()
	projects := projectservice.NewService(db)
	project, err := projects.Create(ctx, &projectdto.CreateReq{Name: "购物车测试工程"})
	if err != nil {
		t.Fatalf("创建测试工程失败: %v", err)
	}
	defaultSite, err := projectservice.NewSiteService(db, nil).GetDefaultSite(ctx, project.ID)
	if err != nil || defaultSite == nil {
		t.Fatalf("测试站点缺失 %v", err)
	}
	support.EnableFeatures(t, db, project.ID, defaultSite.ID, projectcontract.FeaturePricing|projectcontract.FeatureBundle|projectcontract.FeatureBogo)
	if err := projects.ReloadFeatures(ctx); err != nil {
		t.Fatal(err)
	}
	inv := inventoryservice.NewService(db, projects, "", nil)
	products := productservice.NewService(db, projects, masterdataservice.NewService(db, projects), nil)
	products.Link(productservice.ProductLinkDeps{Inventory: inv, Features: projects})
	inv.Link(inventoryservice.InventoryLinkDeps{VariantWarehouseStocks: products})

	products.Link(productservice.ProductLinkDeps{Availability: inv})

	wh, err := inv.CreateWarehouse(ctx, &inventorydto.CreateWarehouseReq{
		ProjectID: project.ID, Code: "SZ", Name: "深圳仓", IsDefault: true,
	})
	if err != nil {
		t.Fatalf("建默认仓失败: %v", err)
	}
	mail := &fakeMail{}
	users := userservice.NewService(db,
		mail, "测试站", projects,
	)
	orders := orderservice.NewService(orderservice.ServiceDeps{Features: projects, Sites: projectservice.NewSiteService(db, nil),
		GiftCards:  giftcardservice.NewService(db, projects, projectservice.NewSiteService(db, nil), users),
		DB:         db,
		Product:    products,
		Inventory:  inv,
		Guest:      users,
		Membership: membershipservice.NewService(db, projects, users),
		Projects:   projects,
	})
	cart := cartservice.NewService(orders, products, gateway, cartTestSecret, projects, db, nil, projects)

	return &cartFixture{
		cart: cart, orders: orders, products: products, inventory: inv, users: users,
		projects: projects, mail: mail, db: db, projectID: project.ID, warehouse: wh.ID,
	}
}

func (f *cartFixture) enableCommerce(t *testing.T, site string) {
	t.Helper()
	support.EnableFeatures(t, f.db, f.projectID, site, projectcontract.FeatureAll)
	if err := f.projects.ReloadFeatures(t.Context()); err != nil {
		t.Fatal(err)
	}
}
func (f *cartFixture) setShippingPolicy(t *testing.T, baseCents, thresholdCents int64) {
	t.Helper()
	ctx := context.Background()
	current, err := f.projects.Detail(ctx, &projectdto.DetailReq{ID: f.projectID})
	if err != nil || current == nil {
		t.Fatalf("读工程失败: %v", err)
	}
	settings, err := json.Marshal(projectdto.SiteSettings{
		ShippingBaseFee:       baseCents,
		ShippingFreeThreshold: thresholdCents,
	})
	if err != nil {
		t.Fatalf("序列化站点设置失败: %v", err)
	}
	if _, err := f.projects.Update(ctx, &projectdto.UpdateReq{
		ID: f.projectID, Name: current.Name, Settings: settings,
	}); err != nil {
		t.Fatalf("保存站点设置失败: %v", err)
	}
}

func (f *cartFixture) addProduct(t *testing.T, name string, price float64, stock int) (productID, variantID string) {
	t.Helper()
	ctx := context.Background()
	code := "SKU-" + name
	if _, err := f.inventory.CreateSKU(ctx, &inventorydto.CreateSKUReq{ProjectID: f.projectID, SKUCode: code, Name: name}); err != nil {
		t.Fatal(err)
	}
	p, err := f.products.Create(ctx, &productdto.CreateReq{
		ProjectID: f.projectID, Name: name, ProductType: "simple", DefaultPrice: &price,
		SimpleSKULines: []productdto.SKULineReq{{SKUCode: code, Qty: 1}},
	})
	if err != nil {
		t.Fatalf("建商品失败: %v", err)
	}
	// 使用正式创建的默认变体，避免额外留下可下单的零价规格。
	detail, err := f.products.Get(ctx, &productdto.GetReq{ProjectID: f.projectID, ID: p.ID})
	if err != nil || len(detail.Variants) != 1 {
		t.Fatalf("新建商品默认变体: %v %+v", err, detail)
	}
	v, err := f.products.UpdateVariant(ctx, &productdto.UpdateVariantReq{ProjectID: f.projectID, ID: detail.Variants[0].ID, SKUCode: &code})
	if err != nil {
		t.Fatal(err)
	}
	if stock > 0 {
		if _, err := f.inventory.ChangeStock(ctx, &inventorydto.ChangeStockReq{
			ProjectID:  f.projectID,
			Direction:  "in",
			ReasonCode: "purchase_in",
			SourceType: "manual",
			Lines:      []inventorydto.StockChangeLineReq{{VariantID: v.ID, WarehouseID: f.warehouse, Quantity: stock}},
		}); err != nil {
			t.Fatalf("补库存失败: %v", err)
		}
	}
	// 下单夹具必须是已上架商品；库存与变体仍由正式服务生成。
	if err := f.products.UpdateStatus(ctx, &productdto.ProductStatusReq{ProjectID: f.projectID, ID: p.ID, Status: "published"}); err != nil {
		t.Fatal(err)
	}
	return p.ID, v.ID
}

func (f *cartFixture) stockOf(t *testing.T, variantID string) int {
	t.Helper()
	st, err := f.inventory.GetStock(context.Background(), &inventorydto.GetStockReq{
		ProjectID: f.projectID, VariantID: variantID, WarehouseID: f.warehouse,
	})
	if err != nil {
		t.Fatalf("读库存失败: %v", err)
	}
	return st.Quantity
}

func (f *cartFixture) reservedOf(t *testing.T, variantID string) int {
	t.Helper()
	st, err := f.inventory.GetStock(context.Background(), &inventorydto.GetStockReq{
		ProjectID: f.projectID, VariantID: variantID, WarehouseID: f.warehouse,
	})
	if err != nil {
		t.Fatalf("读库存失败: %v", err)
	}
	return st.ReservedQuantity
}

func (f *cartFixture) addToCart(t *testing.T, variantID string, qty int, cookie string) *cartdto.CartSnapshot {
	t.Helper()
	snap, err := f.cart.Add(context.Background(), &cartdto.CartAddReq{
		ProjectID: f.projectID, VariantID: variantID, Quantity: qty, Cookie: cookie,
	})
	if err != nil {
		t.Fatalf("加购失败: %v", err)
	}
	return snap
}

func (f *cartFixture) checkoutReq(cookie string) *cartdto.CartCheckoutReq {
	return &cartdto.CartCheckoutReq{
		PaymentMethod: "bacs",
		ProjectID:     f.projectID,
		Cookie:        cookie,
		Email:         "buyer@example.com",
		Name:          "张三",
		Phone:         "13800000000",
		Shipping: orderdto.OrderAddress{
			Name: "张三", Phone: "13800000000",
			Province: "广东省", City: "深圳市", District: "南山区",
			Address: "科技园一号", Zip: "518000",
		},
		RequestID: "req-1",
		UserAgent: "Mozilla/5.0 (Test)",
		IPAddress: "203.0.113.9",
	}
}
