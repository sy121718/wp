package orderservice

import (
	"context"
	"strconv"
	"strings"

	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	productcontract "go_wp/internal/module/product/contract"
	projectcontract "go_wp/internal/module/project/contract"
	sysconfigcontract "go_wp/internal/module/sysconfig/contract"

	"go_wp/pkg/i18n"
	"go_wp/pkg/utils"
)

type OrderCreateSources struct {
	Projects projectcontract.ProjectLister
	Catalog  interface {
		ListVariantOptions(context.Context, *productcontract.ListVariantOptionReq) ([]*productcontract.VariantOptionResp, error)
	}
	Availability productcontract.VariantAvailabilityLookupPort
	Dict         sysconfigcontract.DictReader
}

const (
	orderCreateDefaultRows = 2

	orderCreateMaxRows = 20
)

func (s OrderCreateSources) Load(ctx context.Context, query *orderdto.OrderCreatePageQuery, lang string) (*orderdto.OrderNewPageResp, error) {
	form := orderdto.OrderNewFormResp{
		ProjectID:        strings.TrimSpace(query.Project),
		CandidateKeyword: strings.TrimSpace(query.Keyword),

		RequestID: utils.NewTimeOrderedID(),
		// 账单地址默认同收货地址（绝大多数代客单只有一套地址）；
		// 取消勾选才展开账单地址表单，由 ui/showif.js 按 sameBilling 求值。
		SameBilling: true,
	}
	form.Items = make([]orderdto.OrderNewItemRow, orderCreateRowCount(query.Rows))
	projects, loadErr := s.Projects.List(ctx)
	if loadErr != nil {
		return nil, loadErr
	}
	selected := projectcontract.PickSelected(form.ProjectID, projects)
	var candidates []orderdto.SkuOptionResp
	if s.Catalog != nil && selected != "" {
		skus, cerr := s.Catalog.ListVariantOptions(ctx, &productcontract.ListVariantOptionReq{
			ProjectID: selected,
			Keyword:   form.CandidateKeyword,
		})
		if cerr != nil {
			return nil, cerr
		}
		candidates, cerr = s.candidateViews(ctx, selected, skus)
		if cerr != nil {
			return nil, cerr
		}
	}
	var countries []sysconfigcontract.CountryOption
	var currencies []sysconfigcontract.DictOption
	if s.Dict != nil {
		var err error
		countries, err = s.Dict.ListCountryOptions(ctx, lang)
		if err != nil {
			return nil, err
		}
		currencies, err = s.Dict.ListDictOptions(ctx, currencyDictType)
		if err != nil {
			return nil, err
		}
	}
	shipCountries := countryOptionViews(countries, form.Ship.Country)
	billCountries := countryOptionViews(countries, form.Bill.Country)

	view := &orderdto.OrderNewPageResp{
		Projects:         projects,
		SelectedProject:  selected,
		NoProject:        len(projects) == 0,
		FormReady:        selected != "",
		CandidateKeyword: form.CandidateKeyword,
		Candidates:       candidates,
		CandidateCount:   len(candidates),
		CatalogCurrency:  i18n.GetDefaultCurrency(),
		ItemRows:         toOrderNewItemRows(form.Items),
		MaxRows:          orderCreateMaxRows,

		ShipCountries: shipCountries,
		BillCountries: billCountries,

		CurrencyOptions: currencyOptionViews(currencies, form.Currency),

		Form: form,
	}
	return view, nil
}

const currencyDictType = "currency"

func currencyOptionViews(currencies []sysconfigcontract.DictOption, submitted string) []orderdto.CountryOptionResp {
	def := strings.ToUpper(strings.TrimSpace(i18n.GetDefaultCurrency()))
	selected := strings.ToUpper(strings.TrimSpace(submitted))
	if selected == "" {
		selected = def
	}
	out := make([]orderdto.CountryOptionResp, 0, len(currencies)+2)
	out = append(out, orderdto.CountryOptionResp{
		Label:     def,
		Selected:  selected == "",
		IsDefault: true,
	})
	hit := false
	for _, o := range currencies {
		code := strings.ToUpper(strings.TrimSpace(o.Code))
		if code == "" {
			continue
		}
		label := strings.TrimSpace(o.Label)
		if label == "" {
			label = code
		}
		if code == selected {
			hit = true
		}
		out = append(out, orderdto.CountryOptionResp{Code: code, Label: label, Selected: code == selected})
	}
	if !hit && selected != "" {

		out = append(out, orderdto.CountryOptionResp{Code: selected, Label: selected, Selected: true})
	}
	return out
}

