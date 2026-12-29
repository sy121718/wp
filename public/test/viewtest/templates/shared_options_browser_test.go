//go:build uitest

package templates

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	maildto "go_wp/internal/module/mail/dto"
	purchasedto "go_wp/internal/module/purchase/dto"
	"go_wp/pkg/test/browser"
)

func TestSharedOptionsBrowser(t *testing.T) {
	options := make([]purchasedto.VariantOptionViewResp, 300)
	for i := range options {
		key := fmt.Sprintf("sku-%03d", i)
		options[i] = purchasedto.VariantOptionViewResp{VariantID: key, ProductID: "p", BareSKU: key, Label: key}
	}
	data := groupDData(map[string]any{
		"SelectedProject": "p1", "ListQuery": "", "Sources": []any{}, "Warehouses": []map[string]any{{"ID": "w1", "Name": "A", "Code": "S"}, {"ID": "w2", "Name": "B", "Code": "T"}},
		"DraftLines": purchasedto.PrefillDraftLines("sku-005", "4", options), "VariantOptions": options,
	})
	content := renderAdminEmptyProbe(t, "admin/purchase/purchase_new", data)
	if count := strings.Count(content, `value="sku-299|p|sku-299"`); count != 1 {
		t.Fatalf("目录项只应出现一次，实际%d", count)
	}
	drawer := renderAdminEmptyProbe(t, "admin/inventory/drawers/inventory_transfer_new", data)
	content = strings.Replace(content, "</body>", `<button type="button" id="open-transfer" data-drawer-open data-drawer-src="/admin/inventory/transfers/new" data-drawer-title="调拨">调拨</button></body>`, 1)
	mux := http.NewServeMux()
	mountStaticAssets(mux)
	mux.HandleFunc("GET /admin/inventory/purchases/new", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, content)
	})
	mux.HandleFunc("GET /admin/inventory/transfers/new", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, drawer)
	})
	mux.HandleFunc("GET /api/inventory/transfer/stock-options", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		id := "s1"
		if r.URL.Query().Get("projectId") != "p1" {
			http.Error(w, "缺少工程", http.StatusBadRequest)
			return
		}
		if r.URL.Query().Get("warehouseId") == "w2" {
			id = "s2"
		}
		fmt.Fprintf(w, `{"code":200,"message":"","data":[{"stockId":"%s","name":"明细","skuCode":"sku","availableQuantity":7}]}`, id)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	s := openRound2Browser(t, srv.URL)
	if err := s.Navigate(srv.URL + "/admin/inventory/purchases/new"); err != nil {
		t.Fatal(err)
	}
	check := func(code string) {
		t.Helper()
		if got, err := browser.Eval[bool](s, `(() => {`+code+`})()`); err != nil || !got {
			t.Fatalf("共享目录交互失败 %v %s", err, code)
		}
	}
	check(`
    const f=document.getElementById('purchase-new-form');
    const data=new FormData(f);
    if(data.getAll("lineSku").join(',')!=='sku-005|p|sku-005,,' || data.get('lineQuantity')!=='4')return false;
    f.querySelector('[data-po-line-add]').click();
    const rows=f.querySelectorAll('[data-po-line]');
    if(rows.length!==4 || f.querySelectorAll('[name=lineSku] option').length!==5)return false;
    const last=rows[3], trigger=last.querySelector('.wbs-trigger');
    trigger.click();
    const menu=document.getElementById(trigger.getAttribute('aria-controls'));
    const search=menu.querySelector('input[type=search]');
    search.value='sku-299';search.dispatchEvent(new Event('input',{bubbles:true}));
    const hits=menu.querySelectorAll('.wbs-option:not([hidden])');
    if(hits.length!==1)return false;
    hits[0].click();
    return new FormData(f).getAll('lineSku').join(',')==='sku-005|p|sku-005,,,sku-299|p|sku-299' &&
        f.querySelectorAll('[name=lineSku] option').length===6 && menu.querySelectorAll('.wbs-option').length<4;
    `)
	check(`document.querySelector('#open-transfer').click();return true`)
	if err := s.WaitFor(`!!document.querySelector('[data-drawer] #tr-create-form') && performance.getEntriesByType("resource").some(r=>r.name.includes("transfer_lines.js"))`, 5*time.Second); err != nil {
		t.Fatal(err, s.Issues())
	}
	for i, id := range []string{"s1", "s2"} {
		check(fmt.Sprintf(`const f=document.getElementById("tr-create-form");const from=f.querySelector("[data-transfer-from]"); from.value="w%d";from.dispatchEvent(new Event("change",{bubbles:true}));return true`, i+1))
		if err := s.WaitFor(`document.getElementById('transfer-stock-options').querySelector('option')?.value==='`+id+`'`, 3*time.Second); err != nil {
			t.Fatal(err, s.Issues())
		}
		check(fmt.Sprintf(`
        const f=document.getElementById('tr-create-form'), first=f.querySelector('.transfer-line [data-line-stock]');
        if(first.value!=='' || !WBUI.select.setValue(first,'%s') || WBUI.select.setValue(first,'sku-299|p|sku-299'))return false;
        f.querySelector('[data-transfer-line-add]').click();
        return f.querySelectorAll('.transfer-line [data-line-stock] option').length===3 && new FormData(f).get('lines[0].stockId')==='%s';
        `, id, id))
		check(`
            const panel=document.querySelector('details[data-transfer-batch-panel]');
            if(!panel || panel.open || panel.querySelector('[data-batch-item]'))return false;
            panel.querySelector('summary').click();
            return panel.open;
        `)
		if err := s.WaitFor(`!!document.querySelector('[data-transfer-batch-panel] [data-batch-item="`+id+`"]')`, 3*time.Second); err != nil {
			t.Fatal(err, s.Issues())
		}
		check(`
            const panel=document.querySelector('details[data-transfer-batch-panel]');
            const qty=panel.querySelector('[data-batch-qty]');
            if(qty.disabled || qty.matches(':disabled') || qty.max!=='7')return false;
            qty.value='3';
            qty.dispatchEvent(new Event('input',{bubbles:true}));
            panel.querySelector('[data-transfer-batch-confirm]').click();
            const form=document.getElementById('tr-create-form');
            return !panel.open && document.activeElement===panel.querySelector('summary') &&
                new FormData(form).get('lines[0].quantity')==='3' && form.querySelectorAll('.transfer-line').length===2;
        `)
		if err := s.WaitFor(`!document.querySelector('[data-transfer-batch-panel] [data-batch-item]')`, 3*time.Second); err != nil {
			t.Fatal(err, s.Issues())
		}
	}
}

