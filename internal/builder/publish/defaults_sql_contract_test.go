package pipeline

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	_ "go_wp/internal/builder/extensions"
	"go_wp/internal/templates"
	"go_wp/pkg/builder"
	"go_wp/pkg/builder/core"
)

type defaultsStubContentResolver struct{}

func (defaultsStubContentResolver) ResolveString(field string) (string, error) {
	switch {
	case strings.Contains(field, "Image"), strings.Contains(field, "image"), strings.Contains(field, "logo"), strings.Contains(field, "Avatar"):
		return "/static/img/store/prod-pour-over.webp", nil
	case strings.Contains(field, "price"), strings.Contains(field, "Price"):
		return "268.00", nil
	case strings.Contains(field, "rating"):
		return "4.9", nil
	default:
		return "素物器所示范内容", nil
	}
}

type defaultsStubCollectionResolver struct{}

func (defaultsStubCollectionResolver) ResolveCollection(_ context.Context, source string, _ map[string]string) ([]map[string]any, error) {
	if strings.Contains(source, "product") {
		return []map[string]any{
			{"name": "素物手冲咖啡礼盒", "priceRange": "398.00", "defaultImage": "/static/img/store/prod-pour-over.webp", "categoryName": "手冲器具"},
		}, nil
	}
	return []map[string]any{
		{"title": "三分钟读懂手冲水温", "excerpt": "从研磨度到闷蒸时间，轻松冲出一杯干净回甘的手冲咖啡。", "featuredImage": "/static/img/store/blog-pour-over-guide.webp", "category": "冲煮指南"},
	}, nil
}

var defaultsDocRe = regexp.MustCompile(`v_doc\s*:=\s*'([^']+)'::jsonb`)

func collectNodeTypes(nodes []*core.Node, seen map[string]bool) {
	for _, n := range nodes {
		if n == nil {
			continue
		}
		seen[n.Type] = true
		collectNodeTypes(n.Children, seen)
	}
}

func TestDefaultsSQLDocumentsParseAndValidate(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "public", "schema", "defaults.sql"))
	if err != nil {
		t.Fatalf("读取 defaults.sql 失败: %v", err)
	}
	content := string(raw)
	for _, forbidden := range []string{"placehold.co", "placeholder.png"} {
		if strings.Contains(content, forbidden) {
			t.Fatalf("defaults.sql 不得再包含旧占位图 %q", forbidden)
		}
	}

	matches := defaultsDocRe.FindAllStringSubmatch(content, -1)
	if len(matches) != 40 {
		t.Fatalf("期望 defaults.sql 包含 40 套开箱默认模板（18 基础 + 11 页眉 + 11 页脚），实际 %d 套", len(matches))
	}

	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatalf("加载嵌入组件模板集失败: %v", err)
	}

	seenTypes := map[string]bool{}
	for idx, m := range matches {
		doc := m[1]
		page, perr := builder.ParsePage([]byte(doc))
		if perr != nil {
			t.Fatalf("模板 #%d ParsePage 失败: %v\ndoc=%s", idx+1, perr, doc)
		}
		if verr := builder.ValidatePage(page); verr != nil {
			t.Fatalf("模板 #%d ValidatePage 失败: %v\ndoc=%s", idx+1, verr, doc)
		}
		compiled, cerr := builder.Compile(page,
			builder.WithComponentSet(set),
			builder.WithContentResolver(defaultsStubContentResolver{}),
			builder.WithCollectionResolver(defaultsStubCollectionResolver{}),
		)
		if cerr != nil {
			t.Fatalf("模板 #%d Compile 失败: %v\ndoc=%s", idx+1, cerr, doc)
		}
		if strings.TrimSpace(compiled.HTML) == "" {
			t.Fatalf("模板 #%d 编译 HTML 为空", idx+1)
		}
		collectNodeTypes(page.Root, seenTypes)
	}

	// 默认模板一律由通用基础组件 + 原子交互件 + collectionLoop 组成。
	for _, want := range []string{
		"core.announcementbar",
		"core.brandlogo",
		"core.social_buttons",
		"core.entityExtraSlot",
		"core.collectionLoop",
		"core.dialog",
		"core.cartIcon",
		"core.checkoutForm",
		"core.orderList",
		"core.userForms",
		"core.searchResults",
		"core.hamburger",
		"core.languages",
		"core.statusbadgefx",
		"core.dockmenu",
		"core.marquee",
	} {
		if !seenTypes[want] {
			t.Fatalf("defaults.sql 模板套装缺少预期组件 %q，已包含: %v", want, seenTypes)
		}
	}
	if !strings.Contains(content, `"relatedTo":"current"`) || !strings.Contains(content, `"category":"current"`) {
		t.Fatal("defaults.sql 的商品/文章详情模板应开启 current 上下文关联筛选")
	}
}
