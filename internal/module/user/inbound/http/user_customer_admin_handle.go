package userhttp

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	membershipcontract "go_wp/internal/module/membership/contract"
	ordercontract "go_wp/internal/module/order/contract"
	orderdto "go_wp/internal/module/order/dto"
	projectcontract "go_wp/internal/module/project/contract"
	usercontract "go_wp/internal/module/user/contract"
	userdto "go_wp/internal/module/user/dto"
	userenums "go_wp/internal/module/user/enums"
	userservice "go_wp/internal/module/user/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/utils"
	"go_wp/pkg/utils/sitetz"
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
		h.search.Orders = buildCustomerOrderFilters(d.Ports.Segments, d.Ports.Rfm, d.Ports.Activity)
		h.search.IncludeTiers = d.Ports.MembershipTiers != nil
	}
	return h
}

func buildCustomerOrderFilters(
	segments ordercontract.CustomerSegmentReader,
	rfm ordercontract.CustomerRfmReader,
	activity ordercontract.CustomerActivityReader,
) userservice.CustomerOrderFilters {
	var f userservice.CustomerOrderFilters
	if segments != nil {
		f.SegmentIDs = func(ctx context.Context, projectID, from, to, segment string, minOrders, limit int) ([]int64, int64, error) {
			res, err := segments.CustomerSegmentIDsByRange(ctx, &orderdto.CustomerSegmentIDsReq{
				ProjectID: projectID, From: from, To: to, Segment: segment, MinOrders: minOrders, Limit: limit,
			})
			if err != nil || res == nil {
				return nil, 0, err
			}
			return res.UserIDs, res.Total, nil
		}
	}
	if rfm != nil {
		f.RfmSegmentIDs = func(ctx context.Context, projectID, from, to, segment string, limit int) ([]int64, int64, error) {
			res, err := rfm.CustomerRfmSegmentIDsByRange(ctx, &orderdto.CustomerRfmSegmentIDsReq{
				ProjectID: projectID, From: from, To: to, Segment: segment, Limit: limit,
			})
			if err != nil || res == nil {
				return nil, 0, err
			}
			return res.UserIDs, res.Total, nil
		}
	}
	if activity != nil {
		f.ActivityIDs = func(ctx context.Context, projectID, from, to, act, churn string, limit int) ([]int64, int64, error) {
			res, err := activity.CustomerActivityIDsByRange(ctx, &orderdto.CustomerActivityIDsReq{
				ProjectID: projectID, From: from, To: to, Activity: act, Churn: churn, Limit: limit,
			})
			if err != nil || res == nil {
				return nil, 0, err
			}
			return res.UserIDs, res.Total, nil
		}
	}
	return f
}

func (h *CustomerHandle) ListCustomers(c *web.Ctx) (any, error) {
	query, err := binding.Query[userdto.CustomerListQuery](c)
	if err != nil {
		return nil, err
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
	query, qerr := binding.Query[userdto.CustomerIDQuery](c)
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
	form, err := binding.Form[userdto.CustomerCreateForm](c)
	if err != nil {
		return nil, facing.WithStatus(userenums.Err(userenums.ErrInvalidParam), http.StatusBadRequest)
	}
	form.Normalize()
	ctx := c.Request().Context()
	res, err := h.svc.CreateCustomer(ctx, &userdto.CustomerCreateReq{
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
func customerCreateReceiptData(res *userdto.CustomerCreateResp) web.Data {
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
	form, err := binding.Form[userdto.CustomerStatusForm](c)
	if err != nil {
		return nil, facing.WithStatus(userenums.Err(userenums.ErrInvalidParam), http.StatusBadRequest)
	}
	id, status, err := form.CustomerStatusValues()
	if err != nil {
		return nil, facing.WithStatus(err, http.StatusBadRequest)
	}
	res, err := h.svc.SetCustomerStatus(c.Request().Context(), &userdto.CustomerStatusReq{CustomerID: id, Status: status})
	if err != nil {
		return nil, err
	}
	return customerWriteResult(res.MsgKey), nil
}

func (h *CustomerHandle) UnlockCustomer(c *web.Ctx) (web.Result, error) {
	c.SetHeader("Cache-Control", "no-store")
	form, err := binding.Form[userdto.CustomerUnlockForm](c)
	if err != nil {
		return nil, facing.WithStatus(userenums.Err(userenums.ErrInvalidParam), http.StatusBadRequest)
	}
	id, err := form.CustomerUnlockValue()
	if err != nil {
		return nil, facing.WithStatus(err, http.StatusBadRequest)
	}
	res, err := h.svc.UnlockCustomer(c.Request().Context(), &userdto.CustomerUnlockReq{CustomerID: id})
	if err != nil {
		return nil, err
	}
	return customerWriteResult(res.MsgKey), nil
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
