package usercontract

import "context"

// UserRoleReader 按用户读角色标签（模拟数据源：users.metadata.roles，字符串数组或逗号分隔串）。
type UserRoleReader interface {
	UserRoles(ctx context.Context, userIDs []uint64) (map[uint64][]string, error)
}
