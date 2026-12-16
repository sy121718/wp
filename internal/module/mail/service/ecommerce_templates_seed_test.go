package mailservice

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	json "go_wp/pkg/jsonx"
)

var mailSeedRowRe = regexp.MustCompile(`(?s)\((\d+),\s*'((?:order_confirmed|order_shipped|order_refunded|cart_abandoned))',\s*'',\s*'[^']*',\s*'([^']*)',\s*'([^']*)',\s*'([^']*)',\s*'\{[^}]*\}',\s*\d+,\s*'[^']*',\s*NULL,\s*'(\{.*?\})'::jsonb,\s*'',\s*''\)`)

func TestEcommerceMailTemplatesSeedCompileAndRender(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "public", "schema", "tables", "mail_templates.sql"))
	if err != nil {
		t.Fatalf("读取 mail_templates.sql 失败: %v", err)
	}
	matches := mailSeedRowRe.FindAllStringSubmatch(string(raw), -1)
	if len(matches) != 4 {
		t.Fatalf("期望提取 4 条电商邮件种子模板，实际 %d 条", len(matches))
	}

	samples := map[string]struct {
		vars     map[string]any
		mustHTML []string
		mustText []string
	}{
		"order_confirmed": {
			vars: map[string]any{
				"name": "张三", "site_name": "严选商城", "order_no": "ORD-1001",
				"total_amount": "¥299.00", "item_summary": "机械键盘 x1", "order_url": "https://shop.test/orders/1001",
			},
			mustHTML: []string{"ORD-1001", "¥299.00", "https://shop.test/orders/1001"},
			mustText: []string{"ORD-1001", "¥299.00", "查看订单详情"},
		},
		"order_shipped": {
			vars: map[string]any{
				"name": "张三", "site_name": "严选商城", "order_no": "ORD-1001",
				"carrier": "顺丰速运", "tracking_no": "SF1234567890", "tracking_url": "https://track.test/SF1234567890",
			},
			mustHTML: []string{"SF1234567890", "顺丰速运", "https://track.test/SF1234567890"},
			mustText: []string{"SF1234567890", "顺丰速运", "实时追踪物流"},
		},
		"order_refunded": {
			vars: map[string]any{
				"name": "张三", "site_name": "严选商城", "order_no": "ORD-1001",
				"refund_amount": "¥299.00", "refund_reason": "七天无理由", "order_url": "https://shop.test/orders/1001",
			},
			mustHTML: []string{"ORD-1001", "¥299.00", "七天无理由", "https://shop.test/orders/1001"},
			mustText: []string{"ORD-1001", "¥299.00", "七天无理由"},
		},
		"cart_abandoned": {
			vars: map[string]any{
				"name": "张三", "site_name": "严选商城",
				"item_summary": "降噪耳机 x1", "cart_url": "https://shop.test/cart", "coupon_code": "WELCOME10",
			},
			mustHTML: []string{"降噪耳机 x1", "WELCOME10", "https://shop.test/cart"},
			mustText: []string{"降噪耳机 x1", "WELCOME10", "立即返回结算"},
		},
	}

	seenKeys := map[string]bool{}
	for _, m := range matches {
		key := m[2]
		subject := m[3]
		fallbackHTML := m[4]
		fallbackText := m[5]
		bodyJSON := m[6]
		seenKeys[key] = true

		var tree TemplateTree
		if err := json.Unmarshal([]byte(bodyJSON), &tree); err != nil {
			t.Fatalf("模板 %s body_json 反序列化失败: %v", key, err)
		}
		compiledHTML, compiledText, err := CompileTemplate(testRenderer, tree)
		if err != nil {
			t.Fatalf("模板 %s CompileTemplate 失败: %v", key, err)
		}
		if strings.TrimSpace(compiledHTML) == "" || strings.TrimSpace(compiledText) == "" {
			t.Fatalf("模板 %s 编译产物不得为空", key)
		}

		sample := samples[key]
		subOut, htmlOut, textOut, rerr := RenderTemplate(subject, compiledHTML, compiledText, sample.vars)
		if rerr != nil {
			t.Fatalf("模板 %s 编译产物 RenderTemplate 失败: %v", key, rerr)
		}
		_, fbHTMLOut, fbTextOut, fberr := RenderTemplate(subject, fallbackHTML, fallbackText, sample.vars)
		if fberr != nil {
			t.Fatalf("模板 %s 回退文案 RenderTemplate 失败: %v", key, fberr)
		}
		if strings.TrimSpace(subOut) == "" {
			t.Fatalf("模板 %s 标题渲染为空", key)
		}
		for _, want := range sample.mustHTML {
			if !strings.Contains(htmlOut, want) {
				t.Fatalf("模板 %s 编译 HTML 缺少 %q\nhtml=%s", key, want, htmlOut)
			}
			if !strings.Contains(fbHTMLOut, want) || !strings.Contains(fbTextOut, want) {
				t.Fatalf("模板 %s 回退渲染输出缺少 %q", key, want)
			}
		}
		for _, want := range sample.mustText {
			if !strings.Contains(textOut, want) {
				t.Fatalf("模板 %s 编译纯文本缺少 %q\ntext=%s", key, want, textOut)
			}
		}
	}

	if len(seenKeys) != 4 {
		t.Fatalf("期望覆盖全部 4 类电商模板，实际: %v", seenKeys)
	}
}
