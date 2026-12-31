package feature

import (
	"bytes"
	"context"
	"io/fs"
	"net"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	adminmodel "go_wp/internal/module/admin/model"
	inventorydto "go_wp/internal/module/inventory/dto"
	inventorymodel "go_wp/internal/module/inventory/model"
	inventoryservice "go_wp/internal/module/inventory/service"
	mediamodel "go_wp/internal/module/media/model"
	ordermodel "go_wp/internal/module/order/model"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	userdto "go_wp/internal/module/user/dto"
	usermodel "go_wp/internal/module/user/model"
	userservice "go_wp/internal/module/user/service"
	"go_wp/internal/routers"
	"go_wp/pkg/database"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/web"
	"go_wp/public/test/support"

	"golang.org/x/crypto/bcrypt"
)

// TestInventoryCustomerFrontEndMigrationBrowser 用真实装配验收库存和客户的现行前端契约。
func TestInventoryCustomerFrontEndMigrationBrowser(t *testing.T) {
	if os.Getenv("GOWP_INVENTORY_CUSTOMER_BROWSER") != "1" {
		t.Skip("设置 GOWP_INVENTORY_CUSTOMER_BROWSER=1 运行隔离 PG、Redis 与 Chromium 验收")
	}
	script, err := filepath.Abs("testdata/inventory-customer-browser.py")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOWP_REQUIRE_PG", "1")
	t.Setenv("GOWP_REQUIRE_REDIS", "1")
	t.Setenv("WP_TEST_TPL_CLEANUP", "0")
	t.Setenv("DOCKER_HOST", "unix://"+filepath.Join(t.TempDir(), "disabled.sock"))
	startInventoryCustomerBrowserRedis(t)
	cfg := support.NewComponentTestConfig(t)
	t.Setenv("GOWP_SERVER_MODE", "test")
	t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())
	t.Chdir(t.TempDir())
	var assembly *routers.Assembly
	engine, cleanup, err := support.SetupTestBootstrap(support.BootstrapOptions{ConfigPath: cfg, InitComponents: true, RouteRegistrar: func(e *web.Router) {
		var buildErr error
		assembly, buildErr = routers.BuildAssembly(t.Context(), e, nil)
		if buildErr != nil {
			if assembly != nil {
				assembly.Stop()
			}
			t.Fatal(buildErr)
		}
	}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		assembly.Stop()
		if err := cleanup(); err != nil {
			t.Error(err)
		}
	})
	db, err := database.GetDB()
	if err != nil {
		t.Fatal(err)
	}
	projects := projectservice.NewService(db)
	project, err := projects.Create(t.Context(), &projectdto.CreateReq{Name: "库存客户浏览器工程"})
	if err != nil {
		t.Fatal(err)
	}
	foreign, err := projects.Create(t.Context(), &projectdto.CreateReq{Name: "隔离对照工程"})
	if err != nil {
		t.Fatal(err)
	}
	inv := inventoryservice.NewService(db, projects, "", nil)
	from, err := inv.CreateWarehouse(t.Context(), &inventorydto.CreateWarehouseReq{ProjectID: project.ID, Code: "SRC", Name: "浏览器源仓", IsDefault: true})
	if err != nil {
		t.Fatal(err)
	}
	to, err := inv.CreateWarehouse(t.Context(), &inventorydto.CreateWarehouseReq{ProjectID: project.ID, Code: "DST", Name: "浏览器目标仓"})
	if err != nil {
		t.Fatal(err)
	}
	cost := 4.0
	stock, err := inv.CreateStock(t.Context(), &inventorydto.CreateStockReq{ProjectID: project.ID, WarehouseID: from.ID, SKUCode: "BROWSER-SKU", Name: "浏览器库存货品", Quantity: 10, TrackQuantity: true, CostPrice: &cost})
	if err != nil {
		t.Fatal(err)
	}
	transfers := make([]*inventorydto.TransferResp, 0, 2)
	for range 2 {
		tr, createErr := inv.CreateTransfer(t.Context(), &inventorydto.CreateTransferReq{ProjectID: project.ID, FromWarehouseID: from.ID, ToWarehouseID: to.ID, Lines: []inventorydto.TransferLineReq{{StockID: stock.ID, Quantity: 1}}})
		if createErr != nil {
			t.Fatal(createErr)
		}
		transfers = append(transfers, tr)
	}
	url := "/static/img/placeholder-card.svg"
	attachment := &mediamodel.AttachmentEntity{FileName: "浏览器调拨凭证.svg", FilePath: url, FileSize: 10, FileType: "image", URL: &url, StorageType: "local", Status: 1}
	if err := mediamodel.NewAttachmentModel(db).Create(t.Context(), attachment); err != nil {
		t.Fatal(err)
	}
	users := userservice.NewService(db, nil, "浏览器客户验收", nil)
	customer, err := users.CreateCustomer(t.Context(), &userdto.CustomerCreateReq{Email: "browser-customer@example.com", Username: "browser-customer", DisplayName: "浏览器客户", Password: "BrowserCustomer123!"})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	lockedUntil := now.Add(time.Hour)
	if err := db.Model(&usermodel.UserEntity{}).Where("id = ?", customer.CustomerID).Updates(map[string]any{"locked_until_time": lockedUntil, "login_failure_count": 5}).Error; err != nil {
		t.Fatal(err)
	}
	order := &ordermodel.OrderEntity{ProjectID: project.ID, OrderNo: "BROWSER-CUSTOMER-1", UserID: &customer.CustomerID, Status: ordermodel.OrderStatusPaid, Currency: "CNY", Total: 1000, Attribution: json.RawMessage("{}"), CreateTime: now, UpdateTime: now}
	if err := ordermodel.NewOrderModel(db).Create(t.Context(), order); err != nil {
		t.Fatal(err)
	}
	if err := support.SeedTestAdmin(t, db, support.TestAdminUsername, support.TestAdminPassword); err != nil {
		t.Fatal(err)
	}
	admin, err := support.LoginAdminSession(t, engine, support.TestAdminUsername, support.TestAdminPassword)
	if err != nil {
		t.Fatal(err)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte("BrowserLimited123!"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	limited := &adminmodel.AdminEntity{Username: "browser-limited", Password: string(hash), Status: adminmodel.AdminStatusActive}
	if err := db.Create(limited).Error; err != nil {
		t.Fatal(err)
	}
	limitedSession, err := support.LoginAdminSession(t, engine, limited.Username, "BrowserLimited123!")
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(engine)
	t.Cleanup(server.Close)
	input, err := json.Marshal(map[string]any{"origin": server.URL, "cookie": admin.Cookie, "limitedCookie": limitedSession.Cookie, "limitedCSRF": limitedSession.CSRFToken, "projectId": project.ID, "foreignProjectId": foreign.ID, "fromId": from.ID, "toId": to.ID, "stockId": stock.ID, "transferId": transfers[0].ID, "transferNo": transfers[0].TransferNo, "rejectId": transfers[1].ID, "rejectNo": transfers[1].TransferNo, "attachmentId": attachment.ID, "customerId": customer.CustomerID, "evidenceDir": os.Getenv("GOWP_COMMERCE_EVIDENCE_DIR")})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 180*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "python3", script)
	cmd.Stdin = bytes.NewReader(input)
	output, err := cmd.CombinedOutput()
	if err != nil {
		if dir := os.Getenv("GOWP_COMMERCE_EVIDENCE_DIR"); dir != "" {
			walkErr := filepath.WalkDir(filepath.Dir(filepath.Dir(cfg)), func(path string, entry fs.DirEntry, pathErr error) error {
				if pathErr != nil {
					return pathErr
				}
				if entry.IsDir() || filepath.Ext(path) != ".log" {
					return nil
				}
				contents, readErr := os.ReadFile(path)
				if readErr != nil {
					return readErr
				}
				return os.WriteFile(filepath.Join(dir, "server-"+filepath.Base(filepath.Dir(path))+"-"+entry.Name()), contents, 0o600)
			})
			if walkErr != nil {
				t.Logf("保留隔离日志失败：%v", walkErr)
			}
		}
		t.Fatalf("库存客户浏览器验收失败：%v\n%s", err, output)
	}
	t.Log(string(output))
	var wh inventorymodel.WarehouseEntity
	if err := db.Where("project_id = ? AND code = ?", project.ID, "BQA").First(&wh).Error; err != nil || wh.Sellable {
		t.Fatalf("浏览器新仓编辑后 Sellable 应为 false：%+v %v", wh, err)
	}
	var row inventorymodel.StockEntity
	if err := db.Where("id = ?", stock.ID).First(&row).Error; err != nil || row.Quantity != 9 {
		t.Fatalf("SKU 编辑或调拨库存不符：%+v %v", row, err)
	}
	var master inventorymodel.SKUEntity
	if err := db.Where("project_id = ? AND sku_code = ?", project.ID, stock.SKUCode).First(&master).Error; err != nil || master.Name != "浏览器库存已编辑" {
		t.Fatalf("SKU 主档名称不符：%+v %v", master, err)
	}
	var foreignSKUs int64
	if err := db.Model(&inventorymodel.SKUEntity{}).Where("project_id = ? AND sku_code = ?", foreign.ID, stock.SKUCode).Count(&foreignSKUs).Error; err != nil || foreignSKUs != 0 {
		t.Fatalf("跨工程失败后不得生成目标工程 SKU：count=%d err=%v", foreignSKUs, err)
	}
	for i, want := range []string{inventoryservice.TransferStatusCompleted, inventoryservice.TransferStatusRejected} {
		var tr inventorymodel.TransferEntity
		if err := db.Where("id = ?", transfers[i].ID).First(&tr).Error; err != nil || tr.Status != want {
			t.Fatalf("调拨状态不符：%+v %v", tr, err)
		}
		if i == 0 && (tr.ApprovedBy <= 0 || tr.ShippedBy != tr.ApprovedBy || tr.ReceivedBy != tr.ApprovedBy) {
			t.Fatalf("四动作必须取可信管理员：%+v", tr)
		}
		if i == 1 && tr.RejectedBy <= 0 {
			t.Fatal("驳回未记录可信管理员")
		}
	}
	stored, err := usermodel.NewUserModel(db).GetByID(t.Context(), customer.CustomerID)
	if err != nil || stored.Status != usermodel.UserStatusActive || stored.LockedUntilTime != nil || stored.LoginFailureCount != 0 {
		t.Fatalf("客户批量操作回读异常：%+v %v", stored, err)
	}
}

func startInventoryCustomerBrowserRedis(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	socket := filepath.Join(dir, "redis.sock")
	cmd := exec.Command("redis-server", "--port", "0", "--unixsocket", socket, "--unixsocketperm", "700", "--dir", dir, "--save", "", "--appendonly", "no")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := cmd.Process.Kill(); err != nil {
			t.Logf("关闭隔离 Redis：%v", err)
		}
		if err := cmd.Wait(); err != nil {
			t.Logf("隔离 Redis 退出：%v", err)
		}
	})
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
		conn, err := net.DialTimeout("unix", socket, 100*time.Millisecond)
		if err == nil {
			if err := conn.Close(); err != nil {
				t.Fatal(err)
			}
			t.Setenv("TEST_REDIS_ADDR", socket)
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("测试专用 Redis 未就绪")
}
