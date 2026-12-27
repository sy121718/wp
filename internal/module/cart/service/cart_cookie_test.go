package cartservice

import (
	"encoding/base64"
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"
	"testing"
	"time"

	cartcontract "go_wp/internal/module/cart/contract"
)

const testSecret = "cart-cookie-test-secret"

func TestCartCookieRejectsExpiredPayload(t *testing.T) {
	c := newTestCodec()
	expired := cartPayload{
		V: cartCookieVersion,
		T: time.Now().Unix() - int64(cartcontract.CartCookieMaxAgeSeconds) - 1,
		I: []cartPayloadLine{{VariantID: "11111111-1111-1111-1111-111111111111", Quantity: 1}},
	}
	raw, err := c.encode(expired)
	if err != nil {
		t.Fatalf("编码失败: %v", err)
	}
	if _, ok := c.decode(raw); ok {
		t.Fatal("超过有效期的 cookie 必须判废")
	}
}

func newTestCodec() cookieCodec { return cookieCodec{secret: []byte(testSecret)} }

func TestCartCookieRoundTrip(t *testing.T) {
	c := newTestCodec()
	payload := cartPayload{V: cartCookieVersion, I: []cartPayloadLine{
		{VariantID: "11111111-1111-1111-1111-111111111111", Quantity: 2},
		{VariantID: "22222222-2222-2222-2222-222222222222", Quantity: 1},
	}}
	raw, err := c.encode(payload)
	if err != nil {
		t.Fatalf("编码失败: %v", err)
	}
	got, ok := c.decode(raw)
	if !ok {
		t.Fatal("自己签发的 cookie 应当可以通过校验")
	}
	if len(got.I) != 2 || got.I[0].Quantity != 2 || got.I[1].VariantID != payload.I[1].VariantID {
		t.Fatalf("往返后内容不一致: %+v", got.I)
	}
}

func TestCartCookieRejectsTamperedPayload(t *testing.T) {
	c := newTestCodec()
	raw, err := c.encode(cartPayload{V: cartCookieVersion, I: []cartPayloadLine{
		{VariantID: "11111111-1111-1111-1111-111111111111", Quantity: 1},
	}})
	if err != nil {
		t.Fatalf("编码失败: %v", err)
	}
	parts := strings.Split(raw, ".")
	if len(parts) != 2 {
		t.Fatalf("cookie 值形状不对: %s", raw)
	}

	body, derr := base64.RawURLEncoding.DecodeString(parts[0])
	if derr != nil {
		t.Fatalf("解出载荷失败: %v", derr)
	}
	var p cartPayload
	if jerr := json.Unmarshal(body, &p); jerr != nil {
		t.Fatalf("反序列化失败: %v", jerr)
	}
	p.I[0].Quantity = 99
	edited, merr := json.Marshal(p)
	if merr != nil {
		t.Fatalf("序列化失败: %v", merr)
	}
	forged := base64.RawURLEncoding.EncodeToString(edited) + "." + parts[1]

	if _, ok := c.decode(forged); ok {
		t.Fatal("篡改过载荷的 cookie 必须判废（签名是唯一的防篡改依据）")
	}
}

func TestCartCookieRejectsForeignSecret(t *testing.T) {
	issuer := cookieCodec{secret: []byte("another-deployment-secret")}
	raw, err := issuer.encode(cartPayload{V: cartCookieVersion, I: []cartPayloadLine{
		{VariantID: "11111111-1111-1111-1111-111111111111", Quantity: 1},
	}})
	if err != nil {
		t.Fatalf("编码失败: %v", err)
	}
	if _, ok := newTestCodec().decode(raw); ok {
		t.Fatal("别处签发的 cookie 不该被本部署接受")
	}
}

func TestCartCookieRejectsVersionMismatch(t *testing.T) {
	c := newTestCodec()
	raw, err := c.encode(cartPayload{V: cartCookieVersion + 1})
	if err != nil {
		t.Fatalf("编码失败: %v", err)
	}
	if _, ok := c.decode(raw); ok {
		t.Fatal("版本不符的 cookie 必须判废，而不是按当前格式硬解")
	}
}

func TestCartCookieGarbageIsInvalid(t *testing.T) {
	c := newTestCodec()
	for _, in := range []string{
		"", "   ", "not-a-cookie", "a.b.c", "!!!.###", strings.Repeat("x", maxCookieBytes+10),
	} {
		p, ok := c.decode(in)
		if ok {
			t.Fatalf("非法输入 %q 不该通过校验", in)
		}
		if len(p.I) != 0 {
			t.Fatalf("判废时必须返回空购物车，实际 %+v", p.I)
		}
	}
}

