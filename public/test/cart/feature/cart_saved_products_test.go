package feature

import (
	"context"
	"os/exec"
	"testing"
	"time"

	"github.com/google/uuid"
	cartdto "go_wp/internal/module/cart/dto"
	cartservice "go_wp/internal/module/cart/service"
	productdto "go_wp/internal/module/product/dto"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	usercontract "go_wp/internal/module/user/contract"
	usermodel "go_wp/internal/module/user/model"
	"go_wp/public/test/support"
	"golang.org/x/crypto/bcrypt"
)

func TestSavedProducts(t *testing.T) {
	t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())
	f := newCartFixture(t)
	ctx := t.Context()
	a, b := cartBrowserProducts(t, f, "旅行包", "周末包")
	site := support.ActivateBrowserSite(t, f.db, f.projectID, "wishlist.example.test")
	f.enableCommerce(t, site)
	publishBrowserProducts(t, f, site, a.id, b.id)
	second, err := projectservice.NewSiteService(f.db, nil).CreateSite(ctx, &projectdto.SiteCreateReq{ProjectID: f.projectID, Code: "saved2", Name: "清单二站", PrimaryDomain: "second.example.test", DefaultLang: "zh-CN", EnabledLangs: []string{"zh-CN"}})
	if err != nil {
		t.Fatal(err)
	}
	f.enableCommerce(t, second.ID)
	s := cartservice.NewSavedService(f.users, f.products, f.projects)
	owner := usercontract.SavedOwner{ProjectID: f.projectID, SiteID: site, GuestKey: uuid.NewString()}
	change := func(who usercontract.SavedOwner, list, op, id string) error {
		return s.Change(ctx, who, &cartdto.SavedChangeReq{ProjectID: f.projectID, List: list, Operation: op, VariantID: id})
	}
	read := func(who usercontract.SavedOwner) *cartservice.SavedBoard {
		board, e := s.Board(ctx, who, &cartdto.SavedQueryReq{Wishlist: true, Compare: true, ProjectID: f.projectID})
		if e != nil {
			t.Fatal(e)
		}
		return board
	}
	done := make(chan error, 4)
	for _, id := range []string{a.blue, b.blue, a.blue, b.blue} {
		go func() { done <- change(owner, "wishlist", "add", id) }()
	}
	for range 4 {
		if e := <-done; e != nil {
			t.Fatal(e)
		}
	}
	for _, id := range []string{a.blue, a.red} {
		if e := change(owner, "compare", "add", id); e != nil {
			t.Fatal(e)
		}
	}
	board := read(owner)
	if len(board.Wishlist) != 2 || len(board.Compare) != 2 || len(board.Attributes) != 2 || !board.Attributes[0].Different || !board.Compare[0].Saved || board.Compare[0].Path == "" || board.Compare[0].UnitPrice != 1234 || !board.Compare[0].CanAdd || !board.Compare[1].Lowest || board.Compare[1].UnitPrice != 567 {
		t.Fatalf("对比不符 %+v，商品 %+v", board, board.Compare[0])
	}
	visitor := owner
	visitor.GuestKey = uuid.NewString()
	if len(read(visitor).Wishlist) != 0 {
		t.Fatal("匿名身份串清单")
	}
	visitor = owner
	visitor.SiteID = second.ID
	if len(read(visitor).Wishlist) != 0 || change(visitor, "compare", "add", a.blue) == nil {
		t.Fatal("未投放的商品跨站加入")
	}
	if _, e := s.Board(ctx, owner, &cartdto.SavedQueryReq{Wishlist: true, Compare: true, ProjectID: uuid.NewString()}); e == nil {
		t.Fatal("请求工程越权")
	}
	if err := f.products.UpdateStatus(ctx, &productdto.ProductStatusReq{ProjectID: f.projectID, ID: a.id, Status: "draft"}); err != nil {
		t.Fatal(err)
	}
	hidden := read(owner).Compare[0]
	if hidden.State != "unavailable" || hidden.Name != "" || hidden.CanAdd || hidden.PriceValid || hidden.Path != "" || change(owner, "wishlist", "add", a.red) == nil {
		t.Fatalf("下架仍可见 %+v", hidden)
	}
	if change(owner, "compare", "remove", a.red) != nil || change(owner, "wishlist", "clear", "") != nil || len(read(owner).Wishlist) != 0 || len(read(owner).Compare) != 1 {
		t.Fatal("下架后仍应允许移除和清空")
	}
}

func runSavedBrowser(t *testing.T, f *cartFixture, origin string, current browserProduct) {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte("Travel-Pass-42"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"saved-buyer", "saved-other"} {
		if err := f.db.Create(&usermodel.UserEntity{Username: name, Email: name + "@example.invalid", Password: string(hash), Status: 1}).Error; err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "python3", "testdata/saved_products_browser.py", origin, current.blue, current.red)
	if out, e := cmd.CombinedOutput(); e != nil {
		t.Fatalf("清单与对比浏览器失败 %v\n%s", e, out)
	}
}
