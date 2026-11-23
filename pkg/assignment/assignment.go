// Package assignment 提供「业务记录可见分配」的读写能力。
//
// 一条记录可以同时分配给多个管理员和角色；分配只回答「我的」视图里能看到哪些
// 记录，不替代权限，也不替代角色数据范围（datarule）。模块用 Module 常量区分，
// 记录主键以字符串落库，兼容自增 id 与外部字符串 id。
package assignment

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"
)

// 主体类型：管理员或角色。
const (
	SubjectAdmin = "admin"
	SubjectRole  = "role"
)

// Subject 是分配的一个主体：管理员用 id，角色用角色 code。
type Subject struct {
	Type string
	Key  string
}

// Store 是分配关系的读写入口。
type Store struct {
	db *gorm.DB
}

// NewStore 用业务连接构造分配存储。
func NewStore(db *gorm.DB) *Store {
	return &Store{db: db}
}

type recordAssignmentRow struct {
	ID          uint64    `gorm:"column:id;primaryKey"`
	Module      string    `gorm:"column:module"`
	RecordID    string    `gorm:"column:record_id"`
	SubjectType string    `gorm:"column:subject_type"`
	SubjectKey  string    `gorm:"column:subject_key"`
	CreateBy    uint64    `gorm:"column:create_by"`
	CreateTime  time.Time `gorm:"column:create_time;autoCreateTime"`
}

func (recordAssignmentRow) TableName() string { return "record_assignments" }

// VisibleRecordIDs 返回分配给当前管理员或其角色的记录 ID（去重）。
//
// 管理员 key 与角色 key 分组匹配；没有任何主体时返回空，不做全表查询。
func (s *Store) VisibleRecordIDs(ctx context.Context, module string, adminID uint64,
	roleCodes []string) ([]string, error) {
	if s == nil || s.db == nil {
		return nil, errors.New("assignment: Store 未装配")
	}
	module = strings.TrimSpace(module)
	if module == "" {
		return nil, errors.New("assignment: module 不能为空")
	}
	cond, args := subjectCondition(adminID, roleCodes)
	if cond == "" {
		return nil, nil
	}
	var ids []string
	err := s.db.WithContext(ctx).Model(&recordAssignmentRow{}).
		Where("module = ?", module).
		Where(cond, args...).
		Distinct("record_id").
		Pluck("record_id", &ids).Error
	if err != nil {
		return nil, err
	}
	return ids, nil
}

// Subjects 返回一条记录当前的分配主体。
func (s *Store) Subjects(ctx context.Context, module, recordID string) ([]Subject, error) {
	if s == nil || s.db == nil {
		return nil, errors.New("assignment: Store 未装配")
	}
	var rows []recordAssignmentRow
	err := s.db.WithContext(ctx).
		Where("module = ? AND record_id = ?", strings.TrimSpace(module), strings.TrimSpace(recordID)).
		Order("subject_type ASC, subject_key ASC").
		Find(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]Subject, 0, len(rows))
	for _, row := range rows {
		out = append(out, Subject{Type: row.SubjectType, Key: row.SubjectKey})
	}
	return out, nil
}

// Replace 用给定主体整体替换一条记录的分配；空集合等于取消全部分配。
func (s *Store) Replace(ctx context.Context, module, recordID string,
	subjects []Subject, operatorID uint64) error {
	if s == nil || s.db == nil {
		return errors.New("assignment: Store 未装配")
	}
	module = strings.TrimSpace(module)
	recordID = strings.TrimSpace(recordID)
	if module == "" || recordID == "" {
		return errors.New("assignment: module 与 record_id 不能为空")
	}
	clean := normalizeSubjects(subjects)
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("module = ? AND record_id = ?", module, recordID).
			Delete(&recordAssignmentRow{}).Error; err != nil {
			return err
		}
		for _, sub := range clean {
			row := &recordAssignmentRow{
				Module: module, RecordID: recordID,
				SubjectType: sub.Type, SubjectKey: sub.Key, CreateBy: operatorID,
			}
			if err := tx.Create(row).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// DeleteRecord 删除一条记录的全部分配；记录被删时调用，避免留下指向不存在记录的分配。
func (s *Store) DeleteRecord(ctx context.Context, module, recordID string) error {
	if s == nil || s.db == nil {
		return errors.New("assignment: Store 未装配")
	}
	return s.db.WithContext(ctx).
		Where("module = ? AND record_id = ?", strings.TrimSpace(module), strings.TrimSpace(recordID)).
		Delete(&recordAssignmentRow{}).Error
}

// AdminSubject 把管理员 id 转成分配主体。
func AdminSubject(adminID uint64) (Subject, bool) {
	if adminID == 0 {
		return Subject{}, false
	}
	return Subject{Type: SubjectAdmin, Key: strconv.FormatUint(adminID, 10)}, true
}

func normalizeSubjects(subjects []Subject) []Subject {
	seen := make(map[string]struct{}, len(subjects))
	out := make([]Subject, 0, len(subjects))
	for _, sub := range subjects {
		sub.Type = strings.TrimSpace(sub.Type)
		sub.Key = strings.TrimSpace(sub.Key)
		if sub.Type != SubjectAdmin && sub.Type != SubjectRole {
			continue
		}
		if sub.Key == "" {
			continue
		}
		if sub.Type == SubjectAdmin {
			if id, err := strconv.ParseUint(sub.Key, 10, 64); err != nil || id == 0 {
				continue
			}
		}
		key := sub.Type + "\x00" + sub.Key
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, sub)
	}
	return out
}

// subjectCondition 生成主体匹配条件；没有主体时返回空串。
func subjectCondition(adminID uint64, roleCodes []string) (string, []any) {
	var conds []string
	var args []any
	if adminID > 0 {
		conds = append(conds, "(subject_type = ? AND subject_key = ?)")
		args = append(args, SubjectAdmin, strconv.FormatUint(adminID, 10))
	}
	roles := make([]string, 0, len(roleCodes))
	for _, code := range roleCodes {
		if code = strings.TrimSpace(code); code != "" {
			roles = append(roles, code)
		}
	}
	if len(roles) > 0 {
		conds = append(conds, "(subject_type = ? AND subject_key IN ?)")
		args = append(args, SubjectRole, roles)
	}
	return strings.Join(conds, " OR "), args
}
