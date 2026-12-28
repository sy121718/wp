//go:build uitest

package templates

import (
	"fmt"
	inventorydto "go_wp/internal/module/inventory/dto"
	maildto "go_wp/internal/module/mail/dto"
	productdto "go_wp/internal/module/product/dto"
	"go_wp/pkg/pagination"
	"go_wp/pkg/test/browser"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"
)

func TestBulkPermissionAndFormOwnershipBrowser(t *testing.T) {
	articles := articleBulkData()
	articles["resource"] = postResources("/admin/articles/bulk-publish")
	articles["canAccess"] = func(path string, _ ...string) bool { return path == "/api/presentation/create" }
	contacts := map[string]any{"resource": postResources("/admin/mail/contacts/bulk-status", "/api/mail/contact/delete", "/api/mail/contact/tag"), "Contacts": []maildto.ContactItem{{ID: 11, Email: "qa@example.invalid", Status: "subscribed"}}, "TagOptions": []string{}, "canAccess": func(string, ...string) bool { return true }}
	pages := map[string]string{
		"/articles": renderAdminEmptyProbe(t, "admin/content/articles", articles),
		"/contacts": renderAdminEmptyProbe(t, "admin/mail/mail_contacts", contacts),
	}
	type submission struct {
		path string
		body url.Values
	}
	posts := make(chan submission, 4)
	mux := http.NewServeMux()
	mountStaticAssets(mux)
	for path := range pages {
		mux.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			fmt.Fprint(w, pages[r.URL.Path])
		})
	}
	for _, prefix := range []string{"/admin/", "/api/"} {
		mux.HandleFunc("POST "+prefix, func(w http.ResponseWriter, r *http.Request) {
			if err := r.ParseForm(); err != nil {
				t.Error(err)
			}
			posts <- submission{r.URL.Path, r.PostForm}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(422)
			fmt.Fprint(w, "<p>测试保留当前页</p>")
		})
	}
	server := httptest.NewServer(mux)
	defer server.Close()
	s := openRound2Browser(t, server.URL)
	for _, tc := range []struct{ page, form, path, want string }{
		{"/articles", "articles-bulk-publish", "/admin/articles/bulk-publish", "ids=a1&projectId=p1"},
		{"/contacts", "contacts-tag", "/api/mail/contact/tag", "add=vip&ids=11&remove="},
		{"/contacts", "contacts-delete", "/api/mail/contact/delete", "ids=11"},
		{"/contacts", "contacts-status", "/admin/mail/contacts/bulk-status", "ids=11&status=pending"},
	} {
		t.Run(tc.form, func(t *testing.T) {
			if err := s.Navigate(server.URL + tc.page); err != nil {
				t.Fatal(err)
			}
			if _, err := browser.Eval[string](s, fmt.Sprintf(`(()=>{
 document.querySelector('[data-check-all]').click();
 const id=%q;
 if(id.startsWith('contacts')) document.querySelector('input[form="contacts-tag"][name="add"]').value='vip';
 if(id==='contacts-status')document.querySelector('select[form="contacts-status"]').value='pending';
 document.querySelector('button[form="'+id+'"]').click();return '';
 })()`, tc.form)); err != nil {
				t.Fatal(err)
			}
			if err := s.Click(".wb-confirm-ok", 3*time.Second); err != nil {
				t.Fatal(err)
			}
			select {
			case got := <-posts:
				got.body.Del("csrf_token")
				if got.path != tc.path || got.body.Encode() != tc.want {
					t.Errorf("提交 %s %s，预期 %s %s", got.path, got.body.Encode(), tc.path, tc.want)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("未发出批量提交")
			}
		})
	}
}

