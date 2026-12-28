package cartservice

import (
	"context"
	"crypto/hmac"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	cartdto "go_wp/internal/module/cart/dto"
	cartenums "go_wp/internal/module/cart/enums"
	projectcontract "go_wp/internal/module/project/contract"
	usercontract "go_wp/internal/module/user/contract"
)

const recentLimit = 8
const recentLifetime = 2 * time.Hour

// 身份只参与签名，不进入标签页保存的内容。切换访客或站点以后不能沿用上次授权。
func (c cookieCodec) recentSignature(owner usercontract.SavedOwner, body string) string {
	return c.sign(strings.Join([]string{"recent", owner.ProjectID, owner.SiteID, owner.GuestKey, strconv.FormatUint(owner.UserID, 10), body}, ":"))
}

// Recent 不写访问日志、账号或购物车，只把已确认的规格顺序与固定到期时间交回当前标签页。
func (s *Service) Recent(ctx context.Context, owner usercontract.SavedOwner, req *cartdto.RecentReq) (*cartdto.RecentResp, error) {
	if req == nil || s.features == nil || owner.ProjectID != req.ProjectID || uuid.Validate(owner.SiteID) != nil || uuid.Validate(owner.GuestKey) != nil || !s.features.Features(owner.ProjectID, owner.SiteID).Has(projectcontract.FeatureRecentlyViewed) {
		return nil, cartenums.SiteForbidden()
	}
	if len(req.VariantIDs) > 12 || len(req.History) > 1024 || len(s.codec.secret) == 0 {
		return nil, cartenums.Err(cartenums.ErrInvalidParam)
	}
	out := &cartdto.RecentResp{Currency: cartCurrency()}
	now := time.Now().UTC()
	expiry := now.Add(recentLifetime).Unix()
	var prior []string
	if req.History != "" {
		body, sig, found := strings.Cut(req.History, ".")
		if !found || !hmac.Equal([]byte(sig), []byte(s.codec.recentSignature(owner, body))) {
			return out, nil
		}
		values := strings.Split(body, ",")
		expires, err := strconv.ParseInt(values[0], 10, 64)
		if err != nil || expires <= now.Unix() || len(values) > recentLimit+1 {
			return out, nil
		}
		expiry, prior = expires, values[1:]
	} else if !req.Consent {
		return nil, cartenums.SiteForbidden()
	}
	ids := append(append([]string{}, req.VariantIDs...), prior...)
	rows, err := inspectProducts(ctx, s.product, owner, ids)
	if err != nil {
		return nil, err
	}
	seen := make(map[string]bool, recentLimit)
	next := []string{strconv.FormatInt(expiry, 10)}
	current := false
	for i, id := range ids {
		// 商品页可提供几种规格，只记第一种当前可售规格。按商品去重，重访移到最前。
		if current && i < len(req.VariantIDs) {
			continue
		}
		item := rows[id]
		if item == nil || item.ProductID == "" || seen[item.ProductID] || item.Path == "" || !item.CanAdd {
			continue
		}
		seen[item.ProductID] = true
		if i < len(req.VariantIDs) {
			current = true
		}
		next = append(next, id)
		out.Items = append(out.Items, cartdto.RecentProduct{Name: item.Name, Label: item.Label, Path: item.Path, UnitPrice: item.UnitPrice})
		if len(out.Items) == recentLimit {
			break
		}
	}
	body := strings.Join(next, ",")
	out.ExpiresUnix = expiry
	out.History = body + "." + s.codec.recentSignature(owner, body)
	return out, nil
}
