package usercontract

import (
	"context"

	userdto "go_wp/internal/module/user/dto"
)

type (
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

	ListCustomers(ctx context.Context, req *userdto.CustomerListReq) (res *userdto.CustomerListResp, err error)

	GetCustomer(ctx context.Context, customerID uint64) (res *userdto.CustomerResp, err error)

	// CreateCustomer 由运营在后台建站内客户账号；密码留空时由服务端生成一次性口令。
	CreateCustomer(ctx context.Context, req *userdto.CustomerCreateReq) (res *userdto.CustomerCreateResp, err error)

	SetCustomerStatus(ctx context.Context, req *userdto.CustomerStatusReq) (res *userdto.CustomerStatusResp, err error)

	UnlockCustomer(ctx context.Context, req *userdto.CustomerUnlockReq) (res *userdto.CustomerUnlockResp, err error)

	// BulkSetCustomerStatus 在一个事务里批量改账号状态：任一失败整批回滚。
	BulkSetCustomerStatus(ctx context.Context, req *userdto.CustomerBulkStatusReq) error

	// BulkUnlockCustomers 在一个事务里批量解除锁定。
	BulkUnlockCustomers(ctx context.Context, req *userdto.CustomerBulkUnlockReq) error
}

type CustomerQueryReader interface {
	ListCustomers(ctx context.Context, req *userdto.CustomerListReq) (res *userdto.CustomerListResp, err error)

	GetCustomer(ctx context.Context, customerID uint64) (res *userdto.CustomerResp, err error)
}

type CustomerWriter interface {
	SetCustomerStatus(ctx context.Context, req *userdto.CustomerStatusReq) (res *userdto.CustomerStatusResp, err error)

	UnlockCustomer(ctx context.Context, req *userdto.CustomerUnlockReq) (res *userdto.CustomerUnlockResp, err error)
}
