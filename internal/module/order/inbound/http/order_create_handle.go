package orderhttp

import (
	"net/http"
	"sort"
	"strconv"
	"strings"

	"go_wp/internal/middleware/builtin"
	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	productdto "go_wp/internal/module/product/dto"
	projectcontract "go_wp/internal/module/project/contract"
	sysconfigcontract "go_wp/internal/module/sysconfig/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/i18n"
	"go_wp/pkg/response"
	"go_wp/pkg/utils"
	"go_wp/pkg/web"
	"go_wp/pkg/web/safepath"
)

// OrderNewPageTemplate 是代客建单页模板。
const OrderNewPageTemplate = "admin/order/order_new.html"

const (
	orderCreateDefaultRows = 2

	orderCreateMaxRows = 20
)

func (h *Handle) OrderCreatePage(c *web.Ctx) (web.Result, error) {
	query, err := binding.Query[orderdto.OrderCreatePageQuery](c)
	if err != nil {
		return nil, err
	}
	form := orderdto.OrderNewFormResp{
		ProjectID:        strings.TrimSpace(query.Project),
		CandidateKeyword: strings.TrimSpace(query.Keyword),

		RequestID: utils.NewTimeOrderedID(),
		// 账单地址默认同收货地址（绝大多数代客单只有一套地址）；
		// 取消勾选才展开账单地址表单，由 ui/showif.js 按 sameBilling 求值。
		SameBilling: true,
	}
	form.Items = make([]orderdto.OrderNewItemRow, orderCreateRowCount(query.Rows))
	return h.orderCreatePageResult(c, form, ""), nil
}

// orderCreatedBackURL 按实体事实生成建单后的回列表链接（保留工程与订单上下文）。
func orderCreatedBackURL(projectID string, res *orderdto.CreateOrderResp) string {
	params := map[string]string{"project": projectID}
	if res != nil && res.ID != 0 {
		params["orderId"] = strconv.FormatUint(res.ID, 10)
	}
	return safepath.WithParams("/admin/orders", params)
}

func (h *Handle) OrderCreateSubmit(c *web.Ctx) (web.Result, error) {
	c.SetHeader("Cache-Control", "no-store")
	// 代客建单是普通表单写：显式表单入口只读 body，失败交本域 HTML 出口；
	// 扁平地址前缀与明细行的装配由 DTO 的 Normalize 显式完成。
	form, err := binding.Form[orderdto.AdminOrderCreateFormReq](c)
	if err != nil {
		return nil, facing.WithStatus(facing.New(orderenums.ErrInvalidParam), http.StatusBadRequest)
	}
	form.Normalize()
	req, fieldErrs := orderCreateReqFromForm(form)
	if len(fieldErrs) > 0 {
		return nil, createFormFieldError(fieldErrs)
	}

	req.IPAddress = c.ClientIP()
	req.UserAgent = c.Request().UserAgent()
	req.CreateBy = builtin.CurrentUserID(c)

	res, err := h.svc.CreateAdminOrder(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}

	// 成功：结论片段带上按实体事实生成的下一步链接，前端按声明导航。
	return c.Fragment("admin/order/components/order_write_result.html", map[string]any{"Key": "ordCreated", "Href": orderCreatedBackURL(req.ProjectID, res)}), nil
}

// createFormFieldError 把字段级校验错误收成一条业务失败事实：
// 词条取自字段级 key，模板逐条取词，不在 Go 里拼成品句。
func createFormFieldError(fieldErrs map[string]string) error {
	keys := make([]string, 0, len(fieldErrs))
	for name := range fieldErrs {
		keys = append(keys, name)
	}
	sort.Strings(keys)
	items := make([]facing.BlockedItem, 0, len(keys))
	for _, name := range keys {
		items = append(items, facing.BlockedItem{ID: name, ReasonKey: fieldErrs[name]})
	}
	return &orderBulkRejectedError{items: items}
}

func (h *Handle) orderCreatePageResult(c *web.Ctx, form orderdto.OrderNewFormResp, pageErr string) web.Result {
	ctx := c.Request().Context()

	projects, loadErr := h.projects.List(ctx)
	loadFailed := loadErr != nil
	if loadFailed {

		projects = nil
		pageErr = firstNonEmpty(pageErr, orderFacingError(c, loadErr))
	}

	selected := projectcontract.PickSelected(form.ProjectID, projects)

	noProject := !loadFailed && len(projects) == 0
	formReady := !loadFailed && !noProject

	var candidates []orderdto.SkuOptionResp
	candidateErr := ""
	if h.catalog != nil && selected != "" {
		skus, cerr := h.catalog.ListVariantOptions(ctx, &productdto.ListVariantOptionReq{
			ProjectID: selected,
			Keyword:   form.CandidateKeyword,
		})
		if cerr != nil {
			candidateErr = orderFacingError(c, cerr)
		} else {
			candidates = h.candidateViews(c, selected, skus)
		}
	}

	if len(form.Items) == 0 {

		form.Items = []orderdto.OrderNewItemRow{{}}
	}

	countries := h.countryList(c)
	shipCountries := countryOptionViews(countries, form.Ship.Country)
	billCountries := countryOptionViews(countries, form.Bill.Country)

	view := &orderdto.OrderNewPageResp{
		Projects:        projects,
		SelectedProject: selected,
		LoadFailed:      loadFailed,
		NoProject:       noProject,
		FormReady:       formReady,

		CandidateKeyword: form.CandidateKeyword,
		Candidates:       candidates,
		CandidateCount:   len(candidates),
		CandidateError:   candidateErr,
		ItemRows:         toOrderNewItemRows(form.Items),
		MaxRows:          orderCreateMaxRows,

		ShipCountries: shipCountries,
		BillCountries: billCountries,

		CurrencyOptions: currencyOptionViews(h.currencyList(c), form.Currency),

		Err: pageErr,

		Form: form,
		Echo: couponEcho(c),
	}
	return c.View(OrderNewPageTemplate, view)
}

func (h *Handle) countryList(c *web.Ctx) []sysconfigcontract.CountryOption {
	if h.dict == nil {
		return nil
	}
	opts, err := h.dict.ListCountryOptions(c.Request().Context(), response.RequestLanguage(c))
	if err != nil {
		return nil
	}
	return opts
}

func (h *Handle) currencyList(c *web.Ctx) []sysconfigcontract.DictOption {
	if h.dict == nil {
		return nil
	}
	opts, err := h.dict.ListDictOptions(c.Request().Context(), currencyDictType)
	if err != nil {
		return nil
	}
	return opts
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
		Selected:  selected == "" || selected == def,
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
	if !hit && selected != def {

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

func (h *Handle) candidateViews(c *web.Ctx, projectID string,
	skus []*productdto.VariantOptionResp) []orderdto.SkuOptionResp {
	avail := map[string]int{}
	if h.availability != nil && len(skus) > 0 {
		ids := make([]string, 0, len(skus))
		for _, sku := range skus {
			if sku != nil && sku.VariantID != "" {
				ids = append(ids, sku.VariantID)
			}
		}
		if len(ids) > 0 {

			if quantities, err := h.availability.VariantAvailabilities(c.Request().Context(), projectID, ids); err == nil {
				avail = quantities
			}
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
	return out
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

// orderCreateReqFromForm 把已绑定的表单投影成 service 请求，并收集字段级错误词条 key。
func orderCreateReqFromForm(form *orderdto.AdminOrderCreateFormReq) (*orderdto.CreateOrderReq, map[string]string) {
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
