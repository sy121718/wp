package pipeline

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	_ "go_wp/internal/builder/extensions"
	"go_wp/pkg/builder"
	"go_wp/pkg/builder/core"
)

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
	matches := defaultsDocRe.FindAllStringSubmatch(string(raw), -1)
	if len(matches) != 13 {
		t.Fatalf("期望 defaults.sql 包含 13 套开箱默认模板，实际 %d 套", len(matches))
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
		collectNodeTypes(page.Root, seenTypes)
	}

	// 默认模板一律由通用基础组件 + 原子交互件 + collectionLoop 组成：
	// 列表/归档不再引用旧的商品/文章列表大组件，改由集合循环渲染。
	for _, want := range []string{
		"core.entityExtraSlot",
		"core.collectionLoop",
		"core.dialog",
		"core.cartIcon",
		"core.checkoutForm",
		"core.orderList",
		"core.userForms",
		"core.searchResults",
	} {
		if !seenTypes[want] {
			t.Fatalf("defaults.sql 模板套装缺少预期组件 %q，已包含: %v", want, seenTypes)
		}
	}
	if !strings.Contains(string(raw), `"relatedTo":"current"`) || !strings.Contains(string(raw), `"category":"current"`) {
		t.Fatal("defaults.sql 的商品/文章详情模板应开启 current 上下文关联筛选")
	}
}