func countryOptionViews(countries []sysconfigcontract.CountryOption, submitted string) []orderdto.CountryOptionResp {
	selected := orderdto.NormalizeCountryCode(submitted)
	if selected == "" {
		selected = orderdto.NormalizeCountryCode(i18n.GetDefaultCountry())
	}
	out := make([]orderdto.CountryOptionResp, 0, len(countries)+2)
	out = append(out, orderdto.CountryOptionResp{Selected: selected == ""})
	hit := false
	for _, o := range countries {
		code := strings.TrimSpace(o.Code)
		if code == "" {
			continue
		}
		label := strings.TrimSpace(o.Label)
		if label == "" {
			label = code
		}
		matched := selected != "" && strings.EqualFold(code, selected)
		hit = hit || matched
		out = append(out, orderdto.CountryOptionResp{Code: code, Label: label, Selected: matched})
	}
	if selected != "" && !hit {
		out = append(out, orderdto.CountryOptionResp{Code: selected, Label: selected, Selected: true})
	}
	return out
}

func (s OrderCreateSources) candidateViews(ctx context.Context, projectID string,
	skus []*productcontract.VariantOptionResp) ([]orderdto.SkuOptionResp, error) {
	avail := map[string]int{}
	if s.Availability != nil && len(skus) > 0 {
		ids := make([]string, 0, len(skus))
		for _, sku := range skus {
			if sku != nil && sku.VariantID != "" {
				ids = append(ids, sku.VariantID)
			}
		}
		if len(ids) > 0 {

			quantities, err := s.Availability.VariantAvailabilities(ctx, projectID, ids)
			if err != nil {
				return nil, err
			}
			avail = quantities
		}
	}

	out := make([]orderdto.SkuOptionResp, 0, len(skus))
	for _, sku := range skus {
		if sku == nil || sku.VariantID == "" {
			continue
		}
		n, hasAvail := avail[sku.VariantID]
		out = append(out, orderdto.SkuOptionResp{
			ID:           sku.VariantID,
			ProductName:  sku.ProductName,
			SKUCode:      sku.SKUCode,
			Price:        sku.Price,
			HasAvailable: hasAvail,
			Available:    n,
		})
	}
	return out, nil
}

func orderCreateRowCount(raw string) int {
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || n < 1 {
		return orderCreateDefaultRows
	}
	if n > orderCreateMaxRows {
		return orderCreateMaxRows
	}
	return n
}

// OrderCreateReqFromForm 把已绑定的表单投影成 service 请求，并收集字段级错误词条 key。
func OrderCreateReqFromForm(form *orderdto.AdminOrderCreateFormReq) (*orderdto.CreateOrderReq, map[string]string) {
	fieldErrs := map[string]string{}

	if form.CustomerEmail == "" {
		fieldErrs["customerEmail"] = orderenums.ErrCustomerEmailRequired
	} else if !strings.Contains(form.CustomerEmail, "@") || len(form.CustomerEmail) < 3 {
		fieldErrs["customerEmail"] = orderenums.ErrCustomerEmailInvalid
	}

	if form.ItemsTooMany {
		fieldErrs["items"] = orderenums.ErrItemLimitExceeded
	} else if len(form.Items) == 0 {
		fieldErrs["items"] = orderenums.ErrItemsRequired
	}

	shippingTotal, shipErr := orderdto.ParseYuanCents(form.ShippingTotal)
	if shipErr != nil {
		fieldErrs["shippingTotal"] = orderenums.OrderNewFieldShipTotalInvalid
	}

	billing := form.Billing
	if form.CopyShippingToBilling() {
		billing = form.Shipping
	}

	provision := form.ProvisionAccount()

	requestID := form.RequestID
	if requestID == "" {
		requestID = utils.NewTimeOrderedID()
	}

	return &orderdto.CreateOrderReq{
		ProjectID:             form.ProjectID,
		CustomerEmail:         form.CustomerEmail,
		CustomerName:          form.CustomerName,
		CustomerPhone:         form.CustomerPhone,
		Items:                 form.Items,
		Shipping:              form.Shipping,
		Billing:               billing,
		PaymentMethod:         form.PaymentMethod,
		PaymentMethodTitle:    form.PaymentMethodTitle,
		Currency:              form.Currency,
		ShippingTotal:         shippingTotal,
		CouponCode:            form.CouponCode,
		Remark:                form.Remark,
		AdminNote:             form.AdminNote,
		RequestID:             requestID,
		ProvisionGuestAccount: &provision,
	}, fieldErrs
}

func toOrderNewItemRows(in []orderdto.OrderNewItemRow) []orderdto.OrderNewItemRowResp {
	out := make([]orderdto.OrderNewItemRowResp, 0, len(in))
	for _, r := range in {
		out = append(out, orderdto.OrderNewItemRowResp{VariantID: r.VariantID, Quantity: r.Quantity})
	}
	return out
}
