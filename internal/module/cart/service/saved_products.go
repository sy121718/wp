package cartservice

import (
	"context"
	projectcontract "go_wp/internal/module/project/contract"
	"maps"
	"slices"
	"strings"

	"github.com/google/uuid"

	cartdto "go_wp/internal/module/cart/dto"
	cartenums "go_wp/internal/module/cart/enums"
	productcontract "go_wp/internal/module/product/contract"
	usercontract "go_wp/internal/module/user/contract"
)

// SavedService 组合本人清单与本站可售规格。清单不保存价格、库存、商品名称和已发布地址。
type SavedService struct {
	features projectcontract.FeatureReader
	lists    usercontract.SavedLists
	products productcontract.PurchaseQuotePort
}

func NewSavedService(lists usercontract.SavedLists, products productcontract.PurchaseQuotePort, features projectcontract.FeatureReader) *SavedService {
	return &SavedService{features: features, lists: lists, products: products}
}

type SavedBoard struct {
	WishlistEnabled, CompareEnabled bool
	ProjectID, Currency             string
	Anonymous, Overflow             bool
	Wishlist, Compare               []*SavedItem
	MoreWishlist, MoreCompare       int
	Attributes                      []SavedAttribute
}

type SavedItem struct {
	ProductID, VariantID, Name, Label, Brand, SKU, Path, State string
	Saved, Compared, PriceValid, CanAdd, Lowest                bool
	UnitPrice                                                  int64
	Quantity                                                   int
	Stock                                                      *int
	Known                                                      bool
	Options                                                    map[string]string
}
type SavedAttribute struct {
	Key       string
	Different bool
	Values    []string
}

func (s *SavedService) usable(owner usercontract.SavedOwner, project string) error {
	if s == nil || s.features == nil || s.lists == nil || s.products == nil || uuid.Validate(owner.SiteID) != nil || project == "" || project != owner.ProjectID {
		return cartenums.SiteForbidden()
	}
	return nil
}

func (s *SavedService) Change(ctx context.Context, owner usercontract.SavedOwner, req *cartdto.SavedChangeReq) error {
	if err := s.usable(owner, req.ProjectID); err != nil {
		return err
	}
	enabled := s.features.Features(owner.ProjectID, owner.SiteID)
	if !(req.List == "wishlist" && enabled.Has(projectcontract.FeatureWishlist) || req.List == "compare" && enabled.Has(projectcontract.FeatureCompare)) {
		return cartenums.SiteForbidden()
	}
	id := req.VariantID
	if req.Operation != "clear" {
		vid, err := uuid.Parse(id)
		if err != nil {
			return cartenums.Err(cartenums.ErrInvalidParam)
		}
		id = vid.String()
	}
	if req.Operation == "add" {
		products, err := inspectProducts(ctx, s.products, owner, []string{id})
		if err != nil {
			return err
		}
		if products[id] == nil || products[id].State == "unavailable" {
			return cartenums.Err(cartenums.ErrVariantNotFound)
		}
	}
	return s.lists.ChangeSavedProducts(ctx, owner, req.List, req.Operation, id)
}

func (s *SavedService) Board(ctx context.Context, owner usercontract.SavedOwner, req *cartdto.SavedQueryReq) (*SavedBoard, error) {
	if err := s.usable(owner, req.ProjectID); err != nil {
		return nil, err
	}
	enabled := s.features.Features(owner.ProjectID, owner.SiteID)
	wish := req.Wishlist && enabled.Has(projectcontract.FeatureWishlist)
	compare := req.Compare && enabled.Has(projectcontract.FeatureCompare)
	if !wish && !compare {
		return nil, cartenums.SiteForbidden()
	}
	saved, err := s.lists.SavedProducts(ctx, owner)
	if err != nil {
		return nil, err
	}
	if !wish {
		saved.Wishlist = nil
		saved.MoreWishlist = 0
	}
	if !compare {
		saved.Compare = nil
		saved.MoreCompare = 0
	}
	products, err := inspectProducts(ctx, s.products, owner, slices.Concat(saved.Compare, saved.Wishlist))
	if err != nil {
		return nil, err
	}
	out := &SavedBoard{WishlistEnabled: wish, CompareEnabled: compare, ProjectID: owner.ProjectID, Currency: cartCurrency(), Anonymous: owner.UserID == 0, Overflow: saved.Overflow, MoreWishlist: saved.MoreWishlist, MoreCompare: saved.MoreCompare}
	for _, id := range saved.Wishlist {
		p := products[id]
		p.Saved = true
		out.Wishlist = append(out.Wishlist, p)
	}
	for _, id := range saved.Compare {
		p := products[id]
		p.Compared = true
		out.Compare = append(out.Compare, p)
	}
	out.Attributes = compareItems(out.Compare)
	return out, nil
}

