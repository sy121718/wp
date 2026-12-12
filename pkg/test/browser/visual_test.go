//go:build uitest

package browser

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// 同一套检查必须能拒绝坏样本，也不能把复杂背景、设计建议当作硬错误。
func TestVisualControls(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><style>
		body{background:#fff;color:#111;font:16px/24px sans-serif}
		button{font:inherit;background:#fff;color:#111}
		</style><button id="button">保存</button><div id="sample">可读性测试</div>`))
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 35*time.Second)
	defer cancel()
	s, err := Open(ctx, Options{Base: server.URL, Headless: true})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for _, tc := range []struct {
		name, selector, css, problem string
		measured, advice, review     int
	}{
		{"正常按钮", "#button", "", "", 1, 0, 0},
		{"空选择", ".missing", "", "未命中", 0, 0, 0},
		{"遮挡", "#button", "body:after{content:'';position:fixed;inset:0}", "遮挡", 1, 0, 0},
		{"隐藏", "#sample", "body{opacity:0}", "不可见", 0, 0, 0},
		{"裁剪", "#sample", "#sample{width:10px;overflow:hidden;white-space:nowrap}", "裁剪", 1, 0, 0},
		{"整页溢出", "#sample", "body{width:150vw}", "横向溢出", 1, 0, 0},
		{"滚动容器", "#sample", "#sample{width:20px;overflow:auto;white-space:nowrap}", "", 1, 0, 0},
		{"普通文字", "#sample", "#sample{color:white;background:#777}", "对比度", 1, 0, 0},
		{"大号粗体", "#sample", "#sample{color:white;background:#777;font:700 19px/29px sans-serif}", "", 1, 0, 0},
		{"透明文字", "#sample", "#sample{color:rgba(0,0,0,.25)}", "对比度", 1, 0, 0},
		{"背景合成", "#sample", "#sample{color:white;background:rgba(0,0,0,.3)}", "对比度", 1, 0, 0},
		{"排版建议", "#sample", "#sample{font:10px/11px sans-serif}", "", 1, 1, 0},
		{"渐变复核", "#sample", "#sample{background:linear-gradient(black,white)}", "", 0, 0, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := s.Navigate(server.URL); err != nil {
				t.Fatal(err)
			}
			if _, err := Eval[bool](s, `(()=>{const sheet=document.createElement('style');sheet.textContent=`+jsString(tc.css)+`;document.head.append(sheet);return true})()`); err != nil {
				t.Fatal(err)
			}
			r, err := s.InspectVisual(tc.selector, "body", tc.selector == "#button")
			if err != nil {
				t.Fatal(err)
			}
			if (tc.problem == "") != (len(r.Errors) == 0) || !strings.Contains(strings.Join(r.Errors, ";"), tc.problem) || r.Measured != tc.measured || len(r.Advice) != tc.advice || len(r.Review) != tc.review {
				t.Fatalf("预期 %q，报告 %+v", tc.problem, r)
			}
		})
	}
}