func TestMailAccountRowActionsBrowser(t *testing.T) {
	data := groupDData(map[string]any{"Accounts": []maildto.AccountItem{{ID: 11, Name: "A", CanSetDefault: true}, {ID: 22, Name: "B", CanSetDefault: true, CanResume: true}}})
	content := renderAdminEmptyProbe(t, "admin/mail/mail", data)
	if strings.Contains(content, "toEmail") || strings.Count(content, `id="account-default"`) != 1 {
		t.Fatal("测试发送表单不应预加载，默认账号操作只应有一个表单")
	}
	drawer := renderAdminEmptyProbe(t, "admin/mail/drawers/mail_account_test", groupDData(map[string]any{"ID": 22}))
	mux := http.NewServeMux()
	mountStaticAssets(mux)
	mux.HandleFunc("GET /admin/mail", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, content)
	})
	mux.HandleFunc("GET /admin/mail/account/test-form", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("id") != "22" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, drawer)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	s := openRound2Browser(t, srv.URL)
	if err := s.Navigate(srv.URL + "/admin/mail"); err != nil {
		t.Fatal(err)
	}
	ok, err := browser.Eval[bool](s, `(()=>{
    const ids=name=>Array.from(document.querySelectorAll('button[form="account-'+name+'"]'),b=>new FormData(b.form,b).getAll('id').join('+')).join(',');
    if(ids('default')!=='11,22'||ids('resume')!=='22'||ids('del')!=='11,22')return false;
    document.querySelector('[data-drawer-src="/admin/mail/account/test-form?id=22"]').click();
    return true;
  })()`)
	if err != nil || !ok {
		t.Fatalf("行操作归属错误：%v", err)
	}
	if err := s.WaitFor(`!!document.querySelector('[data-drawer] form[action="/admin/mail/account/test"] input[name="toEmail"]')`, 5*time.Second); err != nil {
		t.Fatal(err)
	}
	ok, err = browser.Eval[bool](s, `(()=>{const f=document.getElementById('account-test');return new FormData(f).get('accountId')==='22'&&!f.hasAttribute('data-write-reload')&&!f.hasAttribute('data-write-close')})()`)
	if err != nil || !ok {
		t.Fatalf("测试抽屉应保持账号及就地回执：%v", err)
	}
}
