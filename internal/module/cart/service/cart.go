package cartservice

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"github.com/google/uuid"
	commerceport "go_wp/internal/builder/commerceport"
	json "go_wp/pkg/jsonx"
	"net/url"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"time"

	cartcontract "go_wp/internal/module/cart/contract"
	cartdto "go_wp/internal/module/cart/dto"
	cartenums "go_wp/internal/module/cart/enums"
	ordercontract "go_wp/internal/module/order/contract"
	productcontract "go_wp/internal/module/product/contract"
	"go_wp/pkg/i18n"
)

func (s *Service) isCatalogMode(ctx context.Context, projectID string) bool {
	if s == nil || s.product == nil {
		return false
	}
	provider, ok := s.product.(commerceport.CommerceSettingsProvider)
	if !ok || provider == nil {
		return false
	}
	commerce, err := provider.CommerceSettings(ctx, projectID)
	return err == nil && commerce.CatalogMode
}

func cartCurrency() string {
	return i18n.GetDefaultCurrency()
}

func (s *Service) View(ctx context.Context, req *cartdto.CartViewReq) (res *cartdto.CartSnapshot, err error) {
	if req == nil {
		return nil, cartenums.Err(cartenums.ErrInvalidParam)
	}
	projectID := strings.TrimSpace(req.ProjectID)
	if projectID == "" {
		return nil, cartenums.Err(cartenums.ErrProjectRequired)
	}
	p, _ := s.codec.decode(req.Cookie)

	return s.snapshotOf(ctx, projectID, p, "", req.UserID, req.ShippingProgress)
}

func (s *Service) Add(ctx context.Context, req *cartdto.CartAddReq) (*cartdto.CartSnapshot, error) {
	if req == nil || req.Quantity < 1 || req.Quantity > maxLineQuantity {
		return nil, cartenums.Err(cartenums.ErrQuantityInvalid)
	}
	pid, vid, err := s.validateLine("", req.ProjectID, req.VariantID)
	if err != nil {
		return nil, err
	}
	if s.isCatalogMode(ctx, pid) {
		return nil, cartenums.Err(cartenums.ErrInvalidParam)
	}
	selections, err := cartSelections(req)
	if err != nil {
		return nil, err
	}
	p, _ := s.codec.decode(req.Cookie)
	found := -1
	for i, l := range p.I {
		if l.VariantID == vid && reflect.DeepEqual(l.Selections, selections) {
			found = i
			break
		}
	}
	if found >= 0 {
		if p.I[found].Quantity > maxLineQuantity-req.Quantity {
			return nil, cartenums.Err(cartenums.ErrQuantityTooMany)
		}
		p.I[found].Quantity += req.Quantity
	} else {
		if len(p.I) >= maxCartLines {
			return nil, cartenums.Err(cartenums.ErrCartFull)
		}
		p.I = append(p.I, cartPayloadLine{LineID: uuid.NewString(), VariantID: vid, Quantity: req.Quantity, Selections: selections})
	}
	changedID := p.I[len(p.I)-1].LineID
	if found >= 0 {
		changedID = p.I[found].LineID
	}
	snap, err := s.applyChange(ctx, pid, p, changedID, req.VisitorKey, req.UserID)
	if err != nil {
		return nil, err
	}
	return snap, nil
}
func (s *Service) SetQuantity(ctx context.Context, req *cartdto.CartSetQuantityReq) (*cartdto.CartSnapshot, error) {
	if req == nil || req.Quantity == nil || uuid.Validate(req.LineID) != nil {
		return nil, cartenums.Err(cartenums.ErrInvalidParam)
	}
	quantity := *req.Quantity
	if quantity < 0 || quantity > maxLineQuantity {
		return nil, cartenums.Err(cartenums.ErrQuantityInvalid)
	}
	pid := strings.TrimSpace(req.ProjectID)
	if pid == "" {
		return nil, cartenums.Err(cartenums.ErrProjectRequired)
	}
	p, _ := s.codec.decode(req.Cookie)
	found := false
	for _, l := range p.I {
		found = found || l.LineID == req.LineID
	}
	if !found {
		return nil, cartenums.Err(cartenums.ErrVariantNotFound)
	}
	if quantity > 0 && s.isCatalogMode(ctx, pid) {
		return nil, cartenums.Err(cartenums.ErrInvalidParam)
	}
	snap, err := s.applyChange(ctx, pid, p.withLine(req.LineID, quantity), req.LineID, req.VisitorKey, req.UserID)
	if err != nil {
		return nil, err
	}
	return snap, nil
}
func cartSelections(req *cartdto.CartAddReq) ([]productcontract.PurchaseSelectionReq, error) {
	out := append([]productcontract.PurchaseSelectionReq(nil), req.Selections...)
	if len(req.SelectionItemIDs) > 0 || len(req.SelectionVariantIDs) > 0 || len(req.SelectionQuantities) > 0 {
		if len(out) > 0 || len(req.SelectionItemIDs) != len(req.SelectionVariantIDs) || len(req.SelectionItemIDs) != len(req.SelectionQuantities) {
			return nil, cartenums.Err(cartenums.ErrInvalidParam)
		}
		for i, id := range req.SelectionItemIDs {
			n, e := strconv.Atoi(strings.TrimSpace(req.SelectionQuantities[i]))
			if e != nil || n < 0 {
				return nil, cartenums.Err(cartenums.ErrInvalidParam)
			}
			if n == 0 {
				continue
			}
			out = append(out, productcontract.PurchaseSelectionReq{ItemID: id, VariantID: req.SelectionVariantIDs[i], Quantity: n})
		}
	}
	if len(out) > 50 {
		return nil, cartenums.Err(cartenums.ErrInvalidParam)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].ItemID != out[j].ItemID {
			return out[i].ItemID < out[j].ItemID
		}
		return out[i].VariantID < out[j].VariantID
	})
	for i, c := range out {
		if uuid.Validate(c.ItemID) != nil || uuid.Validate(c.VariantID) != nil || c.Quantity < 1 || c.Quantity > 100000 {
			return nil, cartenums.Err(cartenums.ErrInvalidParam)
		}
		if i > 0 && c.ItemID == out[i-1].ItemID && c.VariantID == out[i-1].VariantID {
			return nil, cartenums.Err(cartenums.ErrInvalidParam)
		}
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out, nil
}

