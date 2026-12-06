// Package assignables 把管理员与角色目录适配成业务模块的「可分配主体」读口。
package assignables

import (
	"context"
	"strconv"
	"strings"

	adminservice "go_wp/internal/module/admin/service"
	"go_wp/pkg/assignment"
)

// Source 实现业务模块的分配候选读口。
type Source struct {
	svc *adminservice.Service
}

// New 构造管理员/角色候选源。
func New(svc *adminservice.Service) *Source { return &Source{svc: svc} }

// AssignableSubjects 返回启用的管理员与角色（单次轻量只读查询，不走分页循环）。
func (s *Source) AssignableSubjects(ctx context.Context) ([]assignment.CatalogEntry, error) {
	if s == nil || s.svc == nil {
		return nil, nil
	}
	admins, err := s.svc.ListAssignableAdmins(ctx)
	if err != nil {
		return nil, err
	}
	roles, err := s.svc.ListAssignableRoles(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]assignment.CatalogEntry, 0, len(admins)+len(roles))
	for _, item := range admins {
		name := ""
		if item.Name != nil {
			name = strings.TrimSpace(*item.Name)
		}
		if name == "" {
			name = item.Username
		}
		out = append(out, assignment.CatalogEntry{
			Type: "admin", Key: strconv.FormatUint(item.ID, 10), Label: name,
		})
	}
	for _, item := range roles {
		out = append(out, assignment.CatalogEntry{
			Type: "role", Key: item.RoleCode, Label: item.RoleName,
		})
	}
	return out, nil
}
