package templates

import (
	"strings"
	"testing"
)

func TestProductRatingPanelUsesIndependentPermissions(t *testing.T) {
	for _, tc := range []struct {
		name        string
		perms       map[string]bool
		add, delete bool
	}{
		{"无评分权限", map[string]bool{}, false, false},
		{"显式拒绝", map[string]bool{"product:rating_add": false, "product:rating_delete": false}, false, false},
		{"仅新增", map[string]bool{"product:rating_add": true}, true, false},
		{"仅删除", map[string]bool{"product:rating_delete": true}, false, true},
		{"新增和删除", map[string]bool{"product:rating_add": true, "product:rating_delete": true}, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := groupDData(map[string]any{
				"Rating": groupDProductRow().Rating,
				"canAccess": func(path string, method ...string) bool {
					return (tc.add && path == "/api/product/rating/add") ||
						(tc.delete && path == "/api/product/rating/delete") ||
						path == "/api/product/update"
				},
			})
			out, err := render(t, groupDSet(t), "admin/product/components/product_rating_panel.html", data, groupDRenderScope())
			if err != nil {
				t.Fatal(err)
			}
			for endpoint, allowed := range map[string]bool{"add": tc.add, "delete": tc.delete} {
				if strings.Contains(out, `method="post" action="/api/product/rating/`+endpoint+`"`) != allowed {
					t.Fatalf("评分 %s 入口与独立权限不一致：%s", endpoint, out)
				}
			}
			for _, want := range []string{`id="product-ratings-p1"`, `data-product-rating="4.5">4.50</span>`, "</section>"} {
				if !strings.Contains(out, want) {
					t.Fatalf("评分区域缺少 %q", want)
				}
			}
		})
	}
}

func TestProductRatingPanelFormatsWithoutScript(t *testing.T) {
	for _, tc := range []struct {
		score float64
		want  string
	}{{4, "4.00"}, {4.5, "4.50"}, {5, "5.00"}, {0, "0.00"}, {3.1950000000000003, "3.20"}, {4.125, "4.12"}} {
		rating := groupDProductRow().Rating
		rating.Rating = tc.score
		out, err := render(t, groupDSet(t), "admin/product/components/product_rating_panel.html", groupDData(map[string]any{"Rating": rating}), groupDRenderScope())
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out, ">"+tc.want+"</span>") {
			t.Errorf("评分 %v 应直接渲染为 %s", tc.score, tc.want)
		}
	}
}