func (s *Service) Clear(ctx context.Context, req *cartdto.CartViewReq) (res *cartdto.CartSnapshot, err error) {
	if req == nil {
		return nil, cartenums.Err(cartenums.ErrInvalidParam)
	}
	projectID := strings.TrimSpace(req.ProjectID)
	if projectID == "" {
		return nil, cartenums.Err(cartenums.ErrProjectRequired)
	}
	return s.applyChange(ctx, projectID, cartPayload{V: cartCookieVersion}, "", req.VisitorKey, req.UserID)
}

func (s *Service) applyChange(ctx context.Context, projectID string, p cartPayload, changedID, visitor string, userID *uint64) (res *cartdto.CartSnapshot, err error) {

	cookie, err := s.codec.encode(p)
	if err != nil {
		return nil, err
	}
	if len(cookie) > maxCookieBytes {
		return nil, cartenums.Err(cartenums.ErrCartFull)
	}

	snap, serr := s.snapshotOf(ctx, projectID, p, cookie, userID, false)
	if serr == nil {
		for _, line := range snap.Items {
			if line.LineID != changedID {
				continue
			}
			if line.State == "unavailable" {
				return nil, cartenums.Err(cartenums.ErrVariantNotFound)
			}
			if !line.PriceValid {
				return nil, cartenums.Err(cartenums.ErrQuantityInvalid)
			}
			if line.Available != nil && line.Quantity > *line.Available {
				return nil, cartenums.Err(cartenums.ErrOutOfStock)
			}
		}
		s.recordCartSnapshot(ctx, projectID, visitor, userID, snap)
	}
	return snap, serr
}

func (s *Service) validateLine(_ string, projectID, variantID string) (pid, vid string, err error) {
	pid = strings.TrimSpace(projectID)
	if pid == "" {
		return "", "", cartenums.Err(cartenums.ErrProjectRequired)
	}
	vid = strings.TrimSpace(variantID)
	if vid == "" {
		return "", "", cartenums.Err(cartenums.ErrVariantRequired)
	}
	return pid, vid, nil
}