func TestCartCookiePreservesDifferentLineIdentities(t *testing.T) {
	c := newTestCodec()
	raw, err := c.encode(cartPayload{V: cartCookieVersion, I: []cartPayloadLine{
		{VariantID: "11111111-1111-1111-1111-111111111111", Quantity: 2},
		{VariantID: "11111111-1111-1111-1111-111111111111", Quantity: 3},
	}})
	if err != nil {
		t.Fatalf("编码失败: %v", err)
	}
	got, ok := c.decode(raw)
	if !ok {
		t.Fatal("应当通过校验")
	}
	if len(got.I) != 2 || got.I[0].LineID == got.I[1].LineID || got.I[0].Quantity != 2 || got.I[1].Quantity != 3 {
		t.Fatalf("同变体不同配置行不得丢失稳定身份: %+v", got.I)
	}
}

func TestCartCookieNormalizeDropsInvalidLines(t *testing.T) {
	c := newTestCodec()
	raw, err := c.encode(cartPayload{V: cartCookieVersion, I: []cartPayloadLine{
		{VariantID: "", Quantity: 3},
		{VariantID: "11111111-1111-1111-1111-111111111111", Quantity: 0},
		{VariantID: "22222222-2222-2222-2222-222222222222", Quantity: -5},
		{VariantID: "33333333-3333-3333-3333-333333333333", Quantity: maxLineQuantity + 1},
		{VariantID: "44444444-4444-4444-4444-444444444444", Quantity: 2},
	}})
	if err != nil {
		t.Fatalf("编码失败: %v", err)
	}
	got, ok := c.decode(raw)
	if !ok {
		t.Fatal("应当通过校验")
	}
	if len(got.I) != 1 {
		t.Fatalf("只有第 5 行合法，实际 %+v", got.I)
	}
	if got.I[0].VariantID != "44444444-4444-4444-4444-444444444444" {
		t.Fatalf("保留的行不对: %+v", got.I[0])
	}
}

func TestCartCookieRejectsTooManyLines(t *testing.T) {
	c := newTestCodec()
	lines := make([]cartPayloadLine, 0, maxCartLines+1)
	for i := 0; i <= maxCartLines; i++ {

		lines = append(lines, cartPayloadLine{
			VariantID: fmt.Sprintf("11111111-1111-1111-1111-%012d", i),
			Quantity:  1,
		})
	}
	raw, err := c.encode(cartPayload{V: cartCookieVersion, I: lines})
	if err != nil {
		t.Fatalf("编码失败: %v", err)
	}
	if _, ok := c.decode(raw); ok {
		t.Fatal("超过行数上限的 cookie 必须整体判废：截断会让访客以为东西都在")
	}
}

func TestCartPayloadWithLine(t *testing.T) {
	a := "11111111-1111-1111-1111-111111111111"
	b := "22222222-2222-2222-2222-222222222222"
	base := cartPayload{V: cartCookieVersion, I: []cartPayloadLine{{LineID: a, VariantID: a, Quantity: 1}}}

	if got := base.withLine(b, 3); len(got.I) != 1 {
		t.Fatalf("改量不能新增客户端任意身份行: %+v", got.I)
	}
	if got := base.withLine(a, 7); len(got.I) != 1 || got.I[0].Quantity != 7 {
		t.Fatalf("改数量失败: %+v", got.I)
	}
	if got := base.withLine(a, 0); len(got.I) != 0 {
		t.Fatalf("数量 0 应当移除该行: %+v", got.I)
	}
	if got := base.withLine(b, 0); len(got.I) != 1 {
		t.Fatalf("移除不存在的行不该影响其它行: %+v", got.I)
	}
	if got := base.lineOf(a); got != 1 {
		t.Fatalf("lineOf 取数量失败: %d", got)
	}
	if got := base.lineOf(b); got != 0 {
		t.Fatalf("不在车里的变体应当返回 0: %d", got)
	}
}

func TestCartCookieEmptyPayloadIsValid(t *testing.T) {
	c := newTestCodec()
	raw, err := c.encode(cartPayload{V: cartCookieVersion})
	if err != nil {
		t.Fatalf("编码失败: %v", err)
	}
	if strings.TrimSpace(raw) == "" {
		t.Fatal("空购物车也要有一个可回写的 cookie 值")
	}
	got, ok := c.decode(raw)
	if !ok {
		t.Fatal("空购物车的 cookie 必须能通过校验（否则清空后每次请求都会判废）")
	}
	if len(got.I) != 0 {
		t.Fatalf("空购物车不该有行: %+v", got.I)
	}
}
