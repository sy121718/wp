package mailservice

import (
	"context"
	"strings"

	mailcontract "go_wp/internal/module/mail/contract"
	maildto "go_wp/internal/module/mail/dto"
	"go_wp/pkg/utils/money"
)

// ExpandProductCards 在编译前把 product_card 块就地替换为 raw 卡片 HTML。
// 商品事实经 mailcontract.ProductCardPort（组合根接线 product 模块）读取，mail 不 import product 内部。
// 未注入端口或商品不存在时展开为空（不阻断模板保存），并在节点里保留占位说明。
func (s *Service) ExpandProductCards(ctx context.Context, tree *TemplateTree) {
	if tree == nil {
		return
	}
	expandProductCardsNode(ctx, s.productCards, s.renderer, &tree.Root)
}

func expandProductCardsNode(ctx context.Context, port mailcontract.ProductCardPort, renderer MailRenderer, n *TemplateNode) {
	if n == nil {
		return
	}
	for i := range n.Children {
		expandProductCardsNode(ctx, port, renderer, &n.Children[i])
	}
	if n.Type != tplProductCard {
		return
	}
	n.Type = tplRaw
	n.Text = renderProductCardHTML(ctx, port, renderer, n.Attrs)
	n.Children = nil
}

// renderProductCardHTML 生成一张商品卡片；价格按分转元并保留两位小数（展示格式化在此处成 HTML 片段，值不落库）。
func renderProductCardHTML(ctx context.Context, port mailcontract.ProductCardPort, renderer MailRenderer, attrs map[string]string) string {
	if port == nil || attrs == nil || renderer == nil {
		return ""
	}
	productID := strings.TrimSpace(attrs["product_id"])
	if productID == "" {
		return ""
	}
	projectID := strings.TrimSpace(attrs["project_id"])
	facts, found, ferr := port.ProductCardFacts(ctx, projectID, productID)
	if ferr != nil || !found {
		return ""
	}
	priceCents, ok := money.YuanFloatToCentsChecked(facts.Price)
	if !ok {
		return ""
	}
	// HTML 由 Jet 片段渲染（Go 不拼界面 HTML）；这里只交事实。
	out, err := renderer.ProductCard(maildto.TemplateProductCardView{
		Title:      facts.Title,
		PriceCents: priceCents,
		Currency:   facts.Currency,
		ImageURL:   facts.ImageURL,
		URL:        facts.URL,
	})
	if err != nil {
		return ""
	}
	return out
}
