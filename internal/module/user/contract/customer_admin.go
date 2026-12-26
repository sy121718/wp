package usercontract

import (
	"context"

	userdto "go_wp/internal/module/user/dto"
)

const (
	CustomerMaxPageSize = 100
	EmailVerifiedAll    = userdto.EmailVerifiedAll
	EmailVerifiedYes    = userdto.EmailVerifiedYes
	EmailVerifiedNo     = userdto.EmailVerifiedNo
)

type (
	CustomerListReq       = userdto.CustomerListReq
	CustomerStatusReq     = userdto.CustomerStatusReq
	CustomerUnlockReq     = userdto.CustomerUnlockReq
	CustomerBulkUnlockReq = userdto.CustomerBulkUnlockReq
	CustomerBulkStatusReq = userdto.CustomerBulkStatusReq
	CustomerCreateReq     = userdto.CustomerCreateReq
	CustomerResp          = userdto.CustomerResp
	CustomerListResp      = userdto.CustomerListResp
	CustomerCounters      = userdto.CustomerCounters
	CustomerStatusResp    = userdto.CustomerStatusResp
	CustomerUnlockResp    = userdto.CustomerUnlockResp
	CustomerCreateResp    = userdto.CustomerCreateResp

	CustomerBasic       = userdto.CustomerBasic
	CustomerBasicFilter = userdto.CustomerBasicFilter
)

// BasicCustomerReader 是客户账号统一的轻量基础读口。
type BasicCustomerReader interface {
	GetBasic(ctx context.Context, customerID uint64) (*CustomerBasic, error)
	ByIDs(ctx context.Context, ids []uint64) (map[uint64]*CustomerBasic, error)
	ListAllBasic(ctx context.Context, filter CustomerBasicFilter) ([]*CustomerBasic, error)
}

type CustomerAdminPort interface {
	BasicCustomerReader

	ListCustomers(ctx context.Context, req *CustomerListReq) (res *CustomerListResp, err error)

	GetCustomer(ctx context.Context, customerID uint64) (res *CustomerResp, err error)

	// CreateCustomer 由运营在后台建站内客户账号；密码留空时由服务端生成一次性口令。
	CreateCustomer(ctx context.Context, req *CustomerCreateReq) (res *CustomerCreateResp, err error)

	SetCustomerStatus(ctx context.Context, req *CustomerStatusReq) (res *CustomerStatusResp, err error)

	UnlockCustomer(ctx context.Context, req *CustomerUnlockReq) (res *CustomerUnlockResp, err error)

	// BulkSetCustomerStatus 在一个事务里批量改账号状态：任一失败整批回滚。
	BulkSetCustomerStatus(ctx context.Context, req *CustomerBulkStatusReq) error

	// BulkUnlockCustomers 在一个事务里批量解除锁定。
	BulkUnlockCustomers(ctx context.Context, req *CustomerBulkUnlockReq) error
}
