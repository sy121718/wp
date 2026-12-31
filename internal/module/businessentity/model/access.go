package businessentitymodel

import (
	"context"
	"go_wp/pkg/database"
)

// MemberAllowed 使用固定授权函数，不证明任何业务实体的存在。
func (m *Model) MemberAllowed(ctx context.Context, s string, a uint64) (bool, error) {
	var allowed bool
	err := database.DB(ctx, m.db).Table("(SELECT public.be_member(?, ?) AS allowed) AS access", s, a).Select("allowed").Scan(&allowed).Error
	return allowed, err
}
func (m *Model) ResourceGrants(ctx context.Context, s string, a uint64, kinds, keys, caps []string) ([]ResourceGrant, error) {
	rows := []ResourceGrant{}
	err := database.DB(ctx, m.db).Where("subject_id = ? AND admin_id = ? AND resource_kind IN ? AND resource_key IN ? AND capability IN ? AND status = ?", s, a, kinds, keys, caps, "active").Find(&rows).Error
	return rows, err
}
func (m *Model) SiteGrants(ctx context.Context, s string, a uint64, p, site string, caps []string) ([]SiteGrant, error) {
	rows := []SiteGrant{}
	err := database.DB(ctx, m.db).Where("subject_id = ? AND admin_id = ? AND project_id = ? AND site_id = ? AND capability IN ? AND status = ?", s, a, p, site, caps, "active").Find(&rows).Error
	return rows, err
}

// LockScope 使用基础固定函数串行化授权变更和受保护业务事务。
func (m *Model) LockScope(ctx context.Context, s string, a uint64) (bool, error) {
	var allowed bool
	err := database.DB(ctx, m.db).Table("(SELECT public.be_lock_scope(?, ?) AS allowed) AS access", s, a).Select("allowed").Scan(&allowed).Error
	return allowed, err
}
