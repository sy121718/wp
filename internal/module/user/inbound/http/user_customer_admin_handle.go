package userhttp

import (
	userservice "go_wp/internal/module/user/service"
	"strconv"
	"strings"
	"time"

	"net/http"

	membershipcontract "go_wp/internal/module/membership/contract"
	ordercontract "go_wp/internal/module/order/contract"
	projectcontract "go_wp/internal/module/project/contract"
	usercontract "go_wp/internal/module/user/contract"
	userdto "go_wp/internal/module/user/dto"
	userenums "go_wp/internal/module/user/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/response"
	"go_wp/pkg/utils"
	"go_wp/pkg/utils/sitetz"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

const customerDayLayout = "2006-01-02"

const userCustomerErrScene = "user_customer_write"

type CustomerHandle struct {
	svc usercontract.CustomerAdminPort

	// 客户页用：订单摘要、工程筛选与会员/增长/分层/RFM/cohort 读口。
	orders          ordercontract.CustomerOrderSummaryReader
	projects        projectcontract.ProjectLister
	membership      membershipcontract.Reader
	growth          ordercontract.CustomerGrowthReader
	search          userservice.CustomerSearch
	rfm             ordercontract.CustomerRfmReader
	cohort          ordercontract.CustomerCohortReader
	activity        ordercontract.CustomerActivityReader
	membershipTiers membershipcontract.TierAdminPort
}

// CustomerPagePorts 是客户页所需端口；只在装配页面路由时传。
type CustomerPageWiring struct {
	Orders   ordercontract.CustomerOrderSummaryReader
	Projects projectcontract.ProjectLister
	Ports    CustomerPagePorts
}

// NewCustomerHandle 构造客户控制器。
const (
	userCustomerCreateDrawerTemplate = "admin/user/drawers/customer_form.html"
	userCustomerCreateResultTemplate = "admin/user/components/customer_created.html"
)

func NewCustomerHandle(svc usercontract.CustomerAdminPort, pages ...CustomerPageWiring) *CustomerHandle {
	h := &CustomerHandle{svc: svc, search: userservice.CustomerSearch{Customers: svc}}
	if len(pages) > 0 {
		d := pages[0]
		h.orders, h.projects = d.Orders, d.Projects
		h.membership, h.growth = d.Ports.Membership, d.Ports.Growth
		h.rfm, h.cohort = d.Ports.Rfm, d.Ports.Cohort
		h.activity = d.Ports.Activity
		h.membershipTiers = d.Ports.MembershipTiers
		h.search.Projects = d.Projects
		h.search.Assignments = d.Ports.MembershipAdmin
		h.search.Orders = userservice.CustomerOrderFilters{CustomerSegmentReader: d.Ports.Segments, CustomerRfmReader: d.Ports.Rfm, CustomerActivityReader: d.Ports.Activity}
		h.search.IncludeTiers = d.Ports.MembershipTiers != nil
	}
	return h
}

func (h *CustomerHandle) ListCustomers(c *web.Ctx) {
	query, err := binding.ParseQuery[userdto.CustomerListQuery](c)
	if err != nil {
		pageview.FailParam(c, userCustomerErrScene)
		return
	}
	req := &userdto.CustomerListReq{
		Keyword:       strings.TrimSpace(query.Keyword),
		Status:        customerQueryStatus(query.Status),
		EmailVerified: customerQueryEmailVerified(query.EmailVerified),
		Offset:        customerQueryInt(query.Offset, 0),
		Limit:         customerQueryInt(query.Limit, 0),
	}
	from, ferr := customerDayStart(query.RegisteredFrom)
	if ferr != nil {
		pageview.FailStatus(c, http.StatusBadRequest, userCustomerErrScene, facing.New(userenums.ErrInvalidParam))
		return
	}
	to, terr := customerDayEnd(query.RegisteredTo)
	if terr != nil {
		pageview.FailStatus(c, http.StatusBadRequest, userCustomerErrScene, facing.New(userenums.ErrInvalidParam))
		return
	}
	req.RegisteredFrom, req.RegisteredTo = utils.NewJSONTimePtr(from), utils.NewJSONTimePtr(to)

	res, err := h.svc.ListCustomers(c.Request().Context(), req)
	if err != nil {
		pageview.FailScene(c, userCustomerErrScene, err)
		return
	}
	response.Success(c, res)
}

func (h *CustomerHandle) GetCustomer(c *web.Ctx) {
	query, qerr := binding.ParseQuery[userdto.CustomerIDQuery](c)
	if qerr != nil {
		pageview.FailParam(c, userCustomerErrScene)
		return
	}
	id, err := strconv.ParseUint(strings.TrimSpace(query.CustomerID), 10, 64)
	if err != nil || id == 0 {
		pageview.FailStatus(c, http.StatusBadRequest, userCustomerErrScene, facing.New(userenums.ErrInvalidParam))
		return
	}
	res, err := h.svc.GetCustomer(c.Request().Context(), id)
	if err != nil {
		pageview.FailScene(c, userCustomerErrScene, err)
		return
	}
	response.Success(c, res)
}

// CustomerNewDrawer 渲染「新建客户」右抽屉：只有表单字段，不带整页壳。
func (h *CustomerHandle) CustomerNewDrawer(c *web.Ctx) {
	pageview.RenderFragment(c, userCustomerCreateDrawerTemplate, web.Data{})
}

// CreateCustomer 接收抽屉的标准表单；成功回执里带一次性口令（仅生成时）。
func (h *CustomerHandle) CreateCustomer(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	form, err := binding.ParseForm[userdto.CustomerCreateForm](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, userCustomerErrScene, userenums.Err(userenums.ErrInvalidParam))
		return
	}
	form.Normalize()
	res, err := h.svc.CreateCustomer(c.Request().Context(), &userdto.CustomerCreateReq{
		Email: form.Email, Username: form.Username, DisplayName: form.DisplayName,
		Phone: form.Phone, Password: form.Password, Remark: form.Remark,
	})
	if err != nil {
		pageview.FailScene(c, userCustomerErrScene, err)
		return
	}
	customerCreateReceipt(c, res)
}