func TestProductCategoryTreeSelectionSync(t *testing.T) {
	page := renderAdminEmptyProbe(t, "admin/product/product_categories", map[string]any{
		"Scope":     map[string]any{"ProjectID": "p1", "Projects": []any{}},
		"Query":     productdto.CatalogTaxonomyReq{},
		"Result":    productdto.CategorySearchResp{Items: []*productdto.CategoryResp{{ID: "a", Name: "上级"}, {ID: "b", Name: "下级", ParentID: "a", Depth: 1}}},
		"canAccess": func(path string, _ ...string) bool { return path == "/api/product/category/bulk-delete" },
	})
	mux := http.NewServeMux()
	mountStaticAssets(mux)
	mux.HandleFunc("GET /admin/product-categories", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, page)
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	s := openRound2Browser(t, server.URL)
	if err := s.Navigate(server.URL + "/admin/product-categories"); err != nil {
		t.Fatal(err)
	}
	ok, err := browser.Eval[bool](s, `(()=>{
 const boxes=document.querySelectorAll('[data-check-item]'), all=document.querySelector('[data-check-all]');
 const form=all.form, bar=form.querySelector('[data-bulk-bar]'), count=form.querySelector('[data-bulk-count]');
 const ids=()=>new FormData(form).getAll('ids').join(',');
 if(ids()||!bar.hidden||boxes.length!==2||form.contains(all)) return false;
 boxes[0].click();
 if(ids()!=='a'||!all.indeterminate||bar.hidden||!count.textContent.includes('1')||!boxes[0].closest('tr').classList.contains('is-selected')) return false;
 all.click();
 if(ids()!=='a,b'||!all.checked||all.indeterminate||!count.textContent.includes('2')) return false;
 all.click();
 return !ids() && bar.hidden && !all.checked && !all.indeterminate;
 })()`)
	if err != nil || !ok {
		t.Fatalf("分类表勾选态与表单提交范围不一致 %v %v", ok, err)
	}
	assertNoRuntimeIssues(t, s)
}

func TestInventoryBulkDrawerSelectionBrowser(t *testing.T) {
	page := renderAdminEmptyProbe(t, "admin/inventory/inventory_stock_skus", groupDData(map[string]any{
		"SelectedProject": "pr1", "Projects": groupDProjects(), "FilterWarehouse": "", "FilterProductID": "",
		"Warehouses": []inventorydto.WarehouseRowResp{}, "HasFilter": false, "Pagination": pagination.NewPage(2, 1, 20),
		"req_path": "/admin/inventory/skus",
		"Rows":     []inventorydto.StockSKURowResp{{ID: "s1", SKUCode: "sku1"}, {ID: "s2", SKUCode: "sku2"}},
	}))
	mux := http.NewServeMux()
	mountStaticAssets(mux)
	mux.HandleFunc("GET /admin/inventory/skus", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, page)
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	s := openRound2Browser(t, server.URL)
	if err := s.Navigate(server.URL + "/admin/inventory/skus"); err != nil {
		t.Fatal(err)
	}
	msg, err := browser.Eval[string](s, `(()=>{
 const btn=document.querySelector('[data-bulk-drawer]'), form=btn.form, all=document.querySelector('[data-check-all]');
 const rows=document.querySelectorAll('[data-check-item]');
 if(form.contains(all)||rows.length!==2||all.form!==form||!btn.disabled) return '外置表单初态';
 const other=document.createElement('form');
 other.id='another-bulk-form';
 form.after(other);
 const foreign=rows[0].cloneNode();
 foreign.setAttribute('form', other.id);
 foreign.value='foreign';
 foreign.checked=true;
 form.append(foreign);
 const matches=(ids)=>{
   const url=new URL(btn.dataset.drawerSrc,document.baseURI);
   return url.pathname==='/admin/inventory/adjust/batch' && url.searchParams.get('project')==='pr1'
    && url.searchParams.getAll('ids').join(',')===ids && btn.disabled===!ids
    && new FormData(form).getAll('ids').join(',')===ids && foreign.checked;
 };
 all.click();
 if(!matches('s1,s2'))return '全选 '+btn.dataset.drawerSrc;
 rows[0].click();
 if(!matches('s2')||!all.indeterminate)return '取消单项 '+btn.dataset.drawerSrc;
 form.querySelector('[data-bulk-clear]').click();
 if(!matches('')||all.indeterminate||all.checked)return '清空 '+btn.dataset.drawerSrc;
 return '';
 })()`)
	if err != nil || msg != "" {
		t.Fatalf("批量库存抽屉选择范围异常 %s %v", msg, err)
	}
	assertNoRuntimeIssues(t, s)
}
