package customerhttp

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	customerdto "go_wp/internal/module/customer/dto"
	customerservice "go_wp/internal/module/customer/service"
	membershipcontract "go_wp/internal/module/membership/contract"
	projectcontract "go_wp/internal/module/project/contract"
	usercontract "go_wp/internal/module/user/contract"
	userenums "go_wp/internal/module/user/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/utils"
	"go_wp/pkg/utils/sitetz"
	"go_wp/pkg/web"
)

const customerDayLayout = "2006-01-02"

const userCustomerErrScene = "user_customer_write"

type CustomerHandle struct {
	svc             usercontract.CustomerAdminPort
	orders          CustomerOrderReader
	projects        projectcontract.ProjectLister
	membership      membershipcontract.Reader
	membershipTiers membershipcontract.TierAdminPort
	search          customerservice.CustomerSearch
}

func NewCustomerHandle(d CustomerDeps) *CustomerHandle {
	return &CustomerHandle{
		svc: d.Users, orders: d.Orders, projects: d.Projects, membership: d.Membership, membershipTiers: d.MembershipTiers,
		search: customerservice.CustomerSearch{
			Customers: d.Users, Projects: d.Projects, Orders: d.Orders, Assignments: d.MembershipAdmin, IncludeTiers: d.MembershipTiers != nil,
		},
	}
}

func (h *CustomerHandle) ListCustomers(c *web.Ctx) (any, error) {
	query, err := binding.Query[customerdto.CustomerListQuery](c)
	if err != nil {
		return nil, err
	}

	req := &usercontract.CustomerListReq{
		Keyword:       strings.TrimSpace(query.Keyword),
		Status:        customerQueryStatus(query.Status),
		EmailVerified: customerQueryEmailVerified(query.EmailVerified),
		Offset:        customerQueryInt(query.Offset, 0),
		Limit:         customerQueryInt(query.Limit, 0),
	}
	from, ferr := customerDayStart(query.RegisteredFrom)
	if ferr != nil {
		return nil, facing.WithStatus(facing.New(userenums.ErrInvalidParam), http.StatusBadRequest)
	}
	to, terr := customerDayEnd(query.RegisteredTo)
	if terr != nil {
		return nil, facing.WithStatus(facing.New(userenums.ErrInvalidParam), http.StatusBadRequest)
	}
	req.RegisteredFrom = utils.NewJSONTimePtr(from)
	req.RegisteredTo = utils.NewJSONTimePtr(to)
	ctx := c.Request().Context()

	res, err := h.svc.ListCustomers(ctx, req)
	if err != nil {
		return nil, err
	}

	return res, nil
}

func (h *CustomerHandle) GetCustomer(c *web.Ctx) (any, error) {
	query, qerr := binding.Query[customerdto.CustomerIDQuery](c)
	if qerr != nil {
		return nil, qerr
	}

	id, err := strconv.ParseUint(strings.TrimSpace(query.CustomerID), 10, 64)
	if err != nil || id == 0 {
		return nil, facing.WithStatus(facing.New(userenums.ErrInvalidParam), http.StatusBadRequest)
	}
	ctx := c.Request().Context()

	res, err := h.svc.GetCustomer(ctx, id)
	if err != nil {
		return nil, err
	}

	return res, nil
}

// CustomerNewDrawer 渲染「新建客户」右抽屉：只有表单字段，不带整页壳。
func (h *CustomerHandle) CustomerNewDrawer(c *web.Ctx) (any, error) {
	return web.Data{}, nil
}

// CreateCustomer 接收抽屉的标准表单；成功回执里带一次性口令（仅生成时）。
func (h *CustomerHandle) CreateCustomer(c *web.Ctx) (any, error) {
	c.SetHeader("Cache-Control", "no-store")
	form, err := binding.Form[customerdto.CustomerCreateForm](c)
	if err != nil {
		return nil, facing.WithStatus(userenums.Err(userenums.ErrInvalidParam), http.StatusBadRequest)
	}
	form.Normalize()
	ctx := c.Request().Context()
	res, err := h.svc.CreateCustomer(ctx, &usercontract.CustomerCreateReq{
		Email: form.Email, Username: form.Username, DisplayName: form.DisplayName,
		Phone: form.Phone, Password: form.Password, Remark: form.Remark,
	})
	if err != nil {
		return nil, err
	}
	return customerCreateReceiptData(res), nil
}

// customerCreateReceiptData 组装创建回执。
// 口令只回传到界面一次，且只在「服务端生成」时才回显：
// 运营自填的口令他自己知道，回显等于把它再抄进 HTML 与日志里。
func customerCreateReceiptData(res *usercontract.CustomerCreateResp) web.Data {
	password := ""
	if res.Generated {
		password = res.Password
	}
	return web.Data{
		"Username": res.Username, "Email": res.Email, "Password": password,
	}
}

// SetCustomerStatus 接收标准表单：客户与目标状态都来自页面控件，结果由 Jet 返回。
func (h *CustomerHandle) SetCustomerStatus(c *web.Ctx) (web.Result, error) {
	c.SetHeader("Cache-Control", "no-store")
	form, err := binding.Form[customerdto.CustomerStatusForm](c)
	if err != nil {
		return nil, facing.WithStatus(userenums.Err(userenums.ErrInvalidParam), http.StatusBadRequest)
	}
	id, status, err := form.CustomerStatusValues()
	if err != nil {
		return nil, facing.WithStatus(err, http.StatusBadRequest)
	}
	res, err := h.svc.SetCustomerStatus(c.Request().Context(), &usercontract.CustomerStatusReq{CustomerID: id, Status: status})
	if err != nil {
		return nil, err
	}
	return customerWriteResult(res.MsgKey), nil
}

func (h *CustomerHandle) UnlockCustomer(c *web.Ctx) (web.Result, error) {
	c.SetHeader("Cache-Control", "no-store")
	form, err := binding.Form[customerdto.CustomerUnlockForm](c)
	if err != nil {
		return nil, facing.WithStatus(userenums.Err(userenums.ErrInvalidParam), http.StatusBadRequest)
	}
	id, err := form.CustomerUnlockValue()
	if err != nil {
		return nil, facing.WithStatus(err, http.StatusBadRequest)
	}
	res, err := h.svc.UnlockCustomer(c.Request().Context(), &usercontract.CustomerUnlockReq{CustomerID: id})
	if err != nil {
		return nil, err
	}
	return customerWriteResult(res.MsgKey), nil
}

func customerQueryStatus(raw string) int {
	v := strings.TrimSpace(raw)
	if v == "" {
		return userenums.StatusAll
	}
	switch v {
	case "1":
		return 1
	case "0":
		return 0
	case "2":
		return 2
	default:
		return userenums.StatusAll
	}
}

func customerQueryEmailVerified(raw string) int {
	switch strings.TrimSpace(raw) {
	case "1":
		return usercontract.EmailVerifiedYes
	case "2":
		return usercontract.EmailVerifiedNo
	default:
		return usercontract.EmailVerifiedAll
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