func (s *Service) quoteCartLines(ctx context.Context, projectID string, lines []cartPayloadLine) (*productcontract.PurchaseQuote, error) {
	input := make([]productcontract.PurchaseLineReq, 0, len(lines))
	for _, l := range lines {
		input = append(input, productcontract.PurchaseLineReq{LineID: l.LineID, VariantID: l.VariantID, Quantity: l.Quantity, Selections: l.Selections})
	}
	return s.product.QuotePurchaseLines(ctx, productcontract.PurchaseScope{ProjectID: projectID, SiteID: SiteScopeFromContext(ctx).SiteID, PublishedOnly: true}, input)
}
func (s *Service) snapshotOf(ctx context.Context, projectID string, p cartPayload, cookie string, userID *uint64, progress bool) (*cartdto.CartSnapshot, error) {
	lines := p.cartLines()
	res := &cartdto.CartSnapshot{ProjectID: projectID, Items: []*cartdto.CartItem{}, Currency: cartCurrency(), Cookie: cookie, Empty: len(lines) == 0, CanCheckout: len(lines) > 0}
	if len(lines) == 0 {
		return res, nil
	}
	input := make([]productcontract.PurchaseLineReq, 0, len(lines))
	for _, line := range lines {
		input = append(input, productcontract.PurchaseLineReq{LineID: line.LineID, VariantID: line.VariantID, Quantity: line.Quantity, Selections: line.Selections})
	}
	quote, err := s.product.QuotePurchaseLines(ctx, productcontract.PurchaseScope{ProjectID: projectID, SiteID: SiteScopeFromContext(ctx).SiteID, PublishedOnly: true, AllowUnavailable: true}, input)
	if err != nil {
		return nil, err
	}
	res.PricedLines = quote
	res.Total = quote.Subtotal
	for i, q := range quote.Lines {
		if q.State != "purchasable" || !q.PriceValid {
			res.CanCheckout = false
		}
		sn := q.Variant
		line := lines[i]
		item := &cartdto.CartItem{State: q.State, PriceValid: q.PriceValid, AvailabilityKnown: q.AvailabilityKnown, CanChangeQuantity: q.CanChangeQuantity, CanDelete: true, LineID: line.LineID, VariantID: line.VariantID, Quantity: line.Quantity, Selections: line.Selections, Purchase: q.Snapshot, MinimumQuantity: q.Snapshot.MinimumQuantity, ProductID: sn.ProductID, ProductName: sn.ProductName, VariantLabel: sn.VariantLabel, SKU: sn.SKU, UnitPrice: q.UnitPrice, LineTotal: q.LineTotal, Available: q.Available, MaxQuantity: maxLineQuantity}
		if q.State == "unavailable" {
			item.VariantID = ""
			item.Selections = nil
		}
		if q.Available != nil {
			item.HasAvailabilityBound = true
			item.AvailabilityBound = *q.Available
		}
		if q.Available != nil && *q.Available < item.MaxQuantity {
			item.MaxQuantity = *q.Available
		}
		res.Items = append(res.Items, item)
		res.ItemCount += line.Quantity
	}
	res.LineCount = len(res.Items)
	res.PayableTotal = res.Total
	if err = s.fillRuleDiscount(ctx, projectID, userID, progress, res); err != nil {
		return nil, err
	}
	return res, nil
}

// fillRuleDiscount 用订单模块的同一评估器试算有效价格行；读取失败必须传播。
// 失效行保留在列表中，但不得进入合计与优惠计算。
func (s *Service) fillRuleDiscount(ctx context.Context, projectID string, userID *uint64, progress bool, res *cartdto.CartSnapshot) error {
	if res == nil {
		return nil
	}
	res.PayableTotal = res.Total
	if s == nil || s.orders == nil || len(res.Items) == 0 {
		return nil
	}
	items := make([]ordercontract.OrderItemReq, 0, len(res.Items))
	for _, it := range res.Items {
		if it == nil || !it.PriceValid || it.Quantity <= 0 {
			continue
		}
		items = append(items, ordercontract.OrderItemReq{LineID: it.LineID, VariantID: it.VariantID, Quantity: it.Quantity, Selections: it.Selections})
	}
	if len(items) == 0 {
		return nil
	}
	priced := &productcontract.PurchaseQuote{}
	if res.PricedLines != nil {
		for _, q := range res.PricedLines.Lines {
			if q.PriceValid {
				priced.Lines = append(priced.Lines, q)
				priced.Subtotal += q.LineTotal
			}
		}
	}
	siteID := SiteScopeFromContext(ctx).SiteID
	progress = progress && res.CanCheckout && s.showShippingProgress(projectID, siteID)
	quote, err := s.orders.QuoteCartPricing(ctx, &ordercontract.CartPricingReq{ShippingProgress: progress, ProjectID: projectID, SiteID: siteID, UserID: userID, Items: items, PurchaseQuote: priced})
	if err != nil {
		return err
	}
	if quote == nil {
		return nil
	}
	res.CouponName = quote.CouponName
	res.AutomaticCoupon = quote.AutomaticCoupon
	res.CouponDiscount = quote.CouponDiscount
	res.MembershipDiscount = quote.MembershipDiscount
	res.RuleDiscount = quote.RulesDiscount
	res.FreeShipping = quote.FreeShipping
	res.PayableTotal = quote.Total
	if progress && res.Currency == quote.Currency {
		res.ShippingProgress = shippingProgress(quote.Total, quote.ShippingBase, quote.ShippingThreshold, quote.ShippingTotal)
	}
	return nil
}

