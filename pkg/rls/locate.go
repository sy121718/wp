package rls

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// LocateProject 在单个事务内按顺序切换 RLS 工程作用域并探测首个命中工程，
// 将 N 次独立的 BEGIN/set_config/COMMIT 合并为 1 次事务往返。
//
// 仅在已知候选工程集合且确实无法从上层获取 projectID 时使用。
// check 回调应当只做极轻量点查（如 SELECT project_id ... LIMIT 1），并在命中时返回 (true, nil)。
func LocateProject(ctx context.Context, db *gorm.DB, projectIDs []string, check func(tx *gorm.DB, projectID string) (bool, error)) (string, error) {
	if db == nil || check == nil || len(projectIDs) == 0 {
		return "", nil
	}
	var matched string
	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, raw := range projectIDs {
			pid := strings.TrimSpace(raw)
			if pid == "" {
				continue
			}
			if _, err := uuid.Parse(pid); err != nil {
				continue
			}
			if err := ScopeTx(tx, pid); err != nil {
				return err
			}
			found, err := check(tx, pid)
			if err != nil {
				return err
			}
			if found {
				matched = pid
				return nil
			}
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	return matched, nil
}

// LocateAllProjects 在单个事务内扫描全部候选工程并返回所有命中工程 ID，
// 供需要校验跨工程唯一性/拒绝重码（如短码）的调用方使用，绝不提前中断。
func LocateAllProjects(ctx context.Context, db *gorm.DB, projectIDs []string, check func(tx *gorm.DB, projectID string) (bool, error)) ([]string, error) {
	if db == nil || check == nil || len(projectIDs) == 0 {
		return nil, nil
	}
	var matched []string
	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, raw := range projectIDs {
			pid := strings.TrimSpace(raw)
			if pid == "" {
				continue
			}
			if _, err := uuid.Parse(pid); err != nil {
				continue
			}
			if err := ScopeTx(tx, pid); err != nil {
				return err
			}
			found, err := check(tx, pid)
			if err != nil {
				return err
			}
			if found {
				matched = append(matched, pid)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return matched, nil
}
