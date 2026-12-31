package feature

import (
	"fmt"
	"testing"

	productdto "go_wp/internal/module/product/dto"
	productservice "go_wp/internal/module/product/service"
)

func TestCrossProjectAttributeAndTagPagination(t *testing.T) {
	f := newCrossRefFixture(t)
	if f == nil {
		return
	}
	ctx := t.Context()
	for _, project := range []string{f.projectID, f.otherProjectID} {
		for i, name := range []string{"山野", "山野咖啡", "海风"} {
			variation := i != 1
			key := fmt.Sprintf("axis-%d", i)
			if _, err := f.svc.CreateAttribute(ctx, &productdto.CreateAttributeReq{ProjectID: project, Name: name, Key: key, IsVariation: &variation, Sort: i}); err != nil {
				t.Fatal(err)
			}
			if _, err := f.svc.CreateTag(ctx, &productdto.CreateTagReq{ProjectID: project, Name: name, Slug: key, Kind: "manual", Sort: i}); err != nil {
				t.Fatal(err)
			}
		}
	}
	check := func(t *testing.T, svc *productservice.Service) {
		t.Helper()
		for _, tc := range []struct {
			keyword, variation string
			total              int64
			last               string
		}{{"", "", 3, "海风"}, {"山野", "", 2, "山野咖啡"}, {"山野", "1", 1, "山野"}, {"axis-1", "0", 1, "山野咖啡"}} {
			page, err := svc.QueryAttributes(ctx, &productdto.CatalogTaxonomyReq{ProjectID: f.projectID, Keyword: tc.keyword, Variation: tc.variation, Page: 99, Size: 1})
			if err != nil {
				t.Fatal(err)
			}
			if page.Total != tc.total || page.Page != int(tc.total) || len(page.Items) != 1 || page.Items[0].ProjectID != f.projectID || page.Items[0].Name != tc.last {
				t.Errorf("属性组 %+v 末页或总数错误，得到 %+v", tc, page)
			}
		}
		for _, tc := range []struct {
			keyword, kind string
			total         int64
			last          string
		}{{"", "", 3, "海风"}, {"山野", "manual", 2, "山野咖啡"}, {"山野", "rule", 0, ""}} {
			req := &productdto.ListTagReq{ProjectID: f.projectID, Keyword: tc.keyword, Kind: tc.kind, Page: max(1, int(tc.total)), Size: 1}
			n, err := svc.CountTags(ctx, req)
			if err != nil {
				t.Fatal(err)
			}
			rows, err := svc.ListTags(ctx, req)
			if err != nil {
				t.Fatal(err)
			}
			if n != tc.total || len(rows) != min(1, int(tc.total)) || len(rows) == 1 && (rows[0].ProjectID != f.projectID || rows[0].Name != tc.last) {
				t.Errorf("标签 %+v 末页或总数错误，得到 %d 行，末页 %+v", tc, n, rows)
			}
		}
	}
	t.Run("默认连接", func(t *testing.T) { check(t, f.svc) })
	t.Run("受限角色", func(t *testing.T) {
		withNonSuperProductService(t, f.db, func(svc *productservice.Service) error { check(t, svc); return nil })
	})
}
