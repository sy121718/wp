//go:build uitest

package templates

import (
	"go_wp/pkg/test/browser"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func openTablePage(t *testing.T, body string) *browser.Session {
	t.Helper()
	mux := http.NewServeMux()
	mountStaticAssets(mux)
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(body))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	s := openRound2Browser(t, srv.URL)
	if err := s.Navigate(srv.URL + "/"); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestMenuTreeTableBrowser(t *testing.T) {
	s := openTablePage(t, menuTreeFixture(t))
	// 树表在首屏扫描后按需加载。等待控件绑定，不能仅凭 body 已出现就点击。
	if err := s.WaitFor(`document.querySelector('[data-tree-table]')?.dataset.wbuiTreeTable === '1'`, 5*time.Second); err != nil {
		t.Fatalf("树表未初始化 %v，浏览器问题 %v", err, s.Issues())
	}
	issue, err := browser.Eval[string](s, `(()=>{
 const row=document.querySelector('[data-tree-id="m2"]'),toggle=document.querySelector('[data-tree-toggle]');
 const item=row.querySelector('[data-check-item]'),ids=()=>new FormData(item.form).getAll('ids');
 if(!row.hidden) return '初始子行应隐藏';
 toggle.click();
 if(row.hidden || toggle.getAttribute('aria-expanded')!=='true')return '无法展开子行';
 item.click();
 if(ids().join()!=='m2')return '子行勾选未进入提交';
 toggle.click();
 if(!row.hidden || item.checked || ids().length)return '收起后隐藏行仍被选中';
 document.querySelector('[data-check-all]').click();
 if(ids().join()!=='m1')return '全选包含隐藏行';
 document.querySelector('[data-tree-expand-all]').click();
 if(row.hidden)return '展开全部无效';
 document.querySelector('[data-tree-collapse-all]').click();
 if(!row.hidden)return '折叠全部无效';
 return '';
 })()`)
	if err != nil || issue != "" {
		t.Fatalf("菜单树交互失败 %s %v", issue, err)
	}
	assertNoRuntimeIssues(t, s)
}

func TestContentTableBrowser(t *testing.T) {
	s := openTablePage(t, contentTableFixture(t))
	issue, err := browser.Eval[string](s, `(()=>{
 const form=document.getElementById('ct-bulk-form'),all=document.querySelector('[data-check-all]'),item=document.querySelector('[data-check-item]');
 if(!form||all.form!==form||item.form!==form)return '全选或勾选没有绑定批量删除表单';
 const ids=()=>new FormData(form).getAll('ids');
 all.click();
 if(!item.checked||ids().join()!=='t1')return '全选未正确提交模板 ID';
 item.click();
 if(all.checked||ids().length)return '取消勾选未同步全选';
 return '';
 })()`)
	if err != nil || issue != "" {
		t.Fatalf("模板批量选择失败 %s %v", issue, err)
	}
	assertNoRuntimeIssues(t, s)
}
