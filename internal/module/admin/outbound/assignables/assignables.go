// Package assignables 把管理员与角色目录适配成业务模块的「可分配主体」读口。
package assignables

import (
	"context"
	"strconv"
	"strings"

	admindto "go_wp/internal/module/admin/dto"
	adminservice "go_wp/internal/module/admin/service"
	"go_wp/pkg/assignment"
)

// Source 实现业务模块的分配候选读口。
type Source struct {
	svc *adminservice.Service
}

// New 构造管理员/角色候选源。
func New(svc *adminservice.Service) *Source { return &Source{svc: svc} }

// AssignableSubjects 返回启用的管理员与角色；分页拉全，避免把分配对象截断在前 100 个。
func (s *Source) AssignableSubjects(ctx context.Context) ([]assignment.CatalogEntry, error) {
	if s == nil || s.svc == nil {
		return nil, nil
	}
	out := make([]assignment.CatalogEntry, 0, 32)

	page := 1
	for {
		res, err := s.svc.AdminList(ctx, &admindto.AdminListReq{
			AdminPageReq: admindto.AdminPageReq{Page: page, Limit: 100},
		})
		if err != nil {
			return nil, err
		}
		for _, item := range res.List {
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
		if len(res.List) == 0 || int64(page*100) >= res.Total {
			break
		}
		page++
		if page > 20 {
			break
		}
	}

	page = 1
	for {
		res, err := s.svc.RoleList(ctx, &admindto.RoleListReq{
			RolePageReq: admindto.RolePageReq{Page: page, Limit: 100},
		})
		if err != nil {
			return nil, err
		}
		for _, item := range res.List {
			if item.Status != 1 {
				continue
			}
			out = append(out, assignment.CatalogEntry{
				Type: "role", Key: item.RoleCode, Label: item.RoleName,
			})
		}
		if len(res.List) == 0 || int64(page*100) >= res.Total {
			break
		}
		page++
		if page > 20 {
			break
		}
	}
	return out, nil
}