const (
	cartCookieVersion = 3

	maxCartLines = 20

	maxLineQuantity = 999

	maxCookieBytes = 3500
)

type cartPayload struct {
	V int               `json:"v"`
	T int64             `json:"t"`
	I []cartPayloadLine `json:"i"`
}

type cartPayloadLine struct {
	LineID     string                                 `json:"id"`
	Selections []productcontract.PurchaseSelectionReq `json:"s,omitempty"`
	VariantID  string                                 `json:"v"`
	Quantity   int                                    `json:"q"`
}

type cookieCodec struct {
	secret []byte
}

func (c cookieCodec) encode(p cartPayload) (string, error) {
	if p.V == 0 {
		p.V = cartCookieVersion
	}
	if p.T == 0 {
		p.T = time.Now().Unix()
	}
	for i := range p.I {
		if p.I[i].LineID == "" {
			p.I[i].LineID = uuid.NewString()
		}
	}
	b, err := json.Marshal(p)
	if err != nil {
		return "", err
	}
	body := base64.RawURLEncoding.EncodeToString(b)
	return body + "." + c.sign(body), nil
}

func (c cookieCodec) sign(body string) string {
	m := hmac.New(sha256.New, c.secret)
	m.Write([]byte(body))
	return hex.EncodeToString(m.Sum(nil)[:16])
}

func (c cookieCodec) decode(raw string) (p cartPayload, ok bool) {
	empty := cartPayload{V: cartCookieVersion}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return empty, false
	}
	if len(raw) > maxCookieBytes {
		return empty, false
	}
	parts := strings.Split(raw, ".")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return empty, false
	}

	if !hmac.Equal([]byte(parts[1]), []byte(c.sign(parts[0]))) {
		return empty, false
	}
	b, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return empty, false
	}
	var decoded cartPayload
	if err = json.Unmarshal(b, &decoded); err != nil {
		return empty, false
	}
	if decoded.V != cartCookieVersion {
		return empty, false
	}
	if decoded.T <= 0 {
		return empty, false
	}
	now := time.Now().Unix()
	if now < decoded.T || now-decoded.T > int64(cartcontract.CartCookieMaxAgeSeconds) {
		return empty, false
	}
	seen := map[string]bool{}
	for _, line := range decoded.I {
		if uuid.Validate(line.LineID) != nil || seen[line.LineID] {
			return empty, false
		}
		seen[line.LineID] = true
	}
	lines := normalizeLines(decoded.I)
	if len(lines) > maxCartLines {

		return empty, false
	}
	return cartPayload{V: cartCookieVersion, I: lines}, true
}

