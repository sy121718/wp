package adminservice

import (
	"context"
	"strconv"
	"strings"

	"go_wp/pkg/assignment"
)

// AssignableSubjects 返回启用的管理员与角色（单次轻量只读查询，不走分页循环）。
func (s *Service) AssignableSubjects(ctx context.Context) ([]assignment.CatalogEntry, error) {
	if s == nil {
		return nil, nil
	}
	admins, err := s.ListAssignableAdmins(ctx)
	if err != nil {
		return nil, err
	}
	roles, err := s.ListAssignableRoles(ctx)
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
