package feature

import (
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"go_wp/pkg/web"
)

func TestTaxonomyRowTitlesUseEditRoutes(t *testing.T) {
	engine := newTaxonomyUIFixture(t)
	if engine == nil {
		t.Fatal("分类法迁移验收需要隔离 PostgreSQL")
	}
	links := regexp.MustCompile(`class="row-title-link" href="([^"]+)"`)
	for _, kind := range []string{"brands", "tags"} {
		t.Run(kind, func(t *testing.T) {
			path := "/admin/product-" + kind
			rec := httptest.NewRecorder()
			engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("列表响应 %d", rec.Code)
			}
			matches := links.FindAllStringSubmatch(rec.Body.String(), -1)
			if len(matches) == 0 {
				t.Fatal("列表缺少可编辑的标题链接")
			}
			for _, match := range matches {
				link, err := url.Parse(html.UnescapeString(match[1]))
				if err != nil {
					t.Fatal(err)
				}
				t.Logf("标题实际链接：%s", link.String())
				if link.Path != path+"/edit" || link.Query().Get("project") == "" || link.Query().Get("id") == "" || link.Query().Has("edit") {
					t.Fatalf("标题必须进入现行编辑入口并保留工程和实体：%s", link)
				}
			}
		})
	}
}

func TestProductMigrationPublishedArtifactFacts(t *testing.T) {
	f := newDetailFixture(t)
	if f == nil {
		t.Fatal("商品发布迁移验收需要隔离 PostgreSQL")
	}
	productID, _, _ := variantBrowserProduct(t, f)
	engine := web.New(nil)
	publishVariantBrowserPage(t, f, productID, engine)
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/detail", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("激活产物响应 %d", rec.Code)
	}
	body := rec.Body.String()
	if dir := os.Getenv("GOWP_PRODUCT_MIGRATION_EVIDENCE"); dir != "" {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "published-product.html"), rec.Body.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, fact := range []string{"<html", "5.67", "12.34", "9.99", "color", "size"} {
		if !strings.Contains(body, fact) {
			t.Fatalf("激活产物缺少商品事实 %q", fact)
		}
	}
	t.Log("已从隔离 ArtifactStore/PublicationStore 激活路径回读价格、对比价与两维选项产物；交互另由Chromium规格用例验证")
}
