package architecture

import (
	"go/parser"
	"go/token"
	"testing"
)

// 用同一套生产扫描规则验证职责边界，独立服务调用和错误分支都允许留在控制器。
func TestControllerHandlersStayOrchestrationOnly(t *testing.T) {
	for _, tc := range []struct {
		name, src     string
		infra, paging bool
	}{
		{"编排多个独立服务", `
import "go_wp/pkg/web"
import "go_wp/pkg/binding"
import pg "go_wp/pkg/pagination"
func (h *Handle) List(c *web.Ctx) (web.Result, error) {
	q, err := binding.Query[Query](c)
	if err != nil { return nil, err }
	ctx := c.Request().Context()
	users, err := h.users.List(ctx, q)
	if err != nil { return nil, err }
	tags, err := h.tags.List(ctx)
	if err != nil { return nil, err }
	sites, err := h.sites.List(ctx)
	if err != nil { return nil, err }
	teams, err := h.teams.List(ctx)
	if err != nil { return nil, err }
	var page pg.Page = users.Pagination
	return c.View("list", &Result{Users:users.Items, Tags:tags, Sites:sites, Teams:teams, Pagination:page}), nil
}`, false, false},
		{"直接查库", `import db "database/sql"
func lookup(c *web.Ctx, conn *db.DB) { conn.QueryContext(c.Request().Context(), "SELECT 1") }`, true, false},
		{"数据库驱动", `import _ "github.com/jackc/pgx/v5/stdlib"`, true, false},
		{"越层访问模型", `import m "go_wp/internal/module/mail/model"`, true, false},
		{"私有函数归一分页", `import p "go_wp/pkg/pagination"
func bounds() { p.NormalizeLimitOffset(10, 0, 20, 100) }`, false, true},
		{"泛型构造分页", `import p "go_wp/pkg/pagination"
func rows() { p.NewResult[int](nil, 0, 1, 20) }`, false, true},
		{"点导入分页", `import . "go_wp/pkg/pagination"
func rows() { NewPage(0, 1, 20) }`, false, true},
		{"手工偏移", `func offset(page, size int) int { return (page - 1) *
size }`, false, true},
		{"同名服务调用", `import pg "go_wp/pkg/pagination"
func list(svc Service) pg.Page { pg := svc; return pg.NewPage() }`, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, err := parser.ParseFile(token.NewFileSet(), "sample.go", "package sample\n"+tc.src, 0)
			if err != nil {
				t.Fatal(err)
			}
			if got := len(controllerInfraViolations(f)) > 0; got != tc.infra {
				t.Errorf("直接访问基础设施 = %t，期望 %t", got, tc.infra)
			}
			if got := len(controllerPaginationMath(f)) > 0; got != tc.paging {
				t.Errorf("计算分页 = %t，期望 %t", got, tc.paging)
			}
		})
	}
}
