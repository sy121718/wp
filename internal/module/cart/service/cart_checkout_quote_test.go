package cartservice

import (
	"testing"
	"time"

	cartdto "go_wp/internal/module/cart/dto"
	cartenums "go_wp/internal/module/cart/enums"
	ordercontract "go_wp/internal/module/order/contract"
	"go_wp/pkg/facing"
)

func TestCheckoutQuoteConfirmationRejectsExpiryAndScope(t *testing.T) {
	s := &Service{codec: cookieCodec{secret: []byte("quote-test-secret")}}
	req := &cartdto.CartCheckoutReq{ProjectID: "project-a", CheckoutActorKey: "visitor-a"}
	quote := &ordercontract.CheckoutQuote{Currency: "CNY", Subtotal: 6000, Total: 6000}
	for _, test := range []struct {
		name, project, site, actor string
		expires                    time.Time
	}{
		{"expired", "project-a", "site-a", "visitor-a", time.Now().Add(-time.Second)},
		{"project", "project-b", "site-a", "visitor-a", time.Now().Add(time.Minute)},
		{"site", "project-a", "site-b", "visitor-a", time.Now().Add(time.Minute)},
		{"actor", "project-a", "site-a", "visitor-b", time.Now().Add(time.Minute)},
	} {
		t.Run(test.name, func(t *testing.T) {
			token, err := s.issueCheckoutQuoteToken(req, "site-a", quote, test.expires)
			if err != nil {
				t.Fatal(err)
			}
			input := *req
			input.ProjectID, input.CheckoutActorKey, input.QuoteToken = test.project, test.actor, token
			if err := s.verifyCheckoutQuoteToken(&input, test.site, quote); facing.KeyOf(err) != cartenums.ErrQuoteChanged {
				t.Fatalf("错误作用域或过期不得确认报价: %v", err)
			}
		})
	}
}