func inspectProducts(ctx context.Context, products productcontract.PurchaseQuotePort, owner usercontract.SavedOwner, ids []string) (map[string]*SavedItem, error) {
	items := make(map[string]*SavedItem, len(ids))
	var lines []productcontract.PurchaseLineReq
	for _, id := range ids {
		if _, ok := items[id]; ok {
			continue
		}
		items[id] = &SavedItem{VariantID: id, State: "unavailable"}
		lines = append(lines, productcontract.PurchaseLineReq{VariantID: id, Quantity: 1})
	}
	if len(lines) == 0 {
		return items, nil
	}
	quote, err := products.QuotePurchaseLines(ctx, productcontract.PurchaseScope{ProjectID: owner.ProjectID, SiteID: owner.SiteID, PublishedOnly: true, AllowUnavailable: true, CompareIndividually: true}, lines)
	if err != nil {
		return nil, err
	}
	if quote == nil || len(quote.Lines) != len(lines) {
		return nil, cartenums.Err(cartenums.ErrInternal)
	}
	for i, line := range quote.Lines {
		if line == nil || line.Variant == nil {
			return nil, cartenums.Err(cartenums.ErrInternal)
		}
		v := line.Variant
		if line.State == "unavailable" || !v.Published || !v.Enabled || v.VariantID != lines[i].VariantID || v.ProjectID != owner.ProjectID {
			continue
		}
		item := items[v.VariantID]
		item.ProductID, item.Name, item.Label, item.Brand, item.SKU = v.ProductID, v.ProductName, v.VariantLabel, v.BrandSnapshot, v.SKU
		if strings.HasPrefix(line.ActivePath, "/") && !strings.HasPrefix(line.ActivePath, "//") && !strings.ContainsAny(line.ActivePath, "\\\r\n\t") {
			item.Path = line.ActivePath
		}
		item.Options = v.OptionValues
		item.State, item.PriceValid, item.UnitPrice = line.State, line.PriceValid, line.UnitPrice
		item.Quantity, item.Stock, item.Known = line.Quantity, line.Available, line.AvailabilityKnown
		item.CanAdd = line.State == "purchasable" && line.PriceValid && line.Quantity > 0 && line.Quantity <= maxLineQuantity
	}
	return items, nil
}

// compareItems 的最低单价只比较有效报价，未知和零元不同。属性并集按键稳定排序。
func compareItems(items []*SavedItem) []SavedAttribute {
	keys := map[string]bool{}
	valid := 0
	var low int64
	for _, item := range items {
		if item.PriceValid {
			if valid == 0 || item.UnitPrice < low {
				low = item.UnitPrice
			}
			valid++
		}
		for k := range item.Options {
			keys[k] = true
		}
	}
	for _, item := range items {
		item.Lowest = valid >= 2 && item.PriceValid && item.UnitPrice == low
	}
	rows := make([]SavedAttribute, 0, len(keys))
	for _, key := range slices.Sorted(maps.Keys(keys)) {
		row := SavedAttribute{Key: key}
		var seen bool
		var first string
		for _, item := range items {
			value := item.Options[key]
			row.Values = append(row.Values, value)
			if item.State == "unavailable" {
				continue
			}
			if !seen {
				first = value
				seen = true
			} else if first != value {
				row.Different = true
			}
		}
		rows = append(rows, row)
	}
	return rows
}