// customerCreateReceipt 渲染创建回执。
// 口令只回传到界面一次，且只在「服务端生成」时才回显：
// 运营自填的口令他自己知道，回显等于把它再抄进 HTML 与日志里。
func customerCreateReceipt(c *web.Ctx, res *userdto.CustomerCreateResp) {
	password := ""
	if res.Generated {
		password = res.Password
	}
	pageview.RenderFragment(c, userCustomerCreateResultTemplate, web.Data{
		"Username": res.Username, "Email": res.Email, "Password": password,
	})
}

// SetCustomerStatus 接收标准表单：客户与目标状态都来自页面控件，结果由 Jet 返回。
func (h *CustomerHandle) SetCustomerStatus(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	form, err := binding.ParseForm[userdto.CustomerStatusForm](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, userCustomerErrScene, userenums.Err(userenums.ErrInvalidParam))
		return
	}
	id, status, err := form.CustomerStatusValues()
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, userCustomerErrScene, err)
		return
	}
	res, err := h.svc.SetCustomerStatus(c.Request().Context(), &userdto.CustomerStatusReq{CustomerID: id, Status: status})
	if err != nil {
		pageview.FailScene(c, userCustomerErrScene, err)
		return
	}
	customerWriteResult(c, res.MsgKey)
}

func (h *CustomerHandle) UnlockCustomer(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	form, err := binding.ParseForm[userdto.CustomerUnlockForm](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, userCustomerErrScene, userenums.Err(userenums.ErrInvalidParam))
		return
	}
	id, err := form.CustomerUnlockValue()
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, userCustomerErrScene, err)
		return
	}
	res, err := h.svc.UnlockCustomer(c.Request().Context(), &userdto.CustomerUnlockReq{CustomerID: id})
	if err != nil {
		pageview.FailScene(c, userCustomerErrScene, err)
		return
	}
	customerWriteResult(c, res.MsgKey)
}

func customerQueryStatus(raw string) int {
	v := strings.TrimSpace(raw)
	if v == "" {
		return userdto.CustomerStatusAll
	}
	switch v {
	case "1":
		return 1
	case "0":
		return 0
	case "2":
		return 2
	default:
		return userdto.CustomerStatusAll
	}
}

func customerQueryEmailVerified(raw string) int {
	switch strings.TrimSpace(raw) {
	case "1":
		return userdto.EmailVerifiedYes
	case "2":
		return userdto.EmailVerifiedNo
	default:
		return userdto.EmailVerifiedAll
	}
}

func customerQueryInt(raw string, fallback int) int {
	v, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || v < 0 {
		return fallback
	}
	return v
}

func customerDayStart(raw string) (*time.Time, error) {
	v := strings.TrimSpace(raw)
	if v == "" {
		return nil, nil
	}

	day, err := time.ParseInLocation(customerDayLayout, v, sitetz.Location())
	if err != nil {
		return nil, err
	}
	return &day, nil
}

func customerDayEnd(raw string) (*time.Time, error) {
	day, err := customerDayStart(raw)
	if err != nil || day == nil {
		return nil, err
	}
	end := day.AddDate(0, 0, 1).Add(-time.Nanosecond)
	return &end, nil
}
