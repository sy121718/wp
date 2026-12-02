package mailservice

import (
	"context"
	"strings"
	"testing"

	mailcontract "go_wp/internal/module/mail/contract"
)

type fakeCardPort struct{}

func (fakeCardPort) ProductCardFacts(_ context.Context, _, id string) (mailcontract.ProductCardFacts, bool, error) {
	if id != "7" {
		return mailcontract.ProductCardFacts{}, false, nil
	}
	return mailcontract.ProductCardFacts{
		Title: "红茶礼盒", Price: 128.00, Currency: "CNY",
		ImageURL: "https://img.example.com/tea.png", URL: "https://shop.example.com/p/7",
	}, true, nil
}

func TestExpandProductCards(t *testing.T) {
	s := NewService(nil, "")
	s.SetProductCardPort(fakeCardPort{})
	tree := TemplateTree{Schema: 1, Root: TemplateNode{
		Key: "root", Type: tplBody, Children: []TemplateNode{{
			Key: "s1", Type: tplSection, Children: []TemplateNode{{
				Key: "c1", Type: tplColumn, Children: []TemplateNode{
					{Key: "card1", Type: tplProductCard, Attrs: map[string]string{"product_id": "7"}},
				},
			}},
		}},
	}}
	s.ExpandProductCards(context.Background(), &tree)
	html, text, err := CompileTemplate(tree)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"红茶礼盒", "CNY 128.00", "https://shop.example.com/p/7"} {
		if !strings.Contains(html, want) {
			t.Fatalf("卡片 HTML 缺少 %q：\n%s", want, html)
		}
	}
	if !strings.Contains(text, "红茶礼盒") {
		t.Fatalf("卡片文本缺少标题：%s", text)
	}
}

// TestExpandProductCardsWithoutPort 未接线端口时卡片展开为空，不阻断编译。
func TestExpandProductCardsWithoutPort(t *testing.T) {
	s := NewService(nil, "")
	card := TemplateNode{Key: "card1", Type: tplProductCard, Attrs: map[string]string{"product_id": "7"}}
	tree := TemplateTree{Schema: 1, Root: TemplateNode{
		Key: "root", Type: tplBody,
		Children: []TemplateNode{
			{Key: "body", Type: tplSection, Children: []TemplateNode{
				{Key: "col", Type: tplColumn, Children: []TemplateNode{card}},
			}},
		},
	}}
	s.ExpandProductCards(context.Background(), &tree)
	if _, _, err := CompileTemplate(tree); err != nil {
		t.Fatalf("未接线端口不应阻断编译: %v", err)
	}
}

func TestFormatPrice(t *testing.T) {
	if got := formatPrice(128, "CNY"); got != "CNY 128.00" {
		t.Fatalf("got %q", got)
	}
	if got := formatPrice(0.05, ""); got != "0.05" {
		t.Fatalf("got %q", got)
	}
	if got := formatPrice(12.34, "USD"); got != "USD 12.34" {
		t.Fatalf("got %q", got)
	}
}
