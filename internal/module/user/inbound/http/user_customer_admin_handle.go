package userhttp

import (
	"strconv"
	"strings"
	"time"

	"net/http"

	"github.com/gin-gonic/gin"

	usercontract "go_wp/internal/module/user/contract"
	userdto "go_wp/internal/module/user/dto"
	userenums "go_wp/internal/module/user/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/response"
	"go_wp/pkg/sitetz"
	"go_wp/pkg/utils"
	pageview "go_wp/pkg/view"
)

const customerDayLayout = "2006-01-02"

const userCustomerErrScene = "user_customer_write"

type CustomerHandle struct {
	svc usercontract.CustomerAdminPort
}

func NewCustomerHandle(svc usercontract.CustomerAdminPort) *CustomerHandle {
	return &CustomerHandle{svc: svc}
}

func localizeCustomerLabels(c *gin.Context, resps ...*userdto.CustomerResp) {
	for _, r := range resps {
		if r == nil {
			continue
		}
		r.StatusLabel = customerStatusText(c, r.Status)
	}
}

func localizeCustomerStatusLabel(c *gin.Context, res *userdto.CustomerStatusResp) {
	if res == nil {
		return
	}
	res.StatusLabel = customerStatusText(c, res.Status)
}

func (h *CustomerHandle) ListCustomers(c *gin.Context) {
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

	res, err := h.svc.ListCustomers(c.Request.Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "user", err)
		return
	}
	if res != nil {
		localizeCustomerLabels(c, res.List...)
	}
	response.Success(c, res)
}

func (h *CustomerHandle) GetCustomer(c *gin.Context) {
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
	res, err := h.svc.GetCustomer(c.Request.Context(), id)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "user", err)
		return
	}
	if res != nil {
		localizeCustomerLabels(c, res)
	}
	response.Success(c, res)
}

// SetCustomerStatus 接收标准表单：客户与目标状态都来自页面控件，结果由 Jet 返回。
func (h *CustomerHandle) SetCustomerStatus(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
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
	res, err := h.svc.SetCustomerStatus(c.Request.Context(), &userdto.CustomerStatusReq{CustomerID: id, Status: status})
	if err != nil {
		pageview.FailScene(c, userCustomerErrScene, err)
		return
	}
	customerWriteResult(c, res.MsgKey)
}

func (h *CustomerHandle) UnlockCustomer(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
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
	res, err := h.svc.UnlockCustomer(c.Request.Context(), &userdto.CustomerUnlockReq{CustomerID: id})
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