func normalizeLines(in []cartPayloadLine) []cartPayloadLine {
	out := make([]cartPayloadLine, 0, len(in))
	for _, l := range in {
		if l.VariantID == "" || l.Quantity < 1 || l.Quantity > maxLineQuantity {
			continue
		}
		out = append(out, l)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
func (p cartPayload) cartLines() []cartPayloadLine { return normalizeLines(p.I) }
func (p cartPayload) withLine(lineID string, quantity int) cartPayload {
	out := make([]cartPayloadLine, 0, len(p.I))
	for _, l := range p.I {
		if l.LineID == lineID {
			if quantity == 0 {
				continue
			}
			l.Quantity = quantity
		}
		out = append(out, l)
	}
	return cartPayload{V: cartCookieVersion, T: p.T, I: out}
}
func (p cartPayload) lineOf(lineID string) int {
	for _, l := range p.I {
		if l.LineID == lineID {
			return l.Quantity
		}
	}
	return 0
}

func buildAttribution(c cartdto.TrackCookies, userAgent string, now time.Time) *ordercontract.Attribution {
	cur := parseTrackKV(c.Current)
	fst := parseTrackKV(c.First)
	sess := parseTrackKV(c.Session)
	vis := parseTrackKV(c.Visitor)
	trail := parseTrail(c.Trail, now)
	if len(cur) == 0 && len(fst) == 0 && len(sess) == 0 && len(trail) == 0 {
		return nil
	}

	attr := &ordercontract.Attribution{
		SourceType: kv(cur, "t"),
		Referrer:   kv(cur, "r"),
		UTM:        utmOf(cur),
		Ad: ordercontract.AdInfo{
			GCLID:   kv(cur, "id_gclid"),
			FBCLID:  kv(cur, "id_fbclid"),
			TTCLID:  kv(cur, "id_ttclid"),
			MSCLKID: kv(cur, "id_msclkid"),
			ClickID: kv(cur, "cid"),
		},
		Session: ordercontract.SessionInfo{
			Entry:           kv(sess, "e"),
			Pages:           atoiSafe(kv(sess, "p")),
			Count:           atoiSafe(kv(vis, "n")),
			StartTime:       unixRFC3339(kv(sess, "st")),
			DurationSeconds: durationFrom(kv(sess, "st"), now),
		},
		Device: ordercontract.DeviceInfo{

			Type:      kv(sess, "d"),
			UserAgent: strings.TrimSpace(userAgent),
			Screen:    kv(sess, "sc"),
		},
		First: ordercontract.FirstTouch{
			SourceType: kv(fst, "t"),
			Referrer:   kv(fst, "r"),
			UTM:        utmOf(fst),
			Landing:    kv(fst, "rp"),
			At:         unixRFC3339(kv(fst, "ts")),
		},

		Landing: kv(fst, "rp"),
		Trail:   trail,
	}
	return attr
}

func utmOf(m map[string]string) ordercontract.UTMInfo {
	return ordercontract.UTMInfo{
		Source:   kv(m, "s"),
		Medium:   kv(m, "m"),
		Campaign: kv(m, "c"),
		Content:  kv(m, "n"),
		Term:     kv(m, "k"),
		ID:       kv(m, "i"),
	}
}

func kv(m map[string]string, key string) string {
	if m == nil {
		return ""
	}
	return strings.TrimSpace(m[key])
}

func parseTrackKV(raw string) map[string]string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	out := make(map[string]string, 8)
	for _, seg := range strings.Split(raw, "&") {
		idx := strings.Index(seg, "=")
		if idx <= 0 {
			continue
		}
		key := seg[:idx]
		val, err := url.QueryUnescape(seg[idx+1:])
		if err != nil {

			val = seg[idx+1:]
		}
		out[key] = val
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func parseTrail(raw string, now time.Time) []ordercontract.TrailPage {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	decoded, err := url.QueryUnescape(raw)
	if err != nil {
		return nil
	}
	var rows [][]any
	if jerr := json.Unmarshal([]byte(decoded), &rows); jerr != nil {
		return nil
	}
	type entry struct {
		path  string
		title string
		at    int64
	}
	entries := make([]entry, 0, len(rows))
	for _, r := range rows {
		if len(r) < 3 {
			continue
		}
		p, _ := r[0].(string)
		t, _ := r[1].(string)
		ts, _ := r[2].(float64)
		if strings.TrimSpace(p) == "" {
			continue
		}
		entries = append(entries, entry{path: p, title: t, at: int64(ts)})
	}
	if len(entries) == 0 {
		return nil
	}
	out := make([]ordercontract.TrailPage, 0, len(entries))
	for i, e := range entries {
		var secs int
		if i+1 < len(entries) {
			secs = int(entries[i+1].at - e.at)
		} else {
			secs = int(now.Unix() - e.at)
		}
		if secs < 0 {
			secs = 0
		}
		out = append(out, ordercontract.TrailPage{
			URL:     e.path,
			Title:   e.title,
			At:      unixRFC3339(strconv.FormatInt(e.at, 10)),
			Seconds: secs,
		})
	}
	return out
}

func unixRFC3339(s string) string {
	sec := atoi64Safe(s)
	if sec <= 0 {
		return ""
	}
	return time.Unix(sec, 0).UTC().Format(time.RFC3339)
}

func durationFrom(start string, now time.Time) int {
	sec := atoi64Safe(start)
	if sec <= 0 {
		return 0
	}
	d := int(now.Unix() - sec)
	if d < 0 {
		return 0
	}
	return d
}

func atoiSafe(s string) int {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		return 0
	}
	return n
}

func atoi64Safe(s string) int64 {
	n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	if err != nil {
		return 0
	}
	return n
}

func (s *Service) Quote(ctx context.Context, req *cartdto.CartAddReq) (*cartdto.CartQuoteResp, error) {
	if req == nil {
		return nil, cartenums.Err(cartenums.ErrInvalidParam)
	}
	pid, vid, err := s.validateLine("", req.ProjectID, req.VariantID)
	if err != nil {
		return nil, err
	}
	selections, err := cartSelections(req)
	if err != nil {
		return nil, err
	}
	quote, err := s.quoteCartLines(ctx, pid, []cartPayloadLine{{VariantID: vid, Quantity: req.Quantity, Selections: selections}})
	if err != nil {
		return nil, err
	}
	return &cartdto.CartQuoteResp{PurchaseLineQuote: quote.Lines[0], Currency: cartCurrency()}, nil
}
