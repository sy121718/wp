//go:build uitest

// Package ui 是本仓的 UI 场景测试：用 pkg/test 驱动真实浏览器跑后台交互。
// 需要“服务以 debug 模式运行 + 本机 Chrome”，所以用 uitest 构建标签隔离，
// 默认 go test ./... 不会收集；显式运行：
//
//	go test -tags uitest ./public/test/ui -v
package ui_test

import (
	"context"
	"net/url"
	"os"
	"testing"
	"time"

	"go_wp/pkg/test/browser"
)

// baseURL 允许用 GOWP_TEST_BASE 指向别处；缺省是本机开发服务。
func baseURL() string {
	if v := os.Getenv("GOWP_TEST_BASE"); v != "" {
		return v
	}
	return "http://127.0.0.1:8080"
}

// TestAdminMenuSwitch 验证一次菜单换页：过渡生效、无页面级故障。
func TestAdminMenuSwitch(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	s, err := browser.Open(ctx, browser.Options{Base: baseURL(), Headless: true})
	if err != nil {
		t.Skipf("浏览器不可用：%v", err)
	}
	defer s.Close()
	if err := loginAdmin(s, "/admin/coupons"); err != nil {
		t.Skipf("服务不可用或非 debug 模式：%v", err)
	}

	expr := `(function(){
	  var a=Array.prototype.find.call(document.querySelectorAll('#subnav a'),function(n){return n.textContent.trim()==='全部订单';});
	  if(!a) return 'not-found';
	  a.click();
	  return 'clicked';
	})()`
	if err := s.ClickAndWait(expr, "全部订单", 1*time.Second); err != nil {
		t.Fatalf("菜单切换失败：%v", err)
	}

	doc, err := s.ReadDoc()
	if err != nil {
		t.Fatalf("读取页面观察结果失败：%v", err)
	}
	if doc.VT != "active" {
		t.Errorf("换页未走 View Transition：%q", doc.VT)
	}
	if issues := s.Issues(); len(issues) > 0 {
		t.Errorf("页面故障 %d 条，首条：%s %s（%s）", len(issues), issues[0].Kind, issues[0].URL, issues[0].Detail)
	}
}

func loginAdmin(s *browser.Session, target string) error {
	return s.Navigate(s.BaseURL() + "/admin/dev-login?to=" + url.QueryEscape(target))
}
