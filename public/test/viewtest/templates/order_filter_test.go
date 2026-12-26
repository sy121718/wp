package templates

import (
	"strings"
	"testing"

	orderdto "go_wp/internal/module/order/dto"
	"go_wp/pkg/pagination"
	"golang.org/x/net/html"
)

func TestAftersaleFiltersRenderCountsAndSelection(t *testing.T) {
	for _, status := range []string{"", "approved", "received", "requested", "rejected"} {
		t.Run("status="+status, func(t *testing.T) {
			doc := templateDOM(t, "admin/order/aftersales.html", map[string]any{
				"Projects": groupDProjects(), "SelectedProject": "pr1", "req_path": "/admin/returns",
				"Query":  orderdto.AftersaleWorkbenchQuery{Status: status, Stage: "post_complete", ServiceTypes: []string{"exchange", "gift"}},
				"Counts": map[string]int64{"approved": 12, "received": 3, "requested": 0},
				"Rows":   []orderdto.AftersaleRow{}, "Page": pagination.NewPage(0, 1, 20),
			})
			controls := peAll(doc, func(n *html.Node) bool {
				return peEl(n, "input") && peUp(n, func(parent *html.Node) bool { return peAttr(parent, "id") == "as-filters" }) != nil
			})
			want := map[string]string{"": "全部", "approved": "待仓库处理 (12)", "received": "待退款 (3)", "completed": "已完成", "cancelled": "已作废"}
			if status == "requested" {
				want[status] = "待确认"
			}
			if status == "rejected" {
				want[status] = "已拒绝"
			}
			checked := map[string][]string{}
			for _, n := range controls {
				name, v := peAttr(n, "name"), peAttr(n, "value")
				if peHasAttr(n, "checked") {
					checked[name] = append(checked[name], v)
				}
				if name != "status" {
					continue
				}
				label, ok := want[v]
				if !ok || peAttr(n, "type") != "radio" || strings.TrimSpace(peText(n.Parent)) != label {
					t.Fatalf("售后选项 %q 显示 %q，预期 %q", v, peText(n.Parent), label)
				}
				delete(want, v)
			}
			if len(want) > 0 || len(checked["status"]) != 1 || checked["status"][0] != status ||
				strings.Join(checked["stage"], ",") != "post_complete" || strings.Join(checked["serviceType"], ",") != "exchange,gift" {
				t.Fatalf("缺少选项 %v，选中项 %v", want, checked)
			}
		})
	}
}
