package securitycontract

import "context"

// AdminReader 核验平台级安全数据的超级管理员资格。
type AdminReader interface {
	IsSuperAdmin(context.Context, uint64) (bool, error)
}
